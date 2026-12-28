package quests

import (
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Prince Ali Rescue (PrinceAliRescue.Quest.js, 826
// lines). Words come from npc-dialogues.json; this file
// supplies the Hassan/Osman/Leela/Ned/Aggie/Keli/Joe/
// Prince variant selectors and condition answers, the
// start hook and stage lines, every dialogue action
// (key, replacement key, imprint, rope and wig sales,
// paste, dyes, beer, tying, escape, completion), the
// wig dyeing, the item-on-NPC shortcuts, the furnace
// key-making (item-on-object and the Smelt claim), the
// prison gate, and Osman's post-quest Sorceress's
// Garden help menu. The Al Kharid toll gate's free
// passage is the varp-273 multi-loc flip at stage 100;
// the gate's own content entry (AlKharidGate) is not
// ported yet — see PORT_STATUS.

const (
	princeAliVarp            = 273
	princeAliStageStarted    = 10
	princeAliStageOsman      = 20
	princeAliStageKeyMade    = 21
	princeAliStageKeyClaimed = 22
	princeAliStagePrepared   = 30
	princeAliStageFirstBeer  = 31
	princeAliStageGuardDrunk = 40
	princeAliStageKeliTied   = 50
	princeAliStageSaved      = 100
	princeAliStageComplete   = 110

	prisonGateObjectID     = 2881 // Prison Gate
	prisonGateOpenObjectID = 1548
	princeAliFurnaceAnim   = 899 // human_furnace
	princeAliKeyCost       = 15
	princeAliDyeCost       = 5
	princeAliCoinReward    = 700
	princeAliPage          = "Prince Ali Rescue"
	princeAliPageHist      = "Prince Ali Rescue/Historical"

	hassanNPCID = 4285
	leelaNPCID  = 4274
	nedNPCID    = 4280

	jugOfWaterItemID    = 1937
	bucketOfWaterItemID = 1929
	ashesItemID         = 592
	redberriesItemID    = 1951
	woadLeafItemID      = 1793
	redDyeItemID        = 1763
	yellowDyeItemID     = 1765
	blueDyeItemID       = 1767
	softClayItemID      = 1761
	bronzeBarItemID     = 2349
	ropeItemID          = 954
	pinkSkirtItemID     = 1013
	bronzeKeyItemID     = 2418
	blondeWigItemID     = 2419 // cache names both wigs "Wig"
	greyWigItemID       = 2421
	keyPrintItemID      = 2423
	skinPasteItemID     = 2424

	// Dialogue action step ids.
	leelaGivesKeyStepID       = "NVdPNU"
	leelaGivesReplKeyStepID   = "QWXeY9"
	osmanTakesImprintStepID   = "3VGxE9"
	nedGivesWigStepID         = "PNcI7G"
	aggieTakesIngredStepID    = "NxwQUL"
	aggieGivesPasteStepID     = "pJjbEz"
	keliTakesImprintStepID    = "yhHGpM"
	keliTiedUpStepID          = "aw4xu7"
	joeTakesOneBeerStepID     = "TDhBVe"
	joeTakesTwoBeersStepID    = "KxLvNg"
	princeEscapesStepID       = "WQdAq1"
	hassanCompletesStepID     = "ctDkjC"
	aggieMakesRedDyeStepID    = "bMfkaS"
	aggieMakesYellowDyeStepID = "WsCsbT"
	aggieMakesBlueDyeStepID   = "4kcivD"

	princeAliStartHook = "quest:prince-ali-rescue:start"
)

// NPC id sets: the enum ids plus the legacy variants the
// plugin has always recognised (absent from the
// generated enum).
var (
	osmanNPCIDs     = map[int]bool{4286: true, 6165: true}
	aggieNPCIDs     = map[int]bool{120: true, 121: true, 4284: true}
	joeNPCIDs       = map[int]bool{11577: true, 4275: true}
	ladyKeliNPCIDs  = map[int]bool{11578: true, 4281: true}
	princeAliNPCIDs = map[int]bool{11579: true, 11580: true, 4282: true}
)

func princeAliQuestNPC(npcID int) bool {
	return npcID == hassanNPCID || osmanNPCIDs[npcID] || npcID == leelaNPCID ||
		npcID == nedNPCID || aggieNPCIDs[npcID] || ladyKeliNPCIDs[npcID] ||
		joeNPCIDs[npcID] || princeAliNPCIDs[npcID]
}

// princeAliCellTile is the prison gate tile.
var princeAliCellTile = game.Location{X: 3123, Y: 3243, Z: 0}

// princeAli is the Prince Ali Rescue content state; the
// maps are the TS WeakSets.
type princeAli struct {
	rt           *runtime
	api          *plugins.Api
	quest        *Quest
	accepted     map[*game.Player]bool
	pastePending map[*game.Player]bool
	tying        map[*game.Player]bool
	escaping     map[*game.Player]bool
}

func princeAliHeld(p *game.Player, itemID, amount int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) >= amount
}

// waterItem is the water container carried, bucket
// first; 0 when none.
func princeAliWaterItem(p *game.Player) int {
	if princeAliHeld(p, bucketOfWaterItemID, 1) {
		return bucketOfWaterItemID
	}
	if princeAliHeld(p, jugOfWaterItemID, 1) {
		return jugOfWaterItemID
	}
	return 0
}

func princeAliHasPasteIngredients(p *game.Player) bool {
	return princeAliWaterItem(p) != 0 && princeAliHeld(p, ashesItemID, 1) &&
		princeAliHeld(p, potOfFlourItemID, 1) && princeAliHeld(p, redberriesItemID, 1)
}

func princeAliHasDisguise(p *game.Player) bool {
	return princeAliHeld(p, blondeWigItemID, 1) && princeAliHeld(p, pinkSkirtItemID, 1) &&
		princeAliHeld(p, skinPasteItemID, 1)
}

func princeAliReadyForRescue(p *game.Player) bool {
	return princeAliHasDisguise(p) && princeAliHeld(p, bronzeKeyItemID, 1) &&
		princeAliHeld(p, ropeItemID, 1)
}

func parVariant(variant string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariantOnPage(princeAliPage, variant)
}

func (a *princeAli) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage == 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Chancellor Hassan</col>",
			"in <col=800000>Al Kharid Palace</col>.",
		}
	}
	if stage == princeAliStageStarted {
		return []string{
			"<str>I offered to help Chancellor Hassan.</str>",
			"He told me to report to <col=800000>Osman</col>, the spymaster.",
		}
	}
	summary := []string{
		"<str>Prince Ali was kidnapped and is held near Draynor Village.</str>",
		"<str>I must disguise him and tie up Lady Keli to free him.</str>",
	}
	if stage >= princeAliStageOsman && stage < princeAliStagePrepared {
		keyLine := "I should collect the bronze key from <col=800000>Leela</col>."
		if princeAliHeld(p, bronzeKeyItemID, 1) {
			keyLine = "<str>I have the duplicate bronze key.</str>"
		} else if stage < princeAliStageKeyMade {
			keyLine = "I must give <col=800000>Osman</col> the key print and a bronze bar."
		}
		heldLine := func(itemID int, have, need string) string {
			if princeAliHeld(p, itemID, 1) {
				return have
			}
			return need
		}
		return append(append([]string{}, summary...),
			"",
			"I should speak to <col=800000>Leela</col> near Draynor Village.",
			keyLine,
			heldLine(ropeItemID, "<str>I have rope for Lady Keli.</str>",
				"I need rope to tie Lady Keli up."),
			heldLine(skinPasteItemID, "<str>I have skin paste.</str>",
				"I need something to lighten the Prince's skin."),
			heldLine(pinkSkirtItemID, "<str>I have a pink skirt.</str>",
				"I need a pink skirt like Lady Keli's."),
			heldLine(blondeWigItemID, "<str>I have a blonde wig.</str>",
				"I need a blonde wig."),
		)
	}
	switch {
	case stage == princeAliStagePrepared:
		return append(append([]string{}, summary...),
			"",
			"Before freeing Prince Ali, I need to deal with the door guard.",
			"Leela suggested finding his weakness.")
	case stage == princeAliStageGuardDrunk:
		return append(append([]string{}, summary...),
			"<str>I got Joe drunk so he cannot interfere.</str>",
			"",
			"I should use my <col=800000>rope</col> on <col=800000>Lady Keli</col>.")
	case stage == princeAliStageKeliTied:
		return append(append([]string{}, summary...),
			"<str>I got Joe drunk and tied Lady Keli in a cupboard.</str>",
			"",
			"I can now unlock the cell and give Prince Ali the full disguise.")
	case stage == princeAliStageSaved:
		return append(append([]string{}, summary...),
			"<str>I disguised Prince Ali and helped him escape.</str>",
			"",
			"I should return to <col=800000>Chancellor Hassan</col> for my reward.")
	case stage >= princeAliStageComplete:
		return append(append([]string{}, summary...),
			"<str>I got Joe drunk and tied Lady Keli up.</str>",
			"<str>I disguised Prince Ali and helped him escape.</str>",
			"<str>Chancellor Hassan rewarded me for the rescue.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>")
	}
	return summary
}

