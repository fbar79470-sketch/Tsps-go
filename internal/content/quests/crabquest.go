package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Crab Quest (members), ported from CrabQuest.Quest.js
// (~2,138 lines).
//
// Stages are the cache's own (varbit 15842 "crab_main",
// varp 5739 bits 0-5): 0 not started, 5 drank from the
// bottle, 10/15/20 the crab's explanation, 25 gathering
// shells, 30 seven shells handed in, 35/37 gathering the
// flotsam, 40 instrument made, 45 instrument handed in,
// 47 instrument tuned and recruiting, 50 the band is
// complete, 55 dance lesson, 60 ceremony, 63 complete.
//
// Requirements at the start: 40 Sailing, 30 Fishing and
// Pandemonium complete (checked at the bottle / start
// hook; unregistered Pandemonium fails closed).
// Rewards: 1 Quest Point; 10,000 Sailing and 3,000
// Fishing XP; a shell collection.
//
// Gaps / approximations (fail closed, named):
//   - The dream/ceremony private instances (upstream
//     Dream.CrabQuest / Ceremony.CrabQuest) have no Go
//     counterpart yet: drinking from the bottle plays the
//     transcript and sets the stage, but the player stays
//     on the real Dognose Island beach. No boat/teleport
//     headache refusals are enforced. Anti-softlock: the
//     main crab, shells, flotsam and recruit spots are
//     therefore reachable in the real world instead of
//     only inside the instance.
//   - Recruit scenery is not spawned per hiding place.
//     The transcript joined-step actions remain the
//     primary recruiting path; as an anti-softlock
//     deviation, investigating a distinct palm/tree/
//     plant/bush object (or talking to a band/penguin
//     crab) during recruiting also recruits one leader,
//     once per distinct spot/NPC id.
//   - The dance lesson/ceremony choreography, sit-emote
//     waiting, penguin kick projectile and practice
//     rhythm animations are transcript-only; the stage
//     advances on the same dialogue action steps, and
//     talking to the main crab at stage 60 replays the
//     ceremony variant whose completion step completes
//     the quest. The Crab dance emote is not unlocked
//     (upstream gap too).
//   - Shell ground spawns are not placed; shells already
//     carried hand in through the main crab exactly as
//     upstream (bad shells are refused and kept).

const (
	crabPage      = "Crab Quest"
	crabStartHook = "quest:crab-quest:start"

	crabVarp       = 5739
	crabVarbit     = 15842
	crabVarbitName = 15843
	crabVarbitBass = 15887
	crabVarbitNet  = 15888

	crabStageStart       = 5
	crabStageLearn       = 10
	crabStageStory       = 15
	crabStagePlea        = 20
	crabStageShells      = 25
	crabStageInstrument  = 30
	crabStageMaterials   = 35
	crabStageMatReady    = 37
	crabStageMade        = 40
	crabStageRecruiting  = 45
	crabStageTuning      = 47
	crabStageAllLeaders  = 50
	crabStageDanceReady  = 55
	crabStageCeremony    = 60
	crabStageComplete    = 63
	crabLeaderCount      = 11
	crabSixLeaderCount   = 6
	crabShellCount       = 7
	crabSailingReq       = 40
	crabFishingReq       = 30
	crabWoodcuttingReq   = 75
	crabRequirementsText = "You need 40 Sailing, 30 Fishing and to have completed Pandemonium to start this quest."

	crabMainNPC       = 16471
	crabMainRawNPC    = 16469
	crabMainPracNPC   = 16470
	crabMainEndNPC    = 16474
	crabBandNPC       = 16483
	crabShyNPC        = 16484
	crabPenguinNPC    = 16485
	crabFlotsamRawNPC = 16820

	crabPlankItem      = 34584
	crabBarrelItem     = 34585
	crabBowstringItem  = 34586
	crabInstrumentItem = 34587
	crabCollectionItem = 34589
	crabBigNetItem     = 305
	crabLyreItem       = 3689

	crabBottleObj     = 62439
	crabBottlePostObj = 62440
	crabBottleRawObj  = 62438

	crabAttrRecruited  = "quest.crab_quest.recruited"
	crabAttrShells     = "crab-quest:shells-handed-mask"
	crabAttrFloatsam   = "crab-quest:floatsam-caught"
	crabAttrBandDone   = "crab-quest:band-complete"
	crabAttrMade       = "quest.crab_quest.instrument-made"
	crabAttrName       = "quest.crab_quest.instrument-name"
	crabAttrMagicTree  = "quest.crab_quest.magic-tree-met"
	crabAttrDipper     = "quest.crab_quest.dipper-met"
	crabAttrKid        = "quest.crab_quest.kid-crab-met"
	crabAttrShy        = "crab-quest:shy-progress"
	crabAttrSpots      = "crab-quest:recruit-spots"
	crabAttrKicked     = "quest.crab_quest.kicked-penguin"
	crabAttrPlantTalk  = "quest.crab_quest.plant-practice-talked"
	crabAttrInInstance = "crab-quest:in-instance"
)

