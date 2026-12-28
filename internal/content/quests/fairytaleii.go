package quests

import (
	"reflect"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Fairytale II - Cure a Queen (members), ported from
// FairytaleIICureAQueen.Quest.js (1,288 lines).
//
// The words come from the "Fairytale II - Cure a Queen"
// transcript page; shared NPC pages ("Fairy Nuff", "Fairy
// Godfather", "Fairy Queen", "Fairy Fixit") supply the
// post-quest tails. This file supplies the variant
// selector, the prose condition answers, the
// certificate/shelf puzzle, the Godfather permission, the
// hideout, the Godfather pickpocket, the magic essence
// brewing and the queen's awakening.
//
// Quest key "fairytale_ii_cure_a_queen" (exact upstream
// key; the fairy-ring system gates on this quest's
// started/permission state through the fairy-rings:*
// events answered below).
//
// Stage (varbit 2326 "fairy2_queencure_quest" bits 0-6,
// varp 810; confirmed upstream with lookup-gameval and
// cross-checked against the cache NPC/loc transforms that
// key on the same varbit):
//    0 not started,
//    5 Martin asked me to wait for his crops (2333 martinchat set),
//   10 crops grown, Martin tells me to investigate,
//   20 I agreed; Nuff's room is ransacked (2327 cert visible, 2332 Nuff hidden),
//   30 I studied the certificate,
//   40 the Godfather gave me permission to use the fairy rings (2328/2329),
//   45 I reached the fairy resistance hideout,
//   50 Fairy Nuff asked me to pickpocket the Godfather (1808 set to 2),
//   60 I have the Queen's secateurs,
//   65 I gave them to Nuff, who needs a potion of magic essence (recipe),
//   70 I have visited the cosmic and gorak planes again,
//   72 star flower added to a vial of water (magic essence unf),
//   73 gorak claw powder added (magic essence),
//   75 the potion was used on the Fairy Queen,
//   90 complete (cache DB row 47 column 19 requires varbit 2326 >= 90;
//      older durable saves at 80 are migrated to 90 on login).
//
// Sibling varbits written alongside the stage (all in
// varp 810 unless noted): 2327 fairynuff_cert_taken, 2328
// fairyring_use, 2329 fairyring_permission, 2330
// fairyring_cosmic_plane, 2331 fairyring_gorack_plane,
// 2332 fairy2_nuffvisible, 2333 fairy2_martinchat, 2334
// fairy2_universal_mystery, 2335 fairy2_rewardgiven, 2336
// fairy2_certificute_examined, 2337 fairy2_chefchat, 2338
// fairy2_sign_read, 2339 fairy2_trashed_camera_pan, 2382
// fairy2_gorak_killed; 1808 is FT1's
// fairy_godfather_check bit in varp 671 (Godfather
// becomes pickpocketable).
//
// Rewards per the wiki: 2 Quest points, 3,500 Herblore /
// 2,500 Thieving XP, an antique lamp (2,500 XP, any skill
// over 30) and the fairy ring network.
//
// Gaps/approximations (upstream's own, kept, plus Go
// limits named last):
// - The star flower page says plants begin blooming
//   within one minute, while the quick guide says 2-5
//   minutes; this plugin uses a one-minute timer and does
//   not model the faster growth caused by more players
//   being present.
// - The queen's awakening scene has several speakers
//   (Queen, Nuff, Very Wise) but the shared transcript
//   replay renders one chathead; the qUAH/lamp/complete
//   step ids are hooked instead of re-authoring the scene.
// - Pickpocket success is a level-scaled roll (min 40
//   Thieving, not boostable); failing teleports to the
//   Lumbridge Swamp shed as the wiki describes.
// - Brewing is gated until Fairy Nuff finishes explaining
//   the recipe; the Wiki's early-mix failure is
//   represented as a refusal rather than a wasted potion.
// - The multi-tile sleeping queen loc 16316 has no
//   generated identifier, so it is a raw constant here
//   (as FT1's grove wall).
// - Fairy Nuff's Talk-to is claimed through the
//   any-NPC interaction hook: FT1's own variant selector
//   answers for her after FT1 (its "after-fairytale-part-1")
//   and would otherwise beat this quest's selector.
// - Go limits: the fairy-rings:* answers accept the
//   shared FairyRingDestinationEvent (holygrail.go), the
//   FairyRingAccessEvent below, and map payloads; the
//   destination event carries no origin tile, so DJQ and
//   the sign-skipped AJS keep the player at their current
//   tile (upstream's origin fallback). The star-plane
//   area process rides OnPlayerProcess gated to the plane
//   bounds instead of a registered Area.

const (
	ft2Page      = "Fairytale II - Cure a Queen"
	ft2StartHook = "quest:fairytale-ii-cure-a-queen:start"

	ft2MartinNPC      = 5832
	ft2VeryWiseNPC    = 1847
	ft2CoordinatorNPC = 5835
	ft2ChefNPC        = 5856
	ft2CosmicNPC      = 1835
	ft2GorakNPC       = 1834 // the FT2 gorak plane; GWD goraks are 3141
	ft2StarflowerNPC  = 1857
	ft2ZanarisCowNPC  = 5842

	ft2Varp             = 810
	ft2VarbitQuest      = 2326 // "fairy2_queencure_quest", bits 0-6
	ft2VarbitCertTaken  = 2327 // bits 7-8
	ft2VarbitRingUse    = 2328 // bit 9
	ft2VarbitRingPerm   = 2329 // bits 10-11
	ft2VarbitCosmic     = 2330 // bit 12
	ft2VarbitGorakPlane = 2331 // bit 13
	ft2VarbitNuffVis    = 2332 // bit 14
	ft2VarbitMartinChat = 2333 // bit 15
	ft2VarbitMystery    = 2334 // bit 16
	ft2VarbitReward     = 2335 // bit 17
	ft2VarbitCertExam   = 2336 // bit 18
	ft2VarbitChefChat   = 2337 // bits 19-20
	ft2VarbitSignRead   = 2338 // bits 21-23 (4 = read with the certificate)
	ft2VarbitTrashedPan = 2339 // bit 24
	ft2VarbitGorakKill  = 2382 // bit 26
	ft2VarbitGodfather  = 1808 // FT1's check, varp 671 bits 24-25

	ft2StageWaiting     = 5
	ft2StageReady       = 10
	ft2StageInvestigate = 20
	ft2StageStudied     = 30
	ft2StagePermission  = 40
	ft2StageHideout     = 45
	ft2StagePickpocket  = 50
	ft2StageSecateurs   = 60
	ft2StageHandedOver  = 65
	ft2StageIngredients = 70
	ft2StageUnfinished  = 72
	ft2StageFinished    = 73
	ft2StagePotionUsed  = 75
	ft2StageComplete    = 90
	ft2LegacyComplete   = 80

	ft2Certificate     = 9025
	ft2CertFrontIface  = 423
	ft2CertBackIface   = 424
	ft2SignIface       = 425
	ft2DocumentScript  = 2524
	ft2QueensSecateurs = 9020
	ft2GorakClaws      = 9016
	ft2GorakPowder     = 9018
	ft2StarFlower      = 9017
	ft2EssenceUnf      = 9019
	ft2EssenceXP       = 130
	ft2VialOfWater     = 227
	ft2Vial            = 229
	ft2PestleMortar    = 233
	// Wiki (Antique lamp (A Tail of Two Cats)): the Fairy
	// Queen's lamp is that quest's 2,500 XP lamp, rubbed
	// there.
	ft2AntiqueLamp = 6543

	ft2QueenBedObj = 16316 // sleeping "Fairy Queen" multi loc

	ft2MartinOption   = "Ask about the quest."
	ft2MartinWaitMS   = 5.5 * 60 * 1000
	ft2StarGrowthMS   = 60 * 1000
	ft2RoomPanTicks   = 9
	ft2PlaneCosmicBit = 1 << 0
	ft2PlaneGorakBit  = 1 << 1

	// Transcript step ids.
	ft2CertShowTalkCond = "dfIa3p"
	ft2ShelfWrongCond   = "1E1huy"
	ft2ShelfRightCond   = "RnasHV"
	ft2ShelfFullCond    = "uSZg_Z"
	ft2PickFullCond     = "5dBfKL"
	ft2PickSuccessCond  = "bx036-"
	ft2PickAlreadyCond  = "ntjs-9"
	ft2PickFailCond     = "wyNz16"
	ft2PotionNoneCond   = "ELvtOa"
	ft2PotionUnfCond    = "zEkOlM"
	ft2PotionReadyCond  = "FJYR1J"
	ft2RewardNoRoomCond = "-LSx7-"
	ft2RewardRoomCond   = "e2I60y"
	ft2NuffIntroAction  = "YO3q33"
	ft2HandOverMsg      = "j-qUAH"
	ft2PickFailedMsg    = "NBfLls"
	ft2RewardLampMsg    = "SuXalx"
	ft2CompleteAction   = "Vca-Ck"
	ft2ChefCondition    = "ucI2OP"
	ft2RewardGivenAttr  = "fairytale-ii-cure-a-queen:reward-given"
	ft2RoomPanAttr      = "quest.fairytale-ii-cure-a-queen:nuff-room-pan"
	ft2CertTakenAttr    = "quest.fairytale-ii-cure-a-queen:certificate-taken"
	ft2StudiedAttr      = "quest.fairytale-ii-cure-a-queen:certificate-studied"
	ft2DeniedAttr       = "quest.fairytale-ii-cure-a-queen:godfather-denied"
	ft2PlanesAttr       = "quest.fairytale-ii-cure-a-queen:planes"
	ft2ChefAttr         = "quest.fairytale-ii-cure-a-queen:chef-chat"
	ft2SignAttr         = "quest.fairytale-ii-cure-a-queen:sign-read"
	ft2MysteryAttr      = "quest.fairytale-ii-cure-a-queen:universal-mystery"
	ft2GorakAttr        = "quest.fairytale-ii-cure-a-queen:gorak-killed"
	ft2MartinTalkAttr   = "quest.fairytale-ii-cure-a-queen:martin-talk-at"
	ft2RecipeAttr       = "quest.fairytale-ii-cure-a-queen:potion-recipe-taught"
	ft2GrowthAtAttr     = "quest.fairytale-ii-cure-a-queen:starflower-growth-at"
	ft2AvailableAttr    = "quest.fairytale-ii-cure-a-queen:starflower-available"

	// Variants (from the quest page unless noted).
	ft2MartinFirstVar   = "starting-off-talking-to-martin"
	ft2MartinWaitVar    = "starting-off-talking-to-martin-before-5-minutes-have-passed"
	ft2MartinReadyVar   = "starting-off-talking-to-martin-after-5-minutes-have-passed"
	ft2MartinAgainVar   = "starting-off-talking-to-martin-again-after-starting-the-quest"
	ft2GodfatherStart   = "starting-off-talking-to-the-fairy-godfather"
	ft2GodfatherDenied  = "starting-off-talking-to-fairy-godfather-again-after-denying-his-request"
	ft2GodfatherPerm    = "starting-off-talking-to-the-fairy-godfather-after-getting-permission-to-use-the-fairy-rings"
	ft2CoordinatorVar   = "starting-off-co-ordinator"
	ft2FixitVar         = "starting-off-fairy-fixit"
	ft2ShelfSearchVar   = "locating-the-hideout-searching-for-fairy-nuff-s-certificate"
	ft2NuffIntroVar     = "in-the-hideout-talking-to-fairy-nuff"
	ft2NuffAgainVar     = "in-the-hideout-talking-to-fairy-nuff-again"
	ft2NuffRecapVar     = "curing-the-queen-talking-to-fairy-nuff-after-visiting-the-cosmic-plane-and-gorak-plane"
	ft2NuffPotionVar    = "curing-the-queen-talking-to-fairy-nuff-again"
	ft2NuffLostSecVar   = "curing-the-queen-returning-to-fairy-nuff-after-losing-the-secateurs"
	ft2NuffGiveSecVar   = "curing-the-queen-bringing-fairy-nuff-the-secateurs"
	ft2PickpocketVar    = "in-the-hideout-pickpocketing-the-secateurs"
	ft2VeryWiseVar      = "in-the-hideout-talking-to-fairy-very-wise-again"
	ft2CosmicVar        = "curing-the-queen-talking-to-the-cosmic-being"
	ft2WakeVar          = "curing-the-queen-after-using-the-magic-essence-potion-on-the-fairy-queen"
	ft2VeryWiseCuredVar = "curing-the-queen-talking-to-fairy-very-wise-after-curing-the-queen"
)

var (
	ft2GodfatherIDs = map[int]bool{1840: true, 5837: true}
	ft2NuffIDs      = map[int]bool{1841: true, 5836: true}
	ft2QueenIDs     = map[int]bool{1161: true, 1842: true}
	ft2FixitIDs     = map[int]bool{7332: true, 7333: true}
	// Magic essence doses, 4 -> 1.
	ft2EssenceDoses = []int{9021, 9022, 9023, 9024}

	ft2CertBeforeStudy = map[string]bool{
		"HOEOez": true, "IznESa": true, "eOKuqb": true, "eQw7c6": true,
	}
	ft2CertAfterStudy = map[string]bool{
		"hNZlpT": true, "ucI2OP": true, "pwsAFt": true, "2OgD4O": true,
	}
	ft2CertificateVariants = map[int]string{
		1840: "locating-the-hideout-using-the-certificate-on-various-npcs-fairy-godfather",
		5837: "locating-the-hideout-using-the-certificate-on-various-npcs-fairy-godfather",
		5842: "locating-the-hideout-using-the-certificate-on-various-npcs-any-zanaris-cow-but-the-dairy-cow",
		5843: "locating-the-hideout-using-the-certificate-on-various-npcs-sheep",
		5844: "locating-the-hideout-using-the-certificate-on-various-npcs-sheep",
		5845: "locating-the-hideout-using-the-certificate-on-various-npcs-sheep",
		5846: "locating-the-hideout-using-the-certificate-on-various-npcs-sheep",
		5856: "locating-the-hideout-using-the-certificate-on-various-npcs-fairy-chef",
		5840: "locating-the-hideout-using-the-certificate-on-various-npcs-gatekeeper",
		5855: "locating-the-hideout-using-the-certificate-on-various-npcs-gatekeeper",
		5835: "locating-the-hideout-using-the-certificate-on-various-npcs-co-ordinator",
		1841: "locating-the-hideout-using-the-certificate-on-various-npcs-fairy-nuff",
		5836: "locating-the-hideout-using-the-certificate-on-various-npcs-fairy-nuff",
	}

	ft2RightShelf  = game.Location{X: 2389, Y: 4470, Z: 0}
	ft2NuffsRoom   = &plugins.Zone{MinX: 2384, MaxX: 2389, MinY: 4470, MaxY: 4474, Levels: []int{0}}
	ft2HideoutZone = &plugins.Zone{MinX: 2324, MaxX: 2367, MinY: 4420, MaxY: 4468, Levels: []int{0}}
	ft2StarZone    = &plugins.Zone{MinX: 2060, MaxX: 2098, MinY: 4806, MaxY: 4862, Levels: []int{0}}
	ft2GorakZone   = &plugins.Zone{MinX: 3009, MaxX: 3072, MinY: 5312, MaxY: 5380, Levels: []int{0}}
	ft2HideoutSeq  = []string{"AIR", "DLR", "DJQ", "AJS"}
	ft2HideoutRing = game.Location{X: 2328, Y: 4426, Z: 0}
	ft2QueenSpawn  = game.Location{X: 2354, Y: 4455, Z: 0}
	ft2ZanarisExit = game.Location{X: 3202, Y: 3167, Z: 0}
	ft2StarSpawns  = []game.Location{
		{X: 2070, Y: 4841, Z: 0},
		{X: 2077, Y: 4836, Z: 0},
	}
)

// FairyRingAccessEvent is the "fairy-rings:access"
// payload: the ring system asks whether the player may
// use the rings; Fairytale II answers from its permission
// stage (40). Map payloads {"player": p, "allowed": bool}
// are answered too.
type FairyRingAccessEvent struct {
	Player  *game.Player
	Allowed bool
}

type ft2RoomPan struct {
	player     *game.Player
	wasBlocked bool
}

type fairytaleII struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	shelfSearch map[*game.Player]string
	roomPans    map[*game.Player]*ft2RoomPan
	pickpocket  map[*game.Player]string
	starflowers map[*game.Player][]*game.NPC
	awakeQueen  map[*game.Player]*game.NPC
	hideoutSeq  map[*game.Player]int
}

