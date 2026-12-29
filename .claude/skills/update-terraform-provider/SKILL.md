---
name: update-terraform-provider
description: Use when bumping the Neon Terraform provider this repository is generated from, when `make generate` stops with "cannot generate a kind from the ephemeral resource", when internal/native doesn't compile after a bump, when TestWriteOnlyAttributes fails, or when adding a native kind for an upstream ephemeral resource.
---

# Updating the Terraform provider

Upjet generates the managed resources from `config/schema.json`, which Terraform
1.5.7 scrapes. That version writes no ephemeral resources and no write-only
flags, so `cmd/generator/native` and `config/write_only_test.go` read both from
the provider linked through `go.mod`. A bump that needs a decision stops the
code generation, the build or a test. Don't silence any of them: make the
decision.

[docs/RELEASING.md](../../../docs/RELEASING.md) says which provider version an
upstream version leads to.

## 1. Change the version

Write the new version in the three places that must agree:

- `TERRAFORM_PROVIDER_VERSION` in the `Makefile`
- `github.com/neondatabase/terraform-provider-neon` in `go.mod`, with
  `go get github.com/neondatabase/terraform-provider-neon@v<version>` and
  `go mod tidy`. It also raises `github.com/kislerdm/neon-sdk-go` when upstream
  needs a newer one.
- `upstreamProviderVersion` in `config/terraform_provider.go`

Then delete the cloned docs with `rm -rf .work/neondatabase`. `make generate`
clones them only when they're missing, so the field descriptions would
otherwise come from the old version.

## 2. Generate

```sh
SKIPPED_RESOURCES_CSV="$(mktemp)" && export SKIPPED_RESOURCES_CSV
make generate
cat "$SKIPPED_RESOURCES_CSV"
```

The file lists the upstream managed resources that aren't generated. A new one
is added as "Adding a resource" in [CLAUDE.md](../../../CLAUDE.md) describes.

| Message                                                       | What to do                                                                                  |
|---------------------------------------------------------------|---------------------------------------------------------------------------------------------|
| `it has no group and kind: add it to config.NativeKinds`      | A new ephemeral resource: go to step 4.                                                     |
| `which the upstream provider doesn't have`                    | Upstream removed or renamed it. Removing a kind breaks its users: ask the maintainer.       |
| `has a reference for "<name>", which isn't an argument`       | Upstream renamed the argument. The field in the CRD changes with it: ask the maintainer.    |
| `it has to be renewed or closed`                              | The credential expires, and `internal/native` has no renewal. Propose a design first.       |
| `it has nested blocks`, `isn't a string`, `is sensitive` or `is computed and not sensitive` | The templates in `cmd/generator/native` don't cover it. Propose an extension first. |

## 3. Compare the native kinds with upstream

The generator reads the schemas and not the code, so it can't tell when upstream
reads a value in another way:

```sh
git clone --quiet https://github.com/neondatabase/terraform-provider-neon "$DIR"
git -C "$DIR" diff v<old> v<new> -- 'provider/ephemeral_resource_*.go'
```

`DIR` is a new directory outside the repository. Carry a change of an `Open`
function over to the function in `internal/native/read.go`.

The generated `<Kind>Credentials` struct has one field for each value. A renamed
value leaves `read.go` without a field to set, so the build fails. A new one is
reported at runtime as `Neon returned no value for "<name>"` until the function
sets it. The names are the keys of the connection Secret, and removing or
renaming one breaks every workload that reads it, so tell the maintainer.

## 4. Add a native kind

Read the `Open` function of the ephemeral resource first: check what it does
when the object doesn't exist yet, and that it only reads. The controller calls
Neon at every poll.

1. `config/native.go`: add it to `NativeKinds`. Name the kind after the value it
   returns, such as `RolePassword`, because the managed resource often has the
   shorter name. `project_id` and `branch_id` get their references on their own.
   Use `extractName` for an argument that takes a name.
2. `internal/native/read.go`: write `Read<Kind>`, which calls the Neon SDK and
   fills the generated `<Kind>Credentials`. Return an error where upstream waits:
   the controller tries again. Escape the names a user chooses.
3. Run `make generate`. It writes the types, the CRDs and the controllers for
   both scopes.
4. `internal/native/native_test.go`: add a case with the response of the API.
5. `cmd/provider/diffserver_test.go`: add the kind to `kindsWithoutPlan`.
6. `examples/`: write one for each scope, with `writeConnectionSecretToRef`.
   Start from `rolepassword.yaml`.
7. `README.md`: add the kind to the table of API groups and to the table of
   connection Secret keys.

## 5. Verify

```sh
make reviewable
make example-lint
```

Read `git diff package/crds`: a removed field, a new required field and a
changed type break existing resources, so list them in the pull request.
`TestWriteOnlyAttributes` fails when a managed resource gains a write-only
attribute, and the comment on the test says what to do.

`make generate` must leave nothing more to commit on a second run, because CI
runs `make check-diff`. The end-to-end tests call the Neon API: ask the
maintainer before starting them.
