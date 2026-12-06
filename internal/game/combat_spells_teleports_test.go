package game

import (
	"testing"
)

// expectedTeleportSpell is one row of the 46-spell
// table, in teleportSpellDefs order.
type expectedTeleportSpell struct {
	name         string
	book         Spellbook
	level        int
	xp           float64
	runes        []Item
	dest         Location
	group        bool
	questKey     string
	questName    string
	questMessage string
}

func expectedTeleportSpells() []expectedTeleportSpell {
	r := func(id, amount int) Item { return NewItem(id, amount) }
	return []expectedTeleportSpell{
		{"varrock teleport", SpellbookNormal, 25, 35, []Item{r(563, 1), r(556, 3), r(554, 1)}, Location{X: 3213, Y: 3424, Z: 0}, false, "", "", ""},
		{"lumbridge teleport", SpellbookNormal, 31, 41, []Item{r(563, 1), r(556, 3), r(557, 1)}, Location{X: 3221, Y: 3218, Z: 0}, false, "", "", ""},
		{"falador teleport", SpellbookNormal, 37, 48, []Item{r(563, 1), r(556, 3), r(555, 1)}, Location{X: 2965, Y: 3378, Z: 0}, false, "", "", ""},
		{"teleport to house", SpellbookNormal, 40, 30, []Item{r(563, 1), r(556, 1), r(557, 1)}, Location{X: 2953, Y: 3224, Z: 0}, false, "", "", ""},
		{"camelot teleport", SpellbookNormal, 45, 55.5, []Item{r(563, 1), r(556, 5)}, Location{X: 2757, Y: 3478, Z: 0}, false, "", "", ""},
		{"kourend castle teleport", SpellbookNormal, 48, 58, []Item{r(563, 2), r(555, 1), r(554, 1)}, Location{X: 1641, Y: 3673, Z: 0}, false, "", "", ""},
		{"ardougne teleport", SpellbookNormal, 51, 61, []Item{r(563, 2), r(555, 2)}, Location{X: 2661, Y: 3302, Z: 0}, false, "", "", ""},
		{"civitas illa fortis teleport", SpellbookNormal, 54, 64, []Item{r(563, 2), r(557, 1), r(554, 1)}, Location{X: 1681, Y: 3133, Z: 0}, false, "", "", ""},
		{"watchtower teleport", SpellbookNormal, 58, 68, []Item{r(563, 2), r(557, 2)}, Location{X: 2549, Y: 3112, Z: 2}, false, "", "", ""},
		{"trollheim teleport", SpellbookNormal, 61, 68, []Item{r(563, 2), r(554, 2)}, Location{X: 2890, Y: 3679, Z: 0}, false, "", "", ""},
		{"ape atoll teleport", SpellbookNormal, 64, 74, []Item{r(563, 2), r(555, 2), r(554, 2), r(1963, 1)}, Location{X: 2796, Y: 2798, Z: 0}, false, "", "", ""},
		{"paddewwa teleport", SpellbookAncient, 54, 64, []Item{r(563, 2), r(556, 1), r(554, 1)}, Location{X: 3097, Y: 9880, Z: 0}, false, "", "", ""},
		{"senntisten teleport", SpellbookAncient, 60, 70, []Item{r(563, 2), r(566, 1)}, Location{X: 3320, Y: 3338, Z: 0}, false, "", "", ""},
		{"kharyrll teleport", SpellbookAncient, 66, 76, []Item{r(563, 2), r(565, 1)}, Location{X: 3492, Y: 3471, Z: 0}, false, "", "", ""},
		{"lassar teleport", SpellbookAncient, 72, 82, []Item{r(563, 2), r(555, 4)}, Location{X: 3002, Y: 3470, Z: 0}, false, "", "", ""},
		{"dareeyak teleport", SpellbookAncient, 78, 88, []Item{r(563, 2), r(556, 2), r(554, 3)}, Location{X: 2966, Y: 3696, Z: 0}, false, "", "", ""},
		{"carrallanger teleport", SpellbookAncient, 84, 94, []Item{r(563, 2), r(566, 2)}, Location{X: 3156, Y: 3666, Z: 0}, false, "", "", ""},
		{"annakarl teleport", SpellbookAncient, 90, 100, []Item{r(563, 2), r(565, 2)}, Location{X: 3288, Y: 3886, Z: 0}, false, "", "", ""},
		{"ghorrock teleport", SpellbookAncient, 96, 106, []Item{r(563, 2), r(555, 8)}, Location{X: 2977, Y: 3873, Z: 0}, false, "", "", ""},
		{"moonclan teleport", SpellbookLunar, 69, 66, []Item{r(563, 1), r(9075, 2), r(557, 2)}, Location{X: 2114, Y: 3915, Z: 0}, false, "", "", ""},
		{"ourania teleport", SpellbookLunar, 71, 69, []Item{r(563, 1), r(9075, 2), r(557, 6)}, Location{X: 2468, Y: 3246, Z: 0}, false, "", "", ""},
		{"waterbirth teleport", SpellbookLunar, 72, 71, []Item{r(563, 1), r(9075, 2), r(555, 1)}, Location{X: 2546, Y: 3754, Z: 0}, false, "", "", ""},
		{"barbarian teleport", SpellbookLunar, 75, 76, []Item{r(563, 2), r(9075, 2), r(554, 3)}, Location{X: 2543, Y: 3569, Z: 0}, false, "", "", ""},
		{"khazard teleport", SpellbookLunar, 78, 80, []Item{r(563, 2), r(9075, 2), r(555, 4)}, Location{X: 2636, Y: 3167, Z: 0}, false, "", "", ""},
		{"fishing guild teleport", SpellbookLunar, 85, 89, []Item{r(563, 3), r(9075, 3), r(555, 10)}, Location{X: 2613, Y: 3391, Z: 0}, false, "", "", ""},
		{"catherby teleport", SpellbookLunar, 87, 92, []Item{r(563, 3), r(9075, 3), r(555, 10)}, Location{X: 2802, Y: 3449, Z: 0}, false, "", "", ""},
		{"ice plateau teleport", SpellbookLunar, 89, 96, []Item{r(563, 3), r(9075, 3), r(555, 8)}, Location{X: 2975, Y: 3938, Z: 0}, false, "", "", ""},
		{"tele group moonclan", SpellbookLunar, 70, 67, []Item{r(563, 1), r(9075, 2), r(557, 4)}, Location{X: 2110, Y: 3915, Z: 0}, true, "", "", ""},
		{"tele group waterbirth", SpellbookLunar, 73, 72, []Item{r(563, 1), r(9075, 2), r(555, 5)}, Location{X: 2546, Y: 3754, Z: 0}, true, "", "", ""},
		{"tele group barbarian", SpellbookLunar, 76, 77, []Item{r(563, 2), r(9075, 2), r(554, 6)}, Location{X: 2543, Y: 3569, Z: 0}, true, "", "", ""},
		{"tele group khazard", SpellbookLunar, 79, 81, []Item{r(563, 2), r(9075, 2), r(555, 8)}, Location{X: 2636, Y: 3167, Z: 0}, true, "", "", ""},
		{"tele group fishing guild", SpellbookLunar, 86, 90, []Item{r(563, 3), r(9075, 3), r(555, 14)}, Location{X: 2613, Y: 3391, Z: 0}, true, "", "", ""},
		{"tele group catherby", SpellbookLunar, 88, 93, []Item{r(563, 3), r(9075, 3), r(555, 15)}, Location{X: 2802, Y: 3449, Z: 0}, true, "", "", ""},
		{"tele group ice plateau", SpellbookLunar, 90, 99, []Item{r(563, 3), r(9075, 3), r(555, 16)}, Location{X: 2975, Y: 3938, Z: 0}, true, "", "", ""},
		{"arceuus library teleport", SpellbookArceuus, 6, 9.5, []Item{r(557, 2), r(563, 1)}, Location{X: 1632, Y: 3838, Z: 0}, false, "", "", ""},
		{"draynor manor teleport", SpellbookArceuus, 17, 16, []Item{r(557, 1), r(555, 1), r(563, 1)}, Location{X: 3108, Y: 3352, Z: 0}, false, "", "", ""},
		{"battlefront teleport", SpellbookArceuus, 23, 19, []Item{r(557, 1), r(554, 1), r(563, 1)}, Location{X: 1348, Y: 3739, Z: 0}, false, "", "", ""},
		{"mind altar teleport", SpellbookArceuus, 28, 22, []Item{r(558, 1), r(563, 2)}, Location{X: 2980, Y: 3510, Z: 0}, false, "", "", ""},
		{"respawn teleport", SpellbookArceuus, 34, 27, []Item{r(566, 1), r(563, 1)}, Location{X: 3089, Y: 3524, Z: 0}, false, "", "", ""},
		{"salve graveyard teleport", SpellbookArceuus, 40, 30, []Item{r(566, 2), r(563, 1)}, Location{X: 3432, Y: 3461, Z: 0}, false, "priest_in_peril", "Priest in Peril", "You must have completed Priest in Peril and received Drezel's warning to cast this spell."},
		{"fenkenstrain's castle teleport", SpellbookArceuus, 48, 50, []Item{r(557, 1), r(566, 1), r(563, 1)}, Location{X: 3548, Y: 3528, Z: 0}, false, "priest_in_peril", "Priest in Peril", "You must have completed Priest in Peril and received Drezel's warning to cast this spell."},
		{"west ardougne teleport", SpellbookArceuus, 61, 68, []Item{r(566, 2), r(563, 2)}, Location{X: 2500, Y: 3291, Z: 0}, false, "biohazard", "Biohazard", ""},
		{"harmony island teleport", SpellbookArceuus, 65, 74, []Item{r(566, 1), r(561, 1), r(563, 1)}, Location{X: 3797, Y: 2866, Z: 0}, false, "great_brain_robbery", "The Great Brain Robbery", ""},
		{"cemetery teleport", SpellbookArceuus, 71, 82, []Item{r(565, 1), r(566, 1), r(563, 1)}, Location{X: 2978, Y: 3763, Z: 0}, false, "", "", ""},
		{"barrows teleport", SpellbookArceuus, 83, 90, []Item{r(566, 2), r(565, 1), r(563, 2)}, Location{X: 3565, Y: 3315, Z: 0}, false, "priest_in_peril", "Priest in Peril", "You must have completed Priest in Peril and received Drezel's warning to cast this spell."},
		{"ape atoll teleport", SpellbookArceuus, 90, 100, []Item{r(566, 2), r(565, 2), r(563, 2)}, Location{X: 2770, Y: 9100, Z: 0}, false, "monkey_madness_i", "Monkey Madness I", ""},
	}
}

