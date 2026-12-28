package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Twilight's Promise (members), ported from
// TwilightPromise.Quest.js (1,710 lines). The words come
// from the "Twilight's Promise" transcript page; this
// supplies the variant selector for the Tullus twins,
// Metzli, Prince Itzla, Servius, the six knights and
// Regulus Cento, the start hook (Children of the Sun
// complete), the crypt gate, the four knight errands
// (bazaar pickpocket, Cothon crate, Azali's fountain
// escort, Mezan's spar), the Kualti Headquarters chest
// and letter, the judgement, feeding Renu, the Teomat
// conversation, the cultist attack and the completion
// reward.
//
// Stages live in varbit 9649 "vmq2" (varp 4076, bits
// 0-6): 2 started, 4 temple, 6 met Metzli, 8 crypt gate
// opens, 10 met the Prince, 12 back to the twins, 14
// crest, 16/18/20/22 knight groups agreed, 24 search
// the Headquarters, 26 letter found, 28 read, 30
// judgement, 32 judgement done, 34 Regulus, 36 feed
// given, 38 Renu fed, 40 Teomat, 42 Metzli, 44 battle,
// 46 aftermath, 48 guard left, 50 complete. Side
// varbits: 9829-9832 knight groups (1 asked, 2 task
// done, 3 returning), 9833 crest given, 9834 Azali
// (1 pub, 2 following, 3 sober), 11123 vmq3_itzla_vis
// until The Heart of Darkness starts. Group progress
// persists packed two bits per group in
// "quest.twilights_promise.recruits"; the old-save
// stage migration (flags/stage-version attributes) is
// kept.
//
// Gaps/approximations (named seams):
// - No QuestScenes instance engine in Go: the fountain
//   dunk, Mezan's arena, the judgement, the cultist
//   battle and the aftermath play in the shared world
//   at the captured tiles with owner-only actors, the
//   captured camera moves and timed cues, instead of
//   13x13-chunk instances. Scene music, fade/controls
//   locking and the logout-at-scene-exit recovery are
//   not sent; logout/death simply clears the actors
//   (re-talking to the Prince/Metzli resumes the battle
//   or aftermath, as upstream).
// - The quetzal custom events ("quetzal:first-trip-
//   welcomed", "quetzal:introduce", "quetzal:unlock",
//   "quetzal:open") and "heart-of-darkness:
//   requirements" are emitted as map payloads; no Go
//   answerer exists yet, so the Heart of Darkness
//   ending condition fails closed to the unmet ending.
// - Mezan's protection prayer is tracked in quest state
//   and nullifies matching hits through
//   OnCombatHitDamage (no NPC prayer activation seam);
//   the overhead prayer icon is not shown.
// - The crypt gate swaps the captured gateway/open
//   locs through the object manager and walks the
//   player across (doors.CrossingFor); there is no
//   ObstacleRunner busy check.
// - A pet check reads the "pets:current" attribute for
//   a registered NPC; without the pets system it is
//   always false, so Azali can always follow.

const (
	twpPage      = "Twilight's Promise"
	twpStartHook = "quest:twilight-s-promise:start"

	twpChildrenKey = "children_of_the_sun"
	twpGardenKey   = "the_garden_of_death"
	twpHeartKey    = "the_heart_of_darkness"

	twpVarp            = 4076
	twpVarbitStage     = 9649
	twpVarbitBazaar    = 9829
	twpVarbitCothon    = 9830
	twpVarbitPub       = 9831
	twpVarbitColosseum = 9832
	twpVarbitCrest     = 9833
	twpVarbitAzali     = 9834
	twpVarbitItzlaVis  = 11123

	twpStageStarted     = 2
	twpStageTemple      = 4
	twpStageMetzli      = 6
	twpStageCrypt       = 8
	twpStageMetPrince   = 10
	twpStageTwins       = 12
	twpStageRecruit     = 14
	twpStageJudgement   = 22
	twpStageHQ          = 24
	twpStageLetter      = 26
	twpStageLetterRead  = 28
	twpStageVerdict     = 30
	twpStageVerdictDone = 32
	twpStageRegulus     = 34
	twpStageFeed        = 36
	twpStageFed         = 38
	twpStageTeomat      = 40
	twpStageLibrary     = 42
	twpStageBattle      = 44
	twpStageAftermath   = 46
	twpStageGuardLeft   = 48
	twpStageComplete    = 50

	twpFuriaNPC      = 12890
	twpEnniusNPC     = 12892
	twpMetzliNPC     = 12894
	twpItzlaNPC      = 12896
	twpServiusNPC    = 12899
	twpArrunNPC      = 12902
	twpClaudiaNPC    = 12904
	twpNelNPC        = 12906
	twpVelamNPC      = 12908
	twpAzaliSoberNPC = 12910
	twpAzaliDrunkNPC = 12912
	twpMezanNPC      = 12914
	twpCitizenNPC    = 12929
	twpRegulusNPC    = 12885
	twpRenuNPC       = 13349

	twpAzaliFollowerRoot = 13393
	twpAzaliPubRoot      = 13392

	twpFuriaActor     = 12891
	twpEnniusActor    = 12893
	twpItzlaActor     = 12897
	twpItzlaFighter   = 12898
	twpServiusBattle  = 12900
	twpServiusInjured = 12901
	twpMetzliBattle   = 12895
	twpAzaliActor     = 12913
	twpFountainActor  = 12930
	twpMezanFighter   = 12916
	twpMezanDone      = 12917
	twpGuardActor     = 12928
	twpVelamActor     = 12909

	twpCrestItem  = 28973
	twpLetterItem = 28974
	twpFeedItem   = 28975
	twpAmuletItem = 28976

	twpGateObject      = 50861
	twpGateOpenObject  = 50862
	twpGatewayObject   = 38848
	twpCrateObject     = 50870
	twpCratesObject    = 50871
	twpLetterChest     = 50866
	twpOpenChestObject = 50869

	twpRecruitsAttr     = "quest.twilights_promise.recruits"
	twpFlagsAttr        = "quest.twilights_promise.flags"
	twpStageVersionAttr = "twilights-promise:stage-version"
	twpStageVersion     = 1
	twpOldFlagRead      = 1 << 0

	twpBazaar    = 0
	twpCothon    = 1
	twpPub       = 2
	twpColosseum = 3
)

var (
	twpKnightActors   = []int{12903, 12905, 12907, 12909, 12911, 12915}
	twpWeaponBoxItems = []int{1279, 1311}
	twpChestObjects   = map[int]bool{50863: true, 50864: true, 50865: true, 50866: true, 50867: true, 50868: true}
	twpKnightNPCs     = map[int]bool{
		twpArrunNPC: true, twpClaudiaNPC: true, twpNelNPC: true, twpVelamNPC: true,
		twpAzaliSoberNPC: true, twpAzaliDrunkNPC: true, twpMezanNPC: true,
	}
	twpRecruitVarbits = []int{twpVarbitBazaar, twpVarbitCothon, twpVarbitPub, twpVarbitColosseum}
	twpGateTile       = game.Location{X: 1698, Y: 9496, Z: 0}
	twpWeaponCrate    = game.Location{X: 1778, Y: 3149, Z: 0}
	twpAzaliPubTile   = game.Location{X: 1721, Y: 3075, Z: 0}
	twpFountainTile   = game.Location{X: 1757, Y: 3068, Z: 0}
	twpLobbyTile      = game.Location{X: 1803, Y: 9521, Z: 0}
)

// Transcript variants (the V table).
const (
	twpVTwinsStart        = "with-friends-like-these-talking-to-either-ennius-or-furia-tullus"
	twpVTwinsStarted      = "with-friends-like-these-talking-to-either-ennius-or-furia-tullus-talking-to-either-again-after-starting-the-quest"
	twpVTwinsWait         = "with-friends-like-these-talking-to-either-ennius-or-furia-tullus-talking-to-either-again"
	twpVGateLocked        = "with-friends-like-these-attempting-to-open-the-gate-in-the-temple-basement-before-talking-to-metzli"
	twpVMetzliIntro       = "with-friends-like-these-talking-to-metzli-teokan-of-ranul"
	twpVMetzliReturn      = "with-friends-like-these-talking-to-metzli-teokan-of-ranul-talking-to-metzli-before-asking-about-prince-itzla"
	twpVMetzliAgain       = "with-friends-like-these-talking-to-metzli-teokan-of-ranul-talking-to-metzli-again"
	twpVPrince            = "with-friends-like-these-talking-to-prince-itzla-or-servius"
	twpVPrinceBack        = "with-friends-like-these-talking-to-prince-itzla-or-servius-talking-to-either-after-hearing-about-the-assassination-attempt"
	twpVPrinceTwins       = "with-friends-like-these-talking-to-prince-itzla-or-servius-talking-to-either-again"
	twpVTwinsCrest        = "oh-brother-talking-to-the-tullus-twins"
	twpVTwinsRecruiting   = "oh-brother-talking-to-the-tullus-twins-talking-to-either-again"
	twpVBazaar            = "oh-brother-arrun-and-claudia"
	twpVBazaarPick        = "oh-brother-arrun-and-claudia-pickpocketing-the-citizen"
	twpVBazaarAgain       = "oh-brother-arrun-and-claudia-talking-to-arrun-or-claudia-after-speaking-to-them-once"
	twpVBazaarDone        = "oh-brother-arrun-and-claudia-talking-to-either-again-after-giving-the-amulet"
	twpVCothon            = "oh-brother-nel"
	twpVCothonBefore      = "oh-brother-nel-searching-the-correct-crate-before-talking-to-nel"
	twpVCothonWrong       = "oh-brother-nel-searching-an-incorrect-crate"
	twpVCothonWrongPl     = "oh-brother-nel-searching-incorrect-crates"
	twpVCothonFound       = "oh-brother-nel-searching-the-correct-crate"
	twpVCothonAgain       = "oh-brother-nel-talking-to-nel-after-speaking-to-her-once"
	twpVCothonDone        = "oh-brother-nel-talking-to-her-again-after-finding-the-crate"
	twpVCothonAny         = "oh-brother-nel-searching-any-crate-after-nel-s-work-is-done"
	twpVCothonAnyPl       = "oh-brother-nel-searching-any-crates-after-nel-s-work-is-done"
	twpVMezan             = "oh-brother-mezan"
	twpVMezanAgain        = "oh-brother-mezan-talking-to-mezan-again"
	twpVMezanFight        = "oh-brother-mezan-while-fighting-mezan"
	twpVMezanDefeated     = "oh-brother-mezan-after-defeating-mezan"
	twpVMezanDone         = "oh-brother-mezan-talking-to-mezan-after-he-agrees-to-return-to-the-palace"
	twpVPub               = "oh-brother-velam-and-azali"
	twpVPubFollowing      = "oh-brother-velam-and-azali-talking-to-velam-while-azali-is-following"
	twpVAazaliRests       = "oh-brother-velam-and-azali-azali-occasionally"
	twpVAazaliFollowing   = "oh-brother-velam-and-azali-talking-to-azali-while-she-s-following-you"
	twpVAazaliFountain    = "oh-brother-velam-and-azali-after-leading-azali-to-the-fountain"
	twpVAazaliSober       = "oh-brother-velam-and-azali-talking-to-azali-after-sobering-up"
	twpVVelamSober        = "oh-brother-velam-and-azali-talking-to-velam-after-azali-sobered-up"
	twpVTwinsJudgement    = "oh-brother-judgement"
	twpVTwinsHQ           = "oh-brother-judgement-talking-to-the-twins-again"
	twpVChestWrong        = "oh-brother-judgement-searching-a-wrong-chest-or-the-correct-chest-before-and-after-the-quest"
	twpVChest             = "oh-brother-judgement-searching-the-correct-chest"
	twpVTwinsLetter       = "oh-brother-judgement-talking-to-the-tullus-twins"
	twpVTwinsVerdict      = "oh-brother-judgement-talking-to-the-tullus-twins-after-starting-the-cutscene"
	twpVTwinsVerdictDone  = "oh-brother-judgement-talking-to-the-tullus-twins-after-finishing-the-cutscene"
	twpVTwinsRegulus      = "oh-brother-judgement-talking-to-either-again"
	twpVRegulus           = "the-twilight-emissaries-talking-to-regulus"
	twpVRegulusAgain      = "the-twilight-emissaries-talking-to-regulus-talking-to-regulus-again"
	twpVRegulusFed        = "the-twilight-emissaries-talking-to-regulus-talking-to-regulus-after-feeding-renu"
	twpVMetzliTeomatWait  = "the-twilight-emissaries-talking-to-metzli-before-speaking-to-the-prince"
	twpVPrinceEarly       = "the-twilight-emissaries-talking-to-prince-itzla-without-speaking-to-regulus"
	twpVPrinceTeomat      = "the-twilight-emissaries-talking-to-prince-itzla"
	twpVPrinceTeomatAgain = "the-twilight-emissaries-talking-to-prince-itzla-talking-to-prince-itzla-or-servius-again"
	twpVMetzliTeomat      = "the-twilight-emissaries-talking-to-metzli"
	twpVAfterCultists     = "the-twilight-emissaries-after-defeating-the-cultists"
	twpVAfterGuard        = "the-twilight-emissaries-talking-to-prince-itzla-arkan-after-the-guard-leaves"
	twpVPostQuest         = "post-quest-dialogue-talking-to-prince-itzla-arkan"
)

