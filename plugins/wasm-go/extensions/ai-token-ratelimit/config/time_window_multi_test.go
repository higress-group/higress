package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/tidwall/gjson"
)

// 配置文档约定 token_per_second/token_per_minute/token_per_hour/token_per_day
// 四个时间窗口"选填一项"。同时配置多个时，原实现按 map 遍历顺序随机取第一个命中的窗口，
// 同一份配置在不同实例、不同进程上会得到不同的限流窗口，且没有任何提示。
// 这里要求解析阶段直接拒绝这类配置。
func TestParseAiTokenRateLimitConfig_RejectsMultipleTimeWindows(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{
			name: "GlobalThreshold",
			json: `{
				"rule_name": "multi-window-global",
				"global_threshold": {
					"token_per_minute": 100,
					"token_per_hour": 1000
				}
			}`,
			want: "failed to parse global_threshold: ",
		},
		{
			name: "LimitKey",
			json: `{
				"rule_name": "multi-window-key",
				"rule_items": [{
					"limit_by_header": "x-user",
					"limit_keys": [{
						"key": "alice",
						"token_per_minute": 100,
						"token_per_hour": 1000
					}]
				}]
			}`,
			want: "failed to parse rule_item in rule_items: ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var config AiTokenRateLimitConfig
			err := ParseAiTokenRateLimitConfig(gjson.Parse(tt.json), &config)
			if assert.Error(t, err) {
				assert.Contains(t, err.Error(), tt.want)
				assert.Contains(t, err.Error(), "only one of 'token_per_second', 'token_per_minute', 'token_per_hour', or 'token_per_day' can be set, got both 'token_per_minute' and 'token_per_hour'")
			}
		})
	}
}

// 完全没有配置时间窗口时，两处调用点各自返回原有的错误文案。
// parseTimeWindow 对"一个都没配"返回空 key，由调用方给出各自的提示。
func TestParseAiTokenRateLimitConfig_MissingTimeWindow(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{
			name: "GlobalThreshold",
			json: `{
				"rule_name": "missing-window-global",
				"global_threshold": {"rejected_code": 429}
			}`,
			want: "failed to parse global_threshold: one of 'token_per_second', 'token_per_minute', 'token_per_hour', or 'token_per_day' must be set for global_threshold",
		},
		{
			name: "LimitKey",
			json: `{
				"rule_name": "missing-window-key",
				"rule_items": [{
					"limit_by_header": "x-user",
					"limit_keys": [{"key": "alice"}]
				}]
			}`,
			want: "failed to parse rule_item in rule_items: one of 'token_per_second', 'token_per_minute', 'token_per_hour', or 'token_per_day' must be set for key: alice",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var config AiTokenRateLimitConfig
			assert.EqualError(t, ParseAiTokenRateLimitConfig(gjson.Parse(tt.json), &config), tt.want)
		})
	}
}

// 只配置一个时间窗口时必须稳定解析出该窗口，重复解析结果不变。
func TestParseAiTokenRateLimitConfig_SingleTimeWindowIsStable(t *testing.T) {
	tests := []struct {
		name     string
		json     string
		expected int64
	}{
		{
			name:     "Second",
			json:     `{"rule_name": "single", "global_threshold": {"token_per_second": 10}}`,
			expected: Second,
		},
		{
			name:     "Minute",
			json:     `{"rule_name": "single", "global_threshold": {"token_per_minute": 100}}`,
			expected: SecondsPerMinute,
		},
		{
			name:     "Hour",
			json:     `{"rule_name": "single", "global_threshold": {"token_per_hour": 1000}}`,
			expected: SecondsPerHour,
		},
		{
			name:     "Day",
			json:     `{"rule_name": "single", "global_threshold": {"token_per_day": 10000}}`,
			expected: SecondsPerDay,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for i := 0; i < 32; i++ {
				var config AiTokenRateLimitConfig
				if assert.NoError(t, ParseAiTokenRateLimitConfig(gjson.Parse(tt.json), &config)) {
					assert.Equal(t, tt.expected, config.GlobalThreshold.TimeWindow)
				}
			}
		})
	}
}
