// Lunar tests (fixtures only, no live server).
package lunar

import (
	"strings"
	"sync"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// ---- fixtures ----

// installSpellsOnce installs the standard spell table (the
// production boot wiring's InstallStandardSpells) once for
// the Lunar tests: the Vengeance utility spells only exist
// after registration, and test binaries never boot. The
// spellwiring_test.go precedent installs it the same way.
var installSpellsOnce sync.Once

func installLunarSpells() {
	installSpellsOnce.Do(game.InstallStandardSpells)
}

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
	messages   []string
	scripts    [][2]int // script id, first int arg
	sounds     []int
	magicTabs  []int
	tabMounts  [][2]int // tab id, interface id
	varps      map[int]int
	varbits    map[int]int
	magicTabID int
}

func (s *fakeSession) SendPacket(packet []byte) {}
func (s *fakeSession) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
}
func (s *fakeSession) SendDestination(x, y int) {}
func (s *fakeSession) SendVarp(id, value int) {
	if s.varps == nil {
		s.varps = make(map[int]int)
	}
	s.varps[id] = value
}
func (s *fakeSession) FlushTick(cycle int64) error   { return nil }
func (s *fakeSession) Close(code int, reason string) {}
func (s *fakeSession) IsOpen() bool                  { return true }
func (s *fakeSession) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendClientScript(scriptID int, args ...game.ClientScriptArg) {
	first := 0
	if len(args) > 0 {
		first = args[0].IntValue()
	}
	s.scripts = append(s.scripts, [2]int{scriptID, first})
}
func (s *fakeSession) SendMagicTabInterface(interfaceID int) {
	s.magicTabs = append(s.magicTabs, interfaceID)
}
func (s *fakeSession) SendTabInterface(tabID, interfaceID int) {
	s.tabMounts = append(s.tabMounts, [2]int{tabID, interfaceID})
}
func (s *fakeSession) GetVarbit(id int) int {
	if s.varbits == nil {
		return 0
	}
	return s.varbits[id]
}
func (s *fakeSession) SendInterface(id int)  {}
func (s *fakeSession) CloseInterface(id int) {}

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	p.SetItemDefinitions(fakeItemDefs{
		names: map[int]string{
			runeAstral: "Astral rune", runeFire: "Fire rune",
			runeWater: "Water rune", runeAir: "Air rune",
			runeEarth: "Earth rune", runeMind: "Mind rune",
			runeBody: "Body rune", runeDeath: "Death rune",
			runeNature: "Nature rune", runeLaw: "Law rune",
			runeCosmic: "Cosmic rune", runeBlood: "Blood rune",
			995: "Coins",
		},
		stackable: map[int]bool{
			runeAstral: true, runeFire: true, runeWater: true,
			runeAir: true, runeEarth: true, runeMind: true,
			runeBody: true, runeDeath: true, runeNature: true,
			runeLaw: true, runeCosmic: true, runeBlood: true,
			995: true,
		},
	})
	setLevel(p, game.SkillHitpoints, 10)
	setLevel(p, game.SkillMagic, 99)
	setLevel(p, game.SkillDefence, 99)
	setLevel(p, game.SkillCooking, 99)
	setLevel(p, game.SkillCrafting, 99)
	p.SetSpellbook(game.SpellbookLunar)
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

func slotOf(p *game.Player, id int) int {
	for i, item := range p.Inventory().Items() {
		if item.IsValid() && item.ID() == id {
			return i
		}
	}
	return -1
}

func hasMessage(sess *fakeSession, want string) bool {
	for _, m := range sess.messages {
		if strings.Contains(m, want) {
			return true
		}
	}
	return false
}

func magicXP(p *game.Player) int { return p.Skills().Experience(game.SkillMagic) }

// testHooks is the emit-stub state newTestLunar returns
// alongside the instance: tests flip questComplete to
// answer "quest:is-complete" for dream_mentor, and
// shareValid to answer "potions:share" (Apply marks
// shareApplied).
type testHooks struct {
	questComplete bool
	shareValid    bool
	shareApplied  bool
}

// newTestLunar builds a lunar instance with a recording emit
// answering the two extension events the tests drive.
func newTestLunar() (*lunar, *testHooks) {
	l := newLunar()
	hooks := &testHooks{}
	l.emit = func(name string, payload any) {
		switch req := payload.(type) {
		case *QuestStateRequest:
			if name == "quest:is-complete" && req.Key == "dream_mentor" {
				req.Complete = hooks.questComplete
			}
		case *PotionShareRequest:
			if name == "potions:share" && hooks.shareValid {
				req.Valid = true
				req.Apply = func() { hooks.shareApplied = true }
			}
		}
	}
	return l, hooks
}

// driveTicks runs processTick for cycles from..to inclusive,
// the enchant driveTicks shape (tests set the clock, then
// drive).
func driveTicks(l *lunar, from, to int64) {
	for cycle := from; cycle <= to; cycle++ {
		l.processTick(cycle)
	}
}

// giveRunes gives the player the runes of spellName.
func giveRunes(p *game.Player, spell *lunarSpell) {
	for _, r := range spell.runes {
		give(p, r[0], r[1])
	}
}

func runesOf(p *game.Player, spell *lunarSpell) int {
	total := 0
	for _, r := range spell.runes {
		total += p.Inventory().GetAmount(r[0])
	}
	return total
}

// ---- the table (every row, cache-verified) ----

