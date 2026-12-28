package quests

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// The Slug Menace (upstream SlugMenace.Quest.js +
// slugmenace/ Journal, Puzzle and Scenes companions).
//
// slug2_prog (varbit 2610 of varp 874): 1 started, 2
// briefed (O'Niall names Holgart, Hobb and Maledict), 3
// reported, 4 door scanned, 5 translated, 6 Savant's
// information, 7 O'Niall warned, 8 Hobb seen at the
// church, 9 pages requested, 10 swamp paste refused, 11
// glue made, 12 prince killed and back in Falador, 14
// complete (13 is the cache's chair transform, unused).
// The sub-varbits carry the tracks (2614-2617), the used
// runes (2622-2627), the one-way flags and the mayor
// scan; varp 875 is 1 while the fixed page is held
// before completion.
//
// Named Go approximations: the page puzzle's saved state
// is a flat int list, not upstream's object; the death
// scene's separate camera move/look rates use the move
// rates (QuestScenes.Camera takes one pair); the prayer
// drain runs off the resolved-hit hook (no
// damage-apply seam); a ferry crossing no plugin claims
// lands the player on the platform/shore tile instead of
// leaving them where they stood; the CommOrb scan's
// near-Hobb check falls back to the Witchaven mayor area
// when no NPC list is wired.

const (
	slmPage = "The Slug Menace"

	slmVarp        = 874
	slmVarbitStage = 2610
	slmVarpFixed   = 875

	slmStageStarted     = 1
	slmStageBriefed     = 2
	slmStageReported    = 3
	slmStageDoorScanned = 4
	slmStageTranslated  = 5
	slmStageSavantInfo  = 6
	slmStageWarned      = 7
	slmStageHobbSeen    = 8
	slmStagePages       = 9
	slmStagePaste       = 10
	slmStageGlue        = 11
	slmStagePrinceDead  = 12
	slmStageComplete    = 14

	slmSkillRequirement = 30

	slmTiffyPage  = "Sir Tiffy Cashien"
	slmSavantNPC  = 4931
	slmJorralNPC  = 3490
	slmEzekialNPC = 4789
	slmBaileyNPC  = 5066

	slmPrinceFightNPC    = 4797
	slmPrinceNPC         = 4798
	slmQueenNPC          = 4796
	slmHobbChurchNPC     = 4785
	slmHobbDoorNPC       = 4786
	slmTrackHolgart      = 1
	slmTrackHobb         = 2
	slmTrackMaledict     = 4
	slmAllTracks         = 7
	slmVarbitTrackHolg   = 2614
	slmVarbitTrackHobb   = 2615
	slmVarbitTrackMaled  = 2616
	slmVarbitAllTracks   = 2617
	slmVarbitUsedRunes   = 2627
	slmVarbitScanMayor   = 2621
	slmAtmosphericVarbit = 16110

	slmCommOrbItem       = 6635
	slmCommOrbV2Item     = 9681
	slmTranscriptionItem = 9682
	slmDeadSlugItem      = 9683
	slmPage1Item         = 9684
	slmPage2Item         = 9685
	slmPage3Item         = 9686
	slmGlueItem          = 9680
	slmSwampPasteItem    = 1941
	slmRuneEssenceItem   = 1436
	slmPureEssenceItem   = 7936
	slmScrollItem        = 9700

	slmRuinEntranceObj  = 18270
	slmDungeonExitObj   = 18354
	slmHiddenMultiObj   = 19124
	slmHiddenWallObj    = 18359
	slmHiddenOpeningObj = 18360
	slmPassageObj       = 18412
	slmDeskObj          = 18224
	slmGooObj           = 18434

	slmTracksAttr      = "quest.the_slug_menace.tracks"
	slmUsedRunesAttr   = "quest.the_slug_menace.used-runes"
	slmFlagsAttr       = "the-slug-menace:flags"
	slmScanMayorAttr   = "the-slug-menace:scan-mayor"
	slmStageFormatAttr = "the-slug-menace:stage-format"
	slmPuzzleAttr      = "the-slug-menace:fragment-puzzle"
	slmSceneExitAttr   = "the-slug-menace:scene-exit"
	slmOldWallAttr     = "quest.the_slug_menace.wall-open"
	slmOldDoorAttr     = "quest.the_slug_menace.door-revealed"
	slmOldMaledictAttr = "quest.the_slug_menace.maledict-asked"

	slmStartHook = "quest:the-slug-menace:start"

	slmAnimScan       = 4839
	slmAnimPush       = 4834
	slmAnimSqueeze    = 752
	slmAnimCook       = 899
	slmAnimEnchant    = 791
	slmAnimDoorRune   = 4834
	slmAnimPlayerBlow = 4841
	slmAnimPrinceDie  = 4830
	slmAnimStuck      = 4826
	slmAnimTeleport   = 1816
	slmAnimQueenCast  = 4842

	slmGFXScanMayor = 799
	slmGFXScan      = 2721
	slmGFXEnchant   = 186
	slmGFXTeleport  = 342
	slmGFXDoorOpen  = 798
	slmGFXPrinceGoo = 796
	slmGFXGoo       = 793
	slmGFXBlob      = 792
	slmProjGoo      = 794

	slmSoundScan       = 1900
	slmSoundSqueeze    = 1107
	slmSoundDesk       = 64
	slmSoundDeskLocked = 2402
	slmSoundEnchant    = 2710
	slmSoundDoorRune   = 3032
	slmSoundDoorTouch  = 3029
	slmSoundDoorOpen   = 3033
	slmSoundDoorRumble = 3030
	slmSoundTeleport   = 199
	slmSoundTeleport2  = 200
	slmSoundQueen      = 3031
	slmSoundGoo        = 3035

	slmSongSilence = 147
)

var (
	slmTiffyNPCs    = map[int]bool{4687: true, 8045: true, 8157: true, 8165: true, 8173: true, 11021: true}
	slmONiallNPCs   = map[int]bool{6242: true, 4781: true, 4782: true}
	slmHobbNPCs     = map[int]bool{6243: true, 4783: true, 4784: true}
	slmMaledictNPCs = map[int]bool{6244: true, 4787: true, 4788: true}
	slmJebNPCs      = map[int]bool{6252: true, 6241: true, 4802: true, 4803: true}
	slmVillagerNPCs = map[int]bool{
		4790: true, 4791: true, 4792: true, 4793: true, 4794: true, 4795: true,
		6245: true, 6246: true, 6247: true, 6248: true, 6249: true, 6250: true,
	}
	slmPossessedVillagers = map[int]bool{4791: true, 4793: true, 4795: true}
	slmChiselItems        = map[int]bool{1755: true, 1756: true, 5601: true}
	slmFragmentItems      = []int{9687, 9688, 9689}
	slmDoorObjs           = map[int]bool{18413: true, 18414: true, 18415: true}
	slmHiddenObjs         = map[int]bool{slmHiddenMultiObj: true, slmHiddenWallObj: true, slmHiddenOpeningObj: true}
	slmBoxSteps           = map[string]bool{"qu7kOj": true, "zdFV9t": true, "i4nECO": true, "q1AVRm": true}
)

type slmRune struct {
	name     string
	blank    int
	finished int
	varbit   int
	bit      int
	altar    int
	variant  string
	shapeOpt string
}

var slmRunes = []slmRune{
	{"earth", 9694, 9695, 2622, 1, 34763, "crafting-the-runes-enchanting-the-earth-rune", "shape-earth"},
	{"air", 9692, 9693, 2623, 2, 34760, "crafting-the-runes-enchanting-the-air-rune", "shape-air"},
	{"fire", 9698, 9699, 2624, 4, 34764, "crafting-the-runes-enchanting-the-fire-rune", "shape-fire"},
	{"water", 9690, 9691, 2625, 8, 34762, "crafting-the-runes-enchanting-the-water-rune", "shape-water"},
	{"mind", 9696, 9697, 2626, 16, 34761, "crafting-the-runes-enchanting-the-mind-rune", "shape-mind"},
}

// slmFlag pairs a flag bit with its sub-varbit.
type slmFlag struct{ bit, varbit int }

var (
	slmFlagONiallControl = slmFlag{1, 2630}
	slmFlagWallOpen      = slmFlag{2, 2618}
	slmFlagHaveSlug      = slmFlag{4, 2631}
	slmFlagSavantScan    = slmFlag{8, 2613}
	slmFlagDoorScan      = slmFlag{16, 2620}
	slmFlagTornPages     = slmFlag{32, 2619}
	slmFlagFixedPage     = slmFlag{64, 2611}
	slmFlagQueenDoor     = slmFlag{128, 2628}
	slmFlagSavantInfo    = slmFlag{256, 2612}
	slmAllFlags          = []slmFlag{
		slmFlagONiallControl, slmFlagWallOpen, slmFlagHaveSlug, slmFlagSavantScan,
		slmFlagDoorScan, slmFlagTornPages, slmFlagFixedPage, slmFlagQueenDoor, slmFlagSavantInfo,
	}
)

type slmPendingShape struct {
	rune    slmRune
	success bool
}

type slmSceneState struct {
	next      func()
	hobb      *game.NPC
	prince    *game.NPC
	queen     *game.NPC
	church    bool
	dying     bool
	falador   bool
	doorPart  int // 0 none, 1 opening talk, 2 prince walks, 3 fight
	deathPart int // -1 none, else part index
}

type slugMenace struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes
	random func() float64

	pendingShape      map[*game.Player]slmPendingShape
	prompted          map[*game.Player]bool
	savantAfterJorral map[*game.Player]bool
	plays             map[*game.Player]*slmSceneState
	puzzleOpen        map[*game.Player]*slmPuzzleState
}

func (s *slugMenace) stage(p *game.Player) int { return s.quest.GetStage(p) }

func (s *slugMenace) later(p *game.Player, ticks int, fn func()) {
	s.rt.p81Later(p, ticks, fn)
}

func slmSendVarbit(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func slmSendVarp(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarp(id, value)
	}
}

func slmSound(p *game.Player, id, delay int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(id, 255, delay)
	}
}

