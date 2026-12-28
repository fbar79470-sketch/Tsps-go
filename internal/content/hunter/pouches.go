package hunter

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// HunterPouches.StorageItems.js — the Hunters' Guild meat
// and fur pouches. Citations are line numbers in
// HunterPouches.StorageItems.js; the accepted-item names
// are transcribed from data/storage-items.json
// (hunterMeat / hunterFur rows). Only the Common helpers
// HunterPouches needs are ported here, as unexported
// helpers on the pouch kinds.
//
// The pouch store is a per-player attribute, following the
// Common attributeOf shape: `storage-items:<key>`, a
// map[string]int of item id -> amount (the farming
// storedMap shape). Every pouch of a kind shares one
// store, so the largest one carried sets the room; the
// store is cleared lazily when the player owns no pouch
// of the kind anywhere (the Common.destroyed semantics —
// there is no destroy-item:prompt custom event in Go, so
// the prompt itself is a residual; see the report).

// Pouch constants (HunterPouches.StorageItems.js:17-20, 25-33).
const (
	pouchDepositSound   = 2285
	pouchDestroyWarning = "If you destroy this item, you will lose all contents stored within."
)

var _ = pouchDestroyWarning // the warning has no Go destroy-item:prompt event to ride; see the report.

// pouchTier is one pouch tier (HunterPouches KINDS, :36-63).
type pouchTier struct {
	names []string // closed, open
	pair  []string // closed, open gamevals
	holds int
}

// pouchKind is one pouch family (HunterPouches KINDS, :36-63).
type pouchKind struct {
	key                string
	noun               string
	plural             string
	acceptedNames      []string
	tiers              []pouchTier
	emptiesToInventory bool
}

func (k *pouchKind) attribute() string { return "storage-items:" + k.key }

func (k *pouchKind) names() []string {
	var out []string
	for _, tier := range k.tiers {
		out = append(out, tier.names...)
	}
	return out
}

func (k *pouchKind) openNames() []string {
	var out []string
	for _, tier := range k.tiers {
		out = append(out, tier.names[1])
	}
	return out
}

var pouchKinds = []*pouchKind{
	{
		key: "meat-pouch", noun: "meat", plural: "meats",
		acceptedNames: []string{
			"Raw wild kebbit", "Raw larupia", "Raw barb-tailed kebbit", "Raw graahk",
			"Raw kyatt", "Raw pyre fox", "Raw sunlight antelope", "Raw dashing kebbit",
			"Raw moonlight antelope",
		},
		tiers: []pouchTier{
			{names: []string{"Small meat pouch", "Small meat pouch (open)"}, pair: []string{"hg_meatpouch_small", "hg_meatpouch_small_open"}, holds: 14},
			{names: []string{"Large meat pouch", "Large meat pouch (open)"}, pair: []string{"hg_meatpouch_large", "hg_meatpouch_large_open"}, holds: 28},
		},
		emptiesToInventory: true,
	},
	{
		key: "fur-pouch", noun: "fur", plural: "furs",
		acceptedNames: []string{
			"Larupia fur", "Graahk fur", "Kyatt fur", "Dark kebbit fur", "Polar kebbit fur",
			"Feldip weasel fur", "Common kebbit fur", "Spotted kebbit fur", "Desert devil fur",
			"Dashing kebbit fur", "Fox fur", "Moonlight antelope fur", "Sunlight antelope fur",
			"Wyrmscraig goat fur",
		},
		tiers: []pouchTier{
			{names: []string{"Small fur pouch", "Small fur pouch (open)"}, pair: []string{"hg_furpouch_small", "hg_furpouch_small_open"}, holds: 14},
			{names: []string{"Medium fur pouch", "Medium fur pouch (open)"}, pair: []string{"hg_furpouch_med", "hg_furpouch_med_open"}, holds: 21},
			{names: []string{"Large fur pouch", "Large fur pouch (open)"}, pair: []string{"hg_furpouch_large", "hg_furpouch_large_open"}, holds: 28},
		},
		emptiesToInventory: false,
	},
}

// pouchGuildTopFloor is the Hunters' Guild top floor
// (HunterPouches.StorageItems.js:25-33).
var pouchGuildTopFloor = struct{ minX, maxX, minY, maxY, z int }{1552, 1564, 3033, 3053, 2}

// --- name / id resolution ---

// pouchNameIndexTables / pouchNameIndex cache the
// display-name -> item-id index for the loaded tables (the
// farming itemsByName shape, built lazily here because the
// Hunter Tables carry no name index).
var pouchNameIndexTables *Tables
var pouchNameIndex map[string]int

