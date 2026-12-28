package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// fremennikEmit answers diary:task itself, the quest queries
// from the given complete/started sets, the tiara/kings
// reset on diary:task-completed, and the Miscellania /
// menagerie queries from the given answers (nil = unanswered,
// the production state today).
func fremennikEmit(s *state, complete, started map[string]bool, approval *int, inMenagerie *bool) {
	s.emitHook = func(name string, payload any) {
		switch name {
		case "diary:task":
			s.onDiaryTask(payload)
		case "diary:task-completed":
			s.fremennikTaskCompleted(payload)
		case "quest:is-complete":
			if request, ok := payload.(map[string]any); ok {
				key, _ := request["key"].(string)
				request["complete"] = complete[key]
			}
		case "quest:is-started":
			if request, ok := payload.(map[string]any); ok {
				key, _ := request["key"].(string)
				request["started"] = started[key]
			}
		case "miscellania:get-approval":
			if approval != nil {
				if request, ok := payload.(map[string]any); ok {
					request["value"] = *approval
				}
			}
		case "construction:in-menagerie":
			if inMenagerie != nil {
				if request, ok := payload.(map[string]any); ok {
					request["inMenagerie"] = *inMenagerie
				}
			}
		}
	}
}

var fremennikAllQuests = map[string]bool{
	"fremennik_trials": true, "giant_dwarf": true, "eadgars_ruse": true,
	"eagles_peak": true, "fairytale_ii_cure_a_queen": true,
	"the_fremennik_isles": true, "lunar_diplomacy": true,
	"horror_from_the_deep": true,
}

