package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Queen of Thieves (QueenOfThieves.Quest.js, 718
// lines). Words come from "The Queen of Thieves" transcript
// page; this file supplies the variant selector for Tomas
// Lawry, Robert O'Reilly, Devan Rutter, the Queen of
// Thieves and the poor-looking locals, the prose-condition
// answers, the start hook, the stew hand-in, the sewers
// manhole and Warrens tent doorway, the non-combat murder
// of Conrad King, the Councillor Hughes chest, the letter
// hand-in and the Lady Shauna reward.
//
// Stages (varp 1672 piscquest_main, varbit 6037 piscquest):
// 0 not started, 1 Tomas accepted, 2 locals named Robert,
// 3 Robert asked for stew, 4 stew given, 5 Devan's task,
// 6 Conrad killed, 7 queen impressed, 8 queen revealed,
// 9 letter found, 10 letter handed to Tomas, 11 complete.
// The varbit wire follows Quest Helper's keys: 5->6, 6->7,
// 7->8, 8->10, 9->11, 10->12, 11->13; 0-4 unchanged.
// Varbit 6039 piscquest_favour is deliberately not set
// (Kourend favour removed January 2024).
//
// Requirements: Client of Kourend complete, 20 Thieving
// (not boostable). Rewards: 1 QP, 2,000 Thieving XP, 2,000
// coins, The Fisher's Flute memoir page, Piscarilius
// graceful recolour. The Hughes chest uses an owner-only
// visual over the unchanged map chest; the letter-reading
// interface remains unimplemented (upstream gap). Go-side:
// no region-loaded hook exists, so the chest visual is
// dressed at login only (upstream also on region load).

const (
	qotPage      = "The Queen of Thieves"
	qotStartHook = "quest:the-queen-of-thieves:start"

	qotVarpID            = 1672 // piscquest_main
	qotStageVarbit       = 6037 // piscquest, bits 0-5
	qotRewardVarbit      = 6038 // piscquest_reward
	qotQueenVisibleBit   = 12145
	qotMemoirPageAdded   = 7921 // kourend_diary_pisc_teleport
	qotThievingReq       = 20
	qotThievingXP        = 2000
	qotCoinsReward       = 2000
	qotClientKey         = "client_of_kourend"
	qotKingdomHousesStep = 110

	qotStageStarted       = 1
	qotStageAskedLocals   = 2
	qotStageToldStew      = 3
	qotStageStewGiven     = 4
	qotStageConradTask    = 5
	qotStageConradKilled  = 6
	qotStageQueenVis      = 7
	qotStageQueenRevealed = 8
	qotStageLetterFound   = 9
	qotStageLetterGiven   = 10
	qotStageComplete      = 11

	qotTomasNPCID  = 7904
	qotRobertNPCID = 7905
	qotDevanNPCID  = 7906
	qotConradNPCID = 7907
	qotQueenNPCID  = 7908
	qotShaunaNPCID = 7909

	qotStewItemID    = 2003
	qotStew2ItemID   = 2004
	qotLetterItemID  = 21774
	qotFishersFlute  = 21764
	qotManholeClosed = 31706
	qotManholeOpen   = 31707
	qotManholeLadder = 31708
	qotTentDoorID    = 31709
	qotChestPicklock = 41760
	qotChestSearch   = 41761

	qotChestAttr      = "quest.the_queen_of_thieves.chest"
	qotChestLocked    = 0
	qotChestPicked    = 1
	qotChestSearched  = 2
	qotStewGivenMsg   = "SuV2zA"
	qotLetterTakenMsg = "CI6IE4"
	qotCompleteAction = "4FEXH_"
	qotMemoirLine     = "Looking for your reward, idiot? Take it and get lost."
)

var qotChestTile = game.Location{X: 1681, Y: 3677, Z: 1}
var qotManholeTile = game.Location{X: 1813, Y: 3745, Z: 0}
var qotManholeLanding = game.Location{X: 1813, Y: 3746, Z: 0}

var qotPoorLookingIDs = map[int]bool{
	6982: true, 6983: true, 6984: true, 6985: true, 7923: true,
}

var qotNoRequirementsIDs = map[string]bool{"3yrKMF": true, "vvd2A9": true}
var qotHasRequirementsIDs = map[string]bool{"iIjtNv": true, "uYbU9d": true}
var qotNoStewIDs = map[string]bool{"T-CKQt": true, "16-sWy": true}
var qotHasStewIDs = map[string]bool{"3xoB3Z": true, "QqVuJ4": true}
var qotConradKilledIDs = map[string]bool{"29NrrK": true, "ekB1KV": true}

var (
	qotDevanDirections = regexp.MustCompile(`(?i)find Conrad King south of the Piscarilius Foodhall`)
	qotQueenImpressed  = regexp.MustCompile(`(?i)queen is impressed`)
	qotNowGetLost      = regexp.MustCompile(`(?i)now get lost`)
)

type queenOfThieves struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	chestObjects map[*game.Player]plugins.GameObject
}

