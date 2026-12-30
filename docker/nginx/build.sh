#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
source ./version.env

[[ $NGINX_TAG =~ ^[0-9]+\.[0-9]+\.[0-9]+-alpine[0-9]+\.[0-9]+-slim-r[1-9][0-9]*$ ]]
[[ $BASE_DIGEST =~ ^[0-9a-f]{64}$ ]]
out=${1:?provide an absolute output directory}
[[ $out == /* && ! -e $out ]]
tmp=$(mktemp -d)
trap 'rm -r "$tmp"' EXIT

docker buildx build --pull --no-cache --platform linux/amd64,linux/arm64 \
  --provenance=false --sbom=false --output "type=oci,dest=$tmp/image.tar" \
  --build-arg "BASE=nginx:${NGINX_TAG%-r*}@sha256:$BASE_DIGEST" .
# Convert before scanning. Publish the exact manifest list checked by verify.sh.
skopeo copy --all --format v2s2 "oci-archive:$tmp/image.tar" "dir:$out"
