package sailing

import (
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Sea creatures fighting a boat, their loot, repair kits
// and deck combat (Creatures.SeaCombat.js,
// Loot.SeaCombat.js, Repairs.SeaCombat.js,
// DeckCombat.SeaCombat.js). A creature hit by a player on
// their boat, or an aggressive one a boat comes near,
// takes the boat as its target: it never fights the
// player, it attacks the boat. Its drops wait for the
// harvest instead of landing on the water.
//
// Degradations: Go combat has no CombatPosition root
// distance (combat measures raw locations), so a player's
// bow/spell attacks on creatures from the deck are
// engine-blocked even though deckCanAttack allows them;
// the cannon is the working weapon. No Go emitter exists
// for combat:burn-immune, so burn immunity is answered
// but never queried. npc-drops:roll-table and
// npc-drops:place have no Go answerers (see loot).

// Creature constants (Creatures.SeaCombat.js:13-20,
// Loot.SeaCombat.js:13-40, Repairs.SeaCombat.js:13-24).
const (
	aggressionRange  = 8
	giveUpDistance   = 20
	soundBoatBlocked = 11165
	soundBoatDamaged = 10700

	corpseTicks    = 200
	pickUpDistance = 1
	netRange       = 10
	animPickUp     = 827
	animNet        = 13273
	graphicNetCast = 3519
	graphicNetProj = 3520
	graphicNetHit  = 3521
	graphicNetDrag = 3522
	graphicNetGone = 3523
	netProjDelay   = 30
	netProjCycles  = 90
	netProjAngle   = 255
	netProjProg    = 112
	netProjStartH  = 32
	netImpactDelay = 60
	netDragStart   = 3
	netDragTicks   = 4
	netLootTicks   = 9
	pullTicks      = 6
	soundLoot      = 2581
	scriptLootFly  = 7192

	animRepair       = 13252
	soundRepair      = 2101
	repairDelayTicks = 3
	attackDelayTicks = 3
	msgRepaired      = "You use the repair kit to fix up the boat."
	msgNotAboard     = "You need to be on a boat to use a repair kit."
	msgNotYours      = "That isn't yours to harvest."
	msgUnderBoat     = "You can't interact with something under the boat!"
)

var repairSoundDelays = []int{15, 30, 45}

// creatureAttackSounds are the creatures' attack sounds.
// The generated tables dropped attackSound from
// SeaCreatureRow, so the ten are transcribed here
// (data/sea-combat.json).
var creatureAttackSounds = map[int]int{
	15214: 10933, // Eagle ray
	15216: 10933, // Butterfly ray
	15218: 10933, // Stingray
	15220: 10933, // Manta ray
	15222: 10925, // Osprey
	15226: 10915, // Frigatebird
	15228: 10936, // Tern
	15230: 10802, // Mogre
	15232: 10802, // Mogre
	15234: 10912, // Dolphin
}

// burnImmuneExempt are the creatures fire can burn
// (Creatures.SeaCombat.js burnImmune).
var burnImmuneExempt = map[string]bool{
	"Osprey": true, "Albatross": true, "Frigatebird": true, "Tern": true,
}

// creatureFight is a creature's fight with a boat.
type creatureFight struct {
	boat           *game.Boat
	player         *game.Player
	nextAttackTick int64
}

// corpse is a dead creature awaiting harvest.
type corpse struct {
	owner       *game.Player
	creature    *SeaCreatureRow
	damageShare float64
	damagers    []*game.Player
	harvesting  bool
}

// deathSnapshot is a creature's combat record kept across
// its death (Loot.SeaCombat.js damageAtDeath).
type deathSnapshot struct {
	hitpoints int
	entries   []game.DamagerEntry
}

// engageCreature takes a boat as a creature's target (or
// keeps the one it has) (Creatures.SeaCombat.js engage).
// The player's own boat aboard is the target; a guest's
// hit engages the boat they stand on through its owner.
func (s *shared) engageCreature(npc *game.NPC, p *game.Player) {
	s.attachSeaTicking()
	if s.creatureOf(npc) == nil || npc.Hitpoints <= 0 {
		return
	}
	core := s.sailingCore()
	if core == nil {
		return
	}
	boat := core.InstanceAboard(p)
	if boat == nil {
		return
	}
	if fight := s.seaState.fights[npc]; fight != nil && fight.boat == boat {
		return
	}
	s.seaState.fights[npc] = &creatureFight{boat: boat, player: p, nextAttackTick: s.cycle() + 1}
	// Its walk is this unit's while it fights: over the
	// water, and not back to its spawn.
	npc.SetScriptedMovement(true)
	npc.MovementQueue().SetIgnoreClipping(true)
	npc.GetCombat().Reset()
}

// releaseCreature ends a creature's fight
// (Creatures.SeaCombat.js release).
func (s *shared) releaseCreature(npc *game.NPC) {
	if _, ok := s.seaState.fights[npc]; !ok {
		return
	}
	delete(s.seaState.fights, npc)
	npc.SetScriptedMovement(false)
	npc.MovementQueue().SetIgnoreClipping(false)
	npc.MovementQueue().Reset(true)
}

// sailableFootprint reports whether a creature's footprint
// can stand on these sea tiles (Creatures.SeaCombat.js
// sailable).
func (s *shared) sailableFootprint(x, y, size, level int) bool {
	manager := s.boatManager()
	if manager == nil {
		return false
	}
	for dx := 0; dx < size; dx++ {
		for dy := 0; dy < size; dy++ {
			if !manager.IsSailable(x+dx, y+dy, level) {
				return false
			}
		}
	}
	return true
}

// creatureStep is one step over the water toward (or,
// away, from) a tile: diagonal first, then straight
// (Creatures.SeaCombat.js step).
func (s *shared) creatureStep(npc *game.NPC, tx, ty int, away bool) bool {
	at := npc.Location()
	size := max(1, npc.Size())
	towards := func(target, low int) int {
		switch {
		case target < low:
			return -1
		case target > low+size-1:
			return 1
		}
		return 0
	}
	sign := func(v int) int {
		switch {
		case v < 0:
			return -1
		case v > 0:
			return 1
		}
		return 0
	}
	sx, sy := towards(tx, at.X), towards(ty, at.Y)
	if away {
		sx, sy = -sx, -sy
		if sx == 0 {
			sx = sign(at.X - tx)
			if sx == 0 {
				sx = 1
			}
		}
		if sy == 0 {
			sy = sign(at.Y - ty)
			if sy == 0 {
				sy = 1
			}
		}
	}
	candidates := [][2]int{{sx, sy}, {sx, 0}, {0, sy}}
	for _, candidate := range candidates {
		dx, dy := candidate[0], candidate[1]
		if dx == 0 && dy == 0 {
			continue
		}
		if !s.sailableFootprint(at.X+dx, at.Y+dy, size, at.Z) {
			continue
		}
		queue := npc.MovementQueue()
		queue.Reset(true)
		queue.AddCheckpoint(game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z})
		queue.SetIgnoreClipping(true)
		return true
	}
	return false
}

