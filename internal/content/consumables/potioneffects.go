package consumables

// The potion effects and timed processors: the named
// specials of Potions.plugin.js (prayer restores, brews,
// antipoison/antifire applications, the stamina/divine/
// overload/menaphite/prayer-regeneration applications)
// and every per-tick processor (processStamina,
// processDivine, processOverload, processMenaphite,
// processPrayerRegeneration, processPrayerEnhance,
// processBoostDecay with Preserve, and the offline
// pause/resume). All timed effects run on wall-clock ms
// with the state's injectable clock; state attributes are
// JSON-shaped maps with tolerant numeric reads, re-set on
// mutation where TS mutates live objects. Line citations
// are to Potions.plugin.js at commit bfd81e3.

import (
	"math"

	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/game"
)

// Durations and intervals (Potions.plugin.js:36-85).
const (
	staminaDurationMs         = 2 * 60 * 1000
	extendedStaminaEnergy     = 40
	extendedStaminaDurationMs = 4 * 60 * 1000
	extendedStaminaRingCharge = 2
	divineDurationMs          = 5 * 60 * 1000
	divineDamage              = 10
	divineShockGraphic        = 560
	overloadDurationMs        = 5 * 60 * 1000
	overloadRefreshMs         = 15 * 1000
	overloadDamageIntervalMs  = 600
	prayerEnhanceIntervalMs   = 6 * 600
	boostDecayMs              = 60 * 1000
	preserveExtensionMs       = 30 * 1000
	preserveWarmupMs          = 15 * 1000
	preserveTurnOffGraceMs    = 13 * 1000
	menaphiteDurationMs       = 5 * 60 * 1000
	menaphiteRestoreMs        = 15 * 1000
	prayerRegenIntervalMs     = 12 * 600
	prayerRegenSteps          = 66
	prayerRegenWarningSteps   = 3
	divineWarningMs           = 30 * 600
	restoreDownTimerScript    = 4518
	kegSwayTicks              = 50
	atmosphericShakeVarbit    = 16110 // option_camera_effect_atmospherics_disabled
)

// Attribute keys (Potions.plugin.js:56-85).
const (
	attrStaminaEnd          = "potions:stamina:end"
	attrStaminaAcc          = "potions:stamina:acc"
	attrDivineState         = "potions:divine:state"
	attrOverloadState       = "potions:overload:state"
	attrMenaphiteState      = "potions:menaphite:state"
	attrPrayerRegenState    = "potions:prayer-regen:state"
	attrPrayerEnhance       = "potions:prayer-enhance"
	attrBoostCycle          = "potions:boost-cycle"
	attrBoostCyclePreserved = "potions:boost-cycle-preserved"
	attrPreserveSince       = "potions:preserve-since"
	attrPreserveWarmAt      = "potions:preserve-warm-at"
	attrPausedAt            = "potions:paused-at"
)

// persistedAttributes is PERSISTED_ATTRIBUTES.
var persistedAttributes = []string{
	attrStaminaEnd, attrStaminaAcc, attrDivineState, attrOverloadState,
	attrMenaphiteState, attrPrayerRegenState, attrPrayerEnhance,
	attrBoostCycle, attrPausedAt,
}

// The prayer-regeneration lines.
const (
	prayerRegenWarning   = "<col=ff3045>Your Prayer Regeneration potion has almost run out!"
	prayerRegenWornOff   = "<col=ff3045>The effects of your Prayer Regeneration potion have worn off."
	divineWarning        = "<col=ff3045>Your divine potion effect is about to expire.</col>"
	divineRangingWarn    = "<col=ff3045>Your divine ranging potion is about to expire.</col>"
	divineWornOff        = "<col=ff3045>The effects of the divine potion have worn off."
	overloadWornOff      = "<col=ef1020>The effects of overload have worn off, and you feel normal again."
	prayerEnhanceWornOff = "<col=ff0000>Your prayer enhance effect has worn off.</col>"
)

// ---- poison immunity ----

// antiVenomLine / antiVenomPlusLine are the anti-venoms'
// spam lines (none for the antipoisons).
func antiVenomLine(wasVenomed bool) string {
	if wasVenomed {
		return "It cures your venom."
	}
	return "It grants you immunity from poison."
}

func antiVenomPlusLine(wasVenomed bool) string {
	return "It grants you immunity from venom."
}

// applyPoisonImmunity applies an antipoison dose
// (applyPoisonImmunity): a venomed drinker without a full
// venom cure only converts venom to poison (no line, no
// immunity); otherwise cure and start the immunity dose,
// never shortening a stronger one.
func (s *state) applyPoisonImmunity(player *game.Player, seconds int, message, fullVenomCure bool, line func(wasVenomed bool) string) {
	wasVenomed := player.IsVenomed()
	if wasVenomed && !fullVenomCure {
		curePoison(player, math.Inf(1))
		return
	}
	curePoisonAndVenom(player)
	clock := player.GetCombat().PoisonClock()
	if clock.SecondsRemaining() < float64(seconds) {
		clock.Start(float64(seconds))
	}
	if message && line != nil {
		spam(player, line(wasVenomed))
	}
}

// poisonImmunity is the plain antipoison effect.
func (s *state) poisonImmunity(seconds int) potionEffect {
	return func(player *game.Player) {
		s.applyPoisonImmunity(player, seconds, true, false, nil)
	}
}

// poisonImmunityQuiet is the mix/Sanfew form (no line).
func (s *state) poisonImmunityQuiet(seconds int) potionEffect {
	return func(player *game.Player) {
		s.applyPoisonImmunity(player, seconds, false, false, nil)
	}
}

// applyAntifire sets dragonfire protection
// (applyAntifire). TS also sends an effect timer, which
// is a no-op stub upstream (PacketSender.ts:1091); no Go
// seam is added.
func applyAntifire(player *game.Player, seconds, tier int, label string) {
	dragonfire.SetProtection(player, tier, seconds, label)
}

// antifire is the antifire effect builder.
func antifire(seconds, tier int, label string) potionEffect {
	return func(player *game.Player) {
		applyAntifire(player, seconds, tier, label)
	}
}

