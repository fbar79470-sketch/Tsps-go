package main

// Blockchain Phase 4/5 wiring: bond bridge + chain node in the
// server, OFF BY DEFAULT. Nothing here runs unless --chain /
// CHAIN=1; with the chain off, setupChain returns the save store
// untouched and no listener, goroutine, command or file is created.
// See docs/BLOCKCHAIN.md for the operator guide and trust limits.
//
// Wiring shape (kept additive for rebase ease): this file plus
// small Options/Server fields and flag additions in main.go. The
// chain identity reuses the Phase 183 p2p node identity when p2p
// saves are on (one world key for envelopes, anchors and bridge),
// otherwise a chain identity file in the chain dir.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/chain"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/p2psaves"
	"osrs-go-server/internal/persist"
	"osrs-go-server/internal/plugins"
)

type chainConfig struct {
	enabled   bool
	dir       string
	addr      string
	peers     []string
	genesis   string // path to a genesis JSON to adopt on first boot
	anchorFee uint64 // milli-bonds; 0 = no anchor-on-save
	verifier  bool
	produce   time.Duration // block production interval; 0 = off
}

func resolveChainConfig(opts Options) chainConfig {
	cfg := chainConfig{
		enabled:   opts.Chain,
		dir:       opts.ChainDir,
		addr:      opts.ChainAddr,
		genesis:   opts.ChainGenesis,
		anchorFee: opts.ChainAnchorFee,
		verifier:  opts.ChainVerifier,
		produce:   opts.ChainProduce,
	}
	if !cfg.enabled && os.Getenv("CHAIN") == "1" {
		cfg.enabled = true
	}
	if cfg.dir == "" {
		cfg.dir = os.Getenv("CHAIN_DIR")
	}
	if cfg.dir == "" {
		cfg.dir = filepath.Join("data", "chain")
	}
	if cfg.addr == "" {
		cfg.addr = os.Getenv("CHAIN_ADDR")
	}
	if cfg.addr == "" {
		cfg.addr = ":49630"
	}
	if cfg.genesis == "" {
		cfg.genesis = os.Getenv("CHAIN_GENESIS")
	}
	if cfg.anchorFee == 0 {
		if raw := os.Getenv("CHAIN_ANCHOR_FEE"); raw != "" {
			if fee, err := strconv.ParseUint(raw, 10, 64); err == nil {
				cfg.anchorFee = fee
			}
		}
	}
	if !cfg.verifier && os.Getenv("CHAIN_VERIFIER") == "1" {
		cfg.verifier = true
	}
	if cfg.produce == 0 {
		if raw := os.Getenv("CHAIN_PRODUCE"); raw != "" {
			if d, err := time.ParseDuration(raw); err == nil {
				cfg.produce = d
			}
		}
	}
	peers := opts.ChainPeers
	if peers == "" {
		peers = os.Getenv("CHAIN_PEERS")
	}
	for _, p := range strings.Split(peers, ",") {
		if p = strings.TrimSpace(p); p != "" {
			cfg.peers = append(cfg.peers, p)
		}
	}
	return cfg
}

