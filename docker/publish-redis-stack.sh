#!/usr/bin/env bash
# Keep the upstream source tag intact and publish the patched runtime separately.
set -euo pipefail
cd "$(dirname "$0")"
image="${HUB:?set HUB to the destination repository prefix}/redis-stack-server:${REDIS_TAG:?set a new REDIS_TAG}"
if [[ "$REDIS_TAG" == 7.4.0-v3 ]]; then
  echo 'Please use a new tag for the rebuilt image.' >&2
  exit 1
fi
docker buildx build --pull --no-cache --platform linux/amd64,linux/arm64 \
  -f Dockerfile.redis-stack -t "$image" --push .
docker buildx imagetools inspect "$image"
