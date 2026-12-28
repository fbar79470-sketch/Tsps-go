package quests

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// X Marks the Spot (XMarksTheSpot.Quest.js, 630 lines).
// Words come from npc-dialogues.json; this file supplies
// the Veos variant selector and condition answers, the
// transcript blank filling ([player name] / [scroll/orb]
// and the accepted / take-this-scroll line hooks), the
// scroll hand-out and lost-item actions, the four dig
// spots on the spade's Dig gate, the clue text / map
// interfaces, the mysterious orb's hot-and-cold read,
// the casket hand-in and completion, Veos's visibility
// varbits, and the reward state: 200 coins, the quest's
// own antique lamp (300 XP through xpreward:open, used
// flag persisted) and the beginner clue scroll box
// (granted once, or pending until Veos is spoken to
// again at Port Sarim; a completed save with no state
// predates the state and reads claimed).

const (
	xMarksVarpID        = 2111 // cluequest_main
	xMarksVarbitID      = 8063 // cluequest, bits 0-5
	xMarksStageFirst    = 1
	xMarksStageSecond   = 2
	xMarksStageThird    = 3
	xMarksStageFourth   = 4
	xMarksStageCasket   = 5
	xMarksStageComplete = 6

	veosNPCID          = 8484  // veos_visible
	veosPostQuestNPCID = 10723 // veos_visible_amulet

	xMarksLumbridgeVisibility = 12151
	xMarksSarimVisibility     = 12148
	xMarksPrevDistanceVarbit  = 8064
	xMarksPrevCoordVarp       = 3697
	xMarksClueTextInterface   = 203
	xMarksMapInterface        = 267
	xMarksHotColdScript       = 6473
	xMarksCoinRewardVarbit    = 8065
	xMarksLampRewardVarbit    = 8066
	xMarksClueRewardVarbit    = 8258
	xMarksZeahVisitedVarbit   = 4897 // zeah_playerhasvisited

	// Cabin Boy Herbert shows at Port Sarim from A Kingdom
	// Divided stage 12 and Veos leaves there.
	xMarksAKDKey         = "a_kingdom_divided"
	xMarksAKDHerbertStep = 12

	treasureScroll1ID   = 23067
	treasureScroll2ID   = 23068
	mysteriousOrbID     = 23069
	treasureScroll3ID   = 23070
	ancientCasketID     = 23071
	xMarksLampID        = 23072
	beginnerScrollBoxID = 24361
	spadeItemID         = 952

	xMarksLampXP        = 300
	xMarksDigAnimation  = 830
	xMarksJingle        = 154
	xMarksCoinReward    = 200
	xMarksPage          = "X Marks the Spot"
	xMarksFirstClueText = "Within the town of Lumbridge lives a man named Bob. He walks out of his door and takes 1 step east, 7 steps north, 5 steps west and 1 step south. Once he arrives, he digs a hole and buries his treasure."
	xMarksCipherText    = "ESBZOPS QJH QFO"

	xMarksVariantNotVisited  = "starting-off-if-the-player-has-not-visited-great-kourend-before"
	xMarksVariantVisited     = "starting-off-if-the-player-has-visited-great-kourend-before"
	xMarksVariantRetake      = "starting-off-talking-to-veos-again-if-the-player-previously-did-not-have-inventory-space-for-the-treasure-scroll"
	xMarksVariantLostItem    = "talking-to-veos-after-losing-an-item"
	xMarksVariantFinishing   = "finishing-up"
	xMarksVariantPostQuest   = "standard-dialogue-at-port-sarim-subsequent-dialogue"
	xMarksVariantCasketRefus = "attempting-to-open-the-ancient-casket"
	xMarksVariantLastDig     = "digging-the-last-clue"

	// Action/message step ids on the quest page.
	xMarksReceiveScrollActionID  = "vNA0zu"
	xMarksReceiveScrollMessageID = "6c4VUj"
	xMarksLostItemMessageID      = "dwNSh0"
	xMarksHandInCasketMessageID  = "HSuTNF"
	xMarksCasketBoxStepID        = "TS1Ekm"
	xMarksCompleteActionID       = "03vD77"

	xMarksAwaitingScrollAttr = "x-marks-the-spot:awaiting-scroll"
	xMarksAcceptedAttr       = "x-marks-the-spot:accepted"
	xMarksHandedCasketAttr   = "x-marks-the-spot:handed-casket"
	xMarksPrevDistanceAttr   = "x-marks-the-spot:previous-distance"
	xMarksPrevCoordAttr      = "x-marks-the-spot:previous-coord"
	xMarksLampUsedAttr       = "x-marks-the-spot:lamp-used"
	xMarksClueBoxStateAttr   = "x-marks-the-spot:clue-box-state"

	xMarksClueBoxPending = 1
	xMarksClueBoxClaimed = 2
)

