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
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJSONBodyPreservesSourceFragments(t *testing.T) {
	rules := []map[string]any{
		{
			"operate": "rename",
			"body": []map[string]string{
				{"oldKey": "old", "newKey": "renamed"},
				{"oldKey": "missingSource", "newKey": "missingRename"},
			},
		},
		{
			"operate": "map", "mapSource": "body",
			"body": []map[string]string{
				{"fromKey": "old", "toKey": "copied"},
				{"fromKey": "missingSource", "toKey": "missingCopy"},
			},
		},
		{
			"operate": "map", "mapSource": "headers",
			"body": []map[string]string{{"fromKey": "X-Fragment-Control", "toKey": "fromHeader"}},
		},
		{
			"operate": "append",
			"body": []map[string]string{
				{"key": "array", "appendValue": "1"},
				{"key": "object", "appendValue": "1"},
				{"key": "scalar", "appendValue": "1"},
				{"key": "stringValue", "appendValue": "1"},
				{"key": "nullValue", "appendValue": "1"},
				{"key": "empty", "appendValue": "1"},
				{"key": "missingAppend", "appendValue": "1"},
				{"key": "nested.arr", "appendValue": "1"},
				{"key": "newNumber", "appendValue": "9007199254740993", "value_type": "number"},
			},
		},
	}
	config := configJSON(map[string]any{"reroute": false, "reqRules": rules, "respRules": rules})
	const source = `{"z":[9007199254740993,-9007199254740993,1.234567890123456789,null,false,"quoted\"value"],"a":1e3,"a":1.0}`
	const input = `{"old":` + source + `,
		"array":[9007199254740993,1.0,1e3,{"z":1,"a":2},"\u0061"],
		"object":{"z":9007199254740993,"a":0,"a":1},
		"scalar":9007199254740993,
		"stringValue":"abc",
		"nullValue":null,
		"empty":[ ],
		"nested":{"arr":[1e3]},
		"newNumber":["existing"]
	}`
	want := []struct{ key, value string }{
		{"renamed", source},
		{"copied", source},
		{"array", `[9007199254740993,1.0,1e3,{"z":1,"a":2},"\u0061","1"]`},
		{"object", `[{"z":9007199254740993,"a":0,"a":1},"1"]`},
		{"scalar", `[9007199254740993,"1"]`},
		{"stringValue", `["abc","1"]`},
		{"nullValue", `[null,"1"]`},
		{"empty", `["1"]`},
		{"missingAppend", `"1"`},
		{"nested", `{"arr":[1e3,"1"]}`},
		{"newNumber", `["existing",9007199254740992]`},
	}

	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)
		defer host.CompleteHttp()

		require.Equal(t, types.HeaderStopIteration, host.CallOnHttpRequestHeaders([][2]string{
			{":method", "POST"}, {":authority", "example.com"}, {":path", "/"},
			{"content-type", "application/json"}, {"X-Fragment-Control", "request"},
		}))
		require.Equal(t, types.ActionContinue, host.CallOnHttpRequestBody([]byte(input)))
		require.Equal(t, types.HeaderStopIteration, host.CallOnHttpResponseHeaders([][2]string{
			{":status", "200"}, {"content-type", "application/json"}, {"X-Fragment-Control", "response"},
		}))
		require.Equal(t, types.ActionContinue, host.CallOnHttpResponseBody([]byte(input)))

		for _, observed := range []struct {
			side string
			body []byte
		}{{"request", host.GetRequestBody()}, {"response", host.GetResponseBody()}} {
			var fields map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(observed.body, &fields), "%s body: %s", observed.side, observed.body)
			assert.NotContains(t, fields, "old", observed.side)
			assert.NotContains(t, fields, "missingRename", observed.side)
			assert.NotContains(t, fields, "missingCopy", observed.side)
			for _, field := range want {
				var compact bytes.Buffer
				if assert.NoError(t, json.Compact(&compact, fields[field.key]), "%s %s", observed.side, field.key) {
					assert.Equal(t, field.value, compact.String(), "%s %s", observed.side, field.key)
				}
			}
			var headerValues bytes.Buffer
			require.NoError(t, json.Compact(&headerValues, fields["fromHeader"]), observed.side)
			assert.Equal(t, `["`+observed.side+`"]`, headerValues.String(), observed.side)
		}
	})
}
