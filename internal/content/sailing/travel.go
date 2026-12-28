package sailing

// Boat travel by tablet, spell and cape (BoatTeleport.
// Sailing.js, SummonBoat.Sailing.js): teleport to a
// moored boat's dock, summon a boat to the nearby dock,
// and the Sailing cape's teleports and rename.

import (
	"fmt"
	"strings"
	"unicode"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	nearDockRange      = 16 // BoatTeleport.Sailing.js:27
	pandemoniumDock    = "the_pandemonium"
	spellOpLastBoat    = 2
	teleportWilderness = 20

	teleportSpellName  = "Teleport to Boat"
	teleportSpellXP    = 77
	summonSpellName    = "Summon Boat"
	summonSpellXP      = 66
	noGreaterFocusText = "Your boat needs to have a greater teleport focus on it for you to do that."
	noPandemoniumText  = "You must have completed Pandemonium to use this spell."
	// BoatTeleport.Sailing.js:28-37, SummonBoat.Sailing.js:48-53.

	summonRange      = 16 // SummonBoat.Sailing.js:35
	seqBreakTablet   = 4069
	soundBreakTablet = 965
	seqCast          = 1818
	spotCast         = 343
	soundCast        = 199
	castTicks        = 2
	busyTicks        = 4
	seqSpell         = 725
	spotSpell        = 3546
	spotSpellHeight  = 92
	soundSpell       = 10900
	soundSpellDelay  = 25
	// SummonBoat.Sailing.js:37-55.

	notNearDockText      = "You need to be near a dock or mooring point to use this tablet."
	spellNotNearDockText = "You need to be near a dock or mooring point to use this spell."
	noFocusText          = "Your boat needs to have a teleport focus on it for you to do that."
	// SummonBoat.Sailing.js:45-47.

	cargoWarningBox = "It seems there's something in the cargo hold of that boat. If you<br>summon the boat, the cargo will be lost."
	cargoYes        = "Yes, summon it without cargo."
	cargoNo         = "No, I'd like to keep my cargo."
	// SummonBoat.Sailing.js:58-60.

	scriptEnterInput = 110 // PacketSender.ts:446-452
)

// clearBusy clears the boat selection's busy varbit
// (BoatTeleport.Sailing.js:52-54).
func clearBusy(p *game.Player) {
	sendVarbit(p, varbitBusy, 0)
}

// clearSelectionInterface drops the boat selection's
// interface id: choosing a boat closes the selection
// (sendInterfaceRemoval, BoatSelection.Sailing.js:100-105),
// and the teleport checks that follow must not see the
// player as busy with an interface open. The session's
// removal already resets it in production; this keeps
// the ordering when it hasn't.
func clearSelectionInterface(p *game.Player) {
	if p != nil && p.GetInterfaceId() == selectionGroup {
		p.SetInterfaceId(-1)
	}
}

// boatBySlot is the player's boat in a slot, or nil.
func boatBySlot(p *game.Player, slot int) *game.OwnedBoat {
	state := p.GetSailing()
	if state == nil {
		return nil
	}
	for i := range state.Boats {
		if state.Boats[i].Slot == slot {
			return &state.Boats[i]
		}
	}
	return nil
}

// attrSlot reads a slot attribute (an integer, however it
// was stored).
func attrSlot(p *game.Player, key string) (int, bool) {
	switch value := p.GetAttribute(key).(type) {
	case int:
		return value, true
	case int64:
		return int(value), true
	case float64:
		return int(value), true
	}
	return 0, false
}

// isSpell reports whether a spell cast event is for the
// spell named (SummonBoat.Sailing.js:237-240).
func isSpell(event *plugins.SpellCastEvent, name string) bool {
	return event != nil && strings.EqualFold(strings.TrimSpace(event.SpellName), name)
}

// spellUnlockedRequest is the magic:spell-unlocked query
// (SummonBoat.Sailing.js:232-234).
type spellUnlockedRequest struct {
	Player   *game.Player
	Name     string
	Unlocked bool
}

// pandemoniumOrUnlocked reports The Pandemonium done
// (the shipwright slice's pandemoniumDone), unless
// content lifts the spell's lock. No quest system exists
// in Go, so an unanswered query fails closed
// (SummonBoat.Sailing.js:227-235).
func (s *shared) pandemoniumOrUnlocked(p *game.Player, spellName string) bool {
	if s.pandemoniumDone(p) {
		return true
	}
	unlock := &spellUnlockedRequest{Player: p, Name: strings.ToLower(spellName)}
	s.emitEvent("magic:spell-unlocked", unlock)
	return unlock.Unlocked
}

// boatSpell is a standard-spellbook boat spell: the
// cache's level and runes, with the transcribed values
// where the cache has none (SummonBoat.Sailing.js:204-222).
type boatSpell struct {
	name       string
	spellID    int
	level      int
	runes      []game.Item
	experience int
	members    bool
}

