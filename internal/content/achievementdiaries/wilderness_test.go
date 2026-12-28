package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// wireWildernessEmit routes the progress/completion emits back
// into the reset listeners, as the hub does in production.
func wireWildernessEmit(s *state) {
	s.emitHook = func(name string, payload any) {
		switch name {
		case "diary:task":
			s.onDiaryTask(payload)
		case "diary:task-completed":
			s.wildernessTaskCompleted(payload)
		case "diary:task-progressed":
			s.wildernessTaskProgressed(payload)
		}
	}
}

func TestWildernessTriggers(t *testing.T) {
	s := testState(t)
	wireWildernessEmit(s)
	p := lumbridgePlayer(game.Location{X: 3035, Y: 10140, Z: 0})
	for _, kill := range []struct {
		name string
		task string
	}{
		{"Bloodveld", "kill-a-bloodveld-in-the-wilderness-godwars-dunge"},
		{"Spiritual warrior", "kill-a-spiritual-warrior-in-the-wilderness-godwa"},
		{"Spiritual mage", "slay-a-spiritual-mage-inside-the-wilderness-godw"},
	} {
		s.wildernessNpcDeath(&plugins.NpcDeathEvent{Killer: p,
			NPC: namedNPC(kill.name, game.Location{X: 3035, Y: 10140, Z: 0})})
		if !s.hasTask(p, "wilderness", kill.task) {
			t.Fatalf("kill task %s not completed", kill.task)
		}
	}
	// Same NPC outside the dungeon does not count.
	p2 := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	s.wildernessNpcDeath(&plugins.NpcDeathEvent{Killer: p2,
		NPC: namedNPC("Bloodveld", game.Location{X: 3222, Y: 3218, Z: 0})})
	if s.hasTask(p2, "wilderness", "kill-a-bloodveld-in-the-wilderness-godwars-dunge") {
		t.Fatal("bloodveld task completed outside the Wilderness GWD")
	}
	s.wildernessObstacle(map[string]any{"player": p,
		"shortcut": "Rocks (Wilderness, Trollheim)"})
	s.wildernessEntLogs(map[string]any{"player": p, "itemId": 1515, "where": "Wilderness"})
	s.wildernessDialogueLine(map[string]any{"player": p, "npcId": 308,
		"text": "Don't suppose you've come across any strange emblems lately?"})
	s.wildernessEnteredGWD(map[string]any{"player": p, "objectId": 26767})
	for _, task := range []string{
		"take-the-agility-shortcut-from-trollheim-into-th",
		"chop-some-yew-logs-from-a-fallen-ent",
		"talk-to-the-emblem-trader-in-edgeville-about-emb",
		"enter-the-wilderness-godwars-dungeon",
	} {
		if !s.hasTask(p, "wilderness", task) {
			t.Fatalf("task %s not completed", task)
		}
	}
	// God spell against another player, both in the Wilderness.
	attacker := lumbridgePlayer(game.Location{X: 3100, Y: 3600, Z: 0})
	target := lumbridgePlayer(game.Location{X: 3105, Y: 3600, Z: 0})
	s.wildernessHitResolved(&plugins.CombatHitResolvedEvent{
		Attacker: &attacker.Mobile, Target: &target.Mobile,
		Hit: accurateSpellHit(attacker, target, 1190)})
	if !s.hasTask(attacker, "wilderness", "cast-one-of-the-3-god-spells-against-another-pla") {
		t.Fatal("god spell task not completed")
	}
}

func TestWildernessResourceArea(t *testing.T) {
	s := testState(t)
	wireWildernessEmit(s)
	p := lumbridgePlayer(game.Location{X: 3185, Y: 3935, Z: 0})
	s.wildernessSmithed(map[string]any{"player": p, "itemId": 1331})
	s.wildernessSmithed(map[string]any{"player": p, "itemId": 4567})
	// Crab: fish, then cook.
	s.wildernessCooked(map[string]any{"player": p, "itemId": 11936})
	if s.hasTask(p, "wilderness", crabTask) {
		t.Fatal("crab task without fishing first")
	}
	s.wildernessFished(map[string]any{"player": p, "itemId": 11934})
	s.wildernessCooked(map[string]any{"player": p, "itemId": 11936})
	// Magic logs: cut, then burn.
	s.wildernessChopped(map[string]any{"player": p, "logId": 1513, "logAmount": 1})
	s.wildernessBurned(map[string]any{"player": p, "itemId": 1513})
	for _, task := range []string{
		"smith-an-adamant-scimitar-in-the-resource-area",
		"smith-a-golden-helmet-in-the-resource-area",
		crabTask, logsTask,
	} {
		if !s.hasTask(p, "wilderness", task) {
			t.Fatalf("resource task %s not completed", task)
		}
	}
	// Another task completing between cut and burn resets.
	p2 := lumbridgePlayer(game.Location{X: 3185, Y: 3935, Z: 0})
	s.wildernessChopped(map[string]any{"player": p2, "logId": 1513, "logAmount": 1})
	s.completeDiaryTask(p2, "wilderness", "smith-an-adamant-scimitar-in-the-resource-area")
	s.wildernessBurned(map[string]any{"player": p2, "itemId": 1513})
	if s.hasTask(p2, "wilderness", logsTask) {
		t.Fatal("logs task survived another task completing")
	}
	// Rune scimitar from scratch: two golems, two bars, smith.
	p3 := lumbridgePlayer(game.Location{X: 3185, Y: 3935, Z: 0})
	s.wildernessGolemMined(map[string]any{"player": p3, "golem": "3180,3930", "killedIt": true})
	s.wildernessGolemMined(map[string]any{"player": p3, "golem": "3180,3930", "killedIt": true})
	s.wildernessGolemMined(map[string]any{"player": p3, "golem": "3190,3940", "killedIt": true})
	s.wildernessSmelted(map[string]any{"player": p3, "itemId": 2363})
	s.wildernessSmithed(map[string]any{"player": p3, "itemId": 1333})
	if s.hasTask(p3, "wilderness", runeTask) {
		t.Fatal("rune task with one bar")
	}
	s.wildernessSmelted(map[string]any{"player": p3, "itemId": 2363})
	s.wildernessSmithed(map[string]any{"player": p3, "itemId": 1333})
	if !s.hasTask(p3, "wilderness", runeTask) {
		t.Fatal("rune task not completed")
	}
}

func TestWildernessTrios(t *testing.T) {
	s := testState(t)
	wireWildernessEmit(s)
	p := lumbridgePlayer(game.Location{X: 3200, Y: 3800, Z: 0})
	kill := func(name string, npcID int) {
		s.wildernessBossRewarded(map[string]any{"killer": p, "npcId": npcID,
			"npc": namedNPC(name, game.Location{X: 3200, Y: 3800, Z: 0})})
	}
	kill("Crazy archaeologist", 0)
	kill("Chaos Fanatic", 0)
	// An elite kill resets the hard trio.
	kill("Artio", 11992)
	kill("Scorpia", 0)
	if s.hasTask(p, "wilderness", hardTrioTask) {
		t.Fatal("hard trio survived an elite kill")
	}
	kill("Crazy archaeologist", 0)
	kill("Chaos Fanatic", 0)
	if !s.hasTask(p, "wilderness", hardTrioTask) {
		t.Fatal("hard trio not completed")
	}
	// Elite trio via lesser versions.
	kill("Artio", 11992)
	kill("Spindel", 11998)
	kill("Calvar'ion", 11993)
	if !s.hasTask(p, "wilderness", eliteTrioTask) {
		t.Fatal("elite trio not completed")
	}
}
