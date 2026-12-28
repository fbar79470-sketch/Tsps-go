// Arceuus tests (fixtures only, no live server).
package arceuus

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/herblore"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- fixtures ----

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
	messages    []string
	sounds      []int
	varbits     map[int]int
	runEnergies []int
}

func (s *fakeSession) SendPacket(packet []byte) {}
func (s *fakeSession) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
	s.runEnergies = append(s.runEnergies, units)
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
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendClientScript(scriptID int, args ...game.ClientScriptArg) {}
func (s *fakeSession) SendMagicTabInterface(interfaceID int)                       {}
func (s *fakeSession) SendTabInterface(tabID, interfaceID int)                     {}
func (s *fakeSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = make(map[int]int)
	}
	s.varbits[id] = value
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
			runeAir: "Air rune", runeEarth: "Earth rune", runeFire: "Fire rune",
			runeMind: "Mind rune", runeBody: "Body rune",
			runeNature: "Nature rune", runeDeath: "Death rune", runeCosmic: "Cosmic rune",
			runeBlood: "Blood rune", runeSoul: "Soul rune", runeWrath: "Wrath rune",
			995: "Coins",
		},
		stackable: map[int]bool{
			runeAir: true, runeEarth: true, runeFire: true, runeMind: true, runeBody: true,
			runeNature: true, runeDeath: true, runeCosmic: true, runeBlood: true, runeSoul: true,
			runeWrath: true, 995: true,
		},
	})
	setLevel(p, game.SkillHitpoints, 99)
	setLevel(p, game.SkillMagic, 99)
	setLevel(p, game.SkillPrayer, 99)
	setLevel(p, game.SkillHerblore, 99)
	p.SetSpellbook(game.SpellbookArceuus)
	session := &fakeSession{}
	p.Session = session
	return p, session
}

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func setCurrent(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
}

func give(p *game.Player, id, amount int) {
	p.Inventory().Add(game.NewItem(id, amount), true)
}

func giveRunes(p *game.Player, spell *arceuusSpell) {
	for _, r := range spell.runes {
		give(p, r[0], r[1])
	}
}

func runesOf(p *game.Player, spell *arceuusSpell) int {
	total := 0
	for _, r := range spell.runes {
		total += p.Inventory().GetAmount(r[0])
	}
	return total
}

func hasMessage(sess *fakeSession, want string) bool {
	for _, m := range sess.messages {
		if strings.Contains(m, want) {
			return true
		}
	}
	return false
}

func countMessage(sess *fakeSession, want string) int {
	n := 0
	for _, m := range sess.messages {
		if strings.Contains(m, want) {
			n++
		}
	}
	return n
}

// testHooks is the emit-stub state newTestArceuus returns:
// the fake herblore:clean table, the quest/unlock answers,
// and the level-boost answer.
type testHooks struct {
	questComplete bool
	unlocked      bool
	herbloreBoost int
}

// fakeHerbs is the fake herblore:clean table: grimy id ->
// clean id, level, XP tenths (guam/harralander/ranarr
// shapes).
var fakeHerbs = map[int]struct{ clean, level, tenths int }{
	199: {249, 3, 25},
	205: {255, 20, 63},
	207: {257, 25, 75},
}

// newTestArceuus builds an arceuus instance with a
// recording emit answering the extension events the tests
// drive, a fake spell-name/varbit resolver, and the world
// cycle pinned to the instance clock.
func newTestArceuus(t *testing.T) (*arceuus, *testHooks) {
	t.Helper()
	a := newArceuus()
	hooks := &testHooks{}
	a.emit = func(name string, payload any) {
		switch req := payload.(type) {
		case *herblore.HerbloreCleanEvent:
			if name == "herblore:clean" {
				if herb, ok := fakeHerbs[req.GrimyID]; ok {
					req.Clean, req.Level, req.XPTenths = herb.clean, herb.level, herb.tenths
				}
			}
		case *LevelBoostRequest:
			if name == "skills:level-boost" && req.Skill == game.SkillHerblore {
				req.Boost = hooks.herbloreBoost
			}
		case *game.QuestStateRequest:
			if name == "quest:is-complete" && req.Key == akdQuestKey {
				req.Complete = hooks.questComplete
			}
		case *game.MagicSpellUnlockedPayload:
			if name == "magic:spell-unlocked" {
				req.Unlocked = hooks.unlocked
			}
		}
	}
	a.spellNameResolver = func(spellID int) (string, bool) {
		for i := range arceuusSpells {
			if arceuusSpells[i].spellID == spellID {
				return arceuusSpells[i].name, true
			}
		}
		for i := range reanimationSpells {
			if reanimationSpells[i].spellID == spellID {
				return reanimationSpells[i].name, true
			}
		}
		return "", false
	}
	a.varbitResolver = func(name string) (int, bool) {
		switch name {
		case deathChargeCooldownVarbit:
			return 9001, true
		case deathChargeActiveVarbit:
			return 9002, true
		}
		return 0, false
	}
	game.SetCombatCycleSource(a.now)
	t.Cleanup(func() { game.SetCombatCycleSource(nil) })
	return a, hooks
}

