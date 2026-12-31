#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
STATE_DIR="${KALP_DEV_DIR:-$HOME/.kalp-dev}"
BIN_DIR="$STATE_DIR/bin"
CLUSTER_NAME="kalp-dev"
FLUX_NAMESPACE="flux-system"
KALP_NAMESPACE="kalp-system"

log() {
	printf '[kalp-dev] %s\n' "$*"
}

fail() {
	printf '[kalp-dev] %s\n' "$*" >&2
	exit 1
}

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

wait_for_port() {
	local port="$1"
	local name="$2"
	for _ in $(seq 1 60); do
		if (exec 3<>"/dev/tcp/127.0.0.1/${port}") 2>/dev/null; then
			exec 3>&-
			return 0
		fi
		sleep 1
	done
	fail "timed out waiting for ${name} on port ${port}"
}

wait_for_cluster() {
	for _ in $(seq 1 60); do
		if kubectl cluster-info >/dev/null 2>&1; then
			return 0
		fi
		sleep 2
	done
	fail "cluster did not become ready"
}

if [ "$(id -u)" -eq 0 ]; then
	fail "run this script as the normal user, not with sudo"
fi

mkdir -p "$BIN_DIR"
export PATH="$BIN_DIR:$PATH"

command -v docker >/dev/null 2>&1 || fail "docker is not installed"
command -v kubectl >/dev/null 2>&1 || fail "kubectl is not installed"

log "waiting for Docker"
for _ in $(seq 1 60); do
	if docker info >/dev/null 2>&1; then
		break
	fi
	sleep 2
done
docker info >/dev/null 2>&1 || fail "Docker daemon did not start"

if [ ! -x "$BIN_DIR/k3d" ]; then
	k3d_version="${K3D_VERSION:-$(curl -fsSL https://api.github.com/repos/k3d-io/k3d/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p' | head -n 1)}"
	[ -n "$k3d_version" ] || fail "could not determine k3d version"
	log "installing k3d ${k3d_version}"
	curl -fsSL "https://github.com/k3d-io/k3d/releases/download/${k3d_version}/k3d-linux-amd64" -o "$BIN_DIR/k3d"
	chmod +x "$BIN_DIR/k3d"
fi

if [ ! -x "$BIN_DIR/flux" ]; then
	flux_version="${FLUX_VERSION:-$(curl -fsSL https://api.github.com/repos/fluxcd/flux2/releases/latest | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p' | head -n 1)}"
	[ -n "$flux_version" ] || fail "could not determine Flux version"
	log "installing Flux CLI ${flux_version}"
	curl -fsSL "https://github.com/fluxcd/flux2/releases/download/${flux_version}/flux_${flux_version#v}_linux_amd64.tar.gz" | tar -xz -C "$BIN_DIR" flux
	chmod +x "$BIN_DIR/flux"
fi

if k3d cluster list | awk 'NR > 1 { print $1 }' | grep -qx "$CLUSTER_NAME"; then
	log "starting k3d cluster ${CLUSTER_NAME}"
	k3d cluster start "$CLUSTER_NAME" >/dev/null 2>&1 || true
else
	log "creating k3d cluster ${CLUSTER_NAME}"
	k3d cluster create "$CLUSTER_NAME" --wait
fi

wait_for_cluster

log "installing Flux controllers"
"$BIN_DIR/flux" install --components=source-controller,kustomize-controller
kubectl -n "$FLUX_NAMESPACE" wait \
	--for=condition=Available \
	deployment/source-controller deployment/kustomize-controller \
	--timeout=180s

controller_version="$(tr -d '[:space:]' < "$ROOT_DIR/hack/dev/controller.version")"
[ -n "$controller_version" ] || fail "hack/dev/controller.version is empty"
controller_image="ghcr.io/ude-p/kalp-controller:${controller_version}"

log "pulling ${controller_image}"
docker pull "$controller_image"

log "extracting CRDs"
cid="$(docker create "$controller_image")"
cleanup_cid() {
	if [ -n "${cid:-}" ]; then
		docker rm "$cid" >/dev/null 2>&1 || true
	fi
}
trap cleanup_cid EXIT

rm -rf "$STATE_DIR/crds"
mkdir -p "$STATE_DIR/crds"
docker cp "$cid:/etc/kalp/crds/." "$STATE_DIR/crds/"
docker rm "$cid" >/dev/null
cid=""

log "installing Kalp CRDs"
kubectl apply -f "$STATE_DIR/crds"
kubectl wait --for=condition=Established crd/applications.kalp.io crd/builds.kalp.io --timeout=60s

log "deploying controller"
kubectl create namespace "$KALP_NAMESPACE" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n "$KALP_NAMESPACE" create serviceaccount kalp-controller \
	--dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl create clusterrolebinding kalp-controller-dev \
	--clusterrole=cluster-admin \
	--serviceaccount="${KALP_NAMESPACE}:kalp-controller" \
	--dry-run=client -o yaml | kubectl apply -f - >/dev/null

kubectl apply -f - <<EOF
apiVersion: apps/v1
kind: Deployment
metadata:
  name: kalp-controller
  namespace: ${KALP_NAMESPACE}
spec:
  replicas: 1
  selector:
    matchLabels:
      app.kubernetes.io/name: kalp-controller
  template:
    metadata:
      labels:
        app.kubernetes.io/name: kalp-controller
    spec:
      serviceAccountName: kalp-controller
      containers:
        - name: controller
          image: ${controller_image}
          imagePullPolicy: Always
          env:
            - name: APP_ENV
              value: dev
          ports:
            - name: api
              containerPort: 8090
---
apiVersion: v1
kind: Service
metadata:
  name: kalp-controller
  namespace: ${KALP_NAMESPACE}
spec:
  selector:
    app.kubernetes.io/name: kalp-controller
  ports:
    - name: api
      port: 8090
      targetPort: api
EOF
kubectl -n "$KALP_NAMESPACE" rollout restart deployment/kalp-controller >/dev/null
kubectl -n "$KALP_NAMESPACE" rollout status deployment/kalp-controller --timeout=180s

log "starting API port-forward"
stop_process "$STATE_DIR/port-forward.pid"
kubectl -n "$KALP_NAMESPACE" port-forward svc/kalp-controller 8090:8090 > "$STATE_DIR/port-forward.log" 2>&1 &
echo $! > "$STATE_DIR/port-forward.pid"
wait_for_port 8090 "Kalp API"

log "building Kalp CLI"
(cd "$ROOT_DIR" && go build -o "$BIN_DIR/kalp" ./cmd/kalp)

cat > "$STATE_DIR/env" <<EOF
export PATH="${BIN_DIR}:\$PATH"
export KALP_URL="http://127.0.0.1:8090"
EOF
chmod 600 "$STATE_DIR/env"

for rc in "$HOME/.bashrc" "$HOME/.zshrc"; do
	if [ -f "$rc" ] || [ "$rc" = "$HOME/.bashrc" ]; then
		touch "$rc"
		if ! grep -q 'kalp-dev/env' "$rc"; then
			printf '\n[ -f "%s/env" ] && . "%s/env"\n' "$STATE_DIR" "$STATE_DIR" >> "$rc"
		fi
	fi
done

log "dev environment is ready"
log "KUBECONFIG: ${HOME}/.kube/config"
log "KALP_URL: http://127.0.0.1:8090"
log "environment loaded from ${STATE_DIR}/env"
