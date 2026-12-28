package quests

import (
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Royal Trouble (members), ported from
// RoyalTrouble.Quest.js (1,810 lines) plus
// Combat.RoyalTrouble.js (the Giant Sea Snake's 40 Slayer
// gate). The sequel to Throne of Miscellania. The words
// come from the "Royal Trouble" transcript page; this
// supplies the variant selector for King Vargas, Queen
// Sigrid, Prince Brand, Princess Astrid, Advisor Ghrim,
// the Miscellanian workers, the Etceterian citizens, the
// Sailor, the dungeon guard and the Etceterian hole
// guard, the start hook, the theft investigation, the
// dungeon access/scroll, the lift repair, the burnt
// diary, the meddling kids, the Giant Sea Snake, the
// heavy box/letter hand-ins and the completion reward.
//
// Stages: progress lives on varp 730
// (royal_questvarbits); the journal varbit is 2140
// royal_quest, started 10, complete 30. The cache splits
// the same varp into royal_misc (2141) and royal_etc
// (2142), so the investigation sub-progress is mirrored
// to 2141/2142 and the stage writes varbit 2140 only.
// Side state is mirrored to 2143-2158/2161 (villagers,
// mining prop, lift stage, ropeloc, chapters, diary
// reads, fires, platform, coal, kids cutscene, items
// returned, know-teens) so the cache multilocs redraw
// the repaired lift and the exit rope.
//
// Throne of Miscellania cross-reads: the relationship
// greetings and the diary's "[daughter/son]" depend on
// its persisted "throne-of-miscellania:partner" (0 =
// Astrid, 1 = Brand) and "throne-of-miscellania:married".
// The start hook requires Throne of Miscellania complete.
//
// Gaps/approximations (upstream's own, kept):
// - No instance engine: the Giant Sea Snake is an
//   owner-only spawn in the shared boss room rather than
//   an instance (killing it despawns it). The
//   meddling-kids scene plays the captured transcript
//   with its camera move and returns the player to
//   (2580, 10268); the snake room itself has no camera.
// - Doors 15204, steam-vent and rockfall damage are not
//   in capture 91, so they are not implemented. The lift
//   manual (7972) opens its captured two-page book from
//   the floor spawn or inventory.
// - "the burnt diary" Read shows the wiki diary text as
//   statement dialogues. Reading with all five chapters
//   advances the recorded stage to 100.
// - The "(Continues with Changing heirs dialogue.)"
//   markers close the chat instead of replaying Throne
//   of Miscellania's page.
// - Fisherman Frodi has no Royal Trouble transcript
//   variant in the pack, so only Gunnhild, Leif and
//   Magnus advance the theft investigation.
// - The 20,000 coins are handed over by Queen Sigrid's
//   transcript action, matching OSRS; the completion
//   scroll lists them as a reward line.
// - combatNpcIds has no Go QuestDef field, so the snake
//   is an ordinary owner-only spawn (as A Soul's Bane).
//
// Go seams named: the Fremennik name event
// ("fremennik-trials:name") has no Go answerer yet, so
// the display name is used; the heavy-box ground scan
// reads the ground-item manager's item list for the
// player's own copy.

const (
	rtrPage      = "Royal Trouble"
	rtrStartHook = "quest:royal-trouble:start"

	rtrVargasNPC       = 3668
	rtrSigridNPC       = 765
	rtrDungeonGuardNPC = 1099
	rtrHoleGuardNPC    = 1100
	rtrDonalNPC        = 1096
	rtrArmodNPC        = 1088
	rtrSnakeNPC        = 1101

	rtrVarp            = 730
	rtrVarbitQuest     = 2140
	rtrVarbitMisc      = 2141
	rtrVarbitEtc       = 2142
	rtrVarbitMiscVill  = 2143
	rtrVarbitEtcVill   = 2144
	rtrVarbitUsedProp  = 2145
	rtrVarbitLiftStage = 2146
	rtrVarbitRopeloc   = 2147
	rtrVarbitChapters  = 2148
	rtrVarbitDiaryRead = 2149 // +0..4
	rtrVarbitFires     = 2154
	rtrVarbitPlatform  = 2155
	rtrVarbitCoal      = 2156
	rtrVarbitKidsScene = 2157
	rtrVarbitReturned  = 2158
	rtrVarbitKnowTeens = 2161

	rtrStageStarted  = 10
	rtrStagePartner  = 20
	rtrStageComplete = 30

	rtrMiscInvestigate = 10
	rtrMiscReported    = 20
	rtrMiscGhrim       = 30
	rtrMiscSailor      = 40
	rtrMiscScroll      = 50
	rtrMiscDungeon     = 60
	rtrMiscDonal       = 80
	rtrMiscLift        = 90
	rtrMiscDiary       = 100
	rtrMiscKids        = 110
	rtrMiscBoss        = 120
	rtrMiscComplete    = 130

	rtrEtcSigrid   = 10
	rtrEtcReported = 20
	rtrEtcBox      = 40

	rtrLiftPulley1      = 1
	rtrLiftLongerPulley = 2
	rtrLiftPulley2      = 3
	rtrLiftRope         = 4
	rtrLiftBeam         = 5
	rtrLiftEngine       = 6
	rtrLiftDone         = 7
	rtrLiftAtTop        = 9

	rtrMiningPropItem  = 7958
	rtrHeavyBoxItem    = 7959
	rtrLetterItem      = 7966
	rtrEngineItem      = 7967
	rtrScrollItem      = 7968
	rtrPulleyBeamItem  = 7969
	rtrLongPulleyItem  = 7970
	rtrLongerPulleyItm = 7971
	rtrLiftManualItem  = 7972
	rtrBeamItem        = 7973
	rtrCoalItem        = 453
	rtrRopeItem        = 954
	rtrPlankItem       = 960
	rtrBronzePickItem  = 1265

	rtrCrackInObj      = 15186
	rtrCrackOutObj     = 15187
	rtrTunnelInObj     = 15188
	rtrTunnelOutObj    = 15189
	rtrLightExitObj    = 15193
	rtrFremCrackInObj  = 15194
	rtrFremCrackOutObj = 15195
	rtrSnakeCrackInObj = 15196
	rtrSnakeCrackOut   = 15197
	rtrSlipperyObj     = 15213
	rtrRopeswingObj    = 15216
	rtrEnginePlatObj   = 15238
	rtrLiftPlatObj     = 15239
	rtrSideScaffoldObj = 15240
	rtrTopScaffoldObj  = 15241
	rtrLiftTopObj      = 15242
	rtrCrateBeamObj    = 15243
	rtrCratePulleyObj  = 15244
	rtrCrateRopeObj    = 15245
	rtrRopeswingMulti  = 15252
	rtrPickaxeRockObj  = 15127
	rtrLadderDownObj   = 15116

	rtrMiscAttr        = "royal-trouble:royal-misc"
	rtrEtcAttr         = "royal-trouble:royal-etc"
	rtrMiscVillAttr    = "royal-trouble:misc-villagers"
	rtrEtcVillAttr     = "royal-trouble:etc-villagers"
	rtrUsedPropAttr    = "royal-trouble:used-mining-prop"
	rtrLiftAttr        = "royal-trouble:lift-stage"
	rtrRopelocAttr     = "royal-trouble:ropeloc"
	rtrChaptersAttr    = "royal-trouble:chapters"
	rtrFireBitsAttr    = "royal-trouble:fire-bits"
	rtrDiaryReadAttr   = "royal-trouble:diary-read"
	rtrDiaryChapsAttr  = "royal-trouble:diary-chapters"
	rtrPlatformAttr    = "royal-trouble:platform-at-top"
	rtrCoalAttr        = "royal-trouble:coal-in-engine"
	rtrCutsceneAttr    = "royal-trouble:kids-cutscene"
	rtrCoinsAttr       = "royal-trouble:coins-given"
	rtrReturnedAttr    = "royal-trouble:etc-items-returned"
	rtrKnowTeensAttr   = "royal-trouble:knows-teens"
	rtrThronePartner   = "throne-of-miscellania:partner"
	rtrThroneMarried   = "throne-of-miscellania:married"
	rtrStolenReturned  = 6
	rtrCutsceneEndStep = "P_Qf1k"
)

var (
	rtrBrandNPCs   = map[int]bool{3666: true, 3918: true}
	rtrAstridNPCs  = map[int]bool{3667: true, 3919: true}
	rtrGhrimNPCs   = map[int]bool{5447: true, 5448: true}
	rtrSailorNPCs  = map[int]bool{3680: true, 3936: true}
	rtrKidNPCs     = map[int]bool{1086: true, 1087: true, 1088: true, 1089: true, 1090: true}
	rtrDiaryItems  = []int{7961, 7962, 7963, 7964, 7965}
	rtrPulleyItems = []int{rtrPulleyBeamItem, rtrLongPulleyItem, rtrLongerPulleyItm}
	rtrLiftItems   = map[int]bool{
		rtrEngineItem: true, rtrPulleyBeamItem: true, rtrLongPulleyItem: true,
		rtrLongerPulleyItm: true, rtrBeamItem: true, rtrCoalItem: true, rtrRopeItem: true,
	}
	rtrFireBits = map[int]int{
		15206: 1 << 0, 15207: 1 << 1, 15208: 1 << 2, 15209: 1 << 3, 15210: 1 << 4,
	}
	rtrBossTile     = game.Location{X: 2615, Y: 10280, Z: 0}
	rtrHeavyBoxTile = game.Location{X: 2613, Y: 10278, Z: 0}
	rtrLiftBottom   = game.Location{X: 2508, Y: 10288, Z: 0}
	rtrLiftTop      = game.Location{X: 2508, Y: 10288, Z: 1}
	rtrCaveExit     = game.Location{X: 2621, Y: 3866, Z: 0}
	rtrKidsScene    = game.Location{X: 2571, Y: 10276, Z: 0}
	rtrKidsExit     = game.Location{X: 2580, Y: 10268, Z: 0}
	rtrDungeonZone  = &plugins.Zone{MinX: 2494, MaxX: 2625, MinY: 10240, MaxY: 10304, Levels: []int{0, 1, 2}}
	rtrBossZone     = &plugins.Zone{MinX: 2608, MaxX: 2622, MinY: 10272, MaxY: 10290, Levels: []int{0}}

	rtrContinueHeirs = map[string]bool{
		"umbqUh": true, "FtS4yX": true, "mS8Qly": true, "z94pTN": true, "clSfQu": true,
		"xfoPx0": true, "YeaEfW": true, "9yuFB5": true, "VrAN6W": true,
	}
)

type rtrCameraSender interface {
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
}

func rtrCameraOf(p *game.Player) rtrCameraSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(rtrCameraSender)
	return sender
}

