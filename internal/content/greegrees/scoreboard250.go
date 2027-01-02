package greegrees

// Phase 250 gap fix: Greegrees scoreboard.
//
// Monkey transforms left no record — the current form
// answered only the greegree:form query, and wrenches
// and refused equips were gone without a trace.
// ::greegree / greegree:scoreboard now report the
// standing anywhere; a non-silent transform to a new
// form, a revert, a wrench and a refused equip count
// lifetime (the silent bootstrap re-apply counts
// nothing). Read-only otherwise.

import (
	"fmt"
	"sort"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime greegree totals (Phase 250).
const (
	transformsAttr250 = "greegrees:transforms"
	revertsAttr250    = "greegrees:reverts"
	wrenchesAttr250   = "greegrees:wrenches"
	refusalsAttr250   = "greegrees:equip-refusals"
	lastFormAttr250   = "greegrees:last-form"
)

func attr250(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		if v > 0 {
			return v
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	}
	return 0
}

func bump250(p *game.Player, key string) {
	if p != nil {
		p.SetAttribute(key, attr250(p, key)+1)
	}
}

// recordTransform250 counts one non-silent form change:
// into a new form, or back to human from one.
func recordTransform250(p *game.Player, previous, next form) {
	if p == nil || previous.key == next.key {
		return
	}
	if next.key == "" {
		bump250(p, revertsAttr250)
		return
	}
	bump250(p, transformsAttr250)
	p.SetAttribute(lastFormAttr250, next.key)
}

// greegreeScoreboard250 is the scoreboard snapshot:
// lifetime transforms/reverts/wrenches, the current
// form, and greegrees worn or held. Read-only.
func (g *greegrees) greegreeScoreboard250(p *game.Player) map[string]any {
	board := map[string]any{
		"transforms": 0, "reverts": 0, "wrenches": 0,
		"equipRefusals": 0, "lastForm": "",
		"formsTotal": len(forms), "form": "",
		"transformed": false, "walkOnly": false, "npcID": 0,
		"wornGreegreeID": 0, "wornForm": "",
		"greegreesHeld": 0, "formsHeld": []string{},
		"inTransformZone": false, "inApeAtoll": false,
		"monkeyMadnessII": false, "bootstrapped": false,
	}
	if p == nil {
		return board
	}
	board["transforms"] = attr250(p, transformsAttr250)
	board["reverts"] = attr250(p, revertsAttr250)
	board["wrenches"] = attr250(p, wrenchesAttr250)
	board["equipRefusals"] = attr250(p, refusalsAttr250)
	if last, ok := p.GetAttribute(lastFormAttr250).(string); ok {
		board["lastForm"] = last
	}
	if f, has := g.currentForm(p); has {
		board["form"] = f.key
		board["transformed"] = true
		board["walkOnly"] = f.walkOnly
		board["npcID"] = f.npcID
	}
	if id, worn, hasWorn := g.wornGreegree(p); hasWorn {
		board["wornGreegreeID"] = id
		board["wornForm"] = worn.key
	}
	if inv := p.Inventory(); inv != nil {
		held := []string{}
		total := 0
		for id, f := range forms {
			if n := inv.GetAmount(id); n > 0 {
				total += n
				held = append(held, f.key)
			}
		}
		sort.Strings(held)
		board["greegreesHeld"] = total
		board["formsHeld"] = held
	}
	board["inTransformZone"] = inTransformZone(p.Location())
	board["inApeAtoll"] = inApeAtoll(p.Location())
	board["monkeyMadnessII"] =
		g.questComplete(p, "monkey_madness_ii")
	board["bootstrapped"] = g.bootstrapped[p]
	return board
}

// greegreeScoreboardLine250 renders the scoreboard.
func (g *greegrees) greegreeScoreboardLine250(p *game.Player) string {
	board := g.greegreeScoreboard250(p)
	form, _ := board["form"].(string)
	if form == "" {
		form = "human"
	}
	return fmt.Sprintf(
		"Greegrees: %d transform(s) lifetime, "+
			"%d wrench(es); current form: %s.",
		board["transforms"], board["wrenches"], form)
}

func (g *greegrees) registerGreegreeScoreboard250(api *plugins.Api) {
	for _, key := range []string{
		transformsAttr250, revertsAttr250,
		wrenchesAttr250, refusalsAttr250,
	} {
		api.PersistAttribute(key, 0)
	}
	api.PersistAttribute(lastFormAttr250, "")
	api.RegisterCommand("greegree",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				g.greegreeScoreboardLine250(event.Player))
			return true
		}, game.RightsNone, "Greegrees scoreboard")
	// greegree:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("greegree:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range g.greegreeScoreboard250(p) {
				req[key] = value
			}
		})
}
