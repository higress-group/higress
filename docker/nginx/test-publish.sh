#!/usr/bin/env bash
# Exercise the same publisher on a disposable loopback registry without any secrets.
set -euo pipefail
here=$(dirname "$0")
source "$here/version.env"
bundle=${1:?missing verified bundle}
tmp=$(mktemp -d)
registry=$(docker run --rm -d -p 127.0.0.1::5000 registry:2.8.3)
docker_home=$HOME
trap 'HOME="$docker_home" docker stop "$registry" >/dev/null; rm -r "$tmp"' EXIT
addr=$(docker port "$registry" 5000/tcp)
[[ $addr =~ ^127\.0\.0\.1:[0-9]+$ ]]
curl -fsS --retry 5 --retry-connrefused "http://$addr/v2/" >/dev/null
# This temporary config only permits HTTP for this process's local fixture.
export HOME="$tmp" XDG_CONFIG_HOME="$tmp/.config"
mkdir -p "$XDG_CONFIG_HOME/containers"
printf '[[registry]]\nlocation="%s"\ninsecure=true\n' "$addr" >"$XDG_CONFIG_HOME/containers/registries.conf"
expected="sha256:$(sha256sum "$bundle/manifest.json" | cut -d' ' -f1)"
repo="$addr/higress/nginx"
"$here/publish.sh" "$bundle" "$expected" "$repo"
"$here/publish.sh" "$bundle" "$expected" "$repo" >"$tmp/retry"
grep -F 'Already published:' "$tmp/retry"
# Put just one platform under the same tag in a second repository.
other="$addr/test/conflict"
skopeo --override-os linux --override-arch amd64 copy "dir:$bundle" "docker://$other:$NGINX_TAG"
skopeo inspect --raw "docker://$other:$NGINX_TAG" >"$tmp/before"
if "$here/publish.sh" "$bundle" "$expected" "$other" >"$tmp/conflict" 2>&1; then
  echo "Conflicting tag was accepted" >&2
  exit 1
fi
grep -F 'Refusing to overwrite' "$tmp/conflict"
skopeo inspect --raw "docker://$other:$NGINX_TAG" >"$tmp/after"
cmp "$tmp/before" "$tmp/after"
