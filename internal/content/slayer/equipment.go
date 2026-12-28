package slayer

// Equipment (Equipment.Slayer.js): protective Slayer
// equipment (data/slayer-gear.json, from the Wiki).
//
//   - A monster that punishes the unprotected (banshees
//     without earmuffs, dust devils without a facemask...)
//     lands its hit, at its unprotected max, and drains stats.
//   - Kurask and turoth only take damage from leaf-bladed
//     weapons, broad ammunition and Magic Dart.
//   - A thrall deals them, and a Vyrewatch Sentinel, no damage
//     ("magic:thrall-attack").
//   - Content may give a Slayer helmet's protection without one
//     ("slayer:helmet", a league relic).
//
// Wiring (Mobile.AsNPC landed in game/combatant.go, so every
// rule below identifies the monster through the event's
// *game.Mobile — the ENGINE GAP Worker C recorded is closed):
//
//   - onCombatHitRoll (hitRoll, TS hitRoll): the monster is
//     event.Attacker.AsNPC(), the victim event.Target
//     .AsPlayer(); forceAccurate / forceMaxHit /
//     bypassProtectionPrayer read back by the pipeline.
//   - onCombatHitDamage (hitDamage): the player->monster
//     direction zeroes kurask/turoth and harpie-bug-swarm
//     hits (TS npcHit, via onPlayerDealtDamage /
//     onNpcHitModify — neither exists in Go; the Damage is
//     the pipeline's own *game.HitDamage, shared through
//     the adapter, so SetDamage(0) zeroes the splat at
//     construction time, PendingHit.emitHitDamage,
//     game/combat_hitqueue.go:758,842,1081). The
//     monster->player direction sets the unprotected hit
//     to its gear value (TS incomingDamage, see below).
//     StatusDamage hits never fire onCombatHitDamage (no
//     production caller today), so immunity does not apply
//     to them — the slayer.go header records it.
//   - onCombatHitResolved (hitResolved, TS hitResolved):
//     the monster is event.Attacker.AsNPC(), the victim
//     event.Target.AsPlayer(); drains + forceChat.
//   - magic:thrall-attack (thrallAttack, as before: its
//     payload carries the target NPC; no Go producer yet).
//   - slayer:helmet (helmetGiven, as before: the emit side,
//     answered by content that gives the helmet's effects).
//
// NOT wired — registerIncomingDamageModifier (TS
// incomingDamage): the Go modifier receives only (target
// *Mobile, hit *HitDamage, damage int) — the TS context
// argument (attacker) has no Go carrier, and the only
// attacker carrier on the hit, hit.Source(), is nil when
// every modifier runs: Source is set in
// ApplyResolvedHitDamage (game/combat_factory.go:969),
// which runs AFTER the incoming-damage application in
// ExecuteHit (ApplyHitTimeDefences :887 and
// ApplyDeferredImpactIncoming :895 both precede
// ApplyResolvedHitDamage :920), and GetHitDamage's own
// ApplyIncomingHitDamage call (:189) runs on a freshly
// rolled, unsourced HitDamage. Verified against
// combat_factory.go:189,348,357-372,965-973. The
// unprotected-hit VALUE therefore runs through
// onCombatHitDamage instead (above), which carries the
// attacker. Deviation from TS: the value override runs at
// hit construction, before ExecuteHit's Elysian reduction,
// where TS's modifier runs after it — an Elysian spirit
// shield can still reduce an unprotected hit in Go.

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const slayerHelmetName = "Slayer helmet"

// MagicThrallAttackEvent is the payload for
// magic:thrall-attack { target, cancelled }: a thrall's
// attack on a monster thralls can't hurt. No Go producer
// exists yet (no thrall system); the shape is the one TS's
// thrallAttack implies (target is the NPC object).
type MagicThrallAttackEvent struct {
	Target    *game.NPC
	Cancelled bool
}

// gearMonsterByName returns the gear rule for a monster name,
// or nil.
func gearMonsterByName(name string) *gearMonster {
	for i := range gearMonsters {
		for _, n := range gearMonsters[i].Names {
			if n == name {
				return &gearMonsters[i]
			}
		}
	}
	return nil
}

// isImmuneMonster reports whether a monster name is a kurask
// or turoth (immune except to leaf-bladed weapons, broad
// ammunition and Magic Dart).
func isImmuneMonster(name string) bool {
	for _, n := range gearImmune.Names {
		if n == name {
			return true
		}
	}
	return false
}

