// The three trials' own mechanics: Tempor.BarracudaTrials.js
// (the rum), Jubbly.BarracudaTrials.js (the jubblies),
// Gwenith.BarracudaTrials.js (the crystals and portals) and
// Resonance.BarracudaTrials.js (the resonance crystals and
// the crystallised helm).
//
// The values the shared TrialsDoc drops are transcribed
// here from barracuda-trials.json with line citations: the
// Jubbly Jive's assistant, toads and pillars (:32, :42-43),
// the Gwenith Glide's portal colours, effects prompt,
// crystal-flecked requirement, quest, clans, portal pairs,
// return portals and resonance crystals (:56, :58, :62-63,
// :72-75), and the intros' varbits and event extras
// (:6, :26, :57).
package sailing

import (
	"math"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// ---------------------------------------------------------------------------
// Transcribed trial data the shared tables drop
// ---------------------------------------------------------------------------

// trialExtraRequires is a trial's boat requirement beyond
// the tables' storm/rapid resistances (barracuda-trials
// .json:62: the Gwenith Glide's crystalFleckedResistance 1).
var trialExtraRequires = map[string]int{"gwenith_glide": 1}

// trialQuest is a trial's quest gate (barracuda-trials
// .json:63: "regicide").
var trialQuest = map[string]string{"gwenith_glide": "regicide"}

// trialEffectsPrompt is a trial's full-screen-effects
// prompt flag (barracuda-trials.json:58).
var trialEffectsPrompt = map[string]bool{"gwenith_glide": true}

// trialAssistant is a master's assistant (barracuda-trials
// .json:32: Ros, who does Gurtob's talking).
type trialAssistant struct {
	npc   int
	name  string
	tiles [][2]int
}

var trialAssistants = map[string]trialAssistant{
	"jubbly_jive": {npc: 15102, name: "Ros", tiles: [][2]int{{3, 2}, {3, 3}}},
}

// trialToads is the Jubbly Jive's toad capacities by rank
// (barracuda-trials.json:42: [4, 4, 12, 9]).
var trialToads = []int{4, 4, 12, 9}

// trialPillar is one of the Jubbly Jive's outcrops
// (barracuda-trials.json:43).
type trialPillar struct {
	loc      int
	click    [2]int
	landing  [2]int
	bird     [2]int
	heights  [2]int
	progress int // 0 = the default 70
}

var trialPillars = []trialPillar{
	{loc: 59124, click: [2]int{2264, 3003}, landing: [2]int{2265, 3003}, bird: [2]int{2266, 3003}, heights: [2]int{100, 250}},
	{loc: 59130, click: [2]int{2294, 2989}, landing: [2]int{2294, 2989}, bird: [2]int{2295, 2990}, heights: [2]int{100, 30}, progress: 10},
	{loc: 59136, click: [2]int{2309, 3011}, landing: [2]int{2310, 3011}, bird: [2]int{2310, 3012}, heights: [2]int{100, 30}},
	{loc: 59142, click: [2]int{2349, 3000}, landing: [2]int{2352, 3001}, bird: [2]int{2351, 3001}, heights: [2]int{100, 620}},
	{loc: 59148, click: [2]int{2375, 2955}, landing: [2]int{2377, 2955}, bird: [2]int{2377, 2955}, heights: [2]int{100, 128}},
	{loc: 59154, click: [2]int{2422, 2950}, landing: [2]int{2425, 2951}, bird: [2]int{2424, 2951}, heights: [2]int{100, 620}},
	{loc: 59160, click: [2]int{2422, 2998}, landing: [2]int{2424, 2998}, bird: [2]int{2424, 2998}, heights: [2]int{20, 150}},
	{loc: 59166, click: [2]int{2442, 3018}, landing: [2]int{2443, 3018}, bird: [2]int{2443, 3019}, heights: [2]int{20, 0}},
}

// trialPillarLocIDs is the pillars' loc ids (Jubbly attach
// setDeckReach).
func trialPillarLocIDs() []int {
	ids := make([]int, len(trialPillars))
	for i, pillar := range trialPillars {
		ids[i] = pillar.loc
	}
	return ids
}

// trialClans is the Gwenith Glide's clans in rank order
// (barracuda-trials.json:72).
var trialClans = []string{"ithell", "amlodd", "cadarn", "crwys", "hefin", "iorwerth", "meilyr", "trahaearn"}

// trialPortalColours is the Gwenith Glide's portal colours
// (barracuda-trials.json:56).
var trialPortalColours = map[string]int{"ithell": 16316664, "amlodd": 2646192, "cadarn": 5292112}

// trialPortalPair is one clan's pair of portals beside its
// crystal (barracuda-trials.json:73).
type trialPortalPair struct {
	clan    string // "" for the clanless pair
	portals [2][2]int
	exit    PlacementRow   // the shared exit, when exits is empty
	exits   []PlacementRow // per-member exits, when present
}

var trialPortalPairs = []trialPortalPair{
	{clan: "ithell", portals: [2][2]int{{2258, 3495}, {2258, 3502}}, exit: PlacementRow{FineX: 267712, FineY: 413888, Angle: 1536}},
	{clan: "amlodd", portals: [2][2]int{{2206, 3572}, {2239, 3572}}, exit: PlacementRow{FineX: 266560, FineY: 411584, Angle: 1536}},
	{clan: "cadarn", portals: [2][2]int{{2195, 3500}, {2195, 3510}}, exit: PlacementRow{FineX: 269760, FineY: 401984, Angle: 512}},
	{clan: "crwys", portals: [2][2]int{{2146, 3462}, {2155, 3462}}, exit: PlacementRow{FineX: 271040, FineY: 431808, Angle: 512}},
	{clan: "hefin", portals: [2][2]int{{2160, 3506}, {2169, 3506}}, exit: PlacementRow{FineX: 288064, FineY: 465216, Angle: 512}},
	{clan: "iorwerth", portals: [2][2]int{{2196, 3582}, {2205, 3582}}, exit: PlacementRow{FineX: 269888, FineY: 455744, Angle: 512}},
	{clan: "meilyr", portals: [2][2]int{{2131, 3580}, {2140, 3580}}, exit: PlacementRow{FineX: 273600, FineY: 416704, Angle: 1024}},
	{clan: "trahaearn", portals: [2][2]int{{2170, 3521}, {2179, 3521}}, exit: PlacementRow{FineX: 269504, FineY: 436928, Angle: 512}},
	{clan: "", portals: [2][2]int{{2188, 3506}, {2203, 3506}}, exits: []PlacementRow{{FineX: 282688, FineY: 449088, Angle: 1536}, {FineX: 280000, FineY: 449088, Angle: 512}}},
}

// trialReturnPortal is one clan's return portal
// (barracuda-trials.json:74).
type trialReturnPortal struct {
	clan  string
	at    [2]int
	deflt int
	exits [2]PlacementRow
}

var trialReturnPortals = []trialReturnPortal{
	{clan: "ithell", at: [2]int{2156, 3291}, deflt: 0, exits: [2]PlacementRow{{FineX: 289344, FineY: 448960, Angle: 1024}, {FineX: 289344, FineY: 447296, Angle: 0}}},
	{clan: "amlodd", at: [2]int{2153, 3245}, deflt: 0, exits: [2]PlacementRow{{FineX: 287296, FineY: 457536, Angle: 1536}, {FineX: 282304, FineY: 457536, Angle: 512}}},
	{clan: "cadarn", at: [2]int{2125, 3169}, deflt: 0, exits: [2]PlacementRow{{FineX: 281408, FineY: 449984, Angle: 1024}, {FineX: 281408, FineY: 447936, Angle: 0}}},
	{clan: "crwys", at: [2]int{2116, 3437}, deflt: 0, exits: [2]PlacementRow{{FineX: 276032, FineY: 443456, Angle: 1536}, {FineX: 274624, FineY: 443456, Angle: 512}}},
	{clan: "hefin", at: [2]int{2104, 3572}, deflt: 0, exits: [2]PlacementRow{{FineX: 278336, FineY: 449088, Angle: 1536}, {FineX: 276416, FineY: 449088, Angle: 512}}},
	{clan: "iorwerth", at: [2]int{2103, 3421}, deflt: 1, exits: [2]PlacementRow{{FineX: 282944, FineY: 458816, Angle: 1536}, {FineX: 281024, FineY: 458816, Angle: 512}}},
	{clan: "meilyr", at: [2]int{2124, 3354}, deflt: 0, exits: [2]PlacementRow{{FineX: 274624, FineY: 458560, Angle: 1536}, {FineX: 272704, FineY: 458560, Angle: 512}}},
	{clan: "trahaearn", at: [2]int{2105, 3541}, deflt: 0, exits: [2]PlacementRow{{FineX: 279616, FineY: 451008, Angle: 1536}, {FineX: 277696, FineY: 451008, Angle: 512}}},
}

// trialResonanceCrystals is the 35 resonance crystals'
// tiles (barracuda-trials.json:75).
var trialResonanceCrystals = [][2]int{
	{2100, 3475}, {2100, 3482}, {2112, 3478}, {2113, 3573}, {2123, 3481}, {2123, 3489},
	{2124, 3520}, {2124, 3528}, {2135, 3521}, {2137, 3488}, {2137, 3498}, {2141, 3488},
	{2141, 3498}, {2161, 3571}, {2162, 3557}, {2168, 3542}, {2170, 3571}, {2172, 3557},
	{2182, 3490}, {2182, 3494}, {2194, 3536}, {2202, 3491}, {2218, 3560}, {2218, 3566},
	{2221, 3497}, {2225, 3525}, {2225, 3535}, {2228, 3557}, {2233, 3506}, {2233, 3513},
	{2235, 3504}, {2235, 3515}, {2237, 3540}, {2241, 3551}, {2244, 3564},
}

// trialIntroVarbits is an intro's demo varbits
// (barracuda-trials.json:26, :57).
var trialIntroVarbits = map[string]map[string]int{
	"jubbly_jive": {"sailing_bt_jubbly_jive_pillar_3_state_player": 3},
	"gwenith_glide": {
		"sailing_bt_gwenith_glide_crystal_ithell_deactivated": 1,
		"sailing_bt_gwenith_glide_crystal_amlodd_deactivated": 1,
		"sailing_bt_gwenith_glide_crystal_cadarn_deactivated": 1,
	},
}

// trialIntroEventExtra is one intro event's non-camera
// parts (barracuda-trials.json:6, :26, :57): a hint (a
// tile or a ship), a hint clear, varbits, a portal show, a
// graphic.
type trialIntroEventExtra struct {
	hintTile     *[2]int
	hintShip     string
	hintHeight   int
	hintPosition string
	clearHint    bool
	varbits      map[string]int
	portal       bool
	graphic      *[4]int // id, x, y, height
}

// trialIntroExtras is the intro events' extras by trial
// key, step index and event index.
var trialIntroExtras = map[string]map[[2]int]trialIntroEventExtra{
	"tempor_tantrum": {
		{1, 0}: {hintTile: &[2]int{2994, 2891}, hintHeight: 50, hintPosition: "centre"},
		{2, 0}: {hintTile: &[2]int{2977, 2856}, hintHeight: 50, hintPosition: "centre"},
		{3, 0}: {hintTile: &[2]int{2975, 2828}, hintHeight: 250, hintPosition: "west"},
		{4, 0}: {hintShip: "bt_rum_boat", hintHeight: 150},
	},
	"jubbly_jive": {
		{1, 0}:  {hintTile: &[2]int{2396, 3010}, hintHeight: 50, hintPosition: "centre"},
		{2, 0}:  {hintTile: &[2]int{2373, 3007}, hintHeight: 50, hintPosition: "centre"},
		{3, 0}:  {hintTile: &[2]int{2351, 3001}, hintHeight: 50, hintPosition: "centre"},
		{4, 0}:  {clearHint: true},
		{4, 1}:  {hintShip: "bt_toad_boat", hintHeight: 150},
		{5, 0}:  {clearHint: true},
		{6, 0}:  {hintTile: &[2]int{2303, 2984}, hintHeight: 50, hintPosition: "centre"},
		{7, 0}:  {clearHint: true},
		{8, 0}:  {hintTile: &[2]int{2377, 2955}, hintHeight: 50, hintPosition: "centre"},
		{8, 1}:  {varbits: map[string]int{"sailing_bt_jubbly_jive_pillar_4_state_player": 2}},
		{9, 0}:  {varbits: map[string]int{"sailing_bt_jubbly_jive_pillar_3_state_player": 1, "sailing_bt_jubbly_jive_pillar_4_state_player": 3}},
		{10, 0}: {clearHint: true},
		{10, 1}: {varbits: map[string]int{"sailing_bt_jubbly_jive_pillar_5_state_player": 2}},
		{11, 0}: {varbits: map[string]int{"sailing_bt_jubbly_jive_pillar_4_state_player": 1, "sailing_bt_jubbly_jive_pillar_5_state_player": 3}},
		{11, 1}: {varbits: map[string]int{"sailing_bt_jubbly_jive_pillar_6_state_player": 2}},
		{12, 1}: {varbits: map[string]int{"sailing_bt_jubbly_jive_pillar_5_state_player": 1, "sailing_bt_jubbly_jive_pillar_6_state_player": 3}},
	},
	"gwenith_glide": {
		{1, 0}:  {hintTile: &[2]int{2273, 3487}, hintHeight: 50, hintPosition: "centre"},
		{2, 0}:  {hintTile: &[2]int{2260, 3500}, hintHeight: 250, hintPosition: "north"},
		{2, 1}:  {portal: true},
		{4, 0}:  {hintTile: &[2]int{2139, 3237}, hintHeight: 52, hintPosition: "centre"},
		{5, 0}:  {hintTile: &[2]int{2161, 3293}, hintHeight: 250, hintPosition: "east"},
		{6, 1}:  {portal: true, varbits: map[string]int{"sailing_bt_gwenith_glide_crystal_ithell_deactivated": 0}},
		{8, 0}:  {hintTile: &[2]int{2241, 3551}, hintHeight: 78, hintPosition: "centre"},
		{9, 0}:  {hintTile: &[2]int{2238, 3574}, hintHeight: 250, hintPosition: "west"},
		{10, 0}: {clearHint: true},
	},
}

func init() {
	trialMechanics["tempor_tantrum"] = temporMechanic
	trialMechanics["jubbly_jive"] = jubblyMechanic
	trialMechanics["gwenith_glide"] = gwenithMechanic
}

// ---------------------------------------------------------------------------
// The Tempor Tantrum's rum (Tempor.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// Tempor constants (Tempor.BarracudaTrials.js).
const (
	trialLocDeliver      = 59237
	trialLocCollect      = 59240
	trialProjectileRum   = 3501
	trialSoundCollect    = 10696
	trialSoundDeliver    = 10697
	trialCrateDelayTicks = 2
)

// trialDeckCrate is DECK_CRATE: the rum crate on the
// player's own deck (Tempor).
var trialDeckCrate = game.BoatDeckLoc{ID: 59243, X: 4, Y: 4, Level: 1, Shape: 22, Rotation: 2}

// temporState is the rum state (Tempor state).
type temporState struct {
	collected int
	delivered int
	holding   bool
}

var temporMechanic = &trialMechanic{
	start: func(s *shared, p *game.Player, run *trialRun) {
		run.tempor = &temporState{}
	},
	hud: func(s *shared, p *game.Player, run *trialRun) (int, int, int, string) {
		holding := 0
		if run.tempor.holding {
			holding = 1
		}
		return run.tempor.delivered, run.tempor.collected, holding, ""
	},
	done: func(s *shared, p *game.Player, run *trialRun) bool {
		return run.tempor.delivered >= run.rankData.objectives
	},
	end: func(s *shared, p *game.Player, run *trialRun, packets bool) {
		// Off the deck even when the player has left the
		// boat or logged out.
		if run.tempor != nil && run.tempor.holding {
			s.trialPlaceDeckCrate(p, false, run.boat)
		}
	},
}

// trialShipTile is a trial ship's tile (Tempor shipTile).
func (s *shared) trialShipTile(id string) (game.Location, bool) {
	record := s.trialState.ships[id]
	if record == nil || record.ship == nil {
		return game.Location{}, false
	}
	return game.Location{X: record.ship.boat.TileX(), Y: record.ship.boat.TileY(), Z: 0}, true
}

// trialPlaceDeckCrate puts the rum crate on the player's
// deck or takes it off (Tempor placeCrate).
func (s *shared) trialPlaceDeckCrate(p *game.Player, place bool, boat *game.Boat) {
	if boat == nil {
		boat = s.trialOwnBoat(p)
	}
	if boat == nil {
		return
	}
	manager := s.boatManager()
	if manager == nil {
		return
	}
	if place {
		manager.SetDeckLoc(boat, trialDeckCrate)
	} else {
		manager.RemoveDeckLoc(boat, trialDeckCrate)
	}
}

// trialCollectRum is Tempor collect.
func (s *shared) trialCollectRum(p *game.Player, run *trialRun) {
	rum := run.tempor
	if rum.holding {
		p.SendMessage("<col=ff3045>You already have some rum to deliver.")
		return
	}
	if rum.delivered >= run.rankData.objectives {
		return
	}
	rum.holding = true
	rum.collected++
	p.SendMessage("<col=3366ff>You collect the rum shipment. Now you need to deliver it to Rum-dashed Ralph!</col>")
	playSound(p, trialSoundCollect, 0)
	if from, ok := s.trialShipTile("bt_rum_boat"); ok {
		if manager := s.boatManager(); manager != nil {
			s.trialSendProjectile(p, from, manager.RootLocation(&p.Mobile), 60, trialProjectileRum, 5, 32, p, 30, 10)
		}
	}
	s.trialSendHint(p, run)
	s.later(p, trialCrateDelayTicks, func() {
		if s.trialState.runs[p] == run && rum.holding {
			s.trialPlaceDeckCrate(p, true, nil)
		}
	})
}

// trialDeliverRum is Tempor deliver.
func (s *shared) trialDeliverRum(p *game.Player, run *trialRun) {
	rum := run.tempor
	if !rum.holding {
		p.SendMessage("<col=ff3045>You don't have any rum to deliver.")
		return
	}
	rum.holding = false
	rum.delivered++
	required := run.rankData.objectives
	if required > 1 {
		p.SendMessage("<col=3366ff>You deliver the rum shipment to Rum-dashed Ralph (" + strconv.Itoa(rum.delivered) + "/" + strconv.Itoa(required) + ")!</col>")
	} else {
		p.SendMessage("<col=3366ff>You deliver the rum shipment to Rum-dashed Ralph!</col>")
	}
	playSound(p, trialSoundDeliver, 0)
	if to, ok := s.trialShipTile("bt_ralph"); ok {
		if manager := s.boatManager(); manager != nil {
			s.trialSendProjectile(p, manager.RootLocation(&p.Mobile), to, 60, trialProjectileRum, 5, 32, nil, 30, 10)
		}
	}
	s.trialPlaceDeckCrate(p, false, nil)
	if rum.delivered < required {
		s.trialSendHint(p, run)
	} else {
		s.trialClearHint(p)
	}
}

// trialTemporLoc is Tempor onLoc.
func (s *shared) trialTemporLoc(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ClickType != 1 {
		return
	}
	if event.ObjectID != trialLocCollect && event.ObjectID != trialLocDeliver {
		return
	}
	run := s.trialState.runs[event.Player]
	if run == nil || run.trial.Key != "tempor_tantrum" || run.finishing {
		return
	}
	event.Handled = true
	if event.ObjectID == trialLocCollect {
		s.trialCollectRum(event.Player, run)
	} else {
		s.trialDeliverRum(event.Player, run)
	}
}

// ---------------------------------------------------------------------------
// The Jubbly Jive's jubblies (Jubbly.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// Jubbly constants (Jubbly.BarracudaTrials.js).
const (
	trialBirdNPC        = 15114
	trialSeqFlyDown     = 6805
	trialSeqFlyUp       = 6806
	trialProjectileToad = 3502
	trialSoundThrow     = 10752
	trialLandTicks      = 2
	trialMinStay        = 11
	trialCheckTicks     = 2
	trialLurePillar     = 7
	trialPillarResetFor = 7
	trialGobbleTicks    = 3
	trialBirdGoneTicks  = 3
	trialToadWait       = 2
	trialLastBirdTicks  = 4
	trialThrowReach     = 18
)

// trialDeckToads is DECK_TOADS: the toads on the player's
// deck (Jubbly).
var trialDeckToads = game.BoatDeckLoc{ID: 59172, X: 4, Y: 4, Level: 1, Shape: 22, Rotation: 2}

// trialLocToadPile is LOC_TOAD_PILE (Jubbly).
const trialLocToadPile = 59169

// jubblyTimer is one of a run's mechanic timers (Jubbly
// later).
type jubblyTimer struct {
	due    int
	action func()
}

// jubblyState is the Jubbly Jive's run state (Jubbly
// start).
type jubblyState struct {
	toads   int
	pillars [8]int
	pending map[int]bool
	at      int
	since   int
	lured   int
	timers  []jubblyTimer
	birdOn  map[int]*game.NPC
	birds   map[*game.NPC]bool
	landed  [8]int
}

var jubblyMechanic = &trialMechanic{
	start: func(s *shared, p *game.Player, run *trialRun) {
		s.trialJubblyStart(p, run)
	},
	tick: func(s *shared, p *game.Player, run *trialRun, boat *game.Boat) {
		s.trialJubblyTick(p, run)
	},
	hud: func(s *shared, p *game.Player, run *trialRun) (int, int, int, string) {
		jubbly := run.jubbly
		flag := 0
		if jubbly.toads > 0 {
			flag = 1
		}
		return jubbly.lured, jubbly.toads, flag, trialPillarString(jubbly)
	},
	done: func(s *shared, p *game.Player, run *trialRun) bool {
		return run.jubbly.lured >= run.rankData.objectives
	},
	end: func(s *shared, p *game.Player, run *trialRun, packets bool) {
		s.trialJubblyEnd(p, run, packets)
	},
	runTimers: func(s *shared, run *trialRun) {
		if run.jubbly != nil {
			s.trialJubblyRunTimers(run.jubbly)
		}
	},
}

// trialPillarVarbit is Jubbly pillarVarbit.
func trialPillarVarbit(n int) string {
	return "sailing_bt_jubbly_jive_pillar_" + strconv.Itoa(n) + "_state_player"
}

// trialSetPillar is Jubbly setPillar.
func (s *shared) trialSetPillar(p *game.Player, jubbly *jubblyState, n, value int) {
	jubbly.pillars[n] = value
	s.sendTrialVarbit(p, trialPillarVarbit(n), value)
}

// trialJubblyLater is Jubbly later.
func (s *shared) trialJubblyLater(jubbly *jubblyState, ticks int, action func()) {
	jubbly.timers = append(jubbly.timers, jubblyTimer{due: s.trialClock() + ticks, action: action})
}

// trialJubblyRunTimers fires the due timers (the timer
// half of Jubbly tick, and Run runTimers).
func (s *shared) trialJubblyRunTimers(jubbly *jubblyState) {
	now := s.trialClock()
	var due []jubblyTimer
	var kept []jubblyTimer
	for _, timer := range jubbly.timers {
		if timer.due <= now {
			due = append(due, timer)
		} else {
			kept = append(kept, timer)
		}
	}
	jubbly.timers = kept
	for _, timer := range due {
		timer.action()
	}
}

// trialSpawnBird puts the bird on outcrop n, landing there
// with "Sqwark!" (or already there at the start) (Jubbly
// spawnBird).
func (s *shared) trialSpawnBird(p *game.Player, jubbly *jubblyState, n int, flyDown bool) {
	at := trialPillars[n].bird
	bird := s.api.SpawnNpc(trialBirdNPC, game.Location{X: at[0], Y: at[1], Z: 0}, p)
	if bird == nil {
		return
	}
	bird.SetOwnerOnly(true)
	if flyDown {
		bird.PerformAnimation(trialSeqFlyDown, 0)
		bird.ForceChat("Sqwark!")
		s.trialJubblyLater(jubbly, trialGobbleTicks, func() {
			if bird.IsRegistered() {
				bird.ForceChat("*Gobble*")
			}
		})
	}
	jubbly.birdOn[n] = bird
	jubbly.birds[bird] = true
}

// trialFlyAway is the bird leaving outcrop n, turned
// toward toward (the next outcrop) if any (Jubbly
// flyAway).
func (s *shared) trialFlyAway(jubbly *jubblyState, n, toward int) {
	bird := jubbly.birdOn[n]
	delete(jubbly.birdOn, n)
	if bird == nil {
		return
	}
	if toward >= 0 {
		at := trialPillars[toward].bird
		here := bird.Location()
		bird.SetFace(game.DirectionFromDeltas(sign(at[0]-here.X), sign(at[1]-here.Y)))
	}
	bird.PerformAnimation(trialSeqFlyUp, 30)
	bird.ForceChat("Rawk!")
	s.trialJubblyLater(jubbly, trialBirdGoneTicks, func() {
		if s.removeNPC != nil {
			s.removeNPC(bird)
		}
		delete(jubbly.birds, bird)
	})
}

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}

