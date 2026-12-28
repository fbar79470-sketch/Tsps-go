package castlewars

// Castle mechanics (slice 2, worker A): Doors, Tunnels,
// Catapults, Barricades, Explosives, Ropes and Navigation
// (the upstream castlewars units of those names). Tables
// live in mechanics_data.go.
//
// Wiring: register.go calls state.registerMechanics (one
// hook field in data.go, assigned on shared in init below);
// everything else is in this file and mechanics_data.go, so
// worker B's supplies files merge without overlap.
//
// Named gaps (seams absent in Go, fail-closed):
//   - The exploding-vial spotanim id is resolved by cache
//     name upstream (getSpotanimId); Go has no spotanim-name
//     resolver in plugins, so explosive drops/barricade
//     blasts play no graphic (damage/removal still happen).
//   - The catapult interface's coordinate digit models
//     (sendInterfaceRawModel) have no session sender; the
//     marker position is sent, digits are not. The
//     catapult's own swing animation likewise has no
//     session object-animation sender yet (the agility
//     objAnim seam); the projectile and splash still run.
//   - Barricades do not block players/projectiles: dynamic
//     NPC occupancy is absent in Go movement
//     (isDynamicallyOccupied is always false) and there is
//     no blocks-projectiles flag. Placement's
//     RegionManager.blocked / World.isNpcOccupyingTile
//     checks are approximated by solid-object and tracked-
//     barricade tile checks.
//   - combat:shove-rules has no Go producer, so barricades
//     cannot refuse shoves.
//   - A flag dropped on a tunnel patch still lands on the
//     carrier's tile: tunnelFlagDropTile below is ready,
//     but flags.go dropCarriedFlag does not consult it yet
//     (one call for the coordinator; slice 1 named this).
//   - Catapult bot fire (cwCatapultBotFire) is ready for
//     the slice 3 bots; nothing calls it yet.
//   - Explosive potions have no upstream handler on the
//     large doors, so none is ported here either.

import (
	"fmt"
	"math/rand/v2"
	"sync"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func init() {
	shared.registerMechanics = shared.cwRegisterMechanics
}

// mechState is the castle-mechanics working state, kept off
// state so data.go needs only the registerMechanics hook
// line. One per match state, created lazily.
type mechState struct {
	mu sync.Mutex

	randInt func(min, max int) int // inclusive; tests pin it

	attackers     map[*game.Player]*doorAttack
	openSideDoors map[team]*openSideDoor
	lastPlane     map[*game.Player]int
	miners        map[*game.Player]*miner
	tunnelLayer   [4]int // per patch: 0 clear, 1 half, 2 full
	aims          map[*game.Player]*catapultAim
	lastBotShot   map[*game.Player]int64 // cycle bot fire reopens
	barricades    map[*game.NPC]team
	burns         map[*game.NPC]*burnToken
	ropes         map[game.Location]game.Location // rope tile -> battlement tile
	swaps         []objectSwap
	pending       []pendingFn
	arrivals      []arrival

	// Test seams for the world NPC spawner/remover; nil in
	// production (api.SpawnNpc / api.RemoveNpc answer).
	spawnOverride  func(id int, loc game.Location) *game.NPC
	removeOverride func(npc *game.NPC) bool
}

type doorAttack struct {
	owner team
	from  game.Location
	ticks int
}

type openSideDoor struct {
	closed objectSnapshot
	opened objectSnapshot
}

type miner struct {
	patch     int
	collapse  bool
	remaining objectSnapshot
	start     game.Location
	area      *game.PrivateArea
	ticks     int
}

type catapultAim struct {
	horizontal int
	vertical   int
	owner      team
}

type burnToken struct{}

type objectSwap struct {
	from *objectSnapshot
	to   *objectSnapshot
}

type pendingFn struct {
	due int64
	fn  func()
}

type arrival struct {
	player   *game.Player
	target   game.Location
	deadline int64
	fn       func()
}

var mechStates sync.Map // *state -> *mechState

func (s *state) mech() *mechState {
	if v, ok := mechStates.Load(s); ok {
		return v.(*mechState)
	}
	m := &mechState{
		randInt:       func(min, max int) int { return min + rand.IntN(max-min+1) },
		attackers:     map[*game.Player]*doorAttack{},
		openSideDoors: map[team]*openSideDoor{},
		lastPlane:     map[*game.Player]int{},
		miners:        map[*game.Player]*miner{},
		aims:          map[*game.Player]*catapultAim{},
		lastBotShot:   map[*game.Player]int64{},
		barricades:    map[*game.NPC]team{},
		burns:         map[*game.NPC]*burnToken{},
		ropes:         map[game.Location]game.Location{},
	}
	for i := range m.tunnelLayer {
		m.tunnelLayer[i] = 2 // every mouth starts blocked
	}
	actual, _ := mechStates.LoadOrStore(s, m)
	return actual.(*mechState)
}

// cwRegisterMechanics wires every mechanics hook. Called
// from register.go through state.registerMechanics.
func (s *state) cwRegisterMechanics(api *plugins.Api) {
	s.api = api
	// Doors.
	api.OnCustomEvent("door:toggle", s.mechDoorToggle)
	api.OnObjectInteractionNamed("Large door", map[string]plugins.ObjectInteractionHandler{
		"Attack": s.attackDoor,
	})
	api.OnObjectInteractionNamed("Broken door", map[string]plugins.ObjectInteractionHandler{
		"Repair": s.repairDoor,
	})
	api.OnObjectInteractionNamed("Door", map[string]plugins.ObjectInteractionHandler{
		"Unlock": s.unlockSideDoor,
		"Lock":   s.lockSideDoor,
	})
	// Tunnels.
	api.OnObjectInteractionNamed("Rocks", map[string]plugins.ObjectInteractionHandler{
		"Mine": s.mineRocks,
	})
	api.OnObjectInteractionNamed("Cave wall", map[string]plugins.ObjectInteractionHandler{
		"Collapse": s.collapseWall,
	})
	api.OnItemOnObjectNamed("Explosive potion", "Rocks", s.blastRocks, nil)
	api.OnItemOnObjectNamed("Explosive potion", "Cave wall", s.blastWall, nil)
	// Catapults.
	api.OnObjectInteractionNamed("Catapult", map[string]plugins.ObjectInteractionHandler{
		"Operate": s.operateCatapult,
		"Repair":  s.repairCatapultObject,
	})
	api.OnItemOnObjectNamed("Explosive potion", "Catapult", s.breakCatapult, nil)
	api.OnItemOnObjectNamed("Toolkit", "Catapult", s.repairCatapultItem, nil)
	api.OnInterfaceActionButton([]int{
		catapultUID(catapultBtnXUp), catapultUID(catapultBtnXDown),
		catapultUID(catapultBtnZUp), catapultUID(catapultBtnZDown),
	}, s.adjustAim)
	api.OnInterfaceActionButton([]int{catapultUID(catapultBtnFire)}, s.fireCatapult)
	// Barricades.
	api.OnItemActionNamed("Barricade", map[string]plugins.ItemActionHandler{
		"Set-up": s.setupBarricade,
	}, nil)
	api.OnNpcDeath(func(e *plugins.NpcDeathEvent) { s.releaseDeadBarricade(e.NPC) })
	api.OnNpcInteraction("Barricade", map[string]plugins.NpcInteractionHandler{
		"Burn":       s.requireManualBurn,
		"Extinguish": s.extinguishBarricade,
	})
	api.OnItemOnNpc(s.useItemOnBarricade, nil)
	// Explosives.
	api.OnItemDropPolicy(s.dropExplosive)
	// Ropes.
	api.OnItemOnObjectNamed("Rope", "Battlements", s.hangRope, nil)
	api.OnObjectInteractionNamed("Climbing Rope", map[string]plugins.ObjectInteractionHandler{
		"Climb": s.climbRope,
	})
	// Navigation.
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { s.removeCastleRails() })
	api.OnObjectRoute(s.mechObjectRoute)
	api.OnObjectInteraction(s.useCastleObject)
	api.OnCustomEvent("ladders:climb", s.claimCastleClimb)
	// Match reset rebuilds the castle (upstream
	// resetMatchState + the units' castlewars:reset hooks).
	api.OnCustomEvent("castlewars:reset", func(any) { s.resetMechanics() })
	// Per-tick processors (upstream inGameProcessors: door
	// swings and the plane-change door resend; mining,
	// delayed work and step-aside arrivals ride along).
	api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) { s.mechProcess(e.Player) })
}

