package quests

import (
	"strings"

	"osrs-go-server/internal/content/questrewardlamps"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Romeo & Juliet (RomeoAndJuliet.Quest.js, 599 lines).
// Words come from npc-dialogues.json; this file supplies
// the Romeo/Juliet/Lawrence/Apothecary/Phillipa/Draul
// variant selectors and condition answers, the start
// hook and stage lines, the message and potion
// hand-overs (with the saved berries hand-over), the
// Father Lawrence sermon timing, the Apothecary mixing
// and potion-drinking sequences, the potion look-at /
// drink transcripts, and the two hand-rolled romance
// scenes (Juliet's house and the crypt: 4x4-chunk
// templated instances, actors, camera work, frozen
// dialogue and transcript resumes by anchor). Completion
// pays the antique lamp through quest-lamps:give.

const (
	romeoJulietVarp            = 144
	romeoStageSpokenRomeo      = 10
	romeoStageSpokenJuliet     = 20
	romeoStagePassedMessage    = 30
	romeoStageSpokenLawrence   = 40
	romeoStageSpokenApothecary = 50
	romeoStageJulietInCrypt    = 60
	romeoStageComplete         = 100

	romeoNPCID          = 5037
	julietNPCID         = 5035
	julietAltNPCID      = 6268 // alternate cache id, no enum member
	fatherLawrenceNPCID = 5038
	apothecaryNPCID     = 5036
	phillipaNPCID       = 5040
	draulNPCID          = 5039
	congregationNPCID   = 5042 // cache congregation1

	cadavaBerriesItemID = 753
	julietsMessageID    = 755
	cadavaPotionItemID  = 756
	vialItemID          = 229

	julietCryptVarbit = 1838 // romeo_juliet_in_crypt

	romeoJulietPage       = "Romeo & Juliet"
	romeoMessageAttribute = "romeo-and-juliet:message-delivered"
	romeoBerriesAttribute = "romeo-and-juliet:berries-handed-over"
	romeoJingle           = 154

	// Dialogue action step ids.
	julietGivesMessageStepID        = "2xqCe8"
	julietGivesAnotherMessageStepID = "KmL5hw"
	romeoTakesMessageStepID         = "azqQuD"
	apothecaryTakesBerriesStepID    = "3oxHI6"
	apothecaryGivesPotionStepID     = "eeTqTE"
	apothecaryTakesBerriesAgainID   = "Be9l32"
	apothecaryGivesPotionAgainID    = "Cw477j"
	julietTakesPotionStepID         = "9YlDKS"
	romeoQuestCompleteStepID        = "PO2Wli"
	romeoSermonStepID               = "QBkmu3"
	romeoJulietSceneStepID          = "LEub3y"
	romeoCryptSceneStepID           = "UCaOJi"
	romeoDrinkPotionStepID          = "omBZmz"

	romeoPotionVariant      = "delivering-the-potion-talking-to-juliet"
	romeoCryptVariant       = "rescuing-juliet-talking-to-romeo"
	romeoPotionFirstVariant = "making-the-cadava-potion-talking-to-the-apothecary"
	romeoPotionAgainVariant = romeoPotionFirstVariant + "-again"
	romeoLookVariant        = romeoPotionAgainVariant + "-look-at-the-potion"
	romeoDrinkVariant       = romeoPotionAgainVariant + "-drinking-the-potion-at-the-apothecary-s"
	romeoOutsideVariant     = romeoPotionAgainVariant + "-attempting-to-drink-the-potion-elsewhere"
	romeoStartHook          = "quest:romeo-juliet:start"
	romeoMinimapVarbit      = 6719
	romeoCutsceneVarbit     = 12393
	romeoResetAnimation     = -1 // Animation.DEFAULT_RESET_ANIMATION
)

var julietNPCIDs = map[int]bool{julietAltNPCID: true, julietNPCID: true}

func romeoQuestNPC(npcID int) bool {
	return npcID == romeoNPCID || npcID == fatherLawrenceNPCID ||
		npcID == apothecaryNPCID || julietNPCIDs[npcID]
}

// romeoJuliet is the quest content state.
type romeoJuliet struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// scenes is each player's playing romance scene.
	scenes map[*game.Player]*romanceScene
	// timed keys each player's timed sequence tasks.
	timed map[*game.Player]*romeoTimed
	// The TS WeakSets.
	pendingStart  map[*game.Player]bool
	berryHandover map[*game.Player]bool
	mixed         map[*game.Player]bool
}

type romeoTimed struct{}

func romeoHeld(p *game.Player, itemID int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0
}

func (r *romeoJuliet) handedOverBerries(p *game.Player) bool {
	return attrInt(p.GetAttribute(romeoBerriesAttribute)) != 0
}

// hasBerries is carried berries, or berries already
// handed over in a conversation that ended before the
// potion.
func (r *romeoJuliet) hasBerries(p *game.Player) bool {
	return romeoHeld(p, cadavaBerriesItemID) || r.handedOverBerries(p)
}

func rjVariant(variant string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariantOnPage(romeoJulietPage, variant)
}

