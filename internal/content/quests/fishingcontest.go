package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Fishing Contest (FishingContest.Quest.js, 721 lines,
// members). Words come from the "Fishing Contest" transcript
// page. Austri and Vestri are not in the dialogue index, so
// their start/hand-in transcripts are replayed from an
// interaction; Bonzo is claimed with a name-specific hook so
// the Farming plugin's generic gardener handler can never
// swallow his Talk-to. The rest of the contest is owned
// here too: the wall pipe (route override — a wall loc the
// generic walk-to cannot reach), the red vine worms, the
// Hemenster contest spots (rod + red vine worms; raw
// sardine at the willow spot, raw giant carp by the pipes
// once the garlic has moved the Sinister Stranger) and the
// tunnel stairs, which only the completed quest unlocks.
//
// Stages (varp 11): 1 started, 2 competing, 3 garlic moved
// the stranger, 4 won, 5 complete. The 2,437.5 Fishing XP
// reward lands as 2,437 whole XP (Go stores whole XP).

const (
	fishingContestVarp      = 11
	fishingStageStarted     = 1
	fishingStageCompeting   = 2
	fishingStageGarlic      = 3
	fishingStageWon         = 4
	fishingStageComplete    = 5
	fishingContestLevel     = 10
	fishingEntryFee         = 5
	fishingRodPrice         = 5
	fishingCastTicks        = 3
	fishingAnimation        = 622
	fishingContestPage      = "Fishing Contest"
	fishingStartHook        = "quest:fishing-contest:start"
	fishingCompleteActionID = "VGuVO2"
	fishingTrophyMessageID  = "jUkdtL"
	fishingPassMessageID    = "DMXLo9"
	fishingMoveSpotActionID = "zhYIEx"
	fishingRegularHandover  = "S6F2P5"
	fishingRodPurchaseID    = "qkk2D3"
	fishingGateAttr         = "fishing-contest:gate-pass-shown"
	fishingGarlicAttr       = "fishing-contest:garlic-in-pipe"
	fishingRoundAttr        = "fishing-contest:round"
	fishingRoundEndedMsg    = "Your fishing round has ended. Use Bonzo's Pay option to start another round."
)

const (
	austriNPCID           = 4077
	vestriNPCID           = 4078
	bonzoNPCID            = 4069
	morrisNPCID           = 4072
	sinisterStrangerNPCID = 4070
	sinisterStranger2NPC  = 4071
	bigDaveNPCID          = 4073
	joshuaNPCID           = 4074
	grandpaJackNPCID      = 4075
	willowSpotNPCID       = 4079
	pipeSpotNPCID         = 4080
	bigDaveSpotNPCID      = 4081
	joshuaSpotNPCID       = 4082
)

const (
	redVineWormItemID    = 25
	fishingTrophyItemID  = 26
	fishingPassItemID    = 27
	fishingRodItemID     = 307
	giantCarpItemID      = 337
	rawGiantCarpItemID   = 338
	pearlFishingRodItem  = 22846
	wallPipeObjectID     = 41
	hemensterGateObject  = 47
	hemensterGateObject2 = 48
	fishingPipeApproachX = 2639
	fishingPipeApproachY = 3446
)

var fishingMorrisPassIDs = map[string]bool{"O2HuL5": true, "VItnPp": true}

var (
	fishingNeedPassPattern = regexp.MustCompile(`(?i)need another competition pass`)
	fishingEnterPattern    = regexp.MustCompile(`(?i)enter the competition`)
	fishingBigFishPattern  = regexp.MustCompile(`(?i)big fish`)
	fishingGateTiles       = map[int]game.Location{
		hemensterGateObject:  {X: 2642, Y: 3442, Z: 0},
		hemensterGateObject2: {X: 2642, Y: 3441, Z: 0},
	}
)

// fishingRound is one contest round; it persists as a
// packed int attribute (generation invalidates queued
// casts), the upstream object flattened.
type fishingRound struct {
	generation int
	catches    int
	sardines   int
	carps      int
	closed     bool
}

func (r fishingRound) pack() int {
	closed := 0
	if r.closed {
		closed = 1
	}
	return (((r.generation*10+r.catches)*10+r.sardines)*10+r.carps)*2 + closed
}

func fishingUnpackRound(value int) fishingRound {
	if value <= 0 {
		return fishingRound{}
	}
	closed := value%2 == 1
	value /= 2
	carps := value % 10
	value /= 10
	sardines := value % 10
	value /= 10
	catches := value % 10
	generation := value / 10
	return fishingRound{generation, catches, sardines, carps, closed}
}

type fishingContest struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func fishingIsDwarf(npcID int) bool { return npcID == austriNPCID || npcID == vestriNPCID }

func fishingInHemenster(at game.Location) bool {
	return at.Z == 0 && at.X >= 2620 && at.X <= 2650 && at.Y >= 3410 && at.Y <= 3450
}

func fishingInMcGruborsWood(at game.Location) bool {
	return at.Z == 0 && at.X >= 2625 && at.X <= 2640 && at.Y >= 3488 && at.Y <= 3508
}

// fishingIsTunnelStairs reports the White Wolf tunnel
// stairs on either entrance (surface and underground).
func fishingIsTunnelStairs(at game.Location) bool {
	if at.Z != 0 || at.X < 2817 || at.X > 2881 {
		return false
	}
	if at.X > 2824 && at.X < 2873 {
		return false
	}
	return (at.Y >= 3480 && at.Y <= 3487) || (at.Y >= 9878 && at.Y <= 9885)
}

func (f *fishingContest) round(p *game.Player) fishingRound {
	return fishingUnpackRound(attrInt(p.GetAttribute(fishingRoundAttr)))
}

func (f *fishingContest) saveRound(p *game.Player, state fishingRound) {
	p.SetAttribute(fishingRoundAttr, state.pack())
}

func (f *fishingContest) restartRound(p *game.Player) {
	previous := f.round(p)
	f.saveRound(p, fishingRound{generation: previous.generation + 1})
}

func fishingContestJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= fishingStageComplete:
		return []string{
			"<str>I won the Hemenster Fishing Contest.</str>",
			"<str>The dwarves let me use their tunnel.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= fishingStageWon:
		return []string{
			"I won the contest and should take the <col=800000>trophy</col>",
			"back to Austri or Vestri at White Wolf Mountain.",
		}
	case stage >= fishingStageGarlic:
		return []string{
			"The sinister stranger moved away from the pipes.",
			"I should use <col=800000>red vine worms</col> at the pipe fishing spot.",
		}
	case stage >= fishingStageCompeting:
		return []string{
			"I am competing at Hemenster.",
			"The sinister stranger still holds the spot by the pipes.",
		}
	case stage >= fishingStageStarted:
		return []string{
			"The dwarves gave me a <col=800000>Fishing pass</col>.",
			"I must win the contest at <col=800000>Hemenster</col>.",
		}
	}
	return []string{"I can start this quest by talking to <col=800000>Austri</col> or <col=800000>Vestri</col> by the tunnel entrances of <col=800000>White Wolf Mountain</col>."}
}

func fishingContestReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillFishing, 2437)
	}
}

func fishingLevel(p *game.Player) int {
	return p.Skills().CurrentLevel(game.SkillFishing)
}

func fishingHasRodInInventory(p *game.Player) bool {
	return p81Has(p, fishingRodItemID, 1) || p81Has(p, pearlFishingRodItem, 1)
}

func fishingHasRod(p *game.Player) bool {
	if fishingHasRodInInventory(p) {
		return true
	}
	eq := p.Equipment()
	return eq != nil && (eq.Contains(fishingRodItemID) || eq.Contains(pearlFishingRodItem))
}

func (f *fishingContest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := f.quest.GetStage(ctx.Player)
	switch ctx.NpcID {
	case bonzoNPCID:
		switch {
		case stage < fishingStageStarted:
			return p81Variant(fishingContestPage, "the-contest-fishing-before-entering-the-competition")
		case stage >= fishingStageWon:
			return p81Variant(fishingContestPage, "the-contest-talking-to-bonzo-after-winning")
		case stage >= fishingStageCompeting:
			return p81Variant(fishingContestPage, "the-contest-speaking-to-bonzo-after-catching-a-fish")
		}
		return p81Variant(fishingContestPage, "the-contest-speaking-to-bonzo")
	case morrisNPCID:
		if !p81Has(ctx.Player, fishingPassItemID, 1) {
			return p81Variant("Morris", "standard-dialogue-entering-the-gate")
		}
		return p81Variant(fishingContestPage, "entering-the-competition-talking-to-morris")
	case sinisterStrangerNPCID, sinisterStranger2NPC:
		return p81Variant(fishingContestPage, "speaking-to-the-other-contestants-sinister-stranger")
	case bigDaveNPCID:
		return p81Variant(fishingContestPage, "speaking-to-the-other-contestants-big-dave")
	case joshuaNPCID:
		return p81Variant(fishingContestPage, "speaking-to-the-other-contestants-joshua")
	case grandpaJackNPCID:
		return p81Variant(fishingContestPage, "speaking-to-grandpa-jack")
	}
	return nil
}

