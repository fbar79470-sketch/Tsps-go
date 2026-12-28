package quests

import (
	"math/rand/v2"
	"regexp"
	"strings"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Lost Tribe (LostTribe.Quest.js, 1,455 lines +
// losttribe/*.js, 441 lines, members). The words come
// from the "The Lost Tribe" transcript page; this plugin
// supplies the per-stage variant choice for the shared
// Lumbridge/Varrock/Goblin Village NPCs, the
// prose-condition answers (Dragon Slayer/Rune Mysteries
// completion, the goblin bow, the chest key, the missing
// treaty), the cellar dig + tunnel squeeze-through, the
// brooch, the goblin symbol book, Sigmund's
// pickpocket/chest, the H.A.M. crate, the treaty hand-in
// and the signing cutscene.
//
// Native progress is published in varbit 532
// (lost_tribe_quest, varp 465, bits 0-10). The cache's
// own multi-locs read it directly: cellar wall
// 6898/6899 -> 6904 shelves (0) / 6903 rubble (1-3) /
// 6905 hole (4-12) / nothing (13+), floor 6900 -> 6902
// rubble (1-10). The legacy saved stages below retain
// gameplay/old-save compatibility; nativeProgress maps
// them to the cache/QH phases, whose completion is 11:
//
//	0 not started
//	1 asking around Lumbridge about the cellar
//	2 telling the Duke what Bob saw
//	3 permission given, dig the rubble (needs a pickaxe)
//	4 tunnel open, find the brooch (ground item 3230,9610)
//	5 show the brooch to the Duke
//	6 take the brooch to Reldo in Varrock
//	7 find "A History of the Goblin Race" on the bookcase
//	8 ask the goblin generals, then return to the tunnel
//	9 met Mistag; the Duke reports the missing silverware
//	10 silverware returned, Duke signs the peace treaty
//	11 escorted by Kazgar; deliver the treaty to Mistag
//	12 complete
//
// Side progress is kept in persisted attributes and
// mirrored to the cache side varbits on every change
// (and on login): 534 ham, 538 hole_2_dug, 540
// sigmund_leaving, 541 bookmark, 533 returned_brooch;
// 535/536/537/539 stay 0, as the capture leaves them.
//
// Gaps (upstream's, kept): the maze has no trap state;
// the dirt tunnel is walkable end to end and the symbol
// rocks keep their default Look-at; the tunnel's
// darkness overlay is not drawn. 17 Mining, 13 Agility
// and 13 Thieving are checked at the start, and
// Sigmund's pickpocket re-checks 13 Thieving. The
// H.A.M. trapdoor is opened by swapping 6434 -> 6435
// for the whole world. Sigmund's post-firing spawn also
// stands around the H.A.M. hideout at stages 10-12.
// Go-side: there is no Darkness plugin, so the cellar
// dark warning keys on a light-source item check
// instead (ltHasLightSource); the treaty scene's
// force-movement walks are plain scene walks and its
// door swap rides the per-player object sender surface
// when available; a pickaxe used on the rubble is
// judged by name or the standard pickaxe ids, and its
// swing by mining:best-pickaxe.

const (
	ltPage      = "The Lost Tribe"
	ltVarp      = 465
	ltVarbit    = 532
	ltStartHook = "quest:the-lost-tribe:start"

	ltVarbitReturnedBrooch = 533
	ltVarbitHam            = 534
	ltVarbitHole2          = 538
	ltVarbitSigmundLeaving = 540
	ltVarbitBookmark       = 541

	ltStageAskPeople    = 1
	ltStageTellDuke     = 2
	ltStageDig          = 3
	ltStageFindBrooch   = 4
	ltStageShowBrooch   = 5
	ltStageFindReldo    = 6
	ltStageFindBook     = 7
	ltStageFindGenerals = 8
	ltStageMistag       = 9
	ltStageTreaty       = 10
	ltStageEscorted     = 11
	ltStageComplete     = 12

	ltEmotesTaughtAttr = "lost-tribe:emotes-taught"
	ltBitsAttr         = "quest.the_lost_tribe.bits"
	ltHamAttr          = "quest.the_lost_tribe.ham"
	ltContactAttr      = "quest.the_lost_tribe.contact"
	ltBookmarkAttr     = "quest.the_lost_tribe.bookmark"
	ltWitnessAttr      = "lost-tribe:witness"
	ltDarkWarningsAttr = "lost-tribe:dark-warnings"

	ltBitReturnedBrooch = 1 << 0
	ltBitGreeted        = 1 << 1
	ltBitBookmark       = 1 << 2
	ltBitHole2          = 1 << 3

	ltSigmundID            = 5322
	ltSigmundHamID         = 5323
	ltSigmundCastleSpawnID = 6288
	ltSigmundLeavingID     = 6289
	ltDukeHoracioID        = 815
	ltDonieID              = 921
	ltGeeID                = 6816
	ltReldoID              = 4242

	ltHamTrapdoorClosedID = 6434
	ltHamTrapdoorOpenID   = 6435
	ltHamLadderID         = 6436
	ltSigmundChestID      = 6910
	ltHamCrateID          = 6911
	ltLibraryBookcaseID   = 6916
	ltSigmundChestOpenID  = 2194
	ltChestOpenSound      = 52
	ltHoleID              = 6905
	ltDeepHoleID          = 6912
	ltRubbleID            = 6903

	ltBroochItemID       = 5008
	ltGoblinSymbolBookID = 5009
	ltKeyItemID          = 5010
	ltSilverwareItemID   = 5011
	ltPeaceTreatyItemID  = 5012
	ltMiningHelmetItemID = 5014
	ltRingOfLifeItemID   = 2570

	ltEmoteGoblinBow    = 22
	ltEmoteGoblinSalute = 23
	ltMistagEmoteRange  = 6
	ltMistagBowAnim     = 6000

	ltPickpocketAnim      = 881
	ltPickpocketActionID  = "nQOgNz"
	ltNoChestKeyActionID  = "_mH8yB"
	ltEmotesTaughtMsgID   = "msb9X3"
	ltBowConditionID      = "Ds1-NK"
	ltSaluteConditionID   = "h2U7Gc"
	ltKeyConditionID      = "oEnj9o"
	ltNoKeyConditionID    = "Xjjjh9"
	ltNoTreatyConditionID = "cXIAOU"
	ltDragonSlayerCondID  = "QQJ5aZ"
	ltRuneMysteriesCondID = "qSGrsq"
	ltWatermillCondID     = "UEIaPX"
	ltTakeBookActionID    = "ThLyr1"
	ltReadPagesActionID   = "8WepSb"
	ltRobesFoundActionID  = "RCYXcm"
	ltSilverwareActionID  = "EMSHq8"
	ltTreatySignedID      = "N5kpDk"
	ltCutsceneStartID     = "oIhMoa"
	ltKazgarEscortID      = "m471ps"
	ltBroochHelmetID      = "a-40GY"
	ltDigActionID         = "Zom9NQ"

	ltSymbolBookGroup   = 183
	ltSymbolBookRight   = 16
	ltSymbolBookLeft    = 17
	ltSymbolBookRightLy = 18
	ltSymbolBookLeftLy  = 19
	ltMainModalScript   = 2524

	ltDigTicks           = 3
	ltBookcaseEmptyTicks = 4
	ltRewardMiningXP     = 3000

	// Cellar hole (Cellar.LostTribe.js).
	ltCellarOuterX       = 3219
	ltCellarInnerX       = 3221
	ltCellarWallY        = 9618
	ltCellarFaceX        = 3220
	ltSqueezeAnim        = 746
	ltUnsqueezeAnim      = 748
	ltDarkWarningGroup   = 569
	ltDarkWarningYes     = 17
	ltDarkWarningNo      = 18
	ltDarkWarningClose   = 12
	ltDarkWarningVarbit  = 3866
	ltDarkWarningMax     = 6
	ltGeneralsWatchLine  = "That good idea. Watch."
	ltHumanGoblinDance   = 2128
	ltHumanGoblinBow     = 2127
	ltGoblinEmoteDelay   = 45
	ltBentnozeDance      = 6137
	ltWartfaceBow        = 6136
	ltMistagContactLine  = "We blocked up our tunnel behind us"
	ltMistagGreetingLine = "Greetings, friend. I am sorry I panicked"
	ltHamMemberLine      = "Sigmund must be a member"
	ltBookSymbolLine     = "Hey... The symbol"
	ltBookSymbolExpr     = 568
	ltDukePermissionLine = "Hmm, very well. I give you permission"
	ltWitnessRumourLine  = "If you can convince the Duke"
	ltDukeReldoLine      = "librarian in Varrock"
	ltReldoBookLine      = "book about ancient goblin tribes"
	ltDukeSilverwareLine = "Unless it is returned"
)

var ltHamVarbitValues = []int{0, 1, 3}
var ltHamRobeSet = []int{4298, 4300, 4302}
var ltSymbolBookSpreads = []int{33, 38, 42, 46, 15, 14}

var ltSigmundIDs = map[int]bool{ltSigmundID: true, ltSigmundHamID: true}
var ltDonieIDs = map[int]bool{ltDonieID: true, ltGeeID: true}
var ltReldoIDs = map[int]bool{4242: true, 4243: true}
var ltGeneralIDs = map[int]bool{
	669: true, 670: true, 3391: true, 3392: true, 5149: true, 5150: true,
}
var ltBentnozeIDs = map[int]bool{669: true, 3392: true, 5149: true}
var ltWartfaceIDs = map[int]bool{670: true, 3391: true, 5150: true}
var ltMistagIDs = map[int]bool{5328: true, 7297: true, 7298: true, 7299: true}
var ltMistagSpawnIDs = map[int]bool{
	5324: true, 5328: true, 7297: true, 7298: true, 7299: true,
}

// ltPickaxeIDs are the standard pickaxes (mining's list).
var ltPickaxeIDs = map[int]bool{
	1265: true, 1267: true, 1269: true, 12297: true, 1273: true,
	1271: true, 1275: true, 11920: true, 23680: true, 13243: true,
	23276: true, 12797: true, 20014: true, 23677: true,
}

// ltLightSourceIDs are Darkness.plugin.js's carried
// light sources (lit variants only); ltEquippedLightIDs
// work only while equipped. Abyssal lanterns and the
// firemaking cape are not modelled (named gap).
var ltLightSourceIDs = map[int]bool{
	594: true, 33: true, 32: true, 4531: true, 4534: true,
	4524: true, 4539: true, 4550: true, 4702: true, 9065: true,
}
var ltEquippedLightIDs = map[int]bool{
	5013: true, 13137: true, 13138: true, 13139: true,
	13140: true, 20720: true, 20721: true,
}

// ltWitness is one Lumbridge resident who may have seen
// the cave goblin (Witness.LostTribe.js).
type ltWitness struct {
	npcID      int
	name       string
	subject    string
	possessive string
	variant    string
}

var ltWitnesses = []ltWitness{
	{4626, "Cook", "The cook", "the cook's", "a-hole-in-the-wall-asking-the-cook"},
	{3105, "Hans", "Hans", "Hans's", "a-hole-in-the-wall-asking-hans"},
	{10619, "Bob", "Bob", "Bob's", "a-hole-in-the-wall-asking-bob"},
	{2812, "Father Aereck", "Father Aereck", "Father Aereck's", "a-hole-in-the-wall-asking-father-aereck"},
}

const (
	ltWitnessVariant      = "a-hole-in-the-wall-talking-to-the-npc-who-saw-the-goblin"
	ltWitnessAgainVariant = ltWitnessVariant + "-talking-to-them-again"
	ltLegacyWitness       = 3
)

var ltCellarQuestion = regexp.MustCompile(`(?i)what happened in the (castle )?cellar\?$`)

func ltWitnessCandidate(npcID int) *ltWitness {
	for i := range ltWitnesses {
		if ltWitnesses[i].npcID == npcID {
			return &ltWitnesses[i]
		}
	}
	return nil
}

func ltFillWitness(text string, witness *ltWitness) string {
	if witness == nil {
		return text
	}
	possessive := witness.possessive
	if strings.HasPrefix(text, "[NPC]'s") && possessive != "" {
		possessive = strings.ToUpper(possessive[:1]) + possessive[1:]
	}
	text = strings.ReplaceAll(text, "[NPC]'s", possessive)
	return strings.ReplaceAll(text, "[NPC]", witness.subject)
}

// ltSender is the session surface the quest sends
// through beyond questSender.
type ltSender interface {
	SendVarbit(id, value int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendInterfaceDisplayState(uid int, hide bool)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendSound(soundID, volume, delay int)
}

// ltObjectSender is the optional per-player object
// packet surface; when the session does not expose it
// the chest/door visuals are skipped (named gap).
type ltObjectSender interface {
	SendObject(objID, x, y, z, objType, objFace int)
}

func ltObjectSenderOf(p *game.Player) ltObjectSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(ltObjectSender)
	return sender
}

func ltSenderOf(p *game.Player) ltSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(ltSender)
	return sender
}

type ltTreatyScene struct {
	player   *game.Player
	origin   game.Location
	scene    *Scene
	duke     *game.NPC
	urTag    *game.NPC
	mistag   *game.NPC
	sigmund  *game.NPC
	speaking bool
	done     bool
}

type lostTribe struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	random         func() float64
	symbolSpread   map[*game.Player]int
	symbolFinished map[*game.Player]bool
	openedChest    map[*game.Player]game.Location
	pendingChest   map[*game.Player]game.Location
	digItem        map[*game.Player]int
	pendingWarning map[*game.Player]int
	treaty         map[*game.Player]*ltTreatyScene
	scenes         *QuestScenes
}

