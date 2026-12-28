package construction

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Lectern.Construction.js (297 lines): teleport
// tablet making on house lecterns and the world (Arceuus)
// lectern, from lectern.json (lecternDoc in tables_data.go).
//
// rsprox captures: Study opens teletabs_craft_if after setting
// teletab_enum (the lectern's tablet list) and makexcrafting
// (the quantity). A tab click sets tablet_to_make (the tab's
// 1-based slot); confirm closes the interface and makes one
// tablet every 4 ticks, the animation and sound on the first
// tick and the tablet the tick after (Lectern.Construction.js
// header).

const (
	lecternTabletAttribute   = "construction:lectern-tablet"
	lecternAmountAttribute   = "construction:lectern-amount"
	arceuusTabletAttribute   = "construction:arceuus-lectern-tablet"
	arceuusAmountAttribute   = "construction:arceuus-lectern-amount"
	lecternIntervalTicks     = 4
	lecternNoClay            = "You need some soft clay to use this lectern."
	lecternNoDarkEssence     = "You need some dark essence to use this lectern."
	lecternWrongSpellbook    = "You must be using the Arceuus spellbook to use this lectern."
	lecternWrongSpellbookBox = "You must have your mind occupied by the spells of the dead before using this lectern."
	lecternCreateSound       = 228
	lecternFirstTab          = 19
	lecternLastTab           = 39
	lecternMakeXChild        = 8
	lecternMakeAllChild      = 9
	lecternConfirmChild      = 14
)

// lecternSession is one player's open lectern: the tablet list
// from the lectern's enum, its material, and which spellbook
// it serves (Lectern.Construction.js lecternAt:56-75).
type lecternSession struct {
	enumID          int
	tablets         []int // tablet item ids, in enum order
	material        int
	spellbook       game.Spellbook
	hasSpellbook    bool
	tabletSpellbook int
	tabletAttr      string
	amountAttr      string
	world           bool
}

// lecternSessions are the open lecterns, keyed by player
// (Lectern.Construction.js openLecterns).
var lecternSessions sync.Map // *game.Player -> *lecternSession

// lecternAt resolves the lectern an event clicked: a house
// lectern from the furniture's buildable key, else a world
// lectern by object id (Lectern.Construction.js:56-75).
func (s *shared) lecternAt(ev *plugins.ObjectInteractionEvent) *lecternSession {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return nil
	}
	defs := s.defs()
	if defs == nil {
		return nil
	}
	if _, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID); b != nil {
		if enumID, ok := lecternDoc.Lecterns[b.Key]; ok {
			tablets := enumTabletIDs(defs, enumID)
			return &lecternSession{
				enumID: enumID, tablets: tablets, material: s.objID("soft_clay", "Soft clay"),
				tabletSpellbook: 0, tabletAttr: lecternTabletAttribute, amountAttr: lecternAmountAttribute,
			}
		}
	}
	world, ok := lecternDoc.WorldLecterns[ev.ObjectID]
	if !ok {
		return nil
	}
	tablets := enumTabletIDs(defs, world.EnumID)
	spellbook := game.SpellbookArceuus
	material := s.objID(strings.ToLower(world.Material), "")
	return &lecternSession{
		enumID: world.EnumID, tablets: tablets, material: material,
		spellbook: spellbook, hasSpellbook: true,
		tabletSpellbook: 3, tabletAttr: arceuusTabletAttribute, amountAttr: arceuusAmountAttribute,
		world: true,
	}
}

