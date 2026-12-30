#!/usr/bin/env bash
# Build the architecture-specific controller bases and the shared Istio index.
set -euo pipefail
cd "$(dirname "$0")"
image="${HUB:?set HUB to the destination repository prefix}/base:${BASE_TAG:?set a new BASE_TAG}"
if [[ "$BASE_TAG" == 2023-07-20T20-50-43 ]]; then
  echo 'Please use a new tag for the rebuilt image.' >&2
  exit 1
fi
for arch in amd64 arm64; do
  docker buildx build --pull --no-cache --platform "linux/$arch" --provenance=false \
    -f Dockerfile.base -t "$image-$arch" --push .
done
docker buildx imagetools create -t "$image" "$image-amd64" "$image-arm64"
docker buildx imagetools inspect "$image"
