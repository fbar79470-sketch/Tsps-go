package slayer

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
)

// Data: the cache's own Slayer tables (Data.Slayer.js) plus the
// transcribed JSON tables (tables.go). All ids resolve at load
// through cache gamevals, never hardcoded; a gameval that fails
// to resolve is a load error (a data gap, not a silent skip),
// except the snapshot varps and the block-slot varbits, which
// TS skips when unresolvable (State.Slayer.js: persisted() /
// Tasks.blockedTaskIds).

// NPC params (Data.Slayer.js: NPC_TASK_PARAM / NPC_BOSS_PARAM).
const (
	npcTaskParam = 50
	npcBossParam = 1361
	// bossSubtable is the "Boss" task's sub-list id (BOSS_SUBTABLE).
	bossSubtable = 1
	// bossTaskID is the "Boss" task's id (BOSS_TASK_ID).
	bossTaskID = 98
	// mortimerID is Mortimer's master id (MORTIMER).
	mortimerID = 10
	// krystiliaID is Krystilia's master id (KRYSTILIA).
	krystiliaID = 7
	// konarID is Konar's master id (KONAR).
	konarID = 8
	// thirdChoiceTasks is the Mortimer tasks completed before he
	// offers a third choice (THIRD_CHOICE_TASKS).
	thirdChoiceTasks = 50
)

// modifier IDs (Data.Slayer.js: MODIFIER).
const (
	modifierPoints          = 1
	modifierQuantity        = 2
	modifierClues           = 3
	modifierSuperiorUniques = 4
	modifierXP              = 5
)

// masterRow is one slayer-masters.json masters entry (tables.go).
type masterRow struct {
	Names         []string
	Blocks        string
	Combat        int
	Slayer        int
	Points        int
	BlockCost     int
	ReplacesTasks bool
	Wilderness    bool
	Locations     bool
	Bosses        []int
}

// taskQuest is one slayer-masters.json taskQuests entry.
type taskQuest struct {
	Any     []string
	Started bool
}

// areaBox is one slayer-areas.json areas entry.
type areaBox struct {
	Name  string
	Boxes [][4]int
}

// finisherRow is one slayer-finishers.json finishers entry.
type finisherRow struct {
	Names       []string
	Threshold   int
	UnlockBit   int
	Items       []int
	Consumed    []int
	Sprays      []int
	EmptySpray  int
	Weapons     []int
	Animation   int
	WastedEarly bool
	Finished    string
	TooStrong   string
	LastLegs    string
	Empty       string
}

// gearMonster is one slayer-gear.json monsters entry.
type gearMonster struct {
	Names               []string
	Protection          []string
	Hit                 int
	HitRange            [2]int
	HasHitRange         bool
	HitHitpointsPercent float64
	BypassPrayer        bool
	Drain               []string
	DrainPercent        float64
	DrainTo             map[string]string
	DrainOfCurrent      bool
	ForceChat           string
}

// gearImmuneRow is slayer-gear.json: immune.
type gearImmuneRow struct {
	Names   []string
	Weapons []string
	Ammo    []string
	Spells  []string
}

// gearNeedsWornRow is one slayer-gear.json needsWorn entry.
type gearNeedsWornRow struct {
	Names []string
	Worn  []string
}

// uniqueEntry is one weight in a superior unique table.
type uniqueEntry struct {
	Name   string
	Weight int
}

// uniqueTable is one superior unique table (weights out of 16).
type uniqueTable []uniqueEntry

// StatReq is one [level, skill] pair, as the cache stores them
// (Data.Slayer.js: pairs).
type StatReq struct {
	Level int
	Skill int
}

// TaskExtension is a task's extension range (Data.Slayer.js:
// extension_min_max or extension_additive).
type TaskExtension struct {
	UnlockRow int
	Min       int
	Max       int
	Additive  bool
}

// TaskRow is one slayer_task row.
type TaskRow struct {
	Row                int
	ID                 int
	Name               string
	DisplayName        string
	MinCombat          int
	StatsAll           []StatReq
	StatsAny           []StatReq
	Extension          *TaskExtension
	BlockedByUnlockRow int
	HasBlockedByUnlock bool
}

// ModifierRange is one (id, min, max) triple of a
// slayer_master_task row's modifier column (Data.Slayer.js:
// modifierRanges). A negative range is held as positive
// bounds with Negative set, as the varbits hold it.
type ModifierRange struct {
	ID       int
	Min      int
	Max      int
	Negative bool
}

