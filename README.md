# provider-upjet-neon

`provider-upjet-neon` is a [Crossplane](https://crossplane.io/) provider for
[Neon](https://neon.com/). It's generated with
[Upjet](https://github.com/crossplane/upjet) from the
[Neon Terraform provider](https://github.com/neondatabase/terraform-provider-neon),
which is linked into the provider binary: there's no Terraform CLI at runtime.

Every resource exists twice: cluster-scoped in `<group>.neon.crossplane.io`
and namespaced in `<group>.neon.m.crossplane.io`.

| API group      | Kinds                                                                                                                 |
|----------------|-----------------------------------------------------------------------------------------------------------------------|
| `account`      | `APIKey`                                                                                                              |
| `auth`         | `Auth`, `OAuthClient`, `OAuthProvider`, `OAuthServer`, `TrustedDomain`                                                |
| `branch`       | `Branch`, `BackupSchedule`, `CustomDomain`, `Database`, `Endpoint`, `Realtime`, `Role`, `ServiceCredential`, `Snapshot` |
| `dataapi`      | `DataAPI`, `JWKSURL`                                                                                                  |
| `functions`    | `Function`, `Trigger`                                                                                                 |
| `organization` | `APIKey`, `MemberRole`, `SpendingLimit`, `VPCEndpointAssignment`                                                      |
| `project`      | `Project`, `MemberRole`, `Permission`, `VPCEndpointRestriction`                                                       |
| `storage`      | `Bucket`, `BucketObject`                                                                                              |

## Status

All resources are `v1alpha1`. No package is published yet.

Twenty-six kinds have been created, imported and deleted against the Neon
API. `organization.MemberRole` passed the same test with the role its member
already had, so the call that sets a role hasn't run.
`organization.VPCEndpointAssignment` and `project.VPCEndpointRestriction`
haven't run against it: both need an AWS VPC endpoint.

`organization.SpendingLimit` and `branch.BackupSchedule` ran in an
organization on the Launch plan. On the Free plan Neon answered
`Spending limits are available on non-free plans` and
`backup schedule creation is not enabled for this project`. Neon also refuses
a backup schedule on a branch that has a parent.

The Neon Terraform provider returns role passwords and connection URIs only
through ephemeral resources, which Upjet doesn't generate. No managed resource
writes them to a connection Secret.

A `Function` reads its source from a ZIP archive at a path inside the provider
pod, named by `zipFilePathSecretRef`. The provider has no other way to supply
the source. A `DeploymentRuntimeConfig` can mount the archive:
[`examples/deploymentruntimeconfig.yaml`](examples/deploymentruntimeconfig.yaml)
mounts a ConfigMap at `/functions`, and
[`function.yaml`](examples/cluster/functions/v1alpha1/function.yaml) reads
`/functions/function.zip`.

Deleting an `organization.MemberRole` doesn't change the member's role back:
the member keeps the role the resource set. Neon refuses a `Permission` for a
user who is a member of the project's organization.

A `JWKSURL` makes Neon create every role in `roleNames` that's missing, on the
branch of the JWKS URL and on the default branch, and Neon keeps those roles
when the `JWKSURL` is deleted. No managed resource owns such a role. The
[`jwksurl.yaml`](examples/cluster/dataapi/v1alpha1/jwksurl.yaml) example
avoids that: it puts the JWKS URL and a `Role` for its role on the default
branch, and names the role through `roleNamesSelector`, which resolves only
once the `Role` exists.

## Getting started

Install the provider. Packages are published to
`ghcr.io/jonasz-lasut/provider-upjet-neon`, and
[docs/RELEASING.md](docs/RELEASING.md) explains the version numbers.

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-upjet-neon
spec:
  package: ghcr.io/jonasz-lasut/provider-upjet-neon:v0.1.0-beta.5
```

Create a Secret that holds a Neon API key and a ProviderConfig that reads it:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: example-creds
  namespace: crossplane-system
type: Opaque
stringData:
  credentials: |
    {
      "api_key": "<Neon API key>"
    }
---
apiVersion: neon.crossplane.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: Secret
    secretRef:
      name: example-creds
      namespace: crossplane-system
      key: credentials
```

Then create a project:

```yaml
apiVersion: project.neon.crossplane.io/v1alpha1
kind: Project
metadata:
  name: example-project
spec:
  forProvider:
    name: example-project
    orgId: org-example-12345678
    regionId: aws-us-east-2
```

Neon rejects a project without `orgId` when the API key is a personal one.

[`examples/`](examples/) has more, for both scopes. A namespaced resource reads
its credentials from a `ClusterProviderConfig` or from a `ProviderConfig` in its
own namespace: see
[`examples/namespaced/providerconfig/`](examples/namespaced/providerconfig/).

## Developing

```console
make generate   # regenerate APIs, controllers, CRDs and examples from the Terraform provider
make reviewable # generate, lint and test; run before opening a pull request
make run        # run the provider out-of-cluster against the current kubeconfig
make e2e        # deploy to a kind cluster and run the uptest end-to-end tests
```

`provider internal diff-server` serves Upjet's plan service over gRPC. It
computes plans from the resources in each request, without credentials and
without calling the Neon API.

[CLAUDE.md](CLAUDE.md) describes the repository layout and the steps to add a
resource.

## Reporting issues

Open an [issue](https://github.com/jonasz-lasut/provider-upjet-neon/issues) for
a bug report, a feature request or a question.