var (
	crabShellItems    = []int{34575, 34576, 34577, 34578, 34579, 34580, 34581}
	crabBadShellItems = []int{34582, 34583}
	crabMaterialItems = []int{crabPlankItem, crabBarrelItem, crabBowstringItem}
	crabMainNPCIDs    = map[int]bool{
		crabMainNPC: true, crabMainRawNPC: true,
		crabMainPracNPC: true, crabMainEndNPC: true,
	}
	crabNPCIDs = map[int]bool{
		crabMainNPC: true, crabMainRawNPC: true, crabMainPracNPC: true,
		crabMainEndNPC: true, crabBandNPC: true, crabShyNPC: true,
		crabPenguinNPC: true,
	}
	crabFlotsamNPCIDs = map[int]bool{16817: true, 16818: true, 16819: true, crabFlotsamRawNPC: true}
	crabEnchantedLyre = map[int]bool{3690: true, 3691: true, 6125: true, 6126: true, 6127: true}
	// Recruit hiding-place objects (palms, magic tree,
	// trees, plant, bush); see the anti-softlock note.
	crabSpotObjects = map[int]bool{
		62470: true, 62471: true, 62472: true, 62473: true, 62474: true,
		62475: true, 62476: true, 62477: true, 62478: true,
	}
	crabJoinedSteps = map[string]int{
		"5WiO-g": 1 << 0, "OrHsAs": 1 << 1, "uxsvrh": 1 << 2,
		"NQTJwM": 1 << 2, "pyykYg": 1 << 2, "XBEBvy": 1 << 3,
		"XffNTB": 1 << 4, "MVf-5E": 1 << 5, "yUuVKM": 1 << 6,
		"nJXHcW": 1 << 7, "ByoUzK": 1 << 8, "UtfH3c": 1 << 9,
		"beb_BL": 1 << 10,
	}
	crabNameValues = map[string]int{"disaster": 1, "bass": 2, "banjo": 3}
)

type crabQuest struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func (q *crabQuest) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *crabQuest) setStage(p *game.Player, stage int) {
	if q.stage(p) < stage {
		q.quest.SetStage(p, stage)
	}
	q.syncVarbits(p)
}

func crabPopcount(mask int) int {
	n := 0
	for mask != 0 {
		n += mask & 1
		mask >>= 1
	}
	return n
}

func (q *crabQuest) leaderCount(p *game.Player) int {
	if p81Flag(p, crabAttrBandDone) {
		return crabLeaderCount
	}
	return crabPopcount(p81Attr(p, crabAttrRecruited))
}

func (q *crabQuest) handedShellCount(p *game.Player) int {
	return crabPopcount(p81Attr(p, crabAttrShells))
}