func qotWireValue(stage int, p *game.Player) int {
	switch {
	case stage >= qotStageComplete:
		return 13
	case stage == qotStageLetterGiven:
		return 12
	case stage == qotStageLetterFound:
		return 11
	case stage == qotStageQueenRevealed:
		return 10
	case stage == qotStageQueenVis:
		return 8
	case stage == qotStageConradKilled:
		return 7
	case stage == qotStageConradTask:
		return 6
	default:
		return stage
	}
}

func (q *queenOfThieves) hasStew(p *game.Player) bool {
	return k132aHeld(p, qotStewItemID) || k132aHeld(p, qotStew2ItemID)
}

func (q *queenOfThieves) takeStew(p *game.Player) {
	if k132aHeld(p, qotStewItemID) {
		p.Inventory().DeleteNumber(qotStewItemID, 1)
	} else {
		p.Inventory().DeleteNumber(qotStew2ItemID, 1)
	}
}

func (q *queenOfThieves) clientComplete(p *game.Player) bool {
	if quest := q.rt.questByKey(qotClientKey); quest != nil {
		return quest.IsComplete(p)
	}
	// Upstream fallback when the emit goes unanswered.
	return attrInt(p.GetAttribute(stageAttribute(qotClientKey))) >= 2
}

func (q *queenOfThieves) meetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillThieving) >= qotThievingReq &&
		q.clientComplete(p)
}

func (q *queenOfThieves) advance(p *game.Player, stage int) {
	if q.quest.GetStage(p) < stage {
		q.quest.SetStage(p, stage)
	}
}

func (q *queenOfThieves) ownsItem(p *game.Player, itemID int) bool {
	if k132aOwns(p, itemID) {
		return true
	}
	return p.Equipment() != nil && p.Equipment().GetAmount(itemID) > 0
}

func (q *queenOfThieves) pageAdded(p *game.Player) bool {
	sender := questSenderOf(p)
	return sender != nil && sender.GetVarbit(qotMemoirPageAdded) != 0
}

func (q *queenOfThieves) lostMemoirPage(p *game.Player) bool {
	if !q.quest.IsComplete(p) || q.ownsItem(p, qotFishersFlute) || q.pageAdded(p) {
		return false
	}
	if manager := q.api.GetItemOnGroundManager(); manager != nil {
		for _, item := range manager.Items() {
			if item != nil && !item.PendingRemoval &&
				item.Owner == p.Username && item.ItemID == qotFishersFlute {
				return false
			}
		}
	}
	return true
}

// ---- dialogue ----

