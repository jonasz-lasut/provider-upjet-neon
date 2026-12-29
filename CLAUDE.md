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
- **Native kinds:** the upstream ephemeral resources become kinds that only
  write a connection Secret. Upjet has no part in them: `cmd/generator/native`
  generates them from the schemas in the linked provider, and `internal/native`
  reads the values with the Neon SDK.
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
  native.go                   NativeKinds: TF ephemeral resource -> group, Kind and references of a native kind
  function.go                 zip_file_path of neon_function as an ordinary field, not a Secret reference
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
  native/                     Native kinds: controller.go and external.go serve them all, read.go has one function per kind
  controller/{cluster,namespaced}/<group>/<resource>/   Generated controllers
  controller/{cluster,namespaced}/providerconfig/       Hand-written ProviderConfig controllers
  clients/neon.go             TerraformSetupBuilder: ProviderConfig -> credentials -> provider configuration
  clients/offline.go          The setup and the HTTP transport of the diff server
  features/                   Feature flags

cmd/
  generator/main.go           Codegen entrypoint (run by `make generate`)
  generator/native/           Generator of the native kinds and its templates
  provider/main.go            Provider binary: `start` (default) and `internal diff-server`

package/crds/                 Generated CRD YAML (one file per resource per scope)
examples/                     Hand-curated examples (used by uptest and the diff server tests)
examples-generated/           Codegen output from the upstream docs (copy into examples/, then edit)
docs/functions.md             How a Function gets its archive, for the team that runs the provider
docs/RELEASING.md             Version scheme and how a package is published
.claude/skills/               Agent skills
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
     with a placeholder that has the shape of a real identifier. Neon
     validates some identifiers before it looks them up: it refuses an OAuth
     client ID that isn't alphanumeric instead of reporting it as missing.
   - `Read` finds it by required arguments (project, branch, name): use
     `config.IdentifierFromProvider`. The external name is then the composite
     Terraform ID.
   - Neon has the resource before the provider creates it (every branch has
     a backup schedule), and the upstream `Read` returns the ID of the state
     it's given, which is empty on the first read: use
     `identifierFromParameters(template)` with a template that produces the
     ID the upstream `Create` sets. The resource is then updated and never
     created, so the upstream `Update` must do everything `Create` does.
2. **`config/groups.go`**: add it to `GroupMap` with
   `KnownGroupKind(group, kind)`. Groups are Neon product areas; never name a
   group after API maturity.
3. **`config/references.go`**: `project_id` and `branch_id` get their
   references on their own. Add any other reference to `resourceReferences`.
   An argument that takes a name needs the `extractName` extractor, because
   the external name of the referenced resource is a composite ID. The
   extractor reads `status.atProvider`, so the reference resolves only after
   Neon has the referenced resource.

Then run `make generate` and write the examples for both scopes.

An ephemeral resource gets an entry in `NativeKinds` in `config/native.go` and a
`Read<Kind>` function in `internal/native/read.go`. `make generate` stops at an
upstream ephemeral resource without an entry. The
[update-terraform-provider](.claude/skills/update-terraform-provider/SKILL.md)
skill has the steps for it and for a new upstream version.

## Conventions

- **Examples**: `examples/<scope>/<group>/v1alpha1/<kind-lowercase>.yaml`.
  Cross-resource fields use `<field>Selector.matchLabels` against
  `testing.upbound.io/example-name`, whose value is the file's
  `meta.upbound.io/example-id` with `/` replaced by `-` (e.g.
  `branch-v1alpha1-database`), so files applied together never cross-select.
  A managed resource that sets `spec.forProvider.name` uses the same value as
  its `metadata.name`, and no two files give the same `metadata.name` to a
  kind, because uptest applies the files of a run to one cluster. Namespaced
  examples live in `crossplane-system` and name a `ClusterProviderConfig`.
- **Example project**: an example that needs a project sets
  `projectId: ${data.neon_project_id}`, the project kept for the tests, and
  one that needs a branch creates its own `Branch` there. uptest fills the
  `${data.*}` values from its data source. Three examples create a `Project`
  of their own, with `orgId: ${data.neon_org_id}`: `project.yaml`, and
  `realtime.yaml` and `realtimesecret.yaml` for the reason below. Three set
  `branchId: ${data.neon_branch_id}`, the default branch of the project kept
  for the tests, also for the reasons below: `snapshot.yaml`,
  `backupschedule.yaml` and `jwksurl.yaml`. Both `memberrole.yaml` files set
  `memberId: ${data.neon_member_id}`, a member of the organization who isn't
  an admin. That member can't be the grantee of a `Permission`: Neon refuses
  a user who has access to the project through the organization.
  `permission.yaml` names `john@example.com`, which Neon accepts.
- **Function archive**: a `Function` reads its ZIP archive from a file in the
  provider pod, named by `zipFilePath`. The upstream provider marks the path
  sensitive, and `config/function.go` overrides that, because an admission
  policy can only restrict a path it can read. `cluster/test/setup.sh` zips
  `cluster/test/function/index.mjs` into the ConfigMap
  `example-function-archive` and restarts the provider, and
  `examples/deploymentruntimeconfig.yaml`, which `make local-deploy` applies,
  mounts that ConfigMap at `/functions`. Every file that needs a `Function`
  creates one on a branch of its own, with the slug `hello`.
