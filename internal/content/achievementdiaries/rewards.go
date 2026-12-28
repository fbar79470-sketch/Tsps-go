package achievementdiaries

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// claimableTier: the lowest finished, unclaimed tier whose
// lower tiers are all finished; "" when there is none.
func (s *state) claimableTier(p *game.Player, diary *Diary) string {
	for _, tierName := range Tiers {
		if !s.isTierComplete(p, diary, tierName) {
			return ""
		}
		if !s.isRewardClaimed(p, diary.Key, tierName) {
			return tierName
		}
	}
	return ""
}

// meetsRequirement: an unknown skill name passes, as in TS.
func meetsRequirement(p *game.Player, requirement *Requirement) bool {
	if requirement == nil {
		return true
	}
	for skill := 0; skill < game.SkillCount; skill++ {
		if strings.EqualFold(game.SkillName(skill), requirement.Skill) {
			return p.Skills().CurrentLevel(skill) >= requirement.Level
		}
	}
	return true
}

// grantReward re-validates and hands over the tier's items.
func (s *state) grantReward(p *game.Player, diary *Diary, tierName string, generation int) bool {
	inventory := p.Inventory()
	items := diary.Tiers[tierName].RewardItems
	addable := true
	for _, id := range items {
		if inventory.GetAddableAmount(game.NewItem(id, 1)) < 1 {
			addable = false
		}
	}
	if s.generation(p, diary.Key, tierName) != generation ||
		s.claimableTier(p, diary) != tierName ||
		!meetsRequirement(p, diary.Tiers[tierName].Requirement) ||
		inventory.GetFreeSlots() < len(items) || !addable {
		if inventory.GetFreeSlots() < len(items) {
			p.SendMessage("You need " + itoa(len(items)) + " free inventory spaces to claim your reward.")
		} else {
			p.SendMessage("You can no longer claim this reward.")
		}
		return false
	}
	for _, id := range items {
		inventory.Adds(id, 1)
	}
	s.claimTier(p, diary, tierName)
	return true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	negative := n < 0
	if negative {
		n = -n
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}

func (s *state) claimedHighestTier(p *game.Player, diary *Diary) string {
	for i := len(Tiers) - 1; i >= 0; i-- {
		if s.isRewardClaimed(p, diary.Key, Tiers[i]) {
			return Tiers[i]
		}
	}
	return ""
}

// ownsRewardItem: inventory, equipment, or any bank tab but the
// search tab.
func ownsRewardItem(p *game.Player, itemID int) bool {
	if p.Inventory().Contains(itemID) || p.Equipment().Contains(itemID) {
		return true
	}
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if bank := p.Bank(tab); bank != nil && bank.Contains(itemID) {
			return true
		}
	}
	return false
}

func (s *state) giveAnother(p *game.Player, diary *Diary) bool {
	tierName := s.claimedHighestTier(p, diary)
	if tierName == "" || ownsRewardItem(p, diary.Tiers[tierName].RewardItems[0]) {
		p.SendMessage("You don't need another " + diary.ItemNoun + " right now.")
		return false
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return false
	}
	p.Inventory().Adds(diary.Tiers[tierName].RewardItems[0], 1)
	return true
}

// --- the claim conversation (QuestRuntime.runSteps subset) -------------

type dialogueStep struct {
	speaker     string // "npc", "player", or "" for exec
	lines       []string
	exec        func() bool
	stopOnFalse bool
}

