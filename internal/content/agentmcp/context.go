package agentmcp

// Context: the Go port of Context.AgentMcp.js. It owns the seams
// cmd/server installs, the per-player send tracking (fed by the
// session recorder), packet injection through the player's turn
// queue, status/settle, the nearby() scene snapshot, and the
// helpers the tool files share (nearest, npcClick, items,
// clicks/clickEach, requirement state, door/clip adapters).
//
// Every read or write of live player/world state happens on the
// engine tick goroutine through the marshal queue; HTTP handler
// goroutines only enqueue closures and poll the world cycle.

import (
	"fmt"
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Seams are the live-server dependencies cmd/server installs via
// SetSeams (agentmcpwiring.go). Any field may be nil in tests;
// tools degrade with useful errors instead of panicking.
type Seams struct {
	World       *game.World
	LoginDeps   *session.LoginDeps
	WorldPort   session.WorldPort
	TickMs      int
	Revision    int
	GroundItems *game.GroundItemManager
	Store       *definition.Store
	Defs        *cache.CacheDefinitions
	Prompts     *game.MultiChatboxPrompt
	Shops       *game.ShopManager
	Transports  *TransportIndex
	LocSizes    *LocSizes

	// Phase 71a (Edit* + Cache): the region-replacement manager
	// terrain commits register with, and the native (unwrapped)
	// cache region source base/cache terrain bytes read through.
	Replacements *game.MapRegionReplacementManager
	Regions      game.RegionDataSource
}

type runtime struct {
	seams Seams
	queue *marshalQueue
	api   *plugins.Api

	mu       sync.Mutex
	tracked  map[*game.Player]*tracked
	headless map[string]*session.Connection

	rightsMu sync.RWMutex
	rights   map[*game.Player]int

	tripsMu sync.Mutex
	trips   map[string]*tripState

	clans *clanRegistry

	// Load-tool registry (Load.AgentMcp.js module-scope Map):
	// username -> spawn spec. Entries are added/removed from
	// HTTP goroutines and pruned on the tick; player pointers
	// are only dereferenced on the tick goroutine.
	loadMu      sync.Mutex
	loadPlayers map[string]*loadEntry
	loadRand    *rand.Rand
}

var rt = &runtime{
	queue:       newMarshalQueue(),
	tracked:     map[*game.Player]*tracked{},
	headless:    map[string]*session.Connection{},
	rights:      map[*game.Player]int{},
	trips:       map[string]*tripState{},
	clans:       newClanRegistry(),
	loadPlayers: map[string]*loadEntry{},
	loadRand:    rand.New(rand.NewSource(time.Now().UnixNano())),
}

// SetSeams installs the live-server dependencies. Called once
// from cmd/server buildServer before the engine starts.
func SetSeams(s Seams) { rt.seams = s }

// TickStart returns the WorldHooks.TickStart hook that drains
// marshaled tool work at the head of every engine tick and
// steps the load-player wander (Load.AgentMcp.js's tick-rate
// interval).
func TickStart() func(cycle int64) {
	return func(int64) {
		rt.queue.drain()
		rt.wanderStep()
	}
}

func (r *runtime) cycle() int64 {
	if r.seams.World == nil {
		return 0
	}
	return r.seams.World.ProcessCycle()
}

func (r *runtime) onTick(fn func()) error { return r.queue.run(fn) }

func (r *runtime) onTickErr(fn func() error) error { return r.queue.runErr(fn) }

type tickResult[T any] struct {
	value T
	err   error
}

func valueOnTick[T any](fn func() (T, error)) (T, error) {
	res, err := runValue(rt.queue, func() tickResult[T] {
		v, e := fn()
		return tickResult[T]{value: v, err: e}
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return res.value, res.err
}

// ---------- tracked send state ----------

type graphicEntry struct {
	ID int `json:"id"`
	X  int `json:"x"`
	Y  int `json:"y"`
	Z  int `json:"z"`
}

type tracked struct {
	mu          sync.Mutex
	installed   bool
	messages    []string
	varbits     map[int]int
	varps       map[int]int
	interfaces  []string
	graphics    []graphicEntry
	widgetTexts map[int]string
}

func (r *runtime) trackedFor(p *game.Player) *tracked {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.tracked[p]
	if t == nil {
		t = &tracked{
			varbits:     map[int]int{},
			varps:       map[int]int{},
			widgetTexts: map[int]string{},
		}
		r.tracked[p] = t
	}
	return t
}

func pushCapped[T any](s []T, v T, cap int) []T {
	s = append(s, v)
	if len(s) > cap {
		s = append([]T(nil), s[len(s)-cap:]...)
	}
	return s
}

func concreteSession(p *game.Player) *session.Session {
	if p == nil || p.Session == nil {
		return nil
	}
	if s, ok := p.Session.(*session.Session); ok {
		return s
	}
	return nil
}

// installRecorder hooks the session send recorder into the
// player's tracked state (TS installTracking). Idempotent; a
// player without a concrete session (bots, tests) is skipped.
func (r *runtime) installRecorder(p *game.Player) {
	t := r.trackedFor(p)
	t.mu.Lock()
	installed := t.installed
	t.mu.Unlock()
	if installed {
		return
	}
	sess := concreteSession(p)
	if sess == nil {
		return
	}
	sess.SetRecorder(&session.SendRecorder{
		OnMessage: func(text string) {
			t.mu.Lock()
			t.messages = pushCapped(t.messages, text, 100)
			t.mu.Unlock()
		},
		OnVarp: func(id, value int) {
			t.mu.Lock()
			t.varps[id] = value
			t.mu.Unlock()
		},
		OnVarbit: func(id, value int) {
			t.mu.Lock()
			t.varbits[id] = value
			t.mu.Unlock()
		},
		OnString: func(text string, uid int) {
			t.mu.Lock()
			t.widgetTexts[uid] = text
			t.mu.Unlock()
		},
		OnGraphic: func(id, x, y, z int) {
			t.mu.Lock()
			t.graphics = pushCapped(t.graphics, graphicEntry{ID: id, X: x, Y: y, Z: z}, 100)
			t.mu.Unlock()
		},
		OnInterface: func(event string) {
			t.mu.Lock()
			t.interfaces = pushCapped(t.interfaces, event, 100)
			t.mu.Unlock()
		},
	})
	t.mu.Lock()
	t.installed = true
	t.mu.Unlock()
}

func (r *runtime) takeMessages(p *game.Player) []string {
	t := r.trackedFor(p)
	t.mu.Lock()
	defer t.mu.Unlock()
	out := t.messages
	t.messages = nil
	if out == nil {
		out = []string{}
	}
	return out
}

func (r *runtime) drainClient(p *game.Player) map[string]any {
	t := r.trackedFor(p)
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[string]any{}
	if len(t.varbits) > 0 {
		m := make(map[string]int, len(t.varbits))
		for k, v := range t.varbits {
			m[fmt.Sprint(k)] = v
		}
		out["varbits"] = m
		t.varbits = map[int]int{}
	}
	if len(t.varps) > 0 {
		m := make(map[string]int, len(t.varps))
		for k, v := range t.varps {
			m[fmt.Sprint(k)] = v
		}
		out["varps"] = m
		t.varps = map[int]int{}
	}
	if len(t.interfaces) > 0 {
		out["interfaces"] = t.interfaces
		t.interfaces = nil
	}
	if len(t.graphics) > 0 {
		out["graphics"] = t.graphics
		t.graphics = nil
	}
	return out
}

func (r *runtime) widgetText(p *game.Player, uid int) (string, bool) {
	t := r.trackedFor(p)
	t.mu.Lock()
	defer t.mu.Unlock()
	s, ok := t.widgetTexts[uid]
	return s, ok
}

// ---------- player lookup / injection ----------

func normalizeName(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "_", " "))
}

// findPlayer resolves a username to an online player (TS find):
// case-insensitive, underscores read as spaces, matched against
// the account name and the display name. Installs send tracking
// on first sight, like TS.
func (r *runtime) findPlayer(username string) (*game.Player, error) {
	if r.seams.World == nil {
		return nil, fmt.Errorf("%s is not online", username)
	}
	want := normalizeName(username)
	for _, p := range r.seams.World.Players().All() {
		if p == nil {
			continue
		}
		if normalizeName(p.Username) == want || normalizeName(p.GetDisplayName()) == want {
			r.installRecorder(p)
			return p, nil
		}
	}
	return nil, fmt.Errorf("%s is not online", username)
}

func (r *runtime) findPlayerOrNil(username string) *game.Player {
	p, _ := r.findPlayer(username)
	return p
}

// sendPackets injects packets as if the player's client sent
// them: turn packets through the same queue Connection.Dispatch
// feeds, logout through the world's logout queue (TS sendAll).
func (r *runtime) sendPackets(p *game.Player, pkts []protocol.Packet) error {
	if p == nil || p.IsBot || p.Session == nil || !p.Session.IsOpen() {
		name := ""
		if p != nil {
			name = p.Username
		}
		return fmt.Errorf("%s has no client connection (bots cannot be driven)", name)
	}
	for _, pkt := range pkts {
		if pkt.Opcode == protocol.ClientLogout {
			r.seams.World.QueueLogout(p.GetIndex())
			continue
		}
		if !p.QueueTurnPacket(game.TurnPacket{Opcode: pkt.Opcode, Payload: pkt.Payload}) {
			return fmt.Errorf("%s has no client connection (bots cannot be driven)", p.Username)
		}
	}
	return nil
}

func (r *runtime) sendOne(p *game.Player, pkt protocol.Packet, echo map[string]any) (map[string]any, error) {
	if err := r.sendPackets(p, []protocol.Packet{pkt}); err != nil {
		return nil, err
	}
	return map[string]any{"sent": echo}, nil
}

// ---------- status / settle ----------

func tileOf(loc game.Location) Tile { return Tile{X: loc.X, Y: loc.Y, Z: loc.Z} }

func locOf(t Tile) game.Location { return game.Location{X: t.X, Y: t.Y, Z: t.Z} }

func (r *runtime) activity(p *game.Player) []string {
	busy := []string{}
	if mq := p.MovementQueue(); mq != nil {
		if mq.HasPendingWork() {
			busy = append(busy, "moving")
		}
		if mq.WalkToPending() {
			busy = append(busy, "walking to interact")
		}
	}
	if c := p.GetCombat(); c != nil && c.HasPendingWork() {
		busy = append(busy, "combat")
	}
	if _, cyc, ok := p.LastAnimation(); ok && r.cycle()-cyc <= 5 {
		busy = append(busy, "animating")
	}
	return busy
}

func (r *runtime) waitingOn(p *game.Player) string {
	if dm := p.GetDialogueManager(); dm != nil && dm.IsActive() {
		return "dialogue"
	}
	if r.seams.Prompts != nil {
		if _, _, ok := r.seams.Prompts.GetPending(p); ok {
			return "dialogue"
		}
	}
	if p.GetInterfaceId() > 0 {
		return "interface"
	}
	return ""
}

func (r *runtime) areaMap(p *game.Player) any {
	if r.seams.World == nil || r.seams.World.Areas() == nil {
		return nil
	}
	a := r.seams.World.Areas().Get(p.Location())
	if a == nil {
		return nil
	}
	var plugin any
	if name := a.PluginName(); name != "" {
		plugin = name
	}
	return map[string]any{
		"name":    a.GetName(),
		"plugin":  plugin,
		"private": p.PrivateArea() != nil,
	}
}

// statusMap builds the TS status() shape. Tick goroutine only:
// it reads live player state and drains tracked sends.
func (r *runtime) statusMap(p *game.Player) map[string]any {
	loc := p.Location()
	var open any
	if w := r.waitingOn(p); w != "" {
		open = w
	}
	blocked := false
	if mq := p.MovementQueue(); mq != nil {
		blocked = mq.IsMovementBlocked()
	}
	return map[string]any{
		"x":               loc.X,
		"y":               loc.Y,
		"z":               loc.Z,
		"hitpoints":       p.Skills().CurrentLevel(game.SkillHitpoints),
		"movementBlocked": blocked,
		"busy":            r.activity(p),
		"open":            open,
		"area":            r.areaMap(p),
		"messages":        r.takeMessages(p),
		"client":          r.drainClient(p),
	}
}

func mergeStatus(base, status map[string]any) map[string]any {
	for k, v := range status {
		base[k] = v
	}
	return base
}

func (r *runtime) statusOf(username string) (map[string]any, error) {
	return valueOnTick(func() (map[string]any, error) {
		p, err := r.findPlayer(username)
		if err != nil {
			return nil, err
		}
		return r.statusMap(p), nil
	})
}

type settleSnap struct {
	pos     Tile
	waiting string
	busy    []string
}

// settle ports Context settle(): wait until the player arrives
// at target (x/y only), a dialogue/interface opens, the player
// is idle for 2 ticks, or maxTicks pass.
func (r *runtime) settle(username string, maxTicks int, target *Tile) (map[string]any, error) {
	if maxTicks < 1 {
		maxTicks = 1
	}
	idle := 0
	var prev Tile
	havePrev := false
	// Status (which drains tracked messages) is built only at
	// return points, as in TS: intermediate polls must not
	// swallow messages that arrive mid-settle.
	finish := func(result string, ticks int) (map[string]any, error) {
		status, err := r.statusOf(username)
		if err != nil {
			return nil, err
		}
		return mergeStatus(map[string]any{"result": result, "ticks": ticks}, status), nil
	}
	for ticks := 1; ticks <= maxTicks; ticks++ {
		sleepTicks(r.cycle, 1)
		snap, err := valueOnTick(func() (settleSnap, error) {
			p, err := r.findPlayer(username)
			if err != nil {
				return settleSnap{}, err
			}
			return settleSnap{
				pos:     tileOf(p.Location()),
				waiting: r.waitingOn(p),
				busy:    r.activity(p),
			}, nil
		})
		if err != nil {
			return nil, err
		}
		if target != nil && snap.pos.X == target.X && snap.pos.Y == target.Y {
			return finish("arrived", ticks)
		}
		if snap.waiting != "" {
			return finish(snap.waiting, ticks)
		}
		moved := havePrev && snap.pos != prev
		if moved || len(snap.busy) > 0 {
			idle = 0
		} else {
			idle++
		}
		prev = snap.pos
		havePrev = true
		if idle >= 2 {
			result := "idle"
			if target != nil {
				result = "stuck"
			}
			return finish(result, ticks)
		}
	}
	return finish("timeout", maxTicks)
}

// ---------- definitions helpers ----------

func (r *runtime) itemName(id int) string {
	if r.seams.Store == nil {
		return ""
	}
	return r.seams.Store.Item(id).Name()
}

func (r *runtime) npcDefFor(p *game.Player, id int) *definition.NpcDefinition {
	if r.seams.Store == nil {
		return nil
	}
	if d, ok := r.seams.Store.NPCForPlayer(id, concreteSession(p)); ok && d != nil {
		return d
	}
	return r.seams.Store.NPC(id)
}

func (r *runtime) objDefFor(p *game.Player, id int) *definition.ObjectDefinition {
	if r.seams.Store == nil {
		return nil
	}
	if d, ok := r.seams.Store.ObjectForPlayer(id, concreteSession(p)); ok && d != nil {
		return d
	}
	d, _ := r.seams.Store.Object(id)
	return d
}

func filterNonEmpty(in []string) []string {
	out := []string{}
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// ---------- nearby ----------

type nearbyNPC struct {
	Index       int
	ID          int
	Name        string
	Hitpoints   int
	MaxHP       int
	CombatLevel int
	Interacting int
	Animation   any
	AnimTick    int64
	Chat        any
	ChatTick    int64
	Options     []string
	RawActions  []string
	X, Y, Z     int
	npc         *game.NPC
}

func (n *nearbyNPC) out() map[string]any {
	return map[string]any{
		"index":            n.Index,
		"id":               n.ID,
		"name":             n.Name,
		"hitpoints":        n.Hitpoints,
		"maxHitpoints":     n.MaxHP,
		"headIcon":         -1,
		"combatLevel":      n.CombatLevel,
		"interactingIndex": n.Interacting,
		"animation":        n.Animation,
		"animationTick":    n.AnimTick,
		"chat":             n.Chat,
		"chatTick":         n.ChatTick,
		"options":          n.Options,
		"x":                n.X,
		"y":                n.Y,
		"z":                n.Z,
	}
}

type nearbyObj struct {
	ID        int
	DisplayID int
	Name      string
	Options   []string
	Type      int
	X, Y, Z   int
	SpawnedBy string
}

func (o *nearbyObj) out() map[string]any {
	m := map[string]any{
		"id":        o.ID,
		"displayId": o.DisplayID,
		"name":      o.Name,
		"options":   o.Options,
		"type":      o.Type,
		"x":         o.X,
		"y":         o.Y,
		"z":         o.Z,
	}
	if o.SpawnedBy != "" {
		m["spawnedBy"] = o.SpawnedBy
	}
	return m
}

type nearbyGround struct {
	ID      int
	Name    string
	Amount  int
	X, Y, Z int
	StackID int32
}

func (g *nearbyGround) out() map[string]any {
	return map[string]any{
		"id":     g.ID,
		"name":   g.Name,
		"amount": g.Amount,
		"x":      g.X,
		"y":      g.Y,
		"z":      g.Z,
	}
}

type nearbyResult struct {
	NPCs    []*nearbyNPC
	Objects []*nearbyObj
	Ground  []*nearbyGround
}

func (n *nearbyResult) npcMaps() []map[string]any {
	out := []map[string]any{}
	for _, e := range n.NPCs {
		out = append(out, e.out())
	}
	return out
}

func (n *nearbyResult) objMaps() []map[string]any {
	out := []map[string]any{}
	for _, e := range n.Objects {
		out = append(out, e.out())
	}
	return out
}

func (n *nearbyResult) groundMaps() []map[string]any {
	out := []map[string]any{}
	for _, e := range n.Ground {
		out = append(out, e.out())
	}
	return out
}

// nearby ports Context nearby(): a Chebyshev-square scene
// snapshot with the boat-deck dual space (deck tiles plus the
// world tiles under the boat). Tick goroutine only.
func (r *runtime) nearby(p *game.Player, radius int) *nearbyResult {
	res := &nearbyResult{}
	here := tileOf(p.Location())
	pa := p.PrivateArea()
	bm := r.seams.World.BoatManager()
	isDeck := false
	var viewed *game.PrivateArea
	root := here
	if pa != nil {
		if bm != nil && bm.GetBoatAboard(&p.Mobile) != nil && pa.CountsAsMainWorld() {
			isDeck = true
			root = tileOf(bm.RootLocation(&p.Mobile))
		}
		if !pa.CountsAsMainWorld() {
			viewed = pa
		}
	}

	// NPCs, deduped by index (deck pass overwrites).
	npcOrder := []int{}
	npcByIndex := map[int]*nearbyNPC{}
	gatherNPCs := func(center Tile) {
		for _, n := range r.seams.World.NPCs().All() {
			if n == nil {
				continue
			}
			t := tileOf(n.Location())
			if t.Z != center.Z || t.Chebyshev(center) > radius {
				continue
			}
			if n.IsOwnerOnly() && n.Owner() != p {
				continue
			}
			e := r.buildNPCEntry(p, n)
			if _, seen := npcByIndex[e.Index]; !seen {
				npcOrder = append(npcOrder, e.Index)
			}
			npcByIndex[e.Index] = e
		}
	}
	gatherNPCs(root)
	if isDeck {
		gatherNPCs(here)
	}
	for _, idx := range npcOrder {
		res.NPCs = append(res.NPCs, npcByIndex[idx])
	}

	// Objects, keyed x,y,z,type (later writes win).
	objOrder := []string{}
	objByKey := map[string]*nearbyObj{}
	addObject := func(obj *game.GameObject, deckObj, viewedObj bool) {
		if obj == nil || obj.ID() < 0 {
			return
		}
		t := tileOf(obj.Location())
		def := r.objDefFor(p, obj.ID())
		displayID := obj.ID()
		name := ""
		options := []string{}
		if def != nil {
			displayID = def.ID()
			name = def.Name()
			options = filterNonEmpty(def.Actions())
		}
		if len(options) == 0 && !deckObj && !viewedObj && (name == "" || name == "null") {
			return
		}
		key := fmt.Sprintf("%d,%d,%d,%d", t.X, t.Y, t.Z, obj.Type())
		if _, seen := objByKey[key]; !seen {
			objOrder = append(objOrder, key)
		}
		objByKey[key] = &nearbyObj{
			ID: obj.ID(), DisplayID: displayID, Name: name,
			Options: options, Type: obj.Type(),
			X: t.X, Y: t.Y, Z: t.Z, SpawnedBy: obj.SpawnedBy(),
		}
	}
	if reg := r.seams.World.GameObjects(); reg != nil {
		for dx := -radius; dx <= radius; dx++ {
			for dy := -radius; dy <= radius; dy++ {
				t := Tile{X: root.X + dx, Y: root.Y + dy, Z: root.Z}
				for _, o := range reg.ObjectsAtTile(locOf(t)) {
					addObject(o, false, false)
				}
			}
		}
		for _, o := range reg.OwnerObjectsInScene(p, root.X-64, root.Y-64, 128) {
			t := tileOf(o.Location())
			if t.Z == root.Z && t.Chebyshev(root) <= radius {
				addObject(o, false, false)
			}
		}
		if pa != nil && (isDeck || viewed != nil) {
			for _, o := range pa.GetObjects() {
				t := tileOf(o.Location())
				if t.Z == here.Z && t.Chebyshev(here) <= radius {
					addObject(o, isDeck, viewed != nil)
				}
			}
			for dx := -radius; dx <= radius; dx++ {
				for dy := -radius; dy <= radius; dy++ {
					t := Tile{X: here.X + dx, Y: here.Y + dy, Z: here.Z}
					for _, o := range pa.GetTemplateObjects(locOf(t)) {
						addObject(o, isDeck, viewed != nil)
					}
				}
			}
		}
		// Removed map objects must not resurface.
		for _, o := range reg.RemovedObjects() {
			if o.PrivateArea() != nil && o.PrivateArea() != pa {
				continue
			}
			t := tileOf(o.Location())
			key := fmt.Sprintf("%d,%d,%d,%d", t.X, t.Y, t.Z, o.Type())
			if e, ok := objByKey[key]; ok && e.ID == o.ID() {
				delete(objByKey, key)
			}
		}
	}
	for _, key := range objOrder {
		if e, ok := objByKey[key]; ok {
			res.Objects = append(res.Objects, e)
		}
	}

	// Ground items, deduped by id@tile (last amount wins).
	if gm := r.seams.GroundItems; gm != nil {
		groundOrder := []string{}
		groundByKey := map[string]*nearbyGround{}
		for _, it := range gm.Items() {
			t := tileOf(it.Position)
			nearRoot := t.Z == root.Z && t.Chebyshev(root) <= radius
			nearHere := isDeck && t.Z == here.Z && t.Chebyshev(here) <= radius
			if !nearRoot && !nearHere {
				continue
			}
			if !gm.CanSee(p, it, false) {
				continue
			}
			key := fmt.Sprintf("%d@%d,%d,%d", it.ItemID, t.X, t.Y, t.Z)
			if _, seen := groundByKey[key]; !seen {
				groundOrder = append(groundOrder, key)
			}
			groundByKey[key] = &nearbyGround{
				ID: it.ItemID, Name: r.itemName(it.ItemID), Amount: it.Amount,
				X: t.X, Y: t.Y, Z: t.Z, StackID: int32(it.ID()),
			}
		}
		for _, key := range groundOrder {
			res.Ground = append(res.Ground, groundByKey[key])
		}
	}
	return res
}

func (r *runtime) buildNPCEntry(p *game.Player, n *game.NPC) *nearbyNPC {
	def := r.npcDefFor(p, n.ID)
	name := ""
	raw := []string{}
	maxHP := 0
	combatLevel := 0
	if def != nil {
		name = def.Name()
		raw = def.Actions()
		maxHP = def.Hitpoints()
		combatLevel = def.CombatLevel()
	}
	if maxHP == 0 {
		maxHP = n.Definition().Hitpoints()
	}
	var anim any
	animTick := r.cycle()
	if id, cyc, ok := n.LastAnimation(); ok {
		anim = id
		animTick = cyc
	}
	var chat any
	chatTick := r.cycle()
	if txt, cyc, ok := n.LastForceChat(); ok {
		chat = txt
		chatTick = cyc
	}
	t := tileOf(n.Location())
	return &nearbyNPC{
		Index: n.GetIndex(), ID: n.ID, Name: name,
		Hitpoints: n.Hitpoints, MaxHP: maxHP, CombatLevel: combatLevel,
		Interacting: n.InteractionIndex(),
		Animation:   anim, AnimTick: animTick, Chat: chat, ChatTick: chatTick,
		Options: filterNonEmpty(raw), RawActions: raw,
		X: t.X, Y: t.Y, Z: t.Z, npc: n,
	}
}

// ---------- nearest / clicks ----------

type nearestHit struct {
	Kind   string // "npc" | "object" | "ground item"
	NPC    *nearbyNPC
	Object *nearbyObj
	Ground *nearbyGround
}

// nearest ports Context nearest(): NPCs, then objects, then
// ground items; name is a case-insensitive exact match, option
// filters (ground items exempt); closest by Chebyshev wins.
func (r *runtime) nearest(p *game.Player, target, option string, radius int) (*nearestHit, error) {
	nb := r.nearby(p, radius)
	here := tileOf(p.Location())
	type cand struct {
		hit  *nearestHit
		dist int
	}
	var cands []cand
	nameMatched := false
	var matchedOptions []string
	var allNames []string
	hasOption := func(opts []string) bool {
		if option == "" {
			return true
		}
		for _, o := range opts {
			if strings.EqualFold(o, option) {
				return true
			}
		}
		return false
	}
	for _, n := range nb.NPCs {
		allNames = append(allNames, n.Name)
		if !strings.EqualFold(n.Name, target) {
			continue
		}
		nameMatched = true
		matchedOptions = append(matchedOptions, n.Options...)
		if hasOption(n.Options) {
			cands = append(cands, cand{&nearestHit{Kind: "npc", NPC: n}, Tile{X: n.X, Y: n.Y}.Chebyshev(here)})
		}
	}
	for _, o := range nb.Objects {
		allNames = append(allNames, o.Name)
		if !strings.EqualFold(o.Name, target) {
			continue
		}
		nameMatched = true
		matchedOptions = append(matchedOptions, o.Options...)
		if hasOption(o.Options) {
			cands = append(cands, cand{&nearestHit{Kind: "object", Object: o}, Tile{X: o.X, Y: o.Y}.Chebyshev(here)})
		}
	}
	for _, g := range nb.Ground {
		allNames = append(allNames, g.Name)
		if !strings.EqualFold(g.Name, target) {
			continue
		}
		nameMatched = true
		cands = append(cands, cand{&nearestHit{Kind: "ground item", Ground: g}, Tile{X: g.X, Y: g.Y}.Chebyshev(here)})
	}
	if len(cands) == 0 {
		if nameMatched && option != "" {
			return nil, fmt.Errorf("No nearby %q has a %q option; options: %s",
				target, option, strings.Join(dedupeStrings(matchedOptions), ", "))
		}
		return nil, fmt.Errorf("Nothing named %q within %d tiles; nearby: %s",
			target, radius, strings.Join(dedupeStrings(allNames), ", "))
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].dist < cands[j].dist })
	return cands[0].hit, nil
}

