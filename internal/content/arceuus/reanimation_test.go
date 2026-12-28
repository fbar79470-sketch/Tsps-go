// Reanimation tests (Slice D2): the tier matrix, the cast
// flow, Zealot's robes, the Prayer XP reward, and the A
// Kingdom Divided lock exemption.
package arceuus

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Fixture head item ids: the goblin head's cache id from
// the Phase 63 probe (13447); the rest are fixture ids the
// fake definition source names (the cast reads names, not
// ids, so any id with the right name stands in).
const (
	goblinHeadID    = 13447
	dogHeadID       = 99001
	hellhoundHeadID = 99002
	dragonHeadID    = 99003
	wombatHeadID    = 99004
	zealotHelmID    = 99011
	zealotTopID     = 99012
	zealotBottomID  = 99013
	zealotBootsID   = 99014
)

// reanimFixture is the per-test reanimation wiring: the
// recorded spawns.
type reanimFixture struct {
	spawns []struct {
		id    int
		loc   game.Location
		owner *game.Player
		npc   *game.NPC
	}
}

// newReanimArceuus builds a test arceuus with the
// head-consumed emit routed to the Zealot's robes handler
// (the hub subscription's test form) and a recording NPC
// spawner.
func newReanimArceuus(t *testing.T) (*arceuus, *reanimFixture) {
	t.Helper()
	a, _ := newTestArceuus(t)
	fx := &reanimFixture{}
	base := a.emit
	a.emit = func(name string, payload any) {
		if name == headConsumedEvent {
			if req, ok := payload.(*HeadConsumedPayload); ok {
				a.maybeSaveHead(req)
				return
			}
		}
		base(name, payload)
	}
	a.spawnNpc = func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		fx.spawns = append(fx.spawns, struct {
			id    int
			loc   game.Location
			owner *game.Player
			npc   *game.NPC
		}{id, loc, owner, npc})
		return npc
	}
	return a, fx
}

// reanimPlayer builds a test player whose definition source
// also names the fixture heads.
func reanimPlayer(name string) (*game.Player, *fakeSession) {
	p, sess := newTestPlayer(name)
	p.SetItemDefinitions(fakeItemDefs{
		names: map[int]string{
			runeAir: "Air rune", runeEarth: "Earth rune", runeFire: "Fire rune",
			runeMind: "Mind rune", runeBody: "Body rune",
			runeNature: "Nature rune", runeDeath: "Death rune", runeCosmic: "Cosmic rune",
			runeBlood: "Blood rune", runeSoul: "Soul rune", runeWrath: "Wrath rune",
			995:             "Coins",
			goblinHeadID:    "Ensouled goblin head",
			dogHeadID:       "Ensouled dog head",
			hellhoundHeadID: "Ensouled hellhound head",
			dragonHeadID:    "Ensouled dragon head",
			wombatHeadID:    "Ensouled wombat head",
		},
		stackable: map[int]bool{
			runeAir: true, runeEarth: true, runeFire: true, runeMind: true, runeBody: true,
			runeNature: true, runeDeath: true, runeCosmic: true, runeBlood: true, runeSoul: true,
			runeWrath: true, 995: true,
		},
	})
	return p, sess
}

// castOnHead drives one reanimation cast: the head goes in
// the first free slot, the tier's runes are given, and the
// spell-on-item event fires at cycle 100.
func castOnHead(a *arceuus, p *game.Player, spellName string, headID int) *plugins.SpellOnItemEvent {
	spell := reanimationFor(spellName)
	if spell != nil {
		giveRunes(p, spell)
	}
	give(p, headID, 1)
	slot := -1
	for i, item := range p.Inventory().Items() {
		if item.IsValid() && item.ID() == headID {
			slot = i
			break
		}
	}
	a.processTick(100)
	event := &plugins.SpellOnItemEvent{
		Player: p, SpellName: spellName, ItemID: headID, Slot: slot, Cycle: 100,
	}
	a.castReanimationOnItem(event)
	return event
}

