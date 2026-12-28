package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tribal Totem (TribalTotem.Quest.js, 493 lines,
// members). Words come from the "Tribal Totem" transcript
// page: Kangai Mau, the GPDT employee, Horacio and Wizard
// Cromperty. This plugin supplies the variant selector,
// the prose-condition answers, the start hook, the totem
// hand-in (transcript action), the guide-book read and
// the object chain: the GPDT address label, the
// relabelled crate, the locked mansion front door, the
// KURT combination door, the trapped stairs and the
// upstairs chest.

const (
	tribalPage            = "Tribal Totem"
	tribalVarp            = 200
	tribalStageStarted    = 1
	tribalStageCrate      = 2
	tribalStageDelivered  = 3
	tribalStageInMansion  = 4
	tribalStageComplete   = 5
	tribalStartHook       = "quest:tribal-totem:start"
	tribalCompleteAction  = "WkVGYP"
	tribalTeleportAction  = "bCwZ9I"
	tribalKangaiMauNPCID  = 5316
	tribalEmployeeNPCID   = 5313
	tribalHoracioNPCID    = 5315
	tribalTotemItemID     = 1857
	tribalLabelItemID     = 1858
	tribalGuideBookItemID = 1856
	tribalSwordfishItemID = 373

	// Cache ids: 2707 HORNCRATE is the north-east crate
	// holding Handelmort's address label; 2708
	// TELEPORTCRATE is Cromperty's crate to its south.
	// 2706 is the locked mansion front door and 2705 is
	// the KURT combination door; 2709/2710 are the
	// closed/open totem chest.
	tribalLabelCrateID    = 2707
	tribalTeleportCrateID = 2708
	tribalChestID         = 2709
	tribalOpenChestID     = 2710
	tribalMansionDoorID   = 2706
	tribalComboDoorID     = 2705
	tribalTrapStairsID    = 2711

	tribalThievingRequirement = 21
	tribalStairsAttr          = "quest.tribal_totem.stairs_investigated"
	tribalGuideReadAttr       = "quest.tribal_totem.guide_read"
	tribalKurtUnlockedAttr    = "tribal-totem:kurt-door-unlocked"
	tribalComboInterface      = 369
	tribalComboEnterButton    = 0x0171003b
)

// The Ardougne Cromperty spawn is cache id 5314, which
// NpcIdentifiers omits; 8480/8481 are other copies.
var tribalCrompertyIDs = map[int]bool{5314: true, 8480: true, 8481: true}

// The same object ids are also placed in a second
// mansion copy around (3340,5945); every handler is
// pinned to the real Ardougne tiles so that copy is
// untouched.
var (
	tribalLabelCrateTile    = game.Location{X: 2650, Y: 3273, Z: 0}
	tribalTeleportCrateTile = game.Location{X: 2650, Y: 3271, Z: 0}
	tribalChestTile         = game.Location{X: 2638, Y: 3324, Z: 1}
	tribalMansionDoorTile   = game.Location{X: 2635, Y: 3321, Z: 0}
	tribalComboDoorTile     = game.Location{X: 2634, Y: 3323, Z: 0}
	tribalTrapStairsTile    = game.Location{X: 2631, Y: 3322, Z: 0}
	tribalTeleportTile      = game.Location{X: 2638, Y: 3322, Z: 0}
	tribalSewerFallTile     = game.Location{X: 2566, Y: 9641, Z: 0}
)

var tribalComboVarbits = [4]int{14807, 14808, 14809, 14810}
var tribalComboSolution = [4]int{11, 21, 18, 20}

// tribalComboButtons: button uid -> {dial index, delta}.
var tribalComboButtons = map[int][2]int{
	0x0171003c: {0, -1}, 0x01710048: {0, 1},
	0x01710049: {1, -1}, 0x0171004a: {1, 1},
	0x0171004b: {2, -1}, 0x0171004c: {2, 1},
	0x0171004d: {3, -1}, 0x0171004e: {3, 1},
}

type tribalSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendInterface(id int)
	SendInterfaceRemoval()
}

func tribalSenderOf(p *game.Player) tribalSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(tribalSender)
	return sender
}

type tribalTotem struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	mu    sync.Mutex
	// comboSessions is the players with the combination
	// interface open (the TS WeakSet).
	comboSessions map[*game.Player]bool
}

func tribalHasInBank(p *game.Player, itemID int) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue // search tab repeats the others
		}
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