func (q *crabQuest) hasAnyShell(p *game.Player) bool {
	for _, id := range append(append([]int{}, crabShellItems...), crabBadShellItems...) {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (q *crabQuest) shellCount(p *game.Player) int {
	n := 0
	for _, id := range crabShellItems {
		if p81Has(p, id, 1) {
			n++
		}
	}
	return n
}

func (q *crabQuest) hasAllMaterials(p *game.Player) bool {
	for _, id := range crabMaterialItems {
		if !p81Has(p, id, 1) {
			return false
		}
	}
	return true
}

func (q *crabQuest) instrumentMade(p *game.Player) bool {
	return p81Flag(p, crabAttrMade) || p81Has(p, crabInstrumentItem, 1)
}

func (q *crabQuest) instrumentName(p *game.Player) string {
	if p == nil {
		return ""
	}
	name, _ := p.GetAttribute(crabAttrName).(string)
	return name
}

func (q *crabQuest) meetsRequirements(p *game.Player) bool {
	return p != nil &&
		p.Skills().MaxLevel(game.SkillSailing) >= crabSailingReq &&
		p.Skills().MaxLevel(game.SkillFishing) >= crabFishingReq &&
		k132aQuestComplete(q.rt, p, "pandemonium")
}

func (q *crabQuest) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(crabVarbitName, crabNameValues[q.instrumentName(p)])
	bass := 0
	if q.stage(p) >= crabStageRecruiting {
		bass = 1
	}
	sender.SendVarbit(crabVarbitBass, bass)
	for i := range crabShellItems {
		v := 0
		if p81Attr(p, crabAttrShells)&(1<<i) != 0 {
			v = 1
		}
		sender.SendVarbit(15844+i, v)
	}
	sender.SendVarbit(15852, p81Attr(p, crabAttrFloatsam))
	recruited := p81Attr(p, crabAttrRecruited)
	for i := 0; i < crabLeaderCount; i++ {
		v := 0
		if recruited&(1<<i) != 0 || p81Flag(p, crabAttrBandDone) {
			v = 1
		}
		sender.SendVarbit(15853+i, v)
		sender.SendVarbit(15869+i, v)
	}
	shy := 0
	if p81Attr(p, crabAttrShy) >= 3 {
		shy = 2
	} else if p81Attr(p, crabAttrShy) >= 1 {
		shy = 1
	}
	sender.SendVarbit(15865, shy)
	kicked := 0
	if p81Flag(p, crabAttrKicked) {
		kicked = 1
	}
	sender.SendVarbit(15867, kicked)
	partial := 0
	if q.leaderCount(p) >= crabSixLeaderCount && q.stage(p) < crabStageComplete {
		partial = 1
	}
	sender.SendVarbit(15881, partial)
}

func (q *crabQuest) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, crabPage, variant, nil)
}

func (q *crabQuest) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= crabStageComplete:
		return []string{
			"<str>I drank from the strange bottle on Dognose Island and met a</str>",
			"<str>crab who wanted to become a ceremonial leader.</str>",
			"<str>I gathered shells, built him an instrument and recruited</str>",
			"<str>eleven crabs for the ceremony.</str>",
			"",
			"<str>The crabs danced and I woke up with a shell collection.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage <= 0:
		return []string{
			"I can start this quest by drinking from the",
			"strange <col=800000>bottle</col> on <col=800000>Dognose Island</col>.",
			"",
			"I need <col=800000>40 Sailing</col> and <col=800000>30 Fishing</col>.",
		}
	}
	lines := []string{
		"I drank from the strange bottle on Dognose Island and met a crab who",
		"wants to be a ceremonial leader at the crab ceremony.",
		"",
	}
	switch {
	case stage < crabStageInstrument:
		lines = append(lines,
			"I should gather seashells from around the island and bring",
			"them to the crab.")
	case stage < crabStageRecruiting:
		lines = append(lines,
			"The crab can't play 7 shells at once, so I agreed to make him",
			"a string instrument from the flotsam on the beach.")
	case stage < crabStageAllLeaders:
		lines = append(lines,
			"The crab is practising his instrument while I recruit more crabs",
			"to become ceremonial leaders.")
	case stage == crabStageAllLeaders:
		lines = append(lines,
			"All eleven ceremonial leaders have gathered on the beach.",
			"I should talk to the crab about the ceremony.")
	default:
		lines = append(lines, "The ceremony is about to begin on the beach.")
	}
	return lines
}

func (q *crabQuest) grantReward(p *game.Player, _ *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillSailing, 10000)
		p.Skills().AddExperiences(game.SkillFishing, 3000)
	}
	p81SetFlag(p, crabAttrInInstance, false)
	q.syncVarbits(p)
}

