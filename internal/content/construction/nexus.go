package construction

import (
	"sort"
	"strconv"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Slice C1 — Nexus.Construction.js (389 lines): the portal
// nexus — a portal frame with up to 41 directed destinations.
//
// Destinations come from cache enum 1377 (struct params:
// name 660, runes 664-671 already x1000, Magic level 673,
// alternate 679, e.g. Varrock -> Grand Exchange 151). The
// player's slots and left-click destination live in the
// "construction:nexus" attribute ({slots, left}); the scry
// view lives in "construction:nexus-scry".
//
// The config interface (telenexus, 19) edits temp varbits;
// Confirm saves, charging the runes x1000 for added
// destinations. Dragging reorders slots via the
// player:widget-action event. Left-click teleports to the
// left destination after 2 ticks. Scry mode views a
// destination like the scrying pool; a Wilderness
// destination only reports its adventurer count.

// nexusTiers are the nexus tiers by buildable key
// (Nexus.Construction.js:49).
var nexusTiers = map[string]struct {
	id    int
	slots int
}{
	"MARBLE_PORTAL_NEXUS":      {id: 1, slots: 4},
	"GILDED_PORTAL_NEXUS":      {id: 2, slots: 8},
	"CRYSTALLINE_PORTAL_NEXUS": {id: 3, slots: 41},
}

// nexusDestination is one nexus destination.
type nexusDestination struct {
	id        int
	spellName string // the teleport spell name (or "" for an alternate)
	name      string // the display name
	level     int
	runes     []game.Item
	alternate int // the alternate struct id, or 0
	tile      game.Location
}

// nexusDestinations caches the enum-1377 destinations.
var nexusDestinations struct {
	sync.Mutex
	loaded bool
	byID   map[int]*nexusDestination
	list   []*nexusDestination
}

// nexusSpellNameRemaps are the display-name -> spell-name
// remaps (Nexus.Construction.js SPELL_NAMES).
var nexusSpellNameRemaps = map[string]string{
	"marim": "ape atoll", "lunar isle": "moonclan",
	"waterbirth island": "waterbirth", "fenken' castle": "fenkenstrain's castle",
	"barbarian outpost": "barbarian", "port khazard": "khazard",
	"ape atoll dungeon": "ape atoll dungeon",
}

// nexusAlternates are the alternate destinations' tiles
// (Nexus.Construction.js:15-17).
var nexusAlternates = map[int]game.Location{
	151: {X: 3163, Y: 3478, Z: 0}, // Grand Exchange
	154: {X: 2726, Y: 3484, Z: 0}, // Seers' Village
	156: {X: 2583, Y: 3095, Z: 0}, // Yanille
}

// nexusDestinationsFor builds the nexus destination list
// (Nexus.Construction.js:51-96).
func (s *shared) nexusDestinationsFor() []*nexusDestination {
	nexusDestinations.Lock()
	defer nexusDestinations.Unlock()
	if nexusDestinations.loaded {
		return nexusDestinations.list
	}
	nexusDestinations.loaded = true
	nexusDestinations.byID = map[int]*nexusDestination{}
	defs := s.defs()
	if defs == nil {
		return nil
	}
	values, err := defs.GetEnumValues(1377)
	if err != nil {
		return nil
	}
	ids := make([]int, 0, len(values))
	for k := range values {
		ids = append(ids, k)
	}
	sort.Ints(ids)
	for _, id := range ids {
		structID, ok := cache.ParamInt(values, id)
		if !ok {
			continue
		}
		params, err := defs.GetStructParams(structID)
		if err != nil {
			continue
		}
		name, _ := cache.ParamString(params, 660)
		if name == "" {
			continue
		}
		dest := &nexusDestination{id: id, name: name}
		if level, ok := cache.ParamInt(params, 673); ok {
			dest.level = level
		}
		if alt, ok := cache.ParamInt(params, 679); ok && alt > 0 {
			dest.alternate = alt
		}
		// The struct stores the rune ids at params 664-667
		// and the amounts at 668-671, paired by index —
		// not (item, amount) pairs at consecutive params.
		// (Varrock's struct: ids 563/554/556, amounts
		// 1000/1000/3000 = the spell's 1 law + 1 fire + 3
		// air x1000; the old (664+i*2, 665+i*2) pairing
		// read 554 law runes + 1000 of item 1000, so
		// Confirm always refused — found live in the Phase
		// 60 nexus leg, 2026-11-30.)
		for i := 0; i < 4; i++ {
			itemID, ok1 := cache.ParamInt(params, 664+i)
			amount, ok2 := cache.ParamInt(params, 668+i)
			if ok1 && ok2 && itemID > 0 && amount > 0 {
				dest.runes = append(dest.runes, game.NewItem(itemID, amount))
			}
		}
		spellName := name
		if remapped, ok := nexusSpellNameRemaps[name]; ok {
			spellName = remapped
		}
		spellName += " teleport"
		dest.spellName = spellName
		if spell, ok := game.LookupTeleportSpell(spellName); ok {
			dest.tile = spell.Destination
		} else if tile, ok := nexusAlternates[dest.alternate]; ok {
			dest.tile = tile
		}
		nexusDestinations.byID[id] = dest
		nexusDestinations.list = append(nexusDestinations.list, dest)
	}
	return nexusDestinations.list
}

// nexusState is a player's nexus slots + left-click
// destination (Nexus.Construction.js:98-108).
type nexusState struct {
	slots []int
	left  int
}

// nexusStateOf reads a player's nexus state.
func nexusStateOf(p *game.Player) nexusState {
	state := nexusState{}
	raw, _ := p.GetAttribute("construction:nexus").(map[string]any)
	if raw == nil {
		return state
	}
	if slots, ok := raw["slots"].([]any); ok {
		for _, v := range slots {
			state.slots = append(state.slots, numInt(v))
		}
	}
	state.left = numInt(raw["left"])
	return state
}

// saveNexusState writes a player's nexus state.
func saveNexusState(p *game.Player, state nexusState) {
	slots := make([]any, 0, len(state.slots))
	for _, id := range state.slots {
		slots = append(slots, id)
	}
	p.SetAttribute("construction:nexus", map[string]any{"slots": slots, "left": state.left})
}

// nexusAt returns the nexus an event clicked, when the
// player is in a house.
func (s *shared) nexusAt(ev *plugins.ObjectInteractionEvent) (*House, RoomPosition, *RoomSave, string, int, bool) {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return nil, RoomPosition{}, nil, "", 0, false
	}
	house, pos, room, b, hotspot := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return nil, RoomPosition{}, nil, "", 0, false
	}
	tier, ok := nexusTiers[b.Key]
	if !ok {
		return nil, RoomPosition{}, nil, "", 0, false
	}
	return house, pos, room, hotspot, tier.slots, true
}

