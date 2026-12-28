package quests

import (
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Heart of Darkness (members), ported from
// TheHeartOfDarkness.Quest.js (1,075 lines) plus its
// hod/Tower (579) and hod/Ruins (372) units, in
// theheartofdarkness_tower.go / _ruins.go. Behaviour
// follows the complete quest in RSProx recording 1695;
// the words come from "The Heart of Darkness" transcript
// page.
//
// Stages live in varbit 11117 "vmq3" (varp 4386, bits
// 0-6): 2 started, 4 plan, 6 Queen left, 8 to the
// Windbreaker, 10 basement room, 12 paid, 14 woke, 16
// reasons, 18 to shopkeeper, 20 shopkeeper sends word,
// 22 Itzla left, 24 tower, 26 recruits spoken to, 28
// called in, 30 trials explained, 32 first trial, 34
// passphrase, 36 second trial, 38 survived, 40 third
// trial, 42 traitor, 44 fourth trial, 46 Itzla yields,
// 48 robes, 50 robed, 52 initiated, 54 thoughts, 56
// below, 58 Tapoyauik, 60 blockage mined, 62 chasm, 64
// levers, 66/68 frozen door, 70 Amoxliatl, 72 fight, 74
// banished, 76 complete. Side varbits: 11123
// vmq3_itzla_vis, 11118-11121 recruits, 16668 Servius at
// the palace, plus the tower/ruins varbits their units
// set. Rewards: 2 QP, Tapoyauik access, 8,000 Mining,
// Thieving, Slayer and Agility XP.
//
// Gaps/approximations (named seams): the Queen and
// initiation scenes play through QuestScenes private
// areas at the captured tiles (no instance copy, as
// upstream); camera moves use the default rates. The
// tower brawlers and duel Itzla fight with their cache
// combat definitions — the custom slam/prayer-deactivate
// combat methods are not ported (Itzla's special
// protection is, via OnCombatHitDamage). The letter-
// chest wheel code reads no db-row seam in Go, so the
// entered code is the word's letters as wheel indices
// only when the cache rows resolve through gamevals;
// otherwise any 4-digit entry matching the direction
// form is refused and the chest stays shut (fail
// closed). Amoxliatl's fight is the
// "amoxliatl:quest-fight" custom event; no Go answerer
// exists yet, so the door fails closed to the ruins
// entrance with upstream's unavailable message, and
// quest-won/quest-defeated are answered here for when
// the boss lands. Perilous Moons is unported, so its
// prose conditions fail closed to incomplete.

const (
	hodPage      = "The Heart of Darkness"
	hodStartHook = "quest:the-heart-of-darkness:start"

	hodTwilightKey = "twilights_promise"
	hodPerilousKey = "perilous_moons"

	hodVarp            = 4386
	hodVarbitStage     = 11117
	hodVarbitItzlaVis  = 11123
	hodVarbitServius   = 16668
	hodStageStarted    = 2
	hodStagePlan       = 4
	hodStageQueenLeft  = 6
	hodStageToGorge    = 8
	hodStageBasement   = 10
	hodStagePaid       = 12
	hodStageWoke       = 14
	hodStageReasons    = 16
	hodStageToShop     = 18
	hodStageShopAgreed = 20
	hodStageItzlaLeft  = 22
	hodStageTower      = 24
	hodStageMingled    = 26
	hodStageCalled     = 28
	hodStageTrials     = 30
	hodStageTrial1     = 32
	hodStagePassphrase = 34
	hodStageTrial2     = 36
	hodStageSurvived   = 38
	hodStageTrial3     = 40
	hodStageTraitor    = 42
	hodStageTrial4     = 44
	hodStageYielded    = 46
	hodStageRobes      = 48
	hodStageRobed      = 50
	hodStageInitiated  = 52
	hodStageThoughts   = 54
	hodStageBelow      = 56
	hodStageRuins      = 58
	hodStageMined      = 60
	hodStageChasm      = 62
	hodStageLevers     = 64
	hodStageDoorOpen   = 68
	hodStageAmoxliatl  = 70
	hodStageFight      = 72
	hodStageBanished   = 74
	hodStageComplete   = 76

	hodItzlaTeomatNPC   = 12896
	hodItzlaNPC         = 13690
	hodItzlaRobedNPC    = 13691
	hodItzlaQueenNPC    = 13692
	hodItzlaCultistNPC  = 13693
	hodServiusNPC       = 13694
	hodQueenNPC         = 13695
	hodBartenderNPC     = 14020
	hodShopkeeperNPC    = 14021
	hodFeliusNPC        = 13700
	hodCarittaNPC       = 13701
	hodSergiusNPC       = 13702
	hodSergiusJoinedNPC = 13703
	hodNovaNPC          = 13704
	hodNovaJoinedNPC    = 13705
	hodJanusNPC         = 13714
	hodFidesNPC         = 13715
	hodFidesActorNPC    = 13716
	hodMetzliActorNPC   = 13717
	hodFuriaActorNPC    = 13718
	hodEnniusActorNPC   = 13719
	hodItzlaFollowerNPC = 14053

	hodCoinsItem     = 995
	hodCoinsBoxItem  = 1000
	hodRobeFee       = 30
	hodRobesChestLoc = 54515
	hodBedLoc        = 54513
	hodBedMultiLoc   = 55374
	hodTowerStairs   = 54369
	hodRuinsStairs   = 54525

	hodStageVersionAttr = "the-heart-of-darkness:stage-version"
	hodStageVersion     = 1
	hodRecruitsAttr     = "the-heart-of-darkness:recruits"
	hodFlagsAttr        = "quest.the_heart_of_darkness.flags"
	hodFlagRentAsked    = 1 << 0
)

var (
	hodKualtiNPCs       = []int{13696, 13697, 13698, 13699}
	hodTempleGuards     = []int{13708, 13709}
	hodTempleActorGuard = []int{13710, 13711, 13712, 13713}
	hodRuinsGuards      = []int{13720, 13721}
	hodRecruitNPCs      = []int{hodFeliusNPC, hodCarittaNPC, hodSergiusNPC, hodNovaNPC}
	hodRecruitVarbits   = []int{11118, 11119, 11120, 11121}
	hodRobeItems        = []int{29868, 29870, 29872, 29874}
)

// Transcript variants (the V table).
const (
	hodVStart         = "starting-the-quest-talking-to-prince-itzla-arkan"
	hodVQueen         = "meeting-with-queen-zyani-arkan-to-begin-planning-the-infiltration"
	hodVAfterQueen    = "meeting-with-queen-zyani-arkan-to-begin-planning-the-infiltration-talking-to-prince-itzla-arkan-after-meeting-with-queen-zyani-arkan"
	hodVAfterQueenAg  = "meeting-with-queen-zyani-arkan-to-begin-planning-the-infiltration-talking-to-prince-itzla-arkan-after-meeting-with-queen-zyani-arkan-talking-to-itzla-again"
	hodVBartender     = "visiting-the-windbreaker-bar-talking-to-the-bartender-at-quetzacalli-gorge"
	hodVBed           = "visiting-the-windbreaker-bar-resting-in-the-bed"
	hodVPubItzla      = "visiting-the-windbreaker-bar-resting-in-the-bed-talking-to-itzla-again"
	hodVShop          = "talking-to-the-quetzacalli-gorge-shopkeeper"
	hodVShopAgain     = "talking-to-the-quetzacalli-gorge-shopkeeper-talking-to-him-again-after-getting-directions-to-the-twilight-temple"
	hodVReport        = "talking-to-the-quetzacalli-gorge-shopkeeper-reporting-back-to-prince-itzla-arkan"
	hodVTower         = "talking-to-prince-itzla-arkan"
	hodVTowerAgain    = "talking-to-prince-itzla-arkan-talking-to-itzla-again"
	hodVNova          = "talking-to-prince-itzla-arkan-talking-to-nova"
	hodVCaritta       = "talking-to-prince-itzla-arkan-talking-to-caritta"
	hodVFelius        = "talking-to-prince-itzla-arkan-talking-to-felius"
	hodVSergius       = "talking-to-prince-itzla-arkan-talking-to-sergius"
	hodVReportAugur   = "talking-to-prince-itzla-arkan-reporting-back-to-prince-itzla-arkan"
	hodVJanus         = "descending-into-the-tower-of-ascension"
	hodVJanusStairs   = "descending-into-the-tower-of-ascension-attempting-to-climb-up-before-speaking-to-janus"
	hodVJanusAgain    = "descending-into-the-tower-of-ascension-speaking-to-forebearer-janus-again"
	hodVJanusRestart  = "descending-into-the-tower-of-ascension-speaking-to-forebearer-janus-in-the-lobby-after-restarting-or-failing-some-trials"
	hodVJanusChest    = "descending-into-the-tower-of-ascension-attempting-to-open-the-chest-in-the-lobby-without-permission"
	hodVStairsDone    = "descending-into-the-tower-of-ascension-attempting-to-head-back-up-the-stairs"
	hodVItzlaLobby    = "descending-into-the-tower-of-ascension-speaking-to-prince-itzla-in-the-lobby"
	hodVJanusLobby    = "descending-into-the-tower-of-ascension-speaking-to-forebearer-janus-in-the-lobby"
	hodVJanusLobbyAg  = "descending-into-the-tower-of-ascension-speaking-to-forebearer-janus-in-the-lobby-speaking-to-forebearer-janus-again"
	hodVItzlaRobes    = "descending-into-the-tower-of-ascension-talking-to-prince-itzla-after-talking-to-forebearer-janus"
	hodVItzlaRobed    = "descending-into-the-tower-of-ascension-talking-to-prince-itzla-after-getting-the-robes"
	hodVJanusRobed    = "descending-into-the-tower-of-ascension-talking-to-forebearer-janus-after-getting-the-robes"
	hodVChest         = "descending-into-the-tower-of-ascension-searching-the-chest"
	hodVChestFull     = "descending-into-the-tower-of-ascension-searching-the-chest-without-enough-inventory-space"
	hodVChestReclaim  = "descending-into-the-tower-of-ascension-reclaiming-the-robes-if-they-re-lost"
	hodVChestEmpty    = "descending-into-the-tower-of-ascension-searching-the-chest-with-the-robes"
	hodVNoRobes       = "descending-into-the-tower-of-ascension-attempting-to-enter-the-twilight-temple-without-the-robes-on"
	hodVInitiation    = "initiation"
	hodVFidesEarly    = "initiation-talking-to-fides-before-itzla-after-the-initiaion"
	hodVItzlaTemple   = "initiation-talking-to-prince-itzla-after-the-initiation"
	hodVItzlaTempleAg = "initiation-talking-to-prince-itzla-after-the-initiation-talking-to-itzla-again-before-fides"
	hodVFides         = "initiation-talking-to-forebearer-fides"
	hodVFidesAgain    = "initiation-talking-to-forebearer-fides-talking-to-fides-again"
	hodVItzlaBelow    = "initiation-talking-to-forebearer-fides-talking-to-prince-itzla-after-fides"
	hodVRuinsGuard    = "initiation-talking-to-forebearer-fides-talking-to-the-emissary-ascended-by-the-entrance-to-tapoyauik"
	hodVRuinsAlone    = "initiation-talking-to-forebearer-fides-talking-to-the-emissary-ascended-by-the-entrance-to-tapoyauik-trying-to-descend-without-itzla"
	hodVServius       = "heart-of-the-ruins-talking-to-servius-teokan-of-ralos"
	hodVRuinsAgain    = "heart-of-the-ruins-attempting-to-re-enter-the-ruins"
	hodVTowerAgainDn  = "heart-of-the-ruins-attempting-to-climb-the-tower-again"
)

// Lines that move the quest on as they appear.
const (
	hodLinePlan        = "Right..."
	hodLineQueenArrive = "Ah... This should be fun."
	hodLineToGorge     = "One of the only people left that I can trust. They'll fill you in on the details of how you'll infiltrate the Emissaries. Good luck, [player name]. May the sun light your way."
	hodLineBasement    = "We don't have a basement room... but I do have a nice big one here on the ground floor that's available. It's 30 coins for the night."
	hodLineBasementAg  = "Like I said, we don't have a basement room. However, I do have a nice big one here on the ground floor that's available. It's 30 coins for the night."
	hodLineRecognize   = "Itzla? Is that you? What are you doing here?"
	hodLineReasons     = "Okay, I'm still not sure if I like this plan, but I see your point. What's our next move?"
	hodLineToShop      = "Exactly! Return to me here once you've hopefully been successful and we can discuss the next steps."
	hodLineShopAgreed  = "Well... if you're sure, fetch your friend and then head east to the Twilight Temple. I will send word for them to expect you both."
	hodLineTower       = "Unlikely, but it would be interesting to know why they woke up one day and decided their calling in life was to join a cult."
	hodLineCalled      = "Itzlan. [player name]. It is time for you to prove your worth. Enter the tower when you're ready."
	hodLineTrials      = "When you are ready to begin, climb the stairs. Your first trial awaits."
	hodLineRobes       = "Now the Augur herself will oversee your initiation. You may collect your new robes from that chest over there. Put them on and proceed into the temple."
	hodLineThoughts    = "Let's have a chat to this Forebearer Fides about our new duties. Whatever they are, hopefully they give us a chance to learn more."
	hodLineBelow       = "We'll get right to it!"
	hodLineComplete    = "Timoiva, my child, and may the sun light your way."
	hodLineInitLast    = "You all have a part to play in what is to come. Forebearer Fides will assign you your duties. Speak with her and then go forth. Go forth and serve our gods!"
)

var hodLineRecruits = []string{"Fair enough.", "And you!", "I hope so.", "I see. Thanks for the information."}

const (
	hodStepQueenBegins = "I1YBht"
	hodStepQueenEnds   = "TRlXF8"
	hodStepPay         = "j4EUkz"
	hodStepSleep       = "UAiNxn"
	hodStepDeparts     = "k39z5U"
	hodStepRobes       = "ZDjr4J"
	hodStepRobesRecl   = "eXuLCT"
	hodStepMetzliWalks = "r78zhY"
	hodStepTwinsWalk   = "Edntey"
)

type hodSceneState struct {
	itzla    *game.NPC
	fides    *game.NPC
	sergius  *game.NPC
	nova     *game.NPC
	metzli   *game.NPC
	furia    *game.NPC
	ennius   *game.NPC
	kneelers []*game.NPC
	turns    [][2]int
}

type heartOfDarkness struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	followers map[*game.Player]*game.NPC
	cast      map[*game.Player]*hodSceneState
	tower     *hodTower
	ruins     *hodRuins
}

