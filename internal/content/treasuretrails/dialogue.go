package treasuretrails

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Dialogue.TreasureTrails.js: transcript capture through
// npc-dialogue:start (exact + select), spoken-line/message/
// branch extraction, and chain playback.

type spokenLine struct {
	npc    string
	player string
	isNPC  bool
}

func (s *state) transcript(p *game.Player, npc *game.NPC, npcID int, variant string) []definition.DialogueStep {
	var found []definition.DialogueStep
	req := &game.StartNamedRequest{
		Player: p, NPC: npc, NPCID: npcID, HasNPCID: true,
		Variant: variant, HasVariant: true, Exact: true,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			found = steps
			return nil
		},
	}
	if npc != nil {
		req.DefinitionName = s.npcName(npcID)
	} else if s.defs != nil {
		if def := s.defs.GetNpc(npcID); def != nil {
			req.DefinitionName = def.Name
		}
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
	if len(found) == 0 {
		return nil
	}
	return found
}

func (s *state) firstTranscript(p *game.Player, npc *game.NPC, npcID int, variants []string) []definition.DialogueStep {
	for _, variant := range variants {
		if steps := s.transcript(p, npc, npcID, variant); steps != nil {
			return steps
		}
	}
	return nil
}

var againSuffixes = []string{"when-talked-to-again", "when-spoken-to-again", "talking-again",
	"spoken-to-again", "talked-to-again", "talked-to-when-talked-to-again",
	"speaking-to-him-again-with-the-challenge-scroll-in-the-inventory", "answering-the-clue", "solving-the-challenge"}

func (s *state) againTranscript(p *game.Player, npc *game.NPC, npcID int, tierName string) []definition.DialogueStep {
	var variants []string
	for _, suffix := range againSuffixes {
		variants = append(variants, "treasure-trails-"+tierName+"-"+suffix)
	}
	return s.firstTranscript(p, npc, npcID, variants)
}

var puzzleHoldingSuffixes = []string{"while-holding-the-puzzle-box", "when-holding-the-puzzle-box",
	"talking-again-while-holding-the-puzzle-box", "while-holding-the-light-or-puzzle-box",
	"talking-while-holding-the-light-or-puzzle-box", "while-holding-the-light-puzzle-box",
	"talking-again", "with-inventory-space-available-talking-again"}

func (s *state) puzzleTranscript(p *game.Player, npc *game.NPC, npcID int, tierName string, solved bool) []definition.DialogueStep {
	having := "without-having"
	if solved {
		having = "having"
	}
	if own := s.firstTranscript(p, npc, npcID, []string{
		"treasure-trails-" + tierName + "-when-talked-to-" + having + "-solved-the-puzzle-box",
		"treasure-trails-" + tierName + "-if-talked-to-" + having + "-solved-the-puzzle-box",
	}); own != nil {
		return own
	}
	var variants []string
	for _, suffix := range puzzleHoldingSuffixes {
		variants = append(variants, "treasure-trails-"+tierName+"-"+suffix)
	}
	variants = append(variants, "treasure-trails-talking-again-while-holding-the-light-or-puzzle-box",
		"treasure-trails-talking-again")
	holding := s.firstTranscript(p, npc, npcID, variants)
	return branchSteps(holding, func(text string) bool {
		return strings.Contains(strings.ToLower(text), "solved") &&
			regexp.MustCompile(`(?i)\bnot\b`).MatchString(text) != solved
	})
}

func branchSteps(steps []definition.DialogueStep, test func(string) bool) []definition.DialogueStep {
	for _, step := range steps {
		if step.Type == "condition" && test(step.Text) {
			return step.Steps
		}
	}
	return nil
}

func wrongBranch(steps []definition.DialogueStep) []definition.DialogueStep {
	return branchSteps(steps, func(text string) bool {
		lower := strings.ToLower(text)
		return strings.Contains(lower, "wrong") || strings.Contains(lower, "incorrect")
	})
}

func correctBranch(steps []definition.DialogueStep) []definition.DialogueStep {
	return branchSteps(steps, func(text string) bool {
		lower := strings.ToLower(text)
		return strings.Contains(lower, "correct") && !strings.Contains(lower, "incorrect")
	})
}

// lines: spoken lines up to the first action/message/condition/end.
func (s *state) lines(steps []definition.DialogueStep, npcName string) []spokenLine {
	var spoken []spokenLine
	for _, step := range steps {
		switch {
		case step.HasNPC:
			spoken = append(spoken, spokenLine{npc: step.NPCText, isNPC: true})
		case step.HasPlayer:
			spoken = append(spoken, spokenLine{player: step.PlayerText})
		case step.Type == "line" && step.HasText:
			if strings.EqualFold(step.Speaker, "player") {
				spoken = append(spoken, spokenLine{player: step.Text})
			} else if step.Speaker == "" || npcName == "" || step.Speaker == npcName {
				spoken = append(spoken, spokenLine{npc: step.Text, isNPC: true})
			} else {
				return spoken
			}
		case step.Type == "random" && len(step.Options) > 0:
			option := step.Options[s.pickIndex(len(step.Options))]
			spoken = append(spoken, s.lines(option.Steps, npcName)...)
			return spoken
		default:
			return spoken
		}
	}
	return spoken
}

