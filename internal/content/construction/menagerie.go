package construction

import (
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The menagerie — pets in the house
// (Menagerie.Construction.js, 246 lines).
//
// Using a pet on menagerie furniture stores it; the pet
// house's View opens interface 211, whose list shows slot i
// of enum 985 when bit i of varps 864 / 1416 / 4718 is set,
// and a click takes the pet back. Toggle sets varbit 2013
// (poh_menagerie_closed); stored pets roam the menagerie
// rooms while it is 0 and the house isn't in building mode
// (Menagerie.Construction.js:1-17).
//
// GAPS:
//   - The pet system is unported: "pets:definitions" is an
//     emit-only map[string]any payload, and with no answerer
//     no pet is known, so storing fails closed. Where the pet
//     system would act (definitions, held checks), the code
//     reads the answer off the same map and degrades to
//     nothing when it stays empty.
//   - Roaming spawns need menagerie-room furniture tiles
//     (Slice B's instance mapping): refreshPets computes the
//     wanted set and tracks it, but spawns nothing until that
//     seam lands.
//   - The bank-pin guard ("bank-pin:guard") is an emit-only
//     map[string]any payload; with no answerer the pin is
//     treated as unlocked.

// menagerie attribute keys
// (Menagerie.Construction.js:19-21).
const (
	menagerieStoredAttr = "construction:menagerie"
	menagerieClosedAttr = "construction:menagerie-closed"
	menagerieFormsAttr  = "construction:menagerie-forms"
)

// menagerieInterface components
// (Menagerie.Construction.js:10-12): the list is component 7,
// the roam toggle component 9.
const (
	menagerieListComp       = 7
	menagerieRoamToggleComp = 9
)

// menageriePetEnum is the pet enum
// (Menagerie.Construction.js:12, PET_ENUM = 985).
const menageriePetEnum = 985

// menagerieMultiformParam is the item param holding a pet's
// multiform enum (Menagerie.Construction.js:22,
// MULTIFORM_ENUM_PARAM = 446).
const menagerieMultiformParam = 446

// menagerieRooms are the menagerie room keys
// (Menagerie.Construction.js:23).
var menagerieRooms = map[string]bool{
	"MENAGERIE_INDOORS":  true,
	"MENAGERIE_OUTDOORS": true,
}

// menagerieRoamRadius is the roaming wander radius
// (Menagerie.Construction.js:25, ROAM_RADIUS = 3).
const menagerieRoamRadius = 3

// menagerieMaxRoaming caps the roaming pets
// (Menagerie.Construction.js:26, MAX_ROAMING = 20).
const menagerieMaxRoaming = 20

// menageriePetDef is one pet definition as answered by the
// pet system through "pets:definitions".
type menageriePetDef struct {
	itemID       int
	petID        int
	houseNPCID   int
	familyItemID int
}

// menageriePet is one enum slot's pet: its item, its house
// NPC, its multiform variants, and the form varbit.
type menageriePet struct {
	itemID     int
	npcID      int
	forms      map[int]menageriePetDef // variant item id -> def
	enumID     int
	formVarbit int
}

var (
	menagerieMu   sync.Mutex
	menageriePets map[int]*menageriePet // slot -> pet
	menagerieRoam = map[*House]map[*game.NPC]int{}
)

// menagerieDefinitions asks the pet system for its
// definitions (Menagerie.Construction.js pets:36-51). The
// request is an emit-only map[string]any payload; an
// unanswered request yields no pets and storing fails closed.
func menagerieDefinitions() map[int]*menageriePet {
	menagerieMu.Lock()
	if menageriePets != nil {
		menagerieMu.Unlock()
		return menageriePets
	}
	menagerieMu.Unlock()
	request := map[string]any{"pets": []any{}}
	if plugin != nil && plugin.emit != nil {
		plugin.emit("pets:definitions", request)
	}
	defs := menagerieParseDefinitions(request)
	slots := menagerieSlotsFromEnum(defs)
	menagerieMu.Lock()
	menageriePets = slots
	menagerieMu.Unlock()
	return slots
}

// menagerieParseDefinitions reads the answered "pets" list off
// the request map.
func menagerieParseDefinitions(request map[string]any) []menageriePetDef {
	raw, _ := request["pets"].([]any)
	var out []menageriePetDef
	for _, entry := range raw {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		def := menageriePetDef{
			itemID:       numInt(m["itemId"]),
			petID:        numInt(m["petId"]),
			houseNPCID:   numInt(m["houseNpcId"]),
			familyItemID: numInt(m["familyItemId"]),
		}
		if def.houseNPCID == 0 {
			def.houseNPCID = def.petID
		}
		out = append(out, def)
	}
	return out
}

// menagerieSlotsFromEnum builds the slot table from cache enum
// 985 and the pet definitions
// (Menagerie.Construction.js:36-51).
func menagerieSlotsFromEnum(defs []menageriePetDef) map[int]*menageriePet {
	slots := map[int]*menageriePet{}
	t := c2Tables()
	if t == nil || t.defs == nil {
		return slots
	}
	enum, err := t.defs.GetEnumValues(menageriePetEnum)
	if err != nil {
		return slots
	}
	npcByItem := map[int]int{}
	for _, def := range defs {
		npcByItem[def.itemID] = def.houseNPCID
	}
	for slot, raw := range enum {
		itemID := numInt(raw)
		pet := &menageriePet{itemID: itemID, npcID: -1, forms: map[int]menageriePetDef{}, enumID: -1, formVarbit: -1}
		if npc, ok := npcByItem[itemID]; ok {
			pet.npcID = npc
		}
		for _, def := range defs {
			if def.familyItemID == itemID {
				pet.forms[def.itemID] = def
			}
		}
		if item := t.defs.GetItem(itemID); item != nil && item.Params != nil {
			if enumID, ok := item.Params[menagerieMultiformParam]; ok {
				pet.enumID = numInt(enumID)
				pet.formVarbit = varbitForMenagerieEnum(pet.enumID)
			}
		}
		slots[slot] = pet
	}
	return slots
}

// menagerieSlotOf returns the enum slot for an item id, or -1
// (Menagerie.Construction.js slotOf:53-55).
func menagerieSlotOf(itemID int) int {
	for slot, pet := range menagerieDefinitions() {
		if pet.itemID == itemID {
			return slot
		}
		if _, ok := pet.forms[itemID]; ok {
			return slot
		}
	}
	return -1
}

// menagerieStored reads a player's stored pet slots
// (Menagerie.Construction.js stored:57-59). The attribute is
// a []any of numbers (the persist layer decodes loaded saves
// as float64).
func menagerieStored(p *game.Player) map[int]bool {
	out := map[int]bool{}
	if p == nil {
		return out
	}
	raw, _ := p.GetAttribute(menagerieStoredAttr).([]any)
	for _, v := range raw {
		out[numInt(v)] = true
	}
	return out
}

// menagerieSetStored writes a player's stored pet slots.
func menagerieSetStored(p *game.Player, slots map[int]bool) {
	list := []any{}
	for slot := range slots {
		list = append(list, slot)
	}
	p.SetAttribute(menagerieStoredAttr, list)
}

// menagerieStoredPet returns the stored form of a slot's pet
// (Menagerie.Construction.js storedPet:61-64).
func menagerieStoredPet(p *game.Player, slot int) *menageriePet {
	pets := menagerieDefinitions()
	base, ok := pets[slot]
	if !ok {
		return nil
	}
	if base.forms == nil || len(base.forms) == 0 {
		return base
	}
	forms, _ := p.GetAttribute(menagerieFormsAttr).(map[string]any)
	if forms == nil {
		return base
	}
	formItem := numInt(forms[itoa(slot)])
	if def, ok := base.forms[formItem]; ok {
		return &menageriePet{itemID: def.itemID, npcID: def.houseNPCID, forms: base.forms, enumID: base.enumID, formVarbit: base.formVarbit}
	}
	return base
}

// sendMenagerieStored syncs the stored varps/varbits (and the
// interface flags when the menagerie interface is open)
// (Menagerie.Construction.js sendStored:66-84).
func sendMenagerieStored(p *game.Player) {
	ids := c2ids()
	if ids == nil {
		return
	}
	slots := menagerieStored(p)
	for i, varp := range ids.menagerieVarps {
		if varp < 0 {
			continue
		}
		first := []int{0, 32, 63}[i]
		value := 0
		for bit := 0; bit < 32; bit++ {
			if slots[first+bit] {
				value |= 1 << bit
			}
		}
		sendC2Varp(p, varp, value)
	}
	closed, _ := p.GetAttribute(menagerieClosedAttr).(bool)
	closedValue := 0
	if closed {
		closedValue = 1
	}
	sendC2Varbit(p, ids.menagerieClosedVarbit, closedValue)
	for slot, pet := range menagerieDefinitions() {
		if len(pet.forms) == 0 || pet.enumID < 0 || pet.formVarbit < 0 {
			continue
		}
		stored := menagerieStoredPet(p, slot)
		if stored == nil {
			continue
		}
		form := menagerieFormIndex(pet.enumID, stored.itemID)
		sendC2Varbit(p, pet.formVarbit, form)
	}
}

// menagerieFormIndex finds an item's index in a multiform
// enum (Menagerie.Construction.js sendStored:78-81).
func menagerieFormIndex(enumID, itemID int) int {
	t := c2Tables()
	if t == nil || t.defs == nil {
		return 0
	}
	enum, err := t.defs.GetEnumValues(enumID)
	if err != nil {
		return 0
	}
	for index, raw := range enum {
		if numInt(raw) == itemID {
			return index
		}
	}
	return 0
}

// menagerieFurnitureInRoom reports whether the clicked object
// is menagerie furniture in a menagerie room
// (Menagerie.Construction.js inMenagerie:86-91). The room is
// read off the save grid (the furniture's cell), since the
// instance has no room lookup yet.
func menagerieFurnitureInRoom(ev *plugins.ItemOnObjectEvent) (*House, bool) {
	h := houseFor(ev.Player)
	if h == nil {
		return nil, false
	}
	key := buildableKeyForObjectID(ev.ObjectID)
	if key == "" {
		return nil, false
	}
	if !menagerieFurnitureKey(key) {
		return nil, false
	}
	for _, cell := range furnitureCells(h.Save, key) {
		if menagerieRooms[cell.roomKey] {
			return h, true
		}
	}
	return nil, false
}

// menagerieFurnitureKey matches the menagerie furniture keys
// (Menagerie.Construction.js:24, MENAGERIE_FURNITURE =
// /HOUSE$|HABITAT$|SCRATCHING_POST$|ARENA$|FEEDER$|PET_LIST$/).
func menagerieFurnitureKey(key string) bool {
	for _, suffix := range []string{"HOUSE", "HABITAT", "SCRATCHING_POST", "ARENA", "FEEDER", "PET_LIST"} {
		if strings.HasSuffix(key, suffix) {
			return true
		}
	}
	return false
}

// viewMenagerie is Menagerie.view
// (Menagerie.Construction.js:93-98).
func viewMenagerie(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	key := buildableKeyForObjectID(ev.ObjectID)
	if !menagerieFurnitureKey(key) {
		return false
	}
	for _, cell := range furnitureCells(h.Save, key) {
		if !menagerieRooms[cell.roomKey] {
			continue
		}
		ids := c2ids()
		if ids == nil || ids.menagerieIface < 0 {
			return true
		}
		sendC2Interface(p, ids.menagerieIface)
		sendMenagerieStored(p)
		return true
	}
	return false
}

// storeMenageriePet is Menagerie.storePet
// (Menagerie.Construction.js:100-112): using a pet on
// menagerie furniture stores it.
func storeMenageriePet(ev *plugins.ItemOnObjectEvent) {
	slot := menagerieSlotOf(ev.ItemID)
	h, inMenagerie := menagerieFurnitureInRoom(ev)
	if slot < 0 || !inMenagerie {
		return
	}
	ev.Handled = true
	p := ev.Player
	if h.Owner != p {
		p.SendMessage("You can only keep pets in your own menagerie.")
		return
	}
	if h.BuildingMode {
		p.SendMessage("You can't spawn pets unless they're permitted to roam the house, which they can't do in building mode.")
		return
	}
	menagerieStoreNow(p, h, slot, ev)
}

// menagerieStoreNow is Menagerie.storeNow
// (Menagerie.Construction.js:126-144): the bank-pin guard,
// the duplicate check, and the store itself. The safety
// re-checks (player still, house unchanged) are folded into
// the direct call — the TS resume path has no Go form.
func menagerieStoreNow(p *game.Player, h *House, slot int, ev *plugins.ItemOnObjectEvent) {
	if menageriePinLocked(p) {
		return
	}
	inv := p.Inventory()
	if inv.ItemAt(ev.ItemSlot).ID() != ev.ItemID {
		return
	}
	slots := menagerieStored(p)
	if slots[slot] {
		p.SendMessage("You already have that pet in your menagerie.")
		return
	}
	inv.Delete(ev.ItemID, 1)
	inv.RefreshItems()
	forms, _ := p.GetAttribute(menagerieFormsAttr).(map[string]any)
	if forms == nil {
		forms = map[string]any{}
	}
	forms[itoa(slot)] = ev.ItemID
	p.SetAttribute(menagerieFormsAttr, forms)
	slots[slot] = true
	menagerieSetStored(p, slots)
	sendMenagerieStored(p)
	refreshPets(h)
}

// menageriePinLocked emits the bank-pin guard and reports
// whether the pin locked the action
// (Menagerie.Construction.js:137-139). The payload is an
// emit-only map[string]any; with no answerer the pin is
// unlocked.
func menageriePinLocked(p *game.Player) bool {
	if plugin == nil || plugin.emit == nil {
		return false
	}
	pin := map[string]any{"player": p, "feature": "poh-menagerie", "locked": false}
	plugin.emit("bank-pin:guard", pin)
	locked, _ := pin["locked"].(bool)
	return locked
}

// menagerieInterfaceClick is Menagerie.interfaceClick
// (Menagerie.Construction.js:146-177): the roam toggle and
// taking a pet back.
func menagerieInterfaceClick(ev *plugins.InterfaceActionClickEvent) {
	ids := c2ids()
	if ids == nil || !ev.HasGroupID || ev.GroupID != ids.menagerieIface {
		return
	}
	p := ev.Player
	h := houseFor(p)
	if h == nil || h.Owner != p {
		return
	}
	ev.Handled = true
	if !ev.HasChildID {
		return
	}
	if ev.ChildID == menagerieRoamToggleComp {
		op := ev.Action
		if ev.HasOpID {
			op = ev.OpID
		}
		if op != 1 {
			return
		}
		closed, _ := p.GetAttribute(menagerieClosedAttr).(bool)
		p.SetAttribute(menagerieClosedAttr, !closed)
		sendMenagerieStored(p)
		refreshPets(h)
		return
	}
	if ev.ChildID != menagerieListComp || !ev.HasSlot {
		return
	}
	slot := ev.Slot
	slots := menagerieStored(p)
	if !slots[slot] {
		return
	}
	op := ev.Action
	if ev.HasOpID {
		op = ev.OpID
	}
	if op == 10 {
		// Examine: no Go examine seam for content — the
		// click is claimed and does nothing.
		return
	}
	if op > 1 {
		return
	}
	menagerieWithdrawNow(p, h, slot)
}

// menagerieWithdrawNow is Menagerie.withdrawNow
// (Menagerie.Construction.js:188-206).
func menagerieWithdrawNow(p *game.Player, h *House, slot int) {
	slots := menagerieStored(p)
	if !slots[slot] {
		return
	}
	if menageriePinLocked(p) {
		return
	}
	stored := menagerieStoredPet(p, slot)
	if stored == nil {
		return
	}
	if p.Inventory().GetFreeSlots() == 0 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	delete(slots, slot)
	menagerieSetStored(p, slots)
	p.Inventory().Adds(stored.itemID, 1)
	p.Inventory().RefreshItems()
	forms, _ := p.GetAttribute(menagerieFormsAttr).(map[string]any)
	if forms != nil {
		delete(forms, itoa(slot))
		p.SetAttribute(menagerieFormsAttr, forms)
	}
	sendMenagerieStored(p)
	refreshPets(h)
}

// refreshPets is Menagerie.refreshPets
// (Menagerie.Construction.js:210-240): stored pets roam the
// menagerie rooms while the owner lets them. The wanted set
// is computed in full; the spawn itself waits for Slice B's
// furniture tiles (see the header), so this currently only
// tracks the wanted set and clears the roaming map when it
// empties.
func refreshPets(h *House) {
	if h == nil {
		return
	}
	owner := h.Owner
	menagerieMu.Lock()
	defer menagerieMu.Unlock()
	wanted := menagerieWantedSlots(h, owner)
	roaming := menagerieRoam[h]
	if roaming == nil {
		roaming = map[*game.NPC]int{}
		menagerieRoam[h] = roaming
	}
	if len(wanted) == 0 {
		for npc := range roaming {
			removeC2NPC(npc)
			delete(roaming, npc)
		}
		return
	}
	// Spawns wait for Slice B's furniture tiles (header).
	// The wanted set is kept for the spawn loop to consume.
	_ = wanted
}

// menagerieWantedSlots computes the roaming wanted set
// (Menagerie.Construction.js refreshPets:214-216).
func menagerieWantedSlots(h *House, owner *game.Player) []int {
	if owner == nil || h.BuildingMode {
		return nil
	}
	closed, _ := owner.GetAttribute(menagerieClosedAttr).(bool)
	if closed {
		return nil
	}
	slots := menagerieStored(owner)
	var out []int
	for slot := range slots {
		out = append(out, slot)
		if len(out) >= menagerieMaxRoaming {
			break
		}
	}
	return out
}

// heldInMenagerie is Menagerie.heldInMenagerie
// (Menagerie.Construction.js:243-247): a pet kept in the
// owner's menagerie is still theirs. The payload is an
// emit-only map[string]any.
func heldInMenagerie(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	itemID := numInt(m["itemId"])
	if p == nil || itemID <= 0 {
		return
	}
	if slot := menagerieSlotOf(itemID); slot >= 0 && menagerieStored(p)[slot] {
		m["held"] = true
	}
}

// registerMenagerie wires the menagerie
// (Menagerie.Construction.js attachMenagerie:249-262).
func (s *shared) registerMenagerie(api *plugins.Api) {
	api.PersistAttribute(menagerieStoredAttr, []any{})
	api.PersistAttribute(menagerieClosedAttr, false)
	api.PersistAttribute(menagerieFormsAttr, map[string]any{})
	for _, name := range []string{"Oak house", "Teak house", "Mahogany house", "Consecrated house", "Desecrated house", "Nature house"} {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{"View": viewMenagerie})
	}
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) { storeMenageriePet(ev) }, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnInterfaceActionClick(menagerieInterfaceClick)
	api.OnCustomEvent("pets:held-elsewhere", heldInMenagerie)
	// construction:in-menagerie (the Fremennik diary
	// pet-rock task asks): own house, not building mode,
	// standing in a menagerie room.
	api.OnCustomEvent("construction:in-menagerie", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := m["player"].(*game.Player)
		m["inMenagerie"] = s.inMenagerie(p)
	})
	// No pending store/withdraw contexts exist in Go (the
	// TS resume path has no form here), so there is nothing
	// for the logout/disconnect clearPending hooks to clear.
}

// inMenagerie reports whether the player stands in a
// menagerie room of their own house outside building mode.
func (s *shared) inMenagerie(p *game.Player) bool {
	house := houseFor(p)
	if house == nil || house.Owner != p || house.BuildingMode {
		return false
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return false
	}
	pos, ok := inst.getRoomPositionAt(p.Location())
	if !ok {
		return false
	}
	room := inst.getRoom(pos)
	return room != nil && menagerieRooms[room.Key()]
}
