// Package pestcontrol is the Go port of the PestControl plugin
// (server/plugins/minigames/PestControl.plugin.js + the
// pestcontrol/ units Bots and Rewards; PHASE93_PLAN.md carries
// the census): the novice/intermediate/veteran landers, the
// instanced match (Void Knight, four shielded portals, pest
// waves, structures), commendation points and the Void Knights'
// Reward Options, and the bot team that fills a lander.
//
// Residuals (fail-closed, PHASE93_PLAN.md): PlayerBots is
// unported, so bot creation goes through the coordinator seam
// (SetBotFactory) with a fixed loadout instead of the generated
// PvP loadout; NPC definition stats cannot be written, so portal
// defence bonuses and pest stat rows read the cache definitions;
// the grouping/collection-log/escape-crystal/league emits fire
// unheard; XP reward tenths truncate in the engine.
package pestcontrol

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	overlayHUDUID   = (161 << 16) | 8
	landerOverlay   = 407
	gameOverlay     = 408
	activityVarbit  = 5662
	minPlayers      = 5
	maxPlayers      = 25
	landerWaitTicks = 500
	gameTicks       = 2000
	firstShieldTick = 25
	shieldInterval  = 50
	pestSpawnEvery  = 10
	maxPests        = 100
	minRewardAct    = 1
	maxActivity     = 100

	waitingBoatAttr = "pest-control:waiting-boat"
	matchAttr       = "pest-control:match"
	pointsAttr      = "pest-control:points"
	currentPetAttr  = "pets:current"
	skipPersistAttr = "bots:skip-persistence"
	groupingName    = "Pest Control"
	leaveLanderMsg  = "You leave the lander."
	chatTypeSpam    = 105
)

var (
	outpostBounds = game.NewBoundary(2626, 2682, 2632, 2681, 0)
	gameBounds    = game.NewBoundary(2616, 2691, 2556, 2624, 0)
	outpostReturn = game.Location{X: 2657, Y: 2639}
	gameStart     = game.Location{X: 2657, Y: 2611}
	knightLoc     = game.Location{X: 2656, Y: 2592}
	gameSquireLoc = game.Location{X: 2655, Y: 2607}
)

type boat struct {
	key, name     string
	level, points int
	gangplankID   int
	exitID        int
	waitingLoc    game.Location
	returnLoc     game.Location
	waitingBounds game.Boundary
	squireID      int
	portalHP      int
	unshieldedIDs [4]int
	shieldedIDs   [4]int
	pestTier      int
}

var boats = []boat{
	{key: "novice", name: "Novice", level: 40, points: 3,
		gangplankID: 14315, exitID: 14314,
		waitingLoc: game.Location{X: 2661, Y: 2639}, returnLoc: game.Location{X: 2657, Y: 2639},
		waitingBounds: game.NewBoundary(2660, 2663, 2638, 2643, 0), squireID: 1771, portalHP: 200,
		unshieldedIDs: [4]int{1747, 1748, 1749, 1750}, shieldedIDs: [4]int{1751, 1752, 1753, 1754}, pestTier: 0},
	{key: "intermediate", name: "Intermediate", level: 70, points: 4,
		gangplankID: 25631, exitID: 25629,
		waitingLoc: game.Location{X: 2640, Y: 2644}, returnLoc: game.Location{X: 2644, Y: 2644},
		waitingBounds: game.NewBoundary(2638, 2641, 2642, 2647, 0), squireID: 1772, portalHP: 250,
		unshieldedIDs: [4]int{1739, 1740, 1741, 1742}, shieldedIDs: [4]int{1743, 1744, 1745, 1746}, pestTier: 1},
	{key: "veteran", name: "Veteran", level: 100, points: 5,
		gangplankID: 25632, exitID: 25630,
		waitingLoc: game.Location{X: 2634, Y: 2653}, returnLoc: game.Location{X: 2638, Y: 2653},
		waitingBounds: game.NewBoundary(2632, 2635, 2651, 2656, 0), squireID: 1773, portalHP: 250,
		unshieldedIDs: [4]int{1739, 1740, 1741, 1742}, shieldedIDs: [4]int{1743, 1744, 1745, 1746}, pestTier: 2},
}

