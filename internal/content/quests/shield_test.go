// Shield of Arrav tests: variant/condition matrix,
// start/book/directions, Baraek and Charlie payments,
// both gang tasks and hand-ins, Jonny's report drop, the
// gang doors, chest/cupboard halves, curator certificate
// halves and replacement, certificate combine/inspect/
// read, item-on-player handover and trade eligibility,
// completion coins/lamp, and the journal.
package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/questrewardlamps"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func shieldVariantOf(s *shield, p *game.Player, npcID int) string {
	got := s.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if got == nil {
		return ""
	}
	if got.Page != shieldPage {
		return "wrong-page:" + got.Page
	}
	return got.Variant
}

func shieldAction(s *shield, p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
	s.handleDialogueAction(event)
	return event
}

func TestShieldStartBookAndPayments(t *testing.T) {
	h := newHarness(t)
	s := h.rt.shield
	p, session := newTestPlayer("shieldstart")

	if got := shieldVariantOf(s, p, 4242); got != "shared-starting-talking-to-reldo" {
		t.Fatalf("reldo 0 = %q", got)
	}
	ask := func(npcID int, text, stepID string) *bool {
		return s.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
			Text:               text, StepID: stepID,
		})
	}
	if got := ask(4242, "If this is the first time ever:", ""); got == nil || !*got {
		t.Fatalf("first time = %v", got)
	}
	if got := ask(4242, "Otherwise:", ""); got == nil || *got {
		t.Fatalf("otherwise = %v", got)
	}
	// Menu warning below combat 10.
	menu := &game.NpcDialogueMenuEvent{Player: p, Prompt: "Start the Shield of Arrav quest?"}
	s.warnBeforeStart(menu)
	if menu.Warning == "" {
		t.Fatal("menu warning missing")
	}
	// Start hook + line.
	s.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 4242, Hook: shieldStartHook})
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: 4242,
		Text: "Well, if you look around for books on the history of Varrock..."}
	s.handleDialogueLine(line)
	if line.After == nil {
		t.Fatal("start line no After")
	}
	line.After()
	if s.quest.GetStage(p) != shieldStageStarted ||
		!session.hasMessage("You've started a new quest: <col=0ab0ff>Shield of Arrav</col>") {
		t.Fatalf("stage %d messages %v", s.quest.GetStage(p), session.messages)
	}
	if got := shieldVariantOf(s, p, 4242); got != "shared-starting-talking-to-reldo-before-finding-the-book" {
		t.Fatalf("reldo started = %q", got)
	}
	// Bookcase find gives the book.
	event := shieldAction(s, p, reldoRefNPCID, bookcaseFindMessage)
	if p.Inventory().GetAmount(shieldBookItemID) != 1 || event.Box == nil {
		t.Fatalf("book %d box %v", p.Inventory().GetAmount(shieldBookItemID), event.Box)
	}
	if got := shieldVariantOf(s, p, 4242); got != "shared-starting-talking-to-reldo-before-reading-the-book" {
		t.Fatalf("reldo with book = %q", got)
	}
	// Reading advances to stage 2 and opens the book.
	read := &plugins.PluginItemActionEvent{Player: p, ItemID: shieldBookItemID, Option: "Read"}
	s.readBook(read)
	if !read.Handled || s.quest.GetStage(p) != shieldStageReadBook {
		t.Fatalf("read handled %v stage %d", read.Handled, s.quest.GetStage(p))
	}
	// Directions line.
	line = &game.NpcDialogueLineEvent{Player: p, NPCID: 4242,
		Text: "There are rumours that they are based in the south-east of Varrock."}
	s.handleDialogueLine(line)
	if line.Before == nil {
		t.Fatal("directions line no Before")
	}
	line.Before()
	if shieldAttr(p, shieldDirectionsAttr) == 0 || session.varpState[shieldVarp] != 3 ||
		session.varpState[shieldBlackArmVarp] != 1 {
		t.Fatalf("directions attr/varps %d %d %d",
			shieldAttr(p, shieldDirectionsAttr), session.varpState[shieldVarp], session.varpState[shieldBlackArmVarp])
	}
	// Baraek: 20 coins for the Phoenix location.
	p.Inventory().Adds(shieldCoinsItemID, 25)
	if got := ask(2881, "If the player has 20 coins:", ""); got == nil || !*got {
		t.Fatalf("baraek coins condition = %v", got)
	}
	event = shieldAction(s, p, 2881, "6ECylA")
	if !event.Handled || len(event.Steps) != 1 || shieldCoins(p) != 5 ||
		shieldAttr(p, shieldPhoenixLocAttr) == 0 || session.varpState[shieldVarp] != 4 {
		t.Fatalf("baraek pay handled %v steps %v coins %d varp %d",
			event.Handled, event.Steps, shieldCoins(p), session.varpState[shieldVarp])
	}
	coinsBox := shieldAction(s, p, 2881, baraekCoinsMessage)
	if coinsBox.Box == nil || len(coinsBox.Box.Items) != 1 {
		t.Fatalf("baraek coins box = %v", coinsBox.Box)
	}
	// Charlie: five + five completes the payment; gift is 1.
	p.Inventory().Adds(shieldCoinsItemID, 20)
	shieldAction(s, p, charlieTrampNPCID, "24Nlqb")
	if shieldCharliePaid(p) != 5 || shieldCoins(p) != 20 {
		t.Fatalf("charlie paid %d coins %d", shieldCharliePaid(p), shieldCoins(p))
	}
	shieldAction(s, p, charlieTrampNPCID, "Fo_zeD")
	if shieldCharliePaid(p) != 10 || session.varbitStat[shieldCharliePaidBit] != 1 {
		t.Fatalf("charlie full paid %d bit %d", shieldCharliePaid(p), session.varbitStat[shieldCharliePaidBit])
	}
	gift := shieldAction(s, p, charlieTrampNPCID, charlieGiftAction)
	if !gift.Handled || shieldCoins(p) != 14 {
		t.Fatalf("charlie gift handled %v coins %d", gift.Handled, shieldCoins(p))
	}
	if got := ask(charlieTrampNPCID, "If the player has already paying charlie:", ""); got == nil || !*got {
		t.Fatalf("charlie paid condition = %v", got)
	}
	// Journal mid-quest.
	lines := s.journal(p, s.quest, shieldStageReadBook, nil)
	if !strings.Contains(strings.Join(lines, " "), "Baraek") {
		t.Fatalf("journal = %v", lines)
	}
}

