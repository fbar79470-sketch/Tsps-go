package sailing

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Sea combat (seacombat/ + ShipCombat.Sailing.js): cannon
// stats from the cache DB, the per-hotspot sidepanel
// varbits, boat hitpoints with their deck HP-bar NPC,
// hostile static ships firing back, and what damages the
// player's own boat. Cannons are cannon.go; creatures,
// loot, repairs and deck combat are creatures.go.
//
// Boat damage is content-owned: there is no engine
// DamageBoat entry point. A boat's HP is
// boatStats(owned).Hitpoints - owned.Damage, damage
// accumulates into OwnedBoat.Damage, and sinking runs
// through Sailing.Escape (sailing.go) after the
// recovery-loss cargo drop.

// seaState is the slice state.
type seaState struct {
	cannons     map[int]*cannonStats // by loc id, lazy
	gunners     map[cannonKey]*gunner
	manned      map[*game.Player]*gunner
	fights      map[*game.NPC]*creatureFight
	corpses     map[*game.NPC]*corpse
	landed      map[*game.NPC]map[*game.Player]int
	deathSnap   map[*game.NPC]*deathSnapshot
	hpNpcs      map[*game.Boat]*game.NPC
	hostileNext map[int]int64 // static ship entity index -> next fire tick
	lootKey     int
	deckTold    map[*game.Player]int64
	ticking     bool

	turtleTimers  map[*game.Player]*turtleTimer
	turtles       map[*game.NPC]*turtle
	turtleTick    int64
	turtleStarted bool
}

// Sea combat constants (Common.SeaCombat.js:1-65,
// ShipCombat.Sailing.js:1-16).
const (
	cannonTable          = 162
	cannonRange          = 15
	ammoFlagsLoaded      = 4
	cannonWeaponCategory = 33
	cannonComMode        = 5
	lockedInCannon       = 4

	varbitPreferredAmmunition = 19101
	varbitLastFired           = 19102
	varbitHotspotNumber       = 19103
	varbitAmmoNeedsUpdate     = 19236
	varbitCombatWeaponCat     = 357

	varpComMode              = 43
	varpCombatFacilityInUse  = 5042
	varpCombatFacilityData   = 5043
	bronzeCannonballProj     = 3487
	hostileFlightCycles      = 86
	hostileStartHeight       = 30
	enemyAttackIntervalTicks = 7
	enemyDamage              = 5
	shipRangeTiles           = 24
	msgNotMounted            = "You can only attack a boat with a weapon mounted on another boat!"
	msgCantReachBoat         = "You can't reach that boat."
	cannonCategoryUID        = (593 << 16) | 5
	shipImpactGraphic        = 3541
	seaCycleRateMs           = 600 // GAME_ENGINE_PROCESSING_CYCLE_RATE
)

// perHotspot is a sidepanel per-hotspot array: 0-10 in one
// block, 11 and 12 added later (Common.SeaCombat.js
// perHotspot).
func perHotspot(first, firstLate, step, lateStep int) func(int) int {
	return func(hotspot int) int {
		if hotspot <= 10 {
			return first + hotspot*step
		}
		return firstLate + (hotspot-11)*lateStep
	}
}

var (
	panelPlayerAtFacility = perHotspot(19193, 20187, 1, 1)
	panelHasTarget        = perHotspot(19211, 20202, 2, 2)
	panelFollowingTarget  = perHotspot(20189, 20203, 1, 2)
	panelAmmoType         = perHotspot(13220, 13297, 1, 1)
	panelAmmoCount        = perHotspot(5129, 5474, 1, 1)
)

func panelAmmoFlags(hotspot int) int { return 13299 + hotspot }

// cannonStats is one cannon loc's stats from its facility
// row (table 176) and that row's combat facility data
// (table 162) (Common.SeaCombat.js cannonsByLoc).
type cannonStats struct {
	loc, facilityRow, dataRow int
	name                      string
	accuracy, strength        int
	maxTier, attackRate       int
	sailing, ranged           int
	privateering              int
}

