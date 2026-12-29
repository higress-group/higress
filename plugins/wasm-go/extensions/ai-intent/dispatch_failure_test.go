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

package main

import (
	"errors"
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// failingClient 模拟同步分发失败：Post 立刻返回 error，宿主不会产生任何回调。
// 生产环境中这对应集群不存在、请求头非法等 DispatchHttpCall 直接失败的情况。
type failingClient struct {
	wrapper.HttpClient
	err error
}

func (c failingClient) Post(string, [][2]string, []byte, wrapper.ResponseCallback, ...uint32) error {
	return c.err
}

// nopContext 只用来满足接口。同步失败分支不会读写上下文，所有方法都不会被调用。
type nopContext struct {
	wrapper.HttpContext
}

// 分发失败时不会有回调来唤醒请求，因此 onHttpRequestBody 必须返回
// ActionContinue；若返回 ActionPause，请求既没有被暂停的挂起点、也没有
// 回调，会一直挂到客户端超时。
func TestSyncDispatchFailureResumesRequest(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		// 先建一个宿主实例，让 proxywasm 的 host call 可用（ResumeHttpRequest 需要）。
		host, status := test.NewTestHost(basicIntentConfig)
		require.Equal(t, types.OnPluginStartStatusOK, status)
		defer host.Reset()
		host.CallOnHttpRequestHeaders([][2]string{
			{":authority", "example.com"},
			{":path", "/v1/chat/completions"},
			{":method", "POST"},
		})

		config := &PluginConfig{}
		require.NoError(t, parseConfig(gjson.ParseBytes(basicIntentConfig), config, &recordingConfigLog{}))
		config.LLMInfo.ProxyClient = failingClient{err: errors.New("bad argument: unknown cluster")}

		action := onHttpRequestBody(
			nopContext{},
			*config,
			[]byte(`{"model":"qwen-turbo","messages":[{"role":"user","content":"今天天气怎么样"}]}`),
			&recordingConfigLog{},
		)
		require.Equal(t, types.ActionContinue, action,
			"同步分发失败后必须放行请求，否则没有任何回调会唤醒它")
	})
}

// 分发成功（回调稍后到达）时仍然要暂停请求，等待意图识别结果写回属性。
func TestAsyncDispatchPausesRequest(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(basicIntentConfig)
		require.Equal(t, types.OnPluginStartStatusOK, status)
		defer host.Reset()

		host.CallOnHttpRequestHeaders([][2]string{
			{":authority", "example.com"},
			{":path", "/v1/chat/completions"},
			{":method", "POST"},
		})
		action := host.CallOnHttpRequestBody([]byte(`{"messages":[{"role":"user","content":"今天天气怎么样"}]}`))
		require.Equal(t, types.ActionPause, action, "分发成功时必须暂停，等待回调写回意图类别")
	})
}