type portalData struct {
	key, name, colour string
	x, y              int
	spawnX, spawnY    int
}

var portalDatas = []portalData{
	{key: "purple", name: "western, purple", colour: "a533ff", x: 2628, y: 2591, spawnX: 2631, spawnY: 2592},
	{key: "blue", name: "eastern, blue", colour: "33d7ff", x: 2680, y: 2588, spawnX: 2679, spawnY: 2589},
	{key: "yellow", name: "south-eastern, yellow", colour: "fff333", x: 2669, y: 2570, spawnX: 2670, spawnY: 2573},
	{key: "red", name: "south-western, red", colour: "e32a2a", x: 2645, y: 2569, spawnX: 2646, spawnY: 2572},
}

var portalOrders = [][4]string{
	{"blue", "red", "yellow", "purple"},
	{"blue", "purple", "red", "yellow"},
	{"purple", "blue", "yellow", "red"},
	{"purple", "yellow", "blue", "red"},
	{"yellow", "red", "purple", "blue"},
	{"yellow", "purple", "red", "blue"},
}

// pestIDs[type][tier] (NpcIdentifiers).
var pestIDs = map[string][3][]int{
	"splatter": {{1689, 1690, 1691}, {1690, 1691, 1692}, {1691, 1692, 1693}},
	"shifter":  {{1694, 1696, 1698}, {1696, 1698, 1700}, {1698, 1700, 1702}},
	"ravager":  {{1704, 1705, 1706}, {1705, 1706, 1707}, {1706, 1707, 1708}},
	"spinner":  {{1709, 1710, 1711}, {1710, 1711, 1713}, {1711, 1713, 1712}},
	"torcher":  {{1714, 1716, 1718}, {1716, 1718, 1720}, {1718, 1720, 1722, 1723}},
	"defiler":  {{1724, 1726, 1728}, {1726, 1728, 1730}, {1728, 1730, 1732}},
	"brawler":  {{1734, 1735, 1736}, {1735, 1736, 1737}, {1736, 1737}},
}

var spawnWeights = []struct {
	typ    string
	weight int
}{{"shifter", 3}, {"splatter", 3}, {"ravager", 2}, {"spinner", 2}, {"defiler", 1}, {"torcher", 1}, {"brawler", 1}}

var pestLevels = map[string][3]int{
	"splatter": {22, 33, 44}, "shifter": {36, 57, 76}, "ravager": {36, 53, 71},
	"spinner": {37, 55, 74}, "torcher": {33, 49, 67}, "defiler": {33, 50, 66}, "brawler": {51, 76, 101},
}

// pestHitpoints[type][tier] is the Wiki hitpoints for each
// pest at that lander's level, set outright on spawn (a
// floor of twice the level gave Novice pests two to three
// times theirs). The NPC definition's max cannot be written
// in Go, so the current hitpoints carry the table.
var pestHitpoints = map[string][3]int{
	"splatter": {13, 23, 33}, "shifter": {23, 38, 53}, "ravager": {23, 38, 53},
	"spinner": {33, 53, 73}, "torcher": {18, 30, 45}, "defiler": {27, 45, 62}, "brawler": {53, 83, 113},
}

func flatPestIDs(typ string) []int {
	var out []int
	for _, tier := range pestIDs[typ] {
		out = append(out, tier...)
	}
	return out
}

var spinnerIDSet = func() map[int]bool {
	out := map[int]bool{}
	for _, id := range flatPestIDs("spinner") {
		out[id] = true
	}
	return out
}()

const (
	structureMinID = 14224 // BARRICADE_6
	structureMaxID = 14248 // GATE_135
	barricadeBase  = 14224
	gateBase       = 14233 // GATE_120
	islandLadderID = 14296 // LADDER_174
	hammerItem     = 2347
	logsItem       = 1511
	coinsItem      = 995
)

