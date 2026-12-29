package provider

import (
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenCodeProviderInitializer_ValidateConfig(t *testing.T) {
	initializer := &opencodeProviderInitializer{}

	t.Run("valid_config_with_api_tokens", func(t *testing.T) {
		config := &ProviderConfig{
			apiTokens: []string{"test-token"},
		}
		assert.NoError(t, initializer.ValidateConfig(config))
	})

	t.Run("invalid_config_without_api_tokens", func(t *testing.T) {
		config := &ProviderConfig{}
		err := initializer.ValidateConfig(config)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no apiToken found in provider config")
	})

	t.Run("invalid_config_with_empty_api_tokens", func(t *testing.T) {
		config := &ProviderConfig{apiTokens: []string{}}
		err := initializer.ValidateConfig(config)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no apiToken found in provider config")
	})

	t.Run("invalid_config_with_blank_api_token", func(t *testing.T) {
		config := &ProviderConfig{apiTokens: []string{"   "}}
		err := initializer.ValidateConfig(config)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "apiToken must not be blank")
	})

	t.Run("invalid_config_with_one_blank_api_token", func(t *testing.T) {
		config := &ProviderConfig{apiTokens: []string{"sk-valid", "\t"}}
		err := initializer.ValidateConfig(config)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "apiToken must not be blank")
	})

	t.Run("valid_config_with_custom_domain_and_port", func(t *testing.T) {
		config := &ProviderConfig{
			apiTokens:      []string{"test-token"},
			opencodeDomain: "opencode.internal:8443",
		}
		assert.NoError(t, initializer.ValidateConfig(config))
	})

	t.Run("invalid_config_with_domain_scheme", func(t *testing.T) {
		config := &ProviderConfig{
			apiTokens:      []string{"test-token"},
			opencodeDomain: "https://opencode.ai",
		}
		err := initializer.ValidateConfig(config)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid opencodeDomain")
	})

	t.Run("invalid_config_with_domain_path", func(t *testing.T) {
		config := &ProviderConfig{
			apiTokens:      []string{"test-token"},
			opencodeDomain: "opencode.ai/inference",
		}
		err := initializer.ValidateConfig(config)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid opencodeDomain")
	})

	t.Run("invalid_config_with_domain_query", func(t *testing.T) {
		config := &ProviderConfig{
			apiTokens:      []string{"test-token"},
			opencodeDomain: "opencode.ai?x=1",
		}
		err := initializer.ValidateConfig(config)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid opencodeDomain")
	})

	t.Run("invalid_config_with_domain_port_out_of_range", func(t *testing.T) {
		config := &ProviderConfig{
			apiTokens:      []string{"test-token"},
			opencodeDomain: "opencode.ai:65536",
		}
		err := initializer.ValidateConfig(config)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "port must be between 1 and 65535")
	})
}

func TestOpenCodeProviderInitializer_DefaultCapabilities(t *testing.T) {
	initializer := &opencodeProviderInitializer{}

	expected := map[string]string{
		string(ApiNameChatCompletion): "/inference/openai/v1/chat/completions",
		string(ApiNameResponses):      "/inference/openai/v1/responses",
		string(ApiNameEmbeddings):     "/inference/openai/v1/embeddings",
		string(ApiNameModels):         "/inference/openai/v1/models",
	}
	capabilities := initializer.DefaultCapabilities()
	assert.Equal(t, expected, capabilities)

	for _, path := range capabilities {
		assert.NotContains(t, path, "/v1/v1", "capabilities must not duplicate the /v1 segment")
	}
}

func TestOpenCodeProviderInitializer_CreateProvider(t *testing.T) {
	initializer := &opencodeProviderInitializer{}

	t.Run("defaults", func(t *testing.T) {
		config := ProviderConfig{apiTokens: []string{"sk-opencode-test"}}
		p, err := initializer.CreateProvider(config)
		require.NoError(t, err)
		require.NotNil(t, p)
		assert.Equal(t, providerTypeOpenCode, p.GetProviderType())

		opencode, ok := p.(*opencodeProvider)
		require.True(t, ok)
		assert.Equal(t, opencodeDomain, opencode.configuredDomain())
		assert.Equal(t, map[string]string{
			string(ApiNameChatCompletion): "/inference/openai/v1/chat/completions",
			string(ApiNameResponses):      "/inference/openai/v1/responses",
			string(ApiNameEmbeddings):     "/inference/openai/v1/embeddings",
			string(ApiNameModels):         "/inference/openai/v1/models",
		}, opencode.config.capabilities)
	})

	t.Run("custom_domain_and_base_path", func(t *testing.T) {
		var config ProviderConfig
		config.FromJson(gjson.Parse(`{
			"type": "opencode",
			"apiTokens": ["sk-opencode-test"],
			"opencodeDomain": "opencode.internal",
			"opencodeBasePath": "/custom/openai/v1/"
		}`))

		p, err := initializer.CreateProvider(config)
		require.NoError(t, err)

		opencode, ok := p.(*opencodeProvider)
		require.True(t, ok)
		assert.Equal(t, "opencode.internal", opencode.configuredDomain())
		assert.Equal(t, "/custom/openai/v1", opencode.config.opencodeBasePath)
		assert.Equal(t, map[string]string{
			string(ApiNameChatCompletion): "/custom/openai/v1/chat/completions",
			string(ApiNameResponses):      "/custom/openai/v1/responses",
			string(ApiNameEmbeddings):     "/custom/openai/v1/embeddings",
			string(ApiNameModels):         "/custom/openai/v1/models",
		}, opencode.config.capabilities)
	})

	t.Run("base_path_without_leading_slash", func(t *testing.T) {
		config := ProviderConfig{
			apiTokens:        []string{"sk-opencode-test"},
			opencodeBasePath: "inference/openai/v1/",
		}
		p, err := initializer.CreateProvider(config)
		require.NoError(t, err)

		opencode, ok := p.(*opencodeProvider)
		require.True(t, ok)
		assert.Equal(t, "/inference/openai/v1", opencode.config.opencodeBasePath)
		assert.Equal(t, "/inference/openai/v1/chat/completions", opencode.config.capabilities[string(ApiNameChatCompletion)])
	})
}

