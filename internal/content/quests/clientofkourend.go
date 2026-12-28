package quests

import (
	"strconv"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Client of Kourend (ClientOfKourend.Quest.js, 733 lines).
// Words come from the "Client of Kourend" transcript page;
// this file supplies the variant selector for Veos and the
// five general store owners, the start hook, the
// prose-condition answers, the feather-on-scroll quill
// creation, the per-city note-taking, the orb
// hand-over/shattering and the completion.
//
// Stages: 0 not started, 1 Veos gave the enchanted scroll,
// 2 all five store owners interviewed, 3 Veos took the
// scroll and quill and gave the mysterious orb, 4 orb
// shattered at the Dark Altar, 5 complete (1 QP, Kharedst's
// memoirs, two antique lamps). Varbit 5619 veos_progress
// (varp 1566) is the wire stage: 3 sends 4, 4 sends 5,
// completion sends 9 (the Kourend Castle Teleport unlock).
// House bits 5620-5624 and reveal 5625 ride the same varp.
//
// Gaps/approximations (upstream's, kept): the X Marks the
// Spot requirement gates Veos's variant with no refusal
// branch; the quest conversation is only at the Piscarilius
// Veos (10724), Port Sarim Veos keeps X Marks plus the
// WXJllC boat handoff to 1825,3691; "lost" means not in the
// backpack (bank uninspected) except the memoir reclaim; a
// full backpack refuses the orb handover at stage 2; orb
// activation must be within 6 tiles of the Dark Altar
// (1715,3882); store owners' "Let's trade" closes the chat.
// Go-side: the choice/line sailing emits ferries:travel
// (no Go Ferries producer answers yet, the Sea Slug limit);
// only the Piscarilius landing falls back to the plain
// move, Land's End / Port Sarim choices emit unanswered.
// The zeah-visited attribute stores 1/0 (upstream a bool).

const (
	cokPage      = "Client of Kourend"
	cokStartHook = "quest:client-of-kourend:start"
	cokXMarksKey = "x_marks_the_spot"

	cokHousesAttr      = "quest.client_of_kourend.houses"
	cokZeahVisitedAttr = "kourend:visited"

	cokStageStarted  = 1
	cokStageGathered = 2
	cokStageOrb      = 3
	cokStageOrbUsed  = 4
	cokStageComplete = 5

	cokVarpID          = 1566 // veos_quest
	cokProgressVarbit  = 5619 // veos_progress
	cokRevealVarbit    = 5625 // veos_reveal
	cokZeahVisitedBit  = 4897 // zeah_playerhasvisited
	cokWireOrb         = 4
	cokWireActivated   = 5
	cokWireComplete    = 9
	cokDarkAltarRange  = 6
	cokLampXP          = 500
	cokVeosSailAction  = "WXJllC"
	cokMemoirsLine     = "I do have some things for you. Enjoy!"
	cokPostQuestVar    = "standard-dialogue-at-port-piscarilius"
	cokMissingMemoirs  = "drsnpy"
	cokHasMemoirs      = "K8j5Z5"
	cokLostScrollFull  = "T3xEGO"
	cokLostScroll      = "kKFnIP"
	cokHasScroll       = "p0TYrl"
	cokHasScrollQuill  = "YcV-DQ"
	cokLostOrb         = "LXZxal"
	cokHasOrb          = "mJAvYg"
	cokLostOrbFull     = "5IoSGv"
	cokLostOrbAgain    = "LIGbQM"
	cokStartScrollMsg  = "qcqaI2"
	cokQuillReceive    = "BB5wZw"
	cokScrollReturnMsg = "y6wsrd"
	cokItemsRemovedMsg = "4hbSAK"
	cokOrbReceive      = "YtCvIQ"
	cokOrbHandMsg      = "jTrDuG"
	cokOrbSameAction   = "R1UtTW"
	cokOrbAnotherMsg   = "xa0SlA"
	cokOrbShatterMsg   = "vy1GZz"
	cokCompleteAction  = "M9w-_K"

	cokEnchantedScrollID = 21259
	cokEnchantedQuillID  = 21260
	cokMysteriousOrbID   = 21261
	cokAntiqueLampID     = 21262
	cokMemoirsID         = 21760
	cokBrokenGlassID     = 690

	cokPiscariliusVeosID = 10724
)

var cokDarkAltarTile = game.Location{X: 1715, Y: 3882, Z: 0}
var cokPiscariliusLanding = game.Location{X: 1825, Y: 3691, Z: 0}

var cokPortSarimVeosIDs = map[int]bool{8484: true, 10723: true}

var cokFeatherIDs = []int{314, 10087, 10088, 10089, 10090, 10091}

var cokPortSarimDestinations = map[string]string{
	"I'd like to travel to Port Piscarilius, please.": "kourend-piscarilius",
	"I'd like to travel to Land's End, please.":       "kourend-landsend",
}

var cokPiscariliusDestinations = map[string]string{
	"Travel to Port Sarim.": "kourend-sarim",
	"Travel to Land's End.": "kourend-landsend",
}

var cokVeosDepartureLines = map[string]bool{
	"As you wish.": true,
	"As you wish, I hope you don't get seasick, it is a long voyage.": true,
}

var cokKourendLandings = map[string]bool{
	"kourend-piscarilius": true,
	"kourend-landsend":    true,
}

// cokHouse is one house bit: its varbit, transcript
// variant and step ids.
type cokHouse struct {
	bit                int
	varbitID           int
	label              string
	variant            string
	npcID              int
	notLastConditionID string
	lastConditionID    string
	doneMessageID      string
	lastMessageID      string
}

var cokHouses = []cokHouse{
	{1 << 0, 5620, "Port Piscarilius", "leenz-the-port-piscarilius-general-store-owner",
		6986, "wNJVb3", "pH0iXc", "R-bhsE", "X2sNMn"},
	{1 << 1, 5621, "Arceuus", "regath-the-arceuus-general-store-owner",
		7056, "WDvImY", "DdB4Kn", "wgj-O3", "zWo1vb"},
	{1 << 2, 5622, "Lovakengj", "munty-the-lovakengj-general-store-owner",
		7088, "9RoiXa", "CX8Or4", "VGPooZ", "i22ChP"},
	// Jennifer is NpcIdentifiers.JENNIFER (305) upstream.
	{1 << 3, 5623, "Shayzien", "jennifer-the-shayzien-general-store-owner",
		305, "bXrAXE", "R1Oi1W", "R1DD-x", "-_CRFq"},
	{1 << 4, 5624, "Hosidius", "horace-the-hosidius-general-store-owner",
		6943, "k-BFhJ", "isK3zK", "2vhmBN", "6fZqvf"},
}

const cokAllHousesMask = (1 << 5) - 1

var cokQuillMissingIDs = map[string]bool{
	"Cilrda": true, "oG6z8m": true, "aPRr0n": true, "Dk0yH3": true, "E5Lcds": true,
}

var cokQuillPresentIDs = map[string]bool{
	"Lm11Ba": true, "6LpQ8J": true, "Rd8R--": true, "fC7NCS": true, "hH5vKB": true,
}

func cokHouseByNPC(npcID int) *cokHouse {
	for i := range cokHouses {
		if cokHouses[i].npcID == npcID {
			return &cokHouses[i]
		}
	}
	return nil
}

func cokHouseByMessage(stepID string) (*cokHouse, bool) {
	for i := range cokHouses {
		if cokHouses[i].doneMessageID == stepID {
			return &cokHouses[i], false
		}
		if cokHouses[i].lastMessageID == stepID {
			return &cokHouses[i], true
		}
	}
	return nil, false
}

// ---- shared phase-132 worker-A helpers ----

func k132aHeld(p *game.Player, itemID int) bool {
	return p != nil && p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0
}

func k132aBanked(p *game.Player, itemID int) bool {
	if p == nil {
		return false
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

func k132aOwns(p *game.Player, itemID int) bool {
	return k132aHeld(p, itemID) || k132aBanked(p, itemID)
}

// k132aGive adds one item; already-held counts, a full
// backpack refuses (upstream give()).
func k132aGive(p *game.Player, itemID int) bool {
	if k132aHeld(p, itemID) {
		return true
	}
	if p.Inventory().GetFreeSlots() < 1 {
		return false
	}
	p.Inventory().Adds(itemID, 1)
	return k132aHeld(p, itemID)
}

// k132aQuestComplete reads another quest's completion
// through the registry (the quest:is-complete emit); an
// unregistered key reads false, as upstream unanswered.
func k132aQuestComplete(rt *runtime, p *game.Player, key string) bool {
	if quest := rt.questByKey(key); quest != nil {
		return quest.IsComplete(p)
	}
	return false
}

// k132aQuestStage reads another quest's stage, falling
// back to the saved stage attribute when unregistered
// (upstream's emit-then-attribute fallback).
func k132aQuestStage(rt *runtime, p *game.Player, key string) int {
	if quest := rt.questByKey(key); quest != nil {
		return quest.GetStage(p)
	}
	return attrInt(p.GetAttribute(stageAttribute(key)))
}

type k132aZone struct {
	minX, maxX, minY, maxY int
	levels                 []int
}

func (z k132aZone) contains(loc game.Location) bool {
	if loc.X < z.minX || loc.X > z.maxX || loc.Y < z.minY || loc.Y > z.maxY {
		return false
	}
	if z.levels == nil {
		return true
	}
	for _, level := range z.levels {
		if loc.Z == level {
			return true
		}
	}
	return false
}

func (z k132aZone) pluginZone() *plugins.Zone {
	return &plugins.Zone{
		MinX: z.minX, MaxX: z.maxX, MinY: z.minY, MaxY: z.maxY,
		Levels: z.levels,
	}
}

func k132aMove(p *game.Player, to game.Location) {
	if p != nil {
		game.MovePlayerTo(p, to)
	}
}

// k132aSpawnOwner spawns an owner-only, non-wandering NPC
// (upstream spawnNpc ownerOnly + wanderRadius 0).
func k132aSpawnOwner(api *plugins.Api, id int, loc game.Location, owner *game.Player) *game.NPC {
	if api == nil {
		return nil
	}
	npc := api.SpawnNpc(id, loc, owner)
	if npc != nil {
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
	}
	return npc
}

// ---- Client of Kourend state ----

type clientOfKourend struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	lampPending    map[*game.Player]*cokLampRequest
	travelPending  map[*game.Player]cokTravelChoice
	memoirsPending map[*game.Player]bool
}

type cokLampRequest struct {
	item game.Item
	slot int
}

type cokTravelChoice struct {
	npcID int
	route string
}

func (c *clientOfKourend) houses(p *game.Player) int {
	return attrInt(p.GetAttribute(cokHousesAttr))
}

func (c *clientOfKourend) hasHouse(p *game.Player, house *cokHouse) bool {
	return c.houses(p)&house.bit != 0
}

func (c *clientOfKourend) allOtherHouses(p *game.Player, houseBit int) bool {
	mask := cokAllHousesMask &^ houseBit
	return c.houses(p)&mask == mask
}

func (c *clientOfKourend) markHouse(p *game.Player, house *cokHouse) {
	if bits := c.houses(p); bits&house.bit == 0 {
		p.SetAttribute(cokHousesAttr, bits|house.bit)
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(house.varbitID, 1)
	}
}

func (c *clientOfKourend) questActive(p *game.Player) bool {
	return c.quest.GetStage(p) >= cokStageStarted && !c.quest.IsComplete(p)
}

func (c *clientOfKourend) removeOneFeather(p *game.Player) {
	for _, itemID := range cokFeatherIDs {
		if k132aHeld(p, itemID) {
			p.Inventory().DeleteNumber(itemID, 1)
			return
		}
	}
}

func (c *clientOfKourend) syncHouseVarbits(p *game.Player) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	bits := c.houses(p)
	for i := range cokHouses {
		value := 0
		if bits&cokHouses[i].bit != 0 {
			value = 1
		}
		sender.SendVarbit(cokHouses[i].varbitID, value)
	}
	reveal := 0
	if bits&cokAllHousesMask == cokAllHousesMask {
		reveal = 1
	}
	sender.SendVarbit(cokRevealVarbit, reveal)
}

func (c *clientOfKourend) wireValue(stage int, p *game.Player) int {
	switch {
	case stage >= cokStageComplete:
		return cokWireComplete
	case stage == cokStageOrb:
		return cokWireOrb
	case stage == cokStageOrbUsed:
		return cokWireActivated
	default:
		return stage
	}
}

// ---- dialogue ----

func (c *clientOfKourend) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player := ctx.Player
	// A new Talk-to discards a cancelled travel choice.
	if ctx.NpcID == cokPiscariliusVeosID || cokPortSarimVeosIDs[ctx.NpcID] {
		delete(c.travelPending, player)
	}
	if house := cokHouseByNPC(ctx.NpcID); house != nil {
		if c.questActive(player) {
			return plugins.DialogueVariant(house.variant)
		}
		return nil
	}
	if ctx.NpcID != cokPiscariliusVeosID {
		return nil
	}
	if c.quest.IsComplete(player) {
		return plugins.DialogueVariant(cokPostQuestVar)
	}
	switch stage := c.quest.GetStage(player); {
	case stage >= cokStageOrbUsed:
		return plugins.DialogueVariant("finishing-up")
	case stage >= cokStageOrb:
		return plugins.DialogueVariant("returning-to-veos-talking-to-veos-again-after-receiving-the-orb")
	case stage >= cokStageGathered:
		return plugins.DialogueVariant("returning-to-veos")
	case stage >= cokStageStarted:
		return plugins.DialogueVariant("starting-off-talking-to-veos-again")
	}
	if k132aQuestComplete(c.rt, player, cokXMarksKey) {
		return plugins.DialogueVariant("starting-off")
	}
	return nil
}