// ---- variant selectors ----

func (a *princeAli) hassanVariant(stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= princeAliStageComplete:
		return plugins.DialogueVariantOnPage("Chancellor Hassan",
			"standard-dialogue-after-completing-prince-ali-rescue")
	case stage >= princeAliStageSaved:
		return parVariant("prince-ali-rescued-talking-to-chancellor-hassan")
	case stage >= princeAliStageOsman:
		return parVariant("starting-out-talking-to-chancellor-hassan-talking-to-him-after-meeting-osman")
	case stage >= princeAliStageStarted:
		return parVariant("starting-out-talking-to-chancellor-hassan-talking-to-him-again-before-meeting-osman")
	}
	return parVariant("starting-out-talking-to-chancellor-hassan")
}

func (a *princeAli) osmanVariant(stage int) *plugins.NpcDialogueVariantChoice {
	// "Prince Ali is safe once more..." is the pre-reward
	// line; once the reward is claimed the transcript's
	// post-quest line takes over.
	switch {
	case stage >= princeAliStageComplete:
		return plugins.DialogueVariant("standard-dialogue-after-prince-ali-rescue")
	case stage >= princeAliStageSaved:
		return parVariant("prince-ali-rescued-talking-to-osman")
	case stage == princeAliStageStarted:
		return parVariant("starting-out-talking-to-osman")
	case stage >= princeAliStageOsman && stage < princeAliStagePrepared:
		return parVariant("starting-out-talking-to-osman-talking-to-osman-again")
	}
	return nil
}

