package quests

import (
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Tai Bwo Wannai Trio (members), ported from
// TaiBwoWannaiTrio.Quest.js (1,260 lines).
//
// The words come from the "Tai Bwo Wannai Trio" transcript
// page; this file supplies the variant selector for
// Timfraku, Tiadeche, Tinsay, Tamayu and Lubufu, the
// prose-condition answers, the start hook, the item-on-item
// / item-on-NPC / item-on-object conversions (karambwan
// vessel, pastes, monkey corpse, banana rum, jogre bones,
// karambwan paste on a spear), the tribal statue and the
// bamboo door, plus completion via Timfraku's reward and
// the post-quest training claimed from the three sons.
// Karambwanji and karambwan are fished through the Fishing
// plugin.
//
// Stages (varp 320, capture 75): 3 started, 4 all three
// sons home, 5 reward dialogue, 6 complete (captured
// 0->1->2 dialogue boundaries precede 3). Per-brother
// progress is kept in persisted attributes
// (quest.tai_bwo_wannai_trio.*).
//
// Gaps (upstream's own, kept, plus Go limits named last):
// the rock/bridge crossing is not simulated; Tamayu's hunt
// plays the captured arena/camera scene but the fight
// itself is resolved by the transcript action; the shops
// and Tamayu's open_interface are left to the dialogue
// runtime; the Cleanup-minigame checks answer "not
// participated"; burning jogre bones with a tinderbox or
// on a fire requires Firemaking 30, a furnace needs no
// level (Wiki: Burnt jogre bones; Superheat Item is in
// the Smithing plugin), and marinating requires Cooking
// 30; damage from explosions/falls is not applied. Black
// and bone spears are rejected for Tamayu's hunt, matching
// Quest Helper. Go limits: the hunt scene's actors are
// owner-only spawns with a blocked movement queue and the
// captured camera sweep, not upstream's private-area
// QuestScenes instance (no scene seam in Go quests), so
// other players' actors are hidden but the arena tiles
// themselves are shared; the hunt song rides the
// audio:play-song custom event and is silent if unanswered.

const (
	tbwtPage      = "Tai Bwo Wannai Trio"
	tbwtStartHook = "quest:tai-bwo-wannai-trio:start"

	tbwtVarp            = 320 // OSRS TBWT_MAIN
	tbwtStageStarted    = 3
	tbwtStageBrothers   = 4
	tbwtStageReward     = 5
	tbwtStageComplete   = 6
	tbwtJungleComplete  = 12
	tbwtCookedKarambwan = 21394 // tbwt_quest_cooked_karambwanji

	tbwtTimfrakuNPC = 4698
	tbwtLubufuNPC   = 4707

	tbwtBambooDoorObj = 779

	tbwtTiadecheKey   = "quest.tai_bwo_wannai_trio.tiadeche"
	tbwtTinsayKey     = "quest.tai_bwo_wannai_trio.tinsay"
	tbwtTamayuKey     = "quest.tai_bwo_wannai_trio.tamayu"
	tbwtLubufuKey     = "quest.tai_bwo_wannai_trio.lubufu"
	tbwtAgilityKey    = "quest.tai_bwo_wannai_trio.agility"
	tbwtSpearKey      = "quest.tai_bwo_wannai_trio.spear"
	tbwtTitleKey      = "quest.tai_bwo_wannai_trio.title"
	tbwtKarambwanKey  = "quest.tai_bwo_wannai_trio.karambwan"
	tbwtLubufuCount   = "quest.tai_bwo_wannai_trio.lubufu-count"
	tbwtJungleStageAt = "quest.jungle_potion.stage"

	tbwtTiadecheWaiting   = 2
	tbwtTiadecheManual    = 4
	tbwtTiadecheHasManual = 5
	tbwtTiadecheDone      = 6
	tbwtTiadecheClaimed   = 7

	tbwtTinsayBanana   = 2
	tbwtTinsaySandwich = 4
	tbwtTinsayBones    = 6
	tbwtTinsayDone     = 7
	tbwtTinsayClaimed  = 8

	tbwtTamayuWatched = 3
	tbwtTamayuDone    = 4
	tbwtTamayuClaimed = 5

	tbwtLubufuFetch      = 5
	tbwtLubufuGiven      = 25
	tbwtLubufuApprentice = 31

	// Item ids (ItemIdentifiers).
	tbwtCoins            = 995
	tbwtRawKarambwan     = 3142
	tbwtCookedKarambwanI = 3144
	tbwtPoisonKarambwan  = 3146
	tbwtRawKarambwanji   = 3150
	tbwtVessel           = 3157
	tbwtVesselLoaded     = 3159
	tbwtCraftingManual   = 3161
	tbwtKarambwanPaste   = 3152
	tbwtKarambwanPaste2  = 3153
	tbwtKarambwanPaste3  = 3154
	tbwtKarambwanjiPaste = 3155
	tbwtKarambwanjiP2    = 3156
	tbwtJogreBones       = 3125
	tbwtBurntJogreBones  = 3127
	tbwtPastyBones       = 3128 // burnt + raw paste
	tbwtPastyBones2      = 3129 // burnt + cooked paste
	tbwtMarinatedBones   = 3130
	tbwtPastyBones3      = 3131 // uncooked + raw paste
	tbwtPastyBones4      = 3132 // uncooked + cooked paste
	tbwtMarinatedBones2  = 3133 // cooked/marinated, not burnt first
	tbwtMonkeyCorpse     = 3166
	tbwtMonkeySkin       = 3167
	tbwtSeaweedSandwich  = 3168
	tbwtStuffedMonkey    = 3169
	tbwtMonkeyBones      = 3183
	tbwtSeaweed          = 401
	tbwtBanana           = 1963
	tbwtSlicedBanana     = 3162
	tbwtKaramjanRum      = 431
	tbwtKaramjanRum2     = 3164 // sliced banana inside
	tbwtKaramjanRum3     = 3165 // whole banana inside
	tbwtKnife            = 946
	tbwtTinderbox        = 590
	tbwtPestleMortar     = 233
	tbwtAshes            = 592
	tbwtRuneSpearKP      = 3175

	tbwtNeedFiremaking = "You need a firemaking level of 30 to burn Jogre bones. You could find some other way of burning them."
	tbwtFurnaceCookXP  = 25

	// Transcript action/message ids handled below.
	tbwtCompleteMsg        = "SUa3hN"
	tbwtTiadecheVesselMsg  = "ZUMuMt"
	tbwtTiadecheVesselBack = "DSvWDo"
	tbwtTiadecheKarambMsg  = "ggBY_Z"
	tbwtTiadecheLoadedMsg  = "Tbc1Ao"
	tbwtTiadecheFirstCatch = "1kqTlj"
	tbwtTiadecheMoreCatch  = "qZLfX8"
	tbwtTiadecheReturn     = "ANSmTx"
	tbwtTiadecheReturnAlt  = "fXp887"
	tbwtTiadecheManualMsg  = "IaGlW4"
	tbwtTiadecheFishingXP  = "C5UYJa"

	tbwtTinsayPauseMsg      = "y3Vbh-"
	tbwtTinsayManualMsg     = "421qSm"
	tbwtTinsayBananaMsg     = "IXEFig"
	tbwtTinsaySandwichMsg   = "pLz59h"
	tbwtTinsayPerfectMsg    = "oYUlzJ"
	tbwtTinsayCookedPaste   = "1hgXFH" // 3132
	tbwtTinsayRawPaste      = "wOLrxV" // 3131
	tbwtTinsayBurntRaw      = "OMlNu0" // 3128
	tbwtTinsayBurntCooked   = "coR50A" // 3129
	tbwtTinsayMarinatedRaw  = "R2IY0e" // 3133
	tbwtTinsayCookingXP     = "7ImFQ8"
	tbwtTamayuSpearMsg      = "uM0CUJ"
	tbwtTamayuWatchScene    = "cMkbX1"
	tbwtTamayuKillScene     = "qnTEqZ"
	tbwtTamayuHuntAction    = "xSocoz"
	tbwtTamayuPoisonHunt    = "KekPyC"
	tbwtTamayuSkinAction    = "c_cWgA"
	tbwtTamayuAttackXP      = "EuOV9w"
	tbwtTamayuSpearReward   = "DdMC-c"
	tbwtLubufuAllMsg        = "eRXQyV"
	tbwtLubufuVesselReward  = "SwVHKY"
	tbwtLubufuVesselRecover = "Pl7-5H"
	tbwtPotionCondition     = "eCCdOQ"
)

var (
	tbwtTiadecheIDs = map[int]bool{4699: true, 4700: true}
	tbwtTinsayIDs   = map[int]bool{4701: true, 4702: true}
	tbwtTamayuIDs   = map[int]bool{4703: true, 4704: true, 4705: true, 4706: true}
	tbwtStatueIDs   = map[int]bool{567: true, 2229: true, 3863: true}

	tbwtAgilityDoses = map[int]int{3032: 4, 3034: 3, 3036: 2, 3038: 1}

	tbwtTinsayVesselHandover = map[string]bool{"e9Ifrf": true, "bOGzJV": true}
	tbwtLubufuPartial        = map[string]bool{"AiuAjU": true, "JFyxPu": true}
	tbwtTamayuPotionMsgs     = map[string]int{
		"DHN2LM": 1, "GVkJzh": 2, "QceuSt": 3, "-pLuPZ": 4,
	}
	tbwtCookingObjects = map[string]bool{
		"Fire": true, "Range": true, "Cooking range": true,
		"Stove": true, "Fireplace": true, "Furnace": true,
	}

	// Spear tables: base ids (plain / (p) / (p+) / (p++))
	// to their karambwan-paste form. Bronze converts but is
	// never acceptable for the hunt; black spears convert
	// but are likewise rejected (Quest Helper), so they are
	// dropped from the acceptable and KP sets below.
	tbwtKPByBase        = map[int]int{}
	tbwtAcceptableSpear = map[int]bool{}
	tbwtPoisonedSpear   = map[int]bool{}
	tbwtKPSpear         = map[int]bool{}

	tbwtHuntPlayerTile = game.Location{X: 2520, Y: 4568, Z: 0}
	tbwtHuntCamera     = [][3]int{
		{2518, 4571, 350}, {2524, 4575, 350}, {2525, 4563, 350},
		{2529, 4567, 350}, {2530, 4571, 350}, {2528, 4564, 350},
	}
	tbwtHuntLook = [3]int{2523, 4567, 160}
)

func init() {
	for _, row := range []struct {
		ids []int
		kp  int
	}{
		{[]int{1237, 1251, 5704, 5718}, 3170}, // bronze
		{[]int{1239, 1253, 5706, 5720}, 3171}, // iron
		{[]int{1241, 1255, 5708, 5722}, 3172}, // steel
		{[]int{1243, 1257, 5710, 5724}, 3173}, // mithril
		{[]int{1245, 1259, 5712, 5726}, 3174}, // adamant
		{[]int{1247, 1261, 5714, 5728}, 3175}, // rune
		{[]int{1249, 1263, 5716, 5730}, 3176}, // dragon
		{[]int{4580, 4582, 5734, 5736}, 4584}, // black
	} {
		tbwtKPSpear[row.kp] = true
		for _, id := range row.ids {
			tbwtKPByBase[id] = row.kp
			if row.kp != 3170 { // bronze kp: not acceptable
				tbwtAcceptableSpear[id] = true
			}
		}
	}
	for _, id := range []int{
		1253, 1255, 1257, 1259, 1261, 1263,
		5706, 5708, 5710, 5712, 5714, 5716,
		5720, 5722, 5724, 5726, 5728, 5730,
	} {
		tbwtPoisonedSpear[id] = true
	}
	for _, id := range []int{3171, 3172, 3173, 3174, 3175, 3176} {
		tbwtAcceptableSpear[id] = true
	}
	// Black spears (4580-4584, 5734-5737): conversions stay,
	// the hunt never accepts them.
	for _, id := range []int{4580, 4581, 4582, 4583, 5734, 5735, 5736, 5737, 4584} {
		delete(tbwtAcceptableSpear, id)
		delete(tbwtKPSpear, id)
	}
}

type tbwtHunt struct {
	player     *game.Player
	returnTile game.Location
	actors     []*game.NPC
	tamayu     *game.NPC
	shaikahan  *game.NPC
	wasBlocked bool
}

type taiBwoWannaiTrio struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// Item the player just used on an NPC; drives used-item
	// prose conditions.
	lastUsed map[*game.Player]int
	hunts    map[*game.Player]*tbwtHunt
}

