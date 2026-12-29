# Kalp CLI

Kalp CLI manages Kalp applications from a repository directory. It edits `.kalp/kalp.yaml`, applies the `Application` resource to Kubernetes, manages encrypted secrets, and reads application logs from the Kalp API.

## Requirements

- Go 1.27.5 to build from source.
- A kubeconfig with access to the target cluster.
- A Kalp API URL for namespace initialization, SOPS keys, and logs.
- `EDITOR` set for `kalp sops edit`.

## Build

```sh
go build -o bin/kalp ./cmd/kalp
```

The binary is written to `bin/kalp`.

## Configuration

Global flags apply to every command:

| Flag | Environment | Meaning |
| --- | --- | --- |
| `--server` | `KALP_URL` | Kalp API base URL. |
| `--token` | `KALP_TOKEN` | Explicit bearer token. |
| `--kubeconfig` | | Path to kubeconfig. |
| `--context` | | Kubeconfig context. |

Prefer `KALP_TOKEN` over `--token`. A token passed as a flag is visible in shell history and the process list.

The CLI uses kubeconfig and cloud exec plugins for Kubernetes access. For Kalp API calls it requests short-lived ServiceAccount tokens. The CLI creates a `kalp` ServiceAccount in the application namespace when it initializes the environment.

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
3. Ensures the `<application>-<environment>` namespace exists.
4. Ensures the `kalp` ServiceAccount exists in the namespace.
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

Before saving, the command ensures the environment namespace and ServiceAccount exist.

### sops key

```sh
kalp sops key
```

Prints the public age key for the application. Use this key to encrypt `.kalp/secrets.enc.yaml`.

### sops edit

```sh
EDITOR=vim kalp sops edit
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

Starts an MCP server on stdio. Start it from the repository directory so `set_*` tools edit the correct `.kalp/kalp.yaml`.

Tools:

- `apply_application`: applies the `Application` resource to Kubernetes.
- `set_workload`: updates workload fields in `.kalp/kalp.yaml`.
- `set_volume`: updates a volume in `.kalp/kalp.yaml`.
- `set_config`: updates a config group in `.kalp/kalp.yaml`.

The `set_*` tools accept `override` to update an environment override and `environment` to select the environment.

MCP does not expose SOPS secrets commands. Edit secrets manually with `kalp sops edit`.

## Security notes

- Do not pass secret values as command arguments. They stay in shell history.
- Use `kalp sops edit` for encrypted secrets.
- Keep `KALP_TOKEN` and kubeconfig credentials out of source control.
- Grant RBAC to the `kalp` ServiceAccount for the API actions your workflow needs.
