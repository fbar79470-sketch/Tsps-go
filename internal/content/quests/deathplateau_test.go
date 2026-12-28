package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func dpVariant(q *deathPlateau, p *game.Player, npcID int) string {
	return p81VariantOf(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: npcID,
	}))
}

func dpMessage(p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	return &game.NpcDialogueActionEvent{
		Player: p, NPCID: npcID, StepID: stepID, Kind: "message",
	}
}

// dpStubGamevals resolves the gamble/scroll interfaces
// and dice seqs deterministically.
func dpStubGamevals(h *harness) {
	components := map[string]int{}
	next := 1
	h.rt.gamevals = func(kind, name string) (int, bool) {
		switch kind {
		case "interface":
			if name == dpGambleGroupName {
				return 999, true
			}
			return 998, true
		case "component":
			if id, ok := components[name]; ok {
				return id, true
			}
			group := 999
			if strings.HasPrefix(name, dpCombinationScroll) {
				group = 998
			}
			id := group<<16 | next
			next++
			components[name] = id
			return id, true
		case "seq":
			return 5000, true
		}
		return 0, false
	}
}

// TestDeathPlateauQuest: start through scouted to the
// Denulth hand-in, reward and the climbing-boots equip
// gate.
func TestDeathPlateauQuest(t *testing.T) {
	h := newHarness(t)
	dpStubGamevals(h)
	manager := game.NewGroundItemManager(game.GroundItemManagerConfig{})
	h.hub.SetItemOnGroundManager(manager)
	q := h.rt.deathPlateau
	if q == nil {
		t.Fatal("Death Plateau not registered")
	}
	p, sess := newTestPlayer("plateau")

	// Climbing boots refuse before the quest.
	refused := &CanEquipRequest{Player: p, ItemID: dpClimbingItem, Allow: true}
	h.rt.checkEquipment(refused)
	if refused.Allow || len(refused.Messages) != 2 ||
		refused.Messages[1] != "You need to complete the Death Plateau quest first." {
		t.Fatalf("climbing boots gate = %+v", refused)
	}
	if got := dpVariant(q, p, 4083); got !=
		"/getting-started-talking-to-denulth" {
		t.Fatalf("Denulth start variant = %s", got)
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 4083, Hook: dpStartHook,
	})
	if q.stage(p) != dpStageStarted {
		t.Fatalf("stage = %d", q.stage(p))
	}
	_ = dpVariant(q, p, dpEohricNPC)
	if q.stage(p) != dpStageEohric {
		t.Fatalf("Eohric stage = %d", q.stage(p))
	}
	_ = dpVariant(q, p, dpHaroldNPC)
	if q.stage(p) != dpStageHarold {
		t.Fatalf("Harold stage = %d", q.stage(p))
	}
	if got := dpVariant(q, p, dpEohricNPC); got !=
		"/finding-the-combination-talking-to-eohric-after-talking-to-harold" {
		t.Fatalf("Eohric weakness variant = %s", got)
	}
	if q.stage(p) != dpStageWeakness {
		t.Fatalf("weakness stage = %d", q.stage(p))
	}
	// Ale, then a Blurberry special makes him drunk.
	p.Inventory().Adds(dpAleItem, 1)
	q.handleAction(dpMessage(p, dpHaroldNPC, "_ELP6x"))
	if q.stage(p) != dpStageAle ||
		p.Inventory().GetAmount(dpAleItem) != 0 {
		t.Fatal("ale hand-in failed")
	}
	p.Inventory().Adds(dpBlurberryItem, 1)
	q.handleAction(dpMessage(p, dpHaroldNPC, dpGiveBlurberryStep))
	if !q.drunk(p) || p.Inventory().GetAmount(dpBlurberryItem) != 0 {
		t.Fatal("blurberry hand-in failed")
	}
	// IOU, then read it into the combination.
	q.handleAction(dpMessage(p, dpHaroldNPC, "4p9H2-"))
	if q.stage(p) != dpStageIOU ||
		p.Inventory().GetAmount(dpIOUItem) != 1 {
		t.Fatal("IOU not given")
	}
	q.handleAction(dpMessage(p, dpHaroldNPC, dpReadIOUStep))
	if q.stage(p) != dpStageCombo || !q.hasCombination(p) ||
		p.Inventory().GetAmount(dpIOUItem) != 0 {
		t.Fatal("combination not read")
	}
	// Stone balls in the Wiki arrangement unlock the room.
	for _, ball := range dpBallIDs {
		p.Inventory().Adds(ball, 1)
	}
	for key, ball := range dpBallSolution {
		parts := strings.Split(key, ",")
		x := atoiForTest(parts[0])
		y := atoiForTest(parts[1])
		loc := game.Location{X: x, Y: y, Z: 0}
		if !q.placeBall(&plugins.ItemOnObjectEvent{
			Player: p, ObjectID: 3676, ItemID: ball, Location: loc,
		}) {
			t.Fatalf("place ball %d at %s refused", ball, key)
		}
	}
	if q.stage(p) != dpStageRoom {
		t.Fatalf("puzzle stage = %d, balls %v", q.stage(p), q.dpBalls(p))
	}
	if !sess.hasMessage("The equipment room door has unlocked.") {
		t.Fatal("unlock message missing")
	}
	if len(manager.Items()) != 5 {
		t.Fatalf("placed ground balls = %d", len(manager.Items()))
	}
	// Saba, Tenzing's climbing boots, Dunstan.
	if got := dpVariant(q, p, dpSabaNPC); got !=
		"/new-route-up-death-plateau-talking-to-saba" {
		t.Fatalf("Saba variant = %s", got)
	}
	if q.stage(p) != dpStageSaba {
		t.Fatalf("Saba stage = %d", q.stage(p))
	}
	q.handleAction(dpMessage(p, dpTenzingNPC, "aZ5-DY"))
	if q.stage(p) != dpStageClimbing ||
		p.Inventory().GetAmount(dpClimbingItem) != 1 {
		t.Fatal("climbing boots not given")
	}
	_ = dpVariant(q, p, dpDunstanNPC)
	if q.stage(p) != dpStageDunstan {
		t.Fatalf("Dunstan stage = %d", q.stage(p))
	}
	// Certificate round-trip, then spiked boots.
	q.handleAction(dpMessage(p, 4083, "KZG0PG"))
	if !q.hasCertificate(p) || !p83AttrBool(p, dpCertIssuedAttr) {
		t.Fatal("certificate not issued")
	}
	q.handleAction(dpMessage(p, dpDunstanNPC, dpGiveCertStep))
	if q.hasCertificate(p) || !p83AttrBool(p, dpCertDelivAttr) {
		t.Fatal("certificate not delivered")
	}
	p.Inventory().Adds(dpIronBarItem, 1)
	q.handleAction(dpMessage(p, dpDunstanNPC, "AuWfYt"))
	if q.stage(p) != dpStageBoots ||
		p.Inventory().GetAmount(dpSpikedItem) != 1 ||
		p.Inventory().GetAmount(dpClimbingItem) != 0 ||
		p.Inventory().GetAmount(dpIronBarItem) != 0 {
		t.Fatal("spiked boots conversion failed")
	}
	// Map exchange: spiked boots + 10 bread + 10 trout.
	p.Inventory().Adds(dpBreadItem, dpTenzingSupplyAmount)
	p.Inventory().Adds(dpTroutItem, dpTenzingSupplyAmount)
	q.handleAction(dpMessage(p, dpTenzingNPC, "yDYvE0"))
	if q.stage(p) != dpStageMap || !q.hasMap(p) ||
		p.Inventory().GetAmount(dpSpikedItem) != 0 ||
		p.Inventory().GetAmount(dpBreadItem) != 0 ||
		p.Inventory().GetAmount(dpTroutItem) != 0 {
		t.Fatal("map exchange failed")
	}
	// Denulth refuses the report before scouting.
	if !q.guardFinalReport(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 4083, ClickType: 1, Action: "Talk-to",
	}) {
		t.Fatal("final report not guarded before scouting")
	}
	// Scout the path.
	p83MoveTo(p, game.Location{X: 2865, Y: 3609, Z: 0})
	q.scoutPath(p)
	if q.stage(p) != dpStageScouted {
		t.Fatalf("scouted stage = %d", q.stage(p))
	}
	if q.guardFinalReport(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 4083, ClickType: 1, Action: "Talk-to",
	}) {
		t.Fatal("final report guarded after scouting")
	}
	// Hand in map + combination, then complete.
	q.handleAction(dpMessage(p, 4083, dpGiveMapStep))
	q.handleAction(dpMessage(p, 4083, dpGiveComboStep))
	if q.hasMap(p) || q.hasCombination(p) || !q.readyToFinish(p) {
		t.Fatal("hand-in did not ready completion")
	}
	attackXP := p.Skills().Experience(game.SkillAttack)
	q.handleAction(dpMessage(p, 4083, "-0mf7N"))
	if !q.quest.IsComplete(p) {
		t.Fatalf("not complete, stage %d", q.stage(p))
	}
	if got := p.Skills().Experience(game.SkillAttack); got != attackXP+dpAttackXP {
		t.Fatalf("attack XP = %d", got)
	}
	if p.Inventory().GetAmount(dpSteelClawsItem) != 1 {
		t.Fatal("steel claws reward missing")
	}
	if points := attrInt(p.GetAttribute(questPointsAttribute)); points != 1 {
		t.Fatalf("quest points = %d", points)
	}
	// Boots equip now; Tenzing sells replacements.
	allowed := &CanEquipRequest{Player: p, ItemID: dpClimbingItem, Allow: true}
	h.rt.checkEquipment(allowed)
	if !allowed.Allow {
		t.Fatal("climbing boots still gated after completion")
	}
	if got := dpVariant(q, p, dpTenzingNPC); got !=
		"Tenzing/after-death-plateau" {
		t.Fatalf("Tenzing post-quest variant = %s", got)
	}
	p.Inventory().Adds(dpCoinsItem, dpClimbingBootsPrice)
	q.handleAction(dpMessage(p, dpTenzingNPC, "FgkYXO"))
	if p.Inventory().GetAmount(dpClimbingItem) != 1 ||
		p.Inventory().GetAmount(dpCoinsItem) != 0 {
		t.Fatal("replacement boots purchase failed")
	}
	journal := q.journal(p, q.quest, q.stage(p), nil)
	if len(journal) != 4 || journal[3] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal = %v", journal)
	}
}