func tbwtState(p *game.Player, key string) int { return p81Attr(p, key) }

func tbwtSet(p *game.Player, key string, value int) {
	if p != nil {
		p.SetAttribute(key, value)
	}
}

func (t *taiBwoWannaiTrio) updateBrothers(p *game.Player) {
	if t.quest.IsComplete(p) {
		return
	}
	done := tbwtState(p, tbwtTiadecheKey) >= tbwtTiadecheDone &&
		tbwtState(p, tbwtTinsayKey) >= tbwtTinsayDone &&
		tbwtState(p, tbwtTamayuKey) >= tbwtTamayuDone
	if done && t.quest.GetStage(p) < tbwtStageBrothers {
		t.quest.SetStage(p, tbwtStageBrothers)
	}
}

func tbwtSwap(p *game.Player, from, to int) {
	p81Delete(p, from, 1)
	p81Give(p, to, 1)
}

func tbwtBrotherLine(p *game.Player, key string, done int, name string) string {
	if tbwtState(p, key) >= done {
		return "<str>" + name + " has agreed to return to the village.</str>"
	}
	return "<col=800000>" + name + "</col> still needs my help."
}

func (t *taiBwoWannaiTrio) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to",
			"<col=800000>Timfraku</col> in <col=800000>Tai Bwo Wannai</col>.",
			"",
			"I must have completed <col=800000>Jungle Potion</col>.",
			"I will need 30 Cooking, 15 Agility and 5 Fishing.",
		}
	}
	if stage >= tbwtStageComplete {
		return []string{
			"<str>Trufitus communed with the gods and Tai Bwo Wannai was safe.</str>",
			"<str>I helped Timfraku's three sons return to the village.</str>",
			"",
			"<str>I can now catch and cook Karambwan, pray at the tribal statue</str>",
			"<str>and trade at the brothers' stalls.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	lines := []string{
		"Timfraku asked me to find his three sons and return them to the village.",
		"",
		tbwtBrotherLine(p, tbwtTamayuKey, tbwtTamayuDone, "Tamayu"),
		tbwtBrotherLine(p, tbwtTinsayKey, tbwtTinsayDone, "Tinsay"),
		tbwtBrotherLine(p, tbwtTiadecheKey, tbwtTiadecheDone, "Tiadeche"),
	}
	tiadeche := tbwtState(p, tbwtTiadecheKey)
	tinsay := tbwtState(p, tbwtTinsayKey)
	tamayu := tbwtState(p, tbwtTamayuKey)
	lubufu := tbwtState(p, tbwtLubufuKey)
	agility := tbwtState(p, tbwtAgilityKey)
	spear := tbwtState(p, tbwtSpearKey)
	karambwan := tbwtState(p, tbwtKarambwanKey)

	if tiadeche >= tbwtTiadecheWaiting && tinsay < tbwtTinsayDone {
		lines = append(lines, "<col=000080>I must take a <col=800000>Karambwan vessel<col=000080> to <col=800000>Tinsay<col=000080> and retrieve the crafting manual.</col>")
	}
	if tiadeche >= tbwtTiadecheWaiting && karambwan < 1 && tiadeche < tbwtTiadecheManual {
		lines = append(lines, "<col=000080>He will only return to the village once he has caught a Karambwan.</col>")
	}
	if tiadeche >= tbwtTiadecheManual || karambwan >= 1 {
		lines = append(lines, "<str>He has successfully caught a Karambwan.</str>")
	}
	if tiadeche >= tbwtTiadecheHasManual {
		lines = append(lines, "<str>retrieved crafting instructions for Tiadeche.</str>")
	}
	if tinsay >= tbwtTinsayBanana && tinsay < tbwtTinsaySandwich {
		lines = append(lines, "<col=000080>He requires <col=800000>banana in Karamja rum<col=000080> to repair the tribal statue.</col>")
	}
	if tinsay >= tbwtTinsaySandwich {
		lines = append(lines, "<str>I have given him sliced banana in Karamja rum.</str>")
	}
	if tinsay >= tbwtTinsayBones {
		lines = append(lines, "<str>I have given him a seaweed in monkey skin sandwich.</str>")
	}
	if tinsay >= tbwtTinsayDone {
		lines = append(lines, "<str>I have given him a burnt Jogre bones marinated in raw Karambwanji paste.</str>")
	}
	if tamayu >= tbwtTamayuWatched && tamayu < tbwtTamayuDone {
		lines = append(lines, "He appears to be having difficulty in the hunt.")
	}
	if agility >= 4 {
		lines = append(lines, "<str>I have increased his agility to match the Shaikahan's.</str>")
	}
	if spear&2 != 0 {
		lines = append(lines, "<str>I have give him a stronger and Karambwan poisoned spear.</str>")
	}
	if tamayu >= tbwtTamayuDone {
		lines = append(lines, "<str>Tamayu has slain the Shaikahan!</str>")
	}
	if lubufu >= tbwtLubufuGiven {
		lines = append(lines, "<str>I have given Lubufu 20 Karambwanji.</str>")
	} else if lubufu >= tbwtLubufuFetch {
		lines = append(lines, "Lubufu will teach me to catch Karambwan once I bring him 20 Karambwanji.")
	}
	if lubufu >= tbwtLubufuApprentice {
		lines = append(lines, "<str>Lubufu trained me to catch Karambwan.</str>")
	}
	if stage >= tbwtStageBrothers {
		lines = append(lines, "", "I have convinced all three sons. I must speak with <col=800000>Timfraku</col>.")
	}
	return lines
}

