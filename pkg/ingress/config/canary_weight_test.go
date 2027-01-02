// Copyright (c) 2022 Alibaba Group Holding Ltd.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package config

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	networking "istio.io/api/networking/v1alpha3"
	"istio.io/istio/pkg/cluster"
	"istio.io/istio/pkg/config"
	corev1 "k8s.io/api/core/v1"
	ingress "k8s.io/api/networking/v1"
	ingressv1beta1 "k8s.io/api/networking/v1beta1"

	"github.com/alibaba/higress/v2/pkg/ingress/kube/annotations"
	"github.com/alibaba/higress/v2/pkg/ingress/kube/common"
	controllerv1beta1 "github.com/alibaba/higress/v2/pkg/ingress/kube/ingress"
	controllerv1 "github.com/alibaba/higress/v2/pkg/ingress/kube/ingressv1"
	"github.com/alibaba/higress/v2/pkg/kube"
)

// All paths of an Ingress use the same destination annotation. A canary on one of them must not
// change the weights of the others, and the others must not change its weights either.
func TestConvertVirtualServiceCanaryWeightWithSeveralPaths(t *testing.T) {
	group := "networking.higress.io"
	resource := &corev1.TypedLocalObjectReference{APIGroup: &group, Kind: "McpBridge", Name: "default"}
	spec := func(v1beta1 bool, paths []string) any {
		if v1beta1 {
			http := &ingressv1beta1.HTTPIngressRuleValue{}
			for _, path := range paths {
				http.Paths = append(http.Paths, ingressv1beta1.HTTPIngressPath{Path: path, Backend: ingressv1beta1.IngressBackend{Resource: resource}})
			}
			return ingressv1beta1.IngressSpec{Rules: []ingressv1beta1.IngressRule{{Host: "a.test", IngressRuleValue: ingressv1beta1.IngressRuleValue{HTTP: http}}}}
		}
		http := &ingress.HTTPIngressRuleValue{}
		for _, path := range paths {
			http.Paths = append(http.Paths, ingress.HTTPIngressPath{Path: path, Backend: ingress.IngressBackend{Resource: resource}})
		}
		return ingress.IngressSpec{Rules: []ingress.IngressRule{{Host: "a.test", IngressRuleValue: ingress.IngressRuleValue{HTTP: http}}}}
	}

	for _, v1beta1 := range []bool{false, true} {
		for _, paths := range [][]string{{"/api", "/"}, {"/", "/api"}, {"/api", "/b", "/c", "/"}} {
			for _, weight := range []int32{0, 30, 100} {
				t.Run(map[bool]string{false: "v1", true: "v1beta1"}[v1beta1]+"/"+paths[0]+" first/"+strconv.Itoa(len(paths))+" paths/"+strconv.Itoa(int(weight)), func(t *testing.T) {
					fake := kube.NewFakeClient()
					options := common.Options{Enable: true, ClusterId: "test", RawClusterId: "test__", GatewayHttpPort: 80, GatewayHttpsPort: 443}
					m := NewIngressConfig(fake, nil, "higress-system", options)
					if v1beta1 {
						m.remoteIngressControllers = map[cluster.ID]common.IngressController{"test": controllerv1beta1.NewController(fake, fake, options, nil)}
					} else {
						m.remoteIngressControllers = map[cluster.ID]common.IngressController{"test": controllerv1.NewController(fake, fake, options, nil)}
					}

					wrap := func(name string, spec any, annots map[string]string) common.WrapperConfig {
						annots[common.ClusterIdAnnotation] = "test"
						cfg := &config.Config{Meta: config.Meta{Namespace: "higress-system", Name: name, Annotations: annots}, Spec: spec}
						parsed := &annotations.Ingress{Meta: annotations.Meta{Namespace: cfg.Namespace, Name: cfg.Name}}
						require.NoError(t, annotations.NewAnnotationHandlerManager().Parse(annots, parsed, &annotations.GlobalContext{}))
						return common.WrapperConfig{Config: cfg, AnnotationsConfig: parsed}
					}
					result := m.convertVirtualService([]common.WrapperConfig{
						wrap("base", spec(v1beta1, paths), map[string]string{"higress.io/destination": "v1.static:80"}),
						wrap("canary", spec(v1beta1, []string{"/api"}), map[string]string{
							"higress.io/destination":   "v2.static:80",
							"higress.io/canary":        "true",
							"higress.io/canary-weight": strconv.Itoa(int(weight)),
						}),
					})
					require.Len(t, result, 1)

					routes := result[0].Spec.(*networking.VirtualService).Http
					require.Len(t, routes, len(paths))
					var canaries int
					for _, route := range routes {
						got := map[string]int32{}
						for _, dest := range route.Route {
							got[dest.Destination.Host] = dest.Weight
						}
						if len(route.Route) == 2 {
							canaries++
							require.Equal(t, map[string]int32{"v1.static": 100 - weight, "v2.static": weight}, got)
							continue
						}
						require.Equal(t, map[string]int32{"v1.static": 100}, got)
					}
					require.Equal(t, 1, canaries)
				})
			}
		}
	}
}
