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
	"sync/atomic"
	"time"

	"tsps-go/internal/cache"
	"tsps-go/internal/gateway/bridge"
	"tsps-go/internal/gateway/gwcrypto"
	"tsps-go/internal/gateway/js5"
	"tsps-go/internal/gateway/login"
	gwsession "tsps-go/internal/gateway/session"
)

// gatewayStats counts live gateway connections for the WorldAdmin
// Monitor tab (Phase 171). Process-wide atomics: the counters
// describe the process, and the admin seams are installed before
// the Server (and its gateway listener) exists.
var gatewayStats struct {
	enabled  atomic.Bool
	port     atomic.Int64
	conns    atomic.Int64 // live TCP connections, JS5 + login
	js5Conns atomic.Int64 // live JS5 cache connections
	sessions atomic.Int64 // live in-game sessions
	logins   atomic.Int64 // total successful logins
}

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
	if huff, err := loadGatewayHuffman(s.loaded.store); err != nil {
		s.logger.Printf("[gateway] huffman table: %v (chat bodies dropped)", err)
	} else {
		s.gatewayHuffman = huff.Encode
		s.gatewayHuffmanDecode = huff.DecodePrefix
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
	gatewayStats.enabled.Store(true)
	gatewayStats.port.Store(int64(port))
	s.logger.Printf("[gateway] JS5+login listening on %s (revision %d), RSA modulus %s", ln.Addr(), s.revision, key.Modulus.Text(16))
	return ln, nil
}

// gatewayConn demuxes JS5 (15) from login init (14).
func (s *Server) gatewayConn(js5Srv *js5.Server, loginSrv *login.Server, conn net.Conn) {
	gatewayStats.conns.Add(1)
	defer gatewayStats.conns.Add(-1)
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
		gatewayStats.js5Conns.Add(1)
		defer gatewayStats.js5Conns.Add(-1)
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
// success it answers Ok and hands off to the G3 session: self-sync
// PLAYER_INFO/rebuilds/tick-end until either side closes. Down/up
// translators (G4/G5) not yet ported.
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
	gatewayStats.logins.Add(1)
	s.logger.Printf("[gateway] login ok %s index %d (G3 session)", block.Username, hs.Index)
	self := gwsession.NewSelfSessionWithHuffman(hs, s.gatewayHuffman)
	self.SetUpSender(func(packet []byte) {
		_ = session.Send(context.Background(), packet)
	}, s.gatewayHuffmanDecode)
	sess, err := gwsession.New(gwsession.Config{
		Channel: gwsession.NewChannel(gs.Conn, gs),
		Bridge:  session,
		Handler: self,
		Sync:    self,
		Client:  gs.Conn,
		Decoder: gs,
		Up:      self.HandleUp,
		Logf: func(format string, args ...any) {
			s.logger.Printf("[gateway-session] "+format, args...)
		},
	})
	if err != nil {
		gs.Conn.Close()
		session.Close()
		return
	}
	_ = sess.MarkLoggingIn()
	_ = sess.MarkEntering()
	_ = sess.MarkAwaitingScene()
	for _, packet := range session.BufferedPackets() {
		if err := sess.HandlePacket(packet); err != nil {
			break
		}
	}
	gatewayStats.sessions.Add(1)
	runErr := sess.Run(context.Background())
	gatewayStats.sessions.Add(-1)
	if runErr != nil {
		s.logger.Printf("[gateway] session %s ended: %v", block.Username, runErr)
	}
}

// loadGatewayHuffman reads the cache Huffman table (binary index,
// "huffman" archive, first file) as the Kotlin gateway does.
func loadGatewayHuffman(store *cache.Store) (*gwcrypto.Huffman, error) {
	idx, err := cache.NewCacheIndexFromStore(cache.IndexBinary, store)
	if err != nil {
		return nil, err
	}
	archiveID := idx.ArchiveID("huffman")
	if archiveID < 0 {
		return nil, fmt.Errorf("no huffman archive in binary index")
	}
	archive, err := idx.GetArchive(archiveID, nil)
	if err != nil {
		return nil, err
	}
	fileIDs, ok := idx.FileIDs(archiveID)
	if !ok || len(fileIDs) == 0 {
		return nil, fmt.Errorf("huffman archive has no files")
	}
	table, ok := archive.GetFile(fileIDs[0])
	if !ok {
		return nil, fmt.Errorf("huffman file missing")
	}
	return gwcrypto.NewHuffman(table)
}
