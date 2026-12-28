package quests

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Fremennik Exiles (members, grandmaster), ported
// from TheFremennikExiles.Quest.js (2,671 lines).
//
// Stage varbit 9459 (varp 2595): 5 started, 10 briefed,
// 15 investigating, 20 evidence handed to Freygerd,
// 25/30 Brundt's report, 35 exiled, 40 briefed, 50 V's
// shield hunt, 55 shield handed over, 60 kegs requested,
// 65 kegs delivered, 70/75/76 back in Rellekka, 77
// invasion, 80 defending the market, 85 boat and Island
// of Stone, 90 door explained, 95 combination solved,
// 100 prison, 105 Typhor dead, 110 Jormungand phase,
// 115 Jormungand dead, 120 celebration, 125 finishing,
// 130 complete. Sibling varbits 9460-9471 mirror the
// persisted attributes below.
//
// Requirements: The Fremennik Isles, Lunar Diplomacy,
// Mountain Daughter, Heroes' Quest; 65 Crafting, 60
// Slayer, 60 Smithing, 60 Fishing, 55 Runecraft.
// Rewards: 2 Quest Points; 50,000 Slayer, 50,000
// Crafting and 30,000 Runecraft XP; V's shield; Island
// of Stone access; Basilisk Knights as a Slayer task.
//
// Gaps / approximations (fail closed, named):
//   - The market fight spawns owner-only basilisk waves
//     in the open market (upstream); leaving mid-fight is
//     not tracked. Varbit 9466 is the 0-31 scale.
//   - Prison/celebration scenes are transcript-only (no
//     per-speaker chathead swap); invasion/celebration
//     camera beats and the island fade are kept.
//   - The Jormungand gaze drains Magic/Defence on its
//     timers; the facing-away read has no Go accessor, so
//     the drain always lands. Stone bind and Typhor's
//     magic stay presentation-only (conditions false).
//   - The Item Retrieval Service dialogue replays but
//     opens nothing (upstream gap). The unsealed letter
//     body is sent as game messages. The Dräpare
//     honorific has no title system. Lunar ore smelting
//     is Smithing's furnace recipe, not this quest's.
//   - Waterbirth door-supports: the thrownaxe Destroy
//     route kills the supports and removes/restores the
//     central doors through the object manager when one
//     is installed; pressure-pad doors are area content.

const (
	exilesPage = "The Fremennik Exiles"

	exilesVarp         = 2595
	exilesVBStage      = 9459
	exilesVBYoungKill  = 9460
	exilesVBLetter     = 9461
	exilesVBShieldInfo = 9462
	exilesVBGlassInfo  = 9463
	exilesVBRockInfo   = 9464
	exilesVBSigilInfo  = 9465
	exilesVBKills      = 9466
	exilesVBFreyTold   = 9467
	exilesVBYoungFound = 9468
	exilesVBBallad     = 9469
	exilesVBRockGone   = 9470
	exilesVBShieldGive = 9471

	exilesStageStarted    = 5
	exilesStageBriefed    = 10
	exilesStageInvestig   = 15
	exilesStageReported   = 20
	exilesStageReportAck  = 25
	exilesStageReportExpl = 30
	exilesStageExiled     = 35
	exilesStageExBriefed  = 40
	exilesStageComponents = 50
	exilesStageShieldGive = 55
	exilesStageKegsReq    = 60
	exilesStageKegsDrunk  = 65
	exilesStageMarket     = 70
	exilesStageMarket75   = 75
	exilesStageMarket76   = 76
	exilesStageFight      = 77
	exilesStageInvasion   = 80
	exilesStageBoat       = 85
	exilesStageDoorTold   = 90
	exilesStageDoorOpen   = 95
	exilesStagePrison     = 100
	exilesStageTyphorDead = 105
	exilesStageJormPhase  = 110
	exilesStageJormDead   = 115
	exilesStageCelebrate  = 120
	exilesStageFinishing  = 125
	exilesStageComplete   = 130

	exilesBrundtLonghall = 9263
	exilesBrundtSE       = 9266
	exilesBrundtDoor     = 9267
	exilesBrundtPrison   = 9268
	exilesFreygerd       = 3942
	exilesReeso          = 5388
	exilesAskeladden     = 8402
	exilesBardur         = 2263
	exilesBabaYaga       = 3837
	exilesPeer           = 3895
	exilesPeer2          = 8147
	exilesFossegrimen    = 808
	exilesJarvald        = 5937
	exilesJarvald2       = 7205
	exilesJarvald3       = 10407
	exilesOlaf           = 802
	exilesSailor         = 3680
	exilesSailor2        = 3936
	exilesHaskell        = 9270
	exilesHaskell2       = 9271
	exilesHaskell3       = 9272
	exilesYoungling      = 9282
	exilesBasilisk       = 9283
	exilesMonstrous      = 9287
	exilesTyphor         = 9295
	exilesTyphor2        = 9296
	exilesJormungand     = 9289
	exilesJormAttack     = 9291
	exilesBakuna         = 9294
	exilesVritra         = 9297
	exilesBalladSinger   = 9274

	exilesItemFang        = 24254
	exilesItemGland       = 24255
	exilesItemLetter      = 24256
	exilesItemLetter2     = 24257
	exilesItemSigil       = 24258
	exilesItemSigilE      = 24259
	exilesItemGlassI      = 24260
	exilesItemLunarGlass  = 24261
	exilesItemPolishRock  = 24262
	exilesItemVsShield    = 24266
	exilesItemPetRock     = 3695
	exilesItemFremShield  = 3758
	exilesItemFremShield2 = 16759
	exilesItemMoltenGlass = 1775
	exilesItemPipe        = 1785
	exilesItemHammer      = 2347
	exilesItemLunarBar    = 9077
	exilesItemAstralRune  = 9075
	exilesItemIceGloves   = 1580
	exilesItemSmithGloves = 27031
	exilesItemKeg         = 3801
	exilesItemKeg2        = 3802
	exilesItemCharos      = 6465
	exilesItemCoins       = 995
	exilesItemSeal        = 9083
	exilesShieldPrice     = 150000

	exilesObjStrangeAltar = 4141
	exilesObjAstralAltar  = 34771
	exilesObjBoat8        = 37408

	exilesAttrSchema      = "the-fremennik-exiles:schema"
	exilesAttrLetter      = "quest.the_fremennik_exiles.letter-read"
	exilesAttrFreyTold    = "quest.the_fremennik_exiles.freygerd-told"
	exilesAttrYoungFound  = "quest.the_fremennik_exiles.youngling-found"
	exilesAttrYoungKilled = "quest.the_fremennik_exiles.youngling-killed"
	exilesAttrSand        = "quest.the_fremennik_exiles.sand-searched"
	exilesAttrShieldInfo  = "quest.the_fremennik_exiles.shield-info"
	exilesAttrGlassInfo   = "quest.the_fremennik_exiles.glass-info"
	exilesAttrRockInfo    = "quest.the_fremennik_exiles.rock-info"
	exilesAttrSigilInfo   = "quest.the_fremennik_exiles.sigil-info"
	exilesAttrBardurGot   = "quest.the_fremennik_exiles.bardur-got"
	exilesAttrRockTried   = "quest.the_fremennik_exiles.rock-attempted"
	exilesAttrPeerForgot  = "quest.the_fremennik_exiles.peer-forgot"
	exilesAttrRockGone    = "quest.the_fremennik_exiles.rock-gone"
	exilesAttrShieldGiven = "quest.the_fremennik_exiles.shield-given"
	exilesAttrKills       = "quest.the_fremennik_exiles.basilisk-kills"
	exilesAttrMarketStart = "quest.the_fremennik_exiles.market-started"
	exilesAttrTyphorDead  = "quest.the_fremennik_exiles.typhor-dead"
	exilesAttrJormDead    = "quest.the_fremennik_exiles.jormungand-dead"
	exilesAttrPuzzleOpen  = "quest.the_fremennik_exiles.puzzle-open"
	exilesAttrPuzzleSol   = "quest.the_fremennik_exiles.puzzle-solution"
	exilesAttrPuzzleTries = "quest.the_fremennik_exiles.puzzle-attempts"
	exilesAttrPuzzleGuess = "quest.the_fremennik_exiles.puzzle-guess"
	exilesKegTailVariant  = "making-v-s-shield-making-the-shield-brundt-with-v-s-shield-without-two-kegs-of-beer-bringing-the-kegs-afterwards"
	exilesSecondKegStep   = "F4atZx"
	exilesSecondKegLine   = "The chieftain quickly drinks the second keg and stumbles off."
	exilesBasiliskTarget  = 31
	exilesLockGroup       = 622
	exilesLockTargetUID   = 161<<16 | 16
	exilesLockVBSlot      = 9477
	exilesLockVBAttempts  = 9481
	exilesLockVBFeedback  = 9482
	exilesPuzzleMaxTries  = 8
	exilesSupportMiddle   = 2253
	exilesCentralDoor     = 8967
)

var (
	exilesBrundtIDs = map[int]bool{
		8048: true, 8145: true, 8153: true, 8161: true, 8169: true,
		9263: true, 9265: true, 9266: true, 9267: true, 9268: true,
		9278: true, 9279: true, 3926: true, 7318: true, 9269: true,
	}
	exilesAskeladdenIDs = map[int]bool{8402: true, 8403: true, 8404: true, 8405: true}
	exilesPeerIDs       = map[int]bool{exilesPeer: true, exilesPeer2: true}
	exilesTorfinnIDs    = map[int]bool{8131: true, 10403: true, 10404: true, 10405: true, 10406: true}
	exilesThorodIDs     = map[int]bool{1094: true, 5526: true}
	exilesMariaIDs      = map[int]bool{1882: true, 1883: true}
	exilesMordIDs       = map[int]bool{1900: true, 1940: true}
	exilesSailorIDs     = map[int]bool{exilesSailor: true, exilesSailor2: true}
	exilesHaskellIDs    = map[int]bool{exilesHaskell: true, exilesHaskell2: true, exilesHaskell3: true}
	exilesMarketIDs     = map[int]bool{9283: true, 9284: true, 9285: true, 9286: true}
	exilesMonstrousIDs  = map[int]bool{9287: true, 9288: true}
	exilesTyphorIDs     = map[int]bool{exilesTyphor: true, exilesTyphor2: true}
	exilesJormIDs       = map[int]bool{9289: true, 9290: true, 9291: true, 9292: true}
	exilesLetterItems   = []int{exilesItemLetter, exilesItemLetter2}
	exilesShieldItems   = []int{exilesItemFremShield, exilesItemFremShield2}
	exilesVsShieldItems = []int{24265, exilesItemVsShield, 24267}
	exilesKegItems      = []int{exilesItemKeg, exilesItemKeg2}
	exilesRodItems      = []int{307, 308, 309, 310, 11323}
	exilesSandPitIDs    = map[int]bool{37391: true, 37392: true, 4373: true}
	exilesRockslideIDs  = map[int]bool{37395: true, 37396: true, 20091: true}
	exilesBoxesIDs      = map[int]bool{37398: true, 37399: true, 20092: true}
	exilesSmallGeyser   = map[int]bool{37400: true, 37401: true, 20093: true}
	exilesLargeGeyser   = map[int]bool{37402: true, 37403: true, 20094: true}
	exilesBoatIDs       = map[int]bool{37406: true, 37407: true, 37408: true, 37432: true}
	exilesCaveIDs       = map[int]bool{37409: true, 37410: true, 37433: true}
	exilesAnvilIDs      = map[int]bool{2031: true, 2672: true, 2097: true}
	exilesSupportIDs    = map[int]bool{2250: true, 2253: true, 2256: true}

	exilesWaterbirthLanding = game.Location{X: 2545, Y: 3760, Z: 0}
	exilesJarvaldPier       = game.Location{X: 2641, Y: 3709, Z: 0}
	exilesMarketTiles       = []game.Location{
		{X: 2660, Y: 3648, Z: 0}, {X: 2665, Y: 3652, Z: 0}, {X: 2670, Y: 3648, Z: 0},
		{X: 2655, Y: 3655, Z: 0}, {X: 2675, Y: 3658, Z: 0}, {X: 2668, Y: 3658, Z: 0},
	}
	exilesPrisonEntry  = game.Location{X: 2455, Y: 10390, Z: 0}
	exilesPrisonTyphor = game.Location{X: 2458, Y: 10380, Z: 0}
	exilesPrisonJorm   = game.Location{X: 2452, Y: 10373, Z: 0}
	exilesLonghall     = game.Location{X: 2659, Y: 3665, Z: 0}
	exilesRellekkaPort = game.Location{X: 2625, Y: 3692, Z: 0}
	exilesIsland       = game.Location{X: 2472, Y: 3994, Z: 0}
	exilesRuneNames    = []string{"Air", "Water", "Earth", "Fire", "Astral", "Cosmic"}
)