func (h *heartOfDarkness) stage(p *game.Player) int { return h.quest.GetStage(p) }

func (h *heartOfDarkness) advance(p *game.Player, value int) {
	if h.stage(p) < value {
		h.quest.SetStage(p, value)
	}
	h.syncSideVarbits(p, nil)
}

func (h *heartOfDarkness) meetsSkillRequirements(p *game.Player) bool {
	s := p.Skills()
	return s.MaxLevel(game.SkillMining) >= 55 && s.MaxLevel(game.SkillThieving) >= 48 &&
		s.MaxLevel(game.SkillSlayer) >= 48 && s.MaxLevel(game.SkillAgility) >= 46
}

func (h *heartOfDarkness) meetsRequirements(p *game.Player) bool {
	return h.meetsSkillRequirements(p) && k132aQuestComplete(h.rt, p, hodTwilightKey)
}

// Twilight's Promise picks its ending as it finishes, so
// it asks for everything but itself.
func (h *heartOfDarkness) answerRequirements(payload any) {
	if request, ok := payload.(map[string]any); ok {
		if p, ok := request["player"].(*game.Player); ok && p != nil {
			request["met"] = h.meetsSkillRequirements(p)
		}
	}
}

func (h *heartOfDarkness) recruitBits(p *game.Player) int { return p81Attr(p, hodRecruitsAttr) }

