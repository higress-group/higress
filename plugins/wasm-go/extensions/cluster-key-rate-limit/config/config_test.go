package config

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/tidwall/gjson"
)

func TestParseClusterKeyRateLimitConfig(t *testing.T) {
	tests := []struct {
		name        string
		json        string
		expected    ClusterKeyRateLimitConfig
		expectedErr error
	}{
		{
			name:        "MissingRuleName",
			json:        `{}`,
			expectedErr: errors.New("missing rule_name in config"),
		},
		{
			name: "GlobalThreshold_InvalidThreshold",
			json: `{
				"rule_name": "invalid-threshold",
				"global_threshold": {
					"query_per_minute": -100
				}
			}`,
			expectedErr: errors.New("failed to parse global_threshold: 'query_per_minute' must be a positive integer, got -100"),
		},
		{
			name: "GlobalThreshold_QueryPerSecond",
			json: `{
				"rule_name": "global-route-limit",
				"global_threshold": {
					"query_per_second": 100
				}
			}`,
			expected: ClusterKeyRateLimitConfig{
				RuleName: "global-route-limit",
				GlobalThreshold: &GlobalThreshold{
					Count:      100,
					TimeWindow: Second,
				},
				FailureMode:  FailureModeFailOpen,
				RejectedCode: DefaultRejectedCode,
				RejectedMsg:  DefaultRejectedMsg,
			},
		},
		{
			name: "GlobalThreshold_QueryPerMinute",
			json: `{
				"rule_name": "global-route-limit",
				"global_threshold": {
					"query_per_minute": 1000
				}
			}`,
			expected: ClusterKeyRateLimitConfig{
				RuleName: "global-route-limit",
				GlobalThreshold: &GlobalThreshold{
					Count:      1000,
					TimeWindow: SecondsPerMinute,
				},
				FailureMode:  FailureModeFailOpen,
				RejectedCode: DefaultRejectedCode,
				RejectedMsg:  DefaultRejectedMsg,
			},
		},
		{
			name: "RuleItems_InvalidThreshold",
			json: `{
				"rule_name": "invalid-threshold",
				"rule_items": [
					{
						"limit_by_header": "x-test",
						"limit_keys": [
							{"key": "key1", "query_per_minute": -100}
						]
					}
				]
			}`,
			expectedErr: errors.New("failed to parse rule_item in rule_items: 'query_per_minute' must be a positive integer for key 'key1', got -100"),
		},
		{
			name: "RuleItems_SingleRule",
			json: `{
				"rule_name": "rule-based-limit",
				"rule_items": [
					{
						"limit_by_header": "x-test",
						"limit_keys": [
							{"key": "key1", "query_per_second": 10}
						]
					}
				]
			}`,
			expected: ClusterKeyRateLimitConfig{
				RuleName: "rule-based-limit",
				RuleItems: []LimitRuleItem{
					{
						LimitType: LimitByHeaderType,
						Key:       "x-test",
						ConfigItems: []LimitConfigItem{
							{
								ConfigType: ExactType,
								Key:        "key1",
								Count:      10,
								TimeWindow: Second,
							},
						},
					},
				},
				FailureMode:  FailureModeFailOpen,
				RejectedCode: DefaultRejectedCode,
				RejectedMsg:  DefaultRejectedMsg,
			},
		},
		{
			name: "RuleItems_MultipleRules",
			json: `{
				"rule_name": "multi-rule-limit",
				"rule_items": [
					{
						"limit_by_param": "user_id",
						"limit_keys": [
							{"key": "123", "query_per_hour": 50}
						]
					},
					{
						"limit_by_per_cookie": "session_id",
						"limit_keys": [
							{"key": "*", "query_per_day": 100}
						]
					}
				]
			}`,
			expected: ClusterKeyRateLimitConfig{
				RuleName: "multi-rule-limit",
				RuleItems: []LimitRuleItem{
					{
						LimitType: LimitByParamType,
						Key:       "user_id",
						ConfigItems: []LimitConfigItem{
							{
								ConfigType: ExactType,
								Key:        "123",
								Count:      50,
								TimeWindow: SecondsPerHour,
							},
						},
					},
					{
						LimitType: LimitByPerCookieType,
						Key:       "session_id",
						ConfigItems: []LimitConfigItem{
							{
								ConfigType: AllType,
								Key:        "*",
								Count:      100,
								TimeWindow: SecondsPerDay,
							},
						},
					},
				},
				FailureMode:  FailureModeFailOpen,
				RejectedCode: DefaultRejectedCode,
				RejectedMsg:  DefaultRejectedMsg,
			},
		},
		{
			name: "Both_ShouldSucceed",
			json: `{
				"rule_name": "test-both",
				"global_threshold": {"query_per_second": 100},
				"rule_items": [
					{
						"limit_by_header": "x-test",
						"limit_keys": [{"key": "k1", "query_per_minute": 10}]
					}
				]
			}`,
			expected: ClusterKeyRateLimitConfig{
				RuleName: "test-both",
				GlobalThreshold: &GlobalThreshold{
					Count:      100,
					TimeWindow: Second,
				},
				RuleItems: []LimitRuleItem{
					{
						LimitType: LimitByHeaderType,
						Key:       "x-test",
						ConfigItems: []LimitConfigItem{
							{
								ConfigType: ExactType,
								Key:        "k1",
								Count:      10,
								TimeWindow: SecondsPerMinute,
							},
						},
					},
				},
				ShowLimitQuotaHeader: false,
				FailureMode:          FailureModeFailOpen,
				RejectedCode:         DefaultRejectedCode,
				RejectedMsg:          DefaultRejectedMsg,
			},
		},
		{
			name: "Missing_GlobalThresholdAndRuleItems",
			json: `{
				"rule_name": "test-missing"
			}`,
			expectedErr: errors.New("at least one of 'global_threshold' or 'rule_items' must be set"),
		},
		{
			name: "Custom_RejectedCodeAndMessage",
			json: `{
				"rule_name": "custom-reject",
				"rejected_code": 403,
				"rejected_msg": "Forbidden",
				"global_threshold": {"query_per_second": 100}
			}`,
			expected: ClusterKeyRateLimitConfig{
				RuleName: "custom-reject",
				GlobalThreshold: &GlobalThreshold{
					Count:      100,
					TimeWindow: Second,
				},
				FailureMode:  FailureModeFailOpen,
				RejectedCode: 403,
				RejectedMsg:  "Forbidden",
			},
		},
		{
			name: "ShowLimitQuotaHeader_Enabled",
			json: `{
				"rule_name": "show-header",
				"show_limit_quota_header": true,
				"global_threshold": {"query_per_second": 100}
			}`,
			expected: ClusterKeyRateLimitConfig{
				RuleName: "show-header",
				GlobalThreshold: &GlobalThreshold{
					Count:      100,
					TimeWindow: Second,
				},
				ShowLimitQuotaHeader: true,
				FailureMode:          FailureModeFailOpen,
				RejectedCode:         DefaultRejectedCode,
				RejectedMsg:          DefaultRejectedMsg,
			},
		},
		{
			name: "LimitByType_AtLeastOne_Error",
			json: `{
				"rule_name": "no-limit-by",
				"rule_items": [
					{"limit_keys": [{"key": "k", "query_per_second": 1}]}
				]
			}`,
			expectedErr: errors.New("failed to parse rule_item in rule_items: at least one of 'limit_by_header', 'limit_by_param', 'limit_by_consumer', 'limit_by_cookie', 'limit_by_per_header', 'limit_by_per_param', 'limit_by_per_consumer', 'limit_by_per_cookie', 'limit_by_per_ip' must be set"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var config ClusterKeyRateLimitConfig
			result := gjson.Parse(tt.json)
			err := ParseClusterKeyRateLimitConfig(result, &config)

			if tt.expectedErr != nil {
				assert.EqualError(t, err, tt.expectedErr.Error())
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, config)
			}
		})
	}
}

