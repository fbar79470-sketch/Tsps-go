package quests

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Ethically Acquired Antiquities (members), ported from
// EthicallyAcquiredAntiquities.Quest.js (1,494 lines).
//
// Behaviour follows the complete quest in RSProx recording
// 1695 (revision 226, ticks 7114-7934); the words come from
// the "Ethically Acquired Antiquities" transcript page
// (OSRS Wiki). Evidence and remaining gaps:
// docs/p2p-varlamore-group-2-parity.md (upstream).
//
// Stages live in varbit 11193 "eaa" (varp 4400, bits 0-6),
// as captured: 0 not started (inspecting the empty display
// starts the quest), 2 agreed to help; talk to Curator
// Herminius, 4 investigate the tools and the display, 6
// question the visitors, 8 a visitor saw the thief head
// for the landing site; ask Regulus Cento, 10 ask a trader
// crewmember in the Cothon, 12 have the tattered sails
// repaired by Artima, 14 sails returned, 16 ask the Port
// Sarim charter crew, 18 ask Betty about the rune order,
// 20 read Betty's notes, 22 ask Curator Haig Halen, 24
// pickpocket Haig for the storeroom key and search the
// crate, 26/28 diadem found (both sent on the crate
// search); confront Haig, 30 shame Haig (the
// Shame-o-meter), 32 the explanation cutscene, 34 cutscene
// ends, 36 return to Curator Herminius (completes at 38).
//
// Side flags are mirrored to the cache's own varbits:
// 11194 investigated display, 11195 tools, 11196-11198
// questioned citizen/tourist/academic, 11199 shame
// (0-100), 11200 crewmember favour, 11201 crafting favour,
// 11204 given sails, 11205 fixed sails, 11206 given notes
// and 11207 diadem (the display multi-loc 55377). The
// capture never sets 11202 (Betty told about the note) and
// sets 11207 only after completion.
//
// Every NPC is the world's own. The visitors are any
// Citizen, Tourist or Academic in the Grand Museum; the
// charter crew are matched by name at the Cothon and the
// Port Sarim dock, as the Wiki's "any trader crewmember".
//
// Rewards per the capture: 1 Quest point, 6,000 Thieving
// XP and 5,000 coins.
//
// Go seams named: NPC names resolve through the runtime's
// npcName seam (upstream NpcDefinition.forId().getName());
// unresolved names fail closed (no visitor/crew claim).
// The interrogation/flashback scene rides the shared
// QuestScenes factory (private area, fade, controls,
// camera, actors, watchdog) instead of upstream's own
// PrivateArea subclass; the flashback keeps the one scene
// and swaps its actors rather than leaving/re-entering an
// area. The storeroom door walks the crossing tile
// directly (doors.CrossingFor) instead of the agility
// ObstacleRunner; its busy lock is read from the
// "agility.obstacle" attribute. Camera rotate/object-swap
// sends go through optional sender surfaces; absent, they
// are skipped (presentation only).

const (
	eaaPage      = "Ethically Acquired Antiquities"
	eaaStartHook = "quest:ethically-acquired-antiquities:start"

	eaaVarp                    = 4400
	eaaStageVarbit             = 11193
	eaaInvestigatedDisplayVbit = 11194
	eaaInvestigatedToolsVbit   = 11195
	eaaQuestionedCitizenVbit   = 11196
	eaaQuestionedTouristVbit   = 11197
	eaaQuestionedAcademicVbit  = 11198
	eaaShameVarbit             = 11199
	eaaCrewFavourVarbit        = 11200
	eaaCraftingFavourVarbit    = 11201
	eaaBettyToldVarbit         = 11202
	eaaGivenSailsVarbit        = 11204
	eaaFixedSailsVarbit        = 11205
	eaaGivenNotesVarbit        = 11206
	eaaDiademVarbit            = 11207

	eaaStageStarted      = 2
	eaaStageInvestigate  = 4
	eaaStageClue         = 6
	eaaStageRegulus      = 8
	eaaStageCrew         = 10
	eaaStageRepair       = 12
	eaaStageReturnSails  = 14
	eaaStagePortSarim    = 16
	eaaStageBetty        = 18
	eaaStageReadNotes    = 20
	eaaStageHaig         = 22
	eaaStageStoreroom    = 24
	eaaStageSearchCrate  = 26
	eaaStageConfront     = 28
	eaaStageShame        = 30
	eaaStageCutscene     = 32
	eaaStageCutsceneEnd  = 34
	eaaStageReturn       = 36
	eaaStageComplete     = 38
	eaaThievingReq       = 25
	eaaCoinsReward       = 5000
	eaaDiademReturnTicks = 64

	eaaCoinsItem         = 995
	eaaTatteredSailsItem = 29903
	eaaSailsItem         = 29904
	eaaBettysNotesItem   = 29905
	eaaStoreroomKeyItem  = 29906
	eaaDiademItem        = 29907 // gameval eaa_diadem
	eaaToolsItem         = 29908 // gameval eaa_tools

	eaaEmptyDisplayObject   = 54693
	eaaDiademDisplayObject  = 54694
	eaaToolsObject          = 54700
	eaaStoreroomDoorObject  = 54695
	eaaStoreroomDoorOpenObj = 54696
	eaaStoreroomDoorwayObj  = 38848
	eaaDiademCrateObject    = 54697
	eaaFlavourCratesObject  = 54698

	eaaHerminiusNPC = 13297
	eaaHaigNPC      = 5214
	eaaHaigActorNPC = 13816
	eaaThiefActor   = 13817
	eaaRegulusNPC   = 12885
	eaaArtimaNPC    = 13342
	eaaBettyNPC     = 5905

	eaaDisplayInterface   = 873
	eaaDisplayScript      = 5006
	eaaDisplayNoticeTicks = 4
	eaaNotesInterface     = 291
	eaaPickpocketAnim     = 881
	eaaArtimaStitchAnim   = 10794
	eaaArtimaStitchTicks  = 4
	eaaDoorResetTicks     = 2
	eaaDoorUnlockSound    = 2419
	eaaDoorOpenSound      = 44

	eaaShameMax       = 100
	eaaShameStart     = 50
	eaaShameStepMin   = 4
	eaaShameStepMax   = 9
	eaaShameInterface = 881
	eaaOverlayUID     = (161 << 16) | 1
	eaaTurnYaw        = 1024
	eaaTurnCycles     = 5
	eaaHaigTalkAnim   = 857
	eaaThiefSwingAnim = 11738
	eaaThiefFallAnim  = 9101
	eaaPickupAnim     = 827

	eaaFlagsAttr         = "quest.ethically_acquired_antiquities.flags"
	eaaInformantAttr     = "quest.ethically_acquired_antiquities.informant"
	eaaShameAttr         = "quest.ethically_acquired_antiquities.shame"
	eaaPendingSailsAttr  = "quest.ethically_acquired_antiquities.pending-sails"
	eaaDeclinedFavourAtt = "quest.ethically_acquired_antiquities.declined-favour"

	eaaBitInvestigatedDisplay = 1 << 0
	eaaBitInvestigatedTools   = 1 << 1
	eaaBitCrewFavourAsked     = 1 << 5
	eaaBitCraftingFavourAsked = 1 << 6
	eaaBitBettyTold           = 1 << 7
	eaaBitGivenSails          = 1 << 8
	eaaBitFixedSails          = 1 << 9
	eaaBitGivenNotes          = 1 << 10
	eaaBitDiadem              = 1 << 11
)

var (
	eaaStoreroomDoorTile = game.Location{X: 3266, Y: 3456, Z: 0}
	eaaConfrontTile      = game.Location{X: 3258, Y: 3449, Z: 0}
	eaaConfrontHaigTile  = game.Location{X: 3256, Y: 3449, Z: 0}
	eaaSceneEndTile      = game.Location{X: 3258, Y: 3447, Z: 0}
	eaaShameOpening      = []int{-4, 4}
	eaaHaigPunchAnims    = []int{11736, 11737, 11736}

	eaaCrewNames = []string{"Trader Crewmember", "Trader crewmember", "Trader Stan"}

	eaaGrandMuseum   = k132aZone{minX: 1695, maxX: 1730, minY: 3150, maxY: 3175}
	eaaCothon        = k132aZone{minX: 1720, maxX: 1770, minY: 3110, maxY: 3160}
	eaaPortSarimDock = k132aZone{minX: 3028, maxX: 3050, minY: 3180, maxY: 3200}
	eaaVarrockMuseum = SceneBounds{MinX: 3240, MaxX: 3280, MinY: 3430, MaxY: 3470, Z: 0}

	eaaNotesLines = map[int]string{
		8:  "One that lets me travel, but not fight.",
		10: "Three that are needed to grab, but not weaken.",
		12: "One that doesn't make fruit, but instead makes gold.",
	}

	eaaFlagVarbits = [][2]int{
		{eaaBitInvestigatedDisplay, eaaInvestigatedDisplayVbit},
		{eaaBitInvestigatedTools, eaaInvestigatedToolsVbit},
		{1 << 2, eaaQuestionedCitizenVbit},
		{1 << 3, eaaQuestionedTouristVbit},
		{1 << 4, eaaQuestionedAcademicVbit},
		{eaaBitCrewFavourAsked, eaaCrewFavourVarbit},
		{eaaBitCraftingFavourAsked, eaaCraftingFavourVarbit},
		{eaaBitBettyTold, eaaBettyToldVarbit},
		{eaaBitGivenSails, eaaGivenSailsVarbit},
		{eaaBitFixedSails, eaaFixedSailsVarbit},
		{eaaBitGivenNotes, eaaGivenNotesVarbit},
		{eaaBitDiadem, eaaDiademVarbit},
	}
)

// eaaVisitor is one museum visitor kind and the varbit
// questioning it sets.
type eaaVisitor struct {
	kind   string
	bit    int
	varbit int
}

var eaaVisitors = map[string]eaaVisitor{
	"Citizen":  {kind: "citizen", bit: 1 << 2, varbit: eaaQuestionedCitizenVbit},
	"Tourist":  {kind: "tourist", bit: 1 << 3, varbit: eaaQuestionedTouristVbit},
	"Academic": {kind: "academic", bit: 1 << 4, varbit: eaaQuestionedAcademicVbit},
}