// Which Itzla is out (vmq3_itzla_vis), by stage.
func (h *heartOfDarkness) itzlaVis(p *game.Player) int {
	current := h.stage(p)
	switch {
	case current < hodStageBasement:
		return 1
	case current < hodStageWoke:
		return 0
	case current < hodStageItzlaLeft:
		return 3
	case current < hodStageCalled:
		return 4
	case current >= hodStageInitiated && current < hodStageThoughts:
		return 7
	case current >= hodStageMined && current < hodStageAmoxliatl:
		return 8
	}
	return 0
}

func (h *heartOfDarkness) syncSideVarbits(p *game.Player, override *int) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	if h.stage(p) > 0 || k132aQuestComplete(h.rt, p, hodTwilightKey) {
		value := h.itzlaVis(p)
		if override != nil {
			value = *override
		}
		sender.SendVarbit(hodVarbitItzlaVis, value)
	}
	bits := h.recruitBits(p)
	for i, varbit := range hodRecruitVarbits {
		sender.SendVarbit(varbit, (bits>>i)&1)
	}
	// Servius stays visible at the palace after this quest
	// so The Final Dawn can offer its start.
	if h.stage(p) >= hodStageBanished {
		sender.SendVarbit(hodVarbitServius, 1)
	}
	h.tower.syncVarbits(p)
	h.ruins.syncVarbits(p)
}

func (h *heartOfDarkness) play(p *game.Player, npcID int, variant string, npc *game.NPC) {
	h.rt.startTranscript(p, npcID, hodPage, variant, npc)
}

func (h *heartOfDarkness) playSelect(p *game.Player, npcID int, variant string, npc *game.NPC,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) {
	h.rt.startTranscriptSelect(p, npcID, hodPage, variant, npc, selectFn)
}

func (h *heartOfDarkness) variantSteps(variant string) []definition.DialogueStep {
	record := h.rt.transcriptRecord(hodPage)
	if record == nil {
		return nil
	}
	return record.Variants[variant]
}

// hodLocate finds the step list holding a step id
// anywhere in a variant, and its index there.
func hodLocate(steps []definition.DialogueStep, id string) ([]definition.DialogueStep, int, bool) {
	for index, step := range steps {
		if step.ID == id {
			return steps, index, true
		}
		if list, at, ok := hodLocate(step.Steps, id); ok {
			return list, at, true
		}
		for _, option := range step.Options {
			if list, at, ok := hodLocate(option.Steps, id); ok {
				return list, at, true
			}
		}
	}
	return nil, 0, false
}

func hodAfter(id string) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		if list, index, ok := hodLocate(steps, id); ok {
			return list[index+1:]
		}
		return nil
	}
}

func hodStepText(step definition.DialogueStep) string {
	if step.HasPlayer {
		return step.PlayerText
	}
	if step.HasNPC {
		return step.NPCText
	}
	return step.Text
}

// A statement the player can't continue (a held moment
// under a fade).
func hodHeldStatement(p *game.Player, text string) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewActionDialogue(0, game.DialogueActionFunc(func() {
				game.SendStatementDialogue(p, text, false)
			})).WithSelfAdvancing(true)))
	}
}

// --- Itzla, following ---

func (h *heartOfDarkness) follower(p *game.Player) *game.NPC {
	if npc := h.followers[p]; npc != nil && npc.IsRegistered() {
		return npc
	}
	return nil
}

func (h *heartOfDarkness) startFollowing(p *game.Player, at *game.Location) *game.NPC {
	if npc := h.follower(p); npc != nil {
		return npc
	}
	tile := p.Location()
	if at != nil {
		tile = *at
	}
	npc := p81SpawnOwner(h.api, hodItzlaFollowerNPC, tile, p)
	if npc == nil {
		return nil
	}
	npc.SetSkipDefaultRespawn(true)
	npc.SetFollowing(p)
	npc.SetMobileInteraction(p)
	h.followers[p] = npc
	return npc
}

func (h *heartOfDarkness) stopFollowing(p *game.Player) {
	npc := h.followers[p]
	delete(h.followers, p)
	if npc != nil && npc.IsRegistered() {
		h.api.RemoveNpc(npc)
	}
}

func (h *heartOfDarkness) shouldFollow(p *game.Player) bool {
	current := h.stage(p)
	if h.scenes.Get(p) != nil || h.tower.inTrial(p) {
		return false
	}
	switch {
	case current >= hodStageCalled && current < hodStageTrial1:
		return true
	case current >= hodStageYielded && current < hodStageInitiated:
		return p.Location().Z == 0
	case current >= hodStageThoughts && current < hodStageMined:
		return true
	}
	return false
}

func (h *heartOfDarkness) tickFollower(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	want, npc := h.shouldFollow(p), h.follower(p)
	switch {
	case want && npc == nil:
		h.startFollowing(p, nil)
	case !want && npc != nil:
		h.stopFollowing(p)
	case npc != nil:
		here, there := p.Location(), npc.Location()
		if here.Z != there.Z || max(absInt(here.X-there.X), absInt(here.Y-there.Y)) > 12 {
			npc.SetLocation(here)
		}
	}
}

// --- variants ---

func (h *heartOfDarkness) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID, current := ctx.Player, ctx.NpcID, h.stage(ctx.Player)
	variant := ""
	switch {
	case npcID == hodItzlaTeomatNPC:
		if !k132aQuestComplete(h.rt, p, hodTwilightKey) {
			return nil
		}
		switch {
		case current == 0:
			variant = hodVStart
		case current < hodStageQueenLeft:
			variant = hodVQueen
		case current < hodStageToGorge:
			variant = hodVAfterQueen
		case current < hodStageBasement:
			variant = hodVAfterQueenAg
		default:
			return nil
		}
	case npcID == hodItzlaNPC || npcID == hodItzlaRobedNPC:
		variant = h.selectItzlaVariant(p, ctx.NPC)
	case npcID == hodBartenderNPC:
		if current >= hodStageToGorge && current < hodStageWoke {
			variant = hodVBartender
		}
	case npcID == hodShopkeeperNPC:
		switch {
		case current == hodStageToShop:
			variant = hodVShop
		case current >= hodStageShopAgreed && current < hodStageItzlaLeft:
			variant = hodVShopAgain
		}
	case npcID == hodJanusNPC:
		variant = h.selectJanusVariant(p)
	case npcID == hodFidesNPC:
		switch {
		case current < hodStageInitiated:
		case current == hodStageInitiated:
			variant = hodVFidesEarly
		case current == hodStageThoughts:
			variant = hodVFides
		default:
			variant = hodVFidesAgain
		}
	case npcID == hodServiusNPC && current == hodStageBanished:
		variant = hodVServius
	default:
		for i, recruit := range hodRecruitNPCs {
			if npcID == recruit {
				variant = []string{hodVFelius, hodVCaritta, hodVSergius, hodVNova}[i]
			}
		}
		if variant == "" {
			for _, guard := range hodRuinsGuards {
				if npcID == guard && current >= hodStageBelow && current < hodStageRuins {
					variant = hodVRuinsGuard
				}
			}
		}
		if variant == "" {
			variant = h.tower.selectVariant(p, npcID)
		}
		if variant == "" {
			variant = h.ruins.selectVariant(p, npcID)
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(hodPage, variant)
}

func (h *heartOfDarkness) resumeWindbreaker(current int) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		heardReasons := current == hodStageReasons
		checkpoint := hodLineRecognize
		if heardReasons {
			checkpoint = hodLineReasons
		}
		for index, step := range steps {
			if step.HasPlayer && step.PlayerText == checkpoint {
				if heardReasons {
					return steps[index+1:]
				}
				return steps[index:]
			}
		}
		return hodAfter(hodStepSleep)(steps)
	}
}

// The Teomat/lobby/temple Itzla ids are absent from the
// dialogue index, so name routing would play the generic
// page and miss this quest's line hooks.
func (h *heartOfDarkness) talkToItzla(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	npcID := event.NpcID
	if npcID != hodItzlaTeomatNPC && npcID != hodItzlaNPC && npcID != hodItzlaRobedNPC {
		return false
	}
	p := event.Player
	if npcID != hodItzlaTeomatNPC && h.stage(p) == 0 {
		return false
	}
	choice := h.selectVariant(&plugins.NpcDialogueContext{Player: p, NPC: event.NPC, NpcID: npcID})
	if choice == nil {
		return false
	}
	event.Handled = true
	if choice.Variant == hodVBed {
		h.playSelect(p, npcID, choice.Variant, event.NPC, h.resumeWindbreaker(h.stage(p)))
	} else {
		h.play(p, npcID, choice.Variant, event.NPC)
	}
	return true
}