// ---- small helpers ----

func (q *lostTribe) bits(p *game.Player) int { return p81Attr(p, ltBitsAttr) }
func (q *lostTribe) hasBit(p *game.Player, bit int) bool {
	return q.bits(p)&bit != 0
}
func (q *lostTribe) setBit(p *game.Player, bit int) {
	p.SetAttribute(ltBitsAttr, q.bits(p)|bit)
	q.refreshSideVarbits(p)
}
func (q *lostTribe) ham(p *game.Player) int { return p81Attr(p, ltHamAttr) }
func (q *lostTribe) hamVarbitValue(p *game.Player) int {
	if v := q.ham(p); v >= 0 && v < len(ltHamVarbitValues) {
		return ltHamVarbitValues[v]
	}
	return 0
}
func (q *lostTribe) setHam(p *game.Player, value int) {
	p.SetAttribute(ltHamAttr, value)
	if sender := ltSenderOf(p); sender != nil {
		sender.SendVarbit(ltVarbitHam, q.hamVarbitValue(p))
	}
}
func (q *lostTribe) bookmark(p *game.Player) int {
	v := p81Attr(p, ltBookmarkAttr)
	if v < 0 {
		return 0
	}
	if v >= len(ltSymbolBookSpreads) {
		return len(ltSymbolBookSpreads) - 1
	}
	return v
}
func (q *lostTribe) setBookmark(p *game.Player, spread int) {
	p.SetAttribute(ltBookmarkAttr, spread)
	if sender := ltSenderOf(p); sender != nil {
		sender.SendVarbit(ltVarbitBookmark, spread)
	}
}
func (q *lostTribe) contact(p *game.Player) int { return p81Attr(p, ltContactAttr) }
func (q *lostTribe) setContact(p *game.Player, value int) {
	p.SetAttribute(ltContactAttr, value)
	if sender := ltSenderOf(p); sender != nil {
		sender.SendVarbit(ltVarbit, q.nativeProgress(q.quest.GetStage(p), p))
	}
}

func (q *lostTribe) nativeProgress(stage int, p *game.Player) int {
	switch {
	case stage >= ltStageComplete:
		return 11
	case stage >= ltStageTreaty:
		return 10
	case stage == ltStageMistag:
		if q.contact(p) >= 2 {
			return 9
		}
		return 8
	case stage == ltStageFindGenerals:
		if p81Flag(p, ltEmotesTaughtAttr) || q.hasBit(p, ltBitGreeted) ||
			q.contact(p) > 0 {
			return 7
		}
		return 6
	case stage >= ltStageFindReldo:
		return 5
	case stage == ltStageShowBrooch:
		return 4
	}
	return stage
}

func (q *lostTribe) refreshSideVarbits(p *game.Player) {
	sender := ltSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(ltVarbit, q.nativeProgress(q.quest.GetStage(p), p))
	sender.SendVarbit(ltVarbitReturnedBrooch, boolInt(q.hasBit(p, ltBitReturnedBrooch)))
	sender.SendVarbit(ltVarbitHam, q.hamVarbitValue(p))
	sender.SendVarbit(ltVarbitHole2, boolInt(q.hasBit(p, ltBitHole2)))
	sender.SendVarbit(ltVarbitBookmark, q.bookmark(p))
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (q *lostTribe) give(p *game.Player, itemID, amount int) bool {
	if p81FreeSlots(p) < 1 {
		if p.Inventory() != nil {
			p.Inventory().Full()
		}
		return false
	}
	p81Give(p, itemID, amount)
	return true
}

func (q *lostTribe) questComplete(p *game.Player, key string) bool {
	quest := q.rt.questByKey(key)
	return quest != nil && quest.IsComplete(p)
}

func (q *lostTribe) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, ltPage, variant, nil)
}

func (q *lostTribe) playSelect(p *game.Player, npcID int, variant string,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) bool {
	return q.rt.startTranscriptSelect(p, npcID, ltPage, variant, nil, selectFn)
}

func (q *lostTribe) later(p *game.Player, ticks int, fn func()) {
	q.rt.p81Later(p, ticks, func() {
		if p.IsRegistered() {
			fn()
		}
	})
}

func ltStepsFrom(steps []definition.DialogueStep, id string, inclusive bool) []definition.DialogueStep {
	for i := range steps {
		if steps[i].ID == id {
			if inclusive {
				return steps[i:]
			}
			return steps[i+1:]
		}
		if found := ltStepsFrom(steps[i].Steps, id, inclusive); found != nil {
			return found
		}
		for _, option := range steps[i].Options {
			if found := ltStepsFrom(option.Steps, id, inclusive); found != nil {
				return found
			}
		}
	}
	return nil
}

func (q *lostTribe) localNpc(p *game.Player, ids map[int]bool) *game.NPC {
	if p == nil {
		return nil
	}
	for _, npc := range p.LocalNPCs() {
		if npc != nil && ids[npc.ID] {
			return npc
		}
	}
	// The runtime's online list is the fallback scan.
	if q.rt.npcsFunc != nil {
		for _, npc := range q.rt.npcsFunc() {
			if npc != nil && ids[npc.ID] &&
				npc.Location().IsWithinDistance(p.Location(), 15) {
				return npc
			}
		}
	}
	return nil
}

func ltStepThroughY(p *game.Player, loc game.Location) {
	current := p.Location()
	dest := game.Location{X: loc.X, Y: loc.Y - 2, Z: current.Z}
	if current.Y <= loc.Y {
		dest.Y = loc.Y + 2
	}
	p81Move(p, dest)
}

func (q *lostTribe) ensureBrooch(p *game.Player) {
	if q.quest.GetStage(p) != ltStageFindBrooch || p81Has(p, ltBroochItemID, 1) {
		return
	}
	tile := game.Location{X: 3230, Y: 9610, Z: 0}
	manager := q.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem(p.Username, ltBroochItemID, tile) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, tile,
		ltBroochItemID, 1, nil, false, -1, false, nil))
}

// ---- witness ----

func (q *lostTribe) restlessGhostUnderWay(p *game.Player) bool {
	quest := q.rt.questByKey("the_restless_ghost")
	return quest != nil && quest.IsStarted(p) && !quest.IsComplete(p)
}

