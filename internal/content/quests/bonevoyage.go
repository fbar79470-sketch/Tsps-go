package quests

// Bone Voyage (members).
//
// The words come from the "Bone Voyage" transcript page (plus the Barge
// guard / navigator pages for the post-quest travel). This plugin supplies
// the per-stage variant selector for the curator, both sawmill operators,
// Berry, the barge crew, the bar patrons, the apothecary and the Odd Old
// Man, the prose-condition answers, the item hand-ins, the boarding spawns
// and the completion reward.
//
// Durable stages stay 1..11 so existing saves keep their meaning:
//   1 started (curator), 2 barge foreman briefed (go to the Varrock
//   sawmill), 3 sawmill proposal obtained (deliver to the Hosidius
//   guild/Berry), 4 signed agreement obtained (back to the Varrock
//   sawmill), 5 agreement delivered / supplies sent (barge foreman),
//   6 barge ready (board via the guard), 7 lead navigator met (ask at the
//   Rusty Anchor), 8 bar patrons talked (return to the navigators),
//   9 plan agreed (potion of sealegs + lucky bone charm), 10 sailing /
//   arrived at Fossil Island, 11 complete.
// Varbit 5795 "fossilquest_progress" (varp 1630 bits 0-8) carries Quest
// Helper's loadSteps values 0/5/10/11/15/20/21/22/23/25/30/35. Native
// quest DB table 0 row 11 column 19 completes at 50 (script 4024 case 11
// reads varbit 5795), so durable completion maps to native 50 while the
// durable stage stays 11.
//
// Requirements (OSRS Wiki): The Dig Site and 100 Kudos. The Dig Site is
// asked through the shared quest registry; Kudos is read synchronously
// from the Museum module's "museum:get-kudos" event. The start hook and
// the Curator prose branch both enforce the 100-Kudos threshold, so the
// canonical refusal transcript remains reachable at 99.
//
// Rewards per the OSRS Wiki: 1 Quest Point, access to Fossil Island and
// the Fossil island note book.
//
// Boarding and sailing:
// - The canal barge deck is the real cache level-1 deck (3355-3366,
//   3451-3455); the bank guard (spawned 8013) embarks the player and the
//   static/deck guard (7768, Disembark) takes them back off. The
//   Lead/Junior Navigators are owner-only deck spawns at 3363,3453 /
//   3361,3452.
// - The voyage copies the cache sailing template at 1808,4744 into an
//   instance and uses the real Barge controls (30569, Operate), interface
//   604, overlay 603 and varbits 5798 (progress 0-100) / 5799 (direction
//   graphic). Wind is deterministic and the numeric course/speed tuning is
//   plugin-local because no capture publishes the live rates.
// - Pandemonium is asked through the quest registry for the voyage branch.
// - The transcript has no message step for receiving the sawmill proposal,
//   so it is granted on the first "I'm here on behalf of the museum..."
//   choice at the Varrock operator; the "I lost the ..." reclaim lines
//   grant their replacement.
// - "the-cursed-voyage-talking-to-lead-navigator-again" is a wiki "same as
//   above" action; it replays the giving-potion variant from "Looks like
//   we've got everything we need to set off!".
// - The journal lines are written here (the wiki publishes none).
// - The charm/potion states live in persisted plugin attributes and are
//   mirrored to varbits 5796 "fossilquest_lucky_charm" (1 obtained,
//   2 given) and 5797 "fossilquest_potion" (1 ingredients explained,
//   2 obtained, 3 given), matching Quest Helper's loadSteps requirements.
// - Post-quest travel via the spawned guard's "Let's go to Fossil Island!"
//   still teleports to the camp shore rather than replaying the voyage.
//
// Gaps/deviations from upstream: no Go Museum module answers
// "museum:get-kudos" yet, so the Kudos gate fails closed at 0 and the
// quest cannot start until that producer lands (upstream without its
// Museum module behaves the same); the sailing instance is a square
// 5x5-chunk copy where upstream templated 5x4 chunks over 3 planes.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	bvPage      = "Bone Voyage"
	bvStartHook = "quest:bone-voyage:start"

	bvVoyageFailedAttr   = "bone-voyage:voyage-failed"
	bvVoyageFailedVar    = "the-cursed-voyage-talking-to-lead-navigator-again-if-the-player-fails-the-voyage"
	bvJuniorAfterFailVar = "the-cursed-voyage-aborting-the-voyage-talking-to-junior-navigator-after-failing-a-voyage"
	bvLeadTryAgainVar    = "the-cursed-voyage-aborting-the-voyage-talking-to-junior-navigator-after-failing-a-voyage-talking-to-the-lead-navigator-to-try-again"

	bvVarp             = 1630 // fossilquest_main
	bvVarbitProgress   = 5795
	bvVarbitCharm      = 5796
	bvVarbitPotion     = 5797
	bvVarbitSailProg   = 5798
	bvVarbitSailArrow  = 5799
	bvArrivedWireStage = 35
	bvSailingInterface = 604
	bvSailingOverlay   = 603
	bvSailingHUDUID    = (161 << 16) | 8
	bvSailingOverUID   = (161 << 16) | 1
	bvSailAbortButton  = (bvSailingInterface << 16) | 2
	bvSailIncrButton   = (bvSailingInterface << 16) | 11
	bvSailDecrButton   = (bvSailingInterface << 16) | 12
	bvSailRightButton  = (bvSailingInterface << 16) | 38
	bvSailLeftButton   = (bvSailingInterface << 16) | 39
	bvSailingWindTicks = 6
	bvSailingMaxTicks  = 240

	bvStageStarted        = 1
	bvStageForemanBriefed = 2
	bvStageProposal       = 3
	bvStageAgreement      = 4
	bvStageSuppliesSent   = 5
	bvStageForemanReady   = 6
	bvStageMetNavigator   = 7
	bvStageBarPatrons     = 8
	bvStagePlanAgreed     = 9
	bvStageSailing        = 10
	bvStageComplete       = 11

	bvCuratorNPC         = 5214
	bvBargeForemanNPC    = 1938
	bvSawmillOperatorNPC = 3101 // Varrock and Hosidius
	bvBerryNPC           = 7235
	bvApothecaryNPC      = 5036
	bvOddOldManNPC       = 1259
	bvBargeGuardSpawn    = 8013
	bvLeadNavigatorSpawn = 7761
	bvJuniorNavSpawn     = 7763
	bvJackSeagullNPC     = 1335
	bvLongbowBenNPC      = 1336
	bvAhabNPC            = 1337

	bvProposalItem  = 21528
	bvAgreementItem = 21529
	bvBoneCharmItem = 21530
	bvSealegsItem   = 21531
	bvNoteBookItem  = 21662
	bvVodkaItem     = 2015
	bvMarrentillUnf = 93

	bvWoodcuttingGuildLevel = 60

	bvCharmAttr      = "quest.bone_voyage.charm"
	bvPotionAttr     = "quest.bone_voyage.potion"
	bvApothecaryAttr = "quest.bone_voyage.apothecary"
	bvVoyageAttr     = "quest.bone_voyage.voyage"

	bvGivingPotionVariant = "the-cursed-voyage-giving-lead-navigator-the-sealegs-potion"
	bvPotionHandoverSteps = 4
)