// ---- prayer restores ----

// prayerBonusWorn are the ring of the gods (i) variants
// (PRAYER_BONUS_WORN).
var prayerBonusWorn = []string{
	"RING_OF_THE_GODS_I_", "RING_OF_THE_GODS_I__2", "RING_OF_THE_GODS_I__3",
	"RING_OF_THE_GODS_I__4", "RING_OF_THE_GODS_I__5", "RING_OF_THE_GODS_I__6",
}

// hasPrayerRestoreBonus reports whether a ring of the
// gods (i), a carried holy wrench, or a Prayer cape (or
// max cape) worn or carried boosts prayer restores
// (hasPrayerRestoreBonus).
func (s *state) hasPrayerRestoreBonus(player *game.Player) bool {
	cape := &SkillcapePerkRequest{Player: player, Skill: "PRAYER", Inventory: true}
	s.emit("skillcape:has-perk", cape)
	if cape.Result {
		return true
	}
	if id := itemID("HOLY_WRENCH"); id > 0 && player.Inventory().Contains(id) {
		return true
	}
	for _, key := range prayerBonusWorn {
		if id := itemID(key); id > 0 && player.Equipment().Contains(id) {
			return true
		}
	}
	return false
}

// restorePrayer restores Prayer by floor(flat +
// base*percent), never below the current level's cap
// (restorePrayer). Drinking plays only the drink sound:
// prayer-restoring potions add no prayer recharge sound.
func restorePrayer(player *game.Player, flat int, percent float64) {
	skills := player.Skills()
	max := skills.MaxLevel(game.SkillPrayer)
	restored := int(math.Floor(float64(flat) + float64(max)*percent))
	cap := max
	if current := skills.CurrentLevel(game.SkillPrayer); current > cap {
		cap = current
	}
	skills.IncreaseCurrentLevel(game.SkillPrayer, restored, cap)
}

// applyPrayerRestore is the prayer potion / super
// restore prayer half: 7 + 25% (27% with the bonus);
// super restore 8 + 25% (27%).
func (s *state) applyPrayerRestore(player *game.Player, isSuperRestore bool) {
	flat := 7
	if isSuperRestore {
		flat = 8
	}
	percent := 0.25
	if s.hasPrayerRestoreBonus(player) {
		percent = 0.27
	}
	restorePrayer(player, flat, percent)
}

// applySanfewRestore is Sanfew serum: 4 + 30% to every
// stat, prayer 4 + 30% (32% with the bonus).
func (s *state) applySanfewRestore(player *game.Player) {
	percent := 0.3
	if s.hasPrayerRestoreBonus(player) {
		percent = 0.32
	}
	restorePrayer(player, 4, percent)
	for skill := 0; skill < game.SkillCount; skill++ {
		if skill == game.SkillHitpoints || skill == game.SkillPrayer {
			continue
		}
		restoreSkillToBase(player, skill, 4, 0.3)
	}
}

// applyRestorePotion restores the combat stats
// (applyRestorePotion).
func applyRestorePotion(player *game.Player) {
	for _, skill := range []int{game.SkillAttack, game.SkillDefence, game.SkillStrength, game.SkillRanged, game.SkillMagic} {
		restoreSkillToBase(player, skill, 10, 0.3)
	}
}

// applySuperRestore is the super restore effect.
func (s *state) applySuperRestore(player *game.Player) {
	s.applyPrayerRestore(player, true)
	for skill := 0; skill < game.SkillCount; skill++ {
		if skill == game.SkillHitpoints || skill == game.SkillPrayer {
			continue
		}
		restoreSkillToBase(player, skill, 8, 0.25)
	}
}

// applySaradominBrew is the Saradomin brew effect.
func applySaradominBrew(player *game.Player) {
	hpBoost := int(math.Floor(2 + float64(player.Skills().MaxLevel(game.SkillHitpoints))*0.15))
	boostSkill(player, game.SkillDefence, 2, 0.2)
	heal(player, hpBoost, hpBoost)
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillRanged, game.SkillMagic} {
		lowerSkillByCurrent(player, skill, 2, 0.1, 0)
	}
}

// applyRankFrothyPotion is the vampyrium combat potion
// (the super combat formulas).
func applyRankFrothyPotion(player *game.Player) {
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence} {
		boostSkill(player, skill, 5, 0.15)
	}
}

// applyFoulChunkyPotion is the vampyrium restore.
func (s *state) applyFoulChunkyPotion(player *game.Player) {
	s.applySuperRestore(player)
	s.applyPrayerRegeneration(player)
}

// applyRancidSlimyPotion is the vampyrium brew.
func applyRancidSlimyPotion(player *game.Player) {
	hpBoost := int(math.Floor(2 + float64(player.Skills().MaxLevel(game.SkillHitpoints))*0.15))
	boostSkill(player, game.SkillDefence, 2, 0.2)
	heal(player, hpBoost, hpBoost)
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillMagic, game.SkillRanged} {
		lowerSkillByCurrent(player, skill, 1, 0, 0)
	}
}

// applyJarOfCongealedBlood fully restores Hitpoints,
// Prayer and run energy.
func applyJarOfCongealedBlood(player *game.Player) {
	skills := player.Skills()
	for _, skill := range []int{game.SkillHitpoints, game.SkillPrayer} {
		if max := skills.MaxLevel(skill); skills.CurrentLevel(skill) < max {
			skills.SetCurrentLevels(skill, max)
		}
	}
	restoreRunEnergy(player, 100)
}

// applyZamorakBrew is the Zamorak brew effect; hpDamage
// is the brew's Hitpoints cost (the Zamorak mix passes
// its own).
func applyZamorakBrew(player *game.Player, hpDamage func(hp int) int) {
	boostSkill(player, game.SkillAttack, 2, 0.2)
	boostSkill(player, game.SkillStrength, 2, 0.12)
	lowerSkillByCurrent(player, game.SkillDefence, 2, 0.1, 0)
	damageButKeepAlive(player, hpDamage(player.Skills().CurrentLevel(game.SkillHitpoints)))
	maxPrayer := player.Skills().MaxLevel(game.SkillPrayer)
	prayerBoost := int(math.Floor(float64(maxPrayer) * 0.1))
	player.Skills().IncreaseCurrentLevel(game.SkillPrayer, prayerBoost, maxPrayer)
}

