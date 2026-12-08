package agentmcp

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer() *Server {
	s := NewServer()
	s.Register(Tool{
		Name:        "echo",
		Description: "Echoes its arguments.",
		Schema:      json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`),
		Handler: func(args json.RawMessage) (any, error) {
			var in struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return nil, err
			}
			return map[string]any{"echo": in.Text}, nil
		},
	})
	s.Register(Tool{
		Name:        "fail",
		Description: "Always fails.",
		Schema:      json.RawMessage(`{"type":"object","properties":{}}`),
		Handler: func(args json.RawMessage) (any, error) {
			return nil, errors.New("Nothing named X within 15 tiles; nearby: goblin")
		},
	})
	return s
}

func rpc(t *testing.T, s *Server, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("response not JSON: %v (%s)", err, rec.Body.String())
		}
	}
	return rec.Code, out
}

func TestTransportInitializeEchoesSupportedVersion(t *testing.T) {
	s := testServer()
	_, out := rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)
	result := out["result"].(map[string]any)
	if result["protocolVersion"] != "2025-03-26" {
		t.Fatalf("protocolVersion = %v, want echoed 2025-03-26", result["protocolVersion"])
	}
	info := result["serverInfo"].(map[string]any)
	if info["name"] != "tsps-agent" || info["version"] != "1.0.0" {
		t.Fatalf("serverInfo = %v", info)
	}
	if _, ok := result["capabilities"].(map[string]any)["tools"]; !ok {
		t.Fatalf("capabilities missing tools: %v", result["capabilities"])
	}
}

func TestTransportInitializeUnknownVersionAnswersLatest(t *testing.T) {
	s := testServer()
	_, out := rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if got := out["result"].(map[string]any)["protocolVersion"]; got != latestProtocolVersion {
		t.Fatalf("protocolVersion = %v, want %v", got, latestProtocolVersion)
	}
}

func TestTransportPingAndToolsList(t *testing.T) {
	s := testServer()
	_, out := rpc(t, s, `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if _, ok := out["result"].(map[string]any); !ok {
		t.Fatalf("ping result = %v", out)
	}
	_, out = rpc(t, s, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`)
	tools := out["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 2 {
		t.Fatalf("tools/list returned %d tools, want 2", len(tools))
	}
	first := tools[0].(map[string]any)
	if first["name"] != "echo" || first["description"] == "" || first["inputSchema"] == nil {
		t.Fatalf("tool entry malformed: %v", first)
	}
}

func TestTransportToolsCallSuccessAndError(t *testing.T) {
	s := testServer()
	_, out := rpc(t, s, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}`)
	content := out["result"].(map[string]any)["content"].([]any)
	text := content[0].(map[string]any)["text"].(string)
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil || decoded["echo"] != "hi" {
		t.Fatalf("echo result text = %q (err %v)", text, err)
	}

	_, out = rpc(t, s, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"fail","arguments":{}}}`)
	result := out["result"].(map[string]any)
	if result["isError"] != true {
		t.Fatalf("fail result missing isError: %v", result)
	}
	errText := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(errText, "Nothing named X") {
		t.Fatalf("error text = %q", errText)
	}
}

func TestTransportUnknownMethodAndTool(t *testing.T) {
	s := testServer()
	_, out := rpc(t, s, `{"jsonrpc":"2.0","id":6,"method":"resources/list"}`)
	if code := out["error"].(map[string]any)["code"]; code != float64(errMethodNotFound) {
		t.Fatalf("unknown method code = %v, want %d", code, errMethodNotFound)
	}
	_, out = rpc(t, s, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"nope"}}`)
	if code := out["error"].(map[string]any)["code"]; code != float64(errInvalidParams) {
		t.Fatalf("unknown tool code = %v, want %d", code, errInvalidParams)
	}
}

func TestTransportNotificationGets202(t *testing.T) {
	s := testServer()
	code, out := rpc(t, s, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if code != http.StatusAccepted || out != nil {
		t.Fatalf("notification: code=%d out=%v, want 202 no body", code, out)
	}
}

func TestTransportParseErrorAndGet405(t *testing.T) {
	s := testServer()
	_, out := rpc(t, s, `{not json`)
	if code := out["error"].(map[string]any)["code"]; code != float64(errParseError) {
		t.Fatalf("parse error code = %v, want %d", code, errParseError)
	}
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET code = %d, want 405", rec.Code)
	}
}

func TestTransportHostAllowlistAndPath(t *testing.T) {
	s := testServer()
	h := s.handler(49700)

	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Host = "evil.example.com"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bad host code = %d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Host = "127.0.0.1:49700"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("good host code = %d, want 200", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/other", strings.NewReader(`{}`))
	req.Host = "localhost:49700"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bad path code = %d, want 404", rec.Code)
	}
}

func TestTransportDuplicateToolPanics(t *testing.T) {
	s := testServer()
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate Register did not panic")
		}
	}()
	s.Register(Tool{Name: "echo", Handler: func(json.RawMessage) (any, error) { return nil, nil }})
}
