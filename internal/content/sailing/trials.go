// The Barracuda Trials (barracudatrials/): the Tempor
// Tantrum, the Jubbly Jive and the Gwenith Glide — timed
// sailing courses with ranks, rewards and scoreboards.
//
// This file is Common.BarracudaTrials.js: the trials' data,
// their ranks from the cache, the variables the client draws
// them from, each player's saved progress, the runs in
// progress and the cache map's locs in each trial's area.
// Ranks (cache DB table 143, column 22): per rank, unranked
// to Marlin, the time limit in ticks (0 when unranked), the
// objectives (rum, jubblies or crystals), the lost supplies,
// the first completion's bonus XP and the trial's XP, both
// in tenths. Columns 23-25: the rank rewards.
//
// The transcribed TrialsDoc (tables.go) drops some upstream
// fields (assistant, toads, pillars, clans, portals,
// resonance crystals, quest, effectsPrompt, the crystal-
// flecked requirement, intro varbits and the intro events'
// hint/varbit/portal parts); those values are transcribed in
// trial_courses.go with citations, since tables.go is shared
// slice-A territory.
package sailing

import (
	"fmt"
	"strings"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// trialState is the slice state: runs in progress, the
// trials' ships, hazards, course state and scoreboards.
type trialState struct {
	// runs is the players in a trial: player -> run
	// (Common.BarracudaTrials.js runs).
	runs map[*game.Player]*trialRun
	// locCache is the cache map's locs per trial and id set
	// (Common mapLocs cache).
	locCache map[string][]trialMapLoc
	// ranksCache is each trial's cache ranks, read once
	// (Common ranksOf memoises on the trial).
	ranksCache map[string][]trialRank
	// varbitCache/varpCache memoise name resolution
	// (Common varbitIds).
	varbitCache map[string]int
	varpCache   map[string]int
	// ships is the spawned trial ships by data id
	// (Ships.BarracudaTrials.js spawned).
	ships map[string]*trialShipRecord
	// selectionOpen is who has the rank selection open, for
	// which trial (Selection.BarracudaTrials.js open).
	selectionOpen map[*game.Player]*TrialRow
	// clearingCrew is the players clearing their crew before
	// a trial (Master.BarracudaTrials.js clearingCrew).
	clearingCrew map[*game.Player]*TrialRow
	// tours is the players about to see an intro or in one
	// (Cutscene.BarracudaTrials.js tours).
	tours map[*game.Player]*trialTour
	// clouds is the Storm Tempor's lightning clouds
	// (StormClouds.BarracudaTrials.js clouds).
	clouds []*trialCloud
	// cloudSlowed is the boats slowed by a strike: boat ->
	// ticks left (StormClouds slowed).
	cloudSlowed map[*game.Boat]int
	// hazardStates is the per-boat rapids/pools state
	// (Hazards.BarracudaTrials.js states).
	hazardStates map[*game.Boat]*trialHazardState
	// gwenithBoats is the per-boat portal/mote state on the
	// Gwenith course (Gwenith.BarracudaTrials.js boats).
	gwenithBoats map[*game.Boat]*gwenithBoatState
	// portalIndex is every Gwenith portal on the map with
	// what it does, built once (Gwenith portals()).
	portalIndex      []gwenithPortal
	portalIndexBuilt bool
	// crystals is the resonance crystals
	// (Resonance.BarracudaTrials.js crystals).
	crystals []*resonanceCrystal
	// fields is the fields of spikes now up (Resonance
	// fields).
	fields []resonanceField
	// helms is the crystallised helms by boat (Resonance
	// helms).
	helms map[*game.Boat]*crystallisedHelm
	// clearedHelms is the boats whose helm was just cleared:
	// boat -> clock (Resonance cleared).
	clearedHelms map[*game.Boat]int
	// scoreFile is the scoreboard records file
	// (Scoreboard.BarracudaTrials.js FILE); scoreSaved its
	// loaded records.
	scoreFile  string
	scoreSaved map[string]*trialScoreRecord
	// afterTickInstalled marks the BoatManager after-tick
	// hooks as installed (Run/Hazards/Gwenith attach).
	afterTickInstalled bool
}

// trialRankKeys is RANK_KEYS (Common.BarracudaTrials.js).
var trialRankKeys = []string{"unranked", "swordfish", "shark", "marlin"}

// trialProgressAttribute is PROGRESS_ATTRIBUTE
// (Common.BarracudaTrials.js).
const trialProgressAttribute = "barracuda-trials:progress"

// trialTickMS is TICK_MS: the client's timer counts 0.6
// seconds a tick from these (Common.BarracudaTrials.js).
const trialTickMS = 600

// trialColumnRanks/trialColumnRewards are COLUMN_RANKS and
// COLUMN_REWARDS (Common.BarracudaTrials.js).
const trialColumnRanks = 22

var trialColumnRewards = []int{23, 24, 25}

// trialRank is one of a trial's ranks (Common ranksOf):
// the time limit in ticks, the objectives, the lost
// supplies, the first completion's bonus XP and the trial's
// XP (whole; the cache keeps tenths), and the reward item.
type trialRank struct {
	rank       int
	name       string
	key        string
	limitTicks int
	objectives int
	supplies   int
	bonusXP    float64
	xp         float64
	reward     int
}

// trialProgress is a player's saved trial progress
// (Common trialProgress).
type trialProgress struct {
	intro    bool
	count    int
	firsts   [3]bool
	pbs      [3]int
	previous int
	extra    map[string]any
}

// trialMapLoc is one of the cache map's locs in a trial's
// area (Common mapLocs).
type trialMapLoc struct {
	id    int
	x     int
	y     int
	sizeX int
	sizeY int
	typ   int
	face  int
}

// registerTrials wires the slice in the entry's unit order
// (BarracudaTrials.Sailing.js: Ships, Selection, Run,
// Supplies, Master, Cutscene, Hazards, StormClouds, Tempor,
// Jubbly, Gwenith, Resonance, Scoreboard, Dev).
func (s *shared) registerTrials() {
	s.trialState = &trialState{
		runs:          map[*game.Player]*trialRun{},
		locCache:      map[string][]trialMapLoc{},
		ranksCache:    map[string][]trialRank{},
		varbitCache:   map[string]int{},
		varpCache:     map[string]int{},
		ships:         map[string]*trialShipRecord{},
		selectionOpen: map[*game.Player]*TrialRow{},
		clearingCrew:  map[*game.Player]*TrialRow{},
		tours:         map[*game.Player]*trialTour{},
		cloudSlowed:   map[*game.Boat]int{},
		hazardStates:  map[*game.Boat]*trialHazardState{},
		gwenithBoats:  map[*game.Boat]*gwenithBoatState{},
		helms:         map[*game.Boat]*crystallisedHelm{},
		clearedHelms:  map[*game.Boat]int{},
		scoreFile:     trialScoreboardFile,
	}
	s.api.PersistAttribute(trialProgressAttribute, map[string]any{})
	// Ships: the masters' and supply boats (Ships attach).
	s.api.OnServerStartup(s.trialStartup)
	// Selection: the rank selection (932).
	s.api.OnInterfaceActionClick(s.trialSelectionClick)
	s.api.OnCustomEvent(game.InterfaceClosedEventName, s.trialSelectionClosed)
	s.api.OnPlayerLogout(s.trialSelectionForget)
	// Run: the runs themselves (Run attach).
	s.api.OnPlayerLogin(s.trialOnLogin)
	s.api.OnPlayerLogout(s.trialRunOnLogout)
	s.api.OnCustomEvent("sailing:left", s.trialRunOnLeft)
	s.api.OnInterfaceActionClick(s.trialHudClick)
	// Master: the trial masters (Master attach).
	s.api.OnNpcDialogueVariant(s.trialSelectVariant)
	s.api.OnNpcDialogueCondition(s.trialAnswerCondition)
	s.api.OnCustomEvent("npc-dialogue:action", s.trialDialogueAction)
	// The masters by name (Master attach loops the trials;
	// the names are barracuda-trials.json's master names,
	// registered literally so the hooks exist even if the
	// tables install after Register).
	for _, masterName := range []string{"Rum-dashed Ralph", "Gurtob", "Gwyna"} {
		s.api.OnNpcInteraction(masterName, map[string]plugins.NpcInteractionHandler{
			"Start-trial":         s.trialStartTrial,
			"Start-previous-rank": s.trialStartPrevious,
		})
	}
	s.api.OnNpcInteraction("Gwyna", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.trialGwynaTalk,
	})
	s.api.OnCustomEvent("barracuda-trials:rank-chosen", s.trialRankChosen)
	s.api.OnCustomEvent(game.InterfaceClosedEventName, s.trialCrewCleared)
	s.api.OnPlayerLogout(s.trialMasterForget)
	// Cutscene: the intros (Cutscene attach).
	s.api.OnCustomEvent("barracuda-trials:intro", s.trialOnIntro)
	s.api.OnCustomEvent("npc-dialogue:line", s.trialIntroLine)
	s.api.OnPlayerLogout(s.trialIntroForget)
	// Tempor, Jubbly, Resonance: their loc clicks.
	s.api.OnObjectInteraction(s.trialTemporLoc)
	s.api.OnObjectInteraction(s.trialJubblyLoc)
	s.api.OnObjectInteraction(s.trialResonanceLoc)
	s.api.SetDeckReach(trialPillarLocIDs(), trialThrowReach)
	// Scoreboard: the trials' scoreboards (Scoreboard attach).
	s.api.OnObjectInteraction(s.trialScoreboardView)
	s.api.SetUsableFromDeck("Scoreboard")
	s.api.OnCustomEvent("barracuda-trials:completed", s.trialScoreboardRecord)
	// Dev: ::bt (Dev attach).
	s.api.RegisterCommand("bt", s.trialDevCommand, game.RightsDeveloper, "Barracuda Trials: "+trialDevUsage)
}