// trialJubblyStart is Jubbly start.
func (s *shared) trialJubblyStart(p *game.Player, run *trialRun) {
	swordfish := run.rank == 1
	jubbly := &jubblyState{
		pending: map[int]bool{},
		at:      3,
		since:   s.trialClock(),
		birdOn:  map[int]*game.NPC{},
		birds:   map[*game.NPC]bool{},
	}
	run.jubbly = jubbly
	for n := 0; n < 8; n++ {
		value := 1
		if swordfish && n < 3 {
			value = 0
		}
		s.trialSetPillar(p, jubbly, n, value)
	}
	s.trialSetPillar(p, jubbly, 3, 3)
	s.trialSpawnBird(p, jubbly, 3, false)
}

// trialToadCapacity is Jubbly capacity.
func trialToadCapacity(run *trialRun) int {
	return trialToads[run.rank]
}

// trialDeckToadsPlace puts the toads on the deck or takes
// them off (Jubbly deckToads).
func (s *shared) trialDeckToadsPlace(p *game.Player, place bool, boat *game.Boat) {
	if boat == nil {
		boat = s.trialOwnBoat(p)
	}
	if boat == nil {
		return
	}
	manager := s.boatManager()
	if manager == nil {
		return
	}
	if place {
		manager.SetDeckLoc(boat, trialDeckToads)
	} else {
		manager.RemoveDeckLoc(boat, trialDeckToads)
	}
}