// xMarksNoSpaceConditionIDs are the condition steps that
// turn a full-pack start away.
var xMarksNoSpaceConditionIDs = map[string]bool{
	"eWfCON": true, "mr8wL6": true, "72KzXR": true,
}

// xMarksClueVariantByStage is Veos's mid-quest talk by
// stage.
var xMarksClueVariantByStage = map[int]string{
	xMarksStageFirst:  "talking-to-veos-after-receiving-the-first-clue",
	xMarksStageSecond: "talking-to-veos-after-receiving-the-second-clue",
	xMarksStageThird:  "talking-to-veos-after-receiving-the-third-clue",
	xMarksStageFourth: "talking-to-veos-after-receiving-the-fourth-clue",
}

// xMarksClueItemByStage is the clue item held per stage.
var xMarksClueItemByStage = map[int]int{
	xMarksStageFirst:  treasureScroll1ID,
	xMarksStageSecond: treasureScroll2ID,
	xMarksStageThird:  mysteriousOrbID,
	xMarksStageFourth: treasureScroll3ID,
}

// xMarksDigSpots are the wiki Map:X Marks the Spot pins.
var xMarksDigSpots = map[int]game.Location{
	xMarksStageFirst:  {X: 3230, Y: 3210},
	xMarksStageSecond: {X: 3203, Y: 3212},
	xMarksStageThird:  {X: 3108, Y: 3264},
	xMarksStageFourth: {X: 3077, Y: 3260},
}

var xMarksCasketDigSpot = game.Location{X: 3077, Y: 3260}

var xMarksDigOption = regexp.MustCompile(`(?i)dig`)

// xMarks is the X Marks the Spot content state.
type xMarks struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// lampPending is the pending lamp rub per player
	// (the TS lampPending WeakMap: the exact item and
	// slot rubbed).
	lampPending map[*game.Player]*xMarksLampRequest
	// endings marks a completion whose scroll close
	// plays the finishing tail (the TS endings WeakSet).
	endings map[*game.Player]bool
}

type xMarksLampRequest struct {
	item game.Item
	slot int
}

