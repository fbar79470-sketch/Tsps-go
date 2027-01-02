// Package magiccarpets is the Go port of MagicCarpets
// (plugins/world/MagicCarpets.plugin.js, 444 lines, +
// world/data/magic-carpets.json transcribed in data.go;
// Phase 105, PHASE105_PLAN.md): Rug Merchants fly riders
// between Shantay Pass / Pollnivneach hubs and the desert
// stations on captured flight paths, with fares and
// discounts. Members content.
package magiccarpets

import (
	"fmt"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const (
	rugMerchant   = "Rug Merchant"
	stationRange  = 8
	coinsID       = 995
	charosAID     = 6465
	carpetItemID  = 5614
	mspeakAmulet  = 4021
	sitAnim       = 2266
	raiseAnim     = 2262
	landAnim      = 2263
	flyingAnim    = 6936
	raiseSound    = 1196
	landSound     = 1195
	hideVarbit    = 1773
	silenceSong   = 147
	carpetJingle  = 132
	sitDelay      = 2
	defaultCycles = 30

	topLevel         = 161
	combatTab        = 76
	magicTab         = 82
	combatInterface  = 593
	sidebuttonScript = 915
	takeoffTab       = 9
	landingTab       = 1

	fareCoins       = 200
	fareCharos      = 100
	fareCheap       = 100
	fareCheapCharos = 75
)

// hiddenTabs: slot -> group restored after the flight.
var hiddenTabs = [][2]int{{77, 320}, {78, 629}, {79, 149}, {80, 387}, {81, 541}, {87, 116}, {88, 216}}

var diaryTasks = map[string]string{
	"shantay-pass>pollnivneach-north": "travel-from-the-shantay-pass-to-pollnivneach-by",
	"shantay-pass>uzer":               "travel-to-uzer-via-magic-carpet",
}

var questConditions = map[string]string{
	"If the player has completed The Golem:":                 "the_golem",
	"If the player has completed Icthlarin's Little Helper:": "ictlharins_little_helper",
	"If the player has completed The Feud:":                  "the_feud",
}

const (
	feudIncomplete = "If the player hasn't completed The Feud:"
	mspeakBankCond = "If the player has a monkeyspeak amulet in their bank:"
	mspeakInvCond  = "If the player has a monkeyspeak amulet in their inventory:"
)

// DiaryCompleteRequest is the "diary:is-complete" query.
type DiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

// DiaryTaskEvent is the "diary:task" payload.
type DiaryTaskEvent struct {
	Player *game.Player
	Diary  string
	Task   string
}

// CheapFlightsRequest is the "rogue-trader:cheap-flights"
// query (unanswered until Rogue Trader lands).
type CheapFlightsRequest struct {
	Player *game.Player
	Cheap  bool
}

type sender interface {
	SendVarbit(id, value int)
	SendInterfaceRemoval()
	CloseSubInterface(targetUID int)
	SendTabInterface(tabID, interfaceID int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendSound(soundID, volume, delay int)
	SendJingle(id, delay int)
	SendPacket(packet []byte)
	SendCameraReset()
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type ride struct {
	player     *game.Player
	from       *station
	route      *route
	started    bool
	sitAt      int // -1 until takeoff tile reached
	flightTick int
	pending    *[2]int
	finished   bool
}

type state struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks *game.TaskManager
	mu    sync.Mutex
	rides map[*game.Player]*ride
}

var shared = &state{rides: map[*game.Player]*ride{}}

func stationByKey(key string) *station {
	for i := range stations {
		if stations[i].key == key {
			return &stations[i]
		}
	}
	return nil
}

func routeByKeys(from, to string) *route {
	for i := range routes {
		if routes[i].from == from && routes[i].to == to {
			return &routes[i]
		}
	}
	return nil
}

func stationOf(npc *game.NPC) *station {
	if npc == nil {
		return nil
	}
	at := npc.Location()
	var nearest *station
	nearestDistance := stationRange + 1
	for i := range stations {
		st := &stations[i]
		d := max(abs(st.takeoff[0]-at.X), abs(st.takeoff[1]-at.Y))
		if d < nearestDistance {
			nearest, nearestDistance = st, d
		}
	}
	return nearest
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (s *state) questComplete(p *game.Player, key string) bool {
	if key == "" {
		return true
	}
	req := &game.QuestStateRequest{Player: p, Key: key}
	if s.emit != nil {
		s.emit("quest:is-complete", req)
	}
	return req.Complete
}

func (s *state) destinations(p *game.Player, st *station) []*station {
	var out []*station
	for _, key := range st.travel {
		dest := stationByKey(key)
		if dest != nil && s.questComplete(p, dest.quest) {
			out = append(out, dest)
		}
	}
	return out
}

func (s *state) fareFor(p *game.Player) int {
	diary := &DiaryCompleteRequest{Player: p, Diary: "desert", Tier: "hard"}
	if s.emit != nil {
		s.emit("diary:is-complete", diary)
	}
	if diary.Complete {
		return 0
	}
	ring := p.Equipment().ItemAt(game.RingSlot).ID() == charosAID
	cheap := &CheapFlightsRequest{Player: p}
	if s.emit != nil {
		s.emit("rogue-trader:cheap-flights", cheap)
	}
	if cheap.Cheap {
		if ring {
			return fareCheapCharos
		}
		return fareCheap
	}
	if ring {
		return fareCharos
	}
	return fareCoins
}

func (s *state) riding(p *game.Player) *ride {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rides[p]
}

func (s *state) depart(p *game.Player, from *station, to string) {
	rt := routeByKeys(from.key, to)
	if rt == nil || s.riding(p) != nil {
		return
	}
	fare := s.fareFor(p)
	if fare > 0 {
		if p.Inventory().GetAmount(coinsID) < fare {
			if snd := senderOf(p); snd != nil {
				snd.SendInterfaceRemoval()
			}
			p.SendMessage(fmt.Sprintf("You need %d coins to travel on a magic carpet.", fare))
			return
		}
		p.Inventory().DeleteNumber(coinsID, fare)
		p.Inventory().RefreshItems()
	}
	r := &ride{player: p, from: from, route: rt, sitAt: -1, flightTick: -1}
	s.mu.Lock()
	s.rides[p] = r
	s.mu.Unlock()
	// Phase 247: a departure counts lifetime.
	p.SetAttribute(flightsAttr247, attr247(p, flightsAttr247)+1)
	p.SetAttribute(coinsSpentAttr247, attr247(p, coinsSpentAttr247)+fare)
	if fare == 0 {
		p.SetAttribute(freeFlightsAttr247,
			attr247(p, freeFlightsAttr247)+1)
	}
	p.SetAttribute(lastFromAttr247, from.key)
	p.SetAttribute(lastToAttr247, to)
	if q := p.MovementQueue(); q != nil {
		q.Reset(true)
		q.SetBlockMovement(true)
	}
	task := game.NewTask(1, func(cycle int64) bool { return s.execute(r) })
	// Not keyed to the player: moveTo's teleport listeners
	// must not stop it (upstream RideTask note).
	if s.tasks != nil {
		s.tasks.Schedule(task)
	} else if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			tm.Schedule(task)
		}
	}
}

func (s *state) openTravelMenu(ev *plugins.NpcInteractionEvent) bool {
	st := stationOf(ev.NPC)
	if st == nil {
		return false
	}
	if s.riding(ev.Player) != nil {
		return true
	}
	fare := s.fareFor(ev.Player)
	title := "Carpet rides are free!"
	if fare > 0 {
		title = fmt.Sprintf("Carpet rides cost %d coins.", fare)
	}
	var pairs []any
	for _, dest := range s.destinations(ev.Player, st) {
		dest := dest
		pairs = append(pairs, dest.label, plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			s.depart(p, st, dest.key)
		}))
	}
	pairs = append(pairs, "Cancel", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
		if snd := senderOf(p); snd != nil {
			snd.SendInterfaceRemoval()
		}
	}))
	if s.api != nil {
		s.api.SendMultiChatboxPrompt(ev.Player, title, pairs...)
	}
	return true
}