// pouchItemIDByName resolves an item id by display name, or
// -1 (Common.StorageItems.js idsOf / itemIdsByName).
func (s *shared) pouchItemIDByName(name string) int {
	if !s.tablesOK() || s.tables.defs == nil || name == "" {
		return -1
	}
	if pouchNameIndexTables != s.tables || pouchNameIndex == nil {
		pouchNameIndexTables = s.tables
		pouchNameIndex = map[string]int{}
		for id := 0; id < s.tables.defs.GetCounts().Items; id++ {
			if def := s.tables.defs.GetItem(id); def != nil && def.Name != "" {
				if _, ok := pouchNameIndex[strings.ToLower(def.Name)]; !ok {
					pouchNameIndex[strings.ToLower(def.Name)] = id
				}
			}
		}
	}
	if id, ok := pouchNameIndex[strings.ToLower(name)]; ok {
		return id
	}
	return -1
}

// pouchAcceptedIDs answers the kind's accepted item ids.
func (s *shared) pouchAcceptedIDs(kind *pouchKind) map[int]bool {
	out := map[int]bool{}
	for _, name := range kind.acceptedNames {
		if id := s.pouchItemIDByName(name); id > 0 {
			out[id] = true
		}
	}
	return out
}

// pouchIDs answers every item id of the kind's tiers (both
// copies), resolved through the pair gamevals.
func (s *shared) pouchIDs(kind *pouchKind) []int {
	var out []int
	if !s.tablesOK() || s.tables.defs == nil {
		return out
	}
	for _, tier := range kind.tiers {
		for _, gv := range tier.pair {
			if id, ok, _ := s.tables.defs.GetObjId(gv); ok && id > 0 {
				out = append(out, id)
			}
		}
	}
	return out
}

// pouchNameOf answers an item id's display name.
func (s *shared) pouchNameOf(id int) string {
	if !s.tablesOK() {
		return ""
	}
	return s.tables.itemName(id)
}

// --- contents (Common.StorageItems.js contents / setContents) ---

// pouchContents reads the kind's stored entries, in
// insertion order (Common.contents, :141-149). When the
// player owns no pouch of the kind anywhere, the store is
// cleared first (Common.destroyed, :253-257).
func (s *shared) pouchContents(p *game.Player, kind *pouchKind) []itemAmount {
	if p == nil {
		return nil
	}
	if !s.pouchOwns(p, kind) {
		s.pouchSetContents(p, kind, nil)
		return nil
	}
	saved := p.GetAttribute(kind.attribute())
	m, ok := saved.(map[string]int)
	if !ok {
		return nil
	}
	out := []itemAmount{}
	// Deterministic order: id order (the Common order is
	// insertion order; the attribute map has none).
	ids := []int{}
	for k := range m {
		if id, err := strconv.Atoi(k); err == nil && m[k] > 0 {
			ids = append(ids, id)
		}
	}
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			if ids[j] < ids[i] {
				ids[i], ids[j] = ids[j], ids[i]
			}
		}
	}
	for _, id := range ids {
		out = append(out, itemAmount{ID: id, Amount: m[strconv.Itoa(id)]})
	}
	return out
}

func (s *shared) pouchSetContents(p *game.Player, kind *pouchKind, entries []itemAmount) {
	if p == nil {
		return
	}
	if len(entries) == 0 {
		p.SetAttribute(kind.attribute(), nil)
		return
	}
	m := map[string]int{}
	for _, e := range entries {
		if e.Amount > 0 {
			m[strconv.Itoa(e.ID)] = e.Amount
		}
	}
	p.SetAttribute(kind.attribute(), m)
}

// pouchTotal answers the stored total (Common.total, :157-159).
func (s *shared) pouchTotal(p *game.Player, kind *pouchKind) int {
	total := 0
	for _, e := range s.pouchContents(p, kind) {
		total += e.Amount
	}
	return total
}

// pouchOwns reports whether the player owns a pouch of the
// kind anywhere: carried or banked (Common.owns, :113-122).
func (s *shared) pouchOwns(p *game.Player, kind *pouchKind) bool {
	ids := map[int]bool{}
	for _, id := range s.pouchIDs(kind) {
		ids[id] = true
	}
	for _, item := range p.Inventory().GetValidItems() {
		if ids[item.ID()] {
			return true
		}
	}
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if bank := p.Bank(tab); bank != nil {
			for _, item := range bank.GetValidItems() {
				if ids[item.ID()] {
					return true
				}
			}
		}
	}
	return false
}

