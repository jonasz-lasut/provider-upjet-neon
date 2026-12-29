<!--
SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>

SPDX-License-Identifier: CC-BY-4.0
-->

# Security policy

## Reporting a vulnerability

Report a vulnerability through GitHub, not in a public issue: open the
[Security tab](https://github.com/jonasz-lasut/provider-upjet-neon/security) of
this repository and choose **Report a vulnerability**. The report is visible
only to you and the [maintainers](OWNERS.md).

Include:

- the version of the provider and of Crossplane
- the steps that reproduce the problem
- what an attacker gains from it

Leave out Neon API keys, passwords and connection URIs, also in logs and
manifests.

The fix and its disclosure are discussed in the report. A confirmed
vulnerability is published as a
[security advisory](https://github.com/jonasz-lasut/provider-upjet-neon/security/advisories)
that names the fixed version.

A vulnerability in Crossplane itself goes to the
[Crossplane project](https://github.com/crossplane/crossplane/blob/main/SECURITY.md).

## Versions that get fixes

| Version         | Fix                                |
|-----------------|------------------------------------|
| beta            | in the next version, never a patch |
| stable `v0.x.0` | in a patch release, `v0.x.1`       |

[docs/RELEASING.md](docs/RELEASING.md) explains the version numbers and how to
verify the signature of a package.