// npcClick builds the NPC option packet for a nearby NPC: the
// click type is the 1-based index of the option in the raw
// action slots (TS npcClick).
func (r *runtime) npcClick(n *nearbyNPC, option string) (protocol.Packet, map[string]any, error) {
	clickType := 0
	for i, a := range n.RawActions {
		if a != "" && strings.EqualFold(a, option) {
			clickType = i + 1
			break
		}
	}
	if clickType == 0 {
		return protocol.Packet{}, nil, fmt.Errorf("NPC has no %q option; options: %s",
			option, strings.Join(filterNonEmpty(n.RawActions), ", "))
	}
	pkt, err := buildNpcOptionPacket(n.Index, clickType, 0)
	if err != nil {
		return protocol.Packet{}, nil, err
	}
	return pkt, map[string]any{"type": "npc_option", "index": n.Index, "clickType": clickType}, nil
}

// canonicalOption returns the definition's own casing of an
// option (TS object clicks send the canonical action string).
func canonicalOption(opts []string, option string) string {
	for _, o := range opts {
		if strings.EqualFold(o, option) {
			return o
		}
	}
	return option
}

// ---------- items ----------

func (r *runtime) itemsOf(items []game.Item) []map[string]any {
	out := []map[string]any{}
	for slot, it := range items {
		if it.IsValid() {
			out = append(out, map[string]any{
				"slot": slot, "id": it.ID(), "name": r.itemName(it.ID()), "amount": it.Amount(),
			})
		}
	}
	return out
}

