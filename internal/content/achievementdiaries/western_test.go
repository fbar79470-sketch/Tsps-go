package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestWesternTriggers(t *testing.T) {
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"copper longtail", game.Location{X: 2320, Y: 3590, Z: 0},
			func(s *state, p *game.Player) {
				s.westernHunted(map[string]any{"player": p, "npcId": 5552})
			}, "catch-a-copper-longtail"},
		{"spined larupia", game.Location{X: 2550, Y: 2895, Z: 0},
			func(s *state, p *game.Player) {
				s.westernHunted(map[string]any{"player": p, "npcId": 2908})
			}, "trap-a-spined-larupia"},
		{"dashing kebbit", game.Location{X: 2380, Y: 3580, Z: 0},
			func(s *state, p *game.Player) {
				s.westernHunted(map[string]any{"player": p, "npcId": 5533})
			}, "catch-a-dashing-kebbit"},
		{"novice pest control", game.Location{X: 2658, Y: 2663, Z: 0},
			func(s *state, p *game.Player) {
				s.westernPestControlWon(map[string]any{"player": p, "boat": "novice"})
			}, "complete-a-novice-game-of-pest-control"},
		{"intermediate pest control", game.Location{X: 2658, Y: 2663, Z: 0},
			func(s *state, p *game.Player) {
				s.westernPestControlWon(map[string]any{"player": p, "boat": "intermediate"})
			}, "complete-an-intermediate-game-of-pest-control"},
		{"veteran pest control", game.Location{X: 2658, Y: 2663, Z: 0},
			func(s *state, p *game.Player) {
				s.westernPestControlWon(map[string]any{"player": p, "boat": "veteran"})
			}, "complete-a-veteran-game-of-pest-control"},
		{"minigame teleport", game.Location{X: 2658, Y: 2663, Z: 0},
			func(s *state, p *game.Player) {
				s.westernMinigameTeleported(map[string]any{"player": p, "minigame": "Pest Control"})
			}, "teleport-to-pest-control-using-the-minigame-tele"},
		{"spirit tree", game.Location{X: 2542, Y: 3170, Z: 0},
			func(s *state, p *game.Player) {
				s.westernSpiritTree(map[string]any{"player": p, "tree": "Gnome Stronghold"})
			}, "travel-to-the-gnome-stronghold-by-spirit-tree"},
		{"glider feldip", game.Location{X: 2549, Y: 2972, Z: 0},
			func(s *state, p *game.Player) {
				s.westernGliderArrived(map[string]any{"player": p, "destination": 5})
			}, "travel-to-the-feldip-hills-by-gnome-glider"},
		{"iron piscatoris", game.Location{X: 2338, Y: 3640, Z: 0},
			func(s *state, p *game.Player) {
				s.westernMined(map[string]any{"player": p, "itemId": 440,
					"location": game.Location{X: 2338, Y: 3640, Z: 0}})
			}, "mine-some-iron-ore-near-piscatoris"},
		{"gold grand tree", game.Location{X: 2488, Y: 9908, Z: 0},
			func(s *state, p *game.Player) {
				s.westernMined(map[string]any{"player": p, "itemId": 444,
					"location": game.Location{X: 2488, Y: 9908, Z: 0}})
			}, "mine-some-gold-ore-underneath-the-grand-tree"},
		{"adamantite tirannwn", game.Location{X: 2278, Y: 3158, Z: 0},
			func(s *state, p *game.Player) {
				s.westernMined(map[string]any{"player": p, "itemId": 449,
					"location": game.Location{X: 2278, Y: 3158, Z: 0}})
			}, "mine-some-adamantite-ore-in-tirannwn"},
		{"bass ape atoll", game.Location{X: 2760, Y: 2740, Z: 0},
			func(s *state, p *game.Player) {
				s.westernFished(map[string]any{"player": p, "itemId": 363})
			}, "fish-some-bass-on-ape-atoll"},
		{"chocolate bomb", game.Location{X: 2482, Y: 3479, Z: 1},
			func(s *state, p *game.Player) {
				s.westernProduced(map[string]any{"player": p, "itemId": 2185})
			}, "make-a-chocolate-bomb-at-the-grand-tree"},
		{"swamp toad", game.Location{X: 2415, Y: 3510, Z: 0},
			func(s *state, p *game.Player) {
				s.westernGroundItemTaken(map[string]any{"player": p, "itemId": 2150,
					"groundItem": &game.ItemOnGround{
						Position: game.Location{X: 2415, Y: 3510, Z: 0}}})
			}, "collect-a-swamp-toad-at-the-gnome-stronghold"},
		{"grand tree shortcut", game.Location{X: 2478, Y: 3430, Z: 0},
			func(s *state, p *game.Player) {
				s.westernObstacle(map[string]any{"player": p,
					"shortcut": "Rocks (Tree Gnome Stronghold, down)"})
			}, "take-the-agility-shortcut-from-the-grand-tree-to"},
		{"elven overpass", game.Location{X: 2333, Y: 3252, Z: 0},
			func(s *state, p *game.Player) {
				s.westernObstacle(map[string]any{"player": p,
					"shortcut": "Rocks (Tirannwn advanced)"})
			}, "use-the-elven-overpass-advanced-cliffside-shortc"},
		{"lletya palm", game.Location{X: 2346, Y: 3161, Z: 0},
			func(s *state, p *game.Player) {
				s.westernFarmingChecked(map[string]any{"player": p,
					"type": "FRUIT_TREE", "crop": "PALM",
					"patch": map[string]any{"x": 2346, "y": 3161, "z": 0}})
			}, "check-the-health-of-your-palm-tree-in-lletya"},
		{"ape atoll teleport", game.Location{X: 2796, Y: 2798, Z: 0},
			func(s *state, p *game.Player) {
				s.westernTeleported(map[string]any{"player": p,
					"to": game.Location{X: 2796, Y: 2798, Z: 0}})
			}, "teleport-to-ape-atoll"},
		{"pickpocket gnome", game.Location{X: 2460, Y: 3480, Z: 0},
			func(s *state, p *game.Player) {
				s.westernThieved(map[string]any{"player": p,
					"method": "pickpocket", "target": "gnome"})
			}, "pickpocket-a-gnome"},
		{"pickpocket elf", game.Location{X: 2350, Y: 3170, Z: 0},
			func(s *state, p *game.Player) {
				s.westernThieved(map[string]any{"player": p,
					"method": "pickpocket", "target": "elf"})
			}, "pickpocket-an-elf"},
		{"isafdar painting", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.westernFurnitureBuilt(map[string]any{"player": p,
					"buildable": map[string]any{"key": "ISAFDAR_LANDSCAPE"}})
			}, "build-an-isafdar-painting-in-your-poh-quest-hall"},
		{"brimstail", game.Location{X: 2620, Y: 3450, Z: 0},
			func(s *state, p *game.Player) {
				s.westernBrimstailTeleported(map[string]any{"player": p})
			}, "have-brimstail-teleport-you-to-the-essence-mine"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			wireEmit(s)
			p := lumbridgePlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, "western", tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
}