func ft2Held(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

func (f *fairytaleII) studied(p *game.Player) bool {
	return p81Attr(p, ft2StudiedAttr) > 0
}

func (f *fairytaleII) questActive(p *game.Player) bool {
	return f.quest.GetStage(p) >= ft2StageWaiting && !f.quest.IsComplete(p)
}

func (f *fairytaleII) planes(p *game.Player) int { return p81Attr(p, ft2PlanesAttr) }

func (f *fairytaleII) planesVisited(p *game.Player) bool {
	return f.planes(p)&ft2PlaneCosmicBit != 0 && f.planes(p)&ft2PlaneGorakBit != 0
}

func (f *fairytaleII) setPlane(p *game.Player, bit int) {
	p.SetAttribute(ft2PlanesAttr, f.planes(p)|bit)
}

func ft2HasMagicEssence(p *game.Player) bool {
	for _, itemID := range ft2EssenceDoses {
		if ft2Held(p, itemID) {
			return true
		}
	}
	return false
}

func (f *fairytaleII) potionRecipeTaught(p *game.Player) bool {
	// Stage 70 was committed before the recipe dialogue in
	// older saves; preserve those players' progress while
	// new saves commit it after the final line.
	return f.quest.GetStage(p) >= ft2StageIngredients ||
		p81Attr(p, ft2RecipeAttr) > 0
}

func (f *fairytaleII) martinWaited(p *game.Player) bool {
	at := ejAttrInt64(p.GetAttribute(ft2MartinTalkAttr))
	return at > 0 && time.Now().UnixMilli()-at >= ft2MartinWaitMS
}

func (f *fairytaleII) advance(p *game.Player, value int) {
	if f.quest.GetStage(p) < value && !f.quest.IsComplete(p) {
		f.quest.SetStage(p, value)
		f.syncProgress(p)
	}
}

func (f *fairytaleII) ft1Complete(p *game.Player) bool {
	return k132aQuestComplete(f.rt, p, "fairytale_i_growing_pains")
}

// Re-sends every sibling varbit in varp 810 (the quest
// stage lives in 2326).
func (f *fairytaleII) syncProgress(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	stage := f.quest.GetStage(p)
	complete := stage >= ft2StageComplete
	certTaken := 0
	if stage >= ft2StageInvestigate {
		certTaken = 1
		if p81Attr(p, ft2CertTakenAttr) > 0 {
			certTaken = 2
		}
	}
	sender.SendVarbit(ft2VarbitCertTaken, certTaken)
	sender.SendVarbit(ft2VarbitRingUse, boolToInt(stage >= ft2StagePermission))
	ringPerm := 0
	if stage >= ft2StagePermission {
		ringPerm = 2
	} else if p81Attr(p, ft2DeniedAttr) > 0 {
		ringPerm = 1
	}
	sender.SendVarbit(ft2VarbitRingPerm, ringPerm)
	sender.SendVarbit(ft2VarbitCosmic, boolToInt(f.planes(p)&ft2PlaneCosmicBit != 0))
	sender.SendVarbit(ft2VarbitGorakPlane, boolToInt(f.planes(p)&ft2PlaneGorakBit != 0))
	sender.SendVarbit(ft2VarbitNuffVis, boolToInt(stage >= ft2StageInvestigate && !complete))
	sender.SendVarbit(ft2VarbitMartinChat, boolToInt(stage >= ft2StageWaiting))
	sender.SendVarbit(ft2VarbitMystery, boolToInt(p81Attr(p, ft2MysteryAttr) > 0))
	sender.SendVarbit(ft2VarbitReward, boolToInt(complete))
	sender.SendVarbit(ft2VarbitCertExam, boolToInt(f.studied(p)))
	sender.SendVarbit(ft2VarbitChefChat, boolToInt(p81Attr(p, ft2ChefAttr) > 0))
	sign := 0
	if p81Attr(p, ft2SignAttr) > 0 {
		sign = 4
	}
	sender.SendVarbit(ft2VarbitSignRead, sign)
	sender.SendVarbit(ft2VarbitTrashedPan, boolToInt(f.roomPanSeen(p)))
	sender.SendVarbit(ft2VarbitGorakKill, boolToInt(p81Attr(p, ft2GorakAttr) > 0))
	// FT1's Godfather spawn (5850) only offers Pick-pocket
	// when 1808 is 2.
	if stage >= ft2StagePickpocket {
		sender.SendVarbit(ft2VarbitGodfather, 2)
	}
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// ---- fairy rings ----

func ft2PayloadPlayerCode(payload any) (*game.Player, string) {
	if request, ok := payload.(map[string]any); ok {
		player, _ := request["player"].(*game.Player)
		code, _ := request["code"].(string)
		return player, code
	}
	if payload == nil {
		return nil, ""
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, ""
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil, ""
	}
	var player *game.Player
	var code string
	if field := value.FieldByName("Player"); field.IsValid() {
		player, _ = field.Interface().(*game.Player)
	}
	if field := value.FieldByName("Code"); field.IsValid() {
		code, _ = field.Interface().(string)
	}
	return player, code
}

func (f *fairytaleII) answerFairyRingAccess(payload any) {
	switch request := payload.(type) {
	case *FairyRingAccessEvent:
		if request != nil && request.Player != nil {
			request.Allowed = f.quest.GetStage(request.Player) >= ft2StagePermission
		}
	case map[string]any:
		if player, ok := request["player"].(*game.Player); ok && player != nil {
			request["allowed"] = f.quest.GetStage(player) >= ft2StagePermission
		}
	}
}

func (f *fairytaleII) resolveFairyRingDestination(payload any) {
	var player *game.Player
	var code string
	var setDestination func(game.Location)
	switch request := payload.(type) {
	case *FairyRingDestinationEvent:
		if request == nil {
			return
		}
		player, code = request.Player, request.Code
		setDestination = func(loc game.Location) {
			copy := loc
			request.Destination = &copy
		}
	case map[string]any:
		player, _ = request["player"].(*game.Player)
		code, _ = request["code"].(string)
		setDestination = func(loc game.Location) { request["destination"] = loc }
	default:
		return
	}
	if player == nil || f.quest.GetStage(player) < ft2StagePermission {
		return
	}
	// DJQ is the sequence's no-trip step, not a new
	// destination.
	if code == "DJQ" {
		setDestination(player.Location())
	}
	if code != "AJS" || f.hideoutSeq[player] != 3 {
		return
	}
	if f.quest.IsComplete(player) ||
		(ft2Held(player, ft2Certificate) && f.studied(player) && p81Attr(player, ft2SignAttr) > 0) {
		setDestination(ft2HideoutRing)
	} else if ft2Held(player, ft2Certificate) && f.studied(player) {
		// Wiki (Fairytale II, Regrouping): with the right
		// sequence but the Cosmic Altar sign skipped,
		// "Maybe you need to investigate further first.."
		// (the penguin island is for a missing or
		// unstudied certificate). No recording; the ring
		// keeping the player in place is assumed.
		setDestination(player.Location())
		player.SendMessage("Maybe you need to investigate further first..")
	}
}

func (f *fairytaleII) recordFairyRingTravel(payload any) {
	player, code := ft2PayloadPlayerCode(payload)
	if player == nil {
		return
	}
	step := f.hideoutSeq[player]
	next := 0
	switch {
	case step < len(ft2HideoutSeq) && code == ft2HideoutSeq[step]:
		next = step + 1
	case code == ft2HideoutSeq[0]:
		next = 1
	}
	if next >= len(ft2HideoutSeq) {
		next = 0
	}
	f.hideoutSeq[player] = next
}

// ---- transcript selection ----

func (f *fairytaleII) godfatherVariant(p *game.Player, stage int) string {
	switch {
	case stage >= ft2StageComplete:
		return "standard-dialogue-after-fairytale-ii"
	case stage >= ft2StagePermission:
		return ft2GodfatherPerm
	case stage >= ft2StageInvestigate:
		if p81Attr(p, ft2DeniedAttr) > 0 {
			return ft2GodfatherDenied
		}
		return ft2GodfatherStart
	}
	return ""
}

func (f *fairytaleII) nuffVariant(p *game.Player, stage int) string {
	switch {
	case stage >= ft2StageComplete:
		return "after-fairytale-part-2"
	case stage >= ft2StageHandedOver:
		if stage < ft2StageIngredients && f.planesVisited(p) {
			return ft2NuffRecapVar
		}
		return ft2NuffPotionVar
	case stage >= ft2StageSecateurs:
		if ft2Held(p, ft2QueensSecateurs) {
			return ft2NuffGiveSecVar
		}
		return ft2NuffLostSecVar
	case stage >= ft2StagePickpocket:
		return ft2NuffAgainVar
	case stage >= ft2StageInvestigate:
		return ft2NuffIntroVar
	}
	return ""
}

func ft2QueenVariant(stage int) string {
	switch {
	case stage >= ft2StageComplete:
		return "standard-dialogue-after-finishing-fairytale-ii-cure-a-queen"
	case stage >= ft2StagePotionUsed:
		return ft2WakeVar
	}
	return ""
}

func (f *fairytaleII) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := f.quest.GetStage(p)
	variant := ""
	switch {
	case ctx.NpcID == ft2MartinNPC:
		if !f.ft1Complete(p) {
			return nil
		}
		switch {
		case stage >= ft2StageComplete:
			variant = "standard-dialogue"
		case stage >= ft2StageInvestigate:
			variant = ft2MartinAgainVar
		case stage >= ft2StageReady:
			// 10 is the ready-to-accept copy: a refused
			// start stays here so the offer (and its
			// quest:start hook) can be shown again.
			variant = ft2MartinReadyVar
		case stage >= ft2StageWaiting:
			if f.martinWaited(p) {
				variant = ft2MartinReadyVar
			} else {
				variant = ft2MartinWaitVar
			}
		default:
			variant = ft2MartinFirstVar
		}
	case ft2GodfatherIDs[ctx.NpcID]:
		variant = f.godfatherVariant(p, stage)
	case ft2QueenIDs[ctx.NpcID]:
		variant = ft2QueenVariant(stage)
	case ctx.NpcID == ft2VeryWiseNPC:
		switch {
		case stage >= ft2StageComplete:
			variant = ft2VeryWiseCuredVar
		case stage >= ft2StagePermission:
			variant = ft2VeryWiseVar
		}
	case ctx.NpcID == ft2CoordinatorNPC:
		if stage >= ft2StagePermission && stage < ft2StageComplete {
			variant = ft2CoordinatorVar
		}
	case ft2FixitIDs[ctx.NpcID]:
		switch {
		case stage >= ft2StageComplete:
			variant = "standard-dialogue-after-fairytale-ii-cure-a-queen"
		case stage >= ft2StagePermission:
			variant = ft2FixitVar
		}
	case ctx.NpcID == ft2CosmicNPC:
		if stage >= ft2StageHandedOver && stage < ft2StageComplete {
			variant = ft2CosmicVar
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(ft2Page, variant)
}

// ---- prose conditions ----

func (f *fairytaleII) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !event.HasStepID {
		return nil
	}
	p := event.Player
	free := p81FreeSlots(p)
	switch event.StepID {
	// Showing the certificate is the item-on-NPC route,
	// never the talk menu.
	case ft2CertShowTalkCond:
		return p81Answer(false)
	case ft2ShelfWrongCond:
		return p81Answer(f.shelfSearch[p] == "wrong")
	case ft2ShelfRightCond:
		return p81Answer(f.shelfSearch[p] == "right" && free >= 1)
	case ft2ShelfFullCond:
		return p81Answer(f.shelfSearch[p] == "right" && free < 1)
	case ft2PickFullCond:
		return p81Answer(f.pickpocket[p] == "full")
	case ft2PickSuccessCond:
		return p81Answer(f.pickpocket[p] == "success")
	case ft2PickAlreadyCond:
		return p81Answer(f.pickpocket[p] == "already")
	case ft2PickFailCond:
		return p81Answer(f.pickpocket[p] == "fail")
	case ft2PotionNoneCond:
		return p81Answer(!ft2HasMagicEssence(p) && !ft2Held(p, ft2EssenceUnf))
	case ft2PotionUnfCond:
		return p81Answer(ft2Held(p, ft2EssenceUnf))
	case ft2PotionReadyCond:
		return p81Answer(ft2HasMagicEssence(p))
	case ft2RewardNoRoomCond:
		return p81Answer(free < 1)
	case ft2RewardRoomCond:
		return p81Answer(free >= 1)
	default:
		if ft2CertBeforeStudy[event.StepID] {
			return p81Answer(!f.studied(p))
		}
		if ft2CertAfterStudy[event.StepID] {
			return p81Answer(f.studied(p))
		}
		return nil
	}
}

// ---- dialogue events ----

func (f *fairytaleII) grantFairyRingPermission(p *game.Player) {
	p.SetAttribute(ft2DeniedAttr, 0)
	if f.quest.GetStage(p) < ft2StagePermission {
		f.advance(p, ft2StagePermission)
	}
	f.syncProgress(p)
}

func (f *fairytaleII) handleNuffRecipeLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !ft2NuffIDs[event.NPCID] {
		return
	}
	if event.Text != "Yes, I'm on my way." {
		return
	}
	onRecap := false
	for _, page := range event.Pages {
		if page.Page != ft2Page {
			continue
		}
		for _, variant := range page.Variants {
			if variant == ft2NuffRecapVar {
				onRecap = true
			}
		}
	}
	if !onRecap {
		return
	}
	p := event.Player
	previous := event.After
	event.After = func() {
		if previous != nil {
			previous()
		}
		p.SetAttribute(ft2RecipeAttr, 1)
		if f.quest.GetStage(p) < ft2StageIngredients && f.planesVisited(p) {
			f.advance(p, ft2StageIngredients)
		}
	}
}

func (f *fairytaleII) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == ft2MartinNPC && event.Option == ft2MartinOption {
		if !f.ft1Complete(p) {
			return
		}
		stage := f.quest.GetStage(p)
		if stage == 0 {
			p.SetAttribute(ft2MartinTalkAttr, time.Now().UnixMilli())
			f.advance(p, ft2StageWaiting)
		} else if stage == ft2StageWaiting && f.martinWaited(p) {
			f.advance(p, ft2StageReady)
		}
		return
	}
	if event.NPCID == ft2CosmicNPC && event.Option == "I'm looking for a Star Flower." {
		p.SetAttribute(ft2MysteryAttr, 1)
		f.syncProgress(p)
		return
	}
	if !ft2GodfatherIDs[event.NPCID] {
		return
	}
	stage := f.quest.GetStage(p)
	if stage < ft2StageInvestigate || stage >= ft2StagePermission {
		return
	}
	switch event.Option {
	case "Yes, okay.", "Oh, okay then.":
		f.grantFairyRingPermission(p)
	case "No, I'll rescue her myself.":
		p.SetAttribute(ft2DeniedAttr, 1)
		f.syncProgress(p)
	}
}