// pouchCarried answers the kind's pouches the player
// carries (Common.carried, :106-110).
func (s *shared) pouchCarried(p *game.Player, kind *pouchKind) []game.Item {
	names := map[string]bool{}
	for _, name := range kind.names() {
		names[name] = true
	}
	var out []game.Item
	for _, item := range p.Inventory().GetValidItems() {
		if names[s.pouchNameOf(item.ID())] {
			out = append(out, item)
		}
	}
	return out
}

// pouchCapacity is the largest carried pouch's room
// (HunterPouches capacity, :74-77); 0 with none carried.
func (s *shared) pouchCapacity(p *game.Player, kind *pouchKind) int {
	carried := map[string]bool{}
	for _, item := range s.pouchCarried(p, kind) {
		carried[s.pouchNameOf(item.ID())] = true
	}
	room := 0
	for _, tier := range kind.tiers {
		for _, name := range tier.names {
			if carried[name] && tier.holds > room {
				room = tier.holds
			}
		}
	}
	return room
}

// pouchHasOpen reports whether the player carries an open
// pouch of the kind (Common.hasOpen, :116-118).
func (s *shared) pouchHasOpen(p *game.Player, kind *pouchKind) bool {
	open := map[string]bool{}
	for _, name := range kind.openNames() {
		open[name] = true
	}
	for _, item := range s.pouchCarried(p, kind) {
		if open[s.pouchNameOf(item.ID())] {
			return true
		}
	}
	return false
}

// pouchRoom answers how many more of an item fit
// (HunterPouches family.room, :86).
func (s *shared) pouchRoom(p *game.Player, kind *pouchKind) int {
	return s.pouchCapacity(p, kind) - s.pouchTotal(p, kind)
}

// pouchStore adds up to amount of id; returns how many went
// in (Common.store, :168-179).
func (s *shared) pouchStore(p *game.Player, kind *pouchKind, id, amount int) int {
	if !s.pouchAcceptedIDs(kind)[id] {
		return 0
	}
	current := s.pouchContents(p, kind)
	moved := minInt(amount, s.pouchRoom(p, kind))
	if moved <= 0 {
		return 0
	}
	found := false
	for i := range current {
		if current[i].ID == id {
			current[i].Amount += moved
			found = true
		}
	}
	if !found {
		current = append(current, itemAmount{ID: id, Amount: moved})
	}
	s.pouchSetContents(p, kind, current)
	return moved
}

// pouchTake removes up to amount of id; returns how many
// came out (Common.take, :182-191).
func (s *shared) pouchTake(p *game.Player, kind *pouchKind, id, amount int) int {
	current := s.pouchContents(p, kind)
	taken := 0
	for i := range current {
		if current[i].ID != id {
			continue
		}
		taken = minInt(amount, current[i].Amount)
		current[i].Amount -= taken
	}
	if taken <= 0 {
		return 0
	}
	kept := []itemAmount{}
	for _, e := range current {
		if e.Amount > 0 {
			kept = append(kept, e)
		}
	}
	s.pouchSetContents(p, kind, kept)
	return taken
}

// pouchFillFrom moves every stack of id that fits from the
// inventory into the pouch (Common.fillFrom, :194-199).
func (s *shared) pouchFillFrom(p *game.Player, kind *pouchKind, id int) int {
	moved := s.pouchStore(p, kind, id, p.Inventory().GetAmount(id))
	if moved > 0 {
		p.Inventory().DeleteNumber(id, moved)
	}
	return moved
}

// --- registration ---

// registerPouches wires the pouch hooks
// (HunterPouches.StorageItems.js, bottom): the item actions
// per pouch name, the use-on-pouch item-on-item handler, and
// the storage:gather answerer. It is called from
// registerTraps (hunter.go's register() has no
// registerPouches call). The destroy-item:prompt custom
// event does not exist in Go (no Go handler or emitter
// mentions it), so the destroy warning is a residual — see
// the report.
func (s *shared) registerPouches(api *plugins.Api) {
	for _, kind := range pouchKinds {
		k := kind
		api.PersistAttribute(k.attribute())
		for _, name := range k.names() {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Fill":  func(event *plugins.PluginItemActionEvent) bool { s.pouchFill(event, k); return true },
				"Empty": func(event *plugins.PluginItemActionEvent) bool { s.pouchEmpty(event, k); return true },
				"Check": func(event *plugins.PluginItemActionEvent) bool { s.pouchCheck(event, k); return true },
				"Open":  func(event *plugins.PluginItemActionEvent) bool { s.pouchToggle(event, k); return true },
				"Close": func(event *plugins.PluginItemActionEvent) bool { s.pouchToggle(event, k); return true },
			}, nil)
		}
		api.OnItemOnItem(func(event *plugins.PluginItemOnItemEvent) { s.pouchUseOnPouch(event, k) }, nil)
	}
	api.OnCustomEvent("storage:gather", s.pouchGather)
}