// xMarksSender is the session surface the quest sends
// through beyond questSender (the hot/cold script).
type xMarksSender interface {
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

func xMarksHeld(p *game.Player, itemID int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0
}

func xMarksBanked(p *game.Player, itemID int) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

func xMarksOwns(p *game.Player, itemID int) bool {
	return xMarksHeld(p, itemID) || xMarksBanked(p, itemID)
}

func (x *xMarks) clueBoxState(p *game.Player) int {
	return attrInt(p.GetAttribute(xMarksClueBoxStateAttr))
}

func xMarksAtPortSarim(loc game.Location) bool {
	return loc.Z == 0 && loc.X >= 2950 && loc.X <= 3120 && loc.Y >= 3150 && loc.Y <= 3350
}

func (x *xMarks) setClueBoxState(p *game.Player, state int) {
	p.SetAttribute(xMarksClueBoxStateAttr, state)
	if sender := questSenderOf(p); sender != nil {
		value := 0
		if state == xMarksClueBoxClaimed {
			value = 1
		}
		sender.SendVarbit(xMarksClueRewardVarbit, value)
	}
}

// grantClueBox gives the beginner box only when the
// player does not already own one.
func (x *xMarks) grantClueBox(p *game.Player) bool {
	inv := p.Inventory()
	before := inv.GetAmount(beginnerScrollBoxID)
	if before > 0 || xMarksBanked(p, beginnerScrollBoxID) || inv.GetFreeSlots() < 1 {
		return false
	}
	inv.Adds(beginnerScrollBoxID, 1)
	return inv.GetAmount(beginnerScrollBoxID) > before
}

// settleClueBox grants once, or defers until Veos is
// spoken to again. Claimed is set only on a real grant.
func (x *xMarks) settleClueBox(p *game.Player) bool {
	if x.clueBoxState(p) == xMarksClueBoxClaimed {
		return false
	}
	if x.grantClueBox(p) {
		x.setClueBoxState(p, xMarksClueBoxClaimed)
		return true
	}
	if x.clueBoxState(p) != xMarksClueBoxPending {
		x.setClueBoxState(p, xMarksClueBoxPending)
	}
	return false
}

// mirrorLampState sends the lamp-used mirror; the
// persisted attribute is authoritative, 8066 only a
// mirror.
func (x *xMarks) mirrorLampState(p *game.Player) bool {
	used := attrInt(p.GetAttribute(xMarksLampUsedAttr)) == 1
	if sender := questSenderOf(p); sender != nil {
		value := 0
		if used {
			value = 1
		}
		sender.SendVarbit(xMarksLampRewardVarbit, value)
	}
	return used
}

// syncClueBoxState resolves a stateless completed save:
// it predates this state and was always marked claimed.
func (x *xMarks) syncClueBoxState(p *game.Player) int {
	state := x.clueBoxState(p)
	if state == 0 {
		state = xMarksClueBoxClaimed
		p.SetAttribute(xMarksClueBoxStateAttr, state)
	}
	if sender := questSenderOf(p); sender != nil {
		value := 0
		if state == xMarksClueBoxClaimed {
			value = 1
		}
		sender.SendVarbit(xMarksClueRewardVarbit, value)
	}
	return state
}

// recoverVeosRewards is the Port Sarim Veos Talk-to after
// completion: reclaim an unused lamp and settle a
// pending box.
func (x *xMarks) recoverVeosRewards(p *game.Player) {
	used := x.mirrorLampState(p)
	inv := p.Inventory()
	// No lamp to reclaim after a completion without
	// experience (a league quest pack).
	if !used && !x.quest.ExperienceWithheld(p) && !xMarksOwns(p, xMarksLampID) && inv.GetFreeSlots() >= 1 {
		before := inv.GetAmount(xMarksLampID)
		inv.Adds(xMarksLampID, 1)
		if inv.GetAmount(xMarksLampID) <= before {
			return
		}
	}
	if x.syncClueBoxState(p) == xMarksClueBoxPending {
		x.settleClueBox(p)
	}
}

func xMarksOnTile(p *game.Player, tile game.Location) bool {
	loc := p.Location()
	return absInt(loc.X-tile.X) <= 1 && absInt(loc.Y-tile.Y) <= 1 && loc.Z == 0
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (x *xMarks) awaitingScroll(p *game.Player) bool {
	return attrInt(p.GetAttribute(xMarksAwaitingScrollAttr)) == 1
}

func (x *xMarks) hasVisitedKourend(p *game.Player) bool {
	sender := questSenderOf(p)
	return sender != nil && sender.GetVarbit(xMarksZeahVisitedVarbit) > 0
}

// isLumbridgeNpc reads which Veos spoke: nil (unknown)
// when the NPC is missing, as upstream's null.
func xMarksIsLumbridgeNpc(npc *game.NPC) *bool {
	if npc == nil {
		return nil
	}
	lumbridge := npc.Location().X >= 3150
	return &lumbridge
}

// wireStage maps a saved stage to the varbit value
// (wireStage): accepted-but-no-scroll reads 1, the
// casket stage 6 (7 once handed in), complete 8.
func (x *xMarks) wireStage(stage int, p *game.Player) int {
	if stage >= xMarksStageComplete {
		return 8
	}
	if stage == xMarksStageCasket {
		if p != nil && attrInt(p.GetAttribute(xMarksHandedCasketAttr)) != 0 {
			return 7
		}
		return 6
	}
	if stage > 0 {
		return stage + 1
	}
	if p != nil && attrInt(p.GetAttribute(xMarksAcceptedAttr)) != 0 {
		return 1
	}
	return 0
}

func (x *xMarks) herbertTookOver(p *game.Player) bool {
	akd := x.rt.questByKey(xMarksAKDKey)
	return akd != nil && akd.GetStage(p) >= xMarksAKDHerbertStep
}

// ensureVeos sends Veos's two visibility varbits.
func (x *xMarks) ensureVeos(p *game.Player) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	stage := x.quest.GetStage(p)
	lumbridge := 0
	if stage < xMarksStageCasket {
		lumbridge = 2
	}
	sender.SendVarbit(xMarksLumbridgeVisibility, lumbridge)
	sarim := 3
	if x.herbertTookOver(p) {
		sarim = 0
	} else if stage >= xMarksStageComplete {
		sarim = 1
	}
	sender.SendVarbit(xMarksSarimVisibility, sarim)
}

// ---- stage / item flow ----

func (x *xMarks) giveStartScroll(p *game.Player) {
	if x.quest.GetStage(p) > 0 {
		return
	}
	if p.Inventory().GetFreeSlots() < 1 {
		return
	}
	p.Inventory().Adds(treasureScroll1ID, 1)
	p.SetAttribute(xMarksAwaitingScrollAttr, 0)
	x.quest.SetStage(p, xMarksStageFirst)
	x.ensureVeos(p)
}

// lostItemID is the scroll/orb Veos hands back for the
// stage the player is on.
func (x *xMarks) lostItemID(p *game.Player) int {
	stage := x.quest.GetStage(p)
	if stage >= xMarksStageCasket {
		return treasureScroll3ID
	}
	if id, ok := xMarksClueItemByStage[stage]; ok {
		return id
	}
	return treasureScroll1ID
}

func xMarksIsVeos(npcID int) bool {
	return npcID == veosNPCID || npcID == veosPostQuestNPCID
}

// handleAction runs the scroll / lost-item / casket /
// completion dialogue actions (handleAction).
func (x *xMarks) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !xMarksIsVeos(event.NPCID) {
		return
	}
	player := event.Player
	switch event.StepID {
	case xMarksReceiveScrollActionID:
		x.giveStartScroll(player)
		event.Text = "Veos has given you a scroll."
		event.Box = &game.NpcDialogueBox{Items: []int{treasureScroll1ID}}
	case xMarksReceiveScrollMessageID:
		x.giveStartScroll(player)
		event.Box = &game.NpcDialogueBox{Items: []int{treasureScroll1ID}}
	case xMarksLostItemMessageID:
		itemID := x.lostItemID(player)
		name := "a treasure scroll"
		if itemID == mysteriousOrbID {
			name = "a mysterious orb"
		}
		if !xMarksHeld(player, itemID) && player.Inventory().GetFreeSlots() >= 1 {
			player.Inventory().Adds(itemID, 1)
		}
		event.Text = "Veos has given you " + name + "."
		event.Box = &game.NpcDialogueBox{Items: []int{itemID}}
	case xMarksHandInCasketMessageID:
		if !xMarksHeld(player, ancientCasketID) {
			event.Handled = true
			if attrInt(player.GetAttribute(xMarksHandedCasketAttr)) == 0 {
				event.End = true
			}
			return
		}
		player.Inventory().DeleteNumber(ancientCasketID, 1)
		player.SetAttribute(xMarksHandedCasketAttr, 1)
		x.quest.SetStage(player, xMarksStageCasket)
		event.Box = &game.NpcDialogueBox{Items: []int{ancientCasketID}}
	case xMarksCasketBoxStepID:
		event.Box = &game.NpcDialogueBox{Items: []int{ancientCasketID}}
	case xMarksCompleteActionID:
		event.Handled = true
		if x.quest.GetStage(player) == xMarksStageCasket &&
			attrInt(player.GetAttribute(xMarksHandedCasketAttr)) != 0 {
			x.endings[player] = true
			x.quest.Complete(player, CompleteOptions{})
			x.ensureVeos(player)
			event.End = true
		}
	}
}

