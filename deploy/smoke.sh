#!/bin/sh
# Smoke test of the hub image: start, UI, setup and sign-in, metrics, data survives kill -9 and a restart, clean stop.
# Then the agent image: it finds the hub and sends metrics.
# Usage: sh deploy/smoke.sh [hub image] [agent image]
set -eu

image=${1:-kazami-hub:dev}
agent_image=${2:-kazami-agent:dev}
name=kazami-smoke-$$
# A key for this test only.
jar=$(mktemp)
password=smoke-test-password
key=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=

fail() { echo "FAIL: $*" >&2; docker logs "$name" >&2 2>/dev/null || true; docker logs "$name-agent" >&2 2>/dev/null || true; exit 1; }
cleanup() {
  docker rm -f "$name-agent" "$name" >/dev/null 2>&1 || true
  docker volume rm "$name" >/dev/null 2>&1 || true
  rm -f "$jar"
}
trap cleanup EXIT

# api METHOD PATH [JSON]: a call with the cookies of one browser.
api() {
  curl -sS -b "$jar" -c "$jar" -X "$1" -H 'Content-Type: application/json' -H "X-Kazami-CSRF: ${csrf:-}" ${3:+-d "$3"} "$base/api/v1$2"
}

wait_ready() {
  port=$(docker port "$name" 8080/tcp | head -n1 | sed 's/.*://')
  base=http://127.0.0.1:$port
  for _ in $(seq 1 60); do
    curl -fsS -o /dev/null "$base/readyz" 2>/dev/null && return 0
    sleep 0.5
  done
  fail "hub is not ready in 30 s"
}

# Without the environment the hub must explain what is wrong and exit with code 2.
code=0
out=$(docker run --rm "$image" 2>&1) || code=$?
[ "$code" = 2 ] || fail "exit code without environment is $code, want 2"
echo "$out" | grep -q "openssl rand -base64 32" || fail "no hint about the key: $out"

docker run -d --name "$name" --read-only --cap-drop ALL -p 127.0.0.1::8080 -p 127.0.0.1::4318 -v "$name:/var/lib/kazami" \
  -e KAZAMI_SECRET_KEY=$key -e KAZAMI_PUBLIC_URL=http://localhost:8080 "$image" >/dev/null
wait_ready
curl -fsS "$base/healthz" | grep -q '"ok"' || fail "healthz"
page=$(curl -fsS "$base/hosts/web-01.example.com")
echo "$page" | grep -q '<div id="app">' || fail "UI page is not served"
script=$(echo "$page" | sed -n 's/.*src="\(\/assets\/[^"]*\.js\)".*/\1/p' | head -n1)
[ -n "$script" ] || fail "no script on the page"
curl -fsS -o /dev/null -D - "$base$script" | grep -qi "cache-control:.*immutable" || fail "asset caching"

# The wizard: the code from the log, then the owner is signed in.
api GET /instance | grep -q '"configured":false' || fail "a new hub must not be configured"
code=$(docker logs "$name" 2>&1 | sed -n 's/.*setup code: \([0-9A-Z-]*\).*/\1/p' | tail -n1)
[ -n "$code" ] || fail "no setup code in the log"
api POST /setup/verify "{\"code\":\"$code\"}" | grep -q expiresAt || fail "setup code"
api POST /setup/apply '{"org":{"name":"Smoke","slug":"smoke","timezone":"UTC","timeFormat":"24"},
  "owner":{"name":"Owner","email":"owner@example.com","password":"'$password'","lang":"en"},
  "signin":{"sso":false},"mail":{"enabled":false},"ai":{"enabled":false},
  "data":{"retention":{"metrics":30,"logs":14},"backups":false}}' | grep -q '"type":"done"' || fail "setup"
api GET /me | grep -q '"owner@example.com"' || fail "the owner is not signed in after the setup"

