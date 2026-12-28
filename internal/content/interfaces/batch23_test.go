package interfaces

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Batch 2/3 plugin tests (Phase 88).

func TestBankPinLockGate(t *testing.T) {
	hub := testHub(t)
	p, _ := testPlayer()
	// No PIN: bank opens.
	if allow := hub.EmitCanBank(p, "open"); allow != nil && !*allow {
		t.Fatal("no-PIN player denied bank")
	}
	p.SetAttribute("bank-pin:hash", pinHash(p, "1234"))
	allow := hub.EmitCanBank(p, "open")
	if allow == nil || *allow {
		t.Fatal("locked PIN player allowed bank")
	}
	// Deposit box exempt.
	if allow := hub.EmitCanBank(p, "deposit-box"); allow != nil && !*allow {
		t.Fatal("deposit-box not exempt")
	}
	if pinHash(p, "1234") == pinHash(p, "1235") {
		t.Fatal("pin hash collision")
	}
}

func TestCommandsOpen(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitCustomEvent("commands:open", map[string]any{"player": p, "parts": []string{"commands", "tel"}})
	if p.GetInterfaceId() != commandsGroupID {
		t.Fatalf("interface = %d", p.GetInterfaceId())
	}
	if sess.strings[(commandsGroupID<<16)|5] != "tel" {
		t.Fatalf("search = %q", sess.strings[(commandsGroupID<<16)|5])
	}
	if !strings.Contains(sess.strings[(commandsGroupID<<16)|7], "teleports") {
		t.Fatal("rows missing teleports command")
	}
}

func TestGroupingCreateLeave(t *testing.T) {
	t.Setenv("OSRS_GROUPS_FILE", filepath.Join(t.TempDir(), "groups.json"))
	resetGroupStoreForTest()
	hub := testHub(t)
	p, _ := testPlayer()
	p.Username = "groupleader"
	request := map[string]any{"player": p}
	hub.EmitCustomEvent("grouping:get", request)
	if request["group"] != nil {
		t.Fatal("group before create")
	}
	hub.Commands().Execute(p, "group create")
	request = map[string]any{"player": p}
	hub.EmitCustomEvent("grouping:get", request)
	if request["group"] == nil || request["role"] != "leader" {
		t.Fatalf("after create: %v", request)
	}
	hub.Commands().Execute(p, "group disband")
	request = map[string]any{"player": p}
	hub.EmitCustomEvent("grouping:get", request)
	if request["group"] != nil {
		t.Fatal("group after disband")
	}
}

func TestFriendsListChannelEvents(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if sess.varbits[6516] != 0 {
		t.Fatalf("panel varbit = %d", sess.varbits[6516])
	}
	request := map[string]any{"player": p}
	hub.EmitCustomEvent("friends-chat:channel", request)
	if _, ok := request["ranks"]; !ok {
		t.Fatal("channel ranks missing")
	}
}

func TestSetSkillLevelPresetsGate(t *testing.T) {
	hub := testHub(t)
	p, _ := testPlayer()
	// Presets unwired: click never claimed.
	request := map[string]any{"player": p, "childId": 1, "handled": false}
	hub.EmitCustomEvent("skills:stat-clicked", request)
	if request["handled"] == true {
		t.Fatal("claimed without presets")
	}
}

func TestWorldMapPositionPack(t *testing.T) {
	if got := packMapCoord(game.Location{X: 3222, Y: 3218, Z: 2}); got != (2<<28)|(3222<<14)|3218 {
		t.Fatalf("packed = %d", got)
	}
	hub := testHub(t)
	p, sess := testPlayer()
	sess.worldMap = true
	for i := 0; i < 4; i++ {
		hub.EmitPlayerProcess(&plugins.PlayerProcessEvent{Player: p})
	}
	if sess.mapPos == 0 {
		t.Fatal("map position never sent")
	}
}

func TestHitpointsXpRate(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	found := false
	for _, call := range sess.contentData {
		if len(call.datasets) > 0 && call.datasets[0].Key == "hitpointsXpRate" {
			found = true
		}
	}
	if !found {
		t.Fatal("hitpointsXpRate dataset not sent on login")
	}
}

func TestWorldMapPlayersAdminGate(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	sess.worldMap = true
	SetOnlinePlayers(func() []*game.Player { return []*game.Player{p} })
	defer SetOnlinePlayers(nil)
	// No rights source: not admin, nothing sent.
	hub.EmitPlayerProcess(&plugins.PlayerProcessEvent{Player: p})
	for _, call := range sess.contentData {
		if len(call.datasets) > 0 && call.datasets[0].Key == "worldMapPlayers" {
			t.Fatal("worldMapPlayers sent to non-admin")
		}
	}
}

func TestSideChannelsLogin(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	found := false
	for _, call := range sess.contentData {
		if call.source == "grouping-tab" {
			found = true
		}
	}
	if !found {
		t.Fatal("grouping-tab enum overrides not sent")
	}
}