func (f *fishingContest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	switch event.NpcID {
	case bonzoNPCID, morrisNPCID, sinisterStrangerNPCID, sinisterStranger2NPC,
		bigDaveNPCID, joshuaNPCID, grandpaJackNPCID:
	default:
		if !fishingIsDwarf(event.NpcID) {
			return nil
		}
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	stage := f.quest.GetStage(p)
	switch {
	case strings.Contains(value, "quest speedrunning world"):
		return p81Answer(false)
	case strings.Contains(value, "does not meet the requirements to begin fishing contest"):
		return p81Answer(fishingLevel(p) < fishingContestLevel)
	case strings.Contains(value, "garlic was placed in the pipes"):
		return p81Answer(p81Flag(p, fishingGarlicAttr) || stage >= fishingStageGarlic)
	case strings.Contains(value, "regular fish"):
		return p81Answer(p81Has(p, rawSardineItemID, 1))
	case strings.Contains(value, "giant carp"):
		return p81Answer(p81Has(p, rawGiantCarpItemID, 1) || p81Has(p, giantCarpItemID, 1))
	case strings.Contains(value, "fishing trophy has been lost"):
		return p81Answer(!f.quest.IsComplete(p) && !p81Has(p, fishingTrophyItemID, 1))
	case strings.Contains(value, "fishing rod in their inventory"):
		return p81Answer(fishingHasRodInInventory(p))
	case strings.Contains(value, "insufficient coins"):
		return p81Answer(p.Inventory().GetAmount(coinsItemID) < fishingRodPrice)
	case strings.Contains(value, "insufficient inventory space"):
		return p81Answer(p.Inventory().IsFull())
	}
	return nil
}

func (f *fishingContest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !fishingIsDwarf(event.NPCID) || event.Hook != fishingStartHook {
		return
	}
	if f.quest.GetStage(event.Player) < fishingStageStarted {
		f.quest.SetStage(event.Player, fishingStageStarted)
	}
}

func (f *fishingContest) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Vestri/Austri replace a lost pass.
	if fishingIsDwarf(event.NPCID) && fishingNeedPassPattern.MatchString(event.Option) {
		if !p81Has(p, fishingPassItemID, 1) {
			p81Give(p, fishingPassItemID, 1)
		}
		return
	}
	// Bonzo's entry option takes the fee.
	if event.NPCID == bonzoNPCID && fishingEnterPattern.MatchString(event.Option) {
		if f.quest.GetStage(p) >= fishingStageCompeting {
			return
		}
		if f.chargeEntryFee(p) {
			p.SendMessage("You pay Bonzo 5 coins to enter the competition.")
		}
	}
}

// chargeEntryFee charges Bonzo's entrance fee once; false
// when the player cannot pay.
func (f *fishingContest) chargeEntryFee(p *game.Player) bool {
	if f.quest.GetStage(p) >= fishingStageCompeting {
		return true
	}
	if p.Inventory().GetAmount(coinsItemID) < fishingEntryFee {
		p.SendMessage("You need 5 coins to enter the competition.")
		return false
	}
	p81Delete(p, coinsItemID, fishingEntryFee)
	f.restartRound(p)
	f.quest.SetStage(p, fishingStageCompeting)
	return true
}