func slmStatements(p *game.Player, lines []string) {
	chain := game.NewDialogueChainBuilder()
	for i, line := range lines {
		chain.Add(game.NewStatementDialogue(i, line))
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

func (s *slugMenace) hasFlag(p *game.Player, flag slmFlag) bool {
	return p81Attr(p, slmFlagsAttr)&flag.bit != 0
}

func (s *slugMenace) setFlag(p *game.Player, flag slmFlag) {
	p.SetAttribute(slmFlagsAttr, p81Attr(p, slmFlagsAttr)|flag.bit)
	slmSendVarbit(p, flag.varbit, 1)
}

func (s *slugMenace) trackSet(p *game.Player, track int) bool {
	return p81Attr(p, slmTracksAttr)&track != 0
}

func (s *slugMenace) allTracks(p *game.Player) bool {
	return p81Attr(p, slmTracksAttr)&slmAllTracks == slmAllTracks
}

func (s *slugMenace) setTrack(p *game.Player, track int) {
	if s.trackSet(p, track) {
		return
	}
	tracks := p81Attr(p, slmTracksAttr) | track
	p.SetAttribute(slmTracksAttr, tracks)
	s.sendTracks(p)
}

func (s *slugMenace) sendTracks(p *game.Player) {
	tracks := p81Attr(p, slmTracksAttr)
	slmSendVarbit(p, slmVarbitTrackHolg, boolInt(tracks&slmTrackHolgart != 0))
	slmSendVarbit(p, slmVarbitTrackHobb, boolInt(tracks&slmTrackHobb != 0))
	slmSendVarbit(p, slmVarbitTrackMaled, boolInt(tracks&slmTrackMaledict != 0))
	slmSendVarbit(p, slmVarbitAllTracks, tracks&slmAllTracks)
}

func (s *slugMenace) usedRunes(p *game.Player) int { return p81Attr(p, slmUsedRunesAttr) }

func (s *slugMenace) sendUsedRunes(p *game.Player) {
	used := s.usedRunes(p)
	for _, rune := range slmRunes {
		slmSendVarbit(p, rune.varbit, boolInt(used&rune.bit != 0))
	}
	slmSendVarbit(p, slmVarbitUsedRunes, used)
}

func slmHasOrb(p *game.Player) bool {
	return p81Has(p, slmCommOrbItem, 1) || p81Has(p, slmCommOrbV2Item, 1)
}

func (s *slugMenace) pageSearch(p *game.Player) bool {
	stage := s.stage(p)
	return stage >= slmStagePages && stage <= slmStageGlue && !s.hasFlag(p, slmFlagQueenDoor)
}

func (s *slugMenace) questComplete(key string, p *game.Player) bool {
	if quest := s.rt.questByKey(key); quest != nil {
		return quest.IsComplete(p)
	}
	return false
}

func (s *slugMenace) questStage(key string, p *game.Player) int {
	if quest := s.rt.questByKey(key); quest != nil {
		return quest.GetStage(p)
	}
	return p81Attr(p, stageAttribute(key))
}

func (s *slugMenace) requirementsMet(p *game.Player) bool {
	return s.questComplete("wanted", p) && s.questComplete("sea_slug", p)
}

func (s *slugMenace) skillsMet(p *game.Player) bool {
	skills := p.Skills()
	for _, skill := range []int{game.SkillCrafting, game.SkillRunecrafting, game.SkillSlayer, game.SkillThieving} {
		if skills.MaxLevel(skill) < slmSkillRequirement {
			return false
		}
	}
	return true
}

func (s *slugMenace) canStart(p *game.Player) bool {
	return s.requirementsMet(p) && s.skillsMet(p) && slmHasOrb(p)
}

// deviousOwnsTiffy: Devious Minds borrows Sir Tiffy at
// its stage 9, and while it runs unstarted Slug stays out.
func (s *slugMenace) deviousOwnsTiffy(p *game.Player) bool {
	stage := s.questStage("devious_minds", p)
	if stage == 9 && !s.questComplete("devious_minds", p) {
		return true
	}
	return s.stage(p) == 0 && stage > 0 && !s.questComplete("devious_minds", p)
}

func (s *slugMenace) holgartLostBoat(p *game.Player) bool {
	return s.stage(p) >= slmStageStarted &&
		(s.trackSet(p, slmTrackHolgart) || s.stage(p) >= slmStageReported)
}

// ---- variant selection ----

func (s *slugMenace) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	var variant string
	switch {
	case slmTiffyNPCs[ctx.NpcID]:
		return s.tiffyVariant(p)
	case slmONiallNPCs[ctx.NpcID]:
		variant = s.oniallVariant(p)
	case slmHobbNPCs[ctx.NpcID]:
		variant = s.hobbVariant(p)
	case slmMaledictNPCs[ctx.NpcID]:
		variant = s.maledictVariant(p)
	case slmJebNPCs[ctx.NpcID]:
		variant = s.jebVariant(p)
	case slmVillagerNPCs[ctx.NpcID]:
		shown := ctx.NpcID
		if ctx.NPC != nil {
			shown = ctx.NPC.ContentID()
		}
		if slmPossessedVillagers[shown] || slmPossessedVillagers[ctx.NpcID] {
			variant = "post-quest-dialogue"
		} else {
			variant = "pre-quest-dialogue"
		}
	case ctx.NpcID == slmJorralNPC:
		if s.stage(p) == slmStageDoorScanned {
			variant = "the-pages-talking-to-jorral"
		}
	case ctx.NpcID == slmEzekialNPC:
		if s.pageSearch(p) && !p81Has(p, slmPage2Item, 1) {
			variant = "the-pages-talking-to-ezekial-lovecraft-after-brother-maledict-asks-about-the-pages"
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(slmPage, variant)
}

func (s *slugMenace) tiffyVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	if s.deviousOwnsTiffy(p) {
		return nil
	}
	stage := s.stage(p)
	switch {
	case stage >= slmStageComplete:
		return p81Variant(slmTiffyPage, "after-slug-menace")
	case stage == 0:
		switch {
		case !s.requirementsMet(p):
			return nil
		case !s.skillsMet(p):
			return p81Variant(slmPage, "starting-off-talking-to-sir-tiffy-cashien-without-the-requirements")
		case !slmHasOrb(p):
			return p81Variant(slmPage, "starting-off-talking-to-sir-tiffy-cashien-after-losing-the-commorb")
		}
		return p81Variant(slmPage, "starting-off-talking-to-sir-tiffy-cashien-to-start-the-quest")
	case !slmHasOrb(p):
		return p81Variant(slmPage, "starting-off-talking-to-sir-tiffy-cashien-after-losing-the-commorb")
	case stage >= slmStagePrinceDead:
		return p81Variant(slmPage, "the-imposing-door-talking-to-sir-tiffy-cashien-after-killing-the-slug-prince")
	}
	return p81Variant(slmPage, "starting-off-talking-to-sir-tiffy-cashien-after-starting-the-quest")
}

func (s *slugMenace) oniallVariant(p *game.Player) string {
	stage := s.stage(p)
	switch {
	case stage < slmStageStarted:
		return "witchaven-talking-to-col-o-niall"
	case stage >= slmStagePrinceDead:
		return ""
	case !slmHasOrb(p):
		if p81FreeSlots(p) < 1 {
			return ""
		}
		return "crafting-the-runes-talking-to-col-o-niall-after-losing-the-commorb"
	case stage == slmStageStarted:
		return "witchaven-talking-to-col-o-niall"
	case stage == slmStageBriefed:
		if s.allTracks(p) {
			return "witchaven-talking-to-col-o-niall-after-talking-to-mayor-hobb"
		}
		return "witchaven-talking-to-col-o-niall-before-getting-all-the-information"
	case stage == slmStageSavantInfo:
		return "the-pages-talking-to-col-o-niall-after-learning-about-mother-mallum"
	case s.pageSearch(p) && !s.hasFlag(p, slmFlagFixedPage) &&
		!slmHasFragments(p) && p81Has(p, slmPage1Item, 1) && p81Has(p, slmPage2Item, 1):
		return "the-pages-talking-to-col-o-niall-while-looking-for-the-final-page"
	case stage >= slmStageWarned:
		return "the-pages-talking-to-col-o-niall-again"
	}
	return "witchaven-talking-to-col-o-niall-before-getting-all-the-information"
}

func slmHasFragments(p *game.Player) bool {
	for _, id := range slmFragmentItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (s *slugMenace) hobbVariant(p *game.Player) string {
	stage := s.stage(p)
	switch {
	case stage < slmStageBriefed:
		return "witchaven-talking-to-mayor-hobb"
	case stage == slmStageBriefed && !s.trackSet(p, slmTrackHobb):
		return "witchaven-talking-to-mayor-hobb-2"
	}
	return "witchaven-talking-to-mayor-hobb-again"
}

func (s *slugMenace) maledictVariant(p *game.Player) string {
	stage := s.stage(p)
	switch {
	case stage >= slmStagePages:
		return "the-pages-talking-to-brother-maledict-again"
	case stage == slmStageHobbSeen:
		return "the-pages-talking-to-maledict-after-learning-about-mother-mallum"
	case stage < slmStageBriefed:
		return "witchaven-talking-to-brother-maledict"
	case stage == slmStageBriefed && !s.trackSet(p, slmTrackMaledict):
		return "witchaven-talking-to-brother-maledict-2"
	}
	return "witchaven-talking-to-brother-maledict-again"
}

func (s *slugMenace) jebVariant(p *game.Player) string {
	switch {
	case s.stage(p) < slmStageStarted:
		return "witchaven-talking-to-jeb"
	case p.Location().X >= 2750:
		return "witchaven-talking-to-jeb-at-the-fishing-platform"
	case s.holgartLostBoat(p):
		return "witchaven-talking-to-jeb-after-holgart-says-to-ask-him-about-a-boat"
	}
	return "witchaven-talking-to-jeb-before-holgart-mentions-the-boat"
}

// Named talk-to claims: Holgart, Bailey, Jeb and the
// mayor scan. False falls through to the variant/Sea Slug.
func (s *slugMenace) talkHolgart(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := s.stage(p)
	switch {
	case stage == slmStageBriefed && !s.trackSet(p, slmTrackHolgart):
		return s.rt.startTranscript(p, event.NpcID, slmPage, "witchaven-talking-to-holgart", event.NPC)
	case s.holgartLostBoat(p) && stage < slmStageComplete:
		return s.rt.startTranscript(p, event.NpcID, slmPage, "witchaven-talking-to-holgart-again", event.NPC)
	}
	return false
}

func (s *slugMenace) travelHolgart(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if s.holgartLostBoat(p) && s.stage(p) < slmStageComplete {
		return s.rt.startTranscript(p, event.NpcID, slmPage, "witchaven-talking-to-holgart-again", event.NPC)
	}
	return false
}

func (s *slugMenace) talkBailey(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := s.stage(p)
	if stage < slmStageStarted || stage >= slmStageComplete {
		return false
	}
	variant := "witchaven-talking-to-bailey-at-the-fishing-platform"
	if stage == slmStagePaste || stage == slmStageGlue {
		variant = "the-pages-talking-to-bailey-after-learning-about-the-glue"
	}
	return s.rt.startTranscript(p, event.NpcID, slmPage, variant, event.NPC)
}

func (s *slugMenace) talkJeb(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if s.stage(p) < slmStageStarted {
		return false
	}
	return s.rt.startTranscript(p, event.NpcID, slmPage, s.jebVariant(p), event.NPC)
}

func (s *slugMenace) talkHobb(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if s.stage(p) == slmStageBriefed && s.trackSet(p, slmTrackHobb) &&
		p81Attr(p, slmScanMayorAttr) == 0 && slmHasOrb(p) {
		return s.rt.startTranscript(p, slmSavantNPC, slmPage,
			"witchaven-savant-asking-to-scan-the-mayor", nil)
	}
	return false
}

// ---- conditions, start, actions ----

func slmHasChisel(p *game.Player) bool {
	for id := range slmChiselItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func slmEssenceAmount(p *game.Player) int {
	if p == nil || p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(slmRuneEssenceItem) + p.Inventory().GetAmount(slmPureEssenceItem)
}

func (s *slugMenace) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.StepID == "" {
		return nil
	}
	p := event.Player
	full := p81FreeSlots(p) < 1
	switch event.StepID {
	case "QCYHeQ", "bUTtuN", "fOsyy-": // no CommOrb
		return p81Answer(!slmHasOrb(p))
	case "Z3OYJz": // has CommOrb
		return p81Answer(slmHasOrb(p))
	case "qD7fRj", "vfZW8h", "efYvu4": // full
		return p81Answer(full)
	case "M3YJU2": // space
		return p81Answer(!full)
	case "NBrQCq": // full and no transcription
		return p81Answer(full && !p81Has(p, slmTranscriptionItem, 1))
	case "sEmc0h":
		return p81Answer(!p81Has(p, slmTranscriptionItem, 1))
	case "7gs5Ss": // full and page 1 not granted
		return p81Answer(full && !p81Has(p, slmPage1Item, 1))
	case "X95XqV":
		return p81Answer(p81FreeSlots(p) < 3)
	case "xSBg2p":
		return p81Answer(!p81Has(p, slmDeadSlugItem, 1))
	case "oj0WZU":
		return p81Answer(!slmHasChisel(p))
	case "7GC2LN":
		return p81Answer(slmEssenceAmount(p) == 0)
	case "3Dotry":
		pending, ok := s.pendingShape[p]
		return p81Answer(ok && !pending.success)
	case "ypS1Qi":
		pending, ok := s.pendingShape[p]
		return p81Answer(ok && pending.success)
	case "upb-U5": // While Guthix Sleeps complete
		return p81Answer(s.questComplete("while_guthix_sleeps", p))
	}
	return nil
}

// handleConditionChosen: Tiffy's replacement CommOrb.
func (s *slugMenace) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.StepID == "M3YJU2" && slmTiffyNPCs[event.NPCID] && !slmHasOrb(event.Player) {
		s.grantReplacementOrb(event.Player)
	}
}

func (s *slugMenace) grantReplacementOrb(p *game.Player) {
	if s.stage(p) >= slmStageComplete || slmHasOrb(p) || p81FreeSlots(p) < 1 {
		return
	}
	if s.stage(p) == 0 {
		p81Give(p, slmCommOrbItem, 1)
	} else {
		p81Give(p, slmCommOrbV2Item, 1)
	}
}

func (s *slugMenace) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	// The start itself is on the line; nothing to do here
	// beyond claiming the hook by name.
	_ = event.Hook == slmStartHook && slmTiffyNPCs[event.NPCID]
}

func (s *slugMenace) startQuest(p *game.Player) {
	if s.stage(p) != 0 || !s.canStart(p) {
		return
	}
	if p81Has(p, slmCommOrbItem, 1) && !p81Has(p, slmCommOrbV2Item, 1) {
		p81Delete(p, slmCommOrbItem, 1)
		p81Give(p, slmCommOrbV2Item, 1)
	}
	s.quest.SetStage(p, slmStageStarted)
}

func (s *slugMenace) travel(p *game.Player, route string, fallback game.Location) {
	event := &FerriesTravelEvent{Player: p, Route: route}
	s.api.EmitCustomEvent("ferries:travel", event)
	if !event.Handled {
		p81Move(p, fallback)
	}
}

func (s *slugMenace) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p, stepID := event.Player, event.StepID
	if stepID == slmSceneStepID {
		event.Handled = true
		event.End = true
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		if state := s.plays[p]; state != nil && state.next != nil {
			next := state.next
			state.next = nil
			next()
		}
		return
	}
	if event.Kind == "message" {
		switch stepID {
		case "dEwoRO": // arrive at the fishing platform
			event.Handled = true
			event.End = true
			s.travel(p, "sea-slug-platform", game.Location{X: 2782, Y: 3273, Z: 0})
		case "j6g4Cr": // the boat arrives at Witchaven
			event.Handled = true
			event.End = true
			s.travel(p, "sea-slug-witchaven", game.Location{X: 2722, Y: 3305, Z: 0})
		default:
			if slmBoxSteps[stepID] {
				event.Box = &game.NpcDialogueBox{Statement: true}
			}
		}
		return
	}
	switch stepID {
	case "3Tep8t": // receive the door transcription
		event.Handled = true
		if !p81Has(p, slmTranscriptionItem, 1) && p81FreeSlots(p) >= 1 {
			p81Give(p, slmTranscriptionItem, 1)
		}
	case "usNZAT": // receive CommOrb v2 by post
		event.Handled = true
		if !slmHasOrb(p) && p81FreeSlots(p) >= 1 {
			p81Give(p, slmCommOrbV2Item, 1)
		}
	case "IE1248":
		event.Handled = true
		s.finishShape(p, false)
	case "UADauT":
		event.Handled = true
		s.finishShape(p, true)
	case "YMQ0V4": // complete
		event.Handled = true
		event.End = true
		if slmTiffyNPCs[event.NPCID] && s.stage(p) >= slmStagePrinceDead &&
			s.stage(p) < slmStageComplete {
			s.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- stage moves on lines ----

func (s *slugMenace) advanceOn(p *game.Player, from, to int) {
	if s.stage(p) == from {
		s.quest.SetStage(p, to)
	}
}

func (s *slugMenace) giveTranscription(p *game.Player) {
	if !p81Has(p, slmTranscriptionItem, 1) && p81FreeSlots(p) >= 1 {
		p81Give(p, slmTranscriptionItem, 1)
	}
}

func (s *slugMenace) givePieces(p *game.Player) {
	if slmHasFragments(p) || p81FreeSlots(p) < 3 {
		return
	}
	for _, id := range slmFragmentItems {
		p81Give(p, id, 1)
	}
	s.setFlag(p, slmFlagTornPages)
}

func (s *slugMenace) cookGlue(p *game.Player) {
	stage := s.stage(p)
	if stage != slmStagePaste && !(stage == slmStageGlue && !s.hasFlag(p, slmFlagFixedPage) &&
		!p81Has(p, slmGlueItem, 1)) {
		return
	}
	if !p81Has(p, slmDeadSlugItem, 1) {
		return
	}
	if slot := p.Inventory().GetSlotForItemID(slmDeadSlugItem); slot >= 0 {
		p.Inventory().SetItem(slot, game.NewItem(slmGlueItem, 1))
		p.Inventory().RefreshItems()
	} else {
		p81Delete(p, slmDeadSlugItem, 1)
		p81Give(p, slmGlueItem, 1)
	}
	s.advanceOn(p, slmStagePaste, slmStageGlue)
}

func (s *slugMenace) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, text, npcID := event.Player, event.Text, event.NPCID
	s.sceneLine(event)
	stage := s.stage(p)
	switch {
	case slmTiffyNPCs[npcID] && stage == 0 &&
		text == "Now, is there anything else I can do for you?":
		event.Before = func() { s.startQuest(p) }
	case slmONiallNPCs[npcID] && text == "Now what do you want to know.":
		event.After = func() { s.setFlag(p, slmFlagONiallControl) }
	case slmONiallNPCs[npcID] && stage == slmStageStarted &&
		text == "Will do Col. O'Niall. Thanks for the advice.":
		event.After = func() { s.advanceOn(p, slmStageStarted, slmStageBriefed) }
	case slmONiallNPCs[npcID] && stage == slmStageBriefed && s.allTracks(p) &&
		text == "Anything else I can do for you?":
		event.After = func() { s.advanceOn(p, slmStageBriefed, slmStageReported) }
	case slmONiallNPCs[npcID] && stage == slmStageSavantInfo &&
		strings.HasPrefix(text, "Of course! The temple of Saradomin"):
		event.After = func() { s.advanceOn(p, slmStageSavantInfo, slmStageWarned) }
	case slmONiallNPCs[npcID] && s.pageSearch(p) && !s.hasFlag(p, slmFlagFixedPage) &&
		text == "Don't mention it.":
		event.Before = func() { s.givePieces(p) }
	case slmHobbNPCs[npcID] && stage == slmStageBriefed && !s.trackSet(p, slmTrackHobb) &&
		text == "Is there anything else you need to know?":
		event.After = func() { s.setTrack(p, slmTrackHobb) }
	case slmMaledictNPCs[npcID] && stage == slmStageBriefed && !s.trackSet(p, slmTrackMaledict) &&
		text == "Well, that would make sense. Hmm, one more thing.":
		event.After = func() { s.setTrack(p, slmTrackMaledict) }
	case slmMaledictNPCs[npcID] && stage == slmStageHobbSeen &&
		text == "It is imperative that you find them.":
		event.Before = func() { s.advanceOn(p, slmStageHobbSeen, slmStagePages) }
	case stage == slmStageBriefed && !s.trackSet(p, slmTrackHolgart) &&
		text == "Aye. Fare thee well.":
		event.After = func() { s.setTrack(p, slmTrackHolgart) }
	case stage == slmStageBriefed && p81Attr(p, slmScanMayorAttr) == 0 &&
		text == "Sure thing, one moment.":
		event.After = func() {
			p.SetAttribute(slmScanMayorAttr, 1)
			slmSendVarbit(p, slmVarbitScanMayor, 1)
		}
	case stage == slmStageReported &&
		text == "I have added a transcript of the runes into your pack.":
		event.Before = func() { s.giveTranscription(p) }
	case stage == slmStageReported && text == "Fantastic - I'll get right on it.":
		event.After = func() { s.advanceOn(p, slmStageReported, slmStageDoorScanned) }
	case text == "Righty ho Savant. I look forward to your results.":
		event.After = func() { s.setFlag(p, slmFlagSavantScan) }
	case npcID == slmJorralNPC && stage == slmStageDoorScanned &&
		text == "Hmm. Interesting, very interesting.":
		event.Before = func() { p81Delete(p, slmTranscriptionItem, 1) }
	case npcID == slmJorralNPC && stage == slmStageDoorScanned &&
		text == "Uh, right. Goodbye.":
		event.After = func() {
			s.advanceOn(p, slmStageDoorScanned, slmStageTranslated)
			s.armSavantAfterJorral(p)
		}
	case npcID == slmEzekialNPC && s.pageSearch(p) && text == "Sure, here you go.":
		event.After = func() {
			if !p81Has(p, slmPage2Item, 1) && p81FreeSlots(p) >= 1 {
				p81Give(p, slmPage2Item, 1)
			}
		}
	case stage == slmStagePages &&
		text == "No problem Savant. I'll snap to it right away.":
		event.After = func() { s.advanceOn(p, slmStagePages, slmStagePaste) }
	case npcID == slmBaileyNPC && text == "Right, I'll get cooking.":
		event.Before = func() { s.cookGlue(p) }
		event.After = func() {
			if event.NPC != nil {
				event.NPC.PerformAnimation(slmAnimCook, 0)
			}
		}
	case npcID == slmBaileyNPC && text == "Right, there you go.":
		event.HoldTicks = 2
	}
}

// armSavantAfterJorral: Savant calls five ticks after
// Jorral, waiting out any open chat or scene.
func (s *slugMenace) armSavantAfterJorral(p *game.Player) {
	if s.savantAfterJorral[p] {
		return
	}
	s.savantAfterJorral[p] = true
	s.later(p, 5, func() { s.savantAfterJorralTick(p) })
}

func (s *slugMenace) savantAfterJorralTick(p *game.Player) {
	if !s.savantAfterJorral[p] {
		return
	}
	if s.stage(p) != slmStageTranslated {
		delete(s.savantAfterJorral, p)
		return
	}
	chatOpen := p.GetDialogueManager() != nil && p.GetDialogueManager().IsActive()
	if chatOpen || s.sceneBusy(p) {
		s.later(p, 1, func() { s.savantAfterJorralTick(p) })
		return
	}
	delete(s.savantAfterJorral, p)
	s.quest.SetStage(p, slmStageSavantInfo)
	s.setFlag(p, slmFlagSavantInfo)
	s.rt.startTranscript(p, slmSavantNPC, slmPage, "the-pages-after-talking-to-jorral", nil)
}

// ---- the CommOrb ----

func (s *slugMenace) savant(p *game.Player, variant string) bool {
	return s.rt.startTranscript(p, slmSavantNPC, slmPage, variant, nil)
}

func (s *slugMenace) scanEffect(p *game.Player, mayor bool) {
	p.PerformAnimation(slmAnimScan, 0)
	if mayor {
		p.PerformGraphic(slmGFXScanMayor, 92, 0)
	} else {
		p.PerformGraphic(slmGFXScan, 92, 0)
	}
	slmSound(p, slmSoundScan, 0)
}

func (s *slugMenace) nearHobb(p *game.Player) bool {
	at := p.Location()
	if s.rt.npcsFunc != nil {
		for _, npc := range s.rt.npcsFunc() {
			if npc == nil || !slmHobbNPCs[npc.ContentID()] {
				continue
			}
			loc := npc.Location()
			if loc.Z == at.Z && absInt(loc.X-at.X) <= 8 && absInt(loc.Y-at.Y) <= 8 {
				return true
			}
		}
		return false
	}
	return at.Z == 0 && at.X >= 2700 && at.X <= 2720 && at.Y >= 3284 && at.Y <= 3300
}

func (s *slugMenace) scanOrb(p *game.Player) {
	stage := s.stage(p)
	if stage < slmStageStarted || stage >= slmStageComplete {
		return
	}
	if combat := p.GetCombat(); combat != nil && combat.Target() != nil {
		s.savant(p, "the-shrine-scanning-the-commorb-while-in-combat")
		return
	}
	if stage == slmStageBriefed && p81Attr(p, slmScanMayorAttr) == 1 && s.nearHobb(p) {
		s.scanEffect(p, true)
		s.later(p, 2, func() {
			p.SetAttribute(slmScanMayorAttr, 2)
			slmSendVarbit(p, slmVarbitScanMayor, 2)
			s.savant(p, "witchaven-scanning-mayor-hobb")
		})
		return
	}
	s.scanEffect(p, false)
	at := p.Location()
	nearDoors := at.Z == 0 && absInt(at.X-2350) <= 6 && absInt(at.Y-5095) <= 5
	switch {
	case stage == slmStageReported && nearDoors:
		s.setFlag(p, slmFlagDoorScan)
		s.later(p, 2, func() { s.savant(p, "the-shrine-scanning-commorb-near-the-door") })
	case stage == slmStageReported:
		s.later(p, 2, func() { s.savant(p, "the-shrine-scanning-the-commorb-in-the-wrong-place") })
	default:
		s.later(p, 2, func() { p.SendMessage("You have nothing to scan for...") })
	}
}

func (s *slugMenace) contactOrb(p *game.Player) {
	stage := s.stage(p)
	switch {
	case stage >= slmStagePrinceDead:
		return
	case stage == slmStageStarted:
		s.savant(p, "starting-off-contact-with-commorb-v2")
	case stage == slmStageBriefed:
		if !s.savant(p, "witchaven-contacting-savant-after-talking-to-col-o-niall") {
			s.savant(p, "the-shrine-contacting-commorb-before-scanning-the-shrine")
		}
	case stage == slmStageDoorScanned || stage == slmStageTranslated:
		s.savant(p, "the-shrine-contacting-the-commorb-after-scanning-the-doors")
	case stage == slmStageSavantInfo:
		s.savant(p, "the-pages-contacting-the-commorb-after-learning-about-mother-mallum")
	default:
		s.savant(p, "the-shrine-contacting-commorb-before-scanning-the-shrine")
	}
}

func (s *slugMenace) playbackOrb(p *game.Player) {
	stage := s.stage(p)
	if (stage == slmStageDoorScanned || stage == slmStageTranslated) &&
		!p81Has(p, slmTranscriptionItem, 1) {
		s.savant(p, "the-shrine-contacting-commorb-after-losing-door-transcription")
		return
	}
	s.savant(p, "starting-off-playback-with-commorb-v2")
}

func (s *slugMenace) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if event.ItemID == slmCommOrbV2Item {
		option := strings.ToLower(event.Option)
		switch {
		case strings.Contains(option, "scan"):
			event.Handled = true
			s.scanOrb(p)
		case strings.Contains(option, "contact"):
			event.Handled = true
			s.contactOrb(p)
		case strings.Contains(option, "playback"):
			event.Handled = true
			s.playbackOrb(p)
		}
		return
	}
	// Shaping a rune from a page's Shape-<rune> option.
	if !s.hasFlag(p, slmFlagFixedPage) || s.stage(p) >= slmStageComplete {
		return
	}
	option := strings.ToLower(strings.TrimSpace(event.Option))
	for _, rune := range slmRunes {
		if option == rune.shapeOpt {
			event.Handled = true
			s.shapeRune(p, rune)
			return
		}
	}
}

// ---- shaping and empowering runes ----

// runeChance: 43% at level 1 to 99% at 99.
func (s *slugMenace) runeChance(p *game.Player) float64 {
	level := p.Skills().CurrentLevel(game.SkillRunecrafting)
	if level < 1 {
		level = 1
	}
	if level > 99 {
		level = 99
	}
	chance := 0.43 + float64(level-1)*0.56/98
	if chance > 0.99 {
		chance = 0.99
	}
	return chance
}

func slmConsumeEssence(p *game.Player) bool {
	for _, id := range []int{slmPureEssenceItem, slmRuneEssenceItem} {
		if p81Has(p, id, 1) {
			p81Delete(p, id, 1)
			return true
		}
	}
	return false
}

func (s *slugMenace) shapeRune(p *game.Player, rune slmRune) {
	if !slmHasChisel(p) || slmEssenceAmount(p) == 0 {
		s.pendingShape[p] = slmPendingShape{rune: rune, success: false}
		s.savant(p, "crafting-the-runes-shaping-a-rune")
		return
	}
	if p81Has(p, rune.blank, 1) || p81Has(p, rune.finished, 1) {
		return
	}
	if s.random() >= s.runeChance(p) {
		s.pendingShape[p] = slmPendingShape{rune: rune, success: false}
		s.savant(p, "crafting-the-runes-shaping-a-rune")
		return
	}
	// Success swaps the essence for the blank in its slot.
	slot := -1
	for _, id := range []int{slmPureEssenceItem, slmRuneEssenceItem} {
		if found := p.Inventory().GetSlotForItemID(id); found >= 0 {
			slot = found
			break
		}
	}
	if slot >= 0 {
		p.Inventory().SetItem(slot, game.NewItem(rune.blank, 1))
		p.Inventory().RefreshItems()
	} else if slmConsumeEssence(p) {
		p81Give(p, rune.blank, 1)
	}
	if text := s.stepText("crafting-the-runes-shaping-a-rune", "UADauT"); text != "" {
		p.SendMessage(text)
	}
	p.Skills().AddExperiences(game.SkillCrafting, 2)
}

// finishShape consumes the essence the shaping talk was
// about (the direct-success path already swapped it).
func (s *slugMenace) finishShape(p *game.Player, success bool) {
	pending, ok := s.pendingShape[p]
	if !ok {
		return
	}
	delete(s.pendingShape, p)
	if !slmHasChisel(p) || slmEssenceAmount(p) == 0 {
		return
	}
	slmConsumeEssence(p)
	if success && p81FreeSlots(p) >= 1 {
		p81Give(p, pending.rune.blank, 1)
	}
}

func (s *slugMenace) stepText(variant, stepID string) string {
	record := s.rt.transcriptRecord(slmPage)
	if record == nil {
		return ""
	}
	var find func(steps []definition.DialogueStep) string
	find = func(steps []definition.DialogueStep) string {
		for _, step := range steps {
			if step.ID == stepID && step.Text != "" {
				return step.Text
			}
			if text := find(step.Steps); text != "" {
				return text
			}
		}
		return ""
	}
	return find(record.Variants[variant])
}

func (s *slugMenace) firstText(variant string) string {
	record := s.rt.transcriptRecord(slmPage)
	if record == nil {
		return ""
	}
	var find func(steps []definition.DialogueStep) string
	find = func(steps []definition.DialogueStep) string {
		for _, step := range steps {
			if step.Text != "" {
				return step.Text
			}
			if text := find(step.Steps); text != "" {
				return text
			}
		}
		return ""
	}
	return find(record.Variants[variant])
}

func (s *slugMenace) empowerRune(p *game.Player, rune slmRune) {
	slot := p.Inventory().GetSlotForItemID(rune.blank)
	p81Delete(p, rune.blank, 1)
	if s.random() >= s.runeChance(p) {
		s.savant(p, "crafting-the-runes-failing-to-enchant-a-rune")
		return
	}
	p.PerformAnimation(slmAnimEnchant, 0)
	p.PerformGraphic(slmGFXEnchant, 92, 0)
	slmSound(p, slmSoundEnchant, 0)
	p.Skills().AddExperiences(game.SkillRunecrafting, 2)
	s.later(p, 1, func() {
		if slot >= 0 && p.Inventory().IsSlotFree(slot) {
			p.Inventory().SetItem(slot, game.NewItem(rune.finished, 1))
			p.Inventory().RefreshItems()
		} else {
			p81Give(p, rune.finished, 1)
		}
		s.savant(p, rune.variant)
	})
}

// runeOnDoor places a finished rune in the imposing door.
func (s *slugMenace) runeOnDoor(p *game.Player, rune slmRune) {
	if s.stage(p) != slmStageGlue || !s.hasFlag(p, slmFlagFixedPage) {
		return
	}
	if !slmHasOrb(p) {
		s.savant(p, "the-imposing-door-opening-the-door-without-the-commorb")
		return
	}
	if s.usedRunes(p)&rune.bit != 0 || s.hasFlag(p, slmFlagQueenDoor) {
		return
	}
	p81Delete(p, rune.finished, 1)
	used := s.usedRunes(p) | rune.bit
	p.SetAttribute(slmUsedRunesAttr, used)
	s.sendUsedRunes(p)
	p.PerformAnimation(slmAnimDoorRune, 0)
	slmSound(p, slmSoundDoorRune, 0)
	if used&31 == 31 {
		// The flag lands now; its varbit follows with the
		// scene (upstream sends it three ticks in).
		p.SetAttribute(slmFlagsAttr, p81Attr(p, slmFlagsAttr)|slmFlagQueenDoor.bit)
		s.sceneOpenDoor(p)
	}
}

func (s *slugMenace) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	stage := s.stage(p)
	if stage < slmStageStarted || stage >= slmStageComplete {
		return
	}
	for _, rune := range slmRunes {
		if event.ItemID == rune.blank && event.ObjectID == rune.altar {
			event.Handled = true
			s.empowerRune(p, rune)
			return
		}
		if event.ItemID == rune.finished && slmDoorObjs[event.ObjectID] {
			event.Handled = true
			s.runeOnDoor(p, rune)
			return
		}
	}
}

