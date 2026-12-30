#!/usr/bin/env bash
# Inputs are fixed by the workflow. Never rebuild after approval.
set -euo pipefail

source "$(dirname "$0")/version.env"
bundle=${1:?missing verified bundle}
expected=${2:?missing verified index digest}
repo=${3:?missing destination repository}
[[ $expected =~ ^sha256:[0-9a-f]{64}$ ]]
[[ $NGINX_TAG =~ ^[0-9]+\.[0-9]+\.[0-9]+-alpine[0-9]+\.[0-9]+-slim-r[1-9][0-9]*$ ]]
ref="$repo:$NGINX_TAG"
tmp=$(mktemp -d)
trap 'rm -r "$tmp"' EXIT

check_digest() {
  echo "${1#sha256:}  $2" | sha256sum -c -
}

check_digest "$expected" "$bundle/manifest.json"
if skopeo inspect --raw "docker://$ref" >"$tmp/index" 2>"$tmp/error"; then
  check_digest "$expected" "$tmp/index" || { echo "Refusing to overwrite $ref" >&2; exit 1; }
  echo "Already published: $ref"
else
  # Do not interpret an authentication, connectivity or generic HTTP error as absence.
  grep -Eqi 'manifest unknown|MANIFEST_UNKNOWN' "$tmp/error" || { cat "$tmp/error" >&2; exit 1; }
  skopeo copy --all --preserve-digests "dir:$bundle" "docker://$ref"
fi

# Verify what a public consumer can actually pull, including both platforms' blobs.
skopeo copy --src-no-creds --all --preserve-digests "docker://$ref" "dir:$tmp/readback"
index="$tmp/readback/manifest.json"
check_digest "$expected" "$index"
for arch in amd64 arm64; do
  digest=$(jq -er --arg arch "$arch" '.manifests[] | select(.platform.os=="linux" and .platform.architecture==$arch) | .digest' "$index")
  [[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]
  manifest="$tmp/readback/${digest#sha256:}.manifest.json"
  check_digest "$digest" "$manifest"
  config=$(jq -er .config.digest "$manifest")
  [[ $config =~ ^sha256:[0-9a-f]{64}$ ]]
  check_digest "$config" "$tmp/readback/${config#sha256:}"
  echo "$arch: $digest ($config)"
done
skopeo inspect --raw --no-creds "docker://$ref" >"$tmp/public"
check_digest "$expected" "$tmp/public"
echo "Verified $ref ($expected)"
