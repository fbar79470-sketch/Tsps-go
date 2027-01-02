package construction

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Storage is the Go port of the upstream Storage unit
// (Storage.Construction.js, 716 lines): the house storage —
// the "storage:amount" / "storage:take" answerers (the
// plank-sack backing House uses for building materials),
// the servant bank runs, the costume-room storage, and the
// workshop tool stores (workshop.json data).
//
// What counts as storage, and for what (Storage.Construction.js
// + House.Construction.js:1327-1358 + PlankSack.StorageItems.js):
//   - Building materials ("storage:amount" / "storage:take",
//     House.Construction.js:1327-1340): ONLY the carried
//     plank sack (PlankSack.StorageItems.js: 28 planks of any
//     kind, contents on the player). The costume furniture
//     below never answers those events — it holds costume
//     sets, not building materials.
//   - Costume-room storage (Storage.Construction.js
//     STORAGE_ENUMS): the magic wardrobe, armour case, fancy
//     dress box, cape rack, treasure chest and toy box, with
//     their capacities and clue tiers.
//   - Tool stores (Workshop.Construction.js toolStores, via
//     workshopDoc): the workshop racks, which give unlimited
//     tools of their tier.
//
// Gaps (fail closed, no engine code invented):
//   - The costume interface (poh_costumes) is CS2-driven in
//     TS (init script 3532 populates its rows). Go drives it
//     with explicit frames (the seed-box precedent); whether
//     the live client renders the rows from script 3532 is
//     live-verification territory.
//   - Costume storage is keyed by hotspot key alone in the
//     "construction:costume-storage" attribute: two rooms
//     with the same hotspot key share one store until Slice
//     B lands furniture identity (getFurnitureAt).
//   - The plank sack's bank op needs a bank-open signal
//     that does not exist in Go: Empty with the bank open
//     empties into the inventory instead (documented).

// ---------------------------------------------------------------------------
// Plank sack (PlankSack.StorageItems.js + storage:amount/take)
// ---------------------------------------------------------------------------

// PlankSackAttribute is the persisted plank-sack contents
// (PlankSack.StorageItems.js: the contents live on the
// player, not on the item — "contents survive banking the
// container"). The value is map[string]any{"<itemID>":
// amount}; numbers read back through numInt.
const PlankSackAttribute = "construction:plank-sack"

// PlankSackCapacity is the sack's total plank capacity
// (PlankSack.StorageItems.js CAPACITY = 28).
const PlankSackCapacity = 28

// plankSackItemID is the plank sack's item id, resolved at
// register (gameval "plank_sack" — probed rev-242: 24882).
var plankSackItemID int

// plankSackPlankIDs are the seven plank kinds the sack
// accepts (PlankSack.StorageItems.js accepts), resolved at
// register.
var plankSackPlankIDs []int

// plankSackVarbits maps a plank item id to its count varbit
// (PlankSack.StorageItems.js plankVarbits: plank_sack_<wood>,
// probed rev-242: plain 18171, oak 18172, teak 18173,
// mahogany 18174, camphor 18175, ironwood 18176,
// rosewood 18177).
var plankSackVarbits = map[int]int{}

// itemKey renders an item id as an attribute key.
func itemKey(id int) string { return strconv.Itoa(id) }

// plankSackContents returns the sack's contents as
// itemID -> amount (PlankSack.StorageItems.js contents).
func plankSackContents(p *game.Player) map[int]int {
	out := map[int]int{}
	if p == nil {
		return out
	}
	raw, _ := p.GetAttribute(PlankSackAttribute).(map[string]any)
	for key, value := range raw {
		id, err := strconv.Atoi(key)
		if err != nil {
			continue
		}
		if amount := numInt(value); amount > 0 {
			out[id] = amount
		}
	}
	return out
}

// setPlankSackContents stores the sack's contents back to
// the player attribute (PlankSack.StorageItems.js: the
// family contents are written on every change).
func setPlankSackContents(p *game.Player, contents map[int]int) {
	if p == nil {
		return
	}
	raw := map[string]any{}
	for id, amount := range contents {
		if amount > 0 {
			raw[itemKey(id)] = amount
		}
	}
	p.SetAttribute(PlankSackAttribute, raw)
}

// plankSackTotal returns the planks held in the sack.
func plankSackTotal(contents map[int]int) int {
	total := 0
	for _, amount := range contents {
		total += amount
	}
	return total
}

// carriesPlankSack reports whether the player carries a plank
// sack (PlankSack.StorageItems.js gathers/carried: the sack
// counts when carried — the inventory).
func (s *shared) carriesPlankSack(p *game.Player) bool {
	if p == nil || plankSackItemID == 0 {
		return false
	}
	inv := p.Inventory()
	return inv != nil && inv.Contains(plankSackItemID)
}

// sendPlankSackVarbits syncs the sack's per-plank varbits,
// only when changed (PlankSack.StorageItems.js sendVarbits).
func (s *shared) sendPlankSackVarbits(p *game.Player) {
	if p == nil || p.Session == nil {
		return
	}
	held := plankSackContents(p)
	for id, varbit := range plankSackVarbits {
		if varbit <= 0 {
			continue
		}
		amount := held[id]
		if reader, ok := p.Session.(varbitReader); ok {
			if reader.GetVarbit(varbit) == amount {
				continue
			}
		}
		sendVarbit(p, varbit, amount)
	}
}

// varbitReader is the session's varbit read port (the
// agility seams.go precedent).
type varbitReader interface {
	GetVarbit(id int) int
}

// isPlankID reports whether an item id is one of the seven
// plank kinds (the sack's accepts set,
// PlankSack.StorageItems.js accepts).
func isPlankID(itemID int) bool {
	for _, id := range plankSackPlankIDs {
		if id == itemID {
			return true
		}
	}
	return false
}