func tribalHas(p *game.Player, itemID int) bool {
	return p81Has(p, itemID, 1) || tribalHasInBank(p, itemID)
}

func tribalGiveItem(p *game.Player, itemID int) bool {
	inventory := p.Inventory()
	if inventory == nil || inventory.GetFreeSlots() < 1 {
		if inventory != nil {
			inventory.Full()
		}
		return false
	}
	before := inventory.GetAmount(itemID)
	inventory.Adds(itemID, 1)
	if inventory.GetAmount(itemID) <= before {
		inventory.Full()
		return false
	}
	return true
}

func tribalJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= tribalStageComplete {
		return []string{
			"<str>I recovered the Rantuki tribe's totem from</str>",
			"<str>Lord Handelmort's mansion in Ardougne.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= tribalStageCrate {
		return []string{
			"<str>I relabelled Wizard Cromperty's crate so the GPDT</str>",
			"<str>would deliver it into Handelmort Mansion.</str>",
			"I must get inside and take the <col=800000>tribal totem</col>.",
		}
	}
	if stage >= tribalStageStarted {
		return []string{
			"Kangai Mau asked me to recover the Rantuki tribe's",
			"<col=800000>tribal totem</col> from <col=800000>Lord Handelmort's</col>",
			"mansion in East Ardougne.",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Kangai Mau</col>",
		"in the Shrimp & Parrot in Brimhaven.",
		"",
		"I need level 21 <col=800000>Thieving</col>.",
	}
}

func tribalReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillThieving, 1775)
	// One at a time so a nearly full bag drops only the
	// swordfish that do not fit. The runtime's reward
	// item is the fifth.
	for i := 0; i < 4; i++ {
		giveReward(p, tribalSwordfishItemID, 1)
	}
}

// Which transcript variant the clicked NPC plays.
func (t *tribalTotem) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := t.quest.GetStage(p)
	page := func(variant string) *plugins.NpcDialogueVariantChoice {
		return p81Variant(tribalPage, variant)
	}
	switch {
	case npcID == tribalKangaiMauNPCID:
		if stage >= tribalStageComplete {
			// The post-quest lines live on the Kangai
			// Mau page, not the quest transcript.
			return p81Variant("Kangai Mau",
				"standard-dialogue-after-the-completion-of-the-quest")
		}
		if stage >= tribalStageInMansion || tribalHas(p, tribalTotemItemID) {
			return page("returning-back-to-kangai-mau")
		}
		return page("getting-started-talking-to-kangai-mau")
	case npcID == tribalEmployeeNPCID:
		if stage >= tribalStageCrate {
			return page("investigating-the-gpdt-depot-talking-to-gpdt-employee-after-using-the-address-label-on-the-crate")
		}
		return page("investigating-the-gpdt-depot-talking-to-a-gpdt-employee")
	case npcID == tribalHoracioNPCID:
		return page("getting-started-talking-to-horacio")
	case tribalCrompertyIDs[npcID]:
		return page("investigating-the-gpdt-depot-talking-to-wizard-cromperty")
	}
	return nil
}

// Answer the page's prose conditions.
func (t *tribalTotem) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	value := strings.ToLower(event.Text)
	if strings.Contains(value, "does not have the totem") {
		return p81Answer(!tribalHas(event.Player, tribalTotemItemID))
	}
	if strings.Contains(value, "has the totem") {
		return p81Answer(tribalHas(event.Player, tribalTotemItemID))
	}
	return nil
}

func (t *tribalTotem) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != tribalKangaiMauNPCID || event.Hook != tribalStartHook {
		return
	}
	p := event.Player
	if t.quest.GetStage(p) >= tribalStageStarted {
		return
	}
	if p.Skills().MaxLevel(game.SkillThieving) < tribalThievingRequirement {
		p.SendMessage("You need a Thieving level of at least 21 to start this quest.")
		return
	}
	t.quest.SetStage(p, tribalStageStarted)
}