type fremennikExiles struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	startMenu   map[*game.Player]bool
	sailing     map[*game.Player]bool
	celebrating map[*game.Player]bool
	jormPhase   map[*game.Player]bool
	tracked     map[*game.Player]map[string]*game.NPC
	market      map[*game.Player][]*game.NPC
}

func (q *fremennikExiles) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func (q *fremennikExiles) setStage(p *game.Player, value int) {
	if q.stageOf(p) == value {
		return
	}
	q.quest.SetStage(p, value)
	p.SetAttribute(exilesAttrSchema, 1)
	q.syncVarbits(p)
	q.syncQuestNpcs(p)
}

func exilesMigrateStage(stage int) int {
	switch {
	case stage <= 0:
		return 0
	case stage <= 14:
		return exilesStageStarted
	case stage <= 29:
		return exilesStageInvestig
	case stage <= 34:
		return exilesStageReported
	case stage <= 49:
		return exilesStageExiled
	case stage <= 60:
		return exilesStageComponents
	case stage <= 65:
		return exilesStageShieldGive
	case stage <= 79:
		return exilesStageMarket
	case stage <= 85:
		return exilesStageBoat
	case stage <= 95:
		return exilesStageDoorTold
	case stage <= 99:
		return exilesStageDoorOpen
	case stage <= 115:
		return exilesStagePrison
	case stage <= 119:
		return exilesStageJormDead
	case stage <= 129:
		return exilesStageCelebrate
	}
	return exilesStageComplete
}

func (q *fremennikExiles) migrateSave(p *game.Player) {
	if p81Attr(p, exilesAttrSchema) >= 1 {
		return
	}
	if migrated := exilesMigrateStage(q.stageOf(p)); migrated != q.stageOf(p) {
		q.quest.SetStage(p, migrated)
	}
	p.SetAttribute(exilesAttrSchema, 1)
}

func exilesHasAny(p *game.Player, ids []int) bool {
	for _, id := range ids {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func exilesTakeAny(p *game.Player, ids []int) bool {
	for _, id := range ids {
		if p81Has(p, id, 1) {
			p81Delete(p, id, 1)
			return true
		}
	}
	return false
}

func exilesAnywhere(p *game.Player, ids []int) bool {
	for _, id := range ids {
		if k132aOwns(p, id) {
			return true
		}
	}
	return false
}

func (q *fremennikExiles) meetsRequirements(p *game.Player) bool {
	return k132aQuestComplete(q.rt, p, "the_fremennik_isles") &&
		k132aQuestComplete(q.rt, p, "lunar_diplomacy") &&
		k132aQuestComplete(q.rt, p, "mountain_daughter") &&
		k132aQuestComplete(q.rt, p, "heroes_quest") &&
		p.Skills().MaxLevel(game.SkillCrafting) >= 65 &&
		p.Skills().MaxLevel(game.SkillSlayer) >= 60 &&
		p.Skills().MaxLevel(game.SkillSmithing) >= 60 &&
		p.Skills().MaxLevel(game.SkillFishing) >= 60 &&
		p.Skills().MaxLevel(game.SkillRunecrafting) >= 55
}

func (q *fremennikExiles) isExiled(p *game.Player) bool {
	stage := q.stageOf(p)
	return stage >= exilesStageExiled && stage < exilesStageMarket
}

func (q *fremennikExiles) info(p *game.Player, attr string) int { return p81Attr(p, attr) }

func (q *fremennikExiles) setInfo(p *game.Player, attr string, varbit, value int) {
	p.SetAttribute(attr, value)
	pogSendVarbit(p, varbit, value)
}

func (q *fremennikExiles) killPoints(p *game.Player) int { return p81Attr(p, exilesAttrKills) }

func (q *fremennikExiles) setKillPoints(p *game.Player, value int) int {
	if value < 0 {
		value = 0
	}
	if value > exilesBasiliskTarget {
		value = exilesBasiliskTarget
	}
	p.SetAttribute(exilesAttrKills, value)
	pogSendVarbit(p, exilesVBKills, value)
	return value
}

func (q *fremennikExiles) syncVarbits(p *game.Player) {
	pogSendVarbit(p, exilesVBYoungKill, boolInt(p81Flag(p, exilesAttrYoungKilled)))
	pogSendVarbit(p, exilesVBLetter, boolInt(p81Flag(p, exilesAttrLetter)))
	pogSendVarbit(p, exilesVBShieldInfo, q.info(p, exilesAttrShieldInfo))
	pogSendVarbit(p, exilesVBGlassInfo, q.info(p, exilesAttrGlassInfo))
	pogSendVarbit(p, exilesVBRockInfo, q.info(p, exilesAttrRockInfo))
	pogSendVarbit(p, exilesVBSigilInfo, q.info(p, exilesAttrSigilInfo))
	pogSendVarbit(p, exilesVBKills, q.killPoints(p))
	pogSendVarbit(p, exilesVBFreyTold, q.info(p, exilesAttrFreyTold))
	pogSendVarbit(p, exilesVBYoungFound, boolInt(p81Flag(p, exilesAttrYoungFound)))
	pogSendVarbit(p, exilesVBBallad, boolInt(q.quest.IsComplete(p)))
	pogSendVarbit(p, exilesVBRockGone, boolInt(p81Flag(p, exilesAttrRockGone)))
	pogSendVarbit(p, exilesVBShieldGive, boolInt(p81Flag(p, exilesAttrShieldGiven)))
}

func (q *fremennikExiles) ferry(p *game.Player, route string, fallback game.Location) {
	request := &FerriesTravelEvent{Player: p, Route: route}
	q.api.EmitCustomEvent("ferries:travel", request)
	if !request.Handled {
		p81Move(p, fallback)
	}
}

func (q *fremennikExiles) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, exilesPage, variant, nil)
}

// ---- spawns ----

func (q *fremennikExiles) syncTracked(p *game.Player, key string, id int, loc game.Location, spawn bool) *game.NPC {
	tracked := q.tracked[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		q.tracked[p] = tracked
	}
	existing := tracked[key]
	if !spawn {
		if existing != nil && existing.IsRegistered() {
			q.api.RemoveNpc(existing)
		}
		delete(tracked, key)
		return nil
	}
	if existing != nil && existing.IsRegistered() && existing.ID == id {
		return existing
	}
	if existing != nil && existing.IsRegistered() {
		q.api.RemoveNpc(existing)
	}
	npc := p81SpawnOwner(q.api, id, loc, p)
	if npc != nil {
		tracked[key] = npc
	}
	return npc
}

func (q *fremennikExiles) trackedNPC(p *game.Player, key string) *game.NPC {
	return q.tracked[p][key]
}

func (q *fremennikExiles) syncQuestNpcs(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	stage := q.stageOf(p)
	q.syncTracked(p, "jarvald", exilesJarvald, exilesJarvaldPier, q.isExiled(p))
	q.syncTracked(p, "askeladden", exilesAskeladden,
		game.Location{X: 2663, Y: 3654, Z: 0}, q.isExiled(p))
	q.syncTracked(p, "fossegrimen", exilesFossegrimen,
		game.Location{X: 2626, Y: 3598, Z: 0},
		q.isExiled(p) && stage >= exilesStageComponents)
	q.syncTracked(p, "ballad-singer", exilesBalladSinger,
		game.Location{X: 2659, Y: 3683, Z: 0},
		stage >= exilesStageCelebrate && stage < exilesStageComplete)
	if stage >= exilesStageFight && stage < exilesStageBoat && !q.marketWaveAlive(p) {
		q.spawnMarketWave(p)
	}
	if stage >= exilesStagePrison && stage < exilesStageJormDead {
		if !p81Flag(p, exilesAttrTyphorDead) {
			q.ensurePrisonScene(p)
		} else if !p81Flag(p, exilesAttrJormDead) {
			q.ensureJormungand(p)
		}
	}
}

func (q *fremennikExiles) ensurePrisonScene(p *game.Player) {
	q.syncTracked(p, "bakuna", exilesBakuna, game.Location{X: 2458, Y: 10385, Z: 0}, true)
	q.syncTracked(p, "vritra", exilesVritra, game.Location{X: 2452, Y: 10380, Z: 0}, true)
	q.syncTracked(p, "typhor", exilesTyphor2, exilesPrisonTyphor, true)
}

func (q *fremennikExiles) ensureJormungand(p *game.Player) {
	q.syncTracked(p, "bakuna", 0, game.Location{}, false)
	q.syncTracked(p, "vritra", 0, game.Location{}, false)
	q.syncTracked(p, "typhor", 0, game.Location{}, false)
	jorm := q.syncTracked(p, "jormungand", exilesJormAttack, exilesPrisonJorm, true)
	if jorm != nil {
		jorm.SetFace(game.DirNorth)
	}
	q.startJormPhase(p, jorm)
}

func (q *fremennikExiles) startJormPhase(p *game.Player, jorm *game.NPC) {
	if jorm == nil || q.jormPhase[p] {
		return
	}
	q.jormPhase[p] = true
	q.scenes.Later(p, 15, func() { q.gazeAt(p, jorm) })
	q.scenes.Later(p, 45, func() { q.gazeAt(p, jorm) })
}

func (q *fremennikExiles) gazeAt(p *game.Player, jorm *game.NPC) {
	stage := q.stageOf(p)
	if stage < exilesStageJormPhase || stage >= exilesStageJormDead {
		return
	}
	if jorm == nil || !jorm.IsRegistered() || q.trackedNPC(p, "jormungand") == nil {
		return
	}
	p.SendMessage("<col=ef1020>The Jormungand gazes upon you!</col>")
	p.SendMessage("Brundt the Chieftain|Don't look at him Dalkar!")
	p.SendMessage("<col=ef1020>The gaze of the Jormungand drains you!</col>")
	for _, skill := range []int{game.SkillMagic, game.SkillDefence} {
		current := p.Skills().CurrentLevel(skill)
		drain := current / 20
		if drain < 1 {
			drain = 1
		}
		next := current - drain
		if next < 1 {
			next = 1
		}
		p.Skills().SetCurrentLevelCombat(skill, next)
	}
}

