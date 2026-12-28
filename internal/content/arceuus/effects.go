// The Arceuus self-cast effects with timers: Mark of
// Darkness, corruption (prime + application + drain), Death
// Charge, Degrime and Vile Vigour (ArceuusSpells.ts:
// placeMark :334-359, primeCorruption :361-364,
// applyCorruption :423-447, startDeathCharge :381-404,
// useDeathCharge :410-421; ArceuusUtilities.ts).
package arceuus

import (
	"osrs-go-server/internal/content/herblore"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- Mark of Darkness (ArceuusSpells.ts:334-359) ----

// markWarningTicks is the Mark warning lead
// (ArceuusSpells.ts:351: left === 10).
const markWarningTicks = 10

// markFadeGraphic is the Mark expiry graphic
// (ArceuusSpells.ts:353: cache 1886).
const markFadeGraphic = 1886

// placeMark is ArceuusSpells.placeMark: 3 ticks per base
// Magic level, x5 more with a purging staff (magic * 3 *
// (purging ? 5 : 1), ArceuusSpells.ts:336-338); a warning
// 10 ticks before it ends, then the end graphic and
// message. A recast restarts it (the token retires the old
// countdown). The countdown is not keyed to the player, so
// a click does not cancel it.
func (a *arceuus) placeMark(player *game.Player) {
	if player == nil || player.Skills() == nil {
		return
	}
	magic := player.Skills().MaxLevel(game.SkillMagic)
	ticks := magic * 3
	if game.WieldsPurgingStaff(player) {
		ticks *= 5
	}
	player.SetAttribute(game.ArceuusMarkUntilAttribute, a.now()+int64(ticks))
	token := attrCycle(player, markTokenAttribute) + 1
	player.SetAttribute(markTokenAttribute, token)
	a.marks[player] = &markSession{token: token, left: ticks}
	a.ensureTask()
}

// processMarks advances the Mark countdowns one tick (the
// placeMark Task's execute, ArceuusSpells.ts:344-356): an
// unregistered player or a stale token stops the countdown
// silently; at 10 ticks left the warning; at 0 the fade
// graphic and message.
func (a *arceuus) processMarks() {
	for player, sess := range a.marks {
		if player == nil || !player.IsRegistered() || attrCycle(player, markTokenAttribute) != sess.token {
			delete(a.marks, player)
			continue
		}
		sess.left--
		if sess.left == markWarningTicks {
			player.SendMessage("Your Mark of Darkness is about to run out.")
		}
		if sess.left > 0 {
			continue
		}
		player.PerformGraphic(markFadeGraphic, 0, 0)
		player.SendMessage("Your Mark of Darkness has faded away.")
		delete(a.marks, player)
	}
}

// ---- Corruption (ArceuusSpells.ts:361-364, 423-447) ----

// Corruption graphics: 1879 lesser, 1880 greater
// (ArceuusSpells.ts:433).
const (
	corruptionLesserGraphic  = 1879
	corruptionGreaterGraphic = 1880
)

// primeCorruption is ArceuusSpells.primeCorruption: the
// next accurate player hit may corrupt; whether the Mark
// was up is fixed at casting (Wiki).
func (a *arceuus) primeCorruption(player *game.Player, total int) {
	if player == nil {
		return
	}
	player.SetAttribute(corruptionAttribute, total)
	player.SetAttribute(corruptionMarkedAttribute, game.HasArceuusMark(&player.Mobile))
}

// validCorruptionTarget is applyCorruption's validTarget
// (ArceuusSpells.ts:425): registered, alive, and not
// warded.
func validCorruptionTarget(target *game.Player) bool {
	return target != nil && target.IsRegistered() && hitpointsOf(target) > 0 &&
		!game.HasArceuusWard(&target.Mobile)
}

// applyCorruption is ArceuusSpells.applyCorruption, wired
// to the engine's accurate-player-hit seam (PendingHit.ts:
// 447,509 via combat_hitqueue.go notifyAccuratePlayerHit):
// a primed caster's accurate hit on a valid target clears
// the prime, then corrupts with 50% chance (certain when
// marked at prime time). The drains are [1,2,3] lesser /
// [2,4,6] greater Prayer, every 10 ticks (5 when marked).
func (a *arceuus) applyCorruption(caster, target *game.Player) {
	if caster == nil || target == nil {
		return
	}
	total := attrInt(caster, corruptionAttribute)
	if total <= 0 || !validCorruptionTarget(target) {
		return
	}
	marked := caster.GetAttribute(corruptionMarkedAttribute) == true
	caster.SetAttribute(corruptionAttribute, nil)
	caster.SetAttribute(corruptionMarkedAttribute, nil)
	// Wiki: 50%, certain with the Mark (ArceuusSpells.ts:432).
	if !marked && a.randFloat() >= 0.5 {
		return
	}
	graphic := corruptionGreaterGraphic
	drains := []int{2, 4, 6}
	if total == 6 {
		graphic = corruptionLesserGraphic
		drains = []int{1, 2, 3}
	}
	target.PerformGraphic(graphic, 0, 0)
	delay := int64(10)
	if marked {
		delay = 5
	}
	a.corruptions = append(a.corruptions, &corruptionSession{
		target: target,
		drains: drains,
		delay:  delay,
		nextAt: a.now() + delay,
	})
	a.ensureTask()
}

// processCorruptions advances the corruption drains one
// tick (the applyCorruption Task: onTick stops an invalid
// target's drain before the next drain tick, execute
// drains and stops when the drains run out,
// ArceuusSpells.ts:435-446).
func (a *arceuus) processCorruptions(cycle int64) {
	kept := a.corruptions[:0]
	for _, sess := range a.corruptions {
		if !validCorruptionTarget(sess.target) {
			continue
		}
		if cycle >= sess.nextAt {
			if skills := sess.target.Skills(); skills != nil {
				skills.DecreaseCurrentLevel(game.SkillPrayer, sess.drains[sess.index], 0)
			}
			sess.index++
			if sess.index >= len(sess.drains) {
				continue
			}
			sess.nextAt += sess.delay
		}
		kept = append(kept, sess)
	}
	a.corruptions = kept
}

// ---- Death Charge (ArceuusSpells.ts:44-59, 381-421) ----

// Death Charge constants (ArceuusSpells.ts:44-59): 100
// ticks to make the kill, the spellbook varbits, the cast
// and fade sounds, the 16-tile kill range (Wiki: any tile
// of a large creature), and the 10-tick PvP window (Wiki:
// it does not trigger after PvP combat in the last ten
// ticks). The messages carry live's @mes_hl_pur@ highlight
// tag; the Go chat encoder resolves it per chatbox
// background (internal/protocol/chat.go).
const (
	deathChargeTicks           = 100
	deathChargeCooldownVarbit  = "arceuus_death_charge_cooldown"
	deathChargeActiveVarbit    = "arceuus_death_charge_active"
	deathChargeCastSound       = 5034
	deathChargeFadeSound       = 5056
	deathChargeRange           = 16
	deathChargePvpTicks        = 10
	deathChargeSpecialRestore  = 15
	deathChargeEndGraphic      = 1855
	deathChargePendingMessage  = "You already have a Death Charge pending on you."
	deathChargeCooldownMessage = "You can only cast Death Charge every 60 seconds."
	deathChargeCastMessage     = "@mes_hl_pur@Upon the death of your next foe, some of your special attack energy will be restored.</col>"
	deathChargeRestoredMessage = "@mes_hl_pur@Some of your special attack energy has been restored.</col>"
	deathChargeFadedMessage    = "@mes_hl_pur@Your Death Charge has faded away.</col>"
)

// hasDeathCharge is ArceuusSpells.hasDeathCharge
// (ArceuusSpells.ts:318-320).
func (a *arceuus) hasDeathCharge(player *game.Player) bool {
	return attrCycle(player, deathChargeUntilAttribute) > a.now()
}

// varbitSender is the session-side varbit send, reached
// through a type assertion on the player's Session (the
// Slayer setVarbit precedent).
type varbitSender interface {
	SendVarbit(id, value int)
}

// sendDeathChargeVarbit is ArceuusSpells.
// sendDeathChargeVarbit (ArceuusSpells.ts:372-375): the
// named varbit goes out when its id resolves.
func (a *arceuus) sendDeathChargeVarbit(player *game.Player, name string, value int) {
	if player == nil || player.Session == nil || a.varbitResolver == nil {
		return
	}
	id, ok := a.varbitResolver(name)
	if !ok {
		return
	}
	if w, ok := player.Session.(varbitSender); ok {
		w.SendVarbit(id, value)
	}
}

// startDeathCharge is ArceuusSpells.startDeathCharge: the
// spellbook's cooldown and active varbits go up with the
// message and sound, and 100 ticks later the cooldown ends
// and an unused charge fades (recording 4102).
func (a *arceuus) startDeathCharge(player *game.Player) {
	if player == nil {
		return
	}
	player.SetAttribute(deathChargeUntilAttribute, a.now()+deathChargeTicks)
	token := attrCycle(player, deathChargeTokenAttribute) + 1
	player.SetAttribute(deathChargeTokenAttribute, token)
	a.sendDeathChargeVarbit(player, deathChargeCooldownVarbit, 1)
	a.sendDeathChargeVarbit(player, deathChargeActiveVarbit, 1)
	player.SendMessage(deathChargeCastMessage)
	game.SendSoundEffect(player, deathChargeCastSound, 1, 0, 255)
	a.deathCharges[player] = &deathChargeSession{
		token:     token,
		expiresAt: a.now() + deathChargeTicks,
	}
	a.ensureTask()
}

// processDeathCharges runs the Death Charge expiries (the
// startDeathCharge Task's execute, ArceuusSpells.ts:
// 390-402): the cooldown varbit goes down; a spent charge
// (until cleared by a kill) stops there; an unused one
// fades with its message and sound. An unregistered player
// or a stale token does nothing (the newer cast's expiry
// owns the varbits).
func (a *arceuus) processDeathCharges(cycle int64) {
	for player, sess := range a.deathCharges {
		if cycle < sess.expiresAt {
			continue
		}
		delete(a.deathCharges, player)
		if player == nil || !player.IsRegistered() || attrCycle(player, deathChargeTokenAttribute) != sess.token {
			continue
		}
		a.sendDeathChargeVarbit(player, deathChargeCooldownVarbit, 0)
		if player.GetAttribute(deathChargeUntilAttribute) == nil {
			continue // spent on a kill
		}
		player.SetAttribute(deathChargeUntilAttribute, nil)
		a.sendDeathChargeVarbit(player, deathChargeActiveVarbit, 0)
		player.SendMessage(deathChargeFadedMessage)
		game.SendSoundEffect(player, deathChargeFadeSound, 1, 0, 255)
	}
}

// onNpcDeath is the Death Charge kill trigger
// (NPCDeathTask.ts:68-71): the NPC's last damager spends
// their charge on the kill. The last damager rides the
// event (captured at death start, NPCDeathTask.ts:42):
// the live Combat.LastDamager reads nil once GetKiller
// clears the damage map at death start.
func (a *arceuus) onNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	player := event.LastDamager
	if player == nil {
		return
	}
	a.useDeathCharge(player, event.NPC)
}