// Transcribed fallbacks (BoatTeleport.Sailing.js:13-14,
// SummonBoat.Sailing.js:20-21): law 563, earth 557,
// water 555.
var boatSpellFallbacks = map[string]boatSpell{
	teleportSpellName: {
		name: teleportSpellName, level: 67, experience: teleportSpellXP, members: true,
		runes: []game.Item{game.NewItem(563, 2), game.NewItem(557, 2), game.NewItem(555, 2)},
	},
	summonSpellName: {
		name: summonSpellName, level: 56, experience: summonSpellXP, members: true,
		runes: []game.Item{game.NewItem(563, 2), game.NewItem(557, 1), game.NewItem(555, 1)},
	},
}

// boatSpellFor resolves a boat spell from the cache,
// falling back to the transcribed requirements when the
// cache is absent (upstream throws; Go degrades).
func (s *shared) boatSpellFor(name string) boatSpell {
	fallback := boatSpellFallbacks[name]
	if !s.ready() || s.tables.defs == nil {
		return fallback
	}
	ref, ok := s.tables.defs.GetSpellByName(name)
	if !ok {
		return fallback
	}
	requirements, ok := s.tables.defs.GetSpellRequirements(name)
	if !ok {
		return fallback
	}
	spell := boatSpell{
		name: name, spellID: ref.WidgetID, level: requirements.Level,
		experience: fallback.experience, members: true,
	}
	for _, rune := range requirements.Runes {
		spell.runes = append(spell.runes, game.NewItem(rune.ID, rune.Amount))
	}
	return spell
}

// canCastBoatSpell is Spell.canCast for a boat spell
// (Spell.ts:190-251, mirrored from the engine's
// canCastSpell, which is unexported): level, disabled
// gate, spellbook match, rune shortfall and rune source,
// then on consume rune-saving, rune deletion, the
// spellbook-swap end and the cast-committed event. The
// base Spell has no shared cast delay, equipment or
// cooldown (SummonBoat.Sailing.js:213-220).
func (s *shared) canCastBoatSpell(p *game.Player, spell boatSpell, consume bool) bool {
	if p == nil {
		return false
	}
	combat := p.GetCombat()
	if combat == nil || p.Skills() == nil {
		return false
	}
	if p.Skills().CurrentLevel(game.SkillMagic) < spell.level {
		p.SendMessage(fmt.Sprintf("You need a Magic level of %d to cast this spell.", spell.level))
		combat.Reset()
		return false
	}
	if game.Hooks.SpellDisabled != nil && game.Hooks.SpellDisabled(p, game.SpellbookNormal, spell.spellID, nil) {
		combat.SetCastSpell(nil)
		combat.Reset()
		return false
	}
	if p.Spellbook() != game.SpellbookNormal {
		game.SetAutocast(p, nil)
		combat.SetCastSpell(nil)
		combat.Reset()
		return false
	}
	var toConsume, shortfall []game.Item
	if len(spell.runes) > 0 {
		toConsume = s.boatSpellItemsToConsume(p, spell)
		shortfall = boatSpellShortfall(p, toConsume)
		if len(shortfall) > 0 && !checkBoatSpellRuneSource(p, shortfall) {
			p.SendMessage(boatSpellMissingMessage(p, shortfall))
			combat.SetCastSpell(nil)
			combat.Reset()
			return false
		}
	}
	if !consume {
		return true
	}
	saving := &game.MagicRuneSavingPayload{Player: p, Offensive: false}
	s.emitMagicEvent(p, "magic:rune-saving", saving)
	if saving.Saved {
		if saving.Message != "" {
			p.SendMessage(saving.Message)
		}
	} else {
		if inv := p.Inventory(); inv != nil {
			for _, item := range toConsume {
				inv.Deletes(item)
			}
		}
		if len(shortfall) > 0 && game.Hooks.ConsumeSpellRuneSource != nil {
			game.Hooks.ConsumeSpellRuneSource(p, shortfall)
		}
	}
	// A cast that pays (or is spared) its runes ends the
	// Spellbook Swap (Spell.ts:17-24).
	if p.GetAttribute("lunar:spellbook-swap") != nil {
		p.SetAttribute("lunar:spellbook-swap", nil)
		game.ChangeSpellbook(p, game.SpellbookLunar, true, nil)
	}
	ctx := &game.SpellCastContext{Spell: spell, Tick: s.cycle(), Data: map[string]any{}}
	s.emitMagicEvent(p, "magic:cast-committed", &game.MagicCastCommittedPayload{
		Player: p, Spell: spell, Context: ctx, RunesSaved: saving.Saved,
	})
	return true
}

