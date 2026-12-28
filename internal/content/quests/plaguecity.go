package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Shared helpers for the phase-85 batch-3 quests (Nature
// Spirit, Plague City, Biohazard): cross-quest state queries
// through the runtime answerers, statement/item boxes, the
// captured-sound send and worn-item reads.

// questCompleteVia asks quest:is-complete; unregistered
// quests answer false, as upstream.
func questCompleteVia(api *plugins.Api, p *game.Player, key string) bool {
	if api == nil || p == nil {
		return false
	}
	request := &game.QuestStateRequest{Player: p, Key: key}
	api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

func questStartedVia(api *plugins.Api, p *game.Player, key string) bool {
	if api == nil || p == nil {
		return false
	}
	request := &game.QuestStateRequest{Player: p, Key: key}
	api.EmitCustomEvent("quest:is-started", request)
	return request.Started
}

func questStageVia(api *plugins.Api, p *game.Player, key string) int {
	if api == nil || p == nil {
		return 0
	}
	request := &game.QuestStageRequest{Player: p, Key: key}
	api.EmitCustomEvent("quest:get-stage", request)
	return request.Stage
}

// statementBoxOf plays a statement dialogue box.
func statementBoxOf(p *game.Player, text string) {
	p85Play(p, []p85Step{p85Statement(text)})
}

// itemBoxOf plays an item statement box.
func itemBoxOf(p *game.Player, itemID int, text string) {
	p85Play(p, []p85Step{p85ItemStatement(itemID, text)})
}

// questSound sends a captured sound direct to the player
// (Sounds.sendSound with Sound(id, 1, 0, 0)).
func questSound(p *game.Player, soundID int) {
	game.SendSound(p, game.NewSound(soundID, 1, 0, 0))
}

func wornItemID(p *game.Player, slot int) int {
	if p == nil || p.Equipment() == nil {
		return 0
	}
	return p.Equipment().ItemAt(slot).ID()
}

// dialoguePagesHas reports whether a dialogue event's pages
// include the named transcript page (and variant, when
// given).
func dialoguePagesHas(pages []game.TranscriptPageRef, page, variant string) bool {
	for _, ref := range pages {
		if ref.Page != page {
			continue
		}
		if variant == "" {
			return true
		}
		for _, v := range ref.Variants {
			if v == variant {
				return true
			}
		}
	}
	return false
}

func conditionPagesHas(pages []plugins.NpcDialoguePage, page string) bool {
	for _, ref := range pages {
		if ref.Page == page {
			return true
		}
	}
	return false
}

// Plague City (PlagueCity.Quest.js, 1,225 lines, members).
// The words come from the "Plague City" transcript page.
// Edmond, Alrena, Jethick, the Rehnison family, Milli, the
// Clerk, Bravek and Elena are all indexed, so this plugin
// selects the variant by stage, answers the prose
// conditions, completes the quest through Edmond's own
// action and mixes the hangover cure from the transcript's
// item recipes.
//
// Stages (varp 165): 1 find dwellberries, 2 gas mask, 3
// soften the mud, 4-7 one to four buckets of water, 8
// tunnel open, 9 rope tied, 10 pipe open, 20 shown picture,
// 21 returned book, 22 spoke to the Rehnisons, 23 spoke to
// Milli, 24 need clearance, 25 clerk permission, 26
// hangover cure, 27 cured Bravek (warrant), 28 freed Elena,
// 29 complete, 30 read scroll. 1 quest point, 2,425 Mining
// XP, the Ardougne teleport scroll.
//
// The Plague City doors are Doors pass-through gates; this
// plugin decides who may open them (door:toggle). The grill
// pull plays in an instance copy of the sewer (QuestScenes),
// and the gas mask stays on in West Ardougne until Biohazard
// starts and its own rule takes over.

const (
	plaguePage            = "Plague City"
	plagueVarp            = 165
	plagueStageBerries    = 1
	plagueStageGasMask    = 2
	plagueStageSoften     = 3
	plagueStageWater4     = 7
	plagueStageTunnel     = 8
	plagueStageRope       = 9
	plagueStagePipe       = 10
	plagueStagePicture    = 20
	plagueStageBook       = 21
	plagueStageRehnisons  = 22
	plagueStageMilli      = 23
	plagueStageClearance  = 24
	plagueStageClerk      = 25
	plagueStageCure       = 26
	plagueStageWarrant    = 27
	plagueStageFreed      = 28
	plagueStageComplete   = 29
	plagueStageScroll     = 30
	plagueStartHook       = "quest:plague-city:start"
	plagueCompleteAction  = "aGVmkR"
	plaguePullGrillAction = "oCU2uO"

	plagueGrillCheckedAttr = "plague-city:grill-checked"
	plagueKeyAskedAttr     = "plague-city:key-asked"
	plagueCureGivenAttr    = "plague-city:cure-given"
	plagueSceneExitAttr    = "plague-city:scene-exit"

	varbitEdmondUpTop  = 1783
	varbitElenaAtHome  = 1784
	varbitDugHole      = 1785
	varbitCheckedGrill = 1786
	varbitPipe         = 1787
	varbitKeyAsked     = 9103
)

const (
	edmondNPCID        = 4256
	tedRehnisonNPCID   = 4263
	marthaRehnisonID   = 4264
	milliRehnisonNPCID = 4266
	plagueMournerNPCID = 8975
	alrenaMixingNPCID  = 4251
	alrenaMaskNPCID    = 4250
	bravekDrinkingID   = 4253
	mournerNPCID       = 8771

	dwellberriesItemID   = 2126
	gasMaskItemID        = 1506
	hangoverCureItemID   = 1504
	warrantItemID        = 1503
	ardougneScrollItemID = 1505
	chocolateDustItemID  = 1975
	chocolateyMilkItemID = 1977
	snapeGrassItemID     = 231
	pictureItemID        = 1510
	plagueBookItemID     = 1509
	scruffyNoteItemID    = 1508
	smallKeyItemID       = 1507
	mudMultilocID        = 2532
	grillMultilocID      = 11422
	plagueHouseDoorID    = 37321
	elenaGateObjectID    = 2526
	bravekDoorObjectID   = 2528
	rehnisonDoorObjectID = 2537
	plagueCupboardShutID = 2524
	plagueCupboardOpenID = 2525
	plagueBarrelObjectID = 2530
	pipeObjectID         = 2542
	manholeShutObjectID  = 2543
	manholeOpenObjectID  = 2544
	manholeCoverObjectID = 2545
	mudPileObjectID      = 2533
	rehnisonStairsUpID   = 2539
	rehnisonStairsDownID = 2540
	spookyStairsID       = 2522
	spookyStairs2ID      = 2523
	hangingRopeObjectID  = 11416
	straightRopeObjectID = 11412
	straightRopeEndID    = 11414
)

var (
	alrenaNPCIDs       = map[int]bool{4249: true, 4250: true, 4251: true}
	bravekNPCIDs       = map[int]bool{4252: true, 4253: true}
	clerkNPCIDs        = map[int]bool{4255: true, 8968: true}
	plagueElenaNPCIDs  = map[int]bool{1102: true, 4257: true}
	elenaCellNPCIDs    = map[int]bool{6206: true, 4257: true}
	jethickNPCIDs      = map[int]bool{8806: true, 8839: true, 8974: true}
	plagueMournerIDs   = map[int]bool{7382: true, 8975: true}
	plagueMudPatchIDs  = map[int]bool{2532: true, 2531: true, 11418: true, 11417: true}
	plagueGrillIDs     = map[int]bool{11422: true, 11423: true}
	completionTakenIDs = []int{warrantItemID, smallKeyItemID, scruffyNoteItemID, pictureItemID}
)

const (
	pourWaterAnim      = 2283
	wateringSound      = 2446
	digAnim            = 830
	digSound           = 1470
	pullPipeAnim       = 3192
	grillLockedSound   = 72
	ropeTieAnim        = 3191
	ropeAttachSound    = 1731
	liftPullAnim       = 3187
	hangingRopeAnim    = 3189
	straightRopeAnim   = 3188
	pullGrillSound     = 1730
	pipeSqueezeAnim    = 3195
	squeezeSound       = 2489
	manholeOpenSound   = 75
	manholeClimbAnim   = 827
	mudPileClimbAnim   = 828
	milliCryAnim       = 12039
	plagueLockedSound  = 2402
	keepMaskOnMessage  = "You should leave your gas mask on while you're in West Ardougne."
	elenaLockedVariant = "freeing-elena-attempting-to-open-the-basement-door-of-the-plague-house-without-the-key"
	warrantDoorVariant = "freeing-elena-attempting-to-enter-the-plague-house-with-the-warrant"
	warrantMournerVar  = "freeing-elena-talking-to-mourners-outside-the-plague-house-while-holding-the-warrant"
)

var (
	plagueSewerLanding   = game.Location{X: 2518, Y: 9759, Z: 0}
	plagueMudPileTop     = game.Location{X: 2566, Y: 3331, Z: 0}
	plaguePipeFoot       = game.Location{X: 2514, Y: 9739, Z: 0}
	plaguePipeInside     = game.Location{X: 2514, Y: 9736, Z: 0}
	plagueManholeExit    = game.Location{X: 2529, Y: 3304, Z: 0}
	plagueManholeLanding = game.Location{X: 2514, Y: 9739, Z: 0}
	plagueManholeTile    = game.Location{X: 2529, Y: 3303, Z: 0}
	plagueRehnisonUp     = game.Location{X: 2527, Y: 3331, Z: 1}
	plagueRehnisonDown   = game.Location{X: 2527, Y: 3331, Z: 0}
	plagueBasement       = game.Location{X: 2537, Y: 9670, Z: 0}
	plagueHouseGround    = game.Location{X: 2536, Y: 3271, Z: 0}
	plagueFrontDoor      = game.Location{X: 2540, Y: 3273, Z: 0}
	plagueGrillAt        = SourceTile{X: 2514, Y: 9740, Z: 0}
)

// West Ardougne, where the gas mask stays on.
var plagueWestArdougne = [][4]int{{2433, 2557, 3264, 3318}, {2433, 2540, 3319, 3340}}

// Message steps shown in an item box, with the item named.
var plagueItemBoxes = map[string]int{
	"JytUi6": dwellberriesItemID,
	"Br9tOd": gasMaskItemID,
	"k0c15m": pictureItemID,
	"_dk_wV": plagueBookItemID,
	"zQse1w": plagueBookItemID,
	"nxSgWb": scruffyNoteItemID,
	"sY8emd": scruffyNoteItemID,
	"Z2OftI": hangoverCureItemID,
	"Pn2ogc": warrantItemID,
}

var plagueStatementBoxes = map[string]bool{
	"GOZhMg": true, "LILHam": true, "X74Wy9": true,
	"uflJGj": true, "0kLoiV": true, "Gtrtgc": true,
}

var plagueBlackCrossSteps = map[string]bool{"LILHam": true, "X74Wy9": true}

type plagueCity struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	pendingDoors map[*game.Player]plugins.GameObject
	digging      map[*game.Player]bool
}

func plagueAt(loc game.Location, x, y, z int) bool {
	return loc.X == x && loc.Y == y && loc.Z == z
}

func (q *plagueCity) later(p *game.Player, ticks int, fn func()) {
	scheduleLater(q.rt, ticks, fn)
}

func (q *plagueCity) bottomlessCure(p *game.Player) bool {
	request := map[string]any{"player": p, "type": hangoverCureItemID, "holds": false}
	q.rt.emitEvent("bottomless-milk:holds", request)
	holds, _ := request["holds"].(bool)
	return holds
}

func (q *plagueCity) hasCure(p *game.Player) bool {
	return p81Has(p, hangoverCureItemID, 1) || q.bottomlessCure(p)
}

func plagueWearingGasMask(p *game.Player) bool {
	return wornItemID(p, game.HeadSlot) == gasMaskItemID
}

func plagueInWestArdougne(loc game.Location) bool {
	if loc.Z != 0 {
		return false
	}
	for _, box := range plagueWestArdougne {
		if loc.X >= box[0] && loc.X <= box[1] && loc.Y >= box[2] && loc.Y <= box[3] {
			return true
		}
	}
	return false
}

// ---- journal / reward ----

func plagueJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	if stage == 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Edmond</col>",
			"behind his house in <col=800000>East Ardougne</col>.",
			"",
			"There are no requirements for this quest.",
		}
	}
	lines := []string{"<str>Edmond asked me to find his missing daughter Elena.</str>", ""}
	switch {
	case stage == plagueStageBerries:
		lines = append(lines, "I need <col=800000>dwellberries</col> so Alrena can make a gas mask.")
	case stage == plagueStageGasMask:
		lines = append(lines, "<str>Alrena made me a gas mask.</str>", "I should speak to <col=800000>Edmond</col>.")
	case stage >= plagueStageSoften && stage < plagueStageWater4:
		lines = append(lines, "I must pour four <col=800000>buckets of water</col> onto the mud patch.")
	case stage == plagueStageWater4:
		lines = append(lines, "The soil is soft. I should use a <col=800000>spade</col> on it.")
	case stage == plagueStageTunnel:
		lines = append(lines, "I reached the sewers. The pipe grill needs a <col=800000>rope</col>.")
	case stage == plagueStageRope:
		lines = append(lines, "The rope is tied. I need <col=800000>Edmond</col> to help pull the grill away.")
	case stage == plagueStagePipe:
		lines = append(lines, "I should wear my gas mask, enter West Ardougne, and find <col=800000>Jethick</col>.")
	case stage == plagueStagePicture:
		lines = append(lines, "Jethick gave me a book to return to the <col=800000>Rehnison family</col>.")
	case stage == plagueStageBook:
		lines = append(lines, "I should ask <col=800000>Ted or Martha Rehnison</col> about Elena.")
	case stage == plagueStageRehnisons:
		lines = append(lines, "Their daughter <col=800000>Milli</col> saw what happened. She is upstairs.")
	case stage == plagueStageMilli:
		lines = append(lines, "I should investigate the plague house in southern West Ardougne.")
	case stage == plagueStageClearance:
		lines = append(lines, "I need clearance from <col=800000>Bravek</col> to enter the plague house.")
	case stage == plagueStageClerk:
		lines = append(lines, "The clerk has let me in to see <col=800000>Bravek</col>.")
	case stage == plagueStageCure:
		lines = append(lines, "Bravek needs a <col=800000>hangover cure</col> before he can help me.")
	case stage == plagueStageWarrant:
		lines = append(lines, "I have a warrant. I must enter the plague house and free Elena.")
	case stage == plagueStageFreed:
		lines = append(lines, "<str>I freed Elena.</str>", "I should return to <col=800000>Edmond</col>.")
	case stage >= plagueStageComplete:
		lines = append(lines, "<str>Edmond rewarded me for rescuing Elena.</str>")
		if stage >= plagueStageScroll {
			lines = append(lines, "<str>I learned the Ardougne Teleport spell.</str>")
		} else {
			lines = append(lines, "I should read Edmond's magic scroll.")
		}
		lines = append(lines, "", "<col=ff0000>QUEST COMPLETE!</col>")
	}
	return lines
}

