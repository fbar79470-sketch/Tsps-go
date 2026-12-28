package pestcontrol

import (
	"fmt"
	"math"

	"osrs-go-server/internal/game"
)

// Rewards.PestControl.js: interface 243, varp 261 points.
const (
	maxCommendations = 4000
	rewardInterface  = 243
	confirmUID       = (rewardInterface << 16) | 6
	pointsVarp       = 261
	op1Transmit      = 1 << 1
	skillLevelGate   = 25
	voidCombatLevel  = 42
	voidPrayerLevel  = 22
	xpLockedAttr     = "skills:xp-locked"
)

func getPoints(p *game.Player) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(pointsAttr).(type) {
	case int:
		return v
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		return int(v)
	}
	return 0
}

func setPoints(p *game.Player, points int) {
	p.SetAttribute(pointsAttr, max(0, min(maxCommendations, points)))
	p.SendVarp(pointsVarp, getPoints(p))
}

type reward struct {
	points   int
	stat     int // client stat id, -1 when not an XP row
	bonus    float64
	skill    int // pack skill gate, -1 when none
	skillNam string
	voidItem bool
	pack     func(s *state, p *game.Player) [][2]int
}

func noteID(p *game.Player, id int) int {
	if src, ok := p.ItemDefinitions().(game.ItemNoteIDSource); ok && src != nil {
		if note := src.NoteID(id); note > 0 {
			return note
		}
	}
	return id
}

func (s *state) roll(min, max int) int { return s.randInt(min, max) }

var seedTable = []struct{ id, amount, weight int }{
	{5317, 1, 2}, {5316, 1, 2}, {5315, 1, 16}, {5314, 1, 20},
	{5313, 1, 40}, {5312, 1, 60}, {5295, 1, 40}, {5320, 3, 240},
	{5323, 2, 180}, {5100, 2, 200}, {5321, 2, 180},
	{5322, 6, 220}, {5324, 9, 200}, {5319, 11, 200}, {5318, 14, 400},
	{22879, 2, 120}, {22869, 1, 1}, {22871, 1, 1},
}

func (s *state) rollSeed() [2]int {
	total := 0
	for _, row := range seedTable {
		total += row.weight
	}
	pick := s.randFloat() * float64(total)
	for _, row := range seedTable {
		pick -= float64(row.weight)
		if pick < 0 {
			return [2]int{row.id, row.amount}
		}
	}
	last := seedTable[len(seedTable)-1]
	return [2]int{last.id, last.amount}
}

// buildRewards is enum 2285's 32 options in order.
func buildRewards() []reward {
	var rewards []reward
	for _, stat := range []int{0, 2, 1, 4, 6, 3, 5} {
		for _, row := range []struct {
			points int
			bonus  float64
		}{{1, 1}, {10, 1.01}, {100, 1.1}} {
			rewards = append(rewards, reward{stat: stat, points: row.points, bonus: row.bonus, skill: -1})
		}
	}
	rewards = append(rewards,
		reward{points: 30, stat: -1, skill: game.SkillHerblore, skillNam: "Herblore",
			pack: func(s *state, p *game.Player) [][2]int {
				rows := [][2]int{
					{205, s.roll(2, 4)}, {207, s.roll(2, 3)}, {3049, s.roll(1, 4)},
					{209, s.roll(2, 4)}, {211, s.roll(1, 4)}, {213, s.roll(1, 5)},
				}
				for i := range rows {
					rows[i][0] = noteID(p, rows[i][0])
				}
				return rows
			}},
		reward{points: 15, stat: -1, skill: game.SkillMining, skillNam: "Mining",
			pack: func(s *state, p *game.Player) [][2]int {
				return [][2]int{{noteID(p, 453), 25}, {noteID(p, 440), 18}}
			}},
		reward{points: 15, stat: -1, skill: game.SkillFarming, skillNam: "Farming",
			pack: func(s *state, p *game.Player) [][2]int {
				return [][2]int{s.rollSeed(), s.rollSeed(), s.rollSeed()}
			}},
	)
	for _, row := range []struct{ item, points int }{
		{8841, 250}, {8839, 250}, {8840, 250}, {8842, 150},
		{11663, 200}, {11664, 200}, {11665, 200},
	} {
		item := row.item
		rewards = append(rewards, reward{points: row.points, stat: -1, skill: -1, voidItem: true,
			pack: func(s *state, p *game.Player) [][2]int { return [][2]int{{item, 1}} }})
	}
	rewards = append(rewards, reward{points: 10, stat: -1, skill: -1,
		pack: func(s *state, p *game.Player) [][2]int { return [][2]int{{11666, 1}} }})
	return rewards
}

