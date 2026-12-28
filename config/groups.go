// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package config

import (
	"github.com/crossplane/upjet/v2/pkg/config"
)

// API groups, one per Neon product area.
const (
	groupAccount      = "account"
	groupAuth         = "auth"
	groupBranch       = "branch"
	groupDataAPI      = "dataapi"
	groupFunctions    = "functions"
	groupOrganization = "organization"
	groupProject      = "project"
	groupStorage      = "storage"
)

// GroupKindOverrides sets the group and kind of every resource listed in
// GroupMap.
func GroupKindOverrides() config.ResourceOption {
	return func(r *config.Resource) {
		if f, ok := GroupMap[r.Name]; ok {
			r.ShortGroup, r.Kind = f(r.Name)
		}
	}
}

// GroupKindCalculator returns the group and kind of a Terraform resource.
type GroupKindCalculator func(resource string) (string, string)

// KnownGroupKind returns a GroupKindCalculator that assigns the given static
// group and kind regardless of the resource name.
func KnownGroupKind(group, kind string) GroupKindCalculator {
	return func(string) (string, string) { return group, kind }
}

// GroupMap lists the group and kind of every generated resource. upjet would
// otherwise derive the group from the first word after the resource prefix,
// which splits one product area over several groups.
var GroupMap = map[string]GroupKindCalculator{
	"neon_api_key": KnownGroupKind(groupAccount, "APIKey"),

	"neon_auth":                KnownGroupKind(groupAuth, "Auth"),
	"neon_auth_oauth_client":   KnownGroupKind(groupAuth, "OAuthClient"),
	"neon_auth_oauth_provider": KnownGroupKind(groupAuth, "OAuthProvider"),
	"neon_auth_oauth_server":   KnownGroupKind(groupAuth, "OAuthServer"),
	"neon_auth_trusted_domain": KnownGroupKind(groupAuth, "TrustedDomain"),

	"neon_branch":                 KnownGroupKind(groupBranch, "Branch"),
	"neon_branch_backup_schedule": KnownGroupKind(groupBranch, "BackupSchedule"),
	"neon_branch_realtime":        KnownGroupKind(groupBranch, "Realtime"),
	"neon_custom_branch_domain":   KnownGroupKind(groupBranch, "CustomDomain"),
	"neon_database":               KnownGroupKind(groupBranch, "Database"),
	"neon_endpoint":               KnownGroupKind(groupBranch, "Endpoint"),
	"neon_role":                   KnownGroupKind(groupBranch, "Role"),
	"neon_service_credential":     KnownGroupKind(groupBranch, "ServiceCredential"),
	"neon_snapshot":               KnownGroupKind(groupBranch, "Snapshot"),

	"neon_data_api": KnownGroupKind(groupDataAPI, "DataAPI"),
	"neon_jwks_url": KnownGroupKind(groupDataAPI, "JWKSURL"),

	"neon_function": KnownGroupKind(groupFunctions, "Function"),
	"neon_trigger":  KnownGroupKind(groupFunctions, "Trigger"),

	"neon_org_api_key":             KnownGroupKind(groupOrganization, "APIKey"),
	"neon_org_member_role":         KnownGroupKind(groupOrganization, "MemberRole"),
	"neon_org_spending_limit":      KnownGroupKind(groupOrganization, "SpendingLimit"),
	"neon_vpc_endpoint_assignment": KnownGroupKind(groupOrganization, "VPCEndpointAssignment"),

	"neon_project":                  KnownGroupKind(groupProject, "Project"),
	"neon_project_member_role":      KnownGroupKind(groupProject, "MemberRole"),
	"neon_project_permission":       KnownGroupKind(groupProject, "Permission"),
	"neon_vpc_endpoint_restriction": KnownGroupKind(groupProject, "VPCEndpointRestriction"),

	"neon_bucket":        KnownGroupKind(groupStorage, "Bucket"),
	"neon_bucket_object": KnownGroupKind(groupStorage, "BucketObject"),
}
