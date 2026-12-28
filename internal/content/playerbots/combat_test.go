package playerbots

import (
	"testing"

	"osrs-go-server/internal/game"
)

// fakeResolver maps every key to a distinct id.
func fakeResolver() func(string) int {
	ids := map[string]int{}
	next := 1000
	return func(key string) int {
		if id, ok := ids[key]; ok {
			return id
		}
		next++
		ids[key] = next
		return next
	}
}

func combatTestState() *state {
	seq := 0.0
	return &state{
		rand:   func() float64 { seq += 0.37; return seq - float64(int(seq)) },
		itemID: fakeResolver(),
		claims: map[string]*bot{},
	}
}

func TestGearTiersAndStages(t *testing.T) {
	if len(meleeGearTiers) != 7 || len(rangedGearTiers) != 6 || len(magicGearTiers) != 4 {
		t.Fatalf("tiers %d/%d/%d", len(meleeGearTiers), len(rangedGearTiers), len(magicGearTiers))
	}
	if tier := gearTierFor(meleeGearTiers, 45); tier == nil || tier.MinLevel != 40 {
		t.Fatalf("melee45 = %+v", tier)
	}
	if tier := gearTierFor(magicGearTiers, 1); tier == nil || len(tier.Spells) != 4 {
		t.Fatalf("magic1 = %+v", tier)
	}
	if stageFor(1).ID != "beginner" || stageFor(25).NpcMax != 27 || stageFor(99).ID != "expert" {
		t.Fatalf("stages wrong")
	}
}

func TestAssignTrainGearsAndFeeds(t *testing.T) {
	s := combatTestState()
	p := game.NewPlayer("Trainer", game.Location{X: 3222, Y: 3218})
	p.IsBot = true
	b := &bot{player: p}
	s.assignTrain(b, &Site{ID: "lumbridge", X: 3222, Y: 3218,
		Bots: map[string]int{"combat_training": 10}})
	if b.train == nil || b.train.style == "" {
		t.Fatalf("train = %+v", b.train)
	}
	if p.Equipment().GetWeapon().ID() == 0 {
		t.Fatal("no weapon equipped")
	}
	trout := s.resolveKey("TROUT")
	if p.Inventory().GetAmount(trout) != 16 {
		t.Fatalf("trout = %d, want 16", p.Inventory().GetAmount(trout))
	}
	if p.Skills().MaxLevel(game.SkillHitpoints) < 15 {
		t.Fatalf("hp = %d", p.Skills().MaxLevel(game.SkillHitpoints))
	}
}

func TestTrainSeekBandAndExclusions(t *testing.T) {
	s := combatTestState()
	p := game.NewPlayer("Trainer", game.Location{X: 3222, Y: 3218})
	b := &bot{player: p}
	s.assignTrain(b, &Site{ID: "lumbridge", X: 3222, Y: 3218})
	b.train.level = 5 // beginner band npc 1-5
	mk := func(id, x, lvl int, name string) SpotNPC {
		npc := game.NewNPC(id, game.Location{X: x, Y: 3218})
		npc.SetHitpoints(10)
		return SpotNPC{NPC: npc, Name: name, Actions: []string{"Attack"}, CombatLevel: lvl}
	}
	s.npcsNear = func(loc game.Location, radius int) []SpotNPC {
		return []SpotNPC{
			mk(1, 3224, 3, "Duck"),   // excluded
			mk(2, 3225, 40, "Guard"), // out of band
			mk(3, 3226, 2, "Chicken"),
		}
	}
	if !s.seekTrainTarget(b) || b.train.target.ContentID() != 3 {
		t.Fatalf("target = %+v", b.train.target)
	}
	// Claim blocks a second bot.
	b2 := &bot{player: game.NewPlayer("Other", game.Location{X: 3222, Y: 3218})}
	s.assignTrain(b2, &Site{ID: "lumbridge", X: 3222, Y: 3218})
	b2.train.level = 5
	if s.seekTrainTarget(b2) {
		t.Fatal("claimed NPC taken by second bot")
	}
}

func TestTrainRetreatRestock(t *testing.T) {
	s := combatTestState()
	p := game.NewPlayer("Trainer", game.Location{X: 3222, Y: 3218})
	b := &bot{player: p}
	s.assignTrain(b, &Site{ID: "lumbridge", X: 3222, Y: 3218})
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 1, true)
	s.stepTrain(b)
	if !b.train.restock && hpRatio(p) < 0.9 {
		t.Fatal("low HP bot neither restocking nor healed at site")
	}
}

func TestPvpDataCensus(t *testing.T) {
	if len(pvpLoadouts) != 28 || len(pvpArchetypes) != 103 {
		t.Fatalf("loadouts %d archetypes %d", len(pvpLoadouts), len(pvpArchetypes))
	}
	for _, l := range pvpLoadouts {
		for _, id := range l.Archetypes {
			if archetypeByID(id) == nil {
				t.Fatalf("loadout %s missing archetype %s", l.ID, id)
			}
		}
	}
	if len(DefaultHotspots()) != 4 {
		t.Fatal("hotspots != 4")
	}
	for _, h := range DefaultHotspots() {
		if h.Enabled {
			t.Fatalf("hotspot %s enabled by default (opt-in deviation)", h.ID)
		}
		if len(loadoutsForStyle(h.Style)) == 0 {
			t.Fatalf("hotspot %s style %s has no loadouts", h.ID, h.Style)
		}
	}
}