// rollCreatureHit is the hit a creature lands on a boat: 0
// on a miss, else its roll less the keel's armour
// (Creatures.SeaCombat.js rollHit).
func (s *shared) rollCreatureHit(npc *game.NPC, owned *game.OwnedBoat) int {
	row, ok := s.boatType(owned.Type)
	if !ok {
		return 0
	}
	stats := s.statsOf(row, owned)
	def, hasDef := npc.Definition().(game.NPCCombatDefinition)
	maxHit := 0
	if hasDef {
		maxHit = def.MaxHit()
	}
	attackType := npc.Definition().AttackType()
	var defenceBonus, level int
	switch attackType {
	case definition.CombatTypeMagic:
		defenceBonus, level = stats.defence["magicDefence"], npcStatOf(npc, 4)
	case definition.CombatTypeRanged:
		defenceBonus, level = stats.defence["standardRangedDefence"], npcStatOf(npc, 3)
	default:
		defenceBonus = max(stats.defence["stabDefence"], stats.defence["slashDefence"], stats.defence["crushDefence"])
		level = npcStatOf(npc, 0)
	}
	attack := (level + 9) * 64
	defence := (stats.defence["defence"] + 9) * (defenceBonus + 64)
	if mathRandFloat64() >= game.HitChance(attack, defence) {
		return 0
	}
	return max(0, int(mathRandFloat64()*float64(maxHit+1))-stats.Armour/100)
}