// handInShells takes every good shell carried that has not
// been handed in yet; bad shells are refused (kept).
func (q *crabQuest) handInShells(p *game.Player) int {
	mask := p81Attr(p, crabAttrShells)
	handed := 0
	for i, id := range crabShellItems {
		if mask&(1<<i) == 0 && p81Has(p, id, 1) {
			p81Delete(p, id, 1)
			mask |= 1 << i
			handed++
		}
	}
	if handed > 0 {
		p.SetAttribute(crabAttrShells, mask)
	}
	if q.handedShellCount(p) >= crabShellCount {
		q.setStage(p, crabStageInstrument)
	} else if handed > 0 && q.stage(p) < crabStageShells {
		q.setStage(p, crabStageShells)
	}
	q.syncVarbits(p)
	return handed
}

func (q *crabQuest) recruit(p *game.Player, bit int) {
	mask := p81Attr(p, crabAttrRecruited)
	if mask&bit != 0 {
		return
	}
	p.SetAttribute(crabAttrRecruited, mask|bit)
	switch bit {
	case 1 << 0:
		p81SetFlag(p, crabAttrMagicTree, true)
	case 1 << 8:
		p81SetFlag(p, crabAttrKid, true)
	case 1 << 10:
		p81SetFlag(p, crabAttrDipper, true)
	}
	if q.leaderCount(p) >= crabLeaderCount && q.stage(p) >= crabStageTuning {
		p81SetFlag(p, crabAttrBandDone, true)
		q.setStage(p, crabStageAllLeaders)
	}
	q.syncVarbits(p)
}

// recruitFromSpot is the anti-softlock deviation: one new
// leader per distinct hiding-place object / band crab id.
func (q *crabQuest) recruitFromSpot(p *game.Player, spotID int) bool {
	if q.stage(p) < crabStageTuning || q.stage(p) >= crabStageAllLeaders {
		return false
	}
	spots := p81Attr(p, crabAttrSpots)
	// Map the spot onto a stable slot in 0..15.
	slot := spotID % 16
	if spots&(1<<slot) != 0 {
		return false
	}
	p.SetAttribute(crabAttrSpots, spots|(1<<slot))
	for i := 0; i < crabLeaderCount; i++ {
		if p81Attr(p, crabAttrRecruited)&(1<<i) == 0 {
			q.recruit(p, 1<<i)
			p.SendMessage("A crab appears and agrees to become a ceremonial leader!")
			return true
		}
	}
	return false
}

func (q *crabQuest) talkToMainCrab(p *game.Player) {
	stage := q.stage(p)
	switch {
	case q.quest.IsComplete(p):
		q.play(p, crabMainNPC, "crab-hunting-talking-to-the-crab-again")
	case stage < crabStageRecruiting && q.hasAnyShell(p) && q.handedShellCount(p) < crabShellCount:
		q.handInShells(p)
		q.play(p, crabMainNPC, "handing-in-seashells")
	case stage <= crabStageShells:
		if stage >= crabStageStart && stage < crabStageShells {
			q.setStage(p, crabStageShells)
		}
		q.play(p, crabMainNPC, "handing-in-seashells")
	case stage >= crabStageInstrument && stage < crabStageRecruiting:
		if p81Has(p, crabInstrumentItem, 1) {
			p81Delete(p, crabInstrumentItem, 1)
			q.setStage(p, crabStageRecruiting)
		}
		q.play(p, crabMainNPC, "making-the-string-instrument-handing-in-the-instrument")
	case stage >= crabStageRecruiting && stage < crabStageAllLeaders:
		if q.leaderCount(p) >= crabSixLeaderCount {
			q.play(p, crabMainNPC, "crab-hunting-after-finding-all-six-leaders-to-join-practise-talking-to-the-main-crab")
		} else {
			q.play(p, crabMainNPC, "crab-hunting-talking-to-the-crab-again")
		}
	case stage == crabStageAllLeaders:
		q.play(p, crabMainNPC, "crab-hunting-after-finding-every-crab-to-join-practise-talking-to-the-main-crab")
	case stage == crabStageDanceReady:
		q.play(p, crabMainEndNPC, "crab-rave-learning-the-dance")
	case stage == crabStageCeremony:
		q.play(p, crabMainEndNPC, "crab-rave-the-ceremony")
	default:
		q.play(p, crabMainNPC, "drinking-from-bottle")
	}
}