func (r *romeoJuliet) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	romeoLines := []string{
		"<str>I agreed to find Juliet for Romeo and tell her how</str>",
		"<str>he feels.</str>",
	}
	julietLines := []string{
		"<str>I found Juliet west of Varrock. She gave me a</str>",
		"<str>message to take back to Romeo.</str>",
	}
	fatherLines := []string{
		"<str>Father Lawrence suggested a potion that would make</str>",
		"<str>Juliet appear dead so Romeo could rescue her.</str>",
	}
	join := func(groups ...[]string) []string {
		var lines []string
		for _, group := range groups {
			lines = append(lines, group...)
		}
		return lines
	}
	switch {
	case stage >= romeoStageComplete:
		return join(romeoLines, []string{""}, julietLines, []string{""}, fatherLines,
			[]string{
				"<str>I delivered the Cadava potion and told Romeo the plan.</str>",
				"<str>He did not understand it, but rewarded me anyway.</str>",
				"",
				"<col=ff0000>QUEST COMPLETE!</col>",
			})
	case stage >= romeoStageJulietInCrypt:
		return join(romeoLines, []string{""}, julietLines, []string{""}, fatherLines,
			[]string{
				"<str>I delivered the Cadava potion to Juliet.</str>",
				"I must tell <col=800000>Romeo</col> what has happened.",
			})
	case stage >= romeoStageSpokenApothecary:
		tail := "I need to find some <col=800000>Cadava berries</col>."
		if romeoHeld(p, cadavaPotionItemID) {
			tail = "I should take the <col=800000>Cadava potion</col> to <col=800000>Juliet</col>."
		} else if r.hasBerries(p) {
			tail = "I should take these <col=800000>Cadava berries</col> to the <col=800000>Apothecary</col>."
		}
		return join(romeoLines, []string{""}, julietLines, []string{""}, fatherLines,
			[]string{
				"<str>The Apothecary agreed to make a Cadava potion.</str>",
				tail,
			})
	case stage >= romeoStageSpokenLawrence:
		return join(romeoLines, []string{""}, julietLines, []string{""}, fatherLines,
			[]string{
				"I need to find the <col=800000>Apothecary</col> and ask him",
				"to make a <col=800000>Cadava potion</col>.",
			})
	case stage >= romeoStagePassedMessage:
		return join(romeoLines, []string{""}, julietLines,
			[]string{
				"<str>I delivered Juliet's message to Romeo.</str>",
				"I should find <col=800000>Father Lawrence</col> and ask for help.",
			})
	case stage >= romeoStageSpokenJuliet:
		tail := "I should ask <col=800000>Juliet</col> for another copy of her message."
		if romeoHeld(p, julietsMessageID) {
			tail = "I should take <col=800000>Juliet's message</col> to <col=800000>Romeo</col>."
		}
		return join(romeoLines, []string{""}, julietLines, []string{tail})
	case stage >= romeoStageSpokenRomeo:
		return join(romeoLines, []string{
			"",
			"I should speak to <col=800000>Juliet</col>, west of <col=800000>Varrock</col>.",
		})
	}
	return []string{
		"I can start this quest by talking to",
		"<col=800000>Romeo</col> in <col=800000>Varrock Square</col>.",
		"",
		"There aren't any requirements for this quest.",
	}
}

// ---- variant selectors ----

func (r *romeoJuliet) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player, stage := ctx.Player, r.quest.GetStage(ctx.Player)
	switch {
	case ctx.NpcID == romeoNPCID:
		switch {
		case stage >= romeoStageComplete:
			return plugins.DialogueVariantOnPage("Romeo", "")
		case stage >= romeoStageJulietInCrypt:
			return rjVariant("rescuing-juliet-talking-to-romeo")
		case stage >= romeoStageSpokenApothecary:
			return rjVariant("making-the-cadava-potion-talking-to-romeo")
		case stage >= romeoStageSpokenLawrence:
			return rjVariant("finding-father-lawrence-talking-to-romeo-after-father-lawrence")
		case stage == romeoStageSpokenJuliet:
			return rjVariant("delivering-the-message-talking-to-romeo")
		case stage == romeoStagePassedMessage:
			return rjVariant("delivering-the-message-talking-to-romeo-again")
		case stage >= romeoStageSpokenRomeo:
			return rjVariant("starting-out-talking-to-romeo-again")
		}
		return rjVariant("starting-out-talking-to-romeo")
	case julietNPCIDs[ctx.NpcID]:
		switch {
		case stage >= romeoStageJulietInCrypt:
			return plugins.DialogueVariantOnPage("Juliet", "standard-dialogue-after-romeo-juliet")
		case stage >= romeoStageSpokenApothecary:
			return rjVariant("delivering-the-potion-talking-to-juliet")
		case stage >= romeoStageSpokenLawrence:
			return rjVariant("finding-father-lawrence-talking-to-juliet-after-father-lawrence")
		case stage >= romeoStagePassedMessage:
			return rjVariant("delivering-the-message-talking-to-juliet")
		case stage >= romeoStageSpokenJuliet:
			return rjVariant("finding-juliet-talking-to-juliet-again")
		case stage >= romeoStageSpokenRomeo:
			return rjVariant("finding-juliet-talking-to-juliet")
		}
		return plugins.DialogueVariantOnPage("Juliet", "standard-dialogue-before-romeo-juliet")
	case ctx.NpcID == fatherLawrenceNPCID:
		switch {
		case stage >= romeoStageJulietInCrypt:
			return plugins.DialogueVariantOnPage("Father Lawrence", "standard-dialogue")
		case stage >= romeoStageSpokenApothecary:
			return rjVariant("making-the-cadava-potion-talking-to-father-lawrence")
		case stage >= romeoStageSpokenLawrence:
			return rjVariant("finding-father-lawrence-talking-to-father-lawrence-again")
		case stage >= romeoStageSpokenRomeo:
			return rjVariant("finding-father-lawrence-talking-to-father-lawrence")
		}
		return plugins.DialogueVariantOnPage("Father Lawrence", "standard-dialogue")
	case ctx.NpcID == apothecaryNPCID:
		if stage == romeoStageSpokenLawrence {
			return rjVariant("making-the-cadava-potion-talking-to-the-apothecary")
		}
		if stage == romeoStageSpokenApothecary && !romeoHeld(player, cadavaPotionItemID) {
			return rjVariant("making-the-cadava-potion-talking-to-the-apothecary-again")
		}
	case ctx.NpcID == phillipaNPCID:
		switch {
		case stage >= 60:
			return rjVariant("rescuing-juliet-talking-to-phillipa")
		case stage >= 20:
			return rjVariant("finding-juliet-talking-to-phillipa-after-agreeing-to-deliver-the-message")
		}
		return rjVariant("finding-juliet-talking-to-phillipa")
	case ctx.NpcID == draulNPCID:
		switch {
		case stage >= 60:
			return rjVariant("rescuing-juliet-talking-to-draul-leptoc")
		case stage >= 50:
			return rjVariant("making-the-cadava-potion-talking-to-draul-leptoc")
		case stage >= 30:
			return rjVariant("delivering-the-message-talking-to-draul-leptoc")
		case stage >= 20:
			return rjVariant("finding-juliet-talking-to-draul-leptoc-after-agreeing-to-deliver-the-message")
		}
		return rjVariant("finding-juliet-talking-to-draul-leptoc")
	}
	return nil
}

