# Kalp CLI

Kalp is an open source, self-hosted application platform for Kubernetes. You describe an application in a `.kalp` directory in a Git repository. Kalp watches the repository, builds container images when needed, applies the Kubernetes resources, decrypts SOPS secrets, removes stale resources, and repairs drift.

Kalp CLI manages an application from its repository directory. The CLI edits `.kalp/kalp.yaml`, manages `ApplicationKey` and `Application` resources, handles encrypted secrets locally, reads logs from Loki through the Kubernetes API, and serves MCP tools for agents.

The CLI is in early development. See [ROADMAP.md](ROADMAP.md) for the current status.

## Requirements

- Go 1.27.5 to build from source.
- A kubeconfig with access to the target cluster.
- An editor configured in `$EDITOR` for `kalp sops edit`.
- Fluent Bit and Loki in the `logging` namespace for `kalp logs`.

## Build

```sh
go build -o bin/kalp ./cmd/kalp
```

The binary is written to `bin/kalp`.

## Development environment

Use the Codespaces devcontainer or run the development script:

```sh
bash hack/dev/up.sh
```

The script starts k3d, installs Flux and the Kalp CRDs, runs the controller in the cluster, and builds the CLI. It writes the CLI environment to `~/.kalp-dev/env`.

Run the script again to pull the latest controller image. Use the reset script to recreate the cluster:

```sh
bash hack/dev/reset.sh
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the contribution workflow and [docs/architecture.md](docs/architecture.md) for the controller design.

## Configuration

Global flags apply to every command:

| Flag | Meaning |
| --- | --- |
| `--kubeconfig` | Path to kubeconfig. |
| `--context` | Kubeconfig context. |

The CLI uses kubeconfig for all Kubernetes access. It does not require a Kalp API URL or token.

## Commands

### cluster create

```sh
kalp cluster create production \
  --host ubuntu@203.0.113.10 \
  --ssh-key ~/.ssh/id_ed25519
```

Creates a single-node Ubuntu Kubernetes cluster over SSH and installs the platform. The command:

1. Prepares the host: swap, kernel modules, sysctl, containerd, open-iscsi, NFS client, and disables multipathd.
2. Installs Kubernetes v1.38 packages and runs `kubeadm init`.
3. Removes the single-node control-plane taint and installs Flannel.
4. Installs Flux source and kustomize controllers.
5. Installs Traefik and cert-manager with an internal `kalp@kalp.dev` Let's Encrypt issuer.
6. Installs Longhorn with one replica.
7. Installs the Kalp CRDs, RBAC, and controller.
8. Installs Fluent Bit and Loki.
9. Writes kubeconfig to `~/.kube/<name>.conf`.

Flags:

- `--host`: target Ubuntu host as `USER@HOST`.
- `--ssh-key`: SSH private key path.
- `--ssh-port`: SSH port, default `22`.
- `--kubernetes-minor`: Kubernetes package repository minor version, default `v1.38`.

Requirements and limits:

- Ubuntu host with passwordless `sudo`.
- Single-node clusters only.
- Multi-node and HA support are planned.
- Traefik is installed as a NodePort Service.
- Use `.kalp/manifests/` for advanced ingress resources.

### apply

```sh
kalp apply \
  --url https://github.com/example/payments.git \
  --branch main \
  --registry ghcr.io/example \
  --environment production
```

`apply` does the following:

1. Derives the application name from the repository URL.
2. Defaults the environment to `default`.
3. Creates or updates the `ApplicationKey` request and waits for it to become ready.
4. Applies the `Application` resource to Kubernetes.

### set

`set` edits `.kalp/kalp.yaml` in the current repository. The repository URL comes from `git remote.origin.url`. The environment defaults to `default`.

```sh
kalp set api --image kalp://build --replicas 2 --port 8080
kalp set api --route https://api.example.com:8080/auth,/payments
kalp set workload --name api --cpu 250m --memory 256Mi
kalp set volume --name data --size 10Gi
kalp set config --name app --value LOG_LEVEL=info
kalp set override workload --environment production --name api --replicas 3
```

Before saving, the command makes sure that the `ApplicationKey` resource exists.

### sops key

```sh
kalp sops key
```

Creates or reads the `ApplicationKey` resource and prints the public age key from its status. Use this key to encrypt `.kalp/secrets.enc.yaml`.

### sops edit

```sh
kalp sops edit
```

`edit` does the following:

1. Reads the application key Secret with kubeconfig.
2. Decrypts `.kalp/secrets.enc.yaml` locally.
3. Writes plaintext to a temporary file with restricted permissions.
4. Opens the file in `$EDITOR`.
5. Encrypts the edited YAML locally with SOPS and the application public key.
6. Writes `.kalp/secrets.enc.yaml` and removes the temporary file.

If the file does not exist, editing starts with an empty file.

### logs

```sh
kalp logs <namespace> <application>
kalp logs <namespace> <application> --component build --build latest
kalp logs <namespace> <application> --component workload --workload api --since 1h --tail 200
```

The command queries Loki through the Kubernetes API service proxy. It needs access to `services/proxy` in the `logging` namespace and the Fluent Bit and Loki logging stack.

Flags:

- `--component`: `workload` or `build`.
- `--workload`: workload name.
- `--build`: build ID, build hash, or `latest`.
- `--since`: time range.
- `--tail`: maximum number of lines.

### mcp

```sh
kalp mcp
```

Starts an MCP server on stdio. Start it from the repository directory so the `set_*` tools edit the correct `.kalp/kalp.yaml`.

Tools:

- `apply_application`: applies the `Application` resource to Kubernetes.
- `set_workload`: updates workload fields in `.kalp/kalp.yaml`.
- `set_volume`: updates a volume in `.kalp/kalp.yaml`.
- `set_config`: updates a configuration group in `.kalp/kalp.yaml`.

The `set_*` tools accept `override` to update an environment override and `environment` to select the environment.

MCP does not expose SOPS secret commands. Edit secrets manually with `kalp sops edit`.

## Security notes

- Do not pass secret values as command arguments. They stay in shell history.
- Use `kalp sops edit` for encrypted secrets.
- Keep kubeconfig credentials and private key Secrets out of source control.
- Grant RBAC for `ApplicationKey`, `Application`, key Secrets, logs, and the other resources a workflow needs.

## Related files

- [ROADMAP.md](ROADMAP.md): implemented, planned, and incomplete features.
- [CHANGELOG.md](CHANGELOG.md): project changes.
- [CONTRIBUTING.md](CONTRIBUTING.md): how to contribute.
- [docs/architecture.md](docs/architecture.md): how Kalp and the controller work.