// --- shared helpers -------------------------------------------

// mechRequirePlaying refuses castle-only actions outside a game,
// out loud (upstream requirePlaying).
func (s *state) mechRequirePlaying(p *game.Player) bool {
	if s.isPlaying(p) {
		return true
	}
	p.SendMessage("You can only do that during a game of Castle Wars.")
	return false
}

func (s *state) getTeamVar(t team, slot teamVarbit) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.teamVars[t][slot]
}

func (s *state) setTeamVar(t team, slot teamVarbit, value int) {
	s.mu.Lock()
	s.teamVars[t][slot] = value
	s.mu.Unlock()
}

// participants lists the in-game players (upstream
// gameArea.getPlayers for splash/crush purposes).
func (s *state) participants() []*game.Player {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*game.Player, 0, len(s.inGame))
	for p := range s.inGame {
		out = append(out, p)
	}
	return out
}

func snapshotOf(obj plugins.GameObject) objectSnapshot {
	return objectSnapshot{id: obj.ID(), loc: obj.Location(), typ: obj.Type(), face: obj.Face()}
}

// swapObject swaps one castle object for another (either
// may be nil) and remembers it, so the castle is rebuilt
// between games (upstream swapObject/restoreObjects).
func (s *state) swapObject(from, to *objectSnapshot) {
	if om := s.cwObjectManager(); om != nil {
		if from != nil {
			om.Deregister(game.NewGameObject(from.id, from.loc, from.typ, from.face, nil), true)
		}
		if to != nil {
			om.Register(game.NewGameObject(to.id, to.loc, to.typ, to.face, nil), true)
		}
	}
	m := s.mech()
	m.mu.Lock()
	m.swaps = append(m.swaps, objectSwap{from: from, to: to})
	m.mu.Unlock()
}

// resetMechanics rebuilds the castle on castlewars:reset:
// barricades removed, object swaps reversed, doors/ropes/
// tunnels/aims/attackers/miners/burns forgotten. Team vars
// and barricade counts are resetTeamVars' job (game.go);
// counts are re-synced here after removal.
func (s *state) resetMechanics() {
	m := s.mech()
	m.mu.Lock()
	barricades := make([]*game.NPC, 0, len(m.barricades))
	for npc := range m.barricades {
		barricades = append(barricades, npc)
	}
	swaps := m.swaps
	m.swaps = nil
	m.attackers = map[*game.Player]*doorAttack{}
	m.openSideDoors = map[team]*openSideDoor{}
	m.lastPlane = map[*game.Player]int{}
	m.miners = map[*game.Player]*miner{}
	m.aims = map[*game.Player]*catapultAim{}
	m.lastBotShot = map[*game.Player]int64{}
	m.burns = map[*game.NPC]*burnToken{}
	m.ropes = map[game.Location]game.Location{}
	m.pending = nil
	m.arrivals = nil
	for i := range m.tunnelLayer {
		m.tunnelLayer[i] = 2
	}
	m.mu.Unlock()

	for _, npc := range barricades {
		s.removeBarricade(npc)
	}
	if om := s.cwObjectManager(); om != nil {
		for i := len(swaps) - 1; i >= 0; i-- {
			if swaps[i].to != nil {
				to := swaps[i].to
				om.Deregister(game.NewGameObject(to.id, to.loc, to.typ, to.face, nil), true)
			}
			if swaps[i].from != nil {
				from := swaps[i].from
				om.Register(game.NewGameObject(from.id, from.loc, from.typ, from.face, nil), true)
			}
		}
	}
	s.syncBarricadeCounts()
}

// later runs fn after ticks game ticks (upstream later).
// Driven by mechProcess, so it needs a processing player;
// during a game there always is one, and the guards inside
// each callback cover a game that ended meanwhile.
func (s *state) later(ticks int, fn func()) {
	m := s.mech()
	m.mu.Lock()
	m.pending = append(m.pending, pendingFn{due: s.cycle() + int64(ticks), fn: fn})
	m.mu.Unlock()
}

// mechProcess is the per-player tick: delayed work and
// arrivals (once, whoever processes first), then this
// player's door swing, plane watch and mining.
func (s *state) mechProcess(p *game.Player) {
	if p == nil {
		return
	}
	s.runDue()
	if !s.isPlaying(p) {
		return
	}
	s.swingAtDoor(p)
	s.watchPlaneChange(p)
	s.processMiner(p)
}

func (s *state) runDue() {
	m := s.mech()
	now := s.cycle()
	m.mu.Lock()
	var due []func()
	keep := m.pending[:0]
	for _, pf := range m.pending {
		if pf.due <= now {
			due = append(due, pf.fn)
		} else {
			keep = append(keep, pf)
		}
	}
	m.pending = keep
	var arrived []func()
	keepArrivals := m.arrivals[:0]
	for _, a := range m.arrivals {
		switch {
		case a.player.Location() == a.target:
			arrived = append(arrived, a.fn)
		case now > a.deadline:
			// Never arrived; the callback's own revalidation
			// would refuse, so drop it.
		default:
			keepArrivals = append(keepArrivals, a)
		}
	}
	m.arrivals = keepArrivals
	m.mu.Unlock()
	for _, fn := range due {
		fn()
	}
	for _, fn := range arrived {
		fn()
	}
}

func hasToolkit(p *game.Player) bool {
	return p.Inventory().Contains(itemToolkit)
}

func damagePlayer(p *game.Player, amount int, source *game.Player) {
	hit := game.NewHitDamage(amount, game.HitMaskRed)
	if source != nil {
		hit.SetSource(&source.Mobile)
	}
	p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{hit})
}

// --- Doors ----------------------------------------------------

const (
	doorMaxHealth  = 100
	doorSwingTicks = 4
	doorHitMin     = 1
	doorHitMax     = 15
	pickLockChance = 6 // 1-in-6
)

// largeDoorOwner returns the team whose large-door leaf id
// is, or teamNone.
func largeDoorOwner(id int) team {
	for _, t := range []team{teamSaradomin, teamZamorak} {
		for _, leaf := range largeDoors[t].leaves {
			if leaf.id == id {
				return t
			}
		}
	}
	return teamNone
}

func brokenDoorOwner(id int) team {
	for _, t := range []team{teamSaradomin, teamZamorak} {
		for _, leaf := range largeDoors[t].broken {
			if leaf.id == id {
				return t
			}
		}
	}
	return teamNone
}

func sideDoorOwner(id int, open bool) team {
	for _, t := range []team{teamSaradomin, teamZamorak} {
		if open && sideDoors[t].openID == id {
			return t
		}
		if !open && sideDoors[t].lockedID == id {
			return t
		}
	}
	return teamNone
}

// mechDoorToggle answers door:toggle: the large-door guard
// (attackers may not swing the enemy door open) and then
// Navigation's castle climb claim for gates/stairs.
func (s *state) mechDoorToggle(payload any) {
	req, ok := payload.(*doors.DoorToggleEvent)
	if !ok || req == nil || req.Player == nil || req.Handled {
		return
	}
	owner := largeDoorOwner(req.ObjectID)
	if owner != teamNone && s.isPlaying(req.Player) &&
		s.teamOf(req.Player) != owner && !largeDoors[owner].insideY(req.Player.Location().Y) {
		req.Player.SendMessage("You can't open the other team's door, you have to attack it!")
		req.Handled = true
		return
	}
	if req.Object != nil && inGameBounds(req.Object.Location()) && s.climb(req.Player, req.Object) {
		req.Handled = true
	}
}

// attackDoor starts battering the enemy large door: every
// attacker chips at the shared 100hp pool (swingAtDoor).
func (s *state) attackDoor(e *plugins.ObjectInteractionEvent) bool {
	owner := largeDoorOwner(e.ObjectID)
	if owner == teamNone {
		return false
	}
	if !s.mechRequirePlaying(e.Player) {
		return true
	}
	if s.teamOf(e.Player) == owner {
		e.Player.SendMessage("You don't want to damage your own door!")
		return true
	}
	m := s.mech()
	m.mu.Lock()
	m.attackers[e.Player] = &doorAttack{owner: owner, from: e.Player.Location()}
	m.mu.Unlock()
	return true
}