// fishingEnterContestBranch narrows Bonzo's talk to the
// "I'll enter the competition please." branch.
func fishingEnterContestBranch(steps []definition.DialogueStep) []definition.DialogueStep {
	for _, step := range steps {
		if step.Type != "choice" {
			continue
		}
		for _, option := range step.Options {
			if fishingEnterPattern.MatchString(option.Text) {
				return option.Steps
			}
		}
	}
	return steps
}

// fishingWithoutWinningOption drops the "big fish" choice
// when the player carries no carp.
func fishingWithoutWinningOption(p *game.Player) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		if p81Has(p, rawGiantCarpItemID, 1) || p81Has(p, giantCarpItemID, 1) {
			return steps
		}
		out := steps[:0:0]
		for _, step := range steps {
			if step.Type == "choice" {
				winning := false
				for _, option := range step.Options {
					if fishingBigFishPattern.MatchString(option.Text) {
						winning = true
					}
				}
				if winning {
					continue
				}
			}
			out = append(out, step)
		}
		return out
	}
}

func (f *fishingContest) handleBonzoPay(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	stage := f.quest.GetStage(p)
	switch {
	case stage < fishingStageStarted:
		f.rt.startTranscript(p, bonzoNPCID, fishingContestPage,
			"the-contest-fishing-before-entering-the-competition", event.NPC)
	case stage >= fishingStageCompeting:
		if stage < fishingStageWon && f.round(p).closed {
			f.restartRound(p)
		}
		if stage < fishingStageGarlic && p81Flag(p, fishingGarlicAttr) {
			f.rt.startTranscriptSelect(p, bonzoNPCID, fishingContestPage,
				"the-contest-speaking-to-bonzo", event.NPC, fishingEnterContestBranch)
			return true
		}
		f.rt.startTranscript(p, bonzoNPCID, fishingContestPage,
			"the-contest-speaking-to-bonzo-trying-to-pay-bonzo-during-the-competition", event.NPC)
	default:
		if !f.chargeEntryFee(p) {
			return true
		}
		p.SendMessage("You pay Bonzo 5 coins to enter the competition.")
		f.rt.startTranscriptSelect(p, bonzoNPCID, fishingContestPage,
			"the-contest-speaking-to-bonzo", event.NPC, fishingEnterContestBranch)
	}
	return true
}

func (f *fishingContest) handleBonzoTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	stage := f.quest.GetStage(p)
	switch {
	case stage >= fishingStageWon:
		f.rt.startTranscript(p, bonzoNPCID, fishingContestPage,
			"the-contest-talking-to-bonzo-after-winning", event.NPC)
	case stage >= fishingStageCompeting:
		if f.round(p).closed {
			p.SendMessage(fishingRoundEndedMsg)
			return true
		}
		f.rt.startTranscriptSelect(p, bonzoNPCID, fishingContestPage,
			"the-contest-speaking-to-bonzo-after-catching-a-fish", event.NPC,
			fishingWithoutWinningOption(p))
	case stage >= fishingStageStarted:
		f.rt.startTranscript(p, bonzoNPCID, fishingContestPage,
			"the-contest-speaking-to-bonzo", event.NPC)
	default:
		f.rt.startTranscript(p, bonzoNPCID, fishingContestPage,
			"the-contest-fishing-before-entering-the-competition", event.NPC)
	}
	return true
}

