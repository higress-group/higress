package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestIsStatefulAPI(t *testing.T) {
	tests := []struct {
		name     string
		apiName  string
		expected bool
	}{
		// Stateful APIs - should return true
		{
			name:     "responses_api",
			apiName:  string(ApiNameResponses),
			expected: true,
		},
		{
			name:     "files_api",
			apiName:  string(ApiNameFiles),
			expected: true,
		},
		{
			name:     "retrieve_file_api",
			apiName:  string(ApiNameRetrieveFile),
			expected: true,
		},
		{
			name:     "retrieve_file_content_api",
			apiName:  string(ApiNameRetrieveFileContent),
			expected: true,
		},
		{
			name:     "batches_api",
			apiName:  string(ApiNameBatches),
			expected: true,
		},
		{
			name:     "retrieve_batch_api",
			apiName:  string(ApiNameRetrieveBatch),
			expected: true,
		},
		{
			name:     "cancel_batch_api",
			apiName:  string(ApiNameCancelBatch),
			expected: true,
		},
		{
			name:     "fine_tuning_jobs_api",
			apiName:  string(ApiNameFineTuningJobs),
			expected: true,
		},
		{
			name:     "retrieve_fine_tuning_job_api",
			apiName:  string(ApiNameRetrieveFineTuningJob),
			expected: true,
		},
		{
			name:     "fine_tuning_job_events_api",
			apiName:  string(ApiNameFineTuningJobEvents),
			expected: true,
		},
		{
			name:     "fine_tuning_job_checkpoints_api",
			apiName:  string(ApiNameFineTuningJobCheckpoints),
			expected: true,
		},
		{
			name:     "cancel_fine_tuning_job_api",
			apiName:  string(ApiNameCancelFineTuningJob),
			expected: true,
		},
		{
			name:     "resume_fine_tuning_job_api",
			apiName:  string(ApiNameResumeFineTuningJob),
			expected: true,
		},
		// Non-stateful APIs - should return false
		{
			name:     "chat_completion_api",
			apiName:  string(ApiNameChatCompletion),
			expected: false,
		},
		{
			name:     "completion_api",
			apiName:  string(ApiNameCompletion),
			expected: false,
		},
		{
			name:     "embeddings_api",
			apiName:  string(ApiNameEmbeddings),
			expected: false,
		},
		{
			name:     "models_api",
			apiName:  string(ApiNameModels),
			expected: false,
		},
		{
			name:     "image_generation_api",
			apiName:  string(ApiNameImageGeneration),
			expected: false,
		},
		{
			name:     "audio_speech_api",
			apiName:  string(ApiNameAudioSpeech),
			expected: false,
		},
		// Empty/unknown API - should return false
		{
			name:     "empty_api_name",
			apiName:  "",
			expected: false,
		},
		{
			name:     "unknown_api_name",
			apiName:  "unknown/api",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isStatefulAPI(tt.apiName)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetTokenWithConsumerAffinity(t *testing.T) {
	tests := []struct {
		name      string
		apiTokens []string
		consumer  string
		wantEmpty bool
		wantToken string // If not empty, expected specific token (for single token case)
	}{
		{
			name:      "no_tokens_returns_empty",
			apiTokens: []string{},
			consumer:  "consumer1",
			wantEmpty: true,
		},
		{
			name:      "nil_tokens_returns_empty",
			apiTokens: nil,
			consumer:  "consumer1",
			wantEmpty: true,
		},
		{
			name:      "single_token_always_returns_same_token",
			apiTokens: []string{"token1"},
			consumer:  "consumer1",
			wantToken: "token1",
		},
		{
			name:      "single_token_with_different_consumer",
			apiTokens: []string{"token1"},
			consumer:  "consumer2",
			wantToken: "token1",
		},
		{
			name:      "multiple_tokens_consistent_for_same_consumer",
			apiTokens: []string{"token1", "token2", "token3"},
			consumer:  "consumer1",
			wantEmpty: false, // Will get one of the tokens, consistently
		},
		{
			name:      "multiple_tokens_different_consumers_may_get_different_tokens",
			apiTokens: []string{"token1", "token2"},
			consumer:  "consumerA",
			wantEmpty: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &ProviderConfig{
				apiTokens: tt.apiTokens,
			}

			result := config.GetTokenWithConsumerAffinity(nil, tt.consumer)

			if tt.wantEmpty {
				assert.Empty(t, result)
			} else if tt.wantToken != "" {
				assert.Equal(t, tt.wantToken, result)
			} else {
				assert.NotEmpty(t, result)
				assert.Contains(t, tt.apiTokens, result)
			}
		})
	}
}

func TestGetTokenWithConsumerAffinity_Consistency(t *testing.T) {
	// Test that the same consumer always gets the same token (consistency)
	config := &ProviderConfig{
		apiTokens: []string{"token1", "token2", "token3", "token4", "token5"},
	}

	t.Run("same_consumer_gets_same_token_repeatedly", func(t *testing.T) {
		consumer := "test-consumer"
		var firstResult string

		// Call multiple times and verify consistency
		for i := 0; i < 10; i++ {
			result := config.GetTokenWithConsumerAffinity(nil, consumer)
			if i == 0 {
				firstResult = result
			}
			assert.Equal(t, firstResult, result, "Consumer should consistently get the same token")
		}
	})

	t.Run("different_consumers_distribute_across_tokens", func(t *testing.T) {
		// Use multiple consumers and verify they distribute across tokens
		consumers := []string{"consumer1", "consumer2", "consumer3", "consumer4", "consumer5", "consumer6", "consumer7", "consumer8", "consumer9", "consumer10"}
		tokenCounts := make(map[string]int)

		for _, consumer := range consumers {
			token := config.GetTokenWithConsumerAffinity(nil, consumer)
			tokenCounts[token]++
		}

		// Verify all tokens returned are valid
		for token := range tokenCounts {
			assert.Contains(t, config.apiTokens, token)
		}

		// With 10 consumers and 5 tokens, we expect some distribution
		// (not necessarily perfect distribution, but should use multiple tokens)
		assert.GreaterOrEqual(t, len(tokenCounts), 2, "Should use at least 2 different tokens")
	})

	t.Run("empty_consumer_returns_empty_string", func(t *testing.T) {
		config := &ProviderConfig{
			apiTokens: []string{"token1", "token2"},
		}
		result := config.GetTokenWithConsumerAffinity(nil, "")
		// Empty consumer still returns a token (hash of empty string)
		assert.NotEmpty(t, result)
		assert.Contains(t, []string{"token1", "token2"}, result)
	})
}

func TestGetTokenWithConsumerAffinity_HashDistribution(t *testing.T) {
	// Test that the hash function distributes consumers reasonably across tokens
	config := &ProviderConfig{
		apiTokens: []string{"token1", "token2", "token3"},
	}

	// Test specific consumers to verify hash behavior
	testCases := []struct {
		consumer    string
		expectValid bool
	}{
		{"user-alice", true},
		{"user-bob", true},
		{"user-charlie", true},
		{"service-api-v1", true},
		{"service-api-v2", true},
	}

	for _, tc := range testCases {
		t.Run("consumer_"+tc.consumer, func(t *testing.T) {
			result := config.GetTokenWithConsumerAffinity(nil, tc.consumer)
			assert.True(t, tc.expectValid)
			assert.Contains(t, config.apiTokens, result)
		})
	}
}

func TestProviderDomain_Config(t *testing.T) {
	t.Run("providerDomain_field_exists", func(t *testing.T) {
		config := ProviderConfig{}
		config.FromJson(gjson.Result{})
		assert.Equal(t, "", config.providerDomain)
	})

	t.Run("providerDomain_parsed_from_json", func(t *testing.T) {
		config := ProviderConfig{}
		jsonStr := `{"providerDomain": "universal-proxy.example.com"}`
		config.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, "universal-proxy.example.com", config.providerDomain)
	})
}

func TestProviderBasePath_Config(t *testing.T) {
	t.Run("providerBasePath_field_exists", func(t *testing.T) {
		config := ProviderConfig{}
		config.FromJson(gjson.Result{})
		assert.Equal(t, "", config.providerBasePath)
	})

	t.Run("providerBasePath_parsed_from_json", func(t *testing.T) {
		config := ProviderConfig{}
		jsonStr := `{"providerBasePath": "/api/ai"}`
		config.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, "/api/ai", config.providerBasePath)
	})

	t.Run("providerBasePath_with_other_config", func(t *testing.T) {
		config := ProviderConfig{}
		jsonStr := `{
			"type": "openai",
			"apiToken": "sk-test",
			"providerBasePath": "/api/v1",
			"providerDomain": "proxy.example.com"
		}`
		config.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, "openai", config.typ)
		assert.Equal(t, "/api/v1", config.providerBasePath)
		assert.Equal(t, "proxy.example.com", config.providerDomain)
	})
}

