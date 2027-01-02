// Package eagletransport is the Go port of the
// EagleTransport plugin (server/plugins/world/
// EagleTransport.plugin.js + eagletransport/{Common,Flight,
// Eyries}.EagleTransport.js, 430 lines; Phase 138): the
// eagle transport system unlocked by Eagles' Peak. The
// three eagles in the Eagles' Peak eyrie fly out to the
// desert (Uzer), jungle (Feldip) and polar (Rellekka)
// eyries, and the eagles there only fly back to the Peak;
// a rope is carried and kept. The far eyries are also
// reachable on foot: each has a cave in and out, Feldip's
// entrance is up a vine a cane/spar/teasing stick guides
// (climbable after ~40 minutes of logged-in growth), and
// Uzer's eagles sit behind a boulder 45 Strength pushes
// past. Rellekka's cliff is an Agility shortcut (the
// shortcuts package), as upstream.
//
// Data (tiles, boxes, ticks, messages) is transcribed
// from world/data/eagle-transport.json to Go literals; no
// verbatim JSON import. Identifier ids resolve from the
// transcribed gameval names through the cache definitions
// installed by SetDefinitions (areas precedent), and the
// boulder's clipped tiles through the collision manager
// installed by SetRegions. Deviations, deliberate:
//   - Upstream throws at init on an unknown gameval name;
//     Go fails closed instead (handlers inert) when the
//     definitions are absent or a name does not resolve,
//     as areas does.
//   - No onRegionLoaded re-clip: Go has no region-loaded
//     hook family (the doors precedent), so the boulder
//     tiles clip at server startup only. AddClipping
//     resolves the region itself, so a later region load
//     decoding over the clip is the only exposure.
//   - The far eyries' own eagles (1491-1493) are
//     multinpcs the cache shows only at an eaglepeak_quest
//     value the Eagles' Peak quest never sends, so — as
//     upstream — a player who has done the quest gets
//     their own owner-only Quick-travel eagles (the Peak's
//     ids) while in a far eyrie.
package eagletransport