// cannonsByLoc builds every cannon loc's stats from the
// cache DB (Common.SeaCombat.js cannonsByLoc).
func (s *shared) cannonsByLoc() map[int]*cannonStats {
	if s.seaState.cannons != nil {
		return s.seaState.cannons
	}
	s.seaState.cannons = map[int]*cannonStats{}
	if !s.ready() || s.tables.defs == nil {
		return s.seaState.cannons
	}
	defs := s.tables.defs
	column := func(table int, name string) (int, bool) {
		col, ok, err := defs.GetDbColumn(table, name)
		return col, err == nil && ok
	}
	dataColumn, dataOK := column(facilitiesTable, "combat_facility_data")
	crewColumn, crewOK := column(facilitiesTable, "crew_facility")
	requirementColumn, requirementOK := column(facilitiesTable, "crew_stat_requirement")
	accuracyCol, _ := column(cannonTable, "accuracy")
	damageCol, _ := column(cannonTable, "damage")
	maxTierCol, _ := column(cannonTable, "ammunition_max_tier")
	attackRateCol, _ := column(cannonTable, "attack_rate")
	sailingCol, _ := column(cannonTable, "sailing_level_required")
	rangedCol, _ := column(cannonTable, "ranged_level_required")
	rows, err := defs.GetDbTableRows(facilitiesTable)
	if err != nil {
		return s.seaState.cannons
	}
	for _, row := range rows {
		if !crewOK || row.Int(crewColumn, 0) != crewFacilityCannon {
			continue
		}
		loc, ok := colIntAt(row, facilityLocCol, 0)
		if !ok {
			continue
		}
		dataRow := -1
		if dataOK {
			dataRow = row.Int(dataColumn, -1)
		}
		data := s.tables.dbRow(dataRow)
		if dataRow < 0 || data == nil {
			continue
		}
		requirement := []int(nil)
		if requirementOK {
			requirement = colInts(row, requirementColumn)
		}
		privateering := 1
		if len(requirement) > 1 {
			privateering = requirement[1]
		}
		sailingReq := data.Int(sailingCol, 0)
		if sailingReq == 0 {
			sailingReq = row.Int(facilitySailingCol, 1)
		}
		name := row.String(0)
		if name == "" {
			name = "cannon"
		}
		s.seaState.cannons[loc] = &cannonStats{
			loc: loc, facilityRow: row.ID(), dataRow: dataRow, name: name,
			accuracy: data.Int(accuracyCol, 0), strength: data.Int(damageCol, 0),
			maxTier: data.Int(maxTierCol, 1), attackRate: data.Int(attackRateCol, 7),
			sailing: sailingReq, ranged: data.Int(rangedCol, 1),
			privateering: privateering,
		}
	}
	return s.seaState.cannons
}

// cannonAt is a cannon loc's stats, or nil.
func (s *shared) cannonAt(locID int) *cannonStats {
	return s.cannonsByLoc()[locID]
}

// creatureOf is the sea creature an NPC is (alive), by its
// current id (Common.SeaCombat.js creatureOf).
func (s *shared) creatureOf(npc *game.NPC) *SeaCreatureRow {
	if npc == nil || !s.ready() {
		return nil
	}
	return s.creatureByNPCID(npc.ContentID())
}

// creatureByNPCID is a creature by its alive NPC id.
func (s *shared) creatureByNPCID(npcID int) *SeaCreatureRow {
	for i := range s.tables.SeaCombat.Creatures {
		if s.tables.SeaCombat.Creatures[i].NPC == npcID {
			return &s.tables.SeaCombat.Creatures[i]
		}
	}
	return nil
}

// corpseCreatureOf is the creature a corpse (_dead id)
// belongs to (Common.SeaCombat.js corpseOf).
func (s *shared) corpseCreatureOf(npc *game.NPC) *SeaCreatureRow {
	if npc == nil || !s.ready() {
		return nil
	}
	for i := range s.tables.SeaCombat.Creatures {
		if s.tables.SeaCombat.Creatures[i].Dead == npc.ContentID() {
			return &s.tables.SeaCombat.Creatures[i]
		}
	}
	return nil
}

// ballByItem is a cannonball by its item id.
func (s *shared) ballByItem(itemID int) *CannonballRow {
	if !s.ready() {
		return nil
	}
	for i := range s.tables.SeaCombat.Cannonballs {
		if s.tables.SeaCombat.Cannonballs[i].Item == itemID {
			return &s.tables.SeaCombat.Cannonballs[i]
		}
	}
	return nil
}