func TestTeleportSpellTable(t *testing.T) {
	want := expectedTeleportSpells()
	if len(teleportSpellDefs) != len(want) {
		t.Fatalf("teleportSpellDefs = %d rows, want %d", len(teleportSpellDefs), len(want))
	}
	for i, w := range want {
		got := teleportSpellDefs[i]
		if got.name != w.name || got.spellbook != w.book || got.level != w.level ||
			got.experience != w.xp || got.destination != w.dest || got.group != w.group ||
			got.questKey != w.questKey || got.questName != w.questName || got.questMessage != w.questMessage {
			t.Errorf("row %d: = %+v, want %+v", i, got, w)
		}
		if len(got.runes) != len(w.runes) {
			t.Errorf("row %d (%s): runes = %v, want %v", i, w.name, got.runes, w.runes)
			continue
		}
		for j, rune := range w.runes {
			if got.runes[j].ID() != rune.ID() || got.runes[j].Amount() != rune.Amount() {
				t.Errorf("row %d (%s): rune %d = %v, want %v", i, w.name, j, got.runes[j], rune)
			}
		}
	}
	// Counts per book: 11 standard + 8 Ancient + 15 Lunar
	// + 12 Arceuus.
	counts := map[Spellbook]int{}
	for _, def := range teleportSpellDefs {
		counts[def.spellbook]++
	}
	if counts[SpellbookNormal] != 11 || counts[SpellbookAncient] != 8 || counts[SpellbookLunar] != 15 || counts[SpellbookArceuus] != 12 {
		t.Errorf("per-book counts = %v, want normal 11, ancient 8, lunar 15, arceuus 12", counts)
	}
	// The lookup is trim/case-insensitive and book-aware,
	// and the exported view copies the runes out of the
	// table.
	if def, ok := lookupTeleportSpell(" Varrock TELEPORT ", SpellbookNormal); !ok || def.name != "varrock teleport" {
		t.Errorf("lookupTeleportSpell(trim/case) = %+v %v", def, ok)
	}
	if _, ok := lookupTeleportSpell("charge", SpellbookNormal); ok {
		t.Error("lookupTeleportSpell(charge) found a teleport")
	}
	if _, ok := lookupTeleportSpell("varrock teleport", SpellbookArceuus); ok {
		t.Error("lookupTeleportSpell(varrock, arceuus) found a teleport of another book")
	}
	// "ape atoll teleport" is two spells: each book
	// resolves to its own row.
	normalApe, ok := lookupTeleportSpell("ape atoll teleport", SpellbookNormal)
	if !ok || normalApe.level != 64 || normalApe.destination != (Location{X: 2796, Y: 2798, Z: 0}) || normalApe.questKey != "" {
		t.Errorf("ape atoll (normal) = %+v %v, want level 64 to (2796, 2798), ungated", normalApe, ok)
	}
	arceuusApe, ok := lookupTeleportSpell("ape atoll teleport", SpellbookArceuus)
	if !ok || arceuusApe.level != 90 || arceuusApe.destination != (Location{X: 2770, Y: 9100, Z: 0}) || arceuusApe.questKey != "monkey_madness_i" {
		t.Errorf("ape atoll (arceuus) = %+v %v, want level 90 to (2770, 9100), monkey_madness_i", arceuusApe, ok)
	}
	if _, ok := lookupTeleportSpell("ape atoll teleport", SpellbookLunar); ok {
		t.Error("lookupTeleportSpell(ape atoll, lunar) found a teleport")
	}
	// The name-only exported view returns the first row
	// of the name (the standard Ape Atoll row).
	if info, ok := LookupTeleportSpell("ape atoll teleport"); !ok || info.Spellbook != SpellbookNormal || info.Level != 64 {
		t.Errorf("LookupTeleportSpell(ape atoll) = %+v %v, want the standard row", info, ok)
	}
	// Members: Lunar and Arceuus rows are members,
	// standard and Ancient rows are not (Spell.ts:78-79).
	for _, def := range teleportSpellDefs {
		wantMembers := def.spellbook == SpellbookLunar || def.spellbook == SpellbookArceuus
		if got := teleportSpellBase(def).members; got != wantMembers {
			t.Errorf("%s: members = %v, want %v", def.name, got, wantMembers)
		}
	}
	info, ok := LookupTeleportSpell("varrock teleport")
	if !ok || info.Level != 25 || len(info.Runes) != 3 {
		t.Fatalf("LookupTeleportSpell = %+v %v", info, ok)
	}
	info.Runes[0] = NewItem(999, 9)
	if teleportSpellDefs[0].runes[0].ID() != 563 {
		t.Error("LookupTeleportSpell runes alias the table")
	}
}

