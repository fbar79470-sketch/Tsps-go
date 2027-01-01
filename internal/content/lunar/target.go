// Lunar targeted casts (LunarSpells.ts handlePlayerTarget,
// handleNpcTarget, handleItemTarget + the cast* implementations,
// LunarSpells.ts:574-700, 702-855).
package lunar

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// ---- player targets (LunarSpells.ts:574-660) ----

// handleSpellOnPlayer is the "magic:spell-on-player" custom
// event handler (NetworkBuilder.ts:786-806): the event fires
// before the Lunar routing and the cast, and a handled event
// claims the click. The payload is the listener-facing
// *listeners.SpellOnPlayerEvent; the lunar package asserts to
// it (the listeners package imports only game and protocol,
// so there is no import cycle).
//
// The gates that return false in TS leave the event
// unhandled, so the click falls through to the combat-spell
// resolution, which refuses silently (no Lunar targeted spell
// is a CombatSpell). The gates that refuse with a message, and
// every cast after the interrupt, claim the click.
func (l *lunar) handleSpellOnPlayer(payload any) {
	event, ok := payload.(*listeners.SpellOnPlayerEvent)
	if !ok || event == nil || event.Player == nil || event.Target == nil {
		return
	}
	key := strings.ToLower(strings.TrimSpace(event.SpellName))
	switch key {
	case "energy transfer", "heal other", "vengeance other", "stat spy":
	default:
		return
	}
	if l.refuseBeforeDreamMentor(event.Player, key) {
		event.Handled = true
		return
	}
	player, target := event.Player, event.Target
	// Stat Spy only reads the target's stats: the duel rule is
	// for the spells that aid one.
	aid := key != "stat spy"
	if target == player || !acceptsAid(target) || (aid && (inDuel(player) || inDuel(target))) ||
		!sameInstance(player, target) ||
		!player.Location().IsWithinDistance(target.Location(), 10) {
		return
	}
	// Wiki (Energy Transfer): it can't be cast in single-way
	// combat PvP areas, nor from multi onto a player standing
	// in single-way Wilderness.
	if key == "energy transfer" && (l.inSingleWayPvp(player) || l.inSingleWayPvp(target)) {
		return
	}
	// Wiki (Vengeance Other): "unable to cast" it "in a
	// single-combat area inside the Wilderness".
	if key == "vengeance other" && l.inSingleWayPvp(player) &&
		l.wildernessLevelAt(player.Location().X, player.Location().Y) > 0 {
		return
	}
	// A new cast ends the caster's repeating spell or Dream,
	// as any other action does (LunarSpells.interrupt).
	l.stopSession(player)
	event.Handled = true
	switch key {
	case "vengeance other":
		l.castVengeanceOther(player, target)
	case "energy transfer":
		l.castEnergyTransfer(player, target)
	case "heal other":
		l.castHealOther(player, target)
	case "stat spy":
		l.castStatSpy(player, target)
	}
}

// wildernessLevelAt is Wilderness.LevelAt, or 0 with no
// Wilderness installed (the resolveWilderness shape).
func (l *lunar) wildernessLevelAt(x, y int) int {
	if wilderness := l.resolveWilderness(); wilderness != nil {
		return wilderness.LevelAt(x, y)
	}
	return 0
}

// castVengeanceOther is LunarSpells.castVengeanceOther: the
// cooldown is the caster's, shared with Vengeance; the
// target's own doesn't matter (Wiki: Vengeance_Other). The
// target gains the Vengeance effect, the caster's graphic is
// the pushing-magic animation (4411), the target shows the
// Vengeance graphic (725, HIGH), and the caster pays 108
// Magic XP. The target must have Accept Aid on (checked by
// the caller).
func (l *lunar) castVengeanceOther(player, target *game.Player) {
	if l.vengeanceOnCooldown(player) {
		return
	}
	if combat := target.GetCombat(); combat != nil && combat.HasVengeance() {
		player.SendMessage("That player cannot receive Vengeance right now.")
		return
	}
	spell := spellFor("vengeance other")
	caster := vengeanceOtherCaster()
	if spell == nil || caster == nil {
		return
	}
	// LunarSpell.pay: the 40-Defence castable check, then the
	// consuming canCast (level, book, disabled gate, runes).
	if skills := player.Skills(); skills == nil || skills.MaxLevel(game.SkillDefence) < 40 {
		player.SendMessage("You need at least level 40 Defence to cast Lunar spells.")
		return
	}
	if !caster.CanCast(player, false) || !caster.CanCast(player, true) {
		return
	}
	// The caster's pushing-magic animation (4411) plays on
	// the pay, before the effect (LunarSpell.cast order).
	player.PerformAnimation(spell.visuals.animation, 0)
	if combat := target.GetCombat(); combat != nil {
		combat.SetVengeance(true)
	}
	// Raw2796: the immediate radius-10 sound is at the caster,
	// not the graphic on the recipient.
	game.PlayAreaSoundAt(player, game.SoundVengeanceOther, 10)
	l.startVengeanceCooldown(player)
	target.PerformGraphic(725, 100, 0)
	target.SendMessage("You have the power of vengeance!")
	addMagicXP(player, spell.xp)
}