func (h *heartOfDarkness) selectItzlaVariant(p *game.Player, npc *game.NPC) string {
	current := h.stage(p)
	if variant := h.tower.selectVariant(p, hodItzlaNPC); variant != "" {
		return variant
	}
	switch {
	case current < hodStageWoke:
		return ""
	case current < hodStageToShop:
		return hodVBed
	case current < hodStageItzlaLeft:
		if current == hodStageShopAgreed {
			return hodVReport
		}
		return hodVPubItzla
	case current == hodStageItzlaLeft:
		return hodVTower
	case current == hodStageTower:
		return hodVTowerAgain
	case current == hodStageMingled:
		return hodVReportAugur
	case current < hodStageYielded:
		return ""
	case current == hodStageYielded:
		return hodVItzlaLobby
	case current == hodStageRobes:
		return hodVItzlaRobes
	case current == hodStageRobed:
		return hodVItzlaRobed
	case current == hodStageInitiated:
		return hodVItzlaTemple
	case current == hodStageThoughts:
		return hodVItzlaTempleAg
	case current == hodStageBelow:
		return hodVItzlaBelow
	}
	return h.ruins.selectVariant(p, hodItzlaNPC)
}

func (h *heartOfDarkness) selectJanusVariant(p *game.Player) string {
	current := h.stage(p)
	switch {
	case current < hodStageCalled:
		return ""
	case current == hodStageCalled:
		return hodVJanus
	case current < hodStageYielded:
		if current == hodStageTrials {
			return hodVJanusAgain
		}
		return hodVJanusRestart
	case current == hodStageYielded:
		return hodVJanusLobby
	case current == hodStageRobes:
		return hodVJanusLobbyAg
	}
	return hodVJanusRobed
}

func hodIsQuestPages(pages []game.TranscriptPageRef) bool {
	for _, page := range pages {
		if page.Page == hodPage {
			return true
		}
	}
	return false
}

func (h *heartOfDarkness) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	onPage := false
	for _, page := range event.Pages {
		if page.Page == hodPage {
			onPage = true
		}
	}
	if !onPage {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "PeHbKF":
		return p81Answer(!h.meetsRequirements(p))
	case "Ulgxje":
		return p81Answer(h.meetsRequirements(p))
	case "MYC58N":
		return p81Answer(p81Attr(p, hodFlagsAttr)&hodFlagRentAsked == 0)
	case "mIUNoa":
		return p81Answer(p81Attr(p, hodFlagsAttr)&hodFlagRentAsked != 0)
	case "pJ0LFe":
		return p81Answer(!p81Has(p, hodCoinsItem, hodRobeFee))
	case "J075SG", "B4AnfO", "IouwJx", "JSXbIW":
		return p81Answer(h.follower(p) != nil || h.stage(p) >= hodStageCalled)
	case "pIohia", "suZuGU", "Cwnadj", "AObNnk":
		return p81Answer(h.follower(p) == nil && h.stage(p) < hodStageCalled)
	case "KHOHrE":
		return p81Answer(!k132aQuestComplete(h.rt, p, hodPerilousKey))
	case "MlylVV":
		return p81Answer(k132aQuestComplete(h.rt, p, hodPerilousKey))
	}
	if answer := h.tower.answerCondition(p, event.StepID); answer != nil {
		return answer
	}
	return h.ruins.answerCondition(p, event.StepID)
}

// --- dialogue events ---

func (h *heartOfDarkness) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != hodStartHook ||
		h.stage(event.Player) != 0 || !h.meetsRequirements(event.Player) {
		return
	}
	p := event.Player
	p.SetAttribute(hodStageVersionAttr, hodStageVersion)
	p.SetAttribute(hodRecruitsAttr, 0)
	h.tower.reset(p)
	h.ruins.reset(p)
	h.quest.SetStage(p, hodStageStarted)
	h.syncSideVarbits(p, nil)
	p.SendMessage("You've started a new quest: <col=081190>The Heart of Darkness</col>")
}

func (h *heartOfDarkness) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !hodIsQuestPages(event.Pages) {
		return
	}
	p, npcID := event.Player, event.NPCID
	text := hodStepText(event.Step)
	if text == "" {
		text = event.Text
	}
	at := func(line string, minStage, maxStage int, action func(), after bool) {
		if text != line {
			return
		}
		if after {
			previous := event.After
			event.After = func() {
				if previous != nil {
					previous()
				}
				if now := h.stage(p); now >= minStage && now <= maxStage {
					action()
				}
			}
		} else {
			previous := event.Before
			event.Before = func() {
				if previous != nil {
					previous()
				}
				if now := h.stage(p); now >= minStage && now <= maxStage {
					action()
				}
			}
		}
	}
	at(hodLinePlan, hodStageStarted, hodStageStarted, func() { h.advance(p, hodStagePlan) }, false)
	at(hodLineQueenArrive, hodStagePlan, hodStagePlan, func() { h.beginQueen(p) }, true)
	at(hodLineToGorge, hodStageQueenLeft, hodStageQueenLeft, func() { h.advance(p, hodStageToGorge) }, false)
	at(hodLineBasement, hodStageToGorge, hodStageToGorge, func() { h.basementAsked(p) }, false)
	at(hodLineBasementAg, hodStageToGorge, hodStageToGorge, func() { h.basementAsked(p) }, false)
	at(hodLineReasons, hodStageWoke, hodStageWoke, func() { h.advance(p, hodStageReasons) }, false)
	at(hodLineToShop, hodStageReasons, hodStageReasons, func() { h.advance(p, hodStageToShop) }, true)
	at(hodLineShopAgreed, hodStageToShop, hodStageToShop, func() { h.advance(p, hodStageShopAgreed) }, false)
	at(hodLineTower, hodStageItzlaLeft, hodStageItzlaLeft, func() { h.advance(p, hodStageTower) }, true)
	for index, line := range hodLineRecruits {
		if text == line && hodRecruitNPCs[index] == npcID {
			idx := index
			at(line, hodStageTower, hodStageMingled, func() { h.recruitTalked(p, idx) }, false)
		}
	}
	at(hodLineCalled, hodStageMingled, hodStageMingled, func() {
		h.advance(p, hodStageCalled)
		var atLoc *game.Location
		if event.NPC != nil {
			loc := event.NPC.Location()
			atLoc = &loc
		}
		h.startFollowing(p, atLoc)
	}, false)
	if npcID == hodJanusNPC {
		at(hodLineTrials, hodStageCalled, hodStageCalled, func() { h.advance(p, hodStageTrials) }, false)
	}
	at(hodLineRobes, hodStageYielded, hodStageYielded, func() { h.advance(p, hodStageRobes) }, false)
	at(hodLineThoughts, hodStageInitiated, hodStageInitiated, func() { h.advance(p, hodStageThoughts) }, false)
	if npcID == hodFidesNPC {
		at(hodLineBelow, hodStageThoughts, hodStageThoughts, func() { h.advance(p, hodStageBelow) }, false)
	}
	at(hodLineComplete, hodStageBanished, hodStageBanished, func() {
		h.quest.Complete(p, CompleteOptions{})
	}, true)
	h.tower.handleLine(event, text)
	h.ruins.handleLine(event, text)
}

func (h *heartOfDarkness) basementAsked(p *game.Player) {
	p.SetAttribute(hodFlagsAttr, p81Attr(p, hodFlagsAttr)|hodFlagRentAsked)
	h.advance(p, hodStageBasement)
}

func (h *heartOfDarkness) recruitTalked(p *game.Player, index int) {
	bits := h.recruitBits(p) | (1 << index)
	p.SetAttribute(hodRecruitsAttr, bits)
	if bits == 0b1111 {
		h.advance(p, hodStageMingled)
	}
	h.syncSideVarbits(p, nil)
}