// Variant keys on the quest page.
const (
	eaaVDisplayStart     = "xerna-s-stolen-diadem-inpecting-the-empty-display"
	eaaVHerminiusIntro   = "xerna-s-stolen-diadem-talking-to-curator-herminius"
	eaaVHerminiusClues   = "clues-in-civitas-illa-fortis-talking-to-curator-herminius"
	eaaVHerminiusFinal   = "in-varrock-museum-talking-to-curator-herminius"
	eaaVTools            = "clues-in-civitas-illa-fortis-investigating-the-tools-on-ground"
	eaaVDisplayAgain     = "clues-in-civitas-illa-fortis-inpecting-the-empty-display-once-more"
	eaaVVisitorNothing   = "clues-in-civitas-illa-fortis-talking-to-an-academic-citizen-or-tourist-that-didn-t-see-anything"
	eaaVVisitorClue      = "clues-in-civitas-illa-fortis-talking-to-a-tourist"
	eaaVRegulusFirst     = "clues-in-civitas-illa-fortis-talking-to-regulus-cento"
	eaaVRegulusAgain     = "clues-in-civitas-illa-fortis-talking-to-regulus-cento-again"
	eaaVFortisFirst      = "clues-in-civitas-illa-fortis-talking-to-a-trader-crewmember"
	eaaVFortisDeclined   = "clues-in-civitas-illa-fortis-talking-to-a-trader-crewmember-after-declining-doing-the-favour"
	eaaVFortisAgreed     = "clues-in-civitas-illa-fortis-talking-to-trader-crewmember-after-agreeing-to-the-favour"
	eaaVFortisWithSails  = "clues-in-civitas-illa-fortis-talking-to-a-trader-crewmember-with-the-sails"
	eaaVFortisReturned   = "clues-in-civitas-illa-fortis-talking-to-a-trader-crewmember-after-having-returned-the-sails"
	eaaVArtimaFirst      = "clues-in-civitas-illa-fortis-talking-to-artima"
	eaaVArtimaDeclined   = "clues-in-civitas-illa-fortis-talking-to-artima-after-declining-doing-the-favour"
	eaaVArtimaLost       = "clues-in-civitas-illa-fortis-talking-to-artima-after-losing-the-repaired-sails"
	eaaVSarimFirst       = "clues-in-port-sarim-talking-to-a-trader-crewmember-in-port-sarim"
	eaaVSarimAgain       = "clues-in-port-sarim-talking-to-a-trader-crewmember-in-port-sarim-again"
	eaaVBettyFirst       = "clues-in-port-sarim-talking-to-betty"
	eaaVBettyAgain       = "clues-in-port-sarim-talking-to-betty-again"
	eaaVBettyAfterHaig   = "clues-in-port-sarim-talking-to-betty-again-after-visiting-curator-haig-halen"
	eaaVHaigReturn       = "in-varrock-museum-talking-to-curator-haig-halen-after-arranging-the-diadem-s-return"
	eaaVNotesFirst       = "clues-in-port-sarim-inspecting-betty-s-notes-for-the-first-time"
	eaaVHaigFirst        = "in-varrock-museum-talking-to-curtor-haig-halen"
	eaaVHaigAgain        = "in-varrock-museum-talking-to-curtor-haig-halen-talking-to-haig-again"
	eaaVHaigPickpocket   = "in-varrock-museum-pickpocketing-curator-haig-halen"
	eaaVHaigCrate        = "in-varrock-museum-searching-the-crate"
	eaaVHaigCrates       = "in-varrock-museum-searching-the-two-crates"
	eaaVHaigFound        = "in-varrock-museum-talking-to-curator-haig-halen-after-finding-the-diadem"
	eaaToolsStep         = "tNweU6"
	eaaDisplayAgainStep  = "Qqjtag"
	eaaSailsRepairedStep = "92E3NZ"
	eaaSailsReplacedStep = "6yZD0M"
	eaaSailsReturnedStep = "7Wg9ig"
	eaaPickpocketStep    = "azipeA"
	eaaCrateSearchStep   = "XVW4Mv"
	eaaInterrogStartStep = "X-XWP3"
	eaaInterrogFailStep  = "f07S0F"
	eaaInterrogPassStep  = "ke5P0h"
	eaaCutsceneBeginStep = "xxhjn2"
	eaaCutsceneEndStep   = "MC3wD2"
	eaaCompleteStep      = "i2moAx"
	eaaCitizenLeadStep   = "ZSVQQP"
	eaaTouristLeadStep   = "HBhK3a"
)

var (
	eaaSailsGivenSteps = map[string]bool{"1wx5TB": true, "-1DZ27": true, "123zW4": true}
	eaaNotesGivenSteps = map[string]bool{"zLd3nC": true, "9CiLQ7": true}
	eaaNoLeadSteps     = []string{"YULuAF", "BBOzW9"}
	// eaaMessageBoxes: item boxes the capture shows for the
	// page's message steps (0 is a plain statement box).
	eaaMessageBoxes = map[string]int{
		eaaToolsStep:         eaaToolsItem,
		eaaDisplayAgainStep:  0,
		"1wx5TB":             eaaTatteredSailsItem,
		eaaSailsRepairedStep: eaaSailsItem,
		eaaSailsReturnedStep: eaaSailsItem,
		"zLd3nC":             eaaBettysNotesItem,
		eaaPickpocketStep:    eaaStoreroomKeyItem,
		eaaCrateSearchStep:   eaaDiademItem,
	}
	eaaVisitorNoLeadLines = map[string]bool{
		"No, I don't think so...":                            true,
		"Oh... Sorry, but I don't think I can be much help.": true,
	}
	eaaArtimaStitchLines = []string{
		"Let's see... Thread that through there...",
		"Grab some of that, then pull that through...",
		"Tie off the end there and...",
	}
)

const (
	eaaVisitorQuestionLine  = "I was wondering if you'd seen anything unusual around the museum lately?"
	eaaHerminiusStartedLine = "Perhaps you'll have better luck though. Maybe you could have a look around for any sort of clues and see if you can find anything wrong."
	eaaDisplayAgainLine     = "I don't think I'm going to find much more just lying around... Maybe I should try asking if anyone nearby saw anything."
	eaaRegulusLeadLine      = "Yes, I thought it was quite strange. I told him no, and he made his way east, towards the Cothon."
	eaaCrewFavourLine       = "Although, we could use a hand... Think you could do us a small favour?"
	eaaArtimaFavourLine     = "Oh, in that case, I'll help you out, just so long as you can do me a small favour."
	eaaArtimaRepairedLine   = "There we have it! They might not look the prettiest, but they'll be sturdy enough for the job at least."
	eaaCrewPortSarimLine    = "Well, we explained how it does work and he then asked us to take him to Port Sarim..."
	eaaSarimRunesLine       = "Wandered up north, I think. Said something about trying to get hold of some runes."
	eaaHaigDenialLine       = "What awful news! I'm not sure I can help you with that, though..."
	eaaHaigConfrontedLine   = "Ah..."
	eaaHaigReturnLine       = "Okay... I'll have it sent back at once."
)

// eaaShameIncreaseOptions are the argument options that
// raise the Shame-o-meter (the rest lower it).
var eaaShameIncreaseOptions = map[string]bool{
	"A real historian would never steal!":                                    true,
	"Are you even a real historian, or just a petty criminal?":               true,
	"Aren't you embarrassed to have stolen items in your collection?":        true,
	"Did you know Varlamore sends thieves to the Colosseum?":                 true,
	"Do you really think you did the right thing?":                           true,
	"Do your colleagues know what you've done? What do they think?":          true,
	"Hand that artefact back this instant!":                                  true,
	"How will Varlamorians learn their history now?":                         true,
	"How would you feel if someone came in here and stole all your stuff?":   true,
	"I guess you were just in it for the glory, were you?":                   true,
	"I thought archaeology was cool. I didn't realise it was just thieving!": true,
	"If you're looking for stolen goods, I can get my hands on plenty.":      true,
	"Is everything here stolen from other museums?":                          true,
	"Just give it back already!":                                             true,
	"Look me in the eye and tell me you did the right thing.":                true,
	"Nobody wants to see stolen goods on display!":                           true,
	"So can anyone just go around stealing and call it archaeology?":         true,
	"Stealing is against the law!":                                           true,
	"Stealing is stealing, no matter how you try to justify it.":             true,
	"Think of the Varlamorian children who won't get to see this artefact.":  true,
	"This is stealing! Thieving! Taking what's not yours!":                   true,
	"Varlamore might close their lands again after this.":                    true,
	"Varlamore might never let you and your colleagues visit again!":         true,
	"You can't justify theft by saying it's for preservation.":               true,
	"You could have damaged the artefact!":                                   true,
	"You ought to be ashamed.":                                               true,
	"You should give Varlamore a chance before stealing their stuff.":        true,
	"You're a disgrace to your entire profession!":                           true,
	"You're a loose cannon.":                                                 true,
	"You're hoarding artefacts, but you should be sharing them!":             true,
	"You're not above the law! You stole this stuff!":                        true,
	"You're setting a terrible example.":                                     true,
	"You're supposed to protect history, not steal it!":                      true,
	"You've betrayed the trust of Varlamore.":                                true,
	"You've committed a crime.":                                              true,
}

// eaaSender is the optional presentation surface beyond
// p81Sender (object swaps, camera rotate/move).
type eaaSender interface {
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(id, x, y, z, typ, face int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraRotateBy(pitch, yaw, cycles int, easing protocol.CameraEasing)
}

func eaaSenderOf(p *game.Player) eaaSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(eaaSender)
	return sender
}

// eaaSceneState is the running interrogation/cutscene.
type eaaSceneState struct {
	scene  *Scene
	haig   *game.NPC
	thief  *game.NPC
	menus  [][]definition.DialogueOptionStep
	resume func()
}

type ethicallyAcquiredAntiquities struct {
	rt           *runtime
	api          *plugins.Api
	quest        *Quest
	scenes       *QuestScenes
	running      map[*game.Player]*eaaSceneState
	readingNotes map[*game.Player]bool
}

// ---- state helpers ----

func (e *ethicallyAcquiredAntiquities) flags(p *game.Player) int {
	return p81Attr(p, eaaFlagsAttr)
}

func (e *ethicallyAcquiredAntiquities) hasFlag(p *game.Player, bit int) bool {
	return e.flags(p)&bit != 0
}

func (e *ethicallyAcquiredAntiquities) setFlag(p *game.Player, bit, varbitID int) {
	p.SetAttribute(eaaFlagsAttr, e.flags(p)|bit)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(varbitID, 1)
	}
}