func (f *fishingContest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// The pass is handed over inside the start transcript.
	if fishingIsDwarf(event.NPCID) && event.StepID == fishingPassMessageID {
		if !p81Has(p, fishingPassItemID, 1) {
			p81Give(p, fishingPassItemID, 1)
		}
		return
	}
	// Grandpa Jack sells a fishing rod for 5 coins, after
	// the transcript's guards have passed.
	if event.NPCID == grandpaJackNPCID && event.StepID == fishingRodPurchaseID {
		if event.Kind != "" && event.Kind != "message" {
			return
		}
		if p.Inventory().GetAmount(coinsItemID) < fishingRodPrice ||
			fishingHasRodInInventory(p) || p.Inventory().IsFull() {
			return
		}
		p81Delete(p, coinsItemID, fishingRodPrice)
		p81Give(p, fishingRodItemID, 1)
		return
	}
	if event.NPCID == bonzoNPCID && event.StepID == fishingRegularHandover {
		state := f.round(p)
		stage := f.quest.GetStage(p)
		if state.closed || stage < fishingStageCompeting || stage >= fishingStageWon {
			return
		}
		p81Delete(p, rawSardineItemID, 1)
		state.sardines--
		if state.sardines < 0 {
			state.sardines = 0
		}
		state.closed = true
		state.generation++
		f.saveRound(p, state)
		return
	}
	if event.NPCID == bonzoNPCID && event.StepID == fishingMoveSpotActionID {
		if f.quest.GetStage(p) < fishingStageGarlic {
			f.quest.SetStage(p, fishingStageGarlic)
		}
		return
	}
	if event.NPCID == bonzoNPCID && event.StepID == fishingTrophyMessageID {
		if f.quest.GetStage(p) >= fishingStageWon {
			return
		}
		state := f.round(p)
		state.closed = true
		state.generation++
		f.saveRound(p, state)
		if carps := p.Inventory().GetAmount(rawGiantCarpItemID); carps > 0 {
			p81Delete(p, rawGiantCarpItemID, carps)
		}
		if !p81Has(p, fishingTrophyItemID, 1) {
			p81Give(p, fishingTrophyItemID, 1)
		}
		f.quest.SetStage(p, fishingStageWon)
		return
	}
	if event.NPCID == morrisNPCID && fishingMorrisPassIDs[event.StepID] {
		if p81Has(p, fishingPassItemID, 1) {
			p81SetFlag(p, fishingGateAttr, true)
		}
		return
	}
	if fishingIsDwarf(event.NPCID) && event.StepID == fishingCompleteActionID {
		if f.quest.IsComplete(p) {
			return
		}
		if p81Has(p, fishingTrophyItemID, 1) {
			p81Delete(p, fishingTrophyItemID, 1)
		}
		f.quest.Complete(p, CompleteOptions{})
	}
}

// handleLine: Bonzo replaces a lost trophy.
func (f *fishingContest) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != bonzoNPCID {
		return
	}
	if !strings.Contains(event.Text, "I have a spare") {
		return
	}
	if f.quest.GetStage(event.Player) < fishingStageWon || f.quest.IsComplete(event.Player) {
		return
	}
	if !p81Has(event.Player, fishingTrophyItemID, 1) {
		p81Give(event.Player, fishingTrophyItemID, 1)
	}
}

func (f *fishingContest) digRedVine(p *game.Player) {
	if !p81Has(p, spadeItemID, 1) {
		p.SendMessage("You need a spade to dig up this vine.")
		return
	}
	if p.Inventory().IsFull() && !p81Has(p, redVineWormItemID, 1) {
		p.Inventory().Full()
		return
	}
	p.SendMessage("You dig in amongst the vines.")
	p.SendMessage("You find a red vine worm.")
	p81Give(p, redVineWormItemID, 1)
}

func (f *fishingContest) checkVine(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !fishingInMcGruborsWood(event.Location) {
		return false
	}
	f.digRedVine(event.Player)
	return true
}

func (f *fishingContest) useSpadeOnVine(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || !fishingInMcGruborsWood(event.Location) {
		return false
	}
	f.digRedVine(event.Player)
	return true
}

// routeWallPipe routes every Hemenster wall pipe to the
// walkable tile east of the easternmost pipe.
func (f *fishingContest) routeWallPipe(event *plugins.ObjectRouteEvent) {
	if event == nil || event.ObjectID != wallPipeObjectID {
		return
	}
	at := game.Location{}
	if event.Object != nil {
		at = event.Object.Location()
	}
	if !fishingInHemenster(at) {
		return
	}
	destination := game.Location{X: fishingPipeApproachX, Y: fishingPipeApproachY, Z: at.Z}
	event.Destination = &destination
}

func (f *fishingContest) searchWallPipe(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != wallPipeObjectID ||
		!fishingInHemenster(event.Location) {
		return false
	}
	if p81Flag(event.Player, fishingGarlicAttr) {
		event.Player.SendMessage("I shoved some garlic up here.")
		return true
	}
	f.rt.startTranscript(event.Player, bonzoNPCID, fishingContestPage,
		"the-contest-searching-the-wall-pipe", nil)
	return true
}