// nexusSendState sends a player's slots to the temp varbits
// (Nexus.Construction.js:110-116).
func (s *shared) nexusSendState(p *game.Player, slots []int, left int) {
	for i := 0; i < 45; i++ {
		value := 0
		if i < len(slots) {
			value = slots[i]
		}
		sendVarbit(p, s.varbitID("poh_nexus_tele_"+strconv.Itoa(i+1)), value)
	}
	sendVarbit(p, s.varbitID("poh_nexus_left_click"), left)
}

// nexusTeleport teleports through the nexus to a destination
// (Nexus.Construction.js:120-140).
func (s *shared) nexusTeleport(p *game.Player, dest *nexusDestination) {
	if dest == nil {
		return
	}
	s.emitEvent("construction:portal", PortalEvent{Player: p, Destination: dest.spellName})
	game.Teleport(p, dest.tile, game.TeleportTypeNormal, nil, nil)
}

// nexusLeftClick teleports to the left-click destination
// after 2 ticks (Nexus.Construction.js:142-150).
func (s *shared) nexusLeftClick(ev *plugins.ObjectInteractionEvent) bool {
	_, _, _, _, _, ok := s.nexusAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	state := nexusStateOf(p)
	if state.left <= 0 || state.left > len(state.slots) {
		return s.nexusTeleportMenu(ev)
	}
	nexusDestinations.Lock()
	dest := nexusDestinations.byID[state.slots[state.left-1]]
	nexusDestinations.Unlock()
	if dest == nil {
		return s.nexusTeleportMenu(ev)
	}
	s.schedule(2, func() {
		if houseFor(p) != nil {
			s.nexusTeleport(p, dest)
		}
	})
	return true
}