func (f *fairytaleII) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != ft2MartinNPC || event.Hook != ft2StartHook {
		return
	}
	if !f.ft1Complete(event.Player) {
		return
	}
	f.advance(event.Player, ft2StageInvestigate)
	f.syncProgress(event.Player)
}

func (f *fairytaleII) handleConditionEvent(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case ft2ShelfRightCond:
		context := f.shelfSearch[p]
		delete(f.shelfSearch, p)
		if context != "right" || ft2Held(p, ft2Certificate) {
			return
		}
		p81Give(p, ft2Certificate, 1)
		p.SetAttribute(ft2CertTakenAttr, 1)
		f.syncProgress(p)
	case ft2PickSuccessCond:
		context := f.pickpocket[p]
		delete(f.pickpocket, p)
		if context != "success" {
			return
		}
		if !ft2Held(p, ft2QueensSecateurs) {
			p81Give(p, ft2QueensSecateurs, 1)
		}
		f.advance(p, ft2StageSecateurs)
		f.syncProgress(p)
	case ft2PickFullCond:
		// The imported branch now carries the real "You
		// don't have space to carry the secateurs"
		// message; only clear the attempt context.
		delete(f.pickpocket, p)
	case ft2PickAlreadyCond, ft2PickFailCond:
		delete(f.pickpocket, p)
	case ft2ChefCondition:
		p.SetAttribute(ft2ChefAttr, 1)
		f.syncProgress(p)
	}
}

