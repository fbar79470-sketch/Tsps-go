// BoltEnchanting tests (fixtures only, no live server,
// plus the real-cache table validation).
package boltenchanting

import (
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- fixtures ----

const (
	fxAirRune    = 556
	fxWaterRune  = 555
	fxEarthRune  = 557
	fxFireRune   = 554
	fxMindRune   = 558
	fxCosmicRune = 564
	fxNatureRune = 561
	fxBloodRune  = 565
	fxLawRune    = 563
	fxSoulRune   = 566
	fxDeathRune  = 560

	fxOpalBolts        = 879
	fxOpalBoltsE       = 9236
	fxOpalDragonBolts  = 21955
	fxOpalDragonBoltsE = 21932
	fxSapphireBolts    = 9337
	fxSapphireBoltsE   = 9240
	fxRubyBolts        = 9339
	fxRubyBoltsE       = 9242
	fxOnyxBolts        = 9342
	fxOnyxBoltsE       = 9245
	fxCoins            = 995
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
	messages []string
	typed    [][3]any // chatType, message, from
	sounds   []int
	menu     *game.CreationMenu
	menus    int
	closed   int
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
	s.typed = append(s.typed, [3]any{chatType, message, from})
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendCreationMenu(menu *game.CreationMenu, itemName func(id int) string, lastItem int, hasLastItem bool) {
	s.menu = menu
	s.menus++
}
func (s *fakeSession) CloseCreationMenu() { s.closed++ }

var _ game.CreationMenuSender = (*fakeSession)(nil)

// testClock is a settable cycle source.
type testClock struct{ cycle int64 }

func newTestBolter(clock *testClock) *bolter {
	b := newBolter()
	b.cycleFunc = func() int64 { return clock.cycle }
	b.tasks = game.NewTaskManager()
	return b
}

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	names := map[int]string{
		fxAirRune: "Air rune", fxWaterRune: "Water rune", fxEarthRune: "Earth rune",
		fxFireRune: "Fire rune", fxMindRune: "Mind rune", fxCosmicRune: "Cosmic rune",
		fxNatureRune: "Nature rune", fxBloodRune: "Blood rune", fxLawRune: "Law rune",
		fxSoulRune: "Soul rune", fxDeathRune: "Death rune",
		fxOpalBolts: "Opal bolts", fxOpalBoltsE: "Opal bolts (e)",
		fxOpalDragonBolts: "Opal dragon bolts", fxOpalDragonBoltsE: "Opal dragon bolts (e)",
		fxSapphireBolts: "Sapphire bolts", fxSapphireBoltsE: "Sapphire bolts (e)",
		fxRubyBolts: "Ruby bolts", fxRubyBoltsE: "Ruby bolts (e)",
		fxOnyxBolts: "Onyx bolts", fxOnyxBoltsE: "Onyx bolts (e)",
		fxCoins: "Coins",
	}
	stackable := map[int]bool{fxCoins: true}
	for _, gem := range gemRows {
		for _, r := range gem.runes {
			stackable[r[0]] = true
		}
		for _, pair := range gem.bolts {
			stackable[pair[0]] = true
			stackable[pair[1]] = true
		}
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

// castSpell clicks the spellbook entry, returning the
// event for Handled checks.
func castSpell(b *bolter, p *game.Player, name string) *plugins.SpellCastEvent {
	ev := &plugins.SpellCastEvent{Player: p, SpellName: name, OpID: 1}
	b.castBoltEnchantments(ev)
	return ev
}

// driveTicks runs processTick for cycles from..to
// inclusive (the enchantjewellery driveTicks shape).
func driveTicks(b *bolter, clock *testClock, from, to int64) {
	for cycle := from; cycle <= to; cycle++ {
		clock.cycle = cycle
		b.processTick(cycle)
	}
}

// ---- the table (every row) ----

func TestBoltTableRows(t *testing.T) {
	want := []struct {
		gem   string
		level int
		xp    float64
		runes [][2]int
		bolts [][2]int
	}{
		{"Opal", 4, 9, [][2]int{{556, 2}, {564, 1}}, [][2]int{{879, 9236}, {21955, 21932}}},
		{"Sapphire", 7, 17.5, [][2]int{{555, 1}, {564, 1}, {558, 1}}, [][2]int{{9337, 9240}, {21963, 21940}}},
		{"Jade", 14, 19, [][2]int{{557, 2}, {564, 1}}, [][2]int{{9335, 9237}, {21957, 21934}}},
		{"Pearl", 24, 29.5, [][2]int{{555, 2}, {564, 1}}, [][2]int{{880, 9238}, {21959, 21936}}},
		{"Emerald", 27, 37, [][2]int{{556, 3}, {564, 1}, {561, 1}}, [][2]int{{9338, 9241}, {21965, 21942}}},
		{"Red Topaz", 29, 33, [][2]int{{554, 2}, {564, 1}}, [][2]int{{9336, 9239}, {21961, 21938}}},
		{"Ruby", 49, 59, [][2]int{{554, 5}, {565, 1}, {564, 1}}, [][2]int{{9339, 9242}, {21967, 21944}}},
		{"Diamond", 57, 67, [][2]int{{557, 10}, {564, 1}, {563, 2}}, [][2]int{{9340, 9243}, {21969, 21946}, {34690, 34696}}},
		{"Dragonstone", 68, 78, [][2]int{{557, 15}, {564, 1}, {566, 1}}, [][2]int{{9341, 9244}, {21971, 21948}}},
		{"Onyx", 87, 97, [][2]int{{554, 20}, {564, 1}, {560, 1}}, [][2]int{{9342, 9245}, {21973, 21950}, {34702, 34708}}},
	}
	if len(gemRows) != len(want) {
		t.Fatalf("gemRows = %d rows, want %d", len(gemRows), len(want))
	}
	totalRecipes := 0
	for i, w := range want {
		gem := &gemRows[i]
		if gem.gem != w.gem || gem.level != w.level || gem.xp != w.xp {
			t.Errorf("row %d: got %+v, want %q level %d xp %v", i, gem, w.gem, w.level, w.xp)
		}
		if len(gem.runes) != len(w.runes) {
			t.Errorf("%s: runes = %v, want %v", w.gem, gem.runes, w.runes)
		} else {
			for j, r := range w.runes {
				if gem.runes[j] != r {
					t.Errorf("%s: rune %d = %v, want %v", w.gem, j, gem.runes[j], r)
				}
			}
		}
		if len(gem.bolts) != len(w.bolts) {
			t.Errorf("%s: bolts = %v, want %v", w.gem, gem.bolts, w.bolts)
		} else {
			for j, pair := range w.bolts {
				if gem.bolts[j] != pair {
					t.Errorf("%s: bolt pair %d = %v, want %v", w.gem, j, gem.bolts[j], pair)
				}
			}
		}
		totalRecipes += len(w.bolts)
	}
	if len(boltRecipes) != totalRecipes {
		t.Errorf("boltRecipes = %d, want %d", len(boltRecipes), totalRecipes)
	}
	// The flattened order is gem order, then bolt order,
	// and every output resolves back to its recipe.
	for _, recipe := range boltRecipes {
		if got := recipeForOutput(recipe.outputID); got != recipe {
			t.Errorf("recipeForOutput(%d) did not resolve to its recipe", recipe.outputID)
		}
		if recipe.level != recipe.gem.level {
			t.Errorf("recipe %d->%d: level %d, want gem level %d", recipe.inputID, recipe.outputID, recipe.level, recipe.gem.level)
		}
	}
	if boltRecipes[0].inputID != 879 || boltRecipes[len(boltRecipes)-1].outputID != 34708 {
		t.Errorf("recipe order ends = %d..%d, want 879..34708", boltRecipes[0].inputID, boltRecipes[len(boltRecipes)-1].outputID)
	}
	if recipeForOutput(995) != nil {
		t.Error("recipeForOutput(coins) != nil")
	}
}

// TestBoltTableRealCache validates the transcribed ids
// against the real rev-242 cache: the spell widget, every
// item's display name, and the cache's spell level (the
// cache lists no runes for this spell — the per-gem rune
// costs are the plugin data's).
func TestBoltTableRealCache(t *testing.T) {
	defs := loadRealDefs(t)
	ref, ok := defs.GetSpellByName(spellName)
	if !ok {
		t.Fatalf("GetSpellByName(%q) not found", spellName)
	}
	if ref.WidgetID != spellWidgetID {
		t.Errorf("spell widget = %d, want %d", ref.WidgetID, spellWidgetID)
	}
	if req, ok := defs.GetSpellRequirements(spellName); !ok || req.Level != 4 {
		t.Errorf("cache spell level = %d (ok %v), want 4 (the Opal row)", req.Level, ok)
	}
	wantNames := map[int]string{
		879: "Opal bolts", 9236: "Opal bolts (e)", 21955: "Opal dragon bolts", 21932: "Opal dragon bolts (e)",
		9337: "Sapphire bolts", 9240: "Sapphire bolts (e)", 21963: "Sapphire dragon bolts", 21940: "Sapphire dragon bolts (e)",
		9335: "Jade bolts", 9237: "Jade bolts (e)", 21957: "Jade dragon bolts", 21934: "Jade dragon bolts (e)",
		880: "Pearl bolts", 9238: "Pearl bolts (e)", 21959: "Pearl dragon bolts", 21936: "Pearl dragon bolts (e)",
		9338: "Emerald bolts", 9241: "Emerald bolts (e)", 21965: "Emerald dragon bolts", 21942: "Emerald dragon bolts (e)",
		9336: "Topaz bolts", 9239: "Topaz bolts (e)", 21961: "Topaz dragon bolts", 21938: "Topaz dragon bolts (e)",
		9339: "Ruby bolts", 9242: "Ruby bolts (e)", 21967: "Ruby dragon bolts", 21944: "Ruby dragon bolts (e)",
		9340: "Diamond bolts", 9243: "Diamond bolts (e)", 21969: "Diamond dragon bolts", 21946: "Diamond dragon bolts (e)",
		34690: "Diamond ascension bolts", 34696: "Diamond ascension bolts (e)",
		9341: "Dragonstone bolts", 9244: "Dragonstone bolts (e)", 21971: "Dragonstone dragon bolts", 21948: "Dragonstone dragon bolts (e)",
		9342: "Onyx bolts", 9245: "Onyx bolts (e)", 21973: "Onyx dragon bolts", 21950: "Onyx dragon bolts (e)",
		34702: "Onyx ascension bolts", 34708: "Onyx ascension bolts (e)",
		554: "Fire rune", 555: "Water rune", 556: "Air rune", 557: "Earth rune", 558: "Mind rune",
		560: "Death rune", 561: "Nature rune", 563: "Law rune", 564: "Cosmic rune", 565: "Blood rune", 566: "Soul rune",
	}
	for id, want := range wantNames {
		item := defs.GetItem(id)
		if item == nil || item.Name != want {
			got := "<nil>"
			if item != nil {
				got = item.Name
			}
			t.Errorf("item %d name = %q, want %q", id, got, want)
		}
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

// ---- the handler and menu ----

func TestBoltHandlerClaimsOnlyItsSpell(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, _ := newTestPlayer("claim")
	setLevel(p, game.SkillMagic, 99)
	if ev := castSpell(b, p, "Wind Strike"); ev.Handled {
		t.Error("Wind Strike click was claimed")
	}
	ev := castSpell(b, p, "  crossbow bolt enchantments ")
	if !ev.Handled {
		t.Error("Crossbow Bolt Enchantments click was not claimed")
	}
}

func TestBoltHandlerWrongBookClaimsButDoesNothing(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, sess := newTestPlayer("book")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 10)
	p.SetSpellbook(game.SpellbookLunar)
	ev := castSpell(b, p, spellName)
	if !ev.Handled {
		t.Error("wrong-book click was not claimed (TS claims before the book check)")
	}
	if sess.menus != 0 || len(sess.messages) != 0 {
		t.Errorf("wrong-book click opened %d menus / sent %v, want silence", sess.menus, sess.messages)
	}
}

func TestBoltHandlerNoBolts(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, sess := newTestPlayer("nobolts")
	setLevel(p, game.SkillMagic, 99)
	castSpell(b, p, spellName)
	if !hasMessage(sess, noBoltsMessage) {
		t.Errorf("messages = %v, want %q", sess.messages, noBoltsMessage)
	}
	if sess.menus != 0 {
		t.Errorf("menus = %d, want 0", sess.menus)
	}
}

func TestBoltHandlerLevelShortOfEveryBolt(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, sess := newTestPlayer("lowlevel")
	setLevel(p, game.SkillMagic, 10)
	give(p, fxRubyBolts, 10) // level 49
	give(p, fxOnyxBolts, 10) // level 87
	castSpell(b, p, spellName)
	if !hasMessage(sess, "You need a Magic level of 49 to cast this spell.") {
		t.Errorf("messages = %v, want the lowest carried level (49)", sess.messages)
	}
	if sess.menus != 0 {
		t.Errorf("menus = %d, want 0", sess.menus)
	}
}

func TestBoltMenuOffersCarriedInLevelChoices(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, sess := newTestPlayer("menu")
	setLevel(p, game.SkillMagic, 30)
	give(p, fxOpalBolts, 25)
	give(p, fxOpalDragonBolts, 5)
	give(p, fxRubyBolts, 10) // level 49: not offered at 30
	castSpell(b, p, spellName)
	if sess.menu == nil {
		t.Fatal("no menu opened")
	}
	if sess.menu.Title() != menuTitle {
		t.Errorf("menu title = %q, want %q", sess.menu.Title(), menuTitle)
	}
	items := sess.menu.Items()
	if len(items) != 2 || items[0] != fxOpalBoltsE || items[1] != fxOpalDragonBoltsE {
		t.Errorf("menu items = %v, want [%d %d]", items, fxOpalBoltsE, fxOpalDragonBoltsE)
	}
	opts := sess.menu.Options()
	if opts.Mode != menuMode {
		t.Errorf("menu mode = %d, want %d", opts.Mode, menuMode)
	}
	if opts.MaxAmount == nil || *opts.MaxAmount != maxSets {
		t.Errorf("menu maxAmount = %v, want %d", opts.MaxAmount, maxSets)
	}
}

// ---- one cast ----

func TestBoltCastOnceHappyPath(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, sess := newTestPlayer("cast")
	setLevel(p, game.SkillMagic, 7)
	give(p, fxSapphireBolts, 25)
	give(p, fxWaterRune, 1)
	give(p, fxCosmicRune, 1)
	give(p, fxMindRune, 1)
	recipe := recipeForOutput(fxSapphireBoltsE)
	if !b.castOnce(p, recipe) {
		t.Fatal("castOnce = false, want true")
	}
	if got := p.Inventory().GetAmount(fxSapphireBolts); got != 15 {
		t.Errorf("sapphire bolts = %d, want 15 (25-10)", got)
	}
	if got := p.Inventory().GetAmount(fxSapphireBoltsE); got != 10 {
		t.Errorf("sapphire bolts (e) = %d, want 10", got)
	}
	if got := p.Inventory().GetAmount(fxWaterRune); got != 0 {
		t.Errorf("water runes = %d, want 0", got)
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 17 {
		t.Errorf("magic xp = %d, want 17 (17.5 truncated)", got)
	}
	foundSpam := false
	for _, typed := range sess.typed {
		if typed[0] == spamChatType && typed[1] == successMessage {
			foundSpam = true
		}
	}
	if !foundSpam {
		t.Errorf("typed messages = %v, want the spam success line", sess.typed)
	}
	if len(sess.sounds) != 1 || sess.sounds[0] != castSound {
		t.Errorf("sounds = %v, want [%d]", sess.sounds, castSound)
	}
}

func TestBoltCastOncePartialSet(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, _ := newTestPlayer("partial")
	setLevel(p, game.SkillMagic, 4)
	give(p, fxOpalBolts, 3)
	give(p, fxAirRune, 2)
	give(p, fxCosmicRune, 1)
	if !b.castOnce(p, recipeForOutput(fxOpalBoltsE)) {
		t.Fatal("castOnce = false, want true")
	}
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 3 {
		t.Errorf("opal bolts (e) = %d, want 3", got)
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 9 {
		t.Errorf("magic xp = %d, want 9", got)
	}
}

func TestBoltCastOnceRefusals(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	recipe := recipeForOutput(fxOpalBoltsE)

	// No bolts.
	p, _ := newTestPlayer("refuse-nobolts")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxAirRune, 2)
	give(p, fxCosmicRune, 1)
	if b.castOnce(p, recipe) {
		t.Error("castOnce with no bolts = true")
	}

	// Missing runes: the canCast message, nothing spent.
	p, sess := newTestPlayer("refuse-runes")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 10)
	if b.castOnce(p, recipe) {
		t.Error("castOnce with no runes = true")
	}
	if !hasMessage(sess, "You do not have enough") {
		t.Errorf("messages = %v, want the missing-runes line", sess.messages)
	}
	if got := p.Inventory().GetAmount(fxOpalBolts); got != 10 {
		t.Errorf("opal bolts = %d, want 10 (unspent)", got)
	}

	// Level short (direct castOnce; the menu would not
	// offer it, but the cast still refuses).
	p, sess = newTestPlayer("refuse-level")
	setLevel(p, game.SkillMagic, 3)
	give(p, fxOpalBolts, 10)
	give(p, fxAirRune, 2)
	give(p, fxCosmicRune, 1)
	if b.castOnce(p, recipe) {
		t.Error("castOnce below level 4 = true")
	}
	if !hasMessage(sess, "You need a Magic level of 4 to cast this spell.") {
		t.Errorf("messages = %v, want the level line", sess.messages)
	}
}

func TestBoltCastOnceNoRoom(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, sess := newTestPlayer("noroom")
	setLevel(p, game.SkillMagic, 99)
	// Fill every slot: bolts + runes + coins in one slot,
	// distinct filler stacks elsewhere. Use 25 bolts so
	// the cast takes 10 and the bolt slot stays occupied.
	give(p, fxOpalBolts, 25)
	give(p, fxAirRune, 2)
	give(p, fxCosmicRune, 1)
	// 25 more slots of distinct non-stackable filler ids.
	for id := 20000; p.Inventory().GetFreeSlots() > 0; id++ {
		p.Inventory().SetItem(p.Inventory().GetEmptySlot(), game.NewItem(id, 1))
	}
	if b.castOnce(p, recipeForOutput(fxOpalBoltsE)) {
		t.Error("castOnce with a full inventory = true")
	}
	if !hasMessage(sess, inventorySpaceMessage) {
		t.Errorf("messages = %v, want %q", sess.messages, inventorySpaceMessage)
	}
	if got := p.Inventory().GetAmount(fxAirRune); got != 2 {
		t.Errorf("air runes = %d, want 2 (the room refusal precedes the spend)", got)
	}
}

func TestBoltCastOnceRoomWhenAllTaken(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, _ := newTestPlayer("roomall")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 10)
	give(p, fxAirRune, 2)
	give(p, fxCosmicRune, 1)
	for id := 20000; p.Inventory().GetFreeSlots() > 0; id++ {
		p.Inventory().SetItem(p.Inventory().GetEmptySlot(), game.NewItem(id, 1))
	}
	// Full, but the cast takes all 10 bolts, freeing the
	// slot for the enchanted stack.
	if !b.castOnce(p, recipeForOutput(fxOpalBoltsE)) {
		t.Error("castOnce taking every bolt in a full inventory = false")
	}
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 10 {
		t.Errorf("opal bolts (e) = %d, want 10", got)
	}
}

func TestBoltMembersGate(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	b.membersWorld = false
	p, sess := newTestPlayer("members")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 10)
	give(p, fxAirRune, 2)
	give(p, fxCosmicRune, 1)
	if b.castOnce(p, recipeForOutput(fxOpalBoltsE)) {
		t.Error("castOnce on a free world = true")
	}
	if !hasMessage(sess, "members' world") {
		t.Errorf("messages = %v, want the members line", sess.messages)
	}
}

// ---- the set loop ----

func TestBoltSetLoopTiming(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, _ := newTestPlayer("loop")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 100)
	give(p, fxAirRune, 20)
	give(p, fxCosmicRune, 10)
	b.startEnchanting(p, recipeForOutput(fxOpalBoltsE), 3)
	// First set cast immediately.
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 10 {
		t.Fatalf("after start: (e) = %d, want 10", got)
	}
	if b.sessionFor(p) == nil {
		t.Fatal("no session after start with sets remaining")
	}
	// Tick 101: nothing (second cast is at +2).
	driveTicks(b, clock, 101, 101)
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 10 {
		t.Errorf("at 101: (e) = %d, want 10", got)
	}
	// Tick 102: second set.
	driveTicks(b, clock, 102, 102)
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 20 {
		t.Errorf("at 102: (e) = %d, want 20", got)
	}
	// Ticks 103-104: nothing (third set is +3 after 102).
	driveTicks(b, clock, 103, 104)
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 20 {
		t.Errorf("at 104: (e) = %d, want 20", got)
	}
	// Tick 105: third set, loop ends.
	driveTicks(b, clock, 105, 105)
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 30 {
		t.Errorf("at 105: (e) = %d, want 30", got)
	}
	if b.sessionFor(p) != nil {
		t.Error("session still running after the last set")
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 27 {
		t.Errorf("magic xp = %d, want 27 (3 sets x 9)", got)
	}
}

func TestBoltSetLoopStopsWhenBoltsRunOut(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, _ := newTestPlayer("runout")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 15)
	give(p, fxAirRune, 20)
	give(p, fxCosmicRune, 10)
	b.startEnchanting(p, recipeForOutput(fxOpalBoltsE), 10)
	driveTicks(b, clock, 101, 120)
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 15 {
		t.Errorf("(e) = %d, want 15 (10 + 5)", got)
	}
	if b.sessionFor(p) != nil {
		t.Error("session still running with no bolts left")
	}
}

func TestBoltSetLoopStopsWhenRunesRunOut(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, _ := newTestPlayer("runesout")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 100)
	give(p, fxAirRune, 2) // one cast only
	give(p, fxCosmicRune, 1)
	b.startEnchanting(p, recipeForOutput(fxOpalBoltsE), 5)
	driveTicks(b, clock, 101, 120)
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 10 {
		t.Errorf("(e) = %d, want 10 (one set)", got)
	}
	if b.sessionFor(p) != nil {
		t.Error("session still running with no runes left")
	}
}