func (q *crabQuest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != crabStartHook {
		return
	}
	p := event.Player
	if q.quest.IsComplete(p) || q.stage(p) != 0 || !q.meetsRequirements(p) {
		return
	}
	q.setStage(p, crabStageStart)
}

func (q *crabQuest) drinkFromBottle(p *game.Player) {
	if q.quest.IsComplete(p) {
		if !p81Has(p, crabCollectionItem, 1) {
			giveReward(p, crabCollectionItem, 1)
			p.SendMessage("As you look at the bottle, you notice familiar shells nearby. You collect them.")
		}
		q.play(p, crabMainNPC, "drinking-from-bottle-drinking-from-the-bottle-again-to-go-back-to-the-dream")
		return
	}
	if q.stage(p) == 0 {
		if !q.meetsRequirements(p) {
			p.SendMessage(crabRequirementsText)
			return
		}
		q.setStage(p, crabStageStart)
	}
	p81SetFlag(p, crabAttrInInstance, true)
	q.play(p, crabMainNPC, "drinking-from-bottle")
}

func (q *crabQuest) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !crabMainNPCIDs[event.NPCID] {
		return
	}
	p := event.Player
	switch event.Option {
	case "I'll see what I can do.":
		if q.stage(p) == crabStageInstrument {
			q.setStage(p, crabStageMaterials)
		}
	case "A disaster.":
		p.SetAttribute(crabAttrName, "disaster")
		q.syncVarbits(p)
	case "A bass.":
		p.SetAttribute(crabAttrName, "bass")
		q.syncVarbits(p)
	case "I don't actually know.":
		if q.instrumentName(p) == "" {
			p.SetAttribute(crabAttrName, "banjo")
			q.syncVarbits(p)
		}
		if q.stage(p) >= crabStageRecruiting && q.stage(p) < crabStageTuning {
			q.setStage(p, crabStageTuning)
		}
	case "Wait for leaders to turn up.":
		if q.stage(p) == crabStageTuning && q.leaderCount(p) >= crabSixLeaderCount {
			p81SetFlag(p, crabAttrBandDone, true)
			q.setStage(p, crabStageAllLeaders)
		}
	case "Let me show you!", "I can try and explain.", "I will experiment, then!":
		if q.stage(p) >= crabStageRecruiting && q.stage(p) < crabStageTuning {
			q.setStage(p, crabStageTuning)
		}
	}
}

func (q *crabQuest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if bit, joined := crabJoinedSteps[event.StepID]; joined {
		q.recruit(p, bit)
		return
	}
	switch event.StepID {
	case "Rp9LU6": // crab voice trails off
		q.setStage(p, crabStagePlea)
	case "YAKnYw": // instrument given
		p81Delete(p, crabInstrumentItem, 1)
		q.setStage(p, crabStageRecruiting)
	case "IJKINA", "zUZGcG": // one note / tuned
		q.setStage(p, crabStageTuning)
	case "uZozUI": // dance begins
		q.setStage(p, crabStageDanceReady)
	case "UOa-Sd": // dance ends
		q.setStage(p, crabStageCeremony)
	case "Wk9imR": // ceremony complete
		if q.stage(p) >= crabStageCeremony && !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
	case "Uf9RIo": // shell collection message
		if q.quest.IsComplete(p) && !p81Has(p, crabCollectionItem, 1) {
			giveReward(p, crabCollectionItem, 1)
		}
	case "S6fPkj": // penguin kick
		p81SetFlag(p, crabAttrKicked, true)
		q.syncVarbits(p)
	}
}

func (q *crabQuest) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !crabMainNPCIDs[event.NPCID] {
		return
	}
	// The explanation ladder advances as its lines play.
	stage := q.stage(event.Player)
	if stage >= crabStageStart && stage < crabStageShells &&
		strings.Contains(strings.ToLower(event.Text), "shell") {
		q.setStage(event.Player, crabStageShells)
	}
}