func TestShieldPhoenixGangAndCompletion(t *testing.T) {
	h := newHarness(t)
	s := h.rt.shield
	p, session := newTestPlayer("shieldphoenix")
	s.quest.SetStage(p, shieldStageReadBook)
	p.SetAttribute(shieldDirectionsAttr, true)

	// Gang choice: Straven's task.
	s.handleGangChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: stravenNPCID, Option: "I'd like to offer you my services.",
	})
	if s.quest.GetStage(p) != shieldStageGangTask || !s.phoenixTask(p) ||
		session.varpState[shieldVarp] != 8 {
		t.Fatalf("phoenix task stage %d varp %d", s.quest.GetStage(p), session.varpState[shieldVarp])
	}
	// Jonny's death drops the report for the killer.
	var dropped []game.Item
	old := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, owner *game.Player) {
		dropped = append(dropped, item)
	}
	defer func() { game.Hooks.DropGroundItem = old }()
	jonny := game.NewNPC(14138, game.Location{X: 3230, Y: 3400, Z: 0})
	s.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: jonny, NpcID: 14138, Location: jonny.Location(),
	})
	if len(dropped) != 1 || dropped[0].ID() != intelReportItemID {
		t.Fatalf("jonny drop = %v", dropped)
	}
	// Hand the report in: key + joined Phoenix.
	p.Inventory().Adds(intelReportItemID, 1)
	use := &plugins.PluginItemOnNpcEvent{Player: p, NpcID: stravenNPCID, ItemID: intelReportItemID}
	s.handReportToStraven(use)
	if !use.Handled || s.quest.GetStage(p) != shieldStageJoinedGang ||
		!s.isPhoenix(p) || !shieldHeld(p, weaponStoreKeyItemID) ||
		session.varpState[shieldVarp] != 9 {
		t.Fatalf("handin handled %v stage %d gang %d varp %d",
			use.Handled, s.quest.GetStage(p), shieldGang(p), session.varpState[shieldVarp])
	}
	// Weapon-store door with the key crosses.
	p.SetLocation(game.Location{X: 3245, Y: 3385, Z: 1})
	door := game.NewGameObject(weaponStoreDoorID, game.Location{X: 3245, Y: 3386, Z: 1}, 0, 1, nil)
	toggle := &doors.DoorToggleEvent{Player: p, Object: door, ObjectID: weaponStoreDoorID}
	s.handleGangDoor(toggle)
	if !toggle.Handled || p.Location().Y != 3387 ||
		!session.hasMessage("You unlock the door using the key you're carrying.") {
		t.Fatalf("door handled %v loc %v messages %v", toggle.Handled, p.Location(), session.messages)
	}
	// Black Arm door refuses a Phoenix member.
	baDoor := game.NewGameObject(blackArmDoorID, game.Location{X: 3245, Y: 3386, Z: 1}, 0, 1, nil)
	toggle = &doors.DoorToggleEvent{Player: p, Object: baDoor, ObjectID: blackArmDoorID}
	s.handleGangDoor(toggle)
	if !session.hasMessage("The door is securely locked.") {
		t.Fatalf("black arm door messages %v", session.messages)
	}
	// Phoenix chest gives the shield half once.
	chest := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: phoenixChestID, Option: "Open", HasOption: true,
	}
	s.handleObjectInteraction(chest)
	if !chest.Handled || !shieldHeld(p, phoenixShieldHalfID) ||
		!session.hasMessage("You open the chest and find half of a shield inside.") {
		t.Fatalf("chest handled %v half %v messages %v", chest.Handled, shieldHeld(p, phoenixShieldHalfID), session.messages)
	}
	// Curator variant + hand-in: two half-certificates.
	if got := shieldVariantOf(s, p, curatorHaigHalenNPCID); got != curatorShieldVariant {
		t.Fatalf("curator variant = %q", got)
	}
	event := shieldAction(s, p, curatorHaigHalenNPCID, curatorCertMessage)
	if s.quest.GetStage(p) != shieldStageCertificate ||
		p.Inventory().GetAmount(phoenixHalfCertID) != 2 || shieldHeld(p, phoenixShieldHalfID) ||
		event.Box == nil || len(event.Box.Items) != 2 {
		t.Fatalf("curator stage %d certs %d box %v",
			s.quest.GetStage(p), p.Inventory().GetAmount(phoenixHalfCertID), event.Box)
	}
	// Trade eligibility + item-on-player handover.
	eligibility := &game.TradeItemEligibilityRequest{Item: game.NewItem(phoenixHalfCertID, 1)}
	s.allowTradeItem(eligibility)
	if !eligibility.Allowed {
		t.Fatal("half-certificate not trade eligible")
	}
	other, otherSession := newTestPlayer("shieldother")
	other.SetLocation(p.Location())
	dropped = nil
	usePlayer := &plugins.PluginItemOnPlayerEvent{
		Player: p, Target: other, ItemID: phoenixHalfCertID,
	}
	s.handleItemOnPlayer(usePlayer)
	if !usePlayer.Handled {
		t.Fatal("item-on-player not handled")
	}
	title, options, pending := h.prompts.GetPending(p)
	if !pending || !strings.Contains(title, "Drop your certificate") || len(options) != 2 {
		t.Fatalf("handover prompt %q %v %v", title, options, pending)
	}
	if !h.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("handover prompt click failed")
	}
	if len(dropped) != 1 || dropped[0].ID() != phoenixHalfCertID ||
		p.Inventory().GetAmount(phoenixHalfCertID) != 1 ||
		!otherSession.hasMessage("<col=ef1020>shieldphoenix has dropped something for you to take.</col>") {
		t.Fatalf("handover dropped %v certs %d other %v",
			dropped, p.Inventory().GetAmount(phoenixHalfCertID), otherSession.messages)
	}
	// Combine with the opposite half, read, complete.
	p.Inventory().Adds(blackArmHalfCertID, 1)
	combine := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: phoenixHalfCertID, UsedWithItemID: blackArmHalfCertID,
	}
	s.combineCertificateHalves(combine)
	if !combine.Handled || !shieldHeld(p, certificateItemID) {
		t.Fatalf("combine handled %v cert %v", combine.Handled, shieldHeld(p, certificateItemID))
	}
	read := &plugins.PluginItemActionEvent{Player: p, ItemID: certificateItemID, Option: "Read"}
	s.readCertificate(read)
	if !read.Handled {
		t.Fatal("certificate read not handled")
	}
	if text, ok := session.stringAt((certificateInterface << 16) | 3); !ok || text != certificateText {
		t.Fatalf("certificate text = %q %v", text, ok)
	}
	if got := shieldVariantOf(s, p, 5215); got != "finishing-up-talking-to-king-roald-with-a-full-certificate" {
		t.Fatalf("king variant = %q", got)
	}
	// The end step is un-ended so the complete action runs.
	end := &game.NpcDialogueActionEvent{
		Player: p, NPCID: 5215, Step: definition.DialogueStep{Type: "end"}, End: true,
	}
	s.handleDialogueAction(end)
	if !end.Handled || end.End {
		t.Fatalf("king end handled %v end %v", end.Handled, end.End)
	}
	event = shieldAction(s, p, 5215, "25_j1f")
	if !event.Handled || !s.quest.IsComplete(p) || shieldHeld(p, certificateItemID) {
		t.Fatalf("complete handled %v stage %d", event.Handled, s.quest.GetStage(p))
	}
	if shieldCoins(p) != shieldCoinsReward {
		t.Fatalf("reward coins = %d", shieldCoins(p))
	}
	lamps := h.findEmitted("quest-lamps:give")
	if len(lamps) != 1 {
		t.Fatalf("lamp grants = %v", lamps)
	}
	if req, ok := lamps[0].(*questrewardlamps.GiveRequest); !ok ||
		req.Lamp != "SHIELD_OF_ARRAV" || req.Count != 1 {
		t.Fatalf("lamp request = %#v", lamps[0])
	}
	if session.varpState[shieldVarp] != 10 || session.varbitStat[shieldVarbit] != 2 {
		t.Fatalf("complete varps %d %d", session.varpState[shieldVarp], session.varbitStat[shieldVarbit])
	}
	lines := s.journal(p, s.quest, shieldStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal = %v", lines)
	}
}

