package main

import (
	"testing"

	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestRetryKeepsPreparedBody(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		for _, tc := range []struct{ name, fields, usage string }{
			{"stream", `"stream":true`, "true"},
			{"explicit", `"stream":true,"stream_options":{"include_usage":false}`, "false"},
			{"non-stream", `"stream":false`, ""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				h, _ := test.NewTestHost([]byte(`{"provider":{"type":"openai","protocol":"openai","apiTokens":["fixture-a","fixture-b"],"retryOnFailure":{"enabled":true,"maxRetries":1,"retryOnStatus":["429"]}}}`))
				defer h.Reset()
				h.CallOnHttpRequestHeaders([][2]string{{":authority", "example.org"}, {":path", "/v1/chat/completions"}, {":method", "POST"}, {"content-type", "application/json"}})
				h.CallOnHttpRequestBody([]byte(`{"model":"rank","messages":[{"role":"user","content":"hi"}],` + tc.fields + "}"))
				first := string(h.GetRequestBody())
				require.Equal(t, tc.usage, gjson.Get(first, "stream_options.include_usage").Raw)
				h.SetProperty([]string{"response", "code_details"}, []byte("via_upstream"))
				h.CallOnHttpResponseHeaders([][2]string{{":status", "429"}, {"content-type", "application/json"}})
				calls := h.GetHttpCalloutAttributes()
				require.Len(t, calls, 1)
				require.JSONEq(t, first, string(calls[0].Body))
				h.CallOnHttpCall([][2]string{{":status", "200"}, {"content-type", "application/json"}}, []byte(`{"id":"ok","choices":[]}`))
				h.CompleteHttp()
			})
		}
	})
}