// emitMagicEvent emits a magic event the engine's way
// (through the player's custom-event seam).
func (s *shared) emitMagicEvent(p *game.Player, name string, payload any) {
	if p != nil && p.EmitCustomEvent != nil {
		p.EmitCustomEvent(name, payload)
		return
	}
	s.emitEvent(name, payload)
}

// boatSpellItemsToConsume is Spell.itemsToConsume: the
// whole-cost bypass, the per-rune bypass, then the
// magic:spell-cost event (Spell.ts:118-137).
func (s *shared) boatSpellItemsToConsume(p *game.Player, spell boatSpell) []game.Item {
	if len(spell.runes) == 0 {
		return nil
	}
	if game.Hooks.SpellRuneBypass != nil && game.Hooks.SpellRuneBypass(p, game.SpellbookNormal, spell.spellID, 0) {
		return nil
	}
	var paid, covered []game.Item
	for _, item := range spell.runes {
		if game.Hooks.SpellRuneBypass != nil && game.Hooks.SpellRuneBypass(p, game.SpellbookNormal, spell.spellID, item.ID()) {
			covered = append(covered, item)
		} else {
			paid = append(paid, item)
		}
	}
	cost := &game.MagicSpellCostPayload{Player: p, Spell: spell, Items: paid, Covered: covered}
	s.emitMagicEvent(p, "magic:spell-cost", cost)
	return cost.Items
}

// boatSpellShortfall is Spell.inventoryShortfall
// (Spell.ts:168-184).
func boatSpellShortfall(p *game.Player, items []game.Item) []game.Item {
	required := map[int]int{}
	var order []int
	for _, item := range items {
		if _, ok := required[item.ID()]; !ok {
			order = append(order, item.ID())
		}
		required[item.ID()] += item.Amount()
	}
	var missing []game.Item
	inv := p.Inventory()
	for _, id := range order {
		have := 0
		if inv != nil {
			have = inv.GetAmount(id)
		}
		if short := required[id] - have; short > 0 {
			missing = append(missing, game.NewItem(id, short))
		}
	}
	return missing
}

func checkBoatSpellRuneSource(p *game.Player, items []game.Item) bool {
	if len(items) == 0 || game.Hooks.CheckSpellRuneSource == nil {
		return false
	}
	return game.Hooks.CheckSpellRuneSource(p, items)
}

// boatSpellRuneNames names the runes the boat spells
// cost, for the missing-runes message when no item
// definitions are loaded (Spell.ts:139-156 reads the
// definition's name).
var boatSpellRuneNames = map[int]string{
	555: "Water rune",
	557: "Earth rune",
	563: "Law rune",
}

// boatSpellMissingMessage is Spell.missingItemsMessage
// (Spell.ts:139-156).
func boatSpellMissingMessage(p *game.Player, shortfall []game.Item) string {
	if len(shortfall) == 0 {
		return "You do not have the required items to cast this spell."
	}
	first := shortfall[0]
	for _, item := range shortfall {
		if !checkBoatSpellRuneSource(p, []game.Item{item}) {
			first = item
			break
		}
	}
	name := p.ItemName(first.ID())
	if name == "" {
		name = boatSpellRuneNames[first.ID()]
	}
	if name == "" {
		return "You do not have the required items to cast this spell."
	}
	var plural string
	if strings.HasSuffix(strings.ToLower(name), "rune") {
		plural = titleCaseWords(name) + "s"
	} else {
		plural = strings.ToLower(name) + "s"
	}
	return fmt.Sprintf("You do not have enough %s to cast this spell.", plural)
}

// titleCaseWords uppercases the first letter of each
// word (Spell.ts:153).
func titleCaseWords(name string) string {
	var out []rune
	boundary := true
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if boundary {
				out = append(out, unicode.ToUpper(r))
			} else {
				out = append(out, r)
			}
			boundary = false
		} else {
			out = append(out, r)
			boundary = true
		}
	}
	return string(out)
}

// hasGreaterFocus reports a greater teleport focus
// built (BoatTeleport.Sailing.js:44-46).
func (s *shared) hasGreaterFocus(boat *game.OwnedBoat) bool {
	return s.tables.teleportFocusOf(boat) == 2
}

// reachableBoats is the player's moored boats with a
// greater teleport focus (BoatTeleport.Sailing.js:49-51).
func (s *shared) reachableBoats(p *game.Player) []*game.OwnedBoat {
	state := p.GetSailing()
	if state == nil {
		return nil
	}
	var boats []*game.OwnedBoat
	for i := range state.Boats {
		boat := &state.Boats[i]
		if boat.Location.Kind == game.BoatLocationDocked && s.hasGreaterFocus(boat) {
			boats = append(boats, boat)
		}
	}
	return boats
}