// Lines that move the quest on as they appear.
const (
	twpLineTemple        = "On the other side of the bazaar, south of here."
	twpLineMetzliMet     = "Yes. As Teokan of Ranul, I lead the Sect of Ranul. My counterpart, Servius, leads the Church of Ralos."
	twpLineCrypt         = "Yes you are. He is speaking with Servius, down in the crypt. Not a place you'd normally find the Teokan of Ralos, but the Prince desired the privacy only Ranul can offer."
	twpLineMetPrince     = "You're quite right, of course. But anyway, shall we get down to business?"
	twpLineTwins         = "Then it sounds like we're all set. Timoiva, and may the sun light your way!"
	twpLineBazaarAsked   = "Well, this doesn't sound totally orthodox, but fair enough. I'll be back soon."
	twpLineCothonAsked   = "Good to know. I'll get to it and let you know what I find."
	twpLinePubAsked      = "Well, there's nothing like a little dunk to sober you up a bit. Azali, come with me."
	twpLineAzaliComes    = "Ohh... We're going somewhere new? How exciting!"
	twpLinePubDone       = "This day is the worst. Fine, I'll head over there soon."
	twpLineMezanAsked    = "Oh, and bring two attack styles in with you. I want some variety, and it will help me test my faith in Ralos."
	twpLineMezanReady    = "Kuani!"
	twpLineHQ            = "We'll keep the knights busy until you're done."
	twpLineVerdict       = "Then it sounds like Velam has some explaining to do. This should be fun."
	twpLineRegulus       = "You should not waste time. The Prince will be eager to hear what you've discovered."
	twpLineTeomat        = "Now, [player name], did your investigation uncover anything else?"
	twpLineLibrary       = "Right, I'll go and see if she can help me."
	twpLineBattle        = "I guess I'd better..."
	twpLineCallOut       = "[player name]! I need you outside, now! We have a little bit of an issue!"
	twpLineComplete      = "However, let's not worry about that just now. Instead, I wanted to thank you for all that you've done. You may be an outsider, but you've already proven yourself to be a true friend to Varlamore. Thank you, iknami."
	twpLineCompleteUnmet = "Thank you, iknami. Timoiva for now, and may the sun light your way."
)

// Transcript steps the plugin plays itself.
var (
	twpStepCrest     = map[string]bool{"Ev2lHZ": true, "wqRY6L": true, "xxd9qj": true}
	twpStepShowCrest = map[string]bool{"o6WA7o": true, "MvE-PO": true, "IsCa0z": true, "ZdVwjS": true}
	twpStepFeed      = map[string]bool{"V6x6Qr": true, "2fRkv2": true}
	twpStepVerdict   = map[string]bool{"yqVhSV": true, "OYWyE3": true}
	twpStepComplete  = map[string]bool{"eBNzWh": true, "cTofpK": true}
)

const (
	twpStepAmuletFound  = "D0l_R6"
	twpStepAmuletGiven  = "VgHiDe"
	twpStepWeapons      = "ibPuw6"
	twpStepAzaliStops   = "sqN3PN"
	twpStepAzaliFollows = "M9yTX1"
	twpStepDunk         = "ktO5Kb"
	twpStepLetter       = "nUVL01"
	twpStepVelamSteps   = "y1B9YC"
	twpStepVelamKilled  = "90Dila"
	twpStepKnightsLeave = "T86ZS5"
	twpStepRenuPerksUp  = "00eVwW"
	twpStepRenuFed      = "OlyLnC"
	twpStepOpenMap      = "0GSFPb"
	twpStepAftermath    = "Nmr-Yg"
	twpStepGuardLeaves  = "rp2e-K"
	twpStepFeedTail     = "BN2pDG"
	twpFedBoxStep       = "renu-fed-box"
)

var twpMessageBoxes = map[string][]int{
	"Ev2lHZ": {twpCrestItem}, "wqRY6L": {twpCrestItem}, "xxd9qj": {twpCrestItem},
	"o6WA7o": {twpCrestItem}, "MvE-PO": {twpCrestItem}, "IsCa0z": {twpCrestItem}, "ZdVwjS": {twpCrestItem},
	"D0l_R6": {twpAmuletItem}, "VgHiDe": {twpAmuletItem},
	"ibPuw6": twpWeaponBoxItems,
	"nUVL01": {twpLetterItem},
	"00eVwW": nil,
	"V6x6Qr": {twpFeedItem}, "2fRkv2": {twpFeedItem},
}

var twpLetterLines = map[int]string{
	6:  "Velam,",
	8:  "Long have you waited. So patiently. So dutifully. Now,",
	9:  "at long last, you have been graced with the most glorious",
	10: "of duties, for the day of our destiny is fast approaching.",
	11: "The Teokan will soon travel to the east and you will be",
	12: "selected to accompany him. You must ensure he never",
	13: "returns. Only with his demise can Twilight's Promise",
	14: "begin. Only with his demise will we see the Final Dawn.",
}

type twpSender interface {
	SendVarbit(id, value int)
	SendInterface(id int)
	SendString(text string, uid int)
	SendChatboxInterface(id int, unclamp bool)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendObject(id, x, y, z, typ, face int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
}

func twpSenderOf(p *game.Player) twpSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(twpSender)
	return sender
}

type twpFollower struct {
	npc     *game.NPC
	restIn  int
	resting bool
	leaving bool
}

type twpScene struct {
	name        string
	actors      []*game.NPC
	objects     []*game.GameObject
	knights     []*game.NPC
	velam       *game.NPC
	furia       *game.NPC
	ennius      *game.NPC
	mezan       *game.NPC
	guards      []*game.NPC
	itzla       *game.NPC
	allies      []*game.NPC
	cultists    []*game.NPC
	partners    map[*game.NPC]*game.NPC
	guard       *game.NPC
	kills       int
	defeated    bool
	handingOver bool
}

type twpStreak struct {
	style string
	count int
}

type twilightsPromise struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	followers  map[*game.Player]*twpFollower
	scenes     map[*game.Player]*twpScene
	tokens     map[*game.Player]*struct{}
	mezanReady map[*game.Player]bool
	streaks    map[*game.Player]*twpStreak
	protecting map[*game.Player]string
}

// --- state ---

func (q *twilightsPromise) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *twilightsPromise) token(p *game.Player) *struct{} {
	if q.tokens[p] == nil {
		q.tokens[p] = &struct{}{}
	}
	return q.tokens[p]
}

func (q *twilightsPromise) later(p *game.Player, ticks int, fn func()) {
	q.rt.p81Later(q.token(p), ticks, fn)
}

func (q *twilightsPromise) advance(p *game.Player, value int) {
	if q.stage(p) < value {
		q.quest.SetStage(p, value)
	}
	q.syncSideVarbits(p, nil)
}

func (q *twilightsPromise) recruit(p *game.Player, group int) int {
	return (p81Attr(p, twpRecruitsAttr) >> (2 * group)) & 3
}

func (q *twilightsPromise) setRecruit(p *game.Player, group, value int) {
	packed := p81Attr(p, twpRecruitsAttr)
	p.SetAttribute(twpRecruitsAttr, (packed&^(3<<(2*group)))|((value&3)<<(2*group)))
	if value >= 3 && q.stage(p) >= twpStageRecruit && q.stage(p) < twpStageJudgement {
		agreed := 0
		for g := 0; g < 4; g++ {
			if q.recruit(p, g) >= 3 {
				agreed++
			}
		}
		q.quest.SetStage(p, twpStageRecruit+agreed*2)
	}
	q.syncSideVarbits(p, nil)
}

func (q *twilightsPromise) following(p *game.Player) bool {
	entry := q.followers[p]
	return entry != nil && entry.npc != nil && entry.npc.IsRegistered()
}

func (q *twilightsPromise) azaliState(p *game.Player) int {
	current := q.stage(p)
	if current < twpStageRecruit || current >= twpStageHQ {
		return 0
	}
	if q.recruit(p, twpPub) >= 2 {
		return 3
	}
	if q.following(p) {
		return 2
	}
	return 1
}

func (q *twilightsPromise) questStarted(p *game.Player, key string) bool {
	if quest := q.rt.questByKey(key); quest != nil {
		return quest.IsStarted(p)
	}
	return attrInt(p.GetAttribute(stageAttribute(key))) > 0
}