func atoiForTest(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// TestDeathPlateauGamble: wager prompt, roll, Harold
// bankrupted into the IOU, outro and finish variant.
func TestDeathPlateauGamble(t *testing.T) {
	h := newHarness(t)
	dpStubGamevals(h)
	q := h.rt.deathPlateau
	p, sess := newTestPlayer("gambler")
	q.quest.SetStage(p, dpStageAle)
	p.Inventory().Adds(dpCoinsItem, 500)

	// Input step arms the amount prompt.
	input := &game.NpcDialogueActionEvent{
		Player: p, NPCID: dpHaroldNPC,
		Step: definition.DialogueStep{Type: "input"},
	}
	q.handleAction(input)
	if !input.Handled || !input.End ||
		p.GetEnteredAmountAction() == nil {
		t.Fatal("wager prompt not armed")
	}
	// Wager 101: a win bankrupts Harold (bank 100).
	p.GetEnteredAmountAction().Execute(101)
	gamble := q.gambles[p]
	if gamble == nil || gamble.phase != "offer" || gamble.amount != 101 {
		t.Fatalf("gamble after wager = %+v", gamble)
	}
	// Harold rolls 1+1, the player 6+6.
	rolls := []int{1, 1, 6, 6}
	q.rollDie = func() int {
		roll := rolls[0]
		rolls = rolls[1:]
		return roll
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: dpHaroldNPC,
		Action: "open_interface", Target: dpGambleInterface,
	})
	if gamble.phase != "roll" ||
		p.Inventory().GetAmount(dpCoinsItem) != 399 {
		t.Fatalf("gamble open: phase %s coins %d",
			gamble.phase, p.Inventory().GetAmount(dpCoinsItem))
	}
	if len(sess.interfaces) == 0 || sess.interfaces[len(sess.interfaces)-1] != 999 {
		t.Fatalf("gamble interface sends = %v", sess.interfaces)
	}
	p.SetInterfaceId(999)
	q.gambleClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: q.gambleComponent("roll_button"),
	})
	if gamble.phase != "result" || !gamble.won || !gamble.outOfMoney {
		t.Fatalf("gamble result = %+v", gamble)
	}
	// Stake back + Harold's whole bank; IOU owed.
	if got := p.Inventory().GetAmount(dpCoinsItem); got != 600 {
		t.Fatalf("coins after win = %d", got)
	}
	if q.gambleBank(p) != 0 || !p83AttrBool(p, dpGambleIOUAttr) {
		t.Fatal("Harold not bankrupted into the IOU")
	}
	// Continue plays the finish variant; the IOU lands.
	started := ""
	h.startHandled = func(req *game.StartNamedRequest) {
		started = req.VariantPage + "/" + req.Variant
		req.Handled = true
	}
	q.gambleClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: q.gambleComponent("continue_button"),
	})
	if gamble.phase != "outro" ||
		started != dpPage+"/"+dpGambleFinishVar {
		t.Fatalf("gamble outro: phase %s started %q", gamble.phase, started)
	}
	q.handleAction(dpMessage(p, dpHaroldNPC, "MBm6Sz"))
	if q.stage(p) != dpStageIOU ||
		p.Inventory().GetAmount(dpIOUItem) != 1 ||
		p83AttrBool(p, dpGambleIOUAttr) {
		t.Fatal("gamble IOU hand-out failed")
	}
	// Conditions read the finished gamble.
	answer := q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: dpHaroldNPC,
		},
		Text: "If Harold is out of money:",
	})
	if answer == nil || !*answer {
		t.Fatal("out-of-money condition should be true")
	}
	// Closing the interface outside outro forgets it.
	q.closeGamble(game.InterfaceClosedEvent{Player: p, InterfaceID: 999})
	if q.gambles[p] == nil {
		t.Fatal("outro gamble forgotten on close")
	}
	gamble.phase = "result"
	q.closeGamble(game.InterfaceClosedEvent{Player: p, InterfaceID: 999})
	if q.gambles[p] != nil {
		t.Fatal("gamble not forgotten on close")
	}
}

