package sailing

import (
	"fmt"
	"math"
	"sort"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Boat cannons, manned by the player or a crewmate
// (Cannon.SeaCombat.js): Operate mans it (the combat tab
// becomes "Category: Cannon"), Attack on a creature fires
// every attack_rate ticks while it stays in reach (15
// tiles, the 180 degrees in front). A crewmate's max hit
// is the captain's Sailing level's, scaled by their
// Privateering; the captain gets 0.7 of its damage as
// Sailing XP and no Ranged.
//
// Crew gunners arrive through crewState.cannonManned (the
// crew slice records the manning; Cannon.Crew.js manByCrew
// in TS): syncCrewGunners turns those records into
// gunners, mirroring manByCrew and its stop. Orders live
// in crewState.cannonOrders (crewCannonOrderOf/SetOrder).

// Cannon constants (Cannon.SeaCombat.js:20-75).
const (
	cannonAnimEngage = 13325
	cannonAnimAttack = 13326
	cannonAnimIdle   = 13327

	cannonLocDisengaged = 13321
	cannonLocEngage     = 13322
	cannonLocAttack     = 13323
	cannonLocEngaged    = 13324

	cannonGraphicFire0  = 3537 // + rotation&3
	cannonGraphicImpact = 3541
	cannonSoundImpact   = 10927

	cannonProjStartHeight = 30
	cannonProjAngle       = 15
	cannonProjProgress    = 0
	cannonProjBaseCycles  = 46
	cannonProjPerTile     = 5
	cannonHeightScale     = 4

	cannonReach        = 2
	rangedXPPerDamage  = 4
	crewXPShare        = 0.7
	watchingGapTicks   = 21
	watchingAttribute  = "sea-combat:watching"
	orderCaptains      = 0
	orderAwait         = 1
	orderFireAtWill    = 2
	fireAtWillTicks    = 1000
	shipImpactHeight   = 210
	defaultImpactH     = 20
	bonusRangedAcc     = 4
	bonusRangedStr     = 11
	msgManCannon       = "You man the cannon and take aim..."
	msgDisengage       = "You disengage from the cannon."
	msgCantReach       = "I can't reach that!"
	msgNoPreferred     = "You have no preferred ammunition type set. Set it by using a cannonball on any cannon."
	msgPreferredReset  = "Your preferred ammunition type has been reset."
	msgCrewNoAmmo      = "Your crewmate on the cannon can't find any ammo in the cargo hold."
	msgCrewNoAmmoLine  = "I can't find any ammo in the cargo hold."
	msgWatching        = "You gain some experience by watching your crew work."
	msgOwnBoatOnly     = "You can only operate the cannon on your own boat."
	categoryCannonText = "Category: Cannon"
)

// cannonNames are the cannon locs, by name.
var cannonNames = []string{
	"Bronze cannon", "Iron cannon", "Steel cannon", "Mithril cannon", "Adamant cannon", "Rune cannon", "Dragon cannon",
}

// uncountedSlots are the equipment slots a cannon doesn't
// count (weapon, shield, ammunition).
var uncountedSlots = map[int]bool{3: true, 5: true, 13: true}

// gunner is a cannon's gunner: the player or a crewmate
// (Cannon.SeaCombat.js gunners entries).
type gunner struct {
	boat           *game.Boat
	owned          *game.OwnedBoat
	hotspot        int
	loc            game.BoatDeckLoc
	stats          *cannonStats
	captain        *game.Player
	actor          *game.Mobile
	crew           *crewMember // nil: the player
	target         *game.NPC
	nextAttackTick int64
	stance         game.Location
	prevCategory   int
	prevComMode    int
	outOfAmmo      bool
}

// creatureAttackedEvent is "sea-combat:creature-attacked"
// {player, npc, boat}.
type creatureAttackedEvent struct {
	Player *game.Player
	NPC    *game.NPC
	Boat   *game.Boat
}

// cannonOn is the cannon loc on a hotspot of a boat at
// sea, with its stats (Cannon.SeaCombat.js cannonOn): the
// spec loc on the hotspot's tile whose id is a cannon.
func (s *shared) cannonOn(boat *game.Boat, hotspot int) (game.BoatDeckLoc, *cannonStats, bool) {
	manager := s.boatManager()
	core := s.sailingCore()
	if manager == nil || core == nil {
		return game.BoatDeckLoc{}, nil, false
	}
	owned := core.OwnedOf(boat)
	if owned == nil {
		return game.BoatDeckLoc{}, nil, false
	}
	hotspots := s.tables.hotspotsOf(owned.Type)
	if hotspot < 0 || hotspot >= len(hotspots) {
		return game.BoatDeckLoc{}, nil, false
	}
	spot := hotspots[hotspot]
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return game.BoatDeckLoc{}, nil, false
	}
	for _, loc := range spec.Locs {
		if loc.X == spot.X && loc.Y == spot.Y {
			if stats := s.cannonAt(loc.ID); stats != nil {
				return loc, stats, true
			}
		}
	}
	return game.BoatDeckLoc{}, nil, false
}