var (
	bvStageWire = map[int]int{
		0: 0, 1: 5, 2: 10, 3: 11, 4: 15, 5: 20, 6: 21, 7: 22, 8: 23, 9: 25, 10: 30, 11: 50,
	}
	bvSailingWind      = []int{-1, 0, 1, 0, 1, -1}
	bvBargeGuards      = map[int]bool{7768: true, 8012: true, 8013: true}
	bvLeadNavigators   = map[int]bool{7761: true, 7762: true}
	bvJuniorNavigators = map[int]bool{7763: true, 7764: true}

	bvGuardTile         = game.Location{X: 3364, Y: 3446, Z: 0}
	bvBoatDeckTile      = game.Location{X: 3360, Y: 3454, Z: 1}
	bvLeadNavTile       = game.Location{X: 3363, Y: 3453, Z: 1}
	bvJuniorNavTile     = game.Location{X: 3361, Y: 3452, Z: 1}
	bvIslandArrivalTile = game.Location{X: 3720, Y: 3782, Z: 0}
	bvIslandJuniorTile  = game.Location{X: 3721, Y: 3782, Z: 0}
)

type bvVoyageState struct {
	Phase        string
	Progress     int
	Heading      int
	Throttle     int
	Ticks        int
	Wind         int
	ControlsOpen bool
}

type boneVoyageQuest struct {
	rt         *runtime
	api        *plugins.Api
	quest      *Quest
	scenes     *QuestScenes
	guards     map[*game.Player]*game.NPC
	leadNavs   map[*game.Player]*game.NPC
	juniorNavs map[*game.Player]*game.NPC
	islandJr   map[*game.Player]*game.NPC
	sailing    map[*game.Player]*bvVoyageState
}

func (b *boneVoyageQuest) charmState(p *game.Player) int      { return p81Attr(p, bvCharmAttr) }
func (b *boneVoyageQuest) potionState(p *game.Player) int     { return p81Attr(p, bvPotionAttr) }
func (b *boneVoyageQuest) apothecaryState(p *game.Player) int { return p81Attr(p, bvApothecaryAttr) }

/** Mirror the protection states to the client varbits Quest Helper keys on. */
func (b *boneVoyageQuest) syncProtectionVarbits(p *game.Player) {
	potion := 0
	switch {
	case b.potionState(p) >= 2:
		potion = 3
	case b.potionState(p) == 1:
		potion = 2
	case b.apothecaryState(p) >= 1:
		potion = 1
	}
	charm := 0
	switch {
	case b.charmState(p) >= 2:
		charm = 2
	case b.charmState(p) == 1:
		charm = 1
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(bvVarbitCharm, charm)
		sender.SendVarbit(bvVarbitPotion, potion)
	}
}

func (b *boneVoyageQuest) voyageState(p *game.Player) *bvVoyageState {
	if state := b.sailing[p]; state != nil {
		return state
	}
	raw, ok := p.GetAttribute(bvVoyageAttr).(map[string]any)
	if !ok || raw == nil {
		return nil
	}
	state := &bvVoyageState{
		Phase:    attrString(raw["phase"]),
		Progress: attrInt(raw["progress"]),
		Heading:  attrInt(raw["heading"]),
		Throttle: attrInt(raw["throttle"]),
		Ticks:    attrInt(raw["ticks"]),
		Wind:     attrInt(raw["wind"]),
	}
	if state.Phase == "" {
		return nil
	}
	return state
}

func (b *boneVoyageQuest) setVoyageState(p *game.Player, state *bvVoyageState) {
	b.sailing[p] = state
	p.SetAttribute(bvVoyageAttr, map[string]any{
		"phase": state.Phase, "progress": state.Progress, "heading": state.Heading,
		"throttle": state.Throttle, "ticks": state.Ticks, "wind": state.Wind,
	})
}

func (b *boneVoyageQuest) clearVoyageState(p *game.Player) {
	delete(b.sailing, p)
	p.SetAttribute(bvVoyageAttr, 0)
}

func attrString(value any) string {
	text, _ := value.(string)
	return text
}

func (b *boneVoyageQuest) stageWire(stage int, p *game.Player) int {
	if stage == bvStageSailing {
		if state := b.voyageState(p); state != nil && state.Phase == "arrived" {
			return bvArrivedWireStage
		}
	}
	if wire, ok := bvStageWire[stage]; ok {
		return wire
	}
	return stage
}

func (b *boneVoyageQuest) sendWireStage(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(bvVarbitProgress, b.stageWire(b.quest.GetStage(p), p))
	}
}

/** Hands an ordinary crossing to the Ferries plugin's captured trip; without it, the plain move. */
func (b *boneVoyageQuest) ferry(p *game.Player, route string, fallback game.Location) {
	request := &FerriesTravelEvent{Player: p, Route: route}
	b.api.EmitCustomEvent("ferries:travel", request)
	if !request.Handled {
		p81Move(p, fallback)
	}
}

func (b *boneVoyageQuest) openSailingScene(p *game.Player, state *bvVoyageState) {
	if b.scenes.Get(p) != nil {
		return
	}
	b.removeIslandJunior(p)
	exit := bvGuardTile
	at := SourceTile{X: 1818, Y: 4761, Z: 1}
	scene := b.scenes.Open(p, "bone-voyage-sailing",
		[]SceneBounds{{1808, 1847, 4744, 4783, 1}},
		SceneRules{}, OpenOptions{
			Instance: &SceneInstance{SourceChunkX: 226, SourceChunkY: 593, Size: 5},
			At:       &at,
			Exit:     &exit,
		})
	if scene == nil {
		return
	}
	b.scenes.Actor(scene, bvJuniorNavSpawn, SourceTile{X: 1815, Y: 4760, Z: 1}, nil)
	b.rt.p81Every(state, func() bool {
		if b.scenes.Get(p) != scene || state.Phase != "sailing" {
			return false
		}
		b.sailingTick(p, state)
		return state.Phase == "sailing"
	})
}

