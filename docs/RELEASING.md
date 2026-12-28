# Releasing

A provider version says which release of the
[Neon Terraform provider](https://github.com/neondatabase/terraform-provider-neon)
it was generated from.

| Neon Terraform provider | provider-upjet-neon | Cut from           |
|-------------------------|---------------------|--------------------|
| stable `0.Y.0`          | stable `v0.x.0`     | the stable release |
| beta `0.(Y+1).0-beta.Z` | `v0.(x+1).0-rc.Z`   | `main`             |

A stable provider release `v0.x.0` is cut against a stable upstream release
`0.Y.0`. After it, `main` moves to the betas of the next upstream release, and
each beta gets a release candidate of the next provider version. The number of
the release candidate is the number of the upstream beta.

The upstream provider has published betas only so far. `main` is generated
from `0.19.0-beta.5`, so its package is `v0.1.0-rc.5`, and `v0.1.0` follows
upstream `0.19.0`.

## Moving to another upstream version

The upstream version is written in three places, which must agree:

- `TERRAFORM_PROVIDER_VERSION` in the [`Makefile`](../Makefile)
- the `github.com/neondatabase/terraform-provider-neon` module in
  [`go.mod`](../go.mod)
- `upstreamProviderVersion` in
  [`config/terraform_provider.go`](../config/terraform_provider.go)

Change all three, run `make generate`, and review the changes to the CRDs.

## Publishing a package

Each workflow is started by hand from the Actions tab, on the ref to release,
and takes the version as input.

1. The Tag workflow creates the Git tag.
2. The Publish Provider Package workflow builds the package and pushes it to
   `ghcr.io/jonasz-lasut/provider-upjet-neon` with the version as its tag.
3. The Supply Chain workflow signs the image with keyless cosign and attaches
   an SBOM and a SLSA provenance attestation to it.

The Grype Vulnerability Scan workflow scans the image of the latest GitHub
release every Monday and uploads the findings to code scanning.