// useDeathCharge is ArceuusSpells.useDeathCharge plus the
// NPCDeathTask restore: a kill spends the charge when the
// creature died within 16 tiles (footprint distance) and
// no player attacked the caster in the last 10 ticks; the
// end graphic, the active varbit down, the restored
// message, and +15 special attack energy (cap 100; a full
// bar still spends it, Wiki). The bar refresh has no Go
// seam (residual (d)). True when the charge was spent.
//
// TicksSinceAttackedByPlayer reads -1 when no player has
// attacked (TS Infinity, combat.go): -1 passes the window,
// as Infinity does.
func (a *arceuus) useDeathCharge(player *game.Player, killed *game.NPC) bool {
	if player == nil || killed == nil || !a.hasDeathCharge(player) {
		return false
	}
	if game.EdgeDistance(&killed.Mobile, &player.Mobile) > deathChargeRange {
		return false
	}
	combat := player.GetCombat()
	if combat == nil {
		return false
	}
	if ticks := combat.TicksSinceAttackedByPlayer(); ticks >= 0 && ticks <= deathChargePvpTicks {
		return false
	}
	player.SetAttribute(deathChargeUntilAttribute, nil)
	a.sendDeathChargeVarbit(player, deathChargeActiveVarbit, 0)
	player.PerformGraphic(deathChargeEndGraphic, 0, 0)
	player.SendMessage(deathChargeRestoredMessage)
	restored := combat.SpecialPercentage() + deathChargeSpecialRestore
	if restored > 100 {
		restored = 100
	}
	combat.SetSpecialPercentage(restored)
	return true
}

