package sailing

// Sea charting (Charting.Sailing.js + charting/): 358 tasks
// around the seas, of six kinds (generic, spyglass, current
// duck, drink crate, weather troll, mermaid guide), each
// charted once into the Captain's log for Sailing XP, with
// bonuses for whole seas and oceans paid out by Chartin'
// Charles. This file is Common.Charting.js (the spots and
// seas from the cache, each player's saved charts, the
// variables the client draws the Captain's log and the
// rapids from, and the one way every kind of spot is
// charted) plus Progress.Charting.js (the login send and
// the charting:mark / charting:chart events).
//
// Spots: cache DB table 154 (sailing_charting_core, 358
// rows): unique_id, hint (the task), sailing_sea,
// sailing_sea_secondary, give_repeat_xp (current ducks),
// charting_type (the type's table, 155-160). Seas: table
// 201 (sailing_sea): unique_id, ocean_id, name, type (0
// sea, 1 ocean, 2 bonus group, 3 the Miscellaneous groups'
// "ocean"), ocean, required_level, xp_level,
// has_charting_rapids. Per spot, charting.json (transcribed
// in tables_data.go) adds what the cache leaves out.
//
// Scope boundary (PHASE62_PLAN.md §1.6): quest gates fail
// closed (no quest:is-complete answerer exists in Go), so
// the current-duck spots other than Catherby Bay and the
// drink crates stay shut until the quest content lands;
// the spyglass view's side-tab hiding (the random-events
// Teleports helper) is not ported — the view plays with
// the tabs left up, the NPC/ground-item options and XP
// drops still hidden. Diary, collection-log, settings and
// notification producers degrade to their no-producer
// defaults; the emits are kept.