func (r *runtime) inventorySlot(p *game.Player, name string, exceptSlot int) (int, game.Item, error) {
	items := p.Inventory().Items()
	var names []string
	for slot, it := range items {
		if !it.IsValid() {
			continue
		}
		n := r.itemName(it.ID())
		names = append(names, n)
		if slot != exceptSlot && strings.EqualFold(n, name) {
			return slot, it, nil
		}
	}
	have := strings.Join(names, ", ")
	if have == "" {
		have = "nothing"
	}
	return 0, game.Item{}, fmt.Errorf("No %q in inventory; have: %s", name, have)
}

func byNameError(name, where string, names []string) error {
	have := strings.Join(names, ", ")
	if have == "" {
		have = "nothing"
	}
	return fmt.Errorf("No %q in %s; it has: %s", name, where, have)
}

// clicks decomposes an amount into greedy largest-first clicks
// (TS clicks); more than 50 clicks is an error.
func clicks(amount int, sizes []int) ([]int, error) {
	var out []int
	remaining := amount
	for _, size := range sizes {
		for remaining >= size {
			out = append(out, size)
			remaining -= size
		}
	}
	if len(out) > 50 {
		return nil, fmt.Errorf("That needs %d clicks; use a smaller amount or \"all\"", len(out))
	}
	return out, nil
}

