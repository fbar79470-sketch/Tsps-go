package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestKourendTriggers(t *testing.T) {
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"iron at mount karuulm", game.Location{X: 1280, Y: 3810, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendMined(map[string]any{"player": p, "itemId": 440,
					"location": game.Location{X: 1280, Y: 3810, Z: 0}})
			}, "mine-some-iron-at-the-mount-karuulm-mine"},
		{"lovakite", game.Location{X: 1437, Y: 3840, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendMined(map[string]any{"player": p, "itemId": 13356})
			}, "mine-some-lovakite"},
		{"volcanic sulphur", game.Location{X: 1450, Y: 3870, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendMined(map[string]any{"player": p, "itemId": 13571})
			}, "mine-some-volcanic-sulphur"},
		{"hosidius fruit stall", game.Location{X: 1780, Y: 3600, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendThieved(map[string]any{"player": p, "method": "stall",
					"stall":    "Fruit Stall",
					"location": game.Location{X: 1780, Y: 3600, Z: 0}})
			}, "steal-from-a-hosidius-food-stall"},
		{"warrens general store", game.Location{X: 1715, Y: 3610, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendShopOpened(map[string]any{"player": p,
					"shopName": "Warrens General Store"})
			}, "browse-the-warrens-general-store"},
		{"strength potion in lovakengj pub", game.Location{X: 1570, Y: 3760, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendHerbloreMade(map[string]any{"player": p, "itemId": 115})
			}, "create-a-strength-potion-in-the-lovakengj-pub"},
		{"trout from river molch", game.Location{X: 1240, Y: 3720, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendFished(map[string]any{"player": p, "itemId": 335})
			}, "fish-a-trout-from-the-river-molch"},
		{"bluegill on molch island", game.Location{X: 1375, Y: 3625, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendFished(map[string]any{"player": p, "itemId": 22826})
			}, "catch-a-bluegill-on-molch-island"},
		{"chinchompa in woodland", game.Location{X: 1485, Y: 3505, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendHunter(map[string]any{"player": p, "npcId": 2910})
			}, "catch-a-chinchompa-in-the-kourend-woodland"},
		{"mahogany north of farming guild", game.Location{X: 1237, Y: 3770, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendChopped(map[string]any{"player": p, "logId": 6332})
			}, "chop-some-mahogany-logs-north-of-the-farming-gui"},
		{"boulder leap", game.Location{X: 1760, Y: 3853, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendObstacle(map[string]any{"player": p, "objectId": 27990})
			}, "use-the-boulder-leap-in-the-arceuus-essence-mine"},
		{"adamantite in forsaken tower", game.Location{X: 1610, Y: 3815, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendSmelted(map[string]any{"player": p, "itemId": 2361,
					"furnaceId": 56366})
			}, "smelt-an-adamantite-bar-in-the-forsaken-tower"},
		{"blood runes", game.Location{X: 1715, Y: 3825, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendRunecrafted(map[string]any{"player": p, "runeId": 565,
					"altarId": 27978})
			}, "craft-one-or-more-blood-runes-from-dark-essence"},
		{"saltpetre", game.Location{X: 1540, Y: 3630, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendSaltpetreDug(map[string]any{"player": p, "amount": 3})
			}, "dig-up-some-saltpetre"},
		{"ape atoll tablet", game.Location{X: 1630, Y: 3865, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendTabletMade(map[string]any{"player": p, "itemId": 19631})
			}, "create-an-ape-atoll-teleport-tablet"},
		{"xeric heart", game.Location{X: 1645, Y: 3675, Z: 0},
			func(s *state, p *game.Player) {
				s.kourendXericsTalisman(map[string]any{"player": p,
					"destination": "heart"})
			}, "teleport-to-xeric-s-heart-using-xeric-s-talisman"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			wireEmit(s)
			p := lumbridgePlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, "kourend", tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
}