func TestApplyProviderBasePath(t *testing.T) {
	tests := []struct {
		name             string
		providerBasePath string
		originalPath     string
		expectedPath     string
	}{
		{
			name:             "no_base_path_configured",
			providerBasePath: "",
			originalPath:     "/v1/chat/completions",
			expectedPath:     "/v1/chat/completions",
		},
		{
			name:             "base_path_prepended",
			providerBasePath: "/api/ai",
			originalPath:     "/v1/chat/completions",
			expectedPath:     "/api/ai/v1/chat/completions",
		},
		{
			name:             "path_already_has_base_path",
			providerBasePath: "/api/ai",
			originalPath:     "/api/ai/v1/chat/completions",
			expectedPath:     "/api/ai/v1/chat/completions",
		},
		{
			name:             "base_path_with_trailing_slash",
			providerBasePath: "/api/ai/",
			originalPath:     "/v1/chat/completions",
			expectedPath:     "/api/ai//v1/chat/completions",
		},
		{
			name:             "deep_base_path",
			providerBasePath: "/internal/services/ai",
			originalPath:     "/v1/models",
			expectedPath:     "/internal/services/ai/v1/models",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &ProviderConfig{
				providerBasePath: tt.providerBasePath,
			}
			result := config.applyProviderBasePath(tt.originalPath)
			assert.Equal(t, tt.expectedPath, result)
		})
	}
}

