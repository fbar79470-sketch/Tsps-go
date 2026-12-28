// Mining interop: both plugins in one hub over the real
// cache, proving the shared payload shapes answer end to
// end — Mining's best-pickaxe, roll-interval, count-ore
// and prospector xp-multiplier answerers serve the star
// loop, and the celestial ring answers Mining's
// level-boost and extra-ore.
package shootingstars

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestMiningInterop(t *testing.T) {
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	starTables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("shootingstars LoadFromCache: %v", err)
	}
	miningTables, err := mining.LoadFromCache(defs)
	if err != nil {
		t.Fatalf("mining LoadFromCache: %v", err)
	}
	mining.SetTables(miningTables)
	mining.SetMembersWorld(true)

	env := newTestEnv(t)
	env.s.tables = starTables
	env.s.swingSeqs = make(map[string]int)

	hub := plugins.NewHub([]plugins.Plugin{mining.Plugin, env.s.plugin()}, plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.SetObjectManager(env.objects)
	hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		env.spawned = append(env.spawned, npc)
		return npc
	})
	hub.SetNpcRemover(func(npc *game.NPC) bool {
		env.removed = append(env.removed, npc)
		return true
	})
	hub.SetItemResolver(func(id int) (string, bool) {
		if item := defs.GetItem(id); item != nil {
			return item.Name, false
		}
		return "", false
	})
	hub.Load()
	// The hub emit is the real dispatch now (Register
	// captured it); env.emit fakes stay out.

	p, _ := env.player("interop")
	// Real ids: stardust and crystal shards stack.
	p.SetItemDefinitions(fakeItemDefs{stackable: map[int]bool{25527: true, 23962: true}})
	setLevel(p, game.SkillMining, 80)
	p.Inventory().Adds(1275, 1) // rune pickaxe
	// The full prospector kit and a charged celestial ring.
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(12013, 1))
	p.Equipment().SetItem(game.BodySlot, game.NewItem(12014, 1))
	p.Equipment().SetItem(game.LegSlot, game.NewItem(12015, 1))
	p.Equipment().SetItem(game.FeetSlot, game.NewItem(12016, 1))
	p.Equipment().SetItem(game.RingSlot, ringItem(25541, 10))

	// The ring answers Mining's level-boost through the hub.
	boost := &mining.LevelBoostRequest{Player: p}
	hub.EmitCustomEvent("mining:level-boost", boost)
	if boost.Boost != 4 {
		t.Errorf("hub level-boost = %d, want 4", boost.Boost)
	}
	if got := env.s.rollMiningLevel(p); got != 84 {
		t.Errorf("roll level = %d, want 84", got)
	}

	// A size-9 star needs Mining 90.
	setLevel(p, game.SkillMining, 99)
	star := env.landedStar(9)
	if !hub.EmitObjectInteraction(starEvent(p, star, "Mine")) {
		t.Fatal("discovery Mine not claimed")
	}
	before := xpOf(p, game.SkillMining)
	if !hub.EmitObjectInteraction(starEvent(p, star, "Mine")) {
		t.Fatal("mining Mine not claimed")
	}
	env.randValue = 0.1
	env.runTicks(4)
	if got := amountOf(p, 25527); got != 2 {
		t.Errorf("stardust = %d, want 2 (discovery bonus)", got)
	}
	// 32 × 1.025 prospector = 32.8, truncated to 32 by
	// Go's integral XP (residual (b)).
	if got := xpOf(p, game.SkillMining) - before; got != 32 {
		t.Errorf("Mining XP = %d, want 32", got)
	}
	// Mining's count-ore answerer tracked the dust.
	if got := attributeInt(p, mining.OreMinedAttribute); got != 2 {
		t.Errorf("ores mined = %d, want 2", got)
	}

	// The ring answers Mining's extra-ore and spends.
	extra := &mining.ExtraOreRequest{Player: p, RockLevel: 30}
	env.randValue = 0.05
	hub.EmitCustomEvent("mining:extra-ore", extra)
	if len(extra.Bonuses) != 1 {
		t.Errorf("extra-ore bonuses = %d, want 1", len(extra.Bonuses))
	}
	if got := charges(p.Equipment().ItemAt(game.RingSlot)); got != 9 {
		t.Errorf("ring charges = %d, want 9", got)
	}
}