func TestLunarTableRows(t *testing.T) {
	want := []struct {
		name    string
		spellID int
		level   int
		xp      int
		runes   [][2]int
	}{
		{"Vengeance", 9136, 94, 112, [][2]int{{9075, 4}, {560, 2}, {557, 10}}},
		{"Dream", 14286978, 79, 82, [][2]int{{9075, 2}, {564, 1}, {559, 5}}},
		{"Heal Group", 14286996, 95, 124, [][2]int{{9075, 4}, {563, 6}, {565, 3}}},
		{"Spellbook Swap", 14286997, 96, 130, [][2]int{{9075, 3}, {564, 2}, {563, 1}}},
		{"Bake Pie", 14286958, 65, 60, [][2]int{{9075, 1}, {555, 4}, {554, 5}}},
		{"Humidify", 14286963, 68, 65, [][2]int{{9075, 1}, {555, 3}, {554, 1}}},
		{"Hunter Kit", 14286967, 71, 70, [][2]int{{9075, 2}, {557, 2}}},
		{"Magic Imbue", 14286981, 82, 86, [][2]int{{9075, 2}, {555, 7}, {554, 7}}},
		{"Astral Contact", 14286961, 67, 63, [][2]int{{9075, 1}, {564, 1}, {556, 2}}},
		{"String Jewellery", 14286979, 80, 83, [][2]int{{9075, 2}, {555, 5}, {557, 10}}},
		{"Energy Transfer", 14286992, 91, 100, [][2]int{{9075, 3}, {563, 2}, {561, 1}}},
		{"Heal Other", 14286993, 92, 101, [][2]int{{9075, 3}, {563, 3}, {565, 1}}},
		{"Stat Spy", 14286971, 75, 76, [][2]int{{9075, 2}, {564, 2}, {559, 5}}},
		{"Monster Examine", 14286960, 66, 61, [][2]int{{9075, 1}, {564, 1}, {558, 1}}},
		{"Plank Make", 14286986, 86, 90, [][2]int{{9075, 2}, {561, 1}, {557, 15}}},
		{"Stat Restore Pot Share", 14286980, 81, 84, [][2]int{{9075, 2}, {555, 10}, {557, 10}}},
		{"Boost Potion Share", 14286983, 84, 88, [][2]int{{9075, 3}, {555, 10}, {557, 12}}},
		{"Vengeance Other", 9135, 93, 108, [][2]int{{9075, 3}, {560, 2}, {557, 10}}},
	}
	if len(lunarSpells) != len(want) {
		t.Fatalf("lunarSpells = %d rows, want %d", len(lunarSpells), len(want))
	}
	for i, w := range want {
		spell := &lunarSpells[i]
		if spell.name != w.name || spell.spellID != w.spellID || spell.level != w.level || spell.xp != w.xp {
			t.Errorf("row %d: got %+v, want name %q id %d level %d xp %d",
				i, spell, w.name, w.spellID, w.level, w.xp)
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
	}
	// The "npc contact" alias resolves to Astral Contact.
	if got := spellFor("npc contact"); got == nil || got.name != "Astral Contact" {
		t.Errorf("spellFor(npc contact) = %v, want Astral Contact", got)
	}
	if got := spellFor("Moonclan Teleport"); got != nil {
		t.Errorf("spellFor(Moonclan Teleport) = %v, want nil (Worker T's spell)", got)
	}
}

// ---- routing ----

func TestHandleSelfCastRouting(t *testing.T) {
	installLunarSpells()
	l, _ := newTestLunar()
	p, _ := newTestPlayer("alice")
	// An unknown name is not claimed.
	if l.handleSelfCast(p, "wind strike") {
		t.Error("handleSelfCast(wind strike) = true, want false")
	}
	// A teleport name is not claimed here (Worker T's route).
	if l.handleSelfCast(p, "moonclan teleport") {
		t.Error("handleSelfCast(moonclan teleport) = true, want false")
	}
	// A Lunar self-cast with no runes is claimed (a refusal,
	// not a fall-through).
	if !l.handleSelfCast(p, "Humidify") {
		t.Error("handleSelfCast(Humidify) = false, want true (claimed refusal)")
	}
	// The game-side HandleSelfSpell route delegates to the
	// installed handler.
	game.RegisterLunarSelfCastHandler(l.handleSelfCast)
	defer game.RegisterLunarSelfCastHandler(nil)
	if !game.HandleSelfSpell(p, "humidify") {
		t.Error("HandleSelfSpell(humidify) = false, want true (delegated)")
	}
	if game.HandleSelfSpell(p, "wind strike") {
		t.Error("HandleSelfSpell(wind strike) = true, want false")
	}
	// The OnSpellCast hook claims the click with the op id.
	ev := &plugins.SpellCastEvent{Player: p, SpellName: "Humidify", OpID: 1}
	l.handleSpellCast(ev)
	if !ev.Handled {
		t.Error("handleSpellCast(Humidify) did not claim the click")
	}
}

// ---- Dream Mentor gate (fails closed) ----

func TestDreamMentorGateFailsClosed(t *testing.T) {
	l, hooks := newTestLunar()
	p, sess := newTestPlayer("alice")
	spell := spellFor("humidify")
	giveRunes(p, spell)
	if !l.handleSelfCast(p, "humidify") {
		t.Fatal("handleSelfCast(humidify) = false, want true (claimed refusal)")
	}
	if !hasMessage(sess, "You must have completed Dream Mentor to use this spell.") {
		t.Errorf("messages = %v, want the Dream Mentor refusal", sess.messages)
	}
	if got := runesOf(p, spell); got != 3+1+1 {
		t.Errorf("runes left = %d, want 5 (nothing consumed)", got)
	}
	// With the quest answered complete, the same cast pays.
	hooks.questComplete = true
	give(p, 1925, 1) // empty bucket, so Humidify has work
	if !l.handleSelfCast(p, "humidify") {
		t.Fatal("handleSelfCast(humidify) with quest complete = false")
	}
	if got := runesOf(p, spell); got != 0 {
		t.Errorf("runes left = %d, want 0 (cast paid)", got)
	}
}

// ---- self-casts ----

func TestHumidify(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, _ := newTestPlayer("alice")
	give(p, 1925, 1) // empty bucket
	give(p, 229, 2)  // empty vial x2
	spell := spellFor("humidify")
	giveRunes(p, spell)
	if !l.handleSelfCast(p, "humidify") {
		t.Fatal("handleSelfCast(humidify) = false")
	}
	if got := p.Inventory().GetAmount(1929); got != 1 {
		t.Errorf("filled buckets = %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(227); got != 2 {
		t.Errorf("filled vials = %d, want 2", got)
	}
	if got := runesOf(p, spell); got != 0 {
		t.Errorf("runes left = %d, want 0", got)
	}
	if got := magicXP(p); got != 65 {
		t.Errorf("magic XP = %d, want 65", got)
	}
}

func TestHumidifyNothingToFill(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, sess := newTestPlayer("alice")
	spell := spellFor("humidify")
	giveRunes(p, spell)
	l.handleSelfCast(p, "humidify")
	if !hasMessage(sess, "You do not have any containers that can be filled with water.") {
		t.Errorf("messages = %v, want the no-containers line", sess.messages)
	}
	if got := runesOf(p, spell); got != 5 {
		t.Errorf("runes left = %d, want 5 (nothing consumed)", got)
	}
}

func TestBakePieRepeat(t *testing.T) {
	l, _ := newTestLunar()
	p, _ := newTestPlayer("alice")
	give(p, 2321, 2) // uncooked redberry pie x2
	spell := spellFor("bake pie")
	giveRunes(p, spell)
	giveRunes(p, spell)
	if !l.handleSelfCast(p, "bake pie") {
		t.Fatal("handleSelfCast(bake pie) = false")
	}
	if got := p.Inventory().GetAmount(2325); got != 1 {
		t.Fatalf("baked pies = %d, want 1 after the first cast", got)
	}
	if got := magicXP(p); got != 60 {
		t.Errorf("magic XP = %d, want 60", got)
	}
	if got := p.Skills().Experience(game.SkillCooking); got != 78 {
		t.Errorf("cooking XP = %d, want 78", got)
	}
	if l.sessionFor(p) == nil {
		t.Fatal("no repeat session after the first bake")
	}
	// The repeat fires at +3 ticks.
	driveTicks(l, 1, 2)
	if got := p.Inventory().GetAmount(2325); got != 1 {
		t.Errorf("baked pies at tick 2 = %d, want 1 (repeat not due)", got)
	}
	driveTicks(l, 3, 3)
	if got := p.Inventory().GetAmount(2325); got != 2 {
		t.Errorf("baked pies at tick 3 = %d, want 2", got)
	}
	if got := magicXP(p); got != 120 {
		t.Errorf("magic XP = %d, want 120", got)
	}
	if l.sessionFor(p) != nil {
		t.Error("repeat session still running with no pies left")
	}
}

func TestBakePieNeedsLevel(t *testing.T) {
	l, _ := newTestLunar()
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillCooking, 5)
	give(p, 2321, 1)
	l.handleSelfCast(p, "bake pie")
	if !hasMessage(sess, "You need a Cooking level of 10 to bake this pie.") {
		t.Errorf("messages = %v, want the Cooking level line", sess.messages)
	}
}

func TestStringJewelleryRepeat(t *testing.T) {
	l, _ := newTestLunar()
	p, _ := newTestPlayer("alice")
	give(p, 1673, 2) // unstrung gold amulet x2
	spell := spellFor("string jewellery")
	giveRunes(p, spell)
	giveRunes(p, spell)
	l.handleSelfCast(p, "string jewellery")
	if got := p.Inventory().GetAmount(1692); got != 1 {
		t.Fatalf("strung amulets = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != 4 {
		t.Errorf("crafting XP = %d, want 4", got)
	}
	driveTicks(l, 1, 3)
	if got := p.Inventory().GetAmount(1692); got != 2 {
		t.Errorf("strung amulets at tick 3 = %d, want 2", got)
	}
	if got := magicXP(p); got != 166 {
		t.Errorf("magic XP = %d, want 166", got)
	}
}

func TestHunterKit(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, _ := newTestPlayer("alice")
	spell := spellFor("hunter kit")
	giveRunes(p, spell)
	l.handleSelfCast(p, "hunter kit")
	if got := p.Inventory().GetAmount(hunterKitID); got != 1 {
		t.Errorf("hunter kits = %d, want 1", got)
	}
	if got := magicXP(p); got != 70 {
		t.Errorf("magic XP = %d, want 70", got)
	}
	// Holding all the contents refuses.
	p2, sess := newTestPlayer("bob")
	for _, id := range hunterKitContents {
		give(p2, id, 1)
	}
	giveRunes(p2, spell)
	l.handleSelfCast(p2, "hunter kit")
	if !hasMessage(sess, "You already have all the Hunter equipment it contains.") {
		t.Errorf("messages = %v, want the already-have line", sess.messages)
	}
}

func TestMagicImbueCooldown(t *testing.T) {
	l, _ := newTestLunar()
	p, sess := newTestPlayer("alice")
	l.lastCycle.Store(100)
	spell := spellFor("magic imbue")
	giveRunes(p, spell)
	l.handleSelfCast(p, "magic imbue")
	if got := attrCycle(p, magicImbueUntilAttribute); got != 121 {
		t.Errorf("imbue until = %d, want 121", got)
	}
	if got := attrCycle(p, magicImbueReadyAtAttribute); got != 121 {
		t.Errorf("imbue ready-at = %d, want 121", got)
	}
	if !hasMessage(sess, "You are charged to combine runes!") {
		t.Errorf("messages = %v, want the charged line", sess.messages)
	}
	// A second cast inside the cooldown refuses.
	giveRunes(p, spell)
	l.handleSelfCast(p, "magic imbue")
	if !hasMessage(sess, "You can't use that spell yet.") {
		t.Errorf("messages = %v, want the cooldown line", sess.messages)
	}
	if got := magicXP(p); got != 86 {
		t.Errorf("magic XP = %d, want 86 (one cast only)", got)
	}
}

func TestDreamHealsAndStops(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillHitpoints, 10)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 5, true)
	spell := spellFor("dream")
	giveRunes(p, spell)
	l.handleSelfCast(p, "dream")
	if l.sessionFor(p) == nil {
		t.Fatal("no dream session after the cast")
	}
	driveTicks(l, 1, 32)
	if got := hitpointsOf(p); got != 5 {
		t.Errorf("hitpoints at tick 32 = %d, want 5", got)
	}
	driveTicks(l, 33, 33)
	if got := hitpointsOf(p); got != 6 {
		t.Errorf("hitpoints at tick 33 = %d, want 6", got)
	}
	driveTicks(l, 34, 200)
	if got := hitpointsOf(p); got != 10 {
		t.Errorf("hitpoints at tick 200 = %d, want 10", got)
	}
	if l.sessionFor(p) != nil {
		t.Error("dream session still running at full hitpoints")
	}
}