func (q *fremennikExiles) clearMarketNpcs(p *game.Player) {
	for _, npc := range q.market[p] {
		if npc != nil && npc.IsRegistered() {
			q.api.RemoveNpc(npc)
		}
	}
	delete(q.market, p)
}

func (q *fremennikExiles) marketWaveAlive(p *game.Player) bool {
	for _, npc := range q.market[p] {
		if npc != nil && npc.IsRegistered() && npc.CurrentHitpoints() > 0 {
			return true
		}
	}
	return false
}

func (q *fremennikExiles) spawnMarketWave(p *game.Player) {
	q.clearMarketNpcs(p)
	var wave []*game.NPC
	for i, tile := range exilesMarketTiles {
		id := exilesBasilisk
		if i == len(exilesMarketTiles)-1 {
			id = exilesMonstrous
		}
		if npc := p81SpawnOwner(q.api, id, tile, p); npc != nil {
			if coordinator := npc.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(4)
			}
			wave = append(wave, npc)
		}
	}
	q.market[p] = wave
}

func (q *fremennikExiles) startMarketFight(p *game.Player) {
	p.SetAttribute(exilesAttrMarketStart, true)
	q.setStage(p, exilesStageFight)
	q.playInvasionScene(p)
	q.spawnMarketWave(p)
	q.setStage(p, exilesStageInvasion)
	p.SendMessage("Basilisks pour into the Rellekka market!")
}

func (q *fremennikExiles) playInvasionScene(p *game.Player) {
	q.scenes.Fade(p, true)
	q.scenes.Controls(p, true, true)
	q.scenes.Later(p, 2, func() {
		q.scenes.Camera(p, CameraTile{2659, 3665, 600}, CameraTile{2659, 3670, 100},
			CameraRates{Rate: 0, Rate2: 100})
	})
	q.scenes.Later(p, 4, func() {
		q.scenes.Camera(p, CameraTile{2655, 3670, 600}, CameraTile{2659, 3675, 100},
			CameraRates{Rate: 1, Rate2: 50})
	})
	q.scenes.Later(p, 6, func() {
		q.scenes.Camera(p, CameraTile{2659, 3675, 600}, CameraTile{2659, 3669, 100},
			CameraRates{Rate: 1, Rate2: 50})
	})
	q.scenes.Later(p, 8, func() { q.scenes.Fade(p, false) })
	q.scenes.Later(p, 11, func() {
		q.scenes.CloseFade(p)
		q.scenes.Controls(p, false, false)
	})
}

// ---- variant selection ----

func (q *fremennikExiles) exileOnly(p *game.Player, variant string) string {
	if q.isExiled(p) {
		return variant
	}
	return ""
}

func (q *fremennikExiles) freygerdVariant(p *game.Player) string {
	stage := q.stageOf(p)
	if stage < exilesStageStarted || stage >= exilesStageExiled {
		return ""
	}
	if stage < exilesStageBriefed {
		q.setStage(p, exilesStageBriefed)
		stage = exilesStageBriefed
	}
	if stage < exilesStageInvestig {
		q.setStage(p, exilesStageInvestig)
		return "investigating-the-disturbance-freygerd"
	}
	if stage < exilesStageReported {
		if exilesHasAny(p, exilesLetterItems) {
			exilesTakeAny(p, exilesLetterItems)
			p81Delete(p, exilesItemGland, 1)
			p81Delete(p, exilesItemFang, 1)
			q.setInfo(p, exilesAttrFreyTold, exilesVBFreyTold, 1)
			q.setStage(p, exilesStageReported)
			return "investigating-the-disturbance-after-acquiring-the-unsealed-letter-freygerd"
		}
		return "investigating-the-disturbance-freygerd-again"
	}
	if q.info(p, exilesAttrFreyTold) >= 2 {
		return "investigating-the-disturbance-after-acquiring-the-unsealed-letter-freygerd-again-freygerd-after-telling-her-about-the-basilisk"
	}
	return "investigating-the-disturbance-after-acquiring-the-unsealed-letter-freygerd-again"
}

func (q *fremennikExiles) reesoVariant(p *game.Player) string {
	stage := q.stageOf(p)
	if stage < exilesStageStarted || stage >= exilesStageExiled {
		return ""
	}
	if stage < exilesStageBriefed {
		q.setStage(p, exilesStageBriefed)
		stage = exilesStageBriefed
	}
	if stage < exilesStageInvestig {
		q.setStage(p, exilesStageInvestig)
		return "investigating-the-disturbance-reeso"
	}
	if stage >= exilesStageReported {
		return "investigating-the-disturbance-after-acquiring-the-unsealed-letter-reeso-again"
	}
	if exilesHasAny(p, exilesLetterItems) {
		return "investigating-the-disturbance-after-acquiring-the-unsealed-letter-reeso"
	}
	return "investigating-the-disturbance-reeso-again"
}

func (q *fremennikExiles) bardurVariant(p *game.Player) string {
	stage := q.stageOf(p)
	if stage < exilesStageExiled || stage >= exilesStageMarket {
		return ""
	}
	if stage < exilesStageComponents {
		return "being-exiled-bardur"
	}
	if p81Flag(p, exilesAttrBardurGot) {
		return "making-v-s-shield-fremennik-shield-bardur-after-receiving-a-fremennik-shield-from-him"
	}
	return "making-v-s-shield-fremennik-shield-bardur"
}

func (q *fremennikExiles) babaYagaVariant(p *game.Player) string {
	stage := q.stageOf(p)
	if stage < exilesStageComponents || stage >= exilesStageMarket {
		return ""
	}
	switch info := q.info(p, exilesAttrGlassInfo); {
	case info >= 2:
		return "making-v-s-shield-lunar-glass-baba-yaga-again-after-she-imbues-the-molten-glass"
	case info >= 1:
		return "making-v-s-shield-lunar-glass-baba-yaga-again"
	}
	q.setInfo(p, exilesAttrGlassInfo, exilesVBGlassInfo, 1)
	return "making-v-s-shield-lunar-glass-baba-yaga"
}

func (q *fremennikExiles) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID, stage := ctx.Player, ctx.NpcID, q.stageOf(ctx.Player)
	variant := ""
	switch {
	case npcID == exilesFreygerd:
		variant = q.freygerdVariant(p)
	case npcID == exilesReeso:
		variant = q.reesoVariant(p)
	case npcID == exilesBardur:
		variant = q.bardurVariant(p)
	case npcID == exilesBabaYaga:
		variant = q.babaYagaVariant(p)
	case npcID == exilesJarvald || npcID == exilesJarvald2 || npcID == exilesJarvald3:
		if q.isExiled(p) {
			if npcID == exilesJarvald {
				variant = "being-exiled-jarvald-rellekka"
			} else {
				variant = "being-exiled-jarvald-waterbirth-island"
			}
		}
	case exilesTorfinnIDs[npcID]:
		variant = q.exileOnly(p, "being-exiled-torfinn-before-dragon-slayer-ii")
	case exilesThorodIDs[npcID]:
		variant = q.exileOnly(p, "being-exiled-thorodin")
	case npcID == 7306:
		variant = q.exileOnly(p, "being-exiled-falo-the-bard")
	case exilesMariaIDs[npcID]:
		variant = q.exileOnly(p, "being-exiled-maria-gunnars")
	case exilesMordIDs[npcID]:
		variant = q.exileOnly(p, "being-exiled-mord-gunnars")
	case exilesHaskellIDs[npcID]:
		if stage >= exilesStageBoat {
			if npcID == exilesHaskell3 {
				variant = "after-the-fremennik-exiles-island-of-stone"
			} else {
				variant = "after-the-fremennik-exiles-rellekka"
			}
		}
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(exilesPage, variant)
}

// ---- Brundt and shared Talk-to overrides ----

func (q *fremennikExiles) kegTailSteps() []definition.DialogueStep {
	record := q.rt.transcriptRecord(exilesPage)
	if record == nil {
		return nil
	}
	raw := record.Variants[exilesKegTailVariant]
	start := -1
	for i, step := range raw {
		if step.HasPlayer && step.PlayerText == "Hey!" {
			start = i
			break
		}
	}
	if start < 0 {
		return nil
	}
	out := make([]definition.DialogueStep, 0, len(raw)-start)
	for _, step := range raw[start:] {
		if step.ID == exilesSecondKegStep {
			step = definition.DialogueStep{
				Type: "message", Text: exilesSecondKegLine, HasText: true, ID: step.ID,
			}
		}
		out = append(out, step)
	}
	return out
}

func (q *fremennikExiles) brundtVariant(p *game.Player, npcID int) (string, func([]definition.DialogueStep) []definition.DialogueStep) {
	stage := q.stageOf(p)
	if stage == exilesStageKegsDrunk &&
		(npcID == exilesBrundtSE || npcID == exilesBrundtLonghall) {
		return exilesKegTailVariant, func([]definition.DialogueStep) []definition.DialogueStep {
			return q.kegTailSteps()
		}
	}
	if npcID == exilesBrundtSE {
		if stage < exilesStageExiled || stage >= exilesStageMarket {
			return "", nil
		}
		if stage < exilesStageExBriefed {
			q.setStage(p, exilesStageExBriefed)
			return "undoing-the-exilement-brundt", nil
		}
		if stage < exilesStageComponents {
			return "undoing-the-exilement-brundt-again", nil
		}
		if stage < exilesStageShieldGive {
			for _, id := range exilesVsShieldItems {
				if k132aBanked(p, id) {
					return "making-v-s-shield-making-the-shield-brundt-with-v-s-shield-in-the-bank", nil
				}
			}
			if !exilesHasAny(p, exilesVsShieldItems) {
				return "undoing-the-exilement-brundt-again", nil
			}
			return "making-v-s-shield-making-the-shield-brundt-with-v-s-shield-without-two-kegs-of-beer", nil
		}
		if q.kegCount(p) >= 2 {
			return "making-v-s-shield-making-the-shield-brundt-with-v-s-shield-and-two-kegs-of-beer",
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					out := []definition.DialogueStep{}
					for _, step := range steps {
						if step.Type != "jump" {
							out = append(out, step)
						}
					}
					return append(out, q.kegTailSteps()...)
				}
		}
		return exilesKegTailVariant, nil
	}
	if npcID == exilesBrundtDoor {
		if stage < exilesStageBoat || stage >= exilesStagePrison {
			return "", nil
		}
		if stage < exilesStageDoorTold {
			q.setStage(p, exilesStageDoorTold)
			return "island-of-stone-brundt", nil
		}
		if stage < exilesStageDoorOpen {
			return "island-of-stone-brundt-brundt-again", nil
		}
		if stage == exilesStageDoorOpen {
			return "island-of-stone-brundt-unlocking-the-door", nil
		}
		return "island-of-stone-brundt-again-after-unlocking-the-door", nil
	}
	if npcID == exilesBrundtPrison {
		if stage < exilesStagePrison || stage >= exilesStageJormDead {
			return "", nil
		}
		return "island-of-stone-brundt-again-after-unlocking-the-door-going-into-jormungand-s-prison", nil
	}
	// The longhall Brundt.
	switch {
	case stage <= 0:
		if npcID == exilesBrundtLonghall &&
			k132aQuestComplete(q.rt, p, "lunar_diplomacy") &&
			!k132aOwns(p, exilesItemSeal) {
			return "", nil
		}
		if !q.meetsRequirements(p) {
			return "", nil
		}
		return "starting-out-brundt-the-chieftain", nil
	case stage < exilesStageInvestig:
		return "starting-out-brundt-the-chieftain-when-talked-to-again-before-going-to-investigate", nil
	case stage < exilesStageExiled:
		return "investigating-the-disturbance-after-acquiring-the-unsealed-letter-brundt", nil
	case stage < exilesStageMarket:
		return "being-exiled-brundt", nil
	case stage < exilesStageBoat:
		if stage == exilesStageMarket && !p81Flag(p, exilesAttrMarketStart) {
			return "basilisks-in-the-market-brundt", nil
		}
		return "basilisks-in-the-market-brundt-again", nil
	case stage == exilesStageBoat:
		return "basilisks-in-the-market-brundt-again-after-killing-enough-basilisks", nil
	case stage >= exilesStageCelebrate && stage < exilesStageComplete:
		return "longhall-celebration", nil
	case stage >= exilesStageComplete:
		if k132aQuestComplete(q.rt, p, "lunar_diplomacy") && !k132aOwns(p, exilesItemSeal) {
			return "", nil
		}
		return "standard-dialogue-after-the-fremennik-exiles", nil
	}
	return "", nil
}

