package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeDiarySpell struct {
	game.CombatSpell
	id int
}

func (f *fakeDiarySpell) SpellID() int { return f.id }

func accurateSpellHit(attacker, target *game.Player, spellID int) *game.PendingHit {
	attacker.GetCombat() // bind identity so AsPlayer resolves
	target.GetCombat()
	damage := 1
	hit := game.NewPendingHitConfig(&attacker.Mobile, &target.Mobile, nil,
		game.PendingHitConfig{StatusDamage: true, Damage: &damage})
	hit.SetSpell(&fakeDiarySpell{id: spellID})
	return hit
}

func TestDesertTriggers(t *testing.T) {
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"golden warbler", game.Location{X: 3300, Y: 2900, Z: 0},
			func(s *state, p *game.Player) {
				s.desertHunter(map[string]any{"player": p, "npcId": 5551})
			}, "catch-a-golden-warbler"},
		{"orange salamander", game.Location{X: 3300, Y: 2900, Z: 0},
			func(s *state, p *game.Player) {
				s.desertHunter(map[string]any{"player": p, "npcId": 2903})
			}, "catch-an-orange-salamander"},
		{"granite", game.Location{X: 3175, Y: 2900, Z: 0},
			func(s *state, p *game.Player) {
				s.desertMined(map[string]any{"player": p, "itemId": 6979})
			}, "mine-some-granite"},
		{"teak near uzer", game.Location{X: 3510, Y: 3070, Z: 0},
			func(s *state, p *game.Player) {
				s.desertChopped(map[string]any{"player": p, "logId": 6333})
			}, "chop-some-teak-logs-near-uzer"},
		{"yew balcony", game.Location{X: 3442, Y: 2910, Z: 1},
			func(s *state, p *game.Player) {
				s.desertBurned(map[string]any{"player": p, "itemId": 1515})
			}, "burn-some-yew-logs-on-the-nardah-mayor-s-balcony"},
		{"mithril platebody nardah", game.Location{X: 3425, Y: 2905, Z: 0},
			func(s *state, p *game.Player) {
				s.desertSmithed(map[string]any{"player": p, "itemId": 1121})
			}, "create-a-mithril-platebody-in-nardah"},
		{"wild pie", game.Location{X: 3425, Y: 2905, Z: 0},
			func(s *state, p *game.Player) {
				s.desertCooked(map[string]any{"player": p, "itemId": 7208, "objectId": 10377})
			}, "bake-a-wild-pie-at-the-nardah-clay-oven"},
		{"combat potion", game.Location{X: 3300, Y: 2900, Z: 0},
			func(s *state, p *game.Player) {
				s.desertMixed(map[string]any{"player": p, "itemId": 9741})
			}, "create-a-combat-potion-in-the-desert"},
		{"sophanem altar", game.Location{X: 3281, Y: 2774, Z: 0},
			func(s *state, p *game.Player) {
				s.desertSophanemPrayer(map[string]any{"player": p, "restored": 85,
					"location": game.Location{X: 3281, Y: 2774, Z: 0}})
			}, "restore-at-least-85-prayer-points-when-praying-a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			wireEmit(s)
			p := lumbridgePlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, "desert", tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
}