// handleCondition remembers a turned-away start so Veos
// offers the scroll again next time (handleCondition).
func (x *xMarks) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || !xMarksIsVeos(event.NPCID) {
		return
	}
	if xMarksNoSpaceConditionIDs[event.StepID] {
		event.Player.SetAttribute(xMarksAwaitingScrollAttr, 1)
	}
}

// ---- dialogue ----

// selectVariant picks Veos's conversation by stage
// (selectVariant). "finishing-up" is also a variant on
// other Veos pages the id index lists first, so it names
// its page.
func (x *xMarks) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || !xMarksIsVeos(ctx.NpcID) {
		return nil
	}
	player := ctx.Player
	stage := x.quest.GetStage(player)
	if stage >= xMarksStageComplete {
		// Both ids answer, so the dock Veos keeps working
		// until the next login swaps him to the amulet id.
		return plugins.DialogueVariant(xMarksVariantPostQuest)
	}
	if stage >= xMarksStageCasket {
		if attrInt(player.GetAttribute(xMarksHandedCasketAttr)) != 0 || xMarksHeld(player, ancientCasketID) {
			return plugins.DialogueVariantOnPage(xMarksPage, xMarksVariantFinishing)
		}
		// A lost casket is re-dug at the fourth clue; Veos
		// only replaces scrolls and orbs.
		return plugins.DialogueVariant(xMarksClueVariantByStage[xMarksStageFourth])
	}
	if stage <= 0 {
		if x.awaitingScroll(player) {
			return plugins.DialogueVariant(xMarksVariantRetake)
		}
		if x.hasVisitedKourend(player) {
			return plugins.DialogueVariant(xMarksVariantVisited)
		}
		return plugins.DialogueVariant(xMarksVariantNotVisited)
	}
	if clueItem, ok := xMarksClueItemByStage[stage]; ok && !xMarksHeld(player, clueItem) {
		return plugins.DialogueVariant(xMarksVariantLostItem)
	}
	if variant, ok := xMarksClueVariantByStage[stage]; ok {
		return plugins.DialogueVariant(variant)
	}
	return nil
}

// answerCondition answers the transcript's prose
// conditions (answerCondition).
func (x *xMarks) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !xMarksIsVeos(event.NpcID) {
		return nil
	}
	value := strings.ToLower(event.Text)
	answer := func(b bool) *bool { return &b }
	switch {
	case strings.Contains(value, "does not have any free inventory space"):
		return answer(event.Player.Inventory().GetFreeSlots() <= 0)
	case strings.Contains(value, "has a free inventory space"):
		return answer(event.Player.Inventory().GetFreeSlots() >= 1)
	case strings.Contains(value, "talks to veos in lumbridge"):
		return xMarksIsLumbridgeNpc(event.NPC)
	case strings.Contains(value, "talks to veos in port sarim"):
		lumbridge := xMarksIsLumbridgeNpc(event.NPC)
		if lumbridge == nil {
			return nil
		}
		return answer(!*lumbridge)
	case strings.Contains(value, "free-to-play world"):
		return answer(!x.rt.membersWorld)
	case strings.Contains(value, "members' world"):
		return answer(x.rt.membersWorld)
	}
	return nil
}

