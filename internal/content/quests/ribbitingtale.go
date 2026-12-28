package quests

import (
	"reflect"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Ribbiting Tale of a Lily Pad Labour Dispute
// (members), ported from RibbitingTale.Quest.js (971
// lines). The words come from the quest's transcript
// page; this supplies the NPC variant selector for
// Marcellus, the blue frogs (Gary/Sue), the yellow frogs
// (Dave/Jane) and Cuthbert, the prose-condition answers
// for the bed/chest searches, the object interactions
// (orange tree, lily pad, bed, chest, dung, the axe on
// the logs), the Cuthbert fight and the completion.
//
// Stage varbit 9844 "frog_quest" (varp 4152, bits 0-6):
// 0 not started, 2 sent to the frogs, 4 frogs met, 6
// Marcellus wants a leader, 8 election planned, 10 chop
// the orange tree, 12 tree chopped (pad sabotagable), 14
// sabotaged, 15 hop-off cutscene, 16 Sue's terms, 18
// Marcellus wants proof, 20 steal something, 22
// bed/chest/dung phase, 24 chest unlocked, 26 plushy
// planted (fight Cuthbert), 28 Cuthbert defeated, 30
// Marcellus accepts, 32 complete. The cache multilocs on
// 9844 drive the lily pad / orange tree / bed / dung
// transforms.
//
// Requirements: 15 Woodcutting and Children of the Sun.
//
// Rewards: 1 Quest point, 2,000 Woodcutting XP and
// access to the new hardwood Farming patch (varbit 9845
// "frog_quest_patch_unlocked", gated through
// farming:can-use-patch).
//
// Packet evidence: RSProx capture 1695, ticks 8893-9360.
// The hop-off uses its camera, actor positions, fades and
// pauses; the chest uses the cache's native five-letter
// combination interface.
//
// Gaps (fail-closed / approximated, named):
//   - NPC exactMove has no Go seam: the hop-off frogs
//     play their hop animation and sounds and land on the
//     captured tile, without the glide cycles.
//   - The farming patch gate reads the unexported
//     farming request through reflection on its exported
//     fields; an unrecognised payload leaves the patch
//     usable (farming's own default).

const (
	ribPage        = "The Ribbiting Tale of a Lily Pad Labour Dispute"
	ribStartHook   = "quest:the-ribbiting-tale-of-a-lily-pad-labour-dispute:start"
	ribQuestKey    = "the_ribbiting_tale_of_a_lily_pad_labour_dispute"
	ribVarp        = 4152
	ribVarbit      = 9844
	ribVarbitPatch = 9845

	ribStageStarted       = 2
	ribStageFrogs         = 4
	ribStageLeader        = 6
	ribStageElection      = 8
	ribStageTree          = 10
	ribStageSabotaged     = 12
	ribStageDemocracyDone = 14
	ribStageHopOff        = 15
	ribStageTerms         = 16
	ribStageProof         = 18
	ribStageBlame         = 20
	ribStageSteal         = 22
	ribStageChest         = 24
	ribStagePlanted       = 26
	ribStageCuthbertDead  = 28
	ribStageAccepted      = 30
	ribStageComplete      = 32

	ribWoodcuttingReq = 15

	ribMarcellusNPC    = 12935
	ribMarcellus2NPC   = 12936
	ribCutsceneMarcNPC = 13401
	ribJaneNPC         = 12951
	ribCuthbertCombat  = 12957 // CUTHBERT_LORD_OF_DREAD
	ribSueNPC          = 12947

	ribLoveLetter = 28986
	ribPlushy     = 28987
	ribBronzeAxe  = 1351

	ribLilyPadMulti    = 50891
	ribLilyPad         = 50892
	ribOrangeTreeMulti = 52977
	ribOrangeTree      = 50888
	ribBedMulti        = 52978
	ribBed             = 50893
	ribDungMulti       = 52979
	ribDung            = 50898
	ribChestObj        = 50895
	ribLogsObj         = 5581

	ribPatchAttr        = "ribbiting-tale:patch-unlocked"
	ribHardwoodPatchID  = 50692
	ribLegacyChestAttr  = "quest.ribbiting-tale.chest-unlocked"
	ribStageVersionAttr = "ribbiting-tale:stage-version"

	ribChestInterface = 809
	ribChestCodeRow   = 3511
	ribNaliaCode      = 334490 // captured resume_p_countdialog value for NALIA
	ribHopVariant     = "democracy-at-work-watching-the-frog-hop-off"
	ribTermsVariant   = "peace-talks-talking-to-gary-or-sue"
)

var (
	ribMarcellusIDs = map[int]bool{ribMarcellusNPC: true, ribMarcellus2NPC: true}
	ribBlueFrogIDs  = map[int]bool{
		12938: true, 12946: true, // unnamed-at-first Gary/Sue
		13402: true, 13404: true, // cache per-player Gary/Sue parents
		12939: true, 12940: true, // GARY, GARY_2
		12947: true, 12948: true, // SUE, SUE_2
	}
	ribYellowFrogIDs = map[int]bool{
		13403: true, 13405: true, // cache Dave/Jane parents
		12943: true, 12944: true, // DAVE_2, DAVE_3
		12951: true, 12952: true, // JANE, JANE_2
	}
	ribCuthbertIDs = map[int]bool{12955: true, 12956: true, 13406: true}
	ribJaneIDs     = map[int]bool{12951: true, 12952: true, 13405: true}
	ribAxeIDs      = []int{1351, 1349, 1353, 1361, 1355, 1357, 1359, 6739, 13241, 20011, 23673, 28217}
	ribHeads       = map[string]int{
		"Marcellus": 13401, "Gary": 13402, "Dave": 13403,
		"Sue": 13404, "Jane": 13405, "Cuthbert": 13406,
	}
	ribLoveLetterLines = []string{
		"My dearest Nalia,",
		"As I gaze into the night sky, the stars shine like diamonds, reminding me of your " +
			"radiant beauty. Over the years, my love for you has only grown. It matures like a " +
			"fine cheese, developing a scent that is truly unforgettable. I pray to Ralos that we " +
			"will soon be united, and I also pray that this letter is not mysteriously lost like " +
			"the last 28 I sent.",
		"Forever yours, Marcellus",
	}
)

func ribOwnedNPC(npcID int) bool {
	return ribMarcellusIDs[npcID] || ribBlueFrogIDs[npcID] || ribYellowFrogIDs[npcID] ||
		ribCuthbertIDs[npcID] || npcID == ribCutsceneMarcNPC || npcID == ribCuthbertCombat
}

type ribHopActor struct {
	key          string
	id, x, y     int
	faceX, faceY int
}

var ribHopActors = []ribHopActor{
	{"sue", 12948, 1694, 2982, 1692, 2982},
	{"cuthbert", 12956, 1694, 2983, 1692, 2983},
	{"gary", 12940, 1696, 2982, 1694, 2982},
	{"jane", 12952, 1692, 2988, 1690, 2986},
	{"dave", 12944, 1693, 2986, 1691, 2984},
	{"frog", 12960, 1694, 2988, 1692, 2986},
	{"capybara-a", 12958, 1700, 2981, 1691, 2983},
	{"capybara-b", 12959, 1699, 2979, 1691, 2983},
	{"capybara-c", 12958, 1696, 2986, 1694, 2984},
}

type ribScene struct {
	scene    *Scene
	returnTo game.Location
	actors   map[string]*game.NPC
}

type ribbitingTale struct {
	rt            *runtime
	api           *plugins.Api
	quest         *Quest
	scenes        *QuestScenes
	hop           map[*game.Player]*ribScene
	pendingChest  map[*game.Player]game.Location
	actions       map[*game.Player]bool
	acceptedStart map[*game.Player]bool
	cuthbert      map[*game.Player]*game.NPC
}

func ribHeld(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

func ribWearingAxe(p *game.Player) bool {
	if p.Equipment() == nil {
		return false
	}
	worn := p.Equipment().ItemAt(game.WeaponSlot).ID()
	for _, id := range ribAxeIDs {
		if worn == id {
			return true
		}
	}
	return false
}

func ribHasAxe(p *game.Player) bool {
	for _, id := range ribAxeIDs {
		if ribHeld(p, id) {
			return true
		}
	}
	return ribWearingAxe(p)
}

func (r *ribbitingTale) meetsRequirements(p *game.Player) bool {
	if p.Skills().MaxLevel(game.SkillWoodcutting) < ribWoodcuttingReq {
		return false
	}
	request := &game.QuestStateRequest{Player: p, Key: "children_of_the_sun"}
	r.api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

// advance moves the stage without ever regressing.
func (r *ribbitingTale) advance(p *game.Player, stage int) {
	if r.quest.GetStage(p) < stage {
		r.quest.SetStage(p, stage)
	}
}

func (r *ribbitingTale) later(p *game.Player, ticks int, fn func()) {
	r.rt.p81Later(&struct{}{}, ticks, fn)
}

func (r *ribbitingTale) controls(p *game.Player, active bool) {
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(active)
	}
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(active)
	}
	if sender := p81SenderOf(p); sender != nil {
		busy, minimap := 0, 0
		if active {
			busy, minimap = 1, 2
		}
		sender.SendVarbit(12393, busy)
		sender.SendVarbit(6719, minimap)
	}
}

func ribFreeze(p *game.Player) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewActionDialogue(0, game.DialogueActionFunc(func() {
				game.SendStatementDialogue(p, "", false)
			}))))
	}
}

