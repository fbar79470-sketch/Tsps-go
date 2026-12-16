package agentmcp

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

// server.go — the MCP HTTP listener lifecycle. Security posture
// is exactly TS's: no auth; the boundary is the env gate
// (AGENT_MCP=1), the 127.0.0.1 bind, and the Host allowlist.
// The listener refuses any non-loopback bind host, so the
// Android build (which never sets AGENT_MCP) and any public
// host stay unreachable by construction.

const (
	envEnabled  = "AGENT_MCP"
	envPort     = "AGENT_MCP_PORT"
	defaultPort = 49700
	bindHost    = "127.0.0.1"
)

// Enabled reports whether the env gate is on (AGENT_MCP=1
// exactly, TS parity).
func Enabled() bool {
	return os.Getenv(envEnabled) == "1"
}

// Port returns the configured MCP port (AGENT_MCP_PORT,
// default 49700). An unparsable or out-of-range value falls
// back to the default.
func Port() int {
	if v := os.Getenv(envPort); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p < 65536 {
			return p
		}
	}
	return defaultPort
}

// Listener is a running MCP HTTP listener.
type Listener struct {
	HTTP *http.Server
	Port int
}

// Close shuts the listener down.
func (l *Listener) Close() error {
	return l.HTTP.Close()
}

// StartListener binds the MCP server on 127.0.0.1:port and
// serves in a goroutine. It refuses non-loopback bind hosts.
func StartListener(srv *Server, host string, port int) (*Listener, error) {
	if !isLoopbackHost(host) {
		return nil, fmt.Errorf("agentmcp: refusing non-loopback bind host %q", host)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("agentmcp: listen %s:%d: %w", host, port, err)
	}
	httpSrv := &http.Server{
		Handler:           srv.handler(port),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = httpSrv.Serve(ln)
	}()
	return &Listener{HTTP: httpSrv, Port: port}, nil
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
