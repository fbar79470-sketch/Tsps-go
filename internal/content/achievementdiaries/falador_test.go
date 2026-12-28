package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// namedNPCDef is an NPC definition carrying only a name (the
// diary kill/pickpocket checks read nothing else).
type namedNPCDef struct {
	game.NPCDefinition
	name string
}

func (d *namedNPCDef) Name() string { return d.name }

func namedNPC(name string, at game.Location) *game.NPC {
	npc := game.NewNPC(1, at)
	npc.SetDefinition(&namedNPCDef{name: name})
	return npc
}

func TestFaladorTriggers(t *testing.T) {
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"sarah shop", game.Location{X: 3026, Y: 3372, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorShopOpened(map[string]any{"player": p, "shopId": 1309})
			}, "browse-sarah-s-farm-shop"},
		{"mind tiara", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorTiaraBound(map[string]any{"player": p, "tiaraId": 5529})
			}, "make-a-mind-tiara"},
		{"entrana", game.Location{X: 3048, Y: 3234, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorEntranaBoarded(map[string]any{"player": p})
			}, "take-the-boat-to-entrana"},
		{"blurite limbs", game.Location{X: 2950, Y: 3451, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorSmithingSuccess(map[string]any{"player": p, "itemId": 9422})
			}, "smith-some-blurite-limbs-on-doric-s-anvil"},
		{"telegrab wine", game.Location{X: 2930, Y: 3510, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorTelegrab(map[string]any{"player": p, "itemId": 245,
					"position": game.Location{X: 2930, Y: 3515, Z: 0}})
			}, "telegrab-some-wine-of-zamorak-at-the-chaos-templ"},
		{"gold ore", game.Location{X: 2935, Y: 3285, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorMiningSuccess(map[string]any{"player": p, "itemId": 444})
			}, "mine-some-gold-ore-at-the-crafting-guild"},
		{"fruit basket", game.Location{X: 3039, Y: 3287, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorProduced(map[string]any{"player": p, "kind": "weaving",
					"itemId": 5376})
			}, "craft-a-fruit-basket-on-the-falador-farm-loom"},
		{"falador teleport", game.Location{X: 2965, Y: 3378, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorTeleported(map[string]any{"player": p, "name": "Falador Teleport"})
			}, "teleport-to-falador"},
		{"mind runes 140", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorRunesCrafted(map[string]any{"player": p, "runeId": 558,
					"rolls": 28, "amountPerEssence": 5})
			}, "craft-140-mind-runes-simultaneously-from-essence"},
		{"air runes 252", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorRunesCrafted(map[string]any{"player": p, "runeId": 556,
					"rolls": 28, "amountPerEssence": 9})
			}, "craft-252-air-runes-simultaneously-from-essence"},
		{"saradomin brew", game.Location{X: 3013, Y: 3355, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorHerbloreMade(map[string]any{"player": p, "itemId": 6685})
			}, "mix-a-saradomin-brew-in-falador-east-bank"},
		{"western wall", game.Location{X: 2935, Y: 3355, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorAgility(map[string]any{"player": p, "objectId": 24222})
			}, "climb-over-the-western-falador-wall"},
		{"crevice", game.Location{X: 3031, Y: 9806, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorAgility(map[string]any{"player": p, "objectId": 16543})
			}, "squeeze-through-the-crevice-in-the-dwarven-mines"},
		{"strange floor", game.Location{X: 2890, Y: 9790, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorAgility(map[string]any{"player": p, "objectId": 16510})
			}, "jump-over-the-strange-floor-in-taverley-dungeon"},
		{"cape emote", game.Location{X: 2970, Y: 3340, Z: 3},
			func(s *state, p *game.Player) {
				s.faladorEmote(map[string]any{"player": p, "slot": 43})
			}, "perform-a-skillcape-or-quest-cape-emote-at-the-t"},
		{"scarecrow", game.Location{X: 3054, Y: 3307, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorScarecrow(map[string]any{"player": p,
					"patch": map[string]any{"x": 3054, "y": 3307, "z": 0}})
			}, "place-a-scarecrow-in-the-falador-farming-patch"},
		{"magic roots", game.Location{X: 3003, Y: 3372, Z: 0},
			func(s *state, p *game.Player) {
				s.faladorRoots(map[string]any{"player": p, "crop": "MAGIC",
					"amount": 3,
					"patch":  map[string]any{"x": 3003, "y": 3372, "z": 0}})
			}, "find-at-least-3-magic-roots-at-once-when-digging"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			wireEmit(s)
			p := lumbridgePlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, "falador", tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
}

