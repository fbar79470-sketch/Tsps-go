package treasuretrails

import (
	"fmt"
	"regexp"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Catalogue.TreasureTrails.js + beginner/Data: steps from the
// cache clue-helper DB rows. Param 623 links a clue item to
// its row; param 258 is an item's clue item group.
const (
	clueRowParam       = 623
	trailItemGroupParm = 258
)

var stepTables = []string{"anagram", "cipher", "coordinate", "cryptic", "emote",
	"fairyring", "hotcold", "map", "music", "skillchallenge"}

// mapInterfaces transcribes trails/data/map-interfaces.json
// (SHA-256 833222615230491f5baedfa5bf60ff14e0d26da557ec5d2bd6f0ff03e0130e9a).
var mapInterfaces = map[string]string{
	"cluehelper_map_easy_0": "trail_map18", "cluehelper_map_easy_1": "trail_map01",
	"cluehelper_map_easy_2": "trail_map02", "cluehelper_map_easy_3": "trail_map06",
	"cluehelper_map_easy_4": "trail_map09", "cluehelper_map_easy_5": "trail_map11",
	"cluehelper_map_easy_6":    "trail_clue_easy_map006",
	"cluehelper_map_medium_0":  "trail_map03",
	"cluehelper_map_medium_1":  "trail_map07",
	"cluehelper_map_medium_2":  "trail_map10",
	"cluehelper_map_medium_3":  "trail_map15",
	"cluehelper_map_medium_4":  "trail_map16",
	"cluehelper_map_medium_5":  "trail_map17",
	"cluehelper_map_medium_6":  "trail_clue_medium_map008",
	"cluehelper_map_medium_7":  "trail_clue_medium_map009",
	"cluehelper_map_medium_8":  "trail_clue_medium_map010",
	"cluehelper_map_medium_9":  "trail_clue_medium_map011",
	"cluehelper_map_medium_10": "trail_clue_medium_map012",
	"cluehelper_map_medium_11": "trail_map04",
	"cluehelper_map_hard_0":    "trail_map05",
	"cluehelper_map_hard_1":    "trail_map08",
	"cluehelper_map_hard_2":    "trail_map12",
	"cluehelper_map_hard_3":    "trail_map13",
	"cluehelper_map_hard_4":    "trail_map14",
	"cluehelper_map_hard_5":    "trail_clue_hard_map006",
	"cluehelper_map_hard_6":    "trail_clue_hard_map007",
	"cluehelper_map_elite_0":   "trail_map19",
	"cluehelper_map_elite_1":   "trail_map20",
	"cluehelper_map_elite_2":   "trail_map21",
	"cluehelper_map_elite_3":   "trail_map22",
	"cluehelper_map_elite_4":   "trail_map23",
	"cluehelper_map_elite_5":   "trail_map24",
}

type outfitReq struct {
	anyOf     []int
	group     int
	hasGroup  bool
	emptySlot int // -1 when not an empty-slot requirement
}

type challengeQ struct {
	row      int
	key      string
	question string
	answer   int
	itemID   int // 0 when none
}

type encounterDef struct {
	key    string
	npcIDs []int
}

type step struct {
	row          int
	key          string
	family       string
	text         string
	requirements []int
	targetRow    int
	target       string // npc/loc/key/kill/coord/none/...
	location     game.Location
	hasLocation  bool
	description  string
	npcIDs       []int
	locIDs       []int
	keyItem      int
	emotes       []int
	equipment    []outfitReq
	stashLocID   int
	stashLoc     game.Location
	hasStash     bool
	interfaceID  int // map steps, -1 none
	midi         int
	track        string
	unlock       string
	challenge    *challengeQ
	encounter    *encounterDef
	puzzleKind   string
	puzzleItems  []int
	lightItem    int
	skillItem    int
	falo         bool
	itemID       int
}

func (st *step) items() []int {
	var out []int
	out = append(out, st.itemID)
	if st.challenge != nil && st.challenge.itemID != 0 {
		out = append(out, st.challenge.itemID)
	}
	out = append(out, st.puzzleItems...)
	if st.lightItem != 0 {
		out = append(out, st.lightItem)
	}
	if st.skillItem != 0 {
		out = append(out, st.skillItem)
	}
	return out
}

type song struct {
	row         int
	key         string
	text        string
	targetRow   int
	anyOf       []int
	group       int
	hasGroup    bool
	description string
}

type skillTask struct {
	row  int
	key  string
	text string
	reqs []statReq
}

type statReq struct {
	stat  int // client skill id
	level int
}

type catalogue struct {
	tier           *tier
	steps          []*step
	byRow          map[int]*step
	byItem         map[int]*step
	oneItem        bool
	tasks          map[int]*skillTask
	supportedTasks []*skillTask
	songs          []*song
	parts          []*step
	hotcold        []*step
	rollable       []*step
	uriNPC         int
	textInterface  int
	rewardIface    int
}

type dbReader struct {
	defs *cache.CacheDefinitions
	cols map[string]int // tableID:name -> column id, -1 absent
}

func newDBReader(defs *cache.CacheDefinitions) *dbReader {
	return &dbReader{defs: defs, cols: map[string]int{}}
}

func (r *dbReader) column(tableID int, name string) (int, bool) {
	key := fmt.Sprintf("%d:%s", tableID, name)
	if id, ok := r.cols[key]; ok {
		return id, id >= 0
	}
	id, ok, err := r.defs.GetDbColumn(tableID, name)
	if err != nil || !ok {
		r.cols[key] = -1
		return 0, false
	}
	r.cols[key] = id
	return id, true
}

func (r *dbReader) values(row *cache.DbRowType, name string) []any {
	if row == nil {
		return nil
	}
	col, ok := r.column(row.TableID, name)
	if !ok {
		return nil
	}
	return row.Column(col)
}

func (r *dbReader) intVal(row *cache.DbRowType, name string) (int, bool) {
	vals := r.values(row, name)
	if len(vals) == 0 {
		return 0, false
	}
	return anyInt(vals[0])
}

func (r *dbReader) strVal(row *cache.DbRowType, name string) string {
	vals := r.values(row, name)
	if len(vals) == 0 {
		return ""
	}
	s, _ := vals[0].(string)
	return s
}

func (r *dbReader) intVals(row *cache.DbRowType, name string) []int {
	var out []int
	for _, v := range r.values(row, name) {
		if n, ok := anyInt(v); ok {
			out = append(out, n)
		}
	}
	return out
}

func (r *dbReader) tableName(row *cache.DbRowType) string {
	if row == nil {
		return ""
	}
	names, err := r.defs.GetDbTableNames()
	if err != nil {
		return ""
	}
	raw := names[row.TableID]
	// GetDbTableNames returns the raw gameval file bytes:
	// control-byte-prefixed table name then column names.
	raw = strings.TrimLeft(raw, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f")
	if i := strings.IndexFunc(raw, func(r rune) bool { return r < 0x20 }); i >= 0 {
		raw = raw[:i]
	}
	return raw
}

func (r *dbReader) rowName(id int) string {
	name, ok, err := r.defs.GetDbRowName(id)
	if err != nil || !ok {
		return ""
	}
	return name
}

func (r *dbReader) rows(table string) []*cache.DbRowType {
	id, ok, err := r.defs.GetDbTableId(table)
	if err != nil || !ok {
		return nil
	}
	rows, err := r.defs.GetDbTableRows(id)
	if err != nil {
		return nil
	}
	return rows
}

func coordinate(packed int) game.Location {
	return game.Location{X: (packed >> 14) & 16383, Y: packed & 16383, Z: packed >> 28}
}

var coordTextRe = regexp.MustCompile(`^(\d+)\.(\d+)([NSEW])$`)

func coordinateText(text string) string {
	parts := strings.Fields(strings.TrimSpace(text))
	if len(parts) != 2 {
		return text
	}
	word := map[string]string{"N": "north", "S": "south", "E": "east", "W": "west"}
	var out []string
	for _, part := range parts {
		m := coordTextRe.FindStringSubmatch(part)
		if m == nil {
			return text
		}
		out = append(out, fmt.Sprintf("%s degrees %s minutes %s", m[1], m[2], word[m[3]]))
	}
	return strings.Join(out, "<br>")
}

func (r *dbReader) morphs(ids []int) []int {
	seen := map[int]bool{}
	var out []int
	var include func(id int)
	include = func(id int) {
		if id < 0 || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
		if npc := r.defs.GetNpc(id); npc != nil {
			for _, morph := range npc.Transforms {
				include(morph)
			}
		}
	}
	for _, id := range ids {
		include(id)
	}
	return out
}

var wornSlots = map[string]int{
	"hat": game.HeadSlot, "back": game.CapeSlot, "front": game.AmuletSlot,
	"rhand": game.WeaponSlot, "torso": game.BodySlot, "lhand": game.ShieldSlot,
	"legs": game.LegSlot, "hands": game.HandsSlot, "feet": game.FeetSlot,
	"ring": game.RingSlot, "quiver": game.AmmunitionSlot,
}

func (r *dbReader) outfit(row *cache.DbRowType) []outfitReq {
	outfitID, ok := r.intVal(row, "outfit")
	if !ok {
		return nil
	}
	outfitRow, err := r.defs.GetDbRow(outfitID)
	if err != nil || outfitRow == nil {
		return nil
	}
	blank, _, _ := r.defs.GetObjId("blankobject")
	columns, err := r.defs.GetDbColumns(outfitRow.TableID)
	if err != nil {
		return nil
	}
	var out []outfitReq
	for _, name := range columns {
		if !strings.HasPrefix(name, "wearpos_") {
			continue
		}
		listed := r.intVals(outfitRow, name)
		if len(listed) == 0 {
			continue
		}
		if strings.HasPrefix(name, "wearpos_param_") {
			out = append(out, outfitReq{group: listed[0], hasGroup: true, emptySlot: -1})
			continue
		}
		isBlank := false
		var anyOf []int
		for _, id := range listed {
			if id == blank {
				isBlank = true
			}
			if id >= 0 {
				anyOf = append(anyOf, id)
			}
		}
		if isBlank {
			slot, known := wornSlots[strings.TrimPrefix(name, "wearpos_")]
			if known {
				out = append(out, outfitReq{emptySlot: slot})
			}
			continue
		}
		out = append(out, outfitReq{anyOf: anyOf, emptySlot: -1})
	}
	return out
}

func (s *state) loadCatalogues() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return
	}
	s.loaded = true
	if s.defs == nil {
		return
	}
	for _, t := range memberTiers {
		if cat := s.loadCatalogueLocked(t); cat != nil {
			s.catalogues[t.name] = cat
		}
	}
	s.beginner = s.loadBeginnerLocked()
}

