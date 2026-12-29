package test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var basicOpenCodeConfig = func() json.RawMessage {
	return LegacyProviderPluginJSON(map[string]interface{}{
		"type":      "opencode",
		"apiTokens": []string{"sk-opencode-test"},
		"modelMapping": map[string]string{
			"gpt-4o-mini": "deepseek-v4.1-flash",
		},
	})
}()

var invalidOpenCodeConfig = func() json.RawMessage {
	return LegacyProviderPluginJSON(map[string]interface{}{
		"type":      "opencode",
		"apiTokens": []string{},
	})
}()

var customOpenCodeConfig = func() json.RawMessage {
	return LegacyProviderPluginJSON(map[string]interface{}{
		"type":             "opencode",
		"apiTokens":        []string{"sk-opencode-test"},
		"opencodeDomain":   "opencode.internal",
		"opencodeBasePath": "/custom/openai/v1/",
	})
}()

// RunOpenCodeParseConfigTests exercises OpenCode plugin config loading.
func RunOpenCodeParseConfigTests(t *testing.T) {
	test.RunGoTest(t, func(t *testing.T) {
		t.Run("basic opencode config", func(t *testing.T) {
			host, status := test.NewTestHost(basicOpenCodeConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)
			config, err := host.GetMatchConfig()
			require.NoError(t, err)
			require.NotNil(t, config)
		})
		t.Run("invalid opencode config missing apiToken", func(t *testing.T) {
			host, status := test.NewTestHost(invalidOpenCodeConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusFailed, status)
		})
		t.Run("custom opencode domain and base path config", func(t *testing.T) {
			host, status := test.NewTestHost(customOpenCodeConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)
			config, err := host.GetMatchConfig()
			require.NoError(t, err)
			require.NotNil(t, config)
		})
	})
}

