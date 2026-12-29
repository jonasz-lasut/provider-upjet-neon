# Releasing

A provider version says which release of the
[Neon Terraform provider](https://github.com/neondatabase/terraform-provider-neon)
it was generated from.

| Neon Terraform provider | provider-upjet-neon | Cut from           |
|-------------------------|---------------------|--------------------|
| stable `0.Y.0`          | stable `v0.x.0`     | the stable release |
| beta `0.(Y+1).0-beta.Z` | `v0.(x+1).0-beta.Z` | `main`             |

A stable provider release `v0.x.0` is cut against a stable upstream release
`0.Y.0`. After it, `main` moves to the betas of the next upstream release, and
each beta gets a beta of the next provider version with the same beta number.

The upstream provider has published betas only so far. `main` is generated
from `0.19.0-beta.5`, so its package is `v0.1.0-beta.5`, and `v0.1.0` follows
upstream `0.19.0`.

Betas are pre-releases and aren't patched: a fix lands on `main` and comes with
the next version. A stable release is patched as `v0.x.1`, `v0.x.2` and so on,
from a `release-0.x` branch that starts at its tag.

## Moving to another upstream version

The upstream version is written in three places, which must agree:

- `TERRAFORM_PROVIDER_VERSION` in the [`Makefile`](../Makefile)
- the `github.com/neondatabase/terraform-provider-neon` module in
  [`go.mod`](../go.mod)
- `upstreamProviderVersion` in
  [`config/terraform_provider.go`](../config/terraform_provider.go)

Change all three, run `make generate`, and review the changes to the CRDs.

## Publishing a package

Both workflows are started by hand from the Actions tab and take the version
as input.

1. The Tag workflow, started on the branch to release, creates the Git tag.
2. The Publish Provider Package workflow, started on that tag, builds the
   package and pushes it to `ghcr.io/jonasz-lasut/provider-upjet-neon` with
   the version as its tag. Its last job calls the Supply Chain workflow, which
   signs the image with keyless cosign and attaches an SBOM and a SLSA
   provenance attestation to it.
3. The GitHub release for the tag, also created by hand, announces the package.
   The release of a beta is marked as a pre-release.

The Supply Chain workflow always runs as it is on `main`, so every version is
signed with the same identity:

```sh
cosign verify \
  --certificate-identity https://github.com/jonasz-lasut/provider-upjet-neon/.github/workflows/supplychain.yaml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/jonasz-lasut/provider-upjet-neon:<version>
```

If the signing job fails after the push, re-run the failed jobs of the publish
run. GitHub then uses the same commit of `supplychain.yaml` as before, so a fix
to that file on `main` needs a re-run of all jobs, which also builds and pushes
the package again.

The Grype Vulnerability Scan workflow scans the image of the latest GitHub
release every Monday and uploads the findings to code scanning. A pre-release is
never the latest, so betas aren't scanned.