// cannonTile is the cannon's world tile.
func cannonTile(g *gunner) game.Location {
	return worldTile(g.boat, g.boat.DeckBaseX()+g.loc.X, g.boat.DeckBaseY()+g.loc.Y)
}

// cannonDeckTile is the cannon's own deck tile, where its
// flash plays.
func cannonDeckTile(g *gunner) game.Location {
	return game.Location{X: g.boat.DeckBaseX() + g.loc.X, Y: g.boat.DeckBaseY() + g.loc.Y, Z: g.loc.Level}
}

// muzzleTile is where the cannonball leaves: the tile
// outboard of the cannon.
func muzzleTile(g *gunner) game.Location {
	outboard := 0
	switch g.loc.Rotation {
	case 1:
		outboard = -1
	case 3:
		outboard = 1
	}
	return worldTile(g.boat, g.boat.DeckBaseX()+g.loc.X+outboard, g.boat.DeckBaseY()+g.loc.Y)
}

// sideOf is the side a hotspot is on (1 starboard, 3
// port, 0 the centre line).
func (s *shared) sideOf(owned *game.OwnedBoat, hotspot int) int {
	hotspots := s.tables.hotspotsOf(owned.Type)
	if hotspot < 0 || hotspot >= len(hotspots) {
		return 0
	}
	return hotspots[hotspot].Side
}

// cannonInReach reports whether a creature is in a
// cannon's reach: within 15 tiles and in the half of the
// sea the cannon faces (Cannon.SeaCombat.js inReach).
func (s *shared) cannonInReach(g *gunner, npc *game.NPC) bool {
	from := cannonTile(g)
	if distanceToNpc(from, npc) > cannonRange {
		return false
	}
	outward := 0
	switch s.sideOf(g.owned, g.hotspot) {
	case 1:
		outward = -1
	case 3:
		outward = 1
	}
	if outward == 0 {
		return true
	}
	radians := float64(g.boat.Angle) * math.Pi / 1024
	ox := float64(outward) * math.Cos(radians)
	oy := -float64(outward) * math.Sin(radians)
	size := max(1, npc.Size())
	at := npc.Location()
	tx := float64(at.X) + float64(size-1)/2 - float64(from.X)
	ty := float64(at.Y) + float64(size-1)/2 - float64(from.Y)
	return tx*ox+ty*oy >= 0
}

// ammoFor is the cannonball a gunner would fire next and
// how many of it they can draw on
// (Cannon.SeaCombat.js ammoFor).
func (s *shared) ammoFor(g *gunner) (*CannonballRow, int, bool) {
	countOf := func(ball *CannonballRow) int {
		count := countIn(g.owned, ball.Item)
		if g.crew == nil {
			count += g.captain.Inventory().GetAmount(ball.Item)
		}
		return count
	}
	usable := func(ball *CannonballRow) bool {
		return ball != nil && ball.Type <= g.stats.maxTier && countOf(ball) > 0
	}
	if preferred := s.ballByType(getVarbit(g.captain, varbitPreferredAmmunition)); usable(preferred) {
		return preferred, countOf(preferred), true
	}
	balls := append([]CannonballRow(nil), s.tables.SeaCombat.Cannonballs...)
	sort.Slice(balls, func(i, j int) bool { return balls[i].Type > balls[j].Type })
	for i := range balls {
		if usable(&balls[i]) {
			return &balls[i], countOf(&balls[i]), true
		}
	}
	return nil, 0, false
}

// takeOne takes one of a cannonball: from the player's
// inventory first, then the boat's hold
// (Cannon.SeaCombat.js takeOne).
func (s *shared) takeOne(g *gunner, ball *CannonballRow) bool {
	if g.crew == nil && g.captain.Inventory().GetAmount(ball.Item) > 0 {
		g.captain.Inventory().DeleteNumber(ball.Item, 1)
		return true
	}
	if s.takeCargo(g.owned, 0, ball.Item, 1) <= 0 {
		return false
	}
	s.emitEvent("sailing:cargo-changed", &cargoChangedEvent{Player: g.captain})
	sendVarbit(g.captain, varbitSidepanelRepairKits, repairKitUses(g.owned))
	return true
}

// sendAmmo sends the side panel's ammunition for a manned
// cannon (Cannon.SeaCombat.js sendAmmo).
func (s *shared) sendAmmo(g *gunner, clear bool) {
	var ball *CannonballRow
	count := 0
	if !clear {
		ball, count, _ = s.ammoFor(g)
	}
	sendVarbit(g.captain, varbitAmmoNeedsUpdate, 1)
	flags := 0
	if ball != nil {
		flags = ammoFlagsLoaded
	}
	sendVarbit(g.captain, panelAmmoFlags(g.hotspot), flags)
	sendVarp(g.captain, panelAmmoCount(g.hotspot), count)
	ballType := 0
	if ball != nil {
		ballType = ball.Type
	}
	sendVarbit(g.captain, panelAmmoType(g.hotspot), ballType)
	sendVarbit(g.captain, varbitAmmoNeedsUpdate, 0)
}