// landingOf is the landing of the dock where the boat in
// slot is moored, or false (with busy cleared) when it
// can't be chosen (BoatTeleport.Sailing.js:57-66).
func (s *shared) landingOf(p *game.Player, slot int) (game.Location, bool) {
	var boat *game.OwnedBoat
	for _, candidate := range s.reachableBoats(p) {
		if candidate.Slot == slot {
			boat = candidate
			break
		}
	}
	var dock *PortRow
	if boat != nil {
		dock = s.dockByID(boat.Location.Dock)
	}
	if dock == nil || dock.Landing == nil {
		if boat == nil {
			p.SendMessage("You can't choose that boat at the moment.")
		}
		clearBusy(p)
		return game.Location{}, false
	}
	return game.Location{X: dock.Landing.X, Y: dock.Landing.Y, Z: dock.Landing.Z}, true
}

// teleportToBoat teleports to the dock where the boat in
// slot is moored, using up one tablet
// (BoatTeleport.Sailing.js:69-77).
func (s *shared) teleportToBoat(p *game.Player, itemID, slot int) {
	clearSelectionInterface(p)
	landing, ok := s.landingOf(p, slot)
	if !ok {
		return
	}
	inv := p.Inventory()
	if inv == nil || !inv.Contains(itemID) || !game.CheckTeleportReqs(p, landing, teleportWilderness, "") {
		clearBusy(p)
		return
	}
	useTablet := func() { inv.DeleteNumber(itemID, 1) }
	game.Teleport(p, landing, game.TeleportTypeTeleTab, func() { clearBusy(p) }, useTablet)
}

// teleportBySpell is the spell's teleport to the boat in
// slot: runes and XP as it casts, after any teleport
// warning (BoatTeleport.Sailing.js:80-97).
func (s *shared) teleportBySpell(p *game.Player, slot int) {
	clearSelectionInterface(p)
	landing, ok := s.landingOf(p, slot)
	if !ok {
		return
	}
	spell := s.boatSpellFor(teleportSpellName)
	if !s.canCastBoatSpell(p, spell, false) || !game.CheckTeleportReqs(p, landing, teleportWilderness, "") {
		clearBusy(p)
		return
	}
	game.ConfirmTeleport(p, landing, func(item *game.Item) {
		// Asked again after any warning: the boat may have
		// moved meanwhile.
		still, ok := s.landingOf(p, slot)
		if !ok {
			return
		}
		if still.X != landing.X || still.Y != landing.Y ||
			!game.CheckTeleportReqs(p, landing, teleportWilderness, "") ||
			!s.canCastBoatSpell(p, spell, true) {
			clearBusy(p)
			return
		}
		grantXP(p, game.SkillMagic, teleportSpellXP)
		p.SetAttribute(attrLastTeleportedBoat, slot)
		game.Teleport(p, landing, game.TeleportTypeForSpellbook(p.Spellbook()), func() { clearBusy(p) }, nil)
	}, teleportWilderness, game.TeleportConfirmOptions{Refused: func() { clearBusy(p) }})
}

// lastBoatOf is the boat "Last Boat" goes to: the one
// last teleported to, else the one at the player's last
// dock, else the first (BoatTeleport.Sailing.js:100-105).
func (s *shared) lastBoatOf(p *game.Player, boats []*game.OwnedBoat) *game.OwnedBoat {
	if slot, ok := attrSlot(p, attrLastTeleportedBoat); ok {
		for _, boat := range boats {
			if boat.Slot == slot {
				return boat
			}
		}
	}
	if state := p.GetSailing(); state != nil && state.LastDock != nil {
		for _, boat := range boats {
			if boat.Location.Dock == *state.LastDock {
				return boat
			}
		}
	}
	if len(boats) > 0 {
		return boats[0]
	}
	return nil
}

// currentDock is the selection's current dock: the dock
// the player is near, else their last dock, else the
// first boat's (BoatTeleport.Sailing.js:126-128).
func (s *shared) currentDock(p *game.Player, boats []*game.OwnedBoat) *PortRow {
	if dock := s.dockNear(p, nearDockRange); dock != nil {
		return dock
	}
	if state := p.GetSailing(); state != nil && state.LastDock != nil {
		if dock := s.dockByID(*state.LastDock); dock != nil {
			return dock
		}
	}
	if len(boats) > 0 {
		return s.dockByID(boats[0].Location.Dock)
	}
	return nil
}