// nexusTeleportMenu opens the nexus teleport menu
// (Nexus.Construction.js:152-170).
func (s *shared) nexusTeleportMenu(ev *plugins.ObjectInteractionEvent) bool {
	_, _, _, _, _, ok := s.nexusAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	state := nexusStateOf(p)
	if len(state.slots) == 0 {
		p.SendMessage("You have not directed any destinations yet.")
		return true
	}
	p.SendInterface(s.ifaceID("telenexus_teleport"))
	s.nexusSendState(p, state.slots, state.left)
	return true
}

// nexusConfigure opens the nexus config interface
// (Nexus.Construction.js:172-210).
func (s *shared) nexusConfigure(ev *plugins.ObjectInteractionEvent) bool {
	house, _, _, _, slots, ok := s.nexusAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	if house.Owner != p {
		p.SendMessage("Only the house owner can change that.")
		return true
	}
	if !isBuildingMode(p) {
		p.SendMessage("You need to be in building mode to configure the nexus.")
		return true
	}
	state := nexusStateOf(p)
	if len(state.slots) > slots {
		state.slots = state.slots[:slots]
	}
	p.SendInterface(s.ifaceID("telenexus"))
	s.nexusSendState(p, state.slots, state.left)
	nexusSessions.Store(p, &nexusSession{house: house, slots: append([]int{}, state.slots...), left: state.left, max: slots})
	return true
}

// nexusSession is an open nexus config session.
type nexusSession struct {
	house *House
	slots []int
	left  int
	max   int
}

// nexusSessions are the open nexus config sessions, keyed by
// player.
var nexusSessions sync.Map // *game.Player -> *nexusSession

// nexusInterfaceClick handles the nexus interfaces
// (Nexus.Construction.js:212-290).
func (s *shared) nexusInterfaceClick(ev *plugins.InterfaceActionClickEvent) {
	if ev == nil || ev.Player == nil || !ev.HasGroupID {
		return
	}
	p := ev.Player
	teleportIface := s.ifaceID("telenexus_teleport")
	configIface := s.ifaceID("telenexus")
	switch ev.GroupID {
	case teleportIface:
		slot := ev.ChildID
		if ev.HasSlot {
			slot = ev.Slot
		}
		state := nexusStateOf(p)
		if slot < 0 || slot >= len(state.slots) {
			return
		}
		ev.Handled = true
		nexusDestinations.Lock()
		dest := nexusDestinations.byID[state.slots[slot]]
		nexusDestinations.Unlock()
		p.CloseInterruptibleInterfaces()
		// Scry mode views the destination instead of
		// teleporting (Nexus.Construction.js scry mode).
		if getVarbit(p, s.varbitID("poh_nexus_tele_scry_mode")) > 0 {
			if house := houseFor(p); house != nil && dest != nil {
				s.scryView(p, house, dest.name)
			}
			return
		}
		s.nexusTeleport(p, dest)
	case configIface:
		raw, ok := nexusSessions.Load(p)
		if !ok {
			return
		}
		session := raw.(*nexusSession)
		ev.Handled = true
		s.nexusConfigClick(p, session, ev)
	}
}

// nexusConfigClick handles one config-interface click: a
// destination row adds it to the temp slots, Confirm saves
// (Nexus.Construction.js:212-290).
func (s *shared) nexusConfigClick(p *game.Player, session *nexusSession, ev *plugins.InterfaceActionClickEvent) {
	// Confirm is the last child; destination rows are the
	// enum-1375 order (the non-slotted destinations).
	if ev.ChildID == 0 && ev.Action == 1 {
		s.nexusConfirm(p, session)
		return
	}
	dests := s.nexusDestinationsFor()
	index := ev.ChildID
	if ev.HasSlot {
		index = ev.Slot
	}
	if index < 0 || index >= len(dests) {
		return
	}
	dest := dests[index]
	if len(session.slots) >= session.max {
		p.SendMessage("You cannot add any more destinations to this nexus.")
		return
	}
	for _, id := range session.slots {
		if id == dest.id {
			return
		}
	}
	session.slots = append(session.slots, dest.id)
	s.nexusSendState(p, session.slots, session.left)
}