// ballByType is a cannonball by its type.
func (s *shared) ballByType(ballType int) *CannonballRow {
	if !s.ready() {
		return nil
	}
	for i := range s.tables.SeaCombat.Cannonballs {
		if s.tables.SeaCombat.Cannonballs[i].Type == ballType {
			return &s.tables.SeaCombat.Cannonballs[i]
		}
	}
	return nil
}

// ownBoat (helm_windcatcher.go) is the player's own boat
// they stand on, with its saved state
// (Common.SeaCombat.js ownBoat).

// red wraps text in live's @mes_hl_red@.
func red(text string) string {
	return "<col=ef1020>" + text + "</col>"
}

// worldTile is the main-world tile under a deck tile of a
// boat (Common.SeaCombat.js worldTile): deck-scene
// coordinates in, sea tile out.
func worldTile(boat *game.Boat, x, y int) game.Location {
	tileX, tileY := boat.DeckTileToWorld(x, y)
	return game.Location{X: tileX, Y: tileY, Z: boat.Level}
}

// distanceToNpc is the Chebyshev distance from a tile to
// the nearest tile of an NPC's footprint
// (Common.SeaCombat.js distanceToNpc).
func distanceToNpc(from game.Location, npc *game.NPC) int {
	at := npc.Location()
	size := max(1, npc.Size())
	dx := max(0, at.X-from.X, from.X-(at.X+size-1))
	dy := max(0, at.Y-from.Y, from.Y-(at.Y+size-1))
	return max(dx, dy)
}

// boatCentre is a boat's centre on the sea, as a tile.
func boatCentre(boat *game.Boat) game.Location {
	return game.Location{X: boat.TileX(), Y: boat.TileY(), Z: boat.Level}
}

// distanceToBoat is how far an NPC is from a boat's hull:
// 0 under it, 1 beside it (Common.SeaCombat.js
// distanceToBoat).
func (s *shared) distanceToBoat(npc *game.NPC, boat *game.Boat) int {
	manager := s.boatManager()
	if manager == nil || boat == nil {
		return 0
	}
	spec, ok := manager.GetSpec(boat)
	if !ok || len(spec.WalkableDeck) == 0 {
		return distanceToNpc(boatCentre(boat), npc)
	}
	best := -1
	for _, tile := range spec.WalkableDeck {
		distance := distanceToNpc(worldTile(boat, boat.DeckBaseX()+tile.X, boat.DeckBaseY()+tile.Y), npc)
		if best < 0 || distance < best {
			best = distance
		}
		if best == 0 {
			break
		}
	}
	return best
}

// kegData values in HotspotData (Kegs.Sailing.js:39-45):
// slice C owns filling; sea combat only reads.
const (
	kegDataKrakenInkStout   = 4
	kegDataPerildanceBitter = 5
)

// hasKegData reports whether any hotspot holds a keg with
// this data value (Kegs.Sailing.js hasKeg).
func hasKegData(owned *game.OwnedBoat, data int) bool {
	if owned == nil {
		return false
	}
	for _, held := range owned.HotspotData {
		if held == data {
			return true
		}
	}
	return false
}

// seaLater runs action once, ticks from now, as a task
// (the later(entity, ticks, action) of the TS units; Go
// tasks carry no entity, so actions re-check their entity).
func (s *shared) seaLater(ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil {
		return
	}
	tm.Schedule(game.NewTask(max(1, ticks), func(cycle int64) bool {
		action()
		return true
	}))
}

// seaProjectileSender is the session's projectile send.
type seaProjectileSender interface {
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
}

// sendSeaProjectile sends a projectile to one viewer.
func sendSeaProjectile(viewer *game.Player, start, end game.Location, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset int) {
	if viewer == nil {
		return
	}
	if sender, ok := viewer.Session.(seaProjectileSender); ok {
		sender.SendProjectile(start, end, 0, speed, projectileID, startHeight, endHeight, lockonIndex, delay, angle, distanceOffset, 0)
	}
}

// seaGraphicSender is the session's tile-graphic send.
type seaGraphicSender interface {
	SendGraphic(graphicID, height, delay, x, y, level int)
}

// sendSeaGraphic plays a graphic on a world tile for one
// viewer.
func sendSeaGraphic(viewer *game.Player, graphicID int, at game.Location) {
	if viewer == nil {
		return
	}
	if sender, ok := viewer.Session.(seaGraphicSender); ok {
		sender.SendGraphic(graphicID, 0, 0, at.X, at.Y, at.Z)
	}
}