func (s *state) swingAtDoor(p *game.Player) {
	m := s.mech()
	m.mu.Lock()
	attack := m.attackers[p]
	m.mu.Unlock()
	if attack == nil {
		return
	}
	health := s.getTeamVar(attack.owner, tvDoorHealth)
	if !s.isPlaying(p) || health <= 0 || p.Location() != attack.from {
		m.mu.Lock()
		delete(m.attackers, p)
		m.mu.Unlock()
		return
	}
	tick := attack.ticks
	attack.ticks++
	if tick%doorSwingTicks != 0 {
		return
	}
	p.PerformAnimation(p.GetAttackAnim(nil), 0)
	remaining := health - m.randInt(doorHitMin, doorHitMax)
	if remaining < 0 {
		remaining = 0
	}
	s.setTeamVar(attack.owner, tvDoorHealth, remaining)
	if remaining == 0 {
		s.breakDoor(attack.owner)
		m.mu.Lock()
		delete(m.attackers, p)
		m.mu.Unlock()
	}
}

// breakDoor drops both leaves into broken doors.
func (s *state) breakDoor(owner team) {
	door := largeDoors[owner]
	for i, leaf := range door.leaves {
		from := s.standingObject(leaf)
		to := door.broken[i]
		s.swapObject(&from, &to)
	}
}

// standingObject is the loc as it stands in the world, or
// the table snapshot when the registry has no copy (the
// upstream MapObjects.get ?? objectAt fallback).
func (s *state) standingObject(table objectSnapshot) objectSnapshot {
	if om := s.cwObjectManager(); om != nil {
		if obj := om.Get(table.id, table.loc); obj != nil {
			return snapshotOf(obj)
		}
	}
	return table
}

// repairDoor rebuilds a broken large door; the toolkit is
// not used up.
func (s *state) repairDoor(e *plugins.ObjectInteractionEvent) bool {
	owner := brokenDoorOwner(e.ObjectID)
	if owner == teamNone {
		return false
	}
	if !s.mechRequirePlaying(e.Player) {
		return true
	}
	if s.teamOf(e.Player) != owner {
		e.Player.SendMessage("You don't want to repair the other team's door.")
		return true
	}
	if !hasToolkit(e.Player) {
		e.Player.SendMessage("You need a toolkit to repair the door.")
		return true
	}
	door := largeDoors[owner]
	for i, broken := range door.broken {
		from := s.standingObject(broken)
		to := door.leaves[i]
		s.swapObject(&from, &to)
	}
	s.setTeamVar(owner, tvDoorHealth, doorMaxHealth)
	return true
}

// openSideDoor swings a side door open one tile out from
// its face and marks the overlay unlocked.
func (s *state) openSideDoor(owner team, obj plugins.GameObject) {
	m := s.mech()
	m.mu.Lock()
	_, already := m.openSideDoors[owner]
	m.mu.Unlock()
	if already || obj == nil {
		return
	}
	loc := obj.Location()
	face := obj.Face() & 3
	offset := coordOffsets[face]
	closed := snapshotOf(obj)
	opened := objectSnapshot{
		id:   sideDoors[owner].openID,
		loc:  game.Location{X: loc.X + offset[0], Y: loc.Y + offset[1], Z: loc.Z},
		typ:  obj.Type(),
		face: (face + 1) & 3,
	}
	s.swapObject(&closed, &opened)
	m.mu.Lock()
	m.openSideDoors[owner] = &openSideDoor{closed: closed, opened: opened}
	m.mu.Unlock()
	s.setTeamVar(owner, tvDoorUnlocked, 1)
}

// unlockSideDoor: defenders and anyone already inside open
// freely; an attacker outside picks the lock (1-in-6).
func (s *state) unlockSideDoor(e *plugins.ObjectInteractionEvent) bool {
	owner := sideDoorOwner(e.ObjectID, false)
	if owner == teamNone {
		return false
	}
	if !s.mechRequirePlaying(e.Player) {
		return true
	}
	if s.teamOf(e.Player) == owner || sideDoors[owner].insideX(e.Player.Location().X) {
		s.openSideDoor(owner, e.Object)
		return true
	}
	if s.mech().randInt(1, pickLockChance) != 1 {
		e.Player.SendMessage("You fail to pick the lock.")
		return true
	}
	e.Player.SendMessage("You successfully pick the lock.")
	s.openSideDoor(owner, e.Object)
	return true
}

// lockSideDoor closes an open side door again.
func (s *state) lockSideDoor(e *plugins.ObjectInteractionEvent) bool {
	owner := sideDoorOwner(e.ObjectID, true)
	m := s.mech()
	m.mu.Lock()
	door := m.openSideDoors[owner]
	m.mu.Unlock()
	if owner == teamNone || door == nil || !s.isPlaying(e.Player) {
		return false
	}
	opened, closed := door.opened, door.closed
	s.swapObject(&opened, &closed)
	m.mu.Lock()
	delete(m.openSideDoors, owner)
	m.mu.Unlock()
	s.setTeamVar(owner, tvDoorUnlocked, 0)
	return true
}

// doorObjectSender is the per-player loc send surface the
// plane-change resend uses.
type doorObjectSender interface {
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(x, y, z, typ, face int)
}

// watchPlaneChange resends both castles' large-door leaves
// after a plane change: a close that happened upstairs
// otherwise leaves stale leaves on the client.
func (s *state) watchPlaneChange(p *game.Player) {
	z := p.Location().Z
	m := s.mech()
	m.mu.Lock()
	previous, seen := m.lastPlane[p]
	m.lastPlane[p] = z
	m.mu.Unlock()
	if !seen || previous == z {
		return
	}
	s.resendLargeDoorState(p)
}

func (s *state) resendLargeDoorState(p *game.Player) {
	if p.Session == nil {
		return
	}
	sender, ok := p.Session.(doorObjectSender)
	if !ok {
		return
	}
	om := s.cwObjectManager()
	if om == nil {
		return
	}
	for _, t := range []team{teamSaradomin, teamZamorak} {
		spots := append([]objectSnapshot{}, largeDoors[t].leaves[:]...)
		spots = append(spots, largeDoors[t].open[:]...)
		for _, spot := range spots {
			loc := game.Location{X: spot.loc.X, Y: spot.loc.Y, Z: 0}
			if obj := om.Get(spot.id, loc); obj != nil {
				sender.SendObject(obj.ID(), loc.X, loc.Y, 0, obj.Type(), obj.Face())
			} else {
				sender.SendObjectRemoval(loc.X, loc.Y, 0, 0, 0)
			}
		}
	}
}

// routeCastleDoor approaches a castle door's threshold from
// the player's own side (open leaves swing inward).
func (s *state) routeCastleDoor(e *plugins.ObjectRouteEvent) {
	if e.Player == nil || e.Object == nil || e.SourceLocation.Z != 0 ||
		!inGameBounds(e.Object.Location()) {
		return
	}
	for _, t := range []team{teamSaradomin, teamZamorak} {
		door := largeDoors[t]
		for _, leaf := range append(append([]objectSnapshot{}, door.leaves[:]...), door.open[:]...) {
			if leaf.id != e.ObjectID {
				continue
			}
			inside := door.insideY(e.Player.Location().Y)
			y := 0
			if t == teamSaradomin {
				y = 3088
				if inside {
					y = 3087
				}
			} else {
				y = 3119
				if inside {
					y = 3120
				}
			}
			dest := game.Location{X: e.Object.Location().X, Y: y, Z: 0}
			e.Destination = &dest
			return
		}
	}
	owner := sideDoorOwner(e.ObjectID, false)
	if owner == teamNone {
		owner = sideDoorOwner(e.ObjectID, true)
	}
	if owner == teamNone {
		return
	}
	inside := sideDoors[owner].insideX(e.Player.Location().X)
	x, y := 0, 0
	if owner == teamSaradomin {
		x, y = 2414, 3073
		if inside {
			x = 2415
		}
	} else {
		x, y = 2385, 3134
		if inside {
			x = 2384
		}
	}
	dest := game.Location{X: x, Y: y, Z: 0}
	e.Destination = &dest
}

// --- Tunnels --------------------------------------------------