func (q *fremennikExiles) kegCount(p *game.Player) int {
	count := 0
	for _, id := range exilesKegItems {
		count += p.Inventory().GetAmount(id)
	}
	return count
}

func (q *fremennikExiles) talksToMyQuest(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, npcID := event.Player, event.NpcID
	switch {
	case exilesBrundtIDs[npcID]:
		variant, selectFn := q.brundtVariant(p, npcID)
		if variant == "" {
			return false
		}
		if variant == "starting-out-brundt-the-chieftain" {
			q.startMenu[p] = true
		}
		return q.rt.startTranscriptSelect(p, npcID, exilesPage, variant, event.NPC, selectFn)
	case npcID == exilesBabaYaga:
		variant := q.babaYagaVariant(p)
		if variant == "" {
			return false
		}
		return q.play(p, npcID, variant)
	case exilesPeerIDs[npcID]:
		if !q.isExiled(p) || q.stageOf(p) < exilesStageComponents ||
			!p81Flag(p, exilesAttrRockTried) || p81Flag(p, exilesAttrPeerForgot) {
			return false
		}
		return q.play(p, npcID, "making-v-s-shield-polishing-rock-peer-the-seer")
	case exilesAskeladdenIDs[npcID]:
		if !q.isExiled(p) {
			return false
		}
		return q.play(p, npcID, "being-exiled-askeladden")
	case exilesSailorIDs[npcID]:
		if !q.isExiled(p) {
			return false
		}
		variant := "being-exiled-sailor-miscellania"
		if npcID == exilesSailor2 {
			variant = "being-exiled-sailor-rellekka"
		}
		return q.play(p, npcID, variant)
	case npcID == exilesFossegrimen:
		if !q.isExiled(p) || q.stageOf(p) < exilesStageComponents {
			return false
		}
		return q.play(p, npcID, "making-v-s-shield-v-sigil-fossegrimen")
	}
	return false
}

// ---- conditions ----

func (q *fremennikExiles) glovesEquipped(p *game.Player) bool {
	item := p.Equipment().ItemAt(game.HandsSlot)
	return item.ID() == exilesItemIceGloves || item.ID() == exilesItemSmithGloves
}

func (q *fremennikExiles) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	freeSlot := p81FreeSlots(p) > 0
	hasLetter := exilesHasAny(p, exilesLetterItems)
	switch event.StepID {
	case "GCFS54", "8Q-E67":
		return p81Answer(!freeSlot)
	case "KGOb__", "c5H4CI":
		return p81Answer(freeSlot)
	case "1QUfx_":
		return p81Answer(hasLetter)
	case "DYv8e2":
		return p81Answer(!hasLetter && !freeSlot)
	case "1STYgW", "IRogRM":
		return p81Answer(!hasLetter)
	case "eFLDx5":
		return p81Answer(!p81Flag(p, exilesAttrLetter))
	case "C5vRKR":
		return p81Answer(p81Flag(p, exilesAttrLetter))
	case "1dygsA":
		return p81Answer(exilesHasAny(p, exilesShieldItems))
	case "rNkcIz":
		return p81Answer(!exilesHasAny(p, exilesShieldItems))
	case "0Ac_mq":
		return p81Answer(exilesAnywhere(p, exilesShieldItems))
	case "3ppJYa":
		return p81Answer(!exilesAnywhere(p, exilesShieldItems))
	case "hia57h", "L9f-vG", "yj3IxO":
		return p81Answer(!p81Has(p, exilesItemMoltenGlass, 1))
	case "ffjoLb", "tEOn3E", "OQRvzn":
		return p81Answer(p81Has(p, exilesItemMoltenGlass, 1))
	case "wh85o9", "puIcJz":
		return p81Answer(!p81Has(p, exilesItemGlassI, 1))
	case "HVD0O6":
		return p81Answer(p81Has(p, exilesItemGlassI, 1) && !p81Has(p, exilesItemAstralRune, 100))
	case "Bsq0Q6":
		return p81Answer(p81Has(p, exilesItemGlassI, 1) && p81Has(p, exilesItemAstralRune, 100))
	case "Mw2A_K":
		return p81Answer(p81Has(p, exilesItemGlassI, 1))
	case "7Qi3Ua":
		return p81Answer(k132aOwns(p, exilesItemLunarGlass))
	case "4wwkfk", "upcKPL":
		return p81Answer(!p81Has(p, exilesItemPetRock, 1))
	case "mZk-yK", "tOBGEa":
		return p81Answer(p81Has(p, exilesItemPetRock, 1))
	case "pqQg4L":
		return p81Answer(!p81Flag(p, exilesAttrRockGone))
	case "k6qIvx":
		return p81Answer(p81Flag(p, exilesAttrRockGone))
	case "G99VCG":
		return p81Answer(!q.glovesEquipped(p))
	case "cvO2CX":
		return p81Answer(!p81Has(p, exilesItemIceGloves, 1) && !p81Has(p, exilesItemSmithGloves, 1))
	case "k4hbGi":
		return p81Answer(p81Has(p, exilesItemIceGloves, 1) || p81Has(p, exilesItemSmithGloves, 1))
	case "rrj50Q":
		return p81Answer(q.glovesEquipped(p))
	case "O4HyUr":
		return p81Answer(p81Has(p, exilesItemPolishRock, 1))
	case "gsF60N":
		return p81Answer(k132aBanked(p, exilesItemPolishRock))
	case "Q7HhQQ":
		return p81Answer(p.Inventory().GetAmount(exilesItemLunarBar) < 3)
	case "C4wsVN":
		return p81Answer(p.Inventory().GetAmount(exilesItemLunarBar) >= 3)
	case "zuvNDl":
		return p81Answer(!p81Has(p, exilesItemSigil, 1))
	case "-DcC04":
		return p81Answer(p81Has(p, exilesItemSigil, 1))
	case "wOTBii":
		return p81Answer(!p81Has(p, exilesItemPipe, 1))
	case "3gyYTy":
		return p81Answer(p81Has(p, exilesItemPipe, 1))
	case "C6zHQ6", "DLVETM":
		return p81Answer(false)
	}
	return nil
}

// ---- actions ----

func (q *fremennikExiles) finishCelebration(p *game.Player) {
	if q.quest.IsComplete(p) {
		return
	}
	if q.stageOf(p) < exilesStageFinishing {
		q.setStage(p, exilesStageFinishing)
	}
	q.quest.Complete(p, CompleteOptions{})
	q.scenes.Controls(p, false, false)
}

func (q *fremennikExiles) findYoungling(p *game.Player) {
	if npc := q.trackedNPC(p, "youngling"); npc != nil && npc.IsRegistered() {
		return
	}
	q.syncTracked(p, "youngling", exilesYoungling, game.Location{X: 2668, Y: 3706, Z: 0}, true)
	p.SetAttribute(exilesAttrYoungFound, true)
	pogSendVarbit(p, exilesVBYoungFound, 1)
}

func (q *fremennikExiles) buyShield(p *game.Player, event *game.NpcDialogueActionEvent) {
	if !p81Has(p, exilesItemCoins, exilesShieldPrice) {
		p.SendMessage("You don't have 150,000 coins.")
		event.Handled, event.End = true, true
		return
	}
	// Paying with the whole stack frees its slot.
	if p81FreeSlots(p) < 1 && p.Inventory().GetAmount(exilesItemCoins) > exilesShieldPrice {
		p.SendMessage("You don't have enough inventory space.")
		event.Handled, event.End = true, true
		return
	}
	p81Delete(p, exilesItemCoins, exilesShieldPrice)
	p81Give(p, exilesItemFremShield, 1)
	p.SetAttribute(exilesAttrBardurGot, true)
	q.setInfo(p, exilesAttrShieldInfo, exilesVBShieldInfo, 1)
}

func (q *fremennikExiles) receiveCharmedShield(p *game.Player) {
	ring := p.Equipment().ItemAt(game.RingSlot).ID()
	if ring != exilesItemCharos && !p81Has(p, exilesItemCharos, 1) {
		p.SendMessage("Bardur is not charmed - the Ring of Charos(a) would help.")
		return
	}
	if !exilesHasAny(p, exilesShieldItems) {
		p81GiveOrDrop(p, exilesItemFremShield)
	}
	p.SetAttribute(exilesAttrBardurGot, true)
	q.setInfo(p, exilesAttrShieldInfo, exilesVBShieldInfo, 1)
}

func (q *fremennikExiles) dropPetRock(p *game.Player) {
	if p81Flag(p, exilesAttrRockGone) || !p81Has(p, exilesItemPetRock, 1) {
		return
	}
	p81Delete(p, exilesItemPetRock, 1)
	p.SetAttribute(exilesAttrRockGone, true)
	pogSendVarbit(p, exilesVBRockGone, 1)
}

func (q *fremennikExiles) collectPolishingRock(p *game.Player) {
	if !q.glovesEquipped(p) {
		p.SendMessage("The geyser is too hot to reach into without ice gloves.")
		return
	}
	if !exilesHasAny(p, exilesRodItems) {
		p.SendMessage("You need a fishing rod to reach into the geyser.")
		return
	}
	if p81Flag(p, exilesAttrRockGone) {
		p.SetAttribute(exilesAttrRockGone, false)
		pogSendVarbit(p, exilesVBRockGone, 0)
	}
	if !p81Has(p, exilesItemPolishRock, 1) {
		p81Give(p, exilesItemPolishRock, 1)
	}
	q.setInfo(p, exilesAttrRockInfo, exilesVBRockInfo, 3)
}