func ribStatement(p *game.Player, text string) {
	game.SendStatementDialogue(p, text, true)
}

// ---- hop-off scene ----

func (r *ribbitingTale) cleanScene(p *game.Player, returnPlayer bool) {
	hop := r.hop[p]
	if hop == nil {
		return
	}
	delete(r.hop, p)
	scene := hop.scene
	r.controls(p, false)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(12393, 0)
	}
	r.scenes.CloseFade(p)
	if scene != nil {
		r.scenes.End(p, false)
		if returnPlayer {
			p81Move(p, hop.returnTo)
		}
	}
}

func (r *ribbitingTale) playHop(p *game.Player, anchor string) {
	if anchor == "" {
		r.rt.startTranscript(p, ribMarcellusNPC, ribPage, ribHopVariant, nil)
		return
	}
	r.rt.startTranscriptSelect(p, ribMarcellusNPC, ribPage, ribHopVariant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for i, step := range steps {
				if step.ID == anchor {
					return steps[i+1:]
				}
			}
			return steps
		})
}

func (r *ribbitingTale) beginHop(p *game.Player) {
	if r.hop[p] != nil {
		return
	}
	hop := &ribScene{returnTo: p.Location(), actors: map[string]*game.NPC{}}
	r.hop[p] = hop
	r.controls(p, true)
	ribFreeze(p)
	r.scenes.Fade(p, true)
	r.later(p, 2, func() {
		if r.hop[p] != hop {
			return
		}
		hop.scene = r.scenes.Open(p, "hop-off",
			[]SceneBounds{{MinX: 1664, MaxX: 1727, MinY: 2944, MaxY: 3007, Z: 0}},
			SceneRules{
				CanAttack: func(attacker, target game.AreaActor, method any) *bool {
					return p81Answer(false)
				},
			}, OpenOptions{})
		p81Move(p, game.Location{X: 1696, Y: 2983, Z: 0})
		for _, actor := range ribHopActors {
			face := SourceTile{X: actor.faceX, Y: actor.faceY, Z: 0}
			if npc := r.scenes.Actor(hop.scene, actor.id,
				SourceTile{X: actor.x, Y: actor.y, Z: 0}, &face); npc != nil {
				hop.actors[actor.key] = npc
			}
		}
	})
	r.later(p, 3, func() {
		r.scenes.Camera(p, CameraTile{X: 1685, Y: 2989, Height: 550},
			CameraTile{X: 1697, Y: 2981, Height: 350}, DefaultCameraRates)
	})
	r.later(p, 4, func() { r.scenes.Fade(p, false) })
	r.later(p, 6, func() { r.playHop(p, "") })
}