import (
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Cache DB tables and spot types (Common.Charting.js).
const (
	chartCoreTable = 154
	chartSeaTable  = 201
)

var chartSpotTypes = map[int]string{
	155: "generic",
	156: "spyglass",
	157: "current_duck",
	158: "drink_crate",
	159: "weather_troll",
	160: "mermaid_guide",
}

// Sea kinds (Common SEA_TYPE).
const (
	seaTypeSea           = 0
	seaTypeOcean         = 1
	seaTypeGroup         = 2
	seaTypeMiscellaneous = 3
)

// chartProgressAttribute is a player's charts (persisted):
// the spots' unique ids, and the oceans whose bonus is
// owed or paid (Common PROGRESS_ATTRIBUTE).
const chartProgressAttribute = "charting:progress"

// Client variables (Common.Charting.js): sailing_charting_
// completion_0..11: spot uid n is bit n&31 of varp 5016 +
// (n>>5) (script 9004); sea completion and sea-ever-complete
// interleaved from 5028/5029; xp-owed 5034 (bit = ocean_id);
// total entries 5037.
const (
	varpChartSpots           = 5016
	chartSpotWords           = 12
	varpChartSeaComplete     = 5028
	varpChartSeaEverComplete = 5029
	chartSeaWords            = 3
	varpChartXPOwed          = 5034
	varpChartTotalEntries    = 5037

	varbitChartFullCompletion    = 18564
	varbitChartFullCompletionEvr = 18565
	varbitChartFullXPOwed        = 18571
	// varbitChartPopupDisabled is settings_sailing_charting_
	// popup: All Settings "Charting popups" off.
	varbitChartPopupDisabled = 18142
)

const (
	soundCharted           = 11166
	chartNotificationTitle = "Charting Complete!"
)

// fullyChartedJingle is a sea, group, ocean or the entire
// sea fully charted: its popup's jingle (Common
// FULLY_CHARTED_JINGLE).
var fullyChartedJingle = map[string]any{"id": 830, "length": 3994}

// chartSea is one cache sailing_sea row with its ocean and
// spot counts filled in (Common allSeas).
type chartSea struct {
	row      int
	uid      int
	oceanID  int
	key      string
	name     string
	typ      int
	oceanRow int
	ocean    *chartSea
	level    int
	xpLevel  int
	rapids   bool
	spots    []*chartSpot
}

// chartSpot is one charting task (Common allSpots): the
// cache row merged with its charting.json row.
type chartSpot struct {
	uid          int
	key          string
	typ          string
	hint         string
	sea          *chartSea
	secondarySea *chartSea
	repeatXP     bool
	// row is the transcribed charting.json row (flavour,
	// location, view, route, drink, mermaid).
	row *ChartSpotRow
	// item is a drink task's bottle item id, resolved from
	// the cache at build (DrinkCrate drinks()).
	item int
	// counts is a mermaid riddle's per-answer quantities
	// (charting.json mermaid.counts, transcribed in
	// charting_mermaid.go: the tables' ChartMermaidRow does
	// not carry the field).
	counts []int
}

// chartProgress is a player's saved charts (Common
// progress): charted spot uids, ocean rows owed and paid,
// and the full-completion flags.
type chartProgress struct {
	charted  []int
	owed     []int
	paid     []int
	fullOwed bool
	fullPaid bool
}

// chartState is the slice state: the resolved spots/seas
// and every sub-unit's live sessions.
type chartState struct {
	built       bool
	spotsByUID  map[int]*chartSpot
	spotsByKey  map[string]*chartSpot
	spotsByType map[string][]*chartSpot
	seasByRow   map[int]*chartSea
	// byLoc maps a generic spot's loc id to its spot
	// (Generic spotsByLoc); usableDeckDone records that
	// the ids were registered usable from deck.
	byLoc          map[int]*chartSpot
	usableDeckDone bool
	// drinkByItem maps a drink bottle item id to its spot
	// (DrinkCrate drinks()).
	drinkByItem map[int]*chartSpot
	// varbitIDs caches varbit ids resolved by name.
	varbitIDs map[string]int
	// placed records the startup placement (markers and
	// crates) having run.
	placed bool

	viewing    map[*game.Player]*spyglassView
	ducks      map[*game.Player]*duckRun
	pending    map[*game.Player]*drinkChoice
	effects    map[*game.Player]map[string]*drinkEffect
	scenes     map[*game.Player]*fishierScene
	knockbacks map[*game.Player]*game.ForceMovementTask
	poteen     map[*game.Player]*poteenSession

	trollCombatRegistered bool
	rocksID               int
	daddyID               int
}

// ensureChart returns the slice state with its maps ready.
func (s *shared) ensureChart() *chartState {
	if s.chartState == nil {
		s.chartState = &chartState{}
	}
	st := s.chartState
	if st.viewing == nil {
		st.viewing = map[*game.Player]*spyglassView{}
		st.ducks = map[*game.Player]*duckRun{}
		st.pending = map[*game.Player]*drinkChoice{}
		st.effects = map[*game.Player]map[string]*drinkEffect{}
		st.scenes = map[*game.Player]*fishierScene{}
		st.knockbacks = map[*game.Player]*game.ForceMovementTask{}
		st.poteen = map[*game.Player]*poteenSession{}
		st.varbitIDs = map[string]int{}
	}
	return st
}

// registerCharting wires the slice in Charting.Sailing.js's
// order: Progress, Markers, Generic, Spyglass, CurrentDuck,
// Weather, DrinkCrate (with Poteen, DrinkEffects,
// CorpseRevival, FishierStout, TrollCombat), Mermaid,
// Tutor, Dev.
func (s *shared) registerCharting() {
	s.ensureChart()
	s.api.PersistAttribute(chartProgressAttribute, map[string]any{})
	s.api.PersistAttribute(attrDuckResetAt, 0)
	s.api.PersistAttribute(attrDrinkNoWarning, false)
	s.api.PersistAttribute(attrWeatherStation)
	s.api.PersistAttribute(attrFishierArena, false)
	s.api.PersistAttribute(attrFishierRewards, 0)
	s.api.PersistAttribute(attrPoteenReward, false)

	s.api.OnPlayerLogin(s.chartLogin)
	s.api.OnCustomEvent("charting:mark", s.chartMarkEvent)
	s.api.OnCustomEvent("charting:chart", s.chartChartEvent)
	s.api.OnServerStartup(s.chartStartup)

	s.registerChartGeneric()
	s.registerChartSpyglass()
	s.registerChartDuck()
	s.registerChartWeather()
	s.registerChartDrinks()
	s.registerChartMermaid()
	s.registerChartTutor()
	s.registerChartDev()
}

// chartStartup places the hint markers and drink crates
// and registers the fishier troll combat methods, once
// the tables (and so the cache) are installed (Markers
// placeMarkers, DrinkCrate placeCrates, TrollCombat
// attach; TS resolves cache ids at attach, Go at startup
// when the definitions exist).
func (s *shared) chartStartup(*plugins.ServerLifecycleEvent) {
	if !s.chartData() {
		return
	}
	st := s.ensureChart()
	if !st.placed {
		st.placed = true
		s.placeChartMarkers()
		s.placeDrinkCrates()
	}
	s.registerTrollCombat()
}

// ---------------------------------------------------------------------------
// Spots and seas (Common allSeas / allSpots)
// ---------------------------------------------------------------------------

// chartData builds the spots and seas from the cache DB
// tables merged with the transcribed charting.json,
// reporting false while the tables are uninstalled (the
// NoCache degradation).
func (s *shared) chartData() bool {
	st := s.ensureChart()
	if st.built {
		return true
	}
	if !s.ready() || s.tables.defs == nil {
		return false
	}
	defs := s.tables.defs
	seaCol := func(name string) int {
		id, ok, err := defs.GetDbColumn(chartSeaTable, name)
		if err != nil || !ok {
			return -1
		}
		return id
	}
	seaRows, err := defs.GetDbTableRows(chartSeaTable)
	if err != nil {
		return false
	}
	seas := map[int]*chartSea{}
	for _, row := range seaRows {
		rowName, _, _ := defs.GetDbRowName(row.ID())
		sea := &chartSea{
			row:      row.ID(),
			uid:      row.Int(seaCol("unique_id"), -1),
			oceanID:  row.Int(seaCol("ocean_id"), -1),
			key:      strings.TrimPrefix(rowName, "sailing_sea_"),
			name:     row.String(seaCol("name")),
			typ:      row.Int(seaCol("type"), seaTypeSea),
			oceanRow: row.Int(seaCol("ocean"), -1),
			level:    row.Int(seaCol("required_level"), 1),
			xpLevel:  row.Int(seaCol("xp_level"), -1),
			rapids:   row.Int(seaCol("has_charting_rapids"), 0) == 1,
		}
		seas[sea.row] = sea
	}
	for _, sea := range seas {
		sea.ocean = seas[sea.oceanRow]
	}
	coreCol := func(name string) int {
		id, ok, err := defs.GetDbColumn(chartCoreTable, name)
		if err != nil || !ok {
			return -1
		}
		return id
	}
	coreRows, err := defs.GetDbTableRows(chartCoreTable)
	if err != nil {
		return false
	}
	spotsByUID := map[int]*chartSpot{}
	spotsByKey := map[string]*chartSpot{}
	spotsByType := map[string][]*chartSpot{}
	for _, row := range coreRows {
		rowName, _, _ := defs.GetDbRowName(row.ID())
		key := strings.TrimSuffix(strings.TrimPrefix(rowName, "sailing_charting_"), "_core")
		sea := seas[row.Int(coreCol("sailing_sea"), -1)]
		typ := chartSpotTypes[row.Int(coreCol("charting_type"), -1)]
		if typ == "" {
			typ = "generic"
		}
		spot := &chartSpot{
			uid:          row.Int(coreCol("unique_id"), -1),
			key:          key,
			typ:          typ,
			hint:         row.String(coreCol("hint")),
			sea:          sea,
			secondarySea: seas[row.Int(coreCol("sailing_sea_secondary"), -1)],
			repeatXP:     row.Int(coreCol("give_repeat_xp"), 0) == 1,
			counts:       mermaidCounts[key],
		}
		if data, ok := s.tables.Charting.Spots[key]; ok {
			dataCopy := data
			spot.row = &dataCopy
		} else {
			spot.row = &ChartSpotRow{UID: spot.uid}
		}
		spotsByUID[spot.uid] = spot
		spotsByKey[key] = spot
		spotsByType[typ] = append(spotsByType[typ], spot)
		if sea != nil {
			sea.spots = append(sea.spots, spot)
		}
	}
	st.spotsByUID = spotsByUID
	st.spotsByKey = spotsByKey
	st.spotsByType = spotsByType
	st.seasByRow = seas
	st.built = true
	s.buildChartIndexes()
	return true
}

// buildChartIndexes resolves the cache-id indexes the
// sub-units key on: generic loc ids (registered usable
// from deck) and drink bottle item ids (Generic
// spotsByLoc, DrinkCrate drinks()).
func (s *shared) buildChartIndexes() {
	st := s.ensureChart()
	defs := s.tables.defs
	st.byLoc = map[int]*chartSpot{}
	var locIDs []int
	for _, spot := range st.spotsByType["generic"] {
		name := genericLocNames[spot.key]
		if name == "" {
			name = "sailing_charting_" + spot.key
		}
		if id, ok, err := defs.GetLocId(name); err == nil && ok {
			st.byLoc[id] = spot
			locIDs = append(locIDs, id)
		}
	}
	if s.api != nil && !st.usableDeckDone {
		st.usableDeckDone = true
		entries := make([]any, 0, len(locIDs))
		for _, id := range locIDs {
			entries = append(entries, id)
		}
		s.api.SetUsableFromDeck(entries...)
	}
	st.drinkByItem = map[int]*chartSpot{}
	for _, spot := range st.spotsByType["drink_crate"] {
		if id, ok, err := defs.GetObjId("sailing_charting_" + spot.key); err == nil && ok {
			spot.item = id
			st.drinkByItem[id] = spot
		}
	}
}

// spotByKey returns the spot with a key, or nil (Common
// spotByKey).
func (s *shared) spotByKey(key string) *chartSpot {
	if !s.chartData() {
		return nil
	}
	return s.chartState.spotsByKey[key]
}

// spotsOfType returns every spot of a kind (Common
// spotsOfType).
func (s *shared) spotsOfType(typ string) []*chartSpot {
	if !s.chartData() {
		return nil
	}
	return s.chartState.spotsByType[typ]
}

// oceanSpots returns the spots charted towards an ocean
// (or the Miscellaneous groups): those of its seas (Common
// oceanSpots).
func (s *shared) oceanSpots(ocean *chartSea) []*chartSpot {
	if ocean == nil || !s.chartData() {
		return nil
	}
	var out []*chartSpot
	for _, sea := range s.chartState.seasByRow {
		if sea.ocean == ocean {
			out = append(out, sea.spots...)
		}
	}
	return out
}

// spotLocation returns a spot's charting.json location,
// reporting false when the row carries none (the [0,0]
// zero value; no task sits at the map origin).
func spotLocation(spot *chartSpot) (int, int, bool) {
	if spot == nil || spot.row == nil {
		return 0, 0, false
	}
	x, y := spot.row.Location[0], spot.row.Location[1]
	return x, y, x != 0 || y != 0
}

// spotLocation2 returns a spot's second location (a
// weather task's reading spot).
func spotLocation2(spot *chartSpot) (int, int, bool) {
	if spot == nil || spot.row == nil {
		return 0, 0, false
	}
	x, y := spot.row.Location2[0], spot.row.Location2[1]
	return x, y, x != 0 || y != 0
}

// ---------------------------------------------------------------------------
// Progress (Common progress / updateProgress / sendProgress)
// ---------------------------------------------------------------------------

// chartProgressOf reads a player's saved charts (Common
// progress). The persisted form is a JSON map; the reader
// tolerates the in-memory shapes too.
func chartProgressOf(p *game.Player) chartProgress {
	var out chartProgress
	if p == nil {
		return out
	}
	saved, _ := p.GetAttribute(chartProgressAttribute).(map[string]any)
	if saved == nil {
		return out
	}
	out.charted = attrIntList(saved["charted"])
	out.owed = attrIntList(saved["owed"])
	out.paid = attrIntList(saved["paid"])
	out.fullOwed, _ = saved["fullOwed"].(bool)
	out.fullPaid, _ = saved["fullPaid"].(bool)
	return out
}

// updateChartProgress applies a change and saves it back
// (Common updateProgress).
func updateChartProgress(p *game.Player, change func(*chartProgress)) chartProgress {
	next := chartProgressOf(p)
	change(&next)
	p.SetAttribute(chartProgressAttribute, map[string]any{
		"charted":  intsToAny(next.charted),
		"owed":     intsToAny(next.owed),
		"paid":     intsToAny(next.paid),
		"fullOwed": next.fullOwed,
		"fullPaid": next.fullPaid,
	})
	return next
}

// attrIntList reads a persisted number list (JSON
// round-trips numbers as float64; in-memory writes may be
// ints).
func attrIntList(v any) []int {
	var out []int
	switch list := v.(type) {
	case []int:
		return append(out, list...)
	case []any:
		for _, entry := range list {
			out = append(out, attrIntOf(entry))
		}
	case []float64:
		for _, entry := range list {
			out = append(out, int(entry))
		}
	}
	return out
}

func attrIntOf(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case float32:
		return int(n)
	default:
		return 0
	}
}

