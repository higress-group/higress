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
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

type jsonDedupeKey struct {
	kind gjson.Type
	// Keep normalized keys separate from raw fallback text, which can match
	// Go string escapes or the trailing commas used in composite keys.
	normalized bool
	text       string
}

func jsonDedupeComparisonKey(value gjson.Result) jsonDedupeKey {
	var normalized strings.Builder
	// The body is validated at entry. Check individual fragments defensively:
	// malformed numbers must use raw keys to avoid matching valid numbers.
	if json.Valid([]byte(value.Raw)) && writeJSONDedupeKey(&normalized, value) {
		return jsonDedupeKey{kind: value.Type, normalized: true, text: normalized.String()}
	}
	return jsonDedupeKey{kind: value.Type, text: value.Raw}
}

// writeJSONDedupeKey encodes decoded strings and normalized numbers without
// changing the raw fragments used for writeback.
func writeJSONDedupeKey(out *strings.Builder, value gjson.Result) bool {
	switch value.Type {
	case gjson.JSON:
		if value.IsArray() {
			out.WriteByte('[')
			if !writeJSONDedupeKeyForArray(out, value) {
				return false
			}
			out.WriteByte(']')
		} else if !writeJSONDedupeKeyForObject(out, value) {
			return false
		}
	case gjson.String:
		out.WriteString(strconv.Quote(value.Str))
	case gjson.Number:
		out.WriteString(normalizeJSONDedupeNumber(value.Raw))
	default:
		// The literals true, false and null identify their own types.
		out.WriteString(value.Raw)
	}
	return true
}

// writeJSONDedupeKeyForArray returns false if a nested object has duplicate
// member names, so the caller can fall back to comparing the original fragment.
func writeJSONDedupeKeyForArray(out *strings.Builder, value gjson.Result) bool {
	valid := true
	value.ForEach(func(_, element gjson.Result) bool {
		valid = writeJSONDedupeKey(out, element)
		out.WriteByte(',')
		return valid
	})
	return valid
}

// writeJSONDedupeKeyForObject returns false for duplicate member names at any
// depth, so the caller can fall back to comparing the original fragment.
func writeJSONDedupeKeyForObject(out *strings.Builder, value gjson.Result) bool {
	members := make(map[string]gjson.Result)
	var names []string
	duplicate := false
	value.ForEach(func(key, member gjson.Result) bool {
		// ForEach provides decoded member names and preserves duplicate entries.
		name := key.Str
		if _, duplicate = members[name]; duplicate {
			return false
		}
		names = append(names, name)
		members[name] = member
		return true
	})
	if duplicate {
		return false
	}

	// Sort only the comparison key. Writeback preserves the source member order.
	slices.Sort(names)
	out.WriteByte('{')
	for _, name := range names {
		out.WriteString(strconv.Quote(name))
		out.WriteByte(':')
		if !writeJSONDedupeKey(out, members[name]) {
			return false
		}
		out.WriteByte(',')
	}
	out.WriteByte('}')
	return true
}

// normalizeJSONDedupeNumber receives a validated JSON number. Nonzero values
// have a signed coefficient with no leading or trailing zeros and an exact
// decimal exponent. Two numbers share a key exactly when their values match.
// The result is only a comparison key. Writeback uses the original fragment.
func normalizeJSONDedupeNumber(raw string) string {
	sign := ""
	if raw[0] == '-' {
		sign, raw = "-", raw[1:]
	}

	var exponent big.Int
	if index := strings.IndexAny(raw, "eE"); index >= 0 {
		exponent.SetString(raw[index+1:], 10)
		raw = raw[:index]
	}
	integer, fraction, _ := strings.Cut(raw, ".")
	digits := strings.TrimLeft(integer+fraction, "0")
	if digits == "" {
		return "0"
	}
	coefficient := strings.TrimRight(digits, "0")
	adjustment := len(digits) - len(coefficient) - len(fraction)
	exponent.Add(&exponent, big.NewInt(int64(adjustment)))
	return sign + coefficient + "e" + exponent.String()
}

func retainUniqueJSON(values []gjson.Result) string {
	keys := make(map[jsonDedupeKey]struct{}, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		key := jsonDedupeComparisonKey(value)
		if _, exists := keys[key]; exists {
			continue
		}
		keys[key] = struct{}{}
		unique = append(unique, value.Raw)
	}
	if len(unique) == 1 {
		return unique[0]
	}
	return "[" + strings.Join(unique, ",") + "]"
}
