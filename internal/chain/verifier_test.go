package chain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"osrs-go-server/internal/p2psaves"
	"osrs-go-server/internal/persist"
)

// makeBundle builds a real p2psaves bundle the way the node does:
// save-diff genesis event, checkpoint binding the save hash, then
// an envelope naming the log head/len. extra, if set, appends log
// events between the diff and the checkpoint.
func makeBundle(t *testing.T, world *p2psaves.Identity, extra func(l *p2psaves.Log)) (*p2psaves.Envelope, []p2psaves.Event) {
	t.Helper()
	save := &persist.PlayerSave{
		DisplayName: "Tyler",
		Inventory:   make([]persist.Item, persist.InventorySize),
		Equipment:   make([]persist.Item, persist.EquipmentSize),
		Skills:      persist.DefaultSkills(),
		Attributes:  map[string]json.RawMessage{"quest.dorics_quest.stage": json.RawMessage("2")},
	}
	for i := range save.Inventory {
		save.Inventory[i] = persist.EmptyItem()
	}
	for i := range save.Equipment {
		save.Equipment[i] = persist.EmptyItem()
	}
	save.Inventory[0] = persist.Item{ID: 995, Amount: 1000}
	save.Skills.Experience[0] = 5000

	sanitized := p2psaves.SanitizeSave(save)
	saveJSON, err := json.Marshal(sanitized)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(saveJSON)
	now := time.UnixMilli(genesisTs)
	log := &p2psaves.Log{Account: "tyler", Profile: "main"}
	if _, err := log.DiffEvents(world, 1, nil, sanitized, p2psaves.DiffOptions{}, now); err != nil {
		t.Fatal(err)
	}
	if extra != nil {
		extra(log)
	}
	if _, err := log.Append(world, 1, p2psaves.EventCheckpoint, p2psaves.CheckpointPayload{
		EnvelopeSeq: 1, SaveHash: hex.EncodeToString(sum[:]), Reason: "test",
	}, now); err != nil {
		t.Fatal(err)
	}
	head, logLen := log.Head()
	env, err := p2psaves.IssueEnvelopeRaw(world, 1, "tyler", persist.ProfileMain, "",
		nil, saveJSON, head, logLen, now)
	if err != nil {
		t.Fatal(err)
	}
	return env, log.Events
}

func fetcherFor(env *p2psaves.Envelope, events []p2psaves.Event) BundleFetcher {
	return BundleFetcherFunc(func(account, profile string, seq uint64, hash string) (*Bundle, error) {
		return &Bundle{Envelope: env, Events: events}, nil
	})
}

