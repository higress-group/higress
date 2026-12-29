// Copyright (c) 2024 Alibaba Group Holding Ltd.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/iface"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// 测试配置：基本Redis配置
var basicRedisConfig = func() json.RawMessage {
	data, _ := json.Marshal(map[string]interface{}{
		"redis": map[string]interface{}{
			"serviceName": "redis.static",
			"servicePort": 6379,
			"timeout":     1000,
			"database":    0,
		},
		"questionFrom": map[string]interface{}{
			"requestBody": "messages.@reverse.0.content",
		},
		"answerValueFrom": map[string]interface{}{
			"responseBody": "choices.0.message.content",
		},
		"answerStreamValueFrom": map[string]interface{}{
			"responseBody": "choices.0.delta.content",
		},
		"cacheKeyPrefix": "higress-ai-history:",
		"identityHeader": "Authorization",
		"fillHistoryCnt": 3,
		"cacheTTL":       3600,
	})
	return data
}()

// 测试配置：最小Redis配置（使用默认值）
var minimalRedisConfig = func() json.RawMessage {
	data, _ := json.Marshal(map[string]interface{}{
		"redis": map[string]interface{}{
			"serviceName": "redis.static",
		},
		"questionFrom": map[string]interface{}{
			"requestBody": "messages.@reverse.0.content",
		},
		"answerValueFrom": map[string]interface{}{
			"responseBody": "choices.0.message.content",
		},
		"answerStreamValueFrom": map[string]interface{}{
			"responseBody": "choices.0.delta.content",
		},
	})
	return data
}()

// 测试配置：自定义Redis配置
var customRedisConfig = func() json.RawMessage {
	data, _ := json.Marshal(map[string]interface{}{
		"redis": map[string]interface{}{
			"serviceName": "custom-redis.dns",
			"servicePort": 6380,
			"username":    "admin",
			"password":    "password123",
			"timeout":     2000,
			"database":    1,
		},
		"questionFrom": map[string]interface{}{
			"requestBody": "query.text",
		},
		"answerValueFrom": map[string]interface{}{
			"responseBody": "response.content",
		},
		"answerStreamValueFrom": map[string]interface{}{
			"responseBody": "response.delta.content",
		},
		"cacheKeyPrefix": "custom-history:",
		"identityHeader": "X-User-ID",
		"fillHistoryCnt": 5,
		"cacheTTL":       7200,
	})
	return data
}()

// 测试配置：带认证的Redis配置
var authRedisConfig = func() json.RawMessage {
	data, _ := json.Marshal(map[string]interface{}{
		"redis": map[string]interface{}{
			"serviceName": "auth-redis.static",
			"servicePort": 6379,
			"username":    "user",
			"password":    "pass",
			"timeout":     1500,
			"database":    2,
		},
		"questionFrom": map[string]interface{}{
			"requestBody": "messages.@reverse.0.content",
		},
		"answerValueFrom": map[string]interface{}{
			"responseBody": "choices.0.message.content",
		},
		"answerStreamValueFrom": map[string]interface{}{
			"responseBody": "choices.0.delta.content",
		},
		"cacheKeyPrefix": "auth-history:",
		"identityHeader": "X-Auth-Token",
		"fillHistoryCnt": 4,
		"cacheTTL":       1800,
	})
	return data
}()

// fakeLog 记录 Errorf 调用，用于断言错误被记录（而非静默吞掉）。
type fakeLog struct {
	errors []string
}

func (l *fakeLog) Trace(msg string)                     {}
func (l *fakeLog) Tracef(format string, args ...any)    {}
func (l *fakeLog) Debug(msg string)                     {}
func (l *fakeLog) Debugf(format string, args ...any)    {}
func (l *fakeLog) Info(msg string)                      {}
func (l *fakeLog) Infof(format string, args ...any)     {}
func (l *fakeLog) Warn(msg string)                      {}
func (l *fakeLog) Warnf(format string, args ...any)     {}
func (l *fakeLog) Error(msg string)                     { l.errors = append(l.errors, msg) }
func (l *fakeLog) Critical(msg string)                  {}
func (l *fakeLog) Criticalf(format string, args ...any) {}
func (l *fakeLog) Errorf(format string, args ...any) {
	l.errors = append(l.errors, fmt.Sprintf(format, args...))
}
func (l *fakeLog) ResetID(pluginID string) {}

// fakeHttpContext 只实现 saveChatHistory / processSSEMessage 需要的 context 方法，
// 用于直接验证类型异常分支。
type fakeHttpContext struct {
	values map[string]interface{}
}

