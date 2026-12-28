// Package castlewars is the Go port of the CastleWars plugin
// (server/plugins/minigames/CastleWars.plugin.js + the
// castlewars/ units; PHASE139_PLAN.md slice 1: lobby/game
// core/flags/scoring).
//
// Worker A (this file, lobby.go, register.go): data tables,
// lobby portals and entry refusals, waiting rooms, exit
// portals, team colours, waiting/status overlays, area rules.
// Worker B (game.go, flags.go): match lifecycle
// (startMatch/endMatch), countdown/game ticking, scoring and
// rewards, flag mechanics. B wires itself in through the hook
// fields on state (assign them on shared in an init in game.go;
// register.go calls registerGame/registerFlags when set).
//
// Data is transcribed to Go literals; item/object/npc ids are
// from upstream's generated identifier classes (cache-derived).
// No verbatim imports.
//
// Named gaps in slice 1 (PHASE139_PLAN.md): no bots/practice/
// settings (empty-lobby prompt is slice 3; slice 1 joins
// directly, player-only), no castle mechanics/supplies/shop/
// scoreboard (slice 2), no waiting-room god-form transformation
// (slice 2), bracelet charge spend deferred (slice 2). Supply
// items are still cleaned up on leave/end.
package castlewars

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// team identifies a Castle Wars side. teamNone is also the
// Guthix (balance-me) portal request.
type team int

const (
	teamNone team = iota
	teamSaradomin
	teamZamorak
)

// opposing returns the other side (teamNone for teamNone).
func (t team) opposing() team {
	switch t {
	case teamSaradomin:
		return teamZamorak
	case teamZamorak:
		return teamSaradomin
	}
	return teamNone
}

// Match phases (state.phase).
const (
	phaseIdle      = 0 // no countdown, no game
	phaseCountdown = 1 // both teams queued, start countdown running
	phasePlaying   = 2 // game running
)

// Flag states (state.flagState, indexed by team).
const (
	flagSafe    = 0 // on its stand
	flagCarried = 1
	flagDropped = 2 // on the ground
)

// Timing (Data.CastleWars.js). Ticks are 0.6s.
const (
	startCountdownSeconds    = 120
	botStartCountdownSeconds = 15
	gameSeconds              = 1200
	rewardMinimumSeconds     = 900

	startCountdownTicks = startCountdownSeconds * 5 / 3 // 200
	gameTicks           = gameSeconds * 5 / 3           // 2000
	rewardMinimumTicks  = rewardMinimumSeconds * 5 / 3  // 1500

	// spawnIdleTicks is how long a player may idle in the
	// respawn room before ejection (Areas.CastleWars.js
	// ejectIdlersFromSpawn; the reset value lives in upstream
	// Game.CastleWars.js, worker B's unit — 200 ticks / 2 min
	// assumed here, B to confirm against Game).
	spawnIdleTicks = 200
)

// Item ids (ItemIdentifiers).
const (
	itemSaradominBanner = 4037 // SARADOMIN_BANNER
	itemZamorakBanner   = 4039 // ZAMORAK_BANNER
	itemSaradominCloak  = 4041 // SARADOMIN_CLOAK_3
	itemZamorakCloak    = 4042 // ZAMORAK_CLOAK_3
	itemRock            = 4043 // ROCK_5
	itemExplosivePotion = 4045 // EXPLOSIVE_POTION
	itemBandages        = 4049 // BANDAGES
	itemToolkit         = 4051 // TOOLKIT_2
	itemBarricade       = 4053 // BARRICADE
	itemBronzePickaxe   = 1265 // BRONZE_PICKAXE
	itemTinderbox       = 590  // TINDERBOX
	itemRope            = 954  // ROPE
	itemBucket          = 1925 // BUCKET
	itemBucketOfWater   = 1929 // BUCKET_OF_WATER
	itemBrew4           = 25159
	itemBrew3           = 25160
	itemBrew2           = 25161
	itemBrew1           = 25162
	itemRunePouch       = 30692 // RUNE_POUCH_6
	itemCastleWarsArrow = 30694
	itemCastleWarsBolts = 30696
	itemSeekingArrow    = 33595 // SEEKING_DRAGON_ARROW
	itemDragonBolts     = 21905 // DRAGON_BOLTS_2
	itemBracelet3       = 11079 // CASTLE_WARS_BRACELET_3_
	itemBracelet2       = 11081 // CASTLE_WARS_BRACELET_2_
	itemBracelet1       = 11083 // CASTLE_WARS_BRACELET_1_
)

