package sailing

// Mermaid guides (Mermaid.Charting.js): Dive with a
// mermaid (level 38 and diving gear), answer her riddle
// with item ids (and counts where the riddle asks), and
// she escorts the player to the sea floor: the dive
// charts the spot (175 XP).

import (
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	npcMermaidFirst  = 15155
	mermaidLevel     = 38
	seqMermaidDive   = 13191 // sailing_mermaid_dive
	mermaidDeckReach = 12

	scriptItemSearch    = 750 // item_search
	mermaidMinimapTicks = 1
	mermaidFadeInTicks  = 8
	mermaidChartTicks   = 10
)

var mermaidNames = []string{"Victoria", "Marina", "Selina", "Gloria", "Christina Kebbit-Monkfish"}

var mermaidDivingGear = []int{7534, 7535} // diving apparatus, fishbowl helmet

var mermaidSounds = []int{10797, 10798} // water_splash, human_swimming_loop

var mermaidOrdinals = []string{"first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"}

// mermaidCounts are how many of each answer a riddle
// wants (charting.json mermaid.counts, aligned with
// answers; not in the tables, transcribed here).
var mermaidCounts = map[string][]int{
	"mermaid_guide_strait_of_khazard": {5},
	"mermaid_guide_red_reef":          {10},
	"mermaid_guide_porth_neigwl":      {1, 2, 2, 1},
	"mermaid_guide_gulf_of_kourend":   {2},
	"mermaid_guide_kannski_tides":     {1, 1, 1},
	"mermaid_guide_pearl_bank":        {2, 2},
	"mermaid_guide_aureum_coast":      {1, 1, 2, 1, 1, 1, 1, 1},
	"mermaid_guide_crabclaw_bay":      {1, 3, 1, 1, 1, 1},
}

const (
	mermaidNoGearText    = "You need to be wearing diving equipment to dive with me!"
	mermaidTooLowText    = "I don't think you are practised enough to dive here. I don't want you getting swept away!"
	mermaidTooLowBoxText = "You need a Sailing level of 38 to dive here."
	mermaidPriceText     = "I want something in return if you're going to dive with me..."
	mermaidWrongText     = "I don't think that's right... You should try again."
	mermaidDivedText     = "The mermaid, satisfied with your answer, escorts you to the bottom of the sea. You take some depth readings from your diving equipment and note down the interesting local flora and fauna."
	mermaidDoneText      = "There you go. Hope the dive got you everything you needed!"
)

type mermaidAnswer struct {
	id    int
	count int
}

func (s *shared) registerChartMermaid() {
	for _, name := range mermaidNames {
		s.api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Dive": func(event *plugins.NpcInteractionEvent) bool {
				return s.mermaidDive(event.Player, event.NPC)
			},
			"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
				return s.mermaidTalk(event.Player, event.NPC)
			},
		})
	}
	s.api.OnNpcRoute(s.mermaidWidenRange)
}

// mermaidTaskOf is the task of a mermaid guide: each
// guide NPC works the spots whose guide number matches,
// within 3 of the spot's own tile (Mermaid taskOf).
func (s *shared) mermaidTaskOf(event *plugins.NpcInteractionEvent) *chartSpot {
	guide := event.NpcID - npcMermaidFirst + 1
	at := event.NPC.Location()
	for _, spot := range s.spotsOfType("mermaid_guide") {
		if spot.row == nil || spot.row.Mermaid == nil || spot.row.Mermaid.Guide != guide {
			continue
		}
		if chebyshev(spot.row.Mermaid.At[0], spot.row.Mermaid.At[1], at.X, at.Y) <= 3 {
			return spot
		}
	}
	return nil
}

func mermaidName(npcID int) string {
	index := npcID - npcMermaidFirst
	if index < 0 || index >= len(mermaidNames) {
		return "Mermaid"
	}
	return mermaidNames[index]
}

type mermaidLine struct {
	kind string // npc, player or box
	text string
}