func (q *twilightsPromise) meetsHeartRequirements(p *game.Player) bool {
	request := map[string]any{"player": p, "met": nil}
	q.api.EmitCustomEvent("heart-of-darkness:requirements", request)
	met, _ := request["met"].(bool)
	return met
}

func (q *twilightsPromise) syncSideVarbits(p *game.Player, itzla *int) {
	sender := twpSenderOf(p)
	if sender == nil {
		return
	}
	for group, varbit := range twpRecruitVarbits {
		sender.SendVarbit(varbit, q.recruit(p, group))
	}
	crest := 0
	if q.stage(p) >= twpStageRecruit {
		crest = 1
	}
	sender.SendVarbit(twpVarbitCrest, crest)
	sender.SendVarbit(twpVarbitAzali, q.azaliState(p))
	if !q.questStarted(p, twpHeartKey) {
		value := 0
		if itzla != nil {
			value = *itzla
		} else if q.stage(p) >= twpStageHQ {
			value = 1
		}
		sender.SendVarbit(twpVarbitItzlaVis, value)
	}
}

func (q *twilightsPromise) play(p *game.Player, npcID int, variant string, npc *game.NPC) {
	q.rt.startTranscript(p, npcID, twpPage, variant, npc)
}

func (q *twilightsPromise) playSelect(p *game.Player, npcID int, variant string, npc *game.NPC,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) {
	q.rt.startTranscriptSelect(p, npcID, twpPage, variant, npc, selectFn)
}

// twpLocate finds the step list holding a step id anywhere
// in a variant, and its index there.
func twpLocate(steps []definition.DialogueStep, id string) ([]definition.DialogueStep, int, bool) {
	for index, step := range steps {
		if step.ID == id {
			return steps, index, true
		}
		if list, at, ok := twpLocate(step.Steps, id); ok {
			return list, at, true
		}
		for _, option := range step.Options {
			if list, at, ok := twpLocate(option.Steps, id); ok {
				return list, at, true
			}
		}
	}
	return nil, 0, false
}

func twpAfter(id string) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		if list, index, ok := twpLocate(steps, id); ok {
			return list[index+1:]
		}
		return nil
	}
}

func twpAfterLine(text string) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		for index, step := range steps {
			stepText := step.Text
			if step.HasPlayer {
				stepText = step.PlayerText
			} else if step.HasNPC {
				stepText = step.NPCText
			}
			if stepText == text {
				return steps[index+1:]
			}
		}
		return steps
	}
}

func (q *twilightsPromise) variantSteps(variant string) []definition.DialogueStep {
	record := q.rt.transcriptRecord(twpPage)
	if record == nil {
		return nil
	}
	return record.Variants[variant]
}

func (q *twilightsPromise) heldItemBox(p *game.Player, itemID int, text string) {
	sender := twpSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendChatboxInterface(193, false)
	sender.SendClientScript(2868, game.ClientScriptString(""))
	sender.SendItemOnInterfaces((193<<16)|1, itemID, 400)
	sender.SendString(text, (193<<16)|2)
}

func twpHasPet(p *game.Player) bool {
	npc, _ := p.GetAttribute("pets:current").(*game.NPC)
	return npc != nil && npc.IsRegistered()
}

func twpInventoryFull(p *game.Player) bool { return p81FreeSlots(p) <= 0 }

// --- variants ---

func (q *twilightsPromise) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	variant := ""
	switch npcID {
	case twpFuriaNPC, twpEnniusNPC:
		variant = q.selectTwinsVariant(p)
	case twpMetzliNPC:
		variant = q.selectMetzliVariant(p, ctx.NPC)
	case twpItzlaNPC, twpServiusNPC:
		variant = q.selectPrinceVariant(p, ctx.NPC)
	case twpArrunNPC, twpClaudiaNPC:
		variant = []string{twpVBazaar, twpVBazaarAgain, twpVBazaarAgain, twpVBazaarDone}[q.recruit(p, twpBazaar)]
	case twpNelNPC:
		variant = []string{twpVCothon, twpVCothonAgain, twpVCothonAgain, twpVCothonDone}[q.recruit(p, twpCothon)]
	case twpMezanNPC:
		variant = []string{twpVMezan, twpVMezanAgain, twpVMezanDefeated, twpVMezanDone}[q.recruit(p, twpColosseum)]
	case twpVelamNPC:
		if q.recruit(p, twpPub) >= 2 {
			variant = twpVVelamSober
		} else if q.following(p) {
			variant = twpVPubFollowing
		} else {
			variant = twpVPub
		}
	case twpAzaliSoberNPC:
		if q.recruit(p, twpPub) >= 3 {
			variant = twpVAazaliSober
		}
	case twpAzaliDrunkNPC:
		if q.recruit(p, twpPub) == 0 {
			variant = twpVPub
		}
	case twpRegulusNPC:
		variant = q.selectRegulusVariant(p)
	}
	if variant == "" {
		return nil
	}
	return p81Variant(twpPage, variant)
}

func (q *twilightsPromise) selectTwinsVariant(p *game.Player) string {
	current := q.stage(p)
	switch {
	case current == 0:
		return twpVTwinsStart
	case current < twpStageTemple:
		return twpVTwinsStarted
	case current < twpStageTwins:
		return twpVTwinsWait
	case current == twpStageTwins:
		return twpVTwinsCrest
	case current < twpStageJudgement:
		return twpVTwinsRecruiting
	case current == twpStageJudgement:
		return twpVTwinsJudgement
	case current == twpStageHQ:
		return twpVTwinsHQ
	case current < twpStageVerdict:
		return twpVTwinsLetter
	case current == twpStageVerdict:
		return twpVTwinsVerdict
	case current == twpStageVerdictDone:
		return twpVTwinsVerdictDone
	default:
		return twpVTwinsRegulus
	}
}

// twpAtTeomat: the Teomat's actors stand west of x=1600.
func twpAtTeomat(npc *game.NPC) bool {
	if npc == nil {
		return false
	}
	return npc.Location().X < 1600
}

func (q *twilightsPromise) selectMetzliVariant(p *game.Player, npc *game.NPC) string {
	current := q.stage(p)
	if twpAtTeomat(npc) {
		if current >= twpStageLibrary {
			return twpVMetzliTeomat
		}
		return twpVMetzliTeomatWait
	}
	if current <= twpStageTemple {
		return twpVMetzliIntro
	}
	if current == twpStageMetzli {
		return twpVMetzliReturn
	}
	return twpVMetzliAgain
}

func (q *twilightsPromise) selectPrinceVariant(p *game.Player, npc *game.NPC) string {
	current := q.stage(p)
	if !twpAtTeomat(npc) {
		if current == twpStageCrypt {
			return twpVPrince
		}
		if current == twpStageMetPrince {
			return twpVPrinceBack
		}
		return twpVPrinceTwins
	}
	if current >= twpStageComplete {
		if q.questStarted(p, twpHeartKey) {
			return ""
		}
		return twpVPostQuest
	}
	if current < twpStageFed {
		return twpVPrinceEarly
	}
	if current == twpStageFed {
		return twpVPrinceTeomat
	}
	return twpVPrinceTeomatAgain
}

func (q *twilightsPromise) selectRegulusVariant(p *game.Player) string {
	current := q.stage(p)
	if current < twpStageRegulus {
		return ""
	}
	if current == twpStageRegulus {
		return twpVRegulus
	}
	if current == twpStageFeed {
		return twpVRegulusAgain
	}
	return twpVRegulusFed
}

func twpIsQuestPages(pages []game.TranscriptPageRef) bool {
	for _, page := range pages {
		if page.Page == twpPage {
			return true
		}
	}
	return false
}

func (q *twilightsPromise) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	onPage := false
	for _, page := range event.Pages {
		if page.Page == twpPage {
			onPage = true
		}
	}
	if !onPage {
		return nil
	}
	p := event.Player
	answer := func(v bool) *bool { return p81Answer(v) }
	switch event.StepID {
	case "Jwc6oN", "UpukqI", "3-gual", "YcOYw7", "ICTu93", "HtVsID":
		return answer(twpInventoryFull(p))
	case "zxDa7F", "fFIaV6":
		return answer(!twpInventoryFull(p))
	case "e6vbnR", "CPKPtM", "H6QjGy", "8SXxJI", "P67pO2":
		return answer(!p81Has(p, twpCrestItem, 1))
	case "dzUYzM", "vPKkGs", "wdwt5t", "8fYJOI":
		return answer(p81Has(p, twpCrestItem, 1))
	case "MN8Uyn":
		return answer(!p81Has(p, twpAmuletItem, 1))
	case "ufM8D1":
		return answer(p81Has(p, twpAmuletItem, 1))
	case "OQXGae":
		return answer(q.recruit(p, twpCothon) < 2)
	case "A3sZDd":
		return answer(q.recruit(p, twpCothon) >= 2)
	case "1sNdXO":
		return answer(twpHasPet(p))
	case "o4HOCh":
		return answer(!twpHasPet(p))
	case "3coEs9":
		return answer(false)
	case "fXNTWu":
		return answer(p81Has(p, twpLetterItem, 1))
	case "H8ndzT":
		return answer(q.stage(p) < twpStageLetterRead)
	case "EFAiy1":
		return answer(p81Has(p, twpFeedItem, 1))
	case "NPlTJc":
		return answer(!p81Has(p, twpFeedItem, 1))
	case "Al2qgC":
		return answer(!k132aQuestComplete(q.rt, p, twpGardenKey))
	case "kmDUvy":
		return answer(k132aQuestComplete(q.rt, p, twpGardenKey))
	case "Yuos3g":
		return answer(!q.meetsHeartRequirements(p))
	case "Qrc8Tz":
		return answer(q.meetsHeartRequirements(p))
	}
	return nil
}

// --- dialogue events ---

func (q *twilightsPromise) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != twpStartHook {
		return
	}
	p := event.Player
	if q.stage(p) != 0 {
		return
	}
	if !k132aQuestComplete(q.rt, p, twpChildrenKey) {
		p.SendMessage("You must have completed Children of the Sun to start this quest.")
		return
	}
	p.SetAttribute(twpRecruitsAttr, 0)
	p.SetAttribute(twpStageVersionAttr, twpStageVersion)
	q.quest.SetStage(p, twpStageStarted)
	q.api.EmitCustomEvent("quetzal:first-trip-welcomed", map[string]any{"player": p})
	q.syncSideVarbits(p, nil)
}

func (q *twilightsPromise) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == twpMezanNPC && event.Option == "I'm ready. Let's do this." {
		q.mezanReady[event.Player] = true
	}
}