// onStorageAmount answers "storage:amount"
// (House.Construction.js:1327-1332: what a carried container
// — the plank sack — holds of a material). The listener
// answers by ADDING to Amount (other containers add theirs
// too); unanswered it stays 0. The sack holds planks only.
func (s *shared) onStorageAmount(payload any) {
	req, ok := payload.(*StorageAmountRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if !s.carriesPlankSack(req.Player) || !isPlankID(req.ItemID) {
		return
	}
	req.Amount += plankSackContents(req.Player)[req.ItemID]
}

// onStorageTake answers "storage:take"
// (House.Construction.js:1334-1340: the inventory's planks
// go first, then the sack's). Taken answers how many of
// Amount the sack handed over.
func (s *shared) onStorageTake(payload any) {
	req, ok := payload.(*StorageTakeRequest)
	if !ok || req == nil || req.Player == nil || req.Amount <= 0 {
		return
	}
	if !s.carriesPlankSack(req.Player) || !isPlankID(req.ItemID) {
		return
	}
	held := plankSackContents(req.Player)[req.ItemID]
	if held <= 0 {
		return
	}
	take := req.Amount
	if take > held {
		take = held
	}
	contents := plankSackContents(req.Player)
	contents[req.ItemID] = held - take
	setPlankSackContents(req.Player, contents)
	req.Taken += take
	s.sendPlankSackVarbits(req.Player)
}

// onConstructionMaterials consumes "construction:materials"
// (House.Construction.js:1343-1358: a listener may lower an
// amount, never raise it). Storage keeps nothing here — no
// league fragment exists in Go — so it only enforces the
// contract: negative amounts are clamped to 0 (a lowering),
// everything else stands.
func (s *shared) onConstructionMaterials(payload any) {
	req, ok := payload.(*MaterialsRequest)
	if !ok || req == nil {
		return
	}
	for i := range req.Materials {
		if req.Materials[i][1] < 0 {
			req.Materials[i][1] = 0
		}
	}
}

// fillPlankSack moves the inventory's planks into the sack,
// up to the 28-plank capacity (PlankSack.StorageItems.js
// fill). It returns how many planks moved.
func (s *shared) fillPlankSack(p *game.Player) int {
	if p == nil {
		return 0
	}
	inv := p.Inventory()
	if inv == nil {
		return 0
	}
	contents := plankSackContents(p)
	moved := 0
	for _, id := range plankSackPlankIDs {
		if id <= 0 {
			continue
		}
		room := PlankSackCapacity - plankSackTotal(contents)
		if room <= 0 {
			break
		}
		held := inv.GetAmount(id)
		if held <= 0 {
			continue
		}
		take := held
		if take > room {
			take = room
		}
		inv.Delete(id, take)
		contents[id] += take
		moved += take
	}
	if moved > 0 {
		inv.RefreshItems()
		setPlankSackContents(p, contents)
		s.sendPlankSackVarbits(p)
	}
	return moved
}

// emptyPlankSack moves the sack's planks back into the
// inventory, as far as there is room
// (PlankSack.StorageItems.js emptyToInventory). It returns
// how many planks moved.
func (s *shared) emptyPlankSack(p *game.Player) int {
	if p == nil {
		return 0
	}
	inv := p.Inventory()
	if inv == nil {
		return 0
	}
	contents := plankSackContents(p)
	moved := 0
	for id, amount := range contents {
		if amount <= 0 {
			continue
		}
		stackable := false
		if defs := p.ItemDefinitions(); defs != nil {
			stackable = defs.IsStackable(id)
		}
		space := inv.GetFreeSlots()
		if stackable && inv.Contains(id) {
			space = amount
		}
		take := amount
		if take > space {
			take = space
		}
		if take <= 0 {
			continue
		}
		inv.Adds(id, take)
		contents[id] = amount - take
		moved += take
	}
	if moved > 0 {
		inv.RefreshItems()
		setPlankSackContents(p, contents)
		s.sendPlankSackVarbits(p)
	}
	return moved
}

// checkPlankSack describes the sack's contents
// (PlankSack.StorageItems.js check).
func (s *shared) checkPlankSack(p *game.Player) string {
	if p == nil {
		return "The plank sack is empty."
	}
	contents := plankSackContents(p)
	if len(contents) == 0 {
		return "The plank sack is empty."
	}
	parts := make([]string, 0, len(contents))
	for _, id := range plankSackPlankIDs {
		amount, ok := contents[id]
		if !ok || amount <= 0 {
			continue
		}
		parts = append(parts, describeCount(amount, plankName(id)))
	}
	if len(parts) == 0 {
		return "The plank sack is empty."
	}
	return "The plank sack contains " + joinComma(parts) + "."
}

// plankName returns a plank's display name from the fetch
// labels, or "planks" as a fallback.
func plankName(id int) string {
	for i, fetchID := range servantFetchIDs {
		if fetchID == id && i < len(servantFetchLabels) {
			return servantFetchLabels[i]
		}
	}
	for _, name := range []string{"Camphor plank", "Ironwood plank", "Rosewood plank"} {
		_ = name
	}
	return "planks"
}

// describeCount renders "N x name" for a sack listing.
func describeCount(amount int, name string) string {
	if amount == 1 {
		return "1 x " + name
	}
	return strconv.Itoa(amount) + " x " + name
}

// joinComma joins parts with ", " and " and " for the last.
func joinComma(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	case 2:
		return parts[0] + " and " + parts[1]
	default:
		out := ""
		for i, part := range parts {
			if i == len(parts)-1 {
				out += " and " + part
			} else if i > 0 {
				out += ", " + part
			} else {
				out += part
			}
		}
		return out
	}
}

// plankSackAction handles the plank sack's Fill/Check/Empty
// item actions (PlankSack.StorageItems.js fill/check/empty).
func (s *shared) plankSackAction(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	switch event.Option {
	case "Fill":
		if plankSackTotal(plankSackContents(p)) >= PlankSackCapacity {
			p.SendMessage("The plank sack is full.")
			return true
		}
		if s.fillPlankSack(p) == 0 {
			p.SendMessage("You have no planks to put in the sack.")
		}
		return true
	case "Check":
		p.SendMessage(s.checkPlankSack(p))
		return true
	case "Empty":
		if plankSackTotal(plankSackContents(p)) == 0 {
			p.SendMessage("The plank sack is empty.")
			return true
		}
		s.emptyPlankSack(p)
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// Servant bank runs (Servants.Construction.js bankCargo)
// ---------------------------------------------------------------------------

// cargoBank finds the bank tab to deposit an item in
// (Servants.Construction.js cargoBank: the first tab
// holding the item, else the first with a free slot; only
// the first BANK_SEARCH_TAB_INDEX tabs count).
func (s *shared) cargoBank(p *game.Player, itemID int) *game.Bank {
	if p == nil {
		return nil
	}
	var fallback *game.Bank
	for tab := 0; tab < game.BankSearchTabIndex && tab < p.BankCount(); tab++ {
		bank := p.Bank(tab)
		if bank == nil {
			continue
		}
		if bank.GetAmount(itemID) > 0 {
			return bank
		}
		if fallback == nil && bank.GetFreeSlots() > 0 {
			fallback = bank
		}
	}
	return fallback
}

// bankCargo deposits the servant's cargo into the bank
// (Servants.Construction.js bankCargo). It reports whether
// the cargo is fully banked (true when there is no cargo).
func (s *shared) bankCargo(p *game.Player) bool {
	if p == nil {
		return false
	}
	save := houseSaveFor(p)
	state := servantState(save)
	cargo := servantCargo(state)
	if cargo == nil {
		return true
	}
	itemID := numInt(cargo["itemId"])
	amount := numInt(cargo["amount"])
	bank := s.cargoBank(p, itemID)
	if bank == nil {
		return false
	}
	if bank.GetFreeSlots() <= 0 && !bank.Contains(itemID) {
		return false
	}
	before := bank.GetAmount(itemID)
	if amount > 0 {
		bank.Adds(itemID, amount)
	}
	cargo["amount"] = amount - (bank.GetAmount(itemID) - before)
	if numInt(cargo["amount"]) <= 0 {
		delete(state, "cargo")
	}
	s.persistServant(p)
	return numInt(cargo["amount"]) == 0
}

// bankAmount totals an item across the player's bank tabs
// (Servants.Construction.js bankAmount).
func (s *shared) bankAmount(p *game.Player, itemID int) int {
	if p == nil {
		return 0
	}
	total := 0
	for tab := 0; tab < game.BankSearchTabIndex && tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			total += bank.GetAmount(itemID)
		}
	}
	return total
}