// castEnergyTransfer is LunarSpells.handlePlayerTarget's
// Energy Transfer branch: the caster gives their whole
// special bar and 10 Hitpoints; the target gets a full
// special bar and full run energy (Wiki: Energy Transfer).
func (l *lunar) castEnergyTransfer(player, target *game.Player) {
	if combat := player.GetCombat(); combat == nil || combat.SpecialPercentage() < 100 {
		player.SendMessage("You need a full special attack bar to cast Energy Transfer.")
		return
	}
	if hitpointsOf(player) <= energyTransferHitpoints {
		player.SendMessage("You need more hitpoints to cast this spell.")
		return
	}
	spell := spellFor("energy transfer")
	if spell == nil || !l.pay(player, spell) {
		return
	}
	setHitpoints(player, hitpointsOf(player)-energyTransferHitpoints)
	if combat := player.GetCombat(); combat != nil {
		combat.SetSpecialPercentage(0)
		player.SendVarp(game.SpecialAttackOrbVarp, 0)
	}
	if combat := target.GetCombat(); combat != nil {
		combat.SetSpecialPercentage(100)
		target.SendVarp(game.SpecialAttackOrbVarp, 1000)
	}
	target.SetRunEnergy(100)
	addMagicXP(player, spell.xp)
}

// castHealOther is LunarSpells.handlePlayerTarget's Heal Other
// branch: "up to" 75% of the caster's Hitpoints — no more
// than the target is missing (Wiki: Heal Other).
func (l *lunar) castHealOther(player, target *game.Player) {
	missing := maxHitpointsOf(target) - hitpointsOf(target)
	if missing <= 0 {
		player.SendMessage("That player doesn't need healing.")
		return
	}
	if !l.hasHealingHitpoints(player) {
		return
	}
	spell := spellFor("heal other")
	if spell == nil || !l.pay(player, spell) {
		return
	}
	transferred := missing
	if byCaster := int(float64(hitpointsOf(player)) * 0.75); byCaster < transferred {
		transferred = byCaster
	}
	setHitpoints(player, hitpointsOf(player)-transferred)
	heal(target, transferred)
	addMagicXP(player, spell.xp)
}

// castStatSpy is LunarSpells.handlePlayerTarget's Stat Spy
// branch: the caster reads the target's stats; the target is
// told who is reading them.
func (l *lunar) castStatSpy(player, target *game.Player) {
	spell := spellFor("stat spy")
	if spell == nil || !l.pay(player, spell) {
		return
	}
	var parts []string
	if skills := target.Skills(); skills != nil {
		for skill := 0; skill < game.SkillCount; skill++ {
			parts = append(parts, fmt.Sprintf("%s: %d", game.SkillName(skill), skills.CurrentLevel(skill)))
		}
	}
	player.SendMessage(strings.Join(parts, ", "))
	target.SendMessage(player.GetDisplayName() + " is reading your skill stats!")
	addMagicXP(player, spell.xp)
}

// ---- item targets (LunarSpells.ts:702-855) ----

// handleSpellOnItem is the onSpellOnItem hook for the Lunar
// item-target spells (MagicOnItemPacketListener.castOnItem):
// Plank Make on a log, the potion shares on a potion. Only
// the three Lunar spells claim the cast.
func (l *lunar) handleSpellOnItem(event *plugins.SpellOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	key := strings.ToLower(strings.TrimSpace(event.SpellName))
	switch key {
	case "plank make", "stat restore pot share", "boost potion share":
	default:
		return
	}
	player := event.Player
	inv := player.Inventory()
	if inv == nil || event.Slot < 0 || event.Slot >= inv.Capacity() {
		return
	}
	if held := inv.ItemAt(event.Slot); !held.IsValid() || held.ID() != event.ItemID {
		return
	}
	if l.refuseBeforeDreamMentor(player, key) {
		event.Handled = true
		return
	}
	// A new cast ends the caster's repeating spell or Dream,
	// as any other action does (LunarSpells.interrupt).
	l.stopSession(player)
	event.Handled = true
	spell := spellFor(key)
	if spell == nil {
		return
	}
	if key == "plank make" {
		l.castPlankMake(player, spell, event.ItemID)
		return
	}
	kind := "boost"
	if key == "stat restore pot share" {
		kind = "restore"
	}
	l.castPotionShare(player, spell, event.Slot, kind)
}

