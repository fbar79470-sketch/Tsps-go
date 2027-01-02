package main

import (
	"errors"
	"io"
	"log"
	"path/filepath"
	"testing"

	"osrs-go-server/internal/p2psaves"
	"osrs-go-server/internal/persist"
)

func TestWrapP2PSavesOffByDefault(t *testing.T) {
	t.Setenv("P2P_SAVES", "")
	underlying := persist.NewMemoryStore()
	wrapped, node, _, err := wrapP2PSaves(Options{}, &multiworldConfig{}, underlying, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if node != nil || wrapped != persist.SaveStore(underlying) {
		t.Fatal("p2p enabled by default")
	}
}

func TestWrapP2PSavesEnabled(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "p2p")
	underlying := persist.NewMemoryStore()
	wrapped, node, cfg, err := wrapP2PSaves(
		Options{P2PSaves: true, P2PDir: dir, P2PAddr: "127.0.0.1:0"},
		&multiworldConfig{}, underlying, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if node == nil || cfg.addr != "127.0.0.1:0" {
		t.Fatalf("node=%v cfg=%+v", node, cfg)
	}
	store, ok := wrapped.(*p2psaves.Store)
	if !ok || store.Underlying != persist.SaveStore(underlying) {
		t.Fatalf("wrapped %T", wrapped)
	}
	// Node satisfies the account lease interface (quorum, no peers).
	var leases accountLeases = node
	release, ok, err := leases.Acquire("tyler")
	if err != nil || !ok {
		t.Fatalf("lease ok=%v err=%v", ok, err)
	}
	release()
	// Peer listener starts and closes.
	listener := startP2PListener(node, cfg, log.New(io.Discard, "", 0))
	if listener == nil {
		t.Fatal("no peer listener")
	}
	_ = listener.Close()
}

type stubLeases struct{}

func (stubLeases) Acquire(account string) (func(), bool, error) {
	return func() {}, true, nil
}

// When no central backend owns leases, the p2p node is the
// login lease backend and trades require its lease; with a
// central backend it must not block trades.
func TestWrapP2PSavesRequireLeaseOnlyWithoutCentral(t *testing.T) {
	_, node, _, err := wrapP2PSaves(
		Options{P2PSaves: true, P2PDir: filepath.Join(t.TempDir(), "p2p")},
		&multiworldConfig{}, persist.NewMemoryStore(), log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := node.EnsureLease("Tyler"); !errors.Is(err, p2psaves.ErrLeaseNotHeld) {
		t.Fatalf("ensure without login lease err = %v, want ErrLeaseNotHeld", err)
	}
	_, node2, _, err := wrapP2PSaves(
		Options{P2PSaves: true, P2PDir: filepath.Join(t.TempDir(), "p2p")},
		&multiworldConfig{leases: stubLeases{}}, persist.NewMemoryStore(), log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := node2.EnsureLease("Tyler"); err != nil {
		t.Fatalf("ensure with central leases: %v", err)
	}
}

// Lease-loss kick matching resolves alt characters to their
// account through the registry.
func TestP2PLeaseKickMatchAltCharacter(t *testing.T) {
	accounts, err := persist.LoadAccounts(filepath.Join(t.TempDir(), "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.Ensure("Alice", 1); err != nil {
		t.Fatal(err)
	}
	accountKey, found := accounts.AccountOf("Alice")
	if !found {
		t.Fatal("account not found")
	}
	if _, err := accounts.AddCharacter(accountKey, "Alicia", 2); err != nil {
		t.Fatal(err)
	}
	if !p2pLeaseKickMatch(accountKey, "Alicia", accounts) {
		t.Fatal("alt character does not match account lease")
	}
	if !p2pLeaseKickMatch(accountKey, "Alice", accounts) {
		t.Fatal("primary does not match account lease")
	}
	if p2pLeaseKickMatch(accountKey, "Bob", accounts) {
		t.Fatal("unrelated character matches account lease")
	}
	if p2pLeaseKickMatch("alice", "Alicia", nil) {
		t.Fatal("alt matched without registry (name-only must not)")
	}
}