// Object ids (ObjectIdentifiers).
const (
	objStandardStandSaradomin = 4377 // STANDARD_STAND (empty)
	objStandardStandZamorak   = 4378 // STANDARD_STAND_2 (empty)
	objSaradominPortal        = 4387
	objZamorakPortal          = 4388
	objWaitingExitPortal1     = 4389 // PORTAL_8
	objWaitingExitPortal2     = 4390 // PORTAL_9
	objGameExitPortal1        = 4406 // PORTAL_10
	objGameExitPortal2        = 4407 // PORTAL_11
	objGuthixPortal           = 4408
	objBankChest              = 4483 // BANK_CHEST_2
	objSaradominStandardDrop  = 4900 // SARADOMIN_STANDARD (dropped)
	objZamorakStandardDrop    = 4901 // ZAMORAK_STANDARD (dropped)
	objSaradominStandardSafe  = 4902 // SARADOMIN_STANDARD_2 (on stand)
	objZamorakStandardSafe    = 4903 // ZAMORAK_STANDARD_2 (on stand)
)

// NPC ids (NpcIdentifiers): standard-world barricade variants.
const (
	npcBarricadeSaradomin = 15582 // BARRICADE_5
	npcBarricadeZamorak   = 15584 // BARRICADE_7
)

// Interfaces and vars (Data.CastleWars.js; cache scripts draw
// scores/flag states/timer from these vars).
const (
	overlayHUDUID        = (161 << 16) | 8 // toplevel_osrs_stretch:overlay_hud
	attackOptionSlot     = 1
	takeFromOptionSlot   = 7
	waitingRoomInterface = 131 // castlewars_waitingroom
	timerVarp            = 380 // seconds to start waiting; minutes left in game
	barricadeCountVarbit = 16198
	standardWorldVarbit  = 16207
	maxBarricades        = 10
	combatXPDisabledAttr = "castlewars:combat-xp-disabled"
	enemySpawnMessage    = "You are not allowed in the other team's spawn point."
	entryRefusedMessage  = "Some items are stopping you from entering the Castle Wars waiting area. See the chat for details."
	seedBotsConfigKey    = "CastleWars:seedBots"
)

// Per-team varbit ids, indexed by team (slot 0 unused).
var (
	statusOverlayInterface = [3]int{0, 58, 59}
	flagVarbit             = [3]int{0, 143, 153}
	teamPlayingVarbit      = [3]int{0, 144, 154}
	scoreVarbit            = [3]int{0, 145, 155}
	ejectTextUID           = [3]int{0, (58 << 16) | 26, (59 << 16) | 25}
	barricadeTextUID       = [3]int{0, (58 << 16) | 15, (59 << 16) | 15}
	barricadeNPC           = [3]int{0, npcBarricadeSaradomin, npcBarricadeZamorak}
)

// teamVarbit is one castle-status varbit slot; teamHUDVarbit
// gives each team's own ids for them (Data TEAM_VARBIT /
// TEAM_HUD_VARBIT). Slice 2 castle mechanics drive the values
// through state.teamVars.
type teamVarbit int

const (
	tvDoorHealth teamVarbit = iota
	tvDoorUnlocked
	tvTunnelNSClear
	tvTunnelEWClear
	tvCatapultBroken
	teamVarbitCount
)

