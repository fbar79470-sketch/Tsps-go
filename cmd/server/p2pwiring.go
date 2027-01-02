package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/p2psaves"
	"osrs-go-server/internal/persist"
)

// Phase 183 p2p decentralized saves wiring. Off by default:
// --p2p-saves / P2P_SAVES=1 enables. The node wraps whichever
// SaveStore was resolved (json/sqlite/memory/central) as a
// replication + verification layer, serves the peer API on
// --p2p-addr, and provides the quorum account lease when no central
// backend owns leases.

type p2pConfig struct {
	enabled bool
	dir     string
	addr    string
	peers   []string
	trusted []string
}

func resolveP2PConfig(opts Options) p2pConfig {
	cfg := p2pConfig{
		enabled: opts.P2PSaves,
		dir:     opts.P2PDir,
		addr:    opts.P2PAddr,
	}
	if !cfg.enabled && os.Getenv("P2P_SAVES") == "1" {
		cfg.enabled = true
	}
	if cfg.dir == "" {
		cfg.dir = os.Getenv("P2P_DIR")
	}
	if cfg.dir == "" {
		cfg.dir = filepath.Join("data", "p2p")
	}
	if cfg.addr == "" {
		cfg.addr = os.Getenv("P2P_ADDR")
	}
	if cfg.addr == "" {
		cfg.addr = ":49620"
	}
	peers := opts.P2PPeers
	if peers == "" {
		peers = os.Getenv("P2P_PEERS")
	}
	for _, p := range strings.Split(peers, ",") {
		if p = strings.TrimSpace(p); p != "" {
			cfg.peers = append(cfg.peers, p)
		}
	}
	trusted := opts.P2PTrusted
	if trusted == "" {
		trusted = os.Getenv("P2P_TRUSTED")
	}
	for _, t := range strings.Split(trusted, ",") {
		if t = strings.TrimSpace(t); t != "" {
			cfg.trusted = append(cfg.trusted, t)
		}
	}
	return cfg
}

// wrapP2PSaves builds the node and wraps saves. Returns the wrapped
// store and node (nil node when disabled).
func wrapP2PSaves(opts Options, mw *multiworldConfig, saves persist.SaveStore, logger *log.Logger) (persist.SaveStore, *p2psaves.Node, p2pConfig, error) {
	cfg := resolveP2PConfig(opts)
	if !cfg.enabled {
		return saves, nil, cfg, nil
	}
	worldID := 1
	if mw != nil && mw.self.ID != 0 {
		worldID = mw.self.ID
	}
	node, err := p2psaves.NewNode(p2psaves.Config{
		Dir: cfg.dir, WorldID: worldID, Peers: cfg.peers,
		Trusted: cfg.trusted, Logger: logger,
	})
	if err != nil {
		return nil, nil, cfg, fmt.Errorf("p2p saves: %w", err)
	}
	if mw == nil || mw.leases == nil {
		// No central backend owns leases: the quorum lease is
		// the login lease (server.go assigns mw.leases = node),
		// so trades must require it held+renewable.
		node.SetRequireLease(true)
	}
	logger.Printf("[p2p] decentralized saves on: dir %s world %d peers %v pubkey %s",
		cfg.dir, worldID, cfg.peers, node.Identity().PublicHex())
	return &p2psaves.Store{Node: node, Underlying: saves}, node, cfg, nil
}

