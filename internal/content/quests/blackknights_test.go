// Black Knights' Fortress tests: variant matrix and
// conditions, the 12-QP gate and start/dossier lines,
// disguises and guard talk, passages (doors, wall, main
// door, grill, banquet warning), cabbage variants, the
// dossier explosion, the sabotage scene through stage 3,
// completion coins/lamps, and login recovery.
package quests

import (
	"testing"

	"osrs-go-server/internal/content/questrewardlamps"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type bkfObjectDef struct {
	id           int
	interactions []string
}

func (d bkfObjectDef) ID() int                   { return d.id }
func (d bkfObjectDef) Name() string              { return "Door" }
func (d bkfObjectDef) SizeX() int                { return 1 }
func (d bkfObjectDef) SizeY() int                { return 1 }
func (d bkfObjectDef) BlockingMask() int         { return 0 }
func (d bkfObjectDef) Interactions() []string    { return d.interactions }
func (d bkfObjectDef) IsClippedDecoration() bool { return false }

func bkfObjectEvent(p *game.Player, id int, loc game.Location, face int, option string) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, Object: game.NewGameObject(id, loc, 0, face, nil),
		Definition: bkfObjectDef{id: id, interactions: []string{option}},
		ObjectID:   id, ClickType: 1, Option: option, HasOption: true, Location: loc,
	}
}

func TestBlackKnightsVariantsGateAndStart(t *testing.T) {
	h := newHarness(t)
	b := h.rt.blackKnights
	p, session := newTestPlayer("bkfstart")

	variant := func(npcID int) string {
		got := b.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
		if got == nil {
			return ""
		}
		return got.Variant
	}
	if got := variant(sirAmikVarzeNPCID); got != bkfVariantStart {
		t.Fatalf("amik 0 = %q", got)
	}
	if got := variant(sturdyDoorGuardNPCID); got != bkfVariantGuardPlain {
		t.Fatalf("guard plain = %q", got)
	}
	// 12-QP gate.
	if !b.handleAmik(&plugins.NpcInteractionEvent{Player: p, NpcID: sirAmikVarzeNPCID}) {
		t.Fatal("amik gate not handled")
	}
	// Start line with enough QP: stage + dossier.
	p.SetAttribute(questPointsAttribute, 12)
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: sirAmikVarzeNPCID,
		Text: "Good luck! Let me know how you get on."}
	b.handleDialogueLine(line)
	if line.Before == nil {
		t.Fatal("start line no Before")
	}
	line.Before()
	if b.quest.GetStage(p) != 1 || p.Inventory().GetAmount(dossierItemID) != 1 {
		t.Fatalf("stage %d dossier %d", b.quest.GetStage(p), p.Inventory().GetAmount(dossierItemID))
	}
	if !session.hasMessage("You've started a new quest: <col=081190>Black Knights' Fortress</col>") {
		t.Fatalf("start message missing: %v", session.messages)
	}
	if got := variant(sirAmikVarzeNPCID); got != bkfVariantAmikAgain {
		t.Fatalf("amik 1 = %q", got)
	}
	b.quest.SetStage(p, blackKnightsStageSabotage)
	if got := variant(sirAmikVarzeNPCID); got != bkfVariantReport {
		t.Fatalf("amik 2 = %q", got)
	}
	b.quest.SetStage(p, blackKnightsStageReturn)
	if got := variant(sirAmikVarzeNPCID); got != bkfVariantReturn {
		t.Fatalf("amik 3 = %q", got)
	}
	b.quest.SetStage(p, blackKnightsStageComplete)
	if got := variant(sirAmikVarzeNPCID); got != "" {
		t.Fatalf("amik complete = %q, want nil", got)
	}
	// Conditions.
	ask := func(text string) *bool {
		return b.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: sirAmikVarzeNPCID},
			Text:               text,
		})
	}
	if got := ask("If the player has lost their dossier:"); got == nil || *got {
		t.Fatalf("lost dossier = %v, want false (held)", got)
	}
	if got := ask("unrelated"); got != nil {
		t.Fatalf("unrelated = %v, want nil", *got)
	}
	// Menu warning.
	menu := &game.NpcDialogueMenuEvent{Player: p, NPCID: sirAmikVarzeNPCID,
		Prompt: "Start the Black Knights' Fortress quest?"}
	b.warnBeforeStart(menu)
	if menu.Warning == "" {
		t.Fatal("menu warning missing")
	}
	// Journal tails.
	if lines := b.journal(p, b.quest, 4, nil); lines[len(lines)-1] != "2500gp" {
		t.Fatalf("complete journal tail = %v", lines)
	}
	if lines := b.journal(p, b.quest, 0, nil); len(lines) != 4 {
		t.Fatalf("stage0 journal = %v", lines)
	}
}

