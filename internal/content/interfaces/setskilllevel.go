package interfaces

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// SetSkillLevel (SetSkillLevel.plugin.js): on preset
// worlds a Skills-tab click prompts for a level instead of
// opening the guide. Presets (PvP mode) are unported: the
// injected switch defaults disabled, so the click is never
// claimed and the guide opens, as upstream without presets.

// Skills-tab child id (interface 320) -> skill index.
var setLevelSkills = map[int]int{
	1: game.SkillAttack, 2: game.SkillStrength, 3: game.SkillDefence,
	4: game.SkillRanged, 5: game.SkillPrayer, 6: game.SkillMagic,
	7: game.SkillRunecrafting, 8: game.SkillConstruction,
	9: game.SkillHitpoints, 10: game.SkillAgility, 11: game.SkillHerblore,
	12: game.SkillThieving, 13: game.SkillCrafting, 14: game.SkillFletching,
	15: game.SkillSlayer, 16: game.SkillHunter, 17: game.SkillMining,
	18: game.SkillSmithing, 19: game.SkillFishing, 20: game.SkillCooking,
	21: game.SkillFiremaking, 22: game.SkillWoodcutting,
	23: game.SkillFarming, 24: game.SkillSailing,
}

// canSetLevel is Skill.ALLOWED_TO_SET_LEVELS (Skill.ts:86-94).
func canSetLevel(skill int) bool {
	switch skill {
	case game.SkillAttack, game.SkillDefence, game.SkillStrength,
		game.SkillHitpoints, game.SkillRanged, game.SkillPrayer, game.SkillMagic:
		return true
	}
	return false
}

func presetsEnabled() bool {
	shared.mu.Lock()
	fn := shared.presetsEnabled
	shared.mu.Unlock()
	return fn != nil && fn()
}

func isDeveloper(p *game.Player) bool {
	return shared.rightsID(p) == game.RightsDeveloper
}

func setLevelBlockReason(p *game.Player, skill int) string {
	if isDeveloper(p) {
		return ""
	}
	if !canSetLevel(skill) {
		return "Only Developers can set non-combat skill levels."
	}
	if !presetsEnabled() {
		return "Setting skill levels requires enabled presets."
	}
	if equipment := p.Equipment(); equipment != nil {
		for _, slot := range equipment.WornInventorySlots() {
			if slot.Present && slot.ID > 0 {
				return "You must remove all of your gear to set stats."
			}
		}
	}
	shared.mu.Lock()
	wilderness := shared.wilderness
	shared.mu.Unlock()
	if wilderness != nil && wilderness(p.Location()) {
		return "You cannot set stats in the Wilderness."
	}
	if game.InCombat(&p.Mobile) {
		return "You cannot set stats while in combat."
	}
	if p.Busy() {
		return "You cannot set stats while busy."
	}
	return ""
}

func promptForLevel(p *game.Player, skill int) {
	minimum := 1
	if skill == game.SkillHitpoints {
		minimum = 10
	}
	s := senderOf(p)
	if s == nil {
		return
	}
	s.SendInterfaceRemoval()
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) {
			if reason := setLevelBlockReason(p, skill); reason != "" {
				p.SendMessage(reason)
				return
			}
			if amount < minimum || amount > 99 {
				p.SendMessage(fmt.Sprintf("Invalid level. Please enter a level from %d to 99.", minimum))
				return
			}
			if skills := p.Skills(); skills != nil {
				skills.SetLevel(skill, amount)
			}
		},
	})
	s.SendEnterAmountPrompt(fmt.Sprintf("Set %s Level (%d-99)", game.SkillName(skill), minimum))
}

// SetSkillLevelPlugin is SetSkillLevel.plugin.js.
var SetSkillLevelPlugin = plugins.Plugin{
	Name:        "SetSkillLevel",
	Description: "On PvP worlds with presets, clicking a Skills tab stat prompts you to set that skill's level, with checks against gear, combat and the Wilderness.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("skills:stat-clicked", func(payload any) {
			m := payloadMap(payload)
			if m == nil || m["handled"] == true || !presetsEnabled() {
				return
			}
			p := payloadPlayer(payload)
			childID, ok := attrInt(m["childId"])
			if p == nil || !ok {
				return
			}
			skill, ok := setLevelSkills[childID]
			if !ok || (!canSetLevel(skill) && !isDeveloper(p)) {
				return
			}
			m["handled"] = true
			if reason := setLevelBlockReason(p, skill); reason != "" {
				p.SendMessage(reason)
				return
			}
			promptForLevel(p, skill)
		})
	},
}
