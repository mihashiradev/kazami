#!/bin/sh
# Builds the files of a release. It publishes nothing. The UI must be built already (make ui).
#   sh deploy/release.sh 1.0.0                    everything, into dist/
#   sh deploy/release.sh 1.0.0 build linux/arm64  the programs of one platform, into bin/release/linux/arm64
#   sh deploy/release.sh 1.0.0 pack               archives of bin/release into dist/, with the install script, the manifest
#                                                 for Kubernetes and SHA256SUMS
#   sh deploy/release.sh 1.0.0 charts             both Helm charts into bin/charts
# Images take the programs from bin/release too, so nothing is compiled twice.
set -eu

version=${1:?usage: sh deploy/release.sh VERSION [build PLATFORM | pack]}
commit=$(git rev-parse --short HEAD)
date=$(git log -1 --format=%cI)
pkg=github.com/mihashiradev/kazami/internal/version
platforms="linux/amd64 linux/arm64 linux/arm/v7"
built=bin/release

build() {
  [ -f web/dist/index.html ] || { echo "build the UI first: make ui" >&2; exit 1; }
  out=$built/$1
  arm=$(echo "$1" | cut -d/ -f3)
  GOOS=$(echo "$1" | cut -d/ -f1) GOARCH=$(echo "$1" | cut -d/ -f2) GOARM=${arm#v} CGO_ENABLED=0
  export GOOS GOARCH GOARM CGO_ENABLED
  rm -rf "$out"
  mkdir -p "$out"
  # One command for both programs: they share most of their packages.
  go build -trimpath -ldflags "-s -w -X $pkg.Version=$version -X $pkg.Commit=$commit -X $pkg.Date=$date" -o "$out/" ./cmd/kazami-hub ./cmd/kazami-agent
  sh deploy/exporters/build.sh "$out/exporters"
}

pack() {
  for platform in $platforms; do
    [ -d "$built/$platform/exporters" ] || { echo "$platform is not built" >&2; exit 1; }
  done
  rm -rf dist
  mkdir -p dist
  for platform in $platforms; do
    for program in kazami-hub kazami-agent kazami-exporters; do
      name=${program}_${version}_$(echo "$platform" | sed 's,/,_,;s,/,,')
      mkdir "dist/$name"
      if [ "$program" = kazami-exporters ]; then
        cp -p "$built/$platform/exporters/"* "dist/$name/"
      else
        cp -p "$built/$platform/$program" "dist/$name/"
      fi
      [ "$program" = kazami-agent ] && cp deploy/kazami-agent.service "dist/$name/"
      [ "$program" = kazami-hub ] && cp deploy/docker-compose.yml deploy/Caddyfile "dist/$name/"
      cp LICENSE NOTICE "dist/$name/"
      # The same commit gives the same archive.
      tar -C dist --sort=name --mtime="$date" --owner=0 --group=0 --numeric-owner --mode='u=rwX,go=rX' -cf - "$name" | gzip -n >"dist/$name.tar.gz"
      rm -r "dist/$name"
    done
  done
  cp deploy/install.sh dist/
  # The image of this very version and not of the last one.
  sed "s,\(kazami-agent:\)1\$,\1$version," deploy/kubernetes/agent.yaml >dist/kubernetes-agent.yaml
  grep -q "kazami-agent:$version\$" dist/kubernetes-agent.yaml || { echo "the manifest has another image" >&2; exit 1; }
  cd dist
  sha256sum -- *.tar.gz install.sh kubernetes-agent.yaml >SHA256SUMS
  cat SHA256SUMS
}

charts() {
  rm -rf bin/charts
  for chart in deploy/helm/kazami-hub deploy/helm/kazami-agent; do
    helm package "$chart" --version "$version" --app-version "$version" --destination bin/charts
  done
}

case ${2:-all} in
  build) build "${3:?which platform: $platforms}" ;;
  pack) pack ;;
  charts) charts ;;
  all)
    for platform in $platforms; do (build "$platform"); done
    pack
    ;;
  *) echo "unknown command: $2" >&2; exit 2 ;;
esac