func (s *state) answerCondition(ev *plugins.NpcDialogueConditionEvent) *bool {
	if ev.Definition == nil || ev.Definition.Name() != rugMerchant {
		return nil
	}
	st := stationOf(ev.NPC)
	if st != nil && (ev.Text == st.fromCondition || ev.Text == st.atCondition) {
		return plugins.BoolPtr(true)
	}
	for i := range stations {
		if ev.Text == stations[i].fromCondition || ev.Text == stations[i].atCondition {
			return plugins.BoolPtr(false)
		}
	}
	if key, ok := questConditions[ev.Text]; ok {
		return plugins.BoolPtr(s.questComplete(ev.Player, key))
	}
	if ev.Text == feudIncomplete {
		return plugins.BoolPtr(!s.questComplete(ev.Player, "the_feud"))
	}
	if ev.Text == mspeakInvCond {
		return plugins.BoolPtr(ev.Player.Inventory().Contains(mspeakAmulet))
	}
	if ev.Text == mspeakBankCond {
		for tab := 0; tab < game.TotalBankTabs; tab++ {
			if tab == game.BankSearchTabIndex {
				continue
			}
			if b := ev.Player.Bank(tab); b != nil && b.Contains(mspeakAmulet) {
				return plugins.BoolPtr(true)
			}
		}
		return plugins.BoolPtr(false)
	}
	return nil
}