func (r *ribbitingTale) frogHop(p *game.Player, stepID string, cuthbert bool) {
	hop := r.hop[p]
	if hop == nil {
		return
	}
	ribFreeze(p)
	r.later(p, 1, func() {
		key, y, delay, animation := "sue", 2982, 7, 10957
		if cuthbert {
			key, y, delay, animation = "cuthbert", 2983, 13, 1797
		}
		if npc := hop.actors[key]; npc != nil {
			animDelay := 0
			if cuthbert {
				animDelay = 6
			}
			npc.PerformAnimation(animation, animDelay)
			// exactMove has no Go seam: land on the captured
			// tile (see the file-header gap note).
			npc.SetLocation(game.Location{X: 1692, Y: y, Z: 0})
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSoundEffect(2461, 1, delay, 1)
			sender.SendSoundEffect(842, 1, delay, 1)
			if cuthbert {
				sender.SendGraphic(68, 20, 0, 1692, 2983, 0)
				sender.SendSoundEffect(2496, 1, 20, 1)
			}
		}
	})
	if cuthbert {
		r.later(p, 2, func() {
			if npc := hop.actors["cuthbert"]; npc != nil {
				r.scenes.RemoveActor(hop.scene, npc)
				delete(hop.actors, "cuthbert")
			}
			r.scenes.Loc(hop.scene, SceneLoc{
				ID: 29733, Tile: SourceTile{X: 1692, Y: 2983, Z: 0}, Type: 10, Face: 0,
			}, nil)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendSoundEffect(843, 1, 0, 1)
			}
		})
	}
	delay := 3
	if cuthbert {
		delay = 7
	}
	r.later(p, delay, func() { r.playHop(p, stepID) })
}

func (r *ribbitingTale) finishHop(p *game.Player) {
	hop := r.hop[p]
	if hop == nil {
		return
	}
	r.advance(p, ribStageTerms)
	ribFreeze(p)
	r.scenes.Fade(p, true)
	r.later(p, 2, func() {
		scene := hop.scene
		hop.scene = nil
		if scene != nil {
			r.scenes.End(p, false)
			p81Move(p, hop.returnTo)
		}
	})
	r.later(p, 4, func() { r.scenes.Fade(p, false) })
	r.later(p, 6, func() {
		r.cleanScene(p, true)
		r.rt.startTranscript(p, ribSueNPC, ribPage, ribTermsVariant, nil)
	})
}

// ---- Cuthbert, Lord of Dread ----

func (r *ribbitingTale) spawnCuthbert(p *game.Player) {
	if r.cuthbert[p] != nil {
		return
	}
	npc := p81SpawnOwner(r.api, ribCuthbertCombat, game.Location{X: 1688, Y: 2977, Z: 0}, p)
	if npc != nil {
		r.cuthbert[p] = npc
		npc.ForceChat("You! Prepare to face the Lord of Dread!")
		npc.GetCombat().Attack(&p.Mobile)
	}
}

func (r *ribbitingTale) removeCuthbert(p *game.Player) {
	if npc := r.cuthbert[p]; npc != nil {
		delete(r.cuthbert, p)
		r.api.RemoveNpc(npc)
	}
}

// ensureCuthbert respawns on login, covering a logout
// (or death) mid-fight while the fight is pending.
func (r *ribbitingTale) ensureCuthbert(p *game.Player) {
	stage := r.quest.GetStage(p)
	if stage < ribStagePlanted || stage >= ribStageCuthbertDead {
		r.removeCuthbert(p)
		return
	}
	r.removeCuthbert(p)
	r.spawnCuthbert(p)
}

func (r *ribbitingTale) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event.NpcID != ribCuthbertCombat {
		return
	}
	var owner *game.Player
	if event.Killer != nil && r.cuthbert[event.Killer] == event.NPC {
		owner = event.Killer
	} else if event.NPC != nil {
		owner = event.NPC.Owner()
	}
	if owner == nil {
		return
	}
	delete(r.cuthbert, owner)
	stage := r.quest.GetStage(owner)
	if stage >= ribStagePlanted && stage < ribStageCuthbertDead {
		r.quest.SetStage(owner, ribStageCuthbertDead)
	}
}

func (r *ribbitingTale) resetRunState(p *game.Player) {
	p.SetAttribute(ribStageVersionAttr, 1)
	r.removeCuthbert(p)
}

// ---- variant selection ----