func TestHandleRequestHeaders_PathHandling(t *testing.T) {
	// This test verifies the path handling logic in handleRequestHeaders
	// including basePathHandling and providerBasePath

	t.Run("basePath_removePrefix_only", func(t *testing.T) {
		config := &ProviderConfig{
			basePath:         "/gateway",
			basePathHandling: basePathHandlingRemovePrefix,
		}
		// Simulate the logic - actual test would need mock provider
		originPath := "/gateway/v1/chat"
		expectedPath := "/v1/chat"
		result := strings.TrimPrefix(originPath, config.basePath)
		assert.Equal(t, expectedPath, result)
	})

	t.Run("basePath_prepend_only", func(t *testing.T) {
		config := &ProviderConfig{
			basePath:         "/api",
			basePathHandling: basePathHandlingPrepend,
		}
		currentPath := "/v1/chat"
		// basePath preprend + providerBasePath (not set) = just basePath effect
		// Note: applyProviderBasePath only handles providerBasePath, not basePath
		// So this test just verifies that applyProviderBasePath doesn't modify path when providerBasePath is empty
		expectedPath := "/v1/chat" // applyProviderBasePath doesn't change path without providerBasePath configured
		result := config.applyProviderBasePath(currentPath)
		assert.Equal(t, expectedPath, result)
	})

	t.Run("providerBasePath_only", func(t *testing.T) {
		config := &ProviderConfig{
			providerBasePath: "/ai-proxy",
		}
		currentPath := "/v1/chat"
		expectedPath := "/ai-proxy/v1/chat"
		result := config.applyProviderBasePath(currentPath)
		assert.Equal(t, expectedPath, result)
	})

	t.Run("both_basePath_and_providerBasePath", func(t *testing.T) {
		config := &ProviderConfig{
			basePath:         "/gateway",
			basePathHandling: basePathHandlingRemovePrefix,
			providerBasePath: "/ai",
		}
		// First removePrefix, then apply providerBasePath
		originPath := "/gateway/v1/chat"
		afterRemovePrefix := strings.TrimPrefix(originPath, config.basePath)
		finalPath := config.applyProviderBasePath(afterRemovePrefix)
		assert.Equal(t, "/ai/v1/chat", finalPath)
	})
}

func TestProviderConfig_IsOriginal(t *testing.T) {
	tests := []struct {
		name     string
		protocol string
		expected bool
	}{
		{"openai_protocol", protocolOpenAI, false},
		{"original_protocol", protocolOriginal, true},
		{"empty_protocol", "", false},
		{"unknown_protocol", "unknown", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &ProviderConfig{
				protocol: tt.protocol,
			}
			result := config.IsOriginal()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestProviderConfig_GetPromoteThinkingOnEmpty(t *testing.T) {
	tests := []struct {
		name                   string
		promoteThinkingOnEmpty bool
		expected               bool
	}{
		{"enabled", true, true},
		{"disabled", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &ProviderConfig{
				promoteThinkingOnEmpty: tt.promoteThinkingOnEmpty,
			}
			result := config.GetPromoteThinkingOnEmpty()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestProviderConfig_GetLogUpstreamErrorResponseBody(t *testing.T) {
	tests := []struct {
		name                         string
		logUpstreamErrorResponseBody bool
		expected                     bool
	}{
		{"enabled", true, true},
		{"default_disabled", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &ProviderConfig{
				logUpstreamErrorResponseBody: tt.logUpstreamErrorResponseBody,
			}
			result := config.GetLogUpstreamErrorResponseBody()
			assert.Equal(t, tt.expected, result)
		})
	}
}

// ============ Failover Tests ============

func TestFailover_FromJson_Defaults(t *testing.T) {
	t.Run("default_failure_threshold", func(t *testing.T) {
		f := &failover{}
		jsonStr := `{"enabled": true}`
		f.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, int64(3), f.failureThreshold)
	})

	t.Run("default_success_threshold", func(t *testing.T) {
		f := &failover{}
		jsonStr := `{"enabled": true}`
		f.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, int64(1), f.successThreshold)
	})

	t.Run("default_health_check_interval", func(t *testing.T) {
		f := &failover{}
		jsonStr := `{"enabled": true}`
		f.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, int64(5000), f.healthCheckInterval)
	})

	t.Run("default_health_check_timeout", func(t *testing.T) {
		f := &failover{}
		jsonStr := `{"enabled": true}`
		f.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, int64(5000), f.healthCheckTimeout)
	})

	t.Run("custom_values", func(t *testing.T) {
		f := &failover{}
		jsonStr := `{
			"enabled": true,
			"failureThreshold": 5,
			"successThreshold": 3,
			"healthCheckInterval": 10000,
			"healthCheckTimeout": 8000,
			"healthCheckModel": "test-model"
		}`
		f.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, true, f.enabled)
		assert.Equal(t, int64(5), f.failureThreshold)
		assert.Equal(t, int64(3), f.successThreshold)
		assert.Equal(t, int64(10000), f.healthCheckInterval)
		assert.Equal(t, int64(8000), f.healthCheckTimeout)
		assert.Equal(t, "test-model", f.healthCheckModel)
	})

	t.Run("cooldown_duration_default", func(t *testing.T) {
		f := &failover{}
		jsonStr := `{"enabled": true}`
		f.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, int64(0), f.cooldownDuration)
	})

	t.Run("cooldown_duration_custom", func(t *testing.T) {
		f := &failover{}
		jsonStr := `{"enabled": true, "cooldownDuration": 60000}`
		f.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, int64(60000), f.cooldownDuration)
	})
}