// castPlankMake turns one log into a plank for 70% of the
// sawmill's price, then keeps going every 6 ticks on logs of
// the same kind until stopped (Wiki: Plank Make). With the
// Settings confirmation on for that log, the spell asks
// before it takes coins for it.
func (l *lunar) castPlankMake(player *game.Player, spell *lunarSpell, logID int) {
	plank, ok := planks[logID]
	if !ok {
		player.SendMessage("You can only cast this spell on logs.")
		return
	}
	inv := player.Inventory()
	make := l.plankMakeStep(player, spell, logID)
	start := func() {
		if make() {
			l.startSession(player, &lunarSession{
				kind:          sessionRepeat,
				spell:         spell,
				nextCastAt:    l.now() + plankFirstRepeatTicks,
				startLocation: player.Location(),
				step:          make,
				onStop: func() {
					l.emitEvent("magic:plank-make-end", &PlankMakeEndEvent{Player: player})
				},
			})
		} else {
			l.emitEvent("magic:plank-make-end", &PlankMakeEndEvent{Player: player})
		}
	}
	if confirm, ok := plankConfirmVarbits[logID]; ok && l.varbit(player, confirm) == 1 &&
		inv.Contains(logID) && inv.GetAmount(995) >= plank.coins {
		// Ours: the question and its options (no capture of
		// the confirmation).
		dm := player.GetDialogueManager()
		if dm == nil {
			start()
			return
		}
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
				if dm := player.GetDialogueManager(); dm != nil {
					dm.Advance()
				}
				if option == 1 {
					start()
				}
			}), "Yes", "No").SetTitle(fmt.Sprintf("Pay %d coins for each plank?", plank.coins))))
		return
	}
	start()
}

// varbit reads a varbit through the session assertion (the
// game VarbitReader shape): 0 when the session has none.
func (l *lunar) varbit(player *game.Player, id int) int {
	if player == nil || player.Session == nil {
		return 0
	}
	if reader, ok := player.Session.(varbitReader); ok {
		return reader.GetVarbit(id)
	}
	return 0
}

// plankMakeStep is one Plank Make cast: the next log of the
// kind, paid for in coins and runes, becomes its plank, with
// Magic XP and the "magic:plank-make" emit. False when there
// is nothing left to make (or the cast cannot be paid).
func (l *lunar) plankMakeStep(player *game.Player, spell *lunarSpell, logID int) func() bool {
	plank := planks[logID]
	return func() bool {
		inv := player.Inventory()
		if inv == nil {
			return false
		}
		slot := -1
		for i, item := range inv.Items() {
			if item.IsValid() && item.ID() == logID {
				slot = i
				break
			}
		}
		if slot < 0 {
			return false
		}
		if inv.GetAmount(995) < plank.coins {
			player.SendMessage(fmt.Sprintf("You need %d coins to convert that log into a plank.", plank.coins))
			return false
		}
		if !l.pay(player, spell) {
			return false
		}
		inv.DeleteNumber(995, plank.coins)
		log := inv.ItemAt(slot)
		inv.SetItem(slot, game.NewItem(plank.plankID, log.Amount()))
		inv.RefreshItems()
		addMagicXP(player, spell.xp)
		l.emitEvent("magic:plank-make", &PlankMakeEvent{Player: player, LogID: logID, PlankID: plank.plankID})
		return inv.Contains(logID)
	}
}

// castPotionShare is LunarSpells.castPotionShare: the potion
// gives a dose to each player within 2 tiles who accepts aid,
// as many as it has doses, and the caster drinks one free
// (Wiki: Stat Restore Pot Share, Boost Potion Share). The
// dosing itself belongs to the potions owner, which answers
// "potions:share"; with no answerer the cast refuses
// (residual (d)).
func (l *lunar) castPotionShare(player *game.Player, spell *lunarSpell, slot int, kind string) {
	var targets []*game.Player
	for _, target := range l.nearbyPlayers(player) {
		if target == nil || target == player || !acceptsAid(target) || inDuel(target) ||
			hitpointsOf(target) <= 0 || !sameInstance(player, target) ||
			!player.Location().IsWithinDistance(target.Location(), 2) {
			continue
		}
		targets = append(targets, target)
	}
	share := &PotionShareRequest{Player: player, Slot: slot, Kind: kind, Targets: targets}
	l.emitEvent("potions:share", share)
	if !share.Valid || share.Apply == nil {
		message := share.Message
		if message == "" {
			message = "You can't share that potion."
		}
		player.SendMessage(message)
		return
	}
	if !l.pay(player, spell) {
		return
	}
	share.Apply()
	addMagicXP(player, spell.xp)
}