func plagueReward(p *game.Player, quest *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillMining, 2425)
	}
	for _, itemID := range completionTakenIDs {
		if amount := p.Inventory().GetAmount(itemID); amount > 0 {
			p.Inventory().DeleteNumber(itemID, amount)
		}
	}
}

// ---- dialogue variants ----

func (q *plagueCity) edmondVariant(stage int, p *game.Player) string {
	switch {
	case stage >= plagueStageScroll ||
		(stage >= plagueStageComplete && p81Has(p, ardougneScrollItemID, 1)):
		return "standard-dialogue-after-plague-city"
	case stage >= plagueStageComplete:
		return "after-freeing-elena-edmond-talking-to-edmond-again-before-using-the-ardougne-teleport-scroll"
	case stage >= plagueStageFreed:
		return "after-freeing-elena-edmond"
	case stage >= plagueStagePipe:
		return "entering-west-ardougne-talking-to-edmond-after-unlocking-west-ardougne"
	case stage == plagueStageRope:
		return "starting-the-quest-talking-to-edmond-after-tying-the-rope-to-the-grill-on-the-pipe"
	case stage == plagueStageTunnel:
		return "starting-the-quest-talking-to-edmond-in-the-tunnel"
	case stage == plagueStageWater4:
		return "starting-the-quest-talking-to-edmond-after-pouring-four-buckets-of-water-on-the-mud-patch"
	case stage == 6:
		return "starting-the-quest-talking-to-edmond-after-pouring-three-buckets-of-water-on-the-mud-patch"
	case stage == 5:
		return "starting-the-quest-talking-to-edmond-after-pouring-two-buckets-of-water-on-the-mud-patch"
	case stage == 4:
		return "starting-the-quest-talking-to-edmond-after-pouring-one-bucket-of-water-on-the-mud-patch"
	case stage == plagueStageSoften:
		return "starting-the-quest-talking-to-edmond-before-pouring-water-on-the-mud-patch"
	case stage == plagueStageGasMask:
		return "starting-the-quest-talking-to-edmond-after-getting-the-gas-mask"
	case stage == plagueStageBerries:
		return "starting-the-quest-talking-to-edmond-before-getting-dwellberries"
	default:
		return "starting-the-quest-talking-to-edmond"
	}
}

