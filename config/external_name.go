// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package config

import (
	"sort"

	"github.com/crossplane/upjet/v2/pkg/config"
)

// A placeholder stands in for an identifier Neon has not assigned yet. upjet
// reads a resource before it creates it, and the upstream provider looks the
// resource up by this value, so each placeholder has the shape of a real
// identifier and names no object.
const (
	placeholderAPIKeyID    = "0"
	placeholderProjectID   = "crossplane-placeholder-00000000"
	placeholderBranchID    = "br-crossplane-placeholder-00000000"
	placeholderEndpointID  = "ep-crossplane-placeholder-00000000"
	placeholderSnapshotID  = "snap-crossplane-placeholder-00000000"
	placeholderOpaqueToken = "crossplane-placeholder"
	// Neon rejects an OAuth client ID that isn't alphanumeric.
	placeholderOAuthClientID = "crossplaneplaceholder"
)

// terraformPluginSDKExternalNameConfigs stays empty: the upstream provider
// implements no resource with terraform-plugin-sdk/v2.
var terraformPluginSDKExternalNameConfigs = map[string]config.ExternalName{}

// terraformPluginFrameworkExternalNameConfigs contains the external name
// configuration of every generated resource, keyed by Terraform resource
// name. Listing a resource here is what makes the generator emit it.
//
// The upstream provider finds a resource in one of two ways, and the external
// name follows from it:
//
//   - by an identifier Neon assigns on create. The external name is that
//     identifier, and a placeholder takes its place until it exists.
//   - by required arguments such as the project, the branch and a name. The
//     external name is the Terraform ID the upstream provider composes from
//     them, which is also the ID "terraform import" takes.
var terraformPluginFrameworkExternalNameConfigs = map[string]config.ExternalName{
	// Identified by an attribute Neon assigns.
	"neon_api_key":            config.FrameworkResourceWithComputedIdentifier("id", placeholderAPIKeyID),
	"neon_auth_oauth_client":  config.FrameworkResourceWithComputedIdentifier("client_id", placeholderOAuthClientID),
	"neon_branch":             config.FrameworkResourceWithComputedIdentifier("id", placeholderBranchID),
	"neon_endpoint":           config.FrameworkResourceWithComputedIdentifier("id", placeholderEndpointID),
	"neon_org_api_key":        config.FrameworkResourceWithComputedIdentifier("id", placeholderAPIKeyID),
	"neon_project":            config.FrameworkResourceWithComputedIdentifier("id", placeholderProjectID),
	"neon_service_credential": config.FrameworkResourceWithComputedIdentifier("token_id", placeholderOpaqueToken),
	"neon_snapshot":           config.FrameworkResourceWithComputedIdentifier("snapshot_id", placeholderSnapshotID),
	"neon_trigger":            config.FrameworkResourceWithComputedIdentifier("trigger_id", placeholderOpaqueToken),

	// Identified by required arguments.
	"neon_auth":                     config.IdentifierFromProvider,
	"neon_auth_oauth_provider":      config.IdentifierFromProvider,
	"neon_auth_oauth_server":        config.IdentifierFromProvider,
	"neon_auth_trusted_domain":      config.IdentifierFromProvider,
	"neon_branch_realtime":          config.IdentifierFromProvider,
	"neon_bucket":                   config.IdentifierFromProvider,
	"neon_bucket_object":            config.IdentifierFromProvider,
	"neon_custom_branch_domain":     config.IdentifierFromProvider,
	"neon_data_api":                 config.IdentifierFromProvider,
	"neon_database":                 config.IdentifierFromProvider,
	"neon_function":                 config.IdentifierFromProvider,
	"neon_org_member_role":          config.IdentifierFromProvider,
	"neon_org_spending_limit":       config.IdentifierFromProvider,
	"neon_project_member_role":      config.IdentifierFromProvider,
	"neon_project_permission":       config.IdentifierFromProvider,
	"neon_role":                     config.IdentifierFromProvider,
	"neon_vpc_endpoint_assignment":  config.IdentifierFromProvider,
	"neon_vpc_endpoint_restriction": config.IdentifierFromProvider,

	// Found by its ID in the list of the project's JWKS URLs, so an empty ID
	// before create matches nothing and needs no placeholder.
	"neon_jwks_url": config.IdentifierFromProvider,

	"neon_branch_backup_schedule": identifierFromParameters("{{ .parameters.project_id }}/{{ .parameters.branch_id }}"),
}

// identifierFromParameters composes the Terraform ID from arguments. It's for
// a resource that Neon has before the provider creates it, such as the backup
// schedule of a branch: the first read finds the resource, and an upstream
// Read that keeps the ID of the state it's given returns none. Such a
// resource is updated and never created, so use this only when the upstream
// Update does everything the upstream Create does. The template must produce
// the ID the upstream Create sets.
func identifierFromParameters(template string) config.ExternalName {
	e := config.TemplatedStringAsIdentifier("", template)
	e.DisableNameInitializer = true
	return e
}

// ExternalNameConfigurations applies the external name configuration of every
// listed resource and sets its API version to v1alpha1.
func ExternalNameConfigurations() config.ResourceOption {
	return func(r *config.Resource) {
		e, configured := terraformPluginFrameworkExternalNameConfigs[r.Name]
		if !configured {
			e, configured = terraformPluginSDKExternalNameConfigs[r.Name]
		}
		if !configured {
			return
		}
		r.ExternalName = e
		r.Version = versionV1Alpha1
	}
}

// terraformPluginSDKResourceList returns the list of resources generated with
// the terraform-plugin-sdk/v2 client, anchored for the include-list regex.
func terraformPluginSDKResourceList() []string {
	return resourceList(terraformPluginSDKExternalNameConfigs)
}

// terraformPluginFrameworkResourceList returns the list of resources
// generated with the terraform-plugin-framework client, anchored for the
// include-list regex.
func terraformPluginFrameworkResourceList() []string {
	return resourceList(terraformPluginFrameworkExternalNameConfigs)
}

func resourceList(t map[string]config.ExternalName) []string {
	l := make([]string, 0, len(t))
	for name := range t {
		// $ is added to match the exact string since the format is regex.
		l = append(l, name+"$")
	}
	sort.Strings(l)
	return l
}