// MasterTaskRow is one slayer_master_task row.
type MasterTaskRow struct {
	Row       int
	MasterID  int
	Task      *TaskRow
	Weight    int
	Min       int
	Max       int
	AreaRows  []int
	UnlockRow int
	HasUnlock bool
	Modifiers []ModifierRange
}

// AreaRow is one slayer_area row.
type AreaRow struct {
	Row   int
	ID    int
	Text  string
	Name  string
	Hint  string
	Boxes [][4]int
}

// UnlockRow is one slayer_unlock row.
type UnlockRow struct {
	Row            int
	Bit            int
	Cost           int
	Name           string
	Description    string
	Refundable     bool
	RelatedTaskRow int
	// Tab is the Rewards tab it is listed on: 0 Unlock, 1
	// Extend, -1 neither (list_position).
	Tab int
}

// ModifierRow is one slayer_modifiers row.
type ModifierRow struct {
	ID          int
	Name        string
	Requirement int
}

// Master is one Slayer master: its JSON row plus its cache
// task rows (Data.Slayer.js: masters).
type Master struct {
	ID            int
	Names         []string
	Blocks        string
	Combat        int
	Slayer        int
	Points        int
	BlockCost     int
	ReplacesTasks bool
	Wilderness    bool
	Locations     bool
	Bosses        []int
	Tasks         []*MasterTaskRow
}

// Tables is the loaded Slayer data: the six cache tables plus
// the transcribed JSON tables plus the resolved gameval ids.
type Tables struct {
	defs *cache.CacheDefinitions

	Tasks        map[int]*TaskRow // by slayer_task row id
	TaskByID     map[int]*TaskRow
	MasterTasks  map[int][]*MasterTaskRow
	Bosses       map[int]*TaskRow // boss id -> task row
	Areas        map[int]*AreaRow // by slayer_area row id
	AreaByID     map[int]*AreaRow
	Unlocks      map[int]*UnlockRow // by slayer_unlock row id
	UnlockByBit  map[int]*UnlockRow
	Modifiers    map[int]*ModifierRow
	Masters      map[int]*Master
	MasterByName map[string]*Master

	// VarpIDs / VarbitIDs are the resolved ids by gameval
	// name; a name absent here did not resolve.
	VarpIDs      map[string]int
	VarbitIDs    map[string]int
	ComponentIDs map[string]int
	ObjIDs       map[string]int
	NPCIDs       map[string]int
	// PersistedVarpIDs are the State.PERSISTED_VARPS ids that
	// resolved (State.Slayer.js: persisted()).
	PersistedVarpIDs []int
	// Enum840/841/842 are the Rewards buy-tab enums
	// (Rewards.Slayer.js: BUY_ITEMS_ENUM etc.).
	EnumItems   cache.ParamsMap
	EnumAmounts cache.ParamsMap
	EnumPrices  cache.ParamsMap
	// npcNames maps cache NPC id -> display name (Data's
	// task-level scan and the live-NPC name fallback).
	npcNames map[int]string

	// CaveHorrorIDs are the cave horror NPC ids, resolved by
	// cache NAME scan (there is no CAVE_HORROR gameval in rev
	// 242): every attackable NPC named "Cave horror", in id
	// order (1047-1051 in the seed cache).
	CaveHorrorIDs []int

	taskLevels     map[int]int
	taskLevelsOnce sync.Once
}

// requiredVarps are the varps Slayer reads by name and must
// resolve (State.Slayer.js + Tasks/Rewards/Choice use).
var requiredVarps = []string{
	"slayer_count", "slayer_target", "slayer_count_original",
	"slayer_area", "slayer_rewards_unlocks", "slayer_rewards_unlocks1",
	"slayer_rewards_unlocks2", "slayer_mortimer_tasks_completed",
	"slayer_league_relic_culling_spree",
	"if1", "if2", "if3", "if4", "if5", "if6",
}