func (q *plagueCity) alrenaVariant(stage int, p *game.Player) string {
	switch {
	case stage < plagueStageBerries:
		return ""
	case stage >= plagueStageFreed:
		return "after-freeing-elena-talking-to-alrena-after-freeing-elena"
	case stage >= plagueStagePicture:
		return "entering-west-ardougne-talking-to-alrena-after-jethick-asks-for-elena-s-picture"
	case stage >= plagueStagePipe:
		return "entering-west-ardougne-talking-to-alrena-after-unlocking-west-ardougne"
	case stage >= plagueStageTunnel:
		return "starting-the-quest-talking-to-alrena-after-digging-the-tunnel"
	case stage == plagueStageWater4:
		return "starting-the-quest-talking-to-alrena-after-pouring-four-buckets-of-water-on-the-mud-patch"
	case stage >= plagueStageSoften:
		return "starting-the-quest-talking-to-alrena-before-pouring-water-on-the-mud-patch"
	case stage == plagueStageGasMask:
		return "starting-the-quest-talking-to-alrena-after-getting-the-gas-mask"
	case p81Has(p, dwellberriesItemID, 1):
		return "starting-the-quest-talking-to-alrena-after-getting-dwellberries"
	default:
		return "starting-the-quest-talking-to-alrena-before-getting-dwellberries"
	}
}

func (q *plagueCity) jethickVariant(stage int, p *game.Player) string {
	switch {
	case stage >= plagueStageBook:
		return "finding-elena-talking-to-jethick-after-delivering-the-book"
	case stage >= plagueStagePicture:
		if !p81Has(p, plagueBookItemID, 1) {
			return "finding-elena-talking-to-jethick-after-getting-elena-s-picture"
		}
		return "finding-elena-talking-to-jethick-after-getting-elena-s-picture-talking-to-jethick-again-before-delivering-the-book"
	case stage >= plagueStagePipe:
		if p81Has(p, pictureItemID, 1) {
			return "finding-elena-talking-to-jethick-after-getting-elena-s-picture"
		}
		return "entering-west-ardougne-talking-to-jethick-if-the-player-does-not-have-elena-s-picture"
	}
	return ""
}

func plagueRehnisonVariant(stage int, afterFreeing string) string {
	switch {
	case stage >= plagueStageFreed:
		return afterFreeing
	case stage >= plagueStageMilli:
		return "finding-elena-talking-to-ted-rehnison-after-questioning-milli"
	case stage == plagueStageBook || stage == plagueStageRehnisons:
		return "finding-elena-talking-to-ted-rehnison"
	default:
		return "entering-west-ardougne-talking-to-ted-rehnison-before-getting-the-book-from-jethick"
	}
}

func (q *plagueCity) bravekVariant(stage int, p *game.Player) string {
	if stage >= plagueStageWarrant ||
		(stage == plagueStageCure && p81Flag(p, plagueCureGivenAttr)) {
		if p81Has(p, warrantItemID, 1) {
			return "finding-elena-talking-to-bravek-after-receiving-the-warrant"
		}
		return "finding-elena-talking-to-bravek-before-getting-the-warrant"
	}
	if stage == plagueStageCure {
		if q.hasCure(p) {
			return "finding-elena-talking-to-bravek-after-getting-the-hangover-cure"
		}
		return "finding-elena-talking-to-bravek-talking-to-bravek-again-before-getting-the-hangover-cure"
	}
	if stage == plagueStageClerk {
		return "finding-elena-talking-to-bravek"
	}
	return "finding-elena-attempting-to-open-the-door-to-bravek-before-the-clerk-lets-you-in"
}

func (q *plagueCity) inPlagueHouse(p *game.Player) bool {
	at := p.Location()
	return at.Z == 0 && ((at.X >= 2532 && at.X <= 2540 && at.Y >= 3264 && at.Y <= 3272) ||
		(at.Y >= 9600 && at.X >= 2530 && at.X <= 2545))
}

func (q *plagueCity) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := q.quest.GetStage(p)
	variant := ""
	switch {
	case npcID == edmondNPCID:
		if stage == plagueStageTunnel && p81Flag(p, plagueGrillCheckedAttr) {
			variant = "starting-the-quest-talking-to-edmond-after-trying-to-pull-the-grill"
		} else {
			variant = q.edmondVariant(stage, p)
		}
	case alrenaNPCIDs[npcID]:
		variant = q.alrenaVariant(stage, p)
	case jethickNPCIDs[npcID]:
		variant = q.jethickVariant(stage, p)
	case npcID == tedRehnisonNPCID:
		variant = plagueRehnisonVariant(stage,
			"after-freeing-elena-talking-to-ted-rehnison-after-freeing-elena")
	case npcID == marthaRehnisonID:
		switch {
		case stage >= plagueStageFreed:
			variant = "after-freeing-elena-talking-to-martha-after-freeing-elena"
		case stage >= plagueStageMilli:
			variant = "finding-elena-talking-to-martha-rehnison-after-questioning-milli"
		case stage >= plagueStageBook:
			variant = "finding-elena-talking-to-martha-rehnison"
		}
	case npcID == milliRehnisonNPCID:
		switch {
		case stage >= plagueStageClearance:
			variant = "finding-elena-talking-to-milli-rehnison-after-attempting-to-enter-the-plague-house"
		case stage >= plagueStageRehnisons:
			variant = "finding-elena-talking-to-milli-rehnison"
		}
	case clerkNPCIDs[npcID]:
		switch {
		case stage >= plagueStageCure:
			variant = "finding-elena-talking-to-clerk-after-meeting-bravek"
		case stage == plagueStageClerk:
			variant = "finding-elena-talking-to-the-clerk-after-getting-permission-to-speak-to-bravek"
		case stage == plagueStageClearance:
			variant = "finding-elena-talking-to-the-clerk-before-getting-permission-to-speak-to-bravek"
		default:
			variant = "entering-west-ardougne-talking-to-main-clerk-in-west-ardougne"
		}
	case bravekNPCIDs[npcID]:
		variant = q.bravekVariant(stage, p)
	case plagueMournerIDs[npcID]:
		if stage == plagueStageWarrant && p81Has(p, warrantItemID, 1) && !q.inPlagueHouse(p) {
			variant = warrantMournerVar
		}
	case plagueElenaNPCIDs[npcID]:
		if stage == plagueStageWarrant && npcID == 4257 {
			variant = "freeing-elena-talking-to-elena-after-unlocking-the-basement-door"
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(plaguePage, variant)
}

// elenaThroughTheWall: Talk-to on Elena from outside her
// cell answers "I can't reach that!".
func (q *plagueCity) elenaThroughTheWall(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.NPC == nil {
		return
	}
	if !elenaCellNPCIDs[event.NPC.ID] {
		return
	}
	where := event.NPC.Location()
	if where.Y < 9600 || where.X < 2540 {
		return
	}
	if event.Player.Location().X >= 2540 {
		return
	}
	event.Handled = true
	event.Player.SendMessage("I can't reach that!")
}

func (q *plagueCity) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	npcID := event.NpcID
	if !alrenaNPCIDs[npcID] && !jethickNPCIDs[npcID] && !clerkNPCIDs[npcID] &&
		!bravekNPCIDs[npcID] && !plagueElenaNPCIDs[npcID] &&
		npcID != edmondNPCID && npcID != tedRehnisonNPCID &&
		npcID != marthaRehnisonID && npcID != milliRehnisonNPCID {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	stage := q.quest.GetStage(p)
	switch {
	case strings.Contains(value, "already has the gas mask"):
		return p81Answer(p81Has(p, gasMaskItemID, 1) || plagueWearingGasMask(p))
	case strings.Contains(value, "does not have the gas mask"),
		strings.Contains(value, "does not have a gas mask"):
		return p81Answer(!p81Has(p, gasMaskItemID, 1) && !plagueWearingGasMask(p))
	case strings.Contains(value, "has a gas mask"):
		return p81Answer(p81Has(p, gasMaskItemID, 1))
	case strings.Contains(value, "has no inventory space"):
		return p81Answer(p.Inventory() != nil && p.Inventory().IsFull())
	case strings.Contains(value, "edmond has not told the player to pour water"):
		return p81Answer(stage < plagueStageSoften)
	case strings.Contains(value, "first, second, or third bucket"):
		return p81Answer(stage < plagueStageWater4)
	case strings.Contains(value, "fourth bucket of water"):
		return p81Answer(stage >= plagueStageWater4)
	case strings.Contains(value, "grill has not been removed"):
		return p81Answer(stage < plagueStagePipe)
	case strings.Contains(value, "not wearing a gas mask"):
		return p81Answer(!plagueWearingGasMask(p))
	case strings.Contains(value, "has not talked to jethick before"):
		return p81Answer(stage < plagueStagePicture)
	case strings.Contains(value, "has talked to jethick before"):
		return p81Answer(stage >= plagueStagePicture)
	case strings.Contains(value, "lost the scruffy note"):
		return p81Answer(!p81Has(p, scruffyNoteItemID, 1))
	}
	return nil
}

func (q *plagueCity) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != edmondNPCID || event.Hook != plagueStartHook {
		return
	}
	if q.quest.GetStage(event.Player) < plagueStageBerries {
		q.quest.SetStage(event.Player, plagueStageBerries)
	}
}

