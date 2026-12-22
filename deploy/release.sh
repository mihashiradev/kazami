#!/bin/sh
# Builds the files of a release into dist/: an archive of the hub and of the agent for every
# platform, the install script and SHA256SUMS. It publishes nothing. The UI must be built already (make ui).
# Usage: sh deploy/release.sh 1.0.0
set -eu

version=${1:?usage: sh deploy/release.sh VERSION}
commit=$(git rev-parse --short HEAD)
date=$(git log -1 --format=%cI)
pkg=github.com/mihashiradev/kazami/internal/version
[ -f web/dist/index.html ] || { echo "build the UI first: make ui" >&2; exit 1; }

rm -rf dist
mkdir -p dist
for target in linux/amd64 linux/arm64 linux/arm/7; do
  os=${target%%/*}
  arch=$(echo "$target" | cut -d/ -f2)
  arm=$(echo "$target" | cut -d/ -f3)
  for program in kazami-hub kazami-agent; do
    name=${program}_${version}_${os}_${arch}${arm:+v$arm}
    mkdir "dist/$name"
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch GOARM=$arm go build -trimpath \
      -ldflags "-s -w -X $pkg.Version=$version -X $pkg.Commit=$commit -X $pkg.Date=$date" -o "dist/$name/$program" "./cmd/$program"
    [ "$program" = kazami-agent ] && cp deploy/kazami-agent.service "dist/$name/"
    [ "$program" = kazami-hub ] && cp deploy/docker-compose.yml deploy/Caddyfile "dist/$name/"
    cp LICENSE NOTICE "dist/$name/"
    # The same commit gives the same archive.
    tar -C dist --sort=name --mtime="$date" --owner=0 --group=0 --numeric-owner --mode='u=rwX,go=rX' -cf - "$name" | gzip -n >"dist/$name.tar.gz"
    rm -r "dist/$name"
  done
done
cp deploy/install.sh dist/
cd dist
sha256sum -- *.tar.gz install.sh >SHA256SUMS
cat SHA256SUMS
