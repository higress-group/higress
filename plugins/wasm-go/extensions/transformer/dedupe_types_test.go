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
	"strings"
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJSONDedupeThroughPluginConfig(t *testing.T) {
	cases := []struct{ key, strategy, input, want string }{
		{"types", "RETAIN_UNIQUE", `[1,"1",true,"true",null,""]`, `[1,"1",true,"true",null,""]`},
		{"object_string", "RETAIN_UNIQUE", `[{"a":1},"{\"a\":1}"]`, `[{"a":1},"{\"a\":1}"]`},
		{"duplicate_types", "RETAIN_UNIQUE", `[1,"1",1,"1",true,"true",true,"true"]`, `[1,"1",true,"true"]`},
		{"strings", "RETAIN_UNIQUE", `["a","a","b"]`, `["a","b"]`},
		{"numbers", "RETAIN_UNIQUE", `[1,1,2]`, `[1,2]`},
		{"single_string", "RETAIN_UNIQUE", `["a","a"]`, `"a"`},
		{"equivalent", "RETAIN_UNIQUE", `[1.0,1,1e0,1.50,15e-1]`, `[1.0,1.50]`},
		{"adjacent", "RETAIN_UNIQUE", `[9007199254740992,9007199254740993]`, `[9007199254740992,9007199254740993]`},
		{"exponents", "RETAIN_UNIQUE", `[1e1000,10e999,2e1000]`, `[1e1000,2e1000]`},
		{"single_exponent", "RETAIN_UNIQUE", `[1e400]`, `1e400`},
		{"negative_zero_first", "RETAIN_UNIQUE", `[-0,0]`, `-0`},
		{"positive_zero_first", "RETAIN_UNIQUE", `[0,-0.0]`, `0`},
		{"objects", "RETAIN_UNIQUE", `[{"z":[1.0,{"b":2,"a":1}],"a":2},{"a":2,"z":[1,{"a":1,"b":2}]}]`, `{"z":[1.0,{"b":2,"a":1}],"a":2}`},
		{"arrays", "RETAIN_UNIQUE", `[[1,2],[1.0,2.0],[2,1]]`, `[[1,2],[2,1]]`},
		{"duplicate_keys", "RETAIN_UNIQUE", `[{"outer":[{"a":1,"\u0061":2}]},{"outer":[{"a":1,"\u0061":2}]},{"outer":[{"a":1}]}]`, `[{"outer":[{"a":1,"\u0061":2}]},{"outer":[{"a":1}]}]`},
		{"escaped_key", "RETAIN_UNIQUE", `[{"\u0061":1},{"a":1}]`, `{"\u0061":1}`},
		{"unique_null", "RETAIN_UNIQUE", `[null,null]`, `null`},
		{"first_null", "RETAIN_FIRST", `[null,1]`, `null`},
		{"last_null", "RETAIN_LAST", `[1,null]`, `null`},
		{"first_fragment", "RETAIN_FIRST", `[{"z":9007199254740993,"a":1.0},0]`, `{"z":9007199254740993,"a":1.0}`},
		{"last_fragment", "RETAIN_LAST", `[0,{"z":9007199254740993,"a":1.0}]`, `{"z":9007199254740993,"a":1.0}`},
		{"split_first", "SPLIT_AND_RETAIN_FIRST", `["a,b","c"]`, `"a"`},
		{"split_last", "SPLIT_AND_RETAIN_LAST", `["a,b","c"]`, `"b"`},
		{"empty_array", "RETAIN_UNIQUE", `[]`, `[]`},
		{"scalar", "RETAIN_UNIQUE", `42`, `42`},
	}

	var rules []map[string]string
	var fields []string
	for _, tc := range cases {
		rules = append(rules, map[string]string{"key": tc.key, "strategy": tc.strategy})
		fields = append(fields, `"`+tc.key+`":`+tc.input)
	}
	rules = append(rules, map[string]string{"key": "missing", "strategy": "RETAIN_UNIQUE"})
	body := []byte("{" + strings.Join(fields, ",") + "}")
	configRules := []map[string]any{{"operate": "dedupe", "body": rules}}
	config := configJSON(map[string]any{"reroute": false, "reqRules": configRules, "respRules": configRules})

	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)
		defer host.CompleteHttp()

		require.Equal(t, types.HeaderStopIteration, host.CallOnHttpRequestHeaders([][2]string{
			{":method", "POST"}, {":path", "/"}, {":authority", "example.com"}, {"content-type", "application/json"},
		}))
		require.Equal(t, types.ActionContinue, host.CallOnHttpRequestBody(body))
		require.Equal(t, types.ActionContinue, host.CallOnHttpResponseHeaders([][2]string{
			{":status", "200"}, {"content-type", "application/json"},
		}))
		require.Equal(t, types.ActionContinue, host.CallOnHttpResponseBody(body))

		for _, observed := range []struct {
			side string
			body []byte
		}{{"request", host.GetRequestBody()}, {"response", host.GetResponseBody()}} {
			var got map[string]json.RawMessage
			require.True(t, json.Valid(observed.body), "%s body: %s", observed.side, observed.body)
			require.NoError(t, json.Unmarshal(observed.body, &got))
			assert.NotContains(t, got, "missing", observed.side)
			for _, tc := range cases {
				var compact bytes.Buffer
				require.NoError(t, json.Compact(&compact, got[tc.key]), "%s %s", observed.side, tc.key)
				assert.Equal(t, tc.want, compact.String(), "%s %s", observed.side, tc.key)
			}
		}
	})
}