// setHasTarget sends the cannon's has-target varbit.
func setHasTarget(g *gunner, has bool) {
	value := 0
	if has {
		value = 1
	}
	sendVarbit(g.captain, panelHasTarget(g.hotspot), value)
}

// countedGear is the worn ranged accuracy and strength a
// cannon counts (Cannon.SeaCombat.js countedGear).
func countedGear(p *game.Player) (accuracy, strength int) {
	source, ok := p.ItemDefinitions().(game.ItemBonusSource)
	if !ok || source == nil {
		return 0, 0
	}
	for slot, item := range p.Equipment().Items() {
		if item.ID() <= 0 || uncountedSlots[slot] {
			continue
		}
		bonuses := source.ItemBonuses(item.ID())
		if len(bonuses) > bonusRangedAcc {
			accuracy += int(bonuses[bonusRangedAcc])
		}
		if len(bonuses) > bonusRangedStr {
			strength += int(bonuses[bonusRangedStr])
		}
	}
	return accuracy, strength
}

// rangedAttackPercent is the ranged attack prayer percent
// (DamageFormulas rangedAttackPrayerPercent, replicated
// because Go's is unexported; its modifiers are identity,
// so the cannon rolls match Go's combat exactly).
func rangedAttackPercent(p *game.Player) int {
	switch {
	case game.PrayerActive(&p.Mobile, game.PrayerSharpEye):
		return 105
	case game.PrayerActive(&p.Mobile, game.PrayerHawkEye):
		return 110
	case game.PrayerActive(&p.Mobile, game.PrayerEagleEye):
		if game.IsDeadeye(&p.Mobile) {
			return 118
		}
		return 115
	case game.PrayerActive(&p.Mobile, game.PrayerRigour):
		return 120
	}
	return 100
}

// rangedStrengthPercent is the ranged strength prayer
// percent (Rigour 123).
func rangedStrengthPercent(p *game.Player) int {
	switch {
	case game.PrayerActive(&p.Mobile, game.PrayerSharpEye):
		return 105
	case game.PrayerActive(&p.Mobile, game.PrayerHawkEye):
		return 110
	case game.PrayerActive(&p.Mobile, game.PrayerEagleEye):
		if game.IsDeadeye(&p.Mobile) {
			return 118
		}
		return 115
	case game.PrayerActive(&p.Mobile, game.PrayerRigour):
		return 123
	}
	return 100
}

// playerMaxHit is a player's max hit firing a cannon:
// their ranged max hit with the cannon's and ball's
// strength (DamageFormulas.rangedMaxHitWithStrength: the
// effective ranged strength has no style bonus).
func playerMaxHit(p *game.Player, stats *cannonStats, ball *CannonballRow) int {
	_, gearStrength := countedGear(p)
	ranged := p.Skills().CurrentLevel(game.SkillRanged)
	effective := ranged*rangedStrengthPercent(p)/100 + 8
	return (effective*(stats.strength+ball.Strength+gearStrength) + 320) / 640
}

// crewMaxHit is a crewmate's max hit: the captain's
// Sailing level, scaled by their Privateering
// (Cannon.SeaCombat.js crewMaxHit).
func crewMaxHit(captain *game.Player, stats *cannonStats, ball *CannonballRow, privateering int) int {
	sailing := sailingLevel(captain)
	base := (sailing*(stats.strength+ball.Strength+64) + 320) / 640
	return base * (privateering + 13) / 20
}

// npcStatOf is an NPC's combat stat by slot (0 attack, 1
// strength, 2 defence, 3 ranged, 4 magic): the NPC's
// current level, so drains apply (NPC.getCurrentLevel).
func npcStatOf(npc *game.NPC, slot int) int {
	skills := []int{game.SkillAttack, game.SkillStrength, game.SkillDefence, game.SkillRanged, game.SkillMagic}
	if slot >= 0 && slot < len(skills) {
		return npc.CurrentLevel(skills[slot])
	}
	return 1
}

// heavyRangedDefenceRoll is a creature's heavy ranged
// defence roll (AccuracyFormulasDpsCalc.defenseRangedRoll
// "heavy"): (defence level + 9) x (heavy bonus + 64).
func heavyRangedDefenceRoll(npc *game.NPC) int {
	bonus := 0
	if def, ok := npc.Definition().(game.NPCCombatDefinition); ok {
		bonus = def.RangedDefenceBonus("heavy")
	}
	return (npcStatOf(npc, 2) + 9) * (bonus + 64)
}