func (c *clientOfKourend) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	player := event.Player
	answer := func(b bool) *bool { return &b }
	if house := cokHouseByNPC(event.NpcID); house != nil {
		switch {
		case event.StepID == house.notLastConditionID:
			return answer(!c.allOtherHouses(player, house.bit))
		case event.StepID == house.lastConditionID:
			return answer(c.allOtherHouses(player, house.bit))
		case cokQuillMissingIDs[event.StepID]:
			return answer(!(k132aHeld(player, cokEnchantedScrollID) &&
				k132aHeld(player, cokEnchantedQuillID)))
		case cokQuillPresentIDs[event.StepID]:
			return answer(k132aHeld(player, cokEnchantedScrollID) &&
				k132aHeld(player, cokEnchantedQuillID))
		}
		return nil
	}
	if event.NpcID != cokPiscariliusVeosID {
		return nil
	}
	hasScroll := k132aHeld(player, cokEnchantedScrollID)
	hasQuill := k132aHeld(player, cokEnchantedQuillID)
	hasOrb := k132aHeld(player, cokMysteriousOrbID)
	full := player.Inventory().GetFreeSlots() == 0
	switch event.StepID {
	case cokHasMemoirs:
		return answer(k132aOwns(player, cokMemoirsID))
	case cokMissingMemoirs:
		return answer(!k132aOwns(player, cokMemoirsID))
	case cokLostScrollFull:
		return answer(!hasScroll && full)
	case cokLostScroll:
		return answer(!hasScroll)
	case cokHasScroll:
		return answer(hasScroll)
	case cokHasScrollQuill:
		return answer(hasScroll && hasQuill)
	case cokLostOrb, cokLostOrbAgain:
		return answer(!hasOrb)
	case cokHasOrb:
		return answer(hasOrb)
	case cokLostOrbFull:
		return answer(!hasOrb && full)
	}
	return nil
}

