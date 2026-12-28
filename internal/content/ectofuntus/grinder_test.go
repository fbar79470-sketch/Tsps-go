// Grinder stage-machine tests (Grinder.Ectofuntus.js
// STAGES): load@2, step@5, wind@7, pour@10, step@13,
// fill@15, and the loop back to load.
package ectofuntus

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func grinderPlayer(t *testing.T) (*game.Player, *fakeSession) {
	t.Helper()
	return newTestPlayer("grinder", grinderTiles["load"])
}

func useOnLoaderEvent(e *ectofuntus, p *game.Player, itemID int) *plugins.ItemOnObjectEvent {
	return &plugins.ItemOnObjectEvent{Player: p, ObjectID: e.tables.LocLoader, ItemID: itemID}
}

// TestGrinderFirstSessionAtWorldCycle is the Phase 64
// live regression: the first session after boot stamped
// its startCycle from e.tick (still 0 — processTick had
// not run), so against the world's large cycle counter
// the elapsed count never equalled the load tick and the
// round silently never ran. The session must stamp its
// start on its first processTick instead.
func TestGrinderFirstSessionAtWorldCycle(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := grinderPlayer(t)
	bigBones := fixtureID("big_bones")
	give(p, bigBones, 1)
	give(p, PotID, 1)
	e.useOnLoader(useOnLoaderEvent(e, p, bigBones))
	// The world cycle is large; the first processTick is
	// elapsed 1, the load lands on elapsed 2.
	e.processTick(100000)
	if got := countItem(p, bigBones); got != 1 {
		t.Fatalf("bones at elapsed 1 = %d, want 1", got)
	}
	e.processTick(100001)
	if got := countItem(p, bigBones); got != 0 {
		t.Errorf("bones after load = %d, want 0", got)
	}
	if got := e.grinderStatus(p); got != GrinderHopper {
		t.Errorf("status after load = %d, want HOPPER", got)
	}
}

func TestGrinderFullRound(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := grinderPlayer(t)
	bigBones := fixtureID("big_bones")
	give(p, bigBones, 1)
	give(p, PotID, 1)

	ev := useOnLoaderEvent(e, p, bigBones)
	e.useOnLoader(ev)
	if !ev.Handled {
		t.Fatalf("bones on loader not handled")
	}
	// Tick 1: nothing yet.
	tickTo(e, 1)
	if got := countItem(p, bigBones); got != 1 {
		t.Fatalf("bones at tick 1 = %d, want 1", got)
	}
	// Tick 2: the load.
	tickTo(e, 2)
	if got := countItem(p, bigBones); got != 0 {
		t.Errorf("bones after load = %d, want 0", got)
	}
	if got := e.grinderStatus(p); got != GrinderHopper {
		t.Errorf("status after load = %d, want HOPPER", got)
	}
	if got := e.grinderBone(p); got != bigBones {
		t.Errorf("grinder bone = %d, want big bones", got)
	}
	if !sess.hasTyped(spamChatType, "You put some big bones in the grinder's hopper.") {
		t.Errorf("typed = %v, want the load line", sess.typed)
	}
	if anim := p.Animation(); anim == nil || anim.ID != e.tables.SeqBoneDump || anim.Delay != loadDelay {
		t.Errorf("load animation = %+v, want dump seq delay %d", anim, loadDelay)
	}
	if got := sess.soundCount(loadSound); got != 1 {
		t.Errorf("load sounds = %d, want 1", got)
	}
	if got, _ := sess.lastVarbit(e.tables.VarbitGrinderStatus); got != GrinderHopper {
		t.Errorf("grinder varbit = %d, want HOPPER", got)
	}
	if face, ok := p.PositionToFace(); !ok || face != (game.Location{X: 3660, Y: 3525, Z: 1}) {
		t.Errorf("facing = %v/%v, want north of the loader", face, ok)
	}
	// Tick 5: the step west is queued (our own walk).
	tickTo(e, 5)
	if e.sessions[p] == nil {
		t.Fatalf("session died at the walk tick")
	}
	if dest, ok := p.MovementQueue().GetDestination(); ok && !dest.Equals(grinderTiles["wind"]) {
		t.Errorf("destination = %v, want the wind tile", dest)
	}
	// Tick 7: the wind.
	tickTo(e, 7)
	if !sess.hasTyped(spamChatType, "You wind the grinder handle.") {
		t.Errorf("typed = %v, want the wind line", sess.typed)
	}
	if anim := p.Animation(); anim == nil || anim.ID != e.tables.SeqBoneGrind || anim.Delay != windDelay {
		t.Errorf("wind animation = %+v, want grind seq delay %d", anim, windDelay)
	}
	if got := e.grinderStatus(p); got != GrinderHopper {
		t.Errorf("status after wind = %d, want HOPPER (pour pending)", got)
	}
	// Tick 10: the pour.
	tickTo(e, 10)
	if got := e.grinderStatus(p); got != GrinderBin {
		t.Errorf("status after pour = %d, want BIN", got)
	}
	if !sess.hasTyped(spamChatType, "Some crushed big bones pour into the bin.") {
		t.Errorf("typed = %v, want the pour line", sess.typed)
	}
	// Tick 15: the fill.
	tickTo(e, 15)
	if got := countItem(p, fixtureID("pot_bonemeal_big")); got != 1 {
		t.Errorf("bonemeal = %d, want 1", got)
	}
	if got := countItem(p, PotID); got != 0 {
		t.Errorf("pots = %d, want 0 (deleted, bonemeal added)", got)
	}
	if got := e.grinderStatus(p); got != GrinderEmpty {
		t.Errorf("status after fill = %d, want EMPTY", got)
	}
	if !sess.hasTyped(spamChatType, "You fill a pot with crushed big bones.") {
		t.Errorf("typed = %v, want the fill line", sess.typed)
	}
	if anim := p.Animation(); anim == nil || anim.ID != e.tables.SeqFillBonedust || anim.Delay != fillDelay {
		t.Errorf("fill animation = %+v, want fill seq delay %d", anim, fillDelay)
	}
	// No second bone: the round ends.
	if e.sessions[p] != nil {
		t.Errorf("session still active after the round, want ended")
	}
}