// persistedVarps are the varps State.save snapshots
// (State.Slayer.js: PERSISTED_VARPS), resolved best-effort.
var persistedVarps = []string{
	"slayer_count", "slayer_target", "slayer_count_original", "slayer_area",
	"slayer_killerwatt_var", "slayer_tasks_completed_1", "slayer_tasks_completed_2",
	"slayer_rewards_unlocks", "slayer_rewards_unlocks1", "slayer_rewards_unlocks2",
	"slayer_rewards_blocked", "slayer_rewards_blocked_2", "slayer_rewards_blocked_3",
	"slayer_rewards_blocked_4", "slayer_rewards_blocked_5", "slayer_rewards_blocked_6",
	"slayer_rewards_blocked_7", "slayer_rewards_blocked_8", "slayer_rewards_blocked_9",
	"slayer_rewards_blocked_10", "slayer_rewards_blocked_11", "slayer_rewards_blocked_12",
	"slayer_rewards_blocked_13", "slayer_rewards_blocked_14", "slayer_rewards_blocked_diary_1",
	"slayer_rewards_blocked_diary_2", "slayer_stored_varp", "slayer_modifiers",
	"slayer_mortimer_tasks_completed", "slayer_misc", "slayer_misc_perm", "slayer_misc_perm_2",
	"slayer_misc_perm_3", "slayer_league_relic_culling_spree",
}

// persistedVarbits are the varbits State.save snapshots one by
// one (State.Slayer.js: PERSISTED_VARBITS).
var persistedVarbits = []string{
	"slayer_toggleoff_longerrevenants", "slayer_toggleoff_fossilwyvernblock",
	"slayer_toggleoff_superiormobs",
}

// requiredVarbits are the varbits Slayer reads by name and
// must resolve.
var requiredVarbits = []string{
	"slayer_master", "slayer_points", "slayer_tasks_completed",
	"slayer_wilderness_tasks_completed", "slayer_target_bossid",
	"slayer_modifier_id", "slayer_modifier_value", "slayer_modifier_negative",
	"slayer_choose_rolled_master",
	"slayer_choose_task_1", "slayer_choose_task_1_boss_id",
	"slayer_choose_task_1_modifier_id", "slayer_choose_task_1_modifier_value",
	"slayer_choose_task_1_modifier_negative",
	"slayer_choose_task_2", "slayer_choose_task_2_boss_id",
	"slayer_choose_task_2_modifier_id", "slayer_choose_task_2_modifier_value",
	"slayer_choose_task_2_modifier_negative",
	"slayer_choose_task_3", "slayer_choose_task_3_boss_id",
	"slayer_choose_task_3_modifier_id", "slayer_choose_task_3_modifier_value",
	"slayer_choose_task_3_modifier_negative",
	"slayer_toggleoff_superiormobs", "slayer_toggleoff_fossilwyvernblock",
	"slayer_toggleoff_longerrevenants", "combat_level_reqs_disabled",
	"mortimer_introduction", "slayer_master_in_focus",
}

// requiredComponents are the interface components Slayer reads.
var requiredComponents = []string{
	"slayer_task_choice:content", "slayer_task_choice:close_button",
}

// requiredObjs are the obj gamevals Slayer reads.
var requiredObjs = []string{
	"konar_key", "slayer_wilderness_key", "bracelet_of_slaughter",
	"expeditious_bracelet", "slayer_ring_8", "witchwood_icon",
}

// requiredNPCs are the NPC gamevals Slayer reads.
//
// NOTE: the plan listed CAVE_HORROR..CAVE_HORROR_5 as NPC
// gamevals, but no such gamevals exist in rev 242 (verified
// against the seed cache 2026-11-28: GetNpcId returns
// not-found for every CAVE_HORROR* spelling). The five cave
// horrors are NPC ids 1047-1051, all named "Cave horror";
// they are resolved by name scan into Tables.CaveHorrorIDs
// below, not by gameval.
var requiredNPCs = []string{
	"slayer_master_steve",
}

// tableReader reads one cache DB table's rows as column-name
// keyed value lists (Data.Slayer.js: readTable). Columns are
// read BY NAME, as TS does, so a cache update moving columns
// must not change behaviour.
type tableReader struct {
	defs    *cache.CacheDefinitions
	columns map[string]int // column name -> column id
}

func newTableReader(defs *cache.CacheDefinitions, table string) (*tableReader, error) {
	id, ok, err := defs.GetDbTableId(table)
	if err != nil {
		return nil, fmt.Errorf("slayer: cache table %s: %w", table, err)
	}
	if !ok {
		return nil, fmt.Errorf("slayer: cache table %s is missing", table)
	}
	names, err := defs.GetDbColumns(id)
	if err != nil {
		return nil, fmt.Errorf("slayer: cache table %s columns: %w", table, err)
	}
	columns := make(map[string]int, len(names))
	for i, name := range names {
		columns[name] = i
	}
	return &tableReader{defs: defs, columns: columns}, nil
}

func (r *tableReader) rows(table string) ([]*cache.DbRowType, error) {
	id, ok, err := r.defs.GetDbTableId(table)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("slayer: cache table %s is missing", table)
	}
	return r.defs.GetDbTableRows(id)
}

