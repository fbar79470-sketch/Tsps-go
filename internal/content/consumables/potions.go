package consumables

// The potion registry and drink flow: the port of
// Potions.plugin.js's registration machinery
// (registerPotion/addChain/registerCopy/
// registerContentPotion), the drink handler
// (handlePotionDrink with vial smash + dose lines), the
// Lunar share answerer, pour/divide/combine, the Empty
// action, and the health-orb cure. The registrations
// themselves are in potionreg.go; the effects and timed
// processors in potioneffects.go. Line citations are to
// Potions.plugin.js at commit bfd81e3.

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/lunar"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	drinkAnimation = 829
	// autoSmashVialsVarbit is the barcrawl reward toggle
	// (barbarian guard): AUTO_SMASH_VIALS_VARBIT.
	autoSmashVialsVarbit = 5668
	// pourSound is POUR_SOUND (2401).
	pourSound = 2401
	// noEmptyItem is NO_EMPTY_ITEM: nothing is left once
	// the last dose is drunk.
	noEmptyItem = -1
	// raidArea is RAID_AREA: the Chambers of Xeric area
	// key the gourd potions and raid timed effects use.
	raidArea = "chambers-of-xeric"
	// presetRefusal is PRESET_REFUSAL.
	presetRefusal = "Preset items cannot be used for this."
)

// areaMessages is AREA_MESSAGES: what a player is told
// outside a potion's area.
var areaMessages = map[string]string{
	"chambers-of-xeric": "You can only sip this potion while inside the Chambers of Xeric.",
}

// doseWords is DOSE_WORDS (the pour combined line).
var doseWords = []string{"", "one", "two", "three", "four"}

// potionEffect is one drink's effect.
type potionEffect func(player *game.Player)

// potionDef is one registered potion (the normalized
// registerPotion definition).
type potionDef struct {
	name                   string
	effect                 potionEffect
	canUse                 func(player *game.Player) bool
	canUseMessage          func(player *game.Player) string
	area                   string
	requiresFoodPermission bool
	shareable              bool
	// drink carries a custom animation and/or lines in
	// place of the potion swig and "You have finished
	// your potion." (nil = the standard flow).
	drink *drinkSpec
	// emptyItemID is what the last dose leaves
	// (noEmptyItem = nothing).
	emptyItemID int
	entries     []*potionEntry
}

// drinkSpec is a potion's custom drink presentation.
type drinkSpec struct {
	animation int // 0 = the standard swig
	messages  func(itemID int) []DrinkLine
}

// potionEntry is one dose item of a potion: its chain
// (most doses first), the doses it holds, and what
// drinking it leaves.
type potionEntry struct {
	potion        *potionDef
	itemID        int
	chain         []int
	doses         int
	replacementID int
}

// potionRegistration is a registerPotion definition as
// potionreg.go writes it.
type potionRegistration struct {
	name                   string
	chains                 [][]int
	effect                 potionEffect
	canUse                 func(player *game.Player) bool
	canUseMessage          string
	canUseMessageFn        func(player *game.Player) string
	area                   string
	requiresFoodPermission bool
	shareable              *bool // nil = shareable
	drink                  *drinkSpec
	emptyItemID            *int // nil = vial; noEmptyItem = nothing
}

// itemID resolves a generated item key (byKey: null for
// an unknown or non-positive id).
func itemID(key string) int {
	id, ok := potionItemIDs[key]
	if !ok || id <= 0 {
		return 0
	}
	return id
}

// doseChain builds a dose chain from keys, dropping
// unresolvable ones (doseChain).
func doseChain(keys ...string) []int {
	var chain []int
	for _, key := range keys {
		if id := itemID(key); id > 0 {
			chain = append(chain, id)
		}
	}
	return chain
}

// chainOf builds a single-item chain from a key.
func chainOf(key string) []int {
	return doseChain(key)
}