// answerCondition answers the transcript's prose
// conditions (answerCondition).
func (r *romeoJuliet) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	player := event.Player
	value := strings.ToLower(event.Text)
	stage := r.quest.GetStage(player)
	answer := func(b bool) *bool { return &b }
	contains := func(s string) bool { return strings.Contains(value, s) }
	messageDelivered := attrInt(player.GetAttribute(romeoMessageAttribute)) != 0

	switch {
	case event.NpcID == draulNPCID:
		switch {
		case contains("has the message"):
			return answer(romeoHeld(player, julietsMessageID))
		case contains("currently has the cadava potion"):
			return answer(romeoHeld(player, cadavaPotionItemID))
		}
	case event.NpcID == romeoNPCID:
		switch {
		case contains("nearby romeo"):
			return answer(true)
		case contains("has not started romeo & juliet"):
			return answer(stage < romeoStageSpokenRomeo)
		case contains("has completed romeo & juliet"):
			return answer(stage >= romeoStageComplete)
		case contains("does not have juliet's message"):
			return answer(!romeoHeld(player, julietsMessageID) && !messageDelivered)
		case contains("has juliet's message"):
			return answer(romeoHeld(player, julietsMessageID) || messageDelivered)
		case contains("not carrying a cadava potion"):
			return answer(!romeoHeld(player, cadavaPotionItemID))
		case contains("is carrying a cadava potion"):
			return answer(romeoHeld(player, cadavaPotionItemID))
		}
	case julietNPCIDs[event.NpcID]:
		switch {
		case contains("still has the message"):
			return answer(romeoHeld(player, julietsMessageID) || messageDelivered)
		case contains("lost the message"):
			return answer(!romeoHeld(player, julietsMessageID) && !messageDelivered)
		case contains("doesn't have a cadava potion"):
			return answer(!romeoHeld(player, cadavaPotionItemID))
		case contains("has a cadava potion"):
			return answer(romeoHeld(player, cadavaPotionItemID))
		}
	case event.NpcID == fatherLawrenceNPCID:
		switch {
		case contains("has not made a cadava potion"):
			return answer(!romeoHeld(player, cadavaPotionItemID))
		case contains("not carrying a cadava potion"):
			return answer(!romeoHeld(player, cadavaPotionItemID))
		case contains("is carrying a cadava potion"):
			return answer(romeoHeld(player, cadavaPotionItemID))
		case contains("has not started romeo & juliet"):
			return answer(stage < romeoStageSpokenRomeo)
		case contains("has started romeo & juliet and talked to juliet"):
			// Pre-potion only: once Juliet has the potion
			// the post-quest branch wins.
			return answer(stage >= romeoStageSpokenJuliet && stage < romeoStageJulietInCrypt)
		case contains("has given a cadava potion to juliet"):
			return answer(stage >= romeoStageJulietInCrypt)
		}
	case event.NpcID == apothecaryNPCID:
		switch {
		case contains("has not started romeo & juliet"):
			return answer(stage < romeoStageSpokenRomeo)
		case contains("has completed romeo & juliet"):
			return answer(stage >= romeoStageComplete)
		case contains("does not have cadava berries"):
			return answer(!r.hasBerries(player))
		case contains("has cadava berries"):
			return answer(r.hasBerries(player))
		case contains("without any cadava berries"):
			return answer(!r.hasBerries(player))
		case contains("with some cadava berries"):
			return answer(r.hasBerries(player))
		case contains("with the cadava potion"):
			return answer(romeoHeld(player, cadavaPotionItemID))
		case contains("after giving juliet the cadava potion"):
			return answer(stage >= romeoStageJulietInCrypt)
		case contains("combat path voucher and hasn't received all possible rewards"):
			return answer(false)
		case contains("isn't carrying a combat path voucher"):
			return answer(true)
		}
	}
	return nil
}

func (r *romeoJuliet) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == romeoNPCID && event.Hook == romeoStartHook &&
		r.quest.GetStage(event.Player) == 0 {
		r.pendingStart[event.Player] = true
	}
}