func (r *tableReader) col(row *cache.DbRowType, name string) []any {
	idx, ok := r.columns[name]
	if !ok {
		return nil
	}
	return row.Column(idx)
}

func firstInt(values []any, fallback int) int {
	if len(values) == 0 {
		return fallback
	}
	switch v := values[0].(type) {
	case int32:
		return int(v)
	case int:
		return v
	}
	return fallback
}

func firstString(values []any, fallback string) string {
	if len(values) == 0 {
		return fallback
	}
	if s, ok := values[0].(string); ok {
		return s
	}
	return fallback
}

func intList(values []any) []int {
	out := make([]int, 0, len(values))
	for _, v := range values {
		switch n := v.(type) {
		case int32:
			out = append(out, int(n))
		case int:
			out = append(out, n)
		}
	}
	return out
}

func pairs(values []any) []StatReq {
	nums := intList(values)
	out := make([]StatReq, 0, len(nums)/2)
	for i := 0; i+1 < len(nums); i += 2 {
		out = append(out, StatReq{Level: nums[i], Skill: nums[i+1]})
	}
	return out
}

func modifierRanges(values []any) []ModifierRange {
	nums := intList(values)
	out := make([]ModifierRange, 0, len(nums)/3)
	for i := 0; i+2 < len(nums); i += 3 {
		a, b := nums[i+1], nums[i+2]
		negative := a < 0 || b < 0
		low, high := absInt(a), absInt(b)
		if low > high {
			low, high = high, low
		}
		out = append(out, ModifierRange{ID: nums[i], Min: low, Max: high, Negative: negative})
	}
	return out
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// LoadFromCache builds the Slayer tables from the six cache
// tables (Data.Slayer.js: build) plus the transcribed JSON
// tables (tables.go). It mirrors installFiremakingTables'
// load shape: a failure is a boot error, never a silent
// degradation.
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, fmt.Errorf("slayer: no cache definitions")
	}
	t := &Tables{
		defs:         defs,
		Tasks:        make(map[int]*TaskRow),
		TaskByID:     make(map[int]*TaskRow),
		MasterTasks:  make(map[int][]*MasterTaskRow),
		Bosses:       make(map[int]*TaskRow),
		Areas:        make(map[int]*AreaRow),
		AreaByID:     make(map[int]*AreaRow),
		Unlocks:      make(map[int]*UnlockRow),
		UnlockByBit:  make(map[int]*UnlockRow),
		Modifiers:    make(map[int]*ModifierRow),
		Masters:      make(map[int]*Master),
		MasterByName: make(map[string]*Master),
		VarpIDs:      make(map[string]int),
		VarbitIDs:    make(map[string]int),
		ComponentIDs: make(map[string]int),
		ObjIDs:       make(map[string]int),
		NPCIDs:       make(map[string]int),
		npcNames:     make(map[int]string),
	}

	// slayer_task
	reader, err := newTableReader(defs, "slayer_task")
	if err != nil {
		return nil, err
	}
	rows, err := reader.rows("slayer_task")
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		task := &TaskRow{Row: row.ID()}
		task.ID = firstInt(reader.col(row, "id"), -1)
		task.Name = firstString(reader.col(row, "name_lowercase"), "")
		task.DisplayName = firstString(reader.col(row, "name_uppercase"), "")
		task.MinCombat = firstInt(reader.col(row, "min_comlevel"), 0)
		task.StatsAll = pairs(reader.col(row, "min_stat_requirement_all"))
		task.StatsAny = pairs(reader.col(row, "min_stat_requirement_any"))
		ext := reader.col(row, "extension_min_max")
		additive := false
		if len(ext) == 0 {
			ext = reader.col(row, "extension_additive")
			additive = len(ext) > 0
		}
		if len(ext) >= 3 {
			nums := intList(ext)
			task.Extension = &TaskExtension{UnlockRow: nums[0], Min: nums[1], Max: nums[2], Additive: additive}
		}
		if vals := reader.col(row, "block_unlock"); len(vals) > 0 {
			task.BlockedByUnlockRow = firstInt(vals, -1)
			task.HasBlockedByUnlock = true
		}
		t.Tasks[task.Row] = task
		if task.ID >= 0 {
			t.TaskByID[task.ID] = task
		}
	}

	// slayer_master_task
	reader, err = newTableReader(defs, "slayer_master_task")
	if err != nil {
		return nil, err
	}
	rows, err = reader.rows("slayer_master_task")
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		masterID := firstInt(reader.col(row, "master_id"), 0)
		task := t.Tasks[firstInt(reader.col(row, "task"), -1)]
		if task == nil {
			continue
		}
		entry := &MasterTaskRow{
			Row:       row.ID(),
			MasterID:  masterID,
			Task:      task,
			Weight:    firstInt(reader.col(row, "weight"), 0),
			Min:       firstInt(reader.col(row, "min_amount"), 0),
			Max:       firstInt(reader.col(row, "max_amount"), 0),
			AreaRows:  intList(reader.col(row, "areas")),
			Modifiers: modifierRanges(reader.col(row, "modifier")),
		}
		if vals := reader.col(row, "task_unlock"); len(vals) > 0 {
			entry.UnlockRow = firstInt(vals, 0)
			entry.HasUnlock = true
		}
		t.MasterTasks[masterID] = append(t.MasterTasks[masterID], entry)
	}

	// slayer_task_sublist (boss tasks only)
	reader, err = newTableReader(defs, "slayer_task_sublist")
	if err != nil {
		return nil, err
	}
	rows, err = reader.rows("slayer_task_sublist")
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if firstInt(reader.col(row, "subtable_id"), -1) != bossSubtable {
			continue
		}
		task := t.Tasks[firstInt(reader.col(row, "task"), -1)]
		if task != nil {
			t.Bosses[firstInt(reader.col(row, "task_subtable_id"), -1)] = task
		}
	}

	// slayer_area
	reader, err = newTableReader(defs, "slayer_area")
	if err != nil {
		return nil, err
	}
	rows, err = reader.rows("slayer_area")
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		area := &AreaRow{
			Row:  row.ID(),
			ID:   firstInt(reader.col(row, "area_id"), 0),
			Text: firstString(reader.col(row, "area_text"), ""),
			Name: firstString(reader.col(row, "area_name_in_helper"), ""),
			Hint: firstString(reader.col(row, "area_hint"), ""),
		}
		if box, ok := areaBoxes[area.ID]; ok {
			area.Boxes = box.Boxes
		}
		if area.ID == 6 {
			// Taverley Dungeon's second box upstream; the
			// generated table still transcribes the old JSON.
			area.Boxes = append(append([][4]int{}, area.Boxes...), [4]int{1224, 1225, 1384, 1334})
		}
		t.Areas[area.Row] = area
		t.AreaByID[area.ID] = area
	}

	// slayer_unlock
	reader, err = newTableReader(defs, "slayer_unlock")
	if err != nil {
		return nil, err
	}
	rows, err = reader.rows("slayer_unlock")
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		unlock := &UnlockRow{
			Row:            row.ID(),
			Bit:            firstInt(reader.col(row, "bit"), 0),
			Cost:           firstInt(reader.col(row, "cost"), 0),
			Name:           firstString(reader.col(row, "name"), ""),
			Description:    firstString(reader.col(row, "description"), ""),
			Refundable:     firstInt(reader.col(row, "refundable"), 0) == 1,
			RelatedTaskRow: firstInt(reader.col(row, "related_task"), -1),
			Tab:            firstInt(reader.col(row, "list_position"), -1),
		}
		t.Unlocks[unlock.Row] = unlock
		t.UnlockByBit[unlock.Bit] = unlock
	}

	// slayer_modifiers
	reader, err = newTableReader(defs, "slayer_modifiers")
	if err != nil {
		return nil, err
	}
	rows, err = reader.rows("slayer_modifiers")
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		id := firstInt(reader.col(row, "id"), 0)
		// The id-0 row is the "none" modifier: TS skips it
		// too (Data.Slayer.js:160, `if (id > 0)`), so 5 of
		// the 6 raw rows load (ids 1-5).
		if id <= 0 {
			continue
		}
		t.Modifiers[id] = &ModifierRow{
			ID:          id,
			Name:        firstString(reader.col(row, "name"), ""),
			Requirement: firstInt(reader.col(row, "requirement"), 0),
		}
	}

	// Masters (JSON rows + cache task rows).
	for id, row := range masterRows {
		master := &Master{
			ID: id, Names: row.Names, Blocks: row.Blocks,
			Combat: row.Combat, Slayer: row.Slayer, Points: row.Points,
			BlockCost: row.BlockCost, ReplacesTasks: row.ReplacesTasks,
			Wilderness: row.Wilderness, Locations: row.Locations,
			Bosses: row.Bosses, Tasks: t.MasterTasks[id],
		}
		t.Masters[id] = master
		for _, name := range row.Names {
			t.MasterByName[name] = master
		}
	}

	// Resolved ids.
	for _, name := range requiredVarps {
		id, ok, err := defs.GetVarpId(name)
		if err != nil {
			return nil, fmt.Errorf("slayer: varp %s: %w", name, err)
		}
		if !ok {
			return nil, fmt.Errorf("slayer: no varp named %s", name)
		}
		t.VarpIDs[name] = id
	}
	for _, name := range persistedVarps {
		id, ok, err := defs.GetVarpId(name)
		if err != nil {
			return nil, fmt.Errorf("slayer: varp %s: %w", name, err)
		}
		if ok {
			t.PersistedVarpIDs = append(t.PersistedVarpIDs, id)
		}
	}
	for _, name := range requiredVarbits {
		id, ok, err := defs.GetVarbitId(name)
		if err != nil {
			return nil, fmt.Errorf("slayer: varbit %s: %w", name, err)
		}
		if !ok {
			return nil, fmt.Errorf("slayer: no varbit named %s", name)
		}
		t.VarbitIDs[name] = id
	}
	for _, name := range persistedVarbits {
		id, ok, err := defs.GetVarbitId(name)
		if err != nil {
			return nil, fmt.Errorf("slayer: varbit %s: %w", name, err)
		}
		if ok {
			t.VarbitIDs[name] = id
		}
	}
	// Block-slot varbits (slayer_blocked_<blocks>_<slot>),
	// resolved per master Blocks name over rewardsBlockSlots
	// (1-6 + diary). TS resolves them at use time and skips
	// unresolvable ids (Tasks.Slayer.js:155,
	// Rewards.Slayer.js:197), and Go does the same here: a
	// missing gameval is legitimate, not a load error —
	// Mortimer has fewer block slots (only 1-2 exist in rev
	// 242), so unresolvable names are skipped silently. The
	// per-master deduplication matters because Turael and
	// Spria share the "turael" block set. Without these,
	// hasBlockVarbit is always false and blockedTaskIDs
	// always empty, so task blocking is dead (blockNow can
	// never find an open slot and assignment never excludes
	// blocked tasks).
	seenBlocks := map[string]bool{}
	for _, master := range t.Masters {
		if master == nil || seenBlocks[master.Blocks] {
			continue
		}
		seenBlocks[master.Blocks] = true
		for _, slot := range rewardsBlockSlots {
			name := "slayer_blocked_" + master.Blocks + "_" + slot
			id, ok, err := defs.GetVarbitId(name)
			if err != nil {
				return nil, fmt.Errorf("slayer: varbit %s: %w", name, err)
			}
			if ok {
				t.VarbitIDs[name] = id
			}
		}
	}
	for _, name := range requiredComponents {
		id, ok, err := defs.GetComponentId(name)
		if err != nil {
			return nil, fmt.Errorf("slayer: component %s: %w", name, err)
		}
		if !ok {
			return nil, fmt.Errorf("slayer: no component named %s", name)
		}
		t.ComponentIDs[name] = id
	}
	for _, name := range requiredObjs {
		id, ok, err := defs.GetObjId(name)
		if err != nil {
			return nil, fmt.Errorf("slayer: obj %s: %w", name, err)
		}
		if !ok {
			return nil, fmt.Errorf("slayer: no obj named %s", name)
		}
		t.ObjIDs[name] = id
	}
	for _, name := range requiredNPCs {
		id, ok, err := defs.GetNpcId(name)
		if err != nil {
			return nil, fmt.Errorf("slayer: npc %s: %w", name, err)
		}
		if !ok {
			return nil, fmt.Errorf("slayer: no npc named %s", name)
		}
		t.NPCIDs[name] = id
	}

	// Buy-tab enums (Rewards.Slayer.js: 840/841/842).
	if values, err := defs.GetEnumValues(840); err != nil {
		return nil, fmt.Errorf("slayer: enum 840: %w", err)
	} else {
		t.EnumItems = values
	}
	if values, err := defs.GetEnumValues(841); err != nil {
		return nil, fmt.Errorf("slayer: enum 841: %w", err)
	} else {
		t.EnumAmounts = values
	}
	if values, err := defs.GetEnumValues(842); err != nil {
		return nil, fmt.Errorf("slayer: enum 842: %w", err)
	} else {
		t.EnumPrices = values
	}

	// NPC name index (cache NpcType.Name) + the cave horror
	// ids (name scan; see requiredNPCs above).
	for id := 0; id < defs.GetCounts().NPCs; id++ {
		if npc := defs.GetNpc(id); npc != nil && npc.Name != "" {
			t.npcNames[id] = npc.Name
			if strings.EqualFold(npc.Name, "Cave horror") && hasAction(npc.Actions, "Attack") {
				t.CaveHorrorIDs = append(t.CaveHorrorIDs, id)
			}
		}
	}
	return t, nil
}