var teamHUDVarbit = [3][teamVarbitCount]int{
	{},
	{136, 137, 138, 139, 140}, // Saradomin
	{146, 147, 148, 149, 150}, // Zamorak
}

// teamData is one side's static data (Data TEAM_DATA).
// standType/standFace match the map's own stand loc, so a
// spawned stand replaces it on the client.
type teamData struct {
	name                string
	cloakID             int
	bannerID            int
	waitingRoom         game.Location
	startRoom           game.Location
	respawnBounds       game.Boundary
	standLocation       game.Location
	standType           int
	standFace           int
	safeStandID         int
	emptyStandID        int
	droppedFlagObjectID int
	waitingBounds       []game.Boundary
}

var teams = [3]teamData{
	teamSaradomin: {
		name: "Saradomin", cloakID: itemSaradominCloak, bannerID: itemSaradominBanner,
		waitingRoom:         game.Location{X: 2381, Y: 9489, Z: 0},
		startRoom:           game.Location{X: 2426, Y: 3076, Z: 1},
		respawnBounds:       game.NewBoundary(2423, 2431, 3072, 3080, 1),
		standLocation:       game.Location{X: 2429, Y: 3074, Z: 3},
		standType:           11,
		standFace:           1,
		safeStandID:         objSaradominStandardSafe,
		emptyStandID:        objStandardStandSaradomin,
		droppedFlagObjectID: objSaradominStandardDrop,
		waitingBounds:       []game.Boundary{game.NewBoundary(2368, 2392, 9481, 9497, 0)},
	},
	teamZamorak: {
		name: "Zamorak", cloakID: itemZamorakCloak, bannerID: itemZamorakBanner,
		waitingRoom:         game.Location{X: 2421, Y: 9524, Z: 0},
		startRoom:           game.Location{X: 2372, Y: 3131, Z: 1},
		respawnBounds:       game.NewBoundary(2368, 2376, 3127, 3135, 1),
		standLocation:       game.Location{X: 2370, Y: 3133, Z: 3},
		standType:           11,
		standFace:           3,
		safeStandID:         objZamorakStandardSafe,
		emptyStandID:        objStandardStandZamorak,
		droppedFlagObjectID: objZamorakStandardDrop,
		waitingBounds:       []game.Boundary{game.NewBoundary(2408, 2432, 9512, 9535, 0)},
	},
}

var lobbyTeleport = game.Location{X: 2440, Y: 3089, Z: 0}

var lobbyBounds = []game.Boundary{game.NewBoundary(2435, 2446, 3081, 3098, 0)}

// gameBoxBounds + gamePolygon are Data GAME_BOUNDS: three
// tunnel/underground boxes and the surface polygon. Go has no
// PolygonalBoundary, so the polygon is carried as points and
// tested by inGameBounds; the registered game area uses the
// boxes plus the polygon's bounding box per plane (see
// registerAreas) — area membership on the surface is therefore
// slightly wider than upstream at the polygon corners, while
// inGameBounds (portal/login checks) is exact.
var gameBoxBounds = []game.Boundary{
	game.NewBoundary(2365, 2404, 9500, 9530, 0),
	game.NewBoundary(2394, 2431, 9474, 9499, 0),
	game.NewBoundary(2405, 2424, 9500, 9509, 0),
}

var gamePolygon = [][2]int{
	{2377, 3079}, {2368, 3079}, {2368, 3136}, {2416, 3136},
	{2432, 3120}, {2432, 3080}, {2432, 3072}, {2384, 3072},
}

func inBounds(bounds []game.Boundary, loc game.Location) bool {
	for _, b := range bounds {
		if b.Inside(loc) {
			return true
		}
	}
	return false
}

func inLobbyBounds(loc game.Location) bool { return inBounds(lobbyBounds, loc) }

