// The trial courses' waters and lost supplies:
// Supplies.BarracudaTrials.js (crates sailed past),
// Hazards.BarracudaTrials.js (rapids and fetid pools, for
// any boat sailing the courses) and
// StormClouds.BarracudaTrials.js (the Storm Tempor's
// lightning clouds).
//
// Boat damage is ShipCombat.Sailing.js damagePlayerBoat
// over seacombat/BoatHp.SeaCombat.js damage, replicated
// trial-locally until slice G lands its BoatHp helper: the
// HP varbits and the sinking escape are here; the hitsplat
// on the boat's HP-bar NPC is slice G's and degrades until
// it lands.
package sailing

import (
	"math"

	"osrs-go-server/internal/game"
)

// Supplies constants (Supplies.BarracudaTrials.js).
const (
	trialPickupRange     = 4
	trialProjectileCrate = 3497
	trialSoundCrate      = 10703
	trialPathSamples     = 4
)

// Hazards constants (Hazards.BarracudaTrials.js).
const (
	trialSoundRapids    = 10698
	trialSoundWeakHelm  = 10700
	trialWeakHelmDamage = 15
	trialRapidStep      = 64
	trialRapidsTicks    = 16
	trialPoolSpeed      = 64
	trialPoolTicks      = 6
)

// trialRapids is RAPIDS: loc id -> name and tier.
var trialRapids = map[int]struct {
	name string
	tier int
}{
	60352: {"gentle", 1},
	60353: {"strong", 2},
	60354: {"powerful", 3},
	60355: {"deadly", 4},
}

// trialFetid is FETID (Hazards).
var trialFetid = map[int]bool{60358: true, 60359: true, 60360: true, 60361: true, 60362: true, 60363: true}

// trialRapidSteps is RAPID_STEPS: each rapid's extra by
// tier, in half-tile steps (Hazards).
var trialRapidSteps = map[int]int{1: 1, 2: 2, 3: 3, 4: 4}

// StormClouds constants (StormClouds.BarracudaTrials.js).
const (
	trialCloudNPC      = 15490
	trialStrikeNPC     = 15491
	trialSeqGrow       = 8876
	trialSeqCharge     = 8877
	trialSeqShrink     = 8879
	trialSeqAttack     = 13141
	trialSoundStrike   = 10700
	trialStrikeRange   = 3
	trialStrikeTicks   = 2
	trialStrikeSlow    = -64
	trialStrikeSlowFor = 5
	trialCloudWander   = 2
	trialCloudWalkAt   = 19
)

// trialStrikeDamage is DAMAGE [3, 5] (StormClouds).
var trialStrikeDamage = [2]int{3, 5}

// trialCloudWalkSteps is WALK_STEPS [1, 4] (StormClouds).
var trialCloudWalkSteps = [2]int{1, 4}

// trialStrikeMessage is STRIKE_MESSAGE (StormClouds).
const trialStrikeMessage = "<col=ff3045>A lightning strike reduces the speed of the boat!"

// trialCloudCycle is CYCLE: [tick, sequence, strikes]
// (StormClouds).
var trialCloudCycle = []struct {
	at      int
	seq     int
	strikes bool
}{
	{0, trialSeqGrow, false},
	{5, trialSeqCharge, false},
	{9, trialSeqAttack, true},
	{10, trialSeqCharge, false},
	{13, trialSeqAttack, true},
	{14, trialSeqShrink, false},
}

// trialCloudCycleLength is CYCLE_LENGTH [31, 35]
// (StormClouds).
var trialCloudCycleLength = [2]int{31, 35}

// trialHazardState is the per-boat rapids/pools state
// (Hazards stateOf).
type trialHazardState struct {
	stacks      int
	lastRapid   *trialMapLoc
	rapidsUntil int
	inPool      *trialMapLoc
	poolUntil   int
	boosted     bool
}

// trialCloud is one lightning cloud (StormClouds clouds).
type trialCloud struct {
	npc  *game.NPC
	home game.Location
	tick int
	next int
}

// trialRandomBetween is StormClouds randomBetween.
func trialRandomBetween(bounds [2]int) int {
	return bounds[0] + int(mathRandFloat64()*float64(bounds[1]-bounds[0]+1))
}

