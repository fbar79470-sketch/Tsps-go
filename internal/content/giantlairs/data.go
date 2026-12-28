package giantlairs

// data.go is giant-boss-lairs.json transcribed to Go literals
// (Phase 104, PHASE104_PLAN.md; no verbatim import). Chest
// tables are npcdrops.Table values in the npc-drops format.

import (
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
)

type prompt struct{ question, yes, no string }

type lair struct {
	slug, name, lairName string
	boss, key            int
	keyName              string
	area                 game.Boundary
	gates, exits         []int
	outside, inside      game.Location
	spawn                game.Location
	chestClosed          int
	chestOpen            int
	chestTile            game.Location
	chestType, chestFace int
	loot                 game.Location
	countVarp            int
	music                int // 0 = none
	fade                 bool
	attackOnEntry        bool
	warning              string
	enter, leave         prompt
	locked, unlockedMsg  string
	chestStir, attacking string
	needKey, spill       string
	countMsg             string
	checkCountMsg        string // gate Check-Count; empty = no such option
	table                *npcdrops.Table
}

func loc(x, y int) game.Location { return game.Location{X: x, Y: y, Z: 0} }

func entry(id int, name string, lo, hi int, weight float64) npcdrops.Entry {
	return npcdrops.Entry{ItemID: id, Name: name, Quantity: [2]int{lo, hi}, Weight: weight}
}
func noted(id int, name string, lo, hi int, weight float64) npcdrops.Entry {
	e := entry(id, name, lo, hi, weight)
	e.Noted = true
	return e
}
func always(id int, name string) npcdrops.Entry {
	return npcdrops.Entry{ItemID: id, Name: name, Quantity: [2]int{1, 1}, Always: true}
}

var oborTable = &npcdrops.Table{
	ID: "obor_chest", MainMaxRoll: 118,
	Entries: []npcdrops.Entry{
		always(23182, "Clue scroll (beginner)"),
		always(13475, "Ensouled giant head"),
		entry(20756, "Hill giant club", 1, 1, 1),
		entry(1201, "Rune kiteshield", 1, 1, 3),
		entry(1163, "Rune full helm", 1, 1, 5),
		entry(1147, "Rune med helm", 1, 1, 6),
		entry(1113, "Rune chainbody", 1, 1, 3),
		entry(1079, "Rune platelegs", 1, 1, 3),
		entry(1093, "Rune plateskirt", 1, 1, 3),
		entry(1373, "Rune battleaxe", 1, 1, 4),
		entry(1303, "Rune longsword", 1, 1, 5),
		entry(1319, "Rune 2h sword", 1, 1, 3),
		entry(563, "Law rune", 50, 99, 12),
		entry(564, "Cosmic rune", 60, 119, 12),
		entry(562, "Chaos rune", 100, 199, 10),
		entry(560, "Death rune", 40, 79, 10),
		entry(561, "Nature rune", 40, 79, 7),
		entry(995, "Coins", 10000, 15000, 6),
		entry(995, "Coins", 12000, 20000, 4),
		noted(225, "Limpwurt root", 20, 20, 8),
		noted(532, "Big bones", 50, 50, 8),
		{ItemID: 1619, Name: "Uncut ruby", Quantity: [2]int{5, 5}, Noted: true, Weight: 5,
			BonusDrops: []npcdrops.Entry{noted(1617, "Uncut diamond", 5, 5, 0)}},
	},
	Tertiary: []npcdrops.Entry{
		{ItemID: 20754, Name: "Giant key", Quantity: [2]int{1, 1}, Weight: 1, OutOf: 16},
	},
}

