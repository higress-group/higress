// Copyright (c) 2026 Alibaba Group Holding Ltd.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build helm_selector

// Requires Helm 3 on PATH. Run with go test -tags=helm_selector ./pkg/ingress/config.
package config

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/wrapperspb"
	extensions "istio.io/api/extensions/v1alpha1"
	networking "istio.io/api/networking/v1alpha3"
	"istio.io/istio/pkg/config/schema/gvk"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/yaml"

	higressext "github.com/alibaba/higress/v2/api/extensions/v1alpha1"
	clientext "github.com/alibaba/higress/v2/client/pkg/apis/extensions/v1alpha1"
	"github.com/alibaba/higress/v2/pkg/cert"
	"github.com/alibaba/higress/v2/pkg/ingress/kube/common"
	"github.com/alibaba/higress/v2/pkg/ingress/kube/ingressv1"
	"github.com/alibaba/higress/v2/pkg/ingress/kube/util"
	"github.com/alibaba/higress/v2/pkg/kube"
)

func TestGatewaySelectorFromChart(t *testing.T) {
	const namespace = "higress-system"
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"default", nil, "higress-system-higress-gateway"},
		{"blue", []string{"--set", "gateway.labels.higress=blue"}, "blue"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			podLabel, options := renderGatewaySelector(t, namespace, tc.args)
			require.Equal(t, tc.want, podLabel, "gateway Pod label")
			require.Equal(t, "higress", options.GatewaySelectorKey)
			require.Equal(t, podLabel, options.GatewaySelectorValue)
			want := map[string]string{"higress": podLabel}

			fake := kube.NewFakeClient(&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: cert.ConfigmapCertName},
				Data:       map[string]string{cert.ConfigmapCertConfigKey: "automaticHttps: false"},
			})
			options.ClusterId, options.RawClusterId = "gw-123-istio", "gw-123-istio__"
			m := NewIngressConfig(fake, nil, namespace, options)
			ingressOptions := options
			ingressOptions.ClusterId, ingressOptions.RawClusterId = "ingress-v1", "ingress-v1__"
			m.remoteIngressControllers[ingressOptions.ClusterId] = ingressv1.NewController(fake, fake, ingressOptions, nil)

			ingress := ingressV1Wrapper("wasmplugin-cache-control", "foo.com", "/foo", false)
			gateways := m.convertGateways([]common.WrapperConfig{ingress})
			require.Len(t, gateways, 1)
			require.Equal(t, gvk.Gateway, gateways[0].GroupVersionKind)
			require.Equal(t, "foo.com", gateways[0].Annotations[common.HostAnnotation])
			require.Equal(t, want, gateways[0].Spec.(*networking.Gateway).GetSelector())

			// Seed the Higress informer so the real event handler converts the plugin.
			input := &clientext.WasmPlugin{}
			input.Name, input.Namespace = "cache-control", namespace
			input.Spec.Url = "file:///opt/plugins/wasm-go/extensions/cache-control/plugin.wasm"
			input.Spec.DefaultConfigDisable = wrapperspb.Bool(true)
			input.Spec.MatchRules = []*higressext.MatchRule{{
				Ingress: []string{"default/wasmplugin-cache-control"},
				Config:  makeStructValue(t, map[string]any{"expires": 3600}),
			}}
			store := fake.HigressInformer().Extensions().V1alpha1().WasmPlugins().Informer().GetStore()
			require.NoError(t, store.Add(input))
			m.AddOrUpdateWasmPlugin(util.ClusterNamespacedName{
				ClusterId:      options.ClusterId,
				NamespacedName: types.NamespacedName{Namespace: input.Namespace, Name: input.Name},
			})
			plugins := m.convertWasmPlugin(nil)
			require.Len(t, plugins, 1)
			require.Equal(t, gvk.WasmPlugin, plugins[0].GroupVersionKind)
			require.Equal(t, namespace, plugins[0].Namespace)
			require.Equal(t, "cache-control", plugins[0].Name)
			require.Equal(t, want, plugins[0].Spec.(*extensions.WasmPlugin).GetSelector().GetMatchLabels())
		})
	}
}

func renderGatewaySelector(t *testing.T, namespace string, overrides []string) (string, common.Options) {
	t.Helper()
	args := []string{"template", "demo", "../../../helm/core", "-n", namespace, "--kube-version", "1.30.0",
		"--show-only", "templates/deployment.yaml", "--show-only", "templates/controller-deployment.yaml"}
	cmd := exec.Command("helm", append(args, overrides...)...)
	cmd.Stderr = os.Stderr
	rendered, err := cmd.Output()
	require.NoError(t, err)

	var podLabel string
	var controllerArgs []string
	decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(rendered), 4096)
	for {
		var deployment appsv1.Deployment
		err := decoder.Decode(&deployment)
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		template := deployment.Spec.Template
		switch deployment.Name {
		case "higress-gateway":
			podLabel = template.Labels["higress"]
		case "higress-controller":
			for _, container := range template.Spec.Containers {
				if container.Name == "higress-core" {
					controllerArgs = container.Args
				}
			}
		}
	}
	flag := func(name string) string {
		t.Helper()
		var values []string
		for _, arg := range controllerArgs {
			if key, value, _ := strings.Cut(arg, "="); key == name {
				values = append(values, value)
			}
		}
		require.Len(t, values, 1, "controller flag %s", name)
		return values[0]
	}
	return podLabel, common.Options{
		Enable:               true,
		GatewayHttpPort:      80,
		GatewayHttpsPort:     443,
		GatewaySelectorKey:   flag("--gatewaySelectorKey"),
		GatewaySelectorValue: flag("--gatewaySelectorValue"),
	}
}