func (q *plagueCity) transform(npc *game.NPC, id, revertTicks int) {
	if npc == nil {
		return
	}
	npc.SetNpcTransformationID(id)
	if revertTicks > 0 {
		scheduleLater(q.rt, revertTicks, func() {
			if npc.ContentID() == id {
				npc.SetNpcTransformationID(-1)
			}
		})
	}
}

// boxMessage shows a message step in the box live uses.
func (q *plagueCity) boxMessage(event *game.NpcDialogueActionEvent) {
	if event.Kind != "message" {
		return
	}
	if itemID, ok := plagueItemBoxes[event.StepID]; ok {
		event.Box = &game.NpcDialogueBox{Items: []int{itemID}}
	} else if plagueStatementBoxes[event.StepID] {
		event.Box = &game.NpcDialogueBox{Statement: true}
	}
	if plagueBlackCrossSteps[event.StepID] {
		event.Text = "The door won't open.<br>You notice a black cross on the door."
	}
}

func (q *plagueCity) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	stage := q.quest.GetStage(p)
	if alrenaNPCIDs[npcID] {
		if stepID == "GOZhMg" && stage == plagueStageBerries {
			q.transform(event.NPC, alrenaMixingNPCID, 0)
		}
		if stepID == "Br9tOd" && stage == plagueStageBerries &&
			p81Has(p, dwellberriesItemID, 1) {
			p81Delete(p, dwellberriesItemID, 1)
			p81Give(p, gasMaskItemID, 1)
			q.quest.SetStage(p, plagueStageGasMask)
		}
		if stepID == "jG6mG3" && stage >= plagueStageGasMask &&
			!p81Has(p, gasMaskItemID, 1) && !plagueWearingGasMask(p) &&
			p81FreeSlots(p) > 0 {
			p81Give(p, gasMaskItemID, 1)
		}
	}
	if npcID == edmondNPCID && stepID == plaguePullGrillAction && stage == plagueStageRope {
		event.Handled = true
		event.End = true
		q.pullGrill(p)
		return
	}
	if npcID == tedRehnisonNPCID && stepID == "zQse1w" &&
		stage == plagueStagePicture && p81Has(p, plagueBookItemID, 1) {
		p81Delete(p, plagueBookItemID, 1)
		q.quest.SetStage(p, plagueStageBook)
		q.openPendingDoor(p)
	}
	if bravekNPCIDs[npcID] && (stepID == "nxSgWb" || stepID == "sY8emd") &&
		stage >= plagueStageClerk && stage <= plagueStageCure &&
		!p81Has(p, scruffyNoteItemID, 1) && p81FreeSlots(p) > 0 {
		p81Give(p, scruffyNoteItemID, 1)
		if stage == plagueStageClerk {
			q.quest.SetStage(p, plagueStageCure)
		}
	}
	if bravekNPCIDs[npcID] && stepID == "Z2OftI" &&
		stage == plagueStageCure && q.hasCure(p) {
		if p81Has(p, hangoverCureItemID, 1) {
			p81Delete(p, hangoverCureItemID, 1)
		} else {
			q.rt.emitEvent("bottomless-milk:spend",
				map[string]any{"player": p, "type": hangoverCureItemID, "spent": false})
		}
		q.quest.SetStage(p, plagueStageWarrant)
		q.transform(event.NPC, bravekDrinkingID, 3)
	}
	if bravekNPCIDs[npcID] && stepID == "Pn2ogc" &&
		!p81Has(p, warrantItemID, 1) && p81FreeSlots(p) > 0 &&
		(stage == plagueStageWarrant ||
			(stage == plagueStageCure && p81Flag(p, plagueCureGivenAttr))) {
		p81Give(p, warrantItemID, 1)
		if stage < plagueStageWarrant {
			q.quest.SetStage(p, plagueStageWarrant)
		}
		p81SetFlag(p, plagueCureGivenAttr, false)
	}
	if stepID == "ZoJIvd" && stage >= plagueStageWarrant {
		event.Handled = true
		return
	}
	if stepID == "uflJGj" && stage == plagueStageWarrant && p81Has(p, warrantItemID, 1) {
		q.sneakIn(p)
	}
	if stepID == "0kLoiV" && stage == plagueStageWarrant && p81Has(p, warrantItemID, 1) {
		event.Handled = true
		event.End = true
		text := event.Text
		q.mournersConfer(p, func() {
			statementBoxOf(p, text)
			q.sneakIn(p)
		})
		return
	}
	if stepID == "Gtrtgc" {
		questSound(p, plagueLockedSound)
	}
	if jethickNPCIDs[npcID] && stepID == "_dk_wV" {
		if stage == plagueStagePicture && !p81Has(p, plagueBookItemID, 1) &&
			p81FreeSlots(p) > 0 {
			p81Give(p, plagueBookItemID, 1)
		}
		q.boxMessage(event)
		return
	}
	if npcID == edmondNPCID && stepID == plagueCompleteAction {
		if q.quest.GetStage(p) >= plagueStageFreed && !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
	}
	q.boxMessage(event)
}

func (q *plagueCity) openPendingDoor(p *game.Player) {
	object := q.pendingDoors[p]
	delete(q.pendingDoors, p)
	if object == nil {
		return
	}
	if p.Location().IsWithinDistance(object.Location(), 2) && q.api != nil {
		q.api.EmitCustomEvent("door:open",
			&doors.DoorOpenEvent{Player: p, Object: object})
	}
}

// sneakIn slips the player through the plague house front
// door (a pass-through door).
func (q *plagueCity) sneakIn(p *game.Player) {
	door := game.NewGameObject(plagueHouseDoorID, plagueFrontDoor, 0, 3, nil)
	open := func() {
		if q.api != nil {
			q.api.EmitCustomEvent("door:open",
				&doors.DoorOpenEvent{Player: p, Object: door})
		}
	}
	if p.Location() == plagueFrontDoor {
		open()
		return
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.AddSteps(plagueFrontDoor)
	}
	ticks := 6
	var step func()
	step = func() {
		if p.Location() == plagueFrontDoor {
			open()
		} else if ticks--; ticks > 0 {
			q.later(p, 1, step)
		}
	}
	q.later(p, 1, step)
}

// mournersConfer: the mourner by the door turns to the
// other one and asks; two ticks later the answer.
func (q *plagueCity) mournersConfer(p *game.Player, then func()) {
	byDoor, other := q.plagueHouseMourners(p)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	q.later(p, 2, func() {
		if byDoor != nil && other != nil {
			loc := other.Location()
			byDoor.SetPositionToFace(&loc)
		}
		if byDoor != nil {
			byDoor.ForceChat("Hey... I've got someone here with a warrant from Bravek, what should we do?")
		}
		q.later(p, 2, func() {
			if byDoor != nil && other != nil {
				loc := byDoor.Location()
				other.SetPositionToFace(&loc)
			}
			if other != nil {
				other.ForceChat("Well you can't let them in...")
			}
			then()
		})
	})
}