// waitingTeamAt returns the team whose waiting room contains
// loc, or teamNone.
func waitingTeamAt(loc game.Location) team {
	for _, t := range []team{teamSaradomin, teamZamorak} {
		if inBounds(teams[t].waitingBounds, loc) {
			return t
		}
	}
	return teamNone
}

// inGameBounds reports whether loc is inside the arena
// (Data GAME_BOUNDS; the polygon is the surface, any plane).
func inGameBounds(loc game.Location) bool {
	if inBounds(gameBoxBounds, loc) {
		return true
	}
	return pointInPolygon(loc.X, loc.Y, gamePolygon)
}

func pointInPolygon(x, y int, poly [][2]int) bool {
	inside := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		xi, yi := poly[i][0], poly[i][1]
		xj, yj := poly[j][0], poly[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
	}
	return inside
}

// Portal/stand object routing (Data LOBBY_TEAMS,
// WAITING_EXIT_IDS, GAME_EXIT_IDS, STAND_TEAMS,
// DROPPED_FLAG_TEAMS).
var (
	lobbyPortals = map[int]team{
		objSaradominPortal: teamSaradomin,
		objZamorakPortal:   teamZamorak,
		objGuthixPortal:    teamNone, // balance
	}
	waitingExitIDs = map[int]bool{objWaitingExitPortal1: true, objWaitingExitPortal2: true}
	gameExitIDs    = map[int]bool{objGameExitPortal1: true, objGameExitPortal2: true}
	standTeams     = map[int]team{
		objSaradominStandardSafe:  teamSaradomin,
		objStandardStandSaradomin: teamSaradomin,
		objZamorakStandardSafe:    teamZamorak,
		objStandardStandZamorak:   teamZamorak,
	}
	droppedFlagTeams = map[int]team{
		objSaradominStandardDrop: teamSaradomin,
		objZamorakStandardDrop:   teamZamorak,
	}
)

// Supply/cleanup item sets (Data SUPPLY_ITEMS, BREW_DOSES,
// CLEANUP_ITEM_IDS, DEATH_REMOVE_ITEM_IDS, BRACELET_NEXT,
// AMMUNITION_ALIASES).
var (
	brewDoses   = []int{itemBrew4, itemBrew3, itemBrew2, itemBrew1}
	supplyItems = []int{
		itemBandages, itemBronzePickaxe, itemExplosivePotion, itemBarricade,
		itemRock, itemTinderbox, itemRope, itemToolkit, itemBucket,
		itemBucketOfWater, itemRunePouch,
		itemBrew4, itemBrew3, itemBrew2, itemBrew1,
	}
	cleanupItemIDs = func() map[int]bool {
		out := map[int]bool{}
		for _, id := range supplyItems {
			out[id] = true
		}
		out[itemSaradominCloak] = true
		out[itemZamorakCloak] = true
		out[itemSaradominBanner] = true
		out[itemZamorakBanner] = true
		return out
	}()
	deathRemoveItemIDs = map[int]bool{itemSaradominBanner: true, itemZamorakBanner: true}
	braceletNext       = map[int]int{itemBracelet3: itemBracelet2, itemBracelet2: itemBracelet1, itemBracelet1: -1}
	ammunitionAliases  = map[int]int{itemCastleWarsArrow: itemSeekingArrow, itemCastleWarsBolts: itemDragonBolts}
)

// participant is one in-game player (worker B owns its
// lifecycle; A creates it on game-area entry if B has not).
type participant struct {
	team       team
	joinedTick int64 // cycle participation started (reward minimum)
	idleTicks  int   // ticks left to leave the respawn room
	deaths     int
	kills      int
}

