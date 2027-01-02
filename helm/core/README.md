# Higress Core Helm Chart

Installs the core components of cloud-native gateway [Higress](http://higress.io/)

**Note:** It is highly recommended to install the whole package of Higress. Please visit https://higress.io/docs/user/quickstart/ for details.

## Gateway selection

Set `gateway.labels.higress` to a unique string for each gateway in the same
selection scope. For example, `--set-string gateway.labels.higress=blue` labels
the gateway Pods with `higress=blue` and passes `--gatewaySelectorKey=higress`
and `--gatewaySelectorValue=blue` to the controller. The workload, Service,
fallback EnvoyFilter and enabled PodMonitor use the same label. The chart
ignores `gateway.podLabels.higress` and preserves other extra Pod labels.

The default is `<release namespace>-<gateway name>`, for example
`higress-system-higress-gateway`. Use a [valid Kubernetes label value](https://kubernetes.io/docs/concepts/overview/working-with-objects/labels/#syntax-and-character-set)
of up to 63 characters, starting and ending with an ASCII letter or digit.
Interior characters may also include `-`, `_` and `.`. The chart does not trim
or truncate the value. Check external selectors such as the
[`gw-error-format` example](../../plugins/wasm-go/extensions/gw-error-format/gw-error-format.yaml)
for hard-coded defaults when using a custom label.

## Upgrading the gateway

**Breaking change** — Older releases could omit `higress` from the gateway
workload selector. Adding it changes the immutable `spec.selector` on both
Deployments and DaemonSets. An in-place upgrade will fail in this case.
The Service selector can change even during a failed upgrade, leaving the
Service without ready endpoints. Compare both selectors before upgrading.

With the same release namespace, gateway name, kind and values, expect the following.

| `gateway.labels.higress` | New label text | Workload upgrade |
| --- | --- | --- |
| Omitted | Default | In place |
| Nonempty string, including `"blue"`, `"null"`, `"false"`, `"0"` or `"001"` | Exact string | In place. The controller now targets this value. |
| Empty string or YAML null | Default | Recreate if the old selector lacks `higress` |
| Unquoted `0` or `false` | `"0"` or `"false"` | Recreate if the old selector lacks `higress` |
| Other numbers or booleans | String form | Compare the live and rendered selectors |

### Check the installed release

Run this read-only check in a dedicated Bash shell with Helm 3, kubectl, jq
and Mike Farah yq v4. A failed check exits the shell. Investigate the error
and repeat the preflight before attempting the upgrade again.
The example uses a standalone core release with a gateway Service. Adjust the
names, namespace and target chart path, and verify the cluster context. For an
umbrella release, use its original chart entry point, subchart values and
template paths throughout. If `gateway.service.type=None`, omit `Service` from
the loop and skip the Service and endpoint checks. Record the backup path and
revision in case the shell exits on error. Keep the backup private because it
can contain secrets.

```bash
set -euo pipefail
umask 077
stop() { echo "STOP: $*" >&2; exit 1; }
deployed_revision() {
  helm status "$rel" -n "$ns" -o json |
    jq -er 'select(.info.status == "deployed") | .version | numbers | select(. > 0)'
}
check_release() {
  local current file
  current=$(deployed_revision) || stop "Cannot verify the deployed revision"
  [[ "$current" == "$rev" ]] || stop "Release revision changed from $rev to $current"
  for file in history.json values.json manifest.yaml "live-$kind.json" "old-$kind.json" "new-$kind.json"; do
    [[ -r "$backup/$file" && -s "$backup/$file" ]] || stop "Missing or unreadable backup $file"
  done
  jq -e 'type == "object"' < "$backup/values.json" >/dev/null || stop "Invalid saved values"
}
check_workload() {
  { cat "$backup/live-$kind.json" && kubectl get "$kind/$gw" -n "$ns" -o json; } |
    jq -es --arg rel "$rel" --arg ns "$ns" '
      length == 2 and (.[0].metadata.uid | strings | length > 0) and
      .[1].metadata.uid == .[0].metadata.uid and .[1].spec.selector == .[0].spec.selector and
      .[1].metadata.annotations["meta.helm.sh/release-name"] == $rel and
      .[1].metadata.annotations["meta.helm.sh/release-namespace"] == $ns
    ' >/dev/null || stop "Cannot verify workload UID, ownership or selector"
}
ns=higress-system
rel=higress
gw=higress-gateway
controller=higress-controller
chart=./helm/core
backup=$(mktemp -d) || stop "Cannot create the backup directory"
kubectl config current-context || stop "Cannot read the cluster context"
helm history "$rel" -n "$ns" -o json > "$backup/history.json" || stop "Cannot save release history"
rev=$(deployed_revision) || stop "Release is not deployed or cannot be read"
echo "Backup $backup, deployed revision $rev"
helm get values "$rel" -n "$ns" --revision "$rev" -o json |
  jq -e '. // {}' > "$backup/values.json" || stop "Cannot save release values"
helm get manifest "$rel" -n "$ns" --revision "$rev" > "$backup/manifest.yaml" || stop "Cannot save manifest"
kind=$(helm get values "$rel" -n "$ns" --revision "$rev" --all -o json |
  jq -er '.gateway.kind') || stop "Cannot read gateway.kind"
[[ "$kind" == Deployment || "$kind" == DaemonSet ]] || stop "Unexpected gateway.kind $kind"

plan=in_place
for object in "$kind" Service; do
  file=$(echo "$object" | tr '[:upper:]' '[:lower:]')
  echo "Checking $object/$gw against templates/$file.yaml"
  kubectl get "$object/$gw" -n "$ns" -o json > "$backup/live-$object.json" || stop "Cannot read $object/$gw"
  jq -e --arg rel "$rel" --arg ns "$ns" '
    .metadata.annotations["meta.helm.sh/release-name"] == $rel and
    .metadata.annotations["meta.helm.sh/release-namespace"] == $ns
  ' < "$backup/live-$object.json" >/dev/null || stop "Cannot verify $object ownership"
  helm template "$rel" "$chart" --is-upgrade -n "$ns" -f "$backup/values.json" \
    --show-only "templates/$file.yaml" | yq -o=json '.' > "$backup/target-$object.json" || stop "Cannot render $object"
  jq -e --arg kind "$object" --arg gw "$gw" --arg ns "$ns" '
    .kind == $kind and .metadata.name == $gw and .metadata.namespace == $ns
  ' < "$backup/target-$object.json" >/dev/null || stop "Unexpected target $object identity"
  jq -eS '.spec.selector' < "$backup/live-$object.json" > "$backup/old-$object.json" ||
    stop "Cannot read live $object selector"
  jq -eS '.spec.selector' < "$backup/target-$object.json" > "$backup/new-$object.json" ||
    stop "Cannot read target $object selector"
  if diff -u "$backup/old-$object.json" "$backup/new-$object.json"; then
    echo "$object selectors match"
  else
    rc=$?
    [[ "$rc" == 1 ]] || stop "Cannot compare $object selectors"
    if [[ "$object" == "$kind" ]]; then plan=recreate; fi
    [[ "$plan" == recreate ]] || stop "Unexpected Service-only change"
    echo "Review the $object selector change before proceeding"
  fi
done
```

### Choose the upgrade path

Keep the same shell and backup. If both selectors match, skip deletion and
run the upgrade below. The gateway workload UID should stay the same.

If the workload selector **only gains the missing `higress` key**, also verify
the corresponding Service change and check any old `gateway.podLabels.higress`.
Schedule downtime, verify the backup and divert traffic. Recheck the release,
ownership and UID immediately before deleting **only the gateway workload**.
Keep the Service, controller and Helm history. Wait for all old Pods to exit.
Stop on any other difference or deletion timeout. Neither `--force` nor
automatic rollback guarantees a safe recreation.

```bash
# Only for the missing-selector migration, with traffic drained.
[[ "$plan" == recreate ]] || stop "Workload recreation is not required"
check_release
cat "$backup/live-$kind.json" "$backup/new-$kind.json" |
  jq -es '
    length == 2 and (.[0].spec.selector.matchLabels | has("higress") | not) and
    (.[1].matchLabels.higress | type == "string" and length > 0) and
    .[0].spec.selector == (.[1] | del(.matchLabels.higress))
  ' >/dev/null || stop "Cannot verify that only the missing higress selector is added"
check_workload
kubectl delete "$kind/$gw" -n "$ns" --cascade=foreground --wait=true --timeout=5m || stop "Deletion failed"
plan=removed
```

Upgrade with the saved values. Helm recreates a missing gateway workload with
a new UID. Wait for both rollouts before checking traffic.

```bash
check_release
case "$plan" in
  in_place) check_workload ;;
  removed)
    remaining=$(kubectl get "$kind/$gw" -n "$ns" --ignore-not-found -o name) || stop "Cannot verify deletion"
    [[ -z "$remaining" ]] || stop "Gateway workload still exists" ;;
  *) stop "Selector change requires a completed maintenance-window recreation step" ;;
esac
helm upgrade "$rel" "$chart" -n "$ns" -f "$backup/values.json" --wait --timeout 5m || stop "Upgrade failed"
kubectl rollout status "$kind/$gw" -n "$ns" --timeout=5m || stop "Gateway rollout failed"
kubectl rollout status "deployment/$controller" -n "$ns" --timeout=5m || stop "Controller rollout failed"
kubectl get "$kind/$gw" -n "$ns" -o json | jq -e '.metadata.uid, .spec.selector' || stop "Cannot read gateway"
kubectl get pods -n "$ns" --show-labels || stop "Cannot read Pod labels"
kubectl get service "$gw" -n "$ns" -o json | jq -e '.spec.selector' || stop "Cannot read Service selector"
kubectl get endpointslices -n "$ns" -l "kubernetes.io/service-name=$gw" -o json |
  jq -e '[.items[].endpoints[] | select(.conditions.ready == true) | .addresses[]] | select(length > 0)' ||
  stop "Cannot verify ready Service endpoints"
kubectl get "deployment/$controller" -n "$ns" -o json |
  jq -e '.spec.template.spec.containers[].args[]? | select(startswith("--gatewaySelector"))' ||
  stop "Cannot read controller selector flags"
```

Check that ready endpoints belong to the new gateway Pods, the controller
arguments match their labels, and a known request reaches the expected backend
and runs its plugin before restoring traffic. If startup fails, check events
for `ImagePullBackOff` first. Pilot runs in the controller Pod's `discovery`
container. Check its logs and gateway connectivity to the configured
`discoveryAddress` (by default `higress-controller.<namespace>.svc:15012`).

### Roll back

Keep traffic diverted and save the failed manifests, events and logs. If the
shell exited, restore the variables using the original backup and revision. Check
`helm history "$rel" -n "$ns"` and choose the appropriate recovery.

- If no new revision exists and the old workload is missing, restore just that
  workload from the live backup, preserving its Helm ownership.

  ```bash
  jq -e 'del(.status, .metadata.uid, .metadata.resourceVersion, .metadata.creationTimestamp,
          .metadata.generation, .metadata.managedFields, .metadata.annotations["deployment.kubernetes.io/revision"])' \
    < "$backup/live-$kind.json" | kubectl create -n "$ns" -f -
  ```

- If a new revision exists, compare the current selector with
  `$backup/old-$kind.json`. Only if they conflict, verify the new workload's
  identity and remove it in the maintenance window. Then run
  `helm rollback "$rel" "$rev" -n "$ns" --wait --timeout 5m`.

Recheck the old selectors, ready endpoints and pre-upgrade traffic behavior.
Rolling back can also restore the original controller selector mismatch.