func rtrManualPage(left, right []string) BookPage {
	lines := map[int]string{}
	for i, text := range left {
		lines[44+i] = text
	}
	for i, text := range right {
		lines[60+i] = text
	}
	return BookPage{Lines: lines}
}

var rtrManualPages = []BookPage{
	rtrManualPage(
		[]string{"Troubleshooting your AMCE", "Lift-In-A-Box", "", "<col=800000>'My lift doesn't work!'<col=000080>", "",
			"1. Have you added the", "pulleys? Make sure you have", "a long top beam with a", "pulley, and pulleys on the",
			"two crossbeams. We", "recommend AMCE Pulley-", "Beams-In-A-Box.", "", "2. Have you attached a", "rope? Wind one of your"},
		[]string{"AMCE Ropes-In-A-Box", "through the pulleys.", "", "3. Is the platform broken?", "Repair it with one of your",
			"AMCE Beams-In-A-Box.", "", "4. Have you added the", "engine? The AMCE Lift-In-",
			"A-Box does not include an", "engine.", "", "5. Have you added coal to", "the engine? All compatible", "coal engines have a maximum"},
	),
	rtrManualPage(
		[]string{"load of five chunks of coal.", "", "(AMCE Lift-In-A-Box,", "Pulley-Beams-In-A-Box,", "Beams-In-A-Box and Ropes-",
			"In-A-Box are all registered", "trademarks of Ali Morrisane", "Commercial Enterprises", "(AMCE) Ltd.)"},
		nil,
	),
}

type royalTrouble struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	bosses map[*game.Player]*game.NPC
}

func (q *royalTrouble) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *royalTrouble) sendVarbit(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func (q *royalTrouble) misc(p *game.Player) int { return p81Attr(p, rtrMiscAttr) }

func (q *royalTrouble) setMisc(p *game.Player, value int) {
	p.SetAttribute(rtrMiscAttr, value)
	q.sendVarbit(p, rtrVarbitMisc, value)
}

func (q *royalTrouble) advanceMisc(p *game.Player, value int) {
	if q.misc(p) < value {
		q.setMisc(p, value)
	}
}

func (q *royalTrouble) etc(p *game.Player) int { return p81Attr(p, rtrEtcAttr) }

func (q *royalTrouble) setEtc(p *game.Player, value int) {
	p.SetAttribute(rtrEtcAttr, value)
	q.sendVarbit(p, rtrVarbitEtc, value)
}

func (q *royalTrouble) advanceEtc(p *game.Player, value int) {
	if q.etc(p) < value {
		q.setEtc(p, value)
	}
}

func rtrFlag(p *game.Player, key string) bool { return p81Attr(p, key) == 1 }

func rtrSetFlag(p *game.Player, key string, value bool) {
	if value {
		p.SetAttribute(key, 1)
	} else {
		p.SetAttribute(key, 0)
	}
}

func (q *royalTrouble) liftStage(p *game.Player) int {
	if v := p81Attr(p, rtrLiftAttr); v > 0 {
		return v
	}
	return 0
}

func (q *royalTrouble) setLiftStage(p *game.Player, value int) {
	p.SetAttribute(rtrLiftAttr, value)
	q.sendVarbit(p, rtrVarbitLiftStage, value)
}

func (q *royalTrouble) coal(p *game.Player) int {
	if v := p81Attr(p, rtrCoalAttr); v > 0 {
		return v
	}
	return 0
}

func (q *royalTrouble) setCoal(p *game.Player, value int) {
	p.SetAttribute(rtrCoalAttr, value)
	q.sendVarbit(p, rtrVarbitCoal, value)
}

func (q *royalTrouble) setReturned(p *game.Player, value int) {
	p.SetAttribute(rtrReturnedAttr, value)
	q.sendVarbit(p, rtrVarbitReturned, value)
}

func (q *royalTrouble) chapters(p *game.Player) int {
	if v := p81Attr(p, rtrChaptersAttr); v > 0 {
		return v
	}
	return 0
}

func (q *royalTrouble) diaryChapters(p *game.Player) int {
	if v := p81Attr(p, rtrDiaryChapsAttr); v > 0 {
		return v & 0x1f
	}
	return 0
}

func (q *royalTrouble) readNextDiaryChapter(p *game.Player) {
	mask := q.diaryChapters(p)
	for bit := 0; bit < 5; bit++ {
		if mask&(1<<bit) == 0 {
			p.SetAttribute(rtrDiaryChapsAttr, mask|(1<<bit))
			q.sendVarbit(p, rtrVarbitDiaryRead+bit, 1)
			return
		}
	}
}

func rtrMarried(p *game.Player) bool { return rtrFlag(p, rtrThroneMarried) }

func rtrPartnerIsBrand(p *game.Player) bool {
	return p81Attr(p, rtrThronePartner) == 1
}

func (q *royalTrouble) syncResetSideState(p *game.Player) {
	if q.stage(p) != 0 {
		return
	}
	dirty := q.misc(p) != 0 || q.etc(p) != 0 || q.liftStage(p) != 0 ||
		q.coal(p) != 0 || q.chapters(p) != 0 ||
		p81Attr(p, rtrRopelocAttr) != 0 || p81Attr(p, rtrFireBitsAttr) != 0 ||
		rtrFlag(p, rtrMiscVillAttr) || rtrFlag(p, rtrEtcVillAttr) ||
		rtrFlag(p, rtrUsedPropAttr) || rtrFlag(p, rtrDiaryReadAttr) ||
		q.diaryChapters(p) != 0 || p81Attr(p, rtrReturnedAttr) != 0 ||
		rtrFlag(p, rtrKnowTeensAttr) || rtrFlag(p, rtrPlatformAttr) ||
		rtrFlag(p, rtrCutsceneAttr) || rtrFlag(p, rtrCoinsAttr)
	if !dirty {
		return
	}
	for _, key := range []string{
		rtrMiscAttr, rtrEtcAttr, rtrMiscVillAttr, rtrEtcVillAttr, rtrUsedPropAttr,
		rtrLiftAttr, rtrRopelocAttr, rtrChaptersAttr, rtrFireBitsAttr,
		rtrDiaryReadAttr, rtrPlatformAttr, rtrCoalAttr, rtrCutsceneAttr,
		rtrCoinsAttr, rtrDiaryChapsAttr, rtrReturnedAttr, rtrKnowTeensAttr,
	} {
		p.SetAttribute(key, 0)
	}
	q.sendSideVarbits(p)
}

func (q *royalTrouble) questActive(p *game.Player) bool {
	return q.stage(p) >= rtrStageStarted && !q.quest.IsComplete(p)
}

func (q *royalTrouble) sendSideVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	flag := func(key string) int {
		if rtrFlag(p, key) {
			return 1
		}
		return 0
	}
	sender.SendVarbit(rtrVarbitMisc, q.misc(p))
	sender.SendVarbit(rtrVarbitEtc, q.etc(p))
	sender.SendVarbit(rtrVarbitMiscVill, flag(rtrMiscVillAttr))
	sender.SendVarbit(rtrVarbitEtcVill, flag(rtrEtcVillAttr))
	sender.SendVarbit(rtrVarbitUsedProp, flag(rtrUsedPropAttr))
	sender.SendVarbit(rtrVarbitLiftStage, q.liftStage(p))
	sender.SendVarbit(rtrVarbitRopeloc, p81Attr(p, rtrRopelocAttr))
	sender.SendVarbit(rtrVarbitChapters, q.chapters(p))
	diary := q.diaryChapters(p)
	for bit := 0; bit < 5; bit++ {
		sender.SendVarbit(rtrVarbitDiaryRead+bit, (diary>>bit)&1)
	}
	fires := 0
	if q.chapters(p) > 0 {
		fires = 1
	}
	sender.SendVarbit(rtrVarbitFires, fires)
	sender.SendVarbit(rtrVarbitPlatform, flag(rtrPlatformAttr))
	sender.SendVarbit(rtrVarbitCoal, q.coal(p))
	sender.SendVarbit(rtrVarbitKidsScene, flag(rtrCutsceneAttr))
	sender.SendVarbit(rtrVarbitReturned, p81Attr(p, rtrReturnedAttr))
	sender.SendVarbit(rtrVarbitKnowTeens, flag(rtrKnowTeensAttr))
}

