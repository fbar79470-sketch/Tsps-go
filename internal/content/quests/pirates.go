package quests

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Pirate's Treasure (PiratesTreasure.Quest.js, 925
// lines). Words come from npc-dialogues.json; this file
// supplies the Frank/Wydin/Luthas/customs variant
// selectors and condition answers (apron, rum, fares,
// Karamja gloves, Ring of Charos(a), barcrawl, bartender
// coins), the start/employment/hire hooks, rum buying,
// the banana crate smuggling loop (pack/fill/stash/
// search, wages), the stock-room door and crate route,
// the chest unlock and pirate message, the casket, the
// spade dig with its gardener, and the seamen/customs
// travel: onNpcsInteraction Travel to Karamja, customs
// search and fares back, and the ship-at-sea voyage
// instance under the ship_journey interface with the
// side tabs closed and restored on arrival. Completion
// pays 800 Cooking XP and Hector's casket.
//
// Named gaps: the per-player LOC_ADD_CHANGE sends (the
// opened/closed chest) and the gardener entity hint have
// no Go content seam; the chest state still resolves
// through its varbit/movement block and the gardener
// still shouts and attacks.

const (
	piratesVarp          = 71
	piratesStageStarted  = 1
	piratesStageKey      = 2
	piratesStageNote     = 3
	piratesStageComplete = 4

	redbeardFrankNPCID   = 3643
	wydinNPCID           = 2890
	luthasNPCID          = 3647
	bartenderNPCID       = 1314
	zemboNPCID           = 13655
	gardenerNPCID        = 3651
	customsOfficerNPCID  = 14984
	customsOfficer2NPCID = 14985

	karamjanRumItemID   = 431
	chestKeyItemID      = 432
	pirateMessageItemID = 433
	whiteApronItemID    = 1005
	emeraldItemID       = 1605
	goldRingItemID      = 1635
	bananaItemID        = 1963
	ringOfCharosItemID  = 6465
	casketItemID        = 7956

	stockRoomDoorID   = 2069 // Door
	storeCrateID      = 2071 // Crate
	plantationCrateID = 2072 // Crate
	pirateChestID     = 2079 // Chest
	openPirateChestID = 2080
	chestOpenSound    = 52

	piratesNoteInterface   = 222
	shipJourneyInterface   = 299
	shipJourneyScript      = 1131
	mainModalOpenScript    = 2524
	shipJourneyBackground  = 0x2a1e06
	toKaramjaRoute         = 4
	toPortSarimRoute       = 5
	shipJourneyTicks       = 9
	seaSong                = 147
	sailingJingle          = 172
	piratesFare            = 30
	piratesGlovesFare      = 15
	bananaWage             = 30
	packBananaAnimation    = 832
	packBananaSound        = 2739
	barcrawlProgressVarbit = 13714
	piratesJingle          = 153
	piratesCookingXP       = 800

	piratesEmploymentAttr = "pirates-treasure.employment"
	piratesBananaAttr     = "pirates-treasure.bananas"
	piratesRumAttr        = "pirates-treasure.rum"
	piratesDugAttr        = "pirates-treasure.dug"

	piratesPage       = "Pirate's Treasure"
	piratesStartHook  = "quest:pirate-s-treasure:start"
	employmentChoice  = "Could you offer me employment on your plantation?"
	wydinHireStepID   = "06RiCk"
	bartenderRumStep  = "HEeY2G"
	paymentMessageID  = "A0JWWz"
	reclaimKeyStepID  = "0m95Tl"
	rumHandinStepID   = "Uy0FFQ"
	pandemoniumStepID = "yrFrGT"
	gardenerShout     = "First moles, now this! Take this, vandal!"
)

var customsOfficerIDs = map[int]bool{
	customsOfficerNPCID: true, customsOfficer2NPCID: true,
}

var rumConfiscateStepIDs = map[string]bool{
	"JN4f2Q": true, "pUSUQY": true, "et2BjU": true,
	"CO6KKg": true, "pNZxTm": true,
}

var bananaPaymentStepIDs = map[string]bool{"76-Dox": true, "1YHx0E": true}

var sailToKaramjaStepIDs = map[string]bool{
	"0dBZni": true, "ZZHN0-": true, "oJnbxR": true, "aCDRxJ": true,
}

var sailFareConditionIDs = map[string]bool{
	"4EHa7z": true, "PWA2Z3": true, "FUAwJK": true,
}

// sailBackFares: customs payment steps by fare (30, 15
// with Karamja gloves, free with Charos).
var sailBackFares = map[string]int{
	"QF4lwJ": 30, "ThyZB7": 15, "upG45P": 0,
}

// karamjaGlovesIDs are the worn gloves whose name
// matches /^Karamja gloves/.
var karamjaGlovesIDs = map[int]bool{
	1686: true, 11136: true, 11138: true, 11140: true,
	13103: true, 18638: true, 18639: true, 18640: true, 18641: true,
}

var (
	pirateChestTile    = game.Location{X: 3219, Y: 3396, Z: 1}
	treasureTile       = game.Location{X: 2999, Y: 3383, Z: 0}
	gardenerTile       = game.Location{X: 2997, Y: 3382, Z: 0}
	portSarimLanding   = game.Location{X: 3032, Y: 3217, Z: 1}
	musaPointLanding   = game.Location{X: 2956, Y: 3143, Z: 1}
	pandemoniumLanding = game.Location{X: 3069, Y: 2987, Z: 0}
	stockRoomDoorTile  = [2]int{3012, 3204}
	storeCrateTile     = [2]int{3009, 3207}
)