func (e *ethicallyAcquiredAntiquities) shame(p *game.Player) int {
	value := p81Attr(p, eaaShameAttr)
	if value < 0 {
		return 0
	}
	if value > eaaShameMax {
		return eaaShameMax
	}
	return value
}

func (e *ethicallyAcquiredAntiquities) setShame(p *game.Player, value int) {
	if value < 0 {
		value = 0
	}
	if value > eaaShameMax {
		value = eaaShameMax
	}
	p.SetAttribute(eaaShameAttr, value)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(eaaShameVarbit, value)
	}
}

func eaaWithin(p *game.Player, zone k132aZone) bool {
	loc := p.Location()
	return loc.Z == 0 && zone.contains(loc)
}

func (e *ethicallyAcquiredAntiquities) npcName(p *game.Player, npcID int) string {
	return e.rt.npcDefinitionName(npcID, p)
}

func (e *ethicallyAcquiredAntiquities) isCrew(p *game.Player, npcID int) bool {
	name := e.npcName(p, npcID)
	for _, crew := range eaaCrewNames {
		if name == crew {
			return true
		}
	}
	return false
}

func (e *ethicallyAcquiredAntiquities) informantRole(p *game.Player) string {
	if stored, _ := p.GetAttribute(eaaInformantAttr).(string); stored == "citizen" || stored == "tourist" {
		return stored
	}
	if e.quest.GetStage(p) != eaaStageClue {
		return ""
	}
	role := "tourist"
	if rand.Float64() < 0.5 {
		role = "citizen"
	}
	p.SetAttribute(eaaInformantAttr, role)
	return role
}

func eaaIsQuestPage(pages []game.TranscriptPageRef) bool {
	for _, page := range pages {
		if page.Page == eaaPage {
			return true
		}
	}
	return false
}

// isQuestComplete reads another quest's completion, with
// the stage>=2 attribute fallback upstream uses.
func (e *ethicallyAcquiredAntiquities) isQuestComplete(p *game.Player, key string) bool {
	if quest := e.rt.questByKey(key); quest != nil {
		return quest.IsComplete(p)
	}
	return attrInt(p.GetAttribute(stageAttribute(key))) >= 2
}

func (e *ethicallyAcquiredAntiquities) meetsRequirements(p *game.Player) bool {
	if p.Skills().CurrentLevel(game.SkillThieving) < eaaThievingReq {
		return false
	}
	return e.isQuestComplete(p, "children_of_the_sun") &&
		e.isQuestComplete(p, "shield_of_arrav")
}

func (e *ethicallyAcquiredAntiquities) advanceStage(p *game.Player, stage int) {
	if e.quest.GetStage(p) < stage {
		e.quest.SetStage(p, stage)
	}
}

func (e *ethicallyAcquiredAntiquities) variantSteps(variant string) []definition.DialogueStep {
	record := e.rt.transcriptRecord(eaaPage)
	if record == nil {
		return nil
	}
	return record.Variants[variant]
}

// eaaLocate finds the step list holding id anywhere in a
// variant, and its index there.
func eaaLocate(steps []definition.DialogueStep, id string) ([]definition.DialogueStep, int) {
	for index := range steps {
		step := &steps[index]
		if step.ID == id {
			return steps, index
		}
		if list, at := eaaLocate(step.Steps, id); list != nil {
			return list, at
		}
		for _, option := range step.Options {
			if list, at := eaaLocate(option.Steps, id); list != nil {
				return list, at
			}
		}
	}
	return nil, -1
}

func eaaStepsAfter(steps []definition.DialogueStep, id string) []definition.DialogueStep {
	list, at := eaaLocate(steps, id)
	if list == nil {
		return nil
	}
	return list[at+1:]
}

func eaaStepByID(steps []definition.DialogueStep, id string) *definition.DialogueStep {
	list, at := eaaLocate(steps, id)
	if list == nil {
		return nil
	}
	return &list[at]
}

// ---- transcript wiring ----

func (e *ethicallyAcquiredAntiquities) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	var variant string
	switch ctx.NpcID {
	case eaaHerminiusNPC:
		variant = e.selectHerminiusVariant(p)
	case eaaRegulusNPC:
		variant = e.selectRegulusVariant(p)
	case eaaArtimaNPC:
		variant = e.selectArtimaVariant(p)
	case eaaHaigNPC:
		variant = e.selectHaigVariant(p)
	case eaaBettyNPC:
		variant = e.selectBettyVariant(p)
	}
	if variant == "" {
		return nil
	}
	return p81Variant(eaaPage, variant)
}

func (e *ethicallyAcquiredAntiquities) selectHerminiusVariant(p *game.Player) string {
	stage := e.quest.GetStage(p)
	switch {
	case stage < eaaStageStarted:
		return ""
	case stage >= eaaStageReturn:
		return eaaVHerminiusFinal
	case stage >= eaaStageInvestigate:
		return eaaVHerminiusClues
	}
	return eaaVHerminiusIntro
}

// Shared NPCs are only claimed inside EAA's own mandatory
// dialogue window. Outside it (and after completion) the
// next quest's variant hook or the default page must run.

func (e *ethicallyAcquiredAntiquities) selectRegulusVariant(p *game.Player) string {
	stage := e.quest.GetStage(p)
	// Twilight's Promise's quetzal keeper: stages 8-9.
	if stage < eaaStageRegulus || stage >= eaaStageCrew || e.quest.IsComplete(p) {
		return ""
	}
	if stage > eaaStageRegulus {
		return eaaVRegulusAgain
	}
	return eaaVRegulusFirst
}

func (e *ethicallyAcquiredAntiquities) selectFortisCrewVariant(p *game.Player) string {
	stage := e.quest.GetStage(p)
	// Cothon crew: stages 10-15.
	if stage < eaaStageCrew || stage >= eaaStagePortSarim || e.quest.IsComplete(p) {
		return ""
	}
	if stage >= eaaStageReturnSails {
		return eaaVFortisReturned
	}
	if stage >= eaaStageRepair {
		if p81Has(p, eaaSailsItem, 1) {
			return eaaVFortisWithSails
		}
		return eaaVFortisAgreed
	}
	if p.GetAttribute(eaaDeclinedFavourAtt) == true {
		return eaaVFortisDeclined
	}
	return eaaVFortisFirst
}

func (e *ethicallyAcquiredAntiquities) selectSarimCrewVariant(p *game.Player) string {
	stage := e.quest.GetStage(p)
	// Port Sarim crew: stages 16-17.
	if stage < eaaStagePortSarim || stage >= eaaStageBetty || e.quest.IsComplete(p) {
		return ""
	}
	if stage > eaaStagePortSarim {
		return eaaVSarimAgain
	}
	return eaaVSarimFirst
}

func (e *ethicallyAcquiredAntiquities) selectArtimaVariant(p *game.Player) string {
	stage := e.quest.GetStage(p)
	// Artima: stages 12-13.
	if stage < eaaStageRepair || stage >= eaaStageReturnSails {
		return ""
	}
	// She can only replace sails from a tattered pair;
	// without one the crew hands them out.
	if !p81Has(p, eaaTatteredSailsItem, 1) {
		return ""
	}
	if e.hasFlag(p, eaaBitFixedSails) {
		return eaaVArtimaLost
	}
	if e.hasFlag(p, eaaBitCraftingFavourAsked) {
		return eaaVArtimaDeclined
	}
	return eaaVArtimaFirst
}

func (e *ethicallyAcquiredAntiquities) selectBettyVariant(p *game.Player) string {
	stage := e.quest.GetStage(p)
	// Hand in the Sand's Betty: stages 18-23; once Haig has
	// been visited (24+), her "after visiting" page.
	if stage < eaaStageBetty || e.quest.IsComplete(p) {
		return ""
	}
	// Plugins load alphabetically, so this selector runs
	// before Hand in the Sand's: leave Betty to it while one
	// of its pages applies (the vial, the lens, the serum),
	// or a player doing both quests could never finish that
	// one.
	request := map[string]any{"player": p, "variant": nil}
	e.rt.emitEvent("hand-in-the-sand:betty-page", request)
	if variant, _ := request["variant"].(string); variant != "" {
		return ""
	}
	if stage >= eaaStageStoreroom {
		return eaaVBettyAfterHaig
	}
	if stage >= eaaStageReadNotes {
		return eaaVBettyAgain
	}
	return eaaVBettyFirst
}

func (e *ethicallyAcquiredAntiquities) selectHaigVariant(p *game.Player) string {
	stage := e.quest.GetStage(p)
	// Dig Site and Bone Voyage's Haig: stages 22-35, then
	// his "after arranging the diadem's return" page (36-37).
	if stage < eaaStageHaig || e.quest.IsComplete(p) {
		return ""
	}
	if stage >= eaaStageReturn {
		return eaaVHaigReturn
	}
	if stage >= eaaStageConfront {
		return eaaVHaigFound
	}
	if stage >= eaaStageStoreroom {
		return eaaVHaigAgain
	}
	return eaaVHaigFirst
}

// answerCondition answers the wiki prose conditions from
// the player's quest state. The plugins condition event
// carries no pages, so scope by the page's own step ids
// and the NPCs this quest claims.
func (e *ethicallyAcquiredAntiquities) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.StepID == "" {
		return nil
	}
	p := event.Player
	stage := e.quest.GetStage(p)
	full := p81FreeSlots(p) == 0
	switch event.StepID {
	case "CAzpP4":
		return p81Answer(!e.meetsRequirements(p))
	case "MBl5US":
		return p81Answer(e.meetsRequirements(p))
	case "Qeeq6m":
		return p81Answer(stage < eaaStageClue)
	case "UWPNbs":
		return p81Answer(stage >= eaaStageClue && stage < eaaStageRegulus)
	case "SsFS8H":
		return p81Answer(stage >= eaaStageRegulus && stage < eaaStageConfront)
	case "WPK1ZO":
		return p81Answer(stage >= eaaStageConfront)
	case eaaCitizenLeadStep:
		return p81Answer(e.informantRole(p) == "citizen")
	case eaaTouristLeadStep:
		return p81Answer(e.informantRole(p) == "tourist")
	case "LgTVfY", "jVFeXW":
		return p81Answer(!e.isQuestComplete(p, "one_small_favour"))
	case "Vr0XnM", "wQ6LNT":
		return p81Answer(e.isQuestComplete(p, "one_small_favour"))
	case "1yeeSP", "Y9Jo6i", "2mcH7X", "4TczKs", "krLq4g":
		return p81Answer(full)
	case "bnZg2R", "94fUqn", "pVAcnS":
		return p81Answer(!full)
	case "t_CApx":
		return p81Answer(p81Has(p, eaaTatteredSailsItem, 1))
	case "QbESwT":
		return p81Answer(!p81Has(p, eaaTatteredSailsItem, 1) &&
			!p81Has(p, eaaSailsItem, 1) && !full)
	case "jcDmva":
		return p81Answer(p.GetAttribute(eaaPendingSailsAttr) == true)
	case "zMEiLB":
		return p81Answer(p81Has(p, eaaBettysNotesItem, 1))
	case "HItAxB":
		return p81Answer(!p81Has(p, eaaBettysNotesItem, 1))
	}
	return nil
}

