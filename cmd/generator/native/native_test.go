// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package native

import (
	"context"
	"testing"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"

	"github.com/jonasz-lasut/provider-upjet-neon/config"
)

// upstream is a Terraform provider with one ephemeral resource, neon_token.
type upstream struct {
	fwprovider.Provider
	resource ephemeral.EphemeralResource
}

func (u upstream) Metadata(_ context.Context, _ fwprovider.MetadataRequest, resp *fwprovider.MetadataResponse) {
	resp.TypeName = "neon"
}

func (u upstream) EphemeralResources(context.Context) []func() ephemeral.EphemeralResource {
	return []func() ephemeral.EphemeralResource{func() ephemeral.EphemeralResource { return u.resource }}
}

type token struct {
	ephemeral.EphemeralResource
	schema schema.Schema
}

func (r token) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_token"
}

func (r token) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = r.schema
}

type closingToken struct{ token }

func (closingToken) Close(context.Context, ephemeral.CloseRequest, *ephemeral.CloseResponse) {}

// argument is an argument of the ephemeral resource that has a reference.
const argument = "owner"

func TestKinds(t *testing.T) {
	configured := func(references map[string]ujconfig.Reference) map[string]config.NativeKind {
		return map[string]config.NativeKind{"neon_token": {Group: "account", Kind: "Token", References: references}}
	}
	withAttribute := func(name string, a schema.Attribute) token {
		return token{schema: schema.Schema{Attributes: map[string]schema.Attribute{name: a}}}
	}

	type args struct {
		resource   ephemeral.EphemeralResource
		configured map[string]config.NativeKind
	}
	type want struct {
		kinds []kind
		err   string
	}
	cases := map[string]struct {
		args args
		want want
	}{
		"ArgumentsAndCredentials": {
			args: args{
				resource: token{schema: schema.Schema{Attributes: map[string]schema.Attribute{
					"project_id": schema.StringAttribute{Required: true, Description: "Project ID."},
					argument:     schema.StringAttribute{Optional: true},
					"region_id":  schema.StringAttribute{Required: true},
					"api_token":  schema.StringAttribute{Computed: true, Sensitive: true},
				}}},
				configured: configured(map[string]ujconfig.Reference{argument: {TerraformName: "neon_role", Extractor: "Extract()"}}),
			},
			want: want{kinds: []kind{{
				NativeKind: configured(map[string]ujconfig.Reference{argument: {TerraformName: "neon_role", Extractor: "Extract()"}})["neon_token"],
				Arguments: []attribute{
					{Name: argument, GoName: "Owner", JSONName: argument, Reference: &reference{Group: "branch", Kind: "Role", Extractor: "Extract()"}},
					{Name: "project_id", GoName: "ProjectID", JSONName: "projectId", Description: "Project ID.", Required: true, Reference: &reference{Group: "project", Kind: "Project"}},
					{Name: "region_id", GoName: "RegionID", JSONName: "regionId", Required: true},
				},
				Credentials: []attribute{{Name: "api_token", GoName: "APIToken", JSONName: "apiToken"}},
			}}},
		},
		"NoKind": {
			args: args{resource: token{}},
			want: want{err: `cannot generate a kind from the ephemeral resource "neon_token": it has no group and kind: add it to config.NativeKinds`},
		},
		"RemovedUpstream": {
			args: args{resource: token{}, configured: map[string]config.NativeKind{
				"neon_token": configured(nil)["neon_token"],
				"neon_gone":  {Group: "account", Kind: "Gone"},
			}},
			want: want{err: `config.NativeKinds has "neon_gone", which the upstream provider doesn't have`},
		},
		"HasToBeClosed": {
			args: args{resource: closingToken{}, configured: configured(nil)},
			want: want{err: `cannot generate a kind from the ephemeral resource "neon_token": it has to be renewed or closed, which internal/native doesn't do`},
		},
		"NestedBlocks": {
			args: args{
				resource:   token{schema: schema.Schema{Blocks: map[string]schema.Block{"scope": schema.SingleNestedBlock{}}}},
				configured: configured(nil),
			},
			want: want{err: `cannot generate a kind from the ephemeral resource "neon_token": it has nested blocks, and only string attributes are supported`},
		},
		"NotAString": {
			args: args{resource: withAttribute("ttl", schema.Int64Attribute{Optional: true}), configured: configured(nil)},
			want: want{err: `cannot generate a kind from the ephemeral resource "neon_token": the attribute "ttl" isn't a string, and only string attributes are supported`},
		},
		"SensitiveArgument": {
			args: args{resource: withAttribute("seed", schema.StringAttribute{Required: true, Sensitive: true}), configured: configured(nil)},
			want: want{err: `cannot generate a kind from the ephemeral resource "neon_token": the argument "seed" is sensitive, and internal/native reads no Secret`},
		},
		"ComputedAndNotSensitive": {
			args: args{resource: withAttribute("host", schema.StringAttribute{Computed: true}), configured: configured(nil)},
			want: want{err: `cannot generate a kind from the ephemeral resource "neon_token": the attribute "host" is computed and not sensitive, and the kind has no status.atProvider`},
		},
		"ReferenceOfRenamedArgument": {
			args: args{resource: token{}, configured: configured(map[string]ujconfig.Reference{argument: {TerraformName: "neon_role"}})},
			want: want{err: `cannot generate a kind from the ephemeral resource "neon_token": config.NativeKinds has a reference for "owner", which isn't an argument`},
		},
		"ReferenceToUnknownResource": {
			args: args{
				resource:   withAttribute(argument, schema.StringAttribute{Optional: true}),
				configured: configured(map[string]ujconfig.Reference{argument: {TerraformName: "neon_user"}}),
			},
			want: want{err: `cannot generate a kind from the ephemeral resource "neon_token": the reference of "owner" names "neon_user", which has no group and kind`},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := kinds(context.Background(), upstream{resource: tc.args.resource}, tc.args.configured)
			message := ""
			if err != nil {
				message = err.Error()
			}
			if diff := cmp.Diff(tc.want, want{kinds: got, err: message}, cmp.AllowUnexported(want{}, kind{})); diff != "" {
				t.Errorf("kinds(...): -want, +got:\n%s", diff)
			}
		})
	}
}