func (t *taiBwoWannaiTrio) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	// The 2,000 coins are handed over by Timfraku on
	// completion; the runtime adds one coin from
	// RewardItemID, so top it up by 1,999 here. giveReward
	// merges an existing coin stack or drops the overflow
	// at the reward tile (upstream forceAdd).
	giveReward(p, tbwtCoins, 1999)
}

// ---- variant selection ----

func (t *taiBwoWannaiTrio) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	npcID := ctx.NpcID
	owned := npcID == tbwtTimfrakuNPC || tbwtTiadecheIDs[npcID] ||
		tbwtTinsayIDs[npcID] || tbwtTamayuIDs[npcID] || npcID == tbwtLubufuNPC
	if !owned {
		return nil
	}
	delete(t.lastUsed, p)
	stage := t.quest.GetStage(p)
	variant := ""

	switch {
	case npcID == tbwtTimfrakuNPC:
		switch {
		case stage >= tbwtStageComplete:
			variant = "after-tai-bwo-wannai-trio"
		case stage >= tbwtStageBrothers:
			variant = "making-the-burnt-marinated-jogre-bones-talking-to-timfraku-after-getting-all-three-sons-home"
		case stage >= tbwtStageStarted:
			variant = "starting-off-talking-to-timfraku-after-starting-the-quest"
		default:
			variant = "starting-off-talking-to-timfraku"
		}
	case tbwtTiadecheIDs[npcID]:
		progress := tbwtState(p, tbwtTiadecheKey)
		switch {
		case stage >= tbwtStageComplete && progress >= tbwtTiadecheDone:
			if progress >= tbwtTiadecheClaimed {
				variant = "post-quest-dialogue-with-the-brothers-subsequent-dialogue-with-tiadeche"
			} else {
				variant = "post-quest-dialogue-with-the-brothers-talking-to-tiadeche"
			}
		case progress >= tbwtTiadecheManual:
			variant = "talking-to-tiadeche-subsequent-dialogue-with-tiadeche"
		default:
			if stage >= tbwtStageStarted && progress < tbwtTiadecheWaiting {
				tbwtSet(p, tbwtTiadecheKey, tbwtTiadecheWaiting)
			}
			variant = "talking-to-tiadeche"
		}
	case tbwtTinsayIDs[npcID]:
		progress := tbwtState(p, tbwtTinsayKey)
		switch {
		case stage >= tbwtStageComplete && progress >= tbwtTinsayDone:
			if progress >= tbwtTinsayClaimed {
				variant = "post-quest-dialogue-with-the-brothers-subsequent-dialogue-with-tinsay"
			} else {
				variant = "post-quest-dialogue-with-the-brothers-talking-to-tinsay"
			}
		case progress >= tbwtTinsayBones:
			if p81Has(p, tbwtMarinatedBones, 1) {
				variant = "making-the-burnt-marinated-jogre-bones-giving-tinsay-the-perfect-jogre-bones"
			} else {
				variant = "reaching-tinsay-talking-to-tinsay-again-with-his-third-request"
			}
		case progress >= tbwtTinsaySandwich:
			variant = "reaching-tinsay-talking-to-tinsay-again-with-his-second-request"
		case progress >= tbwtTinsayBanana:
			variant = "reaching-tinsay-talking-to-tinsay-again"
		case stage >= tbwtStageStarted:
			variant = "reaching-tinsay-talking-to-tinsay"
		default:
			return nil
		}
	case tbwtTamayuIDs[npcID]:
		progress := tbwtState(p, tbwtTamayuKey)
		switch {
		case stage >= tbwtStageComplete && progress >= tbwtTamayuDone:
			if progress >= tbwtTamayuClaimed {
				variant = "post-quest-dialogue-with-the-brothers-subsequent-dialogue-with-tamayu"
			} else {
				variant = "post-quest-dialogue-with-the-brothers-talking-to-tamayu"
			}
		case stage < tbwtStageStarted:
			return nil
		case progress < tbwtTiadecheWaiting:
			tbwtSet(p, tbwtTamayuKey, tbwtTiadecheWaiting)
			variant = "talking-to-tamayu"
		case progress == tbwtTiadecheWaiting:
			variant = "talking-to-tamayu-talking-to-tamayu-again"
		case progress == tbwtTamayuWatched:
			variant = "talking-to-tamayu-subsequent-dialogue-with-tamayu"
		default:
			variant = "talking-to-tamayu-talking-to-tamayu-after-his-triumph-against-the-shaikahan"
		}
	case npcID == tbwtLubufuNPC:
		progress := tbwtState(p, tbwtLubufuKey)
		switch {
		case stage >= tbwtStageComplete || progress >= tbwtLubufuApprentice:
			variant = "talking-to-lubufu-subsequent-dialogue-with-lubufu"
		case progress >= tbwtLubufuGiven:
			variant = "talking-to-lubufu-talking-to-lubufu-after-delivering-raw-karambwanji"
		case progress >= tbwtLubufuFetch:
			variant = "talking-to-lubufu-delivering-raw-karambwanji-to-lubufu"
		case progress <= 0:
			// Met him once: the second talk is the "You
			// again!" recruitment branch.
			tbwtSet(p, tbwtLubufuKey, 1)
			variant = "talking-to-lubufu"
		default:
			variant = "talking-to-lubufu-talking-to-lubufu-again"
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(tbwtPage, variant)
}

// ---- prose conditions ----

func (t *taiBwoWannaiTrio) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	used, hasUsed := t.lastUsed[p]
	if !hasUsed {
		used = -1
	}
	has := func(itemID int) bool { return p81Has(p, itemID, 1) }
	answer := func(v bool) *bool { return p81Answer(v) }

	// Titles chosen when first meeting Timfraku.
	switch {
	case strings.Contains(value, "says they are a roving adventurer"):
		return answer(tbwtState(p, tbwtTitleKey) == 0)
	case strings.Contains(value, "says they are a travelling explorer"):
		return answer(tbwtState(p, tbwtTitleKey) == 1)
	case strings.Contains(value, "says they are a wandering wayfarer"):
		return answer(tbwtState(p, tbwtTitleKey) == 2)
	case strings.Contains(value, `says they are a "nobody"`):
		return answer(tbwtState(p, tbwtTitleKey) == 3)
	// Tai Bwo Wannai Cleanup is not tracked here.
	case strings.Contains(value, "not been doing the tai bwo wannai cleanup"):
		return answer(true)
	case strings.Contains(value, "completed at least one task"):
		return answer(false)
	// Tiadeche.
	case strings.Contains(value, "raw, cooked, or poisoned karambwan on tiadeche"):
		return answer(used == tbwtRawKarambwan || used == tbwtCookedKarambwanI || used == tbwtPoisonKarambwan)
	case strings.Contains(value, "gives tiadeche an empty karambwan vessel"):
		return answer(used == tbwtVessel)
	case strings.Contains(value, "gives tiadeche a raw karambwanji"):
		return answer(used == tbwtRawKarambwanji)
	case strings.Contains(value, "karambwan vessel with a raw karambwanji inside"):
		return answer(used == tbwtVesselLoaded)
	case strings.Contains(value, "has not received (another?) karambwan"):
		return answer(tbwtState(p, tbwtKarambwanKey) < 1)
	case strings.Contains(value, "does not have the crafting manual"):
		return answer(!has(tbwtCraftingManual))
	case strings.Contains(value, "has the crafting manual"):
		return answer(has(tbwtCraftingManual))
	case strings.Contains(value, "has done so"):
		return answer(tbwtState(p, tbwtTiadecheKey) >= tbwtTiadecheHasManual)
	case strings.Contains(value, "has not done so"):
		return answer(tbwtState(p, tbwtTiadecheKey) < tbwtTiadecheHasManual)
	}

	// Tamayu.
	huntOver := tbwtState(p, tbwtTamayuKey) >= tbwtTamayuDone
	spearFlags := tbwtState(p, tbwtSpearKey)
	watched := tbwtState(p, tbwtTamayuKey) >= tbwtTamayuWatched
	// The wiki branches choose the handed weapon: a plain
	// spear is the first "iron or better spear",
	// karambwan/poisoned spears are their own branches.
	// Without excluding them here, this condition shadows
	// every later branch.
	plainSpear := tbwtAcceptableSpear[used] && !tbwtPoisonedSpear[used] && !tbwtKPSpear[used]
	_, isPotion := tbwtAgilityDoses[used]
	agileEnough := tbwtState(p, tbwtAgilityKey) >= 4
	switch {
	case strings.Contains(value, "stuffed monkey or monkey corpse on tamayu"):
		return answer((used == tbwtMonkeyCorpse || used == tbwtStuffedMonkey) && !huntOver)
	case strings.Contains(value, "uses the monkey corpse on tamayu"):
		return answer((used == tbwtMonkeyCorpse || used == tbwtStuffedMonkey) && huntOver)
	case strings.Contains(value, "partially full agility potion on tamayu before handing the better spear"):
		return answer(isPotion && spearFlags&1 == 0 && watched)
	case strings.Contains(value, "partially full agility potion on tamayu after handing the better spear"):
		return answer(isPotion && spearFlags&1 != 0 && watched)
	case strings.Contains(value, "agility potion does not have four doses"):
		return answer(isPotion && tbwtAgilityDoses[used] < 4)
	case strings.Contains(value, "agility potion has one dose"):
		return answer(tbwtAgilityDoses[used] == 1)
	case strings.Contains(value, "agility potion has two doses"):
		return answer(tbwtAgilityDoses[used] == 2)
	case strings.Contains(value, "agility potion has three doses"):
		return answer(tbwtAgilityDoses[used] == 3)
	case strings.Contains(value, "agility potion has four doses"):
		return answer(tbwtAgilityDoses[used] == 4)
	case strings.Contains(value, "iron or better spear on tamayu"):
		return answer(plainSpear && watched && spearFlags&1 == 0)
	case strings.Contains(value, "next hunt with the iron spear"):
		return answer(plainSpear && watched && spearFlags&1 == 0)
	case strings.Contains(value, "asks to take them to his next battle"):
		return answer(isPotion && watched)
	case strings.Contains(value, "better spear and a four-dose agility potion and wants to join the hunt again"):
		return answer(spearFlags&1 != 0 && spearFlags&2 == 0 && spearFlags&4 == 0 &&
			agileEnough && !tbwtPoisonedSpear[used] && !tbwtKPSpear[used])
	case strings.Contains(value, "brings a poisoned spear to tamayu"):
		return answer(tbwtPoisonedSpear[used] && watched && agileEnough && !huntOver)
	case strings.Contains(value, "brings a poisoned karambwan spear"):
		return answer(tbwtKPSpear[used] && watched && agileEnough && !huntOver)
	}

	switch {
	// Lubufu's Karambwanji delivery.
	case strings.Contains(value, "has all 20 raw karambwanji"):
		return answer(p81Has(p, tbwtRawKarambwanji, 20))
	case strings.Contains(value, "has some raw karambwanji"):
		return answer(has(tbwtRawKarambwanji))
	case strings.Contains(value, "does not have 20 karambwanji"):
		return answer(!has(tbwtRawKarambwanji))
	case strings.Contains(value, "has the rest of the karambwanji"):
		return answer(false)
	// Reaching Tinsay.
	case strings.Contains(value, "climb the rocks from the sides"):
		return answer(true)
	case strings.Contains(value, "falls on the rocks"):
		return answer(false)
	case strings.Contains(value, "keeps their balance on the bridge"):
		return answer(p.Skills().CurrentLevel(game.SkillAgility) >= 15)
	case strings.Contains(value, "loses their balance on the bridge"):
		return answer(p.Skills().CurrentLevel(game.SkillAgility) < 15)
	// Tinsay.
	case strings.Contains(value, "baited karambwan vessel on tinsay"):
		return answer(used == tbwtVesselLoaded && tbwtState(p, tbwtTinsayKey) < tbwtTinsayDone)
	case strings.Contains(value, "only has regular karamjan rum or no rum"):
		return answer(!has(tbwtKaramjanRum2) && !has(tbwtKaramjanRum3))
	case strings.Contains(value, "karamjan rum with a whole banana inside"):
		return answer(has(tbwtKaramjanRum3))
	case strings.Contains(value, "karamjan rum with slices of banana inside"):
		return answer(has(tbwtKaramjanRum2))
	case strings.Contains(value, "doesn't have the rum"):
		return answer(!has(tbwtKaramjanRum2) && !has(tbwtKaramjanRum3))
	case strings.Contains(value, "puts the whole banana inside the karamjan rum"):
		return answer(false)
	case strings.Contains(value, "has the seaweed sandwich"):
		return answer(has(tbwtSeaweedSandwich))
	case strings.Contains(value, "gives the stuffed monkey to tinsay"):
		return answer(has(tbwtStuffedMonkey))
	case strings.Contains(value, "does not have the monkey skin sandwich"):
		return answer(!has(tbwtSeaweedSandwich) && !has(tbwtStuffedMonkey))
	case strings.Contains(value, "stuffs the seaweed into the monkey corpse"):
		return answer(false)
	case strings.Contains(value, "uses a knife on the monkey corpse"):
		return answer(false)
	case strings.Contains(value, "gives him regular jogre bones"):
		return answer(has(tbwtJogreBones))
	case strings.Contains(value, "uncooked jogre bones smothered with cooked karambwanji"):
		return answer(has(tbwtPastyBones4))
	case strings.Contains(value, "uncooked jogre bones smothered with raw karambwanji"):
		return answer(has(tbwtPastyBones3))
	case strings.Contains(value, "gives him burnt jogre bones with raw karambwanji paste"):
		return answer(has(tbwtPastyBones))
	case strings.Contains(value, "gives him burnt jogre bones with cooked karambwanji paste"):
		return answer(has(tbwtPastyBones2))
	case strings.Contains(value, "gives him burnt jogre bones"):
		return answer(has(tbwtBurntJogreBones))
	case strings.Contains(value, "cooked and marinated jogre bones but was not burnt first"):
		return answer(has(tbwtMarinatedBones2))
	case strings.Contains(value, "gives him cooked and marinated jogre bones as requested"):
		return answer(has(tbwtMarinatedBones))
	// Bones / paste preparation (only reached from the
	// item-on-object paths).
	case strings.Contains(value, "uses poisoned or regular karambwan paste on the bones"):
		return answer(false)
	case strings.Contains(value, "cook the jogre bones on a fire without level 30 cooking"):
		return answer(p.Skills().CurrentLevel(game.SkillCooking) < 30)
	case strings.Contains(value, "uses the jogre bones on a range"):
		return answer(true)
	case strings.Contains(value, "grinds the cooked karambwanji"):
		return answer(used == tbwtCookedKarambwan)
	case strings.Contains(value, "smothers the ground cooked karambwanji"):
		return answer(used == tbwtKarambwanjiP2)
	case strings.Contains(value, "cook the smothered jogre bones with cooked karambwanji"):
		return answer(used == tbwtPastyBones2)
	case strings.Contains(value, "grinds the raw karambwanji"):
		return answer(used == tbwtRawKarambwanji)
	case strings.Contains(value, "uses the raw karambwanji on the jogre bones"):
		return answer(used == tbwtKarambwanjiPaste)
	case strings.Contains(value, "cooks the raw karakbwanji paste-smothered"):
		return answer(used == tbwtPastyBones)
	// Tinsay's vessel / crafting manual.
	case strings.Contains(value, "uses an empty karambwan vessel on tinsay"):
		return answer(used == tbwtVessel)
	case strings.Contains(value, "vessel is empty"):
		return answer(used == tbwtVessel)
	case strings.Contains(value, "vessel is filled with karambwanji"):
		return answer(used == tbwtVesselLoaded)
	}
	return nil
}