func (s *shared) castTeleportSpell(event *plugins.SpellCastEvent) {
	if !isSpell(event, teleportSpellName) {
		return
	}
	event.Handled = true
	p := event.Player
	if !s.pandemoniumOrUnlocked(p, teleportSpellName) {
		p.SendMessage(noPandemoniumText)
		return
	}
	boats := s.reachableBoats(p)
	if len(boats) == 0 {
		p.SendMessage(noGreaterFocusText)
		return
	}
	if event.OpID == spellOpLastBoat {
		s.teleportBySpell(p, s.lastBoatOf(p, boats).Slot)
		return
	}
	s.openBoatSelection(p, selectionTeleportToBoat, s.currentDock(p, boats), func(slot int) {
		s.teleportBySpell(p, slot)
	}, nil)
}

// breakTeleportTablet is the Teleport to boat tablet's
// Break (BoatTeleport.Sailing.js:173-183).
func (s *shared) breakTeleportTablet(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	core := s.sailingCore()
	if p == nil || core == nil {
		return true
	}
	if core.InstanceAboard(p) != nil {
		p.SendMessage("You're already on a boat.")
		return true
	}
	boats := s.reachableBoats(p)
	if len(boats) == 0 {
		p.SendMessage("You need a moored boat with a greater teleport focus to use this tablet.")
		return true
	}
	itemID := event.ItemID
	s.openBoatSelection(p, selectionTeleportToBoat, s.currentDock(p, boats), func(slot int) {
		s.teleportToBoat(p, itemID, slot)
	}, nil)
	return true
}

// capeTeleportRequest is the sailing:cape-teleport query
// (BoatTeleport.Sailing.js:130-136).
type capeTeleportRequest struct {
	Player  *game.Player
	Target  string
	Handled bool
}

func (s *shared) capeTeleport(payload any) {
	var p *game.Player
	var target string
	handled := false
	setHandled := func() {}
	switch request := payload.(type) {
	case *capeTeleportRequest:
		if request == nil {
			return
		}
		p, target, handled = request.Player, request.Target, request.Handled
		setHandled = func() { request.Handled = true }
	case map[string]any:
		p, _ = request["player"].(*game.Player)
		target, _ = request["target"].(string)
		handled, _ = request["handled"].(bool)
		setHandled = func() { request["handled"] = true }
	default:
		return
	}
	if p == nil || handled {
		return
	}
	setHandled()
	core := s.sailingCore()
	if core == nil {
		return
	}
	if target == "boat to pandemonium" {
		s.teleportBoatToPandemonium(p)
		return
	}
	if target == "pandemonium" {
		if dock := s.dockByID(pandemoniumDock); dock != nil && dock.Landing != nil {
			s.teleportTo(p, game.Location{X: dock.Landing.X, Y: dock.Landing.Y, Z: dock.Landing.Z})
		}
		return
	}
	if core.InstanceAboard(p) != nil {
		p.SendMessage("You're already on a boat.")
		return
	}
	boats := s.reachableBoats(p)
	if len(boats) == 0 {
		p.SendMessage("You need a moored boat with a greater teleport focus to do that.")
		return
	}
	if target == "last-boat" {
		last := boats[0]
		if state := p.GetSailing(); state != nil && state.LastDock != nil {
			for _, boat := range boats {
				if boat.Location.Dock == *state.LastDock {
					last = boat
					break
				}
			}
		}
		if dock := s.dockByID(last.Location.Dock); dock != nil && dock.Landing != nil {
			s.teleportTo(p, game.Location{X: dock.Landing.X, Y: dock.Landing.Y, Z: dock.Landing.Z})
		}
		return
	}
	s.openBoatSelection(p, selectionTeleportToBoat, s.currentDock(p, boats), func(slot int) {
		if landing, ok := s.landingOf(p, slot); ok {
			s.teleportTo(p, landing)
		}
	}, nil)
}

// teleportTo is a cape teleport; busy clears when it
// lands or doesn't happen (BoatTeleport.Sailing.js:163-171).
func (s *shared) teleportTo(p *game.Player, destination game.Location) {
	clearSelectionInterface(p)
	if !game.CheckTeleportReqs(p, destination, teleportWilderness, "") {
		clearBusy(p)
		return
	}
	game.ConfirmTeleport(p, destination, func(item *game.Item) {
		game.Teleport(p, destination, game.TeleportTypeNormal, func() { clearBusy(p) }, nil)
	}, teleportWilderness, game.TeleportConfirmOptions{Refused: func() { clearBusy(p) }})
}

// teleportBoatToPandemonium moves one of the player's
// boats to the Pandemonium, no focus needed
// (BoatTeleport.Sailing.js:189-200).
func (s *shared) teleportBoatToPandemonium(p *game.Player) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	if core.InstanceAboard(p) != nil {
		p.SendMessage("You must disembark before teleporting your boat.")
		return
	}
	state := p.GetSailing()
	var boats []*game.OwnedBoat
	if state != nil {
		for i := range state.Boats {
			if state.Boats[i].Location.Kind != game.BoatLocationSunk {
				boats = append(boats, &state.Boats[i])
			}
		}
	}
	if len(boats) == 0 {
		p.SendMessage("You don't have a boat to teleport.")
		return
	}
	s.chooseCapeBoat(p, boats, func(boat *game.OwnedBoat) {
		s.moveBoatToPandemonium(p, boat)
	})
}

