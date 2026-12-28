// Thieving tables: the transcribed upstream data plus the cache
// resolution that turns gameval names into ids at load.
//
// Pickpocket targets and loot come from
// server/plugins/skills/data/pickpocketing.json (SHA-256
// d0f87a151fcf0590fb23d4ed7a212d790a8c35d95010a2976d1c491a37a6a1b4)
// via the generator in /tmp/gen_thieving_tables.py — its output
// lives in tables_gen.go, never edited by hand. Stall, SoulChest,
// Dorgesh and blackjack tables are transcribed below from their
// unit files with line citations, following the Phase 33 precedent:
// values transcribed into Go source, ids resolved from the rev-242
// cache at load, never hardcoded.
package thieving

import (
	"errors"
	"fmt"
	"strings"

	"osrs-go-server/internal/cache"
)

// targetRow is one pickpocketing.json target (Pickpocket.Thieving.js
// TARGETS, data order). XP is stored as tenths: TS stores fractional
// XP (14.5, 22.2, 306.9), Go stores whole XP, so grants truncate
// (Phase 53 epsilon form — see common.go grantXp).
type targetRow struct {
	Key  string
	Name string
	// NPCs are the definition names that claim this target.
	NPCs []string
	// IDs, when set, is the only claim: an NPC id in this list
	// wins over a name-only target (targetFor,
	// Pickpocket.Thieving.js:128-132).
	IDs []int
	// Level is the Thieving level required.
	Level int
	// XPTenths is the XP per success, in tenths.
	XPTenths int
	// Low/High are the skilling-chart bounds out of 256.
	Low, High int
	// StunDamage is the [min, max] stun damage on a failure.
	StunDamage [2]int
	// PetBase is the pet-roll base for the thieving:success emit.
	PetBase int
	// CoinPouchID is the target's coin pouch item id (0: none).
	CoinPouchID int
	// PouchCoins is the [min, max] coins one pouch holds.
	PouchCoins [2]int
	// QuestKey/QuestName gate the target until the quest is
	// complete (questComplete, Pickpocket.Thieving.js:113-118).
	QuestKey, QuestName string
	// LootQuestKey/LootQuestName is the quest whose completion
	// switches rateAfterQuest rates on (tableRate, :198-201).
	LootQuestKey, LootQuestName string
	// Requirement is an extra gate: "fireCape" for tzhaar_hur
	// (requirementMessage, :175-183).
	Requirement string
	// Option is the NPC-click option when it is not
	// "Pickpocket" (digsite_workman: "Steal-from").
	Option string
	// Channel is "game" when the target's lines go to the game
	// channel instead of spam (digsite_workman).
	Channel string
	// SuccessTicks is the ticks a success takes to resolve
	// (workman: 3, default 1).
	SuccessTicks int
	// MessageName overrides the "the <name>" message form.
	MessageName string
	// MessageNames names single NPCs, by id or by name
	// (messageName, :137-143). Keys are the JSON's string keys:
	// an NPC id ("2540") or an NPC name ("Martin").
	MessageNames map[string]string
	// ProperNames names the NPC by its own name ("the Master
	// Farmer" is a MessageNames entry; Fremennik citizens and
	// vyres/elves use their own names).
	ProperNames bool
	// LootLines is "count" when the loot line counts the items
	// (Master Farmer seeds, lootLine, :189-196).
	LootLines string
	// CatchLine is the NPC's line on a failure.
	CatchLine string
	// CatchLines overrides it per NPC id (string keys).
	CatchLines map[string]string
	// AttemptLine/SuccessLine override the default attempt /
	// success lines (digsite_workman).
	AttemptLine, SuccessLine string
	// ChanceBonus, Painless and PickpocketAnimation are
	// runtime overrides set by a thieving:pickpocket-target
	// consumer (a league fragment / Blackjacking's
	// unconscious animation 827), never transcribed: the
	// attempt copies the row and sets them on the copy
	// (pickpocket, Pickpocket.Thieving.js:541-545).
	ChanceBonus         int
	Painless            bool
	PickpocketAnimation int
}