// speech: hand-over lines around receive action/message.
func (s *state) speech(steps []definition.DialogueStep) []spokenLine {
	var spoken []spokenLine
	for _, step := range steps {
		switch {
		case step.HasNPC:
			spoken = append(spoken, spokenLine{npc: step.NPCText, isNPC: true})
		case step.HasPlayer:
			spoken = append(spoken, spokenLine{player: step.PlayerText})
		case step.Type == "line" && step.HasText:
			spoken = append(spoken, spokenLine{npc: step.Text, isNPC: true})
		case step.Type == "random" && len(step.Options) > 0:
			option := step.Options[s.pickIndex(len(step.Options))]
			spoken = append(spoken, s.lines(option.Steps, "")...)
		case step.Type != "action" && step.Type != "message":
			return spoken
		}
	}
	return spoken
}

var messageChoiceRe = regexp.MustCompile(`\[([^/\]]+)/([^\]]+)\]`)

func messageText(steps []definition.DialogueStep, casket bool) string {
	for _, step := range steps {
		if step.Type == "message" && step.HasText {
			return messageChoiceRe.ReplaceAllStringFunc(step.Text, func(m string) string {
				parts := messageChoiceRe.FindStringSubmatch(m)
				if casket {
					return parts[2]
				}
				return parts[1]
			})
		}
		if step.Type == "condition" {
			lower := strings.ToLower(step.Text)
			if strings.Contains(lower, "casket") {
				if !casket {
					continue
				}
			} else if strings.Contains(lower, "clue scroll") && casket {
				continue
			}
		}
		if nested := messageText(step.Steps, casket); nested != "" {
			return nested
		}
		for _, option := range step.Options {
			if nested := messageText(option.Steps, casket); nested != "" {
				return nested
			}
		}
	}
	return ""
}

var playerNameRe = regexp.MustCompile(`(?i)\[(?:player name|playername|player|Fremennik name)(\.?)\]|<player name>`)

func named(text string, p *game.Player) string {
	name := p.GetDisplayName()
	if name == "" {
		return text
	}
	return playerNameRe.ReplaceAllStringFunc(text, func(m string) string {
		parts := playerNameRe.FindStringSubmatch(m)
		return name + parts[1]
	})
}

func (s *state) play(p *game.Player, npcID int, spoken []spokenLine, onEnd func()) {
	if len(spoken) == 0 {
		if onEnd != nil {
			onEnd()
		}
		return
	}
	chain := game.NewDialogueChainBuilder()
	for i, line := range spoken {
		if line.isNPC {
			chain.Add(game.NewNpcDialogue(i, npcID, named(line.npc, p)))
		} else {
			chain.Add(game.NewPlayerDialogue(i, named(line.player, p)))
		}
	}
	if onEnd != nil {
		chain.Add(game.NewActionDialogue(len(spoken), game.DialogueActionFunc(onEnd)))
	}
	chain.Add(game.NewEndDialogue(len(spoken) + 1))
	p.GetDialogueManager().StartDialogues(chain)
}

func (s *state) playHandOver(p *game.Player, npcID int, before []spokenLine, give func(), itemID int, text string, after []spokenLine) {
	chain := game.NewDialogueChainBuilder()
	index := 0
	say := func(line spokenLine) {
		if line.isNPC {
			chain.Add(game.NewNpcDialogue(index, npcID, named(line.npc, p)))
		} else {
			chain.Add(game.NewPlayerDialogue(index, named(line.player, p)))
		}
		index++
	}
	for _, line := range before {
		say(line)
	}
	chain.Add(game.NewActionDialogue(index, game.DialogueActionFunc(give)))
	index++
	chain.Add(game.NewItemStatementDialogue(index, itemID, text))
	index++
	for _, line := range after {
		say(line)
	}
	chain.Add(game.NewEndDialogue(index))
	p.GetDialogueManager().StartDialogues(chain)
}

func mesbox(p *game.Player, text string) {
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, text))
	chain.Add(game.NewEndDialogue(1))
	p.GetDialogueManager().StartDialogues(chain)
}

func itemBox(p *game.Player, itemID int, text string) {
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewItemStatementDialogue(0, itemID, text))
	chain.Add(game.NewEndDialogue(1))
	p.GetDialogueManager().StartDialogues(chain)
}

func (s *state) npcName(npcID int) string {
	if s.defs != nil {
		if def := s.defs.GetNpc(npcID); def != nil {
			return def.Name
		}
	}
	return ""
}

func (s *state) itemName(itemID int) string {
	if s.defs != nil {
		if def := s.defs.GetItem(itemID); def != nil {
			return def.Name
		}
	}
	return ""
}