func (f *fishingContest) useItemOnWallPipe(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ObjectID != wallPipeObjectID ||
		!fishingInHemenster(event.Location) {
		return
	}
	event.Handled = true
	p := event.Player
	if event.ItemID != garlicItemID {
		f.rt.startTranscript(p, bonzoNPCID, fishingContestPage,
			"the-contest-trying-to-put-anything-but-garlic-into-the-wall-pipe", nil)
		return
	}
	if p81Flag(p, fishingGarlicAttr) {
		p.SendMessage("I shoved some garlic up here.")
		return
	}
	p81Delete(p, garlicItemID, 1)
	p81SetFlag(p, fishingGarlicAttr, true)
	p.SendMessage("You stash the garlic in the pipe.")
	// Paid players see the stranger move now; the entry
	// dialogue covers those who pay after.
	if f.quest.GetStage(p) >= fishingStageCompeting {
		f.quest.SetStage(p, fishingStageGarlic)
	}
}

// finishRound completes the round transaction once, then
// replays only the existing result lines.
func (f *fishingContest) finishRound(p *game.Player, state fishingRound) {
	sardines := state.sardines
	if held := p.Inventory().GetAmount(rawSardineItemID); sardines > held {
		sardines = held
	}
	carps := state.carps
	if held := p.Inventory().GetAmount(rawGiantCarpItemID); carps > held {
		carps = held
	}
	state.closed = true
	state.generation++
	f.saveRound(p, state)
	if sardines > 0 {
		p81Delete(p, rawSardineItemID, sardines)
	}
	if carps > 0 {
		p81Delete(p, rawGiantCarpItemID, carps)
		if !p81Has(p, fishingTrophyItemID, 1) {
			p81Give(p, fishingTrophyItemID, 1)
		}
		f.quest.SetStage(p, fishingStageWon)
	}
	f.rt.startTranscriptSelect(p, bonzoNPCID, fishingContestPage,
		"the-contest-speaking-to-bonzo-after-catching-a-fish", nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			var regular []definition.DialogueStep
			var choices []definition.DialogueOptionStep
			for _, step := range steps {
				if step.ID == "H12Vw3" {
					regular = step.Steps
				}
				if step.Type == "choice" {
					choices = step.Options
				}
			}
			var winning []definition.DialogueStep
			for _, option := range choices {
				if fishingBigFishPattern.MatchString(option.Text) {
					winning = option.Steps
				}
			}
			branch, handoverID := regular, fishingRegularHandover
			if carps > 0 {
				branch, handoverID = winning, "YAG_64"
			}
			handover := -1
			for i, step := range branch {
				if step.ID == handoverID {
					handover = i
					break
				}
			}
			if handover < 0 {
				return nil
			}
			// The transaction already happened: message ids
			// would run it again.
			tail := make([]definition.DialogueStep, 0, len(branch)-handover)
			for _, step := range branch[handover:] {
				step.ID = ""
				tail = append(tail, step)
			}
			return tail
		})
}

// startContestCast is one contest cast: animation now, the
// fish lands a few ticks later.
func (f *fishingContest) startContestCast(p *game.Player, npc *game.NPC, fishID int, caughtLine string) {
	initial := f.round(p)
	if initial.closed {
		return
	}
	switch {
	case fishingLevel(p) < fishingContestLevel:
		p.SendMessage("You need a Fishing level of at least 10 to fish here.")
		return
	case !fishingHasRod(p):
		p.SendMessage("You need a fishing rod to fish here.")
		return
	case !p81Has(p, redVineWormItemID, 1):
		p.SendMessage("You do not have the required bait.")
		return
	case p.Inventory().IsFull():
		p.Inventory().Full()
		return
	}
	spot := p.Location()
	if npc != nil {
		spot = npc.Location()
	}
	p.SendMessage("You begin to fish..")
	p.PerformAnimation(fishingAnimation, 0)
	scheduleLater(f.rt, fishingCastTicks, func() {
		current := f.round(p)
		stage := f.quest.GetStage(p)
		if current.closed || current.generation != initial.generation ||
			stage >= fishingStageWon || stage < fishingStageCompeting {
			return
		}
		if !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			return
		}
		if !p.Location().IsWithinDistance(spot, 2) {
			return
		}
		if !p81Has(p, redVineWormItemID, 1) {
			return
		}
		if p.Inventory().IsFull() {
			p.Inventory().Full()
			return
		}
		p81Delete(p, redVineWormItemID, 1)
		p81Give(p, fishID, 1)
		state := current
		state.catches++
		if fishID == rawSardineItemID {
			state.sardines++
		}
		if fishID == rawGiantCarpItemID {
			state.carps++
		}
		f.saveRound(p, state)
		p.SendMessage(caughtLine)
		p.PerformAnimation(-1, 0)
		if state.catches == 3 {
			f.finishRound(p, state)
		}
	})
}