func TestDreamFullHitpointsRefuses(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, sess := newTestPlayer("alice")
	spell := spellFor("dream")
	giveRunes(p, spell)
	l.handleSelfCast(p, "dream")
	if !hasMessage(sess, "You have no need to cast this spell since your hitpoints are already full.") {
		t.Errorf("messages = %v, want the full-hitpoints line", sess.messages)
	}
	if got := runesOf(p, spell); got != 8 {
		t.Errorf("runes left = %d, want 8 (nothing consumed)", got)
	}
}

func TestHealGroup(t *testing.T) {
	l, _ := newTestLunar()
	p, _ := newTestPlayer("alice")
	target, _ := newTestPlayer("bob")
	l.nearby = func(*game.Player) []*game.Player { return []*game.Player{target} }
	l.lastCycle.Store(100)
	setLevel(p, game.SkillHitpoints, 10)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 10, true)
	setLevel(target, game.SkillHitpoints, 10)
	target.Skills().SetCurrentLevel(game.SkillHitpoints, 4, true)
	spell := spellFor("heal group")
	giveRunes(p, spell)
	l.handleSelfCast(p, "heal group")
	// 75% of 10 = 7 transferred; (7+5)/1 = 12, capped at 10.
	if got := hitpointsOf(p); got != 3 {
		t.Errorf("caster hitpoints = %d, want 3", got)
	}
	if got := hitpointsOf(target); got != 10 {
		t.Errorf("target hitpoints = %d, want 10", got)
	}
	if got := magicXP(p); got != 124 {
		t.Errorf("magic XP = %d, want 124", got)
	}
	if got := attrCycle(p, healGroupReadyAtAttribute); got != 250 {
		t.Errorf("heal-group ready-at = %d, want 250", got)
	}
	// The cooldown refuses a second cast.
	giveRunes(p, spell)
	p2sess := p.Session.(*fakeSession)
	l.handleSelfCast(p, "heal group")
	if !hasMessage(p2sess, "You can't cast Heal Group again yet.") {
		t.Errorf("messages = %v, want the cooldown line", p2sess.messages)
	}
}