func TestBoltMenuChoiceStartsLoop(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, sess := newTestPlayer("choice")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 30)
	give(p, fxAirRune, 10)
	give(p, fxCosmicRune, 5)
	castSpell(b, p, spellName)
	if sess.menu == nil {
		t.Fatal("no menu opened")
	}
	sess.menu.Execute(fxOpalBoltsE, 2)
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 10 {
		t.Fatalf("after choice: (e) = %d, want 10 (first set)", got)
	}
	driveTicks(b, clock, 101, 102)
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 20 {
		t.Errorf("after second cast: (e) = %d, want 20", got)
	}
	// An unoffered choice does nothing.
	sess.menu.Execute(fxRubyBoltsE, 5)
	if got := p.Inventory().GetAmount(fxRubyBoltsE); got != 0 {
		t.Errorf("unoffered choice produced %d ruby bolts (e)", got)
	}
}

func TestBoltNewCastStopsLoop(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, _ := newTestPlayer("restart")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 100)
	give(p, fxAirRune, 20)
	give(p, fxCosmicRune, 10)
	b.startEnchanting(p, recipeForOutput(fxOpalBoltsE), 5)
	if b.sessionFor(p) == nil {
		t.Fatal("no session")
	}
	// Clicking the spell again stops the loop and opens
	// the menu instead.
	castSpell(b, p, spellName)
	if b.sessionFor(p) != nil {
		t.Error("session survived a fresh spell click")
	}
}