func (q *lostTribe) unavailableWitnesses(p *game.Player) []int {
	if q.restlessGhostUnderWay(p) {
		return []int{2812}
	}
	return nil
}

func (q *lostTribe) pickWitness(p *game.Player, exclude []int) {
	open := []int{}
	for i, witness := range ltWitnesses {
		excluded := false
		for _, id := range exclude {
			if id == witness.npcID {
				excluded = true
			}
		}
		if !excluded {
			open = append(open, i+1)
		}
	}
	if len(open) == 0 {
		return
	}
	pick := int(q.random() * float64(len(open)))
	if pick >= len(open) {
		pick = len(open) - 1
	}
	p.SetAttribute(ltWitnessAttr, open[pick])
}

func (q *lostTribe) witnessOf(p *game.Player) *ltWitness {
	stage := q.quest.GetStage(p)
	if stage < ltStageAskPeople {
		return nil
	}
	askedAround := stage > ltStageAskPeople
	exclude := q.unavailableWitnesses(p)
	index := p81Attr(p, ltWitnessAttr)
	unavailable := false
	if !askedAround && index >= 1 && index <= len(ltWitnesses) {
		for _, id := range exclude {
			if id == ltWitnesses[index-1].npcID {
				unavailable = true
			}
		}
	}
	if index < 1 || index > len(ltWitnesses) || unavailable {
		if askedAround {
			p.SetAttribute(ltWitnessAttr, ltLegacyWitness)
		} else {
			q.pickWitness(p, exclude)
		}
		index = p81Attr(p, ltWitnessAttr)
	}
	if index < 1 || index > len(ltWitnesses) {
		return nil
	}
	return &ltWitnesses[index-1]
}

// ---- NPC dialogue ----

func (q *lostTribe) talkSigmund(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ltSigmundIDs[event.NpcID] {
		return false
	}
	p, npcID := event.Player, event.NpcID
	stage := q.quest.GetStage(p)
	var variant string
	switch {
	case npcID == ltSigmundHamID:
		if stage < ltStageTreaty {
			return false
		}
		variant = "resolving-tensions-returning-the-silverware-attempting-to-talk-to-sigmund"
	case stage == 0:
		variant = "a-hole-in-the-wall-the-duke-s-adviser"
	case stage == ltStageAskPeople:
		variant = "a-hole-in-the-wall-the-duke-s-adviser-talking-to-sigmund-again-after-starting-the-quest"
	case stage == ltStageTellDuke:
		variant = ltWitnessVariant + "-talking-to-sigmund-after-talking-to-who-saw-the-goblin"
	case stage == ltStageDig:
		variant = "a-hole-in-the-wall-convincing-horacio-talking-to-sigmund-again"
	case stage <= ltStageFindReldo:
		variant = "a-hole-in-the-wall-opening-the-tunnel-talking-to-sigmund-after-opening-the-tunnel"
	case stage == ltStageFindBook:
		variant = "investigation-a-history-of-the-goblin-race-talking-to-sigmund"
	case stage == ltStageFindGenerals:
		variant = "investigation-the-goblin-generals-speaking-to-sigmund-after-the-goblin-generals"
	case stage == ltStageMistag:
		switch ham := q.ham(p); {
		case ham >= 2:
			variant = "resolving-tensions-talking-to-sigmund-before-returning-the-silverware"
		case ham == 1:
			variant = "property-recovery-asking-sigmund-about-h-a-m"
		default:
			variant = "property-recovery-talking-to-sigmund"
		}
	default:
		return false
	}
	q.play(p, npcID, variant)
	return true
}

func (q *lostTribe) pickpocketSigmund(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != ltSigmundID {
		return false
	}
	p := event.Player
	if q.quest.GetStage(p) != ltStageMistag || q.contact(p) < 2 {
		p.SendMessage("You have no reason to pick his pocket right now.")
		return true
	}
	if event.NPC != nil {
		loc := event.NPC.Location()
		p.SetPositionToFace(&loc)
	}
	if p81Has(p, ltKeyItemID, 1) {
		p.SendMessage("You have already stolen Sigmund's key.")
		return true
	}
	if p.Skills().CurrentLevel(game.SkillThieving) < 13 {
		p.SendMessage("You need a Thieving level of at least 13 to pick this pocket.")
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.Inventory().Full()
		return true
	}
	p.PerformAnimation(ltPickpocketAnim, 0)
	q.play(p, ltSigmundID, "property-recovery-pickpocketing-sigmund-s-key")
	return true
}

func (q *lostTribe) talkDuke(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != ltDukeHoracioID {
		return false
	}
	p := event.Player
	stage, contact, ham := q.quest.GetStage(p), q.contact(p), q.ham(p)
	var variant string
	switch {
	case stage == ltStageAskPeople:
		variant = "a-hole-in-the-wall-asking-the-duke"
	case stage == ltStageTellDuke:
		variant = "a-hole-in-the-wall-convincing-horacio"
	case stage == ltStageDig:
		variant = "a-hole-in-the-wall-convincing-horacio-talking-to-the-duke-again"
	case stage == ltStageFindBrooch || stage == ltStageFindReldo:
		variant = "a-hole-in-the-wall-opening-the-tunnel-talking-to-the-duke-after-opening-the-tunnel"
	case stage == ltStageShowBrooch:
		variant = "a-hole-in-the-wall-showing-the-brooch-to-the-duke"
	case stage == ltStageFindBook:
		variant = "investigation-a-history-of-the-goblin-race-talking-to-the-duke"
	case stage == ltStageFindGenerals:
		variant = "investigation-the-goblin-generals-speaking-to-duke-horacio-after-the-goblin-generals"
	case stage == ltStageMistag:
		switch {
		case ham >= 2 && p81Has(p, ltSilverwareItemID, 1):
			variant = "resolving-tensions-returning-the-silverware"
		case ham == 1:
			variant = "property-recovery-telling-the-duke-about-sigmund-s-h-a-m-loving-ways"
		case contact < 2:
			variant = "meeting-the-lost-tribe-informing-duke-horacio-sigmund"
		default:
			variant = "property-recovery-talking-to-the-duke-again"
		}
	case stage == ltStageTreaty || stage == ltStageEscorted:
		variant = "resolving-tensions-returning-the-silverware-talking-to-duke-horacio-again"
	default:
		return false
	}
	q.play(p, ltDukeHoracioID, variant)
	return true
}

func (q *lostTribe) talkWitnessCandidate(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	candidate := ltWitnessCandidate(event.NpcID)
	if candidate == nil {
		return false
	}
	for _, id := range q.unavailableWitnesses(event.Player) {
		if id == event.NpcID {
			return false
		}
	}
	stage := q.quest.GetStage(event.Player)
	asking := stage == ltStageAskPeople ||
		(stage == ltStageTellDuke && q.witnessOf(event.Player) == candidate)
	if !asking {
		return false
	}
	q.play(event.Player, event.NpcID, candidate.variant)
	return true
}

func (q *lostTribe) talkDonieOrGee(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ltDonieIDs[event.NpcID] ||
		q.quest.GetStage(event.Player) != ltStageAskPeople {
		return false
	}
	q.play(event.Player, event.NpcID, "a-hole-in-the-wall-asking-donie-or-gee")
	return true
}

func (q *lostTribe) answerWitnessQuestion(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	candidate := ltWitnessCandidate(event.NPCID)
	if candidate == nil || !ltCellarQuestion.MatchString(event.Option) {
		return
	}
	stage := q.quest.GetStage(event.Player)
	if (stage != ltStageAskPeople && stage != ltStageTellDuke) ||
		q.witnessOf(event.Player) != candidate {
		return
	}
	event.End = true
	variant := ltWitnessVariant
	if stage == ltStageTellDuke {
		variant = ltWitnessAgainVariant
	}
	q.playSelect(event.Player, event.NPCID, variant,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if len(steps) > 0 && len(steps[0].Options) > 0 {
				return steps[0].Options[0].Steps
			}
			return []definition.DialogueStep{}
		})
}

func (q *lostTribe) nameWitnessInMenu(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	// Father Aereck's empty prayer/Saradomin options are
	// left out rather than closing the chat.
	if event.NPCID == 2812 {
		hasCellar := false
		for _, option := range event.Options {
			if ltCellarQuestion.MatchString(option.Text) {
				hasCellar = true
			}
		}
		if hasCellar {
			kept := event.Options[:0]
			for _, option := range event.Options {
				if len(option.Steps) > 0 || ltCellarQuestion.MatchString(option.Text) ||
					strings.HasPrefix(option.Text, "I'd better be going") {
					kept = append(kept, option)
				}
			}
			event.Options = kept
		}
	}
	if event.NPCID != ltDukeHoracioID && !ltSigmundIDs[event.NPCID] {
		return
	}
	hasPlaceholder := false
	for _, option := range event.Options {
		if strings.Contains(option.Text, "[NPC]") {
			hasPlaceholder = true
		}
	}
	if !hasPlaceholder {
		return
	}
	witness := q.witnessOf(event.Player)
	if witness == nil {
		return
	}
	for i := range event.Options {
		if strings.Contains(event.Options[i].Text, "[NPC]") {
			event.Options[i].Text = ltFillWitness(event.Options[i].Text, witness)
		}
	}
}

func (q *lostTribe) talkReldo(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ltReldoIDs[event.NpcID] {
		return false
	}
	stage := q.quest.GetStage(event.Player)
	if stage != ltStageFindReldo && stage != ltStageFindBook {
		return false
	}
	q.play(event.Player, event.NpcID, "investigation-talking-to-reldo")
	return true
}

func (q *lostTribe) talkGenerals(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ltGeneralIDs[event.NpcID] ||
		q.quest.GetStage(event.Player) != ltStageFindGenerals {
		return false
	}
	q.play(event.Player, event.NpcID, "investigation-the-goblin-generals")
	return true
}

func ltPanicSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	for i := range steps {
		if steps[i].Type == "condition" {
			return steps[:i]
		}
	}
	return steps
}

func ltEmoteSteps(conditionID string) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		for i := range steps {
			if steps[i].ID == conditionID {
				return steps[i].Steps
			}
		}
		return []definition.DialogueStep{}
	}
}

func (q *lostTribe) talkMistag(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ltMistagIDs[event.NpcID] {
		return false
	}
	p, npcID := event.Player, event.NpcID
	switch stage := q.quest.GetStage(p); {
	case stage == ltStageFindGenerals:
		q.playSelect(p, npcID, "meeting-the-lost-tribe-greetings", ltPanicSteps)
	case stage == ltStageMistag:
		variant := "property-recovery-asking-mistag-about-the-silverware"
		if q.contact(p) < 2 {
			variant = "meeting-the-lost-tribe-talking-to-mistag-after-first-contact"
		}
		q.play(p, npcID, variant)
	case stage == ltStageTreaty || stage == ltStageEscorted:
		variant := "meeting-the-lost-tribe-talking-to-mistag-after-first-contact"
		if p81Has(p, ltPeaceTreatyItemID, 1) {
			variant = "resolving-tensions-delivering-the-treaty"
		}
		q.play(p, npcID, variant)
	default:
		return false
	}
	return true
}

func (q *lostTribe) greetMistag(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	slot, _ := request["slot"].(int)
	if p == nil || (slot != ltEmoteGoblinBow && slot != ltEmoteGoblinSalute) {
		return
	}
	if q.quest.GetStage(p) != ltStageFindGenerals {
		return
	}
	mistag := q.localNpc(p, ltMistagSpawnIDs)
	if mistag == nil ||
		mistag.Location().Distance(p.Location()) > ltMistagEmoteRange {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
		return
	}
	conditionID := ltSaluteConditionID
	if slot == ltEmoteGoblinBow {
		conditionID = ltBowConditionID
	}
	q.playSelect(p, mistag.ID, "meeting-the-lost-tribe-greetings",
		ltEmoteSteps(conditionID))
}

func (q *lostTribe) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !ltMistagIDs[event.NpcID] ||
		!q.quest.IsComplete(event.Player) || event.ItemID != ltBroochItemID {
		return
	}
	p := event.Player
	event.Handled = true
	if q.hasBit(p, ltBitReturnedBrooch) {
		q.play(p, event.NpcID, "standard-dialogue-using-a-brooch-on-him-again")
		return
	}
	if !q.give(p, ltMiningHelmetItemID, 1) {
		return
	}
	p81Delete(p, ltBroochItemID, 1)
	q.setBit(p, ltBitReturnedBrooch)
	q.play(p, event.NpcID, "standard-dialogue-using-the-brooch-on-him")
}

// ---- transcript events ----

var ltRequiredSkills = []struct {
	skill, level int
	label        string
}{
	{game.SkillMining, 17, "Mining"},
	{game.SkillAgility, 13, "Agility"},
	{game.SkillThieving, 13, "Thieving"},
}

var ltRequiredQuests = []struct{ key, name string }{
	{"goblin_diplomacy", "Goblin Diplomacy"},
	{"rune_mysteries", "Rune Mysteries"},
}

func (q *lostTribe) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Hook != ltStartHook || !ltSigmundIDs[event.NPCID] {
		return
	}
	p := event.Player
	if q.quest.GetStage(p) != 0 {
		return
	}
	missingSkills := false
	for _, req := range ltRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			missingSkills = true
		}
	}
	if missingSkills {
		event.End = true
		for _, req := range ltRequiredSkills {
			if p.Skills().MaxLevel(req.skill) < req.level {
				p.SendMessage("You need a " + req.label +
					" level of at least " + itoa(req.level) +
					" to start this quest.")
			}
		}
		return
	}
	missingQuests := false
	for _, req := range ltRequiredQuests {
		if !q.questComplete(p, req.key) {
			missingQuests = true
		}
	}
	if missingQuests {
		event.End = true
		for _, req := range ltRequiredQuests {
			if !q.questComplete(p, req.key) {
				p.SendMessage("You must complete " + req.name +
					" to start this quest.")
			}
		}
		return
	}
	q.quest.SetStage(p, ltStageAskPeople)
	q.pickWitness(p, q.unavailableWitnesses(p))
}

func (q *lostTribe) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case ltDragonSlayerCondID:
		return p81Answer(q.questComplete(p, "dragon_slayer_i"))
	case ltRuneMysteriesCondID:
		return p81Answer(q.questComplete(p, "rune_mysteries"))
	case ltBowConditionID, ltSaluteConditionID:
		return p81Answer(false)
	case ltKeyConditionID:
		return p81Answer(p81Has(p, ltKeyItemID, 1))
	case ltNoKeyConditionID:
		return p81Answer(!p81Has(p, ltKeyItemID, 1))
	case ltNoTreatyConditionID:
		return p81Answer(!p81Has(p, ltPeaceTreatyItemID, 1))
	case ltWatermillCondID:
		return p81Answer(q.questComplete(p, "death_to_the_dorgeshuun"))
	}
	return nil
}

func ltOnPage(pages []game.TranscriptPageRef) bool {
	for _, page := range pages {
		if page.Page == ltPage {
			return true
		}
	}
	return false
}

func (q *lostTribe) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	q.treatyLine(event)
	if !ltOnPage(event.Pages) {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	// Witness naming.
	if ltDonieIDs[npcID] && event.Step.Speaker == "Donie/Gee" {
		if name := q.rt.npcDefinitionName(npcID, p); name != "" {
			event.SpeakerName = &name
		}
	} else if witness := q.witnessOf(p); witness != nil {
		if event.Step.Speaker == "NPC" {
			name, id := witness.name, witness.npcID
			event.SpeakerName = &name
			event.SpeakerID = &id
		}
		if strings.Contains(event.Text, "[NPC]") {
			event.Text = ltFillWitness(event.Text, witness)
			text = event.Text
		}
	}
	stage := q.quest.GetStage(p)
	switch {
	case event.Step.Speaker == "NPC" && stage == ltStageAskPeople &&
		strings.Contains(text, ltWitnessRumourLine):
		event.Before = func() {
			if q.quest.GetStage(p) == ltStageAskPeople {
				q.quest.SetStage(p, ltStageTellDuke)
			}
		}
	case npcID == ltDukeHoracioID && stage == ltStageTellDuke &&
		strings.HasPrefix(text, ltDukePermissionLine):
		event.Before = func() {
			if q.quest.GetStage(p) == ltStageTellDuke {
				q.quest.SetStage(p, ltStageDig)
			}
		}
	case ltGeneralIDs[npcID] && stage == ltStageFindGenerals &&
		text == ltGeneralsWatchLine:
		event.After = func() { q.demonstrateGreetings(p, npcID) }
	case ltMistagSpawnIDs[npcID] && stage == ltStageFindGenerals &&
		strings.HasPrefix(text, ltMistagGreetingLine):
		event.Before = func() {
			if mistag := q.localNpc(p, ltMistagSpawnIDs); mistag != nil {
				mistag.PerformAnimation(ltMistagBowAnim, 0)
			}
		}
	case ltMistagSpawnIDs[npcID] && stage == ltStageFindGenerals &&
		strings.HasPrefix(text, ltMistagContactLine):
		event.Before = func() {
			if q.quest.GetStage(p) != ltStageFindGenerals {
				return
			}
			if q.contact(p) < 1 {
				q.setContact(p, 1)
			}
			q.setBit(p, ltBitGreeted)
			q.quest.SetStage(p, ltStageMistag)
		}
	case event.Step.HasPlayer && strings.HasPrefix(text, ltBookSymbolLine):
		expr := ltBookSymbolExpr
		event.Expression = &expr
	case event.Step.HasPlayer && strings.HasPrefix(text, ltHamMemberLine):
		if _, open := q.openedChest[p]; open {
			event.After = func() { q.closeSigmundChest(p) }
		}
	case npcID == ltDukeHoracioID && stage == ltStageMistag &&
		q.contact(p) < 2 && strings.Contains(text, ltDukeSilverwareLine):
		event.Before = func() {
			if q.quest.GetStage(p) == ltStageMistag && q.contact(p) < 2 {
				q.setContact(p, 2)
			}
		}
	case npcID == ltDukeHoracioID && stage == ltStageShowBrooch &&
		strings.Contains(text, ltDukeReldoLine):
		event.Before = func() {
			if q.quest.GetStage(p) == ltStageShowBrooch {
				q.quest.SetStage(p, ltStageFindReldo)
			}
		}
	case ltReldoIDs[npcID] && stage == ltStageFindReldo &&
		strings.Contains(text, ltReldoBookLine):
		event.Before = func() {
			if q.quest.GetStage(p) == ltStageFindReldo {
				q.quest.SetStage(p, ltStageFindBook)
			}
		}
	}
}

func (q *lostTribe) handleChosenCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil ||
		event.StepID != ltNoTreatyConditionID {
		return
	}
	stage := q.quest.GetStage(event.Player)
	if stage == ltStageTreaty || stage == ltStageEscorted {
		q.give(event.Player, ltPeaceTreatyItemID, 1)
	}
}