func (s *slugMenace) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	fragment := false
	for _, id := range slmFragmentItems {
		if pair[id] {
			fragment = true
		}
	}
	if !fragment {
		return
	}
	switch {
	case pair[slmSwampPasteItem] && s.stage(p) == slmStagePages:
		event.Handled = true
		s.savant(p, "the-pages-using-swamp-paste-on-the-pages")
	case pair[slmGlueItem] && s.stage(p) == slmStageGlue && !s.hasFlag(p, slmFlagFixedPage):
		event.Handled = true
		s.openPuzzle(p)
	}
}

// ---- the page puzzle (Puzzle.SlugMenace.js) ----
//
// Interface 460 shows the three fragments; 462's controls
// select, show/hide, turn, flip and move them five pixels
// at a time. Solved when all three are unflipped at
// rotation 1 with piece 2 just above piece 1 and piece 3
// just below. The saved state is a flat int list here.

const (
	slmPuzzleDisplay   = 460
	slmPuzzleControls  = 462
	slmPuzzleScript    = 917
	slmPuzzleMove      = 5
	slmSoundPuzzleTurn = 1413
	slmSoundPuzzleMove = 1412
	slmJinglePuzzle    = 87
)

type slmPiece struct{ x, y, rotate, flip int }

type slmPuzzleState struct {
	pieces   [3]slmPiece
	selected [3]bool
	shown    [3]bool
	solved   bool
}

