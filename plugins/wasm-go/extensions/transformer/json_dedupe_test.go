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
	"math/big"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestJSONDedupeNumberKeyMatchesExactValue(t *testing.T) {
	literals := []string{
		"0", "-0", "0.000", "-0.0e+12",
		"1", "1.0", "1E+00", "1.5", "1.50", "15e-1",
		"100", "1e2", "0.0100e3", "1e1", "0.001", "1e-3",
		"-10.0", "-1e1", "9007199254740992", "9007199254740993",
		"1e1000", "2e1000", "10e999", "1e-1000",
	}
	keys := make([]jsonDedupeKey, len(literals))
	exact := make([]*big.Rat, len(literals))
	for i, literal := range literals {
		exactValue, ok := new(big.Rat).SetString(literal)
		require.True(t, ok, literal)
		exact[i] = exactValue
		keys[i] = jsonDedupeComparisonKey(gjson.Parse(literal))
		require.True(t, keys[i].normalized, literal)
	}
	for i, a := range exact {
		for j, b := range exact {
			require.Equal(t, a.Cmp(b) == 0, keys[i] == keys[j], "%s vs %s", literals[i], literals[j])
		}
	}

	key := func(raw string) jsonDedupeKey { return jsonDedupeComparisonKey(gjson.Parse(raw)) }
	require.Equal(t, key("1e100000000000000000000"), key("10e99999999999999999999"))
	require.Equal(t, key("1e-100000000000000000000"), key("10e-100000000000000000001"))
	require.NotEqual(t, key("1e100000000000000000000"), key("2e100000000000000000000"))
}

func TestJSONDedupeInvalidNumberUsesRawKey(t *testing.T) {
	for _, raw := range []string{"1e", "1.2.3", "01", ".5"} {
		number := gjson.Result{Type: gjson.Number, Raw: raw}
		require.Equal(t, jsonDedupeKey{kind: gjson.Number, text: raw}, jsonDedupeComparisonKey(number))
	}
}
