#!/bin/sh
# Builds the exporters that come with the agent for GOOS, GOARCH and GOARM: sh deploy/exporters/build.sh DIR
# Versions are in go.mod and checksums in go.sum here, the agent never downloads a program.
set -eu

mkdir -p "$1"
out=$(cd "$1" && pwd)
cd "$(dirname "$0")"
export CGO_ENABLED=0
for package in github.com/prometheus-community/postgres_exporter/cmd/postgres_exporter github.com/prometheus/mysqld_exporter github.com/oliver006/redis_exporter; do
  name=${package##*/}
  go build -trimpath -ldflags "-s -w" -o "$out/$name" "$package"
  # Their licenses go with them.
  dir=$(go list -f '{{.Module.Dir}}' "$package")
  for file in LICENSE NOTICE; do
    [ ! -f "$dir/$file" ] || install -m 644 "$dir/$file" "$out/$name.$file"
  done
done