// clickEach ports Context clickEach: batched builds every step
// and dispatches once; oneByOne re-finds and re-builds per step
// (a build reporting ok=false stops the sequence), sleeping a
// tick between clicks. Returns the post-click status.
func (r *runtime) clickEach(username string, steps []int, batched bool, build func(p *game.Player, step int) ([]protocol.Packet, bool)) (map[string]any, error) {
	if batched {
		err := r.onTickErr(func() error {
			p, err := r.findPlayer(username)
			if err != nil {
				return err
			}
			var all []protocol.Packet
			for _, step := range steps {
				if pkts, ok := build(p, step); ok {
					all = append(all, pkts...)
				}
			}
			return r.sendPackets(p, all)
		})
		if err != nil {
			return nil, err
		}
		sleepTicks(r.cycle, 1)
		return r.statusOf(username)
	}
	for _, step := range steps {
		proceed := true
		err := r.onTickErr(func() error {
			p, err := r.findPlayer(username)
			if err != nil {
				return err
			}
			pkts, ok := build(p, step)
			if !ok {
				proceed = false
				return nil
			}
			return r.sendPackets(p, pkts)
		})
		if err != nil {
			return nil, err
		}
		if !proceed {
			break
		}
		sleepTicks(r.cycle, 1)
	}
	return r.statusOf(username)
}

