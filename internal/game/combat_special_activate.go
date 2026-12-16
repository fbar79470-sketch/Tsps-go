package game

// Special-attack activation: the port of CombatSpecial.activate
// (CombatSpecial.ts:286-397) and activateUtility (:383-397),
// plus the special-attack orb component registry the widget
// route reads (NetworkBuilder.ts:199-218). No arming route
// existed in Go before phase 77: specials could register and
// drain, but no click could arm one.
//
// Deviations, named:
//   - The onSpecialAttackDisabled gate reads the
//     Hooks.SpecialAttackDisabled seam; the hub family is not
//     started, so production leaves it nil (nothing disabled),
//     the TS no-hooks result.
//   - The developer queued-attack spam exemption
//     (CombatSpecial.ts:330-331) is not ported: Go Player
//     carries no rights read at this layer, so a developer's
//     queued special pays the affordability check like anyone.
//   - updateBar's weapon special-bar/meter tail is not sent
//     (the updateSpecialAttackOrb precedent: TS sends it
//     through the no-op PlayerSession.write).

// specialAttackOrbIDs are the special-attack orb component
// uids (SPECIAL_ATTACK_ORB_COMPONENTS, NetworkBuilder.ts:
// 199-204: orbs/orbs_nomap/orbs_osm/orbs_osm_nomap
// :specbutton), resolved from the cache gamevals at boot.
// Empty (NoCache, tests) leaves the orb route inert; the
// combat-tab spec buttons still arm.
var specialAttackOrbIDs []int

// SetSpecialAttackOrbIDs installs the special-attack orb
// component uids. Called once at boot by the server wiring.
func SetSpecialAttackOrbIDs(ids []int) {
	specialAttackOrbIDs = append([]int(nil), ids...)
}

// IsSpecialAttackOrb reports whether uid is a special-attack
// orb component (isSpecialAttackOrb, NetworkBuilder.ts:
// 207-218).
func IsSpecialAttackOrb(uid int) bool {
	for _, id := range specialAttackOrbIDs {
		if id == uid {
			return true
		}
	}
	return false
}

// specialAffordable is CombatSpecial.affordable
// (CombatSpecial.ts:155-158) through the Go cost seam:
// special.Cost carries the Hooks.SpecialAttackCost modifier;
// the allow-anyway answer has no Go form.
func specialAffordable(p *Player, special *CombatSpecial, itemID int) bool {
	return p.GetCombat().SpecialPercentage() >= special.Cost(p, itemID)
}

// ActivateCombatSpecial is CombatSpecial.activate
// (CombatSpecial.ts:286-379): arm or disarm the wielded
// weapon's special, or run an offhand utility special when
// equipmentSlot names one (hasSlot). A slot special that is
// not a skipAttack utility does nothing, as in TS.
func ActivateCombatSpecial(p *Player, equipmentSlot int, hasSlot bool) {
	if p == nil {
		return
	}
	combat := p.GetCombat()
	var selected *CombatSpecial
	if hasSlot {
		if item := p.Equipment().ItemAt(equipmentSlot); item.IsValid() {
			selected = CombatSpecialForItem(item.ID())
		}
	} else {
		selected = combat.GetCombatSpecial()
	}
	if selected == nil || (hasSlot && (selected.Traits == nil || !selected.Traits.SkipAttack)) {
		return
	}
	if dueling := p.Dueling(); dueling.InDuel() && dueling.RuleSet(DuelRuleNoSpecialAttacks) {
		return
	}
	if Hooks.SpecialAttackDisabled != nil && (hasSlot || !combat.IsSpecialActivated()) {
		if message := Hooks.SpecialAttackDisabled(p, selected.ID); message != "" {
			p.SendMessage(message)
			updateSpecialAttackOrb(&p.Mobile)
			return
		}
	}
	if hasSlot {
		activateUtilitySpecial(p, selected, equipmentSlot)
		return
	}
	if combat.IsSpecialActivated() {
		combat.SetSpecialActivated(false)
		updateSpecialAttackOrb(&p.Mobile)
		return
	}
	spec := combat.GetCombatSpecial()
	if spec == nil {
		return
	}
	if spec.Traits != nil && spec.Traits.SkipAttack {
		activateUtilitySpecial(p, spec, WeaponSlot)
		return
	}
	queuedAttack := spec.Traits != nil && spec.Traits.QueuedAttack
	combat.SetSpecialActivated(true)
	updateSpecialAttackOrb(&p.Mobile)
	if !queuedAttack {
		return
	}
	weaponID := -1
	if weapon := p.Equipment().GetWeapon(); weapon.IsValid() {
		weaponID = weapon.ID()
	}
	if !specialAffordable(p, spec, weaponID) {
		p.SendMessage("You don't have enough power left.")
		combat.SetSpecialActivated(false)
		updateSpecialAttackOrb(&p.Mobile)
		return
	}
	target := combat.Target()
	if target != nil && GetMethod(&p.Mobile).Type() == CombatTypeMelee {
		instant := spec.Traits.BypassAttackDelay
		if instant || combat.GetAttackDelay() <= 0 {
			method := GetMethod(&p.Mobile)
			if !combat.PerformNewAttack(true) {
				combat.SetSpecialActivated(false)
				updateSpecialAttackOrb(&p.Mobile)
				return
			}
			speed := method.AttackSpeed(&p.Mobile)
			if spec.Traits.AttackSpeedTicks != nil {
				speed = *spec.Traits.AttackSpeedTicks
			}
			speed = combat.emitAttackSpeed(target, method.Type(), speed)
			if instant {
				combat.ExtendAttackDelay(speed)
			} else {
				combat.SetAttackDelay(speed)
			}
		} else {
			combat.SetSpecialAttackQueued(true)
		}
		return
	}
	p.SendMessage("Warning: Since the maul's special is an instant attack, it will be wasted when used on a first strike.")
}

// activateUtilitySpecial is CombatSpecial.activateUtility
// (CombatSpecial.ts:383-397): an instant utility special
// resolves on the press; the plugin method's Start owns the
// drain and effect. An offhand utility leaves the weapon's
// armed special alone.
func activateUtilitySpecial(p *Player, spec *CombatSpecial, equipmentSlot int) {
	itemID := -1
	if item := p.Equipment().ItemAt(equipmentSlot); item.IsValid() {
		itemID = item.ID()
	}
	if !specialAffordable(p, spec, itemID) {
		p.SendMessage("You don't have enough power left.")
		return
	}
	combat := p.GetCombat()
	activated := combat.IsSpecialActivated()
	if spec.Method != nil {
		spec.Method.Start(&p.Mobile, &p.Mobile)
	}
	combat.SetSpecialActivated(equipmentSlot != WeaponSlot && activated)
	updateSpecialAttackOrb(&p.Mobile)
}