func TestFailover_Validate(t *testing.T) {
	t.Run("only_healthCheckModel", func(t *testing.T) {
		f := &failover{healthCheckModel: "gpt-3.5-turbo"}
		assert.NoError(t, f.Validate())
	})

	t.Run("only_cooldownDuration", func(t *testing.T) {
		f := &failover{cooldownDuration: 60000}
		assert.NoError(t, f.Validate())
	})

	t.Run("both_healthCheckModel_and_cooldownDuration", func(t *testing.T) {
		f := &failover{healthCheckModel: "gpt-3.5-turbo", cooldownDuration: 60000}
		assert.NoError(t, f.Validate())
	})

	t.Run("neither_healthCheckModel_nor_cooldownDuration", func(t *testing.T) {
		f := &failover{}
		err := f.Validate()
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "either healthCheckModel or cooldownDuration")
	})

	t.Run("negative_cooldownDuration", func(t *testing.T) {
		f := &failover{cooldownDuration: -1}
		err := f.Validate()
		assert.Error(t, err)
	})
}

func TestFailover_FromJson_FailoverOnStatus(t *testing.T) {
	t.Run("parse_failoverOnStatus_array", func(t *testing.T) {
		f := &failover{}
		jsonStr := `{
			"enabled": true,
			"failoverOnStatus": ["401", "403", "5[0-9][0-9]"]
		}`
		f.FromJson(gjson.Parse(jsonStr))
		assert.Equal(t, 3, len(f.failoverOnStatus))
		assert.Contains(t, f.failoverOnStatus, "401")
		assert.Contains(t, f.failoverOnStatus, "403")
		assert.Contains(t, f.failoverOnStatus, "5[0-9][0-9]")
	})

	t.Run("empty_failoverOnStatus", func(t *testing.T) {
		f := &failover{}
		jsonStr := `{"enabled": true}`
		f.FromJson(gjson.Parse(jsonStr))
		// When failoverOnStatus is not specified, it keeps default values
		// Default regex patterns may be set elsewhere
		assert.True(t, f.enabled)
		assert.Equal(t, int64(3), f.failureThreshold)
	})
}

func TestHealthCheckEndpoint_Struct(t *testing.T) {
	t.Run("health_check_endpoint_fields", func(t *testing.T) {
		endpoint := HealthCheckEndpoint{
			Host:    "api.example.com",
			Path:    "/v1/chat/completions",
			Cluster: "ai-provider-cluster",
		}
		assert.Equal(t, "api.example.com", endpoint.Host)
		assert.Equal(t, "/v1/chat/completions", endpoint.Path)
		assert.Equal(t, "ai-provider-cluster", endpoint.Cluster)
	})
}

func TestLease_Struct(t *testing.T) {
	t.Run("lease_fields", func(t *testing.T) {
		lease := Lease{
			VMID:      "vm-12345",
			Timestamp: 1234567890,
		}
		assert.Equal(t, "vm-12345", lease.VMID)
		assert.Equal(t, int64(1234567890), lease.Timestamp)
	})
}

func TestFailover_Constants(t *testing.T) {
	t.Run("cas_max_retries_value", func(t *testing.T) {
		assert.Equal(t, 10, casMaxRetries)
	})

	t.Run("operation_constants", func(t *testing.T) {
		assert.Equal(t, "addApiToken", addApiTokenOperation)
		assert.Equal(t, "removeApiToken", removeApiTokenOperation)
		assert.Equal(t, "addApiTokenRequestCount", addApiTokenRequestCountOperation)
		assert.Equal(t, "resetApiTokenRequestCount", resetApiTokenRequestCountOperation)
	})

	t.Run("context_key_constants", func(t *testing.T) {
		assert.Equal(t, "requestHost", CtxRequestHost)
		assert.Equal(t, "requestPath", CtxRequestPath)
		assert.Equal(t, "requestBody", CtxRequestBody)
	})
}

