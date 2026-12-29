// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package config

import (
	"context"
	"sort"
	"testing"

	"github.com/crossplane/upjet/v2/pkg/config"
	"github.com/google/go-cmp/cmp"
)

// TestFunctionSensitiveArguments checks that the archive path is an ordinary
// field in both scopes, and that the values of the environment variables,
// which can be secrets, are still read from a Secret.
func TestFunctionSensitiveArguments(t *testing.T) {
	type args struct {
		provider func(context.Context) (*config.Provider, error)
	}
	type want struct {
		sensitive []string
	}
	cases := map[string]struct {
		args args
		want want
	}{
		"ClusterScoped": {
			args: args{provider: GetProvider},
			want: want{sensitive: []string{"environment_variables"}},
		},
		"Namespaced": {
			args: args{provider: GetProviderNamespaced},
			want: want{sensitive: []string{"environment_variables"}},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			provider, err := tc.args.provider(context.Background())
			if err != nil {
				t.Fatalf("cannot initialize the provider configuration: %v", err)
			}
			got := []string{}
			for argument, s := range provider.Resources[resourceFunction].TerraformResource.Schema {
				if s.Sensitive {
					got = append(got, argument)
				}
			}
			sort.Strings(got)
			if diff := cmp.Diff(tc.want.sensitive, got); diff != "" {
				t.Errorf("sensitive arguments of %s: -want, +got:\n%s", resourceFunction, diff)
			}
		})
	}
}
