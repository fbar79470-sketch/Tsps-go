package grandexchange

// Item sets (Sets.GrandExchange.js): the native itemsets
// interface (451) with its side inventory (430), packing a
// set's pieces into the set item and unpacking it back.
// Recipes come from cache enums 1033 (slot -> recipe enum)
// and 1034 (set item -> recipe enum); a recipe enum maps -1
// to the set item and 0..n to its pieces.

import (
	"sort"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	setsInterface     = 451 // itemsets
	setsSideInterface = 430 // itemsets_side
	// setsMainItems is itemsets:itemlist, the layer script
	// 822 fills with the set list.
	setsMainItems = (setsInterface << 16) | 2
	setsSideItems = setsSideInterface << 16
	recipeList    = 1033
	recipeByItem  = 1034
	// setsTarget is the clerk Talk-to choice ("Can you help
	// me with item sets?").
	setsTarget = "Item Sets"
	// Both lists take a click (op 1) and Examine (op 10).
	setsItemEvents = (1 << 1) | (1 << 10)
)

// enumValuesFn is the test seam over the cache enum read;
// nil reads through the installed definitions, failing
// closed when none are installed.
var enumValuesFn func(s *state, id int) (cache.ParamsMap, bool)

func (s *state) enumValues(id int) (cache.ParamsMap, bool) {
	if enumValuesFn != nil {
		return enumValuesFn(s, id)
	}
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	if defs == nil {
		return nil, false
	}
	values, err := defs.GetEnumValues(id)
	if err != nil {
		return nil, false
	}
	return values, true
}

// setRecipe is one recipe enum: the set item and its pieces
// in enum-key order.
type setRecipe struct {
	set    int
	pieces []int
}

// recipe reads one recipe enum (recipe): -1 is the set,
// keys >= 0 are the pieces. TS iterates the enum map in
// insertion (key) order; the Go map needs the keys sorted
// to keep the contents message and unpack order stable.
func (s *state) recipe(enumID int) (setRecipe, bool) {
	values, ok := s.enumValues(enumID)
	if !ok {
		return setRecipe{}, false
	}
	set, isInt := cache.ParamInt(values, -1)
	keys := make([]int, 0, len(values))
	for key := range values {
		if key >= 0 {
			keys = append(keys, key)
		}
	}
	sort.Ints(keys)
	pieces := make([]int, 0, len(keys))
	for _, key := range keys {
		id, _ := cache.ParamInt(values, key)
		pieces = append(pieces, id)
	}
	if !isInt || set < 0 || len(pieces) == 0 {
		return setRecipe{}, false
	}
	return setRecipe{set: set, pieces: pieces}, true
}

// allowedRecipe: a members set only exchanges on a members
// world (allowedRecipe).
func (s *state) allowedRecipe(value setRecipe) bool {
	return s.isMembersWorld() || !s.isMembersItem(value.set)
}

