// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package config

import (
	"context"
	"sort"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// writeOnlyAttributes returns the paths of the write-only attributes of the
// resource schemas, as "<resource>.<attribute>[.<nested attribute>]".
func writeOnlyAttributes(schemas map[string]*tfprotov6.Schema) []string {
	paths := []string{}
	for name, schema := range schemas {
		if schema != nil {
			paths = append(paths, writeOnlyInBlock(name, schema.Block)...)
		}
	}
	sort.Strings(paths)
	return paths
}

func writeOnlyInBlock(prefix string, block *tfprotov6.SchemaBlock) []string {
	if block == nil {
		return nil
	}
	paths := writeOnlyInAttributes(prefix, block.Attributes)
	for _, nested := range block.BlockTypes {
		paths = append(paths, writeOnlyInBlock(prefix+"."+nested.TypeName, nested.Block)...)
	}
	return paths
}

func writeOnlyInAttributes(prefix string, attributes []*tfprotov6.SchemaAttribute) []string {
	var paths []string
	for _, attribute := range attributes {
		path := prefix + "." + attribute.Name
		if attribute.WriteOnly {
			paths = append(paths, path)
		}
		if attribute.NestedType != nil {
			paths = append(paths, writeOnlyInAttributes(path, attribute.NestedType.Attributes)...)
		}
	}
	return paths
}

func upstreamResourceSchemas(t *testing.T) map[string]*tfprotov6.Schema {
	t.Helper()
	server := providerserver.NewProtocol6(frameworkProvider())()
	schemas, err := server.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("cannot get the schema of the upstream provider: %v", err)
	}
	if len(schemas.ResourceSchemas) == 0 {
		t.Fatal("the upstream provider returned no resource schemas")
	}
	return schemas.ResourceSchemas
}

// TestWriteOnlyAttributes fails when the upstream provider gains a write-only
// attribute. The schema JSON that Terraform 1.5.7 writes to
// config/schema.json has no write-only flag, and upjet has no support for
// such attributes, so one would be generated as an ordinary spec field.
// Decide how the provider exposes the attribute, configure it in this
// package, and add its path to the Upstream case.
func TestWriteOnlyAttributes(t *testing.T) {
	type args struct {
		schemas map[string]*tfprotov6.Schema
	}
	type want struct {
		paths []string
	}
	cases := map[string]struct {
		args args
		want want
	}{
		"Upstream": {
			args: args{schemas: upstreamResourceSchemas(t)},
			want: want{paths: []string{}},
		},
		"TopLevelAttribute": {
			args: args{schemas: map[string]*tfprotov6.Schema{
				"example_role": {Block: &tfprotov6.SchemaBlock{Attributes: []*tfprotov6.SchemaAttribute{
					{Name: "name", Type: tftypes.String},
					{Name: "password_wo", Type: tftypes.String, WriteOnly: true},
				}}},
			}},
			want: want{paths: []string{"example_role.password_wo"}},
		},
		"NestedAttribute": {
			args: args{schemas: map[string]*tfprotov6.Schema{
				"example_role": {Block: &tfprotov6.SchemaBlock{Attributes: []*tfprotov6.SchemaAttribute{
					{Name: "credentials", NestedType: &tfprotov6.SchemaObject{Attributes: []*tfprotov6.SchemaAttribute{
						{Name: "token_wo", Type: tftypes.String, WriteOnly: true},
					}}},
				}}},
			}},
			want: want{paths: []string{"example_role.credentials.token_wo"}},
		},
		"NestedBlock": {
			args: args{schemas: map[string]*tfprotov6.Schema{
				"example_role": {Block: &tfprotov6.SchemaBlock{BlockTypes: []*tfprotov6.SchemaNestedBlock{
					{TypeName: "auth", Block: &tfprotov6.SchemaBlock{Attributes: []*tfprotov6.SchemaAttribute{
						{Name: "secret_wo", Type: tftypes.String, WriteOnly: true},
					}}},
				}}},
			}},
			want: want{paths: []string{"example_role.auth.secret_wo"}},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := writeOnlyAttributes(tc.args.schemas)
			if diff := cmp.Diff(tc.want.paths, got); diff != "" {
				t.Errorf("writeOnlyAttributes(...): -want, +got:\n%s", diff)
			}
		})
	}
}
