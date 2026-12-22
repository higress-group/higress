package common

import "strings"

// BuiltinSSEState belongs to the current Envoy stream. The session filter
// records the requested path and only starts streaming after mcp-server has
// checked the loaded server and its credentials.
const (
	BuiltinSSEState    = "higress.mcp.builtin_sse"
	BuiltinSSEAccepted = "accepted"
)

// ServerRoute contains no server credentials. Both filters must agree on the
// ownership of a request even when server initialization failed.
type ServerRoute struct {
	Path  string
	Hosts []HostMatcher
}

func ParseServerRoute(entry map[string]any) (ServerRoute, bool) {
	path, _ := entry["path"].(string)
	if !strings.HasPrefix(path, "/") {
		return ServerRoute{}, false
	}
	route := ServerRoute{Path: path}
	domains, ok := entry["domain_list"].([]any)
	if !ok && entry["domain_list"] != nil {
		return ServerRoute{}, false
	}
	if len(domains) == 0 {
		route.Hosts = []HostMatcher{ParseHostPattern("*")}
	} else {
		for _, raw := range domains {
			if domain, ok := raw.(string); ok && domain != "" {
				route.Hosts = append(route.Hosts, ParseHostPattern(strings.ToLower(domain)))
			}
		}
	}
	return route, len(route.Hosts) != 0
}

// Match a full path segment, so /db owns /db/sse but not /db2.
func (r ServerRoute) Matches(host, path string) bool {
	return pathSegmentPrefix(path, r.Path) && MatchDomainWithMatchers(strings.ToLower(host), r.Hosts)
}

func pathSegmentPrefix(path, prefix string) bool {
	return strings.HasPrefix(path, prefix) && (len(path) == len(prefix) || strings.HasSuffix(prefix, "/") || path[len(prefix)] == '/')
}