// handleStartHook is the quest-start slug on the display's
// "Yes." option.
func (e *ethicallyAcquiredAntiquities) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != eaaStartHook || e.quest.GetStage(event.Player) != 0 {
		return
	}
	e.quest.SetStage(event.Player, eaaStageStarted)
	event.Player.SendMessage("You've started a new quest: <col=081190>Ethically Acquired Antiquities</col>")
}

func (e *ethicallyAcquiredAntiquities) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if e.isCrew(event.Player, event.NPCID) &&
		e.quest.GetStage(event.Player) == eaaStageCrew && event.Option == "Not right now." {
		event.Player.SetAttribute(eaaDeclinedFavourAtt, true)
	}
}

// handleDialogueLine: lines that mark a milestone. Line
// events fire while a run of lines is queued, so state
// that the capture changes as a line appears goes in
// Before.
func (e *ethicallyAcquiredAntiquities) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	stage := e.quest.GetStage(p)
	at := func(expected string, action func()) {
		if text == expected {
			event.Before = action
		}
	}
	switch {
	case npcID == eaaHerminiusNPC:
		if stage == eaaStageStarted {
			at(eaaHerminiusStartedLine, func() { e.advanceStage(p, eaaStageInvestigate) })
		}
		// The display's second look leads to the visitors
		// once the tools were seen too.
		if stage == eaaStageInvestigate {
			at(eaaDisplayAgainLine, func() {
				if e.hasFlag(p, eaaBitInvestigatedTools) && e.hasFlag(p, eaaBitInvestigatedDisplay) {
					e.advanceStage(p, eaaStageClue)
				}
			})
		}
	case npcID == eaaHaigNPC:
		if stage == eaaStageHaig {
			at(eaaHaigDenialLine, func() { e.advanceStage(p, eaaStageStoreroom) })
		}
		if stage >= eaaStageConfront && stage < eaaStageCutscene && text == eaaHaigConfrontedLine {
			event.After = func() { e.beginInterrogation(p) }
		}
		if stage == eaaStageCutsceneEnd {
			at(eaaHaigReturnLine, func() { e.advanceStage(p, eaaStageReturn) })
		}
	case npcID == eaaRegulusNPC:
		if stage == eaaStageRegulus {
			at(eaaRegulusLeadLine, func() { e.advanceStage(p, eaaStageCrew) })
		}
	case npcID == eaaArtimaNPC:
		if stage == eaaStageRepair {
			at(eaaArtimaFavourLine, func() {
				e.setFlag(p, eaaBitCraftingFavourAsked, eaaCraftingFavourVarbit)
			})
		}
		for _, line := range eaaArtimaStitchLines {
			if text == line {
				npc := event.NPC
				event.Before = func() { e.stitch(p, npc, text) }
			}
		}
		at(eaaArtimaRepairedLine, func() { e.repairSails(p) })
	case npcID == eaaBettyNPC:
		// The notes action advances the stage, so a full bag
		// cannot skip the hand-over.
	case e.isCrew(p, npcID):
		// The Port Sarim lines are typed "Trader Crewmember";
		// Trader Stan keeps his own head.
		if e.npcName(p, npcID) == "Trader Stan" && event.Step.HasSpeaker {
			id, name := npcID, "Trader Stan"
			event.SpeakerID = &id
			event.SpeakerName = &name
		}
		if stage == eaaStageCrew {
			at(eaaCrewFavourLine, func() {
				e.setFlag(p, eaaBitCrewFavourAsked, eaaCrewFavourVarbit)
			})
		}
		if stage == eaaStageReturnSails {
			at(eaaCrewPortSarimLine, func() { e.advanceStage(p, eaaStagePortSarim) })
		}
		if stage == eaaStagePortSarim {
			at(eaaSarimRunesLine, func() { e.advanceStage(p, eaaStageBetty) })
		}
	default:
		visitor, ok := eaaVisitors[e.npcName(p, npcID)]
		if ok && stage == eaaStageClue && eaaWithin(p, eaaGrandMuseum) {
			if eaaVisitorNoLeadLines[text] {
				event.Before = func() { e.setFlag(p, visitor.bit, visitor.varbit) }
			}
			if strings.HasPrefix(text, "They left through the front door and turned right") {
				event.Before = func() {
					e.setFlag(p, visitor.bit, visitor.varbit)
					e.advanceStage(p, eaaStageRegulus)
				}
			}
		}
	}
}

// handleChosenCondition: condition branches that carry
// side effects, scoped by the speaker and the page's step
// ids.
func (e *ethicallyAcquiredAntiquities) handleChosenCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !e.isCrew(event.Player, event.NPCID) {
		return
	}
	if event.StepID == "1yeeSP" {
		event.Player.SetAttribute(eaaPendingSailsAttr, true)
	}
	if event.StepID == "bnZg2R" {
		event.Player.SetAttribute(eaaPendingSailsAttr, false)
	}
}

// handleAction: action/message steps that hand items over,
// with the item box the capture shows.
func (e *ethicallyAcquiredAntiquities) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	if event.Kind == "message" && eaaIsQuestPage(event.Pages) {
		if item, ok := eaaMessageBoxes[stepID]; ok {
			event.Handled = true
			if item == 0 {
				event.Box = &game.NpcDialogueBox{Statement: true}
			} else {
				event.Box = &game.NpcDialogueBox{Items: []int{item}}
			}
		}
	}
	switch {
	case e.isCrew(p, npcID) && eaaSailsGivenSteps[stepID]:
		if !p81Has(p, eaaTatteredSailsItem, 1) {
			p81Give(p, eaaTatteredSailsItem, 1)
		}
		if !p81Has(p, eaaTatteredSailsItem, 1) {
			return
		}
		e.setFlag(p, eaaBitGivenSails, eaaGivenSailsVarbit)
		p.SetAttribute(eaaPendingSailsAttr, false)
		e.advanceStage(p, eaaStageRepair)
	case npcID == eaaArtimaNPC && (stepID == eaaSailsRepairedStep || stepID == eaaSailsReplacedStep):
		e.repairSails(p)
	case e.isCrew(p, npcID) && stepID == eaaSailsReturnedStep:
		if p81Has(p, eaaSailsItem, 1) {
			p81Delete(p, eaaSailsItem, 1)
		}
		e.advanceStage(p, eaaStageReturnSails)
	case npcID == eaaBettyNPC && eaaNotesGivenSteps[stepID]:
		if !p81Has(p, eaaBettysNotesItem, 1) {
			p81Give(p, eaaBettysNotesItem, 1)
		}
		e.setFlag(p, eaaBitGivenNotes, eaaGivenNotesVarbit)
		e.advanceStage(p, eaaStageReadNotes)
	case npcID == eaaHaigNPC && stepID == eaaCrateSearchStep:
		e.advanceStage(p, eaaStageSearchCrate)
		e.advanceStage(p, eaaStageConfront)
	case npcID == eaaHerminiusNPC && stepID == eaaCompleteStep:
		if !e.quest.IsComplete(p) {
			e.quest.Complete(p, CompleteOptions{})
		}
	}
}

// stitch: Artima's three stitching lines play on their
// own, four ticks each, as she works.
func (e *ethicallyAcquiredAntiquities) stitch(p *game.Player, artima *game.NPC, text string) {
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	if text == eaaArtimaStitchLines[0] && p81Has(p, eaaTatteredSailsItem, 1) {
		p81Delete(p, eaaTatteredSailsItem, 1)
	}
	manager.Advance()
	line := manager.GetCurrent()
	if sender := p81SenderOf(p); sender != nil {
		sender.SendString("", (231<<16)|5)
		sender.SendInterfaceFlagsRange((231<<16)|5, -1, -1, 0)
	}
	if artima != nil {
		artima.PerformAnimation(eaaArtimaStitchAnim, 0)
	}
	e.rt.p81Later(p, eaaArtimaStitchTicks, func() {
		if manager.GetCurrent() == line {
			manager.Advance()
		}
	})
}

func (e *ethicallyAcquiredAntiquities) repairSails(p *game.Player) {
	if p81Has(p, eaaTatteredSailsItem, 1) {
		p81Delete(p, eaaTatteredSailsItem, 1)
	}
	if !p81Has(p, eaaSailsItem, 1) {
		p81Give(p, eaaSailsItem, 1)
	}
	if !e.hasFlag(p, eaaBitFixedSails) {
		e.setFlag(p, eaaBitFixedSails, eaaFixedSailsVarbit)
	}
}

// ---- the Grand Museum ----

func eaaObjectID(event *plugins.ObjectInteractionEvent) int {
	if event.Definition != nil {
		return event.Definition.ID()
	}
	return event.ObjectID
}

func (e *ethicallyAcquiredAntiquities) inspectEmptyDisplay(event *plugins.ObjectInteractionEvent) bool {
	if eaaObjectID(event) != eaaEmptyDisplayObject {
		return false
	}
	event.Handled = true
	p := event.Player
	stage := e.quest.GetStage(p)
	switch {
	case stage == 0:
		e.showDisplayNotice(p)
	case stage == eaaStageInvestigate:
		e.setFlag(p, eaaBitInvestigatedDisplay, eaaInvestigatedDisplayVbit)
		e.rt.startTranscript(p, eaaHerminiusNPC, eaaPage, eaaVDisplayAgain, nil)
	case stage < eaaStageClue:
		e.rt.startTranscript(p, eaaHerminiusNPC, eaaPage, eaaVDisplayStart, nil)
	}
	return true
}

