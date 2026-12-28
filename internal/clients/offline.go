// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package clients

import (
	"context"
	"net/http"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/diffserver"
	"github.com/crossplane/upjet/v2/pkg/terraform"
	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	// offlineAPIKey stands in for the credentials of a ProviderConfig. It is
	// never sent: the offline transport refuses every request.
	offlineAPIKey = "napi_offline_diff_server_placeholder" //nolint:gosec // a placeholder, never sent

	errFmtOfflineRequestBlocked = "the offline diff server blocked an outbound request (%s %s): computing this diff requires calling the Neon API, which is not possible offline"
)

// OfflineTerraformSetupBuilder returns a Terraform setup that configures the
// Neon Terraform provider without credentials. Use it in the diff server only,
// together with EnableOfflineHTTPTransport.
//
// The ProviderConfig of the resource is not read. It holds nothing but the
// credentials, and the provider block needs a key to be configured at all, so
// a placeholder takes its place.
func OfflineTerraformSetupBuilder(fwProvider fwprovider.Provider) terraform.SetupFn {
	return func(context.Context, client.Client, resource.Managed) (terraform.Setup, error) {
		return terraform.Setup{
			Configuration:     map[string]any{keyAPIKey: offlineAPIKey},
			FrameworkProvider: fwProvider,
		}, nil
	}
}

// EnableOfflineHTTPTransport makes every request through http.DefaultTransport
// fail, for the rest of the process. The Neon Terraform provider builds its
// API client on http.DefaultTransport when it is configured, and has no option
// for another transport, so this is what keeps a plan that needs the API from
// reaching it.
//
// Call it in a process that only serves diffs, before the first plan. A
// process that reconciles must never call it.
func EnableOfflineHTTPTransport() {
	http.DefaultTransport = offlineTransport{}
}

type offlineTransport struct{}

func (offlineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return nil, diffserver.NewDiffComputationNotSupportedError(errors.Errorf(errFmtOfflineRequestBlocked, req.Method, req.URL.Host+req.URL.Path))
}