// isThrallImmuneMonster reports whether a monster name is one
// thralls can't hurt.
func isThrallImmuneMonster(name string) bool {
	// Cave kraken joins the list upstream; the generated
	// table still transcribes the old JSON.
	if name == "Cave kraken" {
		return true
	}
	for _, n := range gearThrallImmune {
		if n == name {
			return true
		}
	}
	return false
}

// needsWornByName returns the needsWorn rule for a monster
// name, or nil.
func needsWornByName(name string) *gearNeedsWornRow {
	for i := range gearNeedsWorn {
		for _, n := range gearNeedsWorn[i].Names {
			if n == name {
				return &gearNeedsWorn[i]
			}
		}
	}
	return nil
}

// skillByName maps an OSRS skill name to its game constant,
// or -1. The cache's stat ids index Skill.values() in the
// same order (Slayer is 18).
func skillByName(name string) int {
	switch strings.ToUpper(name) {
	case "ATTACK":
		return game.SkillAttack
	case "DEFENCE":
		return game.SkillDefence
	case "STRENGTH":
		return game.SkillStrength
	case "HITPOINTS":
		return game.SkillHitpoints
	case "RANGED":
		return game.SkillRanged
	case "PRAYER":
		return game.SkillPrayer
	case "MAGIC":
		return game.SkillMagic
	case "COOKING":
		return game.SkillCooking
	case "WOODCUTTING":
		return game.SkillWoodcutting
	case "FLETCHING":
		return game.SkillFletching
	case "FISHING":
		return game.SkillFishing
	case "FIREMAKING":
		return game.SkillFiremaking
	case "CRAFTING":
		return game.SkillCrafting
	case "SMITHING":
		return game.SkillSmithing
	case "MINING":
		return game.SkillMining
	case "HERBLORE":
		return game.SkillHerblore
	case "AGILITY":
		return game.SkillAgility
	case "THIEVING":
		return game.SkillThieving
	case "SLAYER":
		return game.SkillSlayer
	case "FARMING":
		return game.SkillFarming
	case "RUNECRAFTING":
		return game.SkillRunecrafting
	case "HUNTER":
		return game.SkillHunter
	case "CONSTRUCTION":
		return game.SkillConstruction
	}
	return -1
}

// equippedNames returns the names of the player's equipped
// items (Equipment.Slayer.js: equippedNames).
func equippedNames(p *game.Player) []string {
	if p == nil || p.Equipment() == nil {
		return nil
	}
	var out []string
	for slot := 0; slot < 14; slot++ {
		item := p.Equipment().ItemAt(slot)
		if item.IsValid() && item.ID() > 0 {
			out = append(out, p.ItemName(item.ID()))
		}
	}
	return out
}

// isSlayerHelmet reports whether an item name is any
// recolour of the Slayer helmet, imbued or not (every
// recolour has the plain helmet's protection).
func isSlayerHelmet(name string) bool {
	return strings.Contains(strings.ToLower(name), "slayer helmet")
}

// helmetGiven reports whether content gives the player a
// Slayer helmet's effects without one (slayer:helmet, a
// league relic).
func (s *shared) helmetGiven(p *game.Player) bool {
	req := &SlayerHelmetEvent{Player: p}
	s.ask("slayer:helmet", req)
	return req.Worn == "imbued" || req.Worn == "plain"
}

// protectedFrom reports whether the player is protected from
// a monster's rule (Equipment.Slayer.js: protectedFrom).
func (s *shared) protectedFrom(p *game.Player, monster *gearMonster) bool {
	names := equippedNames(p)
	for _, prefix := range monster.Protection {
		for _, name := range names {
			if prefix == slayerHelmetName {
				if isSlayerHelmet(name) {
					return true
				}
			} else if strings.HasPrefix(name, prefix) {
				return true
			}
		}
	}
	for _, prefix := range monster.Protection {
		if prefix == slayerHelmetName && s.helmetGiven(p) {
			return true
		}
	}
	return false
}

// unprotectedRule returns the monster's rule when it attacks
// this player unprotected, or nil.
func (s *shared) unprotectedRule(attackerName string, target *game.Player) *gearMonster {
	monster := gearMonsterByName(attackerName)
	if monster == nil || s.protectedFrom(target, monster) {
		return nil
	}
	return monster
}

// unprotectedHit is the damage an unprotected player takes
// from this monster's hit, 0 when the rule sets none
// (Equipment.Slayer.js: unprotectedHit).
func (s *shared) unprotectedHit(monster *gearMonster, p *game.Player) int {
	if monster == nil {
		return 0
	}
	if monster.Hit != 0 {
		return monster.Hit
	}
	if monster.HasHitRange {
		return s.between(monster.HitRange[0], monster.HitRange[1])
	}
	if monster.HitHitpointsPercent != 0 {
		level := maxSkillLevel(p, game.SkillHitpoints)
		damage := int(float64(level) * monster.HitHitpointsPercent / 100)
		if damage < 1 {
			damage = 1
		}
		return damage
	}
	return 0
}

