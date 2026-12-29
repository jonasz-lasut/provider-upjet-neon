// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package native_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpfake "github.com/crossplane/crossplane-runtime/v2/pkg/resource/fake"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ujresource "github.com/crossplane/upjet/v2/pkg/resource"
	"github.com/google/go-cmp/cmp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	clusterbranch "github.com/jonasz-lasut/provider-upjet-neon/apis/cluster/branch/v1alpha1"
	clusterv1beta1 "github.com/jonasz-lasut/provider-upjet-neon/apis/cluster/v1beta1"
	"github.com/jonasz-lasut/provider-upjet-neon/apis/namespaced/branch/v1alpha1"
	"github.com/jonasz-lasut/provider-upjet-neon/apis/namespaced/v1beta1"
	clusterrolepassword "github.com/jonasz-lasut/provider-upjet-neon/internal/controller/cluster/branch/rolepassword"
	"github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/connectionuri"
	"github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/realtimesecret"
	"github.com/jonasz-lasut/provider-upjet-neon/internal/controller/namespaced/branch/rolepassword"
	"github.com/jonasz-lasut/provider-upjet-neon/internal/native"
)

const (
	namespace      = "team-a"
	name           = "app"
	providerConfig = "default"

	revealPassword = "GET /api/v2/projects/p-1/branches/br-1/roles/app/reveal_password"
	realtimeSecret = "GET /api/v2/projects/p-1/branches/br-1/realtime/secret"
)

// neonAPI answers the requests of the Neon SDK, which has no setting for
// another host. It knows the requests in responses and records every one.
type neonAPI struct {
	responses map[string]string
	calls     []string
}

func (a *neonAPI) RoundTrip(req *http.Request) (*http.Response, error) {
	call := req.Method + " " + req.URL.RequestURI()
	a.calls = append(a.calls, call)
	body, ok := a.responses[call]
	status := http.StatusOK
	switch {
	case req.Header.Get("Authorization") != "Bearer napi_test":
		status, body = http.StatusUnauthorized, `{"code":"","message":"wrong API key"}`
	case !ok:
		status, body = http.StatusNotFound, `{"code":"","message":"not found"}`
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

func (a *neonAPI) serve(t *testing.T) {
	t.Helper()
	original := http.DefaultTransport
	http.DefaultTransport = a
	t.Cleanup(func() { http.DefaultTransport = original })
}

func objectMeta() metav1.ObjectMeta {
	return metav1.ObjectMeta{Name: name, Namespace: namespace, UID: "uid-1"}
}

func spec(policies ...xpv2.ManagementAction) xpv2.ManagedResourceSpec {
	if len(policies) == 0 {
		policies = xpv2.ManagementPolicies{xpv2.ManagementActionAll}
	}
	return xpv2.ManagedResourceSpec{
		ManagementPolicies:               policies,
		ProviderConfigReference:          &xpv2.ProviderConfigReference{Kind: "ClusterProviderConfig", Name: providerConfig},
		WriteConnectionSecretToReference: &xpv2.LocalSecretReference{Name: name},
	}
}

func rolePassword(modify ...func(*v1alpha1.RolePassword)) *v1alpha1.RolePassword {
	r := &v1alpha1.RolePassword{ObjectMeta: objectMeta(), Spec: v1alpha1.RolePasswordSpec{
		ManagedResourceSpec: spec(),
		ForProvider:         v1alpha1.RolePasswordParameters{ProjectID: new("p-1"), BranchID: new("br-1"), Name: new("app")},
	}}
	for _, m := range modify {
		m(r)
	}
	return r
}

func clusterRolePassword() *clusterbranch.RolePassword {
	return &clusterbranch.RolePassword{
		ObjectMeta: metav1.ObjectMeta{Name: name, UID: "uid-1"},
		Spec: clusterbranch.RolePasswordSpec{
			ClusterManagedResourceSpec: xpv2.ClusterManagedResourceSpec{
				ManagementPolicies:               xpv2.ManagementPolicies{xpv2.ManagementActionAll},
				ProviderConfigReference:          &xpv2.Reference{Name: providerConfig},
				WriteConnectionSecretToReference: &xpv2.SecretReference{Name: name, Namespace: namespace},
			},
			ForProvider: clusterbranch.RolePasswordParameters{ProjectID: new("p-1"), BranchID: new("br-1"), Name: new("app")},
		},
	}
}

func connectionURI(p v1alpha1.ConnectionURIParameters) *v1alpha1.ConnectionURI {
	return &v1alpha1.ConnectionURI{ObjectMeta: objectMeta(), Spec: v1alpha1.ConnectionURISpec{ManagedResourceSpec: spec(), ForProvider: p}}
}

func newRealtimeSecret() *v1alpha1.RealtimeSecret {
	return &v1alpha1.RealtimeSecret{ObjectMeta: objectMeta(), Spec: v1alpha1.RealtimeSecretSpec{
		ManagedResourceSpec: spec(),
		ForProvider:         v1alpha1.RealtimeSecretParameters{ProjectID: new("p-1"), BranchID: new("br-1")},
	}}
}

// providerConfigs are the ProviderConfig of each scope and the Secret both
// read the API key from.
func providerConfigs() []client.Object {
	credentials := xpv2.CommonCredentialSelectors{SecretRef: &xpv2.SecretKeySelector{
		SecretReference: xpv2.SecretReference{Name: "neon-credentials", Namespace: "crossplane-system"},
		Key:             "credentials",
	}}
	cluster := &clusterv1beta1.ProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: providerConfig}}
	cluster.Spec.Credentials = clusterv1beta1.ProviderCredentials{Source: xpv2.CredentialsSourceSecret, CommonCredentialSelectors: credentials}
	namespaced := &v1beta1.ClusterProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: providerConfig}}
	namespaced.Spec.Credentials = v1beta1.ProviderCredentials{Source: xpv2.CredentialsSourceSecret, CommonCredentialSelectors: credentials}
	return []client.Object{cluster, namespaced, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "neon-credentials", Namespace: "crossplane-system"},
		Data:       map[string][]byte{"credentials": []byte(`{"api_key":"napi_test"}`)},
	}}
}

