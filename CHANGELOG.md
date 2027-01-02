# Changelog

All notable changes to this project are recorded in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). This project does not have a release yet.

## [Unreleased]

### Added

- `kalp apply` command for the `Application` resource.
- `kalp set` command for workloads, volumes, configuration groups, and environment overrides.
- `kalp sops key` and `kalp sops edit` commands for SOPS secrets.
- `kalp logs` command for workload and build logs through the Kubernetes API service proxy.
- `kalp mcp` server with `apply_application`, `set_workload`, `set_volume`, and `set_config` tools.
- `kalp cluster create` command for single-node Ubuntu Kubernetes setup with Flux, Traefik, cert-manager, Longhorn, Kalp, Fluent Bit, and Loki.
- Route paths and controller-managed TLS in `kalp set` and MCP tools.
- Application resource generation and `ApplicationKey` handling.
- Local SOPS secret decryption with the application key Secret.
- Codespaces devcontainer and `hack/dev/up.sh` and `hack/dev/reset.sh` scripts.
- Project documentation: README, roadmap, changelog, contribution guide, and architecture guide.