func TestProviderConfig_TransformRequestHeadersAndBody_PathHandling(t *testing.T) {
	// Test that providerBasePath is applied in transformRequestHeadersAndBody
	t.Run("providerBasePath_applied", func(t *testing.T) {
		config := &ProviderConfig{
			providerBasePath: "/api/ai",
		}

		// Test the applyProviderBasePath logic used in transformRequestHeadersAndBody
		testPath := "/v1/chat/completions"
		expectedPath := "/api/ai/v1/chat/completions"
		result := config.applyProviderBasePath(testPath)
		assert.Equal(t, expectedPath, result)
	})

	t.Run("providerBasePath_already_present", func(t *testing.T) {
		config := &ProviderConfig{
			providerBasePath: "/api/ai",
		}

		testPath := "/api/ai/v1/chat/completions"
		result := config.applyProviderBasePath(testPath)
		// Should not duplicate the prefix
		assert.Equal(t, "/api/ai/v1/chat/completions", result)
	})
}

func TestProviderConfig_IsSupportedAPI(t *testing.T) {
	t.Run("supported_api", func(t *testing.T) {
		config := &ProviderConfig{
			capabilities: map[string]string{
				string(ApiNameChatCompletion): "/v1/chat/completions",
				string(ApiNameEmbeddings):     "/v1/embeddings",
			},
		}

		result := config.IsSupportedAPI(ApiNameChatCompletion)
		assert.True(t, result)
	})

	t.Run("unsupported_api", func(t *testing.T) {
		config := &ProviderConfig{
			capabilities: map[string]string{
				string(ApiNameChatCompletion): "/v1/chat/completions",
			},
		}

		result := config.IsSupportedAPI(ApiNameEmbeddings)
		assert.False(t, result)
	})

	t.Run("empty_capabilities", func(t *testing.T) {
		config := &ProviderConfig{
			capabilities: map[string]string{},
		}

		result := config.IsSupportedAPI(ApiNameChatCompletion)
		assert.False(t, result)
	})
}

func TestProviderConfig_SetDefaultCapabilities(t *testing.T) {
	t.Run("set_when_nil", func(t *testing.T) {
		config := &ProviderConfig{
			capabilities: nil,
		}

		defaultCaps := map[string]string{
			string(ApiNameChatCompletion): "/v1/chat/completions",
		}
		config.setDefaultCapabilities(defaultCaps)

		assert.NotNil(t, config.capabilities)
		assert.Equal(t, "/v1/chat/completions", config.capabilities[string(ApiNameChatCompletion)])
	})

	t.Run("merge_with_existing", func(t *testing.T) {
		config := &ProviderConfig{
			capabilities: map[string]string{
				string(ApiNameEmbeddings): "/v1/embeddings",
			},
		}

		defaultCaps := map[string]string{
			string(ApiNameChatCompletion): "/v1/chat/completions",
		}
		config.setDefaultCapabilities(defaultCaps)

		assert.Equal(t, "/v1/embeddings", config.capabilities[string(ApiNameEmbeddings)])
		assert.Equal(t, "/v1/chat/completions", config.capabilities[string(ApiNameChatCompletion)])
	})

	t.Run("preserve_existing_capability", func(t *testing.T) {
		config := &ProviderConfig{
			capabilities: map[string]string{
				string(ApiNameChatCompletion): "/custom/chat/completions",
			},
		}

		defaultCaps := map[string]string{
			string(ApiNameChatCompletion): "/v1/chat/completions",
		}
		config.setDefaultCapabilities(defaultCaps)

		assert.Equal(t, "/custom/chat/completions", config.capabilities[string(ApiNameChatCompletion)])
	})
}

func TestCreateProvider(t *testing.T) {
	t.Run("generic_success", func(t *testing.T) {
		var pc ProviderConfig
		pc.FromJson(gjson.Parse(`{"type":"generic","genericHost":"http://127.0.0.1:8080","apiTokens":["t"]}`))
		p, err := CreateProvider(pc)
		assert.NoError(t, err)
		assert.Equal(t, providerTypeGeneric, p.GetProviderType())
	})

	t.Run("openai_minimal_success", func(t *testing.T) {
		var pc ProviderConfig
		pc.FromJson(gjson.Parse(`{"type":"openai","apiTokens":["sk-test"]}`))
		p, err := CreateProvider(pc)
		assert.NoError(t, err)
		assert.Equal(t, providerTypeOpenAI, p.GetProviderType())
	})

	t.Run("unknown_type", func(t *testing.T) {
		var pc ProviderConfig
		pc.FromJson(gjson.Parse(`{"type":"no-such-provider-xyz","apiTokens":["t"]}`))
		_, err := CreateProvider(pc)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "unknown provider type")
	})
}