// ---------- requirement state / planner adapters ----------

var skillIndexByName = buildSkillIndex()

func buildSkillIndex() map[string]int {
	m := map[string]int{}
	for i := 0; i < game.SkillCount; i++ {
		m[strings.ToLower(game.SkillName(i))] = i
	}
	// Transport data spellings that differ from the cache names.
	if idx, ok := m["runecrafting"]; ok {
		m["runecraft"] = idx
	}
	if idx, ok := m["defence"]; ok {
		m["defense"] = idx
	}
	return m
}

type playerReqState struct {
	r *runtime
	p *game.Player
}

func (s playerReqState) SkillLevel(name string) (int, bool) {
	idx, ok := skillIndexByName[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return 0, false
	}
	return s.p.Skills().CurrentLevel(idx), true
}

func (s playerReqState) ItemCount(id int) int {
	return s.p.Inventory().GetAmount(id) + s.p.Equipment().GetAmount(id)
}

func (s playerReqState) QuestComplete(name string) bool {
	if s.r.api == nil {
		return false
	}
	req := map[string]any{"player": s.p, "name": name, "complete": false}
	s.r.api.EmitCustomEvent("quest:is-complete", req)
	complete, _ := req["complete"].(bool)
	return complete
}

func (s playerReqState) Varbit(id int) int {
	if sess := concreteSession(s.p); sess != nil {
		return sess.GetVarbit(id)
	}
	return 0
}