// trialCollectToads is Jubbly collect.
func (s *shared) trialCollectToads(p *game.Player, run *trialRun) {
	jubbly := run.jubbly
	full := trialToadCapacity(run)
	if jubbly.toads >= full {
		p.SendMessage("<col=ff3045>You already have enough balloon toads!")
		return
	}
	added := full - jubbly.toads
	refill := jubbly.toads > 0
	jubbly.toads = full
	if refill {
		p.SendMessage("<col=3366ff>You collect " + trialNumberWord(added) + " balloon toads. You now have " + trialNumberWord(full) + " in total. Time to lure some jubblies!</col>")
	} else {
		p.SendMessage("<col=3366ff>You collect " + trialNumberWord(added) + " balloon toads. Time to lure some jubblies!</col>")
	}
	playSound(p, trialSoundCollect, 0)
	s.trialClearHint(p)
	if record := s.trialState.ships["bt_toad_boat"]; record != nil && record.ship != nil {
		if manager := s.boatManager(); manager != nil {
			from := game.Location{X: record.ship.boat.TileX(), Y: record.ship.boat.TileY(), Z: 0}
			s.trialSendProjectile(p, from, manager.RootLocation(&p.Mobile), 60, trialProjectileToad, 5, 32, p, 30, 10)
		}
	}
	if !refill {
		s.trialJubblyLater(jubbly, trialLandTicks, func() {
			if s.trialState.runs[p] == run && jubbly.toads > 0 {
				s.trialDeckToadsPlace(p, true, nil)
			}
		})
	}
}