func (c *clientOfKourend) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != cokStartHook || event.NPCID != cokPiscariliusVeosID {
		return
	}
	if c.quest.GetStage(event.Player) == 0 {
		c.quest.SetStage(event.Player, cokStageStarted)
	}
}

// ---- sailing ----

func (c *clientOfKourend) markZeahVisited(p *game.Player) {
	p.SetAttribute(cokZeahVisitedAttr, 1)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(cokZeahVisitedBit, 1)
	}
}

func (c *clientOfKourend) landAtPiscarilius(p *game.Player) {
	k132aMove(p, cokPiscariliusLanding)
	c.markZeahVisited(p)
}

func (c *clientOfKourend) rememberSailChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !cokPortSarimVeosIDs[event.NPCID] && event.NPCID != cokPiscariliusVeosID {
		return
	}
	delete(c.travelPending, event.Player)
	destinations := cokPortSarimDestinations
	if event.NPCID == cokPiscariliusVeosID {
		destinations = cokPiscariliusDestinations
	}
	if route, ok := destinations[event.Option]; ok {
		c.travelPending[event.Player] = cokTravelChoice{npcID: event.NPCID, route: route}
	}
}

func (c *clientOfKourend) finishSailLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	pending, ok := c.travelPending[event.Player]
	if !ok || pending.npcID != event.NPCID || !cokVeosDepartureLines[event.Text] {
		return
	}
	player, route := event.Player, pending.route
	previous := event.After
	event.After = func() {
		if previous != nil {
			previous()
		}
		delete(c.travelPending, player)
		request := &FerriesTravelEvent{Player: player, Route: route}
		if c.api != nil {
			c.api.EmitCustomEvent("ferries:travel", request)
		}
		if !request.Handled && route == "kourend-piscarilius" {
			// No Go Ferries producer yet: the plain move
			// (the Sea Slug fallback shape).
			c.landAtPiscarilius(player)
		}
	}
}