func mermaidSay(p *game.Player, npcID int, lines []mermaidLine, then func()) {
	builder := game.NewDialogueChainBuilder()
	for i, line := range lines {
		switch line.kind {
		case "player":
			builder.Add(game.NewPlayerDialogue(i, line.text))
		case "box":
			builder.Add(game.NewStatementDialogue(i, line.text))
		default:
			builder.Add(game.NewNpcDialogue(i, npcID, line.text).WithSpeakerName(mermaidName(npcID)))
		}
	}
	if then != nil {
		builder.Add(game.NewActionDialogue(len(lines), game.DialogueActionFunc(func() { then() })))
	}
	p.GetDialogueManager().StartDialogues(builder)
}

func mermaidRiddleLines(spot *chartSpot) []mermaidLine {
	lines := make([]mermaidLine, 0, len(spot.row.Mermaid.Riddle))
	for _, line := range spot.row.Mermaid.Riddle {
		lines = append(lines, mermaidLine{text: line})
	}
	return lines
}

func (s *shared) mermaidDive(p *game.Player, npc *game.NPC) bool {
	spot := s.mermaidTaskOf(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: npc.ContentID()})
	if spot == nil {
		return false
	}
	s.leaveHelm(p)
	if sailingLevel(p) < mermaidLevel {
		mermaidSay(p, npc.ContentID(), []mermaidLine{{text: mermaidTooLowText}, {kind: "box", text: mermaidTooLowBoxText}}, nil)
		return true
	}
	for _, gear := range mermaidDivingGear {
		if !p.Equipment().Contains(gear) {
			mermaidSay(p, npc.ContentID(), []mermaidLine{{text: mermaidNoGearText}}, nil)
			return true
		}
	}
	lines := append([]mermaidLine{{text: mermaidPriceText}}, mermaidRiddleLines(spot)...)
	mermaidSay(p, npc.ContentID(), lines, func() {
		s.mermaidAsk(p, npc, spot, nil)
	})
	return true
}