func (q *queenOfThieves) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player := ctx.Player
	stage := q.quest.GetStage(player)
	switch ctx.NpcID {
	case qotTomasNPCID:
		switch {
		case q.quest.IsComplete(player) || stage >= qotStageLetterGiven:
			return plugins.DialogueVariant("bringing-down-the-law-ry-returning-to-tomas-talking-to-tomas-again")
		case stage >= qotStageLetterFound && k132aHeld(player, qotLetterItemID):
			return plugins.DialogueVariant("bringing-down-the-law-ry-returning-to-tomas")
		case stage >= qotStageStarted:
			return plugins.DialogueVariant("a-bit-of-tomas-and-lawry-talking-to-tomas-again")
		default:
			return plugins.DialogueVariant("a-bit-of-tomas-and-lawry-talking-to-tomas")
		}
	case qotRobertNPCID:
		switch {
		case q.quest.IsComplete(player):
			return nil // Robert's post-quest page
		case stage >= qotStageStewGiven:
			return plugins.DialogueVariant("i-ll-stew-over-it-talking-to-robert-again-after-giving-him-stew")
		case stage >= qotStageToldStew:
			return plugins.DialogueVariant("i-ll-stew-over-it-talking-to-robert-again-before-giving-him-stew")
		default:
			return plugins.DialogueVariant("i-ll-stew-over-it-talking-to-robert")
		}
	case qotDevanNPCID:
		switch {
		case q.quest.IsComplete(player):
			return nil // Devan's post-quest page
		case stage >= qotStageQueenVis:
			return plugins.DialogueVariant("revelation-of-a-redhead-talking-to-devan-again")
		case stage >= qotStageConradKilled:
			return plugins.DialogueVariant("revelation-of-a-redhead-returning-to-devan")
		case stage >= qotStageConradTask:
			return plugins.DialogueVariant("stewing-in-the-sewers-talking-to-devan-again")
		default:
			return plugins.DialogueVariant("stewing-in-the-sewers-talking-to-devan")
		}
	case qotQueenNPCID, qotShaunaNPCID:
		switch {
		case q.quest.IsComplete(player):
			if q.lostMemoirPage(player) {
				return plugins.DialogueVariantOnPage("Lady Shauna Piscarilius",
					"if-the-player-lost-the-memoir-page-before-using-it-on-the-memoir")
			}
			return nil // Lady Shauna's standard dialogue
		case stage >= qotStageLetterGiven:
			return plugins.DialogueVariant("bringing-down-the-law-ry-returning-to-lady-piscarilius")
		case stage == qotStageQueenVis:
			return plugins.DialogueVariant("revelation-of-a-redhead-talking-to-the-queen-of-thieves")
		default:
			// Revealed-again, and no dedicated pre-task
			// variant in the transcript.
			return plugins.DialogueVariant("revelation-of-a-redhead-talking-to-the-queen-of-thieves-again")
		}
	}
	return nil
}

func (q *queenOfThieves) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	answer := func(b bool) *bool { return &b }
	switch {
	case qotNoRequirementsIDs[event.StepID]:
		return answer(!q.meetsRequirements(event.Player))
	case qotHasRequirementsIDs[event.StepID]:
		return answer(q.meetsRequirements(event.Player))
	case qotNoStewIDs[event.StepID]:
		return answer(!q.hasStew(event.Player))
	case qotHasStewIDs[event.StepID]:
		return answer(q.hasStew(event.Player))
	}
	return nil
}

func (q *queenOfThieves) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != qotStartHook || event.NPCID != qotTomasNPCID {
		return
	}
	if q.quest.GetStage(event.Player) != 0 || !q.meetsRequirements(event.Player) {
		return
	}
	q.quest.SetStage(event.Player, qotStageStarted)
}

// handleConditionStep: Robert's "no stew" branch means he
// has asked for one.
func (q *queenOfThieves) handleConditionStep(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if qotNoStewIDs[event.StepID] {
		q.advance(event.Player, qotStageToldStew)
	}
}

func (q *queenOfThieves) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, text := event.Player, event.Text
	if (event.NPCID == qotQueenNPCID || event.NPCID == qotShaunaNPCID) &&
		text == qotMemoirLine && q.lostMemoirPage(player) {
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			if !q.lostMemoirPage(player) {
				return
			}
			if player.Inventory().GetFreeSlots() < 1 {
				player.SendMessage("You need a free inventory space.")
				return
			}
			player.Inventory().Adds(qotFishersFlute, 1)
		}
	}
	if event.NPCID == qotDevanNPCID {
		if qotDevanDirections.MatchString(text) {
			q.advance(player, qotStageConradTask)
			return
		}
		if qotQueenImpressed.MatchString(text) &&
			q.quest.GetStage(player) == qotStageConradKilled {
			q.quest.SetStage(player, qotStageQueenVis)
		}
		return
	}
	if (event.NPCID == qotQueenNPCID || event.NPCID == qotShaunaNPCID) &&
		qotNowGetLost.MatchString(text) &&
		q.quest.GetStage(player) == qotStageQueenVis {
		q.quest.SetStage(player, qotStageQueenRevealed)
	}
}

func (q *queenOfThieves) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch {
	case event.StepID == qotStewGivenMsg:
		if !q.hasStew(player) {
			return
		}
		q.takeStew(player)
		q.advance(player, qotStageStewGiven)
	case qotConradKilledIDs[event.StepID]:
		q.advance(player, qotStageConradKilled)
	case event.StepID == qotLetterTakenMsg:
		if !k132aHeld(player, qotLetterItemID) {
			return
		}
		player.Inventory().DeleteNumber(qotLetterItemID, 1)
		q.advance(player, qotStageLetterGiven)
	case event.StepID == qotCompleteAction:
		event.Handled = true
		if q.quest.GetStage(player) >= qotStageLetterGiven {
			q.quest.Complete(player, CompleteOptions{})
		}
	}
}

// ---- NPC interactions ----

