---
name: remediate-cves
description: Use when asked to fix CVEs, GHSA advisories, or Grype and code-scanning findings on a provider-upjet-neon release, or to cut a security release (e.g. "fix the CVEs from grype", "patch the vulnerabilities on the latest release"). Not for routine dependency updates, which Renovate proposes, and not for moving to another upstream version (see docs/RELEASING.md).
---

# Remediating CVEs

`.github/workflows/grype-scan.yaml` scans the image of the latest GitHub release
every Monday and uploads the findings to code scanning under
`refs/tags/<version>`. Fixing them takes a new release, cut from the affected
one so that it contains the fixes and nothing else that was merged to `main`.

Two rules hold throughout:

- **Never bump `github.com/neondatabase/terraform-provider-neon` to fix a
  CVE.** Another upstream version changes the generated CRDs and the provider's
  own version number, so it's a change of its own (see `docs/RELEASING.md`). If
  it's the only fix for a finding, halt at step 4.
- **Push, tag and publish nothing before the maintainer confirms step 5.**

## 1. Branch from the affected release

```bash
git fetch origin --tags
TAG=$(gh release view --json tagName -q .tagName)   # v0.1.0-beta.5
BRANCH="release-${TAG#v}"                           # release-0.1.0-beta.5
git switch "$BRANCH" || git switch -c "$BRANCH" "$TAG"
```

The branch starts at the tag, never at the head of `main`. Its name contains the
whole version because several betas have the same `X.Y`, and CI runs on every
`release-*` branch. `release not found` means there's no release to fix.

## 2. List the findings

```bash
gh api "repos/{owner}/{repo}/code-scanning/analyses?ref=refs/tags/$TAG&per_page=1" --jq '.[].created_at'
```

No date, or a 404 with `no analysis found`, means this release was never
scanned, and an empty list of alerts would say nothing about it. The hint about
a missing token scope that `gh` prints after the 404 isn't the cause. Start the
scan, wait for it, and check again:

```bash
gh workflow run "Grype Vulnerability Scan" --ref main
```

Then read the open alerts, with `ref` in the request. Without it the API returns
the alerts of the default branch only, and filtering those by tag prints nothing:

```bash
gh api "repos/{owner}/{repo}/code-scanning/alerts?ref=refs/tags/$TAG&state=open" --paginate \
  --jq '.[] | {number, rule: .rule.id, severity: .rule.security_severity_level, found: .most_recent_instance.message.text}'
gh api "repos/{owner}/{repo}/code-scanning/alerts/<number>" --jq .rule.help   # package, version, fix version
```

Keep the whole list for step 4. One vulnerability can appear twice, under its
GO and its CVE identifier.

## 3. Fix them on the branch

The image contains the `provider` binary and a distroless base, so the package
in the alert decides the fix:

| Package in the alert | Fix |
|----------------------|-----|
| a Go module | `go get <module>@<fix version> && go mod tidy` |
| `stdlib` | the Go version, in both places below |
| anything from the base image | the digest in `cluster/images/provider-upjet-neon/Dockerfile`: `docker buildx imagetools inspect gcr.io/distroless/static:latest` prints the current one |

Go by the package, not by the description: a `stdlib` finding can describe
`golang.org/x/net`, because the standard library contains a copy of parts of it.

The Go version is written in two places, which must agree:

- the `go` directive in `go.mod`, which `ci.yml` and `e2e.yaml` read
- the default of the `go-version` input in
  `.github/workflows/publish-provider-package.yml`, which the release is built
  with, and which Renovate doesn't update

`GO_REQUIRED_VERSION` in the `Makefile` isn't a third: it's a minor version that
no target reads. The Terraform CLI (`TERRAFORM_VERSION`) isn't in the image
either, so it can't be the source of a finding.

Check the result:

```bash
make reviewable
git status --porcelain
git diff "$TAG" -- go.mod | rg '^[-+].*terraform-provider-neon'   # prints nothing
BIN=$(mktemp -d)/provider
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$BIN" ./cmd/provider && grype "file:$BIN"
```

Only the files you edited, `go.mod` and `go.sum` should have changed. A diff in
`apis/`, `internal/controller/` or `package/crds/` means a bump changed the
generated code: show it to the maintainer before going on. Grype on the binary
covers the Go modules and `stdlib`, not the base image.

Commit as `fix(security): <subject>`, with the identifiers of the fixed findings
in the body.

## 4. Compare against the list

Every alert from step 2 is in one of three groups:

- **Fixed.** If all of them are, go to step 5.
- **Fixed only by another version of the Neon Terraform provider.** Halt: no
  push, no tag, no package. Leave the commits on the local branch and report:

  ```
  WARNING - upstream provider update required
  <ID> needs terraform-provider-neon <version>, which this flow doesn't apply.
  Move main to it as docs/RELEASING.md describes, together with the other
  fixes, and cut that release. The other fixes are on <branch>, not pushed.
  ```

  A release now would need a second one as soon as the upstream version moves.
- **No fixed version exists.** Name it in step 5, where the maintainer decides
  whether to release without it.

## 5. Get the version and confirmation

`docs/RELEASING.md` has no version for a fix between two upstream releases, so
ask the maintainer for it and set `VERSION`. It has to be a semantic version
that sorts after `$TAG`, and it can't be the next beta number, which belongs to
the next upstream beta. The maintainer can also decide to land the fixes on
`main` and wait for the next regular release.

Write release notes that list each finding and what it affected to a file
outside the repository, and set `NOTES` to its path. Show the maintainer the
diff, the list from step 4, `$VERSION` and the notes. **Stop until the
maintainer confirms all of it.**

## 6. Release

```bash
git push -u origin "$BRANCH"
SHA=$(git rev-parse HEAD)
gh run list --workflow CI --branch "$BRANCH" --commit "$SHA" --json databaseId,conclusion,url
```

Once CI succeeds on `$SHA`, follow steps 4 to 7 of
[cut-release](../cut-release/SKILL.md) with two differences:

- The Tag workflow runs on the branch:
  `gh workflow run Tag --ref "$BRANCH" -f version="$VERSION" -f message="Security release $VERSION"`.
- `gh release create` gets `--latest`, so the next scan covers this release.

Publish Provider Package still runs on the new tag, and still signs the package
itself.

## 7. Confirm and report

Start the Grype Vulnerability Scan workflow on `main` again, and repeat both
queries of step 2 with `$VERSION` as the tag. The scan has a date and no alert
is open, apart from those the maintainer accepted in step 4.

The next regular release is cut from `main`, so check that `main` has the same
fixes, and propose a pull request for those it lacks. Report the findings fixed,
the version, and anything still open.