func intsToAny(in []int) []any {
	out := make([]any, 0, len(in))
	for _, n := range in {
		out = append(out, n)
	}
	return out
}

// chartedSet is the player's charted spot uids as a set
// (Common chartedSet).
func chartedSet(p *game.Player) map[int]bool {
	set := map[int]bool{}
	for _, uid := range chartProgressOf(p).charted {
		set[uid] = true
	}
	return set
}

// isCharted reports whether a spot is charted (Common
// isCharted).
func (s *shared) isCharted(p *game.Player, spot *chartSpot) bool {
	if spot == nil {
		return false
	}
	return chartedSet(p)[spot.uid]
}

func countCharted(charted map[int]bool, list []*chartSpot) int {
	count := 0
	for _, spot := range list {
		if charted[spot.uid] {
			count++
		}
	}
	return count
}

func seaComplete(charted map[int]bool, sea *chartSea) bool {
	if sea == nil || len(sea.spots) == 0 {
		return false
	}
	for _, spot := range sea.spots {
		if !charted[spot.uid] {
			return false
		}
	}
	return true
}

func (s *shared) oceanComplete(charted map[int]bool, ocean *chartSea) bool {
	list := s.oceanSpots(ocean)
	if len(list) == 0 {
		return false
	}
	for _, spot := range list {
		if !charted[spot.uid] {
			return false
		}
	}
	return true
}