func TestBlackKnightsDisguiseGuardsAndDoors(t *testing.T) {
	h := newHarness(t)
	b := h.rt.blackKnights
	p, _ := newTestPlayer("bkfdoors")
	b.quest.SetStage(p, 1)
	var started []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		req.Handled = true
		started = append(started, req)
	}

	// Guard disguise variants.
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(bronzeMedHelmItemID, 1))
	p.Equipment().SetItem(game.BodySlot, game.NewItem(ironChainbodyItemID, 1))
	if !bkfDisguised(p) || bkfGuardVariant(p) != bkfVariantGuardDisguised {
		t.Fatal("guard disguise not recognised")
	}
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(blackFullHelmItemID, 1))
	p.Equipment().SetItem(game.BodySlot, game.NewItem(blackPlatebodyItemID, 1))
	p.Equipment().SetItem(game.LegSlot, game.NewItem(blackPlateskirtItemID, 1))
	if bkfGuardVariant(p) != bkfVariantGuardKnight {
		t.Fatal("black knight disguise not recognised")
	}
	if !b.handleGuardInteraction(&plugins.NpcInteractionEvent{
		Player: p, NpcID: sturdyDoorGuardNPCID, Action: "Talk-to"}) {
		t.Fatal("guard talk not handled")
	}
	if len(started) != 1 || started[0].Variant != bkfVariantGuardKnight {
		t.Fatalf("guard transcript = %+v", started)
	}

	// Sturdy door from the south undisguised: guard line.
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(-1, 0))
	doorLoc := game.Location{X: 3016, Y: 3513, Z: 0}
	game.MovePlayerTo(p, game.Location{X: 3016, Y: 3512, Z: 0})
	ev := bkfObjectEvent(p, fortressEntranceDoorID, doorLoc, 1, "Open")
	b.handleFortressObject(ev)
	if !ev.Handled || len(started) != 2 || started[1].Variant != bkfVariantDoorMain {
		t.Fatalf("sturdy door refusal = handled %v started %d", ev.Handled, len(started))
	}
	// Disguised: crosses, open locs placed, shut after 2 ticks.
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(bronzeMedHelmItemID, 1))
	p.Equipment().SetItem(game.BodySlot, game.NewItem(ironChainbodyItemID, 1))
	before := len(h.objects)
	ev = bkfObjectEvent(p, fortressEntranceDoorID, doorLoc, 1, "Open")
	b.handleFortressObject(ev)
	if !ev.Handled || len(h.objects) != before+2 {
		t.Fatalf("cross objects = %d, want +2", len(h.objects)-before)
	}
	if dest, ok := p.MovementQueue().GetDestination(); !ok || dest.Y != 3514 {
		t.Fatalf("cross dest = %v %v, want y 3514", dest, ok)
	}
	h.processTicks(2)
	if len(h.objects) != before+3 || h.objects[len(h.objects)-1].ID() != fortressEntranceDoorID {
		t.Fatalf("passage did not shut: %v", h.objects)
	}

	// Main door never opens; wrong tile falls through.
	main := bkfObjectEvent(p, largeDoor3ID,
		game.Location{X: blackKnightsMainDoorX, Y: 3515, Z: 0}, 0, "Open")
	b.handleMainDoor(main)
	if !main.Handled {
		t.Fatal("main door not handled")
	}
	other := bkfObjectEvent(p, largeDoor3ID, game.Location{X: 3000, Y: 3515, Z: 0}, 0, "Open")
	b.handleMainDoor(other)
	if other.Handled {
		t.Fatal("other large door handled")
	}

	// Route: grill own tile; passage side tile.
	grill := &plugins.ObjectRouteEvent{Player: p, ObjectID: listeningGrillID,
		Object:         game.NewGameObject(listeningGrillID, game.Location{X: 3030, Y: 3507, Z: 1}, 0, 0, nil),
		SourceLocation: game.Location{X: 3029, Y: 3507, Z: 1}}
	b.routeFortressPassage(grill)
	if grill.Destination == nil || grill.Destination.X != 3030 {
		t.Fatalf("grill route = %v", grill.Destination)
	}
	route := &plugins.ObjectRouteEvent{Player: p, ObjectID: fortressEntranceDoorID,
		Object:         game.NewGameObject(fortressEntranceDoorID, doorLoc, 0, 1, nil),
		SourceLocation: game.Location{X: 3016, Y: 3510, Z: 0}}
	b.routeFortressPassage(route)
	if route.Destination == nil || route.Destination.Y != 3513 {
		t.Fatalf("passage route = %v, want own tile", route.Destination)
	}
}