var (
	xMarksPlayerNameBlank = regexp.MustCompile(`(?i)\[player name\]`)
	xMarksScrollOrbBlank  = regexp.MustCompile(`(?i)\[scroll/orb\]`)
)

// handleLine fills the wiki's "[player name]" /
// "[scroll/orb]" placeholders and binds the accepted /
// take-this-scroll line hooks (fillTranscriptBlanks).
func (x *xMarks) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !xMarksIsVeos(event.NPCID) {
		return
	}
	player := event.Player
	if event.Text == "Sounds good, what should I do?" && x.quest.GetStage(player) == 0 {
		event.Before = func() {
			player.SetAttribute(xMarksAcceptedAttr, 1)
			if sender := questSenderOf(player); sender != nil {
				sender.SendVarbit(xMarksVarbitID, 1)
			}
			player.SendMessage("You've started a new quest: <col=081190>X Marks the Spot</col>")
		}
	}
	if strings.HasPrefix(event.Text, "Take this scroll.") && x.quest.GetStage(player) == 0 {
		event.Before = func() { x.giveStartScroll(player) }
	}
	if strings.HasPrefix(event.Text, "You'll probably want a spade") {
		event.Text = "You'll probably want a spade, I find they're pretty much always needed when it comes to hunting treasure. Check the general store if you don't have one."
	}
	text := event.Text
	if strings.Contains(text, "[player name]") {
		text = xMarksPlayerNameBlank.ReplaceAllString(text, player.GetDisplayName())
	}
	if strings.Contains(text, "[scroll/orb]") {
		replacement := "scroll"
		if x.lostItemID(player) == mysteriousOrbID {
			replacement = "orb"
		}
		text = xMarksScrollOrbBlank.ReplaceAllString(text, replacement)
	}
	if text != event.Text {
		event.Text = text
	}
}

// ---- interactions ----

// handleDig is the spade Dig on the four wiki spots
// (handleDig); true claims the click.
func (x *xMarks) handleDig(player *game.Player) bool {
	stage := x.quest.GetStage(player)
	if stage < xMarksStageFirst || x.quest.IsComplete(player) {
		return false
	}
	if spot, ok := xMarksDigSpots[stage]; ok && xMarksOnTile(player, spot) &&
		xMarksHeld(player, xMarksClueItemByStage[stage]) {
		player.PerformAnimation(xMarksDigAnimation, 0)
		player.Inventory().DeleteNumber(xMarksClueItemByStage[stage], 1)
		if stage < xMarksStageFourth {
			next := xMarksClueItemByStage[stage+1]
			player.Inventory().Adds(next, 1)
			x.quest.SetStage(player, stage+1)
			x.ensureVeos(player)
			text := "You dig up a Treasure Scroll."
			if stage == xMarksStageSecond {
				text = "You dig up a Mysterious Orb."
			}
			if manager := player.GetDialogueManager(); manager != nil {
				chain := game.NewDialogueChainBuilder().Add(
					game.NewItemStatementDialogue(0, next, text))
				manager.StartDialogues(chain)
			}
			return true
		}
		player.Inventory().Adds(ancientCasketID, 1)
		x.quest.SetStage(player, xMarksStageCasket)
		x.ensureVeos(player)
		x.rt.startTranscript(player, veosNPCID, xMarksPage, xMarksVariantLastDig, nil)
		return true
	}
	// Lost casket: dig the pig pen again.
	if stage == xMarksStageCasket && xMarksOnTile(player, xMarksCasketDigSpot) &&
		!xMarksHeld(player, ancientCasketID) {
		player.PerformAnimation(xMarksDigAnimation, 0)
		if player.Inventory().IsFull() {
			player.SendMessage("You need more inventory space.")
			return true
		}
		player.Inventory().Adds(ancientCasketID, 1)
		x.rt.startTranscript(player, veosNPCID, xMarksPage, xMarksVariantLastDig, nil)
		return true
	}
	return false
}

// claimDig is the can-use-item gate (claimDig): a
// claimed dig denies the generic use.
func (x *xMarks) claimDig(event *plugins.CanUseItemEvent) {
	if event == nil || event.Player == nil || event.ItemID != spadeItemID {
		return
	}
	if xMarksDigOption.MatchString(event.Option) && x.handleDig(event.Player) {
		allow := false
		event.Allow = &allow
	}
}