// rollCannonDamage is the damage a shot rolls: 0 on a
// miss, otherwise 0 to the max hit
// (Cannon.SeaCombat.js rollDamage).
func (s *shared) rollCannonDamage(g *gunner, ball *CannonballRow, npc *game.NPC) int {
	defence := 0
	if npc != nil {
		defence = heavyRangedDefenceRoll(npc)
	}
	var attack, maxHit int
	if g.crew != nil {
		sailing := sailingLevel(g.captain)
		attack = (sailing + 8) * (g.stats.accuracy + ball.Accuracy + 64)
		privateering := s.crewStatOf(g.owned, g.crew.crew, crewStatPrivateering)
		maxHit = crewMaxHit(g.captain, g.stats, ball, privateering) + s.cannonMaxHitBonus(g.captain)
	} else {
		gearAccuracy, _ := countedGear(g.captain)
		ranged := g.captain.Skills().CurrentLevel(game.SkillRanged)
		attack = (ranged*rangedAttackPercent(g.captain)/100 + 8) * (g.stats.accuracy + ball.Accuracy + gearAccuracy)
		maxHit = playerMaxHit(g.captain, g.stats, ball) + s.cannonMaxHitBonus(g.captain)
	}
	if mathRandFloat64() < game.HitChance(attack, defence) {
		return int(mathRandFloat64() * float64(maxHit+1))
	}
	return 0
}

// cannonCombatMethod is the cannon's CombatMethod: ranged,
// no hits of its own (the PendingHit carries the damage).
type cannonCombatMethod struct {
	game.BaseCombatMethod
}

func (cannonCombatMethod) Type() game.CombatType { return game.CombatTypeRanged }
func (cannonCombatMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	return nil
}

// fireCannon fires one shot at a target: a creature (npc)
// or a static ship (ship, whose damage onShipHit applies).
// Returns the rolled damage and whether it fired
// (Cannon.SeaCombat.js fire).
func (s *shared) fireCannon(g *gunner, npc *game.NPC, ship *staticShip, onShipHit func(int)) (int, bool) {
	ball, _, ok := s.ammoFor(g)
	if !ok {
		s.noAmmo(g)
		return 0, false
	}
	if !s.takeOne(g, ball) {
		return 0, false
	}
	g.outOfAmmo = false
	from := muzzleTile(g)
	var end game.Location
	var distance int
	impactHeight := shipImpactHeight
	if npc != nil {
		end = npc.Location()
		distance = distanceToNpc(from, npc)
		impactHeight = defaultImpactH
		if creature := s.creatureOf(npc); creature != nil {
			impactHeight = creature.ImpactHeight
		}
	} else {
		end = boatCentre(ship.boat)
		distance = from.Distance(end)
		if distance < 0 {
			distance = 0
		}
	}
	cycles := cannonProjBaseCycles + cannonProjPerTile*max(1, distance)
	g.actor.PerformAnimation(cannonAnimAttack, 0)
	s.animateCannon(g, cannonLocAttack)
	flash := cannonGraphicFire0 + (g.loc.Rotation & 3)
	for _, viewer := range mutualViewers(g.captain) {
		sendSeaGraphic(viewer, flash, cannonDeckTile(g))
	}
	projEnd := end
	lockon := 0
	if npc != nil {
		projEnd = npcCentre(npc)
		lockon = npc.GetIndex() + 1
	}
	endHeight := math.Round(float64(impactHeight) / cannonHeightScale)
	for _, viewer := range mutualViewers(g.captain) {
		sendSeaProjectile(viewer, from, projEnd, cycles, ball.Projectile, cannonProjStartHeight, endHeight, lockon, 0, cannonProjAngle, cannonProjProgress)
	}
	hitTicks := max(1, cycles/30)
	damage := s.rollCannonDamage(g, ball, npc)
	s.sendAmmo(g, false)
	setHasTarget(g, true)
	if g.crew == nil {
		sendVarbit(g.captain, varbitLastFired, ball.Type)
	}
	if npc != nil {
		npc.PerformGraphic(cannonGraphicImpact, impactHeight, cycles)
		rollAccuracy, experience, afterEffects := false, false, false
		hit := game.NewPendingHitConfig(&g.captain.Mobile, &npc.Mobile, cannonCombatMethod{}, game.PendingHitConfig{
			Delay:                 max(0, hitTicks-1),
			RollAccuracy:          &rollAccuracy,
			Experience:            &experience,
			HandleAfterHitEffects: &afterEffects,
			Damage:                &damage,
		})
		game.AddPendingHit(hit)
		captain := g.captain
		s.seaLater(hitTicks, func() { playSound(captain, cannonSoundImpact, 0) })
		s.emitEvent("sea-combat:creature-attacked", creatureAttackedEvent{Player: g.captain, NPC: npc, Boat: g.boat})
		s.rewardCannonXP(g, damage)
	} else if onShipHit != nil {
		s.seaLater(hitTicks, func() { onShipHit(damage) })
	}
	return damage, true
}

// npcCentre is an NPC footprint's centre tile
// (Projectile.centreOf).
func npcCentre(npc *game.NPC) game.Location {
	at := npc.Location()
	offset := (max(1, npc.Size()) - 1) / 2
	return game.Location{X: at.X + offset, Y: at.Y + offset, Z: at.Z}
}

