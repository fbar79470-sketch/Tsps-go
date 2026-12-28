package quests

import (
	"math/rand"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Dwarf Cannon (DwarfCannon.Quest.js, 554 lines). Words
// come from the "Dwarf Cannon" transcript page; Captain
// Lawgof and Nulodion are indexed, so this file supplies
// the by-stage variant selector, the prose-condition
// answers, the item hand-outs and the object legs Quest
// Helper routes (six railings, watchtower remains,
// goblin-cave crate, multicannon). The cannon itself is
// internal/content/dwarfcannon.
//
// Saved stages: 1 railings, 2 railings reported,
// 3 tower/remains, 4 find Lollk, 5 return to Lawgof,
// 6 repair cannon, 7 inspected, 8 cannon repaired,
// 9 speak to Nulodion, 10 return notes, 11 complete.
// Native varp 0 uses 6 for returning with Lollk rescued
// and 7 for the repair puzzle; dcNativeProgress maps the
// saved stages to it. The six repaired railings are kept
// in persisted attributes; the cache's repair interface
// requires each of its three tool/part combinations.

const (
	dcPage       = "Dwarf Cannon"
	dcLawgofPage = "Captain Lawgof"
	dcVarp       = 0

	dcStageRepairRailings  = 1
	dcStageCheckWatchtower = 2
	dcStageFindCave        = 3
	dcStageFindLollk       = 4
	dcStageReturnToLawgof  = 5
	dcStageRepairCannon    = 6
	dcStageInspectedCannon = 7
	dcStageCannonRepaired  = 8
	dcStageSpeakToNulodion = 9
	dcStageReturnNotes     = 10
	dcStageComplete        = 11

	dcLawgofNPC   = 5191
	dcNulodionNPC = 1400
	dcLollkNPC    = 5190

	dcRemainsItem = 0
	dcToolkitItem = 1
	dcNotesItem   = 3
	dcMouldItem   = 4
	dcRailingItem = 14
	dcHammerItem  = 2347

	// Object placements from cache osrs-241_2026-10-20
	// (multilocs resolve to the visible broken/fixed
	// railing and broken/fixed multicannon ids).
	dcRailingFirstID = 15590 // 15590-15595
	dcRemainsObject  = 0     // transform to 15596 "Dwarf remains"
	dcCrateObject    = 1     // "Crate"
	dcCannonObject   = 15597 // transform to 5 broken / 6 fixed
	dcMudPileObject  = 13    // "Mud pile", Climb-over

	// Cache IF1 group 409: tool buttons 1-3,
	// safety/spring/gear targets 7-9.
	dcCannonInterfaceGroup = 409
	dcCannonIdleAnim       = 3196 // mcannon_interface_gun_idle
	dcCannonSpringAnim     = 3197
	dcCannonSafetyAnim     = 3199
	dcCannonSafetyOnlyAnim = 3201
	dcCannonSafetyVarbit   = 2238
	dcCannonSpringVarbit   = 2239

	dcRailsAttr     = "dwarf-cannon:rails-fixed"
	dcRailsMaskAttr = "dwarf-cannon:rails-fixed-mask"
	dcRailsRequired = 6
	// Cache seq 4190 mcannon_hammer_anim (5 ticks).
	// Unverified upstream: no rsprox capture of a repair.
	dcRailingRepairAnim  = 4190
	dcRailingRepairTicks = 5
	// Unverified upstream: neither Wiki nor capture
	// gives the chance.
	dcRailingSuccessChance = 0.5
	dcRailingFailMaxDamage = 2

	dcStartHook       = "quest:dwarf-cannon:start"
	dcCompleteStepID  = "c8LrCL" // "Congratulations! Quest complete!"
	dcRemainsHandInID = "KcffSR"
)

var (
	dcRemainsTile    = game.Location{X: 2567, Y: 3444, Z: 2}
	dcCrateTile      = game.Location{X: 2571, Y: 9850, Z: 0}
	dcMudPileTile    = game.Location{X: 2621, Y: 9796, Z: 0}
	dcOutsideCave    = game.Location{X: 2623, Y: 3391, Z: 0}
	dcRailingVarbits = [dcRailsRequired]int{2240, 2241, 2242, 2243, 2244, 2245}
	// Tool child -> varbit, and the cached tool models
	// (inactive/active) IF1 409 selects server-side.
	dcToolVarbits = map[int]int{1: 2235, 2: 2236, 3: 2237}
	dcToolModels  = map[int][2]int{
		1: {15328, 15326}, 2: {15330, 15329}, 3: {15332, 15331},
	}
	// Part target child -> name and required tool varbit.
	dcPartNames        = map[int]string{7: "safety", 8: "spring", 9: "gear"}
	dcPartRequiredTool = map[string]int{
		"safety": 2236, "spring": 2237, "gear": 2235,
	}
	dcRailingFailMessages = []string{
		"Your arm is getting tired.",
		"You cut yourself on the rusty old railing.",
		"You accidentally crush your hand in the railing.",
		"You wrench your back trying to handle the railings.",
	}
	dcRailingFailCries = []string{"Oooch!", "Ow!", "Urrrgh!", "Gah!"}
)

type dwarfCannonQuest struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// randFloat / randInt are injectable rolls (tests);
	// upstream Math.random.
	randFloat func() float64
	randInt   func(n int) int
}