func (a *princeAli) leelaVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= princeAliStageSaved:
		return parVariant("prince-ali-rescued-talking-to-leela")
	case stage == princeAliStageOsman && princeAliReadyForRescue(p):
		// Live: meeting Leela with everything takes the
		// first-visit variant's prepared branch.
		return parVariant("starting-out-talking-to-leela")
	case stage > princeAliStageOsman && stage < princeAliStagePrepared &&
		princeAliReadyForRescue(p):
		return parVariant("preparations-for-rescue-talking-to-leela-after-having-all-the-required-items")
	case stage >= princeAliStageKeyClaimed:
		if !princeAliHeld(p, bronzeKeyItemID, 1) {
			return parVariant("preparations-for-rescue-talking-to-leela-after-having-all-the-required-items-talking-to-leela-again-if-the-player-lost-the-key")
		}
		if stage < princeAliStagePrepared && princeAliHasDisguise(p) {
			return parVariant("preparations-for-rescue-talking-to-leela-after-having-all-the-required-items")
		}
		if stage == princeAliStagePrepared {
			return parVariant("executing-the-rescue-talking-to-leela-again-after-speaking-to-joe")
		}
		if stage == princeAliStageGuardDrunk || stage == princeAliStageKeliTied {
			return parVariant("executing-the-rescue-talking-to-leela-once-joe-is-drunk")
		}
		return parVariant("starting-out-talking-to-leela-talking-to-leela-again")
	case stage == princeAliStageKeyMade:
		return plugins.DialogueVariantOnPage(princeAliPageHist,
			"preparations-for-rescue-talking-to-leela-after-having-all-the-required-items")
	case stage >= princeAliStageOsman:
		return parVariant("starting-out-talking-to-leela")
	}
	return nil
}

func (a *princeAli) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player, stage := ctx.Player, a.quest.GetStage(ctx.Player)
	switch {
	case ctx.NpcID == hassanNPCID:
		return a.hassanVariant(stage)
	case osmanNPCIDs[ctx.NpcID]:
		return a.osmanVariant(stage)
	case ctx.NpcID == leelaNPCID:
		return a.leelaVariant(player, stage)
	case ctx.NpcID == nedNPCID:
		active := stage >= princeAliStageOsman && stage < princeAliStageSaved
		if active && !princeAliHeld(player, greyWigItemID, 1) &&
			!princeAliHeld(player, blondeWigItemID, 1) {
			return parVariant("preparations-for-rescue-talking-to-ned")
		}
	case aggieNPCIDs[ctx.NpcID]:
		active := stage >= princeAliStageOsman && stage < princeAliStageSaved
		if active && !princeAliHeld(player, skinPasteItemID, 1) {
			return parVariant("preparations-for-rescue-talking-to-aggie")
		}
	case ladyKeliNPCIDs[ctx.NpcID]:
		switch {
		case stage >= princeAliStageSaved:
		case stage >= princeAliStageGuardDrunk:
			return parVariant("executing-the-rescue-dealing-with-lady-keli")
		case stage >= princeAliStageOsman:
			return parVariant("preparations-for-rescue-talking-to-lady-keli")
		}
	case joeNPCIDs[ctx.NpcID]:
		switch {
		case stage >= princeAliStageSaved:
			return parVariant("executing-the-rescue-talking-to-joe-after-prince-ali-s-escape")
		case stage == princeAliStageGuardDrunk || stage == princeAliStageKeliTied:
			return parVariant("executing-the-rescue-talking-to-joe-talking-to-joe-once-he-is-drunk")
		case stage == princeAliStagePrepared || stage == princeAliStageFirstBeer:
			return parVariant("executing-the-rescue-talking-to-joe")
		case stage >= princeAliStageOsman:
			return parVariant("preparations-for-rescue-talking-to-joe")
		}
	case princeAliNPCIDs[ctx.NpcID]:
		if stage >= princeAliStageSaved {
			return parVariant("prince-ali-rescued-talking-to-prince-ali")
		}
		return parVariant("executing-the-rescue-talking-to-prince-ali")
	}
	return nil
}