// ---------------------------------------------------------------------------
// Lost supplies (Supplies.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// trialPathTiles is the tiles the boat's centre passed
// this tick (Supplies pathTiles).
func trialPathTiles(boat *game.Boat) [][2]int {
	tiles := make([][2]int, 0, trialPathSamples+1)
	for i := 0; i <= trialPathSamples; i++ {
		fineX := float64(boat.PrevFineX) + float64(boat.FineX-boat.PrevFineX)*float64(i)/trialPathSamples
		fineY := float64(boat.PrevFineY) + float64(boat.FineY-boat.PrevFineY)*float64(i)/trialPathSamples
		tiles = append(tiles, [2]int{int(math.Floor(fineX / 128)), int(math.Floor(fineY / 128))})
	}
	return tiles
}

// trialInReach reports whether a crate is within pickup
// range of the boat's path (Supplies inReach).
func trialInReach(tiles [][2]int, crate [2]int) bool {
	for _, tile := range tiles {
		if max(abs(tile[0]-crate[0]), abs(tile[1]-crate[1])) <= trialPickupRange {
			return true
		}
	}
	return false
}

// trialCollectSupplies takes the crates the boat sails
// past (Supplies collect).
func (s *shared) trialCollectSupplies(p *game.Player, run *trialRun, boat *game.Boat) {
	if len(run.remaining) == 0 {
		return
	}
	crates := s.trialCrateTiles(run.trial)
	tiles := trialPathTiles(boat)
	for k := range run.remaining {
		if k >= len(crates) {
			continue
		}
		crate := crates[k]
		if crate[0] < 0 || !trialInReach(tiles, crate) {
			continue
		}
		s.trialTakeSupply(p, run, k, crate)
	}
}

// trialTakeSupply takes one crate: its objective varbit
// 1->0, the crate thrown to the player, sound 10703 and
// the trial's XP for it; in the Tempor Tantrum a crate
// holds an oak plank sawmill coupon about 1 time in 7.5
// (Supplies take).
func (s *shared) trialTakeSupply(p *game.Player, run *trialRun, k int, crate [2]int) {
	delete(run.remaining, k)
	run.crates++
	s.sendTrialVarbit(p, trialObjectiveVarbit(k), 0)
	if manager := s.boatManager(); manager != nil {
		to := manager.RootLocation(&p.Mobile)
		s.trialSendProjectile(p, game.Location{X: crate[0], Y: crate[1], Z: 0}, to, 60, trialProjectileCrate, 5, 32, p, 30, 10)
	}
	playSound(p, trialSoundCrate, 0)
	grantSailingXP(p, float64(run.trial.CrateXP))
	coupon := run.trial.Coupon
	if coupon.Item > 0 && mathRandFloat64() < coupon.Chance {
		name := s.trialItemName(coupon.Item)
		if name == "" {
			name = "Sawmill coupon"
		}
		spam(p, "You find something inside the crate: "+name+"!")
		if p.Inventory() != nil {
			p.Inventory().AddItem(game.NewItem(coupon.Item, 1))
		}
	}
}

// trialSendProjectile sends a projectile to the player:
// sendProjectile(from, to, 0, speed, id, startHeight,
// endHeight, lockon, 0, angle, distanceOffset) with the
// lock-on resolved to the signed actor index (players
// negative).
func (s *shared) trialSendProjectile(p *game.Player, from, to game.Location, speed, projectileID int, startHeight, endHeight float64, lockon *game.Player, angle, distanceOffset int) {
	lockonIndex := 0
	if lockon != nil {
		lockonIndex = -(lockon.GetIndex() + 1)
	}
	if w, ok := p.Session.(trialProjectileSender); ok {
		w.SendProjectile(from, to, 0, speed, projectileID, startHeight, endHeight, lockonIndex, 0, angle, distanceOffset, 0)
	}
}

type trialProjectileSender interface {
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
}

// trialSendGraphic sends a tile graphic to the player
// (sendGraphic).
func trialSendGraphic(p *game.Player, graphicID, height, delay int, loc game.Location) {
	if w, ok := p.Session.(trialGraphicSender); ok {
		w.SendGraphic(graphicID, height, delay, loc.X, loc.Y, loc.Z)
	}
}

type trialGraphicSender interface {
	SendGraphic(graphicID, height, delay, x, y, level int)
}

// ---------------------------------------------------------------------------
// Boat damage (ShipCombat damagePlayerBoat + BoatHp damage)
// ---------------------------------------------------------------------------

