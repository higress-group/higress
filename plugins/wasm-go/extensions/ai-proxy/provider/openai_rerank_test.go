package provider

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenAIRerankEndpoint(t *testing.T) {
	init := &openaiProviderInitializer{}
	api := string(ApiNameCohereV1Rerank)
	require.NotContains(t, init.DefaultCapabilities(), api)
	for _, prefix := range []string{"/tenant/v1", "/tenant/v1/rerank"} {
		p, err := init.CreateProvider(ProviderConfig{openaiCustomUrl: "https://example.org" + prefix})
		require.NoError(t, err)
		cfg := p.(*openaiProvider).config
		require.Equal(t, "/tenant/v1/rerank", cfg.capabilities[api])
		require.Equal(t, prefix+"/chat/completions", cfg.capabilities[string(ApiNameChatCompletion)])
	}
}