// nexusConfirm saves the temp slots, charging runes x1000
// for added destinations (Nexus.Construction.js:281-310).
func (s *shared) nexusConfirm(p *game.Player, session *nexusSession) {
	state := nexusStateOf(p)
	paid := map[int]bool{}
	for _, id := range state.slots {
		paid[id] = true
	}
	inv := p.Inventory()
	nexusDestinations.Lock()
	defer nexusDestinations.Unlock()
	for _, id := range session.slots {
		if paid[id] {
			continue
		}
		dest := nexusDestinations.byID[id]
		if dest == nil {
			continue
		}
		for _, rune := range dest.runes {
			if inv.GetAmount(rune.ID()) < rune.Amount() {
				p.SendMessage("You don't have enough runes to direct that destination.")
				return
			}
		}
	}
	for _, id := range session.slots {
		if paid[id] {
			continue
		}
		dest := nexusDestinations.byID[id]
		if dest == nil {
			continue
		}
		for _, rune := range dest.runes {
			inv.Delete(rune.ID(), rune.Amount())
		}
	}
	inv.RefreshItems()
	nexusSessions.Delete(p)
	p.CloseInterruptibleInterfaces()
	saveNexusState(p, nexusState{slots: session.slots, left: session.left})
	p.SendMessage("You configure the nexus.")
}

// nexusWidgetDrag handles slot dragging
// (Nexus.Construction.js:312-340).
func (s *shared) nexusWidgetDrag(ev *plugins.WidgetActionEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	drag, ok := ev.Packet.(protocol.WidgetDrag)
	if !ok {
		return
	}
	raw, ok := nexusSessions.Load(ev.Player)
	if !ok {
		return
	}
	session := raw.(*nexusSession)
	// The drag moves a slot within the temp slots; the
	// packet carries the source and target slots.
	from, to := drag.SourceSlot, drag.TargetSlot
	if from < 0 || from >= len(session.slots) || to < 0 || to >= len(session.slots) {
		return
	}
	ev.Handled = true
	id := session.slots[from]
	session.slots = append(session.slots[:from], session.slots[from+1:]...)
	session.slots = append(session.slots[:to], append([]int{id}, session.slots[to:]...)...)
	s.nexusSendState(ev.Player, session.slots, session.left)
}

// nexusRemovalWarning answers the room-removal warning for a
// nexus (Nexus.Construction.js REMOVAL_WARNING /
// ROOM_REMOVAL_WARNING): removing a room holding a nexus
// removes the nexus and all of its directed destinations.
func (s *shared) nexusRemovalWarning(payload any) {
	ev, ok := payload.(*RoomRemovingEvent)
	if !ok || ev == nil || ev.Room == nil {
		return
	}
	for _, key := range ev.Room.FurnitureMap() {
		if _, isNexus := nexusTiers[key]; isNexus {
			ev.Warning = "Removing this room will remove the nexus and all of its directed destinations."
			return
		}
	}
}

// registerNexus wires the portal nexus
// (Nexus.Construction.js attachNexus:342-389).
func (s *shared) registerNexus(api *plugins.Api) {
	api.PersistAttribute("construction:nexus", map[string]any{"slots": []any{}, "left": 0})
	api.PersistAttribute("construction:nexus-scry", "")
	// All three tiers share the cache name "Portal Nexus"
	// (rev-242 cache; the "Marble/Gilded/Crystalline
	// portal nexus" names the registration used to list do
	// not exist in the cache, and the name lookup is
	// exact — Bug 8, Phase 60).
	api.OnObjectInteractionNamed("Portal Nexus", map[string]plugins.ObjectInteractionHandler{
		"Teleport":      func(ev *plugins.ObjectInteractionEvent) bool { return s.nexusLeftClick(ev) },
		"Configuration": func(ev *plugins.ObjectInteractionEvent) bool { return s.nexusConfigure(ev) },
	})
	api.OnInterfaceActionClick(func(ev *plugins.InterfaceActionClickEvent) {
		s.nexusInterfaceClick(ev)
	})
	api.OnCustomEvent("player:widget-action", func(payload any) {
		if ev, ok := payload.(*plugins.WidgetActionEvent); ok {
			s.nexusWidgetDrag(ev)
		}
	})
	api.OnCustomEvent("construction:room-removing", func(payload any) {
		s.nexusRemovalWarning(payload)
	})
}
