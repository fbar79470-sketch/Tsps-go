// Lunar casting: the pay path (LunarSpells.ts LunarSpell.pay /
// castable + Spell.canCast, Spell.ts:195-289) and the gates.
package lunar

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
)

// ---- Dream Mentor gate (LunarSpells.ts:141-163) ----

// dreamMentorSpells is DREAM_MENTOR_SPELLS: the seven Lunar
// spells the Dream Mentor quest gates (Wiki: Dream Mentor,
// Rewards — the quest gives "the ability to use" them; the
// rest of the book needs only Lunar Diplomacy's spellbook).
var dreamMentorSpells = map[string]bool{
	"monster examine": true, "humidify": true, "hunter kit": true,
	"stat spy": true, "dream": true, "plank make": true, "spellbook swap": true,
}

// questRequirementsOff reports whether the
// "quests:equipment-requirements" plugin config lifts the
// quest spellbook requirements (LunarSpells.ts
// refuseBeforeDreamMentor / SpellbookLocks lockingQuest: the
// world's switch, default true = requirements on). No Api
// reads as on.
func (l *lunar) questRequirementsOff() bool {
	if l == nil || l.api == nil {
		return false
	}
	if off, ok := l.api.GetPluginConfig("quests:equipment-requirements", true).(bool); ok {
		return !off
	}
	return false
}

// refuseBeforeDreamMentor is LunarSpells.
// refuseBeforeDreamMentor: a Dream Mentor spell before the
// quest is refused (before any other check or cost), with the
// quest message. True when refused. The quest query fails
// closed (residual (a)): no quest:is-complete answers exist
// in Go, so an unanswered query reads incomplete. Content
// may lift the requirement through "magic:spell-unlocked"
// (the Grimoire league relic).
func (l *lunar) refuseBeforeDreamMentor(player *game.Player, key string) bool {
	if !dreamMentorSpells[key] {
		return false
	}
	if l.questRequirementsOff() {
		return false
	}
	query := &QuestStateRequest{Player: player, Key: "dream_mentor"}
	l.emitEvent("quest:is-complete", query)
	if query.Complete {
		return false
	}
	unlock := &game.MagicSpellUnlockedPayload{Player: player, Name: key}
	l.emitEvent("magic:spell-unlocked", unlock)
	if unlock.Unlocked {
		return false
	}
	player.SendMessage("You must have completed Dream Mentor to use this spell.")
	return true
}

// ---- the pay path ----

// castable reports whether the player could cast the spell
// now (Defence, level, runes), without paying; the reason is
// sent when not (LunarSpell.castable, LunarSpells.ts:184-191).
func (l *lunar) castable(player *game.Player, spell *lunarSpell) bool {
	if player == nil || spell == nil {
		return false
	}
	if skills := player.Skills(); skills == nil || skills.MaxLevel(game.SkillDefence) < 40 {
		player.SendMessage("You need at least level 40 Defence to cast Lunar spells.")
		return false
	}
	return l.checkOnly(player, spell)
}

// checkOnly is Spell.canCast with consume=false (Spell.ts:
// 195-245): the Magic level, the onSpellDisabled gate, the
// spellbook, and the rune availability (inventory or rune
// source). Refusals send their reason, except the disabled
// and wrong-book refusals, which are silent (TS order).
func (l *lunar) checkOnly(player *game.Player, spell *lunarSpell) bool {
	if player == nil || spell == nil || player.Skills() == nil {
		return false
	}
	if player.Skills().CurrentLevel(game.SkillMagic) < spell.level {
		player.SendMessage(fmt.Sprintf("You need a Magic level of %d to cast this spell.", spell.level))
		return false
	}
	if game.Hooks.SpellDisabled != nil && game.Hooks.SpellDisabled(player, game.SpellbookLunar, spell.spellID, nil) {
		return false
	}
	if player.Spellbook() != game.SpellbookLunar {
		// Spell.ts:206-208: the full setAutocast (indicators
		// + BonusManager note) is autocasting.go; clearing
		// the spell is the state effect CanCast needs (the
		// game canCastSpell shape).
		game.SetAutocast(player, nil)
		if combat := player.GetCombat(); combat != nil {
			combat.Reset()
		}
		return false
	}
	items := l.itemsToConsume(player, spell)
	if shortfall := l.runeShortfall(player, items); len(shortfall) > 0 && !l.checkSpellRuneSource(player, shortfall) {
		player.SendMessage(l.missingItemsMessage(player, shortfall))
		return false
	}
	return true
}