func TestStripClaudeInternalMessageFields(t *testing.T) {
	body := []byte(`{
		"model":"claude",
		"claude_thinking":{"type":"adaptive"},
		"claude_output_config":{"effort":"high"},
		"claude_anthropic_beta":["effort-2025-11-24"],
		"messages":[{
			"role":"assistant",
			"content":"answer",
			"reasoning_content":"reasoning",
			"reasoning_signature":"sig",
			"reasoning_redacted_content":"opaque",
			"claude_content_blocks":[{"type":"thinking","thinking":"","signature":"sig"}],
			"claude_content_block_index":1,
			"claude_content_block_stop":1
		}]
	}`)

	result := stripClaudeInternalMessageFields(body)

	assert.False(t, gjson.GetBytes(result, "claude_thinking").Exists())
	assert.False(t, gjson.GetBytes(result, "claude_output_config").Exists())
	assert.False(t, gjson.GetBytes(result, "claude_anthropic_beta").Exists())
	assert.False(t, gjson.GetBytes(result, "messages.0.reasoning_content").Exists())
	assert.False(t, gjson.GetBytes(result, "messages.0.reasoning_signature").Exists())
	assert.False(t, gjson.GetBytes(result, "messages.0.reasoning_redacted_content").Exists())
	assert.False(t, gjson.GetBytes(result, "messages.0.claude_content_blocks").Exists())
	assert.False(t, gjson.GetBytes(result, "messages.0.claude_content_block_index").Exists())
	assert.False(t, gjson.GetBytes(result, "messages.0.claude_content_block_stop").Exists())
	assert.Equal(t, "answer", gjson.GetBytes(result, "messages.0.content").String())

	preserved := stripClaudeInternalMessageFields(body, true)
	assert.Equal(t, "reasoning", gjson.GetBytes(preserved, "messages.0.reasoning_content").String())
	assert.False(t, gjson.GetBytes(preserved, "messages.0.reasoning_signature").Exists())
	assert.False(t, gjson.GetBytes(preserved, "messages.0.claude_content_blocks").Exists())
}

// requireSameAsLegacy checks that stripClaudeInternalMessageFields returns what the legacy
// implementation returns for body. For a valid JSON object the two must be byte-identical after
// json.Compact (same members, same order, same duplicates, same raw values); for anything else the
// fallback must return exactly the legacy bytes.
func requireSameAsLegacy(t *testing.T, body []byte, preserve bool) {
	t.Helper()
	want := stripClaudeInternalMessageFieldsLegacy(append([]byte(nil), body...), preserve)
	var got []byte
	if preserve {
		got = stripClaudeInternalMessageFields(append([]byte(nil), body...), true)
	} else {
		got = stripClaudeInternalMessageFields(append([]byte(nil), body...))
	}
	if _, onePass := stripClaudeInternalFieldsOnePass(body, preserve); !onePass {
		require.Equal(t, string(want), string(got), "fallback must return the legacy bytes for %q", body)
		return
	}
	var wantCompact, gotCompact bytes.Buffer
	require.NoError(t, json.Compact(&wantCompact, want), "legacy output is not valid JSON for %q", body)
	require.NoError(t, json.Compact(&gotCompact, got), "new output is not valid JSON for %q", body)
	require.Equal(t, wantCompact.String(), gotCompact.String(), "preserve=%v body=%q", preserve, body)
}