func (h *heartOfDarkness) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !hodIsQuestPages(event.Pages) {
		return
	}
	p := event.Player
	switch event.StepID {
	case hodStepQueenBegins:
		event.Handled = true
	case hodStepQueenEnds:
		event.Handled, event.End = true, true
		h.endQueen(p)
	case hodStepPay:
		event.Handled = true
		if !p81Has(p, hodCoinsItem, hodRobeFee) || h.stage(p) != hodStageBasement {
			event.End = true
			return
		}
		p81Delete(p, hodCoinsItem, hodRobeFee)
		h.advance(p, hodStagePaid)
		event.Box = &game.NpcDialogueBox{Items: []int{hodCoinsBoxItem}}
	case hodStepSleep:
		event.Handled, event.End = true, true
		h.sleep(p)
	case hodStepDeparts:
		event.Handled, event.End = true, true
		h.itzlaDeparts(p)
	case hodStepRobes, hodStepRobesRecl:
		event.Handled, event.End = true, true
		h.takeRobes(p, event.StepID == hodStepRobes)
	case hodStepMetzliWalks, hodStepTwinsWalk:
		event.Handled, event.End = true, true
		h.initiationCue(p, event.StepID)
	case "hod-slept", "hod-departed":
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Statement: true}
	case "hod-robes", "hod-robes-held":
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{hodRobeItems[0], hodRobeItems[1]}}
		if event.StepID == "hod-robes-held" {
			event.End = true
		}
	default:
		h.tower.handleAction(event)
		h.ruins.handleAction(event)
	}
}

// --- the Queen's visit ---

func hodTile(x, y, z int) SourceTile { return SourceTile{X: x, Y: y, Z: z} }
func hodFace(x, y int) *SourceTile {
	tile := SourceTile{X: x, Y: y}
	return &tile
}

func (h *heartOfDarkness) beginQueen(p *game.Player) {
	if h.scenes.Get(p) != nil {
		return
	}
	h.scenes.Hold(p)
	h.scenes.Fade(p, true)
	h.scenes.Controls(p, true, true)
	h.scenes.Later(p, 2, func() {
		scene := h.scenes.Open(p, "queen",
			[]SceneBounds{{MinX: 1425, MaxX: 1465, MinY: 3160, MaxY: 3200, Z: 0}},
			SceneRules{}, OpenOptions{})
		h.scenes.Controls(p, true, true)
		p81Move(p, game.Location{X: 1440, Y: 3184, Z: 0})
		h.scenes.Face(p, hodTile(1440, 3183, 0))
		h.scenes.Actor(scene, hodKualtiNPCs[0], hodTile(1439, 3178, 0), hodFace(1441, 3178))
		h.scenes.Actor(scene, hodKualtiNPCs[1], hodTile(1440, 3173, 0), hodFace(1440, 3175))
		h.scenes.Actor(scene, hodKualtiNPCs[2], hodTile(1442, 3173, 0), hodFace(1442, 3175))
		h.scenes.Actor(scene, hodQueenNPC, hodTile(1441, 3174, 0), hodFace(1441, 3176))
		h.scenes.Actor(scene, hodKualtiNPCs[3], hodTile(1442, 3178, 0), hodFace(1440, 3178))
		itzla := h.scenes.Actor(scene, hodItzlaQueenNPC, hodTile(1441, 3183, 0), hodFace(1441, 3181))
		h.cast[p] = &hodSceneState{itzla: itzla}
		h.scenes.Later(scene, 1, func() {
			h.scenes.Camera(p, CameraTile{X: 1434, Y: 3171, Height: 740},
				CameraTile{X: 1437, Y: 3173, Height: 739}, DefaultCameraRates)
		})
		h.scenes.Later(scene, 2, func() {
			h.scenes.Fade(p, false)
			if itzla != nil && itzla.MovementQueue() != nil {
				itzla.MovementQueue().AddSteps(game.Location{X: 1441, Y: 3176, Z: 0})
			}
		})
		h.scenes.Later(scene, 10, func() {
			h.playSelect(p, hodItzlaTeomatNPC, hodVQueen, nil, hodAfter(hodStepQueenBegins))
		})
	})
}

func (h *heartOfDarkness) endQueen(p *game.Player) {
	scene := h.scenes.Get(p)
	h.advance(p, hodStageQueenLeft)
	h.scenes.Hold(p)
	h.scenes.Fade(p, true)
	if cast := h.cast[p]; cast != nil && cast.itzla != nil && cast.itzla.MovementQueue() != nil {
		cast.itzla.MovementQueue().AddSteps(game.Location{X: 1441, Y: 3177, Z: 0})
	}
	key := any(p)
	if scene != nil {
		key = scene
	}
	h.scenes.Later(key, 3, func() {
		h.scenes.End(p, false)
		p81Move(p, game.Location{X: 1453, Y: 3173, Z: 0})
		h.scenes.Face(p, hodTile(1454, 3173, 0))
		h.scenes.Controls(p, true, true)
		h.scenes.Later(p, 2, func() { h.scenes.Fade(p, false) })
		h.scenes.Later(p, 4, func() {
			h.scenes.Controls(p, false, false)
			h.scenes.CloseFade(p)
			h.play(p, hodItzlaTeomatNPC, hodVAfterQueen, nil)
		})
	})
}

// --- the Windbreaker and the shopkeeper ---

func (h *heartOfDarkness) restInBed(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		(event.ObjectID != hodBedLoc && event.ObjectID != hodBedMultiLoc) {
		return false
	}
	event.Handled = true
	if h.stage(event.Player) != hodStagePaid {
		return true
	}
	h.play(event.Player, hodItzlaNPC, hodVBed, nil)
	return true
}

// As captured: statement and fade out, Itzla in the room
// four ticks on, then the fade back.
func (h *heartOfDarkness) sleep(p *game.Player) {
	text := "You lie down on the bed and quickly fall asleep."
	hodHeldStatement(p, text)
	h.scenes.Fade(p, true)
	h.scenes.Controls(p, true, false)
	h.scenes.Later(p, 4, func() { h.advance(p, hodStageWoke) })
	h.scenes.Later(p, 6, func() {
		h.scenes.Fade(p, false)
		h.scenes.Controls(p, false, false)
		h.playSelect(p, hodItzlaNPC, hodVBed, nil, func(steps []definition.DialogueStep) []definition.DialogueStep {
			return append([]definition.DialogueStep{
				{Type: "message", Text: text, HasText: true, ID: "hod-slept"},
			}, hodAfter(hodStepSleep)(steps)...)
		})
	})
	h.scenes.Later(p, 8, func() { h.scenes.CloseFade(p) })
}

// "Itzla departs.": fade out, he's at the tower three
// ticks on, and the fade back.
func (h *heartOfDarkness) itzlaDeparts(p *game.Player) {
	text := "Itzla departs."
	hodHeldStatement(p, text)
	h.scenes.Fade(p, true)
	h.scenes.Controls(p, true, false)
	h.scenes.Later(p, 3, func() { h.advance(p, hodStageItzlaLeft) })
	h.scenes.Later(p, 4, func() {
		h.scenes.Fade(p, false)
		h.scenes.Controls(p, false, false)
		h.playSelect(p, hodItzlaNPC, hodVReport, nil, func([]definition.DialogueStep) []definition.DialogueStep {
			return []definition.DialogueStep{
				{Type: "message", Text: text, HasText: true, ID: "hod-departed"},
			}
		})
	})
	h.scenes.Later(p, 7, func() { h.scenes.CloseFade(p) })
}

// --- the tower lobby and the robes ---

func (h *heartOfDarkness) climbTower(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != hodTowerStairs {
		return false
	}
	p, current := event.Player, h.stage(event.Player)
	// The upper floors exist only as the trial scene; the
	// generic climb must never take this staircase.
	event.Handled = true
	if current < hodStageTrials {
		h.play(p, hodJanusNPC, hodVJanusStairs, nil)
		return true
	}
	if current >= hodStageYielded {
		if current >= hodStageBanished {
			h.play(p, hodJanusNPC, hodVTowerAgainDn, nil)
		} else {
			h.play(p, hodJanusNPC, hodVStairsDone, nil)
		}
		return true
	}
	h.stopFollowing(p)
	h.tower.climb(p)
	return true
}