// ---------------------------------------------------------------------------
// Costume-room storage (Storage.Construction.js)
// ---------------------------------------------------------------------------

// CostumeStorageAttribute is the persisted costume storage:
// hotspot key -> { "<itemID>": amount }.
// (Storage.Construction.js keeps the storage on the
// furniture object and saves the house on every change;
// Slice B has no furniture identity yet, so the store is
// keyed by hotspot key — see the file header.)
const CostumeStorageAttribute = "construction:costume-storage"

// CostumeStorageModeAttribute is the persisted deposit-mode
// flag (Storage.Construction.js MODE_ATTRIBUTE).
const CostumeStorageModeAttribute = "construction:costume-storage-mode"

// costumeHotspots are the costume-room hotspot keys
// (Storage.Construction.js STORAGE_ENUMS).
var costumeHotspots = []string{
	"MAGIC_WARDROBE", "ARMOUR_CASE", "FANCY_DRESS_BOX",
	"CAPE_RACK", "TREASURE_CHEST", "TOY_BOX",
}

// costumeStorageEnums are the cache enum ids per hotspot
// (Storage.Construction.js STORAGE_ENUMS: MAGIC_WARDROBE
// 3289, ARMOUR_CASE 3290, FANCY_DRESS_BOX 3291, CAPE_RACK
// 3292, TREASURE_CHEST 3293-3298, TOY_BOX 3299).
var costumeStorageEnums = map[string][]int{
	"MAGIC_WARDROBE":  {3289},
	"ARMOUR_CASE":     {3290},
	"FANCY_DRESS_BOX": {3291},
	"CAPE_RACK":       {3292},
	"TREASURE_CHEST":  {3293, 3294, 3295, 3296, 3297, 3298},
	"TOY_BOX":         {3299},
}

// costumeSetMembersEnum is the set-members enum
// (Storage.Construction.js SET_MEMBERS_ENUM = 3077).
const costumeSetMembersEnum = 3077

// costumeAlternatesEnum and costumeAlternateSetsEnum are the
// alternative enums (Storage.Construction.js ALTERNATES_ENUM
// = 3303, ALTERNATE_SETS_ENUM = 3304).
const costumeAlternatesEnum = 3303
const costumeAlternateSetsEnum = 3304

// costumeTierNames are the treasure-chest tier names
// (Storage.Construction.js TIER_NAMES).
var costumeTierNames = []string{"Beginner", "Easy", "Medium", "Hard", "Elite", "Master"}

// costumeAllowed maps a hotspot key to the items it accepts
// (item id -> representative id), built from the cache enums
// at register (Storage.Construction.js storageItems). Tests
// inject a small map instead.
var costumeAllowed = map[string]map[int]int{}

// costumeEnumValues maps a cache enum id to its
// representatives in key order, built at register
// (Storage.Construction.js numericEnum). Tests inject
// entries.
var costumeEnumValues = map[int][]int{}

// costumeSetMembersByRep maps a representative to its set
// members, built from enum 3077 at register
// (Storage.Construction.js setOf). Tests inject entries.
var costumeSetMembersByRep = map[int][]int{}

// chestTiers returns how many clue tiers a treasure chest
// holds (Storage.Construction.js chestTiers: oak beginner
// and easy, teak to medium, mahogany all).
func chestTiers(buildableKey string) int {
	switch {
	case strings.HasPrefix(buildableKey, "OAK"):
		return 2
	case strings.HasPrefix(buildableKey, "TEAK"):
		return 3
	default:
		return 6
	}
}

// costumeCapacity returns a furniture piece's set capacity
// (Storage.Construction.js capacity; math.MaxInt stands in
// for Infinity).
func costumeCapacity(hotspotKey, buildableKey string) int {
	const infinite = int(^uint(0) >> 1)
	switch hotspotKey {
	case "ARMOUR_CASE":
		switch {
		case strings.HasPrefix(buildableKey, "OAK"):
			return 25
		case strings.HasPrefix(buildableKey, "TEAK"):
			return 50
		default:
			return infinite
		}
	case "MAGIC_WARDROBE":
		switch buildableKey {
		case "OAK_MAGIC_WARDROBE":
			return 7
		case "CARVED_OAK_MAGIC_WARDROBE":
			return 14
		case "TEAK_MAGIC_WARDROBE":
			return 21
		case "CARVED_TEAK_MAGIC_WARDROBE":
			return 28
		case "MAHOGANY_MAGIC_WARDROBE":
			return 35
		case "GILDED_MAGIC_WARDROBE":
			return 42
		default:
			return infinite
		}
	case "CAPE_RACK":
		switch buildableKey {
		case "OAK_CAPE_RACK":
			return 0
		case "TEAK_CAPE_RACK":
			return 1
		case "MAHOGANY_CAPE_RACK":
			return 5
		case "GILDED_CAPE_RACK":
			return 10
		default:
			return infinite
		}
	case "FANCY_DRESS_BOX":
		switch {
		case strings.HasPrefix(buildableKey, "OAK"):
			return 2
		case strings.HasPrefix(buildableKey, "TEAK"):
			return 4
		default:
			return infinite
		}
	default:
		return infinite
	}
}

// costumeLimitMessage is the line for furniture at its limit
// (Storage.Construction.js limitMessage).
func costumeLimitMessage(hotspotKey string, capacity int) string {
	if hotspotKey == "CAPE_RACK" && capacity == 0 {
		return "You'll need a better cape rack to store capes of accomplishment."
	}
	return "Upgrade this furniture to store more sets."
}

// costumeStored returns the stored map for a hotspot key:
// item id -> amount.
func costumeStored(p *game.Player, hotspotKey string) map[int]int {
	out := map[int]int{}
	if p == nil {
		return out
	}
	raw, _ := p.GetAttribute(CostumeStorageAttribute).(map[string]any)
	if raw == nil {
		return out
	}
	hotspot, _ := raw[hotspotKey].(map[string]any)
	for key, value := range hotspot {
		id, err := strconv.Atoi(key)
		if err != nil {
			continue
		}
		if amount := numInt(value); amount > 0 {
			out[id] = amount
		}
	}
	return out
}

// setCostumeStored stores the stored map for a hotspot key.
func setCostumeStored(p *game.Player, hotspotKey string, stored map[int]int) {
	if p == nil {
		return
	}
	raw, _ := p.GetAttribute(CostumeStorageAttribute).(map[string]any)
	if raw == nil {
		raw = map[string]any{}
	}
	hotspot := map[string]any{}
	for id, amount := range stored {
		if amount > 0 {
			hotspot[itemKey(id)] = amount
		}
	}
	raw[hotspotKey] = hotspot
	p.SetAttribute(CostumeStorageAttribute, raw)
}