func TestDesertCountersAndStages(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	// Clay: five at the Uzer mine.
	p := lumbridgePlayer(game.Location{X: 3410, Y: 3160, Z: 0})
	for i := 0; i < 4; i++ {
		s.desertMined(map[string]any{"player": p, "itemId": 434})
	}
	if s.hasTask(p, "desert", "mine-5-clay-in-the-north-eastern-desert") {
		t.Fatal("clay task at four")
	}
	s.desertMined(map[string]any{"player": p, "itemId": 1761})
	if !s.hasTask(p, "desert", "mine-5-clay-in-the-north-eastern-desert") {
		t.Fatal("clay task not completed at five")
	}
	// Potato cactus: five from the Kalphite Lair floor.
	p2 := lumbridgePlayer(game.Location{X: 3180, Y: 9450, Z: 0})
	s.desertGroundItemTaken(map[string]any{"player": p2, "itemId": 3138, "amount": 5,
		"groundItem": &game.ItemOnGround{Position: game.Location{X: 3180, Y: 9450, Z: 0}}})
	if !s.hasTask(p2, "desert", "collect-5-potato-cactus-from-the-kalphite-hive") {
		t.Fatal("potato cactus task not completed")
	}
	// Menaphite thug: knockout first, then pickpocket.
	p3 := lumbridgePlayer(game.Location{X: 3355, Y: 2985, Z: 0})
	s.desertThieved(map[string]any{"player": p3, "method": "pickpocket",
		"target": "Menaphite Thug"})
	if s.hasTask(p3, "desert", "knock-out-and-pickpocket-a-menaphite-thug") {
		t.Fatal("thug task without knockout")
	}
	s.desertKnockedOut(map[string]any{"player": p3, "npcId": 3549})
	s.desertThieved(map[string]any{"player": p3, "method": "pickpocket",
		"target": "Menaphite Thug"})
	if !s.hasTask(p3, "desert", "knock-out-and-pickpocket-a-menaphite-thug") {
		t.Fatal("thug task not completed after knockout+pickpocket")
	}
	// Humidify: waterskin vessel in the heat, same cycle.
	p4 := lumbridgePlayer(game.Location{X: 3300, Y: 2900, Z: 0})
	p4.Inventory().Adds(1831, 1)
	s.desertWaterContainers(map[string]any{"player": p4,
		"containers": map[int]int{1831: 1823}})
	s.desertHumidified(map[string]any{"player": p4})
	if !s.hasTask(p4, "desert", "refill-your-waterskins-in-the-desert-using-lunar") {
		t.Fatal("humidify task not completed")
	}
	// In a town (Nardah) the heat check fails.
	p5 := lumbridgePlayer(game.Location{X: 3425, Y: 2905, Z: 0})
	p5.Inventory().Adds(1831, 1)
	s.desertWaterContainers(map[string]any{"player": p5,
		"containers": map[int]int{1831: 1823}})
	s.desertHumidified(map[string]any{"player": p5})
	if s.hasTask(p5, "desert", "refill-your-waterskins-in-the-desert-using-lunar") {
		t.Fatal("humidify task completed in a town")
	}
}

func TestDesertKillsAndIceBarrage(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 3300, Y: 2900, Z: 0})
	for _, kill := range []struct {
		name string
		at   game.Location
		task string
	}{
		{"Vulture", game.Location{X: 3300, Y: 2900, Z: 0}, "kill-a-vulture"},
		{"Desert lizard", game.Location{X: 3400, Y: 3030, Z: 0}, "slay-a-desert-lizard"},
		{"Kalphite Queen", game.Location{X: 3500, Y: 9490, Z: 0}, "kill-the-kalphite-queen"},
	} {
		s.desertNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: namedNPC(kill.name, kill.at)})
		if !s.hasTask(p, "desert", kill.task) {
			t.Fatalf("kill task %s not completed", kill.task)
		}
	}
	// Dust devil needs the slayer helmet (name check: no item
	// definitions in tests, so it stays fail-closed here).
	s.desertNpcDeath(&plugins.NpcDeathEvent{Killer: p,
		NPC: namedNPC("Dust devil", game.Location{X: 3200, Y: 9370, Z: 0})})
	if s.hasTask(p, "desert", "slay-a-dust-devil-in-the-desert-cave-with-a-slay") {
		t.Fatal("dust devil task without slayer helmet")
	}
	// Ice Barrage against a foe, both in the heat.
	foe := lumbridgePlayer(game.Location{X: 3305, Y: 2900, Z: 0})
	s.desertHitResolved(&plugins.CombatHitResolvedEvent{
		Attacker: &p.Mobile, Target: &foe.Mobile,
		Hit: accurateSpellHit(p, foe, 12891)})
	if !s.hasTask(p, "desert", "cast-ice-barrage-against-a-foe-in-the-desert") {
		t.Fatal("ice barrage task not completed")
	}
	// Pyramid Plunder listeners complete when their event
	// fires; only the producers are missing.
	s.desertArtefactsSold(map[string]any{"player": p})
	s.desertSarcophagusOpened(map[string]any{"player": p, "room": 1})
	s.desertChestSearched(map[string]any{"player": p, "room": 8})
	for _, task := range []string{
		"sell-some-artefacts-to-simon-templeton",
		"open-the-sarcophagus-in-the-first-room-of-pyrami",
		"steal-from-the-grand-gold-chest-in-the-final-roo",
	} {
		if !s.hasTask(p, "desert", task) {
			t.Fatalf("listener for %s not wired", task)
		}
	}
}
