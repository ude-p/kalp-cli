# Roadmap

This file shows the high-level status of Kalp and the Kalp CLI. GitHub Milestones track the work for each release. See the [milestones](https://github.com/ude-p/kalp-cli/milestones) for active issues and progress.

## Current focus: Single-node cluster setup

The goal is to validate `kalp cluster create` on a single Ubuntu VM and document the installed platform components.

## Implemented

### CLI

- `kalp apply` creates or updates the `Application` resource.
- `kalp set` edits workloads, volumes, configuration groups, routes, and environment overrides in `.kalp/kalp.yaml`.
- Route configuration supports paths and controller-managed TLS.
- `kalp sops key` prints the application public key.
- `kalp sops edit` decrypts, edits, and re-encrypts `.kalp/secrets.enc.yaml`.
- `kalp logs` reads workload and build logs from Loki through the Kubernetes API service proxy.
- `kalp mcp` serves MCP tools over stdio: `apply_application`, `set_workload`, `set_volume`, and `set_config`.
- `kalp cluster create` installs a single-node Ubuntu Kubernetes cluster with Flannel, Flux, Traefik, cert-manager, Longhorn, Kalp, Fluent Bit, and Loki.
- The CLI creates `ApplicationKey` and `Application` resources with kubeconfig.
- The CLI uses kubeconfig for all Kubernetes access.

### Controller

- `Application` and `Build` custom resources.
- Flux `GitRepository` management and artifact validation.
- `.kalp/kalp.yaml` validation and rendering for workloads, volumes, configuration, and environment overrides.
- Image builds with BuildKit and Cloud Native Buildpacks.
- Server-side apply for generated workloads.
- Stale resource pruning and drift detection and repair.
- SOPS secret decryption into Kubernetes Secrets.
- Raw manifest reconciliation through Flux `Kustomization`.
- Cluster-scoped `ApplicationKey` controller that creates the namespace and age key pair.
- Application controller without an HTTP API server.

### Development

- Controller image workflow that publishes `ghcr.io/ude-p/kalp-controller:latest`.
- Dev image contains the controller binary and CRDs.
- `APP_ENV=dev` uses the `local-path` storage class for generated PVCs.
- Codespaces devcontainer and `hack/dev/up.sh` and `hack/dev/reset.sh`.

## In progress

- End-to-end validation of `kalp cluster create` on a single Ubuntu VM with Lima.
- CI smoke test for the CLI and controller with k3d.

## Planned

- `kalp cluster install` to install Kalp on an existing cluster.
- Multi-node worker support for `kalp cluster create`.
- High-availability control planes for `kalp cluster create`.
- `kalp pause` and `kalp resume` to pause and resume Git reconciliation.
- `kalp delete workload` to delete a workload from an application.
- Released CLI binaries and an install script.
- Public issue templates and pull request templates.
- Scoped RBAC for the controller in place of the dev `cluster-admin` binding.

## Known limitations

- `kalp cluster create` supports single-node Ubuntu clusters only.
- Single-node clusters install Longhorn with one replica and Traefik as a NodePort Service.
- SOPS key rotation is not implemented. `ApplicationKey` returns the existing public key.
- A failed build does not retry on a timer. A new repository revision starts a new build.
- The CLI currently builds from source. There is no release binary yet.
- The development environment uses `cluster-admin` for the controller ServiceAccount. This is for the temporary dev cluster only.