func (d *dwarfCannonQuest) stage(p *game.Player) int {
	return d.quest.GetStage(p)
}

func dcHas(p *game.Player, itemID int) bool {
	return p != nil && p.Inventory().GetAmount(itemID) >= 1
}

func dcAddItem(p *game.Player, itemID int) {
	if !dcHas(p, itemID) {
		p.Inventory().Adds(itemID, 1)
	}
}

func (d *dwarfCannonQuest) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= dcStageComplete:
		return []string{
			"<str>I helped Captain Lawgof defend his outpost.</str>",
			"<str>I can use dwarf multicannons and make cannonballs.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= dcStageReturnNotes:
		return []string{"I have Nulodion's notes and ammo mould.", "I should return to <col=800000>Captain Lawgof</col>."}
	case stage >= dcStageSpeakToNulodion:
		return []string{"I should speak to <col=800000>Nulodion</col> at the", "dwarven mine entrance south of Ice Mountain."}
	case stage >= dcStageCannonRepaired:
		return []string{"The multicannon is repaired.", "I should report to <col=800000>Captain Lawgof</col>."}
	case stage >= dcStageInspectedCannon || stage >= dcStageRepairCannon:
		return []string{"I should use the <col=800000>toolkit</col> on the broken cannon."}
	case stage >= dcStageReturnToLawgof:
		return []string{"I found Lollk alive in the goblin cave.", "I should return to <col=800000>Captain Lawgof</col>."}
	case stage >= dcStageFindLollk:
		return []string{"The goblins took Lollk.", "I should search the <col=800000>crates</col> inside their cave."}
	case stage >= dcStageFindCave:
		return []string{"The remains belonged to Gilob, but Lollk may live.", "I should find the <col=800000>goblin cave</col> to the south-east."}
	case stage >= dcStageCheckWatchtower:
		return []string{"I've fixed all the broken railings.", "I should report back to <col=800000>Captain Lawgof</col>."}
	case stage >= dcStageRepairRailings:
		return []string{"Captain Lawgof gave me replacement rails and a hammer.", "I should repair the broken railings."}
	default:
		return []string{"I can start this quest by talking to <col=800000>Captain Lawgof</col> south of the <col=800000>Coal Trucks</col>, north-west of the <col=800000>Fishing Guild</col>."}
	}
}

// dcNativeProgress is nativeProgress: the railings done
// but not reported stays on 1 until the Lawgof talk (the
// remains multiloc only renders at 3); returning with
// Lollk rescued is 6, the repair puzzle 7.
func dcNativeProgress(stage int, p *game.Player) int {
	switch stage {
	case dcStageCheckWatchtower:
		return 1
	case dcStageReturnToLawgof:
		return 6
	case dcStageRepairCannon:
		return 7
	default:
		return stage
	}
}

// remindAboutLollk reuses the rescue instructions after
// the hand-in, without handing the remains in again.
func (d *dwarfCannonQuest) remindAboutLollk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.NpcID != dcLawgofNPC ||
		d.stage(event.Player) != dcStageFindLollk {
		return false
	}
	return d.rt.startTranscriptSelect(event.Player, dcLawgofNPC, dcPage,
		"finding-the-remains-talking-to-captain-lawgof-after-getting-the-remains",
		event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for i, step := range steps {
				if step.ID == dcRemainsHandInID {
					return steps[i+1:]
				}
			}
			return steps
		})
}