func newFakeHttpContext() *fakeHttpContext {
	return &fakeHttpContext{values: map[string]interface{}{}}
}

func (c *fakeHttpContext) SetContext(key string, value interface{})          { c.values[key] = value }
func (c *fakeHttpContext) GetContext(key string) interface{}                 { return c.values[key] }
func (c *fakeHttpContext) GetStringContext(key, defaultValue string) string {
	if v, ok := c.values[key].(string); ok {
		return v
	}
	return defaultValue
}

// recordingRedisClient records Set calls for end-of-stream history persistence tests.
type recordingRedisClient struct {
	wrapper.RedisClient
	sets []struct {
		key   string
		value string
	}
}

func (c *recordingRedisClient) Set(key string, value interface{}, callback wrapper.RedisResponseCallback) error {
	c.sets = append(c.sets, struct {
		key   string
		value string
	}{key: key, value: fmt.Sprint(value)})
	return nil
}

func (c *recordingRedisClient) Expire(string, int, wrapper.RedisResponseCallback) error { return nil }

func newStreamHistoryTestConfig(redisClient *recordingRedisClient) PluginConfig {
	return PluginConfig{
		CacheKeyPrefix:        DefaultCacheKeyPrefix,
		FillHistoryCnt:        3,
		AnswerStreamValueFrom: KVExtractor{ResponseBody: "choices.0.delta.content"},
		AnswerValueFrom:       KVExtractor{ResponseBody: "choices.0.message.content"},
		redisClient:           redisClient,
	}
}

func newStreamHistoryTestContext(answer string) *fakeHttpContext {
	ctx := newFakeHttpContext()
	ctx.SetContext(QuestionContextKey, "测试流式问题")
	ctx.SetContext(StreamContextKey, struct{}{})
	ctx.SetContext(IdentityKey, "Bearer user123")
	if answer != "" {
		ctx.SetContext(AnswerContentContextKey, answer)
	}
	return ctx
}

func TestStreamLastChunkWithoutDelimiterStillSavesHistory(t *testing.T) {
	fLog := &fakeLog{}
	ctx := newStreamHistoryTestContext("Hello")
	redisClient := &recordingRedisClient{}
	config := newStreamHistoryTestConfig(redisClient)

	// 1. Valid delta without trailing "\n\n" -> SET "Hello World".
	chunk := []byte(`data: {"choices":[{"delta":{"content":" World"}}]}`)
	out := onHttpStreamResponseBody(ctx, config, chunk, true, fLog)
	require.Equal(t, chunk, out, "persistence-only fix must return the original chunk bytes")
	require.Len(t, redisClient.sets, 1, "end-of-stream without SSE delimiter must still persist chat history")
	require.Contains(t, redisClient.sets[0].value, `"content":"Hello World"`)
	require.Contains(t, redisClient.sets[0].value, `"content":"测试流式问题"`)
}

func TestStreamLastChunkInvalidResidualPreservesAccumulatedAnswer(t *testing.T) {
	fLog := &fakeLog{}
	ctx := newStreamHistoryTestContext("Hello")
	redisClient := &recordingRedisClient{}
	config := newStreamHistoryTestConfig(redisClient)

	// 2. Non-content / invalid EOS tail -> preserve "Hello", do not append garbage.
	chunk := []byte(`data: [DONE]`)
	out := onHttpStreamResponseBody(ctx, config, chunk, true, fLog)
	require.Equal(t, chunk, out)
	require.Len(t, redisClient.sets, 1)
	require.Contains(t, redisClient.sets[0].value, `"content":"Hello"`)
	require.NotContains(t, redisClient.sets[0].value, "DONE")
}

func TestStreamLastChunkToolCallsWithoutDelimiterSkipsHistory(t *testing.T) {
	fLog := &fakeLog{}
	ctx := newStreamHistoryTestContext("Hello")
	redisClient := &recordingRedisClient{}
	config := newStreamHistoryTestConfig(redisClient)

	// 3. EOS residual sets ToolCallsContextKey after entry guard -> must not SET.
	// Fixture must be valid OpenAI SSE JSON (no extra closing brace).
	payload := `{"choices":[{"delta":{"tool_calls":[{"id":"call_1","type":"function"}]}}]}`
	require.True(t, gjson.Valid(payload), "tool_calls fixture must be valid JSON")
	chunk := []byte("data: " + payload)
	out := onHttpStreamResponseBody(ctx, config, chunk, true, fLog)
	require.Equal(t, chunk, out)
	require.Empty(t, redisClient.sets, "tool_calls residual must not persist chat history")
	require.NotNil(t, ctx.GetContext(ToolCallsContextKey))
}

