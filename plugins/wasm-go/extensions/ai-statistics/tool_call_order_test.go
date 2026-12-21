// Copyright (c) 2024 Alibaba Group Holding Ltd.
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
	"fmt"
	"reflect"
	"testing"
)

func TestToolCallOrder(t *testing.T) {
	cases := []struct {
		name          string
		indexes, want []int
	}{
		{"empty", nil, nil},
		{"contiguous", []int{0, 1, 2}, []int{0, 1, 2}},
		{"contiguous_shuffled", []int{2, 0, 1}, []int{0, 1, 2}},
		{"contiguous_reverse", []int{2, 1, 0}, []int{0, 1, 2}},
		{"sparse", []int{10000000, 2, 0}, []int{0, 2, 10000000}},
		{"mixed_negative", []int{2, -1, 0}, []int{0, 2}},
		{"single_negative", []int{-1}, []int{}},
		{"negative_only", []int{-1, -2}, []int{}},
	}
	if getToolCallsFromBuffer(nil) != nil {
		t.Fatal("nil buffer changed")
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buffer := &StreamingToolCallsBuffer{ToolCalls: make(map[int]*ToolCall)}
			for _, index := range tc.indexes {
				buffer.ToolCalls[index] = &ToolCall{Index: index, ID: fmt.Sprintf("call-%d", index), Function: ToolCallFunction{Name: "weather", Arguments: `{"city":"Beijing"}`}}
			}
			var want []ToolCall
			if tc.want != nil {
				want = make([]ToolCall, 0, len(tc.want))
			}
			for _, index := range tc.want {
				want = append(want, ToolCall{Index: index, ID: fmt.Sprintf("call-%d", index), Function: ToolCallFunction{Name: "weather", Arguments: `{"city":"Beijing"}`}})
			}
			for attempt := 0; attempt < 20; attempt++ {
				if got := getToolCallsFromBuffer(buffer); !reflect.DeepEqual(got, want) {
					t.Fatalf("want %#v, got %#v", want, got)
				}
			}
		})
	}
}

var benchmarkToolCalls []ToolCall

func BenchmarkToolCallOrder(b *testing.B) {
	for _, tc := range []struct {
		name    string
		indexes []int
	}{
		{"single/index-0", []int{0}}, {"single/index-1", []int{1}},
		{"single/index-10000000", []int{10000000}},
		{"multi/indexes-0-1-2", []int{0, 1, 2}},
		{"multi/indexes-0-2-10000000", []int{0, 2, 10000000}},
	} {
		buffer := &StreamingToolCallsBuffer{ToolCalls: make(map[int]*ToolCall)}
		for _, index := range tc.indexes {
			buffer.ToolCalls[index] = &ToolCall{Index: index}
		}
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				benchmarkToolCalls = getToolCallsFromBuffer(buffer)
			}
		})
	}
}

func TestToolCallMaxIndex(t *testing.T) {
	index := int(^uint(0) >> 1)
	got := getToolCallsFromBuffer(&StreamingToolCallsBuffer{ToolCalls: map[int]*ToolCall{index: {Index: index}}})
	if len(got) != 1 || got[0].Index != index {
		t.Fatal(got)
	}
}
