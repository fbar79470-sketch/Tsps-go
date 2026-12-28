package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// lumbridgePlayer is a registered, alive player at a tile.
func lumbridgePlayer(at game.Location) *game.Player {
	p, _ := testPlayer(at)
	p.SetRegistered(true)
	return p
}

// wireEmit makes s.emit answer diary:task itself (no hub in
// unit tests): completeLumbridge emits, the answerer completes.
func wireEmit(s *state) {
	s.api = nil
	orig := s.emit
	_ = orig
	// state.emit drops without api; route through a fake by
	// completing directly in the handlers' emit path.
	s.emitHook = func(name string, payload any) {
		if name == "diary:task" {
			s.onDiaryTask(payload)
		}
	}
}

func TestLumbridgeTriggers(t *testing.T) {
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"anchovies", game.Location{X: 3260, Y: 3140, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeFished(map[string]any{"player": p, "itemId": 321})
			}, "catch-some-anchovies-in-al-kharid"},
		{"salmon", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeFished(map[string]any{"player": p, "itemId": 331})
			}, "catch-some-salmon-in-lumbridge"},
		{"iron", game.Location{X: 3300, Y: 3300, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeMined(map[string]any{"player": p, "itemId": 440})
			}, "mine-some-iron-ore-at-the-al-kharid-mine"},
		{"bread", game.Location{X: 3210, Y: 3215, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeCooked(map[string]any{"player": p, "itemId": 2309, "objectId": 114,
					"objectLocation": game.Location{X: 3210, Y: 3215, Z: 0}})
			}, "bake-some-bread-on-the-lumbridge-kitchen-range"},
		{"willow", game.Location{X: 3085, Y: 3235, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeWoodcut(map[string]any{"player": p, "logId": 1519})
			}, "chop-some-willow-logs-in-draynor-village"},
		{"magic logs", game.Location{X: 3360, Y: 3310, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeWoodcut(map[string]any{"player": p, "logId": 1513})
			}, "chop-some-magic-logs-at-the-mage-training-arena"},
		{"coif", game.Location{X: 3250, Y: 3260, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeProduced(map[string]any{"player": p, "itemId": 1169, "skill": game.SkillCrafting})
			}, "craft-a-coif-in-the-lumbridge-cow-pen"},
		{"chaeldar", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeSlayerAssigned(map[string]any{"player": p, "master": 4})
			}, "get-a-slayer-task-from-chaeldar"},
		{"impling", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeImpling(map[string]any{"player": p, "npcId": 1640, "puro": true})
			}, "catch-an-essence-or-eclectic-impling-in-puro-pur"},
		{"teleport", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeTeleport(map[string]any{"player": p, "name": "Lumbridge Teleport"})
			}, "cast-the-teleport-to-lumbridge-spell"},
		{"belladonna", game.Location{X: 3086, Y: 3354, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeHarvested(map[string]any{"player": p, "crop": "BELLADONNA",
					"patch": map[string]any{"type": "BELLADONNA", "id": 7572, "x": 3086, "y": 3354, "z": 0}})
			}, "pick-some-belladonna-from-the-farming-patch-at-d"},
		{"grapple", game.Location{X: 3252, Y: 3179, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeAgility(map[string]any{"player": p, "objectId": 17068,
					"location": game.Location{X: 3252, Y: 3179, Z: 0},
					"shortcut": "Broken Raft", "method": "grapple"})
			}, "grapple-across-the-river-lum"},
		{"jutting wall", game.Location{X: 2400, Y: 4403, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeAgility(map[string]any{"player": p, "objectId": 17002,
					"location": game.Location{X: 2400, Y: 4403, Z: 0},
					"shortcut": "Jutting wall (Zanaris, medium)"})
			}, "squeeze-past-the-jutting-wall-on-your-way-to-the"},
		{"mining helmet", game.Location{X: 3200, Y: 9600, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeFiremade(map[string]any{"player": p, "itemId": 5014, "activity": "mining-helmet"})
			}, "light-your-mining-helmet-in-the-lumbridge-castle"},
		{"adamant platebody", game.Location{X: 3100, Y: 9700, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeSmithed(map[string]any{"player": p, "itemId": 1123})
			}, "smith-an-adamant-platebody-down-draynor-sewer"},
		{"peaches", game.Location{X: 3290, Y: 3175, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeSpellEffect(map[string]any{"player": p, "spellName": "Bones to peaches"})
			}, "cast-bones-to-peaches-in-al-kharid-palace"},
		{"water runes", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeRunecrafted(map[string]any{"player": p, "runeId": 555, "rolls": 1,
					"amountPerEssence": 1, "runeAmount": 1, "essenceIds": []int{1436}})
			}, "craft-some-water-runes-from-essence"},
		{"cosmic 56", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.lumbridgeRunecrafted(map[string]any{"player": p, "runeId": 564, "rolls": 28,
					"amountPerEssence": 2, "runeAmount": 56, "essenceIds": []int{7936}})
			}, "craft-56-cosmic-runes-simultaneously-from-essenc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			wireEmit(s)
			p := lumbridgePlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, "lumbridge", tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
}