// pouchKindOf answers the kind a pouch item belongs to, or
// nil.
func pouchKindOf(name string) *pouchKind {
	for _, kind := range pouchKinds {
		for _, n := range kind.names() {
			if n == name {
				return kind
			}
		}
	}
	return nil
}

// pouchFill is HunterPouches fill (HunterPouches, :93-104).
func (s *shared) pouchFill(event *plugins.PluginItemActionEvent, kind *pouchKind) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	accepted := s.pouchAcceptedIDs(kind)
	held := []int{}
	seen := map[int]bool{}
	for _, item := range p.Inventory().GetValidItems() {
		if accepted[item.ID()] && !seen[item.ID()] {
			seen[item.ID()] = true
			held = append(held, item.ID())
		}
	}
	if len(held) == 0 {
		p.SendMessage("You don't have any " + kind.plural + " that can go into this pouch.")
		return
	}
	if s.pouchTotal(p, kind) >= s.pouchCapacity(p, kind) {
		p.SendMessage("Your pouch is full.")
		return
	}
	for _, id := range held {
		s.pouchFillFrom(p, kind, id)
	}
}

// pouchCheck is HunterPouches check (:106-108).
func (s *shared) pouchCheck(event *plugins.PluginItemActionEvent, kind *pouchKind) {
	if event == nil || event.Player == nil {
		return
	}
	event.Player.SendMessage("Your " + kind.noun + " pouch is currently holding " +
		strconv.Itoa(s.pouchTotal(event.Player, kind)) + " " + kind.noun + ".")
}

// pouchEmptyIntoBank empties the pouch into the bank
// (HunterPouches emptyIntoBank, :110-117).
func (s *shared) pouchEmptyIntoBank(p *game.Player, kind *pouchKind) {
	if s.pouchTotal(p, kind) == 0 {
		p.SendMessage("Your " + kind.noun + " pouch is empty.")
		return
	}
	if s.pouchEmptyToBank(p, kind) <= 0 {
		return
	}
	p.SendTypedMessage(protocol.ChatTypeSpam, "You deposit some "+kind.noun+" into your bank.", "")
	hunterSound(p, pouchDepositSound, 0)
}

// pouchEmptyToBank moves the contents into the bank
// (Common.emptyToBank, :226-240).
func (s *shared) pouchEmptyToBank(p *game.Player, kind *pouchKind) int {
	moved := 0
	for _, entry := range s.pouchContents(p, kind) {
		tab := p.Bank(game.BankGetTabForItem(p, entry.ID))
		if tab == nil {
			continue
		}
		accepted := tab.GetAddableAmount(game.NewItem(entry.ID, entry.Amount))
		if accepted <= 0 {
			continue
		}
		taken := s.pouchTake(p, kind, entry.ID, accepted)
		if taken <= 0 {
			continue
		}
		tab.Adds(entry.ID, taken)
		moved += taken
	}
	if game.BankIsOpen(p) {
		p.Inventory().RefreshItems()
	}
	return moved
}

// pouchEmpty is HunterPouches empty (:119-132). The
// league:near-bank answer has no Go emitter, so a meat
// pouch away from a bank and off the guild top floor
// always refuses — see the report.
func (s *shared) pouchEmpty(event *plugins.PluginItemActionEvent, kind *pouchKind) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if s.pouchTotal(p, kind) == 0 {
		p.SendMessage("Your " + kind.noun + " pouch is empty.")
		return
	}
	if game.BankIsOpen(p) {
		s.pouchEmptyIntoBank(p, kind)
		return
	}
	if !kind.emptiesToInventory || (!s.pouchNearBank(p) && !s.pouchInGuildTopFloor(p)) {
		p.SendMessage("You can't empty your " + kind.noun + " pouch here.")
		return
	}
	if s.pouchEmptyToInventory(p, kind) == 0 {
		p.Inventory().Full()
	}
}