// teleportCastPlayer builds a player on book with the
// table's runes for name, a recording session, and the
// teleport scheduler installed on tm.
func teleportCastPlayer(t *testing.T, tm *TaskManager, name string, book Spellbook, magic, defence int) *Player {
	t.Helper()
	installTeleportScheduler(t, tm)
	def, ok := lookupTeleportSpell(name, book)
	if !ok {
		t.Fatalf("unknown teleport %q on book %v", name, book)
	}
	p := teleportTestPlayer(t, magic, defence)
	p.SetSpellbook(book)
	for _, rune := range def.runes {
		p.Inventory().Adds(rune.ID(), rune.Amount())
	}
	return p
}

func TestHandleTeleportSelfUnknownAndWrongBook(t *testing.T) {
	p := teleportTestPlayer(t, 99, 99)
	if HandleTeleportSelf(p, "charge") {
		t.Error("HandleTeleportSelf(charge) claimed a non-teleport")
	}
	if HandleTeleportSelf(p, "no such spell") {
		t.Error("HandleTeleportSelf(unknown) claimed")
	}
	// A Lunar teleport on the standard book: not this
	// one's (SpellTeleports.handleSelf returns false),
	// so the next self-cast route gets the click.
	if HandleTeleportSelf(p, "moonclan teleport") {
		t.Error("HandleTeleportSelf(moonclan) claimed on the standard book")
	}
	// An Ancient teleport on the Lunar book: likewise.
	p.SetSpellbook(SpellbookLunar)
	if HandleTeleportSelf(p, "paddewwa teleport") {
		t.Error("HandleTeleportSelf(paddewwa) claimed on the Lunar book")
	}
}