// zamorakBrewDamage is the brew's default Hitpoints cost:
// floor(current Hitpoints x 12/100), never below 1 (the
// keep-alive floor is damageButKeepAlive's).
func zamorakBrewDamage(hp int) int {
	return int(math.Floor(float64(hp) * 0.12))
}

// applyGuthixRest is the Guthix rest effect: heal 5
// (overhealing by 5 at full health), 5 run energy, and a
// 1-hit poison reduction.
func applyGuthixRest(player *game.Player) {
	skills := player.Skills()
	current := skills.CurrentLevel(game.SkillHitpoints)
	base := skills.MaxLevel(game.SkillHitpoints)
	extraCap := 0
	if current >= base {
		extraCap = 5
	}
	if current < base+extraCap {
		heal(player, 5, extraCap)
	}
	restoreRunEnergy(player, 5)
	curePoison(player, 1)
}

// restorePrayerOverheal restores Prayer, over-healing by
// up to overPercent above base (ancient/forgotten brew).
func restorePrayerOverheal(player *game.Player, flat int, percent, overPercent float64) {
	skills := player.Skills()
	max := skills.MaxLevel(game.SkillPrayer)
	cap := max + int(math.Floor(float64(max)*overPercent))
	restored := int(math.Floor(float64(flat) + float64(max)*percent))
	skills.IncreaseCurrentLevel(game.SkillPrayer, restored, cap)
}

// applyAncientBrew is the ancient/forgotten brew effect.
func applyAncientBrew(player *game.Player, magicFlat int, magicPercent float64) {
	boostSkill(player, game.SkillMagic, magicFlat, magicPercent)
	restorePrayerOverheal(player, 2, 0.1, 0.05)
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence} {
		lowerSkillByCurrent(player, skill, 2, 0.1, 0)
	}
}

// ---- menaphite remedy ----

// menaphiteSkills is MENAPHITE_SKILLS.
var menaphiteSkills = []int{game.SkillAttack, game.SkillStrength, game.SkillDefence, game.SkillRanged, game.SkillMagic, game.SkillHitpoints}

// restoreCombatStats restores 6 + 16% of every combat
// stat, never above base (Menaphite remedy).
func restoreCombatStats(player *game.Player) {
	skills := player.Skills()
	for _, skill := range menaphiteSkills {
		max := skills.MaxLevel(skill)
		if skills.CurrentLevel(skill) >= max {
			continue
		}
		skills.IncreaseCurrentLevel(skill, int(math.Floor(float64(max)*0.16))+6, max)
	}
}

// applyMenaphiteRemedy dispels locked divine boosts so
// they decay normally, restores, and starts the remedy's
// 15-second restore cycle.
func (s *state) applyMenaphiteRemedy(player *game.Player) {
	player.SetAttribute(attrDivineState, nil)
	restoreCombatStats(player)
	now := s.now()
	player.SetAttribute(attrMenaphiteState, map[string]any{
		"endsAt":        now + menaphiteDurationMs,
		"nextRestoreAt": now + menaphiteRestoreMs,
	})
}

// processMenaphite runs the remedy's restore cycle.
func (s *state) processMenaphite(player *game.Player) {
	state := attrMap(player, attrMenaphiteState)
	if state == nil {
		return
	}
	now := s.now()
	endsAt, _ := attrInt(state["endsAt"])
	if now >= endsAt {
		player.SetAttribute(attrMenaphiteState, nil)
		return
	}
	nextRestoreAt, _ := attrInt(state["nextRestoreAt"])
	if now >= nextRestoreAt {
		restoreCombatStats(player)
		state["nextRestoreAt"] = now + menaphiteRestoreMs
		player.SetAttribute(attrMenaphiteState, state)
	}
}

// ---- prayer regeneration ----

// sendPrayerRegenerationTimer sends the client's
// prayer_regeneration_potion_timer varbit (the steps
// left).
func (s *state) sendPrayerRegenerationTimer(player *game.Player, steps int) {
	if s.tables != nil && s.tables.prayerRegenVarbit >= 0 {
		game.SendVarbit(player, s.tables.prayerRegenVarbit, steps)
	}
}

// applyPrayerRegeneration starts the 66-step regeneration
// (a drink while it runs starts it again at 66).
func (s *state) applyPrayerRegeneration(player *game.Player) {
	now := s.now()
	player.SetAttribute(attrPrayerRegenState, map[string]any{
		"left":          prayerRegenSteps,
		"endsAt":        now + prayerRegenSteps*prayerRegenIntervalMs,
		"nextRestoreAt": now + prayerRegenIntervalMs,
	})
	s.sendPrayerRegenerationTimer(player, prayerRegenSteps)
}

// endPrayerRegeneration ends the regeneration: timer 0,
// then the worn-off line (expiry and death alike).
func (s *state) endPrayerRegeneration(player *game.Player) {
	if attrMap(player, attrPrayerRegenState) == nil {
		return
	}
	player.SetAttribute(attrPrayerRegenState, nil)
	s.sendPrayerRegenerationTimer(player, 0)
	player.SendMessage(prayerRegenWornOff)
}

// resumePrayerRegenerationTimer resends the steps on
// login (the client's timer starts at 0).
func (s *state) resumePrayerRegenerationTimer(player *game.Player) {
	state := attrMap(player, attrPrayerRegenState)
	if state == nil {
		return
	}
	if left, ok := attrInt(state["left"]); ok && left > 0 {
		s.sendPrayerRegenerationTimer(player, int(left))
	}
}

// clearPrayerRegenerationEvent clears the regeneration
// on death (the worn-off line follows "Oh dear, you are
// dead!").
func (s *state) clearPrayerRegenerationEvent(payload any) {
	if player := diedPlayer(payload); player != nil {
		s.endPrayerRegeneration(player)
	}
}