// rewardCannonXP is the XP for a shot's rolled damage
// (overkill counts) (Cannon.SeaCombat.js rewardXp).
func (s *shared) rewardCannonXP(g *gunner, damage int) {
	if damage <= 0 {
		return
	}
	if g.crew == nil {
		grantSailingXP(g.captain, float64(damage))
		grantXP(g.captain, game.SkillRanged, float64(damage*rangedXPPerDamage))
		return
	}
	grantSailingXP(g.captain, float64(damage)*crewXPShare)
	last := int64(-1 << 62)
	if value, ok := g.captain.GetAttribute(watchingAttribute).(int64); ok {
		last = value
	}
	if s.cycle()-last >= watchingGapTicks {
		g.captain.SetAttribute(watchingAttribute, s.cycle())
		spam(g.captain, msgWatching)
	}
}

// noAmmo clears the target; a crewmate says so once until
// they next fire (Cannon.SeaCombat.js noAmmo).
func (s *shared) noAmmo(g *gunner) {
	g.target = nil
	setHasTarget(g, false)
	s.sendAmmo(g, false)
	if g.crew == nil || g.outOfAmmo {
		return
	}
	g.outOfAmmo = true
	spam(g.captain, msgCrewNoAmmo)
	if line := s.crewSay(g.crew.npc, g.crew.crew, "noAmmo"); line == "" {
		g.crew.npc.ForceChat(msgCrewNoAmmoLine)
	}
}

// animateCannon plays a loc animation on the cannon for
// the captain and those who see them.
func (s *shared) animateCannon(g *gunner, animID int) {
	s.animateDeckLoc(g.captain, g.boat, deckLocRow(g.loc), animID)
}

// mannedBy is the gunner the player is, if they man a
// cannon (Cannon.SeaCombat.js mannedBy).
func (s *shared) mannedBy(p *game.Player) *gunner {
	g := s.seaState.manned[p]
	if g == nil || g.crew != nil || g.actor != &p.Mobile {
		return nil
	}
	return g
}

// playerAtCannon reports whether a player mans the cannon
// on a hotspot (Cannon.SeaCombat.js playerAt).
func (s *shared) playerAtCannon(boat *game.Boat, hotspot int) bool {
	g := s.seaState.gunners[cannonKey{boat: boat, hotspot: hotspot}]
	return g != nil && g.crew == nil
}

// manCannon mans a cannon (Cannon.SeaCombat.js man).
func (s *shared) manCannon(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, loc game.BoatDeckLoc, stats *cannonStats) {
	s.attachSeaTicking()
	hotspot := s.tables.hotspotAt(owned, loc.X, loc.Y)
	// A crewmate at this cannon leaves it to the player.
	s.emitEvent("sailing:cannon-taken", crewFacilityTakenEvent{Player: p, Boat: boat, Hotspot: hotspot})
	g := &gunner{
		boat: boat, owned: owned, hotspot: hotspot, loc: loc, stats: stats,
		captain: p, actor: &p.Mobile, stance: p.Location(),
		prevCategory: getVarbit(p, varbitCombatWeaponCat),
		prevComMode:  getVarp(p, varpComMode),
	}
	s.seaState.gunners[cannonKey{boat: boat, hotspot: hotspot}] = g
	s.seaState.manned[p] = g
	sendVarbit(p, varbitFacilityLockedIn, lockedInCannon)
	sendVarp(p, varpCombatFacilityInUse, loc.ID)
	sendVarp(p, varpCombatFacilityData, stats.dataRow)
	sendVarbit(p, varbitHotspotNumber, hotspot+1)
	sendVarbit(p, varbitCombatWeaponCat, cannonWeaponCategory)
	sendVarp(p, varpComMode, cannonComMode)
	spam(p, msgManCannon)
	s.sendAmmo(g, false)
	sendVarbit(p, panelPlayerAtFacility(hotspot), 1)
	sendString(p, categoryCannonText, cannonCategoryUID)
	p.MovementQueue().Reset(true)
	face := game.Location{X: boat.DeckBaseX() + loc.X, Y: boat.DeckBaseY() + loc.Y, Z: 0}
	p.SetPositionToFace(&face)
	p.PerformAnimation(cannonAnimEngage, 0)
	s.animateCannon(g, cannonLocEngage)
	s.seaLater(1, func() {
		if s.seaState.gunners[cannonKey{boat: boat, hotspot: hotspot}] != g {
			return
		}
		p.PerformAnimation(cannonAnimIdle, 0)
		s.animateCannon(g, cannonLocEngaged)
	})
}