// state is the shared match state. mu guards waiting, inGame,
// scores, phase, ticksLeft, flagState/flagCarrier/flagDropLoc,
// startedAt and transitioning. Helpers in this package take mu
// themselves; worker B must not hold mu while calling them,
// and should take mu for its own map/field mutations.
type state struct {
	api *plugins.Api
	mu  sync.Mutex

	waiting      map[*game.Player]team
	inGame       map[*game.Player]*participant
	scores       [3]int // by team
	phase        int    // phaseIdle / phaseCountdown / phasePlaying
	ticksLeft    int    // countdown ticks, then game ticks (B ticks it)
	flagState    [3]int // by team: flagSafe/flagCarried/flagDropped
	flagCarrier  [3]*game.Player
	flagDropLoc  [3]game.Location
	startedAt    map[*game.Player]int64 // cycle each participant entered the game
	matchStarted int64                  // cycle the current game started

	// transitioning marks players B is moving waiting->game, so
	// the waiting-area leave hook does not clean them up
	// (upstream TRANSITION_KEY). B: markTransition before the
	// move; the waiting leave hook consumes the mark.
	transitioning map[*game.Player]bool
	// teamVars / barricadeCount feed the status overlay
	// (slice 2 castle mechanics update them).
	teamVars       [3][teamVarbitCount]int
	barricadeCount [3]int

	lobbyArea    *game.Area
	waitingAreas [3]*game.Area // by team
	gameArea     *game.Area

	// Seams. emit defaults to api.EmitCustomEvent. isFood is
	// Food.plugin isFoodItem (consumables has no exported
	// checker yet; coordinator wires SetFoodChecker — nil
	// means no food refusal, a named gap). cycleFn overrides
	// the cycle source in tests.
	emit    func(name string, payload any)
	isFood  func(p *game.Player, itemID int) bool
	cycleFn func() int64

	// Worker B hooks, assigned on shared in game.go/flags.go
	// init. Nil hooks are no-ops (lobby still joins/queues).
	registerGame      func(api *plugins.Api)           // B: match lifecycle hooks
	registerFlags     func(api *plugins.Api)           // B: flag object/death hooks
	registerMechanics func(api *plugins.Api)           // slice 2 A: castle mechanics hooks
	registerSupplies  func(api *plugins.Api)           // slice 2 B: supplies/meta hooks
	onCountdownCheck  func()                           // B: begin/cancel start countdown
	onDropCarriedFlag func(p *game.Player)             // B: drop flag before item cleanup
	onCheckTeams      func()                           // B: end game if a side emptied
	onLeaveGame       func(p *game.Player, msg string) // B: game exit portal

	// supplies holds the slice 2 supplies/meta units'
	// mutable state (supplies_data.go).
	supplies *suppliesState

	// Slice 3 bots (bots.go): live bot states by player, the
	// dev-seed username serial, and the spawn/despawn/players
	// seams (SetBotSeams; nil spawn is fail-closed, no bots).
	bots       map[*game.Player]*botState
	botSerial  int
	botSpawn   func(username string, loc game.Location) *game.Player
	botDespawn func(p *game.Player)
	botPlayers func() []*game.Player

	registerBots func(api *plugins.Api) // slice 3 A: bot hooks/command
}

func newState() *state {
	s := &state{
		waiting:       map[*game.Player]team{},
		inGame:        map[*game.Player]*participant{},
		startedAt:     map[*game.Player]int64{},
		transitioning: map[*game.Player]bool{},
		supplies:      newSuppliesState(),
		bots:          map[*game.Player]*botState{},
	}
	s.resetTeamVars()
	return s
}

// resetTeamVars restores castle-status defaults (door health
// 100, the rest 0; Data TEAM_VARBIT_DEFAULTS).
func (s *state) resetTeamVars() {
	for _, t := range []team{teamSaradomin, teamZamorak} {
		s.teamVars[t] = [teamVarbitCount]int{}
		s.teamVars[t][tvDoorHealth] = 100
		s.barricadeCount[t] = 0
	}
}

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	} else if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