// costumeSetMembers returns a representative's set members,
// or just itself (Storage.Construction.js setOf).
func costumeSetMembers(representative int) []int {
	if members, ok := costumeSetMembersByRep[representative]; ok {
		return members
	}
	return []int{representative}
}

// costumeSetHasHood reports whether a set has a hood member
// (Storage.Construction.js depositSlot's cape-rack rule:
// the set counts only when some member's name includes
// "hood"). Without the cache the answer is false.
func costumeSetHasHood(representative int) bool {
	if plugin == nil || plugin.tables == nil || plugin.tables.defs == nil {
		return false
	}
	for _, id := range costumeSetMembers(representative) {
		if item := plugin.tables.defs.GetItem(id); item != nil {
			if strings.Contains(strings.ToLower(item.Name), "hood") {
				return true
			}
		}
	}
	return false
}

// costumeSetsUsed counts the distinct stored sets toward the
// limit (Storage.Construction.js depositSlot's used set: a
// set counts once, whatever its pieces; cape racks count
// only sets with a hood).
func costumeSetsUsed(hotspotKey string, stored map[int]int, allowed map[int]int) int {
	used := map[int]bool{}
	for id, amount := range stored {
		if amount <= 0 {
			continue
		}
		rep, ok := allowed[id]
		if !ok {
			continue
		}
		if hotspotKey == "CAPE_RACK" && !costumeSetHasHood(rep) {
			continue
		}
		used[rep] = true
	}
	return len(used)
}

// costumeSetCounted reports whether a set counts toward the
// limit (Storage.Construction.js depositSlot: cape racks
// count only sets with a hood).
func costumeSetCounted(hotspotKey string, rep int) bool {
	if hotspotKey != "CAPE_RACK" {
		return true
	}
	return costumeSetHasHood(rep)
}

// hasStoredSet reports whether any piece of a set is stored.
func hasStoredSet(stored map[int]int, allowed map[int]int, rep int) bool {
	for id, amount := range stored {
		if amount > 0 && allowed[id] == rep {
			return true
		}
	}
	return false
}

// playerModeName answers the player's ironman mode via the
// "ironman:mode" event (Storage.Construction.js playerMode:
// the event fills mode; unanswered it stays "none").
func (s *shared) playerModeName(p *game.Player) string {
	if s == nil || s.api == nil || p == nil {
		return "none"
	}
	req := map[string]any{"player": p, "mode": "none"}
	s.api.EmitCustomEvent("ironman:mode", req)
	mode, _ := req["mode"].(string)
	return mode
}

// depositCostume stores the item in an inventory slot into
// a costume store (Storage.Construction.js depositSlot). It
// returns "stored", "wrong", "limit" or "refused".
func (s *shared) depositCostume(p *game.Player, hotspotKey, buildableKey string, slot int, owner bool) string {
	if p == nil || !owner {
		return "refused"
	}
	inv := p.Inventory()
	if inv == nil {
		return "refused"
	}
	item := inv.ItemAt(slot)
	if item.ID() <= 0 || item.Amount() < 1 {
		return "refused"
	}
	allowed, ok := costumeAllowed[hotspotKey]
	if !ok {
		return "refused"
	}
	rep, ok := allowed[item.ID()]
	if !ok {
		return "wrong"
	}
	stored := costumeStored(p, hotspotKey)
	if s.playerModeName(p) == "ultimate" {
		if stored[item.ID()] > 0 {
			return "refused"
		}
		used := costumeSetsUsed(hotspotKey, stored, allowed)
		if costumeSetCounted(hotspotKey, rep) && !hasStoredSet(stored, allowed, rep) && used >= costumeCapacity(hotspotKey, buildableKey) {
			return "limit"
		}
		stored[item.ID()] = 1
		inv.DeleteAtSlot(slot, 1, false)
		inv.RefreshItems()
		setCostumeStored(p, hotspotKey, stored)
		return "stored"
	}
	used := costumeSetsUsed(hotspotKey, stored, allowed)
	if costumeSetCounted(hotspotKey, rep) && !hasStoredSet(stored, allowed, rep) && used >= costumeCapacity(hotspotKey, buildableKey) {
		return "limit"
	}
	amount := item.Amount()
	stored[item.ID()] += amount
	inv.DeleteAtSlot(slot, amount, true)
	setCostumeStored(p, hotspotKey, stored)
	return "stored"
}

// withdrawCostume takes one stored item id into the
// inventory (Storage.Construction.js withdrawHouseItem).
// It reports whether anything was taken.
func (s *shared) withdrawCostume(p *game.Player, hotspotKey string, itemID int, owner bool) bool {
	if p == nil || !owner {
		return false
	}
	stored := costumeStored(p, hotspotKey)
	if stored[itemID] <= 0 {
		return false
	}
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	if s.playerModeName(p) == "ultimate" {
		return s.withdrawCostumeUltimate(p, hotspotKey, itemID, stored)
	}
	if !costumeFits(p, itemID) {
		p.SendMessage("Your inventory is too full to take it.")
		return false
	}
	before := inv.GetAmount(itemID)
	inv.Adds(itemID, 1)
	if inv.GetAmount(itemID) != before+1 {
		return false
	}
	inv.RefreshItems()
	stored[itemID]--
	setCostumeStored(p, hotspotKey, stored)
	return true
}

// withdrawCostumeUltimate withdraws a whole set for an
// Ultimate (Storage.Construction.js withdrawHouseItem's
// Ultimate branch: the complete set comes out whole or not
// at all).
func (s *shared) withdrawCostumeUltimate(p *game.Player, hotspotKey string, itemID int, stored map[int]int) bool {
	allowed := costumeAllowed[hotspotKey]
	rep, ok := allowed[itemID]
	if !ok {
		return false
	}
	members := costumeSetMembers(rep)
	if len(members) == 1 {
		return s.withdrawCostumeSingle(p, hotspotKey, itemID, stored)
	}
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for _, member := range members {
		if stored[member] <= 0 {
			p.SendMessage("You need the complete set to withdraw it.")
			return false
		}
	}
	if inv.GetFreeSlots() < len(members) {
		p.SendMessage("Not enough space in your inventory.")
		return false
	}
	for _, member := range members {
		inv.Adds(member, 1)
	}
	for _, member := range members {
		stored[member]--
	}
	inv.RefreshItems()
	setCostumeStored(p, hotspotKey, stored)
	return true
}

// withdrawCostumeSingle withdraws one item for an Ultimate
// whose set is a single piece.
func (s *shared) withdrawCostumeSingle(p *game.Player, hotspotKey string, itemID int, stored map[int]int) bool {
	inv := p.Inventory()
	if inv == nil || !costumeFits(p, itemID) {
		p.SendMessage("Your inventory is too full to take it.")
		return false
	}
	before := inv.GetAmount(itemID)
	inv.Adds(itemID, 1)
	if inv.GetAmount(itemID) != before+1 {
		return false
	}
	inv.RefreshItems()
	stored[itemID]--
	setCostumeStored(p, hotspotKey, stored)
	return true
}