// trialStartup is the trials' server-startup work: the
// after-tick hooks (Run/Hazards/Gwenith attach in TS, where
// the BoatManager exists at register time), the ships, the
// storm clouds and the resonance waves.
func (s *shared) trialStartup(event *plugins.ServerLifecycleEvent) {
	if manager := s.boatManager(); manager != nil && !s.trialState.afterTickInstalled {
		s.trialState.afterTickInstalled = true
		manager.OnAfterTick(s.trialTickRuns)
		manager.OnAfterTick(s.trialTickHazards)
		manager.OnAfterTick(s.trialGwenithTickCourse)
	}
	s.trialSpawnAllShips()
	s.trialStartClouds()
	s.trialStartResonanceWaves()
}

// trialRows returns the transcribed trial rows, or nil while
// the tables are uninstalled.
func (s *shared) trialRows() []TrialRow {
	if !s.ready() {
		return nil
	}
	return s.tables.Trials.Trials
}

// trialByKey returns a trial by its key (Common trialByKey).
func (s *shared) trialByKey(key string) *TrialRow {
	for i := range s.trialRows() {
		if s.trialRows()[i].Key == key {
			return &s.trialRows()[i]
		}
	}
	return nil
}

// trialByMaster returns the trial whose master (or a
// master's multinpc form) is npcID (Common trialByMaster).
func (s *shared) trialByMaster(npcID int) *TrialRow {
	for i := range s.trialRows() {
		trial := &s.trialRows()[i]
		if trial.Master.NPC == npcID {
			return trial
		}
		for _, form := range trialMasterForms(trial) {
			if form == npcID {
				return trial
			}
		}
	}
	return nil
}