// TestReconcile reconciles once with the kinds of the generated controllers.
func TestReconcile(t *testing.T) {
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{
		corev1.AddToScheme,
		clusterbranch.SchemeBuilder.AddToScheme, clusterv1beta1.SchemeBuilder.AddToScheme,
		v1alpha1.SchemeBuilder.AddToScheme, v1beta1.SchemeBuilder.AddToScheme,
	} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}

	type args struct {
		kind      native.Kind
		mg        resource.Managed
		responses map[string]string
	}
	type want struct {
		exists  bool
		ready   corev1.ConditionStatus
		synced  corev1.ConditionStatus
		message string
		tested  corev1.ConditionStatus
		secret  map[string][]byte
		calls   []string
	}
	cases := map[string]struct {
		args args
		want want
	}{
		"ConnectionURI": {
			args: args{
				kind: connectionuri.Kind,
				mg: connectionURI(v1alpha1.ConnectionURIParameters{
					ProjectID: new("p-1"), BranchID: new("br-1"), EndpointID: new("ep-1"), Database: new("appdb"), Role: new("app"),
				}),
				responses: map[string]string{
					"GET /api/v2/projects/p-1/connection_uri?branch_id=br-1&endpoint_id=ep-1&database_name=appdb&role_name=app&pooled=false": `{"uri":"postgresql://app:p4ss@ep-1.neon.tech/appdb"}`,
					"GET /api/v2/projects/p-1/connection_uri?branch_id=br-1&endpoint_id=ep-1&database_name=appdb&role_name=app&pooled=true":  `{"uri":"postgresql://app:p4ss@ep-1-pooler.neon.tech/appdb"}`,
				},
			},
			want: want{
				exists: true,
				ready:  corev1.ConditionTrue,
				synced: corev1.ConditionTrue,
				tested: corev1.ConditionUnknown,
				secret: map[string][]byte{
					"uri":        []byte("postgresql://app:p4ss@ep-1.neon.tech/appdb"),
					"uri_pooler": []byte("postgresql://app:p4ss@ep-1-pooler.neon.tech/appdb"),
				},
				calls: []string{
					"GET /api/v2/projects/p-1/connection_uri?branch_id=br-1&endpoint_id=ep-1&database_name=appdb&role_name=app&pooled=false",
					"GET /api/v2/projects/p-1/connection_uri?branch_id=br-1&endpoint_id=ep-1&database_name=appdb&role_name=app&pooled=true",
				},
			},
		},
		"ConnectionURIEscapesNames": {
			args: args{
				kind: connectionuri.Kind,
				mg: connectionURI(v1alpha1.ConnectionURIParameters{
					ProjectID: new("p-1"), Database: new("app db&pooled=true"), Role: new("app+1"),
				}),
			},
			want: want{
				exists:  true,
				ready:   corev1.ConditionUnknown,
				synced:  corev1.ConditionFalse,
				tested:  corev1.ConditionUnknown,
				message: "observe failed: cannot read the credentials from Neon: [HTTP Code: 404][Error Code: ] not found",
				calls:   []string{"GET /api/v2/projects/p-1/connection_uri?database_name=app+db%26pooled%3Dtrue&role_name=app%2B1&pooled=false"},
			},
		},
		"RolePassword": {
			args: args{
				kind:      rolepassword.Kind,
				mg:        rolePassword(),
				responses: map[string]string{revealPassword: `{"password":"p4ss"}`},
			},
			want: want{
				exists: true,
				ready:  corev1.ConditionTrue,
				synced: corev1.ConditionTrue,
				tested: corev1.ConditionUnknown,
				secret: map[string][]byte{"password": []byte("p4ss")},
				calls:  []string{revealPassword},
			},
		},
		"ClusterScopedRolePassword": {
			args: args{
				kind:      clusterrolepassword.Kind,
				mg:        clusterRolePassword(),
				responses: map[string]string{revealPassword: `{"password":"p4ss"}`},
			},
			want: want{
				exists: true,
				ready:  corev1.ConditionTrue,
				synced: corev1.ConditionTrue,
				tested: corev1.ConditionUnknown,
				secret: map[string][]byte{"password": []byte("p4ss")},
				calls:  []string{revealPassword},
			},
		},
		"UnderTest": {
			args: args{
				kind: rolepassword.Kind,
				mg: rolePassword(func(r *v1alpha1.RolePassword) {
					r.Annotations = map[string]string{ujresource.AnnotationKeyTestResource: "true"}
				}),
				responses: map[string]string{revealPassword: `{"password":"p4ss"}`},
			},
			want: want{
				exists: true,
				ready:  corev1.ConditionTrue,
				synced: corev1.ConditionTrue,
				tested: corev1.ConditionTrue,
				secret: map[string][]byte{"password": []byte("p4ss")},
				calls:  []string{revealPassword},
			},
		},
		"ObserveOnly": {
			args: args{
				kind: rolepassword.Kind,
				mg: rolePassword(func(r *v1alpha1.RolePassword) {
					r.Spec.ManagedResourceSpec = spec(xpv2.ManagementActionObserve)
				}),
				responses: map[string]string{revealPassword: `{"password":"p4ss"}`},
			},
			want: want{
				exists: true,
				ready:  corev1.ConditionTrue,
				synced: corev1.ConditionTrue,
				tested: corev1.ConditionUnknown,
				secret: map[string][]byte{"password": []byte("p4ss")},
				calls:  []string{revealPassword},
			},
		},
		"MissingArguments": {
			args: args{
				kind: rolepassword.Kind,
				mg: rolePassword(func(r *v1alpha1.RolePassword) {
					r.Spec.ForProvider.ProjectID = nil
					r.Spec.ForProvider.Name = nil
				}),
			},
			want: want{
				exists:  true,
				ready:   corev1.ConditionUnknown,
				synced:  corev1.ConditionFalse,
				tested:  corev1.ConditionUnknown,
				message: "observe failed: cannot read the credentials from Neon: missing in spec.forProvider: name, projectId",
			},
		},
		"NoValue": {
			args: args{
				kind:      rolepassword.Kind,
				mg:        rolePassword(),
				responses: map[string]string{revealPassword: `{}`},
			},
			want: want{
				exists:  true,
				ready:   corev1.ConditionUnknown,
				synced:  corev1.ConditionFalse,
				tested:  corev1.ConditionUnknown,
				message: `observe failed: Neon returned no value for "password"`,
				calls:   []string{revealPassword},
			},
		},
		"RealtimeSecret": {
			args: args{
				kind:      realtimesecret.Kind,
				mg:        newRealtimeSecret(),
				responses: map[string]string{realtimeSecret: `{"pending":false,"secret":"nrt_live_1"}`},
			},
			want: want{
				exists: true,
				ready:  corev1.ConditionTrue,
				synced: corev1.ConditionTrue,
				tested: corev1.ConditionUnknown,
				secret: map[string][]byte{"secret": []byte("nrt_live_1")},
				calls:  []string{realtimeSecret},
			},
		},
		"RealtimeSecretPending": {
			args: args{
				kind:      realtimesecret.Kind,
				mg:        newRealtimeSecret(),
				responses: map[string]string{realtimeSecret: `{"pending":true,"secret":"nrt_live_0"}`},
			},
			want: want{
				exists:  true,
				ready:   corev1.ConditionUnknown,
				synced:  corev1.ConditionFalse,
				tested:  corev1.ConditionUnknown,
				message: "observe failed: cannot read the credentials from Neon: Neon is still applying a change to Realtime, and the secret may change with it",
				calls:   []string{realtimeSecret},
			},
		},
		"Deleted": {
			args: args{
				kind: rolepassword.Kind,
				mg: rolePassword(func(r *v1alpha1.RolePassword) {
					r.DeletionTimestamp = &metav1.Time{Time: time.Now()}
					r.Finalizers = []string{managed.FinalizerName}
				}),
			},
			want: want{ready: corev1.ConditionUnknown, synced: corev1.ConditionUnknown,
				tested: corev1.ConditionUnknown},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			api := &neonAPI{responses: tc.args.responses}
			api.serve(t)
			kube := fake.NewClientBuilder().WithScheme(scheme).
				WithObjects(append(providerConfigs(), tc.args.mg)...).
				WithStatusSubresource(tc.args.mg).
				Build()

			r := managed.NewReconciler(&xpfake.Manager{Client: kube, Scheme: scheme}, resource.ManagedKind(tc.args.kind.GroupVersionKind),
				append(native.ReconcilerOptions(kube, resource.NewAPIFinalizer(kube, managed.FinalizerName), tc.args.kind.Read), managed.WithManagementPolicies())...)
			key := client.ObjectKeyFromObject(tc.args.mg)
			if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: key}); err != nil {
				t.Fatalf("Reconcile(...): %v", err)
			}

			mg := resource.MustCreateObject(tc.args.kind.GroupVersionKind, scheme).(resource.Managed)
			err := kube.Get(context.Background(), key, mg)
			if client.IgnoreNotFound(err) != nil {
				t.Fatal(err)
			}
			secret := &corev1.Secret{}
			if err := client.IgnoreNotFound(kube.Get(context.Background(), types.NamespacedName{Namespace: namespace, Name: "app"}, secret)); err != nil {
				t.Fatal(err)
			}
			got := want{
				exists:  err == nil,
				ready:   mg.GetCondition(xpv2.TypeReady).Status,
				synced:  mg.GetCondition(xpv2.TypeSynced).Status,
				message: mg.GetCondition(xpv2.TypeSynced).Message,
				tested:  mg.GetCondition(ujresource.UpToDateCondition().Type).Status,
				secret:  secret.Data,
				calls:   api.calls,
			}
			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(want{})); diff != "" {
				t.Errorf("Reconcile(...): -want, +got:\n%s", diff)
			}
		})
	}
}