// showDisplayNotice: the display's notice, then (four
// ticks on, as captured) the player's thought.
func (e *ethicallyAcquiredAntiquities) showDisplayNotice(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(eaaDisplayInterface)
		sender.SendClientScript(eaaDisplayScript,
			game.ClientScriptString("Xerna's Diadem"), game.ClientScriptInt(53130),
			game.ClientScriptString("Be aware that the diadem normally displayed here was recently stolen. The Grand Museum is willing to pay a high price for information that leads to its return."),
			game.ClientScriptInt(-3), game.ClientScriptInt(135), game.ClientScriptInt(0),
			game.ClientScriptInt(1938), game.ClientScriptInt(0), game.ClientScriptInt(560),
			game.ClientScriptInt(0))
	}
	e.rt.p81Later(p, eaaDisplayNoticeTicks, func() {
		if !p.IsRegistered() || e.quest.GetStage(p) != 0 {
			return
		}
		if p.GetInterfaceId() == eaaDisplayInterface {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
		}
		e.rt.startTranscript(p, eaaHerminiusNPC, eaaPage, eaaVDisplayStart, nil)
	})
}

func (e *ethicallyAcquiredAntiquities) inspectDiademDisplay(event *plugins.ObjectInteractionEvent) bool {
	if eaaObjectID(event) != eaaDiademDisplayObject {
		return false
	}
	event.Handled = true
	p := event.Player
	p.SendMessage("The diadem on display here dates back to the earliest days of Varlamore. It was made for the hero Xerna and it is believed she wore it when she wed her long-time companion, Quoatlos.")
	p.SendMessage("While the diadem was safely displayed here for many years, it was recently stolen by an unknown party. However, thanks to a helpful adventurer, the diadem was quickly recovered.")
	return true
}

func (e *ethicallyAcquiredAntiquities) investigateTools(event *plugins.ObjectInteractionEvent) bool {
	if eaaObjectID(event) != eaaToolsObject {
		return false
	}
	p := event.Player
	if e.quest.GetStage(p) != eaaStageInvestigate {
		return false
	}
	event.Handled = true
	e.setFlag(p, eaaBitInvestigatedTools, eaaInvestigatedToolsVbit)
	e.rt.startTranscript(p, eaaHerminiusNPC, eaaPage, eaaVTools, nil)
	return true
}

// talkToVisitor: any Citizen, Tourist or Academic on the
// museum floor: a greeting by kind, then either the lead
// (one citizen-or-tourist kind per player) or one of the
// Wiki's random no-leads.
func (e *ethicallyAcquiredAntiquities) talkToVisitor(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	name := e.npcName(p, npcID)
	if _, ok := eaaVisitors[name]; !ok || e.quest.GetStage(p) != eaaStageClue ||
		!eaaWithin(p, eaaGrandMuseum) {
		return false
	}
	event.Handled = true
	e.rt.startTranscriptSelect(p, npcID, eaaPage, eaaVVisitorNothing, event.NPC,
		func([]definition.DialogueStep) []definition.DialogueStep {
			return e.visitorSteps(p, name)
		})
	return true
}

func (e *ethicallyAcquiredAntiquities) visitorSteps(p *game.Player, name string) []definition.DialogueStep {
	spokenBy := func(steps []definition.DialogueStep) []definition.DialogueStep {
		out := make([]definition.DialogueStep, len(steps))
		for i, step := range steps {
			out[i] = step
			if step.Type == "line" {
				out[i].Speaker = name
				out[i].HasSpeaker = true
			}
		}
		return out
	}
	clue := e.variantSteps(eaaVVisitorClue)
	nothing := e.variantSteps(eaaVVisitorNothing)
	var greeting definition.DialogueStep
	if name == "Tourist" {
		if len(clue) > 1 {
			greeting = clue[1]
		}
	} else if len(nothing) > 1 {
		greeting = nothing[1]
	}
	opening := spokenBy([]definition.DialogueStep{
		{PlayerText: "Hello there.", HasPlayer: true},
		greeting,
		{PlayerText: eaaVisitorQuestionLine, HasPlayer: true},
	})
	kind := eaaVisitors[name].kind
	if kind == e.informantRole(p) {
		leadID := eaaTouristLeadStep
		if kind == "citizen" {
			leadID = eaaCitizenLeadStep
		}
		var lead []definition.DialogueStep
		if step := eaaStepByID(clue, leadID); step != nil {
			lead = step.Steps
		}
		tail := []definition.DialogueStep{}
		if len(clue) > 4 {
			tail = append(tail, clue[3], clue[4])
		}
		tail = append(tail, lead...)
		return append(opening, spokenBy(tail)...)
	}
	id := eaaNoLeadSteps[p81RandInt(len(eaaNoLeadSteps))]
	var branch []definition.DialogueStep
	if step := eaaStepByID(nothing, id); step != nil {
		branch = step.Steps
	}
	return append(opening, spokenBy(branch)...)
}

// ---- the charter crews, Betty and the Varrock Museum ----

// talkToTraderCrewmember: the charter crew's Talk-to is
// their charter transcript, so play the quest variant
// first while EAA needs them: any crewmember at the
// Cothon, Trader Stan or a crewmember at the Port Sarim
// dock. Everyone else, and completed quests, fall through
// to the charter transcript.
func (e *ethicallyAcquiredAntiquities) talkToTraderCrewmember(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	variant := ""
	switch {
	case eaaWithin(p, eaaCothon):
		variant = e.selectFortisCrewVariant(p)
	case eaaWithin(p, eaaPortSarimDock):
		variant = e.selectSarimCrewVariant(p)
	}
	if variant == "" {
		return false
	}
	event.Handled = true
	e.rt.startTranscript(p, npcID, eaaPage, variant, event.NPC)
	return true
}

// handleSailsOnCrewmember: using the repaired sails on a
// Cothon crewmember opens the hand-over.
func (e *ethicallyAcquiredAntiquities) handleSailsOnCrewmember(event *plugins.PluginItemOnNpcEvent) {
	if event.ItemID != eaaSailsItem || !e.isCrew(event.Player, event.NpcID) ||
		!eaaWithin(event.Player, eaaCothon) {
		return
	}
	event.Handled = true
	if e.quest.GetStage(event.Player) >= eaaStageReturnSails {
		return
	}
	e.rt.startTranscript(event.Player, event.NpcID, eaaPage, eaaVFortisWithSails, event.Target)
}

// readBettyNotes: Betty's notes open their paper; the
// first read moves the hunt to Varrock.
func (e *ethicallyAcquiredAntiquities) readBettyNotes(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	event.Handled = true
	if sender := p81SenderOf(p); sender != nil {
		for child := 5; child <= 16; child++ {
			sender.SendString(eaaNotesLines[child], (eaaNotesInterface<<16)|child)
		}
	}
	if e.quest.GetStage(p) == eaaStageReadNotes {
		e.quest.SetStage(p, eaaStageHaig)
		e.readingNotes[p] = true
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(eaaNotesInterface)
	}
	return true
}

func (e *ethicallyAcquiredAntiquities) handleInterfaceClosed(payload any) {
	event, ok := payload.(*game.InterfaceClosedEvent)
	if !ok || event == nil || event.InterfaceID != eaaNotesInterface ||
		!e.readingNotes[event.Player] {
		return
	}
	delete(e.readingNotes, event.Player)
	e.rt.startTranscript(event.Player, eaaBettyNPC, eaaPage, eaaVNotesFirst, nil)
}

// talkToCuratorHaig: Dig Site's variant hook owns Haig
// whenever its own quest has not started, so claim his
// Talk-to while EAA needs him. A cutscene cut short by a
// logout resumes with its ending.
func (e *ethicallyAcquiredAntiquities) talkToCuratorHaig(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != eaaHaigNPC {
		return false
	}
	p := event.Player
	stage := e.quest.GetStage(p)
	if stage < eaaStageHaig || stage >= eaaStageReturn || e.running[p] != nil {
		return false
	}
	event.Handled = true
	if stage >= eaaStageCutscene {
		e.advanceStage(p, eaaStageCutsceneEnd)
		e.playAfterCutscene(p)
		return true
	}
	e.rt.startTranscript(p, eaaHaigNPC, eaaPage, e.selectHaigVariant(p), event.NPC)
	return true
}

// pickCuratorPocket: pickpocketing Haig during the
// storeroom step always yields the key.
func (e *ethicallyAcquiredAntiquities) pickCuratorPocket(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != eaaHaigNPC {
		return false
	}
	p := event.Player
	if e.quest.GetStage(p) != eaaStageStoreroom || p81Has(p, eaaStoreroomKeyItem, 1) {
		return false
	}
	event.Handled = true
	p.PerformAnimation(eaaPickpocketAnim, 0)
	p81Give(p, eaaStoreroomKeyItem, 1)
	e.rt.startTranscript(p, eaaHaigNPC, eaaPage, eaaVHaigPickpocket, event.NPC)
	return true
}

// handleStoreroomDoor: the storeroom door lets its key
// holder through and shuts behind them: the open door
// shows for two ticks while the player walks the doorway,
// as captured.
func (e *ethicallyAcquiredAntiquities) handleStoreroomDoor(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.ObjectID != eaaStoreroomDoorObject {
		return
	}
	p, object := request.Player, request.Object
	if p == nil || object == nil {
		return
	}
	location := object.Location()
	if location.X != eaaStoreroomDoorTile.X || location.Y != eaaStoreroomDoorTile.Y {
		return
	}
	request.Handled = true
	_, destination, crossing := doors.CrossingFor(object.Type(), object.Face(), location, p.Location())
	if !crossing || p.GetAttribute("agility.obstacle") != nil {
		return
	}
	entering := destination.X == location.X && destination.Y == location.Y
	if entering && !p81Has(p, eaaStoreroomKeyItem, 1) {
		p.SendMessage("The door is locked.")
		return
	}
	sender := p81SenderOf(p)
	if entering {
		p.SendMessage("You use the key to unlock the door.")
		if sender != nil {
			sender.SendSound(eaaDoorUnlockSound, 1, 0)
		}
	}
	face := object.Face()
	if swap := eaaSenderOf(p); swap != nil {
		swap.SendObject(eaaStoreroomDoorOpenObj, location.X, location.Y-1, location.Z, 0, 0)
		swap.SendObject(eaaStoreroomDoorwayObj, location.X, location.Y, location.Z, 0, face)
	}
	if sender != nil {
		sender.SendSound(eaaDoorOpenSound, 1, 0)
	}
	p81WalkTo(p, destination, nil)
	e.rt.p81Later(p, eaaDoorResetTicks, func() {
		if swap := eaaSenderOf(p); swap != nil {
			swap.SendObjectRemoval(eaaStoreroomDoorOpenObj, location.X, location.Y-1, location.Z, 0, 0)
			swap.SendObject(eaaStoreroomDoorObject, location.X, location.Y, location.Z, 0, face)
		}
	})
}