// trialThrowToad is Jubbly throwToad.
func (s *shared) trialThrowToad(p *game.Player, run *trialRun, n int) {
	jubbly := run.jubbly
	if jubbly.toads <= 0 {
		p.SendMessage("<col=ff3045>You don't have any balloon toads to throw!")
		return
	}
	if jubbly.pillars[n] != 1 || jubbly.pending[n] {
		p.SendMessage("<col=ff3045>There is already a balloon toad on that outcrop!")
		return
	}
	jubbly.toads--
	jubbly.pending[n] = true
	p.SendMessage("You throw a balloon toad onto the outcrop in an attempt to lure a jubbly.")
	playSound(p, trialSoundThrow, 0)
	pillar := trialPillars[n]
	if manager := s.boatManager(); manager != nil {
		progress := pillar.progress
		if progress == 0 {
			progress = 70
		}
		s.trialSendProjectile(p, manager.RootLocation(&p.Mobile),
			game.Location{X: pillar.landing[0], Y: pillar.landing[1], Z: 0},
			60, trialProjectileToad, float64(pillar.heights[0])/4, float64(pillar.heights[1])/4, nil, 30, progress)
	}
	s.trialJubblyLater(jubbly, trialLandTicks, func() {
		delete(jubbly.pending, n)
		if s.trialState.runs[p] != run || jubbly.pillars[n] != 1 {
			return
		}
		s.trialSetPillar(p, jubbly, n, 2)
		jubbly.landed[n] = s.trialClock()
	})
	if jubbly.toads == 0 {
		s.trialDeckToadsPlace(p, false, nil)
		s.trialSendHint(p, run)
	}
}

// trialJubblyHop is the jubbly's hop to the next outcrop
// once a toad waits there, and the lure at the last one
// (Jubbly hop).
func (s *shared) trialJubblyHop(p *game.Player, run *trialRun) {
	jubbly := run.jubbly
	stay := s.trialClock() - jubbly.since
	if stay < trialMinStay || (stay-trialMinStay)%trialCheckTicks != 0 {
		return
	}
	next := jubbly.at + 1
	if next > trialLurePillar || jubbly.pillars[next] != 2 {
		return
	}
	if s.trialClock()-jubbly.landed[next] < trialToadWait {
		return
	}
	from := jubbly.at
	s.trialSetPillar(p, jubbly, from, 1)
	s.trialSetPillar(p, jubbly, next, 3)
	s.trialJubblyLater(jubbly, 1, func() {
		s.trialFlyAway(jubbly, from, next)
		s.trialSpawnBird(p, jubbly, next, true)
	})
	jubbly.at = next
	jubbly.since = s.trialClock()
	if next == trialLurePillar {
		s.trialJubblyLure(p, run)
	}
}

