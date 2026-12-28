// Phase 144 upstream delta batch 6 (worker B): two
// entries transcribed from tsps-main server/plugins/:
// Vineyard (world, members) and Hydras (npcs, members,
// with its data/hydras.json numbers transcribed below).
// Item/NPC ids are transcribed from upstream
// ItemIdentifiers / the hydras data file; no verbatim
// imports or upstream files.
//
// Seam census (HEAD e91b1da): neither entry had Go
// handling (vineyard/hydra grep finds only Slayer task
// names, hydra bones/claw and diary text). The seams
// this file uses all exist: OnNpcDialogueCondition /
// OnNpcDialogueVariant, the npc-dialogue:action and
// npc-dialogue:line custom events (game payloads with
// Box / Before), named object interaction and item
// action hooks, OnPlayerMapSquareChange, OnPlayerLogin,
// PersistAttribute, the task manager, Api.GetObjectManager
// (MapObjectsAt + Definition, the MapObjects.getObjectsAt
// form), Api.GetItemOnGroundManager,
// RegisterNpcCombatMethodProvider (non-singleton), the
// combat:npc-poison and combat:status-apply custom
// events (game typed payloads), game.NewProjectile /
// CentreOf, game.PlayAreaSound, the hit queue's
// AddPendingDamage and the poison clock. World-player
// enumeration has no plugin-API accessor, so the
// exported SetBatch6BOnlinePlayers setter is the
// coordinator wiring point (the batch5_a precedent),
// and the cache gamevals (busy varbit,
// picking_mid_short seq) resolve through
// SetDefinitionsBatch6B (the batch5_b precedent).
//
// Wiring the coordinator must add (pluginwiring, in
// installPluginWorldSeams beside the batch 5 setters):
// SetDefinitionsBatch6B(defs) and
// SetBatch6BOnlinePlayers(func() []*game.Player {
// return world.Players().All() }). Unwired, those legs
// fail closed: no busy varbit and no picking animation
// (the pick still completes), and hydra tile graphics,
// splat and pool damage see no players (projectiles and
// area sounds still broadcast through the engine).
//
// Named gaps, fail-closed or degraded:
//   - Vine tiles come from the object manager's tile
//     map; with no object manager installed, or no Pick
//     grapevine found in the vineyard bounds, ripening
//     fails and every vine reads unripe (retried on the
//     next arrival/pick, as upstream retries an empty
//     scan). Like upstream, no
//     aldarin_grapes_position varbits are sent and any
//     Pick grapevine in the bounds can ripen.
//   - A full-pack barrel hand-in drops the payment at
//     the player's feet through the ground-item
//     manager; with no manager installed those grapes
//     are lost (the barrel still empties, new vines
//     ripen and the handed-in event still fires). The
//     ground stack carries no private area (Go ground
//     items have no private-area form).
//   - The sparkle task's first run is immediate on
//     arrival, then every tick while near, matching
//     upstream's immediate task as closely as the Go
//     scheduler allows.
//   - Hydra attack speed reads the NPC definition
//     through an AttackSpeed() assertion (the game
//     NPCDefinition interface does not carry it);
//     a definition without it, or reading 0, falls back
//     to upstream's 6.
//   - combat:status-apply is emitted with the game's
//     typed StatusApplyPayload (the poison.go shape);
//     an answerer expecting a map payload will not see
//     the query, so content-granted poison immunity
//     through that shape does not halve pool damage.
//     The antipoison clock leg is exact.
//   - Hydra style/count state and pools are in-memory
//     only, as upstream (WeakMap / module arrays): a
//     restart resets counts and clears pools.
package upstreamdelta

import (
	"fmt"
	"math/rand/v2"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (worker B batch 6; batch6b-prefixed) ---

type batch6bHydraState struct {
	count int
	style string
	run   int
}

type batch6bPool struct {
	tile   game.Location
	owner  *game.Mobile
	landed int64
	until  int64
}

type batch6bState struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks func() *game.TaskManager

	defs          *cache.CacheDefinitions
	busyVarbit    int
	pickSeq       int
	onlinePlayers func() []*game.Player

	// Vineyard: cached Pick-grapevine tiles, and the
	// per-player sparkle/pick task guards (upstream
	// WeakSets).
	vines     [][2]int
	sparkling map[*game.Player]bool
	picking   map[*game.Player]bool

	// Hydras: per-hydra attack state, ground pools, the
	// pool clock guard and the same-cycle splat guard.
	hydraCounts  map[*game.Mobile]*batch6bHydraState
	pools        []batch6bPool
	poolClock    bool
	splatCycle   int64
	splatPlayers map[*game.Player]bool

	// Test seams; nil means the live route.
	scheduleFn   func(delay int, fn func() bool) bool
	randIntFn    func(n int) int
	randFloatFn  func() float64
	cycleFn      func() int64
	vineTilesFn  func(p *game.Player) [][2]int
	graphicFn    func(p *game.Player, id, height, delay int, loc game.Location)
	areaSoundFn  func(opts game.PlayAreaSoundOptions)
	projectileFn func(from, to game.Location, lockon *game.Mobile, id, start, end int, startHeight, endHeight float64, angle, progress int, source *game.Mobile)
	groundFn     func(p *game.Player, itemID, amount int)
}

func newBatch6bState() *batch6bState {
	return &batch6bState{
		busyVarbit:   -1,
		pickSeq:      -1,
		sparkling:    map[*game.Player]bool{},
		picking:      map[*game.Player]bool{},
		hydraCounts:  map[*game.Mobile]*batch6bHydraState{},
		splatCycle:   -1,
		splatPlayers: map[*game.Player]bool{},
	}
}