// chainService is the running chain node plus its bridge, loops and
// listener. Nil when the chain is disabled; start/stop are nil-safe
// so server.go needs no conditionals.
type chainService struct {
	cfg      chainConfig
	node     *chain.Node
	bridge   *chain.BridgeService // nil when this world is not the bridge operator
	identity *p2psaves.Identity
	p2pNode  *p2psaves.Node
	logger   *log.Logger

	commands *game.CommandRegistry // for admin subcommand rights checks

	mu       sync.Mutex
	listener net.Listener
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

// setupChain builds the chain node (and bridge, command, anchor
// wrapper) when enabled. Returns the possibly anchor-wrapped save
// store and the service (nil when disabled).
func setupChain(opts Options, hub *plugins.Hub, p2pNode *p2psaves.Node, saves persist.SaveStore, logger *log.Logger) (persist.SaveStore, *chainService, error) {
	cfg := resolveChainConfig(opts)
	if !cfg.enabled {
		return saves, nil, nil
	}
	identity, err := chainIdentity(cfg, p2pNode)
	if err != nil {
		return nil, nil, err
	}
	c, created, err := loadOrCreateChain(cfg, identity, logger)
	if err != nil {
		return nil, nil, err
	}
	peers := make([]chain.Peer, 0, len(cfg.peers))
	for _, p := range cfg.peers {
		peers = append(peers, chain.Peer{URL: p})
	}
	node, err := chain.NewNode(chain.NodeConfig{
		Identity: identity, Chain: c, Peers: peers, Dir: cfg.dir,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("chain: %w", err)
	}
	svc := &chainService{cfg: cfg, node: node, identity: identity, p2pNode: p2pNode, logger: logger}

	height, head := node.Head()
	logger.Printf("[chain] bond chain on: dir %s addr %s peers %v identity %s",
		cfg.dir, cfg.addr, cfg.peers, identity.PublicHex())
	logger.Printf("[chain] head height %d hash %s genesis %s balance %d milli stake %d milli",
		height, head, node.GenesisHash(), node.Balance(identity.PublicHex()), node.Stake(identity.PublicHex()))
	logger.Printf("[chain] bridge operator %s reserve %d milli (%.3f bonds)",
		node.BridgeOperator(), node.BridgeReserveMilli(), float64(node.BridgeReserveMilli())/chain.MilliPerBond)
	if created {
		logger.Printf("[chain] WARNING: created a NEW default genesis in %s: entire supply allocated to this world's identity as faucet+bridge operator. "+
			"For a shared chain, stop, delete the dir, and boot with --chain-genesis <agreed genesis.json> instead. Back up the identity key: losing it loses the faucet/reserve.", cfg.dir)
	}

	// Bridge only when this world holds the operator key; other
	// worlds relay/verify but cannot countersign deposits.
	if identity.PublicHex() == node.BridgeOperator() {
		svc.bridge = &chain.BridgeService{
			Node:     node,
			Operator: identity,
			Accounts: &chain.FileBridgeAccounts{Dir: filepath.Join(cfg.dir, "bridge-accounts")},
			Ledger:   &chain.FileClaimLedger{Path: filepath.Join(cfg.dir, "minted-claims.log")},
			// Bridge ops try to settle immediately; --chain-produce
			// is the separate periodic loop. If this node is not
			// proposer-eligible the tx simply stays pending.
			Produce: true,
		}
	} else {
		logger.Printf("[chain] this world is not the bridge operator (%s); ::chain deposit/withdraw unavailable here", node.BridgeOperator())
	}
	if hub != nil {
		if reg := hub.Commands(); reg != nil {
			svc.commands = reg
			reg.Register("chain", svc.handleChainCommand, game.RightsNone,
				"Bond chain: ::chain balance|deposit <n>|withdraw <n>|claim|status (admin: transfer|stake|unstake)")
		}
	}

	if cfg.anchorFee > 0 {
		if p2pNode == nil {
			logger.Printf("[chain] WARNING: --chain-anchor-fee %d set but p2p saves are off; anchor-on-save needs --p2p-saves, skipping", cfg.anchorFee)
		} else {
			if min := node.Genesis().Params.MinAnchorFeeMilli; cfg.anchorFee < min {
				logger.Printf("[chain] WARNING: anchor fee %d below chain minimum %d; anchors will be rejected", cfg.anchorFee, min)
			}
			saves = &chainAnchoringStore{
				SaveStore: saves,
				export:    p2pNode.Export,
				submit: func(bundle *p2psaves.Bundle) error {
					_, err := node.SubmitAnchor(&chain.Bundle{Envelope: bundle.Envelope, Events: bundle.Events}, cfg.anchorFee)
					return err
				},
				logger:       logger,
				lastAnchored: map[string]uint64{},
			}
			logger.Printf("[chain] anchor-on-save on: fee %d milli per save (balance must cover it; every autosave anchors)", cfg.anchorFee)
		}
	}
	if cfg.verifier {
		logger.Printf("[chain] verifier loop on (proofs only land while this identity is staked >= minimum and not the anchor payer)")
	}
	if cfg.produce > 0 {
		logger.Printf("[chain] block production every %s (only lands while proposer-eligible: staked, or genesis signer while no stake exists)", cfg.produce)
	}
	return saves, svc, nil
}

// chainIdentity reuses the p2p node identity when present, else a
// dedicated identity file in the chain dir.
func chainIdentity(cfg chainConfig, p2pNode *p2psaves.Node) (*p2psaves.Identity, error) {
	if p2pNode != nil {
		return p2pNode.Identity(), nil
	}
	id, err := p2psaves.LoadOrCreateIdentity(filepath.Join(cfg.dir, "identity.key"))
	if err != nil {
		return nil, fmt.Errorf("chain identity: %w", err)
	}
	return id, nil
}

// loadOrCreateChain loads the chain dir when it already holds a
// genesis, adopts --chain-genesis on first boot, or creates the
// default genesis (own identity = faucet + bridge operator, whole
// supply) and reports created=true so the caller can warn loudly.
// A --chain-genesis that disagrees with an existing dir is an
// error, never a silent switch of chains.
func loadOrCreateChain(cfg chainConfig, identity *p2psaves.Identity, logger *log.Logger) (c *chain.Chain, created bool, err error) {
	if _, statErr := os.Stat(filepath.Join(cfg.dir, "genesis.json")); statErr == nil {
		c, err := chain.LoadChain(cfg.dir)
		if err != nil {
			return nil, false, fmt.Errorf("chain: loading %s: %w", cfg.dir, err)
		}
		if cfg.genesis != "" {
			want, err := readGenesisFile(cfg.genesis)
			if err != nil {
				return nil, false, err
			}
			wantHash, err := want.Hash()
			if err != nil {
				return nil, false, err
			}
			if wantHash != c.GenesisHash() {
				return nil, false, fmt.Errorf("chain: --chain-genesis %s (hash %s) does not match existing chain dir %s (genesis %s); refusing to switch chains",
					cfg.genesis, wantHash, cfg.dir, c.GenesisHash())
			}
		}
		return c, false, nil
	}
	if cfg.genesis != "" {
		genesis, err := readGenesisFile(cfg.genesis)
		if err != nil {
			return nil, false, err
		}
		c, err := chain.NewChain(genesis)
		if err != nil {
			return nil, false, fmt.Errorf("chain: --chain-genesis %s: %w", cfg.genesis, err)
		}
		if err := chain.SaveChain(cfg.dir, c); err != nil {
			return nil, false, fmt.Errorf("chain: saving adopted genesis: %w", err)
		}
		hash, _ := genesis.Hash()
		logger.Printf("[chain] adopted genesis %s from %s into %s", hash, cfg.genesis, cfg.dir)
		return c, false, nil
	}
	genesis, err := chain.DefaultGenesis(identity.PublicHex(), time.Now().UnixMilli(), identity)
	if err != nil {
		return nil, false, fmt.Errorf("chain: default genesis: %w", err)
	}
	c, err = chain.NewChain(genesis)
	if err != nil {
		return nil, false, err
	}
	if err := chain.SaveChain(cfg.dir, c); err != nil {
		return nil, false, fmt.Errorf("chain: saving default genesis: %w", err)
	}
	return c, true, nil
}

func readGenesisFile(path string) (*chain.Genesis, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("chain: reading genesis %s: %w", path, err)
	}
	var genesis chain.Genesis
	if err := json.Unmarshal(data, &genesis); err != nil {
		return nil, fmt.Errorf("chain: parsing genesis %s: %w", path, err)
	}
	if err := genesis.Validate(); err != nil {
		return nil, fmt.Errorf("chain: genesis %s invalid: %w", path, err)
	}
	return &genesis, nil
}

// start serves the chain peer API and launches the configured
// loops. Nil-safe (disabled chain).
func (s *chainService) start() {
	if s == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()

	listener, err := net.Listen("tcp", s.cfg.addr)
	if err != nil {
		s.logger.Printf("[chain] peer listener %s: %v", s.cfg.addr, err)
	} else {
		s.mu.Lock()
		s.listener = listener
		s.mu.Unlock()
		server := &http.Server{Handler: s.node.Handler()}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
				s.logger.Printf("[chain] peer server: %v", err)
			}
		}()
		s.logger.Printf("[chain] peer API listening on %s (bind private/Tailscale/Yggdrasil; signed requests, no NAT traversal)", s.cfg.addr)
	}

	if len(s.cfg.peers) > 0 {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			if synced, err := s.node.SyncPeers(ctx); err != nil {
				s.logger.Printf("[chain] initial peer sync: %d synced, %v", synced, err)
			} else if synced > 0 {
				height, head := s.node.Head()
				s.logger.Printf("[chain] initial peer sync done: head height %d hash %s", height, head)
			}
			for _, peer := range s.cfg.peers {
				if err := s.node.ExchangePeersWith(peer); err != nil {
					s.logger.Printf("[chain] peer exchange with %s: %v", peer, err)
				}
			}
		}()
	}
	if s.cfg.produce > 0 {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			ticker := time.NewTicker(s.cfg.produce)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					// Sync first so production extends the longest
					// known chain; failures are routine (peer down).
					_, _ = s.node.SyncPeers(ctx)
					if _, err := s.node.ProduceBlock(0); err != nil {
						s.logger.Printf("[chain] produce block: %v", err)
					}
				}
			}
		}()
	}
	if s.cfg.verifier {
		trust, err := s.verifierTrust()
		if err != nil {
			s.logger.Printf("[chain] verifier trust: %v (verifier loop not started)", err)
		} else {
			verifier := &chain.Verifier{Identity: s.identity, Trust: trust}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				_ = chain.RunVerifier(ctx, s.node, verifier, 30*time.Second)
			}()
		}
	}
}