func formatTicks(ticks int) string {
	seconds := int(math.Max(0, math.Ceil(float64(ticks)*0.6)))
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func clampActivity(v int) int  { return max(0, min(maxActivity, v)) }
func botsNeeded(queue int) int { return max(0, maxPlayers-queue) }

// sender is the session seam overlays/rewards send through.
type sender interface {
	SendSubInterface(uid, group, typ int)
	CloseSubInterface(uid int)
	SendString(text string, uid int)
	SendVarbit(id, value int)
	SendInterface(id int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendInterfaceDisplayState(uid int, hide bool)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

// BotFactory creates one lander bot at loc (upstream
// createBotPlayer + generated PvP loadout + login emit). The
// coordinator installs it; nil means no bot fill.
type BotFactory func(username string, loc game.Location, boatKey string, boatLevel int) *game.Player

type boatState struct {
	boat      boat
	queue     []*game.Player
	countdown int
	lastCycle int64
	area      *game.Area
}

type state struct {
	api       *plugins.Api
	emit      func(name string, payload any)
	tasks     *game.TaskManager
	randFloat func() float64
	randInt   func(min, max int) int // inclusive
	nowMs     func() int64
	cycleFn   func() int64

	boats   map[string]*boatState
	matches map[*match]bool
	dying   map[*game.Player]bool

	botSerial   int
	pendingBots map[string]int
	botFactory  BotFactory
	playersFn   func() []*game.Player
	pendingFn   func() []*game.Player
	logoutBot   func(p *game.Player)

	structureBases []structureBase
	structuresScan bool
	// spawnOverride replaces Api.SpawnNpc in tests.
	spawnOverride func(id int, loc game.Location) *game.NPC
}

func newState() *state {
	return &state{
		randFloat:   rand.Float64,
		randInt:     func(min, max int) int { return min + rand.IntN(max-min+1) },
		nowMs:       func() int64 { return time.Now().UnixMilli() },
		boats:       map[string]*boatState{},
		matches:     map[*match]bool{},
		dying:       map[*game.Player]bool{},
		pendingBots: map[string]int{},
	}
}

var shared = newState()

func init() { plugins.Register(Plugin) }

// Plugin is the registered PestControl plugin value.
var Plugin = shared.plugin()

// SetBotFactory installs the lander-bot creator (coordinator).
func SetBotFactory(fn BotFactory) { shared.botFactory = fn }

// SetWorldSeams installs the world player list (adoptPendingBots)
// and the add-player queue snapshot (pending bot count).
func SetWorldSeams(players, pending func() []*game.Player) {
	shared.playersFn = players
	shared.pendingFn = pending
}

// SetBotLogout installs the bot logout path (skip persistence +
// forced logout). Default: RequestLogout.
func SetBotLogout(fn func(p *game.Player)) { shared.logoutBot = fn }

// NotePlayerBeforeDeath is the dying-in-match mark
// (onPlayerBeforeDeath); the coordinator chains it into
// CombatHooks.OnPlayerBeforeDeath.
func NotePlayerBeforeDeath(p *game.Player) { shared.noteBeforeDeath(p) }

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "PestControl",
		Description: "Adds Pest Control: novice, intermediate and veteran boats, portals, void knight defence, commendation points and the Squire's shop.",
		Members:     true,
		Register:    s.register,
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

func (s *state) taskManager() *game.TaskManager {
	if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return s.tasks
}

func (s *state) later(owner *game.Player, ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil || action == nil {
		return
	}
	task := game.NewTask(ticks, func(int64) bool { action(); return true })
	if owner != nil {
		task.Key = owner
	}
	task.Name = "pest-control:later"
	tm.Schedule(task)
}

func (s *state) register(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	api.PersistAttribute(pointsAttr, 0)
	s.registerScoreboard236(api)
	api.RegisterNpcCombatMethodProvider(flatPestIDs("defiler"), func(npc *game.NPC) any {
		return &pestMethod{ranged: true}
	}, false)
	api.RegisterNpcCombatMethodProvider(flatPestIDs("torcher"), func(npc *game.NPC) any {
		return &pestMethod{}
	}, false)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
		s.emitEvent("grouping:activity", &GroupingActivityEvent{Name: groupingName, MaxSize: maxPlayers})
	})
	s.createBoats(api)
	api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
		if e.Player != nil && gameBounds.Inside(e.Player.Location()) {
			game.MovePlayerTo(e.Player, outpostReturn)
		}
	})
	api.OnObjectInteraction(s.onObject)
	api.OnNpcInteraction("Void Knight", map[string]plugins.NpcInteractionHandler{
		"Exchange": func(e *plugins.NpcInteractionEvent) bool { return s.exchangeRewards(e.Player) },
	})
	api.OnInterfaceActionButton([]int{confirmUID}, func(e *plugins.InterfaceActionClickEvent) bool {
		s.confirmReward(e.Player, e.Slot)
		return true
	})
	api.OnNpcInteraction("Squire", map[string]plugins.NpcInteractionHandler{
		"Talk-to": func(e *plugins.NpcInteractionEvent) bool { return s.talkToMatchSquire(e.Player, e.NPC) },
		"Leave":   func(e *plugins.NpcInteractionEvent) bool { return s.leaveMatch(e.Player, e.NPC) },
	})
	api.OnCustomEvent("escape-crystal:escape", s.escapeCrystal)
	api.OnCustomEvent("npc-dialogue:action", s.squireDialogueLeave)
	api.OnCanAttack(s.onCanAttack)
	api.OnCombatHitResolved(s.onHitResolved)
	api.OnNpcDeath(func(e *plugins.NpcDeathEvent) {
		if m := s.matchOfNPC(e.NPC); m != nil {
			m.handleNpcDeath(e.NPC)
		}
	})
	api.OnPlayerDeath(s.onPlayerDeath)
	api.OnShouldDropItemsOnDeath(func(e *plugins.ShouldDropItemsOnDeathEvent) {
		if s.matchOf(e.Player) != nil || s.dying[e.Player] {
			no := false
			e.ShouldDrop = &no
		}
	})
	api.OnCanTeleport(s.onCanTeleport)
	api.OnSpellDisabled(func(e *plugins.SpellDisabledEvent) {
		if s.matchOf(e.Player) == nil {
			return
		}
		if e.SpellID == 1162 || e.SpellID == 1178 {
			e.Player.SendMessage("There are more pressing matters at hand than alchemy!")
			yes := true
			e.Disabled = &yes
		}
	})
}