// handleDialogueLine binds the stage lines and the
// scene choreography (handleDialogueLine).
func (r *romeoJuliet) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, npcID, text := event.Player, event.NPCID, event.Text
	if npcID == romeoNPCID &&
		text == "Oh great! And tell her that I want to kiss her a give." &&
		r.pendingStart[player] {
		event.After = func() {
			delete(r.pendingStart, player)
			if !r.quest.IsStarted(player) {
				r.quest.SetStage(player, romeoStageSpokenRomeo)
			}
		}
	}
	if npcID == romeoNPCID && text == "Father Lawrence?" {
		event.Before = func() {
			if r.quest.GetStage(player) == romeoStageSpokenJuliet &&
				attrInt(player.GetAttribute(romeoMessageAttribute)) != 0 {
				r.quest.SetStage(player, romeoStagePassedMessage)
			}
		}
	}
	if npcID == fatherLawrenceNPCID &&
		strings.HasPrefix(text, "Then Romeo can collect her from the crypt!") {
		event.Before = func() {
			if r.quest.GetStage(player) == romeoStagePassedMessage {
				r.quest.SetStage(player, romeoStageSpokenLawrence)
			}
		}
	}
	if npcID == apothecaryNPCID &&
		text == "I have all that, but I need some Cadava berries." {
		event.Before = func() {
			if r.quest.GetStage(player) == romeoStageSpokenLawrence {
				r.quest.SetStage(player, romeoStageSpokenApothecary)
			}
		}
	}
	if npcID == apothecaryNPCID && text == "Phew! Here is what you need." {
		event.Before = func() { r.mixPotion(player, event.NPC) }
	}

	scene := r.scenes[player]
	if scene == nil {
		return
	}
	actorID := romeoNPCID
	switch event.Step.Speaker {
	case "Phillipa":
		actorID = phillipaNPCID
	case "Draul Leptoc":
		actorID = draulNPCID
	case "Juliet":
		actorID = julietNPCID
	}
	event.Before = func() {
		current := scene.actors[actorID]
		if current != nil {
			face := current.Location()
			player.SetPositionToFace(&face)
			playerLoc := player.Location()
			current.SetPositionToFace(&playerLoc)
		}
		if text == "Right...bottoms up!" && current != nil {
			current.PerformAnimation(3284, 0)
		}
		if text == "Urk!" && current != nil {
			current.PerformAnimation(836, 0)
		}
		if text == "What's all that screaming?" {
			r.actor(scene, draulNPCID, 3158, 3427)
			r.camera(player, scene, [3]int{3156, 3421, 425}, [3]int{3157, 3426, 125}, 5)
		}
		// Straight queued steps cross the crypt's walls
		// before reaching these scripted destinations.
		if text == "Hi Romeo...I'm Phillipa!" {
			cousin := r.actor(scene, phillipaNPCID, 2331, 4645)
			to := scene.sourceTile(2325, 4644)
			if cousin != nil {
				r.walkRoute(cousin, to)
			}
		}
	}
	if scene.kind == "crypt" && text == "Oh, be quiet..." {
		event.After = func() {
			r.frozenDialogue(player, "")
			r.later(scene, 3, func() {
				r.camera(player, scene, [3]int{2330, 4641, 400}, [3]int{2342, 4655, 25}, 100)
			})
			r.later(scene, 5, func() { r.resume(player, romeoNPCID, romeoCryptVariant, text, false) })
		}
	}
	if scene.kind == "crypt" && text == "We're here. Look, Juliet is over there!" {
		event.After = func() {
			r.frozenDialogue(player, "")
			r.camera(player, scene, [3]int{2334, 4647, 375}, [3]int{2322, 4639, 250}, 10)
			r.later(scene, 5, func() {
				r.camera(player, scene, [3]int{2330, 4647, 375}, [3]int{2320, 4639, 250}, 5)
			})
			r.later(scene, 8, func() {
				r.camera(player, scene, [3]int{2324, 4644, 250}, [3]int{2320, 4639, 200}, 5)
			})
			r.later(scene, 15, func() {
				r.camera(player, scene, [3]int{2330, 4641, 400}, [3]int{2342, 4655, 25}, 100)
			})
			r.later(scene, 16, func() { r.resume(player, romeoNPCID, romeoCryptVariant, text, false) })
		}
	}
	if scene.kind == "crypt" && text == "Ohhh, ok then..." {
		event.After = func() {
			r.frozenDialogue(player, "")
			if romeo := scene.actors[romeoNPCID]; romeo != nil {
				r.walkRoute(romeo, scene.sourceTile(2323, 4643))
			}
			r.later(scene, 1, func() {
				r.camera(player, scene, [3]int{2322, 4639, 300}, [3]int{2328, 4654, 25}, 100)
			})
			r.later(scene, 14, func() { r.resume(player, romeoNPCID, romeoCryptVariant, text, false) })
		}
	}
	if text == "Poor Juliet...make preparations for her body to be placed in the Crypt..." {
		event.After = func() {
			if r.quest.GetStage(player) == romeoStageSpokenApothecary &&
				romeoHeld(player, cadavaPotionItemID) {
				player.Inventory().DeleteNumber(cadavaPotionItemID, 1)
				r.quest.SetStage(player, romeoStageJulietInCrypt)
				if sender := questSenderOf(player); sender != nil {
					sender.SendVarbit(julietCryptVarbit, 1)
				}
			}
			r.endScene(player, nil)
		}
	}
}