func TestReportAbuseOption(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if len(sess.playerOpts) == 0 || sess.playerOpts[0].slot != 8 || sess.playerOpts[0].option != "Report" {
		t.Fatalf("player options = %+v", sess.playerOpts)
	}
	// Social report writes JSONL.
	file := filepath.Join(t.TempDir(), "reports.jsonl")
	t.Setenv("OSRS_ABUSE_REPORTS_FILE", file)
	hub.EmitSocialPacket(&plugins.SocialPacketEvent{Player: p, Packet: game.SocialPacket{
		Kind: game.SocialPacketReportAbuse, Name: "badguy", RuleID: 4,
	}})
	raw, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(raw), "badguy") {
		t.Fatalf("report file = %q err=%v", raw, err)
	}
}

func TestItemsKeptOnDeathOpen(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (387 << 16) | 5, GroupID: 387, HasGroupID: true,
		ChildID: 5, HasChildID: true,
	})
	if len(sess.subOpens) == 0 && len(sess.packets) == 0 {
		t.Fatal("items kept interface not opened")
	}
}

func TestDestroyItemDropablePasses(t *testing.T) {
	hub := testHub(t)
	p, _ := testPlayer()
	// Unknown item (no defs): policy must not panic; handled
	// only for preset/non-dropable with a prompt.
	event := &plugins.ItemDropEvent{Player: p, Item: game.NewItem(995, 1), ItemID: 995, Slot: 0}
	hub.EmitItemDropPolicy(event)
}

func TestMinigameTeleportsCooldown(t *testing.T) {
	testHub(t)
	p, _ := testPlayer()
	p.SetAttribute("minigame-teleport:last-minute", dateMinutes())
	if minigameCanStart(p) {
		t.Fatal("cooldown not enforced")
	}
	p.SetAttribute("minigame-teleport:last-minute", dateMinutes()-21)
	if left := minigameMinutesLeft(dateMinutes() - 21); left != 0 {
		t.Fatalf("left = %d", left)
	}
	if !minigamesOK || len(minigamesData.Minigames) == 0 {
		t.Fatal("minigame data not decoded")
	}
}

func TestActivityAdviserSerialise(t *testing.T) {
	if got := adviserSerialise([][3]int{{1, 10, 4}, {2, 20, 1}}); got != "12||2||5||1||10||4||0||0||2||20||1||0||0" {
		t.Fatalf("serialise = %q", got)
	}
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if sess.varbits[5367] != 1 {
		t.Fatalf("include-members varbit = %d", sess.varbits[5367])
	}
}

func TestTeleportInterfaceOpen(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitCustomEvent("teleports:open", map[string]any{"player": p, "parts": []string{"teleports"}})
	if p.GetInterfaceId() != teleportsGroupID {
		t.Fatalf("interface = %d", p.GetInterfaceId())
	}
	if sess.strings[(teleportsGroupID<<16)|10] != "Teleports" {
		t.Fatal("panel title missing")
	}
	if !teleportsOK || len(teleportsData.Destinations) < 100 {
		t.Fatalf("destinations = %d", len(teleportsData.Destinations))
	}
	// last with no recent: message, no teleport.
	hub.EmitCustomEvent("teleports:open", map[string]any{"player": p, "parts": []string{"teleports", "last"}})
}

func TestTeleportsBossDialogue(t *testing.T) {
	testHub(t)
	p, sess := testPlayer()
	if !handleTeleportButton(p, 7455) {
		t.Fatal("boss menu not handled")
	}
	if sess.strings[2493] != "Boss teleports" || sess.strings[2494] != "Callisto" {
		t.Fatalf("dialogue = %q %q", sess.strings[2493], sess.strings[2494])
	}
	if sess.chatbox != 2492 {
		t.Fatalf("chatbox = %d", sess.chatbox)
	}
	// More options -> page 2.
	if !handleTeleportButton(p, 2498) {
		t.Fatal("more options not handled")
	}
	if sess.strings[2494] != "KBD" {
		t.Fatalf("page2 first = %q", sess.strings[2494])
	}
	if handleTeleportButton(p, 12345) {
		t.Fatal("unknown button handled")
	}
}

func TestSkillLevelUpAnnounce(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	hub.EmitPlayerLevelUp(&plugins.PlayerLevelUpEvent{
		Player: p, Skill: game.SkillAttack, OldLevel: 4, NewLevel: 5,
	})
	joined := strings.Join(sess.messages, "\n")
	if !strings.Contains(joined, "advanced your Attack level") {
		t.Fatalf("messages = %q", joined)
	}
	if sess.chatbox != 233 {
		t.Fatalf("popup chatbox = %d", sess.chatbox)
	}
	if len(sess.jingles) == 0 {
		t.Fatal("no jingle")
	}
	// Continue closes / finishes.
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (233 << 16) | 3,
	})
}
