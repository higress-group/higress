package main

import (
	"encoding/json"
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIRerankForwarding(t *testing.T) {
	const rank = "/v1/rerank"
	const chat = "/v1/chat/completions"
	test.RunTest(t, func(t *testing.T) {
		for _, tc := range []struct{ name, endpoint, request, override, want string }{
			{"default", "", rank, "", rank},
			{"host", "https://example.org", rank, "", rank},
			{"root", "https://example.org/", rank, "", rank},
			{"prefix", "https://example.org/tenant/v1", rank, "", "/tenant/v1/rerank"},
			{"complete", "https://example.org/tenant/v1/rerank", rank, "", "/tenant/v1/rerank"},
			{"trailing slash", "https://example.org/tenant/v1/rerank/", rank, "", "/tenant/v1/rerank"},
			{"query", "https://example.org/tenant/v1/rerank?foo=bar", rank + "?trace=1", "", "/tenant/v1/rerank?foo=bar&trace=1"},
			{"host query", "https://example.org?foo=bar", rank, "", "/v1/rerank?foo=bar"},
			{"prefix query", "https://example.org/tenant/v1?foo=bar", rank, "", "/tenant/v1/rerank?foo=bar"},
			{"escaped prefix", "example.org/a%2Fb/v1", rank, "", "/a%2Fb/v1/rerank"},
			{"explicit", "https://example.org/tenant/v1", rank, "/explicit/rank", "/explicit/rank"},
			{"direct query", "https://example.org/v1/chat/completions?foo=bar", chat, "", "/v1/chat/completions?foo=bar"},
			{"root chat unchanged", "https://example.org", chat, "", "/chat/completions"},
			{"direct", "https://example.org/v1/chat/completions", rank, "", chat},
			{"complete is not a global override", "https://example.org/tenant/v1/rerank", chat, "", "/tenant/v1/rerank/chat/completions"},
			{"chat", "https://example.org/tenant/v1", chat, "", "/tenant/v1/chat/completions"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				p := map[string]any{"type": "openai", "protocol": "openai", "apiTokens": []string{"fixture"}, "openaiCustomUrl": tc.endpoint, "modelMapping": map[string]string{"rank": "mapped"}}
				if tc.override != "" {
					p["capabilities"] = map[string]string{"cohere/v1/rerank": tc.override}
				}
				cfg, err := json.Marshal(map[string]any{"provider": p})
				require.NoError(t, err)
				h, status := test.NewTestHost(cfg)
				require.Equal(t, types.OnPluginStartStatusOK, status)
				defer h.Reset()
				h.CallOnHttpRequestHeaders([][2]string{{":authority", "client.example.org"}, {":path", tc.request}, {":method", "POST"}, {"content-type", "application/json"}})
				body := []byte(`{"model":"rank","query":"fruit","documents":["pear"]}`)
				if tc.request == chat {
					body = []byte(`{"model":"rank","messages":[{"role":"user","content":"hi"}]}`)
				}
				h.CallOnHttpRequestBody(body)
				got, ok := test.GetHeaderValue(h.GetRequestHeaders(), ":path")
				require.True(t, ok)
				require.Equal(t, tc.want, got)
				if tc.endpoint != "" {
					host, found := test.GetHeaderValue(h.GetRequestHeaders(), ":authority")
					require.True(t, found)
					require.Equal(t, "example.org", host)
				}
				if tc.request == chat {
					require.Equal(t, "mapped", gjson.GetBytes(h.GetRequestBody(), "model").String())
				}
				if tc.request != chat {
					require.Equal(t, body, h.GetRequestBody())
				}
				h.CompleteHttp()
			})
		}
	})
}