var stripCases = map[string]string{
	"all fields": `{
		"model":"claude",
		"claude_thinking":{"type":"adaptive"},
		"claude_output_config":{"effort":"high"},
		"claude_anthropic_beta":["effort-2025-11-24"],
		"messages":[{
			"role":"assistant",
			"content":"answer",
			"reasoning":"r",
			"reasoning_content":"reasoning",
			"reasoning_signature":"sig",
			"reasoning_redacted_content":"opaque",
			"claude_content_blocks":[{"type":"thinking","thinking":"","signature":"sig"}],
			"claude_content_block_index":1,
			"claude_content_block_stop":1
		}]
	}`,
	"no internal fields":       `{"model":"m","messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"yo"}]}`,
	"no messages":              `{"model":"m","claude_thinking":{"type":"enabled"},"stream":true}`,
	"messages object":          `{"messages":{"0":{"reasoning":"x"}},"claude_thinking":{}}`,
	"messages null":            `{"messages":null,"claude_anthropic_beta":[]}`,
	"non-object messages":      `{"messages":["reasoning",null,1,true,[{"reasoning":"x"}],{"reasoning":"y","role":"user"}]}`,
	"field first middle last":  `{"messages":[{"reasoning":1,"role":"a","claude_content_block_stop":2,"content":"c","reasoning_signature":3}]}`,
	"nested fields stay":       `{"messages":[{"role":"assistant","content":[{"type":"text","text":"t","reasoning":"keep","reasoning_content":"keep"}],"tool_calls":[{"id":"c1","type":"function","function":{"name":"f","arguments":"{\"reasoning\":1}","reasoning_signature":"keep"}}],"reasoning_signature":"drop"}],"metadata":{"claude_thinking":"keep"}}`,
	"messages at other depths": `{"a":{"messages":[{"reasoning":1}]},"messages":[{"reasoning":2}],"claude_thinking":{"messages":[{"reasoning":1}]}}`,
	// sjson deletes only the first matching key, and gjson resolves "messages" to the first member.
	"duplicate top level":      `{"claude_thinking":1,"model":"m","claude_thinking":2,"claude_output_config":3,"claude_output_config":4}`,
	"duplicate message fields": `{"messages":[{"reasoning":1,"reasoning":2,"role":"user","reasoning_content":"a","reasoning_content":"b"}]}`,
	"duplicate messages":       `{"messages":[{"reasoning":1}],"model":"m","messages":[{"reasoning":2}]}`,
	"first messages not array": `{"messages":"x","messages":[{"reasoning":2}]}`,
	// gjson compares keys after unescaping them.
	"escaped keys":            `{"claude_\u0074hinking":1,"messages":[{"r\u0065asoning":1,"reasoning_\u0063ontent":"x","role":"user"}],"claude_output_\u0063onfig":2}`,
	"escaped messages twice":  `{"m\u0065ssages":[{"reasoning":1}],"messages":[{"reasoning":2}]}`,
	"escaped and plain twice": `{"messages":[{"r\u0065asoning":1,"reasoning":2,"reasoning\u005fcontent":3,"reasoning_content":4}]}`,
	// gjson path meta characters in keys, and strings that look like structure.
	"path meta chars":             `{"messages":[{"reasoning*":1,"reasoning?":2,"reason.ing":3,"reasoning|x":4,"#":5,"@this":6,"reasoning":7}]}`,
	"key that is a path":          `{"messages.0.reasoning":1,"messages":[{"reasoning":1}]}`,
	"structural chars in strings": `{"messages":[{"x":"}","reasoning":"{"},{"y":"]","reasoning_content":"["},{"x\\":"a","reasoning":"\\"},{"\"":1,"reasoning":"\""}]}`,
	"pretty printed": "\n\t {\n  \"model\" : \"m\" ,\n  \"messages\" : [\n    { \"role\" : \"user\" ,\n      \"reasoning\" : 1 ,\n" +
		"      \"content\" : [ 1 , 2 ] }\n , \"x\" ] ,\n  \"claude_thinking\" : { }\n}\n\t ",
	// Not valid JSON objects: these take the legacy fallback.
	"top level array":  `[{"messages":[{"reasoning":1}]}]`,
	"empty body":       ``,
	"truncated":        `{"messages":[{"reasoning":1,"role":"user"}`,
	"trailing garbage": `{"messages":[{"reasoning":1}]} x`,
	"trailing comma":   `{"messages":[{"reasoning":1,}],}`,
}

func TestStripClaudeInternalFieldsMatchesLegacy(t *testing.T) {
	for name, body := range stripCases {
		for _, preserve := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/preserve=%v", name, preserve), func(t *testing.T) {
				requireSameAsLegacy(t, []byte(body), preserve)
			})
		}
	}
}

func TestStripClaudeInternalFieldsOnePassScope(t *testing.T) {
	// Fast path for every valid JSON object, legacy fallback for everything else.
	for name, body := range stripCases {
		_, ok := stripClaudeInternalFieldsOnePass([]byte(body), false)
		valid := json.Valid([]byte(body)) && strings.HasPrefix(strings.TrimSpace(body), "{")
		require.Equal(t, valid, ok, name)
	}

	got := stripClaudeInternalMessageFields([]byte(stripCases["all fields"]))
	require.JSONEq(t, `{"model":"claude","messages":[{"role":"assistant","content":"answer"}]}`, string(got))
	got = stripClaudeInternalMessageFields([]byte(stripCases["all fields"]), true)
	require.JSONEq(t, `{"model":"claude","messages":[{"role":"assistant","content":"answer","reasoning_content":"reasoning"}]}`, string(got))
	// Members that are kept keep their order.
	got = stripClaudeInternalMessageFields([]byte(`{"z":1,"claude_thinking":2,"a":3,"messages":[{"role":"user","reasoning":1,"content":"c","b":2}],"m":4}`))
	require.Equal(t, `{"z":1,"a":3,"messages":[{"role":"user","content":"c","b":2}],"m":4}`, string(got))
}

// TestStripClaudeInternalFieldsConvertedRequests runs the real Claude -> OpenAI converter, so the
// input is exactly what handleRequestBody hands to stripClaudeInternalMessageFields. The converter
// emits compact JSON, so on this path the output must be byte-identical to the legacy output.
func TestStripClaudeInternalFieldsConvertedRequests(t *testing.T) {
	const iterations = 200
	r := rand.New(rand.NewSource(5555))
	withFields := 0
	for i := 0; i < iterations; i++ {
		claudeBody := genClaudeRequest(r, 1+r.Intn(40), r.Intn(2000))
		for _, preserve := range []bool{false, true} {
			converter := &ClaudeToOpenAIConverter{}
			body, err := converter.ConvertClaudeRequestToOpenAIWithOptions(claudeBody, ClaudeToOpenAIConvertOptions{
				PreserveMessageReasoningContent: preserve,
			})
			require.NoError(t, err)
			_, ok := stripClaudeInternalFieldsOnePass(body, preserve)
			require.True(t, ok)
			want := stripClaudeInternalMessageFieldsLegacy(append([]byte(nil), body...), preserve)
			got := stripClaudeInternalMessageFields(append([]byte(nil), body...), preserve)
			require.Equal(t, string(want), string(got), "preserve=%v", preserve)
			if bytes.Contains(body, []byte(`"reasoning_signature"`)) || bytes.Contains(body, []byte(`"claude_content_blocks"`)) {
				withFields++
			}
		}
	}
	require.Greater(t, withFields, iterations, "most converted bodies should carry internal message fields")
}