// seaViewers is who sees a sea-combat effect around a
// captain: the captain's mutual viewers plus everyone on
// the boat's deck.
func (s *shared) seaViewers(captain *game.Player, boat *game.Boat) []*game.Player {
	seen := map[*game.Player]bool{}
	var viewers []*game.Player
	add := func(p *game.Player) {
		if p != nil && !seen[p] {
			seen[p] = true
			viewers = append(viewers, p)
		}
	}
	add(captain)
	if captain != nil {
		for _, viewer := range mutualViewers(captain) {
			add(viewer)
		}
	}
	if manager := s.boatManager(); manager != nil && boat != nil {
		if deck := manager.GetDeck(boat); deck != nil {
			for _, viewer := range deck.GetPlayers() {
				add(viewer)
			}
		}
	}
	return viewers
}

// ---------------------------------------------------------------------------
// Boat hitpoints (BoatHp.SeaCombat.js)
// ---------------------------------------------------------------------------

// hpNpcSpec is one boat type's HP-bar NPC, its deck tile
// and health bar (BoatHp.SeaCombat.js HP_NPCS).
type hpNpcSpec struct {
	npc          int
	tileX, tileY int
	barID        int
	barWidth     int
}

var hpNpcSpecs = map[string]hpNpcSpec{
	"raft":  {npc: 15186, tileX: 3, tileY: 3, barID: 17, barWidth: 60},
	"skiff": {npc: 15187, tileX: 3, tileY: 3, barID: 19, barWidth: 100},
	"sloop": {npc: 15188, tileX: 3, tileY: 8, barID: 21, barWidth: 140},
}

// Hitsplat types on the boat: a block and damage, the
// owner's and everyone else's.
const (
	splatBlockMine, splatBlockOthers   = 12, 13
	splatDamageMine, splatDamageOthers = 16, 17
)

// boatMaxHitpoints is a boat's full HP (BoatParts
// boatStats hitpoints).
func (s *shared) boatMaxHitpoints(owned *game.OwnedBoat) int {
	if !s.ready() || owned == nil {
		return 0
	}
	return s.tables.boatStats(owned).Hitpoints
}

// boatHitpointsOf is a boat's HP left
// (BoatHp.SeaCombat.js hitpointsOf).
func (s *shared) boatHitpointsOf(owned *game.OwnedBoat) float64 {
	if owned == nil {
		return 0
	}
	return math.Max(0, float64(s.boatMaxHitpoints(owned))-owned.Damage)
}

// sendBoatHitpoints sends the boat's HP to its side panel
// and stored-HP varbit (BoatHp.SeaCombat.js
// sendHitpoints).
func (s *shared) sendBoatHitpoints(p *game.Player, owned *game.OwnedBoat) {
	owned.Hitpoints = s.boatHitpointsOf(owned)
	sendVarbit(p, varbitSidepanelBoatHP, int(owned.Hitpoints))
	sendVarbit(p, storedHP+owned.Slot, int(owned.Hitpoints))
}

// showBoatHit shows a hitsplat on the boat's HP-bar NPC
// (BoatHp.SeaCombat.js showHit). Go's NPC sync carries
// only current/max HP, so the boat's custom bar (id/width
// per boat type) can't be sent from content: the NPC's
// hitpoints are scaled to its definition max so the
// default bar's fraction tracks the boat's HP. The custom
// bar id/width degrade until the sync carries them.
func (s *shared) showBoatHit(boat *game.Boat, owned *game.OwnedBoat, damage int) {
	npc := s.seaState.hpNpcs[boat]
	if npc == nil || owned == nil {
		return
	}
	if _, ok := hpNpcSpecs[owned.Type]; !ok {
		return
	}
	s.syncBoatHpNpc(boat, owned)
	hit := game.NewHitDamage(damage, game.HitMaskRed)
	if damage > 0 {
		hit.SetSplatTypes(splatDamageMine, splatDamageOthers)
	} else {
		hit.SetSplatTypes(splatBlockMine, splatBlockOthers)
	}
	if core := s.sailingCore(); core != nil {
		if owner := core.OwnerOf(boat); owner != nil {
			hit.SetSource(&owner.Mobile)
		}
	}
	game.AddTickHit(&npc.Mobile, hit)
}

