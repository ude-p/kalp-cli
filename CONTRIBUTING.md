# Contributing

## Development setup

1. Install Go 1.27.5.
2. Run `go build ./...` to compile the CLI.
3. Run `go test ./...` and `go vet ./...` before you open a pull request.

## Code changes

- Keep changes focused on one problem.
- Follow the existing package layout and Go style.
- Keep command output script friendly.
- Do not commit decrypted secrets, bearer tokens, or kubeconfig files.
- Do not add configuration for fixed cluster service addresses.

## Commits

Use a short imperative title. For a larger change, add a body that explains what changed and why.

Examples:

- `Add logs command`
- `Fix service account token refresh`