func TestBlackKnightsBanquetGrillAndCabbage(t *testing.T) {
	h := newHarness(t)
	b := h.rt.blackKnights
	p, _ := newTestPlayer("bkfbanquet")
	b.quest.SetStage(p, 1)
	var started []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		req.Handled = true
		started = append(started, req)
	}
	// Banquet door from the west: warning transcript.
	doorLoc := game.Location{X: 3025, Y: 3503, Z: 0}
	game.MovePlayerTo(p, game.Location{X: 3024, Y: 3503, Z: 0})
	ev := bkfObjectEvent(p, banquetHallDoorID, doorLoc, 2, "Open")
	b.handleFortressObject(ev)
	if !ev.Handled || b.pendingCross[p] == nil ||
		len(started) != 1 || started[0].Variant != bkfVariantDoorMeeting {
		t.Fatalf("banquet warning = handled %v pending %v", ev.Handled, b.pendingCross[p])
	}
	// Backing out forgets the door.
	b.handleBanquetChoice(&game.NpcDialogueChoiceEvent{Player: p, Option: "No, I'd better not."})
	if b.pendingCross[p] != nil {
		t.Fatal("pending cross not forgotten")
	}
	// Going in: line After crosses and alerts the knight.
	knight := game.NewNPC(999, game.Location{X: 3027, Y: 3503, Z: 0})
	h.rt.npcsFunc = func() []*game.NPC { return []*game.NPC{knight} }
	h.rt.npcName = func(id int, pl *game.Player) string {
		if id == 999 {
			return banquetKnightName
		}
		return ""
	}
	ev = bkfObjectEvent(p, banquetHallDoorID, doorLoc, 2, "Open")
	b.handleFortressObject(ev)
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: banquetDoorGuardNPCID}
	line.Step.PlayerText = banquetGoingInLine
	b.handleDialogueLine(line)
	if line.After == nil {
		t.Fatal("going-in line no After")
	}
	line.After()
	if b.pendingCross[p] != nil {
		t.Fatal("pending cross not consumed")
	}
	if text, _, ok := knight.LastForceChat(); !ok || text != "Die, intruder!" {
		t.Fatalf("knight chat = %q %v", text, ok)
	}

	// Grill at stage 1, then witch line advances to 2.
	grill := bkfObjectEvent(p, listeningGrillID,
		game.Location{X: 3030, Y: 3507, Z: 1}, 0, "Listen-at")
	b.handleFortressObject(grill)
	if !grill.Handled {
		t.Fatal("grill not handled")
	}
	h.processTicks(2)
	if got := started[len(started)-1].Variant; got != bkfVariantGrill {
		t.Fatalf("grill variant = %q", got)
	}
	witchLine := &game.NpcDialogueLineEvent{Player: p, NPCID: fortressWitchNPCID,
		Text: "Yeth, Mithtreth."}
	b.handleDialogueLine(witchLine)
	witchLine.After()
	if b.quest.GetStage(p) != blackKnightsStageSabotage {
		t.Fatalf("stage after grill = %d, want 2", b.quest.GetStage(p))
	}

	// Cabbage variants at stage 2.
	p.Inventory().Adds(cabbageItemID, 1)
	use := &plugins.ItemOnObjectEvent{Player: p, ObjectID: cabbageHoleID, ItemID: cabbageItemID}
	b.handleItemOnHole(use)
	if !use.Handled || started[len(started)-1].Variant != bkfVariantCabbageNormal {
		t.Fatalf("normal cabbage variant = %q", started[len(started)-1].Variant)
	}
	use = &plugins.ItemOnObjectEvent{Player: p, ObjectID: cabbageHoleID, ItemID: draynorCabbageItemID}
	b.handleItemOnHole(use)
	if started[len(started)-1].Variant != bkfVariantCabbageDraynor {
		t.Fatalf("draynor cabbage variant = %q", started[len(started)-1].Variant)
	}
	use = &plugins.ItemOnObjectEvent{Player: p, ObjectID: cabbageHoleID, ItemID: 995}
	b.handleItemOnHole(use)
	if started[len(started)-1].Variant != bkfVariantCabbageBefore {
		t.Fatalf("other item variant = %q", started[len(started)-1].Variant)
	}
}

func TestBlackKnightsDossierExplosion(t *testing.T) {
	h := newHarness(t)
	b := h.rt.blackKnights
	p, _ := newTestPlayer("bkfdossier")
	p.Inventory().Adds(dossierItemID, 1)
	ev := &plugins.PluginItemActionEvent{Player: p, ItemID: dossierItemID, Option: "Read"}
	b.handleDossierRead(ev)
	if !ev.Handled || !b.reading[p] {
		t.Fatal("dossier read not started")
	}
	h.processTicks(8)
	if p.Inventory().GetAmount(dossierItemID) != 0 {
		t.Fatal("dossier did not explode")
	}
	h.processTicks(1)
	if b.reading[p] || p.MovementQueue().IsMovementBlocked() {
		t.Fatal("dossier read did not release")
	}
}