func (q *royalTrouble) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, rtrPage, variant, nil)
}

func (q *royalTrouble) playSelect(p *game.Player, npcID int, variant string,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) bool {
	return q.rt.startTranscriptSelect(p, npcID, rtrPage, variant, nil, selectFn)
}

func (q *royalTrouble) playMessages(p *game.Player, variant string) {
	q.play(p, rtrDonalNPC, variant)
}

// --- Variant selection ---

func rtrVariant(page, name string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariantOnPage(page, name)
}

func (q *royalTrouble) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	q.syncResetSideState(p)
	switch {
	case npcID == rtrVargasNPC:
		return q.selectVargas(p)
	case npcID == rtrSigridNPC:
		return q.selectSigrid(p)
	case rtrBrandNPCs[npcID]:
		return q.selectHeir(p, true)
	case rtrAstridNPCs[npcID]:
		return q.selectHeir(p, false)
	case rtrGhrimNPCs[npcID]:
		return q.selectGhrim(p)
	case npcID == 3656 || npcID == 3653 || npcID == 3654:
		return q.selectMiscWorker(p, npcID)
	case npcID == 771 || npcID == 770 || npcID == 772 || npcID == 769 || npcID == 767:
		return q.selectEtcVillager(p, npcID)
	case rtrSailorNPCs[npcID]:
		if q.misc(p) != rtrMiscGhrim {
			return nil
		}
		return rtrVariant(rtrPage, "to-the-dungeon-with-you-talking-to-the-sailor")
	case npcID == rtrDungeonGuardNPC:
		return q.selectDungeonGuard(p)
	case npcID == rtrDonalNPC:
		stage, misc := q.stage(p), q.misc(p)
		if stage == 0 {
			return nil
		}
		if misc >= rtrMiscDonal {
			return rtrVariant(rtrPage, "to-the-dungeon-with-you-talking-to-donal-again")
		}
		if misc >= rtrMiscDungeon {
			return rtrVariant(rtrPage, "to-the-dungeon-with-you-talking-to-donal")
		}
	}
	return nil
}

func (q *royalTrouble) selectGhrim(p *game.Player) *plugins.NpcDialogueVariantChoice {
	if !k132aQuestComplete(q.rt, p, "throne_of_miscellania") {
		return nil
	}
	stage := q.stage(p)
	switch {
	case stage >= rtrStageComplete:
		return rtrVariant("Advisor Ghrim", "standard-dialogue-after-completing-royal-trouble")
	case q.misc(p) >= rtrMiscScroll:
		return rtrVariant(rtrPage, "to-the-dungeon-with-you-talking-to-advisor-ghrim-2")
	case q.misc(p) >= rtrMiscGhrim:
		return rtrVariant(rtrPage, "to-the-dungeon-with-you-talking-to-advisor-ghrim")
	case stage == rtrStageStarted:
		return rtrVariant(rtrPage, "getting-started-talking-to-advisor-ghrim-after-starting-the-quest")
	default:
		return rtrVariant(rtrPage, "getting-started-talking-to-advisor-ghrim")
	}
}

func (q *royalTrouble) selectVargas(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := q.stage(p)
	if stage == 0 {
		return nil
	}
	misc := q.misc(p)
	switch {
	case stage >= rtrStageComplete:
		return rtrVariant(rtrPage, "post-quest-talking-to-king-vargas")
	case stage == rtrStageStarted:
		return rtrVariant(rtrPage, "getting-started-talking-to-king-vargas-after-starting-the-quest")
	case q.etc(p) >= rtrEtcBox:
		return rtrVariant(rtrPage, "at-peace-once-again-returning-to-king-vargas")
	case misc >= rtrMiscScroll:
		return rtrVariant(rtrPage, "to-the-dungeon-with-you-talking-to-king-vargas-again")
	case misc >= rtrMiscSailor:
		return rtrVariant(rtrPage, "to-the-dungeon-with-you-asking-king-vargas-for-permission-to-enter-the-dungeon")
	case misc >= rtrMiscGhrim:
		return rtrVariant(rtrPage, "to-the-dungeon-with-you-talking-to-king-vargas")
	case misc >= rtrMiscReported:
		if q.etc(p) >= rtrEtcReported {
			return rtrVariant(rtrPage, "to-the-dungeon-with-you-talking-to-king-vargas")
		}
		return rtrVariant(rtrPage, "investigating-the-stolen-goods-talking-to-king-vargas")
	case misc >= rtrMiscInvestigate:
		if rtrFlag(p, rtrMiscVillAttr) {
			return rtrVariant(rtrPage, "investigating-the-stolen-goods-talking-to-king-vargas")
		}
		return rtrVariant(rtrPage, "getting-started-speaking-to-king-vargas")
	default:
		return rtrVariant(rtrPage, "getting-started-speaking-to-king-vargas")
	}
}

func (q *royalTrouble) selectSigrid(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := q.stage(p)
	if stage == 0 {
		return nil
	}
	switch {
	case stage >= rtrStageComplete:
		return rtrVariant(rtrPage, "post-quest-talking-to-queen-sigrid")
	case q.etc(p) >= rtrEtcBox:
		return rtrVariant(rtrPage, "those-meddling-kids-talking-to-sigrid-again")
	case q.etc(p) >= rtrEtcReported:
		if p81Has(p, rtrHeavyBoxItem, 1) || q.misc(p) >= rtrMiscBoss {
			return rtrVariant(rtrPage, "those-meddling-kids-talking-to-queen-sigrid-with-the-heavy-box")
		}
		return rtrVariant(rtrPage, "those-meddling-kids-talking-to-sigrid-again")
	case q.etc(p) >= rtrEtcSigrid:
		if rtrFlag(p, rtrEtcVillAttr) {
			return rtrVariant(rtrPage, "investigating-the-stolen-goods-returning-to-queen-sigrid")
		}
		return rtrVariant(rtrPage, "investigating-the-stolen-goods-talking-to-queen-sigrid-again")
	case q.misc(p) >= rtrMiscReported:
		return rtrVariant(rtrPage, "investigating-the-stolen-goods-talking-to-queen-sigrid")
	}
	return nil
}

func (q *royalTrouble) selectHeir(p *game.Player, brand bool) *plugins.NpcDialogueVariantChoice {
	stage := q.stage(p)
	if stage == 0 {
		return nil
	}
	name := "princess-astrid"
	if brand {
		name = "prince-brand"
	}
	switch {
	case stage >= rtrStageComplete:
		return rtrVariant(rtrPage, "post-quest-talking-to-"+name)
	case stage == rtrStageStarted:
		return rtrVariant(rtrPage, "getting-started-talking-to-"+name)
	default:
		return rtrVariant(rtrPage, "investigating-the-stolen-goods-talking-to-"+name)
	}
}