func (h *heartOfDarkness) claimClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	event := &plugins.ObjectInteractionEvent{
		Player: request.Player, Object: request.Object,
		ObjectID: request.ObjectID, ClickType: request.ClickType,
	}
	if request.Object != nil {
		event.Location = request.Object.Location()
	}
	if h.climbTower(event) || h.descendRuins(event) || h.tower.stairs(event) {
		request.Handled = true
	}
}

func (h *heartOfDarkness) wearsRobes(p *game.Player) bool {
	for _, id := range hodRobeItems {
		worn := false
		for _, item := range p.Equipment().Items() {
			if item.ID() == id {
				worn = true
			}
		}
		if !worn {
			return false
		}
	}
	return true
}

func (h *heartOfDarkness) missingRobes(p *game.Player) []int {
	worn := map[int]bool{}
	for _, item := range p.Equipment().Items() {
		worn[item.ID()] = true
	}
	var missing []int
	for _, id := range hodRobeItems {
		if !worn[id] && !p81Has(p, id, 1) {
			missing = append(missing, id)
		}
	}
	return missing
}

func (h *heartOfDarkness) openRobesChest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != hodRobesChestLoc {
		return false
	}
	p, current := event.Player, h.stage(event.Player)
	event.Handled = true
	switch {
	case current < hodStageRobes:
		h.play(p, hodJanusNPC, hodVJanusChest, nil)
	case len(h.missingRobes(p)) == 0:
		h.play(p, hodJanusNPC, hodVChestEmpty, nil)
	case p81FreeSlots(p) < len(h.missingRobes(p)):
		h.play(p, hodJanusNPC, hodVChestFull, nil)
	default:
		p.PerformAnimation(536, 0)
		variant := hodVChestReclaim
		if current == hodStageRobes {
			variant = hodVChest
		}
		h.scenes.Later(p, 1, func() { h.play(p, hodJanusNPC, variant, nil) })
	}
	return true
}

// The robes: the box, a fade while Itzla changes, the
// robes and the box again.
func (h *heartOfDarkness) takeRobes(p *game.Player, first bool) {
	text := "You search the chest and find some cultist robes."
	if first {
		text = "You search the chest and find some cultist robes for yourself and Itzla. Itzla puts his on."
	}
	give := func() {
		for _, id := range h.missingRobes(p) {
			p81Give(p, id, 1)
		}
	}
	box := func(id string) func([]definition.DialogueStep) []definition.DialogueStep {
		return func([]definition.DialogueStep) []definition.DialogueStep {
			return []definition.DialogueStep{
				{Type: "message", Text: text, HasText: true, ID: id},
			}
		}
	}
	if !first || h.stage(p) != hodStageRobes {
		give()
		h.playSelect(p, hodJanusNPC, hodVChestReclaim, nil, box("hod-robes"))
		return
	}
	h.playSelect(p, hodJanusNPC, hodVChest, nil, box("hod-robes-held"))
	h.scenes.Fade(p, true)
	h.scenes.Later(p, 3, func() {
		give()
		h.advance(p, hodStageRobed)
		h.stopFollowing(p)
		h.scenes.Fade(p, false)
		h.playSelect(p, hodJanusNPC, hodVChest, nil, box("hod-robes"))
	})
	h.scenes.Later(p, 5, func() { h.scenes.CloseFade(p) })
}

// --- the initiation ---

func (h *heartOfDarkness) talkToFides(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hodFidesNPC ||
		h.stage(event.Player) != hodStageRobed {
		return false
	}
	event.Handled = true
	if !h.wearsRobes(event.Player) {
		h.play(event.Player, hodTempleGuards[0], hodVNoRobes, nil)
		return true
	}
	h.beginInitiation(event.Player)
	return true
}

func (h *heartOfDarkness) beginInitiation(p *game.Player) {
	if h.scenes.Get(p) != nil {
		return
	}
	h.stopFollowing(p)
	h.scenes.Hold(p)
	h.scenes.Fade(p, true)
	h.scenes.Controls(p, true, true)
	h.scenes.Later(p, 2, func() {
		scene := h.scenes.Open(p, "initiation",
			[]SceneBounds{{MinX: 1672, MaxX: 1700, MinY: 3238, MaxY: 3258, Z: 0}},
			SceneRules{}, OpenOptions{})
		h.scenes.Controls(p, true, true)
		six := 6
		h.syncSideVarbits(p, &six)
		p81Move(p, game.Location{X: 1691, Y: 3248, Z: 0})
		h.scenes.Face(p, hodTile(1690, 3248, 0))
		cast := &hodSceneState{}
		guards := []struct {
			id     int
			x, y   int
			fx, fy int
			turnX  int
			turnY  int
		}{
			{hodTempleActorGuard[0], 1681, 3244, 1683, 3244, 1686, 3244},
			{hodTempleActorGuard[1], 1681, 3251, 1683, 3251, 1686, 3251},
			{hodTempleActorGuard[3], 1691, 3245, 1689, 3245, 1686, 3245},
			{hodTempleActorGuard[2], 1691, 3250, 1689, 3250, 1686, 3250},
		}
		for _, guard := range guards {
			npc := h.scenes.Actor(scene, guard.id, hodTile(guard.x, guard.y, 0), hodFace(guard.fx, guard.fy))
			cast.kneelers = append(cast.kneelers, npc)
			cast.turns = append(cast.turns, [2]int{guard.turnX, guard.turnY})
		}
		cast.sergius = h.scenes.Actor(scene, hodSergiusJoinedNPC, hodTile(1687, 3246, 0), hodFace(1685, 3246))
		cast.nova = h.scenes.Actor(scene, hodNovaJoinedNPC, hodTile(1687, 3249, 0), hodFace(1685, 3249))
		cast.fides = h.scenes.Actor(scene, hodFidesActorNPC, hodTile(1684, 3247, 0), hodFace(1686, 3247))
		cast.itzla = h.scenes.Actor(scene, hodItzlaCultistNPC, hodTile(1691, 3247, 0), hodFace(1689, 3247))
		h.cast[p] = cast
		h.scenes.Later(scene, 1, func() {
			for i, npc := range cast.kneelers {
				if npc != nil {
					h.scenes.Face(npc, hodTile(cast.turns[i][0], cast.turns[i][1], 0))
				}
			}
			h.scenes.Camera(p, CameraTile{X: 1693, Y: 3245, Height: 520},
				CameraTile{X: 1686, Y: 3247, Height: 519}, DefaultCameraRates)
		})
		h.scenes.Later(scene, 2, func() {
			h.scenes.Fade(p, false)
			if cast.itzla != nil && cast.itzla.MovementQueue() != nil {
				cast.itzla.MovementQueue().AddSteps(game.Location{X: 1687, Y: 3247, Z: 0})
			}
		})
		h.scenes.Later(scene, 7, func() { h.play(p, hodFidesNPC, hodVInitiation, nil) })
	})
}