func (s *state) travelLine(payload any) {
	ev, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || ev == nil || ev.DefinitionName != rugMerchant {
		return
	}
	st := stationOf(ev.NPC)
	if st == nil {
		return
	}
	// Upstream reads step.player (the player's line); the Go
	// payload carries it as Text for player lines.
	to, ok := st.talk[ev.Text]
	if !ok {
		return
	}
	p, from := ev.Player, st
	ev.After = func() { s.depart(p, from, to) }
}

func hideTabs(p *game.Player) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	for _, slot := range append([]int{combatTab, magicTab}, func() []int {
		out := []int{}
		for _, t := range hiddenTabs {
			out = append(out, t[0])
		}
		return out
	}()...) {
		snd.CloseSubInterface((topLevel << 16) | slot)
	}
	snd.SendClientScript(sidebuttonScript, game.ClientScriptInt(takeoffTab))
}

func restoreTabs(p *game.Player) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendTabInterface(0, combatInterface)
	snd.SendTabInterface(6, p.Spellbook().InterfaceID())
	for _, t := range hiddenTabs {
		snd.SendTabInterface(t[0], t[1])
	}
	p.Inventory().RefreshItems()
	p.Equipment().RefreshItems()
	snd.SendClientScript(sidebuttonScript, game.ClientScriptInt(landingTab))
}

func setFlying(p *game.Player, flying bool) {
	if flying {
		anims := make([]int, 7)
		for i := range anims {
			anims[i] = flyingAnim
		}
		p.SetRenderAnimations(anims)
		p.SetDisplayedEquipment(map[int]int{game.WeaponSlot: carpetItemID, game.ShieldSlot: -1})
	} else {
		p.SetRenderAnimations(nil)
		p.SetDisplayedEquipment(nil)
	}
}

func camera(p *game.Player, sh shot) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	motion := protocol.CameraMotionRates(sh.rate, sh.rate2, false)
	switch sh.kind {
	case "reset":
		snd.SendCameraReset()
	case "moveto":
		snd.SendCameraMoveTo(sh.x, sh.y, sh.height, motion)
	case "lookat":
		snd.SendCameraLookAt(sh.x, sh.y, sh.height, motion)
	}
}

// stepTowards moves one tile towards tile; false once on it.
func stepTowards(p *game.Player, tile [2]int) bool {
	at := p.Location()
	dx, dy := sign(tile[0]-at.X), sign(tile[1]-at.Y)
	if dx == 0 && dy == 0 {
		return false
	}
	p.SetLocation(game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z})
	p.SetWalkingDirection(game.DirectionFromDeltas(dx, dy))
	if q := p.MovementQueue(); q != nil {
		q.HandleRegionChange()
	}
	return true
}

func sign(n int) int {
	if n > 0 {
		return 1
	}
	if n < 0 {
		return -1
	}
	return 0
}

func (s *state) execute(r *ride) bool {
	if r.finished {
		return true
	}
	if r.player.IsDying() {
		s.abandon(r)
		return true
	}
	if !r.started {
		s.setOff(r)
	} else if r.sitAt < 0 && r.flightTick < 0 {
		s.walk(r)
	}
	if r.sitAt < 0 && r.flightTick < 0 {
		return false
	}
	r.sitAt--
	if r.sitAt > 0 {
		return false
	}
	r.flightTick++
	s.fly(r, r.flightTick)
	return r.finished
}

func (s *state) setOff(r *ride) {
	r.started = true
	if snd := senderOf(r.player); snd != nil {
		snd.SendInterfaceRemoval()
	}
	// Live stops facing the merchant here.
	r.player.SetPositionToFace(nil)
	for _, sh := range r.route.camera {
		if sh.tick < 0 {
			camera(r.player, sh)
		}
	}
	s.walk(r)
}

func (s *state) walk(r *ride) {
	if stepTowards(r.player, r.from.takeoff) && !onTile(r.player, r.from.takeoff) {
		return
	}
	if snd := senderOf(r.player); snd != nil {
		snd.SendPacket(protocol.EncodePlaySong(silenceSong, protocol.SongFadeDefaults))
		snd.SendJingle(carpetJingle, 0)
	}
	r.sitAt = sitDelay + 1
}

func onTile(p *game.Player, tile [2]int) bool {
	at := p.Location()
	return at.X == tile[0] && at.Y == tile[1]
}

var cardinalDirections = map[int]int{1024: 0, 1536: 1, 0: 2, 512: 3}