func TestParseClusterKeyRateLimitConfig_RuleItemsLimit(t *testing.T) {
	tests := []struct {
		name      string
		itemCnt   int
		expectErr string
	}{
		{"Exactly10", 10, ""},
		{"Over10", 11, "rule_items length 11 exceeds maximum 10"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := make([]string, 0, tt.itemCnt)
			for i := 0; i < tt.itemCnt; i++ {
				items = append(items,
					fmt.Sprintf(`{"limit_by_header":"h%d","limit_keys":[{"key":"k","query_per_second":1}]}`, i+1))
			}
			jsonStr := fmt.Sprintf(`{"rule_name":"t","rule_items":[%s]}`, strings.Join(items, ","))
			var config ClusterKeyRateLimitConfig
			err := ParseClusterKeyRateLimitConfig(gjson.Parse(jsonStr), &config)
			if tt.expectErr == "" {
				assert.NoError(t, err)
				assert.Len(t, config.RuleItems, tt.itemCnt)
			} else {
				assert.EqualError(t, err, tt.expectErr)
			}
		})
	}
}

func TestParseClusterKeyRateLimitConfig_ActionableLimitKeyErrors(t *testing.T) {
	tests := []struct {
		name       string
		json       string
		wantErrors []string
	}{
		{
			name: "LiteralPerConsumerSuggestsExactVariant",
			json: `{
				"rule_name": "literal-per-consumer",
				"rule_items": [{
					"limit_by_per_consumer": "",
					"limit_keys": [{"key": "alice", "query_per_day": 100}]
				}]
			}`,
			wantErrors: []string{`"limit_by_per_consumer"`, `got "alice"`, `"limit_by_consumer"`, "limit_keys stay the same"},
		},
		{
			name: "MissingPerIpKeysIncludesCIDRExample",
			json: `{
				"rule_name": "missing-keys",
				"rule_items": [{"limit_by_per_ip": "from-remote-addr"}]
			}`,
			wantErrors: []string{"missing limit_keys", "limit_by_per_ip", `key: "0.0.0.0/0"`},
		},
		{
			name: "EmptyExactKeysIncludesLiteralExample",
			json: `{
				"rule_name": "empty-keys",
				"rule_items": [{"limit_by_header": "x-user", "limit_keys": []}]
			}`,
			wantErrors: []string{"limit_keys cannot be empty", "limit_by_header", `key: "<exact-value>"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var config ClusterKeyRateLimitConfig
			err := ParseClusterKeyRateLimitConfig(gjson.Parse(tt.json), &config)
			if assert.Error(t, err) {
				for _, want := range tt.wantErrors {
					assert.Contains(t, err.Error(), want)
				}
			}
		})
	}
}

func TestParseClusterKeyRateLimitConfig_AcceptsSupportedLimitKeyForms(t *testing.T) {
	tests := []struct {
		name string
		item string
	}{
		{name: "Exact", item: `{"limit_by_header":"x-user","limit_keys":[{"key":"alice","query_per_second":1}]}`},
		{name: "Wildcard", item: `{"limit_by_per_header":"x-user","limit_keys":[{"key":"*","query_per_second":1}]}`},
		{name: "Regexp", item: `{"limit_by_per_consumer":"","limit_keys":[{"key":"regexp:^team-","query_per_second":1}]}`},
		{name: "CIDR", item: `{"limit_by_per_ip":"from-remote-addr","limit_keys":[{"key":"0.0.0.0/0","query_per_second":1}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var config ClusterKeyRateLimitConfig
			raw := fmt.Sprintf(`{"rule_name":"valid-key","rule_items":[%s]}`, tt.item)
			assert.NoError(t, ParseClusterKeyRateLimitConfig(gjson.Parse(raw), &config))
		})
	}
}

// TestParseClusterKeyRateLimitConfig_RejectsMultipleTimeWindows 守住「时间窗口选填一项」的约定。
// 原实现用 map 遍历取第一个命中的窗口，同时配置多个时行为取决于 map 遍历顺序，
// 同一份配置在不同实例上会命中不同窗口。
func TestParseClusterKeyRateLimitConfig_RejectsMultipleTimeWindows(t *testing.T) {
	tests := []struct {
		name       string
		json       string
		wantErrors []string
	}{
		{
			name: "GlobalThreshold",
			json: `{
				"rule_name": "multi-window",
				"global_threshold": {
					"query_per_second": 100,
					"query_per_hour": 3600
				}
			}`,
			wantErrors: []string{"only one of 'query_per_second', 'query_per_minute', 'query_per_hour', or 'query_per_day' can be set, got both 'query_per_second' and 'query_per_hour'"},
		},
		{
			name: "RuleItem",
			json: `{
				"rule_name": "multi-window",
				"rule_items": [{
					"limit_by_header": "x-user",
					"limit_keys": [{"key": "alice", "query_per_second": 1, "query_per_minute": 60}]
				}]
			}`,
			wantErrors: []string{"invalid time window for key 'alice'", "got both 'query_per_second' and 'query_per_minute'"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var config ClusterKeyRateLimitConfig
			err := ParseClusterKeyRateLimitConfig(gjson.Parse(tt.json), &config)
			if assert.Error(t, err) {
				for _, want := range tt.wantErrors {
					assert.Contains(t, err.Error(), want)
				}
			}
		})
	}
}

// TestParseClusterKeyRateLimitConfig_MissingTimeWindow 覆盖「一个时间窗口都没配」的报错分支，与 ai-token-ratelimit 侧对齐。
func TestParseClusterKeyRateLimitConfig_MissingTimeWindow(t *testing.T) {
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
			want: "failed to parse global_threshold: one of 'query_per_second', 'query_per_minute', 'query_per_hour', or 'query_per_day' must be set for global_threshold",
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
			want: "failed to parse rule_item in rule_items: one of 'query_per_second', 'query_per_minute', 'query_per_hour', or 'query_per_day' must be set for key: alice",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var config ClusterKeyRateLimitConfig
			assert.EqualError(t, ParseClusterKeyRateLimitConfig(gjson.Parse(tt.json), &config), tt.want)
		})
	}
}