// handleReadScroll opens the clue text (scrolls 1/3) or
// the map interface (scroll 2) (handleReadScroll).
func (x *xMarks) handleReadScroll(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ItemID != treasureScroll1ID && event.ItemID != treasureScroll2ID &&
		event.ItemID != treasureScroll3ID {
		return false
	}
	if !xMarksHeld(event.Player, event.ItemID) {
		return false
	}
	sender := questSenderOf(event.Player)
	if sender == nil {
		return true
	}
	if event.ItemID == treasureScroll2ID {
		sender.SendInterface(xMarksMapInterface)
	} else {
		sender.SendInterface(xMarksClueTextInterface)
		text := xMarksFirstClueText
		if event.ItemID == treasureScroll3ID {
			text = "The cipher reveals<br>where to dig next:<br><br>" + xMarksCipherText
		}
		sender.SendString(text, (xMarksClueTextInterface<<16)|2)
	}
	return true
}

func (x *xMarks) closeMap(event *plugins.InterfaceActionClickEvent) bool {
	if event != nil && event.Player != nil {
		if sender := questSenderOf(event.Player); sender != nil {
			sender.SendInterfaceRemoval()
		}
	}
	return true
}

// feelOrb is the orb's hot-and-cold read (feelOrb). The
// category boundaries are upstream's unobserved standard
// orb bands (its own shortcut note).
func (x *xMarks) feelOrb(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != mysteriousOrbID ||
		!xMarksHeld(event.Player, mysteriousOrbID) {
		return false
	}
	player := event.Player
	loc := player.Location()
	target := xMarksDigSpots[xMarksStageThird]
	distance := absInt(loc.X - target.X)
	if dy := absInt(loc.Y - target.Y); dy > distance {
		distance = dy
	}
	previous := attrInt(player.GetAttribute(xMarksPrevDistanceAttr))
	previousCoord := xMarksPrevCoord(player)
	coord := loc.Z<<28 | loc.X<<14 | loc.Y
	temperature := "incredibly cold"
	switch {
	case distance <= 4:
		temperature = "incredibly hot"
	case distance <= 25:
		temperature = "very hot"
	case distance <= 50:
		temperature = "hot"
	case distance <= 90:
		temperature = "warm"
	case distance <= 150:
		temperature = "cold"
	case distance <= 500:
		temperature = "very cold"
	}
	comparison := ""
	if previousCoord != -1 {
		switch {
		case distance < previous:
			comparison = ", and warmer than last time"
		case distance > previous:
			comparison = ", but colder than last time"
		default:
			comparison = ", and the same temperature as last time"
		}
	}
	player.SendMessage("The orb is " + temperature + comparison + ".")
	player.SetAttribute(xMarksPrevDistanceAttr, distance)
	player.SetAttribute(xMarksPrevCoordAttr, coord)
	if sender := questSenderOf(player); sender != nil {
		sender.SendVarbit(xMarksPrevDistanceVarbit, distance)
		sender.SendVarp(xMarksPrevCoordVarp, coord)
	}
	if sender, ok := player.Session.(xMarksSender); ok && sender != nil {
		sender.SendClientScript(xMarksHotColdScript,
			game.ClientScriptInt(coord), game.ClientScriptInt(previousCoord),
			game.ClientScriptInt(distance), game.ClientScriptInt(previous))
	}
	return true
}

// xMarksPrevCoord reads the previous-coord attribute
// with its -1 default (Number(...) || -1 upstream: a
// stored 0 also reads -1).
func xMarksPrevCoord(p *game.Player) int {
	if coord := attrInt(p.GetAttribute(xMarksPrevCoordAttr)); coord != 0 {
		return coord
	}
	return -1
}

// handleVeosTalk is the generic Talk-to claim
// (resumeHandIn + handleVeosTalk, in upstream's
// registration order): a handed-in casket resumes the
// finishing tail instead of restarting it; a completed
// quest's Port Sarim talk recovers rewards without
// claiming the dialogue.
func (x *xMarks) handleVeosTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !xMarksIsVeos(event.NpcID) {
		return false
	}
	player := event.Player
	if event.ClickType == 1 && x.quest.GetStage(player) == xMarksStageCasket &&
		attrInt(player.GetAttribute(xMarksHandedCasketAttr)) != 0 {
		x.rt.startTranscriptSelect(player, event.NpcID, xMarksPage, xMarksVariantFinishing, event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) <= 6 {
					return nil
				}
				return steps[6:]
			})
		return true
	}
	loc := event.Location
	if event.NPC != nil && loc == (game.Location{}) {
		loc = event.NPC.Location()
	}
	if event.ClickType == 1 && xMarksAtPortSarim(loc) &&
		x.quest.GetStage(player) >= xMarksStageComplete {
		x.recoverVeosRewards(player)
	}
	return false
}

// handleOpenCasket refuses the casket open with Veos's
// line (handleOpenCasket).
func (x *xMarks) handleOpenCasket(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != ancientCasketID {
		return false
	}
	if x.quest.GetStage(event.Player) < xMarksStageCasket || x.quest.IsComplete(event.Player) {
		return false
	}
	x.rt.startTranscript(event.Player, veosNPCID, xMarksPage, xMarksVariantCasketRefus, nil)
	return true
}