func (s *state) data(t *tier) *catalogue {
	s.loadCatalogues()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.catalogues[t.name]
}

func (s *state) beginnerData() *beginnerCatalogue {
	s.loadCatalogues()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.beginner
}

func (s *state) loadCatalogueLocked(t *tier) *catalogue {
	r := newDBReader(s.defs)
	cat := &catalogue{tier: t, byRow: map[int]*step{}, byItem: map[int]*step{},
		tasks: map[int]*skillTask{}, uriNPC: -1, textInterface: -1, rewardIface: -1}
	var steps []*step
	for _, family := range stepTables {
		for _, row := range r.rows("cluehelper_clue_" + family) {
			if diff, ok := r.intVal(row, "difficulty"); !ok || diff != t.difficulty {
				continue
			}
			st := &step{row: row.ID(), key: r.rowName(row.ID()), family: family,
				text: r.strVal(row, "clue_text"), requirements: r.intVals(row, "requirements"),
				target: "none", interfaceID: -1}
			r.fillTarget(st, row)
			if family == "emote" {
				st.emotes = r.intVals(row, "emote")
				st.equipment = r.outfit(row)
				if locID, ok := r.intVal(row, "hidey_hole_loc"); ok {
					coord, _ := r.intVal(row, "hidey_hole_coord")
					st.stashLocID, st.stashLoc, st.hasStash = locID, coordinate(coord), true
				}
			} else if _, ok := r.intVal(row, "outfit"); ok {
				st.equipment = r.outfit(row)
			}
			if family == "map" {
				if name, ok := mapInterfaces[st.key]; ok {
					if id, found, err := s.defs.GetInterfaceId(name); err == nil && found {
						st.interfaceID = id
					}
				}
			}
			if family == "music" {
				if musicRowID, ok := r.intVal(row, "music"); ok {
					if track, err := s.defs.GetDbRow(musicRowID); err == nil && track != nil {
						st.midi, _ = r.intVal(track, "midi")
						st.track = r.strVal(track, "displayname")
					}
				}
				st.unlock = r.strVal(row, "unlock_text")
			}
			if family == "coordinate" {
				st.text = coordinateText(st.text)
			}
			if chalID, ok := r.intVal(row, "challenge"); ok {
				if chalRow, err := s.defs.GetDbRow(chalID); err == nil && chalRow != nil {
					switch r.tableName(chalRow) {
					case "cluehelper_challenge_question":
						vals := r.values(chalRow, "question")
						q := &challengeQ{row: chalRow.ID(), key: r.rowName(chalRow.ID())}
						if len(vals) > 0 {
							q.question, _ = vals[0].(string)
						}
						if len(vals) > 1 {
							q.answer, _ = anyInt(vals[1])
						}
						st.challenge = q
					case "cluehelper_challenge_box":
						st.puzzleKind = strings.TrimPrefix(r.rowName(chalRow.ID()), "cluehelper_challenge_box_")
					}
				}
			}
			if encID, ok := r.intVal(row, "combat_encounter"); ok {
				if encRow, err := s.defs.GetDbRow(encID); err == nil && encRow != nil {
					st.encounter = &encounterDef{key: r.rowName(encRow.ID()), npcIDs: r.intVals(encRow, "npcs")}
				}
			}
			steps = append(steps, st)
		}
	}
	// Songs (Falo) and Sherlock tasks for the tier.
	for _, row := range r.rows("cluehelper_clue_falobard") {
		if diff, ok := r.intVal(row, "difficulty"); !ok || diff != t.difficulty {
			continue
		}
		sg := &song{row: row.ID(), key: r.rowName(row.ID()), text: r.strVal(row, "clue_text")}
		sg.targetRow, _ = r.intVal(row, "target")
		if reqID, ok := r.intVal(row, "requirements"); ok {
			if wanted, err := s.defs.GetDbRow(reqID); err == nil && wanted != nil {
				sg.description = r.strVal(wanted, "description")
				if r.tableName(wanted) == "cluehelper_requirement_obj_param_trail_item" {
					sg.group, sg.hasGroup = r.intVal(wanted, "item_group")
				} else {
					sg.anyOf = r.intVals(wanted, "item")
				}
			}
		}
		cat.songs = append(cat.songs, sg)
	}
	for _, row := range r.rows("cluehelper_clue_skillchallenge") {
		if diff, ok := r.intVal(row, "difficulty"); !ok || diff != t.difficulty {
			continue
		}
		task := &skillTask{row: row.ID(), key: r.rowName(row.ID()), text: r.strVal(row, "clue_text")}
		for _, reqID := range r.intVals(row, "requirements") {
			entry, err := s.defs.GetDbRow(reqID)
			if err != nil || entry == nil || r.tableName(entry) != "cluehelper_requirement_stat" {
				continue
			}
			stat, _ := r.intVal(entry, "stat")
			level, _ := r.intVal(entry, "level")
			task.reqs = append(task.reqs, statReq{stat, level})
		}
		cat.tasks[task.row] = task
		if _, supported := skillChallenges[task.key]; supported {
			cat.supportedTasks = append(cat.supportedTasks, task)
		}
	}
	// Item linkage: param 623 -> row, by display name.
	scrollName := "Clue scroll (" + t.name + ")"
	challengeName := "Challenge scroll (" + t.name + ")"
	itemByRow := map[int]int{}
	challengeByRow := map[int]int{}
	objNames, _ := s.defs.GetObjNames()
	objIDByName := map[string]int{}
	for id, name := range objNames {
		objIDByName[name] = id
	}
	for id := range objNames {
		def := s.defs.GetItem(id)
		if def == nil || def.Params == nil {
			continue
		}
		rowVal, ok := def.Params[clueRowParam]
		if !ok {
			continue
		}
		rowID, ok := anyInt(rowVal)
		if !ok {
			continue
		}
		if def.Name == scrollName {
			if _, seen := itemByRow[rowID]; !seen {
				itemByRow[rowID] = id
			}
		}
		if def.Name == challengeName {
			if _, seen := challengeByRow[rowID]; !seen {
				challengeByRow[rowID] = id
			}
		}
	}
	cat.oneItem = true
	for _, st := range steps {
		if _, ok := itemByRow[st.row]; ok {
			cat.oneItem = false
			break
		}
	}
	var tierBoxes []int
	if t.puzzleBoxes != nil {
		for _, image := range t.puzzleImages {
			if id, ok := objIDByName[t.puzzleBoxes[image]]; ok {
				tierBoxes = append(tierBoxes, id)
			}
		}
	}
	for _, st := range steps {
		itemID, ok := itemByRow[st.row]
		if !ok {
			if !cat.oneItem {
				continue
			}
			itemID = t.scrollID
		}
		st.itemID = itemID
		if st.challenge != nil {
			if id, ok := challengeByRow[st.row]; ok {
				st.challenge.itemID = id
			} else if id, ok := objIDByName["trail_"+t.name+"_"+st.family+"_challenge"]; ok {
				st.challenge.itemID = id
			}
		}
		if st.puzzleKind != "" {
			kind := st.puzzleKind
			var itemIDs []int
			if tierBoxes != nil {
				itemIDs = tierBoxes
			} else if id, ok := objIDByName[objNames[itemID]+"_puzzlebox"]; ok {
				itemIDs = []int{id}
			}
			if kind != "light" {
				st.puzzleItems = itemIDs
			}
			if kind != "puzzle" {
				st.lightItem = objIDByName["light_puzzle_box"]
			}
		}
		if strings.HasPrefix(objNames[itemID], "trail_"+t.name+"_skill_") {
			st.skillItem = objIDByName["trail_"+t.name+"_skill_challenge"]
		}
		for _, sg := range cat.songs {
			if sg.targetRow == st.targetRow && st.targetRow != 0 {
				st.falo = true
			}
		}
		cat.steps = append(cat.steps, st)
		cat.byRow[st.row] = st
		for _, id := range st.items() {
			if _, seen := cat.byItem[id]; !seen {
				cat.byItem[id] = st
			}
		}
	}
	if id, ok, err := s.defs.GetNpcId("trail_" + t.name + "_uri"); err == nil && ok {
		cat.uriNPC = id
	}
	if id, ok, err := s.defs.GetInterfaceId("trail_cluetext"); err == nil && ok {
		cat.textInterface = id
	}
	if id, ok, err := s.defs.GetInterfaceId("trail_rewardscreen"); err == nil && ok {
		cat.rewardIface = id
	}
	// Rollable / parts / hotcold (Runtime.loadCatalogue).
	for _, st := range cat.steps {
		if isPart(cat, st) && partRollable(st) {
			cat.parts = append(cat.parts, st)
		}
		if st.family == "hotcold" {
			cat.hotcold = append(cat.hotcold, st)
		}
	}
	for _, st := range cat.steps {
		if rollable(cat, st) {
			cat.rollable = append(cat.rollable, st)
		}
	}
	return cat
}