import (
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

const (
	overlayUID    = (161 << 16) | 1
	fadeInterface = 174
	fadeScript    = 948
	fadeCycles    = 50

	flightTicks = 4
	caveTicks   = 2

	eaglesPeakQuest = "eagles_peak"

	vineAttribute   = "eagle-transport:vine"
	desertAttribute = "eagle-transport:unblocked-desert"
)

// ArrivedEvent is the "eagle-transport:arrived" notice
// emitted on landing from a flight: the player, the eyrie
// reached ("peak", "desert", "jungle" or "polar") and the
// arrival tile.
type ArrivedEvent struct {
	Player *game.Player
	Eyrie  string
	To     game.Location
}

// DiaryTaskEvent is the "diary:task" payload (desert
// medium: travel to the desert via eagle).
type DiaryTaskEvent struct {
	Player *game.Player
	Diary  string
	Task   string
}

// box is an inclusive tile rectangle on one plane.
type box struct {
	minX, maxX, minY, maxY, z int
}

func (b box) contains(loc game.Location) bool {
	return loc.Z == b.z && loc.X >= b.minX && loc.X <= b.maxX &&
		loc.Y >= b.minY && loc.Y <= b.maxY
}

// The Eagles' Peak eyrie (plane 3, past the stone door):
// eagles in it fly out to the other three.
var (
	peakBox    = box{minX: 2008, maxX: 2034, minY: 4950, maxY: 4976, z: 3}
	peakArrive = game.Location{X: 2022, Y: 4960, Z: 3}
)

// eyrie is one far eyrie: where a flight from the Peak
// lands, its cave in and out, and the tiles its own
// eagles stand on. The Peak eagle's shown id picks the
// eyrie; the far eagle's id flies back to the Peak.
type eyrie struct {
	key       string
	peakEagle string // gameval npc name at the Peak
	eagle     string // gameval npc name in the far eyrie
	arrive    game.Location
	inside    game.Location
	outside   game.Location
	enter     string // gameval loc name, cave in
	exit      string // gameval loc name, cave out
	box       box
	eagles    [][2]int
}

var eyries = []eyrie{
	{
		key: "desert", peakEagle: "eaglepeak_eagle_todesert",
		eagle:   "eaglepeak_eagle_desert",
		arrive:  game.Location{X: 3425, Y: 9569, Z: 0},
		inside:  game.Location{X: 3420, Y: 9562, Z: 0},
		outside: game.Location{X: 3405, Y: 3159, Z: 0},
		enter:   "eaglepeak_cavein_desert",
		exit:    "eaglepeak_desert_cave_exit",
		box:     box{minX: 3412, maxX: 3434, minY: 9556, maxY: 9574, z: 0},
		eagles:  [][2]int{{3422, 9568}, {3428, 9565}},
	},
	{
		key: "jungle", peakEagle: "eaglepeak_eagle_tojungle",
		eagle:   "eaglepeak_eagle_jungle",
		arrive:  game.Location{X: 2520, Y: 9325, Z: 0},
		inside:  game.Location{X: 2525, Y: 9324, Z: 0},
		outside: game.Location{X: 2513, Y: 2926, Z: 0},
		enter:   "eaglepeak_cavein_jungle",
		exit:    "eaglepeak_jungle_cave_entrance",
		box:     box{minX: 2508, maxX: 2532, minY: 9310, maxY: 9330, z: 0},
		eagles:  [][2]int{{2516, 9322}, {2523, 9317}},
	},
	{
		key: "polar", peakEagle: "eaglepeak_eagle_topolar",
		eagle:   "eaglepeak_eagle_polar",
		arrive:  game.Location{X: 2724, Y: 10214, Z: 0},
		inside:  game.Location{X: 2708, Y: 10206, Z: 0},
		outside: game.Location{X: 2744, Y: 3830, Z: 1},
		enter:   "eaglepeak_cavein_ice",
		exit:    "eaglepeak_ice_cave_entrance",
		box:     box{minX: 2698, maxX: 2740, minY: 10196, maxY: 10224, z: 0},
		eagles:  [][2]int{{2727, 10217}, {2730, 10203}},
	},
}

func eyrieByKey(key string) *eyrie {
	for i := range eyries {
		if eyries[i].key == key {
			return &eyries[i]
		}
	}
	return nil
}

// resolvedIDs is the gameval names resolved to cache ids;
// -1 where unresolved (fail-closed).
type resolvedIDs struct {
	peakEagle map[string]int // eyrie key -> npc id
	farEagle  map[string]int // eyrie key -> npc id
	boulder   int
	enter     map[string]int // eyrie key -> loc id
	exit      map[string]int // eyrie key -> loc id
	vine      int            // loc id
	rope      int            // obj id
	guides    []int          // obj ids that guide the vine
	vineVB    int
	desertVB  int
	lasso     int // seq id
}

func unresolvedIDs() resolvedIDs {
	ids := resolvedIDs{
		peakEagle: map[string]int{},
		farEagle:  map[string]int{},
		enter:     map[string]int{},
		exit:      map[string]int{},
		boulder:   -1, vine: -1, rope: -1,
		vineVB: -1, desertVB: -1, lasso: -1,
	}
	for _, e := range eyries {
		ids.peakEagle[e.key] = -1
		ids.farEagle[e.key] = -1
		ids.enter[e.key] = -1
		ids.exit[e.key] = -1
	}
	return ids
}

type sender interface {
	SendVarbit(id, value int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

// fadeSender is the session's mount-with-postScripts form
// (the areas fade precedent); sessions without it get the
// mount-then-script form (charterships).
type fadeSender interface {
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
}

type trip struct{}

type state struct {
	api  *plugins.Api
	emit func(name string, payload any)
	defs *cache.CacheDefinitions

	// Seams (tests set directly; production reads the api).
	tasks     *game.TaskManager
	cycleFn   func() int64
	regions   *game.RegionManager
	spawnNPC  func(id int, loc game.Location, owner *game.Player) *game.NPC
	removeNPC func(npc *game.NPC) bool
	idsFixed  *resolvedIDs // test override

	mu      sync.Mutex
	ids     resolvedIDs
	idsDone bool
	trips   map[*game.Player]*trip
	owned   map[*game.Player][]*game.NPC
	home    map[*game.NPC]string // owned eagle -> eyrie key
}

var shared = &state{
	trips: map[*game.Player]*trip{},
	owned: map[*game.Player][]*game.NPC{},
	home:  map[*game.NPC]string{},
}

// SetDefinitions installs the cache definitions the
// gameval names resolve through. Nil in NoCache mode: the
// handlers fail closed.
func SetDefinitions(defs *cache.CacheDefinitions) { shared.defs = defs }

// SetRegions installs the collision manager the Uzer
// boulder's tiles clip through at server startup.
func SetRegions(regions *game.RegionManager) { shared.regions = regions }

func (s *state) resolveIDs() resolvedIDs {
	if s.idsFixed != nil {
		return *s.idsFixed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idsDone {
		return s.ids
	}
	ids := unresolvedIDs()
	if s.defs == nil {
		return ids
	}
	npc := func(name string, dst *int) {
		if id, ok, err := s.defs.GetNpcId(name); err == nil && ok {
			*dst = id
		}
	}
	loc := func(name string, dst *int) {
		if id, ok, err := s.defs.GetLocId(name); err == nil && ok {
			*dst = id
		}
	}
	obj := func(name string, dst *int) {
		if id, ok, err := s.defs.GetObjId(name); err == nil && ok {
			*dst = id
		}
	}
	for _, e := range eyries {
		peak, far, enter, exit := -1, -1, -1, -1
		npc(e.peakEagle, &peak)
		npc(e.eagle, &far)
		loc(e.enter, &enter)
		loc(e.exit, &exit)
		ids.peakEagle[e.key] = peak
		ids.farEagle[e.key] = far
		ids.enter[e.key] = enter
		ids.exit[e.key] = exit
	}
	npc("eaglepeak_desert_boulder", &ids.boulder)
	loc("eaglepeak_vines_patch", &ids.vine)
	obj("rope", &ids.rope)
	for _, name := range []string{
		"fenk_cane", "thatching_spar_light", "thatching_spar_med",
		"thatching_spar_dense", "hunting_teasing_stick",
	} {
		id := -1
		obj(name, &id)
		if id >= 0 {
			ids.guides = append(ids.guides, id)
		}
	}
	if id, ok, err := s.defs.GetVarbitId("eaglepeak_jungle_vine"); err == nil && ok {
		ids.vineVB = id
	}
	if id, ok, err := s.defs.GetVarbitId("eaglepeak_unblocked_desert"); err == nil && ok {
		ids.desertVB = id
	}
	if id, ok, err := s.defs.GetSeqId("elid_rope_lasso"); err == nil && ok {
		ids.lasso = id
	}
	s.ids, s.idsDone = ids, true
	return ids
}

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *state) questComplete(p *game.Player) bool {
	request := &game.QuestStateRequest{Player: p, Key: eaglesPeakQuest}
	s.emitEvent("quest:is-complete", request)
	return request.Answered && request.Complete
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

// later runs action once, ticks game ticks from now.
func (s *state) later(ticks int, action func()) {
	tasks := s.tasks
	if tasks == nil && s.api != nil {
		tasks = s.api.GetTaskManager()
	}
	if tasks == nil {
		return
	}
	if ticks < 1 {
		ticks = 1
	}
	// Not keyed to the player: the move's teleport
	// listeners must not stop it (magiccarpets precedent).
	tasks.Schedule(game.NewTask(ticks, func(int64) bool {
		action()
		return true
	}))
}

// fade is the screen fading to black (out) or back.
func fade(p *game.Player, out bool) {
	args := []int{0, 0, 0, 255, fadeCycles}
	if out {
		args = []int{0, 255, 0, 0, fadeCycles}
	}
	if p != nil && p.Session != nil {
		if fs, ok := p.Session.(fadeSender); ok {
			scriptArgs := make([]protocol.ScriptArg, len(args))
			for i, arg := range args {
				scriptArgs[i] = protocol.ScriptArgInt(arg)
			}
			fs.MountSubInterfaceWithOptions(overlayUID, fadeInterface, 1,
				protocol.WidgetOpenSubOptions{
					PostScripts: []protocol.WidgetScript{
						{ScriptID: fadeScript, Args: scriptArgs},
					},
				})
			return
		}
	}
	if snd := senderOf(p); snd != nil {
		snd.SendSubInterface(overlayUID, fadeInterface, 1)
		scriptArgs := make([]game.ClientScriptArg, len(args))
		for i, arg := range args {
			scriptArgs[i] = game.ClientScriptInt(arg)
		}
		snd.SendClientScript(fadeScript, scriptArgs...)
	}
}

// connected mirrors World.isPlayerSessionConnected; a bot
// has no network client but its session counts as
// connected upstream, so it does here too.
func connected(p *game.Player) bool {
	return p.IsBot || (p.Session != nil && p.Session.IsOpen())
}

func (s *state) travelling(p *game.Player) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.trips[p] != nil
}

// travel takes the player to tile: the screen fades out,
// the move ticks later, then it fades back. The player
// can't walk off meanwhile. False if already travelling.
func (s *state) travel(p *game.Player, tile game.Location, ticks int, onArrival func()) bool {
	current := &trip{}
	s.mu.Lock()
	if s.trips[p] != nil {
		s.mu.Unlock()
		return false
	}
	s.trips[p] = current
	s.mu.Unlock()
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
		queue.Reset(true)
	}
	fade(p, true)
	s.later(ticks, func() {
		s.mu.Lock()
		stale := s.trips[p] != current
		s.mu.Unlock()
		if stale {
			return
		}
		if !connected(p) || !p.IsRegistered() || p.IsDying() ||
			p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			s.cancelTravel(p)
			return
		}
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		game.MovePlayerTo(p, tile)
		fade(p, false)
		if onArrival != nil {
			onArrival()
		}
		s.later(2, func() {
			s.mu.Lock()
			still := s.trips[p] == current
			s.mu.Unlock()
			if still {
				s.cancelTravel(p)
			}
		})
	})
	return true
}

// cancelTravel invalidates both arrival and fade cleanup
// without releasing the death's movement block.
func (s *state) cancelTravel(p *game.Player) {
	if p == nil {
		return
	}
	s.mu.Lock()
	_, ok := s.trips[p]
	if ok {
		delete(s.trips, p)
	}
	s.mu.Unlock()
	if !ok {
		return
	}
	if snd := senderOf(p); snd != nil {
		snd.CloseSubInterface(overlayUID)
	}
	if !p.IsDying() && p.Skills().CurrentLevel(game.SkillHitpoints) > 0 {
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
	}
}

// messageBox is a statement message box.
func messageBox(p *game.Player, text string) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, text)).
			Add(game.NewEndDialogue(1)))
	}
}