// VarpID returns a resolved varp id by gameval name, or false.
func (t *Tables) VarpID(name string) (int, bool) {
	if t == nil {
		return 0, false
	}
	id, ok := t.VarpIDs[name]
	return id, ok
}

// VarbitID returns a resolved varbit id by gameval name, or false.
func (t *Tables) VarbitID(name string) (int, bool) {
	if t == nil {
		return 0, false
	}
	id, ok := t.VarbitIDs[name]
	return id, ok
}

// NPCName returns the cache display name for an NPC id, or "".
func (t *Tables) NPCName(id int) string {
	if t == nil {
		return ""
	}
	return t.npcNames[id]
}

// NPCParam returns an NPC's cache param, or -1 when absent
// (Data.Slayer.js: npcParam).
func (t *Tables) NPCParam(id, param int) int {
	if t == nil || t.defs == nil {
		return -1
	}
	npc := t.defs.GetNpc(id)
	if npc == nil {
		return -1
	}
	if v, ok := cache.ParamInt(npc.Params, param); ok {
		return v
	}
	return -1
}

// NPCTaskID is the task id an NPC counts for (param 50), or -1
// (Data.Slayer.js: npcTaskId).
func (t *Tables) NPCTaskID(npcID int) int { return t.NPCParam(npcID, npcTaskParam) }