// openSets is openSets: item sets open over the exchange's
// own screens, closing them first.
func (s *state) openSets(p *game.Player) bool {
	if p == nil {
		return true
	}
	switch p.GetInterfaceId() {
	case setsInterface, geInterface, geCollect, geHistory:
		if sender := senderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
	}
	if p.Busy() {
		p.SendMessage("Finish what you are doing before opening item sets.")
		return true
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	p.Skills().StopSkillable()
	p.SetInterfaceId(setsInterface)
	if sender := senderOf(p); sender != nil {
		sender.SendSubInterface(mainModalUID, setsInterface, 0)
		sender.SendSubInterface(sideModalUID, setsSideInterface, 3)
		listSize := 0
		if values, ok := s.enumValues(recipeList); ok {
			listSize = len(values)
		}
		sender.SendInterfaceFlagsRange(setsMainItems, 0, listSize-1, setsItemEvents)
		sender.SendInterfaceFlagsRange(setsSideItems, 0, p.Inventory().Capacity()-1, setsItemEvents)
	}
	p.Inventory().RefreshItems()
	return true
}

// setsDialogueAction is dialogueAction: the clerk's Talk-to
// "Item Sets" choice closes the chat and opens item sets.
func (s *state) setsDialogueAction(payload any) {
	action, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || action == nil || action.Action != "open_interface" || action.Target != setsTarget {
		return
	}
	action.Handled = true
	// No current dialogue tells transcript playback to stop here.
	if dm := action.Player.GetDialogueManager(); dm != nil {
		dm.Reset()
	}
	if sender := senderOf(action.Player); sender != nil {
		sender.SendInterfaceRemoval()
	}
	s.openSets(action.Player)
}

func counts(ids []int) map[int]int {
	result := map[int]int{}
	for _, id := range ids {
		result[id]++
	}
	return result
}

// plainAmount is how many of id can go into an exchange:
// the unrestricted copies, the ones it would consume.
// Preset (and other untradeable or unbankable) copies keep
// their restrictions, so they never pack.
func plainAmount(inventory *game.Inventory, id int) int {
	total := 0
	for _, item := range inventory.Items() {
		if item.ID() == id && !restricted(item) {
			total += item.Amount()
		}
	}
	return total
}

func holds(inventory *game.Inventory, ids []int) bool {
	for _, id := range ids {
		if id < 0 {
			return false
		}
	}
	for id, amount := range counts(ids) {
		if plainAmount(inventory, id) < amount {
			return false
		}
	}
	return true
}

// takePlain takes amount of id from its unrestricted
// copies, leaving any restricted one alone.
func takePlain(inventory *game.Inventory, id, amount int) {
	left := amount
	for slot, item := range inventory.Items() {
		if left <= 0 {
			return
		}
		if item.ID() != id || restricted(item) {
			continue
		}
		taken := min(left, item.Amount())
		inventory.DeleteAtSlot(slot, taken, false)
		left -= taken
	}
}

// exchange checks the complete result on a copy, then
// commits once so a full inventory loses nothing.
func exchange(p *game.Player, inputs, outputs []int) bool {
	inventory := p.Inventory()
	if !holds(inventory, inputs) {
		return false
	}
	next := game.NewInventory(p)
	next.SetItems(inventory.Items())
	for id, amount := range counts(inputs) {
		takePlain(next, id, amount)
	}
	// TS iterates counts(outputs) in first-seen order.
	seen := map[int]bool{}
	for _, id := range outputs {
		if seen[id] {
			continue
		}
		seen[id] = true
		amount := counts(outputs)[id]
		if id < 0 {
			return false
		}
		item := game.NewItem(id, amount)
		if next.GetAddableAmount(item) < amount {
			p.SendMessage("Not enough space in your inventory.")
			return false
		}
		next.Add(item, false)
	}
	inventory.SetItems(next.Items())
	inventory.RefreshItems()
	return true
}

// clickOp is (event.opId ?? event.action).
func clickOp(event *plugins.InterfaceActionClickEvent) int {
	if event.HasOpID {
		return event.OpID
	}
	return event.Action
}

// pack is pack: a click on a set in the list packs its
// pieces (plain or noted) into the set.
func (s *state) pack(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	if p.GetInterfaceId() != setsInterface || !event.HasSlot || clickOp(event) != 1 {
		return false
	}
	list, ok := s.enumValues(recipeList)
	if !ok {
		return false
	}
	enumID, isInt := cache.ParamInt(list, event.Slot)
	if !isInt {
		return false
	}
	value, ok := s.recipe(enumID)
	if !ok || !s.allowedRecipe(value) || (event.HasItemID && event.ItemID != value.set) {
		return false
	}
	request := map[string]any{"player": p, "allow": true}
	s.emit("item-sets:can-pack", request)
	if allow, _ := request["allow"].(bool); !allow {
		return true
	}
	inventory := p.Inventory()
	if holds(inventory, value.pieces) {
		// Stackable components (god pages) produce a noted
		// set in OSRS.
		set := value.set
		allStackable := true
		for _, id := range value.pieces {
			if !isStackable(p, id) {
				allStackable = false
				break
			}
		}
		if allStackable {
			set = noteID(p, value.set)
		}
		exchange(p, value.pieces, []int{set})
	} else {
		noted := make([]int, len(value.pieces))
		for i, id := range value.pieces {
			noted[i] = noteID(p, id)
		}
		switch {
		case holds(inventory, noted):
			exchange(p, noted, []int{noteID(p, value.set)})
		case func() bool {
			for id, amount := range counts(value.pieces) {
				if inventory.GetAmount(id) < amount {
					return false
				}
			}
			return true
		}():
			p.SendMessage(presetText)
		default:
			names := make([]string, len(value.pieces))
			for i, id := range value.pieces {
				names[i] = itemName(p, id)
			}
			p.SendMessage("Contents: " + strings.Join(names, ", ") + ".")
		}
	}
	return true
}

// unpack is unpack: a click on a set in the side inventory
// unpacks it into its pieces (noted pieces from a note).
func (s *state) unpack(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	inventory := p.Inventory()
	if p.GetInterfaceId() != setsInterface || !event.HasSlot ||
		event.Slot < 0 || event.Slot >= inventory.Capacity() || clickOp(event) != 1 {
		return false
	}
	held := inventory.Items()[event.Slot]
	if held.ID() < 0 || held.Amount() <= 0 || (event.HasItemID && event.ItemID != held.ID()) {
		return false
	}
	byItem, ok := s.enumValues(recipeByItem)
	if !ok {
		return false
	}
	enumID, isInt := cache.ParamInt(byItem, unNote(p, held.ID()))
	if !isInt {
		return false
	}
	value, ok := s.recipe(enumID)
	if !ok || !s.allowedRecipe(value) || value.set != unNote(p, held.ID()) {
		return false
	}
	pieces := value.pieces
	if isNoted(p, held.ID()) {
		pieces = make([]int, len(value.pieces))
		for i, id := range value.pieces {
			if note := noteID(p, id); note >= 0 {
				pieces[i] = note
			} else {
				pieces[i] = id
			}
		}
	}
	exchange(p, []int{held.ID()}, pieces)
	return true
}

// attachSets is the Sets unit's attach.
func attachSets(s *state, api *plugins.Api) {
	api.OnNpcInteraction(clerkName, map[string]plugins.NpcInteractionHandler{
		"Sets": func(event *plugins.NpcInteractionEvent) bool {
			return s.openSets(event.Player)
		},
	})
	api.OnObjectInteractionNamed(boothName, map[string]plugins.ObjectInteractionHandler{
		"Sets": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openSets(event.Player)
		},
	})
	api.OnInterfaceActionButton([]int{setsMainItems}, s.pack)
	api.OnInterfaceActionButton([]int{setsSideItems}, s.unpack)
	api.OnCustomEvent("npc-dialogue:action", s.setsDialogueAction)
}