func (f *fairytaleII) handleActionEvent(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case ft2NuffIntroAction:
		if !ft2NuffIDs[event.NPCID] {
			return
		}
		// The import now carries the real "You see a fairy
		// approaching ..." message; leave it unhandled so
		// it displays, and advance to the pickpocket task
		// before her warning continues.
		if f.quest.GetStage(p) >= ft2StagePermission && f.quest.GetStage(p) < ft2StagePickpocket {
			f.advance(p, ft2StagePickpocket)
			f.syncProgress(p)
		}
	case ft2HandOverMsg:
		if !ft2NuffIDs[event.NPCID] {
			return
		}
		if ft2Held(p, ft2QueensSecateurs) {
			p81Delete(p, ft2QueensSecateurs, 1)
		}
		if f.quest.GetStage(p) < ft2StageHandedOver {
			f.advance(p, ft2StageHandedOver)
		}
	case ft2PickFailedMsg:
		if !ft2GodfatherIDs[event.NPCID] {
			return
		}
		p81Move(p, ft2ZanarisExit)
	case ft2RewardLampMsg:
		if !ft2QueenIDs[event.NPCID] {
			return
		}
		if p81Attr(p, ft2RewardGivenAttr) > 0 {
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need an empty inventory slot for the antique lamp.")
			event.Handled = true
			event.End = true
			return
		}
		before := 0
		if p.Inventory() != nil {
			before = p.Inventory().GetAmount(ft2AntiqueLamp)
		}
		p81Give(p, ft2AntiqueLamp, 1)
		if p.Inventory() != nil && p.Inventory().GetAmount(ft2AntiqueLamp) > before {
			p.SetAttribute(ft2RewardGivenAttr, 1)
		}
		f.syncProgress(p)
	case ft2CompleteAction:
		if !ft2QueenIDs[event.NPCID] {
			return
		}
		event.Handled = true
		event.End = true
		if f.quest.GetStage(p) >= ft2StagePotionUsed && !f.quest.IsComplete(p) {
			f.quest.Complete(p, CompleteOptions{})
			f.syncProgress(p)
		}
	}
}