# Metrics: a key, one point over OTLP, a query. The point must survive kill -9.
csrf=$(api GET /me | sed -n 's/.*"csrfToken":"\([^"]*\)".*/\1/p')
token=$(api POST /orgs/smoke/ingest-keys '{"name":"smoke","project":null}' | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
[ -n "$token" ] || fail "no ingest key"
otlp=http://127.0.0.1:$(docker port "$name" 4318/tcp | head -n1 | sed 's/.*://')
curl -fsS -o /dev/null -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d '{"resourceMetrics":[{"scopeMetrics":[{"metrics":[
  {"name":"smoke_test","gauge":{"dataPoints":[{"timeUnixNano":"'"$(date +%s)"'000000000","asInt":"42"}]}}]}]}]}' "$otlp/v1/metrics" || fail "OTLP"
metric() { api GET '/orgs/smoke/prom/api/v1/query?query=last_over_time(smoke_test%5B10m%5D)' | grep -q '"42"'; }
metric || fail "the metric is not visible"
docker kill -s KILL "$name" >/dev/null
docker start "$name" >/dev/null
wait_ready
metric || fail "the metric is lost after kill -9"

docker restart -t 30 "$name" >/dev/null
wait_ready
metric || fail "the metric is lost after a restart"
api GET /me | grep -q '"owner@example.com"' || fail "the session is lost after a restart"
[ "$(curl -s -b "$jar" -o /dev/null -w '%{http_code}' "$base/api/v1/nope")" = 404 ] || fail "unknown API path"
# The agent works with the least it may have: no Docker socket, no disk of its own.
docker run --rm --entrypoint journalctl "$agent_image" --version | grep -q systemd || fail "journalctl of the agent image"
code=0
docker run --rm "$agent_image" >/dev/null 2>&1 || code=$?
[ "$code" = 2 ] || fail "exit code of the agent without settings is $code, want 2"
csrf=$(api GET /me | sed -n 's/.*"csrfToken":"\([^"]*\)".*/\1/p')
issued=$(api POST /orgs/smoke/ingest-keys '{"kind":"agent","name":"smoke"}')
agent_token=$(echo "$issued" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
key_id=$(echo "$issued" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
docker run -d --name "$name-agent" --network "container:$name" --read-only --cap-drop ALL --mount type=bind,source=//,target=//host,readonly \
  -e KAZAMI_HUB=http://localhost:8080 -e "KAZAMI_TOKEN=$agent_token" -e KAZAMI_HOSTNAME=smoke-host "$agent_image" >/dev/null
for _ in $(seq 1 40); do
  seen=$(api GET "/orgs/smoke/ingest-keys/$key_id/first-seen")
  echo "$seen" | grep -q '"metricsAt":"' && break
  sleep 0.5
done
echo "$seen" | grep -q '"host":"smoke-host".*"metricsAt":"' || fail "the agent has not sent metrics: $seen"
docker stop -t 15 "$name-agent" >/dev/null
[ "$(docker inspect -f '{{.State.ExitCode}}' "$name-agent")" = 0 ] || fail "exit code of the agent after stop"
if docker logs "$name-agent" 2>&1 | grep -qF "$agent_token"; then fail "the token is in the log of the agent"; fi

: >"$jar"
[ "$(curl -s -o /dev/null -w '%{http_code}' "$base/api/v1/me")" = 401 ] || fail "/me without a session"
api POST /auth/login '{"email":"owner@example.com","password":"'$password'"}' | grep -q '"mfaRequired":false' || fail "sign-in"
api GET /orgs/smoke/audit | grep -q '"setupDone"' || fail "audit log"
docker stop -t 30 "$name" >/dev/null
code=$(docker inspect -f '{{.State.ExitCode}}' "$name")
[ "$code" = 0 ] || fail "exit code after stop is $code, want 0"
if docker logs "$name" 2>&1 | grep -q '"level":"ERROR"'; then fail "errors in the log"; fi
if docker logs "$name" 2>&1 | grep -qF "$key"; then fail "the key is in the log"; fi
if docker logs "$name" 2>&1 | grep -qF "$password"; then fail "the password is in the log"; fi
echo "smoke test passed: $image"