// drain applies a monster's stat drains to the player
// (Equipment.Slayer.js: drain).
func drain(p *game.Player, monster *gearMonster) {
	if p == nil || monster == nil {
		return
	}
	set := func(name string, level int) {
		skill := skillByName(name)
		if skill < 0 {
			return
		}
		current := p.Skills().CurrentLevel(skill)
		if level > current {
			level = current
		}
		if level < 0 {
			level = 0
		}
		p.Skills().SetCurrentLevel(skill, level, true)
	}
	for name, how := range monster.DrainTo {
		skill := skillByName(name)
		if skill < 0 {
			continue
		}
		if how == "all" {
			set(name, 0)
		} else {
			set(name, p.Skills().CurrentLevel(skill)/2)
		}
	}
	for _, name := range monster.Drain {
		skill := skillByName(name)
		if skill < 0 {
			continue
		}
		basis := p.Skills().MaxLevel(skill)
		if monster.DrainOfCurrent {
			basis = p.Skills().CurrentLevel(skill)
		}
		percent := monster.DrainPercent
		if percent == 0 {
			percent = 10
		}
		amount := int(float64(basis) * percent / 100)
		if amount < 1 {
			amount = 1
		}
		set(name, p.Skills().CurrentLevel(skill)-amount)
	}
}

// hitResolvedEffects applies a monster's post-hit effects to
// an unprotected player: drains and forceChat. The event
// handler (hitResolved) resolves the attacker name from the
// event and calls this.
func (s *shared) hitResolvedEffects(attackerName string, target *game.Player) {
	monster := s.unprotectedRule(attackerName, target)
	if monster == nil {
		return
	}
	drain(target, monster)
	if monster.ForceChat != "" {
		target.ForceChat(monster.ForceChat)
	}
}

// hurtsImmune reports whether this attack can hurt a kurask
// or turoth (Equipment.Slayer.js: hurtsImmune). Magic
// checks the selected (else previous) cast against every
// spell in the gear table's immune list (TS: the spells
// list; today that is just MAGIC_DART).
func hurtsImmune(p *game.Player, combatType plugins.CombatType) bool {
	if p == nil {
		return false
	}
	switch combatType {
	case plugins.CombatTypeMagic:
		combat := p.GetCombat()
		if combat == nil {
			return false
		}
		spell := combat.SelectedSpell()
		if spell == nil {
			spell = combat.PreviousCast()
		}
		if spell == nil {
			return false
		}
		for _, name := range gearImmune.Spells {
			if dart := game.GetCombatSpellByName(name); dart != nil && spell.SpellID() == dart.SpellID() {
				return true
			}
		}
		return false
	case plugins.CombatTypeRanged:
		ammo := ""
		if p.Equipment() != nil {
			ammo = strings.ToLower(p.ItemName(p.Equipment().ItemAt(game.AmmunitionSlot).ID()))
		}
		for _, word := range gearImmune.Ammo {
			if strings.Contains(ammo, strings.ToLower(word)) {
				return true
			}
		}
		return false
	default:
		weapon := ""
		if p.Equipment() != nil {
			weapon = p.ItemName(p.Equipment().ItemAt(game.WeaponSlot).ID())
		}
		for _, prefix := range gearImmune.Weapons {
			if strings.HasPrefix(weapon, prefix) {
				return true
			}
		}
		return false
	}
}

// npcHitZeroed reports whether a player's hit on a monster
// it can't harm is zeroed: a harpie bug swarm without its
// lantern, or a kurask / turoth hit by the wrong weapon,
// ammo or spell (Equipment.Slayer.js: npcHit). The caller
// passes the target name and returns whether the hit is
// zeroed; the event handler (hitDamage) resolves the name
// from the event.
func (s *shared) npcHitZeroed(attacker *game.Player, targetName string, combatType plugins.CombatType) bool {
	if needs := needsWornByName(targetName); needs != nil {
		if attacker == nil {
			return true
		}
		for _, name := range needs.Worn {
			if wornItemName(attacker, name) {
				return false
			}
		}
		return true
	}
	if !isImmuneMonster(targetName) {
		return false
	}
	if attacker == nil {
		return true
	}
	return !hurtsImmune(attacker, combatType)
}

