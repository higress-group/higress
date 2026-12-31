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
	"time"

	"github.com/stretchr/testify/require"
	"istio.io/istio/pkg/config"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/cache"

	api "github.com/alibaba/higress/v2/api/extensions/v1alpha1"
	ext "github.com/alibaba/higress/v2/client/pkg/apis/extensions/v1alpha1"
	listers "github.com/alibaba/higress/v2/client/pkg/listers/extensions/v1alpha1"
	"github.com/alibaba/higress/v2/pkg/ingress/kube/util"
)

func TestWasmPluginCreationTime(t *testing.T) {
	index := cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{})
	m := &IngressConfig{
		namespace:        "test",
		wasmPlugins:      make(map[string]config.Config),
		wasmPluginLister: listers.NewWasmPluginLister(index),
	}
	put := func(name string, created time.Time) util.ClusterNamespacedName {
		key := util.ClusterNamespacedName{NamespacedName: types.NamespacedName{Name: name, Namespace: m.namespace}}
		cr := &ext.WasmPlugin{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: m.namespace, CreationTimestamp: metav1.NewTime(created)},
			Spec:       api.WasmPlugin{Url: "file:///echo.wasm"},
		}
		require.NoError(t, index.Update(cr))
		m.AddOrUpdateWasmPlugin(key)
		return key
	}
	times := func() map[string]time.Time {
		got := make(map[string]time.Time)
		for _, p := range m.convertWasmPlugin(nil) {
			require.Equal(t, m.namespace, p.Namespace)
			got[p.Name] = p.CreationTimestamp
		}
		return got
	}
	early, late := time.Unix(100, 0), time.Unix(200, 0)
	put("a", late)
	z := put("z", early)
	put("a", late)
	require.Equal(t, map[string]time.Time{"z": early, "a": late}, times())
	cr, exists, err := index.GetByKey("test/z")
	require.NoError(t, err)
	require.True(t, exists)
	require.NoError(t, index.Delete(cr))
	m.DeleteWasmPlugin(z)
	require.Equal(t, map[string]time.Time{"a": late}, times())
	put("z", late)
	put("zero", time.Time{})
	require.Equal(t, map[string]time.Time{"a": late, "z": late, "zero": {}}, times())
}