func TestHandleTeleportSelfRefusals(t *testing.T) {
	tm := NewTaskManager()
	installTeleportScheduler(t, tm)

	// Too low a Magic level: refused, nothing spent.
	p := teleportTestPlayer(t, 24, 99)
	giveRunes(t, p, 563, 1, 556, 3, 554, 1)
	if !HandleTeleportSelf(p, "varrock teleport") {
		t.Fatal("HandleTeleportSelf did not claim a refused cast")
	}
	if got := messagesOfSession(p); len(got) != 1 || got[0] != "You need a Magic level of 25 to cast this spell." {
		t.Fatalf("messages = %v, want the level line", got)
	}
	if p.Inventory().GetAmount(563) != 1 {
		t.Error("refused cast spent runes")
	}

	// Missing runes: refused, nothing spent.
	p2 := teleportTestPlayer(t, 99, 99)
	if !HandleTeleportSelf(p2, "varrock teleport") {
		t.Fatal("HandleTeleportSelf did not claim a rune-less cast")
	}
	if len(messagesOfSession(p2)) == 0 {
		t.Error("rune-less cast sent no refusal")
	}
	if p2.Teleporting() {
		t.Error("rune-less cast started a teleport")
	}
}

func TestHandleTeleportSelfVarrock(t *testing.T) {
	tm := NewTaskManager()
	p := teleportCastPlayer(t, tm, "varrock teleport", SpellbookNormal, 25, 99)
	recorded := captureEvents(p)
	beforeXP := p.Skills().Experience(SkillMagic)
	if !HandleTeleportSelf(p, " Varrock Teleport ") {
		t.Fatal("HandleTeleportSelf did not claim Varrock")
	}
	// Runes paid, XP granted, teleport started — and
	// with no landing-tile handler the centre stands.
	if p.Inventory().GetAmount(563) != 0 || p.Inventory().GetAmount(556) != 0 || p.Inventory().GetAmount(554) != 0 {
		t.Errorf("runes not spent: law %d, air %d, fire %d",
			p.Inventory().GetAmount(563), p.Inventory().GetAmount(556), p.Inventory().GetAmount(554))
	}
	if got := p.Skills().Experience(SkillMagic) - beforeXP; got != 35 {
		t.Errorf("Magic XP = %d, want 35", got)
	}
	if !p.Teleporting() {
		t.Fatal("Varrock cast did not start a teleport")
	}
	if p.Animation() == nil || p.Animation().ID != 714 {
		t.Errorf("cast animation = %+v, want 714", p.Animation())
	}
	// NORMAL lands on tick 3.
	tm.Process(1)
	tm.Process(2)
	if p.Location() != (Location{X: 3200, Y: 3200, Z: 0}) {
		t.Errorf("Varrock landed early: %v", p.Location())
	}
	tm.Process(3)
	if p.Location() != (Location{X: 3213, Y: 3424, Z: 0}) {
		t.Fatalf("Varrock landing = %v, want the centre (3213, 3424)", p.Location())
	}
	names := eventNames(recorded)
	found := false
	for _, n := range names {
		if n == SpellTeleportArrivalEventName {
			found = true
		}
	}
	if !found {
		t.Errorf("events = %v, want spell:teleport-arrival", names)
	}
}

