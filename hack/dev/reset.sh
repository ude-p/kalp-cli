#!/usr/bin/env bash
set -euo pipefail

STATE_DIR="${KALP_DEV_DIR:-$HOME/.kalp-dev}"
CLUSTER_NAME="kalp-dev"
BIN_DIR="$STATE_DIR/bin"
export PATH="$BIN_DIR:$PATH"

if command -v k3d >/dev/null 2>&1; then
	k3d cluster delete "$CLUSTER_NAME" >/dev/null 2>&1 || true
fi

rm -rf "$STATE_DIR"

exec bash "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/up.sh"
