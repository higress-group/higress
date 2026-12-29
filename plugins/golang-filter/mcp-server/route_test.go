package mcp_server

import (
	"errors"
	"net/http"
	"testing"

	mcp_session "github.com/alibaba/higress/plugins/golang-filter/mcp-session"
	"github.com/alibaba/higress/plugins/golang-filter/mcp-session/common"
	"github.com/envoyproxy/envoy/contrib/golang/common/go/api"
	"github.com/stretchr/testify/require"
)

func TestReserveUnavailableServerRoutes(t *testing.T) {
	registerStubWriteServer(t, "healthy", "", "")
	common.GlobalRegistry.RegisterServer("init-error", &testMCPServerConfig{newErr: errors.New("init error")})
	t.Cleanup(func() { common.GlobalRegistry.UnregisterServer("init-error") })
	parsed, err := (&Parser{}).Parse(typedStructAny(t, map[string]any{
		"servers": []any{
			map[string]any{"path": "/root", "type": "healthy", "name": "parent"},
			map[string]any{"path": "/root/db", "type": "database", "name": "db", "config": map[string]any{"dbType": "mysql", "dsn": "test"}},
			map[string]any{"path": "/root/db/ok", "type": "healthy", "name": "nested"},
			map[string]any{"path": "/db", "type": "init-error", "name": "failed", "domain_list": []any{"*.example.com"}},
			map[string]any{"path": "/duplicate", "type": "nonexistent", "name": "broken"},
			map[string]any{"path": "/duplicate", "type": "healthy", "name": "other"},
			map[string]any{"path": "/missing-type", "name": "missing-type"},
			map[string]any{"path": "/missing-name", "type": "healthy"},
			map[string]any{"type": "healthy", "name": "missing-path"},
		},
	}), nil)
	require.NoError(t, err)
	conf := parsed.(*config)
	defer conf.Destroy()
	for _, tc := range []struct {
		host, path string
		empty      bool
		status     api.StatusType
		code       int
	}{
		{"example.com", "/root", false, api.StopAndBuffer, 0},
		{"example.com", "/root", true, api.LocalReply, 400},
		{"example.com", "/root/db?sessionId=abc", false, api.LocalReply, 503},
		{"example.com", "/root/db/ok", false, api.StopAndBuffer, 0},
		{"a.EXAMPLE.com:8080", "/db", false, api.LocalReply, 503},
		{"a.example.com", "/db/sub", false, api.LocalReply, 503},
		{"a.example.com", "/db2", false, api.Continue, 0},
		{"other.test", "/db", false, api.Continue, 0},
		{"example.com", "/duplicate", false, api.LocalReply, 503},
		{"example.com", "/missing-name", false, api.LocalReply, 503},
		{"example.com", "/missing-type", true, api.LocalReply, 503},
		{"example.com", "/unrelated", false, api.Continue, 0},
		{"example.com", "/root/%zz", false, api.LocalReply, 400},
	} {
		t.Run(tc.host+tc.path, func(t *testing.T) {
			f, decoder := newTestFilter(conf)
			h := postMessageHeaders(tc.path, "")
			h.values[":authority"] = []string{tc.host}
			require.Equal(t, tc.status, f.DecodeHeaders(h, tc.empty))
			require.Equal(t, tc.code, decoder.statusCode)
			if tc.code == 503 {
				require.Equal(t, "MCP server unavailable", decoder.body)
			}
		})
	}
}

type sseCallbacks struct {
	*testCallbacks
	info *sseStream
}

func (c *sseCallbacks) StreamInfo() api.StreamInfo { return c.info }

type sseStream struct {
	api.StreamInfo
	state sseState
}

func (s *sseStream) FilterState() api.FilterState { return s.state }

type sseState map[string]string

func (s sseState) GetString(key string) string { return s[key] }
func (s sseState) SetString(key, value string, _ api.StateType, _ api.LifeSpan, _ api.StreamSharing) {
	s[key] = value
}

func (h testRequestHeaderMap) Del(key string) { delete(h.values, key) }