func (s *state) cycle() int64 {
	if s.cycleFn != nil {
		return s.cycleFn()
	}
	if s.api != nil && s.api.Core() != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

// teamOf returns p's team: in-game first, then waiting, else
// teamNone.
func (s *state) teamOf(p *game.Player) team {
	if p == nil {
		return teamNone
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if part := s.inGame[p]; part != nil {
		return part.team
	}
	return s.waiting[p]
}

// queueCounts returns waiting-room sizes by team (upstream
// queueCounts; in-game players do not count).
func (s *state) queueCounts() [3]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	var counts [3]int
	for _, t := range s.waiting {
		counts[t]++
	}
	return counts
}

// markTransition flags p as moving waiting->game (see state).
func (s *state) markTransition(p *game.Player) {
	s.mu.Lock()
	s.transitioning[p] = true
	s.mu.Unlock()
}

func (s *state) takeTransition(p *game.Player) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.transitioning[p] {
		delete(s.transitioning, p)
		return true
	}
	return false
}

// sender is the session seam overlays/options send through.
type sender interface {
	SendSubInterface(uid, group, typ int)
	CloseSubInterface(uid int)
	SendString(text string, uid int)
	SendVarbit(id, value int)
	SendPlayerOption(slot int, option string, priority bool)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	snd, _ := p.Session.(sender)
	return snd
}

func closeOverlay(p *game.Player) {
	if snd := senderOf(p); snd != nil {
		snd.CloseSubInterface(overlayHUDUID)
	}
}

// applyTeamColour equips the team's cloak in the cape slot
// (upstream equipTeamColours; entry refusal guarantees the
// slot is free — a foreign cape is never overwritten).
func (s *state) applyTeamColour(p *game.Player, t team) {
	if p == nil || t == teamNone {
		return
	}
	eq := p.Equipment()
	current := eq.ItemAt(game.CapeSlot).ID()
	if current > 0 && current != teams[t].cloakID {
		return
	}
	eq.Set(game.CapeSlot, game.NewItem(teams[t].cloakID, 1))
	eq.RefreshItems()
}

// clearTeamColour removes a team cloak from the cape slot.
func (s *state) clearTeamColour(p *game.Player) {
	if p == nil {
		return
	}
	eq := p.Equipment()
	if id := eq.ItemAt(game.CapeSlot).ID(); id == itemSaradominCloak || id == itemZamorakCloak {
		eq.Set(game.CapeSlot, game.NewItem(-1, 0))
		eq.RefreshItems()
	}
}

// clearCastleWarsItems strips game items (cleanupItemIDs, or
// only the given set) from inventory and equipment (upstream
// clearCastleWarsItems).
func (s *state) clearCastleWarsItems(p *game.Player, only ...map[int]bool) {
	if p == nil {
		return
	}
	set := cleanupItemIDs
	if len(only) > 0 && only[0] != nil {
		set = only[0]
	}
	for _, container := range []interface {
		Items() []game.Item
		SetItem(int, game.Item)
		RefreshItems()
	}{p.Inventory(), p.Equipment()} {
		changed := false
		for slot, item := range container.Items() {
			if set[item.ID()] {
				container.SetItem(slot, game.NewItem(-1, 0))
				changed = true
			}
		}
		if changed {
			container.RefreshItems()
		}
	}
}

// restoreStats restores drained skills/Hitpoints/Prayer to
// resting levels, refills run energy and deactivates prayers
// (Areas restoreStats; boosts stay).
func restoreStats(p *game.Player) {
	if p == nil {
		return
	}
	skills := p.Skills()
	for skill := 0; skill < game.SkillCount; skill++ {
		if resting := skills.RestingLevel(skill); skills.CurrentLevel(skill) < resting {
			skills.SetCurrentLevel(skill, resting, true)
		}
	}
	p.SetRunEnergy(100)
	game.DeactivatePrayers(&p.Mobile)
}