func TestFaladorKillsAndGuard(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 2985, Y: 3370, Z: 0})
	kills := []struct {
		name string
		at   game.Location
		task string
	}{
		{"Duck", game.Location{X: 2985, Y: 3370, Z: 0}, "kill-a-duck-in-falador-park"},
		{"Mogre", game.Location{X: 2975, Y: 3095, Z: 0}, "kill-a-mogre-at-mudskipper-point"},
		{"Skeletal Wyvern", game.Location{X: 3050, Y: 9565, Z: 0},
			"kill-a-skeletal-wyvern-in-the-asgarnia-ice-dunge"},
		{"Blue dragon", game.Location{X: 2925, Y: 9800, Z: 0},
			"kill-the-blue-dragon-under-the-heroes-guild"},
		{"Giant Mole", game.Location{X: 1755, Y: 5200, Z: 0},
			"kill-the-giant-mole-beneath-falador-park"},
	}
	for _, kill := range kills {
		s.faladorNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NPC: namedNPC(kill.name, kill.at)})
		if !s.hasTask(p, "falador", kill.task) {
			t.Fatalf("kill task %s not completed", kill.task)
		}
	}
	// A duck outside the park does not count for a fresh player.
	p2 := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	s.faladorNpcDeath(&plugins.NpcDeathEvent{
		Killer: p2, NPC: namedNPC("Duck", game.Location{X: 3222, Y: 3218, Z: 0})})
	if s.hasTask(p2, "falador", "kill-a-duck-in-falador-park") {
		t.Fatal("duck completed outside Falador park")
	}
	// Pickpocket a Falador guard.
	s.faladorThieved(map[string]any{"player": p, "kind": "pickpocket",
		"succeeded": true, "npc": namedNPC("Guard", game.Location{X: 2965, Y: 3378, Z: 0})})
	if !s.hasTask(p, "falador", "pickpocket-a-falador-guard") {
		t.Fatal("guard pickpocket task not completed")
	}
}

func TestFaladorStages(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	// Willow: chop then burn in Taverley.
	p := lumbridgePlayer(game.Location{X: 2900, Y: 3430, Z: 0})
	s.faladorBurned(map[string]any{"player": p, "itemId": 1519})
	if s.hasTask(p, "falador", "chop-and-burn-some-willow-logs-in-taverley") {
		t.Fatal("willow task without chop")
	}
	s.faladorWoodcut(map[string]any{"player": p, "logId": 1519})
	s.faladorBurned(map[string]any{"player": p, "itemId": 1519})
	if !s.hasTask(p, "falador", "chop-and-burn-some-willow-logs-in-taverley") {
		t.Fatal("willow task not completed after chop+burn")
	}
	// North wall: grapple up, then jump off.
	p2 := lumbridgePlayer(game.Location{X: 3033, Y: 3390, Z: 0})
	s.faladorAgility(map[string]any{"player": p2, "objectId": 17048,
		"location": game.Location{X: 3033, Y: 3390, Z: 1}})
	if s.hasTask(p2, "falador", "grapple-up-and-then-jump-off-the-north-falador-w") {
		t.Fatal("grapple task without grappling up")
	}
	s.faladorAgility(map[string]any{"player": p2, "objectId": 17047,
		"method": "grapple", "location": game.Location{X: 3033, Y: 3390, Z: 0}})
	s.faladorAgility(map[string]any{"player": p2, "objectId": 17048,
		"location": game.Location{X: 3033, Y: 3390, Z: 1}})
	if !s.hasTask(p2, "falador", "grapple-up-and-then-jump-off-the-north-falador-w") {
		t.Fatal("grapple task not completed")
	}
	// Altar prayer needs the full set.
	p3 := lumbridgePlayer(game.Location{X: 2925, Y: 3483, Z: 0})
	s.faladorAltarPrayed(map[string]any{"player": p3, "objectId": 410,
		"location": game.Location{X: 2925, Y: 3483, Z: 0}})
	if s.hasTask(p3, "falador", "pray-at-the-altar-of-guthix-in-taverley-whilst-w") {
		t.Fatal("guthix altar task without initiate set")
	}
	p3.Equipment().Set(game.HeadSlot, game.NewItem(5574, 1))
	p3.Equipment().Set(game.BodySlot, game.NewItem(5575, 1))
	p3.Equipment().Set(game.LegSlot, game.NewItem(5576, 1))
	s.faladorAltarPrayed(map[string]any{"player": p3, "objectId": 410,
		"location": game.Location{X: 2925, Y: 3483, Z: 0}})
	if !s.hasTask(p3, "falador", "pray-at-the-altar-of-guthix-in-taverley-whilst-w") {
		t.Fatal("guthix altar task not completed in initiate set")
	}
	p3.Equipment().Set(game.HeadSlot, game.NewItem(9672, 1))
	p3.Equipment().Set(game.BodySlot, game.NewItem(9674, 1))
	p3.Equipment().Set(game.LegSlot, game.NewItem(9678, 1))
	s.faladorAltarPrayed(map[string]any{"player": p3, "objectId": 409,
		"location": game.Location{X: 2995, Y: 3177, Z: 0}})
	if !s.hasTask(p3, "falador", "recharge-your-prayer-in-the-port-sarim-church-wh") {
		t.Fatal("port sarim prayer task not completed in proselyte set")
	}
	// Dwarven helmet in the mines; zone enters.
	p4 := lumbridgePlayer(game.Location{X: 3035, Y: 9800, Z: 0})
	p4.Equipment().Set(game.HeadSlot, game.NewItem(11200, 1))
	s.faladorEquipmentChanged(map[string]any{"player": p4})
	if !s.hasTask(p4, "falador", "equip-a-dwarven-helmet-within-the-dwarven-mines") {
		t.Fatal("dwarven helmet task not completed")
	}
	s.faladorWarriorsGuildEntered(&plugins.ZoneEvent{Player: p4})
	s.faladorRatPitsEntered(&plugins.ZoneEvent{Player: p4})
	if !s.hasTask(p4, "falador", "enter-the-warriors-guild") ||
		!s.hasTask(p4, "falador", "visit-the-port-sarim-rat-pits") {
		t.Fatal("zone-enter tasks not completed")
	}
	s.faladorMiningGuildEntered(&plugins.ZoneEvent{Player: p4})
	if s.hasTask(p4, "falador", "enter-the-mining-guild-wearing-a-prospector-helm") {
		t.Fatal("mining guild task without prospector helmet")
	}
	p4.Equipment().Set(game.HeadSlot, game.NewItem(12013, 1))
	s.faladorMiningGuildEntered(&plugins.ZoneEvent{Player: p4})
	if !s.hasTask(p4, "falador", "enter-the-mining-guild-wearing-a-prospector-helm") {
		t.Fatal("mining guild task not completed with prospector helmet")
	}
}