// Metzli walks on; then Ennius and Furia, and everyone
// kneels (11554), the player too.
func (h *heartOfDarkness) initiationCue(p *game.Player, stepID string) {
	scene := h.scenes.Get(p)
	cast := h.cast[p]
	if scene == nil || cast == nil {
		return
	}
	h.scenes.Hold(p)
	walk := func(npc *game.NPC, path [][2]int) {
		if npc == nil || npc.MovementQueue() == nil {
			return
		}
		for _, tile := range path {
			npc.MovementQueue().AddSteps(game.Location{X: tile[0], Y: tile[1], Z: 0})
		}
	}
	if stepID == hodStepMetzliWalks {
		cast.metzli = h.scenes.Actor(scene, hodMetzliActorNPC, hodTile(1678, 3246, 0), hodFace(1678, 3244))
		walk(cast.fides, [][2]int{{1681, 3247}, {1681, 3249}})
		h.scenes.Later(scene, 2, func() {
			walk(cast.metzli, [][2]int{{1678, 3245}, {1681, 3245}, {1681, 3247}, {1684, 3247}})
		})
		h.scenes.Later(scene, 6, func() {
			if cast.fides != nil {
				h.scenes.Face(cast.fides, hodTile(1684, 3247, 0))
			}
		})
		h.scenes.Later(scene, 14, func() {
			h.playSelect(p, hodFidesNPC, hodVInitiation, nil, hodAfter(hodStepMetzliWalks))
		})
		return
	}
	kneel := func(npc *game.NPC, delay int) {
		if npc != nil {
			npc.PerformAnimation(11554, delay)
		}
	}
	for _, npc := range cast.kneelers {
		kneel(npc, 230)
	}
	kneel(cast.fides, 210)
	cast.furia = h.scenes.Actor(scene, hodFuriaActorNPC, hodTile(1678, 3246, 0), hodFace(1678, 3244))
	h.scenes.Later(scene, 2, func() {
		cast.ennius = h.scenes.Actor(scene, hodEnniusActorNPC, hodTile(1678, 3246, 0), hodFace(1678, 3244))
		walk(cast.furia, [][2]int{{1678, 3245}, {1681, 3245}, {1681, 3247}, {1683, 3247}, {1683, 3246}, {1684, 3246}})
	})
	h.scenes.Later(scene, 4, func() {
		walk(cast.ennius, [][2]int{{1678, 3245}, {1681, 3245}, {1681, 3247}, {1683, 3247}, {1683, 3248}, {1684, 3249}})
	})
	h.scenes.Later(scene, 14, func() { kneel(cast.sergius, 0); kneel(cast.nova, 5) })
	h.scenes.Later(scene, 16, func() { p.PerformAnimation(11554, 20) })
	h.scenes.Later(scene, 17, func() { kneel(cast.itzla, 15) })
	h.scenes.Later(scene, 18, func() {
		h.playSelect(p, hodFidesNPC, hodVInitiation, nil, hodAfter(hodStepTwinsWalk))
	})
}

// After Metzli's last line: back in the temple with
// Itzla at his place there.
func (h *heartOfDarkness) endInitiation(p *game.Player) {
	h.advance(p, hodStageInitiated)
	h.scenes.Hold(p)
	h.scenes.Fade(p, true)
	key := any(p)
	if scene := h.scenes.Get(p); scene != nil {
		key = scene
	}
	h.scenes.Later(key, 3, func() {
		h.scenes.End(p, false)
		p81Move(p, game.Location{X: 1688, Y: 3247, Z: 0})
		h.scenes.Face(p, hodTile(1687, 3248, 0))
		h.scenes.Controls(p, true, true)
		h.scenes.Later(p, 2, func() { h.scenes.Fade(p, false) })
		h.scenes.Later(p, 4, func() {
			h.scenes.Controls(p, false, false)
			h.scenes.CloseFade(p)
			h.play(p, hodItzlaRobedNPC, hodVItzlaTemple, nil)
		})
	})
}

func (h *heartOfDarkness) handleInitiationEnd(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	text := hodStepText(event.Step)
	if text == "" {
		text = event.Text
	}
	p := event.Player
	if text != hodLineInitLast || h.stage(p) != hodStageRobed {
		return
	}
	if scene := h.scenes.Get(p); scene == nil || scene.Name != "initiation" {
		return
	}
	previous := event.After
	event.After = func() {
		if previous != nil {
			previous()
		}
		h.endInitiation(p)
	}
}

// --- into Tapoyauik, and back to Fortis ---

func (h *heartOfDarkness) descendRuins(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != hodRuinsStairs {
		return false
	}
	p, current := event.Player, h.stage(event.Player)
	if current < hodStageBelow {
		return false
	}
	event.Handled = true
	if current >= hodStageBanished {
		h.play(p, hodServiusNPC, hodVRuinsAgain, nil)
		return true
	}
	if current == hodStageBelow && h.follower(p) == nil {
		h.play(p, hodRuinsGuards[0], hodVRuinsAlone, nil)
		return true
	}
	h.stopFollowing(p)
	h.ruins.enter(p)
	return true
}

func (h *heartOfDarkness) talkToServius(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hodServiusNPC ||
		h.stage(event.Player) != hodStageBanished {
		return false
	}
	event.Handled = true
	h.playSelect(event.Player, hodServiusNPC, hodVServius, event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			var captured []definition.DialogueStep
			for _, step := range steps {
				if step.HasPlayer && step.PlayerText == "What about me?" {
					break
				}
				if step.Type == "condition" {
					filtered := step
					filtered.Steps = nil
					for _, part := range step.Steps {
						if part.Type != "end" {
							filtered.Steps = append(filtered.Steps, part)
						}
					}
					step = filtered
				}
				captured = append(captured, step)
			}
			line := func(text string) definition.DialogueStep {
				return definition.DialogueStep{Type: "line", Speaker: "Servius, Teokan of Ralos",
					HasSpeaker: true, Text: text, HasText: true}
			}
			player := func(text string) definition.DialogueStep {
				return definition.DialogueStep{PlayerText: text, HasPlayer: true}
			}
			return append(captured,
				line("I would suggest you make yourself scarce. The Queen will not take kindly to this development. I would hate for you to face her fire, my child."),
				player("But I want to help."),
				line("And help you will. I will ensure you are involved in whatever plans are made for dealing with this cult, but for now, you should leave this to me."),
				player("Okay, thank you, Servius."),
				line(hodLineComplete),
			)
		})
	return true
}

func (h *heartOfDarkness) sceneEnded(p *game.Player, scene *Scene, logout bool) {
	delete(h.cast, p)
	if !logout || scene == nil {
		return
	}
	switch scene.Name {
	case "queen":
		p81Move(p, game.Location{X: 1453, Y: 3173, Z: 0})
	case "initiation":
		p81Move(p, game.Location{X: 1688, Y: 3247, Z: 0})
	}
}

// --- journal, reward and saves ---

var hodJournal = []struct {
	minimum int
	lines   []string
}{
	{hodStageBanished, []string{"Amoxliatl banished me from Tapoyauik after the cult took Itzla.", "", "I should tell <col=800000>Servius</col> at the Sunrise Palace."}},
	{hodStageFight, []string{"Metzli, Ennius and Furia took Itzla and left me to Amoxliatl.", "", "I must defeat <col=800000>Amoxliatl</col>."}},
	{hodStageDoorOpen, []string{"The statues melted the ice on the door.", "", "I should go through it with <col=800000>Itzla</col>."}},
	{hodStageChasm, []string{"The nagua knocked Itzla across a chasm.", "", "I should find a way through the ruins to him."}},
	{hodStageRuins, []string{"Fides sent us into Tapoyauik to clear the blockage.", "", "I should mine the <col=800000>rocks</col> with a pickaxe from the barrel."}},
	{hodStageThoughts, []string{"I should speak to <col=800000>Forebearer Fides</col> about our duties."}},
	{hodStageInitiated, []string{"The Augur is Metzli, and she names Ennius and Furia gods reborn.", "", "I should speak to <col=800000>Itzla</col>."}},
	{hodStageRobed, []string{"I should wear the robes and speak to <col=800000>Forebearer Fides</col>", "in the Twilight Temple."}},
	{hodStageRobes, []string{"I should take the robes from the <col=800000>chest</col> in the tower lobby."}},
	{hodStageYielded, []string{"We passed the trials.", "", "I should speak to <col=800000>Forebearer Janus</col> in the lobby."}},
	{hodStageTrial4, []string{"The fourth trial: I must defeat <col=800000>Itzla</col>."}},
	{hodStageTraitor, []string{"I found the traitor.", "", "I should speak to <col=800000>Forebearer Janus</col> about the final trial."}},
	{hodStageTrial3, []string{"The third trial: I must find the traitor among the four acolytes."}},
	{hodStageSurvived, []string{"We survived the second trial.", "", "I should speak to <col=800000>Forebearer Janus</col>."}},
	{hodStageTrial2, []string{"The second trial: we must survive the Emissaries' fighters."}},
	{hodStagePassphrase, []string{"I spoke the passphrase.", "", "I should speak to <col=800000>Forebearer Janus</col> about the next trial."}},
	{hodStageTrial1, []string{"The first trial: I must find the passphrase and tell Janus."}},
	{hodStageCalled, []string{"Forebearer Janus is ready for us.", "", "I should climb the tower's stairs."}},
	{hodStageMingled, []string{"One of the recruits spoke of a new leader, the Augur.", "", "I should tell <col=800000>Itzla</col>."}},
	{hodStageTower, []string{"I should speak to the other <col=800000>recruits</col> at the Tower of Ascension."}},
	{hodStageItzlaLeft, []string{"Itzla went ahead to the Twilight Temple.", "", "I should meet him at the <col=800000>Tower of Ascension</col>."}},
	{hodStageShopAgreed, []string{"The shopkeeper will send word to the Emissaries.", "", "I should tell <col=800000>Itzla</col> at the Windbreaker."}},
	{hodStageToShop, []string{"I should pose as a recruit to the <col=800000>shopkeeper</col> in Quetzacalli Gorge."}},
	{hodStageWoke, []string{"Itzla himself was the contact.", "", "I should speak to <col=800000>Itzla</col>."}},
	{hodStagePaid, []string{"I rented the room at the Windbreaker.", "", "I should rest in the <col=800000>bed</col>."}},
	{hodStageToGorge, []string{"I should ask to rent the basement room at the <col=800000>Windbreaker</col>", "in Quetzacalli Gorge."}},
	{hodStageStarted, []string{"Itzla wants to infiltrate the Twilight Emissaries.", "", "I should speak to <col=800000>Prince Itzla</col> at the Teomat."}},
}