var batch6b = newBatch6bState()

func (s *batch6bState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.tasks = api.GetTaskManager
}

func (s *batch6bState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetDefinitionsBatch6B installs the cache definitions
// the Vineyard gamevals resolve through (upstream
// CacheDefinitions.getVarbitId("busy") /
// getSeqId("picking_mid_short")). The coordinator wiring
// must call it before hub load; unwired, the busy varbit
// and picking animation are skipped.
func SetDefinitionsBatch6B(defs *cache.CacheDefinitions) {
	batch6b.defs = defs
	batch6b.busyVarbit = -1
	batch6b.pickSeq = -1
	if defs == nil {
		return
	}
	if id, ok, err := defs.GetVarbitId("busy"); err == nil && ok {
		batch6b.busyVarbit = id
	}
	if id, ok, err := defs.GetSeqId("picking_mid_short"); err == nil && ok {
		batch6b.pickSeq = id
	}
}

// SetBatch6BOnlinePlayers installs the online-player
// list the hydra tile effects read (upstream
// core.World.getPlayers). The coordinator wiring must
// call it in installPluginWorldSeams; until then hydra
// graphics, splats and pools see nobody.
func SetBatch6BOnlinePlayers(fn func() []*game.Player) {
	batch6b.onlinePlayers = fn
}

// batch6bSchedule runs fn every delay ticks until it
// returns true, through the task manager. False when no
// scheduler is available (fail closed).
func (s *batch6bState) batch6bSchedule(delay int, fn func() bool) bool {
	if s.scheduleFn != nil {
		return s.scheduleFn(delay, fn)
	}
	if s.tasks == nil {
		return false
	}
	manager := s.tasks()
	if manager == nil {
		return false
	}
	manager.Schedule(game.NewTask(delay, func(int64) bool { return fn() }))
	return true
}

// batch6bRandInt is 0..n-1.
func (s *batch6bState) batch6bRandInt(n int) int {
	if n <= 0 {
		return 0
	}
	if s.randIntFn != nil {
		return s.randIntFn(n)
	}
	return rand.IntN(n)
}

// batch6bRandFloat is Math.random(): 0 <= x < 1.
func (s *batch6bState) batch6bRandFloat() float64 {
	if s.randFloatFn != nil {
		return s.randFloatFn()
	}
	return rand.Float64()
}

// batch6bCycle is World.getProcessCycle().
func (s *batch6bState) batch6bCycle() int64 {
	if s.cycleFn != nil {
		return s.cycleFn()
	}
	if s.api != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

func batch6bAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func batch6bChebyshev(a, b game.Location) int {
	return max(batch6bAbs(a.X-b.X), batch6bAbs(a.Y-b.Y))
}

func init() {
	plugins.Register(VineyardPlugin)
	plugins.Register(HydrasPlugin)
}

// --- Vineyard ------------------------------------------------------
//
// Aldarin's vineyard: the foreman hands out a grape
// barrel, four ripe grapevines are picked into it, and
// the full barrel goes back to him for 5 noted grapes.
// The foreman's words are the generated transcript; this
// plugin answers its four barrel conditions, gives the
// barrel on the two handout steps, and picks the
// full-barrel variant. Arriving near the vineyards
// ripens the player's own four vines (kept across
// logins) and sparkles them every tick while near.

const (
	batch6bForemanID    = 13908 // Vineyard foreman
	batch6bBarrelID     = 30037 // Grape barrel (GRAPE_BARREL)
	batch6bGrapesID     = 1988  // Grapes, noted (GRAPES_2)
	batch6bSets         = 4
	batch6bPayment      = 5
	batch6bVineName     = "Grapevine"
	batch6bMinX         = 1320
	batch6bMaxX         = 1410
	batch6bMinY         = 2880
	batch6bMaxY         = 2990
	batch6bCentreX      = 1365
	batch6bCentreY      = 2935
	batch6bNearby       = 64
	batch6bSparkleID    = 3005
	batch6bSparkleH     = 50
	batch6bSparkleRange = 53
	batch6bPickSound    = 2581
	batch6bPickDelay    = 28
)

const (
	batch6bBarrelReceivedAttr = "aldarin:vineyard-barrel-received"
	batch6bRipeAttr           = "aldarin:vineyard-ripe"
	batch6bGrapesAttr         = "aldarin:vineyard-grapes"
)

const (
	batch6bFullText       = "<col=229628>Your grape barrel is now full. You should return it to the Vineyard foreman.</col>"
	batch6bUnripeText     = "Those grapes don't look ripe enough to pick yet."
	batch6bCheckEmptyText = "The grape barrel is empty."
	batch6bCheckFullText  = "The grape barrel is full. You should return it to the Vineyard foreman."
	batch6bNoBarrelText   = "You don't have anything to put those grapes in."
	batch6bFullVariant    = "standard-dialogue-talking-with-a-full-grape-barrel-in-your-inventory"
	batch6bPaymentLine    = "Great work! Here, keep some grapes as payment."
)

// The transcript steps that hand the barrel over, and
// its four barrel conditions, by anchor step id.
var batch6bBarrelMessageIDs = map[string]bool{"dH1XFF": true, "1VyjPI": true}

// VineyardPlugin is the Vineyard entry (members).
var VineyardPlugin = plugins.Plugin{
	Name:        "Vineyard",
	Description: "Aldarin's vineyard: the foreman's grape barrel, picking four sparkling ripe grapevines into it, and the full barrel's payment.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch6b.attach(api)
		api.PersistAttribute(batch6bBarrelReceivedAttr, false)
		api.PersistAttribute(batch6bRipeAttr)
		api.PersistAttribute(batch6bGrapesAttr, 0)
		api.OnNpcDialogueCondition(batch6b.batch6bBarrelCondition)
		api.OnNpcDialogueVariant(batch6b.batch6bVariant)
		api.OnCustomEvent(plugins.NpcDialogueActionEventName, batch6b.batch6bGiveBarrel)
		api.OnCustomEvent(plugins.NpcDialogueLineEventName, batch6b.batch6bLine)
		api.OnObjectInteractionNamed(batch6bVineName,
			map[string]plugins.ObjectInteractionHandler{"Pick": batch6b.batch6bPick})
		api.OnItemActionNamed("Grape barrel",
			map[string]plugins.ItemActionHandler{"Check": batch6b.batch6bCheck}, nil)
		api.OnPlayerMapSquareChange(func(ev *plugins.PlayerMapSquareChangeEvent) {
			if ev != nil {
				batch6b.batch6bArrived(ev.Player)
			}
		})
		api.OnPlayerLogin(func(ev *plugins.PlayerLoginEvent) {
			if ev != nil {
				batch6b.batch6bArrived(ev.Player)
			}
		})
	},
}

func batch6bHasBarrel(p *game.Player) bool {
	return p != nil && p.Inventory() != nil && p.Inventory().Contains(batch6bBarrelID)
}

func batch6bHasSpace(p *game.Player) bool {
	return p != nil && p.Inventory() != nil && p.Inventory().GetFreeSlots() > 0
}

func batch6bReceivedBefore(p *game.Player) bool {
	return p != nil && p.GetAttribute(batch6bBarrelReceivedAttr) == true
}

// batch6bGrapes is the sets in the barrel, 0-4
// (persisted; float64 after a JSON save round-trip).
func batch6bGrapes(p *game.Player) int {
	if p == nil {
		return 0
	}
	sets := 0
	switch v := p.GetAttribute(batch6bGrapesAttr).(type) {
	case int:
		sets = v
	case int64:
		sets = int(v)
	case float64:
		sets = int(v)
	}
	return max(0, min(batch6bSets, sets))
}

// batch6bRipeOf is the ripe vines of this player's
// batch, picked ones removed (persisted as [[x,y],...]).
// Nil when no batch has ripened yet.
func batch6bRipeOf(p *game.Player) [][2]int {
	if p == nil {
		return nil
	}
	switch v := p.GetAttribute(batch6bRipeAttr).(type) {
	case [][2]int:
		return append([][2]int(nil), v...)
	case []any:
		ripe := make([][2]int, 0, len(v))
		for _, entry := range v {
			if tile, ok := batch6bTileOf(entry); ok {
				ripe = append(ripe, tile)
			}
		}
		return ripe
	}
	return nil
}

func batch6bTileOf(entry any) ([2]int, bool) {
	num := func(v any) (int, bool) {
		switch n := v.(type) {
		case int:
			return n, true
		case int64:
			return int(n), true
		case float64:
			return int(n), true
		}
		return 0, false
	}
	switch tile := entry.(type) {
	case [2]int:
		return tile, true
	case []int:
		if len(tile) == 2 {
			return [2]int{tile[0], tile[1]}, true
		}
	case []any:
		if len(tile) == 2 {
			x, okX := num(tile[0])
			y, okY := num(tile[1])
			if okX && okY {
				return [2]int{x, y}, true
			}
		}
	}
	return [2]int{}, false
}

func batch6bSetRipe(p *game.Player, ripe [][2]int) {
	// Stored in upstream's [[x,y],...] save shape.
	stored := make([]any, len(ripe))
	for i, tile := range ripe {
		stored[i] = []any{tile[0], tile[1]}
	}
	p.SetAttribute(batch6bRipeAttr, stored)
}

// batch6bBarrelCondition answers the foreman's four
// sibling conditions, in the transcript's order.
func (s *batch6bState) batch6bBarrelCondition(ev *plugins.NpcDialogueConditionEvent) *bool {
	if ev == nil || ev.Player == nil || ev.NpcID != batch6bForemanID || !ev.HasStepID {
		return nil
	}
	barrel := batch6bHasBarrel(ev.Player)
	var answer bool
	switch ev.StepID {
	case "RmkT70": // no barrel, first time
		answer = !barrel && batch6bHasSpace(ev.Player) && !batch6bReceivedBefore(ev.Player)
	case "-pHm2N": // no barrel, but received one before
		answer = !barrel && batch6bHasSpace(ev.Player) && batch6bReceivedBefore(ev.Player)
	case "cPUyGi": // no barrel and no inventory space
		answer = !barrel && !batch6bHasSpace(ev.Player)
	case "RoegjF": // already has a grape barrel
		answer = barrel
	default:
		return nil
	}
	return &answer
}

// batch6bVariant picks the full-barrel conversation
// when the barrel carried is full.
func (s *batch6bState) batch6bVariant(ev *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ev == nil || ev.Player == nil || ev.NpcID != batch6bForemanID {
		return nil
	}
	if batch6bHasBarrel(ev.Player) && batch6bGrapes(ev.Player) >= batch6bSets {
		return plugins.DialogueVariant(batch6bFullVariant)
	}
	return nil
}

// batch6bGiveBarrel adds the barrel on the handout
// steps; the transcript's own message still shows, as
// an object box with the barrel.
func (s *batch6bState) batch6bGiveBarrel(payload any) {
	ev, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || ev == nil || ev.Player == nil {
		return
	}
	if ev.NPCID != batch6bForemanID || ev.Kind != "message" || !batch6bBarrelMessageIDs[ev.StepID] {
		return
	}
	p := ev.Player
	if batch6bHasBarrel(p) || !batch6bHasSpace(p) {
		return
	}
	p.Inventory().Adds(batch6bBarrelID, 1)
	p.SetAttribute(batch6bBarrelReceivedAttr, true)
	// A new barrel is an empty one. A batch already
	// picked from (a barrel lost part-full) is renewed,
	// or the new barrel could never be filled; an
	// untouched batch stays, as live keeps the vines
	// ripened on arrival.
	p.SetAttribute(batch6bGrapesAttr, 0)
	if len(batch6bRipeOf(p)) < batch6bSets {
		s.batch6bRipen(p)
	}
	ev.Box = &game.NpcDialogueBox{Items: []int{batch6bBarrelID}}
}

// batch6bLine pays on the payment line's own tick.
func (s *batch6bState) batch6bLine(payload any) {
	ev, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || ev == nil || ev.Player == nil {
		return
	}
	if ev.NPCID != batch6bForemanID || ev.Text != batch6bPaymentLine {
		return
	}
	p := ev.Player
	ev.Before = func() { s.batch6bHandIn(p) }
}

func (s *batch6bState) batch6bHandIn(p *game.Player) {
	if !batch6bHasBarrel(p) || batch6bGrapes(p) < batch6bSets {
		return
	}
	p.SetAttribute(batch6bGrapesAttr, 0)
	// What doesn't fit a full pack lands at the player's
	// feet, theirs (ours; no recording with a full pack).
	if p.Inventory().GetAddableAmount(game.NewItem(batch6bGrapesID, batch6bPayment)) >= batch6bPayment {
		p.Inventory().Adds(batch6bGrapesID, batch6bPayment)
	} else if s.groundFn != nil {
		s.groundFn(p, batch6bGrapesID, batch6bPayment)
	} else if s.api != nil {
		if manager := s.api.GetItemOnGroundManager(); manager != nil {
			manager.Register(game.NewItemOnGround(game.GroundItemSeenByPlayer,
				p.Username, p.Location(), batch6bGrapesID, batch6bPayment,
				nil, false, -1, false, nil))
		}
	}
	s.batch6bRipen(p)
	s.emitEvent("vineyard:barrel-handed-in", map[string]any{"player": p})
}

func batch6bInVineyards(x, y int) bool {
	return x >= batch6bMinX && x <= batch6bMaxX && y >= batch6bMinY && y <= batch6bMaxY
}

// batch6bVineTiles is every loc named Grapevine with a
// Pick option in the vineyards, read from the map once.
// An unloaded map finds none; ask again next time rather
// than keep an empty list.
func (s *batch6bState) batch6bVineTiles(p *game.Player) [][2]int {
	if s.vineTilesFn != nil {
		return s.vineTilesFn(p)
	}
	if len(s.vines) > 0 {
		return s.vines
	}
	if s.api == nil {
		return nil
	}
	objects := s.api.GetObjectManager()
	if objects == nil {
		return nil
	}
	found := map[[2]int]bool{}
	var vines [][2]int
	for x := batch6bMinX; x <= batch6bMaxX; x++ {
		for y := batch6bMinY; y <= batch6bMaxY; y++ {
			loc := game.Location{X: x, Y: y, Z: 0}
			for _, object := range objects.MapObjectsAt(loc) {
				if object == nil || found[[2]int{x, y}] {
					continue
				}
				def := objects.Definition(object.ID(), p)
				if def == nil || def.Name() != batch6bVineName {
					continue
				}
				for _, action := range def.Interactions() {
					if action == "Pick" {
						found[[2]int{x, y}] = true
						vines = append(vines, [2]int{x, y})
						break
					}
				}
			}
		}
	}
	if len(vines) > 0 {
		s.vines = vines
	}
	return vines
}

// batch6bRipen draws four different ripe vines from
// every vine. Nil when no vine is known (fail closed;
// the batch stays unripened and is retried later).
func (s *batch6bState) batch6bRipen(p *game.Player) [][2]int {
	pool := append([][2]int(nil), s.batch6bVineTiles(p)...)
	if len(pool) == 0 {
		return nil
	}
	var ripe [][2]int
	for len(ripe) < batch6bSets && len(pool) > 0 {
		i := min(len(pool)-1, int(s.batch6bRandFloat()*float64(len(pool))))
		ripe = append(ripe, pool[i])
		pool = append(pool[:i], pool[i+1:]...)
	}
	batch6bSetRipe(p, ripe)
	return ripe
}

func batch6bNearVineyards(p *game.Player) bool {
	if p == nil {
		return false
	}
	at := p.Location()
	return at.Z == 0 &&
		max(batch6bAbs(at.X-batch6bCentreX), batch6bAbs(at.Y-batch6bCentreY)) <= batch6bNearby
}

// batch6bArrived: arriving by the vineyards ripens the
// batch if there is none yet, and keeps the sparkles up
// every tick while near.
func (s *batch6bState) batch6bArrived(p *game.Player) {
	if p == nil || !batch6bNearVineyards(p) {
		return
	}
	if batch6bRipeOf(p) == nil {
		s.batch6bRipen(p)
	}
	if s.sparkling[p] {
		return
	}
	s.sparkling[p] = true
	s.batch6bSparkle(p)
	scheduled := s.batch6bSchedule(1, func() bool {
		if !p.IsRegistered() || !batch6bNearVineyards(p) {
			delete(s.sparkling, p)
			return true
		}
		s.batch6bSparkle(p)
		return false
	})
	if !scheduled {
		delete(s.sparkling, p)
	}
}

func (s *batch6bState) batch6bSparkle(p *game.Player) {
	at := p.Location()
	for _, tile := range batch6bRipeOf(p) {
		if max(batch6bAbs(at.X-tile[0]), batch6bAbs(at.Y-tile[1])) > batch6bSparkleRange {
			continue
		}
		s.batch6bSendGraphic(p, batch6bSparkleID, batch6bSparkleH, 0,
			game.Location{X: tile[0], Y: tile[1], Z: 0})
	}
}

func (s *batch6bState) batch6bSendGraphic(p *game.Player, id, height, delay int, loc game.Location) {
	if s.graphicFn != nil {
		s.graphicFn(p, id, height, delay, loc)
		return
	}
	if p == nil || p.Session == nil || id <= 0 {
		return
	}
	if sender, ok := p.Session.(game.GlobalGraphicSender); ok {
		sender.SendGraphic(id, height, delay, loc.X, loc.Y, loc.Z)
	}
}

func (s *batch6bState) batch6bSetBusy(p *game.Player, on bool) {
	if s.busyVarbit < 0 {
		return
	}
	value := 0
	if on {
		value = 1
	}
	game.SendVarbit(p, s.busyVarbit, value)
}

// batch6bPick picks a ripe vine into the barrel: busy
// and the picking animation on the arrival, the sound a
// tick on, the line and the picked vine two ticks on.
func (s *batch6bState) batch6bPick(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil {
		return true
	}
	p := ev.Player
	if s.picking[p] {
		return true
	}
	x, y := ev.Location.X, ev.Location.Y
	if batch6bRipeOf(p) == nil && batch6bInVineyards(x, y) {
		s.batch6bRipen(p)
	}
	ripe := batch6bRipeOf(p)
	isRipe := false
	for _, tile := range ripe {
		if tile[0] == x && tile[1] == y {
			isRipe = true
			break
		}
	}
	if !isRipe {
		p.SendMessage(batch6bUnripeText)
		return true
	}
	if !batch6bHasBarrel(p) {
		p.SendMessage(batch6bNoBarrelText)
		return true
	}
	if batch6bGrapes(p) >= batch6bSets {
		p.SendMessage(batch6bCheckFullText)
		return true
	}
	s.picking[p] = true
	s.batch6bSetBusy(p, true)
	if s.pickSeq >= 0 {
		p.PerformAnimation(s.pickSeq, 0)
	}
	tick := 0
	scheduled := s.batch6bSchedule(1, func() bool {
		tick++
		if !p.IsRegistered() {
			delete(s.picking, p)
			s.batch6bSetBusy(p, false)
			return true
		}
		if tick == 1 {
			game.SendSoundEffect(p, batch6bPickSound, 1, batch6bPickDelay, 1)
		}
		if tick < 2 {
			return false
		}
		delete(s.picking, p)
		s.batch6bSetBusy(p, false)
		current := batch6bRipeOf(p)
		left := make([][2]int, 0, len(current))
		for _, tile := range current {
			if tile[0] != x || tile[1] != y {
				left = append(left, tile)
			}
		}
		if !batch6bHasBarrel(p) || len(left) == len(current) {
			return true
		}
		batch6bSetRipe(p, left)
		sets := batch6bGrapes(p) + 1
		p.SetAttribute(batch6bGrapesAttr, sets)
		if sets >= batch6bSets {
			p.SendMessage(batch6bFullText)
		} else {
			p.SendMessage(fmt.Sprintf(
				"You pick some grapes and place them in your grape barrel (%d/%d).",
				sets, batch6bSets))
		}
		return true
	})
	if !scheduled {
		delete(s.picking, p)
		s.batch6bSetBusy(p, false)
	}
	return true
}

// batch6bCheck is the barrel's Check option.
func (s *batch6bState) batch6bCheck(ev *plugins.PluginItemActionEvent) bool {
	if ev == nil || ev.Player == nil {
		return true
	}
	sets := batch6bGrapes(ev.Player)
	switch {
	case sets <= 0:
		ev.Player.SendMessage(batch6bCheckEmptyText)
	case sets >= batch6bSets:
		ev.Player.SendMessage(batch6bCheckFullText)
	default: // ours: no source for a partly filled barrel
		ev.Player.SendMessage(fmt.Sprintf(
			"The grape barrel contains %d/%d sets of grapes.", sets, batch6bSets))
	}
	return true
}

// --- Hydras --------------------------------------------------------
//
// Hydras of the Karuulm Slayer Dungeon in combat. Magic
// and Ranged, max hit from the definition, every 6
// ticks: a random starting style, switching after three
// attacks whether they hit or not. Every twelfth attack
// spits poison at three random tiles, one of them the
// player's; that attack does not count towards the
// three, and the count is not reset by leaving combat.
// The splat is 3x3, and standing on a pool takes 4
// poison damage every two ticks, 1 to 2 with poison
// immunity. Animations, projectiles, sounds and flight
// times are transcribed from the upstream data file.

const (
	batch6bHydraID            = 8609
	batch6bHydraRange         = 10
	batch6bStylesBeforeSwitch = 3
	batch6bSpecialEvery       = 12
	batch6bFlightEndBase      = 40
	batch6bFlightEndPerTile   = 5

	batch6bMagicAnim      = 8262
	batch6bMagicProjID    = 1662
	batch6bMagicProjEndH  = 16
	batch6bMagicSound     = 4083
	batch6bRangedAnim     = 8261
	batch6bRangedProjID   = 1663
	batch6bRangedProjEndH = 31
	batch6bRangedSound    = 4120
	// Both basic styles share these projectile fields.
	batch6bProjStart       = 30
	batch6bProjStartHeight = 30
	batch6bProjAngle       = 0
	batch6bProjProgress    = 64
	batch6bBasicSoundRange = 1

	batch6bSpecialAnim       = 8263
	batch6bSpecialBlobs      = 3
	batch6bSpecialSpread     = 3
	batch6bSpecialProjID     = 1644
	batch6bSpecialProjStart  = 30
	batch6bSpecialEndBase    = 60
	batch6bSpecialEndPerTile = 10
	batch6bSpecialStartH     = 30
	batch6bSpecialEndH       = 16
	batch6bSpecialAngle      = 0
	batch6bSpecialProgress   = 64
	batch6bSpecialSplash     = 1645
	batch6bSpecialSound      = 4135
	batch6bSpecialSoundRange = 5
	batch6bPoolDamage        = 4
	batch6bPoolImmuneMin     = 1
	batch6bPoolImmuneMax     = 2
	batch6bPoolHurtEvery     = 2
	batch6bPoolTicks         = 13
)

// The pool landing/landed graphic angle variants.
var (
	batch6bPoolLanding = []int{1646, 1647, 1648, 1649, 1650, 1651, 1652, 1653}
	batch6bPoolLanded  = []int{1654, 1655, 1656, 1657, 1658, 1659, 1660, 1661}
)

// HydrasPlugin is the Hydras entry (members).
var HydrasPlugin = plugins.Plugin{
	Name:        "Hydras",
	Description: "Karuulm Slayer Dungeon hydras: magic and ranged attacks that switch style every three attacks, and a poison spit every twelfth that leaves pools on three tiles, with the captured animations, projectiles and sounds.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch6b.attach(api)
		api.RegisterNpcCombatMethodProvider([]int{batch6bHydraID},
			func(*game.NPC) any { return &batch6bHydraMethod{state: batch6b, delay: 2} }, false)
		api.OnCustomEvent("combat:npc-poison", batch6b.batch6bBasicAttackPoison)
	},
}