func TestOpenCodeProvider_GetProviderType(t *testing.T) {
	provider := &opencodeProvider{}
	assert.Equal(t, providerTypeOpenCode, provider.GetProviderType())
}

func TestOpenCodeProvider_IsSupportedAPI(t *testing.T) {
	config := ProviderConfig{}
	config.setDefaultCapabilities((&opencodeProviderInitializer{}).DefaultCapabilities())
	provider := &opencodeProvider{config: config}

	assert.True(t, provider.config.isSupportedAPI(ApiNameChatCompletion))
	assert.True(t, provider.config.isSupportedAPI(ApiNameResponses))
	assert.True(t, provider.config.isSupportedAPI(ApiNameEmbeddings))
	assert.True(t, provider.config.isSupportedAPI(ApiNameModels))
	assert.False(t, provider.config.isSupportedAPI(ApiNameImageGeneration))
}

func TestOpenCodeProvider_GetApiName(t *testing.T) {
	provider := &opencodeProvider{}

	cases := []struct {
		path     string
		expected ApiName
	}{
		{"/v1/chat/completions", ApiNameChatCompletion},
		{"/v1/chat/completions?alt=sse", ApiNameChatCompletion},
		{"/inference/openai/v1/chat/completions", ApiNameChatCompletion},
		{"/v1/responses", ApiNameResponses},
		{"/inference/openai/v1/responses", ApiNameResponses},
		{"/v1/embeddings", ApiNameEmbeddings},
		{"/inference/openai/v1/embeddings", ApiNameEmbeddings},
		{"/v1/models", ApiNameModels},
		{"/v1/models?limit=10&after=abc", ApiNameModels},
		{"/inference/openai/v1/models", ApiNameModels},
		{"/v1/chat/completions/example", ApiName("")},
		{"/v1/responses/example", ApiName("")},
		{"/v1/embeddings/example", ApiName("")},
		{"/v1/models/example", ApiName("")},
		{"/v1/unknown", ApiName("")},
	}

	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			assert.Equal(t, c.expected, provider.GetApiName(c.path))
		})
	}
}

func TestOpenCodeProvider_OnRequestBodyUnsupportedAPI(t *testing.T) {
	provider := &opencodeProvider{
		config: ProviderConfig{
			capabilities: map[string]string{
				string(ApiNameChatCompletion): "/inference/openai/v1/chat/completions",
			},
		},
	}

	action, err := provider.OnRequestBody(newMapCtx(), ApiNameEmbeddings, []byte(`{"model":"bge-m3"}`))
	assert.Equal(t, types.ActionContinue, action)
	require.Error(t, err)
	assert.Equal(t, errUnsupportedApiName, err)
}

func TestValidateOpencodeDomain(t *testing.T) {
	cases := []struct {
		domain  string
		wantErr bool
	}{
		{"", false},
		{"opencode.ai", false},
		{"opencode.internal:8443", false},
		{"https://opencode.ai", true},
		{"opencode.ai/inference", true},
		{"opencode.ai?x=1", true},
		{"opencode.ai#fragment", true},
		{"user@opencode.ai", true},
		{"opencode.ai:", true},
		{"opencode.ai:0", true},
		{"opencode.ai:65536", true},
		{"opencode.ai:abc", true},
		{".opencode.ai", true},
		{"opencode ai", true},
	}

	for _, c := range cases {
		t.Run(c.domain, func(t *testing.T) {
			err := validateOpencodeDomain(c.domain)
			if c.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestNormalizeOpencodeBasePath(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"", "/inference/openai/v1"},
		{"   ", "/inference/openai/v1"},
		{"/inference/openai/v1", "/inference/openai/v1"},
		{"/inference/openai/v1/", "/inference/openai/v1"},
		{"inference/openai/v1/", "/inference/openai/v1"},
		{"/custom/openai/v1", "/custom/openai/v1"},
	}

	for _, c := range cases {
		t.Run(c.input, func(t *testing.T) {
			assert.Equal(t, c.expected, normalizeOpencodeBasePath(c.input))
		})
	}
}

func TestOpenCodeProvider_ConfiguredDomain(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		provider := &opencodeProvider{}
		assert.Equal(t, "opencode.ai", provider.configuredDomain())
	})
	t.Run("custom", func(t *testing.T) {
		provider := &opencodeProvider{config: ProviderConfig{opencodeDomain: "opencode.internal"}}
		assert.Equal(t, "opencode.internal", provider.configuredDomain())
	})
	t.Run("trims_whitespace", func(t *testing.T) {
		provider := &opencodeProvider{config: ProviderConfig{opencodeDomain: " opencode.internal "}}
		assert.Equal(t, "opencode.internal", provider.configuredDomain())
	})
}

func TestOpencodeProviderRegistration(t *testing.T) {
	assert.Equal(t, "opencode", providerTypeOpenCode)
	_, ok := providerInitializers[providerTypeOpenCode]
	assert.True(t, ok)
}