func (q *plagueCity) plagueHouseMourners(p *game.Player) (*game.NPC, *game.NPC) {
	if q.rt.npcsFunc == nil {
		return nil, nil
	}
	here := p.Location()
	var near []*game.NPC
	for _, npc := range q.rt.npcsFunc() {
		if npc == nil || !plagueMournerIDs[npc.ID] || npc.Location().Z != here.Z {
			continue
		}
		if npc.Location().IsWithinDistance(here, 10) {
			near = append(near, npc)
		}
	}
	// Nearest first (the by-door mourner leads).
	for i := 1; i < len(near); i++ {
		for j := i; j > 0 && near[j].Location().Distance(here) <
			near[j-1].Location().Distance(here); j-- {
			near[j], near[j-1] = near[j-1], near[j]
		}
	}
	if len(near) == 0 {
		return nil, nil
	}
	if len(near) == 1 {
		return near[0], nil
	}
	return near[0], near[1]
}

func (q *plagueCity) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	stage := q.quest.GetStage(p)
	if clerkNPCIDs[npcID] &&
		text == "I suppose they can come in then. If they keep it short." &&
		stage == plagueStageClearance {
		q.quest.SetStage(p, plagueStageClerk)
	}
	if npcID == edmondNPCID &&
		text == "I've already tried digging down to them but the soil is rock hard. You'll need to pour on several buckets of water to soften it up. I reckon four buckets should do it." &&
		stage == plagueStageGasMask {
		q.quest.SetStage(p, plagueStageSoften)
	}
	if alrenaNPCIDs[npcID] && strings.HasPrefix(text, "There we go, all done.") {
		q.transform(event.NPC, alrenaMaskNPCID, 4)
	}
	if jethickNPCIDs[npcID] &&
		strings.HasPrefix(text, "Ah yes. She came over here to help the plague victims.") &&
		stage == plagueStagePipe {
		q.quest.SetStage(p, plagueStagePicture)
	}
	if (npcID == marthaRehnisonID || npcID == tedRehnisonNPCID) &&
		strings.HasPrefix(text, "Yes she was staying here") &&
		stage == plagueStageBook {
		q.quest.SetStage(p, plagueStageRehnisons)
	}
	if npcID == milliRehnisonNPCID && strings.HasPrefix(text, "*sniff*") &&
		event.NPC != nil {
		event.NPC.PerformAnimation(milliCryAnim, 0)
	}
	if npcID == milliRehnisonNPCID &&
		strings.HasPrefix(text, "It was the boarded up building") &&
		stage == plagueStageRehnisons {
		q.quest.SetStage(p, plagueStageMilli)
	}
	if strings.HasPrefix(text, "Well you'd need to apply to the head mourner, or I suppose Bravek") &&
		stage == plagueStageMilli {
		q.quest.SetStage(p, plagueStageClearance)
	}
	if plagueElenaNPCIDs[npcID] &&
		strings.HasPrefix(text, "I think there may be one around somewhere.") {
		p81SetFlag(p, plagueKeyAskedAttr, true)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(varbitKeyAsked, 1)
		}
	}
	if plagueElenaNPCIDs[npcID] && strings.HasPrefix(text, "Go and see my father") &&
		stage == plagueStageWarrant {
		event.After = func() {
			if q.quest.GetStage(p) == plagueStageWarrant {
				q.quest.SetStage(p, plagueStageFreed)
			}
		}
	}
	if stage == plagueStageWarrant && event.Step.Presentation == "overhead" &&
		strings.HasPrefix(event.Step.Speaker, "Mourner") {
		byDoor, other := q.plagueHouseMourners(p)
		speaker := other
		if event.Step.Speaker == "Mourner" {
			speaker = byDoor
		}
		if speaker != nil {
			event.Actors = []game.DialogueActor{speaker}
		}
		if event.Step.Speaker == "Mourner" && byDoor != nil && other != nil {
			loc := other.Location()
			byDoor.SetPositionToFace(&loc)
		}
		if event.Step.Speaker != "Mourner" && byDoor != nil && other != nil {
			loc := byDoor.Location()
			other.SetPositionToFace(&loc)
		}
	}
	q.handleScrollLine(event)
}

// handleScrollLine: Edmond's replacement scroll (the
// transcript has no item step, so the line gives it).
func (q *plagueCity) handleScrollLine(event *game.NpcDialogueLineEvent) {
	p := event.Player
	if event.NPCID != edmondNPCID || event.Text != "Yes, here you go." ||
		!q.quest.IsComplete(p) {
		return
	}
	if p81Has(p, ardougneScrollItemID, 1) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	p81Give(p, ardougneScrollItemID, 1)
}

// ---- doors ----

func (q *plagueCity) handleDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID, location := event.Player, event.ObjectID, event.Location
	stage := q.quest.GetStage(p)
	if objectID == bravekDoorObjectID && plagueAt(location, 2530, 3314, 0) &&
		stage < plagueStageClerk {
		event.Handled = true
		q.rt.startTranscript(p, 4252, plaguePage,
			"finding-elena-attempting-to-open-the-door-to-bravek-before-the-clerk-lets-you-in", nil)
		return
	}
	if objectID == rehnisonDoorObjectID && plagueAt(location, 2531, 3328, 0) {
		if stage >= plagueStageBook {
			return
		}
		event.Handled = true
		if stage == plagueStagePicture && p81Has(p, plagueBookItemID, 1) {
			if q.pendingDoors == nil {
				q.pendingDoors = map[*game.Player]plugins.GameObject{}
			}
			q.pendingDoors[p] = event.Object
			q.rt.startTranscript(p, tedRehnisonNPCID, plaguePage,
				"finding-elena-returning-the-book-to-ted-rehnison", nil)
		} else {
			q.rt.startTranscript(p, tedRehnisonNPCID, plaguePage,
				"entering-west-ardougne-talking-to-ted-rehnison-before-getting-the-book-from-jethick", nil)
		}
		return
	}
	if objectID == plagueHouseDoorID &&
		(plagueAt(location, 2540, 3273, 0) || plagueAt(location, 2533, 3272, 0)) {
		if stage >= plagueStageFreed || p.Location().Y < location.Y {
			return
		}
		event.Handled = true
		if stage == plagueStageWarrant && p81Has(p, warrantItemID, 1) {
			q.rt.startTranscript(p, mournerNPCID, plaguePage, warrantDoorVariant, nil)
			return
		}
		variant := "finding-elena-attempting-to-enter-the-plague-house-elena-is-in-attempting-before-talking-to-milli-rehnison-and-subsequent-attempts"
		if stage == plagueStageMilli {
			variant = "finding-elena-attempting-to-enter-the-plague-house-elena-is-in-first-attempt-after-talking-to-milli-rehnison"
		}
		q.rt.startTranscript(p, mournerNPCID, plaguePage, variant, nil)
		return
	}
	if objectID == elenaGateObjectID && plagueAt(location, 2539, 9672, 0) {
		if p.Location().X > location.X {
			return
		}
		event.Handled = true
		if p81Has(p, smallKeyItemID, 1) {
			q.unlockCell(p, event.Object)
		} else if stage >= plagueStageFreed {
			statementBoxOf(p, "The door is locked.")
			questSound(p, plagueLockedSound)
		} else {
			q.rt.startTranscript(p, 4257, plaguePage, elenaLockedVariant, nil)
		}
	}
}

func (q *plagueCity) unlockCell(p *game.Player, object plugins.GameObject) {
	statementBoxOf(p, "You unlock the door.")
	if q.api != nil && object != nil {
		q.api.EmitCustomEvent("door:open",
			&doors.DoorOpenEvent{Player: p, Object: object})
	}
}

func (q *plagueCity) useCure(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !bravekNPCIDs[event.NpcID] {
		return
	}
	if q.quest.GetStage(event.Player) != plagueStageCure {
		return
	}
	cure := event.ItemID == hangoverCureItemID &&
		p81Has(event.Player, hangoverCureItemID, 1)
	bucket := event.ItemID == bottomlessMilkItemID && q.bottomlessCure(event.Player)
	if !cure && !bucket {
		return
	}
	event.Handled = true
	q.rt.startTranscript(event.Player, event.NpcID, plaguePage,
		"finding-elena-talking-to-bravek-after-getting-the-hangover-cure", event.Target)
}

// ---- objects ----