func (d *dwarfCannonQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := d.stage(ctx.Player)
	switch ctx.NpcID {
	case dcLawgofNPC:
		switch {
		case stage >= dcStageComplete:
			return plugins.DialogueVariantOnPage(dcLawgofPage, "after-completing-dwarf-cannon")
		case stage >= dcStageReturnNotes:
			return plugins.DialogueVariantOnPage(dcPage, "talking-to-lawgof-after-getting-the-ammo-mould")
		case stage >= dcStageSpeakToNulodion:
			return plugins.DialogueVariantOnPage(dcPage, "fixing-the-cannon-talking-to-captain-lawgof-after-fixing-the-cannon-talking-to-captain-lawgof-again-after-agreeing-to-see-nulodion")
		case stage >= dcStageCannonRepaired:
			return plugins.DialogueVariantOnPage(dcPage, "fixing-the-cannon-talking-to-captain-lawgof-after-fixing-the-cannon")
		case stage >= dcStageRepairCannon:
			return plugins.DialogueVariantOnPage(dcPage, "fixing-the-cannon-talking-to-captain-lawgof-before-fixing-the-cannon")
		case stage >= dcStageReturnToLawgof:
			return plugins.DialogueVariantOnPage(dcPage, "the-dwarf-child-talking-to-captain-lawgof-after-finding-lollk")
		case stage >= dcStageFindCave:
			if dcHas(ctx.Player, dcRemainsItem) {
				return plugins.DialogueVariantOnPage(dcPage, "finding-the-remains-talking-to-captain-lawgof-after-getting-the-remains")
			}
			return plugins.DialogueVariantOnPage(dcPage, "fixing-the-railings-talking-to-captain-lawgof-after-fixing-the-railings-talking-to-captain-lawgof-again-without-visiting-the-watchtower")
		case stage >= dcStageCheckWatchtower:
			// The railings report completes when this
			// conversation opens; the next talk is the
			// "any news from the watchman?" variant.
			d.quest.SetStage(ctx.Player, dcStageFindCave)
			return plugins.DialogueVariantOnPage(dcPage, "fixing-the-railings-talking-to-captain-lawgof-after-fixing-the-railings")
		case stage >= dcStageRepairRailings:
			return plugins.DialogueVariantOnPage(dcPage, "fixing-the-railings-talking-to-captain-lawgof-before-fixing-the-railings")
		default:
			return plugins.DialogueVariantOnPage(dcPage, "captain-lawgof")
		}
	case dcNulodionNPC:
		switch {
		case stage >= dcStageComplete:
			return nil
		case stage >= dcStageReturnNotes:
			return plugins.DialogueVariantOnPage(dcPage, "fixing-the-cannon-talking-to-nulodion-again")
		case stage == dcStageSpeakToNulodion:
			return plugins.DialogueVariantOnPage(dcPage, "fixing-the-cannon-talking-to-nulodion")
		default:
			return nil
		}
	case dcLollkNPC:
		if stage == dcStageFindLollk {
			return plugins.DialogueVariantOnPage(dcPage, "the-dwarf-child-searching-the-crate-containing-lollk")
		}
	}
	return nil
}

func (d *dwarfCannonQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	switch event.NpcID {
	case dcLawgofNPC, dcNulodionNPC, dcLollkNPC:
	default:
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "does not have a hammer"):
		return answer(!dcHas(p, dcHammerItem))
	case strings.Contains(value, "does not have a railing"):
		return answer(!dcHas(p, dcRailingItem))
	case strings.Contains(value, "player has no railings"):
		return answer(!dcHas(p, dcRailingItem))
	case strings.Contains(value, "player has at least 1 railing"):
		return answer(dcHas(p, dcRailingItem))
	case strings.Contains(value, "player has no inventory space"):
		if event.NpcID == dcNulodionNPC && d.stage(p) == dcStageSpeakToNulodion {
			missing := 0
			for _, id := range []int{dcNotesItem, dcMouldItem} {
				if !dcHas(p, id) {
					missing++
				}
			}
			return answer(p.Inventory().GetFreeSlots() < missing)
		}
		return answer(p.Inventory().IsFull())
	case strings.Contains(value, "player already has the remains"):
		return answer(dcHas(p, dcRemainsItem))
	case strings.Contains(value, "player lost the toolkit"):
		return answer(!dcHas(p, dcToolkitItem))
	case strings.Contains(value, "player lost the notes"):
		return answer(!dcHas(p, dcNotesItem))
	case strings.Contains(value, "player lost the ammo mould"):
		return answer(!dcHas(p, dcMouldItem))
	case strings.Contains(value, "player does not have the notes and ammo mould"):
		return answer(!dcHas(p, dcNotesItem) || !dcHas(p, dcMouldItem))
	}
	return nil
}