func TestFremennikTriggers(t *testing.T) {
	rellekka := game.Location{X: 2660, Y: 3680, Z: 0}
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"yrsa shop", rellekka, func(s *state, p *game.Player) {
			s.fremennikShopOpened(map[string]any{"player": p, "shopId": 1387})
		}, "change-your-boots-at-yrsa-s-shoe-store"},
		{"stonemasons shop", game.Location{X: 2850, Y: 10200, Z: 0},
			func(s *state, p *game.Player) {
				s.fremennikShopOpened(map[string]any{"player": p, "shopId": 1193})
			}, "browse-the-stonemasons-shop"},
		{"cerulean twitch", rellekka, func(s *state, p *game.Player) {
			s.fremennikHunter(map[string]any{"player": p, "npcId": 5550})
		}, "catch-a-cerulean-twitch"},
		{"snowy knight", rellekka, func(s *state, p *game.Player) {
			s.fremennikHunter(map[string]any{"player": p, "npcId": 5554})
		}, "catch-a-snowy-knight"},
		{"sabre-toothed kyatt", rellekka, func(s *state, p *game.Player) {
			s.fremennikHunter(map[string]any{"player": p, "npcId": 2907})
		}, "catch-a-sabre-toothed-kyatt"},
		{"coal in rellekka", rellekka, func(s *state, p *game.Player) {
			s.fremennikMined(map[string]any{"player": p, "itemId": 453})
		}, "mine-some-coal-in-rellekka"},
		{"gold arzinian", game.Location{X: 2350, Y: 4960, Z: 0},
			func(s *state, p *game.Player) {
				s.fremennikMined(map[string]any{"player": p, "itemId": 444})
			}, "mine-some-gold-at-the-arzinian-mine"},
		{"dragonstone amulet neitiznot", game.Location{X: 2344, Y: 3811, Z: 0},
			func(s *state, p *game.Player) {
				s.fremennikCrafted(map[string]any{"player": p, "itemId": 1683})
			}, "create-a-dragonstone-amulet-in-the-neitiznot-fur"},
		{"super defence rellekka", rellekka, func(s *state, p *game.Player) {
			s.fremennikMixed(map[string]any{"player": p, "itemId": 2442})
		}, "mix-a-super-defence-potion-in-the-fremennik-prov"},
		{"fish stall", rellekka, func(s *state, p *game.Player) {
			s.fremennikThieved(map[string]any{"player": p, "method": "stall",
				"stall": "Fish stall", "location": rellekka})
		}, "steal-from-the-rellekka-fish-stalls"},
		{"keldagrim baker stall", game.Location{X: 2850, Y: 10200, Z: 0},
			func(s *state, p *game.Player) {
				s.fremennikThieved(map[string]any{"player": p, "method": "stall",
					"stall":    "Baker's stall",
					"location": game.Location{X: 2850, Y: 10200, Z: 0}})
			}, "steal-from-the-keldagrim-crafting-or-baker-s-sta"},
		{"keldagrim gem stall", game.Location{X: 2850, Y: 10200, Z: 0},
			func(s *state, p *game.Player) {
				s.fremennikThieved(map[string]any{"player": p, "method": "stall",
					"stall":    "Gem stall",
					"location": game.Location{X: 2850, Y: 10200, Z: 0}})
			}, "steal-from-the-keldagrim-gem-stall"},
		{"troll stronghold", game.Location{X: 2850, Y: 10080, Z: 2},
			func(s *state, p *game.Player) {
				s.fremennikTrollStrongholdEntered(&plugins.ZoneEvent{Player: p})
			}, "enter-the-troll-stronghold"},
		{"eagle polar", rellekka, func(s *state, p *game.Player) {
			s.fremennikEagleArrived(map[string]any{"player": p, "eyrie": "polar"})
		}, "travel-to-the-snowy-hunter-area-via-eagle"},
		{"fairy ring CIP", rellekka, func(s *state, p *game.Player) {
			s.fremennikFairyRingLanded(map[string]any{"player": p,
				"source": "fairy-ring", "code": "CIP"})
		}, "travel-to-miscellania-by-fairy-ring"},
		{"trollheim teleport", rellekka, func(s *state, p *game.Player) {
			s.fremennikSpellArrival(map[string]any{"player": p,
				"name": "Trollheim Teleport"})
		}, "teleport-to-trollheim"},
		{"waterbirth teleport", rellekka, func(s *state, p *game.Player) {
			s.fremennikSpellArrival(map[string]any{"player": p,
				"name": "waterbirth teleport"})
		}, "teleport-to-waterbirth-island"},
		{"bucket rellekka well", rellekka, func(s *state, p *game.Player) {
			s.fremennikWaterFilled(map[string]any{"player": p, "itemId": 1925,
				"name": "well", "location": game.Location{X: 2668, Y: 3660, Z: 0}})
		}, "fill-a-bucket-with-water-at-the-rellekka-well"},
		{"approval changed", rellekka, func(s *state, p *game.Player) {
			s.fremennikApprovalChanged(map[string]any{"player": p,
				"value": 127, "max": 127})
		}, "obtain-100-support-from-your-kingdom-subjects"},
		{"shield made", rellekka, func(s *state, p *game.Player) {
			s.fremennikShieldMade(map[string]any{"player": p})
		}, "craft-a-neitiznot-shield-on-neitiznot"},
		{"astral runes", rellekka, func(s *state, p *game.Player) {
			s.fremennikRunecrafted(map[string]any{"player": p, "runeId": 9075,
				"rolls": 28, "amountPerEssence": 2, "bonusRunes": 0})
		}, "craft-56-astral-runes-simultaneously-from-essenc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			fremennikEmit(s, fremennikAllQuests, fremennikAllQuests, nil, nil)
			p := lumbridgePlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, "fremennik", tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
	// Quest gates fail closed with no quest answers.
	s := testState(t)
	fremennikEmit(s, nil, nil, nil, nil)
	p := lumbridgePlayer(rellekka)
	s.fremennikShopOpened(map[string]any{"player": p, "shopId": 1387})
	s.fremennikSpellArrival(map[string]any{"player": p, "name": "trollheim teleport"})
	if s.hasTask(p, "fremennik", "change-your-boots-at-yrsa-s-shoe-store") ||
		s.hasTask(p, "fremennik", "teleport-to-trollheim") {
		t.Fatal("quest-gated task completed without the quest")
	}
}