func (e *ethicallyAcquiredAntiquities) searchDiademCrate(event *plugins.ObjectInteractionEvent) bool {
	if eaaObjectID(event) != eaaDiademCrateObject {
		return false
	}
	p := event.Player
	if e.quest.GetStage(p) < eaaStageStoreroom {
		return false
	}
	// Claim every later search too, so repeat clicks never
	// replay the find.
	event.Handled = true
	if e.quest.GetStage(p) < eaaStageConfront {
		e.rt.startTranscript(p, eaaHaigNPC, eaaPage, eaaVHaigCrate, nil)
	}
	return true
}

func (e *ethicallyAcquiredAntiquities) searchFlavourCrates(event *plugins.ObjectInteractionEvent) bool {
	if eaaObjectID(event) != eaaFlavourCratesObject {
		return false
	}
	p := event.Player
	if e.quest.GetStage(p) < eaaStageStoreroom {
		return false
	}
	event.Handled = true
	e.rt.startTranscript(p, eaaHaigNPC, eaaPage, eaaVHaigCrates, nil)
	return true
}

// ---- the interrogation and Haig's story ----

func (e *ethicallyAcquiredAntiquities) cameraOn(p *game.Player, look CameraTile) {
	e.scenes.Camera(p, CameraTile{X: 3257, Y: 3449, Height: 221}, look, DefaultCameraRates)
}

func eaaLookAtHaig() CameraTile   { return CameraTile{X: 3256, Y: 3449, Height: 220} }
func eaaLookAtPlayer() CameraTile { return CameraTile{X: 3258, Y: 3449, Height: 220} }

func (e *ethicallyAcquiredAntiquities) turn(p *game.Player, yaw int) {
	if sender := eaaSenderOf(p); sender != nil {
		sender.SendCameraRotateBy(0, yaw, eaaTurnCycles, protocol.CameraEasingLinear)
	}
}

func (e *ethicallyAcquiredAntiquities) later(state *eaaSceneState, ticks int, fn func()) {
	e.scenes.Later(state, ticks, fn)
}

// eaaSceneLine is one played scene line; before acts as
// it appears.
type eaaSceneLine struct {
	player bool
	text   string
	before func()
}

// play plays scene lines in order; each step can act as
// its line appears.
func (e *ethicallyAcquiredAntiquities) play(p *game.Player, steps []eaaSceneLine, done func()) {
	state := e.running[p]
	if state == nil {
		return
	}
	if len(steps) == 0 {
		if done != nil {
			done()
		}
		return
	}
	state.resume = func() { e.play(p, steps, done) }
	step := steps[0]
	if step.before != nil {
		step.before()
	}
	chain := game.NewDialogueChainBuilder()
	if step.player {
		chain.Add(game.NewPlayerDialogue(0, step.text))
	} else {
		chain.Add(game.NewNpcDialogue(0, eaaHaigActorNPC, step.text))
	}
	rest := steps[1:]
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		e.play(p, rest, done)
	})))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

// eaaSceneLineOf is a transcript line as a scene step.
func eaaSceneLineOf(step definition.DialogueStep, before func()) eaaSceneLine {
	if step.HasPlayer {
		return eaaSceneLine{player: true, text: step.PlayerText, before: before}
	}
	text := step.Text
	if !step.HasText {
		text = step.NPCText
	}
	return eaaSceneLine{text: text, before: before}
}

func (e *ethicallyAcquiredAntiquities) beginInterrogation(p *game.Player) {
	if e.running[p] != nil {
		return
	}
	state := &eaaSceneState{}
	e.running[p] = state
	e.scenes.Controls(p, true, true)
	e.scenes.Hold(p)
	e.scenes.Fade(p, true)
	e.later(state, 2, func() {
		deny := false
		state.scene = e.scenes.Open(p, "ethically-acquired-antiquities",
			[]SceneBounds{eaaVarrockMuseum},
			SceneRules{CanAttack: func(attacker, target game.AreaActor, method any) *bool {
				return &deny
			}}, OpenOptions{})
		e.scenes.Place(p, SourceTile{X: eaaConfrontTile.X, Y: eaaConfrontTile.Y, Z: 0})
		face := game.Location{X: eaaConfrontTile.X - 1, Y: eaaConfrontTile.Y, Z: 0}
		p.SetPositionToFace(&face)
		haigFace := SourceTile{X: eaaConfrontTile.X, Y: eaaConfrontTile.Y, Z: 0}
		state.haig = e.scenes.Actor(state.scene, eaaHaigActorNPC,
			SourceTile{X: eaaConfrontHaigTile.X, Y: eaaConfrontHaigTile.Y, Z: 0}, &haigFace)
	})
	e.later(state, 3, func() { e.cameraOn(p, eaaLookAtHaig()) })
	e.later(state, 4, func() { e.scenes.Fade(p, false) })
	e.later(state, 6, func() {
		e.setShame(p, eaaShameStart)
		e.cameraOn(p, eaaLookAtHaig())
		e.play(p, e.openingSteps(p, state), func() { e.shameRound(p) })
	})
	e.later(state, 1, func() { e.watch(p, state) })
}

// openingSteps is the recorded opening, from the
// transcript's lines, with the capture's camera and meter.
func (e *ethicallyAcquiredAntiquities) openingSteps(p *game.Player, state *eaaSceneState) []eaaSceneLine {
	lines := eaaStepsAfter(e.variantSteps(eaaVHaigFound), eaaInterrogStartStep)
	opening := lines
	for i, step := range lines {
		if step.Type == "choice" {
			opening = lines[:i]
			break
		}
	}
	cues := []func(){
		func() { e.cameraOn(p, eaaLookAtHaig()) },
		func() {
			if state.haig != nil {
				state.haig.PerformAnimation(eaaHaigTalkAnim, 0)
			}
		},
		func() { e.cameraOn(p, eaaLookAtPlayer()) },
		func() { e.cameraOn(p, eaaLookAtHaig()) },
		func() { e.cameraOn(p, eaaLookAtPlayer()) },
		func() {
			e.cameraOn(p, eaaLookAtHaig())
			e.advanceStage(p, eaaStageShame)
		},
		func() {
			e.cameraOn(p, eaaLookAtPlayer())
			if sender := p81SenderOf(p); sender != nil {
				sender.SendSubInterface(eaaOverlayUID, eaaShameInterface, 1)
			}
		},
		func() {
			e.turn(p, eaaTurnYaw)
			e.setShame(p, e.shame(p)+eaaShameOpening[0])
		},
		func() { e.turn(p, -eaaTurnYaw) },
		func() {
			e.turn(p, eaaTurnYaw)
			e.setShame(p, e.shame(p)+eaaShameOpening[1])
		},
	}
	out := make([]eaaSceneLine, len(opening))
	for i, step := range opening {
		var cue func()
		if i < len(cues) {
			cue = cues[i]
		}
		out[i] = eaaSceneLineOf(step, cue)
	}
	return out
}

// shameMenus is the transcript's argument options, in its
// fixed groups of three.
func (e *ethicallyAcquiredAntiquities) shameMenus() [][]definition.DialogueOptionStep {
	lines := eaaStepsAfter(e.variantSteps(eaaVHaigFound), eaaInterrogStartStep)
	var options []definition.DialogueOptionStep
	for _, step := range lines {
		if step.Type == "choice" {
			options = step.Options
			break
		}
	}
	var menus [][]definition.DialogueOptionStep
	for i := 0; i+3 <= len(options); i += 3 {
		menus = append(menus, options[i:i+3])
	}
	return menus
}

func eaaShameStep() int {
	return eaaShameStepMin + p81RandInt(eaaShameStepMax-eaaShameStepMin+1)
}

// shameRound: the capture shows +4..+9 for shaming
// options; the falls for the Wiki's "decrease" options
// and the order of menus are not recorded, so both are
// random (upstream's own note).
func (e *ethicallyAcquiredAntiquities) shameRound(p *game.Player) {
	state := e.running[p]
	if state == nil {
		return
	}
	if len(state.menus) == 0 {
		state.menus = e.shameMenus()
		rand.Shuffle(len(state.menus), func(i, j int) {
			state.menus[i], state.menus[j] = state.menus[j], state.menus[i]
		})
	}
	if len(state.menus) == 0 {
		return
	}
	menu := state.menus[0]
	state.menus = state.menus[1:]
	e.turn(p, -eaaTurnYaw)
	present := func() {
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		pairs := make([]any, 0, len(menu)*2)
		for _, option := range menu {
			option := option
			pairs = append(pairs, option.Text, plugins.PromptCallback(
				func(p *game.Player, index int, label string) {
					e.answerShame(p, option)
				}))
		}
		e.api.SendMultiChatboxPrompt(p, "Select an option", pairs...)
	}
	state.resume = present
	present()
}

func (e *ethicallyAcquiredAntiquities) answerShame(p *game.Player, option definition.DialogueOptionStep) {
	var said, reply *definition.DialogueStep
	if len(option.Steps) > 0 {
		said = &option.Steps[0]
	}
	if len(option.Steps) > 1 {
		reply = &option.Steps[1]
	}
	delta := eaaShameStep()
	if !eaaShameIncreaseOptions[option.Text] {
		delta = -delta
	}
	var steps []eaaSceneLine
	if said != nil {
		steps = append(steps, eaaSceneLineOf(*said, nil))
	} else {
		steps = append(steps, eaaSceneLine{player: true, text: option.Text})
	}
	if reply != nil {
		steps = append(steps, eaaSceneLineOf(*reply, func() {
			e.turn(p, eaaTurnYaw)
			e.setShame(p, e.shame(p)+delta)
		}))
	}
	e.play(p, steps, func() {
		switch {
		case e.shame(p) >= eaaShameMax:
			e.interrogationOver(p, true)
		case e.shame(p) <= 0:
			e.interrogationOver(p, false)
		default:
			e.shameRound(p)
		}
	})
}

