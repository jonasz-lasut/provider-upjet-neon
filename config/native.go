// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package config

import (
	"maps"
	"path"
	"strings"

	"github.com/crossplane/upjet/v2/pkg/config"
)

// A NativeKind is a kind upjet has no part in: cmd/generator/native generates
// its types and controllers, and internal/native reads its values from Neon.
type NativeKind struct {
	Group string
	Kind  string
	// References are the cross-resource references of its arguments. The
	// ones in parentReferences are added on their own.
	References map[string]config.Reference
}

// NativeKinds are the kinds generated from the ephemeral resources of the
// upstream provider, keyed by the name of the ephemeral resource.
var NativeKinds = map[string]NativeKind{
	"neon_branch_realtime_secret": {Group: groupBranch, Kind: "RealtimeSecret"},
	"neon_connection_uri": {
		Group: groupBranch,
		Kind:  "ConnectionURI",
		References: map[string]config.Reference{
			"database":    {TerraformName: resourceDatabase, Extractor: extractName},
			"endpoint_id": {TerraformName: resourceEndpoint},
			"role":        {TerraformName: resourceRole, Extractor: extractName},
		},
	},
	"neon_role": {
		Group: groupBranch,
		Kind:  "RolePassword",
		References: map[string]config.Reference{
			"name": {TerraformName: resourceRole, Extractor: extractName},
		},
	},
}

// PackageName returns the name of the controller package of the kind.
func (k NativeKind) PackageName() string {
	return strings.ToLower(k.Kind)
}

// Reference returns the cross-resource reference of an argument.
func (k NativeKind) Reference(argument string) (config.Reference, bool) {
	if r, ok := k.References[argument]; ok {
		return r, true
	}
	r, ok := parentReferences[argument]
	return r, ok
}

// basePackages adds the controllers of the native kinds to the ones upjet
// starts and doesn't generate.
func basePackages() config.BasePackages {
	base := config.DefaultBasePackages
	base.ControllerMap = maps.Clone(base.ControllerMap)
	for _, k := range NativeKinds {
		base.ControllerMap[path.Join(k.Group, k.PackageName())] = k.Group
	}
	return base
}