// lootRow is one always/first/table entry of one target
// (pickpocketing.json, in target order then section order).
type lootRow struct {
	TargetKey string
	// Section is "always", "first" or "table".
	Section string
	// ID is the item id (0 for a clue entry: the clue scroll id
	// depends on X Marks the Spot, so it is picked at roll time).
	ID int
	// Amount is the [min, max] amount.
	Amount [2]int
	// Rate is the roll rate ("n/d", "Always" or "0").
	Rate string
	// Name is the item's display name (for loot lines).
	Name string
	// Clue is the clue tier ("easy"/"medium"/"hard"/"elite")
	// when this entry is a clue scroll.
	Clue string
	// Steal is the entry's own loot line: a string, or a
	// [singular, plural] pair (lootLine, :189-196).
	Steal any
	// StealName overrides the name in the "count" loot line
	// (Master Farmer hop seeds).
	StealName string
	// RateAfterQuest replaces Rate once the target's loot quest
	// is complete (tableRate, :198-201).
	RateAfterQuest string
	// FarmingRateBase/PerLevel scale the rate with the player's
	// Farming max level, capped at 85 (tableRate, :194-197).
	FarmingRateBase, FarmingRatePerLevel float64
}

// stallRewardRow is one weighted reward of a stall
// (Stalls.Thieving.js rewards: [ItemIdentifiers key, amount,
// weight, optional own line]).
type stallRewardRow struct {
	// Key is the ItemIdentifiers key (e.g. "CAKE").
	Key string
	// Obj is the cache obj gameval name when it differs from
	// the lowercase Key (the TS identifiers are generated from
	// the cache's internal names: SPICE is "spicespot", AIR_RUNE
	// is "airrune", BRONZE_BOLTS is "bolt" — probe-verified in
	// Phase 56 §4.2). Empty means the lowercase Key.
	Obj    string
	Amount int
	Weight int
	// Line is the row's own steal line ("" = the generated
	// stealLine).
	Line string
	// ID is the resolved item id (0 until Load runs).
	ID int
}

// stallRow is one stall (Stalls.Thieving.js STALLS /
// PORT_ROBERTS_STALLS / MOR_UL_REK_STALLS). Name-keyed stalls
// are looked up by definition name (plus Aliases); loc-keyed
// stalls (Port Roberts, Mor Ul Rek) by cache loc name.
type stallRow struct {
	Name    string
	Aliases []string
	// LocName is the cache loc name for a loc-keyed stall.
	LocName string
	// Theft is the theft key (marketthief_<key> varbit +
	// thieving:stall-thefts attribute key).
	Theft string
	Level int
	// XPTenths is the XP per theft, in tenths.
	XPTenths int
	// RespawnTicks is the ticks until a depleted stall restocks.
	RespawnTicks int
	// Minutes is the merchant-marking duration in minutes
	// (0 = the 10-minute default, rememberTheft).
	Minutes int
	Owners  []string
	Guards  []string
	PetBase int
	// AttemptMessage is the spam line on the click ("" = none).
	AttemptMessage string
	// Success is the Ape Atoll success chart [low, high]
	// (0,0 = always succeeds).
	Success [2]int
	// HumanOnly refuses a monkey form (Ape Atoll).
	HumanOnly bool
	// SafeUnderOwner lets a thief stand under the owner
	// unnoticed (bakery).
	SafeUnderOwner bool
	// MarksMerchant records the theft on the merchant
	// (false for Port Roberts and Ape Atoll).
	MarksMerchant bool
	// Depletes swaps in the empty stall (false for Port Roberts).
	Depletes bool
	// StealDelayMs is the click-delay gate (1000 mainland,
	// 3000 Port Roberts).
	StealDelayMs int
	Rewards      []stallRewardRow
	// RareChance is the Mor Ul Rek gem counter's onyx
	// pre-roll denominator (0 = no pre-roll).
	RareChance int
	Rare       []stallRewardRow
}

// soulLootRow is one Isle of Souls chest loot row, out of 200
// (SoulChest.Thieving.js LOOT: [ItemIdentifiers key, min, max,
// weight]).
type soulLootRow struct {
	Key string
	// Obj is the cache obj gameval name when it differs from
	// the lowercase Key (see stallRewardRow.Obj).
	Obj    string
	Min    int
	Max    int
	Weight int
	// ID is the resolved item id (0 until Load runs).
	ID int
}