// chartWords packs bits into 32-bit words (Common words).
func chartWords(count int, bits []int) []int32 {
	out := make([]int32, count)
	for _, bit := range bits {
		if bit >= 0 && bit < count*32 {
			out[bit>>5] |= 1 << uint(bit&31)
		}
	}
	return out
}

type varpGetter interface{ GetVarp(id int) int }

func getVarp(p *game.Player, id int) int {
	if p == nil {
		return 0
	}
	if w, ok := p.Session.(varpGetter); ok {
		return w.GetVarp(id)
	}
	return 0
}

// sendChartProgress sends the saved charts as the client's
// variables: spots, seas, oceans, owed bonuses, the entry
// count (Common sendProgress).
func (s *shared) sendChartProgress(p *game.Player) {
	if p == nil || !s.chartData() {
		return
	}
	saved := chartProgressOf(p)
	charted := map[int]bool{}
	for _, uid := range saved.charted {
		charted[uid] = true
	}
	// Bits a quest set before this plugin's login hook ran
	// (Current Affairs, Prying Times) are kept.
	for i, word := range chartWords(chartSpotWords, saved.charted) {
		sendVarp(p, varpChartSpots+i, int(word)|getVarp(p, varpChartSpots+i))
	}
	var complete, ever []int
	for _, sea := range s.chartState.seasByRow {
		done := false
		if sea.typ == seaTypeSea || sea.typ == seaTypeGroup {
			done = seaComplete(charted, sea)
		} else {
			done = s.oceanComplete(charted, sea)
		}
		if !done {
			continue
		}
		complete = append(complete, sea.uid)
		if sea.typ == seaTypeOcean || sea.typ == seaTypeMiscellaneous {
			ever = append(ever, sea.uid)
		}
	}
	for i, word := range chartWords(chartSeaWords, complete) {
		sendVarp(p, varpChartSeaComplete+i*2, int(word))
	}
	for i, word := range chartWords(chartSeaWords, ever) {
		sendVarp(p, varpChartSeaEverComplete+i*2, int(word))
	}
	var owedOceans []int
	for _, row := range saved.owed {
		if sea := s.chartState.seasByRow[row]; sea != nil {
			owedOceans = append(owedOceans, sea.oceanID)
		}
	}
	sendVarp(p, varpChartXPOwed, int(chartWords(1, owedOceans)[0]))
	full := len(charted) >= len(s.chartState.spotsByUID)
	sendVarbit(p, varbitChartFullCompletion, boolInt(full))
	sendVarbit(p, varbitChartFullCompletionEvr, boolInt(full))
	sendVarbit(p, varbitChartFullXPOwed, boolInt(saved.fullOwed && !saved.fullPaid))
	sendVarp(p, varpChartTotalEntries, len(charted))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *shared) setSpotBit(p *game.Player, spot *chartSpot) {
	varp := varpChartSpots + (spot.uid >> 5)
	sendVarp(p, varp, getVarp(p, varp)|(1<<uint(spot.uid&31)))
}