// diedPlayer extracts the player from a player:died
// payload (pointer or value).
func diedPlayer(payload any) *game.Player {
	switch event := payload.(type) {
	case *game.PlayerDiedEvent:
		if event != nil {
			return event.Player
		}
	case game.PlayerDiedEvent:
		return event.Player
	}
	return nil
}

// processPrayerRegeneration steps the regeneration: one
// Prayer point every 12 ticks, the warning at 3 steps
// left.
func (s *state) processPrayerRegeneration(player *game.Player) {
	state := attrMap(player, attrPrayerRegenState)
	if state == nil {
		return
	}
	now := s.now()
	// A state saved before the step count existed has only
	// its end time: the steps that still allows.
	steps, hasLeft := attrInt(state["left"])
	if !hasLeft {
		endsAt, _ := attrInt(state["endsAt"])
		steps = int64(math.Ceil(float64(endsAt-now) / prayerRegenIntervalMs))
	}
	if steps <= 0 {
		s.endPrayerRegeneration(player)
		return
	}
	nextRestoreAt, _ := attrInt(state["nextRestoreAt"])
	if now < nextRestoreAt {
		return
	}
	skills := player.Skills()
	skills.IncreaseCurrentLevel(game.SkillPrayer, 1, skills.MaxLevel(game.SkillPrayer))
	left := steps - 1
	if left <= 0 {
		s.endPrayerRegeneration(player)
		return
	}
	s.sendPrayerRegenerationTimer(player, int(left))
	if left == prayerRegenWarningSteps {
		player.SendMessage(prayerRegenWarning)
	}
	state["left"] = left
	state["nextRestoreAt"] = now + prayerRegenIntervalMs
	player.SetAttribute(attrPrayerRegenState, state)
}

// ---- boost decay + Preserve ----

// timedEffectSkillIndexes returns the skills pinned by an
// active overload/divine state, plus whatever
// "stats:boost-held" answers add.
func (s *state) timedEffectSkillIndexes(player *game.Player) map[int]bool {
	pinned := map[int]bool{}
	if attrMap(player, attrOverloadState) != nil {
		for _, skill := range overloadSkills {
			pinned[skill] = true
		}
	}
	if divine := attrMap(player, attrDivineState); divine != nil {
		for _, entry := range divineTargets(divine) {
			pinned[entry.skillIndex] = true
		}
	}
	s.emit("stats:boost-held", &BoostHeldRequest{Player: player, Held: pinned})
	return pinned
}

// boostDecayAllowed asks "stats:boost-decay": an area can
// hold temporary boosts indefinitely (Rogues' Den).
func (s *state) boostDecayAllowed(player *game.Player) bool {
	request := &BoostDecayRequest{Player: player, Allowed: true}
	s.emit("stats:boost-decay", request)
	return request.Allowed
}

// processBoostDecay runs the shared 60-second cycle that
// decays every temporary skill boost by one toward the
// resting level; Preserve stretches the cycle to 90
// seconds. Prayer is not covered, and Hitpoints above
// base drop on the core's Hitpoints timer.
func (s *state) processBoostDecay(player *game.Player) {
	s.notePreserveWarm(player, s.now())
	if !s.boostDecayAllowed(player) {
		return
	}
	now := s.now()
	nextDecayAt, _ := attrInt(player.GetAttribute(attrBoostCycle))
	if nextDecayAt <= 0 {
		player.SetAttribute(attrBoostCycle, now+boostDecayMs)
		return
	}
	if now < nextDecayAt {
		return
	}
	if s.preserveStretchesCycle(player, now) {
		player.SetAttribute(attrBoostCycle, nextDecayAt+preserveExtensionMs)
		player.SetAttribute(attrBoostCyclePreserved, true)
		return
	}
	player.SetAttribute(attrBoostCyclePreserved, false)
	elapsed := now - nextDecayAt
	player.SetAttribute(attrBoostCycle, nextDecayAt+boostDecayMs*(elapsed/boostDecayMs+1))

	pinned := s.timedEffectSkillIndexes(player)
	skills := player.Skills()
	for skill := 0; skill < game.SkillCount; skill++ {
		if skill == game.SkillHitpoints || skill == game.SkillPrayer || pinned[skill] {
			continue
		}
		current := skills.CurrentLevel(skill)
		// A permanent boost (the resting level) is where a
		// boost stops decaying.
		if resting := skills.RestingLevel(skill); current > resting {
			skills.SetCurrentLevels(skill, current-1)
		}
	}
}

// hasDecayingBoost reports whether a stat sits above its
// resting level on the boost cycle.
func (s *state) hasDecayingBoost(player *game.Player) bool {
	pinned := s.timedEffectSkillIndexes(player)
	skills := player.Skills()
	for skill := 0; skill < game.SkillCount; skill++ {
		if skill == game.SkillHitpoints || skill == game.SkillPrayer || pinned[skill] {
			continue
		}
		if skills.CurrentLevel(skill) > skills.RestingLevel(skill) {
			return true
		}
	}
	return false
}

// preserveWarm reports whether Preserve is on and has
// been for 15 seconds.
func preserveWarm(player *game.Player, now int64) bool {
	if !game.PrayerActive(&player.Mobile, game.PrayerPreserve) {
		return false
	}
	since, _ := attrInt(player.GetAttribute(attrPreserveSince))
	return now-since >= preserveWarmupMs
}

// notePreserveWarm records the last time Preserve was on
// and past its warm-up.
func (s *state) notePreserveWarm(player *game.Player, now int64) {
	if preserveWarm(player, now) {
		player.SetAttribute(attrPreserveWarmAt, now)
	}
}

// preserveStretchesCycle reports whether Preserve
// stretches this cycle: on and warm at the cycle's end,
// or turned off (after warm-up) under 13 seconds before.
func (s *state) preserveStretchesCycle(player *game.Player, now int64) bool {
	if preserved, _ := player.GetAttribute(attrBoostCyclePreserved).(bool); preserved {
		return false
	}
	if preserveWarm(player, now) {
		return true
	}
	warmAt, _ := attrInt(player.GetAttribute(attrPreserveWarmAt))
	return warmAt > 0 && now-warmAt < preserveTurnOffGraceMs
}