// The transcript's "Quest complete!" action consumes the
// totem and finishes; Cromperty's teleport action puts
// the player inside the mansion.
func (t *tribalTotem) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.StepID == tribalTeleportAction && tribalCrompertyIDs[event.NPCID] {
		// The block only reaches the mansion after the
		// employee agrees to deliver it.
		if t.quest.GetStage(p) < tribalStageDelivered {
			return
		}
		p81Move(p, tribalTeleportTile)
		if t.quest.GetStage(p) < tribalStageInMansion {
			t.quest.SetStage(p, tribalStageInMansion)
		}
		p.SendMessage("You find yourself inside Handelmort Mansion.")
		event.Handled = true
		return
	}
	if event.NPCID != tribalKangaiMauNPCID ||
		event.StepID != tribalCompleteAction {
		return
	}
	if t.quest.IsComplete(p) {
		return
	}
	if t.quest.GetStage(p) < tribalStageInMansion ||
		!p81Has(p, tribalTotemItemID, 1) {
		return
	}
	event.Handled = true
	p81Delete(p, tribalTotemItemID, 1)
	t.quest.Complete(p, CompleteOptions{})
}

// The north-east GPDT crate holds Handelmort's address
// label.
func (t *tribalTotem) investigateCrate(event *plugins.ObjectInteractionEvent) {
	if !strings.Contains(p81OptionOf(event), "investigate") {
		return
	}
	p := event.Player
	if event.ObjectID == tribalLabelCrateID &&
		event.Location == tribalLabelCrateTile {
		event.Handled = true
		if t.quest.GetStage(p) < tribalStageStarted {
			return
		}
		if tribalHas(p, tribalLabelItemID) ||
			t.quest.GetStage(p) >= tribalStageCrate {
			p.SendMessage("You can see the gluey outline from where you peeled the address label off.")
			return
		}
		if !tribalGiveItem(p, tribalLabelItemID) {
			return
		}
		p.SendMessage("There is a label on this crate. It says: Lord Handelmort, Handelmort Mansion, Ardougne")
		p.SendMessage("You carefully peel it off and take it.")
		return
	}
	if event.ObjectID == tribalTeleportCrateID &&
		event.Location == tribalTeleportCrateTile {
		event.Handled = true
		if t.quest.GetStage(p) < tribalStageStarted {
			return
		}
		p.SendMessage("There is a label on this crate. It says;")
		if t.quest.GetStage(p) >= tribalStageCrate {
			p.SendMessage("To Lord Handelmort, Handelmort Mansion, Ardougne.")
		} else {
			p.SendMessage("Senior Patents Clerk, Chamber of Invention, The Wizards' Tower, Misthalin. The crate is securely fastened shut and ready for delivery.")
		}
	}
}

// Using the address label on Cromperty's crate relabels
// it for delivery.
func (t *tribalTotem) relabelCrate(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ItemID != tribalLabelItemID ||
		event.ObjectID != tribalTeleportCrateID {
		return
	}
	if event.Location != tribalTeleportCrateTile {
		return
	}
	if t.quest.GetStage(p) < tribalStageStarted ||
		!p81Has(p, tribalLabelItemID, 1) {
		return
	}
	event.Handled = true
	if t.quest.GetStage(p) >= tribalStageCrate {
		p.SendMessage("You have already replaced the delivery address label.")
		return
	}
	p81Delete(p, tribalLabelItemID, 1)
	t.quest.SetStage(p, tribalStageCrate)
	p.SendMessage("You carefully place the delivery address label over the existing label, covering it completely.")
	p.SendMessage("Now I just need someone to deliver it for me.")
}

// Talking to the employee makes the relabelled crate's
// delivery happen.
func (t *tribalTotem) handleDeliveryChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != tribalEmployeeNPCID {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "deliver this crate") {
		return
	}
	stage := t.quest.GetStage(event.Player)
	if stage < tribalStageCrate || stage >= tribalStageDelivered {
		return
	}
	t.quest.SetStage(event.Player, tribalStageDelivered)
}

// The front door is securely locked from the outside
// until Cromperty teleports the player in; the Doors
// plugin would otherwise swing it open for free.
func (t *tribalTotem) lockMansionDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.ObjectID != tribalMansionDoorID ||
		event.Location != tribalMansionDoorTile {
		return
	}
	if event.Player.Location().Y >= tribalMansionDoorTile.Y {
		return
	}
	event.Player.SendMessage("This door is securely locked.")
	event.Handled = true
}