// driveTicks runs processTick for cycles from..to inclusive.
func driveTicks(a *arceuus, from, to int64) {
	for cycle := from; cycle <= to; cycle++ {
		a.processTick(cycle)
	}
}

// castAt drives the clock to cycle, then casts by name.
func castAt(a *arceuus, p *game.Player, cycle int64, name string) bool {
	a.processTick(cycle)
	return a.handleSpell(p, name)
}

// ---- the table ----

func TestArceuusTableRows(t *testing.T) {
	want := []struct {
		name    string
		spellID int
		level   int
		xp      int
		runes   [][2]int
		anim    int
		graphic int
	}{
		{"ward of arceuus", 20763, 73, 83, [][2]int{{566, 4}, {561, 2}, {564, 1}}, 8970, 1851},
		{"mark of darkness", 20392, 59, 70, [][2]int{{566, 1}, {564, 1}}, 8970, 1852},
		{"lesser corruption", 10511, 64, 75, [][2]int{{560, 1}, {566, 2}}, 8970, 1877},
		{"greater corruption", 20762, 85, 95, [][2]int{{565, 1}, {566, 3}}, 8970, 1878},
		{"demonic offering", 15346, 84, 175, [][2]int{{566, 1}, {21880, 1}}, 8975, 1871},
		{"sinister offering", 8796, 92, 180, [][2]int{{565, 1}, {21880, 1}}, 8975, 1872},
		{"death charge", 15309, 80, 90, [][2]int{{560, 1}, {565, 1}, {566, 1}}, 8970, 1854},
		{"degrime", 15345, 70, 83, [][2]int{{557, 4}, {561, 2}}, 8980, 1885},
		{"shadow veil", 15344, 47, 58, [][2]int{{557, 5}, {554, 5}, {564, 5}}, 8979, 1881},
		{"vile vigour", 15304, 66, 76, [][2]int{{566, 1}, {556, 3}}, 8978, 1876},
		{"resurrect lesser ghost", 25511, 38, 55, [][2]int{{558, 5}, {556, 10}, {564, 1}}, 8973, 1873},
		{"resurrect superior ghost", 25506, 57, 70, [][2]int{{560, 5}, {557, 10}, {564, 1}}, 8973, 1873},
		{"resurrect greater ghost", 25507, 76, 88, [][2]int{{565, 5}, {554, 10}, {564, 1}}, 8973, 1873},
		{"resurrect lesser skeleton", 25509, 38, 55, [][2]int{{558, 5}, {556, 10}, {564, 1}}, 8973, 1874},
		{"resurrect superior skeleton", 25512, 57, 70, [][2]int{{560, 5}, {557, 10}, {564, 1}}, 8973, 1874},
		{"resurrect greater skeleton", 25510, 76, 88, [][2]int{{565, 5}, {554, 10}, {564, 1}}, 8973, 1874},
		{"resurrect lesser zombie", 25508, 38, 55, [][2]int{{558, 5}, {556, 10}, {564, 1}}, 8973, 1875},
		{"resurrect superior zombie", 25513, 57, 70, [][2]int{{560, 5}, {557, 10}, {564, 1}}, 8973, 1875},
		{"resurrect greater zombie", 25514, 76, 88, [][2]int{{565, 5}, {554, 10}, {564, 1}}, 8973, 1875},
	}
	if len(arceuusSpells) != len(want) {
		t.Fatalf("arceuusSpells = %d rows, want %d", len(arceuusSpells), len(want))
	}
	for i, w := range want {
		spell := &arceuusSpells[i]
		if spell.name != w.name || spell.spellID != w.spellID || spell.level != w.level || spell.xp != w.xp {
			t.Errorf("row %d: got %+v, want name %q id %d level %d xp %d", i, spell, w.name, w.spellID, w.level, w.xp)
		}
		if spell.animation != w.anim || spell.graphic != w.graphic {
			t.Errorf("row %d (%s): anim/graphic %d/%d, want %d/%d", i, w.name, spell.animation, spell.graphic, w.anim, w.graphic)
		}
		if len(spell.runes) != len(w.runes) {
			t.Errorf("row %d (%s): %d rune rows, want %d", i, w.name, len(spell.runes), len(w.runes))
			continue
		}
		for j, r := range w.runes {
			if spell.runes[j] != r {
				t.Errorf("row %d (%s) rune %d: got %v, want %v", i, w.name, j, spell.runes[j], r)
			}
		}
	}
	// Cooldown ticks: ceil(ms/600).
	cooldowns := map[string]int64{
		"ward of arceuus": 50, "lesser corruption": 50, "greater corruption": 50,
		"demonic offering": 9, "sinister offering": 9, "death charge": 100,
		"shadow veil": 50, "vile vigour": 17,
		// The shared thrall cooldown: 10_000 ms -> 17 ticks.
		"resurrect lesser ghost": 17, "resurrect superior ghost": 17, "resurrect greater ghost": 17,
		"resurrect lesser skeleton": 17, "resurrect superior skeleton": 17, "resurrect greater skeleton": 17,
		"resurrect lesser zombie": 17, "resurrect superior zombie": 17, "resurrect greater zombie": 17,
	}
	for name, ticks := range cooldowns {
		if got := spellFor(name).cooldownAt; got != ticks {
			t.Errorf("%s cooldownAt = %d, want %d", name, got, ticks)
		}
	}
	// Teleport names never resolve.
	if spellFor("arceuus library teleport") != nil || spellFor("barrows teleport") != nil {
		t.Error("teleport name resolved to a self-cast")
	}
}

