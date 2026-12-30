package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-proxy/config"
	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-proxy/provider"
	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-proxy/test"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	wasmtest "github.com/higress-group/wasm-go/pkg/test"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type streamBodyStub struct {
	out []byte
	err error
}

func (s *streamBodyStub) GetProviderType() string { return "stream-body-stub" }

func (s *streamBodyStub) OnStreamingResponseBody(ctx wrapper.HttpContext, name provider.ApiName, chunk []byte, isLastChunk bool) ([]byte, error) {
	_ = ctx
	_ = name
	_ = chunk
	_ = isLastChunk
	return s.out, s.err
}

type streamEventStub struct {
	eventsOut []provider.StreamEvent
	err       error
}

func (s *streamEventStub) GetProviderType() string { return "stream-event-stub" }

func (s *streamEventStub) OnStreamingEvent(ctx wrapper.HttpContext, name provider.ApiName, event provider.StreamEvent) ([]provider.StreamEvent, error) {
	_ = ctx
	_ = name
	_ = event
	return s.eventsOut, s.err
}

func pluginConfigWithStubProvider(t *testing.T, p provider.Provider) config.PluginConfig {
	t.Helper()
	var c config.PluginConfig
	c.FromJson(gjson.Parse(`{"provider":{"type":"generic","genericHost":"http://127.0.0.1:9","apiTokens":["tok"]}}`))
	require.NoError(t, c.Validate())
	require.NoError(t, c.Complete())
	c.SetActiveProviderForTest(p)
	return c
}

func TestOnStreamingResponseBody_matrix(t *testing.T) {
	wasmtest.RunGoTest(t, func(t *testing.T) {
		bootstrap, st := wasmtest.NewTestHost(json.RawMessage(`{"provider":{"type":"generic","genericHost":"http://127.0.0.1:1","apiTokens":["bootstrap"]}}`))
		require.Equal(t, types.OnPluginStartStatusOK, st)
		defer bootstrap.Reset()

		t.Run("nil_provider_returns_chunk", func(t *testing.T) {
			var c config.PluginConfig
			c.FromJson(gjson.Parse(`{"providers":[{"id":"x","type":"generic","genericHost":"http://127.0.0.1:9","apiTokens":["t"]}]}`))
			require.NoError(t, c.Validate())
			require.NoError(t, c.Complete())
			ctx := test.NewMockHttpContext()
			in := []byte("keep")
			out := OnStreamingResponseBodyForTest(ctx, c, in, false)
			require.Equal(t, in, out)
		})

		t.Run("streaming_body_handler_err_returns_original_chunk", func(t *testing.T) {
			stub := &streamBodyStub{out: []byte("x"), err: errors.New("handler failed")}
			pc := pluginConfigWithStubProvider(t, stub)
			ctx := test.NewMockHttpContext()
			ctx.SetContext(provider.CtxKeyApiName, provider.ApiNameChatCompletion)
			in := []byte("original")
			out := OnStreamingResponseBodyForTest(ctx, pc, in, false)
			require.Equal(t, in, out)
		})

		t.Run("streaming_body_handler_nil_modified_returns_original_chunk", func(t *testing.T) {
			stub := &streamBodyStub{out: nil, err: nil}
			pc := pluginConfigWithStubProvider(t, stub)
			ctx := test.NewMockHttpContext()
			ctx.SetContext(provider.CtxKeyApiName, provider.ApiNameChatCompletion)
			in := []byte("original")
			out := OnStreamingResponseBodyForTest(ctx, pc, in, false)
			require.Equal(t, in, out)
		})

		t.Run("streaming_body_handler_ok_returns_modified", func(t *testing.T) {
			stub := &streamBodyStub{out: []byte("modified"), err: nil}
			pc := pluginConfigWithStubProvider(t, stub)
			ctx := test.NewMockHttpContext()
			ctx.SetContext(provider.CtxKeyApiName, provider.ApiNameChatCompletion)
			in := []byte("in")
			out := OnStreamingResponseBodyForTest(ctx, pc, in, false)
			require.Equal(t, "modified", string(out))
		})

		t.Run("streaming_event_handler_zero_events_returns_empty", func(t *testing.T) {
			stub := &streamEventStub{}
			pc := pluginConfigWithStubProvider(t, stub)
			ctx := test.NewMockHttpContext()
			ctx.SetContext(provider.CtxKeyApiName, provider.ApiNameChatCompletion)
			out := OnStreamingResponseBodyForTest(ctx, pc, []byte("incomplete"), false)
			require.Equal(t, []byte(""), out)
		})

		t.Run("streaming_event_handler_on_event_err_returns_chunk", func(t *testing.T) {
			stub := &streamEventStub{err: errors.New("event failed")}
			pc := pluginConfigWithStubProvider(t, stub)
			ctx := test.NewMockHttpContext()
			ctx.SetContext(provider.CtxKeyApiName, provider.ApiNameChatCompletion)
			chunk := []byte("data: {\"x\":1}\n\n")
			out := OnStreamingResponseBodyForTest(ctx, pc, chunk, false)
			require.Equal(t, chunk, out)
		})

		t.Run("no_handler_no_flags_returns_chunk", func(t *testing.T) {
			var c config.PluginConfig
			c.FromJson(gjson.Parse(`{"provider":{"type":"generic","genericHost":"http://127.0.0.1:9","apiTokens":["t"]}}`))
			require.NoError(t, c.Validate())
			require.NoError(t, c.Complete())
			ctx := test.NewMockHttpContext()
			ctx.SetContext(provider.CtxKeyApiName, provider.ApiNameChatCompletion)
			in := []byte("passthrough")
			out := OnStreamingResponseBodyForTest(ctx, c, in, false)
			require.Equal(t, in, out)
		})
	})
}

