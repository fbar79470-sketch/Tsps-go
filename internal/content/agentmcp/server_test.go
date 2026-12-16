package agentmcp

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestListenerRefusesNonLoopbackBind(t *testing.T) {
	srv := NewServer()
	for _, host := range []string{"0.0.0.0", "192.168.1.5", "example.com", ""} {
		if _, err := StartListener(srv, host, freePort(t)); err == nil {
			t.Fatalf("StartListener(%q) succeeded, want refusal", host)
		}
	}
}

func TestListenerServesMCPOnLoopback(t *testing.T) {
	srv := testServer()
	port := freePort(t)
	lis, err := StartListener(srv, "127.0.0.1", port)
	if err != nil {
		t.Fatal(err)
	}
	defer lis.Close()

	resp, err := http.Post(fmt.Sprintf("http://127.0.0.1:%d/mcp", port), "application/json",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"result"`) {
		t.Fatalf("ping over HTTP: %d %s", resp.StatusCode, body)
	}
}

func TestEnvGateAndPort(t *testing.T) {
	t.Setenv(envEnabled, "1")
	if !Enabled() {
		t.Fatal("AGENT_MCP=1 should enable")
	}
	t.Setenv(envEnabled, "true")
	if Enabled() {
		t.Fatal("AGENT_MCP=true must not enable (TS: exactly \"1\")")
	}
	t.Setenv(envEnabled, "")
	if Enabled() {
		t.Fatal("unset AGENT_MCP must not enable")
	}

	t.Setenv(envPort, "12345")
	if Port() != 12345 {
		t.Fatalf("Port() = %d, want 12345", Port())
	}
	t.Setenv(envPort, "bogus")
	if Port() != defaultPort {
		t.Fatalf("Port() = %d, want default %d", Port(), defaultPort)
	}
	t.Setenv(envPort, "")
	if Port() != defaultPort {
		t.Fatalf("Port() = %d, want default %d", Port(), defaultPort)
	}
}