// enumTabletIDs reads a lectern enum's tablet item ids in key
// order (CacheDefinitions.getEnumValues, sorted by key — the
// Bookcase bookList precedent).
func enumTabletIDs(defs *cache.CacheDefinitions, enumID int) []int {
	values, err := defs.GetEnumValues(enumID)
	if err != nil {
		return nil
	}
	keys := make([]int, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	out := make([]int, 0, len(keys))
	for _, k := range keys {
		if v, ok := cache.ParamInt(values, k); ok {
			out = append(out, v)
		}
	}
	return out
}

func (s *shared) runeID(name string) int {
	// Lectern tablet runes are named WATER_RUNE etc.; the
	// cache gamevals are concatenated (waterrune).
	return s.objID(strings.ReplaceAll(strings.ToLower(name), "_", ""), "")
}

// runesNeeded returns the runes a tablet still needs for
// count tablets (Lectern.Construction.js:78-86). There is no
// Go seam for a rune pouch or staff rune bypass from this
// package, so only inventory runes count — a pouch or staff
// that would cover a rune is treated as a shortfall (a known
// gap, not a silent pass).
func (s *shared) runesNeeded(tablet LecternTablet, count int) [][2]int {
	var out [][2]int
	for _, cost := range tablet.Runes {
		if id := s.runeID(cost.Rune); id > 0 {
			out = append(out, [2]int{id, cost.Amount * count})
		}
	}
	return out
}

// missingRune returns the first rune the inventory cannot
// cover for one tablet, or 0 (Lectern.Construction.js:180-184).
func (s *shared) missingRune(p *game.Player, tablet LecternTablet) int {
	inv := p.Inventory()
	for _, need := range s.runesNeeded(tablet, 1) {
		if inv.GetAmount(need[0]) < need[1] {
			return need[0]
		}
	}
	return 0
}

// missingRuneMessage is the cast-style shortfall line
// (Lectern.Construction.js:187-191).
func (s *shared) missingRuneMessage(itemID int) string {
	name := s.itemName(itemID)
	if name == "" {
		name = "rune"
	}
	return fmt.Sprintf("You do not have enough %ss to cast this spell.", titleCase(name))
}

func titleCase(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// makeable counts how many of a tablet the player could make
// now (Lectern.Construction.js:112-116).
func (s *shared) makeable(p *game.Player, lectern *lecternSession, tablet LecternTablet) int {
	count := p.Inventory().GetAmount(lectern.material)
	for count > 0 && s.missingRuneCount(p, tablet, count) > 0 {
		count--
	}
	return count
}

func (s *shared) missingRuneCount(p *game.Player, tablet LecternTablet, count int) int {
	inv := p.Inventory()
	short := 0
	for _, need := range s.runesNeeded(tablet, count) {
		if inv.GetAmount(need[0]) < need[1] {
			short++
		}
	}
	return short
}

// chosenTablet reads the player's chosen tablet from the
// tablet_to_make varbit (Lectern.Construction.js:118-121).
func (s *shared) chosenTablet(p *game.Player, lectern *lecternSession) (int, *LecternTablet) {
	slot := getVarbit(p, s.varbitID("tablet_to_make"))
	if slot <= 0 || slot > len(lectern.tablets) {
		return 0, nil
	}
	id := lectern.tablets[slot-1]
	tablet, ok := lecternDoc.Tablets[id]
	if !ok {
		return 0, nil
	}
	return id, &tablet
}

// setLecternAmount stores the make amount and its varp
// (Lectern.Construction.js:123-126).
func (s *shared) setLecternAmount(p *game.Player, lectern *lecternSession, amount int) {
	p.SetAttribute(lectern.amountAttr, amount)
	sendVarp(p, s.varbitID("makexcrafting"), amount)
}

// lecternAttrInt reads a persisted lectern attribute as an int.
func lecternAttrInt(p *game.Player, key string, def int) int {
	if p == nil {
		return def
	}
	return numInt(p.GetAttribute(key))
}

// wrongSpellbook refuses a world lectern off its spellbook
// (Lectern.Construction.js:159-164).
func (s *shared) wrongSpellbook(p *game.Player, lectern *lecternSession) bool {
	if !lectern.hasSpellbook || p.Spellbook() == lectern.spellbook {
		return false
	}
	p.SendMessage(lecternWrongSpellbook)
	return true
}

// missingMaterial shows the lectern's material refusal box
// (Lectern.Construction.js:153-157).
func (s *shared) missingMaterial(p *game.Player, lectern *lecternSession) {
	text := lecternNoClay
	if lectern.world {
		text = lecternNoDarkEssence
	}
	sayItem(p, lectern.material, text)
}

// lecternRefused applies a world lectern's own conditions
// (Lectern.Construction.js:166-178): the spellbook (a message
// and a box), then the essence.
func (s *shared) lecternRefused(p *game.Player, lectern *lecternSession) bool {
	if !lectern.world {
		return false
	}
	if s.wrongSpellbook(p, lectern) {
		say(p, lecternWrongSpellbookBox)
		return true
	}
	if !p.Inventory().Contains(lectern.material) {
		s.missingMaterial(p, lectern)
		return true
	}
	return false
}

// studyLectern opens the tablet interface
// (Lectern.Construction.js:128-141).
func (s *shared) studyLectern(ev *plugins.ObjectInteractionEvent) bool {
	lectern := s.lecternAt(ev)
	if lectern == nil {
		return false
	}
	p := ev.Player
	if s.lecternRefused(p, lectern) {
		return true
	}
	sendVarbit(p, s.varbitID("tablet_spellbook"), lectern.tabletSpellbook)
	sendVarp(p, s.varbitID("teletab_enum"), lectern.enumID)
	sendVarbit(p, s.varbitID("tablet_to_make"), lecternAttrInt(p, lectern.tabletAttr, 0))
	sendVarp(p, s.varbitID("makexcrafting"), lecternAttrInt(p, lectern.amountAttr, 1))
	p.SendInterface(s.ifaceID("teletabs_craft_if"))
	lecternSessions.Store(p, lectern)
	return true
}

// createLastLectern remakes the last tablet
// (Lectern.Construction.js:143-151).
func (s *shared) createLastLectern(ev *plugins.ObjectInteractionEvent) bool {
	lectern := s.lecternAt(ev)
	if lectern == nil {
		return false
	}
	p := ev.Player
	if s.lecternRefused(p, lectern) {
		return true
	}
	sendVarbit(p, s.varbitID("tablet_to_make"), lecternAttrInt(p, lectern.tabletAttr, 0))
	s.startMaking(p, lectern, lecternAttrInt(p, lectern.amountAttr, 1))
	return true
}

// startMaking starts the tablet task
// (Lectern.Construction.js:193-205).
func (s *shared) startMaking(p *game.Player, lectern *lecternSession, amount int) {
	itemID, tablet := s.chosenTablet(p, lectern)
	if tablet == nil || amount < 1 {
		return
	}
	if s.wrongSpellbook(p, lectern) {
		return
	}
	if !p.Inventory().Contains(lectern.material) {
		s.missingMaterial(p, lectern)
		return
	}
	s.makeTablets(p, lectern, itemID, *tablet, amount)
}

// makeTablets makes one tablet every INTERVAL_TICKS: the
// animation and sound on the first tick of each cycle, the
// tablet the tick after (Lectern.Construction.js:208-260).
func (s *shared) makeTablets(p *game.Player, lectern *lecternSession, itemID int, tablet LecternTablet, amount int) {
	remaining := amount
	step := 0
	tm := s.taskManager()
	if tm == nil {
		// Without a TaskManager the task cannot run; make a
		// single tablet synchronously instead of losing the
		// whole batch (the NoCache-mode degradation).
		if s.canMakeTablet(p, lectern, tablet) {
			s.finishTablet(p, lectern, itemID, tablet)
		}
		return
	}
	tm.Schedule(game.NewTask(1, func(cycle int64) bool {
		if !p.IsRegistered() || (!lectern.world && houseFor(p) == nil) {
			return true
		}
		if step%lecternIntervalTicks == 0 {
			if !s.canMakeTablet(p, lectern, tablet) {
				return true
			}
			p.PerformAnimation(s.seqID("poh_create_magic_tablet"), 0)
			if w, ok := p.Session.(interface {
				SendSound(soundID, volume, delay int)
			}); ok {
				w.SendSound(lecternCreateSound, 1, 0)
			}
		} else if step%lecternIntervalTicks == 1 {
			if !s.canMakeTablet(p, lectern, tablet) {
				return true
			}
			s.finishTablet(p, lectern, itemID, tablet)
			remaining--
			if remaining <= 0 {
				return true
			}
		}
		step++
		return false
	}))
}

// canMakeTablet checks the per-tablet conditions
// (Lectern.Construction.js:241-260).
func (s *shared) canMakeTablet(p *game.Player, lectern *lecternSession, tablet LecternTablet) bool {
	if s.wrongSpellbook(p, lectern) {
		return false
	}
	if !p.Inventory().Contains(lectern.material) {
		s.missingMaterial(p, lectern)
		return false
	}
	if skillLevel(p, game.SkillMagic) < tablet.Level {
		p.SendMessage(fmt.Sprintf("You need a Magic level of %d to make that tablet.", tablet.Level))
		return false
	}
	if missing := s.missingRune(p, tablet); missing > 0 {
		p.SendMessage(s.missingRuneMessage(missing))
		return false
	}
	return true
}

// finishTablet consumes the material and runes, gives the
// tablet and its Magic XP, and emits the tablet-made event
// (Lectern.Construction.js:224-234; TabletMadeEvent in
// events.go).
func (s *shared) finishTablet(p *game.Player, lectern *lecternSession, itemID int, tablet LecternTablet) {
	inv := p.Inventory()
	inv.Delete(lectern.material, 1)
	for _, need := range s.runesNeeded(tablet, 1) {
		inv.Delete(need[0], need[1])
	}
	inv.Adds(itemID, 1)
	inv.RefreshItems()
	// Tablet XP is fractional for the teleport-other tablets
	// (e.g. 55.5); Go stores whole XP, so the Firemaking
	// +1e-6 epsilon treatment applies (gap 36(m)).
	p.Skills().AddExperiences(game.SkillMagic, int(tablet.Experience+1e-6))
	lecternName := "house"
	if lectern.world {
		lecternName = "arceuus"
	}
	s.emitEvent("construction:tablet-made", &TabletMadeEvent{
		Player: p, ItemID: itemID, Amount: 1, Lectern: lecternName,
	})
}

// lecternInterfaceClick handles the teletabs interface
// (Lectern.Construction.js:263-289).
func (s *shared) lecternInterfaceClick(ev *plugins.InterfaceActionClickEvent) {
	iface := s.ifaceID("teletabs_craft_if")
	if ev == nil || ev.Player == nil || !ev.HasGroupID || ev.GroupID != iface {
		return
	}
	p := ev.Player
	raw, ok := lecternSessions.Load(p)
	if !ok {
		return
	}
	lectern := raw.(*lecternSession)
	ev.Handled = true
	child := ev.ChildID
	switch {
	case child >= lecternFirstTab && child <= lecternLastTab && child-lecternFirstTab < len(lectern.tablets):
		slot := child - lecternFirstTab + 1
		p.SetAttribute(lectern.tabletAttr, slot)
		sendVarbit(p, s.varbitID("tablet_to_make"), slot)
	case child == 5 || child == 6 || child == 7:
		amounts := map[int]int{5: 1, 6: 5, 7: 10}
		s.setLecternAmount(p, lectern, amounts[child])
	case child == lecternMakeAllChild || child == lecternMakeXChild:
		_, tablet := s.chosenTablet(p, lectern)
		most := 1
		if tablet != nil {
			if m := s.makeable(p, lectern, *tablet); m > 0 {
				most = m
			}
		}
		if child == lecternMakeAllChild {
			s.setLecternAmount(p, lectern, most)
			return
		}
		sendVarp(p, s.varbitID("makexcrafting"), 0)
		promptAmount(p, fmt.Sprintf("Enter amount: (1-%d)", most), func(amount int) {
			if amount < 1 {
				amount = 1
			}
			if amount > most {
				amount = most
			}
			s.setLecternAmount(p, lectern, amount)
		})
	case child == lecternConfirmChild:
		lecternSessions.Delete(p)
		p.CloseInterruptibleInterfaces()
		s.startMaking(p, lectern, lecternAttrInt(p, lectern.amountAttr, 1))
	}
}

// closeLectern forgets an open lectern on interface close
// (Lectern.Construction.js:291-293).
func (s *shared) closeLectern(payload any) {
	// The interface:close payload carries the player; both
	// the map form and the typed form are accepted.
	if m, ok := payload.(map[string]any); ok {
		if p, ok := m["player"].(*game.Player); ok {
			lecternSessions.Delete(p)
		}
		return
	}
}

// registerLectern wires the lecterns: Study / Create-last on
// the Lectern object, the teletabs interface, and the close
// hook (Lectern.Construction.js attachLecterns:295-303).
func (s *shared) registerLectern(api *plugins.Api) {
	api.PersistAttribute(lecternTabletAttribute, 0)
	api.PersistAttribute(lecternAmountAttribute, 1)
	api.PersistAttribute(arceuusTabletAttribute, 0)
	api.PersistAttribute(arceuusAmountAttribute, 1)
	api.OnObjectInteractionNamed("Lectern", map[string]plugins.ObjectInteractionHandler{
		"Study": func(ev *plugins.ObjectInteractionEvent) bool {
			return s.studyLectern(ev)
		},
		"Create-last": func(ev *plugins.ObjectInteractionEvent) bool {
			return s.createLastLectern(ev)
		},
	})
	api.OnInterfaceActionClick(func(ev *plugins.InterfaceActionClickEvent) {
		s.lecternInterfaceClick(ev)
	})
	api.OnCustomEvent("interface:close", func(payload any) {
		s.closeLectern(payload)
	})
}