// ---- certificate, sign and pickpocket ----

func (f *fairytaleII) handleTakeCertificate(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	stage := f.quest.GetStage(p)
	if stage < ft2StageInvestigate || f.quest.IsComplete(p) {
		return false
	}
	event.Handled = true
	if ft2Held(p, ft2Certificate) {
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space to take the certificate.")
		return true
	}
	p81Give(p, ft2Certificate, 1)
	p.SetAttribute(ft2CertTakenAttr, 1)
	f.syncProgress(p)
	return true
}

func (f *fairytaleII) handleShelfSearch(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if f.quest.GetStage(p) < ft2StageInvestigate {
		return false
	}
	event.Handled = true
	right := !f.quest.IsComplete(p) &&
		!ft2Held(p, ft2Certificate) &&
		event.Location.X == ft2RightShelf.X &&
		event.Location.Y == ft2RightShelf.Y
	if right {
		f.shelfSearch[p] = "right"
	} else {
		f.shelfSearch[p] = "wrong"
	}
	f.rt.startTranscript(p, 1841, ft2Page, ft2ShelfSearchVar, nil)
	return true
}

func (f *fairytaleII) openDocument(p *game.Player, interfaceID int, args ...int) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	if len(args) == 0 {
		args = []int{-1, -1}
	}
	scriptArgs := make([]game.ClientScriptArg, len(args))
	for i, arg := range args {
		scriptArgs[i] = game.ClientScriptInt(arg)
	}
	sender.SendClientScript(ft2DocumentScript, scriptArgs...)
	sender.SendInterface(interfaceID)
}

func (f *fairytaleII) handleReadSign(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if f.quest.GetStage(p) < ft2StageInvestigate {
		return false
	}
	event.Handled = true
	if !f.studied(p) {
		p.SendMessage("The strange markings on the sign mean nothing to you yet.")
		return true
	}
	p.SetAttribute(ft2SignAttr, 1)
	f.syncProgress(p)
	f.openDocument(p, ft2SignIface)
	return true
}

func (f *fairytaleII) handleReadCertificate(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	event.Handled = true
	f.openDocument(event.Player, ft2CertFrontIface)
	return true
}

func (f *fairytaleII) handleStudyCertificate(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	event.Handled = true
	p := event.Player
	p.SetAttribute(ft2StudiedAttr, 1)
	f.advance(p, ft2StageStudied)
	f.syncProgress(p)
	p.SendMessage("You turn the certificate over and look at the back...")
	// RSProx 424 supplies the back document's distinct
	// mainmodal arguments.
	f.openDocument(p, ft2CertBackIface, 4269835, 100)
	return true
}

func (f *fairytaleII) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.ItemID != ft2Certificate {
		return
	}
	variant, ok := ft2CertificateVariants[event.NpcID]
	if !ok {
		return
	}
	event.Handled = true
	f.rt.startTranscript(event.Player, event.NpcID, ft2Page, variant, event.Target)
}

func (f *fairytaleII) handlePickpocket(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ft2GodfatherIDs[event.NpcID] {
		return false
	}
	p := event.Player
	stage := f.quest.GetStage(p)
	if stage < ft2StagePickpocket || stage >= ft2StageHandedOver {
		return false
	}
	event.Handled = true
	switch {
	case ft2Held(p, ft2QueensSecateurs):
		f.pickpocket[p] = "already"
	case p.Skills().MaxLevel(game.SkillThieving) < 40:
		p.SendMessage("You need a Thieving level of 40 to pickpocket the Fairy Godfather.")
		return true
	case p81FreeSlots(p) < 1:
		f.pickpocket[p] = "full"
	default:
		level := p.Skills().MaxLevel(game.SkillThieving)
		chance := min(95, 45+(level-40)*2)
		if 1+p81RandInt(100) <= chance {
			f.pickpocket[p] = "success"
		} else {
			f.pickpocket[p] = "fail"
		}
	}
	f.rt.startTranscript(p, event.NpcID, ft2Page, ft2PickpocketVar, event.NPC)
	return true
}

// ---- brewing and curing ----

func ft2Pair(event *plugins.PluginItemOnItemEvent, a, b int) bool {
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	return ids[a] && ids[b]
}

func (f *fairytaleII) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if ft2Pair(event, ft2PestleMortar, ft2GorakClaws) {
		if !ft2Held(p, ft2GorakClaws) {
			return
		}
		event.Handled = true
		p81Delete(p, ft2GorakClaws, 1)
		p81Give(p, ft2GorakPowder, 1)
		p.SendMessage("You grind the gorak claws into a powder.")
		return
	}
	if ft2Pair(event, ft2StarFlower, ft2VialOfWater) {
		event.Handled = true
		if !f.potionRecipeTaught(p) {
			p.SendMessage("I should learn how Fairy Nuff wants the potion prepared first.")
			return
		}
		if p.Skills().CurrentLevel(game.SkillHerblore) < 57 {
			p.SendMessage("You need a Herblore level of 57 to mix this potion.")
			return
		}
		p81Delete(p, ft2StarFlower, 1)
		p81Delete(p, ft2VialOfWater, 1)
		p81Give(p, ft2EssenceUnf, 1)
		p.SendMessage("You mix the star flower into the vial of water.")
		if f.quest.GetStage(p) >= ft2StageHandedOver && f.quest.GetStage(p) < ft2StageUnfinished {
			f.advance(p, ft2StageUnfinished)
		}
		return
	}
	if ft2Pair(event, ft2GorakPowder, ft2EssenceUnf) {
		event.Handled = true
		if !f.potionRecipeTaught(p) {
			p.SendMessage("I should learn how Fairy Nuff wants the potion prepared first.")
			return
		}
		if p.Skills().CurrentLevel(game.SkillHerblore) < 57 {
			p.SendMessage("You need a Herblore level of 57 to mix this potion.")
			return
		}
		p81Delete(p, ft2GorakPowder, 1)
		p81Delete(p, ft2EssenceUnf, 1)
		// Wiki (Magic essence): the product is Magic
		// essence(3), for 130 Herblore XP.
		p81Give(p, ft2EssenceDoses[1], 1)
		p.Skills().AddExperiences(game.SkillHerblore, ft2EssenceXP)
		p.SendMessage("You add the gorak claw powder and finish the magic essence potion.")
		if f.quest.GetStage(p) >= ft2StageHandedOver && f.quest.GetStage(p) < ft2StageFinished {
			f.advance(p, ft2StageFinished)
		}
	}
}