// The cache's TribalDoor interface and four code varbits
// are the KURT lock.
func (t *tribalTotem) openCombinationDoor(p *game.Player, objectID int, location game.Location, option string) bool {
	if objectID != tribalComboDoorID || location != tribalComboDoorTile {
		return false
	}
	if !strings.Contains(option, "open") {
		return false
	}
	if p.GetAttribute(tribalKurtUnlockedAttr) == true {
		return false
	}
	t.mu.Lock()
	t.comboSessions[p] = true
	t.mu.Unlock()
	if sender := tribalSenderOf(p); sender != nil {
		for _, varbit := range tribalComboVarbits {
			if value := sender.GetVarbit(varbit); value < 1 || value > 26 {
				sender.SendVarbit(varbit, 1)
			}
		}
		sender.SendInterface(tribalComboInterface)
	}
	p.SetInterfaceId(tribalComboInterface)
	return true
}

func (t *tribalTotem) handleComboDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	option := ""
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			option = strings.ToLower(interactions[event.ClickType-1])
		}
	}
	if t.openCombinationDoor(event.Player, event.ObjectID,
		event.Location, option) {
		event.Handled = true
	}
}

func (t *tribalTotem) handleComboButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil || event.Handled {
		return false
	}
	p := event.Player
	t.mu.Lock()
	inSession := t.comboSessions[p]
	t.mu.Unlock()
	if p.GetInterfaceId() != tribalComboInterface || !inSession {
		return false
	}
	sender := tribalSenderOf(p)
	if sender == nil {
		return false
	}
	if move, ok := tribalComboButtons[event.ButtonID]; ok {
		index, delta := move[0], move[1]
		current := sender.GetVarbit(tribalComboVarbits[index])
		next := current + 1
		if delta < 0 {
			next = current - 1
			if current == 1 {
				next = 26
			}
		} else if current == 26 {
			next = 1
		}
		sender.SendVarbit(tribalComboVarbits[index], next)
		return true
	}
	if event.ButtonID != tribalComboEnterButton {
		return false
	}
	for index, varbit := range tribalComboVarbits {
		if sender.GetVarbit(varbit) != tribalComboSolution[index] {
			p.SendMessage("The combination is incorrect.")
			return true
		}
	}
	t.mu.Lock()
	delete(t.comboSessions, p)
	t.mu.Unlock()
	p.SetAttribute(tribalKurtUnlockedAttr, true)
	sender.SendInterfaceRemoval()
	p.SendMessage("The combination seems correct!")
	return true
}

// Investigating the stairs reveals the trap; climbing
// before that drops you.
func (t *tribalTotem) investigateStairs(event *plugins.ObjectInteractionEvent) {
	if event.ObjectID != tribalTrapStairsID ||
		event.Location != tribalTrapStairsTile {
		return
	}
	if !strings.Contains(p81OptionOf(event), "investigate") {
		return
	}
	event.Handled = true
	p := event.Player
	if p.Skills().CurrentLevel(game.SkillThieving) < tribalThievingRequirement {
		p.SendMessage("You don't find anything interesting.")
		return
	}
	p.SetAttribute(tribalStairsAttr, 1)
	p.SendMessage("Your trained senses as a thief enable you to see that there is a trap in these stairs. " +
		"You make a note of its location for future reference when using these stairs.")
}

// Claim the Climb-up of the trapped stairs before the
// generic ladder handler.
func (t *tribalTotem) claimTrapStairs(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if request.ObjectID != tribalTrapStairsID || request.Object == nil {
		return
	}
	location := request.Object.Location()
	if location.X != tribalTrapStairsTile.X ||
		location.Y != tribalTrapStairsTile.Y {
		return
	}
	p := request.Player
	if p81Attr(p, tribalStairsAttr) == 1 {
		// Stairs are walked, not climbed: take the
		// generic route without the ladder animation.
		request.Handled = true
		animate := false
		if t.api != nil {
			t.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
				Player: p, Object: request.Object, Animate: &animate,
			})
		}
		return
	}
	p.SendMessage("As you climb the stairs you hear a click...")
	p.SendMessage("You have fallen through a trap!")
	p81Move(p, tribalSewerFallTile)
	request.Handled = true
}

func (t *tribalTotem) replaceObject(object plugins.GameObject, newID int) {
	if object == nil || t.api == nil {
		return
	}
	manager := t.api.GetObjectManager()
	if manager == nil {
		return
	}
	manager.Deregister(object, true)
	manager.Register(game.NewGameObject(newID, object.Location(),
		object.Type(), object.Face(), nil), true)
}