// verifierTrust: the p2p node's trust set when p2p saves are on
// (own identity + --p2p-trusted), else own identity only — proofs
// then only cover bundles this world signed itself.
func (s *chainService) verifierTrust() (*p2psaves.TrustSet, error) {
	if s.p2pNode != nil {
		return s.p2pNode.Trust(), nil
	}
	return p2psaves.NewTrustSet(s.identity, nil)
}

// stop cancels loops and closes the listener. Nil-safe.
func (s *chainService) stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	cancel, listener := s.cancel, s.listener
	s.cancel, s.listener = nil, nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if listener != nil {
		_ = listener.Close()
	}
	s.wg.Wait()
}

// --- anchor-on-save -------------------------------------------------

// chainAnchoringStore wraps the (p2p) save store: after a save
// lands, the fresh envelope bundle is anchored on chain at the
// configured fee, paid by this world's identity. Anchoring is
// best-effort and off the save path (goroutine): a chain failure
// never fails or delays a save, it is logged. One anchor per
// (account, profile, envelope seq) — the wrapper dedupes retries,
// and chain validation rejects duplicates regardless. Every save
// (autosaves included) anchors and spends the fee; operators pick
// the fee accordingly.
type chainAnchoringStore struct {
	persist.SaveStore
	export func(account string, profile persist.Profile) (*p2psaves.Bundle, error)
	submit func(bundle *p2psaves.Bundle) error
	logger *log.Logger
	// syncAnchor runs anchoring inline; tests only.
	syncAnchor bool

	mu           sync.Mutex
	lastAnchored map[string]uint64
}

