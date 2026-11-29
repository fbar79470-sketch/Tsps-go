package npcdrops

import (
	"tsps-go/internal/game"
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
// This file is the "drops:chance" half only: the helpers a
// consumer roller calls. The main NPC roll does NOT yet emit
// "npc-drops:chance" (the roller's chance-rule multiplier stays
// 1 there — see rollWeighted, roller.go): league boosts on
// normal kills stay unimplemented until a follow-up wires the
// emit into the main roll. Worker C calls AskChanceRules when
// rolling superior uniques (the source name is Worker C's
// choice — the superior table's name, or the superior NPC's
// name — and is documented at the call site).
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
