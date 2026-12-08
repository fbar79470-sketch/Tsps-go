package agentmcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

// transport.go — hand-rolled MCP (Model Context Protocol) server
// over Streamable HTTP, matching the upstream AgentMcp plugin's
// use of the TypeScript SDK in stateless, tools-only mode
// (AgentMcp.plugin.js:89-93). No sessions, no server-initiated
// messages, no resources/prompts/sampling: the JSON-RPC surface is
// initialize, ping, tools/list, tools/call, and notifications.
//
// The transport is deliberately isolated behind Tool + ServeHTTP
// so swapping in the official Go SDK later would be a
// transport-only change.

// Tool is one registered MCP tool. Handler receives the raw
// arguments object and returns a JSON-marshalable result; a
// returned error becomes an isError tool result carrying the
// message (TS parity: errors are written for an agent to
// self-correct from).
type Tool struct {
	Name        string
	Description string
	Schema      json.RawMessage // JSON Schema for the arguments object
	Handler     func(args json.RawMessage) (any, error)
}

// Server is the stateless MCP tool server.
type Server struct {
	tools map[string]*Tool
	order []string
}

// NewServer builds an empty MCP server.
func NewServer() *Server {
	return &Server{tools: map[string]*Tool{}}
}

// Register adds a tool. Duplicate names panic (programmer error,
// caught at boot).
func (s *Server) Register(t Tool) {
	if _, dup := s.tools[t.Name]; dup {
		panic(fmt.Sprintf("agentmcp: duplicate tool %q", t.Name))
	}
	tool := t
	s.tools[t.Name] = &tool
	s.order = append(s.order, t.Name)
}

// ToolNames returns the registered tool names in registration
// order.
func (s *Server) ToolNames() []string {
	out := make([]string, len(s.order))
	copy(out, s.order)
	return out
}

// supportedProtocolVersions are the MCP revisions this transport
// negotiates. initialize echoes the client's version when it is
// in this set, otherwise answers the latest.
var supportedProtocolVersions = map[string]bool{
	"2024-11-05": true,
	"2025-03-26": true,
	"2025-06-18": true,
	"2025-11-25": true,
}

const latestProtocolVersion = "2025-06-18"

const (
	serverName    = "tsps-agent"
	serverVersion = "1.0.0"
)

// JSON-RPC 2.0 error codes used by this transport.
const (
	errParseError     = -32700
	errInvalidRequest = -32600
	errMethodNotFound = -32601
	errInvalidParams  = -32602
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// ServeHTTP handles one Streamable HTTP request. POST carries a
// single JSON-RPC message; notifications answer 202 with no body.
// GET/DELETE (server-initiated streams, session teardown) are not
// used by this stateless server and answer 405.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeRPCError(w, nil, errParseError, "read error")
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeRPCError(w, nil, errParseError, "parse error")
		return
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		writeRPCError(w, req.ID, errInvalidRequest, "invalid request")
		return
	}
	// Notifications (no id) never get a JSON-RPC response.
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	result, rerr := s.dispatch(req.Method, req.Params)
	if rerr != nil {
		writeRPCError(w, req.ID, rerr.Code, rerr.Message)
		return
	}
	writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result})
}

func (s *Server) dispatch(method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "initialize":
		return s.initialize(params), nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return s.toolsList(), nil
	case "tools/call":
		return s.toolsCall(params)
	default:
		return nil, &rpcError{Code: errMethodNotFound, Message: fmt.Sprintf("method not found: %s", method)}
	}
}

func (s *Server) initialize(params json.RawMessage) any {
	version := latestProtocolVersion
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 && json.Unmarshal(params, &p) == nil && supportedProtocolVersions[p.ProtocolVersion] {
		version = p.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": serverName, "version": serverVersion},
	}
}

func (s *Server) toolsList() any {
	tools := make([]any, 0, len(s.order))
	for _, name := range s.order {
		t := s.tools[name]
		tools = append(tools, map[string]any{
			"name":        t.Name,
			"description": t.Description,
			"inputSchema": t.Schema,
		})
	}
	return map[string]any{"tools": tools}
}

func (s *Server) toolsCall(params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return nil, &rpcError{Code: errInvalidParams, Message: "tools/call requires params.name"}
	}
	tool, ok := s.tools[p.Name]
	if !ok {
		return nil, &rpcError{Code: errInvalidParams, Message: fmt.Sprintf("unknown tool: %s", p.Name)}
	}
	args := p.Arguments
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	result, err := tool.Handler(args)
	if err != nil {
		return toolErrorResult(err.Error()), nil
	}
	text, merr := json.Marshal(result)
	if merr != nil {
		return toolErrorResult(fmt.Sprintf("result marshal failed: %v", merr)), nil
	}
	return map[string]any{
		"content": []any{map[string]any{"type": "text", "text": string(text)}},
	}, nil
}

func toolErrorResult(message string) any {
	return map[string]any{
		"content": []any{map[string]any{"type": "text", "text": message}},
		"isError": true,
	}
}

func writeRPCError(w http.ResponseWriter, id json.RawMessage, code int, message string) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	writeJSON(w, http.StatusOK, rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: message},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

// hostAllowed reports whether a Host header value passes the
// DNS-rebinding allowlist for the given port: loopback names
// only, with the configured port (bare loopback names accepted
// too — still loopback-only).
func hostAllowed(host string, port int) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	allowed := map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", port): true,
		fmt.Sprintf("localhost:%d", port): true,
		"127.0.0.1":                       true,
		"localhost":                       true,
		"[::1]":                           true,
		fmt.Sprintf("[::1]:%d", port):     true,
	}
	return allowed[h]
}

// handler wraps the MCP server with the HTTP boundary rules:
// only paths starting with /mcp exist (TS: url.startsWith
// ("/mcp"), AgentMcp.plugin.js:78-82), and the Host header must
// be on the loopback allowlist (403 otherwise).
func (s *Server) handler(port int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/mcp") {
			http.NotFound(w, r)
			return
		}
		if !hostAllowed(r.Host, port) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		s.ServeHTTP(w, r)
	})
}

// sortedToolNames is a small helper for tests/diagnostics.
func (s *Server) sortedToolNames() []string {
	names := s.ToolNames()
	sort.Strings(names)
	return names
}