// registerPotion registers one potion definition
// (registerPotion): a definition without an effect, or
// with no surviving entries, registers nothing.
func (t *Tables) registerPotion(def potionRegistration) *potionDef {
	if def.effect == nil {
		return nil
	}
	emptyItemID := itemID("VIAL")
	if def.emptyItemID != nil {
		if *def.emptyItemID == noEmptyItem {
			emptyItemID = noEmptyItem
		} else if *def.emptyItemID > 0 {
			emptyItemID = *def.emptyItemID
		}
	}
	normalized := &potionDef{
		name:                   def.name,
		effect:                 def.effect,
		canUse:                 def.canUse,
		area:                   def.area,
		requiresFoodPermission: def.requiresFoodPermission,
		shareable:              def.shareable == nil || *def.shareable,
		drink:                  def.drink,
		emptyItemID:            emptyItemID,
	}
	if def.canUseMessageFn != nil {
		normalized.canUseMessage = def.canUseMessageFn
	} else if def.canUseMessage != "" {
		message := def.canUseMessage
		normalized.canUseMessage = func(player *game.Player) string { return message }
	}
	for _, chain := range def.chains {
		t.addChain(normalized, chain, normalized.emptyItemID)
	}
	if len(normalized.entries) > 0 {
		t.potions = append(t.potions, normalized)
		return normalized
	}
	return nil
}

// addChain adds one dose chain (most doses first) of a
// potion; the last dose leaves emptyItemID (addChain).
func (t *Tables) addChain(potion *potionDef, chain []int, emptyItemID int) {
	if len(chain) == 0 {
		return
	}
	for index, id := range chain {
		if id <= 0 {
			continue
		}
		replacementID := emptyItemID
		if index+1 < len(chain) {
			replacementID = chain[index+1]
		}
		if replacementID <= 0 && replacementID != noEmptyItem {
			replacementID = emptyItemID
		}
		entry := &potionEntry{
			potion:        potion,
			itemID:        id,
			chain:         chain,
			doses:         len(chain) - index,
			replacementID: replacementID,
		}
		t.potionByID[id] = entry
		potion.entries = append(potion.entries, entry)
	}
}

// findPotion returns the registered potion by name.
func (t *Tables) findPotion(name string) *potionDef {
	if t == nil {
		return nil
	}
	for _, potion := range t.potions {
		if potion.name == name {
			return potion
		}
	}
	return nil
}

// entryFor returns the potion entry for an item id.
func (t *Tables) entryFor(itemID int) *potionEntry {
	if t == nil {
		return nil
	}
	return t.potionByID[itemID]
}

// IsPotionItem reports whether an item id is a registered
// potion dose (Potions.plugin.js isPotionItem).
func (s *state) IsPotionItem(itemID int) bool {
	return s.tables.entryFor(itemID) != nil
}

// PotionName returns a dose item's potion name
// (getPotionName).
func (s *state) PotionName(itemID int) string {
	if entry := s.tables.entryFor(itemID); entry != nil {
		return entry.potion.name
	}
	return ""
}

// ---- drink permissions ----

// canDrink is the canDrink gate (emitCanDrink !== false).
func (s *state) canDrink(player *game.Player, itemID int) bool {
	if s.potionsAPI == nil {
		return true
	}
	answer := s.potionsAPI.EmitCanDrink(player, itemID)
	return answer == nil || *answer
}

// canEatGate is the canEat gate (emitCanEat !== false).
func (s *state) canEatGate(player *game.Player, itemID int) bool {
	if s.potionsAPI == nil {
		return true
	}
	answer := s.potionsAPI.EmitCanEat(player, itemID)
	return answer == nil || *answer
}

// inArea reports whether a player is somewhere an
// area-limited potion works: the area's plugin answers
// "potions:area" by setting Inside (inArea).
func (s *state) inArea(player *game.Player, area string) bool {
	request := &PotionsAreaRequest{Player: player, Area: area}
	s.emit("potions:area", request)
	return request.Inside
}