// voyageTabs are the side tabs the voyage closes, with
// the group each gets back (combat/prayer/magic restore
// separately in arrive).
var voyageTabs = [][2]int{
	{77, 320}, {78, 629}, {79, 149}, {80, 387},
	{86, 182}, {87, 116}, {88, 216}, {89, 239},
}

// pirates is the quest content state; the maps are the
// TS WeakMap/WeakSet.
type pirates struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	doorOrigins   map[*game.Player]game.Location
	gardener      map[*game.Player]*game.NPC
	digging       map[*game.Player]bool
	sailing       map[*game.Player]bool
	openingChests map[*game.Player]bool
}

// piratesSender is the session surface the quest sends
// through.
type piratesSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendJingle(id, delay int)
	SendInterface(id int)
	SendString(text string, uid int)
	SendInterfaceRemoval()
	CloseSubInterface(targetUID int)
	SendTabInterface(tabID, interfaceID int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
}

func piratesSenderOf(p *game.Player) piratesSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(piratesSender)
	return sender
}

func piratesHeld(p *game.Player, itemID int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0
}

func (t *pirates) employed(p *game.Player, bit int) bool {
	return attrInt(p.GetAttribute(piratesEmploymentAttr))&bit != 0
}

func piratesWearingApron(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().Get(game.BodySlot).ID() == whiteApronItemID
}

func piratesHasApron(p *game.Player) bool {
	return piratesHeld(p, whiteApronItemID) || piratesWearingApron(p)
}

func piratesWearsGloves(p *game.Player) bool {
	return p.Equipment() != nil &&
		karamjaGlovesIDs[p.Equipment().Get(game.HandsSlot).ID()]
}

func piratesWearsCharos(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().Get(game.RingSlot).ID() == ringOfCharosItemID
}

// giveItem hands over one item unless already held or
// the pack is full.
func piratesGiveItem(p *game.Player, itemID int, message string) bool {
	if piratesHeld(p, itemID) {
		return true
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You need more inventory space.")
		return false
	}
	p.Inventory().Adds(itemID, 1)
	if message != "" {
		p.SendMessage(message)
	}
	return true
}

func (t *pirates) later(key any, ticks int, fn func()) {
	tasks := t.rt.taskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

func (t *pirates) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= piratesStageComplete:
		return []string{
			"<str>I found Redbeard Frank's buried treasure.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage == piratesStageNote:
		return []string{
			"The pirate message points to an <col=800000>X in Falador Park</col>.",
			"I should bring a <col=800000>spade</col>.",
		}
	case stage == piratesStageKey:
		return []string{
			"Frank gave me a key for a chest upstairs in",
			"the <col=800000>Blue Moon Inn in Varrock</col>.",
		}
	case stage == piratesStageStarted:
		return []string{
			"I must smuggle <col=800000>Karamjan rum</col> to Redbeard Frank.",
			"Luthas's banana crate is shipped to Wydin's shop.",
		}
	}
	return []string{
		"I can start this quest by speaking to",
		"<col=800000>Redbeard Frank</col> at Port Sarim.",
	}
}

// ---- variants / conditions ----

func piratesVariant(page, variant string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariantOnPage(page, variant)
}

func (t *pirates) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player, stage := ctx.Player, t.quest.GetStage(ctx.Player)
	switch {
	case ctx.NpcID == redbeardFrankNPCID:
		switch {
		case stage >= piratesStageComplete:
			return piratesVariant("Redbeard Frank", "after-pirate-s-treasure")
		case stage == piratesStageKey:
			if piratesHeld(player, chestKeyItemID) ||
				piratesHeld(player, pirateMessageItemID) {
				return nil
			}
			return piratesVariant(piratesPage, "delivering-the-rum-reclaiming-the-key")
		case stage == piratesStageNote:
			return nil
		case stage == piratesStageStarted:
			if piratesHeld(player, karamjanRumItemID) {
				return piratesVariant(piratesPage, "delivering-the-rum-talking-to-redbeard-frank")
			}
			return piratesVariant(piratesPage, "getting-started-talking-to-redbeard-frank-again")
		}
		return piratesVariant(piratesPage, "getting-started-talking-to-redbeard-frank")
	case ctx.NpcID == wydinNPCID:
		if t.employed(player, 2) {
			return piratesVariant(piratesPage, "retrieving-the-rum-talking-to-wydin-after-getting-the-job")
		}
		if stage >= piratesStageStarted {
			return piratesVariant(piratesPage, "retrieving-the-rum-talking-to-wydin")
		}
	case ctx.NpcID == luthasNPCID:
		if t.employed(player, 1) {
			if attrInt(player.GetAttribute(piratesBananaAttr)) >= 10 {
				return piratesVariant(piratesPage, "visiting-karamja-talking-to-luthas-after-filling-up-the-crate")
			}
			return piratesVariant("Luthas", "standard-dialogue-after-accepting-his-task")
		}
		if stage >= piratesStageStarted {
			return piratesVariant(piratesPage, "visiting-karamja-talking-to-luthas")
		}
	case customsOfficerIDs[ctx.NpcID]:
		if stage >= piratesStageComplete {
			return piratesVariant("Customs officer", "standard-dialogue-after-completing-pirate-s-treasure")
		}
		return piratesVariant("Customs officer", "standard-dialogue-before-completing-pirate-s-treasure")
	}
	return nil
}

