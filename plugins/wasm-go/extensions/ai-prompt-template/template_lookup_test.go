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
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
)

func TestTemplateLookup(t *testing.T) {
	var fixtures struct {
		Configs map[string]json.RawMessage
		Cases   []struct {
			Name        string
			Config      string
			Body        string
			Forward     string
			Enable      *string
			MissingName *string `json:"missing_name"`
		}
	}
	raw, err := os.ReadFile("testdata/template_lookup.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &fixtures))
	require.NotEmpty(t, fixtures.Cases)

	test.RunTest(t, func(t *testing.T) {
		for _, tc := range fixtures.Cases {
			t.Run(tc.Name, func(t *testing.T) {
				config, ok := fixtures.Configs[tc.Config]
				require.True(t, ok, "missing fixture configuration")
				// The gateway fixture supplies compact plugin configuration bytes.
				var compactConfig bytes.Buffer
				require.NoError(t, json.Compact(&compactConfig, config))
				host, status := test.NewTestHost(compactConfig.Bytes())
				defer host.Reset()
				require.Equal(t, types.OnPluginStartStatusOK, status)
				before, err := host.GetCounterMetric("ai_prompt_template_unknown_template_total")
				require.NoError(t, err)

				headers := [][2]string{
					{":authority", "example.com"},
					{":path", "/v1/chat/completions"},
					{":method", "POST"},
					{"content-type", "application/json"},
				}
				if tc.Enable != nil {
					headers = append(headers, [2]string{"template-enable", *tc.Enable})
				}
				host.CallOnHttpRequestHeaders(headers)
				action := host.CallOnHttpRequestBody([]byte(tc.Body))
				response := host.GetLocalResponse()
				after, err := host.GetCounterMetric("ai_prompt_template_unknown_template_total")
				require.NoError(t, err)

				if tc.MissingName == nil {
					require.Equal(t, types.ActionContinue, action)
					require.Nil(t, response)
					require.Equal(t, tc.Forward, string(host.GetRequestBody()))
					require.Equal(t, before, after)
					require.Empty(t, host.GetWarnLogs())
				} else {
					require.Equal(t, types.ActionPause, action)
					require.NotNil(t, response)
					require.EqualValues(t, 400, response.StatusCode)
					require.Equal(t, "ai-prompt-template.unknown_template", response.StatusCodeDetail)
					require.Contains(t, response.Headers, [2]string{"content-type", "application/json"})
					require.Len(t, response.Data, 138)
					require.Equal(t, "7246169ab4f15504f6630f6443e108bc3ef91648a700d3e6a843886595b80891", fmt.Sprintf("%x", sha256.Sum256(response.Data)))
					require.Equal(t, tc.Body, string(host.GetRequestBody()))
					require.Equal(t, before+1, after)
					warnings := host.GetWarnLogs()
					require.Len(t, warnings, 1)
					require.Contains(t, warnings[0], fmt.Sprintf("unknown prompt template %q", *tc.MissingName))
				}
				host.CompleteHttp()
			})
		}
	})
}