func (q *lostTribe) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, stepID := event.Player, event.StepID
	if event.Kind == "message" && ltOnPage(event.Pages) &&
		(stepID == ltTakeBookActionID || stepID == ltEmotesTaughtMsgID ||
			stepID == ltNoChestKeyActionID) {
		event.Box = &game.NpcDialogueBox{Statement: true}
	}
	switch stepID {
	case ltEmotesTaughtMsgID:
		if event.Kind == "message" && ltGeneralIDs[event.NPCID] &&
			q.quest.GetStage(p) == ltStageFindGenerals {
			p81SetFlag(p, ltEmotesTaughtAttr, true)
			if sender := ltSenderOf(p); sender != nil {
				sender.SendVarbit(ltVarbit,
					q.nativeProgress(q.quest.GetStage(p), p))
			}
		}
	case ltTakeBookActionID:
		if !q.hasBit(p, ltBitBookmark) {
			if !q.give(p, ltGoblinSymbolBookID, 1) {
				event.End = true
				return
			}
			q.setBit(p, ltBitBookmark)
		}
	case ltDigActionID:
		if pickaxe, ok := q.digItem[p]; ok {
			delete(q.digItem, p)
			event.Box = &game.NpcDialogueBox{Items: []int{pickaxe}}
		}
	case ltPickpocketActionID:
		if !p81Has(p, ltKeyItemID, 1) && !q.give(p, ltKeyItemID, 1) {
			event.End = true
			return
		}
		event.Box = &game.NpcDialogueBox{Items: []int{ltKeyItemID}}
	case ltRobesFoundActionID:
		if q.ham(p) < 1 {
			free := p81FreeSlots(p)
			if p81Has(p, ltKeyItemID, 1) {
				free++
			}
			if free < len(ltHamRobeSet) {
				p.Inventory().Full()
				event.End = true
				return
			}
			p81Delete(p, ltKeyItemID, 1)
			for _, itemID := range ltHamRobeSet {
				q.give(p, itemID, 1)
			}
			q.setHam(p, 1)
			q.openSigmundChest(p)
		}
		event.Box = &game.NpcDialogueBox{Items: []int{ltHamRobeSet[0]}}
	case ltSilverwareActionID:
		if q.quest.GetStage(p) == ltStageMistag && q.contact(p) >= 2 {
			if !p81Has(p, ltSilverwareItemID, 1) &&
				!q.give(p, ltSilverwareItemID, 1) {
				event.End = true
				return
			}
			q.setHam(p, 2)
			event.Box = &game.NpcDialogueBox{Items: []int{ltSilverwareItemID}}
		}
	case ltTreatySignedID:
		if q.quest.GetStage(p) != ltStageMistag {
			return
		}
		if !p81Has(p, ltSilverwareItemID, 1) {
			event.End = true
			return
		}
		p81Delete(p, ltSilverwareItemID, 1)
		if !p81Has(p, ltPeaceTreatyItemID, 1) &&
			!q.give(p, ltPeaceTreatyItemID, 1) {
			q.give(p, ltSilverwareItemID, 1)
			event.End = true
			return
		}
		q.quest.SetStage(p, ltStageTreaty)
		q.sigmundLeaves(p)
		event.Box = &game.NpcDialogueBox{Items: []int{ltPeaceTreatyItemID}}
	case ltKazgarEscortID:
		if q.quest.GetStage(p) == ltStageTreaty {
			q.quest.SetStage(p, ltStageEscorted)
		}
	case ltCutsceneStartID:
		stage := q.quest.GetStage(p)
		if (stage != ltStageTreaty && stage != ltStageEscorted) ||
			!p81Has(p, ltPeaceTreatyItemID, 1) {
			return
		}
		event.Handled = true
		event.End = true
		q.startTreatyScene(p)
	default:
		if q.treatyAction(event) {
			return
		}
		if stepID == ltBroochHelmetID {
			q.setBit(p, ltBitReturnedBrooch)
		}
	}
}

// ---- symbol book ----

func (q *lostTribe) showSymbolBookSpread(p *game.Player, spread int) {
	sender := ltSenderOf(p)
	if sender == nil {
		return
	}
	for index, layer := range ltSymbolBookSpreads {
		sender.SendInterfaceDisplayState(
			(ltSymbolBookGroup<<16)|layer, index != spread)
	}
	sender.SendInterfaceDisplayState(
		(ltSymbolBookGroup<<16)|ltSymbolBookLeftLy, spread == 0)
	sender.SendInterfaceDisplayState(
		(ltSymbolBookGroup<<16)|ltSymbolBookRightLy,
		spread == len(ltSymbolBookSpreads)-1)
}

func (q *lostTribe) readSymbolBook(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ItemID != ltGoblinSymbolBookID {
		return false
	}
	p := event.Player
	spread := q.bookmark(p)
	q.symbolSpread[p] = spread
	q.showSymbolBookSpread(p, spread)
	if sender := ltSenderOf(p); sender != nil {
		sender.SendInterfaceScriptWithArgs(ltMainModalScript,
			game.ClientScriptInt(-1), game.ClientScriptInt(-1))
		sender.SendInterface(ltSymbolBookGroup)
	}
	return true
}

func (q *lostTribe) turnSymbolBookPage(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	group := event.ButtonID >> 16
	if event.HasGroupID {
		group = event.GroupID
	}
	if group != ltSymbolBookGroup {
		return
	}
	child := event.ButtonID & 0xffff
	if event.HasChildID {
		child = event.ChildID
	}
	if child != ltSymbolBookRight && child != ltSymbolBookLeft {
		return
	}
	p := event.Player
	current, open := q.symbolSpread[p]
	if !open {
		return
	}
	event.Handled = true
	spread := current - 1
	if child == ltSymbolBookRight {
		spread = current + 1
	}
	if spread < 0 || spread >= len(ltSymbolBookSpreads) {
		return
	}
	q.symbolSpread[p] = spread
	q.setBookmark(p, spread)
	stage := q.quest.GetStage(p)
	if spread == len(ltSymbolBookSpreads)-1 &&
		(stage == ltStageFindReldo || stage == ltStageFindBook) {
		q.quest.SetStage(p, ltStageFindGenerals)
		q.symbolFinished[p] = true
	}
	q.showSymbolBookSpread(p, spread)
}

func (q *lostTribe) handleInterfaceClosed(payload any) {
	var p *game.Player
	var interfaceID int
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		p, interfaceID = event.Player, event.InterfaceID
	case *game.InterfaceClosedEvent:
		if event != nil {
			p, interfaceID = event.Player, event.InterfaceID
		}
	default:
		return
	}
	if p == nil {
		return
	}
	if interfaceID == ltDarkWarningGroup {
		delete(q.pendingWarning, p)
		return
	}
	if interfaceID != ltSymbolBookGroup {
		return
	}
	if _, open := q.symbolSpread[p]; !open {
		return
	}
	delete(q.symbolSpread, p)
	if !q.symbolFinished[p] {
		return
	}
	delete(q.symbolFinished, p)
	q.playSelect(p, ltReldoID, "investigation-a-history-of-the-goblin-race",
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if found := ltStepsFrom(steps, ltReadPagesActionID, false); found != nil {
				return found
			}
			return []definition.DialogueStep{}
		})
}

// ---- generals' greetings ----

func (q *lostTribe) demonstrateGreetings(p *game.Player, npcID int) {
	if q.quest.GetStage(p) != ltStageFindGenerals {
		return
	}
	p81SetFlag(p, ltEmotesTaughtAttr, true)
	if sender := ltSenderOf(p); sender != nil {
		sender.SendVarbit(ltVarbit, q.nativeProgress(q.quest.GetStage(p), p))
		sender.SendInterfaceRemoval()
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	queue := p.MovementQueue()
	if queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	q.later(p, 1, func() {
		p.PerformAnimation(ltHumanGoblinDance, ltGoblinEmoteDelay)
		if npc := q.localNpc(p, ltBentnozeIDs); npc != nil {
			npc.PerformAnimation(ltBentnozeDance, 0)
		}
	})
	q.later(p, 5, func() {
		p.PerformAnimation(ltHumanGoblinBow, ltGoblinEmoteDelay)
		if npc := q.localNpc(p, ltWartfaceIDs); npc != nil {
			npc.PerformAnimation(ltWartfaceBow, 0)
		}
	})
	q.later(p, 9, func() {
		if queue != nil {
			queue.SetBlockMovement(false)
		}
		q.playSelect(p, npcID, "investigation-the-goblin-generals",
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if found := ltStepsFrom(steps, ltEmotesTaughtMsgID, true); found != nil {
					return found
				}
				return []definition.DialogueStep{}
			})
	})
}

// ---- Sigmund's chest / leaving ----

func (q *lostTribe) openSigmundChest(p *game.Player) {
	chest, ok := q.pendingChest[p]
	delete(q.pendingChest, p)
	if !ok {
		return
	}
	if sender := ltObjectSenderOf(p); sender != nil {
		sender.SendObject(ltSigmundChestOpenID, chest.X, chest.Y, chest.Z, 10, 0)
	}
	if sender := ltSenderOf(p); sender != nil {
		sender.SendSound(ltChestOpenSound, 0, 0)
	}
	q.openedChest[p] = chest
}

func (q *lostTribe) closeSigmundChest(p *game.Player) {
	chest, ok := q.openedChest[p]
	delete(q.openedChest, p)
	if ok {
		if sender := ltObjectSenderOf(p); sender != nil {
			sender.SendObject(ltSigmundChestID, chest.X, chest.Y, chest.Z, 10, 0)
		}
	}
}

func (q *lostTribe) sigmundLeaves(p *game.Player) {
	sender := ltSenderOf(p)
	if sender != nil {
		sender.SendVarbit(ltVarbitSigmundLeaving, 1)
	}
	q.later(p, 30, func() {
		if sender := ltSenderOf(p); sender != nil {
			sender.SendVarbit(ltVarbitSigmundLeaving, 0)
		}
	})
	castle := q.localNpc(p, map[int]bool{
		ltSigmundCastleSpawnID: true, ltSigmundID: true,
	})
	if castle == nil {
		return
	}
	leaving := p81SpawnOwner(q.api, ltSigmundLeavingID, castle.Location(), p)
	if leaving == nil {
		return
	}
	exit := game.Location{X: 3208, Y: 3221, Z: 0}
	q.later(p, 1, func() {
		if leaving.IsRegistered() && leaving.MovementQueue() != nil {
			leaving.MovementQueue().WalkToTile(exit, nil, nil, false, 0)
		}
	})
	q.later(p, 15, func() {
		if leaving.IsRegistered() {
			q.api.RemoveNpc(leaving)
		}
	})
}

