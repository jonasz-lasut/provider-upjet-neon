// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	diffv1alpha1 "github.com/crossplane/upjet/v2/proto/diff/v1alpha1"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"

	"github.com/jonasz-lasut/provider-upjet-neon/config"
)

const (
	clusterProject = `
apiVersion: project.neon.crossplane.io/v1alpha1
kind: Project
metadata:
  name: example-project
spec:
  forProvider:
    name: example-project
    regionId: aws-us-east-2
  providerConfigRef:
    name: default
`

	// A namespaced resource in a namespace of its own. No provider
	// configuration is supplied with it: the offline setup reads none.
	namespacedBranch = `
apiVersion: branch.neon.m.crossplane.io/v1alpha1
kind: Branch
metadata:
  name: example-branch
  namespace: team-a
spec:
  forProvider:
    name: example-branch
    projectId: example-project-00000000
  providerConfigRef:
    kind: ClusterProviderConfig
    name: default
`

	// A role as the provider leaves it once it exists, written from the
	// schema of the upstream provider: its Terraform ID is the project, the
	// branch and the name.
	observedRole = `
apiVersion: branch.neon.crossplane.io/v1alpha1
kind: Role
metadata:
  name: examplerole
  annotations:
    crossplane.io/external-name: example-project-00000000/br-example-branch-00000000/examplerole
spec:
  forProvider:
    branchId: br-example-branch-00000000
    name: examplerole
    projectId: example-project-00000000
  providerConfigRef:
    name: default
status:
  atProvider:
    branchId: br-example-branch-00000000
    id: example-project-00000000/br-example-branch-00000000/examplerole
    name: examplerole
    projectId: example-project-00000000
    protected: false
`

	// A function as the provider leaves it once version 1.0.0 is deployed.
	// Neon doesn't return the path of the archive, so the observed one is the
	// path the function was last deployed from.
	observedFunction = `
apiVersion: functions.neon.crossplane.io/v1alpha1
kind: Function
metadata:
  name: example-function
  annotations:
    crossplane.io/external-name: example-project-00000000/br-example-branch-00000000/hello
spec:
  forProvider:
    branchId: br-example-branch-00000000
    name: example-function
    projectId: example-project-00000000
    runtime: nodejs24
    slug: hello
    zipFilePath: /functions/hello/1.0.0.zip
  providerConfigRef:
    name: default
status:
  atProvider:
    branchId: br-example-branch-00000000
    id: example-project-00000000/br-example-branch-00000000/hello
    name: example-function
    projectId: example-project-00000000
    runtime: nodejs24
    slug: hello
    zipFilePath: /functions/hello/1.0.0.zip
`
)

// A diffHarness plans managed resources with the diff gRPC server, which is
// what a client of `internal diff-server` sees.
type diffHarness struct {
	plans diffv1alpha1.PlanServiceClient
}