// ---- Monster Examine (LunarSpells.ts:662-700) ----

// monsterExamineDef is the NPC-definition surface
// MonsterStats reads: *definition.NpcDefinition satisfies it
// directly (the spawn path installs Store.NPC results). A
// definition that does not satisfy it reads through the
// fallback in MonsterStats.
type monsterExamineDef interface {
	Name() string
	Stats() []int
	AttackSpeed() int
	MaxHit() int
	SlayerLevel() int
	IsPoisonImmune() bool
	ElementalWeakness() (definition.ElementalWeakness, bool)
	AttackStyle() string
	RangedDefenceBonus(kind string) int
}

// MonsterStats is LunarSpells.monsterStats: interface 522's
// text, as live sends it to script 1179 — four `|`-separated
// sections and the NPC's name; bonuses of 0 are left out of
// Aggressive Stats (rsprox 3235, 3377, 2224, 4127). The
// includeMaxHit / includeAttackStyle options are the TS
// defaults (both on).
//
// The live click route is a residual (c): the Go hub has no
// onSpellOnNpc family, so this data path is ported without
// its listener. CastMonsterExamine below sends the interface
// and the script through the session seams.
func MonsterStats(npc *game.NPC) string {
	return monsterStats(npc, true, true)
}

func monsterStats(npc *game.NPC, includeMaxHit, includeAttackStyle bool) string {
	def, _ := npc.Definition().(monsterExamineDef)
	name := "null"
	combatLevel := 0
	hitpoints := 0
	stats := make([]int, 18)
	attackSpeed := 4
	maxHit := 1
	style := "crush"
	slayerLevel := 0
	poisonImmune := false
	var weakness definition.ElementalWeakness
	hasWeakness := false
	rangedLight, rangedStandard, rangedHeavy := 0, 0, 0
	if npc != nil {
		combatLevel = npc.Definition().CombatLevel()
		if npc.Hitpoints != 0 {
			hitpoints = npc.Hitpoints
		} else {
			hitpoints = npc.Definition().Hitpoints()
		}
	}
	if def != nil {
		name = def.Name()
		stats = def.Stats()
		attackSpeed = def.AttackSpeed()
		maxHit = def.MaxHit()
		style = def.AttackStyle()
		if style == "" {
			style = "crush"
		}
		slayerLevel = def.SlayerLevel()
		poisonImmune = def.IsPoisonImmune()
		weakness, hasWeakness = def.ElementalWeakness()
		rangedLight = def.RangedDefenceBonus(definition.RangedDefenceLight)
		rangedStandard = def.RangedDefenceBonus(definition.RangedDefenceStandard)
		rangedHeavy = def.RangedDefenceBonus(definition.RangedDefenceHeavy)
	}
	styleName := style
	if style == "ranged" {
		styleName = "Range"
	} else if style != "" {
		styleName = strings.ToUpper(style[:1]) + style[1:]
	}
	heading := func(title string) string { return "<col=ffb000>" + title + "</col>" }
	section := func(title string, lines []string) string {
		return strings.Join(append([]string{heading(title)}, lines...), "<br>")
	}
	stat := func(index int) int {
		if index >= 0 && index < len(stats) {
			return stats[index]
		}
		return 0
	}
	// The five basic stats read the NPC's current levels
	// (LunarSpells.ts:662-664 getCurrentLevel), so drains
	// show; without a live NPC they fall back to the
	// definition slots.
	level := func(skill, index int) int {
		if npc != nil {
			return npc.CurrentLevel(skill)
		}
		return stat(index)
	}
	basicStats := []string{
		fmt.Sprintf("Combat level: %d", combatLevel),
		fmt.Sprintf("Hitpoints: %d", hitpoints),
		fmt.Sprintf("Attack: %d", level(game.SkillAttack, 0)),
		fmt.Sprintf("Defence: %d", level(game.SkillDefence, 2)),
		fmt.Sprintf("Strength: %d", level(game.SkillStrength, 1)),
		fmt.Sprintf("Magic: %d", level(game.SkillMagic, 4)),
		fmt.Sprintf("Ranged: %d", level(game.SkillRanged, 3)),
	}
	if includeMaxHit {
		basicStats = append(basicStats, fmt.Sprintf("Max standard hit: %d", maxHit))
	}
	if includeAttackStyle {
		basicStats = append(basicStats, fmt.Sprintf("Main attack style: %s", styleName))
	}
	aggressive := []string{fmt.Sprintf("Attack speed: %d", attackSpeed)}
	bonus := func(label string, value int) {
		if value != 0 {
			aggressive = append(aggressive, fmt.Sprintf("%s: %d", label, value))
		}
	}
	meleeLabel := styleName + " bonus"
	if style == "ranged" || style == "magic" {
		meleeLabel = "Melee bonus"
	}
	bonus(meleeLabel, stat(5))
	bonus("Magic bonus", stat(7))
	bonus("Ranged bonus", stat(9))
	attributes := []string{}
	if slayerLevel > 0 {
		attributes = append(attributes, "- Is a slayer monster.")
	} else {
		attributes = append(attributes, "- Is not a slayer monster.")
	}
	if poisonImmune {
		attributes = append(attributes, "- Poison Resistance: 100%.")
	}
	if hasWeakness {
		elements := []string{"Air", "Water", "Earth", "Fire"}
		element := ""
		if weakness.Type >= 1 && weakness.Type <= len(elements) {
			element = elements[weakness.Type-1]
		}
		attributes = append(attributes, fmt.Sprintf("- %d%% %s weakness.", weakness.Percent, element))
	}
	return strings.Join([]string{
		section("Stats", basicStats),
		section("Aggressive Stats", aggressive),
		section("Defensive Stats", []string{
			fmt.Sprintf("Stab: %d", stat(10)),
			fmt.Sprintf("Slash: %d", stat(11)),
			fmt.Sprintf("Crush: %d", stat(12)),
			fmt.Sprintf("Magic: %d", stat(13)),
			fmt.Sprintf("Light Ranged: %d", rangedLight),
			fmt.Sprintf("Standard Ranged: %d", rangedStandard),
			fmt.Sprintf("Heavy Ranged: %d", rangedHeavy),
		}),
		section("Other Attributes", attributes),
		name,
	}, "|")
}