func (q *royalTrouble) selectMiscWorker(p *game.Player, npcID int) *plugins.NpcDialogueVariantChoice {
	misc := q.misc(p)
	if misc < rtrMiscInvestigate || misc >= rtrMiscGhrim {
		if !k132aQuestComplete(q.rt, p, "throne_of_miscellania") {
			return nil
		}
		switch npcID {
		case 3656:
			return rtrVariant("Gardener Gunnhild", "standard-dialogue-after-completion-of-throne-of-miscellania")
		case 3653:
			return rtrVariant("Lumberjack Leif", "standard-dialogue-after-throne-of-miscellania")
		default:
			return rtrVariant("Miner Magnus", "standard-dialogue-after-throne-of-miscellania")
		}
	}
	if !rtrFlag(p, rtrMiscVillAttr) {
		rtrSetFlag(p, rtrMiscVillAttr, true)
		q.sendVarbit(p, rtrVarbitMiscVill, 1)
	}
	switch npcID {
	case 3656:
		return rtrVariant(rtrPage, "investigating-the-stolen-goods-talking-to-gardener-gunhild")
	case 3653:
		return rtrVariant(rtrPage, "investigating-the-stolen-goods-talking-to-lumberjack-leif")
	default:
		return rtrVariant(rtrPage, "investigating-the-stolen-goods-talking-to-miner-magnus")
	}
}

func (q *royalTrouble) selectEtcVillager(p *game.Player, npcID int) *plugins.NpcDialogueVariantChoice {
	if q.etc(p) != rtrEtcSigrid {
		return nil
	}
	if !rtrFlag(p, rtrEtcVillAttr) {
		rtrSetFlag(p, rtrEtcVillAttr, true)
		q.sendVarbit(p, rtrVarbitEtcVill, 1)
	}
	name := map[int]string{
		771: "matilda", 770: "helga", 772: "ashild", 769: "moldof", 767: "arnor",
	}[npcID]
	return rtrVariant(rtrPage, "investigating-the-stolen-goods-talking-to-"+name)
}

func (q *royalTrouble) selectDungeonGuard(p *game.Player) *plugins.NpcDialogueVariantChoice {
	if q.stage(p) == 0 {
		return nil
	}
	if q.quest.IsComplete(p) {
		return rtrVariant("Guard (Miscellania)", "standard-dialogue-after-completing-royal-trouble")
	}
	misc := q.misc(p)
	if misc < rtrMiscScroll {
		return rtrVariant(rtrPage, "to-the-dungeon-with-you-attempting-to-enter-the-dungeon-without-the-scroll")
	}
	if misc == rtrMiscScroll {
		return rtrVariant(rtrPage, "to-the-dungeon-with-you-entering-the-dungeon-with-the-scroll")
	}
	return nil
}

// --- Conditions ---

func (q *royalTrouble) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	answer := func(v bool) *bool { return p81Answer(v) }
	switch event.StepID {
	case "M-wG2E", "dgjUcS", "R2NoGA":
		return answer(!rtrPartnerIsBrand(p))
	case "9MWtFf", "1wOLkM", "j4Z8Ra":
		return answer(rtrPartnerIsBrand(p))
	case "7feX1P":
		return answer(rtrMarried(p))
	case "SLFNsR":
		return answer(!rtrMarried(p))
	case "Uuwe8a":
		return answer(p81Has(p, rtrScrollItem, 1))
	case "iq_pN-":
		return answer(q.misc(p) >= rtrMiscSailor && !p81Has(p, rtrScrollItem, 1))
	case "j11h8I":
		return answer(q.misc(p) >= rtrMiscDonal && !p81Has(p, rtrMiningPropItem, 1))
	case "-af_uQ", "Bez4o-":
		return answer(p81Has(p, rtrHeavyBoxItem, 1))
	case "lAKjBl", "X7NF6M":
		return answer(q.misc(p) >= rtrMiscBoss && !q.ownsHeavyBox(p))
	case "ymQa_q", "yDRo8A":
		return answer(p81Has(p, rtrLetterItem, 1))
	case "gXkW0W", "6lWgHj":
		return answer(q.etc(p) >= rtrEtcBox && !p81Has(p, rtrLetterItem, 1))
	}
	return nil
}

func (q *royalTrouble) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "iq_pN-":
		if !p81Has(p, rtrScrollItem, 1) {
			p81Give(p, rtrScrollItem, 1)
		}
		q.advanceMisc(p, rtrMiscScroll)
	case "j11h8I":
		if !p81Has(p, rtrMiningPropItem, 1) {
			p81Give(p, rtrMiningPropItem, 1)
		}
	case "lAKjBl":
		if !q.ownsHeavyBox(p) {
			p81Give(p, rtrHeavyBoxItem, 1)
		}
	case "Bez4o-":
		if p81Has(p, rtrHeavyBoxItem, 1) {
			p81Delete(p, rtrHeavyBoxItem, 1)
		}
	case "gXkW0W":
		if !p81Has(p, rtrLetterItem, 1) {
			p81Give(p, rtrLetterItem, 1)
		}
	case "yDRo8A":
		if p81Has(p, rtrLetterItem, 1) {
			p81Delete(p, rtrLetterItem, 1)
		}
	}
}

// --- Hooks, choices, lines, actions ---

func (q *royalTrouble) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != rtrStartHook || !rtrGhrimNPCs[event.NPCID] {
		return
	}
	p := event.Player
	if q.stage(p) != 0 {
		return
	}
	if !k132aQuestComplete(q.rt, p, "throne_of_miscellania") {
		p.SendMessage("You must complete Throne of Miscellania before you can help with this.")
		return
	}
	q.quest.SetStage(p, rtrStageStarted)
	q.sendSideVarbits(p)
}

func (q *royalTrouble) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, option := event.Player, event.Option
	if event.NPCID == rtrVargasNPC && q.misc(p) == 0 && q.stage(p) == rtrStagePartner {
		if option == "Right away, your Majesty." ||
			option == "I'm sorry, I have some other things to do." {
			q.setMisc(p, rtrMiscInvestigate)
		}
		return
	}
	if rtrSailorNPCs[event.NPCID] && option == "I'm looking for a sailor..." &&
		q.misc(p) == rtrMiscGhrim {
		q.setMisc(p, rtrMiscSailor)
		return
	}
	if event.NPCID == rtrSigridNPC {
		if q.etc(p) == 0 && q.misc(p) >= rtrMiscReported {
			if option == "Of course, it's my duty." ||
				option == "Of course not, it's not my fault." {
				q.setEtc(p, rtrEtcSigrid)
			}
			return
		}
		if q.etc(p) == rtrEtcSigrid && rtrFlag(p, rtrEtcVillAttr) {
			if option == "I suppose so..." || option == "Me?" {
				q.setEtc(p, rtrEtcReported)
			}
		}
	}
}

func (q *royalTrouble) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	text := event.Text
	if !strings.Contains(text, "[Fremennik name]") && !strings.Contains(text, "Dalkar") &&
		!strings.Contains(text, "[dear/dear friend]") &&
		!strings.Contains(text, "[dear/[Fremennik name]]") {
		return
	}
	p := event.Player
	name := p.DisplayName
	if name == "" {
		name = p.Username
	}
	dear := name
	if rtrMarried(p) {
		dear = "dear"
	}
	line := strings.ReplaceAll(text, "[dear/[Fremennik name]]", dear)
	line = strings.ReplaceAll(line, "[Fremennik name]", name)
	friend := "dear friend"
	if rtrMarried(p) {
		friend = "dear"
	}
	line = strings.ReplaceAll(line, "[dear/dear friend]", friend)
	line = strings.ReplaceAll(line, "Dalkar", name)
	event.Text = line
}