func (b *boneVoyageQuest) startVoyage(p *game.Player) bool {
	if b.quest.GetStage(p) != bvStagePlanAgreed {
		return false
	}
	p.SetAttribute(bvVoyageFailedAttr, false)
	b.removeCanalNavigators(p)
	state := &bvVoyageState{Phase: "sailing", Progress: 0, Heading: 0, Throttle: 1}
	b.setVoyageState(p, state)
	b.quest.SetStage(p, bvStageSailing)
	b.openSailingScene(p, state)
	return true
}

func bvSailingDirection(state *bvVoyageState) int {
	// The direction graphic is an angle in the cache script; keep it
	// monotonic with the rudder.
	return (state.Heading + 2) * 45
}

func (b *boneVoyageQuest) sendSailingVarbits(p *game.Player, state *bvVoyageState) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	progress := state.Progress
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	sender.SendVarbit(bvVarbitSailProg, progress)
	sender.SendVarbit(bvVarbitSailArrow, bvSailingDirection(state))
}

func (b *boneVoyageQuest) openControls(p *game.Player) bool {
	state := b.voyageState(p)
	if state == nil || state.Phase != "sailing" {
		return false
	}
	sender := p81SenderOf(p)
	if sender == nil {
		return false
	}
	b.sendSailingVarbits(p, state)
	sender.SendSubInterface(bvSailingHUDUID, bvSailingInterface, 1)
	sender.SendSubInterface(bvSailingOverUID, bvSailingOverlay, 1)
	state.ControlsOpen = true
	return true
}

func (b *boneVoyageQuest) closeControls(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.CloseSubInterface(bvSailingHUDUID)
		sender.CloseSubInterface(bvSailingOverUID)
	}
	if state := b.voyageState(p); state != nil {
		state.ControlsOpen = false
	}
}

func (b *boneVoyageQuest) sailingTick(p *game.Player, state *bvVoyageState) {
	if !state.ControlsOpen || state.Phase != "sailing" {
		return
	}
	state.Ticks++
	state.Wind = bvSailingWind[(state.Ticks/bvSailingWindTicks)%len(bvSailingWind)]
	offCourse := state.Heading - state.Wind
	speed := state.Throttle + 1
	gain := -2
	switch {
	case offCourse == 0:
		gain = speed + 1
	case offCourse == 1 || offCourse == -1:
		gain = speed
	}
	state.Progress += gain
	if state.Progress < 0 {
		state.Progress = 0
	}
	if state.Progress > 100 {
		state.Progress = 100
	}
	b.sendSailingVarbits(p, state)
	if state.Progress >= 100 {
		b.arriveVoyage(p, state)
		return
	}
	if state.Ticks > bvSailingMaxTicks {
		if b.abortVoyage(p) {
			b.rt.startTranscript(p, bvJuniorNavSpawn, bvPage, bvVoyageFailedVar, nil)
		}
		return
	}
	if state.Ticks%5 == 0 {
		b.setVoyageState(p, state)
	}
}

func (b *boneVoyageQuest) endSailingScene(p *game.Player) {
	b.closeControls(p)
	if b.scenes.Get(p) != nil {
		b.scenes.End(p, false)
	}
}

func (b *boneVoyageQuest) arriveVoyage(p *game.Player, state *bvVoyageState) {
	state.Phase = "arrived"
	state.Progress = 100
	state.ControlsOpen = false
	b.setVoyageState(p, state)
	b.endSailingScene(p)
	p81Move(p, bvIslandArrivalTile)
	b.ensureIslandJunior(p)
	b.sendWireStage(p)
}

func (b *boneVoyageQuest) abortVoyage(p *game.Player) bool {
	if b.quest.GetStage(p) != bvStageSailing {
		return false
	}
	if state := b.voyageState(p); state != nil {
		state.Phase = "aborted"
		b.setVoyageState(p, state)
		b.endSailingScene(p)
	}
	b.clearVoyageState(p)
	p.SetAttribute(bvVoyageFailedAttr, true)
	b.quest.SetStage(p, bvStagePlanAgreed)
	p81Move(p, bvGuardTile)
	b.ensureGuard(p)
	b.ensureCanalNavigators(p)
	return true
}

func (b *boneVoyageQuest) pressSailingButton(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	state := b.voyageState(p)
	if state == nil || state.Phase != "sailing" || b.quest.GetStage(p) != bvStageSailing {
		return false
	}
	switch event.ButtonID {
	case bvSailAbortButton:
		b.api.SendMultiChatboxPrompt(p, "Abort the voyage?",
			"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
				if b.abortVoyage(p) {
					p.SendMessage("With the aid of the junior navigator, you sail back to the digsite.")
				}
			}),
			"Cancel.", plugins.PromptCallback(func(*game.Player, int, string) {}))
		return true
	case bvSailIncrButton:
		state.Throttle++
		if state.Throttle > 3 {
			state.Throttle = 3
		}
	case bvSailDecrButton:
		state.Throttle--
		if state.Throttle < 0 {
			state.Throttle = 0
		}
	case bvSailRightButton:
		state.Heading++
		if state.Heading > 2 {
			state.Heading = 2
		}
	case bvSailLeftButton:
		state.Heading--
		if state.Heading < -2 {
			state.Heading = -2
		}
	default:
		return false
	}
	b.setVoyageState(p, state)
	b.sendSailingVarbits(p, state)
	return true
}

func (b *boneVoyageQuest) operateBargeControls(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	state := b.voyageState(p)
	if state == nil || state.Phase != "sailing" || b.quest.GetStage(p) != bvStageSailing {
		return false
	}
	event.Handled = true
	return b.openControls(p)
}

func (b *boneVoyageQuest) handleInterfaceClosed(event *game.InterfaceClosedEvent) {
	if event.InterfaceID != bvSailingInterface && event.InterfaceID != bvSailingOverlay {
		return
	}
	if state := b.voyageState(event.Player); state != nil {
		state.ControlsOpen = false
	}
}

