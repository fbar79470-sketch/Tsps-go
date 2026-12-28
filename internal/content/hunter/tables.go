package hunter

//go:generate go run gen_tables.go

import (
	"fmt"
	"sort"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Tables carries everything the Hunter port resolves from the
// rev-242 cache at load (Data.Hunter.js's build, plus the seven
// data JSONs in tables_data.go). Ids resolve from the cache —
// TS enum keys lower-cased where that IS the gameval name
// ("hammer", "bones"), else through the probed alias maps in
// aliases.go (TS *Identifiers.ts names are mostly not rev-242
// gamevals: "bird_snare" is no obj, the obj gameval is
// "hunting_ojibway_bird_snare") — never hardcoded in the
// handlers; a failed resolution fails the load, as TS does
// (Data.Hunter.js:121-141 throws on a non-integer id).
//
// The JSON-derived rows (tables_data.go) carry item/NPC enum
// keys as strings and are resolved the same way at load; a
// null impling-loot item transcribes as "" and resolves to
// item id -1 (the empty roll, Catching.Hunter.js rewards).

// Tables is the loaded Hunter table set.
type Tables struct {
	defs *cache.CacheDefinitions

	// Traps maps trap key -> its row (Data.Hunter.js:12-49).
	Traps map[string]*TrapRow
	// Creatures is the creature table in TS order, plus the
	// NPC-id index (Data.Hunter.js:50-77).
	Creatures     []*CreatureRow
	CreatureByNPC map[int]*CreatureRow
	// CatchLines maps NPC id -> its non-default checked-catch
	// lines (Data.Hunter.js:121-126).
	CatchLines map[int][]string
	// Butterflies is the butterfly/moth table in TS order,
	// plus the NPC-id index (Data.Hunter.js:80-93).
	Butterflies    []*ButterflyRow
	ButterflyByNPC map[int]*ButterflyRow
	// Implings is the impling table in TS order, plus the key
	// and jar indexes (Data.Hunter.js:94-105).
	Implings     []*ImplingRow
	ImplingByKey map[string]*ImplingRow
	ImplingByJar map[int]*ImplingRow
	// Falconry is the falconry table in TS order, plus the
	// NPC-id index (Data.Hunter.js:106-111).
	Falconry      []*FalconryRow
	FalconryByNPC map[int]*FalconryRow
	// Birdhouses is the birdhouse table in TS order, plus the
	// item-id index (Data.Hunter.js:112-116).
	Birdhouses      []*BirdhouseRow
	BirdhouseByItem map[int]*BirdhouseRow
	// AerialFish is the aerial-fishing table in TS order, plus
	// the item-id index (Data.Hunter.js:117-120).
	AerialFish       []*AerialFishRow
	AerialFishByItem map[int]*AerialFishRow

	// Herbiboar trail graph (herbiboar-data.json): starts and
	// ends are plane-0 tiles; edges carry their varbit and
	// named end nodes.
	HerbiboarStarts []game.Location
	HerbiboarEnds   []game.Location
	HerbiboarEdges  []HerbiboarEdge

	// ImplingLoot maps species key -> its weighted loot rows
	// (impling-loot.json). A row with ItemID -1 is the empty
	// roll (a null JSON item).
	ImplingLoot map[string][]LootRow
	// ImplingSpawnPoints are the 31 overworld spawn tiles;
	// ImplingSpawnPrifddinas is the Prifddinas tile;
	// ImplingSpawnTables maps low/mid/high -> species weights
	// (impling-spawns.json).
	ImplingSpawnPoints     []game.Location
	ImplingSpawnPrifddinas game.Location
	ImplingSpawnTables     map[string]map[string]int
	// LuckyLoot maps clue tier -> its weighted rows
	// (lucky-loot.json).
	LuckyLoot map[string][]LootRow
	// SackLoot maps sack tier -> its weighted rows
	// (sack-loot.json).
	SackLoot map[string][]LootRow
	// RumourTasks is the rumour table in JSON order
	// (rumour-data.json).
	RumourTasks []*RumourTaskRow
	// TrackingCreatures maps species key -> its row, and
	// TrackingSegments is the trail-segment table in JSON
	// order (tracking-data.json).
	TrackingCreatures map[string]*TrackingCreatureRow
	TrackingSegments  []*TrackingSegmentRow

	// HammerIDs are the hammer tool ids (HAMMER, IMCANDO_HAMMER,
	// IMCANDO_HAMMER_OFF_HAND_ — Context.Hunter.js hasTool)
	// and KnifeIDs the knife tool ids (KNIFE, FLETCHING_KNIFE).
	HammerIDs []int
	KnifeIDs  []int
	// GuildHunterHeadwear/Top/Legs/Boots are the guild hunter
	// outfit piece ids (Context.Hunter.js outfit).
	GuildHunterHeadwear int
	GuildHunterTop      int
	GuildHunterLegs     int
	GuildHunterBoots    int
	// AerialFishingSpot is the fishing-spot NPC id for aerial
	// fishing (Runtime.Hunter.js npcRoute range 9).
	AerialFishingSpot int
	// ReleaseLines maps a caught-creature item id to its
	// release spam line (Runtime.Hunter.js releaseLine).
	ReleaseLines map[int]string
}

// TrapRow is one resolved trap-def row.
type TrapRow struct {
	Key                      string
	Level                    int
	Item                     int // -1 when the family has no trap item
	LureRange                int
	Idle                     int
	Failing                  int
	Fail                     int
	Setting                  int
	Tree                     int
	IdleTree                 int
	Animation                int
	LayTicks                 int
	ResetLayTicks            int
	LureTicks                int
	LayMessage               string
	LaySound                 int
	LayAreaSound             bool
	Dismantle                int
	DismantleSound           int
	DismantleTicks           int
	DismantleSoundFirst      bool
	TrappingSound            int
	FullSound                int
	CatchSound               int
	SettingAnimation         int
	KeepsAnimation           bool
	ResetDelay               int
	ResetSettingLead         int
	CaughtDismantleAreaSound bool
	CaughtSuffix             string
	CollapseMessage          string
	CollapseChat             int
	Knife                    bool
	Logs                     bool
	Max                      int
	Bait                     int // -1 when the family takes no bait
	NoBait                   bool
	NoSmoke                  bool
	Refusal                  string
	Inputs                   []TrapInputRow
}

// TrapInputRow is one resolved [item, amount] trap input.
type TrapInputRow struct {
	Item   int
	Amount int
}

// CreatureLootRow is one resolved [item, min, max] loot entry.
type CreatureLootRow struct {
	Item int
	Min  int
	Max  int
}

// CreatureRow is one resolved creature row.
type CreatureRow struct {
	Key    string // TS enum key (e.g. "CHINCHOMPA")
	NPC    int
	Trap   string
	Level  int
	XP     float64
	Caught int
	Low    int
	High   int
	Loot   []CreatureLootRow
}

// ButterflyRow is one resolved butterfly/moth row.
type ButterflyRow struct {
	NPC        int
	Jar        int
	Level      int
	XP         float64
	Hands      int
	HandsXP    float64
	Boost      string // skill name, or "restore" (sunlight moth)
	BoostSkill int    // game skill index, or -1 for "restore"
	Low        int
	High       int
	HandsLow   int
	HandsHigh  int
	Release    int // spotanim id
}

// ImplingRow is one resolved impling row.
type ImplingRow struct {
	Key         string
	Level       int
	Hands       int
	XP          float64
	PuroXP      float64
	Low         int
	High        int
	Jar         int
	PuroRespawn int
	NPCs        []int
}

// FalconryRow is one resolved falconry row.
type FalconryRow struct {
	NPC    int
	Level  int
	XP     float64
	Fur    int
	Falcon int
	Meat   int // -1 when null
	Low    int
	High   int
}

// BirdhouseRow is one resolved birdhouse row.
type BirdhouseRow struct {
	Item     int
	Logs     int
	Crafting int
	Level    int
	CraftXP  float64
	XP       float64
	Index    int
}

// AerialFishRow is one resolved aerial-fishing row.
type AerialFishRow struct {
	Item      int
	Hunter    int
	Fishing   int
	HunterXP  float64
	FishingXP float64
	CookingXP float64
}

// HerbiboarEdge is one resolved herbiboar trail edge: its
// varbit and its two named end nodes.
type HerbiboarEdge struct {
	Varbit int
	From   HerbiboarNode
	To     HerbiboarNode
}

// HerbiboarNode is one named trail node.
type HerbiboarNode struct {
	Name string
	At   game.Location
}

// herbiboarNode is the generated (unresolved) node form:
// [name, x, y].
type herbiboarNode struct {
	Name string
	X    int
	Y    int
}

// herbiboarEdge is the generated (unresolved) edge form.
type herbiboarEdge struct {
	Varbit int
	From   herbiboarNode
	To     herbiboarNode
}

// LootRow is one resolved weighted loot row: the item id (-1
// for a null JSON item), the roll weight, the amount range,
// and whether the roll yields the noted form.
type LootRow struct {
	ItemID int
	Weight float64
	Min    int
	Max    int
	Noted  bool
}

// lootRow is the generated (unresolved) loot row: the item
// enum key ("" for a null JSON item).
type lootRow struct {
	Item   string
	Weight float64
	Min    int
	Max    int
	Noted  bool
}

// lootTable is one generated weighted loot table.
type lootTable struct {
	Key  string
	Rows []lootRow
}

// spawnTable is one generated impling spawn weight table.
type spawnTable struct {
	Key     string
	Weights map[string]int
}

// rumourTaskRow is one generated rumour task row.
type rumourTaskRow struct {
	Name    string
	NPC     string
	Level   int
	Part    string
	Masters []int
}

// RumourTaskRow is one resolved rumour task row.
type RumourTaskRow struct {
	Name    string
	NPC     int
	Level   int
	Part    int
	Masters []int
}

// trackingCreatureRow is one generated tracking species row.
type trackingCreatureRow struct {
	Key    string
	Level  int
	XP     float64
	Loot   []string
	Limit  int
	Finals [][3]int
}

// TrackingCreatureRow is one resolved tracking species row.
type TrackingCreatureRow struct {
	Key    string
	Level  int
	XP     float64
	Loot   []int // resolved item ids, in JSON order
	Limit  int
	Finals []game.Location
}

// trackingSegmentRow is one generated tracking segment row.
type trackingSegmentRow struct {
	Kebbit     string
	Varbit     int
	Start      [3]int
	End        [3]int
	Burrow     bool
	Inverted   bool
	HasTrigger bool
	Trigger    [3]int
	Tunnel     bool
}

// TrackingSegmentRow is one resolved tracking segment row:
// Trigger is nil when the JSON carries none.
type TrackingSegmentRow struct {
	Kebbit   string
	Varbit   int
	Start    game.Location
	End      game.Location
	Burrow   bool
	Inverted bool
	Trigger  *game.Location
	Tunnel   bool // the segment continues through a tunnel
}

// LoadFromCache resolves the Hunter tables against the cache.
// A nil defs loads an empty (unresolved) Tables: the wiring
// installs tables only when defs exist, and handlers fail
// closed on an unresolved table, as the other content packages
// do. With defs present, any unresolvable name fails the load
// (Data.Hunter.js:121-141), listing every missing name.
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	t := &Tables{
		defs:               defs,
		Traps:              map[string]*TrapRow{},
		CreatureByNPC:      map[int]*CreatureRow{},
		CatchLines:         map[int][]string{},
		ButterflyByNPC:     map[int]*ButterflyRow{},
		ImplingByKey:       map[string]*ImplingRow{},
		ImplingByJar:       map[int]*ImplingRow{},
		FalconryByNPC:      map[int]*FalconryRow{},
		BirdhouseByItem:    map[int]*BirdhouseRow{},
		AerialFishByItem:   map[int]*AerialFishRow{},
		ImplingLoot:        map[string][]LootRow{},
		ImplingSpawnTables: map[string]map[string]int{},
		LuckyLoot:          map[string][]LootRow{},
		SackLoot:           map[string][]LootRow{},
		TrackingCreatures:  map[string]*TrackingCreatureRow{},
		ReleaseLines:       map[int]string{},
	}
	if defs == nil {
		return t, nil
	}
	missing := []string{}
	obj := func(key string) int {
		if key == "" {
			return -1
		}
		lower := strings.ToLower(key)
		if id, ok, _ := defs.GetObjId(lower); ok && id > 0 {
			return id
		}
		if gv, ok := itemGamevals[lower]; ok {
			if id, ok, _ := defs.GetObjId(gv); ok && id > 0 {
				return id
			}
		}
		missing = append(missing, "obj:"+key)
		return -1
	}
	npc := func(key string) int {
		lower := strings.ToLower(key)
		if id, ok, _ := defs.GetNpcId(lower); ok && id > 0 {
			return id
		}
		if gv, ok := npcGamevals[lower]; ok {
			if id, ok, _ := defs.GetNpcId(gv); ok && id > 0 {
				return id
			}
		}
		missing = append(missing, "npc:"+key)
		return -1
	}
	loc := func(name string) int {
		if name == "" {
			return -1
		}
		lower := strings.ToLower(name)
		if id, ok, _ := defs.GetLocId(lower); ok && id > 0 {
			return id
		}
		if gv, ok := locGamevals[lower]; ok {
			if id, ok, _ := defs.GetLocId(gv); ok && id > 0 {
				return id
			}
		}
		missing = append(missing, "loc:"+name)
		return -1
	}
	spotanim := func(name string) int {
		id, ok, _ := defs.GetSpotanimId(name)
		if !ok || id <= 0 {
			missing = append(missing, "spotanim:"+name)
			return -1
		}
		return id
	}

	// Traps (Data.Hunter.js:12-49). A stage loc named "" is
	// unset in TS, not a missing id.
	for _, def := range trapDefs {
		row := &TrapRow{
			Key: def.Key, Level: def.Level, LureRange: def.LureRange,
			Idle: loc(def.Idle), Failing: loc(def.Failing), Fail: loc(def.Fail),
			Setting: loc(def.Setting), Tree: loc(def.Tree), IdleTree: loc(def.IdleTree),
			Animation: def.Animation, LayTicks: def.LayTicks, ResetLayTicks: def.ResetLayTicks,
			LureTicks: def.LureTicks, LayMessage: def.LayMessage, LaySound: def.LaySound,
			LayAreaSound: def.LayAreaSound, Dismantle: def.Dismantle,
			DismantleSound: def.DismantleSound, DismantleTicks: def.DismantleTicks,
			DismantleSoundFirst: def.DismantleSoundFirst, TrappingSound: def.TrappingSound,
			FullSound: def.FullSound, CatchSound: def.CatchSound,
			SettingAnimation: def.SettingAnimation, KeepsAnimation: def.KeepsAnimation,
			ResetDelay: def.ResetDelay, ResetSettingLead: def.ResetSettingLead,
			CaughtDismantleAreaSound: def.CaughtDismantleAreaSound, CaughtSuffix: def.CaughtSuffix,
			CollapseMessage: def.CollapseMessage, CollapseChat: def.CollapseChat,
			Knife: def.Knife, Logs: def.Logs, Max: def.Max,
			NoBait: def.NoBait, NoSmoke: def.NoSmoke, Refusal: def.Refusal,
		}
		row.Item = obj(def.Item)
		row.Bait = obj(def.Bait)
		for _, in := range def.Inputs {
			row.Inputs = append(row.Inputs, TrapInputRow{Item: obj(in.Item), Amount: in.Amount})
		}
		t.Traps[def.Key] = row
	}
	// Creatures (Data.Hunter.js:50-77).
	for _, def := range creatureDefs {
		row := &CreatureRow{
			Key: def.NPC, NPC: npc(def.NPC), Trap: def.Trap, Level: def.Level, XP: def.XP,
			Caught: loc(def.Caught), Low: def.Low, High: def.High,
		}
		for _, l := range def.Loot {
			row.Loot = append(row.Loot, CreatureLootRow{Item: obj(l.Item), Min: l.Min, Max: l.Max})
		}
		t.Creatures = append(t.Creatures, row)
		if row.NPC > 0 {
			t.CreatureByNPC[row.NPC] = row
		}
	}
	// Catch lines (Data.Hunter.js:121-126).
	for key, lines := range catchLines {
		id := npc(key)
		if id > 0 {
			t.CatchLines[id] = append([]string(nil), lines...)
		}
	}
	// Butterflies (Data.Hunter.js:80-93).
	boostSkill := map[string]int{
		"Attack": game.SkillAttack, "Defence": game.SkillDefence,
		"Hitpoints": game.SkillHitpoints, "Strength": game.SkillStrength,
		"Prayer": game.SkillPrayer,
	}
	for _, def := range butterflyDefs {
		skill, ok := boostSkill[def.Boost]
		if !ok {
			skill = -1 // "restore" (sunlight moth)
		}
		row := &ButterflyRow{
			NPC: npc(def.NPC), Jar: obj(def.Jar), Level: def.Level, XP: def.XP,
			Hands: def.Hands, HandsXP: def.HandsXP, Boost: def.Boost, BoostSkill: skill,
			Low: def.Low, High: def.High, HandsLow: def.HandsLow, HandsHigh: def.HandsHigh,
			Release: spotanim(def.Release),
		}
		t.Butterflies = append(t.Butterflies, row)
		if row.NPC > 0 {
			t.ButterflyByNPC[row.NPC] = row
		}
	}
	// Implings (Data.Hunter.js:94-105). NPCs are the variants
	// of the species: the TS regex ^KEY_IMPLING(_\d+)?$ matches
	// TS enum keys, not rev-242 gamevals (baby implings are
	// ii_impling_type_1 / _maze), so the gameval lists come
	// from implingNPCGamevals (aliases.go, probed).
	for _, def := range implingDefs {
		row := &ImplingRow{
			Key: def.Key, Level: def.Level, Hands: def.Hands, XP: def.XP,
			PuroXP: def.PuroXP, Low: def.Low, High: def.High,
			Jar: obj(def.Key + "_IMPLING_JAR"),
		}
		if def.Key == "EARTH" || def.Key == "ESSENCE" {
			row.PuroRespawn = 50
		} else {
			row.PuroRespawn = 7
		}
		for _, gv := range implingNPCGamevals[def.Key] {
			if id, ok, _ := defs.GetNpcId(gv); ok && id > 0 {
				row.NPCs = append(row.NPCs, id)
			}
		}
		sort.Ints(row.NPCs)
		if len(row.NPCs) == 0 {
			missing = append(missing, "npc:"+def.Key+"_IMPLING")
		}
		t.Implings = append(t.Implings, row)
		t.ImplingByKey[def.Key] = row
		if row.Jar > 0 {
			t.ImplingByJar[row.Jar] = row
		}
	}
	// Falconry (Data.Hunter.js:106-111).
	for _, def := range falconryDefs {
		row := &FalconryRow{
			NPC: npc(def.NPC), Level: def.Level, XP: def.XP,
			Fur: obj(def.Fur), Falcon: npc(def.Falcon), Meat: obj(def.Meat),
		}
		switch def.NPC {
		case "SPOTTED_KEBBIT":
			row.Low, row.High = 26, 310
		case "DARK_KEBBIT":
			row.Low, row.High = 0, 253
		default:
			row.Low, row.High = 0, 205
		}
		t.Falconry = append(t.Falconry, row)
		if row.NPC > 0 {
			t.FalconryByNPC[row.NPC] = row
		}
	}
	// Birdhouses (Data.Hunter.js:112-116).
	for _, def := range birdhouseDefs {
		row := &BirdhouseRow{
			Item: obj(def.Item), Logs: obj(def.Logs), Crafting: def.Crafting,
			Level: def.Level, CraftXP: def.CraftXP, XP: def.XP, Index: def.Index,
		}
		t.Birdhouses = append(t.Birdhouses, row)
		if row.Item > 0 {
			t.BirdhouseByItem[row.Item] = row
		}
	}
	// Aerial fish (Data.Hunter.js:117-120).
	for _, def := range aerialFishDefs {
		row := &AerialFishRow{
			Item: obj(def.Item), Hunter: def.Hunter, Fishing: def.Fishing,
			HunterXP: def.HunterXP, FishingXP: def.FishingXP, CookingXP: def.CookingXP,
		}
		t.AerialFish = append(t.AerialFish, row)
		if row.Item > 0 {
			t.AerialFishByItem[row.Item] = row
		}
	}
	// Herbiboar trail graph (herbiboar-data.json).
	for _, p := range herbiboarStarts {
		t.HerbiboarStarts = append(t.HerbiboarStarts, game.Location{X: p[0], Y: p[1], Z: 0})
	}
	for _, p := range herbiboarEnds {
		t.HerbiboarEnds = append(t.HerbiboarEnds, game.Location{X: p[0], Y: p[1], Z: 0})
	}
	for _, e := range herbiboarEdges {
		t.HerbiboarEdges = append(t.HerbiboarEdges, HerbiboarEdge{
			Varbit: e.Varbit,
			From:   HerbiboarNode{Name: e.From.Name, At: game.Location{X: e.From.X, Y: e.From.Y, Z: 0}},
			To:     HerbiboarNode{Name: e.To.Name, At: game.Location{X: e.To.X, Y: e.To.Y, Z: 0}},
		})
	}
	// Weighted loot tables (impling-loot, lucky-loot, sack-loot).
	resolveLoot := func(tables []lootTable, dst map[string][]LootRow) {
		for _, table := range tables {
			rows := make([]LootRow, 0, len(table.Rows))
			for _, r := range table.Rows {
				rows = append(rows, LootRow{ItemID: obj(r.Item), Weight: r.Weight, Min: r.Min, Max: r.Max, Noted: r.Noted})
			}
			dst[table.Key] = rows
		}
	}
	resolveLoot(implingLootTables, t.ImplingLoot)
	resolveLoot(luckyLootTables, t.LuckyLoot)
	resolveLoot(sackLootTables, t.SackLoot)
	// Impling spawns (impling-spawns.json).
	for _, p := range implingSpawnPoints {
		t.ImplingSpawnPoints = append(t.ImplingSpawnPoints, game.Location{X: p[0], Y: p[1], Z: 0})
	}
	t.ImplingSpawnPrifddinas = game.Location{X: implingSpawnPrifddinas[0], Y: implingSpawnPrifddinas[1], Z: 0}
	for _, table := range implingSpawnTables {
		t.ImplingSpawnTables[table.Key] = table.Weights
	}
	// Rumours (rumour-data.json). RAZOR_BACKED_KEBBIT has no
	// NPC id in TS either (Rumours.Hunter.js:27 special-cases
	// it: the task is a tracking creature, not a spawned NPC),
	// so it resolves to -1 without failing the load.
	for _, r := range rumourTaskRows {
		npcID := -1
		if r.NPC != "RAZOR_BACKED_KEBBIT" {
			npcID = npc(r.NPC)
		}
		t.RumourTasks = append(t.RumourTasks, &RumourTaskRow{
			Name: r.Name, NPC: npcID, Level: r.Level, Part: obj(r.Part),
			Masters: append([]int(nil), r.Masters...),
		})
	}
	// Tracking (tracking-data.json). Segment varbits must
	// exist in the cache (Tracking.Hunter.js:15-16 throws
	// otherwise).
	for _, c := range trackingCreatureRows {
		row := &TrackingCreatureRow{
			Key: c.Key, Level: c.Level, XP: c.XP, Limit: c.Limit,
		}
		for _, item := range c.Loot {
			row.Loot = append(row.Loot, obj(item))
		}
		for _, f := range c.Finals {
			row.Finals = append(row.Finals, game.Location{X: f[0], Y: f[1], Z: f[2]})
		}
		t.TrackingCreatures[c.Key] = row
	}
	for _, s := range trackingSegmentRows {
		if defs.GetVarbit(s.Varbit) == nil {
			missing = append(missing, fmt.Sprintf("varbit:%d", s.Varbit))
		}
		row := &TrackingSegmentRow{
			Kebbit: s.Kebbit, Varbit: s.Varbit, Burrow: s.Burrow, Inverted: s.Inverted,
			Tunnel: s.Tunnel,
			Start:  game.Location{X: s.Start[0], Y: s.Start[1], Z: s.Start[2]},
			End:    game.Location{X: s.End[0], Y: s.End[1], Z: s.End[2]},
		}
		if s.HasTrigger {
			loc := game.Location{X: s.Trigger[0], Y: s.Trigger[1], Z: s.Trigger[2]}
			row.Trigger = &loc
		}
		t.TrackingSegments = append(t.TrackingSegments, row)
	}
	// Context tools and outfit pieces (Context.Hunter.js
	// hasTool / outfit).
	t.HammerIDs = []int{obj("HAMMER"), obj("IMCANDO_HAMMER"), obj("IMCANDO_HAMMER_OFF_HAND_")}
	t.KnifeIDs = []int{obj("KNIFE"), obj("FLETCHING_KNIFE")}
	t.GuildHunterHeadwear = obj("GUILD_HUNTER_HEADWEAR")
	t.GuildHunterTop = obj("GUILD_HUNTER_TOP")
	t.GuildHunterLegs = obj("GUILD_HUNTER_LEGS")
	t.GuildHunterBoots = obj("GUILD_HUNTER_BOOTS")
	// Aerial fishing spot + release lines (Runtime.Hunter.js
	// npcRoute / releaseLine). The line follows the creature
	// row's key; the adult tecu salamander item is not a
	// creature loot row, so it resolves directly.
	t.AerialFishingSpot = npc("FISHING_SPOT_12")
	for _, row := range t.Creatures {
		if len(row.Loot) == 0 {
			continue
		}
		switch row.Key {
		case "FERRET":
			t.ReleaseLines[row.Loot[0].Item] = "You release the ferret and it runs away."
		case "SWAMP_LIZARD":
			t.ReleaseLines[row.Loot[0].Item] = "You release the lizard and it darts away."
		case "ORANGE_SALAMANDER", "RED_SALAMANDER", "BLACK_SALAMANDER", "TECU_SALAMANDER":
			t.ReleaseLines[row.Loot[0].Item] = "You release the salamander and it darts away."
		}
	}
	t.ReleaseLines[obj("TECU_SALAMANDER")] = "You release the salamander and it darts away."

	if len(missing) > 0 {
		return nil, fmt.Errorf("hunter tables: unresolved: %s", strings.Join(missing, ", "))
	}
	return t, nil
}

// itemName resolves an item id to its display name via the
// tables' definitions, or "" when unknown.
func (t *Tables) itemName(id int) string {
	if t == nil || t.defs == nil {
		return ""
	}
	if obj := t.defs.GetItem(id); obj != nil {
		return obj.Name
	}
	return ""
}