// answerCondition answers the transcript's prose
// conditions (answerCondition).
func (a *princeAli) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	player := event.Player
	value := strings.ToLower(event.Text)
	stage := a.quest.GetStage(player)
	answer := func(b bool) *bool { return &b }
	contains := func(s string) bool { return strings.Contains(value, s) }

	switch {
	case osmanNPCIDs[event.NpcID]:
		switch {
		case contains("has the key imprint but no bronze bar"):
			return answer(princeAliHeld(player, keyPrintItemID, 1) &&
				!princeAliHeld(player, bronzeBarItemID, 1))
		case contains("has the key imprint and a bronze bar"):
			return answer(princeAliHeld(player, keyPrintItemID, 1) &&
				princeAliHeld(player, bronzeBarItemID, 1))
		case contains("has not acquired the key imprint"):
			return answer(!princeAliHeld(player, keyPrintItemID, 1))
		}
	case event.NpcID == leelaNPCID:
		switch {
		case contains("hasn't obtained the key print yet"):
			return answer(!princeAliHeld(player, keyPrintItemID, 1))
		case contains("has the key print in their inventory"):
			return answer(princeAliHeld(player, keyPrintItemID, 1))
		case contains("does not have 15 coins"):
			return answer(!princeAliHeld(player, coinsItemID, princeAliKeyCost))
		case contains("has 15 coins"):
			return answer(princeAliHeld(player, coinsItemID, princeAliKeyCost))
		case contains("has the disguise, the key and a rope"):
			return answer(princeAliReadyForRescue(player))
		}
	case event.NpcID == nedNPCID:
		switch {
		case contains("doesn't have 15 coins"):
			return answer(!princeAliHeld(player, coinsItemID, 15))
		case contains("has 15 coins"):
			return answer(princeAliHeld(player, coinsItemID, 15))
		case contains("does not have 4 balls of wool"):
			return answer(!princeAliHeld(player, ballOfWoolItemID, 4))
		case contains("has 4 balls of wool"):
			return answer(princeAliHeld(player, ballOfWoolItemID, 4))
		case contains("has not completed the the fremennik isles"):
			return answer(true)
		case contains("has completed the the fremennik isles"):
			return answer(false)
		case contains("does not have three balls of wool"):
			return answer(!princeAliHeld(player, ballOfWoolItemID, 3))
		case contains("has three balls of wool"):
			return answer(princeAliHeld(player, ballOfWoolItemID, 3))
		}
	case aggieNPCIDs[event.NpcID]:
		switch {
		case contains("does not have all the required items"):
			return answer(!princeAliHasPasteIngredients(player))
		case contains("has all the required items"):
			return answer(princeAliHasPasteIngredients(player))
		case contains("doesn't have redberries"):
			return answer(!(princeAliHeld(player, redberriesItemID, 3) &&
				princeAliHeld(player, coinsItemID, princeAliDyeCost)))
		case contains("doesn't have enough onions"):
			return answer(!(princeAliHeld(player, onionItemID, 2) &&
				princeAliHeld(player, coinsItemID, princeAliDyeCost)))
		case contains("doesn't have woad leaves"):
			return answer(!(princeAliHeld(player, woadLeafItemID, 2) &&
				princeAliHeld(player, coinsItemID, princeAliDyeCost)))
		}
	case ladyKeliNPCIDs[event.NpcID]:
		switch {
		case contains("doesn't have soft clay or already has the key print"):
			return answer(!princeAliHeld(player, softClayItemID, 1) ||
				princeAliHeld(player, keyPrintItemID, 1))
		case contains("if the player is not ready"):
			return answer(stage < princeAliStageGuardDrunk ||
				(stage < princeAliStageKeliTied && !princeAliHeld(player, ropeItemID, 1)))
		case contains("used rope on lady keli"):
			return answer(stage >= princeAliStageKeliTied)
		case contains("is ready and talks to lady keli"):
			return answer(stage >= princeAliStageGuardDrunk &&
				stage < princeAliStageKeliTied && princeAliHeld(player, ropeItemID, 1))
		}
	case joeNPCIDs[event.NpcID]:
		switch {
		case contains("has less than three beers"):
			return answer(!princeAliHeld(player, beerItemID, 2))
		case contains("has two more beers"):
			return answer(princeAliHeld(player, beerItemID, 2))
		}
	case princeAliNPCIDs[event.NpcID]:
		ready := stage >= princeAliStageKeliTied && stage < princeAliStageSaved &&
			princeAliHasDisguise(player) && princeAliHeld(player, bronzeKeyItemID, 1)
		switch {
		case contains("does not have a complete disguise and key"):
			return answer(!ready)
		case contains("has a complete disguise and key"):
			return answer(ready)
		}
	}
	return nil
}

// handleStartHook records acceptance on the start
// option's slug ("Yes." on "Start the Prince Ali Rescue
// quest?").
func (a *princeAli) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != princeAliStartHook {
		return
	}
	if a.quest.GetStage(event.Player) >= princeAliStageStarted {
		return
	}
	a.accepted[event.Player] = true
}

// menuWarning adds the low-combat warning to Hassan's
// start menu (menuWarning).
func (a *princeAli) menuWarning(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == hassanNPCID && a.quest.GetStage(event.Player) == 0 &&
		strings.Contains(event.Prompt, "Start") &&
		event.Player.Skills().CombatLevel() < 10 {
		event.Warning = "Before starting this quest, be aware that your combat level is lower than the recommended level of 10."
	}
}

// osmanHelpStatus is the sorceress-s-garden:osman-help-
// status payload ({ player, asked }); the garden content
// answers it when ported.
type osmanHelpStatus struct {
	Player *game.Player
	Asked  bool
}

// handleLine binds the stage lines and Osman's
// post-quest garden menu (handleLine).
func (a *princeAli) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, npcID, line := event.Player, event.NPCID, event.Text
	if osmanNPCIDs[npcID] && strings.HasPrefix(line, "Well done. A great rescue.") &&
		a.quest.GetStage(player) >= princeAliStageComplete {
		status := &osmanHelpStatus{Player: player}
		a.api.EmitCustomEvent("sorceress-s-garden:osman-help-status", status)
		if !status.Asked {
			npc := event.NPC
			event.After = func() { a.openOsmanGardenHelpMenu(player, npcID, npc) }
		}
	}
	if npcID == hassanNPCID && strings.HasPrefix(line, "You'll find our Spymaster") {
		event.Before = func() {
			if !a.accepted[player] || a.quest.GetStage(player) != 0 {
				return
			}
			delete(a.accepted, player)
			a.quest.SetStage(player, princeAliStageStarted)
			player.SendMessage("You've started a new quest: <col=081190>Prince Ali Rescue</col>")
		}
	}
	if osmanNPCIDs[npcID] && strings.HasPrefix(line, "Sounds like I should head on over") {
		event.Before = func() {
			if a.quest.GetStage(player) == princeAliStageStarted {
				a.quest.SetStage(player, princeAliStageOsman)
			}
		}
	}
	if npcID == leelaNPCID &&
		strings.HasPrefix(line, "Good work. Now, before breaking the Prince out") {
		event.Before = func() {
			stage := a.quest.GetStage(player)
			if stage >= princeAliStageOsman && stage < princeAliStagePrepared &&
				princeAliReadyForRescue(player) {
				a.quest.SetStage(player, princeAliStagePrepared)
			}
		}
	}
}