// syncBoatHpNpc scales the HP-bar NPC's hitpoints to the
// boat's HP fraction (see showBoatHit).
func (s *shared) syncBoatHpNpc(boat *game.Boat, owned *game.OwnedBoat) {
	npc := s.seaState.hpNpcs[boat]
	if npc == nil || owned == nil {
		return
	}
	hp := s.boatHitpointsOf(owned)
	defMax := npc.Definition().Hitpoints()
	if defMax <= 0 {
		defMax = 10
	}
	scaled := 0
	if hp > 0 {
		scaled = max(1, int(math.Round(hp*float64(defMax)/float64(max(1, s.boatMaxHitpoints(owned))))))
	}
	npc.SetHitpoints(scaled)
}

// damageBoat damages the player's own boat: its HP and
// the hitsplat on its HP-bar NPC. Returns the HP left
// (BoatHp.SeaCombat.js damage).
func (s *shared) damageBoat(p *game.Player, owned *game.OwnedBoat, amount int, boat *game.Boat) float64 {
	maxHP := s.boatMaxHitpoints(owned)
	owned.Damage = math.Min(float64(maxHP), owned.Damage+float64(max(0, amount)))
	s.sendBoatHitpoints(p, owned)
	if boat != nil {
		s.showBoatHit(boat, owned, amount)
	}
	return owned.Hitpoints
}

// healBoat repairs the player's boat by up to amount HP.
// Returns how much it healed (BoatHp.SeaCombat.js heal).
func (s *shared) healBoat(p *game.Player, owned *game.OwnedBoat, amount int) float64 {
	before := owned.Damage
	owned.Damage = math.Max(0, before-float64(max(0, amount)))
	s.sendBoatHitpoints(p, owned)
	if boat, aboardOwned := s.ownBoat(p); boat != nil && aboardOwned == owned {
		s.syncBoatHpNpc(boat, owned)
	}
	return before - owned.Damage
}

// boatHpBoarded brings the boat's HP-bar NPC aboard a tick
// after the player (BoatHp.SeaCombat.js onBoarded). Go
// has no walk-through-entities flag; the NPC stands on its
// deck tile and deck clip rules govern.
func (s *shared) boatHpBoarded(payload any) {
	event, ok := payload.(game.SailingBoardedPayload)
	if !ok || event.Player == nil || event.Boat == nil {
		return
	}
	p, boat := event.Player, event.Boat
	core := s.sailingCore()
	if core == nil || core.InstanceAboard(p) != boat {
		return
	}
	s.seaLater(1, func() {
		core := s.sailingCore()
		manager := s.boatManager()
		if core == nil || manager == nil || core.InstanceAboard(p) != boat {
			return
		}
		if s.seaState.hpNpcs[boat] != nil {
			return
		}
		owned := core.ActiveBoat(p)
		if owned == nil {
			return
		}
		spec, ok := hpNpcSpecs[owned.Type]
		if !ok {
			return
		}
		deck := manager.GetDeck(boat)
		if deck == nil {
			return
		}
		npc := s.api.SpawnNpc(spec.npc, game.Location{X: boat.DeckBaseX() + spec.tileX, Y: boat.DeckBaseY() + spec.tileY, Z: 0}, p)
		if npc == nil {
			return
		}
		deck.Enter(npc)
		s.seaState.hpNpcs[boat] = npc
		s.syncBoatHpNpc(boat, owned)
	})
}

// boatHpLeft removes the HP-bar NPC when the boat is left
// (BoatHp.SeaCombat.js onLeft).
func (s *shared) boatHpLeft(payload any) {
	event, ok := payload.(game.SailingLeftPayload)
	if !ok || event.Boat == nil {
		return
	}
	npc := s.seaState.hpNpcs[event.Boat]
	if npc == nil {
		return
	}
	delete(s.seaState.hpNpcs, event.Boat)
	s.removeDeckNpc(event.Boat, npc)
}

// ---------------------------------------------------------------------------
// Ship combat (ShipCombat.Sailing.js)
// ---------------------------------------------------------------------------

// shipHitEvent is "sailing:ship-hit" {player, ship,
// damage, hitpoints}.
type shipHitEvent struct {
	Player    *game.Player
	Ship      *staticShip
	Damage    int
	Hitpoints int
}