func (q *plagueCity) openGrill(event *plugins.ObjectInteractionEvent) bool {
	if !plagueGrillIDs[event.ObjectID] || !plagueAt(event.Location, 2514, 9739, 0) {
		return false
	}
	p := event.Player
	if q.quest.GetStage(p) == plagueStageTunnel && !p81Flag(p, plagueGrillCheckedAttr) {
		p81SetFlag(p, plagueGrillCheckedAttr, true)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(varbitCheckedGrill, 1)
		}
	}
	p.PerformAnimation(pullPipeAnim, 0)
	questSound(p, grillLockedSound)
	statementBoxOf(p, "The grill is too secure.<br>You can't pull it off alone.")
	return true
}

func (q *plagueCity) cupboard(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != plagueCupboardShutID && event.ObjectID != plagueCupboardOpenID {
		return false
	}
	if !plagueAt(event.Location, 2574, 3334, 0) {
		return false
	}
	p := event.Player
	option := p81OptionOf(event)
	if option == "search" {
		if q.quest.GetStage(p) < plagueStageGasMask {
			return false
		}
		q.rt.startTranscript(p, 4249, plaguePage,
			"starting-the-quest-searching-the-cupboard", nil)
		return true
	}
	id := plagueCupboardOpenID
	if option == "close" {
		id = plagueCupboardShutID
	}
	replaceObjectVia(q.api, event.Object, id)
	return true
}

func (q *plagueCity) searchBarrel(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != plagueBarrelObjectID ||
		!plagueAt(event.Location, 2534, 3268, 0) {
		return false
	}
	p := event.Player
	if q.quest.GetStage(p) == plagueStageWarrant &&
		!p81Has(p, smallKeyItemID, 1) && p81FreeSlots(p) > 0 {
		p81Give(p, smallKeyItemID, 1)
		itemBoxOf(p, smallKeyItemID, "You find a small key in the barrel.")
	}
	return true
}

func plagueOnMudPatch(objectID int, loc game.Location) bool {
	return plagueMudPatchIDs[objectID] && loc.X == 2566 &&
		loc.Y >= 3331 && loc.Y <= 3333 && loc.Z == 0
}

func (q *plagueCity) pourWater(p *game.Player) {
	stage := q.quest.GetStage(p)
	if stage < plagueStageSoften {
		p.SendMessage("You see no reason to do that at the moment.")
		return
	}
	if stage >= plagueStageWater4 || !p81Has(p, bucketOfWaterItemID, 1) {
		return
	}
	p81Delete(p, bucketOfWaterItemID, 1)
	p81Give(p, bucketItemID, 1)
	q.quest.SetStage(p, stage+1)
	p.PerformAnimation(pourWaterAnim, 0)
	questSound(p, wateringSound)
	if stage+1 == plagueStageWater4 {
		statementBoxOf(p, "You pour water onto the soil.<br>The soil is now soft enough to dig into.")
	} else {
		statementBoxOf(p, "You pour water onto the soil.<br>The soil softens slightly.")
	}
}

func (q *plagueCity) digTunnel(p *game.Player) {
	stage := q.quest.GetStage(p)
	if stage < plagueStageWater4 {
		statementBoxOf(p, "You dig the soil... The ground is rather hard.")
		return
	}
	if stage > plagueStageWater4 || q.digging[p] {
		return
	}
	if q.digging == nil {
		q.digging = map[*game.Player]bool{}
	}
	q.digging[p] = true
	text := "You dig deep into the soft soil... Suddenly it crumbles away! You fall through into the sewer. Edmond follows you down the hole."
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	p.PerformAnimation(digAnim, 0)
	questSound(p, digSound)
	q.scenes.Fade(p, true)
	statementBoxOf(p, text)
	q.later(p, 3, func() {
		delete(q.digging, p)
		q.quest.SetStage(p, plagueStageTunnel)
		p81Move(p, plagueSewerLanding)
		q.scenes.Fade(p, false)
		statementBoxOf(p, text)
		q.later(p, 2, func() {
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
		})
	})
}

func (q *plagueCity) tieRope(p *game.Player) {
	if !p81Flag(p, plagueGrillCheckedAttr) {
		q.rt.startTranscript(p, edmondNPCID, plaguePage,
			"starting-the-quest-interacting-with-the-pipe-using-rope-on-the-grill-before-trying-to-open-it-first", nil)
		return
	}
	if !p81Has(p, ropeItemID, 1) {
		return
	}
	p81Delete(p, ropeItemID, 1)
	p.PerformAnimation(ropeTieAnim, 0)
	questSound(p, ropeAttachSound)
	q.quest.SetStage(p, plagueStageRope)
	q.later(p, 1, func() {
		itemBoxOf(p, ropeItemID, "You tie the end of the rope to the sewer pipe's grill.")
	})
}

func (q *plagueCity) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ItemID == bucketOfWaterItemID &&
		plagueOnMudPatch(event.ObjectID, event.Location) {
		event.Handled = true
		q.pourWater(p)
		return
	}
	if event.ItemID == spadeItemID &&
		plagueOnMudPatch(event.ObjectID, event.Location) &&
		q.quest.GetStage(p) <= plagueStageWater4 &&
		q.quest.GetStage(p) >= plagueStageBerries {
		event.Handled = true
		q.digTunnel(p)
		return
	}
	if event.ItemID == ropeItemID && plagueGrillIDs[event.ObjectID] &&
		plagueAt(event.Location, 2514, 9739, 0) &&
		q.quest.GetStage(p) == plagueStageTunnel {
		event.Handled = true
		q.tieRope(p)
		return
	}
	if event.ItemID == smallKeyItemID && event.ObjectID == elenaGateObjectID &&
		plagueAt(event.Location, 2539, 9672, 0) && p81Has(p, smallKeyItemID, 1) {
		event.Handled = true
		object := event.Object
		if object == nil {
			object = game.NewGameObject(elenaGateObjectID,
				game.Location{X: 2539, Y: 9672, Z: 0}, 0, 2, nil)
		}
		if p.Location().X > 2539 {
			if q.api != nil {
				q.api.EmitCustomEvent("door:open",
					&doors.DoorOpenEvent{Player: p, Object: object})
			}
		} else {
			q.unlockCell(p, object)
		}
	}
}

// pullGrill plays the grill pull in a copy of the sewer.
func (q *plagueCity) pullGrill(p *game.Player) {
	if q.scenes.Get(p) != nil {
		return
	}
	q.scenes.Hold(p)
	q.scenes.Fade(p, true)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	q.scenes.Later(p, 3, func() {
		at := plagueGrillAt
		exit := game.Location{X: at.X, Y: at.Y, Z: at.Z}
		scene := q.scenes.Open(p, "grill",
			[]SceneBounds{{MinX: 2496, MaxX: 2551, MinY: 9728, MaxY: 9783, Z: 0}},
			SceneRules{},
			OpenOptions{
				Instance: &SceneInstance{SourceChunkX: 312, SourceChunkY: 1216, Size: 7},
				At:       &at,
				Exit:     &exit,
			})
		if scene == nil {
			return
		}
		if queue := p.MovementQueue(); queue != nil {
			queue.Reset(true)
			queue.SetBlockMovement(true)
		}
		face := SourceTile{X: 2514, Y: 9738, Z: 0}
		q.scenes.Face(p, face)
		edmondTile := SourceTile{X: 2514, Y: 9741, Z: 0}
		edmond := q.scenes.Actor(scene, edmondNPCID, edmondTile, &face)
		sender := p81SenderOf(p)
		removed := []struct{ id, x, y, typ, face int }{
			{grillMultilocID, 2514, 9739, 4, 3},
			{grillMultilocID, 2514, 9739, 22, 2},
			{grillMultilocID, 2514, 9740, 22, 2},
			{grillMultilocID, 2514, 9741, 22, 2},
		}
		if q.api != nil {
			if manager := q.api.GetObjectManager(); manager != nil {
				for _, r := range removed {
					for _, object := range scene.TemplateObjects(
						SourceTile{X: r.x, Y: r.y, Z: 0}) {
						if object.ID() == r.id && object.Type() == r.typ &&
							object.Face() == r.face {
							manager.Deregister(object, true)
						}
					}
				}
			}
		}
		type ropeLoc struct {
			object *game.GameObject
			anim   int
		}
		var ropes []ropeLoc
		for _, rope := range []struct {
			id, x, y, anim int
		}{
			{hangingRopeObjectID, 2514, 9739, hangingRopeAnim},
			{straightRopeObjectID, 2514, 9740, straightRopeAnim},
			{straightRopeEndID, 2514, 9741, straightRopeAnim},
		} {
			object := q.scenes.Loc(scene, SceneLoc{
				ID:   rope.id,
				Tile: SourceTile{X: rope.x, Y: rope.y, Z: 0},
				Type: 10, Face: 2,
			}, nil)
			ropes = append(ropes, ropeLoc{object, rope.anim})
		}
		q.scenes.Later(scene, 1, func() {
			q.scenes.Camera(p,
				CameraTile{X: 2518, Y: 9744, Height: 375},
				CameraTile{X: 2511, Y: 9738, Height: 125},
				CameraRates{Rate: 90, Rate2: 90})
			q.scenes.Fade(p, false)
		})
		q.scenes.Later(scene, 4, func() {
			p.PerformAnimation(liftPullAnim, 0)
			p.ForceChat("1... 2... 3... Pull!")
			if edmond != nil {
				edmond.PerformAnimation(liftPullAnim, 0)
			}
			if sender != nil {
				for _, rope := range ropes {
					if rope.object == nil {
						continue
					}
					loc := rope.object.Location()
					sender.SendObjectAnimation(rope.object.ID(),
						loc.X, loc.Y, loc.Z, rope.object.Type(),
						rope.object.Face(), rope.anim)
				}
			}
			questSound(p, pullGrillSound)
		})
		q.scenes.Later(scene, 10, func() {
			p.PerformAnimation(-1, 0)
			if edmond != nil {
				edmond.PerformAnimation(-1, 0)
			}
			q.scenes.Face(p, edmondTile)
			p85Play(p, []p85Step{
				p85NPC(edmondNPCID, "Once you're in the city look for a man called Jethick. He's an old friend of the family. Hopefully he can help you."),
				p85Player("Alright, thanks I will."),
				p85Act(func(player *game.Player) { q.leaveGrillScene(player) }),
			})
		})
	})
}