// openOsmanGardenHelpMenu offers the sq'irk topic after
// Osman's post-quest line (openOsmanGardenHelpMenu).
func (a *princeAli) openOsmanGardenHelpMenu(player *game.Player, npcID int, npc *game.NPC) {
	menu := game.NewOptionDialogue(0, princeAliOptionAction(func(option game.DialogueOption) {
		if sender := questSenderOf(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
		if int(option) != 1 {
			return
		}
		a.api.EmitCustomEvent("sorceress-s-garden:osman-helped",
			&osmanHelpStatus{Player: player})
		a.rt.startTranscriptSelect(player, npcID, "Osman",
			"sorceress-s-garden-related-dialogue", npc,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				for _, step := range steps {
					if step.Type != "choice" {
						continue
					}
					for _, opt := range step.Options {
						if opt.Text == "I'd like to talk about sq'irks." {
							return opt.Steps
						}
					}
				}
				return nil
			})
	}), "Is there anything I can help you with?")
	if manager := player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(menu))
	}
}

// princeAliOptionAction adapts a func to
// DialogueOptionAction.
type princeAliOptionAction func(game.DialogueOption)

func (f princeAliOptionAction) ExecuteOption(option game.DialogueOption) { f(option) }

// later runs action after ticks unless the player left
// (later: Task keyed on the player).
func (a *princeAli) later(player *game.Player, ticks int, action func()) {
	tasks := a.rt.taskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		if player.IsRegistered() {
			action()
		}
		return true
	})
	task.Key = player
	tasks.Schedule(task)
}

// statementBox is the { statement: true } box.
func statementBox() *game.NpcDialogueBox { return &game.NpcDialogueBox{Statement: true} }