const tunnelPatchSize = 2

// patchAtRocksLoc returns the patch whose rock corner is
// loc, or -1.
func patchAtRocksLoc(loc game.Location) int {
	for i, patch := range tunnelPatches {
		if patch.rocks.X == loc.X && patch.rocks.Y == loc.Y {
			return i
		}
	}
	return -1
}

// patchAtWallLoc returns the patch one of whose cave-wall
// corners is loc, or -1.
func patchAtWallLoc(loc game.Location) int {
	for i, patch := range tunnelPatches {
		for _, wall := range patch.walls {
			if wall.X == loc.X && wall.Y == loc.Y {
				return i
			}
		}
	}
	return -1
}

// tunnelBlocked reports whether either rock layer stands on
// patch i: the object registry answers when installed, the
// tracked layer otherwise (and in tests).
func (s *state) tunnelBlocked(i int) bool {
	if om := s.cwObjectManager(); om != nil {
		at := tunnelPatches[i].rocks
		if om.Get(objRocksFull, at) != nil || om.Get(objRocksHalf, at) != nil {
			return true
		}
		// Registry present but no rocks: trust it only when
		// the tracked layer also says clear, so a region
		// that has not loaded its map locs yet does not
		// read as an open tunnel.
		m := s.mech()
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.tunnelLayer[i] > 0
	}
	m := s.mech()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tunnelLayer[i] > 0
}

func (s *state) setTunnelLayer(i, layer int) {
	m := s.mech()
	m.mu.Lock()
	m.tunnelLayer[i] = layer
	m.mu.Unlock()
}

// inTunnelPatch reports whether loc is inside patch i's
// 2x2 footprint.
func inTunnelPatch(i int, loc game.Location) bool {
	rocks := tunnelPatches[i].rocks
	return loc.Z == 0 &&
		loc.X >= rocks.X && loc.X < rocks.X+tunnelPatchSize &&
		loc.Y >= rocks.Y && loc.Y < rocks.Y+tunnelPatchSize
}

// isTunnelRockTile reports whether loc is where a tunnel's
// rocks stand or would fall (barricade placement refusal).
func (s *state) isTunnelRockTile(loc game.Location) bool {
	for i := range tunnelPatches {
		if inTunnelPatch(i, loc) {
			return true
		}
	}
	return false
}

// tunnelFlagDropTile is the tile a standard dropped at loc
// belongs on: loc itself outside every patch; ok=false
// (the standard goes home) while either rock layer stands;
// a cleared patch uses the inside floor corner in the
// patch's orientation, keeping the carrier's across-axis
// tile. flags.go dropCarriedFlag does not consult this yet
// (named gap in the file header).
func (s *state) tunnelFlagDropTile(loc game.Location) (game.Location, bool) {
	for i, patch := range tunnelPatches {
		if !inTunnelPatch(i, loc) {
			continue
		}
		if s.tunnelBlocked(i) {
			return game.Location{}, false
		}
		if patch.face == 0 {
			y := patch.rocks.Y + tunnelPatchSize
			if loc.Y == patch.rocks.Y {
				y = patch.rocks.Y - 1
			}
			return game.Location{X: loc.X, Y: y, Z: 0}, true
		}
		x := patch.rocks.X + tunnelPatchSize
		if loc.X == patch.rocks.X {
			x = patch.rocks.X - 1
		}
		return game.Location{X: x, Y: loc.Y, Z: 0}, true
	}
	return loc, true
}

// clearRocks removes one rock layer: the full pile drops to
// the half pile, the half pile clears and the owner's
// overlay tunnel varbit goes clear. Returns the remaining
// pile, or nil when the tunnel is open.
func (s *state) clearRocks(p *game.Player, object objectSnapshot, patchIdx int) *objectSnapshot {
	patch := tunnelPatches[patchIdx]
	if object.id == objRocksFull {
		remaining := objectSnapshot{id: objRocksHalf, loc: object.loc, typ: object.typ, face: object.face}
		s.swapObject(&object, &remaining)
		s.setTunnelLayer(patchIdx, 1)
		p.SendMessage("You manage to remove some of the rocks.")
		return &remaining
	}
	s.swapObject(&object, nil)
	s.setTunnelLayer(patchIdx, 0)
	s.setTeamVar(patch.owner, patch.slot, 1)
	p.SendMessage("You manage to clear the rest of the rocks.")
	return nil
}

// bestPickaxe asks the Mining plugin for the best pickaxe
// the player can use (mining:best-pickaxe).
func (s *state) bestPickaxe(p *game.Player) *mining.Pickaxe {
	req := &mining.BestPickaxeRequest{Player: p}
	s.emitEvent("mining:best-pickaxe", req)
	return req.Pickaxe
}

// miningInterval asks Mining for the ticks to the pickaxe's
// next attempt (mining:roll-interval), falling back to the
// pickaxe's own interval.
func (s *state) miningInterval(pickaxe *mining.Pickaxe) int {
	req := &mining.RollIntervalRequest{Pickaxe: pickaxe}
	s.emitEvent("mining:roll-interval", req)
	if req.Ticks != nil {
		return *req.Ticks
	}
	return pickaxe.AttemptIntervalTicks
}

// mineRocks starts mining a rock pile clear, one layer per
// pickaxe interval (processMiner drives it).
func (s *state) mineRocks(e *plugins.ObjectInteractionEvent) bool {
	return s.startMining(e, false)
}

// collapseWall starts mining a cave wall down onto the
// tunnel mouth.
func (s *state) collapseWall(e *plugins.ObjectInteractionEvent) bool {
	return s.startMining(e, true)
}

func (s *state) startMining(e *plugins.ObjectInteractionEvent, collapse bool) bool {
	if e.Object == nil {
		return false
	}
	patchIdx := patchAtRocksLoc(e.Object.Location())
	if collapse {
		patchIdx = patchAtWallLoc(e.Object.Location())
	}
	if patchIdx < 0 {
		return false
	}
	p := e.Player
	if !s.mechRequirePlaying(p) {
		return true
	}
	if collapse && s.tunnelBlocked(patchIdx) {
		p.SendMessage("The tunnel is already blocked.")
		return true
	}
	pickaxe := s.bestPickaxe(p)
	if pickaxe == nil {
		p.SendMessage("You need a pickaxe to mine these rocks.")
		return true
	}
	m := s.mech()
	m.mu.Lock()
	m.miners[p] = &miner{
		patch:     patchIdx,
		collapse:  collapse,
		remaining: snapshotOf(e.Object),
		start:     p.Location(),
		area:      p.PrivateArea(),
		ticks:     s.miningInterval(pickaxe),
	}
	m.mu.Unlock()
	p.PerformAnimation(pickaxe.Animation, 0)
	return true
}

func (s *state) stopMining(p *game.Player) {
	m := s.mech()
	m.mu.Lock()
	_, active := m.miners[p]
	delete(m.miners, p)
	m.mu.Unlock()
	if active {
		p.PerformAnimation(game.ResetAnimationID, 0)
	}
}

// processMiner is one mining tick: guards first (moved,
// dead, left the game, pickaxe gone, rocks gone), then the
// interval countdown, then a layer (or the collapse).
func (s *state) processMiner(p *game.Player) {
	m := s.mech()
	m.mu.Lock()
	mine := m.miners[p]
	m.mu.Unlock()
	if mine == nil {
		return
	}
	tool := s.bestPickaxe(p)
	movement := p.MovementQueue()
	stillStands := true
	if om := s.cwObjectManager(); om != nil && !mine.collapse {
		stillStands = om.Get(mine.remaining.id, mine.remaining.loc) != nil
	}
	if !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
		!s.isPlaying(p) || p.PrivateArea() != mine.area ||
		p.Location() != mine.start ||
		(movement != nil && movement.Size() > 0) ||
		p.ForceMovement() != nil || tool == nil || !stillStands {
		s.stopMining(p)
		return
	}
	mine.ticks--
	if mine.ticks > 0 {
		return
	}
	if mine.collapse {
		s.collapseTunnel(p, mine.patch, -1)
		s.stopMining(p)
		return
	}
	remaining := s.clearRocks(p, mine.remaining, mine.patch)
	if remaining == nil {
		s.stopMining(p)
		return
	}
	mine.remaining = *remaining
	mine.ticks = s.miningInterval(tool)
	p.PerformAnimation(tool.Animation, 0)
}