// creatureAttack is a creature's attack on its boat: the
// animation and sound now, the hit a tick later
// (Creatures.SeaCombat.js attack).
func (s *shared) creatureAttack(npc *game.NPC, fight *creatureFight) {
	creature := s.creatureOf(npc)
	centre := boatCentre(fight.boat)
	npc.SetPositionToFace(&centre)
	if anim := npc.GetAttackAnim(&fight.player.Mobile); anim > 0 {
		npc.PerformAnimation(anim, 0)
	}
	if creature != nil {
		if sound := creatureAttackSounds[creature.NPC]; sound > 0 {
			playSound(fight.player, sound, 0)
		}
	}
	s.seaLater(1, func() {
		if s.seaState.fights[npc] != fight || npc.Hitpoints <= 0 {
			return
		}
		core := s.sailingCore()
		if core == nil || core.InstanceAboard(fight.player) != fight.boat {
			return
		}
		owned := core.ActiveBoat(fight.player)
		if owned == nil {
			return
		}
		damage := s.rollCreatureHit(npc, owned)
		if damage > 0 {
			playSound(fight.player, soundBoatDamaged, 0)
		} else {
			playSound(fight.player, soundBoatBlocked, 0)
		}
		s.damagePlayerBoat(fight.player, damage, nil, nil, npc)
	})
}

// creatureTick is each tick of the creature fights
// (Creatures.SeaCombat.js tick).
func (s *shared) creatureTick() {
	cycle := s.cycle()
	core := s.sailingCore()
	for npc, fight := range s.seaState.fights {
		if !npc.IsRegistered() || npc.Hitpoints <= 0 || s.creatureOf(npc) == nil ||
			core == nil || core.InstanceAboard(fight.player) != fight.boat {
			s.releaseCreature(npc)
			continue
		}
		// Go's combat retaliation would walk the creature
		// after the player; the creature fights the boat,
		// never the player (TS core denies the fight).
		if npc.GetCombat().Target() != nil {
			npc.GetCombat().Reset()
		}
		distance := s.distanceToBoat(npc, fight.boat)
		if distance > giveUpDistance {
			s.releaseCreature(npc)
			continue
		}
		centre := boatCentre(fight.boat)
		if distance == 0 {
			s.creatureStep(npc, centre.X, centre.Y, true)
			continue
		}
		reach := 1
		if creature := s.creatureOf(npc); creature != nil {
			reach = creature.Reach
		}
		if distance > reach {
			s.creatureStep(npc, centre.X, centre.Y, false)
			continue
		}
		npc.MovementQueue().Reset(true)
		if cycle < fight.nextAttackTick {
			continue
		}
		speed := 4
		if def, ok := npc.Definition().(game.NPCCombatDefinition); ok {
			speed = def.AttackSpeed()
		}
		fight.nextAttackTick = cycle + int64(max(1, speed))
		s.creatureAttack(npc, fight)
	}
	s.creatureAggression()
}

