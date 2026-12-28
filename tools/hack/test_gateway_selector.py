#!/usr/bin/env python3
"""Render helm/core with Helm 3 and check the gateway selectors (requires PyYAML)."""

import subprocess
import tempfile
import unittest
from dataclasses import dataclass
from pathlib import Path

import yaml


class UniqueKeyLoader(yaml.SafeLoader):
    """Fail on duplicate keys before PyYAML can silently overwrite a Pod label."""

    def construct_mapping(self, node, deep=False):
        seen = set()
        for key_node, _ in node.value:
            key = self.construct_object(key_node, deep=deep)
            if key in seen:
                raise yaml.constructor.ConstructorError(
                    "while loading a mapping", node.start_mark,
                    f"duplicate key {key!r}", key_node.start_mark,
                )
            seen.add(key)
        return super().construct_mapping(node, deep=deep)


@dataclass(frozen=True)
class Case:
    name: str
    expected: str
    args: tuple[str, ...] = ()
    gateway: str = "higress-gateway"
    namespace: str = "higress-system"
    yaml_scalar: str | None = None
    conflicting_pod_label: bool = False


DEFAULT = "higress-system-higress-gateway"
BLUE = ("--set", "gateway.labels.higress=blue")
EMPTY = ("--set-string", "gateway.labels.higress=")
CASES = (
    Case("default", DEFAULT),
    Case("override", "blue", BLUE),
    Case("renamed with override", "blue", BLUE, gateway="edge"),
    Case("renamed", "higress-system-edge", gateway="edge"),
    Case("renamed with empty string", "higress-system-edge", EMPTY, gateway="edge"),
    Case("renamed with null", "higress-system-edge", gateway="edge", yaml_scalar="null"),
    Case("empty string", DEFAULT, EMPTY),
    Case("set null", DEFAULT, ("--set", "gateway.labels.higress=null")),
    Case("YAML null", DEFAULT, yaml_scalar="null"),
    Case("string null", "null", ("--set-string", "gateway.labels.higress=null")),
    Case("string zero", "0", ("--set-string", "gateway.labels.higress=0")),
    Case("string false", "false", ("--set-string", "gateway.labels.higress=false")),
    Case("leading zeros", "001", ("--set-string", "gateway.labels.higress=001")),
    Case("YAML zero", "0", yaml_scalar="0"),
    Case("YAML false", "false", yaml_scalar="false"),
    Case("YAML number", "123", yaml_scalar="123"),
    Case("YAML true", "true", yaml_scalar="true"),
    Case("conflicting Pod label", "blue", BLUE, conflicting_pod_label=True),
    Case("empty with conflicting Pod label", DEFAULT, EMPTY, conflicting_pod_label=True),
    Case("other namespace", "edge-system-edge", gateway="edge", namespace="edge-system"),
)


def render(case, kind, metrics):
    args = [
        "helm", "template", "demo", "./helm/core", "-n", case.namespace,
        "--kube-version", "1.30.0", "--set", f"gateway.kind={kind}", *case.args,
    ]
    if case.gateway != "higress-gateway":
        args.extend(["--set", f"gateway.name={case.gateway}"])
    if case.conflicting_pod_label:
        args.extend(["--set", "gateway.podLabels.higress=other,gateway.podLabels.team=infra"])
    if metrics:
        args.extend(["--set", "gateway.metrics.enabled=true"])
    with tempfile.TemporaryDirectory() as directory:
        if case.yaml_scalar is not None:
            values = Path(directory) / "values.yaml"
            values.write_text(f"gateway:\n  labels:\n    higress: {case.yaml_scalar}\n", encoding="utf-8")
            args.extend(["-f", str(values)])
        rendered = subprocess.check_output(args)
    return {
        (doc["kind"], doc["metadata"]["name"]): doc["spec"]
        for doc in yaml.load_all(rendered, Loader=UniqueKeyLoader)
        if doc and "spec" in doc
    }


class GatewaySelectorTest(unittest.TestCase):
    def test_gateway_selectors(self):
        for kind in ("Deployment", "DaemonSet"):
            for case in CASES:
                for metrics in (False, True):
                    with self.subTest(kind=kind, case=case.name, metrics=metrics):
                        self.check_selectors(case, kind, metrics)

    def check_selectors(self, case, kind, metrics):
        specs = render(case, kind, metrics)
        name = case.gateway
        workload = specs[kind, name]
        labels = workload["template"]["metadata"]["labels"]
        if case.conflicting_pod_label:
            self.assertEqual(labels["team"], "infra")

        controller = specs["Deployment", "higress-controller"]
        containers = controller["template"]["spec"]["containers"]
        (args,) = [c["args"] for c in containers if c["name"] == "higress-core"]

        def flag(name):
            matches = [arg for arg in args if arg.partition("=")[0] == name]
            self.assertEqual(len(matches), 1, f"expected one {name}, got {matches}")
            return matches[0].partition("=")[2]

        self.assertEqual(flag("--gatewaySelectorKey"), "higress")
        selector_value = flag("--gatewaySelectorValue")
        pod_label = labels["higress"]
        fallback = specs["EnvoyFilter", f"{name}-global-custom-response"]
        values = {
            "Pod": pod_label,
            kind: workload["selector"]["matchLabels"]["higress"],
            "Service": specs["Service", name]["selector"]["higress"],
            "EnvoyFilter": fallback["workloadSelector"]["labels"]["higress"],
            "Controller": selector_value,
        }
        monitor = ("PodMonitor", f"{name}-metrics")
        if metrics:
            values["PodMonitor"] = specs[monitor]["selector"]["matchLabels"]["higress"]
        else:
            self.assertNotIn(monitor, specs)
        for source, value in values.items():
            with self.subTest(source=source):
                self.assertIsInstance(value, str)
                self.assertEqual(value, case.expected)
        self.assertEqual(selector_value, pod_label)


if __name__ == "__main__":
    unittest.main()