// talkPoorLooking claims Talk-to: the locals are
// unindexed for the quest page.
func (q *queenOfThieves) talkPoorLooking(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !qotPoorLookingIDs[event.NpcID] {
		return false
	}
	player := event.Player
	if q.quest.IsComplete(player) || q.quest.GetStage(player) < qotStageStarted {
		return false
	}
	if q.quest.GetStage(player) >= qotStageAskedLocals {
		q.rt.startTranscript(player, event.NpcID, qotPage,
			"questioning-the-locals-talking-to-the-poor-looking-man-woman-again", event.NPC)
		return true
	}
	q.quest.SetStage(player, qotStageAskedLocals)
	q.rt.startTranscript(player, event.NpcID, qotPage,
		"questioning-the-locals-talking-to-the-poor-looking-man-woman", event.NPC)
	return true
}

// murderConrad: Conrad dies through his non-combat
// "Murder" option, not a fight.
func (q *queenOfThieves) murderConrad(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if q.quest.GetStage(player) != qotStageConradTask {
		if q.quest.GetStage(player) > qotStageConradTask {
			player.SendMessage("You have already dealt with Conrad King.")
		} else {
			player.SendMessage("You have no reason to kill this man.")
		}
		return true
	}
	q.rt.startTranscript(player, qotConradNPCID, qotPage,
		"revelation-of-a-redhead-killing-conrad-king", event.NPC)
	return true
}

// ---- objects ----

func (q *queenOfThieves) replaceObject(object plugins.GameObject, newID int) {
	if object == nil || q.api == nil {
		return
	}
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	manager.Deregister(object, true)
	manager.Register(game.NewGameObject(newID, object.Location(),
		object.Type(), object.Face(), nil), true)
}

func (q *queenOfThieves) chestState(p *game.Player) int {
	return attrInt(p.GetAttribute(qotChestAttr))
}

func (q *queenOfThieves) setChestState(p *game.Player, state int) {
	if q.chestState(p) < state {
		p.SetAttribute(qotChestAttr, state)
	}
}

// dressChest keeps the map chest and its clipping intact;
// only this player's menu changes (owner visual, shape 10
// rotation 0 as placed).
func (q *queenOfThieves) dressChest(p *game.Player) {
	if q.api == nil {
		return
	}
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	objectID := qotChestPicklock
	if q.chestState(p) >= qotChestPicked {
		objectID = qotChestSearch
	}
	if previous := q.chestObjects[p]; previous != nil {
		if previous.ID() == objectID {
			return
		}
		manager.Deregister(previous, true)
	}
	object := game.NewGameObject(objectID, qotChestTile, 10, 0, nil).SetOwner(p)
	manager.Register(object, true)
	q.chestObjects[p] = object
}

func (q *queenOfThieves) clearChest(p *game.Player) {
	if object := q.chestObjects[p]; object != nil && q.api != nil {
		if manager := q.api.GetObjectManager(); manager != nil {
			manager.Deregister(object, true)
		}
	}
	delete(q.chestObjects, p)
}

func (q *queenOfThieves) picklockChest(p *game.Player) {
	if q.quest.GetStage(p) < qotStageQueenRevealed {
		p.SendMessage("You have no reason to pick the lock on this chest.")
		return
	}
	if q.chestState(p) >= qotChestPicked {
		q.dressChest(p)
		return
	}
	q.setChestState(p, qotChestPicked)
	q.dressChest(p)
	p.SendMessage("You pick the lock on the chest.")
}

func (q *queenOfThieves) searchChest(p *game.Player) {
	stage := q.quest.GetStage(p)
	if stage < qotStageQueenRevealed {
		p.SendMessage("You have no reason to search through this chest.")
		return
	}
	if q.chestState(p) < qotChestPicked {
		p.SendMessage("The chest is locked.")
		return
	}
	if stage >= qotStageLetterGiven || k132aHeld(p, qotLetterItemID) {
		p.SendMessage("The chest is empty.")
		return
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory space.")
		return
	}
	p.Inventory().Adds(qotLetterItemID, 1)
	q.setChestState(p, qotChestSearched)
	q.dressChest(p)
	p.SendMessage("You search the chest and find a letter.")
	q.advance(p, qotStageLetterFound)
}