// batch6bBasicAttackPoison: its magic and ranged
// attacks don't poison; only its spit does.
func (s *batch6bState) batch6bBasicAttackPoison(payload any) {
	switch ev := payload.(type) {
	case *game.NpcPoisonPayload:
		if ev != nil && batch6bIsHydra(ev.Attacker) {
			ev.Handled = true
		}
	case map[string]any:
		if attacker, _ := ev["attacker"].(*game.Mobile); batch6bIsHydra(attacker) {
			ev["handled"] = true
		}
	}
}

func batch6bIsHydra(mobile *game.Mobile) bool {
	if mobile == nil {
		return false
	}
	npc := mobile.AsNPC()
	return npc != nil && npc.ID == batch6bHydraID
}

// batch6bNextAttack is the hydra's next attack:
// "special" on every twelfth, else its style, switched
// after three of them. The first style is random; the
// count lives on the hydra, so leaving combat keeps it.
func (s *batch6bState) batch6bNextAttack(npc *game.Mobile) string {
	state := s.hydraCounts[npc]
	if state == nil {
		style := "ranged"
		if s.batch6bRandFloat() < 0.5 {
			style = "magic"
		}
		state = &batch6bHydraState{style: style}
		s.hydraCounts[npc] = state
	}
	state.count++
	if state.count%batch6bSpecialEvery == 0 {
		return "special"
	}
	if state.run >= batch6bStylesBeforeSwitch {
		if state.style == "magic" {
			state.style = "ranged"
		} else {
			state.style = "magic"
		}
		state.run = 0
	}
	state.run++
	return state.style
}

