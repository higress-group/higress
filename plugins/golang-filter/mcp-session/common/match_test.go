package common

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseMatchListCarriesServerName(t *testing.T) {
	rules := ParseMatchList([]interface{}{
		map[string]interface{}{
			"server_name":       "orders",
			"match_rule_domain": "orders.example.com",
			"match_rule_path":   "/mcp",
			"match_rule_type":   "prefix",
			"upstream_type":     "rest",
		},
	})

	require.Len(t, rules, 1)
	require.Equal(t, "orders", rules[0].ServerName)
	require.Equal(t, "orders", rules[0].SessionServerName())
}

func TestSessionServerNameUsesServerName(t *testing.T) {
	rule := MatchRule{ServerName: "server-A"}
	require.Equal(t, "server-A", rule.SessionServerName())
}

func TestSessionServerNameFallsBackToRuleKey(t *testing.T) {
	ruleA := MatchRule{
		MatchRuleDomain: "a.example.com",
		MatchRulePath:   "/server-a",
		MatchRuleType:   PrefixMatch,
		UpstreamType:    RestUpstream,
	}
	ruleB := MatchRule{
		MatchRuleDomain: "b.example.com",
		MatchRulePath:   "/server-b",
		MatchRuleType:   PrefixMatch,
		UpstreamType:    RestUpstream,
	}

	nameA := ruleA.SessionServerName()
	require.True(t, strings.HasPrefix(nameA, "rule:"))
	require.NotEqual(t, nameA, ruleB.SessionServerName())

	// The key is stable for the same rule and changes with its match fields.
	require.Equal(t, nameA, ruleA.SessionServerName())
	ruleA.MatchRulePath = "/server-c"
	require.NotEqual(t, nameA, ruleA.SessionServerName())
}

func TestBuiltinHandshakeAndMessagesHaveSameOwner(t *testing.T) {
	routes := []ServerRoute{
		{Path: "/root", SSEEndpoint: "/root-events", Hosts: []HostMatcher{ParseHostPattern("*")}},
		{Path: "/root/db", SSEEndpoint: "/root/db-events", Hosts: []HostMatcher{ParseHostPattern("*.EXAMPLE.com")}},
	}
	rules := ParseMatchList([]any{
		map[string]any{"server_name": "parent", "match_rule_type": "prefix", "match_rule_domain": "*", "match_rule_path": "/root"},
		map[string]any{"server_name": "db", "match_rule_type": "prefix", "match_rule_domain": "*.example.com", "match_rule_path": "/root/db"},
	})
	for _, pair := range [][]MatchRule{rules, {rules[1], rules[0]}} {
		for _, path := range []string{"/root/db-events", "/root/db"} {
			ok, rule := MatchSessionRule(pair, routes, "DB.example.com:443", path, "-events")
			require.True(t, ok)
			require.True(t, rule.Builtin)
			require.Equal(t, "db", rule.SessionServerName())
		}
	}
	// A parent-only rule must not grant its sessions to a registered child.
	_, handshake := MatchSessionRule(rules[:1], routes, "DB.example.com:443", "/root/db-events", "-events")
	_, message := MatchSessionRule(rules[:1], routes, "db.example.com", "/root/db", "-events")
	require.NotEqual(t, "parent", handshake.SessionServerName())
	require.Equal(t, handshake.SessionServerName(), message.SessionServerName())

	// Without built-ins, proxy rule order is still authoritative.
	_, proxy := MatchSessionRule(rules, nil, "db.example.com", "/root/db", "-events")
	require.Equal(t, "parent", proxy.SessionServerName())
	require.False(t, proxy.Builtin)
}

func TestRootBuiltinIsNotACatchAll(t *testing.T) {
	r, ok := ParseServerRoute(map[string]any{"path": "/"}, "/events")
	require.True(t, ok)
	require.True(t, r.Matches("example.com", "/"))
	require.True(t, r.Matches("example.com", "/events"))
	require.False(t, r.Matches("example.com", "/other/events"))
	rules := ParseMatchList([]any{map[string]any{
		"builtin": true, "match_rule_type": "prefix", "match_rule_path": "/", "match_rule_domain": "*",
	}})
	for _, routes := range [][]ServerRoute{nil, {r}} {
		matched, _ := MatchSessionRule(rules, routes, "example.com", "/other", "/events")
		require.False(t, matched)
		matched, rule := MatchSessionRule(rules, routes, "example.com", "/events", "/events")
		require.True(t, matched && rule.Builtin)
	}
	rules[0].Builtin = false
	matched, _ := MatchSessionRule(rules, nil, "example.com", "/other", "/events")
	require.True(t, matched, "proxy catch-all must still work")
}