func (s *state) fly(r *ride, tick int) {
	p, rt := r.player, r.route
	snd := senderOf(p)
	if r.pending != nil {
		p.SetForceMovement(nil)
		at := p.Location()
		game.MovePlayerTo(p, game.Location{X: r.pending[0], Y: r.pending[1], Z: at.Z})
		r.pending = nil
	}
	if tick == 0 {
		p.PerformAnimation(sitAnim, 0)
		if len(rt.steps) > 0 {
			first := rt.steps[0]
			face := game.Location{X: first.x, Y: first.y, Z: p.Location().Z}
			p.SetPositionToFace(&face)
		}
		hideTabs(p)
	} else if tick == 1 {
		if snd != nil {
			snd.SendVarbit(hideVarbit, 1)
		}
		p.PerformAnimation(raiseAnim, 0)
		setFlying(p, true)
		if snd != nil {
			snd.SendSound(raiseSound, 1, 0)
		}
	}
	for _, st := range rt.steps {
		if st.tick == tick {
			s.move(r, st)
		}
	}
	for _, sh := range rt.camera {
		if sh.tick == tick {
			camera(p, sh)
		}
	}
	if tick == rt.land {
		p.PerformAnimation(landAnim, 0)
		if snd != nil {
			snd.SendSound(landSound, 1, 0)
		}
	} else if tick == rt.land+1 {
		if snd != nil {
			snd.SendVarbit(hideVarbit, 0)
		}
		p.PerformAnimation(game.ResetAnimationID, 0)
		setFlying(p, false)
		stepTowards(p, rt.walkOff)
		restoreTabs(p)
	} else if tick == rt.land+2 {
		s.arrive(r)
	}
}

func (s *state) move(r *ride, st step) {
	p := r.player
	at := p.Location()
	cycles := st.cycles
	if cycles == 0 {
		cycles = defaultCycles
	}
	dir, ok := cardinalDirections[st.angle]
	if !ok {
		dir = st.angle
	}
	p.SetForceMovement(&game.ForceMovement{
		Start:        at,
		Delta:        game.Location{X: st.x - at.X, Y: st.y - at.Y},
		Speed:        0,
		ReverseSpeed: cycles,
		Direction:    dir,
		Animation:    -1,
	})
	r.pending = &[2]int{st.x, st.y}
}

func (s *state) abandon(r *ride) {
	if r.finished {
		return
	}
	p, snd := r.player, senderOf(r.player)
	r.pending = nil
	p.SetForceMovement(nil)
	if r.flightTick >= 1 && r.flightTick <= r.route.land {
		if snd != nil {
			snd.SendVarbit(hideVarbit, 0)
		}
		setFlying(p, false)
	}
	if r.flightTick >= 0 && r.flightTick <= r.route.land {
		restoreTabs(p)
	}
	if snd != nil {
		snd.SendCameraReset()
	}
	s.finish(r, false)
}

func (s *state) fastForward(r *ride) {
	if r.finished {
		return
	}
	if r.player.IsDying() {
		s.abandon(r)
		return
	}
	p := r.player
	p.SetForceMovement(nil)
	if r.flightTick >= 1 {
		setFlying(p, false)
	}
	at := p.Location()
	p.SetLocation(game.Location{X: r.route.walkOff[0], Y: r.route.walkOff[1], Z: at.Z})
	s.arrive(r)
}

func (s *state) arrive(r *ride) {
	if task, ok := diaryTasks[r.route.from+">"+r.route.to]; ok && s.emit != nil {
		s.emit("diary:task", &DiaryTaskEvent{Player: r.player, Diary: "desert", Task: task})
	}
	s.finish(r, true)
}

func (s *state) finish(r *ride, free bool) {
	if r.finished {
		return
	}
	r.finished = true
	s.mu.Lock()
	if s.rides[r.player] == r {
		delete(s.rides, r.player)
	}
	s.mu.Unlock()
	if free {
		if q := r.player.MovementQueue(); q != nil {
			q.SetBlockMovement(false)
		}
	}
}

// Plugin is the registered MagicCarpets plugin value.
var Plugin = plugins.Plugin{
	Name:        "MagicCarpets",
	Description: "Rug Merchants fly riders by magic carpet between Shantay Pass, Pollnivneach and other desert stations, with fares, discounts and captured flight paths.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.api = api
		shared.emit = api.EmitCustomEvent
		api.OnNpcInteraction(rugMerchant, map[string]plugins.NpcInteractionHandler{
			"Travel": shared.openTravelMenu,
		})
		api.OnNpcDialogueCondition(shared.answerCondition)
		api.OnCustomEvent("npc-dialogue:line", shared.travelLine)
		api.OnCanTeleport(func(ev *plugins.CanTeleportEvent) {
			if shared.riding(ev.Player) != nil {
				ev.Allow = plugins.BoolPtr(false)
			}
		})
		api.OnPlayerLogout(func(ev *plugins.PlayerLogoutEvent) {
			if r := shared.riding(ev.Player); r != nil {
				shared.fastForward(r)
			}
		})
		shared.registerCarpetScoreboard247(api)
	},
}

func init() { plugins.Register(Plugin) }