// ---- cast plumbing ----

func TestCastCooldownBeforeRunes(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("cooldown")
	ward := spellFor("ward of arceuus")
	giveRunes(p, ward)
	if !castAt(a, p, 100, "ward of arceuus") {
		t.Fatal("first Ward cast not claimed")
	}
	// On cooldown with no runes left: the cooldown message
	// wins over the rune refusal (cast order).
	if !castAt(a, p, 101, "ward of arceuus") {
		t.Fatal("second Ward cast not claimed")
	}
	if !hasMessage(sess, "You can only cast Ward of Arceuus every 30 seconds.") {
		t.Errorf("cooldown message missing; messages %v", sess.messages)
	}
	if hasMessage(sess, "You do not have enough") {
		t.Errorf("rune refusal sent during cooldown; messages %v", sess.messages)
	}
	// The cooldown ends at cast+50: at 150 the cast pays.
	giveRunes(p, ward)
	castAt(a, p, 149, "ward of arceuus")
	if runesOf(p, ward) == 0 {
		t.Error("runes spent at cycle 149, inside the cooldown")
	}
	castAt(a, p, 150, "ward of arceuus")
	if runesOf(p, ward) != 0 {
		t.Error("runes not spent at cycle 150, after the cooldown")
	}
}

func TestCastBlockedBeforePay(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("blocked")
	setLevel(p, game.SkillPrayer, 60) // below 70
	sinister := spellFor("sinister offering")
	giveRunes(p, sinister)
	give(p, itemSuperiorDragonBones, 1)
	castAt(a, p, 100, "sinister offering")
	if !hasMessage(sess, "You require a Prayer level of 70 to do that.") {
		t.Errorf("sinister refusal missing; messages %v", sess.messages)
	}
	if runesOf(p, sinister) == 0 {
		t.Error("runes spent despite the blocked refusal")
	}
	if p.Inventory().GetAmount(itemSuperiorDragonBones) != 1 {
		t.Error("superior dragon bones consumed despite the refusal")
	}
}

func TestCastPreCheckBeforeCooldown(t *testing.T) {
	// The handleSpell pre-checks run before the cast, so
	// before the cooldown (ArceuusSpells.ts:279-281 vs
	// cast :75): a runeless, remains-less Demonic Offering
	// on cooldown reports the remains, not silence.
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("precheck")
	demonic := spellFor("demonic offering")
	giveRunes(p, demonic)
	give(p, itemInfernalAshes, 1)
	castAt(a, p, 100, "demonic offering") // pays, starts the 9-tick cooldown
	castAt(a, p, 101, "demonic offering") // on cooldown, no remains now
	if !hasMessage(sess, noRemainsMessage) {
		t.Errorf("remains refusal missing; messages %v", sess.messages)
	}
	// With remains, the silent offering cooldown refuses
	// with no message and no spend.
	give(p, itemInfernalAshes, 1)
	giveRunes(p, demonic)
	before := len(sess.messages)
	castAt(a, p, 102, "demonic offering")
	if len(sess.messages) != before {
		t.Errorf("offering cooldown sent a message; messages %v", sess.messages)
	}
	if runesOf(p, demonic) == 0 {
		t.Error("runes spent during the offering cooldown")
	}
	if p.Inventory().GetAmount(itemInfernalAshes) != 1 {
		t.Error("ashes offered during the cooldown")
	}
}

func TestCastDisabledGate(t *testing.T) {
	a, hooks := newTestArceuus(t)
	p, sess := newTestPlayer("disabled")
	ward := spellFor("ward of arceuus")
	giveRunes(p, ward)
	// Wire the AKD lock as the hub gate would (first-answer
	// *bool), as combatwiring does.
	game.Hooks.SpellDisabled = func(player *game.Player, book game.Spellbook, spellID int, spell game.CombatSpell) bool {
		ev := &plugins.SpellDisabledEvent{Player: player, Spellbook: book, SpellID: spellID, Spell: spell}
		a.lockArceuusSpell(ev)
		return ev.Disabled != nil && *ev.Disabled
	}
	t.Cleanup(func() { game.Hooks.SpellDisabled = nil })
	castAt(a, p, 100, "ward of arceuus")
	if !hasMessage(sess, akdRefusal) {
		t.Errorf("AKD refusal missing; messages %v", sess.messages)
	}
	if runesOf(p, ward) == 0 {
		t.Error("runes spent despite the disabled gate")
	}
	if attrCycle(p, game.ArceuusWardUntilAttribute) != 0 {
		t.Error("ward applied despite the disabled gate")
	}
	// The quest lift lets the cast through.
	hooks.questComplete = true
	castAt(a, p, 101, "ward of arceuus")
	if runesOf(p, ward) != 0 {
		t.Error("runes not spent after the quest lift")
	}
}