func (t *pirates) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	player := event.Player
	value := strings.ToLower(event.Text)
	stepID := event.StepID
	answer := func(v bool) *bool { return &v }
	contains := func(s string) bool { return strings.Contains(value, s) }
	coins := player.Inventory().GetAmount(coinsItemID)

	if event.NpcID == redbeardFrankNPCID {
		if stepID == "6py1j9" || stepID == "WbtA4m" || contains("completed rum deal") {
			return answer(false)
		}
		if stepID == "I3U8bt" || contains("does not have the rum") {
			return answer(!piratesHeld(player, karamjanRumItemID))
		}
	}
	if event.NpcID == wydinNPCID {
		switch {
		case contains("white apron is not equipped"):
			return answer(!piratesWearingApron(player))
		case contains("does not have a white apron"):
			return answer(!piratesHasApron(player))
		case contains("has a white apron"):
			return answer(piratesHasApron(player))
		}
	}
	if customsOfficerIDs[event.NpcID] {
		switch {
		case contains("does not have karamjan rum"):
			return answer(!piratesHeld(player, karamjanRumItemID))
		case contains("has karamjan rum"):
			return answer(piratesHeld(player, karamjanRumItemID))
		case contains("karamja gloves"):
			if !piratesWearsGloves(player) {
				return answer(false)
			}
			switch {
			case contains("does not have 15"):
				return answer(coins < piratesGlovesFare)
			case contains("has 15"):
				return answer(coins >= piratesGlovesFare)
			}
			return answer(true)
		case stepID == "l2iXlt" || stepID == "o99Ow0" || contains("does not have enough coins"):
			return answer(!piratesWearsGloves(player) && coins < piratesFare)
		case stepID == "GGmLiT" || contains("has 30 coins"):
			return answer(!piratesWearsGloves(player) && coins >= piratesFare)
		case contains("ring of charos"):
			return answer(piratesWearsCharos(player))
		}
	}
	if sailFareConditionIDs[stepID] {
		fare := piratesFare
		if piratesWearsGloves(player) {
			fare = piratesGlovesFare
		}
		return answer(coins < fare)
	}
	if event.NpcID == zemboNPCID && value == "during alfred grimhand's barcrawl:" {
		sender := piratesSenderOf(player)
		return answer(sender != nil && sender.GetVarbit(barcrawlProgressVarbit) == 1)
	}
	if event.NpcID == bartenderNPCID {
		switch stepID {
		case bartenderRumStep:
			return answer(coins >= 27)
		case "MPrKD-":
			return answer(coins < 27)
		case "ruDy4d":
			return answer(coins >= 3)
		case "CYuhhY":
			return answer(coins < 3)
		}
	}
	return nil
}

// ---- dialogue hooks/actions ----

func (t *pirates) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != redbeardFrankNPCID || event.Hook != piratesStartHook {
		return
	}
	if t.quest.GetStage(event.Player) >= piratesStageStarted {
		return
	}
	t.quest.SetStage(event.Player, piratesStageStarted)
}

func (t *pirates) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == luthasNPCID && event.Option == employmentChoice {
		player := event.Player
		player.SetAttribute(piratesEmploymentAttr,
			attrInt(player.GetAttribute(piratesEmploymentAttr))|1)
	}
}

func (t *pirates) handleConditionMet(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if event.NPCID == wydinNPCID && event.StepID == wydinHireStepID {
		player.SetAttribute(piratesEmploymentAttr,
			attrInt(player.GetAttribute(piratesEmploymentAttr))|2)
	}
	if event.NPCID == bartenderNPCID && event.StepID == bartenderRumStep {
		t.buyRum(player)
	}
}

func (t *pirates) buyRum(player *game.Player) {
	if player.Inventory().GetAmount(coinsItemID) < 27 {
		return
	}
	if !piratesGiveItem(player, karamjanRumItemID, "You buy a bottle of rum.") {
		return
	}
	player.Inventory().DeleteNumber(coinsItemID, 27)
}