func (s *shared) moveBoatToPandemonium(p *game.Player, boat *game.OwnedBoat) {
	dock := s.dockByID(pandemoniumDock)
	if dock == nil || boat.Location.Kind == game.BoatLocationSunk {
		p.SendMessage("You can't choose that boat at the moment.")
		return
	}
	if boat.Location.Kind == game.BoatLocationDocked && boat.Location.Dock == pandemoniumDock {
		p.SendMessage("That boat is already at the Pandemonium.")
		return
	}
	boat.Location = game.BoatLocation{Kind: game.BoatLocationDocked, Dock: pandemoniumDock}
	s.dropLostOnRecovery(boat)
	s.sendBoatVarbits(p)
	p.SendMessage(fmt.Sprintf("Your boat has been teleported to %s.", dock.TheName))
}

// chooseCapeBoat acts on one boat directly; with several,
// the cape asks which one (BoatTeleport.Sailing.js:215-222).
func (s *shared) chooseCapeBoat(p *game.Player, boats []*game.OwnedBoat, onChoose func(*game.OwnedBoat)) {
	if len(boats) == 1 {
		onChoose(boats[0])
		return
	}
	choices := boats
	if len(choices) > 5 {
		choices = choices[:5]
	}
	pairs := make([]any, 0, len(choices)*2)
	for i, boat := range choices {
		index := i
		pairs = append(pairs,
			fmt.Sprintf("%s (slot %d)", s.boatName(boat), boat.Slot+1),
			plugins.PromptCallback(func(*game.Player, int, string) { onChoose(choices[index]) }))
	}
	s.api.SendMultiChatboxPrompt(p, "Select a boat", pairs...)
}

// parseBoatName reads one descriptor and one noun from
// the boat name lists (BoatTeleport.Sailing.js:225-233).
func (s *shared) parseBoatName(text string) (game.BoatName, bool) {
	if !s.ready() {
		return game.BoatName{}, false
	}
	parts := strings.Fields(text)
	if len(parts) != 2 {
		return game.BoatName{}, false
	}
	words := s.tables.BoatNames.Words
	find := func(list int, word string) int {
		if list >= len(words) {
			return -1
		}
		for i, candidate := range words[list] {
			if strings.EqualFold(candidate, word) {
				return i
			}
		}
		return -1
	}
	descriptor := find(1, parts[0])
	noun := find(2, parts[1])
	if descriptor < 0 || noun < 0 {
		return game.BoatName{}, false
	}
	return game.BoatName{0, descriptor + 1, noun + 1}, true
}

func (s *shared) promptRename(p *game.Player, boat *game.OwnedBoat) {
	p.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{Execute: func(value string) {
		name, ok := s.parseBoatName(value)
		if !ok {
			p.SendMessage("Choose one descriptor and one noun from the boat name list.")
			return
		}
		boat.Name = name
		s.sendBoatVarbits(p)
		p.SendMessage(fmt.Sprintf("Your boat is now called %s.", s.boatName(boat)))
	}})
	// One validated text prompt instead of the live
	// two-column name list.
	sendClientScript(p, scriptEnterInput,
		game.ClientScriptString("Choose a boat name (descriptor and noun):"), game.ClientScriptInt(0))
}

func (s *shared) renameBoat(p *game.Player) {
	state := p.GetSailing()
	var boats []*game.OwnedBoat
	if state != nil {
		for i := range state.Boats {
			boats = append(boats, &state.Boats[i])
		}
	}
	if len(boats) == 0 {
		p.SendMessage("You don't have a boat to rename.")
		return
	}
	s.chooseCapeBoat(p, boats, func(boat *game.OwnedBoat) {
		s.promptRename(p, boat)
	})
}

// capeRenameBoatRequest is the sailing:cape-rename-boat
// query (BoatTeleport.Sailing.js:254-258).
type capeRenameBoatRequest struct {
	Player  *game.Player
	Handled bool
}

func (s *shared) capeRenameBoat(payload any) {
	var p *game.Player
	handled := false
	setHandled := func() {}
	switch request := payload.(type) {
	case *capeRenameBoatRequest:
		if request == nil {
			return
		}
		p, handled = request.Player, request.Handled
		setHandled = func() { request.Handled = true }
	case map[string]any:
		p, _ = request["player"].(*game.Player)
		handled, _ = request["handled"].(bool)
		setHandled = func() { request["handled"] = true }
	default:
		return
	}
	if p == nil || handled {
		return
	}
	setHandled()
	s.renameBoat(p)
}