func TestWesternStagesKillsAndSets(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	// Monkfish: catch then cook, both in Piscatoris.
	p := lumbridgePlayer(game.Location{X: 2330, Y: 3695, Z: 0})
	s.westernCooked(map[string]any{"player": p, "itemId": 7946})
	if s.hasTask(p, "western", "catch-and-cook-a-monkfish-in-piscatoris") {
		t.Fatal("monkfish task without catch")
	}
	s.westernFished(map[string]any{"player": p, "itemId": 7944})
	s.westernCooked(map[string]any{"player": p, "itemId": 7946})
	if !s.hasTask(p, "western", "catch-and-cook-a-monkfish-in-piscatoris") {
		t.Fatal("monkfish task not completed")
	}
	// Teak/mahogany chop then burn on Ape Atoll; another task
	// completing resets the staged pair.
	p2 := lumbridgePlayer(game.Location{X: 2760, Y: 2740, Z: 0})
	s.westernBurned(map[string]any{"player": p2, "itemId": 6333})
	if s.hasTask(p2, "western", "chop-and-burn-some-teak-logs-on-ape-atoll") {
		t.Fatal("teak task without chop")
	}
	s.westernChopped(map[string]any{"player": p2, "logId": 6333})
	s.westernTaskCompleted(map[string]any{"player": p2})
	s.westernBurned(map[string]any{"player": p2, "itemId": 6333})
	if s.hasTask(p2, "western", "chop-and-burn-some-teak-logs-on-ape-atoll") {
		t.Fatal("teak task after reset")
	}
	s.westernChopped(map[string]any{"player": p2, "logId": 6333})
	s.westernBurned(map[string]any{"player": p2, "itemId": 6333})
	s.westernChopped(map[string]any{"player": p2, "logId": 6332})
	s.westernBurned(map[string]any{"player": p2, "itemId": 6332})
	for _, task := range []string{
		"chop-and-burn-some-teak-logs-on-ape-atoll",
		"chop-and-burn-some-mahogany-logs-on-ape-atoll",
	} {
		if !s.hasTask(p2, "western", task) {
			t.Fatalf("task %s not completed", task)
		}
	}
	// Kills: thermonuclear + terrorbird scoped, elf needs the bow.
	p3 := lumbridgePlayer(game.Location{X: 2365, Y: 9450, Z: 0})
	s.westernNpcDeath(&plugins.NpcDeathEvent{Killer: p3,
		NPC: namedNPC("Thermonuclear smoke devil", game.Location{X: 2365, Y: 9450, Z: 0})})
	s.westernNpcDeath(&plugins.NpcDeathEvent{Killer: p3,
		NPC: namedNPC("Terrorbird", game.Location{X: 2375, Y: 3435, Z: 0})})
	s.westernNpcDeath(&plugins.NpcDeathEvent{Killer: p3,
		NPC: namedNPC("Elf Warrior", game.Location{X: 2350, Y: 3170, Z: 0})})
	if s.hasTask(p3, "western", "kill-an-elf-with-a-crystal-bow") {
		t.Fatal("elf task without crystal bow")
	}
	p3.SetItemDefinitions(&fakeItemNames{names: map[int]string{
		4212: "Crystal bow",
		8839: "Void melee helm", 8840: "Elite void knight top",
		8841: "Void knight robe", 8842: "Void knight gloves",
	}})
	p3.Equipment().Set(game.WeaponSlot, game.NewItem(4212, 1))
	s.westernNpcDeath(&plugins.NpcDeathEvent{Killer: p3,
		NPC: namedNPC("Elf Archer", game.Location{X: 2350, Y: 3170, Z: 0})})
	// Void set: three pieces fail, four complete.
	p3.Equipment().Set(game.HeadSlot, game.NewItem(8839, 1))
	p3.Equipment().Set(game.BodySlot, game.NewItem(8840, 1))
	p3.Equipment().Set(game.LegSlot, game.NewItem(8841, 1))
	s.westernEquipmentChanged(map[string]any{"player": p3})
	if s.hasTask(p3, "western", "equip-any-complete-void-set") {
		t.Fatal("void task with three pieces")
	}
	p3.Equipment().Set(game.HandsSlot, game.NewItem(8842, 1))
	s.westernEquipmentChanged(map[string]any{"player": p3})
	for _, task := range []string{
		"kill-the-thermonuclear-smoke-devil-col-800000-do",
		"kill-a-terrorbird-in-the-terrorbird-enclosure",
		"kill-an-elf-with-a-crystal-bow",
		"equip-any-complete-void-set",
	} {
		if !s.hasTask(p3, "western", task) {
			t.Fatalf("task %s not completed", task)
		}
	}
	// Prissy Scilla protecting the magic tree.
	s.westernFarmingProtected(map[string]any{"player": p3, "crop": "MAGIC",
		"npc":   namedNPC("Prissy Scilla", game.Location{X: 2435, Y: 3414, Z: 0}),
		"patch": map[string]any{"x": 2435, "y": 3414, "z": 0}})
	if !s.hasTask(p3, "western", "have-prissy-scilla-protect-your-magic-tree") {
		t.Fatal("prissy scilla task not completed")
	}
}