func TestPvpAssignWithinBand(t *testing.T) {
	s := combatTestState()
	for _, h := range DefaultHotspots() {
		hotspot := h
		p := game.NewPlayer("Pker", game.Location{X: h.X, Y: h.Y})
		p.IsBot = true
		b := &bot{player: p}
		s.assignPvp(b, &hotspot)
		if b.pvp == nil || b.pvp.archetypeID == "" {
			t.Fatalf("%s: no archetype", h.ID)
		}
		if h.CombatMax > 0 {
			lvl := p.Skills().CombatLevel()
			if lvl < h.CombatMin-2 || lvl > h.CombatMax+2 {
				t.Fatalf("%s combat %d outside %d-%d (%s)", h.ID, lvl, h.CombatMin, h.CombatMax, b.pvp.archetypeID)
			}
		}
		if p.Equipment().GetWeapon().ID() == 0 {
			t.Fatalf("%s: no weapon", h.ID)
		}
		if !p.Inventory().IsFull() {
			t.Fatalf("%s: inventory not filled", h.ID)
		}
	}
}

func TestPvpSitesConfigOptIn(t *testing.T) {
	cfg := ReadSitesConfig(nil)
	if cfg.PvpPoolEnabled || cfg.PvpPool != 845 || cfg.PvpPerRegion != 16 {
		t.Fatalf("pool defaults = %+v", cfg)
	}
	cfg = ReadSitesConfig(map[string]any{
		"edge_low": map[string]any{"enabled": true, "bots": float64(3)},
		"pvp":      map[string]any{"enabled": true, "pool": float64(32), "perRegion": float64(4)},
	})
	if !cfg.Hotspots[0].Enabled || cfg.Hotspots[0].Bots != 3 ||
		!cfg.PvpPoolEnabled || cfg.PvpPool != 32 || cfg.PvpPerRegion != 4 {
		t.Fatalf("opt-in = %+v / %+v", cfg.Hotspots[0], cfg)
	}
	if len(cfg.Sites) != 1 {
		t.Fatalf("hotspot key leaked into sites: %+v", cfg.Sites)
	}
}

func TestPvpTargetSelectionAndSmite(t *testing.T) {
	s := combatTestState()
	h := DefaultHotspots()[0] // edge_low, smiteOnly
	p := game.NewPlayer("Pker", game.Location{X: h.X, Y: h.Y})
	p.IsBot = true
	b := &bot{player: p}
	s.assignPvp(b, &h)
	human := game.NewPlayer("Human", game.Location{X: h.X + 2, Y: h.Y})
	// Match combat level so the (nil-wilderness) fallback passes.
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence,
		game.SkillHitpoints, game.SkillRanged, game.SkillMagic, game.SkillPrayer} {
		human.Skills().SetLevel(skill, p.Skills().MaxLevel(skill))
		human.Skills().SetCurrentLevel(skill, p.Skills().MaxLevel(skill), true)
	}
	s.players = func() []*game.Player { return []*game.Player{p, human} }
	if got := s.pickTarget(b); got != human {
		t.Fatalf("target = %v, want human", got)
	}
	if !usesSmiteOnly(&h, p.Location()) {
		t.Fatal("edge_low must be smite-only")
	}
	if !usesSmiteOnly(nil, game.Location{X: 47 << 6, Y: 54 << 6}) {
		t.Fatal("smite region 0:47:54 not recognised")
	}
}

func TestPvpDeathRespawnFreshKit(t *testing.T) {
	s := combatTestState()
	h := DefaultHotspots()[3] // varrock_ditch f2p
	p := game.NewPlayer("Pker", game.Location{X: h.X, Y: h.Y})
	p.IsBot = true
	b := &bot{player: p}
	s.assignPvp(b, &h)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 0, true)
	s.stepPvp(b) // schedules respawn
	if b.pvp.respawnAt == 0 {
		t.Fatal("death did not schedule respawn")
	}
	s.tick = b.pvp.respawnAt
	s.stepPvp(b)
	if hpRatio(p) < 0.99 {
		t.Fatalf("respawn hp ratio = %v", hpRatio(p))
	}
}

func TestRegionalPoolSpawnAndDespawn(t *testing.T) {
	s := combatTestState()
	human := game.NewPlayer("Human", game.Location{X: 3080, Y: 3550})
	var spawned []*game.Player
	s.players = func() []*game.Player { return append([]*game.Player{human}, spawned...) }
	s.spawn = func(name string, loc game.Location) *game.Player {
		p := game.NewPlayer(name, loc)
		spawned = append(spawned, p)
		return p
	}
	despawned := 0
	s.despawn = func(p *game.Player) { despawned++ }
	cfg := ReadSitesConfig(map[string]any{
		"pvp": map[string]any{"enabled": true, "pool": float64(4), "perRegion": float64(2)},
	})
	s.regionalTick(cfg)
	s.regionalTick(cfg)
	if len(s.bots) != 2 {
		t.Fatalf("regional bots = %d, want 2", len(s.bots))
	}
	// Human leaves: region empties, bots despawn.
	s.players = func() []*game.Player { return spawned }
	s.regionalTick(cfg)
	if despawned != 2 || len(s.bots) != 0 {
		t.Fatalf("despawned %d bots %d", despawned, len(s.bots))
	}
}
