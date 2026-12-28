package dragons

// Dragons tests: the family resolution against the seed
// cache, attack selection, hit construction, and provider
// registration.

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// fakeSession records game and typed messages.
type fakeSession struct {
	game.SessionPort
	messages []string
	typed    []string
}

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }

func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, message)
}

func testPlayer(name string, loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, loc)
	p.SetRegistered(true)
	sess := &fakeSession{}
	p.Session = sess
	// Bind the combatant identity (production binds it
	// when the typed combat first ticks).
	p.GetCombat()
	return p, sess
}

// testNPC builds an NPC with its combatant identity bound.
func testNPC(id int, loc game.Location) *game.NPC {
	npc := game.NewNPC(id, loc)
	npc.GetCombat()
	return npc
}

// TestIdentifierKey: display names fold to NpcIdentifiers
// keys, and the family match is exact-or-prefix.
func TestIdentifierKey(t *testing.T) {
	cases := map[string]string{
		"Green dragon":        "GREEN_DRAGON",
		"Brutal green dragon": "BRUTAL_GREEN_DRAGON",
		"King Black Dragon":   "KING_BLACK_DRAGON",
		"Baby green dragon":   "BABY_GREEN_DRAGON",
		"Green dragon (2)":    "GREEN_DRAGON_2",
		"Rune dragon":         "RUNE_DRAGON",
		"null":                "NULL",
	}
	for display, want := range cases {
		if got := identifierKey(display); got != want {
			t.Errorf("identifierKey(%q) = %q, want %q", display, got, want)
		}
	}
	if !inFamily("GREEN_DRAGON_2", standardFamilies) {
		t.Error("GREEN_DRAGON_2 should be standard")
	}
	if inFamily("BABY_GREEN_DRAGON", standardFamilies) {
		t.Error("baby dragons are not standard dragons")
	}
	if inFamily("KING_BLACK_DRAGON", standardFamilies) {
		t.Error("the King Black Dragon is not a standard dragon")
	}
	if inFamily("BRUTAL_GREEN_DRAGON", standardFamilies) {
		t.Error("brutal dragons are not standard dragons")
	}
	if !inFamily("BRUTAL_GREEN_DRAGON", brutalFamilies) {
		t.Error("BRUTAL_GREEN_DRAGON should be brutal")
	}
}

// TestLoadFromCacheSeed: the resolved sets match the TS
// NpcIdentifiers sets exactly (58/9/20), with the green
// dragon at 260.
func TestLoadFromCacheSeed(t *testing.T) {
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent: %v", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	if len(tables.Standard) != 58 || len(tables.Brutal) != 9 || len(tables.Metallic) != 20 {
		t.Errorf("families = %d/%d/%d, want 58/9/20", len(tables.Standard), len(tables.Brutal), len(tables.Metallic))
	}
	contains := func(ids []int, want int) bool {
		for _, id := range ids {
			if id == want {
				return true
			}
		}
		return false
	}
	if !contains(tables.Standard, 260) {
		t.Errorf("green dragon 260 not in Standard %v", tables.Standard)
	}
	if !contains(tables.Brutal, 2918) {
		t.Errorf("brutal green dragon 2918 not in Brutal %v", tables.Brutal)
	}
	t.Logf("standard=%v brutal=%v metallic=%v", tables.Standard, tables.Brutal, tables.Metallic)
}