func TestHealGroupNobodyNearby(t *testing.T) {
	l, _ := newTestLunar()
	p, sess := newTestPlayer("alice")
	spell := spellFor("heal group")
	giveRunes(p, spell)
	l.handleSelfCast(p, "heal group")
	if !hasMessage(sess, "There is nobody nearby who needs healing.") {
		t.Errorf("messages = %v, want the nobody-nearby line", sess.messages)
	}
}

func TestAstralContact(t *testing.T) {
	l, _ := newTestLunar()
	p, _ := newTestPlayer("alice")
	spell := spellFor("astral contact")
	giveRunes(p, spell)
	// The "npc contact" alias casts Astral Contact.
	if !l.handleSelfCast(p, "npc contact") {
		t.Fatal("handleSelfCast(npc contact) = false")
	}
	if got := runesOf(p, spell); got != 0 {
		t.Errorf("runes left = %d, want 0", got)
	}
	if got := magicXP(p); got != 63 {
		t.Errorf("magic XP = %d, want 63", got)
	}
}

func TestWrongBookRefusesSilently(t *testing.T) {
	l, _ := newTestLunar()
	p, _ := newTestPlayer("alice")
	p.SetSpellbook(game.SpellbookNormal)
	spell := spellFor("humidify")
	giveRunes(p, spell)
	l.handleSelfCast(p, "humidify")
	if got := runesOf(p, spell); got != 5 {
		t.Errorf("runes left = %d, want 5 (wrong book, nothing consumed)", got)
	}
}

func TestLowDefenceRefuses(t *testing.T) {
	l, _ := newTestLunar()
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillDefence, 39)
	give(p, 1673, 1) // unstrung gold amulet
	spell := spellFor("string jewellery")
	giveRunes(p, spell)
	l.handleSelfCast(p, "string jewellery")
	if !hasMessage(sess, "You need at least level 40 Defence to cast Lunar spells.") {
		t.Errorf("messages = %v, want the Defence line", sess.messages)
	}
}

func TestLowMagicRefuses(t *testing.T) {
	l, _ := newTestLunar()
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillMagic, 67)
	give(p, 1673, 1) // unstrung gold amulet
	spell := spellFor("string jewellery")
	giveRunes(p, spell)
	l.handleSelfCast(p, "string jewellery")
	if !hasMessage(sess, "You need a Magic level of 80 to cast this spell.") {
		t.Errorf("messages = %v, want the Magic level line", sess.messages)
	}
}

func TestInterruptStopsRepeat(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, _ := newTestPlayer("alice")
	give(p, 2321, 2)
	spell := spellFor("bake pie")
	giveRunes(p, spell)
	giveRunes(p, spell)
	l.handleSelfCast(p, "bake pie")
	if l.sessionFor(p) == nil {
		t.Fatal("no bake session after the first cast")
	}
	// Another Lunar cast ends the repeat (LunarSpells.interrupt).
	humidify := spellFor("humidify")
	giveRunes(p, humidify)
	l.handleSelfCast(p, "humidify")
	if l.sessionFor(p) != nil {
		t.Error("bake session still running after a new Lunar cast")
	}
}

// ---- Spellbook Swap ----

