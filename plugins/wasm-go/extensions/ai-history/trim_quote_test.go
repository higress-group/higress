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
	"testing"

	"github.com/stretchr/testify/require"
)

// 落盘的历史来自 gjson 的 Raw 字段，是带引号的 JSON 字面量。
// TrimQuote 必须把转义还原，否则写进历史的内容和模型原始输出不一致。
func TestTrimQuoteDecodesJSONStringLiteral(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "换行符不能被写成字面量反斜杠 n",
			raw:  `"line1\nline2"`,
			want: "line1\nline2",
		},
		{
			name: "代码块换行",
			raw:  "\"```go\\nfmt.Println(1)\\n```\"",
			want: "```go\nfmt.Println(1)\n```",
		},
		{
			name: "答案以转义引号结尾",
			raw:  `"他说：\"你好\""`,
			want: `他说："你好"`,
		},
		{
			name: "英文答案以引号结尾",
			raw:  `"The answer is \"42\""`,
			want: `The answer is "42"`,
		},
		{
			name: "制表符",
			raw:  `"a\tb"`,
			want: "a\tb",
		},
		{
			name: "反斜杠本身",
			raw:  `"C:\\tmp\\x"`,
			want: `C:\tmp\x`,
		},
		{
			name: "纯文本",
			raw:  `"plain"`,
			want: "plain",
		},
		{
			name: "空字符串",
			raw:  `""`,
			want: "",
		},
		{
			name: "非字符串字面量退回旧行为",
			raw:  `"quoted" tail`,
			want: `quoted" tail`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, TrimQuote(c.raw))
		})
	}
}