// handleDialogueAction runs the hand-over and scene
// action steps (handleDialogueAction).
func (r *romeoJuliet) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !romeoQuestNPC(event.NPCID) && event.NPCID != phillipaNPCID &&
		event.NPCID != draulNPCID {
		return
	}
	player, stepID := event.Player, event.StepID
	switch stepID {
	case romeoSermonStepID:
		event.Handled = true
		r.sermon(player)
	case romeoJulietSceneStepID, romeoCryptSceneStepID:
		event.Handled = true
		kind := "crypt"
		if stepID == romeoJulietSceneStepID {
			kind = "juliet"
		}
		r.beginScene(player, event.NPCID, stepID, kind)
	case romeoDrinkPotionStepID:
		r.drinkPotion(event)
	case "JoDYXh", "tS4Bn9", "kLjElL":
		event.Box = &game.NpcDialogueBox{Items: []int{cadavaPotionItemID}}
	case "nn0y_2", "mHvTuS":
		event.Box = statementBox()
	case julietGivesMessageStepID, julietGivesAnotherMessageStepID:
		if player.Inventory().IsFull() || romeoHeld(player, julietsMessageID) {
			player.SendMessage("You need a free inventory space before Juliet can give you the message.")
		} else {
			player.Inventory().Adds(julietsMessageID, 1)
			event.Box = &game.NpcDialogueBox{Items: []int{julietsMessageID}}
			if r.quest.GetStage(player) < romeoStageSpokenJuliet {
				r.quest.SetStage(player, romeoStageSpokenJuliet)
			}
		}
		event.Handled = true
		event.End = false
	case romeoTakesMessageStepID:
		if r.quest.GetStage(player) != romeoStageSpokenJuliet ||
			attrInt(player.GetAttribute(romeoMessageAttribute)) != 0 {
			return
		}
		if !romeoHeld(player, julietsMessageID) {
			return
		}
		player.Inventory().DeleteNumber(julietsMessageID, 1)
		player.SetAttribute(romeoMessageAttribute, 1)
		event.Box = &game.NpcDialogueBox{Items: []int{julietsMessageID}}
		event.Handled = true
		event.End = false
	case apothecaryTakesBerriesStepID, apothecaryTakesBerriesAgainID:
		// The berries leave the inventory with this box,
		// as its text says. The saved attribute keeps them
		// handed over if the conversation is closed before
		// the potion is given.
		if !r.handedOverBerries(player) {
			if !romeoHeld(player, cadavaBerriesItemID) {
				return
			}
			player.Inventory().DeleteNumber(cadavaBerriesItemID, 1)
			player.SetAttribute(romeoBerriesAttribute, 1)
		}
		r.berryHandover[player] = true
		delete(r.mixed, player)
		event.Box = &game.NpcDialogueBox{Items: []int{cadavaBerriesItemID}}
		event.Handled = true
		event.End = false
	case apothecaryGivesPotionStepID, apothecaryGivesPotionAgainID:
		if !r.berryHandover[player] || !r.handedOverBerries(player) {
			event.Handled = true
			event.End = true
			return
		}
		// The slot the berries freed may have been filled
		// since an interrupted hand-over: keep the saved
		// hand-over so the player can make space and talk
		// to him again.
		if player.Inventory().IsFull() {
			delete(r.berryHandover, player)
			delete(r.mixed, player)
			// No capture of this case upstream; wording
			// follows Juliet's full-inventory message.
			player.SendMessage("You need a free inventory space before the Apothecary can give you the potion.")
			event.Handled = true
			event.End = true
			return
		}
		player.SetAttribute(romeoBerriesAttribute, 0)
		delete(r.berryHandover, player)
		delete(r.mixed, player)
		player.Inventory().Adds(cadavaPotionItemID, 1)
		event.Box = &game.NpcDialogueBox{Items: []int{cadavaPotionItemID}}
		if r.quest.GetStage(player) < romeoStageSpokenApothecary {
			r.quest.SetStage(player, romeoStageSpokenApothecary)
		}
		event.Handled = true
		event.End = false
	case julietTakesPotionStepID:
		if !romeoHeld(player, cadavaPotionItemID) {
			return
		}
		if r.quest.GetStage(player) != romeoStageSpokenApothecary {
			return
		}
		event.Box = &game.NpcDialogueBox{Items: []int{cadavaPotionItemID}}
		event.Handled = true
		event.End = false
	case romeoQuestCompleteStepID:
		if r.quest.GetStage(player) == romeoStageJulietInCrypt &&
			r.scenes[player] != nil && r.scenes[player].kind == "crypt" {
			r.endScene(player, func() {
				r.quest.Complete(player, CompleteOptions{})
				if sender := questSenderOf(player); sender != nil {
					sender.SendVarbit(julietCryptVarbit, 2)
				}
			})
		}
		event.Handled = true
	}
}

// ---- timed sequences / scenes ----

func (r *romeoJuliet) later(key any, ticks int, fn func()) {
	tasks := r.rt.taskManager()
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

// fade is the scenes' hand-rolled fade (50 cycles).
func (r *romeoJuliet) fade(player *game.Player, out bool) {
	sender := restlessSenderOf(player)
	if sender == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
		protocol.ScriptArgInt(50),
	}
	if out {
		args[1] = protocol.ScriptArgInt(255)
		args[3] = protocol.ScriptArgInt(0)
	}
	sender.MountSubInterfaceWithOptions(sceneFadeUID, sceneFadeInterface, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{
				{ScriptID: sceneFadeScript, Args: args},
			},
		})
}

// frozenDialogue holds an empty (or given) statement the
// player cannot continue.
func (r *romeoJuliet) frozenDialogue(player *game.Player, text string) {
	manager := player.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder().Add(
		game.NewActionDialogue(0, game.DialogueActionFunc(func() {
			game.SendStatementDialogue(player, text, false)
		})))
	manager.StartDialogues(chain)
}

// timedSpeech shows one timed chathead line
// (timedSpeech); npcID < 0 is the player.
func (r *romeoJuliet) timedSpeech(player *game.Player, npcID int, text string) {
	sender := restlessSenderOf(player)
	if sender == nil {
		return
	}
	group := 231
	if npcID < 0 {
		group = 217
	}
	sender.SendChatboxInterface(group, false)
	sender.SendString(text, (group<<16)|6)
	sender.SendString("", (group<<16)|5)
	sender.SendInterfaceFlagsRange((group<<16)|5, -1, -1, 0)
	if npcID < 0 {
		if head, ok := player.Session.(interface{ SendPlayerHeadOnInterface(int) }); ok {
			head.SendPlayerHeadOnInterface((group << 16) | 2)
		}
		return
	}
	sender.SendNpcHeadOnInterface(npcID, (group<<16)|2)
	name := ""
	if npcID == congregationNPCID {
		name = "Congregation"
	}
	sender.SendString(name, (group<<16)|4)
}