// notePreserveActivated records when Preserve was
// switched on (prayer:activated).
func (s *state) notePreserveActivated(payload any) {
	var event *game.PrayerActivatedEvent
	switch typed := payload.(type) {
	case *game.PrayerActivatedEvent:
		event = typed
	case game.PrayerActivatedEvent:
		event = &typed
	}
	if event != nil && event.Player != nil && event.PrayerID == game.PrayerPreserve {
		event.Player.SetAttribute(attrPreserveSince, s.now())
	}
}

// sendBoostDrainTimer sends the modified-stats overlay's
// "Boosts draining" timer (script 4518) alongside the
// restore timer: the ticks left in the boost cycle, over
// a 150-tick period while Preserve is on. With nothing
// boosted it shows a full period.
func (s *state) sendBoostDrainTimer(payload any) {
	var player *game.Player
	switch event := payload.(type) {
	case *game.RestoreTimerSentEvent:
		if event != nil {
			player = event.Player
		}
	case game.RestoreTimerSentEvent:
		player = event.Player
	}
	if player == nil || player.IsPlayerBot() {
		return
	}
	const boostDecayTicks = boostDecayMs / 600
	const preserveDecayTicks = (boostDecayMs + preserveExtensionMs) / 600
	preserve := game.PrayerActive(&player.Mobile, game.PrayerPreserve)
	stretched, _ := player.GetAttribute(attrBoostCyclePreserved).(bool)
	now := s.now()
	nextDecayAt, _ := attrInt(player.GetAttribute(attrBoostCycle))
	warmAt, _ := attrInt(player.GetAttribute(attrPreserveWarmAt))
	// Preserve, turned off under 13 seconds before this
	// cycle ends, still stretches it.
	graceStretch := !preserve && !stretched && warmAt > 0 && nextDecayAt > now && nextDecayAt-warmAt < preserveTurnOffGraceMs
	period := int64(boostDecayTicks)
	if preserve || stretched || graceStretch {
		period = preserveDecayTicks
	}
	remaining := period
	if s.boostDecayAllowed(player) && s.hasDecayingBoost(player) && nextDecayAt > 0 {
		decayAt := nextDecayAt
		cycleStretched := stretched
		// A cycle ending this tick, before the decay has
		// run: Preserve stretches it, or the next one
		// starts.
		if decayAt <= now {
			if s.preserveStretchesCycle(player, now) {
				decayAt += preserveExtensionMs
				cycleStretched = true
			} else {
				decayAt += boostDecayMs * ((now-decayAt)/boostDecayMs + 1)
				cycleStretched = false
			}
		}
		// A cycle Preserve is going to stretch ends 30
		// seconds later.
		since, _ := attrInt(player.GetAttribute(attrPreserveSince))
		if !cycleStretched && (graceStretch || (preserve && decayAt-since >= preserveWarmupMs)) {
			decayAt += preserveExtensionMs
		}
		remaining = int64(math.Ceil(float64(decayAt-now) / 600))
		if remaining < 1 {
			remaining = 1
		}
		if remaining > period {
			remaining = period
		}
	}
	sendClientScript(player, restoreDownTimerScript, int(period), int(remaining))
}

// ---- stamina ----

// startStamina applies a stamina effect from something
// other than a stamina potion (the Egniol potion): four
// minutes, no energy of its own here, never doubled by a
// ring of endurance.
func (s *state) startStamina(player *game.Player) {
	s.applyStaminaRequest(&ApplyStaminaRequest{Player: player, Energy: 0, NoRingDouble: true})
}

// applyStamina is the stamina potion effect.
func (s *state) applyStamina(player *game.Player) {
	s.applyStaminaRequest(&ApplyStaminaRequest{Player: player, Energy: 20})
}

// applyExtendedStamina is the extended stamina effect.
func (s *state) applyExtendedStamina(player *game.Player) {
	s.applyStaminaRequest(&ApplyStaminaRequest{
		Player: player, Energy: extendedStaminaEnergy,
		DurationMs: extendedStaminaDurationMs, Charges: extendedStaminaRingCharge,
	})
}

// applyStaminaEvent answers "potions:apply-stamina"
// (the food stamina emit carries {player, energy: 20}).
func (s *state) applyStaminaEvent(payload any) {
	if request, ok := payload.(*ApplyStaminaRequest); ok && request != nil && request.Player != nil {
		s.applyStaminaRequest(request)
	}
}

// applyStaminaRequest applies a stamina effect: the ring
// of endurance doubles the duration by mutating the
// stamina-effect payload and spends charges, unless the
// source says it doesn't.
func (s *state) applyStaminaRequest(request *ApplyStaminaRequest) {
	player := request.Player
	if player == nil {
		return
	}
	durationMs := request.DurationMs
	if durationMs == 0 {
		durationMs = staminaDurationMs
	}
	charges := request.Charges
	if charges == 0 {
		charges = 1
	}
	ring := &PotionsStaminaEffectRequest{
		Player: player, Energy: request.Energy, DurationMs: durationMs,
		Charges: charges, RingDoubles: !request.NoRingDouble,
	}
	s.emit("potions:stamina-effect", ring)
	restoreRunEnergy(player, ring.Energy)
	player.SetAttribute(attrStaminaEnd, s.now()+ring.DurationMs)
	player.SetAttribute(attrStaminaAcc, 0)
	// Send the effect's remaining time now, so the
	// orb/plugin know before the next running tick.
	player.SendRunEnergy(player.GetRunEnergyUnits(), player.IsRunning(), player.GetWeightKg(), player.StaminaTicks())
}

// processStamina expires the stamina effect, clearing
// the client's stamina marker even standing still.
func (s *state) processStamina(player *game.Player) {
	endsAt, ok := attrInt(player.GetAttribute(attrStaminaEnd))
	if !ok {
		return
	}
	if s.now() >= endsAt {
		player.SetAttribute(attrStaminaEnd, nil)
		player.SetAttribute(attrStaminaAcc, 0)
		player.SendRunEnergy(player.GetRunEnergyUnits(), player.IsRunning(), player.GetWeightKg(), player.StaminaTicks())
	}
}

