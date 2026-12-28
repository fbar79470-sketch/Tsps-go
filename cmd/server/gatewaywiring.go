package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tsps-go/internal/gateway/bridge"
	"tsps-go/internal/gateway/gwcrypto"
	"tsps-go/internal/gateway/js5"
	"tsps-go/internal/gateway/login"
)

// startGatewayIfEnabled starts the Go gateway TCP listener (G1 JS5 +
// G2 login, demuxed on first byte) when GATEWAY_PORT is set.
// Unset/0 = disabled: Java sidecar stays working path.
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
	js5Srv := js5.NewServer(js5.NewCacheProvider(s.loaded.store))
	js5Srv.Revision = int32(s.revision)
	js5Srv.IdleTimeout = 30 * time.Second
	js5Srv.Logf = func(format string, args ...any) {
		s.logger.Printf("[gateway-js5] "+format, args...)
	}
	bridgeClient := bridge.New(bridge.Config{
		URL:      fmt.Sprintf("ws://127.0.0.1:%d/", s.Port(0)),
		Revision: int32(s.revision),
	})
	loginSrv := &login.Server{
		RSAKey:   key,
		Revision: int32(s.revision),
		Handler: login.Handlers{Login: func(resp *login.Responder, block *login.Block) {
			s.gatewayLogin(bridgeClient, resp, block)
		}},
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				s.logger.Printf("[gateway] accept: %v", err)
				return
			}
			go s.gatewayConn(js5Srv, loginSrv, conn)
		}
	}()
	s.logger.Printf("[gateway] JS5+login listening on %s (revision %d), RSA modulus %s", ln.Addr(), s.revision, key.Modulus.Text(16))
	return ln, nil
}

// gatewayConn demuxes JS5 (15) from login init (14).
func (s *Server) gatewayConn(js5Srv *js5.Server, loginSrv *login.Server, conn net.Conn) {
	br := bufio.NewReader(conn)
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	first, err := br.Peek(1)
	if err != nil {
		conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	wrapped := &prefixConn{Conn: conn, r: br}
	switch first[0] {
	case 15:
		js5Srv.ServeConn(wrapped)
	case 14:
		loginSrv.ServeConn(wrapped)
	default:
		conn.Close()
	}
}

type prefixConn struct {
	net.Conn
	r io.Reader
}

func (c *prefixConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// gatewayLogin bridges a decoded login to the Go server WS. On
// success it answers Ok; G3 session/game channel not yet ported, so
// both sides close after Ok (named gap).
func (s *Server) gatewayLogin(client *bridge.Client, resp *login.Responder, block *login.Block) {
	if block.Auth.Kind != login.AuthPassword {
		resp.Fail(login.Failure{Code: login.CodeInvalidCredentials})
		return
	}
	realIP := resp.RemoteAddr()
	if host, _, err := net.SplitHostPort(realIP); err == nil {
		realIP = host
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, session, err := client.LoginWithOptions(ctx, block.Username, block.Auth.Password, realIP, bridge.LoginOptions{})
	if err != nil || session == nil {
		code := byte(result.RSCode)
		if code == 0 {
			code = login.CodeLoginServerOffline
		}
		if code == login.CodeDisallowedByScript && strings.TrimSpace(result.Message) != "" {
			resp.Fail(login.Disallowed(result.Message))
		} else {
			resp.Fail(login.Failure{Code: code})
		}
		return
	}
	hs := session.Handshake()
	ok := login.Ok{Index: int(hs.Index), Member: hs.Members, UserID: int64(hs.Index)}
	if hs.Admin {
		ok.StaffModLevel = 2
	}
	gs, err := resp.Succeed(ok)
	if err != nil {
		session.Close()
		return
	}
	s.logger.Printf("[gateway] login ok %s index %d (G3 game channel pending, closing)", block.Username, hs.Index)
	gs.Conn.Close()
	session.Close()
}