// trialMasterForms is a master's multinpc forms: before the
// intro (1 op), ready (3 ops), during a run (no ops)
// (Common masterForms).
func trialMasterForms(trial *TrialRow) []int {
	parent := trial.Master.NPC
	return []int{parent + 1, parent + 2, parent + 3}
}

// trialVarbit resolves a varbit by name through the cache,
// or -1 while unresolved (Common varbit throws; the Go
// degradation is a skipped send).
func (s *shared) trialVarbit(name string) int {
	if id, ok := s.trialState.varbitCache[name]; ok {
		return id
	}
	id := -1
	if s.ready() && s.tables.defs != nil {
		if resolved, found, err := s.tables.defs.GetVarbitId(name); err == nil && found {
			id = resolved
		}
	}
	if id >= 0 {
		s.trialState.varbitCache[name] = id
	}
	return id
}

// trialVarp resolves a varp by name (Common varp).
func (s *shared) trialVarp(name string) int {
	if id, ok := s.trialState.varpCache[name]; ok {
		return id
	}
	id := -1
	if s.ready() && s.tables.defs != nil {
		if resolved, found, err := s.tables.defs.GetVarpId(name); err == nil && found {
			id = resolved
		}
	}
	if id >= 0 {
		s.trialState.varpCache[name] = id
	}
	return id
}