// Typed custom-event payloads (upstream object shapes; consumers
// unported, emits fire for parity).
type GroupingActivityEvent struct {
	Name    string
	MaxSize int
}
type GroupingMembersEvent struct {
	Player   *game.Player
	Activity string
	MaxSize  int
	GroupID  int
	Fits     *bool
}
type MinigamePointsEvent struct {
	Player   *game.Player
	Minigame string
	Points   int
}
type PestControlWonEvent struct {
	Player *game.Player
	Boat   string
}
type CollectionLogObtainEvent struct {
	Player *game.Player
	ItemID int
	Amount int
}
type EscapeCrystalEvent struct {
	Player  *game.Player
	Handled bool
	Escaped bool
}

func (s *state) matchOf(p *game.Player) *match {
	if p == nil {
		return nil
	}
	m, _ := p.GetAttribute(matchAttr).(*match)
	return m
}

func (s *state) matchOfNPC(npc *game.NPC) *match {
	if npc == nil {
		return nil
	}
	for m := range s.matches {
		if _, ok := m.npcs[npc]; ok {
			return m
		}
	}
	return nil
}

func (s *state) noteBeforeDeath(p *game.Player) {
	if s.matchOf(p) != nil {
		s.dying[p] = true
	} else {
		delete(s.dying, p)
	}
}

// --- Landers ---------------------------------------------------------------

func (s *state) createBoats(api *plugins.Api) {
	for _, b := range boats {
		bs := &boatState{boat: b, countdown: landerWaitTicks, lastCycle: -1}
		area := game.NewArea(b.name+" Pest Control lander", []game.Boundary{b.waitingBounds})
		bs.area = area
		area.PostEnterHook = func(actor game.AreaActor) {
			if p := actor.AsPlayer(); p != nil {
				s.landerEnter(bs, p)
			}
		}
		area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
			if p := actor.AsPlayer(); p != nil {
				s.landerLeave(bs, p)
			}
		}
		area.ProcessHook = func(actor game.AreaActor) {
			if p := actor.AsPlayer(); p != nil {
				bs.processOnce(s)
				s.landerOverlay(bs, p)
			}
		}
		s.boats[b.key] = bs
		api.RegisterArea(area)
	}
	api.RegisterArea(game.NewArea("Void Knights' Outpost", []game.Boundary{outpostBounds}))
}