func TestGrinderLoopSecondBone(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := grinderPlayer(t)
	bigBones := fixtureID("big_bones")
	give(p, bigBones, 2)
	give(p, PotID, 2)
	e.useOnLoader(useOnLoaderEvent(e, p, bigBones))
	// First fill at 15; the loop steps back at 20 and
	// loads the second bone at 22.
	tickTo(e, 15)
	if e.sessions[p] == nil {
		t.Fatalf("round ended after first fill, want the loop")
	}
	tickTo(e, 22)
	if got := countItem(p, bigBones); got != 0 {
		t.Errorf("bones after second load = %d, want 0", got)
	}
	if got := e.grinderStatus(p); got != GrinderHopper {
		t.Errorf("status after second load = %d, want HOPPER", got)
	}
	tickTo(e, 35)
	if got := countItem(p, fixtureID("pot_bonemeal_big")); got != 2 {
		t.Errorf("bonemeal after two rounds = %d, want 2", got)
	}
	if e.sessions[p] != nil {
		t.Errorf("session still active, want ended (no bones left)")
	}
}

func TestGrinderNoPotStops(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := grinderPlayer(t)
	bigBones := fixtureID("big_bones")
	give(p, bigBones, 1)
	e.useOnLoader(useOnLoaderEvent(e, p, bigBones))
	tickTo(e, 15)
	if !sess.hasMessage("You need an empty pot to put the crushed big bones into.") {
		t.Errorf("messages = %v, want the no-pot line", sess.messages)
	}
	if got := e.grinderStatus(p); got != GrinderBin {
		t.Errorf("status = %d, want BIN (bones stay)", got)
	}
	if e.sessions[p] != nil {
		t.Errorf("session active, want stopped at the bin")
	}
	// With a pot, Empty runs the fill round.
	give(p, PotID, 1)
	if !e.emptyBin(p, e.tables.LocBin) {
		t.Fatalf("emptyBin not handled")
	}
	tickTo(e, 17)
	if got := countItem(p, fixtureID("pot_bonemeal_big")); got != 1 {
		t.Errorf("bonemeal after Empty fill = %d, want 1", got)
	}
	if got := e.grinderStatus(p); got != GrinderEmpty {
		t.Errorf("status = %d, want EMPTY", got)
	}
}