func (q *twilightsPromise) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if scene := q.scenes[p]; scene != nil && scene.name == "aftermath" && twpIsQuestPages(event.Pages) {
		speakers := map[string]int{"Guard": twpGuardActor, "Prince Itzla Arkan": twpItzlaActor}
		if id, found := speakers[event.Step.Speaker]; found {
			event.SpeakerID = intPtr(id)
		}
	}
	text := event.Step.Text
	if event.Step.HasPlayer {
		text = event.Step.PlayerText
	} else if event.Step.HasNPC {
		text = event.Step.NPCText
	}
	if text == "" {
		text = event.Text
	}
	at := func(line string, minStage, maxStage int, action func()) {
		if text != line {
			return
		}
		previous := event.Before
		event.Before = func() {
			if previous != nil {
				previous()
			}
			if now := q.stage(p); now >= minStage && now <= maxStage {
				action()
			}
		}
	}
	at(twpLineTemple, twpStageStarted, twpStageStarted, func() { q.advance(p, twpStageTemple) })
	at(twpLineMetzliMet, twpStageTemple, twpStageTemple, func() { q.advance(p, twpStageMetzli) })
	at(twpLineCrypt, twpStageTemple, twpStageMetzli, func() { q.advance(p, twpStageCrypt) })
	at(twpLineMetPrince, twpStageCrypt, twpStageCrypt, func() { q.advance(p, twpStageMetPrince) })
	at(twpLineTwins, twpStageMetPrince, twpStageMetPrince, func() { q.advance(p, twpStageTwins) })
	at(twpLineBazaarAsked, twpStageRecruit, twpStageJudgement, func() {
		if q.recruit(p, twpBazaar) == 0 {
			q.setRecruit(p, twpBazaar, 1)
		}
	})
	at(twpLineCothonAsked, twpStageRecruit, twpStageJudgement, func() {
		if q.recruit(p, twpCothon) == 0 {
			q.setRecruit(p, twpCothon, 1)
		}
	})
	if text == "Great!" && event.NPCID == twpNelNPC {
		at("Great!", twpStageRecruit, twpStageJudgement, func() {
			if q.recruit(p, twpCothon) == 2 {
				q.setRecruit(p, twpCothon, 3)
			}
		})
	}
	at(twpLinePubAsked, twpStageRecruit, twpStageJudgement, func() {
		if q.recruit(p, twpPub) == 0 {
			q.setRecruit(p, twpPub, 1)
		}
	})
	if text == twpLineAzaliComes {
		npc := event.NPC
		event.Before = func() {
			if q.recruit(p, twpPub) == 1 {
				q.startFollowing(p, npc)
			}
		}
	}
	at(twpLinePubDone, twpStageRecruit, twpStageJudgement, func() {
		if q.recruit(p, twpPub) == 2 {
			q.setRecruit(p, twpPub, 3)
		}
	})
	at(twpLineMezanAsked, twpStageRecruit, twpStageJudgement, func() {
		if q.recruit(p, twpColosseum) == 0 {
			q.setRecruit(p, twpColosseum, 1)
		}
	})
	if text == twpLineMezanReady && event.NPCID == twpMezanNPC && q.mezanReady[p] {
		q.mezanReady[p] = false
		event.After = func() { q.beginMezanFight(p) }
	}
	if text == "Perfect! Thanks." && event.NPCID == twpMezanNPC {
		at(text, twpStageRecruit, twpStageJudgement, func() {
			if q.recruit(p, twpColosseum) == 2 {
				q.setRecruit(p, twpColosseum, 3)
			}
		})
	}
	at(twpLineHQ, twpStageJudgement, twpStageJudgement, func() {
		if p81Has(p, twpCrestItem, 1) {
			p81Delete(p, twpCrestItem, 1)
		}
		q.advance(p, twpStageHQ)
	})
	at(twpLineVerdict, twpStageLetterRead, twpStageLetterRead, func() { q.advance(p, twpStageVerdict) })
	at(twpLineRegulus, twpStageVerdictDone, twpStageVerdictDone, func() { q.advance(p, twpStageRegulus) })
	at(twpLineTeomat, twpStageFed, twpStageFed, func() { q.advance(p, twpStageTeomat) })
	at(twpLineLibrary, twpStageTeomat, twpStageTeomat, func() { q.advance(p, twpStageLibrary) })
	at(twpLineBattle, twpStageLibrary, twpStageLibrary, func() { q.advance(p, twpStageBattle) })
	if text == twpLineCallOut {
		event.After = func() {
			if q.stage(p) == twpStageBattle {
				q.beginBattle(p)
			}
		}
	}
	at(twpLineComplete, twpStageGuardLeft, twpStageGuardLeft, func() {
		q.quest.Complete(p, CompleteOptions{})
	})
	if text == twpLineCompleteUnmet {
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			if q.stage(p) == twpStageGuardLeft {
				q.quest.Complete(p, CompleteOptions{})
			}
		}
	}
}

func (q *twilightsPromise) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !twpIsQuestPages(event.Pages) {
		return
	}
	p, stepID := event.Player, event.StepID
	if event.Kind == "message" {
		if items, found := twpMessageBoxes[stepID]; found {
			event.Handled = true
			if items == nil {
				event.Box = &game.NpcDialogueBox{Statement: true}
			} else {
				event.Box = &game.NpcDialogueBox{Items: items}
			}
		}
	}
	if twpStepCrest[stepID] {
		p81Grant(p, twpCrestItem)
		q.advance(p, twpStageRecruit)
		return
	}
	switch stepID {
	case twpStepAmuletFound:
		if !p81Has(p, twpAmuletItem, 1) {
			if twpInventoryFull(p) {
				return
			}
			p81Give(p, twpAmuletItem, 1)
			if !p81Has(p, twpAmuletItem, 1) {
				return
			}
		}
		q.setRecruit(p, twpBazaar, 2)
		return
	case twpStepAmuletGiven:
		if p81Has(p, twpAmuletItem, 1) {
			p81Delete(p, twpAmuletItem, 1)
		}
		q.setRecruit(p, twpBazaar, 3)
		return
	case twpStepWeapons:
		if q.recruit(p, twpCothon) == 1 {
			q.setRecruit(p, twpCothon, 2)
		}
		return
	case twpStepAzaliFollows:
		q.startFollowing(p, event.NPC)
		return
	case twpStepLetter:
		p81Grant(p, twpLetterItem)
		q.advance(p, twpStageLetter)
		return
	case twpStepVelamSteps, twpStepVelamKilled, twpStepKnightsLeave, twpStepGuardLeaves:
		event.Handled = true
		event.End = true
		q.verdictOrAftermathCue(p, stepID)
		return
	case twpStepRenuFed:
		event.Handled = true
		event.End = true
		q.feedRenu(p, event.NPC)
		return
	case twpStepOpenMap:
		event.Handled = true
		event.End = true
		q.api.EmitCustomEvent("quetzal:open", map[string]any{"player": p})
		return
	}
	if twpStepComplete[stepID] {
		event.Handled = true
		return
	}
	if twpStepFeed[stepID] {
		p81Grant(p, twpFeedItem)
		q.advance(p, twpStageFeed)
		q.api.EmitCustomEvent("quetzal:introduce", map[string]any{"player": p})
		return
	}
	if twpStepVerdict[stepID] {
		event.Handled = true
		event.End = true
		q.beginVerdict(p)
		return
	}
	if stepID == twpStepAftermath {
		event.Handled = true
		event.End = true
		q.beginAftermath(p)
	}
}

func (q *twilightsPromise) handleFedBox(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.StepID != twpFedBoxStep {
		return
	}
	event.Handled = true
	event.Box = &game.NpcDialogueBox{Items: []int{twpFeedItem}}
}

// --- errands: bazaar, Cothon, Headquarters, gate ---

func (q *twilightsPromise) pickpocketCitizen(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.NpcID != twpCitizenNPC {
		return false
	}
	p := event.Player
	state := q.recruit(p, twpBazaar)
	if (state != 1 && state != 2) || p81Has(p, twpAmuletItem, 1) {
		return false
	}
	event.Handled = true
	if twpInventoryFull(p) {
		p.SendMessage("You need an open inventory space to take the stolen amulet.")
		return true
	}
	p.SendMessage("You attempt to pick the man's pocket.")
	npc := event.NPC
	q.later(p, 1, func() {
		if !p.IsRegistered() {
			return
		}
		p.SendMessage("You pick the man's pocket and find the stolen amulet.")
		q.play(p, twpCitizenNPC, twpVBazaarPick, npc)
	})
	return true
}

func (q *twilightsPromise) searchCrate(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || (event.ObjectID != twpCrateObject && event.ObjectID != twpCratesObject) {
		return false
	}
	p := event.Player
	if q.stage(p) < twpStageRecruit || q.stage(p) >= twpStageHQ {
		return false
	}
	event.Handled = true
	plural := event.ObjectID == twpCratesObject
	loc := event.Location
	if event.Object != nil {
		loc = event.Object.Location()
	}
	correct := !plural && loc.X == twpWeaponCrate.X && loc.Y == twpWeaponCrate.Y
	progress := q.recruit(p, twpCothon)
	variant := ""
	switch {
	case progress >= 2 && plural:
		variant = twpVCothonAnyPl
	case progress >= 2:
		variant = twpVCothonAny
	case !correct && plural:
		variant = twpVCothonWrongPl
	case !correct:
		variant = twpVCothonWrong
	case progress == 0:
		variant = twpVCothonBefore
	default:
		variant = twpVCothonFound
	}
	q.play(p, twpNelNPC, variant, nil)
	return true
}

func (q *twilightsPromise) openChest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || !twpChestObjects[event.ObjectID] {
		return false
	}
	event.Handled = true
	p := event.Player
	current := q.stage(p)
	if (current != twpStageHQ && !(current >= twpStageLetter && current < twpStageVerdictDone)) ||
		event.ObjectID != twpLetterChest {
		q.play(p, twpEnniusNPC, twpVChestWrong, nil)
		return true
	}
	if current == twpStageHQ && !twpInventoryFull(p) && event.Object != nil {
		loc, typ, face := event.Object.Location(), event.Object.Type(), event.Object.Face()
		if sender := twpSenderOf(p); sender != nil {
			sender.SendObject(twpOpenChestObject, loc.X, loc.Y, loc.Z, typ, face)
			q.later(p, 2, func() {
				if s := twpSenderOf(p); s != nil {
					s.SendObject(twpLetterChest, loc.X, loc.Y, loc.Z, typ, face)
				}
			})
		}
	}
	q.play(p, twpEnniusNPC, twpVChest, nil)
	return true
}

func (q *twilightsPromise) readLetter(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.ItemID != twpLetterItem {
		return false
	}
	event.Handled = true
	p := event.Player
	if sender := twpSenderOf(p); sender != nil {
		for child := 5; child <= 16; child++ {
			sender.SendString(twpLetterLines[child], (291<<16)|child)
		}
		if q.stage(p) == twpStageLetter {
			q.advance(p, twpStageLetterRead)
		}
		sender.SendInterface(291)
	} else if q.stage(p) == twpStageLetter {
		q.advance(p, twpStageLetterRead)
	}
	return true
}