// handleLampRub opens the quest lamp (23072) through
// the shared xpreward interface (handleLampRub).
func (x *xMarks) handleLampRub(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != xMarksLampID {
		return false
	}
	player := event.Player
	if !xMarksHeld(player, xMarksLampID) ||
		attrInt(player.GetAttribute(xMarksLampUsedAttr)) != 0 {
		return false
	}
	item := player.Inventory().Get(event.Slot)
	request := &xMarksLampRequest{item: item, slot: event.Slot}
	x.lampPending[player] = request
	x.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player: player,
		Title:  "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, statName string) *string {
			return x.confirmLamp(player, request, skill, statName)
		},
	})
	return true
}

// confirmLamp grants the lamp XP (confirmLamp): nil
// keeps the lamp (stale request, slot changed, or XP
// that cannot land).
func (x *xMarks) confirmLamp(player *game.Player, request *xMarksLampRequest, skill int, statName string) *string {
	if x.lampPending[player] != request {
		return nil
	}
	delete(x.lampPending, player)
	inv := player.Inventory()
	if held := inv.Get(request.slot); held.ID() != request.item.ID() ||
		held.Amount() != request.item.Amount() {
		return nil
	}
	skills := player.Skills()
	before := skills.Experience(skill)
	skills.AddExperienceWithMultipliers(skill, xMarksLampXP, true)
	if skills.Experience(skill) == before {
		return nil
	}
	inv.DeleteAtSlot(request.slot, 1, true)
	player.SetAttribute(xMarksLampUsedAttr, 1)
	if sender := questSenderOf(player); sender != nil {
		sender.SendVarbit(xMarksLampRewardVarbit, 1)
	}
	name := statName
	if name == "" {
		name = game.SkillName(skill)
	}
	text := "<col=0000ff>Your wish has been granted!</col> You have been awarded " +
		strconv.Itoa(xMarksLampXP) + " " + name + " experience!"
	return &text
}

// ---- login / logout / journal / rewards ----

func (x *xMarks) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	x.ensureVeos(player)
	if x.quest.GetStage(player) >= xMarksStageComplete {
		// Login bootstrap re-sends the stage as varbit 8063
		// and clobbers the reward bits in the same varp;
		// restore every captured reward flag here.
		if sender := questSenderOf(player); sender != nil {
			sender.SendVarbit(xMarksCoinRewardVarbit, 1)
		}
		x.mirrorLampState(player)
		x.syncClueBoxState(player)
	}
	x.rt.refreshQuestList(player, false)
	if sender := questSenderOf(player); sender != nil {
		sender.SendVarbit(xMarksPrevDistanceVarbit,
			attrInt(player.GetAttribute(xMarksPrevDistanceAttr)))
		sender.SendVarp(xMarksPrevCoordVarp, xMarksPrevCoord(player))
	}
}

func (x *xMarks) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	delete(x.endings, event.Player)
	delete(x.lampPending, event.Player)
}

// completedScrollClosed plays the finishing tail once
// the completion scroll closes (completedScrollClosed).
func (x *xMarks) completedScrollClosed(payload any) {
	event, ok := payload.(*game.InterfaceClosedEvent)
	if !ok || event == nil || event.Player == nil || event.InterfaceID != 153 ||
		!x.endings[event.Player] {
		return
	}
	delete(x.endings, event.Player)
	x.rt.startTranscriptSelect(event.Player, veosPostQuestNPCID, xMarksPage,
		xMarksVariantFinishing, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if len(steps) <= 12 {
				return nil
			}
			end := 15
			if len(steps) < end {
				end = len(steps)
			}
			return steps[12:end]
		})
}

func (x *xMarks) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= xMarksStageComplete {
		return []string{
			"<str>I met Veos in The Sheared Ram and agreed to help him</str>",
			"<str>hunt for treasure.</str>",
			"",
			"<str>I followed the treasure scroll's clues and dug up the</str>",
			"<str>ancient casket, then gave it to Veos at Port Sarim.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= xMarksStageCasket {
		return []string{
			"<str>I met Veos in The Sheared Ram and agreed to help him</str>",
			"<str>hunt for treasure.</str>",
			"",
			"<str>I followed the treasure scroll's clues and dug up the</str>",
			"<str>ancient casket.</str>",
			"",
			"I should take the <col=800000>ancient casket</col> to <col=800000>Veos</col> at",
			"the northernmost pier in <col=800000>Port Sarim</col>.",
		}
	}
	if stage >= xMarksStageFirst {
		lines := []string{
			"<str>I met Veos in The Sheared Ram and agreed to help him</str>",
			"<str>hunt for treasure.</str>",
			"",
		}
		switch stage {
		case xMarksStageFirst:
			lines = append(lines,
				"The first clue says to dig north of the north-westernmost",
				"window of the house attached to <col=800000>Bob's Brilliant Axes</col>.")
		case xMarksStageSecond:
			lines = append(lines,
				"The second clue is a map. I should dig behind",
				"<col=800000>Lumbridge Castle</col>, south-west of the kitchen's",
				"large crate.")
		case xMarksStageThird:
			lines = append(lines,
				"The mysterious orb shows how close the next clue is.",
				"The clue is <col=800000>east of Draynor Village</col>, north-west",
				"of the jail and four steps north of the bush near Leela.")
		default:
			lines = append(lines,
				"The cipher reads <col=800000>ESBZOPS QJH QFO</col>, which means",
				"<col=800000>DRAYNOR PIG PEN</col>. I should dig in the centre of",
				"the pig pen north of Draynor market.")
		}
		return lines
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Veos</col> in",
		"<col=800000>The Sheared Ram</col> in Lumbridge.",
		"",
		"There aren't any requirements for this quest.",
	}
}