func (d *dwarfCannonQuest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != dcLawgofNPC || event.Hook != dcStartHook {
		return
	}
	if d.stage(event.Player) >= dcStageRepairRailings {
		return
	}
	inv := event.Player.Inventory()
	if inv.GetAmount(dcRailingItem) < dcRailsRequired {
		inv.Adds(dcRailingItem, dcRailsRequired)
	}
	if inv.GetAmount(dcHammerItem) < 1 {
		inv.Adds(dcHammerItem, 1)
	}
	d.quest.SetStage(event.Player, dcStageRepairRailings)
}

// ---- railings ----

func dcRailingMask(p *game.Player) int {
	return attrInt(p.GetAttribute(dcRailsMaskAttr))
}

func dcSayFixedAll(p *game.Player) {
	p83PlayerLine(p, "I've fixed all these railings now.", 0)
}

func dcBrokenRailingBox(p *game.Player, then func()) {
	chain := game.NewDialogueChainBuilder().Add(
		game.NewStatementDialogue(0, "This railing is broken and needs to be replaced."))
	// With a follow-up the chain ends on it (as item
	// boxes elsewhere do), so a dialogue it starts is
	// not closed.
	if then != nil {
		chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(then)))
	} else {
		chain.Add(game.NewEndDialogue(1))
	}
	p.GetDialogueManager().StartDialogues(chain)
}

// repairRailing is Inspect on a broken railing, per the
// transcript variant fixing-the-railings-trying-to-fix-a-
// railing: the attempt, a hammering animation, then a
// random success or failure.
func (d *dwarfCannonQuest) repairRailing(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	stage := d.stage(p)
	// "Inspecting a fixed railing".
	if stage >= dcStageCheckWatchtower {
		dcSayFixedAll(p)
		return true
	}
	if stage != dcStageRepairRailings {
		dcBrokenRailingBox(p, nil)
		return true
	}
	index := event.ObjectID - dcRailingFirstID
	if index < 0 || index >= dcRailsRequired {
		return false
	}
	if dcRailingMask(p)&(1<<index) != 0 {
		dcSayFixedAll(p)
		return true
	}
	// "Trying to fix a railing": the line is a message
	// box, then the attempt.
	dcBrokenRailingBox(p, func() { d.attemptRailing(p, index) })
	return true
}

func (d *dwarfCannonQuest) attemptRailing(p *game.Player, index int) {
	if d.stage(p) != dcStageRepairRailings ||
		dcRailingMask(p)&(1<<index) != 0 {
		return
	}
	if !dcHas(p, dcRailingItem) {
		p83PlayerLine(p, "I'm not going to be able to fix this without a new railing. Lawgof should have some spare ones.", 0)
		return
	}
	// The transcript's spelling.
	p.SendMessage("You attempt to repalce the broken railing...")
	if !dcHas(p, dcHammerItem) {
		p.SendMessage("You will need a hammer to fix the railings.")
		return
	}
	p.PerformAnimation(dcRailingRepairAnim, 0)
	// Upstream keys the countdown to the player's index
	// (walking away or fighting cancels); Go revalidates
	// stage/mask/items on completion instead.
	scheduleLater(d.rt, dcRailingRepairTicks, func() {
		d.finishRailingRepair(p, index)
	})
}

func (d *dwarfCannonQuest) finishRailingRepair(p *game.Player, index int) {
	if !p.IsRegistered() || d.stage(p) != dcStageRepairRailings {
		return
	}
	mask := dcRailingMask(p)
	bit := 1 << index
	if mask&bit != 0 || !dcHas(p, dcRailingItem) || !dcHas(p, dcHammerItem) {
		return
	}
	if d.randFloat() >= dcRailingSuccessChance {
		d.failRailingRepair(p)
		return
	}
	p.Inventory().DeleteNumber(dcRailingItem, 1)
	p.SetAttribute(dcRailsMaskAttr, mask|bit)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(dcRailingVarbits[index], 1)
	}
	fixed := attrInt(p.GetAttribute(dcRailsAttr)) + 1
	p.SetAttribute(dcRailsAttr, fixed)
	p.SendMessage("This railing is now fixed.")
	if fixed >= dcRailsRequired {
		d.quest.SetStage(p, dcStageCheckWatchtower)
		dcSayFixedAll(p)
	}
}