// staminaDrainModifier cuts run-energy drain to 30%
// while stamina is active (floor(amount*0.3)).
func (s *state) staminaDrainModifier(player *game.Player, amount float64) float64 {
	if player == nil {
		return amount
	}
	endsAt, ok := attrInt(player.GetAttribute(attrStaminaEnd))
	if ok && s.now() < endsAt {
		return math.Floor(amount * 0.3)
	}
	return amount
}

// staminaStatus reports the stamina ticks left for the
// run-energy packet.
func (s *state) staminaStatus(player *game.Player, status *game.RunEnergyStatus) {
	if player == nil || status == nil {
		return
	}
	endsAt, ok := attrInt(player.GetAttribute(attrStaminaEnd))
	if !ok {
		return
	}
	if remainingMs := endsAt - s.now(); remainingMs > 0 {
		ticks := int(math.Ceil(float64(remainingMs) / 600))
		if ticks < 1 {
			ticks = 1
		}
		status.StaminaTicks = ticks
		status.StaminaMultiplier = 1
	}
}

// ---- divine ----

// divineTarget is one pinned skill of a divine state.
type divineTarget struct {
	skillIndex int
	target     int
	endsAt     int64
	warned     bool
	base       int
	hasBase    bool
}

// divineTargets reads a divine state's targets tolerantly.
func divineTargets(state map[string]any) []divineTarget {
	raw, ok := state["targets"].([]any)
	if !ok {
		return nil
	}
	var out []divineTarget
	for _, item := range raw {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		skillIndex, ok := attrInt(entry["skillIndex"])
		if !ok {
			continue
		}
		target := divineTarget{skillIndex: int(skillIndex)}
		if value, ok := attrInt(entry["target"]); ok {
			target.target = int(value)
		}
		if value, ok := attrInt(entry["endsAt"]); ok {
			target.endsAt = value
		}
		if value, ok := entry["warned"].(bool); ok {
			target.warned = value
		}
		if value, ok := attrInt(entry["base"]); ok {
			target.base = int(value)
			target.hasBase = true
		}
		out = append(out, target)
	}
	return out
}

// writeDivineState stores the divine state (nil clears
// it): each skill ends at its own potion's time; the
// state's endsAt is the latest.
func writeDivineState(player *game.Player, targets []divineTarget) {
	if len(targets) == 0 {
		player.SetAttribute(attrDivineState, nil)
		return
	}
	var latest int64
	raw := make([]any, len(targets))
	for i, target := range targets {
		entry := map[string]any{
			"skillIndex": target.skillIndex,
			"target":     target.target,
			"endsAt":     target.endsAt,
		}
		if target.warned {
			entry["warned"] = true
		}
		if target.hasBase {
			entry["base"] = target.base
		}
		raw[i] = entry
		if target.endsAt > latest {
			latest = target.endsAt
		}
	}
	player.SetAttribute(attrDivineState, map[string]any{"endsAt": latest, "targets": raw})
}

// applyDivine locks the boosted skills for five minutes:
// the base effect runs, then each skill is pinned at its
// resulting level with its own end (a second divine adds
// its skills rather than dropping the first one's).
func (s *state) applyDivine(player *game.Player, baseEffect potionEffect, affectedSkills []int) {
	baseEffect(player)
	now := s.now()
	endsAt := now + divineDurationMs
	skills := player.Skills()
	var fresh []divineTarget
	for _, skill := range affectedSkills {
		target := divineTarget{
			skillIndex: skill,
			target:     skills.CurrentLevel(skill),
			endsAt:     endsAt,
		}
		if skill == game.SkillAttack {
			target.base = skills.CurrentLevel(game.SkillAttack)
			target.hasBase = true
		}
		fresh = append(fresh, target)
	}
	var kept []divineTarget
	if previous := attrMap(player, attrDivineState); previous != nil {
		previousEndsAt, _ := attrInt(previous["endsAt"])
		for _, entry := range divineTargets(previous) {
			replaced := false
			for _, next := range fresh {
				if next.skillIndex == entry.skillIndex {
					replaced = true
					break
				}
			}
			if replaced {
				continue
			}
			if entry.endsAt == 0 {
				entry.endsAt = previousEndsAt
			}
			if entry.endsAt > now {
				kept = append(kept, entry)
			}
		}
	}
	writeDivineState(player, append(kept, fresh...))
}

// divineShock is the shock every divine potion gives on
// the drink: the graphic, and 10 damage as a real hit
// that the drinker hears in their own hit voice.
func (s *state) divineShock(player *game.Player) {
	player.PerformGraphic(divineShockGraphic, 0, 0)
	cycle := s.cycle()
	pending := s.pendingShocks[player]
	damage := divineDamage
	if pending.cycle == cycle {
		damage += pending.damage
	}
	s.pendingShocks[player] = shockState{cycle: cycle, damage: damage}
	hit := game.NewHitDamage(divineDamage, game.HitMaskRed).OnApplied(func(taken int) {
		delete(s.pendingShocks, player)
		if taken > 0 {
			s.playOwnHurtSound(player)
		}
	})
	player.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{hit})
}

// pendingShockDamage is the divine shock damage queued
// this tick and not landed yet.
func (s *state) pendingShockDamage(player *game.Player) int {
	if pending, ok := s.pendingShocks[player]; ok && pending.cycle == s.cycle() {
		return pending.damage
	}
	return 0
}

// playOwnHurtSound plays the drinker's own hurt voice
// (PlayerHitSounds.playOwnHurtSound): only they hear it,
// in the voice their Hit sounds setting chooses (Type A
// body0 voices 518-521, Type B 509-510, delay 20). Go
// combat plays hurt sounds for combat hits through its
// own resolved-hit path; a self-inflicted pending-damage
// hit has no attacker, so the shock sends its own here.
func (s *state) playOwnHurtSound(player *game.Player) {
	if player == nil || !player.IsRegistered() || player.IsPlayerBot() {
		return
	}
	ids := []int{518, 519, 520, 521}
	if hitSoundsType(player) == 1 {
		ids = []int{509, 510}
	}
	id := ids[int(s.rand()*float64(len(ids)))]
	if id < 0 {
		id = ids[0]
	}
	if sender, ok := player.Session.(interface {
		SendSoundEffect(soundID, loopType, delay, volume int)
	}); ok {
		sender.SendSoundEffect(id, 1, 20, 1)
	}
}

