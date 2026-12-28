// CraftingSpells tests (fixtures only, no live server,
// plus the real-cache table validation).
package craftingspells

import (
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/crafting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- fixtures ----

const (
	fxFireRune   = 554
	fxWaterRune  = 555
	fxAirRune    = 556
	fxEarthRune  = 557
	fxNatureRune = 561
	fxCosmicRune = 564
	fxAstralRune = 9075

	fxUnpoweredOrb = 567
	fxWaterOrb     = 571
	fxEarthOrb     = 575
	fxFireOrb      = 569
	fxAirOrb       = 573

	fxFlax         = 1779
	fxBowString    = 1777
	fxCowhide      = 1739
	fxLeather      = 1741
	fxSnakeHide    = 6287
	fxSnakeHide3   = 7801
	fxSnakeskin    = 6289
	fxGreenHide    = 1753
	fxGreenLeather = 1745

	fxSand         = 1783
	fxGlass        = 1775
	fxSodaAsh      = 1781
	fxSeaweed      = 401
	fxSwampWeed    = 10978
	fxGiantSeaweed = 21504

	fxObeliskEarth = 2150
	fxObeliskWater = 2151
	fxObeliskAir   = 2152
	fxObeliskFire  = 2153
)

type fakeItemDefs struct {
	names     map[int]string
	stackable map[int]bool
}

func (f fakeItemDefs) IsStackable(id int) bool      { return f.stackable[id] }
func (f fakeItemDefs) IsNoted(id int) bool          { return false }
func (f fakeItemDefs) WeightGrams(id int) int       { return 0 }
func (f fakeItemDefs) EquipmentSlot(id int) int     { return -1 }
func (f fakeItemDefs) IsDoubleHanded(id int) bool   { return false }
func (f fakeItemDefs) Requirements(id int) []int    { return nil }
func (f fakeItemDefs) CombatRequirement(id int) int { return 0 }
func (f fakeItemDefs) IsTradeable(id int) bool      { return false }
func (f fakeItemDefs) IsSellable(id int) bool       { return false }
func (f fakeItemDefs) IsDropable(id int) bool       { return false }
func (f fakeItemDefs) UnNote(id int) int            { return id }
func (f fakeItemDefs) PlaceholderID(id int) int     { return -1 }
func (f fakeItemDefs) ItemName(id int) string       { return f.names[id] }
func (f fakeItemDefs) IsMembersItem(id int) bool    { return false }

type fakeSession struct {
	messages      []string
	interruptible bool
	prompt        bool
}

func (s *fakeSession) SendPacket(packet []byte) {}
func (s *fakeSession) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
}
func (s *fakeSession) SendDestination(x, y int) {}
func (s *fakeSession) SendVarp(id, value int)   {}
func (s *fakeSession) FlushTick(cycle int64) error {
	return nil
}
func (s *fakeSession) Close(code int, reason string) {}
func (s *fakeSession) IsOpen() bool                  { return true }
func (s *fakeSession) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) HasInterruptibleInterface() bool { return s.interruptible }
func (s *fakeSession) HasInputPrompt() bool            { return s.prompt }

// fakeObject is a plugins.GameObject test double.
type fakeObject struct {
	id  int
	loc game.Location
}

func (o fakeObject) ID() int                 { return o.id }
func (o fakeObject) Location() game.Location { return o.loc }
func (o fakeObject) Type() int               { return 10 }
func (o fakeObject) Face() int               { return 0 }

// testClock is a settable cycle source.
type testClock struct{ cycle int64 }

func newTestCrafter(clock *testClock) *crafter {
	c := newCrafter()
	c.cycleFunc = func() int64 { return clock.cycle }
	c.tasks = game.NewTaskManager()
	c.randFloat = func() float64 { return 0.99 } // no Superglass bonus by default
	return c
}

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	names := map[int]string{}
	for id, name := range expectedItemNames {
		names[id] = name
	}
	stackable := map[int]bool{
		fxFireRune: true, fxWaterRune: true, fxAirRune: true, fxEarthRune: true,
		fxNatureRune: true, fxCosmicRune: true, fxAstralRune: true,
		fxUnpoweredOrb: true, fxWaterOrb: true, fxEarthOrb: true, fxFireOrb: true, fxAirOrb: true,
	}
	p.SetItemDefinitions(fakeItemDefs{names: names, stackable: stackable})
	setLevel(p, game.SkillHitpoints, 10)
	session := &fakeSession{}
	p.Session = session
	return p, session
}

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func give(p *game.Player, id, amount int) {
	p.Inventory().Add(game.NewItem(id, amount), true)
}

func hasMessage(sess *fakeSession, want string) bool {
	for _, m := range sess.messages {
		if strings.Contains(m, want) {
			return true
		}
	}
	return false
}