func TestKourendSequencesKillsAndZone(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 1780, Y: 3620, Z: 0})
	// Anglerfish: cook without a catch does not credit; catch
	// then cook in Great Kourend does, and clears the flag.
	s.kourendCooked(map[string]any{"player": p, "itemId": 13441})
	if s.hasTask(p, "kourend", "catch-an-anglerfish-and-cook-it-whilst-in-great") {
		t.Fatal("anglerfish credited without a catch")
	}
	s.kourendFished(map[string]any{"player": p, "itemId": 13439})
	s.kourendCooked(map[string]any{"player": p, "itemId": 13441})
	if !s.hasTask(p, "kourend", "catch-an-anglerfish-and-cook-it-whilst-in-great") {
		t.Fatal("anglerfish task not completed")
	}
	if attributeBool(p, kourendAnglerAttribute) {
		t.Fatal("anglerfish flag not cleared")
	}
	// Battlestaff: needs the guild celastrus harvest first.
	p2 := lumbridgePlayer(game.Location{X: 1243, Y: 3749, Z: 0})
	s.kourendFletched(map[string]any{"player": p2, "itemId": 1391})
	if s.hasTask(p2, "kourend", "create-your-own-battlestaff-from-scratch-within") {
		t.Fatal("battlestaff credited without a harvest")
	}
	s.kourendHarvested(map[string]any{"player": p2, "crop": "CELASTRUS",
		"itemId": 22935, "amount": 1,
		"patch": map[string]any{"x": 1243, "y": 3749, "z": 0}})
	s.kourendFletched(map[string]any{"player": p2, "itemId": 1391})
	if !s.hasTask(p2, "kourend", "create-your-own-battlestaff-from-scratch-within") {
		t.Fatal("battlestaff task not completed")
	}
	// Memoirs: five distinct cities, duplicates ignored.
	p3 := lumbridgePlayer(game.Location{X: 1645, Y: 3675, Z: 0})
	for _, city := range []string{"hosidius", "hosidius", "piscarilius",
		"shayzien", "lovakengj"} {
		s.kourendMemoirsTeleported(map[string]any{"player": p3, "city": city})
	}
	if s.hasTask(p3, "kourend", "use-kharedst-s-memoirs-to-teleport-to-all-five-c") {
		t.Fatal("memoirs credited before all five cities")
	}
	s.kourendMemoirsTeleported(map[string]any{"player": p3, "city": "arceuus"})
	if !s.hasTask(p3, "kourend", "use-kharedst-s-memoirs-to-teleport-to-all-five-c") {
		t.Fatal("memoirs task not completed")
	}
	// Monster examine on a Quidamortem troll.
	s.kourendMonsterExamined(map[string]any{"player": p,
		"npc": namedNPC("Mountain troll", game.Location{X: 1230, Y: 3500, Z: 0})})
	if !s.hasTask(p, "kourend", "cast-monster-examine-on-a-troll-south-of-mount-q") {
		t.Fatal("monster examine task not completed")
	}
	// Kills by name+zone; a zombie outside the crypts does not.
	for _, kill := range []struct {
		name string
		at   game.Location
		task string
	}{
		{"Lizardman", game.Location{X: 1310, Y: 10095, Z: 0}, "kill-a-lizardman"},
		{"Lizardman shaman", game.Location{X: 1310, Y: 10095, Z: 0},
			"kill-a-lizardman-shaman-in-the-lizardman-temple"},
		{"Zombie", game.Location{X: 1530, Y: 9945, Z: 0},
			"kill-a-zombie-in-the-shayzien-crypts"},
		{"Wyrm", game.Location{X: 1290, Y: 10200, Z: 0},
			"kill-a-wyrm-in-the-karuulm-slayer-dungeon"},
		{"Hydra", game.Location{X: 1290, Y: 10200, Z: 0},
			"kill-a-hydra-in-the-karuulm-slayer-dungeon"},
		{"Skotizo", game.Location{X: 1660, Y: 10050, Z: 0},
			"defeat-skotizo-in-the-catacombs-of-kourend"},
	} {
		s.kourendNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: namedNPC(kill.name, kill.at)})
		if !s.hasTask(p, "kourend", kill.task) {
			t.Fatalf("kill task %s not completed", kill.task)
		}
	}
	p4 := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	s.kourendNpcDeath(&plugins.NpcDeathEvent{Killer: p4,
		NPC: namedNPC("Zombie", game.Location{X: 3222, Y: 3218, Z: 0})})
	if s.hasTask(p4, "kourend", "kill-a-zombie-in-the-shayzien-crypts") {
		t.Fatal("zombie credited outside the Shayzien crypts")
	}
	// Farming Guild zone entry.
	s.kourendFarmingGuildEntered(&plugins.ZoneEvent{Player: p})
	if !s.hasTask(p, "kourend", "enter-the-farming-guild") {
		t.Fatal("farming guild task not completed")
	}
	// Fail-closed listeners complete when their event fires.
	s.kourendFairyRing(map[string]any{"player": p, "code": "CIR"})
	s.kourendHouseEntered(map[string]any{"player": p, "location": 8})
	s.kourendCraneRepaired(map[string]any{"player": p, "objectId": 27555})
	s.kourendIntelligenceDelivered(map[string]any{"player": p, "npcId": 6895, "count": 1})
	s.kourendArtefactDelivered(map[string]any{"player": p})
	s.kourendBookHandedIn(map[string]any{"player": p, "npcId": 7049})
	s.kourendFerriedArrived(map[string]any{"player": p, "route": "kourend-landsend"})
	s.kourendSpellbookSwitched(map[string]any{"player": p})
	for _, task := range []string{
		"travel-to-the-fairy-ring-south-of-mount-karuulm",
		"enter-your-player-owned-house-from-hosidius",
		"repair-a-piscarilius-crane",
		"deliver-some-intelligence-to-captain-ginea",
		"deliver-an-artefact-to-captain-khaled",
		"hand-in-a-book-at-the-arceuus-library",
		"take-a-boat-to-land-s-end",
		"switch-to-the-necromancy-spellbook-at-tyss",
	} {
		if !s.hasTask(p, "kourend", task) {
			t.Fatalf("listener for %s not wired", task)
		}
	}
	// Go's poh:entered tile payload does not credit (fail-closed),
	// and an unregistered player earns nothing.
	s.kourendHouseEntered(map[string]any{"player": p4,
		"location": game.Location{X: 1743, Y: 3517, Z: 0}})
	if s.hasTask(p4, "kourend", "enter-your-player-owned-house-from-hosidius") {
		t.Fatal("house entry credited from a tile payload")
	}
	unregistered, _ := testPlayer(game.Location{X: 1437, Y: 3840, Z: 0})
	s.kourendMined(map[string]any{"player": unregistered, "itemId": 13356})
	if s.hasTask(unregistered, "kourend", "mine-some-lovakite") {
		t.Fatal("unregistered player credited")
	}
}
