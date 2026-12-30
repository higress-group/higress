package provider

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenAIRerankEndpoint(t *testing.T) {
	init := &openaiProviderInitializer{}
	api := string(ApiNameCohereV1Rerank)
	require.NotContains(t, init.DefaultCapabilities(), api)
	p, err := init.CreateProvider(ProviderConfig{openaiCustomUrl: "https://example.org/v1/chat/completions"})
	require.NoError(t, err)
	require.NotContains(t, p.(*openaiProvider).config.capabilities, api)
}
