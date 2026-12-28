package smalls

import (
	"sort"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// BrokenItems + Perdu (items/BrokenItems.plugin.js +
// brokenitems/{Common,Death,Perdu}, data/broken-items.json
// transcribed). Forms resolve by cache name scan.

const (
	lockCost          = 500000
	unlockRefund      = 475000
	mangledRepairCost = 500000
	deepWildLevel     = 20
	trouverParchment  = "Trouver parchment"
)

type brokenEntry struct {
	name        string
	repairCost  int
	hasCost     bool
	plusPriceOf string
	lockable    bool
	ownDeath    bool
	forms       []string
	repairsTo   string
}

func be(name string, cost int) brokenEntry {
	return brokenEntry{name: name, repairCost: cost, hasCost: true}
}
func bel(name string, cost int) brokenEntry {
	e := be(name, cost)
	e.lockable = true
	return e
}

var brokenEntries = []brokenEntry{
	be("Fire cape", 150000), be("Fire max cape", 150000),
	bel("Infernal cape", 225000), bel("Infernal max cape", 225000),
	be("Ava's assembler", 240000), be("Assembler max cape", 240000),
	be("Masori assembler", 240000), be("Masori assembler max cape", 240000),
	be("Imbued ancient cape", 96000), be("Imbued Guthix cape", 96000),
	be("Imbued Saradomin cape", 96000), be("Imbued Zamorak cape", 96000),
	be("Imbued ancient max cape", 99000), be("Imbued Guthix max cape", 99000),
	be("Imbued Saradomin max cape", 99000), be("Imbued Zamorak max cape", 99000),
	be("Bronze defender", 1000), be("Iron defender", 2000),
	be("Steel defender", 2500), be("Black defender", 5000),
	be("Mithril defender", 15000), be("Adamant defender", 25000),
	be("Rune defender", 35000), be("Dragon defender", 240000),
	be("Avernic defender", 600000),
	bel("Void melee helm", 160000), bel("Void mage helm", 160000),
	bel("Void ranger helm", 160000), bel("Void knight top", 180000),
	bel("Elite void top", 250000), bel("Void knight robe", 180000),
	bel("Elite void robe", 250000), bel("Void knight gloves", 120000),
	be("Void knight mace", 20000),
	be("Guthix halo", 25000), be("Saradomin halo", 25000),
	be("Zamorak halo", 25000), be("Armadyl halo", 25000),
	be("Bandos halo", 25000), be("Seren halo", 25000),
	be("Ancient halo", 25000), be("Brassica halo", 25000),
	be("Fighter hat", 45000), be("Ranger hat", 45000),
	be("Runner hat", 40005), be("Healer hat", 45000),
	bel("Fighter torso", 150000), be("Penance skirt", 20000),
	be("Barronite mace", 10500),
	{name: "Ancient sceptre", repairCost: 200000, hasCost: true, plusPriceOf: "Ancient staff", lockable: true},
	{name: "Blood ancient sceptre", repairCost: 200000, hasCost: true, plusPriceOf: "Ancient staff", lockable: true},
	{name: "Smoke ancient sceptre", repairCost: 200000, hasCost: true, plusPriceOf: "Ancient staff", lockable: true},
	{name: "Ice ancient sceptre", repairCost: 200000, hasCost: true, plusPriceOf: "Ancient staff", lockable: true},
	{name: "Shadow ancient sceptre", repairCost: 200000, hasCost: true, plusPriceOf: "Ancient staff", lockable: true},
	bel("Dizana's max cape", 400000),
	{name: "Dizana's quiver", repairCost: 270000, hasCost: true, lockable: true, ownDeath: true,
		forms: []string{"Dizana's quiver (uncharged)"}, repairsTo: "Dizana's quiver (uncharged)"},
	{name: "Blessed Dizana's quiver", repairCost: 400000, hasCost: true, lockable: true, ownDeath: true},
	{name: "Rune pouch", lockable: true, ownDeath: true},
	{name: "Divine rune pouch", lockable: true, ownDeath: true},
}

type brokenForm struct {
	kind       string // unlocked/locked/broken/mangled
	lockedID   int
	unlockedID int
	brokenID   int
	mangledID  int
	repairsTo  int
}

type brokenFound struct {
	entry *brokenEntry
	form  brokenForm
}

// cache seams (wired in cmd/server)
var (
	defsMu      sync.Mutex
	defs        *cache.CacheDefinitions
	gePriceOf   func(id int) int
	roofChecker func(x, y, z int) bool
)

// SetCacheDefinitions installs cache definitions for name/id,
// gameval and seq resolution (BrokenItems, SlayerHelmet
// recolours, StrayDogs pet seq, Gertrude cat name).
func SetCacheDefinitions(d *cache.CacheDefinitions) {
	defsMu.Lock()
	defs = d
	defsMu.Unlock()
	instance.brokenForms = nil
	instance.idsByName = nil
}

// SetGEPriceOf installs the GE price lookup (Ancient sceptre).
func SetGEPriceOf(f func(id int) int) { gePriceOf = f }

// SetWorldSeams installs the roof checker (StrayDogs indoor).
func SetWorldSeams(rm *game.RegionManager) {
	if rm == nil {
		roofChecker = nil
		return
	}
	roofChecker = rm.IsUnderRoof
}

func cacheDefs() *cache.CacheDefinitions {
	defsMu.Lock()
	defer defsMu.Unlock()
	return defs
}

func (s *shared) itemNameByID(id int) string {
	d := cacheDefs()
	if d == nil || id <= 0 {
		return ""
	}
	obj := d.GetItem(id)
	if obj == nil || obj.NoteTemplate >= 0 || obj.PlaceholderTemplate >= 0 {
		return ""
	}
	return obj.Name
}

func (s *shared) idOfName(name string) int {
	if s.idsByName == nil {
		s.idsByName = map[string]int{}
		d := cacheDefs()
		if d != nil {
			for id := 0; id < d.GetCounts().Items; id++ {
				if n := s.itemNameByID(id); n != "" {
					if _, ok := s.idsByName[n]; !ok {
						s.idsByName[n] = id
					}
				}
			}
		}
	}
	if id, ok := s.idsByName[name]; ok {
		return id
	}
	return -1
}

func lockedName(e *brokenEntry, name string) string {
	return e.name + " (l)" + strings.TrimPrefix(name, e.name)
}

func (s *shared) brokenLookup(id int) *brokenFound {
	if s.brokenForms == nil {
		s.brokenForms = map[int]*brokenFound{}
		for i := range brokenEntries {
			e := &brokenEntries[i]
			add := func(fid int, f brokenForm) {
				if fid > 0 {
					if _, ok := s.brokenForms[fid]; !ok {
						s.brokenForms[fid] = &brokenFound{entry: e, form: f}
					}
				}
			}
			broken := s.idOfName(e.name + " (broken)")
			repairs := e.repairsTo
			if repairs == "" {
				repairs = e.name
			}
			repaired := s.idOfName(repairs)
			var lockedForms []int
			for _, name := range append([]string{e.name}, e.forms...) {
				uid := s.idOfName(name)
				if uid <= 0 {
					continue
				}
				lid := -1
				if e.lockable {
					lid = s.idOfName(lockedName(e, name))
				}
				add(uid, brokenForm{kind: "unlocked", lockedID: lid, brokenID: broken})
				if lid > 0 {
					add(lid, brokenForm{kind: "locked", unlockedID: uid})
					lockedForms = append(lockedForms, lid)
				}
			}
			if e.lockable {
				lockedRepaired := s.idOfName(lockedName(e, repairs))
				lb := s.idOfName(e.name + " (l) (broken)")
				mg := s.idOfName(e.name + " (l) (mangled)")
				add(lb, brokenForm{kind: "broken", repairsTo: lockedRepaired})
				add(mg, brokenForm{kind: "mangled", repairsTo: lockedRepaired})
				for _, lid := range lockedForms {
					f := s.brokenForms[lid].form
					f.brokenID, f.mangledID = lb, mg
					s.brokenForms[lid].form = f
				}
			} else {
				add(s.idOfName(e.name+" (l)"), brokenForm{kind: "unlocked", lockedID: -1, brokenID: broken})
			}
			add(broken, brokenForm{kind: "broken", repairsTo: repaired})
		}
	}
	return s.brokenForms[id]
}

func (s *shared) repairCostOf(e *brokenEntry) int {
	cost := e.repairCost
	if e.plusPriceOf != "" && gePriceOf != nil {
		if id := s.idOfName(e.plusPriceOf); id > 0 {
			cost += gePriceOf(id)
		}
	}
	return cost
}

func (s *shared) repairFee(id int) int {
	f := s.brokenLookup(id)
	if f == nil {
		return 0
	}
	if f.form.kind == "mangled" {
		return mangledRepairCost
	}
	if f.form.kind == "broken" {
		return s.repairCostOf(f.entry)
	}
	return 0
}

func formatCoins(n int) string {
	s := strconv.Itoa(n)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	return strings.Join(append([]string{s}, parts...), ",")
}

// --- death ---

func (s *shared) wilderness() *game.Wilderness {
	if s.api != nil {
		if am, ok := s.api.GetAreaManager().(*game.AreaManager); ok && am != nil {
			return am.Wilderness()
		}
	}
	return nil
}

func (s *shared) breakOnPvpDeath(e *plugins.PlayerDeathItemDropEvent) {
	if e == nil || e.Kept || e.Killer == nil || e.Killer == e.Player {
		return
	}
	wild := s.wilderness()
	if wild == nil || !wild.IsIn(e.Player) {
		return
	}
	if e.Item.IsPresetItem() || e.Item.IsUntradeable() {
		return
	}
	f := s.brokenLookup(e.Item.ID())
	if f == nil || f.entry.ownDeath || !f.entry.hasCost {
		return
	}
	if f.form.kind != "unlocked" && f.form.kind != "locked" {
		return
	}
	s.emitEvent("broken-items:pvp-death", map[string]any{
		"player": e.Player, "killer": e.Killer, "item": e.Item,
		"location": e.Location, "shouldDropItems": e.ShouldDropItems})
	dropCoins := func(amount int) {
		if amount <= 0 {
			return
		}
		owner := game.DeathLootOwner(e.Player, e.Killer)
		if game.Hooks.DropGroundItem != nil {
			game.Hooks.DropGroundItem(game.NewItem(coinsID, amount), e.Location, owner)
		}
	}
	loc := e.Player.Location()
	deep := f.entry.lockable && wild.LevelAt(loc.X, loc.Y) > deepWildLevel
	switch {
	case deep && f.form.kind == "locked" && f.form.mangledID > 0:
		e.Item = game.NewItem(f.form.mangledID, e.Item.Amount())
		dropCoins(mangledRepairCost)
	case deep && f.form.kind == "unlocked":
		e.Item = game.NewItem(-1, 0)
		e.Handled = true
		e.SuppressDefaultDrop = true
		dropCoins(s.repairCostOf(f.entry))
	case f.form.brokenID > 0:
		e.Item = game.NewItem(f.form.brokenID, e.Item.Amount())
		dropCoins(s.repairCostOf(f.entry))
	}
}

// --- Perdu ---

func perduTalk(p *game.Player, npcID int, lines []any, prompt func()) {
	// lines: string (npc line) or [2]any{itemID, text} box
	if p == nil || p.GetDialogueManager() == nil {
		if prompt != nil {
			prompt()
		}
		return
	}
	b := game.NewDialogueChainBuilder()
	for i, line := range lines {
		switch v := line.(type) {
		case string:
			b.Add(game.NewNpcDialogue(i, npcID, v))
		case [2]any:
			b.Add(game.NewItemStatementDialogue(i, v[0].(int), v[1].(string)))
		}
	}
	if prompt != nil {
		b.Add(game.NewActionDialogue(len(lines), actionFunc(prompt)))
	}
	p.GetDialogueManager().StartDialogues(b)
}

func (s *shared) payCoins(p *game.Player, fee int) bool {
	if fee <= 0 {
		return true
	}
	if inv := p.Inventory(); inv != nil && inv.GetAmount(coinsID) >= fee {
		inv.DeleteNumber(coinsID, fee)
		inv.RefreshItems()
		return true
	}
	for i := 0; i < p.BankCount(); i++ {
		if bank := p.Bank(i); bank != nil && bank.GetAmount(coinsID) >= fee {
			bank.DeleteNumber(coinsID, fee)
			bank.RefreshItems()
			return true
		}
	}
	return false
}

type slotID struct{ slot, id int }

func (s *shared) slotsWhere(p *game.Player, test func(int) bool) []slotID {
	var out []slotID
	if p.Inventory() == nil {
		return out
	}
	for slot, item := range p.Inventory().Items() {
		if item.ID() > 0 && test(item.ID()) {
			out = append(out, slotID{slot, item.ID()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].slot < out[j].slot })
	return out
}

func slotOf(p *game.Player, id, slot int) int {
	inv := p.Inventory()
	if inv == nil {
		return -1
	}
	if slot >= 0 && slot < len(inv.Items()) && inv.Items()[slot].ID() == id {
		return slot
	}
	return findSlot(p, id)
}

func (s *shared) repairSlot(p *game.Player, t slotID) bool {
	at := slotOf(p, t.id, t.slot)
	if at < 0 {
		return false
	}
	if !s.payCoins(p, s.repairFee(t.id)) {
		p.SendMessage("You don't have enough coins to pay for that.")
		return false
	}
	return setSlotID(p, at, s.brokenLookup(t.id).form.repairsTo)
}

func (s *shared) offerRepair(p *game.Player, slot, itemID int) {
	all := s.slotsWhere(p, func(id int) bool { return s.repairFee(id) > 0 })
	total := 0
	for _, t := range all {
		total += s.repairFee(t.id)
	}
	if s.api == nil {
		return
	}
	args := []any{
		"Repair that item: " + formatCoins(s.repairFee(itemID)) + " coins.",
		plugins.PromptCallback(func(*game.Player, int, string) { s.repairSlot(p, slotID{slot, itemID}) }),
	}
	if len(all) > 1 {
		args = append(args, "Repair all items: "+formatCoins(total)+" coins.",
			plugins.PromptCallback(func(*game.Player, int, string) {
				for _, t := range s.slotsWhere(p, func(id int) bool { return s.repairFee(id) > 0 }) {
					if !s.repairSlot(p, t) {
						break
					}
				}
			}))
	}
	args = append(args, "Cancel.", plugins.PromptCallback(func(*game.Player, int, string) {}))
	s.api.SendMultiChatboxPrompt(p, "What would you like to do?", args...)
}

func (s *shared) isLockable(id int) bool {
	f := s.brokenLookup(id)
	return f != nil && f.form.kind == "unlocked" && f.form.lockedID > 0
}

func (s *shared) lockSlot(p *game.Player, t slotID) bool {
	at := slotOf(p, t.id, t.slot)
	parchment := s.idOfName(trouverParchment)
	inv := p.Inventory()
	if at < 0 || inv == nil || parchment <= 0 || inv.GetAmount(parchment) < 1 {
		return false
	}
	if !s.payCoins(p, lockCost) {
		p.SendMessage("You don't have enough coins to pay for that.")
		return false
	}
	inv.DeleteNumber(parchment, 1)
	return setSlotID(p, at, s.brokenLookup(t.id).form.lockedID)
}

func (s *shared) offerLock(p *game.Player, npcID, slot, itemID int) {
	parchment := s.idOfName(trouverParchment)
	if p.Inventory() == nil || parchment <= 0 || p.Inventory().GetAmount(parchment) < 1 {
		perduTalk(p, npcID, []any{
			"I can lock that item so that it won't vanish if you die in deep Wilderness, but I'll need a Trouver parchment.",
			[2]any{parchment, "Perdu tells you about a merchant in Ferox Enclave who sells special scrolls called Trouver Parchments."},
			"You'll find her in Ferox Enclave, where people play a game called Last Man Standing. Bring the parchment here, then show me the item again.",
		}, nil)
		return
	}
	perduTalk(p, npcID, []any{
		"I can lock that item so that it won't vanish if you die in deep Wilderness. It'll cost you " +
			formatCoins(lockCost) + " coins and a Trouver parchment.",
	}, func() {
		if s.api == nil {
			return
		}
		args := []any{
			"Lock item (" + s.itemNameByID(itemID) + ")",
			plugins.PromptCallback(func(*game.Player, int, string) { s.lockSlot(p, slotID{slot, itemID}) }),
		}
		if len(s.slotsWhere(p, s.isLockable)) > 1 {
			args = append(args, "Lock all available items",
				plugins.PromptCallback(func(*game.Player, int, string) {
					for _, t := range s.slotsWhere(p, s.isLockable) {
						if !s.lockSlot(p, t) {
							break
						}
					}
				}))
		}
		args = append(args, "Cancel", plugins.PromptCallback(func(*game.Player, int, string) {}))
		s.api.SendMultiChatboxPrompt(p, "Select an option", args...)
	})
}

func (s *shared) unlockItem(p *game.Player, slot, itemID int) {
	at := slotOf(p, itemID, slot)
	inv := p.Inventory()
	parchment := s.idOfName(trouverParchment)
	if at < 0 || inv == nil || parchment <= 0 {
		return
	}
	needed := 1
	if inv.GetAmount(coinsID) == 0 {
		needed++
	}
	if inv.GetFreeSlots() < needed {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	unlocked := s.brokenLookup(itemID).form.unlockedID
	setSlotID(p, at, unlocked)
	inv.Adds(parchment, 1)
	inv.Adds(coinsID, unlockRefund)
	inv.RefreshItems()
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewDoubleItemStatementDialogue(0, unlocked, parchment,
				"Perdu unlocks your item and returns the parchment and some money.")))
	}
}