// installP2PTradeRecording chains the trade-completed seam so each
// completed trade appends a signed trade event to both logs (the
// hook fires once per player, mirrored). Must run after
// installTradeHooks.
func installP2PTradeRecording(node *p2psaves.Node, logger *log.Logger) {
	if node == nil {
		return
	}
	// Pre-commit lease gate: both accounts' quorum leases must
	// be held and freshly renewed before items move, so neither
	// post-trade save can be refused for lease loss after the
	// transfer (one-sided save = item dupe). Bots hold no lease
	// and are skipped, as in trade recording. Character names
	// resolve to accounts inside the node (alt/renamed safe).
	prevGate := game.TradeHookSeam.CanCompleteTrade
	game.TradeHookSeam.CanCompleteTrade = func(player, partner *game.Player) bool {
		if prevGate != nil && !prevGate(player, partner) {
			return false
		}
		for _, p := range []*game.Player{player, partner} {
			if p == nil || p.IsBot {
				continue
			}
			if err := node.EnsureLease(p.Username); err != nil {
				logger.Printf("[p2p] trade refused for %s: %v", p.Username, err)
				return false
			}
		}
		return true
	}
	prev := game.TradeHookSeam.EmitTradeCompleted
	game.TradeHookSeam.EmitTradeCompleted = func(e *game.TradeCompletedEvent) {
		if prev != nil {
			prev(e)
		}
		if e == nil || e.Player == nil || e.Partner == nil || e.Player.IsBot {
			return
		}
		stacks := func(items []game.Item) []p2psaves.ItemStack {
			out := make([]p2psaves.ItemStack, 0, len(items))
			for _, it := range items {
				out = append(out, p2psaves.ItemStack{ID: it.ID(), Amount: int64(it.Amount())})
			}
			return out
		}
		gave, received := stacks(e.Given), stacks(e.Received)
		account := persist.NormalizeUsername(e.Player.Username)
		partner := persist.NormalizeUsername(e.Partner.Username)
		payload := p2psaves.TradePayload{
			TradeID:      p2psaves.TradeIDFor(account, partner, gave, received, time.Now()),
			Counterparty: partner, Gave: gave, Received: received,
		}
		if err := node.RecordTrade(account, persist.ProfileMain, payload); err != nil {
			logger.Printf("[p2p] recording trade for %s: %v", account, err)
		}
	}
}

// startP2PListener serves the peer API; nil listener when disabled.
func startP2PListener(node *p2psaves.Node, cfg p2pConfig, logger *log.Logger) net.Listener {
	if node == nil {
		return nil
	}
	listener, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		logger.Printf("[p2p] peer listener %s: %v", cfg.addr, err)
		return nil
	}
	server := &http.Server{Handler: node.Handler()}
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			logger.Printf("[p2p] peer server: %v", err)
		}
	}()
	logger.Printf("[p2p] peer API listening on %s", cfg.addr)
	return listener
}

// installP2PLeaseLossKick wires quorum-lease loss to kicking the
// player: when this world loses an account's p2p lease (renewal
// quorum failure / another holder / expiry), saves for the account
// are already refused by the node; the player must also leave so
// the new holder's world owns the character. The callback runs in
// its own goroutine; the kick itself marshals onto the tick
// goroutine like the WorldAdmin kick. The lease names the account
// (primary) while the live player may be an alt/renamed character
// of that account, so matching resolves the character through
// the accounts registry, not just name equality.
func installP2PLeaseLossKick(node *p2psaves.Node, world *game.World, adapter *worldAdapter, accounts *persist.Accounts, logger *log.Logger) {
	if node == nil || world == nil || adapter == nil {
		return
	}
	node.SetOnLeaseLost(func(account string) {
		kicked := false
		adapter.tickTasks.run(func() {
			for _, p := range world.Players().All() {
				if p != nil && !p.IsBot && p2pLeaseKickMatch(account, p.Username, accounts) {
					p.RequestLogout()
					kicked = true
				}
			}
		})
		logger.Printf("[p2p] lease lost for %s: player kicked=%v", account, kicked)
	})
}

// p2pLeaseKickMatch reports whether live character username
// belongs to the lease account: same normalized name, or the
// accounts registry maps the character to that account.
func p2pLeaseKickMatch(account, username string, accounts *persist.Accounts) bool {
	if persist.NormalizeUsername(username) == persist.NormalizeUsername(account) {
		return true
	}
	if accounts != nil {
		if owner, ok := accounts.AccountOf(username); ok {
			return persist.NormalizeUsername(owner) == persist.NormalizeUsername(account)
		}
	}
	return false
}