// driveTicks runs processTick for cycles from..to
// inclusive (the enchantjewellery driveTicks shape).
func driveTicks(c *crafter, clock *testClock, from, to int64) {
	for cycle := from; cycle <= to; cycle++ {
		clock.cycle = cycle
		c.processTick(cycle)
	}
}

// castOnObject clicks a Charge Orb spell on an obelisk.
func castOnObject(c *crafter, p *game.Player, spell *craftSpell, objectID int) *plugins.SpellOnObjectEvent {
	loc := game.Location{X: 3200, Y: 3201, Z: 0}
	ev := &plugins.SpellOnObjectEvent{
		Player:      p,
		Object:      fakeObject{id: objectID, loc: loc},
		ObjectID:    objectID,
		SpellWidget: spell.spellID,
		SpellChild:  spell.spellID & 0xffff,
		Location:    loc,
	}
	c.chargeOrb(ev)
	return ev
}

// castLunarSpell clicks a Lunar spellbook entry.
func castLunarSpell(c *crafter, p *game.Player, name string) *plugins.SpellCastEvent {
	ev := &plugins.SpellCastEvent{Player: p, SpellName: name, OpID: 1}
	c.castLunarCraftingSpell(ev)
	return ev
}

// lunarReady sets a player up for Lunar casts: book,
// Defence 40, Magic 99.
func lunarReady(p *game.Player) {
	p.SetSpellbook(game.SpellbookLunar)
	setLevel(p, game.SkillDefence, 40)
	setLevel(p, game.SkillMagic, 99)
}

// ---- the tables (every row) ----

func TestOrbTableRows(t *testing.T) {
	want := []struct {
		name     string
		spellID  int
		level    int
		xp       int
		runes    [][2]int
		spotanim int
		orbID    int
		obelisk  string
	}{
		{"Charge Water Orb", 14286896, 56, 66, [][2]int{{564, 3}, {555, 30}}, 149, 571, "Obelisk of Water"},
		{"Charge Earth Orb", 14286900, 60, 70, [][2]int{{564, 3}, {557, 30}}, 151, 575, "Obelisk of Earth"},
		{"Charge Fire Orb", 14286907, 63, 73, [][2]int{{564, 3}, {554, 30}}, 152, 569, "Obelisk of Fire"},
		{"Charge Air Orb", 14286910, 66, 76, [][2]int{{564, 3}, {556, 30}}, 150, 573, "Obelisk of Air"},
	}
	if len(orbSpells) != len(want) {
		t.Fatalf("orbSpells = %d rows, want %d", len(orbSpells), len(want))
	}
	for i, w := range want {
		spell := &orbSpells[i]
		if spell.name != w.name || spell.spellID != w.spellID || spell.level != w.level || spell.xp != w.xp ||
			spell.spotanim != w.spotanim || spell.orbID != w.orbID || spell.obelisk != w.obelisk || spell.book != game.SpellbookNormal {
			t.Errorf("row %d: got %+v, want %q id %d level %d xp %d spotanim %d orb %d obelisk %q",
				i, spell, w.name, w.spellID, w.level, w.xp, w.spotanim, w.orbID, w.obelisk)
		}
		if len(spell.runes) != len(w.runes) {
			t.Errorf("%s: runes = %v, want %v", w.name, spell.runes, w.runes)
		} else {
			for j, r := range w.runes {
				if spell.runes[j] != r {
					t.Errorf("%s: rune %d = %v, want %v", w.name, j, spell.runes[j], r)
				}
			}
		}
		if got := orbSpellFor("  " + strings.ToUpper(w.name) + " "); got != spell {
			t.Errorf("%s: orbSpellFor(case/space-insensitive) did not resolve", w.name)
		}
		if got := orbSpellForWidget(w.spellID, w.spellID&0xffff); got != spell {
			t.Errorf("%s: orbSpellForWidget did not resolve", w.name)
		}
	}
	if orbSpellFor("Wind Strike") != nil || orbSpellForWidget(14286861, 61) != nil {
		t.Error("a non-orb spell resolved as an orb spell")
	}
}