func (h *heartOfDarkness) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= hodStageComplete {
		return []string{
			"<str>Itzla and I joined the Twilight Emissaries, found Metzli leading</str>",
			"<str>them and lost Itzla to them in Tapoyauik.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	for _, entry := range hodJournal {
		if stage >= entry.minimum {
			return entry.lines
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Prince Itzla</col> at the Teomat.",
		"",
		"I need 55 Mining, 48 Thieving, 48 Slayer and 46 Agility, and to have",
		"completed Twilight's Promise.",
	}
}

// Saves from the old plugin used other stage numbers;
// map them once.
func (h *heartOfDarkness) migrate(p *game.Player) {
	if p81Attr(p, hodStageVersionAttr) == hodStageVersion {
		return
	}
	p.SetAttribute(hodStageVersionAttr, hodStageVersion)
	old := h.stage(p)
	if old <= 0 {
		return
	}
	mapped, ok := map[int]int{
		2: hodStageStarted, 4: hodStageQueenLeft, 6: hodStageWoke, 8: hodStageShopAgreed,
		10: hodStageItzlaLeft, 12: hodStageTower, 14: hodStageMingled,
		16: hodStageTrials, 18: hodStageTrials, 20: hodStageTrials, 22: hodStageTrials, 24: hodStageTrials,
		26: hodStagePassphrase, 28: hodStagePassphrase, 30: hodStagePassphrase,
		32: hodStageSurvived, 34: hodStageSurvived, 36: hodStageSurvived,
		38: hodStageTraitor, 40: hodStageTraitor, 42: hodStageYielded, 44: hodStageYielded,
		46: hodStageRobes, 48: hodStageRobed, 50: hodStageInitiated, 52: hodStageBelow,
		54: hodStageRuins, 56: hodStageChasm, 58: hodStageChasm, 60: hodStageLevers,
		62: hodStageDoorOpen, 64: hodStageBanished, 66: hodStageBanished,
	}[old]
	if !ok {
		mapped = old
	}
	if mapped != old {
		h.quest.SetStage(p, mapped)
	}
	if mapped >= hodStageMingled {
		p.SetAttribute(hodRecruitsAttr, 0b1111)
	}
}

func (h *heartOfDarkness) handleBootstrap(payload any) {
	p := bootstrapPlayer(payload)
	if p == nil || p.IsPlayerBot() {
		return
	}
	h.migrate(p)
	h.syncSideVarbits(p, nil)
	h.ruins.resume(p)
}

func (h *heartOfDarkness) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		h.rt.refreshQuestList(event.Player, false)
	}
}

func (h *heartOfDarkness) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	h.stopFollowing(p)
	h.scenes.End(p, true)
	h.scenes.Cancel(p)
	h.tower.logout(p)
	h.ruins.logout(p)
}

func (h *heartOfDarkness) handleProcess(event *plugins.PlayerProcessEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if stage := h.stage(event.Player); stage >= hodStageCalled && stage < hodStageMined {
		h.tickFollower(event.Player)
	}
}

func registerTheHeartOfDarkness(rt *runtime, api *plugins.Api) *heartOfDarkness {
	h := &heartOfDarkness{
		rt: rt, api: api,
		followers: map[*game.Player]*game.NPC{},
		cast:      map[*game.Player]*hodSceneState{},
	}
	h.scenes = NewQuestScenes(api, SceneOptions{OnEnd: h.sceneEnded})
	h.tower = newHodTower(h)
	h.ruins = newHodRuins(h)
	api.PersistAttribute(hodStageVersionAttr, 0)
	api.PersistAttribute(hodRecruitsAttr, 0)
	api.PersistAttribute(hodFlagsAttr, 0)
	h.quest = rt.registerQuest(api, QuestDef{
		Key: "the_heart_of_darkness", Name: hodPage,
		VarpID: hodVarp, HasVarp: true,
		VarbitID: hodVarbitStage, HasVarbit: true,
		StartedValue: intPtr(hodStageStarted), CompletionValue: intPtr(hodStageComplete),
		QuestPoints:  2,
		ScrollItemID: intPtr(hodRobeItems[1]),
		OtherRewards: []string{"Access to Tapoyauik", "8,000 Mining XP", "8,000 Thieving XP",
			"8,000 Slayer XP", "8,000 Agility XP"},
		BuildJournal: h.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			for _, skill := range []int{game.SkillMining, game.SkillThieving, game.SkillSlayer, game.SkillAgility} {
				p.Skills().AddExperiences(skill, 8000)
			}
		},
	})
	api.OnNpcDialogueVariant(h.selectVariant)
	api.OnNpcDialogueCondition(h.answerCondition)
	api.OnCustomEvent("heart-of-darkness:requirements", h.answerRequirements)
	api.OnCustomEvent("npc-dialogue:hook", h.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", h.handleLine)
	api.OnCustomEvent("npc-dialogue:line", h.handleInitiationEnd)
	api.OnCustomEvent("npc-dialogue:action", h.handleAction)
	api.OnCustomEvent("player:bootstrap-complete", h.handleBootstrap)
	api.OnObjectInteractionNamed("Bed", map[string]plugins.ObjectInteractionHandler{
		"Rest": h.restInBed,
	})
	api.OnCustomEvent("ladders:climb", h.claimClimb)
	api.OnObjectInteractionNamed("Staircase", map[string]plugins.ObjectInteractionHandler{
		"Climb-up": h.climbTower,
	})
	api.OnObjectInteractionNamed("Stairs", map[string]plugins.ObjectInteractionHandler{
		"Climb-down": h.descendRuins,
	})
	api.OnObjectInteractionNamed("Chest", map[string]plugins.ObjectInteractionHandler{
		"Open": func(event *plugins.ObjectInteractionEvent) bool {
			return h.openRobesChest(event) || h.tower.chest(event)
		},
	})
	api.OnNpcInteraction("Forebearer Fides", map[string]plugins.NpcInteractionHandler{
		"Talk-to": h.talkToFides,
	})
	api.OnNpcInteraction("Servius, Teokan of Ralos", map[string]plugins.NpcInteractionHandler{
		"Talk-to": h.talkToServius,
	})
	api.OnPlayerProcess(h.handleProcess)
	api.OnPlayerLogin(h.handleLogin)
	api.OnPlayerLogout(h.handleLogout)
	h.tower.register()
	h.ruins.register()
	api.OnNpcInteraction("Prince Itzla Arkan", map[string]plugins.NpcInteractionHandler{
		"Talk-to": h.talkToItzla,
	})
	return h
}