// trialDamagePlayerBoat damages the player's own boat: its
// HP and the sinking escape at 0 (ShipCombat.Sailing.js
// damagePlayerBoat over BoatHp.SeaCombat.js damage). A
// trial's hazards send the player back without the combat
// cargo loss. Returns the HP left.
func (s *shared) trialDamagePlayerBoat(p *game.Player, damage int) float64 {
	owned := s.trialActiveBoat(p)
	if owned == nil {
		return 0
	}
	hitpoints := s.trialBoatDamage(p, owned, damage)
	s.emitEvent("sailing:ship-attacked", map[string]any{
		"player": p, "target": s.trialOwnBoat(p), "damage": damage, "hitpoints": hitpoints,
	})
	if hitpoints <= 0 && s.trialOwnBoat(p) != nil {
		if core := s.sailingCore(); core != nil {
			core.Escape(p)
		}
	}
	return hitpoints
}

// trialBoatDamage is BoatHp.damage: the damage capped at
// the parts' maximum, the HP varbits sent. The hitsplat
// on the boat's HP-bar NPC is slice G's BoatHp surface and
// is not sent here.
func (s *shared) trialBoatDamage(p *game.Player, owned *game.OwnedBoat, amount int) float64 {
	if !s.ready() {
		return owned.Hitpoints
	}
	maxHP := float64(s.tables.boatStats(owned).Hitpoints)
	owned.Damage = math.Min(maxHP, owned.Damage+math.Max(0, float64(amount)))
	hitpoints := math.Max(0, maxHP-owned.Damage)
	owned.Hitpoints = hitpoints
	sendVarbit(p, varbitSidepanelBoatHP, int(hitpoints))
	sendVarbit(p, storedHP+owned.Slot, int(hitpoints))
	return hitpoints
}

// ---------------------------------------------------------------------------
// Rapids and fetid pools (Hazards.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// trialHazardStateOf is Hazards stateOf.
func (s *shared) trialHazardStateOf(boat *game.Boat) *trialHazardState {
	state := s.trialState.hazardStates[boat]
	if state == nil {
		state = &trialHazardState{}
		s.trialState.hazardStates[boat] = state
	}
	return state
}

// trialRapidsOf is Hazards rapidsOf.
func (s *shared) trialRapidsOf(trial *TrialRow) []trialMapLoc {
	ids := map[int]bool{}
	for id := range trialRapids {
		ids[id] = true
	}
	return s.trialMapLocs(trial, "rapids", ids)
}

// trialPoolsOf is Hazards poolsOf.
func (s *shared) trialPoolsOf(trial *TrialRow) []trialMapLoc {
	return s.trialMapLocs(trial, "fetid", trialFetid)
}

// trialLocUnder is Hazards locUnder.
func trialLocUnder(locs []trialMapLoc, tiles [][2]int) *trialMapLoc {
	for i := range locs {
		for _, tile := range tiles {
			if trialOnLoc(locs[i], tile[0], tile[1]) {
				return &locs[i]
			}
		}
	}
	return nil
}

// trialRapidResistance is Hazards rapidResistance.
func (s *shared) trialRapidResistance(p *game.Player) int {
	owned := s.trialActiveBoat(p)
	if owned == nil || !s.ready() {
		return 0
	}
	return s.tables.boatStats(owned).RapidResistance
}

// trialApplyHazardSpeed is Hazards applySpeed.
func (s *shared) trialApplyHazardSpeed(boat *game.Boat, state *trialHazardState) {
	now := s.trialClock()
	if state.stacks > 0 && now >= state.rapidsUntil {
		state.stacks = 0
	}
	if state.stacks > 0 {
		boat.SpeedBonuses["rapids"] = trialRapidStep * state.stacks
	} else {
		delete(boat.SpeedBonuses, "rapids")
	}
	if now < state.poolUntil && boat.BoostSpeed == nil {
		boat.SpeedLimits["fetid"] = trialPoolSpeed
	} else {
		delete(boat.SpeedLimits, "fetid")
	}
}