// blastRocks: an explosive potion clears one rock layer.
func (s *state) blastRocks(e *plugins.ItemOnObjectEvent) bool {
	if e.Object == nil {
		return false
	}
	patchIdx := patchAtRocksLoc(e.Object.Location())
	if patchIdx < 0 {
		return false
	}
	if !s.mechRequirePlaying(e.Player) {
		return true
	}
	e.Player.Inventory().DeleteAtSlot(e.ItemSlot, 1, true)
	s.clearRocks(e.Player, snapshotOf(e.Object), patchIdx)
	return true
}

// blastWall: an explosive potion on a cave wall collapses
// the tunnel (the potion is kept if it is already blocked).
func (s *state) blastWall(e *plugins.ItemOnObjectEvent) bool {
	if e.Object == nil {
		return false
	}
	patchIdx := patchAtWallLoc(e.Object.Location())
	if patchIdx < 0 {
		return false
	}
	if !s.mechRequirePlaying(e.Player) {
		return true
	}
	s.collapseTunnel(e.Player, patchIdx, e.ItemSlot)
	return true
}

// collapseTunnel brings the rocks back down, killing
// whoever stands under them. slot >= 0 consumes that
// inventory slot (the explosive potion); -1 is the mining
// collapse, which consumes nothing.
func (s *state) collapseTunnel(p *game.Player, patchIdx, slot int) {
	if s.tunnelBlocked(patchIdx) {
		p.SendMessage("The tunnel is already blocked.")
		return
	}
	if slot >= 0 {
		p.Inventory().DeleteAtSlot(slot, 1, true)
	}
	patch := tunnelPatches[patchIdx]
	rocks := objectSnapshot{id: objRocksFull, loc: patch.rocks, typ: 10, face: patch.face}
	s.swapObject(nil, &rocks)
	s.setTunnelLayer(patchIdx, 2)
	s.setTeamVar(patch.owner, patch.slot, 0)
	p.SendMessage("You've collapsed the tunnel!")
	for _, victim := range s.participants() {
		if inTunnelPatch(patchIdx, victim.Location()) {
			damagePlayer(victim, victim.Skills().CurrentLevel(game.SkillHitpoints), nil)
		}
	}
}

// --- Catapults ------------------------------------------------

const (
	catapultInterface    = 54
	catapultBtnFire      = 5
	catapultBtnZUp       = 6
	catapultBtnZDown     = 7
	catapultBtnXUp       = 18
	catapultBtnXDown     = 19
	catapultMarker       = 17
	catapultMarkerPx     = 2 // marker pixels per click
	catapultMaxClicks    = 30
	catapultSplashRadius = 2
	catapultSplashMin    = 5
	catapultSplashMax    = 15
	catapultProjectile   = 304
	catapultFlightTicks  = 3
	catapultReleaseAnim  = 441
	catapultResetAnim    = 442
	// Bot fire cooldown: upstream 4200ms, seven game ticks.
	catapultBotCooldownTicks = 7
)

func catapultUID(child int) int { return (catapultInterface << 16) | child }

// catapultOwner returns the team whose catapult (intact or
// broken) id is, or teamNone.
func catapultOwner(id int) team {
	for _, t := range []team{teamSaradomin, teamZamorak} {
		if catapults[t].id == id || catapults[t].brokenID == id {
			return t
		}
	}
	return teamNone
}

func catapultObject(owner team, broken bool, loc game.Location) objectSnapshot {
	c := catapults[owner]
	if broken {
		return objectSnapshot{id: c.brokenID, loc: loc, typ: 10, face: c.face}
	}
	return objectSnapshot{id: c.id, loc: loc, typ: 11, face: c.face}
}

// catapultSender is the interface send surface the aim
// screen uses. The digit models have no Go sender (named
// gap in the file header).
type catapultSender interface {
	SendInterface(id int)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendInterfacePosition(uid, x, y int)
	CloseInterface(groupID int)
}

func catapultSenderOf(p *game.Player) catapultSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(catapultSender)
	return sender
}

// showAim moves the target marker to the aim's landing
// tile (east/south for Zamorak, west/north for Saradomin).
func (s *state) showAim(p *game.Player) {
	m := s.mech()
	m.mu.Lock()
	aim := m.aims[p]
	m.mu.Unlock()
	if aim == nil {
		return
	}
	sender := catapultSenderOf(p)
	if sender == nil {
		return
	}
	c := catapults[aim.owner]
	sender.SendInterfacePosition(catapultUID(catapultMarker),
		c.markerX+c.step*catapultMarkerPx*aim.horizontal,
		c.markerY+c.step*catapultMarkerPx*aim.vertical)
}

// operateCatapult opens the aim interface for the owning
// team, rock in hand.
func (s *state) operateCatapult(e *plugins.ObjectInteractionEvent) bool {
	owner := catapultOwner(e.ObjectID)
	if owner == teamNone {
		return false
	}
	if !s.mechRequirePlaying(e.Player) {
		return true
	}
	if s.teamOf(e.Player) != owner {
		e.Player.SendMessage("You can't use the other team's catapult.")
		return true
	}
	if !e.Player.Inventory().Contains(itemRock) {
		e.Player.SendMessage("You need a rock to launch from the catapult.")
		return true
	}
	m := s.mech()
	m.mu.Lock()
	m.aims[e.Player] = &catapultAim{owner: owner}
	m.mu.Unlock()
	if sender := catapultSenderOf(e.Player); sender != nil {
		sender.SendInterface(catapultInterface)
		for _, child := range []int{catapultBtnFire, catapultBtnZUp, catapultBtnZDown, catapultBtnXUp, catapultBtnXDown} {
			sender.SendInterfaceFlagsRange(catapultUID(child), 0, 0, 1<<1)
		}
	}
	s.showAim(e.Player)
	return true
}

// adjustAim moves one aim axis by one click, clamped 0-30.
func (s *state) adjustAim(e *plugins.InterfaceActionClickEvent) bool {
	m := s.mech()
	m.mu.Lock()
	aim := m.aims[e.Player]
	m.mu.Unlock()
	if aim == nil {
		return false
	}
	switch e.ButtonID & 0xffff {
	case catapultBtnXUp:
		aim.horizontal = clampClicks(aim.horizontal + 1)
	case catapultBtnXDown:
		aim.horizontal = clampClicks(aim.horizontal - 1)
	case catapultBtnZUp:
		aim.vertical = clampClicks(aim.vertical + 1)
	case catapultBtnZDown:
		aim.vertical = clampClicks(aim.vertical - 1)
	}
	s.showAim(e.Player)
	return true
}

func clampClicks(n int) int {
	if n < 0 {
		return 0
	}
	if n > catapultMaxClicks {
		return catapultMaxClicks
	}
	return n
}

// landingTile maps aim clicks to the rock's landing tile:
// two clicks per tile from the (0,0) landing.
func landingTile(aim catapultAim) game.Location {
	c := catapults[aim.owner]
	return game.Location{
		X: c.landing.X + c.step*(aim.horizontal/2),
		Y: c.landing.Y - c.step*(aim.vertical/2),
		Z: 0,
	}
}

// splashCatapult damages everyone in the 5x5 landing area,
// whichever team they are on.
func (s *state) splashCatapult(target game.Location) {
	for _, victim := range s.participants() {
		at := victim.Location()
		if at.Z == target.Z &&
			abs(at.X-target.X) <= catapultSplashRadius &&
			abs(at.Y-target.Y) <= catapultSplashRadius {
			damagePlayer(victim, s.mech().randInt(catapultSplashMin, catapultSplashMax), nil)
		}
	}
}

// objectAnimSender plays a loc animation for one viewer.
type objectAnimSender interface {
	SendObjectAnimation(objID, x, y, z, objType, objFace, animID int)
}

// animateCatapult swings the machine itself for every
// participant who can see it.
func (s *state) animateCatapult(owner team, animID int) {
	c := catapults[owner]
	obj := catapultObject(owner, false, c.at)
	if om := s.cwObjectManager(); om != nil {
		if standing := om.Get(c.id, c.at); standing != nil {
			obj = snapshotOf(standing)
		}
	}
	for _, viewer := range s.participants() {
		if viewer.Session == nil {
			continue
		}
		if sender, ok := viewer.Session.(objectAnimSender); ok {
			sender.SendObjectAnimation(obj.id, obj.loc.X, obj.loc.Y, obj.loc.Z, obj.typ, obj.face, animID)
		}
	}
}