// romeoTail finds the steps after the anchor step
// (tail: recursive id/text/player match).
func romeoTail(steps []definition.DialogueStep, anchor string) []definition.DialogueStep {
	for i, step := range steps {
		if step.ID == anchor || step.Text == anchor || step.PlayerText == anchor {
			return steps[i+1:]
		}
		if found := romeoTail(step.Steps, anchor); found != nil {
			return found
		}
		for _, option := range step.Options {
			if found := romeoTail(option.Steps, anchor); found != nil {
				return found
			}
		}
	}
	return nil
}

// resume replays a variant from after the anchor step
// (resume; include prepends the anchor as an Apothecary
// line).
func (r *romeoJuliet) resume(player *game.Player, npcID int, variant, anchor string, include bool) {
	r.rt.startTranscriptSelect(player, npcID, romeoJulietPage, variant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			rest := romeoTail(steps, anchor)
			if rest == nil {
				rest = []definition.DialogueStep{}
			}
			if include {
				head := definition.DialogueStep{
					Type: "line", Speaker: "Apothecary", HasSpeaker: true,
					Text: anchor, HasText: true,
				}
				return append([]definition.DialogueStep{head}, rest...)
			}
			return rest
		})
}

// romanceScene is one hand-rolled romance scene
// (RomanceScene extends TemplatedInstanceArea).
type romanceScene struct {
	owner      *game.Player
	kind       string // "juliet" or "crypt"
	origin     [3]int
	returnTile game.Location
	actors     map[int]*game.NPC
	tia        *game.TemplatedInstanceArea
	quest      *romeoJuliet
}

func newRomanceScene(r *romeoJuliet, player *game.Player, kind string) *romanceScene {
	scene := &romanceScene{
		owner: player, kind: kind, actors: make(map[int]*game.NPC), quest: r,
	}
	if kind == "juliet" {
		scene.origin = [3]int{3144, 3416, 1}
		scene.returnTile = game.Location{X: 3157, Y: 3425, Z: 1}
	} else {
		scene.origin = [3]int{2320, 4632, 0}
		scene.returnTile = player.Location()
	}
	tia := game.NewTemplatedInstanceArea(4, 4)
	scene.tia = tia
	for plane := 0; plane <= scene.origin[2]; plane++ {
		for x := 0; x < 4; x++ {
			for y := 0; y < 4; y++ {
				tia.SetChunk(plane, x, y, &game.TemplateChunk{
					SourceChunkX: scene.origin[0]/8 + x,
					SourceChunkY: scene.origin[1]/8 + y,
					SourcePlane:  plane, Rotation: 0,
				})
			}
		}
	}
	area := tia.PrivateArea.Area
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		scene.postLeave(actor, logout)
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	no := false
	area.CanTeleportHook = func(player *game.Player, limit int, destination any) *bool {
		return &no
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return &no
	}
	return scene
}

func (s *romanceScene) sourceTile(x, y int) game.Location {
	return s.tia.Tile(x-s.origin[0], y-s.origin[1], s.origin[2])
}

func (s *romanceScene) enter(actor game.AreaActor) {
	s.tia.PrivateArea.Area.Enter(actor)
}

func (s *romanceScene) leave(player *game.Player, logout bool) {
	s.tia.PrivateArea.Area.Leave(player, logout)
}

// postLeave restores the owner (RomanceScene.postLeave);
// the private area's own postLeave runs after.
func (s *romanceScene) postLeave(actor game.AreaActor, logout bool) {
	if actor == nil || actor.AsPlayer() != s.owner {
		return
	}
	r := s.quest
	delete(r.scenes, s.owner)
	if tasks := r.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(s)
	}
	for _, npc := range s.actors {
		r.api.RemoveNpc(npc)
	}
	s.actors = make(map[int]*game.NPC)
	if queue := s.owner.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if combat := s.owner.GetCombat(); combat != nil {
		combat.SetUntargetable(false)
	}
	if sender := restlessSenderOf(s.owner); sender != nil {
		sender.SendVarbit(romeoMinimapVarbit, 0)
		sender.SendVarbit(romeoCutsceneVarbit, 0)
		sender.SendCameraUnlock(false)
		sender.SendCameraReset()
		sender.CloseSubInterface(sceneFadeUID)
	}
	if logout {
		game.MovePlayerTo(s.owner, s.returnTile)
	}
}

// actor spawns a scene actor at a source tile.
func (r *romeoJuliet) actor(scene *romanceScene, id, x, y int) *game.NPC {
	tile := scene.sourceTile(x, y)
	npc := r.api.SpawnNpc(id, tile, scene.owner)
	if npc != nil {
		scene.enter(npc)
		scene.actors[id] = npc
	}
	return npc
}

func (r *romeoJuliet) camera(player *game.Player, scene *romanceScene,
	camera, look [3]int, rate int) {
	sender := restlessSenderOf(player)
	if sender == nil {
		return
	}
	a := scene.sourceTile(camera[0], camera[1])
	b := scene.sourceTile(look[0], look[1])
	motion := protocol.CameraMotionRates(rate, rate, false)
	sender.SendCameraMoveTo(a.X, a.Y, camera[2], motion)
	sender.SendCameraLookAt(b.X, b.Y, look[2], motion)
}

