// Package collectionlog is the Go port of
// CollectionLog.plugin.js (Phase 138): what a player has
// obtained, the log (621) and overview (908) interfaces, and
// the new-item message and popup. The contents are read from
// the cache (Data.CollectionLog): tab structs 471-475, each
// naming its categories, each category naming its items. No
// upstream data file is embedded; the only transcribed tables
// are the reward-shop names and the NPC-to-category aliases
// (collectionlog/data/reward-shops.json and Combat
// Achievements' monsters.json collectionLog map, as upstream
// itself reads them), below.
//
// The event contract other content already emits, answered
// here (previously fail-closed):
//
//	"collection-log:obtain" {player, itemId, amount?, category?,
//	  ensure?, silent?} -> added: record an obtained item.
//	"collection-log:count" {player, category, amount?}: tally
//	  a category's count (a kill/completion).
//	"collection-log:slots" {player, category?} -> count: slots
//	  filled in the category (everywhere, with none).
//	"collection-log:obtained" {player, itemId} -> count: how
//	  many of a logged item the player has obtained.
//	"collection-log:is-item" {itemId} -> logged.
//	"collection-log:open" {player, category?} /
//	  "collection-log:close" {player}.
//	"npc-drops:roll": loot counts the moment it drops, and the
//	  kill tallies its category (countKill: false logs items
//	  without tallying).
//	"shop:purchase": buying from a reward shop logs the item.
//
// Emitted: "collection-log:slot-filled" {player, itemId} (any
// slot filled, silent and ensured ones too),
// "collection-log:new-item" {player, itemId} (newly earned
// and announced), "collection-log:category-count" {player,
// category, struct, count, extraCounts?} (answered by the
// plugin that keeps a category's count), "notification:show"
// and "persistence:save".
package collectionlog