func TestLunarTableRows(t *testing.T) {
	spin := lunarSpellFor("Spin Flax")
	if spin == nil || spin.spellID != 14286999 || spin.level != 76 || spin.xp != 75 || spin.spotanim != 728 ||
		spin.batch != 5 || spin.craftingXp != 15 || spin.cooldownTicks != 5 || spin.cooldownAttr != "crafting-spells:next-cast-spin-flax" {
		t.Fatalf("Spin Flax row = %+v", spin)
	}
	if len(spin.runes) != 3 || spin.runes[0] != [2]int{9075, 1} || spin.runes[1] != [2]int{561, 2} || spin.runes[2] != [2]int{556, 5} {
		t.Errorf("Spin Flax runes = %v", spin.runes)
	}
	if len(spin.conversions) != 1 || spin.conversions[0] != [2]int{1779, 1777} {
		t.Errorf("Spin Flax conversions = %v", spin.conversions)
	}
	if spin.noneMessage != "You do not have any flax to spin." {
		t.Errorf("Spin Flax noneMessage = %q", spin.noneMessage)
	}

	tan := lunarSpellFor("Tan Leather")
	if tan == nil || tan.spellID != 14286975 || tan.level != 78 || tan.xp != 81 || tan.spotanim != 322 ||
		tan.batch != 5 || tan.craftingXp != 0 || tan.cooldownTicks != 3 || tan.cooldownAttr != "crafting-spells:next-cast-tan-leather" {
		t.Fatalf("Tan Leather row = %+v", tan)
	}
	wantTan := [][2]int{{1739, 1741}, {6287, 6289}, {7801, 6289}, {1753, 1745}, {1751, 2505}, {1749, 2507}, {1747, 2509}}
	if len(tan.conversions) != len(wantTan) {
		t.Fatalf("Tan Leather conversions = %v", tan.conversions)
	}
	for i, pair := range wantTan {
		if tan.conversions[i] != pair {
			t.Errorf("Tan Leather conversion %d = %v, want %v", i, tan.conversions[i], pair)
		}
	}
	if tan.noneMessage != "You do not have any hides to tan." {
		t.Errorf("Tan Leather noneMessage = %q", tan.noneMessage)
	}

	glass := lunarSpellFor("Superglass Make")
	if glass == nil || glass.spellID != 14286974 || glass.level != 77 || glass.xp != 78 || glass.spotanim != 729 ||
		glass.craftingXp != 10 || glass.cooldownAttr != "" || glass.sandID != 1783 || glass.glassID != 1775 {
		t.Fatalf("Superglass Make row = %+v", glass)
	}
	wantAsh := []ashRow{{1781, 1, 0.3}, {401, 1, 0.3}, {10978, 1, 0.3}, {21504, 6, 0.6}}
	if len(glass.ash) != len(wantAsh) {
		t.Fatalf("Superglass ash = %v", glass.ash)
	}
	for i, ash := range wantAsh {
		if glass.ash[i] != ash {
			t.Errorf("Superglass ash %d = %+v, want %+v", i, glass.ash[i], ash)
		}
	}
	if glass.noneMessage != "You need both bucket of sand and soda ash to make glass." {
		t.Errorf("Superglass noneMessage = %q", glass.noneMessage)
	}
	for _, spell := range lunarSpells {
		if spell.book != game.SpellbookLunar {
			t.Errorf("%s: book = %v, want Lunar", spell.name, spell.book)
		}
	}
	if lunarSpellFor("Humidify") != nil {
		t.Error("Humidify resolved here; it is LunarSpells.ts core, not this plugin")
	}
}

// TestCraftingTablesRealCache: LoadFromCache validates
// every transcribed row against the real rev-242 cache.
func TestCraftingTablesRealCache(t *testing.T) {
	defs := loadRealDefs(t)
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	if len(tables.SpellWidgets) != 7 {
		t.Errorf("spell widgets = %d, want 7", len(tables.SpellWidgets))
	}
	for _, want := range []struct {
		name string
		loc  int
	}{
		{"Obelisk of Earth", 2150}, {"Obelisk of Water", 2151},
		{"Obelisk of Air", 2152}, {"Obelisk of Fire", 2153},
	} {
		ids := tables.ObeliskLocs[want.name]
		if len(ids) != 1 || ids[0] != want.loc {
			t.Errorf("%s locs = %v, want [%d]", want.name, ids, want.loc)
		}
	}
	// Name resolution through the installed tables: the
	// event's widget resolves the spell, the object id
	// its obelisk name.
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	c.tables = tables
	p, _ := newTestPlayer("realcache")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxUnpoweredOrb, 1)
	give(p, fxCosmicRune, 3)
	give(p, fxWaterRune, 30)
	ev := castOnObject(c, p, orbSpellFor("Charge Water Orb"), fxObeliskWater)
	if !ev.Handled {
		t.Error("Charge Water Orb on its obelisk (real-cache resolution) was not claimed")
	}
	if got := p.Inventory().GetAmount(fxWaterOrb); got != 1 {
		t.Errorf("water orbs = %d, want 1", got)
	}
}

func TestLoadFromCacheNil(t *testing.T) {
	if _, err := LoadFromCache(nil); err == nil {
		t.Error("LoadFromCache(nil) = nil error")
	}
}

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// loadRealDefs loads the real rev-242 cache definitions,
// skipping when the seed cache is absent.
func loadRealDefs(t *testing.T) *cache.CacheDefinitions {
	t.Helper()
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	t.Cleanup(func() { store.Close() })
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	return defs
}

// ---- Charge Orbs ----