// walkRoute routes an actor to a tile
// (PathFinder.calculateWalkRoute: route + checkpoints).
func (r *romeoJuliet) walkRoute(npc *game.NPC, dest game.Location) {
	queue := npc.MovementQueue()
	if queue == nil {
		return
	}
	route := game.WalkRoute(nil, npc.Location(), max(npc.Size(), 1), dest.X, dest.Y)
	if !route.Success {
		return
	}
	queue.Reset(false)
	for _, waypoint := range route.Waypoints {
		queue.AddCheckpoint(game.Location{X: waypoint.X, Y: waypoint.Y, Z: waypoint.Z})
	}
}

// endScene fades out, leaves and returns the player
// (endScene).
func (r *romeoJuliet) endScene(player *game.Player, done func()) {
	scene := r.scenes[player]
	if scene == nil {
		return
	}
	r.fade(player, true)
	if manager := player.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	r.later(scene, 3, func() {
		scene.leave(player, false)
		game.MovePlayerTo(player, scene.returnTile)
		if sender := restlessSenderOf(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
		if done != nil {
			r.later(player, 2, done)
		}
	})
}

// beginScene opens a romance scene (beginScene).
func (r *romeoJuliet) beginScene(player *game.Player, npcID int, stepID, kind string) {
	if r.scenes[player] != nil {
		return
	}
	if kind == "juliet" && !romeoHeld(player, cadavaPotionItemID) {
		return
	}
	scene := newRomanceScene(r, player, kind)
	r.scenes[player] = scene
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	if sender := restlessSenderOf(player); sender != nil {
		sender.SendVarbit(romeoMinimapVarbit, 2)
		sender.SendVarbit(romeoCutsceneVarbit, 1)
	}
	r.fade(player, true)
	r.frozenDialogue(player, "")
	if sender := restlessSenderOf(player); sender != nil {
		for axis := 0; axis < 5; axis++ {
			sender.SendCameraShake(axis, 0, 0, 0)
		}
	}
	r.later(scene, 3, func() {
		spawn := [2]int{2333, 4646}
		if kind == "juliet" {
			spawn = [2]int{3157, 3425}
		}
		game.MovePlayerTo(player, scene.sourceTile(spawn[0], spawn[1]))
		scene.enter(player)
		r.fade(player, false)
		if kind == "juliet" {
			r.actor(scene, julietNPCID, 3157, 3426)
			r.actor(scene, phillipaNPCID, 3156, 3426)
			r.camera(player, scene, [3]int{3153, 3422, 375}, [3]int{3156, 3425, 175}, 100)
		} else {
			r.actor(scene, romeoNPCID, 2333, 4645)
		}
		variant := romeoCryptVariant
		if kind == "juliet" {
			variant = romeoPotionVariant
		}
		r.resume(player, npcID, variant, stepID, false)
	})
}

// sermon plays the Father Lawrence audience timing
// (sermon).
func (r *romeoJuliet) sermon(player *game.Player) {
	key := &romeoTimed{}
	r.timed[player] = key
	r.frozenDialogue(player, "")
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
	}
	if sender := restlessSenderOf(player); sender != nil {
		motion := protocol.CameraMotionRates(100, 100, false)
		sender.SendCameraMoveTo(3254, 3486, 325, motion)
		sender.SendCameraLookAt(3256, 3476, 25, motion)
	}
	r.timedSpeech(player, congregationNPCID, "Zzzzzzzzz")
	for _, beat := range []struct {
		tick int
		text string
	}{
		{5, "Yes, well, it certainly seems"},
		{7, "like you have a captive"},
		{9, "audience!"},
	} {
		beat := beat
		r.later(key, beat.tick, func() {
			player.ForceChat(beat.text)
			if beat.tick == 5 {
				r.timedSpeech(player, -1,
					"Yes, well, it certainly seems like you have a captive audience!")
			}
		})
	}
	r.later(key, 14, func() {
		delete(r.timed, player)
		if queue := player.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if sender := restlessSenderOf(player); sender != nil {
			sender.SendCameraReset()
		}
		r.rt.startTranscriptSelect(player, fatherLawrenceNPCID, romeoJulietPage,
			"finding-father-lawrence-talking-to-father-lawrence", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				for i, step := range steps {
					if strings.HasPrefix(step.Text, "Ok, ok...what do you want") {
						return steps[i:]
					}
				}
				if len(steps) == 0 {
					return steps
				}
				return steps[len(steps)-1:]
			})
	})
}

// mixPotion plays the Apothecary mixing beat (mixPotion).
func (r *romeoJuliet) mixPotion(player *game.Player, npc *game.NPC) {
	if !r.berryHandover[player] || r.mixed[player] {
		return
	}
	r.mixed[player] = true
	key := &romeoTimed{}
	r.timed[player] = key
	r.frozenDialogue(player, "")
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
	}
	r.later(key, 1, func() {
		target := npc
		if target == nil {
			target = r.rt.findNPC(player, apothecaryNPCID, 16)
		}
		if target != nil {
			target.PerformAnimation(3283, 0)
			target.PerformGraphic(188, 64, 0)
		}
		game.SendSoundEffect(player, 1930, 1, 0, 1)
	})
	r.later(key, 3, func() {
		delete(r.timed, player)
		if queue := player.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		variant := romeoPotionFirstVariant
		if r.quest.GetStage(player) >= romeoStageSpokenApothecary {
			variant = romeoPotionAgainVariant
		}
		r.resume(player, apothecaryNPCID, variant, "Phew! Here is what you need.", true)
	})
}