func (t *pirates) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, npcID, stepID := event.Player, event.NPCID, event.StepID
	switch {
	case npcID == wydinNPCID && stepID == "2MkvlZ":
		event.Handled = true
		t.rt.startTranscriptSelect(player, wydinNPCID, piratesPage,
			"retrieving-the-rum-talking-to-wydin", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) > 1 && len(steps[1].Options) > 3 {
					return steps[1].Options[3].Steps
				}
				return []definition.DialogueStep{}
			})
	case npcID == redbeardFrankNPCID && stepID == rumHandinStepID:
		event.Box = &game.NpcDialogueBox{Items: []int{karamjanRumItemID, chestKeyItemID}}
		if t.quest.GetStage(player) == piratesStageStarted &&
			piratesHeld(player, karamjanRumItemID) {
			player.Inventory().DeleteNumber(karamjanRumItemID, 1)
			piratesGiveItem(player, chestKeyItemID, "")
			t.quest.SetStage(player, piratesStageKey)
		}
	case npcID == redbeardFrankNPCID && stepID == reclaimKeyStepID:
		piratesGiveItem(player, chestKeyItemID, "")
		event.Handled = true
	case npcID == luthasNPCID &&
		(stepID == paymentMessageID || bananaPaymentStepIDs[stepID]):
		if attrInt(player.GetAttribute(piratesBananaAttr)) >= 10 &&
			player.Inventory().GetAddableAmount(game.NewItem(coinsItemID, bananaWage)) < bananaWage {
			player.SendMessage("You can't carry all of your wages.")
			event.Handled = true
			event.End = true
			return
		}
		if bananaPaymentStepIDs[stepID] {
			t.payForBananas(player)
			event.Handled = true
		}
	case customsOfficerIDs[npcID] && rumConfiscateStepIDs[stepID]:
		if event.Text != "" {
			player.SendMessage(event.Text)
		}
		if piratesHeld(player, karamjanRumItemID) {
			player.Inventory().DeleteNumber(karamjanRumItemID, 1)
		}
		player.SetAttribute(piratesRumAttr, 0)
		event.Handled = true
	case sailToKaramjaStepIDs[stepID]:
		t.sailToKaramja(player)
		event.Handled = true
	case stepID == pandemoniumStepID:
		t.sailToPandemonium(player)
		event.Handled = true
	default:
		if fare, ok := sailBackFares[stepID]; ok {
			t.sailToPortSarim(player, fare)
			event.Handled = true
		}
	}
}

func (t *pirates) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.ItemID != karamjanRumItemID ||
		event.NpcID != redbeardFrankNPCID {
		return
	}
	player := event.Player
	if t.quest.GetStage(player) != piratesStageStarted ||
		!piratesHeld(player, karamjanRumItemID) {
		return
	}
	t.rt.startTranscript(player, redbeardFrankNPCID, piratesPage,
		"delivering-the-rum-talking-to-redbeard-frank", event.Target)
	event.Handled = true
}

// ---- crate / chest / items ----

func (t *pirates) payForBananas(player *game.Player) {
	if attrInt(player.GetAttribute(piratesBananaAttr)) < 10 {
		return
	}
	player.Inventory().Adds(coinsItemID, bananaWage)
	player.SendMessage("Luthas hands you 30 coins.")
	player.SetAttribute(piratesBananaAttr, 0)
	if attrInt(player.GetAttribute(piratesRumAttr)) == 1 {
		player.SetAttribute(piratesRumAttr, 2)
	}
}

func (t *pirates) packBanana(player *game.Player) {
	if !t.employed(player, 1) {
		player.SendMessage("Why would I want to do that?")
		return
	}
	stored := attrInt(player.GetAttribute(piratesBananaAttr))
	if stored >= 10 {
		player.SendMessage("The crate is already full.")
		return
	}
	if !piratesHeld(player, bananaItemID) {
		return
	}
	player.Inventory().DeleteNumber(bananaItemID, 1)
	player.SetAttribute(piratesBananaAttr, stored+1)
	player.PerformAnimation(packBananaAnimation, 0)
	game.SendSoundEffect(player, packBananaSound, 1, 0, 1)
	game.SendStatementDialogue(player, "You pack a banana into the crate.", true)
}

func (t *pirates) fillCrate(player *game.Player) {
	if !t.employed(player, 1) {
		player.SendMessage("Why would I want to do that?")
		return
	}
	stored := attrInt(player.GetAttribute(piratesBananaAttr))
	if stored >= 10 {
		player.SendMessage("The crate is already full.")
		return
	}
	carried := player.Inventory().GetAmount(bananaItemID)
	if carried <= 0 {
		player.SendMessage("You have no bananas to pack.")
		return
	}
	packed := min(carried, 10-stored)
	player.Inventory().DeleteNumber(bananaItemID, packed)
	player.SetAttribute(piratesBananaAttr, stored+packed)
	player.PerformAnimation(packBananaAnimation, 0)
	game.SendSoundEffect(player, packBananaSound, 1, 0, 1)
	text := "You pack all your bananas into the crate."
	if stored+packed >= 10 {
		text = "You fill the crate with bananas."
	}
	game.SendStatementDialogue(player, text, true)
}

func (t *pirates) stashRum(player *game.Player) {
	if !t.employed(player, 1) {
		player.SendMessage("Why would I want to do that?")
		return
	}
	if t.quest.GetStage(player) != piratesStageStarted {
		return
	}
	if attrInt(player.GetAttribute(piratesRumAttr)) >= 1 {
		player.SendMessage("There's already some rum in here...")
		return
	}
	if !piratesHeld(player, karamjanRumItemID) {
		return
	}
	player.Inventory().DeleteNumber(karamjanRumItemID, 1)
	player.SetAttribute(piratesRumAttr, 1)
	game.SendStatementDialogue(player, "You stash the rum in the crate.", true)
}