// TestDeathPlateauLegs: doors, stairs, drink, scroll,
// ball pickup, conditions.
func TestDeathPlateauLegs(t *testing.T) {
	h := newHarness(t)
	dpStubGamevals(h)
	manager := game.NewGroundItemManager(game.GroundItemManagerConfig{})
	h.hub.SetItemOnGroundManager(manager)
	q := h.rt.deathPlateau
	p, sess := newTestPlayer("plateaulegs")
	q.quest.SetStage(p, dpStageWeakness)

	// Equipment door locked before the puzzle.
	door := &doors.DoorToggleEvent{
		Player: p, ObjectID: dpEquipmentDoorObj,
		Location: game.Location{X: 2897, Y: 3560, Z: 0},
	}
	q.guardQuestDoors(door)
	if !door.Handled ||
		!sess.hasMessage("The equipment room door is locked. I should read the combination and arrange the stone balls.") {
		t.Fatal("equipment door not guarded")
	}
	// Harold's door knocks from the corridor side.
	p83MoveTo(p, game.Location{X: 2906, Y: 3544, Z: 1})
	knock := &doors.DoorToggleEvent{
		Player: p, ObjectID: dpHaroldDoorObj, Location: dpHaroldDoorTile,
		Object: game.NewGameObject(dpHaroldDoorObj, dpHaroldDoorTile, 0, 0, nil),
	}
	q.guardQuestDoors(knock)
	if !knock.Handled {
		t.Fatal("Harold door knock not claimed")
	}
	// Leaving (south side) is not claimed.
	p83MoveTo(p, game.Location{X: 2906, Y: 3542, Z: 1})
	leave := &doors.DoorToggleEvent{
		Player: p, ObjectID: dpHaroldDoorObj, Location: dpHaroldDoorTile,
	}
	q.guardQuestDoors(leave)
	if leave.Handled {
		t.Fatal("leaving Harold's room claimed as a knock")
	}
	// Stairs claim with the captured destination.
	claim := &ladders.ClimbClaimEvent{
		Player: p, ObjectID: 4626,
		Object: game.NewGameObject(4626,
			game.Location{X: 2897, Y: 3566, Z: 0}, 10, 0, nil),
	}
	q.walkQuestStairs(claim)
	if !claim.Handled {
		t.Fatal("castle stairs not claimed")
	}
	// Ale on Harold plays the weakness variant.
	started := ""
	h.startHandled = func(req *game.StartNamedRequest) {
		started = req.VariantPage + "/" + req.Variant
		req.Handled = true
	}
	p.Inventory().Adds(dpAleItem, 1)
	drink := &plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: dpHaroldNPC, ItemID: dpAleItem,
		Slot: p.Inventory().GetSlotForItemID(dpAleItem),
	}
	q.useDrinkOnHarold(drink)
	if !drink.Handled || started !=
		dpPage+"/finding-the-combination-talking-to-harold-after-learning-his-weakness" {
		t.Fatalf("ale on Harold: handled %v started %q", drink.Handled, started)
	}
	// Combination scroll opens with its three lines.
	p.Inventory().Adds(dpCombinationItm, 1)
	if !q.readCombination(&plugins.PluginItemActionEvent{
		Player: p, ItemID: dpCombinationItm,
		Slot: p.Inventory().GetSlotForItemID(dpCombinationItm),
	}) {
		t.Fatal("combination read refused")
	}
	found := 0
	for _, send := range sess.strings {
		for _, line := range dpCombinationText {
			if send.text == line {
				found++
			}
		}
	}
	if found != 3 {
		t.Fatalf("scroll lines sent = %d", found)
	}
	// Placed ball pickup returns it and clears the tile.
	q.quest.SetStage(p, dpStageCombo)
	p.Inventory().Adds(dpBallIDs[0], 1)
	loc := game.Location{X: 2894, Y: 3563, Z: 0}
	if !q.placeBall(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: 3677, ItemID: dpBallIDs[0], Location: loc,
	}) {
		t.Fatal("ball placement refused")
	}
	ground := manager.GetGroundItem(p.Username, dpBallIDs[0], loc)
	if ground == nil {
		t.Fatal("placed ball not on the ground")
	}
	pickup := &plugins.GroundItemPickupEvent{
		Player: p, GroundItem: ground,
		GroundItemID: dpBallIDs[0], Location: loc,
	}
	q.takePlacedBall(pickup)
	if !pickup.Handled ||
		p.Inventory().GetAmount(dpBallIDs[0]) != 1 ||
		len(q.dpBalls(p)) != 0 {
		t.Fatal("placed ball pickup failed")
	}
	// Conditions: supplies missing.
	answer := q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: dpTenzingNPC,
		},
		Text: "If the player is missing spiked boots, bread, and trout:",
	})
	if answer == nil || !*answer {
		t.Fatal("missing-supplies condition should be true")
	}
}
