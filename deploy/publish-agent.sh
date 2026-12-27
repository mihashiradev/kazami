#!/bin/sh
# Builds the image of the agent for three platforms and publishes it to Docker Hub, where anybody can take it.
#   docker login -u mihashiradev              once; the token stays with Docker and never comes here
#   sh deploy/publish-agent.sh                the last commit: its own tag, and latest until the first release
#   sh deploy/publish-agent.sh 1.0.0          a release: 1.0.0, 1.0, 1 and latest
#   DRY_RUN=1 sh deploy/publish-agent.sh      build and publish nothing
set -eu
cd "$(dirname "$0")/.."

image=${IMAGE:-docker.io/mihashiradev/kazami-agent}
version=${1:-$(git describe --tags --always)}
version=${version#v}

# The tag names a commit, so the image must have this commit and nothing else.
[ -z "$(git status --porcelain)" ] || { echo "commit your changes first" >&2; exit 1; }

tags="-t $image:$version"
if echo "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'; then
  tags="$tags -t $image:${version%.*} -t $image:${version%%.*} -t $image:latest"
elif [ -z "$(git tag --list 'v[0-9]*')" ]; then
  tags="$tags -t $image:latest"
fi

push=--push
[ -z "${DRY_RUN:-}" ] || push=--output=type=cacheonly

# Without provenance: it would tell everybody about the repository and the machine that builds.
# shellcheck disable=SC2086 # tags are several arguments
docker buildx build -f deploy/agent.Dockerfile --platform linux/amd64,linux/arm64,linux/arm/v7 --provenance=false \
  --build-arg VERSION="$version" --build-arg COMMIT="$(git rev-parse --short HEAD)" --build-arg DATE="$(git log -1 --format=%cI)" \
  $tags $push .
[ -n "${DRY_RUN:-}" ] || docker buildx imagetools inspect "$image:$version"