// handleAction runs every dialogue action step
// (handleAction).
func (a *princeAli) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !princeAliQuestNPC(event.NPCID) {
		return
	}
	player, stepID, npcID := event.Player, event.StepID, event.NPCID
	inv := player.Inventory()

	// Prose "missing"/"unavailable" markers in the mixed
	// transcript would otherwise abort the branch; skip
	// past them.
	if event.Step.Type == "missing" || event.Step.Type == "unavailable" {
		event.Handled = true
		event.End = false
		return
	}

	switch stepID {
	case leelaGivesKeyStepID:
		if a.quest.GetStage(player) != princeAliStageKeyMade {
			return
		}
		if inv.IsFull() {
			player.SendMessage("You need a free inventory space for the key.")
			event.Handled = true
			event.End = false
			return
		}
		inv.Adds(bronzeKeyItemID, 1)
		a.quest.SetStage(player, princeAliStageKeyClaimed)
		event.Box = statementBox()
		event.End = false
	case leelaGivesReplKeyStepID:
		if princeAliHeld(player, coinsItemID, princeAliKeyCost) &&
			!princeAliHeld(player, bronzeKeyItemID, 1) {
			inv.DeleteNumber(coinsItemID, princeAliKeyCost)
			inv.Adds(bronzeKeyItemID, 1)
		}
		event.Box = statementBox()
		event.End = false
	case osmanTakesImprintStepID:
		if !princeAliHeld(player, keyPrintItemID, 1) ||
			!princeAliHeld(player, bronzeBarItemID, 1) {
			return
		}
		inv.DeleteNumber(keyPrintItemID, 1)
		inv.DeleteNumber(bronzeBarItemID, 1)
		a.quest.SetStage(player, princeAliStageKeyMade)
		event.Box = statementBox()
		event.End = false
	case "T0Ll6J", "iAbPH4", "pCcGIe":
		if npcID != nedNPCID {
			return
		}
		currency, amount := coinsItemID, 15
		if stepID == "pCcGIe" {
			currency, amount = ballOfWoolItemID, 4
		}
		if !princeAliHeld(player, currency, amount) ||
			(inv.IsFull() && currency == coinsItemID && inv.GetAmount(currency) > amount) {
			event.Handled = true
			event.End = true
			return
		}
		inv.DeleteNumber(currency, amount)
		inv.Adds(ropeItemID, 1)
		event.Box = statementBox()
	case nedGivesWigStepID:
		if !princeAliHeld(player, ballOfWoolItemID, 3) {
			return
		}
		inv.DeleteNumber(ballOfWoolItemID, 3)
		inv.Adds(greyWigItemID, 1)
		event.Box = statementBox()
		event.End = false
	case aggieTakesIngredStepID:
		if !princeAliHasPasteIngredients(player) {
			event.Handled = true
			event.End = true
			return
		}
		a.pastePending[player] = true
		event.Box = statementBox()
	case aggieGivesPasteStepID:
		if !a.pastePending[player] || !princeAliHasPasteIngredients(player) {
			event.Handled = true
			event.End = true
			return
		}
		delete(a.pastePending, player)
		for _, itemID := range []int{
			princeAliWaterItem(player), ashesItemID, potOfFlourItemID, redberriesItemID,
		} {
			inv.DeleteNumber(itemID, 1)
		}
		inv.Adds(skinPasteItemID, 1)
		event.Box = &game.NpcDialogueBox{Items: []int{skinPasteItemID}}
	case aggieMakesRedDyeStepID, aggieMakesYellowDyeStepID, aggieMakesBlueDyeStepID:
		ingredient, amount, dye, label := woadLeafItemID, 2, blueDyeItemID, "blue"
		if stepID == aggieMakesRedDyeStepID {
			ingredient, amount, dye, label = redberriesItemID, 3, redDyeItemID, "red"
		} else if stepID == aggieMakesYellowDyeStepID {
			ingredient, amount, dye, label = onionItemID, 2, yellowDyeItemID, "yellow"
		}
		if !princeAliHeld(player, ingredient, amount) ||
			!princeAliHeld(player, coinsItemID, princeAliDyeCost) {
			return
		}
		inv.DeleteNumber(ingredient, amount)
		inv.DeleteNumber(coinsItemID, princeAliDyeCost)
		inv.Adds(dye, 1)
		player.SendMessage("Aggie makes you some " + label + " dye.")
		event.Handled = true
		event.End = false
	case keliTakesImprintStepID:
		if !princeAliHeld(player, softClayItemID, 1) {
			return
		}
		inv.DeleteNumber(softClayItemID, 1)
		inv.Adds(keyPrintItemID, 1)
		event.Box = statementBox()
		event.End = false
	case keliTiedUpStepID:
		if !a.tieKeli(player) {
			event.Handled = true
			return
		}
		event.Box = statementBox()
	case joeTakesOneBeerStepID:
		if !princeAliHeld(player, beerItemID, 1) {
			player.SendMessage("It seems you don't have any beer.")
			event.Handled = true
			event.End = false
			return
		}
		inv.DeleteNumber(beerItemID, 1)
		if a.quest.GetStage(player) == princeAliStagePrepared {
			a.quest.SetStage(player, princeAliStageFirstBeer)
		}
		event.Box = statementBox()
		event.End = false
	case joeTakesTwoBeersStepID:
		if !princeAliHeld(player, beerItemID, 2) {
			return
		}
		inv.DeleteNumber(beerItemID, 2)
		a.quest.SetStage(player, princeAliStageGuardDrunk)
		event.Box = statementBox()
		event.End = false
	case princeEscapesStepID:
		if a.quest.GetStage(player) != princeAliStageKeliTied {
			return
		}
		if !princeAliHeld(player, bronzeKeyItemID, 1) || !princeAliHasDisguise(player) {
			return
		}
		if a.escaping[player] {
			event.Handled = true
			return
		}
		a.escaping[player] = true
		a.later(player, 3, func() {
			delete(a.escaping, player)
			if a.quest.GetStage(player) != princeAliStageKeliTied ||
				!princeAliHasDisguise(player) {
				return
			}
			inv.DeleteNumber(blondeWigItemID, 1)
			inv.DeleteNumber(pinkSkirtItemID, 1)
			inv.DeleteNumber(skinPasteItemID, 1)
			a.quest.SetStage(player, princeAliStageSaved)
		})
		event.Box = statementBox()
		event.End = false
	case hassanCompletesStepID:
		if a.quest.GetStage(player) >= princeAliStageSaved && !a.quest.IsComplete(player) {
			a.quest.Complete(player, CompleteOptions{})
		}
		event.Handled = true
		event.End = true
	}
}

// handleItemOnItem dyes the grey wig blonde.
func (a *princeAli) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pairs := (event.UsedItemID == yellowDyeItemID && event.UsedWithItemID == greyWigItemID) ||
		(event.UsedItemID == greyWigItemID && event.UsedWithItemID == yellowDyeItemID)
	if !pairs {
		return
	}
	player := event.Player
	if !princeAliHeld(player, greyWigItemID, 1) ||
		!princeAliHeld(player, yellowDyeItemID, 1) {
		return
	}
	player.Inventory().DeleteNumber(greyWigItemID, 1)
	player.Inventory().DeleteNumber(yellowDyeItemID, 1)
	player.Inventory().Adds(blondeWigItemID, 1)
	player.SendMessage("You dye the wig blonde.")
	event.Handled = true
}