func (q *lostTribe) completeTreaty(p *game.Player) {
	stage := q.quest.GetStage(p)
	if (stage != ltStageTreaty && stage != ltStageEscorted) ||
		!p81Has(p, ltPeaceTreatyItemID, 1) {
		return
	}
	p81Delete(p, ltPeaceTreatyItemID, 1)
	q.quest.Complete(p, CompleteOptions{})
}

// ---- treaty signing scene (Treaty.LostTribe.js) ----

const (
	ltTreatyVariant   = "resolving-tensions-cut-scene-a-meeting-of-leaders"
	ltTreatyTitleID   = "aZkZjG"
	ltTreatyComplete  = "_c-03w"
	ltTreatyMusic     = 410
	ltHumanWalkAnim   = 819
	ltHumanBowAnim    = 858
	ltHumanNoAnim     = 856
	ltHumanLaughAnim  = 861
	ltDukeSceneID     = 5327
	ltUrTagSceneID    = 5326
	ltSigmundSceneID  = 5329
	ltDiningDoorOpen  = 1544
	ltDoorOpenSound   = 81
	ltOpeningFadeAlph = 200
)

func (q *lostTribe) treatyLater(scene *ltTreatyScene, ticks int, fn func()) {
	q.scenes.Later(scene, ticks, func() {
		if q.treaty[scene.player] == scene && scene.player.IsRegistered() {
			fn()
		}
	})
}

func (q *lostTribe) treatyEndAt(scene *ltTreatyScene, dest game.Location) {
	scene.done = true
	q.scenes.End(scene.player, false)
	p81Move(scene.player, dest)
	q.scenes.Fade(scene.player, false)
}

func (q *lostTribe) treatyPlay(scene *ltTreatyScene, after string) {
	var selectFn func([]definition.DialogueStep) []definition.DialogueStep
	if after != "" {
		selectFn = func(steps []definition.DialogueStep) []definition.DialogueStep {
			if found := ltStepsFrom(steps, after, false); found != nil {
				return found
			}
			return []definition.DialogueStep{}
		}
	}
	if !q.rt.startTranscriptSelect(scene.player, ltDukeSceneID, ltPage,
		ltTreatyVariant, scene.duke, selectFn) {
		q.treatyEndAt(scene, scene.origin)
	}
}

func (q *lostTribe) startTreatyScene(p *game.Player) {
	if q.treaty[p] != nil {
		return
	}
	scene := &ltTreatyScene{player: p, origin: p.Location()}
	q.treaty[p] = scene
	q.scenes.Controls(p, true, true)
	q.scenes.FadeWith(p, true, 50, ltOpeningFadeAlph)
	q.treatyLater(scene, 2, func() {
		exit := scene.origin
		at := SourceTile{X: 3207, Y: 3217, Z: 0}
		scene.scene = q.scenes.Open(p, "Lumbridge-Dorgeshuun Treaty",
			[]SceneBounds{{MinX: 3200, MaxX: 3231, MinY: 3208, MaxY: 3239, Z: 0}},
			SceneRules{
				CanAttack: func(attacker, target game.AreaActor, method any) *bool {
					no := false
					return &no
				},
				Process: func(actor game.AreaActor) {
					if actor.AsPlayer() == p && scene.speaking &&
						!q.scenes.ChatOpen(p) {
						q.treatyEndAt(scene, scene.origin)
					}
				},
				MusicTrack: intPtr(ltTreatyMusic),
			},
			OpenOptions{
				Instance: &SceneInstance{SourceChunkX: 400, SourceChunkY: 401, Size: 4},
				At:       &at,
				Exit:     &exit,
			})
		if scene.scene == nil {
			delete(q.treaty, p)
			q.scenes.Controls(p, false, false)
			q.scenes.Fade(p, false)
			return
		}
		face := func(x, y int) *SourceTile { return &SourceTile{X: x, Y: y, Z: 0} }
		scene.duke = q.scenes.Actor(scene.scene, ltDukeSceneID,
			SourceTile{X: 3206, Y: 3223, Z: 0}, face(3206, 3222))
		scene.urTag = q.scenes.Actor(scene.scene, ltUrTagSceneID,
			SourceTile{X: 3207, Y: 3216, Z: 0}, nil)
		scene.mistag = q.scenes.Actor(scene.scene, 5328,
			SourceTile{X: 3207, Y: 3215, Z: 0}, nil)
		scene.sigmund = q.scenes.Actor(scene.scene, ltSigmundSceneID,
			SourceTile{X: 3213, Y: 3222, Z: 0}, face(3212, 3221))
		if scene.duke == nil || scene.urTag == nil ||
			scene.mistag == nil || scene.sigmund == nil {
			q.treatyEndAt(scene, scene.origin)
			return
		}
		q.treatyPlay(scene, "")
		q.treatyLater(scene, 1, func() {
			q.scenes.Camera(p,
				CameraTile{X: 3208, Y: 3226, Height: 300},
				CameraTile{X: 3206, Y: 3222, Height: 100},
				CameraRates{Rate: 232, Rate2: 232})
			q.scenes.Fade(p, false)
		})
	})
}

func (q *lostTribe) treatyWalkPlayer(scene *ltTreatyScene, tile SourceTile, facing SourceTile) {
	q.scenes.Walk(scene.player, tile)
	q.scenes.Face(scene.player, facing)
}

func (q *lostTribe) treatyAction(event *game.NpcDialogueActionEvent) bool {
	p := event.Player
	scene := q.treaty[p]
	if scene == nil || scene.scene == nil || !ltOnPage(event.Pages) {
		return false
	}
	switch event.StepID {
	case ltTreatyTitleID:
		game.SendStatementDialogue(p, event.Text, false)
		q.treatyLater(scene, 4, func() {
			tile := q.scenes.TileFor(scene.scene,
				SourceTile{X: 3207, Y: 3218, Z: 0})
			if sender := ltObjectSenderOf(p); sender != nil {
				sender.SendObject(ltDiningDoorOpen, tile.X, tile.Y, tile.Z, 0, 2)
			}
			if sender := ltSenderOf(p); sender != nil {
				sender.SendSound(ltDoorOpenSound, 0, 0)
			}
			q.treatyWalkPlayer(scene, SourceTile{X: 3207, Y: 3222, Z: 0},
				SourceTile{X: 3206, Y: 3223, Z: 0})
		})
		q.treatyLater(scene, 5, func() {
			if scene.urTag != nil {
				q.scenes.Walk(scene.urTag, SourceTile{X: 3207, Y: 3221, Z: 0})
			}
			if scene.mistag != nil {
				q.scenes.Walk(scene.mistag, SourceTile{X: 3207, Y: 3220, Z: 0})
			}
		})
		q.treatyLater(scene, 10, func() {
			if scene.urTag != nil {
				q.scenes.Walk(scene.urTag, SourceTile{X: 3206, Y: 3221, Z: 0})
			}
			if scene.mistag != nil {
				q.scenes.Face(scene.mistag, SourceTile{X: 3206, Y: 3223, Z: 0})
			}
			scene.speaking = true
			q.treatyPlay(scene, ltTreatyTitleID)
		})
	case ltTreatyComplete:
		scene.speaking = false
		event.End = true
		exitTiles := []SourceTile{
			{X: 3214, Y: 3221, Z: 0}, {X: 3215, Y: 3220, Z: 0},
			{X: 3216, Y: 3220, Z: 0},
		}
		for i, tile := range exitTiles {
			tile := tile
			q.treatyLater(scene, i, func() {
				if scene.sigmund != nil {
					q.scenes.Walk(scene.sigmund, tile)
				}
			})
		}
		q.treatyLater(scene, 4, func() {
			q.scenes.Fade(p, true)
			q.treatyLater(scene, 3, func() {
				q.treatyEndAt(scene, game.Location{X: 3207, Y: 3224, Z: 0})
				q.completeTreaty(p)
			})
		})
	case "HosXce", "NovY-8":
		// The cutaway and the ring are the lines' own
		// camera and the quest's reward.
	default:
		return false
	}
	event.Handled = true
	return true
}

func (q *lostTribe) treatyLine(event *game.NpcDialogueLineEvent) {
	scene := q.treaty[event.Player]
	if scene == nil || !scene.speaking || !ltOnPage(event.Pages) {
		return
	}
	p := scene.player
	speakers := map[string]int{
		"Duke Horacio": ltDukeSceneID,
		"Ur-tag":       ltUrTagSceneID,
		"Sigmund":      ltSigmundSceneID,
	}
	if id, ok := speakers[event.Step.Speaker]; ok {
		event.SpeakerID = &id
	}
	text := event.Text
	switch {
	case event.Step.HasPlayer &&
		strings.HasPrefix(event.Step.PlayerText, "Your grace, I present"):
		event.Before = func() {
			p.PerformAnimation(ltHumanBowAnim, 0)
			q.scenes.Camera(p, CameraTile{X: 3207, Y: 3225, Height: 300},
				CameraTile{X: 3206, Y: 3222, Height: 100},
				CameraRates{Rate: 1, Rate2: 1})
		}
	case strings.HasPrefix(text, "Welcome, Ur-tag"):
		event.Before = func() {
			q.treatyWalkPlayer(scene, SourceTile{X: 3207, Y: 3224, Z: 0},
				SourceTile{X: 3206, Y: 3223, Z: 0})
			if scene.duke != nil {
				scene.duke.PerformAnimation(ltHumanBowAnim, 0)
			}
			if scene.urTag != nil {
				scene.urTag.PerformAnimation(6000, 20)
			}
		}
	case strings.HasPrefix(text, "I assure you"):
		event.Before = func() {
			q.scenes.Camera(p, CameraTile{X: 3210, Y: 3222, Height: 250},
				CameraTile{X: 3206, Y: 3222, Height: 100},
				CameraRates{Rate: 1, Rate2: 1})
		}
	case strings.HasPrefix(text, "No, let it stay"):
		event.Before = func() {
			if scene.duke != nil {
				scene.duke.PerformAnimation(ltHumanNoAnim, 0)
			}
		}
	case strings.Contains(text, "Lumbridge is in your debt"):
		event.Before = func() {
			if scene.duke != nil {
				q.scenes.Face(scene.duke, SourceTile{X: 3207, Y: 3224, Z: 0})
			}
			q.scenes.Camera(p, CameraTile{X: 3213, Y: 3222, Height: 300},
				CameraTile{X: 3206, Y: 3223, Height: 100},
				CameraRates{Rate: 1, Rate2: 2})
		}
	case strings.HasPrefix(text, "I too thank you"):
		event.Before = func() {
			if scene.urTag != nil {
				q.scenes.Walk(scene.urTag, SourceTile{X: 3207, Y: 3223, Z: 0})
			}
		}
	case strings.HasPrefix(text, "These are strange times"):
		event.Before = func() {
			q.scenes.Camera(p, CameraTile{X: 3216, Y: 3221, Height: 300},
				CameraTile{X: 3206, Y: 3223, Height: 100},
				CameraRates{Rate: 1, Rate2: 1})
		}
	case event.Step.Speaker == "Sigmund" &&
		strings.HasPrefix(text, "Soon you will be destroyed"):
		event.Before = func() {
			if scene.sigmund != nil {
				q.scenes.Face(scene.sigmund, SourceTile{X: 3214, Y: 3222, Z: 0})
				scene.sigmund.PerformAnimation(ltHumanLaughAnim, 0)
			}
		}
	}
}

