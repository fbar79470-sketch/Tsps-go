package runecrafting

// Pouches (Pouches.Runecrafting.js, 471 lines): the essence
// pouches — fill, check, empty, decay and repair, the
// abyssal needle stitch, the bank Fill op, and the death
// container. Pouch state is one attribute,
// "runecrafting:pouches", a map from pouch key to
// {amount, type, decay}.

import (
	"encoding/json"
	"regexp"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// pouchesAttribute is POUCHES_ATTRIBUTE
// (Pouches.Runecrafting.js:34).
const pouchesAttribute = "runecrafting:pouches"

// pouchState is one pouch's stored state: how much essence
// it holds, of which kind, and how far it has decayed.
type pouchState struct {
	Amount int `json:"amount"`
	Type   int `json:"type"`
	Decay  int `json:"decay"`
}

// pouchEssence is one row of ESSENCES
// (Pouches.Runecrafting.js:36-41).
type pouchEssence struct {
	Type int
	Item int
	Name string
}

// pouchEssences is the ESSENCES table, resolved from the
// loaded tables.
func (s *shared) pouchEssences() []pouchEssence {
	t := s.tablesOrNil()
	if t == nil {
		return nil
	}
	return []pouchEssence{
		{Type: 1, Item: t.RuneEssence, Name: "rune essence"},
		{Type: 2, Item: t.PureEssence, Name: "pure essence"},
		{Type: 3, Item: t.DaeyaltEssence, Name: "daeyalt essence"},
		{Type: 4, Item: t.GuardianEssence, Name: "guardian essence"},
	}
}

// essenceOfType is essenceOfType
// (Pouches.Runecrafting.js:106-108).
func (s *shared) essenceOfType(typ int) *pouchEssence {
	for _, e := range s.pouchEssences() {
		if e.Type == typ {
			essence := e
			return &essence
		}
	}
	return nil
}

// pouchFor is pouchFor (Pouches.Runecrafting.js:102-104):
// the pouch row for an intact or degraded pouch item.
func (s *shared) pouchFor(itemID int) *PouchDef {
	t := s.tablesOrNil()
	if t == nil {
		return nil
	}
	for i := range t.Pouches {
		pouch := &t.Pouches[i]
		if pouch.ItemID == itemID || (pouch.DegradedID > 0 && pouch.DegradedID == itemID) {
			return pouch
		}
	}
	return nil
}

// pouchStates is states (Pouches.Runecrafting.js:127-148):
// the player's pouch states, empty when unset. The
// attribute round-trips through JSON on save/load, so a
// loaded value arrives as map[string]any and is decoded
// back; the legacy array form has no Go saves to migrate.
func (s *shared) pouchStates(p *game.Player) map[string]pouchState {
	out := map[string]pouchState{}
	if p == nil {
		return out
	}
	raw := p.GetAttribute(pouchesAttribute)
	switch v := raw.(type) {
	case map[string]pouchState:
		for key, state := range v {
			out[key] = state
		}
	case map[string]any:
		for key, entry := range v {
			rawEntry, err := json.Marshal(entry)
			if err != nil {
				continue
			}
			var state pouchState
			if err := json.Unmarshal(rawEntry, &state); err != nil {
				continue
			}
			out[key] = state
		}
	}
	return out
}

// stateOf is stateOf (Pouches.Runecrafting.js:150-154).
func (s *shared) stateOf(p *game.Player, pouch *PouchDef) pouchState {
	if pouch == nil {
		return pouchState{}
	}
	states := s.pouchStates(p)
	if state, ok := states[pouch.Key]; ok {
		return state
	}
	return pouchState{}
}

// savePouch is save (Pouches.Runecrafting.js:156-163):
// an emptied pouch forgets its kind, and the varbits sync.
func (s *shared) savePouch(p *game.Player, pouch *PouchDef, state pouchState) {
	if pouch == nil || p == nil {
		return
	}
	if state.Amount <= 0 {
		state.Amount = 0
		state.Type = 0
	}
	states := s.pouchStates(p)
	states[pouch.Key] = state
	p.SetAttribute(pouchesAttribute, states)
	s.syncPouch(p, pouch, state)
}

// syncPouch is sync (Pouches.Runecrafting.js:165-171).
func (s *shared) syncPouch(p *game.Player, pouch *PouchDef, state pouchState) {
	if p == nil || pouch == nil {
		return
	}
	sendVarbit(p, pouch.Varbit, state.Amount)
	sendVarbit(p, pouch.TypeVarbit, state.Type)
	if pouch.DecayVarp >= 0 {
		sendVarp(p, pouch.DecayVarp, state.Decay)
	}
	if pouch.DecayVarbit >= 0 {
		decay := state.Decay
		if decay > 1023 {
			decay = 1023
		}
		sendVarbit(p, pouch.DecayVarbit, decay)
	}
}

// runecraftMaxLevel is runecraftLevel
// (Pouches.Runecrafting.js:111-113): the max Runecraft
// level, not the current.
func runecraftMaxLevel(p *game.Player) int {
	if p == nil {
		return 0
	}
	return p.Skills().MaxLevel(game.SkillRunecrafting)
}

// isDegradedPouch is isDegraded
// (Pouches.Runecrafting.js:115-118): the degraded pouch
// is carried and the intact one is not.
func (s *shared) isDegradedPouch(p *game.Player, pouch *PouchDef) bool {
	if pouch == nil || pouch.DegradedID <= 0 || p == nil {
		return false
	}
	inv := p.Inventory()
	return inv.Contains(pouch.DegradedID) && !inv.Contains(pouch.ItemID)
}

// intactCapacity is intactCapacity
// (Pouches.Runecrafting.js:120-124).
func intactCapacity(p *game.Player, pouch *PouchDef) int {
	if pouch == nil {
		return 0
	}
	if len(pouch.CapacityByLevel) == 0 {
		return pouch.Capacity
	}
	level := runecraftMaxLevel(p)
	for _, bracket := range pouch.CapacityByLevel {
		if level >= bracket[0] {
			return bracket[1]
		}
	}
	return 0
}

// pouchCapacity is capacity
// (Pouches.Runecrafting.js:126-131): a degraded pouch
// holds less, never more than the intact pouch would at
// the player's level.
func (s *shared) pouchCapacity(p *game.Player, pouch *PouchDef) int {
	if s.isDegradedPouch(p, pouch) {
		decayed := pouch.DecayedCapacity
		if intact := intactCapacity(p, pouch); decayed > intact {
			return intact
		}
		return decayed
	}
	return intactCapacity(p, pouch)
}

// words is words (Pouches.Runecrafting.js:82-86): the
// count written out, as the live client does ("forty",
// "twenty-seven").
func words(count int) string {
	numbers := []string{
		"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten",
		"eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen",
	}
	tens := []string{"", "", "twenty", "thirty", "forty"}
	if count < 20 {
		return numbers[count]
	}
	ten := tens[count/10]
	if count%10 == 0 {
		return ten
	}
	return ten + "-" + numbers[count%10]
}

// essenceToFill is essenceToFill
// (Pouches.Runecrafting.js:185-191): the locked kind when
// the pouch holds essence, else the first essence the
// player carries.
func (s *shared) essenceToFill(p *game.Player, state pouchState) *pouchEssence {
	inv := p.Inventory()
	if state.Type != 0 {
		kind := s.essenceOfType(state.Type)
		if kind != nil && inv.GetAmount(kind.Item) > 0 {
			return kind
		}
		return nil
	}
	for _, essence := range s.pouchEssences() {
		if inv.GetAmount(essence.Item) > 0 {
			kind := essence
			return &kind
		}
	}
	return nil
}

// hasAnyEssence is hasAnyEssence
// (Pouches.Runecrafting.js:193-195).
func (s *shared) hasAnyEssence(p *game.Player) bool {
	inv := p.Inventory()
	for _, essence := range s.pouchEssences() {
		if inv.GetAmount(essence.Item) > 0 {
			return true
		}
	}
	return false
}

// fillPouch is fill (Pouches.Runecrafting.js:197-228): a
// full pouch's Fill empties it; a kind-locked pouch takes
// only its kind; the moved essence decays the pouch.
func (s *shared) fillPouch(ev *plugins.PluginItemActionEvent) bool {
	pouch := s.pouchFor(ev.ItemID)
	if pouch == nil {
		return false
	}
	p := ev.Player
	if runecraftMaxLevel(p) < pouch.Level {
		p.SendMessage("You need a Runecrafting level of at least " + strconv.Itoa(pouch.Level) + " to use this.")
		return true
	}
	state := s.stateOf(p, pouch)
	room := s.pouchCapacity(p, pouch) - state.Amount
	kind := s.essenceToFill(p, state)
	if state.Amount > 0 && (room <= 0 || !s.hasAnyEssence(p)) {
		return s.emptyPouch(ev)
	}
	if kind == nil {
		if state.Type != 0 && s.hasAnyEssence(p) {
			held := s.essenceOfType(state.Type)
			name := "essence"
			if held != nil {
				name = held.Name
			}
			p.SendMessage("The pouch contains " + name + ", so you can fill it only with more " + name + ".")
		} else {
			p.SendMessage("You do not have any essence to fill your pouch with.")
		}
		return true
	}
	inv := p.Inventory()
	moved := room
	if amount := inv.GetAmount(kind.Item); amount < moved {
		moved = amount
	}
	inv.DeleteNumber(kind.Item, moved)
	inv.RefreshItems()
	state.Amount += moved
	state.Type = kind.Type
	s.decayPouch(p, pouch, &state, moved)
	s.savePouch(p, pouch, state)
	s.emitEvent("runecrafting:pouch-filled", &pouchFilledEvent{Player: p, ItemID: ev.ItemID, Amount: moved})
	return true
}

// pouchFilledEvent is the "runecrafting:pouch-filled"
// payload (Pouches.Runecrafting.js:226).
type pouchFilledEvent struct {
	Player *game.Player
	ItemID int
	Amount int
}

// checkPouch is check (Pouches.Runecrafting.js:250-262).
func (s *shared) checkPouch(ev *plugins.PluginItemActionEvent) bool {
	pouch := s.pouchFor(ev.ItemID)
	if pouch == nil {
		return false
	}
	p := ev.Player
	state := s.stateOf(p, pouch)
	if state.Amount <= 0 {
		p.SendMessage("There is no essence in this pouch.")
		return true
	}
	kind := s.essenceOfType(state.Type)
	name := "essence"
	if kind != nil {
		name = kind.Name
	}
	if state.Amount == 1 {
		p.SendMessage("There is one " + name + " in this pouch.")
	} else {
		p.SendMessage("There are " + words(state.Amount) + " " + name + "s in this pouch.")
	}
	return true
}

// emptyPouch is empty (Pouches.Runecrafting.js:264-287):
// as much as the free slots take, with the full-inventory
// sound and message box when there is no room at all.
func (s *shared) emptyPouch(ev *plugins.PluginItemActionEvent) bool {
	pouch := s.pouchFor(ev.ItemID)
	if pouch == nil {
		return false
	}
	p := ev.Player
	state := s.stateOf(p, pouch)
	if state.Amount <= 0 {
		p.SendMessage("There is no essence in this pouch.")
		return true
	}
	inv := p.Inventory()
	space := inv.GetFreeSlots()
	if space <= 0 {
		essence := "essence"
		if pouch.NamesEssence {
			if kind := s.essenceOfType(state.Type); kind != nil {
				essence = kind.Name
			}
		}
		game.SendSoundEffect(p, inventoryFullSound, 1, 0, 1)
		mesbox(p, "Your inventory is too full to hold any more "+essence+".")
		return true
	}
	moved := space
	if state.Amount < moved {
		moved = state.Amount
	}
	kind := s.essenceOfType(state.Type)
	if kind == nil {
		return true
	}
	inv.Adds(kind.Item, moved)
	state.Amount -= moved
	s.savePouch(p, pouch, state)
	return true
}

// fillFromBank is fillFromBank
// (Pouches.Runecrafting.js:230-247): the bank side's Fill
// op (cache param-595 action 9). The bank side skips the
// free-world item check the inventory's Fill has — the
// pouches are members items, refused with FreeToPlay's own
// line.
func (s *shared) fillFromBank(payload any) {
	ev, ok := payload.(*game.BankInventoryOpEvent)
	if !ok || ev == nil || ev.Player == nil || ev.Handled || ev.Op != bankFillOp {
		return
	}
	p := ev.Player
	if !game.BankIsOpen(p) {
		return
	}
	items := p.Inventory().Items()
	if ev.Slot < 0 || ev.Slot >= len(items) || items[ev.Slot].ID() != ev.Item.ID() {
		return
	}
	if s.pouchFor(ev.Item.ID()) == nil {
		return
	}
	if !s.members {
		ev.Handled = true
		p.SendMessage(membersOnlyMessage)
		return
	}
	ev.Handled = s.fillPouch(&plugins.PluginItemActionEvent{Player: p, ItemID: ev.Item.ID(), Slot: ev.Slot})
}

// ------------------------------------------------------------------
// Decay and repair
// ------------------------------------------------------------------

// wearsRedwoodLantern is wearsRedwoodLantern
// (Pouches.Runecrafting.js:290-294): a worn Redwood-lit
// abyssal lantern prevents pouch degradation, including
// outside the Rift.
func (s *shared) wearsRedwoodLantern(p *game.Player) bool {
	t := s.tablesOrNil()
	if t == nil || p == nil {
		return false
	}
	return p.Equipment().ItemAt(game.ShieldSlot).ID() == t.AbyssalLanternRedwood
}

// decayPouch is decay (Pouches.Runecrafting.js:298-316):
// pouches decay with stored essence; a worn Runecraft
// cape or Redwood lantern stops it. A decayed pouch swaps
// to its degraded form, capped at the degraded capacity,
// and the excess comes back only when all of it fits.
func (s *shared) decayPouch(p *game.Player, pouch *PouchDef, state *pouchState, stored int) {
	if pouch == nil || pouch.DegradedID <= 0 || stored <= 0 || state == nil {
		return
	}
	if s.wearsRunecraftCape(p) || s.wearsRedwoodLantern(p) || s.isDegradedPouch(p, pouch) {
		return
	}
	state.Decay += stored
	if state.Decay < pouch.DecaysAfter {
		return
	}
	inv := p.Inventory()
	inv.DeleteNumber(pouch.ItemID, 1)
	inv.Adds(pouch.DegradedID, 1)
	excess := state.Amount - pouch.DecayedCapacity
	if excess < 0 {
		excess = 0
	}
	state.Amount -= excess
	if excess > 0 && inv.GetFreeSlots() >= excess {
		if kind := s.essenceOfType(state.Type); kind != nil {
			inv.Adds(kind.Item, excess)
		}
	}
	inv.RefreshItems()
	p.SendMessage("Your pouch has decayed through use.")
}

// repairPouchesRequest is the "runecrafting:repair-pouches"
// payload (Pouches.Runecrafting.js:318-336).
type repairPouchesRequest struct {
	Player   *game.Player
	Repaired int
}

// repairPouches is repairPouches
// (Pouches.Runecrafting.js:318-336): every decayed pouch
// the player carries is whole again, and its decay resets.
func (s *shared) repairPouches(payload any) {
	req, ok := payload.(*repairPouchesRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	p := req.Player
	t := s.tablesOrNil()
	if t == nil {
		return
	}
	inv := p.Inventory()
	repaired := 0
	for i := range t.Pouches {
		pouch := &t.Pouches[i]
		if pouch.DegradedID <= 0 {
			continue
		}
		state := s.stateOf(p, pouch)
		decayed := inv.GetAmount(pouch.DegradedID)
		if decayed > 0 {
			inv.DeleteNumber(pouch.DegradedID, decayed)
			inv.Adds(pouch.ItemID, decayed)
			repaired += decayed
		}
		if decayed > 0 || state.Decay != 0 {
			state.Decay = 0
			s.savePouch(p, pouch, state)
		}
	}
	if repaired > 0 {
		inv.RefreshItems()
	}
	req.Repaired = repaired
}

// hasDecayedPouch is hasDecayed
// (Pouches.Runecrafting.js:352-355).
func (s *shared) hasDecayedPouch(p *game.Player) bool {
	t := s.tablesOrNil()
	if t == nil || p == nil {
		return false
	}
	inv := p.Inventory()
	for _, pouch := range t.Pouches {
		if pouch.DegradedID > 0 && inv.Contains(pouch.DegradedID) {
			return true
		}
	}
	return false
}

// darkMageRepairs is darkMageRepairs
// (Pouches.Runecrafting.js:357-363): the Dark Mage's
// Repairs option plays his transcript's right-click
// repair variant.
func (s *shared) darkMageRepairs(ev *plugins.NpcInteractionEvent) bool {
	if ev == nil || ev.Player == nil || ev.NpcID != darkMageNPC {
		return false
	}
	req := &game.StartNamedRequest{
		Player:         ev.Player,
		NPC:            ev.NPC,
		NPCID:          ev.NpcID,
		HasNPCID:       ev.NpcID != 0 || ev.NPC != nil,
		DefinitionName: ev.DefinitionName,
		DefinitionID:   ev.NpcID,
		Variant:        darkMageRepairVariant,
		HasVariant:     true,
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
	return req.Handled
}

// darkMageCondition is darkMageCondition
// (Pouches.Runecrafting.js:365-370): the repair
// transcript's condition steps — whether the player
// carries a decayed pouch. A nil answer falls through to
// the next hook (the runtime then defaults to the first
// branch).
func (s *shared) darkMageCondition(ev *plugins.NpcDialogueConditionEvent) *bool {
	if ev == nil || ev.NpcID != darkMageNPC {
		return nil
	}
	var answer bool
	switch ev.StepID {
	case darkMageHasDecayedStep:
		answer = s.hasDecayedPouch(ev.Player)
	case darkMageNoneDecayedStep:
		answer = !s.hasDecayedPouch(ev.Player)
	default:
		return nil
	}
	return &answer
}

// darkMageAction is darkMageAction
// (Pouches.Runecrafting.js:372-374): the repair happens on
// the transcript's action step.
func (s *shared) darkMageAction(payload any) {
	ev, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || ev == nil || ev.StepID != darkMageRepairStep {
		return
	}
	if ev.DefinitionID != darkMageNPC && ev.NPCID != darkMageNPC {
		return
	}
	s.repairPouches(&repairPouchesRequest{Player: ev.Player})
}

// darkMageRepairLine matches the Dark Mage's repair line
// (Pouches.Runecrafting.js:344).
var darkMageRepairLine = regexp.MustCompile(`^Fine\. A simple transfiguration spell`)

// darkMageLine is darkMageLine
// (Pouches.Runecrafting.js:376-378): the transcript's
// "Fine. A simple transfiguration spell..." line updates
// the inventory — the repair happens there too.
func (s *shared) darkMageLine(payload any) {
	ev, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || ev == nil || !darkMageRepairLine.MatchString(ev.Text) {
		return
	}
	if ev.DefinitionID != darkMageNPC && ev.NPCID != darkMageNPC {
		return
	}
	s.repairPouches(&repairPouchesRequest{Player: ev.Player})
}

// removeGuardianEssence is removeGuardianEssence
// (Pouches.Runecrafting.js:381-387): guardian essence
// can't leave the minigame.
func (s *shared) removeGuardianEssence(payload any) {
	req, ok := payload.(*removeGuardianEssenceRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	p := req.Player
	t := s.tablesOrNil()
	if t == nil {
		return
	}
	for i := range t.Pouches {
		pouch := &t.Pouches[i]
		state := s.stateOf(p, pouch)
		if state.Type != guardianEssenceType {
			continue
		}
		state.Amount = 0
		s.savePouch(p, pouch, state)
	}
}

// removeGuardianEssenceRequest is the
// "runecrafting:remove-guardian-essence" payload.
type removeGuardianEssenceRequest struct {
	Player *game.Player
}

// ------------------------------------------------------------------
// The abyssal needle
// ------------------------------------------------------------------

// stitch is stitch (Pouches.Runecrafting.js:402-429): the
// abyssal needle on a pouch, with all four pouches
// undecayed in the inventory, stitches them into a
// colossal pouch — 56 Crafting and 25 Runecraft to even
// attempt, 1,000 Crafting XP.
func (s *shared) stitch(ev *plugins.PluginItemOnItemEvent) bool {
	if ev == nil || ev.Player == nil {
		return false
	}
	t := s.tablesOrNil()
	if t == nil {
		return false
	}
	p := ev.Player
	inv := p.Inventory()
	pouches := []*PouchDef{}
	for _, key := range stitchPouchKeys {
		found := false
		for i := range t.Pouches {
			if t.Pouches[i].Key == key {
				pouches = append(pouches, &t.Pouches[i])
				found = true
			}
		}
		if !found {
			return false
		}
	}
	for _, pouch := range pouches {
		if !inv.Contains(pouch.ItemID) {
			return false
		}
	}
	if p.Skills().MaxLevel(game.SkillCrafting) < stitchCraftingLevel || runecraftMaxLevel(p) < stitchRunecraftLevel {
		p.SendMessage("You need level 56 Crafting to even attempt stitching these together.")
		return true
	}
	for _, pouch := range pouches {
		if s.stateOf(p, pouch).Amount > 0 {
			p.SendMessage("You should empty your pouches before stitching them together.")
			return true
		}
	}
	for _, pouch := range pouches {
		inv.DeleteNumber(pouch.ItemID, 1)
	}
	var colossal *PouchDef
	for i := range t.Pouches {
		if t.Pouches[i].Key == "colossal" {
			colossal = &t.Pouches[i]
		}
	}
	if colossal == nil {
		return true
	}
	inv.Adds(colossal.ItemID, 1)
	inv.RefreshItems()
	p.Skills().AddExperiences(game.SkillCrafting, stitchCraftingXP)
	p.SendMessage("You attempt to stitch together all of the pouches.")
	p.SendMessage("Your colossal pouch can hold " + strconv.Itoa(intactCapacity(p, colossal)) + " essence.")
	return true
}

// ------------------------------------------------------------------
// Death and login
// ------------------------------------------------------------------

// pouchDeathContainers answers "storage:death-containers"
// (Pouches.Runecrafting.js:431-465): a death that empties
// the pouches takes the essence out of each carried pouch.
// No Go death system emits this query yet; the handler is
// registered so the shape is in place when one does
// (farming's herb sack and seed box answer the same query).
func (s *shared) pouchDeathContainers(payload any) {
	req, ok := payload.(*game.DeathContainersRequest)
	if !ok || req == nil {
		return
	}
	req.Containers = append(req.Containers, game.DeathContainer{
		Holds: func(item game.Item) bool {
			return s.pouchFor(item.ID()) != nil
		},
		Empty: func(p *game.Player, item game.Item) []game.Item {
			pouch := s.pouchFor(item.ID())
			if pouch == nil {
				return nil
			}
			state := s.stateOf(p, pouch)
			kind := s.essenceOfType(state.Type)
			if kind == nil || state.Amount <= 0 {
				return nil
			}
			contents := []game.Item{game.NewItem(kind.Item, state.Amount)}
			state.Amount = 0
			s.savePouch(p, pouch, state)
			return contents
		},
		Varbit: "emptyondeath_essencepouch",
	})
}

// onPouchesLogin syncs the pouch varbits on login
// (Pouches.Runecrafting.js:432-434).
func (s *shared) onPouchesLogin(ev *plugins.PlayerLoginEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	p := ev.Player
	t := s.tablesOrNil()
	if t == nil {
		return
	}
	for i := range t.Pouches {
		pouch := &t.Pouches[i]
		s.syncPouch(p, pouch, s.stateOf(p, pouch))
	}
}

// registerPouches wires the pouch hooks
// (Pouches.Runecrafting.js:466-483).
func (s *shared) registerPouches() {
	if s.api == nil {
		return
	}
	api := s.api
	api.OnPlayerLogin(s.onPouchesLogin)
	api.OnCustomEvent("bank:inventory-op", s.fillFromBank)
	api.OnCustomEvent("runecrafting:repair-pouches", s.repairPouches)
	api.OnCustomEvent("runecrafting:remove-guardian-essence", s.removeGuardianEssence)
	api.OnCustomEvent("storage:death-containers", s.pouchDeathContainers)
	api.OnNpcDialogueCondition(s.darkMageCondition)
	api.OnCustomEvent("npc-dialogue:action", s.darkMageAction)
	api.OnCustomEvent("npc-dialogue:line", s.darkMageLine)
	api.OnNpcInteraction("Dark Mage", map[string]plugins.NpcInteractionHandler{
		"Repairs": s.darkMageRepairs,
	})
	for _, name := range []string{
		"Small pouch", "Medium pouch", "Large pouch", "Giant pouch", "Colossal pouch",
	} {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Fill":  s.fillPouch,
			"Check": s.checkPouch,
			"Empty": s.emptyPouch,
		}, nil)
	}
	for _, name := range []string{
		"Small pouch", "Medium pouch", "Large pouch", "Giant pouch",
	} {
		api.OnItemOnItemNamed("Abyssal needle", name, s.stitch, nil)
	}
}