func TestChargeOrbHappyPath(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	var made []crafting.CraftingMadeEvent
	c.emit = func(name string, payload any) {
		if name == crafting.CraftingMadeEventName {
			if ev, ok := payload.(*crafting.CraftingMadeEvent); ok {
				made = append(made, *ev)
			}
		}
	}
	p, _ := newTestPlayer("charge")
	setLevel(p, game.SkillMagic, 56)
	give(p, fxUnpoweredOrb, 1)
	give(p, fxCosmicRune, 3)
	give(p, fxWaterRune, 30)
	ev := castOnObject(c, p, orbSpellFor("Charge Water Orb"), fxObeliskWater)
	if !ev.Handled {
		t.Fatal("cast was not claimed")
	}
	if got := p.Inventory().GetAmount(fxWaterOrb); got != 1 {
		t.Errorf("water orbs = %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(fxUnpoweredOrb); got != 0 {
		t.Errorf("unpowered orbs = %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(fxCosmicRune); got != 0 {
		t.Errorf("cosmic runes = %d, want 0", got)
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 66 {
		t.Errorf("magic xp = %d, want 66", got)
	}
	if len(made) != 1 || made[0].ItemID != fxWaterOrb || made[0].Player != p {
		t.Errorf("crafting:made emits = %+v, want one water orb", made)
	}
	if got := attrCycle(p, lastChargeAttribute); got != 100 {
		t.Errorf("last-charge = %d, want 100", got)
	}
}

func TestChargeOrbWrongObeliskAndSpell(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	p, _ := newTestPlayer("wrong")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxUnpoweredOrb, 1)
	give(p, fxCosmicRune, 3)
	give(p, fxWaterRune, 30)
	// Charge Water Orb on the Earth obelisk: no claim.
	if ev := castOnObject(c, p, orbSpellFor("Charge Water Orb"), fxObeliskEarth); ev.Handled {
		t.Error("Charge Water Orb on the Earth obelisk was claimed")
	}
	// A non-orb spell widget on the Water obelisk: no claim.
	loc := game.Location{X: 3200, Y: 3201, Z: 0}
	ev := &plugins.SpellOnObjectEvent{
		Player: p, Object: fakeObject{id: fxObeliskWater, loc: loc}, ObjectID: fxObeliskWater,
		SpellWidget: 14286861, SpellChild: 61, Location: loc,
	}
	c.chargeOrb(ev)
	if ev.Handled {
		t.Error("Crossbow Bolt Enchantments on an obelisk was claimed")
	}
	if got := p.Inventory().GetAmount(fxWaterOrb); got != 0 {
		t.Errorf("water orbs = %d, want 0", got)
	}
}

func TestChargeOrbNoOrbMessage(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	p, sess := newTestPlayer("noorb")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxCosmicRune, 3)
	give(p, fxAirRune, 30)
	ev := castOnObject(c, p, orbSpellFor("Charge Air Orb"), fxObeliskAir)
	if !ev.Handled {
		t.Fatal("cast was not claimed")
	}
	if !hasMessage(sess, noOrbMessage) {
		t.Errorf("messages = %v, want %q", sess.messages, noOrbMessage)
	}
	if got := p.Inventory().GetAmount(fxCosmicRune); got != 3 {
		t.Errorf("cosmic runes = %d, want 3 (unspent)", got)
	}
}

func TestChargeOrbRefusals(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	water := orbSpellFor("Charge Water Orb")

	// Missing runes.
	p, sess := newTestPlayer("charge-runes")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxUnpoweredOrb, 1)
	castOnObject(c, p, water, fxObeliskWater)
	if !hasMessage(sess, "You do not have enough") {
		t.Errorf("messages = %v, want the missing-runes line", sess.messages)
	}
	if got := p.Inventory().GetAmount(fxUnpoweredOrb); got != 1 {
		t.Errorf("unpowered orbs = %d, want 1 (unspent)", got)
	}

	// Level short.
	p, sess = newTestPlayer("charge-level")
	setLevel(p, game.SkillMagic, 55)
	give(p, fxUnpoweredOrb, 1)
	give(p, fxCosmicRune, 3)
	give(p, fxWaterRune, 30)
	castOnObject(c, p, water, fxObeliskWater)
	if !hasMessage(sess, "You need a Magic level of 56 to cast this spell.") {
		t.Errorf("messages = %v, want the level line", sess.messages)
	}
}

func TestChargeOrbMembersGate(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	c.membersWorld = false
	p, sess := newTestPlayer("charge-members")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxUnpoweredOrb, 1)
	give(p, fxCosmicRune, 3)
	give(p, fxWaterRune, 30)
	castOnObject(c, p, orbSpellFor("Charge Water Orb"), fxObeliskWater)
	if !hasMessage(sess, "members' world") {
		t.Errorf("messages = %v, want the members line", sess.messages)
	}
	if got := p.Inventory().GetAmount(fxWaterOrb); got != 0 {
		t.Errorf("water orbs = %d, want 0", got)
	}
}

