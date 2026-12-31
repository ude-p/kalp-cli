# Kalp CLI

Kalp is an open source, self-hosted application platform for Kubernetes. You describe an application in a `.kalp` directory in a Git repository. Kalp watches the repository, builds container images when needed, applies the Kubernetes resources, decrypts SOPS secrets, removes stale resources, and repairs drift.

Kalp CLI manages an application from its repository directory. The CLI edits `.kalp/kalp.yaml`, applies the `Application` resource to Kubernetes, manages encrypted secrets, reads logs from the Kalp API, and serves MCP tools for agents.

The CLI is in early development. See [ROADMAP.md](ROADMAP.md) for the current status.

## Requirements

- Go 1.27.5 to build from source.
- A kubeconfig with access to the target cluster.
- A Kalp API URL for namespace initialization, SOPS keys, and logs.
- An editor configured in `$EDITOR` for `kalp sops edit`.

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

The script starts k3d, installs Flux and the Kalp CRDs, runs the controller in the cluster, forwards the Kalp API on port 8090, and builds the CLI. It writes the CLI environment to `~/.kalp-dev/env`.

Run the script again after you change the controller image tag in `hack/dev/controller.version`. Use the reset script to recreate the cluster:

```sh
bash hack/dev/reset.sh
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the contribution workflow and [docs/architecture.md](docs/architecture.md) for the controller design.

## Configuration

Global flags apply to every command:

| Flag | Environment | Meaning |
| --- | --- | --- |
| `--server` | `KALP_URL` | Kalp API base URL. |
| `--token` | `KALP_TOKEN` | Explicit bearer token. |
| `--kubeconfig` | | Path to kubeconfig. |
| `--context` | | Kubeconfig context. |

Prefer `KALP_TOKEN` over `--token`. A token passed as a flag is visible in shell history and the process list.

The CLI uses kubeconfig and cloud exec plugins for Kubernetes access. For Kalp API calls, it requests short-lived ServiceAccount tokens. The CLI creates a `kalp` ServiceAccount in the application namespace when it initializes the environment.

## Commands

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
3. Makes sure that the `<application>-<environment>` namespace exists.
4. Makes sure that the `kalp` ServiceAccount exists in the namespace.
5. Applies the `Application` resource to Kubernetes.

### set

`set` edits `.kalp/kalp.yaml` in the current repository. The repository URL comes from `git remote.origin.url`. The environment defaults to `default`.

```sh
kalp set api --image kalp://build --replicas 2 --port 8080
kalp set workload --name api --cpu 250m --memory 256Mi
kalp set volume --name data --size 10Gi
kalp set config --name app --value LOG_LEVEL=info
kalp set override workload --environment production --name api --replicas 3
```

Before saving, the command makes sure that the environment namespace and ServiceAccount exist.

### sops key

```sh
kalp sops key
```

Prints the public age key for the application. Use this key to encrypt `.kalp/secrets.enc.yaml`.

### sops edit

```sh
kalp sops edit
```

`edit` does the following:

1. Decrypts `.kalp/secrets.enc.yaml` through the Kalp decrypt API.
2. Writes plaintext to a temporary file with restricted permissions.
3. Opens the file in `$EDITOR`.
4. Encrypts the edited YAML with SOPS and the application public key.
5. Writes `.kalp/secrets.enc.yaml` and removes the temporary file.

If the file does not exist, editing starts with an empty file.

### logs

```sh
kalp logs <namespace> <application>
kalp logs <namespace> <application> --component build --build latest
kalp logs <namespace> <application> --component workload --workload api --since 1h --tail 200
```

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
- Keep `KALP_TOKEN` and kubeconfig credentials out of source control.
- Grant RBAC to the `kalp` ServiceAccount for the API actions your workflow needs.

## Related files

- [ROADMAP.md](ROADMAP.md): implemented, planned, and incomplete features.
- [CHANGELOG.md](CHANGELOG.md): project changes.
- [CONTRIBUTING.md](CONTRIBUTING.md): how to contribute.
- [docs/architecture.md](docs/architecture.md): how Kalp and the controller work.