func (s playerReqState) Varp(id int) int {
	if sess := concreteSession(s.p); sess != nil {
		return sess.GetVarp(id)
	}
	return 0
}

func (s playerReqState) Unlock(name string) bool {
	if s.r.api == nil {
		return false
	}
	switch name {
	case "CANOE_AXE":
		req := map[string]any{"player": s.p, "stored": false}
		s.r.api.EmitCustomEvent("canoes:stored-axe", req)
		stored, _ := req["stored"].(bool)
		return stored
	case "KARAMJA_ELITE":
		req := map[string]any{"player": s.p, "diary": "karamja", "tier": "elite", "complete": false}
		s.r.api.EmitCustomEvent("diary:is-complete", req)
		complete, _ := req["complete"].(bool)
		return complete
	}
	return false
}

// clipAt is the planner's collision source: the region
// manager's clipping, with unloaded/nonexistent map squares
// blocked (TS getClipping parity for absent squares).
func (r *runtime) clipAt(x, y, z int) int32 {
	if r.seams.World == nil || r.seams.World.RegionManager() == nil {
		return clipBlocked
	}
	rm := r.seams.World.RegionManager()
	// GetClipping first: it triggers the lazy region load
	// (ensureRegion). A square that still is not loaded after
	// that has no map data — TS treats it as blocked.
	clip := rm.GetClipping(x, y, z)
	if !rm.IsRegionLoaded(game.RegionIDForTile(x, y)) {
		return clipBlocked
	}
	return clip
}