func TestCastLevelAndRunes(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("levels")
	setLevel(p, game.SkillMagic, 50)
	ward := spellFor("ward of arceuus")
	giveRunes(p, ward)
	castAt(a, p, 100, "ward of arceuus")
	if !hasMessage(sess, "You need a Magic level of 73 to cast this spell.") {
		t.Errorf("level refusal missing; messages %v", sess.messages)
	}
	setLevel(p, game.SkillMagic, 99)
	// Spend the soul runes: the rune refusal names them.
	p.Inventory().DeleteNumber(runeSoul, 4)
	castAt(a, p, 101, "ward of arceuus")
	if !hasMessage(sess, "You do not have enough Soul Runes to cast this spell.") {
		t.Errorf("rune refusal missing; messages %v", sess.messages)
	}
}

func TestCastClaimsOnlyOnArceuusBook(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("book")
	p.SetSpellbook(game.SpellbookNormal)
	if a.handleSpell(p, "ward of arceuus") {
		t.Error("claimed an Arceuus cast on the Normal book")
	}
	p.SetSpellbook(game.SpellbookArceuus)
	if a.handleSpell(p, "arceuus library teleport") {
		t.Error("claimed a teleport name")
	}
	if a.handleSpell(p, "wind strike") {
		t.Error("claimed a non-Arceuus name")
	}
}