func TestWesternFailClosedListeners(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 2549, Y: 2972, Z: 0})
	// Listeners complete when their event fires; only the
	// producers are missing in Go.
	s.westernEagleArrived(map[string]any{"player": p, "to": []int{2520, 9325, 0}})
	s.westernGnomeRestaurantDelivered(map[string]any{"player": p})
	s.westernCrystalSawMade(map[string]any{"player": p})
	s.westernBossKilled(map[string]any{"player": p, "monster": "Zulrah"})
	s.westernChompyHatClaimed(map[string]any{"player": p, "kills": 124})
	for _, task := range []string{
		"travel-from-eagles-peak-to-the-feldip-hills-by-e",
		"complete-a-delivery-for-the-gnome-restaurant",
		"turn-your-small-crystal-seed-into-a-crystal-saw",
		"kill-zulrah",
		"claim-any-chompy-bird-hat-from-rantz",
	} {
		if !s.hasTask(p, "western", task) {
			t.Fatalf("listener for %s not wired", task)
		}
	}
	if s.hasTask(p, "western", "claim-a-chompy-bird-hat-from-rantz-after-registe") {
		t.Fatal("125-kill hat task at 124 kills")
	}
	s.westernChompyHatClaimed(map[string]any{"player": p, "kills": 1000})
	for _, task := range []string{
		"claim-a-chompy-bird-hat-from-rantz-after-registe",
		"claim-a-chompy-bird-hat-from-rantz-after-registe-2",
		"claim-a-chompy-bird-hat-from-rantz-after-registe-3",
	} {
		if !s.hasTask(p, "western", task) {
			t.Fatalf("listener for %s not wired", task)
		}
	}
	// Wrong place / wrong payload stays fail-closed.
	p2 := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	s.westernHunted(map[string]any{"player": p2, "npcId": 5552})
	s.westernMined(map[string]any{"player": p2, "itemId": 440})
	s.westernGliderArrived(map[string]any{"player": p2, "destination": 1})
	s.westernTeleported(map[string]any{"player": p2})
	s.westernThieved(map[string]any{"player": p2, "method": "stall", "target": "gnome"})
	for _, task := range []string{
		"catch-a-copper-longtail",
		"mine-some-iron-ore-near-piscatoris",
		"travel-to-the-feldip-hills-by-gnome-glider",
		"teleport-to-ape-atoll",
		"pickpocket-a-gnome",
	} {
		if s.hasTask(p2, "western", task) {
			t.Fatalf("task %s completed fail-open", task)
		}
	}
}