// sendTrialVarbit sends a named varbit, skipping unresolved
// names.
func (s *shared) sendTrialVarbit(p *game.Player, name string, value int) {
	if id := s.trialVarbit(name); id >= 0 {
		sendVarbit(p, id, value)
	}
}

// getTrialVarbit reads a named varbit (0 while unresolved).
func (s *shared) getTrialVarbit(p *game.Player, name string) int {
	if id := s.trialVarbit(name); id >= 0 {
		return getVarbit(p, id)
	}
	return 0
}

// sendTrialVarp sends a named varp (sendConfig).
func (s *shared) sendTrialVarp(p *game.Player, name string, value int) {
	if id := s.trialVarp(name); id >= 0 {
		sendVarp(p, id, value)
	}
}

// trialVarbitName is a trial's own variable, e.g.
// sailing_bt_tempor_tantrum_master_state (Common
// trialVarbit).
func trialVarbitName(trial *TrialRow, suffix string) string {
	return "sailing_bt_" + trial.Key + "_" + suffix
}

// sendTrialOwnVarbit sends one of a trial's own varbits.
func (s *shared) sendTrialOwnVarbit(p *game.Player, trial *TrialRow, suffix string, value int) {
	s.sendTrialVarbit(p, trialVarbitName(trial, suffix), value)
}