/** Synchronous Museum contract: the real Museum handler fills request.kudos. */
func (b *boneVoyageQuest) kudosOf(p *game.Player) int {
	request := map[string]any{"player": p, "kudos": 0}
	b.api.EmitCustomEvent("museum:get-kudos", request)
	return attrInt(request["kudos"])
}

func (b *boneVoyageQuest) canStart(p *game.Player) bool {
	return k132aQuestComplete(b.rt, p, "the_dig_site") && b.kudosOf(p) >= 100
}

func bvCanEnterWoodcuttingGuild(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillWoodcutting) >= bvWoodcuttingGuildLevel
}

func bvHasPotionIngredients(p *game.Player) bool {
	return p81Has(p, bvVodkaItem, 2) && p81Has(p, bvMarrentillUnf, 1)
}

func (b *boneVoyageQuest) selectSawmillVariant(p *game.Player, npc *game.NPC, stage int) *plugins.NpcDialogueVariantChoice {
	// The two sawmill operators share NPC id 3101: Hosidius is far west.
	if npc != nil && npc.Location().X < 2000 {
		switch stage {
		case bvStageProposal:
			return p81Variant(bvPage, "the-finishing-touches-talking-to-the-hosidius-sawmill-operator")
		case bvStageAgreement:
			if p81Has(p, bvAgreementItem, 1) {
				return p81Variant(bvPage, "the-finishing-touches-talking-to-hosidius-sawmill-operator-again")
			}
			return p81Variant(bvPage, "the-finishing-touches-claiming-another-trade-agreement-from-the-operator")
		}
		return nil
	}
	switch stage {
	case bvStageForemanBriefed:
		return p81Variant(bvPage, "the-finishing-touches-talking-to-the-sawmill-operator")
	case bvStageProposal:
		if p81Has(p, bvProposalItem, 1) {
			return p81Variant(bvPage, "the-finishing-touches-talking-to-the-sawmill-operator-again")
		}
		return p81Variant(bvPage, "the-finishing-touches-claiming-another-trade-proposal")
	case bvStageAgreement:
		return p81Variant(bvPage, "the-finishing-touches-returning-to-the-varrock-sawmill-operator")
	}
	return nil
}

func (b *boneVoyageQuest) selectLeadNavigatorVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch stage {
	case bvStageForemanReady:
		return p81Variant(bvPage, "the-cursed-voyage-talking-to-the-lead-navigator")
	case bvStageMetNavigator:
		return p81Variant(bvPage, "the-cursed-voyage-talking-to-the-lead-navigator-again")
	case bvStageBarPatrons:
		return p81Variant(bvPage, "talking-to-bar-patrons-returning-to-the-navigators")
	case bvStagePlanAgreed:
		if p81Has(p, bvSealegsItem, 1) {
			return p81Variant(bvPage, bvGivingPotionVariant)
		}
		if b.potionState(p) >= 2 && p81Flag(p, bvVoyageFailedAttr) {
			return p81Variant(bvPage, bvLeadTryAgainVar)
		}
		if b.potionState(p) >= 2 {
			return p81Variant(bvPage, "the-cursed-voyage-talking-to-lead-navigator-again")
		}
		return p81Variant(bvPage, "talking-to-bar-patrons-talking-to-lead-navigator-before-getting-the-potion")
	}
	return nil
}

/** Canonical island shore beside the docked barge deck at 3715,3784,1. */
func bvAtIslandArrival(p *game.Player) bool {
	loc := p.Location()
	if loc.Z != 0 {
		return false
	}
	dx := absInt(loc.X - bvIslandArrivalTile.X)
	dy := absInt(loc.Y - bvIslandArrivalTile.Y)
	if dy > dx {
		dx = dy
	}
	return dx <= 4
}

func (b *boneVoyageQuest) selectJuniorNavigatorVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage == bvStageSailing:
		if bvAtIslandArrival(p) {
			return p81Variant(bvPage, "the-cursed-voyage-finishing-up")
		}
		if b.charmState(p) >= 2 {
			return p81Variant(bvPage, "the-cursed-voyage-talking-to-junior-navigator-again")
		}
		return p81Variant(bvPage, "the-cursed-voyage-talking-to-the-junior-navigator")
	case stage == bvStagePlanAgreed:
		if b.charmState(p) >= 2 && p81Flag(p, bvVoyageFailedAttr) {
			return p81Variant(bvPage, bvJuniorAfterFailVar)
		}
		if b.charmState(p) >= 2 {
			return p81Variant(bvPage, "the-cursed-voyage-talking-to-junior-navigator-again")
		}
		if p81Has(p, bvBoneCharmItem, 1) {
			return p81Variant(bvPage, "the-cursed-voyage-giving-junior-navigator-the-bone-charm")
		}
		return p81Variant(bvPage, "talking-to-bar-patrons-talking-to-junior-navigator-before-getting-the-lucky-charm")
	case stage >= bvStageSuppliesSent && stage <= bvStageBarPatrons:
		return p81Variant(bvPage, "the-cursed-voyage-talking-to-the-junior-navigator")
	}
	return nil
}

func (b *boneVoyageQuest) selectApothecaryVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	if stage < bvStagePlanAgreed || stage >= bvStageComplete {
		return nil
	}
	if p81Has(p, bvSealegsItem, 1) || b.potionState(p) >= 2 {
		return p81Variant(bvPage, "talking-to-bar-patrons-talking-to-apothecary-after-getting-the-potion")
	}
	if b.potionState(p) == 1 {
		return p81Variant(bvPage, "talking-to-bar-patrons-claiming-another-potion-of-sealegs")
	}
	if b.apothecaryState(p) >= 1 {
		return p81Variant(bvPage, "talking-to-bar-patrons-talking-to-the-apothecary-talking-to-the-apothecary-again")
	}
	return p81Variant(bvPage, "talking-to-bar-patrons-talking-to-the-apothecary")
}

func (b *boneVoyageQuest) selectOddOldManVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	if stage < bvStagePlanAgreed || stage >= bvStageComplete {
		return nil
	}
	if p81Has(p, bvBoneCharmItem, 1) {
		return p81Variant(bvPage, "talking-to-bar-patrons-talking-to-odd-old-man-after-getting-the-bone-charm")
	}
	if b.charmState(p) == 1 {
		return p81Variant(bvPage, "talking-to-bar-patrons-claiming-another-bone-charm")
	}
	if b.charmState(p) >= 2 {
		return nil
	}
	return p81Variant(bvPage, "talking-to-bar-patrons-talking-to-the-odd-old-man")
}