// cleanupPlayer removes p from waiting/in-game, strips game
// items and team colour, closes the overlay and restores
// stats; with toLobby it also moves p to the lobby teleport.
// Idempotent. It does not drop a carried flag or re-check
// countdown/teams — callers (B endMatch/leave paths, lobby
// exit) do that around it, flag drop first.
func (s *state) cleanupPlayer(p *game.Player, toLobby bool) {
	if p == nil {
		return
	}
	s.mu.Lock()
	delete(s.waiting, p)
	delete(s.inGame, p)
	delete(s.startedAt, p)
	delete(s.transitioning, p)
	s.mu.Unlock()
	s.clearCastleWarsItems(p)
	s.clearTeamColour(p)
	closeOverlay(p)
	restoreStats(p)
	if toLobby {
		game.MovePlayerTo(p, lobbyTeleport)
	}
}

// countdownSecondsLeft is the waiting-room timer value:
// seconds until start while counting down, else 0.
func (s *state) countdownSecondsLeft() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != phaseCountdown {
		return 0
	}
	return ticksToSecondsCeil(s.ticksLeft)
}

// gameMinutesLeft is the in-game timer value: minutes
// remaining while playing, else 0.
func (s *state) gameMinutesLeft() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != phasePlaying {
		return 0
	}
	return (ticksToSecondsCeil(s.ticksLeft) + 59) / 60
}

func ticksToSecondsCeil(ticks int) int {
	if ticks <= 0 {
		return 0
	}
	return (ticks*3 + 4) / 5 // 0.6s per tick, rounded up
}

// updateOverlays refreshes the waiting/status overlay for
// every queued and in-game player.
func (s *state) updateOverlays() {
	s.mu.Lock()
	waiting := make([]*game.Player, 0, len(s.waiting))
	for p := range s.waiting {
		waiting = append(waiting, p)
	}
	inGame := make([]*game.Player, 0, len(s.inGame))
	for p := range s.inGame {
		inGame = append(inGame, p)
	}
	s.mu.Unlock()
	for _, p := range waiting {
		s.waitingOverlay(p)
	}
	for _, p := range inGame {
		s.statusOverlay(p)
	}
}

// waitingOverlay sends the waiting-room interface + timer
// varp for one queued player.
func (s *state) waitingOverlay(p *game.Player) {
	if snd := senderOf(p); snd != nil {
		snd.SendSubInterface(overlayHUDUID, waitingRoomInterface, 1)
	}
	p.SendVarp(timerVarp, s.countdownSecondsLeft())
}

// statusOverlay sends the status interface and the vars its
// cache scripts read (Areas sendGameVars) for one in-game
// player.
func (s *state) statusOverlay(p *game.Player) {
	t := s.teamOf(p)
	if t == teamNone {
		return
	}
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendSubInterface(overlayHUDUID, statusOverlayInterface[t], 1)
	s.mu.Lock()
	scores, flags := s.scores, s.flagState
	teamVars, barricades := s.teamVars[t], s.barricadeCount[t]
	s.mu.Unlock()
	for _, side := range []team{teamSaradomin, teamZamorak} {
		snd.SendVarbit(scoreVarbit[side], scores[side])
		snd.SendVarbit(flagVarbit[side], flags[side])
		playing := 0
		if side == t {
			playing = 1
		}
		snd.SendVarbit(teamPlayingVarbit[side], playing)
	}
	for slot := teamVarbit(0); slot < teamVarbitCount; slot++ {
		snd.SendVarbit(teamHUDVarbit[t][slot], teamVars[slot])
	}
	snd.SendVarbit(standardWorldVarbit, 0)
	snd.SendVarbit(barricadeCountVarbit, barricades)
	// Native scripts hardcode /10; only a configured practice
	// cap needs server-owned text (slice 3), so always send
	// the standard form.
	snd.SendString(barricadeText(barricades), barricadeTextUID[t])
	p.SendVarp(timerVarp, s.gameMinutesLeft())
}

func barricadeText(count int) string {
	return itoa(count) + "/" + itoa(maxBarricades) + " Barricades"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