// TestSelectAttack: the breath rules per family.
func TestSelectAttack(t *testing.T) {
	dragon := testNPC(260, game.Location{X: 3200, Y: 3200, Z: 0})
	adjacent, _ := testPlayer("alice", game.Location{X: 3201, Y: 3200, Z: 0})
	far, _ := testPlayer("bob", game.Location{X: 3205, Y: 3200, Z: 0})
	above, _ := testPlayer("carol", game.Location{X: 3201, Y: 3200, Z: 1})
	npcTarget := testNPC(41, game.Location{X: 3201, Y: 3200, Z: 0})

	standard := func(randValue float64) *dragonMethod {
		s := &state{rand: func() float64 { return randValue }}
		return s.newMethod(false, true)
	}
	brutal := func(randValue float64) *dragonMethod {
		s := &state{rand: func() float64 { return randValue }}
		return s.newMethod(true, true)
	}

	m := standard(0)
	m.selectAttack(&dragon.Mobile, &adjacent.Mobile)
	if !m.useDragonfire || m.Type() != game.CombatTypeMagic {
		t.Error("standard adjacent roll 0 should breathe")
	}
	m = standard(0.5)
	m.selectAttack(&dragon.Mobile, &adjacent.Mobile)
	if m.useDragonfire || m.Type() != game.CombatTypeMelee {
		t.Error("standard adjacent roll 3 should melee")
	}
	m = standard(0)
	m.selectAttack(&dragon.Mobile, &far.Mobile)
	if m.useDragonfire {
		t.Error("standard dragons do not breathe past melee range")
	}
	m = brutal(0.9)
	m.selectAttack(&dragon.Mobile, &far.Mobile)
	if !m.useDragonfire {
		t.Error("brutal dragons always breathe past melee range")
	}
	m = brutal(0.9)
	m.selectAttack(&dragon.Mobile, &adjacent.Mobile)
	if m.useDragonfire {
		t.Error("brutal adjacent roll 5 should melee")
	}
	m = brutal(0)
	m.selectAttack(&dragon.Mobile, &npcTarget.Mobile)
	if m.useDragonfire {
		t.Error("breath needs a player target")
	}
	m = standard(0)
	m.selectAttack(&dragon.Mobile, &above.Mobile)
	if m.useDragonfire {
		t.Error("cross-floor targets are out of breath reach")
	}
}

// TestHitsAndStart: melee and breath hit construction,
// animations, and the impact graphic.
func TestHitsAndStart(t *testing.T) {
	dragonfire.SetClock(func() int64 { return 1_000_000 })
	dragonfire.SetRand(func() float64 { return 0.999 })
	game.SetCombatCycleSource(func() int64 { return 100 })
	t.Cleanup(func() {
		dragonfire.SetClock(nil)
		dragonfire.SetRand(nil)
		game.SetCombatCycleSource(nil)
	})
	dragon := testNPC(260, game.Location{X: 3200, Y: 3200, Z: 0})
	player, sess := testPlayer("alice", game.Location{X: 3201, Y: 3200, Z: 0})
	s := &state{rand: func() float64 { return 0.5 }}

	// Melee.
	m := s.newMethod(false, true)
	m.Start(&dragon.Mobile, &player.Mobile)
	if anim := dragon.Animation(); anim == nil || anim.ID != dragonMeleeAnimation {
		t.Errorf("melee animation = %v, want %d", anim, dragonMeleeAnimation)
	}
	hits := m.Hits(&dragon.Mobile, &player.Mobile)
	if len(hits) != 1 || hits[0].Delay() != 1 {
		t.Fatalf("melee hits = %v, want one hit at delay 1", hits)
	}
	m.HandleAfterHitEffects(hits[0])
	if player.Graphic() != nil {
		t.Error("melee played the breath impact graphic")
	}

	// Breath against a super-antifire player: 0 damage,
	// protection bypassed, the potion's line sent.
	dragonfire.SetProtection(player, dragonfire.TierSuperAntifire, 180, "super antifire potion")
	s.rand = func() float64 { return 0 }
	m = s.newMethod(false, true)
	m.Start(&dragon.Mobile, &player.Mobile)
	if anim := dragon.Animation(); anim == nil || anim.ID != dragonfireAnimation {
		t.Errorf("breath animation = %v, want %d", anim, dragonfireAnimation)
	}
	hits = m.Hits(&dragon.Mobile, &player.Mobile)
	if len(hits) != 1 {
		t.Fatalf("breath hits = %d, want 1", len(hits))
	}
	hit := hits[0]
	if hit.TotalDamage() != 0 {
		t.Errorf("breath damage = %d, want 0 under super antifire", hit.TotalDamage())
	}
	if !hit.BypassesProtectionPrayer() {
		t.Error("breath hit does not bypass generic protection")
	}
	wantDelay := game.TicksToLand(game.ArrivalCycles(&dragon.Mobile, &player.Mobile, dragonfireDelay+5, 10))
	if hit.Delay() != wantDelay {
		t.Errorf("breath delay = %d, want %d", hit.Delay(), wantDelay)
	}
	found := false
	for _, message := range sess.typed {
		if message == dragonfire.SuperAntifireMessage {
			found = true
		}
	}
	if !found {
		t.Errorf("typed = %v, want the super antifire line", sess.typed)
	}
	m.HandleAfterHitEffects(hit)
	if graphic := player.Graphic(); graphic == nil || graphic.ID != dragonfireImpactGfx {
		t.Errorf("impact graphic = %v, want %d", graphic, dragonfireImpactGfx)
	}

	// Breath against an NPC deals 0 (selection refuses
	// it, but Hits stays safe if forced).
	npcTarget := testNPC(41, game.Location{X: 3201, Y: 3200, Z: 0})
	m.useDragonfire = true
	hits = m.Hits(&dragon.Mobile, &npcTarget.Mobile)
	if hits[0].TotalDamage() != 0 {
		t.Errorf("breath vs NPC damage = %d, want 0", hits[0].TotalDamage())
	}

	// Speed and distance per family.
	if m.AttackSpeed(&dragon.Mobile) != 4 {
		t.Error("attack speed is not 4")
	}
	if m.AttackDistance(&dragon.Mobile) != 1 {
		t.Error("standard attack distance is not 1")
	}
	if s.newMethod(true, true).AttackDistance(&dragon.Mobile) != 8 {
		t.Error("long-range attack distance is not 8")
	}
}

