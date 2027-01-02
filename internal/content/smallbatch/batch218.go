package smallbatch

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 218 gap fixes: producers/consumers cores landed
// without.
//
//   - Emote producers: the gravedigger random event did
//     not exist in the event table, so Zombie Walk/Dance
//     could never unlock (batch199.go entry +
//     randomEmoteVarbits217 walk), and Stronghold of
//     Security claims sent the raw emote varbit ids but
//     never emitted emotes:unlock, so the Emotes
//     persistence never recorded Idea/Stamp/Flap/Doh
//     (shortcuts/stronghold.go).
//   - Trouble Brewing joined a team and teleported, but
//     nothing brewed and no game ever ended:
//     trouble-brewing:completed (the pieces-of-eight
//     payer and the Morytania diary listener) had no
//     producer. Joining now starts a game, talking to
//     your team captain brews one rum from a full
//     ingredient set, and Honest Jimmy ends the game.
//   - adminpanel:teleport-destinations had ~20
//     contributors and no asker; ::tele <name> in
//     admincommands now collects the catalogue (map and
//     typed shapes) and teleports to the match.

// Trouble Brewing ingredient set for one brew, matching
// troubleBrewReady195's units.
var troubleIngredients218 = []struct {
	name   string
	amount int
}{
	{"Bitternut", 1},
	{"Sweetgrubs", 1},
	{"Bucket of water", 5},
	{"Coloured water", 3},
	{"Scrapey tree bark", 1},
}

const (
	troubleTeamAttr218  = "trouble-brewing:team"
	troubleBrewsAttr218 = "trouble-brewing:brews"
)

// troubleJoin218 starts a game on a team: brews reset.
// Phase 221: the player registers in the shared team
// score (a rejoin moves the registration).
func troubleJoin218(p *game.Player, team string) {
	if p == nil {
		return
	}
	troubleJoinScore221(troubleInGame218(p), team)
	p.SetAttribute(troubleTeamAttr218, team)
	p.SetAttribute(troubleBrewsAttr218, 0)
}

// troubleInGame218 reports the player's team, "" if none.
func troubleInGame218(p *game.Player) string {
	if p == nil {
		return ""
	}
	team, _ := p.GetAttribute(troubleTeamAttr218).(string)
	return team
}

// troubleHeldNamed218 counts held items by name.
func troubleHeldNamed218(p *game.Player, name string) int {
	if p == nil || p.Inventory() == nil {
		return 0
	}
	total := 0
	for _, item := range p.Inventory().Items() {
		if strings.EqualFold(p.ItemName(item.ID()), name) {
			total += item.Amount()
		}
	}
	return total
}

// troubleBrew218 brews one rum for the player's team
// from a full ingredient set. False outside a game or
// short an ingredient (nothing consumed then).
func troubleBrew218(p *game.Player) bool {
	if troubleInGame218(p) == "" {
		return false
	}
	counts := make([]int, len(troubleIngredients218))
	for i, ingredient := range troubleIngredients218 {
		counts[i] = troubleHeldNamed218(p, ingredient.name)
	}
	if !troubleBrewReady195(counts[0], counts[1],
		counts[2], counts[3], counts[4]) {
		return false
	}
	for _, ingredient := range troubleIngredients218 {
		troubleTake218(p, ingredient.name,
			ingredient.amount)
	}
	p.SetAttribute(troubleBrewsAttr218,
		attrInt194(p, troubleBrewsAttr218)+1)
	// Phase 221: the brew counts for the whole team.
	troubleBrewScore221(troubleInGame218(p))
	return true
}

// troubleTake218 consumes amount of a named item across
// stacks/slots (buckets do not stack, so takeNamed195's
// single-stack check would refuse a full set).
func troubleTake218(p *game.Player, name string, amount int) {
	if p == nil || p.Inventory() == nil {
		return
	}
	for _, item := range p.Inventory().Items() {
		if amount <= 0 {
			break
		}
		if !strings.EqualFold(p.ItemName(item.ID()), name) {
			continue
		}
		take := item.Amount()
		if take > amount {
			take = amount
		}
		p.Inventory().DeleteNumber(item.ID(), take)
		amount -= take
	}
	p.Inventory().RefreshItems()
}

// troubleFinish218 ends the player's game: emits
// trouble-brewing:completed (pieces of eight + diary)
// and clears the team so a second talk cannot pay
// twice. Phase 221: won is the shared team score
// beating the opposing team's (a level score draws);
// the payload carries both scores. Returns the brews
// made, -1 when not in a game.
func troubleFinish218(api *plugins.Api, p *game.Player) int {
	team := troubleInGame218(p)
	if team == "" {
		return -1
	}
	brews := attrInt194(p, troubleBrewsAttr218)
	own, opposing := troubleFinishScore221(team)
	p.SetAttribute(troubleTeamAttr218, "")
	p.SetAttribute(troubleBrewsAttr218, 0)
	if api != nil {
		api.EmitCustomEvent("trouble-brewing:completed",
			map[string]any{
				"player":        p,
				"won":           own > opposing,
				"draw":          own == opposing,
				"brews":         brews,
				"team":          team,
				"teamScore":     own,
				"opposingScore": opposing,
			})
	}
	return brews
}