// trialJubblyLure is Jubbly lure.
func (s *shared) trialJubblyLure(p *game.Player, run *trialRun) {
	jubbly := run.jubbly
	jubbly.lured++
	required := run.rankData.objectives
	if required > 1 {
		p.SendMessage("<col=3366ff>You successfully lure a jubbly to Gurtob (" + strconv.Itoa(jubbly.lured) + "/" + strconv.Itoa(required) + ")!</col>")
	} else {
		p.SendMessage("<col=3366ff>You successfully lure a jubbly to Gurtob!</col>")
	}
	s.trialJubblyLater(jubbly, trialPillarResetFor, func() {
		if s.trialState.runs[p] != run || jubbly.pillars[trialLurePillar] != 3 {
			return
		}
		s.trialSetPillar(p, jubbly, trialLurePillar, 1)
		s.trialJubblyLater(jubbly, 1, func() { s.trialFlyAway(jubbly, trialLurePillar, -1) })
	})
	if jubbly.lured >= required {
		return
	}
	// The next jubbly appears on the first outcrop at once.
	s.trialSetPillar(p, jubbly, 0, 3)
	jubbly.at = 0
	jubbly.since = s.trialClock()
	s.trialJubblyLater(jubbly, 1, func() { s.trialSpawnBird(p, jubbly, 0, true) })
}

// trialJubblyTick is Jubbly tick.
func (s *shared) trialJubblyTick(p *game.Player, run *trialRun) {
	jubbly := run.jubbly
	s.trialJubblyRunTimers(jubbly)
	if s.trialState.runs[p] == run {
		s.trialJubblyHop(p, run)
	}
}

// trialPillarString is Jubbly pillarString.
func trialPillarString(jubbly *jubblyState) string {
	var out strings.Builder
	for n, state := range jubbly.pillars {
		if jubbly.pending[n] {
			state = 2
		}
		out.WriteString(strconv.Itoa(state))
		out.WriteString("|")
	}
	return out.String()
}

// trialJubblyEnd is Jubbly end.
func (s *shared) trialJubblyEnd(p *game.Player, run *trialRun, packets bool) {
	jubbly := run.jubbly
	if jubbly == nil {
		return
	}
	// The birds go a few ticks on (rsprox: the last lure's
	// bird 7 ticks after it, at the completion's +4).
	var birds []*game.NPC
	for bird := range jubbly.birds {
		birds = append(birds, bird)
	}
	jubbly.birds = map[*game.NPC]bool{}
	jubbly.birdOn = map[int]*game.NPC{}
	s.later(p, trialLastBirdTicks, func() {
		for _, bird := range birds {
			if s.removeNPC != nil {
				s.removeNPC(bird)
			}
		}
	})
	jubbly.timers = nil
	if jubbly.toads > 0 {
		s.trialDeckToadsPlace(p, false, run.boat)
	}
	if !packets {
		return
	}
	for n := 0; n < 8; n++ {
		s.sendTrialVarbit(p, trialPillarVarbit(n), 0)
	}
}

// trialJubblyLoc is Jubbly onLoc.
func (s *shared) trialJubblyLoc(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ClickType != 1 {
		return
	}
	run := s.trialState.runs[event.Player]
	if run == nil || run.trial.Key != "jubbly_jive" || run.finishing {
		return
	}
	if event.ObjectID == trialLocToadPile {
		event.Handled = true
		s.trialCollectToads(event.Player, run)
		return
	}
	for n, pillar := range trialPillars {
		if pillar.loc == event.ObjectID {
			event.Handled = true
			s.trialThrowToad(event.Player, run, n)
			return
		}
	}
}

// ---------------------------------------------------------------------------
// The Gwenith Glide's crystals and portals
// (Gwenith.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// Gwenith constants (Gwenith.BarracudaTrials.js).
var trialPortalIDs = map[int]bool{
	58937: true, 58938: true, 58942: true, 58946: true, 58947: true, 58952: true,
	58957: true, 58962: true, 58964: true, 58969: true, 58971: true, 58976: true,
}

const (
	trialMoteLoc         = 58980
	trialGotrOverlay     = 745
	trialScriptGotrIn    = 5984
	trialScriptGotrOut   = 5985
	trialGotrModel       = 54330
	trialDefaultColour   = 16316664
	trialSoundPortal     = 10747
	trialSoundMote       = 10895
	trialGraphicMote     = 3503
	trialMoteHeight      = 50
	trialPortalReach     = 1
	trialPortalWait      = 2
	trialPortalEffectFor = 5
	trialMoteReach       = 3
	trialMoteWait        = 6
)

// trialBursts is BURSTS: each burst's extra (fine units a
// tick, a step past the sails) and how long it lasts
// (Gwenith).
var trialBursts = map[string][2]int{"portal": {64, 8}, "mote": {64, 5}, "crystals": {64, 8}}

// gwenithState is a Gwenith run's state (Gwenith start).
type gwenithState struct {
	imbued map[string]bool
}

// gwenithBoatState is the per-boat portal/mote state
// (Gwenith boatState).
type gwenithBoatState struct {
	lastOutClan   string
	lastOutMember int
	hasLastOut    bool
	portalAt      int
	bursts        map[string]int
	motes         map[[2]int]int
}

// gwenithPortal is one portal on the map with what it
// does (Gwenith portals()).
type gwenithPortal struct {
	loc    trialMapLoc
	pair   *trialPortalPair
	member int
	back   *trialReturnPortal
}

var gwenithMechanic = &trialMechanic{
	start: func(s *shared, p *game.Player, run *trialRun) {
		s.trialGwenithStart(p, run)
	},
	hud: func(s *shared, p *game.Player, run *trialRun) (int, int, int, string) {
		return len(run.gwenith.imbued), 0, 0, trialCrystalString(run)
	},
	done: func(s *shared, p *game.Player, run *trialRun) bool {
		// The last imbue starts the completion itself, on
		// its own tick; this covers a last crate after it.
		return len(run.gwenith.imbued) >= run.rankData.objectives
	},
	end: func(s *shared, p *game.Player, run *trialRun, packets bool) {
		s.trialGwenithEnd(p, run, packets)
	},
}

// trialCrystalVarbit is Gwenith crystalVarbit.
func trialCrystalVarbit(clan string) string {
	return "sailing_bt_gwenith_glide_crystal_" + clan + "_deactivated"
}

// trialClansOf is the clans a rank needs, by how many
// crystals it has (Gwenith clansOf).
func trialClansOf(run *trialRun) []string {
	if run.rankData.objectives > len(trialClans) {
		return trialClans
	}
	return trialClans[:run.rankData.objectives]
}

// trialGwenithBoatState is Gwenith boatState.
func (s *shared) trialGwenithBoatState(boat *game.Boat) *gwenithBoatState {
	state := s.trialState.gwenithBoats[boat]
	if state == nil {
		state = &gwenithBoatState{portalAt: -1 << 30, bursts: map[string]int{}, motes: map[[2]int]int{}}
		s.trialState.gwenithBoats[boat] = state
	}
	return state
}

// trialGwenithPortals is every portal on the map with
// what it does (Gwenith portals()).
func (s *shared) trialGwenithPortals() []gwenithPortal {
	if s.trialState.portalIndexBuilt {
		return s.trialState.portalIndex
	}
	s.trialState.portalIndexBuilt = true
	trial := s.trialByKey("gwenith_glide")
	if trial == nil {
		return nil
	}
	var index []gwenithPortal
	for _, loc := range s.trialMapLocs(trial, "portals", trialPortalIDs) {
		for i := range trialPortalPairs {
			pair := &trialPortalPairs[i]
			for member, tile := range pair.portals {
				if loc.x == tile[0] && loc.y == tile[1] {
					index = append(index, gwenithPortal{loc: loc, pair: pair, member: member})
				}
			}
		}
		for i := range trialReturnPortals {
			back := &trialReturnPortals[i]
			if loc.x == back.at[0] && loc.y == back.at[1] {
				index = append(index, gwenithPortal{loc: loc, back: back})
			}
		}
	}
	s.trialState.portalIndex = index
	return index
}

