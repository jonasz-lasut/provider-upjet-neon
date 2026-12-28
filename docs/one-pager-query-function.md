# Query function

* Owner: @jonasz-lasut (Jonasz Małecki)
* Reviewers: provider-upjet-neon maintainers
* Status: draft, revision 0.1 (a proposal: nothing is built and the open
  questions are undecided)

## Summary

`function-neon-query` is a composition function that runs one read-only
query against the Neon API in a pipeline step and writes the result to the
status of the composite resource or to the pipeline context. It looks up
what a Composition can't get from a managed resource of this provider, such
as the identifier of a project that is known by name. The model is
[function-aws-query](https://github.com/upbound/function-aws-query)
(Jonasz, 2026-12-28), and the Input keeps its field names.

Secrets are out of scope: neither the status nor the context is a place for
a connection URI, a role password or an API key.

## Background

The managed resources of this provider address Neon objects by identifier.
Of the 29 kinds, 24 take a `projectId` and 19 a `branchId`. A reference or a
selector fills those fields when the project or the branch is a managed
resource in the same control plane. When it isn't, the Composition needs the
identifier itself. Neon generates it, so it has to be looked up from a name.

Five kinds take an `orgId`: the four of the `organization` group and
`Project`, where Neon requires it when the API key is a user's personal key
and not an organization's. No kind represents an organization, so no
reference fills that field.

## Input

A step selects one query type, passes its parameters and names a target.

```yaml
- step: find-project
  functionRef:
    name: function-neon-query
  input:
    apiVersion: neon.fn.crossplane.io/v1beta1
    kind: Input
    queryType: ListProjects
    parameters:
      orgId: org-example-12345678
      name: shop
    target: status.project
    skipQueryWhenTargetHasData: true
  credentials:
  - name: neon-creds
    source: Secret
    secretRef:
      namespace: crossplane-system
      name: neon-creds
```

The Input has five fields, each with the name and the meaning it has in the
model's
[`input.go`](https://github.com/upbound/function-aws-query/blob/4c268b3cf0c02575ce3d1c9ac2dedc78748bff89/input/v1beta1/input.go).

| Field | Meaning |
|---|---|
| `queryType` | The query to run. Required. |
| `parameters` | String arguments of the query. |
| `parametersRef` | A `status.`, `context.` or `spec.` path to a string map that overrides `parameters`. |
| `target` | The `status.` or `context.` path the result is written to. Required. |
| `skipQueryWhenTargetHasData` | Skips the query once the target has data. |

The model has six more fields. `region`, `regionRef`, `filters`,
`filtersRef` and `identity` have no counterpart: Neon has one API host, no
filter syntax and no role to assume. `queryIntervalMinutes` is left out. The
model records the time of the last query as an extra item of the result
list, and `skipQueryWhenTargetHasData` then treats a result without a match
as data.

## Query types

The first three query types return the identifiers Background names:
`orgId`, `projectId` and `branchId`.

| `queryType` | Neon API | Parameters | Fields of a result item |
|---|---|---|---|
| `ListOrganizations` | `GET /users/me/organizations` | `name` | `id`, `name`, `handle`, `plan` |
| `ListProjects` | `GET /projects` | `orgId`, `name` or `search` | `id`, `name`, `orgId`, `regionId`, `pgVersion` |
| `ListBranches` | `GET /projects/{project_id}/branches` | `projectId` (required), `name` or `search` | `id`, `name`, `projectId`, `parentId`, `default`, `protected` |

A field name is the camelCase form of the name in the Neon API.

Every result is a list, and no match is an empty list, as in the list
queries of function-aws-query. An empty list isn't data to
`skipQueryWhenTargetHasData`, so with that field set the query runs on every
reconcile until the object exists.

`name` is an exact match, which the function applies to the items Neon
returns. `search` is Neon's own parameter of the project and branch lists
and is passed through. Neon documents it as a match on a partial name or
identifier, and against the API on 2026-12-28 it matched any part of a name
and ignored case.

A name isn't unique: Neon accepted two projects with the same name in one
organization on 2026-12-28. `ListProjects` then returns both.

The project and branch lists are paginated, and the function reads every
page. Against the API on 2026-12-28 the project list returned a cursor with
its last page too, so the function stops at an empty page.

A Neon error becomes a fatal result with Neon's message. With a personal API
key, `ListProjects` without `orgId` fails that way: `org_id is required, you
can find it on your organization settings page`.

Candidates for later are the endpoints of a branch with their hosts, the AI
Gateway URL of a branch, the snapshots of a project and the regions an
organization can use. The region list needs a personal API key: the
Terraform provider documents that Neon refuses an organization key for
`GET /regions`.

## Credentials

The function reads a credentials block named `neon-creds`. Its `credentials`
key is the JSON document the provider's ProviderConfig Secret contains, so
one Secret can be used for both:

```json
{
  "api_key": "<Neon API key>"
}
```

The Composition names the Secret. Someone who can create a composite
resource can't choose another one, but with `parametersRef` on a `spec.` path
they choose what is queried with that key.

## Implementation

The function is written in Go on `function-sdk-go` and calls Neon through
`github.com/kislerdm/neon-sdk-go`, the client the Terraform provider uses.
That SDK builds a URL by concatenation and escapes nothing: `search`,
`org_id` and `cursor` in the query string, the project identifier in the
path. The function escapes every value it passes, and `parametersRef` can
make the parameters user input.

## Alternatives

### The Terraform provider's data sources

The Neon Terraform provider has eight data sources, and a function can read
them without Terraform: it links the provider and calls `ReadDataSource` on
the in-process provider server. A throwaway program did that for
`neon_branches` against a canned API response on 2026-12-28. No query would
need code of its own, and a new upstream data source would become a query
type with a version bump.

The data sources cover the branch list. None lists projects or
organizations: `neon_project` and `neon_organization` require an `id`. Two
of the three lookups would still be hand-written, next to a dependency on
the whole Terraform provider.

### Observe-only managed resources

When the identifier is known, an Observe-only `Project` or `Branch` needs no
function: its status has the attributes of the Terraform resource, and the
provider keeps them current. Its external name is the identifier, so it
can't search by name.

### A lookup kind in the provider

A managed resource that searches by name would need no second package. Its
result is available later than a function's: the resource has to be created
and observed before another resource can use its status, and a function's
result is available to the next step of the same pipeline run.

## Open questions

1. Which repository contains the function? The proposal is a repository of
   its own, `jonasz-lasut/function-neon-query`, with a package on
   `ghcr.io/jonasz-lasut`. function-aws-query, function-msgraph and
   function-azresourcegraph each have their own repository. The cost is a
   second repository to release and keep current. A directory in this
   repository would share the `neon-sdk-go` version `go.mod` already pins,
   but the `Makefile` here builds one provider package, and
   [RELEASING.md](RELEASING.md) maps a version to a release of the Terraform
   provider, which the function doesn't use.
2. Do the three query types work with an organization API key? The
   Terraform provider's README recommends that kind of key for most
   resources, so a shared Secret is likely to contain one. Only a personal
   key was tested. The SDK documents that an organization key needs no
   `orgId`, and that `GET /users/me/organizations` returns the one
   organization that owns such a key. The proposal is to test all three with
   an organization key before the first release.