func (s *chainAnchoringStore) Save(save *persist.PlayerSave, reason string) error {
	if err := s.SaveStore.Save(save, reason); err != nil {
		return err
	}
	if s.syncAnchor {
		s.anchor(save)
	} else {
		go s.anchor(save)
	}
	return nil
}

func (s *chainAnchoringStore) anchor(save *persist.PlayerSave) {
	account := persist.NormalizeUsername(save.DisplayName)
	profile := save.EffectiveProfile()
	bundle, err := s.export(account, profile)
	if err != nil || bundle == nil || bundle.Envelope == nil {
		if err != nil {
			s.logger.Printf("[chain] anchor-on-save export %s/%s: %v", account, profile, err)
		}
		return
	}
	key := account + "/" + string(profile)
	s.mu.Lock()
	if bundle.Envelope.Seq <= s.lastAnchored[key] {
		s.mu.Unlock()
		return
	}
	s.lastAnchored[key] = bundle.Envelope.Seq
	s.mu.Unlock()
	if err := s.submit(bundle); err != nil {
		s.logger.Printf("[chain] anchor-on-save %s/%s seq %d: %v", account, profile, bundle.Envelope.Seq, err)
	}
}

// --- ::chain command ------------------------------------------------

// playerBondInventory adapts a player's carried inventory to the
// bridge seam (tradeable bonds only, inventory only — bank/pouch
// bonds must be withdrawn to inventory first).
type playerBondInventory struct{ p *game.Player }

func (inv playerBondInventory) BondCount() int {
	if inv.p == nil || inv.p.Inventory() == nil {
		return 0
	}
	return inv.p.Inventory().GetAmount(chain.TradeableBondItemID)
}

func (inv playerBondInventory) FreeBondSlots() int {
	if inv.p == nil || inv.p.Inventory() == nil {
		return 0
	}
	return inv.p.Inventory().GetFreeSlots()
}

func (inv playerBondInventory) RemoveBonds(n int) bool {
	before := inv.BondCount()
	if before < n {
		return false
	}
	inv.p.Inventory().DeleteNumber(chain.TradeableBondItemID, n)
	inv.p.Inventory().RefreshItems()
	return inv.BondCount() == before-n
}