// mermaidIsRight: every answer wanted is answered once,
// by an item id in its accepted set and, where the riddle
// counts, that many (any order).
func mermaidIsRight(spot *chartSpot, given []mermaidAnswer) bool {
	answers := spot.row.Mermaid.Answers
	if len(given) != len(answers) {
		return false
	}
	used := make([]bool, len(given))
	for i, set := range answers {
		matched := false
		for j, answer := range given {
			if used[j] {
				continue
			}
			if len(spot.counts) > 0 && answer.count != spot.counts[i] {
				continue
			}
			for _, id := range set {
				if answer.id == id {
					used[j] = true
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// mermaidAsk puts the riddle's question: the item search
// for an answer, then (where the riddle counts) how many
// of it.
func (s *shared) mermaidAsk(p *game.Player, npc *game.NPC, spot *chartSpot, given []mermaidAnswer) {
	if !p.IsRegistered() {
		return
	}
	answers := spot.row.Mermaid.Answers
	prompt := "Submit your answer to the mermaid's puzzle:"
	if len(answers) != 1 {
		ordinal := "next"
		if len(given) < len(mermaidOrdinals) {
			ordinal = mermaidOrdinals[len(given)]
		}
		prompt = "Submit your " + ordinal + " answer to the mermaid's puzzle:"
	}
	submit := func(answer mermaidAnswer) {
		given = append(append([]mermaidAnswer{}, given...), answer)
		if len(given) < len(answers) {
			s.mermaidAsk(p, npc, spot, given)
			return
		}
		if !mermaidIsRight(spot, given) {
			lines := append([]mermaidLine{{text: mermaidWrongText}}, mermaidRiddleLines(spot)...)
			mermaidSay(p, npc.ContentID(), lines, func() {
				s.mermaidAsk(p, npc, spot, nil)
			})
			return
		}
		s.mermaidEscort(p, npc, spot)
	}
	p.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{
		Execute: func(text string) {
			id, err := strconv.Atoi(text)
			if err != nil {
				return
			}
			if len(spot.counts) == 0 {
				submit(mermaidAnswer{id: id})
				return
			}
			name := p.ItemName(id)
			if name == "" {
				return
			}
			p.SetEnteredAmountAction(&game.EnteredAmountAction{
				AcceptsZero: true,
				Execute: func(count int) {
					submit(mermaidAnswer{id: id, count: count})
				},
			})
			sendClientScript(p, scriptEnterAmountPrompt, game.ClientScriptString(name+": How many should there be?"))
		},
	})
	sendClientScript(p, scriptItemSearch,
		game.ClientScriptString(prompt),
		game.ClientScriptInt(1),
		game.ClientScriptInt(-1),
		game.ClientScriptInt(0))
}

// mermaidEscort: the mermaid dives and takes the player
// with her: the screen fades, the minimap goes dark,
// the box says what happened, and the spot charts.
func (s *shared) mermaidEscort(p *game.Player, npc *game.NPC, spot *chartSpot) {
	s.leaveHelm(p)
	npc.PerformAnimation(seqMermaidDive, 0)
	for _, sound := range mermaidSounds {
		playSound(p, sound, 0)
	}
	s.fade(p, true, fadeCycles, false)
	game.SendStatementDialogue(p, mermaidDivedText, false)
	s.chartLater(mermaidMinimapTicks, func() {
		sendVarbit(p, varbitMinimapState, 2)
	})
	s.chartLater(mermaidFadeInTicks, func() {
		s.fade(p, false, fadeCycles, true)
	})
	s.chartLater(mermaidChartTicks, func() {
		closeSubInterface(p, overlayAtmosphereUID)
		s.completeChart(p, spot, []string{})
		mermaidSay(p, npc.ContentID(), []mermaidLine{{kind: "box", text: mermaidDivedText}, {text: mermaidDoneText}}, nil)
	})
}

func (s *shared) mermaidTalk(p *game.Player, npc *game.NPC) bool {
	if npc.ContentID() < npcMermaidFirst || npc.ContentID() >= npcMermaidFirst+len(mermaidNames) {
		return false
	}
	npcID := npc.ContentID()
	s.leaveHelm(p)
	mermaidSay(p, npcID, []mermaidLine{{text: "Hello, land dweller."}, {kind: "player", text: "Hello, sea dweller."}}, func() {
		s.api.SendMultiChatboxPrompt(p, "Select an option",
			"What are you doing here?", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
				mermaidSay(p, npcID, []mermaidLine{
					{kind: "player", text: "What are you doing here?"},
					{text: "The sea has been getting quite busy all of a sudden. I surfaced to see what the fuss was about and found that lots of you seem interested in diving down to the sea floor."},
					{text: "I'm offering my services as a guide, for a price. The price in this case, is knowledge!"},
					{kind: "player", text: "Interesting... It might be good to add some data about the depth of the sea to my charts."},
				}, nil)
			}),
			"Can I dive to the sea floor with you?", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
				mermaidSay(p, npcID, []mermaidLine{{kind: "player", text: "Can I dive to the sea floor with you?"}}, func() {
					s.mermaidDive(p, npc)
				})
			}),
			"Goodbye.", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
				mermaidSay(p, npcID, []mermaidLine{{kind: "player", text: "Goodbye."}, {text: "Goodbye, land dweller."}}, nil)
			}),
		)
	})
	return true
}

// mermaidWidenRange: the mermaids swim by the shore;
// from a deck they're used across the water.
func (s *shared) mermaidWidenRange(event *plugins.NpcRouteEvent) {
	if event.NpcID < npcMermaidFirst || event.NpcID >= npcMermaidFirst+len(mermaidNames) {
		return
	}
	if manager := s.boatManager(); manager == nil || manager.GetBoatAboard(&event.Player.Mobile) == nil {
		return
	}
	event.Range = mermaidDeckReach
}