// ---- dialogue events ----

func tbwtHasJunglePotion(p *game.Player) bool {
	return p81Attr(p, tbwtJungleStageAt) >= tbwtJungleComplete
}

// Capture 75 advances 0->1 on Timfraku's first reply and
// 1->2 before the prompt.
func (t *taiBwoWannaiTrio) handleStartLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != tbwtTimfrakuNPC {
		return
	}
	p := event.Player
	if !tbwtHasJunglePotion(p) {
		return
	}
	stage := t.quest.GetStage(p)
	if stage == 0 && strings.Contains(event.Text, "you would do better to") {
		t.quest.SetStage(p, 1)
		return
	}
	if stage == 1 && strings.Contains(event.Text, "I now ask you to do one last thing") {
		t.quest.SetStage(p, 2)
	}
}

// "Yes." on the start confirmation carries the quest slug.
func (t *taiBwoWannaiTrio) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != tbwtTimfrakuNPC || event.Hook != tbwtStartHook {
		return
	}
	p := event.Player
	if t.quest.GetStage(p) >= tbwtStageStarted || !tbwtHasJunglePotion(p) {
		return
	}
	t.quest.SetStage(p, tbwtStageStarted)
}

// Remember which "I am a ..." title the player picked, and
// Lubufu's agreement.
func (t *taiBwoWannaiTrio) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	value := strings.ToLower(event.Option)
	if event.NPCID == tbwtLubufuNPC {
		if strings.Contains(value, "could do with the help") {
			tbwtSet(p, tbwtLubufuKey, tbwtLubufuFetch)
		}
		return
	}
	if event.NPCID != tbwtTimfrakuNPC {
		return
	}
	switch {
	case strings.Contains(value, "roving adventurer"):
		tbwtSet(p, tbwtTitleKey, 0)
	case strings.Contains(value, "travelling explorer"):
		tbwtSet(p, tbwtTitleKey, 1)
	case strings.Contains(value, "wandering wayfarer"):
		tbwtSet(p, tbwtTitleKey, 2)
	case strings.Contains(value, "nobody"):
		tbwtSet(p, tbwtTitleKey, 3)
	}
}