// baitHemenster is Bait at a Hemenster contest spot.
func (f *fishingContest) baitHemenster(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	switch event.NpcID {
	case willowSpotNPCID, pipeSpotNPCID, bigDaveSpotNPCID, joshuaSpotNPCID:
	default:
		return false
	}
	p := event.Player
	stage := f.quest.GetStage(p)
	switch {
	case stage >= fishingStageWon:
		p.SendMessage("You have already won the fishing competition! You don't need to catch any more fish here.")
	case stage < fishingStageCompeting:
		f.rt.startTranscript(p, bonzoNPCID, fishingContestPage,
			"the-contest-fishing-before-entering-the-competition", nil)
	case f.round(p).closed:
		p.SendMessage(fishingRoundEndedMsg)
	case event.NpcID == bigDaveSpotNPCID:
		f.rt.startTranscript(p, bigDaveNPCID, fishingContestPage,
			"the-contest-trying-to-fish-in-the-other-spots-big-dave", nil)
	case event.NpcID == joshuaSpotNPCID:
		f.rt.startTranscript(p, joshuaNPCID, fishingContestPage,
			"the-contest-trying-to-fish-in-the-other-spots-joshua", nil)
	case event.NpcID == pipeSpotNPCID && stage < fishingStageGarlic:
		f.rt.startTranscript(p, sinisterStrangerNPCID, fishingContestPage,
			"the-contest-trying-to-fish-in-the-other-spots-sinister-stranger", nil)
	default:
		if event.NpcID == pipeSpotNPCID {
			f.startContestCast(p, event.NPC, rawGiantCarpItemID, "You catch a raw giant carp.")
		} else {
			f.startContestCast(p, event.NPC, rawSardineItemID, "You catch a raw sardine.")
		}
	}
	return true
}

func fishingIsHemensterGate(objectID int, at game.Location) bool {
	tile, ok := fishingGateTiles[objectID]
	return ok && at == tile
}

// routeHemensterGate: talking your way past Morris is what
// the gate asks for; the pass itself opens it.
func (f *fishingContest) routeHemensterGate(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.Object == nil {
		return
	}
	at := event.Object.Location()
	if !fishingIsHemensterGate(event.ObjectID, at) {
		return
	}
	p := event.Player
	if p81Flag(p, fishingGateAttr) || p.Location().X <= at.X {
		return // already shown, or already in the field
	}
	if f.quest.GetStage(p) < fishingStageStarted || !p81Has(p, fishingPassItemID, 1) {
		return
	}
	p81SetFlag(p, fishingGateAttr, true)
	f.rt.startTranscript(p, morrisNPCID, fishingContestPage,
		"entering-the-competition-clicking-on-the-gate", nil)
}

// handleHemensterGateToggle claims the gate only when the
// pass is missing, so the shared door state cannot let the
// player through without one.
func (f *fishingContest) handleHemensterGateToggle(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if !fishingIsHemensterGate(request.ObjectID, request.Location) {
		return
	}
	p := request.Player
	if p81Flag(p, fishingGateAttr) || p.Location().X <= request.Location.X {
		return
	}
	if f.quest.GetStage(p) >= fishingStageStarted && p81Has(p, fishingPassItemID, 1) {
		return
	}
	request.Handled = true
	if f.quest.GetStage(p) < fishingStageStarted {
		p.SendMessage("You need to start the Fishing Contest quest before entering the competition.")
		return
	}
	p.SendMessage("You need a fishing pass to enter the competition.")
}

