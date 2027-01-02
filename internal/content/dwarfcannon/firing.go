package dwarfcannon

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Turning and firing (Firing.DwarfCannon.js), as
// captured: the flag a tick after "Fire", then each tick
// the barrel shoots into the direction it faces and
// turns clockwise, N, NE, E, SE, S, SW, W, NW.

// cannonballMethod is the cannonballs' CombatMethod:
// ranged, no hits of its own (the PendingHit carries
// the damage).
type cannonballMethod struct {
	game.BaseCombatMethod
}

func (cannonballMethod) Type() game.CombatType { return game.CombatTypeRanged }
func (cannonballMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	return nil
}

// startFiringTask is the cannon's one-tick loop: decay
// first, then firing, until the cannon is gone.
func (s *shared) startFiringTask(c *cannon) {
	if tm := s.tasks(); tm != nil {
		tm.Schedule(game.NewTask(1, func(cycle int64) bool {
			if c.gone {
				return true
			}
			s.decayTick(c)
			if !c.gone && !c.broken {
				s.firingTick(c)
			}
			return c.gone
		}))
	}
}

func (s *shared) firingTick(c *cannon) {
	if !c.firing {
		return
	}
	owner := c.player
	if owner == nil || !owner.IsRegistered() {
		c.firing = false
		return
	}
	since := s.cycle() - c.firedAt
	if since < 1 {
		return
	}
	if since == 1 {
		owner.SendVarp(varpFiring, firingFlag)
		return
	}
	var target *game.NPC
	if c.balls() > 0 {
		target = s.findTarget(c, c.direction)
	}
	shot := false
	if target != nil {
		s.animate(c, c.kind.fire+c.direction)
		areaSound(c.centre, soundFire)
		s.shoot(c, target)
		shot = true
	}
	c.direction = (c.direction + 1) % len(directions)
	areaSound(c.centre, soundTurn)
	s.animate(c, c.kind.turn+c.direction)
	if shot {
		s.ammoNotification(c)
		if c.balls() == 0 {
			s.stopFiring(c)
			owner.SendMessage("<col=ef1020>Your cannon is out of ammo.</col>")
		}
	}
}

// canTarget is whether the cannon may shoot this NPC
// (ours upstream where the Wiki doesn't say; sea
// creatures belong to ship cannons).
func (s *shared) canTarget(owner *game.Player, npc *game.NPC) bool {
	if !npc.IsRegistered() || npc.CurrentHitpoints() <= 0 ||
		npc.GetCombat().Untargetable() || npc.Dying {
		return false
	}
	if npc.Owner() != nil && npc.Owner() != owner {
		return false
	}
	if npc.PrivateArea() != owner.PrivateArea() {
		return false
	}
	name, actions := "", []string(nil)
	if seamNPCInfo != nil {
		name, actions = seamNPCInfo(npc.ID, owner)
	}
	attackable := false
	for _, action := range actions {
		if action == "Attack" {
			attackable = true
		}
	}
	if !attackable || noCannonNPCs[name] {
		return false
	}
	if s.seaCreature(npc) {
		return false
	}
	if npc.GetTimers().Has(game.TimerKeyAttackImmunity) {
		return false
	}
	if !game.MultiCombatBetween(&owner.Mobile, &npc.Mobile) {
		// Single combat: the owner's foe first, else the
		// foe's other attacker keeps it.
		if foe := owner.GetCombat().Attacker(); foe != nil &&
			foe != &npc.Mobile && mobileAlive(foe) {
			return false
		}
		if attacker := npc.GetCombat().Attacker(); attacker != nil &&
			attacker != &owner.Mobile {
			return false
		}
	}
	return game.CanAttackByPolicy(&owner.Mobile, &npc.Mobile,
		cannonballMethod{}) == game.CanAttackOK
}