// disengageCannon leaves the cannon: everything manning
// set goes back (Cannon.SeaCombat.js disengage).
func (s *shared) disengageCannon(p *game.Player, message bool) {
	g := s.seaState.manned[p]
	delete(s.seaState.manned, p)
	if g == nil || g.crew != nil {
		return
	}
	delete(s.seaState.gunners, cannonKey{boat: g.boat, hotspot: g.hotspot})
	sendVarp(p, varpCombatFacilityData, -1)
	sendVarp(p, varpCombatFacilityInUse, -1)
	sendVarbit(p, panelPlayerAtFacility(g.hotspot), 0)
	sendVarbit(p, varbitHotspotNumber, 0)
	sendVarbit(p, varbitFacilityLockedIn, 0)
	s.sendAmmo(g, true)
	setHasTarget(g, false)
	sendVarbit(p, varbitCombatWeaponCat, g.prevCategory)
	sendVarp(p, varpComMode, g.prevComMode)
	if message {
		spam(p, msgDisengage)
	}
	if p.IsRegistered() {
		p.PerformAnimation(game.ResetAnimationID, 0)
		if core := s.sailingCore(); core != nil && core.InstanceAboard(p) == g.boat {
			s.animateCannon(g, cannonLocDisengaged)
		}
	}
}

// syncCrewGunners turns the crew slice's manning records
// into gunners (Cannon.SeaCombat.js manByCrew and its
// stop): a record appearing mans the cannon, a record
// going stops it. The player keeps a cannon they took.
func (s *shared) syncCrewGunners() {
	if s.crewState == nil {
		return
	}
	for key, member := range s.crewState.cannonManned {
		if member == nil || member.npc == nil {
			continue
		}
		existing := s.seaState.gunners[key]
		if existing != nil {
			if existing.crew == nil {
				continue // the player keeps it
			}
			if existing.crew == member {
				continue
			}
			s.stopCrewGunner(existing)
		}
		s.manCannonByCrew(key.boat, member, key.hotspot)
	}
	for key, g := range s.seaState.gunners {
		if g.crew == nil {
			continue
		}
		if s.crewState.cannonManned[key] != g.crew {
			s.stopCrewGunner(g)
		}
	}
}

// manCannonByCrew mans a crewmate on a cannon
// (Cannon.SeaCombat.js manByCrew).
func (s *shared) manCannonByCrew(boat *game.Boat, member *crewMember, hotspot int) {
	s.attachSeaTicking()
	loc, stats, ok := s.cannonOn(boat, hotspot)
	if !ok || s.playerAtCannon(boat, hotspot) {
		return
	}
	core := s.sailingCore()
	if core == nil {
		return
	}
	captain := core.OwnerOf(boat)
	owned := core.OwnedOf(boat)
	if captain == nil || owned == nil {
		return
	}
	g := &gunner{
		boat: boat, owned: owned, hotspot: hotspot, loc: loc, stats: stats,
		captain: captain, actor: &member.npc.Mobile, crew: member,
	}
	s.seaState.gunners[cannonKey{boat: boat, hotspot: hotspot}] = g
	member.npc.PerformAnimation(cannonAnimEngage, 0)
	s.animateCannon(g, cannonLocEngage)
	s.sendAmmo(g, false)
	s.seaLater(1, func() {
		if s.seaState.gunners[cannonKey{boat: boat, hotspot: hotspot}] != g {
			return
		}
		member.npc.PerformAnimation(cannonAnimIdle, 0)
		s.animateCannon(g, cannonLocEngaged)
	})
}

// stopCrewGunner stops a crewmate's gunning (manByCrew's
// stop).
func (s *shared) stopCrewGunner(g *gunner) {
	key := cannonKey{boat: g.boat, hotspot: g.hotspot}
	if s.seaState.gunners[key] != g {
		return
	}
	delete(s.seaState.gunners, key)
	g.crew.npc.PerformAnimation(game.ResetAnimationID, 0)
	setHasTarget(g, false)
	s.sendAmmo(g, true)
	if core := s.sailingCore(); core != nil && core.InstanceAboard(g.captain) == g.boat {
		s.animateCannon(g, cannonLocDisengaged)
	}
}

// cannonOrderOf is a cannon's current crew order.
func (s *shared) cannonOrderOf(boat *game.Boat, hotspot int) int {
	if s.crewState == nil {
		return orderCaptains
	}
	return s.crewCannonOrderOf(boat, hotspot)
}

// expireFireAtWill puts the crew back on the captain's
// targets when "fire at will" runs out
// (Cannon.SeaCombat.js expireFireAtWill).
func (s *shared) expireFireAtWill(g *gunner) {
	if s.crewState == nil {
		return
	}
	key := cannonKey{boat: g.boat, hotspot: g.hotspot}
	order, ok := s.crewState.cannonOrders[key]
	if !ok || order.order != orderFireAtWill || s.cycle() < order.until {
		return
	}
	s.crewState.cannonOrders[key] = cannonOrder{order: orderCaptains}
	sendVarbit(g.captain, panelFollowingTarget(g.hotspot), orderCaptains)
}

// holdCannonFire clears a cannon gunner's target
// (Cannon.SeaCombat.js holdFire).
func (s *shared) holdCannonFire(boat *game.Boat, hotspot int) {
	g := s.seaState.gunners[cannonKey{boat: boat, hotspot: hotspot}]
	if g == nil {
		return
	}
	g.target = nil
	setHasTarget(g, false)
}