// costumeFits reports whether an item fits in the inventory
// (Storage.Construction.js fits: a free slot, or a stackable
// item already held).
func costumeFits(p *game.Player, itemID int) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	if inv.GetFreeSlots() > 0 {
		return true
	}
	if defs := p.ItemDefinitions(); defs != nil && defs.IsStackable(itemID) {
		return inv.Contains(itemID)
	}
	return false
}

// withdrawCostumeRow withdraws one of every stored piece of
// a set (Storage.Construction.js withdrawRow).
func (s *shared) withdrawCostumeRow(p *game.Player, hotspotKey string, representative int, owner bool) bool {
	if p == nil || !owner {
		return false
	}
	allowed := costumeAllowed[hotspotKey]
	stored := costumeStored(p, hotspotKey)
	var ids []int
	for id, amount := range stored {
		if amount > 0 && allowed[id] == representative {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return false
	}
	if s.playerModeName(p) == "ultimate" || (len(ids) == 1 && len(costumeSetMembers(representative)) == 1) {
		return s.withdrawCostume(p, hotspotKey, ids[0], owner)
	}
	taken := false
	for _, id := range ids {
		if costumeFits(p, id) && s.withdrawCostume(p, hotspotKey, id, owner) {
			taken = true
		}
	}
	if !taken {
		p.SendMessage("You don't have enough inventory space to take anything.")
	}
	return taken
}

// reportCostumeDeposit sends the deposit refusal line
// (Storage.Construction.js reportStore).
func reportCostumeDeposit(p *game.Player, hotspotKey, buildableKey, result string) {
	if p == nil {
		return
	}
	switch result {
	case "wrong":
		p.SendMessage("That item does not belong in here.")
	case "limit":
		p.SendMessage(costumeLimitMessage(hotspotKey, costumeCapacity(hotspotKey, buildableKey)))
	case "refused":
		p.SendMessage("You cannot store that item here.")
	}
}

// ---------------------------------------------------------------------------
// Costume interface (poh_costumes, Storage.Construction.js
// onObjectInteraction storage interfaces)
// ---------------------------------------------------------------------------

// costumeInterfaceIDs are the poh_costumes pieces
// (Storage.Construction.js onObjectInteraction's interface
// constants), resolved at register.
type costumeInterfaceIDs struct {
	main       int
	side       int
	tierList   int
	mode       int
	depositAll int
	rows       int
}

// costumeIDs holds the resolved costume-interface ids.
var costumeIDs costumeInterfaceIDs

// costumeVarpTiers is the varp the treasure-chest tiers
// live on (Storage.Construction.js TIERS_VARP), resolved
// at register.
var costumeVarpTiers int

// costumeVarbitMode is the varbit the deposit mode lives on
// (Storage.Construction.js MODE_VARBIT), resolved at
// register.
var costumeVarbitMode int

// costumeRowsEnum returns a hotspot's row enum for a tier
// (Storage.Construction.js numericEnum per tier).
func costumeRowsEnum(hotspotKey string, tier int) int {
	enums := costumeStorageEnums[hotspotKey]
	if len(enums) == 0 {
		return 0
	}
	if hotspotKey == "TREASURE_CHEST" && tier >= 1 && tier <= len(enums) {
		return enums[tier-1]
	}
	return enums[0]
}

// costumeOpen is one player's open costume interface.
type costumeOpen struct {
	hotspotKey   string
	buildableKey string
	tier         int
	owner        bool
	furnitureKey string
	locID        int
	locX         int
	locY         int
	locLevel     int
}

// costumeOpenFor is the open interface per player.
var costumeOpenFor = map[*game.Player]*costumeOpen{}

// costumeOpenForKey returns a player's open costume
// interface for a hotspot key.
func costumeOpenForKey(p *game.Player, hotspotKey string) *costumeOpen {
	state, ok := costumeOpenFor[p]
	if !ok || state == nil || state.hotspotKey != hotspotKey {
		return nil
	}
	return state
}

// costumeDepositRun is one deposit-all run's state
// (Storage.Construction.js depositAll's run).
type costumeDepositRun struct {
	tried   map[int]bool
	stored  bool
	limited bool
	idle    int
	done    bool
}

// openCostumeInterface opens the costume interface
// (Storage.Construction.js openStorageInterface). The
// interface is CS2-driven in TS (init script 3532); Go
// drives it with explicit frames, and the rows it shows
// are the representatives of the hotspot's row enum.
func (s *shared) openCostumeInterface(p *game.Player, state *costumeOpen, reset bool) {
	if p == nil || state == nil || p.Session == nil {
		return
	}
	ids := costumeIDs
	if ids.main == 0 {
		return
	}
	sender, ok := p.Session.(storageInterfaceSender)
	if !ok {
		return
	}
	inv := p.Inventory()
	if inv == nil {
		return
	}
	costumeOpenFor[p] = state
	if costumeVarpTiers > 0 {
		if state.hotspotKey == "TREASURE_CHEST" {
			sender.SendConfig(costumeVarpTiers, chestTiers(state.buildableKey)-1)
		} else {
			sender.SendConfig(costumeVarpTiers, -1)
		}
	}
	mode := 0
	if numInt(p.GetAttribute(CostumeStorageModeAttribute)) == 1 {
		mode = 1
	}
	if costumeVarbitMode > 0 {
		sendVarbit(p, costumeVarbitMode, mode)
	}
	sender.SendInterface(ids.main)
	if state.owner && ids.side != 0 {
		sender.SendSubInterface(costumeSideModal, ids.side, 0)
	}
	enumID := costumeRowsEnum(state.hotspotKey, state.tier)
	sender.SendInterfaceScript(3532, game.ClientScriptInt(enumID),
		game.ClientScriptInt(boolToInt(state.owner)), game.ClientScriptInt(boolToInt(reset)))
	rows := costumeEnumValues[enumID]
	if len(rows) == 0 {
		rows = s.costumeRowReps(state.hotspotKey, state.tier)
	}
	_ = rows
}

// costumeRowReps returns a hotspot's row representatives
// for a tier (the enum order the interface shows).
func (s *shared) costumeRowReps(hotspotKey string, tier int) []int {
	return costumeEnumValues[costumeRowsEnum(hotspotKey, tier)]
}

// costumeSideModal is the modal the side panel opens on
// (Storage.Construction.js MODAL_TREASURE_CHEST = 12; the
// other hotspots use the same slot).
const costumeSideModal = 12

// costumeBuildableAt matches a furniture piece at a location
// to a buildable key (Storage.Construction.js buildableAt:
// the object's transformed id resolves to its buildable
// kind). Without Slice B's furniture identity the match is
// by location id only: the clicked loc id (or its transform
// kind) is matched against the Slice A buildables'
// ObjectIDs.
func (s *shared) costumeBuildableAt(locID int) (string, bool) {
	if plugin == nil || plugin.tables == nil {
		return "", false
	}
	kind := locID
	if plugin.tables.defs != nil {
		if obj := plugin.tables.defs.GetObject(locID); obj != nil && len(obj.Transforms) >= 5 && obj.Transforms[4] > 0 {
			kind = obj.Transforms[4]
		}
	}
	for key, buildable := range plugin.tables.BuildableByKey {
		for _, objectID := range buildable.ObjectIDs {
			if objectID == kind || objectID == locID {
				return key, true
			}
		}
	}
	return "", false
}

// buildableHotspot returns a buildable's hotspot key
// (Storage.Construction.js buildableAt: the hotspot key is
// the buildable's hotspot), from the Slice A hotspot list.
func buildableHotspot(buildableKey string) string {
	if plugin == nil || plugin.tables == nil {
		return ""
	}
	for _, hotspot := range plugin.tables.Hotspots {
		for _, kind := range hotspot.Buildables {
			if kind == buildableKey {
				return hotspot.Key
			}
		}
	}
	return ""
}

// openCostumeStorage opens a costume store from a furniture
// click (Storage.Construction.js onObjectInteraction's
// storage branch: the "Open" option opens the interface;
// "Search" opens it too when the player owns the house).
func (s *shared) openCostumeStorage(p *game.Player, locID, x, y, level int, owner bool) bool {
	hotspotKey := ""
	buildableKey := ""
	if key, ok := s.costumeBuildableAt(locID); ok {
		buildableKey = key
		hotspotKey = buildableHotspot(key)
	}
	if hotspotKey == "" {
		return false
	}
	state := &costumeOpen{
		hotspotKey:   hotspotKey,
		buildableKey: buildableKey,
		tier:         1,
		owner:        owner,
		locID:        locID,
		locX:         x,
		locY:         y,
		locLevel:     level,
	}
	s.openCostumeInterface(p, state, true)
	return true
}

// costumeItemsClick handles the items panel clicks
// (Storage.Construction.js onItemsInterfaceAction: slot is
// the item's slot in the shown set; op 1 stores it, op 2
// stores the whole set).
func (s *shared) costumeItemsClick(p *game.Player, event *plugins.InterfaceActionClickEvent) bool {
	if p == nil || event == nil {
		return false
	}
	state, ok := costumeOpenFor[p]
	if !ok || state == nil {
		return false
	}
	switch event.Option {
	case "Store":
		inv := p.Inventory()
		if inv == nil {
			return false
		}
		result := s.depositCostume(p, state.hotspotKey, state.buildableKey, event.Slot, state.owner)
		if result != "stored" {
			reportCostumeDeposit(p, state.hotspotKey, state.buildableKey, result)
		}
		return true
	case "Store-set":
		s.withdrawCostumeRow(p, state.hotspotKey, event.ItemID, state.owner)
		return true
	}
	return false
}

// costumeRowRepresentative maps an interface component to
// its representative (Storage.Construction.js the row's
// representative id: 44 components per row).
func costumeRowRepresentative(state *costumeOpen, component int) int {
	rows := costumeEnumValues[costumeRowsEnum(state.hotspotKey, state.tier)]
	if component < 0 || len(rows) == 0 {
		return 0
	}
	row := component / 44
	if row >= len(rows) {
		return 0
	}
	return rows[row]
}

// costumeExamineName returns the examine name for a stored
// item (Storage.Construction.js examine).
func costumeExamineName(itemID int) string {
	if plugin == nil || plugin.tables == nil || plugin.tables.defs == nil {
		return "item " + strconv.Itoa(itemID)
	}
	if item := plugin.tables.defs.GetItem(itemID); item != nil {
		return item.Name
	}
	return "item " + strconv.Itoa(itemID)
}

// costumeSideClick handles the side panel clicks
// (Storage.Construction.js onSideInterfaceAction: tier
// picker and mode toggle).
func (s *shared) costumeSideClick(p *game.Player, event *plugins.InterfaceActionClickEvent) bool {
	if p == nil || event == nil {
		return false
	}
	state, ok := costumeOpenFor[p]
	if !ok || state == nil {
		return false
	}
	if state.hotspotKey == "TREASURE_CHEST" && event.ButtonID == costumeIDs.tierList {
		tiers := chestTiers(state.buildableKey)
		options := make([]string, 0, tiers)
		for i := 0; i < tiers; i++ {
			options = append(options, costumeTierNames[i])
		}
		s.servantMenu(p, "Choose a tier", options, func(choice int) {
			if choice >= 1 && choice <= tiers {
				state.tier = choice
				s.openCostumeInterface(p, state, true)
			}
		})
		return true
	}
	if event.ButtonID == costumeIDs.mode {
		mode := 0
		if numInt(p.GetAttribute(CostumeStorageModeAttribute)) == 0 {
			mode = 1
		}
		p.SetAttribute(CostumeStorageModeAttribute, mode)
		if costumeVarbitMode > 0 {
			sendVarbit(p, costumeVarbitMode, mode)
		}
		return true
	}
	if event.ButtonID == costumeIDs.depositAll {
		s.depositAllCostume(p, state)
		return true
	}
	return false
}

// costumeTierClick picks a treasure-chest tier
// (Storage.Construction.js tierList).
func (s *shared) costumeTierClick(p *game.Player, state *costumeOpen, tier int) {
	if p == nil || state == nil {
		return
	}
	if state.hotspotKey != "TREASURE_CHEST" {
		return
	}
	if tier < 1 || tier > chestTiers(state.buildableKey) {
		return
	}
	state.tier = tier
	s.openCostumeInterface(p, state, true)
}

// costumeModeClick toggles the deposit mode
// (Storage.Construction.js mode).
func (s *shared) costumeModeClick(p *game.Player) {
	if p == nil {
		return
	}
	mode := 0
	if numInt(p.GetAttribute(CostumeStorageModeAttribute)) == 0 {
		mode = 1
	}
	p.SetAttribute(CostumeStorageModeAttribute, mode)
	if costumeVarbitMode > 0 {
		sendVarbit(p, costumeVarbitMode, mode)
	}
}

// costumeDepositAllClick starts a deposit-all run.
func (s *shared) costumeDepositAllClick(p *game.Player, state *costumeOpen) {
	if p == nil || state == nil {
		return
	}
	s.depositAllCostume(p, state)
}

// depositAllCostume deposits the inventory's storable items,
// up to four rows a tick (Storage.Construction.js
// depositAll: the interface closes for a "Searching..." box
// and comes back three ticks after the last batch; with
// nothing that belongs, the box says so two ticks in).
func (s *shared) depositAllCostume(p *game.Player, state *costumeOpen) {
	if p == nil || state == nil {
		return
	}
	delete(costumeOpenFor, p)
	run := &costumeDepositRun{tried: map[int]bool{}}
	run.stored, run.limited = s.depositCostumeBatch(p, state, run.tried)
	tm := s.taskManager()
	if tm == nil {
		// Without a task manager, one batch now and the
		// interface back at once.
		if run.stored {
			s.openCostumeInterface(p, state, false)
		} else {
			p.SendMessage("Your items do not belong in here.")
		}
		return
	}
	tm.Schedule(game.NewTask(1, func(cycle int64) bool {
		if run.done {
			return true
		}
		if run.stored {
			if more, hitLimit := s.depositCostumeBatch(p, state, run.tried); more {
				run.idle = 0
				run.limited = run.limited || hitLimit
				return false
			}
		}
		run.idle++
		if run.stored || run.limited {
			if run.idle < 3 {
				return false
			}
			run.done = true
			s.openCostumeInterface(p, state, false)
			return true
		}
		if run.idle < 2 {
			return false
		}
		run.done = true
		p.SendMessage("Your items do not belong in here.")
		return true
	}))
}

// depositCostumeBatch deposits one tick's rows (up to four)
// (Storage.Construction.js depositBatch). It reports
// whether any row went in, and whether a row hit the limit.
func (s *shared) depositCostumeBatch(p *game.Player, state *costumeOpen, tried map[int]bool) (bool, bool) {
	allowed := costumeAllowed[state.hotspotKey]
	if len(allowed) == 0 {
		return false, false
	}
	inv := p.Inventory()
	if inv == nil {
		return false, false
	}
	var slots []int
	for slot := 0; slot < 28 && len(slots) < 4; slot++ {
		if tried[slot] {
			continue
		}
		item := inv.ItemAt(slot)
		if item.ID() <= 0 || item.Amount() < 1 {
			continue
		}
		if _, ok := allowed[item.ID()]; !ok {
			continue
		}
		slots = append(slots, slot)
	}
	storedAny := false
	limited := false
	for _, slot := range slots {
		tried[slot] = true
		result := s.depositCostume(p, state.hotspotKey, state.buildableKey, slot, true)
		if result == "stored" {
			storedAny = true
		} else if result == "limit" {
			limited = true
			p.SendMessage(costumeLimitMessage(state.hotspotKey, costumeCapacity(state.hotspotKey, state.buildableKey)))
		}
	}
	if storedAny {
		inv.RefreshItems()
	}
	return storedAny, limited
}

// ---------------------------------------------------------------------------
// Tool stores (Workshop.Construction.js toolStores)
// ---------------------------------------------------------------------------

// toolStoreByLoc maps a tool-store rack's loc id to the
// tools it gives (Workshop.Construction.js toolStores:
// rack loc ids from workshopDoc, built at register).
var toolStoreByLoc = map[int][]string{}

// toolStoreTools are the tools a rack gives, in display
// order (Workshop.Construction.js toolStores).
var toolStoreTools = map[int][]string{}

// searchToolStore gives the player the rack's tools
// (Workshop.Construction.js toolStores: "Search" gives the
// tier's tools; the rack never runs out).
func (s *shared) searchToolStore(p *game.Player, locID int) bool {
	if p == nil {
		return false
	}
	tools, ok := toolStoreByLoc[locID]
	if !ok {
		return false
	}
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for _, name := range tools {
		id := resolveItemID(s.tables, "", name)
		if id <= 0 {
			continue
		}
		if !inv.Contains(id) {
			inv.Adds(id, 1)
		}
	}
	inv.RefreshItems()
	return true
}

// toolName returns a tool's display name from the cache,
// or the raw name as a fallback.
func toolName(itemID int) string {
	if plugin == nil || plugin.tables == nil || plugin.tables.defs == nil {
		return "tool " + strconv.Itoa(itemID)
	}
	if item := plugin.tables.defs.GetItem(itemID); item != nil {
		return item.Name
	}
	return "tool " + strconv.Itoa(itemID)
}

// ---------------------------------------------------------------------------
// Registration
// ---------------------------------------------------------------------------

// registerStorage registers the storage unit:
// the "storage:amount" / "storage:take" answerers, the
// "construction:materials" consumer, the plank-sack item
// actions, the tool-store racks, the costume furniture,
// and the costume interface buttons.
//
// The registration contract is: this method does nothing
// but register on the given api. The coordinator wires it
// into register() at merge.
func (s *shared) registerStorage(api *plugins.Api) {
	if api == nil {
		return
	}
	if plugin != nil && plugin.tables != nil {
		s.resolveStorageIDs()
		s.resolveCostumeIDs()
		s.buildCostumeAllowed()
	}
	api.PersistAttribute(PlankSackAttribute, nil)
	api.PersistAttribute(CostumeStorageAttribute, nil)
	api.PersistAttribute(CostumeStorageModeAttribute, nil)
	api.OnCustomEvent("storage:amount", s.onStorageAmount)
	api.OnCustomEvent("storage:take", s.onStorageTake)
	api.OnCustomEvent("construction:materials", s.onConstructionMaterials)
	api.OnCustomEvent("construction:costume-retrieve", s.costumeRetrieve207)
	api.OnItemActionNamed("Plank sack", map[string]plugins.ItemActionHandler{
		"Fill":  func(event *plugins.PluginItemActionEvent) bool { return s.plankSackAction(event) },
		"Check": func(event *plugins.PluginItemActionEvent) bool { return s.plankSackAction(event) },
		"Empty": func(event *plugins.PluginItemActionEvent) bool { return s.plankSackAction(event) },
	}, nil)
	api.OnObjectInteractionNamed("Tools", map[string]plugins.ObjectInteractionHandler{
		"Search": func(event *plugins.ObjectInteractionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			return s.searchToolStore(event.Player, event.ObjectID)
		},
	})
	api.OnObjectInteractionNamed("Magic wardrobe", map[string]plugins.ObjectInteractionHandler{
		"Open": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
		"Search": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
	})
	api.OnObjectInteractionNamed("Armour case", map[string]plugins.ObjectInteractionHandler{
		"Open": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
		"Search": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
	})
	api.OnObjectInteractionNamed("Fancy dress box", map[string]plugins.ObjectInteractionHandler{
		"Open": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
		"Search": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
	})
	api.OnObjectInteractionNamed("Cape rack", map[string]plugins.ObjectInteractionHandler{
		"Open": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
		"Search": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
	})
	api.OnObjectInteractionNamed("Treasure chest", map[string]plugins.ObjectInteractionHandler{
		"Open": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
		"Search": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
	})
	api.OnObjectInteractionNamed("Toy box", map[string]plugins.ObjectInteractionHandler{
		"Open": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
		"Search": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCostumeStorage(event.Player, event.ObjectID, event.Location.X, event.Location.Y, event.Location.Z, true)
		},
	})
	if costumeIDs.main > 0 {
		api.OnInterfaceActionButton([]int{costumeIDs.main}, func(event *plugins.InterfaceActionClickEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			return s.costumeItemsClick(event.Player, event)
		})
	}
	if costumeIDs.side > 0 {
		api.OnInterfaceActionButton([]int{costumeIDs.side}, func(event *plugins.InterfaceActionClickEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			return s.costumeSideClick(event.Player, event)
		})
	}
}