func (q *fremennikExiles) makeShield(p *game.Player) {
	if !p81Has(p, exilesItemPipe, 1) {
		p.SendMessage("You need a glassblowing pipe to work the lunar glass.")
		return
	}
	if !exilesTakeAny(p, exilesShieldItems) {
		return
	}
	p81Delete(p, exilesItemLunarGlass, 1)
	p81Delete(p, exilesItemPolishRock, 1)
	p81Delete(p, exilesItemSigilE, 1)
	if !p81Has(p, exilesItemPetRock, 1) {
		p81Give(p, exilesItemPetRock, 1)
	}
	p81Give(p, exilesItemVsShield, 1)
}

func (q *fremennikExiles) handShieldToBrundt(p *game.Player) {
	exilesTakeAny(p, exilesVsShieldItems)
	p.SetAttribute(exilesAttrShieldGiven, true)
	pogSendVarbit(p, exilesVBShieldGive, 1)
	q.setStage(p, exilesStageShieldGive)
}

func (q *fremennikExiles) drinkKegs(p *game.Player) {
	if q.stageOf(p) != exilesStageKegsReq || q.kegCount(p) < 2 {
		return
	}
	remaining := 2
	for _, id := range exilesKegItems {
		take := remaining
		if have := p.Inventory().GetAmount(id); take > have {
			take = have
		}
		if take > 0 {
			p81Delete(p, id, take)
			remaining -= take
		}
	}
	q.setStage(p, exilesStageKegsDrunk)
}

func (q *fremennikExiles) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "GlBLqd":
		if !p81Has(p, exilesItemGland, 1) {
			p81Give(p, exilesItemGland, 1)
		}
	case "VS6v4T":
		if !p81Has(p, exilesItemFang, 1) {
			p81Give(p, exilesItemFang, 1)
		}
	case "2ifb16":
		q.findYoungling(p)
	case "-FwZ36", "7GSRhQ":
		if !exilesHasAny(p, exilesLetterItems) {
			p81Give(p, exilesItemLetter, 1)
		}
	case "3GZ_6N":
		if exilesBrundtIDs[event.NPCID] && q.stageOf(p) < exilesStageExiled {
			q.setStage(p, exilesStageExiled)
		}
	case "0vNIwJ":
		q.buyShield(p, event)
	case "rVPVWw":
		q.receiveCharmedShield(p)
	case "RavOEl":
		if !p81Has(p, exilesItemPetRock, 1) && !p81Flag(p, exilesAttrRockGone) {
			p81Give(p, exilesItemPetRock, 1)
		}
	case "jql-pN", "GEaVzt", "hsbo5w":
		if p81Has(p, exilesItemMoltenGlass, 1) {
			p81Delete(p, exilesItemMoltenGlass, 1)
			p81Give(p, exilesItemGlassI, 1)
			q.setInfo(p, exilesAttrGlassInfo, exilesVBGlassInfo, 2)
		}
	case "ozZK9D":
		if p81Has(p, exilesItemAstralRune, 100) && p81Has(p, exilesItemGlassI, 1) {
			p81Delete(p, exilesItemGlassI, 1)
			p81Delete(p, exilesItemAstralRune, 100)
			p81Give(p, exilesItemLunarGlass, 1)
		}
	case "E44eQ-":
		if p.Inventory().GetAmount(exilesItemLunarBar) >= 3 {
			p81Delete(p, exilesItemLunarBar, 3)
			if !p81Has(p, exilesItemSigil, 1) {
				p81Give(p, exilesItemSigil, 1)
			}
		}
	case "6KqfTH", "A8Q8So":
		q.dropPetRock(p)
	case "YkBPHX", "RhgQ8J":
		q.collectPolishingRock(p)
	case "hneqPY":
		q.setInfo(p, exilesAttrRockInfo, exilesVBRockInfo, 2)
	case "mOTzCI":
		q.makeShield(p)
	case "jcMyFM":
		q.handShieldToBrundt(p)
	case "CyJ-jx":
		q.drinkKegs(p)
	case "mSB9hO":
		if !exilesHasAny(p, exilesVsShieldItems) {
			p81Give(p, exilesItemVsShield, 1)
		}
		if stage := q.stageOf(p); stage >= exilesStageMarket && stage < exilesStageFight {
			q.setStage(p, exilesStageMarket76)
		}
	case "M7J2_U":
		if stage := q.stageOf(p); stage >= exilesStageMarket && stage < exilesStageFight {
			q.startMarketFight(p)
		}
	case "GciOqM":
		q.clearMarketNpcs(p)
	case "DwWDam":
		q.syncTracked(p, "bakuna", 0, game.Location{}, false)
	case "qY-jfP":
		p.SendMessage("Brundt's item retrieval service isn't available here.")
	case "TxYAiw":
		pogSendVarbit(p, exilesVBBallad, 1)
	case "2pgrdA":
		q.finishCelebration(p)
	case exilesSecondKegStep:
		if q.stageOf(p) == exilesStageKegsDrunk {
			q.setStage(p, exilesStageMarket)
		}
	}
}

// ---- choices ----

func (q *fremennikExiles) finishShieldQuestions(p *game.Player) {
	for _, attr := range []string{
		exilesAttrShieldInfo, exilesAttrGlassInfo, exilesAttrRockInfo, exilesAttrSigilInfo,
	} {
		if q.info(p, attr) < 1 {
			return
		}
	}
	if q.stageOf(p) == exilesStageExBriefed {
		q.setStage(p, exilesStageComponents)
	}
}

func (q *fremennikExiles) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, option := event.Player, event.NPCID, event.Option
	switch {
	case exilesBrundtIDs[npcID]:
		if q.startMenu[p] {
			if option == "Yes." || option == "No." {
				delete(q.startMenu, p)
				if option == "Yes." {
					if !q.meetsRequirements(p) {
						p.SendMessage("You don't meet the requirements for this quest.")
						event.End = true
					} else if q.stageOf(p) == 0 {
						q.setStage(p, exilesStageStarted)
					}
				}
			}
			return
		}
		questions := map[string]struct {
			attr   string
			varbit int
		}{
			"Where can I find a Fremennik Shield?": {exilesAttrShieldInfo, exilesVBShieldInfo},
			"Where can I get Lunar Glass?":         {exilesAttrGlassInfo, exilesVBGlassInfo},
			"How do I make the Polishing Rock?":    {exilesAttrRockInfo, exilesVBRockInfo},
			"How do I make V's Sigil?":             {exilesAttrSigilInfo, exilesVBSigilInfo},
		}
		if question, ok := questions[option]; ok {
			value := q.info(p, question.attr)
			if value < 1 {
				value = 1
			}
			q.setInfo(p, question.attr, question.varbit, value)
			q.finishShieldQuestions(p)
		}
	case npcID == exilesFreygerd:
		if option == "Terrify her with all the details." {
			q.setInfo(p, exilesAttrFreyTold, exilesVBFreyTold, 2)
		} else if option == "Spare her the truth." {
			value := q.info(p, exilesAttrFreyTold)
			if value < 1 {
				value = 1
			}
			q.setInfo(p, exilesAttrFreyTold, exilesVBFreyTold, value)
		}
	case npcID == exilesJarvald || npcID == exilesJarvald2 || npcID == exilesJarvald3:
		if npcID == exilesJarvald && option == "Please Jarvald, it's really important!" {
			q.ferry(p, "waterbirth", exilesWaterbirthLanding)
		} else if npcID != exilesJarvald && option == "Yes please." {
			q.ferry(p, "waterbirth-back", exilesJarvaldPier)
		}
	case exilesSailorIDs[npcID]:
		if npcID == exilesSailor2 && option == "Please, I must get to Miscellania." {
			q.ferry(p, "miscellania", game.Location{X: 2581, Y: 3847, Z: 0})
		} else if npcID == exilesSailor && option == "Let's go!" {
			q.ferry(p, "miscellania-back", exilesJarvaldPier)
		}
	case exilesHaskellIDs[npcID] && option == "Yes please.":
		if npcID == exilesHaskell3 {
			p81Move(p, exilesRellekkaPort)
		} else {
			q.sailToIsland(p)
		}
	}
}

// ---- lines ----

func (q *fremennikExiles) fremennikName(p *game.Player) string {
	// No Go answerer for fremennik-trials:name yet; the
	// display name stands in (royaltrouble.go precedent).
	return p.GetDisplayName()
}

func (q *fremennikExiles) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.Text == "" {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	if strings.Contains(text, "[Fremennik name]") {
		event.Text = strings.ReplaceAll(text, "[Fremennik name]", q.fremennikName(p))
		text = event.Text
	}
	if strings.Contains(event.Text, "[") {
		male := p.Appearance() == nil || p.Appearance().IsMale()
		for _, pair := range [][3]string{
			{"[He/She]", "He", "She"}, {"[he/she]", "he", "she"},
			{"[him/her]", "him", "her"}, {"[his/her]", "his", "her"},
		} {
			replacement := pair[2]
			if male {
				replacement = pair[1]
			}
			event.Text = strings.ReplaceAll(event.Text, pair[0], replacement)
		}
		text = event.Text
	}
	stage := q.stageOf(p)
	switch {
	case npcID == exilesFossegrimen && strings.HasPrefix(text, "There you go! Go forth mighty warrior."):
		if p81Has(p, exilesItemSigil, 1) {
			p81Delete(p, exilesItemSigil, 1)
			p81Give(p, exilesItemSigilE, 1)
			q.setInfo(p, exilesAttrSigilInfo, exilesVBSigilInfo, 2)
		}
	case exilesPeerIDs[npcID] && strings.HasPrefix(text, "Now be gone with you, exile!"):
		p.SetAttribute(exilesAttrPeerForgot, true)
		q.setInfo(p, exilesAttrRockInfo, exilesVBRockInfo, 2)
	case exilesBrundtIDs[npcID] && strings.Contains(text, "Freygerd and Reeso run the sandpit"):
		if stage < exilesStageBriefed {
			q.setStage(p, exilesStageBriefed)
		}
	case exilesBrundtIDs[npcID] && stage == exilesStageReported &&
		strings.HasPrefix(text, "Dalkar, I'm glad"):
		q.setStage(p, exilesStageReportAck)
	case exilesBrundtIDs[npcID] && stage == exilesStageReportAck &&
		strings.HasPrefix(text, "Exactly. Now the Moon Clan"):
		q.setStage(p, exilesStageReportExpl)
	case exilesBrundtIDs[npcID] && stage == exilesStageExiled &&
		strings.HasPrefix(text, "Keep in mind, now that you've been exiled"):
		q.setStage(p, exilesStageExBriefed)
	case exilesBrundtIDs[npcID] && stage == exilesStageExBriefed &&
		strings.HasPrefix(text, "Then you have the Polishing Rock"):
		q.setStage(p, exilesStageComponents)
	case exilesBrundtIDs[npcID] && stage == exilesStageMarket &&
		strings.HasPrefix(text, "Good to see you"):
		q.setStage(p, exilesStageMarket75)
	case exilesBrundtIDs[npcID] && strings.HasPrefix(text, "Return to me with two beers"):
		if stage >= exilesStageShieldGive && stage < exilesStageKegsReq {
			q.setStage(p, exilesStageKegsReq)
		}
	case exilesBrundtIDs[npcID] && strings.HasPrefix(text, "The chieftain quickly drinks the second keg"):
		if stage < exilesStageMarket {
			q.setStage(p, exilesStageMarket)
		}
	case exilesBrundtIDs[npcID] && strings.HasPrefix(text, "Leave at once. Do not attempt"):
		if stage < exilesStageExiled {
			q.setStage(p, exilesStageExiled)
		}
	case exilesBrundtIDs[npcID] && strings.Contains(text, "Get to the boat"):
		if stage == exilesStageBoat {
			q.setStage(p, exilesStageBoat)
		}
	case npcID == exilesBrundtPrison && stage >= exilesStageJormDead &&
		strings.HasPrefix(text, "You worry too much"):
		q.setStage(p, exilesStageCelebrate)
		p81Move(p, exilesLonghall)
	case stage >= exilesStageCelebrate && strings.HasPrefix(text, "T'was on a haughty winter"):
		q.startCelebrationScene(p)
	case stage >= exilesStageCelebrate && strings.HasPrefix(text, "Uh oh"):
		if stage < exilesStageFinishing {
			q.setStage(p, exilesStageFinishing)
		}
		event.After = func() { q.finishCelebration(p) }
	}
}

