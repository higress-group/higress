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

// convertDefaultBackend converts one Ingress with a default backend, next to an unrelated one that
// must always be converted. It returns the destination of the default route for a.test, or nil.
func convertDefaultBackend(t *testing.T, v1beta1 bool, destination string, spec func(backend *corev1.TypedLocalObjectReference) any, resource *corev1.TypedLocalObjectReference) *networking.Destination {
	t.Helper()
	fake := kube.NewFakeClient()
	options := common.Options{Enable: true, ClusterId: "test", RawClusterId: "test__", GatewayHttpPort: 80, GatewayHttpsPort: 443}
	m := NewIngressConfig(fake, nil, "higress-system", options)
	if v1beta1 {
		m.remoteIngressControllers = map[cluster.ID]common.IngressController{"test": controllerv1beta1.NewController(fake, fake, options, nil)}
	} else {
		m.remoteIngressControllers = map[cluster.ID]common.IngressController{"test": controllerv1.NewController(fake, fake, options, nil)}
	}

	wrap := func(name, destination string, spec any) common.WrapperConfig {
		annots := map[string]string{common.ClusterIdAnnotation: "test"}
		if destination != "" {
			annots["higress.io/destination"] = destination
		}
		cfg := &config.Config{Meta: config.Meta{Namespace: "higress-system", Name: name, Annotations: annots}, Spec: spec}
		parsed := &annotations.Ingress{Meta: annotations.Meta{Namespace: cfg.Namespace, Name: cfg.Name}}
		require.NoError(t, annotations.NewAnnotationHandlerManager().Parse(annots, parsed, &annotations.GlobalContext{}))
		return common.WrapperConfig{Config: cfg, AnnotationsConfig: parsed}
	}

	other := wrap("other", "other.static:80", rulesFor(v1beta1, "other.test", "/"))
	var hosts []string
	var found *networking.Destination
	for _, cfg := range m.convertVirtualService([]common.WrapperConfig{wrap("default-backend", destination, spec(resource)), other}) {
		vs := cfg.Spec.(*networking.VirtualService)
		hosts = append(hosts, vs.Hosts...)
		if vs.Hosts[0] != "a.test" {
			continue
		}
		for _, route := range vs.Http {
			if len(route.Match) == 0 {
				found = route.Route[0].Destination
			}
		}
	}
	require.Contains(t, hosts, "other.test", "the unrelated Ingress must still be converted")
	return found
}

func mcpBridge() *corev1.TypedLocalObjectReference {
	group := "networking.higress.io"
	return &corev1.TypedLocalObjectReference{APIGroup: &group, Kind: "McpBridge", Name: "default"}
}

func rulesFor(v1beta1 bool, host, path string) any {
	if v1beta1 {
		return ingressv1beta1.IngressSpec{Rules: []ingressv1beta1.IngressRule{{Host: host, IngressRuleValue: ingressv1beta1.IngressRuleValue{
			HTTP: &ingressv1beta1.HTTPIngressRuleValue{Paths: []ingressv1beta1.HTTPIngressPath{{Path: path, Backend: ingressv1beta1.IngressBackend{Resource: mcpBridge()}}}},
		}}}}
	}
	return ingress.IngressSpec{Rules: []ingress.IngressRule{{Host: host, IngressRuleValue: ingress.IngressRuleValue{
		HTTP: &ingress.HTTPIngressRuleValue{Paths: []ingress.HTTPIngressPath{{Path: path, Backend: ingress.IngressBackend{Resource: mcpBridge()}}}},
	}}}}
}

// An Ingress with an unusual spec.defaultBackend must never take the controller down. It used to
// panic on every conversion, so no configuration of any other Ingress was updated any more.
func TestConvertVirtualServiceDefaultBackend(t *testing.T) {
	group := "k8s.example.com"
	bucket := &corev1.TypedLocalObjectReference{APIGroup: &group, Kind: "StorageBucket", Name: "static-assets"}

	testCases := []struct {
		name        string
		destination string
		resource    *corev1.TypedLocalObjectReference
		expect      *networking.Destination
	}{
		{name: "destination with a port", destination: "web.static:80", resource: mcpBridge(), expect: &networking.Destination{Host: "web.static", Port: &networking.PortSelector{Number: 80}}},
		{name: "destination without a port", destination: "web.static", resource: mcpBridge(), expect: &networking.Destination{Host: "web.static"}},
		{name: "no destination annotation", resource: mcpBridge()},
		{name: "destination annotation without an address", destination: "\n", resource: mcpBridge()},
		{name: "unsupported resource kind", destination: "web.static:80", resource: bucket},
	}
	for _, v1beta1 := range []bool{false, true} {
		version := map[bool]string{false: "v1", true: "v1beta1"}[v1beta1]
		for _, tc := range testCases {
			t.Run(version+"/"+tc.name, func(t *testing.T) {
				spec := func(resource *corev1.TypedLocalObjectReference) any {
					if v1beta1 {
						s := rulesFor(true, "a.test", "/api").(ingressv1beta1.IngressSpec)
						s.Backend = &ingressv1beta1.IngressBackend{Resource: resource}
						return s
					}
					s := rulesFor(false, "a.test", "/api").(ingress.IngressSpec)
					s.DefaultBackend = &ingress.IngressBackend{Resource: resource}
					return s
				}
				got := convertDefaultBackend(t, v1beta1, tc.destination, spec, tc.resource)
				if tc.expect == nil {
					require.Nil(t, got)
					return
				}
				require.NotNil(t, got)
				require.Equal(t, tc.expect.Host, got.Host)
				require.Equal(t, tc.expect.GetPort().GetNumber(), got.GetPort().GetNumber())
			})
		}
	}
}