func (r *ribbitingTale) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID == 0 {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	switch {
	case ribMarcellusIDs[npcID] || npcID == ribCutsceneMarcNPC:
		return plugins.DialogueVariant(r.marcellusVariant(p))
	case ribBlueFrogIDs[npcID]:
		return plugins.DialogueVariant(r.blueFrogVariant(p))
	case ribYellowFrogIDs[npcID]:
		return plugins.DialogueVariant(r.yellowFrogVariant(p, npcID))
	case ribCuthbertIDs[npcID]:
		return plugins.DialogueVariant(r.cuthbertVariant(p))
	}
	return nil
}

func (r *ribbitingTale) marcellusVariant(p *game.Player) string {
	stage := r.quest.GetStage(p)
	switch {
	case stage <= 0:
		if r.meetsRequirements(p) {
			return "crazy-frogs-talking-to-marcellus"
		}
		return "crazy-frogs-talking-to-marcellus-without-the-requirements-to-start"
	case stage <= ribStageStarted:
		return "crazy-frogs-talking-to-marcellus-talking-to-marcellus-again"
	case stage <= ribStageFrogs:
		return "crazy-frogs-talking-to-marcellus-after-talking-to-gary-and-sue"
	case stage <= ribStageHopOff:
		return "crazy-frogs-talking-to-marcellus-after-talking-to-gary-and-sue-talking-to-marcellus-again"
	case stage <= ribStageTerms:
		return "peace-talks-talking-to-marcellus-after-talking-to-gary-and-sue"
	case stage <= ribStageSteal:
		return "peace-talks-talking-to-marcellus-after-talking-to-gary-and-sue-talking-to-marcellus-again"
	case stage < ribStageCuthbertDead:
		return "peace-talks-talking-to-dave-jane-or-marcellus-before-defeating-cuthbert"
	case stage <= ribStageCuthbertDead:
		return "peace-talks-telling-marcellus-of-the-evidence"
	case stage <= ribStageAccepted:
		return "peace-talks-telling-marcellus-of-the-evidence-talking-to-marcellus-again"
	default:
		return "post-quest-dialogue-talking-to-marcellus"
	}
}

func (r *ribbitingTale) blueFrogVariant(p *game.Player) string {
	stage := r.quest.GetStage(p)
	switch {
	case stage <= ribStageStarted:
		return "crazy-frogs-talking-to-the-blue-frogs"
	case stage <= ribStageFrogs:
		return "crazy-frogs-talking-to-the-blue-frogs-talking-to-gary-or-sue-again"
	case stage <= ribStageLeader:
		return "democracy-at-work-talking-to-gary-or-sue"
	case stage <= ribStageSabotaged:
		return "democracy-at-work-talking-to-gary-or-sue-talking-to-gary-or-sue-again"
	case stage <= ribStageDemocracyDone:
		return "democracy-at-work-talking-to-gary-or-sue-after-sabotaging-the-lily-pad"
	case stage <= ribStageHopOff:
		return ribHopVariant
	case stage <= ribStageTerms:
		return ribTermsVariant
	case stage <= ribStageProof:
		return "peace-talks-talking-to-gary-or-sue-talking-to-gary-or-sue-again"
	case stage <= ribStageBlame:
		return "peace-talks-talking-to-gary-or-sue-2"
	case stage < ribStagePlanted:
		if ribHeld(p, ribPlushy) {
			return "peace-talks-talking-to-gary-or-sue-with-the-plushy"
		}
		return "peace-talks-talking-to-gary-or-sue-talking-to-gary-or-sue-again-2"
	case stage < ribStageCuthbertDead:
		return "peace-talks-talking-to-gary-or-sue-before-defeating-cuthbert"
	case stage <= ribStageCuthbertDead:
		return "peace-talks-talking-to-gary-or-sue-after-defeating-cuthbert"
	case stage <= ribStageAccepted:
		return "peace-talks-talking-to-gary-or-sue-after-marcellus-accepts-the-terms"
	default:
		return "post-quest-dialogue-talking-to-gary-or-sue"
	}
}

func (r *ribbitingTale) yellowFrogVariant(p *game.Player, npcID int) string {
	stage := r.quest.GetStage(p)
	switch {
	case stage <= ribStageFrogs:
		return "crazy-frogs-talking-to-the-blue-frogs-talking-to-dave-or-jane"
	case stage <= ribStageElection:
		return "democracy-at-work-talking-to-dave-or-jane"
	case stage < ribStageSabotaged:
		return "democracy-at-work-talking-to-dave-or-jane-again"
	case stage <= ribStageDemocracyDone:
		if ribJaneIDs[npcID] {
			return "democracy-at-work-after-chopping-down-the-orange-tree"
		}
		return "democracy-at-work-after-chopping-down-the-orange-tree-talking-to-dave-or-jane-after-chopping-down-the-orange-tree"
	case stage <= ribStageBlame:
		return "peace-talks-talking-to-gary-or-sue-talking-to-dave-or-jane-after-the-hop-off"
	case stage < ribStagePlanted:
		return "peace-talks-talking-to-dave-or-jane"
	case stage < ribStageCuthbertDead:
		return "peace-talks-talking-to-dave-jane-or-marcellus-before-defeating-cuthbert"
	case stage < ribStageComplete:
		return "peace-talks-talking-to-dave-or-jane"
	default:
		return "post-quest-dialogue-talking-to-dave-or-jane"
	}
}

func (r *ribbitingTale) cuthbertVariant(p *game.Player) string {
	if r.quest.GetStage(p) < ribStageLeader {
		return "crazy-frogs-talking-to-the-blue-frogs-talking-to-cuthbert"
	}
	return "democracy-at-work-talking-to-cuthbert"
}

// ---- conditions and dialogue side effects ----