func TestFaladorSecurityBookAndWhite2h(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 2990, Y: 3375, Z: 0})
	// Condition: no book yet.
	cond := &plugins.NpcDialogueConditionEvent{
		Text: "If the player does not already have a security book:"}
	cond.Player = p
	cond.NpcID = 5442
	if answer := s.faladorDialogueCondition(cond); answer == nil || !*answer {
		t.Fatal("security book condition should answer true without a book")
	}
	s.faladorDialogueAction(map[string]any{"player": p, "npcId": 5442,
		"action": "receive", "text": "Here is your security book."})
	if !s.hasTask(p, "falador", "claim-a-security-book-from-the-security-guard-at") {
		t.Fatal("security book task not completed")
	}
	if !p.Inventory().Contains(9003) {
		t.Fatal("security book not given")
	}
	// White 2h: quest:is-complete unanswered = fail-closed;
	// answered true completes.
	s.faladorShopPurchase(map[string]any{"player": p, "shopId": 1376,
		"itemId": 6609, "originalStock": true})
	if s.hasTask(p, "falador", "purchase-a-white-2h-sword-from-sir-vyvin") {
		t.Fatal("white 2h task without Wanted! answer")
	}
	s.emitHook = func(name string, payload any) {
		if name == "quest:is-complete" {
			setPayloadField(payload, "complete", true)
		}
		if name == "diary:task" {
			s.onDiaryTask(payload)
		}
	}
	s.faladorShopPurchase(map[string]any{"player": p, "shopId": 1376,
		"itemId": 6609, "originalStock": true})
	if !s.hasTask(p, "falador", "purchase-a-white-2h-sword-from-sir-vyvin") {
		t.Fatal("white 2h task not completed with Wanted! complete")
	}
}

func TestFaladorFailClosed(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	// Gold outside the Crafting Guild, brew outside east bank.
	s.faladorMiningSuccess(map[string]any{"player": p, "itemId": 444})
	s.faladorHerbloreMade(map[string]any{"player": p, "itemId": 6685})
	if s.hasTask(p, "falador", "mine-some-gold-ore-at-the-crafting-guild") ||
		s.hasTask(p, "falador", "mix-a-saradomin-brew-in-falador-east-bank") {
		t.Fatal("task completed outside its area")
	}
	// The Remainder listeners complete when their event fires;
	// only the producers are missing.
	s.faladorCrestIdentified(map[string]any{"player": p})
	s.faladorCrestChanged(map[string]any{"player": p, "crest": "Saradomin",
		"previous": "Zamorak"})
	s.faladorWallSafe(map[string]any{"player": p})
	for _, task := range []string{
		"find-out-what-your-family-crest-is-from-sir-reni",
		"change-your-family-crest-to-the-saradomin-symbol",
		"crack-a-wall-safe-within-rogues-den",
	} {
		if !s.hasTask(p, "falador", task) {
			t.Fatalf("listener for %s not wired", task)
		}
	}
}