var slmPuzzleStart = [3]slmPiece{
	{20, 36, 3, 1},
	{-130, -108, 1, 2},
	{-5, 39, 4, 2},
}

// Per-piece varps: x, y, flip, rotate.
var slmPieceVarps = [3][4]int{
	{876, 877, 878, 879},
	{880, 881, 882, 883},
	{884, 885, 886, 887},
}

var slmPieceSelectedVarbits = [3]int{12155, 12157, 12159}
var slmPieceShownVarbits = [3]int{12156, 12158, 12160}

func (s *slugMenace) puzzleState(p *game.Player) *slmPuzzleState {
	state := &slmPuzzleState{pieces: slmPuzzleStart}
	if saved, ok := p.GetAttribute(slmPuzzleAttr).([]any); ok && len(saved) == 12 {
		for i := 0; i < 3; i++ {
			state.pieces[i] = slmPiece{
				x: slmSavedInt(saved[i*4]), y: slmSavedInt(saved[i*4+1]),
				rotate: slmSavedInt(saved[i*4+2]), flip: slmSavedInt(saved[i*4+3]),
			}
		}
	}
	return state
}

func slmSavedInt(value any) int {
	switch number := value.(type) {
	case int:
		return number
	case int64:
		return int(number)
	case float64:
		return int(number)
	}
	return 0
}

func (s *slugMenace) savePuzzle(p *game.Player, state *slmPuzzleState) {
	saved := make([]any, 0, 12)
	for _, piece := range state.pieces {
		saved = append(saved, piece.x, piece.y, piece.rotate, piece.flip)
	}
	p.SetAttribute(slmPuzzleAttr, saved)
}

func (s *slugMenace) sendPieceVarps(p *game.Player, state *slmPuzzleState) {
	for i, piece := range state.pieces {
		slmSendVarp(p, slmPieceVarps[i][0], piece.x)
		slmSendVarp(p, slmPieceVarps[i][1], piece.y)
		slmSendVarp(p, slmPieceVarps[i][2], piece.flip)
		slmSendVarp(p, slmPieceVarps[i][3], piece.rotate)
	}
}

func (s *slugMenace) openPuzzle(p *game.Player) {
	state := s.puzzleState(p)
	state.selected = [3]bool{true, false, false}
	state.shown = [3]bool{true, true, true}
	s.puzzleOpen[p] = state
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for i := 0; i < 3; i++ {
		sender.SendVarbit(slmPieceSelectedVarbits[i], boolInt(state.selected[i]))
		sender.SendVarbit(slmPieceShownVarbits[i], 1)
	}
	s.sendPieceVarps(p, state)
	sender.SendClientScript(slmPuzzleScript, game.ClientScriptInt(5726529), game.ClientScriptInt(50))
	sender.SendInterface(slmPuzzleDisplay)
	sender.SendSubInterface((161<<16)|74, slmPuzzleControls, 3)
	for child := 13; child <= 15; child++ {
		sender.SendInterfaceFlagsRange((slmPuzzleControls<<16)|child, 0, 4, 1<<1)
	}
}

func slmPuzzleSolved(state *slmPuzzleState) bool {
	for _, piece := range state.pieces {
		if piece.rotate != 1 || piece.flip != 1 {
			return false
		}
	}
	first := state.pieces[0]
	return absInt(state.pieces[1].x-first.x) <= 5 &&
		absInt(state.pieces[1].y-(first.y-1)) <= 5 &&
		absInt(state.pieces[2].x-first.x) <= 5 &&
		absInt(state.pieces[2].y-(first.y+2)) <= 5
}

// pageMended swaps the fragments and glue for page 3.
func (s *slugMenace) pageMended(p *game.Player) bool {
	if s.stage(p) != slmStageGlue || s.hasFlag(p, slmFlagFixedPage) {
		return false
	}
	for _, id := range slmFragmentItems {
		if !p81Has(p, id, 1) {
			return false
		}
	}
	if !p81Has(p, slmGlueItem, 1) {
		return false
	}
	for _, id := range slmFragmentItems {
		p81Delete(p, id, 1)
	}
	if slot := p.Inventory().GetSlotForItemID(slmGlueItem); slot >= 0 {
		p.Inventory().SetItem(slot, game.NewItem(slmPage3Item, 1))
		p.Inventory().RefreshItems()
	} else {
		p81Delete(p, slmGlueItem, 1)
		p81Give(p, slmPage3Item, 1)
	}
	s.setFlag(p, slmFlagFixedPage)
	return true
}

func (s *slugMenace) puzzleButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	state := s.puzzleOpen[p]
	if state == nil {
		return false
	}
	if event.ButtonID>>16 != slmPuzzleControls {
		return false
	}
	if state.solved {
		return true
	}
	child := event.ButtonID & 0xffff
	sender := p81SenderOf(p)
	switch {
	case child >= 13 && child <= 15:
		index := child - 13
		if !event.HasSlot {
			return true
		}
		switch event.Slot {
		case 2:
			state.selected[index] = !state.selected[index]
			if sender != nil {
				sender.SendVarbit(slmPieceSelectedVarbits[index], boolInt(state.selected[index]))
			}
		case 0:
			state.shown[index] = !state.shown[index]
			if sender != nil {
				sender.SendVarbit(slmPieceShownVarbits[index], boolInt(state.shown[index]))
			}
		}
		return true
	case child >= 3 && child <= 8:
		moved := false
		for i := range state.pieces {
			if !state.selected[i] {
				continue
			}
			moved = true
			switch child {
			case 3: // rotate
				state.pieces[i].rotate = state.pieces[i].rotate%4 + 1
			case 4:
				state.pieces[i].y -= slmPuzzleMove
			case 5:
				state.pieces[i].x += slmPuzzleMove
			case 6:
				state.pieces[i].x -= slmPuzzleMove
			case 7:
				state.pieces[i].y += slmPuzzleMove
			case 8: // flip
				if state.pieces[i].flip == 1 {
					state.pieces[i].flip = 2
				} else {
					state.pieces[i].flip = 1
				}
			}
		}
		if !moved {
			return true
		}
		if child == 3 || child == 8 {
			slmSound(p, slmSoundPuzzleTurn, 0)
		} else {
			slmSound(p, slmSoundPuzzleMove, 0)
		}
		s.savePuzzle(p, state)
		s.sendPieceVarps(p, state)
		if slmPuzzleSolved(state) && s.pageMended(p) {
			state.solved = true
			slmSendVarp(p, slmVarpFixed, 1)
			s.sendSong(p, slmSongSilence)
			if extra := slmSenderOf(p); extra != nil {
				extra.SendJingle(slmJinglePuzzle, 0)
				for child := 13; child <= 18; child++ {
					extra.SendInterfaceDisplayState((slmPuzzleDisplay<<16)|child, true)
				}
				extra.SendInterfaceDisplayState((slmPuzzleDisplay<<16)|19, false)
				extra.SendInterfaceDisplayState((slmPuzzleDisplay<<16)|12, false)
			}
		}
		return true
	}
	return false
}

func slmPuzzleButtons() []int {
	buttons := []int{}
	for _, child := range []int{3, 4, 5, 6, 7, 8, 13, 14, 15} {
		buttons = append(buttons, (slmPuzzleControls<<16)|child)
	}
	return buttons
}

func (s *slugMenace) handleInterfaceClosed(payload any) {
	event, ok := payload.(*game.InterfaceClosedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.InterfaceID == slmPuzzleDisplay || event.InterfaceID == slmPuzzleControls {
		delete(s.puzzleOpen, event.Player)
	}
}

// slmSender is the sender surface beyond p81Sender.
type slmSender interface {
	SendInterfaceDisplayState(uid int, hide bool)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	GetVarbit(id int) int
	SendJingle(id, delay int)
	SendAreaSound(id, x, y, level, loops, delay, radius, attenuation int)
}

func slmSenderOf(p *game.Player) slmSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(slmSender)
	return sender
}