func TestBlackKnightsSabotageSceneAndComplete(t *testing.T) {
	h := newHarness(t)
	b := h.rt.blackKnights
	p, session := newTestPlayer("bkfscene")
	b.quest.SetStage(p, blackKnightsStageSabotage)
	p.SetAttribute(questPointsAttribute, 12)
	p.Inventory().Adds(cabbageItemID, 1)
	game.MovePlayerTo(p, game.Location{X: 3031, Y: 3506, Z: 1})
	var started []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		req.Handled = true
		started = append(started, req)
	}

	start := &game.NpcDialogueActionEvent{Player: p, NPCID: fortressWitchNPCID, StepID: "lUsX9u"}
	b.handleDialogueAction(start)
	if !start.Handled || b.scenes[p] == nil ||
		p.Inventory().GetAmount(cabbageItemID) != 0 ||
		attrInt(p.GetAttribute(blackKnightsSceneAttr)) != 1 {
		t.Fatal("sabotage scene did not start")
	}
	h.processTicks(9)
	state := b.scenes[p]
	if state == nil || state.cat == nil || state.witch == nil || state.captain == nil {
		t.Fatal("scene actors not spawned")
	}
	if len(session.cameraMoves) == 0 {
		t.Fatal("scene camera not sent")
	}
	h.processTicks(14) // tick 23: resume after lUsX9u
	if len(started) == 0 || started[len(started)-1].Variant != bkfVariantCabbageNormal {
		t.Fatalf("scene resume = %+v", started)
	}
	// Splash beat.
	splash := &game.NpcDialogueActionEvent{Player: p, NPCID: fortressWitchNPCID, StepID: "Ug7RZ1"}
	b.handleDialogueAction(splash)
	if !splash.Handled {
		t.Fatal("splash not handled")
	}
	h.processTicks(7)
	// Meow: return + stage 3.
	meow := &game.NpcDialogueLineEvent{Player: p, NPCID: fortressWitchNPCID, Text: "Meow!"}
	b.handleDialogueLine(meow)
	if meow.After == nil || meow.SpeakerID == nil || *meow.SpeakerID != blackCatNPCID {
		t.Fatal("meow line not bound")
	}
	meow.After()
	h.processTicks(8)
	if b.quest.GetStage(p) != blackKnightsStageReturn {
		t.Fatalf("stage after scene = %d, want 3", b.quest.GetStage(p))
	}
	if b.scenes[p] != nil || attrInt(p.GetAttribute(blackKnightsSceneAttr)) != 0 {
		t.Fatal("scene not cleaned up")
	}
	if at := p.Location(); at.X != 3031 || at.Y != 3506 || at.Z != 1 {
		t.Fatalf("return tile = %v", at)
	}

	// Completion: coins + two lamps + 3 QP.
	done := &game.NpcDialogueActionEvent{Player: p, NPCID: sirAmikVarzeNPCID, StepID: questCompleteStepID}
	b.handleDialogueAction(done)
	if !done.Handled || !done.End || !b.quest.IsComplete(p) {
		t.Fatal("quest not completed")
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != blackKnightsRewardCoins {
		t.Fatalf("coins = %d, want 2500", got)
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 15 {
		t.Fatalf("quest points = %d, want 15", got)
	}
	lamps := h.findEmitted(questrewardlamps.GiveEventName)
	if len(lamps) != 1 {
		t.Fatalf("lamp grants = %d, want 1", len(lamps))
	}
	req, ok := lamps[0].(*questrewardlamps.GiveRequest)
	if !ok || req.Lamp != "BLACK_KNIGHTS_FORTRESS" || req.Count != 2 {
		t.Fatalf("lamp request = %+v", lamps[0])
	}
}

func TestBlackKnightsLoginRecovery(t *testing.T) {
	h := newHarness(t)
	b := h.rt.blackKnights
	p, _ := newTestPlayer("bkflogin")
	p.SetAttribute(blackKnightsSceneAttr, 1)
	b.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if at := p.Location(); at.X != 3031 || at.Y != 3506 || at.Z != 1 {
		t.Fatalf("recovery tile = %v", at)
	}
	if attrInt(p.GetAttribute(blackKnightsSceneAttr)) != 0 {
		t.Fatal("scene attribute not cleared")
	}
}