// hitSoundsType is the player's hit-sounds type: their
// choice (attribute "hit-sounds:type"), else their body
// type's (male Type A, female Type B).
func hitSoundsType(player *game.Player) int {
	if chosen, ok := attrInt(player.GetAttribute("hit-sounds:type")); ok && (chosen == 0 || chosen == 1) {
		return int(chosen)
	}
	if appearance := player.Appearance(); appearance != nil && !appearance.IsMale() {
		return 1
	}
	return 0
}

// noteDivineDrain remembers drains as they happen, before
// the player's next restoration phase
// (skills:current-level-changed).
func (s *state) noteDivineDrain(payload any) {
	var event *game.SkillsCurrentLevelChangedPayload
	switch typed := payload.(type) {
	case *game.SkillsCurrentLevelChangedPayload:
		event = typed
	case game.SkillsCurrentLevelChangedPayload:
		event = &typed
	}
	if event == nil || event.Player == nil || event.Current >= event.Previous {
		return
	}
	player := event.Player
	state := attrMap(player, attrDivineState)
	if state == nil {
		return
	}
	endsAt, _ := attrInt(state["endsAt"])
	if endsAt <= s.now() {
		return
	}
	targets := divineTargets(state)
	changed := false
	for i := range targets {
		if targets[i].skillIndex == event.Skill && event.Current < targets[i].target {
			targets[i].target = event.Current
			changed = true
		}
	}
	if changed {
		writeDivineState(player, targets)
	}
}

// clearDivineOnDeathEvent clears the divine effect on
// death, with no line.
func (s *state) clearDivineOnDeathEvent(payload any) {
	if player := diedPlayer(payload); player != nil {
		if attrMap(player, attrDivineState) != nil {
			player.SetAttribute(attrDivineState, nil)
		}
	}
}

// processDivine pins the divine skills: expired skills
// reset to base with the worn-off line, skills 30 ticks
// from ending warn once, and the pinned target follows
// drains, restoration and later boosts.
func (s *state) processDivine(player *game.Player) {
	state := attrMap(player, attrDivineState)
	if state == nil {
		return
	}
	targets := divineTargets(state)
	if len(targets) == 0 {
		return
	}
	now := s.now()
	stateEndsAt, _ := attrInt(state["endsAt"])
	endOf := func(target divineTarget) int64 {
		if target.endsAt != 0 {
			return target.endsAt
		}
		return stateEndsAt
	}
	skills := player.Skills()
	var remaining []divineTarget
	expired := false
	for _, target := range targets {
		if now >= endOf(target) {
			expired = true
			if target.skillIndex >= 0 && target.skillIndex < game.SkillCount {
				skills.SetCurrentLevels(target.skillIndex, skills.MaxLevel(target.skillIndex))
			}
			continue
		}
		remaining = append(remaining, target)
	}
	if expired {
		writeDivineState(player, remaining)
		player.SendMessage(divineWornOff)
		if len(remaining) == 0 {
			return
		}
		targets = remaining
	}
	var warned []int
	for i := range targets {
		if !targets[i].warned && now >= endOf(targets[i])-divineWarningMs {
			targets[i].warned = true
			warned = append(warned, targets[i].skillIndex)
		}
	}
	if len(warned) > 0 {
		rangingOnly := true
		for _, skill := range warned {
			if skill != game.SkillRanged {
				rangingOnly = false
			}
		}
		if rangingOnly {
			player.SendMessage(divineRangingWarn)
		} else {
			player.SendMessage(divineWarning)
		}
	}
	for i := range targets {
		if targets[i].skillIndex < 0 || targets[i].skillIndex >= game.SkillCount {
			continue
		}
		// Drains, restoration and later boosts change the
		// level being maintained.
		targets[i].target = skills.CurrentLevel(targets[i].skillIndex)
	}
	writeDivineState(player, targets)
}

// ---- overload ----

// overloadSkills is OVERLOAD_SKILLS.
var overloadSkills = []int{game.SkillAttack, game.SkillStrength, game.SkillDefence, game.SkillRanged, game.SkillMagic}

// applyOverloadBoost boosts the overload skills.
func applyOverloadBoost(player *game.Player, flat int, percent float64) {
	for _, skill := range overloadSkills {
		boostSkill(player, skill, flat, percent)
	}
}

// applyOverload starts an overload: the boost, five
// 10-damage hits a tick apart, a refresh every 15
// seconds, five minutes. area (the raid's potions) ends
// it silently once the player is no longer there; tier
// is a raid overload's buff-bar strength.
func (s *state) applyOverload(player *game.Player, flat int, percent float64, area string, tier int) {
	now := s.now()
	applyOverloadBoost(player, flat, percent)
	state := map[string]any{
		"endsAt":              now + overloadDurationMs,
		"nextBoostAt":         now + overloadRefreshMs,
		"nextDamageAt":        now + overloadDamageIntervalMs,
		"damageHitsRemaining": 5,
		"flat":                flat,
		"percent":             percent,
	}
	if area != "" {
		state["area"] = area
	}
	if tier != 0 {
		state["tier"] = tier
	}
	player.SetAttribute(attrOverloadState, state)
}

// leftItsArea reports whether a timed effect's area no
// longer holds the player.
func (s *state) leftItsArea(player *game.Player, state map[string]any) bool {
	area, ok := state["area"].(string)
	return ok && area != "" && !s.inArea(player, area)
}