// failRailingRepair is the transcript's failure: one of
// four messages, 0-2 damage and one of four cries.
func (d *dwarfCannonQuest) failRailingRepair(p *game.Player) {
	p.SendMessage(dcRailingFailMessages[d.randInt(len(dcRailingFailMessages))])
	damage := d.randInt(dcRailingFailMaxDamage + 1)
	mask := game.HitMaskBlue
	if damage > 0 {
		mask = game.HitMaskRed
	}
	p.GetCombat().HitQueue().AddPendingDamage(
		[]*game.HitDamage{game.NewHitDamage(damage, mask)})
	p.ForceChat(dcRailingFailCries[d.randInt(len(dcRailingFailCries))])
}

// ---- remains / crate / cannon inspect / mud pile ----

func (d *dwarfCannonQuest) takeRemains(p *game.Player) bool {
	stage := d.stage(p)
	if stage < dcStageFindCave || stage >= dcStageFindLollk {
		return true
	}
	// finding-the-remains-picking-up-the-remains: both
	// lines are the player's.
	if dcHas(p, dcRemainsItem) {
		p83PlayerLine(p, "What? Carrying one set of Dwarf remains is enough...", 0)
		return true
	}
	p.Inventory().Adds(dcRemainsItem, 1)
	p.SendMessage("You take the dwarf remains.")
	p83PlayerLine(p, "I had better take these remains.", 0)
	return true
}

func (d *dwarfCannonQuest) searchCrate(p *game.Player) bool {
	if d.stage(p) == dcStageFindLollk {
		d.rt.startTranscript(p, dcLollkNPC, dcPage,
			"the-dwarf-child-searching-the-crate-containing-lollk", nil)
	} else {
		p.SendMessage("You search the crate but find nothing.")
	}
	return true
}

func (d *dwarfCannonQuest) inspectCannon(p *game.Player) bool {
	if d.stage(p) < dcStageRepairCannon {
		return true
	}
	switch {
	case d.stage(p) >= dcStageCannonRepaired:
		p.SendMessage("This should work nicely now that I've fixed it.")
	case dcHas(p, dcToolkitItem):
		p.SendMessage("I guess I'd better fix it with the toolkit I was given.")
	default:
		p.SendMessage("The Black Guard sent Lawgof this cannon to help defend the mines against the goblins.")
	}
	return true
}

func (d *dwarfCannonQuest) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	action := strings.ToLower(event.Option)
	switch {
	case event.ObjectID >= dcRailingFirstID &&
		event.ObjectID < dcRailingFirstID+dcRailsRequired &&
		action == "inspect":
		event.Handled = d.repairRailing(event)
	case event.ObjectID == dcRemainsObject &&
		event.Location == dcRemainsTile && action == "take":
		event.Handled = d.takeRemains(p)
	case event.ObjectID == dcCrateObject &&
		event.Location == dcCrateTile && action == "search":
		event.Handled = d.searchCrate(p)
	case event.ObjectID == dcCannonObject && action == "inspect":
		event.Handled = d.inspectCannon(p)
	case event.ObjectID == dcMudPileObject &&
		event.Location == dcMudPileTile && action == "climb-over":
		p83MoveTo(p, dcOutsideCave)
		event.Handled = true
	}
}

// ---- cannon repair interface ----

type dcRepairSender interface {
	questSender
	SendInterfaceAnimation(uid, animationID int)
}

func dcRepairSenderOf(p *game.Player) dcRepairSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(dcRepairSender)
	return sender
}

func dcSelectCannonTool(p *game.Player, selected int) {
	sender := dcRepairSenderOf(p)
	for child, varbit := range dcToolVarbits {
		active := child == selected
		if sender != nil {
			value := 0
			if active {
				value = 1
			}
			sender.SendVarbit(varbit, value)
		}
		if p.Session != nil {
			model := dcToolModels[child][0]
			if active {
				model = dcToolModels[child][1]
			}
			// sendInterfaceRawModel (misthalin precedent:
			// content sends the widget-model packet).
			p.Session.SendPacket(protocol.EncodeWidgetSetModel(
				(dcCannonInterfaceGroup<<16)|child, model))
		}
	}
}