func TestStreamLastChunkWithDelimiterStillSavesHistory(t *testing.T) {
	fLog := &fakeLog{}
	ctx := newStreamHistoryTestContext("Hello")
	redisClient := &recordingRedisClient{}
	config := newStreamHistoryTestConfig(redisClient)

	// 4. Existing terminated final event ("\n\n") remains a save path.
	chunk := []byte("data: {\"choices\":[{\"delta\":{\"content\":\" World\"}}]}\n\n")
	out := onHttpStreamResponseBody(ctx, config, chunk, true, fLog)
	require.Equal(t, chunk, out)
	require.Len(t, redisClient.sets, 1)
	require.Contains(t, redisClient.sets[0].value, `"content":"Hello World"`)
}

func TestStreamEmptyLastChunkUsesAccumulatedAnswer(t *testing.T) {
	fLog := &fakeLog{}
	ctx := newStreamHistoryTestContext("Hello")
	redisClient := &recordingRedisClient{}
	config := newStreamHistoryTestConfig(redisClient)

	// 5. Empty EOS chunk continues to use the accumulated-answer path.
	chunk := []byte{}
	out := onHttpStreamResponseBody(ctx, config, chunk, true, fLog)
	require.Equal(t, chunk, out)
	require.Len(t, redisClient.sets, 1)
	require.Contains(t, redisClient.sets[0].value, `"content":"Hello"`)
}

func TestStreamEmptyEOSFlushesPendingPartialResidual(t *testing.T) {
	fLog := &fakeLog{}
	ctx := newStreamHistoryTestContext("")
	redisClient := &recordingRedisClient{}
	config := newStreamHistoryTestConfig(redisClient)

	// Non-last: complete Hello event + unterminated World residual.
	first := []byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\" World\"}}]}")
	out1 := onHttpStreamResponseBody(ctx, config, first, false, fLog)
	require.Equal(t, first, out1)
	require.Equal(t, "Hello", ctx.GetContext(AnswerContentContextKey))
	partial, ok := ctx.GetContext(PartialMessageContextKey).([]byte)
	require.True(t, ok)
	require.Contains(t, string(partial), "World")
	require.Empty(t, redisClient.sets)

	// Empty EOS must flush the pending residual, then persist Hello World.
	empty := []byte{}
	out2 := onHttpStreamResponseBody(ctx, config, empty, true, fLog)
	require.Equal(t, empty, out2)
	require.Len(t, redisClient.sets, 1)
	require.Contains(t, redisClient.sets[0].value, `"content":"Hello World"`)
	require.Nil(t, ctx.GetContext(PartialMessageContextKey))
}

