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
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"testing"
)

func TestAutoRoutingProviderThroughPluginConfig(t *testing.T) {
	cases := []struct {
		name, input, target, modelHeader, providerHeader, wantModel, wantHeader, wantProvider string
		enabled, keep, noDefault                                                              bool
	}{
		{"rule", "higress/auto", "acme/coder", "x-model", "x-provider", "coder", "acme/coder", "acme", true, false, false},
		{"keep", "higress/auto", "acme/coder", "x-model", "x-provider", "acme/coder", "acme/coder", "acme", true, true, false},
		{"default", "higress/auto", "acme/basic", "", "x-provider", "basic", "acme/basic", "acme", true, false, false},
		{"none", "higress/auto", "", "x-model", "x-provider", "higress/auto", "original-model", "original-provider", true, false, true},
		{"no-provider", "higress/auto", "acme/coder", "x-model", "", "acme/coder", "acme/coder", "", true, false, false},
		{"plain", "higress/auto", "coder", "x-model", "x-provider", "coder", "coder", "original-provider", true, false, false},
		{"slashes", "higress/auto", "acme/team/coder", "x-model", "x-provider", "team/coder", "acme/team/coder", "acme", true, false, false},
		{"same-header", "higress/auto", "acme/coder", "x-shared", "x-shared", "coder", "acme", "acme", true, false, false},
		{"explicit", "acme/coder", "acme/coder", "x-model", "x-provider", "coder", "acme/coder", "acme", true, false, false},
		{"disabled", "higress/auto", "acme/coder", "x-model", "x-provider", "auto", "higress/auto", "higress", false, false, false},
	}
	test.RunTest(t, func(t *testing.T) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				rules := []map[string]string{{"pattern": "code", "model": tc.target}}
				def := tc.target
				if tc.noDefault {
					rules = nil
					def = ""
				}
				message := "code please"
				if tc.name == "default" {
					message = "hello"
					rules = nil
				}
				cfg := map[string]any{"modelToHeader": tc.modelHeader, "addProviderHeader": tc.providerHeader, "keepOriginalModelName": tc.keep, "autoRouting": map[string]any{"enable": tc.enabled, "defaultModel": def, "rules": rules}}
				raw, err := json.Marshal(cfg)
				require.NoError(t, err)
				host, status := test.NewTestHost(raw)
				defer host.Reset()
				defer host.CompleteHttp()
				require.Equal(t, types.OnPluginStartStatusOK, status)
				headers := [][2]string{{":authority", "example.com"}, {":path", "/v1/chat/completions"}, {":method", "POST"}, {"content-type", "application/json"}}
				if tc.modelHeader != "" {
					headers = append(headers, [2]string{tc.modelHeader, "original-model"})
				}
				if tc.providerHeader != "" && tc.providerHeader != tc.modelHeader {
					headers = append(headers, [2]string{tc.providerHeader, "original-provider"})
				}
				host.CallOnHttpRequestHeaders(headers)
				body, _ := json.Marshal(map[string]any{"model": tc.input, "messages": []map[string]string{{"role": "user", "content": message}}})
				require.Equal(t, types.ActionContinue, host.CallOnHttpRequestBody(body))
				require.Equal(t, tc.wantModel, gjson.GetBytes(host.GetRequestBody(), "model").String())
				mh := tc.modelHeader
				if mh == "" {
					mh = DefaultModelHeader
				}
				value, ok := getHeader(host.GetRequestHeaders(), mh)
				require.True(t, ok)
				require.Equal(t, tc.wantHeader, value)
				if tc.providerHeader != "" {
					value, ok = getHeader(host.GetRequestHeaders(), tc.providerHeader)
					require.True(t, ok)
					require.Equal(t, tc.wantProvider, value)
				}
			})
		}
	})
}