func (q *fremennikExiles) startCelebrationScene(p *game.Player) {
	if q.celebrating[p] {
		return
	}
	q.celebrating[p] = true
	if singer := q.trackedNPC(p, "ballad-singer"); singer != nil {
		singer.ForceChat("T'was on a haughty winter,")
	}
	q.scenes.Camera(p, CameraTile{2659, 3671, 700}, CameraTile{2659, 3685, 200},
		CameraRates{Rate: 0, Rate2: 100})
	q.scenes.Later(p, 3, func() {
		q.scenes.Camera(p, CameraTile{2659, 3671, 700}, CameraTile{2659, 3674, 200},
			CameraRates{Rate: 1, Rate2: 50})
	})
	q.scenes.Later(p, 18, func() { q.scenes.Controls(p, false, false) })
}

// ---- objects ----

func (q *fremennikExiles) investigating(p *game.Player) bool {
	stage := q.stageOf(p)
	return stage >= exilesStageStarted && stage < exilesStageExiled
}

func (q *fremennikExiles) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID := event.Player, event.ObjectID
	if event.Definition != nil {
		objectID = event.Definition.ID()
	}
	switch {
	case exilesSandPitIDs[objectID] || exilesSandPitIDs[event.ObjectID]:
		event.Handled = true
		if !q.investigating(p) {
			return
		}
		switch {
		case p81Flag(p, exilesAttrYoungKilled) && !p81Flag(p, exilesAttrSand):
			p.SetAttribute(exilesAttrSand, true)
			q.play(p, exilesFreygerd, "investigating-the-disturbance-searching-outside-the-house-sand-pit-after-killing-the-basilisk-youngling")
		case p81Flag(p, exilesAttrYoungKilled):
			q.play(p, exilesFreygerd, "investigating-the-disturbance-searching-outside-the-house-sand-pit-search-the-sandpit-again-after-killing-the-basilisk-youngling")
		default:
			q.play(p, exilesFreygerd, "investigating-the-disturbance-searching-outside-the-house-sand-pit")
		}
	case exilesRockslideIDs[objectID] || exilesRockslideIDs[event.ObjectID]:
		event.Handled = true
		if !q.investigating(p) {
			return
		}
		variant := "investigating-the-disturbance-searching-outside-the-house-rockslide"
		if p81Has(p, exilesItemFang, 1) {
			variant += "-inspecting-the-fang"
		}
		q.play(p, exilesFreygerd, variant)
	case exilesBoxesIDs[objectID] || exilesBoxesIDs[event.ObjectID]:
		event.Handled = true
		if !q.investigating(p) {
			return
		}
		variant := "investigating-the-disturbance-searching-outside-the-house-box"
		if p81Has(p, exilesItemGland, 1) {
			variant += "-inspecting-the-gland"
		}
		q.play(p, exilesFreygerd, variant)
	case exilesSmallGeyser[objectID] || exilesSmallGeyser[event.ObjectID]:
		event.Handled = true
		if stage := q.stageOf(p); stage >= exilesStageComponents && stage < exilesStageMarket {
			q.play(p, exilesBabaYaga, "making-v-s-shield-polishing-rock-small-geyser")
		}
	case exilesLargeGeyser[objectID] || exilesLargeGeyser[event.ObjectID]:
		event.Handled = true
		q.inspectLargeGeyser(p)
	case exilesBoatIDs[objectID] || exilesBoatIDs[event.ObjectID]:
		event.Handled = true
		if q.stageOf(p) < exilesStageBoat {
			return
		}
		if objectID == exilesObjBoat8 || event.ObjectID == exilesObjBoat8 {
			p81Move(p, exilesRellekkaPort)
			return
		}
		q.sailToIsland(p)
	case exilesCaveIDs[objectID] || exilesCaveIDs[event.ObjectID]:
		event.Handled = true
		stage := q.stageOf(p)
		if stage < exilesStageBoat || stage >= exilesStageJormDead {
			return
		}
		if !p81Flag(p, exilesAttrPuzzleOpen) && stage < exilesStageDoorOpen {
			q.startDoorPuzzle(p)
			return
		}
		q.enterPrison(p)
	case objectID == exilesObjStrangeAltar:
		if q.isExiled(p) && q.stageOf(p) >= exilesStageComponents &&
			(p81Has(p, exilesItemSigil, 1) || p81Has(p, exilesItemSigilE, 1)) {
			event.Handled = true
			q.play(p, exilesFossegrimen, "making-v-s-shield-v-sigil-fossegrimen")
		}
	}
}

func (q *fremennikExiles) inspectLargeGeyser(p *game.Player) {
	stage := q.stageOf(p)
	if stage < exilesStageComponents || stage >= exilesStageMarket {
		return
	}
	const prefix = "making-v-s-shield-polishing-rock-"
	switch {
	case k132aOwns(p, exilesItemPolishRock):
		q.play(p, exilesBabaYaga, prefix+"inspecting-either-geyser-with-a-polishing-rock-in-the-player-s-inventory-or-bank")
	case p81Flag(p, exilesAttrRockGone):
		switch {
		case exilesHasAny(p, exilesRodItems):
			q.play(p, exilesBabaYaga, prefix+"large-geyser-after-the-player-has-forgotten-their-memories-with-their-pet-rock-with-a-fishing-rod")
		case p81Has(p, exilesItemPetRock, 1):
			q.play(p, exilesBabaYaga, prefix+"large-geyser-after-the-player-has-forgotten-their-memories-with-their-pet-rock-without-a-fishing-rod-inspecting-again-with-another-pet-rock")
		default:
			q.play(p, exilesBabaYaga, prefix+"large-geyser-after-the-player-has-forgotten-their-memories-with-their-pet-rock-without-a-fishing-rod-inspecting-again")
		}
	case !p81Has(p, exilesItemPetRock, 1):
		q.play(p, exilesBabaYaga, prefix+"large-geyser")
	case !p81Flag(p, exilesAttrPeerForgot):
		if !p81Flag(p, exilesAttrRockTried) {
			p.SetAttribute(exilesAttrRockTried, true)
			q.play(p, exilesBabaYaga, prefix+"large-geyser")
		} else {
			q.play(p, exilesBabaYaga, prefix+"large-geyser-when-tried-again")
		}
	case exilesHasAny(p, exilesRodItems):
		q.play(p, exilesBabaYaga, prefix+"large-geyser-after-the-player-has-forgotten-their-memories-with-their-pet-rock-with-a-fishing-rod")
	default:
		q.play(p, exilesBabaYaga, prefix+"large-geyser-after-the-player-has-forgotten-their-memories-with-their-pet-rock-without-a-fishing-rod")
	}
}

func (q *fremennikExiles) travelWithHaskell(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !exilesHaskellIDs[event.NpcID] ||
		q.stageOf(event.Player) < exilesStageBoat {
		return false
	}
	if event.NpcID == exilesHaskell3 {
		p81Move(event.Player, exilesRellekkaPort)
	} else {
		q.sailToIsland(event.Player)
	}
	return true
}

func (q *fremennikExiles) sailToIsland(p *game.Player) {
	if q.sailing[p] {
		return
	}
	q.sailing[p] = true
	if p.MovementQueue() != nil {
		p.MovementQueue().Reset(true)
		p.MovementQueue().SetBlockMovement(true)
	}
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	q.scenes.Fade(p, true)
	q.scenes.Later(p, 2, func() {
		p.SendMessage("You board the boat and travel to the Island of Stone.")
		p81Move(p, exilesIsland)
		facing := game.Location{X: 2472, Y: 3995, Z: 0}
		p.SetPositionToFace(&facing)
	})
	q.scenes.Later(p, 4, func() {
		delete(q.sailing, p)
		q.scenes.Fade(p, false)
		if p.MovementQueue() != nil {
			p.MovementQueue().SetBlockMovement(false)
		}
		if combat := p.GetCombat(); combat != nil {
			combat.SetUntargetable(false)
		}
	})
	q.scenes.Later(p, 6, func() { q.scenes.CloseFade(p) })
}

func (q *fremennikExiles) enterPrison(p *game.Player) {
	if q.stageOf(p) < exilesStagePrison {
		q.setStage(p, exilesStagePrison)
	}
	p81Move(p, exilesPrisonEntry)
	if !p81Flag(p, exilesAttrTyphorDead) {
		q.ensurePrisonScene(p)
	} else if !p81Flag(p, exilesAttrJormDead) {
		q.ensureJormungand(p)
	}
	q.play(p, exilesBrundtPrison,
		"island-of-stone-brundt-again-after-unlocking-the-door-going-into-jormungand-s-prison")
}

// ---- Waterbirth door-supports ----

func (q *fremennikExiles) isSupportDestroy(event *plugins.NpcInteractionEvent, checkOption bool) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p := event.Player
	if !q.isExiled(p) {
		return false
	}
	if stage := q.stageOf(p); stage < exilesStageComponents || stage >= exilesStageMarket {
		return false
	}
	if event.NpcID != exilesSupportMiddle {
		return false
	}
	if owner := event.NPC.Owner(); owner != nil && owner != p {
		return false
	}
	if checkOption && !strings.EqualFold(p81NpcOptionOf(event), "destroy") {
		return false
	}
	switch p.Equipment().ItemAt(game.WeaponSlot).ID() {
	case exilesRuneThrownaxe, exilesRuneThrownaxe2, exilesRuneThrownaxe3:
	default:
		return false
	}
	if combat := p.GetCombat(); combat == nil || combat.SpecialPercentage() < 10 {
		return false
	}
	if p.Location().Y == 10143 {
		return false
	}
	return p.Location().IsWithinDistance(event.NPC.Location(), 4)
}

const (
	exilesRuneThrownaxe  = 805
	exilesRuneThrownaxe2 = 806
	exilesRuneThrownaxe3 = 14471
)