func mobileAlive(m *game.Mobile) bool {
	if m == nil {
		return false
	}
	if seamNPCs != nil {
		for _, n := range seamNPCs() {
			if n != nil && &n.Mobile == m {
				return n.CurrentHitpoints() > 0
			}
		}
	}
	if seamPlayers != nil {
		for _, p := range seamPlayers() {
			if p != nil && &p.Mobile == m {
				return p.Skills().CurrentLevel(game.SkillHitpoints) > 0
			}
		}
	}
	return true
}

// seaCreature asks sailing's sea-combat registry
// ("sea-combat:creature-of" {npc, creature}).
func (s *shared) seaCreature(npc *game.NPC) bool {
	payload := map[string]any{"npc": npc, "creature": false}
	if s.emit != nil {
		s.emit("sea-combat:creature-of", payload)
	}
	creature, _ := payload["creature"].(bool)
	return creature
}

// findTarget is the nearest NPC the cannon may shoot in
// the facing direction, the owner's attacker first.
func (s *shared) findTarget(c *cannon, direction int) *game.NPC {
	owner := c.player
	if seamNPCs == nil || owner == nil {
		return nil
	}
	foe := owner.GetCombat().Attacker()
	var nearest *game.NPC
	nearestDistance := math.MaxInt
	for _, npc := range seamNPCs() {
		if npc == nil {
			continue
		}
		at := npc.Location()
		if at.Z != c.sw.Z || !at.IsWithinDistance(c.centre, 20) {
			continue
		}
		if !inZone(direction, at.X-c.centre.X, at.Y-c.centre.Y) {
			continue
		}
		if !s.canTarget(owner, npc) {
			continue
		}
		size := max(1, npc.Size())
		if !game.CanProjectileAttackBounds(c.sw, 3, 3, at, size, size) {
			continue
		}
		if foe != nil && foe == &npc.Mobile {
			return npc
		}
		if distance := at.Distance(c.centre); distance < nearestDistance {
			nearest, nearestDistance = npc, distance
		}
	}
	return nearest
}

// poweredStaffCharged reports whether method is a powered
// staff with a charge to cast with: one with no charges
// casts nothing, so it counts as any other staff (Melee).
func poweredStaffCharged(method game.CombatMethod, owner *game.Player) bool {
	ps, ok := method.(interface{ PoweredStaff() bool })
	if !ok || !ps.PoweredStaff() {
		return false
	}
	if charged, ok := method.(interface {
		PoweredStaffCharged(*game.Player) bool
	}); ok && !charged.PoweredStaffCharged(owner) {
		return false
	}
	return true
}

// accuracyStyle picks the style the owner's accuracy
// rolls as (Wiki): a ranged weapon rolls Ranged; a
// charged powered staff rolls whichever of Ranged and
// Melee is higher; anything else Melee. Defence is
// Ranged "heavy" either way.
func accuracyStyle(method game.CombatMethod, rangedRoll, meleeRoll int) game.CombatType {
	return accuracyStyleFor(method, nil, rangedRoll, meleeRoll)
}

func accuracyStyleFor(method game.CombatMethod, owner *game.Player, rangedRoll, meleeRoll int) game.CombatType {
	if method != nil && method.Type() == game.CombatTypeRanged {
		return game.CombatTypeRanged
	}
	if poweredStaffCharged(method, owner) {
		if rangedRoll > meleeRoll {
			return game.CombatTypeRanged
		}
		return game.CombatTypeMelee
	}
	return game.CombatTypeMelee
}

func (s *shared) accurate(owner *game.Player, npc *game.NPC) bool {
	method := game.GetMethod(&owner.Mobile)
	style := game.CombatTypeMelee
	if method != nil && method.Type() == game.CombatTypeRanged {
		style = game.CombatTypeRanged
	} else if poweredStaffCharged(method, owner) {
		ranged := game.SpecialRollsMobiles(&owner.Mobile, &npc.Mobile,
			game.CombatTypeRanged, game.CombatTypeRanged, "heavy")
		melee := game.SpecialRollsMobiles(&owner.Mobile, &npc.Mobile,
			game.CombatTypeMelee, game.CombatTypeRanged, "heavy")
		style = accuracyStyleFor(method, owner, ranged.Attack, melee.Attack)
	}
	if s.rollAccuracy != nil {
		return s.rollAccuracy(owner, npc, style)
	}
	return game.RollAccuracyMobilesTyped(&owner.Mobile, &npc.Mobile,
		style, game.CombatTypeRanged, "heavy")
}