func (s *slugMenace) sendSong(p *game.Player, trackID int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendPacket(protocol.EncodePlaySong(trackID, protocol.SongFadeDefaults))
	}
	s.rt.emitEvent("audio:play-song", map[string]any{"player": p, "trackId": trackID})
}

func (s *slugMenace) cameraShake(p *game.Player) {
	sender := slmSenderOf(p)
	if sender == nil {
		return
	}
	if sender.GetVarbit(slmAtmosphericVarbit) != 1 {
		sender.SendCameraShake(0, 6, 0, 0)
	}
}

// ---- objects, zones, the dead slug ----

func (s *slugMenace) squeeze(p *game.Player, destination game.Location, ticks int) {
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	p.PerformAnimation(slmAnimSqueeze, 0)
	slmSound(p, slmSoundSqueeze, 0)
	if ticks < 1 {
		ticks = 1
	}
	s.later(p, ticks, func() {
		p.PerformAnimation(-1, 0)
		p81Move(p, destination)
	})
}

var (
	slmCaveEntry   = game.Location{X: 2324, Y: 5104, Z: 0}
	slmPassageExit = game.Location{X: 2700, Y: 9689, Z: 0}
	slmSlugTile    = game.Location{X: 2352, Y: 5096, Z: 0}
)

func (s *slugMenace) pushShrineWall(p *game.Player) {
	stage := s.stage(p)
	switch {
	case stage >= slmStageComplete:
		s.squeeze(p, slmCaveEntry, 1)
	case stage < slmStageReported:
		s.savant(p, "the-shrine-attempting-to-push-the-wall-before-talking-about-the-shrine")
	case !slmHasOrb(p):
		s.setFlag(p, slmFlagWallOpen)
		s.savant(p, "the-shrine-pushing-the-wall")
	case s.hasFlag(p, slmFlagWallOpen):
		s.squeeze(p, slmCaveEntry, 1)
	default:
		p.PerformAnimation(slmAnimPush, 30)
		s.later(p, 2, func() {
			s.setFlag(p, slmFlagWallOpen)
			text := s.stepText("the-shrine-pushing-the-wall", "zdFV9t")
			if text == "" {
				text = "The wall creaks open to reveal a hidden entrance!"
			}
			chain := game.NewDialogueChainBuilder().
				Add(game.NewStatementDialogue(0, text)).
				Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
					s.squeeze(p, slmCaveEntry, 1)
				})))
			if manager := p.GetDialogueManager(); manager != nil {
				manager.StartDialogues(chain)
			}
		})
	}
}

func (s *slugMenace) enterShrineWall(p *game.Player) {
	stage := s.stage(p)
	switch {
	case !s.hasFlag(p, slmFlagWallOpen) && stage < slmStageComplete:
		s.pushShrineWall(p)
	case !slmHasOrb(p) && stage < slmStageComplete:
		s.savant(p, "the-shrine-attempting-to-enter-the-open-wall-without-the-commorb")
	default:
		s.squeeze(p, slmCaveEntry, 1)
	}
}

func (s *slugMenace) touchImposingDoor(p *game.Player) {
	if s.stage(p) == slmStageGlue &&
		(s.hasFlag(p, slmFlagQueenDoor) || s.usedRunes(p)&31 == 31) {
		s.sceneReenterFight(p)
		return
	}
	if text := s.firstText("the-shrine-attempting-to-open-the-door"); text != "" {
		p.SendMessage(text)
	}
	slmSound(p, slmSoundDoorTouch, 0)
	s.later(p, 1, func() {
		if combat := p.GetCombat(); combat != nil {
			combat.HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(5, game.HitMaskRed)})
		}
	})
}

func (s *slugMenace) searchDesk(p *game.Player) {
	wanted := s.pageSearch(p) && !p81Has(p, slmPage1Item, 1)
	if !wanted {
		p.PerformAnimation(slmAnimCook, 0)
		if s.stage(p) >= slmStagePages {
			p.SendMessage("The desk is empty.")
		} else {
			p.SendMessage("The desk appears to be locked.")
			slmSound(p, slmSoundDeskLocked, 0)
		}
		return
	}
	if text := s.firstText("the-pages-opening-hobb-s-desk"); text != "" {
		p.SendMessage(text)
	}
	p.PerformAnimation(slmAnimPush, 0)
	slmSound(p, slmSoundDesk, 0)
	s.later(p, 3, func() {
		if !p81Has(p, slmPage1Item, 1) && p81FreeSlots(p) >= 1 {
			p81Give(p, slmPage1Item, 1)
		}
	})
}

func (s *slugMenace) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	option := p81OptionOf(event)
	switch {
	case slmHiddenObjs[event.ObjectID]:
		event.Handled = true
		if option == "enter" {
			s.enterShrineWall(p)
		} else {
			s.pushShrineWall(p)
		}
	case event.ObjectID == slmPassageObj:
		event.Handled = true
		s.squeeze(p, slmPassageExit, 2)
	case slmDoorObjs[event.ObjectID]:
		event.Handled = true
		s.touchImposingDoor(p)
	case event.ObjectID == slmDeskObj && event.Location.X == 2708 && event.Location.Y == 3294:
		event.Handled = true
		s.searchDesk(p)
	}
}

func (s *slugMenace) handleClimbClaim(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Player == nil || event.Handled || event.Object == nil {
		return
	}
	location := event.Object.Location()
	var destination game.Location
	var name string
	switch {
	case event.ObjectID == slmRuinEntranceObj && location.X == 2696 && location.Y == 3283:
		destination = game.Location{X: 2696, Y: 9684, Z: 0}
		name = "ladders:climbDown"
	case event.ObjectID == slmDungeonExitObj && location.X == 2696 && location.Y == 9682:
		destination = game.Location{X: 2697, Y: 3283, Z: 0}
		name = "ladders:climbUp"
	default:
		return
	}
	event.Handled = true
	s.api.EmitCustomEvent(name, &ladders.ClimbEvent{
		Player: event.Player, Object: event.Object, Destination: &destination,
	})
}

func (s *slugMenace) doorZoneEnter(event *plugins.ZoneEvent) {
	p := event.Player
	if p == nil || s.stage(p) != slmStageReported || s.prompted[p] {
		return
	}
	s.prompted[p] = true
	if !slmHasOrb(p) {
		s.savant(p, "the-shrine-approaching-door-without-commorb")
	} else {
		s.savant(p, "the-shrine-scanning-the-commorb-near-the-door")
	}
}

func (s *slugMenace) churchZoneEnter(event *plugins.ZoneEvent) {
	p := event.Player
	if p == nil || s.stage(p) != slmStageWarned || s.sceneBusy(p) {
		return
	}
	s.sceneChurch(p)
}

// syncDeadSlug keeps the player's dead sea slug on the
// shrine floor while it is still to be found.
func (s *slugMenace) syncDeadSlug(p *game.Player) {
	stage := s.stage(p)
	if stage < slmStageReported || stage > slmStageGlue || stage >= slmStageComplete {
		return
	}
	if stage == slmStageGlue && s.hasFlag(p, slmFlagFixedPage) {
		return
	}
	if p81Has(p, slmDeadSlugItem, 1) || p81Has(p, slmGlueItem, 1) {
		return
	}
	manager := s.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem(p.Username, slmDeadSlugItem, slmSlugTile) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username,
		slmSlugTile, slmDeadSlugItem, 1, nil, false, -1, false, nil))
}

func (s *slugMenace) handleGroundPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItemID != slmDeadSlugItem {
		return
	}
	p := event.Player
	s.later(p, 1, func() {
		if !p81Has(p, slmDeadSlugItem, 1) || s.hasFlag(p, slmFlagHaveSlug) {
			return
		}
		s.setFlag(p, slmFlagHaveSlug)
		var call func()
		call = func() {
			if p.GetDialogueManager() != nil && p.GetDialogueManager().IsActive() {
				s.later(p, 1, call)
				return
			}
			if !s.hasFlag(p, slmFlagSavantScan) && slmHasOrb(p) {
				s.savant(p, "the-shrine-picking-up-the-dead-sea-slug")
			}
		}
		call()
	})
}

// ---- the prince ----

func (s *slugMenace) handleCombatHitDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	targetID := npc.ContentID()
	if targetID != slmPrinceFightNPC && targetID != slmPrinceNPC {
		return
	}
	if event.CombatType == plugins.CombatTypeMelee || !event.Accurate {
		return
	}
	if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
		damage.SetDamage(0)
	}
}

func (s *slugMenace) handleCombatHitResolved(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsNPC()
	if attacker == nil || attacker.ContentID() != slmPrinceFightNPC {
		return
	}
	player := event.Target.AsPlayer()
	if player == nil {
		return
	}
	damage := 0
	if hit, ok := event.Hit.(*game.PendingHit); ok && hit != nil {
		damage = hit.TotalDamage()
	}
	if damage <= 0 {
		return
	}
	skills := player.Skills()
	current := skills.CurrentLevel(game.SkillPrayer) - damage
	if current < 0 {
		current = 0
	}
	skills.SetCurrentLevel(game.SkillPrayer, current, true)
}

func (s *slugMenace) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	state := s.plays[event.Killer]
	if state == nil || state.prince == nil || event.NPC != state.prince {
		return
	}
	s.scenePrinceDied(event.Killer)
}

// ---- scenes (Scenes.SlugMenace.js) ----

const slmSceneStepID = "slug-menace:scene-step"

var (
	slmChurchBounds = []SceneBounds{{MinX: 2688, MaxX: 2751, MinY: 3264, MaxY: 3327, Z: 0}}
	slmDoorBounds   = []SceneBounds{{MinX: 2304, MaxX: 2367, MinY: 5056, MaxY: 5119, Z: 0}}
	slmDoorExit     = game.Location{X: 2350, Y: 5098, Z: 0}
	slmFaladorTile  = game.Location{X: 2997, Y: 3377, Z: 0}
)

func (s *slugMenace) sceneBusy(p *game.Player) bool {
	return s.plays[p] != nil || s.scenes.Get(p) != nil
}

func (s *slugMenace) sceneEnded(p *game.Player, scene *Scene, logout bool) {
	state := s.plays[p]
	if state == nil {
		return
	}
	if logout {
		delete(s.plays, p)
		return
	}
	if !state.falador && !state.dying {
		delete(s.plays, p)
	}
}

// sceneSteps is a variant's steps with its action steps
// dropped (the scene plays the talk itself).
func (s *slugMenace) sceneSteps(variant string) []definition.DialogueStep {
	record := s.rt.transcriptRecord(slmPage)
	if record == nil {
		return nil
	}
	var steps []definition.DialogueStep
	for _, step := range record.Variants[variant] {
		if step.Type == "action" {
			continue
		}
		steps = append(steps, step)
	}
	return steps
}

func (s *slugMenace) playSteps(p *game.Player, npcID int, variant string,
	steps []definition.DialogueStep, next func()) bool {
	state := s.plays[p]
	if state == nil {
		state = &slmSceneState{deathPart: -1}
		s.plays[p] = state
	}
	state.next = next
	list := append([]definition.DialogueStep{}, steps...)
	list = append(list, definition.DialogueStep{Type: "action", ID: slmSceneStepID})
	return s.rt.startTranscriptSelect(p, npcID, slmPage, variant, nil,
		func([]definition.DialogueStep) []definition.DialogueStep { return list })
}

func slmStepText(step definition.DialogueStep) string {
	if step.Text != "" {
		return step.Text
	}
	if step.HasNPC {
		return step.NPCText
	}
	if step.HasPlayer {
		return step.PlayerText
	}
	return ""
}

// sceneLine sets scene speakers and runs the door/death
// line hooks.
func (s *slugMenace) sceneLine(event *game.NpcDialogueLineEvent) {
	p := event.Player
	state := s.plays[p]
	if state == nil {
		return
	}
	// Speaker by the step's named speaker.
	speaker := event.Step.Speaker
	switch {
	case strings.Contains(speaker, "Hobb") && state.hobb != nil:
		id := slmHobbDoorNPC
		event.SpeakerID = &id
		event.NPC = state.hobb
	case strings.Contains(speaker, "Mallum"):
		id := slmQueenNPC
		event.SpeakerID = &id
		if state.queen != nil {
			event.NPC = state.queen
		}
	case strings.Contains(speaker, "Savant"):
		id := slmSavantNPC
		event.SpeakerID = &id
	}
	text := event.Text
	if state.doorPart == 1 && strings.HasPrefix(text, "You'd really like to know?") {
		event.Before = func() {
			scene := s.scenes.Get(p)
			face := SourceTile{X: 2351, Y: 5097, Z: 0}
			state.prince = s.scenes.Actor(scene, slmPrinceNPC,
				SourceTile{X: 2350, Y: 5088, Z: 0}, &face)
			s.sendSong(p, slmSongSilence)
			if sender := slmSenderOf(p); sender != nil {
				sender.SendJingle(229, 0)
			}
		}
	}
	if state.deathPart == 0 && state.hobb != nil &&
		strings.HasPrefix(text, "No! Do you realise") {
		event.Before = func() {
			scene := s.scenes.Get(p)
			s.scenes.Later(scene, 1, func() {
				state.queen = s.scenes.Actor(scene, slmQueenNPC,
					SourceTile{X: 2358, Y: 5080, Z: 0}, nil)
				s.scenes.Later(scene, 1, func() {
					if state.queen != nil {
						s.scenes.Walk(state.queen, SourceTile{X: 2349, Y: 5084, Z: 0})
					}
				})
			})
		}
	}
	if state.deathPart >= 0 && strings.HasPrefix(text, "Calm yourself") {
		event.Before = func() {
			s.sendSong(p, slmSongSilence)
			if sender := slmSenderOf(p); sender != nil {
				sender.SendJingle(230, 0)
			}
			if state.queen != nil {
				s.scenes.Walk(state.queen, SourceTile{X: 2349, Y: 5089, Z: 0})
			}
		}
	}
}