func TestSpellbookSwapQuickPickAndExpiry(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, _ := newTestPlayer("alice")
	l.lastCycle.Store(100)
	spell := spellFor("spellbook swap")
	giveRunes(p, spell)
	ev := &plugins.SpellCastEvent{Player: p, SpellName: "Spellbook Swap", OpID: 2}
	l.handleSpellCast(ev)
	if !ev.Handled {
		t.Fatal("spellbook swap quick pick did not claim the click")
	}
	if p.Spellbook() != game.SpellbookNormal {
		t.Errorf("spellbook = %v, want Normal", p.Spellbook())
	}
	if got := attrCycle(p, spellbookSwapAttribute); got != 300 {
		t.Errorf("swap expires-at = %d, want 300", got)
	}
	if got := magicXP(p); got != 130 {
		t.Errorf("magic XP = %d, want 130", got)
	}
	if l.sessionFor(p) == nil {
		t.Fatal("no swap session after the cast")
	}
	// Still swapped at tick 299, back to Lunar at 300.
	driveTicks(l, 101, 299)
	if p.Spellbook() != game.SpellbookNormal {
		t.Errorf("spellbook at tick 299 = %v, want Normal", p.Spellbook())
	}
	driveTicks(l, 300, 300)
	if p.Spellbook() != game.SpellbookLunar {
		t.Errorf("spellbook at tick 300 = %v, want Lunar", p.Spellbook())
	}
	if l.sessionFor(p) != nil {
		t.Error("swap session still running after expiry")
	}
}

func TestSpellbookSwapEndsOnPaidCast(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, _ := newTestPlayer("alice")
	l.lastCycle.Store(100)
	spell := spellFor("spellbook swap")
	giveRunes(p, spell)
	// Swap to Standard through the quick pick.
	ev := &plugins.SpellCastEvent{Player: p, SpellName: "Spellbook Swap", OpID: 2}
	l.handleSpellCast(ev)
	if !ev.Handled {
		t.Fatal("spellbook swap quick pick did not claim the click")
	}
	if p.Spellbook() != game.SpellbookNormal {
		t.Fatalf("spellbook = %v, want Normal after the swap", p.Spellbook())
	}
	// A paid cast ends the swap (endSwap is the Spell
	// .endSpellbookSwap path canCastSpell runs after payment).
	l.endSwap(p)
	if p.Spellbook() != game.SpellbookLunar {
		t.Errorf("spellbook after endSwap = %v, want Lunar", p.Spellbook())
	}
	if p.GetAttribute(spellbookSwapAttribute) != nil {
		t.Error("swap attribute still set after endSwap")
	}
	if l.sessionFor(p) != nil {
		t.Error("swap session still running after endSwap")
	}
}

func TestSpellbookSwapAncientLocked(t *testing.T) {
	l, _ := newTestLunar()
	p, _ := newTestPlayer("alice")
	spell := spellFor("spellbook swap")
	giveRunes(p, spell)
	ev := &plugins.SpellCastEvent{Player: p, SpellName: "Spellbook Swap", OpID: 3}
	l.handleSpellCast(ev)
	if !ev.Handled {
		t.Fatal("locked quick pick did not claim the click")
	}
	if p.Spellbook() != game.SpellbookLunar {
		t.Errorf("spellbook = %v, want Lunar (Ancient locked)", p.Spellbook())
	}
	if got := runesOf(p, spell); got != 6 {
		t.Errorf("runes left = %d, want 6 (locked, nothing consumed)", got)
	}
}

func TestSpellbookSwapMenuOpens(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, _ := newTestPlayer("alice")
	spell := spellFor("spellbook swap")
	giveRunes(p, spell)
	// Op 1 only checks the runes; nothing is spent until a
	// book is picked.
	if !l.handleSelfCast(p, "spellbook swap") {
		t.Fatal("handleSelfCast(spellbook swap) = false")
	}
	if got := runesOf(p, spell); got != 6 {
		t.Errorf("runes left = %d, want 6 (menu only checks)", got)
	}
	if p.Spellbook() != game.SpellbookLunar {
		t.Errorf("spellbook = %v, want Lunar (no pick yet)", p.Spellbook())
	}
}

// ---- Vengeance ----

func TestVengeanceCast(t *testing.T) {
	installLunarSpells()
	l, _ := newTestLunar()
	p, _ := newTestPlayer("alice")
	l.lastCycle.Store(100)
	spell := spellFor("vengeance")
	giveRunes(p, spell)
	if !l.handleSelfCast(p, "vengeance") {
		t.Fatal("handleSelfCast(vengeance) = false")
	}
	if got := runesOf(p, spell); got != 0 {
		t.Errorf("runes left = %d, want 0", got)
	}
	if got := magicXP(p); got != 112 {
		t.Errorf("magic XP = %d, want 112", got)
	}
	if combat := p.GetCombat(); combat == nil || !combat.HasVengeance() {
		t.Error("vengeance is not armed after the cast")
	}
	if got := attrCycle(p, vengeanceReadyAtAttribute); got != 150 {
		t.Errorf("vengeance ready-at = %d, want 150", got)
	}
	// Already armed refuses.
	giveRunes(p, spell)
	p2sess := p.Session.(*fakeSession)
	l.handleSelfCast(p, "vengeance")
	if !hasMessage(p2sess, "You already have Vengeance's effect.") {
		t.Errorf("messages = %v, want the already-armed line", p2sess.messages)
	}
	// Cleared but inside the cooldown refuses with the
	// cooldown line.
	p.GetCombat().SetVengeance(false)
	l.handleSelfCast(p, "vengeance")
	if !hasMessage(p2sess, "You can only cast vengeance spells every 30 seconds.") {
		t.Errorf("messages = %v, want the cooldown line", p2sess.messages)
	}
}

