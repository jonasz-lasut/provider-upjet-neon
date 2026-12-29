// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package config

import (
	"github.com/crossplane/upjet/v2/pkg/config"
)

const (
	argumentZipFilePath = "zip_file_path"

	descriptionZipFilePath = "Path of the function's ZIP archive in the file system of the provider pod, " +
		"for example `/functions/hello/1.0.0.zip`. The archive has to be mounted into the provider pod: " +
		"see docs/functions.md in the provider repository. " +
		"Required on create. Changing it deploys the function again."
)

// FunctionArchivePath generates zip_file_path of neon_function as an ordinary
// field. The upstream provider marks it sensitive, which upjet turns into a
// Secret reference. The value is a path in the provider pod and no secret,
// and an admission policy can only restrict the path when it's in the spec.
func FunctionArchivePath() config.ResourceOption {
	return func(r *config.Resource) {
		if r.Name != resourceFunction {
			return
		}
		s := r.TerraformResource.Schema[argumentZipFilePath]
		s.Sensitive = false
		s.Description = descriptionZipFilePath
		// upjet joins the scraped description and the one of the schema
		// unless they're the same.
		r.MetaResource.ArgumentDocs[argumentZipFilePath] = descriptionZipFilePath
	}
}
