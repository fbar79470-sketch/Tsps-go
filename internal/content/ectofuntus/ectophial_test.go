// Ectophial tests (Ectophial.Ectofuntus.js): the pour
// timeline at ticks 3/4/5, the death abort, the refill
// immunity window and the manual refill.
package ectofuntus

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func phialPlayer(t *testing.T, e *ectofuntus) (*game.Player, *fakeSession) {
	t.Helper()
	p, sess := newTestPlayer("phial", game.Location{X: 3200, Y: 3200, Z: 0})
	give(p, EctophialID, 1)
	return p, sess
}

func emptyEvent(p *game.Player, slot int) *plugins.PluginItemActionEvent {
	return &plugins.PluginItemActionEvent{
		Player:      p,
		InterfaceID: game.InventoryInterfaceID,
		ItemID:      EctophialID,
		Slot:        slot,
		ClickType:   1,
	}
}

func TestEctophialPourTimeline(t *testing.T) {
	e, emitted := newTestEctofuntus(t)
	e.randIntn = func(n int) int { return 2 } // x 3660
	p, sess := phialPlayer(t, e)
	slot := slotOf(p, EctophialID)

	if !e.emptyEctophial(emptyEvent(p, slot)) {
		t.Fatalf("Empty not claimed")
	}
	// Tick 0: the phial empties in its slot, movement
	// blocks, busy sets, the pour plays.
	if got := p.Inventory().Items()[slot].ID(); got != EctophialEmptyID {
		t.Errorf("slot after Empty = %d, want the empty phial", got)
	}
	if !p.MovementQueue().IsMovementBlocked() {
		t.Errorf("movement not blocked during the pour")
	}
	if got, _ := sess.lastVarbit(e.tables.VarbitBusy); got != 1 {
		t.Errorf("busy varbit = %d, want 1", got)
	}
	if anim := p.Animation(); anim == nil || anim.ID != e.tables.SeqEctoTeleport {
		t.Errorf("animation = %v, want ahoy_ecto_teleport", anim)
	}
	if graphic := p.Graphic(); graphic == nil || graphic.ID != e.tables.SpotanimPour {
		t.Errorf("graphic = %v, want the pour spotanim", graphic)
	}
	if !sess.hasTyped(spamChatType, "You empty the ectoplasm onto the ground around your feet...") {
		t.Errorf("typed = %v, want the empty line", sess.typed)
	}
	if e.refilling[p] {
		t.Errorf("immunity active before landing, want only from tick 3")
	}

	// Tick 3: land, immunity starts.
	tickTo(e, 3)
	if got := p.Location(); got != (game.Location{X: 3660, Y: 3522, Z: 0}) {
		t.Errorf("location at tick 3 = %v, want (3660,3522,0)", got)
	}
	if !e.refilling[p] {
		t.Errorf("immunity not active at tick 3")
	}
	if anim := p.Animation(); anim == nil || anim.ID != game.ResetAnimationID {
		t.Errorf("animation at tick 3 = %v, want reset", anim)
	}
	if !sess.hasTyped(spamChatType, "...and the world changes around you.") {
		t.Errorf("typed = %v, want the arrival line", sess.typed)
	}
	if got := len(emitted.find(EctophialArrivedEventName)); got != 1 {
		t.Errorf("arrived events = %d, want 1", got)
	}
	// The immunity zeroes a direct hit inside the window.
	zero := e.protectRefill(&p.Mobile, game.NewHitDamage(12, game.HitMaskRed), 12)
	if zero == nil || *zero != 0 {
		t.Errorf("protectRefill in window = %v, want 0", zero)
	}

	// Tick 4: kneel facing the Ectofuntus, delayed seq
	// and sound.
	tickTo(e, 4)
	if face, ok := p.PositionToFace(); !ok || face != faceTile {
		t.Errorf("facing at tick 4 = %v/%v, want %v", face, ok, faceTile)
	}
	if anim := p.Animation(); anim == nil || anim.ID != e.tables.SeqPickupFloor || anim.Delay != refillAnimationDelay {
		t.Errorf("animation at tick 4 = %+v, want pickupfloor delay %d", anim, refillAnimationDelay)
	}
	found := false
	for _, s := range sess.sounds {
		if s.id == refillSound && s.delay == refillSoundDelay {
			found = true
		}
	}
	if !found {
		t.Errorf("sounds = %v, want synth %d delay %d", sess.sounds, refillSound, refillSoundDelay)
	}
	if !p.MovementQueue().IsMovementBlocked() {
		t.Errorf("movement unblocked at tick 4, want held until the refill")
	}

	// Tick 5: refill, stop.
	tickTo(e, 5)
	if got := p.Inventory().Items()[slot].ID(); got != EctophialID {
		t.Errorf("slot after refill = %d, want the full phial", got)
	}
	if !sess.hasTyped(spamChatType, "You refill the ectophial from the Ectofuntus.") {
		t.Errorf("typed = %v, want the refill line", sess.typed)
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Errorf("movement still blocked after the refill")
	}
	if got, _ := sess.lastVarbit(e.tables.VarbitBusy); got != 0 {
		t.Errorf("busy varbit = %d, want 0", got)
	}
	if e.refilling[p] {
		t.Errorf("immunity still active after the refill")
	}
	if got := e.protectRefill(&p.Mobile, game.NewHitDamage(12, game.HitMaskRed), 12); got != nil {
		t.Errorf("protectRefill after window = %v, want nil", got)
	}
	if e.sessions[p] != nil {
		t.Errorf("pour session still active")
	}
}