// fakeRegistry records provider registrations.
type fakeRegistry struct {
	registrations []providerRegistration
}

type providerRegistration struct {
	pluginName string
	npcIDs     []int
	provide    func(npc *game.NPC) any
}

func (r *fakeRegistry) RegisterProvider(pluginName string, npcIDs []int, provide func(npc *game.NPC) any) {
	r.registrations = append(r.registrations, providerRegistration{pluginName, npcIDs, provide})
}

// TestProviderRegistration: the three families register
// with their flags.
func TestProviderRegistration(t *testing.T) {
	SetTables(&Tables{Standard: []int{260}, Brutal: []int{2918}, Metallic: []int{270}})
	t.Cleanup(func() { SetTables(nil) })
	registry := &fakeRegistry{}
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{
		Logger: log.New(io.Discard, "", 0), MembersWorld: true,
	})
	hub.SetNpcCombatMethodProviderRegistry(registry)
	hub.Load()
	if len(registry.registrations) != 3 {
		t.Fatalf("registrations = %d, want 3", len(registry.registrations))
	}
	flags := []struct{ longRange, prayerProtects bool }{
		{false, true}, {true, true}, {true, false},
	}
	ids := []int{260, 2918, 270}
	for i, reg := range registry.registrations {
		npc := testNPC(ids[i], game.Location{X: 3200, Y: 3200, Z: 0})
		method, ok := reg.provide(npc).(*dragonMethod)
		if !ok {
			t.Fatalf("registration %d provider did not return a dragonMethod", i)
		}
		if method.longRange != flags[i].longRange || method.prayerProtects != flags[i].prayerProtects {
			t.Errorf("registration %d flags = %v/%v, want %v/%v", i,
				method.longRange, method.prayerProtects, flags[i].longRange, flags[i].prayerProtects)
		}
	}
	// One method instance per NPC (singleton: false).
	npc := testNPC(260, game.Location{X: 3200, Y: 3200, Z: 0})
	first := registry.registrations[0].provide(npc)
	second := registry.registrations[0].provide(npc)
	if first == second {
		t.Error("provider returned a shared instance")
	}
}