// RunOpenCodeOnHttpRequestHeadersTests exercises request header transforms for OpenCode.
func RunOpenCodeOnHttpRequestHeadersTests(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		endpoints := []struct {
			name        string
			method      string
			path        string
			expected    string
			endOfStream bool
			wantAction  types.Action
		}{
			{"chat completions", "POST", "/v1/chat/completions", "/inference/openai/v1/chat/completions", false, types.HeaderStopIteration},
			{"responses", "POST", "/v1/responses", "/inference/openai/v1/responses", false, types.HeaderStopIteration},
			{"embeddings", "POST", "/v1/embeddings", "/inference/openai/v1/embeddings", false, types.HeaderStopIteration},
			{"models bodyless GET", "GET", "/v1/models", "/inference/openai/v1/models", true, types.ActionContinue},
		}

		for _, endpoint := range endpoints {
			t.Run(endpoint.name, func(t *testing.T) {
				host, status := test.NewTestHost(basicOpenCodeConfig)
				defer host.Reset()
				require.Equal(t, types.OnPluginStartStatusOK, status)

				headers := [][2]string{
					{":authority", "example.com"},
					{":path", endpoint.path},
					{":method", endpoint.method},
					{"Authorization", "Bearer client-supplied-token"},
					{"x-opencode-session", "ses_test_session_123"},
				}
				if endpoint.method == "POST" {
					headers = append(headers, [2]string{"Content-Type", "application/json"})
				}
				action := host.CallOnHttpRequestHeaders(headers, test.WithEndOfStream(endpoint.endOfStream))
				require.Equal(t, endpoint.wantAction, action)

				requestHeaders := host.GetRequestHeaders()
				require.NotNil(t, requestHeaders)

				hostValue, ok := test.GetHeaderValue(requestHeaders, ":authority")
				require.True(t, ok)
				require.Equal(t, "opencode.ai", hostValue)

				pathValue, ok := test.GetHeaderValue(requestHeaders, ":path")
				require.True(t, ok)
				require.Equal(t, endpoint.expected, pathValue)
				assert.False(t, strings.Contains(pathValue, "/v1/v1"), "path must not duplicate /v1")

				authValue, ok := test.GetHeaderValue(requestHeaders, "Authorization")
				require.True(t, ok)
				require.Equal(t, "Bearer sk-opencode-test", authValue)

				sessionValue, ok := test.GetHeaderValue(requestHeaders, "x-opencode-session")
				require.True(t, ok, "x-opencode-session should be forwarded to OpenCode")
				require.Equal(t, "ses_test_session_123", sessionValue)
			})
		}

		requestCases := []struct {
			name        string
			method      string
			path        string
			expected    string
			endOfStream bool
			wantAction  types.Action
		}{
			{"models query string", "GET", "/v1/models?limit=10&after=abc", "/inference/openai/v1/models?limit=10&after=abc", true, types.ActionContinue},
			{"chat completions query string", "POST", "/v1/chat/completions?alt=sse", "/inference/openai/v1/chat/completions?alt=sse", false, types.HeaderStopIteration},
			{"full opencode responses path", "POST", "/inference/openai/v1/responses", "/inference/openai/v1/responses", false, types.HeaderStopIteration},
		}
		for _, requestCase := range requestCases {
			t.Run(requestCase.name, func(t *testing.T) {
				host, status := test.NewTestHost(basicOpenCodeConfig)
				defer host.Reset()
				require.Equal(t, types.OnPluginStartStatusOK, status)

				headers := [][2]string{
					{":authority", "example.com"},
					{":path", requestCase.path},
					{":method", requestCase.method},
				}
				if requestCase.method == "POST" {
					headers = append(headers, [2]string{"Content-Type", "application/json"})
				}
				action := host.CallOnHttpRequestHeaders(headers, test.WithEndOfStream(requestCase.endOfStream))
				require.Equal(t, requestCase.wantAction, action)

				pathValue, ok := test.GetHeaderValue(host.GetRequestHeaders(), ":path")
				require.True(t, ok)
				require.Equal(t, requestCase.expected, pathValue)
				assert.False(t, strings.Contains(pathValue, "/v1/v1"), "path must not duplicate /v1")
			})
		}

		t.Run("unsupported path rejected before upstream rewrite", func(t *testing.T) {
			host, status := test.NewTestHost(basicOpenCodeConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/v1/unknown/endpoint"},
				{":method", "GET"},
				{"Authorization", "Bearer client-supplied-token"},
			}, test.WithEndOfStream(true))
			require.Equal(t, types.ActionContinue, action)

			localResponse := host.GetLocalResponse()
			require.NotNil(t, localResponse)
			require.Equal(t, uint32(404), localResponse.StatusCode)
			require.Equal(t, "ai-proxy.opencode.unsupported_api", localResponse.StatusCodeDetail)
			require.Equal(t, "unsupported API path for opencode provider", string(localResponse.Data))

			requestHeaders := host.GetRequestHeaders()
			hostValue, ok := test.GetHeaderValue(requestHeaders, ":authority")
			require.True(t, ok)
			require.Equal(t, "example.com", hostValue)
			pathValue, ok := test.GetHeaderValue(requestHeaders, ":path")
			require.True(t, ok)
			require.Equal(t, "/v1/unknown/endpoint", pathValue)
			authValue, ok := test.GetHeaderValue(requestHeaders, "Authorization")
			require.True(t, ok)
			require.Equal(t, "Bearer client-supplied-token", authValue)
		})

		t.Run("unsupported API rejected before upstream rewrite", func(t *testing.T) {
			host, status := test.NewTestHost(basicOpenCodeConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/v1/images/generations"},
				{":method", "GET"},
				{"Authorization", "Bearer client-supplied-token"},
			}, test.WithEndOfStream(true))
			require.Equal(t, types.ActionContinue, action)

			localResponse := host.GetLocalResponse()
			require.NotNil(t, localResponse)
			require.Equal(t, uint32(404), localResponse.StatusCode)
			require.Equal(t, "ai-proxy.opencode.unsupported_api", localResponse.StatusCodeDetail)
			require.Equal(t, "unsupported API path for opencode provider", string(localResponse.Data))

			requestHeaders := host.GetRequestHeaders()
			hostValue, ok := test.GetHeaderValue(requestHeaders, ":authority")
			require.True(t, ok)
			require.Equal(t, "example.com", hostValue)
			authValue, ok := test.GetHeaderValue(requestHeaders, "Authorization")
			require.True(t, ok)
			require.Equal(t, "Bearer client-supplied-token", authValue)
		})

		t.Run("custom domain and base path", func(t *testing.T) {
			host, status := test.NewTestHost(customOpenCodeConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/v1/chat/completions"},
				{":method", "POST"},
				{"Content-Type", "application/json"},
			})
			require.Equal(t, types.HeaderStopIteration, action)

			requestHeaders := host.GetRequestHeaders()
			hostValue, ok := test.GetHeaderValue(requestHeaders, ":authority")
			require.True(t, ok)
			require.Equal(t, "opencode.internal", hostValue)

			pathValue, ok := test.GetHeaderValue(requestHeaders, ":path")
			require.True(t, ok)
			require.Equal(t, "/custom/openai/v1/chat/completions", pathValue)
		})
	})
}

