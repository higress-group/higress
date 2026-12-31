package provider

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDeepSeekResponsesPath(t *testing.T) {
	init := &deepseekProviderInitializer{}
	for _, tc := range []struct {
		name  string
		paths map[string]string
		want  string
	}{
		{"default", nil, "/responses"},
		{"custom", map[string]string{string(ApiNameResponses): "/custom/responses"}, "/custom/responses"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := init.CreateProvider(ProviderConfig{capabilities: tc.paths})
			require.NoError(t, err)
			cfg := p.(*deepseekProvider).config
			require.True(t, cfg.isSupportedAPI(ApiNameResponses))
			require.Equal(t, tc.want, cfg.capabilities[string(ApiNameResponses)])
			require.Equal(t, PathOpenAIChatCompletions, cfg.capabilities[string(ApiNameChatCompletion)])
		})
	}
}