func (q *crabQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !crabNPCIDs[event.NpcID] {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "xfDRD_":
		return p81Answer(true)
	case "l8tRCh", "TuN4Gx", "389Shq", "U-Ic3c", "sL_fYT":
		return p81Answer(false)
	case "K-qe1w":
		return p81Answer(!q.hasAnyShell(p))
	case "mp1abt":
		return p81Answer(q.shellCount(p) == 1)
	case "6eoFGP":
		return p81Answer(q.shellCount(p) > 1)
	case "iDnqb8":
		return p81Answer(p81Has(p, crabLyreItem, 1))
	case "0nXch7":
		for id := range crabEnchantedLyre {
			if p81Has(p, id, 1) {
				return p81Answer(true)
			}
		}
		return p81Answer(false)
	case "rpY0DE":
		return p81Answer(!p81Has(p, crabBigNetItem, 1))
	case "6SReDK":
		return p81Answer(p81FreeSlots(p) == 0)
	case "N8bbIk":
		return p81Answer(p81Attr(p, crabAttrFloatsam) < 3 && !q.hasAllMaterials(p) && !q.instrumentMade(p))
	case "6TbVF9", "58Th_3":
		return p81Answer(q.hasAllMaterials(p))
	case "OmiT2d":
		return p81Answer(p81Attr(p, crabAttrFloatsam) >= 3 && !q.hasAllMaterials(p) && !q.instrumentMade(p))
	case "YefR4I":
		return p81Answer(q.instrumentMade(p) && !p81Has(p, crabInstrumentItem, 1))
	case "_-d3Em":
		return p81Answer(!q.hasAllMaterials(p))
	case "Mu0yhy":
		return p81Answer(p81Has(p, crabInstrumentItem, 1))
	case "rjtSkq":
		return p81Answer(p.Skills().MaxLevel(game.SkillWoodcutting) >= crabWoodcuttingReq)
	case "8TCO7P":
		return p81Answer(p.Skills().MaxLevel(game.SkillWoodcutting) < crabWoodcuttingReq)
	case "rXHyu1":
		return p81Answer(p81Flag(p, crabAttrKid))
	case "suOAJW":
		return p81Answer(q.instrumentName(p) == "disaster")
	case "_VgJ7G":
		return p81Answer(q.instrumentName(p) == "bass")
	case "Bb9j57":
		return p81Answer(q.instrumentName(p) == "banjo")
	case "mLyYVn":
		return p81Answer(p81Flag(p, crabAttrDipper))
	case "Cx3vIK":
		return p81Answer(p81Flag(p, crabAttrMagicTree))
	case "aBWf-c":
		return p81Answer(!p81Flag(p, crabAttrMagicTree))
	case "xTNJly":
		return p81Answer(q.leaderCount(p) >= crabLeaderCount)
	case "Z9b5Dj":
		return p81Answer(q.leaderCount(p) < crabLeaderCount)
	case "foHwur":
		return p81Answer(true)
	case "hdDZkC":
		return p81Answer(q.quest.IsComplete(p) && !p81Has(p, crabCollectionItem, 1))
	}
	return nil
}

func (q *crabQuest) handleNpcInteraction(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case crabMainNPCIDs[event.NpcID]:
		q.talkToMainCrab(p)
		event.Handled = true
	case crabFlotsamNPCIDs[event.NpcID]:
		q.netFloatsam(p)
		event.Handled = true
	case event.NpcID == crabBandNPC || event.NpcID == crabPenguinNPC:
		if !q.recruitFromSpot(p, event.NpcID) {
			q.play(p, event.NpcID, "crab-hunting-talking-to-the-crab-again")
		}
		event.Handled = true
	case event.NpcID == crabShyNPC:
		if p81Attr(p, crabAttrShy) < 1 {
			p.SetAttribute(crabAttrShy, 1)
		}
		q.syncVarbits(p)
		event.Handled = true
	}
}