// TestChargeOrbRuneBypass: the restated canCast honours
// the onSpellRuneBypass gate through the CombatHooks
// seam — a whole-cost bypass lets the cast pay no runes.
func TestChargeOrbRuneBypass(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	old := game.Hooks.SpellRuneBypass
	game.Hooks.SpellRuneBypass = func(player *game.Player, book game.Spellbook, spellID, runeID int) bool {
		return runeID == 0
	}
	t.Cleanup(func() { game.Hooks.SpellRuneBypass = old })
	p, _ := newTestPlayer("bypass")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxUnpoweredOrb, 1)
	castOnObject(c, p, orbSpellFor("Charge Water Orb"), fxObeliskWater)
	if got := p.Inventory().GetAmount(fxWaterOrb); got != 1 {
		t.Errorf("water orbs = %d, want 1 (runes bypassed)", got)
	}
}

func TestChargeOrbLoopAndGate(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	p, _ := newTestPlayer("chargeloop")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxUnpoweredOrb, 3)
	give(p, fxCosmicRune, 9)
	give(p, fxWaterRune, 90)
	water := orbSpellFor("Charge Water Orb")
	castOnObject(c, p, water, fxObeliskWater)
	if got := p.Inventory().GetAmount(fxWaterOrb); got != 1 {
		t.Fatalf("after first cast: water orbs = %d, want 1", got)
	}
	// A click 1 tick later does nothing (the 3-tick gate):
	// the loop carries on, no extra orb.
	clock.cycle = 101
	castOnObject(c, p, water, fxObeliskWater)
	if got := p.Inventory().GetAmount(fxWaterOrb); got != 1 {
		t.Errorf("after gated click: water orbs = %d, want 1", got)
	}
	// The loop casts at 106 and 112, then stops (orbs out).
	driveTicks(c, clock, 102, 112)
	if got := p.Inventory().GetAmount(fxWaterOrb); got != 3 {
		t.Errorf("after loop: water orbs = %d, want 3", got)
	}
	driveTicks(c, clock, 113, 130)
	if got := p.Inventory().GetAmount(fxWaterOrb); got != 3 {
		t.Errorf("after orbs out: water orbs = %d, want 3", got)
	}
	if c.charging[p] != nil {
		t.Error("charging session survived running out of orbs")
	}
}

func TestChargeOrbLoopStopsOnMoveAndInterface(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	water := orbSpellFor("Charge Water Orb")

	p, _ := newTestPlayer("chargemove")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxUnpoweredOrb, 5)
	give(p, fxCosmicRune, 15)
	give(p, fxWaterRune, 150)
	castOnObject(c, p, water, fxObeliskWater)
	p.SetLocation(game.Location{X: 3201, Y: 3200, Z: 0})
	driveTicks(c, clock, 101, 120)
	if got := p.Inventory().GetAmount(fxWaterOrb); got != 1 {
		t.Errorf("after moving: water orbs = %d, want 1", got)
	}

	p2, _ := newTestPlayer("chargeiface")
	setLevel(p2, game.SkillMagic, 99)
	give(p2, fxUnpoweredOrb, 5)
	give(p2, fxCosmicRune, 15)
	give(p2, fxWaterRune, 150)
	clock.cycle = 100
	castOnObject(c, p2, water, fxObeliskWater)
	p2.SetInterfaceId(12)
	driveTicks(c, clock, 101, 120)
	if got := p2.Inventory().GetAmount(fxWaterOrb); got != 1 {
		t.Errorf("after opening an interface: water orbs = %d, want 1", got)
	}
}

// ---- Lunar spells ----