type sseResponse struct {
	api.ResponseHeaderMap
	status  int
	changed bool
}

func (r *sseResponse) Status() (int, bool) { return r.status, true }
func (r *sseResponse) Set(_, _ string)     { r.changed = true }

// Exercise both filters on the same request. A failure must reach the client
// intact, without being converted into a successful event stream.
func TestBuiltinSSEHandshake(t *testing.T) {
	registerStubWriteServer(t, "sse-test", "user", "password")
	cfg, err := (&mcp_session.Parser{}).Parse(typedStructAny(t, map[string]any{
		"sse_path_suffix": "/events",
		"match_list":      []any{map[string]any{"match_rule_type": "prefix", "match_rule_path": "/", "match_rule_domain": "*"}},
		"builtin_routes":  []any{map[string]any{"path": "/db"}, map[string]any{"path": "/broken"}, map[string]any{"path": "/missing"}},
	}), nil)
	require.NoError(t, err)
	parsed, err := (&Parser{}).Parse(typedStructAny(t, map[string]any{
		"sse_path_suffix": "/events",
		"servers": []any{
			map[string]any{"path": "/db", "name": "db", "type": "sse-test"},
			map[string]any{"path": "/broken", "name": "broken", "type": "unknown"},
		},
	}), nil)
	require.NoError(t, err)
	servers := parsed.(*config)
	defer servers.Destroy()
	good := basicAuthHeader("user", "password")
	for _, tc := range []struct {
		path, auth string
		code       int
	}{
		{"/db/events", "", 401},
		{"/db/events", basicAuthHeader("user", "wrong"), 401},
		{"/db/events?param=1", good, 200},
		{"/db/other/events", good, 503},
		{"/broken/events", good, 503},
		{"/missing/events", good, 503},
		{"/proxy/events", "", 200},
	} {
		t.Run(tc.path, func(t *testing.T) {
			cb := &sseCallbacks{testCallbacks: &testCallbacks{decoder: &testDecoderCallbacks{}}, info: &sseStream{state: sseState{}}}
			session := mcp_session.FilterFactory(cfg, cb)
			headers := postMessageHeaders(tc.path, tc.auth)
			headers.values[":method"] = []string{http.MethodGet}
			status := session.DecodeHeaders(headers, true)
			if tc.path == "/proxy/events" {
				require.Equal(t, api.LocalReply, status)
				require.Empty(t, cb.info.state)
			} else {
				require.Equal(t, api.Continue, status)
				require.Zero(t, cb.decoder.statusCode)
				f := filter{config: servers, callbacks: cb}
				require.Equal(t, api.LocalReply, f.DecodeHeaders(headers, true))
				require.Equal(t, tc.code == 200, cb.info.state[common.BuiltinSSEState] == common.BuiltinSSEAccepted)
			}
			require.Equal(t, tc.code, cb.decoder.statusCode)
			r := &sseResponse{status: tc.code}
			require.Equal(t, api.Continue, session.EncodeHeaders(r, false))
			require.Equal(t, tc.code == 200, r.changed)
			if tc.code != 200 {
				require.Equal(t, api.Continue, session.EncodeData(testBuffer{}, true))
			}
		})
	}
}

func TestDatabaseIngressWithoutServer(t *testing.T) {
	cfg, err := (&mcp_session.Parser{}).Parse(typedStructAny(t, map[string]any{
		"sse_path_suffix": "/sse",
		"match_list":      []any{map[string]any{"match_rule_type": "prefix", "match_rule_path": "/db", "match_rule_domain": "*", "builtin": true}},
	}), nil)
	require.NoError(t, err)
	for _, path := range []string{"/db/sse", "/db2/sse"} {
		t.Run(path, func(t *testing.T) {
			cb := &sseCallbacks{testCallbacks: &testCallbacks{decoder: &testDecoderCallbacks{}}, info: &sseStream{state: sseState{}}}
			session := mcp_session.FilterFactory(cfg, cb)
			headers := postMessageHeaders(path, "")
			headers.values[":method"] = []string{http.MethodGet}
			require.Equal(t, api.Continue, session.DecodeHeaders(headers, true))
			server := filter{config: &config{}, callbacks: cb}
			status := server.DecodeHeaders(headers, true)
			if path == "/db2/sse" {
				require.Equal(t, api.Continue, status)
				require.Empty(t, cb.info.state)
				return
			}
			require.Equal(t, api.LocalReply, status)
			require.Equal(t, 503, cb.decoder.statusCode)
			// A successful response without mcp-server confirmation cannot start SSE.
			response := &sseResponse{status: 200}
			require.Equal(t, api.Continue, session.EncodeHeaders(response, false))
			require.False(t, response.changed)
		})
	}
}