// resolveStorageIDs resolves the plank sack's item id and
// per-plank varbits, and the tool-store rack loc ids
// (PlankSack.StorageItems.js + Workshop.Construction.js
// toolStores).
func (s *shared) resolveStorageIDs() {
	if plugin == nil || plugin.tables == nil || plugin.tables.defs == nil {
		return
	}
	defs := plugin.tables.defs
	plankSackItemID = resolveItemID(s.tables, "plank_sack", "Plank sack")
	plankVarbitNames := []string{
		"plank_sack_plank", "plank_sack_oak", "plank_sack_teak",
		"plank_sack_mahogany", "plank_sack_camphor",
		"plank_sack_ironwood", "plank_sack_rosewood",
	}
	plankNames := []string{
		"Plank", "Oak plank", "Teak plank", "Mahogany plank",
		"Camphor plank", "Ironwood plank", "Rosewood plank",
	}
	plankGamevals := []string{
		"plank", "plank_oak", "plank_teak", "plank_mahogany",
		"plank_camphor", "plank_ironwood", "plank_rosewood",
	}
	plankSackPlankIDs = nil
	for i, name := range plankVarbitNames {
		id := resolveItemID(s.tables, plankGamevals[i], plankNames[i])
		if id > 0 {
			plankSackPlankIDs = append(plankSackPlankIDs, id)
		}
		varbit, ok, err := defs.GetVarbitId(name)
		if err != nil || !ok || varbit <= 0 {
			continue
		}
		if id > 0 {
			plankSackVarbits[id] = varbit
		}
	}
	toolStoreByLoc = map[int][]string{}
	toolStoreTools = map[int][]string{}
	// ToolStores is keyed by rack loc id already
	// (workshopDoc, transcribed from workshop.json).
	for locID, tools := range workshopDoc.ToolStores {
		toolStoreByLoc[locID] = tools
		toolStoreTools[locID] = tools
	}
}