// batch6bFlightEnd is a basic flight's end cycle: 40 +
// 5 a tile from the hydra's south-west tile.
func batch6bFlightEnd(npc, at game.Location) int {
	return batch6bFlightEndBase + batch6bFlightEndPerTile*batch6bChebyshev(npc, at)
}

// batch6bLandingTicks is the tick a flight lands, in
// whole ticks after it is sent.
func batch6bLandingTicks(end int) int {
	return max(1, end/30)
}

// batch6bViewers are the players who see and hear the
// hydra's tile effects: its plane and instance, within
// 32 tiles.
func (s *batch6bState) batch6bViewers(owner *game.Mobile, loc game.Location) []*game.Player {
	if s.onlinePlayers == nil || owner == nil {
		return nil
	}
	area := owner.PrivateArea()
	var out []*game.Player
	for _, player := range s.onlinePlayers() {
		if player == nil || player.PrivateArea() != area {
			continue
		}
		at := player.Location()
		if at.Z != loc.Z || batch6bChebyshev(at, loc) > 32 {
			continue
		}
		out = append(out, player)
	}
	return out
}

func (s *batch6bState) batch6bAreaSound(owner *game.Mobile, soundID, radius int, loc game.Location, delay int) {
	opts := game.PlayAreaSoundOptions{
		SoundID: soundID, X: loc.X, Y: loc.Y, Level: loc.Z,
		Loops: 1, Delay: delay, Radius: radius, Source: owner,
	}
	if s.areaSoundFn != nil {
		s.areaSoundFn(opts)
		return
	}
	game.PlayAreaSound(opts)
}