func (s *state) landerEnter(bs *boatState, p *game.Player) {
	if p.IsPlayerBot() && s.pendingBots[bs.boat.key] > 0 {
		s.pendingBots[bs.boat.key]--
	}
	queued := false
	for _, q := range bs.queue {
		if q == p {
			queued = true
		}
	}
	if !queued {
		bs.queue = append(bs.queue, p)
	}
	if p.IsPlayerBot() && !bs.hasRealPlayer() {
		s.logout(p)
		return
	}
	if snd := senderOf(p); snd != nil {
		snd.SendSubInterface(overlayHUDUID, landerOverlay, 1)
	}
	p.SendMessage(fmt.Sprintf("You have joined the %s Pest Control lander.", lower(bs.boat.name)))
	p.SendMessage(fmt.Sprintf("You currently have %d commendation points.", getPoints(p)))
	s.landerOverlay(bs, p)
}

func (bs *boatState) hasRealPlayer() bool {
	for _, q := range bs.queue {
		if !q.IsPlayerBot() {
			return true
		}
	}
	return false
}

func (s *state) landerLeave(bs *boatState, p *game.Player) {
	for i, q := range bs.queue {
		if q == p {
			bs.queue = append(bs.queue[:i], bs.queue[i+1:]...)
			break
		}
	}
	closeOverlay(p)
	if len(bs.queue) < minPlayers {
		bs.countdown = landerWaitTicks
	}
	if !p.IsPlayerBot() && !bs.hasRealPlayer() {
		for _, q := range append([]*game.Player{}, bs.queue...) {
			if q.IsPlayerBot() {
				s.logout(q)
			}
		}
	}
}

func (s *state) landerOverlay(bs *boatState, p *game.Player) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	count := len(bs.queue)
	departure := "Next Departure: --"
	if count >= minPlayers {
		departure = "Next Departure: " + formatTicks(bs.countdown)
	}
	snd.SendString(departure, (landerOverlay<<16)|3)
	snd.SendString(fmt.Sprintf("Players Ready: %d", count), (landerOverlay<<16)|4)
	snd.SendString(fmt.Sprintf("Points: %d", getPoints(p)), (landerOverlay<<16)|5)
	snd.SendString(fmt.Sprintf("Combat level %d+", bs.boat.level), (landerOverlay<<16)|20)
}

func (bs *boatState) processOnce(s *state) {
	cycle := s.cycle()
	if cycle == bs.lastCycle {
		return
	}
	bs.lastCycle = cycle
	s.adoptPendingBots(bs)
	kept := bs.queue[:0]
	for _, p := range bs.queue {
		if p != nil && p.Area() == bs.area {
			kept = append(kept, p)
		}
	}
	bs.queue = kept
	if len(bs.queue) >= maxPlayers {
		bs.launch(s)
		return
	}
	if len(bs.queue) < minPlayers {
		return
	}
	bs.countdown--
	if bs.countdown <= 0 {
		bs.launch(s)
	}
}

func (bs *boatState) launch(s *state) {
	if len(bs.queue) < minPlayers {
		return
	}
	players := s.boardingParty(bs.queue)
	boarding := map[*game.Player]bool{}
	for _, p := range players {
		boarding[p] = true
		p.SetAttribute(waitingBoatAttr, nil)
	}
	kept := bs.queue[:0]
	for _, p := range bs.queue {
		if !boarding[p] {
			kept = append(kept, p)
		}
	}
	bs.queue = kept
	bs.countdown = landerWaitTicks
	m := newMatch(s, bs.boat, players)
	s.matches[m] = true
}

func (s *state) adoptPendingBots(bs *boatState) {
	if s.playersFn == nil {
		return
	}
	for _, bot := range s.playersFn() {
		if bot == nil || !bot.IsPlayerBot() || bot.Area() == bs.area {
			continue
		}
		if key, _ := bot.GetAttribute(waitingBoatAttr).(string); key != bs.boat.key {
			continue
		}
		moveBetweenAreas(bot, bs.area, bs.boat.waitingLoc)
	}
}

func (s *state) boardingGroupOf(p *game.Player) int {
	req := &GroupingMembersEvent{Player: p, Activity: groupingName, MaxSize: maxPlayers}
	s.emitEvent("grouping:members", req)
	if req.GroupID != 0 && (req.Fits == nil || *req.Fits) {
		return req.GroupID
	}
	return 0
}