// resolveItemID resolves an item id by gameval first, then
// by display name (the Slice A tables' itemsByName map).
// A missing id resolves to 0.
func resolveItemID(tables *Tables, gameval, displayName string) int {
	if tables == nil || tables.defs == nil {
		return 0
	}
	if gameval != "" {
		if id, ok, err := tables.defs.GetObjId(gameval); err == nil && ok && id > 0 {
			return id
		}
	}
	if displayName != "" {
		if id, ok := tables.itemsByName[strings.ToLower(displayName)]; ok {
			return id
		}
	}
	return 0
}

// resolveCostumeIDs resolves the costume interface's ids
// (Storage.Construction.js onObjectInteraction's interface
// constants) and builds the allowed-item maps.
func (s *shared) resolveCostumeIDs() {
	if plugin == nil || plugin.tables == nil || plugin.tables.defs == nil {
		return
	}
	defs := plugin.tables.defs
	interfaceID := func(gameval string) int {
		id, ok, err := defs.GetInterfaceId(gameval)
		if err != nil || !ok {
			return 0
		}
		return id
	}
	componentID := func(gameval string) int {
		id, ok, err := defs.GetComponentId(gameval)
		if err != nil || !ok {
			return 0
		}
		return id
	}
	varbitID := func(gameval string) int {
		id, ok, err := defs.GetVarbitId(gameval)
		if err != nil || !ok {
			return 0
		}
		return id
	}
	varpID := func(gameval string) int {
		id, ok, err := defs.GetVarpId(gameval)
		if err != nil || !ok {
			return 0
		}
		return id
	}
	costumeIDs = costumeInterfaceIDs{
		main:       interfaceID("poh_costumes"),
		side:       componentID("poh_costumes_side"),
		tierList:   componentID("poh_costumes_tier_list"),
		mode:       componentID("poh_costumes_mode"),
		depositAll: componentID("poh_costumes_deposit_all"),
		rows:       componentID("poh_costumes_rows"),
	}
	costumeVarpTiers = varpID("costume_tiers")
	costumeVarbitMode = varbitID("costume_mode")
}