// trialRapidsTick is Hazards rapids: each rapid sailed
// through adds speed, a weak helm is hit for 15.
func (s *shared) trialRapidsTick(p *game.Player, boat *game.Boat, trial *TrialRow, state *trialHazardState, tiles [][2]int) {
	rapid := trialLocUnder(s.trialRapidsOf(trial), tiles)
	if rapid == nil {
		state.lastRapid = nil
		return
	}
	if state.lastRapid != nil && *rapid == *state.lastRapid {
		return
	}
	state.lastRapid = rapid
	entry := trialRapids[rapid.id]
	if s.trialRapidResistance(p) < entry.tier {
		p.SendMessage("The boat's helm was not strong enough to safely traverse the " + entry.name + " rapids.")
		s.trialDamagePlayerBoat(p, trialWeakHelmDamage)
		playSound(p, trialSoundWeakHelm, 0)
		state.stacks = 0
		return
	}
	// The cap holds the speed back; more steps than that
	// don't count.
	capSteps := int(math.Ceil(float64(boat.SpeedCap) / trialRapidStep))
	state.stacks = min(capSteps, state.stacks+trialRapidSteps[entry.tier])
	state.rapidsUntil = s.trialClock() + trialRapidsTicks
	s.later(p, 1, func() { playSound(p, trialSoundRapids, 0) })
}

// trialPoolsTick is Hazards pools: fetid pools slow the
// boat unless a burst of speed is up.
func (s *shared) trialPoolsTick(p *game.Player, boat *game.Boat, trial *TrialRow, state *trialHazardState, tiles [][2]int) {
	boosted := boat.BoostSpeed != nil
	if boosted && !state.boosted && len(s.trialPoolsOf(trial)) > 0 {
		p.SendMessage("<col=229628>The burst of speed temporarily protects the boat from the fetid pools effect.")
	}
	state.boosted = boosted
	pool := trialLocUnder(s.trialPoolsOf(trial), tiles)
	if pool == nil {
		state.inPool = nil
		return
	}
	if state.inPool != nil {
		return
	}
	state.inPool = pool
	if boosted {
		return
	}
	state.stacks = 0
	state.poolUntil = s.trialClock() + trialPoolTicks
	p.SendMessage("<col=ff3045>The fetid pools significantly reduce the speed of the boat!")
}

// trialLeaveHazards ends the waters' effects off the
// courses (Hazards leave).
func (s *shared) trialLeaveHazards(boat *game.Boat) {
	if _, ok := s.trialState.hazardStates[boat]; !ok {
		return
	}
	delete(s.trialState.hazardStates, boat)
	delete(boat.SpeedBonuses, "rapids")
	delete(boat.SpeedLimits, "fetid")
}

// trialTickHazards is every player's boat on a trial
// course, each tick after the boats move (Hazards
// tickHazards).
func (s *shared) trialTickHazards() {
	manager := s.boatManager()
	if manager == nil {
		return
	}
	for _, boat := range manager.All() {
		if boat.Static {
			continue
		}
		var trial *TrialRow
		for i := range s.trialRows() {
			if trialInBounds(&s.trialRows()[i], boat.TileX(), boat.TileY()) {
				trial = &s.trialRows()[i]
				break
			}
		}
		var p *game.Player
		if trial != nil {
			p = s.trialPlayerByIndex(boat.OwnerPlayerID)
		}
		if p == nil || s.trialOwnBoat(p) != boat {
			s.trialLeaveHazards(boat)
			continue
		}
		state := s.trialHazardStateOf(boat)
		if boat.LastStep != nil && boat.LastStep.Blocked {
			state.stacks = 0
		}
		tiles := trialPathTiles(boat)
		s.trialRapidsTick(p, boat, trial, state, tiles)
		s.trialPoolsTick(p, boat, trial, state, tiles)
		s.trialApplyHazardSpeed(boat, state)
	}
}

// ---------------------------------------------------------------------------
// Storm clouds (StormClouds.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// trialSpawnClouds spawns the 61 clouds (StormClouds
// spawnClouds).
func (s *shared) trialSpawnClouds() {
	trial := s.trialByKey("tempor_tantrum")
	if trial == nil || s.api == nil {
		return
	}
	for _, spot := range trial.StormClouds {
		npc := s.api.SpawnNpc(trialCloudNPC, game.Location{X: spot[0], Y: spot[1], Z: 0}, nil)
		if npc == nil {
			continue
		}
		// Clouds walk over the sea, which is blocked to
		// anything else on foot. (TS also sets
		// WALK_THROUGH_ENTITIES_FLAG; Go has no walk-through
		// entity flag on NPCs, so clouds may be stopped by
		// other mobiles — a degradation.)
		npc.MovementQueue().SetIgnoreClipping(true)
		s.trialState.clouds = append(s.trialState.clouds, &trialCloud{
			npc:  npc,
			home: game.Location{X: spot[0], Y: spot[1], Z: 0},
			next: int(mathRandFloat64() * 35),
		})
	}
}