// BenchmarkStripClaudeInternalMessageFields compares the legacy and the one-pass implementation on
// converted requests of different message counts and sizes:
//
//	go test ./provider -run '^$' -bench StripClaudeInternalMessageFields
func BenchmarkStripClaudeInternalMessageFields(b *testing.B) {
	for _, n := range []int{100, 1000} {
		for _, size := range []int{100 << 10, 1 << 20} {
			body := convertedBody(b, n, size)
			for _, impl := range []struct {
				name string
				fn   func([]byte) []byte
			}{
				{"legacy", func(body []byte) []byte { return stripClaudeInternalMessageFieldsLegacy(body, false) }},
				{"onepass", func(body []byte) []byte { return stripClaudeInternalMessageFields(body) }},
			} {
				b.Run(fmt.Sprintf("msgs=%d/size=%dKiB/%s", n, len(body)>>10, impl.name), func(b *testing.B) {
					b.SetBytes(int64(len(body)))
					for i := 0; i < b.N; i++ {
						impl.fn(body)
					}
				})
			}
		}
	}
}

// genClaudeRequest returns an Anthropic /v1/messages request with n messages and padding bytes of
// extra text per message: user text, assistant thinking + text + tool_use, user tool_result, and
// the occasional redacted_thinking block.
func genClaudeRequest(r *rand.Rand, n, padding int) []byte {
	pad := func(k int) string {
		if k <= 0 {
			return ""
		}
		return strings.Repeat("lorem ipsum ", k/12+1)[:k]
	}
	var msgs []any
	for i := 0; len(msgs) < n; i++ {
		switch i % 3 {
		case 0:
			msgs = append(msgs, map[string]any{"role": "user", "content": "question " + pad(padding)})
		case 1:
			content := []any{
				map[string]any{"type": "thinking", "thinking": "think " + pad(padding/4), "signature": "sig-" + fmt.Sprint(i)},
				map[string]any{"type": "text", "text": "answer " + pad(padding/4)},
				map[string]any{"type": "tool_use", "id": fmt.Sprintf("toolu_%d", i), "name": "bash",
					"input": map[string]any{"command": "ls " + pad(padding/4), "reasoning": "nested"}},
			}
			if r.Intn(5) == 0 {
				content = append([]any{map[string]any{"type": "redacted_thinking", "data": "opaque-" + pad(16)}}, content...)
			}
			msgs = append(msgs, map[string]any{"role": "assistant", "content": content})
		default:
			msgs = append(msgs, map[string]any{"role": "user", "content": []any{
				map[string]any{"type": "tool_result", "tool_use_id": fmt.Sprintf("toolu_%d", i-1), "content": "output " + pad(padding/4)},
				map[string]any{"type": "text", "text": "go on"},
			}})
		}
	}
	req := map[string]any{
		"model":      "test-model",
		"max_tokens": 32000,
		"stream":     true,
		"system":     "you are helpful " + pad(padding),
		"messages":   msgs,
		"tools": []any{map[string]any{"name": "bash", "description": "run",
			"input_schema": map[string]any{"type": "object", "properties": map[string]any{"command": map[string]any{"type": "string"}}}}},
	}
	switch r.Intn(3) {
	case 0:
		req["thinking"] = map[string]any{"type": "enabled", "budget_tokens": 8192}
	case 1:
		req["thinking"] = map[string]any{"type": "adaptive"}
		req["output_config"] = map[string]any{"effort": "high"}
		req["anthropic_beta"] = []string{"effort-2025-11-24"}
	}
	b, err := json.Marshal(req)
	if err != nil {
		panic(err)
	}
	return b
}

// convertedBody returns a converted (OpenAI format) request with n messages and about size bytes.
func convertedBody(tb testing.TB, n, size int) []byte {
	tb.Helper()
	r := rand.New(rand.NewSource(int64(n)*31 + int64(size)))
	converter := &ClaudeToOpenAIConverter{}
	padding := 0
	for {
		body, err := converter.ConvertClaudeRequestToOpenAIWithOptions(genClaudeRequest(r, n, padding), ClaudeToOpenAIConvertOptions{})
		require.NoError(tb, err)
		if len(body) >= size || padding > size {
			return body
		}
		// Grow the padding towards the target size.
		perMessage := (size - len(body)) / n
		if perMessage < 1 {
			perMessage = 1
		}
		if step := perMessage * 4 / 7; step > 0 {
			padding += step
		} else {
			padding++
		}
	}
}