func TestBuiltinSSECustomSuffixAndHost(t *testing.T) {
	registerStubWriteServer(t, "custom-sse", "user", "password")
	entry := map[string]any{"name": "db", "type": "custom-sse", "path": "/db", "domain_list": []any{"db.example.com"}}
	for _, suffix := range []string{"/events", "-events"} {
		parsed, err := (&Parser{}).Parse(typedStructAny(t, map[string]any{
			"sse_path_suffix": suffix, "servers": []any{entry},
		}), nil)
		require.NoError(t, err)
		servers := parsed.(*config)
		defer servers.Destroy()
		for _, builtin := range []bool{true, false} {
			cfg, err := (&mcp_session.Parser{}).Parse(typedStructAny(t, map[string]any{
				"sse_path_suffix": suffix, "builtin_routes": []any{entry},
				"match_list": []any{map[string]any{"builtin": builtin, "match_rule_domain": "db.example.com",
					"match_rule_path": "/db", "match_rule_type": "prefix"}},
			}), nil)
			require.NoError(t, err)
			for _, host := range []string{"db.example.com", "DB.Example.COM:8443"} {
				for _, tc := range []struct {
					auth string
					code int
				}{
					{"", 401}, {basicAuthHeader("user", "password"), 200},
				} {
					cb := &sseCallbacks{testCallbacks: &testCallbacks{decoder: &testDecoderCallbacks{}}, info: &sseStream{state: sseState{}}}
					h := postMessageHeaders("/db"+suffix, tc.auth)
					h.values[":method"] = []string{http.MethodGet}
					h.values[":authority"] = []string{host}
					session := mcp_session.FilterFactory(cfg, cb)
					require.Equal(t, api.Continue, session.DecodeHeaders(h, true), "host=%s suffix=%s builtin=%t", host, suffix, builtin)
					server := filter{config: servers, callbacks: cb}
					require.Equal(t, api.LocalReply, server.DecodeHeaders(h, true))
					require.Equal(t, tc.code, cb.decoder.statusCode, "host=%s suffix=%s builtin=%t", host, suffix, builtin)
					require.Equal(t, tc.code == 200, cb.info.state[common.BuiltinSSEState] == common.BuiltinSSEAccepted)
				}
			}
		}
	}
}

func TestUnavailableRootDoesNotReserveUnrelatedPaths(t *testing.T) {
	parsed, err := (&Parser{}).Parse(typedStructAny(t, map[string]any{
		"servers": []any{
			map[string]any{"path": "/", "type": "unknown", "name": "broken"},
			map[string]any{"path": "/db", "type": "unknown", "name": "db"},
		},
	}), nil)
	require.NoError(t, err)
	cfg := parsed.(*config)
	defer cfg.Destroy()
	for _, host := range []string{"one.example", "two.example"} {
		for _, path := range []string{"/health", "/unrelated/sse", "/db2"} {
			f, _ := newTestFilter(cfg)
			h := postMessageHeaders(path, "")
			h.values[":authority"] = []string{host}
			require.Equal(t, api.Continue, f.DecodeHeaders(h, false), path)
		}
		for _, path := range []string{"/", "/sse", "/db", "/db/sse"} {
			require.NotNil(t, cfg.match(host, path), path)
		}
	}
	// Older controllers omit this field. Keep their default endpoint.
	require.Equal(t, "/db/sse", cfg.match("one.example", "/db").SSEEndpoint)
}