// --- Summon Boat ---

// hasFocus reports a teleport focus built
// (SummonBoat.Sailing.js:85-87).
func (s *shared) hasFocus(boat *game.OwnedBoat) bool {
	return s.tables.teleportFocusOf(boat) > 0
}

// summonRefusal is why a boat can't be summoned to a
// dock, or "" (SummonBoat.Sailing.js:89-94).
func (s *shared) summonRefusal(p *game.Player, boat *game.OwnedBoat, dock *PortRow) string {
	if boat == nil {
		return "You can't choose that boat at the moment."
	}
	if !s.hasFocus(boat) {
		return noFocusText
	}
	if boat.Location.Kind == game.BoatLocationDocked && boat.Location.Dock == dock.ID {
		return "That boat is already at the nearby dock."
	}
	if core := s.sailingCore(); core != nil {
		return core.RecoverRefusal(p, boat.Slot, dock.ID)
	}
	return ""
}

// summonCast is how a summon is paid for and shown
// (SummonBoat.Sailing.js:100-104).
type summonCast struct {
	usable func(*game.Player) bool
	near   string
	pay    func(*game.Player) bool
	cast   func(*game.Player)
	landed func(*game.Player)
}

func tabletCast(itemID int) summonCast {
	return summonCast{
		usable: func(p *game.Player) bool {
			inv := p.Inventory()
			return inv != nil && inv.Contains(itemID)
		},
		near: notNearDockText,
		// The tablet goes with the boat's move, not with
		// the cast two ticks later.
		pay: func(p *game.Player) bool {
			if inv := p.Inventory(); inv != nil {
				inv.DeleteNumber(itemID, 1)
			}
			return true
		},
		cast: func(p *game.Player) {
			p.PerformAnimation(seqBreakTablet, 16)
			playSound(p, soundBreakTablet, 15)
		},
		landed: func(p *game.Player) {
			p.PerformGraphic(spotCast, 0, 0)
			p.PerformAnimation(seqCast, 0)
			at := p.Location()
			game.PlayAreaSound(game.PlayAreaSoundOptions{
				SoundID: soundCast, X: at.X, Y: at.Y, Level: at.Z,
				Radius: 10, Source: p,
			})
		},
	}
}

func (s *shared) spellSummonCast() summonCast {
	spell := s.boatSpellFor(summonSpellName)
	return summonCast{
		usable: func(p *game.Player) bool { return s.canCastBoatSpell(p, spell, false) },
		near:   spellNotNearDockText,
		pay: func(p *game.Player) bool {
			if !s.canCastBoatSpell(p, spell, true) {
				return false
			}
			grantXP(p, game.SkillMagic, summonSpellXP)
			return true
		},
		cast: func(p *game.Player) {
			p.PerformAnimation(seqSpell, 0)
			p.PerformGraphic(spotSpell, spotSpellHeight, 0)
			playSound(p, soundSpell, soundSpellDelay)
		},
		landed: func(*game.Player) {},
	}
}

// summon summons the boat in slot to dock, paid for by a
// tablet or the spell; cargo it would lose asks first
// (SummonBoat.Sailing.js:143-151).
func (s *shared) summon(p *game.Player, by summonCast, dock *PortRow, slot int) {
	boat := boatBySlot(p, slot)
	if s.summonRefused(p, by, boat, dock) {
		return
	}
	if s.holdsLostOnRecovery(boat) {
		s.warnSummonCargo(p, dock, func() { s.summonNow(p, by, dock, slot) })
		return
	}
	s.summonNow(p, by, dock, slot)
}

// summonRefused sends the refusal, if any, and clears
// busy; false when the summon can go ahead
// (SummonBoat.Sailing.js:154-160).
func (s *shared) summonRefused(p *game.Player, by summonCast, boat *game.OwnedBoat, dock *PortRow) bool {
	if !by.usable(p) {
		clearBusy(p)
		return true
	}
	refusal := s.summonRefusal(p, boat, dock)
	if refusal == "" {
		return false
	}
	if refusal != "" {
		p.SendMessage(refusal)
	}
	clearBusy(p)
	return true
}

// warnSummonCargo is the cargo warning's message box, then the
// question; nothing is used up until Yes
// (SummonBoat.Sailing.js:163-172).
func (s *shared) warnSummonCargo(p *game.Player, dock *PortRow, proceed func()) {
	clearBusy(p)
	question := fmt.Sprintf("Summon your boat to %s? Any cargo will be lost.", dock.TheName)
	chain := game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, cargoWarningBox)).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			s.api.SendMultiChatboxPrompt(p, question,
				cargoYes, plugins.PromptCallback(func(*game.Player, int, string) { proceed() }),
				cargoNo, plugins.PromptCallback(func(*game.Player, int, string) {}))
		})))
	p.GetDialogueManager().StartDialogues(chain)
}