func (s *slugMenace) sceneCamera(p *game.Player, move, look CameraTile, rate int) {
	s.scenes.Camera(p, move, look, CameraRates{Rate: rate, Rate2: rate})
}

func (s *slugMenace) sceneGraphicAt(p *game.Player, id, height, delay int, tile SourceTile) {
	if sender := p81SenderOf(p); sender != nil {
		at := s.scenes.TileFor(s.scenes.Get(p), tile)
		sender.SendGraphic(id, height, delay, at.X, at.Y, at.Z)
	}
}

// openDoors places the open imposing doors in the scene.
func (s *slugMenace) openDoors(p *game.Player) {
	scene := s.scenes.Get(p)
	if scene == nil {
		return
	}
	// The template's closed door goes where the object
	// manager allows it.
	if manager := s.api.GetObjectManager(); manager != nil {
		for _, object := range scene.TemplateObjects(SourceTile{X: 2348, Y: 5093, Z: 0}) {
			if object != nil && slmDoorObjs[object.ID()] {
				manager.Deregister(object, true)
			}
		}
	}
	s.scenes.Loc(scene, SceneLoc{ID: 18414, Tile: SourceTile{X: 2348, Y: 5093, Z: 0}, Type: 10, Face: 0}, nil)
	s.scenes.Loc(scene, SceneLoc{ID: 18415, Tile: SourceTile{X: 2353, Y: 5093, Z: 0}, Type: 10, Face: 0}, nil)
}

func (s *slugMenace) doorSceneRules(p *game.Player) SceneRules {
	return SceneRules{
		CanTeleport:   func() bool { return true },
		NpcAggression: func(*game.Player, *game.NPC) bool { return false },
		CanAttack: func(attacker, target game.AreaActor, method any) *bool {
			allowed := false
			state := s.plays[p]
			if state != nil && state.prince != nil {
				allowed = (attacker.AsPlayer() == p && target.AsNPC() == state.prince) ||
					(attacker.AsNPC() == state.prince && target.AsPlayer() == p)
			}
			return &allowed
		},
	}
}

// sceneChurch: Hobb leaves the church (stage 7 -> 8).
func (s *slugMenace) sceneChurch(p *game.Player) {
	if s.plays[p] != nil {
		return
	}
	state := &slmSceneState{church: true, deathPart: -1}
	s.plays[p] = state
	at := p.Location()
	s.scenes.Fade(p, true)
	s.scenes.Controls(p, true, false)
	s.scenes.Later(p, 3, func() {
		if s.plays[p] != state {
			return
		}
		source := SourceTile{X: at.X, Y: at.Y, Z: at.Z}
		exit := at
		scene := s.scenes.Open(p, "church", slmChurchBounds, SceneRules{},
			OpenOptions{
				Instance: &SceneInstance{SourceChunkX: 336, SourceChunkY: 408, Size: 8},
				At:       &source, Exit: &exit,
			})
		s.scenes.Controls(p, true, true)
		s.scenes.HideTabs(p)
		s.advanceOn(p, slmStageWarned, slmStageHobbSeen)
		s.scenes.Later(scene, 2, func() {
			face := SourceTile{X: 2720, Y: 3282, Z: 0}
			state.hobb = s.scenes.Actor(scene, slmHobbChurchNPC,
				SourceTile{X: 2720, Y: 3283, Z: 0}, &face)
			if state.hobb != nil {
				if line := s.overheadLine("the-pages-during-the-cutscene-where-maledict-is-possessed"); line != "" {
					state.hobb.ForceChat(line)
				}
			}
			s.sendSong(p, slmSongSilence)
			if sender := slmSenderOf(p); sender != nil {
				sender.SendJingle(228, 0)
			}
			s.sceneCamera(p, CameraTile{X: 2711, Y: 3275, Height: 500},
				CameraTile{X: 2719, Y: 3283, Height: 500}, 100)
			s.scenes.Fade(p, false)
			s.scenes.Later(scene, 1, func() {
				s.sceneCamera(p, CameraTile{X: 2711, Y: 3292, Height: 600},
					CameraTile{X: 2719, Y: 3283, Height: 500}, 4)
				if state.hobb != nil {
					s.scenes.Walk(state.hobb, SourceTile{X: 2717, Y: 3283, Z: 0})
					s.scenes.Walk(state.hobb, SourceTile{X: 2713, Y: 3287, Z: 0})
					s.scenes.Walk(state.hobb, SourceTile{X: 2713, Y: 3289, Z: 0})
				}
			})
			s.scenes.Later(scene, 9, func() { s.scenes.Fade(p, true) })
			s.scenes.Later(scene, 12, func() {
				s.scenes.End(p, false)
				p81Move(p, at)
				s.scenes.Controls(p, true, true)
				s.scenes.Later(p, 6, func() {
					s.scenes.Controls(p, false, false)
					s.scenes.RestoreTabs(p)
					s.scenes.Fade(p, false)
					delete(s.plays, p)
				})
			})
		})
	})
}

func (s *slugMenace) overheadLine(variant string) string {
	record := s.rt.transcriptRecord(slmPage)
	if record == nil {
		return ""
	}
	for _, step := range record.Variants[variant] {
		if step.Presentation == "overhead" && slmStepText(step) != "" {
			return slmStepText(step)
		}
	}
	return s.firstText(variant)
}

// sceneOpenDoor: the fifth rune opens the imposing door.
func (s *slugMenace) sceneOpenDoor(p *game.Player) {
	if s.plays[p] != nil {
		return
	}
	state := &slmSceneState{deathPart: -1}
	s.plays[p] = state
	at := p.Location()
	s.scenes.Fade(p, true)
	s.scenes.Controls(p, true, false)
	s.scenes.Later(p, 3, func() {
		if s.plays[p] != state {
			return
		}
		slmSendVarbit(p, slmFlagQueenDoor.varbit, 1)
		source := SourceTile{X: at.X + 1, Y: at.Y, Z: at.Z}
		exit := slmDoorExit
		scene := s.scenes.Open(p, "door", slmDoorBounds, s.doorSceneRules(p),
			OpenOptions{
				Instance: &SceneInstance{SourceChunkX: 288, SourceChunkY: 632, Size: 8},
				At:       &source, Exit: &exit,
			})
		s.scenes.Controls(p, true, true)
		s.scenes.HideTabs(p)
		s.scenes.Later(scene, 1, func() {
			s.sceneCamera(p, CameraTile{X: 2344, Y: 5100, Height: 700},
				CameraTile{X: 2351, Y: 5096, Height: 50}, 100)
		})
		s.scenes.Later(scene, 2, func() { s.scenes.Fade(p, false) })
		s.scenes.Later(scene, 4, func() {
			s.sceneGraphicAt(p, slmGFXDoorOpen, 0, 1, SourceTile{X: 2351, Y: 5093, Z: 0})
		})
		s.scenes.Later(scene, 7, func() {
			if sender := p81SenderOf(p); sender != nil {
				at := s.scenes.TileFor(scene, SourceTile{X: 2348, Y: 5093, Z: 0})
				sender.SendObjectAnimation(18413, at.X, at.Y, at.Z, 10, 2, 4822)
			}
			slmSound(p, slmSoundDoorOpen, 0)
			slmSound(p, slmSoundDoorRumble, 0)
			s.cameraShake(p)
		})
		s.scenes.Later(scene, 11, func() {
			if sender := slmSenderOf(p); sender != nil {
				sender.SendCameraReset()
			}
			s.sceneCamera(p, CameraTile{X: 2344, Y: 5100, Height: 700},
				CameraTile{X: 2351, Y: 5096, Height: 50}, 100)
			s.openDoors(p)
			face := SourceTile{X: 2351, Y: 5092, Z: 0}
			state.hobb = s.scenes.Actor(scene, slmHobbDoorNPC,
				SourceTile{X: 2351, Y: 5091, Z: 0}, &face)
			if state.hobb != nil {
				state.hobb.PerformGraphic(slmGFXTeleport, 92, 0)
			}
			slmSound(p, slmSoundTeleport, 0)
			s.scenes.Later(scene, 3, func() {
				if state.hobb != nil {
					s.scenes.Walk(state.hobb, SourceTile{X: 2351, Y: 5095, Z: 0})
				}
			})
		})
		s.scenes.Later(scene, 17, func() {
			variant := "the-imposing-door-opening-the-door-with-the-runes-and-commorb"
			steps := s.sceneSteps(variant)
			split := len(steps)
			for i, step := range steps {
				if strings.HasPrefix(slmStepText(step), "Behold, the beauteous visage") {
					split = i
					break
				}
			}
			state.doorPart = 1
			s.playSteps(p, slmHobbDoorNPC, variant, steps[:split], func() {
				s.scenePrinceWalksUp(p, state, variant, steps[split:])
			})
		})
	})
}

func (s *slugMenace) scenePrinceWalksUp(p *game.Player, state *slmSceneState,
	variant string, rest []definition.DialogueStep) {
	state.doorPart = 2
	s.scenes.Place(p, SourceTile{X: 2351, Y: 5097, Z: 0})
	if state.hobb != nil {
		s.scenes.Walk(state.hobb, SourceTile{X: 2350, Y: 5094, Z: 0})
	}
	s.sceneCamera(p, CameraTile{X: 2352, Y: 5103, Height: 700},
		CameraTile{X: 2351, Y: 5096, Height: 50}, 5)
	if state.prince != nil {
		s.scenes.Walk(state.prince, SourceTile{X: 2351, Y: 5089, Z: 0})
		s.scenes.Walk(state.prince, SourceTile{X: 2351, Y: 5094, Z: 0})
	}
	scene := s.scenes.Get(p)
	s.scenes.Later(scene, 7, func() {
		s.playSteps(p, slmPrinceNPC, variant, rest, func() {
			s.sceneFight(p, state)
		})
	})
}

// sceneFight hands the player the prince fight.
func (s *slugMenace) sceneFight(p *game.Player, state *slmSceneState) {
	state.doorPart = 3
	scene := s.scenes.Get(p)
	if state.hobb != nil {
		s.scenes.Walk(state.hobb, SourceTile{X: 2351, Y: 5093, Z: 0})
	}
	s.scenes.Later(scene, 1, func() {
		s.scenes.Controls(p, false, false)
		s.scenes.RestoreTabs(p)
		s.scenes.CloseFade(p)
		if sender := slmSenderOf(p); sender != nil {
			sender.SendCameraReset()
		}
		face := SourceTile{X: 2351, Y: 5097, Z: 0}
		if state.prince != nil {
			s.scenes.RemoveActor(scene, state.prince)
		}
		state.prince = s.scenes.Actor(scene, slmPrinceFightNPC,
			SourceTile{X: 2351, Y: 5094, Z: 0}, &face)
		if state.prince != nil {
			if combat := state.prince.GetCombat(); combat != nil {
				combat.Attack(&p.Mobile)
			}
		}
	})
}

// sceneReenterFight: touching the door after the runes.
func (s *slugMenace) sceneReenterFight(p *game.Player) {
	if s.plays[p] != nil {
		return
	}
	state := &slmSceneState{deathPart: -1}
	s.plays[p] = state
	s.scenes.Fade(p, true)
	s.scenes.Controls(p, true, false)
	s.scenes.Later(p, 3, func() {
		if s.plays[p] != state {
			return
		}
		source := SourceTile{X: 2351, Y: 5097, Z: 0}
		exit := slmDoorExit
		scene := s.scenes.Open(p, "door", slmDoorBounds, s.doorSceneRules(p),
			OpenOptions{
				Instance: &SceneInstance{SourceChunkX: 288, SourceChunkY: 632, Size: 8},
				At:       &source, Exit: &exit,
			})
		s.scenes.Controls(p, true, true)
		s.scenes.HideTabs(p)
		s.openDoors(p)
		state.hobb = s.scenes.Actor(scene, slmHobbDoorNPC,
			SourceTile{X: 2350, Y: 5094, Z: 0}, nil)
		face := SourceTile{X: 2351, Y: 5097, Z: 0}
		state.prince = s.scenes.Actor(scene, slmPrinceNPC,
			SourceTile{X: 2351, Y: 5094, Z: 0}, &face)
		s.sceneCamera(p, CameraTile{X: 2352, Y: 5103, Height: 700},
			CameraTile{X: 2351, Y: 5096, Height: 50}, 100)
		s.scenes.Fade(p, false)
		s.scenes.Later(scene, 2, func() {
			variant := "the-imposing-door-reentering-the-fight"
			s.playSteps(p, slmPrinceNPC, variant, s.sceneSteps(variant), func() {
				s.sceneFight(p, state)
			})
		})
	})
}