var bryophytaTable = &npcdrops.Table{
	ID: "bryophyta_chest", MainMaxRoll: 118,
	Entries: []npcdrops.Entry{
		always(23182, "Clue scroll (beginner)"),
		entry(1303, "Rune longsword", 1, 1, 6),
		entry(1147, "Rune med helm", 2, 2, 6),
		entry(1113, "Rune chainbody", 1, 1, 6),
		entry(1093, "Rune plateskirt", 1, 1, 6),
		entry(1079, "Rune platelegs", 1, 1, 6),
		entry(1185, "Rune sq shield", 1, 1, 6),
		entry(1289, "Rune shortsword", 2, 2, 5),
		noted(1123, "Adamant platebody", 5, 5, 3),
		noted(1391, "Battlestaff", 3, 3, 3),
		entry(1199, "Adamant kiteshield", 3, 3, 1),
		entry(561, "Nature rune", 100, 100, 8),
		entry(564, "Cosmic rune", 100, 100, 6),
		entry(563, "Law rune", 100, 100, 6),
		entry(560, "Death rune", 100, 100, 5),
		entry(562, "Chaos rune", 200, 200, 6),
		entry(562, "Chaos rune", 100, 100, 5),
		entry(565, "Blood rune", 100, 100, 1),
		entry(890, "Adamant arrow", 100, 100, 1),
		{SharedTable: "herb", Weight: 5},
		{SharedTable: "uncommonSeed", Weight: 6},
		entry(2363, "Runite bar", 2, 2, 6),
		{ItemID: 1619, Name: "Uncut ruby", Quantity: [2]int{5, 5}, Noted: true, Weight: 4,
			BonusDrops: []npcdrops.Entry{noted(1617, "Uncut diamond", 5, 5, 0)}},
		noted(2353, "Steel bar", 25, 25, 3),
		entry(995, "Coins", 10000, 10000, 5),
		entry(995, "Coins", 8000, 8000, 2),
		entry(22372, "Bryophyta's essence", 1, 1, 1),
	},
}

var lairs = []*lair{
	{
		slug: "obor", name: "Obor", lairName: "Obor's Lair",
		boss: 7416, key: 20754, keyName: "Giant key",
		area:    game.NewBoundary(3072, 3106, 9786, 9817, 0),
		gates:   []int{29486, 29487},
		exits:   []int{29488, 29489},
		outside: loc(3095, 9833), inside: loc(3091, 9815),
		spawn:       loc(3092, 9799),
		chestClosed: 56380, chestOpen: 56381,
		chestTile: loc(3085, 9797), chestType: 10, chestFace: 2,
		loot: loc(3085, 9798), countVarp: 1529, music: 26, fade: true,
		enter:       prompt{"Enter Obor's Lair?", "Yes.", "No."},
		leave:       prompt{"Are you sure you want to leave Obor's Lair?", "Exit the lair.", "Stay."},
		locked:      "The gate is locked shut.",
		unlockedMsg: "Your key fits the gate, causing it to swing open.",
		chestStir:   "You hear the ground rumble...",
		attacking:   "You can't loot the chest whilst Obor is still attacking you!",
		needKey:     "You need a Giant key to open this chest.",
		spill:       "The loot spills out as you open the chest.",
		countMsg:    "Your Obor chests opened count is: <col=ff0000>{count}</col>.",
		table:       oborTable,
	},
	{
		slug: "bryophyta", name: "Bryophyta", lairName: "Bryophyta's Lair",
		boss: 8195, key: 22374, keyName: "Mossy key",
		area:    game.NewBoundary(3204, 3238, 9922, 9947, 0),
		gates:   []int{32534},
		exits:   []int{32535},
		outside: loc(3174, 9900), inside: loc(3214, 9937),
		spawn:       loc(3220, 9933),
		chestClosed: 56378, chestOpen: 56379,
		chestTile: loc(3229, 9934), chestType: 10, chestFace: 1,
		loot: loc(3228, 9934), countVarp: 1733, attackOnEntry: true,
		warning:       "<col=7f0000>Warning!</col> You're about to enter an instanced area. Anything left on the ground when you leave will be lost. Would you like to continue?",
		enter:         prompt{"Are you sure you wish to open it?", "Yes, let's go!", "I don't think I'm quite ready yet."},
		leave:         prompt{"Are you sure you want to leave Bryophyta's Lair?", "Exit the lair.", "Stay."},
		locked:        "It's locked!",
		unlockedMsg:   "Your key fits the gate, causing it to swing open.",
		chestStir:     "You hear the leaves stir...",
		attacking:     "You can't loot the chest whilst Bryophyta is still attacking you!",
		needKey:       "You need a Mossy key to open this chest.",
		spill:         "The loot spills out as you open the chest.",
		countMsg:      "Your Bryophyta chests opened count is: <col=ff0000>{count}</col>.",
		checkCountMsg: "You have opened Bryophyta's chest a total of {count} times.",
		table:         bryophytaTable,
	},
}

func lairBySlug(slug string) *lair {
	for _, l := range lairs {
		if l.slug == slug {
			return l
		}
	}
	return nil
}

func (l *lair) inBounds(at game.Location) bool {
	return at.Z == 0 && l.area.Inside(at)
}

func unlockedAttr(slug string) string { return "giant-lairs:" + slug + "-unlocked" }
func chestsAttr(slug string) string   { return "giant-lairs:" + slug + "-chests-opened" }