import (
	"sort"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Cache layout (Data.CollectionLog): tab structs 471-475 carry
// param 682 (name), 683 (enum: category key -> category
// struct) and 684 (tab index); a category struct carries param
// 689 (name) and 690 (enum: position -> item).
var tabStructs = []int{471, 472, 473, 474, 475}

const (
	paramTabName       = 682
	paramTabCategories = 683
	paramTabIndex      = 684
	paramCategoryName  = 689
	paramCategoryItems = 690
)

// rewardShops is collectionlog/data/reward-shops.json
// transcribed: buying an item from one of these shops logs it
// (onPurchase).
var rewardShops = map[string]bool{
	"Agility Arena Store":                           true,
	"Alry the Angler's Angling Accessories":         true,
	"Barbarian Assault Reward Shop":                 true,
	"Brimhaven Agility Arena Ticket Exchange":       true,
	"Castle Wars Ticket Exchange":                   true,
	"Dusuri's Star Shop":                            true,
	"Farmer Gricoller's Rewards":                    true,
	"Honest Jimmy's House of Stuff":                 true,
	"Justine's stuff for the Last Shopper Standing": true,
	"Mahogany Homes Reward Shop":                    true,
	"Mining Guild Mineral Exchange":                 true,
	"Mysterious Hallowed Goods":                     true,
	"Petrified Pete's Ore Shop":                     true,
	"Prospector Percy's Nugget Shop":                true,
	"Soul Wars Reward Shop":                         true,
	"Temple Supplies":                               true,
}

// categoryByNPC is CATEGORY_BY_NPC transcribed: Combat
// Achievements' monsters.json collectionLog aliases (the NPCs
// whose kills open a differently named category), its npcs
// entry (Dusk counts for the Grotesque Guardians), and the
// small wilderness bosses upstream adds with their shared
// categories. An NPC not listed tallies the category of its
// own name.
var categoryByNPC = map[string]string{
	"Barrows":                           "Barrows Chests",
	"Dagannoth Prime":                   "Dagannoth Kings",
	"Dagannoth Rex":                     "Dagannoth Kings",
	"Dagannoth Supreme":                 "Dagannoth Kings",
	"Callisto":                          "Callisto and Artio",
	"Artio":                             "Callisto and Artio",
	"Venenatis":                         "Venenatis and Spindel",
	"Spindel":                           "Venenatis and Spindel",
	"Vet'ion":                           "Vet'ion and Calvar'ion",
	"Calvar'ion":                        "Vet'ion and Calvar'ion",
	"TzTok-Jad":                         "The Fight Caves",
	"TzKal-Zuk":                         "The Inferno",
	"Crystalline Hunllef":               "The Gauntlet",
	"Corrupted Hunllef":                 "The Gauntlet",
	"Phosanis Nightmare":                "The Nightmare",
	"Chambers of Xeric: Challenge Mode": "Chambers of Xeric",
	"Theatre of Blood: Entry Mode":      "Theatre of Blood",
	"Theatre of Blood: Hard Mode":       "Theatre of Blood",
	"Tombs of Amascut: Entry Mode":      "Tombs of Amascut",
	"Tombs of Amascut: Expert Mode":     "Tombs of Amascut",
	"The Royal Titans":                  "Royal Titans",
	"Dusk":                              "Grotesque Guardians",
}

type category struct {
	key      int
	structID int
	name     string
	items    []int
	tab      *tab
}

type tab struct {
	structID   int
	index      int
	name       string
	categories []*category
	offset     int
	maxKey     int
	// items is the tab's counted items: its categories' items
	// minus any an earlier tab already lists (an Abyssal
	// dagger, in Abyssal Sire and Slayer, moves Bosses, not
	// Other), so the five tab maximums add up to the total.
	items map[int]bool
}

type dataSet struct {
	tabs               []*tab
	categoriesByStruct map[int]*category
	categoriesByItem   map[int][]*category
	categoryTotal      int
	itemTotal          int
	maxCategorySize    int
}

func (d *dataSet) isLogged(itemID int) bool {
	return len(d.categoriesByItem[itemID]) > 0
}

func (d *dataSet) categoriesOf(itemID int) []*category {
	return d.categoriesByItem[itemID]
}

// categoriesNamed is categoriesNamed: every category of that
// name, case-insensitively, in tab order.
func (d *dataSet) categoriesNamed(name string) []*category {
	wanted := strings.ToLower(name)
	var out []*category
	for _, t := range d.tabs {
		for _, c := range t.categories {
			if strings.ToLower(c.name) == wanted {
				out = append(out, c)
			}
		}
	}
	return out
}

func (d *dataSet) categoryByKey(t *tab, key int) *category {
	for _, c := range t.categories {
		if c.key == key {
			return c
		}
	}
	return nil
}

// globalIndex is a category's "global" number (the search
// list's third argument): its key plus the key ranges of the
// tabs before it.
func globalIndex(c *category) int { return c.tab.offset + c.key }

// categoryByGlobal is the category a search result's global
// number points to, or nil.
func (d *dataSet) categoryByGlobal(global int) *category {
	for _, t := range d.tabs {
		if global >= t.offset && global <= t.offset+t.maxKey {
			return d.categoryByKey(t, global-t.offset)
		}
	}
	return nil
}

// sender is the session surface this package sends through:
// varbits, the floater sub-interface, flags, client scripts,
// the collection_transmit inventory, and interface removal.
type sender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendSubInterface(targetUID, groupID, typ int)
	CloseInterface(groupID int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendClientScript(id int, args ...game.ClientScriptArg)
	SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot)
	SendInterfaceRemoval()
	IsSubInterfaceOpen(groupID int) bool
}

func senderOf(p *game.Player) sender {
	if p == nil {
		return nil
	}
	send, _ := p.Session.(sender)
	return send
}

type state struct {
	mu   sync.Mutex
	api  *plugins.Api
	defs *cache.CacheDefinitions
	data *dataSet

	// Test overrides; nil/zero reads the real seams.
	// itemNameFunc/npcNameFunc override the cache name reads,
	// cycleFunc the world tick, laterFunc the task scheduler,
	// notifyBits the notify varbit's bit window (startBit,
	// mask; mask 0 reads the cache).
	itemNameFunc func(int) string
	npcNameFunc  func(int) string
	cycleFunc    func() int64
	laterFunc    func(ticks int, action func())
	emitFunc     func(name string, payload any)
	notifyBits   [2]int

	// recentTransmissions remembers a player's last whole-varp
	// transmission (SettingVarpTransmit), so the settings row
	// click that follows it does not toggle a second time.
	transmitMu    sync.Mutex
	transmissions map[*game.Player]transmission
}

type transmission struct {
	varpID int
	value  int
	tick   int64
}

var shared = &state{}

