#!/usr/bin/env bash
set -euo pipefail

source "$(dirname "$0")/version.env"
bundle=${1:?provide a skopeo directory}
tmp=$(mktemp -d)
trap 'rm -r "$tmp"' EXIT
jq -e '(.manifests | map(.platform.os + "/" + .platform.architecture) | sort)
  == ["linux/amd64","linux/arm64"]' "$bundle/manifest.json" >/dev/null

for arch in amd64 arm64; do
  image="nginx-check:$arch"
  skopeo --override-os linux --override-arch "$arch" copy "dir:$bundle" "docker-archive:$tmp/$arch.tar:$image"
  docker load -i "$tmp/$arch.tar"
  id=$(docker image inspect --format '{{.Id}}' "$image")
  manifest=$(jq -er --arg arch "$arch" '.manifests[] | select(.platform.architecture==$arch) | .digest' "$bundle/manifest.json")
  [[ $manifest =~ ^sha256:[0-9a-f]{64}$ ]]
  test "$id" = "$(jq -er .config.digest "$bundle/${manifest#sha256:}.manifest.json")"
  test "$(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$image")" = "linux/$arch"

  docker run --rm --pull=never --network none --platform "linux/$arch" --entrypoint sh "$id" -ec '
    test "$NGINX_VERSION" = "$1"
    nginx -t
    printf "nginx-ci" >/usr/share/nginx/html/probe.wasm
    nginx
    for i in 1 2 3 4 5; do
      if body=$(wget -T 2 -qO- http://127.0.0.1/probe.wasm); then break; fi
      sleep 1
    done
    test "$body" = nginx-ci
    wget -SO /dev/null http://127.0.0.1/missing 2>&1 | grep -F "HTTP/1.1 404"
  ' check "${NGINX_TAG%%-*}"

  trivy image --input "$tmp/$arch.tar" --scanners vuln --severity HIGH,CRITICAL \
    --exit-code 1 --list-all-pkgs --format json --output "$tmp/$arch.json"
  # A clean report for the wrong platform or an undetected package set is not a pass.
  jq -e --arg id "$id" --arg arch "$arch" '
    .Metadata.ImageID == $id and .Metadata.ImageConfig.architecture == $arch and
    .Metadata.OS.Family == "alpine" and any(.Results[].Packages[]?; .Name == "nginx")
  ' "$tmp/$arch.json" >/dev/null
  echo "Verified linux/$arch $id"
done