func TestHandleTeleportSelfAncient(t *testing.T) {
	tm := NewTaskManager()
	p := teleportCastPlayer(t, tm, "paddewwa teleport", SpellbookAncient, 54, 99)
	recorded := captureEvents(p)
	if !HandleTeleportSelf(p, "paddewwa teleport") {
		t.Fatal("HandleTeleportSelf did not claim Paddewwa")
	}
	if p.Animation() == nil || p.Animation().ID != 1979 {
		t.Errorf("Ancient cast animation = %+v, want 1979", p.Animation())
	}
	// ANCIENT lands on tick 5.
	for i := 1; i <= 4; i++ {
		tm.Process(int64(i))
	}
	if p.Location() == (Location{X: 3097, Y: 9880, Z: 0}) {
		t.Error("Paddewwa landed before tick 5")
	}
	tm.Process(5)
	if p.Location() != (Location{X: 3097, Y: 9880, Z: 0}) {
		t.Fatalf("Paddewwa landing = %v, want (3097, 9880)", p.Location())
	}
	for _, e := range *recorded {
		if e[0] == SpellTeleportArrivalEventName {
			if payload, ok := e[1].(*SpellTeleportArrivalPayload); !ok || payload.Name != "paddewwa teleport" {
				t.Errorf("arrival payload = %+v, want name paddewwa teleport", e[1])
			}
		}
	}
}

func TestHandleTeleportSelfLunar(t *testing.T) {
	tm := NewTaskManager()
	p := teleportCastPlayer(t, tm, "moonclan teleport", SpellbookLunar, 69, 40)
	if !HandleTeleportSelf(p, "moonclan teleport") {
		t.Fatal("HandleTeleportSelf did not claim Moonclan")
	}
	if p.Animation() == nil || p.Animation().ID != 1816 {
		t.Errorf("Lunar cast animation = %+v, want 1816", p.Animation())
	}
	// LUNAR lands on tick 4.
	for i := 1; i <= 3; i++ {
		tm.Process(int64(i))
	}
	tm.Process(4)
	if p.Location() != (Location{X: 2114, Y: 3915, Z: 0}) {
		t.Fatalf("Moonclan landing = %v, want (2114, 3915)", p.Location())
	}

	// Below 40 max Defence the Lunar book refuses.
	p2 := teleportCastPlayer(t, tm, "moonclan teleport", SpellbookLunar, 69, 39)
	if !HandleTeleportSelf(p2, "moonclan teleport") {
		t.Fatal("HandleTeleportSelf did not claim a refused Lunar cast")
	}
	got := messagesOfSession(p2)
	if len(got) != 1 || got[0] != "You need at least level 40 Defence to cast Lunar spells." {
		t.Fatalf("messages = %v, want the 40-Defence line", got)
	}
	if p2.Inventory().GetAmount(563) != 1 {
		t.Error("Defence-refused Lunar cast spent runes")
	}
}

func TestHandleTeleportSelfGroup(t *testing.T) {
	tm := NewTaskManager()
	caster := teleportCastPlayer(t, tm, "tele group moonclan", SpellbookLunar, 70, 40)
	passenger := teleportTestPlayer(t, 70, 40)
	passenger.SetSpellbook(SpellbookLunar)
	passenger.SetLocation(caster.Location())
	// The passenger stands on the caster's tile, in
	// the caster's local list.
	caster.localPlayers = []*Player{passenger}
	beforeXP := passenger.Skills().Experience(SkillMagic)
	if !HandleTeleportSelf(caster, "tele group moonclan") {
		t.Fatal("HandleTeleportSelf did not claim Tele Group Moonclan")
	}
	if caster.Inventory().GetAmount(563) != 0 {
		t.Error("group cast did not spend the caster's runes")
	}
	// LUNAR lands on tick 4 — both of them.
	for i := 1; i <= 4; i++ {
		tm.Process(int64(i))
	}
	want := Location{X: 2110, Y: 3915, Z: 0}
	if caster.Location() != want {
		t.Errorf("caster landing = %v, want %v", caster.Location(), want)
	}
	if passenger.Location() != want {
		t.Errorf("passenger landing = %v, want %v (group spread)", passenger.Location(), want)
	}
	if got := passenger.Skills().Experience(SkillMagic) - beforeXP; got != 0 {
		t.Errorf("passenger gained %d Magic XP, want 0", got)
	}
}