func (s *batch6bState) batch6bTileGraphic(owner *game.Mobile, id int, loc game.Location, delay int) {
	for _, player := range s.batch6bViewers(owner, loc) {
		s.batch6bSendGraphic(player, id, 0, delay, loc)
	}
}

func (s *batch6bState) batch6bSendProjectile(from, to game.Location, lockon *game.Mobile,
	id, start, end int, startHeight, endHeight float64, angle, progress int, source *game.Mobile) {
	if s.projectileFn != nil {
		s.projectileFn(from, to, lockon, id, start, end, startHeight, endHeight, angle, progress, source)
		return
	}
	var lockonMobile, sourceMobile game.ProjectileMobile
	if lockon != nil {
		if npc := lockon.AsNPC(); npc != nil {
			lockonMobile = npc
		} else if player := lockon.AsPlayer(); player != nil {
			lockonMobile = player
		}
	}
	if source != nil {
		if npc := source.AsNPC(); npc != nil {
			sourceMobile = npc
		} else if player := source.AsPlayer(); player != nil {
			sourceMobile = player
		}
	}
	var area *game.Area
	if source != nil {
		area = source.Area()
	}
	projectile := game.NewProjectile(from, to, lockonMobile, id, start, end,
		startHeight, endHeight, area).WithAngle(angle).WithProgress(progress)
	if sourceMobile != nil {
		projectile = projectile.WithSource(sourceMobile)
	}
	projectile.SendProjectile()
}

