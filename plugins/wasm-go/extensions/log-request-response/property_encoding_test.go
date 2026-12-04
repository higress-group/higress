// Copyright (c) 2023 Alibaba Group Holding Ltd.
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
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
)

var propertyStringCases = []struct{ name, value, want string }{
	{"plain", "plain", "plain"},
	{"empty", "", ""},
	{"unicode", "引号\"与\\反斜杠\n\r\t", `引号\"与\\反斜杠\n\r\t`},
	{"html", "<script>&", `\u003cscript\u003e\u0026`},
	{"control", string([]byte{0, 1, 31, 255}), `\u0000\u0001\u001f\ufffd`},
	{"line-separators", "\u2028\u2029", `\u2028\u2029`},
}

func TestPropertyStringEncoding(t *testing.T) {
	test.RunGoTest(t, func(t *testing.T) {
		host, _ := test.NewTestHost(json.RawMessage(`{}`))
		defer host.Reset()
		for i, tc := range propertyStringCases {
			key := fmt.Sprintf("encoding-test-%d", i)
			setPropertyWithMarshal(key, tc.value)
			got, err := host.GetProperty([]string{key})
			if tc.value == "" {
				// A failed empty write must not depend on a previous case's property.
				require.Error(t, err)
				continue
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, string(got))
		}
	})
}

func TestRequestBodyStringEncoding(t *testing.T) {
	for _, tc := range propertyStringCases {
		t.Run(tc.name, func(t *testing.T) {
			test.RunTest(t, func(t *testing.T) {
				host, status := test.NewTestHost(json.RawMessage(`{"request":{"body":{"enabled":true,"maxSize":1048576,"contentTypes":["text/plain"]}}}`))
				defer host.Reset()
				require.Equal(t, types.OnPluginStartStatusOK, status)
				host.CallOnHttpRequestHeaders([][2]string{{":authority", "test.com"}, {":path", "/"}, {":method", "POST"}, {"content-type", "text/plain"}})
				host.CallOnHttpRequestBody([]byte(tc.value))
				got, err := host.GetProperty([]string{logKeyRequestBody})
				if tc.value == "" {
					require.Error(t, err)
				} else {
					require.NoError(t, err)
					require.Equal(t, tc.want, string(got))
				}
				host.CompleteHttp()
			})
		})
	}
}