// ---- Degrime (ArceuusUtilities.ts) ----

// LevelBoostRequest is the "skills:level-boost" query
// (ArceuusUtilities.ts:18: { player, skill, boost: 0 }):
// content may raise the checked level (a league relic's
// invisible +12); Boost defaults 0. The shape is the
// fletching/cooking/crafting/herblore LevelBoostRequest,
// restated (residual (f)).
type LevelBoostRequest struct {
	Player *game.Player
	Skill  int
	Boost  int
}

// eligibleClean is ArceuusUtilities.eligibleClean: Herblore's
// table answers "herblore:clean" with the clean id, level
// and XP; the herb is eligible when the player's Herblore
// level, raised by "skills:level-boost" (a negative boost
// does not lower it), meets the clean level. The answer
// event rides back for the XP. Clean 0 is the Go table's
// "not a grimy herb" answer (herblore events.go).
func (a *arceuus) eligibleClean(player *game.Player, grimyID int) (*herblore.HerbloreCleanEvent, bool) {
	ev := &herblore.HerbloreCleanEvent{Player: player, GrimyID: grimyID}
	a.emitEvent("herblore:clean", ev)
	if ev.Clean == 0 {
		return nil, false
	}
	boost := &LevelBoostRequest{Player: player, Skill: game.SkillHerblore, Boost: 0}
	a.emitEvent("skills:level-boost", boost)
	raised := boost.Boost
	if raised < 0 {
		raised = 0
	}
	level := 0
	if skills := player.Skills(); skills != nil {
		level = skills.CurrentLevel(game.SkillHerblore)
	}
	if level+raised >= ev.Level {
		return ev, true
	}
	return nil, false
}

