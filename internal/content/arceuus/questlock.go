// The A Kingdom Divided lock (ArceuusQuestLock.plugin.js):
// Wiki (Arceuus spellbook): "With the exception of Ghostly
// Grasp and Inferior Demonbane, all combat spells in the
// Arceuus spellbook require completion of the quest A
// Kingdom Divided", and "With the exception of Resurrect
// Crops and reanimation spells, all utility spells" do too;
// "Players are free to use all teleportation spells upon
// unlocking the Arceuus spellbook". Every Arceuus cast
// reaches the onSpellDisabled gate with the spell's cache
// item id; the teleports carry none (spell id 0).
//
// There is no quest system in Go, so the lock fails closed:
// every non-open Arceuus spell refuses until a quest system
// answers "quest:is-complete" (residual (a)). The world's
// quests:equipment-requirements switch lifts the lock with
// the other quest requirements when it is false, and
// content may lift one spell through "magic:spell-unlocked"
// (a league relic), as for the other locked spells.
package arceuus

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// akdQuestKey is AKD_QUEST.key (ArceuusQuestLock.plugin.js:13).
const akdQuestKey = "a_kingdom_divided"

// akdRefusal is REFUSAL (ArceuusQuestLock.plugin.js:25):
// TSPS wording for the refusal — the Wiki page quotes no
// line.
const akdRefusal = "You need to complete A Kingdom Divided to cast this spell."

// akdOpenSpells is OPEN_SPELLS (ArceuusQuestLock.plugin.js:
// 15-23): the spells the Wiki names as needing no quest, by
// cache spell name, lower case. Resurrect Crops is
// Farming's spell (Phase 57); the lock must not break it.
var akdOpenSpells = map[string]bool{
	"ghostly grasp":      true,
	"inferior demonbane": true,
	"resurrect crops":    true,
	"basic reanimation":  true,
	"adept reanimation":  true,
	"expert reanimation": true,
	"master reanimation": true,
}

// questRequirementsOff reports whether the
// "quests:equipment-requirements" plugin config lifts the
// quest requirements (ArceuusQuestLock.plugin.js:41:
// getPluginConfig(..., true) === false lifts). No Api
// reads as on (the Lunar questRequirementsOff shape).
func (a *arceuus) questRequirementsOff() bool {
	if a == nil || a.api == nil {
		return false
	}
	if off, ok := a.api.GetPluginConfig("quests:equipment-requirements", true).(bool); ok {
		return !off
	}
	return false
}

// questComplete is the plugin's questComplete
// (ArceuusQuestLock.plugin.js:30-34): the "quest:is-complete"
// query for A Kingdom Divided. Unanswered reads incomplete
// (fails closed).
func (a *arceuus) questComplete(player *game.Player) bool {
	query := &game.QuestStateRequest{Player: player, Key: akdQuestKey}
	a.emitEvent("quest:is-complete", query)
	return query.Complete
}

// unlockedByContent is the plugin's unlockedByContent
// (ArceuusQuestLock.plugin.js:37-41): content may lift a
// spell's lock through "magic:spell-unlocked". TS emits the
// spell id; the Go payload carries the lower-cased spell
// name (the established Go shape — Charge and the Lunar
// Dream Mentor gate emit Name), a payload-shape deviation
// only (PHASE63_PLAN.md §1.7).
func (a *arceuus) unlockedByContent(player *game.Player, name string) bool {
	unlock := &game.MagicSpellUnlockedPayload{Player: player, Name: name}
	a.emitEvent("magic:spell-unlocked", unlock)
	return unlock.Unlocked
}

// spellName resolves a spell id through the installed
// resolver seam (TS CacheDefinitions.getSpellName(-1,
// spellId), ArceuusQuestLock.plugin.js:44). False when no
// resolver is installed or the cache has no such spell:
// the lock does not apply (TS returns on a missing name).
func (a *arceuus) spellName(spellID int) (string, bool) {
	if a == nil || a.spellNameResolver == nil {
		return "", false
	}
	return a.spellNameResolver(spellID)
}

// lockArceuusSpell is lockArceuusSpell
// (ArceuusQuestLock.plugin.js:43-52): an Arceuus spell
// outside the open set and the teleports is disabled with
// the refusal line until A Kingdom Divided is complete (or
// content lifts it). The disabled answer is the first-answer
// gate's *bool (plugins.BoolPtr); the refusal line goes out
// with it, as TS sends it.
func (a *arceuus) lockArceuusSpell(event *plugins.SpellDisabledEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.Spellbook != game.SpellbookArceuus {
		return
	}
	if a.questRequirementsOff() {
		return
	}
	if event.SpellID <= 0 {
		return
	}
	name, ok := a.spellName(event.SpellID)
	name = strings.ToLower(strings.TrimSpace(name))
	if !ok || name == "" || akdOpenSpells[name] || strings.HasSuffix(name, " teleport") {
		return
	}
	if a.questComplete(event.Player) || a.unlockedByContent(event.Player, name) {
		return
	}
	event.Disabled = plugins.BoolPtr(true)
	event.Player.SendMessage(akdRefusal)
}