// Condition branches that consume a used item before a
// message can run.
func (t *taiBwoWannaiTrio) handleConditionEvent(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID != tbwtPotionCondition {
		return
	}
	p := event.Player
	itemID, ok := t.lastUsed[p]
	if !ok {
		return
	}
	doses := tbwtAgilityDoses[itemID]
	if doses == 0 {
		return
	}
	p81Delete(p, itemID, 1)
	tbwtSet(p, tbwtAgilityKey, min(4, tbwtState(p, tbwtAgilityKey)+doses))
}

func (t *taiBwoWannaiTrio) handInLubufu(event *game.NpcDialogueActionEvent) bool {
	p := event.Player
	if event.StepID == tbwtLubufuAllMsg {
		p81Delete(p, tbwtRawKarambwanji, 20)
		tbwtSet(p, tbwtLubufuKey, tbwtLubufuGiven)
		tbwtSet(p, tbwtLubufuCount, 20)
		p.SendMessage("You hand Lubufu 20 raw Karambwanji.")
		event.Handled = true
		return true
	}
	if tbwtLubufuPartial[event.StepID] {
		given := tbwtState(p, tbwtLubufuCount)
		amount := 0
		if p.Inventory() != nil {
			amount = min(p.Inventory().GetAmount(tbwtRawKarambwanji), 20-given)
		}
		if amount <= 0 {
			return false
		}
		p81Delete(p, tbwtRawKarambwanji, amount)
		total := given + amount
		tbwtSet(p, tbwtLubufuCount, total)
		if total >= 20 {
			tbwtSet(p, tbwtLubufuKey, tbwtLubufuGiven)
		} else {
			tbwtSet(p, tbwtLubufuKey, tbwtLubufuFetch+total)
		}
		p.SendMessage("You hand Lubufu " + itoa(amount) + " raw Karambwanji.")
		event.Handled = true
		return true
	}
	return false
}

// ---- Tamayu's hunt scene ----

type tbwtCameraSender interface {
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
	SendJingle(id, delay int)
}

func tbwtCamera(p *game.Player) tbwtCameraSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(tbwtCameraSender)
	return sender
}

func (t *taiBwoWannaiTrio) huntActor(hunt *tbwtHunt, id int, at, face game.Location) *game.NPC {
	npc := p81SpawnOwner(t.api, id, at, hunt.player)
	if npc == nil {
		return nil
	}
	faceCopy := face
	npc.SetPositionToFace(&faceCopy)
	hunt.actors = append(hunt.actors, npc)
	return npc
}

func (t *taiBwoWannaiTrio) endHunt(p *game.Player, restore bool) {
	hunt := t.hunts[p]
	if hunt == nil {
		return
	}
	delete(t.hunts, p)
	t.rt.p81Cancel(hunt)
	for _, npc := range hunt.actors {
		t.api.RemoveNpc(npc)
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(hunt.wasBlocked)
	}
	if sender := tbwtCamera(p); sender != nil {
		sender.SendCameraReset()
	}
	if restore {
		p81Move(p, hunt.returnTile)
	}
}

