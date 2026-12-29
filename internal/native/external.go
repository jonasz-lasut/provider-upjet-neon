// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: Apache-2.0

// Package native reconciles the kinds that cmd/generator/native generates from
// the ephemeral resources of the upstream provider. They read credentials Neon
// already has with the Neon SDK, and no part of Terraform is involved.
package native

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ujresource "github.com/crossplane/upjet/v2/pkg/resource"
	neon "github.com/kislerdm/neon-sdk-go"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/jonasz-lasut/provider-upjet-neon/internal/clients"
)

const (
	errNewClient          = "cannot create a Neon client"
	errRead               = "cannot read the credentials from Neon"
	errFmtNoValue         = "Neon returned no value for %q"
	errFmtMissingArgument = "missing in spec.forProvider: %s"
)

// ReadFn reads the credentials of a managed resource from Neon.
type ReadFn func(c *neon.Client, mg resource.Managed) (managed.ConnectionDetails, error)

type connector struct {
	kube client.Client
	read ReadFn
}

// Connect reads the API key from the ProviderConfig of the managed resource.
func (c *connector) Connect(ctx context.Context, mg resource.Managed) (managed.ExternalClient, error) {
	key, err := clients.APIKey(ctx, c.kube, mg)
	if err != nil {
		return nil, err
	}
	return &external{key: key, read: c.read}, nil
}

// external creates, changes and deletes nothing in Neon, so Observe does all
// the work.
type external struct {
	key  string
	read ReadFn
}

func (e *external) Observe(ctx context.Context, mg resource.Managed) (managed.ExternalObservation, error) {
	if meta.WasDeleted(mg) {
		return managed.ExternalObservation{}, nil
	}
	c, err := neon.NewClient(neon.Config{Key: e.key, HTTPClient: httpClient{ctx: ctx}})
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, errNewClient)
	}
	details, err := e.read(c, mg)
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, errRead)
	}
	for key, value := range details {
		if len(value) == 0 {
			return managed.ExternalObservation{}, errors.Errorf(errFmtNoValue, key)
		}
	}
	mg.SetConditions(xpv2.Available())
	// uptest waits for the condition this sets on a resource under test.
	ujresource.SetUpToDateCondition(mg, true)
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true, ConnectionDetails: details}, nil
}

func (e *external) Create(context.Context, resource.Managed) (managed.ExternalCreation, error) {
	return managed.ExternalCreation{}, nil
}

func (e *external) Update(context.Context, resource.Managed) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, nil
}

func (e *external) Delete(context.Context, resource.Managed) (managed.ExternalDelete, error) {
	return managed.ExternalDelete{}, nil
}

func (e *external) Disconnect(context.Context) error { return nil }

// httpClient sends the requests of the Neon SDK, whose methods take no
// context, with the context of the reconcile.
type httpClient struct {
	ctx context.Context
}

func (c httpClient) Do(req *http.Request) (*http.Response, error) {
	return http.DefaultClient.Do(req.WithContext(c.ctx)) //nolint:gosec // the host is a constant of the SDK
}

// CheckRequired returns an error that names the arguments without a value. The
// API server can't refuse them, because a reference may set the value later.
func CheckRequired(arguments map[string]*string) error {
	var missing []string
	for _, name := range slices.Sorted(maps.Keys(arguments)) {
		if v := arguments[name]; v == nil || *v == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return errors.Errorf(errFmtMissingArgument, strings.Join(missing, ", "))
	}
	return nil
}