// grantReward is the completion hand-out (grantReward):
// coin flag + 200 coins, the lamp unless already owned,
// and the clue box settle.
func (x *xMarks) grantReward(p *game.Player) {
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(xMarksCoinRewardVarbit, 1)
	}
	giveReward(p, coinsItemID, xMarksCoinReward)
	if !xMarksOwns(p, xMarksLampID) {
		giveReward(p, xMarksLampID, 1)
	}
	x.settleClueBox(p)
}

func (x *xMarks) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	x.grantReward(p)
}

// stageChanged re-sends Veos visibility when A Kingdom
// Divided advances (the quest:stage-changed hook).
func (x *xMarks) stageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil || event.Key != xMarksAKDKey {
		return
	}
	x.ensureVeos(event.Player)
}

// registerXMarksTheSpot registers X Marks the Spot and
// its hooks (registerXMarksTheSpotQuest).
func registerXMarksTheSpot(rt *runtime, api *plugins.Api) *xMarks {
	jingle := xMarksJingle
	scrollItem := ancientCasketID
	x := &xMarks{
		rt: rt, api: api,
		lampPending: make(map[*game.Player]*xMarksLampRequest),
		endings:     make(map[*game.Player]bool),
	}
	rt.xMarks = x
	x.quest = rt.registerQuest(api, QuestDef{
		Key:                "x_marks_the_spot",
		Name:               "X Marks the Spot",
		VarpID:             xMarksVarpID,
		HasVarp:            true,
		VarbitID:           xMarksVarbitID,
		HasVarbit:          true,
		VarpValue:          x.wireStage,
		StartedValue:       intPtr(xMarksStageFirst),
		CompletionValue:    intPtr(xMarksStageComplete),
		QuestPoints:        1,
		CompletionJingleID: &jingle,
		ScrollItemID:       &scrollItem,
		OtherRewards: []string{
			"An Antique Lamp", "200 Coins", "Ability to receive Clue Scroll",
			"Boxes", "A Beginner Clue Scroll Box",
		},
		BuildJournal: x.journal,
		OnReward:     x.onReward,
	})
	api.PersistAttribute(xMarksAwaitingScrollAttr, 0)
	api.PersistAttribute(xMarksAcceptedAttr, 0)
	api.PersistAttribute(xMarksHandedCasketAttr, 0)
	api.PersistAttribute(xMarksPrevDistanceAttr, 0)
	api.PersistAttribute(xMarksPrevCoordAttr, -1)
	api.PersistAttribute(xMarksLampUsedAttr, 0)
	api.PersistAttribute(xMarksClueBoxStateAttr, 0)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": x.handleVeosTalk,
	})
	api.OnNpcDialogueVariant(x.selectVariant)
	api.OnNpcDialogueCondition(x.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", x.handleLine)
	api.OnCustomEvent("interface:closed", x.completedScrollClosed)
	api.OnCustomEvent("npc-dialogue:action", x.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", x.handleCondition)
	api.OnCanUseItem(x.claimDig)
	api.OnItemActionNamed("Treasure scroll", map[string]plugins.ItemActionHandler{
		"Read": x.handleReadScroll,
	}, nil)
	api.OnItemActionNamed("Mysterious orb", map[string]plugins.ItemActionHandler{
		"Feel": x.feelOrb,
	}, nil)
	api.OnInterfaceActionButton([]int{(xMarksMapInterface << 16) | 6}, x.closeMap)
	api.OnItemActionNamed("Ancient casket", map[string]plugins.ItemActionHandler{
		"Open": x.handleOpenCasket,
	}, nil)
	api.OnItemActionNamed("Antique lamp", map[string]plugins.ItemActionHandler{
		"Rub": x.handleLampRub,
	}, nil)
	api.OnPlayerLogin(x.handleLogin)
	api.OnPlayerLogout(x.handleLogout)
	api.OnCustomEvent("quest:stage-changed", x.stageChanged)
	return x
}