// validTarget reports whether a creature can be fired at:
// alive, attackable and not the player's only
// (Cannon.SeaCombat.js validTarget).
func (s *shared) validTarget(npc *game.NPC) bool {
	return npc != nil && npc.IsRegistered() && npc.Hitpoints > 0 && s.creatureOf(npc) != nil && !npc.Dying
}

// cannonAttackOption is the captain's Attack on a
// creature: crewmates following the captain's target take
// it; a captain on a cannon fires it
// (Cannon.SeaCombat.js attackOption).
func (s *shared) cannonAttackOption(event *plugins.NpcAttackOptionEvent) {
	p, npc := event.Player, event.NPC
	if core := s.sailingCore(); core != nil {
		if boat := core.InstanceAboard(p); boat != nil && s.validTarget(npc) {
			s.captainTargets(p, boat, npc)
		}
	}
	g := s.mannedBy(p)
	if g == nil {
		return
	}
	event.Handled = true
	p.MovementQueue().Reset(true)
	if !s.validTarget(npc) || !s.cannonInReach(g, npc) {
		p.SendMessage(msgCantReach)
		return
	}
	g.target = npc
}

// captainTargets gives the captain's target to crew
// following it; the captain calls "Fire!"
// (Cannon.SeaCombat.js captainTargets).
func (s *shared) captainTargets(p *game.Player, boat *game.Boat, npc *game.NPC) {
	called := false
	for _, g := range s.seaState.gunners {
		if g.boat != boat || g.crew == nil || s.cannonOrderOf(boat, g.hotspot) != orderCaptains {
			continue
		}
		if !s.cannonInReach(g, npc) {
			continue
		}
		g.target = npc
		called = true
	}
	if called {
		p.ForceChat("Fire!")
	}
}

// anyTarget is a target for a crewmate firing at will: the
// nearest creature the cannon reaches
// (Cannon.SeaCombat.js anyTarget).
func (s *shared) anyTarget(g *gunner) *game.NPC {
	from := cannonTile(g)
	var best *game.NPC
	bestDistance := -1
	for _, npc := range g.captain.LocalNPCs() {
		if !s.validTarget(npc) || !s.cannonInReach(g, npc) {
			continue
		}
		if distance := distanceToNpc(from, npc); bestDistance < 0 || distance < bestDistance {
			best, bestDistance = npc, distance
		}
	}
	return best
}

// cannonTick is each tick of the cannons: gunners who left
// their cannon stop, the rest fire when their cannon is
// ready (Cannon.SeaCombat.js tick).
func (s *shared) cannonTick() {
	s.syncCrewGunners()
	cycle := s.cycle()
	core := s.sailingCore()
	for key, g := range s.seaState.gunners {
		if g.crew == nil {
			here := g.captain.Location()
			stayed := core != nil && core.InstanceAboard(g.captain) == g.boat &&
				here.X == g.stance.X && here.Y == g.stance.Y
			if _, _, ok := s.cannonOn(g.boat, g.hotspot); !stayed || !ok {
				s.disengageCannon(g.captain, false)
				continue
			}
		} else if s.seaState.gunners[key] != g {
			continue
		}
		if g.crew != nil && g.target == nil && s.cannonOrderOf(g.boat, g.hotspot) == orderFireAtWill {
			g.target = s.anyTarget(g)
		}
		if g.crew != nil {
			s.expireFireAtWill(g)
		}
		if g.target == nil {
			continue
		}
		if !s.validTarget(g.target) || !s.cannonInReach(g, g.target) {
			if g.crew == nil && s.validTarget(g.target) {
				g.captain.SendMessage(msgCantReach)
			}
			g.target = nil
			setHasTarget(g, false)
			continue
		}
		if cycle < g.nextAttackTick {
			continue
		}
		g.nextAttackTick = cycle + int64(g.stats.attackRate)
		s.fireCannon(g, g.target, nil, nil)
	}
}

// clickedCannon is the deck loc of the cannon a player
// clicked, with the boat and its stats
// (Cannon.SeaCombat.js clickedCannon).
func (s *shared) clickedCannon(event *plugins.ObjectInteractionEvent) (*cannonStats, *game.Boat, *game.OwnedBoat, *game.BoatDeckLoc) {
	stats := s.cannonAt(event.ObjectID)
	if stats == nil {
		return nil, nil, nil, nil
	}
	boat, owned := s.ownBoat(event.Player)
	if boat == nil {
		return stats, nil, nil, nil
	}
	manager := s.boatManager()
	if manager == nil {
		return stats, nil, nil, nil
	}
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return stats, nil, nil, nil
	}
	for i := range spec.Locs {
		loc := &spec.Locs[i]
		if loc.ID == event.ObjectID &&
			boat.DeckBaseX()+loc.X == event.Location.X &&
			boat.DeckBaseY()+loc.Y == event.Location.Y {
			return stats, boat, owned, loc
		}
	}
	return stats, boat, owned, nil
}

