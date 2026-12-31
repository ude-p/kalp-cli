#!/usr/bin/env bash
set -euo pipefail

STATE_DIR="${KALP_DEV_DIR:-$HOME/.kalp-dev}"
CLUSTER_NAME="kalp-dev"
BIN_DIR="$STATE_DIR/bin"
export PATH="$BIN_DIR:$PATH"

stop_process() {
	local pidfile="$1"
	if [ ! -f "$pidfile" ]; then
		return
	fi
	local pid
	pid="$(cat "$pidfile")"
	if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
		kill "$pid" 2>/dev/null || true
	fi
	rm -f "$pidfile"
}

stop_process "$STATE_DIR/port-forward.pid"

if command -v k3d >/dev/null 2>&1; then
	k3d cluster delete "$CLUSTER_NAME" >/dev/null 2>&1 || true
fi

rm -rf "$STATE_DIR"

exec bash "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/up.sh"