// drinkPotion plays drinking the potion at the
// Apothecary's (drinkPotion).
func (r *romeoJuliet) drinkPotion(event *game.NpcDialogueActionEvent) {
	player := event.Player
	event.Handled = true
	if !romeoHeld(player, cadavaPotionItemID) {
		return
	}
	key := &romeoTimed{}
	r.timed[player] = key
	r.frozenDialogue(player, "")
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	r.later(key, 2, func() {
		if !romeoHeld(player, cadavaPotionItemID) {
			r.clearTimed(player)
			return
		}
		player.Inventory().DeleteNumber(cadavaPotionItemID, 1)
		player.Inventory().Adds(vialItemID, 1)
		player.PerformAnimation(829, 0)
	})
	r.later(key, 4, func() {
		if sender := restlessSenderOf(player); sender != nil {
			sender.SendCameraShake(3, 0, 20, 2)
		}
	})
	r.later(key, 7, func() {
		player.PerformAnimation(836, 0)
		r.timedSpeech(player, -1, "Urk!")
	})
	r.later(key, 13, func() {
		player.SendMessage("Oh dear...you are nearly dead.")
		r.fade(player, true)
	})
	r.later(key, 16, func() { player.PerformAnimation(romeoResetAnimation, 0) })
	r.later(key, 18, func() {
		r.fade(player, false)
		game.SendStatementDialogue(player, "Some time later.....", false)
	})
	r.later(key, 20, func() {
		r.clearTimed(player)
		r.resume(player, apothecaryNPCID, romeoDrinkVariant, "eAglYz", false)
	})
}

func (r *romeoJuliet) clearTimed(player *game.Player) {
	if key := r.timed[player]; key != nil {
		if tasks := r.rt.taskManager(); tasks != nil {
			tasks.CancelTasks(key)
		}
	}
	delete(r.timed, player)
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(false)
	}
	if sender := restlessSenderOf(player); sender != nil {
		sender.SendCameraReset()
		sender.CloseSubInterface(sceneFadeUID)
	}
}

// handlePotionAction is the potion's Look-at / Drink
// (handleItemAction, by named option).
func (r *romeoJuliet) handlePotionAction(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != cadavaPotionItemID {
		return false
	}
	action := strings.ToLower(event.Option)
	if action != "look-at" && action != "drink" {
		return false
	}
	at := event.Player.Location()
	inShop := at.Z == 0 && at.X >= 3189 && at.X <= 3197 && at.Y >= 3400 && at.Y <= 3407
	variant := romeoOutsideVariant
	if action == "look-at" {
		variant = romeoLookVariant
	} else if inShop {
		variant = romeoDrinkVariant
	}
	r.rt.startTranscript(event.Player, apothecaryNPCID, romeoJulietPage, variant, nil)
	return true
}

func (r *romeoJuliet) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	r.clearTimed(player)
	if scene := r.scenes[player]; scene != nil {
		scene.leave(player, true)
	}
	delete(r.pendingStart, player)
	delete(r.berryHandover, player)
	delete(r.mixed, player)
}

func (r *romeoJuliet) restoreJuliet(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	value := 0
	if r.quest.IsComplete(player) {
		value = 2
	} else if r.quest.GetStage(player) >= romeoStageJulietInCrypt {
		value = 1
	}
	if sender := questSenderOf(player); sender != nil {
		sender.SendVarbit(julietCryptVarbit, value)
	}
}

// onReward pays the antique lamp through quest-lamps
// (grantCompletionLamps), held back for a completion
// not played through.
func (r *romeoJuliet) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if !opts.experience() {
		return
	}
	r.api.EmitCustomEvent(questrewardlamps.GiveEventName, &questrewardlamps.GiveRequest{
		Player: p, Lamp: "ROMEO_AND_JULIET", Count: 1,
	})
}

// registerRomeoAndJuliet registers Romeo & Juliet and
// its hooks (registerRomeoAndJulietQuest).
func registerRomeoAndJuliet(rt *runtime, api *plugins.Api) *romeoJuliet {
	jingle := romeoJingle
	scrollItem := cadavaPotionItemID
	r := &romeoJuliet{
		rt: rt, api: api,
		scenes:        make(map[*game.Player]*romanceScene),
		timed:         make(map[*game.Player]*romeoTimed),
		pendingStart:  make(map[*game.Player]bool),
		berryHandover: make(map[*game.Player]bool),
		mixed:         make(map[*game.Player]bool),
	}
	rt.romeoJuliet = r
	r.quest = rt.registerQuest(api, QuestDef{
		Key:                "romeo_and_juliet",
		Name:               "Romeo & Juliet",
		VarpID:             romeoJulietVarp,
		HasVarp:            true,
		StartedValue:       intPtr(romeoStageSpokenRomeo),
		CompletionValue:    intPtr(romeoStageComplete),
		QuestPoints:        5,
		CompletionJingleID: &jingle,
		ScrollItemID:       &scrollItem,
		RewardItemLabel:    "Cadava potion",
		OtherRewards:       []string{"An antique lamp giving 500 XP"},
		BuildJournal:       r.journal,
		OnReward:           r.onReward,
	})
	api.OnNpcDialogueVariant(r.selectVariant)
	api.OnNpcDialogueCondition(r.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", r.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", r.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", r.handleDialogueAction)
	api.OnItemActionNamed("Cadava potion", map[string]plugins.ItemActionHandler{
		"Look-at": r.handlePotionAction,
		"Drink":   r.handlePotionAction,
	}, nil)
	api.PersistAttribute(romeoMessageAttribute, 0)
	api.PersistAttribute(romeoBerriesAttribute, 0)
	api.OnPlayerLogin(r.restoreJuliet)
	api.OnPlayerLogout(r.handleLogout)
	return r
}
