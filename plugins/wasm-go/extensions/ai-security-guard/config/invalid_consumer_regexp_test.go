package config

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/tidwall/gjson"
)

// 三处 consumer 配置（consumerRequestCheckService / consumerResponseCheckService /
// consumerRiskLevel）在 matchType 为 regexp 时，直接把用户配置的 name 交给
// regexp.MustCompile。正则非法时 MustCompile 会 panic，而配置解析发生在
// OnPluginStart / OnConfigure 里，panic 会让整个插件 VM 崩溃，而不是返回配置错误。
func TestParseRejectsInvalidConsumerRegexp(t *testing.T) {
	tests := []struct {
		name    string
		field   string
		pattern string
	}{
		{"ConsumerRequestCheckService", "consumerRequestCheckService", "["},
		{"ConsumerResponseCheckService", "consumerResponseCheckService", "("},
		{"ConsumerRiskLevel", "consumerRiskLevel", "*"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := fmt.Sprintf(`{
				"serviceName": "llm-security",
				"servicePort": 8080,
				"serviceHost": "127.0.0.1",
				"accessKey": "ak",
				"secretKey": "sk",
				"%s": [{"name": %q, "matchType": "regexp"}]
			}`, tt.field, tt.pattern)

			var config AISecurityConfig
			err := config.Parse(gjson.Parse(raw))
			if assert.Error(t, err) {
				assert.Contains(t, err.Error(), tt.field)
			}
		})
	}
}

// buildMatcher 的三条分支（exact / prefix / regexp）与未知 matchType 的兼容行为
// 都需要覆盖：本次重构把三处重复 switch 抽成了这个函数，exact 与 prefix 的行为
// 必须和重构前一致。
func TestBuildMatcherBranches(t *testing.T) {
	tests := []struct {
		name        string
		matchType   string
		matched     bool
		hitConsumer string
		missConsume string
	}{
		{name: "Exact", matchType: "exact", matched: true, hitConsumer: "alice", missConsume: "alice2"},
		{name: "Prefix", matchType: "prefix", matched: true, hitConsumer: "team-alice", missConsume: "bob"},
		{name: "Regexp", matchType: "regexp", matched: true, hitConsumer: "team-alice", missConsume: "bob"},
		{name: "UnknownMatchType", matchType: "suffix", matched: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// exact 用完整值、prefix/regexp 用 ^team- 都能命中同一个 consumer
			pattern := "alice"
			if tt.matchType != "exact" && tt.matchType != "suffix" {
				pattern = "team-"
			}

			raw := fmt.Sprintf(`{
				"serviceName": "llm-security",
				"servicePort": 8080,
				"serviceHost": "127.0.0.1",
				"accessKey": "ak",
				"secretKey": "sk",
				"consumerRequestCheckService": [{"name": %q, "matchType": %q}]
			}`, pattern, tt.matchType)

			var config AISecurityConfig
			assert.NoError(t, config.Parse(gjson.Parse(raw)))
			if !assert.Len(t, config.ConsumerRequestCheckService, 1) {
				return
			}

			matcher, ok := config.ConsumerRequestCheckService[0]["matcher"].(Matcher)
			assert.Equal(t, tt.matched, ok, "matcher 是否写入应与 matchType 是否受支持一致")
			if !tt.matched {
				return
			}
			assert.True(t, matcher.match(tt.hitConsumer), "应命中 %q", tt.hitConsumer)
			if tt.missConsume != "" {
				assert.False(t, matcher.match(tt.missConsume), "不应命中 %q", tt.missConsume)
			}
		})
	}
}

// 缺少 name 或 matchType 的条目会被跳过，不应写入 matcher。
func TestParseSkipsIncompleteConsumerEntry(t *testing.T) {
	raw := `{
		"serviceName": "llm-security",
		"servicePort": 8080,
		"serviceHost": "127.0.0.1",
		"accessKey": "ak",
		"secretKey": "sk",
		"consumerRequestCheckService": [{"name": "alice"}, {"matchType": "exact"}]
	}`

	var config AISecurityConfig
	assert.NoError(t, config.Parse(gjson.Parse(raw)))
	assert.Empty(t, config.ConsumerRequestCheckService)
}

// 合法正则必须照常解析，并且能按正则匹配到 consumer。
func TestParseAcceptsValidConsumerRegexp(t *testing.T) {
	raw := `{
		"serviceName": "llm-security",
		"servicePort": 8080,
		"serviceHost": "127.0.0.1",
		"accessKey": "ak",
		"secretKey": "sk",
		"consumerRequestCheckService": [{"name": "^team-", "matchType": "regexp"}]
	}`

	var config AISecurityConfig
	assert.NoError(t, config.Parse(gjson.Parse(raw)))
	assert.Len(t, config.ConsumerRequestCheckService, 1)

	matcher, ok := config.ConsumerRequestCheckService[0]["matcher"].(Matcher)
	assert.True(t, ok)
	assert.True(t, matcher.match("team-alice"))
	assert.False(t, matcher.match("bob"))
}
