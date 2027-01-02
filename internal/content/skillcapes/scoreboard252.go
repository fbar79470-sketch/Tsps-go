package skillcapes

// Phase 252 gap fix: skillcape scoreboard.
//
// 99s, capes owned and boosts taken were visible only in
// the skills tab, the bank and the moment of wearing, and
// boosts left no record. ::skillcape /
// skillcape:scoreboard now report the standing anywhere;
// a boost that actually raises a skill counts lifetime
// (a refused boost — below 99, already above 99, or on
// the Hitpoints/Prayer cooldown — counts nothing).
// Read-only otherwise.

import (
	"fmt"
	"sort"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime skillcape totals (Phase 252).
const (
	boostsAttr252    = "skillcapes:boosts"
	lastBoostAttr252 = "skillcapes:last-boost-skill"
)

func attr252(p *game.Player, key string) int {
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

// recordBoost252 counts one boost that raised a skill.
func recordBoost252(p *game.Player, skillKey string) {
	if p == nil {
		return
	}
	p.SetAttribute(boostsAttr252, attr252(p, boostsAttr252)+1)
	p.SetAttribute(lastBoostAttr252, skillKey)
}

// skillcapeScoreboard252 is the scoreboard snapshot:
// lifetime boosts, 99s of the cape skills, maxed
// standing, capes/hoods carried or worn and the worn
// cape's skill. Read-only.
func (s *state) skillcapeScoreboard252(p *game.Player) map[string]any {
	board := map[string]any{
		"boosts": 0, "lastBoostSkill": "",
		"skillsAt99": 0, "skillsTotal": len(capes),
		"maxed": false, "capesHeld": 0, "capeSkillsHeld": 0,
		"hoodsHeld": 0, "maxCapeHeld": false,
		"wornCapeID": -1, "wornSkill": "", "wornMaxCape": false,
		"skills99": []string{},
	}
	if p == nil {
		return board
	}
	board["boosts"] = attr252(p, boostsAttr252)
	if last, ok := p.GetAttribute(lastBoostAttr252).(string); ok {
		board["lastBoostSkill"] = last
	}
	at99 := []string{}
	for i := range capes {
		if baseLevel(p, capes[i].SkillKey) >= maxLevel {
			at99 = append(at99, capes[i].SkillKey)
		}
	}
	sort.Strings(at99)
	board["skillsAt99"] = len(at99)
	board["skills99"] = at99
	board["maxed"] = maxed(p)
	heldSkills := map[string]bool{}
	capesHeld, hoodsHeld := 0, 0
	scan := func(items []game.Item) {
		for _, item := range items {
			if !item.IsValid() {
				continue
			}
			if c := capeByItem[item.ID()]; c != nil {
				capesHeld++
				heldSkills[c.SkillKey] = true
			}
			if hoodIDs[item.ID()] {
				hoodsHeld++
			}
			if isMaxCape(item.ID()) {
				board["maxCapeHeld"] = true
			}
		}
	}
	if inv := p.Inventory(); inv != nil {
		scan(inv.Items())
	}
	if eq := p.Equipment(); eq != nil {
		scan(eq.Items())
	}
	board["capesHeld"] = capesHeld
	board["capeSkillsHeld"] = len(heldSkills)
	board["hoodsHeld"] = hoodsHeld
	if worn := capeSlotID(p); worn > 0 {
		board["wornCapeID"] = worn
		board["wornMaxCape"] = isMaxCape(worn)
		if c := capeByItem[worn]; c != nil {
			board["wornSkill"] = c.SkillKey
		}
	}
	return board
}

// skillcapeScoreboardLine252 renders the scoreboard.
func (s *state) skillcapeScoreboardLine252(p *game.Player) string {
	board := s.skillcapeScoreboard252(p)
	standing := "not maxed"
	if board["maxed"].(bool) {
		standing = "maxed"
	}
	return fmt.Sprintf(
		"Skillcapes: %d/%d skills at 99 (%s), %d cape(s) "+
			"for %d skill(s) carried or worn, %d boost(s) lifetime.",
		board["skillsAt99"], board["skillsTotal"], standing,
		board["capesHeld"], board["capeSkillsHeld"],
		board["boosts"])
}

func (s *state) registerSkillcapeScoreboard252(api *plugins.Api) {
	api.PersistAttribute(boostsAttr252, 0)
	api.PersistAttribute(lastBoostAttr252, "")
	api.RegisterCommand("skillcape",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.skillcapeScoreboardLine252(event.Player))
			return true
		}, game.RightsNone, "Skillcape scoreboard")
	// skillcape:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("skillcape:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.skillcapeScoreboard252(p) {
				req[key] = value
			}
		})
}
