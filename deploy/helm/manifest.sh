#!/bin/sh
# Makes deploy/kubernetes/agent.yaml of the chart, for those who live without Helm.
#   sh deploy/helm/manifest.sh [IMAGE_TAG]
set -eu
cd "$(dirname "$0")/../.."
out=deploy/kubernetes/agent.yaml
{
  cat <<'HEAD'
# Kazami in Kubernetes: an agent on every node, and one more that tells about the cluster as a whole.
# Both only read. Neither may see Secrets and ConfigMaps, run commands in pods or change anything.
# This file is made of the chart deploy/helm/kazami-agent: change it there and run deploy/helm/manifest.sh.
#
#   kubectl create namespace kazami
#   kubectl -n kazami create secret generic kazami-agent \
#     --from-literal=KAZAMI_HUB=https://kazami.example.com --from-literal=KAZAMI_TOKEN=kz_ing_…
#   kubectl apply -f agent.yaml
#
# Other settings of the agent go to the same secret: KAZAMI_CLUSTER is the name of the cluster in Kazami,
# KAZAMI_HUB_PIN is for a hub that signs its certificate itself.
apiVersion: v1
kind: Namespace
metadata:
  name: kazami
  labels:
    # The agent of a node reads the numbers and the logs of the machine, so it needs its files.
    pod-security.kubernetes.io/enforce: privileged
HEAD
  # Versions of Helm differ in empty lines.
  helm template kazami-agent deploy/helm/kazami-agent --namespace kazami --kube-version 1.36.0 \
    --set existingSecret=kazami-agent --set-string image.tag="${1:-0}" |
    grep -v -e '^$' -e '^# Source:' -e 'app.kubernetes.io/managed-by:' -e 'app.kubernetes.io/instance:'
} >"$out"