// shipArrived marks the Kourend landing whoever sails it.
func (c *clientOfKourend) shipArrived(payload any) {
	var player *game.Player
	var route string
	switch event := payload.(type) {
	case *FerriesTravelEvent:
		if event != nil {
			player, route = event.Player, event.Route
		}
	case map[string]any:
		player, _ = event["player"].(*game.Player)
		route, _ = event["route"].(string)
	}
	if player != nil && cokKourendLandings[route] {
		c.markZeahVisited(player)
	}
}

// ---- memoirs reclaim ----

func (c *clientOfKourend) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != cokPiscariliusVeosID || event.StepID != cokMissingMemoirs {
		return
	}
	delete(c.memoirsPending, event.Player)
	if k132aOwns(event.Player, cokMemoirsID) {
		return
	}
	if !k132aGive(event.Player, cokMemoirsID) {
		c.memoirsPending[event.Player] = true
	}
}

func (c *clientOfKourend) handleMemoirsLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != cokPiscariliusVeosID || !c.memoirsPending[event.Player] ||
		event.Text != cokMemoirsLine {
		return
	}
	delete(c.memoirsPending, event.Player)
	event.Skip = true
	event.Player.SendMessage("You need a free inventory space.")
}

// ---- orb / quill / lamp ----

func (c *clientOfKourend) activateOrb(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != cokMysteriousOrbID {
		return false
	}
	player := event.Player
	if !c.questActive(player) || c.quest.GetStage(player) < cokStageOrb {
		return true
	}
	if !k132aHeld(player, cokMysteriousOrbID) {
		return true
	}
	variant := "activating-the-orb-trying-to-activate-the-orb-in-a-different-location"
	if player.Location().IsWithinDistance(cokDarkAltarTile, cokDarkAltarRange) {
		variant = "activating-the-orb-using-the-activate-option-on-the-mysterious-orb-by-the-dark-altar"
	}
	c.rt.startTranscript(player, cokPiscariliusVeosID, cokPage, variant, nil)
	return true
}