// IsBossNPC reports whether an NPC (by name) counts for a boss
// task (Data.Slayer.js: isBossNpc).
func (t *Tables) IsBossNPC(bossID int, npcName string) bool {
	for _, name := range bossNames[bossID] {
		if name == npcName {
			return true
		}
	}
	return false
}

// NPCCountsFor reports whether a kill of this NPC counts for a
// task: its param 50 is the task's id, or it is one of the
// task's named monsters (Data.Slayer.js: npcCountsFor).
func (t *Tables) NPCCountsFor(taskID, npcID int, npcName string) bool {
	if t.NPCTaskID(npcID) == taskID {
		return true
	}
	for _, name := range namedTaskNPCs[taskID] {
		if name == npcName {
			return true
		}
	}
	return false
}

// IsTaskMonster reports whether some task counts this NPC: a
// Slayer monster that gives Slayer XP on task (Data.Slayer.js:
// isTaskMonster). Boss tasks' monsters are not counted here
// (their param is the boss param, not a task param — the
// named-task check covers the rest).
func (t *Tables) IsTaskMonster(npcID int, npcName string) bool {
	if t.NPCTaskID(npcID) > 0 {
		return true
	}
	for _, names := range namedTaskNPCs {
		for _, name := range names {
			if name == npcName {
				return true
			}
		}
	}
	return false
}

