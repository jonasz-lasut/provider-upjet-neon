// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: Apache-2.0

package native

import (
	"context"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/event"
	xpfeature "github.com/crossplane/crossplane-runtime/v2/pkg/feature"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/ratelimiter"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/crossplane-runtime/v2/pkg/statemetrics"
	"github.com/crossplane/upjet/v2/pkg/controller"
	"github.com/crossplane/upjet/v2/pkg/controller/handler"
	"github.com/crossplane/upjet/v2/pkg/reconciler/reconciliationpolicy"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/jonasz-lasut/provider-upjet-neon/internal/clients"
	"github.com/jonasz-lasut/provider-upjet-neon/internal/features"
)

const errStateMetrics = "cannot register the state metrics recorder"

// A Kind is what a generated controller knows about the kind it reconciles.
type Kind struct {
	GroupVersionKind schema.GroupVersionKind
	Object           client.Object
	List             resource.ManagedList
	Read             ReadFn
}

// SetupGated adds the controller of a kind once its CRD is established.
func SetupGated(mgr ctrl.Manager, o controller.Options, k Kind) error {
	o.Gate.Register(func() {
		if err := Setup(mgr, o, k); err != nil {
			mgr.GetLogger().Error(err, "unable to setup reconciler", "gvk", k.GroupVersionKind.String())
		}
	}, k.GroupVersionKind)
	return nil
}

// Setup adds the controller of a kind. It has the options of the controllers
// upjet generates, apart from those that concern Terraform.
func Setup(mgr ctrl.Manager, o controller.Options, k Kind) error {
	name := managed.ControllerName(k.GroupVersionKind.String())
	rl := reconciliationpolicy.NewExponentialFailureRateLimiter(time.Second, 60*time.Second)
	finalizer := reconciliationpolicy.NewFinalizer(
		resource.NewAPIFinalizer(mgr.GetClient(), managed.FinalizerName),
		reconciliationpolicy.WithFinalizerRateLimiter(rl),
	)
	opts := append(reconcilerOptions(mgr.GetClient(), finalizer, k.Read),
		managed.WithLogger(o.Logger.WithValues("controller", name)),
		managed.WithRecorder(event.NewAPIRecorder(mgr.GetEventRecorderFor(name))), //nolint:staticcheck // the recorder the generated controllers use
		managed.WithTimeout(3*time.Minute),
		managed.WithPollInterval(o.PollInterval),
	)
	if o.PollJitter != 0 {
		opts = append(opts, managed.WithPollJitterHook(o.PollJitter))
	}
	if o.Features.Enabled(features.EnableBetaManagementPolicies) {
		opts = append(opts, managed.WithManagementPolicies())
	}
	if o.Features.Enabled(xpfeature.EnableAlphaChangeLogs) {
		opts = append(opts, managed.WithChangeLogger(o.ChangeLogOptions.ChangeLogger))
	}
	if o.MetricOptions != nil {
		opts = append(opts, managed.WithMetricRecorder(o.MetricOptions.MRMetrics))
		if err := addStateMetrics(mgr, o, k); err != nil {
			return err
		}
	}

	co := o.ForControllerRuntime()
	co.RateLimiter = rl
	r := managed.NewReconciler(mgr, resource.ManagedKind(k.GroupVersionKind), opts...)
	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		WithOptions(co).
		WithEventFilter(resource.DesiredStateChanged()).
		Watches(k.Object, handler.NewEventHandler(
			handler.WithDefaultRateLimiter(rl),
			handler.WithLogger(o.Logger.WithValues("gvk", k.GroupVersionKind)),
		)).
		Complete(reconciliationpolicy.NewReconciler(
			ratelimiter.NewReconciler(name, r, o.GlobalRateLimiter),
			mgr,
			k.GroupVersionKind,
			reconciliationpolicy.WithRateLimiter(rl),
			reconciliationpolicy.WithSource(clients.ReconciliationPolicy),
		))
}

func addStateMetrics(mgr ctrl.Manager, o controller.Options, k Kind) error {
	if o.MetricOptions.MRStateMetrics == nil {
		return nil
	}
	return errors.Wrap(mgr.Add(statemetrics.NewMRStateRecorder(
		mgr.GetClient(), o.Logger, o.MetricOptions.MRStateMetrics, k.List, o.MetricOptions.PollStateMetricInterval,
	)), errStateMetrics)
}

// reconcilerOptions are the options every managed reconciler of this package
// needs to work.
func reconcilerOptions(kube client.Client, finalizer resource.Finalizer, read ReadFn) []managed.ReconcilerOption {
	return []managed.ReconcilerOption{
		managed.WithExternalConnector(&connector{kube: kube, read: read}),
		managed.WithFinalizer(finalizer),
		managed.WithInitializers(finalizerInitializer(finalizer)),
	}
}

// finalizerInitializer adds the finalizer before the resource is observed. The
// reconciler adds it afterwards, and the update that adds it replaces the
// observed status with the stored one. A resource that is created gets its
// status from the reconcile that follows. These resources exist from the
// start, so they would become ready only at the next poll.
func finalizerInitializer(finalizer resource.Finalizer) managed.Initializer {
	return managed.InitializerFn(func(ctx context.Context, mg resource.Managed) error {
		if meta.WasDeleted(mg) {
			return nil
		}
		return finalizer.AddFinalizer(ctx, mg)
	})
}
