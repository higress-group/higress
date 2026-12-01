package main

import (
	"testing"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-cache/cache"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func startStreamingCacheMiss(t *testing.T, question string) test.TestHost {
	t.Helper()
	host, status := test.NewTestHost(basicRedisConfig)
	require.Equal(t, types.OnPluginStartStatusOK, status)

	host.CallOnHttpRequestHeaders([][2]string{
		{":authority", "example.com"},
		{":path", "/api/chat"},
		{":method", "POST"},
		{"content-type", "application/json"},
		{"x-mse-consumer", "test-consumer"},
	})
	body := `{"messages":[{"role":"user","content":"` + question + `"}],"stream":true}`
	host.CallOnHttpRequestBody([]byte(body))
	host.CallOnRedisCall(0, test.CreateRedisRespNull())
	host.CallOnHttpResponseHeaders([][2]string{
		{":status", "200"},
		{"content-type", "text/event-stream"},
	})
	return host
}

func requireFinalSetContains(t *testing.T, host test.TestHost, question, wantValue string) {
	t.Helper()
	redisCalls := host.GetRedisCalloutAttributes()
	require.GreaterOrEqual(t, len(redisCalls), 1, "expected a Redis SET after stream EOS")
	setCall := redisCalls[len(redisCalls)-1]
	setQuery := string(setCall.Query)
	require.Contains(t, setQuery, cache.BuildCacheKey("higress-ai-cache:", "test-consumer", question),
		"SET should target the derived cache key, got %q", setQuery)
	require.Contains(t, setQuery, wantValue,
		"SET should contain accumulated answer, got %q", setQuery)
	host.CallOnRedisCall(0, test.CreateRedisRespString("OK"))
}

// TestStreamLastChunkWithoutDelimiterStillCaches covers #5478:
// a non-empty EOS chunk without trailing "\n\n" must still flush and SET.
func TestStreamLastChunkWithoutDelimiterStillCaches(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host := startStreamingCacheMiss(t, "hello")
		defer host.Reset()

		first := "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\n"
		require.Equal(t, types.ActionContinue, host.CallOnHttpStreamingResponseBody([]byte(first), false))

		last := "data: {\"choices\":[{\"delta\":{\"content\":\" World\"}}]}"
		require.Equal(t, types.ActionContinue, host.CallOnHttpStreamingResponseBody([]byte(last), true))

		requireFinalSetContains(t, host, "hello", "Hello World")
	})
}

// TestStreamEmptyEOSFlushesPendingPartialResidual: empty last callback still
// flushes PARTIAL_MESSAGE_CONTEXT_KEY left by a prior incomplete event.
func TestStreamEmptyEOSFlushesPendingPartialResidual(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host := startStreamingCacheMiss(t, "hello")
		defer host.Reset()

		first := "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\n"
		require.Equal(t, types.ActionContinue, host.CallOnHttpStreamingResponseBody([]byte(first), false))

		pending := "data: {\"choices\":[{\"delta\":{\"content\":\" World\"}}]}"
		require.Equal(t, types.ActionContinue, host.CallOnHttpStreamingResponseBody([]byte(pending), false))

		require.Equal(t, types.ActionContinue, host.CallOnHttpStreamingResponseBody(nil, true))
		requireFinalSetContains(t, host, "hello", "Hello World")
	})
}

// TestStreamTruncatedResidualFallsBackToAccumulatedContent: a non-SSE
// truncated last fragment must not wipe already-accumulated cache content.
func TestStreamTruncatedResidualFallsBackToAccumulatedContent(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host := startStreamingCacheMiss(t, "hello")
		defer host.Reset()

		first := "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\n"
		require.Equal(t, types.ActionContinue, host.CallOnHttpStreamingResponseBody([]byte(first), false))

		// Truncated mid-event fragment: no usable data: line for processSSEMessage.
		require.Equal(t, types.ActionContinue, host.CallOnHttpStreamingResponseBody([]byte("World"), true))
		requireFinalSetContains(t, host, "hello", "Hello")
	})
}

// TestStreamLastChunkToolCallsWithoutDelimiterSkipsCache: trailing tool_calls
// residual without "\n\n" must not be written as a normal assistant answer.
func TestStreamLastChunkToolCallsWithoutDelimiterSkipsCache(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host := startStreamingCacheMiss(t, "hello")
		defer host.Reset()

		first := "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\n"
		require.Equal(t, types.ActionContinue, host.CallOnHttpStreamingResponseBody([]byte(first), false))

		// Default CacheToolCallsFrom is choices.0.delta.content.tool_calls.
		toolCallsBody := `{"choices":[{"delta":{"content":{"tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{}"}}]}}}]}`
		require.True(t, gjson.Valid(toolCallsBody), "fixture must be valid JSON")
		last := "data: " + toolCallsBody
		require.Equal(t, types.ActionContinue, host.CallOnHttpStreamingResponseBody([]byte(last), true))

		require.Empty(t, host.GetRedisCalloutAttributes(),
			"tool_calls residual must not trigger a cache SET")
	})
}
