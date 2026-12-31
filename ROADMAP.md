# Roadmap

This file shows the high-level status of Kalp and the Kalp CLI. GitHub Milestones track the work for each release. See the [milestones](https://github.com/ude-p/kalp-cli/milestones) for active issues and progress.

## Current focus: Alpha dev environment

The goal is a test environment where a developer can open the CLI repository in Codespaces, deploy a sample application, and test the CLI and controller together.

## Implemented

### CLI

- `kalp apply` creates or updates the `Application` resource.
- `kalp set` edits workloads, volumes, configuration groups, and environment overrides in `.kalp/kalp.yaml`.
- `kalp sops key` prints the application public key.
- `kalp sops edit` decrypts, edits, and re-encrypts `.kalp/secrets.enc.yaml`.
- `kalp logs` reads workload and build logs from Loki through the Kubernetes API service proxy.
- `kalp mcp` serves MCP tools over stdio: `apply_application`, `set_workload`, `set_volume`, and `set_config`.
- The CLI creates `ApplicationKey` and `Application` resources with kubeconfig.
- `kalp sops key` reads the public key from `ApplicationKey` status.
- `kalp sops edit` reads the key Secret with kubeconfig and encrypts and decrypts locally.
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

- End-to-end test of the Codespaces environment.
- Sample application repository for CLI and controller tests.
- CLI bootstrap for a new namespace with a k3d kubeconfig. The k3d kubeconfig uses a client certificate, but the initial API namespace call needs a bearer token.
- CI smoke test for the CLI and controller with k3d.

## Planned

- `kalp cluster create` to provision a Kubernetes cluster on a VM.
- `kalp cluster install` to install Kalp on an existing cluster.
- `kalp pause` and `kalp resume` to pause and resume Git reconciliation.
- `kalp delete workload` to delete a workload from an application.
- Released CLI binaries and an install script.
- Public issue templates, pull request templates, and `CODEOWNERS`.
- Scoped RBAC for the controller in place of the dev `cluster-admin` binding.

## Known limitations

- SOPS key rotation is not implemented. The key endpoint returns the existing public key.
- A failed build does not retry on a timer. A new repository revision starts a new build.
- The CLI currently builds from source. There is no release binary yet.
- The development environment uses `cluster-admin` for the controller ServiceAccount. This is for the temporary dev cluster only.