func TestShieldBlackArmGang(t *testing.T) {
	h := newHarness(t)
	s := h.rt.shield
	p, session := newTestPlayer("shieldblackarm")
	s.quest.SetStage(p, shieldStageReadBook)
	p.SetAttribute(shieldDirectionsAttr, true)

	if got := shieldVariantOf(s, p, katrineNPCID); got != "black-arm-gang-talking-to-katrine" {
		t.Fatalf("katrine variant = %q", got)
	}
	// Choice pends; the accepting player line lands the task.
	s.handleGangChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: katrineNPCID, Option: "Okay, I'll do it.",
	})
	if s.blackArmTask(p) {
		t.Fatal("katrine task landed before the line")
	}
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: katrineNPCID, Text: "Okay, I'll do it.",
		Step: definition.DialogueStep{PlayerText: "Okay, I'll do it.", HasPlayer: true},
	}
	s.handleDialogueLine(line)
	if line.After == nil {
		t.Fatal("katrine line no After")
	}
	line.After()
	if !s.blackArmTask(p) || s.quest.GetStage(p) != shieldStageGangTask ||
		session.varpState[shieldBlackArmVarp] != 2 {
		t.Fatalf("black arm task stage %d varp %d", s.quest.GetStage(p), session.varpState[shieldBlackArmVarp])
	}
	// Crossbow conditions and hand-in.
	ask := func(text string) *bool {
		return s.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: katrineNPCID},
			Text:               text,
		})
	}
	if got := ask("If the player has no phoenix crossbows:"); got == nil || !*got {
		t.Fatalf("no crossbows = %v", got)
	}
	p.Inventory().Adds(phoenixCrossbowItemID, 2)
	if got := ask("If the player has two phoenix crossbows:"); got == nil || !*got {
		t.Fatalf("two crossbows = %v", got)
	}
	event := shieldAction(s, p, katrineNPCID, katrineHandinMessage)
	if s.quest.GetStage(p) != shieldStageJoinedGang || !s.isBlackArm(p) ||
		p.Inventory().GetAmount(phoenixCrossbowItemID) != 0 || event.Box == nil ||
		session.varpState[shieldBlackArmVarp] != 3 {
		t.Fatalf("katrine handin stage %d gang %d varp %d",
			s.quest.GetStage(p), shieldGang(p), session.varpState[shieldBlackArmVarp])
	}
	// Cupboard search transcript gives the Black Arm half.
	cupboard := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: blackArmCupboardID, Option: "Open", HasOption: true,
	}
	s.handleObjectInteraction(cupboard)
	h.processTicks(2)
	event = shieldAction(s, p, katrineNPCID, cupboardFindMessage)
	if !shieldHeld(p, blackArmShieldHalfID) || event.Box == nil {
		t.Fatalf("cupboard half %v box %v", shieldHeld(p, blackArmShieldHalfID), event.Box)
	}
	// Curator hand-in, then replacement halves after losing them.
	shieldAction(s, p, curatorHaigHalenNPCID, curatorCertMessage)
	if p.Inventory().GetAmount(blackArmHalfCertID) != 2 {
		t.Fatalf("black arm certs = %d", p.Inventory().GetAmount(blackArmHalfCertID))
	}
	p.Inventory().DeleteNumber(blackArmHalfCertID, 2)
	if got := shieldVariantOf(s, p, curatorHaigHalenNPCID); got != curatorReplaceVariant {
		t.Fatalf("curator replace variant = %q", got)
	}
	shieldAction(s, p, curatorHaigHalenNPCID, curatorReplaceMessage)
	if p.Inventory().GetAmount(blackArmHalfCertID) != 2 {
		t.Fatalf("replaced certs = %d", p.Inventory().GetAmount(blackArmHalfCertID))
	}
	// Inspect with both halves prompts to combine.
	p.Inventory().Adds(phoenixHalfCertID, 1)
	inspect := &plugins.PluginItemActionEvent{Player: p, ItemID: blackArmHalfCertID, Option: "Inspect"}
	s.inspectQuestItem(inspect)
	if !inspect.Handled {
		t.Fatal("inspect not handled")
	}
	title, _, pending := h.prompts.GetPending(p)
	if !pending || title != "Combine the two half-certificates?" {
		t.Fatalf("inspect prompt %q %v", title, pending)
	}
	// Registration order: Shield last.
	quests := h.rt.registeredQuests()
	if quests[len(quests)-1].Key() != "shield_of_arrav" {
		t.Fatalf("last registered = %s", quests[len(quests)-1].Key())
	}
}
