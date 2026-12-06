package sailing

// Sailing crewmates (crew/Common.Crew.js): the shared crew
// state — who a player has met and recruited, the crew slots
// and their jobs — plus the cache-joined crewmate data
// (table 173: the ship NPC, the courier-crate forms and the
// Helmsmanship/Privateering/Deckhandiness stats), the crew
// varbits, and the requirement checks recruiting shares.
//
// The crew state persists in the "sailing:crew" player
// attribute (Common.Crew.js:8), as upstream persists it: the
// met and recruited id lists, the five slots and their
// positions, and the on-dock flag.

import (
	"sort"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// crewAttribute is Common.Crew.js:8's CREW_ATTRIBUTE.
const crewAttribute = "sailing:crew"

// crewMaxSlots is Common.Crew.js:9's MAX_SLOTS.
const crewMaxSlots = 5

// crewTable is the cache's sailing_crew table
// (Common.Crew.js:10).
const crewTable = 173

// Crew stats (Common.Crew.js:13-15): crew_stat_requirement's
// stat ids and the names messages give them.
const (
	crewStatHelmsmanship  = 1
	crewStatPrivateering  = 2
	crewStatDeckhandiness = 3
)

var crewStatNames = map[int]string{
	crewStatHelmsmanship:  "Helmsmanship",
	crewStatPrivateering:  "Privateering",
	crewStatDeckhandiness: "Deckhandiness",
}

var crewStatLetters = map[int]string{
	crewStatHelmsmanship:  "H",
	crewStatPrivateering:  "P",
	crewStatDeckhandiness: "D",
}

// Crew varbits (Common.Crew.js:17-29).
const (
	varbitCrewSelectedCrew     = 18310 // sailing_crew_selected_crew_id
	varbitCrewSelectedSlot     = 18311 // sailing_crew_selected_slot_id
	varbitCrewSlot0            = 19468 // sailing_crew_slot_1..5
	varbitCrewSlot0Position    = 19478 // sailing_crew_slot_1..5_position
	varbitCrewSidepanelSlot0   = 19243 // sailing_sidepanel_crew_slot_1..5
	varbitCrewSidepanelPos0    = 19238 // sailing_sidepanel_crew_slot_1..5_position
	varbitCrewOnDock           = 19503 // sailing_crew_on_dock
	varbitCrewAssignation      = 19106 // sailing_sidepanel_crew_assignation
	varbitCrewAssignationFac   = 19171 // ..._facility_viewed
	varbitCrewPlayerView       = 19234 // the crew tab's players/crew radio
	varbitCrewStoredHP0        = 19458 // sailing_boat_1_stored_hp (BoatHp.SeaCombat.js:26)
	varpTemporossKills         = 2934  // Common.Crew.js:42
	varbitChatboxTransparency  = 4608  // Recruit.Crew.js:17
	crewRegistrarGroup         = 938   // Registrar.Crew.js:11
	crewSidepanelGroup         = sidepanelGroup
	crewFacilitiesChild        = sidepanelFacilitiesChild
	crewAssignationChild       = crewPickerChild
	crewAssignationBackChild   = crewPickerBack
	crewRadioChildID           = crewRadioChild
	crewManagementMainModal    = (161 << 16) | 16
	scriptCrewMainModalOpen    = 2524 // Registrar.Crew.js:16
	ifEventOp1Crew             = 1 << 1
	crewRegistrarRecruits      = 10 // Registrar.Crew.js:19
	crewRegistrarCrewListChild = 6
	crewRegistrarRecruitsChild = 10
	crewRegistrarAssignChild   = 14
	crewRegistrarClearChild    = 15
)

// Where a crewmate works (Common.Crew.js:36): the sails, the
// helm (or both), hull repairs, and hotspot n at 6 + n.
const (
	crewPositionIdle         = 0
	crewPositionSails        = 2
	crewPositionHelm         = 3
	crewPositionHelmAndSails = 4
	crewPositionRepairs      = 5
	crewPositionHotspot0     = 6
)

// A crewmate's visibility varbit values
// (Common.Crew.js:42).
const (
	crewVisibilityUnrecruited = 0
	crewVisibilityPandemonium = 1
	crewVisibilityAboard      = 2
	crewVisibilityDock        = 3
)

// Crew requirements the tables do not carry, transcribed
// from sailing-crew.json (the CrewRow transcription keeps
// only id/key/name/level/page/npcs/varbits/variants/markers):
// each crewmate's quest and diary requirements and Tempoross
// kills (sailing-crew.json crew[].quests/diaries/tempoross;
// Common.Crew.js:196-202 meetsRequirements), Ex-Captain
// Siad's recruit Talk-to form (npcs.recruitTalk 15049), and
// Cabin Boy Jenkins's recruit-visibility varbit
// (varbits.recruitVisibility 19610; Common.Crew.js:303).
var crewQuestRequirements = map[int][]string{
	6:  {"in_aid_of_the_myreque"},
	7:  {"royal_trouble"},
	9:  {"the_tourist_trap"},
	10: {"dragon_slayer_i", "the_restless_ghost"},
}

var crewDiaryRequirements = map[int][][2]string{
	7: {{"fremennik", "easy"}, {"fremennik", "medium"}, {"fremennik", "hard"}},
}

var crewTemporossRequirements = map[int]int{
	8: 100,
}

var crewRecruitTalkNPC = map[int]int{
	9: 15049,
}

var crewRecruitVisibilityVarbit = map[int]int{
	10: 19610,
}

// crewNoBoatLines is Cabin Boy Jenkins's noBoat transcript
// steps (sailing-crew.json crew[9].noBoat), the only
// crewmate whose no-boat lines were captured
// (BankCargo.Crew.js:141-152).
type crewNoBoatStep struct {
	npc     string
	message string
}

var crewNoBoatLines = map[int]struct {
	ghostspeak        []crewNoBoatStep
	withoutGhostspeak []crewNoBoatStep
}{
	10: {
		ghostspeak: []crewNoBoatStep{
			{npc: "This some 'ghost ship' joke? If not, I reckon yer boat ain't here."},
		},
		withoutGhostspeak: []crewNoBoatStep{
			{npc: "Woooo wooo wooooo woooo."},
			{message: "You think Jenkins is either trying to tell you that your boat isn't at this dock, or he's telling you to go swim to Crandor. Could be either."},
		},
	},
}

// crewResolved is a crewmate's cache row (table 173): the
// ship NPC, the courier-crate forms and the stats
// (Common.Crew.js:57-79).
type crewResolved struct {
	shipNPC   int
	cargoNPCs []int
	stats     map[int]int
}

// crewMember is a crewmate aboard a boat, per slot
// (Common.Crew.js:250-254: { crew, npc, position }, plus the
// slot and the running job and walk task Assign keeps on the
// member).
type crewMember struct {
	slot     int
	crew     *CrewRow
	npc      *game.NPC
	position int
	job      *crewJob
	walk     *game.Task
}

// crewJob is a running crew job: stopped when the crewmate
// leaves it (Assign.Crew.js stopJob).
type crewJob struct {
	stop func()
}

// crewLeaving is a crewmate taken off a boat's crew while it
// sails, on deck until crew management closes
// (Deck.Crew.js:21).
type crewLeaving struct {
	crew *CrewRow
	npc  *game.NPC
}

// crewState is slice E's state: the crew aboard each boat,
// who has sailed on each boat this trip, the leaving
// crewmates, the wander tasks, the courier carriers, the
// cannon orders and manning, the resolved cache rows, and
// the transcript steps markers skipped.
type crewState struct {
	aboard       map[*game.Boat][]*crewMember
	sailed       map[*game.Boat]map[int]bool
	leaving      map[*game.Boat][]crewLeaving
	wanderers    map[*game.Boat]*game.Task
	carrying     map[*game.Player]*courierJob
	cannonOrders map[cannonKey]cannonOrder
	cannonManned map[cannonKey]*crewMember
	resolved     map[int]crewResolved
	resolvedOK   bool
	skipped      map[string]bool
}

func (c *crewState) init() {
	if c.aboard == nil {
		c.aboard = map[*game.Boat][]*crewMember{}
	}
	if c.sailed == nil {
		c.sailed = map[*game.Boat]map[int]bool{}
	}
	if c.leaving == nil {
		c.leaving = map[*game.Boat][]crewLeaving{}
	}
	if c.wanderers == nil {
		c.wanderers = map[*game.Boat]*game.Task{}
	}
	if c.carrying == nil {
		c.carrying = map[*game.Player]*courierJob{}
	}
	if c.cannonOrders == nil {
		c.cannonOrders = map[cannonKey]cannonOrder{}
	}
	if c.cannonManned == nil {
		c.cannonManned = map[cannonKey]*crewMember{}
	}
	if c.skipped == nil {
		c.skipped = map[string]bool{}
	}
}

// registerCrew wires slice E in Crew.Sailing.js's order:
// Recruit, Registrar, Deck, Assign, Helm, Salvage, Cannon,
// BankCargo, Courier, Dev.
func (s *shared) registerCrew() {
	s.crewState.init()
	s.api.PersistAttribute(crewAttribute, map[string]any{})
	s.registerCrewRecruit()
	s.registerCrewRegistrar()
	s.registerCrewDeck()
	s.registerCrewAssign()
	s.registerCrewHelm()
	s.registerCrewSalvage()
	s.registerCrewCannon()
	s.registerCrewBankCargo()
	s.registerCrewCourier()
	s.registerCrewDev()
}

// --- The crewmates (Common.Crew.js all/byId/byNpc) ---

// crewRows returns the transcribed crewmates, or nil while
// the tables are uninstalled.
func (s *shared) crewRows() []CrewRow {
	if !s.ready() {
		return nil
	}
	return s.tables.Crew.Crew
}

// crewByID returns the crewmate with a sailing-crew.json id
// (Common.Crew.js:81-83).
func (s *shared) crewByID(id int) *CrewRow {
	rows := s.crewRows()
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

// crewResolve joins the crewmates with their cache rows
// (table 173, Common.Crew.js:57-79), once the tables are
// installed.
func (s *shared) crewResolve() {
	c := s.crewState
	if c.resolvedOK || !s.ready() || s.tables.defs == nil {
		return
	}
	defs := s.tables.defs
	column := func(name string) int {
		id, ok, err := defs.GetDbColumn(crewTable, name)
		if err != nil || !ok {
			return -1
		}
		return id
	}
	uniqueID := column("unique_id")
	boatNPC := column("boat_npc")
	cargoNPC := column("cargo_npc")
	helm := column("stat_helmsmanship")
	privateering := column("stat_privateering")
	deckhand := column("stat_deckhandiness")
	rows, err := defs.GetDbTableRows(crewTable)
	if err != nil {
		return
	}
	c.resolved = map[int]crewResolved{}
	for _, crew := range s.tables.Crew.Crew {
		resolved := crewResolved{shipNPC: -1, stats: map[int]int{
			crewStatHelmsmanship: 0, crewStatPrivateering: 0, crewStatDeckhandiness: 0,
		}}
		for _, row := range rows {
			if row.Int(uniqueID, -1) != crew.ID {
				continue
			}
			resolved.shipNPC = row.Int(boatNPC, -1)
			if cargoNPC >= 0 {
				resolved.cargoNPCs = colInts(row, cargoNPC)
			}
			resolved.stats[crewStatHelmsmanship] = row.Int(helm, 0)
			resolved.stats[crewStatPrivateering] = row.Int(privateering, 0)
			resolved.stats[crewStatDeckhandiness] = row.Int(deckhand, 0)
			break
		}
		c.resolved[crew.ID] = resolved
	}
	c.resolvedOK = true
}

// crewShipNPC is a crewmate's boat NPC id (-1 unresolved).
func (s *shared) crewShipNPC(crew *CrewRow) int {
	s.crewResolve()
	if resolved, ok := s.crewState.resolved[crew.ID]; ok {
		return resolved.shipNPC
	}
	return -1
}

// crewCargoNPCs are a crewmate's courier-crate forms.
func (s *shared) crewCargoNPCs(crew *CrewRow) []int {
	s.crewResolve()
	if resolved, ok := s.crewState.resolved[crew.ID]; ok {
		return resolved.cargoNPCs
	}
	return nil
}

// crewBaseStat is a crewmate's own stat (before a keg).
func (s *shared) crewBaseStat(crew *CrewRow, stat int) int {
	s.crewResolve()
	if resolved, ok := s.crewState.resolved[crew.ID]; ok {
		return resolved.stats[stat]
	}
	return 0
}

// crewByNPC returns the crewmate an NPC id (any of its
// forms) belongs to, and which form: dock, ship, cargo,
// recruit, pandemonium or world (Common.Crew.js:86-98).
func (s *shared) crewByNPC(npcID int) (*CrewRow, string) {
	for _, crew := range s.crewRows() {
		row := s.crewByID(crew.ID)
		npcs := row.NPCs
		if npcID != 0 && npcID == npcs.Dock {
			return row, "dock"
		}
		if ship := s.crewShipNPC(row); ship >= 0 && npcID == ship {
			return row, "ship"
		}
		for _, cargoNPC := range s.crewCargoNPCs(row) {
			if npcID == cargoNPC {
				return row, "cargo"
			}
		}
		if talk, ok := crewRecruitTalkNPC[row.ID]; ok && npcID == talk {
			return row, "recruit"
		}
		if npcs.Recruit != 0 && npcID == npcs.Recruit {
			return row, "recruit"
		}
		if npcs.Pandemonium != 0 && npcID == npcs.Pandemonium {
			return row, "pandemonium"
		}
		if npcs.World != 0 && npcID == npcs.World {
			return row, "world"
		}
	}
	return nil, ""
}

// crewStatOf is a crewmate's stat on a boat: their own,
// raised by a keg of whirlpool surprise
// (Common.Crew.js:100-103 statOf; Kegs.Sailing.js:235-240
// crewStat: stats 1 and 3 to a minimum of 2 while a keg
// holds whirlpool surprise, hotspot data 3 —
// Kegs.Sailing.js:36-40, 58-61). The keg's filling and
// emptying are slice C's (Kegs); the boost reads the saved
// hotspot data directly, as hasKeg does.
func (s *shared) crewStatOf(owned *game.OwnedBoat, crew *CrewRow, stat int) int {
	value := s.crewBaseStat(crew, stat)
	if (stat == crewStatHelmsmanship || stat == crewStatDeckhandiness) && owned != nil {
		for _, data := range owned.HotspotData {
			if data == whirlpoolSurpriseData && value < whirlpoolMinimum {
				return whirlpoolMinimum
			}
		}
	}
	return value
}

// whirlpoolSurpriseData is whirlpool surprise's hotspot
// extra data (Kegs.Sailing.js:37); whirlpoolMinimum its
// crew-stat floor (Kegs.Sailing.js:58).
const (
	whirlpoolSurpriseData = 3
	whirlpoolMinimum      = 2
)

// crewStatLine is "H2 P1 D3" as the assignment menu titles
// them (Common.Crew.js:105-108).
func (s *shared) crewStatLine(crew *CrewRow) string {
	line := ""
	for _, stat := range []int{crewStatHelmsmanship, crewStatPrivateering, crewStatDeckhandiness} {
		if line != "" {
			line += " "
		}
		line += crewStatLetters[stat] + itoa(s.crewBaseStat(crew, stat))
	}
	return line
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	digits := ""
	for v > 0 {
		digits = string(rune('0'+v%10)) + digits
		v /= 10
	}
	if neg {
		return "-" + digits
	}
	return digits
}

// --- The saved crew state (Common.Crew.js state/save/update) ---

// crewSaved is a player's crew: who they have met and
// recruited, the slots and their jobs, and the on-dock flag
// (Common.Crew.js:110-122).
type crewSaved struct {
	met       []int
	recruited []int
	slots     [crewMaxSlots]int
	positions [crewMaxSlots]int
	onDock    bool
}

// crewStateOf reads the player's saved crew
// (Common.Crew.js:110-122). The attribute is stored as a
// map (the hunter precedent); the decoder also accepts the
// JSON-decoded forms a save round-trip produces.
func (s *shared) crewStateOf(p *game.Player) crewSaved {
	var saved crewSaved
	if p == nil {
		return saved
	}
	raw, ok := p.GetAttribute(crewAttribute).(map[string]any)
	if !ok {
		return saved
	}
	saved.met = crewIntList(raw["met"])
	saved.recruited = crewIntList(raw["recruited"])
	for i, v := range crewIntList(raw["slots"]) {
		if i < crewMaxSlots {
			saved.slots[i] = v
		}
	}
	for i, v := range crewIntList(raw["positions"]) {
		if i < crewMaxSlots {
			saved.positions[i] = v
		}
	}
	saved.onDock, _ = raw["onDock"].(bool)
	return saved
}

// crewIntList reads an int list from an attribute value in
// either its in-memory ([]int) or save-decoded ([]any of
// numbers) form.
func crewIntList(value any) []int {
	switch list := value.(type) {
	case []int:
		return append([]int(nil), list...)
	case []any:
		out := make([]int, 0, len(list))
		for _, entry := range list {
			out = append(out, crewIntValue(entry))
		}
		return out
	}
	return nil
}

func crewIntValue(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

// crewSave writes the saved crew (Common.Crew.js:124-126).
func (s *shared) crewSave(p *game.Player, saved crewSaved) {
	if p == nil {
		return
	}
	p.SetAttribute(crewAttribute, map[string]any{
		"met":       append([]int(nil), saved.met...),
		"recruited": append([]int(nil), saved.recruited...),
		"slots":     append([]int(nil), saved.slots[:]...),
		"positions": append([]int(nil), saved.positions[:]...),
		"onDock":    saved.onDock,
	})
}

// crewUpdate changes the saved crew, then sends the crew
// varbits unless send is false (Common.Crew.js:128-135).
func (s *shared) crewUpdate(p *game.Player, send bool, change func(*crewSaved)) crewSaved {
	saved := s.crewStateOf(p)
	change(&saved)
	s.crewSave(p, saved)
	if send {
		s.crewSendVarbits(p)
	}
	return saved
}

func crewContains(list []int, id int) bool {
	for _, v := range list {
		if v == id {
			return true
		}
	}
	return false
}

// crewIsRecruited reports whether a crewmate is recruited
// (Common.Crew.js:137-139).
func (s *shared) crewIsRecruited(p *game.Player, id int) bool {
	return crewContains(s.crewStateOf(p).recruited, id)
}

// crewHasMet reports whether a crewmate has been met
// (Common.Crew.js:141-143).
func (s *shared) crewHasMet(p *game.Player, id int) bool {
	return crewContains(s.crewStateOf(p).met, id)
}

// crewSetMet marks a crewmate met (Common.Crew.js:145-148).
func (s *shared) crewSetMet(p *game.Player, id int) {
	if s.crewHasMet(p, id) {
		return
	}
	s.crewUpdate(p, true, func(saved *crewSaved) { saved.met = append(saved.met, id) })
}

// crewSlotLimit is the crew slots unlocked: one at each
// "Maximum crewmates" level, by base Sailing level
// (Common.Crew.js:150-154).
func (s *shared) crewSlotLimit(p *game.Player) int {
	if !s.ready() {
		return 0
	}
	level := sailingMaxLevel(p)
	limit := 0
	for _, required := range s.tables.Crew.SlotLevels {
		if level >= required {
			limit++
		}
	}
	return limit
}

// crewFreeSlot is the first free unlocked slot, or -1
// (Common.Crew.js:156-160).
func (s *shared) crewFreeSlot(p *game.Player) int {
	saved := s.crewStateOf(p)
	for slot := 0; slot < s.crewSlotLimit(p); slot++ {
		if saved.slots[slot] == 0 {
			return slot
		}
	}
	return -1
}

// crewSlotOf is the slot a crewmate is in, or -1
// (Common.Crew.js:162-165).
func (s *shared) crewSlotOf(p *game.Player, id int) int {
	saved := s.crewStateOf(p)
	for slot, slotID := range saved.slots {
		if slotID == id {
			return slot
		}
	}
	return -1
}

// --- Requirement queries (Common.Crew.js questComplete et al.) ---

// questCompleteRequest is the "quest:is-complete" query
// (Common.Crew.js:171-175): content answers Complete; it
// defaults false, so an unanswered query fails closed (no
// quest system exists in Go).
type questCompleteRequest struct {
	Player   *game.Player
	Key      string
	Complete bool
}

// diaryCompleteRequest is the "diary:is-complete" query
// (Common.Crew.js:177-181), failing closed the same way.
type diaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

func (s *shared) crewQuestComplete(p *game.Player, key string) bool {
	request := &questCompleteRequest{Player: p, Key: key}
	s.emitEvent("quest:is-complete", request)
	return request.Complete
}

func (s *shared) crewDiaryComplete(p *game.Player, diary, tier string) bool {
	request := &diaryCompleteRequest{Player: p, Diary: diary, Tier: tier}
	s.emitEvent("diary:is-complete", request)
	return request.Complete
}

// crewPandemoniumDone reports the Pandemonium quest done
// (Common.Crew.js:183-185).
func (s *shared) crewPandemoniumDone(p *game.Player) bool {
	return s.crewQuestComplete(p, "pandemonium")
}

// crewMeetsRequirements is everything a crewmate asks for:
// their Sailing level (boostable), quests, diaries and
// Tempoross kills (Common.Crew.js:187-196).
// crewVarpGetter is the session's varp read surface.
type crewVarpGetter interface{ GetVarp(id int) int }

func crewGetVarp(p *game.Player, id int) int {
	if p == nil {
		return 0
	}
	if w, ok := p.Session.(crewVarpGetter); ok {
		return w.GetVarp(id)
	}
	return 0
}

func crewBoolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (s *shared) crewMeetsRequirements(p *game.Player, crew *CrewRow) bool {
	if sailingLevel(p) < crew.Level {
		return false
	}
	for _, key := range crewQuestRequirements[crew.ID] {
		if !s.crewQuestComplete(p, key) {
			return false
		}
	}
	for _, diary := range crewDiaryRequirements[crew.ID] {
		if !s.crewDiaryComplete(p, diary[0], diary[1]) {
			return false
		}
	}
	if kills, ok := crewTemporossRequirements[crew.ID]; ok {
		if crewGetVarp(p, varpTemporossKills) < kills {
			return false
		}
	}
	return true
}

// Ghostspeak amulets and Morytania legs 2+
// (Common.Crew.js:198-199).
var (
	ghostspeakAmulets = map[int]bool{552: true, 4250: true}
	morytaniaLegs2Up  = map[int]bool{13113: true, 13114: true, 13115: true}
)

// crewHearsGhosts reports hearing ghosts: a ghostspeak
// amulet, or Morytania legs 2 or better
// (Common.Crew.js:201-206).
func (s *shared) crewHearsGhosts(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	amulet := p.Equipment().Get(game.AmuletSlot)
	if ghostspeakAmulets[amulet.ID()] {
		return true
	}
	legs := p.Equipment().Get(game.LegSlot)
	return morytaniaLegs2Up[legs.ID()]
}

// crewRecruit recruits a crewmate: toBoat takes the first
// free slot; otherwise they wait at the Pandemonium.
// Returns the slot taken, or -1 (Common.Crew.js:208-229).
func (s *shared) crewRecruit(p *game.Player, crew *CrewRow, toBoat bool) int {
	taken := -1
	s.crewUpdate(p, false, func(saved *crewSaved) {
		if !crewContains(saved.recruited, crew.ID) {
			saved.recruited = append(saved.recruited, crew.ID)
		}
		if !crewContains(saved.met, crew.ID) {
			saved.met = append(saved.met, crew.ID)
		}
		if !toBoat || crewContains(saved.slots[:], crew.ID) {
			return
		}
		for slot := 0; slot < s.crewSlotLimit(p); slot++ {
			if saved.slots[slot] != 0 {
				continue
			}
			saved.slots[slot] = crew.ID
			saved.positions[slot] = crewPositionIdle
			taken = slot
			return
		}
	})
	sendVarbit(p, crew.Varbits.Unlocked, 1)
	if taken >= 0 {
		sendVarbit(p, varbitCrewSlot0+taken, crew.ID)
	}
	return taken
}

// --- Deck movement (Common.Crew.js walkTo/placeAt) ---

// crewWalkTo walks a crewmate to a deck tile, running to a
// job (Common.Crew.js:231-241). Their home moves there
// first: the movement coordinator walks an NPC off its home
// straight back to it. The route is queued as tile-by-tile
// checkpoints (the coordinator's addSteps shape,
// npc_movement_coordinator.go) — Go's NPC routeTo is
// private to the coordinator, and the walk task re-issues
// the walk and places the crewmate after the timeout, as
// upstream's PathFinder walk does.
func (s *shared) crewWalkTo(npc *game.NPC, target game.Location, run bool) {
	if npc == nil {
		return
	}
	npc.SetSpawnPosition(game.Location{X: target.X, Y: target.Y, Z: npc.Location().Z})
	if run {
		npc.SetMovementSteps(2)
	} else {
		npc.SetMovementSteps(1)
	}
	queue := npc.MovementQueue()
	if queue == nil {
		return
	}
	queue.Reset(true)
	last := npc.Location()
	deltaX := target.X - last.X
	deltaY := target.Y - last.Y
	steps := deltaX
	if -deltaX > steps {
		steps = -deltaX
	}
	if deltaY > steps {
		steps = deltaY
	}
	if -deltaY > steps {
		steps = -deltaY
	}
	for i := 0; i < steps; i++ {
		if deltaX < 0 {
			deltaX++
		} else if deltaX > 0 {
			deltaX--
		}
		if deltaY < 0 {
			deltaY++
		} else if deltaY > 0 {
			deltaY--
		}
		queue.AddCheckpoint(game.Location{X: target.X - deltaX, Y: target.Y - deltaY, Z: target.Z})
	}
}

// crewPlaceAt puts a crewmate on a deck tile at once, home
// included (Common.Crew.js:243-247).
func (s *shared) crewPlaceAt(npc *game.NPC, location game.Location) {
	if npc == nil {
		return
	}
	npc.SetSpawnPosition(location)
	if queue := npc.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	npc.SetLocation(location)
}

// --- Crew aboard (Common.Crew.js crewAboard et al.) ---

// crewAboard returns the crew aboard a boat, per slot
// (Common.Crew.js:253-255).
func (s *shared) crewAboard(boat *game.Boat) []*crewMember {
	if boat == nil {
		return nil
	}
	return s.crewState.aboard[boat]
}

// crewSetAboard records the crew aboard a boat; everyone
// who has sailed on it this trip counts as aboard until it
// ends (Common.Crew.js:257-266).
func (s *shared) crewSetAboard(boat *game.Boat, members []*crewMember) {
	c := s.crewState
	if len(members) > 0 {
		c.aboard[boat] = members
	} else {
		delete(c.aboard, boat)
	}
	if len(members) == 0 {
		return
	}
	ids := c.sailed[boat]
	if ids == nil {
		ids = map[int]bool{}
		c.sailed[boat] = ids
	}
	for _, member := range members {
		ids[member.crew.ID] = true
	}
}

// crewEndTrip ends a boat's trip: no one counts as aboard
// any more (Common.Crew.js:268-272).
func (s *shared) crewEndTrip(boat *game.Boat) {
	delete(s.crewState.aboard, boat)
	delete(s.crewState.sailed, boat)
}

// crewMemberFor returns the crewmate aboard an NPC belongs
// to, with their boat (Common.Crew.js:274-282).
func (s *shared) crewMemberFor(npc *game.NPC) (*game.Boat, *crewMember) {
	for boat, members := range s.crewState.aboard {
		for _, member := range members {
			if member.npc == npc {
				return boat, member
			}
		}
	}
	return nil, nil
}

// crewVisibilityOf is a crewmate's visibility value
// (Common.Crew.js:284-292).
func (s *shared) crewVisibilityOf(p *game.Player, crew *CrewRow, saved crewSaved) int {
	if !crewContains(saved.recruited, crew.ID) {
		return crewVisibilityUnrecruited
	}
	var boat *game.Boat
	if core := s.sailingCore(); core != nil {
		boat = core.InstanceAboard(p)
	}
	if boat != nil && s.crewState.sailed[boat][crew.ID] {
		return crewVisibilityAboard
	}
	if saved.onDock && saved.slots[0] == crew.ID && boat == nil {
		return crewVisibilityDock
	}
	return crewVisibilityPandemonium
}

// crewSendVarbits sends every crew varbit: who is met and
// recruited and where they are, and the crew slots
// (Common.Crew.js:294-313).
func (s *shared) crewSendVarbits(p *game.Player) {
	if p == nil || !s.ready() {
		return
	}
	saved := s.crewStateOf(p)
	for _, crew := range s.tables.Crew.Crew {
		if crew.Varbits.Met != 0 {
			sendVarbit(p, crew.Varbits.Met, crewBoolInt(crewContains(saved.met, crew.ID)))
		}
		sendVarbit(p, crew.Varbits.Unlocked, crewBoolInt(crewContains(saved.recruited, crew.ID)))
		sendVarbit(p, crew.Varbits.Visibility, s.crewVisibilityOf(p, s.crewByID(crew.ID), saved))
		if recruitVisibility, ok := crewRecruitVisibilityVarbit[crew.ID]; ok {
			sendVarbit(p, recruitVisibility, crewBoolInt(!crewContains(saved.recruited, crew.ID)))
		}
	}
	for slot := 0; slot < crewMaxSlots; slot++ {
		sendVarbit(p, varbitCrewSlot0+slot, saved.slots[slot])
		sendVarbit(p, varbitCrewSlot0Position+slot, saved.positions[slot])
	}
	ashore := true
	if core := s.sailingCore(); core != nil {
		ashore = core.InstanceAboard(p) == nil
	}
	onDock := 0
	if saved.onDock && ashore {
		onDock = saved.slots[0]
	}
	sendVarbit(p, varbitCrewOnDock, onDock)
}

// crewChangedEvent is the "sailing:crew-changed" payload:
// {player} (Registrar.Crew.js:99, Dev.Crew.js:20).
type crewChangedEvent struct {
	Player *game.Player
}

// crewEmitChanged emits sailing:crew-changed.
func (s *shared) crewEmitChanged(p *game.Player) {
	s.emitEvent("sailing:crew-changed", crewChangedEvent{Player: p})
}

// crewEmitCargoChanged emits sailing:cargo-changed
// {player, boat: owned} (Salvage.Crew.js:114,
// Repair.Crew.js:42).
func (s *shared) crewEmitCargoChanged(p *game.Player, owned *game.OwnedBoat) {
	s.emitEvent("sailing:cargo-changed", map[string]any{"player": p, "boat": owned})
}

// crewOwnedAboard is the owned record of the boat the
// player is aboard (Assign.Crew.js:132-134 ownedAboard).
func (s *shared) crewOwnedAboard(p *game.Player, boat *game.Boat) *game.OwnedBoat {
	core := s.sailingCore()
	if core == nil || core.InstanceAboard(p) != boat {
		return nil
	}
	return core.ActiveBoat(p)
}

// crewSortMembers orders members by slot
// (Deck.Crew.js:137, 177).
func crewSortMembers(members []*crewMember) {
	sort.Slice(members, func(i, j int) bool { return members[i].slot < members[j].slot })
}

// crewPrompt shows a chatbox menu of up to five choices,
// four and "More..." when there are more
// (Assign.Crew.js:153-165).
type crewChoice struct {
	label  string
	choose func()
}

func (s *shared) crewPrompt(p *game.Player, title string, choices []crewChoice, offset int) {
	more := len(choices)-offset > 5
	shown := 5
	if more {
		shown = 4
	}
	end := offset + shown
	if end > len(choices) {
		end = len(choices)
	}
	var pairs []any
	for _, choice := range choices[offset:end] {
		choice := choice
		pairs = append(pairs, choice.label, plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			sendVarbit(player, varbitBusy, 0)
			choice.choose()
		}))
	}
	if more {
		pairs = append(pairs, "More...", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			s.crewPrompt(player, title, choices, offset+4)
		}))
	}
	sendVarbit(p, varbitBusy, 1)
	s.api.SendMultiChatboxPrompt(p, title, pairs...)
}

// crewSchedule schedules a task on the task manager.
func (s *shared) crewSchedule(task *game.Task) {
	if tm := s.taskManager(); tm != nil && task != nil {
		tm.Schedule(task)
	}
}

// crewCountdown schedules a one-shot task ticks ticks from
// now and returns it (the CountdownTask shape).
func (s *shared) crewCountdown(ticks int, action func()) *game.Task {
	task := game.NewTask(ticks, func(cycle int64) bool {
		action()
		return true
	})
	s.crewSchedule(task)
	return task
}
