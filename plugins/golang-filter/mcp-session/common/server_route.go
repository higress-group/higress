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
	Path        string
	SSEEndpoint string
	Hosts       []HostMatcher
}

func ParseServerRoute(entry map[string]any, suffix string) (ServerRoute, bool) {
	path, _ := entry["path"].(string)
	if !strings.HasPrefix(path, "/") {
		return ServerRoute{}, false
	}
	route := ServerRoute{Path: path, SSEEndpoint: BuiltinSSEEndpoint(path, suffix)}
	domains, ok := entry["domain_list"].([]any)
	if !ok && entry["domain_list"] != nil {
		return ServerRoute{}, false
	}
	if len(domains) == 0 {
		route.Hosts = []HostMatcher{ParseHostPattern("*")}
	} else {
		for _, raw := range domains {
			if domain, ok := raw.(string); ok && domain != "" {
				route.Hosts = append(route.Hosts, ParseHostPattern(domain))
			}
		}
	}
	return route, len(route.Hosts) != 0
}

// BuiltinSSEEndpoint joins a root mount and a slash-prefixed suffix without
// introducing a second slash. Other suffixes may be literal (e.g. "-events").
func BuiltinSSEEndpoint(path, suffix string) string {
	if path == "/" && strings.HasPrefix(suffix, "/") {
		return suffix
	}
	return path + suffix
}

// Match a full path segment, so /db owns /db/sse but not /db2.
func (r ServerRoute) Matches(host, path string) bool {
	// A configured suffix such as "-events" need not start a new segment.
	return (pathSegmentPrefix(path, r.Path) || path == r.SSEEndpoint) && MatchDomainWithMatchers(host, r.Hosts)
}

func pathSegmentPrefix(path, prefix string) bool {
	// A root reservation owns only its two endpoints. In particular, a
	// failed root server must not take over unrelated HTTP paths.
	if prefix == "/" {
		return path == "/"
	}
	return strings.HasPrefix(path, prefix) && (len(path) == len(prefix) || strings.HasSuffix(prefix, "/") || path[len(prefix)] == '/')
}

// MatchSessionRule binds both the handshake and subsequent messages to the
// most specific built-in server. Proxy rules retain their first-match order.
func MatchSessionRule(rules []MatchRule, routes []ServerRoute, host, path, suffix string) (bool, MatchRule) {
	var owner string
	for _, route := range routes {
		if len(route.Path) > len(owner) && route.Matches(host, path) {
			owner = route.Path
		}
	}
	// A Console Ingress may arrive before the built-in server config.
	if owner == "" {
		for _, rule := range rules {
			if rule.Builtin && rule.MatchRuleType == PrefixMatch && len(rule.MatchRulePath) > len(owner) &&
				(pathSegmentPrefix(path, rule.MatchRulePath) || path == BuiltinSSEEndpoint(rule.MatchRulePath, suffix)) &&
				matchDomainWithMatcher(host, rule.HostMatcher) {
				owner = rule.MatchRulePath
			}
		}
	}
	if owner == "" {
		return IsMatch(rules, host, path)
	}

	// Match the owning path, even when the SSE endpoint uses a custom suffix.
	for _, rule := range rules {
		if rule.MatchRulePath == owner && rule.MatchRuleType == PrefixMatch && matchDomainWithMatcher(host, rule.HostMatcher) {
			rule.Builtin = true
			rule.UpstreamType = RestUpstream
			return true, rule
		}
	}

	// A catch-all session rule can cover several built-ins. Never borrow its
	// server identity or share one session across those paths.
	matched, rule := IsMatch(rules, host, path)
	if !matched || len(rules) == 0 {
		return matched, rule
	}
	return true, MatchRule{Builtin: true, MatchRulePath: owner, MatchRuleType: PrefixMatch,
		MatchRuleDomain: strings.ToLower(stripPortFromHost(host)), UpstreamType: RestUpstream}
}