// answerCondition: the bed/chest prose conditions.
func (r *ribbitingTale) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !event.HasStepID || !ribOwnedNPC(event.NpcID) {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "GN3nQt": // already holding the love letter
		return p81Answer(ribHeld(p, ribLoveLetter))
	case "WUQXah", "_ZWnSn", "H_pAp7": // no inventory space
		return p81Answer(p81FreeSlots(p) == 0)
	case "17ktkp": // already has the plushy
		return p81Answer(ribHeld(p, ribPlushy))
	}
	return nil
}

func (r *ribbitingTale) handleMessage(p *game.Player, stepID string) {
	switch stepID {
	case "vEJVh9": // searched the bed and found a love letter
		if !ribHeld(p, ribLoveLetter) {
			p81Give(p, ribLoveLetter, 1)
		}
	case "5F55jc", "yJRrAJ": // unlocked/opened the chest and found a plushy
		if !ribHeld(p, ribPlushy) {
			p81Give(p, ribPlushy, 1)
		}
	case "dYtaJi": // sabotaged the lily pad
	case "6_EtxY": // placed the plushy in the dung
		if ribHeld(p, ribPlushy) {
			p81Delete(p, ribPlushy, 1)
		}
		r.advance(p, ribStagePlanted)
		r.spawnCuthbert(p)
	}
}

func (r *ribbitingTale) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" || !ribOwnedNPC(event.NPCID) {
		return
	}
	p := event.Player
	if event.Kind == "message" {
		r.handleMessage(p, event.StepID)
		return
	}
	switch event.StepID {
	case "En6MC0":
		event.Handled = true
	case "l-aVfO", "cmWjC-":
		event.Handled = true
		r.frogHop(p, event.StepID, event.StepID == "cmWjC-")
	case "OnL648":
		event.Handled = true
		r.finishHop(p)
	case "vUhq-Q": // Marcellus checks the dung behind the recorded fade.
		event.Handled = true
		ribFreeze(p)
		r.scenes.Fade(p, true)
		stepID := event.StepID
		r.later(p, 4, func() { r.scenes.Fade(p, false) })
		r.later(p, 6, func() {
			r.rt.startTranscriptSelect(p, ribMarcellusNPC, ribPage,
				"peace-talks-telling-marcellus-of-the-evidence", nil,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					for i, step := range steps {
						if step.ID == stepID {
							return steps[i+1:]
						}
					}
					return steps
				})
		})
		r.later(p, 8, func() { r.scenes.CloseFade(p) })
	}
}

// handleDialogueLine: stage changes carried by the final
// line of the wiki conversations.
func (r *ribbitingTale) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !ribOwnedNPC(event.NPCID) {
		return
	}
	p := event.Player
	text := event.Text
	if hop := r.hop[p]; hop != nil {
		if speaker := hop.actors[strings.ToLower(event.Step.Speaker)]; speaker != nil {
			id := speaker.ID
			event.SpeakerID = &id
		} else if head, ok := ribHeads[event.Step.Speaker]; ok {
			event.SpeakerID = &head
		}
	} else if head, ok := ribHeads[event.Step.Speaker]; ok {
		event.SpeakerID = &head
	}
	stage := r.quest.GetStage(p)
	before := func(action func()) {
		previous := event.Before
		event.Before = func() {
			if previous != nil {
				previous()
			}
			action()
		}
	}
	after := func(action func()) {
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			action()
		}
	}
	if strings.Contains(text, "Please feel free to use my farming patch") {
		before(func() {
			p.SetAttribute(ribPatchAttr, true)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(ribVarbitPatch, 1)
			}
		})
	}
	switch {
	case ribBlueFrogIDs[event.NPCID]:
		switch {
		case stage == ribStageStarted && strings.Contains(text, "Okay, I'll be back shortly"):
			before(func() { r.advance(p, ribStageFrogs) })
		case stage == ribStageLeader && strings.Contains(text, "I'm off to sabotage a lily pad"):
			before(func() { r.advance(p, ribStageElection) })
		case stage == ribStageDemocracyDone && strings.Contains(text, "Let's!"):
			after(func() { r.beginHop(p) })
		case stage == ribStageTerms && strings.Contains(text, "I'll take these terms to him"):
			before(func() { r.advance(p, ribStageProof) })
		case stage == ribStageBlame && text == "Fine.":
			before(func() { r.advance(p, ribStageSteal) })
		case stage == ribStageAccepted && strings.Contains(text, "true hero"):
			after(func() {
				if !r.quest.IsComplete(p) {
					r.quest.Complete(p, CompleteOptions{})
				}
			})
		}
	case ribMarcellusIDs[event.NPCID] || event.NPCID == ribCutsceneMarcNPC:
		switch {
		case stage == 0 && strings.HasPrefix(text, "Okay then... Well provided"):
			before(func() {
				if !r.acceptedStart[p] || !r.meetsRequirements(p) {
					return
				}
				delete(r.acceptedStart, p)
				r.quest.SetStage(p, ribStageStarted)
				p.SendMessage("You've started a new quest: <col=081190>" + ribPage + "</col>")
			})
		case stage == ribStageFrogs && strings.Contains(text, "I'll go and ask them about their leader"):
			before(func() { r.advance(p, ribStageLeader) })
		case stage == ribStageProof && strings.Contains(text, "Fine, I'll find this proof"):
			before(func() { r.advance(p, ribStageBlame) })
		case stage == ribStageCuthbertDead && strings.Contains(text, "Tell them we have a deal"):
			before(func() { r.advance(p, ribStageAccepted) })
		}
	case ribYellowFrogIDs[event.NPCID]:
		if stage == ribStageElection && text == "Hmm..." {
			before(func() { r.advance(p, ribStageTree) })
		}
	}
}

