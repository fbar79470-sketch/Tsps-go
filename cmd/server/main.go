package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"osrs-go-server/internal/content/smallbatch"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	if err := run(); err != nil {
		log.Fatalf("[fatal] %v", err)
	}
}

func run() error {
	root := flag.String("root", ".", "data root: directory containing target.txt and data/definitions/world.json (the process changes into it, like the TypeScript server directory)")
	portFlag := flag.Int("port", 0, "WebSocket/HTTP port (0 = WEBSOCKET_PORT env, then 43594)")
	noCache := flag.Bool("no-cache", false, "skip the OpenRS2 cache download; read the revision from target.txt only (boot and login work, definition-backed features do not)")
	tickMs := flag.Int("tick", 0, "tick rate in milliseconds (0 = 600)")
	saveBackend := flag.String("save-backend", "json", "character-save backend: json, memory, or sqlite")
	worldID := flag.Int("world-id", 0, "multiworld: this world's id in --worlds (0 = WORLD_ID env, then first world)")
	worldsFile := flag.String("worlds", "", "multiworld: worlds.json registry file (or WORLDS_FILE env)")
	sharedSaves := flag.String("shared-saves", "", "multiworld: shared saves directory for all worlds (or SHARED_SAVES_DIR env)")
	loginServer := flag.Bool("login-server", false, "run only the login/worldlist server (jav_config, worldlist, /api/worlds) from --worlds; no game world")
	saveServer := flag.Bool("save-server", false, "run only the central save service (SQLite over HTTP, Phase 179); no game world")
	saveServerAddr := flag.String("save-server-addr", ":49610", "save service listen address (--save-server mode)")
	saveServerDB := flag.String("save-server-db", "central-saves.sqlite", "save service SQLite database path (--save-server mode)")
	saveServerToken := flag.String("save-server-token", "", "save service bearer token (or SAVE_SERVER_TOKEN env; prefer env, flags show in ps)")
	saveServerInsecure := flag.Bool("save-server-insecure-loopback", false, "allow --save-server without a token on a loopback bind only (dev; never expose)")
	saveServerTLSCert := flag.String("save-server-tls-cert", "", "save service TLS certificate file (with --save-server-tls-key)")
	saveServerTLSKey := flag.String("save-server-tls-key", "", "save service TLS key file (with --save-server-tls-cert)")
	saveServerURL := flag.String("save-server-url", "", "central save service base URL for this world/login server (or SAVE_SERVER_URL env); alternative to --shared-saves")
	importSaves := flag.String("import-saves", "", "migrate a shared-saves (or data/saves) directory into the save service named by --save-server-url, then exit; source untouched")
	importOverwrite := flag.Bool("import-overwrite", false, "with --import-saves, replace entries already in the service (default: skip them)")
	p2pSaves := flag.Bool("p2p-saves", false, "Phase 183 p2p decentralized saves + signed action log (or P2P_SAVES=1); off by default")
	p2pDir := flag.String("p2p-dir", "", "p2p state directory: identity, ledger, envelopes, logs (or P2P_DIR, default data/p2p)")
	p2pAddr := flag.String("p2p-addr", "", "p2p peer API listen address (or P2P_ADDR, default :49620; bind private/Tailscale)")
	p2pPeers := flag.String("p2p-peers", "", "comma-separated p2p peer base URLs (or P2P_PEERS)")
	p2pTrusted := flag.String("p2p-trusted", "", "comma-separated trusted signer pubkeys, hex (or P2P_TRUSTED)")
	chainEnabled := flag.Bool("chain", false, "Blockchain Phase 4 bond chain + bridge (or CHAIN=1); off by default")
	chainDir := flag.String("chain-dir", "", "chain state directory: genesis, blocks, identity, bridge accounts (or CHAIN_DIR, default data/chain)")
	chainAddr := flag.String("chain-addr", "", "chain peer API listen address (or CHAIN_ADDR, default :49630; bind private/Tailscale)")
	chainPeers := flag.String("chain-peers", "", "comma-separated chain peer base URLs (or CHAIN_PEERS)")
	chainGenesis := flag.String("chain-genesis", "", "genesis JSON to adopt on first boot (or CHAIN_GENESIS); absent + empty dir creates a default genesis with this world as faucet/bridge operator")
	chainAnchorFee := flag.Uint64("chain-anchor-fee", 0, "anchor-on-save fee in milli-bonds (0=off; needs --p2p-saves; every save anchors)")
	chainVerifier := flag.Bool("chain-verifier", false, "run the chain verifier loop (or CHAIN_VERIFIER=1; proofs need stake)")
	chainProduce := flag.Duration("chain-produce", 0, "block production interval, e.g. 30s (0=off; only while proposer-eligible)")
	gateway := flag.String("gateway", "", "RuneLite gateway: go (in-binary), java (launch the Java sidecar), or none (default: go when GATEWAY_PORT is set, otherwise none; GATEWAY_PORT chooses the port, default 43594)")
	flag.Parse()

	// Save-service and import modes need no data root; their
	// paths resolve against the working directory as given.
	if *saveServer {
		return runSaveServer(saveServerConfig{
			addr:             *saveServerAddr,
			dbPath:           *saveServerDB,
			token:            *saveServerToken,
			insecureLoopback: *saveServerInsecure,
			tlsCert:          *saveServerTLSCert,
			tlsKey:           *saveServerTLSKey,
		}, log.Default())
	}
	if *importSaves != "" {
		return runImportSaves(*importSaves, *saveServerURL, *saveServerToken, *importOverwrite, log.Default())
	}

	if err := os.Chdir(*root); err != nil {
		return fmt.Errorf("changing to data root %s: %w", *root, err)
	}

	if *loginServer {
		revision := 242
		if raw, err := os.ReadFile("target.txt"); err == nil {
			// osrs-<revision>_<date>
			var rev int
			if _, err := fmt.Sscanf(string(raw), "osrs-%d", &rev); err == nil && rev > 0 {
				revision = rev
			}
		}
		return runLoginServer(*worldsFile, *sharedSaves, *saveServerURL, *saveServerToken, *portFlag, revision, log.Default())
	}

	srv, err := buildServer(Options{
		NoCache:         *noCache,
		TickRateMs:      *tickMs,
		SaveBackend:     *saveBackend,
		Port:            *portFlag,
		Gateway:         *gateway,
		WorldID:         *worldID,
		WorldsFile:      *worldsFile,
		SharedSaves:     *sharedSaves,
		SaveServerURL:   *saveServerURL,
		SaveServerToken: *saveServerToken,
		P2PSaves:        *p2pSaves,
		P2PDir:          *p2pDir,
		P2PAddr:         *p2pAddr,
		P2PPeers:        *p2pPeers,
		P2PTrusted:      *p2pTrusted,
		Chain:           *chainEnabled,
		ChainDir:        *chainDir,
		ChainAddr:       *chainAddr,
		ChainPeers:      *chainPeers,
		ChainGenesis:    *chainGenesis,
		ChainAnchorFee:  *chainAnchorFee,
		ChainVerifier:   *chainVerifier,
		ChainProduce:    *chainProduce,
	})
	if err != nil {
		return err
	}

	port := srv.Port(*portFlag)
	httpServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: srv.Handler(),
	}
	// GameUpdate's countdown reaching zero runs the same
	// graceful shutdown as a signal (Phase 201).
	gameUpdateDue := make(chan struct{}, 1)
	smallbatch.SetGameUpdateShutdownHook(func() {
		select {
		case gameUpdateDue <- struct{}{}:
		default:
		}
	})
	defer smallbatch.SetGameUpdateShutdownHook(nil)
	srv.Start()
	log.Printf("[server] %s started: revision %d, tick %d ms, listening on :%d", srv.WorldName(), srv.Revision(), srv.tickRateMs, port)
	log.Printf("[server] NOTE: movement + collision, NPC drivers, combat, shops, trading, and the interface runtime are wired (walk clicks route and step with real map collision; NPCs wander, aggress, and fight with hitsplat sync; shops open, buy, and sell; players trade; interfaces open, dispatch clicks to content, and close on movement); the only plugin content is the date_minutes varp sender. See PORT_STATUS.md.")

	serveErr := make(chan error, 1)
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serveErr <- err
		}
	}()

	// Graceful shutdown mirrors Server.ts signal handling (persist +
	// exit): Server.Stop saves online players (reason "shutdown",
	// snapshotted on the tick goroutine), then flushes accounts.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	select {
	case err := <-serveErr:
		return fmt.Errorf("serving: %w", err)
	case got := <-sig:
		log.Printf("[shutdown] caught %s, shutting down", got)
	case <-gameUpdateDue:
		log.Printf("[shutdown] game update due, shutting down")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("[shutdown] HTTP shutdown: %v", err)
	}
	srv.Stop()
	log.Printf("[shutdown] done")
	return nil
}