func TestLumbridgeOakAndAmuletStages(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	// Burn before chop: nothing.
	s.lumbridgeFiremade(map[string]any{"player": p, "itemId": 1521})
	if s.hasTask(p, "lumbridge", "chop-and-burn-some-oak-logs-in-lumbridge") {
		t.Fatal("oak task without chop")
	}
	s.lumbridgeWoodcut(map[string]any{"player": p, "logId": 1521})
	s.lumbridgeFiremade(map[string]any{"player": p, "itemId": 1521})
	if !s.hasTask(p, "lumbridge", "chop-and-burn-some-oak-logs-in-lumbridge") {
		t.Fatal("oak task not completed after chop+burn")
	}
	// Amulet: craft (u), string, enchant.
	s.lumbridgeProduced(map[string]any{"player": p, "itemId": 1681, "skill": game.SkillCrafting})
	s.lumbridgeProduced(map[string]any{"player": p, "itemId": 1700, "skill": game.SkillCrafting, "kind": "string"})
	s.lumbridgeEnchanted(map[string]any{"player": p, "itemId": 1700, "productId": 1731, "spellName": "Lvl-4 Enchant"})
	if !s.hasTask(p, "lumbridge", "craft-string-and-enchant-an-amulet-of-power-in-l") {
		t.Fatal("amulet task not completed")
	}
}

func TestLumbridgeFailClosed(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	// Lava at the real altar id but outside its map: no task;
	// at the altar (2584,4837) it completes.
	s.lumbridgeRunecrafted(map[string]any{"player": p, "runeId": 4699, "rolls": 1,
		"amountPerEssence": 1, "runeAmount": 1, "objectId": 34764, "essenceIds": []int{7936}})
	if s.hasTask(p, "lumbridge", "craft-some-lava-runes-at-the-fire-altar-in-al-kh") {
		t.Fatal("lava task completed outside the fire altar map")
	}
	altar := lumbridgePlayer(game.Location{X: 2584, Y: 4837, Z: 0})
	s.lumbridgeRunecrafted(map[string]any{"player": altar, "runeId": 4699, "rolls": 1,
		"amountPerEssence": 1, "runeAmount": 1, "objectId": 34764, "essenceIds": []int{7936}})
	if !s.hasTask(altar, "lumbridge", "craft-some-lava-runes-at-the-fire-altar-in-al-kh") {
		t.Fatal("lava task not completed at the fire altar")
	}
	// Wrong area: anchovies in Lumbridge.
	s.lumbridgeFished(map[string]any{"player": p, "itemId": 321})
	if s.hasTask(p, "lumbridge", "catch-some-anchovies-in-al-kharid") {
		t.Fatal("anchovies completed outside Al Kharid")
	}
	// Barrows gloves purchase wired but chest has no opener:
	// the listener itself completes when the event fires.
	p2 := lumbridgePlayer(game.Location{X: 3200, Y: 9600, Z: 0})
	s.lumbridgePurchased(map[string]any{"player": p2, "itemId": 7462, "shopName": "Culinaromancer's Chest"})
	if !s.hasTask(p2, "lumbridge", "purchase-some-barrows-gloves-from-the-lumbridge") {
		t.Fatal("barrows gloves listener not wired")
	}
}

func TestActionsKilledAndArrived(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 3149, Y: 9652, Z: 0})
	s.actionsArrived(map[string]any{"player": p, "objectId": 5492,
		"location": game.Location{X: 3166, Y: 3252, Z: 0}})
	if !s.hasTask(p, "lumbridge", "enter-the-h-a-m-hideout") {
		t.Fatal("H.A.M. task not completed")
	}
	// Cave bug by id in the swamp caves.
	npc := game.NewNPC(481, game.Location{X: 3200, Y: 9550, Z: 0})
	s.actionsKilled(&plugins.NpcDeathEvent{Killer: p, NPC: npc, NpcID: 481})
	if !s.hasTask(p, "lumbridge", "slay-a-cave-bug-beneath-lumbridge-swamp") {
		t.Fatal("cave bug task not completed")
	}
}