// drinkPermissionRefusal is why player may not drink a
// dose of entry here (the canDrink hooks, the blighted
// rule, the potion's area, food permission, content
// unlocks); "" when they may (drinkPermissionRefusal).
func (s *state) drinkPermissionRefusal(player *game.Player, entry *potionEntry) string {
	itemID := entry.itemID
	if !s.canDrink(player, itemID) {
		return "You cannot use potions here."
	}
	// Blighted potions are refused wherever blighted
	// items are not allowed.
	if s.isBlightedItem(player, itemID) && !s.allowsBlightedItems(player) {
		return "The blighted potion can be used only in the Wilderness."
	}
	if entry.potion.area != "" && !s.inArea(player, entry.potion.area) {
		if message, ok := areaMessages[entry.potion.area]; ok {
			return message
		}
		return "You cannot use that here."
	}
	if entry.potion.requiresFoodPermission && !s.canEatGate(player, itemID) {
		return "You cannot eat here."
	}
	permission := &PotionsValidateDrinkRequest{Player: player, ItemID: itemID, Allowed: true}
	s.emit("potions:validate-drink", permission)
	if !permission.Allowed {
		if permission.Message != "" {
			return permission.Message
		}
		return "You cannot use that here."
	}
	return ""
}

// drinkCanUseRefusal is the potion's own canUse refusal
// (drinkCanUseRefusal).
func drinkCanUseRefusal(player *game.Player, entry *potionEntry) string {
	if entry.potion.canUse != nil && !entry.potion.canUse(player) {
		if entry.potion.canUseMessage != nil {
			if message := entry.potion.canUseMessage(player); message != "" {
				return message
			}
		}
		return "You need more than 50 Hitpoints to drink this potion."
	}
	return ""
}

// drinkRefusal is every potion-specific restriction
// (drinkRefusal).
func (s *state) drinkRefusal(player *game.Player, entry *potionEntry) string {
	if refusal := s.drinkPermissionRefusal(player, entry); refusal != "" {
		return refusal
	}
	return drinkCanUseRefusal(player, entry)
}

// drinkTimerRefusal is the shared action-timer and stun
// gate (drinkTimerRefusal): the refusal message, and
// whether a refusal applies at all. The potion-timer
// refusal is silent.
func drinkTimerRefusal(player *game.Player) (string, bool) {
	timers := player.GetTimers()
	if timers.Has(game.TimerKeyStun) {
		return "You're currently stunned and cannot use potions.", true
	}
	if timers.Has(game.TimerKeyPotion) {
		return "", true
	}
	return "", false
}

// ---- the drink handler ----

// handlePotionDrink drinks one dose (handlePotionDrink).
// It reports false only when the item is no potion (the
// first-action hook falls through); every other outcome
// claims the click.
func (s *state) handlePotionDrink(player *game.Player, itemID, slot int) bool {
	entry := s.tables.entryFor(itemID)
	if entry == nil || player == nil {
		return false
	}
	inventory := player.Inventory()
	if slot < 0 || slot >= inventory.Capacity() || inventory.Get(slot).ID() != itemID {
		return true
	}
	if refusal := s.drinkPermissionRefusal(player, entry); refusal != "" {
		player.SendMessage(refusal)
		return true
	}
	if message, refused := drinkTimerRefusal(player); refused {
		if message != "" {
			player.SendMessage(message)
		}
		return true
	}
	if refusal := drinkCanUseRefusal(player, entry); refusal != "" {
		player.SendMessage(refusal)
		return true
	}

	timers := player.GetTimers()
	timers.ExtendOrRegister(game.TimerKeyPotion, 3)
	timers.ExtendOrRegister(game.TimerKeyFood, 3)

	sendInterfaceRemoval(player)
	animation := drinkAnimation
	if entry.potion.drink != nil && entry.potion.drink.animation != 0 {
		animation = entry.potion.drink.animation
	}
	player.PerformAnimation(animation, 0)
	game.SendSound(player, game.SoundDrink)

	meta := inventory.Get(slot).Meta()
	smashVial := entry.replacementID == potionItemIDs["VIAL"] &&
		entry.replacementID == entry.potion.emptyItemID &&
		getVarbit(player, autoSmashVialsVarbit) == 1
	replacement := entry.replacementID
	if smashVial {
		replacement = noEmptyItem
	}
	replaceItem(player, slot, replacement, meta)
	inventory.RefreshItems()

	// The potion's own line comes first, then its
	// effect's lines, then the doses left. Drink lines
	// are spam (filterable).
	var line string
	if entry.potion.drink == nil || entry.potion.drink.messages == nil {
		line = s.drinkLine(player, itemID)
	}
	if line != "" {
		spam(player, line)
	}
	entry.potion.effect(player)

	if entry.potion.drink != nil && entry.potion.drink.messages != nil {
		for _, message := range entry.potion.drink.messages(itemID) {
			if message.Game {
				player.SendMessage(message.Text)
			} else {
				spam(player, message.Text)
			}
		}
	} else if smashVial {
		spam(player, "You have finished your potion.")
		spam(player, "You quickly smash the empty vial using the trick a Barbarian taught you.")
	} else if entry.replacementID == entry.potion.emptyItemID {
		// The gourd line is not captured; it stays a game
		// message.
		if entry.potion.area == raidArea {
			player.SendMessage("You have finished your potion. The gourd vial disintegrates.")
		} else {
			spam(player, "You have finished your potion.")
		}
	} else if left := s.dosesOf(player, entry.replacementID); left > 0 {
		word := "doses"
		if left == 1 {
			word = "dose"
		}
		spam(player, "You have "+strconv.Itoa(left)+" "+word+" of potion left.")
	}
	s.emit("potions:drunk", &PotionsDrunkEvent{Player: player, ItemID: itemID, Name: entry.potion.name, Meta: meta})
	return true
}