var (
	doorNameRe   = regexp.MustCompile(`(?i)door|gate`)
	doorOptionRe = regexp.MustCompile(`(?i)^(open|release|pay-toll\(\d+gp\))$`)
)

// doorCandidates lists the door/gate interactions standing on a
// tile for this player (TS doorAt / plan_route doors).
func (r *runtime) doorCandidates(p *game.Player, t Tile) []map[string]any {
	var out []map[string]any
	reg := r.seams.World.GameObjects()
	if reg == nil {
		return out
	}
	for _, obj := range reg.ObjectsAtTile(locOf(t)) {
		def := r.objDefFor(p, obj.ID())
		if def == nil || !doorNameRe.MatchString(def.Name()) {
			continue
		}
		for _, opt := range filterNonEmpty(def.Actions()) {
			if doorOptionRe.MatchString(opt) {
				out = append(out, map[string]any{
					"id": obj.ID(), "name": def.Name(), "option": opt,
					"x": t.X, "y": t.Y, "z": t.Z,
				})
				break
			}
		}
	}
	return out
}

func (r *runtime) doorAtFor(p *game.Player) doorFunc {
	return func(t Tile) *Transport {
		cands := r.doorCandidates(p, t)
		if len(cands) == 0 {
			return nil
		}
		c := cands[0]
		return &Transport{
			Type:       "map-door",
			Menu:       fmt.Sprintf("%s %s", c["option"], c["name"]),
			ID:         c["id"].(int),
			MapDoor:    true,
			ObjectTile: t,
			From:       t,
			To:         t,
		}
	}
}

