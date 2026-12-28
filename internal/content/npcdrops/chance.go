package npcdrops

import (
	"osrs-go-server/internal/game"
)

// Chance rules: the Go form of the "drops:chance" custom event
// the league BoostedDrops answers
// (server/plugins/modes/league/BoostedDrops.LeagueMode.js:1-9,
// 63-72). A roller asks once per roll with the source's name and
// a list to fill: NpcDrops asks "npc-drops:chance" {player, npc,
// npcId, source, rules} for a kill, and any other roller asks
// "drops:chance" {player, source, rules} (superior Slayer
// monsters' uniques, Treasure Trails caskets). The answer is one
// rule {pattern, multiplier} whose pattern matches the names of
// that source's boosted items.
//
// The main NPC roll emits both kill events (phase 62):
// "npc-drops:context" fills the kill context (the Sailing
// bounty tasks mark BountyTask) and "npc-drops:chance"
// collects the kill's chance rules, applied to every entry
// — pre-roll, main, separate and tertiary — as the product
// of the matching rules' multipliers (NpcDrops.plugin.js
// chanceRules/rulesMultiplier). Worker C calls
// AskChanceRules when rolling superior uniques (the source
// name is Worker C's choice — the superior table's name, or
// the superior NPC's name — and is documented at the call
// site).
//
// The rule shape is the consumer's shape, in Go types: Pattern
// is the league matcher string (see MatchNamePattern,
// tertiary.go — the TS rule carries a {test} object built from
// the boosted-items matchers), Multiplier is the rate
// multiplier (the league's dropRate at the tier reached;
// BoostedDrops returns no rule when it is 1 or less).
type ChanceRule struct {
	Pattern    string
	Multiplier float64
}

// ChanceEvent is the payload of "drops:chance": the player, the
// roller's source name, and the rules list listeners push into.
// Listeners mutate Rules by appending; the caller reads it back
// after the emit.
type ChanceEvent struct {
	Player *game.Player
	Source string
	Rules  []ChanceRule
}

// AskChanceRules emits "drops:chance" once and returns the
// pushed rules. A nil emit means no listeners answer: nil
// rules, and the caller rolls unboosted.
func AskChanceRules(emit func(name string, payload any), player *game.Player, source string) []ChanceRule {
	if emit == nil {
		return nil
	}
	req := &ChanceEvent{Player: player, Source: source}
	emit("drops:chance", req)
	return req.Rules
}

// QuestItemEvent is the payload of "npc-drops:quest-item"
// (NpcDrops.plugin.js:969-999): one quest-gated drop row
// the quest plugins answer by item id. Allowed nil keeps
// the row's normal handling; true drops a row the 1/1
// conditional rule would skip, false suppresses one that
// rolled. QuestKey/QuestMode carry the row's parsed
// requirement (the TS request.requirement).
type QuestItemEvent struct {
	Player    *game.Player
	NPC       *game.NPC
	NpcID     int
	ItemID    int
	QuestKey  string
	QuestMode string
	Allowed   *bool
}

// LootingBagOwnedEvent is the payload of
// "looting-bag:owned" ({ player, owned } upstream): the
// looting-bag content answers whether the player already
// owns one. No Go listener answers yet, so the roller
// also checks the backpack and banks directly.
type LootingBagOwnedEvent struct {
	Player *game.Player
	Owned  bool
}

// KillChanceEvent is the payload of "npc-drops:chance"
// (NpcDrops.plugin.js:693-697): the killer, the killed NPC
// and its content id, the kill's source name (the NPC's
// name), and the rules list answerers append into.
type KillChanceEvent struct {
	Player *game.Player
	NPC    *game.NPC
	NpcID  int
	Source string
	Rules  *[]ChanceRule
}

// KillContextEvent is the payload of "npc-drops:context"
// (NpcDrops.plugin.js:961-966): answerers fill the kill
// context's source-stated conditions (BountyTask,
// PerfectKill, HandledItemIDs) before the roll reads them.
type KillContextEvent struct {
	Player  *game.Player
	NPC     *game.NPC
	NpcID   int
	Context *KillContext
}

// fillKillContext emits "npc-drops:context" once for this
// kill, letting answerers fill ctx in place. A nil Emit
// means no listeners answer: ctx rolls as built.
func fillKillContext(ctx *KillContext) {
	if ctx == nil || ctx.Emit == nil {
		return
	}
	ctx.Emit("npc-drops:context", &KillContextEvent{
		Player: ctx.Player, NPC: ctx.NPC, NpcID: ctx.NpcID, Context: ctx,
	})
}

// killChanceRules emits "npc-drops:chance" once for this
// kill and returns the pushed rules (NpcDrops.plugin.js
// chanceRules: no player, no rules).
func killChanceRules(ctx KillContext) []ChanceRule {
	if ctx.Emit == nil || ctx.Player == nil {
		return nil
	}
	var rules []ChanceRule
	ctx.Emit("npc-drops:chance", &KillChanceEvent{
		Player: ctx.Player, NPC: ctx.NPC, NpcID: ctx.NpcID,
		Source: ctx.NPCName, Rules: &rules,
	})
	return rules
}

// rulesMultiplier is the product of the rules whose pattern
// matches the entry's name (NpcDrops.plugin.js
// rulesMultiplier; the tertiary rules' outOf floor lives in
// tertiary.go's own rule type).
func rulesMultiplier(e *Entry, rules []ChanceRule) float64 {
	multiplier := 1.0
	for _, rule := range rules {
		if MatchNamePattern(rule.Pattern, e.Name) {
			multiplier *= rule.Multiplier
		}
	}
	return multiplier
}

// ChanceMultiplier returns the first rule (push order) matching
// name's multiplier, or 1 when no rule matches. The first match
// wins (BoostedDrops: a source listed twice never stacks — the
// one rule joins the roll).
func ChanceMultiplier(rules []ChanceRule, name string) float64 {
	for _, rule := range rules {
		if MatchNamePattern(rule.Pattern, name) {
			return rule.Multiplier
		}
	}
	return 1
}