// SetDefinitions installs the cache definitions the log's
// contents are read from (nil in NoCache mode: the data stays
// empty and every event fails closed).
func SetDefinitions(defs *cache.CacheDefinitions) {
	shared.mu.Lock()
	shared.defs = defs
	shared.data = nil
	shared.mu.Unlock()
}

func (s *state) emit(name string, payload any) {
	if s.emitFunc != nil {
		s.emitFunc(name, payload)
		return
	}
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

func paramInt(params cache.ParamsMap, key int) int {
	switch v := params[key].(type) {
	case int32:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func paramString(params cache.ParamsMap, key int) string {
	if v, ok := params[key].(string); ok {
		return v
	}
	return ""
}

// load reads the data set from the cache on first use
// (Data.load). Nil defs or a cache error leaves an empty set.
func (s *state) load() *dataSet {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data != nil {
		return s.data
	}
	empty := &dataSet{
		categoriesByStruct: map[int]*category{},
		categoriesByItem:   map[int][]*category{},
	}
	s.data = empty
	if s.defs == nil {
		return empty
	}
	enumOf := func(id int) cache.ParamsMap {
		values, err := s.defs.GetEnumValues(id)
		if err != nil {
			return cache.ParamsMap{}
		}
		return values
	}
	structOf := func(id int) cache.ParamsMap {
		params, err := s.defs.GetStructParams(id)
		if err != nil {
			return cache.ParamsMap{}
		}
		return params
	}
	// Tabs are built in struct order so each tab's offset is
	// the key ranges of the tabs before it, then sorted by
	// their cache tab index.
	offset := 0
	for _, structID := range tabStructs {
		params := structOf(structID)
		t := &tab{
			structID: structID,
			index:    paramInt(params, paramTabIndex),
			name:     paramString(params, paramTabName),
			offset:   offset,
			items:    map[int]bool{},
		}
		categories := enumOf(paramInt(params, paramTabCategories))
		keys := make([]int, 0, len(categories))
		for key := range categories {
			keys = append(keys, key)
		}
		sort.Ints(keys)
		for _, key := range keys {
			categoryStruct := paramInt(categories, key)
			categoryParams := structOf(categoryStruct)
			itemEnum := enumOf(paramInt(categoryParams, paramCategoryItems))
			positions := make([]int, 0, len(itemEnum))
			for position := range itemEnum {
				positions = append(positions, position)
			}
			sort.Ints(positions)
			c := &category{
				key:      key,
				structID: categoryStruct,
				name:     paramString(categoryParams, paramCategoryName),
				tab:      t,
			}
			for _, position := range positions {
				c.items = append(c.items, paramInt(itemEnum, position))
			}
			t.categories = append(t.categories, c)
			empty.categoriesByStruct[c.structID] = c
			seen := map[int]bool{}
			for _, item := range c.items {
				if seen[item] {
					continue
				}
				seen[item] = true
				empty.categoriesByItem[item] = append(empty.categoriesByItem[item], c)
			}
			if key > t.maxKey {
				t.maxKey = key
			}
			if len(c.items) > empty.maxCategorySize {
				empty.maxCategorySize = len(c.items)
			}
		}
		offset += t.maxKey + 1
		empty.tabs = append(empty.tabs, t)
	}
	sort.SliceStable(empty.tabs, func(i, j int) bool {
		return empty.tabs[i].index < empty.tabs[j].index
	})
	counted := map[int]bool{}
	for _, t := range empty.tabs {
		for _, c := range t.categories {
			for _, item := range c.items {
				if !counted[item] {
					t.items[item] = true
					counted[item] = true
				}
			}
		}
	}
	empty.categoryTotal = offset
	empty.itemTotal = len(empty.categoriesByItem)
	return empty
}

// itemName is Data.itemName: an item's cache name, or "".
func (s *state) itemName(itemID int) string {
	if s.itemNameFunc != nil {
		return s.itemNameFunc(itemID)
	}
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	if defs == nil {
		return ""
	}
	if item := defs.GetItem(itemID); item != nil {
		return item.Name
	}
	return ""
}

// npcName is an NPC definition's cache name, or "".
func (s *state) npcName(npcID int) string {
	if s.npcNameFunc != nil {
		return s.npcNameFunc(npcID)
	}
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	if defs == nil {
		return ""
	}
	if npc := defs.GetNpc(npcID); npc != nil {
		return npc.Name
	}
	return ""
}

func anyInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}