// The captured Shaikahan hunt: village -> arena, camera
// sweep, actors, return. Capture 75 ticks 4523-4548 /
// 4599-4630.
func (t *taiBwoWannaiTrio) playHuntScene(p *game.Player, victory bool, onComplete func()) {
	if t.hunts[p] != nil {
		return
	}
	hunt := &tbwtHunt{player: p, returnTile: p.Location()}
	if queue := p.MovementQueue(); queue != nil {
		hunt.wasBlocked = queue.IsMovementBlocked()
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	t.hunts[p] = hunt
	p81Move(p, tbwtHuntPlayerTile)
	hunt.tamayu = t.huntActor(hunt, 4705,
		game.Location{X: 2523, Y: 4567, Z: 0}, game.Location{X: 2524, Y: 4567, Z: 0})
	hunt.shaikahan = t.huntActor(hunt, 4709,
		game.Location{X: 2524, Y: 4567, Z: 0}, game.Location{X: 2523, Y: 4567, Z: 0})
	t.huntActor(hunt, 2848, game.Location{X: 2506, Y: 4553, Z: 0}, game.Location{X: 2506, Y: 4553, Z: 0})
	t.huntActor(hunt, 2848, game.Location{X: 2520, Y: 4561, Z: 0}, game.Location{X: 2520, Y: 4561, Z: 0})
	t.huntActor(hunt, 2848, game.Location{X: 2534, Y: 4555, Z: 0}, game.Location{X: 2534, Y: 4555, Z: 0})
	t.huntActor(hunt, 283, game.Location{X: 2526, Y: 4574, Z: 0}, game.Location{X: 2526, Y: 4574, Z: 0})

	for index, move := range tbwtHuntCamera {
		move := move
		t.rt.p81Later(hunt, index*4, func() {
			if t.hunts[p] != hunt {
				return
			}
			if sender := tbwtCamera(p); sender != nil {
				motion := protocol.CameraMotionRates(232, 232, false)
				sender.SendCameraMoveTo(move[0], move[1], move[2], motion)
				sender.SendCameraLookAt(tbwtHuntLook[0], tbwtHuntLook[1], tbwtHuntLook[2], motion)
			}
		})
	}
	duration := 25
	if victory {
		duration = 31
		t.rt.p81Later(hunt, 14, func() {
			if t.hunts[p] != hunt {
				return
			}
			p81Move(p, game.Location{X: 2537, Y: 4568, Z: 0})
			t.huntActor(hunt, 4709,
				game.Location{X: 2540, Y: 4566, Z: 0}, game.Location{X: 2541, Y: 4565, Z: 0})
			t.huntActor(hunt, 4706,
				game.Location{X: 2541, Y: 4565, Z: 0}, game.Location{X: 2540, Y: 4566, Z: 0})
			t.huntActor(hunt, 283, game.Location{X: 2551, Y: 4578, Z: 0}, game.Location{X: 2551, Y: 4578, Z: 0})
			t.huntActor(hunt, 282, game.Location{X: 2551, Y: 4576, Z: 0}, game.Location{X: 2551, Y: 4576, Z: 0})
			if sender := tbwtCamera(p); sender != nil {
				motion := protocol.CameraMotionRates(232, 232, false)
				sender.SendCameraMoveTo(2552, 4566, 700, motion)
				sender.SendCameraLookAt(2541, 4565, 320, motion)
			}
		})
		t.rt.p81Later(hunt, 23, func() {
			if t.hunts[p] != hunt {
				return
			}
			t.rt.emitEvent("audio:play-song", map[string]any{"player": p, "trackId": 147})
			if sender := tbwtCamera(p); sender != nil {
				sender.SendJingle(190, 0)
			}
		})
	}
	for tick := 0; tick < duration; tick += 3 {
		tick := tick
		t.rt.p81Later(hunt, tick, func() {
			if t.hunts[p] != hunt {
				return
			}
			tamayuAnim, shaikahanAnim := 428, 1200
			if tick%6 == 0 {
				tamayuAnim, shaikahanAnim = 430, 1199
			}
			if hunt.tamayu != nil {
				hunt.tamayu.PerformAnimation(tamayuAnim, 0)
			}
			if hunt.shaikahan != nil {
				hunt.shaikahan.PerformAnimation(shaikahanAnim, 0)
			}
		})
	}
	t.rt.p81Later(hunt, duration, func() {
		if t.hunts[p] != hunt {
			return
		}
		if onComplete != nil {
			onComplete()
		}
		t.endHunt(p, true)
	})
}

// Tamayu's spear, once. His later transcript won't offer
// it again, so no room puts it on the ground.
func (t *taiBwoWannaiTrio) claimTamayuSpear(p *game.Player) bool {
	if tbwtState(p, tbwtTamayuKey) >= tbwtTamayuClaimed {
		return false
	}
	giveReward(p, tbwtRuneSpearKP, 1)
	tbwtSet(p, tbwtTamayuKey, tbwtTamayuClaimed)
	return true
}

func (t *taiBwoWannaiTrio) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	stepID := event.StepID
	if t.handInLubufu(event) {
		return
	}
	switch stepID {
	case tbwtTiadecheVesselMsg:
		p81Delete(p, tbwtVessel, 1)
	case tbwtTiadecheVesselBack:
		p81Give(p, tbwtVessel, 1)
	case tbwtTiadecheKarambMsg:
		p81Delete(p, tbwtRawKarambwanji, 1)
	case tbwtTiadecheLoadedMsg:
		p81Delete(p, tbwtVesselLoaded, 1)
		if tbwtState(p, tbwtTiadecheKey) < tbwtTiadecheManual {
			tbwtSet(p, tbwtTiadecheKey, tbwtTiadecheManual)
		}
	case tbwtTiadecheFirstCatch, tbwtTiadecheMoreCatch:
		p81Give(p, tbwtRawKarambwan, 1)
		tbwtSet(p, tbwtKarambwanKey, 1)
	case tbwtTiadecheReturn, tbwtTiadecheReturnAlt:
		if tbwtState(p, tbwtTiadecheKey) < tbwtTiadecheManual {
			tbwtSet(p, tbwtTiadecheKey, tbwtTiadecheManual)
		}
	case tbwtTiadecheManualMsg:
		p81Delete(p, tbwtCraftingManual, 1)
		tbwtSet(p, tbwtTiadecheKey, tbwtTiadecheDone)
		t.updateBrothers(p)
	case tbwtTinsayPauseMsg:
		if tbwtState(p, tbwtTinsayKey) < tbwtTinsayBanana {
			tbwtSet(p, tbwtTinsayKey, tbwtTinsayBanana)
		}
	case tbwtTinsayManualMsg:
		p81Give(p, tbwtCraftingManual, 1)
		if tbwtState(p, tbwtTiadecheKey) >= tbwtTiadecheManual {
			tbwtSet(p, tbwtTiadecheKey, tbwtTiadecheHasManual)
		}
	case tbwtTinsayBananaMsg:
		p81Delete(p, tbwtKaramjanRum2, 1)
		tbwtSet(p, tbwtTinsayKey, tbwtTinsaySandwich)
	case tbwtTinsaySandwichMsg:
		p81Delete(p, tbwtSeaweedSandwich, 1)
		tbwtSet(p, tbwtTinsayKey, tbwtTinsayBones)
	case tbwtTinsayPerfectMsg:
		p81Delete(p, tbwtMarinatedBones, 1)
		tbwtSet(p, tbwtTinsayKey, tbwtTinsayDone)
		t.updateBrothers(p)
	case tbwtTinsayCookedPaste:
		p81Delete(p, tbwtPastyBones4, 1)
	case tbwtTinsayRawPaste:
		p81Delete(p, tbwtPastyBones3, 1)
	case tbwtTinsayBurntRaw:
		p81Delete(p, tbwtPastyBones, 1)
	case tbwtTinsayBurntCooked:
		p81Delete(p, tbwtPastyBones2, 1)
	case tbwtTinsayMarinatedRaw:
		p81Delete(p, tbwtMarinatedBones2, 1)
	case tbwtTamayuSpearMsg:
		itemID, ok := t.lastUsed[p]
		if !ok {
			return
		}
		p81Delete(p, itemID, 1)
		flags := 0
		if tbwtAcceptableSpear[itemID] {
			flags |= 1
		}
		if tbwtPoisonedSpear[itemID] || tbwtKPSpear[itemID] {
			flags |= 2
		}
		if tbwtKPSpear[itemID] {
			flags |= 4
		}
		tbwtSet(p, tbwtSpearKey, flags)
	case tbwtTamayuWatchScene:
		t.playHuntScene(p, false, func() {
			if tbwtState(p, tbwtTamayuKey) < tbwtTamayuWatched {
				tbwtSet(p, tbwtTamayuKey, tbwtTamayuWatched)
			}
		})
	case tbwtTamayuHuntAction, tbwtTamayuPoisonHunt:
		t.playHuntScene(p, false, nil)
	case tbwtTamayuKillScene:
		t.playHuntScene(p, true, func() {
			if tbwtState(p, tbwtTamayuKey) < tbwtTamayuDone {
				tbwtSet(p, tbwtTamayuKey, tbwtTamayuDone)
			}
			t.updateBrothers(p)
		})
	case tbwtTamayuSkinAction:
		itemID, ok := t.lastUsed[p]
		if !ok {
			return
		}
		if itemID == tbwtMonkeyCorpse {
			p81Delete(p, itemID, 1)
		} else if itemID == tbwtStuffedMonkey {
			p81Delete(p, itemID, 1)
			p81Give(p, tbwtSeaweed, 1)
		} else {
			return
		}
		p81Give(p, tbwtMonkeySkin, 1)
		p81Give(p, tbwtMonkeyBones, 1)
		delete(t.lastUsed, p)
	case tbwtTamayuAttackXP:
		// The spear comes first: a level-up's pop-up ends
		// the transcript at this step, before the spear's
		// own.
		if !t.claimTamayuSpear(p) {
			return
		}
		p.Skills().AddExperiences(game.SkillAttack, 2500)
		p.Skills().AddExperiences(game.SkillStrength, 2500)
	case tbwtTamayuSpearReward:
		t.claimTamayuSpear(p)
	case tbwtLubufuVesselReward:
		p.Skills().AddExperiences(game.SkillFishing, 1500)
		// The transcript's own step: "either on the ground
		// with no inventory or in their inventory".
		giveReward(p, tbwtVessel, 1)
		tbwtSet(p, tbwtLubufuKey, tbwtLubufuApprentice)
	case tbwtLubufuVesselRecover:
		p81Give(p, tbwtVessel, 1)
	case tbwtTiadecheFishingXP:
		p.Skills().AddExperiences(game.SkillFishing, 5000)
		tbwtSet(p, tbwtTiadecheKey, tbwtTiadecheClaimed)
	case tbwtTinsayCookingXP:
		p.Skills().AddExperiences(game.SkillCooking, 5000)
		tbwtSet(p, tbwtTinsayKey, tbwtTinsayClaimed)
	case tbwtCompleteMsg:
		if t.quest.GetStage(p) >= tbwtStageBrothers && !t.quest.IsComplete(p) {
			if t.quest.GetStage(p) < tbwtStageReward {
				t.quest.SetStage(p, tbwtStageReward)
			}
			t.quest.Complete(p, CompleteOptions{})
		}
		event.Handled = true
		event.End = true
	default:
		if tbwtTinsayVesselHandover[stepID] {
			p81Delete(p, tbwtVessel, 1)
			p81Delete(p, tbwtVesselLoaded, 1)
			return
		}
		if doses, ok := tbwtTamayuPotionMsgs[stepID]; ok {
			if itemID, ok := t.lastUsed[p]; ok && tbwtAgilityDoses[itemID] != 0 {
				p81Delete(p, itemID, 1)
			}
			tbwtSet(p, tbwtAgilityKey, min(4, tbwtState(p, tbwtAgilityKey)+doses))
		}
	}
}

// ---- item conversions ----