// processOverload runs the overload: expiry resets the
// skills to base, heals 50 and sends the worn-off line;
// the damage hits and boost refresh run on their clocks.
func (s *state) processOverload(player *game.Player) {
	state := attrMap(player, attrOverloadState)
	if state == nil {
		return
	}
	if s.leftItsArea(player, state) {
		player.SetAttribute(attrOverloadState, nil)
		return
	}
	now := s.now()
	endsAt, _ := attrInt(state["endsAt"])
	if now >= endsAt {
		player.SetAttribute(attrOverloadState, nil)
		skills := player.Skills()
		for _, skill := range overloadSkills {
			skills.SetCurrentLevels(skill, skills.MaxLevel(skill))
		}
		heal(player, 50, 0)
		player.SendMessage(overloadWornOff)
		return
	}
	hitsRemaining, _ := attrInt(state["damageHitsRemaining"])
	nextDamageAt, _ := attrInt(state["nextDamageAt"])
	if hitsRemaining > 0 && now >= nextDamageAt {
		player.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(10, game.HitMaskRed)})
		state["damageHitsRemaining"] = hitsRemaining - 1
		state["nextDamageAt"] = now + overloadDamageIntervalMs
	}
	nextBoostAt, _ := attrInt(state["nextBoostAt"])
	if now >= nextBoostAt {
		flat, _ := attrInt(state["flat"])
		percent, _ := attrFloat(state["percent"])
		applyOverloadBoost(player, int(flat), percent)
		state["nextBoostAt"] = now + overloadRefreshMs
	}
	player.SetAttribute(attrOverloadState, state)
}

// ---- prayer enhance ----

// processPrayerEnhance runs the raid prayer enhance: a
// Prayer point every 6 ticks until it ends (the worn-off
// line) or the player leaves the raid (silent).
func (s *state) processPrayerEnhance(player *game.Player) {
	state := attrMap(player, attrPrayerEnhance)
	if state == nil {
		return
	}
	if s.leftItsArea(player, state) {
		player.SetAttribute(attrPrayerEnhance, nil)
		return
	}
	now := s.now()
	endsAt, _ := attrInt(state["endsAt"])
	if now >= endsAt {
		player.SetAttribute(attrPrayerEnhance, nil)
		player.SendMessage(prayerEnhanceWornOff)
		return
	}
	nextAt, _ := attrInt(state["nextAt"])
	if now < nextAt {
		return
	}
	state["nextAt"] = now + prayerEnhanceIntervalMs
	player.SetAttribute(attrPrayerEnhance, state)
	skills := player.Skills()
	if max := skills.MaxLevel(game.SkillPrayer); skills.CurrentLevel(game.SkillPrayer) < max {
		skills.IncreaseCurrentLevel(game.SkillPrayer, 1, max)
	}
}

// ---- keg sway ----

// drinkKegOfBeer is the keg of beer effect: heal 15,
// Strength +(2 + 10%), Attack -(5 + 50% of current), a
// second drink sound, and a camera sway the atmospheric
// master varbit (16110) gates inline (the CameraShake
// entry plugin is out of scope), reset 50 ticks later.
func (s *state) drinkKegOfBeer(player *game.Player) {
	heal(player, 15, 0)
	boostSkill(player, game.SkillStrength, 2, 0.1)
	lowerSkillByCurrent(player, game.SkillAttack, 5, 0.5, 0)
	game.SendSound(player, game.SoundDrink)
	if getVarbit(player, atmosphericShakeVarbit) != 1 {
		sendCameraShake(player, 3, 0, 20, 2)
	}
	tasks := s.taskManager()
	if tasks == nil {
		return
	}
	key := s.kegSwayKeys[player]
	if key == nil {
		key = &kegSwayKey{player: player}
		s.kegSwayKeys[player] = key
	}
	// Another keg first starts the sway again, replacing
	// the earlier reset. The reset task has its own key
	// per player: other systems cancel a player's tasks
	// and would otherwise drop the reset.
	tasks.CancelTasks(key)
	task := game.NewTask(kegSwayTicks, func(cycle int64) bool {
		delete(s.kegSwayKeys, player)
		sendCameraReset(player)
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

// cancelKegSway drops a pending keg reset on logout;
// the client starts the next session with its camera
// reset.
func (s *state) cancelKegSway(player *game.Player) {
	key, ok := s.kegSwayKeys[player]
	if !ok {
		return
	}
	if tasks := s.taskManager(); tasks != nil {
		tasks.CancelTasks(key)
	}
	delete(s.kegSwayKeys, player)
}

// ---- offline pause/resume ----

// pauseTimedEffects records the logout time: timed
// effects pause while offline.
func (s *state) pauseTimedEffects(player *game.Player) {
	player.SetAttribute(attrPausedAt, s.now())
}

// resumeTimedEffects shifts every running effect by the
// time spent offline, so a relog resumes it.
func (s *state) resumeTimedEffects(player *game.Player) {
	pausedAt, _ := attrInt(player.GetAttribute(attrPausedAt))
	player.SetAttribute(attrPausedAt, nil)
	if pausedAt <= 0 {
		return
	}
	offline := s.now() - pausedAt
	if offline < 0 {
		offline = 0
	}
	if staminaEnd, ok := attrInt(player.GetAttribute(attrStaminaEnd)); ok && staminaEnd > 0 {
		player.SetAttribute(attrStaminaEnd, staminaEnd+offline)
	}
	if boostCycle, ok := attrInt(player.GetAttribute(attrBoostCycle)); ok && boostCycle > 0 {
		player.SetAttribute(attrBoostCycle, boostCycle+offline)
	}
	for _, key := range []string{attrDivineState, attrOverloadState, attrMenaphiteState, attrPrayerRegenState, attrPrayerEnhance} {
		state := attrMap(player, key)
		if state == nil {
			continue
		}
		for _, field := range []string{"endsAt", "nextBoostAt", "nextDamageAt", "nextRestoreAt", "nextAt"} {
			if value, ok := attrInt(state[field]); ok {
				state[field] = value + offline
			}
		}
		// A divine state's skills each carry their own end.
		if targets, ok := state["targets"].([]any); ok {
			for _, item := range targets {
				if entry, ok := item.(map[string]any); ok {
					if value, ok := attrInt(entry["endsAt"]); ok {
						entry["endsAt"] = value + offline
					}
				}
			}
		}
		player.SetAttribute(key, state)
	}
}