// dorgeshLootRow is one Dorgesh-Kaan rich chest loot row, each
// 1/15 (DorgeshKaanRichChest.Thieving.js LOOT:
// [ItemIdentifiers key, amount]).
type dorgeshLootRow struct {
	Key string
	// Obj is the cache obj gameval name when it differs from
	// the lowercase Key (see stallRewardRow.Obj).
	Obj    string
	Amount int
	// ID is the resolved item id (0 until Load runs).
	ID int
}

// Tables is the loaded Thieving data: the transcribed rows plus
// every resolved id and index the units read.
type Tables struct {
	Targets []*targetRow
	// TargetsByName maps an NPC definition name to its targets,
	// in data order (TARGETS_BY_NAME).
	TargetsByName map[string][]*targetRow
	// TargetsByKey maps a target key to its row.
	TargetsByKey map[string]*targetRow
	// LootByTarget maps a target key to its loot rows, in
	// section order (always, first, table).
	LootByTarget map[string][]*lootRow
	// PouchCoins maps a coin pouch item id to its [min, max]
	// coins (POUCH_COINS, Pickpocket.Thieving.js:70).
	PouchCoins map[int][2]int

	Stalls []*stallRow
	// StallsByName maps a definition name (plus aliases) to its
	// row; StallsByLoc maps a cache loc name to its row
	// (stallFor, Stalls.Thieving.js:390-392).
	StallsByName map[string]*stallRow
	StallsByLoc  map[string]*stallRow
	// StallOwners is every stall owner name (merchant marking).
	StallOwners []string
	// EmptyStallByID maps a stall object id to its empty
	// counterpart's id (emptyStallId, :228-246).
	EmptyStallByID map[int]int
	// RegionalTheftKey maps a stall object id to its regional
	// theft varbit key (REGIONAL_THEFT_KEYS, :302-308).
	RegionalTheftKey map[int]string
	// MarketStall14ID is the wine stall's object id: other
	// objects share the "Market stall" name (handleStealFromStall,
	// :460).
	MarketStall14ID int
	// BakeryStall2ID is the Hosidius bakery stall's object
	// id: its respawn is 16 ticks, not its row's 4
	// (finishTheft, Stalls.Thieving.js:443).
	BakeryStall2ID int
	// EmptyStallDefaultID is the fallback empty stall
	// (MARKET_STALL, emptyStallId's default).
	EmptyStallDefaultID int

	SoulLoot []*soulLootRow
	// SoulLootTotal is the SoulChest table weight (200).
	SoulLootTotal int
	DorgeshLoot   []*dorgeshLootRow

	// BlackjackCharts maps a pickpocket target key to its
	// knock-out chart [low, high] (KNOCKOUT_CHART,
	// Blackjacking.Thieving.js:100-104).
	BlackjackCharts map[string][2]int
	// SupportedBandits is the six knock-out NPC ids
	// (supported, Blackjacking.Thieving.js:34-37).
	SupportedBandits map[int]bool

	// Resolved ids (0 = unresolvable; Load fails closed on the
	// required ones, listed in the error).
	PickupSeqID      int
	LockedChestSeqID int
	OpenChestSeqID   int
	CastTeleportSeq  int
	BluntPoundSeqID  int
	UnconsciousSeqID int
	ReadySeqID       int
	TeleportGfxID    int
	BusyVarbitID     int
	Door283ID        int
	SoulChestID      int
	SoulChestOpenID  int
	DorgeshChestID   int
	DorgeshOpenID    int
	DorgeshEmptyID   int
	// MarketThiefVarbits maps a theft key to its varbit id,
	// when the cache has one (syncTheft's null guard:
	// missing varbits simply never sync).
	MarketThiefVarbits map[string]int
	// NPCNames maps an NPC id to its cache gameval name
	// (guard lookout, slayer Tables.NPCName precedent).
	NPCNames map[int]string
	// LocNames maps a loc id to its cache gameval name
	// (stallFor's getLocNames lookup).
	LocNames map[int]string
	// CoinsID is the coins item id (995).
	CoinsID int
	// LockpickID / HairClipID are the lockpick item ids.
	LockpickID int
	HairClipID int
	// ClueIDs maps a clue tier ("easy", "medium", "hard",
	// "elite") to [scroll, scroll box] item ids (the
	// pickpocket clue roll: a scroll box after X Marks the
	// Spot). Resolved in Load from the probe-verified
	// gamevals (Phase 56 §4.2).
	ClueIDs map[string][2]int
}

