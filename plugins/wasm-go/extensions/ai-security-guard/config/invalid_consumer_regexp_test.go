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