func (inv playerBondInventory) AddBonds(n int) bool {
	if inv.FreeBondSlots() < n {
		return false
	}
	before := inv.BondCount()
	inv.p.Inventory().Adds(chain.TradeableBondItemID, n)
	inv.p.Inventory().RefreshItems()
	got := inv.BondCount() - before
	if got != n {
		if got > 0 {
			inv.p.Inventory().DeleteNumber(chain.TradeableBondItemID, got)
			inv.p.Inventory().RefreshItems()
		}
		return false
	}
	return true
}

func formatMilli(milli uint64) string {
	return fmt.Sprintf("%d.%03d bonds (%d milli)", milli/chain.MilliPerBond, milli%chain.MilliPerBond, milli)
}

// handleChainCommand implements ::chain balance|deposit|withdraw|claim.
// Runs on the tick goroutine (command dispatch), so inventory moves
// are tick-safe; bridge tx submission may gossip to peers, which is
// bounded by the node HTTP client timeout and only happens on an
// explicit player command.
func (s *chainService) handleChainCommand(e *game.CommandEvent) bool {
	if e == nil || e.Player == nil {
		return true
	}
	p := e.Player
	inv := playerBondInventory{p: p}
	args := e.Parts[1:]
	usage := func() {
		p.SendMessage("Usage: ::chain balance | deposit <bonds> | withdraw <bonds> | claim | status")
		p.SendMessage("Deposit burns tradeable bonds from your inventory; withdraw mints them back (whole bonds only).")
		p.SendMessage("Owner+: ::chain transfer <pubkey> <milli> | stake <milli> | unstake <milli> (node identity).")
	}
	if len(args) == 0 {
		usage()
		return true
	}
	// Status and admin subcommands work whether or not this world
	// operates the bridge; deposit/withdraw/claim/balance below
	// stay bridge-gated.
	switch strings.ToLower(args[0]) {
	case "status":
		st := s.node.Status()
		p.SendMessage(fmt.Sprintf("Chain height %d finalized %d head %s genesis %s.",
			st.Height, st.FinalizedHeight, st.HeadHash, st.GenesisHash))
		p.SendMessage(fmt.Sprintf("Supply %s burned %s escrow %s staked %s unbonding %s.",
			formatMilli(st.SupplyMilli), formatMilli(st.BurnedMilli), formatMilli(st.EscrowMilli),
			formatMilli(st.TotalStakedMilli), formatMilli(st.TotalUnbondingMilli)))
		p.SendMessage(fmt.Sprintf("Anchors %v. Bridge operator %s reserve %s. Peers %d mempool %d.",
			st.AnchorsByStatus, st.BridgeOperator, formatMilli(st.BridgeReserveMilli), st.Peers, st.Mempool))
		p.SendMessage(fmt.Sprintf("Node %s balance %s stake %s unbonding %s.",
			st.Pubkey, formatMilli(st.OwnBalanceMilli), formatMilli(st.OwnStakeMilli), formatMilli(st.OwnUnbondingMilli)))
		return true
	case "transfer", "stake", "unstake":
		s.handleChainAdmin(p, args)
		return true
	}
	if s.bridge == nil {
		p.SendMessage("The bond chain bridge is not operated by this world. (::chain status works here.)")
		return true
	}
	switch strings.ToLower(args[0]) {
	case "balance":
		balance, err := s.bridge.BalanceMilli(p.Username)
		if err != nil {
			p.SendMessage("Chain balance unavailable: " + err.Error())
			return true
		}
		pub, _ := s.bridge.AccountPubkey(p.Username)
		height, _ := s.node.Head()
		p.SendMessage(fmt.Sprintf("Chain balance: %s. Account %s, chain height %d, bridge reserve %s.",
			formatMilli(balance), pub, height, formatMilli(s.bridge.ReserveMilli())))
	case "deposit", "withdraw":
		if len(args) != 2 {
			usage()
			return true
		}
		count, err := strconv.ParseUint(args[1], 10, 64)
		if err != nil || count == 0 {
			p.SendMessage("Bond count must be a positive whole number.")
			return true
		}
		if args[0] == "deposit" {
			res, err := s.bridge.Deposit(p.Username, inv, count)
			if err != nil {
				p.SendMessage("Deposit failed: " + err.Error())
				return true
			}
			if res.Included {
				p.SendMessage(fmt.Sprintf("Deposited %d bond(s). Chain balance: %s.", count, formatMilli(res.BalanceMilli)))
			} else {
				p.SendMessage(fmt.Sprintf("Deposit of %d bond(s) submitted and pending inclusion; the items are burned and credit lands with the next block.", count))
			}
		} else {
			res, err := s.bridge.Withdraw(p.Username, inv, count)
			if err != nil {
				p.SendMessage("Withdraw failed: " + err.Error())
				return true
			}
			switch {
			case res.Minted:
				p.SendMessage(fmt.Sprintf("Withdrew %d bond(s) to your inventory. Chain balance: %s.", count, formatMilli(res.BalanceMilli)))
			case res.Included:
				p.SendMessage("Withdraw settled but the bonds do not fit in your inventory; free slots and use ::chain claim.")
			default:
				p.SendMessage("Withdraw submitted and pending inclusion; use ::chain claim once it lands.")
			}
		}
	case "claim":
		minted, pending, err := s.bridge.ClaimPending(p.Username, inv)
		if err != nil {
			p.SendMessage("Claim failed: " + err.Error())
			return true
		}
		if minted > 0 {
			p.SendMessage(fmt.Sprintf("Claimed %d bond(s) into your inventory.", minted))
		}
		if pending > 0 {
			p.SendMessage(fmt.Sprintf("%d withdrawal claim(s) still pending (inventory space or redeem inclusion).", pending))
		}
		if minted == 0 && pending == 0 {
			p.SendMessage("No pending withdrawal claims.")
		}
	default:
		usage()
	}
	return true
}