func (r *dbReader) fillTarget(st *step, row *cache.DbRowType) {
	targetID, ok := r.intVal(row, "target")
	if !ok {
		return
	}
	targetRow, err := r.defs.GetDbRow(targetID)
	if err != nil || targetRow == nil {
		return
	}
	st.targetRow = targetRow.ID()
	st.target = strings.TrimPrefix(r.tableName(targetRow), "cluehelper_target_")
	coord, hasCoord := r.intVal(targetRow, "coord")
	if !hasCoord {
		coord, hasCoord = r.intVal(targetRow, "loc_coord")
	}
	if hasCoord {
		st.location = coordinate(coord)
		st.hasLocation = true
	}
	st.description = r.strVal(targetRow, "description")
	switch st.target {
	case "npc":
		var ids []int
		if id, ok := r.intVal(targetRow, "npc"); ok {
			ids = append(ids, id)
		}
		if id, ok := r.intVal(targetRow, "fallback_npc"); ok {
			ids = append(ids, id)
		}
		st.npcIDs = r.morphs(ids)
	case "loc":
		for _, col := range []string{"loc", "fallback_loc"} {
			if id, ok := r.intVal(targetRow, col); ok && id >= 0 {
				st.locIDs = append(st.locIDs, id)
			}
		}
	case "key":
		st.locIDs = r.intVals(targetRow, "loc")
		st.npcIDs = r.morphs(r.intVals(targetRow, "npcs"))
		st.keyItem, _ = r.intVal(targetRow, "key")
	case "kill":
		st.npcIDs = r.morphs(r.intVals(targetRow, "npcs"))
	}
}

