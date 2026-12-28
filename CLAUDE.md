# provider-upjet-neon - architecture

A Crossplane provider for Neon, built with [Upjet](https://github.com/crossplane/upjet)
on top of the [Neon Terraform provider](https://github.com/neondatabase/terraform-provider-neon).
Upjet reads the Terraform provider's schema and docs and generates the CRDs
and controllers.

This document describes the structure and the conventions of the repository,
so an agent can find the files involved in common tasks (especially **adding
a resource**). It is not a usage guide.

## Key facts

- **Names:** repository, Go module (`github.com/jonasz-lasut/provider-upjet-neon`),
  package and image are all `provider-upjet-neon`. `PROVIDER_NAME` in the
  `Makefile` is `neon`.
- **Upstream provider:** `github.com/neondatabase/terraform-provider-neon`,
  linked into the binary and driven in-process. There is no terraform binary
  in the runtime image. Its version is written in three places that must
  agree: `TERRAFORM_PROVIDER_VERSION` in the `Makefile`, the module in
  `go.mod`, and `upstreamProviderVersion` in `config/terraform_provider.go`.
- **Plugin library:** every upstream resource is implemented with
  terraform-plugin-framework, so every resource is listed in
  `terraformPluginFrameworkExternalNameConfigs` and `sdkProvider()` returns
  nil.
- **Dual scope:** every resource is generated twice: cluster-scoped in
  `<group>.neon.crossplane.io` and namespaced in
  `<group>.neon.m.crossplane.io`. One configuration in `config/` serves both.
- **Versions:** managed resources are `v1alpha1`. The ProviderConfig types are
  `v1beta1`.
- **Releases:** [docs/RELEASING.md](docs/RELEASING.md) maps provider versions
  to upstream versions.

## Directory layout

```
config/                       Upjet provider configuration (hand-written)
  terraform_provider.go       sdkProvider() / frameworkProvider(): the upstream provider constructors
  external_name.go            TF resource -> external-name strategy; the list of generated resources
  groups.go                   GroupMap: TF resource -> (API group, Kind)
  references.go               Cross-resource references, applied to both scopes
  provider.go                 GetProvider() (cluster); embeds schema.json + provider-metadata.yaml
  provider_namespaced.go      GetProviderNamespaced()
  generated.lst               TF resource names with a generated CRD (kept in sync by codegen)
  schema.json                 Scraped TF provider schema (generated; input to codegen)
  provider-metadata.yaml      Scraped TF docs: examples and argument docs (input to codegen)
  templates/controller.go.tmpl  Controller source rendered per resource
  cluster/, namespaced/       Registries for per-scope configurators (empty: nothing is scope-specific)

apis/                         Go API types. Hand-written: {cluster,namespaced}/v1beta1 (ProviderConfig)
  cluster/<group>/v1alpha1/   Generated zz_<resource>_types.go, zz_<resource>_terraformed.go, zz_generated.*.go
  namespaced/<group>/v1alpha1/  (mirror)

internal/
  controller/{cluster,namespaced}/<group>/<resource>/   Generated controllers
  controller/{cluster,namespaced}/providerconfig/       Hand-written ProviderConfig controllers
  clients/neon.go             TerraformSetupBuilder: ProviderConfig -> credentials -> provider configuration
  clients/offline.go          The setup and the HTTP transport of the diff server
  features/                   Feature flags

cmd/
  generator/main.go           Codegen entrypoint (run by `make generate`)
  provider/main.go            Provider binary: `start` (default) and `internal diff-server`

package/crds/                 Generated CRD YAML (one file per resource per scope)
examples/                     Hand-curated examples (used by uptest and the diff server tests)
examples-generated/           Codegen output from the upstream docs (copy into examples/, then edit)
docs/RELEASING.md             Version scheme and how a package is published
.work/                        Scratch: cloned TF provider docs, terraform workdir
```

## Generation pipeline (`make generate`)

1. `generate.init` installs terraform, runs `terraform providers schema -json`
   and writes `config/schema.json`.
2. `pull-docs` sparse-checks-out the docs of the upstream repository at the
   pinned tag into `.work/`.
3. `apis/generate.go` scrapes the docs into `config/provider-metadata.yaml`,
   runs `cmd/generator` (which writes `apis/`, `internal/controller/`,
   `package/crds/` and `examples-generated/`), then controller-gen and
   angryjet.

## Adding a resource

1. **`config/external_name.go`**: add the resource to
   `terraformPluginFrameworkExternalNameConfigs`. Read the `Read` function of
   the upstream resource first, because upjet reads a resource before it
   creates it:
   - `Read` finds the resource by an attribute Neon assigns (`id`,
     `snapshot_id`, `token_id`): use
     `config.FrameworkResourceWithComputedIdentifier(attribute, placeholder)`
     with a placeholder that has the shape of a real identifier.
   - `Read` finds it by required arguments (project, branch, name): use
     `config.IdentifierFromProvider`. The external name is then the composite
     Terraform ID.
2. **`config/groups.go`**: add it to `GroupMap` with
   `KnownGroupKind(group, kind)`. Groups are Neon product areas; never name a
   group after API maturity.
3. **`config/references.go`**: `project_id` and `branch_id` get their
   references on their own. Add any other reference to `resourceReferences`.
   An argument that takes a name needs the `extractName` extractor, because
   the external name of the referenced resource is a composite ID.

Then run `make generate` and write the examples for both scopes.

## Conventions

- **Examples**: `examples/<scope>/<group>/v1alpha1/<kind-lowercase>.yaml`.
  Cross-resource fields use `<field>Selector.matchLabels` against
  `testing.upbound.io/example-name`, whose value is the file's
  `meta.upbound.io/example-id` with `/` replaced by `-` (e.g.
  `branch-v1alpha1-database`), so files applied together never cross-select.
  A managed resource that sets `spec.forProvider.name` uses the same value as
  its `metadata.name`. Namespaced examples live in `crossplane-system` and
  name a `ClusterProviderConfig`. A `Project` sets
  `orgId: ${data.neon_org_id}`, which uptest fills from its data source. A
  `Role` or a `Database` on a `Branch` needs a read-write `Endpoint` on that
  branch in the same file: Neon creates both through the branch's compute.
- **Credentials**: the ProviderConfig secret is a JSON object with one key,
  `api_key`. It's required: without it the upstream provider reads
  `NEON_API_KEY` from the environment of the provider pod.
- **Diff server**: `newDiffServer` replaces `http.DefaultTransport` for the
  whole process. Never call it, or `clients.EnableOfflineHTTPTransport`, in a
  process that reconciles.

## Testing

- `make reviewable` runs generate, lint and the unit tests.
  `cmd/provider/diffserver_test.go` plans every example through the diff
  server, so a new example is covered once it's in `examples/`.
- `make example-lint` validates the examples against the CRDs.
- `make uptest` / `make e2e` run examples against the Neon API on a kind
  cluster. `cluster/test/setup.sh` creates the credentials secret from
  `UPTEST_CLOUD_CREDENTIALS` and a default ProviderConfig of each scope.
  `UPTEST_DATASOURCE_PATH` names a YAML file with `neon_org_id`. In CI that
  file is the `UPTEST_DATASOURCE` secret. On a pull request, a maintainer
  comment `/test-examples="examples/cluster/<group>/v1alpha1/<kind>.yaml"`
  runs the same flow in CI. Run the cluster-scoped examples only: the
  namespaced ones are copies of them.