// creatureAggression takes aggressive creatures near a
// player's boat onto it (Creatures.SeaCombat.js
// aggression).
func (s *shared) creatureAggression() {
	manager := s.boatManager()
	core := s.sailingCore()
	if manager == nil || core == nil {
		return
	}
	for _, boat := range manager.All() {
		if boat.Static {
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
		if owner == nil || core.InstanceAboard(owner) != boat {
			continue
		}
		for _, npc := range owner.LocalNPCs() {
			if s.creatureOf(npc) == nil || s.seaState.fights[npc] != nil || npc.Hitpoints <= 0 {
				continue
			}
			if !npc.Definition().IsAggressive() {
				continue
			}
			if s.distanceToBoat(npc, boat) <= aggressionRange {
				s.engageCreature(npc, owner)
			}
		}
	}
}

// creatureAttacked engages a creature a cannon shot hit
// (Creatures.SeaCombat.js attacked).
func (s *shared) creatureAttacked(payload any) {
	event, ok := payload.(creatureAttackedEvent)
	if ok && event.Player != nil && event.NPC != nil {
		s.engageCreature(event.NPC, event.Player)
	}
}

// creatureHitResolved engages a creature hit by a player
// on their own boat (Creatures.SeaCombat.js hitResolved).
func (s *shared) creatureHitResolved(event *plugins.CombatHitResolvedEvent) {
	attacker := event.Attacker.AsPlayer()
	target := event.Target.AsNPC()
	if attacker == nil || target == nil {
		return
	}
	if s.creatureOf(target) != nil {
		if core := s.sailingCore(); core != nil && core.InstanceAboard(attacker) != nil {
			s.engageCreature(target, attacker)
		}
	}
}

// burnImmuneEvent is "combat:burn-immune" {target,
// immune}. Go has no emitter for it yet; the answerer is
// registered so the immunity lands when the engine asks.
type burnImmuneEvent struct {
	Target *game.Mobile
	Immune bool
}

// burnImmune marks sea creatures burn-immune but for the
// birds (Creatures.SeaCombat.js burnImmune).
func (s *shared) burnImmune(payload any) {
	event, ok := payload.(*burnImmuneEvent)
	if !ok || event == nil || event.Target == nil {
		return
	}
	if creature := s.creatureOf(event.Target.AsNPC()); creature != nil && !burnImmuneExempt[creature.Name] {
		event.Immune = true
	}
}

// ---------------------------------------------------------------------------
// Loot (Loot.SeaCombat.js)
// ---------------------------------------------------------------------------

// lootHitResolved records the damage a player actually
// landed on a creature (Loot.SeaCombat.js hitResolved):
// Go applies a hit's damage before the resolved hook
// runs, so HealthLost is the applied amount.
func (s *shared) lootHitResolved(event *plugins.CombatHitResolvedEvent) {
	attacker := event.Attacker.AsPlayer()
	target := event.Target.AsNPC()
	if attacker == nil || target == nil || s.creatureOf(target) == nil {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil {
		return
	}
	landed := s.seaState.landed[target]
	if landed == nil {
		landed = map[*game.Player]int{}
		s.seaState.landed[target] = landed
	}
	// The shared combat owner decides when this player's
	// earlier fight has expired/reset.
	if !target.GetCombat().DamageMapContains(event.Attacker) {
		landed[attacker] = 0
	}
	// The splats apply after the resolved event (the hit
	// queue applies pending damage later in the same
	// process), so the landed total accumulates as each
	// splat lands.
	for _, part := range hit.Hits() {
		part.OnApplied(func(damageTaken int) {
			landed[attacker] += damageTaken
		})
	}
}

// lootBeforeDeath keeps a creature's combat record across
// its death (Loot.SeaCombat.js beforeDeath).
func (s *shared) lootBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event.PreventDeath || s.creatureOf(event.NPC) == nil {
		return
	}
	_, maxHP := game.HitpointsOf(&event.NPC.Mobile)
	s.seaState.deathSnap[event.NPC] = &deathSnapshot{
		hitpoints: maxHP,
		entries:   event.NPC.GetCombat().RecentDamagerEntries(),
	}
}

// lootDeath turns a dead creature into its corpse for two
// minutes (Loot.SeaCombat.js onDeath). The respawn waits
// out the corpse: remains 200 ticks, then the usual
// respawn (TS queues the respawn at remains expiry).
func (s *shared) lootDeath(event *plugins.NpcDeathEvent) {
	creature := s.creatureByNPCID(event.NpcID)
	if creature == nil {
		return
	}
	npc := event.NPC
	if event.Remains != nil {
		event.Remains.Ticks = corpseTicks
		event.Remains.RespawnTicks = corpseTicks + npc.Definition().Respawn()
		event.Remains.HasRespawnTicks = true
	}
	npc.GetCombat().Reset()
	npc.SetNpcTransformationID(creature.Dead)
	npc.SetHitpoints(1)
	snapshot := s.seaState.deathSnap[npc]
	delete(s.seaState.deathSnap, npc)
	applied := 0
	if landed := s.seaState.landed[npc]; landed != nil {
		applied = landed[event.Killer]
	} else if snapshot != nil {
		for _, entry := range snapshot.entries {
			if entry.Player == event.Killer {
				applied = entry.Damage
				break
			}
		}
	}
	delete(s.seaState.landed, npc)
	// Synthetic/admin deaths without a combat snapshot
	// retain the usual solo reward.
	damageShare := 1.0
	if snapshot != nil {
		damageShare = min(1, max(0, float64(applied)/float64(max(1, snapshot.hitpoints))))
	}
	damagers := event.Damagers
	if len(damagers) == 0 && event.Killer != nil {
		damagers = []*game.Player{event.Killer}
	}
	s.seaState.corpses[npc] = &corpse{
		owner: event.Killer, creature: creature, damageShare: damageShare, damagers: damagers,
	}
	s.seaLater(corpseTicks, func() { delete(s.seaState.corpses, npc) })
}

// lootClaim keeps sea creatures' drops for the harvest
// (Loot.SeaCombat.js claimDrops).
func (s *shared) lootClaim(payload any) {
	event, ok := payload.(*npcdrops.ClaimEvent)
	if ok && event != nil && s.creatureByNPCID(event.NpcID) != nil {
		event.Handled = true
	}
}

// lootRewardContext answers a harvest's creature and
// damage share (Loot.SeaCombat.js rewardContext).
func (s *shared) lootRewardContext(payload any) {
	event, ok := payload.(*seaRewardContextEvent)
	if !ok || event == nil {
		return
	}
	c := s.seaState.corpses[event.NPC]
	if c == nil || c.owner != event.Player {
		return
	}
	event.CreatureNPC = c.creature.NPC
	event.CreatureName = c.creature.Name
	event.DamageShare = c.damageShare
	event.Found = true
}

// lootRoute reaches a corpse from the deck at a net's
// throw (Loot.SeaCombat.js route).
func (s *shared) lootRoute(event *plugins.NpcRouteEvent) {
	if s.corpseCreatureOf(event.NPC) == nil {
		return
	}
	event.Range = netRange
	event.IgnoreProjectileClip = true
}

// harvest takes a corpse's loot (Loot.SeaCombat.js
// harvest): beside the hull a pickup, further out a net.
func (s *shared) harvest(event *plugins.NpcInteractionEvent) bool {
	p, npc := event.Player, event.NPC
	c := s.seaState.corpses[npc]
	if c == nil {
		return false
	}
	if c.owner != p {
		p.SendMessage(msgNotYours)
		return true
	}
	if c.harvesting {
		return true
	}
	distance := 0
	if boat, _ := s.ownBoat(p); boat != nil {
		distance = s.distanceToBoat(npc, boat)
	}
	c.harvesting = true
	p.MovementQueue().Reset(true)
	at := npc.Location()
	p.SetPositionToFace(&at)
	if distance <= pickUpDistance {
		p.PerformAnimation(animPickUp, 0)
		s.seaLater(1, func() { s.loot(p, npc, c) })
		return true
	}
	p.PerformAnimation(animNet, 0)
	p.PerformGraphic(graphicNetCast, 0, 0)
	p.PerformGraphic(graphicNetHit, 0, netImpactDelay)
	manager := s.boatManager()
	if manager != nil {
		start := manager.RootLocation(&p.Mobile)
		for _, viewer := range mutualViewers(p) {
			sendSeaProjectile(viewer, start, npcCentre(npc), netProjCycles, graphicNetProj, netProjStartH, 0, npc.GetIndex()+1, netProjDelay, netProjAngle, netProjProg)
		}
	}
	for tick := 0; tick < netDragTicks; tick++ {
		s.seaLater(netDragStart+tick, func() {
			if npc.IsRegistered() {
				npc.PerformGraphic(graphicNetDrag, 0, 0)
			}
		})
	}
	// Dying locked its movement; the net moves it.
	npc.MovementQueue().SetBlockMovement(false)
	npc.SetScriptedMovement(true)
	npc.MovementQueue().SetIgnoreClipping(true)
	for tick := 1; tick <= pullTicks; tick++ {
		s.seaLater(tick, func() { s.pullCorpse(p, npc) })
	}
	s.seaLater(netDragStart+netDragTicks, func() {
		if npc.IsRegistered() {
			npc.PerformGraphic(graphicNetGone, 0, 0)
		}
	})
	s.seaLater(netLootTicks, func() { s.loot(p, npc, c) })
	return true
}

// pullCorpse is one tile of the net's pull towards the
// player, stopping beside the hull (Loot.SeaCombat.js
// pull).
func (s *shared) pullCorpse(p *game.Player, npc *game.NPC) {
	if !npc.IsRegistered() {
		return
	}
	if boat, _ := s.ownBoat(p); boat != nil && s.distanceToBoat(npc, boat) <= 1 {
		return
	}
	manager := s.boatManager()
	if manager == nil {
		return
	}
	towards := manager.RootLocation(&p.Mobile)
	s.creatureStep(npc, towards.X, towards.Y, false)
}

// rollTableRequest is "npc-drops:roll-table" {player,
// npcId, drops, npc}: one roll of an NPC's whole table.
// No Go answerer exists yet; loot falls back to
// npc-drops:extra-rolls (see loot).
type rollTableRequest struct {
	Player   *game.Player
	NPC      *game.NPC
	NpcID    int
	Drops    []npcdrops.Drop
	Answered bool
}

// placeDropsRequest is "npc-drops:place" {player, drops,
// location}: place drops on the ground. No Go answerer
// exists yet; loot places locally when unanswered.
type placeDropsRequest struct {
	Player   *game.Player
	Drops    []npcdrops.Drop
	Location game.Location
	Answered bool
}

// loot rolls the creature's drops (and what listeners
// add) into the inventory, and the corpse goes
// (Loot.SeaCombat.js loot).
func (s *shared) loot(p *game.Player, npc *game.NPC, c *corpse) {
	if s.seaState.corpses[npc] != c {
		return
	}
	npcID := c.creature.NPC
	request := &rollTableRequest{Player: p, NPC: npc, NpcID: npcID}
	s.emitEvent("npc-drops:roll-table", request)
	drops := request.Drops
	if !request.Answered {
		// No Go roll-table answerer: one extra main roll
		// stands in. Always/tertiary/once-per-kill entries
		// are lost until npcdrops answers roll-table.
		extra := &npcdrops.ExtraRollsEvent{Killer: p, NPC: npc, NpcID: npcID, Rolls: 1, Location: npc.Location()}
		s.emitEvent("npc-drops:extra-rolls", extra)
		drops = extra.Drops
	}
	harvestDrops := make([]seaHarvestDrop, 0, len(drops))
	for _, drop := range drops {
		harvestDrops = append(harvestDrops, seaHarvestDrop{ItemID: drop.ItemID, Amount: drop.Amount})
	}
	var extraDrops []seaHarvestDrop
	var claims []seaHarvestClaim
	s.emitEvent("sea-combat:harvest", &seaHarvestEvent{
		Player: p, NPC: npc, CreatureNPC: npcID, CreatureName: c.creature.Name,
		Drops: &harvestDrops, Extra: &extraDrops, Claims: &claims,
	})
	all := s.harvestToDrops(harvestDrops, drops)
	all = append(all, s.harvestToDrops(extraDrops, nil)...)
	add := &npcdrops.AddEvent{Killer: p, NPC: npc, NpcID: npcID, Drops: all}
	s.emitEvent("npc-drops:add", add)
	all = add.Drops
	roll := &npcdrops.RollEvent{Killer: p, NPC: npc, NpcID: npcID, Drops: all, Damagers: c.damagers}
	s.emitEvent("npc-drops:roll", roll)
	all = roll.Drops
	generated := &npcdrops.GeneratedEvent{Killer: p, NPC: npc, NpcID: npcID, Drops: all}
	s.emitEvent("npc-drops:generated", generated)
	all = generated.Drops
	for _, claim := range claims {
		if generated.Handled {
			break
		}
		for _, drop := range all {
			if drop.ItemID == claim.ItemID && drop.Amount > 0 {
				claim.Commit()
				break
			}
		}
	}
	delete(s.seaState.corpses, npc)
	s.removeCorpse(npc)
	if generated.Handled {
		return
	}
	kept := all[:0]
	for _, drop := range all {
		if drop.ItemID > 0 && drop.Amount > 0 {
			kept = append(kept, drop)
		}
	}
	// Seed box, herb sack and rune pouch take their share
	// first, so a full bag's placing below doesn't put a
	// copy on the floor. Rune-picking rides the request;
	// Go's gather payload has no runePicking field and no
	// rune-pouch answerer yet.
	for i := range kept {
		if kept[i].Noted {
			continue
		}
		for _, eventName := range []string{"seed-box:gather", "herb-sack:gather", "rune-pouch:gather"} {
			gather := &woodcutting.StorageGatherRequest{Player: p, ItemID: kept[i].ItemID, Amount: kept[i].Amount}
			s.emitEvent(eventName, gather)
			kept[i].Amount -= gather.Stored
		}
	}
	all = kept[:0]
	for _, drop := range kept {
		if drop.Amount > 0 {
			all = append(all, drop)
		}
	}
	if len(all) == 0 {
		return
	}
	type resolvedDrop struct {
		itemID, amount int
		stackable      bool
	}
	var resolved []resolvedDrop
	slotsNeeded := 0
	for _, drop := range all {
		itemID := s.droppedItemID(p, drop)
		stackable := s.isStackable(itemID)
		resolved = append(resolved, resolvedDrop{itemID: itemID, amount: drop.Amount, stackable: stackable})
		if stackable {
			if p.Inventory().GetAmount(itemID) == 0 {
				slotsNeeded++
			}
		} else {
			slotsNeeded += drop.Amount
		}
	}
	if slotsNeeded > p.Inventory().GetFreeSlots() {
		place := &placeDropsRequest{Player: p, Drops: all, Location: p.Location()}
		s.emitEvent("npc-drops:place", place)
		if !place.Answered {
			s.placeDrops(p, all)
		}
		return
	}
	key := s.seaState.lootKey
	s.seaState.lootKey++
	playSound(p, soundLoot, 0)
	for _, drop := range resolved {
		if drop.stackable {
			p.Inventory().Add(game.NewItem(drop.itemID, drop.amount), false)
		} else {
			for i := 0; i < drop.amount; i++ {
				p.Inventory().Add(game.NewItem(drop.itemID, 1), false)
			}
		}
		sendClientScript(p, scriptLootFly,
			game.ClientScriptInt(c.creature.Dead), game.ClientScriptInt(key),
			game.ClientScriptInt(drop.itemID), game.ClientScriptInt(drop.amount))
	}
	p.Inventory().RefreshItems()
}

// harvestToDrops converts harvest drops back to npcdrops
// drops, preserving the Noted flag of a matching rolled
// drop (the harvest payload has no Noted field).
func (s *shared) harvestToDrops(harvest []seaHarvestDrop, rolled []npcdrops.Drop) []npcdrops.Drop {
	used := make([]bool, len(rolled))
	out := make([]npcdrops.Drop, 0, len(harvest))
	for _, drop := range harvest {
		noted := false
		for i, original := range rolled {
			if !used[i] && original.ItemID == drop.ItemID && original.Amount == drop.Amount {
				used[i] = true
				noted = original.Noted
				break
			}
		}
		out = append(out, npcdrops.Drop{ItemID: drop.ItemID, Amount: drop.Amount, Noted: noted})
	}
	return out
}

// droppedItemID resolves the item a drop lands as: its
// note when the table drops it noted and a note exists
// (npcdrops.droppedItemID's grounding).
func (s *shared) droppedItemID(p *game.Player, drop npcdrops.Drop) int {
	if !drop.Noted {
		return drop.ItemID
	}
	src := p.ItemDefinitions()
	if src == nil {
		return drop.ItemID
	}
	notes, ok := src.(game.ItemNoteIDSource)
	if !ok || notes == nil {
		return drop.ItemID
	}
	noteID := notes.NoteID(drop.ItemID)
	if noteID <= 0 || !src.IsNoted(noteID) {
		return drop.ItemID
	}
	return noteID
}

// placeDrops puts drops on the ground under the player
// (the local npc-drops:place fallback).
func (s *shared) placeDrops(p *game.Player, drops []npcdrops.Drop) {
	if game.Hooks.DropGroundItem == nil {
		return
	}
	for _, drop := range drops {
		itemID := s.droppedItemID(p, drop)
		if s.isStackable(itemID) {
			game.Hooks.DropGroundItem(game.NewItem(itemID, drop.Amount), p.Location(), p)
		} else {
			for i := 0; i < drop.Amount; i++ {
				game.Hooks.DropGroundItem(game.NewItem(itemID, 1), p.Location(), p)
			}
		}
	}
}

// removeCorpse removes a harvested corpse; the creature
// still respawns on the unharvested corpse's time
// (Loot.SeaCombat.js removeCorpse).
func (s *shared) removeCorpse(npc *game.NPC) {
	npc.SetScriptedMovement(false)
	npc.MovementQueue().SetIgnoreClipping(false)
	if npc.IsRegistered() && s.removeNPC != nil {
		s.removeNPC(npc)
	}
}

// ---------------------------------------------------------------------------
// Repairs (Repairs.SeaCombat.js)
// ---------------------------------------------------------------------------

// applyRepairKit applies a repair kit (Repairs.SeaCombat
// .js apply): anyone aboard the boat, the food delay
// shared with eating.
func (s *shared) applyRepairKit(event *plugins.PluginItemActionEvent) bool {
	heals, ok := repairKits[event.ItemID]
	if !ok {
		return false
	}
	p := event.Player
	manager := s.boatManager()
	core := s.sailingCore()
	if manager == nil || core == nil {
		return true
	}
	boat := manager.GetBoatAboard(&p.Mobile)
	owner := core.OwnerOf(boat)
	owned := core.OwnedOf(boat)
	if boat == nil || owner == nil || owned == nil {
		p.SendMessage(msgNotAboard)
		return true
	}
	if p.GetTimers().Has(game.TimerKeyFood) {
		return true
	}
	if !p.Inventory().Contains(event.ItemID) {
		return true
	}
	p.Inventory().DeleteNumber(event.ItemID, 1)
	p.GetTimers().ExtendOrRegister(game.TimerKeyFood, repairDelayTicks)
	if boat.HelmPlayerID == nil || *boat.HelmPlayerID != p.GetIndex() {
		p.PerformAnimation(animRepair, 0)
	}
	for _, delay := range repairSoundDelays {
		playSound(p, soundRepair, delay)
	}
	spam(p, msgRepaired)
	s.healBoat(owner, owned, heals)
	hitpoints := int(s.boatHitpointsOf(owned))
	for _, guest := range core.GuestsOf(boat) {
		sendVarbit(guest, varbitSidepanelBoatHP, hitpoints)
	}
	if g := s.mannedBy(p); g != nil {
		g.nextAttackTick = max(g.nextAttackTick, s.cycle()+attackDelayTicks)
	}
	return true
}

// ---------------------------------------------------------------------------
// Deck combat (DeckCombat.SeaCombat.js)
// ---------------------------------------------------------------------------

// acrossDeck reports whether a fight crosses a deck: one
// side aboard a boat the other isn't (CombatPosition
// .acrossDeck's shape; Go combat has no root-distance
// CombatPosition yet, so deck ranged/magic remains
// engine-blocked by range even when allowed here).
func (s *shared) acrossDeck(a, b *game.Mobile) bool {
	manager := s.boatManager()
	if manager == nil {
		return false
	}
	boatA := manager.GetBoatAboard(a)
	boatB := manager.GetBoatAboard(b)
	return (boatA != nil || boatB != nil) && boatA != boatB
}

// deckCanAttack lets a player aboard their own boat attack
// sea creatures with ranged and magic, never melee
// (DeckCombat.SeaCombat.js canAttack). A creature across
// a deck never attacks the player: it attacks the boat
// (TS core's across-deck default-deny, mirrored here
// because Go combat has no such rule).
func (s *shared) deckCanAttack(event *plugins.CanAttackEvent) {
	attacker, target := event.Attacker, event.Target
	if attacker == nil || target == nil {
		return
	}
	if npc := attacker.AsNPC(); npc != nil && s.creatureOf(npc) != nil && target.AsPlayer() != nil {
		if s.acrossDeck(attacker, target) {
			event.Allow = plugins.BoolPtr(false)
		}
		return
	}
	p := attacker.AsPlayer()
	npc := target.AsNPC()
	if p == nil || npc == nil || s.creatureOf(npc) == nil {
		return
	}
	if !s.acrossDeck(attacker, target) {
		return
	}
	if core := s.sailingCore(); core == nil || core.InstanceAboard(p) == nil {
		return
	}
	if event.Method != nil && event.Method.Type() == game.CombatTypeMelee {
		event.Allow = plugins.BoolPtr(false)
		cycle := s.cycle()
		if s.seaState.deckTold[p] != cycle {
			s.seaState.deckTold[p] = cycle
			p.SendMessage(msgCantReach)
		}
		return
	}
	event.Allow = plugins.BoolPtr(true)
}