func (r *ribbitingTale) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != ribStartHook {
		return
	}
	if !ribMarcellusIDs[event.NPCID] && event.NPCID != ribCutsceneMarcNPC {
		return
	}
	p := event.Player
	if r.quest.GetStage(p) != 0 || !r.meetsRequirements(p) {
		return
	}
	r.resetRunState(p)
	r.acceptedStart[p] = true
}

// ---- items ----

func (r *ribbitingTale) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Handled || event.ItemID != ribLoveLetter {
		return
	}
	if event.Option != "" {
		if event.Option != "Read" {
			return
		}
	} else if event.ClickType != 1 {
		return
	}
	event.Handled = true
	// shortcut: the capture skips reading this letter;
	// verify its native layout when captured.
	for _, line := range ribLoveLetterLines {
		event.Player.SendMessage(line)
	}
}

// ---- objects ----

func (r *ribbitingTale) handleLilyPad(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	stage := r.quest.GetStage(p)
	if stage < ribStageElection || stage > ribStageSabotaged {
		return false
	}
	if stage < ribStageSabotaged {
		r.rt.startTranscript(p, ribJaneNPC, ribPage, "democracy-at-work-attempting-to-sabotage-the-lily-pad", nil)
		return true
	}
	if r.hop[p] != nil || r.actions[p] {
		return true
	}
	r.actions[p] = true
	p.PerformAnimation(827, 0)
	r.controls(p, true)
	game.SendStatementDialogue(p,
		"You pick up a small stone from the shore and throw it at the lily pad. It leaves a barely noticeable hole in it.", false)
	r.later(p, 1, func() {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSoundEffect(2708, 1, 20, 1)
		}
	})
	r.later(p, 2, func() { p.PerformAnimation(385, 0) })
	r.later(p, 4, func() {
		delete(r.actions, p)
		r.advance(p, ribStageDemocracyDone)
		r.controls(p, false)
		r.rt.startTranscript(p, ribMarcellusNPC, ribPage, "democracy-at-work-sabotaging-the-lily-pad", nil)
	})
	return true
}

func (r *ribbitingTale) handleOrangeTree(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if r.quest.GetStage(p) != ribStageTree {
		return false
	}
	if !ribHasAxe(p) {
		p.SendMessage("You need an axe to chop this tree.")
		return true
	}
	if r.actions[p] {
		return true
	}
	r.actions[p] = true
	r.controls(p, true)
	p.PerformAnimation(879, 0)
	r.later(p, 4, func() {
		delete(r.actions, p)
		p.PerformAnimation(-1, 0)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSoundEffect(2734, 1, 0, 1)
		}
		r.advance(p, ribStageSabotaged)
		r.controls(p, false)
		r.rt.startTranscript(p, ribJaneNPC, ribPage, "democracy-at-work-after-chopping-down-the-orange-tree", nil)
	})
	return true
}

func (r *ribbitingTale) handleBed(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	stage := r.quest.GetStage(p)
	if stage < ribStageSteal || stage > ribStagePlanted {
		return false
	}
	r.rt.startTranscript(p, ribMarcellusNPC, ribPage, "peace-talks-searching-marcellus-bed", nil)
	return true
}

type ribSender interface {
	SendInterface(id int)
	SendInterfaceRemoval()
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendObject(id, x, y, z, typ, face int)
	SendVarbit(id, value int)
}

func ribSenderOf(p *game.Player) ribSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(ribSender)
	return sender
}

func (r *ribbitingTale) handleChest(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	stage := r.quest.GetStage(p)
	if stage < ribStageSteal {
		return false
	}
	if stage >= ribStagePlanted {
		r.rt.startTranscript(p, ribMarcellusNPC, ribPage, "peace-talks-opening-the-chest-after-planting-the-evidence", nil)
		return true
	}
	if stage >= ribStageChest {
		r.rt.startTranscript(p, ribMarcellusNPC, ribPage, "peace-talks-opening-the-chest-after-unlocking-it", nil)
		return true
	}
	if sender := ribSenderOf(p); sender != nil {
		sender.SendInterface(ribChestInterface)
		sender.SendInterfaceScriptWithArgs(6963,
			game.ClientScriptInt((ribChestInterface<<16)|1),
			game.ClientScriptInt((ribChestInterface<<16)|4),
			game.ClientScriptInt(5),
			game.ClientScriptInt(ribChestCodeRow),
			game.ClientScriptInt(1),
			game.ClientScriptInt(-1))
	}
	r.pendingChest[p] = p.Location()
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(code int) { r.unlockChest(p, code) },
	})
	return true
}

func (r *ribbitingTale) unlockChest(p *game.Player, code int) {
	origin, ok := r.pendingChest[p]
	delete(r.pendingChest, p)
	if !ok || r.quest.GetStage(p) != ribStageSteal || !p.Location().IsWithinDistance(origin, 1) {
		return
	}
	sender := ribSenderOf(p)
	if sender != nil {
		sender.SendInterfaceRemoval()
	}
	if code != ribNaliaCode {
		p.SendMessage("The combination doesn't seem to work.")
		return
	}
	if p81FreeSlots(p) == 0 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	r.advance(p, ribStageChest)
	p.PerformAnimation(536, 10)
	if sender != nil {
		sender.SendSoundEffect(2419, 1, 0, 1)
		sender.SendSoundEffect(52, 1, 10, 1)
	}
	r.later(p, 1, func() {
		r.rt.startTranscript(p, ribMarcellusNPC, ribPage, "peace-talks-unlocking-marcellus-chest", nil)
		if s := ribSenderOf(p); s != nil {
			s.SendObject(50896, 1676, 2974, 0, 10, 1)
			s.SendSoundEffect(51, 1, 45, 1)
		}
	})
	r.later(p, 3, func() {
		if s := ribSenderOf(p); s != nil {
			s.SendObject(ribChestObj, 1676, 2974, 0, 10, 1)
		}
	})
}

