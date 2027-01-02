package game

import "testing"

// Phase 203 gap fixes: the global world-tag seam and the
// PvP-world bot exemption at the teleport Wilderness gate.

func TestGlobalWorldTags203(t *testing.T) {
	t.Cleanup(func() { SetGlobalWorldTags(nil) })
	SetGlobalWorldTags(nil)
	if HasGlobalWorldTag("pvp") {
		t.Fatal("pvp tag present with no tags installed")
	}
	SetGlobalWorldTags([]string{"pvp", "", "deadman"})
	if !HasGlobalWorldTag("pvp") || !HasGlobalWorldTag("deadman") {
		t.Fatal("installed tags not readable")
	}
	if HasGlobalWorldTag("league") {
		t.Fatal("uninstalled tag readable")
	}
	SetGlobalWorldTags([]string{"league"})
	if HasGlobalWorldTag("pvp") || !HasGlobalWorldTag("league") {
		t.Fatal("tag set not replaced")
	}
	SetGlobalWorldTags(nil)
	if HasGlobalWorldTag("league") {
		t.Fatal("tags not cleared")
	}
}

func TestTeleportBotExemptionPvpWorld203(t *testing.T) {
	t.Cleanup(func() { SetGlobalWorldTags(nil) })
	dest := Location{X: 3221, Y: 3218, Z: 0}
	// Level-21 Wilderness (see TestCheckTeleportReqsWilderness).
	bot := teleportTestPlayer(t, 99, 99)
	bot.IsBot = true
	bot.SetLocation(Location{X: 3100, Y: 3680, Z: 0})
	installWilderness(t, bot, pvpWilderness())

	SetGlobalWorldTags(nil)
	if CheckTeleportReqs(bot, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("bot passed above level 20 on a normal world")
	}
	SetGlobalWorldTags([]string{"pvp"})
	if !CheckTeleportReqs(bot, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("bot refused above level 20 on a PvP world")
	}
	// A human on the PvP world is still level-gated.
	human := teleportTestPlayer(t, 99, 99)
	human.SetLocation(Location{X: 3100, Y: 3680, Z: 0})
	installWilderness(t, human, pvpWilderness())
	if CheckTeleportReqs(human, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("human passed above level 20 on a PvP world")
	}
}