func (s *shared) useOnPerdu(e *plugins.PluginItemOnNpcEvent) {
	if e == nil || e.Player == nil || e.Handled || e.DefinitionName != "Perdu" {
		return
	}
	e.Handled = true
	p, npcID, slot, itemID := e.Player, e.NpcID, e.Slot, e.ItemID
	f := s.brokenLookup(itemID)
	kind := ""
	if f != nil {
		kind = f.form.kind
	}
	switch {
	case kind == "broken" || kind == "mangled":
		s.offerRepair(p, slot, itemID)
	case kind == "locked":
		perduTalk(p, npcID, []any{
			"I've locked that item to you so that it won't vanish if you're killed in deep Wilderness. I can unlock it again, returning your parchment and " +
				formatCoins(unlockRefund) + " coins.",
		}, func() {
			if s.api != nil {
				s.api.SendMultiChatboxPrompt(p, s.itemNameByID(itemID)+": Unlock it?",
					"Yes", plugins.PromptCallback(func(*game.Player, int, string) { s.unlockItem(p, slot, itemID) }),
					"No", plugins.PromptCallback(func(*game.Player, int, string) {}))
			}
		})
	case s.isLockable(itemID):
		s.offerLock(p, npcID, slot, itemID)
	case kind == "unlocked":
		perduTalk(p, npcID, []any{"You don't need me to lock that item, it won't vanish if you die in deep Wilderness."}, nil)
	case itemID == s.idOfName(trouverParchment):
		perduTalk(p, npcID, []any{"If you want me to lock an item to you so that it won't vanish if you're killed in deep Wilderness, show me the item."}, nil)
	case itemID == coinsID:
		perduTalk(p, npcID, []any{"I can see you have some money. Weird flex, but okay."}, nil)
	default:
		perduTalk(p, npcID, []any{"I can't help you with that item - it's not the kind of thing I could lock or repair, if you were hoping for me to do that sort of thing."}, nil)
	}
}

var BrokenItemsPlugin = plugins.Plugin{
	Name:        "BrokenItems",
	Description: "Untradeable items that break on a PvP death, and Perdu, who repairs, locks and unlocks them.",
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.OnPlayerDeathItemDrop(instance.breakOnPvpDeath)
		api.OnItemOnNpc(instance.useOnPerdu, unnoted())
	},
}