// pouchEmptyToInventory moves the contents into the
// inventory (Common.emptyToInventory, :213-224).
func (s *shared) pouchEmptyToInventory(p *game.Player, kind *pouchKind) int {
	moved := 0
	for _, entry := range s.pouchContents(p, kind) {
		amount := minInt(entry.Amount, p.Inventory().GetAddableAmount(game.NewItem(entry.ID, entry.Amount)))
		if amount <= 0 {
			continue
		}
		s.pouchTake(p, kind, entry.ID, amount)
		p.Inventory().Adds(entry.ID, amount)
		moved += amount
	}
	p.Inventory().RefreshItems()
	return moved
}

// pouchNearBank asks the league:near-bank custom event
// (HunterPouches nearBank, :59-63).
func (s *shared) pouchNearBank(p *game.Player) bool {
	req := &struct {
		Player *game.Player
		Near   bool
	}{Player: p}
	s.emitEvent("league:near-bank", req)
	return req.Near
}

// pouchInGuildTopFloor is HunterPouches inGuildTopFloor
// (:48-54).
func (s *shared) pouchInGuildTopFloor(p *game.Player) bool {
	here := p.Location()
	f := pouchGuildTopFloor
	return here.Z == f.z && here.X >= f.minX && here.X <= f.maxX && here.Y >= f.minY && here.Y <= f.maxY
}

// pouchToggle is HunterPouches toggle (:134-139): Open /
// Close swaps the pouch for its pair copy in place
// (Common.toggle, :202-211).
func (s *shared) pouchToggle(event *plugins.PluginItemActionEvent, kind *pouchKind) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !s.tablesOK() || s.tables.defs == nil {
		return
	}
	item := p.Inventory().ForSlot(event.Slot)
	if item.ID() < 0 {
		return
	}
	name := s.pouchNameOf(item.ID())
	open := false
	for _, n := range kind.openNames() {
		if n == name {
			open = true
		}
	}
	closed := strings.TrimSuffix(name, " (open)")
	var pair []string
	for _, tier := range kind.tiers {
		if tier.names[0] == closed {
			pair = tier.pair
		}
	}
	if pair == nil {
		return
	}
	other := ""
	if open {
		other = pair[0]
	} else {
		other = pair[1]
	}
	otherID, ok, _ := s.tables.defs.GetObjId(other)
	if !ok || otherID <= 0 {
		return
	}
	item.SetID(otherID)
	p.Inventory().SetItem(event.Slot, item)
	p.Inventory().RefreshItems()
	if open {
		p.SendMessage("You close your " + strings.ToLower(closed) + ".")
	} else {
		p.SendMessage("You open your " + strings.ToLower(closed) + ".")
	}
}

// pouchUseOnPouch is HunterPouches useOnPouch
// (:146-155): meat or fur used on its pouch fills it.
func (s *shared) pouchUseOnPouch(event *plugins.PluginItemOnItemEvent, kind *pouchKind) {
	if event == nil || event.Player == nil {
		return
	}
	names := map[string]bool{}
	for _, n := range kind.names() {
		names[n] = true
	}
	ours := func(id int) bool { return names[s.pouchNameOf(id)] }
	var pouchID, otherID int
	switch {
	case ours(event.UsedItemID):
		pouchID, otherID = event.UsedItemID, event.UsedWithItemID
	case ours(event.UsedWithItemID):
		pouchID, otherID = event.UsedWithItemID, event.UsedItemID
	default:
		return
	}
	_ = pouchID
	if !s.pouchAcceptedIDs(kind)[otherID] {
		return
	}
	event.Handled = true
	s.pouchFill(&plugins.PluginItemActionEvent{Player: event.Player}, kind)
}

// pouchGather answers "storage:gather"
// (HunterPouches family.gathers, :87; Common.answerGather,
// Common.StorageItems.js:233-243): an open pouch of the
// kind takes what it has room for, silently. It follows the
// woodcutting StorageGatherRequest shape and the farming
// guild.go:1033 listener pattern, and only fills Stored —
// the caller (context catchExchange) adds the remainder to
// the inventory.
func (s *shared) pouchGather(payload any) {
	req, ok := payload.(*woodcutting.StorageGatherRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if req.Skill != game.SkillHunter {
		return
	}
	left := req.Amount - req.Stored
	if left <= 0 {
		return
	}
	for _, kind := range pouchKinds {
		if left <= 0 {
			return
		}
		if !s.pouchAcceptedIDs(kind)[req.ItemID] || !s.pouchHasOpen(req.Player, kind) {
			continue
		}
		if stored := s.pouchStore(req.Player, kind, req.ItemID, left); stored > 0 {
			req.Stored += stored
			left -= stored
		}
	}
}