// trialNum reads a cache/attribute number as int (JSON
// round-trips numbers as float64; in-memory writes may be
// int/int64).
func trialNum(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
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

// trialBool reads a persisted boolean.
func trialBool(v any) bool {
	b, _ := v.(bool)
	return b
}

// trialRanksOf is a trial's ranks, unranked first, from its
// cache DB row (Common ranksOf).
func (s *shared) trialRanksOf(trial *TrialRow) []trialRank {
	if ranks, ok := s.trialState.ranksCache[trial.Key]; ok {
		return ranks
	}
	names := []string{"Unranked", "Swordfish", "Shark", "Marlin"}
	if s.ready() && len(s.tables.Trials.Ranks) == 4 {
		names = s.tables.Trials.Ranks
	}
	var flat []int
	var row = s.tables.dbRow(trial.DBRow)
	if row != nil {
		for _, value := range row.Column(trialColumnRanks) {
			flat = append(flat, trialNum(value))
		}
	}
	ranks := make([]trialRank, 4)
	for rank := 0; rank < 4; rank++ {
		at := func(k int) int {
			if rank*5+k < len(flat) {
				return flat[rank*5+k]
			}
			return 0
		}
		reward := -1
		if rank > 0 && row != nil {
			column := row.Column(trialColumnRewards[rank-1])
			if len(column) > 0 {
				reward = trialNum(column[0])
			}
		}
		ranks[rank] = trialRank{
			rank:       rank,
			name:       names[rank],
			key:        trialRankKeys[rank],
			limitTicks: at(0),
			objectives: at(1),
			supplies:   at(2),
			bonusXP:    float64(at(3)) / 10,
			xp:         float64(at(4)) / 10,
			reward:     reward,
		}
	}
	s.trialState.ranksCache[trial.Key] = ranks
	return ranks
}

// trialProgressOf reads a player's saved trial progress
// (Common progress + trialProgress).
func (s *shared) trialProgressOf(p *game.Player, trial *TrialRow) trialProgress {
	progress := trialProgress{}
	if p == nil {
		return progress
	}
	all, _ := p.GetAttribute(trialProgressAttribute).(map[string]any)
	saved, _ := all[trial.Key].(map[string]any)
	if saved == nil {
		return progress
	}
	progress.intro = trialBool(saved["intro"])
	progress.count = trialNum(saved["count"])
	progress.previous = trialNum(saved["previous"])
	if firsts, ok := saved["firsts"].([]any); ok {
		for i := 0; i < 3 && i < len(firsts); i++ {
			progress.firsts[i] = trialBool(firsts[i])
		}
	}
	if pbs, ok := saved["pbs"].([]any); ok {
		for i := 0; i < 3 && i < len(pbs); i++ {
			progress.pbs[i] = trialNum(pbs[i])
		}
	}
	if extra, ok := saved["extra"].(map[string]any); ok && len(extra) > 0 {
		progress.extra = extra
	}
	return progress
}

// trialUpdateProgress applies a change to a player's saved
// trial progress and stores it (Common updateProgress).
func (s *shared) trialUpdateProgress(p *game.Player, trial *TrialRow, change func(*trialProgress)) trialProgress {
	next := s.trialProgressOf(p, trial)
	change(&next)
	if p == nil {
		return next
	}
	all, _ := p.GetAttribute(trialProgressAttribute).(map[string]any)
	if all == nil {
		all = map[string]any{}
	}
	saved := map[string]any{
		"intro":    next.intro,
		"count":    next.count,
		"firsts":   []any{next.firsts[0], next.firsts[1], next.firsts[2]},
		"pbs":      []any{next.pbs[0], next.pbs[1], next.pbs[2]},
		"previous": next.previous,
	}
	if len(next.extra) > 0 {
		saved["extra"] = next.extra
	}
	all[trial.Key] = saved
	p.SetAttribute(trialProgressAttribute, all)
	return next
}

// trialRankBeaten reports whether the player has beaten a
// rank (1 Swordfish to 3 Marlin); unranked is always open
// (Common rankBeaten).
func (s *shared) trialRankBeaten(p *game.Player, trial *TrialRow, rank int) bool {
	return rank <= 0 || s.trialProgressOf(p, trial).firsts[rank-1]
}

// trialMasterState is a master's form state: 2 during a
// run, 1 after the intro, 0 before (Common masterState).
func (s *shared) trialMasterState(p *game.Player, trial *TrialRow) int {
	if run := s.trialState.runs[p]; run != nil && run.trial == trial {
		return 2
	}
	if s.trialProgressOf(p, trial).intro {
		return 1
	}
	return 0
}

// trialColourfulFadeSetting is All Settings' "Disable
// colourful fade effects" row (Common
// COLOURFUL_FADE_SETTING).
const trialColourfulFadeSetting = 460

// trialMigrateEffectsOff moves a trial's own saved
// "effects off" flag into that setting once (Common
// migrateEffectsOff).
func (s *shared) trialMigrateEffectsOff(p *game.Player) {
	var legacy []*TrialRow
	for i := range s.trialRows() {
		trial := &s.trialRows()[i]
		if trialBool(s.trialProgressOf(p, trial).extra["effectsOff"]) {
			legacy = append(legacy, trial)
		}
	}
	if len(legacy) == 0 {
		return
	}
	for _, trial := range legacy {
		s.trialUpdateProgress(p, trial, func(saved *trialProgress) {
			extra := map[string]any{}
			for key, value := range saved.extra {
				if key != "effectsOff" {
					extra[key] = value
				}
			}
			saved.extra = extra
		})
	}
	s.emitEvent("settings:set", map[string]any{"player": p, "settingId": trialColourfulFadeSetting, "value": 1})
}

// trialSendProgress sends the saved progress as the
// client's variables: masters' forms, ranks reached, bests,
// counts (Common sendProgress).
func (s *shared) trialSendProgress(p *game.Player) {
	intro := false
	for i := range s.trialRows() {
		trial := &s.trialRows()[i]
		saved := s.trialProgressOf(p, trial)
		intro = intro || saved.intro
		s.sendTrialOwnVarbit(p, trial, "master_state", s.trialMasterState(p, trial))
		s.sendTrialOwnVarbit(p, trial, "previous_attempt", saved.previous)
		for i, key := range trialRankKeys[1:] {
			first := 0
			if saved.firsts[i] {
				first = 1
			}
			s.sendTrialOwnVarbit(p, trial, key+"_first", first)
			s.sendTrialOwnVarbit(p, trial, "pb_"+key, saved.pbs[i])
		}
		s.sendTrialVarp(p, "sailing_bt_trial_"+trial.Key+"_completed", saved.count)
	}
	introValue := 0
	if intro {
		introValue = 1
	}
	s.sendTrialVarbit(p, "sailing_bt_barracuda_intro", introValue)
	s.trialMigrateEffectsOff(p)
	if tempor := s.trialByKey("tempor_tantrum"); tempor != nil && trialBool(s.trialProgressOf(p, tempor).extra["whirlpool"]) {
		s.sendTrialVarbit(p, "sailing_bt_tempor_tantrum_collected_whirlpool_surprise", 1)
	}
	// Live sends the trial data -1 at login (rsprox 3579).
	s.sendTrialVarp(p, "sailing_bt_trial_data_if", -1)
}

// trialClock is the server tick: the base of the trial
// timer's varps and of the HUD's clock (Common clock).
func (s *shared) trialClock() int {
	return int(s.cycle())
}

// trialFormatTicks renders ticks as the completion message
// and the scoreboard show them: "4:28.80" (Common
// formatTicks).
func trialFormatTicks(ticks int) string {
	hundredths := (ticks*trialTickMS + 5) / 10
	minutes := hundredths / 6000
	seconds := (hundredths % 6000) / 100
	fraction := hundredths % 100
	return fmt.Sprintf("%d:%02d.%02d", minutes, seconds, fraction)
}

// trialNumberWords spells small counts out, as the trials'
// messages have them (Common NUMBER_WORDS).
var trialNumberWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}