/** Which transcript variant an NPC plays, by quest stage. */
func (b *boneVoyageQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	stage := b.quest.GetStage(p)
	switch {
	case ctx.NpcID == bvCuratorNPC:
		// The Golem's museum step owns the curator while that quest is in
		// progress, and The Dig Site owns him until it is complete.
		golemStage := k132aQuestStage(b.rt, p, "the_golem")
		if (golemStage > 0 && !k132aQuestComplete(b.rt, p, "the_golem")) ||
			!k132aQuestComplete(b.rt, p, "the_dig_site") {
			return nil
		}
		if b.quest.IsComplete(p) {
			return p81Variant(bvPage, "standard-dialogue")
		}
		if stage == 0 {
			return p81Variant(bvPage, "starting-out-talking-to-curator-haig-halen")
		}
		return p81Variant(bvPage, "starting-out-talking-to-haig-halen-again")
	case ctx.NpcID == bvBargeForemanNPC:
		switch {
		case stage >= bvStageComplete:
			return p81Variant(bvPage, "standard-dialogue-after-bone-voyage")
		case stage == bvStageSuppliesSent:
			return p81Variant(bvPage, "the-cursed-voyage-talking-to-the-barge-foreman")
		case stage >= bvStageForemanReady:
			return p81Variant(bvPage, "the-cursed-voyage-talking-to-the-barge-foreman-again")
		case stage == bvStageStarted:
			return p81Variant(bvPage, "the-finishing-touches-talking-to-the-barge-foreman")
		case stage >= bvStageForemanBriefed:
			return p81Variant(bvPage, "the-finishing-touches-talking-to-barge-foreman-again")
		}
		return nil
	case ctx.NpcID == bvSawmillOperatorNPC:
		return b.selectSawmillVariant(p, ctx.NPC, stage)
	case ctx.NpcID == bvBerryNPC:
		switch stage {
		case bvStageProposal:
			return p81Variant(bvPage, "the-finishing-touches-talking-to-berry")
		case bvStageAgreement:
			if p81Has(p, bvAgreementItem, 1) {
				return p81Variant(bvPage, "the-finishing-touches-talking-to-berry-talking-to-berry-again")
			}
			return p81Variant(bvPage, "the-finishing-touches-talking-to-berry-reclaiming-the-trade-agreement-from-berry")
		}
		return nil
	case bvBargeGuards[ctx.NpcID]:
		if stage >= bvStageComplete {
			return p81Variant(bvPage, "after-bone-voyage-on-the-canal")
		}
		if stage >= bvStageForemanReady && stage <= bvStagePlanAgreed {
			return p81Variant(bvPage, "the-cursed-voyage-talking-to-the-barge-guard")
		}
		return nil
	case bvLeadNavigators[ctx.NpcID]:
		return b.selectLeadNavigatorVariant(p, stage)
	case bvJuniorNavigators[ctx.NpcID]:
		return b.selectJuniorNavigatorVariant(p, stage)
	case ctx.NpcID == bvJackSeagullNPC || ctx.NpcID == bvLongbowBenNPC || ctx.NpcID == bvAhabNPC:
		if stage != bvStageMetNavigator {
			return nil
		}
		switch ctx.NpcID {
		case bvJackSeagullNPC:
			return p81Variant(bvPage, "talking-to-bar-patrons-talking-to-jack-seagull")
		case bvLongbowBenNPC:
			return p81Variant(bvPage, "talking-to-bar-patrons-talking-to-longbow-ben")
		default:
			return p81Variant(bvPage, "talking-to-bar-patrons-talking-to-ahab")
		}
	case ctx.NpcID == bvApothecaryNPC:
		// A Tail of Two Cats owns the apothecary at its stages 30/40.
		if tailStage := k132aQuestStage(b.rt, p, "a_tail_of_two_cats"); tailStage == 30 || tailStage == 40 {
			return nil
		}
		return b.selectApothecaryVariant(p, stage)
	case ctx.NpcID == bvOddOldManNPC:
		return b.selectOddOldManVariant(p, stage)
	}
	return nil
}

func (b *boneVoyageQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	switch event.StepID {
	case "wKfp1L": // not completed The Dig Site: never taken (missing step)
		if event.NpcID == bvCuratorNPC {
			return p81Answer(false)
		}
	case "YIFCBb": // Dig Site done but not enough Kudos
		if event.NpcID == bvCuratorNPC {
			return p81Answer(k132aQuestComplete(b.rt, p, "the_dig_site") && b.kudosOf(p) < 100)
		}
	case "eSsOcb": // before Bone Voyage
		if event.NpcID == bvCuratorNPC {
			return p81Answer(!b.quest.IsComplete(p))
		}
	case "1RIiH_", "5xOdLs": // after Bone Voyage
		if event.NpcID == bvCuratorNPC {
			return p81Answer(b.quest.IsComplete(p))
		}
	case "LV2D06":
		if event.NpcID == bvBerryNPC {
			return p81Answer(!bvCanEnterWoodcuttingGuild(p))
		}
	case "E7cwkN":
		if event.NpcID == bvBerryNPC {
			return p81Answer(bvCanEnterWoodcuttingGuild(p))
		}
	case "9i_Evk":
		if event.NpcID == bvSawmillOperatorNPC {
			return p81Answer(!p81Has(p, bvProposalItem, 1))
		}
	case "dPvuGK":
		if event.NpcID == bvSawmillOperatorNPC {
			return p81Answer(p81Has(p, bvProposalItem, 1))
		}
	case "0F3J3M":
		if event.NpcID == bvSawmillOperatorNPC {
			return p81Answer(!p81Has(p, bvAgreementItem, 1))
		}
	case "2oeHvt":
		if event.NpcID == bvSawmillOperatorNPC {
			return p81Answer(p81Has(p, bvAgreementItem, 1))
		}
	case "B-Orf7":
		if event.NpcID == bvApothecaryNPC {
			return p81Answer(!bvHasPotionIngredients(p))
		}
	case "-PIN4d":
		if event.NpcID == bvApothecaryNPC {
			return p81Answer(bvHasPotionIngredients(p))
		}
	case "5OiggG":
		if bvLeadNavigators[event.NpcID] {
			return p81Answer(!k132aQuestComplete(b.rt, p, "pandemonium"))
		}
	case "FkQAxU":
		if bvLeadNavigators[event.NpcID] {
			return p81Answer(k132aQuestComplete(b.rt, p, "pandemonium"))
		}
	}
	return nil
}