func (q *lostTribe) treatySceneEnded(p *game.Player, logout bool) {
	scene := q.treaty[p]
	if scene == nil {
		return
	}
	delete(q.treaty, p)
	if logout {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	q.scenes.Fade(p, false)
}

// ---- objects and ground items ----

func ltHasLightSource(p *game.Player) bool {
	for id := range ltLightSourceIDs {
		if p81Has(p, id, 1) {
			return true
		}
	}
	if p.Equipment() != nil {
		for _, item := range p.Equipment().GetValidItems() {
			if ltLightSourceIDs[item.ID()] || ltEquippedLightIDs[item.ID()] {
				return true
			}
		}
	}
	return false
}

func (q *lostTribe) cellarCross(p *game.Player, fromX int) {
	queue := p.MovementQueue()
	if queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	p.SendMessage("You squeeze through the hole.")
	face := game.Location{X: ltCellarFaceX, Y: ltCellarWallY, Z: 0}
	p.SetPositionToFace(&face)
	q.later(p, 1, func() { p.PerformAnimation(ltSqueezeAnim, 0) })
	q.later(p, 2, func() {
		if queue != nil {
			queue.SetBlockMovement(false)
		}
		destX := ltCellarOuterX
		if fromX == ltCellarOuterX {
			destX = ltCellarInnerX
		}
		p81Move(p, game.Location{X: destX, Y: ltCellarWallY, Z: 0})
		p.PerformAnimation(ltUnsqueezeAnim, 0)
	})
}

func (q *lostTribe) cellarWarn(p *game.Player, fromX int) {
	shown := p81Attr(p, ltDarkWarningsAttr) + 1
	if shown > ltDarkWarningMax {
		shown = ltDarkWarningMax
	}
	p.SetAttribute(ltDarkWarningsAttr, shown)
	q.pendingWarning[p] = fromX
	if sender := ltSenderOf(p); sender != nil {
		sender.SendVarbit(ltDarkWarningVarbit, shown)
		sender.SendInterfaceScriptWithArgs(ltMainModalScript,
			game.ClientScriptInt(-1), game.ClientScriptInt(-1))
		sender.SendInterface(ltDarkWarningGroup)
	}
}

func (q *lostTribe) cellarSqueeze(p *game.Player, loc game.Location) bool {
	if loc.Y != ltCellarWallY ||
		(loc.X != ltCellarOuterX && loc.X != ltCellarInnerX) {
		return false
	}
	if loc.X == ltCellarOuterX && !ltHasLightSource(p) {
		q.cellarWarn(p, loc.X)
	} else {
		q.cellarCross(p, loc.X)
	}
	return true
}

func (q *lostTribe) warningClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	group := event.ButtonID >> 16
	if event.HasGroupID {
		group = event.GroupID
	}
	if group != ltDarkWarningGroup {
		return
	}
	child := event.ButtonID & 0xffff
	if event.HasChildID {
		child = event.ChildID
	}
	if child != ltDarkWarningYes && child != ltDarkWarningNo &&
		child != ltDarkWarningClose {
		return
	}
	p := event.Player
	fromX, pending := q.pendingWarning[p]
	if !pending {
		return
	}
	event.Handled = true
	delete(q.pendingWarning, p)
	if sender := ltSenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	if child == ltDarkWarningYes {
		q.cellarCross(p, fromX)
	}
}

func (q *lostTribe) digRubble(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	isPickaxe := ltPickaxeIDs[event.ItemID] ||
		strings.Contains(strings.ToLower(p.ItemName(event.ItemID)), "pickaxe")
	if !isPickaxe {
		return
	}
	loc := event.Location
	if loc.Y != ltCellarWallY ||
		(loc.X != ltCellarOuterX && loc.X != ltCellarInnerX) {
		return
	}
	// The resolved multi-loc is the rubble (6903); the
	// wall ids 6898/6899 resolve to it at stage 3.
	if event.ObjectID != ltRubbleID && event.ObjectID != 6898 &&
		event.ObjectID != 6899 {
		return
	}
	if q.quest.GetStage(p) != ltStageDig {
		return
	}
	event.Handled = true
	if p.Skills().CurrentLevel(game.SkillMining) < 17 {
		p.SendMessage("You need a Mining level of at least 17 to dig through the rubble.")
		return
	}
	queue := p.MovementQueue()
	if queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	face := game.Location{X: loc.X, Y: loc.Y, Z: 0}
	p.SetPositionToFace(&face)
	request := &mining.BestPickaxeRequest{Player: p}
	q.rt.emitEvent("mining:best-pickaxe", request)
	if request.Pickaxe != nil && request.Pickaxe.Animation > 0 {
		p.PerformAnimation(request.Pickaxe.Animation, 0)
	}
	itemID := event.ItemID
	q.later(p, ltDigTicks, func() {
		if queue != nil {
			queue.SetBlockMovement(false)
		}
		if q.quest.GetStage(p) != ltStageDig {
			return
		}
		p.PerformAnimation(-1, 0)
		q.quest.SetStage(p, ltStageFindBrooch)
		q.digItem[p] = itemID
		q.play(p, ltSigmundID, "a-hole-in-the-wall-opening-the-tunnel")
		q.ensureBrooch(p)
	})
}

func (q *lostTribe) searchSigmundChest(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if q.ham(p) >= 1 {
		p.SendMessage("You have already searched this chest.")
		return
	}
	q.pendingChest[p] = event.Location
	q.play(p, ltSigmundID, "property-recovery-opening-sigmund-s-chest")
}

func (q *lostTribe) searchGoblinBookcase(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	stage := q.quest.GetStage(p)
	event.Handled = true
	if (stage != ltStageFindReldo && stage != ltStageFindBook) ||
		q.hasBit(p, ltBitBookmark) {
		p.SendMessage("You search the bookcase...")
		q.later(p, ltBookcaseEmptyTicks, func() {
			p.SendMessage("You find nothing of interest.")
		})
		return
	}
	q.playSelect(p, ltReldoID, "investigation-a-history-of-the-goblin-race",
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for i := range steps {
				if steps[i].ID == ltTakeBookActionID {
					return steps[:i+1]
				}
			}
			return steps
		})
}

func (q *lostTribe) bankHas(p *game.Player, itemID int) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

func (q *lostTribe) searchHamCrate(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if q.ham(p) >= 2 && (p81Has(p, ltSilverwareItemID, 1) ||
		q.bankHas(p, ltSilverwareItemID) ||
		q.quest.GetStage(p) != ltStageMistag) {
		event.Handled = true
		p.SendMessage("You search the crate but find nothing.")
		return
	}
	if q.quest.GetStage(p) != ltStageMistag || q.contact(p) < 2 {
		return
	}
	event.Handled = true
	q.play(p, ltSigmundID, "property-recovery-searching-the-h-a-m-hideout")
}

func (q *lostTribe) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, loc := event.Player, event.Location
	id := event.ObjectID
	if event.Definition != nil {
		id = event.Definition.ID()
	}
	switch {
	case id == ltHoleID && loc.Y == ltCellarWallY &&
		(loc.X == ltCellarOuterX || loc.X == ltCellarInnerX):
		event.Handled = q.cellarSqueeze(p, loc)
	case id == ltDeepHoleID && loc.X == 3224 && loc.Y == 9601:
		event.Handled = true
		if !q.hasBit(p, ltBitHole2) {
			q.setBit(p, ltBitHole2)
		}
		ltStepThroughY(p, loc)
	case id == ltSigmundChestID && loc.Z == 1 &&
		((loc.X == 3209 && loc.Y == 3217) || (loc.X == 3211 && loc.Y == 3212)):
		q.searchSigmundChest(event)
	case id == ltLibraryBookcaseID && loc.X == 3207 && loc.Y == 3496 && loc.Z == 0:
		q.searchGoblinBookcase(event)
	case id == ltHamCrateID && loc.X == 3152 && loc.Y == 9645 && loc.Z == 0:
		q.searchHamCrate(event)
	case event.ObjectID == ltHamTrapdoorClosedID &&
		loc.X == 3118 && loc.Y == 3244 && loc.Z == 0:
		event.Handled = true
		if manager := q.api.GetObjectManager(); manager != nil && event.Object != nil {
			manager.Deregister(event.Object, true)
			manager.Register(game.NewGameObject(ltHamTrapdoorOpenID,
				game.Location{X: 3118, Y: 3244, Z: 0}, 10, 0, nil), true)
		}
		p81Move(p, game.Location{X: 3119, Y: 9643, Z: 0})
	case id == ltHamTrapdoorOpenID && loc.X == 3118 && loc.Y == 3244 && loc.Z == 0:
		event.Handled = true
		p81Move(p, game.Location{X: 3119, Y: 9643, Z: 0})
	case event.ObjectID == ltHamLadderID &&
		loc.X == 3118 && loc.Y == 9643 && loc.Z == 0:
		event.Handled = true
		p81Move(p, game.Location{X: 3119, Y: 3244, Z: 0})
	}
}

