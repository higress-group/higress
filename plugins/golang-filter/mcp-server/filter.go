package mcp_server

import (
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/alibaba/higress/plugins/golang-filter/mcp-session/common"
	"github.com/envoyproxy/envoy/contrib/golang/common/go/api"
)

type filter struct {
	api.PassThroughStreamFilter

	callbacks api.FilterCallbackHandler

	config *config
	req    *http.Request
	server *common.SSEServer
}

func (f *filter) unavailable() api.StatusType {
	f.callbacks.DecoderFilterCallbacks().SendLocalReply(http.StatusServiceUnavailable,
		"MCP server unavailable", nil, 0, "mcp_server_unavailable")
	return api.LocalReply
}

func (f *filter) DecodeHeaders(header api.RequestHeaderMap, endStream bool) api.StatusType {
	url := common.NewRequestURL(header)
	if url == nil {
		// Do not send malformed requests for a known endpoint upstream.
		host, _ := header.Get(":authority")
		raw, _ := header.Get(":path")
		path, _, _ := strings.Cut(raw, "?")
		if f.config.match(host, path) != nil {
			f.callbacks.DecoderFilterCallbacks().SendLocalReply(http.StatusBadRequest, "Invalid URL", nil, 0, "")
			return api.LocalReply
		}
		return api.Continue
	}

	server := f.config.match(url.Host, url.ParsedURL.Path)
	if server != nil && server.BaseServer == nil {
		return f.unavailable()
	}
	var handshake string
	if url.Method == http.MethodGet {
		handshake = f.callbacks.StreamInfo().FilterState().GetString(common.BuiltinSSEState)
	}
	if server == nil {
		if handshake != "" {
			// The two ECDS resources can arrive at different times.
			return f.unavailable()
		}
		return api.Continue
	}
	if server.AuthUsername != "" {
		authHeader, _ := header.Get("authorization")
		if !common.CheckBasicAuth(authHeader, server.AuthUsername, server.AuthPassword) {
			f.callbacks.DecoderFilterCallbacks().SendLocalReply(
				http.StatusUnauthorized, "Unauthorized",
				map[string][]string{"WWW-Authenticate": {`Basic realm="MCP Server"`}}, 0, "")
			return api.LocalReply
		}
	}
	if handshake != "" {
		if handshake != url.ParsedURL.Path || handshake != server.BaseServer.GetSSEEndpoint() {
			return f.unavailable()
		}
		f.callbacks.StreamInfo().FilterState().SetString(common.BuiltinSSEState, common.BuiltinSSEAccepted,
			api.StateTypeMutable, api.LifeSpanFilterChain, api.None)
		f.callbacks.DecoderFilterCallbacks().SendLocalReply(http.StatusOK, "SSE connection create", nil, 0, "")
		return api.LocalReply
	}
	if url.Method != http.MethodPost {
		f.callbacks.DecoderFilterCallbacks().SendLocalReply(http.StatusMethodNotAllowed, "Method not allowed", nil, 0, "")
		return api.LocalReply
	}
	if endStream {
		f.callbacks.DecoderFilterCallbacks().SendLocalReply(http.StatusBadRequest, "Missing MCP message", nil, 0, "")
		return api.LocalReply
	}
	f.server = server.BaseServer
	f.req = &http.Request{Method: url.Method, URL: url.ParsedURL, Header: make(http.Header)}
	header.Range(func(key, value string) bool {
		f.req.Header.Add(key, value)
		return true
	})
	return api.StopAndBuffer
}

func (f *filter) DecodeData(buffer api.BufferInstance, endStream bool) api.StatusType {
	if f.server == nil {
		return api.Continue
	}
	if !endStream {
		return api.StopAndBuffer
	}
	recorder := httptest.NewRecorder()
	httpStatus := f.server.HandleMessage(recorder, f.req, buffer.Bytes())
	f.server = nil
	f.callbacks.DecoderFilterCallbacks().SendLocalReply(httpStatus, recorder.Body.String(), localReplyHeaders(recorder), 0, "")
	return api.LocalReply
}

func localReplyHeaders(recorder *httptest.ResponseRecorder) map[string][]string {
	contentType := recorder.Result().Header.Get("Content-Type")
	if contentType == "" {
		return nil
	}
	return map[string][]string{"Content-Type": {contentType}}
}

func (f *filter) EncodeHeaders(header api.ResponseHeaderMap, endStream bool) api.StatusType {
	return api.Continue
}

func (f *filter) EncodeData(buffer api.BufferInstance, endStream bool) api.StatusType {
	return api.Continue
}