func (t *taiBwoWannaiTrio) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	has := func(itemID int) bool { return ids[itemID] }
	handled := true
	switch {
	case has(tbwtJogreBones) && has(tbwtTinderbox):
		if p.Skills().CurrentLevel(game.SkillFiremaking) < 30 {
			p.SendMessage(tbwtNeedFiremaking)
		} else {
			tbwtSwap(p, tbwtJogreBones, tbwtBurntJogreBones)
			p.Skills().AddExperiences(game.SkillFiremaking, 250)
			p.SendMessage("You set the Jogre bones on fire. They soon burn out.")
		}
	case has(tbwtRawKarambwanji) && has(tbwtVessel):
		tbwtSwap(p, tbwtRawKarambwanji, tbwtVesselLoaded)
		p81Delete(p, tbwtVessel, 1)
		p.SendMessage("You load the Karambwan vessel with the raw Karambwanji.")
	case has(tbwtRawKarambwanji) && has(tbwtPestleMortar):
		tbwtSwap(p, tbwtRawKarambwanji, tbwtKarambwanjiPaste)
		p.SendMessage("You grind the raw Karambwanji to form a sticky paste.")
	case has(tbwtCookedKarambwan) && has(tbwtPestleMortar):
		tbwtSwap(p, tbwtCookedKarambwan, tbwtKarambwanjiP2)
		p.SendMessage("You grind the cooked Karambwanji to form a sticky paste.")
	case has(tbwtRawKarambwan) && has(tbwtPestleMortar):
		tbwtSwap(p, tbwtRawKarambwan, tbwtKarambwanPaste)
		p.SendMessage("You grind the karambwan to form a sticky paste.")
	case has(tbwtPoisonKarambwan) && has(tbwtPestleMortar):
		tbwtSwap(p, tbwtPoisonKarambwan, tbwtKarambwanPaste2)
		p.SendMessage("You grind the karambwan to form a sticky paste.")
	case has(tbwtCookedKarambwanI) && has(tbwtPestleMortar):
		tbwtSwap(p, tbwtCookedKarambwanI, tbwtKarambwanPaste3)
		p.SendMessage("You grind the karambwan to form a sticky paste.")
	case has(tbwtKarambwanjiPaste) && has(tbwtJogreBones):
		tbwtSwap(p, tbwtJogreBones, tbwtPastyBones3)
		p81Delete(p, tbwtKarambwanjiPaste, 1)
		p.SendMessage("You smother the raw Karambwanji paste over the Jogre bones.")
	case has(tbwtKarambwanjiPaste) && has(tbwtBurntJogreBones):
		tbwtSwap(p, tbwtBurntJogreBones, tbwtPastyBones)
		p81Delete(p, tbwtKarambwanjiPaste, 1)
		p.SendMessage("You smother the raw Karambwanji paste over the burnt Jogre bones.")
	case has(tbwtKarambwanjiP2) && has(tbwtJogreBones):
		tbwtSwap(p, tbwtJogreBones, tbwtPastyBones4)
		p81Delete(p, tbwtKarambwanjiP2, 1)
		p.SendMessage("You smother the cooked Karambwanji paste over the Jogre bones.")
	case has(tbwtKarambwanjiP2) && has(tbwtBurntJogreBones):
		tbwtSwap(p, tbwtBurntJogreBones, tbwtPastyBones2)
		p81Delete(p, tbwtKarambwanjiP2, 1)
		p.SendMessage("You smother the cooked Karambwanji paste over the burnt Jogre bones.")
	case has(tbwtSeaweed) && has(tbwtMonkeyCorpse):
		tbwtSwap(p, tbwtMonkeyCorpse, tbwtStuffedMonkey)
		p81Delete(p, tbwtSeaweed, 1)
		p.SendMessage("You stuff the seaweed into the monkey corpse, creating a stuffed monkey.")
	case has(tbwtSeaweed) && has(tbwtMonkeySkin):
		tbwtSwap(p, tbwtMonkeySkin, tbwtSeaweedSandwich)
		p81Delete(p, tbwtSeaweed, 1)
		p.SendMessage("You sandwich the seaweed into the monkey skin.")
	case has(tbwtMonkeyCorpse) && has(tbwtKnife):
		p.SendMessage("You don't know how to skin a monkey ... yet.")
	case has(tbwtBanana) && has(tbwtKnife):
		tbwtSwap(p, tbwtBanana, tbwtSlicedBanana)
		p.SendMessage("You deftly chop the bananas into slices.")
	case has(tbwtBanana) && has(tbwtKaramjanRum):
		tbwtSwap(p, tbwtBanana, tbwtKaramjanRum3)
		p81Delete(p, tbwtKaramjanRum, 1)
		p.SendMessage("You stuff the banana into the neck of the bottle. You begin to wonder why.")
	case has(tbwtSlicedBanana) && has(tbwtKaramjanRum):
		tbwtSwap(p, tbwtSlicedBanana, tbwtKaramjanRum2)
		p81Delete(p, tbwtKaramjanRum, 1)
		p.SendMessage("You add the banana slices to the Karamjan rum.")
	default:
		spear, isSpear := 0, false
		for id := range ids {
			if _, ok := tbwtKPByBase[id]; ok {
				spear, isSpear = id, true
			}
		}
		switch {
		case isSpear && (has(tbwtKarambwanPaste) || has(tbwtKarambwanPaste2) || has(tbwtKarambwanPaste3)):
			tbwtSwap(p, spear, tbwtKPByBase[spear])
			p.SendMessage("You smear the karambwan paste over the spear.")
		case isSpear && (has(tbwtRawKarambwan) || has(tbwtCookedKarambwanI) || has(tbwtPoisonKarambwan)):
			p.SendMessage("This blasted Karambwan just falls off the spear! My life is becoming such a grind...")
		default:
			handled = false
		}
	}
	if handled {
		event.Handled = true
	}
}

func (t *taiBwoWannaiTrio) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	npcID := event.NpcID
	itemID := event.ItemID
	stage := t.quest.GetStage(p)

	if npcID == tbwtLubufuNPC && itemID == tbwtRawKarambwanji {
		progress := tbwtState(p, tbwtLubufuKey)
		if progress < tbwtLubufuFetch || progress >= tbwtLubufuGiven {
			return
		}
		t.lastUsed[p] = itemID
		t.rt.startTranscript(p, npcID, tbwtPage,
			"talking-to-lubufu-delivering-raw-karambwanji-to-lubufu", event.Target)
		event.Handled = true
		return
	}

	if tbwtTiadecheIDs[npcID] {
		progress := tbwtState(p, tbwtTiadecheKey)
		if stage < tbwtStageStarted {
			return
		}
		if itemID == tbwtCraftingManual && progress >= tbwtTiadecheManual && progress < tbwtTiadecheDone {
			t.lastUsed[p] = itemID
			t.rt.startTranscript(p, npcID, tbwtPage,
				"talking-to-tiadeche-subsequent-dialogue-with-tiadeche", event.Target)
			event.Handled = true
			return
		}
		if progress != tbwtTiadecheWaiting {
			return
		}
		switch itemID {
		case tbwtVessel, tbwtVesselLoaded, tbwtRawKarambwanji,
			tbwtRawKarambwan, tbwtCookedKarambwanI, tbwtPoisonKarambwan:
		default:
			return
		}
		t.lastUsed[p] = itemID
		t.rt.startTranscript(p, npcID, tbwtPage,
			"talking-to-tiadeche-talking-to-tiadeche-again", event.Target)
		event.Handled = true
		return
	}

	if tbwtTinsayIDs[npcID] {
		progress := tbwtState(p, tbwtTinsayKey)
		if itemID == tbwtVessel || itemID == tbwtVesselLoaded {
			if progress >= tbwtTinsayDone {
				if tbwtState(p, tbwtTiadecheKey) < tbwtTiadecheManual {
					return
				}
				t.lastUsed[p] = itemID
				// The variant opens with the previous
				// hand-in's two lines and a wiki "jump
				// above" the runtime cannot follow; skip
				// to the vessel condition.
				t.rt.startTranscriptSelect(p, npcID, tbwtPage,
					"making-the-burnt-marinated-jogre-bones-subsequent-dialogue-with-tinsay",
					event.Target,
					func(steps []definition.DialogueStep) []definition.DialogueStep {
						if len(steps) <= 3 {
							return steps
						}
						return steps[3:]
					})
				event.Handled = true
			} else {
				p.SendMessage("You first help me, then I'll help you.")
				event.Handled = true
			}
			return
		}
		if progress == tbwtTinsayBanana && (itemID == tbwtKaramjanRum2 || itemID == tbwtKaramjanRum3) {
			t.lastUsed[p] = itemID
			t.rt.startTranscript(p, npcID, tbwtPage,
				"reaching-tinsay-talking-to-tinsay-again", event.Target)
			event.Handled = true
			return
		}
		if progress == tbwtTinsaySandwich && (itemID == tbwtSeaweedSandwich || itemID == tbwtStuffedMonkey) {
			t.lastUsed[p] = itemID
			t.rt.startTranscript(p, npcID, tbwtPage,
				"reaching-tinsay-talking-to-tinsay-again-with-his-second-request", event.Target)
			event.Handled = true
			return
		}
		if progress == tbwtTinsayBones {
			switch itemID {
			case tbwtJogreBones, tbwtBurntJogreBones, tbwtPastyBones,
				tbwtPastyBones2, tbwtPastyBones3, tbwtPastyBones4,
				tbwtMarinatedBones2, tbwtMarinatedBones:
			default:
				return
			}
			t.lastUsed[p] = itemID
			variant := "reaching-tinsay-talking-to-tinsay-again-with-his-third-request"
			if itemID == tbwtMarinatedBones {
				variant = "making-the-burnt-marinated-jogre-bones-giving-tinsay-the-perfect-jogre-bones"
			}
			t.rt.startTranscript(p, npcID, tbwtPage, variant, event.Target)
			event.Handled = true
		}
		return
	}

	if tbwtTamayuIDs[npcID] {
		if stage < tbwtStageStarted {
			return
		}
		progress := tbwtState(p, tbwtTamayuKey)
		if itemID == tbwtMonkeyCorpse || itemID == tbwtStuffedMonkey {
			t.lastUsed[p] = itemID
			if progress >= tbwtTamayuDone {
				// The skinning branch sits behind a wiki
				// "end" marker in the triumph variant, so
				// play only the conditions (the corpse
				// branch).
				t.rt.startTranscriptSelect(p, npcID, tbwtPage,
					"talking-to-tamayu-talking-to-tamayu-after-his-triumph-against-the-shaikahan",
					event.Target,
					func(steps []definition.DialogueStep) []definition.DialogueStep {
						out := []definition.DialogueStep{}
						for _, step := range steps {
							if step.Type == "condition" {
								out = append(out, step)
							}
						}
						return out
					})
			} else {
				t.rt.startTranscript(p, npcID, tbwtPage,
					"talking-to-tamayu-using-several-items-on-tamayu", event.Target)
			}
			event.Handled = true
			return
		}
		if progress >= tbwtTamayuWatched &&
			(tbwtAgilityDoses[itemID] != 0 || tbwtAcceptableSpear[itemID] ||
				tbwtPoisonedSpear[itemID] || tbwtKPSpear[itemID]) {
			t.lastUsed[p] = itemID
			t.rt.startTranscript(p, npcID, tbwtPage,
				"talking-to-tamayu-using-several-items-on-tamayu", event.Target)
			event.Handled = true
		}
	}
}

