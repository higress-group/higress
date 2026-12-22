package provider

import (
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/alibaba/higress/plugins/wasm-go/extensions/ai-proxy/util"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/wrapper"
)

// opencodeProvider is the provider for OpenCode Console's OpenAI-compatible
// inference gateway. Its canonical endpoints live under /inference/openai/v1,
// which already includes the OpenAI version segment.
const (
	opencodeDomain          = "opencode.ai"
	opencodeDefaultBasePath = "/inference/openai/v1"
)

type opencodeProviderInitializer struct{}

func (o *opencodeProviderInitializer) ValidateConfig(config *ProviderConfig) error {
	if len(config.apiTokens) == 0 {
		return errors.New("no apiToken found in provider config")
	}
	for _, token := range config.apiTokens {
		if strings.TrimSpace(token) == "" {
			return errors.New("apiToken must not be blank in provider config")
		}
	}
	if err := validateOpencodeDomain(config.opencodeDomain); err != nil {
		return err
	}
	return nil
}

func (o *opencodeProviderInitializer) DefaultCapabilities() map[string]string {
	return opencodeCapabilities(opencodeDefaultBasePath)
}

func (o *opencodeProviderInitializer) CreateProvider(config ProviderConfig) (Provider, error) {
	config.opencodeBasePath = normalizeOpencodeBasePath(config.opencodeBasePath)
	config.setDefaultCapabilities(opencodeCapabilities(config.opencodeBasePath))
	return &opencodeProvider{
		config:       config,
		contextCache: createContextCache(&config),
	}, nil
}

type opencodeProvider struct {
	config       ProviderConfig
	contextCache *contextCache
}

func (o *opencodeProvider) GetProviderType() string {
	return providerTypeOpenCode
}

func (o *opencodeProvider) OnRequestHeaders(ctx wrapper.HttpContext, apiName ApiName) error {
	if ctxApiName, ok := ctx.GetContext(CtxKeyApiName).(ApiName); ok {
		apiName = ctxApiName
	}
	if apiName == "" || !o.config.isSupportedAPI(apiName) {
		_ = proxywasm.SendHttpResponseWithDetail(http.StatusNotFound, "ai-proxy.opencode.unsupported_api",
			util.CreateHeaders(util.HeaderContentType, util.MimeTypeTextPlain),
			[]byte("unsupported API path for opencode provider"), -1)
		ctx.DontReadRequestBody()
		ctx.DontReadResponseBody()
		return nil
	}
	o.config.handleRequestHeaders(o, ctx, apiName)
	return nil
}

func (o *opencodeProvider) OnRequestBody(ctx wrapper.HttpContext, apiName ApiName, body []byte) (types.Action, error) {
	if !o.config.isSupportedAPI(apiName) {
		return types.ActionContinue, errUnsupportedApiName
	}
	return o.config.handleRequestBody(o, o.contextCache, ctx, apiName, body)
}

func (o *opencodeProvider) TransformRequestHeaders(ctx wrapper.HttpContext, apiName ApiName, headers http.Header) {
	util.OverwriteRequestPathHeaderByCapability(headers, string(apiName), o.config.capabilities)
	util.OverwriteRequestHostHeader(headers, o.configuredDomain())
	util.OverwriteRequestAuthorizationHeader(headers, "Bearer "+o.config.GetApiTokenInUse(ctx))
	// Client headers such as x-opencode-session are left untouched.
	headers.Del("Content-Length")
}

func (o *opencodeProvider) GetApiName(path string) ApiName {
	path, _, _ = strings.Cut(path, "?")
	switch {
	case strings.HasSuffix(path, "/chat/completions"):
		return ApiNameChatCompletion
	case strings.HasSuffix(path, "/responses"):
		return ApiNameResponses
	case strings.HasSuffix(path, "/embeddings"):
		return ApiNameEmbeddings
	case strings.HasSuffix(path, "/models"):
		return ApiNameModels
	default:
		return ""
	}
}

func (o *opencodeProvider) configuredDomain() string {
	domain := strings.TrimSpace(o.config.opencodeDomain)
	if domain == "" {
		return opencodeDomain
	}
	return domain
}

func opencodeCapabilities(basePath string) map[string]string {
	return map[string]string{
		string(ApiNameChatCompletion): basePath + "/chat/completions",
		string(ApiNameResponses):      basePath + "/responses",
		string(ApiNameEmbeddings):     basePath + "/embeddings",
		string(ApiNameModels):         basePath + "/models",
	}
}

func normalizeOpencodeBasePath(basePath string) string {
	basePath = strings.TrimSpace(basePath)
	if basePath == "" {
		return opencodeDefaultBasePath
	}
	if !strings.HasPrefix(basePath, "/") {
		basePath = "/" + basePath
	}
	return strings.TrimRight(basePath, "/")
}

func validateOpencodeDomain(domain string) error {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return nil
	}
	if strings.ContainsAny(domain, "/\\?#@ \t\r\n") {
		return errors.New("invalid opencodeDomain: must be a hostname with optional port")
	}

	host := domain
	if strings.Contains(domain, ":") {
		var port string
		var err error
		host, port, err = net.SplitHostPort(domain)
		if err != nil {
			return errors.New("invalid opencodeDomain: must be a hostname with optional port")
		}
		portNumber, err := strconv.Atoi(port)
		if err != nil || portNumber < 1 || portNumber > 65535 {
			return errors.New("invalid opencodeDomain: port must be between 1 and 65535")
		}
	}

	if host == "" || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return errors.New("invalid opencodeDomain: must be a hostname with optional port")
	}
	for _, r := range host {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '.' {
			continue
		}
		return errors.New("invalid opencodeDomain: must be a hostname with optional port")
	}
	return nil
}