// IDResolver resolves gameval names to ids (the firemaking /
// cooking / herblore resolver shape).
type IDResolver interface {
	ObjID(name string) (int, bool, error)
	LocID(name string) (int, bool, error)
	SeqID(name string) (int, bool, error)
	VarbitID(name string) (int, bool, error)
	NpcID(name string) (int, bool, error)
	SpotanimID(name string) (int, bool, error)
}

// cacheResolver adapts *cache.CacheDefinitions to IDResolver.
type cacheResolver struct{ defs *cache.CacheDefinitions }

func (r cacheResolver) ObjID(name string) (int, bool, error)      { return r.defs.GetObjId(name) }
func (r cacheResolver) LocID(name string) (int, bool, error)      { return r.defs.GetLocId(name) }
func (r cacheResolver) SeqID(name string) (int, bool, error)      { return r.defs.GetSeqId(name) }
func (r cacheResolver) VarbitID(name string) (int, bool, error)   { return r.defs.GetVarbitId(name) }
func (r cacheResolver) NpcID(name string) (int, bool, error)      { return r.defs.GetNpcId(name) }
func (r cacheResolver) SpotanimID(name string) (int, bool, error) { return r.defs.GetSpotanimId(name) }

// LoadFromCache loads the tables over the loaded cache
// definitions (the firemaking/slayer/herblore LoadFromCache shape).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, errors.New("thieving: nil cache definitions")
	}
	t, err := Load(cacheResolver{defs: defs})
	if err != nil {
		return nil, err
	}
	names, err := defs.GetNpcNames()
	if err == nil {
		t.NPCNames = names
	} else {
		t.NPCNames = map[int]string{}
	}
	locNames, err := defs.GetLocNames()
	if err == nil {
		t.LocNames = locNames
	} else {
		t.LocNames = map[int]string{}
	}
	return t, nil
}

// targetFor returns the target an NPC belongs to: one listing
// its id first, then one by name without an id list
// (Pickpocket.Thieving.js:128-132).
func (t *Tables) targetFor(name string, npcID int) *targetRow {
	if t == nil {
		return nil
	}
	targets := t.TargetsByName[name]
	for _, row := range targets {
		for _, id := range row.IDs {
			if id == npcID {
				return row
			}
		}
	}
	for _, row := range targets {
		if len(row.IDs) == 0 {
			return row
		}
	}
	return nil
}

// stallFor returns the stall for an object: the loc-keyed row
// first (Port Roberts / Mor Ul Rek share names), then the
// name-keyed row (stallFor, Stalls.Thieving.js:390-392).
func (t *Tables) stallFor(objectID int, name string) *stallRow {
	if t == nil {
		return nil
	}
	if locName, ok := t.LocNames[objectID]; ok {
		if row, ok := t.StallsByLoc[locName]; ok {
			return row
		}
	}
	return t.StallsByName[name]
}

// minutes returns a stall's merchant-marking duration
// (rememberTheft's 10-minute default).
func (r *stallRow) minutes() int {
	if r == nil || r.Minutes == 0 {
		return 10
	}
	return r.Minutes
}

// ClueItems returns the [scroll, scroll box] item ids for a
// clue tier (the pickpocket clue roll, Pickpocket.Thieving.js:
// a scroll box after X Marks the Spot). Unknown tiers
// return 0, 0.
func (t *Tables) ClueItems(tier string) (scroll, box int) {
	if t == nil {
		return 0, 0
	}
	pair, ok := t.ClueIDs[tier]
	if !ok {
		return 0, 0
	}
	return pair[0], pair[1]
}