func TestFremennikCountersAndSequences(t *testing.T) {
	s := testState(t)
	fremennikEmit(s, fremennikAllQuests, fremennikAllQuests, nil, nil)
	rellekka := game.Location{X: 2660, Y: 3680, Z: 0}
	p := lumbridgePlayer(rellekka)
	// Rock crabs: five kills (giant rock crab does not count).
	for i := 0; i < 4; i++ {
		s.fremennikNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: 100,
			NPC: namedNPC("Rock Crab", rellekka)})
	}
	s.fremennikNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: 2261,
		NPC: namedNPC("Giant Rock Crab", rellekka)})
	if s.hasTask(p, "fremennik", "kill-5-rock-crabs") {
		t.Fatal("rock crab task at four")
	}
	s.fremennikNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: 102,
		NPC: namedNPC("Rock Crab", rellekka)})
	if !s.hasTask(p, "fremennik", "kill-5-rock-crabs") {
		t.Fatal("rock crab task not completed at five")
	}
	// Brine rat + spiritual mage in the dungeon.
	s.fremennikNpcDeath(&plugins.NpcDeathEvent{Killer: p,
		NPC: namedNPC("Brine rat", rellekka)})
	s.fremennikNpcDeath(&plugins.NpcDeathEvent{Killer: p,
		NPC: namedNPC("Spiritual mage", game.Location{X: 2900, Y: 5300, Z: 1})})
	if !s.hasTask(p, "fremennik", "slay-a-brine-rat") ||
		!s.hasTask(p, "fremennik", "slay-a-spiritual-mage-within-the-godwars-dungeon") {
		t.Fatal("brine rat / spiritual mage tasks not completed")
	}
	// Snape grass: amount-based on Waterbirth.
	p2 := lumbridgePlayer(game.Location{X: 2520, Y: 3740, Z: 0})
	s.fremennikGroundItemTaken(map[string]any{"player": p2, "itemId": 231,
		"amount": 3, "source": "pickup",
		"groundItem": &game.ItemOnGround{Position: game.Location{X: 2520, Y: 3740, Z: 0}}})
	if s.hasTask(p2, "fremennik", "collect-5-snape-grass-on-waterbirth-island") {
		t.Fatal("snape grass task at three")
	}
	s.fremennikGroundItemTaken(map[string]any{"player": p2, "itemId": 231,
		"amount": 2, "source": "pickup",
		"groundItem": &game.ItemOnGround{Position: game.Location{X: 2520, Y: 3740, Z: 0}}})
	if !s.hasTask(p2, "fremennik", "collect-5-snape-grass-on-waterbirth-island") {
		t.Fatal("snape grass task not completed at five")
	}
	// Adamantite on Jatizso: five.
	p3 := lumbridgePlayer(game.Location{X: 2400, Y: 10200, Z: 0})
	for i := 0; i < 5; i++ {
		s.fremennikMined(map[string]any{"player": p3, "itemId": 449})
	}
	if !s.hasTask(p3, "fremennik", "mine-5-adamantite-ores-on-jatizso") {
		t.Fatal("adamantite task not completed at five")
	}
	// Oak chop then burn in the province.
	p4 := lumbridgePlayer(rellekka)
	s.fremennikBurned(map[string]any{"player": p4, "itemId": 1521})
	if s.hasTask(p4, "fremennik", "chop-and-burn-some-oak-logs-in-the-fremennik-pro") {
		t.Fatal("oak task without chopping")
	}
	s.fremennikChopped(map[string]any{"player": p4, "logId": 1521})
	s.fremennikBurned(map[string]any{"player": p4, "itemId": 1521})
	if !s.hasTask(p4, "fremennik", "chop-and-burn-some-oak-logs-in-the-fremennik-pro") {
		t.Fatal("oak task not completed after chop+burn")
	}
}

func TestFremennikTiaraAndKingsReset(t *testing.T) {
	s := testState(t)
	fremennikEmit(s, fremennikAllQuests, fremennikAllQuests, nil, nil)
	rellekka := game.Location{X: 2660, Y: 3680, Z: 0}
	furnace := game.Location{X: 2617, Y: 3667, Z: 0}
	// Tiara from scratch, interrupted by another task.
	p := lumbridgePlayer(rellekka)
	s.fremennikMined(map[string]any{"player": p, "itemId": 442})
	p.SetLocation(furnace)
	s.fremennikSmelted(map[string]any{"player": p, "itemId": 2355})
	s.fremennikHunter(map[string]any{"player": p, "npcId": 5550}) // resets
	p.SetLocation(rellekka)
	s.fremennikCrafted(map[string]any{"player": p, "itemId": 5525})
	if s.hasTask(p, "fremennik", "craft-a-tiara-from-scratch-in-rellekka") {
		t.Fatal("tiara task completed after an interrupting task")
	}
	// Uninterrupted sequence completes.
	s.fremennikMined(map[string]any{"player": p, "itemId": 442})
	p.SetLocation(furnace)
	s.fremennikSmelted(map[string]any{"player": p, "itemId": 2355})
	p.SetLocation(rellekka)
	s.fremennikCrafted(map[string]any{"player": p, "itemId": 5525})
	if !s.hasTask(p, "fremennik", "craft-a-tiara-from-scratch-in-rellekka") {
		t.Fatal("tiara task not completed")
	}
	// Kings: each once, reset by another task in between.
	p2 := lumbridgePlayer(rellekka)
	killKing := func(id int) {
		s.fremennikNpcDeath(&plugins.NpcDeathEvent{Killer: p2, NpcID: id,
			NPC: namedNPC("Dagannoth King", rellekka)})
	}
	killKing(2265)
	killKing(2266)
	s.fremennikHunter(map[string]any{"player": p2, "npcId": 5554}) // resets
	killKing(2267)
	if s.hasTask(p2, "fremennik", "kill-each-of-the-dagannoth-kings") {
		t.Fatal("kings task completed after an interrupting task")
	}
	killKing(2265)
	killKing(2266)
	if !s.hasTask(p2, "fremennik", "kill-each-of-the-dagannoth-kings") {
		t.Fatal("kings task not completed")
	}
	// Generals: all four factions, no reset.
	p3 := lumbridgePlayer(game.Location{X: 2900, Y: 5300, Z: 0})
	for faction, id := range map[string]int{
		"armadyl": 3162, "bandos": 2215, "saradomin": 2205,
	} {
		s.fremennikGodWarsKill(map[string]any{"player": p3,
			"npcId": id, "faction": faction})
	}
	if s.hasTask(p3, "fremennik", "kill-the-generals-of-armadyl-bandos-saradomin-an") {
		t.Fatal("generals task at three")
	}
	s.fremennikGodWarsKill(map[string]any{"player": p3,
		"npcId": 3129, "faction": "zamorak"})
	if !s.hasTask(p3, "fremennik", "kill-the-generals-of-armadyl-bandos-saradomin-an") {
		t.Fatal("generals task not completed")
	}
}

