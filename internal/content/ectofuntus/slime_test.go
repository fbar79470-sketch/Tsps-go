// Slime pool tests (Slime.Ectofuntus.js): animate at the
// use, fills at +2, re-animate +2, one bucket every four
// ticks.
package ectofuntus

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func slimeEvent(p *game.Player) *plugins.ItemOnObjectEvent {
	return &plugins.ItemOnObjectEvent{Player: p, ObjectID: 17116, ItemID: BucketID}
}

func TestSlimeCadence(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := newTestPlayer("slimer", game.Location{X: 3676, Y: 9882, Z: 0})
	give(p, BucketID, 3)

	if !e.fillBuckets(slimeEvent(p)) {
		t.Fatalf("fillBuckets not claimed")
	}
	// The animation plays on the use, before any fill.
	if anim := p.Animation(); anim == nil || anim.ID != e.tables.SeqFillingBucket {
		t.Fatalf("animation = %v, want the filling seq at once", anim)
	}
	gen := p.AnimationGeneration()
	tickTo(e, 1)
	if got := countItem(p, BucketOfSlimeID); got != 0 {
		t.Fatalf("slime at tick 1 = %d, want 0", got)
	}
	tickTo(e, 2)
	if got := countItem(p, BucketOfSlimeID); got != 1 {
		t.Errorf("slime at tick 2 = %d, want 1", got)
	}
	if got := sess.typedCount(spamChatType, "You fill the bucket with ectoplasm."); got != 1 {
		t.Errorf("fill spam = %d, want 1 (first fill only)", got)
	}
	// Tick 4 re-animates; tick 6 fills the second bucket.
	tickTo(e, 4)
	if got := p.AnimationGeneration(); got <= gen {
		t.Errorf("animation generation = %d, want a re-animate at tick 4 (was %d)", got, gen)
	}
	tickTo(e, 6)
	if got := countItem(p, BucketOfSlimeID); got != 2 {
		t.Errorf("slime at tick 6 = %d, want 2", got)
	}
	// Tick 10 fills the third and the sequence ends.
	tickTo(e, 10)
	if got := countItem(p, BucketOfSlimeID); got != 3 {
		t.Errorf("slime at tick 10 = %d, want 3", got)
	}
	if got := countItem(p, BucketID); got != 0 {
		t.Errorf("buckets = %d, want 0", got)
	}
	if e.sessions[p] != nil {
		t.Errorf("session active, want ended (no buckets left)")
	}
	if got := sess.soundCount(fillSoundSlime); got != 3 {
		t.Errorf("fill sounds = %d, want 3", got)
	}
	if got := sess.typedCount(spamChatType, "You fill the bucket with ectoplasm."); got != 1 {
		t.Errorf("fill spam total = %d, want 1", got)
	}
	// The swaps stay in their slots.
	for i := 0; i < 3; i++ {
		if got := p.Inventory().Items()[i].ID(); got != BucketOfSlimeID {
			t.Errorf("slot %d = %d, want bucket of slime", i, got)
		}
	}
}

func TestSlimeCancelAndDeath(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := newTestPlayer("walker", game.Location{X: 3676, Y: 9882, Z: 0})
	give(p, BucketID, 2)
	e.fillBuckets(slimeEvent(p))
	p.MovementQueue().AddCheckpoint(game.Location{X: 3680, Y: 9882, Z: 0})
	tickTo(e, 2)
	if got := countItem(p, BucketOfSlimeID); got != 0 {
		t.Errorf("slime = %d, want 0 (walk cancelled the fill)", got)
	}
	if e.sessions[p] != nil {
		t.Errorf("session active after cancel")
	}

	p2, _ := newTestPlayer("dying", game.Location{X: 3676, Y: 9882, Z: 0})
	give(p2, BucketID, 1)
	e.fillBuckets(slimeEvent(p2))
	setLevel(p2, game.SkillHitpoints, 0)
	tickTo(e, e.tick+2)
	if got := countItem(p2, BucketOfSlimeID); got != 0 {
		t.Errorf("slime = %d, want 0 (death stopped the fill)", got)
	}
}