// shipSunkEvent is "sailing:ship-sunk" {player, ship}.
type shipSunkEvent struct {
	Player *game.Player
	Ship   *staticShip
}

// shipAttackedEvent is "sailing:ship-attacked" {player,
// ship, creature, target, damage, hitpoints}.
type shipAttackedEvent struct {
	Player    *game.Player
	Ship      *staticShip
	Creature  *game.NPC
	Target    *game.Boat
	Damage    int
	Hitpoints float64
}

// damagePlayerBoat damages the player's own boat (a sea
// creature, a hostile ship's shot, a Barracuda Trial's
// lightning): its HP, the hitsplat on its HP-bar NPC,
// sailing:ship-attacked, and at 0 the player escapes to
// land, losing the cargo when a creature or ship sank it
// (ShipCombat.Sailing.js damagePlayerBoat). Returns the
// HP left and whether a boat was damaged.
func (s *shared) damagePlayerBoat(p *game.Player, damage int, ship *staticShip, target *game.Boat, creature *game.NPC) (float64, bool) {
	core := s.sailingCore()
	if core == nil || p == nil {
		return 0, false
	}
	owned := core.ActiveBoat(p)
	if owned == nil {
		return 0, false
	}
	aboard := core.InstanceAboard(p)
	hitpoints := s.damageBoat(p, owned, damage, aboard)
	if target == nil {
		target = aboard
	}
	s.emitEvent("sailing:ship-attacked", shipAttackedEvent{
		Player: p, Ship: ship, Creature: creature, Target: target, Damage: damage, Hitpoints: hitpoints,
	})
	if hitpoints <= 0 && aboard != nil {
		// Combat capsize applies the cargo-loss policy; a
		// trial's hazards only send the player back.
		if ship != nil || creature != nil {
			s.dropLostOnRecovery(owned)
		}
		core.Escape(p)
	}
	return hitpoints, true
}

// shipViewers is who sees a ship-combat effect: the player
// and locals who can see both boats (ShipCombat.Sailing.js
// viewersFor).
func (s *shared) shipViewers(p *game.Player, attackerBoat, targetBoat *game.Boat) []*game.Player {
	manager := s.boatManager()
	viewers := []*game.Player{p}
	if manager == nil {
		return viewers
	}
	for _, other := range p.LocalPlayers() {
		if manager.CanSeeBoat(&other.Mobile, attackerBoat) && manager.CanSeeBoat(&other.Mobile, targetBoat) {
			viewers = append(viewers, other)
		}
	}
	return viewers
}

// attackWorldEntity is Attack (op2) on a hostile static
// ship: the manned cannon fires at it
// (ShipCombat.Sailing.js attackWorldEntity).
func (s *shared) attackWorldEntity(event *plugins.WorldEntityInteractionEvent) {
	if event.ClickType != 2 {
		return
	}
	target := s.staticShip(event.EntityIndex)
	if target == nil || !target.definition.Hostile {
		return
	}
	p := event.Player
	if !s.staticCanSee(p, target) {
		return
	}
	gunner := s.mannedBy(p)
	event.Handled = true
	if gunner == nil {
		p.SendMessage(msgNotMounted)
		return
	}
	if !s.staticInRange(p, target, shipRangeTiles) {
		p.SendMessage(msgCantReachBoat)
		return
	}
	now := s.cycle()
	if now < gunner.nextAttackTick {
		return
	}
	gunner.nextAttackTick = now + int64(gunner.stats.attackRate)
	s.fireCannon(gunner, nil, target, func(damage int) {
		s.shipHit(p, gunner, target, damage)
	})
}

// shipHit lands a shot on a static ship, unless the gunner
// left the cannon or the ship has gone
// (ShipCombat.Sailing.js shipHit).
func (s *shared) shipHit(p *game.Player, gunner *gunner, target *staticShip, damage int) {
	if s.mannedBy(p) != gunner || s.staticShip(target.boat.EntityIndex) != target {
		return
	}
	dealt, hitpoints, sunk, alreadySunk := s.damageStaticShip(target, damage)
	if dealt <= 0 {
		return
	}
	for _, viewer := range s.shipViewers(p, gunner.boat, target.boat) {
		sendSeaGraphic(viewer, shipImpactGraphic, boatCentre(target.boat))
	}
	s.emitEvent("sailing:ship-hit", shipHitEvent{Player: p, Ship: target, Damage: dealt, Hitpoints: hitpoints})
	if !sunk || alreadySunk {
		return
	}
	s.emitEvent("sailing:ship-sunk", shipSunkEvent{Player: p, Ship: target})
	if s.staticShip(target.boat.EntityIndex) == target {
		s.disposeStaticShip(target)
	}
}