func (s *shared) setSeaBit(p *game.Player, sea *chartSea, ever bool) {
	base := varpChartSeaComplete
	if ever {
		base = varpChartSeaEverComplete
	}
	varp := base + (sea.uid>>5)*2
	sendVarp(p, varp, getVarp(p, varp)|(1<<uint(sea.uid&31)))
}

// seaBonusXp is the bonus for fully charting a sea or a
// group, by its XP level (Common seaBonusXp).
func (s *shared) seaBonusXp(sea *chartSea) float64 {
	if sea == nil || !s.ready() {
		return 0
	}
	level := sea.level
	if sea.xpLevel > 0 {
		level = sea.xpLevel
	}
	var levels []int
	for key := range s.tables.Charting.SeaBonusXP {
		if n, err := strconv.Atoi(key); err == nil {
			levels = append(levels, n)
		}
	}
	sort.Ints(levels)
	if len(levels) == 0 {
		return 0
	}
	at := levels[0]
	for _, each := range levels {
		if each <= level {
			at = each
		}
	}
	return s.tables.Charting.SeaBonusXP[strconv.Itoa(at)]
}

// chartXPFor is a spot's XP (Common xpFor).
func (s *shared) chartXPFor(spot *chartSpot) float64 {
	if spot == nil || !s.ready() {
		return 0
	}
	return s.tables.Charting.XP[spot.typ]
}

func chartBlue(text string) string {
	return "<col=0090bc>" + text + "</col>"
}