func TestStreamContentKeepsJSONEscapesInHistory(t *testing.T) {
	fLog := &fakeLog{}
	ctx := newStreamHistoryTestContext("")
	redisClient := &recordingRedisClient{}
	config := newStreamHistoryTestConfig(redisClient)

	// TrimQuote(...Raw) keeps escapes; String() would decode them.
	payload := `{"choices":[{"delta":{"content":"say \"hi\"\nnext"}}]}`
	require.True(t, gjson.Valid(payload))
	expected := TrimQuote(gjson.Get(payload, "choices.0.delta.content").Raw)
	require.Equal(t, `say \"hi\"\nnext`, expected)

	chunk := []byte("data: " + payload)
	out := onHttpStreamResponseBody(ctx, config, chunk, true, fLog)
	require.Equal(t, chunk, out)
	require.Equal(t, expected, ctx.GetContext(AnswerContentContextKey))
	require.Len(t, redisClient.sets, 1)

	var chat []ChatHistory
	require.NoError(t, json.Unmarshal([]byte(redisClient.sets[0].value), &chat))
	require.Len(t, chat, 2)
	require.Equal(t, expected, chat[1].Content)
}
func (c *fakeHttpContext) GetBoolContext(key string, defaultValue bool) bool { return defaultValue }
func (c *fakeHttpContext) GetByteSliceContext(key string, d []byte) []byte   { return d }
func (c *fakeHttpContext) GetUserAttribute(key string) interface{}           { return nil }
func (c *fakeHttpContext) SetUserAttribute(key string, value interface{})    {}
func (c *fakeHttpContext) SetUserAttributeMap(kvmap map[string]interface{})  {}
func (c *fakeHttpContext) GetUserAttributeMap() map[string]interface{}       { return nil }
func (c *fakeHttpContext) WriteUserAttributeToLog() error                    { return nil }
func (c *fakeHttpContext) WriteUserAttributeToLogWithKey(key string) error   { return nil }
func (c *fakeHttpContext) WriteUserAttributeToTrace() error                  { return nil }
func (c *fakeHttpContext) RequireRequestBody()                               {}
func (c *fakeHttpContext) DontReadRequestBody()                              {}
func (c *fakeHttpContext) DontReadResponseBody()                             {}
func (c *fakeHttpContext) BufferRequestBody()                                {}
func (c *fakeHttpContext) BufferResponseBody()                               {}
func (c *fakeHttpContext) NeedPauseStreamingResponse()                       {}
func (c *fakeHttpContext) PushBuffer(buffer []byte)                          {}
func (c *fakeHttpContext) PopBuffer() []byte                                 { return nil }
func (c *fakeHttpContext) BufferQueueSize() int                              { return 0 }
func (c *fakeHttpContext) DisableReroute()                                   {}
func (c *fakeHttpContext) SetRequestBodyBufferLimit(byteSize uint32)         {}
func (c *fakeHttpContext) SetResponseBodyBufferLimit(byteSize uint32)        {}
func (c *fakeHttpContext) RouteCall(method, url string, headers [][2]string, body []byte, callback iface.RouteResponseCallback) error {
	return nil
}
func (c *fakeHttpContext) GetExecutionPhase() iface.HTTPExecutionPhase { return iface.DecodeHeader }
func (c *fakeHttpContext) HasRequestBody() bool                        { return false }
func (c *fakeHttpContext) HasResponseBody() bool                       { return false }
func (c *fakeHttpContext) IsWebsocket() bool                           { return false }
func (c *fakeHttpContext) IsBinaryRequestBody() bool                   { return false }
func (c *fakeHttpContext) IsBinaryResponseBody() bool                  { return false }
func (c *fakeHttpContext) Scheme() string                              { return "" }
func (c *fakeHttpContext) Host() string                                { return "" }
func (c *fakeHttpContext) Path() string                                { return "" }
func (c *fakeHttpContext) Method() string                              { return "" }

// TestSaveChatHistoryTypeMismatchLogsError 回归测试：questionI 类型异常时不再 panic，
// 且必须记录错误日志（review 要求：不允许静默吞掉错误）。
func TestSaveChatHistoryTypeMismatchLogsError(t *testing.T) {
	fLog := &fakeLog{}
	ctx := newFakeHttpContext()
	config := PluginConfig{FillHistoryCnt: 3}

	// 修复前这里会因 questionI.(string) 断言失败直接 panic。
	require.NotPanics(t, func() {
		saveChatHistory(ctx, config, 12345, "answer", fLog)
	})
	require.Len(t, fLog.errors, 1, "type mismatch must be logged, not silently swallowed")
	require.Contains(t, fLog.errors[0], "unexpected type")
	require.Contains(t, fLog.errors[0], "int")
}

// TestProcessSSEMessageTypeMismatchResetsContent 回归测试：上下文中 answer content
// 类型异常时不再 panic，重置内容并记录错误日志。
func TestProcessSSEMessageTypeMismatchResetsContent(t *testing.T) {
	fLog := &fakeLog{}
	ctx := newFakeHttpContext()
	config := PluginConfig{
		AnswerStreamValueFrom: KVExtractor{ResponseBody: "choices.0.delta.content"},
	}
	// 故意写入非 string 类型
	ctx.SetContext(AnswerContentContextKey, []byte("not-a-string"))

	// 修复前这里会因 tempContentI.(string) 断言失败直接 panic。
	require.NotPanics(t, func() {
		content := processSSEMessage(ctx, config,
			"data: {\"choices\":[{\"delta\":{\"content\":\" World\"}}]}", fLog)
		require.Equal(t, " World", content, "type mismatch must reset (not skip) the content")
	})
	require.NotEmpty(t, fLog.errors, "type mismatch must be logged, not silently swallowed")
	require.Contains(t, fLog.errors[0], "unexpected type")
}