// launchRock flies one rock: swing, projectile, splash and
// reset swing on arrival.
func (s *state) launchRock(owner team, target game.Location) {
	c := catapults[owner]
	s.animateCatapult(owner, catapultReleaseAnim)
	game.NewProjectile(c.from, target, nil, catapultProjectile, 0, 100, 50, 5, nil).SendProjectile()
	s.later(catapultFlightTicks, func() {
		s.splashCatapult(target)
		s.animateCatapult(owner, catapultResetAnim)
	})
}

// fireCatapult launches the aimed rock, if the player is
// still in the game with a rock in hand.
func (s *state) fireCatapult(e *plugins.InterfaceActionClickEvent) bool {
	m := s.mech()
	m.mu.Lock()
	aim := m.aims[e.Player]
	delete(m.aims, e.Player)
	m.mu.Unlock()
	if sender := catapultSenderOf(e.Player); sender != nil {
		sender.CloseInterface(catapultInterface)
	}
	if aim == nil || !s.isPlaying(e.Player) || !e.Player.Inventory().Contains(itemRock) {
		return true
	}
	e.Player.Inventory().Delete(itemRock, 1)
	s.launchRock(aim.owner, landingTile(*aim))
	return true
}

// breakCatapult: an explosive potion breaks the enemy
// catapult.
func (s *state) breakCatapult(e *plugins.ItemOnObjectEvent) bool {
	owner := catapultOwner(e.ObjectID)
	if owner == teamNone || e.ObjectID != catapults[owner].id || e.Object == nil {
		return false
	}
	if !s.mechRequirePlaying(e.Player) {
		return true
	}
	if s.teamOf(e.Player) == owner {
		e.Player.SendMessage("You don't want to destroy your team's catapult.")
		return true
	}
	e.Player.Inventory().DeleteAtSlot(e.ItemSlot, 1, true)
	from := snapshotOf(e.Object)
	to := catapultObject(owner, true, e.Object.Location())
	s.swapObject(&from, &to)
	s.setTeamVar(owner, tvCatapultBroken, 1)
	return true
}

func (s *state) repairCatapultObject(e *plugins.ObjectInteractionEvent) bool {
	return s.repairCatapult(e.Player, e.ObjectID, e.Object)
}

func (s *state) repairCatapultItem(e *plugins.ItemOnObjectEvent) bool {
	return s.repairCatapult(e.Player, e.ObjectID, e.Object)
}

// repairCatapult rebuilds your own broken catapult with a
// toolkit, which is not used up.
func (s *state) repairCatapult(p *game.Player, objectID int, obj plugins.GameObject) bool {
	owner := catapultOwner(objectID)
	if owner == teamNone || objectID != catapults[owner].brokenID || obj == nil {
		return false
	}
	if !s.mechRequirePlaying(p) {
		return true
	}
	if s.teamOf(p) != owner {
		p.SendMessage("You don't want to repair the other team's catapult.")
		return true
	}
	if !hasToolkit(p) {
		p.SendMessage("You need a toolkit to repair the catapult.")
		return true
	}
	from := snapshotOf(obj)
	to := catapultObject(owner, false, obj.Location())
	s.swapObject(&from, &to)
	s.setTeamVar(owner, tvCatapultBroken, 0)
	return true
}

// clicksForTarget inverts the landing mapping for scripted
// fire: the landing tile nearest (x, y) the aim can reach.
func clicksForTarget(owner team, x, y int) game.Location {
	c := catapults[owner]
	clicks := func(steps int) int {
		k := steps
		if k < 0 {
			k = 0
		}
		if k > catapultMaxClicks/2 {
			k = catapultMaxClicks / 2
		}
		n := k*2 + 1
		if n > catapultMaxClicks {
			n = catapultMaxClicks
		}
		return n
	}
	return landingTile(catapultAim{
		horizontal: clicks(c.step * (x - c.landing.X)),
		vertical:   clicks(-c.step * (y - c.landing.Y)),
		owner:      owner,
	})
}

// cwCatapultBotFire is scripted fire for the slice 3 bot
// crew: same rock/projectile/splash as the interface, aimed
// straight at the tile. False when the machine is not
// ready (broken, no rock, cooling down, not playing).
func (s *state) cwCatapultBotFire(p *game.Player, x, y int) bool {
	if p == nil || !s.isPlaying(p) {
		return false
	}
	owner := s.teamOf(p)
	if owner == teamNone {
		return false
	}
	m := s.mech()
	m.mu.Lock()
	readyAt := m.lastBotShot[p]
	m.mu.Unlock()
	if s.cycle() < readyAt {
		return false
	}
	if s.getTeamVar(owner, tvCatapultBroken) == 1 {
		return false
	}
	if !p.Inventory().Contains(itemRock) {
		return false
	}
	m.mu.Lock()
	m.lastBotShot[p] = s.cycle() + catapultBotCooldownTicks
	m.mu.Unlock()
	p.Inventory().Delete(itemRock, 1)
	s.launchRock(owner, clicksForTarget(owner, x, y))
	return true
}

// --- Barricades -----------------------------------------------

// burnTicks is how long a lit barricade burns before it
// collapses (the Wiki gives no figure; upstream's value).
const burnTicks = 10

// isBarricade reports whether npc is a tracked barricade.
func (s *state) isBarricade(npc *game.NPC) bool {
	if npc == nil {
		return false
	}
	m := s.mech()
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.barricades[npc]
	return ok
}

func (s *state) barricadeTeamCount(t team) int {
	m := s.mech()
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, owner := range m.barricades {
		if owner == t {
			n++
		}
	}
	return n
}

// syncBarricadeCounts feeds the tracked counts into the
// status overlay vars (barricadeCountVarbit + text).
func (s *state) syncBarricadeCounts() {
	s.mu.Lock()
	s.barricadeCount[teamSaradomin] = s.barricadeTeamCount(teamSaradomin)
	s.barricadeCount[teamZamorak] = s.barricadeTeamCount(teamZamorak)
	s.mu.Unlock()
	s.updateOverlays()
}

// trackBarricade records a placed barricade: it never
// fights back and never respawns.
func (s *state) trackBarricade(npc *game.NPC, t team) {
	npc.SetSkipDefaultRespawn(true)
	game.SetCombatFlag(&npc.Mobile, game.CombatFlagNoRetaliate, true)
	if queue := npc.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
		queue.Reset(true)
	}
	m := s.mech()
	m.mu.Lock()
	m.barricades[npc] = t
	m.mu.Unlock()
	s.syncBarricadeCounts()
}

// releaseBarricade stops tracking a barricade (death or
// removal) and re-syncs the overlay count.
func (s *state) releaseBarricade(npc *game.NPC) {
	m := s.mech()
	m.mu.Lock()
	_, tracked := m.barricades[npc]
	delete(m.barricades, npc)
	delete(m.burns, npc)
	m.mu.Unlock()
	if tracked {
		game.SetCombatFlag(&npc.Mobile, game.CombatFlagNoRetaliate, false)
		s.syncBarricadeCounts()
	}
}

// removeBarricade releases and despawns a barricade.
func (s *state) removeBarricade(npc *game.NPC) {
	s.releaseBarricade(npc)
	npc.SetSkipDefaultRespawn(true)
	m := s.mech()
	if m.removeOverride != nil {
		m.removeOverride(npc)
		return
	}
	if s.api != nil {
		s.api.RemoveNpc(npc)
	}
}

// releaseDeadBarricade is the npc-death hook: a barricade
// beaten down frees its team's slot.
func (s *state) releaseDeadBarricade(npc *game.NPC) {
	if !s.isBarricade(npc) {
		return
	}
	npc.SetSkipDefaultRespawn(true)
	s.releaseBarricade(npc)
}