func (q *fremennikExiles) destroySupport(event *plugins.NpcInteractionEvent) bool {
	if !q.isSupportDestroy(event, true) {
		return false
	}
	p := event.Player
	if combat := p.GetCombat(); combat != nil {
		combat.SetSpecialPercentage(combat.SpecialPercentage() - 10)
	}
	if q.rt.npcsFunc != nil {
		for _, npc := range q.rt.npcsFunc() {
			if npc != nil && exilesSupportIDs[npc.ID] && npc.IsRegistered() &&
				npc.Location().IsWithinDistance(game.Location{X: 2544, Y: 10143, Z: 0}, 8) {
				npc.SetHitpoints(0)
			}
		}
	}
	q.openCentralDoors()
	p.SendMessage("The rune thrownaxe bounces between the door-supports, knocking them all down.")
	return true
}

func (q *fremennikExiles) openCentralDoors() {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	type removedDoor struct {
		tile game.Location
		typ  int
		face int
	}
	var removed []removedDoor
	for _, tile := range []game.Location{
		{X: 2545, Y: 10141, Z: 0}, {X: 2543, Y: 10143, Z: 0}, {X: 2545, Y: 10145, Z: 0},
	} {
		object := manager.Get(exilesCentralDoor, tile)
		if object == nil {
			continue
		}
		removed = append(removed, removedDoor{tile, object.Type(), object.Face()})
		manager.Deregister(object, true)
	}
	if len(removed) == 0 {
		return
	}
	q.rt.p81Later(new(int), 25, func() {
		for _, door := range removed {
			if manager.Get(exilesCentralDoor, door.tile) == nil {
				manager.Register(game.NewGameObject(
					exilesCentralDoor, door.tile, door.typ, door.face, nil), true)
			}
		}
	})
}

func (q *fremennikExiles) routeSupport(event *plugins.NpcRouteEvent) {
	if event == nil {
		return
	}
	// The route hook carries no option; widen the range
	// whenever the Destroy gates hold (the interaction
	// itself still checks the option).
	interaction := &plugins.NpcInteractionEvent{
		Player: event.Player, NPC: event.NPC, NpcID: event.NpcID,
		ClickType: event.ClickType,
	}
	if !q.isSupportDestroy(interaction, false) {
		return
	}
	event.Range = 4
	event.IgnoreProjectileClip = true
}

// ---- door combination puzzle ----

func exilesParseRunes(raw string) ([]int, bool) {
	parts := strings.Split(raw, ",")
	if len(parts) != 4 {
		return nil, false
	}
	out := make([]int, 4)
	for i, part := range parts {
		value, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return nil, false
		}
		out[i] = value
	}
	return out, true
}

func exilesJoinRunes(runes []int) string {
	parts := make([]string, len(runes))
	for i, rune := range runes {
		parts[i] = itoa(rune)
	}
	return strings.Join(parts, ",")
}

func (q *fremennikExiles) puzzleSolution(p *game.Player) []int {
	raw, _ := p.GetAttribute(exilesAttrPuzzleSol).(string)
	solution, ok := exilesParseRunes(raw)
	if !ok {
		return nil
	}
	for _, rune := range solution {
		if rune < 0 || rune >= len(exilesRuneNames) {
			return nil
		}
	}
	return solution
}

func (q *fremennikExiles) puzzleGuess(p *game.Player) []int {
	raw, _ := p.GetAttribute(exilesAttrPuzzleGuess).(string)
	guess, ok := exilesParseRunes(raw)
	if !ok {
		return []int{-1, -1, -1, -1}
	}
	for _, rune := range guess {
		if rune < -1 || rune >= len(exilesRuneNames) {
			return []int{-1, -1, -1, -1}
		}
	}
	return guess
}

func (q *fremennikExiles) newPuzzle(p *game.Player) {
	solution := make([]int, 4)
	for i := range solution {
		solution[i] = p81RandInt(len(exilesRuneNames))
	}
	p.SetAttribute(exilesAttrPuzzleSol, exilesJoinRunes(solution))
	p.SetAttribute(exilesAttrPuzzleTries, 0)
	p.SetAttribute(exilesAttrPuzzleGuess, "-1,-1,-1,-1")
}

func (q *fremennikExiles) sendLockState(p *game.Player) {
	for slot, rune := range q.puzzleGuess(p) {
		pogSendVarbit(p, exilesLockVBSlot+slot, rune+1)
	}
	attempts := p81Attr(p, exilesAttrPuzzleTries)
	if attempts > exilesPuzzleMaxTries {
		attempts = exilesPuzzleMaxTries
	}
	pogSendVarbit(p, exilesLockVBAttempts, attempts)
	if attempts <= 0 {
		for slot := 0; slot < 4; slot++ {
			pogSendVarbit(p, exilesLockVBFeedback+slot, 0)
		}
	}
}

func (q *fremennikExiles) startDoorPuzzle(p *game.Player) {
	if q.puzzleSolution(p) == nil {
		q.newPuzzle(p)
	}
	q.sendLockState(p)
	if s := p81SenderOf(p); s != nil {
		s.SendSubInterface(exilesLockTargetUID, exilesLockGroup, 0)
	}
}

func (q *fremennikExiles) closeLock(p *game.Player) {
	if s := p81SenderOf(p); s != nil {
		s.CloseSubInterface(exilesLockTargetUID)
	}
}

func exilesLockHints(guess, solution []int, matches []bool) []int {
	remaining := []int{}
	for slot, rune := range solution {
		if !matches[slot] {
			remaining = append(remaining, rune)
		}
	}
	wrongSlot := 0
	for slot, rune := range guess {
		if matches[slot] {
			continue
		}
		for i, candidate := range remaining {
			if candidate == rune {
				remaining = append(remaining[:i], remaining[i+1:]...)
				wrongSlot++
				break
			}
		}
	}
	correct := 0
	for _, match := range matches {
		if match {
			correct++
		}
	}
	hints := make([]int, 4)
	for i := range hints {
		switch {
		case i < correct:
			hints[i] = 2
		case i < correct+wrongSlot:
			hints[i] = 1
		}
	}
	return hints
}

func (q *fremennikExiles) submitLockGuess(p *game.Player) {
	solution := q.puzzleSolution(p)
	if solution == nil {
		return
	}
	guess := q.puzzleGuess(p)
	for _, rune := range guess {
		if rune == -1 {
			p.SendMessage("You haven't filled in all of the slots yet.")
			return
		}
	}
	matches := make([]bool, 4)
	all := true
	for slot := range guess {
		matches[slot] = guess[slot] == solution[slot]
		all = all && matches[slot]
	}
	if all {
		p.SetAttribute(exilesAttrPuzzleOpen, true)
		q.setStage(p, exilesStageDoorOpen)
		q.closeLock(p)
		q.play(p, exilesBrundtDoor, "island-of-stone-brundt-unlocking-the-door")
		return
	}
	attempts := p81Attr(p, exilesAttrPuzzleTries) + 1
	if attempts > exilesPuzzleMaxTries {
		q.newPuzzle(p)
		q.closeLock(p)
		p.SendMessage("You fail to open the doors and the lock resets.")
		return
	}
	p.SetAttribute(exilesAttrPuzzleTries, attempts)
	hints := exilesLockHints(guess, solution, matches)
	shuffled := append([]int(nil), hints...)
	for i := len(shuffled) - 1; i > 0; i-- {
		j := p81RandInt(i + 1)
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	}
	for slot, value := range shuffled {
		pogSendVarbit(p, exilesLockVBFeedback+slot, value)
	}
	pogSendVarbit(p, exilesLockVBAttempts, attempts)
	for slot, value := range hints {
		pogSendVarbit(p, exilesLockVBFeedback+slot, value)
	}
}

func (q *fremennikExiles) handleLockButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	switch event.ButtonID {
	case exilesLockGroup<<16 | 2:
		q.closeLock(p)
		return true
	case exilesLockGroup<<16 | 33:
		q.submitLockGuess(p)
		return true
	}
	for slot, child := range []int{8, 15, 21, 27} {
		if event.ButtonID != exilesLockGroup<<16|child {
			continue
		}
		guess := q.puzzleGuess(p)
		states := len(exilesRuneNames) + 1
		delta := 1
		if event.Action == 2 {
			delta = -1
		}
		guess[slot] = (guess[slot]+1+delta+states)%states - 1
		p.SetAttribute(exilesAttrPuzzleGuess, exilesJoinRunes(guess))
		pogSendVarbit(p, exilesLockVBSlot+slot, guess[slot]+1)
		return true
	}
	return false
}

// ---- items ----

func (q *fremennikExiles) readLetter(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if p81Flag(p, exilesAttrLetter) {
		p.SendMessage("You have already read the letter.")
		return false
	}
	p.SetAttribute(exilesAttrLetter, true)
	pogSendVarbit(p, exilesVBLetter, 1)
	for _, line := range []string{
		"You read the unsealed letter.",
		"For years we have waited and at last, our time to rise has come. Soon, we will bring terror to the Fremennik Province.",
		"Go forth brothers and sisters. Go forth and wreak havoc amongst their people. Once they are distracted, we will tear down the walls that hold our king.",
		"We will finally free the Jormungand! The time is ours. They will be unprepared. Their ban on magic shall be their downfall.",
		"They have no champion to defend them this time. No V.",
		"- Bakuna",
	} {
		p.SendMessage(line)
	}
	return true
}

func (q *fremennikExiles) interactPetRock(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || !q.isExiled(event.Player) {
		return false
	}
	return q.play(event.Player, exilesAskeladden, "being-exiled-pet-rock")
}

func (q *fremennikExiles) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID := event.Player, event.ObjectID
	switch {
	case event.ItemID == exilesItemPetRock && exilesLargeGeyser[objectID]:
		event.Handled = true
		q.inspectLargeGeyser(p)
	case event.ItemID == exilesItemGlassI && objectID == exilesObjAstralAltar:
		if stage := q.stageOf(p); stage < exilesStageComponents || stage >= exilesStageMarket {
			return
		}
		event.Handled = true
		q.play(p, exilesBabaYaga, "making-v-s-shield-lunar-glass-enchanting-the-molten-glass-i")
	case event.ItemID == exilesItemLunarBar && exilesAnvilIDs[objectID]:
		if stage := q.stageOf(p); stage < exilesStageComponents || stage >= exilesStageMarket {
			return
		}
		event.Handled = true
		if !p81Has(p, exilesItemHammer, 1) {
			p.SendMessage("You need a hammer to work the lunar bars.")
			return
		}
		q.play(p, exilesBabaYaga, "making-v-s-shield-v-sigil-anvil")
	}
}

func (q *fremennikExiles) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	hasSigil := pair[exilesItemSigilE] || pair[exilesItemSigil]
	hasShield := pair[exilesItemFremShield] || pair[exilesItemFremShield2]
	if !hasSigil || !hasShield {
		return
	}
	if !p81Has(p, exilesItemPipe, 1) {
		p.SendMessage("You need a glassblowing pipe to work the lunar glass.")
		return
	}
	if !p81Has(p, exilesItemLunarGlass, 1) || !p81Has(p, exilesItemPolishRock, 1) {
		p.SendMessage("You need the lunar glass and the polishing rock as well.")
		return
	}
	if !p81Has(p, exilesItemSigilE, 1) {
		p.SendMessage("The V sigil must be enchanted first.")
		return
	}
	event.Handled = true
	q.play(p, exilesBabaYaga, "making-v-s-shield-making-the-shield-using-the-items-on-each-other")
}

// ---- deaths ----

