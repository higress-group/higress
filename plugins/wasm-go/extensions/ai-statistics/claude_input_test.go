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
	"encoding/json"
	"fmt"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"testing"
)

func TestClaudeStreamingToolArgumentsThroughPluginConfig(t *testing.T) {
	cases := []struct {
		name, input string
		deltas      []string
		want        string
	}{
		{"empty-with-delta", `{}`, []string{`{"city":`, `"Beijing"}`}, `{"city":"Beijing"}`},
		{"nonempty-no-delta", `{"old":1}`, nil, `{"old":1}`},
		{"nonempty-valid-delta", `{"old":1}`, []string{"", `{"new":2}`}, `{"new":2}`},
		{"nonempty-invalid-delta", `{"old":1}`, []string{`{"new":`}, `{"old":1}`},
		{"nonobject-delta", `{"old":1}`, []string{`[]`}, `{"old":1}`},
		{"no-arguments", `{}`, nil, `{}`},
		{"empty-invalid-delta", `{}`, []string{`{"new":`}, `{}`},
		{"missing-invalid-delta", "", []string{`{"new":`}, ""},
	}
	test.RunTest(t, func(t *testing.T) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				config := json.RawMessage(`{"attributes":[{"key":"tool_calls","apply_to_log":true}]}`)
				host, status := test.NewTestHost(config)
				defer host.Reset()
				require.Equal(t, types.OnPluginStartStatusOK, status)
				host.CallOnHttpRequestHeaders([][2]string{{":method", "POST"}, {":path", "/v1/messages"}, {":authority", "example.com"}, {"content-type", "application/json"}})
				host.CallOnHttpRequestBody([]byte(`{"model":"fixture","messages":[{"role":"user","content":"weather"}],"stream":true}`))
				host.CallOnHttpResponseHeaders([][2]string{{":status", "200"}, {"content-type", "text/event-stream"}})
				events := []string{`{"type":"message_start","message":{"id":"msg-1","model":"fixture","usage":{"input_tokens":12,"output_tokens":0}}}`}
				for _, idx := range []int{0, 3} {
					input := ""
					if tc.input != "" {
						input = `,"input":` + tc.input
					}
					events = append(events, fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"tool_use","id":"tool-%d","name":"weather"%s}}`, idx, idx, input))
					for _, part := range tc.deltas {
						blob, _ := json.Marshal(map[string]any{"type": "content_block_delta", "index": idx, "delta": map[string]any{"type": "input_json_delta", "partial_json": part}})
						events = append(events, string(blob))
					}
					events = append(events, fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, idx))
				}
				events = append(events, `{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":8}}`, `{"type":"message_stop"}`)
				for i, event := range events {
					wire := []byte("data: " + event + "\n\n")
					middle := len(wire) / 2
					host.CallOnHttpStreamingResponseBody(wire[:middle], false)
					host.CallOnHttpStreamingResponseBody(wire[middle:], i == len(events)-1)
				}
				raw, err := host.GetProperty([]string{wrapper.AILogKey})
				require.NoError(t, err)
				calls := gjson.Get(wrapper.UnmarshalStr(`"`+string(raw)+`"`), "tool_calls").Array()
				require.Len(t, calls, 2, string(raw))
				for i, idx := range []int{0, 3} {
					require.Equal(t, int64(idx), calls[i].Get("index").Int())
					require.Equal(t, fmt.Sprintf("tool-%d", idx), calls[i].Get("id").String())
					require.Equal(t, tc.want, calls[i].Get("function.arguments").String())
				}
				host.CompleteHttp()
			})
		}

		t.Run("interleaved-deltas-with-per-index-fallback", func(t *testing.T) {
			config := json.RawMessage(`{"attributes":[{"key":"tool_calls","apply_to_log":true}]}`)
			host, status := test.NewTestHost(config)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)
			host.CallOnHttpRequestHeaders([][2]string{{":method", "POST"}, {":path", "/v1/messages"}, {":authority", "example.com"}, {"content-type", "application/json"}})
			host.CallOnHttpRequestBody([]byte(`{"model":"fixture","messages":[{"role":"user","content":"weather and time"}],"stream":true}`))
			host.CallOnHttpResponseHeaders([][2]string{{":status", "200"}, {"content-type", "text/event-stream"}})

			events := []string{
				`{"type":"message_start","message":{"id":"msg-1","model":"fixture","usage":{"input_tokens":12,"output_tokens":0}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"tool-0","name":"weather","input":{"city":"Shanghai"}}}`,
				`{"type":"content_block_start","index":3,"content_block":{"type":"tool_use","id":"tool-3","name":"clock","input":{"timezone":"UTC"}}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"city\":"}}`,
				`{"type":"content_block_delta","index":3,"delta":{"type":"input_json_delta","partial_json":"{\"timezone\":"}}`,
				`{"type":"content_block_stop","index":3}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"\"Beijing\"}"}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":8}}`,
				`{"type":"message_stop"}`,
			}
			for i, event := range events {
				wire := []byte("data: " + event + "\n\n")
				middle := len(wire) / 2
				host.CallOnHttpStreamingResponseBody(wire[:middle], false)
				host.CallOnHttpStreamingResponseBody(wire[middle:], i == len(events)-1)
			}

			raw, err := host.GetProperty([]string{wrapper.AILogKey})
			require.NoError(t, err)
			calls := gjson.Get(wrapper.UnmarshalStr(`"`+string(raw)+`"`), "tool_calls").Array()
			require.Len(t, calls, 2, string(raw))
			require.EqualValues(t, 0, calls[0].Get("index").Int())
			require.Equal(t, "tool-0", calls[0].Get("id").String())
			require.Equal(t, `{"city":"Beijing"}`, calls[0].Get("function.arguments").String())
			require.EqualValues(t, 3, calls[1].Get("index").Int())
			require.Equal(t, "tool-3", calls[1].Get("id").String())
			require.Equal(t, `{"timezone":"UTC"}`, calls[1].Get("function.arguments").String())
			host.CompleteHttp()
		})
	})
}