// scenePrinceDied: the prince bursts, the queen escapes,
// Savant pulls the player to Falador.
func (s *slugMenace) scenePrinceDied(p *game.Player) {
	state := s.plays[p]
	if state == nil || state.dying {
		return
	}
	state.dying = true
	state.doorPart = 0
	s.scenes.Fade(p, true)
	s.scenes.Controls(p, true, false)
	s.scenes.Later(p, 3, func() {
		if s.plays[p] != state {
			return
		}
		if s.scenes.Get(p) != nil {
			s.scenes.End(p, false)
		}
		source := SourceTile{X: 2350, Y: 5098, Z: 0}
		exit := slmDoorExit
		scene := s.scenes.Open(p, "death", slmDoorBounds, s.doorSceneRules(p),
			OpenOptions{
				Instance: &SceneInstance{SourceChunkX: 288, SourceChunkY: 632, Size: 8},
				At:       &source, Exit: &exit,
			})
		s.scenes.Controls(p, true, true)
		s.scenes.HideTabs(p)
		s.scenes.Face(p, SourceTile{X: 2350, Y: 5096, Z: 0})
		s.openDoors(p)
		face := SourceTile{X: 2350, Y: 5098, Z: 0}
		state.prince = s.scenes.Actor(scene, slmPrinceNPC,
			SourceTile{X: 2350, Y: 5096, Z: 0}, &face)
		state.hobb = s.scenes.Actor(scene, slmHobbDoorNPC,
			SourceTile{X: 2351, Y: 5095, Z: 0}, nil)
		s.scenes.Later(scene, 1, func() {
			s.sceneCamera(p, CameraTile{X: 2340, Y: 5100, Height: 550},
				CameraTile{X: 2350, Y: 5097, Height: 500}, 100)
			s.scenes.Fade(p, false)
		})
		s.scenes.Later(scene, 3, func() { p.PerformAnimation(slmAnimPlayerBlow, 0) })
		s.scenes.Later(scene, 6, func() {
			if state.prince != nil {
				state.prince.PerformAnimation(slmAnimPrinceDie, 0)
			}
			s.sceneGraphicAt(p, slmGFXPrinceGoo, 0, 2, SourceTile{X: 2350, Y: 5096, Z: 0})
		})
		s.scenes.Later(scene, 10, func() {
			if state.prince != nil {
				s.scenes.RemoveActor(scene, state.prince)
				state.prince = nil
			}
			s.scenes.Loc(scene, SceneLoc{ID: slmGooObj,
				Tile: SourceTile{X: 2350, Y: 5096, Z: 0}, Type: 10}, nil)
			s.sceneGraphicAt(p, slmGFXGoo, 0, 0, SourceTile{X: 2350, Y: 5096, Z: 0})
			if sender := p81SenderOf(p); sender != nil {
				from := s.scenes.TileFor(scene, SourceTile{X: 2350, Y: 5096, Z: 0})
				to := s.scenes.TileFor(scene, SourceTile{X: 2350, Y: 5098, Z: 0})
				sender.SendProjectile(from, to, 0, 0, slmProjGoo, 0, 0, -1, 0, 0, 0, -1)
			}
			slmSound(p, slmSoundGoo, 0)
		})
		s.scenes.Later(scene, 11, func() {
			s.sceneGraphicAt(p, slmGFXBlob, 0, 23, SourceTile{X: 2350, Y: 5098, Z: 0})
		})
		s.scenes.Later(scene, 13, func() { p.PerformAnimation(slmAnimStuck, 23) })
		s.scenes.Later(scene, 17, func() { s.deathPart(p, state, 0) })
	})
}

var slmDeathSplits = []string{
	"No! Do you realise",
	"So then, [player name], it is just us.",
	"Come with us, [player name].",
	"Savant!",
	"Ahh, [player name], it is useless",
	"[player name], are you there?",
}

func (s *slugMenace) deathParts() [][]definition.DialogueStep {
	steps := s.sceneSteps("the-imposing-door-after-killing-the-slug-prince")
	parts := make([][]definition.DialogueStep, len(slmDeathSplits))
	current := -1
	for _, step := range steps {
		text := slmStepText(step)
		for i, prefix := range slmDeathSplits {
			if i > current && (text == prefix || strings.HasPrefix(text, prefix)) {
				current = i
				break
			}
		}
		if current >= 0 {
			parts[current] = append(parts[current], step)
		}
	}
	return parts
}

func (s *slugMenace) deathPart(p *game.Player, state *slmSceneState, part int) {
	parts := s.deathParts()
	if part >= len(parts) {
		return
	}
	state.deathPart = part
	npcID := slmQueenNPC
	if part == 0 {
		npcID = slmHobbDoorNPC
	} else if part == 5 {
		npcID = slmSavantNPC
	}
	s.playSteps(p, npcID, "the-imposing-door-after-killing-the-slug-prince",
		parts[part], func() { s.afterDeathPart(p, state, part) })
}

func (s *slugMenace) afterDeathPart(p *game.Player, state *slmSceneState, part int) {
	scene := s.scenes.Get(p)
	switch part {
	case 0:
		if state.hobb != nil {
			state.hobb.PerformGraphic(slmGFXTeleport, 92, 0)
			state.hobb.PerformAnimation(slmAnimTeleport, 0)
		}
		slmSound(p, slmSoundTeleport, 0)
		s.scenes.Later(scene, 2, func() {
			if state.hobb != nil {
				s.scenes.RemoveActor(scene, state.hobb)
				state.hobb = nil
			}
		})
		s.scenes.Later(scene, 3, func() {
			if state.queen != nil {
				s.scenes.Walk(state.queen, SourceTile{X: 2349, Y: 5092, Z: 0})
			}
		})
		s.scenes.Later(scene, 4, func() {
			s.sceneCamera(p, CameraTile{X: 2349, Y: 5100, Height: 400},
				CameraTile{X: 2350, Y: 5094, Height: 300}, 1)
			s.deathPart(p, state, 1)
		})
	case 1:
		p.PerformGraphic(slmGFXTeleport, 92, 0)
		s.scenes.Later(scene, 4, func() { s.deathPart(p, state, 2) })
	case 2:
		p.PerformGraphic(slmGFXTeleport, 92, 0)
		slmSound(p, slmSoundQueen, 0)
		s.scenes.Later(scene, 4, func() { s.deathPart(p, state, 3) })
	case 3:
		s.scenes.Later(scene, 1, func() {
			p.PerformGraphic(slmGFXTeleport, 92, 0)
			slmSound(p, slmSoundQueen, 0)
		})
		s.deathPart(p, state, 4)
	case 4:
		s.scenes.Later(scene, 1, func() {
			if state.queen != nil {
				state.queen.PerformAnimation(slmAnimQueenCast, 0)
			}
		})
		s.scenes.Later(scene, 2, func() {
			p.PerformAnimation(slmAnimTeleport, 0)
			p.PerformGraphic(slmGFXTeleport, 92, 0)
			slmSound(p, slmSoundTeleport2, 0)
		})
		s.scenes.Later(scene, 5, func() { s.scenes.Fade(p, true) })
		s.scenes.Later(scene, 8, func() { s.toFalador(p, state) })
	case 5:
		s.scenes.Controls(p, false, false)
		delete(s.plays, p)
	}
}

func (s *slugMenace) toFalador(p *game.Player, state *slmSceneState) {
	state.falador = true
	if s.scenes.Get(p) != nil {
		s.scenes.End(p, false)
	}
	p81Move(p, slmFaladorTile)
	s.scenes.Controls(p, true, true)
	s.scenes.Later(p, 7, func() {
		s.scenes.RestoreTabs(p)
		s.scenes.Fade(p, false)
		s.scenes.Later(p, 2, func() {
			s.advanceOn(p, slmStageGlue, slmStagePrinceDead)
			s.deathPart(p, state, 5)
		})
	})
}

// ---- journal ----

type slmJournalLine struct{ active, plain string }
type slmJournalSection struct {
	id     string
	person bool
	rune   string
	lines  []slmJournalLine
}

func slmLine(text string) slmJournalLine { return slmJournalLine{text, text} }
func slmRed(text string) string          { return "<col=800000>" + text + "<col=000080>" }

var slmJournalSections = []slmJournalSection{
	{id: "started", lines: []slmJournalLine{
		slmLine("Sir Tiffy Cashien has given me a new task for the Temple"),
		slmLine("Knights."),
		{"I am to report to " + slmRed("Col. O'Niall") + " in " + slmRed("Witchaven") + ", East of " + slmRed("Ardougne") + ".",
			"I am to report to Col. O'Niall in Witchaven, East of Ardougne."},
	}},
	{id: "briefed", lines: []slmJournalLine{
		slmLine("Col. O'Niall has explained that some of the people in"),
		slmLine("Witchaven are acting very strangely. The mayor has been"),
		slmLine("buying large quantities of items that Witchaven shouldn't"),
		slmLine("need. He recommends I speak to the following people:"),
	}},
	{id: "track-holgart", person: true, lines: []slmJournalLine{slmLine("Holgart.")}},
	{id: "track-hobb", person: true, lines: []slmJournalLine{slmLine("Mayor Eustace Hobb.")}},
	{id: "track-maledict", person: true, lines: []slmJournalLine{slmLine("Brother Maledict.")}},
	{id: "all-tracks", lines: []slmJournalLine{
		slmLine("After speaking to all these people I now need to report back"),
		{"to " + slmRed("Col. O'Niall") + ".", "to Col. O'Niall."},
	}},
	{id: "reported", lines: []slmJournalLine{
		slmLine("After speaking to the Mayor and others, I have concluded"),
		slmLine("something is very wrong in Witchaven."),
		{"I think I need to take a close look at the " + slmRed("Saradomin shrine") + ",",
			"I think I need to take a close look at the Saradomin shrine,"},
		{"west of " + slmRed("Witchaven") + ".", "west of Witchaven."},
	}},
	{id: "slug", lines: []slmJournalLine{
		slmLine("I also found a dead sea slug on the floor. I wonder if it will"),
		slmLine("come in handy?"),
	}},
	{id: "scanned", lines: []slmJournalLine{
		slmLine("I have been to the Saradomin temple and found a secret"),
		slmLine("entrance leading to some strange doors covered in odd"),
		slmLine("glyphs. Savant has given me a transcript of the glyphs and"),
		slmLine("directed me to Jorral north-west of Ardougne."),
		slmLine("If I lose this copy I should be able to get another copy"),
		slmLine("through the CommOrb."),
	}},
	{id: "translated", lines: []slmJournalLine{
		slmLine("Both Jorral and Savant reckon that this threat is very, very"),
		slmLine("old. Savant has been able to research the Mother Mallum and"),
		slmLine("will let me know some more information in due time."),
	}},
	{id: "savant-info", lines: []slmJournalLine{
		slmLine("Savant has revealed that the Mother Mallum is behind that"),
		{"strange door. " + slmRed("Col. O'Niall") + " needs to be informed of this.",
			"strange door. Col. O'Niall needs to be informed of this."},
	}},
	{id: "warned", lines: []slmJournalLine{
		slmLine("Col. O'Niall thinks that the Mother Mallum may be breaking"),
		{"free. " + slmRed("Brother Maledict") + " may have some information on how to",
			"free. Brother Maledict may have some information on how to"},
		slmLine("strengthen her prison."),
	}},
	{id: "church", lines: []slmJournalLine{
		slmLine("I just saw Mayor Hobb coming from the church. This doesn't"),
		slmLine("bode well at all."),
	}},
	{id: "pages", lines: []slmJournalLine{
		slmLine("Aside from acting very strangely, Brother Maledict has"),
		{"informed me that information about the Mother Mallum's",
			"informed me that the ritual to restore the Mother Mallum's"},
		slmLine("prison is contained within his holy book. However, the relevant"),
		slmLine("pages have been stolen. I should go looking for them."),
	}},
	{id: "torn", lines: []slmJournalLine{
		slmLine("One of the recovered pages has been torn into pieces. I"),
		{"wonder if " + slmRed("swamp paste") + " can stick it back together?",
			"wonder if swamp paste can stick it back together?"},
	}},
	{id: "glue-advice", lines: []slmJournalLine{
		slmLine("Savant thinks I can make some clear glue, from a boiled down"),
		slmLine("sea slug, to fix the torn pages. Perhaps Bailey at the Fishing"),
		slmLine("Platform could help me?"),
	}},
	{id: "glue", lines: []slmJournalLine{
		slmLine("Bailey has cooked up a dead sea slug into a clear paste. I"),
		slmLine("should use this to repair the page fragments."),
	}},
	{id: "fixed", lines: []slmJournalLine{
		slmLine("After repairing the torn page I have discovered that each one"),
		{"contains instructions on how to modify <col=800000>earth, air, fire, water",
			"contains instructions on how to modify earth, air, fire, water"},
		{"<col=800000>and mind runes<col=000080> to repair the " + slmRed("doorway") + ".",
			"and mind runes to repair the doorway."},
	}},
	{id: "rune-earth", rune: "earth", lines: []slmJournalLine{
		{"I need to place a shaped " + slmRed("earth rune") + " in the doorway.",
			"I need to place a shaped Earth Rune in the doorway."}}},
	{id: "rune-air", rune: "air", lines: []slmJournalLine{
		{"I need to place a shaped " + slmRed("air rune") + " in the doorway.",
			"I need to place a shaped Air Rune in the doorway."}}},
	{id: "rune-fire", rune: "fire", lines: []slmJournalLine{
		{"I need to place a shaped " + slmRed("fire rune") + " in the doorway.",
			"I need to place a shaped Fire Rune in the doorway."}}},
	{id: "rune-water", rune: "water", lines: []slmJournalLine{
		{"I need to place a shaped " + slmRed("water rune") + " in the doorway.",
			"I need to place a shaped Water Rune in the doorway."}}},
	{id: "rune-mind", rune: "mind", lines: []slmJournalLine{
		{"I need to place a shaped " + slmRed("mind rune") + " in the doorway.",
			"I need to place a shaped Mind Rune in the doorway."}}},
	{id: "duped", lines: []slmJournalLine{
		slmLine("I have been duped. The modified runes actually open the"),
		slmLine("prison doorway! The Sea Slug Prince emerged and we engaged"),
		slmLine("in a mighty battle."),
	}},
	{id: "escaped", lines: []slmJournalLine{
		slmLine("After slaying the Prince, the Mother Mallum appeared and"),
		slmLine("announced her plans for world domination. Thankfully, Savant"),
		slmLine("removed me to safety. However, the Sea Slug Queen has"),
		slmLine("escaped. I wonder what her next action will be."),
	}},
}