// trialNearLoc is Gwenith near.
func trialNearLoc(loc trialMapLoc, tile [2]int, reach int) bool {
	dx := max(loc.x-tile[0], 0, tile[0]-(loc.x+loc.sizeX-1))
	dy := max(loc.y-tile[1], 0, tile[1]-(loc.y+loc.sizeY-1))
	return max(dx, dy) <= reach
}

// trialBurst is Gwenith burst.
func (s *shared) trialBurst(boat *game.Boat, kind string) {
	burst := trialBursts[kind]
	boat.BurstBonuses["gwenith:"+kind] = burst[0]
	s.trialGwenithBoatState(boat).bursts[kind] = s.trialClock() + burst[1]
}

// trialGwenithStart is Gwenith start.
func (s *shared) trialGwenithStart(p *game.Player, run *trialRun) {
	run.gwenith = &gwenithState{imbued: map[string]bool{}}
	clans := trialClansOf(run)
	// Live sends the later ranks' clans first (Marlin:
	// iorwerth.. trahaearn, crwys, hefin, then the first
	// three).
	var order []string
	if len(clans) > 5 {
		order = append(order, clans[5:]...)
	}
	if len(clans) > 3 {
		end := min(5, len(clans))
		order = append(order, clans[3:end]...)
	}
	order = append(order, clans[:min(3, len(clans))]...)
	for _, clan := range order {
		s.sendTrialVarbit(p, trialCrystalVarbit(clan), 1)
	}
}

// trialEffectsOff reads the colourful-fade setting
// (Gwenith effectsOff).
func (s *shared) trialEffectsOff(p *game.Player) bool {
	return s.getTrialVarbit(p, "settings_colourful_fade_disabled") == 1
}

// trialPortalEffect is the portal's effect at T, its
// overlay closed at T+5 (Gwenith portalEffect).
func (s *shared) trialPortalEffect(p *game.Player, clan string) {
	if s.trialEffectsOff(p) {
		s.fade(p, true, trialFadeCycles, false)
		s.later(p, 2, func() { s.fade(p, false, trialFadeCycles, false) })
		return
	}
	colour := trialDefaultColour
	if c, ok := trialPortalColours[clan]; ok {
		colour = c
	}
	trialSendPacket(p, protocol.EncodeWidgetOpenSub(overlayAtmosphereUID, trialGotrOverlay, 1, protocol.WidgetOpenSubOptions{
		PostScripts: []protocol.WidgetScript{{ScriptID: trialScriptGotrIn, Args: []protocol.ScriptArg{
			protocol.ScriptArgInt(trialGotrModel), protocol.ScriptArgInt(colour),
		}}},
	}))
	s.later(p, 2, func() { sendClientScript(p, trialScriptGotrOut) })
}

// trialGwenithRunFor is the run a portal counts for: the
// player's Gwenith Glide run, once under way (Gwenith
// runFor).
func (s *shared) trialGwenithRunFor(p *game.Player) *trialRun {
	run := s.trialState.runs[p]
	if run != nil && run.trial.Key == "gwenith_glide" && run.gwenith != nil && !run.finishing {
		return run
	}
	return nil
}

// trialEnterPortal is through a portal: where it sends
// the boat, and on a run the imbue if it's a return
// portal the rank needs (Gwenith enter).
func (s *shared) trialEnterPortal(p *game.Player, boat *game.Boat, portal gwenithPortal) {
	state := s.trialGwenithBoatState(boat)
	running := s.trialGwenithRunFor(p)
	state.portalAt = s.trialClock()
	var exit PlacementRow
	var clan string
	if portal.pair != nil {
		clan = portal.pair.clan
		if len(portal.pair.exits) > 0 {
			exit = portal.pair.exits[portal.member]
		} else {
			exit = portal.pair.exit
		}
		if clan != "" {
			state.lastOutClan = clan
			state.lastOutMember = portal.member
			state.hasLastOut = true
		}
	} else {
		clan = portal.back.clan
		member := portal.back.deflt
		if state.hasLastOut && state.lastOutClan == clan {
			member = state.lastOutMember
		}
		exit = portal.back.exits[member]
		if running != nil {
			clans := trialClansOf(running)
			needed := false
			for _, c := range clans {
				if c == clan {
					needed = true
				}
			}
			if needed && !running.gwenith.imbued[clan] {
				running.gwenith.imbued[clan] = true
				s.sendTrialVarbit(p, trialCrystalVarbit(clan), 0)
				name := strings.ToUpper(clan[:1]) + clan[1:]
				p.SendMessage("<col=3366ff>You imbue the Crystal of " + name + " (" + strconv.Itoa(len(running.gwenith.imbued)) + "/" + strconv.Itoa(len(clans)) + ")!</col>")
				if len(running.gwenith.imbued) == len(clans) {
					if len(clans) <= 3 {
						exit = running.trial.Start
					}
					if len(running.remaining) == 0 {
						s.trialFinish(p, running)
					}
				}
			}
		}
	}
	if running != nil {
		s.trialCloseHud(p)
	}
	s.trialPortalEffect(p, clan)
	playSound(p, trialSoundPortal, 0)
	s.later(p, 1, func() {
		if s.trialOwnBoat(p) != boat {
			return
		}
		spam(p, "The boat is sucked through the portal and sent somewhere else.")
		if manager := s.boatManager(); manager != nil {
			angle := exit.Angle
			manager.Teleport(boat, game.BoatTeleportTarget{FineX: exit.FineX, FineY: exit.FineY, Angle: &angle})
		}
		s.trialBurst(boat, "portal")
	})
	s.later(p, trialPortalEffectFor, func() {
		closeSubInterface(p, overlayAtmosphereUID)
		if running != nil && s.trialGwenithRunFor(p) == running {
			s.trialOpenHud(p)
		}
	})
}

// trialGwenithMotes is Gwenith motes.
func (s *shared) trialGwenithMotes(p *game.Player, boat *game.Boat, tiles [][2]int) {
	state := s.trialGwenithBoatState(boat)
	now := s.trialClock()
	trial := s.trialByKey("gwenith_glide")
	for _, mote := range s.trialMapLocs(trial, "motes", map[int]bool{trialMoteLoc: true}) {
		key := [2]int{mote.x, mote.y}
		if until, ok := state.motes[key]; ok && until > now {
			continue
		}
		near := false
		for _, tile := range tiles {
			if trialNearLoc(mote, tile, trialMoteReach) {
				near = true
			}
		}
		if !near {
			continue
		}
		state.motes[key] = now + trialMoteWait
		p.SendMessage("<col=229628>The crystal mote grants both a small burst of speed as well as a wind mote.")
		trialSendGraphic(p, trialGraphicMote, trialMoteHeight, 0, game.Location{X: mote.x, Y: mote.y, Z: 0})
		playSound(p, trialSoundMote, 0)
		s.trialBurst(boat, "mote")
		s.addCrystalMote(p)
	}
}

