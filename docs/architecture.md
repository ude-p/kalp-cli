# Architecture

Kalp is an application platform for Kubernetes. A Git repository contains the application code and a `.kalp` directory. Kalp reads the `.kalp` directory and makes the Kubernetes cluster match it.

The CLI and the controller have separate jobs:

- The CLI edits application files and applies the `Application` resource.
- The controller watches `Application` resources and manages the Kubernetes resources.

## Components

Kalp runs one manager process with three controllers:

- The Application controller manages the `Application` lifecycle.
- The Build controller manages `Build` resources and build Jobs.
- The ApplicationKey controller creates application namespaces and age key pairs.

Flux provides Git artifacts and reconciles raw manifests.

```text
Git repository
  -> Flux GitRepository artifact
     -> Application controller
        -> configuration plan (ConfigHash and BuildHash)
           -> Build controller
              -> build Jobs
              -> registry image
           -> workload apply (server-side apply, prune, drift)
        -> Flux Kustomization (raw manifests)

ApplicationKey
  -> ApplicationKey controller
     -> namespace
     -> age key Secret
```

## Application resource

`Application` is the main Kalp custom resource. It selects the repository, registry, and environment.

| Spec field | Meaning |
| --- | --- |
| `repository.url` | Git repository URL. |
| `repository.branch` | Branch that Flux watches. |
| `repository.secretRef` | Optional Secret name for the Flux GitRepository. |
| `registry` | Container registry for built images. |
| `environment` | Environment override name in `kalp.yaml`. |

Status fields:

| Status field | Meaning |
| --- | --- |
| `processedRevision` | Artifact revision that completed validation, build handling, workload apply, and manifest reconciliation. |
| `configHash` | Configuration hash of the applied workload plan. |
| `buildHash` | Build hash from the latest ready Build applied to workloads. |
| `hasManifests` | Whether the current configuration has raw manifests. |
| `conditions` | `Ready` and `DriftDetected` conditions. |

`Ready` reasons include `InvalidRepositoryURL`, `DuplicateRepository`, `MissingKey`, `InvalidSecrets`, `InvalidConfiguration`, `InvalidBuild`, `BuildInProgress`, `BuildFailed`, and `Ready`. `DriftDetected` uses reason `ManagedResourceChanged`.

## `.kalp` directory

```text
.kalp/
├── kalp.yaml
├── secrets.enc.yaml
└── manifests/
```

`kalp.yaml` is required. `secrets.enc.yaml` and `manifests/` are optional. Kalp rejects unexpected files in `.kalp/`.

`kalp.yaml` defines workloads, volumes, configuration groups, and environment overrides. A workload becomes a Deployment, StatefulSet, or Job. A workload with ports also gets a Service. A workload with routes gets an Ingress with prefix paths. Routes with `tls: true` get controller-managed TLS settings and cert-manager configuration. Advanced ingress resources belong in `.kalp/manifests/`.

Volumes become PersistentVolumeClaims. Kalp uses the `longhorn` storage class by default. In development mode, it uses `local-path`.

Raw Kubernetes manifests live in `.kalp/manifests/`. Flux reconciles them through an owned `Kustomization` named `kalp-<application>`. The Kustomization points to `./.kalp/manifests` in the same GitRepository and targets the Application namespace.

## Hashes

Kalp uses three hashes to decide what to rebuild and re-render.

| Hash | Inputs | Purpose |
| --- | --- | --- |
| `ConfigHash` | Files in `.kalp/` except `.kalp/manifests/`. | Triggers workload rendering when configuration changes. |
| `SourceHash` | Regular files outside `.kalp/`, including paths and content. | Captures source files and Dockerfile contents. |
| `BuildHash` | `SourceHash`, registry, and resolved build units. | Triggers image builds and names image tags. |

Environment overrides apply before Kalp calculates `BuildHash`. A change to replicas or ports changes `ConfigHash` only. A change to a Dockerfile, target, registry, or source file changes `BuildHash`.

## Reconciliation

Reconciliation is the loop where Kalp compares the desired state with the cluster and applies the difference.

The Application controller runs one pipeline on each reconcile:

1. Make sure that managed resources match their recorded fingerprints. If a managed resource changed or disappeared, set `DriftDetected`.
2. Load the application private key when its Secret exists. Create or update the owned Flux `GitRepository`.
3. Wait for a ready artifact for the current GitRepository generation.
4. For a new revision or drift repair, download the artifact and validate configuration.
5. For a new revision, validate raw manifests, derive build units, calculate `BuildHash`, and create or update the owned `<application>-build` Build resource.
6. Wait for the Build status to match the current Build generation and hash.
7. Plan and apply workloads when configuration, build, or drift requires it.
8. Reconcile the Flux Kustomization for `.kalp/manifests`.
9. Set `Ready=True` and record `processedRevision` for a new revision.