// trialNumberWord is Common numberWord.
func trialNumberWord(count int) string {
	if count >= 0 && count < len(trialNumberWords) {
		return trialNumberWords[count]
	}
	return fmt.Sprintf("%d", count)
}

// trialBlue wraps text in the trials' blue (Common blue).
func trialBlue(text string) string {
	return "<col=0090bc>" + text + "</col>"
}

// trialMapLocs is the cache map's locs in a trial's area
// with ids in ids: the lost supplies, rapids, fetid pools,
// portals, motes. Read once per trial and id set (Common
// mapLocs).
func (s *shared) trialMapLocs(trial *TrialRow, name string, ids map[int]bool) []trialMapLoc {
	key := trial.Key + ":" + name
	if found, ok := s.trialState.locCache[key]; ok {
		return found
	}
	var found []trialMapLoc
	bounds := trial.Bounds
	for regionX := bounds.MinX >> 6; regionX <= bounds.MaxX>>6; regionX++ {
		for regionY := bounds.MinY >> 6; regionY <= bounds.MaxY>>6; regionY++ {
			region := game.ReadTemplateRegion((regionX << 8) | regionY)
			if region == nil {
				continue
			}
			for _, chunk := range region.Chunks {
				for _, loc := range chunk {
					if loc.Plane != 0 || !ids[loc.ID] {
						continue
					}
					x := (regionX << 6) + loc.LocalX
					y := (regionY << 6) + loc.LocalY
					if x < bounds.MinX || x > bounds.MaxX || y < bounds.MinY || y > bounds.MaxY {
						continue
					}
					sizeX, sizeY := 1, 1
					if s.ready() && s.tables.defs != nil {
						if definition := s.tables.defs.GetObject(loc.ID); definition != nil {
							if loc.Face&1 == 1 {
								sizeX, sizeY = definition.SizeY, definition.SizeX
							} else {
								sizeX, sizeY = definition.SizeX, definition.SizeY
							}
						}
					}
					found = append(found, trialMapLoc{id: loc.ID, x: x, y: y, sizeX: sizeX, sizeY: sizeY, typ: loc.Type, face: loc.Face})
				}
			}
		}
	}
	s.trialState.locCache[key] = found
	return found
}

// trialOnLoc reports whether a tile lies on a loc's
// footprint (Common onLoc).
func trialOnLoc(loc trialMapLoc, x, y int) bool {
	return x >= loc.x && x < loc.x+loc.sizeX && y >= loc.y && y < loc.y+loc.sizeY
}