// hostileTarget is the player boat a hostile ship fires
// at: the nearest non-static boat whose owner stands
// aboard and can see the ship (ShipCombat.Sailing.js
// targetFor).
func (s *shared) hostileTarget(ship *staticShip) (*game.Boat, *game.Player) {
	manager := s.boatManager()
	if manager == nil {
		return nil, nil
	}
	var best *game.Boat
	var bestPlayer *game.Player
	bestDistance := shipRangeTiles + 1
	for _, boat := range manager.All() {
		if boat.Static || boat.Level != ship.boat.Level {
			continue
		}
		if ship.boat.OwnerOnly && boat.OwnerPlayerID != ship.boat.OwnerPlayerID {
			continue
		}
		deck := manager.GetDeck(boat)
		if deck == nil {
			continue
		}
		var owner *game.Player
		for _, player := range deck.GetPlayers() {
			if player.GetIndex() == boat.OwnerPlayerID {
				owner = player
				break
			}
		}
		if owner == nil || !manager.CanSeeBoat(&owner.Mobile, ship.boat) {
			continue
		}
		distance := max(absInt(boat.TileX()-ship.boat.TileX()), absInt(boat.TileY()-ship.boat.TileY()))
		if distance < bestDistance {
			best, bestPlayer, bestDistance = boat, owner, distance
		}
	}
	return best, bestPlayer
}

// fireHostileCannon fires a hostile ship's captured bronze
// cannonball at a nearby player boat
// (ShipCombat.Sailing.js fireHostileCannon).
func (s *shared) fireHostileCannon(ship *staticShip, boat *game.Boat, p *game.Player) {
	start := boatCentre(ship.boat)
	end := boatCentre(boat)
	for _, viewer := range s.shipViewers(p, ship.boat, boat) {
		sendSeaProjectile(viewer, start, end, hostileFlightCycles, bronzeCannonballProj, hostileStartHeight, 0, 0, 0, 16, 64)
	}
	impactTicks := max(1, int(math.Ceil(float64(hostileFlightCycles*20)/seaCycleRateMs)))
	s.seaLater(impactTicks, func() {
		manager := s.boatManager()
		core := s.sailingCore()
		if manager == nil || core == nil {
			return
		}
		if s.staticShip(ship.boat.EntityIndex) != ship {
			return
		}
		if manager.GetBoat(boat.EntityIndex) != boat {
			return
		}
		if p.GetIndex() != boat.OwnerPlayerID {
			return
		}
		if manager.GetBoatAboard(&p.Mobile) != boat {
			return
		}
		if core.InstanceAboard(p) != boat {
			return
		}
		s.damagePlayerBoat(p, enemyDamage, ship, boat, nil)
	})
}

// hostileTick fires every hostile ship whose interval is
// up (ShipCombat.Sailing.js tickHostileShips).
func (s *shared) hostileTick() {
	now := s.cycle()
	for _, ship := range s.staticState.byEntity {
		if !ship.definition.Hostile {
			continue
		}
		if now < s.seaState.hostileNext[ship.boat.EntityIndex] {
			continue
		}
		boat, p := s.hostileTarget(ship)
		if boat == nil {
			continue
		}
		s.seaState.hostileNext[ship.boat.EntityIndex] = now + enemyAttackIntervalTicks
		s.fireHostileCannon(ship, boat, p)
	}
}

// ---------------------------------------------------------------------------
// Registration and ticking
// ---------------------------------------------------------------------------

// seaTick is one after-tick of sea combat: cannons,
// creatures, hostile ships (the BoatManager.onAfterTick
// units).
func (s *shared) seaTick() {
	s.cannonTick()
	s.creatureTick()
	s.hostileTick()
}