func (t *pirates) searchPlantationCrate(player *game.Player) {
	bananas := attrInt(player.GetAttribute(piratesBananaAttr))
	rum := attrInt(player.GetAttribute(piratesRumAttr)) == 1
	switch {
	case rum && bananas == 0:
		player.SendMessage("There is some rum in here, although with no bananas to cover it. It is a little obvious.")
	case bananas == 0:
		player.SendMessage("The crate is completely empty.")
	case bananas >= 10:
		player.SendMessage("The crate is full of bananas.")
	default:
		plural := "s"
		if bananas == 1 {
			plural = ""
		}
		player.SendMessage(fmt.Sprintf("The crate has %d banana%s inside.", bananas, plural))
	}
	if rum && bananas > 0 {
		player.SendMessage("There is also some rum stashed in here too.")
	}
}

func (t *pirates) searchStoreCrate(player *game.Player) {
	if !t.employed(player, 2) {
		player.SendMessage("Wydin won't let you into the stock room.")
		return
	}
	if !piratesWearingApron(player) {
		player.SendMessage("You need to put your white apron on first.")
		return
	}
	player.SendMessage("There are a lot of bananas in the crate.")
	if attrInt(player.GetAttribute(piratesRumAttr)) >= 2 {
		if piratesGiveItem(player, karamjanRumItemID, "") {
			player.SetAttribute(piratesRumAttr, 0)
			player.SendMessage("You find your bottle of rum in amongst the bananas.")
		}
		return
	}
	t.api.SendMultiChatboxPrompt(player, "Do you want to take a banana?",
		"Yes.", func() {
			if player.Inventory().IsFull() {
				player.SendMessage("You need more inventory space.")
				return
			}
			player.Inventory().Adds(bananaItemID, 1)
			player.SendMessage("You take a banana.")
		}, "No.", func() {})
}

func (t *pirates) useStockRoomDoor(player *game.Player, location game.Location) {
	origin, hasOrigin := t.doorOrigins[player]
	delete(t.doorOrigins, player)
	originX := player.Location().X
	if hasOrigin {
		originX = origin.X
	}
	entering := originX > location.X
	if entering && (!t.employed(player, 2) || !piratesWearingApron(player)) {
		variant := "retrieving-the-rum-trying-to-open-the-door-after-getting-the-job-while-not-wearing-a-white-apron"
		if !t.employed(player, 2) {
			variant = "retrieving-the-rum-trying-to-open-the-door-in-the-food-store-before-getting-the-job"
		}
		t.rt.startTranscript(player, wydinNPCID, piratesPage, variant, nil)
		return
	}
	x := location.X + 1
	if entering {
		x = location.X - 1
	}
	game.MovePlayerTo(player, game.Location{X: x, Y: location.Y, Z: location.Z})
}

// handleObjectRoute captures the stock-room door click's
// origin, and steps a shop-side crate click through the
// door before walking to the crate.
func (t *pirates) handleObjectRoute(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ObjectID == stockRoomDoorID {
		t.doorOrigins[event.Player] = event.SourceLocation
		return
	}
	if event.ObjectID != storeCrateID {
		return
	}
	player, source := event.Player, event.SourceLocation
	x, y := stockRoomDoorTile[0], stockRoomDoorTile[1]
	inShop := source.X >= x && source.X <= x+5 && source.Y >= y-3 && source.Y <= y+4
	if !inShop || !t.employed(player, 2) || !piratesWearingApron(player) {
		return
	}
	z := player.Location().Z
	search := false
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			search = strings.Contains(strings.ToLower(interactions[event.ClickType-1]), "search")
		}
	}
	game.MovePlayerTo(player, game.Location{X: x - 1, Y: y, Z: z})
	var walkToCrate func(tries int)
	walkToCrate = func(tries int) {
		t.later(player, 1, func() {
			if player.NeedsPlacement && tries < 3 {
				walkToCrate(tries + 1)
				return
			}
			if queue := player.MovementQueue(); queue != nil {
				queue.WalkToTile(
					game.Location{X: storeCrateTile[0] + 1, Y: storeCrateTile[1], Z: z},
					func() {
						face := game.Location{X: storeCrateTile[0], Y: storeCrateTile[1], Z: z}
						player.SetPositionToFace(&face)
						if search {
							t.searchStoreCrate(player)
						}
					}, queue.ReachedTile, true, 0)
			}
		})
	}
	walkToCrate(0)
}

func (t *pirates) closeChest(player *game.Player) {
	if !t.openingChests[player] {
		return
	}
	delete(t.openingChests, player)
	if sender := piratesSenderOf(player); sender != nil {
		sender.SendVarbit(12393, 0)
	}
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
}

func (t *pirates) unlockChest(player *game.Player) {
	if t.openingChests[player] {
		return
	}
	if t.quest.GetStage(player) != piratesStageKey ||
		!piratesHeld(player, chestKeyItemID) {
		player.SendMessage("The chest is locked.")
		return
	}
	t.openingChests[player] = true
	player.SendMessage("You unlock the chest.")
	player.SendMessage("All that's in the chest is a message...")
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
	}
	if sender := piratesSenderOf(player); sender != nil {
		sender.SendVarbit(12393, 1)
	}
	game.SendSoundEffect(player, chestOpenSound, 1, 0, 1)
	t.later(player, 4, func() {
		if !t.openingChests[player] {
			return
		}
		t.closeChest(player)
		if !piratesHeld(player, chestKeyItemID) ||
			t.quest.GetStage(player) != piratesStageKey {
			return
		}
		player.Inventory().DeleteNumber(chestKeyItemID, 1)
		piratesGiveItem(player, pirateMessageItemID, "")
		player.SendMessage("You take the message from the chest.")
	})
}