func (q *twilightsPromise) placeGateLoc(id int, loc game.Location, face int) *game.GameObject {
	object := game.NewGameObject(id, loc, 0, face, nil)
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Register(object, true)
	}
	return object
}

func (q *twilightsPromise) handleGate(p *game.Player, object plugins.GameObject, objectID int) bool {
	if objectID != twpGateObject || object == nil {
		return false
	}
	loc := object.Location()
	if loc.X != twpGateTile.X || loc.Y != twpGateTile.Y {
		return false
	}
	if q.stage(p) < twpStageCrypt {
		q.play(p, twpEnniusNPC, twpVGateLocked, nil)
		return true
	}
	_, destination, ok := doors.CrossingFor(object.Type(), object.Face(), loc, p.Location())
	if !ok {
		return true
	}
	face := object.Face() & 3
	offsets := [4][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}
	dx, dy := offsets[face][0], offsets[face][1]
	gateway := q.placeGateLoc(twpGatewayObject, loc, face)
	open := q.placeGateLoc(twpGateOpenObject,
		game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: loc.Z}, (face+1)&3)
	p81WalkTo(p, destination, func() {
		q.later(p, 2, func() {
			if manager := q.api.GetObjectManager(); manager != nil {
				manager.Deregister(open, true)
				manager.Deregister(gateway, true)
			}
			q.placeGateLoc(twpGateObject, loc, face)
		})
	})
	return true
}

func (q *twilightsPromise) handleGateToggle(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if q.handleGate(request.Player, request.Object, request.ObjectID) {
		request.Handled = true
	}
}

func (q *twilightsPromise) openGateObject(event *plugins.ObjectInteractionEvent) bool {
	if event == nil {
		return false
	}
	if q.handleGate(event.Player, event.Object, event.ObjectID) {
		event.Handled = true
		return true
	}
	return false
}

// --- Azali's escort ---

func twpRestTicks() int { return 15 + p81RandInt(11) }

func (q *twilightsPromise) startFollowing(p *game.Player, from *game.NPC) {
	if twpHasPet(p) || q.recruit(p, twpPub) != 1 {
		return
	}
	entry := q.followers[p]
	if entry == nil || entry.npc == nil || !entry.npc.IsRegistered() {
		at := twpAzaliPubTile
		if from != nil && (from.ID == twpAzaliPubRoot || from.ContentID() == twpAzaliDrunkNPC) {
			at = from.Location()
		}
		npc := p81SpawnOwner(q.api, twpAzaliFollowerRoot, at, p)
		if npc == nil {
			return
		}
		entry = &twpFollower{npc: npc, restIn: twpRestTicks()}
		q.followers[p] = entry
	}
	entry.resting = false
	entry.leaving = false
	entry.restIn = twpRestTicks()
	entry.npc.SetFollowing(p)
	entry.npc.SetMobileInteraction(p)
	q.syncSideVarbits(p, nil)
}

func (q *twilightsPromise) stopFollowing(p *game.Player, toPub bool) {
	entry := q.followers[p]
	if entry == nil {
		return
	}
	delete(q.followers, p)
	if entry.npc != nil && entry.npc.IsRegistered() {
		q.api.RemoveNpc(entry.npc)
	}
	if toPub {
		q.syncSideVarbits(p, nil)
	}
}

func twpChebyshev(a, b game.Location) int {
	dx, dy := a.X-b.X, a.Y-b.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

func (q *twilightsPromise) tickFollower(p *game.Player) {
	entry := q.followers[p]
	if entry == nil || entry.npc == nil || !entry.npc.IsRegistered() || entry.leaving {
		return
	}
	npc := entry.npc
	if twpChebyshev(npc.Location(), p.Location()) > 10 || npc.Location().Z != p.Location().Z {
		entry.leaving = true
		npc.SetFollowing(nil)
		npc.ForceChat("Hey! You're going too fast!")
		q.later(p, 3, func() {
			if q.followers[p] == entry {
				q.api.RemoveNpc(npc)
			}
		})
		q.later(p, 6, func() {
			if q.followers[p] == entry {
				q.stopFollowing(p, true)
			}
		})
		return
	}
	if twpChebyshev(npc.Location(), twpFountainTile) <= 2 {
		q.beginFountain(p)
		return
	}
	if entry.resting {
		return
	}
	entry.restIn--
	if entry.restIn > 0 {
		return
	}
	entry.resting = true
	npc.SetFollowing(nil)
	if queue := npc.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	steps := q.variantSteps(twpVAazaliRests)
	if len(steps) > 0 && len(steps[0].Options) > 0 {
		option := steps[0].Options[p81RandInt(len(steps[0].Options))]
		if len(option.Steps) > 0 && option.Steps[0].Text != "" {
			npc.ForceChat(option.Steps[0].Text)
		}
	}
}

func (q *twilightsPromise) talkToFollower(event *plugins.NpcInteractionEvent) bool {
	entry := q.followers[event.Player]
	if entry == nil || event.NPC != entry.npc {
		return false
	}
	event.Handled = true
	q.play(event.Player, twpAzaliDrunkNPC, twpVAazaliFollowing, event.NPC)
	return true
}

func (q *twilightsPromise) talkToAzaliAtPub(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != twpAzaliDrunkNPC {
		return false
	}
	if entry := q.followers[event.Player]; entry != nil && entry.npc == event.NPC {
		return false
	}
	p := event.Player
	if q.recruit(p, twpPub) != 1 {
		return false
	}
	event.Handled = true
	q.playSelect(p, twpAzaliDrunkNPC, twpVPub, event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			list, index, ok := twpLocate(steps, "8fYJOI")
			if !ok {
				return steps
			}
			offer := list[index].Steps
			condition := 0
			for i, step := range offer {
				if step.ID == "1sNdXO" {
					condition = i
					break
				}
			}
			out := []definition.DialogueStep{{PlayerText: "Azali, come with me.", HasPlayer: true}}
			return append(out, offer[condition:]...)
		})
	return true
}

func (q *twilightsPromise) talkToSoberAzali(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != twpAzaliSoberNPC || q.recruit(event.Player, twpPub) != 2 {
		return false
	}
	event.Handled = true
	q.playSelect(event.Player, twpAzaliSoberNPC, twpVAazaliFountain, event.NPC, twpAfter(twpStepDunk))
	return true
}

func (q *twilightsPromise) talkToTwins(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != twpFuriaNPC && event.NpcID != twpEnniusNPC {
		return false
	}
	if q.stage(event.Player) >= twpStageTeomat {
		return false
	}
	event.Handled = true
	q.play(event.Player, event.NpcID, q.selectTwinsVariant(event.Player), event.NPC)
	return true
}

func (q *twilightsPromise) talkToKnight(event *plugins.NpcInteractionEvent) bool {
	if q.talkToFollower(event) || q.talkToAzaliAtPub(event) || q.talkToSoberAzali(event) {
		return true
	}
	if !twpKnightNPCs[event.NpcID] {
		return false
	}
	choice := q.selectVariant(&plugins.NpcDialogueContext{
		Player: event.Player, NPC: event.NPC, NpcID: event.NpcID,
	})
	if choice == nil {
		return false
	}
	event.Handled = true
	q.play(event.Player, event.NpcID, choice.Variant, event.NPC)
	return true
}

// --- scenes (shared-world owner-only actors) ---

func (q *twilightsPromise) newScene(p *game.Player, name string) *twpScene {
	q.endScene(p)
	scene := &twpScene{name: name, partners: map[*game.NPC]*game.NPC{}}
	q.scenes[p] = scene
	return scene
}

func (q *twilightsPromise) endScene(p *game.Player) {
	scene := q.scenes[p]
	if scene == nil {
		return
	}
	delete(q.scenes, p)
	for _, actor := range scene.actors {
		if actor != nil && actor.IsRegistered() {
			q.api.RemoveNpc(actor)
		}
	}
	if manager := q.api.GetObjectManager(); manager != nil {
		for _, object := range scene.objects {
			manager.Deregister(object, true)
		}
	}
	if sender := twpSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
}

func (q *twilightsPromise) sceneActor(p *game.Player, scene *twpScene, id, x, y, faceX, faceY int) *game.NPC {
	npc := p81SpawnOwner(q.api, id, game.Location{X: x, Y: y, Z: 0}, p)
	if npc == nil {
		return nil
	}
	face := game.Location{X: faceX, Y: faceY, Z: 0}
	npc.SetPositionToFace(&face)
	scene.actors = append(scene.actors, npc)
	return npc
}

func (q *twilightsPromise) sceneLoc(scene *twpScene, id, x, y, typ, face int) {
	object := game.NewGameObject(id, game.Location{X: x, Y: y, Z: 0}, typ, face, nil)
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Register(object, true)
	}
	scene.objects = append(scene.objects, object)
}

func twpFace(mobile interface{ SetPositionToFace(*game.Location) }, x, y int) {
	face := game.Location{X: x, Y: y, Z: 0}
	mobile.SetPositionToFace(&face)
}

func twpWalkNPC(npc *game.NPC, x, y int) {
	if npc == nil {
		return
	}
	if queue := npc.MovementQueue(); queue != nil {
		queue.AddSteps(game.Location{X: x, Y: y, Z: 0})
	}
}

func (q *twilightsPromise) camera(p *game.Player, move, look [3]int) {
	sender := twpSenderOf(p)
	if sender == nil {
		return
	}
	motion := protocol.CameraMotion{Kind: protocol.CameraMotionRate, Rate: 13}
	sender.SendCameraMoveTo(move[0], move[1], move[2], motion)
	sender.SendCameraLookAt(look[0], look[1], look[2], motion)
}

func (q *twilightsPromise) beginFountain(p *game.Player) {
	if q.scenes[p] != nil {
		return
	}
	q.stopFollowing(p, false)
	q.later(p, 2, func() {
		if !p.IsRegistered() {
			return
		}
		scene := q.newScene(p, "fountain")
		p81Move(p, game.Location{X: 1756, Y: 3070, Z: 0})
		twpFace(p, 1757, 3069)
		q.syncSideVarbits(p, nil)
		azali := q.sceneActor(p, scene, twpAzaliActor, 1753, 3068, 1755, 3068)
		fountain := q.sceneActor(p, scene, twpFountainActor, 1757, 3068, 1787, 3069)
		q.sceneLoc(scene, 29733, 1757, 3068, 10, 0)
		q.sceneLoc(scene, 52870, 1757, 3069, 22, 0)
		q.later(p, 1, func() { q.camera(p, [3]int{1760, 3060, 650}, [3]int{1757, 3072, 350}) })
		q.later(p, 3, func() { twpWalkNPC(azali, 1755, 3068) })
		q.later(p, 5, func() { twpWalkNPC(azali, 1757, 3068) })
		q.later(p, 9, func() {
			if fountain != nil {
				fountain.PerformAnimation(10942, 0)
			}
			if azali != nil && azali.IsRegistered() {
				q.api.RemoveNpc(azali)
			}
		})
		q.later(p, 15, func() { q.setRecruit(p, twpPub, 2) })
		q.later(p, 17, func() {
			q.endScene(p)
			p81Move(p, game.Location{X: 1756, Y: 3070, Z: 0})
			twpFace(p, 1756, 3069)
			q.later(p, 4, func() {
				q.playSelect(p, twpAzaliSoberNPC, twpVAazaliFountain, nil, twpAfter(twpStepDunk))
			})
		})
	})
}