func (r *ribbitingTale) handleDung(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	stage := r.quest.GetStage(p)
	if stage < ribStageSteal || stage > ribStageChest {
		return false
	}
	if ribHeld(p, ribPlushy) {
		p.PerformAnimation(827, 0)
		r.controls(p, true)
		r.later(p, 1, func() {
			r.controls(p, false)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendSoundEffect(2285, 1, 0, 1)
			}
			r.rt.startTranscript(p, ribCuthbertCombat, ribPage, "peace-talks-planting-the-plushy", nil)
		})
		return true
	}
	if ribHeld(p, ribLoveLetter) {
		r.rt.startTranscript(p, ribCuthbertCombat, ribPage, "peace-talks-attempting-to-plant-the-letter", nil)
		return true
	}
	r.rt.startTranscript(p, ribCuthbertCombat, ribPage, "peace-talks-planting-without-evidence", nil)
	return true
}

// handleLogs: the quest's own "Logs" at the Locus Oasis;
// the id is also scenery elsewhere.
func (r *ribbitingTale) handleLogs(event *plugins.ObjectInteractionEvent) bool {
	loc := event.Location
	if loc.X != 1683 || loc.Y != 2975 || loc.Z != 0 {
		return false
	}
	p := event.Player
	if ribHeld(p, ribBronzeAxe) || ribWearingAxe(p) {
		return true
	}
	if p81FreeSlots(p) == 0 {
		p.SendMessage("You need some free inventory space to take the axe.")
		return true
	}
	p81Give(p, ribBronzeAxe, 1)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSoundEffect(2733, 1, 0, 1)
	}
	ribStatement(p, "You take a bronze axe from the logs.")
	return true
}

// ---- login ----

func (r *ribbitingTale) markStageVersion(payload any) {
	event, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if key, _ := event["key"].(string); key == ribQuestKey {
		if p, _ := event["player"].(*game.Player); p != nil {
			p.SetAttribute(ribStageVersionAttr, 1)
		}
	}
}

func (r *ribbitingTale) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if p81Attr(p, ribStageVersionAttr) != 1 {
		stage := r.quest.GetStage(p)
		migrated := stage
		switch {
		case stage >= 24:
			migrated = min(ribStageComplete, stage+2)
		case stage == ribStageSteal && p.GetAttribute(ribLegacyChestAttr) == true:
			migrated = ribStageChest
		case stage == ribStageHopOff:
			migrated = ribStageDemocracyDone
		}
		if migrated != stage {
			r.quest.SetStage(p, migrated)
		}
		p.SetAttribute(ribStageVersionAttr, 1)
		p.SetAttribute(ribLegacyChestAttr, false)
	}
	// Saves completed before the reward wrote the patch
	// flag still own the patch.
	if r.quest.IsComplete(p) && p.GetAttribute(ribPatchAttr) != true {
		p.SetAttribute(ribPatchAttr, true)
	}
	if sender := p81SenderOf(p); sender != nil {
		value := 0
		if p.GetAttribute(ribPatchAttr) == true {
			value = 1
		}
		sender.SendVarbit(ribVarbitPatch, value)
	}
	r.rt.refreshQuestList(p, false)
	r.ensureCuthbert(p)
}

func (r *ribbitingTale) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	r.cleanScene(p, false)
	delete(r.pendingChest, p)
	delete(r.actions, p)
	delete(r.acceptedStart, p)
	r.controls(p, false)
	r.removeCuthbert(p)
}

// ---- journal ----

func (r *ribbitingTale) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ribStageComplete:
		return []string{
			"<str>I helped Marcellus and the frogs of the Locus Oasis make peace,</str>",
			"<str>and earned access to a new hardwood Farming patch.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ribStageAccepted:
		return []string{
			"Marcellus accepted the frogs' peace terms.",
			"I should let <col=800000>Sue and Gary</col> know.",
		}
	case stage >= ribStageCuthbertDead:
		return []string{
			"I defeated Cuthbert, Lord of Dread.",
			"I should tell <col=800000>Marcellus</col> about the plushy in the dung.",
		}
	case stage >= ribStagePlanted:
		return []string{
			"I planted the plushy in the capybara dung, and Cuthbert attacked me.",
			"I must defeat <col=800000>Cuthbert, Lord of Dread</col>.",
		}
	case stage >= ribStageSteal:
		return []string{
			"Sue and Gary suggested planting something of Marcellus' on the flies.",
			"I should search <col=800000>Marcellus' bed and chest</col> in his house for",
			"something to steal, then plant it in the <col=800000>capybara dung</col>.",
		}
	case stage >= ribStageBlame:
		return []string{
			"Marcellus wants proof that the flies are a threat.",
			"I should ask <col=800000>Sue and Gary</col> for suggestions.",
		}
	case stage >= ribStageProof:
		return []string{
			"Sue gave me her peace terms: the frogs deal with the flies in return",
			"for oranges. <col=800000>Marcellus</col> wants proof first.",
		}
	case stage >= ribStageTerms:
		return []string{
			"Cuthbert sank during the hop-off and Sue won the election.",
			"Sue gave me peace terms to take to <col=800000>Marcellus</col>.",
		}
	case stage >= ribStageDemocracyDone:
		return []string{
			"The lily pad is sabotaged.",
			"I should let <col=800000>Sue and Gary</col> know so the election can begin.",
		}
	case stage >= ribStageSabotaged:
		return []string{
			"The orange tree is down.",
			"Now I can sabotage the <col=800000>lily pad</col> unnoticed.",
		}
	case stage >= ribStageTree:
		return []string{
			"The frogs will hold an election, but Cuthbert will start a war if he wins.",
			"I need to sabotage his lily pad; I should chop the",
			"<col=800000>orange tree</col> by Dave and Jane to distract them.",
		}
	case stage >= ribStageElection:
		return []string{
			"Sue and Gary want me to sabotage Cuthbert's lily pad before the",
			"election, without Dave and Jane seeing me.",
		}
	case stage >= ribStageLeader:
		return []string{
			"Marcellus will only negotiate with the frogs' leader.",
			"I should ask the frogs if they have one.",
		}
	case stage >= ribStageFrogs:
		return []string{
			"The frogs can talk, and they are on strike rather than plotting",
			"against humanity. They agreed to peace talks; I should return",
			"to <col=800000>Marcellus</col>.",
		}
	case stage >= ribStageStarted:
		return []string{
			"Marcellus at the Locus Oasis believes the frogs are planning to",
			"overthrow humanity. I agreed to investigate them.",
		}
	default:
		return []string{
			"I can start this quest by talking to <col=800000>Marcellus</col> at the",
			"<col=800000>Locus Oasis</col> south of Civitas illa Fortis.",
			"",
			"I need level 15 Woodcutting and to have completed Children of the Sun.",
		}
	}
}