func (q *plagueCity) leaveGrillScene(p *game.Player) {
	q.scenes.Hold(p)
	q.scenes.Fade(p, true)
	q.scenes.Later(p, 2, func() {
		q.scenes.End(p, false)
		if q.quest.GetStage(p) == plagueStageRope {
			q.quest.SetStage(p, plagueStagePipe)
		}
		p81Move(p, game.Location{X: plagueGrillAt.X, Y: plagueGrillAt.Y, Z: 0})
		if queue := p.MovementQueue(); queue != nil {
			queue.Reset(true)
			queue.SetBlockMovement(true)
		}
		q.scenes.Later(p, 1, func() {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
			q.scenes.Fade(p, false)
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
		})
	})
}

func (q *plagueCity) climbPipe(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != pipeObjectID || !plagueAt(event.Location, 2514, 9737, 0) {
		return false
	}
	p := event.Player
	if q.quest.GetStage(p) < plagueStagePipe {
		statementBoxOf(p, "There is a grill blocking your way.")
		return true
	}
	if !plagueWearingGasMask(p) {
		q.rt.startTranscriptSelect(p, edmondNPCID, plaguePage,
			"starting-the-quest-interacting-with-the-pipe-climb-up-pipe", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) <= 1 {
					return nil
				}
				return steps[1:]
			})
		return true
	}
	text := "You climb up through the sewer pipe."
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	p81Move(p, plaguePipeInside)
	p.SetForceMovement(&game.ForceMovement{
		Start: plaguePipeFoot,
		Delta: game.Location{X: 0, Y: plaguePipeInside.Y - plaguePipeFoot.Y, Z: 0},
		Speed: 30, ReverseSpeed: 126, Direction: 2, Animation: pipeSqueezeAnim,
	})
	p.PerformAnimation(pipeSqueezeAnim, 30)
	questSound(p, squeezeSound)
	q.later(p, 1, func() {
		p.SetForceMovement(nil)
		q.scenes.Fade(p, true)
		statementBoxOf(p, text)
	})
	q.later(p, 6, func() {
		p81Move(p, plagueManholeExit)
		if !q.manholeOpen() {
			q.setManhole(true)
		}
		questSound(p, manholeOpenSound)
		q.scenes.Fade(p, false)
		statementBoxOf(p, text)
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
	})
	return true
}

func (q *plagueCity) setManhole(open bool) {
	if q.api == nil {
		return
	}
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	holeID, otherID := manholeShutObjectID, manholeOpenObjectID
	if open {
		holeID, otherID = manholeOpenObjectID, manholeShutObjectID
	}
	_ = holeID
	manager.Deregister(game.NewGameObject(otherID, plagueManholeTile, 10, 0, nil), true)
	manager.Register(game.NewGameObject(holeID, plagueManholeTile, 10, 0, nil), true)
	coverTile := game.Location{X: plagueManholeTile.X, Y: plagueManholeTile.Y - 1, Z: 0}
	cover := game.NewGameObject(manholeCoverObjectID, coverTile, 10, 0, nil)
	if open {
		manager.Register(cover, true)
	} else {
		manager.Deregister(cover, true)
	}
}

func (q *plagueCity) manholeOpen() bool {
	if q.api == nil {
		return false
	}
	manager := q.api.GetObjectManager()
	if manager == nil {
		return false
	}
	return manager.Get(manholeOpenObjectID, plagueManholeTile) != nil
}

func (q *plagueCity) manholeCover(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	option := p81OptionOf(event)
	if event.ObjectID == manholeShutObjectID && option == "open" &&
		plagueAt(event.Location, plagueManholeTile.X, plagueManholeTile.Y, 0) {
		event.Handled = true
		q.setManhole(true)
		event.Player.SendMessage("You pull back the manhole cover.")
	} else if event.ObjectID == manholeCoverObjectID && option == "close" &&
		plagueAt(event.Location, plagueManholeTile.X, plagueManholeTile.Y-1, 0) {
		event.Handled = true
		q.setManhole(false)
		event.Player.SendMessage("You close the manhole cover.")
	}
}

func (q *plagueCity) climbDownManhole(event *plugins.ObjectInteractionEvent) bool {
	if !plagueAt(event.Location, plagueManholeTile.X, plagueManholeTile.Y, 0) {
		return false
	}
	p := event.Player
	text := "You climb down through the manhole."
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	p.PerformAnimation(manholeClimbAnim, 0)
	q.scenes.Fade(p, true)
	statementBoxOf(p, text)
	q.later(p, 3, func() {
		p81Move(p, plagueManholeLanding)
		q.scenes.Fade(p, false)
		statementBoxOf(p, text)
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
	})
	return true
}

func (q *plagueCity) climbTo(p *game.Player, destination game.Location, message string) {
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	p.PerformAnimation(mudPileClimbAnim, 0)
	q.later(p, 1, func() {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendTypedGameMessage(105, message, "")
		} else {
			p.SendMessage(message)
		}
		p81Move(p, destination)
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
	})
}

func (q *plagueCity) climbMudPile(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != mudPileObjectID || !plagueAt(event.Location, 2519, 9759, 0) {
		return false
	}
	q.climbTo(event.Player, plagueMudPileTop, "You climb up the mud pile.")
	return true
}

func (q *plagueCity) climbDownHole(event *plugins.ObjectInteractionEvent) bool {
	if !plagueOnMudPatch(event.ObjectID, event.Location) {
		return false
	}
	q.climbTo(event.Player, plagueSewerLanding, "You climb down into the hole.")
	return true
}

func (q *plagueCity) walkStairs(event *plugins.ObjectInteractionEvent) bool {
	var destination *game.Location
	message := ""
	switch {
	case event.ObjectID == rehnisonStairsUpID && plagueAt(event.Location, 2527, 3332, 0):
		destination, message = &plagueRehnisonUp, "You walk up the stairs."
	case event.ObjectID == rehnisonStairsDownID && plagueAt(event.Location, 2527, 3332, 1):
		destination, message = &plagueRehnisonDown, "You walk down the stairs."
	case event.ObjectID == spookyStairsID && plagueAt(event.Location, 2536, 3268, 0):
		destination, message = &plagueBasement, "You walk down the stairs..."
	case event.ObjectID == spookyStairs2ID && plagueAt(event.Location, 2536, 9671, 0):
		destination, message = &plagueHouseGround, "You walk up the stairs..."
	}
	if destination == nil {
		return false
	}
	event.Player.SendMessage(message)
	p81Move(event.Player, *destination)
	return true
}