// handleItemOnNpc is the item-on-NPC shortcuts
// (handleItemOnNpc).
func (a *princeAli) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	npcID := event.NpcID
	stage := a.quest.GetStage(player)
	inv := player.Inventory()

	if osmanNPCIDs[npcID] && stage == princeAliStageOsman {
		if event.ItemID != keyPrintItemID && event.ItemID != bronzeBarItemID {
			return
		}
		if princeAliHeld(player, keyPrintItemID, 1) &&
			princeAliHeld(player, bronzeBarItemID, 1) {
			inv.DeleteNumber(keyPrintItemID, 1)
			inv.DeleteNumber(bronzeBarItemID, 1)
			a.quest.SetStage(player, princeAliStageKeyMade)
			player.SendMessage("Osman takes the key imprint and the bronze bar.")
		} else {
			player.SendMessage("Osman needs both the key imprint and a bronze bar.")
		}
		event.Handled = true
		return
	}

	if aggieNPCIDs[npcID] && stage >= princeAliStageOsman && stage < princeAliStageSaved {
		switch event.ItemID {
		case jugOfWaterItemID, bucketOfWaterItemID, ashesItemID,
			potOfFlourItemID, redberriesItemID:
		default:
			return
		}
		if !princeAliHasPasteIngredients(player) {
			player.SendMessage("Aggie needs ash, flour, water and redberries to make skin paste.")
			event.Handled = true
			return
		}
		inv.DeleteNumber(princeAliWaterItem(player), 1)
		inv.DeleteNumber(ashesItemID, 1)
		inv.DeleteNumber(potOfFlourItemID, 1)
		inv.DeleteNumber(redberriesItemID, 1)
		inv.Adds(skinPasteItemID, 1)
		player.SendMessage("Aggie mixes you some skin paste.")
		event.Handled = true
		return
	}

	if joeNPCIDs[npcID] && event.ItemID == beerItemID &&
		(stage == princeAliStagePrepared || stage == princeAliStageFirstBeer) {
		event.Handled = true
		a.rt.startTranscript(player, npcID, princeAliPage,
			"executing-the-rescue-talking-to-joe", event.Target)
	}
	if ladyKeliNPCIDs[npcID] && event.ItemID == ropeItemID {
		event.Handled = true
		if stage != princeAliStageGuardDrunk || !princeAliHeld(player, ropeItemID, 1) {
			game.SendStatementDialogue(player,
				"You cannot tie Keli up until you have all equipment and disabled the guard!", true)
			return
		}
		if a.tieKeli(player) {
			game.SendStatementDialogue(player,
				"You overpower Keli, tie her up, and put her in a cupboard.", true)
		}
	}
	if princeAliNPCIDs[npcID] && stage == princeAliStageKeliTied &&
		(event.ItemID == blondeWigItemID || event.ItemID == pinkSkirtItemID ||
			event.ItemID == skinPasteItemID) {
		event.Handled = true
		a.rt.startTranscript(player, npcID, princeAliPage,
			"executing-the-rescue-talking-to-prince-ali", event.Target)
	}
}

// tieKeli starts the tying: rope and stage land three
// ticks later (tieKeli).
func (a *princeAli) tieKeli(player *game.Player) bool {
	if a.quest.GetStage(player) != princeAliStageGuardDrunk ||
		!princeAliHeld(player, ropeItemID, 1) || a.tying[player] {
		return false
	}
	a.tying[player] = true
	a.later(player, 3, func() {
		delete(a.tying, player)
		if a.quest.GetStage(player) != princeAliStageGuardDrunk ||
			!princeAliHeld(player, ropeItemID, 1) {
			return
		}
		player.Inventory().DeleteNumber(ropeItemID, 1)
		a.quest.SetStage(player, princeAliStageKeliTied)
	})
	return true
}

func princeAliIsFurnace(definition plugins.ObjectDefinition) bool {
	return definition != nil &&
		strings.Contains(strings.ToLower(definition.Name()), "furnace")
}

// createKey plays the furnace animation, then the key
// and 2 Crafting XP a tick later; no prompt or message
// (createKey, rev 242 capture).
func (a *princeAli) createKey(player *game.Player) {
	player.PerformAnimation(princeAliFurnaceAnim, 0)
	a.later(player, 1, func() {
		if !princeAliHeld(player, keyPrintItemID, 1) ||
			!princeAliHeld(player, bronzeBarItemID, 1) {
			return
		}
		player.Inventory().DeleteNumber(keyPrintItemID, 1)
		player.Inventory().DeleteNumber(bronzeBarItemID, 1)
		player.Inventory().Adds(bronzeKeyItemID, 1)
		player.Skills().AddExperiences(game.SkillCrafting, 2)
	})
}

// makeKey is key print on a furnace (makeKey).
func (a *princeAli) makeKey(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != keyPrintItemID {
		return false
	}
	var definition plugins.ObjectDefinition
	if manager := a.api.GetObjectManager(); manager != nil {
		definition = manager.Definition(event.ObjectID, event.Player)
	}
	if !princeAliIsFurnace(definition) {
		return false
	}
	if !princeAliHeld(event.Player, keyPrintItemID, 1) ||
		a.quest.GetStage(event.Player) < princeAliStageOsman {
		return false
	}
	event.Handled = true
	if !princeAliHeld(event.Player, bronzeBarItemID, 1) {
		event.Player.SendMessage("You need a bronze bar to make the key.")
		return true
	}
	a.createKey(event.Player)
	return true
}

// makeKeyOnSmelt claims Smelt with the print and bar
// before the smelting menu, while the key is still
// needed (makeKeyOnSmelt).
func (a *princeAli) makeKeyOnSmelt(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	// The object packet lowercases the option ("smelt").
	if strings.ToLower(event.Option) != "smelt" ||
		!princeAliIsFurnace(event.Definition) {
		return
	}
	player := event.Player
	stage := a.quest.GetStage(player)
	if stage < princeAliStageOsman || stage >= princeAliStageSaved {
		return
	}
	if !princeAliHeld(player, keyPrintItemID, 1) ||
		!princeAliHeld(player, bronzeBarItemID, 1) {
		return
	}
	event.Handled = true
	a.createKey(player)
}