func TestSpinFlaxHappyPath(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	p, _ := newTestPlayer("spin")
	lunarReady(p)
	give(p, fxFlax, 7)
	give(p, fxAstralRune, 1)
	give(p, fxNatureRune, 2)
	give(p, fxAirRune, 5)
	ev := castLunarSpell(c, p, "Spin Flax")
	if !ev.Handled {
		t.Fatal("cast was not claimed")
	}
	if got := p.Inventory().GetAmount(fxBowString); got != 5 {
		t.Errorf("bow strings = %d, want 5 (batch)", got)
	}
	if got := p.Inventory().GetAmount(fxFlax); got != 2 {
		t.Errorf("flax = %d, want 2", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != 75 {
		t.Errorf("crafting xp = %d, want 75 (5 x 15)", got)
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 75 {
		t.Errorf("magic xp = %d, want 75", got)
	}
	if got := attrCycle(p, "crafting-spells:next-cast-spin-flax"); got != 105 {
		t.Errorf("cooldown stamp = %d, want 105", got)
	}
}

func TestSpinFlaxBatchSeam(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	c.emit = func(name string, payload any) {
		if name == "magic:spell-batch" {
			if req, ok := payload.(*SpellBatchRequest); ok {
				req.Batch = 7
			}
		}
	}
	p, _ := newTestPlayer("batch")
	lunarReady(p)
	give(p, fxFlax, 9)
	give(p, fxAstralRune, 1)
	give(p, fxNatureRune, 2)
	give(p, fxAirRune, 5)
	castLunarSpell(c, p, "Spin Flax")
	if got := p.Inventory().GetAmount(fxBowString); got != 7 {
		t.Errorf("bow strings = %d, want 7 (batch raised by the seam)", got)
	}
}

func TestLunarRefusals(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)

	// Wrong book: not claimed.
	p, _ := newTestPlayer("lunar-book")
	setLevel(p, game.SkillMagic, 99)
	setLevel(p, game.SkillDefence, 40)
	give(p, fxFlax, 5)
	if ev := castLunarSpell(c, p, "Spin Flax"); ev.Handled {
		t.Error("Spin Flax on the standard book was claimed")
	}

	// Defence short.
	p, sess := newTestPlayer("lunar-def")
	p.SetSpellbook(game.SpellbookLunar)
	setLevel(p, game.SkillMagic, 99)
	setLevel(p, game.SkillDefence, 39)
	give(p, fxFlax, 5)
	castLunarSpell(c, p, "Spin Flax")
	if !hasMessage(sess, "You need at least level 40 Defence to cast Lunar spells.") {
		t.Errorf("messages = %v, want the Defence line", sess.messages)
	}

	// No flax.
	p, sess = newTestPlayer("lunar-none")
	lunarReady(p)
	give(p, fxAstralRune, 1)
	give(p, fxNatureRune, 2)
	give(p, fxAirRune, 5)
	castLunarSpell(c, p, "Spin Flax")
	if !hasMessage(sess, "You do not have any flax to spin.") {
		t.Errorf("messages = %v, want the none line", sess.messages)
	}
	if got := p.Inventory().GetAmount(fxAstralRune); got != 1 {
		t.Errorf("astral runes = %d, want 1 (unspent)", got)
	}

	// Missing runes (has flax).
	p, sess = newTestPlayer("lunar-runes")
	lunarReady(p)
	give(p, fxFlax, 5)
	castLunarSpell(c, p, "Spin Flax")
	if !hasMessage(sess, "You do not have enough") {
		t.Errorf("messages = %v, want the missing-runes line", sess.messages)
	}
	if got := p.Inventory().GetAmount(fxFlax); got != 5 {
		t.Errorf("flax = %d, want 5 (unspent)", got)
	}

	// Level short.
	p, sess = newTestPlayer("lunar-level")
	p.SetSpellbook(game.SpellbookLunar)
	setLevel(p, game.SkillDefence, 40)
	setLevel(p, game.SkillMagic, 75)
	give(p, fxFlax, 5)
	give(p, fxAstralRune, 1)
	give(p, fxNatureRune, 2)
	give(p, fxAirRune, 5)
	castLunarSpell(c, p, "Spin Flax")
	if !hasMessage(sess, "You need a Magic level of 76 to cast this spell.") {
		t.Errorf("messages = %v, want the level line", sess.messages)
	}
}

func TestTanLeatherDiaryGateFailsClosed(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	var asked *crafting.DiaryCompleteRequest
	c.emit = func(name string, payload any) {
		if name == crafting.DiaryCompleteEventName {
			asked, _ = payload.(*crafting.DiaryCompleteRequest)
		}
	}
	p, sess := newTestPlayer("tan-diary")
	lunarReady(p)
	give(p, fxCowhide, 3)
	give(p, fxAstralRune, 2)
	give(p, fxNatureRune, 1)
	give(p, fxFireRune, 5)
	castLunarSpell(c, p, "Tan Leather")
	if asked == nil || asked.Diary != "fremennik" || asked.Tier != "hard" || asked.Player != p {
		t.Errorf("diary query = %+v, want fremennik/hard for the player", asked)
	}
	if !hasMessage(sess, diaryMessage) {
		t.Errorf("messages = %v, want the diary line", sess.messages)
	}
	if got := p.Inventory().GetAmount(fxLeather); got != 0 {
		t.Errorf("leather = %d, want 0 (gate failed closed)", got)
	}
	if got := p.Inventory().GetAmount(fxAstralRune); got != 2 {
		t.Errorf("astral runes = %d, want 2 (unspent)", got)
	}
}

func TestTanLeatherConversions(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	c.emit = func(name string, payload any) {
		if name == crafting.DiaryCompleteEventName {
			if req, ok := payload.(*crafting.DiaryCompleteRequest); ok {
				req.Complete = true
			}
		}
	}
	p, _ := newTestPlayer("tan")
	lunarReady(p)
	give(p, fxCowhide, 2)
	give(p, fxSnakeHide, 1)
	give(p, fxSnakeHide3, 1)
	give(p, fxGreenHide, 2)
	give(p, fxAstralRune, 2)
	give(p, fxNatureRune, 1)
	give(p, fxFireRune, 5)
	castLunarSpell(c, p, "Tan Leather")
	// Batch 5 in slot order: 2 cowhide, snake hide,
	// snake hide (3), 1 green dragonhide.
	if got := p.Inventory().GetAmount(fxLeather); got != 2 {
		t.Errorf("leather = %d, want 2", got)
	}
	if got := p.Inventory().GetAmount(fxSnakeskin); got != 2 {
		t.Errorf("snakeskin = %d, want 2", got)
	}
	if got := p.Inventory().GetAmount(fxGreenLeather); got != 1 {
		t.Errorf("green dragon leather = %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(fxGreenHide); got != 1 {
		t.Errorf("green dragonhide = %d, want 1 (batch spent)", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != 0 {
		t.Errorf("crafting xp = %d, want 0 (Tan Leather pays none)", got)
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 81 {
		t.Errorf("magic xp = %d, want 81", got)
	}
}

func TestSuperglassMake(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock) // rand 0.99: no bonus glass
	p, _ := newTestPlayer("glass")
	lunarReady(p)
	give(p, fxSand, 3)
	give(p, fxSodaAsh, 2)
	give(p, fxSeaweed, 1)
	give(p, fxAstralRune, 2)
	give(p, fxFireRune, 6)
	give(p, fxAirRune, 10)
	castLunarSpell(c, p, "Superglass Make")
	if got := p.Inventory().GetAmount(fxGlass); got != 3 {
		t.Errorf("molten glass = %d, want 3", got)
	}
	if got := p.Inventory().GetAmount(fxSand); got != 0 {
		t.Errorf("sand = %d, want 0", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != 30 {
		t.Errorf("crafting xp = %d, want 30 (3 sand x 10)", got)
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 78 {
		t.Errorf("magic xp = %d, want 78", got)
	}
}

func TestSuperglassGiantSeaweedBonus(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	c.randFloat = func() float64 { return 0 } // every roll bonuses
	p, _ := newTestPlayer("glass-bonus")
	lunarReady(p)
	give(p, fxSand, 4)
	give(p, fxGiantSeaweed, 1)
	give(p, fxAstralRune, 2)
	give(p, fxFireRune, 6)
	give(p, fxAirRune, 10)
	castLunarSpell(c, p, "Superglass Make")
	// The giant seaweed matches min(6, 4) = 4 sand, each
	// doubling: 8 glass, 40 Crafting XP.
	if got := p.Inventory().GetAmount(fxGlass); got != 8 {
		t.Errorf("molten glass = %d, want 8", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != 40 {
		t.Errorf("crafting xp = %d, want 40", got)
	}
}

func TestSuperglassOverflowDrops(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	c.randFloat = func() float64 { return 0 } // every roll bonuses: 12 glass from 6 sand
	var dropped []game.Item
	old := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, player *game.Player) {
		dropped = append(dropped, item)
	}
	t.Cleanup(func() { game.Hooks.DropGroundItem = old })
	p, _ := newTestPlayer("glass-overflow")
	lunarReady(p)
	give(p, fxSand, 6)
	give(p, fxGiantSeaweed, 1)
	give(p, fxAstralRune, 2)
	give(p, fxFireRune, 6)
	give(p, fxAirRune, 10)
	// Fill the rest of the inventory. Buckets of sand do
	// not stack, so the cast empties ten slots (6 sand,
	// the giant seaweed, three rune stacks): ten of the
	// twelve non-stackable glass fit and two drop.
	for id := 30000; p.Inventory().GetFreeSlots() > 0; id++ {
		p.Inventory().SetItem(p.Inventory().GetEmptySlot(), game.NewItem(id, 1))
	}
	castLunarSpell(c, p, "Superglass Make")
	if got := p.Inventory().GetAmount(fxGlass); got != 10 {
		t.Errorf("molten glass = %d, want 10 (the freed slots)", got)
	}
	droppedTotal := 0
	for _, item := range dropped {
		if item.ID() != fxGlass {
			t.Errorf("dropped item %d, want molten glass", item.ID())
		}
		droppedTotal += item.Amount()
	}
	if droppedTotal != 2 {
		t.Errorf("dropped glass = %d, want 2", droppedTotal)
	}
}

func TestSuperglassNoMaterials(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	p, sess := newTestPlayer("glass-none")
	lunarReady(p)
	give(p, fxSand, 3)
	castLunarSpell(c, p, "Superglass Make")
	if !hasMessage(sess, "You need both bucket of sand and soda ash to make glass.") {
		t.Errorf("messages = %v, want the none line", sess.messages)
	}
}

func TestLunarQueueCastsWhenCooldownEnds(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	p, _ := newTestPlayer("queue")
	lunarReady(p)
	give(p, fxFlax, 12)
	give(p, fxAstralRune, 2)
	give(p, fxNatureRune, 4)
	give(p, fxAirRune, 10)
	castLunarSpell(c, p, "Spin Flax")
	if got := p.Inventory().GetAmount(fxBowString); got != 5 {
		t.Fatalf("first cast: bow strings = %d, want 5", got)
	}
	// Click again 2 ticks into the 5-tick cooldown: queued.
	clock.cycle = 102
	castLunarSpell(c, p, "Spin Flax")
	if got := p.Inventory().GetAmount(fxBowString); got != 5 {
		t.Errorf("queued click cast early: bow strings = %d, want 5", got)
	}
	if c.queued[p] == nil {
		t.Fatal("no queued cast")
	}
	driveTicks(c, clock, 103, 104)
	if got := p.Inventory().GetAmount(fxBowString); got != 5 {
		t.Errorf("before cooldown end: bow strings = %d, want 5", got)
	}
	driveTicks(c, clock, 105, 105)
	if got := p.Inventory().GetAmount(fxBowString); got != 10 {
		t.Errorf("at cooldown end: bow strings = %d, want 10", got)
	}
	if c.queued[p] != nil {
		t.Error("queued cast survived firing")
	}
}

func TestLunarQueueDroppedByInterface(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	p, sess := newTestPlayer("queue-drop")
	lunarReady(p)
	give(p, fxFlax, 12)
	give(p, fxAstralRune, 2)
	give(p, fxNatureRune, 4)
	give(p, fxAirRune, 10)
	castLunarSpell(c, p, "Spin Flax")
	clock.cycle = 101
	castLunarSpell(c, p, "Spin Flax")
	if c.queued[p] == nil {
		t.Fatal("no queued cast")
	}
	sess.interruptible = true
	driveTicks(c, clock, 102, 110)
	if got := p.Inventory().GetAmount(fxBowString); got != 5 {
		t.Errorf("bow strings = %d, want 5 (queued cast dropped)", got)
	}
}

func TestLunarQueueReplacedByLaterClick(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	c.emit = func(name string, payload any) {
		if name == crafting.DiaryCompleteEventName {
			if req, ok := payload.(*crafting.DiaryCompleteRequest); ok {
				req.Complete = true
			}
		}
	}
	p, _ := newTestPlayer("queue-replace")
	lunarReady(p)
	give(p, fxFlax, 10)
	give(p, fxCowhide, 6)
	give(p, fxAstralRune, 5)
	give(p, fxNatureRune, 5)
	give(p, fxAirRune, 10)
	give(p, fxFireRune, 10)
	// Both spells cast at 100: Spin Flax cools down until
	// 105, Tan Leather until 103.
	castLunarSpell(c, p, "Spin Flax")
	castLunarSpell(c, p, "Tan Leather")
	if got := p.Inventory().GetAmount(fxLeather); got != 5 {
		t.Fatalf("leather = %d, want 5", got)
	}
	// Queue Spin Flax at 101, then replace it with Tan
	// Leather: one waits at a time, and the later click
	// wins (Lunar.CraftingSpells.js queueCast).
	clock.cycle = 101
	castLunarSpell(c, p, "Spin Flax")
	if c.queued[p] == nil || c.queued[p].spell.name != "Spin Flax" {
		t.Fatalf("queued = %+v, want Spin Flax", c.queued[p])
	}
	castLunarSpell(c, p, "Tan Leather")
	if c.queued[p] == nil || c.queued[p].spell.name != "Tan Leather" {
		t.Fatalf("queued = %+v, want Tan Leather (replaced)", c.queued[p])
	}
	// Tan Leather fires when the scheduled task runs
	// (the Spin Flax cooldown end, 105 — the replacement
	// rides the first cast's task); the replaced Spin
	// Flax never casts.
	driveTicks(c, clock, 102, 110)
	if got := p.Inventory().GetAmount(fxLeather); got != 6 {
		t.Errorf("leather = %d, want 6 (queued Tan Leather cast)", got)
	}
	if got := p.Inventory().GetAmount(fxBowString); got != 5 {
		t.Errorf("bow strings = %d, want 5 (replaced Spin Flax never cast)", got)
	}
}

func TestCraftingMembersGate(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	c.membersWorld = false
	p, sess := newTestPlayer("members")
	lunarReady(p)
	give(p, fxFlax, 5)
	give(p, fxAstralRune, 1)
	give(p, fxNatureRune, 2)
	give(p, fxAirRune, 5)
	castLunarSpell(c, p, "Spin Flax")
	if !hasMessage(sess, "members' world") {
		t.Errorf("messages = %v, want the members line", sess.messages)
	}
	if got := p.Inventory().GetAmount(fxBowString); got != 0 {
		t.Errorf("bow strings = %d, want 0", got)
	}
}

// TestCraftingPluginShape: the registered plugin value
// carries the TS name/description/members.
func TestCraftingPluginShape(t *testing.T) {
	if Plugin.Name != "CraftingSpells" || !Plugin.Members {
		t.Errorf("plugin = %q members %v, want CraftingSpells/true", Plugin.Name, Plugin.Members)
	}
	if Plugin.Description != "Spells that make crafting materials: Lunar Spin Flax, Tan Leather and Superglass Make, and Charge Orb on the obelisks." {
		t.Errorf("description = %q", Plugin.Description)
	}
}