// buildCostumeAllowed builds the allowed-item maps from the
// cache enums (Storage.Construction.js storageItems: per
// hotspot enum, each representative's set members plus its
// alternates). Enum values are read in key order for
// determinism (the row order the interface shows).
func (s *shared) buildCostumeAllowed() {
	if plugin == nil || plugin.tables == nil || plugin.tables.defs == nil {
		return
	}
	defs := plugin.tables.defs
	enumValues := func(id int) []int {
		values, err := defs.GetEnumValues(id)
		if err != nil {
			return nil
		}
		keys := make([]int, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		sortInts(keys)
		var out []int
		for _, key := range keys {
			if n, ok := toInt(values[key]); ok {
				out = append(out, n)
			}
		}
		return out
	}
	membersByRep := map[int][]int{}
	if members, err := defs.GetEnumValues(costumeSetMembersEnum); err == nil {
		for rep, value := range members {
			if enumID, ok := toInt(value); ok {
				membersByRep[rep] = enumValues(enumID)
			}
		}
	}
	costumeSetMembersByRep = membersByRep
	alternates := map[int]int{}
	if alt, err := defs.GetEnumValues(costumeAlternatesEnum); err == nil {
		for key, value := range alt {
			if v, ok := toInt(value); ok {
				alternates[key] = v
			}
		}
	}
	alternateSets := map[int][]int{}
	if alt, err := defs.GetEnumValues(costumeAlternateSetsEnum); err == nil {
		for key, value := range alt {
			if enumID, ok := toInt(value); ok {
				alternateSets[key] = enumValues(enumID)
			}
		}
	}
	for hotspotKey, enums := range costumeStorageEnums {
		allowed := map[int]int{}
		for _, enumID := range enums {
			for _, rep := range enumValues(enumID) {
				set, ok := membersByRep[rep]
				if !ok {
					set = []int{rep}
				}
				costumeEnumValues[enumID] = append(costumeEnumValues[enumID], rep)
				for _, id := range set {
					allowed[id] = rep
					if alt, ok := alternates[id]; ok {
						allowed[alt] = rep
					}
					for _, altID := range alternateSets[id] {
						allowed[altID] = rep
					}
				}
			}
		}
		costumeAllowed[hotspotKey] = allowed
	}
}

// sortInts sorts ints in place.
func sortInts(values []int) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// boolToInt renders a bool as 0/1.
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// storageInterfaceSender is the session's interface-send port
// for the costume storage interface (the farming seams.go
// precedent). It is separate from house.go's interfaceSender:
// this one carries SendConfig / SendInventory /
// SendInterfaceScript, which the house interface does not.
type storageInterfaceSender interface {
	SendInterfaceRemoval()
	SendInventory(id, capacity int, slots []protocol.ItemSlot)
	SendConfig(varp, value int)
	SendInterface(id int)
	SendSubInterface(modal, id, level int)
	SendInterfaceScript(scriptID int, args ...game.ClientScriptArg)
}

// sendVarbit lives in servants.go.