// master-parts.json transcription (SHA-256 in plan).
var masterHotColdStarters = []string{"cluehelper_cryptic_master_jorral"}
var masterUnrolled = map[string]bool{"cluehelper_cryptic_master_watson": true}

type partCondition struct {
	attack           int // bonus index, -1 none
	other            int
	min, max         int
	hasMin, hasMax   bool
	notWorn          []int
	wornAny          []int
	outfit           bool
	outfitCount      int
	requirementEvent string
	pass, fail       string
}

// Bonus indices: attack stab0 slash1 crush2 magic3 range4;
// other strength0 ranged1 magic2 prayer3.
var masterPartConditions = map[string]partCondition{
	"cluehelper_cryptic_master_robin": {attack: 4, other: -1, min: 180, hasMin: true,
		notWorn: []int{12926, 12924, 28688, 28687}, // toxic/blazing blowpipe (empty/full)
		pass:    "treasure-trails-master-if-the-player-has-180-ranged-attack-and-does-not-have-the-toxic-blowpipe-equipped",
		fail:    "treasure-trails-master-if-the-player-does-not-have-180-ranged-attack-or-has-the-toxic-blowpipe-equipped"},
	"cluehelper_cryptic_master_ghommal":          {attack: -1, other: 0, min: 100, hasMin: true},
	"cluehelper_cryptic_master_wizard_cromperty": {attack: 3, other: -1, min: 100, hasMin: true},
	"cluehelper_cryptic_master_abbot_langley":    {attack: -1, other: 3, max: -1, hasMax: true},
	"cluehelper_cryptic_master_monk_of_entrana":  {attack: -1, other: -1, wornAny: []int{game.HeadSlot, game.WeaponSlot, game.BodySlot, game.ShieldSlot, game.LegSlot}},
	"cluehelper_cryptic_master_mage_of_zamorak":  {attack: -1, other: -1, outfitCount: 3},
	"cluehelper_cryptic_master_juna":             {attack: -1, other: -1, outfitCount: 3},
	"cluehelper_cryptic_master_sir_vyvin":        {attack: -1, other: -1, outfit: true},
	"cluehelper_cryptic_master_viggora":          {attack: -1, other: -1, outfit: true, requirementEvent: "curse-of-the-empty-lord:viggora", pass: "treasure-trails-master-with-inventory-space"},
}

func isThreePart(cat *catalogue, st *step) bool {
	return cat.oneItem && st.family == "skillchallenge" && st.target == "none"
}

func isPart(cat *catalogue, st *step) bool {
	if !cat.oneItem || st.family != "cryptic" || st.falo {
		return false
	}
	for _, starter := range masterHotColdStarters {
		if st.key == starter {
			return false
		}
	}
	return true
}

func partRollable(st *step) bool {
	if masterUnrolled[st.key] {
		return false
	}
	// Upstream also requires a spawned NPC for npc parts; Go
	// has no spawn registry seam (named deviation).
	return true
}

func rollable(cat *catalogue, st *step) bool {
	if st.target == "kill" {
		// Upstream requires a world-spawned NPC; no Go seam
		// (named deviation, PHASE109_PLAN.md).
		return len(st.npcIDs) > 0
	}
	if st.skillItem != 0 {
		return len(cat.supportedTasks) > 0
	}
	if isThreePart(cat, st) {
		return len(cat.parts) >= 3
	}
	if st.family == "skillchallenge" {
		_, ok := skillChallenges[st.key]
		return ok
	}
	if st.family == "hotcold" {
		return false
	}
	return true
}