// chartingCompleteEvent is the charting:complete payload
// (Common complete's emit).
type chartingCompleteEvent struct {
	Player *game.Player
	Spot   string
	UID    int
	Type   string
}

// completeChart charts a spot, as every kind of spot does
// on success (Common complete): its variable, the task,
// the sea's and ocean's counts, then a sea, group, ocean
// or the whole map completed with its messages and the
// sea's bonus XP; the popups, the sound and the spot's
// XP. A spot already charted gives only a current duck's
// repeat XP. lines nil sends the spot's flavour lines
// first; an empty slice sends none. It reports whether
// the spot was newly charted.
func (s *shared) completeChart(p *game.Player, spot *chartSpot, lines []string) bool {
	if p == nil || spot == nil || !s.chartData() {
		return false
	}
	if lines == nil {
		lines = spot.row.Flavour
	}
	xp := s.chartXPFor(spot)
	before := chartedSet(p)
	if before[spot.uid] {
		for _, line := range lines {
			p.SendMessage(line)
		}
		if spot.repeatXP {
			grantSailingXP(p, xp)
		}
		return false
	}
	updateChartProgress(p, func(saved *chartProgress) {
		saved.charted = append(saved.charted, spot.uid)
		sort.Ints(saved.charted)
	})
	charted := chartedSet(p)
	for _, line := range lines {
		p.SendMessage(line)
	}
	s.setSpotBit(p, spot)
	sendVarp(p, varpChartTotalEntries, len(charted))
	p.SendMessage("Charting complete: " + chartBlue(spot.hint))
	sea := spot.sea
	var ocean *chartSea
	if sea != nil {
		ocean = sea.ocean
	}
	if sea != nil {
		p.SendMessage(sea.name + " charting completion: " + chartBlue(strconv.Itoa(countCharted(charted, sea.spots))+"/"+strconv.Itoa(len(sea.spots))))
	}
	if ocean != nil {
		list := s.oceanSpots(ocean)
		p.SendMessage(ocean.name + " charting completion: " + chartBlue(strconv.Itoa(countCharted(charted, list))+"/"+strconv.Itoa(len(list))))
	}
	bonus := 0.0
	var completed []string
	if sea != nil && seaComplete(charted, sea) {
		kind := "a sea"
		if sea.typ == seaTypeGroup {
			kind = "a group"
		}
		p.SendMessage("You have completed charting " + kind + ": " + chartBlue(sea.name))
		if sea.rapids {
			p.SendMessage("Fully charting this sea has unlocked the use of some " + chartBlue("rapids") + " within it.")
		}
		bonus = s.seaBonusXp(sea)
		p.SendMessage("You are awarded an additional " + chartBlue(formatChartNumber(bonus)) + " Sailing XP.")
		s.setSeaBit(p, sea, false)
		completed = append(completed, sea.name)
	}
	if ocean != nil && s.oceanComplete(charted, ocean) {
		// The Miscellaneous groups' "ocean" is called a
		// group in its lines.
		kind, article := "ocean", "an"
		if ocean.typ == seaTypeMiscellaneous {
			kind, article = "group", "a"
		}
		p.SendMessage("You have completed charting " + article + " " + kind + ": " + chartBlue(ocean.name))
		s.setSeaBit(p, ocean, true)
		updateChartProgress(p, func(saved *chartProgress) {
			if !intIn(saved.owed, ocean.row) && !intIn(saved.paid, ocean.row) {
				saved.owed = append(saved.owed, ocean.row)
			}
		})
		sendVarp(p, varpChartXPOwed, getVarp(p, varpChartXPOwed)|(1<<uint(ocean.oceanID)))
		p.SendMessage("For fully charting this " + kind + ", Chartin' Charles McAtless on the Pandemonium will provide you with some training when you next speak to him.")
		s.setSeaBit(p, ocean, false)
		completed = append(completed, ocean.name)
	}
	if countCharted(charted, allChartSpots(s)) == len(s.chartState.spotsByUID) {
		updateChartProgress(p, func(saved *chartProgress) { saved.fullOwed = !saved.fullPaid })
		sendVarbit(p, varbitChartFullCompletion, 1)
		// Live leaves this colour tag open.
		p.SendMessage("<col=0090bc>You have fully charted the entire sea!")
		p.SendMessage("For fully charting the entire sea, Chartin' Charles McAtless on the Pandemonium will provide you with some final training when you next speak to him.")
		sendVarbit(p, varbitChartFullXPOwed, 1)
		sendVarbit(p, varbitChartFullCompletionEvr, 1)
		completed = append(completed, "Entire sea")
	}
	// The spot's popup, then in the same banner, 13 ticks
	// apart, one per sea, group or ocean it completed,
	// each with its jingle. No notification producer
	// exists in Go yet; the emits degrade to nothing.
	if getVarbit(p, varbitChartPopupDisabled) != 1 {
		s.emitEvent("notification:show", map[string]any{"player": p, "title": chartNotificationTitle, "text": spot.hint})
		for _, name := range completed {
			s.emitEvent("notification:show", map[string]any{
				"player": p, "title": chartNotificationTitle, "text": name + " fully charted!",
				"follow": true, "jingle": fullyChartedJingle,
			})
		}
	}
	playSound(p, soundCharted, 0)
	grantSailingXP(p, xp+bonus)
	s.emitEvent("charting:complete", &chartingCompleteEvent{Player: p, Spot: spot.key, UID: spot.uid, Type: spot.typ})
	return true
}