func TestEctophialDeathAbort(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	e.randIntn = func(n int) int { return 0 }
	p, sess := phialPlayer(t, e)
	slot := slotOf(p, EctophialID)
	e.emptyEctophial(emptyEvent(p, slot))
	// Death before landing aborts the pour where it
	// happened.
	setLevel(p, game.SkillHitpoints, 0)
	tickTo(e, 3)
	if got := p.Location(); got != (game.Location{X: 3200, Y: 3200, Z: 0}) {
		t.Errorf("location = %v, want the death tile (no landing)", got)
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Errorf("movement still blocked after the abort")
	}
	if got, _ := sess.lastVarbit(e.tables.VarbitBusy); got != 0 {
		t.Errorf("busy varbit = %d, want 0 after the abort", got)
	}
	if got := p.Inventory().Items()[slot].ID(); got != EctophialEmptyID {
		t.Errorf("phial = %d, want still empty", got)
	}
	if e.sessions[p] != nil {
		t.Errorf("pour session still active after the abort")
	}
}

func TestEctophialDeathAfterLandingIgnored(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	e.randIntn = func(n int) int { return 1 }
	p, _ := phialPlayer(t, e)
	slot := slotOf(p, EctophialID)
	e.emptyEctophial(emptyEvent(p, slot))
	tickTo(e, 3)
	if got := p.Location(); got.X != 3659 {
		t.Fatalf("location = %v, want landed", got)
	}
	// Dying at tick 4 does not stop the kneel/refill.
	setLevel(p, game.SkillHitpoints, 0)
	tickTo(e, 5)
	if got := p.Inventory().Items()[slot].ID(); got != EctophialID {
		t.Errorf("phial = %d, want refilled despite dying", got)
	}
	if e.sessions[p] != nil {
		t.Errorf("pour session still active")
	}
}

func TestEctophialEmptyClaims(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := newTestPlayer("empty", game.Location{X: 3200, Y: 3200, Z: 0})
	give(p, EctophialEmptyID, 1)
	slot := slotOf(p, EctophialEmptyID)
	// Empty on the empty phial: claimed no-op.
	if !e.emptyEctophial(emptyEvent(p, slot)) {
		t.Fatalf("Empty on empty phial not claimed")
	}
	if e.sessions[p] != nil {
		t.Errorf("pour started from an empty phial")
	}
	if len(sess.varbits) != 0 {
		t.Errorf("varbits sent = %v, want none", sess.varbits)
	}
	// Empty on a slot holding something else: claimed
	// no-op.
	give(p, PotID, 1)
	if !e.emptyEctophial(emptyEvent(p, slotOf(p, PotID))) {
		t.Fatalf("Empty on a pot slot not claimed")
	}
	if e.sessions[p] != nil {
		t.Errorf("pour started from a pot slot")
	}
	// Movement-blocked: the teleport check refuses, still
	// claimed, no pour.
	p2, _ := phialPlayer(t, e)
	p2.MovementQueue().SetBlockMovement(true)
	if !e.emptyEctophial(emptyEvent(p2, slotOf(p2, EctophialID))) {
		t.Fatalf("Empty while blocked not claimed")
	}
	if e.sessions[p2] != nil {
		t.Errorf("pour started while movement-blocked")
	}
	if got := countItem(p2, EctophialID); got != 1 {
		t.Errorf("phial = %d, want 1 (not emptied)", got)
	}
}

func TestEctophialManualRefill(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := newTestPlayer("refiller", game.Location{X: 3659, Y: 3522, Z: 0})
	give(p, EctophialEmptyID, 1)
	slot := slotOf(p, EctophialEmptyID)

	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: e.tables.LocEctofuntus, ItemID: EctophialEmptyID, ItemSlot: slot}
	if !e.refillAtEctofuntus(ev) {
		t.Fatalf("empty phial on Ectofuntus not handled")
	}
	// Kneel now (no delays), refill next tick.
	if anim := p.Animation(); anim == nil || anim.ID != e.tables.SeqPickupFloor || anim.Delay != 0 {
		t.Errorf("animation = %+v, want pickupfloor delay 0 at once", anim)
	}
	if face, ok := p.PositionToFace(); !ok || face != faceTile {
		t.Errorf("facing = %v/%v, want %v", face, ok, faceTile)
	}
	if got := p.Inventory().Items()[slot].ID(); got != EctophialEmptyID {
		t.Fatalf("phial refilled on the click tick, want next tick")
	}
	tickTo(e, 1)
	if got := p.Inventory().Items()[slot].ID(); got != EctophialID {
		t.Errorf("phial after a tick = %d, want full", got)
	}
	if !sess.hasTyped(spamChatType, "You refill the ectophial from the Ectofuntus.") {
		t.Errorf("typed = %v, want the refill line", sess.typed)
	}
	// A full phial on the Ectofuntus falls through.
	ev2 := &plugins.ItemOnObjectEvent{Player: p, ObjectID: e.tables.LocEctofuntus, ItemID: EctophialID, ItemSlot: slot}
	if e.refillAtEctofuntus(ev2) {
		t.Errorf("full phial on Ectofuntus handled, want fall-through")
	}
}