func (q *queenOfThieves) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch event.ObjectID {
	case qotManholeClosed:
		event.Handled = true
		q.replaceObject(event.Object, qotManholeOpen)
	case qotManholeOpen:
		// Climb-down is the Ladders plugin's; only Close
		// is ours.
		option := strings.ToLower(event.Option)
		if option == "" && event.Definition != nil &&
			event.ClickType >= 1 && event.ClickType <= len(event.Definition.Interactions()) {
			option = strings.ToLower(event.Definition.Interactions()[event.ClickType-1])
		}
		if option == "close" {
			event.Handled = true
			q.replaceObject(event.Object, qotManholeClosed)
		}
	case qotManholeLadder:
		event.Handled = true
		if q.api != nil {
			if manager := q.api.GetObjectManager(); manager != nil {
				if surface := manager.Get(qotManholeClosed, qotManholeTile); surface != nil {
					q.replaceObject(surface, qotManholeOpen)
				}
			}
			destination := qotManholeLanding
			q.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
				Player: player, Object: event.Object, ObjectID: event.ObjectID,
				Location: event.Location, Destination: &destination,
			})
		}
	case qotTentDoorID:
		event.Handled = true
		from := player.Location()
		destinationY := event.Location.Y - 1
		if from.Y <= event.Location.Y {
			destinationY = event.Location.Y + 2
		}
		k132aMove(player, game.Location{X: event.Location.X, Y: destinationY, Z: from.Z})
	case qotChestPicklock:
		event.Handled = true
		q.picklockChest(player)
	case qotChestSearch:
		event.Handled = true
		q.searchChest(player)
	}
}

// ---- appearance / reward / login ----

func (q *queenOfThieves) syncAppearance(p *game.Player) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	kingdomStage := k132aQuestStage(q.rt, p, "a_kingdom_divided")
	if (q.quest.GetStage(p) >= qotStageQueenRevealed || kingdomStage >= qotKingdomHousesStep) &&
		sender.GetVarbit(qotQueenVisibleBit) == 0 {
		sender.SendVarbit(qotQueenVisibleBit, 1)
	}
}

func (q *queenOfThieves) syncRewardFlag(p *game.Player) {
	sender := questSenderOf(p)
	if sender != nil && q.quest.IsComplete(p) && sender.GetVarbit(qotRewardVarbit) != 1 {
		sender.SendVarbit(qotRewardVarbit, 1)
	}
}

func (q *queenOfThieves) stageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Key == "the_queen_of_thieves" || event.Key == "a_kingdom_divided" {
		q.syncAppearance(event.Player)
	}
}

func (q *queenOfThieves) bootstrapComplete(payload any) {
	if player := bootstrapPlayer(payload); player != nil {
		q.syncAppearance(player)
		q.syncRewardFlag(player)
	}
}

func (q *queenOfThieves) onReward(p *game.Player, quest *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillThieving, qotThievingXP)
	giveReward(p, coinsItemID, qotCoinsReward)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(qotRewardVarbit, 1)
	}
}

func (q *queenOfThieves) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	q.syncAppearance(event.Player)
	q.syncRewardFlag(event.Player)
	q.rt.refreshQuestList(event.Player, false)
	q.dressChest(event.Player)
}

func (q *queenOfThieves) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		q.clearChest(event.Player)
	}
}

// ---- journal ----