A configuration error stops reconciliation and sets `Ready=False`. A failed Build sets `BuildFailed` and blocks workload apply.

## Builds

When a workload uses `kalp://build`, the Application controller creates one owned `Build` resource per Application. The Build spec contains the artifact URL and digest, the build hash, and build units.

The Build controller creates one Job for each build unit. A Job downloads the artifact in an init container, verifies its digest, builds the image, and pushes it to the registry. Images use the build hash as their tag.

Build mode is chosen for each unit:

- BuildKit is used when the unit Dockerfile exists in the artifact.
- Cloud Native Buildpacks are used when the unit uses the default Dockerfile with no target and no Dockerfile exists.

The Build controller cancels unfinished Jobs from an older build hash before it starts new Jobs. It records `observedGeneration`, `buildHash`, and a `Ready` condition with reason `Building`, `Ready`, or `Failed`.

A failed Build is terminal for that Build spec. A new repository revision starts a new build attempt.

## Workloads and drift

Kalp applies generated resources with server-side apply. Server-side apply records which field manager owns each field. Kalp uses the field manager name `kalp`.

After apply, Kalp reads each live object and stores a fingerprint in the `kalp.io/applied-hash` annotation. Watch events record managed resource changes. The drift check compares live fingerprints with stored annotations.

Kalp prunes resources with an older configuration hash. It also prunes built-image workload Jobs with an older build ID. A successful workload apply removes the drift condition.

## Secrets

Kalp uses one age key pair for each Application. The keys live in the Secret `<application>-sops-key` in the Application namespace. The Application owns this Secret.

`.kalp/secrets.enc.yaml` is SOPS-encrypted YAML with one key group and an age master key that matches the Application private key. During reconciliation, Kalp decrypts the file, checks the integrity code, and creates one Kubernetes Secret per top-level group. Each Secret is named `<application>-<group>`.

Encryption and decryption happen on the client. Use `kalp sops key` to get the public key and `kalp sops edit` to edit secrets.

## ApplicationKey

`ApplicationKey` is a cluster-scoped request for an application namespace and key pair.

```yaml
apiVersion: kalp.io/v1alpha1
kind: ApplicationKey
metadata:
  name: payments-production
spec:
  application: payments
  environment: production
```

The controller derives the namespace `<application>-<environment>` and the Secret `<application>-sops-key`. It creates the namespace with Kalp labels, creates the age key pair when missing, and returns the existing public key when the Secret already exists.

The controller sets `status.namespace`, `status.secretName`, `status.publicKey`, and the `Ready` condition. Deleting `ApplicationKey` does not delete the namespace or the key Secret. Deleting the namespace deletes the Secret.

## Logs

Fluent Bit collects container logs and sends them to Loki. The CLI queries Loki through the Kubernetes API service proxy:

```text
GET /api/v1/namespaces/logging/services/http:loki:3100/proxy/loki/api/v1/query_range
```

The Kubernetes API server authenticates the caller and checks `services/proxy` permission in the `logging` namespace. The CLI resolves the application and its build hash through Kubernetes, builds the LogQL query, and prints JSON lines.

## Cluster creation

`kalp cluster create` connects to a single Ubuntu host over SSH. It prepares the host, initializes Kubernetes with kubeadm, installs Flannel, and then installs Flux, Traefik, cert-manager, Longhorn, Kalp, Fluent Bit, and Loki. It writes kubeconfig to `~/.kube/<name>.conf` and leaves the cluster under user control.

## Ownership

Kubernetes owner references establish lifecycle ownership. Server-side apply establishes field ownership.

```text
Application
├── GitRepository
├── Kustomization
├── Build
│   └── build Jobs
├── key Secret
└── generated workloads
    ├── ConfigMap
    ├── Secret
    ├── PersistentVolumeClaim
    ├── Deployment
    ├── StatefulSet
    ├── workload Job
    ├── Service
    └── Ingress

Flux owns raw manifests under .kalp/manifests.
```

Deleting an Application removes its owned resources through Kubernetes garbage collection.

## Development mode

The controller checks `APP_ENV=dev` in two places:

- The Application controller uses the `local-path` storage class for generated PVCs.
- The manager disables leader election.

When `APP_ENV=dev` is set outside a pod, the manager loads a kubeconfig. Inside a pod, it uses the in-cluster ServiceAccount token and CA certificate. The dev cluster uses `APP_ENV=dev` and a ServiceAccount with a development-only `cluster-admin` binding.