// trialCrateTiles is the trial's lost supplies: objective
// k's crate is the k-th collectable loc, wherever the map
// has it (Common crateTiles). A nil entry is a crate the
// map does not hold.
func (s *shared) trialCrateTiles(trial *TrialRow) [][2]int {
	first, count := trial.Collectables.First, trial.Collectables.Count
	ids := map[int]bool{}
	for k := 0; k < count; k++ {
		ids[first+k] = true
	}
	tiles := make([][2]int, count)
	present := make([]bool, count)
	for _, loc := range s.trialMapLocs(trial, "collectables", ids) {
		tiles[loc.id-first] = [2]int{loc.x, loc.y}
		present[loc.id-first] = true
	}
	for k := range tiles {
		if !present[k] {
			tiles[k] = [2]int{-1, -1}
		}
	}
	return tiles
}

// trialClearSpeed takes whatever the courses put on the
// boat's speed off it (Common clearSpeed).
func trialClearSpeed(boat *game.Boat) {
	if boat == nil {
		return
	}
	clear(boat.SpeedBonuses)
	clear(boat.BurstBonuses)
	clear(boat.SpeedLimits)
}

// trialInBounds reports whether a tile is in a trial's
// bounds (Common inBounds).
func trialInBounds(trial *TrialRow, x, y int) bool {
	bounds := trial.Bounds
	return x >= bounds.MinX && x <= bounds.MaxX && y >= bounds.MinY && y <= bounds.MaxY
}

// trialOwnBoat is the player's own boat instance aboard
// (Sailing.instanceAboard).
func (s *shared) trialOwnBoat(p *game.Player) *game.Boat {
	core := s.sailingCore()
	if core == nil || p == nil {
		return nil
	}
	return core.InstanceAboard(p)
}

// trialActiveBoat is the player's active owned boat
// (Sailing.activeBoat).
func (s *shared) trialActiveBoat(p *game.Player) *game.OwnedBoat {
	core := s.sailingCore()
	if core == nil || p == nil {
		return nil
	}
	return core.ActiveBoat(p)
}

// trialPlayerByIndex finds an online player by index
// (World.getPlayers().get).
func (s *shared) trialPlayerByIndex(index int) *game.Player {
	for _, p := range s.players() {
		if p.GetIndex() == index {
			return p
		}
	}
	return nil
}

// trialQuestDone answers a quest gate through
// "quest:is-complete", failing closed (Master questDone).
// The request shape is the fletching/cooking precedent
// (a struct the answerer mutates); no quest system exists
// in Go, so it stays false.
type trialQuestRequest struct {
	Player   *game.Player
	Key      string
	Started  bool
	Complete bool
}

func (s *shared) trialQuestDone(p *game.Player, key string) bool {
	request := &trialQuestRequest{Player: p, Key: key}
	s.emitEvent("quest:is-complete", request)
	return request.Complete
}

// trialItemName is an item's cache name, or "" (Common
// CacheDefinitions.getItem(id)?.name).
func (s *shared) trialItemName(itemID int) string {
	if s.ready() && s.tables.defs != nil {
		if item := s.tables.defs.GetItem(itemID); item != nil {
			return item.Name
		}
	}
	return ""
}

// trialGroupCount formats a count with thousands separators
// (en-GB grouping, as the trials' messages and scoreboard
// have them).
func trialGroupCount(value int) string {
	text := fmt.Sprintf("%d", value)
	negative := strings.HasPrefix(text, "-")
	if negative {
		text = text[1:]
	}
	var grouped []byte
	for i := 0; i < len(text); i++ {
		if i > 0 && (len(text)-i)%3 == 0 {
			grouped = append(grouped, ',')
		}
		grouped = append(grouped, text[i])
	}
	if negative {
		return "-" + string(grouped)
	}
	return string(grouped)
}

// trialGroupFloat formats an XP amount as en-GB grouping
// does (bonusXp.toLocaleString("en-GB")).
func trialGroupFloat(value float64) string {
	if value == float64(int(value)) {
		return trialGroupCount(int(value))
	}
	text := fmt.Sprintf("%v", value)
	whole, fraction, _ := strings.Cut(text, ".")
	if n, err := fmt.Sscanf(whole, "%d", new(int)); err == nil && n == 1 {
		var wholeInt int
		fmt.Sscanf(whole, "%d", &wholeInt)
		return trialGroupCount(wholeInt) + "." + fraction
	}
	return text
}