func TestQwenNativeStreamEnd(t *testing.T) {
	wasmtest.RunGoTest(t, func(t *testing.T) {
		cfg := json.RawMessage(`{"provider":{"type":"qwen","apiTokens":["test"],"qwenEnableCompatible":false}}`)
		host, st := wasmtest.NewTestHost(cfg)
		require.Equal(t, types.OnPluginStartStatusOK, st)
		defer host.Reset()
		var pc config.PluginConfig
		pc.FromJson(gjson.ParseBytes(cfg))
		require.NoError(t, pc.Validate())
		require.NoError(t, pc.Complete())
		for _, reason := range []string{"stop", "length", "tool_calls"} {
			ctx := test.NewMockHttpContext()
			ctx.SetContext(provider.CtxKeyApiName, provider.ApiNameChatCompletion)
			prefix := "event:result\ndata:" + `{"output":{"choices":[{"message":{"role":"assistant","content":"hi"},"finish_reason":"`
			more := prefix + `null"}]}}` + "\n\n"
			require.NotContains(t, string(OnStreamingResponseBodyForTest(ctx, pc, []byte(more), false)), "[DONE]")
			end := prefix + reason + `"}]},"usage":{"input_tokens":2,"output_tokens":1,"total_tokens":3}}` + "\n\n"
			out := string(OnStreamingResponseBodyForTest(ctx, pc, []byte(end[:25]), false))
			out += string(OnStreamingResponseBodyForTest(ctx, pc, []byte(end[25:]), false))
			require.Contains(t, out, `"finish_reason":"`+reason+`"`)
			require.Contains(t, out, `"total_tokens":3`)
			require.True(t, strings.HasSuffix(out, "data: [DONE]\n\n"), out)
			require.Empty(t, OnStreamingResponseBodyForTest(ctx, pc, []byte("data: [DONE]\n\n"), true))
		}
		ctx := test.NewMockHttpContext()
		ctx.SetContext(provider.CtxKeyApiName, provider.ApiNameChatCompletion)
		partial := "data: " + `{"output":{"choices":[{"message":{"content":"a"},"finish_reason":"null"}]},"usage":{"total_tokens":1}}` + "\n\n"
		require.NotContains(t, string(OnStreamingResponseBodyForTest(ctx, pc, []byte(partial), false)), "[DONE]")
		end := "data: " + `{"output":{"choices":[{"message":{"content":"a"},"finish_reason":"stop"}]}}` + "\n\n"
		out := string(OnStreamingResponseBodyForTest(ctx, pc, []byte(end+end+"data: [DONE]\n\n"), false))
		require.Equal(t, 1, strings.Count(out, "[DONE]"))
		require.Empty(t, OnStreamingResponseBodyForTest(ctx, pc, []byte(partial), true))
		var compatible config.PluginConfig
		compatible.FromJson(gjson.Parse(strings.Replace(string(cfg), "false", "true", 1)))
		require.NoError(t, compatible.Validate())
		require.NoError(t, compatible.Complete())
		ctx = test.NewMockHttpContext()
		ctx.SetContext(provider.CtxKeyApiName, provider.ApiNameChatCompletion)
		require.NotContains(t, string(OnStreamingResponseBodyForTest(ctx, compatible, []byte(end), false)), "[DONE]")
		require.Equal(t, "data: [DONE]\n\n", string(OnStreamingResponseBodyForTest(ctx, compatible, []byte("data: [DONE]\n\n"), true)))
	})
}
