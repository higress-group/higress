package provider

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-proxy/util"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/wrapper"
)

const (
	cohereDomain = "api.cohere.com"
	// TODO: support more capabilities, upgrade to v2, docs: https://docs.cohere.com/v2/reference/chat
	cohereChatCompletionPath = "/v1/chat"
	cohereRerankPath         = "/v1/rerank"
)

type cohereProviderInitializer struct{}

func (m *cohereProviderInitializer) ValidateConfig(config *ProviderConfig) error {
	if config.apiTokens == nil || len(config.apiTokens) == 0 {
		return errors.New("no apiToken found in provider config")
	}
	return nil
}

func (m *cohereProviderInitializer) DefaultCapabilities() map[string]string {
	return map[string]string{
		string(ApiNameChatCompletion): cohereChatCompletionPath,
		string(ApiNameCohereV1Rerank): cohereRerankPath,
	}
}

func (m *cohereProviderInitializer) CreateProvider(config ProviderConfig) (Provider, error) {
	config.setDefaultCapabilities(m.DefaultCapabilities())
	return &cohereProvider{
		config:       config,
		contextCache: createContextCache(&config),
	}, nil
}

type cohereProvider struct {
	config       ProviderConfig
	contextCache *contextCache
}

type cohereChatMessage struct {
	Role    string `json:"role"`
	Message string `json:"message"`
}

type cohereTextGenRequest struct {
	Preamble    string              `json:"preamble,omitempty"`
	ChatHistory []cohereChatMessage `json:"chat_history,omitempty"`

	Message          string   `json:"message"`
	Model            string   `json:"model,omitempty"`
	Stream           bool     `json:"stream,omitempty"`
	MaxTokens        int      `json:"max_tokens,omitempty"`
	Temperature      float64  `json:"temperature,omitempty"`
	K                int      `json:"k,omitempty"`
	P                float64  `json:"p,omitempty"`
	Seed             int      `json:"seed,omitempty"`
	StopSequences    []string `json:"stop_sequences,omitempty"`
	FrequencyPenalty float64  `json:"frequency_penalty,omitempty"`
	PresencePenalty  float64  `json:"presence_penalty,omitempty"`
}

func (m *cohereProvider) GetProviderType() string {
	return providerTypeCohere
}

func (m *cohereProvider) OnRequestHeaders(ctx wrapper.HttpContext, apiName ApiName) error {
	m.config.handleRequestHeaders(m, ctx, apiName)
	return nil
}

var errCohereMissingUserText = errors.New("cohere chat requires non-empty user text")

func (m *cohereProvider) OnRequestBody(ctx wrapper.HttpContext, apiName ApiName, body []byte) (types.Action, error) {
	if !m.config.isSupportedAPI(apiName) {
		return types.ActionContinue, errUnsupportedApiName
	}
	action, err := m.config.handleRequestBody(m, m.contextCache, ctx, apiName, body)
	if errors.Is(err, errCohereMissingUserText) {
		return types.ActionPause, proxywasm.SendHttpResponseWithDetail(
			http.StatusBadRequest, "ai-proxy.cohere_missing_user_text",
			util.CreateHeaders(util.HeaderContentType, util.MimeTypeTextPlain),
			[]byte(errCohereMissingUserText.Error()), -1,
		)
	}
	return action, err
}

func (m *cohereProvider) buildCohereRequest(origin *chatCompletionRequest) (*cohereTextGenRequest, error) {
	request := &cohereTextGenRequest{
		Model:            origin.Model,
		MaxTokens:        origin.MaxTokens,
		Stream:           origin.Stream,
		Temperature:      origin.Temperature,
		K:                origin.N,
		P:                origin.TopP,
		Seed:             origin.Seed,
		StopSequences:    origin.Stop,
		FrequencyPenalty: origin.FrequencyPenalty,
		PresencePenalty:  origin.PresencePenalty,
	}
	lastUser := -1
	hasTools := false
	var preamble []string
	for i, msg := range origin.Messages {
		if msg.Role == roleTool || len(msg.ToolCalls) > 0 {
			hasTools = true
		}
		switch msg.Role {
		case roleSystem:
			if text := msg.StringContent(); strings.TrimSpace(text) != "" {
				preamble = append(preamble, text)
			}
		case roleUser:
			if text := msg.StringContent(); strings.TrimSpace(text) != "" {
				lastUser = i
				request.Message = text
			}
		}
	}
	if lastUser < 0 {
		return nil, errCohereMissingUserText
	}
	request.Preamble = strings.Join(preamble, "\n\n")
	// The text-only history cannot represent tool calls and their results.
	if hasTools {
		return request, nil
	}
	for _, msg := range origin.Messages[:lastUser] {
		var role string
		switch msg.Role {
		case roleUser:
			role = "USER"
		case roleAssistant:
			role = "CHATBOT"
		default:
			continue
		}
		if text := msg.StringContent(); strings.TrimSpace(text) != "" {
			request.ChatHistory = append(request.ChatHistory, cohereChatMessage{Role: role, Message: text})
		}
	}
	return request, nil
}

func (m *cohereProvider) TransformRequestHeaders(ctx wrapper.HttpContext, apiName ApiName, headers http.Header) {
	util.OverwriteRequestPathHeaderByCapability(headers, string(apiName), m.config.capabilities)
	util.OverwriteRequestHostHeader(headers, cohereDomain)
	util.OverwriteRequestAuthorizationHeader(headers, "Bearer "+m.config.GetApiTokenInUse(ctx))
	headers.Del("Content-Length")
}

func (m *cohereProvider) TransformRequestBody(ctx wrapper.HttpContext, apiName ApiName, body []byte) ([]byte, error) {
	if apiName != ApiNameChatCompletion {
		return m.config.defaultTransformRequestBody(ctx, apiName, body)
	}
	request := &chatCompletionRequest{}
	if err := m.config.parseRequestAndMapModel(ctx, request, body); err != nil {
		return nil, err
	}

	cohereRequest, err := m.buildCohereRequest(request)
	if err != nil {
		return nil, err
	}
	return json.Marshal(cohereRequest)
}

func (m *cohereProvider) GetApiName(path string) ApiName {
	if strings.Contains(path, cohereChatCompletionPath) {
		return ApiNameChatCompletion
	}
	return ""
}