// TaskQuests returns the quests a task needs ({ any, started }),
// or nil (Data.Slayer.js: taskQuests).
func (t *Tables) TaskQuests(taskID int) *taskQuest {
	if q, ok := taskQuests[taskID]; ok {
		quest := q
		return &quest
	}
	return nil
}

// InArea reports whether a location is inside an area's boxes;
// an area without boxes holds everything (Data.Slayer.js:
// inArea). Boxes are [minX, minY, maxX, maxY] on any plane.
func InArea(area *AreaRow, x, y int) bool {
	if area == nil || len(area.Boxes) == 0 {
		return true
	}
	for _, box := range area.Boxes {
		if x >= box[0] && x <= box[2] && y >= box[1] && y <= box[3] {
			return true
		}
	}
	return false
}

// TaskLevel returns the Slayer level a task needs: the most
// common level among the attackable monsters that count for
// it (levels from the NPC definitions; none counts as 1),
// lower on a tie (Data.Slayer.js: taskSlayerLevels). Bosses
// (param 1361 >= 0) and NPCs without an Attack action are
// excluded. Computed once, lazily, because the Slayer-level
// seam installs after LoadFromCache (the definition Store
// loads after the plugin hub); without the seam every monster
// reads 1, so every task reads 1 (the TS "none counts as 1"
// default, applied wholesale — recorded in slayer.go).
func (t *Tables) TaskLevel(taskID int) int {
	if t == nil {
		return 1
	}
	t.taskLevelsOnce.Do(t.computeTaskLevels)
	if level, ok := t.taskLevels[taskID]; ok {
		return level
	}
	return 1
}

