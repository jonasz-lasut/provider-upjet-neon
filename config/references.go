// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package config

import (
	"github.com/crossplane/upjet/v2/pkg/config"
)

const (
	resourceBranch   = "neon_branch"
	resourceBucket   = "neon_bucket"
	resourceDatabase = "neon_database"
	resourceEndpoint = "neon_endpoint"
	resourceFunction = "neon_function"
	resourceProject  = "neon_project"
	resourceRole     = "neon_role"

	// The extractors read the observed value, which is empty until Neon has
	// the referenced resource, so a reference waits for it. Read from the
	// spec, a name resolves before the resource exists, and Neon creates a
	// missing role that a JWKS URL names.
	extractName = `github.com/crossplane/upjet/v2/pkg/resource.ExtractParamPath("name",true)`
	extractSlug = `github.com/crossplane/upjet/v2/pkg/resource.ExtractParamPath("slug",true)`
)

// parentReferences are the arguments that name the project or the branch a
// resource belongs to, wherever they occur. The external name of a project or
// a branch is its Neon ID, which is the value these arguments take.
var parentReferences = map[string]config.Reference{
	"project_id": {TerraformName: resourceProject},
	"branch_id":  {TerraformName: resourceBranch},
}

// resourceReferences are the remaining references, keyed by Terraform
// resource name and argument. Arguments that take a name or a slug read it
// from the status of the referenced resource, because the external name of
// that resource is its composite Terraform ID.
var resourceReferences = map[string]map[string]config.Reference{
	"neon_auth": {
		"database_name": {TerraformName: resourceDatabase, Extractor: extractName},
	},
	resourceBranch: {
		"parent_id": {TerraformName: resourceBranch},
	},
	"neon_bucket_object": {
		"bucket": {TerraformName: resourceBucket, Extractor: extractName},
	},
	"neon_data_api": {
		"database_name": {TerraformName: resourceDatabase, Extractor: extractName},
	},
	resourceDatabase: {
		"owner_name": {TerraformName: resourceRole, Extractor: extractName},
	},
	"neon_jwks_url": {
		"role_names": {TerraformName: resourceRole, Extractor: extractName},
	},
	"neon_trigger": {
		"bucket_name":   {TerraformName: resourceBucket, Extractor: extractName},
		"function_slug": {TerraformName: resourceFunction, Extractor: extractSlug},
	},
}

// References adds the cross-resource references of a resource, for both the
// cluster-scoped and the namespaced provider.
func References() config.ResourceOption {
	return func(r *config.Resource) {
		for argument, reference := range parentReferences {
			if s, ok := r.TerraformResource.Schema[argument]; ok && (s.Required || s.Optional) {
				r.References[argument] = reference
			}
		}
		for argument, reference := range resourceReferences[r.Name] {
			r.References[argument] = reference
		}
	}
}