// barricadeTileBlocked approximates upstream's
// RegionManager.blocked + isNpcOccupyingTile placement
// checks (named gap): a solid object on the tile, or a
// tracked barricade already there.
func (s *state) barricadeTileBlocked(p *game.Player, loc game.Location) bool {
	m := s.mech()
	m.mu.Lock()
	for npc := range m.barricades {
		if npc.Location() == loc {
			m.mu.Unlock()
			return true
		}
	}
	m.mu.Unlock()
	if om := s.cwObjectManager(); om != nil {
		for _, obj := range append(om.ObjectsAt(loc), om.MapObjectsAt(loc)...) {
			if obj.Type() == 10 || obj.Type() == 11 {
				return true
			}
		}
	}
	return false
}

// setupBarricade sets a barricade up on the player's tile,
// up to the per-team cap.
func (s *state) setupBarricade(e *plugins.PluginItemActionEvent) bool {
	p := e.Player
	loc := p.Location()
	t := s.teamOf(p)
	if !s.isPlaying(p) || !inGameBounds(loc) {
		p.SendMessage("You can only set up barricades during a Castle Wars game.")
		return true
	}
	if s.barricadeTileBlocked(p, loc) || cwIsSteppingStone(loc) || s.isTunnelRockTile(loc) {
		p.SendMessage("You can't set up a barricade here.")
		return true
	}
	if s.barricadeTeamCount(t) >= s.barricadeLimit() {
		p.SendMessage(fmt.Sprintf("Your team already has %d barricades set up.", s.barricadeLimit()))
		return true
	}
	var npc *game.NPC
	if override := s.mech().spawnOverride; override != nil {
		npc = override(barricadeNPC[t], loc)
	} else if s.api != nil {
		npc = s.api.SpawnNpc(barricadeNPC[t], loc, nil)
	}
	if npc == nil {
		p.SendMessage("You can't set up another barricade right now.")
		return true
	}
	s.trackBarricade(npc, t)
	p.Inventory().Delete(itemBarricade, 1)
	return true
}

func isBurningBarricade(npc *game.NPC) bool {
	return npc.ContentID() != npc.ID
}

// stepBesideBarricade resolves an interaction from on top
// of the barricade: step to a free adjacent tile first.
// With onArrival the step is walked and the callback runs
// on arrival (blow-up); without, the step is queued and
// the caller applies immediately (burn/extinguish), as
// upstream does.
func (s *state) stepBesideBarricade(p *game.Player, npc *game.NPC, onArrival func()) bool {
	if p.Location() != npc.Location() {
		return true
	}
	loc := p.Location()
	queue := p.MovementQueue()
	for _, step := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		next := loc.Add(step[0], step[1])
		if queue != nil && !queue.CanWalkTo(next, loc) {
			continue
		}
		if s.barricadeAt(next) {
			continue
		}
		if queue != nil {
			queue.AddSteps(next)
		}
		if onArrival != nil {
			m := s.mech()
			m.mu.Lock()
			m.arrivals = append(m.arrivals, arrival{
				player: p, target: next,
				deadline: s.cycle() + 10, fn: onArrival,
			})
			m.mu.Unlock()
			return false
		}
		return true
	}
	p.SendMessage("You need room to stand beside the barricade.")
	return false
}

func (s *state) barricadeAt(loc game.Location) bool {
	m := s.mech()
	m.mu.Lock()
	defer m.mu.Unlock()
	for npc := range m.barricades {
		if npc.Location() == loc {
			return true
		}
	}
	return false
}

// blowUpBarricade: an explosive potion destroys a barricade
// outright, but not while it is burning.
func (s *state) blowUpBarricade(p *game.Player, npc *game.NPC, slot int) {
	if !s.isBarricade(npc) || npc.CurrentHitpoints() <= 0 {
		return
	}
	if isBurningBarricade(npc) {
		p.SendMessage("You can't blow up a burning barricade.")
		return
	}
	if !s.stepBesideBarricade(p, npc, func() {
		item := p.Inventory().ItemAt(slot)
		at, npcAt := p.Location(), npc.Location()
		if p.PrivateArea() == npc.PrivateArea() && at.Z == npcAt.Z &&
			abs(at.X-npcAt.X) <= 1 && abs(at.Y-npcAt.Y) <= 1 &&
			item.ID() == itemExplosivePotion && item.Amount() > 0 {
			s.blowUpBarricade(p, npc, slot)
		}
	}) {
		return
	}
	p.Inventory().DeleteAtSlot(slot, 1, true)
	// The exploding-vial graphic has no Go spotanim-name
	// resolver (named gap in the file header).
	s.removeBarricade(npc)
}

// burnBarricade lights a barricade with a tinderbox; it
// burns down after burnTicks unless extinguished.
func (s *state) burnBarricade(p *game.Player, npc *game.NPC) bool {
	if !s.isBarricade(npc) || isBurningBarricade(npc) {
		return false
	}
	if !p.Inventory().Contains(itemTinderbox) {
		return false
	}
	if !s.stepBesideBarricade(p, npc, nil) {
		return true
	}
	token := &burnToken{}
	m := s.mech()
	m.mu.Lock()
	m.burns[npc] = token
	m.mu.Unlock()
	npc.SetNpcTransformationID(npc.ID + 1)
	s.later(burnTicks, func() {
		m.mu.Lock()
		current := m.burns[npc]
		m.mu.Unlock()
		if current == token && s.isBarricade(npc) && isBurningBarricade(npc) {
			s.removeBarricade(npc)
		}
	})
	return true
}

// requireManualBurn: the Burn option itself does nothing;
// lighting takes an explicit tinderbox/potion use.
func (s *state) requireManualBurn(e *plugins.NpcInteractionEvent) bool {
	if !s.isBarricade(e.NPC) {
		return false
	}
	e.Player.SendMessage("Use a tinderbox or explosive potion on the barricade.")
	return true
}

// extinguishBarricade puts a burning barricade out with a
// bucket of water, leaving the empty bucket.
func (s *state) extinguishBarricade(e *plugins.NpcInteractionEvent) bool {
	p, npc := e.Player, e.NPC
	if !s.isBarricade(npc) || !isBurningBarricade(npc) {
		return false
	}
	if !p.Inventory().Contains(itemBucketOfWater) {
		p.SendMessage("You need a bucket of water to put out the fire.")
		return true
	}
	if !s.stepBesideBarricade(p, npc, nil) {
		return true
	}
	p.Inventory().Delete(itemBucketOfWater, 1)
	p.Inventory().Adds(itemBucket, 1)
	npc.SetNpcTransformationID(-1)
	m := s.mech()
	m.mu.Lock()
	delete(m.burns, npc)
	m.mu.Unlock()
	return true
}

// useItemOnBarricade routes tinderbox / explosive potion /
// bucket of water uses on a barricade.
func (s *state) useItemOnBarricade(e *plugins.PluginItemOnNpcEvent) {
	if !s.isBarricade(e.Target) {
		return
	}
	switch e.ItemID {
	case itemExplosivePotion:
		s.blowUpBarricade(e.Player, e.Target, e.Slot)
	case itemTinderbox:
		s.burnBarricade(e.Player, e.Target)
	case itemBucketOfWater:
		s.extinguishBarricade(&plugins.NpcInteractionEvent{Player: e.Player, NPC: e.Target})
	default:
		return
	}
	e.Handled = true
}

// --- Explosives -----------------------------------------------

// explosiveDropDamage is what a dropped explosive vial does
// to its owner, lethal hits included.
const explosiveDropDamage = 15

// dropExplosive: dropping an explosive potion in the arena
// blows it up in the dropper's face instead.
func (s *state) dropExplosive(e *plugins.ItemDropEvent) {
	p := e.Player
	if e.ItemID != itemExplosivePotion || !s.isPlaying(p) || !inGameBounds(p.Location()) {
		return
	}
	p.Inventory().DeleteAtSlot(e.Slot, 1, true)
	e.DropToGround = false
	e.Handled = true
	// The exploding-vial graphic has no Go spotanim-name
	// resolver (named gap in the file header).
	p.ForceChat("Ow!")
	damagePlayer(p, explosiveDropDamage, p)
}

// --- Ropes ----------------------------------------------------

const (
	ropeObjectType = 4
	climbUpAnim    = 828 // agility CLIMB_UP
)