func TestVengeanceOtherXPResolution(t *testing.T) {
	installLunarSpells()
	// The 10000 in EffectSpells.ts:207 is a dead value (no
	// handleSpell case pays it); the paying path is
	// LunarSpells.ts:253 (108), confirmed by the Wiki. Both
	// the table row and the utility spell agree on 108.
	spell := spellFor("vengeance other")
	if spell == nil || spell.xp != 108 {
		t.Fatalf("vengeance other xp = %v, want 108", spell)
	}
	caster := game.GetUtilitySpell(9135)
	if caster == nil {
		t.Fatal("GetUtilitySpell(9135) = nil")
	}
	if got := caster.BaseExperience(); got != 108 {
		t.Errorf("utility BaseExperience = %d, want 108", got)
	}
}

func TestVengeanceDuelRefuses(t *testing.T) {
	installLunarSpells()
	l, _ := newTestLunar()
	p, sess := newTestPlayer("alice")
	p.Dueling().SetState(game.DuelStateInDuel)
	spell := spellFor("vengeance")
	giveRunes(p, spell)
	l.handleSelfCast(p, "vengeance")
	if !hasMessage(sess, "You cannot cast Vengeance during a duel!") {
		t.Errorf("messages = %v, want the duel line", sess.messages)
	}
	if combat := p.GetCombat(); combat != nil && combat.HasVengeance() {
		t.Error("vengeance armed during a duel")
	}
}

func TestVengeanceOtherCast(t *testing.T) {
	installLunarSpells()
	l, _ := newTestLunar()
	caster, _ := newTestPlayer("alice")
	target, tsess := newTestPlayer("bob")
	l.lastCycle.Store(100)
	spell := spellFor("vengeance other")
	giveRunes(caster, spell)
	ev := &listeners.SpellOnPlayerEvent{
		Player: caster, Target: target, SpellName: "Vengeance Other",
	}
	l.handleSpellOnPlayer(ev)
	if !ev.Handled {
		t.Fatal("vengeance other did not claim the click")
	}
	if got := runesOf(caster, spell); got != 0 {
		t.Errorf("runes left = %d, want 0", got)
	}
	if got := magicXP(caster); got != 108 {
		t.Errorf("magic XP = %d, want 108", got)
	}
	if combat := target.GetCombat(); combat == nil || !combat.HasVengeance() {
		t.Error("target vengeance is not armed after the cast")
	}
	if !hasMessage(tsess, "You have the power of vengeance!") {
		t.Errorf("target messages = %v, want the vengeance line", tsess.messages)
	}
	if got := attrCycle(caster, vengeanceReadyAtAttribute); got != 150 {
		t.Errorf("caster vengeance ready-at = %d, want 150", got)
	}
	// The shared cooldown blocks the caster's own Vengeance.
	giveRunes(caster, spellFor("vengeance"))
	csess := caster.Session.(*fakeSession)
	l.handleSelfCast(caster, "vengeance")
	if !hasMessage(csess, "You can only cast vengeance spells every 30 seconds.") {
		t.Errorf("messages = %v, want the shared-cooldown line", csess.messages)
	}
}

func TestVengeanceOtherTargetArmedRefuses(t *testing.T) {
	installLunarSpells()
	l, _ := newTestLunar()
	caster, csess := newTestPlayer("alice")
	target, _ := newTestPlayer("bob")
	target.GetCombat().SetVengeance(true)
	spell := spellFor("vengeance other")
	giveRunes(caster, spell)
	ev := &listeners.SpellOnPlayerEvent{
		Player: caster, Target: target, SpellName: "Vengeance Other",
	}
	l.handleSpellOnPlayer(ev)
	if !hasMessage(csess, "That player cannot receive Vengeance right now.") {
		t.Errorf("messages = %v, want the target-armed line", csess.messages)
	}
	if got := runesOf(caster, spell); got != 15 {
		t.Errorf("runes left = %d, want 15 (nothing consumed)", got)
	}
}

func TestSpellOnPlayerGates(t *testing.T) {
	installLunarSpells()
	l, _ := newTestLunar()
	caster, _ := newTestPlayer("alice")
	target, _ := newTestPlayer("bob")
	// A target that does not accept aid is not claimed: the
	// click falls through to the combat resolution.
	target.SetAttribute(acceptAidAttribute, false)
	ev := &listeners.SpellOnPlayerEvent{
		Player: caster, Target: target, SpellName: "Heal Other",
	}
	l.handleSpellOnPlayer(ev)
	if ev.Handled {
		t.Error("heal other on a no-aid target claimed the click, want fall-through")
	}
	// Too far away is not claimed either.
	target.SetAttribute(acceptAidAttribute, nil)
	target.Mobile.SetLocation(game.Location{X: 3300, Y: 3300, Z: 0})
	ev2 := &listeners.SpellOnPlayerEvent{
		Player: caster, Target: target, SpellName: "Heal Other",
	}
	l.handleSpellOnPlayer(ev2)
	if ev2.Handled {
		t.Error("heal other out of range claimed the click, want fall-through")
	}
}

// ---- player-targeted aid spells ----

func TestEnergyTransfer(t *testing.T) {
	l, _ := newTestLunar()
	caster, _ := newTestPlayer("alice")
	target, _ := newTestPlayer("bob")
	setLevel(caster, game.SkillHitpoints, 20)
	caster.Skills().SetCurrentLevel(game.SkillHitpoints, 20, true)
	caster.GetCombat().SetSpecialPercentage(100)
	target.GetCombat().SetSpecialPercentage(0)
	target.SetRunEnergy(0)
	spell := spellFor("energy transfer")
	giveRunes(caster, spell)
	ev := &listeners.SpellOnPlayerEvent{
		Player: caster, Target: target, SpellName: "Energy Transfer",
	}
	l.handleSpellOnPlayer(ev)
	if !ev.Handled {
		t.Fatal("energy transfer did not claim the click")
	}
	if got := hitpointsOf(caster); got != 10 {
		t.Errorf("caster hitpoints = %d, want 10", got)
	}
	if got := caster.GetCombat().SpecialPercentage(); got != 0 {
		t.Errorf("caster special = %d, want 0", got)
	}
	if got := target.GetCombat().SpecialPercentage(); got != 100 {
		t.Errorf("target special = %d, want 100", got)
	}
	if got := target.GetRunEnergy(); got != 100 {
		t.Errorf("target run energy = %v, want 100", got)
	}
	if got := magicXP(caster); got != 100 {
		t.Errorf("magic XP = %d, want 100", got)
	}
}