func allChartSpots(s *shared) []*chartSpot {
	out := make([]*chartSpot, 0, len(s.chartState.spotsByUID))
	for _, spot := range s.chartState.spotsByUID {
		out = append(out, spot)
	}
	return out
}

func intIn(list []int, want int) bool {
	for _, n := range list {
		if n == want {
			return true
		}
	}
	return false
}

// formatChartNumber formats a whole XP amount with
// thousands separators (toLocaleString("en-US")).
func formatChartNumber(xp float64) string {
	n := int64(xp)
	digits := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(digits, "-")
	if neg {
		digits = digits[1:]
	}
	var parts []string
	for len(digits) > 3 {
		parts = append([]string{digits[len(digits)-3:]}, parts...)
		digits = digits[:len(digits)-3]
	}
	parts = append([]string{digits}, parts...)
	out := strings.Join(parts, ",")
	if neg {
		out = "-" + out
	}
	return out
}

// markChart marks a task charted without its messages or
// XP: one charted before these charts were kept (a
// quest's own flag), sent to the client as it is (Common
// mark).
func (s *shared) markChart(p *game.Player, spot *chartSpot) {
	if p == nil || spot == nil || s.isCharted(p, spot) {
		return
	}
	updateChartProgress(p, func(saved *chartProgress) {
		saved.charted = append(saved.charted, spot.uid)
		sort.Ints(saved.charted)
	})
	s.setSpotBit(p, spot)
	sendVarp(p, varpChartTotalEntries, len(chartedSet(p)))
}

// ---------------------------------------------------------------------------
// Shared action helpers (Common inspect / leaveHelm / afterHelm)
// ---------------------------------------------------------------------------

// chartInspect is a charting tool's Inspect: its object
// box (Common inspect).
func chartInspect(p *game.Player, itemID int, text string) {
	if p == nil {
		return
	}
	chain := game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, itemID, text))
	p.GetDialogueManager().StartDialogues(chain)
}

// leaveHelmEvent is the sailing:leave-helm query payload:
// the helm slice answers Left (Common leaveHelm).
type leaveHelmEvent struct {
	Player *game.Player
	Left   bool
}

// leaveHelm releases the helm for a charting action,
// reporting whether the player was at it (Common
// leaveHelm).
func (s *shared) leaveHelm(p *game.Player) bool {
	event := &leaveHelmEvent{Player: p}
	s.emitEvent("sailing:leave-helm", event)
	return event.Left
}

// afterHelm runs action now, or on the next tick when the
// player just let go of the helm (Common afterHelm; live
// then answers a tick later). TS keys the task to the
// player so a click in between cancels it; Go's task
// manager has no click-cancel for content tasks, so the
// tick-later action runs unless the player left.
func (s *shared) afterHelm(p *game.Player, action func()) {
	if !s.leaveHelm(p) {
		action()
		return
	}
	s.chartLater(1, func() {
		if p.IsRegistered() {
			action()
		}
	})
}

// chartLater runs action once, ticks ticks from now.
func (s *shared) chartLater(ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil {
		return
	}
	tm.Schedule(game.NewTask(ticks, func(cycle int64) bool {
		action()
		return true
	}))
}

// chartQuestRequest is the quest:is-complete query: an
// unanswered query (quest unported) fails closed. The
// shared shape (internal/game/quests.go).
type chartQuestRequest = game.QuestStateRequest

func (s *shared) questComplete(p *game.Player, key string) bool {
	request := &chartQuestRequest{Player: p, Key: key}
	s.emitEvent("quest:is-complete", request)
	return request.Complete
}

// chartVarbitID resolves a varbit id by gameval name,
// cached; -1 when the cache has none.
func (s *shared) chartVarbitID(name string) int {
	st := s.ensureChart()
	if id, ok := st.varbitIDs[name]; ok {
		return id
	}
	id := -1
	if s.ready() && s.tables.defs != nil {
		if resolved, ok, err := s.tables.defs.GetVarbitId(name); err == nil && ok {
			id = resolved
		}
	}
	st.varbitIDs[name] = id
	return id
}