func TestHandleTeleportSelfConfirmClaim(t *testing.T) {
	tm := NewTaskManager()
	p := teleportCastPlayer(t, tm, "varrock teleport", SpellbookNormal, 25, 99)
	// A handler claims the confirm and never proceeds:
	// nothing is spent, no teleport starts.
	claimed := 0
	p.EmitCustomEvent = func(name string, payload any) {
		if req, ok := payload.(*SpellTeleportConfirmRequest); ok && name == SpellTeleportConfirmEventName {
			claimed++
			req.Handled = true
		}
	}
	if !HandleTeleportSelf(p, "varrock teleport") {
		t.Fatal("HandleTeleportSelf did not claim")
	}
	if claimed != 1 {
		t.Fatalf("confirm emitted %d times, want 1", claimed)
	}
	if p.Inventory().GetAmount(563) != 1 || p.Teleporting() {
		t.Error("claimed-but-unproceeded cast spent runes or teleported")
	}

	// A handler that proceeds at once: the cast runs.
	p2 := teleportCastPlayer(t, tm, "varrock teleport", SpellbookNormal, 25, 99)
	p2.EmitCustomEvent = func(name string, payload any) {
		if req, ok := payload.(*SpellTeleportConfirmRequest); ok && name == SpellTeleportConfirmEventName {
			req.Proceed()
		}
	}
	if !HandleTeleportSelf(p2, "varrock teleport") {
		t.Fatal("HandleTeleportSelf did not claim")
	}
	if p2.Inventory().GetAmount(563) != 0 || !p2.Teleporting() {
		t.Error("proceeded confirm did not spend runes and teleport")
	}
}

func TestHandleTeleportSelfLandingTileEvent(t *testing.T) {
	tm := NewTaskManager()
	p := teleportCastPlayer(t, tm, "varrock teleport", SpellbookNormal, 25, 99)
	// The landing-tile answer moves the landing tile.
	picked := Location{X: 3215, Y: 3426, Z: 0}
	p.EmitCustomEvent = func(name string, payload any) {
		if req, ok := payload.(*SpellLandingTileRequest); ok && name == SpellLandingTileEventName {
			req.Tile = picked
		}
	}
	if !HandleTeleportSelf(p, "varrock teleport") {
		t.Fatal("HandleTeleportSelf did not claim")
	}
	for i := 1; i <= 3; i++ {
		tm.Process(int64(i))
	}
	if p.Location() != picked {
		t.Fatalf("landing = %v, want the answered tile %v", p.Location(), picked)
	}
}

// setQuestGate installs fn as Hooks.QuestGate for one
// test and restores the previous seam afterwards.
func setQuestGate(t *testing.T, fn func(player *Player, key string) bool) {
	t.Helper()
	prev := Hooks.QuestGate
	Hooks.QuestGate = fn
	t.Cleanup(func() { Hooks.QuestGate = prev })
}

func TestArceuusTeleportQuestGate(t *testing.T) {
	tm := NewTaskManager()

	// No seam: the gate fails closed with the spell's
	// own line, and nothing is spent.
	setQuestGate(t, nil)
	p := teleportCastPlayer(t, tm, "barrows teleport", SpellbookArceuus, 99, 99)
	beforeXP := p.Skills().Experience(SkillMagic)
	if !HandleTeleportSelf(p, "barrows teleport") {
		t.Fatal("HandleTeleportSelf did not claim a quest-refused cast")
	}
	if got := messagesOfSession(p); len(got) != 1 || got[0] != priestInPerilTeleportMessage {
		t.Fatalf("messages = %v, want the Priest in Peril line", got)
	}
	if p.Inventory().GetAmount(566) != 2 || p.Inventory().GetAmount(563) != 2 || p.Teleporting() {
		t.Error("quest-refused cast spent runes or teleported")
	}
	if got := p.Skills().Experience(SkillMagic) - beforeXP; got != 0 {
		t.Errorf("quest-refused cast granted %d XP, want 0", got)
	}

	// The gate runs first: a too-low, rune-less caster
	// still gets the quest line, not a level or rune
	// refusal (ArceuusSpells.ts:112-122 before
	// checkReqs/canCast).
	pLow := teleportTestPlayer(t, 1, 99)
	pLow.SetSpellbook(SpellbookArceuus)
	if !HandleTeleportSelf(pLow, "salve graveyard teleport") {
		t.Fatal("HandleTeleportSelf did not claim")
	}
	if got := messagesOfSession(pLow); len(got) != 1 || got[0] != priestInPerilTeleportMessage {
		t.Fatalf("messages = %v, want only the Priest in Peril line (gate first)", got)
	}

	// A seam answering false refuses with the default
	// line, and is asked for the spell's quest key.
	var askedKey string
	setQuestGate(t, func(player *Player, key string) bool {
		askedKey = key
		return false
	})
	p2 := teleportCastPlayer(t, tm, "west ardougne teleport", SpellbookArceuus, 99, 99)
	if !HandleTeleportSelf(p2, "west ardougne teleport") {
		t.Fatal("HandleTeleportSelf did not claim")
	}
	if askedKey != "biohazard" {
		t.Errorf("QuestGate key = %q, want biohazard", askedKey)
	}
	if got := messagesOfSession(p2); len(got) != 1 || got[0] != "You need to complete Biohazard to cast this spell." {
		t.Fatalf("messages = %v, want the default quest line", got)
	}
	if p2.Inventory().GetAmount(566) != 2 || p2.Teleporting() {
		t.Error("seam-refused cast spent runes or teleported")
	}

	// A seam answering true lets the cast through:
	// runes paid, XP granted, ARCEUUS landing on tick 4.
	setQuestGate(t, func(player *Player, key string) bool { return true })
	p3 := teleportCastPlayer(t, tm, "barrows teleport", SpellbookArceuus, 83, 99)
	beforeXP = p3.Skills().Experience(SkillMagic)
	if !HandleTeleportSelf(p3, "barrows teleport") {
		t.Fatal("HandleTeleportSelf did not claim Barrows")
	}
	if p3.Inventory().GetAmount(566) != 0 || p3.Inventory().GetAmount(565) != 0 || p3.Inventory().GetAmount(563) != 0 {
		t.Error("gate-passed cast did not spend its runes")
	}
	if got := p3.Skills().Experience(SkillMagic) - beforeXP; got != 90 {
		t.Errorf("Magic XP = %d, want 90", got)
	}
	if p3.Animation() == nil || p3.Animation().ID != 3865 {
		t.Errorf("Arceuus cast animation = %+v, want 3865", p3.Animation())
	}
	for i := 1; i <= 3; i++ {
		tm.Process(int64(i))
	}
	if p3.Location() == (Location{X: 3565, Y: 3315, Z: 0}) {
		t.Error("Barrows landed before tick 4")
	}
	tm.Process(4)
	if p3.Location() != (Location{X: 3565, Y: 3315, Z: 0}) {
		t.Fatalf("Barrows landing = %v, want (3565, 3315)", p3.Location())
	}

	// The gate does not bypass canCast: a gate-passed
	// caster below the level still gets the level line.
	p4 := teleportCastPlayer(t, tm, "barrows teleport", SpellbookArceuus, 82, 99)
	if !HandleTeleportSelf(p4, "barrows teleport") {
		t.Fatal("HandleTeleportSelf did not claim")
	}
	if got := messagesOfSession(p4); len(got) != 1 || got[0] != "You need a Magic level of 83 to cast this spell." {
		t.Fatalf("messages = %v, want the level line", got)
	}
	if p4.Inventory().GetAmount(566) != 2 {
		t.Error("level-refused cast spent runes")
	}
}