// pay is LunarSpell.pay (LunarSpells.ts:193-208): castable,
// then the consuming canCast, then the cast visuals. False
// (with the reason sent) when it can't be cast. The visuals
// play only after a successful payment.
//
// Lunar spells do NOT use the shared cast delay
// (Spell.usesSharedCastDelay is false for the base Spell;
// only CombatSpell overrides it true), so no
// "magic:next-cast-at" stamp is made here — the Vengeance
// utility-spell precedent in game.
func (l *lunar) pay(player *game.Player, spell *lunarSpell) bool {
	if player == nil || spell == nil {
		return false
	}
	if !l.castable(player, spell) || !l.checkOnly(player, spell) {
		return false
	}
	items := l.itemsToConsume(player, spell)
	shortfall := l.runeShortfall(player, items)
	// Plugins (staff of the dead, Kodai wand) may negate the
	// rune cost (Spell.ts:258-260, the "magic:rune-saving"
	// event; offensive is false — a Lunar spell has no
	// maximumHit).
	saving := &game.MagicRuneSavingPayload{Player: player, Offensive: false}
	l.emitEvent("magic:rune-saving", saving)
	if saving.Saved {
		if saving.Message != "" {
			player.SendMessage(saving.Message)
		}
	} else {
		if inv := player.Inventory(); inv != nil {
			for _, item := range items {
				inv.Deletes(item)
			}
		}
		if len(shortfall) > 0 {
			l.consumeSpellRuneSource(player, shortfall)
		}
	}
	// A cast whose runes a weapon saved is still the swap's
	// one spell (Spell.ts:270, endSpellbookSwap).
	l.endSwap(player)
	l.emitCastCommitted(player, spell, saving.Saved)
	l.playVisuals(player, spell.visuals)
	return true
}

// emitCastCommitted emits "magic:cast-committed" for a paid
// cast (Spell.ts:283-286): the player, the spell, the cast
// context (tick = the last tick's cycle, residual (h)) and
// whether the runes were saved.
func (l *lunar) emitCastCommitted(player *game.Player, spell *lunarSpell, runesSaved bool) {
	l.emitEvent("magic:cast-committed", &game.MagicCastCommittedPayload{
		Player: player,
		Spell:  spell,
		Context: &game.SpellCastContext{
			Spell: spell,
			Tick:  l.now(),
			Data:  map[string]any{},
		},
		RunesSaved: runesSaved,
	})
}

// endSwap is Spell.endSpellbookSwap (Spell.ts:17-24): every
// cast that pays (or is spared) its runes ends the Spellbook
// Swap — clear the flag and restore the Lunar book
// (ChangeSpellbook with bypass, the TS changeSpellbook
// (player, LUNAR, true) call). The session-map entry is
// dropped too, so the 1-tick task does not re-expire a swap
// that already ended.
func (l *lunar) endSwap(player *game.Player) {
	if player == nil || player.GetAttribute(spellbookSwapAttribute) == nil {
		return
	}
	player.SetAttribute(spellbookSwapAttribute, nil)
	l.stopSession(player)
	game.ChangeSpellbook(player, game.SpellbookLunar, true, nil)
}

// playVisuals plays a cast's animation, graphic and sound on
// the caster (LunarSpell.pay, LunarSpells.ts:198-205): the
// animation, the graphic (id, delay 0, height), the
// single-player sound, and the area sound at the caster's
// tile (radius 5, Sounds.playAreaSound).
func (l *lunar) playVisuals(player *game.Player, visuals castVisuals) {
	if player == nil {
		return
	}
	player.PerformAnimation(visuals.animation, 0)
	if visuals.graphic != 0 {
		player.PerformGraphic(visuals.graphic, visuals.graphicHeight, 0)
	}
	if visuals.sound != 0 {
		game.SendSoundEffect(player, visuals.sound, 1, 0, 255)
	}
	if visuals.areaSound != 0 {
		loc := player.Location()
		game.PlayAreaSound(game.PlayAreaSoundOptions{
			SoundID: visuals.areaSound,
			X:       loc.X, Y: loc.Y, Level: loc.Z,
			Radius: 5, Source: player,
		})
	}
}

// itemsToConsume is Spell.itemsToConsume (Spell.ts:118-137):
// the whole-cost bypass first (RuneID 0, the hub's
// whole-cost sentinel — plugins/spells.go,
// SpellRuneBypassEvent), then the per-rune bypass, then the
// magic:spell-cost event with the paid/covered split. It
// returns the event's Items: hooks may replace the list.
func (l *lunar) itemsToConsume(player *game.Player, spell *lunarSpell) []game.Item {
	if player == nil || spell == nil || len(spell.runes) == 0 {
		return nil
	}
	if game.Hooks.SpellRuneBypass != nil &&
		game.Hooks.SpellRuneBypass(player, game.SpellbookLunar, spell.spellID, 0) {
		return nil
	}
	var paid, covered []game.Item
	for _, rune := range spell.runes {
		item := game.NewItem(rune[0], rune[1])
		bypassed := game.Hooks.SpellRuneBypass != nil &&
			game.Hooks.SpellRuneBypass(player, game.SpellbookLunar, spell.spellID, rune[0])
		if bypassed {
			covered = append(covered, item)
		} else {
			paid = append(paid, item)
		}
	}
	cost := &game.MagicSpellCostPayload{Player: player, Spell: spell, Items: paid, Covered: covered}
	l.emitEvent("magic:spell-cost", cost)
	return cost.Items
}

