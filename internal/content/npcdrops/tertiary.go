package npcdrops

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/jewellery"
	"osrs-go-server/internal/game"
)

// Tertiary-chance rules: the Go form of the
// "npc-drops:tertiary-chance" custom event the league relics
// answer (server/plugins/modes/leaguerelics/Clues.LeagueRelics
// .js:13-15, Bloodthirsty.LeagueRelics.js:50-53, and
// server/plugins/modes/league/FragmentSkilling.LeagueMode.js:
// 121-124). The roller emits once per RollTable that has
// tertiary rows, before the tertiary loop; listeners push rules
// into the request, and the first rule matching a row's name
// (push order) SUPPLIES that row's chance, replacing the table
// rate and the 1/1 conditional skip.
//
// The rule shape is the consumers' shape, in Go types:
//   - Pattern is the league matcher string (see
//     MatchNamePattern): the consumers push a RegExp in TS
//     (Clues: /^clue scroll \(/i) or a {test} object
//     (BoostedDrops: the boosted-items matcher); Go carries the
//     BoostedDrops string form (BoostedDrops.LeagueMode.js:
//     20-25), where "/re/" is the case-insensitive regex.
//   - OutOf is the 1-in-N chance the rule supplies (Clues:
//     effect.clueOneIn). OutOf <= 0 never hits.
//   - Guarantee resolves the row unconditionally (Bloodthirsty:
//     a superior's clue scroll is certain) when Accept is nil
//     or accepts the entry (Bloodthirsty's accept is the
//     "can the player receive this tier now" check,
//     receivable, Bloodthirsty.LeagueRelics.js:40-48).
//
// A row with no matching rule rolls as before. The only known
// consumers target 1/1 conditional rows (clue scrolls), whose
// table rate is not a rate — hence replacement, not an
// additional roll.
type TertiaryChanceRule struct {
	Pattern   string
	OutOf     int
	Guarantee bool
	Accept    func(*Entry) bool
	// Multiplier > 0 scales the table rate instead of
	// replacing it (imbued ring of wealth Wilderness clues).
	Multiplier float64
}

// TertiaryChanceEvent is the payload of
// "npc-drops:tertiary-chance": the killer, the killed NPC object
// (Bloodthirsty reads request.npc by object identity — the
// bloodthirsty WeakSet holds NPC objects) and its content id,
// and the rules list listeners push into. Listeners mutate Rules
// by appending; the roller reads it back after the emit.
type TertiaryChanceEvent struct {
	Player *game.Player
	NPC    *game.NPC
	NpcID  int
	Rules  []TertiaryChanceRule
}

// MatchNamePattern reports whether name matches pattern under
// the league matcher (BoostedDrops.LeagueMode.js:20-25): "*"
// matches everything, "/.../" is a case-insensitive regular
// expression, anything else is the whole name,
// case-insensitive. An uncompilable regex matches nothing.
func MatchNamePattern(pattern, name string) bool {
	if pattern == "*" {
		return true
	}
	if len(pattern) > 2 && strings.HasPrefix(pattern, "/") && strings.HasSuffix(pattern, "/") {
		re, err := regexp.Compile("(?i)" + pattern[1:len(pattern)-1])
		if err != nil {
			return false
		}
		return re.MatchString(name)
	}
	return strings.EqualFold(pattern, name)
}

// tertiaryChanceRules emits "npc-drops:tertiary-chance" once for
// this RollTable and returns the pushed rules. A nil Emit means
// no listeners answer: nil rules, and the tertiary loop rolls as
// before.
func (r *Roller) tertiaryChanceRules(ctx KillContext) []TertiaryChanceRule {
	var rules []TertiaryChanceRule
	// Imbued ring of wealth doubles non-beginner clue
	// tertiaries in the Wilderness (tertiaryRules).
	if ctx.InWilderness && jewellery.IsWearingImbuedRingOfWealth(ctx.Player) {
		// Upstream /^clue scroll \((?!beginner\))/i; RE2 has
		// no lookahead, so beginner exclusion rides Accept.
		rules = append(rules, TertiaryChanceRule{
			Pattern: `/^clue scroll \(/`, Multiplier: 2,
			Accept: func(e *Entry) bool {
				return !strings.Contains(strings.ToLower(e.Name), "(beginner)")
			},
		})
	}
	if ctx.Emit == nil {
		return rules
	}
	req := &TertiaryChanceEvent{Player: ctx.Player, NPC: ctx.NPC, NpcID: ctx.NpcID}
	ctx.Emit("npc-drops:tertiary-chance", req)
	return append(rules, req.Rules...)
}

// tertiaryMultiplier is the product of matching multiplier
// rules (upstream rulesMultiplier over tertiaryRules).
func tertiaryMultiplier(rules []TertiaryChanceRule, e *Entry) float64 {
	multiplier := 1.0
	for _, rule := range rules {
		if rule.Multiplier > 0 && MatchNamePattern(rule.Pattern, e.Name) &&
			(rule.Accept == nil || rule.Accept(e)) {
			multiplier *= rule.Multiplier
		}
	}
	return multiplier
}

// tertiaryRuleFor returns the first rule (push order) whose
// pattern matches the entry's name, or false when none matches.
func tertiaryRuleFor(rules []TertiaryChanceRule, e *Entry) (TertiaryChanceRule, bool) {
	for _, rule := range rules {
		if rule.Multiplier <= 0 && MatchNamePattern(rule.Pattern, e.Name) {
			return rule, true
		}
	}
	return TertiaryChanceRule{}, false
}

// hitRate is an independent 1-in-outOf chance (the hits()
// shape with weight 1: Float64()*outOf < 1). A non-positive
// outOf never hits.
func (r *Roller) hitRate(outOf int) bool {
	if outOf <= 0 {
		return false
	}
	return r.rng().Float64()*float64(outOf) < 1
}
