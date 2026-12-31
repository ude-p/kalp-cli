# Contributing

Thank you for your interest in Kalp CLI. Contributions use issues and pull requests on GitHub.

## Before you start

1. Open an issue or find an existing issue that describes the work.
2. Comment on the issue so a maintainer can assign it to you.
3. Choose an issue from the current milestone when possible. See [ROADMAP.md](ROADMAP.md) and the GitHub milestones.
4. Ask about the design in the issue before you write a large change.

## Development setup

Install Go 1.27.5. Build the CLI and run the checks:

```sh
go build ./...
go test ./...
go vet ./...
```

The CLI binary is built with:

```sh
go build -o bin/kalp ./cmd/kalp
```

## Development environment

You can open the repository in GitHub Codespaces or run the setup script in a local Linux environment with Docker and kubectl:

```sh
bash hack/dev/up.sh
```

The script starts k3d, installs Flux and the Kalp CRDs, runs the controller, forwards the Kalp API on port 8090, and builds the CLI. It loads the environment from `~/.kalp-dev/env`.

The controller image tag is in `hack/dev/controller.version`. Update the tag when you need a new controller build.

To recreate the cluster and local state, run:

```sh
bash hack/dev/reset.sh
```

## Pull requests

Use this workflow for every change:

1. Fork the repository.
2. Create a short branch from `main`.
3. Keep the change focused on one issue.
4. Do not reformat unrelated files.
5. Run `go build ./...`, `go test ./...`, and `go vet ./...`.
6. Update the documentation when behavior changes.
7. Open a pull request and link the issue with `Closes #<issue>`.

The `main` branch is protected. A maintainer reviews and merges every pull request. Use squash merge.

Keep pull requests small. Rebase on `main` when the branch becomes stale. Split a large feature into smaller pull requests when possible.

## Commits

Use a short imperative title. Add a body when the change needs an explanation.

Examples:

- `Add logs command`
- `Fix ServiceAccount token refresh`

## Issues

Include these details in a bug report:

- CLI version or commit.
- Command that you ran.
- Expected result.
- Actual result.
- Sanitized output or logs.

Do not include tokens, kubeconfig files, decrypted secrets, or private keys in an issue.

For a security problem, do not open a public issue. Contact the maintainer privately.

## Code guidelines

- Follow the existing package layout and Go style.
- Keep command output friendly to scripts.
- Keep changes small and limited to the requested task.
- Do not add dependencies unless the task needs them.
- Do not commit decrypted secrets, bearer tokens, or kubeconfig files.
- Do not add configuration for fixed cluster service addresses.
- Grant the least RBAC that a workflow needs.

## Milestones and labels

Maintainers use labels to organize work:

- `area/cli`
- `area/controller`
- `area/dev-env`
- `area/docs`
- `good first issue`
- `help wanted`
- `needs-triage`

Issues for the current release belong to a GitHub milestone. A maintainer reviews the milestone and labels every week.
