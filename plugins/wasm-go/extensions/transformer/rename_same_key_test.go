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

package main

import (
	"bytes"
	"encoding/json"
	"net/url"
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
)

func TestRenameThroughPluginConfig(t *testing.T) {
	config := json.RawMessage(`{
		"reroute": false,
		"reqRules": [{
			"operate": "rename",
			"headers": [
				{"oldKey":"X-Client-Id","newKey":"x-client-id"},
				{"oldKey":"X-Multi","newKey":"x-multi"},
				{"oldKey":"X-Old","newKey":"X-Target"}
			],
			"querys": [
				{"oldKey":"keep","newKey":"keep"},
				{"oldKey":"Q","newKey":"q"},
				{"oldKey":"old","newKey":"target"}
			],
			"body": [
				{"oldKey":"label","newKey":"label"},
				{"oldKey":"missing","newKey":"missing"},
				{"oldKey":"old","newKey":"target"}
			]
		}],
		"respRules": [{
			"operate": "rename",
			"headers": [{"oldKey":"X-Trace-Id","newKey":"x-trace-id"}],
			"body": [
				{"oldKey":"label","newKey":"label"},
				{"oldKey":"missing","newKey":"missing"},
				{"oldKey":"old","newKey":"target"}
			]
		}]
	}`)

	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)
		defer host.CompleteHttp()

		require.Equal(t, types.HeaderStopIteration, host.CallOnHttpRequestHeaders([][2]string{
			{":method", "POST"}, {":authority", "example.com"},
			{":path", "/p?keep=yes&Q=case&old=1&target=keep"},
			{"content-type", "application/json"}, {"X-Client-Id", "client-123"},
			{"X-Multi", "one"}, {"X-Multi", "two"},
			{"X-Old", "1"}, {"X-Target", "keep"},
		}))
		reqHeaders := headersToMap(host.GetRequestHeaders())
		require.Equal(t, []string{"one", "two"}, reqHeaders["x-multi"])
		require.Equal(t, []string{"client-123"}, reqHeaders["x-client-id"])
		require.Equal(t, []string{"keep", "1"}, reqHeaders["x-target"])
		require.NotContains(t, reqHeaders, "x-old")
		path, err := url.ParseRequestURI(reqHeaders[":path"][0])
		require.NoError(t, err)
		require.Equal(t, url.Values{"keep": {"yes"}, "q": {"case"}, "target": {"keep", "1"}}, path.Query())

		input := []byte(`{"label":{"items":[9007199254740993]},"old":1,"target":2}`)
		want := `{"label":{"items":[9007199254740993]},"target":1}`
		require.Equal(t, types.ActionContinue, host.CallOnHttpRequestBody(input))
		var body bytes.Buffer
		require.NoError(t, json.Compact(&body, host.GetRequestBody()))
		require.Equal(t, want, body.String())

		require.Equal(t, types.ActionContinue, host.CallOnHttpResponseHeaders([][2]string{
			{":status", "200"}, {"content-type", "application/json"}, {"X-Trace-Id", "trace-123"},
		}))
		require.Equal(t, []string{"trace-123"}, headersToMap(host.GetResponseHeaders())["x-trace-id"])
		require.Equal(t, types.ActionContinue, host.CallOnHttpResponseBody(input))
		body.Reset()
		require.NoError(t, json.Compact(&body, host.GetResponseBody()))
		require.Equal(t, want, body.String())
	})

	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)
		defer host.CompleteHttp()

		require.Equal(t, types.HeaderStopIteration, host.CallOnHttpRequestHeaders([][2]string{
			{":method", "POST"}, {":authority", "example.com"}, {":path", "/p"},
			{"content-type", "application/x-www-form-urlencoded"},
		}))
		require.Equal(t, types.ActionContinue, host.CallOnHttpRequestBody([]byte("label=stay&old=1&target=keep")))
		got, err := url.ParseQuery(string(host.GetRequestBody()))
		require.NoError(t, err)
		require.Equal(t, url.Values{"label": {"stay"}, "target": {"keep", "1"}}, got)
	})
}

func TestJSONRenameSamePathPreservesBytes(t *testing.T) {
	handler := jsonHandler{kvtOps: []kvtOperation{{
		kvtOpType:      RenameK,
		renameKvtGroup: []renameKvt{{oldKey: "label", newKey: "label"}},
	}}}
	const input = `{
  "label" : { "items": [9007199254740993], "text": "\u0061" },
  "untouched" : 1
}
`
	got, err := handler.handle("example.com", "/p", []byte(input), nil)
	require.NoError(t, err)
	require.Equal(t, input, string(got))
}