func (d *dwarfCannonQuest) useToolkitOnCannon(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.ObjectID != dcCannonObject || event.ItemID != dcToolkitItem {
		return
	}
	p := event.Player
	stage := d.stage(p)
	if stage < dcStageRepairCannon || stage >= dcStageCannonRepaired {
		return
	}
	if !dcHas(p, dcToolkitItem) {
		return
	}
	sender := dcRepairSenderOf(p)
	if sender != nil {
		for _, varbit := range []int{2235, 2236, 2237, dcCannonSafetyVarbit, dcCannonSpringVarbit} {
			sender.SendVarbit(varbit, 0)
		}
		sender.SendInterface(dcCannonInterfaceGroup)
	}
	dcSelectCannonTool(p, 0)
	if sender != nil {
		sender.SendInterfaceAnimation(
			(dcCannonInterfaceGroup<<16)|5, dcCannonIdleAnim)
	}
	event.Handled = true
}

func (d *dwarfCannonQuest) handleCannonRepairClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	group := event.ButtonID >> 16
	if event.HasGroupID {
		group = event.GroupID
	}
	stage := d.stage(p)
	if group != dcCannonInterfaceGroup ||
		stage < dcStageRepairCannon || stage > dcStageInspectedCannon ||
		p.GetInterfaceId() != dcCannonInterfaceGroup {
		return
	}
	child := event.ButtonID & 0xffff
	if event.HasChildID {
		child = event.ChildID
	}
	sender := dcRepairSenderOf(p)
	if _, isTool := dcToolVarbits[child]; isTool {
		dcSelectCannonTool(p, child)
		event.Handled = true
		return
	}
	part, isPart := dcPartNames[child]
	if !isPart || sender == nil ||
		sender.GetVarbit(dcPartRequiredTool[part]) != 1 {
		return
	}
	mechanism := (dcCannonInterfaceGroup << 16) | 5
	switch part {
	case "safety":
		sender.SendVarbit(dcCannonSafetyVarbit, 1)
		anim := dcCannonSafetyOnlyAnim
		if sender.GetVarbit(dcCannonSpringVarbit) == 1 {
			anim = dcCannonSafetyAnim
		}
		sender.SendInterfaceAnimation(mechanism, anim)
	case "spring":
		sender.SendVarbit(dcCannonSpringVarbit, 1)
		anim := dcCannonSpringAnim
		if sender.GetVarbit(dcCannonSafetyVarbit) == 1 {
			anim = dcCannonSafetyAnim
		}
		sender.SendInterfaceAnimation(mechanism, anim)
	case "gear":
		if sender.GetVarbit(dcCannonSafetyVarbit) != 1 ||
			sender.GetVarbit(dcCannonSpringVarbit) != 1 {
			return
		}
		sender.SendInterfaceRemoval()
		d.quest.SetStage(p, dcStageCannonRepaired)
		p.SendMessage("Well done! You've fixed the cannon! Better go and tell Captain Lawgof.")
	}
	dcSelectCannonTool(p, 0)
	event.Handled = true
}

// ---- dialogue actions ----