func ft2ConsumeEssenceDose(p *game.Player, itemID int) {
	index := -1
	for i, dose := range ft2EssenceDoses {
		if dose == itemID {
			index = i
		}
	}
	if index < 0 {
		return
	}
	p81Delete(p, itemID, 1)
	if index < len(ft2EssenceDoses)-1 {
		p81Give(p, ft2EssenceDoses[index+1], 1)
	} else {
		p81Give(p, ft2Vial, 1)
	}
}

func (f *fairytaleII) handlePotionOnQueen(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ObjectID != ft2QueenBedObj {
		return
	}
	isDose := false
	for _, dose := range ft2EssenceDoses {
		if event.ItemID == dose {
			isDose = true
		}
	}
	if !isDose {
		return
	}
	event.Handled = true
	p := event.Player
	stage := f.quest.GetStage(p)
	if stage < ft2StageHandedOver {
		p.SendMessage("Fairy Nuff should see this potion before you use it.")
		return
	}
	if !f.potionRecipeTaught(p) {
		p.SendMessage("I should learn how Fairy Nuff wants the potion prepared first.")
		return
	}
	if stage >= ft2StagePotionUsed {
		p.SendMessage("The Fairy Queen has already been cured.")
		return
	}
	ft2ConsumeEssenceDose(p, event.ItemID)
	f.advance(p, ft2StagePotionUsed)
	f.syncProgress(p)
	f.ensureAwakeQueen(p)
	f.rt.startTranscript(p, 1842, ft2Page, ft2WakeVar, f.awakeQueen[p])
}

// ---- world interactions ----

// Fairy Nuff is shared with FT1, whose variant selector
// answers for her even after FT1 is complete
// ("after-fairytale-part-1") and would beat ours (FT1
// registers first). While FT2 is ours to serve, Talk-to
// is claimed here and her variant is replayed directly,
// which also keeps the shared page's post-FT2 tail
// reachable.
func (f *fairytaleII) handleNuffTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ft2NuffIDs[event.NpcID] {
		return false
	}
	p := event.Player
	stage := f.quest.GetStage(p)
	if stage < ft2StageInvestigate {
		return false
	}
	event.Handled = true
	if stage >= ft2StageComplete {
		f.rt.startTranscript(p, event.NpcID, "Fairy Nuff", "after-fairytale-part-2", event.NPC)
		return true
	}
	f.rt.startTranscript(p, event.NpcID, ft2Page, f.nuffVariant(p, stage), event.NPC)
	return true
}

func (f *fairytaleII) handleStarflowerPick(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != ft2StarflowerNPC {
		return false
	}
	event.Handled = true
	p := event.Player
	stage := f.quest.GetStage(p)
	complete := stage >= ft2StageComplete
	if !complete && (stage < ft2StageHandedOver || !ft2Held(p, ft2Certificate)) {
		p.SendMessage("You need Nuff's certificate and Fairy Nuff's instructions to find a star flower.")
		return true
	}
	if !complete && ft2Held(p, ft2StarFlower) {
		p.SendMessage("You already have a Star flower, you don't need another one.")
		return true
	}
	if p.Skills().CurrentLevel(game.SkillFarming) < 49 {
		p.SendMessage("You need a Farming level of 49 to pick the star flower.")
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space to pick the star flower.")
		return true
	}
	spawnIndex := -1
	if event.NPC != nil {
		loc := event.NPC.Location()
		for i, spot := range ft2StarSpawns {
			if loc.Equals(spot) {
				spawnIndex = i
			}
		}
	}
	spawned := f.starflowers[p]
	for i, npc := range spawned {
		if npc == event.NPC {
			f.starflowers[p] = append(spawned[:i], spawned[i+1:]...)
			break
		}
	}
	if event.NPC != nil {
		f.api.RemoveNpc(event.NPC)
	}
	if spawnIndex >= 0 {
		remaining := p81Attr(p, ft2AvailableAttr) &^ (1 << spawnIndex)
		p.SetAttribute(ft2AvailableAttr, remaining)
		if remaining == 0 {
			p.SetAttribute(ft2GrowthAtAttr, time.Now().UnixMilli()+ft2StarGrowthMS)
		}
	}
	p81Give(p, ft2StarFlower, 1)
	if !f.quest.IsComplete(p) {
		f.setPlane(p, ft2PlaneCosmicBit)
		f.syncProgress(p)
	}
	p.SendMessage("You pick the star flower.")
	return true
}

func (f *fairytaleII) handleGorakDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != ft2GorakNPC || event.Killer == nil {
		return
	}
	killer := event.Killer
	if f.quest.GetStage(killer) < ft2StageHandedOver {
		return
	}
	spot := event.Location
	if event.NPC != nil {
		spot = event.NPC.Location()
	}
	if manager := f.api.GetItemOnGroundManager(); manager != nil {
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, killer.Username, spot,
			ft2GorakClaws, 1, nil, false, -1, false, nil))
	}
	killer.SetAttribute(ft2GorakAttr, 1)
	if !f.quest.IsComplete(killer) {
		f.setPlane(killer, ft2PlaneGorakBit)
	}
	f.syncProgress(killer)
}

func (f *fairytaleII) ensureStarflowers(p *game.Player) {
	stage := f.quest.GetStage(p)
	complete := stage >= ft2StageComplete
	if !complete && (stage < ft2StageHandedOver || !ft2Held(p, ft2Certificate)) {
		return
	}
	available := p81Attr(p, ft2AvailableAttr)
	if available == 0 {
		growthAt := ejAttrInt64(p.GetAttribute(ft2GrowthAtAttr))
		if growthAt <= 0 {
			growthAt = time.Now().UnixMilli() + ft2StarGrowthMS
			p.SetAttribute(ft2GrowthAtAttr, growthAt)
		}
		if time.Now().UnixMilli() < growthAt {
			return
		}
		available = (1 << len(ft2StarSpawns)) - 1
		p.SetAttribute(ft2AvailableAttr, available)
		p.SetAttribute(ft2GrowthAtAttr, 0)
	}
	alive := []*game.NPC{}
	aliveSpots := map[int]bool{}
	for _, npc := range f.starflowers[p] {
		if npc == nil || !npc.IsRegistered() {
			continue
		}
		alive = append(alive, npc)
		loc := npc.Location()
		for i, spot := range ft2StarSpawns {
			if loc.Equals(spot) {
				aliveSpots[i] = true
			}
		}
	}
	f.starflowers[p] = alive
	for index, spot := range ft2StarSpawns {
		if available&(1<<index) == 0 || aliveSpots[index] {
			continue
		}
		if npc := p81SpawnOwner(f.api, ft2StarflowerNPC, spot, p); npc != nil {
			f.starflowers[p] = append(f.starflowers[p], npc)
		}
	}
}

func (f *fairytaleII) ensureAwakeQueen(p *game.Player) {
	if existing := f.awakeQueen[p]; existing != nil && existing.IsRegistered() {
		loc := p.Location()
		existing.SetPositionToFace(&loc)
		return
	}
	if npc := p81SpawnOwner(f.api, 1842, ft2QueenSpawn, p); npc != nil {
		f.awakeQueen[p] = npc
	}
}