func (q *royalTrouble) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.StepID == rtrCutsceneEndStep {
		if sender := rtrCameraOf(p); sender != nil {
			sender.SendCameraMoveTo(2567, 10274, 400, protocol.CameraMotion{Kind: protocol.CameraMotionRate, Rate: 13})
			sender.SendCameraLookAt(2582, 10270, 300, protocol.CameraMotion{Kind: protocol.CameraMotionRate, Rate: 13})
			sender.SendCameraLookAt(2571, 10277, 300, protocol.CameraMotion{Kind: protocol.CameraMotionRate, Rate: 2})
		}
		q.rt.p81Later(p, 1, func() {
			if !p.IsRegistered() {
				return
			}
			if sender := rtrCameraOf(p); sender != nil {
				sender.SendCameraReset()
			}
			q.sendVarbit(p, rtrVarbitKidsScene, 1)
			p81Move(p, rtrKidsExit)
		})
		return
	}
	if rtrContinueHeirs[event.StepID] {
		switch event.StepID {
		case "mS8Qly":
			q.advanceMisc(p, rtrMiscInvestigate)
		case "z94pTN":
			q.advanceMisc(p, rtrMiscReported)
		case "clSfQu":
			q.advanceMisc(p, rtrMiscGhrim)
		case "YeaEfW":
			q.advanceMisc(p, rtrMiscScroll)
		}
		event.Handled = true
		event.End = true
		return
	}
	switch event.StepID {
	case "kIbgqV", "SQJNBj":
		event.Handled = true
	case "bSl0-S", "1XAyvr":
		event.Handled = true
		event.End = true
		if q.stage(p) < rtrStagePartner {
			q.quest.SetStage(p, rtrStagePartner)
		}
	case "CUZcng":
		event.Handled = true
		if !p81Has(p, rtrScrollItem, 1) {
			p81Give(p, rtrScrollItem, 1)
		}
		q.advanceMisc(p, rtrMiscScroll)
	case "KriJ8h", "UhPyoe":
		event.Handled = true
		if !p81Has(p, rtrMiningPropItem, 1) {
			p81Give(p, rtrMiningPropItem, 1)
		}
		q.advanceMisc(p, rtrMiscDonal)
	case "ARzdfn":
		event.Handled = true
		if !p81Has(p, rtrLetterItem, 1) {
			p81Give(p, rtrLetterItem, 1)
		}
		q.advanceEtc(p, rtrEtcBox)
		q.setReturned(p, rtrStolenReturned)
	case "oTxB6D":
		event.Handled = true
		if !rtrFlag(p, rtrCoinsAttr) {
			rtrSetFlag(p, rtrCoinsAttr, true)
			if p81Has(p, coinsItemID, 1) || p81FreeSlots(p) > 0 {
				p81Give(p, coinsItemID, 20000)
			} else {
				p81Drop(p, coinsItemID, 20000, p.Location())
			}
		}
	case "2rSWNl":
		event.Handled = true
		event.End = true
		if !q.quest.IsComplete(p) && q.etc(p) >= rtrEtcBox {
			q.setMisc(p, rtrMiscComplete)
			rtrSetFlag(p, rtrMiscVillAttr, false)
			rtrSetFlag(p, rtrEtcVillAttr, false)
			rtrSetFlag(p, rtrDiaryReadAttr, false)
			p.SetAttribute(rtrDiaryChapsAttr, 0)
			rtrSetFlag(p, rtrKnowTeensAttr, true)
			q.setReturned(p, 0)
			q.setCoal(p, 0)
			q.sendSideVarbits(p)
			q.quest.Complete(p, CompleteOptions{})
		}
	case "P2OA_C", "uKqDn7":
		event.Handled = true
		event.End = true
	}
}

// --- Kids / hole guard ---

func rtrSliceCutscene(steps []definition.DialogueStep) []definition.DialogueStep {
	for i, step := range steps {
		if step.ID == rtrCutsceneEndStep {
			return steps[:i+1]
		}
	}
	return steps
}

func rtrSliceKidsTalk(steps []definition.DialogueStep) []definition.DialogueStep {
	for i, step := range steps {
		if step.ID == rtrCutsceneEndStep {
			return steps[i+1:]
		}
	}
	return steps
}

func (q *royalTrouble) handleKidTalk(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if p == nil || !rtrKidNPCs[event.NpcID] {
		return false
	}
	if p81NpcOptionOf(event) != "Talk-to" {
		return false
	}
	if !q.questActive(p) || q.misc(p) < rtrMiscDungeon {
		return false
	}
	event.Handled = true
	if q.misc(p) < rtrMiscKids {
		q.advanceMisc(p, rtrMiscKids)
	}
	q.playSelect(p, rtrArmodNPC, "those-meddling-kids-squeezing-through-the-crevice", rtrSliceKidsTalk)
	return true
}

func (q *royalTrouble) handleHoleGuardTalk(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != rtrHoleGuardNPC || p == nil {
		return false
	}
	if !q.questActive(p) || q.misc(p) < rtrMiscBoss {
		return false
	}
	variant := "those-meddling-kids-talking-to-the-guard-near-the-hole"
	if q.etc(p) >= rtrEtcBox {
		variant = "those-meddling-kids-trying-to-go-back-into-the-hole"
	}
	q.play(p, rtrHoleGuardNPC, variant)
	return true
}

// --- Objects ---

func (q *royalTrouble) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled || event.ClickType != 1 {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case rtrCrackInObj, rtrCrackOutObj:
		event.Handled = true
		q.squeezeMiningCrack(p)
	case rtrTunnelInObj:
		event.Handled = true
		q.enterTunnelFromPlankRoom(p)
	case rtrTunnelOutObj:
		event.Handled = true
		p81Move(p, game.Location{X: 2512, Y: 10287, Z: 1})
	case rtrFremCrackInObj, rtrFremCrackOutObj:
		event.Handled = true
		q.squeezeFremennikCrack(p, event.ObjectID)
	case rtrSnakeCrackInObj, rtrSnakeCrackOut:
		event.Handled = true
		q.squeezeSnakeCrack(p, event.ObjectID)
	case rtrLightExitObj:
		event.Handled = true
		q.climbCaveExit(p)
	case rtrPickaxeRockObj:
		event.Handled = true
		if !p81Has(p, rtrBronzePickItem, 1) {
			p81Give(p, rtrBronzePickItem, 1)
		}
	case rtrCrateBeamObj:
		event.Handled = true
		p81Give(p, rtrBeamItem, 1)
		q.playMessages(p, "repairing-the-lift-taking-a-beam")
	case rtrCratePulleyObj:
		event.Handled = true
		p81Give(p, rtrPulleyBeamItem, 1)
		q.playMessages(p, "repairing-the-lift-taking-a-pulley-beam")
	case rtrCrateRopeObj:
		event.Handled = true
		p81Give(p, rtrRopeItem, 1)
		q.playMessages(p, "repairing-the-lift-taking-some-rope")
	case rtrSlipperyObj:
		event.Handled = true
		q.playMessages(p, "the-burnt-diary-look-at-rocks")
	case rtrRopeswingMulti, rtrRopeswingObj:
		event.Handled = true
		q.useRopeswing(p)
	case rtrLiftPlatObj:
		event.Handled = true
		q.useLift(p, false)
	case rtrLiftTopObj:
		event.Handled = true
		q.useLift(p, true)
	default:
		if _, ok := rtrFireBits[event.ObjectID]; ok {
			event.Handled = true
			q.searchFireRemains(p, event.ObjectID)
		}
	}
}

func (q *royalTrouble) canEnterDeeper(p *game.Player) bool {
	if p.Skills().CurrentLevel(game.SkillAgility) >= 40 {
		return true
	}
	p.SendMessage("You need an Agility level of 40 to go further into the dungeon.")
	return false
}

func (q *royalTrouble) squeezeMiningCrack(p *game.Player) {
	if !q.questActive(p) {
		return
	}
	if !rtrFlag(p, rtrUsedPropAttr) {
		q.play(p, rtrArmodNPC,
			"repairing-the-lift-attempting-to-squeeze-through-the-crevice-before-adding-the-mining-prop")
		return
	}
	entering := p.Location().Y <= 10281
	if entering && !q.canEnterDeeper(p) {
		return
	}
	if entering {
		p81Move(p, game.Location{X: 2505, Y: 10283, Z: 0})
		p.Skills().AddExperiences(game.SkillAgility, 1)
	} else {
		p81Move(p, game.Location{X: 2505, Y: 10280, Z: 0})
	}
}

func (q *royalTrouble) enterTunnelFromPlankRoom(p *game.Player) {
	if !q.canEnterDeeper(p) {
		return
	}
	hasPulley := false
	for _, id := range rtrPulleyItems {
		if p81Has(p, id, 1) {
			hasPulley = true
		}
	}
	if hasPulley {
		for _, id := range rtrPulleyItems {
			if amount := p.Inventory().GetAmount(id); amount > 0 {
				p81Delete(p, id, amount)
			}
		}
		q.playMessages(p, "the-burnt-diary-entering-the-tunnel-with-beams-or-pulley-beams")
	}
	p.SendMessage("You squeeze through the small hole in the wall.")
	p81Move(p, game.Location{X: 2514, Y: 10291, Z: 0})
	p.Skills().AddExperiences(game.SkillAgility, 1)
}