func (q *plagueCity) claimClimb(payload any) {
	request, ok := payload.(*ladders.ClimbEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	event := &plugins.ObjectInteractionEvent{
		Player: request.Player, Object: request.Object,
		ObjectID: request.ObjectID, Location: request.Location,
	}
	if q.walkStairs(event) ||
		(request.ObjectID == manholeOpenObjectID && q.climbDownManhole(event)) {
		// Claimed by answering with the destination the
		// quest already moved the player to.
		loc := request.Player.Location()
		request.Destination = &loc
	}
}

func (q *plagueCity) manholeDown(event *plugins.ObjectInteractionEvent) bool {
	return event.ObjectID == manholeOpenObjectID && q.climbDownManhole(event)
}

// handleItemOnItem mixes the hangover cure.
func (q *plagueCity) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	hasPair := func(a, b int) bool {
		return (event.UsedItemID == a && event.UsedWithItemID == b) ||
			(event.UsedItemID == b && event.UsedWithItemID == a)
	}
	if hasPair(chocolateDustItemID, bucketOfMilkItemID) {
		p81Delete(p, chocolateDustItemID, 1)
		p81Delete(p, bucketOfMilkItemID, 1)
		p81Give(p, chocolateyMilkItemID, 1)
		itemBoxOf(p, chocolateyMilkItemID, "You mix the chocolate into the bucket.")
		event.Handled = true
		return
	}
	if hasPair(snapeGrassItemID, chocolateyMilkItemID) {
		p81Delete(p, snapeGrassItemID, 1)
		p81Delete(p, chocolateyMilkItemID, 1)
		p81Give(p, hangoverCureItemID, 1)
		itemBoxOf(p, hangoverCureItemID, "You mix the snape grass into the bucket.")
		event.Handled = true
	}
}

// maskMustStay: the gas mask stays on in West Ardougne;
// once Biohazard has started its own rule keeps it on.
func (q *plagueCity) maskMustStay(p *game.Player) bool {
	return plagueWearingGasMask(p) && plagueInWestArdougne(p.Location()) &&
		!questStartedVia(q.api, p, "biohazard")
}

func (q *plagueCity) keepMaskOnEquip(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil || event.Slot != game.HeadSlot {
		return
	}
	if !q.maskMustStay(event.Player) {
		return
	}
	allow := false
	event.Allow = &allow
	event.Player.SendMessage(keepMaskOnMessage)
}

func (q *plagueCity) keepMaskOnUnequip(event *plugins.CanUnequipEvent) {
	if event == nil || event.Player == nil || event.Item.ID() != gasMaskItemID {
		return
	}
	if !q.maskMustStay(event.Player) {
		return
	}
	allow := false
	event.Allow = &allow
	event.Player.SendMessage(keepMaskOnMessage)
}

// syncObjects drives the client's own multis from the stage.
func (q *plagueCity) syncObjects(p *game.Player) {
	if p == nil {
		return
	}
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	stage := q.quest.GetStage(p)
	boolBit := func(value bool) int {
		if value {
			return 1
		}
		return 0
	}
	sender.SendVarbit(varbitDugHole, boolBit(stage >= plagueStageTunnel))
	sender.SendVarbit(varbitEdmondUpTop,
		boolBit(stage >= plagueStageTunnel && stage < plagueStageFreed))
	sender.SendVarbit(varbitElenaAtHome, boolBit(stage >= plagueStageFreed))
	sender.SendVarbit(varbitCheckedGrill, boolBit(p81Flag(p, plagueGrillCheckedAttr)))
	pipe := 0
	if stage >= plagueStagePipe {
		pipe = 2
	} else if stage >= plagueStageRope {
		pipe = 1
	}
	sender.SendVarbit(varbitPipe, pipe)
	sender.SendVarbit(varbitKeyAsked, boolBit(p81Flag(p, plagueKeyAskedAttr)))
}

func (q *plagueCity) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Key != "" && event.Key != "plague_city" {
		return
	}
	q.syncObjects(event.Player)
}

func (q *plagueCity) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	q.syncObjects(event.Player)
	q.rt.refreshQuestList(event.Player, false)
}

// readScroll: reading the scroll after the quest teaches
// Ardougne Teleport; a further scroll explodes into ashes.
func (q *plagueCity) readScroll(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != ardougneScrollItemID {
		return false
	}
	p := event.Player
	inv := p.Inventory()
	if inv == nil || inv.Get(event.Slot).ID() != ardougneScrollItemID ||
		!q.quest.IsComplete(p) {
		return true
	}
	if q.quest.GetStage(p) >= plagueStageScroll {
		inv.SetItem(event.Slot, game.NewItem(ashesItemID, 1))
		inv.RefreshItems()
		return true
	}
	inv.DeleteAtSlot(event.Slot, 1, true)
	q.quest.SetStage(p, plagueStageScroll)
	p.SendMessage("You memorise what is written on the scroll. You can now use the Ardougne Teleport Spell.")
	q.rt.refreshQuestList(p, false)
	return true
}

func registerPlagueCity(rt *runtime, api *plugins.Api) *plagueCity {
	q := &plagueCity{
		rt: rt, api: api,
		scenes:       NewQuestScenes(api, SceneOptions{RecoveryAttribute: plagueSceneExitAttr}),
		pendingDoors: map[*game.Player]plugins.GameObject{},
		digging:      map[*game.Player]bool{},
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "plague_city",
		Name:            "Plague City",
		VarpID:          plagueVarp,
		HasVarp:         true,
		StartedValue:    intPtr(plagueStageBerries),
		CompletionValue: intPtr(plagueStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillMining, Amount: 2425, Label: "Mining"},
		},
		RewardItemID:    intPtr(ardougneScrollItemID),
		ScrollItemID:    intPtr(gasMaskItemID),
		RewardItemLabel: "An Ardougne Teleport Scroll",
		BuildJournal:    plagueJournal,
		OnReward:        plagueReward,
	})
	api.PersistAttribute(plagueGrillCheckedAttr, false)
	api.PersistAttribute(plagueKeyAskedAttr, false)
	api.PersistAttribute(plagueCureGivenAttr, false)
	api.OnCustomEvent("quest:stage-changed", q.handleStageChanged)
	api.OnCustomEvent("door:toggle", q.handleDoor)
	api.OnCustomEvent("ladders:climb", q.claimClimb)
	api.OnObjectInteractionNamed("Grill", map[string]plugins.ObjectInteractionHandler{
		"Open": q.openGrill,
	})
	api.OnObjectInteractionNamed("Pipe", map[string]plugins.ObjectInteractionHandler{
		"Climb-up": q.climbPipe,
	})
	api.OnObjectInteractionNamed("Manhole", map[string]plugins.ObjectInteractionHandler{
		"Climb-down": q.manholeDown,
	})
	api.OnBeforeObjectInteraction(q.manholeCover)
	api.OnObjectInteractionNamed("Mud pile", map[string]plugins.ObjectInteractionHandler{
		"Climb": q.climbMudPile,
	})
	api.OnObjectInteractionNamed("Dug hole", map[string]plugins.ObjectInteractionHandler{
		"Climb-down": q.climbDownHole,
	})
	api.OnObjectInteractionNamed("Stairs", map[string]plugins.ObjectInteractionHandler{
		"Walk-up": q.walkStairs, "Walk-down": q.walkStairs,
	})
	api.OnObjectInteractionNamed("Spooky stairs", map[string]plugins.ObjectInteractionHandler{
		"Walk-up": q.walkStairs, "Walk-down": q.walkStairs,
	})
	api.OnObjectInteractionNamed("Cupboard", map[string]plugins.ObjectInteractionHandler{
		"Open": q.cupboard, "Close": q.cupboard, "Search": q.cupboard,
	})
	api.OnObjectInteractionNamed("Barrel", map[string]plugins.ObjectInteractionHandler{
		"Search": q.searchBarrel,
	})
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(q.useCure, &plugins.ItemUseFilter{Noted: &noted})
	api.OnCanEquip(q.keepMaskOnEquip)
	api.OnCanUnequip(q.keepMaskOnUnequip)
	api.OnBeforeNpcInteraction(q.elenaThroughTheWall)
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnItemOnItem(q.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Ardougne teleport scroll",
		map[string]plugins.ItemActionHandler{"Read": q.readScroll}, nil)
	api.OnPlayerLogin(q.handleLogin)
	return q
}