func (q *fremennikExiles) handleJormHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	npc := event.Target.AsNPC()
	if p == nil || npc == nil || !exilesJormIDs[npc.ContentID()] {
		return
	}
	if q.stageOf(p) == exilesStageTyphorDead {
		q.setStage(p, exilesStageJormPhase)
	}
}

func (q *fremennikExiles) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p, npcID := event.Killer, event.NpcID
	switch {
	case npcID == exilesYoungling:
		if !q.investigating(p) {
			return
		}
		p.SetAttribute(exilesAttrYoungKilled, true)
		pogSendVarbit(p, exilesVBYoungKill, 1)
		q.syncTracked(p, "youngling", 0, game.Location{}, false)
	case exilesMarketIDs[npcID] || exilesMonstrousIDs[npcID]:
		if stage := q.stageOf(p); stage < exilesStageMarket || stage >= exilesStageBoat {
			return
		}
		points := 1
		if exilesMonstrousIDs[npcID] {
			points = 3
		}
		if total := q.setKillPoints(p, q.killPoints(p)+points); total >= exilesBasiliskTarget {
			q.clearMarketNpcs(p)
			q.setStage(p, exilesStageBoat)
			p.SendMessage("You have held back the basilisk invasion. Brundt waves you towards the boat.")
		} else if !q.marketWaveAlive(p) {
			q.spawnMarketWave(p)
		}
	case exilesTyphorIDs[npcID]:
		if q.stageOf(p) < exilesStagePrison {
			return
		}
		p.SetAttribute(exilesAttrTyphorDead, true)
		q.setStage(p, exilesStageTyphorDead)
		q.ensureJormungand(p)
		q.play(p, exilesJormungand, "island-of-stone-the-jormungand")
	case exilesJormIDs[npcID]:
		if q.stageOf(p) < exilesStagePrison {
			return
		}
		delete(q.jormPhase, p)
		p.SetAttribute(exilesAttrJormDead, true)
		q.syncTracked(p, "jormungand", 0, game.Location{}, false)
		q.setStage(p, exilesStageJormDead)
		q.play(p, exilesBrundtPrison, "island-of-stone-after-killing-the-jormungand")
	}
}

// ---- journal / rewards / login ----

func (q *fremennikExiles) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= exilesStageComplete:
		return []string{
			"<str>I investigated the disturbance, was exiled and remade V's Shield.</str>",
			"<str>I fought beside Brundt at the market and on the Island of Stone,</str>",
			"<str>where I defeated Typhor and the Jormungand.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= exilesStageCelebrate:
		return []string{
			"<str>The Jormungand is defeated and the End of Things averted.</str>",
			"I should celebrate with <col=800000>Brundt</col> in the Rellekka longhall.",
		}
	case stage >= exilesStageJormDead:
		return []string{
			"<str>The Jormungand has been defeated in his prison.</str>",
			"I should speak to <col=800000>Brundt</col> and return to Rellekka.",
		}
	case stage >= exilesStageTyphorDead:
		return []string{
			"<str>Typhor has fallen. The Jormungand is loose in his prison.</str>",
			"Defeat <col=800000>the Jormungand</col>.",
		}
	case stage >= exilesStagePrison:
		return []string{
			"<str>I entered Jormungand's Prison with Brundt.</str>",
			"Defeat <col=800000>Typhor</col> and then <col=800000>the Jormungand</col>.",
		}
	case stage >= exilesStageDoorOpen:
		return []string{
			"<str>I solved the door's combination lock.</str>",
			"Enter the <col=800000>cave</col> and stop the basilisks.",
		}
	case stage >= exilesStageBoat:
		return []string{
			"<str>The basilisk invasion is broken; the council trusts me again.</str>",
			"Board the <col=800000>Fremennik boat</col> at the Rellekka dock and sail",
			"to the Island of Stone.",
		}
	case stage >= exilesStageInvasion:
		return []string{
			"<str>Basilisks are attacking Rellekka's market.</str>",
			"Fight beside <col=800000>Brundt</col> until the invasion is broken.",
		}
	case stage >= exilesStageMarket:
		return []string{
			"<str>The basilisks are invading Rellekka's market.</str>",
			"Wield <col=800000>V's shield</col> and fight beside Brundt until the",
			"invasion is broken.",
		}
	case stage >= exilesStageShieldGive:
		return []string{
			"<str>Brundt has V's Shield; he needs two kegs of beer for courage.</str>",
			"Bring him two <col=800000>kegs of beer</col>.",
		}
	case stage >= exilesStageComponents:
		return []string{
			"<str>I must remake V's Shield to win back the council's trust.</str>",
			"Gather a <col=800000>Fremennik shield</col> (Bardur, Waterbirth Dungeon),",
			"<col=800000>lunar glass</col> (Baba Yaga, astral altar), a",
			"<col=800000>polishing rock</col> (Peer the Seer, Mountain Camp geyser)",
			"and an enchanted <col=800000>V sigil</col> (anvil, Fossegrimen).",
		}
	case stage >= exilesStageExiled:
		return []string{
			"<str>I have been exiled from the Fremennik Province.</str>",
			"Meet <col=800000>Brundt</col> south-east of Rellekka.",
		}
	case stage >= exilesStageReported:
		return []string{
			"<str>Freygerd sent the evidence ahead to Brundt.</str>",
			"Report to the <col=800000>Chieftain</col> in the longhall.",
		}
	case stage >= exilesStageInvestig:
		if p81Flag(p, exilesAttrYoungKilled) {
			return []string{
				"<str>I killed the basilisk youngling and found its letter.</str>",
				"Read the <col=800000>unsealed letter</col>, then take the evidence to",
				"<col=800000>Freygerd</col>.",
			}
		}
		return []string{
			"<str>Something was seen outside Freygerd and Reeso's house.</str>",
			"Search the <col=800000>boxes</col>, the <col=800000>rockslide</col> and the",
			"<col=800000>sand pit</col> for clues.",
		}
	case stage >= exilesStageStarted:
		return []string{
			"<str>Brundt asked me to look into a disturbance by the sand pit.</str>",
			"Speak to <col=800000>Freygerd</col> north of Rellekka.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Brundt the Chieftain</col>",
		"in the Rellekka longhall.",
	}
}

func (q *fremennikExiles) grantReward(p *game.Player, _ *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillSlayer, 50000)
		p.Skills().AddExperiences(game.SkillCrafting, 50000)
		p.Skills().AddExperiences(game.SkillRunecrafting, 30000)
	}
	if !exilesAnywhere(p, exilesVsShieldItems) {
		giveReward(p, exilesItemVsShield, 1)
	}
	pogSendVarbit(p, exilesVBBallad, 1)
}

func registerFremennikExiles(rt *runtime, api *plugins.Api) *fremennikExiles {
	q := &fremennikExiles{
		rt: rt, api: api, scenes: NewQuestScenes(api, SceneOptions{}),
		startMenu:   map[*game.Player]bool{},
		sailing:     map[*game.Player]bool{},
		celebrating: map[*game.Player]bool{},
		jormPhase:   map[*game.Player]bool{},
		tracked:     map[*game.Player]map[string]*game.NPC{},
		market:      map[*game.Player][]*game.NPC{},
	}
	for _, attr := range []string{
		exilesAttrLetter, exilesAttrFreyTold, exilesAttrYoungFound, exilesAttrYoungKilled,
		exilesAttrSand, exilesAttrShieldInfo, exilesAttrGlassInfo, exilesAttrRockInfo,
		exilesAttrSigilInfo, exilesAttrBardurGot, exilesAttrRockTried, exilesAttrPeerForgot,
		exilesAttrRockGone, exilesAttrShieldGiven, exilesAttrKills, exilesAttrMarketStart,
		exilesAttrTyphorDead, exilesAttrJormDead, exilesAttrPuzzleOpen, exilesAttrPuzzleSol,
		exilesAttrPuzzleTries, exilesAttrPuzzleGuess,
	} {
		api.PersistAttribute(attr)
	}
	api.PersistAttribute(exilesAttrSchema, 0)
	rewards := []XPReward{
		{SkillID: game.SkillSlayer, Amount: 50000, Label: "Slayer"},
		{SkillID: game.SkillCrafting, Amount: 50000, Label: "Crafting"},
		{SkillID: game.SkillRunecrafting, Amount: 30000, Label: "Runecraft"},
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "the_fremennik_exiles", Name: exilesPage,
		VarpID: exilesVarp, HasVarp: true,
		VarbitID: exilesVBStage, HasVarbit: true,
		StartedValue:    intPtr(exilesStageStarted),
		CompletionValue: intPtr(exilesStageComplete),
		QuestPoints:     2,
		XPRewards:       rewards,
		ScrollItemID:    intPtr(exilesItemVsShield),
		RewardItemLabel: "V's shield",
		OtherRewards: []string{
			"Access to the Island of Stone",
			"Basilisk Knights as a Slayer task",
		},
		BuildJournal: q.buildJournal,
		OnReward:     q.grantReward,
	})
	for _, name := range []string{
		"Brundt the Chieftain", "Baba Yaga", "Peer the Seer",
		"Askeladden", "Sailor", "Fossegrimen",
	} {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": q.talksToMyQuest,
		})
	}
	api.OnNpcInteraction("Haskell", map[string]plugins.NpcInteractionHandler{
		"Island of Stone": q.travelWithHaskell, "Rellekka": q.travelWithHaskell,
	})
	api.OnNpcInteraction("Door-support", map[string]plugins.NpcInteractionHandler{
		"Destroy": q.destroySupport,
	})
	api.OnNpcRoute(q.routeSupport)
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnObjectInteraction(q.handleObject)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnItemActionNamed("Unsealed letter", map[string]plugins.ItemActionHandler{
		"Read": q.readLetter,
	}, nil)
	api.OnItemActionNamed("Pet rock", map[string]plugins.ItemActionHandler{
		"Interact": q.interactPetRock,
	}, nil)
	lockButtons := []int{}
	for _, child := range []int{8, 15, 21, 27, 33, 2} {
		lockButtons = append(lockButtons, exilesLockGroup<<16|child)
	}
	api.OnInterfaceActionButton(lockButtons, q.handleLockButton)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnCombatHitDamage(q.handleJormHit)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			q.migrateSave(event.Player)
			q.syncVarbits(event.Player)
			q.syncQuestNpcs(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event == nil || event.Player == nil {
			return
		}
		p := event.Player
		if q.sailing[p] {
			delete(q.sailing, p)
			if combat := p.GetCombat(); combat != nil {
				combat.SetUntargetable(false)
			}
		}
		q.scenes.Cancel(p)
		q.scenes.CloseFade(p)
		q.scenes.Controls(p, false, false)
		delete(q.celebrating, p)
		delete(q.jormPhase, p)
		for _, npc := range q.tracked[p] {
			if npc != nil && npc.IsRegistered() {
				api.RemoveNpc(npc)
			}
		}
		delete(q.tracked, p)
		q.clearMarketNpcs(p)
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.syncVarbits(p)
			q.syncQuestNpcs(p)
		}
	})
	api.OnCustomEvent("quest:stage-changed", func(payload any) {
		event, ok := payload.(*game.QuestStageChangedEvent)
		if ok && event != nil && event.Player != nil && event.Key == "the_fremennik_exiles" {
			q.syncVarbits(event.Player)
			q.syncQuestNpcs(event.Player)
		}
	})
	return q
}