func (b *boneVoyageQuest) handleStartHook(event *game.NpcDialogueHookEvent) {
	if event.NPCID != bvCuratorNPC || event.Hook != bvStartHook {
		return
	}
	if b.quest.GetStage(event.Player) != 0 || !b.canStart(event.Player) {
		return
	}
	b.quest.SetStage(event.Player, bvStageStarted)
}

func (b *boneVoyageQuest) grantSawmillProposal(p *game.Player, npc *game.NPC) {
	if b.quest.GetStage(p) != bvStageForemanBriefed {
		return
	}
	if npc != nil && npc.Location().X < 2000 {
		return // the Hosidius operator has its own variant
	}
	if p81Has(p, bvProposalItem, 1) {
		return
	}
	p81Give(p, bvProposalItem, 1)
	b.quest.SetStage(p, bvStageProposal)
}

func (b *boneVoyageQuest) handleChoice(event *game.NpcDialogueChoiceEvent) {
	p := event.Player
	if bvBargeGuards[event.NPCID] && event.Option == "Can I go onto the barge?" {
		b.boardBarge(p)
		return
	}
	if bvLeadNavigators[event.NPCID] {
		stage := b.quest.GetStage(p)
		if stage == bvStageForemanReady && event.Option == "Yep, that would be me." {
			b.quest.SetStage(p, bvStageMetNavigator)
			return
		}
		if stage == bvStagePlanAgreed && event.Option == "I'm ready, let's go." {
			b.startVoyage(p)
		}
		return
	}
	if event.NPCID == bvSawmillOperatorNPC &&
		event.Option == "I'm here on behalf of the museum archaeological team." {
		b.grantSawmillProposal(p, event.NPC)
	}
}

func (b *boneVoyageQuest) handleLine(event *game.NpcDialogueLineEvent) {
	p := event.Player
	text := event.Text
	switch {
	case event.NPCID == bvBargeForemanNPC:
		stage := b.quest.GetStage(p)
		if stage == bvStageStarted && text == "Okay, I'll talk to the sawmill operator." {
			b.quest.SetStage(p, bvStageForemanBriefed)
			return
		}
		if stage == bvStageSuppliesSent &&
			text == "The barge guard will happily help you on board. Just give him a prod!" {
			b.quest.SetStage(p, bvStageForemanReady)
			b.ensureGuard(p)
		}
	case event.NPCID == bvSawmillOperatorNPC:
		if text == "I lost the trade proposal..." && !p81Has(p, bvProposalItem, 1) {
			p81Give(p, bvProposalItem, 1)
			return
		}
		if text == "I lost the trade agreement..." && !p81Has(p, bvAgreementItem, 1) {
			p81Give(p, bvAgreementItem, 1)
		}
	case event.NPCID == bvBerryNPC:
		if text == "I lost the trade agreement..." && !p81Has(p, bvAgreementItem, 1) {
			p81Give(p, bvAgreementItem, 1)
		}
	case event.NPCID == bvApothecaryNPC:
		if text == "Two bottles of vodka and an unfinished marrentill potion, I already have everything else I require." {
			p.SetAttribute(bvApothecaryAttr, 1)
			b.syncProtectionVarbits(p)
		}
	case bvLeadNavigators[event.NPCID]:
		stage := b.quest.GetStage(p)
		if stage == bvStageBarPatrons &&
			text == "Okay, I'll be back once I've got the potion of sealegs and the lucky charm." {
			b.quest.SetStage(p, bvStagePlanAgreed)
			return
		}
		if stage == bvStagePlanAgreed && text == "Yes, I have it here." && p81Has(p, bvSealegsItem, 1) {
			p81Delete(p, bvSealegsItem, 1)
			p.SetAttribute(bvPotionAttr, 2)
			b.syncProtectionVarbits(p)
		}
	case bvJuniorNavigators[event.NPCID]:
		if b.quest.GetStage(p) == bvStagePlanAgreed && text == "Yes, I have it here." &&
			p81Has(p, bvBoneCharmItem, 1) {
			p81Delete(p, bvBoneCharmItem, 1)
			p.SetAttribute(bvCharmAttr, 2)
			b.syncProtectionVarbits(p)
		}
	case event.NPCID == bvJackSeagullNPC &&
		text == "Be off with ye then, and talk to them navigators! You're ruinin' me rum!" &&
		b.quest.GetStage(p) == bvStageMetNavigator:
		b.quest.SetStage(p, bvStageBarPatrons)
	}
}