func (q *royalTrouble) squeezeFremennikCrack(p *game.Player, objectID int) {
	if !q.questActive(p) {
		return
	}
	if objectID != rtrFremCrackInObj {
		p81Move(p, game.Location{X: 2585, Y: 10263, Z: 0})
		return
	}
	if q.chapters(p) < 5 || !rtrFlag(p, rtrDiaryReadAttr) {
		q.play(p, rtrArmodNPC, "those-meddling-kids-trying-to-enter-the-crevice-without-all-the-diary-pages")
		return
	}
	if !q.canEnterDeeper(p) {
		return
	}
	if !rtrFlag(p, rtrCutsceneAttr) {
		rtrSetFlag(p, rtrCutsceneAttr, true)
		p81Move(p, rtrKidsScene)
		p.Skills().AddExperiences(game.SkillAgility, 1)
		if sender := rtrCameraOf(p); sender != nil {
			motion := protocol.CameraMotion{Kind: protocol.CameraMotionRate, Rate: 100}
			sender.SendCameraMoveTo(2571, 10273, 350, motion)
			sender.SendCameraLookAt(2571, 10277, 300, motion)
		}
		q.playSelect(p, rtrArmodNPC, "those-meddling-kids-squeezing-through-the-crevice", rtrSliceCutscene)
		return
	}
	p81Move(p, rtrKidsExit)
	p.Skills().AddExperiences(game.SkillAgility, 1)
}

func (q *royalTrouble) squeezeSnakeCrack(p *game.Player, objectID int) {
	if !q.questActive(p) {
		return
	}
	entering := objectID == rtrSnakeCrackInObj
	if entering && !q.canEnterDeeper(p) {
		return
	}
	if entering {
		p81Move(p, game.Location{X: 2617, Y: 10275, Z: 0})
		p.Skills().AddExperiences(game.SkillAgility, 1)
	} else {
		p81Move(p, game.Location{X: 2617, Y: 10270, Z: 0})
	}
}

func (q *royalTrouble) searchFireRemains(p *game.Player, objectID int) {
	bit := rtrFireBits[objectID]
	bits := p81Attr(p, rtrFireBitsAttr)
	if bits&bit != 0 {
		q.playMessages(p, "the-burnt-diary-searching-fire-remains-you-ve-already-collected-the-pages-from")
		return
	}
	p.SetAttribute(rtrFireBitsAttr, bits|bit)
	found := q.chapters(p)
	if found >= 5 {
		q.playMessages(p, "the-burnt-diary-searching-fire-remains-you-ve-already-collected-the-pages-from")
		return
	}
	if found == 0 {
		p81Give(p, rtrDiaryItems[0], 1)
		q.playMessages(p, "the-burnt-diary-searching-the-first-fire-remains")
	} else {
		for _, id := range rtrDiaryItems {
			if amount := p.Inventory().GetAmount(id); amount > 0 {
				p81Delete(p, id, amount)
			}
		}
		p81Give(p, rtrDiaryItems[found], 1)
		q.playMessages(p, "the-burnt-diary-searching-the-second-third-fourth-and-fifth-fire-remains")
	}
	p.SetAttribute(rtrChaptersAttr, found+1)
	q.sendVarbit(p, rtrVarbitChapters, found+1)
	q.sendVarbit(p, rtrVarbitFires, 1)
}

func (q *royalTrouble) useRopeswing(p *game.Player) {
	if p81Attr(p, rtrRopelocAttr) != 1 {
		return
	}
	if p.Location().X < 2540 {
		p81Move(p, game.Location{X: 2540, Y: 10296, Z: 0})
	} else {
		p81Move(p, game.Location{X: 2539, Y: 10296, Z: 0})
	}
}

func (q *royalTrouble) crossSlipperyRocks(p *game.Player) {
	if p.Location().X >= 2544 {
		p81Move(p, game.Location{X: 2538, Y: 10287, Z: 0})
	} else {
		p81Move(p, game.Location{X: 2549, Y: 10287, Z: 0})
	}
}

func (q *royalTrouble) climbCaveExit(p *game.Player) {
	if q.stage(p) == 0 || q.misc(p) < rtrMiscBoss {
		return
	}
	q.play(p, rtrHoleGuardNPC, "those-meddling-kids-leaving-the-giant-sea-snake-s-lair")
	p81Move(p, rtrCaveExit)
}

func (q *royalTrouble) useLift(p *game.Player, fromTop bool) {
	stage := q.liftStage(p)
	if fromTop {
		if stage != rtrLiftAtTop {
			return
		}
		q.setLiftStage(p, rtrLiftDone)
		rtrSetFlag(p, rtrPlatformAttr, false)
		q.sendVarbit(p, rtrVarbitPlatform, 0)
		q.playMessages(p, "repairing-the-lift-taking-the-lift-down")
		p81Move(p, rtrLiftBottom)
		return
	}
	if stage < rtrLiftDone || q.coal(p) < 5 {
		return
	}
	q.setLiftStage(p, rtrLiftAtTop)
	rtrSetFlag(p, rtrPlatformAttr, true)
	q.sendVarbit(p, rtrVarbitPlatform, 1)
	q.playMessages(p, "repairing-the-lift-taking-the-lift-up")
	p81Move(p, rtrLiftTop)
}

// --- Lift repair (items) ---

func (q *royalTrouble) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, itemID, objectID := event.Player, event.ItemID, event.ObjectID
	liftObject := objectID == rtrLiftPlatObj || objectID == rtrEnginePlatObj ||
		objectID == rtrSideScaffoldObj || objectID == rtrTopScaffoldObj ||
		objectID == rtrLiftTopObj
	if liftObject && rtrLiftItems[itemID] && q.liftStage(p) >= rtrLiftDone {
		event.Handled = true
		q.playMessages(p, "repairing-the-lift-using-items-on-the-lift-after-repairing-it-fully")
		return
	}
	if itemID == rtrMiningPropItem && (objectID == rtrCrackInObj || objectID == rtrCrackOutObj) {
		event.Handled = true
		if !q.questActive(p) || rtrFlag(p, rtrUsedPropAttr) {
			return
		}
		p81Delete(p, rtrMiningPropItem, 1)
		rtrSetFlag(p, rtrUsedPropAttr, true)
		q.sendVarbit(p, rtrVarbitUsedProp, 1)
		q.playMessages(p, "repairing-the-lift-putting-the-prop-in-position")
		return
	}
	if objectID == rtrRopeswingMulti && itemID == rtrRopeItem {
		event.Handled = true
		if p81Attr(p, rtrRopelocAttr) == 1 {
			return
		}
		p81Delete(p, rtrRopeItem, 1)
		p.SetAttribute(rtrRopelocAttr, 1)
		q.sendVarbit(p, rtrVarbitRopeloc, 1)
		q.playMessages(p, "the-burnt-diary-using-a-rope-on-the-rock-formation")
		return
	}
	if objectID == rtrSlipperyObj && itemID == rtrPlankItem {
		event.Handled = true
		q.playMessages(p, "the-burnt-diary-using-a-plank-on-the-rocks")
		q.crossSlipperyRocks(p)
		return
	}
	if objectID == rtrSideScaffoldObj {
		q.handleScaffoldItem(p, event, itemID)
		return
	}
	if objectID == rtrLiftPlatObj && itemID == rtrBeamItem {
		event.Handled = true
		if q.liftStage(p) != rtrLiftRope {
			return
		}
		p81Delete(p, rtrBeamItem, 1)
		q.setLiftStage(p, rtrLiftBeam)
		q.playMessages(p, "repairing-the-lift-adding-a-beam-to-the-platform")
		return
	}
	if objectID == rtrEnginePlatObj {
		q.handleEnginePlatformItem(p, event, itemID)
	}
}

func (q *royalTrouble) handleScaffoldItem(p *game.Player, event *plugins.ItemOnObjectEvent, itemID int) {
	stage := q.liftStage(p)
	switch itemID {
	case rtrPulleyBeamItem:
		event.Handled = true
		if stage == 0 {
			p81Delete(p, rtrPulleyBeamItem, 1)
			q.setLiftStage(p, rtrLiftPulley1)
			q.playMessages(p, "repairing-the-lift-adding-the-pulley-beam")
		} else if stage == rtrLiftLongerPulley {
			p81Delete(p, rtrPulleyBeamItem, 1)
			q.setLiftStage(p, rtrLiftPulley2)
			q.playMessages(p, "repairing-the-lift-adding-the-pulley-beam")
		}
	case rtrLongerPulleyItm:
		event.Handled = true
		if stage != rtrLiftPulley1 {
			return
		}
		p81Delete(p, rtrLongerPulleyItm, 1)
		q.setLiftStage(p, rtrLiftLongerPulley)
		q.playMessages(p, "repairing-the-lift-adding-the-longer-pulley-beam")
	case rtrRopeItem:
		event.Handled = true
		if stage != rtrLiftPulley2 {
			return
		}
		p81Delete(p, rtrRopeItem, 1)
		q.setLiftStage(p, rtrLiftRope)
		q.playMessages(p, "repairing-the-lift-adding-the-rope")
	}
}

