// Command osrs-remote is the remote-access sidecar for the osrs-go-server
// u-root initramfs image: an SSH server on the LAN plus, when an auth
// key is provided, an embedded Tailscale (tsnet) node exposing SSH
// and TCP proxies for the game/admin ports on the tailnet.
//
// It lives in its own module so the large tailscale.com dependency
// tree stays out of the main osrs-go-server module. Configuration is via
// environment variables only; see README.md in this directory.
package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	log.SetPrefix("[osrs-remote] ")
	log.SetFlags(log.LstdFlags)
	if err := run(); err != nil {
		log.Printf("ERROR: %v", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	shell, err := findShell(cfg.shell)
	if err != nil {
		return err
	}
	authorizedKeys := loadAuthorizedKeys(cfg.authorizedKeysPath)
	hostKey, err := loadOrCreateHostKey(cfg.hostKeyFile)
	if err != nil {
		return err
	}
	sshSrv, err := newSSHServer(cfg, authorizedKeys, hostKey, shell)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", cfg.sshPort))
	if err != nil {
		return fmt.Errorf("listen 0.0.0.0:%d: %w", cfg.sshPort, err)
	}
	authMethods := ""
	if cfg.password != "" {
		authMethods += "password "
	}
	if len(authorizedKeys) > 0 {
		authMethods += "publickey"
	}
	log.Printf("ssh listening on 0.0.0.0:%d (auth: %s, shell: %s)", cfg.sshPort, authMethods, shell)

	if cfg.tsnetAuthKey != "" {
		go startTSNet(cfg, sshSrv)
	} else {
		log.Printf("tsnet disabled (OSRS_TSNET_AUTHKEY unset); LAN SSH only")
	}

	// Graceful shutdown on SIGINT/SIGTERM: closing the listener makes
	// serve return. tsnet state is on disk, so there is nothing to
	// flush; the process exiting is the teardown.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		log.Printf("received %s, shutting down", sig)
		ln.Close()
	}()

	if err := sshSrv.serve(ln); err != nil {
		return err
	}
	log.Printf("stopped")
	return nil
}