func (b *boneVoyageQuest) handleAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	switch event.StepID {
	case "qqTUFt": // Berry signs the trade proposal
		if event.NPCID != bvBerryNPC {
			return
		}
		if !p81Has(p, bvProposalItem, 1) {
			event.Handled = true
			return
		}
		p81Delete(p, bvProposalItem, 1)
		p81Give(p, bvAgreementItem, 1)
		b.quest.SetStage(p, bvStageAgreement)
	case "t4tIWK": // the Hosidius sawmill operator signs the proposal
		if event.NPCID != bvSawmillOperatorNPC {
			return
		}
		if !p81Has(p, bvProposalItem, 1) {
			event.Handled = true
			return
		}
		p81Delete(p, bvProposalItem, 1)
		p81Give(p, bvAgreementItem, 1)
		b.quest.SetStage(p, bvStageAgreement)
	case "ydGRf_": // the Varrock sawmill operator receives the signed agreement
		if event.NPCID != bvSawmillOperatorNPC {
			return
		}
		if !p81Has(p, bvAgreementItem, 1) {
			event.Handled = true
			return
		}
		p81Delete(p, bvAgreementItem, 1)
		b.quest.SetStage(p, bvStageSuppliesSent)
		b.ensureGuard(p)
	case "xD7_29": // the apothecary mixes the potion
		if event.NPCID != bvApothecaryNPC {
			return
		}
		if !bvHasPotionIngredients(p) {
			event.Handled = true
			return
		}
		p81Delete(p, bvVodkaItem, 2)
		p81Delete(p, bvMarrentillUnf, 1)
		p81Give(p, bvSealegsItem, 1)
		p.SetAttribute(bvPotionAttr, 1)
		b.syncProtectionVarbits(p)
	case "jkqn2q": // another potion of sealegs
		if event.NPCID != bvApothecaryNPC {
			return
		}
		if !p81Has(p, bvSealegsItem, 1) {
			p81Give(p, bvSealegsItem, 1)
		}
		p.SetAttribute(bvPotionAttr, 1)
		b.syncProtectionVarbits(p)
	case "SFRpYT", "9o4UIM": // the Odd Old Man hands over the bone charm
		if event.NPCID != bvOddOldManNPC {
			return
		}
		if !p81Has(p, bvBoneCharmItem, 1) {
			p81Give(p, bvBoneCharmItem, 1)
		}
		p.SetAttribute(bvCharmAttr, 1)
		b.syncProtectionVarbits(p)
	case "MUBvQ9": // quest complete
		if !bvJuniorNavigators[event.NPCID] || !bvAtIslandArrival(p) {
			return
		}
		event.Handled = true
		b.removeIslandJunior(p)
		b.quest.Complete(p, CompleteOptions{})
	case "sRnbFX": // lead navigator "same as above" once the potion is handed in
		if !bvLeadNavigators[event.NPCID] {
			return
		}
		if b.quest.GetStage(p) != bvStagePlanAgreed || b.potionState(p) < 2 {
			return
		}
		event.Handled = true
		if b.rt.transcripts != nil {
			if record := b.rt.transcripts(bvPage); record != nil {
				if steps := record.Variants[bvGivingPotionVariant]; len(steps) > bvPotionHandoverSteps {
					event.Steps = steps[bvPotionHandoverSteps:]
				}
			}
		}
	case "OgUvos": // post-quest row to the expedition camp
		if !bvBargeGuards[event.NPCID] || b.quest.GetStage(p) < bvStageComplete {
			return
		}
		b.ferry(p, "fossil-island", bvIslandArrivalTile)
	case "R43aKV": // the navigator's "Yes, please." row to Fossil Island
		if !bvLeadNavigators[event.NPCID] {
			return
		}
		b.ferry(p, "fossil-island", bvIslandArrivalTile)
	}
}

/**
 * The Apothecary's Talk-to is taken as a named hook rather than through
 * the generic dialogue handler: another quest binds "Apothecary" first
 * and silently consumes the click while its own quest is inactive.
 */
func (b *boneVoyageQuest) talkToApothecary(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != bvApothecaryNPC {
		return false
	}
	if tailStage := k132aQuestStage(b.rt, p, "a_tail_of_two_cats"); tailStage == 30 || tailStage == 40 {
		return false
	}
	variant := b.selectApothecaryVariant(p, b.quest.GetStage(p))
	if variant == nil {
		return false
	}
	b.rt.startTranscript(p, event.NpcID, bvPage, variant.Variant, event.NPC)
	return true
}

/** The guard's Talk-to/Embark step: move onto the real level-1 barge deck. */
func (b *boneVoyageQuest) boardBarge(p *game.Player) bool {
	stage := b.quest.GetStage(p)
	if stage < bvStageForemanReady || stage > bvStagePlanAgreed {
		return false
	}
	b.ensureGuard(p)
	b.ensureCanalNavigators(p)
	p81Move(p, bvBoatDeckTile)
	return true
}

func (b *boneVoyageQuest) embarkBarge(event *plugins.NpcInteractionEvent) bool {
	if !bvBargeGuards[event.NpcID] {
		return false
	}
	event.Handled = b.boardBarge(event.Player)
	return event.Handled
}

func (b *boneVoyageQuest) disembarkBarge(event *plugins.NpcInteractionEvent) bool {
	if !bvBargeGuards[event.NpcID] {
		return false
	}
	stage := b.quest.GetStage(event.Player)
	if stage < bvStageForemanReady || stage > bvStagePlanAgreed {
		return false
	}
	p81Move(event.Player, bvGuardTile)
	event.Handled = true
	return true
}

func (b *boneVoyageQuest) ensureGuard(p *game.Player) {
	if b.guards[p] != nil {
		return
	}
	if npc := p81SpawnOwner(b.api, bvBargeGuardSpawn, bvGuardTile, p); npc != nil {
		b.guards[p] = npc
	}
}

func (b *boneVoyageQuest) ensureCanalNavigators(p *game.Player) {
	if b.leadNavs[p] == nil {
		b.leadNavs[p] = p81SpawnOwner(b.api, bvLeadNavigatorSpawn, bvLeadNavTile, p)
	}
	if b.juniorNavs[p] == nil {
		b.juniorNavs[p] = p81SpawnOwner(b.api, bvJuniorNavSpawn, bvJuniorNavTile, p)
	}
}

func (b *boneVoyageQuest) removeCanalNavigators(p *game.Player) {
	if npc := b.leadNavs[p]; npc != nil {
		b.api.RemoveNpc(npc)
		delete(b.leadNavs, p)
	}
	if npc := b.juniorNavs[p]; npc != nil {
		b.api.RemoveNpc(npc)
		delete(b.juniorNavs, p)
	}
}

func (b *boneVoyageQuest) ensureIslandJunior(p *game.Player) {
	if b.islandJr[p] != nil {
		return
	}
	if npc := p81SpawnOwner(b.api, bvJuniorNavSpawn, bvIslandJuniorTile, p); npc != nil {
		b.islandJr[p] = npc
	}
}

func (b *boneVoyageQuest) removeIslandJunior(p *game.Player) {
	if npc := b.islandJr[p]; npc != nil {
		b.api.RemoveNpc(npc)
		delete(b.islandJr, p)
	}
}