func (t *taiBwoWannaiTrio) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	// The cooking-object name comes from the object
	// manager's definition for the clicked loc; without a
	// manager the conversion fails closed.
	objectName := ""
	if manager := t.api.GetObjectManager(); manager != nil {
		if def := manager.Definition(event.ObjectID, event.Player); def != nil {
			objectName = def.Name()
		}
	}
	if !tbwtCookingObjects[objectName] {
		return
	}
	p := event.Player
	switch event.ItemID {
	case tbwtJogreBones:
		event.Handled = true
		furnace := objectName == "Furnace"
		if !furnace && p.Skills().CurrentLevel(game.SkillFiremaking) < 30 {
			p.SendMessage(tbwtNeedFiremaking)
			return
		}
		p81Delete(p, tbwtJogreBones, 1)
		p81Give(p, tbwtBurntJogreBones, 1)
		if furnace {
			p.Skills().AddExperiences(game.SkillCooking, tbwtFurnaceCookXP)
		} else {
			p.Skills().AddExperiences(game.SkillFiremaking, 250)
		}
		p.SendMessage("You burn the Jogre bones.")
	case tbwtPastyBones:
		event.Handled = true
		if p.Skills().CurrentLevel(game.SkillCooking) < 30 {
			p.SendMessage("You heat the bones, but they don't look any different.")
			return
		}
		p81Delete(p, tbwtPastyBones, 1)
		p81Give(p, tbwtMarinatedBones, 1)
		p.SendMessage("You marinate the burnt bones perfectly.")
	case tbwtPastyBones2:
		event.Handled = true
		p81Delete(p, tbwtPastyBones2, 1)
		p81Give(p, tbwtAshes, 1)
		p.SendMessage("The cooked karambwanji paste catches fire and explodes.")
	case tbwtPastyBones3:
		event.Handled = true
		if p.Skills().CurrentLevel(game.SkillFiremaking) < 30 {
			p.SendMessage(tbwtNeedFiremaking)
			return
		}
		p81Delete(p, tbwtPastyBones3, 1)
		p81Give(p, tbwtPastyBones, 1)
		p.Skills().AddExperiences(game.SkillFiremaking, 250)
		p.SendMessage("You burn the Karambwanji paste onto the Jogre bones.")
	case tbwtPastyBones4:
		event.Handled = true
		p81Delete(p, tbwtPastyBones4, 1)
		p81Give(p, tbwtAshes, 1)
		p.SendMessage("The cooked karambwanji paste catches fire and explodes.")
	case tbwtMarinatedBones2:
		event.Handled = true
		p.SendMessage("You heat the bones, but they don't look any different.")
	}
}

// The tribal statue is prayable once Tinsay has repaired
// it; the huts stay shut.
func (t *taiBwoWannaiTrio) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if tbwtStatueIDs[event.ObjectID] {
		event.Handled = true
		if tbwtState(p, tbwtTinsayKey) < tbwtTinsayDone {
			p.SendMessage("You do not have permission to pray here.")
			return
		}
		skills := p.Skills()
		skills.SetCurrentLevel(game.SkillPrayer, skills.MaxLevel(game.SkillPrayer), true)
		p.SendMessage("You pray at the tribal statue and your prayer is restored.")
		return
	}
	if event.ObjectID == tbwtBambooDoorObj && t.quest.GetStage(p) < tbwtStageComplete {
		event.Handled = true
		p.SendMessage("You do not have permission to enter here")
	}
}

// Wiki-export artefact: a couple of lines end in stray
// "}}" braces.
func (t *taiBwoWannaiTrio) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil {
		return
	}
	if strings.HasSuffix(event.Text, "}}") {
		event.Text = strings.TrimRight(event.Text, "}")
	}
}

func (t *taiBwoWannaiTrio) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	delete(t.lastUsed, p)
	// Upstream ends the scene and puts the player back at
	// the hunt's return tile before the save.
	t.endHunt(p, true)
}

func (t *taiBwoWannaiTrio) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	t.endHunt(event.Player, false)
}

// Old saves used 5 for completion; native completion is 6.
func (t *taiBwoWannaiTrio) migrateLegacyStage(p *game.Player) {
	if t.quest.GetStage(p) == 5 && !t.quest.IsComplete(p) {
		t.quest.SetStage(p, tbwtStageComplete)
	}
}

func (t *taiBwoWannaiTrio) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	t.migrateLegacyStage(event.Player)
	t.rt.refreshQuestList(event.Player, false)
}

func registerTaiBwoWannaiTrio(rt *runtime, api *plugins.Api) *taiBwoWannaiTrio {
	t := &taiBwoWannaiTrio{
		rt: rt, api: api,
		lastUsed: map[*game.Player]int{},
		hunts:    map[*game.Player]*tbwtHunt{},
	}
	for _, key := range []string{
		tbwtTiadecheKey, tbwtTinsayKey, tbwtTamayuKey, tbwtLubufuKey,
		tbwtAgilityKey, tbwtSpearKey, tbwtTitleKey, tbwtKarambwanKey,
		tbwtLubufuCount,
	} {
		api.PersistAttribute(key)
	}
	coins := tbwtCoins
	t.quest = rt.registerQuest(api, QuestDef{
		Key:             "tai_bwo_wannai_trio",
		Name:            tbwtPage,
		VarpID:          tbwtVarp,
		HasVarp:         true,
		StartedValue:    intPtr(tbwtStageStarted),
		CompletionValue: intPtr(tbwtStageComplete),
		QuestPoints:     2,
		RewardItemID:    &coins,
		RewardItemLabel: "2,000 Coins",
		OtherRewards: []string{
			"Access to Tamayu's Spear Stall",
			"Access to Tiadeche's Karambwan Stall",
			"Ability to pray at the tribal statue",
		},
		BuildJournal: t.buildJournal,
		OnReward:     t.grantReward,
	})
	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", t.handleStartLine)
	api.OnCustomEvent("npc-dialogue:choice", t.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", t.handleConditionEvent)
	api.OnItemOnItem(t.handleItemOnItem, nil)
	api.OnItemOnNpc(t.handleItemOnNpc, nil)
	noted := false
	api.OnItemOnObject(t.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(t.handleObjectInteraction)
	api.OnCustomEvent("npc-dialogue:line", t.handleLine)
	api.OnPlayerLogout(t.handleLogout)
	api.OnPlayerDeath(t.handlePlayerDeath)
	api.OnPlayerLogin(t.handleLogin)
	return t
}