func TestEnergyTransferNeedsFullSpecial(t *testing.T) {
	l, _ := newTestLunar()
	caster, sess := newTestPlayer("alice")
	target, _ := newTestPlayer("bob")
	caster.GetCombat().SetSpecialPercentage(50)
	ev := &listeners.SpellOnPlayerEvent{
		Player: caster, Target: target, SpellName: "Energy Transfer",
	}
	l.handleSpellOnPlayer(ev)
	if !hasMessage(sess, "You need a full special attack bar to cast Energy Transfer.") {
		t.Errorf("messages = %v, want the special-bar line", sess.messages)
	}
}

func TestHealOther(t *testing.T) {
	l, _ := newTestLunar()
	caster, _ := newTestPlayer("alice")
	target, _ := newTestPlayer("bob")
	setLevel(caster, game.SkillHitpoints, 10)
	caster.Skills().SetCurrentLevel(game.SkillHitpoints, 10, true)
	setLevel(target, game.SkillHitpoints, 10)
	target.Skills().SetCurrentLevel(game.SkillHitpoints, 2, true)
	spell := spellFor("heal other")
	giveRunes(caster, spell)
	ev := &listeners.SpellOnPlayerEvent{
		Player: caster, Target: target, SpellName: "Heal Other",
	}
	l.handleSpellOnPlayer(ev)
	// Missing 8; 75% of 10 = 7, so 7 transfers.
	if got := hitpointsOf(caster); got != 3 {
		t.Errorf("caster hitpoints = %d, want 3", got)
	}
	if got := hitpointsOf(target); got != 9 {
		t.Errorf("target hitpoints = %d, want 9", got)
	}
	if got := magicXP(caster); got != 101 {
		t.Errorf("magic XP = %d, want 101", got)
	}
}

func TestStatSpy(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	caster, sess := newTestPlayer("alice")
	target, tsess := newTestPlayer("bob")
	setLevel(target, game.SkillAttack, 42)
	spell := spellFor("stat spy")
	giveRunes(caster, spell)
	ev := &listeners.SpellOnPlayerEvent{
		Player: caster, Target: target, SpellName: "Stat Spy",
	}
	l.handleSpellOnPlayer(ev)
	found := false
	for _, m := range sess.messages {
		if strings.Contains(m, "Attack: 42") && strings.Contains(m, "Magic: 99") {
			found = true
		}
	}
	if !found {
		t.Errorf("messages = %v, want the stats line with Attack: 42", sess.messages)
	}
	if !hasMessage(tsess, "alice is reading your skill stats!") {
		t.Errorf("target messages = %v, want the reading line", tsess.messages)
	}
	if got := magicXP(caster); got != 76 {
		t.Errorf("magic XP = %d, want 76", got)
	}
}

// ---- item targets ----

func TestPlankMakeRepeat(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, _ := newTestPlayer("alice")
	give(p, 1511, 2) // regular logs x2
	give(p, 995, 500)
	spell := spellFor("plank make")
	giveRunes(p, spell)
	giveRunes(p, spell)
	ev := &plugins.SpellOnItemEvent{
		Player: p, SpellName: "Plank Make", ItemID: 1511, Slot: slotOf(p, 1511),
	}
	l.handleSpellOnItem(ev)
	if !ev.Handled {
		t.Fatal("plank make did not claim the click")
	}
	if got := p.Inventory().GetAmount(960); got != 1 {
		t.Fatalf("planks = %d, want 1 after the first cast", got)
	}
	if got := p.Inventory().GetAmount(995); got != 430 {
		t.Errorf("coins = %d, want 430", got)
	}
	if got := magicXP(p); got != 90 {
		t.Errorf("magic XP = %d, want 90", got)
	}
	if l.sessionFor(p) == nil {
		t.Fatal("no plank session after the first make")
	}
	// The first repeat comes 5 ticks after the click, then
	// every 6.
	driveTicks(l, 1, 4)
	if got := p.Inventory().GetAmount(960); got != 1 {
		t.Errorf("planks at tick 4 = %d, want 1", got)
	}
	driveTicks(l, 5, 5)
	if got := p.Inventory().GetAmount(960); got != 2 {
		t.Errorf("planks at tick 5 = %d, want 2", got)
	}
	if got := p.Inventory().GetAmount(995); got != 360 {
		t.Errorf("coins = %d, want 360", got)
	}
	if l.sessionFor(p) != nil {
		t.Error("plank session still running with no logs left")
	}
}

func TestPlankMakeWrongItem(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, sess := newTestPlayer("alice")
	give(p, 440, 1) // iron ore, not a log
	ev := &plugins.SpellOnItemEvent{
		Player: p, SpellName: "Plank Make", ItemID: 440, Slot: slotOf(p, 440),
	}
	l.handleSpellOnItem(ev)
	if !hasMessage(sess, "You can only cast this spell on logs.") {
		t.Errorf("messages = %v, want the logs-only line", sess.messages)
	}
}

func TestPotionShareUnanswered(t *testing.T) {
	l, _ := newTestLunar()
	p, sess := newTestPlayer("alice")
	give(p, 2436, 1) // super attack (4) — the potion itself
	spell := spellFor("boost potion share")
	giveRunes(p, spell)
	ev := &plugins.SpellOnItemEvent{
		Player: p, SpellName: "Boost Potion Share", ItemID: 2436, Slot: slotOf(p, 2436),
	}
	l.handleSpellOnItem(ev)
	if !ev.Handled {
		t.Fatal("potion share did not claim the click")
	}
	if !hasMessage(sess, "You can't share that potion.") {
		t.Errorf("messages = %v, want the can't-share line", sess.messages)
	}
	if got := runesOf(p, spell); got != 25 {
		t.Errorf("runes left = %d, want 25 (nothing consumed)", got)
	}
}