func batch6bCentre(mobile *game.Mobile) game.Location {
	if mobile == nil {
		return game.Location{}
	}
	if npc := mobile.AsNPC(); npc != nil {
		return game.CentreOf(npc)
	}
	if player := mobile.AsPlayer(); player != nil {
		return game.CentreOf(player)
	}
	return mobile.Location()
}

// batch6bShoot is a magic or ranged attack from the
// hydra's centre; it returns the hit delay.
func (s *batch6bState) batch6bShoot(npc, target *game.Mobile, style string) int {
	projID, endHeight, sound := batch6bRangedProjID, batch6bRangedProjEndH, batch6bRangedSound
	if style == "magic" {
		projID, endHeight, sound = batch6bMagicProjID, batch6bMagicProjEndH, batch6bMagicSound
	}
	at := target.Location()
	end := batch6bFlightEnd(npc.Location(), at)
	s.batch6bSendProjectile(batch6bCentre(npc), at, target, projID,
		batch6bProjStart, end, batch6bProjStartHeight, float64(endHeight),
		batch6bProjAngle, batch6bProjProgress, npc)
	s.batch6bAreaSound(npc, sound, batch6bBasicSoundRange, at, end)
	return batch6bLandingTicks(end)
}

// batch6bLater runs action ticks ticks from now.
func (s *batch6bState) batch6bLater(ticks int, action func()) {
	if ticks < 1 {
		ticks = 1
	}
	remaining := ticks
	s.batch6bSchedule(1, func() bool {
		remaining--
		if remaining > 0 {
			return false
		}
		action()
		return true
	})
}