func (q *royalTrouble) handleEnginePlatformItem(p *game.Player, event *plugins.ItemOnObjectEvent, itemID int) {
	stage := q.liftStage(p)
	if itemID == rtrEngineItem && stage == rtrLiftBeam {
		event.Handled = true
		p81Delete(p, rtrEngineItem, 1)
		if q.coal(p) >= 5 {
			q.setLiftStage(p, rtrLiftDone)
			q.advanceMisc(p, rtrMiscLift)
		} else {
			q.setLiftStage(p, rtrLiftEngine)
		}
		q.playMessages(p, "repairing-the-lift-adding-the-engine")
		return
	}
	if itemID == rtrCoalItem {
		event.Handled = true
		if stage < rtrLiftEngine {
			return
		}
		q.addCoal(p)
	}
}

func (q *royalTrouble) addCoal(p *game.Player) {
	if q.coal(p) >= 5 {
		q.playMessages(p, "repairing-the-lift-attempting-to-overfill-the-engine")
		return
	}
	p81Delete(p, rtrCoalItem, 1)
	q.setCoal(p, q.coal(p)+1)
	if q.liftStage(p) >= rtrLiftEngine && q.coal(p) >= 5 {
		q.setLiftStage(p, rtrLiftDone)
		q.advanceMisc(p, rtrMiscLift)
	}
	q.playMessages(p, "repairing-the-lift-adding-coal-to-the-engine")
}

func (q *royalTrouble) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	pair := func(a, b int) bool {
		return event.UsedItemID == a && event.UsedWithItemID == b ||
			event.UsedItemID == b && event.UsedWithItemID == a
	}
	switch {
	case pair(rtrCoalItem, rtrEngineItem):
		event.Handled = true
		if q.liftStage(p) >= rtrLiftEngine {
			return
		}
		q.addCoal(p)
	case pair(rtrBeamItem, rtrPulleyBeamItem):
		event.Handled = true
		p81Delete(p, rtrBeamItem, 1)
		p81Delete(p, rtrPulleyBeamItem, 1)
		p81Give(p, rtrLongPulleyItem, 1)
		q.playMessages(p, "repairing-the-lift-creating-a-long-pulley-beam")
	case pair(rtrBeamItem, rtrLongPulleyItem):
		event.Handled = true
		p81Delete(p, rtrBeamItem, 1)
		p81Delete(p, rtrLongPulleyItem, 1)
		p81Give(p, rtrLongerPulleyItm, 1)
		q.playMessages(p, "repairing-the-lift-creating-a-longer-pulley-beam")
	}
}

// --- Items (diary, letter, manual) ---

func (q *royalTrouble) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if !strings.EqualFold(event.Option, "read") {
		return
	}
	p := event.Player
	for _, id := range rtrDiaryItems {
		if event.ItemID == id {
			event.Handled = true
			rtrSetFlag(p, rtrDiaryReadAttr, true)
			q.readNextDiaryChapter(p)
			if q.chapters(p) >= 5 {
				q.advanceMisc(p, rtrMiscDiary)
			}
			q.openDiary(p)
			return
		}
	}
	switch event.ItemID {
	case rtrLiftManualItem:
		event.Handled = true
		q.rt.openBook(p, "AMCE Lift-In-A-Box User Manual", rtrManualPages, nil)
	case rtrLetterItem:
		event.Handled = true
		q.play(p, rtrSigridNPC,
			"at-peace-once-again-reading-the-letter-queen-sigrid-gives-the-player")
	}
}

func (q *royalTrouble) handleGroundItemClick(event *plugins.GroundItemClickEvent) bool {
	if event == nil || event.Player == nil || event.GroundItemID != rtrLiftManualItem {
		return false
	}
	event.Handled = true
	q.rt.openBook(event.Player, "AMCE Lift-In-A-Box User Manual", rtrManualPages, nil)
	return true
}

func (q *royalTrouble) openDiary(p *game.Player) {
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	paragraphs := q.diaryParagraphs(p)
	builder := game.NewDialogueChainBuilder()
	for i, paragraph := range paragraphs {
		builder.Add(game.NewStatementDialogue(i, paragraph))
	}
	builder.Add(game.NewEndDialogue(len(paragraphs)))
	manager.StartDialogues(builder)
}

func (q *royalTrouble) diaryParagraphs(p *game.Player) []string {
	kin := "daughter"
	if rtrPartnerIsBrand(p) {
		kin = "son"
	}
	return []string{
		"Property of Armod Brundtson",
		"Read at your peril!",
		"If you steal this book, my dad will beat you up!",
		"Year 3 of trials, day 20",
		"We're doing really badly at the trials. Beigarth broke his lyre for the fifth time, Hild got lost in the maze again, and Reinn and Signy were both sick all over Manni. When are we going to finish these trials and become adults? My father keeps telling me to improve, saying that I should try harder to become a proper Fremennik adult.",
		"Year 4 of trials, day 144",
		"The trials aren't going well. I broke my arm while fighting a cow, and Beigarth almost fell into the furnace. Luckily, my father saved him and Signy from spilling molten iron all over the adults. Askeladden's already become an adult and keeps making fun of us. He really annoys me.",
		"Year 5 of trials, day 78",
		"It's not fair! Father said that me and my friends might never pass our trials. They don't want us helping other people with their trials, either. And now he says we have to leave Rellekka! How can they exile us?",
		"Year 5 of trials, day 89",
		"Signy said she heard about two island kingdoms that had been at war for hundreds of years. If we go there and make peace, will my father finally agree that we're true Fremennik adults?",
		"Year 5 of trials, day 93",
		"Life's not fair! We got to the island kingdoms and they said that an adventurer had recently made peace, by promising to marry the " + kin + " of the king! Why does this always happen to us? If we'd just been a little earlier, I could have married the king's " + kin + ".",
		"Year 5 of trials, day 95",
		"Beigarth says that just because they're at peace now doesn't mean they always will be. He says he has a plan.",
		"Beigarth's plan is great! Now all we have to do is find the right armour, and a place in one of the caves. Father's going to be so impressed with me...",
		"Year 5 of trials, day 98",
		"The plan's worked! The kingdoms are at war again, and no-one knows we were those soldiers. All we need to do is make peace, and the council at home will be so impressed that they'll make us adults right away!",
		"Year 5 of trials, day 99",
		"Why did it go so wrong? We were just about to get the goods back, but there are MONSTERS in there! I'm not going anywhere near that giant snake, and I think the others agree with me. We're cold and hungry and can't go back to the town, because we got drunk in the inn and then couldn't pay. It's so bad that we've had to burn bits of my diary to keep warm.",
		"Someone, please help us...",
	}
}

// --- Ladders, zones, boss ---

func (q *royalTrouble) handleClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	p := request.Player
	if request.ObjectID == rtrLightExitObj {
		if q.stage(p) == 0 || q.misc(p) < rtrMiscBoss {
			return
		}
		request.Handled = true
		q.climbCaveExit(p)
		return
	}
	if request.ObjectID != rtrLadderDownObj {
		return
	}
	if q.quest.IsComplete(p) {
		return
	}
	if q.stage(p) == 0 || q.misc(p) < rtrMiscScroll || !p81Has(p, rtrScrollItem, 1) {
		request.Handled = true
		q.play(p, rtrDungeonGuardNPC,
			"to-the-dungeon-with-you-attempting-to-enter-the-dungeon-without-the-scroll")
		return
	}
	if q.misc(p) == rtrMiscScroll {
		q.play(p, rtrDungeonGuardNPC,
			"to-the-dungeon-with-you-entering-the-dungeon-with-the-scroll")
	}
}

func (q *royalTrouble) handleZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil || q.stage(event.Player) == 0 {
		return
	}
	p := event.Player
	switch event.Zone {
	case rtrDungeonZone:
		if q.misc(p) >= rtrMiscScroll && q.misc(p) < rtrMiscDungeon {
			q.setMisc(p, rtrMiscDungeon)
		}
	case rtrBossZone:
		q.ensureBoss(p)
		q.recoverHeavyBox(p)
	}
}

func (q *royalTrouble) handleBossRoomExit(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil {
		q.clearBoss(event.Player)
	}
}

func (q *royalTrouble) ownsHeavyBox(p *game.Player) bool {
	if p81Has(p, rtrHeavyBoxItem, 1) || k132aBanked(p, rtrHeavyBoxItem) {
		return true
	}
	if manager := q.api.GetItemOnGroundManager(); manager != nil {
		for _, ground := range manager.Items() {
			if ground != nil && !ground.PendingRemoval &&
				ground.Owner == p.Username && ground.ItemID == rtrHeavyBoxItem {
				return true
			}
		}
	}
	return false
}