func TestReanimationTables(t *testing.T) {
	// The four rows (ArceuusItemSpells.ts:25-28, 35-38).
	want := []struct {
		name    string
		spellID int
		level   int
		xp      int
		runes   [][2]int
	}{
		{"basic reanimation", 11997, 16, 32, [][2]int{{559, 4}, {561, 2}}},
		{"adept reanimation", 2885, 41, 80, [][2]int{{559, 4}, {561, 3}, {566, 1}}},
		{"expert reanimation", 6208, 72, 138, [][2]int{{565, 1}, {561, 3}, {566, 2}}},
		{"master reanimation", 6888, 90, 170, [][2]int{{565, 2}, {561, 4}, {566, 4}}},
	}
	if len(reanimationSpells) != len(want) {
		t.Fatalf("reanimationSpells = %d rows, want %d", len(reanimationSpells), len(want))
	}
	for i, w := range want {
		spell := &reanimationSpells[i]
		if spell.name != w.name || spell.spellID != w.spellID || spell.level != w.level || spell.xp != w.xp {
			t.Errorf("row %d: got %+v, want %q/%d/%d/%d", i, spell, w.name, w.spellID, w.level, w.xp)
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
		if spell.cooldown != "" || spell.castDelay || spell.thrall != nil {
			t.Errorf("row %d (%s): cooldown/delay/thrall set on an item spell", i, w.name)
		}
		if got := tierForSpell(spell); got != i {
			t.Errorf("%s tier = %d, want %d", w.name, got, i)
		}
		if reanimationFor(w.name) != spell {
			t.Errorf("%s did not resolve by name", w.name)
		}
	}
	if reanimationFor("Superheat Item") != nil || reanimationFor("") != nil {
		t.Error("a non-reanimation name resolved")
	}
	// NPC_BY_HEAD: all 23 heads, tiers by the TS ranges.
	heads := map[string]int{
		"goblin": 7018, "monkey": 7019, "imp": 7020, "minotaur": 7021, "scorpion": 7022, "bear": 7023, "unicorn": 7024,
		"dog": 7025, "chaos druid": 7026, "giant": 7027, "ogre": 7028, "elf": 7029, "troll": 7030, "horror": 7031,
		"kalphite": 7032, "dagannoth": 7033, "bloodveld": 7034, "tzhaar": 7035, "demon": 7036, "hellhound": 11463,
		"aviansie": 7037, "abyssal": 7038, "dragon": 7039,
	}
	if len(npcByHead) != len(heads) {
		t.Fatalf("npcByHead = %d heads, want %d", len(npcByHead), len(heads))
	}
	for name, id := range heads {
		if npcByHead[name] != id {
			t.Errorf("npcByHead[%q] = %d, want %d", name, npcByHead[name], id)
		}
	}
	tiers := map[int]int{
		7018: tierBasic, 7024: tierBasic, 7025: tierAdept, 7031: tierAdept,
		7032: tierExpert, 7036: tierExpert, 11463: tierExpert,
		7037: tierMaster, 7039: tierMaster,
	}
	for id, tier := range tiers {
		if got := tierForNpcID(id); got != tier {
			t.Errorf("tierForNpcID(%d) = %d, want %d", id, got, tier)
		}
	}
	// The Prayer XP table covers exactly the 23 creatures.
	if len(prayerXPByNpcID) != 23 {
		t.Fatalf("prayerXPByNpcID = %d rows, want 23", len(prayerXPByNpcID))
	}
	for _, id := range heads {
		if prayerXPByNpcID[id] <= 0 {
			t.Errorf("no Prayer XP for npc %d", id)
		}
	}
	if prayerXPByNpcID[7018] != 130 || prayerXPByNpcID[11463] != 1200 || prayerXPByNpcID[7039] != 1560 {
		t.Errorf("Prayer XP endpoints wrong: goblin %d hellhound %d dragon %d",
			prayerXPByNpcID[7018], prayerXPByNpcID[11463], prayerXPByNpcID[7039])
	}
	// The Zealot gamevals, in bone-altars.json order.
	wantPieces := []string{"shades_prayer_helm", "shades_prayer_top", "shades_prayer_bottom", "shades_prayer_boots"}
	if len(ZealotPieceGamevals) != len(wantPieces) {
		t.Fatalf("ZealotPieceGamevals = %v", ZealotPieceGamevals)
	}
	for i, name := range wantPieces {
		if ZealotPieceGamevals[i] != name {
			t.Errorf("ZealotPieceGamevals[%d] = %q, want %q", i, ZealotPieceGamevals[i], name)
		}
	}
}

func TestReanimationBasicCast(t *testing.T) {
	a, fx := newReanimArceuus(t)
	p, _ := reanimPlayer("basic")
	event := castOnHead(a, p, "Basic Reanimation", goblinHeadID)
	if !event.Handled {
		t.Fatal("basic reanimation not claimed")
	}
	if len(fx.spawns) != 1 {
		t.Fatalf("spawns = %d, want 1", len(fx.spawns))
	}
	spawn := fx.spawns[0]
	if spawn.id != 7018 {
		t.Errorf("spawn id = %d, want 7018", spawn.id)
	}
	if spawn.loc != p.Location() {
		t.Errorf("spawn loc = %v, want the player's tile %v", spawn.loc, p.Location())
	}
	if spawn.owner != p || spawn.npc.Owner() != p {
		t.Error("spawn owner is not the caster")
	}
	if got := p.Inventory().GetAmount(goblinHeadID); got != 0 {
		t.Errorf("goblin heads left = %d, want 0 (consumed)", got)
	}
	if runesOf(p, reanimationFor("basic reanimation")) != 0 {
		t.Error("runes not spent")
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 32 {
		t.Errorf("Magic XP = %d, want 32", got)
	}
	if anim := p.Animation(); anim == nil || anim.ID != reanimationAnimation {
		t.Errorf("cast animation = %v, want %d", anim, reanimationAnimation)
	}
	if gfx := p.Graphic(); gfx == nil || gfx.ID != reanimationGraphic {
		t.Errorf("cast graphic = %v, want %d", gfx, reanimationGraphic)
	}
}

func TestReanimationTierMatrix(t *testing.T) {
	a, fx := newReanimArceuus(t)
	// Each tier on its own head spawns its creature.
	cases := []struct {
		spell string
		head  int
		npcID int
		xp    int
	}{
		{"Adept Reanimation", dogHeadID, 7025, 80},
		{"Expert Reanimation", hellhoundHeadID, 11463, 138},
		{"Master Reanimation", dragonHeadID, 7039, 170},
	}
	for _, c := range cases {
		p, _ := reanimPlayer("tier")
		castOnHead(a, p, c.spell, c.head)
		if len(fx.spawns) == 0 || fx.spawns[len(fx.spawns)-1].id != c.npcID {
			t.Errorf("%s on head %d: spawns %v, want npc %d", c.spell, c.head, fx.spawns, c.npcID)
			continue
		}
		if got := p.Skills().Experience(game.SkillMagic); got != c.xp {
			t.Errorf("%s Magic XP = %d, want %d", c.spell, got, c.xp)
		}
		if got := p.Inventory().GetAmount(c.head); got != 0 {
			t.Errorf("%s: heads left = %d, want 0", c.spell, got)
		}
	}
	// Wrong tiers refuse in both directions (the TS exact
	// match): Basic on a dragon head, and Master on a
	// goblin head.
	for _, c := range []struct {
		spell string
		head  int
	}{
		{"Basic Reanimation", dragonHeadID},
		{"Master Reanimation", goblinHeadID},
		{"Adept Reanimation", goblinHeadID},
		{"Expert Reanimation", dogHeadID},
	} {
		p, sess := reanimPlayer("wrongtier")
		before := len(fx.spawns)
		event := castOnHead(a, p, c.spell, c.head)
		if !event.Handled {
			t.Errorf("%s on head %d: not claimed", c.spell, c.head)
		}
		if !hasMessage(sess, reanimationRefusal) {
			t.Errorf("%s on head %d: refusal missing; messages %v", c.spell, c.head, sess.messages)
		}
		if len(fx.spawns) != before {
			t.Errorf("%s on head %d: spawned despite the refusal", c.spell, c.head)
		}
		if got := p.Inventory().GetAmount(c.head); got != 1 {
			t.Errorf("%s on head %d: heads = %d, want 1 (kept)", c.spell, c.head, got)
		}
		if runesOf(p, reanimationFor(c.spell)) == 0 {
			t.Errorf("%s on head %d: runes spent despite the refusal", c.spell, c.head)
		}
	}
}

func TestReanimationRefusals(t *testing.T) {
	a, fx := newReanimArceuus(t)
	// A non-head item refuses with the head line.
	p, sess := reanimPlayer("nonhead")
	event := castOnHead(a, p, "Basic Reanimation", 995)
	if !event.Handled || !hasMessage(sess, reanimationRefusal) {
		t.Errorf("coins cast: handled %v messages %v", event.Handled, sess.messages)
	}
	// An ensouled head of no known creature refuses too.
	p2, sess2 := reanimPlayer("wombat")
	castOnHead(a, p2, "Master Reanimation", wombatHeadID)
	if !hasMessage(sess2, reanimationRefusal) {
		t.Errorf("wombat refusal missing; messages %v", sess2.messages)
	}
	if len(fx.spawns) != 0 {
		t.Errorf("spawns = %d, want 0", len(fx.spawns))
	}
	// Another spell's name is not claimed at all.
	p3, _ := reanimPlayer("other")
	event3 := castOnHead(a, p3, "Superheat Item", goblinHeadID)
	if event3.Handled {
		t.Error("Superheat Item claimed by reanimation")
	}
	// A stale slot (the item moved) ends the claimed cast
	// silently: no message, no spawn, head kept.
	p4, sess4 := reanimPlayer("stale")
	giveRunes(p4, reanimationFor("basic reanimation"))
	give(p4, goblinHeadID, 1)
	a.processTick(100)
	event4 := &plugins.SpellOnItemEvent{Player: p4, SpellName: "Basic Reanimation", ItemID: dragonHeadID, Slot: 0, Cycle: 100}
	a.castReanimationOnItem(event4)
	if !event4.Handled {
		t.Error("stale-slot cast not claimed")
	}
	if len(sess4.messages) != 0 {
		t.Errorf("stale-slot cast sent messages %v", sess4.messages)
	}
	if len(fx.spawns) != 0 || p4.Inventory().GetAmount(goblinHeadID) != 1 {
		t.Error("stale-slot cast spawned or consumed")
	}
	// The Magic level gate (canCast): 10 Magic cannot cast
	// Basic (16).
	p5, sess5 := reanimPlayer("lowlevel")
	setLevel(p5, game.SkillMagic, 10)
	castOnHead(a, p5, "Basic Reanimation", goblinHeadID)
	if !hasMessage(sess5, "You need a Magic level of 16 to cast this spell.") {
		t.Errorf("level refusal missing; messages %v", sess5.messages)
	}
	if len(fx.spawns) != 0 || p5.Inventory().GetAmount(goblinHeadID) != 1 {
		t.Error("low-level cast spawned or consumed")
	}
	// The rune gate: no nature runes.
	p6, sess6 := reanimPlayer("norunes")
	give(p6, runeBody, 4)
	give(p6, goblinHeadID, 1)
	slot := -1
	for i, item := range p6.Inventory().Items() {
		if item.IsValid() && item.ID() == goblinHeadID {
			slot = i
		}
	}
	a.processTick(100)
	a.castReanimationOnItem(&plugins.SpellOnItemEvent{Player: p6, SpellName: "Basic Reanimation", ItemID: goblinHeadID, Slot: slot, Cycle: 100})
	if !hasMessage(sess6, "You do not have enough Nature Runes to cast this spell.") {
		t.Errorf("rune refusal missing; messages %v", sess6.messages)
	}
	if len(fx.spawns) != 0 || p6.Inventory().GetAmount(goblinHeadID) != 1 {
		t.Error("runeless cast spawned or consumed")
	}
}

func TestReanimationZealotSave(t *testing.T) {
	a, fx := newReanimArceuus(t)
	a.zealotPieces = map[int]bool{zealotHelmID: true, zealotTopID: true, zealotBottomID: true, zealotBootsID: true}
	// One piece worn, the roll lands: the head is saved,
	// the cast still spawns and grants XP.
	a.randFloat = func() float64 { return 0 }
	p, sess := reanimPlayer("zealot")
	p.Equipment().Set(game.HeadSlot, game.NewItem(zealotHelmID, 1))
	castOnHead(a, p, "Basic Reanimation", goblinHeadID)
	if got := p.Inventory().GetAmount(goblinHeadID); got != 1 {
		t.Errorf("heads = %d, want 1 (saved)", got)
	}
	if !hasMessage(sess, headSavedMessage) {
		t.Errorf("saved message missing; messages %v", sess.messages)
	}
	if len(fx.spawns) != 1 {
		t.Errorf("spawns = %d, want 1 (the cast still happens)", len(fx.spawns))
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 32 {
		t.Errorf("Magic XP = %d, want 32", got)
	}
	if runesOf(p, reanimationFor("basic reanimation")) != 0 {
		t.Error("runes not spent on a saved cast")
	}
	// One piece, the roll misses (0.99 >= 0.0125): consumed.
	a.randFloat = func() float64 { return 0.99 }
	p2, sess2 := reanimPlayer("zealotmiss")
	p2.Equipment().Set(game.HeadSlot, game.NewItem(zealotHelmID, 1))
	castOnHead(a, p2, "Basic Reanimation", goblinHeadID)
	if got := p2.Inventory().GetAmount(goblinHeadID); got != 0 {
		t.Errorf("heads = %d, want 0 (consumed)", got)
	}
	if hasMessage(sess2, headSavedMessage) {
		t.Error("saved message sent on a missed roll")
	}
	// The chance is cumulative: four pieces at 0.04 (< 0.05)
	// save; at 0.06 they do not. A per-piece roll would
	// need four rolls; the single roll at 0.04 pins the
	// cumulative reading.
	wearAll := func(p *game.Player) {
		p.Equipment().Set(game.HeadSlot, game.NewItem(zealotHelmID, 1))
		p.Equipment().Set(game.BodySlot, game.NewItem(zealotTopID, 1))
		p.Equipment().Set(game.LegSlot, game.NewItem(zealotBottomID, 1))
		p.Equipment().Set(game.FeetSlot, game.NewItem(zealotBootsID, 1))
	}
	a.randFloat = func() float64 { return 0.04 }
	p3, _ := reanimPlayer("zealotall")
	wearAll(p3)
	if got := a.zealotPiecesWorn(p3); got != 4 {
		t.Fatalf("zealotPiecesWorn = %d, want 4", got)
	}
	castOnHead(a, p3, "Basic Reanimation", goblinHeadID)
	if got := p3.Inventory().GetAmount(goblinHeadID); got != 1 {
		t.Errorf("heads = %d, want 1 (4 pieces, roll 0.04 < 0.05)", got)
	}
	a.randFloat = func() float64 { return 0.06 }
	p4, _ := reanimPlayer("zealotallmiss")
	wearAll(p4)
	castOnHead(a, p4, "Basic Reanimation", goblinHeadID)
	if got := p4.Inventory().GetAmount(goblinHeadID); got != 0 {
		t.Errorf("heads = %d, want 0 (4 pieces, roll 0.06 >= 0.05)", got)
	}
	// No pieces installed: even a 0 roll saves nothing.
	a.zealotPieces = nil
	a.randFloat = func() float64 { return 0 }
	p5, _ := reanimPlayer("zealotnone")
	p5.Equipment().Set(game.HeadSlot, game.NewItem(zealotHelmID, 1))
	castOnHead(a, p5, "Basic Reanimation", goblinHeadID)
	if got := p5.Inventory().GetAmount(goblinHeadID); got != 0 {
		t.Errorf("heads = %d, want 0 (no pieces resolved)", got)
	}
}

func TestReanimationPrayerXP(t *testing.T) {
	a, _ := newReanimArceuus(t)
	owner, _ := reanimPlayer("owner")
	other, _ := reanimPlayer("other")
	kill := func(npcID int, npcOwner, killer *game.Player) {
		npc := game.NewNPC(npcID, game.Location{X: 3205, Y: 3200, Z: 0})
		if npcOwner != nil {
			npc.SetOwner(npcOwner)
		}
		a.rewardReanimationKill(&plugins.NpcDeathEvent{Killer: killer, NPC: npc, NpcID: npcID})
	}
	// The owner kills their goblin: 130 Prayer XP.
	kill(7018, owner, owner)
	if got := owner.Skills().Experience(game.SkillPrayer); got != 130 {
		t.Errorf("Prayer XP = %d, want 130", got)
	}
	// Another player kills it: nobody is rewarded.
	kill(7018, owner, other)
	if got := owner.Skills().Experience(game.SkillPrayer); got != 130 {
		t.Errorf("Prayer XP = %d, want 130 (unchanged)", got)
	}
	if got := other.Skills().Experience(game.SkillPrayer); got != 0 {
		t.Errorf("killer Prayer XP = %d, want 0", got)
	}
	// An unowned reanimated creature rewards nobody.
	kill(7039, nil, owner)
	if got := owner.Skills().Experience(game.SkillPrayer); got != 130 {
		t.Errorf("Prayer XP = %d, want 130 (unchanged)", got)
	}
	// The dragon pays 1560 to its owner-killer.
	kill(7039, owner, owner)
	if got := owner.Skills().Experience(game.SkillPrayer); got != 130+1560 {
		t.Errorf("Prayer XP = %d, want %d", got, 130+1560)
	}
	// A non-reanimated NPC pays nothing, and a killerless
	// death is inert.
	kill(3036, owner, owner)
	kill(7018, owner, nil)
	if got := owner.Skills().Experience(game.SkillPrayer); got != 130+1560 {
		t.Errorf("Prayer XP = %d, want %d (unchanged)", got, 130+1560)
	}
}

func TestReanimationAKDExempt(t *testing.T) {
	a, fx := newReanimArceuus(t)
	// The lock's disabled gate, wired as the hub gate would
	// (the TestCastDisabledGate shape): reanimations are in
	// the open set, thralls are not.
	game.Hooks.SpellDisabled = func(player *game.Player, book game.Spellbook, spellID int, spell game.CombatSpell) bool {
		ev := &plugins.SpellDisabledEvent{Player: player, Spellbook: book, SpellID: spellID, Spell: spell}
		a.lockArceuusSpell(ev)
		return ev.Disabled != nil && *ev.Disabled
	}
	t.Cleanup(func() { game.Hooks.SpellDisabled = nil })
	for _, spell := range reanimationSpells {
		ev := &plugins.SpellDisabledEvent{Player: mustPlayer(t), Spellbook: game.SpellbookArceuus, SpellID: spell.spellID}
		a.lockArceuusSpell(ev)
		if ev.Disabled != nil && *ev.Disabled {
			t.Errorf("%s disabled by the AKD lock, want exempt", spell.name)
		}
	}
	// A thrall spell is locked (not in the open set).
	ev := &plugins.SpellDisabledEvent{Player: mustPlayer(t), Spellbook: game.SpellbookArceuus, SpellID: 25511}
	a.lockArceuusSpell(ev)
	if ev.Disabled == nil || !*ev.Disabled {
		t.Error("resurrect lesser ghost not disabled by the AKD lock")
	}
	// End to end: the reanimation cast pays through the
	// gate and spawns.
	p, sess := reanimPlayer("akd")
	castOnHead(a, p, "Basic Reanimation", goblinHeadID)
	if len(fx.spawns) != 1 {
		t.Errorf("spawns = %d, want 1 (the lock does not block reanimation)", len(fx.spawns))
	}
	if hasMessage(sess, akdRefusal) {
		t.Errorf("AKD refusal sent for a reanimation; messages %v", sess.messages)
	}
}

// mustPlayer builds a bare test player for lock probes.
func mustPlayer(t *testing.T) *game.Player {
	t.Helper()
	p, _ := newTestPlayer("probe")
	return p
}