// batch6bSplatTiles are the three tiles: the player's,
// then two more within the spread of it, all different.
func (s *batch6bState) batch6bSplatTiles(base game.Location) []game.Location {
	tiles := []game.Location{base}
	for attempt := 0; len(tiles) < batch6bSpecialBlobs && attempt < 40; attempt++ {
		tile := base.Transform(
			s.batch6bRandInt(2*batch6bSpecialSpread+1)-batch6bSpecialSpread,
			s.batch6bRandInt(2*batch6bSpecialSpread+1)-batch6bSpecialSpread)
		duplicate := false
		for _, other := range tiles {
			if batch6bChebyshev(other, tile) == 0 {
				duplicate = true
				break
			}
		}
		if !duplicate {
			tiles = append(tiles, tile)
		}
	}
	return tiles
}

// batch6bPoisonImmune: an antipoison's protection or
// content's say-so halves the pool.
func (s *batch6bState) batch6bPoisonImmune(player *game.Player) bool {
	if combat := player.GetCombat(); combat != nil {
		if clock := combat.PoisonClock(); clock != nil && !clock.Finished() {
			return true
		}
	}
	status := &game.StatusApplyPayload{Target: player, Kind: "poison", Allow: true}
	s.emitEvent("combat:status-apply", status)
	return !status.Allow
}

func (s *batch6bState) batch6bPoisonDamage(player *game.Player) int {
	amount := batch6bPoolDamage
	if s.batch6bPoisonImmune(player) {
		amount = batch6bPoolImmuneMin +
			s.batch6bRandInt(batch6bPoolImmuneMax-batch6bPoolImmuneMin+1)
	}
	if combat := player.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage([]*game.HitDamage{
			game.NewHitDamage(amount, game.HitMaskGreen),
		})
	}
	return amount
}