// operateCannon is Operate: man the cannon, or leave it
// when already manning it (Cannon.SeaCombat.js operate).
func (s *shared) operateCannon(event *plugins.ObjectInteractionEvent) bool {
	stats, boat, owned, loc := s.clickedCannon(event)
	if stats == nil {
		return false
	}
	p := event.Player
	if boat == nil || loc == nil {
		p.SendMessage(msgOwnBoatOnly)
		return true
	}
	deckTile := game.Location{X: boat.DeckBaseX() + loc.X, Y: boat.DeckBaseY() + loc.Y, Z: 0}
	if !p.Location().IsWithinDistance(deckTile, cannonReach) {
		return true
	}
	if current := s.mannedBy(p); current != nil {
		if current.boat == boat && current.hotspot == s.tables.hotspotAt(owned, loc.X, loc.Y) {
			s.disengageCannon(p, true)
			return true
		}
		s.disengageCannon(p, false)
	}
	if sailingMaxLevel(p) < stats.sailing {
		p.SendMessage(fmt.Sprintf("You need a Sailing level of %d to operate this cannon.", stats.sailing))
		return true
	}
	if p.Skills().CurrentLevel(game.SkillRanged) < stats.ranged {
		p.SendMessage(fmt.Sprintf("You need a Ranged level of %d to operate this cannon.", stats.ranged))
		return true
	}
	s.manCannon(p, boat, owned, *loc, stats)
	return true
}

// checkAmmunition is Check-ammunition
// (Cannon.SeaCombat.js checkAmmunition).
func (s *shared) checkAmmunition(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if ball := s.ballByType(getVarbit(p, varbitPreferredAmmunition)); ball != nil {
		p.SendMessage(fmt.Sprintf("Your preferred ammunition is set to %s.", red(ball.Name+"s")))
	} else {
		p.SendMessage(msgNoPreferred)
	}
	return true
}

// resetAmmunition is Reset-ammunition
// (Cannon.SeaCombat.js resetAmmunition).
func (s *shared) resetAmmunition(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	sendVarbit(p, varbitPreferredAmmunition, 0)
	p.SendMessage(msgPreferredReset)
	s.refreshAmmo(p)
	return true
}

// useCannonball makes a cannonball used on a cannon the
// preferred one (Cannon.SeaCombat.js useBall).
func (s *shared) useCannonball(event *plugins.ItemOnObjectEvent) {
	ball := s.ballByItem(event.ItemID)
	if ball == nil || s.cannonAt(event.ObjectID) == nil {
		return
	}
	event.Handled = true
	p := event.Player
	sendVarbit(p, varbitPreferredAmmunition, ball.Type)
	p.SendMessage(fmt.Sprintf("Your preferred ammunition has been set to %s.", red(ball.Name+"s")))
	s.refreshAmmo(p)
}

// refreshAmmo re-sends the ammunition of every cannon on
// the player's boat (Cannon.SeaCombat.js refreshAmmo).
func (s *shared) refreshAmmo(p *game.Player) {
	for _, g := range s.seaState.gunners {
		if g.captain == p {
			s.sendAmmo(g, false)
		}
	}
}

// seaCargoChanged refreshes ammunition when the hold
// changes (Cannon.SeaCombat.js onCargoChanged).
func (s *shared) seaCargoChanged(payload any) {
	if p := portEventPlayer(payload); p != nil {
		s.refreshAmmo(p)
	}
}

// forgetCannon forgets a player's gunners
// (Cannon.SeaCombat.js forget).
func (s *shared) forgetCannon(p *game.Player) {
	s.disengageCannon(p, false)
	for key, g := range s.seaState.gunners {
		if g.captain == p {
			delete(s.seaState.gunners, key)
		}
	}
}

// cannonLeft forgets a boat's gunners and orders when it
// is left (Cannon.SeaCombat.js onLeft).
func (s *shared) cannonLeft(payload any) {
	event, ok := payload.(game.SailingLeftPayload)
	if !ok || event.Boat == nil {
		return
	}
	if event.Player != nil {
		s.disengageCannon(event.Player, false)
	}
	for key, g := range s.seaState.gunners {
		if g.boat == event.Boat {
			delete(s.seaState.gunners, key)
		}
	}
	if s.crewState != nil {
		for key := range s.crewState.cannonOrders {
			if key.boat == event.Boat {
				delete(s.crewState.cannonOrders, key)
			}
		}
	}
}

// wireCannonSeams hands the crew slice its cannon lookups
// (crew_jobs.go seams).
func (s *shared) wireCannonSeams() {
	crewCannonPlayerAt = func(boat *game.Boat, hotspot int) bool {
		return s.playerAtCannon(boat, hotspot)
	}
	crewCannonClearTarget = func(boat *game.Boat, hotspot int) {
		s.holdCannonFire(boat, hotspot)
	}
}