// runSteps is QuestRuntime.runSteps for speak/exec steps (the
// claim conversation needs no options): speak plays its lines
// then continues; exec runs at once, stopOnFalse resets and
// closes on false; the end closes the interface, a terminal
// exec owns its own UI.
func (s *state) runSteps(p *game.Player, npcID int, steps []dialogueStep) {
	if len(steps) == 0 {
		if send := senderOf(p); send != nil {
			send.SendInterfaceRemoval()
		}
		return
	}
	step, rest := steps[0], steps[1:]
	if step.exec != nil {
		if !step.exec() && step.stopOnFalse {
			p.GetDialogueManager().Reset()
			if send := senderOf(p); send != nil {
				send.SendInterfaceRemoval()
			}
			return
		}
		if len(rest) > 0 {
			s.runSteps(p, npcID, rest)
		}
		return
	}
	chain := game.NewDialogueChainBuilder()
	for i, line := range step.lines {
		if step.speaker == "npc" {
			chain.Add(game.NewNpcDialogue(i, npcID, line))
		} else {
			chain.Add(game.NewPlayerDialogue(i, line))
		}
	}
	chain.Add(game.NewActionDialogue(len(step.lines), game.DialogueActionFunc(func() {
		s.runSteps(p, npcID, rest)
	})))
	p.GetDialogueManager().StartDialogues(chain)
}

// talkToRewardNPC is Rewards.talkTo. False falls through to
// the NPC's transcript.
func (s *state) talkToRewardNPC(event *plugins.NpcInteractionEvent) bool {
	t := s.tablesOrNil()
	if t == nil {
		return false
	}
	diary := t.ByNPC[event.DefinitionName]
	if diary == nil {
		return false
	}
	player := event.Player
	tierName := s.claimableTier(player, diary)
	if tierName == "" {
		return false
	}
	tier := diary.Tiers[tierName]
	generation := s.generation(player, diary.Key, tierName)
	if !meetsRequirement(player, tier.Requirement) {
		opening := ""
		for _, step := range tier.Claim {
			if step.Player != nil {
				opening = *step.Player
				break
			}
		}
		steps := []dialogueStep{{speaker: "player", lines: []string{opening}}}
		for _, line := range tier.Requirement.Refusal {
			steps = append(steps, dialogueStep{speaker: "npc", lines: []string{line}})
		}
		npcID := event.NpcID
		steps = append(steps, dialogueStep{exec: func() bool {
			// TS hardcodes the Two-pints page here (Ardougne
			// elite is the only requirement in the data).
			s.emit("npc-dialogue:start", &game.StartNamedRequest{
				Player: player, NPC: event.NPC, NPCID: npcID, HasNPCID: true,
				DefinitionName: "Two-pints", DefinitionID: npcID,
				Variant: "standard-dialogue", VariantPage: "Two-pints",
				HasVariant: true, VariantIsObject: true, Exact: true,
				Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
					if len(steps) > 1 {
						return steps[1:]
					}
					return nil
				},
			})
			return true
		}})
		s.runSteps(player, event.NpcID, steps)
		return true
	}
	if player.Inventory().GetFreeSlots() < len(tier.RewardItems) {
		player.SendMessage("You need " + itoa(len(tier.RewardItems)) +
			" free inventory spaces to claim your reward.")
		return true
	}
	steps := make([]dialogueStep, 0, len(tier.Claim))
	for _, step := range tier.Claim {
		switch {
		case step.Reward:
			steps = append(steps, dialogueStep{
				exec:        func() bool { return s.grantReward(player, diary, tierName, generation) },
				stopOnFalse: true,
			})
		case step.NPC != nil:
			steps = append(steps, dialogueStep{speaker: "npc", lines: []string{*step.NPC}})
		case step.Player != nil:
			steps = append(steps, dialogueStep{speaker: "player", lines: []string{*step.Player}})
		}
	}
	s.runSteps(player, event.NpcID, steps)
	return true
}

var givesYouAnother = regexp.MustCompile(`(?i)gives you (another|some more)`)

// reclaim answers npc-dialogue:action "<NPC> gives you
// another ..." lines (Rewards.reclaim).
func (s *state) reclaim(payload any) {
	kind, _ := payloadString(payload, "Kind")
	text, _ := payloadString(payload, "Text")
	if kind != "message" || !givesYouAnother.MatchString(text) {
		return
	}
	t := s.tablesOrNil()
	if t == nil {
		return
	}
	name, _ := payloadString(payload, "DefinitionName")
	diary := t.ByNPC[name]
	if diary == nil {
		return
	}
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	setPayloadField(payload, "Handled", true)
	if s.giveAnother(player, diary) {
		player.SendMessage(text)
	}
}