func (c *clientOfKourend) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.UsedItemID != cokEnchantedScrollID && event.UsedWithItemID != cokEnchantedScrollID {
		return
	}
	player := event.Player
	if !c.questActive(player) {
		return
	}
	event.Handled = true
	otherID := event.UsedWithItemID
	if event.UsedWithItemID == cokEnchantedScrollID {
		otherID = event.UsedItemID
	}
	for _, featherID := range cokFeatherIDs {
		if otherID == featherID {
			variant := "starting-off-using-a-feather-on-enchanted-scroll"
			if k132aHeld(player, cokEnchantedQuillID) {
				variant = "starting-off-using-a-feather-on-enchanted-scroll-trying-to-create-another-enchanted-quill-with-a-feather"
			}
			c.rt.startTranscript(player, cokPiscariliusVeosID, cokPage, variant, nil)
			return
		}
	}
	if otherID == cokEnchantedQuillID {
		c.rt.startTranscript(player, cokPiscariliusVeosID, cokPage,
			"starting-off-using-a-feather-on-enchanted-scroll-trying-to-create-another-enchanted-quill-with-an-enchanted-quill", nil)
	}
}

func (c *clientOfKourend) rubLamp(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != cokAntiqueLampID {
		return false
	}
	player := event.Player
	item := player.Inventory().Get(event.Slot)
	request := &cokLampRequest{item: item, slot: event.Slot}
	c.lampPending[player] = request
	c.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player: player,
		Title:  "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, statName string) *string {
			return c.confirmLamp(player, request, skill, statName)
		},
	})
	return true
}

