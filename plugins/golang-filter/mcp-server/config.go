package mcp_server

import (
	"fmt"

	_ "github.com/alibaba/higress/plugins/golang-filter/mcp-server/registry/nacos"
	_ "github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/gorm"
	_ "github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/higress/higress-api"
	_ "github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/higress/higress-ops"
	_ "github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/rag"
	_ "github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/tool-search"
	"github.com/alibaba/higress/plugins/golang-filter/mcp-session/common"
	xds "github.com/cncf/xds/go/xds/type/v3"
	"github.com/envoyproxy/envoy/contrib/golang/common/go/api"
	"google.golang.org/protobuf/types/known/anypb"
)

const (
	Name    = "mcp-server"
	Version = "1.0.0"
)

type SSEServerWrapper struct {
	common.ServerRoute
	BaseServer *common.SSEServer // nil reserves a declared but unavailable route
	// AuthUsername/AuthPassword hold the HTTP Basic credentials required to
	// reach this server. An empty AuthUsername means authentication is disabled.
	AuthUsername string
	AuthPassword string
}

type config struct {
	servers []*SSEServerWrapper
}

func (c *config) Destroy() {
	for _, server := range c.servers {
		if server.BaseServer != nil {
			server.BaseServer.Close()
		}
	}
}

type Parser struct{}

func (p *Parser) Parse(any *anypb.Any, callbacks api.ConfigCallbackHandler) (interface{}, error) {
	configStruct := &xds.TypedStruct{}
	if err := any.UnmarshalTo(configStruct); err != nil {
		return nil, err
	}
	v := configStruct.Value.AsMap()

	conf := &config{
		servers: make([]*SSEServerWrapper, 0),
	}

	serverConfigs, ok := v["servers"].([]interface{})
	if !ok {
		api.LogDebug("No servers are configured")
		return conf, nil
	}

	suffix, _ := v["sse_path_suffix"].(string)
	if suffix == "" {
		// Older controllers did not send a suffix to this filter.
		api.LogWarn("mcp-server: sse_path_suffix is missing or empty, defaulting to /sse. Check the controller version if mcp-session uses a custom suffix")
		suffix = "/sse"
	}
	for index, raw := range serverConfigs {
		entry, _ := raw.(map[string]interface{})
		route, ok := common.ParseServerRoute(entry, suffix)
		if !ok {
			api.LogWarnf("mcp-server: cannot identify route at index %d", index)
			continue
		}

		// Reserve the route before lookup, validation or initialization. A
		// broken server must not fall through to another server or the router.
		wrapper := &SSEServerWrapper{ServerRoute: route}
		conf.servers = append(conf.servers, wrapper)
		if err := wrapper.load(entry); err != nil {
			if route.Path == "/" {
				api.LogErrorf("mcp-server: unavailable root server at index %d, reserving only / and its SSE endpoint", index)
			} else {
				api.LogWarnf("mcp-server: unavailable server at index %d: %v", index, err)
			}
		}
	}
	return conf, nil
}

func (s *SSEServerWrapper) load(entry map[string]any) error {
	serverName, _ := entry["name"].(string)
	serverType, _ := entry["type"].(string)
	if serverName == "" || serverType == "" {
		return fmt.Errorf("server name and type are required")
	}
	server := common.GlobalRegistry.NewServerConfig(serverType)
	if server == nil {
		return fmt.Errorf("server type %s is not registered", serverType)
	}
	innerCfg, _ := entry["config"].(map[string]any)
	if err := server.ParseConfig(innerCfg); err != nil {
		return fmt.Errorf("server %s failed to parse config: %w", serverName, err)
	}
	instance, err := server.NewServer(serverName)
	if err != nil {
		return fmt.Errorf("server %s failed to initialize: %w", serverName, err)
	}
	if instance == nil {
		return fmt.Errorf("server %s returned no instance", serverName)
	}
	s.BaseServer = common.NewSSEServer(instance,
		common.WithSSEEndpoint(s.SSEEndpoint), common.WithMessageEndpoint(s.Path))
	if auth, ok := server.(common.BasicAuthProvider); ok {
		s.AuthUsername, s.AuthPassword = auth.GetBasicAuthCredentials()
	}
	return nil
}

// Prefer the most specific path, including reservations. On a duplicate
// match of equal specificity, an unavailable entry takes precedence.
func (c *config) match(host, path string) *SSEServerWrapper {
	var best *SSEServerWrapper
	for _, s := range c.servers {
		if s.Matches(host, path) && (best == nil || len(s.Path) > len(best.Path) ||
			len(s.Path) == len(best.Path) && s.BaseServer == nil) {
			best = s
		}
	}
	return best
}

func (p *Parser) Merge(parent interface{}, child interface{}) interface{} {
	parentConfig, ok := parent.(*config)
	if !ok || parentConfig == nil {
		return child
	}
	childConfig, ok := child.(*config)
	if !ok || childConfig == nil {
		return parentConfig
	}

	newConfig := *parentConfig
	if childConfig.servers != nil {
		newConfig.servers = childConfig.servers
	}
	return &newConfig
}

func FilterFactory(c interface{}, callbacks api.FilterCallbackHandler) api.StreamFilter {
	conf, ok := c.(*config)
	if !ok {
		panic("unexpected config type")
	}
	return &filter{
		config:    conf,
		callbacks: callbacks,
	}
}