func (d *dwarfCannonQuest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "dTVH6M": // the hammer hand-out
		if event.NPCID == dcLawgofNPC {
			dcAddItem(p, dcHammerItem)
		}
	case "VYQQX5": // "The dwarf child runs off into the caverns."
		if d.stage(p) == dcStageFindLollk {
			d.quest.SetStage(p, dcStageReturnToLawgof)
		}
	case "09BKsq": // "The Dwarf Captain gives you another railing."
		if event.NPCID == dcLawgofNPC {
			dcAddItem(p, dcRailingItem)
		}
	case dcRemainsHandInID: // remains hand-in
		if event.NPCID != dcLawgofNPC {
			return
		}
		if d.stage(p) == dcStageFindCave && dcHas(p, dcRemainsItem) {
			p.Inventory().DeleteNumber(dcRemainsItem, 1)
			d.quest.SetStage(p, dcStageFindLollk)
		}
	case "dqO_5X": // "The Dwarf Captain gives you a tool kit."
		if event.NPCID != dcLawgofNPC || d.stage(p) != dcStageReturnToLawgof {
			return
		}
		if !p.Inventory().IsFull() {
			dcAddItem(p, dcToolkitItem)
			if dcHas(p, dcToolkitItem) {
				d.quest.SetStage(p, dcStageRepairCannon)
			}
		}
	case "R6x03x": // replacement toolkit
		if event.NPCID == dcLawgofNPC &&
			d.stage(p) >= dcStageRepairCannon &&
			d.stage(p) < dcStageCannonRepaired {
			dcAddItem(p, dcToolkitItem)
		}
	case "A9qG_N": // "You give the toolkit back to Captain Lawgof."
		if event.NPCID != dcLawgofNPC {
			return
		}
		if dcHas(p, dcToolkitItem) {
			p.Inventory().DeleteNumber(dcToolkitItem, 1)
		}
		if d.stage(p) == dcStageCannonRepaired {
			d.quest.SetStage(p, dcStageSpeakToNulodion)
		}
	case "udZI3D": // "The Cannon Engineer gives you some notes and a mould."
		if event.NPCID != dcNulodionNPC || d.stage(p) != dcStageSpeakToNulodion {
			return
		}
		missing := 0
		for _, id := range []int{dcNotesItem, dcMouldItem} {
			if !dcHas(p, id) {
				missing++
			}
		}
		if p.Inventory().GetFreeSlots() < missing {
			return
		}
		dcAddItem(p, dcNotesItem)
		dcAddItem(p, dcMouldItem)
		if dcHas(p, dcNotesItem) && dcHas(p, dcMouldItem) {
			d.quest.SetStage(p, dcStageReturnNotes)
		}
	case "vxwzuL": // lost notes replacement
		if event.NPCID == dcNulodionNPC && d.stage(p) == dcStageReturnNotes {
			dcAddItem(p, dcNotesItem)
		}
	case "3LMqqz": // lost ammo mould replacement
		if event.NPCID == dcNulodionNPC && d.stage(p) == dcStageReturnNotes {
			dcAddItem(p, dcMouldItem)
		}
	case dcCompleteStepID:
		if event.NPCID != dcLawgofNPC {
			return
		}
		if d.stage(p) < dcStageReturnNotes || d.quest.IsComplete(p) {
			return
		}
		if !dcHas(p, dcNotesItem) || !dcHas(p, dcMouldItem) {
			return
		}
		p.Inventory().DeleteNumber(dcNotesItem, 1)
		d.quest.Complete(p, CompleteOptions{})
	}
}

func (d *dwarfCannonQuest) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	mask := dcRailingMask(p)
	if sender := questSenderOf(p); sender != nil {
		for i := 0; i < dcRailsRequired; i++ {
			if mask&(1<<i) != 0 {
				sender.SendVarbit(dcRailingVarbits[i], 1)
			}
		}
	}
	d.rt.refreshQuestList(p, false)
}

func registerDwarfCannon(rt *runtime, api *plugins.Api) *dwarfCannonQuest {
	d := &dwarfCannonQuest{
		rt: rt, api: api,
		randFloat: rand.Float64,
		randInt:   rand.Intn,
	}
	rt.dwarfCannon = d
	d.quest = rt.registerQuest(api, QuestDef{
		Key:             "dwarf_cannon",
		Name:            "Dwarf Cannon",
		VarpID:          dcVarp,
		HasVarp:         true,
		VarpValue:       dcNativeProgress,
		StartedValue:    intPtr(dcStageRepairRailings),
		CompletionValue: intPtr(dcStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 750, Label: "Crafting"},
		},
		// Nulodion already supplies the mould; completion
		// retains it.
		ScrollItemID:    intPtr(dcMouldItem),
		RewardItemLabel: "An ammo mould",
		OtherRewards: []string{
			"Ability to use dwarf multicannons",
			"Ability to make cannonballs",
			"Black Guard membership",
		},
		BuildJournal: d.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			if opts.experience() {
				p.Skills().AddExperiences(game.SkillCrafting, 750)
			}
		},
	})

	api.PersistAttribute(dcRailsAttr, 0)
	api.PersistAttribute(dcRailsMaskAttr, 0)
	api.OnNpcDialogueVariant(d.selectVariant)
	api.OnNpcInteraction("Captain Lawgof",
		map[string]plugins.NpcInteractionHandler{"Talk-to": d.remindAboutLollk})
	api.OnNpcDialogueCondition(d.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", d.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", d.handleAction)
	api.OnObjectInteraction(d.handleObject)
	noted := false
	api.OnItemOnObject(d.useToolkitOnCannon,
		&plugins.ItemUseFilter{Noted: &noted})
	api.OnInterfaceActionClick(d.handleCannonRepairClick)
	api.OnPlayerLogin(d.handleLogin)
	return d
}