// trialGwenithTickCourse is every player's boat on the
// course, each tick after the boats move (Gwenith
// tickCourse). The portals work for any boat on the
// course, in a trial or not; only a run imbues.
func (s *shared) trialGwenithTickCourse() {
	manager := s.boatManager()
	trial := s.trialByKey("gwenith_glide")
	if manager == nil || trial == nil {
		return
	}
	now := s.trialClock()
	for _, boat := range manager.All() {
		if boat.Static || !trialInBounds(trial, boat.TileX(), boat.TileY()) {
			continue
		}
		p := s.trialPlayerByIndex(boat.OwnerPlayerID)
		if p == nil || s.trialOwnBoat(p) != boat {
			continue
		}
		state := s.trialGwenithBoatState(boat)
		for kind, until := range state.bursts {
			if until > now {
				continue
			}
			delete(state.bursts, kind)
			delete(boat.BurstBonuses, "gwenith:"+kind)
		}
		// A run's boat waits moored until its timer starts.
		if run := s.trialState.runs[p]; run != nil && !run.timing {
			continue
		}
		tiles := trialPathTiles(boat)
		if now-state.portalAt >= trialPortalWait {
			for _, portal := range s.trialGwenithPortals() {
				near := false
				for _, tile := range tiles {
					if trialNearLoc(portal.loc, tile, trialPortalReach) {
						near = true
					}
				}
				if near {
					s.trialEnterPortal(p, boat, portal)
					break
				}
			}
		}
		s.trialGwenithMotes(p, boat, tiles)
	}
}

// trialCrystalString is Gwenith crystalString.
func trialCrystalString(run *trialRun) string {
	var out strings.Builder
	for _, clan := range trialClansOf(run) {
		if run.gwenith.imbued[clan] {
			out.WriteString("1|")
		} else {
			out.WriteString("0|")
		}
	}
	return out.String()
}

// trialGwenithEnd is Gwenith end.
func (s *shared) trialGwenithEnd(p *game.Player, run *trialRun, packets bool) {
	if run.gwenith == nil {
		return
	}
	s.trialResonanceReset(p, run, packets)
	if !packets {
		return
	}
	for _, clan := range trialClansOf(run) {
		s.sendTrialVarbit(p, trialCrystalVarbit(clan), 0)
	}
}

// ---------------------------------------------------------------------------
// Resonance crystals (Resonance.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// Resonance constants (Resonance.BarracudaTrials.js).
const (
	trialCrystalNPC      = 15112
	trialHeadbarNPC      = 15113
	trialLocCrystallised = 59597
	trialGraphicSpikes   = 3507
	trialGraphicSpikesQ  = 3508
	trialGraphicTrail    = 3509
	trialGraphicHelm     = 3505
	trialSoundHelm       = 10733
	trialSoundHelmStrike = 4156
	trialWaveEvery       = 20
	trialShotDistance    = 6
	trialFieldAfter      = 3
	trialFieldPulses     = 9
	trialFieldEvery      = 2
	trialFieldReach      = 3
	trialViewRange       = 40
	trialHitEvery        = 4
	trialMaxHit          = 5
	trialHelmStrikes     = 3
	trialLingerMessage   = "The splintered crystals linger on the helm, making it difficult to touch."
)

// trialHeadbarFills is HEADBAR_FILLS (Resonance): the
// headbar 82 fills 40, 27, 14. Go's NPCs carry no headbars
// (game/npc.go: headbars not ported), so the fills are
// tracked for the strike count but not drawn.
var trialHeadbarFills = []int{40, 27, 14}

// trialTrailDelays is TRAIL_DELAYS (Resonance).
var trialTrailDelays = []int{0, 12, 24, 36, 48}

// resonanceCrystal is one resonance crystal (Resonance
// crystals).
type resonanceCrystal struct {
	npc *game.NPC
	aim *[2]int
}

// resonanceField is a field of spikes now up (Resonance
// fields).
type resonanceField struct {
	tile  [2]int
	from  int
	until int
}

// crystallisedHelm is a crystallised helm (Resonance
// helms).
type crystallisedHelm struct {
	loc     game.BoatDeckLoc
	npc     *game.NPC
	strikes int
	since   int
	hits    int
}

// trialSpawnResonanceCrystals is Resonance spawnCrystals.
func (s *shared) trialSpawnResonanceCrystals() {
	if s.api == nil {
		return
	}
	for _, at := range trialResonanceCrystals {
		npc := s.api.SpawnNpc(trialCrystalNPC, game.Location{X: at[0], Y: at[1], Z: 0}, nil)
		if npc != nil {
			s.trialState.crystals = append(s.trialState.crystals, &resonanceCrystal{npc: npc})
		}
	}
}

// trialBoatsOnGwenithCourse is the player boats on the
// course with their owner aboard (Resonance boatsOnCourse).
func (s *shared) trialBoatsOnGwenithCourse() []struct {
	boat   *game.Boat
	player *game.Player
} {
	var found []struct {
		boat   *game.Boat
		player *game.Player
	}
	manager := s.boatManager()
	trial := s.trialByKey("gwenith_glide")
	if manager == nil || trial == nil {
		return found
	}
	for _, boat := range manager.All() {
		if boat.Static || !trialInBounds(trial, boat.TileX(), boat.TileY()) {
			continue
		}
		p := s.trialPlayerByIndex(boat.OwnerPlayerID)
		if p != nil && s.trialOwnBoat(p) == boat {
			found = append(found, struct {
				boat   *game.Boat
				player *game.Player
			}{boat, p})
		}
	}
	return found
}

// trialResonanceViewers is Resonance viewers.
func trialResonanceViewers(on []struct {
	boat   *game.Boat
	player *game.Player
}, x, y int) []*game.Player {
	var viewers []*game.Player
	for _, entry := range on {
		if max(abs(entry.boat.TileX()-x), abs(entry.boat.TileY()-y)) <= trialViewRange {
			viewers = append(viewers, entry.player)
		}
	}
	return viewers
}

// trialResonanceAim is the tick before a wave: each
// crystal picks its spot and turns to it (Resonance aim).
func (s *shared) trialResonanceAim() {
	for _, crystal := range s.trialState.crystals {
		angle := mathRandFloat64() * math.Pi * 2
		at := crystal.npc.Location()
		aim := [2]int{at.X + int(math.Round(math.Cos(angle)*trialShotDistance)), at.Y + int(math.Round(math.Sin(angle)*trialShotDistance))}
		crystal.aim = &aim
		crystal.npc.SetFace(game.DirectionFromDeltas(sign(aim[0]-at.X), sign(aim[1]-at.Y)))
	}
}

// trialResonanceFire is Resonance fire.
func (s *shared) trialResonanceFire(on []struct {
	boat   *game.Boat
	player *game.Player
}) {
	now := s.trialClock()
	for _, crystal := range s.trialState.crystals {
		if crystal.aim == nil {
			continue
		}
		from := crystal.npc.Location()
		tx, ty := crystal.aim[0], crystal.aim[1]
		watching := trialResonanceViewers(on, from.X, from.Y)
		if len(watching) > 0 {
			for i, delay := range trialTrailDelays {
				t := float64(i+1) / trialShotDistance
				tile := game.Location{
					X: int(math.Round(float64(from.X) + float64(tx-from.X)*t)),
					Y: int(math.Round(float64(from.Y) + float64(ty-from.Y)*t)),
					Z: 0,
				}
				for _, p := range watching {
					trialSendGraphic(p, trialGraphicTrail, 0, delay, tile)
				}
			}
		}
		s.trialState.fields = append(s.trialState.fields, resonanceField{
			tile:  *crystal.aim,
			from:  now + trialFieldAfter,
			until: now + trialFieldAfter + (trialFieldPulses-1)*trialFieldEvery,
		})
		crystal.aim = nil
	}
}

// trialResonancePulse is Resonance pulse.
func (s *shared) trialResonancePulse(field resonanceField, on []struct {
	boat   *game.Boat
	player *game.Player
}) {
	x, y := field.tile[0], field.tile[1]
	for _, p := range trialResonanceViewers(on, x, y) {
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				middle := dx == 0 && dy == 0
				loc := game.Location{X: x + dx, Y: y + dy, Z: 0}
				if middle {
					trialSendGraphic(p, trialGraphicSpikes, 0, 0, loc)
				} else {
					trialSendGraphic(p, trialGraphicSpikesQ, 0, 10+int(mathRandFloat64()*11), loc)
				}
			}
		}
	}
}