func TestBoltLoopStopsOnDeath(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, _ := newTestPlayer("death")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 100)
	give(p, fxAirRune, 20)
	give(p, fxCosmicRune, 10)
	b.startEnchanting(p, recipeForOutput(fxOpalBoltsE), 5)
	setLevel(p, game.SkillHitpoints, 0)
	driveTicks(b, clock, 101, 110)
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 10 {
		t.Errorf("(e) = %d, want 10 (loop stopped at death)", got)
	}
	if b.sessionFor(p) != nil {
		t.Error("session survived death")
	}
}

func TestBoltSetsClamp(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, _ := newTestPlayer("clamp")
	setLevel(p, game.SkillMagic, 99)
	give(p, fxOpalBolts, 1000)
	give(p, fxAirRune, 100)
	give(p, fxCosmicRune, 50)
	b.startEnchanting(p, recipeForOutput(fxOpalBoltsE), 99)
	driveTicks(b, clock, 101, 300)
	if got := p.Inventory().GetAmount(fxOpalBoltsE); got != 100 {
		t.Errorf("(e) = %d, want 100 (10 sets clamped)", got)
	}
	// Zero and negative sets cast nothing.
	p2, _ := newTestPlayer("clamp0")
	setLevel(p2, game.SkillMagic, 99)
	give(p2, fxOpalBolts, 100)
	give(p2, fxAirRune, 100)
	give(p2, fxCosmicRune, 50)
	b.startEnchanting(p2, recipeForOutput(fxOpalBoltsE), 0)
	b.startEnchanting(p2, recipeForOutput(fxOpalBoltsE), -3)
	if got := p2.Inventory().GetAmount(fxOpalBoltsE); got != 0 {
		t.Errorf("zero/negative sets produced %d", got)
	}
}

// TestBoltPluginShape: the registered plugin value carries
// the TS name/description/members.
func TestBoltPluginShape(t *testing.T) {
	if Plugin.Name != "BoltEnchanting" || !Plugin.Members {
		t.Errorf("plugin = %q members %v, want BoltEnchanting/true", Plugin.Name, Plugin.Members)
	}
	if Plugin.Description != "The Enchant Crossbow Bolt spell, which enchants gem bolts ten at a time from the spellbook." {
		t.Errorf("description = %q", Plugin.Description)
	}
}