func TestGrinderBinFullRefusal(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := grinderPlayer(t)
	bigBones := fixtureID("big_bones")
	give(p, bigBones, 1)
	e.setGrinder(p, GrinderBin, bigBones)
	ev := useOnLoaderEvent(e, p, bigBones)
	e.useOnLoader(ev)
	if !ev.Handled {
		t.Fatalf("bones on loader not handled")
	}
	tickTo(e, 2)
	if !sess.hasMessage("You need to empty the grinder's bin before you put more bones in it.") {
		t.Errorf("messages = %v, want the bin-full line", sess.messages)
	}
	if got := countItem(p, bigBones); got != 1 {
		t.Errorf("bones = %d, want 1 (not loaded)", got)
	}
	if e.sessions[p] != nil {
		t.Errorf("session active, want stopped")
	}
}

func TestGrinderHopperWinds(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := grinderPlayer(t)
	bigBones := fixtureID("big_bones")
	give(p, bigBones, 1)
	e.setGrinder(p, GrinderHopper, bigBones)
	e.useOnLoader(useOnLoaderEvent(e, p, bigBones))
	// The round starts at wind: wind@2, pour@5.
	tickTo(e, 2)
	if !sess.hasTyped(spamChatType, "You wind the grinder handle.") {
		t.Errorf("typed = %v, want the wind line", sess.typed)
	}
	tickTo(e, 5)
	if got := e.grinderStatus(p); got != GrinderBin {
		t.Errorf("status = %d, want BIN after the pour", got)
	}
	if got := countItem(p, bigBones); got != 1 {
		t.Errorf("carried bones = %d, want 1 (hopper wound, not loaded)", got)
	}
}

func TestGrinderWindEmpty(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := grinderPlayer(t)
	if !e.windHandle(objectEvent(p, "Bone grinder", []string{"Wind", "Status"}, e.tables.LocGrinderHandle, 1, game.Location{X: 3659, Y: 3525, Z: 1})) {
		t.Fatalf("windHandle not claimed")
	}
	tickTo(e, 2)
	if !sess.hasTyped(spamChatType, "You wind the grinder handle.") {
		t.Errorf("typed = %v, want the wind line (plays even empty)", sess.typed)
	}
	if e.sessions[p] != nil {
		t.Errorf("session active, want stopped (nothing to pour)")
	}
	if got := e.grinderStatus(p); got != GrinderEmpty {
		t.Errorf("status = %d, want EMPTY", got)
	}
}

func TestGrinderStatusAnswers(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := grinderPlayer(t)
	bigBones := fixtureID("big_bones")

	// Empty.
	e.grinderStatusClick(objectEvent(p, "Bone grinder", []string{"Wind", "Status"}, e.tables.LocGrinderHandle, 2, game.Location{X: 3659, Y: 3525, Z: 1}))
	tickTo(e, 1)
	if sess.hasMessage("The grinder is empty.") {
		t.Fatalf("status answered at tick 1, want tick 2")
	}
	tickTo(e, 2)
	if !sess.hasMessage("The grinder is empty.") {
		t.Errorf("messages = %v, want the empty status", sess.messages)
	}
	// Hopper.
	e.setGrinder(p, GrinderHopper, bigBones)
	e.grinderStatusClick(objectEvent(p, "Bone grinder", []string{"Wind", "Status"}, e.tables.LocGrinderHandle, 2, game.Location{X: 3659, Y: 3525, Z: 1}))
	tickTo(e, 4)
	if !sess.hasMessage("There are some big bones in the hopper.") {
		t.Errorf("messages = %v, want the hopper status", sess.messages)
	}
	// Bin.
	e.setGrinder(p, GrinderBin, bigBones)
	e.grinderStatusClick(objectEvent(p, "Bone grinder", []string{"Wind", "Status"}, e.tables.LocGrinderHandle, 2, game.Location{X: 3659, Y: 3525, Z: 1}))
	tickTo(e, 6)
	if !sess.hasMessage("There are some crushed big bones in the bin.") {
		t.Errorf("messages = %v, want the bin status", sess.messages)
	}
}