func (t *pirates) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	switch {
	case event.ObjectID == plantationCrateID && event.ItemID == bananaItemID:
		t.packBanana(event.Player)
		event.Handled = true
	case event.ObjectID == plantationCrateID && event.ItemID == karamjanRumItemID:
		t.stashRum(event.Player)
		event.Handled = true
	case event.ObjectID == pirateChestID && event.ItemID == chestKeyItemID:
		t.unlockChest(event.Player)
		event.Handled = true
	}
}

func (t *pirates) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player, objectID := event.Player, event.ObjectID
	option := ""
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			option = strings.ToLower(interactions[event.ClickType-1])
		}
	}
	if option == "" {
		option = strings.ToLower(event.Option)
	}
	switch {
	case objectID == plantationCrateID && strings.Contains(option, "search"):
		t.searchPlantationCrate(player)
		event.Handled = true
	case objectID == plantationCrateID && strings.Contains(option, "fill"):
		t.fillCrate(player)
		event.Handled = true
	case objectID == storeCrateID && strings.Contains(option, "search"):
		t.searchStoreCrate(player)
		event.Handled = true
	case objectID == stockRoomDoorID && strings.Contains(option, "open"):
		t.useStockRoomDoor(player, event.Location)
		event.Handled = true
	case objectID == pirateChestID && strings.Contains(option, "open"):
		player.SendMessage("The chest is locked.")
		event.Handled = true
	}
}

func (t *pirates) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	option := strings.ToLower(event.Option)
	if !piratesHeld(player, event.ItemID) {
		return
	}
	if event.ItemID == pirateMessageItemID && option == "read" {
		if t.quest.GetStage(player) == piratesStageKey {
			t.quest.SetStage(player, piratesStageNote)
		}
		if sender := piratesSenderOf(player); sender != nil {
			sender.SendInterface(piratesNoteInterface)
			for child := 1; child <= 11; child++ {
				text := ""
				switch child {
				case 5:
					text = "Visit the city of the White Knights. In the park,"
				case 6:
					text = "Saradomin points to the X which marks the spot."
				}
				sender.SendString(text, (piratesNoteInterface<<16)|child)
			}
		}
		event.Handled = true
	}
	if event.ItemID == casketItemID && option == "open" {
		needed := 3
		if piratesHeld(player, coinsItemID) {
			needed = 2
		}
		if player.Inventory().GetFreeSlots()+1 < needed {
			player.SendMessage("You need more inventory space.")
		} else {
			player.Inventory().DeleteNumber(casketItemID, 1)
			player.Inventory().Adds(coinsItemID, 450)
			player.Inventory().Adds(goldRingItemID, 1)
			player.Inventory().Adds(emeraldItemID, 1)
			player.SendMessage("You open the casket, and find One-Eyed Hector's treasure.")
		}
		event.Handled = true
	}
}

// ---- dig / gardener ----

func (t *pirates) handleCanUseItem(event *plugins.CanUseItemEvent) {
	if event == nil || event.Player == nil || event.ItemID != spadeItemID ||
		!strings.Contains(strings.ToLower(event.Option), "dig") {
		return
	}
	if !t.digForTreasure(event.Player) {
		return
	}
	allow := false
	event.Allow = &allow
}

func (t *pirates) digForTreasure(player *game.Player) bool {
	if t.quest.GetStage(player) != piratesStageNote {
		return false
	}
	position := player.Location()
	distance := max(abs(position.X-treasureTile.X), abs(position.Y-treasureTile.Y))
	if distance > 1 || position.Z != treasureTile.Z {
		return false
	}
	if t.digging[player] {
		return true
	}
	player.PerformAnimation(830, 0)
	// The first dig only wakes the gardener.
	if attrInt(player.GetAttribute(piratesDugAttr)) == 0 {
		player.SetAttribute(piratesDugAttr, 1)
		t.spawnGardener(player)
		return true
	}
	if t.gardenerThreatens(player) {
		player.SendMessage("I can't dig up anything with him attacking me!")
		return true
	}
	if player.Inventory().IsFull() {
		player.SendMessage("You need more inventory space.")
		return true
	}
	player.SendMessage("You dig a hole in the ground...")
	t.digging[player] = true
	t.later(player, 4, func() {
		delete(t.digging, player)
		if t.quest.GetStage(player) != piratesStageNote || !player.IsRegistered() {
			return
		}
		if player.Inventory().IsFull() {
			player.SendMessage("You need more inventory space.")
			return
		}
		player.SendMessage("and find a little chest of treasure.")
		t.quest.Complete(player, CompleteOptions{})
	})
	return true
}

func (t *pirates) spawnGardener(player *game.Player) {
	npc := t.api.SpawnNpc(gardenerNPCID, gardenerTile, player)
	if npc == nil {
		return
	}
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	npc.SetSkipDefaultRespawn(true)
	npc.ForceChat(gardenerShout)
	if combat := npc.GetCombat(); combat != nil {
		combat.Attack(&player.Mobile)
	}
	t.gardener[player] = npc
}

func (t *pirates) gardenerThreatens(player *game.Player) bool {
	npc := t.gardener[player]
	if npc == nil {
		return false
	}
	if !npc.IsRegistered() || npc.CurrentHitpoints() <= 0 {
		delete(t.gardener, player)
		return false
	}
	return npc.Location().IsWithinDistance(player.Location(), 8)
}