// canUsePatch gates the hardwood patch. Farming's request
// type is unexported; its fields are read/set through
// reflection (see the file-header gap note).
func (r *ribbitingTale) canUsePatch(payload any) {
	value := reflect.ValueOf(payload)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return
	}
	elem := value.Elem()
	playerField := elem.FieldByName("Player")
	patchField := elem.FieldByName("Patch")
	allowField := elem.FieldByName("Allow")
	if !playerField.IsValid() || !patchField.IsValid() || !allowField.IsValid() || !allowField.CanSet() {
		return
	}
	p, _ := playerField.Interface().(*game.Player)
	if p == nil || patchField.IsNil() {
		return
	}
	patchID := patchField.Elem().FieldByName("ID")
	if !patchID.IsValid() || patchID.Int() != ribHardwoodPatchID {
		return
	}
	if p.GetAttribute(ribPatchAttr) == true {
		return
	}
	allowField.SetBool(false)
	variant := "crazy-frogs-talking-to-marcellus-without-the-requirements-to-start-interacting-with-the-hardwood-patch"
	if r.quest.IsComplete(p) {
		variant = "post-quest-dialogue-talking-to-marcellus"
	}
	r.rt.startTranscript(p, ribMarcellusNPC, ribPage, variant, nil)
}

func registerRibbitingTale(rt *runtime, api *plugins.Api) *ribbitingTale {
	r := &ribbitingTale{
		rt: rt, api: api,
		hop:           map[*game.Player]*ribScene{},
		pendingChest:  map[*game.Player]game.Location{},
		actions:       map[*game.Player]bool{},
		acceptedStart: map[*game.Player]bool{},
		cuthbert:      map[*game.Player]*game.NPC{},
	}
	r.scenes = NewQuestScenes(api, SceneOptions{})
	api.PersistAttribute(ribLegacyChestAttr, false) // read once when migrating existing saves
	api.PersistAttribute(ribPatchAttr, false)
	api.PersistAttribute(ribStageVersionAttr, 0)
	r.quest = rt.registerQuest(api, QuestDef{
		Key:             ribQuestKey,
		Name:            ribPage,
		VarpID:          ribVarp,
		HasVarp:         true,
		VarbitID:        ribVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(ribStageStarted),
		CompletionValue: intPtr(ribStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillWoodcutting, Amount: 2000, Label: "Woodcutting"},
		},
		OtherRewards: []string{"Access to a new Hardwood Farming patch"},
		BuildJournal: r.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillWoodcutting, 2000)
			// The hardwood patch is a completion reward, not
			// a post-quest conversation unlock.
			p.SetAttribute(ribPatchAttr, true)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(ribVarbitPatch, 1)
			}
		},
	})
	api.OnCustomEvent("farming:can-use-patch", r.canUsePatch)
	api.OnCustomEvent("quest:stage-changed", r.markStageVersion)
	api.OnNpcDialogueVariant(r.selectVariant)
	api.OnNpcDialogueCondition(r.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", r.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", r.handleAction)
	api.OnCustomEvent("npc-dialogue:line", r.handleDialogueLine)
	api.OnItemAction(r.handleItemAction)
	api.OnObjectFirstClick([]int{ribLilyPadMulti, ribLilyPad}, r.handleLilyPad)
	api.OnObjectFirstClick([]int{ribOrangeTreeMulti, ribOrangeTree}, r.handleOrangeTree)
	api.OnObjectFirstClick([]int{ribBedMulti, ribBed}, r.handleBed)
	api.OnObjectFirstClick([]int{ribDungMulti, ribDung}, r.handleDung)
	api.OnObjectFirstClick([]int{ribChestObj}, r.handleChest)
	api.OnObjectFirstClick([]int{ribLogsObj}, r.handleLogs)
	api.OnNpcDeath(r.handleNpcDeath)
	api.OnPlayerLogin(r.handleLogin)
	api.OnPlayerLogout(r.handleLogout)
	return r
}
