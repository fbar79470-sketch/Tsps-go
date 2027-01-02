package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"osrs-go-server/internal/chain"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/p2psaves"
	"osrs-go-server/internal/persist"
)

func chainTestLogger() *log.Logger { return log.New(io.Discard, "", 0) }

func clearChainEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"CHAIN", "CHAIN_DIR", "CHAIN_ADDR", "CHAIN_PEERS",
		"CHAIN_GENESIS", "CHAIN_ANCHOR_FEE", "CHAIN_VERIFIER", "CHAIN_PRODUCE"} {
		t.Setenv(key, "")
	}
}

func TestChainOffByDefault(t *testing.T) {
	clearChainEnv(t)
	underlying := persist.NewMemoryStore()
	saves, svc, err := setupChain(Options{}, nil, nil, underlying, chainTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	if svc != nil || saves != persist.SaveStore(underlying) {
		t.Fatal("chain enabled by default")
	}
	// Nil service start/stop are no-ops (server.go relies on it).
	svc.start()
	svc.stop()
	if cfg := resolveChainConfig(Options{}); cfg.enabled || cfg.anchorFee != 0 || cfg.produce != 0 || cfg.verifier {
		t.Fatalf("default config %+v, want fully off", cfg)
	}
}

func TestChainEnabledTempDirGenesisAndHead(t *testing.T) {
	clearChainEnv(t)
	dir := filepath.Join(t.TempDir(), "chain")
	saves, svc, err := setupChain(Options{
		Chain: true, ChainDir: dir, ChainAddr: "127.0.0.1:0",
	}, nil, nil, persist.NewMemoryStore(), chainTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	if svc == nil || svc.bridge == nil {
		t.Fatal("enabled chain has no service/bridge (default genesis operator is this world)")
	}
	if saves == nil {
		t.Fatal("nil save store")
	}
	// Default genesis created + persisted; identity is faucet/operator.
	if _, err := os.Stat(filepath.Join(dir, "genesis.json")); err != nil {
		t.Fatal(err)
	}
	if got := svc.node.Balance(svc.identity.PublicHex()); got != chain.DefaultParams().SupplyMilli {
		t.Fatalf("faucet balance %d, want full supply", got)
	}
	svc.start()
	defer svc.stop()
	svc.mu.Lock()
	addr := svc.listener.Addr().String()
	svc.mu.Unlock()

	// Signed GET /chain/head (the node API requires a fresh signature).
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/chain/head", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)
	bodyHash := sha256.Sum256(nil)
	msg := fmt.Sprintf("GET /chain/head %s %s", now, hex.EncodeToString(bodyHash[:]))
	req.Header.Set("X-Chain-Signer", svc.identity.PublicHex())
	req.Header.Set("X-Chain-Time", now)
	req.Header.Set("X-Chain-Signature", hex.EncodeToString(svc.identity.Sign([]byte(msg))))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("head status %d: %s", resp.StatusCode, body)
	}
	var head chain.HeadInfo
	if err := json.NewDecoder(resp.Body).Decode(&head); err != nil {
		t.Fatal(err)
	}
	if head.Height != 0 || head.GenesisHash != svc.node.GenesisHash() {
		t.Fatalf("head %+v, want height 0 genesis %s", head, svc.node.GenesisHash())
	}
	// Unsigned request is refused.
	resp2, err := http.Get("http://" + addr + "/chain/head")
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode == http.StatusOK {
		t.Fatal("unsigned head request accepted")
	}
}

func TestChainGenesisAdoptionAndMismatch(t *testing.T) {
	clearChainEnv(t)
	// A genesis whose operator/faucet is someone else.
	other, err := p2psaves.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	genesis, err := chain.DefaultGenesis(other.PublicHex(), time.Now().UnixMilli(), other)
	if err != nil {
		t.Fatal(err)
	}
	genesisPath := filepath.Join(t.TempDir(), "genesis.json")
	data, err := json.MarshalIndent(genesis, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(genesisPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "chain")
	_, svc, err := setupChain(Options{
		Chain: true, ChainDir: dir, ChainAddr: "127.0.0.1:0", ChainGenesis: genesisPath,
	}, nil, nil, persist.NewMemoryStore(), chainTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	if svc.bridge != nil {
		t.Fatal("bridge enabled although this world is not the operator")
	}
	if svc.node.BridgeOperator() != other.PublicHex() {
		t.Fatalf("operator %s, want %s", svc.node.BridgeOperator(), other.PublicHex())
	}
	// Reboot with the same genesis: fine. With a different one: error.
	if _, _, err := setupChain(Options{
		Chain: true, ChainDir: dir, ChainAddr: "127.0.0.1:0", ChainGenesis: genesisPath,
	}, nil, nil, persist.NewMemoryStore(), chainTestLogger()); err != nil {
		t.Fatalf("reboot with same genesis: %v", err)
	}
	third, err := p2psaves.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	otherGenesis, err := chain.DefaultGenesis(third.PublicHex(), time.Now().UnixMilli(), third)
	if err != nil {
		t.Fatal(err)
	}
	otherPath := filepath.Join(t.TempDir(), "genesis.json")
	data, _ = json.Marshal(otherGenesis)
	if err := os.WriteFile(otherPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := setupChain(Options{
		Chain: true, ChainDir: dir, ChainAddr: "127.0.0.1:0", ChainGenesis: otherPath,
	}, nil, nil, persist.NewMemoryStore(), chainTestLogger()); err == nil {
		t.Fatal("mismatched --chain-genesis accepted over existing chain dir")
	}
}

func TestChainCommandDepositWithdraw(t *testing.T) {
	clearChainEnv(t)
	dir := filepath.Join(t.TempDir(), "chain")
	_, svc, err := setupChain(Options{
		Chain: true, ChainDir: dir, ChainAddr: "127.0.0.1:0",
	}, nil, nil, persist.NewMemoryStore(), chainTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	p := game.NewPlayer("Alice", game.Location{X: 3222, Y: 3218})
	p.Inventory().Adds(chain.TradeableBondItemID, 3)
	cmd := func(parts ...string) {
		t.Helper()
		if !svc.handleChainCommand(&game.CommandEvent{Player: p, Parts: parts}) {
			t.Fatalf("command %v not handled", parts)
		}
	}
	cmd("chain", "deposit", "2")
	if got := p.Inventory().GetAmount(chain.TradeableBondItemID); got != 1 {
		t.Fatalf("inventory bonds %d after deposit, want 1", got)
	}
	if bal, err := svc.bridge.BalanceMilli("alice"); err != nil || bal != 2000 {
		t.Fatalf("chain balance %d err=%v, want 2000", bal, err)
	}
	cmd("chain", "withdraw", "1")
	if got := p.Inventory().GetAmount(chain.TradeableBondItemID); got != 2 {
		t.Fatalf("inventory bonds %d after withdraw, want 2", got)
	}
	if bal, _ := svc.bridge.BalanceMilli("alice"); bal != 1000 {
		t.Fatalf("chain balance %d after withdraw, want 1000", bal)
	}
	// Over-withdraw leaves inventory and balance untouched.
	cmd("chain", "withdraw", "5")
	if got := p.Inventory().GetAmount(chain.TradeableBondItemID); got != 2 {
		t.Fatalf("inventory bonds %d after refused withdraw, want 2", got)
	}
	cmd("chain", "balance")
	cmd("chain", "claim")
	cmd("chain")
}

func TestChainAnchorOnSaveWrapper(t *testing.T) {
	seq := uint64(1)
	submitted := 0
	store := &chainAnchoringStore{
		SaveStore: persist.NewMemoryStore(),
		export: func(account string, profile persist.Profile) (*p2psaves.Bundle, error) {
			return &p2psaves.Bundle{Envelope: &p2psaves.Envelope{
				Account: account, Profile: string(profile), Seq: seq,
			}}, nil
		},
		submit: func(bundle *p2psaves.Bundle) error {
			submitted++
			return nil
		},
		logger:       chainTestLogger(),
		syncAnchor:   true,
		lastAnchored: map[string]uint64{},
	}
	save := &persist.PlayerSave{DisplayName: "Alice"}
	if err := store.Save(save, "test"); err != nil {
		t.Fatal(err)
	}
	if submitted != 1 {
		t.Fatalf("submitted %d after first save, want 1", submitted)
	}
	// Same envelope seq (retry): deduped.
	if err := store.Save(save, "test"); err != nil {
		t.Fatal(err)
	}
	if submitted != 1 {
		t.Fatalf("submitted %d after duplicate save, want 1", submitted)
	}
	// New envelope: anchors again.
	seq = 2
	if err := store.Save(save, "test"); err != nil {
		t.Fatal(err)
	}
	if submitted != 2 {
		t.Fatalf("submitted %d after new envelope, want 2", submitted)
	}
	// The underlying save still landed.
	if !store.Exists("alice", persist.ProfileMain) {
		t.Fatal("underlying save missing")
	}
}

// Phase 5: ::chain status works without the bridge, and admin
// transfer/stake/unstake are owner-gated node-identity txs.
func TestChainStatusAndAdminCommands(t *testing.T) {
	clearChainEnv(t)
	dir := filepath.Join(t.TempDir(), "chain")
	_, svc, err := setupChain(Options{
		Chain: true, ChainDir: dir, ChainAddr: "127.0.0.1:0",
	}, nil, nil, persist.NewMemoryStore(), chainTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	p := game.NewPlayer("Alice", game.Location{X: 3222, Y: 3218})
	cmd := func(parts ...string) {
		t.Helper()
		if !svc.handleChainCommand(&game.CommandEvent{Player: p, Parts: parts}) {
			t.Fatalf("command %v not handled", parts)
		}
	}
	// Status available even with bridge nil (simulate non-operator).
	bridge := svc.bridge
	svc.bridge = nil
	cmd("chain", "status")
	cmd("chain", "deposit", "1") // bridge-gated refusal, no panic
	svc.bridge = bridge

	// Admin denied without a rights source (fail closed).
	other, err := p2psaves.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	cmd("chain", "transfer", other.PublicHex(), "5000")
	if got := svc.node.Balance(other.PublicHex()); got != 0 {
		t.Fatalf("non-owner transfer landed: balance %d", got)
	}
	// Owner rights: transfer, stake, unstake land via produce.
	svc.commands = game.NewCommandRegistry()
	svc.commands.SetRightsSource(func(*game.Player) int { return game.RightsOwner })
	cmd("chain", "transfer", other.PublicHex(), "5000")
	if got := svc.node.Balance(other.PublicHex()); got != 5000 {
		t.Fatalf("owner transfer balance %d, want 5000", got)
	}
	cmd("chain", "stake", "2000")
	if got := svc.node.Stake(svc.identity.PublicHex()); got != 2000 {
		t.Fatalf("node stake %d, want 2000", got)
	}
	cmd("chain", "unstake", "500")
	if got := svc.node.Stake(svc.identity.PublicHex()); got != 1500 {
		t.Fatalf("node stake %d after unstake, want 1500", got)
	}
	if got := svc.node.Unbonding(svc.identity.PublicHex()); got != 500 {
		t.Fatalf("node unbonding %d, want 500", got)
	}
	cmd("chain", "status")
}