- **Neon constraints**: the examples work around seven.
  - Neon creates a `Role` and a `Database` through the branch's compute, and
    refuses to enable Neon Auth on a branch without a read-write endpoint, so
    each of them on a `Branch` needs a read-write `Endpoint` on that branch
    in the same file.
  - Neon can't enable Neon Auth again on a branch where it was disabled, so
    every file that needs an `Auth` enables it on a branch of its own.
  - Neon takes snapshots of root branches only, by request or on a
    schedule, and a `Branch` always has a parent. `snapshot.yaml` therefore
    takes one of the default branch, and `backupschedule.yaml` sets the
    schedule of the default branch.
  - A JWKS URL makes Neon create each role it names that is missing, on the
    branch of the JWKS URL and on the default branch, and Neon keeps the
    role when the JWKS URL is deleted. No managed resource owns such a role.
    `jwksurl.yaml` therefore puts the JWKS URL and a `Role` for its role on
    the default branch.
  - `Realtime` turns on logical replication for the whole project, and Neon
    can't turn it off again, so `realtime.yaml` and `realtimesecret.yaml` each
    create a project of their own with `enableLogicalReplication: true`.
  - Deleting a `MemberRole` of an organization only removes it from the
    Terraform state, and the member keeps the role. The example therefore
    sets `viewer`, the role the test member has, so a run changes no role
    and never calls the update.
  - Neon registers a custom domain before its DNS records exist, so
    `customdomain.yaml` names a host in `example.com`. `entityId` has no
    reference, so the first create can fail with
    `function not visible on branch`. It's retried until Neon has the
    `Function` with that slug.
- **Manual intervention**: an example that needs setup outside the cluster
  has `upjet.upbound.io/manual-intervention` on every managed resource, with
  the reason as its value. uptest skips such a resource.
- **Write-only attributes**: the upstream provider has none.
  `config/write_only_test.go` fails when a version bump adds one, which
  codegen would emit as an ordinary field. The comment on the test says what
  to do then.
- **Credentials**: the ProviderConfig secret is a JSON object with one key,
  `api_key`. It's required: without it the upstream provider reads
  `NEON_API_KEY` from the environment of the provider pod.
- **Diff server**: `newDiffServer` replaces `http.DefaultTransport` for the
  whole process. Never call it, or `clients.EnableOfflineHTTPTransport`, in a
  process that reconciles.

## Testing

- `make reviewable` runs generate, lint and the unit tests.
  `cmd/provider/diffserver_test.go` plans every example through the diff
  server, so a new example is covered once it's in `examples/`. A kind whose
  upstream plan calls the Neon API can't be planned offline, and Upjet has no
  plan for a native kind: list it in `kindsWithoutPlan` in that file.
- `make example-lint` validates the examples against the CRDs.
- `make uptest` / `make e2e` run examples against the Neon API on a kind
  cluster. `cluster/test/setup.sh` creates the credentials secret from
  `UPTEST_CLOUD_CREDENTIALS` and a default ProviderConfig of each scope.
  `UPTEST_DATASOURCE_PATH` names a YAML file with four keys: `neon_org_id`
  (an organization on the Launch or Scale plan, which `SpendingLimit` and
  `BackupSchedule` need),
  `neon_project_id` (the project kept for the tests), `neon_branch_id` (its
  default branch) and `neon_member_id` (a member of the organization with
  the `viewer` role). For a local run, keep `{"api_key": "<key>"}` in
  `uptest.json` and the four keys as `key: value` lines in
  `uptest-data.ini`, both in the repository root. Both files are
  git-ignored.

  ```sh
  UPTEST_CLOUD_CREDENTIALS="$(cat uptest.json)" \
    UPTEST_DATASOURCE_PATH="$PWD/uptest-data.ini" \
    UPTEST_EXAMPLE_LIST="examples/cluster/branch/v1alpha1/role.yaml" \
    make e2e
  ```

  In CI the two are the `UPTEST_CLOUD_CREDENTIALS` and `UPTEST_DATASOURCE`
  secrets, and a maintainer comment
  `/test-examples="examples/cluster/<group>/v1alpha1/<kind>.yaml"` on a pull
  request runs the same flow.
- Run the cluster-scoped examples only: the namespaced ones are copies of
  them. Leave out every file that has a `manual-intervention` annotation:
  uptest skips its resources, and a run with nothing left to apply fails.
- The Launch plan includes ten branches in a project and charges for more,
  and the examples that run unattended create eighteen in the project kept
  for the tests. Run them in batches, one after the other.
- Deleting a `SpendingLimit` removes the limit of the organization. The
  `managementPolicies` of `spendinglimit.yaml` leave out `Delete`, so a run
  leaves the test organization with the limit the example sets, 500 cents.