func (f *fairytaleII) removePlayerSpawns(p *game.Player) {
	for _, npc := range f.starflowers[p] {
		f.api.RemoveNpc(npc)
	}
	delete(f.starflowers, p)
	if queen := f.awakeQueen[p]; queen != nil {
		f.api.RemoveNpc(queen)
	}
	delete(f.awakeQueen, p)
}

func ft2InsideZone(loc game.Location, zone *plugins.Zone) bool {
	if loc.X < zone.MinX || loc.X > zone.MaxX || loc.Y < zone.MinY || loc.Y > zone.MaxY {
		return false
	}
	for _, level := range zone.Levels {
		if loc.Z == level {
			return true
		}
	}
	return len(zone.Levels) == 0
}

// ---- Nuff's room camera pan ----

type ft2CameraSender interface {
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
}

func ft2Camera(p *game.Player) ft2CameraSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(ft2CameraSender)
	return sender
}

func (f *fairytaleII) roomPanSeen(p *game.Player) bool {
	return p.GetAttribute(ft2RoomPanAttr) == true ||
		f.quest.GetStage(p) > ft2StageInvestigate ||
		p81Attr(p, ft2CertTakenAttr) > 0
}

func (f *fairytaleII) endRoomPan(p *game.Player, completed, logout bool) {
	pan := f.roomPans[p]
	if pan == nil {
		return
	}
	delete(f.roomPans, p)
	f.rt.p81Cancel(pan)
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(pan.wasBlocked)
	}
	if logout {
		return
	}
	if sender := ft2Camera(p); sender != nil {
		sender.SendCameraReset()
	}
	if completed {
		p.SetAttribute(ft2RoomPanAttr, true)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(ft2VarbitTrashedPan, 1)
		}
	}
}

func (f *fairytaleII) startRoomPan(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if f.quest.GetStage(p) != ft2StageInvestigate || f.roomPanSeen(p) || f.roomPans[p] != nil {
		return
	}
	pan := &ft2RoomPan{player: p}
	if queue := p.MovementQueue(); queue != nil {
		pan.wasBlocked = queue.IsMovementBlocked()
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	f.roomPans[p] = pan
	sender := ft2Camera(p)
	// The live guide shows a low sweep from the wall lamp
	// and broken shelves to the spilled potion bench. The
	// coordinates reproduce that framing in cache 242.
	snap := protocol.CameraMotionRates(232, 232, false)
	panMotion := protocol.CameraMotionRates(5, 14, false)
	if sender != nil {
		sender.SendCameraMoveTo(2386, 4472, 166, snap)
		sender.SendCameraLookAt(2384, 4472, 120, snap)
	}
	f.rt.p81Later(pan, 2, func() {
		if f.roomPans[p] == pan && sender != nil {
			sender.SendCameraMoveTo(2386, 4471, 144, panMotion)
			sender.SendCameraLookAt(2386, 4474, 96, panMotion)
		}
	})
	f.rt.p81Later(pan, 5, func() {
		if f.roomPans[p] == pan && sender != nil {
			sender.SendCameraMoveTo(2386, 4472, 164, panMotion)
			sender.SendCameraLookAt(2389, 4471, 100, panMotion)
		}
	})
	f.rt.p81Later(pan, ft2RoomPanTicks, func() {
		if f.roomPans[p] == pan {
			f.endRoomPan(p, true, false)
		}
	})
}

func (f *fairytaleII) cancelRoomPan(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil {
		f.endRoomPan(event.Player, false, false)
	}
}

// ---- zones, login, time ----

func (f *fairytaleII) handleHideoutZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !f.questActive(p) {
		return
	}
	if f.quest.GetStage(p) == ft2StagePermission {
		f.advance(p, ft2StageHideout)
	}
	if f.quest.GetStage(p) >= ft2StagePotionUsed {
		f.ensureAwakeQueen(p)
	}
}

func (f *fairytaleII) handleStarPlaneZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !f.questActive(p) && !f.quest.IsComplete(p) {
		return
	}
	if !f.quest.IsComplete(p) && f.quest.GetStage(p) < ft2StageHandedOver {
		return
	}
	f.setPlane(p, ft2PlaneCosmicBit)
	f.syncProgress(p)
	f.ensureStarflowers(p)
}

func (f *fairytaleII) handleGorakPlaneZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !f.questActive(p) || f.quest.GetStage(p) < ft2StageHandedOver {
		return
	}
	f.setPlane(p, ft2PlaneGorakBit)
	f.syncProgress(p)
}

// The star-plane area process: respawn grown starflowers
// while the player stands on the plane.
func (f *fairytaleII) handlePlayerProcess(event *plugins.PlayerProcessEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if ft2InsideZone(p.Location(), ft2StarZone) {
		f.ensureStarflowers(p)
	}
}

func (f *fairytaleII) handleAdvanceTime(payload any) {
	var player *game.Player
	var ms int64
	var mark func()
	if request, ok := payload.(map[string]any); ok {
		player, _ = request["player"].(*game.Player)
		ms = ejAttrInt64(request["ms"])
	} else if payload != nil {
		value := reflect.ValueOf(payload)
		if value.Kind() == reflect.Pointer && !value.IsNil() {
			value = value.Elem()
		}
		if value.Kind() == reflect.Struct {
			if field := value.FieldByName("Player"); field.IsValid() {
				player, _ = field.Interface().(*game.Player)
			}
			if field := value.FieldByName("Ms"); field.IsValid() {
				ms = ejAttrInt64(field.Interface())
			}
			if field := value.FieldByName("HandledBy"); field.IsValid() && field.CanAddr() {
				if slice, ok := field.Addr().Interface().(*[]string); ok && slice != nil {
					mark = func() { *slice = append(*slice, "FairytaleIICureAQueen") }
				}
			}
		}
	}
	if player == nil || ms <= 0 {
		return
	}
	moved := false
	for _, attribute := range []string{ft2MartinTalkAttr, ft2GrowthAtAttr} {
		at := ejAttrInt64(player.GetAttribute(attribute))
		if at <= 0 {
			continue
		}
		player.SetAttribute(attribute, max(int64(1), at-ms))
		moved = true
	}
	if moved && mark != nil {
		mark()
	}
}

func (f *fairytaleII) migrateLegacyCompletion(p *game.Player) {
	// 80 used to be this plugin's completion value; the
	// cache requires 90.
	if f.quest.GetStage(p) == ft2LegacyComplete {
		f.quest.SetStage(p, ft2StageComplete)
	}
}

func (f *fairytaleII) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	f.migrateLegacyCompletion(p)
	f.rt.refreshQuestList(p, false)
	f.syncProgress(p)
	loc := p.Location()
	if (f.questActive(p) || f.quest.IsComplete(p)) && ft2InsideZone(loc, ft2StarZone) {
		f.ensureStarflowers(p)
	}
	if f.quest.GetStage(p) >= ft2StagePotionUsed && ft2InsideZone(loc, ft2HideoutZone) {
		f.ensureAwakeQueen(p)
	}
}

func (f *fairytaleII) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		f.migrateLegacyCompletion(p)
		f.syncProgress(p)
	}
}

func (f *fairytaleII) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	f.endRoomPan(p, false, true)
	delete(f.hideoutSeq, p)
	f.removePlayerSpawns(p)
}

func (f *fairytaleII) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	f.endRoomPan(event.Player, false, false)
	f.removePlayerSpawns(event.Player)
}

// ---- journal and rewards ----