// shoot fires one ball at the NPC: granite first; max
// hit 30 steel, 35 granite (Wiki); the hit lands the
// next tick (captured).
func (s *shared) shoot(c *cannon, npc *game.NPC) {
	owner := c.player
	granite := c.granite > 0
	maxHit, projectileID := maxHitSteel, projectileSteel
	if granite {
		c.granite--
		maxHit, projectileID = maxHitGranite, projectileGranite
	} else {
		c.steel--
	}
	s.save(c)
	s.sendVars(c)
	cycles := projectileStraight
	if c.direction%2 == 1 {
		cycles = projectileDiagonal
	}
	game.NewProjectile(c.centre, npcCentre(npc), npc, projectileID,
		0, cycles, projectileStartH, projectileEndH, nil).
		WithAngle(projectileAngle).
		WithProgress(projectileProgress).
		SendProjectile()
	damage := 0
	if s.accurate(owner, npc) {
		damage = int(s.randFloat() * float64(maxHit+1))
		if damage > maxHit {
			damage = maxHit
		}
		if hp := npc.CurrentHitpoints(); damage > hp {
			damage = hp
		}
	}
	recordShot249(owner, granite, damage)
	noAccuracy, noExperience, noAfterEffects := false, false, false
	hit := game.NewPendingHitConfig(&owner.Mobile, &npc.Mobile,
		cannonballMethod{}, game.PendingHitConfig{
			Delay:                 0,
			RollAccuracy:          &noAccuracy,
			Experience:            &noExperience,
			HandleAfterHitEffects: &noAfterEffects,
			Damage:                &damage,
		})
	game.AddPendingHit(hit)
}

func npcCentre(npc *game.NPC) game.Location {
	at := npc.Location()
	offset := (max(1, npc.Size()) - 1) / 2
	return game.Location{X: at.X + offset, Y: at.Y + offset, Z: at.Z}
}

// payExperience: 2 Ranged XP per damage dealt, no
// Hitpoints XP (Wiki).
func (s *shared) payExperience(event *plugins.CombatHitResolvedEvent) {
	if event == nil {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit.TotalDamage() <= 0 {
		return
	}
	if _, ok := hit.CombatMethod().(cannonballMethod); !ok {
		return
	}
	if seamPlayers == nil {
		return
	}
	for _, attacker := range seamPlayers() {
		if attacker != nil && &attacker.Mobile == hit.Attacker() {
			attacker.Skills().AddExperience(game.SkillRanged,
				rangedXPPerDmg*hit.TotalDamage())
			attacker.SetAttribute(rangedXPAttr249,
				attr249(attacker, rangedXPAttr249)+
					rangedXPPerDmg*hit.TotalDamage())
			return
		}
	}
}

// The Notifications settings: a popup when the cannon
// runs low or out (Notification.DwarfCannon.js).
const (
	varbitLowAmmoPopup = 14175
	varbitLowAmmoAt    = 14176
	varbitNoAmmoPopup  = 14177
)

func (s *shared) ammoNotification(c *cannon) {
	owner := c.player
	snd := senderOf(owner)
	if snd == nil || s.emit == nil {
		return
	}
	balls := c.balls()
	switch {
	case balls == 0 && snd.GetVarbit(varbitNoAmmoPopup) != 0:
		s.emit("notification:show", map[string]any{
			"player": owner, "title": "Dwarf multicannon",
			"text": "Your cannon is out of ammo.",
		})
	case balls > 0 && balls == snd.GetVarbit(varbitLowAmmoAt) &&
		snd.GetVarbit(varbitLowAmmoPopup) != 0:
		s.emit("notification:show", map[string]any{
			"player": owner, "title": "Dwarf multicannon",
			"text": "Your cannon is low on ammo.",
		})
	}
}