func TestFremennikPetRockLighthouseApprovalForeman(t *testing.T) {
	rellekka := game.Location{X: 2660, Y: 3680, Z: 0}
	// Pet rock: unanswered menagerie query stays fail-closed;
	// answered, it completes in a private area.
	s := testState(t)
	fremennikEmit(s, fremennikAllQuests, fremennikAllQuests, nil, nil)
	p := lumbridgePlayer(rellekka)
	game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(2600, 2720, 3640, 3740, 0)}).Add(p)
	s.fremennikGroundItemTaken(map[string]any{"player": p, "itemId": 3695,
		"amount": 1, "source": "pickup"})
	if s.hasTask(p, "fremennik", "pick-up-your-pet-rock-from-your-poh-menagerie") {
		t.Fatal("pet rock task without a menagerie answer")
	}
	yes := true
	fremennikEmit(s, fremennikAllQuests, fremennikAllQuests, nil, &yes)
	s.fremennikGroundItemTaken(map[string]any{"player": p, "itemId": 3695,
		"amount": 1, "source": "pickup"})
	if !s.hasTask(p, "fremennik", "pick-up-your-pet-rock-from-your-poh-menagerie") {
		t.Fatal("pet rock task not completed with a menagerie answer")
	}
	// Lighthouse: gate without the quest, credit after landing.
	s2 := testState(t)
	fremennikEmit(s2, nil, nil, nil, nil)
	p2 := lumbridgePlayer(game.Location{X: 1975, Y: 4408, Z: 3})
	gate := &plugins.ObjectInteractionEvent{Player: p2,
		ObjectID: 10194, Location: game.Location{X: 1975, Y: 4408, Z: 3}}
	s2.fremennikLighthouseGate(gate)
	if !gate.Handled {
		t.Fatal("lighthouse ladder not gated without Horror from the Deep")
	}
	fremennikEmit(s2, fremennikAllQuests, fremennikAllQuests, nil, nil)
	gate.Handled = false
	s2.fremennikLighthouseGate(gate)
	if gate.Handled {
		t.Fatal("lighthouse ladder gated with Horror from the Deep complete")
	}
	p2.SetLocation(game.Location{X: 2506, Y: 10018, Z: 0})
	s2.fremennikLighthouseArrived(map[string]any{"player": p2,
		"objectId": 10194, "location": game.Location{X: 1975, Y: 4408, Z: 3}})
	if !s2.hasTask(p2, "fremennik", "visit-the-lighthouse-from-waterbirth-island") {
		t.Fatal("lighthouse task not completed")
	}
	// Login approval backfill.
	s3 := testState(t)
	full := 127
	fremennikEmit(s3, nil, nil, &full, nil)
	p3 := lumbridgePlayer(rellekka)
	s3.fremennikLoginApproval(&plugins.PlayerLoginEvent{Player: p3})
	if !s3.hasTask(p3, "fremennik", "obtain-100-support-from-your-kingdom-subjects") {
		t.Fatal("login approval backfill did not complete")
	}
	// Blast Furnace foreman line needs Giant Dwarf started and
	// 60 Smithing.
	s4 := testState(t)
	fremennikEmit(s4, nil, map[string]bool{"giant_dwarf": true}, nil, nil)
	p4 := lumbridgePlayer(rellekka)
	line := map[string]any{"player": p4, "npcId": 2923,
		"text": "A human has level 60 smithing? How extraordinary!"}
	s4.fremennikDialogueLine(line)
	if s4.hasTask(p4, "fremennik", "obtain-the-blast-furnace-foreman-s-permission-to") {
		t.Fatal("foreman task without 60 Smithing")
	}
	p4.Skills().SetExperience(game.SkillSmithing, 273742) // level 60
	s4.fremennikDialogueLine(line)
	if !s4.hasTask(p4, "fremennik", "obtain-the-blast-furnace-foreman-s-permission-to") {
		t.Fatal("foreman task not completed")
	}
}

