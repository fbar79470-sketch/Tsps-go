package p2psaves

import (
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"osrs-go-server/internal/persist"
)

// Regression: gossip advances B's ledger head without writing
// B's character save. Player visits B (1000 coins), moves to A,
// trades the coins away (A saves seq 2, gossips to B), returns
// to B: Load must apply the head, not return B's stale local
// save with the coins resurrected. A save based on the stale
// character is refused before it lands anywhere.
func TestStaleSaveOnLoginAfterGossip(t *testing.T) {
	nodeB := testNode(t, 2, nil, nil)
	serverB := httptest.NewServer(nodeB.Handler())
	defer serverB.Close()
	nodeA := testNode(t, 1, []string{serverB.URL}, []string{nodeB.Identity().PublicHex()})
	serverA := httptest.NewServer(nodeA.Handler())
	defer serverA.Close()
	nodeB.cfg.Peers = []string{serverA.URL}
	nodeB.trust.Add(nodeA.Identity().Public)

	storeA := &Store{Node: nodeA, Underlying: persist.NewMemoryStore()}
	underB := persist.NewMemoryStore()
	storeB := &Store{Node: nodeB, Underlying: underB}

	// On B: character created with 1000 coins, saved seq 1,
	// gossiped to A.
	save := testSave("Tyler")
	if err := storeB.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	if head := nodeA.Head("Tyler", persist.ProfileMain); head == nil || head.Seq != 1 {
		t.Fatalf("A head after gossip = %+v, want seq 1", head)
	}
	// On A: login applies the head, trades coins away, saves
	// seq 2, gossips to B. B's character save is untouched.
	loadedA, err := storeA.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if loadedA.Inventory[0].Amount != 1000 {
		t.Fatalf("A load amount %d, want 1000", loadedA.Inventory[0].Amount)
	}
	loadedA.Inventory[0].Amount = 0
	if err := storeA.Save(loadedA, "trade"); err != nil {
		t.Fatal(err)
	}
	if head := nodeB.Head("Tyler", persist.ProfileMain); head == nil || head.Seq != 2 {
		t.Fatalf("B head after gossip = %+v, want seq 2", head)
	}
	if got := nodeB.AppliedSeq("Tyler", persist.ProfileMain); got != 1 {
		t.Fatalf("B applied seq %d, want 1 (gossip must not mark applied)", got)
	}
	stale, err := underB.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if stale.Inventory[0].Amount != 1000 {
		t.Fatalf("B local save amount %d, want stale 1000 pre-load", stale.Inventory[0].Amount)
	}
	// A save from the stale character is refused and does not
	// land in B's underlying store.
	stale.Inventory[0].Amount = 999
	if err := storeB.Save(stale, "autosave"); !errors.Is(err, ErrStaleSave) {
		t.Fatalf("stale save err = %v, want ErrStaleSave", err)
	}
	stored, err := underB.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Inventory[0].Amount != 1000 {
		t.Fatalf("refused stale save landed: amount %d", stored.Inventory[0].Amount)
	}
	// Back on B: login applies head seq 2 — coins stay traded.
	loadedB, err := storeB.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if loadedB.Inventory[0].Amount != 0 {
		t.Fatalf("B load resurrected coins: amount %d, want 0", loadedB.Inventory[0].Amount)
	}
	if got := nodeB.AppliedSeq("Tyler", persist.ProfileMain); got != 2 {
		t.Fatalf("B applied seq %d after load, want 2", got)
	}
	// Applied state survives restart: a fresh node over B's dir
	// loads the same (non-stale) character without re-import
	// confusion, and saving works again.
	reloaded, err := NewNode(Config{Dir: nodeB.cfg.Dir, WorldID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.AppliedSeq("Tyler", persist.ProfileMain); got != 2 {
		t.Fatalf("applied seq after restart %d, want 2", got)
	}
	storeB2 := &Store{Node: reloaded, Underlying: underB}
	again, err := storeB2.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if again.Inventory[0].Amount != 0 {
		t.Fatalf("load after restart amount %d, want 0", again.Inventory[0].Amount)
	}
	again.Inventory[0].Amount = 10
	if err := storeB2.Save(again, "logout"); err != nil {
		t.Fatalf("save after applying head: %v", err)
	}
}

// EnsureLease is the pre-trade gate: no lease on a
// lease-requiring node refuses, a held lease renews
// synchronously when inside half its TTL, and a lost/expired
// lease refuses (so the trade never starts).
func TestEnsureLeaseGate(t *testing.T) {
	now := time.Now()
	node, err := NewNode(Config{
		Dir: t.TempDir(), WorldID: 1, RequireLease: true,
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := node.EnsureLease("Tyler"); !errors.Is(err, ErrLeaseNotHeld) {
		t.Fatalf("ensure without lease err = %v, want ErrLeaseNotHeld", err)
	}
	release, ok, err := node.Acquire("tyler")
	if err != nil || !ok {
		t.Fatalf("acquire ok=%v err=%v", ok, err)
	}
	defer release()
	if err := node.EnsureLease("Tyler"); err != nil {
		t.Fatalf("ensure fresh lease: %v", err)
	}
	// Inside half TTL: synchronous renewal extends expiry.
	now = now.Add(LeaseTTL/2 + time.Second)
	if err := node.EnsureLease("Tyler"); err != nil {
		t.Fatalf("ensure renewing lease: %v", err)
	}
	node.mu.Lock()
	expiry := node.held["tyler"].expiry
	node.mu.Unlock()
	if expiry <= now.Add(LeaseTTL/2).UnixMilli() {
		t.Fatalf("renewal did not extend expiry: %d vs now %d", expiry, now.UnixMilli())
	}
	// Past expiry with no renewal: lost, gate refuses.
	now = now.Add(LeaseTTL + time.Second)
	if err := node.EnsureLease("Tyler"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("ensure expired lease err = %v, want ErrLeaseLost", err)
	}
	// A node that is not the lease backend does not block.
	other := testNode(t, 2, nil, nil)
	if err := other.EnsureLease("Tyler"); err != nil {
		t.Fatalf("ensure on non-lease node: %v", err)
	}
}

// Alt/renamed character: lease taken under the account
// (primary) name still refuses the alt character's saves and
// trades after lease loss, via the identity resolver.
func TestRenamedCharacterLeaseRefusal(t *testing.T) {
	now := time.Now()
	node, err := NewNode(Config{
		Dir: t.TempDir(), WorldID: 1, RequireLease: true,
		Now: func() time.Time { return now },
		AccountOf: func(character string) (string, bool) {
			if persist.NormalizeUsername(character) == "alicia" {
				return "alice", true
			}
			return "", false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Login lease is under the account key.
	release, ok, err := node.Acquire("alice")
	if err != nil || !ok {
		t.Fatalf("acquire ok=%v err=%v", ok, err)
	}
	defer release()
	if err := node.EnsureLease("Alicia"); err != nil {
		t.Fatalf("ensure lease for alt character: %v", err)
	}
	store := &Store{Node: node, Underlying: persist.NewMemoryStore()}
	if err := store.Save(testSave("Alicia"), "autosave"); err != nil {
		t.Fatal(err)
	}
	// Lease expires: alt's save and trade gate refuse, and
	// LeaseLost resolves the alt to the account.
	now = now.Add(LeaseTTL + time.Second)
	if !node.LeaseLost("Alicia") {
		t.Fatal("LeaseLost(alt) = false after account lease expiry")
	}
	if err := store.Save(testSave("Alicia"), "logout"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("alt save after lease loss err = %v, want ErrLeaseLost", err)
	}
	if err := node.EnsureLease("Alicia"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("alt ensure after lease loss err = %v, want ErrLeaseLost", err)
	}
	if err := node.RecordTrade("Alicia", persist.ProfileMain, TradePayload{
		TradeID: "t1", Counterparty: "bob",
	}); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("alt trade record after lease loss err = %v, want ErrLeaseLost", err)
	}
}

// Crash scenario: trade recorded on B, B crashes before the
// save (tail survives restart), player saves on A instead, then
// B restarts and receives A's chain — peer chain wins, tail
// truncated, no fork quarantine. Divergence inside the
// committed prefix remains a recorded fork.
func TestCrashUncommittedTailPeerChainWins(t *testing.T) {
	nodeA := testNode(t, 1, nil, nil)
	storeA := &Store{Node: nodeA, Underlying: persist.NewMemoryStore()}
	save := testSave("Tyler")
	if err := storeA.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	bundle1, err := nodeA.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	nodeB := testNode(t, 2, nil, []string{nodeA.Identity().PublicHex()})
	underB := persist.NewMemoryStore()
	storeB := &Store{Node: nodeB, Underlying: underB}
	if _, err := storeB.Import(bundle1); err != nil {
		t.Fatal(err)
	}
	// Trade on B recorded, then crash before any save.
	if err := nodeB.RecordTrade("Tyler", persist.ProfileMain, TradePayload{
		TradeID: "crash-trade", Counterparty: "bob",
		Gave: []ItemStack{{ID: 995, Amount: 1000}},
	}); err != nil {
		t.Fatal(err)
	}
	// Player logs in on A and saves seq 2 (coins gone there).
	save.Inventory[0].Amount = 0
	if err := storeA.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	bundle2, err := nodeA.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	// B restarts (trade tail kept by recovery), then gossip of
	// seq 2 arrives.
	reloadedB, err := NewNode(Config{
		Dir: nodeB.cfg.Dir, WorldID: 2,
		Trusted: []string{nodeA.Identity().PublicHex()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := reloadedB.AcceptBundle(bundle2); err != nil {
		t.Fatalf("peer chain after crash rejected: %v", err)
	}
	if forks := reloadedB.Forks(); len(forks) != 0 {
		t.Fatalf("false fork after crash: %+v", forks)
	}
	storeB2 := &Store{Node: reloadedB, Underlying: underB}
	loaded, err := storeB2.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Inventory[0].Amount != 0 {
		t.Fatalf("load after crash amount %d, want 0", loaded.Inventory[0].Amount)
	}

	// Committed-prefix divergence is still a fork: tamper B's
	// committed log, then A's seq 3 must quarantine.
	save.Inventory[0].Amount = 5
	if err := storeA.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	bundle3, err := nodeA.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	l, err := reloadedB.loadLogLocked("tyler", "tyler", "main")
	if err != nil {
		t.Fatal(err)
	}
	l.Events[0].Hash = "tampered"
	if err := reloadedB.persistLogLocked("tyler", l.Events); err != nil {
		t.Fatal(err)
	}
	if err := reloadedB.AcceptBundle(bundle3); !errors.Is(err, ErrFork) {
		t.Fatalf("committed divergence err = %v, want ErrFork", err)
	}
	if forks := reloadedB.Forks(); len(forks) != 1 || forks[0].Reason != "log" {
		t.Fatalf("fork records = %+v", forks)
	}
	if head := reloadedB.Head("Tyler", persist.ProfileMain); head == nil || head.Seq != 2 {
		t.Fatalf("head after committed fork = %+v, want seq 2", head)
	}
}
