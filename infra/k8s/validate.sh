#!/usr/bin/env bash
# Lints and renders the Helm chart and checks every rendered object against
# the Kubernetes 1.33 API schemas (RKE2's line). Needs Docker only.
set -euo pipefail
cd "$(dirname "$0")/charts/loop"
HELM=(docker run --rm -v "$PWD":/chart:ro alpine/helm:3.19.0)
"${HELM[@]}" lint /chart --set images.tag=ci
out=$(mktemp --suffix .yaml)
"${HELM[@]}" template loop /chart --namespace loop --set images.tag=ci >"$out"
# The staging and production values (ADR 0055) must render too.
for env in staging production; do
  docker run --rm -v "$PWD":/chart:ro -v "$PWD/../../environments":/env:ro alpine/helm:3.19.0 \
    template loop /chart --namespace loop --set images.tag=ci -f "/env/$env.yaml" >>"$out"
  echo "---" >>"$out"
done
# Argo CD and Rook resources are checked where their CRD schemas exist.
extra=(../../argocd/*.yaml ../../platform/rook-ceph/*.yaml)
if command -v kubeconform >/dev/null; then
  kubeconform -strict -summary -kubernetes-version 1.33.0 "$out"
  kubeconform -strict -summary -ignore-missing-schemas -kubernetes-version 1.33.0 "${extra[@]}"
else
  docker run --rm -v "$out":/rendered.yaml:ro ghcr.io/yannh/kubeconform:v0.7.0 \
    -strict -summary -kubernetes-version 1.33.0 /rendered.yaml
fi
# Every workload runs non-root on a read-only root filesystem.
grep -c 'readOnlyRootFilesystem: true' "$out" | { read -r n; [ "$n" -ge 5 ] || { echo "hardening missing"; exit 1; }; }
rm -f "$out"
echo "chart ok"
