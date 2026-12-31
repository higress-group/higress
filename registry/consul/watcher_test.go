// Copyright (c) 2026 Alibaba Group Holding Ltd.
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

package consul

import (
	"testing"

	consulapi "github.com/hashicorp/consul/api"
	"github.com/stretchr/testify/assert"
	"istio.io/api/networking/v1alpha3"
)

func newInstance(serviceAddress string, node *consulapi.Node, port int, status string) *consulapi.ServiceEntry {
	return &consulapi.ServiceEntry{
		Node:    node,
		Service: &consulapi.AgentService{ID: "demo", Service: "demo", Address: serviceAddress, Port: port},
		Checks:  consulapi.HealthChecks{{Status: status}},
	}
}

func TestGenerateServiceEntryAddress(t *testing.T) {
	node := &consulapi.Node{Address: "10.0.0.1"}
	cases := []struct {
		name              string
		instances         []*consulapi.ServiceEntry
		expectedAddresses []string
		expectedPort      uint32
		resolution        v1alpha3.ServiceEntry_Resolution
	}{
		{
			name:              "service address is preferred over node address",
			instances:         []*consulapi.ServiceEntry{newInstance("10.0.0.2", node, 8080, consulapi.HealthPassing)},
			expectedAddresses: []string{"10.0.0.2"},
			expectedPort:      8080,
			resolution:        v1alpha3.ServiceEntry_STATIC,
		},
		{
			name:              "empty service address falls back to node address",
			instances:         []*consulapi.ServiceEntry{newInstance("", node, 8080, consulapi.HealthPassing)},
			expectedAddresses: []string{"10.0.0.1"},
			expectedPort:      8080,
			resolution:        v1alpha3.ServiceEntry_STATIC,
		},
		{
			name:              "ipv6 address stays static",
			instances:         []*consulapi.ServiceEntry{newInstance("2001:db8::1", node, 8080, consulapi.HealthPassing)},
			expectedAddresses: []string{"2001:db8::1"},
			expectedPort:      8080,
			resolution:        v1alpha3.ServiceEntry_STATIC,
		},
		{
			name: "domain address is resolved by DNS",
			instances: []*consulapi.ServiceEntry{
				newInstance("10.0.0.2", node, 8080, consulapi.HealthPassing),
				newInstance("demo.example.com", node, 8080, consulapi.HealthPassing),
			},
			expectedAddresses: []string{"10.0.0.2", "demo.example.com"},
			expectedPort:      8080,
			resolution:        v1alpha3.ServiceEntry_DNS,
		},
		{
			name: "instance without any address is skipped",
			instances: []*consulapi.ServiceEntry{
				newInstance("", nil, 9090, consulapi.HealthPassing),
				newInstance("", &consulapi.Node{}, 9090, consulapi.HealthPassing),
				newInstance("10.0.0.2", node, 8080, consulapi.HealthPassing),
			},
			expectedAddresses: []string{"10.0.0.2"},
			expectedPort:      8080,
			resolution:        v1alpha3.ServiceEntry_STATIC,
		},
		{
			name: "unhealthy instance does not affect the result",
			instances: []*consulapi.ServiceEntry{
				newInstance("demo.example.com", node, 9090, consulapi.HealthCritical),
				newInstance("", node, 8080, consulapi.HealthPassing),
			},
			expectedAddresses: []string{"10.0.0.1"},
			expectedPort:      8080,
			resolution:        v1alpha3.ServiceEntry_STATIC,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			se := (&watcher{}).generateServiceEntry("demo.dc1.consul", c.instances)
			if !assert.NotNil(t, se) {
				return
			}
			var addresses []string
			for _, endpoint := range se.Endpoints {
				addresses = append(addresses, endpoint.Address)
			}
			assert.Equal(t, c.expectedAddresses, addresses)
			assert.Equal(t, c.expectedPort, se.Ports[0].Number)
			assert.Equal(t, c.resolution, se.Resolution)
		})
	}

	t.Run("no instance has an address", func(t *testing.T) {
		instances := []*consulapi.ServiceEntry{newInstance("", nil, 8080, consulapi.HealthPassing)}
		assert.Nil(t, (&watcher{}).generateServiceEntry("demo.dc1.consul", instances))
	})
}