// RunOpenCodeOnHttpRequestBodyTests exercises request body transforms for OpenCode.
func RunOpenCodeOnHttpRequestBodyTests(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		t.Run("chat completions model mapping", func(t *testing.T) {
			host, status := test.NewTestHost(basicOpenCodeConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/v1/chat/completions"},
				{":method", "POST"},
				{"Content-Type", "application/json"},
			})
			require.Equal(t, types.HeaderStopIteration, action)

			action = host.CallOnHttpRequestBody([]byte(`{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hi"}],"max_tokens":16}`))
			require.Equal(t, types.ActionContinue, action)

			transformedBody := host.GetRequestBody()
			require.NotNil(t, transformedBody)
			var bodyMap map[string]interface{}
			require.NoError(t, json.Unmarshal(transformedBody, &bodyMap))
			assert.Equal(t, "deepseek-v4.1-flash", bodyMap["model"])
			assert.Equal(t, float64(16), bodyMap["max_tokens"])
			assert.NotEmpty(t, bodyMap["messages"])
		})

		t.Run("chat completions streaming", func(t *testing.T) {
			host, status := test.NewTestHost(basicOpenCodeConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/v1/chat/completions"},
				{":method", "POST"},
				{"Content-Type", "application/json"},
			})
			require.Equal(t, types.HeaderStopIteration, action)

			action = host.CallOnHttpRequestBody([]byte(`{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hi"}],"stream":true}`))
			require.Equal(t, types.ActionContinue, action)

			acceptValue, ok := test.GetHeaderValue(host.GetRequestHeaders(), "Accept")
			require.True(t, ok)
			assert.Equal(t, "text/event-stream", acceptValue)
		})

		t.Run("responses model mapping", func(t *testing.T) {
			host, status := test.NewTestHost(basicOpenCodeConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/v1/responses"},
				{":method", "POST"},
				{"Content-Type", "application/json"},
			})
			require.Equal(t, types.HeaderStopIteration, action)

			action = host.CallOnHttpRequestBody([]byte(`{"model":"gpt-4o-mini","input":"hi","max_output_tokens":16}`))
			require.Equal(t, types.ActionContinue, action)

			transformedBody := host.GetRequestBody()
			require.NotNil(t, transformedBody)
			var bodyMap map[string]interface{}
			require.NoError(t, json.Unmarshal(transformedBody, &bodyMap))
			assert.Equal(t, "deepseek-v4.1-flash", bodyMap["model"])
		})

		t.Run("embeddings body", func(t *testing.T) {
			host, status := test.NewTestHost(basicOpenCodeConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/v1/embeddings"},
				{":method", "POST"},
				{"Content-Type", "application/json"},
			})
			require.Equal(t, types.HeaderStopIteration, action)

			action = host.CallOnHttpRequestBody([]byte(`{"model":"bge-m3","input":"hi"}`))
			require.Equal(t, types.ActionContinue, action)

			transformedBody := host.GetRequestBody()
			require.NotNil(t, transformedBody)
			var bodyMap map[string]interface{}
			require.NoError(t, json.Unmarshal(transformedBody, &bodyMap))
			assert.Equal(t, "bge-m3", bodyMap["model"])
		})
	})
}
