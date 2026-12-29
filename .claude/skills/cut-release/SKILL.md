---
name: cut-release
description: Use when asked to release provider-upjet-neon, which means tagging main and publishing the signed package for the upstream version main is generated from, beta or stable (e.g. "cut a release", "ship v0.1.0-beta.5", "publish the provider"). Not for security fixes to a published version (see remediate-cves), and not for moving main to another upstream version (see docs/RELEASING.md).
---

# Cutting a release

A release tags the head of `main`, publishes the package from that tag, signs
it in the same run, and then announces it as a GitHub release. The version
isn't a choice: `docs/RELEASING.md` derives it from the version of the Neon
Terraform provider that `main` is generated from.

Tags, packages and signatures are public, and a signature is recorded in a
transparency log that can't be edited. Nothing in steps 4 to 7 runs before the
maintainer confirms step 3.

## 1. Derive the version

```bash
git fetch origin --tags
git switch main && git pull --ff-only
UPSTREAM=$(sed -nE 's/^export TERRAFORM_PROVIDER_VERSION \?= (.+)$/\1/p' Makefile)   # 0.19.0-beta.5
rg -n "terraform-provider-neon v${UPSTREAM}$" go.mod
rg -n "upstreamProviderVersion = \"${UPSTREAM}\"" config/terraform_provider.go
```

Each `rg` prints one line. If either prints nothing, the three places that name
the upstream version disagree: stop and report it.

```bash
LAST=$(git tag --list 'v*' --sort=-creatordate | head -n 1)            # empty before the first release
STABLE=$(git tag --list --sort=-v:refname | rg -m 1 '^v0\.[0-9]+\.0$') # empty before v0.1.0
MINOR=$(( $(echo "${STABLE:-v0.0.0}" | cut -d. -f2) + 1 ))
VERSION="v0.${MINOR}.0$(echo "$UPSTREAM" | rg -o -- '-beta\.[0-9]+$')"  # v0.1.0-beta.5
[ -z "$LAST" ] || git show "$LAST:Makefile" | rg '^export TERRAFORM_PROVIDER_VERSION'
```

Stop and ask the maintainer for the version in two cases, because
`docs/RELEASING.md` has no rule for them:

- `$LAST` was generated from the same upstream version, so this would be a
  second release for it.
- `$UPSTREAM` is neither `0.Y.0` nor `0.Y.0-beta.Z`.

## 2. Check that `main` is ready

```bash
SHA=$(git rev-parse origin/main)
gh run list --workflow CI --branch main --commit "$SHA" --json conclusion,url
rg -n 'v0\.[0-9]+\.0(-beta\.[0-9]+)?|published yet' README.md docs/RELEASING.md docs/functions.md examples/install.yaml
```

- The CI run on `$SHA` concluded with `success`. If it didn't, stop and report.
- Every install snippet names `$VERSION`, and no sentence says that nothing is
  published. If one is wrong, propose a pull request against `main` and start
  again from step 1 once it's merged.

## 3. Draft the notes and get confirmation

```bash
git log --oneline --first-parent ${LAST:+$LAST..}$SHA
[ -z "$LAST" ] || git diff --stat "$LAST..$SHA" -- package/crds
```

Write the release notes to a file outside the repository and set `NOTES` to its
path. They name the upstream version, the kinds and fields that were added,
changed or removed, and anything a user has to do when upgrading.

Show the maintainer `$VERSION`, `$SHA`, `$UPSTREAM`, the list of changes and the
whole text of the notes. **Stop until the maintainer confirms all of it.**
Being asked to prepare or start a release isn't that confirmation.

## 4. Create the tag

```bash
gh workflow run Tag --ref main -f version="$VERSION" -f message="Release $VERSION"
```

Wait for the run (see "Waiting for a run"), then check what was tagged:

```bash
gh api "repos/{owner}/{repo}/commits/$VERSION" --jq .sha
```

It prints `$SHA`. Any other commit means `main` moved after the confirmation:
stop and report, and don't publish.

## 5. Publish and sign

```bash
gh workflow run "Publish Provider Package" --ref "$VERSION" -f version="$VERSION"
```

Run it on the tag, never on `main`: the workflow builds the ref it runs on.
Leave out `go-version`, whose default is the Go version of `go.mod`.

The last job, `sign`, calls `supplychain.yaml` as it is on `main`. It resolves
the version's tag to a digest, then signs and attests that digest. If `sign`
fails after the package was pushed, the package is public and unsigned, and
`supplychain.yaml` can't be started on its own. Report the cause. When it was
temporary, re-run the failed job:

```bash
gh run rerun <databaseId> --failed
```

That uses the same commit of `supplychain.yaml` as the first attempt. When the
cause is in that file, it has to be fixed on `main` first, and only a re-run of
all jobs (`gh run rerun <databaseId>`) picks the fix up. It also builds and
pushes the package again, which can move the version to another digest, so ask
the maintainer before starting it.

## 6. Verify the signature

```bash
IMAGE="ghcr.io/jonasz-lasut/provider-upjet-neon:$VERSION"
IDENTITY="https://github.com/jonasz-lasut/provider-upjet-neon/.github/workflows/supplychain.yaml@refs/heads/main"
ISSUER="https://token.actions.githubusercontent.com"
cosign verify --certificate-identity "$IDENTITY" --certificate-oidc-issuer "$ISSUER" "$IMAGE"
cosign verify-attestation --type spdxjson \
  --certificate-identity "$IDENTITY" --certificate-oidc-issuer "$ISSUER" "$IMAGE" > /dev/null
gh attestation verify "oci://$IMAGE" --repo jonasz-lasut/provider-upjet-neon --cert-identity "$IDENTITY"
```

The three commands check the signature, the SBOM and the SLSA provenance. All
of them exit with 0. If the registry denies access without a login, the package
isn't public: ask the maintainer to change that in the package settings.

## 7. Create the GitHub release

```bash
gh release create "$VERSION" --verify-tag --title "$VERSION" --notes-file "$NOTES"
```

Don't pass `--prerelease`, not even for a beta. The Grype Vulnerability Scan
workflow scans the release GitHub calls the latest, and that's never a
prerelease. Once a stable release exists, ask the maintainer whether a beta
should replace it as the latest: `--latest=false` keeps the scan on the stable
one.

Report the version, the digest `cosign verify` printed, and the release URL.

## Waiting for a run

```bash
gh run list --workflow "<name>" --limit 1 --json databaseId,createdAt,status,url
gh run watch <databaseId> --exit-status
```

A new run takes a few seconds to appear, so check that `createdAt` is later than
the dispatch. Each run has to succeed before the next step.

| Workflow                   | Ref        | Inputs               |
|----------------------------|------------|----------------------|
| `Tag`                      | `main`     | `version`, `message` |
| `Publish Provider Package` | `$VERSION` | `version`            |