func TestDistinctChat(t *testing.T) {
	type args struct {
		chat        []ChatHistory
		currMessage []ChatHistory
	}
	firstChat := []ChatHistory{{Role: "user", Content: "userInput1"}, {Role: "assistant", Content: "assistantOutput1"}}
	sendUser := []ChatHistory{{Role: "user", Content: "userInput2"}}
	tests := []struct {
		name string
		args args
		want []ChatHistory
	}{
		{name: "填充历史", args: args{
			chat:        append([]ChatHistory{}, firstChat...),
			currMessage: append([]ChatHistory{}, sendUser...)},
			want: append(append([]ChatHistory{}, firstChat...), sendUser...)},
		{name: "无需填充", args: args{
			chat:        append([]ChatHistory{}, firstChat...),
			currMessage: append(append([]ChatHistory{}, firstChat...), sendUser...)},
			want: append(append([]ChatHistory{}, firstChat...), sendUser...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fillHistory(tt.args.chat, tt.args.currMessage, 3); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("fillHistory() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseConfig(t *testing.T) {
	test.RunGoTest(t, func(t *testing.T) {
		// 测试基本Redis配置解析
		t.Run("basic redis config", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			config, err := host.GetMatchConfig()
			require.NoError(t, err)
			require.NotNil(t, config)

			// 类型断言
			pluginConfig, ok := config.(*PluginConfig)
			require.True(t, ok, "config should be *PluginConfig")

			// 验证Redis配置字段
			require.Equal(t, "redis.static", pluginConfig.RedisInfo.ServiceName)
			require.Equal(t, 6379, pluginConfig.RedisInfo.ServicePort)
			require.Equal(t, 1000, pluginConfig.RedisInfo.Timeout)
			require.Equal(t, 0, pluginConfig.RedisInfo.Database)
			require.Equal(t, "", pluginConfig.RedisInfo.Username)
			require.Equal(t, "", pluginConfig.RedisInfo.Password)

			// 验证问题提取配置
			require.Equal(t, "messages.@reverse.0.content", pluginConfig.QuestionFrom.RequestBody)
			require.Equal(t, "", pluginConfig.QuestionFrom.ResponseBody)

			// 验证答案提取配置
			require.Equal(t, "", pluginConfig.AnswerValueFrom.RequestBody)
			require.Equal(t, "choices.0.message.content", pluginConfig.AnswerValueFrom.ResponseBody)

			// 验证流式答案提取配置
			require.Equal(t, "", pluginConfig.AnswerStreamValueFrom.RequestBody)
			require.Equal(t, "choices.0.delta.content", pluginConfig.AnswerStreamValueFrom.ResponseBody)

			// 验证其他配置字段
			require.Equal(t, "higress-ai-history:", pluginConfig.CacheKeyPrefix)
			require.Equal(t, "Authorization", pluginConfig.IdentityHeader)
			require.Equal(t, 3, pluginConfig.FillHistoryCnt)
			require.Equal(t, 3600, pluginConfig.CacheTTL)
		})

		// 测试最小Redis配置解析（使用默认值）
		t.Run("minimal redis config", func(t *testing.T) {
			host, status := test.NewTestHost(minimalRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			config, err := host.GetMatchConfig()
			require.NoError(t, err)
			require.NotNil(t, config)

			// 类型断言
			pluginConfig, ok := config.(*PluginConfig)
			require.True(t, ok, "config should be *PluginConfig")

			// 验证Redis配置字段（使用默认值）
			require.Equal(t, "redis.static", pluginConfig.RedisInfo.ServiceName)
			require.Equal(t, 80, pluginConfig.RedisInfo.ServicePort) // 对于.static服务，默认端口是80
			require.Equal(t, 1000, pluginConfig.RedisInfo.Timeout)   // 默认超时
			require.Equal(t, 0, pluginConfig.RedisInfo.Database)     // 默认数据库
			require.Equal(t, "", pluginConfig.RedisInfo.Username)
			require.Equal(t, "", pluginConfig.RedisInfo.Password)

			// 验证问题提取配置（使用默认值）
			require.Equal(t, "messages.@reverse.0.content", pluginConfig.QuestionFrom.RequestBody)
			require.Equal(t, "", pluginConfig.QuestionFrom.ResponseBody)

			// 验证答案提取配置（使用默认值）
			require.Equal(t, "", pluginConfig.AnswerValueFrom.RequestBody)
			require.Equal(t, "choices.0.message.content", pluginConfig.AnswerValueFrom.ResponseBody)

			// 验证流式答案提取配置（使用默认值）
			require.Equal(t, "", pluginConfig.AnswerStreamValueFrom.RequestBody)
			require.Equal(t, "choices.0.delta.content", pluginConfig.AnswerStreamValueFrom.ResponseBody)

			// 验证其他配置字段（使用默认值）
			require.Equal(t, "higress-ai-history:", pluginConfig.CacheKeyPrefix)
			require.Equal(t, "Authorization", pluginConfig.IdentityHeader)
			require.Equal(t, 3, pluginConfig.FillHistoryCnt)
			require.Equal(t, 0, pluginConfig.CacheTTL) // 默认永不过期
		})

		// 测试自定义Redis配置解析
		t.Run("custom redis config", func(t *testing.T) {
			host, status := test.NewTestHost(customRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			config, err := host.GetMatchConfig()
			require.NoError(t, err)
			require.NotNil(t, config)

			// 类型断言
			pluginConfig, ok := config.(*PluginConfig)
			require.True(t, ok, "config should be *PluginConfig")

			// 验证Redis配置字段
			require.Equal(t, "custom-redis.dns", pluginConfig.RedisInfo.ServiceName)
			require.Equal(t, 6380, pluginConfig.RedisInfo.ServicePort)
			require.Equal(t, 2000, pluginConfig.RedisInfo.Timeout)
			require.Equal(t, 1, pluginConfig.RedisInfo.Database)
			require.Equal(t, "admin", pluginConfig.RedisInfo.Username)
			require.Equal(t, "password123", pluginConfig.RedisInfo.Password)

			// 验证问题提取配置（插件硬编码，不从配置读取）
			require.Equal(t, "messages.@reverse.0.content", pluginConfig.QuestionFrom.RequestBody)
			require.Equal(t, "", pluginConfig.QuestionFrom.ResponseBody)

			// 验证答案提取配置（插件硬编码，不从配置读取）
			require.Equal(t, "", pluginConfig.AnswerValueFrom.RequestBody)
			require.Equal(t, "choices.0.message.content", pluginConfig.AnswerValueFrom.ResponseBody)

			// 验证流式答案提取配置（插件硬编码，不从配置读取）
			require.Equal(t, "", pluginConfig.AnswerStreamValueFrom.RequestBody)
			require.Equal(t, "choices.0.delta.content", pluginConfig.AnswerStreamValueFrom.ResponseBody)

			// 验证其他配置字段
			require.Equal(t, "custom-history:", pluginConfig.CacheKeyPrefix)
			require.Equal(t, "X-User-ID", pluginConfig.IdentityHeader)
			require.Equal(t, 5, pluginConfig.FillHistoryCnt)
			require.Equal(t, 7200, pluginConfig.CacheTTL)
		})

		// 测试带认证的Redis配置解析
		t.Run("auth redis config", func(t *testing.T) {
			host, status := test.NewTestHost(authRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			config, err := host.GetMatchConfig()
			require.NoError(t, err)
			require.NotNil(t, config)

			// 类型断言
			pluginConfig, ok := config.(*PluginConfig)
			require.True(t, ok, "config should be *PluginConfig")

			// 验证Redis配置字段
			require.Equal(t, "auth-redis.static", pluginConfig.RedisInfo.ServiceName)
			require.Equal(t, 6379, pluginConfig.RedisInfo.ServicePort)
			require.Equal(t, 1500, pluginConfig.RedisInfo.Timeout)
			require.Equal(t, 2, pluginConfig.RedisInfo.Database)
			require.Equal(t, "user", pluginConfig.RedisInfo.Username)
			require.Equal(t, "pass", pluginConfig.RedisInfo.Password)

			// 验证问题提取配置
			require.Equal(t, "messages.@reverse.0.content", pluginConfig.QuestionFrom.RequestBody)
			require.Equal(t, "", pluginConfig.QuestionFrom.ResponseBody)

			// 验证答案提取配置
			require.Equal(t, "", pluginConfig.AnswerValueFrom.RequestBody)
			require.Equal(t, "choices.0.message.content", pluginConfig.AnswerValueFrom.ResponseBody)

			// 验证流式答案提取配置
			require.Equal(t, "", pluginConfig.AnswerStreamValueFrom.RequestBody)
			require.Equal(t, "choices.0.delta.content", pluginConfig.AnswerStreamValueFrom.ResponseBody)

			// 验证其他配置字段
			require.Equal(t, "auth-history:", pluginConfig.CacheKeyPrefix)
			require.Equal(t, "X-Auth-Token", pluginConfig.IdentityHeader)
			require.Equal(t, 4, pluginConfig.FillHistoryCnt)
			require.Equal(t, 1800, pluginConfig.CacheTTL)
		})
	})
}

func TestOnHttpRequestHeaders(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		// 测试JSON内容类型的请求头处理
		t.Run("JSON content type headers", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置JSON内容类型的请求头，包含身份标识
			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 应该返回HeaderStopIteration，因为需要读取请求体
			require.Equal(t, types.HeaderStopIteration, action)
		})

		// 测试非JSON内容类型的请求头处理
		t.Run("non-JSON content type headers", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置非JSON内容类型的请求头
			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "text/plain"},
				{"authorization", "Bearer user123"},
			})

			// 应该返回ActionContinue，但不会读取请求体
			require.Equal(t, types.ActionContinue, action)
		})

		// 测试缺少身份标识的请求头处理
		t.Run("missing identity header", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置缺少身份标识的请求头
			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
			})

			// 应该返回ActionContinue，因为缺少身份标识
			require.Equal(t, types.ActionContinue, action)
		})

		// 测试自定义身份标识头
		t.Run("custom identity header", func(t *testing.T) {
			host, status := test.NewTestHost(customRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置自定义身份标识头
			action := host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
				{"x-user-id", "user456"},
			})

			// 应该返回HeaderStopIteration
			require.Equal(t, types.HeaderStopIteration, action)
		})
	})
}