func (f *fairytaleII) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ft2StageComplete:
		return []string{
			"<str>The Fairy Godfather had taken control of Zanaris and hidden the Fairy</str>",
			"<str>Queen in a resistance hideout while she slept.</str>",
			"<str>I recovered the Queen's secateurs from the Godfather and used a magic</str>",
			"<str>essence potion to wake her.</str>",
			"",
			"<str>I can now use the fairy rings and Fairy Fixit's shop.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ft2StagePotionUsed:
		return []string{
			"The <col=800000>Fairy Queen</col> is waking from her enchanted sleep.",
			"",
			"I should speak to her.",
		}
	case stage >= ft2StageHandedOver:
		lines := []string{
			"Fairy Nuff needs a potion of magic essence to wake the Fairy Queen:",
			"a <col=800000>star flower</col> mixed into a vial of water, then",
			"<col=800000>gorak claw powder</col> added as the catalyst.",
			"",
		}
		if ft2Held(p, ft2StarFlower) {
			lines = append(lines, "<str>A star flower</str>")
		} else {
			lines = append(lines, "A star flower")
		}
		if ft2Held(p, ft2EssenceUnf) {
			lines = append(lines, "<str>Magic essence (unf)</str>")
		} else {
			lines = append(lines, "Magic essence (unf)")
		}
		if ft2HasMagicEssence(p) {
			lines = append(lines, "<str>A magic essence potion</str>")
		} else {
			lines = append(lines, "A magic essence potion")
		}
		return lines
	case stage >= ft2StageSecateurs:
		return []string{
			"I recovered the <col=800000>Queen's secateurs</col> from the Fairy",
			"Godfather. I should take them to <col=800000>Fairy Nuff</col> in the",
			"fairy resistance hideout.",
		}
	case stage >= ft2StagePickpocket:
		return []string{
			"Fairy Nuff is hiding in the fairy resistance hideout with the Queen.",
			"I must pickpocket the <col=800000>Queen's secateurs</col> from the",
			"<col=800000>Fairy Godfather</col> in Zanaris. (Level 40 Thieving)",
		}
	case stage >= ft2StageHideout:
		return []string{
			"I found the fairy resistance hideout. I should speak to",
			"<col=800000>Fairy Nuff</col> and <col=800000>Fairy Very Wise</col>.",
		}
	case stage >= ft2StagePermission:
		return []string{
			"The Godfather let me use the fairy rings. Nuff's certificate says to",
			"use the co-ordinates <col=800000>AIR</col>, <col=800000>DLR</col>,",
			"<col=800000>DJQ</col> and <col=800000>AJS</col> to find the hideout.",
		}
	case stage >= ft2StageStudied:
		return []string{
			"I studied Nuff's certificate, which is covered in strange symbols.",
			"The Fairy chef said she had seen similar marks by the mysterious",
			"ruins. I should read the sign at the <col=800000>Cosmic Altar</col>.",
		}
	case stage >= ft2StageInvestigate:
		return []string{
			"Martin asked me to find out why the crops are still failing.",
			"Fairy Nuff's room in Zanaris has been ransacked. I should search",
			"the <col=800000>potion shelves</col> and take anything useful.",
		}
	case stage >= ft2StageWaiting:
		return []string{
			"Martin the Master Gardener has planted new seeds and wants me to",
			"come back once his crops have had time to grow.",
		}
	default:
		return []string{
			"I can start this quest by speaking to",
			"<col=800000>Martin the Master Gardener</col> in Draynor Village.",
			"",
			"I must have completed <col=800000>Fairytale I - Growing Pains</col>.",
		}
	}
}

func (f *fairytaleII) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillHerblore, 3500)
	p.Skills().AddExperiences(game.SkillThieving, 2500)
}

func registerFairytaleII(rt *runtime, api *plugins.Api) *fairytaleII {
	f := &fairytaleII{
		rt: rt, api: api,
		shelfSearch: map[*game.Player]string{},
		roomPans:    map[*game.Player]*ft2RoomPan{},
		pickpocket:  map[*game.Player]string{},
		starflowers: map[*game.Player][]*game.NPC{},
		awakeQueen:  map[*game.Player]*game.NPC{},
		hideoutSeq:  map[*game.Player]int{},
	}
	api.PersistAttribute(ft2CertTakenAttr)
	api.PersistAttribute(ft2RoomPanAttr, false)
	api.PersistAttribute(ft2StudiedAttr)
	api.PersistAttribute(ft2DeniedAttr)
	api.PersistAttribute(ft2PlanesAttr)
	api.PersistAttribute(ft2ChefAttr)
	api.PersistAttribute(ft2SignAttr)
	api.PersistAttribute(ft2MysteryAttr)
	api.PersistAttribute(ft2GorakAttr)
	api.PersistAttribute(ft2MartinTalkAttr)
	api.PersistAttribute(ft2RecipeAttr, 0)
	api.PersistAttribute(ft2GrowthAtAttr, 0)
	api.PersistAttribute(ft2AvailableAttr, 0)
	api.PersistAttribute(ft2RewardGivenAttr, 0)

	f.quest = rt.registerQuest(api, QuestDef{
		Key:       "fairytale_ii_cure_a_queen",
		Name:      ft2Page,
		VarpID:    ft2Varp,
		HasVarp:   true,
		VarbitID:  ft2VarbitQuest,
		HasVarbit: true,
		// Cache DB unstartedstate is inclusive: 0..10
		// precedes acceptance; the start hook sets 20.
		StartedValue:    intPtr(ft2StageInvestigate),
		CompletionValue: intPtr(ft2StageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillHerblore, Amount: 3500, Label: "Herblore"},
			{SkillID: game.SkillThieving, Amount: 2500, Label: "Thieving"},
		},
		RewardItemLabel: "Antique lamp",
		ScrollItemID:    intPtr(ft2AntiqueLamp),
		OtherRewards: []string{
			"Access to the fairy ring network",
			"Access to Fairy Fixit's Fairy Enchantment shop",
		},
		BuildJournal: f.buildJournal,
		OnReward:     f.grantReward,
	})

	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", f.handleChoice)
	api.OnCustomEvent("npc-dialogue:hook", f.handleStartHook)
	api.OnCustomEvent("npc-dialogue:condition", f.handleConditionEvent)
	api.OnCustomEvent("npc-dialogue:action", f.handleActionEvent)
	api.OnCustomEvent("npc-dialogue:line", f.handleNuffRecipeLine)
	api.OnCustomEvent("fairy-rings:access", f.answerFairyRingAccess)
	api.OnCustomEvent("fairy-rings:destination", f.resolveFairyRingDestination)
	api.OnCustomEvent("fairy-rings:travelled", f.recordFairyRingTravel)
	api.OnCustomEvent("fairy-rings:invalid", f.recordFairyRingTravel)
	api.OnObjectInteractionNamed("Healing certificate", map[string]plugins.ObjectInteractionHandler{
		"Take": f.handleTakeCertificate,
	})
	api.OnObjectInteractionNamed("Potion shelves", map[string]plugins.ObjectInteractionHandler{
		"Search": f.handleShelfSearch,
	})
	api.OnObjectInteractionNamed("Potion shelf", map[string]plugins.ObjectInteractionHandler{
		"Search": f.handleShelfSearch,
	})
	api.OnObjectInteractionNamed("Rune temple sign", map[string]plugins.ObjectInteractionHandler{
		"Read": f.handleReadSign,
	})
	api.OnItemOnNpc(f.handleItemOnNpc, nil)
	api.OnItemOnItem(f.handleItemOnItem, nil)
	noted := false
	api.OnItemOnObject(f.handlePotionOnQueen, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Nuff's certificate", map[string]plugins.ItemActionHandler{
		"Read":  f.handleReadCertificate,
		"Study": f.handleStudyCertificate,
	}, nil)
	api.OnNpcInteraction("Fairy Godfather", map[string]plugins.NpcInteractionHandler{
		"Pick-pocket": f.handlePickpocket,
	})
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.handleNuffTalk,
		"Pick":    f.handleStarflowerPick,
	})
	api.OnNpcDeath(f.handleGorakDeath)
	api.OnPlayerProcess(f.handlePlayerProcess)
	api.OnZoneEnter(ft2NuffsRoom, f.startRoomPan)
	api.OnZoneExit(ft2NuffsRoom, f.cancelRoomPan)
	api.OnZoneEnter(ft2HideoutZone, f.handleHideoutZoneEnter)
	api.OnZoneEnter(ft2StarZone, f.handleStarPlaneZoneEnter)
	api.OnZoneEnter(ft2GorakZone, f.handleGorakPlaneZoneEnter)
	api.OnPlayerLogin(f.handleLogin)
	api.OnPlayerLogout(f.handleLogout)
	api.OnPlayerDeath(f.handlePlayerDeath)
	api.OnCustomEvent("player:bootstrap-complete", f.handleBootstrap)
	api.OnCustomEvent("agent:advance-time", f.handleAdvanceTime)
	return f
}
