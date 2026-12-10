package main

import (
	"errors"
	"testing"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-cache/config"
	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-cache/vector"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	logs "github.com/higress-group/wasm-go/pkg/log"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/stretchr/testify/require"
)

// dispatchErrorCacheProvider makes Get fail synchronously without invoking the callback.
type dispatchErrorCacheProvider struct {
	getCalls int
}

func (p *dispatchErrorCacheProvider) GetProviderType() string { return "redis" }
func (p *dispatchErrorCacheProvider) Init(string, string, uint32) error {
	return nil
}
func (p *dispatchErrorCacheProvider) Get(string, wrapper.RedisResponseCallback) error {
	p.getCalls++
	return errors.New("redis get dispatch failed")
}
func (p *dispatchErrorCacheProvider) Set(string, string, wrapper.RedisResponseCallback) error {
	return nil
}
func (p *dispatchErrorCacheProvider) GetCacheKeyPrefix() string { return "higress-ai-cache:" }

type resumeTestContext struct {
	wrapper.HttpContext
	values map[string]interface{}
}

func newResumeTestContext() *resumeTestContext {
	return &resumeTestContext{values: map[string]interface{}{
		vector.ConsumerContextKey: "test-consumer",
	}}
}

func (c *resumeTestContext) GetContext(key string) interface{} { return c.values[key] }
func (c *resumeTestContext) SetContext(key string, value interface{}) {
	c.values[key] = value
}
func (c *resumeTestContext) DontReadResponseBody() {}

type resumeTestLog struct{ logs.Log }

func (*resumeTestLog) Debugf(string, ...interface{}) {}
func (*resumeTestLog) Infof(string, ...interface{})  {}
func (*resumeTestLog) Info(string)                   {}
func (*resumeTestLog) Warnf(string, ...interface{})  {}
func (*resumeTestLog) Errorf(string, ...interface{}) {}

// TestRedisSyncGetFailureResumesAfterHeaderStopIteration covers #5476:
// after HeaderStopIteration, a sync CheckCacheForKey/Get failure must ResumeHttpRequest
// or the request stays paused.
func TestRedisSyncGetFailureResumesAfterHeaderStopIteration(t *testing.T) {
	test.RunGoTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(basicRedisConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		// Pause the stream the same way production does before the body cache lookup.
		headerAction := host.CallOnHttpRequestHeaders([][2]string{
			{":authority", "example.com"},
			{":path", "/v1/chat/completions"},
			{":method", "POST"},
			{"content-type", "application/json"},
			{"x-mse-consumer", "test-consumer"},
		})
		require.Equal(t, types.HeaderStopIteration, headerAction)
		require.NotEqual(t, types.ActionContinue, host.GetHttpStreamAction(),
			"precondition: stream must still be paused after HeaderStopIteration")

		// Inject a sync-failing provider and invoke the body handler directly
		// (GetMatchConfig returns a value-receiver copy, so host.CallOnHttpRequestBody
		// cannot observe the injection — same pattern as cluster-key-rate-limit).
		provider := &dispatchErrorCacheProvider{}
		cfg := config.PluginConfig{
			CacheKeyStrategy: config.CACHE_KEY_STRATEGY_LAST_QUESTION,
			CacheKeyFrom:     "messages.@reverse.0.content",
		}
		cfg.SetCacheProvider(provider)

		body := []byte(`{"messages":[{"role":"user","content":"hello"}],"stream":false}`)
		bodyAction := onHttpRequestBody(newResumeTestContext(), cfg, body, &resumeTestLog{})

		require.Equal(t, 1, provider.getCalls)
		require.Equal(t, types.ActionContinue, bodyAction)
		require.Empty(t, host.GetRedisCalloutAttributes(),
			"sync Get failure must not leave a pending Redis callout")
		require.Equal(t, types.ActionContinue, host.GetHttpStreamAction(),
			"after HeaderStopIteration, sync Get failure must ResumeHttpRequest")
		require.Nil(t, host.GetLocalResponse())
		host.CompleteHttp()
	})
}