func (t *Tables) computeTaskLevels() {
	t.taskLevels = make(map[int]int)
	if t.defs == nil {
		return
	}
	counts := make(map[int]map[int]int)
	add := func(taskID, npcID int) {
		level := npcSlayerLevel(npcID)
		if level < 1 {
			level = 1
		}
		byLevel, ok := counts[taskID]
		if !ok {
			byLevel = make(map[int]int)
			counts[taskID] = byLevel
		}
		byLevel[level]++
	}
	total := t.defs.GetCounts().NPCs
	for id := 0; id < total; id++ {
		npc := t.defs.GetNpc(id)
		if npc == nil || npc.Name == "" || !hasAction(npc.Actions, "Attack") {
			continue
		}
		if t.NPCParam(id, npcBossParam) >= 0 {
			continue
		}
		taskID := t.NPCTaskID(id)
		if taskID >= 0 {
			add(taskID, id)
		}
		for namedTask, names := range namedTaskNPCs {
			if namedTask == taskID {
				continue
			}
			for _, name := range names {
				if name == npc.Name {
					add(namedTask, id)
					break
				}
			}
		}
	}
	for taskID, byLevel := range counts {
		bestLevel, bestCount := 0, -1
		for level, count := range byLevel {
			if count > bestCount || (count == bestCount && level < bestLevel) {
				bestLevel, bestCount = level, count
			}
		}
		t.taskLevels[taskID] = bestLevel
	}
}

func hasAction(actions []string, want string) bool {
	for _, action := range actions {
		if action == want {
			return true
		}
	}
	return false
}

// npcHitpointsFunc is the NPC hitpoints lookup seam: the
// definition Store's NPC(id).Hitpoints(), installed by
// cmd/server after the definitions load (SetNpcHitpoints).
// Nil reads 0 for every NPC, so taskXP reads 0 until the
// seam is installed (the completion message then reports 0
// XP — a wiring-order note, not a silent wrong number: the
// seam installs before the engine starts).
var npcHitpointsFunc func(id int) int

// SetNpcHitpoints installs the NPC hitpoints lookup for the
// task-XP total. cmd/server calls it after
// loadGameDefinitions, with the loaded Store behind it. A nil
// installer clears it (every monster reads 0).
func SetNpcHitpoints(fn func(id int) int) { npcHitpointsFunc = fn }

// npcHitpoints reads one NPC's max hitpoints through the
// seam, or 0 without it.
func npcHitpoints(id int) int {
	if npcHitpointsFunc == nil {
		return 0
	}
	return npcHitpointsFunc(id)
}

// npcSlayerLevelFunc is the Slayer-level lookup seam: the
// definition Store's NPC(id).SlayerLevel(), installed by
// cmd/server after the definitions load (SetNpcSlayerLevel).
// Nil reads 1 for every NPC (the TS "none counts as 1"
// default); see TaskLevel.
var npcSlayerLevelFunc func(id int) int

// SetNpcSlayerLevel installs the NPC Slayer-level lookup for
// the task-level scan. cmd/server calls it after
// loadGameDefinitions, with the loaded Store behind it. A nil
// installer clears it (every monster reads 1).
func SetNpcSlayerLevel(fn func(id int) int) { npcSlayerLevelFunc = fn }

// npcSlayerLevel reads one NPC's Slayer level: the seam
// (the definition Store) first, then the transcribed
// slayerLevels table, else 1 (the TS "none counts as 1"
// default). Since Phase 65 the Store sources levels from
// the imported monsters-complete.json (all 3,889 entries
// name-match the rev-242 cache), so the seam answers for
// every table row with the identical value; the table is
// the cache-less fallback. The seam returns 0 when the
// Store has no level for the NPC, and a 0 must fall
// through to the table, not win.
func npcSlayerLevel(id int) int {
	if npcSlayerLevelFunc != nil {
		if level := npcSlayerLevelFunc(id); level > 0 {
			return level
		}
	}
	if level, ok := slayerLevels[id]; ok {
		return level
	}
	return 1
}

// npcDefinitionSlayerLevel reads the Slayer level off a live
// NPC's definition when it satisfies the definition package's
// surface, or -1 when it does not. The caller falls back to
// the seam value.
func npcDefinitionSlayerLevel(def any) (int, bool) {
	if d, ok := def.(interface{ SlayerLevel() int }); ok {
		return d.SlayerLevel(), true
	}
	return -1, false
}