// --- Mezan's spar ---

func (q *twilightsPromise) beginMezanFight(p *game.Player) {
	if q.scenes[p] != nil || q.recruit(p, twpColosseum) != 1 {
		return
	}
	q.later(p, 2, func() {
		if !p.IsRegistered() {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		scene := q.newScene(p, "mezan")
		p81Move(p, game.Location{X: 1824, Y: 3102, Z: 0})
		twpFace(p, 1824, 3103)
		scene.mezan = q.sceneActor(p, scene, twpMezanFighter, 1824, 3108, 1824, 3102)
		q.sceneLoc(scene, 50872, 1823, 3091, 10, 1)
		delete(q.streaks, p)
		delete(q.protecting, p)
	})
}

func (q *twilightsPromise) sceneOfNPC(npc *game.NPC) (*game.Player, *twpScene) {
	for p, scene := range q.scenes {
		for _, actor := range scene.actors {
			if actor == npc {
				return p, scene
			}
		}
	}
	return nil, nil
}

func (q *twilightsPromise) canAttack(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attackerPlayer := event.Attacker.AsPlayer()
	targetPlayer := event.Target.AsPlayer()
	p := attackerPlayer
	if p == nil {
		p = targetPlayer
	}
	if p == nil {
		return
	}
	scene := q.scenes[p]
	if scene == nil {
		return
	}
	allow := func(v bool) { event.Allow = p81Answer(v) }
	switch scene.name {
	case "mezan":
		targetNPC, attackerNPC := event.Target.AsNPC(), event.Attacker.AsNPC()
		if targetNPC == scene.mezan || attackerNPC == scene.mezan {
			allow(!scene.defeated)
		}
	case "battle":
		npc := event.Target.AsNPC()
		if attackerPlayer == nil {
			npc = event.Attacker.AsNPC()
		}
		for _, cultist := range scene.cultists {
			if cultist == npc {
				allow(true)
				return
			}
		}
		allow(false)
	}
}

func twpStyleOf(kind plugins.CombatType) string {
	switch kind {
	case plugins.CombatTypeMelee:
		return "melee"
	case plugins.CombatTypeRanged:
		return "ranged"
	case plugins.CombatTypeMagic:
		return "magic"
	}
	return ""
}

var twpMezanPrayerLines = []string{
	"Ralos will defend me!", "Ralos' light protects me!", "Shield me, Ralos!",
}

// countMezanAttack: each attack counts toward a streak;
// the fourth in a style has him pray against it next
// tick, and matching hits are then nullified.
func (q *twilightsPromise) handleHitDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	target := event.Target.AsNPC()
	if p == nil || target == nil {
		return
	}
	scene := q.scenes[p]
	if scene == nil || scene.name != "mezan" || target != scene.mezan || scene.defeated {
		return
	}
	style := twpStyleOf(event.CombatType)
	if style == "" {
		return
	}
	damage, _ := event.Damage.(*game.HitDamage)
	if q.protecting[p] == style {
		if damage != nil {
			damage.SetDamage(0)
		}
		return
	}
	streak := q.streaks[p]
	if streak == nil {
		streak = &twpStreak{}
		q.streaks[p] = streak
	}
	if streak.style == style {
		streak.count++
	} else {
		streak.style, streak.count = style, 1
	}
	if streak.count < 4 {
		return
	}
	streak.count = 0
	q.later(p, 1, func() {
		if scene.defeated || q.scenes[p] != scene {
			return
		}
		q.protecting[p] = style
		if scene.mezan != nil {
			scene.mezan.ForceChat(twpMezanPrayerLines[p81RandInt(len(twpMezanPrayerLines))])
		}
	})
}

func (q *twilightsPromise) handleBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	p, scene := q.sceneOfNPC(event.NPC)
	if scene == nil {
		return
	}
	switch scene.name {
	case "mezan":
		if event.NPC == scene.mezan {
			q.keepMezanStanding(p, scene, event)
		}
	case "battle":
		for _, ally := range scene.allies {
			if ally == event.NPC {
				q.keepBattleAllyStanding(p, scene, event)
				return
			}
		}
		for _, cultist := range scene.cultists {
			if cultist == event.NPC {
				q.handleCultistDeath(p, scene, event)
				return
			}
		}
	}
}

func (q *twilightsPromise) keepMezanStanding(p *game.Player, scene *twpScene, event *plugins.NpcBeforeDeathEvent) {
	event.PreventDeath = true
	if scene.defeated {
		return
	}
	scene.defeated = true
	if scene.mezan != nil {
		scene.mezan.GetCombat().Reset()
		game.DeactivatePrayers(&scene.mezan.Mobile)
	}
	p.GetCombat().Reset()
	delete(q.protecting, p)
	q.later(p, 1, func() {
		if scene.mezan != nil {
			scene.mezan.SetNpcTransformationID(twpMezanDone)
		}
	})
	q.later(p, 2, func() { q.setRecruit(p, twpColosseum, 2) })
	q.later(p, 4, func() {
		q.endScene(p)
		p81Move(p, twpLobbyTile)
		q.later(p, 4, func() { q.play(p, twpMezanNPC, twpVMezanDefeated, nil) })
	})
}

func (q *twilightsPromise) leaveArena(event *plugins.ObjectInteractionEvent) bool {
	if event == nil {
		return false
	}
	scene := q.scenes[event.Player]
	if scene == nil || scene.name != "mezan" {
		return false
	}
	event.Handled = true
	q.endScene(event.Player)
	p81Move(event.Player, twpLobbyTile)
	return true
}

// --- the judgement ---

func (q *twilightsPromise) beginVerdict(p *game.Player) {
	if q.scenes[p] != nil {
		return
	}
	q.advance(p, twpStageVerdict)
	q.later(p, 2, func() {
		if !p.IsRegistered() {
			return
		}
		scene := q.newScene(p, "verdict")
		p81Move(p, game.Location{X: 1684, Y: 3157, Z: 0})
		twpFace(p, 1680, 3159)
		for index, id := range twpKnightActors {
			knight := q.sceneActor(p, scene, id, 1677, 3156+index, 1679, 3156+index)
			scene.knights = append(scene.knights, knight)
			if id == twpVelamActor {
				scene.velam = knight
			}
		}
		scene.furia = q.sceneActor(p, scene, twpFuriaActor, 1684, 3156, 1686, 3158)
		scene.ennius = q.sceneActor(p, scene, twpEnniusActor, 1682, 3156, 1684, 3156)
		q.later(p, 1, func() { q.camera(p, [3]int{1684, 3161, 420}, [3]int{1671, 3156, 220}) })
		q.later(p, 3, func() {
			if scene.ennius != nil {
				scene.ennius.SetPositionToFace(nil)
			}
			twpWalkNPC(scene.ennius, 1679, 3156)
		})
		q.later(p, 6, func() {
			if scene.ennius != nil {
				twpFace(scene.ennius, 1676, 3158)
			}
		})
		q.later(p, 7, func() {
			q.playSelect(p, twpEnniusNPC, twpVTwinsLetter, nil, twpAfter("yqVhSV"))
		})
	})
}

func (q *twilightsPromise) verdictOrAftermathCue(p *game.Player, stepID string) {
	scene := q.scenes[p]
	if scene == nil {
		if stepID == twpStepGuardLeaves {
			q.advance(p, twpStageGuardLeft)
			q.playSelect(p, twpItzlaNPC, twpVAfterCultists, nil, twpAfter(twpStepGuardLeaves))
		}
		return
	}
	switch stepID {
	case twpStepVelamSteps:
		if scene.ennius != nil {
			scene.ennius.SetPositionToFace(nil)
		}
		twpWalkNPC(scene.ennius, 1679, 3158)
		twpWalkNPC(scene.velam, 1679, 3159)
		q.later(p, 2, func() {
			if scene.velam != nil {
				twpFace(scene.velam, 1679, 3149)
			}
		})
		q.later(p, 3, func() {
			q.playSelect(p, twpEnniusNPC, twpVTwinsLetter, nil, twpAfter(twpStepVelamSteps))
		})
	case twpStepVelamKilled:
		if scene.ennius != nil && scene.velam != nil {
			loc := scene.velam.Location()
			scene.ennius.SetPositionToFace(&loc)
			scene.ennius.PerformAnimation(390, 5)
		}
		q.later(p, 1, func() {
			if scene.velam != nil {
				scene.velam.PerformAnimation(836, 20)
				scene.velam.GetCombat().HitQueue().AddPendingDamage(
					[]*game.HitDamage{game.NewHitDamage(50, game.HitMaskRed)})
			}
		})
		q.later(p, 4, func() {
			if scene.velam != nil && scene.velam.IsRegistered() {
				q.api.RemoveNpc(scene.velam)
			}
		})
		q.later(p, 6, func() {
			if scene.ennius != nil {
				twpFace(scene.ennius, 1675, 3159)
			}
		})
		q.later(p, 7, func() {
			q.playSelect(p, twpEnniusNPC, twpVTwinsLetter, nil, twpAfter(twpStepVelamKilled))
		})
	case twpStepKnightsLeave:
		for _, knight := range scene.knights {
			if knight == nil || knight == scene.velam {
				continue
			}
			twpWalkNPC(knight, 1677, 3156)
			twpWalkNPC(knight, 1680, 3156)
			twpWalkNPC(knight, 1681, 3150)
		}
		q.later(p, 3, func() {
			q.advance(p, twpStageVerdictDone)
			if p81Has(p, twpLetterItem, 1) {
				p81Delete(p, twpLetterItem, 1)
			}
		})
		q.later(p, 5, func() {
			q.endScene(p)
			p81Move(p, game.Location{X: 1683, Y: 3156, Z: 0})
			twpFace(p, 1684, 3156)
			q.later(p, 4, func() {
				q.playSelect(p, twpEnniusNPC, twpVTwinsLetter, nil, twpAfter(twpStepKnightsLeave))
			})
		})
	case twpStepGuardLeaves:
		q.advance(p, twpStageGuardLeft)
		q.syncSideVarbits(p, intPtr(1))
		q.later(p, 2, func() {
			q.endScene(p)
			p81Move(p, game.Location{X: 1453, Y: 3173, Z: 0})
			twpFace(p, 1454, 3173)
			q.later(p, 4, func() {
				q.playSelect(p, twpItzlaNPC, twpVAfterCultists, nil, twpAfter(twpStepGuardLeaves))
			})
		})
	}
}