func (q *crabQuest) netFloatsam(p *game.Player) {
	if q.stage(p) < crabStageMaterials || q.stage(p) >= crabStageMade {
		p.SendMessage("There is nothing left here.")
		return
	}
	if !p81Has(p, crabBigNetItem, 1) {
		p.SendMessage("You need a big net to gather items from this floatsam.")
		return
	}
	caught := p81Attr(p, crabAttrFloatsam)
	if caught >= 3 {
		p.SendMessage("There is nothing left here.")
		return
	}
	item := crabMaterialItems[caught]
	if p81Has(p, item, 1) {
		caught++
		p.SetAttribute(crabAttrFloatsam, caught)
		q.netFloatsam(p)
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You can't carry any more floatsam.")
		return
	}
	p81Give(p, item, 1)
	caught++
	p.SetAttribute(crabAttrFloatsam, caught)
	if q.hasAllMaterials(p) {
		q.setStage(p, crabStageMatReady)
	}
	q.syncVarbits(p)
}

func (q *crabQuest) makeInstrument(p *game.Player) bool {
	if q.stage(p) < crabStageMaterials || q.stage(p) >= crabStageRecruiting {
		return false
	}
	if !q.hasAllMaterials(p) {
		p.SendMessage("To make a string instrument, you'll also need a sound box to amplify the sound and a frame or fretboard to tense the string.")
		return true
	}
	for _, id := range crabMaterialItems {
		p81Delete(p, id, 1)
	}
	p81Give(p, crabInstrumentItem, 1)
	p81SetFlag(p, crabAttrMade, true)
	q.setStage(p, crabStageMade)
	p.SendMessage("You fashion a makeshift string instrument out of the flotsam.")
	return true
}

func (q *crabQuest) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	materials := 0
	for _, id := range crabMaterialItems {
		if pair[id] {
			materials++
		}
	}
	if materials == 2 && q.makeInstrument(event.Player) {
		event.Handled = true
	}
}

func (q *crabQuest) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ObjectID == crabBottleObj || event.ObjectID == crabBottlePostObj || event.ObjectID == crabBottleRawObj:
		q.drinkFromBottle(p)
		event.Handled = true
	case crabSpotObjects[event.ObjectID]:
		if q.stage(p) >= crabStageTuning && q.stage(p) < crabStageAllLeaders {
			q.recruitFromSpot(p, event.ObjectID)
			event.Handled = true
		}
	}
}

func (q *crabQuest) handleGroundPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil {
		return
	}
	for _, id := range crabShellItems {
		if event.GroundItemID == id && q.stage(event.Player) >= crabStageStart &&
			q.stage(event.Player) < crabStageShells {
			q.setStage(event.Player, crabStageShells)
		}
	}
}

func registerCrabQuest(rt *runtime, api *plugins.Api) *crabQuest {
	q := &crabQuest{rt: rt, api: api}
	for _, attr := range []string{
		crabAttrRecruited, crabAttrShells, crabAttrFloatsam, crabAttrBandDone,
		crabAttrMade, crabAttrName, crabAttrMagicTree, crabAttrDipper,
		crabAttrKid, crabAttrShy, crabAttrSpots, crabAttrKicked,
		crabAttrPlantTalk, crabAttrInInstance,
	} {
		api.PersistAttribute(attr)
	}
	rewards := []XPReward{
		{SkillID: game.SkillSailing, Amount: 10000, Label: "Sailing"},
		{SkillID: game.SkillFishing, Amount: 3000, Label: "Fishing"},
	}
	collection := crabCollectionItem
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "crab_quest", Name: crabPage,
		VarpID: crabVarp, HasVarp: true,
		VarbitID: crabVarbit, HasVarbit: true,
		StartedValue:    intPtr(crabStageStart),
		CompletionValue: intPtr(crabStageComplete),
		QuestPoints:     1,
		XPRewards:       rewards,
		RewardItemID:    &collection,
		RewardItemLabel: "A shell collection",
		BuildJournal:    q.buildJournal,
		OnReward:        q.grantReward,
	})
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
			before := event.Handled
			q.handleNpcInteraction(event)
			return event.Handled && !before
		},
		"Net": func(event *plugins.NpcInteractionEvent) bool {
			before := event.Handled
			q.handleNpcInteraction(event)
			return event.Handled && !before
		},
	})
	api.OnObjectInteraction(q.handleObject)
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnGroundItemPickup(q.handleGroundPickup)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			// Logout/death in the dream wakes on the beach
			// (upstream policy); no instance exists here.
			p81SetFlag(event.Player, crabAttrInInstance, false)
			q.syncVarbits(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.syncVarbits(p)
		}
	})
	return q
}
