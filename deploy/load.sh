#!/bin/sh
# Starts a hub with an empty data directory, loads it with kazami-loadgen and leaves the report
# and the profiles in load/. More flags go to kazami-loadgen, see kazami-loadgen -h.
# MEMORY=10GiB limits the hub. The defaults are twice the expected load: they need 8 cores,
# 16 GB of memory and 10 GB of the disk.
set -eu

ext=$(go env GOEXE)
out=${OUT:-load}
work=$(mktemp -d)
port=${PORT:-18090}
hub=
cleanup() {
  [ -z "$hub" ] || { kill "$hub" 2>/dev/null || true; wait "$hub" 2>/dev/null || true; }
  rm -rf "$work"
}
trap cleanup EXIT
mkdir -p "$out"
CGO_ENABLED=0 go build -o "$work/" ./cmd/kazami-hub ./cmd/kazami-loadgen
KAZAMI_SECRET_KEY=$(openssl rand -base64 32) KAZAMI_PUBLIC_URL=http://localhost:$port "$work/kazami-hub$ext" --data-dir "$work/data" \
  --http-addr "localhost:$port" --metrics-addr "localhost:$((port + 1))" --otlp-grpc-addr "" --otlp-http-addr "" --syslog-addr "" \
  --memory-limit "${MEMORY:-80%}" --no-update-check >"$out/hub.log" 2>&1 &
hub=$!
code=
for _ in $(seq 1 100); do
  code=$(sed -n 's/.*setup code: \([0-9A-Z-]*\).*/\1/p' "$out/hub.log" | tail -n1)
  [ -n "$code" ] && break
  kill -0 "$hub" 2>/dev/null || { cat "$out/hub.log" >&2; exit 1; }
  sleep 0.2
done
[ -n "$code" ] || { echo "the hub has not started" >&2; exit 1; }
"$work/kazami-loadgen$ext" --hub "http://localhost:$port" --hub-metrics "http://localhost:$((port + 1))" --code "$code" --out "$out" "$@"
if grep '"level":"ERROR"' "$out/hub.log"; then echo "there are errors in the log of the hub" >&2; exit 1; fi