// attachSeaTicking hooks seaTick into the boat manager's
// after-tick once (ShipCombat.Sailing.js initialize and
// Cannon.SeaCombat.js's BoatManager.onAfterTick). The
// manager exists only after InstallSailing, so attaching
// is retried from startup and the man/engage paths.
func (s *shared) attachSeaTicking() {
	if s.seaState.ticking {
		return
	}
	manager := s.boatManager()
	if manager == nil {
		return
	}
	s.seaState.ticking = true
	manager.OnAfterTick(s.seaTick)
}

// registerShipCombat wires ShipCombat.Sailing.js: Attack
// (op2) on hostile ships. The hostile-fire tick rides
// seaTick (attachSeaTicking).
func (s *shared) registerShipCombat() {
	s.api.OnWorldEntityInteraction(s.attackWorldEntity)
}

// registerSeaCombat wires seacombat/ (SeaCombat.Sailing.js
// register order: BoatHp, Cannon, Creatures, Loot,
// Repairs, DeckCombat).
func (s *shared) registerSeaCombat() {
	if s.seaState.gunners == nil {
		s.seaState.gunners = map[cannonKey]*gunner{}
		s.seaState.manned = map[*game.Player]*gunner{}
		s.seaState.fights = map[*game.NPC]*creatureFight{}
		s.seaState.corpses = map[*game.NPC]*corpse{}
		s.seaState.landed = map[*game.NPC]map[*game.Player]int{}
		s.seaState.deathSnap = map[*game.NPC]*deathSnapshot{}
		s.seaState.hpNpcs = map[*game.Boat]*game.NPC{}
		s.seaState.hostileNext = map[int]int64{}
		s.seaState.deckTold = map[*game.Player]int64{}
		s.seaState.lootKey = 185827
	}
	s.wireCannonSeams()
	s.api.OnServerStartup(func(event *plugins.ServerLifecycleEvent) {
		s.attachSeaTicking()
	})
	// BoatHp.
	s.api.OnCustomEvent("sailing:boarded", s.boatHpBoarded)
	s.api.OnCustomEvent("sailing:left", s.boatHpLeft)
	// Cannon.
	for _, name := range cannonNames {
		s.api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Operate":          s.operateCannon,
			"Check-ammunition": s.checkAmmunition,
			"Reset-ammunition": s.resetAmmunition,
		})
	}
	s.api.OnItemOnObject(s.useCannonball, nil)
	s.api.OnNpcAttackOption(s.cannonAttackOption)
	s.api.OnCustomEvent("sailing:cargo-changed", s.seaCargoChanged)
	s.api.OnCustomEvent("sailing:left", s.cannonLeft)
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			s.forgetCannon(event.Player)
		}
	})
	// Creatures.
	// "sea-combat:creature-of" {npc, creature}: whether
	// an NPC is a sea creature (the dwarf multicannon
	// may not target them; Firing.DwarfCannon.js).
	s.api.OnCustomEvent("sea-combat:creature-of", func(payload any) {
		event, ok := payload.(map[string]any)
		if !ok {
			return
		}
		npc, _ := event["npc"].(*game.NPC)
		if npc != nil && s.creatureOf(npc) != nil {
			event["creature"] = true
		}
	})
	s.api.OnCustomEvent("sea-combat:creature-attacked", s.creatureAttacked)
	s.api.OnCombatHitResolved(s.creatureHitResolved)
	s.api.OnCustomEvent("combat:burn-immune", s.burnImmune)
	// Loot.
	s.api.OnCombatHitResolved(s.lootHitResolved)
	s.api.OnNpcBeforeDeath(s.lootBeforeDeath)
	s.api.OnNpcDeath(s.lootDeath)
	s.api.OnCustomEvent("npc-drops:claim", s.lootClaim)
	s.api.OnCustomEvent("sea-combat:reward-context", s.lootRewardContext)
	s.api.OnNpcRoute(s.lootRoute)
	s.api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Harvest": s.harvest,
	})
	// Repairs.
	for itemID := range repairKits {
		name := ""
		if s.ready() && s.tables.defs != nil {
			if item := s.tables.defs.GetItem(itemID); item != nil {
				name = item.Name
			}
		}
		if name == "" {
			continue
		}
		s.api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Apply": s.applyRepairKit,
		}, nil)
	}
	// DeckCombat.
	s.api.OnCanAttack(s.deckCanAttack)
}