func TestPotionShareAnswered(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.shareValid = true
	p, _ := newTestPlayer("alice")
	give(p, 2436, 1)
	spell := spellFor("boost potion share")
	giveRunes(p, spell)
	ev := &plugins.SpellOnItemEvent{
		Player: p, SpellName: "Boost Potion Share", ItemID: 2436, Slot: slotOf(p, 2436),
	}
	l.handleSpellOnItem(ev)
	if !hooks.shareApplied {
		t.Error("potions:share Apply did not run")
	}
	if got := magicXP(p); got != 88 {
		t.Errorf("magic XP = %d, want 88", got)
	}
}

// ---- Monster Examine ----

type fakeExamineDef struct {
	name          string
	stats         [18]int
	attackSpeed   int
	maxHit        int
	slayerLevel   int
	poisonImmune  bool
	weakness      definition.ElementalWeakness
	hasWeakness   bool
	attackStyle   string
	rangedBonuses map[string]int
	combatLevel   int
	hitpoints     int
}

func (d *fakeExamineDef) Name() string         { return d.name }
func (d *fakeExamineDef) Stats() []int         { return append([]int(nil), d.stats[:]...) }
func (d *fakeExamineDef) AttackSpeed() int     { return d.attackSpeed }
func (d *fakeExamineDef) MaxHit() int          { return d.maxHit }
func (d *fakeExamineDef) SlayerLevel() int     { return d.slayerLevel }
func (d *fakeExamineDef) IsPoisonImmune() bool { return d.poisonImmune }
func (d *fakeExamineDef) ElementalWeakness() (definition.ElementalWeakness, bool) {
	return d.weakness, d.hasWeakness
}
func (d *fakeExamineDef) AttackStyle() string { return d.attackStyle }
func (d *fakeExamineDef) RangedDefenceBonus(kind string) int {
	return d.rangedBonuses[kind]
}
func (d *fakeExamineDef) Size() int                       { return 1 }
func (d *fakeExamineDef) IsAggressive() bool              { return false }
func (d *fakeExamineDef) BuildsAggressionTolerance() bool { return true }
func (d *fakeExamineDef) CombatFollowDistance() int       { return 7 }
func (d *fakeExamineDef) AggressionRange(attackDistance float64) int {
	return 7
}
func (d *fakeExamineDef) HuntRange() int   { return 3 }
func (d *fakeExamineDef) CombatLevel() int { return d.combatLevel }
func (d *fakeExamineDef) Respawn() int     { return 25 }
func (d *fakeExamineDef) Hitpoints() int   { return d.hitpoints }
func (d *fakeExamineDef) AttackType() definition.CombatType {
	return definition.CombatTypeMelee
}

func TestMonsterStats(t *testing.T) {
	npc := game.NewNPC(1, game.Location{X: 3200, Y: 3200, Z: 0})
	npc.Hitpoints = 50
	npc.SetDefinition(&fakeExamineDef{
		name:        "Goblin",
		stats:       [18]int{1, 1, 1, 1, 1, 2, 0, 0, 0, 0, 5, 5, 5, 5},
		attackSpeed: 4,
		maxHit:      2,
		attackStyle: "crush",
		combatLevel: 2,
		hitpoints:   5,
		rangedBonuses: map[string]int{
			"light": 3, "standard": 4, "heavy": 5,
		},
	})
	text := MonsterStats(npc)
	for _, want := range []string{
		"Combat level: 2", "Hitpoints: 50", "Attack: 1",
		"Max standard hit: 2", "Main attack style: Crush",
		"Attack speed: 4", "Crush bonus: 2",
		"Stab: 5", "Light Ranged: 3", "Standard Ranged: 4", "Heavy Ranged: 5",
		"- Is not a slayer monster.", "Goblin",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("monster stats missing %q:\n%s", want, text)
		}
	}
	if got := strings.Count(text, "|"); got != 4 {
		t.Errorf("monster stats has %d | separators, want 4", got)
	}
}

func TestMonsterExamineCast(t *testing.T) {
	l, hooks := newTestLunar()
	hooks.questComplete = true
	p, sess := newTestPlayer("alice")
	npc := game.NewNPC(1, game.Location{X: 3201, Y: 3200, Z: 0})
	npc.SetDefinition(&fakeExamineDef{
		name: "Goblin", combatLevel: 2, hitpoints: 5,
		attackSpeed: 4, maxHit: 2, attackStyle: "crush",
		rangedBonuses: map[string]int{},
	})
	spell := spellFor("monster examine")
	giveRunes(p, spell)
	if !l.CastMonsterExamine(p, npc) {
		t.Fatal("CastMonsterExamine = false")
	}
	if got := runesOf(p, spell); got != 0 {
		t.Errorf("runes left = %d, want 0", got)
	}
	if got := magicXP(p); got != 61 {
		t.Errorf("magic XP = %d, want 61", got)
	}
	if len(sess.magicTabs) != 1 || sess.magicTabs[0] != 522 {
		t.Errorf("magic tabs = %v, want [522]", sess.magicTabs)
	}
	if len(sess.scripts) != 1 || sess.scripts[0][0] != 1179 {
		t.Errorf("scripts = %v, want [1179 ...]", sess.scripts)
	}
}

func TestMonsterExamineDreamGated(t *testing.T) {
	l, _ := newTestLunar()
	p, sess := newTestPlayer("alice")
	npc := game.NewNPC(1, game.Location{X: 3201, Y: 3200, Z: 0})
	if !l.CastMonsterExamine(p, npc) {
		t.Fatal("CastMonsterExamine = false, want true (claimed refusal)")
	}
	if !hasMessage(sess, "You must have completed Dream Mentor to use this spell.") {
		t.Errorf("messages = %v, want the Dream Mentor refusal", sess.messages)
	}
	if len(sess.magicTabs) != 0 {
		t.Errorf("magic tabs = %v, want none (refused)", sess.magicTabs)
	}
}