// describeTransport is the TS describe() shape for a transport
// leg in travel reports.
func describeTransport(tr *Transport) map[string]any {
	m := map[string]any{
		"type": tr.Type,
		"menu": tr.Menu,
		"id":   tr.ID,
		"from": tr.From,
		"to":   tr.To,
	}
	if tr.Skills != "" {
		m["skills"] = tr.Skills
	}
	if tr.Items != "" {
		m["items"] = tr.Items
	}
	if tr.Quests != "" {
		m["quests"] = tr.Quests
	}
	if tr.Varbits != "" {
		m["varbits"] = tr.Varbits
	}
	if tr.Varps != "" {
		m["varps"] = tr.Varps
	}
	if tr.Ticks >= 0 {
		m["ticks"] = tr.Ticks
	}
	if tr.Info != "" {
		m["info"] = tr.Info
	}
	return m
}

// ---------- rights override ----------

// RightsOverride answers the MCP-granted rights id for a
// player, if any. cmd/server's rightsID consults it before the
// carried save, so the grant never touches persisted state:
// autosaves and shutdown snapshots keep the original rank by
// construction (the TS shutdown-save hazard does not exist).
func RightsOverride(p *game.Player) (int, bool) {
	rt.rightsMu.RLock()
	defer rt.rightsMu.RUnlock()
	id, ok := rt.rights[p]
	return id, ok
}

func (r *runtime) setRights(p *game.Player, id int) {
	r.rightsMu.Lock()
	r.rights[p] = id
	r.rightsMu.Unlock()
}

func (r *runtime) clearRights(p *game.Player) {
	r.rightsMu.Lock()
	delete(r.rights, p)
	r.rightsMu.Unlock()
}

// grantDeveloper is the onPlayerLogin grant (TS
// grantDeveloperRights): every non-bot login while MCP is
// enabled reads as DEVELOPER until logout or normal-player.
func (r *runtime) grantDeveloper(p *game.Player) {
	if !Enabled() || p == nil || p.IsBot {
		return
	}
	r.setRights(p, game.RightsDeveloper)
}

// normalPlayer is the agent-mcp:normal-player reset: headless
// logins take normal damage and hold no rank until the command
// tool re-elevates per call.
func (r *runtime) normalPlayer(p *game.Player) {
	r.setRights(p, game.RightsNone)
}

// withDeveloper runs fn with the DEVELOPER override in place,
// restoring the previous override afterwards (TS command tool).
func (r *runtime) withDeveloper(p *game.Player, fn func() error) error {
	prev, had := RightsOverride(p)
	r.setRights(p, game.RightsDeveloper)
	defer func() {
		if had {
			r.setRights(p, prev)
		} else {
			r.clearRights(p)
		}
	}()
	return fn()
}

func (r *runtime) onLogin(p *game.Player) { r.grantDeveloper(p) }

func (r *runtime) onLogout(p *game.Player) {
	r.clearRights(p)
	r.mu.Lock()
	delete(r.tracked, p)
	r.mu.Unlock()
	r.clans.leave(p)
}

// ---------- headless registry ----------

// headlessLogin brings a player online with no client
// attached, through the normal login path (TS
// connectHeadlessClient): a fresh Connection over a
// HeadlessChannel, login + handshake dispatched, then wait
// for the world add or a login failure. On success the
// connection is registered under the username. Runs on the
// caller's goroutine (HTTP handler / load batch worker);
// world state is touched only through Dispatch and the
// connection's atomic accessors.
func (r *runtime) headlessLogin(username, password string) (*session.Connection, error) {
	conn := session.NewConnection(
		session.NewHeadlessChannel("headless"),
		r.seams.LoginDeps, r.seams.WorldPort, r.seams.TickMs)
	conn.Dispatch([]protocol.Packet{
		buildLoginPacket(username, password, int32(r.seams.Revision), 0),
		buildHandshakePacket(username, 0, 0),
	})
	deadline := time.Now().Add(30 * time.Second)
	for !conn.Entered() {
		if failure := conn.LoginFailure(); failure != "" {
			conn.Close(1000, "login failed")
			return nil, fmt.Errorf("%s", failure)
		}
		if time.Now().After(deadline) {
			conn.Close(1000, "login timed out")
			return nil, fmt.Errorf("Login did not complete.")
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.registerHeadless(username, conn)
	return conn, nil
}

func (r *runtime) registerHeadless(username string, conn *session.Connection) {
	r.mu.Lock()
	r.headless[normalizeName(username)] = conn
	r.mu.Unlock()
}

func (r *runtime) headlessConn(username string) *session.Connection {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.headless[normalizeName(username)]
}

func (r *runtime) dropHeadless(username string) {
	r.mu.Lock()
	delete(r.headless, normalizeName(username))
	r.mu.Unlock()
}
