# Nginx base image

This workflow builds the static file server base for plugin-server. It does not
change the image consumed by plugin-server or publish a plugin snapshot.

## Prepare a revision

Update `version.env` in a reviewed PR. The part before `-rN` names the upstream
Docker Official Image tag. Record its multi-platform index SHA-256 in
`BASE_DIGEST`. Bump the revision even for an APK-only refresh. Package updates
use the Alpine repositories at build time, so separate builds may differ.

PRs and manual runs default to validation only. To repeat the checks locally,
use a Linux host with Docker Buildx, amd64 and arm64 execution support (native
or QEMU), Skopeo, jq and Trivy:

```sh
out=$(mktemp -d)
docker/nginx/build.sh "$out/bundle"
docker/nginx/verify.sh "$out/bundle"
docker/nginx/test-publish.sh "$out/bundle"
```

The last command starts a temporary registry on loopback, checks first
publication, identical retry and conflicting tag rejection, then removes it.

## Publish

Before the first release, confirm the `higress/nginx` repository exists and
the release identity can read and push there. The repository must allow
anonymous pulls for public consumers and retain version tags. Only an explicit missing manifest
allows a write. A missing repository, authentication error or unreachable registry
must be investigated before retrying.

Configure the GitHub environment
`image-registry-nginx` to require independent review and allow only `main`.
Use environment-only secrets `NGINX_REGISTRY_USERNAME` and
`NGINX_REGISTRY_PASSWORD` with pull and push access limited to
`higress/nginx`. Do not use repository-wide or plugin release credentials.
Require immutable version tags in ACR to prevent races with other writers.

After merge, manually run **Build and publish the Nginx base image** on
the upstream main branch with `dry_run` unchecked. Review the build job's
index digest and scan results before approving. The publish job uses the
verified artifact from that run, without rebuilding. The artifact expires in
two days. If publishing fails, retry the failed job before expiry. A new
build that produces different bytes needs a new revision if the tag already exists.

Only after an anonymous pull of both platforms and digest readback succeed, propose the versioned tag in plugin-server's
`NGINX_IMAGE`. Leave existing aliases unchanged.