func (s *slugMenace) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage < slmStageStarted {
		return []string{
			"I can start this quest by speaking to " + slmRed("Sir Tiffy Cashien") + " in",
			slmRed("Falador Park") + ".",
		}
	}
	used := s.usedRunes(p)
	shown := map[string]bool{
		"started":        stage >= slmStageStarted,
		"briefed":        stage >= slmStageBriefed,
		"track-holgart":  stage >= slmStageBriefed,
		"track-hobb":     stage >= slmStageBriefed,
		"track-maledict": stage >= slmStageBriefed,
		"all-tracks":     stage >= slmStageReported || (stage == slmStageBriefed && s.allTracks(p)),
		"reported":       stage >= slmStageReported,
		"slug":           stage >= slmStageReported && s.hasFlag(p, slmFlagHaveSlug),
		"scanned":        stage >= slmStageDoorScanned,
		"translated":     stage >= slmStageTranslated,
		"savant-info":    stage >= slmStageSavantInfo,
		"warned":         stage >= slmStageWarned,
		"church":         stage >= slmStageHobbSeen,
		"pages":          stage >= slmStagePages,
		"torn":           stage >= slmStagePages && (s.hasFlag(p, slmFlagTornPages) || stage >= slmStagePaste),
		"glue-advice":    stage >= slmStagePaste,
		"glue":           stage >= slmStageGlue,
		"fixed":          s.hasFlag(p, slmFlagFixedPage),
		"duped":          s.hasFlag(p, slmFlagQueenDoor) || stage >= slmStagePrinceDead,
		"escaped":        stage >= slmStagePrinceDead,
	}
	done := map[string]bool{
		"started":        stage >= slmStageBriefed,
		"briefed":        stage >= slmStageReported,
		"track-holgart":  s.trackSet(p, slmTrackHolgart) || stage >= slmStageReported,
		"track-hobb":     s.trackSet(p, slmTrackHobb) || stage >= slmStageReported,
		"track-maledict": s.trackSet(p, slmTrackMaledict) || stage >= slmStageReported,
		"all-tracks":     stage >= slmStageReported,
		"reported":       stage >= slmStageDoorScanned,
		"slug":           stage >= slmStageDoorScanned,
		"scanned":        stage >= slmStageTranslated,
		"translated":     stage >= slmStageSavantInfo,
		"savant-info":    stage >= slmStageWarned,
		"warned":         stage >= slmStageHobbSeen,
		"church":         stage >= slmStagePages,
		"pages":          stage >= slmStagePaste,
		"torn":           stage >= slmStagePaste,
		"glue-advice":    stage >= slmStageGlue,
		"glue":           s.hasFlag(p, slmFlagFixedPage),
		"fixed":          s.hasFlag(p, slmFlagQueenDoor) || stage >= slmStagePrinceDead,
		"duped":          stage >= slmStagePrinceDead,
	}
	runeBit := map[string]int{}
	for _, rune := range slmRunes {
		runeBit[rune.name] = rune.bit
	}
	var lines []string
	for _, section := range slmJournalSections {
		visible := shown[section.id]
		struck := stage >= slmStageComplete || done[section.id]
		if section.rune != "" {
			visible = s.hasFlag(p, slmFlagFixedPage)
			struck = stage >= slmStageComplete || used&runeBit[section.rune] != 0 ||
				stage >= slmStagePrinceDead
		}
		if !visible {
			continue
		}
		for _, line := range section.lines {
			switch {
			case struck:
				lines = append(lines, "<str>"+line.plain)
			case section.person:
				lines = append(lines, "<col=800000>"+line.active)
			default:
				lines = append(lines, "<col=000080>"+line.active)
			}
		}
	}
	if stage >= slmStageComplete {
		lines = append(lines, "", "<col=ff0000>QUEST COMPLETE!")
	}
	return lines
}

// ---- login / old saves ----

// convertOldSave moves pre-format saves (their stages
// 0-14, wall/door/maledict attributes, old rune bits)
// onto the current scale, once.
func (s *slugMenace) convertOldSave(p *game.Player) {
	if p81Attr(p, slmStageFormatAttr) == 1 {
		return
	}
	p.SetAttribute(slmStageFormatAttr, 1)
	old := s.stage(p)
	if old == 0 && p81Attr(p, slmFlagsAttr) == 0 && p81Attr(p, slmUsedRunesAttr) == 0 {
		return
	}
	moved := map[int]int{
		0: 0, 1: 1, 2: 2, 3: 2, 4: 3, 5: 4, 6: 5, 7: 6, 8: 7,
		9: 9, 10: 10, 11: 11, 12: 11, 13: 12, 14: 14,
	}
	if value, ok := moved[old]; ok {
		p.SetAttribute(stageAttribute(s.quest.Key()), value)
	}
	flags := p81Attr(p, slmFlagsAttr)
	set := func(flag slmFlag, when bool) {
		if when {
			flags |= flag.bit
		}
	}
	set(slmFlagWallOpen, p81Attr(p, slmOldWallAttr) != 0)
	set(slmFlagDoorScan, old >= 5)
	set(slmFlagSavantScan, old >= 5)
	set(slmFlagSavantInfo, old >= 7)
	set(slmFlagFixedPage, old >= 12)
	set(slmFlagQueenDoor, p81Attr(p, slmOldDoorAttr) != 0)
	set(slmFlagTornPages, slmHasFragments(p) || old >= 10)
	set(slmFlagHaveSlug, p81Has(p, slmDeadSlugItem, 1) || old >= 11)
	set(slmFlagONiallControl, old >= 2)
	p.SetAttribute(slmFlagsAttr, flags)
	// Old rune bits: air1 water2 earth4 fire8 mind16.
	oldUsed := s.usedRunes(p)
	used := 0
	if oldUsed&1 != 0 {
		used |= 2
	}
	if oldUsed&2 != 0 {
		used |= 8
	}
	if oldUsed&4 != 0 {
		used |= 1
	}
	if oldUsed&8 != 0 {
		used |= 4
	}
	if oldUsed&16 != 0 {
		used |= 16
	}
	p.SetAttribute(slmUsedRunesAttr, used)
	p.SetAttribute(slmOldWallAttr, 0)
	p.SetAttribute(slmOldDoorAttr, 0)
	p.SetAttribute(slmOldMaledictAttr, 0)
}

func (s *slugMenace) sendState(p *game.Player) {
	slmSendVarbit(p, slmVarbitStage, s.stage(p))
	s.sendTracks(p)
	s.sendUsedRunes(p)
	for _, flag := range slmAllFlags {
		slmSendVarbit(p, flag.varbit, boolInt(s.hasFlag(p, flag)))
	}
	slmSendVarbit(p, slmVarbitScanMayor, p81Attr(p, slmScanMayorAttr))
	fixed := 0
	if s.hasFlag(p, slmFlagFixedPage) && s.stage(p) < slmStageComplete {
		fixed = 1
	}
	slmSendVarp(p, slmVarpFixed, fixed)
	s.sendPieceVarps(p, s.puzzleState(p))
}

func (s *slugMenace) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	if p == nil {
		return
	}
	s.convertOldSave(p)
	s.rt.refreshQuestList(p, false)
	s.sendState(p)
	if s.stage(p) == slmStageTranslated {
		s.armSavantAfterJorral(p)
	}
	s.syncDeadSlug(p)
}

func (s *slugMenace) handleLogout(event *plugins.PlayerLogoutEvent) {
	p := event.Player
	if p == nil {
		return
	}
	delete(s.prompted, p)
	delete(s.pendingShape, p)
	delete(s.savantAfterJorral, p)
	delete(s.puzzleOpen, p)
	if s.plays[p] != nil {
		s.scenes.Cancel(p)
		if s.scenes.Get(p) != nil {
			s.scenes.End(p, true)
		}
		delete(s.plays, p)
	}
}

func (s *slugMenace) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil || event.Key != s.quest.Key() {
		return
	}
	s.syncDeadSlug(event.Player)
}

func (s *slugMenace) handleCompleted(payload any) {
	event, ok := payload.(*game.QuestCompletedEvent)
	if !ok || event == nil || event.Player == nil || event.Key != s.quest.Key() {
		return
	}
	slmSendVarp(event.Player, slmVarpFixed, 0)
}

func (s *slugMenace) handleHolgartBoat(payload any) {
	event, ok := payload.(*SeaSlugHolgartBoatEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if s.holgartLostBoat(event.Player) {
		event.Lost = true
	}
}

func registerSlugMenace(rt *runtime, api *plugins.Api) *slugMenace {
	s := &slugMenace{
		rt: rt, api: api,
		random:            rand.Float64,
		pendingShape:      map[*game.Player]slmPendingShape{},
		prompted:          map[*game.Player]bool{},
		savantAfterJorral: map[*game.Player]bool{},
		plays:             map[*game.Player]*slmSceneState{},
		puzzleOpen:        map[*game.Player]*slmPuzzleState{},
	}
	s.scenes = NewQuestScenes(api, SceneOptions{
		RecoveryAttribute: slmSceneExitAttr,
		OnEnd:             s.sceneEnded,
	})
	api.PersistAttribute(slmStageFormatAttr, 0)
	api.PersistAttribute(slmTracksAttr, 0)
	api.PersistAttribute(slmUsedRunesAttr, 0)
	api.PersistAttribute(slmFlagsAttr, 0)
	api.PersistAttribute(slmScanMayorAttr, 0)
	api.PersistAttribute(slmPuzzleAttr, nil)
	api.PersistAttribute(slmOldWallAttr, 0)
	api.PersistAttribute(slmOldDoorAttr, 0)
	api.PersistAttribute(slmOldMaledictAttr, 0)
	s.quest = rt.registerQuest(api, QuestDef{
		Key:                "the_slug_menace",
		Name:               slmPage,
		VarpID:             slmVarp,
		HasVarp:            true,
		VarbitID:           slmVarbitStage,
		HasVarbit:          true,
		StartedValue:       intPtr(slmStageStarted),
		CompletionValue:    intPtr(slmStageComplete),
		QuestPoints:        1,
		CompletionJingleID: intPtr(154),
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 3500, Label: "Crafting"},
			{SkillID: game.SkillRunecrafting, Amount: 3500, Label: "Runecrafting"},
			{SkillID: game.SkillThieving, Amount: 3500, Label: "Thieving"},
		},
		OtherRewards: []string{"Promotion to Proselyte"},
		ScrollItemID: intPtr(slmScrollItem),
		BuildJournal: s.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			if opts.Experience != nil && !*opts.Experience {
				return
			}
			p.Skills().AddExperiences(game.SkillCrafting, 3500)
			p.Skills().AddExperiences(game.SkillRunecrafting, 3500)
			p.Skills().AddExperiences(game.SkillThieving, 3500)
		},
	})

	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:condition", s.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:hook", s.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", s.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:line", s.handleLine)
	api.OnNpcInteraction("Holgart", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.talkHolgart,
		"Travel":  s.travelHolgart,
	})
	api.OnNpcInteraction("Bailey", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.talkBailey,
	})
	api.OnNpcInteraction("Jeb", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.talkJeb,
	})
	api.OnNpcInteraction("Mayor Hobb", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.talkHobb,
	})
	api.OnItemAction(s.handleItemAction)
	noted := false
	api.OnItemOnObject(s.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(s.handleItemOnItem, nil)
	api.OnObjectInteraction(s.handleObjectInteraction)
	api.OnCustomEvent("ladders:climb", s.handleClimbClaim)
	api.OnZoneEnter(&plugins.Zone{MinX: 2343, MaxX: 2358, MinY: 5094, MaxY: 5100, Levels: []int{0}}, s.doorZoneEnter)
	api.OnZoneEnter(&plugins.Zone{MinX: 2710, MaxX: 2730, MinY: 3275, MaxY: 3287, Levels: []int{0}}, s.churchZoneEnter)
	api.OnGroundItemPickup(s.handleGroundPickup)
	api.OnInterfaceActionButton(slmPuzzleButtons(), s.puzzleButton)
	api.OnCustomEvent("interface:closed", s.handleInterfaceClosed)
	api.OnCombatHitDamage(s.handleCombatHitDamage)
	api.OnCombatHitResolved(s.handleCombatHitResolved)
	api.OnNpcDeath(s.handleNpcDeath)
	api.OnCustomEvent("quest:stage-changed", s.handleStageChanged)
	api.OnCustomEvent("quest:completed", s.handleCompleted)
	api.OnCustomEvent("sea-slug:holgart-boat", s.handleHolgartBoat)
	api.OnPlayerLogin(s.handleLogin)
	api.OnPlayerLogout(s.handleLogout)
	return s
}