// Plugin is the registered EagleTransport plugin.
var Plugin = plugins.Plugin{
	Name:        "EagleTransport",
	Description: "Eagle transport after Eagles' Peak: flights between the Eagles' Peak eyrie and the desert, jungle and polar eyries, and the routes in on foot.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.api = api
		shared.emit = api.EmitCustomEvent
		api.PersistAttribute(vineAttribute, nil)
		api.PersistAttribute(desertAttribute, false)
		shared.registerEagleScoreboard249(api)
		api.OnPlayerBeforeDeath(func(event *plugins.PlayerBeforeDeathEvent) {
			shared.cancelTravel(event.Player)
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			shared.cancelTravel(event.Player)
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			shared.cancelTravel(event.Player)
			shared.removeEagles(event.Player)
			shared.vineLogout(event.Player)
		})
		api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
			shared.cancelTravel(event.Player)
		})
		api.OnNpcsInteraction(
			[]string{"Desert eagle", "Jungle eagle", "Polar eagle"},
			map[string]plugins.NpcInteractionHandler{
				"Quick-travel": shared.quickTravel,
			})
		api.OnItemOnNpc(shared.ropeOnEagle, nil)
		for i := range eyries {
			e := &eyries[i]
			zone := &plugins.Zone{
				MinX: e.box.minX, MaxX: e.box.maxX,
				MinY: e.box.minY, MaxY: e.box.maxY,
				Levels: []int{e.box.z},
			}
			api.OnZoneEnter(zone, func(event *plugins.ZoneEvent) {
				shared.showEagles(event.Player, e.key)
			})
			api.OnZoneExit(zone, func(event *plugins.ZoneEvent) {
				shared.removeEagles(event.Player)
			})
		}
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			shared.clipBoulder()
		})
		api.OnObjectInteractionNamed("Cave",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": shared.enterCave,
				"Exit":  shared.exitCave,
			})
		for _, name := range []string{"Young vine", "Growing vine", "Tall vine"} {
			api.OnObjectInteractionNamed(name,
				map[string]plugins.ObjectInteractionHandler{
					"Climb": shared.climbVine,
				})
		}
		noted := false
		api.OnItemOnObject(shared.guideVine, &plugins.ItemUseFilter{Noted: &noted})
		api.OnNpcInteraction("Boulder",
			map[string]plugins.NpcInteractionHandler{
				"Push": shared.pushBoulder,
			})
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			shared.tendVine(event.Player)
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			shared.vineLogin(event.Player)
		})
	},
}

func init() { plugins.Register(Plugin) }
