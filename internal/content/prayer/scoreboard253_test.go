package prayer

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 253: hand burials, scatters, remote burials and
// altar prays count lifetime with the XP/points actually
// granted; a full-Prayer altar pray counts separately.
func TestPrayerScoreboard253(t *testing.T) {
	pr, _ := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 43)
	board := pr.prayerScoreboard253(p)
	if board["totalBuried"] != 0 || board["maxPoints"] != 43 ||
		board["full"] != true {
		t.Fatalf("fresh board = %v", board)
	}
	bones := fixtureID("bones")
	ashes := fixtureID("fiendish_ashes")
	give(p, bones, 2)
	give(p, ashes, 1)
	board = pr.prayerScoreboard253(p)
	if board["bonesHeld"] != 2 || board["ashesHeld"] != 1 {
		t.Fatalf("held board = %v", board)
	}
	cycle := int64(0)
	withCycle(t, &cycle)
	if !pr.buryBone(buryEvent(p, bones, slotOf(p, bones))) {
		t.Fatal("bury refused")
	}
	cycle += 10 // past the shared click delay
	if !pr.scatterAshes(buryEvent(p, ashes, slotOf(p, ashes))) {
		t.Fatal("scatter refused")
	}
	req := &BuryRequest{Player: p, ItemID: bones}
	pr.buryRequest(req)
	if !req.Handled {
		t.Fatal("remote bury unhandled")
	}
	board = pr.prayerScoreboard253(p)
	// Bones 4 XP hand + 4 XP remote, ashes 10 XP.
	if board["bonesBuried"] != 1 || board["remoteBuried"] != 1 ||
		board["totalBuried"] != 2 || board["ashesScattered"] != 1 ||
		board["xpEarned"] != 18 || board["lastBoneID"] != bones ||
		board["bonesHeld"] != 1 {
		t.Fatalf("after bury/scatter board = %v", board)
	}
	// Altar at full Prayer counts full only; drained, it
	// counts the pray and the points restored.
	if !pr.handlePrayerAltar(p, FullPrayerMessage) {
		t.Fatal("full altar pray refused")
	}
	p.Skills().SetCurrentLevel(game.SkillPrayer, 10, true)
	if !pr.handlePrayerAltar(p, FullPrayerMessage) {
		t.Fatal("altar pray refused")
	}
	board = pr.prayerScoreboard253(p)
	if board["fullAltarPrays"] != 1 || board["altarPrays"] != 1 ||
		board["pointsRestored"] != 33 ||
		board["currentPoints"] != 43 || board["pointsMissing"] != 0 {
		t.Fatalf("after altar board = %v", board)
	}
	if line := pr.prayerScoreboardLine253(p); line == "" {
		t.Fatal("empty scoreboard line")
	}
	if nilBoard := pr.prayerScoreboard253(nil); nilBoard["totalBuried"] != 0 {
		t.Fatalf("nil board = %v", nilBoard)
	}
}
