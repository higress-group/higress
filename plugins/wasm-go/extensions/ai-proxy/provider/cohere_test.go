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

package provider

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCohereChatTurns(t *testing.T) {
	for _, tc := range []struct {
		name     string
		messages string
		want     string
	}{
		{
			name:     "single turn",
			messages: `[{"role":"user","content":"What is 3+3?"}]`,
			want:     `{"model":"command-r","message":"What is 3+3?"}`,
		},
		{
			name:     "no final user turn",
			messages: `[{"role":"user","content":"Hi"},{"role":"assistant","content":"Hello"}]`,
			want:     `{"model":"command-r","message":"Hi"}`,
		},
		{
			name:     "assistant after question with system prompt",
			messages: `[{"role":"system","content":"SYS"},{"role":"user","content":"Q"},{"role":"assistant","content":"A"}]`,
			want:     `{"model":"command-r","preamble":"SYS","message":"Q"}`,
		},
		{
			name:     "empty final question",
			messages: `[{"role":"user","content":"Q"},{"role":"user","content":""}]`,
			want:     `{"model":"command-r","message":"Q"}`,
		},
		{
			name: "image only after a text conversation",
			messages: `[
				{"role":"user","content":"Q1"},
				{"role":"assistant","content":"A1"},
				{"role":"user","content":"Q2"},
				{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://example.com/image"}}]}
			]`,
			want: `{"model":"command-r","message":"Q2","chat_history":[
				{"role":"USER","message":"Q1"},{"role":"CHATBOT","message":"A1"}
			]}`,
		},
		{
			name: "tool call without a result omits incomplete history",
			messages: `[
				{"role":"user","content":"Weather?"},
				{"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"weather","arguments":"{}"}}]},
				{"role":"user","content":"Never mind"}
			]`,
			want: `{"model":"command-r","message":"Never mind"}`,
		},
		{
			name: "tool result omits incomplete history",
			messages: `[
				{"role":"system","content":"SYS"},
				{"role":"user","content":"Weather?"},
				{"role":"tool","tool_call_id":"call_1","content":"sunny"},
				{"role":"user","content":"Thanks"}
			]`,
			want: `{"model":"command-r","preamble":"SYS","message":"Thanks"}`,
		},
		{
			name:     "system prompt",
			messages: `[{"role":"system","content":"Be concise."},{"role":"user","content":"What is 3+3?"}]`,
			want:     `{"model":"command-r","preamble":"Be concise.","message":"What is 3+3?"}`,
		},
		{
			name: "previous turns",
			messages: `[
				{"role":"user","content":"What is 2+2?"},
				{"role":"assistant","content":"4"},
				{"role":"user","content":"What is 3+3?"}
			]`,
			want: `{"model":"command-r","message":"What is 3+3?","chat_history":[
				{"role":"USER","message":"What is 2+2?"},
				{"role":"CHATBOT","message":"4"}
			]}`,
		},
		{
			name: "system instructions and history",
			messages: `[
				{"role":"system","content":"Be concise."},
				{"role":"system","content":"Use digits."},
				{"role":"user","content":"What is 2+2?"},
				{"role":"assistant","content":"4"},
				{"role":"system","content":"Now explain."},
				{"role":"user","content":"What is 3+3?"}
			]`,
			want: `{"model":"command-r","preamble":"Be concise.\n\nUse digits.\n\nNow explain.","message":"What is 3+3?","chat_history":[
				{"role":"USER","message":"What is 2+2?"},
				{"role":"CHATBOT","message":"4"}
			]}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &cohereProvider{}
			body := []byte(`{"model":"command-r","messages":` + tc.messages + `}`)
			out, err := provider.TransformRequestBody(newMockMultipartHttpContext(), ApiNameChatCompletion, body)
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(out))
		})
	}
}

func TestCohereRequiresUserText(t *testing.T) {
	for _, messages := range []string{
		`[{"role":"system","content":"SYS"}]`,
		`[{"role":"user","content":"  "}]`,
		`[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://example.com/image"}}]}]`,
	} {
		body := []byte(`{"model":"command-r","messages":` + messages + `}`)
		out, err := (&cohereProvider{}).TransformRequestBody(newMockMultipartHttpContext(), ApiNameChatCompletion, body)
		require.ErrorIs(t, err, errCohereMissingUserText, messages)
		require.Nil(t, out)
	}
}
