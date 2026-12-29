// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: Apache-2.0

// Package native generates the kinds of config.NativeKinds from the ephemeral
// resources of the upstream provider: the API types and the controllers of
// both scopes, and the arguments and credentials internal/native works with.
package native

import (
	"context"
	"maps"
	"path"
	"slices"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
	"github.com/crossplane/upjet/v2/pkg/types/name"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/jonasz-lasut/provider-upjet-neon/config"
)

const (
	errFmtUnsupported      = "cannot generate a kind from the ephemeral resource %q"
	errFmtNoUpstream       = "config.NativeKinds has %q, which the upstream provider doesn't have"
	errNoKind              = "it has no group and kind: add it to config.NativeKinds"
	errRenews              = "it has to be renewed or closed, which internal/native doesn't do"
	errFmtSchema           = "cannot get its schema: %v"
	errBlocks              = "it has nested blocks, and only string attributes are supported"
	errFmtType             = "the attribute %q isn't a string, and only string attributes are supported"
	errFmtSensitive        = "the argument %q is sensitive, and internal/native reads no Secret"
	errFmtNotSensitive     = "the attribute %q is computed and not sensitive, and the kind has no status.atProvider"
	errFmtUnusedReference  = "config.NativeKinds has a reference for %q, which isn't an argument"
	errFmtUnknownReference = "the reference of %q names %q, which has no group and kind"
)

// A kind is what the templates render.
type kind struct {
	config.NativeKind
	Arguments   []attribute
	Credentials []attribute
}

// An attribute of an ephemeral resource. Its Name is the Terraform one.
type attribute struct {
	Name        string
	GoName      string
	JSONName    string
	Description string
	Required    bool
	Reference   *reference
}

// A reference of an argument to another kind of this provider.
type reference struct {
	Group     string
	Kind      string
	Extractor string
}

// Generate writes the native kinds to the repository in rootDir.
func Generate(ctx context.Context, upstream fwprovider.Provider, rootDir string) error {
	ks, err := kinds(ctx, upstream, config.NativeKinds)
	if err != nil {
		return err
	}
	return write(ks, rootDir)
}

// kinds returns what to generate from the ephemeral resources of the upstream
// provider. It returns an error for a resource without a kind and for one
// that internal/native can't serve, so an upstream release that adds one stops
// the code generation until somebody decides what to do with it.
func kinds(ctx context.Context, upstream fwprovider.Provider, configured map[string]config.NativeKind) ([]kind, error) {
	provider := fwprovider.MetadataResponse{}
	upstream.Metadata(ctx, fwprovider.MetadataRequest{}, &provider)

	generated := map[string]kind{}
	if p, ok := upstream.(fwprovider.ProviderWithEphemeralResources); ok {
		for _, newResource := range p.EphemeralResources(ctx) {
			r := newResource()
			metadata := ephemeral.MetadataResponse{}
			r.Metadata(ctx, ephemeral.MetadataRequest{ProviderTypeName: provider.TypeName}, &metadata)
			native, ok := configured[metadata.TypeName]
			if !ok {
				return nil, errors.Wrapf(errors.New(errNoKind), errFmtUnsupported, metadata.TypeName)
			}
			k, err := newKind(ctx, native, r)
			if err != nil {
				return nil, errors.Wrapf(err, errFmtUnsupported, metadata.TypeName)
			}
			generated[metadata.TypeName] = k
		}
	}

	ks := make([]kind, 0, len(configured))
	for _, typeName := range slices.Sorted(maps.Keys(configured)) {
		k, ok := generated[typeName]
		if !ok {
			return nil, errors.Errorf(errFmtNoUpstream, typeName)
		}
		ks = append(ks, k)
	}
	return ks, nil
}

func newKind(ctx context.Context, native config.NativeKind, r ephemeral.EphemeralResource) (kind, error) {
	_, renews := r.(ephemeral.EphemeralResourceWithRenew)
	_, closes := r.(ephemeral.EphemeralResourceWithClose)
	if renews || closes {
		return kind{}, errors.New(errRenews)
	}
	response := ephemeral.SchemaResponse{}
	r.Schema(ctx, ephemeral.SchemaRequest{}, &response)
	if response.Diagnostics.HasError() {
		return kind{}, errors.Errorf(errFmtSchema, response.Diagnostics)
	}
	if len(response.Schema.Blocks) > 0 {
		return kind{}, errors.New(errBlocks)
	}

	k := kind{NativeKind: native}
	attributes := response.Schema.Attributes
	for _, attributeName := range slices.Sorted(maps.Keys(attributes)) {
		a, err := newAttribute(native, attributeName, attributes[attributeName])
		if err != nil {
			return kind{}, err
		}
		if attributes[attributeName].IsComputed() {
			k.Credentials = append(k.Credentials, a)
		} else {
			k.Arguments = append(k.Arguments, a)
		}
	}
	for argument := range native.References {
		if !slices.ContainsFunc(k.Arguments, func(a attribute) bool { return a.Name == argument }) {
			return kind{}, errors.Errorf(errFmtUnusedReference, argument)
		}
	}
	return k, nil
}

func newAttribute(native config.NativeKind, attributeName string, s schema.Attribute) (attribute, error) {
	if _, ok := s.GetType().(basetypes.StringTypable); !ok {
		return attribute{}, errors.Errorf(errFmtType, attributeName)
	}
	n := name.NewFromSnake(attributeName)
	a := attribute{
		Name:        attributeName,
		GoName:      n.Camel,
		JSONName:    n.LowerCamelComputed,
		Description: s.GetDescription(),
		Required:    s.IsRequired(),
	}
	if s.IsComputed() {
		if !s.IsSensitive() {
			return attribute{}, errors.Errorf(errFmtNotSensitive, attributeName)
		}
		return a, nil
	}
	if s.IsSensitive() {
		return attribute{}, errors.Errorf(errFmtSensitive, attributeName)
	}
	if r, ok := native.Reference(attributeName); ok {
		target, ok := config.GroupMap[r.TerraformName]
		if !ok {
			return attribute{}, errors.Errorf(errFmtUnknownReference, attributeName, r.TerraformName)
		}
		a.Reference = newReference(target, r)
	}
	return a, nil
}

func newReference(target config.GroupKindCalculator, r ujconfig.Reference) *reference {
	group, kindName := target(r.TerraformName)
	return &reference{Group: group, Kind: kindName, Extractor: r.Extractor}
}

// Type returns the Go type of the referenced kind in a scope, as angryjet
// expects it.
func (r reference) Type(scope string) string {
	return path.Join(modulePath, "apis", scope, r.Group, version) + "." + r.Kind
}