// runeShortfall is Spell.inventoryShortfall (Spell.ts:168-184):
// the part of items the inventory cannot fully supply,
// aggregated per item, in items order.
func (l *lunar) runeShortfall(player *game.Player, items []game.Item) []game.Item {
	required := make(map[int]int)
	var order []int
	for _, item := range items {
		if !item.IsValid() {
			continue
		}
		if _, ok := required[item.ID()]; !ok {
			order = append(order, item.ID())
		}
		required[item.ID()] += item.Amount()
	}
	var missing []game.Item
	var inv *game.Inventory
	if player != nil {
		inv = player.Inventory()
	}
	for _, id := range order {
		have := 0
		if inv != nil {
			have = inv.GetAmount(id)
		}
		if short := required[id] - have; short > 0 {
			missing = append(missing, game.NewItem(id, short))
		}
	}
	return missing
}

// checkSpellRuneSource is PluginManager.checkSpellRuneSource
// through the CombatHooks seam: the first source that can
// supply every missing item answers true. Nil (no source
// wired) is false.
func (l *lunar) checkSpellRuneSource(player *game.Player, items []game.Item) bool {
	if len(items) == 0 || game.Hooks.CheckSpellRuneSource == nil {
		return false
	}
	return game.Hooks.CheckSpellRuneSource(player, items)
}

// consumeSpellRuneSource is PluginManager.
// consumeSpellRuneSource through the CombatHooks seam. Nil is
// a no-op.
func (l *lunar) consumeSpellRuneSource(player *game.Player, items []game.Item) {
	if len(items) == 0 || game.Hooks.ConsumeSpellRuneSource == nil {
		return
	}
	game.Hooks.ConsumeSpellRuneSource(player, items)
}

// missingItemsMessage is Spell.missingItemsMessage
// (Spell.ts:139-156): the first shortfall item no rune source
// covers (else the first shortfall item), a rune by its name
// in title case and plural, anything else in lower case and
// plural. An unnamed shortfall reads the generic line.
func (l *lunar) missingItemsMessage(player *game.Player, shortfall []game.Item) string {
	if len(shortfall) == 0 {
		return "You do not have the required items to cast this spell."
	}
	first := shortfall[0]
	for _, item := range shortfall {
		if !l.checkSpellRuneSource(player, []game.Item{item}) {
			first = item
			break
		}
	}
	name := ""
	if player != nil {
		name = player.ItemName(first.ID())
	}
	if name == "" {
		return "You do not have the required items to cast this spell."
	}
	var plural string
	if strings.HasSuffix(strings.ToLower(name), "rune") {
		plural = titleCaseWords(name) + "s"
	} else {
		plural = strings.ToLower(name) + "s"
	}
	return fmt.Sprintf("You do not have enough %s to cast this spell.", plural)
}

// titleCaseWords uppercases the first letter of each word
// (TS: name.replace(/\b\w/g, ...), Spell.ts:153; the game
// titleCaseWords shape, restated — it is unexported in game).
func titleCaseWords(s string) string {
	var out []rune
	boundary := true
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			if boundary {
				if r >= 'a' && r <= 'z' {
					r -= 'a' - 'A'
				}
				out = append(out, r)
			} else {
				out = append(out, r)
			}
			boundary = false
		} else {
			out = append(out, r)
			boundary = true
		}
	}
	return string(out)
}

// ---- Vengeance cooldown (EffectSpells.ts:127-141) ----

// vengeanceOnCooldown is EffectSpells.vengeanceOnCooldown:
// the caster's shared 30-second cooldown, refused with the
// live message. True when the cooldown runs.
func (l *lunar) vengeanceOnCooldown(player *game.Player) bool {
	if player == nil {
		return false
	}
	if attrCycle(player, vengeanceReadyAtAttribute) > l.now() {
		player.SendMessage("You can only cast vengeance spells every 30 seconds.")
		return true
	}
	return false
}

// startVengeanceCooldown is EffectSpells.
// startVengeanceCooldown, minus the effect-timer frame (no
// SendEffectTimer seam in Go — residual (b)): the caster's
// cooldown starts at 30 seconds.
func (l *lunar) startVengeanceCooldown(player *game.Player) {
	if player == nil {
		return
	}
	player.SetAttribute(vengeanceReadyAtAttribute, l.now()+vengeanceCooldownTicks)
}

// vengeanceCaster resolves the Vengeance utility spell
// (EffectSpells VENGEANCE, id 9136), whose CanCast pays the
// cast through the shared canCastSpell path (level, book,
// disabled gate, runes incl. rune pouch, endSpellbookSwap,
// cast-committed). Nil when the standard table is not
// installed.
func vengeanceCaster() game.SpellCaster {
	return game.GetUtilitySpell(9136)
}

// vengeanceOtherCaster resolves the Vengeance Other utility
// spell (EffectSpells VENGEANCE_OTHER, id 9135). Nil when the
// standard table is not installed.
func vengeanceOtherCaster() game.SpellCaster {
	return game.GetUtilitySpell(9135)
}
