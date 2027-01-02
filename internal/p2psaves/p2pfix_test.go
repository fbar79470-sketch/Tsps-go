package p2psaves

import (
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"osrs-go-server/internal/persist"
)

// A bundle without its log must never advance a receiver: the
// envelope's logHead/logLen bind exactly to the supplied events and
// replay must reproduce the save. The only logless bundle accepted
// is a genesis envelope whose save is the empty replay state.
func TestForgedNoLogBundleRejected(t *testing.T) {
	nodeA := testNode(t, 1, nil, nil)
	storeA := &Store{Node: nodeA, Underlying: persist.NewMemoryStore()}
	save := testSave("Tyler")
	if err := storeA.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	save.Inventory[0].Amount = 5000
	if err := storeA.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	bundle, err := nodeA.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}

	nodeB := testNode(t, 2, nil, []string{nodeA.Identity().PublicHex()})
	// Stripped log on a real (seq 2) envelope.
	stripped := &Bundle{Envelope: bundle.Envelope}
	if err := nodeB.AcceptBundle(stripped); err == nil {
		t.Fatal("logless seq-2 bundle accepted")
	}
	// Truncated log.
	truncated := &Bundle{Envelope: bundle.Envelope, Events: bundle.Events[:len(bundle.Events)-1]}
	if err := nodeB.AcceptBundle(truncated); err == nil {
		t.Fatal("truncated-log bundle accepted")
	}
	// Forged genesis: trusted signer, inflated save, no log binding.
	forged := testSave("Tyler")
	forged.Inventory[0].Amount = 999999
	forgedEnv, err := IssueEnvelope(nodeA.id, 1, forged, "", nil, "", 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := nodeB.AcceptBundle(&Bundle{Envelope: forgedEnv}); err == nil {
		t.Fatal("forged logless genesis accepted")
	}
	// Nothing landed: no head, no ledger entry, no envelope file.
	if head := nodeB.Head("Tyler", persist.ProfileMain); head != nil {
		t.Fatalf("rejected bundles left head %+v", head)
	}
	if _, ok := nodeB.ledger.Head("tyler", persist.ProfileMain); ok {
		t.Fatal("rejected bundles left a ledger entry")
	}
	if _, err := os.Stat(nodeB.envelopePath("tyler", 2)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected bundle left envelope file (stat err %v)", err)
	}
	// The intact bundle still accepts.
	if err := nodeB.AcceptBundle(bundle); err != nil {
		t.Fatalf("valid bundle rejected: %v", err)
	}
	if head := nodeB.Head("Tyler", persist.ProfileMain); head == nil || head.Seq != 2 {
		t.Fatalf("head after valid bundle = %+v", head)
	}

	// Logless genesis is consistent only for the empty replay state.
	empty := testSave("Newbie")
	empty.Inventory[0] = persist.EmptyItem()
	empty.Skills.Experience = make([]int, persist.SkillCount)
	emptyEnv, err := IssueEnvelope(nodeA.id, 1, empty, "", nil, "", 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	nodeC := testNode(t, 3, nil, []string{nodeA.Identity().PublicHex()})
	if err := nodeC.AcceptBundle(&Bundle{Envelope: emptyEnv}); err != nil {
		t.Fatalf("empty-state logless genesis rejected: %v", err)
	}
}

// The whole chain is validated before any of it persists: a bundle
// whose final envelope/log fails validation must not leave the
// intermediates, log, or ledger advanced.
func TestRejectedChainLeavesNoState(t *testing.T) {
	nodeA := testNode(t, 1, nil, nil)
	storeA := &Store{Node: nodeA, Underlying: persist.NewMemoryStore()}
	save := testSave("Tyler")
	var bundles []*Bundle
	for i := 0; i < 3; i++ {
		save.Inventory[0].Amount = 1000 + i*100
		if err := storeA.Save(save, "autosave"); err != nil {
			t.Fatal(err)
		}
		b, err := nodeA.Export("Tyler", persist.ProfileMain)
		if err != nil {
			t.Fatal(err)
		}
		bundles = append(bundles, b)
	}
	nodeB := testNode(t, 2, nil, []string{nodeA.Identity().PublicHex()})
	if err := nodeB.AcceptBundle(bundles[0]); err != nil {
		t.Fatal(err)
	}
	logBefore, err := os.ReadFile(nodeB.logPath("tyler"))
	if err != nil {
		t.Fatal(err)
	}
	// Seq 3 with valid intermediate seq 2, but the log is truncated
	// so final validation fails.
	bad := &Bundle{
		Envelope: bundles[2].Envelope,
		Chain:    []*Envelope{bundles[1].Envelope},
		Events:   bundles[2].Events[:len(bundles[2].Events)-1],
	}
	if err := nodeB.AcceptBundle(bad); err == nil {
		t.Fatal("bundle with truncated log accepted")
	}
	if head := nodeB.Head("Tyler", persist.ProfileMain); head == nil || head.Seq != 1 {
		t.Fatalf("head after rejected chain = %+v, want seq 1", head)
	}
	if entry, _ := nodeB.ledger.Head("tyler", persist.ProfileMain); entry.Seq != 1 {
		t.Fatalf("ledger after rejected chain = seq %d, want 1", entry.Seq)
	}
	if _, err := os.Stat(nodeB.envelopePath("tyler", 2)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected chain persisted intermediate envelope (stat err %v)", err)
	}
	logAfter, err := os.ReadFile(nodeB.logPath("tyler"))
	if err != nil {
		t.Fatal(err)
	}
	if string(logBefore) != string(logAfter) {
		t.Fatal("rejected chain modified the local log")
	}
	// The valid chain then commits as a group.
	good := &Bundle{
		Envelope: bundles[2].Envelope,
		Chain:    []*Envelope{bundles[1].Envelope},
		Events:   bundles[2].Events,
	}
	if err := nodeB.AcceptBundle(good); err != nil {
		t.Fatalf("valid chain rejected: %v", err)
	}
	if head := nodeB.Head("Tyler", persist.ProfileMain); head == nil || head.Seq != 3 {
		t.Fatalf("head after valid chain = %+v, want seq 3", head)
	}
}

// Quorum loss on renewal marks the lease lost, fires the callback,
// and refuses saves before they land in the underlying store.
func TestLeaseLossRefusesSave(t *testing.T) {
	nodeB := testNode(t, 2, nil, nil)
	serverB := httptest.NewServer(nodeB.Handler())
	nodeC := testNode(t, 3, nil, nil)
	serverC := httptest.NewServer(nodeC.Handler())
	trusted := []string{nodeB.Identity().PublicHex(), nodeC.Identity().PublicHex()}
	nodeA := testNode(t, 1, []string{serverB.URL, serverC.URL}, trusted)
	nodeB.trust.Add(nodeA.Identity().Public)
	nodeC.trust.Add(nodeA.Identity().Public)
	nodeA.leaseRenewInterval = 10 * time.Millisecond
	lost := make(chan string, 1)
	nodeA.SetOnLeaseLost(func(account string) { lost <- account })

	release, ok, err := nodeA.Acquire("tyler")
	if err != nil || !ok {
		t.Fatalf("acquire ok=%v err=%v", ok, err)
	}
	defer release()
	underlying := persist.NewMemoryStore()
	storeA := &Store{Node: nodeA, Underlying: underlying}
	save := testSave("Tyler")
	if err := storeA.Save(save, "autosave"); err != nil {
		t.Fatal(err)
	}
	// Peers vanish: renewal can no longer reach a majority.
	serverB.Close()
	serverC.Close()
	select {
	case account := <-lost:
		if account != "tyler" {
			t.Fatalf("lease-lost callback account %q", account)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("lease loss never fired")
	}
	if !nodeA.LeaseLost("Tyler") {
		t.Fatal("LeaseLost reports false after quorum loss")
	}
	save.Inventory[0].Amount = 7777
	if err := storeA.Save(save, "autosave"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("save after lease loss err = %v, want ErrLeaseLost", err)
	}
	stored, err := underlying.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Inventory[0].Amount != 1000 {
		t.Fatalf("refused save landed in underlying store: amount %d", stored.Inventory[0].Amount)
	}
	// Release does not clear a lost lease: the session layer
	// releases before the disconnect save, which must still refuse.
	release()
	if err := storeA.Save(save, "logout"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("save after release of lost lease err = %v, want ErrLeaseLost", err)
	}
}

// A lease that expires without renewal is lost on the next save
// check, callback included.
func TestLeaseExpiryRefusesSave(t *testing.T) {
	now := time.Now()
	node, err := NewNode(Config{
		Dir: t.TempDir(), WorldID: 1,
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	lost := make(chan string, 1)
	node.SetOnLeaseLost(func(account string) { lost <- account })
	release, ok, err := node.Acquire("tyler")
	if err != nil || !ok {
		t.Fatalf("acquire ok=%v err=%v", ok, err)
	}
	defer release()
	store := &Store{Node: node, Underlying: persist.NewMemoryStore()}
	if err := store.Save(testSave("Tyler"), "autosave"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(LeaseTTL + time.Second)
	if err := store.Save(testSave("Tyler"), "autosave"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("save after lease expiry err = %v, want ErrLeaseLost", err)
	}
	select {
	case <-lost:
	case <-time.After(5 * time.Second):
		t.Fatal("expiry never fired lease-lost callback")
	}
}

// Forks are detected explicitly, quarantined (local chain kept,
// remote never persisted), recorded deduped in forks.json, and
// survive restart.
func TestForkRecordedAndQuarantined(t *testing.T) {
	nodeA := testNode(t, 1, nil, nil)
	storeA := &Store{Node: nodeA, Underlying: persist.NewMemoryStore()}
	save := testSave("Tyler")
	if err := storeA.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	bundleA, err := nodeA.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	nodeB := testNode(t, 2, nil, []string{nodeA.Identity().PublicHex()})
	if err := nodeB.AcceptBundle(bundleA); err != nil {
		t.Fatal(err)
	}

	// Same seq, same account id, different save: seq-hash fork.
	forged := testSave("Tyler")
	forged.Inventory[0].Amount = 424242
	head, logLen := (&Log{Events: bundleA.Events}).Head()
	forkEnv, err := IssueEnvelope(nodeA.id, 1, forged, bundleA.Envelope.AccountID,
		nil, head, logLen, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	forkBundle := &Bundle{Envelope: forkEnv, Events: bundleA.Events}
	if err := nodeB.AcceptBundle(forkBundle); !errors.Is(err, ErrFork) {
		t.Fatalf("seq-hash fork err = %v, want ErrFork", err)
	}
	// Repeat sighting dedupes.
	if err := nodeB.AcceptBundle(forkBundle); !errors.Is(err, ErrFork) {
		t.Fatalf("repeat fork err = %v, want ErrFork", err)
	}
	forks := nodeB.Forks()
	if len(forks) != 1 || forks[0].Reason != "seq-hash" || forks[0].RemoteSeq != 1 {
		t.Fatalf("fork records = %+v", forks)
	}
	if head := nodeB.Head("Tyler", persist.ProfileMain); head == nil ||
		head.Seq != 1 || head.SaveHash != bundleA.Envelope.SaveHash {
		t.Fatalf("local head moved by fork: %+v", head)
	}

	// Extension of a different head: prev-hash fork at seq 2.
	nextEnv, err := IssueEnvelope(nodeA.id, 1, forged, bundleA.Envelope.AccountID,
		forkEnv, head, logLen, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := nodeB.AcceptBundle(&Bundle{Envelope: nextEnv, Events: bundleA.Events}); !errors.Is(err, ErrFork) {
		t.Fatalf("prev-hash fork err = %v, want ErrFork", err)
	}
	forks = nodeB.Forks()
	if len(forks) != 2 || forks[1].Reason != "prev-hash" {
		t.Fatalf("fork records = %+v", forks)
	}

	// Records persist across restart.
	reloaded, err := NewNode(Config{Dir: nodeB.cfg.Dir, WorldID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Forks(); len(got) != 2 {
		t.Fatalf("forks after restart = %+v", got)
	}
	if head := reloaded.Head("Tyler", persist.ProfileMain); head == nil || head.Seq != 1 {
		t.Fatalf("head after restart = %+v", head)
	}
}

// A locally recorded trade past the head was never checkpointed
// or gossiped: when the peer chain advances without it (crash
// before save, player saved elsewhere), the peer chain wins and
// the uncommitted tail is truncated — not a false fork. (This
// replaces the old log-fork expectation; divergence inside the
// committed prefix is still a fork, see p2pfix2_test.go.)
func TestUncommittedTradeTailTruncatedByPeerChain(t *testing.T) {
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
	if err := nodeB.AcceptBundle(bundle1); err != nil {
		t.Fatal(err)
	}
	// B records a trade past its head; A saves seq 2 without it.
	if err := nodeB.RecordTrade("Tyler", persist.ProfileMain, TradePayload{
		TradeID: "t1", Counterparty: "bob",
		Gave: []ItemStack{{ID: 995, Amount: 5}},
	}); err != nil {
		t.Fatal(err)
	}
	save.Inventory[0].Amount = 2000
	save.Skills.Experience[0] = 5000
	if err := storeA.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	bundle2, err := nodeA.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if err := nodeB.AcceptBundle(bundle2); err != nil {
		t.Fatalf("peer chain over uncommitted tail rejected: %v", err)
	}
	if forks := nodeB.Forks(); len(forks) != 0 {
		t.Fatalf("false fork recorded: %+v", forks)
	}
	if head := nodeB.Head("Tyler", persist.ProfileMain); head == nil || head.Seq != 2 {
		t.Fatalf("head = %+v, want seq 2", head)
	}
	l, err := nodeB.loadLogLocked("tyler", "tyler", "main")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Events) != len(bundle2.Events) {
		t.Fatalf("local log %d events, bundle %d (tail not truncated)",
			len(l.Events), len(bundle2.Events))
	}
	for i := range l.Events {
		if l.Events[i].Hash != bundle2.Events[i].Hash {
			t.Fatalf("local log event %d differs from peer chain", i)
		}
	}
}

// Export binds exactly the head envelope's log slice, so a trade
// recorded after the last save does not break peer validation.
func TestExportExcludesPostSaveTradeEvents(t *testing.T) {
	nodeA := testNode(t, 1, nil, nil)
	storeA := &Store{Node: nodeA, Underlying: persist.NewMemoryStore()}
	if err := storeA.Save(testSave("Tyler"), "logout"); err != nil {
		t.Fatal(err)
	}
	if err := nodeA.RecordTrade("Tyler", persist.ProfileMain, TradePayload{
		TradeID: "t1", Counterparty: "bob",
		Gave: []ItemStack{{ID: 995, Amount: 5}},
	}); err != nil {
		t.Fatal(err)
	}
	bundle, err := nodeA.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if uint64(len(bundle.Events)) != bundle.Envelope.LogLen {
		t.Fatalf("exported %d events, envelope binds %d", len(bundle.Events), bundle.Envelope.LogLen)
	}
	nodeB := testNode(t, 2, nil, []string{nodeA.Identity().PublicHex()})
	if err := nodeB.AcceptBundle(bundle); err != nil {
		t.Fatalf("exported bundle rejected: %v", err)
	}
}

// A rejected import must not overwrite the local character:
// validation runs before the underlying write.
func TestImportRejectedBundleLeavesLocalSave(t *testing.T) {
	nodeA := testNode(t, 1, nil, nil)
	storeA := &Store{Node: nodeA, Underlying: persist.NewMemoryStore()}
	if err := storeA.Save(testSave("Tyler"), "logout"); err != nil {
		t.Fatal(err)
	}
	bundle, err := nodeA.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	nodeB := testNode(t, 2, nil, []string{nodeA.Identity().PublicHex()})
	underlying := persist.NewMemoryStore()
	local := testSave("Tyler")
	local.Inventory[0].Amount = 500
	if err := underlying.Save(local, "local"); err != nil {
		t.Fatal(err)
	}
	storeB := &Store{Node: nodeB, Underlying: underlying}
	stripped := &Bundle{Envelope: bundle.Envelope} // no log: forged shape
	if _, err := storeB.Import(stripped); err == nil {
		t.Fatal("logless import accepted")
	}
	stored, err := underlying.Load("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Inventory[0].Amount != 500 {
		t.Fatalf("rejected import overwrote local save: amount %d", stored.Inventory[0].Amount)
	}
}

// writeFileAtomic replaces durably and leaves no temp files; a
// crash tail (uncommitted checkpoint past the ledger head) is
// rolled back at startup while a trade-only tail is kept.
func TestAtomicWriteAndCrashRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "file.json")
	if err := writeFileAtomic(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(path, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "two" {
		t.Fatalf("atomic write content %q err %v", data, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("atomic write perm %v err %v", info.Mode().Perm(), err)
	}

	// Crash between log write and ledger commit: log carries a
	// checkpoint for seq 2, ledger still at seq 1.
	node := testNode(t, 1, nil, nil)
	store := &Store{Node: node, Underlying: persist.NewMemoryStore()}
	save := testSave("Tyler")
	if err := store.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	head := node.Head("Tyler", persist.ProfileMain)
	l, err := node.loadLogLocked("tyler", "tyler", "main")
	if err != nil {
		t.Fatal(err)
	}
	work := &Log{Account: "tyler", Profile: "main",
		Events: append([]Event(nil), l.Events...)}
	if _, err := work.Append(node.id, 1, EventItem,
		ItemPayload{ID: 995, Delta: 100, Total: 1100}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := work.Append(node.id, 1, EventCheckpoint,
		CheckpointPayload{EnvelopeSeq: 2, SaveHash: "deadbeef"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := node.persistLogLocked("tyler", work.Events); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewNode(Config{Dir: node.cfg.Dir, WorldID: 1})
	if err != nil {
		t.Fatal(err)
	}
	rl, err := reloaded.loadLogLocked("tyler", "tyler", "main")
	if err != nil {
		t.Fatal(err)
	}
	if uint64(len(rl.Events)) != head.LogLen {
		t.Fatalf("uncommitted tail not rolled back: %d events, head binds %d",
			len(rl.Events), head.LogLen)
	}
	// And the next save diffs cleanly from the committed head.
	store2 := &Store{Node: reloaded, Underlying: persist.NewMemoryStore()}
	save.Inventory[0].Amount = 1100
	if err := store2.Save(save, "logout"); err != nil {
		t.Fatalf("save after recovery: %v", err)
	}
	bundle, err := reloaded.Export("Tyler", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if violations, err := ValidateEnvelopeAndLog(bundle.Envelope, bundle.Events, reloaded.trust, Rules{}); err != nil || len(violations) != 0 {
		t.Fatalf("post-recovery bundle violations %v err %v", violations, err)
	}

	// A trade-only tail past the head survives restart.
	if err := reloaded.RecordTrade("Tyler", persist.ProfileMain, TradePayload{
		TradeID: "t9", Counterparty: "bob",
		Gave: []ItemStack{{ID: 995, Amount: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	reloaded2, err := NewNode(Config{Dir: node.cfg.Dir, WorldID: 1})
	if err != nil {
		t.Fatal(err)
	}
	rl2, err := reloaded2.loadLogLocked("tyler", "tyler", "main")
	if err != nil {
		t.Fatal(err)
	}
	if len(rl2.Events) == 0 || rl2.Events[len(rl2.Events)-1].Type != EventTrade {
		t.Fatal("trade tail lost on restart")
	}
}