// blockTunnelClimb: the tunnel is the quest reward.
func (f *fishingContest) blockTunnelClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if f.quest.IsComplete(request.Player) || request.Object == nil {
		return
	}
	if !fishingIsTunnelStairs(request.Object.Location()) {
		return
	}
	request.Handled = true
	request.Player.SendMessage("The dwarves won't let you use the tunnel until you've won the Fishing Contest.")
}

// handleDwarfInteraction replays Austri/Vestri by stage
// (they are not indexed).
func (f *fishingContest) handleDwarfInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !fishingIsDwarf(event.NpcID) {
		return false
	}
	p := event.Player
	stage := f.quest.GetStage(p)
	switch {
	case f.quest.IsComplete(p):
		page := "Vestri"
		if event.NpcID == austriNPCID {
			page = "Austri"
		}
		f.rt.startTranscript(p, event.NpcID, page, "standard-dialogue-after-fishing-contest", event.NPC)
	case stage >= fishingStageWon && p81Has(p, fishingTrophyItemID, 1):
		f.rt.startTranscript(p, event.NpcID, fishingContestPage,
			"returning-to-vestri-or-austri", event.NPC)
	case stage >= fishingStageStarted && !p81Has(p, fishingPassItemID, 1):
		f.rt.startTranscript(p, event.NpcID, fishingContestPage,
			"starting-out-retrieving-another-fishing-pass-from-vestri-or-austri", event.NPC)
	case stage >= fishingStageStarted:
		f.rt.startTranscript(p, event.NpcID, fishingContestPage,
			"starting-out-speaking-to-vestri-or-austri-before-winning", event.NPC)
	default:
		f.rt.startTranscript(p, event.NpcID, fishingContestPage,
			"starting-out-speaking-to-vestri-or-austri-to-start-the-quest", event.NPC)
	}
	return true
}

func registerFishingContest(rt *runtime, api *plugins.Api) *fishingContest {
	f := &fishingContest{rt: rt, api: api}
	f.quest = rt.registerQuest(api, QuestDef{
		Key:             "fishing_contest",
		Name:            "Fishing Contest",
		VarpID:          fishingContestVarp,
		HasVarp:         true,
		StartedValue:    intPtr(fishingStageStarted),
		CompletionValue: intPtr(fishingStageComplete),
		QuestPoints:     1,
		XPRewards:       []XPReward{{SkillID: game.SkillFishing, Amount: 2437, Label: "Fishing"}},
		// The trophy is handed to the dwarves, not kept:
		// show it on the scroll instead of granting another.
		ScrollItemID: intPtr(fishingTrophyItemID),
		OtherRewards: []string{"Access to the White Wolf Mountain tunnel"},
		BuildJournal: fishingContestJournal,
		OnReward:     fishingContestReward,
	})
	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.PersistAttribute(fishingGarlicAttr)
	api.PersistAttribute(fishingRoundAttr, 0)
	api.OnCustomEvent("npc-dialogue:hook", f.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", f.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", f.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", f.handleLine)
	api.OnNpcClick([]int{austriNPCID, vestriNPCID}, 1, f.handleDwarfInteraction)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
		}
	})
	// Specific NPC hooks run before the generic ones
	// (Farming's Pay handler, NpcDialogues Talk-to).
	api.OnNpcInteraction("Bonzo", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.handleBonzoTalk,
		"Pay":     f.handleBonzoPay,
	})
	api.OnNpcInteraction("Fishing spot", map[string]plugins.NpcInteractionHandler{
		"Bait": f.baitHemenster,
	})
	api.OnObjectInteractionNamed("Vine", map[string]plugins.ObjectInteractionHandler{
		"Check": f.checkVine,
	})
	api.OnItemOnObjectNamed("Spade", "Vine", f.useSpadeOnVine, nil)
	api.OnObjectInteractionNamed("Wall Pipe", map[string]plugins.ObjectInteractionHandler{
		"Search": f.searchWallPipe,
	})
	noted := false
	api.OnItemOnObject(f.useItemOnWallPipe, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectRoute(f.routeWallPipe)
	api.OnObjectRoute(f.routeHemensterGate)
	api.OnCustomEvent("door:toggle", f.handleHemensterGateToggle)
	api.OnCustomEvent("ladders:climb", f.blockTunnelClimb)
	return f
}