func TestCastVisualsAndXP(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("visuals")
	mark := spellFor("mark of darkness")
	giveRunes(p, mark)
	castAt(a, p, 100, "mark of darkness")
	if gfx := p.Graphic(); gfx == nil || gfx.ID != 1852 {
		t.Errorf("cast graphic = %v, want 1852", gfx)
	}
	if anim := p.Animation(); anim == nil || anim.ID != selfImbueAnimation {
		t.Errorf("cast animation = %v, want %d", anim, selfImbueAnimation)
	}
	if !hasMessage(sess, "You have placed a Mark of Darkness upon yourself") {
		t.Errorf("cast message missing; messages %v", sess.messages)
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 70 {
		t.Errorf("Magic XP = %d, want 70", got)
	}
}

// ---- Ward / Shadow Veil stamps ----

func TestWardStampUsesCurrentLevel(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("ward")
	setLevel(p, game.SkillMagic, 99)
	setCurrent(p, game.SkillMagic, 80) // drained: Ward reads the current level
	giveRunes(p, spellFor("ward of arceuus"))
	castAt(a, p, 100, "ward of arceuus")
	if got := attrCycle(p, game.ArceuusWardUntilAttribute); got != 180 {
		t.Errorf("ward-until = %d, want 180 (100 + current 80)", got)
	}
}

func TestShadowVeilStampUsesBaseLevel(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("veil")
	setLevel(p, game.SkillMagic, 60)
	setCurrent(p, game.SkillMagic, 80) // boosted: Shadow Veil reads the base level
	giveRunes(p, spellFor("shadow veil"))
	castAt(a, p, 100, "shadow veil")
	if got := attrCycle(p, game.ArceuusShadowVeilUntilAttribute); got != 160 {
		t.Errorf("shadow-veil-until = %d, want 160 (100 + base 60)", got)
	}
	if gfx := p.Graphic(); gfx == nil || gfx.ID != 1881 {
		t.Errorf("cast graphic = %v, want 1881", gfx)
	}
}

// ---- Mark of Darkness ----

func TestMarkCountdownWarningAndFade(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("mark")
	setLevel(p, game.SkillMagic, 99)
	giveRunes(p, spellFor("mark of darkness"))
	castAt(a, p, 100, "mark of darkness")
	if got := attrCycle(p, game.ArceuusMarkUntilAttribute); got != 100+297 {
		t.Fatalf("mark-until = %d, want %d", got, 100+297)
	}
	// Warning at 10 ticks left: cycle 100+287.
	driveTicks(a, 101, 386)
	if hasMessage(sess, "about to run out") {
		t.Fatal("warning sent early")
	}
	driveTicks(a, 387, 387)
	if countMessage(sess, "Your Mark of Darkness is about to run out.") != 1 {
		t.Errorf("warning missing at 10 ticks left; messages %v", sess.messages)
	}
	driveTicks(a, 388, 396)
	if hasMessage(sess, "has faded away") {
		t.Fatal("fade sent early")
	}
	driveTicks(a, 397, 397)
	if !hasMessage(sess, "Your Mark of Darkness has faded away.") {
		t.Errorf("fade message missing; messages %v", sess.messages)
	}
	if gfx := p.Graphic(); gfx == nil || gfx.ID != markFadeGraphic {
		t.Errorf("fade graphic = %v, want %d", gfx, markFadeGraphic)
	}
	if _, ok := a.marks[p]; ok {
		t.Error("mark session survived the fade")
	}
}

func TestMarkRecastToken(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("markrecast")
	setLevel(p, game.SkillMagic, 99)
	mark := spellFor("mark of darkness")
	giveRunes(p, mark)
	castAt(a, p, 100, "mark of darkness")
	driveTicks(a, 101, 150)
	giveRunes(p, mark)
	castAt(a, p, 150, "mark of darkness") // recast: token retires the first countdown
	// The first countdown would fade at 397; the second at 447.
	driveTicks(a, 151, 397)
	if hasMessage(sess, "has faded away") {
		t.Fatal("first countdown faded despite the recast")
	}
	driveTicks(a, 398, 447)
	if countMessage(sess, "Your Mark of Darkness has faded away.") != 1 {
		t.Errorf("second countdown fade missing; messages %v", sess.messages)
	}
	if countMessage(sess, "about to run out") != 1 {
		t.Errorf("warning count wrong; messages %v", sess.messages)
	}
}

func TestMarkPurgingStaffDuration(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("markstaff")
	setLevel(p, game.SkillMagic, 99)
	p.Equipment().Set(game.WeaponSlot, game.NewItem(29594, 1))
	giveRunes(p, spellFor("mark of darkness"))
	castAt(a, p, 100, "mark of darkness")
	if got := attrCycle(p, game.ArceuusMarkUntilAttribute); got != 100+99*15 {
		t.Errorf("mark-until = %d, want %d (99 x3 x5 with a purging staff)", got, 100+99*15)
	}
}

// ---- Corruption ----

func TestCorruptionPrimeAndApply(t *testing.T) {
	a, _ := newTestArceuus(t)
	caster, _ := newTestPlayer("caster")
	target, _ := newTestPlayer("target")
	a.randFloat = func() float64 { return 0.25 } // the 50% coin lands
	giveRunes(caster, spellFor("lesser corruption"))
	castAt(a, caster, 100, "lesser corruption")
	if got := attrInt(caster, corruptionAttribute); got != 6 {
		t.Fatalf("primed corruption = %d, want 6", got)
	}
	if caster.GetAttribute(corruptionMarkedAttribute) != false {
		t.Error("marked stamp set without a Mark")
	}
	a.applyCorruption(caster, target)
	if attrInt(caster, corruptionAttribute) != 0 {
		t.Error("prime not cleared on application")
	}
	if gfx := target.Graphic(); gfx == nil || gfx.ID != corruptionLesserGraphic {
		t.Errorf("corruption graphic = %v, want %d", gfx, corruptionLesserGraphic)
	}
	// Drains [1,2,3] every 10 ticks from the application.
	setLevel(target, game.SkillPrayer, 50)
	driveTicks(a, 101, 109)
	if got := target.Skills().CurrentLevel(game.SkillPrayer); got != 50 {
		t.Fatalf("Prayer drained early: %d", got)
	}
	driveTicks(a, 110, 110)
	if got := target.Skills().CurrentLevel(game.SkillPrayer); got != 49 {
		t.Errorf("Prayer after first drain = %d, want 49", got)
	}
	driveTicks(a, 111, 120)
	if got := target.Skills().CurrentLevel(game.SkillPrayer); got != 47 {
		t.Errorf("Prayer after second drain = %d, want 47", got)
	}
	driveTicks(a, 121, 130)
	if got := target.Skills().CurrentLevel(game.SkillPrayer); got != 44 {
		t.Errorf("Prayer after third drain = %d, want 44", got)
	}
	driveTicks(a, 131, 140)
	if got := target.Skills().CurrentLevel(game.SkillPrayer); got != 44 {
		t.Errorf("Prayer drained past the third: %d", got)
	}
	if len(a.corruptions) != 0 {
		t.Error("corruption session survived its drains")
	}
}

func TestCorruptionCoinFails(t *testing.T) {
	a, _ := newTestArceuus(t)
	caster, _ := newTestPlayer("caster")
	target, _ := newTestPlayer("target")
	a.randFloat = func() float64 { return 0.75 } // the 50% coin fails
	giveRunes(caster, spellFor("greater corruption"))
	castAt(a, caster, 100, "greater corruption")
	a.applyCorruption(caster, target)
	if attrInt(caster, corruptionAttribute) != 0 {
		t.Error("prime not cleared on a failed coin (TS clears before the roll)")
	}
	if len(a.corruptions) != 0 {
		t.Error("drain started despite the failed coin")
	}
	if gfx := target.Graphic(); gfx != nil {
		t.Errorf("graphic played on a failed coin: %v", gfx)
	}
}

func TestCorruptionMarkedCertainAndFaster(t *testing.T) {
	a, _ := newTestArceuus(t)
	caster, _ := newTestPlayer("caster")
	target, _ := newTestPlayer("target")
	a.randFloat = func() float64 { return 0.99 } // would fail unmarked
	// Mark first, then prime: the marked stamp fixes at casting.
	giveRunes(caster, spellFor("mark of darkness"))
	castAt(a, caster, 100, "mark of darkness")
	giveRunes(caster, spellFor("greater corruption"))
	castAt(a, caster, 101, "greater corruption")
	if caster.GetAttribute(corruptionMarkedAttribute) != true {
		t.Fatal("marked stamp not set with a Mark up")
	}
	a.applyCorruption(caster, target)
	if gfx := target.Graphic(); gfx == nil || gfx.ID != corruptionGreaterGraphic {
		t.Errorf("corruption graphic = %v, want %d", gfx, corruptionGreaterGraphic)
	}
	// Marked drains [2,4,6] every 5 ticks.
	setLevel(target, game.SkillPrayer, 50)
	driveTicks(a, 102, 106)
	if got := target.Skills().CurrentLevel(game.SkillPrayer); got != 48 {
		t.Errorf("Prayer after marked first drain = %d, want 48", got)
	}
	driveTicks(a, 107, 111)
	if got := target.Skills().CurrentLevel(game.SkillPrayer); got != 44 {
		t.Errorf("Prayer after marked second drain = %d, want 44", got)
	}
	driveTicks(a, 112, 116)
	if got := target.Skills().CurrentLevel(game.SkillPrayer); got != 38 {
		t.Errorf("Prayer after marked third drain = %d, want 38", got)
	}
}

func TestCorruptionWardBlocks(t *testing.T) {
	a, _ := newTestArceuus(t)
	caster, _ := newTestPlayer("caster")
	target, _ := newTestPlayer("target")
	a.randFloat = func() float64 { return 0 }
	giveRunes(caster, spellFor("lesser corruption"))
	castAt(a, caster, 100, "lesser corruption")
	// A warded target is invalid: the prime stays (TS
	// returns before clearing).
	target.SetAttribute(game.ArceuusWardUntilAttribute, int64(200))
	a.applyCorruption(caster, target)
	if attrInt(caster, corruptionAttribute) != 6 {
		t.Error("prime cleared against a warded target")
	}
	if len(a.corruptions) != 0 {
		t.Error("drain started on a warded target")
	}
	// The drain also stops when the target wards mid-drain.
	target.SetAttribute(game.ArceuusWardUntilAttribute, nil)
	a.applyCorruption(caster, target)
	if len(a.corruptions) != 1 {
		t.Fatal("drain did not start on the unwarded target")
	}
	target.SetAttribute(game.ArceuusWardUntilAttribute, int64(200))
	driveTicks(a, 101, 101)
	if len(a.corruptions) != 0 {
		t.Error("drain survived the target warding")
	}
}

func TestCorruptionSharedCooldown(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("sharedcd")
	giveRunes(p, spellFor("lesser corruption"))
	castAt(a, p, 100, "lesser corruption")
	giveRunes(p, spellFor("greater corruption"))
	castAt(a, p, 101, "greater corruption")
	if !hasMessage(sess, "You can only cast corruption spells every 30 seconds.") {
		t.Errorf("shared cooldown message missing; messages %v", sess.messages)
	}
	if attrInt(p, corruptionAttribute) != 6 {
		t.Error("greater corruption re-primed inside the shared cooldown")
	}
}

// ---- Death Charge ----

func TestDeathChargeCastAndFade(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("deathcharge")
	giveRunes(p, spellFor("death charge"))
	castAt(a, p, 100, "death charge")
	if got := attrCycle(p, deathChargeUntilAttribute); got != 200 {
		t.Fatalf("death-charge-until = %d, want 200", got)
	}
	if sess.varbits[9001] != 1 || sess.varbits[9002] != 1 {
		t.Errorf("cast varbits = %v, want cooldown+active 1", sess.varbits)
	}
	if !hasMessage(sess, deathChargeCastMessage) {
		t.Errorf("cast message missing; messages %v", sess.messages)
	}
	if len(sess.sounds) != 1 || sess.sounds[0] != deathChargeCastSound {
		t.Errorf("cast sounds = %v, want [%d]", sess.sounds, deathChargeCastSound)
	}
	// Recast while pending: the pending message.
	giveRunes(p, spellFor("death charge"))
	castAt(a, p, 150, "death charge")
	if !hasMessage(sess, deathChargePendingMessage) {
		t.Errorf("pending message missing; messages %v", sess.messages)
	}
	// At +100 the charge fades: varbits down, faded line, sound.
	driveTicks(a, 151, 200)
	if sess.varbits[9001] != 0 || sess.varbits[9002] != 0 {
		t.Errorf("fade varbits = %v, want 0/0", sess.varbits)
	}
	if !hasMessage(sess, deathChargeFadedMessage) {
		t.Errorf("faded message missing; messages %v", sess.messages)
	}
	if len(sess.sounds) != 2 || sess.sounds[1] != deathChargeFadeSound {
		t.Errorf("sounds = %v, want cast+fade", sess.sounds)
	}
	if p.GetAttribute(deathChargeUntilAttribute) != nil {
		t.Error("until not cleared on fade")
	}
	// The cooldown also ended at +100: a fresh cast pays.
	giveRunes(p, spellFor("death charge"))
	castAt(a, p, 201, "death charge")
	if got := attrCycle(p, deathChargeUntilAttribute); got != 301 {
		t.Errorf("recast until = %d, want 301", got)
	}
}

func TestDeathChargeCooldownMessageAfterSpend(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("dcspent")
	giveRunes(p, spellFor("death charge"))
	castAt(a, p, 100, "death charge")
	// Spend it (until cleared, cooldown still running):
	// the plain cooldown line, not the pending one.
	p.SetAttribute(deathChargeUntilAttribute, nil)
	giveRunes(p, spellFor("death charge"))
	castAt(a, p, 150, "death charge")
	if !hasMessage(sess, deathChargeCooldownMessage) {
		t.Errorf("cooldown message missing; messages %v", sess.messages)
	}
	if hasMessage(sess, deathChargePendingMessage) {
		t.Error("pending message sent for a spent charge")
	}
}

func TestDeathChargeKillTrigger(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("dckill")
	giveRunes(p, spellFor("death charge"))
	castAt(a, p, 100, "death charge")
	p.GetCombat().SetSpecialPercentage(50)
	npc := game.NewNPC(3036, game.Location{X: 3205, Y: 3200, Z: 0})
	npc.SetRegistered(true)
	npc.GetCombat().AddDamage(&p.Mobile, 10)
	// Production carries the last damager on the event
	// (captured at death start before the damage map
	// clears); the handler reads it from there.
	a.onNpcDeath(&plugins.NpcDeathEvent{NPC: npc, NpcID: 3036, LastDamager: p})
	if p.GetAttribute(deathChargeUntilAttribute) != nil {
		t.Error("charge not spent on the kill")
	}
	if sess.varbits[9002] != 0 {
		t.Error("active varbit not lowered on the kill")
	}
	if gfx := p.Graphic(); gfx == nil || gfx.ID != deathChargeEndGraphic {
		t.Errorf("end graphic = %v, want %d", gfx, deathChargeEndGraphic)
	}
	if !hasMessage(sess, deathChargeRestoredMessage) {
		t.Errorf("restored message missing; messages %v", sess.messages)
	}
	if got := p.GetCombat().SpecialPercentage(); got != 65 {
		t.Errorf("special = %d, want 65 (50+15)", got)
	}
	// The expiry task then only lowers the cooldown varbit:
	// no fade line for a spent charge.
	driveTicks(a, 101, 200)
	if sess.varbits[9001] != 0 {
		t.Error("cooldown varbit not lowered at expiry")
	}
	if hasMessage(sess, deathChargeFadedMessage) {
		t.Error("fade line sent for a spent charge")
	}
}

func TestDeathChargeKillConditions(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("dccond")
	giveRunes(p, spellFor("death charge"))
	castAt(a, p, 100, "death charge")
	// Too far: 17 tiles east (footprint distance 17 > 16).
	far := game.NewNPC(3036, game.Location{X: 3217, Y: 3200, Z: 0})
	far.SetRegistered(true)
	far.GetCombat().AddDamage(&p.Mobile, 10)
	if a.useDeathCharge(p, far) {
		t.Error("charge spent on a kill 17 tiles away")
	}
	// Attacked by a player within 10 ticks: refused.
	other, _ := newTestPlayer("attacker")
	other.GetCombat() // binds the player identity SetUnderAttack reads
	p.GetCombat().SetUnderAttack(&other.Mobile)
	near := game.NewNPC(3036, game.Location{X: 3205, Y: 3200, Z: 0})
	near.SetRegistered(true)
	near.GetCombat().AddDamage(&p.Mobile, 10)
	if a.useDeathCharge(p, near) {
		t.Error("charge spent inside the PvP window")
	}
	// 11 ticks later the window passes.
	driveTicks(a, 101, 111)
	if !a.useDeathCharge(p, near) {
		t.Error("charge not spent after the PvP window")
	}
	// No charge: nothing.
	if a.useDeathCharge(p, near) {
		t.Error("charge spent twice")
	}
	// A full special bar still spends the charge.
	giveRunes(p, spellFor("death charge"))
	castAt(a, p, 200, "death charge")
	p.GetCombat().SetSpecialPercentage(100)
	if !a.useDeathCharge(p, near) {
		t.Error("charge not spent with a full bar")
	}
	if got := p.GetCombat().SpecialPercentage(); got != 100 {
		t.Errorf("special = %d, want 100 (capped)", got)
	}
}

// ---- Degrime ----

func TestDegrimeCleansAllEligible(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("degrime")
	give(p, 199, 2) // grimy guam x2 (one stack: setId keeps the amount)
	give(p, 205, 1) // grimy harralander
	give(p, 995, 50)
	giveRunes(p, spellFor("degrime"))
	castAt(a, p, 100, "degrime")
	if got := p.Inventory().GetAmount(249); got != 2 {
		t.Errorf("clean guam = %d, want 2", got)
	}
	if got := p.Inventory().GetAmount(255); got != 1 {
		t.Errorf("clean harralander = %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(199); got != 0 {
		t.Errorf("grimy guam left = %d, want 0", got)
	}
	// XP: two guam entries + harralander = (25+25+63)
	// tenths / 20 = 5 (TS (2.5+2.5+6.3)/2 = 5.65, truncated).
	if got := p.Skills().Experience(game.SkillHerblore); got != 5 {
		t.Errorf("Herblore XP = %d, want 5", got)
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 83 {
		t.Errorf("Magic XP = %d, want 83", got)
	}
}

func TestDegrimeLevelGateAndBoost(t *testing.T) {
	a, hooks := newTestArceuus(t)
	p, sess := newTestPlayer("degrimegate")
	setLevel(p, game.SkillHerblore, 18)
	give(p, 205, 1) // harralander needs 20
	giveRunes(p, spellFor("degrime"))
	castAt(a, p, 100, "degrime")
	if !hasMessage(sess, "You don't have any grimy herbs to clean.") {
		t.Errorf("no-herbs refusal missing; messages %v", sess.messages)
	}
	if runesOf(p, spellFor("degrime")) == 0 {
		t.Error("runes spent despite no eligible herbs")
	}
	// A +5 boost makes it eligible (18+5 >= 20).
	hooks.herbloreBoost = 5
	castAt(a, p, 101, "degrime")
	if got := p.Inventory().GetAmount(255); got != 1 {
		t.Errorf("clean harralander = %d, want 1 with the boost", got)
	}
	// A negative boost never lowers the checked level.
	setLevel(p, game.SkillHerblore, 20)
	hooks.herbloreBoost = -10
	give(p, 205, 1)
	giveRunes(p, spellFor("degrime"))
	castAt(a, p, 102, "degrime")
	if got := p.Inventory().GetAmount(255); got != 2 {
		t.Errorf("clean harralander = %d, want 2 (negative boost ignored)", got)
	}
}

// ---- Vile Vigour ----

func TestVileVigourMath(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("vigour")
	setLevel(p, game.SkillPrayer, 99)
	setCurrent(p, game.SkillPrayer, 30)
	p.SetRunEnergyUnits(4000) // 40%
	giveRunes(p, spellFor("vile vigour"))
	castAt(a, p, 100, "vile vigour")
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 0 {
		t.Errorf("Prayer = %d, want 0 (30 spent)", got)
	}
	if got := p.GetRunEnergyUnits(); got != 7000 {
		t.Errorf("run energy = %d, want 7000 (40%%+30)", got)
	}
	if len(sess.runEnergies) == 0 || sess.runEnergies[len(sess.runEnergies)-1] != 7000 {
		t.Errorf("run energy sends = %v, want last 7000", sess.runEnergies)
	}
	// More Prayer than missing energy: only the fill is spent.
	driveTicks(a, 101, 117)
	setCurrent(p, game.SkillPrayer, 80)
	p.SetRunEnergyUnits(4000)
	giveRunes(p, spellFor("vile vigour"))
	castAt(a, p, 117, "vile vigour")
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 20 {
		t.Errorf("Prayer = %d, want 20 (60 spent)", got)
	}
	if got := p.GetRunEnergyUnits(); got != game.RunEnergyMaxUnits {
		t.Errorf("run energy = %d, want full", got)
	}
	// A partial percent costs a whole point (residual (c)).
	driveTicks(a, 118, 134)
	setCurrent(p, game.SkillPrayer, 5)
	p.SetRunEnergyUnits(9950) // 99.5%
	giveRunes(p, spellFor("vile vigour"))
	castAt(a, p, 134, "vile vigour")
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 4 {
		t.Errorf("Prayer = %d, want 4 (partial percent rounds up)", got)
	}
	if got := p.GetRunEnergyUnits(); got != game.RunEnergyMaxUnits {
		t.Errorf("run energy = %d, want full", got)
	}
}

func TestVileVigourBlocked(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("vigourblocked")
	p.SetRunEnergyUnits(game.RunEnergyMaxUnits)
	giveRunes(p, spellFor("vile vigour"))
	castAt(a, p, 100, "vile vigour")
	if !hasMessage(sess, "You're already at maximum run energy.") {
		t.Errorf("max-energy refusal missing; messages %v", sess.messages)
	}
	p.SetRunEnergyUnits(5000)
	setCurrent(p, game.SkillPrayer, 0)
	castAt(a, p, 101, "vile vigour")
	if !hasMessage(sess, "You don't have enough prayer points to cast that spell.") {
		t.Errorf("no-prayer refusal missing; messages %v", sess.messages)
	}
	if runesOf(p, spellFor("vile vigour")) == 0 {
		t.Error("runes spent despite the refusals")
	}
	// The 17-tick cooldown (10.2s) carries the 10-second line.
	setCurrent(p, game.SkillPrayer, 50)
	castAt(a, p, 102, "vile vigour") // fills to 100%, spends all 50 Prayer
	p.SetRunEnergyUnits(5000)        // drain, so the pre-check passes and the cooldown speaks
	setCurrent(p, game.SkillPrayer, 50)
	giveRunes(p, spellFor("vile vigour"))
	castAt(a, p, 103, "vile vigour")
	if !hasMessage(sess, "You can only cast Vile Vigour every 10 seconds.") {
		t.Errorf("cooldown message missing; messages %v", sess.messages)
	}
}
