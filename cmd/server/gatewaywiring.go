package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"tsps-go/internal/gateway/gwcrypto"
	"tsps-go/internal/gateway/js5"
)

// startGatewayIfEnabled starts the Go gateway's JS5 TCP listener
// (Phase 154, G1) when GATEWAY_PORT is set. Unset/0 = disabled: the
// Java sidecar stays the working path until Tyler flips this.
// GATEWAY_BIND_HOST defaults to 127.0.0.1. Login/game on this port
// is G2; non-JS5 connections are closed by the JS5 handshake.
func (s *Server) startGatewayIfEnabled() (net.Listener, error) {
	raw := os.Getenv("GATEWAY_PORT")
	if raw == "" {
		return nil, nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid GATEWAY_PORT %q", raw)
	}
	if s.loaded == nil {
		return nil, fmt.Errorf("GATEWAY_PORT set but no cache loaded (no-cache mode)")
	}
	keyPath := os.Getenv("GATEWAY_RSA_KEY")
	if keyPath == "" {
		keyPath = filepath.Join("keys", "rsa.txt")
	}
	key, err := gwcrypto.LoadOrCreateRSAKeyPair(keyPath)
	if err != nil {
		return nil, fmt.Errorf("gateway RSA key: %w", err)
	}
	host := os.Getenv("GATEWAY_BIND_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	srv := js5.NewServer(js5.NewCacheProvider(s.loaded.store))
	srv.Revision = int32(s.revision)
	srv.IdleTimeout = 30 * time.Second
	srv.Logf = func(format string, args ...any) {
		s.logger.Printf("[gateway-js5] "+format, args...)
	}
	go func() {
		if err := srv.Serve(ln); err != nil {
			s.logger.Printf("[gateway-js5] serve: %v", err)
		}
	}()
	s.logger.Printf("[gateway] JS5 listening on %s (revision %d), RSA modulus %s", ln.Addr(), s.revision, key.Modulus.Text(16))
	return ln, nil
}
