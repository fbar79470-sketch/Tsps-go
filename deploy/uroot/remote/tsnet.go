package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tsnet"
)

// startTSNet brings up the embedded Tailscale node and exposes SSH
// plus the configured TCP proxy ports on the tailnet. It runs in its
// own goroutine: any failure is logged loudly and LAN SSH keeps
// running regardless. tsnet is userspace WireGuard (netstack), so no
// /dev/net/tun is needed in the initramfs.
func startTSNet(cfg config, sshSrv *sshServer) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("ERROR: panic in tsnet startup: %v (LAN SSH unaffected)", r)
		}
	}()
	if err := os.MkdirAll(cfg.tsnetDir, 0o700); err != nil {
		log.Printf("ERROR: tsnet state dir %s: %v (continuing with LAN SSH only)", cfg.tsnetDir, err)
		return
	}
	srv := &tsnet.Server{
		Hostname:   cfg.tsnetHostname,
		AuthKey:    cfg.tsnetAuthKey,
		Dir:        cfg.tsnetDir,
		ControlURL: cfg.tsnetControlURL,
		Ephemeral:  false,
		UserLogf: func(format string, args ...any) {
			log.Printf("[tsnet] "+format, args...)
		},
		// Logf (verbose backend debug) left unset: discarded.
	}
	log.Printf("tsnet: starting node %q (state %s)", cfg.tsnetHostname, cfg.tsnetDir)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	status, err := srv.Up(ctx)
	cancel()
	if err != nil {
		log.Printf("ERROR: tsnet failed to come up: %v (continuing with LAN SSH only)", err)
		srv.Close()
		return
	}
	logTSNetStatus(status)
	go pollTSNetStatus(srv)

	sshLn, err := srv.Listen("tcp", ":22")
	if err != nil {
		log.Printf("ERROR: tsnet listen :22 (ssh): %v", err)
	} else {
		log.Printf("tsnet: ssh listening on tailnet :22")
		go func() {
			if err := sshSrv.serve(sshLn); err != nil {
				log.Printf("ERROR: tsnet ssh serve: %v", err)
			}
		}()
	}
	for _, port := range cfg.proxyPorts {
		ln, err := srv.Listen("tcp", fmt.Sprintf(":%d", port))
		if err != nil {
			log.Printf("ERROR: tsnet listen :%d (proxy): %v", port, err)
			continue
		}
		log.Printf("tsnet: proxying tailnet :%d -> 127.0.0.1:%d", port, port)
		go serveProxy(ln, port)
	}
}

// serveProxy forwards every accepted connection to 127.0.0.1:port.
func serveProxy(ln net.Listener, port int) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic in proxy for port %d: %v", port, r)
		}
	}()
	target := fmt.Sprintf("127.0.0.1:%d", port)
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("proxy :%d accept: %v", port, err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go func(conn net.Conn) {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("panic proxying to %s: %v", target, r)
				}
				conn.Close()
			}()
			upstream, err := net.DialTimeout("tcp", target, 10*time.Second)
			if err != nil {
				log.Printf("proxy to %s failed (is the server up?): %v", target, err)
				return
			}
			defer upstream.Close()
			proxyConns(conn, upstream)
		}(conn)
	}
}

func logTSNetStatus(status *ipnstate.Status) {
	if status == nil {
		return
	}
	var ips []string
	for _, ip := range status.TailscaleIPs {
		ips = append(ips, ip.String())
	}
	name := ""
	if status.Self != nil {
		name = strings.TrimSuffix(status.Self.DNSName, ".")
		if name == "" {
			name = status.Self.HostName
		}
	}
	if len(ips) > 0 || name != "" {
		log.Printf("tsnet: node up: name=%s ips=%s", name, strings.Join(ips, ","))
	}
}

// pollTSNetStatus briefly re-checks status after Up, in case IPs or
// the MagicDNS name were not populated yet, and logs them once known.
func pollTSNetStatus(srv *tsnet.Server) {
	lc, err := srv.LocalClient()
	if err != nil {
		log.Printf("tsnet: local client: %v", err)
		return
	}
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		status, err := lc.Status(ctx)
		cancel()
		if err == nil && status != nil && len(status.TailscaleIPs) > 0 &&
			status.Self != nil && status.Self.DNSName != "" {
			logTSNetStatus(status)
			return
		}
		time.Sleep(5 * time.Second)
	}
}