func (t *pirates) cleanupGardener(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	t.closeChest(player)
	delete(t.sailing, player)
	if npc := t.gardener[player]; npc != nil {
		t.api.RemoveNpc(npc)
	}
	delete(t.gardener, player)
	delete(t.digging, player)
}

// ---- travel / voyage ----

func piratesPayFare(player *game.Player, fare int) bool {
	if fare <= 0 {
		return true
	}
	if player.Inventory().GetAmount(coinsItemID) < fare {
		return false
	}
	player.Inventory().DeleteNumber(coinsItemID, fare)
	return true
}

func (t *pirates) sailToKaramja(player *game.Player) {
	if t.sailing[player] {
		return
	}
	fare := piratesFare
	if piratesWearsGloves(player) {
		fare = piratesGlovesFare
	}
	if !piratesPayFare(player, fare) {
		player.SendMessage("You don't have enough coins to pay for passage.")
		return
	}
	t.voyage(player, musaPointLanding, toKaramjaRoute,
		"The ship arrives at Karamja.", fare)
}

func (t *pirates) sailToPortSarim(player *game.Player, fare int) bool {
	if t.sailing[player] {
		return false
	}
	if !piratesPayFare(player, fare) {
		player.SendMessage(fmt.Sprintf(
			"You do not have enough coins to pay passage, you need %d.", fare))
		return false
	}
	t.voyage(player, portSarimLanding, toPortSarimRoute,
		"The ship arrives at Port Sarim.", fare)
	return true
}

func (t *pirates) payFareToPortSarim(player *game.Player) {
	if !piratesWearsGloves(player) {
		t.sailToPortSarim(player, piratesFare)
		return
	}
	if t.sailing[player] {
		return
	}
	if player.Inventory().GetAmount(coinsItemID) < piratesGlovesFare {
		player.SendMessage("You do not have enough coins to pay passage. You need 15 when wearing the Karamja gloves.")
		return
	}
	piratesPayFare(player, piratesGlovesFare)
	player.SendMessage("The officer smiles as she recognises your Karamja gloves and lets you pass for half price - 15 coins.")
	t.voyage(player, portSarimLanding, toPortSarimRoute,
		"The ship arrives at Port Sarim.", 0)
}

func (t *pirates) sailToPandemonium(player *game.Player) {
	if t.sailing[player] {
		return
	}
	if !piratesPayFare(player, piratesFare) {
		player.SendMessage("You don't have enough coins to pay for passage.")
		return
	}
	t.sail(player, pandemoniumLanding, "the Pandemonium", piratesFare)
}

func (t *pirates) sail(player *game.Player, destination game.Location, port string, fare int) {
	t.sailing[player] = true
	if fare > 0 {
		player.SendMessage(fmt.Sprintf("You pay the boarding charge of %d coins.", fare))
	}
	player.SendMessage("You board the ship and sail to " + port + ".")
	t.later(player, 5, func() {
		delete(t.sailing, player)
		if player.IsRegistered() {
			game.MovePlayerTo(player, destination)
		}
	})
}

// shipAtSea is the voyage instance: one chunk of the
// ship at sea (3064,3208 plane 1).
type shipAtSea struct {
	owner       *game.Player
	tia         *game.TemplatedInstanceArea
	destination game.Location
	quest       *pirates
	arrived     bool
}