// handleChainAdmin implements the owner-gated node-identity admin
// subcommands (Phase 5): transfer <pubkey> <milli>, stake <milli>,
// unstake <milli>. The command itself is registered RightsNone (so
// players can use the bridge), so the rights floor is checked here
// against the registry's rights source; no registry reads as
// RightsNone and denies (fail closed). Txs are signed by the node
// identity, mempooled, gossiped best-effort, and a block production
// is attempted so they settle in one step when eligible.
func (s *chainService) handleChainAdmin(p *game.Player, args []string) {
	if s.commands == nil || s.commands.RightsID(p) < game.RightsOwner {
		p.SendMessage("::chain transfer/stake/unstake are owner-only (node identity funds).")
		return
	}
	own := s.identity.PublicHex()
	nonce := s.node.NextNonce(own)
	var tx chain.Tx
	switch strings.ToLower(args[0]) {
	case "transfer":
		if len(args) != 3 {
			p.SendMessage("Usage: ::chain transfer <pubkey> <milli>")
			return
		}
		amount, err := strconv.ParseUint(args[2], 10, 64)
		if err != nil || amount == 0 {
			p.SendMessage("Amount must be a positive milli-bond count.")
			return
		}
		tx = chain.TransferTx(own, strings.ToLower(args[1]), amount, nonce)
	case "stake", "unstake":
		if len(args) != 2 {
			p.SendMessage("Usage: ::chain " + strings.ToLower(args[0]) + " <milli>")
			return
		}
		amount, err := strconv.ParseUint(args[1], 10, 64)
		if err != nil || amount == 0 {
			p.SendMessage("Amount must be a positive milli-bond count.")
			return
		}
		if strings.ToLower(args[0]) == "stake" {
			tx = chain.StakeTx(own, amount, nonce)
		} else {
			tx = chain.UnstakeTx(own, amount, nonce)
		}
	}
	if err := chain.SignTx(s.identity, &tx); err != nil {
		p.SendMessage("Chain admin tx failed: " + err.Error())
		return
	}
	if _, err := s.node.AddTx(tx); err != nil {
		p.SendMessage("Chain admin tx rejected: " + err.Error())
		return
	}
	_ = s.node.GossipTx(tx)
	included := false
	if _, err := s.node.ProduceBlock(0); err == nil {
		included = s.node.Nonce(own) > nonce
	}
	hash, _ := tx.Hash()
	if included {
		p.SendMessage(fmt.Sprintf("Chain %s included (tx %s). Node balance %s stake %s unbonding %s.",
			strings.ToLower(args[0]), hash, formatMilli(s.node.Balance(own)),
			formatMilli(s.node.Stake(own)), formatMilli(s.node.Unbonding(own))))
	} else {
		p.SendMessage(fmt.Sprintf("Chain %s submitted pending inclusion (tx %s); this node could not produce a block.", strings.ToLower(args[0]), hash))
	}
}
