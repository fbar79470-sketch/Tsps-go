package main

import (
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