// --- Renu and the Teomat ---

func (q *twilightsPromise) feedRenu(p *game.Player, renu *game.NPC) {
	if !p81Has(p, twpFeedItem, 1) {
		return
	}
	text := "Renu eagerly takes the feed from you."
	p.PerformAnimation(10939, 0)
	if renu != nil {
		renu.PerformAnimation(10951, 0)
	}
	q.heldItemBox(p, twpFeedItem, text)
	q.later(p, 9, func() {
		if !p.IsRegistered() {
			return
		}
		if p81Has(p, twpFeedItem, 1) {
			p81Delete(p, twpFeedItem, 1)
		}
		q.advance(p, twpStageFed)
		q.api.EmitCustomEvent("quetzal:unlock", map[string]any{"player": p})
		q.playSelect(p, twpRegulusNPC, twpVRegulusAgain, nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				box := definition.DialogueStep{
					Type: "message", Text: text, HasText: true, ID: twpFedBoxStep,
				}
				return append([]definition.DialogueStep{box}, twpAfter(twpStepRenuFed)(steps)...)
			})
	})
}

func (q *twilightsPromise) talkToRenu(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.NpcID != twpRenuNPC || q.stage(event.Player) != twpStageFeed {
		return false
	}
	event.Handled = true
	p := event.Player
	if !p81Has(p, twpFeedItem, 1) {
		p.SendMessage("Renu looks at you hungrily.")
		return true
	}
	q.playSelect(p, twpRegulusNPC, twpVRegulusAgain, event.NPC, twpAfter(twpStepFeedTail))
	return true
}

func (q *twilightsPromise) feedOnRenu(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.ItemID != twpFeedItem || event.NpcID != twpRenuNPC {
		return
	}
	talk := &plugins.NpcInteractionEvent{
		Player: event.Player, NPC: event.Target, NpcID: twpRenuNPC,
	}
	if q.talkToRenu(talk) {
		event.Handled = true
	}
}

func (q *twilightsPromise) talkToPrince(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != twpItzlaNPC && event.NpcID != twpServiusNPC {
		return false
	}
	p := event.Player
	current := q.stage(p)
	if event.NpcID == twpItzlaNPC && twpAtTeomat(event.NPC) {
		switch current {
		case twpStageTeomat:
			event.Handled = true
			q.playSelect(p, twpItzlaNPC, twpVPrinceTeomat, event.NPC, twpAfterLine(twpLineTeomat))
			return true
		case twpStageBattle:
			event.Handled = true
			q.beginBattle(p)
			return true
		case twpStageAftermath:
			event.Handled = true
			q.beginAftermath(p)
			return true
		case twpStageGuardLeft:
			event.Handled = true
			q.play(p, twpItzlaNPC, twpVAfterGuard, event.NPC)
			return true
		}
	}
	choice := q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NPC: event.NPC, NpcID: event.NpcID,
	})
	if choice == nil {
		return false
	}
	event.Handled = true
	q.play(p, event.NpcID, choice.Variant, event.NPC)
	return true
}

func (q *twilightsPromise) talkToTeomatMetzli(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != twpMetzliNPC || !twpAtTeomat(event.NPC) || q.stage(event.Player) != twpStageBattle {
		return false
	}
	event.Handled = true
	q.beginBattle(event.Player)
	return true
}

func (q *twilightsPromise) keepBattleAllyStanding(p *game.Player, scene *twpScene, event *plugins.NpcBeforeDeathEvent) {
	event.PreventDeath = true
	npc := event.NPC
	npc.GetCombat().Reset()
	max := npc.CurrentHitpoints()
	if definition := npc.Definition(); definition != nil {
		if hp := definition.Hitpoints(); hp > max {
			max = hp
		}
	}
	if max < 1 {
		max = 1
	}
	q.later(p, 2, func() {
		if q.scenes[p] == scene && npc.IsRegistered() {
			npc.SetHitpoints(max)
		}
	})
}

// --- the cultist attack ---

type twpCultistSpawn struct {
	id, x, y, faceX, faceY, partner int
	itzla, player                   bool
}

var twpBattleCultists = []twpCultistSpawn{
	{id: 12921, x: 1434, y: 3167, faceX: 1440, faceY: 3172, partner: 1},
	{id: 12923, x: 1438, y: 3172, faceX: 1440, faceY: 3172, partner: 1},
	{id: 12922, x: 1445, y: 3166, faceX: 1445, faceY: 3168, partner: 0},
	{id: 12920, x: 1444, y: 3172, faceX: 1444, faceY: 3174, itzla: true},
	{id: 12919, x: 1441, y: 3169, faceX: 1441, faceY: 3171, partner: 2},
	{id: 12918, x: 1440, y: 3175, faceX: 1441, faceY: 3179, player: true},
	{id: 12922, x: 1443, y: 3176, faceX: 1444, faceY: 3176, partner: 3},
	{id: 12920, x: 1448, y: 3168, faceX: 1445, faceY: 3168, partner: 0},
}

var twpBattleGuards = []twpCultistSpawn{
	{id: 12924, x: 1445, y: 3168, faceX: 1445, faceY: 3166},
	{id: 12925, x: 1440, y: 3172, faceX: 1438, faceY: 3172},
	{id: 12926, x: 1441, y: 3171, faceX: 1441, faceY: 3169},
	{id: 12927, x: 1444, y: 3176, faceX: 1443, faceY: 3176},
}