// completeDiaryTier finishes one tier directly (test setup
// for NotedDrops/Cape).
func completeDiaryTier(t *testing.T, s *state, p *game.Player, diaryKey, tier string) {
	t.Helper()
	diary := s.tables.ByKey[diaryKey]
	if diary == nil {
		t.Fatalf("no diary %s", diaryKey)
	}
	for _, task := range diary.Tiers[tier].Tasks {
		s.completeTask(p, diaryKey, task.Key)
	}
}

func TestNotedDrops(t *testing.T) {
	s := testState(t)
	fremennikEmit(s, nil, nil, nil, nil)
	p := lumbridgePlayer(game.Location{X: 2660, Y: 3680, Z: 0})
	roll := func(npc *game.NPC, npcID int, drops ...npcdrops.Drop) []npcdrops.Drop {
		event := &npcdrops.RollEvent{Killer: p, NPC: npc, NpcID: npcID, Drops: drops}
		s.notedDropsRoll(event)
		return event.Drops
	}
	brimhaven := game.Location{X: 2650, Y: 9500, Z: 0}
	// Nothing noted before the tiers complete, except
	// Wilderness aviansie bars.
	drops := roll(namedNPC("Goat", brimhaven), 0, npcdrops.Drop{ItemID: 9735})
	if drops[0].Noted {
		t.Fatal("goat horn noted without Desert easy")
	}
	drops = roll(namedNPC("Aviansie", game.Location{X: 3030, Y: 10140, Z: 0}), 0,
		npcdrops.Drop{ItemID: 2361})
	if !drops[0].Noted {
		t.Fatal("wilderness aviansie bar not noted")
	}
	completeDiaryTier(t, s, p, "desert", "easy")
	completeDiaryTier(t, s, p, "falador", "hard")
	completeDiaryTier(t, s, p, "karamja", "elite")
	completeDiaryTier(t, s, p, "wilderness", "elite")
	completeDiaryTier(t, s, p, "fremennik", "hard")
	completeDiaryTier(t, s, p, "fremennik", "elite")
	cases := []struct {
		name  string
		npc   *game.NPC
		npcID int
		item  int
		noted bool
	}{
		{"goat horn", namedNPC("Goat", brimhaven), 0, 9735, true},
		{"mole skin", namedNPC("Giant Mole", brimhaven), 0, 7418, true},
		{"mole claw", namedNPC("Giant Mole", brimhaven), 0, 7416, true},
		{"red dragonhide brimhaven", namedNPC("Red dragon", brimhaven), 0, 1749, true},
		{"red dragonhide elsewhere", namedNPC("Red dragon",
			game.Location{X: 3200, Y: 3300, Z: 0}), 0, 1749, false},
		{"iron bar brimhaven", namedNPC("Iron dragon", brimhaven), 0, 2351, true},
		{"dragon bones wilderness", namedNPC("Green dragon",
			game.Location{X: 3300, Y: 3700, Z: 0}), 0, 536, true},
		{"dragon bones kbd excluded", namedNPC("King Black Dragon",
			game.Location{X: 3300, Y: 3700, Z: 0}), 0, 536, false},
		{"dragon bones safe", namedNPC("Green dragon",
			game.Location{X: 3200, Y: 3300, Z: 0}), 0, 536, false},
		{"dagannoth bones king", namedNPC("Dagannoth Rex", brimhaven), 2267, 6729, true},
		{"dagannoth bones non-king", namedNPC("Dagannoth", brimhaven), 0, 6729, false},
		{"aviansie bar gwd", namedNPC("Aviansie",
			game.Location{X: 2900, Y: 5300, Z: 0}), 0, 2361, true},
		{"aviansie bar elsewhere", namedNPC("Aviansie",
			game.Location{X: 3200, Y: 3300, Z: 0}), 0, 2361, false},
	}
	for _, tc := range cases {
		drops := roll(tc.npc, tc.npcID, npcdrops.Drop{ItemID: tc.item})
		if drops[0].Noted != tc.noted {
			t.Errorf("%s: noted = %v, want %v", tc.name, drops[0].Noted, tc.noted)
		}
	}
}