func verifierFor(t *testing.T, id, world *p2psaves.Identity, fetcher BundleFetcher) *Verifier {
	t.Helper()
	trust, err := p2psaves.NewTrustSet(world, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &Verifier{Identity: id, Fetcher: fetcher, Trust: trust}
}

// anchorBundle anchors a bundle via AnchorForBundle and returns
// the stored anchor.
func anchorBundle(t *testing.T, m *market, env *p2psaves.Envelope, events []p2psaves.Event, fee uint64) Anchor {
	t.Helper()
	tx, err := AnchorForBundle(env, events, fee, m.payer, m.c.Nonce(m.payer.PublicHex()))
	if err != nil {
		t.Fatal(err)
	}
	appendNext(t, m.c, m.proposer(), tx)
	id, err := AnchorID(tx)
	if err != nil {
		t.Fatal(err)
	}
	anchor, ok := m.c.Anchor(id)
	if !ok {
		t.Fatalf("anchor %s missing", id)
	}
	return anchor
}

func TestVerifierScanProofsAnchor(t *testing.T) {
	m := setupMarket(t, 5000, 5000, 5000, 5000)
	world := mustIdentity(t)
	env, events := makeBundle(t, world, nil)
	anchor := anchorBundle(t, m, env, events, 1000)
	assigned, other := assignedAndOther(t, m, anchor)

	// Unassigned verifier: nothing to proof inside the window.
	proofs, err := verifierFor(t, other, world, fetcherFor(env, events)).Scan(m.c)
	if err != nil {
		t.Fatal(err)
	}
	if len(proofs) != 0 {
		t.Fatalf("unassigned scan produced %d proofs", len(proofs))
	}
	// Assigned but bundle unavailable: skip, no proof, no error.
	unavailable := BundleFetcherFunc(func(string, string, uint64, string) (*Bundle, error) {
		return nil, errors.New("peer offline")
	})
	proofs, err = verifierFor(t, assigned, world, unavailable).Scan(m.c)
	if err != nil || len(proofs) != 0 {
		t.Fatalf("unavailable scan proofs=%v err=%v", proofs, err)
	}
	// Assigned but fetcher serves the wrong bundle: skip.
	wrongEnv, wrongEvents := makeBundle(t, world, func(l *p2psaves.Log) {
		if _, err := l.Append(world, 1, p2psaves.EventQuest,
			p2psaves.QuestPayload{Key: "cooks_assistant", Stage: 1},
			time.UnixMilli(genesisTs)); err != nil {
			t.Fatal(err)
		}
	})
	proofs, err = verifierFor(t, assigned, world, fetcherFor(wrongEnv, wrongEvents)).Scan(m.c)
	if err != nil || len(proofs) != 0 {
		t.Fatalf("wrong-bundle scan proofs=%v err=%v", proofs, err)
	}

	// Assigned with the real bundle: one proof reproducing the
	// claimed root with no violations; including it pays out.
	proofs, err = verifierFor(t, assigned, world, fetcherFor(env, events)).Scan(m.c)
	if err != nil {
		t.Fatal(err)
	}
	if len(proofs) != 1 {
		t.Fatalf("scan produced %d proofs, want 1", len(proofs))
	}
	proof := proofs[0]
	if proof.Kind != TxProof || proof.AnchorID != anchor.ID ||
		proof.ReproducedStateRoot != anchor.ClaimedStateRoot || proof.ViolationCount != 0 {
		t.Fatalf("proof %+v, anchor claimed %s", proof, anchor.ClaimedStateRoot)
	}
	if proof.Nonce != m.c.Nonce(assigned.PublicHex()) {
		t.Fatalf("proof nonce %d, want %d", proof.Nonce, m.c.Nonce(assigned.PublicHex()))
	}
	balanceBefore := m.c.Balance(assigned.PublicHex())
	appendNext(t, m.c, m.proposer(), proof)
	done, _ := m.c.Anchor(anchor.ID)
	if done.Status != AnchorProofed {
		t.Fatalf("anchor after verifier proof %+v", done)
	}
	if got := m.c.Balance(assigned.PublicHex()); got != balanceBefore+900 {
		t.Fatalf("verifier balance %d, want %d (+900)", got, balanceBefore+900)
	}
	// Nothing left open to scan.
	proofs, err = verifierFor(t, assigned, world, fetcherFor(env, events)).Scan(m.c)
	if err != nil || len(proofs) != 0 {
		t.Fatalf("post-proof scan proofs=%v err=%v", proofs, err)
	}
}

func TestVerifierScanDisputesBadClaimAndViolations(t *testing.T) {
	m := setupMarket(t, 5000, 5000, 5000, 5000)
	world := mustIdentity(t)
	env, events := makeBundle(t, world, nil)

	// Payer claims a root the bundle does not reproduce.
	envHash, err := env.Hash()
	if err != nil {
		t.Fatal(err)
	}
	tx := sign(t, m.payer, AnchorTx(m.payer.PublicHex(), AnchorRequest{
		Account: env.Account, Profile: env.Profile, EnvelopeSeq: env.Seq,
		EnvelopeHash: envHash, LogHead: env.LogHead, LogLen: env.LogLen,
		ClaimedStateRoot: hashOf('f'), FeeMilli: 1000,
	}, m.c.Nonce(m.payer.PublicHex())))
	appendNext(t, m.c, m.proposer(), tx)
	id, _ := AnchorID(tx)
	anchor, _ := m.c.Anchor(id)
	assigned, _ := assignedAndOther(t, m, anchor)
	proofs, err := verifierFor(t, assigned, world, fetcherFor(env, events)).Scan(m.c)
	if err != nil || len(proofs) != 1 {
		t.Fatalf("scan proofs=%v err=%v", proofs, err)
	}
	if proofs[0].ReproducedStateRoot == hashOf('f') || proofs[0].ViolationCount != 0 {
		t.Fatalf("proof %+v, want honest root, no violations", proofs[0])
	}
	appendNext(t, m.c, m.proposer(), proofs[0])
	done, _ := m.c.Anchor(id)
	if done.Status != AnchorDisputed || done.EscrowMilli != 1000 {
		t.Fatalf("bad-claim anchor %+v, want disputed with escrow", done)
	}

	// Bundle with a rule violation (negative XP event): claimed
	// root reproduces, but the violation count disputes it.
	badEnv, badEvents := makeBundle(t, world, func(l *p2psaves.Log) {
		if _, err := l.Append(world, 1, p2psaves.EventXP,
			p2psaves.XPPayload{Skill: 0, Delta: -100, Total: 4900},
			time.UnixMilli(genesisTs)); err != nil {
			t.Fatal(err)
		}
	})
	// Second envelope seq for the same character.
	badEnv.Seq = 2
	// Re-signing is required after the seq change; issue a fresh
	// envelope over the same save/log instead.
	saveJSON := badEnv.Save
	badEnv, err = p2psaves.IssueEnvelopeRaw(world, 1, "tyler", persist.ProfileMain,
		badEnv.AccountID, env, saveJSON, badEnv.LogHead, badEnv.LogLen, time.UnixMilli(genesisTs))
	if err != nil {
		t.Fatal(err)
	}
	anchor2 := anchorBundle(t, m, badEnv, badEvents, 1000)
	assigned2, _ := assignedAndOther(t, m, anchor2)
	proofs, err = verifierFor(t, assigned2, world, fetcherFor(badEnv, badEvents)).Scan(m.c)
	if err != nil || len(proofs) != 1 {
		t.Fatalf("violation scan proofs=%v err=%v", proofs, err)
	}
	if proofs[0].ViolationCount == 0 {
		t.Fatalf("proof %+v, want violations recorded", proofs[0])
	}
	if proofs[0].ReproducedStateRoot != anchor2.ClaimedStateRoot {
		t.Fatalf("reproduced %s != claimed %s (root should match, violations dispute)",
			proofs[0].ReproducedStateRoot, anchor2.ClaimedStateRoot)
	}
	appendNext(t, m.c, m.proposer(), proofs[0])
	done2, _ := m.c.Anchor(anchor2.ID)
	if done2.Status != AnchorDisputed || done2.ViolationCount == 0 {
		t.Fatalf("violation anchor %+v, want disputed", done2)
	}
}

func TestVerifierScanBatchAfterWindow(t *testing.T) {
	m := setupMarket(t, 5000, 5000, 5000, 5000)
	world := mustIdentity(t)
	env1, events := makeBundle(t, world, nil)
	// Seq 2 over the same save, with its own checkpoint appended —
	// the shape a real node issues (every save checkpoints, even an
	// unchanged one); reusing seq 1's log would fail the exact
	// checkpoint binding validation now enforces.
	log2 := &p2psaves.Log{Account: "tyler", Profile: "main",
		Events: append([]p2psaves.Event(nil), events...)}
	if _, err := log2.Append(world, 1, p2psaves.EventCheckpoint,
		p2psaves.CheckpointPayload{EnvelopeSeq: 2, SaveHash: env1.SaveHash, Reason: "test"},
		time.UnixMilli(genesisTs)); err != nil {
		t.Fatal(err)
	}
	head2, logLen2 := log2.Head()
	env2, err := p2psaves.IssueEnvelopeRaw(world, 1, "tyler", persist.ProfileMain,
		env1.AccountID, env1, env1.Save, head2, logLen2, time.UnixMilli(genesisTs))
	if err != nil {
		t.Fatal(err)
	}
	events2 := log2.Events
	anchor1 := anchorBundle(t, m, env1, events, 1000)
	anchor2 := anchorBundle(t, m, env2, events2, 1000)

	// After the claim window any staked verifier scans both open
	// anchors; proofs carry sequential nonces and include together.
	advance(t, m, int(DefaultClaimWindowBlocks))
	verifier := m.verifiers[3]
	fetcher := BundleFetcherFunc(func(account, profile string, seq uint64, hash string) (*Bundle, error) {
		if seq == 1 {
			return &Bundle{Envelope: env1, Events: events}, nil
		}
		return &Bundle{Envelope: env2, Events: events2}, nil
	})
	proofs, err := verifierFor(t, verifier, world, fetcher).Scan(m.c)
	if err != nil {
		t.Fatal(err)
	}
	if len(proofs) != 2 {
		t.Fatalf("scan produced %d proofs, want 2 (anchors %s, %s)", len(proofs), anchor1.ID, anchor2.ID)
	}
	if proofs[1].Nonce != proofs[0].Nonce+1 {
		t.Fatalf("proof nonces %d, %d not sequential", proofs[0].Nonce, proofs[1].Nonce)
	}
	appendNext(t, m.c, m.proposer(), proofs...)
	for _, id := range []string{anchor1.ID, anchor2.ID} {
		done, _ := m.c.Anchor(id)
		if done.Status != AnchorProofed || done.Prover != verifier.PublicHex() {
			t.Fatalf("anchor %+v after batch proof", done)
		}
	}

	// An unstaked verifier scans to nothing; a verifier without
	// fetcher/trust is an error, not a silent no-op.
	unstaked := mustIdentity(t)
	proofs, err = verifierFor(t, unstaked, world, fetcher).Scan(m.c)
	if err != nil || len(proofs) != 0 {
		t.Fatalf("unstaked scan proofs=%v err=%v", proofs, err)
	}
	if _, err := (&Verifier{Identity: verifier}).Scan(m.c); err == nil {
		t.Fatal("scan without fetcher/trust accepted")
	}
}

func TestAnchorForBundleValidation(t *testing.T) {
	world := mustIdentity(t)
	payer := mustIdentity(t)
	env, events := makeBundle(t, world, nil)
	if _, err := AnchorForBundle(env, events[:len(events)-1], 1000, payer, 0); err == nil {
		t.Fatal("anchor with truncated log accepted")
	}
	if _, err := AnchorForBundle(nil, events, 1000, payer, 0); err == nil {
		t.Fatal("anchor without envelope accepted")
	}
	tx, err := AnchorForBundle(env, events, 1000, payer, 0)
	if err != nil {
		t.Fatal(err)
	}
	if tx.Kind != TxAnchor || tx.From != payer.PublicHex() || tx.AmountMilli != 1000 ||
		tx.Account != "tyler" || tx.Profile != "main" || tx.EnvelopeSeq != 1 ||
		tx.LogHead != env.LogHead || tx.LogLen != env.LogLen {
		t.Fatalf("anchor tx %+v", tx)
	}
	if err := tx.VerifySignature(); err != nil {
		t.Fatal(err)
	}
	// Claimed root is the replay root, reproducible independently.
	trust, _ := p2psaves.NewTrustSet(world, nil)
	st, violations, err := p2psaves.Replay(events, trust, p2psaves.Rules{})
	if err != nil || len(violations) != 0 {
		t.Fatalf("replay violations=%v err=%v", violations, err)
	}
	root, err := ReplayStateRoot(st)
	if err != nil {
		t.Fatal(err)
	}
	if root != tx.ClaimedStateRoot {
		t.Fatalf("claimed root %s, replay root %s", tx.ClaimedStateRoot, root)
	}
}

func TestReplayStateRootCanonical(t *testing.T) {
	empty, err := ReplayStateRoot(&p2psaves.State{
		XP: map[int]int64{}, Items: map[int]int64{},
		Quests: map[string]int{}, CompletedQuests: map[string]bool{},
	})
	if err != nil {
		t.Fatal(err)
	}
	zeros, err := ReplayStateRoot(&p2psaves.State{
		XP: map[int]int64{0: 0, 3: 0}, Items: map[int]int64{995: 0},
		Quests:          map[string]int{"dorics_quest": 0},
		CompletedQuests: map[string]bool{"dorics_quest": false},
	})
	if err != nil {
		t.Fatal(err)
	}
	if empty != zeros {
		t.Fatalf("zero entries changed root: %s vs %s", empty, zeros)
	}
	changed, err := ReplayStateRoot(&p2psaves.State{
		XP: map[int]int64{0: 1}, Items: map[int]int64{},
		Quests: map[string]int{}, CompletedQuests: map[string]bool{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if changed == empty {
		t.Fatal("XP change did not change root")
	}
	if _, err := ReplayStateRoot(nil); err == nil {
		t.Fatal("nil state rooted")
	}
}
