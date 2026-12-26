#!/bin/sh
# Test of both charts in a real cluster made with kind: the hub starts, the agents find it, charts are there in
# three minutes, a pod that falls gives an alert with its last line, an update keeps the key of the hub.
# Needs docker, kind, kubectl and helm. It makes a cluster of its own and deletes it.
# Usage: sh deploy/kubernetes-test.sh [hub image] [agent image] [node image of kind]
set -eu

hub_image=${1:-kazami-hub:dev}
agent_image=${2:-kazami-agent:dev}
node_image=${3:-}
name=kazami-test-$$
port=${PORT:-18480}
work=$(mktemp -d)
KUBECONFIG=$work/kubeconfig
export KUBECONFIG
charts=$(dirname "$0")/helm
password=kubernetes-test-password
base=http://127.0.0.1:$port
forward=

fail() {
  echo "FAIL: $*" >&2
  kubectl get pods -A >&2 2>/dev/null || true
  for what in statefulset/kazami deployment/kazami-cluster daemonset/kazami-node; do kubectl -n kazami logs "$what" --tail=30 >&2 2>/dev/null || true; done
  kubectl -n kazami get events --sort-by=.lastTimestamp >&2 2>/dev/null | tail -20 || true
  echo "FAIL: $*" >&2
  exit 1
}
cleanup() {
  [ -z "$forward" ] || kill "$forward" 2>/dev/null || true
  kind delete cluster --name "$name" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

# api METHOD PATH [JSON]: a call with the cookies of one browser.
api() {
  curl -sS -b "$work/jar" -c "$work/jar" -X "$1" -H 'Content-Type: application/json' -H "X-Kazami-CSRF: ${csrf:-}" ${3:+-d "$3"} "$base/api/v1$2"
}
# until_true SECONDS COMMAND...
until_true() {
  end=$(($(date +%s) + $1))
  shift
  until "$@"; do
    [ "$(date +%s)" -lt "$end" ] || return 1
    sleep 2
  done
}
open_hub() {
  [ -z "$forward" ] || kill "$forward" 2>/dev/null || true
  kubectl -n kazami port-forward service/kazami "$port:80" >/dev/null 2>&1 &
  forward=$!
  until_true 30 curl -fsS -o /dev/null "$base/readyz" 2>/dev/null
}

cat >"$work/kind.yaml" <<'YAML'
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes: [{ role: control-plane }, { role: worker }]
YAML
kind create cluster --name "$name" --config "$work/kind.yaml" ${node_image:+--image "$node_image"} --wait 120s >"$work/kind.log" 2>&1 || { cat "$work/kind.log" >&2; exit 1; }
for image in "$hub_image" "$agent_image"; do
  for node in $(kind get nodes --name "$name"); do
    docker save "$image" | docker exec -i "$node" ctr -n k8s.io images import - >/dev/null
  done
done
echo "cluster $(kubectl version 2>/dev/null | sed -n 's/^Server Version: //p')"

helm install kazami "$charts/kazami-hub" --namespace kazami --create-namespace --set publicUrl=http://kazami.kazami.svc.cluster.local,storage.size=1Gi \
  --set image.repository="${hub_image%:*}",image.tag="${hub_image##*:}",image.pullPolicy=Never >/dev/null
kubectl -n kazami rollout status statefulset/kazami --timeout=180s >/dev/null || fail "the hub does not start"
open_hub || fail "the hub does not answer"
code=$(kubectl -n kazami logs statefulset/kazami | sed -n 's/.*setup code: \([0-9A-Z-]*\).*/\1/p' | tail -n1)
[ -n "$code" ] || fail "no setup code in the log"
api POST /setup/verify "{\"code\":\"$code\"}" | grep -q expiresAt || fail "setup code"
api POST /setup/apply '{"org":{"name":"Test","slug":"test","timezone":"UTC","timeFormat":"24"},"clusters":true,
  "owner":{"name":"Owner","email":"owner@example.com","password":"'$password'","lang":"en"}}' | grep -q '"type":"done"' || fail "setup"
csrf=$(api GET /me | sed -n 's/.*"csrfToken":"\([^"]*\)".*/\1/p')
[ -n "$csrf" ] || fail "sign in"
token=$(api POST /orgs/test/ingest-keys '{"kind":"agent","name":"kind"}' | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
[ -n "$token" ] || fail "no key for the agent"

# A program that works and one that falls. Its password must not get to the hub.
kubectl create namespace shop >/dev/null
kubectl apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: { name: web, namespace: shop }
spec:
  replicas: 2
  selector: { matchLabels: { app: web } }
  template:
    metadata: { labels: { app: web } }
    spec: { containers: [{ name: web, image: "registry.k8s.io/pause:3.10" }] }
---
apiVersion: apps/v1
kind: Deployment
metadata: { name: crash, namespace: shop }
spec:
  selector: { matchLabels: { app: crash } }
  template:
    metadata: { labels: { app: crash } }
    spec:
      containers:
        - name: crash
          image: $agent_image
          imagePullPolicy: Never
          env: [{ name: DB_PASSWORD, value: S3cretOfTheShop }]
YAML

begin=$(date +%s)
helm install kazami-agent "$charts/kazami-agent" --namespace kazami --set hub=http://kazami.kazami.svc.cluster.local,token="$token",cluster=kind \
  --set image.repository="${agent_image%:*}",image.tag="${agent_image##*:}",image.pullPolicy=Never >/dev/null
seen() { api GET /orgs/test/clusters | grep -q '"host":"'"$name"'-worker"'; }
charts_there() { api GET /orgs/test/containers | grep -o '"name":"shop_web.1".*' | grep -q '"cpu":[0-9]'; }
until_true 180 seen || fail "the node is not in the cluster after three minutes"
until_true $((180 - $(date +%s) + begin)) charts_there || fail "no numbers of pods after three minutes"
echo "from the command to the charts: $(($(date +%s) - begin)) s"
api GET /orgs/test/clusters | grep -q '"denied":\[\]' || fail "the agent lacks rights: $(api GET /orgs/test/clusters | grep -o '"denied":[^]]*]')"
api GET /orgs/test/hosts | grep -q '"code":"\(metrics\|kubernetes_unavailable\)"' && fail "a node has a problem: $(api GET /orgs/test/hosts | grep -o '"problems":[^]]*]')"

told() { api GET /orgs/test/alerts | grep -q '"line":"KAZAMI_TOKEN is not set'; }
until_true 240 told || fail "no alert with the last line of the pod: $(api GET /orgs/test/alerts)"
echo "the alert about the pod: $(api GET /orgs/test/alerts | grep -o '"cause":{[^}]*}' | head -n1)"
api GET /orgs/test/containers | grep -q S3cretOfTheShop && fail "a password of a pod is on the hub"

# An update must not make another key: the data could not be read any more.
key() { kubectl -n kazami get secret kazami -o 'jsonpath={.data.KAZAMI_SECRET_KEY}'; }
before=$(key)
helm upgrade kazami "$charts/kazami-hub" --namespace kazami --reuse-values --set args[0]=--log-level=debug >/dev/null
kubectl -n kazami rollout status statefulset/kazami --timeout=180s >/dev/null || fail "the hub does not start after an update"
[ "$before" = "$(key)" ] || fail "an update has changed the key of the hub"
open_hub || fail "the hub does not answer after an update"
api GET /me | grep -q owner@example.com || fail "the session is lost after an update"
helm uninstall kazami-agent --namespace kazami >/dev/null
kubectl get clusterrole kazami-node >/dev/null 2>&1 && fail "something is left after the agent"
echo "ok"
