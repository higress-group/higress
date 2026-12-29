package servers_test

import (
	"strings"
	"testing"

	_ "github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/rag"
	toolsearch "github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/tool-search"
	"github.com/alibaba/higress/plugins/golang-filter/mcp-session/common"
	"github.com/envoyproxy/envoy/contrib/golang/common/go/api"
	"github.com/stretchr/testify/require"
)

type configLogger struct {
	messages []string
}

func (*configLogger) LogLevel() api.LogType { return api.Debug }

func (l *configLogger) Log(_ api.LogType, message string) {
	l.messages = append(l.messages, message)
}

func TestServerConfigLogsOmitCredentials(t *testing.T) {
	// Keep the process-wide Envoy logger isolated from the filter tests.
	logs := &configLogger{}
	api.SetCommonCAPI(logs)
	// Exercise the real parsers at debug level, including RAG provider setup.
	// An unknown vector provider stops initialization before any network I/O.
	for _, tc := range []struct {
		name   string
		config map[string]any
	}{
		{"rag", map[string]any{
			"username": "private-user", "password": "private-basic",
			"embedding": map[string]any{"provider": "openai", "api_key": "private-embedding"},
			"llm":       map[string]any{"provider": "openai", "api_key": "private-llm"},
			"vectordb":  map[string]any{"provider": "test-unknown", "password": "private-vector"},
		}},
		{"tool-search", map[string]any{
			"vector":    map[string]any{"type": "milvus", "host": "localhost", "port": 19530, "password": "private-milvus"},
			"embedding": map[string]any{"apiKey": "private-embedding"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs.messages = nil
			server := common.GlobalRegistry.NewServerConfig(tc.name)
			require.NotNil(t, server)
			require.NoError(t, server.ParseConfig(tc.config))
			if tc.name == "rag" {
				_, err := server.NewServer("test")
				require.ErrorContains(t, err, "unknown vector database provider")
			} else {
				// A user-supplied API endpoint can contain credentials in its query.
				toolsearch.NewEmbeddingClient("private-key", "https://example.invalid/?key=private-query", "test", 10)
			}
			require.NotEmpty(t, logs.messages)
			for _, message := range logs.messages {
				if strings.Contains(message, "private-") {
					t.Error("configuration credential in log message")
				}
			}
		})
	}
}