// Opening the chest swaps in the open chest; searching
// it yields the totem.
func (t *tribalTotem) openMansionChest(event *plugins.ObjectInteractionEvent) {
	location := event.Location
	if event.Object != nil {
		location = event.Object.Location()
	}
	if location != tribalChestTile {
		return
	}
	p := event.Player
	option := p81OptionOf(event)
	if event.ObjectID == tribalChestID && strings.Contains(option, "open") {
		event.Handled = true
		t.replaceObject(event.Object, tribalOpenChestID)
		p.SendMessage("You open the chest.")
		return
	}
	if event.ObjectID == tribalOpenChestID && strings.Contains(option, "close") {
		event.Handled = true
		t.replaceObject(event.Object, tribalChestID)
		return
	}
	if event.ObjectID != tribalOpenChestID ||
		!strings.Contains(option, "search") {
		return
	}
	if t.quest.GetStage(p) < tribalStageCrate {
		return
	}
	event.Handled = true
	if t.quest.IsComplete(p) || tribalHas(p, tribalTotemItemID) {
		p.SendMessage("The chest is empty.")
		return
	}
	if !tribalGiveItem(p, tribalTotemItemID) {
		return
	}
	p.SendMessage("Inside the chest you find the tribal totem.")
}

func (t *tribalTotem) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	t.investigateCrate(event)
	if event.Handled {
		return
	}
	if t.openCombinationDoor(event.Player, event.ObjectID,
		event.Location, p81OptionOf(event)) {
		event.Handled = true
		return
	}
	t.investigateStairs(event)
	if event.Handled {
		return
	}
	t.openMansionChest(event)
}

func (t *tribalTotem) readGuideBook(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil ||
		event.ItemID != tribalGuideBookItemID {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "read") {
		return
	}
	event.Player.SetAttribute(tribalGuideReadAttr, 1)
	event.Player.SendMessage("The guide lists the owner as Lord Francis Kurt Handelmort.")
	event.Handled = true
}

func (t *tribalTotem) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		t.rt.refreshQuestList(event.Player, false)
	}
}

func (t *tribalTotem) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil {
		return
	}
	t.mu.Lock()
	delete(t.comboSessions, event.Player)
	t.mu.Unlock()
}

func (t *tribalTotem) handleInterfaceClosed(payload any) {
	var player *game.Player
	var interfaceID int
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		player, interfaceID = event.Player, event.InterfaceID
	case *game.InterfaceClosedEvent:
		if event != nil {
			player, interfaceID = event.Player, event.InterfaceID
		}
	default:
		return
	}
	if interfaceID == tribalComboInterface && player != nil {
		t.mu.Lock()
		delete(t.comboSessions, player)
		t.mu.Unlock()
	}
}

func registerTribalTotem(rt *runtime, api *plugins.Api) *tribalTotem {
	t := &tribalTotem{
		rt: rt, api: api,
		comboSessions: map[*game.Player]bool{},
	}
	t.quest = rt.registerQuest(api, QuestDef{
		Key:             "tribal_totem",
		Name:            "Tribal Totem",
		VarpID:          tribalVarp,
		HasVarp:         true,
		StartedValue:    intPtr(tribalStageStarted),
		CompletionValue: intPtr(tribalStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 1775, Label: "Thieving"},
		},
		RewardItemID:    intPtr(tribalSwordfishItemID),
		RewardItemLabel: "5 Swordfish",
		BuildJournal:    tribalJournal,
		OnReward:        tribalReward,
	})
	api.PersistAttribute(tribalStairsAttr)
	api.PersistAttribute(tribalGuideReadAttr)
	api.PersistAttribute(tribalKurtUnlockedAttr, false)
	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", t.handleDeliveryChoice)
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnCustomEvent("interface:closed", t.handleInterfaceClosed)
	api.OnCustomEvent("door:toggle", t.lockMansionDoor)
	api.OnCustomEvent("door:toggle", t.handleComboDoorToggle)
	api.OnCustomEvent("ladders:climb", t.claimTrapStairs)
	api.OnObjectInteraction(t.handleObject)
	buttons := []int{tribalComboEnterButton}
	for button := range tribalComboButtons {
		buttons = append(buttons, button)
	}
	api.OnInterfaceActionButton(buttons, t.handleComboButton)
	noted := false
	api.OnItemOnObject(t.relabelCrate, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(t.readGuideBook)
	api.OnPlayerLogin(t.handleLogin)
	api.OnPlayerLogout(t.handleLogout)
	return t
}