func (c *clientOfKourend) confirmLamp(player *game.Player, request *cokLampRequest, skill int, statName string) *string {
	if c.lampPending[player] != request {
		return nil
	}
	delete(c.lampPending, player)
	inv := player.Inventory()
	if held := inv.Get(request.slot); held.ID() != request.item.ID() ||
		held.Amount() != request.item.Amount() {
		return nil
	}
	skills := player.Skills()
	before := skills.Experience(skill)
	skills.AddExperienceWithMultipliers(skill, cokLampXP, true)
	if skills.Experience(skill) == before {
		return nil
	}
	inv.DeleteAtSlot(request.slot, 1, true)
	name := statName
	if name == "" {
		name = game.SkillName(skill)
	}
	text := "You have been awarded " + strconv.Itoa(cokLampXP) + " " + name + " XP!"
	return &text
}

// ---- dialogue actions ----

func (c *clientOfKourend) handleOrbGrant(event *game.NpcDialogueActionEvent) bool {
	if !k132aGive(event.Player, cokMysteriousOrbID) {
		event.Player.SendMessage("You need a free inventory space.")
		event.End = true
		return false
	}
	if c.quest.GetStage(event.Player) < cokStageOrb {
		c.quest.SetStage(event.Player, cokStageOrb)
	}
	return true
}

func (c *clientOfKourend) handleMessageAction(event *game.NpcDialogueActionEvent) {
	player := event.Player
	switch event.StepID {
	case cokStartScrollMsg, cokScrollReturnMsg:
		k132aGive(player, cokEnchantedScrollID)
	case cokItemsRemovedMsg:
		player.Inventory().DeleteNumber(cokEnchantedScrollID, 1)
		player.Inventory().DeleteNumber(cokEnchantedQuillID, 1)
	case cokOrbHandMsg, cokOrbAnotherMsg:
		k132aGive(player, cokMysteriousOrbID)
	case cokOrbShatterMsg:
		if k132aHeld(player, cokMysteriousOrbID) {
			player.Inventory().DeleteNumber(cokMysteriousOrbID, 1)
			k132aGive(player, cokBrokenGlassID)
		}
		if c.quest.GetStage(player) < cokStageOrbUsed {
			c.quest.SetStage(player, cokStageOrbUsed)
		}
	default:
		house, last := cokHouseByMessage(event.StepID)
		if house == nil {
			return
		}
		c.markHouse(player, house)
		if last {
			if sender := questSenderOf(player); sender != nil {
				sender.SendVarbit(cokRevealVarbit, 1)
			}
			if c.quest.GetStage(player) < cokStageGathered {
				c.quest.SetStage(player, cokStageGathered)
			}
		}
	}
}

func (c *clientOfKourend) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.StepID == cokVeosSailAction && cokPortSarimVeosIDs[event.NPCID] {
		event.Handled = true
		c.landAtPiscarilius(event.Player)
		return
	}
	if event.NPCID != cokPiscariliusVeosID && cokHouseByNPC(event.NPCID) == nil {
		return
	}
	// Message steps arrive once, kind "message" (the Go
	// playback shape); act on that emission only.
	if event.Kind == "message" {
		c.handleMessageAction(event)
		return
	}
	if event.Action == "receive" {
		switch event.StepID {
		case cokQuillReceive:
			event.Handled = true
			c.removeOneFeather(event.Player)
			k132aGive(event.Player, cokEnchantedQuillID)
		case cokOrbReceive:
			event.Handled = true
			c.handleOrbGrant(event)
		}
		return
	}
	switch event.StepID {
	case cokOrbSameAction:
		event.Handled = true
		c.handleOrbGrant(event)
	case cokCompleteAction:
		event.Handled = true
		event.End = true
		if c.quest.GetStage(event.Player) >= cokStageOrbUsed && !c.quest.IsComplete(event.Player) {
			c.quest.Complete(event.Player, CompleteOptions{})
		}
	}
}

// ---- journal / reward / login ----