func TestGrinderEmptyAnswers(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := grinderPlayer(t)
	bigBones := fixtureID("big_bones")

	if !e.emptyBin(p, e.tables.LocBin) {
		t.Fatalf("emptyBin not handled")
	}
	tickTo(e, 2)
	if !sess.hasMessage("The grinder is already empty.") {
		t.Errorf("messages = %v, want the already-empty line", sess.messages)
	}
	e.setGrinder(p, GrinderHopper, bigBones)
	e.emptyBin(p, e.tables.LocBin)
	tickTo(e, 4)
	if !sess.hasMessage("You need to wind the handle to grind the big bones.") {
		t.Errorf("messages = %v, want the wind-first line", sess.messages)
	}
	// Another "Bin" loc falls through.
	if e.emptyBin(p, 9999) {
		t.Errorf("emptyBin on a foreign Bin claimed, want fall-through")
	}
	// A Pot on the Bin takes the same path.
	e.setGrinder(p, GrinderEmpty, 0)
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: e.tables.LocBin, ItemID: PotID}
	if !e.emptyBinUse(ev) {
		t.Fatalf("pot-on-bin not handled")
	}
	tickTo(e, 6)
	if got := sess.messages[len(sess.messages)-1]; got != "The grinder is already empty." {
		t.Errorf("last message = %q, want the already-empty line", got)
	}
}

func TestGrinderForeignWalkCancels(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := grinderPlayer(t)
	bigBones := fixtureID("big_bones")
	give(p, bigBones, 1)
	give(p, PotID, 1)
	e.useOnLoader(useOnLoaderEvent(e, p, bigBones))
	tickTo(e, 2) // loaded
	// A walk somewhere else cancels the round.
	p.MovementQueue().AddCheckpoint(game.Location{X: 3665, Y: 3524, Z: 1})
	tickTo(e, 3)
	if e.sessions[p] != nil {
		t.Fatalf("session survived a foreign walk")
	}
	tickTo(e, 10)
	if sess.hasTyped(spamChatType, "You wind the grinder handle.") {
		t.Errorf("wind ran after cancellation")
	}
	if got := e.grinderStatus(p); got != GrinderHopper {
		t.Errorf("status = %d, want HOPPER (round cancelled mid-way)", got)
	}
}

func TestGrinderPreferredBone(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := grinderPlayer(t)
	give(p, fixtureID("big_bones"), 1)    // earlier slot
	give(p, fixtureID("dragon_bones"), 1) // the clicked bone
	give(p, PotID, 2)
	e.useOnLoader(useOnLoaderEvent(e, p, fixtureID("dragon_bones")))
	tickTo(e, 2)
	if got := e.grinderBone(p); got != fixtureID("dragon_bones") {
		t.Errorf("loaded bone = %d, want dragon bones (preferred)", got)
	}
	// The loop's next load takes the first grindable bone.
	tickTo(e, 22)
	if got := e.grinderBone(p); got != fixtureID("big_bones") {
		t.Errorf("second loaded bone = %d, want big bones", got)
	}
}

func TestGrinderUseFallThroughs(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := grinderPlayer(t)
	give(p, PotID, 1)
	// A non-grindable item on the loader claims nothing.
	ev := useOnLoaderEvent(e, p, PotID)
	e.useOnLoader(ev)
	if ev.Handled {
		t.Errorf("pot on loader handled, want fall-through")
	}
	// Bones on the silver grinder (not the Loader) claim
	// nothing here (herblore's silver claim is disjoint).
	ev2 := &plugins.ItemOnObjectEvent{Player: p, ObjectID: 16650, ItemID: fixtureID("big_bones")}
	e.useOnLoader(ev2)
	if ev2.Handled {
		t.Errorf("bones on silver grinder handled, want fall-through")
	}
	if e.sessions[p] != nil {
		t.Errorf("session started on a fall-through")
	}
}