func (e *ethicallyAcquiredAntiquities) interrogationOver(p *game.Player, passed bool) {
	variant := e.variantSteps(eaaVHaigFound)
	lines := eaaStepsAfter(variant, eaaInterrogStartStep)
	choiceAt := -1
	for i, step := range lines {
		if step.Type == "choice" {
			choiceAt = i
			break
		}
	}
	branchID := eaaInterrogFailStep
	if passed {
		branchID = eaaInterrogPassStep
	}
	var branch []definition.DialogueStep
	if step := eaaStepByID(variant, branchID); step != nil {
		branch = step.Steps
	}
	spoken := branch
	for i, step := range branch {
		if step.Type == "action" || step.Type == "end" {
			spoken = branch[:i]
			break
		}
	}
	var steps []eaaSceneLine
	if choiceAt >= 0 && choiceAt+1 < len(lines) {
		steps = append(steps, eaaSceneLineOf(lines[choiceAt+1], func() {
			if passed {
				e.advanceStage(p, eaaStageCutscene)
			}
			e.turn(p, -eaaTurnYaw)
			if sender := p81SenderOf(p); sender != nil {
				sender.CloseSubInterface(eaaOverlayUID)
			}
		}))
	}
	for i, step := range spoken {
		i := i
		steps = append(steps, eaaSceneLineOf(step, func() {
			if i%2 == 0 {
				e.cameraOn(p, eaaLookAtHaig())
			} else {
				e.cameraOn(p, eaaLookAtPlayer())
			}
		}))
	}
	e.play(p, steps, func() {
		if passed {
			e.flashback(p)
		} else {
			e.walkOut(p)
		}
	})
}

// flashback is Haig's story in the Grand Museum, with the
// capture's actors, timing and pans.
func (e *ethicallyAcquiredAntiquities) flashback(p *game.Player) {
	state := e.running[p]
	if state == nil {
		return
	}
	state.resume = nil
	e.scenes.Hold(p)
	e.scenes.Fade(p, true)
	var story []definition.DialogueStep
	for _, step := range eaaStepsAfter(e.variantSteps(eaaVHaigFound), eaaCutsceneBeginStep) {
		if step.Type == "line" {
			story = append(story, step)
		}
	}
	e.later(state, 2, func() {
		e.removeActors(state)
		p81Move(p, game.Location{X: 1712, Y: 3167, Z: 0})
		haigFace := SourceTile{X: 1702, Y: 3165, Z: 0}
		state.haig = e.scenes.Actor(state.scene, eaaHaigActorNPC,
			SourceTile{X: 1704, Y: 3165, Z: 0}, &haigFace)
		thiefFace := SourceTile{X: 1722, Y: 3164, Z: 0}
		state.thief = e.scenes.Actor(state.scene, eaaThiefActor,
			SourceTile{X: 1720, Y: 3164, Z: 0}, &thiefFace)
	})
	e.later(state, 3, func() {
		if sender := eaaSenderOf(p); sender != nil {
			motion := protocol.CameraMotionRates(232, 100, false)
			sender.SendCameraMoveTo(1712, 3160, 500, motion)
			sender.SendCameraLookAt(1702, 3166, 499, motion)
		}
	})
	e.later(state, 4, func() { e.scenes.Fade(p, false) })
	e.later(state, 6, func() {
		line := func(i int, before func()) eaaSceneLine {
			if i < len(story) {
				return eaaSceneLineOf(story[i], before)
			}
			return eaaSceneLine{before: before}
		}
		e.play(p, []eaaSceneLine{
			line(0, func() {
				if state.haig != nil {
					state.haig.PerformAnimation(eaaHaigTalkAnim, 0)
				}
			}),
			line(1, nil),
			line(2, func() {
				if state.haig != nil {
					face := game.Location{X: 1720, Y: 3165, Z: 0}
					state.haig.SetPositionToFace(&face)
				}
			}),
		}, func() { e.thiefAppears(p, state, story) })
	})
}

func (e *ethicallyAcquiredAntiquities) thiefAppears(p *game.Player, state *eaaSceneState, story []definition.DialogueStep) {
	state.resume = nil
	e.scenes.Hold(p)
	if state.haig != nil && state.haig.MovementQueue() != nil {
		state.haig.MovementQueue().AddSteps(game.Location{X: 1705, Y: 3164, Z: 0})
		state.haig.MovementQueue().AddSteps(game.Location{X: 1710, Y: 3164, Z: 0})
	}
	if state.thief != nil && state.thief.MovementQueue() != nil {
		state.thief.MovementQueue().AddSteps(game.Location{X: 1714, Y: 3164, Z: 0})
	}
	e.later(state, 1, func() {
		if sender := eaaSenderOf(p); sender != nil {
			sender.SendCameraMoveTo(1712, 3160, 300,
				protocol.CameraMotionCycles(210, protocol.CameraEasingEaseOutSine, false, true, false))
			sender.SendCameraLookAt(1712, 3168, 499,
				protocol.CameraMotionCycles(210, protocol.CameraEasingEaseOutSine, false, false, false))
		}
	})
	e.later(state, 7, func() {
		line := func(i int) eaaSceneLine {
			if i < len(story) {
				return eaaSceneLineOf(story[i], nil)
			}
			return eaaSceneLine{}
		}
		e.play(p, []eaaSceneLine{line(3), line(4)}, func() { e.fight(p, state, story) })
	})
}

func (e *ethicallyAcquiredAntiquities) fight(p *game.Player, state *eaaSceneState, story []definition.DialogueStep) {
	state.resume = nil
	e.scenes.Hold(p)
	if state.haig != nil {
		state.haig.SetMovementSteps(2)
		if state.haig.MovementQueue() != nil {
			state.haig.MovementQueue().AddSteps(game.Location{X: 1712, Y: 3164, Z: 0})
		}
	}
	if state.thief != nil && state.thief.MovementQueue() != nil {
		state.thief.MovementQueue().AddSteps(game.Location{X: 1713, Y: 3164, Z: 0})
	}
	e.later(state, 1, func() {
		if state.haig != nil {
			state.haig.SetMovementSteps(1)
			state.haig.PerformAnimation(eaaHaigPunchAnims[0], 0)
		}
		if state.thief != nil {
			state.thief.PerformAnimation(eaaThiefSwingAnim, 0)
		}
	})
	e.later(state, 2, func() {
		if state.haig != nil {
			state.haig.PerformAnimation(eaaHaigPunchAnims[1], 0)
		}
	})
	e.later(state, 3, func() {
		if state.haig != nil {
			state.haig.PerformAnimation(eaaHaigPunchAnims[2], 0)
		}
	})
	e.later(state, 4, func() {
		if state.thief != nil {
			state.thief.PerformAnimation(eaaThiefFallAnim, 0)
		}
	})
	e.later(state, 5, func() {
		line := func(i int) eaaSceneLine {
			if i < len(story) {
				return eaaSceneLineOf(story[i], nil)
			}
			return eaaSceneLine{}
		}
		e.play(p, []eaaSceneLine{line(5), line(6)}, func() { e.storyEnds(p, state) })
	})
}

func (e *ethicallyAcquiredAntiquities) storyEnds(p *game.Player, state *eaaSceneState) {
	state.resume = nil
	e.scenes.Hold(p)
	if state.haig != nil {
		state.haig.PerformAnimation(eaaPickupAnim, 0)
	}
	e.later(state, 3, func() {
		if state.haig != nil && state.haig.MovementQueue() != nil {
			state.haig.MovementQueue().AddSteps(game.Location{X: 1712, Y: 3161, Z: 0})
		}
	})
	e.later(state, 4, func() {
		e.advanceStage(p, eaaStageCutsceneEnd)
		e.scenes.Fade(p, true)
	})
	e.later(state, 6, func() { e.leaveScene(p, true) })
}

// leaveScene: back to Haig in the Varrock Museum: fade
// in, then (after the story) his reply.
func (e *ethicallyAcquiredAntiquities) leaveScene(p *game.Player, afterStory bool) {
	if e.running[p] == nil {
		return
	}
	e.endScene(p, false)
	e.scenes.Later(p, 2, func() { e.scenes.Fade(p, false) })
	if afterStory {
		e.scenes.Later(p, 4, func() { e.playAfterCutscene(p) })
	}
}

// walkOut: a failed interrogation fades back to the
// museum; talking to Haig again starts over.
func (e *ethicallyAcquiredAntiquities) walkOut(p *game.Player) {
	state := e.running[p]
	if state == nil {
		return
	}
	state.resume = nil
	e.scenes.Hold(p)
	e.scenes.Fade(p, true)
	e.later(state, 2, func() { e.leaveScene(p, false) })
}

func (e *ethicallyAcquiredAntiquities) playAfterCutscene(p *game.Player) {
	e.rt.startTranscriptSelect(p, eaaHaigNPC, eaaPage, eaaVHaigFound, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			return eaaStepsAfter(steps, eaaCutsceneEndStep)
		})
}

func (e *ethicallyAcquiredAntiquities) removeActors(state *eaaSceneState) {
	if state.scene != nil {
		for len(state.scene.Actors) > 0 {
			e.scenes.RemoveActor(state.scene, state.scene.Actors[0])
		}
	}
	state.haig, state.thief = nil, nil
}

// endScene ends any scene: actors gone, controls and
// camera back, the player back with Haig. The factory's
// OnEnd (sceneEnded) does the shared cleanup, including
// when the owner leaves the area on their own.
func (e *ethicallyAcquiredAntiquities) endScene(p *game.Player, logout bool) {
	state := e.running[p]
	if state == nil {
		return
	}
	if tasks := e.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(state)
	}
	if state.scene != nil {
		e.scenes.End(p, logout) // OnEnd cleans up
		return
	}
	e.sceneCleanup(p, logout)
}

func (e *ethicallyAcquiredAntiquities) sceneEnded(p *game.Player, scene *Scene, logout bool) {
	e.sceneCleanup(p, logout)
}

func (e *ethicallyAcquiredAntiquities) sceneCleanup(p *game.Player, logout bool) {
	state := e.running[p]
	if state == nil {
		return
	}
	delete(e.running, p)
	if tasks := e.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(state)
	}
	e.scenes.Controls(p, false, false)
	if sender := p81SenderOf(p); sender != nil {
		sender.CloseSubInterface(eaaOverlayUID)
	}
	p81Move(p, eaaSceneEndTile)
	face := game.Location{X: eaaSceneEndTile.X - 1, Y: eaaSceneEndTile.Y, Z: 0}
	p.SetPositionToFace(&face)
	if !logout {
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
	}
}