// trialBoatsUnder is the boats (owned, in play) within
// reach of a tile, with their players (StormClouds
// boatsUnder).
func (s *shared) trialBoatsUnder(x, y int) []struct {
	boat   *game.Boat
	player *game.Player
} {
	var found []struct {
		boat   *game.Boat
		player *game.Player
	}
	manager := s.boatManager()
	if manager == nil {
		return found
	}
	for _, boat := range manager.All() {
		if boat.Static || max(abs(boat.TileX()-x), abs(boat.TileY()-y)) > trialStrikeRange {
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

// trialCloudStrike is StormClouds strike: the strike NPC
// on the cloud's tile for 2 ticks; a boat under it is hit.
func (s *shared) trialCloudStrike(cloud *trialCloud) {
	at := cloud.npc.Location()
	if bolt := s.api.SpawnNpc(trialStrikeNPC, at, nil); bolt != nil {
		if tm := s.taskManager(); tm != nil {
			tm.Schedule(game.NewTask(trialStrikeTicks, func(cycle int64) bool {
				if s.removeNPC != nil {
					s.removeNPC(bolt)
				}
				return true
			}))
		}
	}
	for _, under := range s.trialBoatsUnder(at.X, at.Y) {
		s.trialCloudHit(under.player, under.boat)
	}
}

// trialCloudHit is StormClouds hit.
func (s *shared) trialCloudHit(p *game.Player, boat *game.Boat) {
	p.SendMessage(trialStrikeMessage)
	s.trialDamagePlayerBoat(p, trialRandomBetween(trialStrikeDamage))
	playSound(p, trialSoundStrike, 0)
	boat.SpeedBonuses["lightning"] = trialStrikeSlow
	s.trialState.cloudSlowed[boat] = trialStrikeSlowFor
}

// trialCloudWalk is a walk of 1-4 tiles, a tile a tick,
// staying within 2 tiles of the cloud's spot (StormClouds
// walk).
func (s *shared) trialCloudWalk(cloud *trialCloud) {
	here := cloud.npc.Location()
	x, y := here.X, here.Y
	queue := cloud.npc.MovementQueue()
	for n := trialRandomBetween(trialCloudWalkSteps); n > 0; n-- {
		var options [][2]int
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if (dx != 0 || dy != 0) && abs(x+dx-cloud.home.X) <= trialCloudWander && abs(y+dy-cloud.home.Y) <= trialCloudWander {
					options = append(options, [2]int{dx, dy})
				}
			}
		}
		if len(options) == 0 {
			return
		}
		step := options[int(mathRandFloat64()*float64(len(options)))]
		x += step[0]
		y += step[1]
		queue.AddCheckpoint(game.Location{X: x, Y: y, Z: 0})
	}
}

// trialTickClouds is StormClouds tickClouds.
func (s *shared) trialTickClouds() {
	for _, cloud := range s.trialState.clouds {
		if !cloud.npc.IsRegistered() {
			continue
		}
		cloud.tick++
		since := cloud.tick - cloud.next
		if since >= 0 {
			for _, step := range trialCloudCycle {
				if step.at == since {
					cloud.npc.PerformAnimation(step.seq, 0)
					if step.strikes {
						s.trialCloudStrike(cloud)
					}
				}
			}
			if since == trialCloudWalkAt {
				s.trialCloudWalk(cloud)
			}
			if since >= trialCloudCycleLength[0] {
				cloud.next = cloud.tick + trialRandomBetween(trialCloudCycleLength) - since
			}
		}
	}
	for boat, left := range s.trialState.cloudSlowed {
		if left <= 1 {
			delete(boat.SpeedBonuses, "lightning")
			delete(s.trialState.cloudSlowed, boat)
		} else {
			s.trialState.cloudSlowed[boat] = left - 1
		}
	}
}

// trialStartClouds spawns the clouds and starts their tick
// (StormClouds startClouds).
func (s *shared) trialStartClouds() {
	s.trialSpawnClouds()
	if tm := s.taskManager(); tm != nil {
		task := game.NewTask(1, func(cycle int64) bool {
			s.trialTickClouds()
			return false
		})
		task.Name = "barracuda-trials:storm-clouds"
		tm.Schedule(task)
	}
}