func (q *twilightsPromise) beginBattle(p *game.Player) {
	if q.scenes[p] != nil || q.stage(p) != twpStageBattle {
		return
	}
	q.later(p, 2, func() {
		if !p.IsRegistered() {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		scene := q.newScene(p, "battle")
		p81Move(p, game.Location{X: 1441, Y: 3179, Z: 0})
		twpFace(p, 1441, 3178)
		for _, guard := range twpBattleGuards {
			npc := q.sceneActor(p, scene, guard.id, guard.x, guard.y, guard.faceX, guard.faceY)
			scene.guards = append(scene.guards, npc)
			if npc != nil {
				npc.SetMultiCombat(true)
				scene.allies = append(scene.allies, npc)
			}
		}
		scene.itzla = q.sceneActor(p, scene, twpItzlaFighter, 1444, 3174, 1444, 3172)
		if scene.itzla != nil {
			scene.itzla.SetMultiCombat(true)
			scene.allies = append(scene.allies, scene.itzla)
		}
		q.sceneActor(p, scene, twpServiusBattle, 1453, 3172, 1453, 3177)
		q.sceneActor(p, scene, twpMetzliBattle, 1449, 3195, 1449, 3194)
		var attacker *game.NPC
		for _, entry := range twpBattleCultists {
			npc := q.sceneActor(p, scene, entry.id, entry.x, entry.y, entry.faceX, entry.faceY)
			scene.cultists = append(scene.cultists, npc)
			if npc == nil {
				continue
			}
			npc.SetMultiCombat(true)
			if entry.player {
				attacker = npc
			} else if entry.itzla {
				scene.partners[npc] = scene.itzla
			} else if entry.partner < len(scene.guards) {
				scene.partners[npc] = scene.guards[entry.partner]
			}
		}
		for _, loc := range []struct{ id, x, y, face int }{
			{52800, 1433, 3142, 0}, {52639, 1437, 3181, 3}, {52639, 1442, 3181, 1},
			{52617, 1440, 3190, 1}, {53019, 1457, 3187, 2}, {52617, 1458, 3195, 2},
		} {
			q.sceneLoc(scene, loc.id, loc.x, loc.y, 10, loc.face)
		}
		q.later(p, 1, func() {
			if attacker != nil && attacker.IsRegistered() {
				attacker.GetCombat().Attack(&p.Mobile)
			}
		})
		q.later(p, 4, func() {
			for _, cultist := range scene.cultists {
				q.engageCultist(scene, cultist)
			}
			q.spar(p, scene, 0)
		})
	})
}

func (q *twilightsPromise) engageCultist(scene *twpScene, cultist *game.NPC) {
	partner := scene.partners[cultist]
	if cultist == nil || partner == nil || !cultist.IsRegistered() || !partner.IsRegistered() {
		return
	}
	at, from := partner.Location(), cultist.Location()
	cultist.SetPositionToFace(&at)
	sign := func(v int) int {
		if v > 0 {
			return 1
		}
		if v < 0 {
			return -1
		}
		return 0
	}
	tile := game.Location{X: at.X + sign(from.X-at.X), Y: at.Y + sign(from.Y-at.Y), Z: at.Z}
	if from.X != tile.X || from.Y != tile.Y {
		twpWalkNPC(cultist, tile.X, tile.Y)
	}
}

func (q *twilightsPromise) sparHit(attacker, defender *game.NPC, swing, block int) {
	at, to := attacker.Location(), defender.Location()
	attacker.SetPositionToFace(&to)
	defender.SetPositionToFace(&at)
	attacker.PerformAnimation(swing, 0)
	defender.PerformAnimation(block, 0)
	damage := 1 + p81RandInt(4)
	defender.GetCombat().HitQueue().AddPendingDamage(
		[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
}

func (q *twilightsPromise) spar(p *game.Player, scene *twpScene, beat int) {
	q.later(p, 2, func() {
		if q.scenes[p] != scene {
			return
		}
		for index, cultist := range scene.cultists {
			partner := scene.partners[cultist]
			if cultist == nil || partner == nil || !cultist.IsRegistered() || !partner.IsRegistered() {
				continue
			}
			if cultist.CurrentHitpoints() <= 0 || partner.CurrentHitpoints() <= 0 {
				continue
			}
			if twpChebyshev(cultist.Location(), partner.Location()) > 1 {
				q.engageCultist(scene, cultist)
				continue
			}
			itzla := partner == scene.itzla
			if (beat+index)%2 == 0 {
				swing := 401
				if itzla {
					swing = 390
				}
				q.sparHit(partner, cultist, swing, 388)
			} else {
				block := 403
				if itzla {
					block = 388
				}
				q.sparHit(cultist, partner, 386, block)
			}
		}
		q.spar(p, scene, beat+1)
	})
}

func (q *twilightsPromise) handleCultistDeath(p *game.Player, scene *twpScene, event *plugins.NpcBeforeDeathEvent) {
	if event.PreventDeath {
		return
	}
	scene.kills++
	p.SendMessage("Enemies Defeated: " + twpItoa(scene.kills) + "/" + twpItoa(len(twpBattleCultists)))
	if scene.kills >= len(twpBattleCultists) {
		q.later(p, 3, func() { q.beginAftermath(p) })
	}
}

func twpItoa(v int) string {
	if v == 0 {
		return "0"
	}
	digits := ""
	for v > 0 {
		digits = string(rune('0'+v%10)) + digits
		v /= 10
	}
	return digits
}

func (q *twilightsPromise) beginAftermath(p *game.Player) {
	current := q.scenes[p]
	if current != nil {
		if current.name == "aftermath" {
			return
		}
		current.handingOver = true
	}
	q.advance(p, twpStageAftermath)
	q.syncSideVarbits(p, intPtr(2))
	q.later(p, 2, func() {
		if !p.IsRegistered() {
			return
		}
		scene := q.newScene(p, "aftermath")
		p81Move(p, game.Location{X: 1447, Y: 3173, Z: 0})
		twpFace(p, 1448, 3173)
		q.sceneActor(p, scene, twpServiusInjured, 1453, 3171, 1453, 3175)
		scene.guard = q.sceneActor(p, scene, twpGuardActor, 1455, 3172, 1453, 3172)
		q.sceneActor(p, scene, twpItzlaActor, 1453, 3177, 1453, 3175)
		q.sceneLoc(scene, 52413, 1449, 3171, 10, 2)
		q.sceneLoc(scene, 29733, 1449, 3177, 10, 0)
		q.sceneLoc(scene, 29733, 1452, 3177, 10, 0)
		q.sceneLoc(scene, 50055, 1449, 3176, 4, 1)
		q.sceneLoc(scene, 50055, 1452, 3176, 4, 1)
		q.later(p, 1, func() { q.camera(p, [3]int{1450, 3178, 420}, [3]int{1453, 3171, 20}) })
		q.later(p, 6, func() {
			if scene.guard != nil {
				twpFace(scene.guard, 1452, 3174)
			}
			q.playSelect(p, twpItzlaNPC, twpVAfterCultists, nil, twpAfter(twpStepAftermath))
		})
	})
}

// --- journal, reward, saves ---

var twpGroupNames = []string{
	"<col=800000>Arrun and Claudia</col> at the bazaar",
	"<col=800000>Nel</col> at the cothon",
	"<col=800000>Velam and Azali</col> at the pub",
	"<col=800000>Mezan</col> at the colosseum",
}

func (q *twilightsPromise) buildJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= twpStageComplete:
		return []string{
			"<str>I helped Prince Itzla find the traitor among the knights who",
			"<str>went to Varrock, and saw cultists attack the Teomat.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= twpStageAftermath:
		return []string{"The cultists are defeated, but Servius has been gravely",
			"wounded. I should speak to <col=800000>Prince Itzla</col>."}
	case stage >= twpStageBattle:
		return []string{"Cultists are attacking the Teomat.", "",
			"I must defeat the eight <col=800000>cultists</col> outside."}
	case stage >= twpStageLibrary:
		return []string{"I should ask <col=800000>Metzli</col> in the Teomat's library about",
			"the Final Dawn."}
	case stage >= twpStageFed:
		return []string{"Renu can take me to the Teomat now.", "",
			"I should tell <col=800000>Prince Itzla</col> there what I found."}
	case stage >= twpStageFeed:
		return []string{"Regulus Cento gave me some <col=800000>quetzal feed</col>.", "",
			"I should feed it to <col=800000>Renu</col> by the landing site."}
	case stage >= twpStageRegulus:
		return []string{"Ennius killed Velam before he could be questioned.", "",
			"I should ask <col=800000>Regulus Cento</col> about getting to the Teomat."}
	case stage >= twpStageVerdict:
		return []string{"The twins summoned the knights to the palace.", "",
			"I should speak to <col=800000>Ennius and Furia Tullus</col>."}
	case stage >= twpStageLetterRead:
		return []string{"The letter names Velam as the traitor.", "",
			"I should show it to <col=800000>Ennius and Furia Tullus</col>."}
	case stage >= twpStageLetter:
		return []string{"I found a letter in the Kualti Headquarters.", "",
			"I should read it."}
	case stage >= twpStageHQ:
		return []string{"The knights stayed in the <col=800000>Kualti Headquarters</col> west of",
			"the palace. I should search their chests upstairs."}
	case stage >= twpStageJudgement:
		return []string{"All six knights are returning to the palace.", "",
			"I should speak to <col=800000>Ennius and Furia Tullus</col>."}
	case stage >= twpStageRecruit:
		lines := []string{"I need to send the knights back to the palace:"}
		for group, name := range twpGroupNames {
			if q.recruit(p, group) >= 3 {
				plain := strings.ReplaceAll(strings.ReplaceAll(name, "<col=800000>", ""), "</col>", "")
				lines = append(lines, "<str>"+plain+"</str>")
			} else {
				lines = append(lines, name)
			}
		}
		return lines
	case stage >= twpStageTwins:
		return []string{"Prince Itzla suspects one of the delegation's knights.", "",
			"I should speak to the <col=800000>Tullus twins</col> in the palace."}
	case stage >= twpStageCrypt:
		return []string{"Metzli said the Prince is in the crypt below the temple.", "",
			"I should speak to <col=800000>Prince Itzla</col> there."}
	case stage >= twpStageTemple:
		return []string{"The Prince is waiting for me at the temple, south of",
			"the bazaar. I should speak to <col=800000>Metzli</col> there."}
	case stage >= twpStageStarted:
		return []string{"I met the <col=800000>Tullus twins</col> outside the Sunrise Palace."}
	default:
		return []string{
			"I can start this quest by talking to <col=800000>Ennius</col> or",
			"<col=800000>Furia Tullus</col> outside the Sunrise Palace.",
			"",
			"I need to have completed Children of the Sun.",
		}
	}
}

func (q *twilightsPromise) migrate(p *game.Player) {
	if p81Attr(p, twpStageVersionAttr) == twpStageVersion {
		return
	}
	p.SetAttribute(twpStageVersionAttr, twpStageVersion)
	old := q.stage(p)
	if old <= 0 {
		return
	}
	read := p81Attr(p, twpFlagsAttr)&twpOldFlagRead != 0
	mapped := old
	switch old {
	case 4:
		mapped = twpStageMetzli
	case 10:
		mapped = twpStageTwins
	case 26:
		if read {
			mapped = twpStageLetterRead
		} else {
			mapped = twpStageLetter
		}
	case 28:
		mapped = twpStageVerdict
	case 30:
		mapped = twpStageVerdictDone
	case 32:
		mapped = twpStageRegulus
	case 40:
		mapped = twpStageFed
	}
	p.SetAttribute(twpFlagsAttr, nil)
	if mapped != old {
		q.quest.SetStage(p, mapped)
	}
	if mapped >= twpStageFed {
		q.api.EmitCustomEvent("quetzal:unlock", map[string]any{"player": p})
	}
}

func (q *twilightsPromise) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		q.rt.refreshQuestList(event.Player, false)
	}
}

func (q *twilightsPromise) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.stopFollowing(p, false)
	q.endScene(p)
	q.rt.p81Cancel(q.token(p))
	delete(q.mezanReady, p)
	delete(q.streaks, p)
	delete(q.protecting, p)
}

func (q *twilightsPromise) handleProcess(event *plugins.PlayerProcessEvent) {
	if event != nil && event.Player != nil && q.followers[event.Player] != nil {
		q.tickFollower(event.Player)
	}
}

func registerTwilightsPromise(rt *runtime, api *plugins.Api) *twilightsPromise {
	q := &twilightsPromise{
		rt: rt, api: api,
		followers:  map[*game.Player]*twpFollower{},
		scenes:     map[*game.Player]*twpScene{},
		tokens:     map[*game.Player]*struct{}{},
		mezanReady: map[*game.Player]bool{},
		streaks:    map[*game.Player]*twpStreak{},
		protecting: map[*game.Player]string{},
	}
	api.PersistAttribute(twpRecruitsAttr, 0)
	api.PersistAttribute(twpFlagsAttr)
	api.PersistAttribute(twpStageVersionAttr, 0)
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "twilights_promise",
		Name:            "Twilight's Promise",
		VarpID:          twpVarp,
		VarbitID:        twpVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(twpStageStarted),
		CompletionValue: intPtr(twpStageComplete),
		QuestPoints:     1,
		ScrollItemID:    intPtr(twpCrestItem),
		OtherRewards: []string{
			"Ability to use Quetzals", "Civitas illa Fortis Teleport", "3,000 Thieving XP",
		},
		BuildJournal: q.buildJournal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			if opts.experience() && p.Skills() != nil {
				p.Skills().AddExperiences(game.SkillThieving, 3000)
			}
		},
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:action", q.handleFedBox)
	api.OnCustomEvent("door:toggle", q.handleGateToggle)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.migrate(p)
			q.syncSideVarbits(p, nil)
		}
	})
	api.OnObjectInteractionNamed("Gate", map[string]plugins.ObjectInteractionHandler{
		"Open": q.openGateObject, "Exit": q.leaveArena, "Quick-exit": q.leaveArena,
	})
	api.OnObjectInteractionNamed("Crate", map[string]plugins.ObjectInteractionHandler{
		"Search": q.searchCrate,
	})
	api.OnObjectInteractionNamed("Crates", map[string]plugins.ObjectInteractionHandler{
		"Search": q.searchCrate,
	})
	api.OnObjectInteractionNamed("Chest", map[string]plugins.ObjectInteractionHandler{
		"Open": q.openChest,
	})
	api.OnNpcInteraction("Citizen", map[string]plugins.NpcInteractionHandler{
		"Pickpocket": q.pickpocketCitizen,
	})
	api.OnNpcInteraction("Knight of Varlamore", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkToKnight,
	})
	api.OnNpcInteraction("Furia Tullus", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkToTwins,
	})
	api.OnNpcInteraction("Ennius Tullus", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkToTwins,
	})
	api.OnNpcInteraction("Prince Itzla Arkan", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkToPrince,
	})
	api.OnNpcInteraction("Servius, Teokan of Ralos", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkToPrince,
	})
	api.OnNpcInteraction("Metzli, Teokan of Ranul", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkToTeomatMetzli,
	})
	api.OnNpcInteraction("Renu", map[string]plugins.NpcInteractionHandler{
		"Feed": q.talkToRenu,
	})
	api.OnItemOnNpc(q.feedOnRenu, nil)
	api.OnItemActionNamed("Incriminating letter", map[string]plugins.ItemActionHandler{
		"Read": q.readLetter,
	}, nil)
	api.OnCombatHitDamage(q.handleHitDamage)
	api.OnCanAttack(q.canAttack)
	api.OnNpcBeforeDeath(q.handleBeforeDeath)
	api.OnPlayerProcess(q.handleProcess)
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(q.handleLogout)
	return q
}
