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
	"math"
	"math/big"
	"strconv"
	"testing"
)

// The oracle follows Go 1.24.4's original normalization after ParseFloat.
func originalNumber(number json.Number) (json.Number, bool) {
	value, err := strconv.ParseFloat(string(number), 64)
	if err != nil {
		return "", false
	}
	rational, ok := new(big.Rat).SetString(string(number))
	if !ok {
		return "", false
	}
	if rational.IsInt() {
		return json.Number(rational.Num().String()), true
	}
	if _, exact := rational.Float64(); !exact && math.Abs(value) < 0x1p-1022 {
		return json.Number(strconv.FormatFloat(value, 'g', -1, 64)), true
	}
	return number, true
}

func TestNormalizeJSONNumberCompatibility(t *testing.T) {
	cases := []struct {
		literal, want string
		reject        bool
	}{
		{"1e-400", "0", false}, {"-1e-400", "-0", false},
		{"1e-1000000", "0", false}, {"-1E-1000000", "-0", false},
		{"0", "0", false}, {"-0e-1000000", "0", false},
		{"1e-1000001", "", true}, {"1.0e-1000000", "", true},
		{"1e-9223372036854775809", "", true},
		{"0e-9223372036854775809", "", true},
		{"5e-324", "5e-324", false}, {"-5e-324", "-5e-324", false},
		{"2e-324", "0", false}, {"3e-324", "5e-324", false},
		{"2.2250738585072014e-308", "2.2250738585072014e-308", false},
		{"9007199254740993", "9007199254740993", false},
		{"1.234567890123456789", "1.234567890123456789", false},
		{"1e309", "", true}, {"1E-0000400", "0", false},
	}
	for _, tc := range cases {
		t.Run(tc.literal, func(t *testing.T) {
			want, allowed := originalNumber(json.Number(tc.literal))
			got, err := normalizeJSONNumber(json.Number(tc.literal))
			require.Equal(t, !tc.reject, allowed)
			require.Equal(t, tc.reject, err != nil)
			if !tc.reject {
				require.Equal(t, json.Number(tc.want), want)
				require.Equal(t, want, got)
			}
		})
	}
}

func TestRequestValidationUnderflowThroughPluginConfig(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		for _, literal := range []string{"1e-400", "-1e-400", "0", "5e-324", "9007199254740993", "1e-1000001", "-1"} {
			t.Run(literal, func(t *testing.T) {
				config := json.RawMessage(`{"body_schema":{"type":"object","properties":{"value":{"type":"number","minimum":0}},"required":["value"]},"rejected_code":422,"rejected_msg":"schema rejected"}`)
				host, status := test.NewTestHost(config)
				defer host.Reset()
				defer host.CompleteHttp()
				require.Equal(t, types.OnPluginStartStatusOK, status)
				host.CallOnHttpRequestHeaders([][2]string{{":method", "POST"}, {":path", "/"}, {":authority", "example.com"}, {"content-type", "application/json"}})
				host.CallOnHttpRequestBody([]byte(`{"value":` + literal + `}`))
				if literal == "1e-1000001" || literal == "-1" {
					require.NotNil(t, host.GetLocalResponse())
				} else {
					require.Nil(t, host.GetLocalResponse())
				}
			})
		}
	})
}

var numberResult json.Number

func BenchmarkNormalizeJSONNumber(b *testing.B) {
	for _, literal := range []string{"0", "1.25", "1e-400", "1e-100000", "1e-1000000"} {
		b.Run(literal, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				numberResult, _ = normalizeJSONNumber(json.Number(literal))
			}
		})
	}
}