func TestOnHttpRequestBody(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		// 测试缓存命中的请求体处理
		t.Run("cache hit request body", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置请求头
			host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 构造请求体
			requestBody := `{
				"messages": [
					{
						"role": "user",
						"content": "你好，请介绍一下自己"
					}
				]
			}`

			// 调用请求体处理
			action := host.CallOnHttpRequestBody([]byte(requestBody))

			// 应该返回ActionPause，因为需要等待Redis响应
			require.Equal(t, types.ActionPause, action)

			// 模拟Redis缓存命中响应
			cacheResponse := `[{"role":"user","content":"之前的问题"},{"role":"assistant","content":"之前的回答"}]`
			resp := test.CreateRedisRespString(cacheResponse)
			host.CallOnRedisCall(0, resp)

			// 完成HTTP请求
			host.CompleteHttp()
		})

		// 测试缓存未命中的请求体处理
		t.Run("cache miss request body", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置请求头
			host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 构造请求体
			requestBody := `{
				"messages": [
					{
						"role": "user",
						"content": "今天天气怎么样？"
					}
				]
			}`

			// 调用请求体处理
			action := host.CallOnHttpRequestBody([]byte(requestBody))

			// 应该返回ActionPause，因为需要等待Redis响应
			require.Equal(t, types.ActionPause, action)

			// 模拟Redis缓存未命中响应
			resp := test.CreateRedisRespNull()
			host.CallOnRedisCall(0, resp)

			// 完成HTTP请求
			host.CompleteHttp()
		})

		// 测试流式请求的请求体处理
		t.Run("streaming request body", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置请求头
			host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 构造流式请求体
			requestBody := `{
				"stream": true,
				"messages": [
					{
						"role": "user",
						"content": "请用流式方式回答"
					}
				]
			}`

			// 调用请求体处理
			action := host.CallOnHttpRequestBody([]byte(requestBody))

			// 应该返回ActionPause，因为需要等待Redis响应
			require.Equal(t, types.ActionPause, action)

			// 模拟Redis缓存未命中响应
			resp := test.CreateRedisRespNull()
			host.CallOnRedisCall(0, resp)

			// 完成HTTP请求
			host.CompleteHttp()
		})

		// 测试查询历史请求的请求体处理
		t.Run("query history request body", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置请求头
			host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/ai-history/query?cnt=2"},
				{":method", "GET"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 构造请求体（需要包含messages字段，因为插件会尝试提取问题）
			requestBody := `{
				"messages": [
					{
						"role": "user",
						"content": "查询历史"
					}
				]
			}`

			// 调用请求体处理
			action := host.CallOnHttpRequestBody([]byte(requestBody))

			// 应该返回ActionPause，因为需要等待Redis响应
			require.Equal(t, types.ActionPause, action)

			// 模拟Redis缓存命中响应
			cacheResponse := `[{"role":"user","content":"问题1"},{"role":"assistant","content":"回答1"},{"role":"user","content":"问题2"},{"role":"assistant","content":"回答2"}]`
			resp := test.CreateRedisRespString(cacheResponse)
			host.CallOnRedisCall(0, resp)

			// 完成HTTP请求
			host.CompleteHttp()
		})
	})
}