func newDiffHarness(t *testing.T) *diffHarness {
	t.Helper()
	ctx := context.Background()
	clusterProvider, err := config.GetProvider(ctx)
	if err != nil {
		t.Fatalf("cannot initialize the cluster-scoped provider configuration: %v", err)
	}
	namespacedProvider, err := config.GetProviderNamespaced(ctx)
	if err != nil {
		t.Fatalf("cannot initialize the namespaced provider configuration: %v", err)
	}
	// newDiffServer takes the process offline.
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	server, scheme, err := newDiffServer(logging.NewNopLogger(), clusterProvider, namespacedProvider)
	if err != nil {
		t.Fatalf("cannot initialize the diff gRPC server: %v", err)
	}

	// macOS limits a socket path to 104 bytes, which t.TempDir can exceed.
	dir, err := os.MkdirTemp("", "diff")
	if err != nil {
		t.Fatalf("cannot create the socket directory: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) }) //nolint:errcheck // best effort cleanup of a temporary directory
	socket := filepath.Join(dir, "diff.sock")

	serveCtx, cancel := context.WithCancel(ctx)
	served := make(chan error, 1)
	go func() { served <- server.Serve(serveCtx, "unix", socket, scheme) }()
	t.Cleanup(func() {
		cancel()
		if err := <-served; err != nil {
			t.Errorf("the diff gRPC server failed: %v", err)
		}
	})

	conn, err := grpc.NewClient("unix://"+socket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("cannot connect to the diff gRPC server: %v", err)
	}
	t.Cleanup(func() { conn.Close() }) //nolint:errcheck // the test is over
	return &diffHarness{plans: diffv1alpha1.NewPlanServiceClient(conn)}
}

// plan asks the diff gRPC server for the plan that takes actual to desired.
// An empty actual manifest is a resource that doesn't exist yet.
func (h *diffHarness) plan(t *testing.T, desired, actual string) (*diffv1alpha1.PlanResponse, error) {
	t.Helper()
	request := &diffv1alpha1.PlanRequest{
		DesiredResource: asStruct(t, desired),
		ActualResource:  asStruct(t, actual),
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return h.plans.Plan(ctx, request, grpc.WaitForReady(true))
}

// collectionIndex matches the index of a collection element in a field path.
// A set element is indexed by a hash of its content, so indices are rendered
// as [*].
var collectionIndex = regexp.MustCompile(`\[\d+\]`)

// renderChanges renders the changes of a plan as field to
// "actual -> planned". With declaredOnly it leaves out the values the
// Terraform provider plans for fields the desired resource doesn't set.
func renderChanges(response *diffv1alpha1.PlanResponse, declaredOnly bool) map[string]string {
	changes := map[string]string{}
	for _, c := range response.GetChanges() {
		if declaredOnly && c.GetOrigin() != diffv1alpha1.Origin_ORIGIN_DESIRED_STATE {
			continue
		}
		change := renderFieldValue(c.GetActual()) + " -> " + renderFieldValue(c.GetPlanned())
		if c.GetRequiresReplace() {
			change += " (requires replace)"
		}
		changes[collectionIndex.ReplaceAllString(c.GetField(), "[*]")] = change
	}
	if len(changes) == 0 {
		return nil
	}
	return changes
}

func renderFieldValue(v *diffv1alpha1.FieldValue) string {
	switch {
	case v == nil:
		return "<unset>"
	case v.GetValue() != nil:
		if number, ok := v.GetValue().AsInterface().(float64); ok {
			return strconv.FormatFloat(number, 'f', -1, 64)
		}
		return fmt.Sprintf("%v", v.GetValue().AsInterface())
	default:
		return v.GetAbsence().String()
	}
}

// asStruct converts a manifest into the protobuf Struct a plan request holds.
// An empty manifest converts to nil.
func asStruct(t *testing.T, manifest string) *structpb.Struct {
	t.Helper()
	if strings.TrimSpace(manifest) == "" {
		return nil
	}
	encoded, err := yaml.ToJSON([]byte(manifest))
	if err != nil {
		t.Fatalf("cannot convert the manifest to JSON: %v", err)
	}
	s := &structpb.Struct{}
	if err := s.UnmarshalJSON(encoded); err != nil {
		t.Fatalf("cannot convert the manifest to a protobuf Struct: %v", err)
	}
	return s
}

func TestDiffServerPlan(t *testing.T) {
	h := newDiffHarness(t)

	type args struct {
		desired string
		actual  string
	}
	type want struct {
		action  diffv1alpha1.Action
		changes map[string]string
	}
	cases := map[string]struct {
		args args
		want want
	}{
		"CreateClusterScoped": {
			args: args{desired: clusterProject},
			want: want{
				action: diffv1alpha1.Action_ACTION_CREATE,
				changes: map[string]string{
					"spec.forProvider.name":     "<unset> -> example-project",
					"spec.forProvider.regionId": "<unset> -> aws-us-east-2",
				},
			},
		},
		"CreateNamespaced": {
			args: args{desired: namespacedBranch},
			want: want{
				action: diffv1alpha1.Action_ACTION_CREATE,
				changes: map[string]string{
					"spec.forProvider.name":      "<unset> -> example-branch",
					"spec.forProvider.projectId": "<unset> -> example-project-00000000",
				},
			},
		},
		"UpToDate": {
			args: args{desired: observedRole, actual: observedRole},
			want: want{action: diffv1alpha1.Action_ACTION_NO_OP},
		},
		"ReplaceOnRename": {
			args: args{
				desired: strings.Replace(observedRole, "    name: examplerole\n    projectId", "    name: renamedrole\n    projectId", 1),
				actual:  observedRole,
			},
			want: want{
				action:  diffv1alpha1.Action_ACTION_REPLACE,
				changes: map[string]string{"spec.forProvider.name": "examplerole -> renamedrole (requires replace)"},
			},
		},
		"UpToDateFunction": {
			args: args{desired: observedFunction, actual: observedFunction},
			want: want{action: diffv1alpha1.Action_ACTION_NO_OP},
		},
		// The diff server redacts by the schema of the upstream provider,
		// which marks the path sensitive.
		"UpdateOnNewFunctionArchivePath": {
			args: args{
				desired: strings.Replace(observedFunction, "1.0.0.zip", "1.1.0.zip", 1),
				actual:  observedFunction,
			},
			want: want{
				action:  diffv1alpha1.Action_ACTION_UPDATE,
				changes: map[string]string{"spec.forProvider.zipFilePath": "ABSENCE_SENSITIVE -> ABSENCE_SENSITIVE"},
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			response, err := h.plan(t, tc.args.desired, tc.args.actual)
			if err != nil {
				t.Fatalf("Plan(...): %v", err)
			}
			if diff := cmp.Diff(tc.want.action.String(), response.GetAction().String()); diff != "" {
				t.Errorf("Plan(...): unexpected action, -want +got:\n%s", diff)
			}
			// A create also plans the defaults of the Terraform provider,
			// which a new release of it may change.
			declaredOnly := tc.args.actual == ""
			if diff := cmp.Diff(tc.want.changes, renderChanges(response, declaredOnly)); diff != "" {
				t.Errorf("Plan(...): unexpected changes, -want +got:\n%s\nfull response: %s", diff, protojson.Format(response))
			}
		})
	}
}

var documentSeparator = regexp.MustCompile(`(?m)^---\s*$`)

// kindsWithoutPlan maps the kinds the diff server can't plan, as
// "<group>/<kind>", to the code it answers with.
var kindsWithoutPlan = map[string]codes.Code{
	// The upstream plan modifier calls the Neon API with the configured
	// arguments, and the diff server blocks the request.
	"project/MemberRole": codes.FailedPrecondition,
	// upjet doesn't know the native kinds.
	"branch/ConnectionURI":  codes.NotFound,
	"branch/RealtimeSecret": codes.NotFound,
	"branch/RolePassword":   codes.NotFound,
}

// TestExamplesPlanAsCreate plans every managed resource in examples/ as a
// resource that doesn't exist yet.
func TestExamplesPlanAsCreate(t *testing.T) {
	h := newDiffHarness(t)
	files, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", "*", "v1alpha1", "*.yaml"))
	if err != nil {
		t.Fatalf("cannot list the examples: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no examples found")
	}
	for _, file := range files {
		content, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			t.Fatalf("cannot read %s: %v", file, err)
		}
		scope := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(file))))
		for i, document := range documentSeparator.Split(string(content), -1) {
			u := &unstructured.Unstructured{}
			if err := yaml.Unmarshal([]byte(document), &u.Object); err != nil {
				t.Fatalf("%s: cannot decode a document: %v", file, err)
			}
			if !strings.HasSuffix(u.GroupVersionKind().Group, "crossplane.io") {
				continue
			}
			group, _, _ := strings.Cut(u.GroupVersionKind().Group, ".")
			name := fmt.Sprintf("%s/%s/%s/%d", scope, group, strings.TrimSuffix(filepath.Base(file), ".yaml"), i)
			t.Run(name, func(t *testing.T) {
				response, err := h.plan(t, document, "")
				if code, ok := kindsWithoutPlan[group+"/"+u.GetKind()]; ok {
					if diff := cmp.Diff(code.String(), status.Code(err).String()); diff != "" {
						t.Errorf("unexpected status code, -want +got:\n%s", diff)
					}
					return
				}
				if err != nil {
					t.Fatalf("cannot plan: %v", err)
				}
				if diff := cmp.Diff(diffv1alpha1.Action_ACTION_CREATE.String(), response.GetAction().String()); diff != "" {
					t.Errorf("unexpected plan action, -want +got:\n%s", diff)
				}
			})
		}
	}
}