// PickpocketNPCNames returns the unique NPC names of targets
// without a custom option, in target order (the
// onNpcsInteraction registration, Pickpocket.Thieving.js:578:
// the Digsite workman has its own Steal-from registration
// because its option is "Steal-from", not "Pickpocket").
func (t *Tables) PickpocketNPCNames() []string {
	if t == nil {
		return nil
	}
	seen := map[string]bool{}
	var names []string
	for _, row := range t.Targets {
		if row.Option != "" {
			continue
		}
		for _, name := range row.NPCs {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return names
}

// Load resolves every transcribed gameval through r and returns
// the tables, failing closed with every missing name listed (the
// firemaking/slayer/herblore resolver shape). Market-thief
// varbits are the one lenient group: TS guards them with a null
// check (syncTheft), so a missing varbit simply never syncs.
func Load(r IDResolver) (*Tables, error) {
	if r == nil {
		return nil, errors.New("thieving: nil id resolver")
	}
	var missing []string
	needObj := func(name string) int {
		id, ok, err := r.ObjID(name)
		if err != nil || !ok {
			missing = append(missing, "obj:"+name)
			return 0
		}
		return id
	}
	needLoc := func(name string) int {
		id, ok, err := r.LocID(name)
		if err != nil || !ok {
			missing = append(missing, "loc:"+name)
			return 0
		}
		return id
	}
	needSeq := func(name string) int {
		id, ok, err := r.SeqID(name)
		if err != nil || !ok {
			missing = append(missing, "seq:"+name)
			return 0
		}
		return id
	}
	needVarbit := func(name string) int {
		id, ok, err := r.VarbitID(name)
		if err != nil || !ok {
			missing = append(missing, "varbit:"+name)
			return 0
		}
		return id
	}
	needNpc := func(name string) int {
		id, ok, err := r.NpcID(name)
		if err != nil || !ok {
			missing = append(missing, "npc:"+name)
			return 0
		}
		return id
	}

	t := &Tables{
		TargetsByName:      map[string][]*targetRow{},
		TargetsByKey:       map[string]*targetRow{},
		LootByTarget:       map[string][]*lootRow{},
		PouchCoins:         map[int][2]int{},
		StallsByName:       map[string]*stallRow{},
		StallsByLoc:        map[string]*stallRow{},
		EmptyStallByID:     map[int]int{},
		RegionalTheftKey:   map[int]string{},
		MarketThiefVarbits: map[string]int{},
		ClueIDs:            map[string][2]int{},
		BlackjackCharts: map[string][2]int{
			"pollnivnian_bandit":         {80, 240},
			"pollnivnian_bearded_bandit": {80, 240},
			"menaphite_thug":             {78, 240},
		},
		SupportedBandits: map[int]bool{},
	}

	// Pickpocket targets + loot (generated rows).
	for i := range targetRows {
		row := &targetRows[i]
		t.Targets = append(t.Targets, row)
		t.TargetsByKey[row.Key] = row
		for _, name := range row.NPCs {
			t.TargetsByName[name] = append(t.TargetsByName[name], row)
		}
		if row.CoinPouchID != 0 {
			t.PouchCoins[row.CoinPouchID] = row.PouchCoins
		}
	}
	for i := range lootRows {
		row := &lootRows[i]
		t.LootByTarget[row.TargetKey] = append(t.LootByTarget[row.TargetKey], row)
	}

	// Blackjack supported NPCs (NpcIdentifiers BANDIT_7..10,
	// MENAPHITE_THUG, MENAPHITE_THUG_2 — the cache gamevals are
	// the Feud internal names, probe-verified §4.2).
	for _, name := range []string{"feud_arabian_guard1_1", "feud_arabian_guard1_2", "feud_arabian_guard2_1", "feud_arabian_guard2_2", "feud_egyptian_doorman_1", "feud_egyptian_doorman_2"} {
		t.SupportedBandits[needNpc(name)] = true
	}

	// Seqs, spotanim, varbits, shared locs and items.
	t.PickupSeqID = needSeq("human_pickuptable")
	t.LockedChestSeqID = needSeq("human_lockedchest")
	t.OpenChestSeqID = needSeq("human_openchest")
	t.CastTeleportSeq = needSeq("human_castteleport")
	t.BluntPoundSeqID = needSeq("human_blunt_pound")
	t.UnconsciousSeqID = needSeq("human_unconscious")
	t.ReadySeqID = needSeq("human_ready")
	if id, ok, err := r.SpotanimID("teleport_casting"); err != nil || !ok {
		missing = append(missing, "spotanim:teleport_casting")
	} else {
		t.TeleportGfxID = id
	}
	t.BusyVarbitID = needVarbit("busy")
	t.Door283ID = needLoc("picklock5")
	t.SoulChestID = needLoc("sw_dungeon_thieving_chest_closed")
	t.SoulChestOpenID = needLoc("sw_dungeon_thieving_chest_open")
	t.DorgeshChestID = needLoc("dorgesh_rich_chest_closed")
	t.DorgeshOpenID = needLoc("dorgesh_rich_chest_open")
	t.DorgeshEmptyID = needLoc("dorgesh_rich_chest_closed_empty")
	t.CoinsID = needObj("coins")
	t.LockpickID = needObj("lockpick")
	t.HairClipID = needObj("kr_hairclip")
	// Clue scrolls / scroll boxes (probe-verified §4.2:
	// the scroll gamevals are the trail_* names, the boxes
	// the league_clue_box_* names).
	t.ClueIDs["easy"] = [2]int{needObj("trail_clue_easy_simple001"), needObj("league_clue_box_easy")}
	t.ClueIDs["medium"] = [2]int{needObj("trail_clue_medium_sextant001"), needObj("league_clue_box_medium")}
	t.ClueIDs["hard"] = [2]int{needObj("trail_clue_hard_map001"), needObj("league_clue_box_hard")}
	t.ClueIDs["elite"] = [2]int{needObj("trail_elite_emote_exp1"), needObj("league_clue_box_elite")}
	t.MarketStall14ID = needLoc("rag_market_stall")
	t.BakeryStall2ID = needLoc("hos_stall_bread")
	t.EmptyStallDefaultID = needLoc("market")

	// Stall rewards resolve by ItemIdentifiers key (lowercase
	// cache obj name, or the row's Obj override when the
	// internal gameval differs).
	resolveRewards := func(rows []stallRewardRow) {
		for i := range rows {
			name := rows[i].Obj
			if name == "" {
				name = strings.ToLower(rows[i].Key)
			}
			rows[i].ID = needObj(name)
		}
	}
	for i := range stallRows {
		row := &stallRows[i]
		t.Stalls = append(t.Stalls, row)
		if row.LocName != "" {
			t.StallsByLoc[row.LocName] = row
		} else {
			t.StallsByName[row.Name] = row
			for _, alias := range row.Aliases {
				t.StallsByName[alias] = row
			}
		}
		t.StallOwners = append(t.StallOwners, row.Owners...)
		resolveRewards(row.Rewards)
		resolveRewards(row.Rare)
	}
	// Dedup the owner list, keeping data order.
	seenOwner := map[string]bool{}
	owners := t.StallOwners[:0]
	for _, name := range t.StallOwners {
		if !seenOwner[name] {
			seenOwner[name] = true
			owners = append(owners, name)
		}
	}
	t.StallOwners = owners

	// Empty-stall counterparts (emptyStallId,
	// Stalls.Thieving.js:228-246).
	for _, pair := range emptyStallPairs {
		for _, from := range pair.from {
			t.EmptyStallByID[needLoc(from)] = needLoc(pair.to)
		}
	}

	// Regional theft varbit keys (REGIONAL_THEFT_KEYS,
	// Stalls.Thieving.js:302-308).
	for _, pair := range regionalTheftKeys {
		t.RegionalTheftKey[needLoc(pair.loc)] = pair.key
	}

	// Market-thief varbits, lenient (syncTheft's null guard):
	// resolve every theft key the tables use; a missing one
	// simply never syncs.
	theftKeys := map[string]bool{}
	for _, row := range t.Stalls {
		if row.Theft != "" {
			theftKeys[row.Theft] = true
		}
	}
	for _, key := range regionalTheftKeys {
		theftKeys[key.key] = true
	}
	for key := range theftKeys {
		if id, ok, err := r.VarbitID("marketthief_" + key); err == nil && ok {
			t.MarketThiefVarbits[key] = id
		}
	}

	// SoulChest + Dorgesh loot (Obj override when the internal
	// gameval differs from the lowercase key).
	objName := func(key, override string) string {
		if override != "" {
			return override
		}
		return strings.ToLower(key)
	}
	for i := range soulLootRows {
		row := &soulLootRows[i]
		row.ID = needObj(objName(row.Key, row.Obj))
		t.SoulLoot = append(t.SoulLoot, row)
		t.SoulLootTotal += row.Weight
	}
	for i := range dorgeshLootRows {
		row := &dorgeshLootRows[i]
		row.ID = needObj(objName(row.Key, row.Obj))
		t.DorgeshLoot = append(t.DorgeshLoot, row)
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("thieving: unresolvable gamevals: %s", strings.Join(missing, ", "))
	}
	return t, nil
}