// sendLocAdd / sendLocDel send one loc frame to the
// player (PacketSender.sendObject/sendObjectRemoval, the
// construction precedent).
func princeAliSendPacket(p *game.Player, packet []byte) {
	if p == nil || p.Session == nil || len(packet) == 0 {
		return
	}
	if sender, ok := p.Session.(interface{ SendPacket([]byte) }); ok {
		sender.SendPacket(packet)
	}
}

// openCell swings the prison gate for the player and
// steps them through (openCell).
func (a *princeAli) openCell(player *game.Player, objectID int) bool {
	if objectID != prisonGateObjectID {
		return false
	}
	at := player.Location()
	if at.Z != 0 || absInt(at.X-princeAliCellTile.X) > 2 ||
		absInt(at.Y-princeAliCellTile.Y) > 2 {
		return true
	}
	if a.quest.GetStage(player) < princeAliStageKeliTied ||
		!princeAliHeld(player, bronzeKeyItemID, 1) {
		player.SendMessage("The gate is locked.")
		return true
	}
	openLoc := game.Location{X: 3123, Y: 3244, Z: 0}
	princeAliSendPacket(player, protocol.EncodeLocDel(
		princeAliCellTile.X, princeAliCellTile.Y, 0, 0, 1))
	princeAliSendPacket(player, protocol.EncodeLocAddChange(
		prisonGateOpenObjectID, openLoc.X, openLoc.Y, 0, 0, 2))
	destY := 3244
	if at.Y >= 3244 {
		destY = 3243
	}
	game.MovePlayerTo(player, game.Location{X: 3123, Y: destY, Z: 0})
	a.later(player, 2, func() {
		princeAliSendPacket(player, protocol.EncodeLocDel(openLoc.X, openLoc.Y, 0, 0, 2))
		princeAliSendPacket(player, protocol.EncodeLocAddChange(
			prisonGateObjectID, princeAliCellTile.X, princeAliCellTile.Y, 0, 0, 1))
	})
	return true
}

func (a *princeAli) openCellObject(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return a.openCell(event.Player, event.ObjectID)
}

func (a *princeAli) useKeyOnCell(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ItemID != bronzeKeyItemID {
		return
	}
	if a.openCell(event.Player, event.ObjectID) {
		event.Handled = true
	}
}

// onReward pays the completion reward: Hassan takes the
// bronze key in the same update as the payment, so a
// full bag's freed slot takes the coins (reward); the
// 500 Smithing + 500 Crafting XP are held back for a
// completion not played through (grantCompletionXp).
func (a *princeAli) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if princeAliHeld(p, bronzeKeyItemID, 1) {
		p.Inventory().DeleteNumber(bronzeKeyItemID, 1)
	}
	giveReward(p, coinsItemID, princeAliCoinReward)
	if !opts.experience() {
		return
	}
	p.Skills().AddExperiences(game.SkillSmithing, 500)
	p.Skills().AddExperiences(game.SkillCrafting, 500)
}

// registerPrinceAliRescue registers Prince Ali Rescue
// and its hooks (registerPrinceAliRescueQuest).
func registerPrinceAliRescue(rt *runtime, api *plugins.Api) *princeAli {
	scrollItem := coinsItemID
	a := &princeAli{
		rt: rt, api: api,
		accepted:     make(map[*game.Player]bool),
		pastePending: make(map[*game.Player]bool),
		tying:        make(map[*game.Player]bool),
		escaping:     make(map[*game.Player]bool),
	}
	rt.princeAli = a
	a.quest = rt.registerQuest(api, QuestDef{
		Key:  "prince_ali_rescue",
		Name: "Prince Ali Rescue",
		// The key-made/claimed stages read as spoken-to-
		// Osman on the wire (varpValue).
		VarpID:  princeAliVarp,
		HasVarp: true,
		VarpValue: func(stage int, p *game.Player) int {
			if stage == princeAliStageKeyMade || stage == princeAliStageKeyClaimed {
				return princeAliStageOsman
			}
			return stage
		},
		StartedValue:    intPtr(princeAliStageStarted),
		CompletionValue: intPtr(princeAliStageComplete),
		QuestPoints:     3,
		XPRewards: []XPReward{
			{SkillID: game.SkillSmithing, Amount: 500, Label: "Smithing"},
			{SkillID: game.SkillCrafting, Amount: 500, Label: "Crafting"},
		},
		ScrollItemID:    &scrollItem,
		RewardItemLabel: "700 Coins",
		OtherRewards:    []string{"Free passage through the Al Kharid gate"},
		BuildJournal:    a.journal,
		OnReward:        a.onReward,
	})
	api.OnNpcDialogueVariant(a.selectVariant)
	api.OnNpcDialogueCondition(a.answerCondition)
	api.OnCustomEvent("npc-dialogue:menu", a.menuWarning)
	api.OnCustomEvent("npc-dialogue:hook", a.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", a.handleLine)
	api.OnCustomEvent("npc-dialogue:action", a.handleAction)
	api.OnItemOnItem(a.handleItemOnItem, nil)
	api.OnItemOnNpc(a.handleItemOnNpc, nil)
	noted := false
	api.OnItemOnObjectNamed("Key print", "Furnace", a.makeKey,
		&plugins.ItemUseFilter{Noted: &noted})
	api.OnBeforeObjectInteraction(a.makeKeyOnSmelt)
	api.OnItemOnObject(a.useKeyOnCell, nil)
	api.OnObjectInteractionNamed("Prison Gate", map[string]plugins.ObjectInteractionHandler{
		"Open": a.openCellObject,
	})
	return a
}