// hangRope hangs a climbing rope down the outside of a
// battlement. It only goes up and can't be cut down, so it
// stays until the game ends (reset forgets it).
func (s *state) hangRope(e *plugins.ItemOnObjectEvent) bool {
	if !s.isPlaying(e.Player) || e.Object == nil {
		return false
	}
	battlement := e.Object.Location()
	face := e.Object.Face() & 3
	offset := coordOffsets[face]
	ropeTile := game.Location{X: battlement.X + offset[0], Y: battlement.Y + offset[1], Z: 0}
	m := s.mech()
	m.mu.Lock()
	_, exists := m.ropes[ropeTile]
	m.mu.Unlock()
	if exists {
		e.Player.SendMessage("There's already a rope there.")
		return true
	}
	e.Player.Inventory().DeleteAtSlot(e.ItemSlot, 1, true)
	rope := objectSnapshot{id: objClimbingRope, loc: ropeTile, typ: ropeObjectType, face: (face + 2) & 3}
	s.swapObject(nil, &rope)
	m.mu.Lock()
	m.ropes[ropeTile] = battlement
	m.mu.Unlock()
	return true
}

// climbRope climbs a hung rope to its battlement tile.
func (s *state) climbRope(e *plugins.ObjectInteractionEvent) bool {
	if e.Object == nil {
		return false
	}
	m := s.mech()
	m.mu.Lock()
	top, ok := m.ropes[e.Object.Location()]
	m.mu.Unlock()
	if !ok || !s.isPlaying(e.Player) {
		return false
	}
	p := e.Player
	p.PerformAnimation(climbUpAnim, 0)
	s.later(1, func() { game.MovePlayerTo(p, top) })
	return true
}

// --- Navigation -----------------------------------------------

// removeCastleRails deregisters the cache-nameless
// inner-ladder rails at startup, keeping the staircase
// battlements and their collision intact.
func (s *state) removeCastleRails() {
	om := s.cwObjectManager()
	if om == nil {
		return
	}
	for _, loc := range castleRailTiles {
		for _, obj := range om.MapObjectsAt(loc) {
			if obj.Type() >= 0 && obj.Type() <= 3 && castleRailIDs[obj.ID()] {
				om.Deregister(obj, true)
			}
		}
	}
}

// canEnterRespawn refuses to carry a standard into either
// respawn room; exits remain usable.
func (s *state) canEnterRespawn(p *game.Player, dest game.Location) bool {
	for _, t := range []team{teamSaradomin, teamZamorak} {
		if teams[t].respawnBounds.Inside(dest) && s.cwCarriedFlagTeam(p) != teamNone {
			p.SendMessage("You cannot take a standard into the respawn room.")
			return false
		}
	}
	return true
}

// climbTo moves a player straight to a castle stair/ladder
// destination, so another click can follow next tick.
func (s *state) climbTo(p *game.Player, dest game.Location) {
	if !s.canEnterRespawn(p, dest) {
		return
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	game.MovePlayerTo(p, dest)
}

// climb routes one castle object click to its fixed tile;
// true when the object is one of the castle's.
func (s *state) climb(p *game.Player, obj plugins.GameObject) bool {
	if obj == nil {
		return false
	}
	id := obj.ID()
	loc := obj.Location()
	if routes, ok := climbRoutes[id]; ok {
		for _, r := range routes {
			if loc == r.from {
				s.climbTo(p, r.to)
				return true
			}
		}
		// Only a matching pair claims the click; the
		// battlement stairs fall through to their fixed
		// moves below instead of the generic prompt.
	}
	if dest, ok := fixedMoves[id]; ok {
		s.climbTo(p, dest)
		return true
	}
	if trapdoor, ok := trapdoorRoutes[id]; ok {
		if s.teamOf(p) == trapdoor.blocked {
			p.SendMessage(enemySpawnMessage)
			return true
		}
		s.climbTo(p, trapdoor.to)
		return true
	}
	x := p.Location().X
	switch {
	case id == objStaircase17 && loc == (game.Location{X: 2417, Y: 3074, Z: 0}):
		if x == 2416 {
			s.climbTo(p, game.Location{X: 2417, Y: 3077, Z: 0})
		} else {
			s.climbTo(p, game.Location{X: 2416, Y: 3074, Z: 0})
		}
		return true
	case id == objStaircase18 && loc == (game.Location{X: 2382, Y: 3131, Z: 0}):
		if x >= 2383 && x <= 2385 {
			s.climbTo(p, game.Location{X: 2382, Y: 3130, Z: 0})
		} else {
			s.climbTo(p, game.Location{X: 2383, Y: 3133, Z: 0})
		}
		return true
	case id == objGate26:
		if loc == (game.Location{X: 2399, Y: 3099, Z: 0}) {
			s.climbTo(p, game.Location{X: 2399, Y: 9500, Z: 0})
		} else {
			s.climbTo(p, game.Location{X: 2400, Y: 9507, Z: 0})
		}
		return true
	}
	return false
}

// passEnergyBarrier walks a player through their own
// team's respawn barrier, one tile per tick.
func (s *state) passEnergyBarrier(p *game.Player, obj plugins.GameObject, barrier energyBarrier) {
	if s.teamOf(p) != barrier.owner {
		p.SendMessage(enemySpawnMessage)
		return
	}
	if part := s.participantOf(p); part != nil {
		part.idleTicks = spawnIdleTicks
	}
	here := p.Location()
	for _, c := range barrier.crossings {
		if obj.Location() != c.at || here != c.from {
			continue
		}
		if s.canEnterRespawn(p, c.to) && !agility.IsBusy(p) {
			// The leading wait keeps it to one tile per tick.
			agility.RunObstacle(p, obj, []agility.ObstacleStep{
				agility.WaitStep(1),
				agility.WalkStep(c.to),
			}, false)
		}
		return
	}
}

// routeToBarrier walks to the barrier tile on the player's
// side before passing through it.
func (s *state) routeToBarrier(e *plugins.ObjectRouteEvent) {
	barrier, ok := energyBarriers[e.ObjectID]
	if !ok || e.Object == nil {
		return
	}
	best := -1
	bestDist := 0
	for i, c := range barrier.crossings {
		if e.Object.Location() != c.at {
			continue
		}
		dist := abs(c.from.X-e.SourceLocation.X) + abs(c.from.Y-e.SourceLocation.Y)
		if best < 0 || dist < bestDist {
			best, bestDist = i, dist
		}
	}
	if best >= 0 {
		dest := barrier.crossings[best].from
		e.Destination = &dest
	}
}

// mechObjectRoute is the object-route hook: castle doors
// first, then energy barriers (disjoint ids).
func (s *state) mechObjectRoute(e *plugins.ObjectRouteEvent) {
	s.routeCastleDoor(e)
	if e.Destination == nil {
		s.routeToBarrier(e)
	}
}

// hopSteppingStone hops one stone toward the clicked one.
func (s *state) hopSteppingStone(p *game.Player, obj plugins.GameObject) {
	here := p.Location()
	target := obj.Location()
	if target.X == here.X && target.Y == here.Y {
		p.SendMessage("You are standing on the rock you clicked.")
		return
	}
	dx, dy := sign(target.X-here.X), sign(target.Y-here.Y)
	if dx != 0 && dy != 0 {
		p.SendMessage("Can't reach that.")
		return
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.AddSteps(here.Add(dx, dy))
	}
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}

// useCastleObject is Navigation's plain object hook:
// barriers, stepping stones and castle climbs inside the
// arena. Anything else falls through.
func (s *state) useCastleObject(e *plugins.ObjectInteractionEvent) {
	if e.Player == nil || e.Object == nil || !inGameBounds(e.Object.Location()) {
		return
	}
	if barrier, ok := energyBarriers[e.ObjectID]; ok {
		s.passEnergyBarrier(e.Player, e.Object, barrier)
		e.Handled = true
		return
	}
	if e.ObjectID == objSteppingStone {
		s.hopSteppingStone(e.Player, e.Object)
		e.Handled = true
		return
	}
	if s.climb(e.Player, e.Object) {
		e.Handled = true
	}
}

// claimCastleClimb answers ladders:climb: castle stairs and
// ladders lead to fixed tiles, claimed before the generic
// up/down prompt.
func (s *state) claimCastleClimb(payload any) {
	req, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || req == nil || req.Player == nil || req.Object == nil || req.Handled {
		return
	}
	if inGameBounds(req.Object.Location()) && s.climb(req.Player, req.Object) {
		req.Handled = true
	}
}
