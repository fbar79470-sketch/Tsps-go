package p2psaves

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"osrs-go-server/internal/persist"
)

func testSave(name string) *persist.PlayerSave {
	skills := persist.DefaultSkills()
	save := &persist.PlayerSave{
		DisplayName:          name,
		PasswordHashWithSalt: "aa:bb",
		Rights:               persist.Rights{ID: 2, SpriteID: 619},
		Inventory:            make([]persist.Item, persist.InventorySize),
		Equipment:            make([]persist.Item, persist.EquipmentSize),
		Skills:               skills,
		Attributes:           map[string]json.RawMessage{},
	}
	for i := range save.Inventory {
		save.Inventory[i] = persist.EmptyItem()
	}
	for i := range save.Equipment {
		save.Equipment[i] = persist.EmptyItem()
	}
	save.Inventory[0] = persist.Item{ID: 995, Amount: 1000}
	return save
}

func testNode(t *testing.T, world int, peers, trusted []string) *Node {
	t.Helper()
	node, err := NewNode(Config{
		Dir: t.TempDir(), WorldID: world, Peers: peers, Trusted: trusted,
		SyncGossip: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return node
}

func TestEnvelopeSanitizeSignVerify(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	trust, _ := NewTrustSet(id, nil)
	save := testSave("Tyler")
	save.CachedDiscordAccessToken = "secret-token"
	env, err := IssueEnvelope(id, 1, save, "", nil, "", 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(env.Save), "aa:bb") || strings.Contains(string(env.Save), "secret-token") {
		t.Fatal("envelope leaks credentials")
	}
	decoded, err := env.DecodeSave()
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Rights.ID != 0 || decoded.PasswordHashWithSalt != "" {
		t.Fatalf("not sanitized: %+v", decoded.Rights)
	}
	if err := env.Verify(trust); err != nil {
		t.Fatal(err)
	}
	// Tamper: flip XP inside save without re-signing.
	env.Save = json.RawMessage(strings.Replace(string(env.Save), `"amount":1000`, `"amount":999999`, 1))
	if err := env.Verify(trust); !errors.Is(err, ErrSaveHash) {
		t.Fatalf("tamper err = %v, want ErrSaveHash", err)
	}
	// Untrusted signer.
	other, _ := GenerateIdentity()
	env2, _ := IssueEnvelope(other, 2, save, "", nil, "", 0, time.Now())
	if err := env2.Verify(trust); !errors.Is(err, ErrUntrustedSigner) {
		t.Fatalf("untrusted err = %v", err)
	}
}

func TestLedgerRejectsForkAndRollback(t *testing.T) {
	id, _ := GenerateIdentity()
	save := testSave("Tyler")
	genesis, _ := IssueEnvelope(id, 1, save, "", nil, "", 0, time.Now())
	ledger := &Ledger{Entries: map[string]LedgerEntry{}}
	if err := ledger.Check(genesis); err != nil {
		t.Fatal(err)
	}
	_ = ledger.Record(genesis)
	// Fork: another genesis for same account, different account id.
	fork, _ := IssueEnvelope(id, 2, save, "", nil, "", 0, time.Now())
	if err := ledger.Check(fork); err == nil {
		t.Fatal("fork genesis accepted")
	}
	// Proper extension.
	save.Inventory[0].Amount = 2000
	next, _ := IssueEnvelope(id, 1, save, "", genesis, "", 0, time.Now())
	if err := ledger.Check(next); err != nil {
		t.Fatal(err)
	}
	_ = ledger.Record(next)
	// Rollback to genesis.
	if err := ledger.Check(genesis); !errors.Is(err, ErrStaleEnvelope) {
		t.Fatalf("rollback err = %v", err)
	}
}

func TestStoreSaveLogReplayAndGossip(t *testing.T) {
	// Two nodes trusting each other, peered both ways via httptest.
	nodeB := testNode(t, 2, nil, nil)
	serverB := httptest.NewServer(nodeB.Handler())
	defer serverB.Close()
	nodeA := testNode(t, 1, []string{serverB.URL}, []string{nodeB.Identity().PublicHex()})
	serverA := httptest.NewServer(nodeA.Handler())
	defer serverA.Close()
	nodeB.cfg.Peers = []string{serverA.URL}
	nodeB.trust.Add(nodeA.Identity().Public)

	storeA := &Store{Node: nodeA, Underlying: persist.NewMemoryStore()}
	save := testSave("Tyler")
	if err := storeA.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	// Progress: XP + items + quest stage.
	save.Skills.Experience[0] = 5000
	save.Inventory[0].Amount = 1500
	save.Attributes["quest.dorics_quest.stage"] = json.RawMessage("2")
	if err := storeA.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	// Gossip (sync) delivered head seq 2 to B.
	headB := nodeB.Head("Tyler", persist.ProfileMain)
	if headB == nil || headB.Seq != 2 {
		t.Fatalf("B head = %+v, want seq 2", headB)
	}
	bundle, err := nodeB.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	violations, err := ValidateEnvelopeAndLog(bundle.Envelope, bundle.Events, nodeB.trust, Rules{})
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 0 {
		t.Fatalf("violations: %v", violations)
	}
	// B imports into its own store; credentials stay local (none).
	storeB := &Store{Node: nodeB, Underlying: persist.NewMemoryStore()}
	loaded, err := storeB.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Inventory[0].Amount != 1500 || loaded.Skills.Experience[0] != 5000 {
		t.Fatalf("imported save wrong: %+v xp %d", loaded.Inventory[0], loaded.Skills.Experience[0])
	}
	if loaded.PasswordHashWithSalt != "" || loaded.Rights.ID != 0 {
		t.Fatal("import carried credentials/rights")
	}
}

func TestValidatorCatchesForgedSaveAndBadLog(t *testing.T) {
	node := testNode(t, 1, nil, nil)
	store := &Store{Node: node, Underlying: persist.NewMemoryStore()}
	save := testSave("Tyler")
	if err := store.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	bundle, err := node.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	// Forge: envelope signed by trusted key but save has items the
	// log never produced (a compromised/buggy world).
	forged := testSave("Tyler")
	forged.Inventory[0].Amount = 999999
	head, logLen := (&Log{Events: bundle.Events}).Head()
	env, err := IssueEnvelope(node.id, 1, forged, bundle.Envelope.AccountID,
		bundle.Envelope, head, logLen, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	violations, err := ValidateEnvelopeAndLog(env, bundle.Events, node.trust, Rules{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range violations {
		if v.Kind == "save-item" {
			found = true
		}
	}
	if !found {
		t.Fatalf("forged save not caught: %v", violations)
	}
	// Edited log event breaks chain.
	events := append([]Event(nil), bundle.Events...)
	events[0].Payload = json.RawMessage(`{"xp":{"0":200000000}}`)
	if _, _, err := Replay(events, node.trust, Rules{}); err == nil {
		t.Fatal("edited log replayed clean")
	}
	// XP rate / negative item rules via hand-built log.
	l := &Log{Account: "tyler", Profile: "main"}
	now := time.Now()
	_, _ = l.Append(node.id, 1, EventGenesis, GenesisPayload{Items: map[int]int64{995: 10}}, now)
	_, _ = l.Append(node.id, 1, EventItem, ItemPayload{ID: 995, Delta: -50, Total: -40}, now)
	_, violations, err = Replay(l.Events, node.trust, Rules{})
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) == 0 {
		t.Fatal("negative item balance not flagged")
	}
}

func TestTradePairValidation(t *testing.T) {
	node := testNode(t, 1, nil, nil)
	mkLog := func(account string, p TradePayload) []Event {
		l := &Log{Account: account, Profile: "main"}
		now := time.Now()
		_, _ = l.Append(node.id, 1, EventGenesis, GenesisPayload{}, now)
		_, _ = l.Append(node.id, 1, EventTrade, p, now)
		return l.Events
	}
	gave := []ItemStack{{ID: 995, Amount: 500}}
	received := []ItemStack{{ID: 4151, Amount: 1}}
	id := TradeIDFor("alice", "bob", gave, received, time.Now())
	if id2 := TradeIDFor("bob", "alice", received, gave, time.Now()); id != id2 {
		t.Fatalf("mirrored trade ids differ %s %s", id, id2)
	}
	a := mkLog("alice", TradePayload{TradeID: id, Counterparty: "bob", Gave: gave, Received: received})
	b := mkLog("bob", TradePayload{TradeID: id, Counterparty: "alice", Gave: received, Received: gave})
	if v := ValidateTradePair("alice", a, "bob", b); len(v) != 0 {
		t.Fatalf("mirrored trade flagged: %v", v)
	}
	// One-sided trade (dupe attempt) flagged.
	bEmpty := mkLog("bob", TradePayload{TradeID: "other", Counterparty: "carol"})
	if v := ValidateTradePair("alice", a, "bob", bEmpty); len(v) == 0 {
		t.Fatal("one-sided trade not flagged")
	}
}

func TestQuorumLease(t *testing.T) {
	nodeB := testNode(t, 2, nil, nil)
	serverB := httptest.NewServer(nodeB.Handler())
	defer serverB.Close()
	nodeC := testNode(t, 3, nil, nil)
	serverC := httptest.NewServer(nodeC.Handler())
	defer serverC.Close()
	trusted := []string{nodeB.Identity().PublicHex(), nodeC.Identity().PublicHex()}
	nodeA := testNode(t, 1, []string{serverB.URL, serverC.URL}, trusted)
	nodeB.trust.Add(nodeA.Identity().Public)
	nodeC.trust.Add(nodeA.Identity().Public)
	nodeB.trust.Add(nodeC.Identity().Public)
	nodeC.trust.Add(nodeB.Identity().Public)

	release, ok, err := nodeA.Acquire("tyler")
	if err != nil || !ok {
		t.Fatalf("A acquire ok=%v err=%v", ok, err)
	}
	// B cannot take it while A holds (B + C: C already granted A,
	// B's own grant alone is not a majority of B's view... B has no
	// peers configured, so give B peers to A/C servers).
	serverA := httptest.NewServer(nodeA.Handler())
	defer serverA.Close()
	nodeB.cfg.Peers = []string{serverA.URL, serverC.URL}
	if _, ok, err := nodeB.Acquire("tyler"); err != nil || ok {
		t.Fatalf("B acquire while A holds: ok=%v err=%v", ok, err)
	}
	release()
	// After release B can take it.
	releaseB, ok, err := nodeB.Acquire("tyler")
	if err != nil || !ok {
		t.Fatalf("B acquire after release ok=%v err=%v", ok, err)
	}
	releaseB()
}

func TestFetchNewerOnLoadAndChainCatchUp(t *testing.T) {
	nodeA := testNode(t, 1, nil, nil)
	serverA := httptest.NewServer(nodeA.Handler())
	defer serverA.Close()
	nodeB := testNode(t, 2, []string{serverA.URL}, []string{nodeA.Identity().PublicHex()})
	nodeA.trust.Add(nodeB.Identity().Public)

	storeA := &Store{Node: nodeA, Underlying: persist.NewMemoryStore()}
	save := testSave("Tyler")
	for i := 0; i < 3; i++ {
		save.Inventory[0].Amount = 1000 + i*100
		if err := storeA.Save(save, "autosave"); err != nil {
			t.Fatal(err)
		}
	}
	// B has never seen Tyler; Load fetches seq 3 + full log.
	storeB := &Store{Node: nodeB, Underlying: persist.NewMemoryStore()}
	loaded, err := storeB.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Inventory[0].Amount != 1200 {
		t.Fatalf("fetched amount %d, want 1200", loaded.Inventory[0].Amount)
	}
	if head := nodeB.Head("Tyler", persist.ProfileMain); head == nil || head.Seq != 3 {
		t.Fatalf("B head %+v", head)
	}
	// A saves twice more without gossip to B (A has no peers); B's
	// next Load jumps 3 -> 5 and must fetch intermediate seq 4.
	for i := 3; i < 5; i++ {
		save.Inventory[0].Amount = 1000 + i*100
		if err := storeA.Save(save, "autosave"); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err = storeB.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Inventory[0].Amount != 1400 {
		t.Fatalf("catch-up amount %d, want 1400", loaded.Inventory[0].Amount)
	}
}

func TestUntrustedPeerRequestRejected(t *testing.T) {
	nodeB := testNode(t, 2, nil, nil)
	serverB := httptest.NewServer(nodeB.Handler())
	defer serverB.Close()
	// A does not trust B and B does not trust A: gossip rejected,
	// fetch unauthorized.
	nodeA := testNode(t, 1, []string{serverB.URL}, nil)
	storeA := &Store{Node: nodeA, Underlying: persist.NewMemoryStore()}
	if err := storeA.Save(testSave("Tyler"), "logout"); err != nil {
		t.Fatal(err)
	}
	if head := nodeB.Head("Tyler", persist.ProfileMain); head != nil {
		t.Fatal("untrusted gossip accepted")
	}
	if _, err := nodeA.Fetch("Tyler", persist.ProfileMain); err == nil {
		t.Fatal("untrusted fetch succeeded")
	}
}