// CastMonsterExamine casts Monster Examine on an NPC: the
// pay, the facing, the NPC's graphic (736, delay 76, height
// MIDDLE) as the caster's ends, the magic-tab interface 522
// and the client script 1179 with the stats string, and the
// "magic:monster-examine" emit. The 522 interface and the
// 1179 script both exist in Go (session
// SendMagicTabInterface / SendClientScript, reached through
// session assertions); a session-less player sends nowhere.
//
// The live click route is a residual (c): callers are the
// coordinator's live legs (or a future onSpellOnNpc handler),
// not the listener, whose scripted route has no hub family
// to claim the cast.
func (l *lunar) CastMonsterExamine(player *game.Player, npc *game.NPC) bool {
	if player == nil || npc == nil {
		return false
	}
	spell := spellFor("monster examine")
	if spell == nil {
		return false
	}
	if l.refuseBeforeDreamMentor(player, "monster examine") {
		return true
	}
	// Content may refuse a monster the spell can't be cast
	// on (the Prifddinas rabbit): ask before paying, as
	// upstream asks magic:can-examine-npc. Phase 187 gap
	// fix (batch5_a header).
	examine := map[string]any{
		"player": player, "npc": npc,
		"spell": "Monster Examine", "refusal": "",
	}
	l.emitEvent("magic:can-examine-npc", examine)
	if refusal, _ := examine["refusal"].(string); refusal != "" {
		player.SendMessage(refusal)
		return true
	}
	// The same-instance gate, NPC form (LunarSpells.ts
	// sameInstance): the PrivateArea pointers compare equal.
	if player.PrivateArea() != npc.PrivateArea() ||
		!player.Location().IsWithinDistance(npc.Location(), 10) {
		return false
	}
	l.stopSession(player)
	if !l.pay(player, spell) {
		return true
	}
	loc := npc.Location()
	player.SetPositionToFace(&loc)
	// The NPC's own graphic lands as the caster's ends
	// (rsprox 3235: spotanim 736, delay 76).
	npc.PerformGraphic(736, 50, 76)
	if player.Session != nil {
		if sender, ok := player.Session.(magicTabSender); ok {
			sender.SendMagicTabInterface(monsterStatsInterface)
		}
		if sender, ok := player.Session.(clientScriptSender); ok {
			sender.SendClientScript(monsterStatsScript, game.ClientScriptString(MonsterStats(npc)))
		}
	}
	l.emitEvent("magic:monster-examine", &MonsterExamineEvent{Player: player, NPC: npc})
	addMagicXP(player, spell.xp)
	return true
}