func TestOnHttpResponseHeaders(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		// 测试流式响应头处理
		t.Run("streaming response headers", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 必须先设置请求头
			host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 设置流式响应头
			action := host.CallOnHttpResponseHeaders([][2]string{
				{":status", "200"},
				{"content-type", "text/event-stream"},
			})

			// 应该返回ActionContinue
			require.Equal(t, types.ActionContinue, action)
		})

		// 测试非流式响应头处理
		t.Run("non-streaming response headers", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 必须先设置请求头
			host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 设置非流式响应头
			action := host.CallOnHttpResponseHeaders([][2]string{
				{":status", "200"},
				{"content-type", "application/json"},
			})

			// 应该返回ActionContinue
			require.Equal(t, types.ActionContinue, action)
		})
	})
}

func TestOnHttpStreamResponseBody(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		// 测试流式响应体处理 - 非流式模式
		t.Run("non-streaming mode", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置请求头
			host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 设置请求体
			requestBody := `{
				"messages": [
					{
						"role": "user",
						"content": "测试问题"
					}
				]
			}`

			// 调用请求体处理，设置必要的上下文
			host.CallOnHttpRequestBody([]byte(requestBody))

			// 模拟Redis缓存未命中，设置QuestionContextKey
			resp := test.CreateRedisRespNull()
			host.CallOnRedisCall(0, resp)

			// 测试非流式响应体处理
			chunk := []byte(`{"choices":[{"message":{"content":"测试回答"}}]}`)
			action := host.CallOnHttpStreamingResponseBody(chunk, true)

			// 应该返回ActionContinue
			require.Equal(t, types.ActionContinue, action)
		})

		// 测试流式响应体处理 - 流式模式
		t.Run("streaming mode", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置请求头
			host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 设置流式请求体
			requestBody := `{
				"stream": true,
				"messages": [
					{
						"role": "user",
						"content": "测试流式问题"
					}
				]
			}`

			// 调用请求体处理，设置必要的上下文
			host.CallOnHttpRequestBody([]byte(requestBody))

			// 模拟Redis缓存未命中，设置QuestionContextKey
			resp := test.CreateRedisRespNull()
			host.CallOnRedisCall(0, resp)

			// 设置流式响应头
			host.CallOnHttpResponseHeaders([][2]string{
				{":status", "200"},
				{"content-type", "text/event-stream"},
			})

			// 测试流式响应体处理 - 非最后一个chunk
			chunk1 := []byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\n")
			action1 := host.CallOnHttpStreamingResponseBody(chunk1, false)
			require.Equal(t, types.ActionContinue, action1)

			// 测试流式响应体处理 - 最后一个chunk
			chunk2 := []byte("data: {\"choices\":[{\"delta\":{\"content\":\" World\"}}]}\n\n")
			action2 := host.CallOnHttpStreamingResponseBody(chunk2, true)
			require.Equal(t, types.ActionContinue, action2)
		})

		// 测试查询历史路径的流式响应体处理
		t.Run("query history path", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置请求头
			host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/ai-history/query?cnt=2"},
				{":method", "GET"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 设置请求体
			requestBody := `{
				"messages": [
					{
						"role": "user",
						"content": "查询历史"
					}
				]
			}`

			// 调用请求体处理，设置必要的上下文
			host.CallOnHttpRequestBody([]byte(requestBody))

			// 模拟Redis缓存命中，设置QuestionContextKey
			cacheResponse := `[{"role":"user","content":"问题1"},{"role":"assistant","content":"回答1"}]`
			resp := test.CreateRedisRespString(cacheResponse)
			host.CallOnRedisCall(0, resp)

			// 测试查询历史路径的响应体处理
			chunk := []byte("test chunk")
			action := host.CallOnHttpStreamingResponseBody(chunk, true)

			// 应该直接返回chunk，不进行处理
			require.Equal(t, types.ActionContinue, action)
		})

		// 测试没有QuestionContextKey的情况
		t.Run("no question context", func(t *testing.T) {
			host, status := test.NewTestHost(basicRedisConfig)
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			// 设置请求头
			host.CallOnHttpRequestHeaders([][2]string{
				{":authority", "example.com"},
				{":path", "/api/chat"},
				{":method", "POST"},
				{"content-type", "application/json"},
				{"authorization", "Bearer user123"},
			})

			// 不调用请求体处理，所以没有QuestionContextKey

			// 测试没有QuestionContextKey的响应体处理
			chunk := []byte("test chunk")
			action := host.CallOnHttpStreamingResponseBody(chunk, true)

			// 应该返回ActionContinue
			require.Equal(t, types.ActionContinue, action)
		})
	})
}