func (b *boneVoyageQuest) buildJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	if stage >= bvStageComplete {
		return []string{
			"<str>Curator Haig Halen asked me to help finish the barge for the</str>",
			"<str>museum's expedition to Fossil Island.</str>",
			"<str>I helped reinforce the barge with redwood planks, found a way</str>",
			"<str>past the curse and sailed to Fossil Island.</str>",
			"",
			"<str>I now have access to Fossil Island.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage == 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Curator Haig Halen</col>",
			"in the <col=800000>Varrock Museum</col>.",
			"",
			"I must have completed <col=800000>The Dig Site</col> and earned",
			"100 <col=800000>Kudos</col> from the museum.",
		}
	}
	lines := []string{
		"Curator Haig Halen asked me to help finish the barge for the",
		"museum's expedition to Fossil Island.",
		"",
	}
	switch stage {
	case bvStageStarted:
		lines = append(lines,
			"I should speak to the <col=800000>barge foreman</col> at the canal",
			"north of the Digsite.")
	case bvStageForemanBriefed:
		lines = append(lines,
			"I should talk to the <col=800000>sawmill operator</col> at the Lumber",
			"Yard north-west of the Digsite.")
	case bvStageProposal:
		lines = append(lines,
			"I should deliver the <col=800000>sawmill proposal</col> to the sawmill",
			"operator in the Woodcutting Guild in Hosidius, or to Berry",
			"outside the guild if I cannot enter.")
	case bvStageAgreement:
		lines = append(lines,
			"I should return the signed <col=800000>sawmill agreement</col> to the",
			"sawmill operator at the Lumber Yard.")
	case bvStageSuppliesSent:
		lines = append(lines, "The supplies have been sent. I should let the",
			"<col=800000>barge foreman</col> know.")
	case bvStageForemanReady:
		lines = append(lines, "I should board the barge and speak to the",
			"<col=800000>lead navigator</col>.")
	case bvStageMetNavigator:
		lines = append(lines,
			"The voyage is said to be cursed. I should ask the sailors at",
			"the <col=800000>Rusty Anchor Inn</col> in Port Sarim about it.")
	case bvStageBarPatrons:
		lines = append(lines,
			"I should tell the <col=800000>navigators</col> what I learned at the",
			"Rusty Anchor Inn.")
	case bvStagePlanAgreed:
		lines = append(lines,
			"I need a <col=800000>potion of sealegs</col> from the Apothecary in",
			"Varrock (2 vodka and a marrentill potion (unf)) and a lucky",
			"<col=800000>bone charm</col> from the Odd Old Man near Paterdomus.")
	case bvStageSailing:
		if state := b.voyageState(p); state != nil && state.Phase == "arrived" {
			lines = append(lines, "I should speak to the <col=800000>Junior Navigator</col> on Fossil Island.")
		} else {
			lines = append(lines,
				"I should operate the <col=800000>barge controls</col> and keep the",
				"bearing north until we reach Fossil Island.")
		}
	}
	return lines
}

func (b *boneVoyageQuest) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	b.rt.refreshQuestList(p, false)
	stage := b.quest.GetStage(p)
	if (stage >= bvStageSuppliesSent && stage <= bvStagePlanAgreed) || stage >= bvStageComplete {
		b.ensureGuard(p)
	}
	if stage >= bvStageForemanReady && stage <= bvStagePlanAgreed {
		b.ensureCanalNavigators(p)
	}
	if stage == bvStageSailing {
		voyage := b.voyageState(p)
		if voyage != nil && voyage.Phase == "sailing" && voyage.Progress < 100 {
			b.removeCanalNavigators(p)
			voyage.ControlsOpen = false
			b.setVoyageState(p, voyage)
			b.openSailingScene(p, voyage)
		} else {
			// Old stage-10 saves were already teleported ashore by the
			// previous plugin; keep them there.
			b.removeCanalNavigators(p)
			arrived := &bvVoyageState{Phase: "arrived", Progress: 100}
			if voyage != nil {
				arrived.Heading = voyage.Heading
				arrived.Throttle = voyage.Throttle
			}
			b.setVoyageState(p, arrived)
			p81Move(p, bvIslandArrivalTile)
			b.ensureIslandJunior(p)
			b.sendWireStage(p)
		}
	}
	b.syncProtectionVarbits(p)
}

func registerBoneVoyage(rt *runtime, api *plugins.Api) *boneVoyageQuest {
	b := &boneVoyageQuest{
		rt: rt, api: api,
		guards:     map[*game.Player]*game.NPC{},
		leadNavs:   map[*game.Player]*game.NPC{},
		juniorNavs: map[*game.Player]*game.NPC{},
		islandJr:   map[*game.Player]*game.NPC{},
		sailing:    map[*game.Player]*bvVoyageState{},
	}
	b.scenes = NewQuestScenes(api, SceneOptions{
		RecoveryAttribute: "bone-voyage:sailing-exit",
	})

	api.PersistAttribute(bvCharmAttr)
	api.PersistAttribute(bvPotionAttr)
	api.PersistAttribute(bvApothecaryAttr)
	api.PersistAttribute(bvVoyageFailedAttr)
	api.PersistAttribute(bvVoyageAttr)

	b.quest = rt.registerQuest(api, QuestDef{
		Key:       "bone_voyage",
		Name:      "Bone Voyage",
		VarpID:    bvVarp,
		HasVarp:   true,
		VarbitID:  bvVarbitProgress,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			return b.stageWire(stage, p)
		},
		StartedValue:    intPtr(bvStageStarted),
		CompletionValue: intPtr(bvStageComplete),
		QuestPoints:     1,
		RewardItemID:    intPtr(bvNoteBookItem),
		RewardItemLabel: "Fossil island note book",
		OtherRewards:    []string{"Access to Fossil Island"},
		BuildJournal:    b.buildJournal,
	})

	api.OnNpcDialogueVariant(b.selectVariant)
	api.OnNpcDialogueCondition(b.answerCondition)
	api.OnNpcInteraction("Barge guard", map[string]plugins.NpcInteractionHandler{
		"Embark": b.embarkBarge, "Disembark": b.disembarkBarge,
	})
	api.OnNpcInteraction("Apothecary", map[string]plugins.NpcInteractionHandler{
		"Talk-to": b.talkToApothecary,
	})
	api.OnObjectInteractionNamed("Barge controls", map[string]plugins.ObjectInteractionHandler{
		"Operate": b.operateBargeControls,
	})
	api.OnInterfaceActionButton([]int{
		bvSailAbortButton, bvSailIncrButton, bvSailDecrButton, bvSailRightButton, bvSailLeftButton,
	}, b.pressSailingButton)
	api.OnCustomEvent("interface:closed", func(payload any) {
		if event, ok := payload.(*game.InterfaceClosedEvent); ok {
			b.handleInterfaceClosed(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:hook", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueHookEvent); ok {
			b.handleStartHook(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:choice", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueChoiceEvent); ok {
			b.handleChoice(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:line", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueLineEvent); ok {
			b.handleLine(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:action", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueActionEvent); ok {
			b.handleAction(event)
		}
	})
	api.OnPlayerLogin(b.handleLogin)
	return b
}
