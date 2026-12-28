package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"osrs-go-server/internal/savesvc"
)

// Phase 179 central save service wiring: --save-server mode, the
// world-side client resolution, and --import-saves migration.
// All opt-in; without the flags/env the server is unchanged.

// resolveSaveClient builds the save-service client from
// --save-server-url/SAVE_SERVER_URL and
// --save-server-token/SAVE_SERVER_TOKEN. (nil, nil) means no
// service configured. The client is pinged so a world (or login
// server) fails closed at boot instead of at first login.
func resolveSaveClient(urlFlag, tokenFlag string, logger *log.Logger) (*savesvc.Client, error) {
	rawURL := urlFlag
	if rawURL == "" {
		rawURL = os.Getenv("SAVE_SERVER_URL")
	}
	if rawURL == "" {
		return nil, nil
	}
	token := tokenFlag
	if token == "" {
		token = os.Getenv("SAVE_SERVER_TOKEN")
	}
	client, err := savesvc.NewClient(rawURL, token)
	if err != nil {
		return nil, err
	}
	client.Logger = logger
	if err := client.Ping(); err != nil {
		return nil, fmt.Errorf("save service at %s unreachable or auth failed (refusing to start): %w", client.Base(), err)
	}
	if token == "" {
		logger.Printf("[save-server] WARNING: no token configured; only an insecure-loopback service will accept this world")
	}
	return client, nil
}

// saveServerConfig is --save-server mode's resolved setup.
type saveServerConfig struct {
	addr             string
	dbPath           string
	token            string
	insecureLoopback bool
	tlsCert          string
	tlsKey           string
}

// validate enforces fail-closed auth: no token means no service,
// unless the operator explicitly opted into insecure loopback
// AND the bind address really is loopback.
func (cfg saveServerConfig) validate() error {
	if cfg.token == "" {
		if !cfg.insecureLoopback {
			return fmt.Errorf("--save-server needs a token (--save-server-token or SAVE_SERVER_TOKEN); refusing to serve saves unauthenticated (or pass --save-server-insecure-loopback for a loopback-only dev service)")
		}
		if !isLoopbackAddr(cfg.addr) {
			return fmt.Errorf("--save-server-insecure-loopback requires a loopback bind address, got %q", cfg.addr)
		}
	}
	if (cfg.tlsCert == "") != (cfg.tlsKey == "") {
		return fmt.Errorf("--save-server-tls-cert and --save-server-tls-key must be given together")
	}
	return nil
}

// isLoopbackAddr reports whether addr binds only loopback.
// An empty host (all interfaces) is not loopback.
func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// runSaveServer is --save-server mode: only the save service, no
// game world, no cache, no data root.
func runSaveServer(cfg saveServerConfig, logger *log.Logger) error {
	if cfg.token == "" {
		cfg.token = os.Getenv("SAVE_SERVER_TOKEN")
	}
	if err := cfg.validate(); err != nil {
		return err
	}
	store, err := savesvc.OpenStore(cfg.dbPath)
	if err != nil {
		return err
	}
	defer store.Close()
	server := &http.Server{
		Addr:              cfg.addr,
		Handler:           savesvc.NewServer(store, cfg.token, logger).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	auth := "bearer token"
	if cfg.token == "" {
		auth = "NONE (insecure loopback)"
	}
	scheme := "http"
	if cfg.tlsCert != "" {
		scheme = "https"
	}
	logger.Printf("[save-server] central saves at %s, listening on %s://%s (auth: %s)", cfg.dbPath, scheme, cfg.addr, auth)

	serveErr := make(chan error, 1)
	go func() {
		var err error
		if cfg.tlsCert != "" {
			err = server.ListenAndServeTLS(cfg.tlsCert, cfg.tlsKey)
		} else {
			err = server.ListenAndServe()
		}
		if err != nil && err != http.ErrServerClosed {
			serveErr <- err
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	select {
	case err := <-serveErr:
		return fmt.Errorf("save server: %w", err)
	case got := <-sig:
		logger.Printf("[save-server] caught %s, shutting down", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		logger.Printf("[save-server] shutdown: %v", err)
	}
	return nil
}

// runImportSaves is --import-saves DIR: migrate a shared-saves
// (or data/saves) directory into the service and report counts.
// The source directory is not modified.
func runImportSaves(dir, urlFlag, tokenFlag string, overwrite bool, logger *log.Logger) error {
	client, err := resolveSaveClient(urlFlag, tokenFlag, logger)
	if err != nil {
		return err
	}
	if client == nil {
		return fmt.Errorf("--import-saves needs --save-server-url (or SAVE_SERVER_URL) naming the destination service")
	}
	summary, err := savesvc.ImportDir(client, dir, overwrite)
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[import] %s -> %s (overwrite=%v)\n", dir, client.Base(), overwrite)
	fmt.Fprintf(&b, "[import] documents found: %s; imported %d, skipped %d (already in service)\n",
		strings.Join(summary.DocumentsFound, ", "), summary.DocumentsImported, summary.DocumentsSkipped)
	fmt.Fprintf(&b, "[import] characters found: %d; imported %d, skipped %d (already in service), duplicates %d (JSON won over players.sqlite), invalid %d",
		summary.CharactersFound, summary.CharactersImported, summary.CharactersSkipped,
		summary.DuplicatesSkipped, summary.CharactersInvalid)
	logger.Print(b.String())
	for _, file := range summary.InvalidFiles {
		logger.Printf("[import] invalid save file, not imported: %s", file)
	}
	if summary.DocumentsSkipped > 0 || summary.CharactersSkipped > 0 {
		logger.Printf("[import] re-run with --import-overwrite to replace skipped entries")
	}
	return nil
}
