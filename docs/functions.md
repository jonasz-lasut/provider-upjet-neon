# Function archives

A `Function` (`functions.neon.crossplane.io` or
`functions.neon.m.crossplane.io`) deploys a Neon Function from a ZIP archive
that the provider reads from the file system of its own pod.
`spec.forProvider.zipFilePath` is the path of the archive. No field takes
inline source or a URL, so an archive has to be mounted into the provider pod
before a `Function` can name it.

That suits a provider that several tenants share. The platform team that runs
the provider mounts the archives, and a tenant can't deploy code the team
hasn't provided.

Any volume Kubernetes can mount works. A ConfigMap is enough for archives up
to 1 MiB.

## Restrict the paths

The provider opens the path a `Function` names and uploads the content of the
file to Neon. It doesn't check that the file is an archive or that it's on the
mounted volume, and the pod has other files, such as the token of the
provider's ServiceAccount. Restrict the path wherever tenants can create a
`Function` themselves. This policy admits versioned archives under
`/functions` only:

```yaml
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingAdmissionPolicy
metadata:
  name: neon-function-archives
spec:
  failurePolicy: Fail
  matchConstraints:
    resourceRules:
      - apiGroups:
          - functions.neon.crossplane.io
          - functions.neon.m.crossplane.io
        apiVersions: ["*"]
        operations: ["CREATE", "UPDATE"]
        resources: ["functions"]
  matchConditions:
    - name: not-being-deleted
      expression: "!has(object.metadata.deletionTimestamp)"
  validations:
    - expression: >-
        [object.spec.?forProvider.?zipFilePath, object.spec.?initProvider.?zipFilePath]
        .all(path, !path.hasValue() ||
        path.value().matches('^/functions/[a-z0-9-]+/[0-9]+[.][0-9]+[.][0-9]+[.]zip$'))
      message: zipFilePath must be /functions/<name>/<major>.<minor>.<patch>.zip
---
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingAdmissionPolicyBinding
metadata:
  name: neon-function-archives
spec:
  policyName: neon-function-archives
  validationActions: ["Deny"]
```

The match condition lets a `Function` that was created before the policy, with
a path the policy refuses, be deleted: removing its finalizer is an update.

Every tenant can name every archive this policy admits. To give each namespace
its own archives, store them as `/functions/<namespace>/<name>/<version>.zip`,
limit the policy to `functions.neon.m.crossplane.io` and compare the namespace:

```yaml
validations:
  - expression: >-
      [object.spec.?forProvider.?zipFilePath, object.spec.?initProvider.?zipFilePath]
      .all(path, !path.hasValue() ||
      path.value().matches('^/functions/' + object.metadata.namespace +
      '/[a-z0-9-]+/[0-9]+[.][0-9]+[.][0-9]+[.]zip$'))
    message: zipFilePath must be /functions/<namespace>/<name>/<major>.<minor>.<patch>.zip
```

Don't give those tenants access to the cluster-scoped `Function`, which has no
namespace.

Tenants who create a composite resource don't need access to `Function`. The
Composition sets the path, and must not take it from a field the tenant
controls.

## Example: archives in a Cloud Storage bucket

In this example a release pipeline uploads each version of a function to a
bucket, such as `gs://example-function-archives/hello/1.0.0.zip`, and the
provider pod mounts the bucket read-only at `/functions`. Grant write access to
the bucket to the pipeline only.

The mount uses the
[Cloud Storage FUSE CSI driver](https://docs.cloud.google.com/kubernetes-engine/docs/how-to/cloud-storage-fuse-csi-driver-setup)
of GKE. It's enabled by default on Autopilot clusters and is an add-on on
Standard clusters, and it needs Workload Identity Federation for GKE. The
manifests follow the GKE documentation and haven't been run on a GKE cluster.

Let the ServiceAccount of the provider read the bucket:

```console
gcloud storage buckets add-iam-policy-binding gs://example-function-archives \
  --member "principal://iam.googleapis.com/projects/PROJECT_NUMBER/locations/global/workloadIdentityPools/PROJECT_ID.svc.id.goog/subject/ns/crossplane-system/sa/provider-upjet-neon" \
  --role "roles/storage.objectViewer"
```

Mount the bucket with a `DeploymentRuntimeConfig` and name it in the
`Provider`:

```yaml
apiVersion: pkg.crossplane.io/v1beta1
kind: DeploymentRuntimeConfig
metadata:
  name: provider-upjet-neon
spec:
  deploymentTemplate:
    spec:
      selector: {}
      template:
        metadata:
          annotations:
            gke-gcsfuse/volumes: "true"
        spec:
          containers:
            - name: package-runtime
              volumeMounts:
                - name: function-archives
                  mountPath: /functions
                  readOnly: true
          volumes:
            - name: function-archives
              csi:
                driver: gcsfuse.csi.storage.gke.io
                readOnly: true
                volumeAttributes:
                  bucketName: example-function-archives
                  mountOptions: implicit-dirs,uid=2000,gid=2000
  serviceAccountTemplate:
    metadata:
      name: provider-upjet-neon
---
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-upjet-neon
spec:
  package: ghcr.io/jonasz-lasut/provider-upjet-neon:v0.1.0-beta.5
  runtimeConfigRef:
    name: provider-upjet-neon
```

- `serviceAccountTemplate` sets the name the IAM binding refers to. Without
  it, the ServiceAccount is named after the provider revision, and the name
  changes with every upgrade.
- `uid` and `gid` have to match the user and group the provider runs as,
  because it isn't root. Crossplane uses 2000 for both unless the
  `DeploymentRuntimeConfig` sets a security context.
- `implicit-dirs` makes `hello/` visible in a bucket that has no object for
  the directory itself.

A tenant then deploys version 1.0.0:

```yaml
apiVersion: functions.neon.m.crossplane.io/v1alpha1
kind: Function
metadata:
  name: hello
  namespace: team-a
spec:
  forProvider:
    branchId: br-example-12345678
    name: hello
    projectId: example-project-12345678
    runtime: nodejs24
    slug: hello
    zipFilePath: /functions/hello/1.0.0.zip
  providerConfigRef:
    kind: ClusterProviderConfig
    name: default
```

## Deploy a new version

Upload the archive under a new name and change `zipFilePath`. A changed path
deploys the function again.

Don't replace an archive in place. The provider doesn't notice new content at
an unchanged path, and Cloud Storage FUSE can return the old content from its
cache.