// trialHelmLocOf is the helm installed on this boat (its
// built tier), from the boat's live spec (Resonance
// helmLocOf).
func (s *shared) trialHelmLocOf(boat *game.Boat) (game.BoatDeckLoc, bool) {
	manager := s.boatManager()
	if manager == nil || boat == nil {
		return game.BoatDeckLoc{}, false
	}
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return game.BoatDeckLoc{}, false
	}
	helmLocs := map[[3]int]bool{}
	for _, loc := range s.deckLocRows(boat) {
		if isHelmLoc(loc) {
			helmLocs[[3]int{loc.X, loc.Y, loc.Level}] = true
		}
	}
	for _, loc := range spec.Locs {
		if helmLocs[[3]int{loc.X, loc.Y, loc.Level}] {
			return loc, true
		}
	}
	return game.BoatDeckLoc{}, false
}

// trialCrystallise is Resonance crystallise.
func (s *shared) trialCrystallise(p *game.Player, boat *game.Boat) {
	helm, ok := s.trialHelmLocOf(boat)
	if !ok {
		return
	}
	if _, crystallised := s.trialState.helms[boat]; crystallised {
		return
	}
	manager := s.boatManager()
	p.SendMessage("<col=ff3045>Some crystals attach to the helm, hurting anyone who touches them!</col>")
	crystallisedLoc := helm
	crystallisedLoc.ID = trialLocCrystallised
	manager.SetDeckLoc(boat, crystallisedLoc)
	tile := game.Location{X: boat.DeckBaseX() + helm.X, Y: boat.DeckBaseY() + helm.Y, Z: 0}
	// On the deck's level (0), where everyone aboard stands,
	// not the helm loc's template plane. The headbar (82 at
	// 40) is not drawn: Go NPCs carry no headbars.
	npc := s.api.SpawnNpc(trialHeadbarNPC, tile, nil)
	if npc != nil {
		if deck := manager.GetDeck(boat); deck != nil {
			deck.Enter(npc)
		}
	}
	s.trialState.helms[boat] = &crystallisedHelm{loc: helm, npc: npc, since: s.trialClock()}
	trialSendGraphic(p, trialGraphicHelm, 0, 0, tile)
	playSound(p, trialSoundHelm, 0)
}

// trialClearHelm takes the crystals off the helm: the
// third strike (message, 3505, 10733 and a burst), a reset
// (message and 3505), or the owner gone (nothing sent)
// (Resonance clearHelm).
func (s *shared) trialClearHelm(p *game.Player, boat *game.Boat, by string) {
	crystallised := s.trialState.helms[boat]
	if crystallised == nil {
		return
	}
	delete(s.trialState.helms, boat)
	s.removeDeckNpc(boat, crystallised.npc)
	manager := s.boatManager()
	if manager != nil {
		manager.SetDeckLoc(boat, crystallised.loc)
	}
	s.trialState.clearedHelms[boat] = s.trialClock()
	if by == "gone" || p == nil {
		return
	}
	p.SendMessage("<col=229628>The crystals have been successfully removed from the helm, granting a burst of speed.</col>")
	tile := game.Location{X: boat.DeckBaseX() + crystallised.loc.X, Y: boat.DeckBaseY() + crystallised.loc.Y, Z: 0}
	trialSendGraphic(p, trialGraphicHelm, 0, 0, tile)
	if by != "strikes" {
		return
	}
	playSound(p, trialSoundHelm, 0)
	s.trialBurst(boat, "crystals")
}

// trialStrikeHelm is Resonance strike (Break-crystals).
func (s *shared) trialStrikeHelm(p *game.Player, boat *game.Boat) {
	crystallised := s.trialState.helms[boat]
	if crystallised == nil {
		return
	}
	crystallised.strikes++
	if crystallised.strikes >= trialHelmStrikes {
		s.trialClearHelm(p, boat, "strikes")
		return
	}
	playSound(p, trialSoundHelmStrike, 0)
	// The headbar drops 40 -> 27 -> 14 (not drawn in Go).
}

// trialHurtHelmHolder hits whoever holds a crystallised
// helm: the tick after, then every 4 ticks, harder every
// third, at most 5 (Resonance hurt).
func (s *shared) trialHurtHelmHolder(boat *game.Boat, crystallised *crystallisedHelm) {
	since := s.trialClock() - crystallised.since
	if since < 1 || (since-1)%trialHitEvery != 0 {
		return
	}
	var holder *game.Player
	if boat.HelmPlayerID != nil {
		holder = s.trialPlayerByIndex(*boat.HelmPlayerID)
	}
	damage := min(trialMaxHit, crystallised.hits/3+1)
	crystallised.hits++
	if holder == nil {
		return
	}
	holder.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
}

// trialResonanceTick is Resonance tick.
func (s *shared) trialResonanceTick() {
	now := s.trialClock()
	on := s.trialBoatsOnGwenithCourse()
	manager := s.boatManager()
	// Helms whose boat is gone or whose owner left: back to
	// normal.
	for boat, crystallised := range s.trialState.helms {
		owner := s.trialPlayerByIndex(boat.OwnerPlayerID)
		if manager == nil || manager.GetBoat(boat.EntityIndex) != boat || owner == nil || s.trialOwnBoat(owner) != boat {
			s.trialClearHelm(owner, boat, "gone")
			continue
		}
		s.trialHurtHelmHolder(boat, crystallised)
	}
	if now%trialWaveEvery == trialWaveEvery-1 {
		s.trialResonanceAim()
	}
	if now%trialWaveEvery == 0 {
		s.trialResonanceFire(on)
	}
	var fields []resonanceField
	for _, field := range s.trialState.fields {
		if field.until >= now {
			fields = append(fields, field)
		}
	}
	s.trialState.fields = fields
	for _, field := range s.trialState.fields {
		if field.from > now {
			continue
		}
		if (now-field.from)%trialFieldEvery == 0 {
			s.trialResonancePulse(field, on)
		}
		for _, entry := range on {
			if max(abs(entry.boat.TileX()-field.tile[0]), abs(entry.boat.TileY()-field.tile[1])) <= trialFieldReach {
				s.trialCrystallise(entry.player, entry.boat)
			}
		}
	}
}

// trialResonanceReset is a run's reset or end taking the
// crystals off its boat (Resonance reset).
func (s *shared) trialResonanceReset(p *game.Player, run *trialRun, packets bool) {
	boat := run.boat
	if boat == nil {
		boat = s.trialOwnBoat(p)
	}
	if boat == nil {
		return
	}
	aboard := s.trialOwnBoat(p) == boat
	by := "gone"
	if packets && aboard {
		by = "reset"
	}
	s.trialClearHelm(p, boat, by)
}

// trialResonanceLoc is Resonance onLoc.
func (s *shared) trialResonanceLoc(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ClickType != 1 {
		return
	}
	boat := s.trialOwnBoat(event.Player)
	if boat == nil {
		return
	}
	if event.ObjectID == trialLocCrystallised {
		if _, crystallised := s.trialState.helms[boat]; crystallised {
			event.Handled = true
			s.trialStrikeHelm(event.Player, boat)
			return
		}
	}
	if at, ok := s.trialState.clearedHelms[boat]; ok && s.trialClock()-at <= 1 {
		if helm, found := s.trialHelmLocOf(boat); found && event.ObjectID == helm.ID {
			event.Handled = true
			spam(event.Player, trialLingerMessage)
		}
	}
}

// trialStartResonanceWaves spawns the crystals and starts
// their tick (Resonance startWaves).
func (s *shared) trialStartResonanceWaves() {
	s.trialSpawnResonanceCrystals()
	if tm := s.taskManager(); tm != nil {
		task := game.NewTask(1, func(cycle int64) bool {
			s.trialResonanceTick()
			return false
		})
		task.Name = "barracuda-trials:resonance"
		tm.Schedule(task)
	}
}