// doseSuffix strips a trailing "(N)" dose suffix.
var doseSuffix = regexp.MustCompile(`\(\d+\)$`)

// drinkLine is the recorded "You drink some of ..." line
// for a potion item, or "" where none is recorded
// (drinkLine): the cache name without the dose.
func (s *state) drinkLine(player *game.Player, itemID int) string {
	name := s.itemName(player, itemID)
	if name == "" {
		return ""
	}
	return drinkLines[doseSuffix.ReplaceAllString(name, "")]
}

// dosesOf is the doses a potion item holds, from its
// name's "(N)"; 0 when it has none (dosesOf).
func (s *state) dosesOf(player *game.Player, itemID int) int {
	name := s.itemName(player, itemID)
	match := doseSuffix.FindString(name)
	if match == "" {
		return 0
	}
	doses, err := strconv.Atoi(strings.Trim(match, "()"))
	if err != nil {
		return 0
	}
	return doses
}

// drinkFromLaterOp drinks a registered drink whose
// "Drink" is not its first op (drinkFromLaterOp): the
// first op stays with the first-action hook.
func (s *state) drinkFromLaterOp(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ClickType == 1 || s.inventoryAction(event.Player, event.ItemID, event.ClickType) != "Drink" {
		return
	}
	if s.handlePotionDrink(event.Player, event.ItemID, event.Slot) {
		event.Handled = true
	}
}

// ---- register seams ----

// registerCopyEvent answers "potions:register-copy"
// (registerCopy): a minigame's own copies of a potion's
// doses, drunk as the potion called Name.
func (s *state) registerCopyEvent(payload any) {
	request, ok := payload.(*RegisterCopyRequest)
	if !ok || request == nil || s.tables == nil {
		return
	}
	potion := s.tables.findPotion(request.Name)
	if potion == nil || len(request.Chain) == 0 {
		return
	}
	for _, id := range request.Chain {
		if s.tables.entryFor(id) != nil {
			return
		}
	}
	emptyItemID := potion.emptyItemID
	if request.EmptyItemID > 0 {
		emptyItemID = request.EmptyItemID
	}
	s.tables.addChain(potion, request.Chain, emptyItemID)
	request.Registered = true
}

// registerContentPotionEvent answers "potions:register"
// (registerContentPotion): content plugins register
// their drinks to share dose handling, cooldowns and
// permissions.
func (s *state) registerContentPotionEvent(payload any) {
	request, ok := payload.(*RegisterRequest)
	if !ok || request == nil || s.tables == nil || len(request.Chains) == 0 {
		return
	}
	var ids []int
	for _, chain := range request.Chains {
		ids = append(ids, chain...)
	}
	if request.Name == "" || request.Effect == nil || len(ids) == 0 {
		return
	}
	seen := map[int]bool{}
	for _, id := range ids {
		if id <= 0 || s.tables.entryFor(id) != nil || seen[id] {
			return
		}
		seen[id] = true
	}
	registration := potionRegistration{
		name:                   request.Name,
		chains:                 request.Chains,
		effect:                 request.Effect,
		canUse:                 request.CanUse,
		canUseMessage:          request.CanUseMessage,
		canUseMessageFn:        request.CanUseMessageFunc,
		area:                   request.Area,
		requiresFoodPermission: request.RequiresFoodPermission,
		shareable:              request.Shareable,
		emptyItemID:            request.EmptyItemID,
	}
	if request.DrinkAnimation != 0 || request.DrinkMessages != nil {
		registration.drink = &drinkSpec{animation: request.DrinkAnimation, messages: request.DrinkMessages}
	}
	s.tables.registerPotion(registration)
	request.Registered = true
}