func (q *lostTribe) handleGroundItemPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil ||
		event.GroundItemID != ltBroochItemID {
		return
	}
	if q.quest.GetStage(event.Player) == ltStageFindBrooch {
		q.quest.SetStage(event.Player, ltStageShowBrooch)
	}
}

func (q *lostTribe) handleLogin(p *game.Player) {
	if p == nil {
		return
	}
	q.refreshSideVarbits(p)
	q.ensureBrooch(p)
	q.rt.refreshQuestList(p, false)
	if shown := p81Attr(p, ltDarkWarningsAttr); shown > 0 {
		if sender := ltSenderOf(p); sender != nil {
			sender.SendVarbit(ltDarkWarningVarbit, shown)
		}
	}
}

// ---- journal and rewards ----

func (q *lostTribe) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ltStageComplete:
		return []string{
			"<str>I investigated the collapsed wall in the Lumbridge</str>",
			"<str>cellar and met the Dorgeshuun, a lost goblin tribe.</str>",
			"<str>I cleared Sigmund, exposed his H.A.M. plot and returned</str>",
			"<str>the silverware, so the Duke made peace with them.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ltStageTreaty:
		return []string{
			"The Duke has signed a peace treaty with the Dorgeshuun.",
			"",
			"I should take the <col=800000>peace treaty</col> to",
			"<col=800000>Mistag</col> in the Dorgeshuun mine (follow",
			"<col=800000>Kazgar</col> through the tunnel).",
		}
	case stage == ltStageMistag:
		lines := []string{
			"I have made contact with the cave goblins; the Duke says",
			"the <col=800000>Lumbridge silverware</col> is missing.",
		}
		switch q.ham(p) {
		case 0:
			lines = append(lines, "",
				"I should pickpocket <col=800000>Sigmund</col> for a key and",
				"search his chest in the spinning wheel room.")
		case 1:
			lines = append(lines, "",
				"Sigmund is a <col=800000>H.A.M.</col> member! I should search",
				"the crate in the <col=800000>H.A.M. hideout</col> west of",
				"Lumbridge Castle for the silverware.")
		default:
			lines = append(lines, "",
				"I found the silverware in the H.A.M. hideout. I should",
				"return it to <col=800000>Duke Horacio</col>.")
		}
		return lines
	case stage >= ltStageFindGenerals:
		return []string{
			"I have identified the brooch as the symbol of the",
			"<col=800000>Dorgeshuun</col>.",
			"",
			"I should ask the <col=800000>goblin generals</col> in the",
			"Goblin Village about the lost tribe.",
		}
	case stage == ltStageFindBook:
		return []string{
			"The symbol on the brooch belongs to an ancient goblin",
			"tribe. <col=800000>Reldo</col> said there is a book about",
			"them in the <col=800000>Varrock Palace library</col>.",
			"",
			"I should search the bookcases on the west wall.",
		}
	case stage == ltStageFindReldo:
		return []string{
			"I showed the brooch to <col=800000>Duke Horacio</col>.",
			"",
			"He asked me to take it to <col=800000>Reldo</col>, the",
			"librarian in <col=800000>Varrock Palace</col>.",
		}
	case stage == ltStageShowBrooch:
		return []string{
			"I found a strange <col=800000>brooch</col> in the tunnel",
			"beyond the castle cellar.",
			"",
			"I should show it to <col=800000>Duke Horacio</col>.",
		}
	case stage == ltStageFindBrooch:
		return []string{
			"The <col=800000>Duke</col> let me investigate the cellar.",
			"I dug through the rubble and found a tunnel.",
			"",
			"I should look for whatever was dropped in the cave.",
		}
	case stage == ltStageDig:
		return []string{
			"The <col=800000>Duke</col> let me investigate the cellar.",
			"",
			"I should use a <col=800000>pickaxe</col> on the rubble in the",
			"castle cellar and climb through the hole.",
		}
	case stage == ltStageTellDuke:
		witness := "the witness"
		if found := q.witnessOf(p); found != nil {
			witness = found.name
		}
		return []string{
			"<col=800000>" + witness + "</col> saw a goblin-like creature in",
			"the cellar, with big bulging eyes and a lit helmet.",
			"",
			"I should tell <col=800000>Duke Horacio</col> what " + witness + " saw.",
		}
	case stage == ltStageAskPeople:
		return []string{
			"I spoke to <col=800000>Sigmund</col>, the Duke's adviser.",
			"Part of the castle cellar wall collapsed and he thinks",
			"monsters are to blame.",
			"",
			"I should ask people around Lumbridge if they saw anything.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Sigmund</col>",
		"in <col=800000>Lumbridge Castle</col>.",
		"",
		"Requirements: <col=800000>Goblin Diplomacy</col> and",
		"<col=800000>Rune Mysteries</col>, 17 Mining, 13 Agility and",
		"13 Thieving.",
		"I will need a pickaxe and a light source.",
	}
}

func (q *lostTribe) grantReward(p *game.Player, quest *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillMining, ltRewardMiningXP)
	}
}

func registerLostTribe(rt *runtime, api *plugins.Api) *lostTribe {
	q := &lostTribe{
		rt: rt, api: api,
		random:         rand.Float64,
		symbolSpread:   map[*game.Player]int{},
		symbolFinished: map[*game.Player]bool{},
		openedChest:    map[*game.Player]game.Location{},
		pendingChest:   map[*game.Player]game.Location{},
		digItem:        map[*game.Player]int{},
		pendingWarning: map[*game.Player]int{},
		treaty:         map[*game.Player]*ltTreatyScene{},
	}
	q.scenes = NewQuestScenes(api, SceneOptions{
		RecoveryAttribute: "lost-tribe:treaty-scene-exit",
		OnEnd: func(player *game.Player, scene *Scene, logout bool) {
			q.treatySceneEnded(player, logout)
		},
	})
	api.PersistAttribute(ltEmotesTaughtAttr, false)
	api.PersistAttribute(ltBitsAttr, 0)
	api.PersistAttribute(ltHamAttr, 0)
	api.PersistAttribute(ltContactAttr, 0)
	api.PersistAttribute(ltBookmarkAttr, 0)
	api.PersistAttribute(ltWitnessAttr, 0)
	api.PersistAttribute(ltDarkWarningsAttr, 0)
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "the_lost_tribe",
		Name:            "The Lost Tribe",
		VarbitID:        ltVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(ltStageAskPeople),
		CompletionValue: intPtr(ltStageComplete),
		VarbitValue: func(stage int, p *game.Player) int {
			return q.nativeProgress(stage, p)
		},
		QuestPoints: 1,
		XPRewards: []XPReward{
			{SkillID: game.SkillMining, Amount: ltRewardMiningXP, Label: "Mining"},
		},
		RewardItemID:    intPtr(ltRingOfLifeItemID),
		RewardItemLabel: "A ring of life",
		OtherRewards: []string{
			"The ability to use the Goblin Bow and Goblin Salute emotes",
			"Access to the Dorgesh-Kaan mine and Nardok's Bone Weapons",
		},
		BuildJournal: q.journal,
		OnReward:     q.grantReward,
	})
	talk := func(handler func(*plugins.NpcInteractionEvent) bool) map[string]plugins.NpcInteractionHandler {
		return map[string]plugins.NpcInteractionHandler{"Talk-to": handler}
	}
	api.OnNpcInteraction("Sigmund", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkSigmund, "Pickpocket": q.pickpocketSigmund,
	})
	api.OnNpcInteraction("Duke Horacio", talk(q.talkDuke))
	api.OnNpcsInteraction([]string{"Cook", "Hans", "Bob", "Father Aereck"},
		talk(q.talkWitnessCandidate))
	api.OnNpcsInteraction([]string{"Donie", "Gee"}, talk(q.talkDonieOrGee))
	api.OnNpcInteraction("Reldo", talk(q.talkReldo))
	api.OnNpcInteraction("General Bentnoze", talk(q.talkGenerals))
	api.OnNpcInteraction("General Wartface", talk(q.talkGenerals))
	api.OnNpcInteraction("Mistag", talk(q.talkMistag))
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	api.OnItemActionNamed("Goblin symbol book",
		map[string]plugins.ItemActionHandler{"Read": q.readSymbolBook}, nil)
	api.OnInterfaceActionClick(q.turnSymbolBookPage)
	api.OnInterfaceActionClick(q.warningClick)
	api.OnCustomEvent("interface:closed", q.handleInterfaceClosed)
	api.OnCustomEvent("player:emote", q.greetMistag)
	api.OnCustomEvent("npc-dialogue:choice", q.answerWitnessQuestion)
	api.OnCustomEvent("npc-dialogue:menu", q.nameWitnessInMenu)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:condition", q.handleChosenCondition)
	api.OnCustomEvent("npc-dialogue:line", q.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleDialogueAction)
	api.OnObjectInteraction(q.handleObjectInteraction)
	noted := false
	api.OnItemOnObject(q.digRubble, &plugins.ItemUseFilter{Noted: &noted})
	api.OnGroundItemPickup(q.handleGroundItemPickup)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			q.handleLogin(event.Player)
		}
	})
	rt.lostTribe = q
	return q
}