func (s *batch6bState) batch6bPlayersNear(owner *game.Mobile, tile game.Location, reach int) []*game.Player {
	var out []*game.Player
	for _, player := range s.batch6bViewers(owner, tile) {
		if batch6bChebyshev(player.Location(), tile) <= reach &&
			player.Skills().CurrentLevel(game.SkillHitpoints) > 0 {
			out = append(out, player)
		}
	}
	return out
}

// batch6bTickPools is the pools' clock: every other
// tick from its landing a pool hurts whoever stands on
// it; overlapping pools hurt once.
func (s *batch6bState) batch6bTickPools() {
	now := s.batch6bCycle()
	hurt := map[*game.Player]bool{}
	for _, pool := range s.pools {
		if now <= pool.landed || (now-pool.landed)%batch6bPoolHurtEvery != 0 {
			continue
		}
		for _, player := range s.batch6bPlayersNear(pool.owner, pool.tile, 0) {
			if hurt[player] {
				continue
			}
			hurt[player] = true
			s.batch6bPoisonDamage(player)
		}
	}
	kept := s.pools[:0]
	for _, pool := range s.pools {
		if now < pool.until {
			kept = append(kept, pool)
		}
	}
	s.pools = kept
}

func (s *batch6bState) batch6bStartPoolClock() {
	if s.poolClock {
		return
	}
	s.poolClock = true
	scheduled := s.batch6bSchedule(1, func() bool {
		s.batch6bTickPools()
		if len(s.pools) == 0 {
			s.poolClock = false
			return true
		}
		return false
	})
	if !scheduled {
		s.poolClock = false
	}
}

// batch6bLand: a blob lands — the 3x3 splat hurts once
// (overlapping splats landing together hurt once), then
// the pool settles on its tile.
func (s *batch6bState) batch6bLand(npc *game.Mobile, tile game.Location) {
	angle := s.batch6bRandInt(len(batch6bPoolLanding))
	s.batch6bTileGraphic(npc, batch6bPoolLanding[angle], tile, 0)
	now := s.batch6bCycle()
	if s.splatCycle != now {
		s.splatCycle = now
		s.splatPlayers = map[*game.Player]bool{}
	}
	for _, player := range s.batch6bPlayersNear(npc, tile, 1) {
		if s.splatPlayers[player] {
			continue
		}
		s.splatPlayers[player] = true
		s.batch6bPoisonDamage(player)
	}
	// Timed by the world's cycle, not by the pool task.
	s.pools = append(s.pools, batch6bPool{
		tile: tile, owner: npc, landed: now, until: now + batch6bPoolTicks,
	})
	s.batch6bStartPoolClock()
	s.batch6bLater(1, func() {
		s.batch6bTileGraphic(npc, batch6bPoolLanded[angle], tile, 0)
	})
}

// batch6bSpitPoison: the middle head spits poison at
// three tiles, the first the player's.
func (s *batch6bState) batch6bSpitPoison(npc, target *game.Mobile) {
	from := batch6bCentre(npc)
	for _, tile := range s.batch6bSplatTiles(target.Location()) {
		end := batch6bSpecialEndBase +
			batch6bSpecialEndPerTile*batch6bChebyshev(from, tile)
		s.batch6bSendProjectile(from, tile, nil, batch6bSpecialProjID,
			batch6bSpecialProjStart, end, batch6bSpecialStartH, batch6bSpecialEndH,
			batch6bSpecialAngle, batch6bSpecialProgress, npc)
		s.batch6bTileGraphic(npc, batch6bSpecialSplash, tile, end)
		s.batch6bAreaSound(npc, batch6bSpecialSound, batch6bSpecialSoundRange, tile, end)
		landTile := tile
		s.batch6bLater(batch6bLandingTicks(end), func() {
			s.batch6bLand(npc, landTile)
		})
	}
}

// batch6bHydraMethod is one attack's method; the
// provider makes one per attack, so the style lives
// only for that attack.
type batch6bHydraMethod struct {
	game.BaseCombatMethod
	state *batch6bState
	style string
	delay int
}

func (m *batch6bHydraMethod) Type() game.CombatType {
	if m.style == "magic" {
		return game.CombatTypeMagic
	}
	return game.CombatTypeRanged
}

// AttackDistance: no source states its reach; captures
// have shots from 10 tiles of its footprint.
func (m *batch6bHydraMethod) AttackDistance(*game.Mobile) int {
	return batch6bHydraRange
}

// AttackSpeed is the definition's, defaulting to 6.
func (m *batch6bHydraMethod) AttackSpeed(attacker *game.Mobile) int {
	if attacker != nil {
		if npc := attacker.AsNPC(); npc != nil {
			if def, ok := npc.Definition().(interface{ AttackSpeed() int }); ok {
				if speed := def.AttackSpeed(); speed != 0 {
					return speed
				}
			}
		}
	}
	return 6
}

func (m *batch6bHydraMethod) Start(attacker, target *game.Mobile) {
	kind := m.state.batch6bNextAttack(attacker)
	if kind == "special" {
		m.style = ""
		attacker.PerformAnimation(batch6bSpecialAnim, 0)
		m.state.batch6bSpitPoison(attacker, target)
		return
	}
	m.style = kind
	anim := batch6bRangedAnim
	if kind == "magic" {
		anim = batch6bMagicAnim
	}
	attacker.PerformAnimation(anim, 0)
	m.delay = m.state.batch6bShoot(attacker, target, kind)
}

func (m *batch6bHydraMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if m.style == "" {
		return nil
	}
	return []*game.PendingHit{game.NewPendingHit(attacker, target, m, m.delay)}
}