// ---- Lunar potion shares ----

// shareableRestore / shareableBoost are SHAREABLE: the
// potions each Lunar share spell works on.
var shareableRestore = map[string]bool{
	"Energy potion": true, "Prayer potion": true, "Restore potion": true,
	"Super energy": true, "Super restore": true, "Anti-venom": true,
	"Anti-venom+": true, "Extended anti-venom+": true, "Sanfew serum": true,
	"Stamina potion": true,
}

var shareableBoost = map[string]bool{
	"Agility potion": true, "Attack potion": true, "Bastion potion": true,
	"Battlemage potion": true, "Defence potion": true, "Fishing potion": true,
	"Magic potion": true, "Ranging potion": true, "Strength potion": true,
	"Super attack": true, "Super combat potion": true, "Super defence": true,
	"Super strength": true,
}

// sharePotionEvent answers "potions:share" (sharePotion):
// the potion in Slot gives one dose to each target while
// it has doses, and the caster drinks one free. It sets
// Valid and Apply, or Message when it can't be shared.
func (s *state) sharePotionEvent(payload any) {
	request, ok := payload.(*lunar.PotionShareRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	player := request.Player
	if request.Slot < 0 || request.Slot >= player.Inventory().Capacity() {
		request.Message = shareRefusalMessage(request.Kind)
		return
	}
	item := player.Inventory().Get(request.Slot)
	entry := s.tables.entryFor(item.ID())
	shareable := shareableBoost
	if request.Kind == "restore" {
		shareable = shareableRestore
	}
	if entry == nil || !entry.potion.shareable || !shareable[entry.potion.name] {
		request.Message = shareRefusalMessage(request.Kind)
		return
	}
	// Every drinker passes the rules a normal drink does.
	if refusal := s.drinkRefusal(player, entry); refusal != "" {
		request.Message = refusal
		return
	}
	// Only the other players' doses come out of the
	// potion, so the spell needs one of them.
	var eligible []*game.Player
	for _, target := range request.Targets {
		if target != nil && s.drinkRefusal(target, entry) == "" {
			eligible = append(eligible, target)
		}
	}
	if len(eligible) == 0 {
		request.Message = "There is nobody nearby to share your potion with."
		return
	}
	request.Valid = true
	request.Apply = func() {
		sharers := eligible
		if len(sharers) > entry.doses {
			sharers = sharers[:entry.doses]
		}
		current := entry
		for _, target := range sharers {
			current.potion.effect(target)
			target.SendMessage(player.GetDisplayName() + " shares a dose of " + entry.potion.name + " with you.")
			next := s.tables.entryFor(current.replacementID)
			replaceItem(player, request.Slot, current.replacementID, item.Meta())
			if next == nil {
				break
			}
			current = next
		}
		entry.potion.effect(player)
		player.Inventory().RefreshItems()
	}
}

func shareRefusalMessage(kind string) string {
	if kind == "restore" {
		return "This spell can only be cast on restore-type potions."
	}
	return "This spell can only be cast on stat-boosting potions."
}

// ---- pour / divide / combine ----

// doseFamilyOf returns an item's dose family, or nil
// (doseFamily).
func (s *state) doseFamilyOf(itemID int) *doseFamily {
	if s.tables == nil {
		return nil
	}
	return s.tables.doseFamilies[itemID]
}

// restrictedVessel reports whether an item carries
// preset/untradeable/unbankable marks (restrictedVessel).
func restrictedVessel(item game.Item) bool {
	for _, key := range []string{game.ItemPresetMeta, game.ItemUntradeableMeta, game.ItemUnbankableMeta} {
		if value, ok := item.GetMetaValue(key); ok && string(value) == "true" {
			return true
		}
	}
	return false
}

// sameMeta reports whether two items' meta is identical
// (sameMeta: JSON.stringify equality — Go compares the
// canonical JSON, as Item.Equals does).
func sameMeta(a, b game.Item) bool {
	left, _ := json.Marshal(a.Meta())
	right, _ := json.Marshal(b.Meta())
	return string(left) == string(right)
}

// pourMessage sends the pour sound and line (pourMessage).
func pourMessage(player *game.Player, text string) {
	sendSound(player, pourSound)
	spam(player, text)
}

// pourPotion pours one potion into another of its kind,
// or divides it into its empty vessel (pourPotion).
func (s *state) pourPotion(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	inventory := player.Inventory()
	sourceItem := inventory.Get(event.UsedItemSlot)
	targetItem := inventory.Get(event.UsedWithItemSlot)
	if event.UsedItemSlot == event.UsedWithItemSlot ||
		sourceItem.ID() != event.UsedItemID || targetItem.ID() != event.UsedWithItemID ||
		sourceItem.Amount() != 1 || targetItem.Amount() != 1 {
		return
	}
	source := s.doseFamilyOf(event.UsedItemID)
	target := s.doseFamilyOf(event.UsedWithItemID)
	potion := source
	potionSlot, emptySlot := event.UsedItemSlot, event.UsedWithItemSlot
	if potion == nil {
		potion = target
		potionSlot, emptySlot = event.UsedWithItemSlot, event.UsedItemSlot
	}
	if potion != nil && potion.max > 1 && potion.doses >= 2 && inventory.Get(emptySlot).ID() == potion.byDose[0] {
		event.Handled = true
		// Both halves carry the potion's marks, as drinking
		// does. An empty vessel with marks of its own would
		// lose them, so only an unmarked one (or one marked
		// alike) takes part.
		potionItem := inventory.Get(potionSlot)
		vessel := inventory.Get(emptySlot)
		if (restrictedVessel(potionItem) || restrictedVessel(vessel)) && vessel.Meta() != nil && !sameMeta(potionItem, vessel) {
			player.SendMessage(presetRefusal)
			return
		}
		replaceItem(player, potionSlot, potion.byDose[(potion.doses+1)/2], potionItem.Meta())
		replaceItem(player, emptySlot, potion.byDose[potion.doses/2], potionItem.Meta())
		inventory.RefreshItems()
		pourMessage(player, "You divide the liquid between the vessels.")
		return
	}
	if source == nil || target == nil || source.key != target.key || source.max < 2 || source.doses < 1 || target.doses < 1 {
		return
	}
	event.Handled = true
	transferred := source.doses
	if room := source.max - target.doses; room < transferred {
		transferred = room
	}
	if transferred == 0 {
		return
	}
	// Doses from a marked vessel into an unmarked one (or
	// the reverse) would shed or invent marks.
	if (restrictedVessel(sourceItem) || restrictedVessel(targetItem)) && !sameMeta(sourceItem, targetItem) {
		player.SendMessage(presetRefusal)
		return
	}
	replaceItem(player, event.UsedItemSlot, source.byDose[source.doses-transferred], sourceItem.Meta())
	replaceItem(player, event.UsedWithItemSlot, target.byDose[target.doses+transferred], targetItem.Meta())
	inventory.RefreshItems()
	pourMessage(player, "You have combined the liquid into "+doseWords[target.doses+transferred]+" doses.")
}

// emptyVessel empties a potion or a filled vial
// (emptyVessel): the empty vessel, "You empty the vial."
func (s *state) emptyVessel(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if s.inventoryAction(player, event.ItemID, event.ClickType) != "Empty" {
		return
	}
	empty := -1
	if family := s.doseFamilyOf(event.ItemID); family != nil && family.doses >= 1 {
		empty = family.byDose[0]
	} else if s.tables != nil && s.tables.emptyableVials[event.ItemID] {
		empty = s.tables.vialEmptyID
	}
	inventory := player.Inventory()
	if empty <= 0 || event.Slot < 0 || event.Slot >= inventory.Capacity() || inventory.Get(event.Slot).ID() != event.ItemID {
		return
	}
	event.Handled = true
	replaceItem(player, event.Slot, empty, inventory.Get(event.Slot).Meta())
	inventory.RefreshItems()
	spam(player, "You empty the vial.")
}

// answerDoseFamily answers "potions:dose-family"
// (answerDoseFamily): an unnoted potion's family for
// decanting, left nil for anything else.
func (s *state) answerDoseFamily(payload any) {
	request, ok := payload.(*DoseFamilyRequest)
	if !ok || request == nil || request.ItemID <= 0 {
		return
	}
	family := s.doseFamilyOf(request.ItemID)
	if family == nil || family.doses <= 0 {
		return
	}
	byDose := make([]int, len(family.byDose))
	copy(byDose, family.byDose[:])
	request.Family = &DoseFamilyInfo{ByDose: byDose, Doses: family.doses, Max: family.max}
}

// ---- the health-orb cure ----

// curePotions is CURE_POTIONS: the orb's treatment
// strengths (prefer stronger treatment, including partial
// Guthix rest).
var curePotions = map[string]int{
	"Guthix rest": 0,
	"Antipoison":  1, "Antipoison mix": 1,
	"Superantipoison": 2, "Sanfew serum": 2, "Anti-poison supermix": 2,
	"Antidote+": 3, "Antidote+ mix": 3,
	"Antidote++": 4, "Anti-venom": 5, "Anti-venom+": 6,
	"Extended anti-venom+": 7,
}

// cureFromHealthOrb is the hitpoints orb's "Cure"
// (cureFromHealthOrb): prefer the strongest potion, then
// the least-dosed vessel of that family, keeping the
// first slot for a dose tie. Consumption still uses the
// ordinary drink handler and its restrictions.
func (s *state) cureFromHealthOrb(player *game.Player) {
	if player == nil {
		return
	}
	poisoned := player.IsPoisoned() || player.IsVenomed()
	parasite := &ParasiteOrbRequest{Player: player}
	s.emit("nightmare:parasite-orb-eligible", parasite)
	items := player.Inventory().Items()
	if parasite.Active {
		// Either remedy works; balm-first is the selection
		// policy.
		var selected *potionEntry
		selectedPriority, selectedItemID, selectedSlot := 0, 0, -1
		for slot, item := range items {
			entry := s.tables.entryFor(item.ID())
			if entry == nil || s.isNoted(player, item.ID()) {
				continue
			}
			priority := 0
			switch entry.potion.name {
			case "Relicym's balm":
				priority = 2
			case "Sanfew serum":
				priority = 1
			}
			if priority == 0 {
				continue
			}
			if selected == nil || priority > selectedPriority ||
				(entry.potion == selected.potion && entry.doses < selected.doses) {
				selected, selectedPriority, selectedItemID, selectedSlot = entry, priority, item.ID(), slot
			}
		}
		if selected != nil {
			s.handlePotionDrink(player, selectedItemID, selectedSlot)
			return
		}
	}
	if !poisoned {
		return
	}
	var selected *potionEntry
	selectedStrength, selectedItemID, selectedSlot := 0, 0, -1
	for slot, item := range items {
		if item.ID() <= 0 {
			continue
		}
		entry := s.tables.entryFor(item.ID())
		if entry == nil {
			continue
		}
		strength, ok := curePotions[entry.potion.name]
		if !ok || s.isNoted(player, item.ID()) {
			continue
		}
		if selected == nil || strength > selectedStrength ||
			(entry.potion == selected.potion && entry.doses < selected.doses) {
			selected, selectedStrength, selectedItemID, selectedSlot = entry, strength, item.ID(), slot
		}
	}
	if selected != nil {
		s.handlePotionDrink(player, selectedItemID, selectedSlot)
		return
	}
	fallback := &CureFromOrbRequest{Player: player}
	s.emit("poison:cure-from-orb", fallback)
	if !fallback.Handled {
		player.SendMessage("You haven't got anything capable of curing your poison.")
	}
}