// watch: a scene dialogue or menu closed by the player
// (Escape, a click) comes back.
func (e *ethicallyAcquiredAntiquities) watch(p *game.Player, state *eaaSceneState) {
	if e.running[p] != state {
		return
	}
	if !e.scenes.ChatOpen(p) && state.resume != nil {
		state.resume()
	}
	e.later(state, 1, func() { e.watch(p, state) })
}

// ---- journal and reward ----

func (e *ethicallyAcquiredAntiquities) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= eaaStageComplete:
		return []string{
			"<str>I investigated the theft of Xerna's Diadem from the Grand</str>",
			"<str>Museum in Civitas illa Fortis and traced it to Curator Haig</str>",
			"<str>Halen in Varrock. I confronted him and he agreed to have the</str>",
			"<str>diadem returned to the Grand Museum.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= eaaStageReturn:
		return []string{
			"Haig Halen agreed to return Xerna's Diadem to the Grand Museum.",
			"",
			"I should tell <col=800000>Curator Herminius</col> in Civitas illa Fortis",
			"that the diadem is on its way back.",
		}
	case stage >= eaaStageShame:
		return []string{
			"I found Xerna's Diadem in the Varrock Museum storeroom.",
			"",
			"I should shame <col=800000>Curator Haig Halen</col> into admitting",
			"that he took it, until he agrees to return it.",
		}
	case stage >= eaaStageConfront:
		return []string{
			"I found Xerna's Diadem in a crate in the Varrock Museum",
			"storeroom, along with other stolen artefacts.",
			"",
			"I should confront <col=800000>Curator Haig Halen</col> about it.",
		}
	case stage >= eaaStageStoreroom:
		return []string{
			"Curator Haig Halen denied knowing anything about the diadem.",
			"",
			"I should pickpocket him for the storeroom key, then search the",
			"crate in the museum storeroom.",
		}
	case stage >= eaaStageHaig:
		return []string{
			"The runes Betty's notes described are those for Varrock",
			"Teleport, and the grey-haired man matches <col=800000>Curator Haig",
			"Halen</col> of the Varrock Museum.",
			"",
			"I should ask him about Xerna's Diadem.",
		}
	case stage >= eaaStageReadNotes:
		return []string{
			"Betty in Port Sarim gave me notes on the strange rune order",
			"the grey-haired man asked about.",
			"",
			"I should read <col=800000>Betty's notes</col>.",
		}
	case stage >= eaaStageBetty:
		return []string{
			"The trader crew in Port Sarim said the grey-haired man with",
			"the case headed north to buy runes.",
			"",
			"I should ask <col=800000>Betty</col> in her magic shop.",
		}
	case stage >= eaaStagePortSarim:
		return []string{
			"The man with the case sailed to Port Sarim.",
			"",
			"I should ask the trader crew at the southern dock there where",
			"he went.",
		}
	case stage >= eaaStageReturnSails:
		return []string{
			"The trader crew told me the grey-haired man with the case",
			"chartered a ship to Port Sarim.",
			"",
			"I should make my way to Port Sarim and ask about him there.",
		}
	case stage >= eaaStageRepair:
		lines := []string{
			"The trader crew in the Fortis Cothon asked me to get their",
			"tattered sails repaired in return for information.",
			"",
		}
		if e.hasFlag(p, eaaBitFixedSails) {
			lines = append(lines, "I should return the <col=800000>repaired sails</col> to the crew.")
		} else {
			lines = append(lines, "I should take the <col=800000>tattered sails</col> to Artima's crafting shop.")
		}
		return lines
	case stage >= eaaStageCrew:
		return []string{
			"Regulus Cento said the suspicious man headed east to the",
			"Fortis Cothon.",
			"",
			"I should ask a <col=800000>trader crewmember</col> there about him.",
		}
	case stage >= eaaStageRegulus:
		return []string{
			"Someone saw a shifty individual leave the Grand Museum and",
			"head towards the quetzal landing site.",
			"",
			"I should ask <col=800000>Regulus Cento</col> there.",
		}
	case stage >= eaaStageClue:
		return []string{
			"I found evidence the diadem was stolen by a professional",
			"thief and asked the museum visitors about it.",
			"",
			"I should follow the lead to the quetzal landing site.",
		}
	case stage >= eaaStageInvestigate:
		return []string{
			"Curator Herminius asked me to look around the museum for",
			"anything he might have missed.",
			"",
			"I should investigate the tools behind the display and then",
			"inspect the empty display again.",
		}
	case stage >= eaaStageStarted:
		return []string{
			"I inspected the empty display in the Grand Museum and spoke",
			"to <col=800000>Curator Herminius</col> about the stolen diadem.",
			"",
			"I should ask him how I can help.",
		}
	}
	return []string{
		"I can start this quest by investigating the <col=800000>Empty Display</col>",
		"on the ground floor of the Grand Museum in Civitas illa Fortis.",
		"",
		"I need 25 Thieving, and to have completed Children of the Sun",
		"and Shield of Arrav.",
	}
}

func (e *ethicallyAcquiredAntiquities) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillThieving, 6000)
	// registerQuest adds one coin; top the stack up to 5,000.
	giveReward(p, eaaCoinsItem, eaaCoinsReward-1)
	if p81Has(p, eaaBettysNotesItem, 1) {
		p81Delete(p, eaaBettysNotesItem, 1)
	}
	// The diadem appears back on display this long after
	// completion in the capture.
	e.rt.p81Later(p, eaaDiademReturnTicks, func() {
		if p.IsRegistered() && !e.hasFlag(p, eaaBitDiadem) {
			e.setFlag(p, eaaBitDiadem, eaaDiademVarbit)
		}
	})
}

// ---- login / logout ----

// syncSideVarbits mirrors the side flags. Older saves set
// the diadem early; it returns only on completion.
func (e *ethicallyAcquiredAntiquities) syncSideVarbits(payload any) {
	p := bootstrapPlayer(payload)
	if p == nil || p.IsBot {
		return
	}
	complete := e.quest.IsComplete(p)
	if e.hasFlag(p, eaaBitDiadem) != complete {
		if complete {
			p.SetAttribute(eaaFlagsAttr, e.flags(p)|eaaBitDiadem)
		} else {
			p.SetAttribute(eaaFlagsAttr, e.flags(p)&^eaaBitDiadem)
		}
	}
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	bits := e.flags(p)
	for _, pair := range eaaFlagVarbits {
		value := 0
		if bits&pair[0] != 0 {
			value = 1
		}
		sender.SendVarbit(pair[1], value)
	}
	sender.SendVarbit(eaaShameVarbit, e.shame(p))
}

func (e *ethicallyAcquiredAntiquities) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		e.rt.refreshQuestList(event.Player, false)
	}
}

func (e *ethicallyAcquiredAntiquities) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		e.endScene(event.Player, true)
	}
}

func registerEthicallyAcquiredAntiquities(rt *runtime, api *plugins.Api) *ethicallyAcquiredAntiquities {
	e := &ethicallyAcquiredAntiquities{
		rt: rt, api: api,
		running:      map[*game.Player]*eaaSceneState{},
		readingNotes: map[*game.Player]bool{},
	}
	e.scenes = NewQuestScenes(api, SceneOptions{OnEnd: e.sceneEnded})

	api.PersistAttribute(eaaFlagsAttr, 0)
	api.PersistAttribute(eaaInformantAttr)
	api.PersistAttribute(eaaShameAttr, 0)
	api.PersistAttribute(eaaPendingSailsAttr, false)
	api.PersistAttribute(eaaDeclinedFavourAtt, false)

	e.quest = rt.registerQuest(api, QuestDef{
		Key:             "ethically_acquired_antiquities",
		Name:            eaaPage,
		VarpID:          eaaVarp,
		HasVarp:         true,
		VarbitID:        eaaStageVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(eaaStageStarted),
		CompletionValue: intPtr(eaaStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 6000, Label: "Thieving"},
		},
		RewardItemID:    intPtr(eaaCoinsItem),
		ScrollItemID:    intPtr(eaaDiademItem),
		RewardItemLabel: "5,000 Coins",
		BuildJournal:    e.buildJournal,
		OnReward:        e.grantReward,
	})

	api.OnNpcDialogueVariant(e.selectVariant)
	api.OnNpcDialogueCondition(e.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", e.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", e.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", e.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:condition", e.handleChosenCondition)
	api.OnCustomEvent("npc-dialogue:action", e.handleAction)
	api.OnCustomEvent("interface:closed", e.handleInterfaceClosed)
	api.OnObjectInteractionNamed("Empty display", map[string]plugins.ObjectInteractionHandler{
		"Inspect": e.inspectEmptyDisplay,
	})
	api.OnObjectInteractionNamed("Xerna's Diadem", map[string]plugins.ObjectInteractionHandler{
		"Inspect": e.inspectDiademDisplay,
	})
	api.OnObjectInteractionNamed("Tools", map[string]plugins.ObjectInteractionHandler{
		"Investigate": e.investigateTools,
	})
	api.OnObjectInteractionNamed("Crate", map[string]plugins.ObjectInteractionHandler{
		"Search": e.searchDiademCrate,
	})
	api.OnObjectInteractionNamed("Crates", map[string]plugins.ObjectInteractionHandler{
		"Search": e.searchFlavourCrates,
	})
	api.OnCustomEvent("door:toggle", e.handleStoreroomDoor)
	api.OnNpcInteraction("Curator Haig Halen", map[string]plugins.NpcInteractionHandler{
		"Talk-to":    e.talkToCuratorHaig,
		"Pickpocket": e.pickCuratorPocket,
	})
	for name := range eaaVisitors {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": e.talkToVisitor,
		})
	}
	api.OnNpcsInteraction(eaaCrewNames, map[string]plugins.NpcInteractionHandler{
		"Talk-to": e.talkToTraderCrewmember,
	})
	api.OnItemActionNamed("Betty's notes", map[string]plugins.ItemActionHandler{
		"Read": e.readBettyNotes,
	}, nil)
	noted := false
	api.OnItemOnNpc(e.handleSailsOnCrewmember, &plugins.ItemUseFilter{Noted: &noted})
	api.OnCustomEvent("player:bootstrap-complete", e.syncSideVarbits)
	api.OnPlayerLogin(e.handleLogin)
	api.OnPlayerLogout(e.handleLogout)
	return e
}
