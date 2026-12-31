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

package eureka

import (
	"sync"
	"testing"

	"github.com/hudl/fargo"
	"github.com/stretchr/testify/assert"

	"github.com/alibaba/higress/v2/registry/eureka/client"
	"github.com/alibaba/higress/v2/registry/memory"
)

// fakeClient hands the update channel to the test, so that a poll result can be pushed at any time.
type fakeClient struct {
	client.EurekaHttpClient
	updates chan fargo.AppUpdate
}

func (f *fakeClient) ScheduleAppUpdates(string, <-chan struct{}) <-chan fargo.AppUpdate {
	return f.updates
}

func newApp(statuses ...fargo.StatusType) *fargo.Application {
	app := &fargo.Application{Name: "DEMO"}
	for i, status := range statuses {
		app.Instances = append(app.Instances, &fargo.Instance{IPAddr: "10.0.0.1", Port: 8080 + i, Status: status})
	}
	return app
}

func TestSubscribeOnlyPublishesUpInstances(t *testing.T) {
	cases := []struct {
		name     string
		first    *fargo.Application
		update   *fargo.Application
		expected []uint32
	}{
		{
			name:     "all instances are up",
			first:    newApp(fargo.UP, fargo.UP),
			expected: []uint32{8080, 8081},
		},
		{
			name:     "instances which are not up are skipped on the first fetch",
			first:    newApp(fargo.STARTING, fargo.DOWN, fargo.OUTOFSERVICE, fargo.UNKNOWN, fargo.UP),
			expected: []uint32{8084},
		},
		{
			name:     "instance taken out of service is removed by the next poll",
			first:    newApp(fargo.UP, fargo.UP),
			update:   newApp(fargo.UP, fargo.OUTOFSERVICE),
			expected: []uint32{8080},
		},
		{
			name:     "instance is added once it is up",
			first:    newApp(fargo.UP, fargo.STARTING),
			update:   newApp(fargo.UP, fargo.UP),
			expected: []uint32{8080, 8081},
		},
		{
			name:     "service without any up instance is not published",
			first:    newApp(fargo.STARTING),
			expected: nil,
		},
		{
			name:     "last known instances are kept when no instance is up any more",
			first:    newApp(fargo.UP),
			update:   newApp(fargo.DOWN),
			expected: []uint32{8080},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			updated := make(chan struct{}, 1)
			fake := &fakeClient{updates: make(chan fargo.AppUpdate)}
			cache := memory.NewCache()
			w := &watcher{WatchingServices: map[string]*client.Plan{}, cache: cache, mutex: &sync.Mutex{}, eurekaClient: fake}
			w.AppendServiceUpdateHandler(func() { updated <- struct{}{} })

			assert.NoError(t, w.subscribe(c.first))
			defer w.WatchingServices["DEMO"].Stop()
			<-updated
			if c.update != nil {
				fake.updates <- fargo.AppUpdate{App: c.update}
				<-updated
			}

			var ports []uint32
			for _, wrapper := range cache.GetAllServiceWrapper() {
				for _, endpoint := range wrapper.ServiceEntry.Endpoints {
					ports = append(ports, endpoint.Ports["HTTP"])
				}
			}
			assert.Equal(t, c.expected, ports)
		})
	}
}