func TestArceuusTeleportUngated(t *testing.T) {
	tm := NewTaskManager()
	setQuestGate(t, nil) // ungated rows never consult the seam
	p := teleportCastPlayer(t, tm, "arceuus library teleport", SpellbookArceuus, 6, 99)
	recorded := captureEvents(p)
	beforeXP := p.Skills().Experience(SkillMagic)
	if !HandleTeleportSelf(p, " Arceuus Library Teleport ") {
		t.Fatal("HandleTeleportSelf did not claim Arceuus Library")
	}
	if p.Inventory().GetAmount(557) != 0 || p.Inventory().GetAmount(563) != 0 {
		t.Errorf("runes not spent: earth %d, law %d", p.Inventory().GetAmount(557), p.Inventory().GetAmount(563))
	}
	// 9.5 base XP rounds to 10 through spellXP.
	if got := p.Skills().Experience(SkillMagic) - beforeXP; got != 10 {
		t.Errorf("Magic XP = %d, want 10", got)
	}
	if !p.Teleporting() {
		t.Fatal("Library cast did not start a teleport")
	}
	if p.Animation() == nil || p.Animation().ID != 3865 {
		t.Errorf("Arceuus cast animation = %+v, want 3865", p.Animation())
	}
	// ARCEUUS lands on tick 4, exactly on the
	// destination (no 5x5 landing pick).
	for i := 1; i <= 3; i++ {
		tm.Process(int64(i))
	}
	if p.Location() != (Location{X: 3200, Y: 3200, Z: 0}) {
		t.Errorf("Library landed early: %v", p.Location())
	}
	tm.Process(4)
	if p.Location() != (Location{X: 1632, Y: 3838, Z: 0}) {
		t.Fatalf("Library landing = %v, want (1632, 3838)", p.Location())
	}
	found := false
	for _, e := range *recorded {
		if e[0] == SpellTeleportArrivalEventName {
			if payload, ok := e[1].(*SpellTeleportArrivalPayload); ok && payload.Name == "arceuus library teleport" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("events = %v, want spell:teleport-arrival for arceuus library teleport", eventNames(recorded))
	}
}

func TestArceuusTeleportRespawn(t *testing.T) {
	tm := NewTaskManager()
	// Respawn resolves GameConstants.DEFAULT_LOCATION
	// live (DefaultRespawnLocation), not the table's
	// ground-truth row.
	prev := DefaultRespawnLocation
	SetDefaultRespawnLocation(Location{X: 3100, Y: 3100, Z: 0})
	t.Cleanup(func() { SetDefaultRespawnLocation(prev) })
	p := teleportCastPlayer(t, tm, "respawn teleport", SpellbookArceuus, 34, 99)
	if !HandleTeleportSelf(p, "respawn teleport") {
		t.Fatal("HandleTeleportSelf did not claim Respawn")
	}
	for i := 1; i <= 4; i++ {
		tm.Process(int64(i))
	}
	if p.Location() != (Location{X: 3100, Y: 3100, Z: 0}) {
		t.Fatalf("Respawn landing = %v, want the live default spawn (3100, 3100)", p.Location())
	}
}

func TestArceuusTeleportWrongBookAndApeAtoll(t *testing.T) {
	tm := NewTaskManager()

	// An Arceuus teleport on the standard book, and a
	// standard teleport on the Arceuus book: neither is
	// this one's.
	p := teleportTestPlayer(t, 99, 99)
	if HandleTeleportSelf(p, "arceuus library teleport") {
		t.Error("HandleTeleportSelf(library) claimed on the standard book")
	}
	p.SetSpellbook(SpellbookArceuus)
	if HandleTeleportSelf(p, "varrock teleport") {
		t.Error("HandleTeleportSelf(varrock) claimed on the Arceuus book")
	}
	p.SetSpellbook(SpellbookLunar)
	if HandleTeleportSelf(p, "barrows teleport") {
		t.Error("HandleTeleportSelf(barrows) claimed on the Lunar book")
	}

	// "ape atoll teleport" on the standard book is the
	// standard spell: NORMAL animation, tick-3 landing
	// on its centre.
	normal := teleportCastPlayer(t, tm, "ape atoll teleport", SpellbookNormal, 64, 99)
	if !HandleTeleportSelf(normal, "ape atoll teleport") {
		t.Fatal("HandleTeleportSelf did not claim standard Ape Atoll")
	}
	if normal.Animation() == nil || normal.Animation().ID != 714 {
		t.Errorf("standard Ape Atoll animation = %+v, want 714", normal.Animation())
	}
	for i := 1; i <= 3; i++ {
		tm.Process(int64(i))
	}
	if normal.Location() != (Location{X: 2796, Y: 2798, Z: 0}) {
		t.Fatalf("standard Ape Atoll landing = %v, want (2796, 2798)", normal.Location())
	}

	// The same name on the Arceuus book is the Arceuus
	// spell: quest-gated, ARCEUUS animation, tick-4
	// landing in the dungeon.
	setQuestGate(t, func(player *Player, key string) bool { return key == "monkey_madness_i" })
	arceuus := teleportCastPlayer(t, tm, "ape atoll teleport", SpellbookArceuus, 90, 99)
	if !HandleTeleportSelf(arceuus, "ape atoll teleport") {
		t.Fatal("HandleTeleportSelf did not claim Arceuus Ape Atoll")
	}
	if arceuus.Animation() == nil || arceuus.Animation().ID != 3865 {
		t.Errorf("Arceuus Ape Atoll animation = %+v, want 3865", arceuus.Animation())
	}
	for i := 4; i <= 6; i++ {
		tm.Process(int64(i))
	}
	if arceuus.Location() == (Location{X: 2770, Y: 9100, Z: 0}) {
		t.Error("Arceuus Ape Atoll landed before its tick 4")
	}
	tm.Process(7)
	if arceuus.Location() != (Location{X: 2770, Y: 9100, Z: 0}) {
		t.Fatalf("Arceuus Ape Atoll landing = %v, want (2770, 9100)", arceuus.Location())
	}
}

func TestArceuusTeleportConfirmClaim(t *testing.T) {
	tm := NewTaskManager()
	p := teleportCastPlayer(t, tm, "cemetery teleport", SpellbookArceuus, 71, 99)
	// A handler claims the confirm and never proceeds:
	// nothing is spent, no teleport starts.
	claimed := 0
	p.EmitCustomEvent = func(name string, payload any) {
		if req, ok := payload.(*SpellTeleportConfirmRequest); ok && name == SpellTeleportConfirmEventName {
			claimed++
			req.Handled = true
		}
	}
	if !HandleTeleportSelf(p, "cemetery teleport") {
		t.Fatal("HandleTeleportSelf did not claim")
	}
	if claimed != 1 {
		t.Fatalf("confirm emitted %d times, want 1", claimed)
	}
	if p.Inventory().GetAmount(565) != 1 || p.Teleporting() {
		t.Error("claimed-but-unproceeded cast spent runes or teleported")
	}

	// A handler that proceeds at once: the cast runs.
	p2 := teleportCastPlayer(t, tm, "cemetery teleport", SpellbookArceuus, 71, 99)
	p2.EmitCustomEvent = func(name string, payload any) {
		if req, ok := payload.(*SpellTeleportConfirmRequest); ok && name == SpellTeleportConfirmEventName {
			req.Proceed()
		}
	}
	if !HandleTeleportSelf(p2, "cemetery teleport") {
		t.Fatal("HandleTeleportSelf did not claim")
	}
	if p2.Inventory().GetAmount(565) != 0 || !p2.Teleporting() {
		t.Error("proceeded confirm did not spend runes and teleport")
	}
}