// chartNpcID resolves an NPC id by gameval name; -1 when
// unresolved.
func (s *shared) chartNpcID(name string) int {
	if s.ready() && s.tables.defs != nil {
		if id, ok, err := s.tables.defs.GetNpcId(name); err == nil && ok {
			return id
		}
	}
	return -1
}

// chartObjID resolves an item id by gameval name; -1 when
// unresolved.
func (s *shared) chartObjID(name string) int {
	if s.ready() && s.tables.defs != nil {
		if id, ok, err := s.tables.defs.GetObjId(name); err == nil && ok {
			return id
		}
	}
	return -1
}

// chartSeqID resolves an animation id by gameval name; -1
// when unresolved.
func (s *shared) chartSeqID(name string) int {
	if s.ready() && s.tables.defs != nil {
		if id, ok, err := s.tables.defs.GetSeqId(name); err == nil && ok {
			return id
		}
	}
	return -1
}

// chartLocID resolves a loc id by gameval name; -1 when
// unresolved.
func (s *shared) chartLocID(name string) int {
	if s.ready() && s.tables.defs != nil {
		if id, ok, err := s.tables.defs.GetLocId(name); err == nil && ok {
			return id
		}
	}
	return -1
}

// boatRootLocation is the tile under the player: the
// boat's root tile aboard, else the player's own
// (BoatManager.rootLocation / getLocation).
func (s *shared) boatRootLocation(p *game.Player) game.Location {
	if manager := s.boatManager(); manager != nil && manager.GetBoatAboard(&p.Mobile) != nil {
		return manager.RootLocation(&p.Mobile)
	}
	return p.Location()
}

// chebyshev is the square distance between two tiles.
func chebyshev(ax, ay, bx, by int) int {
	return max(abs(ax-bx), abs(ay-by))
}

// sendHintArrow sends a hint-arrow packet (PacketSender
// sendEntityHint / clearHintArrow; the Go session has no
// hint sender yet, so the frame is built from the
// protocol's opcode table: type, a, b, c, d).
func sendHintArrow(p *game.Player, typ, a, b, c, d int) {
	if p == nil {
		return
	}
	payload := []byte{
		byte(typ & 0xff),
		byte((a >> 8) & 0xff), byte(a & 0xff),
		byte((b >> 8) & 0xff), byte(b & 0xff),
		byte(c & 0xff), byte(d & 0xff),
	}
	frame, err := protocol.EncodePacket(byte(protocol.ServerHintArrow), payload)
	if err != nil {
		return
	}
	if w, ok := p.Session.(packetSender); ok {
		w.SendPacket(frame)
	}
}

type areaSoundSender interface {
	SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int)
}

// sendChartAreaSound plays a positioned sound for the
// player (PacketSender.sendAreaSound).
func sendChartAreaSound(p *game.Player, soundID int, at game.Location, loops, delay, radius int) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(areaSoundSender); ok {
		w.SendAreaSound(soundID, at.X, at.Y, at.Z, loops, delay, radius, 0)
	}
}

// ---------------------------------------------------------------------------
// Progress unit (Progress.Charting.js)
// ---------------------------------------------------------------------------

func (s *shared) chartLogin(event *plugins.PlayerLoginEvent) {
	s.sendChartProgress(event.Player)
}

// chartingSpotEvent is the charting:mark / charting:chart
// payload: { player, spot }.
type chartingSpotEvent struct {
	Player *game.Player
	Spot   string
}

func chartingSpotFrom(payload any) (*game.Player, string, bool) {
	switch event := payload.(type) {
	case *chartingSpotEvent:
		if event != nil {
			return event.Player, event.Spot, true
		}
	case chartingSpotEvent:
		return event.Player, event.Spot, true
	case map[string]any:
		player, _ := event["player"].(*game.Player)
		spot, _ := event["spot"].(string)
		return player, spot, player != nil
	}
	return nil, "", false
}

// chartMarkEvent is charting:mark: a task charted
// elsewhere (a quest's own flag), silently.
func (s *shared) chartMarkEvent(payload any) {
	player, key, ok := chartingSpotFrom(payload)
	if !ok {
		return
	}
	if spot := s.spotByKey(key); spot != nil {
		s.markChart(player, spot)
	}
}

// chartChartEvent is charting:chart: a task charted by
// another plugin's own action (a quest's), with the usual
// messages.
func (s *shared) chartChartEvent(payload any) {
	player, key, ok := chartingSpotFrom(payload)
	if !ok {
		return
	}
	if spot := s.spotByKey(key); spot != nil {
		s.completeChart(player, spot, []string{})
	}
}