func (s *state) boardingParty(queue []*game.Player) []*game.Player {
	if len(queue) <= maxPlayers {
		return append([]*game.Player{}, queue...)
	}
	groupIDs := map[*game.Player]int{}
	for _, p := range queue {
		groupIDs[p] = s.boardingGroupOf(p)
	}
	boarding := map[*game.Player]bool{}
	decided := map[int]bool{}
	for _, p := range queue {
		gid := groupIDs[p]
		if decided[gid] && gid != 0 {
			continue
		}
		if gid != 0 {
			decided[gid] = true
		}
		var together []*game.Player
		if gid != 0 {
			for _, other := range queue {
				if groupIDs[other] == gid {
					together = append(together, other)
				}
			}
		} else {
			together = []*game.Player{p}
		}
		if len(boarding)+len(together) <= maxPlayers {
			for _, member := range together {
				boarding[member] = true
			}
		}
	}
	if len(boarding) < minPlayers {
		return append([]*game.Player{}, queue[:maxPlayers]...)
	}
	var out []*game.Player
	for _, p := range queue {
		if boarding[p] {
			out = append(out, p)
		}
	}
	return out
}

func (s *state) joinBoat(p *game.Player, b boat) {
	if p.Skills().CombatLevel() < b.level {
		p.SendMessage(fmt.Sprintf("You need a combat level of %d to board this lander.", b.level))
		return
	}
	if p.GetAttribute(currentPetAttr) != nil {
		p.SendMessage("You cannot bring a follower onto the lander.")
		return
	}
	bs := s.boats[b.key]
	moveBetweenAreas(p, bs.area, b.waitingLoc)
	if !p.IsPlayerBot() && s.botFactory != nil {
		pending := 0
		if s.pendingFn != nil {
			for _, q := range s.pendingFn() {
				if q != nil && q.IsPlayerBot() && b.waitingBounds.Inside(q.Location()) {
					pending++
				}
			}
		}
		for n := botsNeeded(len(bs.queue) + pending + s.pendingBots[b.key]); n > 0; n-- {
			s.spawnLanderBot(bs)
		}
	}
}

func (s *state) spawnLanderBot(bs *boatState) {
	s.botSerial++
	username := fmt.Sprintf("PCBot%d", s.botSerial)
	bot := s.botFactory(username, bs.boat.waitingLoc, bs.boat.key, bs.boat.level)
	if bot == nil {
		return
	}
	bot.IsBot = true
	bot.SetRunning(true)
	bot.SetAttribute(skipPersistAttr, true)
	bot.SetAttribute(waitingBoatAttr, bs.boat.key)
	s.pendingBots[bs.boat.key]++
}

func (s *state) logout(p *game.Player) {
	p.SetAttribute(skipPersistAttr, true)
	if s.logoutBot != nil {
		s.logoutBot(p)
		return
	}
	p.RequestLogout()
}

func moveBetweenAreas(p *game.Player, area *game.Area, loc game.Location) {
	if current := p.Area(); current != nil && current != area {
		current.Leave(p, false)
		if p.Area() == current {
			p.SetArea(nil)
		}
	}
	if p.Area() != area {
		area.Enter(p)
		if p.Area() != area {
			p.SetArea(area)
		}
	}
	game.MovePlayerTo(p, loc)
}

func closeOverlay(p *game.Player) {
	if snd := senderOf(p); snd != nil {
		snd.CloseSubInterface(overlayHUDUID)
	}
}