func (t *pirates) voyage(player *game.Player, destination game.Location, route int, arrival string, fare int) {
	t.sailing[player] = true
	if fare > 0 {
		player.SendMessage(fmt.Sprintf("You pay %d coins and board the ship.", fare))
	}
	tia := game.NewTemplatedInstanceArea(1, 1)
	tia.SetChunk(0, 0, 0, &game.TemplateChunk{
		SourceChunkX: 3064 >> 3, SourceChunkY: 3208 >> 3,
		SourcePlane: 1, Rotation: 0,
	})
	ship := &shipAtSea{owner: player, tia: tia, destination: destination, quest: t}
	area := tia.PrivateArea.Area
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == player {
			if tasks := t.rt.taskManager(); tasks != nil {
				tasks.CancelTasks(ship)
			}
			if t.sailing[player] {
				t.arrive(player, ship, logout)
			}
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	no := false
	area.CanTeleportHook = func(p *game.Player, limit int, dest any) *bool { return &no }
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool { return &no }

	if manager := player.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	game.MovePlayerTo(player, tia.Tile(0, 0, 0))
	area.Enter(player)
	t.api.EmitCustomEvent("audio:play-song",
		map[string]any{"player": player, "trackId": seaSong})
	if sender := piratesSenderOf(player); sender != nil {
		sender.SendJingle(sailingJingle, 0)
		sender.SendInterfaceScriptWithArgs(mainModalOpenScript,
			game.ClientScriptInt(shipJourneyBackground), game.ClientScriptInt(0))
		sender.SendInterface(shipJourneyInterface)
		sender.SendClientScript(shipJourneyScript, game.ClientScriptInt(route))
		for _, slot := range []int{76, 81, 82} {
			sender.CloseSubInterface((161 << 16) | slot)
		}
		for _, tab := range voyageTabs {
			sender.CloseSubInterface((161 << 16) | tab[0])
		}
	}
	t.later(ship, shipJourneyTicks, func() {
		t.arrive(player, ship, false)
		area.Leave(player, false)
		game.SendStatementDialogue(player, arrival, true)
	})
}

func (t *pirates) arrive(player *game.Player, ship *shipAtSea, logout bool) {
	if ship.arrived {
		return
	}
	ship.arrived = true
	delete(t.sailing, player)
	game.MovePlayerTo(player, ship.destination)
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(false)
	}
	if logout {
		return
	}
	if ship.destination == portSarimLanding {
		t.api.EmitCustomEvent("ferries:arrived", map[string]any{
			"player": player, "route": "musa-point-port-sarim",
		})
	}
	if sender := piratesSenderOf(player); sender != nil {
		sender.SendTabInterface(0, 593)
		sender.SendTabInterface(5, 541)
		sender.SendTabInterface(6, player.Spellbook().InterfaceID())
		for _, tab := range voyageTabs {
			sender.SendTabInterface(tab[0], tab[1])
		}
	}
	player.Inventory().RefreshItems()
	player.Equipment().RefreshItems()
	if sender := piratesSenderOf(player); sender != nil {
		sender.SendInterfaceRemoval()
		sender.SendInterfaceScriptWithArgs(mainModalOpenScript,
			game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	}
}

// searchedForRum: the customs officer searches anyone
// leaving Karamja with rum mid-quest.
func (t *pirates) searchedForRum(event *plugins.NpcInteractionEvent) bool {
	player := event.Player
	if !piratesHeld(player, karamjanRumItemID) ||
		t.quest.GetStage(player) >= piratesStageComplete {
		return false
	}
	npcID := event.NpcID
	if npcID == 0 {
		npcID = customsOfficerNPCID
	}
	t.rt.startTranscript(player, npcID, "Customs officer",
		"standard-dialogue-before-completing-pirate-s-treasure", event.NPC)
	return true
}

func (t *pirates) travelToKaramja(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	t.sailToKaramja(event.Player)
	return true
}

func (t *pirates) travelToPandemonium(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	t.sailToPandemonium(event.Player)
	return true
}

func (t *pirates) travelToPortSarim(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if !t.searchedForRum(event) {
		t.payFareToPortSarim(event.Player)
	}
	return true
}

func (t *pirates) travelFromKaramjaToPandemonium(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if !t.searchedForRum(event) {
		t.sailToPandemonium(event.Player)
	}
	return true
}

// ---- reward / register ----

func (t *pirates) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if !opts.experience() {
		return
	}
	p.Skills().AddExperiences(game.SkillCooking, piratesCookingXP)
}

func registerPiratesTreasure(rt *runtime, api *plugins.Api) *pirates {
	jingle := piratesJingle
	casket := casketItemID
	t := &pirates{
		rt: rt, api: api,
		doorOrigins:   make(map[*game.Player]game.Location),
		gardener:      make(map[*game.Player]*game.NPC),
		digging:       make(map[*game.Player]bool),
		sailing:       make(map[*game.Player]bool),
		openingChests: make(map[*game.Player]bool),
	}
	rt.pirates = t
	t.quest = rt.registerQuest(api, QuestDef{
		Key:                "pirates_treasure",
		Name:               "Pirate's Treasure",
		VarpID:             piratesVarp,
		HasVarp:            true,
		StartedValue:       intPtr(piratesStageStarted),
		CompletionValue:    intPtr(piratesStageComplete),
		QuestPoints:        2,
		CompletionJingleID: &jingle,
		XPRewards: []XPReward{
			{SkillID: game.SkillCooking, Amount: piratesCookingXP, Label: "Cooking"},
		},
		RewardItemID:    &casket,
		ScrollItemID:    &casket,
		RewardItemLabel: "One-Eyed Hector's Treasure",
		BuildJournal:    t.journal,
		OnReward:        t.onReward,
	})
	api.PersistAttribute(piratesEmploymentAttr)
	api.PersistAttribute(piratesBananaAttr)
	api.PersistAttribute(piratesRumAttr)
	api.PersistAttribute(piratesDugAttr)
	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", t.handleChoice)
	api.OnCustomEvent("npc-dialogue:condition", t.handleConditionMet)
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnItemOnNpc(t.handleItemOnNpc, nil)
	api.OnItemOnObject(t.handleItemOnObject, nil)
	api.OnObjectInteraction(t.handleObjectInteraction)
	api.OnObjectRoute(t.handleObjectRoute)
	api.OnItemAction(t.handleItemAction)
	api.OnCanUseItem(t.handleCanUseItem)
	api.OnNpcsInteraction(
		[]string{"Seaman Thresnor", "Seaman Lorris", "Captain Tobias"},
		map[string]plugins.NpcInteractionHandler{
			"Travel": t.travelToKaramja, "Musa Point": t.travelToKaramja,
			"The Pandemonium": t.travelToPandemonium,
		})
	api.OnNpcInteraction("Customs officer", map[string]plugins.NpcInteractionHandler{
		"Travel": t.travelToPortSarim, "Port Sarim": t.travelToPortSarim,
		"The Pandemonium": t.travelFromKaramjaToPandemonium,
	})
	api.OnPlayerLogout(t.cleanupGardener)
	return t
}