// hasGrimyHerbs is ArceuusUtilities.hasGrimyHerbs: any
// inventory item cleans at the player's level.
func (a *arceuus) hasGrimyHerbs(player *game.Player) bool {
	inv := player.Inventory()
	if inv == nil {
		return false
	}
	for _, item := range inv.GetValidItems() {
		if _, ok := a.eligibleClean(player, item.ID()); ok {
			return true
		}
	}
	return false
}

// degrime is ArceuusUtilities.degrime: every eligible grimy
// herb cleans in place (Wiki: it "cleans all grimy herbs"
// the player has the Herblore level for), for half the
// cleaning XP, granted once. Go stores XP in tenths, so
// the grant is sum(XPTenths)/20 truncated (residual (b)).
func (a *arceuus) degrime(player *game.Player) {
	inv := player.Inventory()
	if inv == nil {
		return
	}
	totalTenths := 0
	for slot, item := range inv.Items() {
		if !item.IsValid() {
			continue
		}
		if ev, ok := a.eligibleClean(player, item.ID()); ok {
			inv.SetItem(slot, game.NewItem(ev.Clean, item.Amount()))
			totalTenths += ev.XPTenths
		}
	}
	inv.RefreshItems()
	if totalTenths > 0 {
		if skills := player.Skills(); skills != nil {
			skills.AddExperiences(game.SkillHerblore, totalTenths/20)
		}
	}
}

// ---- Vile Vigour (ArceuusSpells.ts:233-244) ----

// vileVigour is the Vile Vigour effect: Prayer to run
// energy 1:1, only as much as fills it. Go run energy is
// units (100 per percent), so the spend is computed in
// units and the Prayer cost rounds a partial percent up
// (residual (c)). The orb update goes out as TS's
// sendRunEnergy does.
func vileVigour(player *game.Player) {
	if player == nil || player.Skills() == nil {
		return
	}
	prayer := player.Skills().CurrentLevel(game.SkillPrayer)
	missing := game.RunEnergyMaxUnits - player.GetRunEnergyUnits()
	spentUnits := prayer * 100
	if spentUnits > missing {
		spentUnits = missing
	}
	if spentUnits <= 0 {
		return
	}
	cost := (spentUnits + 99) / 100
	player.Skills().DecreaseCurrentLevel(game.SkillPrayer, cost, 0)
	player.AddRunEnergyUnits(spentUnits)
	player.SendRunEnergy(player.GetRunEnergyUnits(), player.IsRunning(), player.GetWeightKg(), 0)
}