func restorePlayer(p *game.Player) {
	p.GetCombat().Reset()
	p.GetCombat().SetSpecialPercentage(100)
	p.SendVarp(game.SpecialAttackOrbVarp, 1000)
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// --- Object / NPC interaction ---------------------------------------------

func (s *state) onObject(e *plugins.ObjectInteractionEvent) {
	for _, b := range boats {
		if e.ObjectID == b.gangplankID {
			s.joinBoat(e.Player, b)
			e.Handled = true
			return
		}
		if e.ObjectID == b.exitID && e.Player.Area() == s.boats[b.key].area {
			e.Player.SendTypedMessage(chatTypeSpam, leaveLanderMsg, "")
			game.MovePlayerTo(e.Player, b.returnLoc)
			e.Handled = true
			return
		}
	}
	if m := s.matchOf(e.Player); m != nil && m.handleObject(e.Player, e.Object, e.ClickType) {
		e.Handled = true
	}
}

func (s *state) exchangeRewards(p *game.Player) bool {
	if p == nil || !outpostBounds.Inside(p.Location()) {
		return false
	}
	s.openRewards(p)
	return true
}

func (s *state) talkToMatchSquire(p *game.Player, npc *game.NPC) bool {
	m := s.matchOf(p)
	if m == nil || npc != m.squire {
		return false
	}
	s.emitEvent("npc-dialogue:start", &game.StartNamedRequest{
		Player: p, NPC: npc, NPCID: npc.ID, HasNPCID: true,
		Variant: "minigame-dialogue-standard-dialogue", VariantPage: "Squire (Void Knights)",
		HasVariant: true, VariantIsObject: true,
	})
	return true
}

func (s *state) leaveIslandNextTick(p *game.Player, m *match) {
	s.later(p, 1, func() {
		if s.matchOf(p) != m {
			return
		}
		if _, ok := m.players[p]; !ok {
			return
		}
		m.area.Leave(p, false)
		game.MovePlayerTo(p, m.boat.returnLoc)
	})
}

func (s *state) leaveMatch(p *game.Player, npc *game.NPC) bool {
	m := s.matchOf(p)
	if m == nil || npc != m.squire {
		return false
	}
	s.leaveIslandNextTick(p, m)
	return true
}

func (s *state) squireDialogueLeave(payload any) {
	action, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || action.StepID != "nMpuCa" {
		return
	}
	m := s.matchOf(action.Player)
	if m == nil {
		return
	}
	action.Handled = true
	s.leaveIslandNextTick(action.Player, m)
}

func (s *state) escapeCrystal(payload any) {
	req, ok := payload.(*EscapeCrystalEvent)
	if !ok || req.Handled {
		return
	}
	m := s.matchOf(req.Player)
	if m == nil {
		return
	}
	req.Handled = true
	m.area.Leave(req.Player, false)
	game.MovePlayerTo(req.Player, m.boat.returnLoc)
	req.Escaped = true
}

func (s *state) onCanAttack(e *plugins.CanAttackEvent) {
	if e.Attacker == nil || e.Target == nil {
		return
	}
	p := e.Attacker.AsPlayer()
	m := s.matchOf(p)
	if m == nil {
		return
	}
	target := e.Target.AsNPC()
	if target == nil {
		return
	}
	if _, ok := m.npcs[target]; !ok {
		return
	}
	if target == m.knight || target == m.squire {
		p.SendMessage("You cannot attack the Void Knights.")
		no := false
		e.Allow = &no
		return
	}
	if portal := m.portalByNpc[target]; portal != nil && portal.shielded {
		p.SendMessage("The portal is protected by a magical shield.")
		no := false
		e.Allow = &no
	}
}

func (s *state) onHitResolved(e *plugins.CombatHitResolvedEvent) {
	if e.Attacker == nil || e.Target == nil {
		return
	}
	p := e.Attacker.AsPlayer()
	m := s.matchOf(p)
	if m == nil {
		return
	}
	hit, _ := e.Hit.(*game.PendingHit)
	if hit == nil {
		return
	}
	if target := e.Target.AsNPC(); target != nil {
		m.handleDamage(p, target, hit.TotalDamage())
	}
}

func (s *state) onPlayerDeath(e *plugins.PlayerDeathEvent) {
	m := s.matchOf(e.Player)
	diedInMatch := s.dying[e.Player]
	delete(s.dying, e.Player)
	if m == nil {
		if diedInMatch {
			restorePlayer(e.Player)
			e.Handled = true
		}
		return
	}
	restorePlayer(e.Player)
	game.MovePlayerTo(e.Player, gameStart)
	e.Handled = true
}

func (s *state) onCanTeleport(e *plugins.CanTeleportEvent) {
	if s.matchOf(e.Player) == nil {
		return
	}
	e.Player.SendMessage("You cannot teleport out of Pest Control.")
	no := false
	e.Allow = &no
}