func (q *royalTrouble) dropHeavyBox(p *game.Player) bool {
	if p == nil || q.ownsHeavyBox(p) {
		return false
	}
	if q.api.GetItemOnGroundManager() == nil {
		return false
	}
	p81Drop(p, rtrHeavyBoxItem, 1, rtrHeavyBoxTile)
	return true
}

func (q *royalTrouble) recoverHeavyBox(p *game.Player) {
	if p == nil || q.stage(p) == 0 || q.quest.IsComplete(p) || q.misc(p) < rtrMiscBoss {
		return
	}
	q.dropHeavyBox(p)
}

func (q *royalTrouble) ensureBoss(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	misc := q.misc(p)
	if misc < rtrMiscKids || misc >= rtrMiscBoss || q.quest.IsComplete(p) {
		return
	}
	if q.bosses[p] != nil {
		return
	}
	if npc := p81SpawnOwner(q.api, rtrSnakeNPC, rtrBossTile, p); npc != nil {
		q.bosses[p] = npc
	}
}

func (q *royalTrouble) clearBoss(p *game.Player) {
	if npc := q.bosses[p]; npc != nil {
		q.api.RemoveNpc(npc)
		delete(q.bosses, p)
	}
}

func (q *royalTrouble) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != rtrSnakeNPC || event.Killer == nil || event.NPC == nil {
		return
	}
	p := event.Killer
	if q.bosses[p] != event.NPC {
		return
	}
	delete(q.bosses, p)
	if q.stage(p) == 0 {
		return
	}
	if q.misc(p) < rtrMiscBoss {
		q.setMisc(p, rtrMiscBoss)
	}
	q.dropHeavyBox(p)
	q.playMessages(p, "those-meddling-kids-upon-killing-the-giant-sea-snake")
}

// Combat.RoyalTrouble.js: the snake needs 40 Slayer.
func (q *royalTrouble) canAttack(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	target := event.Target.AsNPC()
	if attacker == nil || target == nil || target.ContentID() != rtrSnakeNPC {
		return
	}
	if attacker.Skills().CurrentLevel(game.SkillSlayer) >= 40 {
		return
	}
	allowed := false
	event.Allow = &allowed
	attacker.SendMessage("You need a higher Slayer level to know how to wound this monster.")
}

// --- Journal / lifecycle ---

func (q *royalTrouble) buildJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	if stage >= rtrStageComplete {
		return []string{
			"<str>Advisor Ghrim sent me to investigate the quarrel between King</str>",
			"<str>Vargas and Queen Sigrid.</str>",
			"<str>I repaired the dungeon lift and found the burnt diary of Armod,</str>",
			"<str>one of five Rellekkan teenagers hiding in the caves.</str>",
			"<str>I killed the giant sea snake and returned the stolen goods.</str>",
			"<str>Queen Sigrid's letter of apology brought peace once again.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= rtrStagePartner {
		if q.etc(p) >= rtrEtcBox {
			return []string{
				"I should deliver <col=800000>Queen Sigrid's letter</col> to King Vargas.",
			}
		}
		switch misc := q.misc(p); {
		case misc >= rtrMiscBoss:
			return []string{"I should take the heavy box to <col=800000>Queen Sigrid</col> in Etceteria."}
		case misc >= rtrMiscKids:
			return []string{"I must kill the <col=800000>giant sea snake</col> in the caves and take back the stolen goods."}
		case misc >= rtrMiscDiary:
			return []string{"I have the full diary. I should squeeze through the crevice and deal with the snake."}
		case misc >= rtrMiscLift:
			return []string{"The lift is working. I should explore the caves and find the burnt diary pages."}
		case misc >= rtrMiscDonal:
			return []string{
				"Donal gave me a mining prop. I should explore the caves the dwarves uncovered,",
				"collect the burnt diary pages and find the monster.",
			}
		case misc >= rtrMiscScroll:
			return []string{"The King gave me a scroll. I should enter the dungeons beneath the castle."}
		case misc >= rtrMiscSailor:
			return []string{
				"The sailor says the only visitors were some teenagers. I should ask",
				"<col=800000>King Vargas</col> for permission to enter the dungeons.",
			}
		case misc >= rtrMiscGhrim:
			return []string{"I should ask <col=800000>Advisor Ghrim</col> about the suspicious soldiers."}
		case misc >= rtrMiscReported:
			return []string{"I should speak to <col=800000>Queen Sigrid</col> in Etceteria."}
		case misc >= rtrMiscInvestigate:
			return []string{
				"I should ask the citizens of Miscellania about the thefts,",
				"then report back to <col=800000>King Vargas</col>.",
			}
		default:
			return []string{"I should speak to <col=800000>King Vargas</col> about the kingdom."}
		}
	}
	if stage >= rtrStageStarted {
		return []string{
			"Advisor Ghrim says King Vargas and Queen Sigrid are quarrelling again.",
			"I should talk to <col=800000>Prince Brand</col> or <col=800000>Princess Astrid</col>.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Advisor Ghrim</col> in",
		"Miscellania Castle. It requires <col=800000>Throne of Miscellania</col>.",
	}
}

func (q *royalTrouble) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if rtrFlag(p, rtrDiaryReadAttr) && q.diaryChapters(p) == 0 {
		p.SetAttribute(rtrDiaryChapsAttr, 1)
	}
	q.rt.refreshQuestList(p, false)
	q.sendSideVarbits(p)
	q.recoverHeavyBox(p)
}

func (q *royalTrouble) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	q.clearBoss(event.Player)
	if sender := rtrCameraOf(event.Player); sender != nil {
		sender.SendCameraReset()
	}
}

func (q *royalTrouble) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	q.clearBoss(event.Player)
	if sender := rtrCameraOf(event.Player); sender != nil {
		sender.SendCameraReset()
	}
}

func registerRoyalTrouble(rt *runtime, api *plugins.Api) *royalTrouble {
	q := &royalTrouble{rt: rt, api: api, bosses: map[*game.Player]*game.NPC{}}
	for _, key := range []string{
		rtrMiscAttr, rtrEtcAttr, rtrMiscVillAttr, rtrEtcVillAttr, rtrUsedPropAttr,
		rtrLiftAttr, rtrRopelocAttr, rtrChaptersAttr, rtrFireBitsAttr,
		rtrDiaryReadAttr, rtrDiaryChapsAttr, rtrPlatformAttr, rtrCoalAttr,
		rtrCutsceneAttr, rtrCoinsAttr, rtrReturnedAttr, rtrKnowTeensAttr,
	} {
		api.PersistAttribute(key, nil)
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "royal_trouble",
		Name:            rtrPage,
		VarpID:          rtrVarp,
		HasVarp:         true,
		VarbitID:        rtrVarbitQuest,
		HasVarbit:       true,
		StartedValue:    intPtr(rtrStageStarted),
		CompletionValue: intPtr(rtrStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillAgility, Amount: 5000, Label: "Agility"},
			{SkillID: game.SkillSlayer, Amount: 5000, Label: "Slayer"},
			{SkillID: game.SkillHitpoints, Amount: 5000, Label: "Hitpoints"},
		},
		RewardItemLabel: "20,000 Coins",
		OtherRewards: []string{
			"Access to Managing Miscellania",
			"Etceteria docking (Sailing 65)",
			"Bosun Zarah crewmate (Sailing 80)",
		},
		BuildJournal: q.buildJournal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillAgility, 5000)
			p.Skills().AddExperiences(game.SkillSlayer, 5000)
			p.Skills().AddExperiences(game.SkillHitpoints, 5000)
		},
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:condition", q.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnNpcInteraction("Guard", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.handleHoleGuardTalk,
	})
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.handleKidTalk,
	})
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnItemOnObject(q.handleItemOnObject, nil)
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnItemAction(q.handleItemAction)
	api.OnGroundItemClick([]int{rtrLiftManualItem}, 3, q.handleGroundItemClick)
	api.OnCustomEvent("ladders:climb", q.handleClimb)
	api.OnCanAttack(q.canAttack)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnZoneEnter(rtrDungeonZone, q.handleZoneEnter)
	api.OnZoneEnter(rtrBossZone, q.handleZoneEnter)
	api.OnZoneExit(rtrBossZone, q.handleBossRoomExit)
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(q.handleLogout)
	api.OnPlayerDeath(q.handlePlayerDeath)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.sendSideVarbits(p)
		}
	})
	return q
}