// xpPerPoint: floor(level^2/600) x 35 (Attack/Strength/Defence/
// Hitpoints), x 32 (Ranged/Magic), x 18 (Prayer).
func xpPerPoint(stat, level int) int {
	factor := 35
	if stat == 4 || stat == 6 {
		factor = 32
	} else if stat == 5 {
		factor = 18
	}
	return (level * level / 600) * factor
}

func (s *state) openRewards(p *game.Player) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	p.SendVarp(pointsVarp, getPoints(p))
	snd.SendInterface(rewardInterface)
	snd.SendInterfaceFlagsRange(confirmUID, 0, 31, op1Transmit)
}

func (s *state) rewardRefusal(p *game.Player, r reward) string {
	skills := p.Skills()
	switch {
	case r.stat >= 0:
		if p.GetAttribute(xpLockedAttr) == true {
			return "Unlock experience with ::lockxp before claiming an XP reward."
		}
		if skills.MaxLevel(r.stat) < skillLevelGate {
			return fmt.Sprintf("The Void Knights will not offer training in skills for which you have a level under %d.", skillLevelGate)
		}
		xp := float64(xpPerPoint(r.stat, skills.MaxLevel(r.stat))) * float64(r.points) * r.bonus
		if game.SkillHooks.CanGainExperience != nil {
			if allow, _ := game.SkillHooks.CanGainExperience(p, r.stat, int(xp)); allow != nil && !*allow {
				return "You can't gain experience in that skill right now."
			}
		}
	case r.skill >= 0:
		if skills.CurrentLevel(r.skill) < skillLevelGate {
			return fmt.Sprintf("You need level %d %s to purchase that item.", skillLevelGate, r.skillNam)
		}
	case r.voidItem:
		if skills.MaxLevel(game.SkillPrayer) < voidPrayerLevel {
			return voidRequirementMsg
		}
		for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence,
			game.SkillRanged, game.SkillMagic, game.SkillHitpoints} {
			if skills.MaxLevel(skill) < voidCombatLevel {
				return voidRequirementMsg
			}
		}
	}
	if getPoints(p) < r.points {
		return fmt.Sprintf("You need %d points to claim that reward.", r.points)
	}
	return ""
}

const voidRequirementMsg = "You need level 42 in Attack, Strength, Defence, Ranged, Magic and Hitpoints, and level 22 Prayer, to purchase that item."

func (s *state) claimReward(p *game.Player, option int) bool {
	rewards := buildRewards()
	if option < 0 || option >= len(rewards) {
		return false
	}
	r := rewards[option]
	if problem := s.rewardRefusal(p, r); problem != "" {
		p.SendMessage(problem)
		return false
	}
	if r.stat >= 0 {
		xp := float64(xpPerPoint(r.stat, p.Skills().MaxLevel(r.stat))) * float64(r.points) * r.bonus
		setPoints(p, getPoints(p)-r.points)
		// Engine AddExperience is int-based (tenths truncate).
		p.Skills().AddExperience(r.stat, int(xp))
		return true
	}
	items := r.pack(s, p)
	inv := p.Inventory()
	newSlots := map[int]bool{}
	for _, item := range items {
		stacks := false
		if defs := p.ItemDefinitions(); defs != nil {
			stacks = defs.IsStackable(item[0]) && inv.ContainsNumber(item[0])
		}
		if !stacks {
			newSlots[item[0]] = true
		}
	}
	if inv.GetFreeSlots() < len(newSlots) {
		p.SendMessage("You don't have enough inventory space.")
		return false
	}
	setPoints(p, getPoints(p)-r.points)
	for _, item := range items {
		before := inv.GetAmount(item[0])
		inv.Adds(item[0], item[1])
		if credited := inv.GetAmount(item[0]) - before; credited > 0 {
			s.emitEvent("collection-log:obtain", &CollectionLogObtainEvent{Player: p, ItemID: item[0], Amount: credited})
		}
	}
	return true
}

func (s *state) confirmReward(p *game.Player, slot int) {
	if p == nil || p.GetInterfaceId() != rewardInterface {
		return
	}
	s.claimReward(p, slot)
}