func (q *queenOfThieves) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case quest.IsCompleteStage(stage):
		return []string{
			"<str>I helped Tomas Lawry investigate the Saviours of</str>",
			"<str>Kourend, infiltrating the gang and killing Conrad King.</str>",
			"<str>Their leader, the Queen of Thieves, turned out to be</str>",
			"<str>Lady Shauna Piscarilius, and I gave Tomas proof of</str>",
			"<str>Councillor Hughes' corruption.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= qotStageLetterGiven:
		return []string{
			"<str>I infiltrated the Saviours of Kourend and found out their</str>",
			"<str>leader, the Queen of Thieves, is Lady Shauna Piscarilius.</str>",
			"<str>I found a letter in Councillor Hughes' chest and gave it</str>",
			"<str>to Tomas Lawry.</str>",
			"",
			"I should return to <col=800000>Lady Shauna Piscarilius</col> for my reward.",
		}
	case stage >= qotStageLetterFound:
		return []string{
			"<str>I infiltrated the Saviours of Kourend and found out that</str>",
			"<str>the Queen of Thieves is Lady Shauna Piscarilius.</str>",
			"<str>I found a letter in Councillor Hughes' chest.</str>",
			"",
			"I should take the <col=800000>letter</col> to <col=800000>Tomas Lawry</col>.",
		}
	case stage >= qotStageQueenRevealed:
		return []string{
			"<str>I infiltrated the Saviours of Kourend and the Queen of</str>",
			"<str>Thieves revealed herself to be Lady Shauna Piscarilius.</str>",
			"",
			"I need to search <col=800000>Councillor Hughes' chest</col> for",
			"proof of her corruption, in her house in <col=800000>Kingstown</col>.",
		}
	case stage >= qotStageQueenVis:
		return []string{
			"<str>I proved myself to the Saviours of Kourend by killing</str>",
			"<str>Conrad King.</str>",
			"",
			"Devan Rutter says the <col=800000>queen</col> is impressed and",
			"wants to see me in the <col=800000>tent</col> in the Warrens.",
		}
	case stage >= qotStageConradKilled:
		return []string{
			"<str>Devan Rutter wants me to kill Conrad King to prove</str>",
			"<str>myself. I have killed Conrad King south of the</str>",
			"<str>Piscarilius Foodhall.</str>",
			"",
			"I should return to <col=800000>Devan Rutter</col> in the Warrens.",
		}
	case stage >= qotStageConradTask:
		return []string{
			"<str>I found the Saviours of Kourend in the Warrens</str>",
			"<str>beneath the sewers.</str>",
			"",
			"<col=800000>Devan Rutter</col> wants me to kill <col=800000>Conrad King</col>",
			"to prove my worth. He is south of the",
			"<col=800000>Piscarilius Foodhall</col>.",
		}
	case stage >= qotStageStewGiven:
		return []string{
			"<str>I gave Robert O'Reilly some stew and he told me the</str>",
			"<str>Saviours of Kourend make their home in the Warrens.</str>",
			"",
			"I should climb down the <col=800000>manhole</col> to reach the Warrens.",
		}
	case stage >= qotStageToldStew:
		return []string{
			"<str>The locals say Robert O'Reilly has been working</str>",
			"<str>with the gang.</str>",
			"",
			"I should bring <col=800000>Robert O'Reilly</col> a <col=800000>stew</col>",
			"so he will tell me where the Saviours of Kourend are.",
		}
	case stage >= qotStageAskedLocals:
		return []string{
			"<str>I agreed to help Tomas Lawry find the Queen of Thieves.</str>",
			"",
			"The locals say <col=800000>Robert O'Reilly</col> has been working with",
			"the gang. He lives in the middle of <col=800000>Port Piscarilius</col>.",
		}
	case stage >= qotStageStarted:
		return []string{
			"<str>I agreed to help Tomas Lawry investigate the</str>",
			"<str>Saviours of Kourend.</str>",
			"",
			"He wants me to infiltrate the gang and apprehend the",
			"<col=800000>Queen of Thieves</col>. I should ask around",
			"<col=800000>Port Piscarilius</col> to find their headquarters.",
		}
	default:
		return []string{
			"I can start this quest by talking to <col=800000>Tomas Lawry</col>",
			"outside the <col=800000>Port Piscarilius</col> bank.",
		}
	}
}

func registerQueenOfThieves(rt *runtime, api *plugins.Api) *queenOfThieves {
	q := &queenOfThieves{
		rt: rt, api: api,
		chestObjects: make(map[*game.Player]plugins.GameObject),
	}
	api.PersistAttribute(qotChestAttr)
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "the_queen_of_thieves",
		Name:            qotPage,
		VarpID:          qotVarpID,
		HasVarp:         true,
		VarbitID:        qotStageVarbit,
		HasVarbit:       true,
		VarpValue:       qotWireValue,
		StartedValue:    intPtr(qotStageStarted),
		CompletionValue: intPtr(qotStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: qotThievingXP, Label: "Thieving"},
		},
		RewardItemID:    intPtr(qotFishersFlute),
		RewardItemLabel: "The Fisher's Flute",
		OtherRewards:    []string{"2,000 Coins"},
		BuildJournal:    q.journal,
		OnReward:        q.onReward,
	})
	api.OnCustomEvent("quest:stage-changed", q.stageChanged)
	api.OnCustomEvent("player:bootstrap-complete", q.bootstrapComplete)
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:condition", q.handleConditionStep)
	api.OnCustomEvent("npc-dialogue:line", q.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleDialogueAction)
	api.OnNpcInteraction("Conrad King", map[string]plugins.NpcInteractionHandler{
		"Murder": q.murderConrad,
	})
	api.OnNpcInteraction("Poor looking man", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkPoorLooking,
	})
	api.OnNpcInteraction("Poor looking woman", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkPoorLooking,
	})
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(q.handleLogout)
	return q
}