func (s *shared) summonNow(p *game.Player, by summonCast, dock *PortRow, slot int) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	boat := boatBySlot(p, slot)
	// Asked again after a cargo warning: the player may
	// have walked away from the dock meanwhile.
	if near := s.dockNear(p, summonRange); near == nil || near.ID != dock.ID || core.InstanceAboard(p) != nil {
		p.SendMessage(by.near)
		clearBusy(p)
		return
	}
	if s.summonRefused(p, by, boat, dock) {
		return
	}
	if !by.pay(p) {
		clearBusy(p)
		return
	}
	core.Recover(p, slot, dock.ID)
	s.dropLostOnRecovery(boat)
	s.sendBoatVarbits(p)
	p.SetAttribute(attrLastSummonedBoat, slot)
	by.cast(p)
	s.later(p, castTicks, func() {
		p.SendMessage(fmt.Sprintf("Your boat has been summoned to %s.", dock.TheName))
		by.landed(p)
	})
	s.later(p, busyTicks, func() { clearBusy(p) })
}

// summonLast summons the boat last summoned
// (SummonBoat.Sailing.js:293-301).
func (s *shared) summonLast(p *game.Player, by summonCast, dock *PortRow) {
	slot, ok := attrSlot(p, attrLastSummonedBoat)
	if !ok {
		p.SendMessage("You haven't summoned a boat yet.")
		return
	}
	sendVarbit(p, varbitBusy, 1)
	s.summon(p, by, dock, slot)
}

func (s *shared) castSummonSpell(event *plugins.SpellCastEvent) {
	if !isSpell(event, summonSpellName) {
		return
	}
	event.Handled = true
	p := event.Player
	core := s.sailingCore()
	if core == nil {
		return
	}
	if !s.pandemoniumOrUnlocked(p, summonSpellName) {
		p.SendMessage(noPandemoniumText)
		return
	}
	var dock *PortRow
	if core.InstanceAboard(p) == nil {
		dock = s.dockNear(p, summonRange)
	}
	if dock == nil {
		p.SendMessage(spellNotNearDockText)
		return
	}
	hasFocused := false
	if state := p.GetSailing(); state != nil {
		for i := range state.Boats {
			if s.hasFocus(&state.Boats[i]) {
				hasFocused = true
				break
			}
		}
	}
	if !hasFocused {
		p.SendMessage(noFocusText)
		return
	}
	if event.OpID == spellOpLastBoat {
		s.summonLast(p, s.spellSummonCast(), dock)
		return
	}
	s.openBoatSelection(p, selectionSummon, dock, func(slot int) {
		s.summon(p, s.spellSummonCast(), dock, slot)
	}, nil)
}

func (s *shared) breakSummonTablet(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	core := s.sailingCore()
	if p == nil || core == nil {
		return true
	}
	var dock *PortRow
	if core.InstanceAboard(p) == nil {
		dock = s.dockNear(p, summonRange)
	}
	if dock == nil {
		p.SendMessage(notNearDockText)
		return true
	}
	itemID := event.ItemID
	s.openBoatSelection(p, selectionSummon, dock, func(slot int) {
		s.summon(p, tabletCast(itemID), dock, slot)
	}, nil)
	return true
}

func (s *shared) lastSummonBoat(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	core := s.sailingCore()
	if p == nil || core == nil {
		return true
	}
	var dock *PortRow
	if core.InstanceAboard(p) == nil {
		dock = s.dockNear(p, summonRange)
	}
	if dock == nil {
		p.SendMessage(notNearDockText)
		return true
	}
	s.summonLast(p, tabletCast(event.ItemID), dock)
	return true
}

// registerTravel wires boat travel
// (BoatTeleport.Sailing.js:261-270, SummonBoat.Sailing.js:304-310).
func (s *shared) registerTravel() {
	s.api.PersistAttribute(attrLastTeleportedBoat)
	s.api.PersistAttribute(attrLastSummonedBoat)
	s.api.OnItemActionNamed("Teleport to boat", map[string]plugins.ItemActionHandler{
		"Break": s.breakTeleportTablet,
	}, nil)
	s.api.OnItemActionNamed("Summon boat", map[string]plugins.ItemActionHandler{
		"Break":     s.breakSummonTablet,
		"Last boat": s.lastSummonBoat,
	}, nil)
	s.api.OnSpellCast(s.castTeleportSpell)
	s.api.OnSpellCast(s.castSummonSpell)
	s.api.OnCustomEvent("sailing:cape-teleport", s.capeTeleport)
	s.api.OnCustomEvent("sailing:cape-rename-boat", s.capeRenameBoat)
}
