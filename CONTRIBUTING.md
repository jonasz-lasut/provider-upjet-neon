<!--
SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>

SPDX-License-Identifier: CC-BY-4.0
-->

# Contributing

Bug reports, feature requests and pull requests are welcome. Everyone who takes
part follows the [code of conduct](CODE_OF_CONDUCT.md). Report a vulnerability
as described in [SECURITY.md](SECURITY.md), not in an issue.

Open an [issue](https://github.com/jonasz-lasut/provider-upjet-neon/issues)
before you start on a larger change, such as a new kind or a different API. A
bug report needs the versions of the provider and Crossplane, the manifest, and
the conditions and events of the resource. Remove credentials from all of them.

## Making a change

1. Fork the repository, clone your fork and run `make submodules`, which fetches
   the build scripts.
2. Make the change. [CLAUDE.md](CLAUDE.md) describes the layout of the
   repository, the steps to add a resource and the conventions for examples.
3. Never edit a generated file (`zz_*`, `package/crds/`, `examples-generated/`).
   Change its source in `config/` or `cmd/generator/`, and run `make generate`.
4. Add or update the tests. They're table-driven and use only the standard
   library and `go-cmp`.
5. Run `make reviewable`, which generates the code, lints it and runs the unit
   tests, and commit what it changed. Run `make example-lint` if you changed an
   example.
6. Sign off every commit with `git commit -s`, which certifies the
   [Developer Certificate of Origin](https://developercertificate.org/). Commit
   subjects follow [Conventional Commits](https://www.conventionalcommits.org/).
7. Open a pull request against `main` and describe how you tested the change.

## End-to-end tests

`make e2e` runs examples against the Neon API and needs an API key of your own
and a project for the tests. The Testing section of [CLAUDE.md](CLAUDE.md)
describes the setup. You don't need it to open a pull request: a maintainer can
start the same tests on the pull request.

## License

Contributions are licensed under the [Apache License 2.0](LICENSE).