// hitRoll is onCombatHitRoll (Equipment.Slayer.js: hitRoll):
// a monster attacking an unprotected player always lands,
// at its maximum, and bypasses protection prayer when the
// rule says so. The monster is event.Attacker.AsNPC(), the
// victim event.Target.AsPlayer(); anything else (a player
// attacker, an NPC victim) passes through.
func (s *shared) hitRoll(event *plugins.CombatHitRollEvent) {
	if event == nil {
		return
	}
	npc := event.Attacker.AsNPC()
	if npc == nil {
		return
	}
	target := event.Target.AsPlayer()
	if target == nil {
		return
	}
	monster := s.unprotectedRule(s.npcName(npc), target)
	if monster == nil {
		return
	}
	event.ForceAccurate = true
	if monster.Hit != 0 || monster.HasHitRange || monster.HitHitpointsPercent != 0 {
		event.ForceMaxHit = true
	}
	if monster.BypassPrayer {
		event.BypassProtectionPrayer = true
	}
}

// hitDamage is onCombatHitDamage (Equipment.Slayer.js: npcHit
// + incomingDamage). Two directions, told apart by the
// target:
//
//   - Player -> monster: zero a hit on a monster the player
//     can't harm (a harpie bug swarm without its lantern,
//     or a kurask / turoth hit by the wrong weapon, ammo or
//     spell). The Damage is the pipeline's own *game.HitDamage
//     (shared through the adapter), so SetDamage(0) zeroes
//     the splat at construction time, before combat XP is
//     paid on it — the TS dealtDamage/npcHit shape, on the
//     ported hook.
//   - Monster -> player: land an unprotected hit at the
//     monster's gear value (TS incomingDamage, which the
//     incoming-damage modifier cannot carry — see the file
//     header). The roll already ran through GetHitDamage,
//     prayers included, so overriding the value here is
//     still post-prayer, as TS; Accurate is set alongside
//     because TS's hitRoll forces the accuracy and this is
//     the value site.
func (s *shared) hitDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil {
		return
	}
	if npc := event.Target.AsNPC(); npc != nil {
		attacker := event.Attacker.AsPlayer()
		if attacker == nil {
			return
		}
		if s.npcHitZeroed(attacker, s.npcName(npc), event.CombatType) {
			if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
				damage.SetDamage(0)
			}
		}
		return
	}
	npc := event.Attacker.AsNPC()
	if npc == nil {
		return
	}
	target := event.Target.AsPlayer()
	if target == nil {
		return
	}
	monster := s.unprotectedRule(s.npcName(npc), target)
	if monster == nil {
		return
	}
	if damage := s.unprotectedHit(monster, target); damage != 0 {
		if hitDamage, ok := event.Damage.(*game.HitDamage); ok && hitDamage != nil {
			hitDamage.SetDamage(damage)
		}
		event.Accurate = true
	}
}

// hitResolved is onCombatHitResolved (Equipment.Slayer.js:
// hitResolved): a landed hit from a monster on an
// unprotected player drains stats and force-chats. The
// monster is event.Attacker.AsNPC(), the victim
// event.Target.AsPlayer().
func (s *shared) hitResolved(event *plugins.CombatHitResolvedEvent) {
	if event == nil {
		return
	}
	npc := event.Attacker.AsNPC()
	if npc == nil {
		return
	}
	target := event.Target.AsPlayer()
	if target == nil {
		return
	}
	s.hitResolvedEffects(s.npcName(npc), target)
}

// thrallAttack answers magic:thrall-attack: no damage to a
// monster thralls can't hurt (Wiki, Thrall; Vyrewatch
// Sentinel).
func (s *shared) thrallAttack(payload any) {
	req, ok := payload.(*MagicThrallAttackEvent)
	if !ok || req == nil || req.Target == nil {
		return
	}
	if isThrallImmuneMonster(s.npcName(req.Target)) {
		req.Cancelled = true
	}
}

// registerEquipment wires Equipment: the combat hooks
// (hitRoll / hitDamage / hitResolved) plus
// magic:thrall-attack. registerIncomingDamageModifier is
// deliberately NOT registered: its event cannot identify
// the monster (see the file header) — the unprotected-hit
// value runs through hitDamage instead.
func (s *shared) registerEquipment() {
	s.api.OnCombatHitRoll(s.hitRoll)
	s.api.OnCombatHitDamage(s.hitDamage)
	s.api.OnCombatHitResolved(s.hitResolved)
	s.api.OnCustomEvent("magic:thrall-attack", s.thrallAttack)
}