func (c *clientOfKourend) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= cokStageComplete {
		return []string{
			"<str>I helped Veos' client gather information on the five cities</str>",
			"<str>of Great Kourend, then activated a mysterious orb at the</str>",
			"<str>Dark Altar for them.</str>",
			"",
			"<str>Veos' client gave me Kharedst's memoirs and two antique lamps.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Veos</col>",
			"at the <col=800000>Port Sarim</col> docks, then sailing to",
			"<col=800000>Great Kourend</col>.",
			"",
			"I must have completed <col=800000>X Marks the Spot</col>.",
		}
	}
	lines := []string{
		"<str>I agreed to help Veos' client learn about the cities of</str>",
		"<str>Great Kourend.</str>",
		"",
		"I should use a <col=800000>feather</col> on the",
		"<col=800000>enchanted scroll</col> to create an <col=800000>enchanted quill</col>.",
		"",
	}
	for i := range cokHouses {
		if c.hasHouse(p, &cokHouses[i]) {
			lines = append(lines, "<str>I have gathered information on "+cokHouses[i].label+".</str>")
		} else {
			lines = append(lines, "I need to gather information on <col=800000>"+cokHouses[i].label+"</col>.")
		}
	}
	if stage >= cokStageGathered {
		lines = append(lines, "", "I should return to <col=800000>Veos</col> in Port Piscarilius.")
	}
	if stage >= cokStageOrb {
		lines = append(lines, "",
			"I should activate the <col=800000>mysterious orb</col> near the",
			"<col=800000>Dark Altar</col> north of Arceuus.")
	}
	if stage >= cokStageOrbUsed {
		lines = append(lines, "", "I should return to <col=800000>Veos</col>.")
	}
	return lines
}

func (c *clientOfKourend) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	// Two 500-XP antique lamps; the def's reward item adds
	// Kharedst's memoirs. forceAdd so a full backpack drops
	// them instead of losing them.
	giveReward(p, cokAntiqueLampID, 2)
}

func cokInKourend(loc game.Location) bool {
	return loc.X >= 1024 && loc.X < 2048 && loc.Y >= 3200 && loc.Y < 4096
}

func (c *clientOfKourend) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	// Saves from before the visit was kept: starting the
	// quest or logging in on Kourend counts as the trip.
	if attrInt(player.GetAttribute(cokZeahVisitedAttr)) != 1 &&
		(c.quest.GetStage(player) > 0 || cokInKourend(player.Location())) {
		player.SetAttribute(cokZeahVisitedAttr, 1)
	}
	if attrInt(player.GetAttribute(cokZeahVisitedAttr)) == 1 {
		if sender := questSenderOf(player); sender != nil {
			sender.SendVarbit(cokZeahVisitedBit, 1)
		}
	}
	c.syncHouseVarbits(player)
	c.rt.refreshQuestList(player, false)
}

func (c *clientOfKourend) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	delete(c.travelPending, event.Player)
	delete(c.lampPending, event.Player)
	delete(c.memoirsPending, event.Player)
}

func registerClientOfKourend(rt *runtime, api *plugins.Api) *clientOfKourend {
	c := &clientOfKourend{
		rt: rt, api: api,
		lampPending:    make(map[*game.Player]*cokLampRequest),
		travelPending:  make(map[*game.Player]cokTravelChoice),
		memoirsPending: make(map[*game.Player]bool),
	}
	api.PersistAttribute(cokHousesAttr)
	api.PersistAttribute(cokZeahVisitedAttr, 0)
	c.quest = rt.registerQuest(api, QuestDef{
		Key:             "client_of_kourend",
		Name:            cokPage,
		VarpID:          cokVarpID,
		HasVarp:         true,
		VarbitID:        cokProgressVarbit,
		HasVarbit:       true,
		VarpValue:       c.wireValue,
		StartedValue:    intPtr(cokStageStarted),
		CompletionValue: intPtr(cokStageComplete),
		QuestPoints:     1,
		RewardItemID:    intPtr(cokMemoirsID),
		RewardItemLabel: "Kharedst's memoirs and two antique lamps",
		OtherRewards:    []string{"Ability to use the Kourend Castle Teleport spell"},
		BuildJournal:    c.journal,
		OnReward:        c.onReward,
	})
	api.OnNpcDialogueVariant(c.selectVariant)
	api.OnNpcDialogueCondition(c.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", c.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", c.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", c.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:choice", c.rememberSailChoice)
	api.OnCustomEvent("npc-dialogue:line", c.finishSailLine)
	api.OnCustomEvent("npc-dialogue:line", c.handleMemoirsLine)
	api.OnItemOnItem(c.handleItemOnItem, nil)
	api.OnItemActionNamed("Mysterious orb", map[string]plugins.ItemActionHandler{
		"Activate": c.activateOrb,
	}, nil)
	api.OnItemActionNamed("Antique lamp", map[string]plugins.ItemActionHandler{
		"Rub": c.rubLamp,
	}, nil)
	api.OnPlayerLogin(c.handleLogin)
	api.OnCustomEvent("ferries:arrived", c.shipArrived)
	api.OnPlayerLogout(c.handleLogout)
	return c
}
