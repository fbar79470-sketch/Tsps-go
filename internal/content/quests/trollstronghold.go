package quests

import (
	"math/rand"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Troll Stronghold (TrollStronghold.Quest.js, 932
// lines). Words come from the "Troll Stronghold"
// transcript page; this file supplies the variant
// selector for Denulth, Tenzing, Dunstan, Eadgar, Godric,
// Dad, Twig and Berry, the start hook, the
// prose-condition answers, the prison-key drops and the
// prison break that completes the quest.
//
// Stages (varp 317): 10 started, 20 Dad killed, 30
// prison key looted, 40 both cell keys, 45 Godric and
// Eadgar freed (wire varp 40), 50 complete.
//
// Requires Death Plateau. The rock climbs and stile are
// the shared Agility shortcuts; the arena gates and the
// prison door are Doors pass-through gates that this
// plugin guards. Walking into the arena (or talking to
// Dad) plays his challenge; he surrenders instead of
// dying ("Stop! You win."), which advances the stage, and
// only the transcript's "Prepare to die!" kills him,
// turning the spectators on the player. Dad's arena menu
// has a missing first option in the dump ("Why are you
// called Dad?"), so it is replayed with that text
// patched in. A Troll general's drop table carries the
// prison key; this plugin only says whether the killer
// may have one. Twig and Berry can be pickpocketed (30
// Thieving) through their transcript variants or killed
// for the keys; the cell doors unlock with Cell key 1
// (Godric) and Cell key 2 (Eadgar), swing open for a
// moment and lock again, so every player frees their own
// prisoners. The prison's Exit and the Secret Door
// outside are the back way in and out.
//
// The guard pickpocket table (data/
// troll-stronghold-pickpocket.json upstream) is
// transcribed below, not imported.

const (
	tsPage      = "Troll Stronghold"
	tsVarp      = 317
	tsStartHook = "quest:troll-stronghold:start"

	tsStageStarted    = 10
	tsStageDadKilled  = 20
	tsStagePrisonKey  = 30
	tsStageCellKeys   = 40
	tsStageFreed      = 45
	tsStageComplete   = 50
	tsAgilityXP       = 2000
	tsStartAgility    = 15
	tsGuardThieving   = 30
	tsLawTalismanPrc  = 1000
	tsTenzingNPC      = 4094
	tsDunstanNPC      = 4105
	tsEadgarNPC       = 4118
	tsGodricNPC       = 4119
	tsDadNPC          = 4130
	tsTwigAwakeNPC    = 4131
	tsBerryAwakeNPC   = 4132
	tsTwigAsleepNPC   = 4133
	tsBerryAsleepNPC  = 4134
	tsPrisonKeyItem   = 3135
	tsCellKey1Item    = 3136
	tsCellKey2Item    = 3137
	tsClimbingItem    = 3105
	tsSpikedItem      = 3107
	tsCoinsItem       = 995
	tsLawTalismanItem = 1458

	// Godric's locked cell door (3767) takes Cell key 1,
	// Eadgar's (3765) Cell key 2. Unlocking swings the
	// door's nameless open leaf (closed id + 1) into the
	// cell tile west, and it locks again a moment later.
	tsCellDoorGodricObj = 3767
	tsCellDoorEadgarObj = 3765
	tsCellDoorOpenTicks = 2

	tsCaveEntranceObj   = 3757
	tsCaveExitObj       = 3758
	tsStrongholdObj     = 3771
	tsPrisonDoorObj     = 3780
	tsPrisonExitObj     = 3761
	tsSecretDoorObj     = 3762
	tsArenaEntranceX    = 2897
	tsArenaExitY        = 3629
	tsChallengeDelay    = 2
	tsArenaSearchRadius = 24
	// Capture 740 tick 1471: the unlock sound plays
	// with the door's own (Doors sends that one).
	tsPrisonUnlockSound = 1631

	tsGodricFreedAttr = "troll-stronghold:godric-freed"
	tsEadgarFreedAttr = "troll-stronghold:eadgar-freed"
	tsPrisonDoorAttr  = "troll-stronghold:prison-door-unlocked"

	tsTwigKeyVariant   = "entering-the-prison-retrieving-the-keys-from-twig"
	tsBerryKeyVariant  = "entering-the-prison-retrieving-the-keys-from-berry"
	tsFreeingVariant   = "entering-the-prison-freeing-eadgar-and-godric"
	tsDadArenaVariant  = "getting-started-entering-dad-s-arena"
	tsDadDefeatedVar   = "getting-started-after-dad-has-been-defeated"
	tsDadMissingOption = "Why are you called Dad?"
	tsDadBlocksExit    = "No human pass through arena without defeating Dad!"
	tsDadRefightMsg    = "You don't need to fight him again."
	tsDadWontTalkMsg   = "He doesn't seem interested in talking right now."
	// "I accept your challenge!" and "I'm not done yet!
	// Prepare to die!"
	tsDadAcceptStep    = "AL-4op"
	tsDadFatalStep     = "yw_WWY"
	tsBuyTalismanStep  = "JpNnpQ"
	tsCompleteStep     = "GT_EpY"
	tsGiveTwigKeyStep  = "UsQIS6"
	tsGiveBerryKeyStep = "kUE-LP"
)

// tsGuardSuccessOutOf256 is the transcribed pickpocket
// success table: integer Thieving levels 30..81, out of
// 256 (Wiki Twig/Berry success charts; above that
// guaranteed endpoint 100% is kept, modifiers are not
// established upstream).
var tsGuardSuccessOutOf256 = []int{
	132, 134, 137, 139, 142, 144, 147, 149, 152, 154, 157, 159, 161,
	164, 166, 169, 171, 174, 176, 179, 181, 183, 186, 188, 191, 193,
	196, 198, 201, 203, 205, 208, 210, 213, 215, 218, 220, 223, 225,
	228, 230, 232, 235, 237, 240, 242, 245, 247, 250, 252, 254, 256,
}

var (
	tsDenulthNPCs = map[int]bool{4083: true, 8050: true}
	tsTwigNPCs    = map[int]bool{tsTwigAwakeNPC: true, tsTwigAsleepNPC: true}
	tsBerryNPCs   = map[int]bool{tsBerryAwakeNPC: true, tsBerryAsleepNPC: true}
	tsGeneralNPCs = map[int]bool{4120: true, 4121: true, 4122: true}
	// Inside the arena's walls, where Dad and his
	// spectators stand (the arena's multi-combat zone).
	tsArenaBounds   = game.NewBoundary(2896, 2927, 3595, 3630, 0)
	tsSpectatorNPCs = map[int]bool{
		4123: true, 4124: true, 4125: true, 4126: true,
		4127: true, 4128: true, 4129: true,
	}
	tsArenaEntrances  = map[int]bool{3782: true, 3783: true}
	tsArenaExits      = map[int]bool{3785: true, 3786: true}
	tsStrongholdExits = map[int]bool{3772: true, 3773: true, 3774: true}
	tsCellDoorLeaves  = map[int]int{
		tsCellDoorGodricObj: 3768, tsCellDoorEadgarObj: 3766,
	}
	// Cache-map tiles: the entrance emerges on the top
	// floor beside the exits; the cave tunnel's south
	// and north mouths both surface beside the arena
	// path.
	tsStrongholdInterior = game.Location{X: 2836, Y: 10090, Z: 2}
	tsStrongholdSurface  = game.Location{X: 2841, Y: 3690, Z: 0}
	tsCaveSouthInterior  = game.Location{X: 2907, Y: 10035, Z: 0}
	tsCaveSouthSurface   = game.Location{X: 2904, Y: 3643, Z: 0}
	tsCaveNorthInterior  = game.Location{X: 2907, Y: 10019, Z: 0}
	tsCaveNorthSurface   = game.Location{X: 2908, Y: 3654, Z: 0}
	// The prison's south Exit (2823,10048) and the
	// Secret Door (2827,3647) in the mountain pass: the
	// tiles in front of each (cache map, no capture).
	tsPrisonExitInterior = game.Location{X: 2824, Y: 10050, Z: 0}
	tsSecretDoorSurface  = game.Location{X: 2827, Y: 3646, Z: 0}
	// The prison's cells and corridor, where Godric and
	// Eadgar are held.
	tsPrisonCells = game.NewBoundary(2820, 2840, 10070, 10095, 0)
	// Rsprox 740/741 (after the quest): the prisoners'
	// Talk-to from inside their cells.
	tsPrisonerLines = map[int]struct{ speaker, text string }{
		tsGodricNPC: {"Godric", "Don't worry about me, I'll be out again soon enough."},
		tsEadgarNPC: {"Eadgar", "Don't worry about me, I'll be out in a jiffy. Talk to me at my home."},
	}
)

// tsGuardOutcomeIDs select the pickpocket result
// locally: generic condition hooks can answer these
// prose conditions for other quests before this quest
// sees its own attempt.
type tsGuardOutcomeIDs struct{ success, failure, message string }

var (
	tsTwigOutcomes  = tsGuardOutcomeIDs{"Qio_9h", "2LzxsX", "UsQIS6"}
	tsBerryOutcomes = tsGuardOutcomeIDs{"XCkq4i", "IJvVTc", "kUE-LP"}
)

type tsGuardAttempt struct {
	npc         *game.NPC
	npcID       int
	keyID       int
	awakeID     int
	success     bool
	stage       int
	failureStep *definition.DialogueStep
}

type trollStronghold struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	guardAttempts map[*game.Player]*tsGuardAttempt
	// dadExecutions: Dads being killed after surrendering
	// ("Prepare to die!"), whose death goes ahead.
	dadExecutions map[*game.NPC]bool
	// roll256 is the pickpocket roll (tests pin it).
	roll256 func() float64
}

func (q *trollStronghold) stage(p *game.Player) int {
	return q.quest.GetStage(p)
}
func (q *trollStronghold) godricFreed(p *game.Player) bool {
	return p83AttrBool(p, tsGodricFreedAttr)
}
func (q *trollStronghold) eadgarFreed(p *game.Player) bool {
	return p83AttrBool(p, tsEadgarFreedAttr)
}
func (q *trollStronghold) prisonDoorUnlocked(p *game.Player) bool {
	return p83AttrBool(p, tsPrisonDoorAttr)
}
func tsHasBothCellKeys(p *game.Player) bool {
	return p83Held(p, tsCellKey1Item, 1) && p83Held(p, tsCellKey2Item, 1)
}

// syncFreedHelperState sends the Eadgar-freed helper
// varbit (0 upstream).
func (q *trollStronghold) syncFreedHelperState(p *game.Player) {
	if sender := p83SenderOf(p); sender != nil {
		value := 0
		if q.eadgarFreed(p) {
			value = 1
		}
		sender.SendVarbit(0, value)
	}
}

func (q *trollStronghold) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= tsStageComplete:
		return []string{
			"<str>I entered the Troll Stronghold.</str>",
			"<str>I rescued Godric from the troll prison.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= tsStageFreed:
		return []string{
			"I have freed <col=800000>Godric</col> and <col=800000>Eadgar</col>.",
			"I should return to <col=800000>Dunstan</col>.",
		}
	case stage >= tsStageCellKeys:
		return []string{
			"I have both cell keys.",
			"I should unlock <col=800000>Godric's</col> and <col=800000>Eadgar's</col> cells.",
		}
	case stage >= tsStagePrisonKey:
		return []string{
			"I defeated a Troll General and found the prison key.",
			"I need the two cell keys carried by <col=800000>Twig and Berry</col>.",
		}
	case stage >= tsStageDadKilled:
		return []string{
			"I defeated Dad and may enter the stronghold.",
			"I should defeat a <col=800000>Troll General</col> for the prison key.",
		}
	case stage >= tsStageStarted:
		return []string{
			"Dunstan's son Godric is held in the Troll Stronghold.",
			"I must climb the mountain and defeat <col=800000>Dad</col>.",
		}
	default:
		return []string{"I can start this quest by talking to <col=800000>Denulth</col> in <col=800000>Burthorpe</col>."}
	}
}

// addCellKey: pockets hold one key each; once both cell
// keys are held, the stage moves on.
func (q *trollStronghold) addCellKey(p *game.Player, itemID int) {
	// Only the pickpocket path stops at completion
	// (Wiki, Twig and Berry: "Only during Troll
	// Stronghold" is on the Pickpocketing rows; their
	// kill drops are a plain 100% cell key), so a kill
	// after the quest still drops it.
	if q.stage(p) < tsStagePrisonKey {
		return
	}
	if !p83Held(p, itemID, 1) {
		inventory := p.Inventory()
		before := inventory.GetAmount(itemID)
		inventory.Adds(itemID, 1)
		if inventory.GetAmount(itemID) <= before {
			inventory.Full()
			return
		}
	}
	if q.stage(p) >= tsStageCellKeys {
		return
	}
	if tsHasBothCellKeys(p) {
		q.quest.SetStage(p, tsStageCellKeys)
	}
}

// updateFreedStage: after a key/door interaction, stage
// 45 once both prisoners have been freed.
func (q *trollStronghold) updateFreedStage(p *game.Player) {
	q.syncFreedHelperState(p)
	if q.stage(p) >= tsStageFreed {
		return
	}
	if q.godricFreed(p) && q.eadgarFreed(p) {
		q.quest.SetStage(p, tsStageFreed)
	}
}

// ---- pickpocketing Twig and Berry ----

func (q *trollStronghold) guardAttemptMatches(attempt *tsGuardAttempt, p *game.Player, npc *game.NPC, npcID int) bool {
	return attempt != nil && attempt.npc == npc && attempt.npcID == npcID &&
		p.IsRegistered() && npc.IsRegistered() && npc.ID == npcID &&
		p.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
		npc.CurrentHitpoints() > 0 &&
		q.stage(p) >= attempt.stage &&
		p.Skills().CurrentLevel(game.SkillThieving) >= tsGuardThieving &&
		p.Inventory().GetAmount(attempt.keyID) == 0 &&
		!p.Inventory().IsFull()
}

// selectGuardOutcome keeps the generated words but
// selects this attempt's already-rolled branch.
func tsSelectGuardOutcome(steps []definition.DialogueStep, attempt *tsGuardAttempt, ids tsGuardOutcomeIDs) []definition.DialogueStep {
	type foundEntry struct {
		step     *definition.DialogueStep
		siblings *[]definition.DialogueStep
	}
	found := map[string]*foundEntry{}
	var find func(list *[]definition.DialogueStep) bool
	find = func(list *[]definition.DialogueStep) bool {
		for i := range *list {
			step := &(*list)[i]
			if step.Type == "condition" &&
				(step.ID == ids.success || step.ID == ids.failure) {
				if _, ok := found[step.ID]; ok {
					return false
				}
				found[step.ID] = &foundEntry{step: step, siblings: list}
			}
			if step.Steps != nil && !find(&step.Steps) {
				return false
			}
		}
		return true
	}
	if !find(&steps) {
		return nil
	}
	successEntry, failureEntry := found[ids.success], found[ids.failure]
	if successEntry == nil || failureEntry == nil ||
		successEntry.siblings != failureEntry.siblings {
		return nil
	}
	succeeded, failed := successEntry.step, failureEntry.step
	if succeeded.Steps == nil || failed.Steps == nil {
		return nil
	}
	messages := 0
	for _, step := range succeeded.Steps {
		if step.Type == "message" && step.ID == ids.message {
			messages++
		}
	}
	if messages != 1 {
		return nil
	}
	var overhead []*definition.DialogueStep
	for i := range failed.Steps {
		if failed.Steps[i].Type == "line" &&
			failed.Steps[i].Presentation == "overhead" {
			overhead = append(overhead, &failed.Steps[i])
		}
	}
	if len(overhead) != 1 {
		return nil
	}
	attempt.failureStep = overhead[0]
	sameList := func(siblings *[]definition.DialogueStep, list []definition.DialogueStep) bool {
		return len(*siblings) == len(list) && len(list) > 0 &&
			&(*siblings)[0] == &list[0]
	}
	var selectSteps func(list []definition.DialogueStep) []definition.DialogueStep
	selectSteps = func(list []definition.DialogueStep) []definition.DialogueStep {
		var out []definition.DialogueStep
		for i := range list {
			step := list[i]
			switch {
			case step.Type == "condition" && step.ID == ids.success &&
				sameList(successEntry.siblings, list):
				if attempt.success {
					out = append(out, step.Steps...)
				}
			case step.Type == "condition" && step.ID == ids.failure &&
				sameList(failureEntry.siblings, list):
				if !attempt.success {
					out = append(out, step.Steps...)
				}
			case step.Steps != nil:
				copy := step
				copy.Steps = selectSteps(step.Steps)
				out = append(out, copy)
			default:
				out = append(out, step)
			}
		}
		return out
	}
	return selectSteps(steps)
}

// wakePickpocketGuard wakes only when this attempt's
// own failure line is actually reached. Go steps are
// values, so the line is matched by id/text/presentation
// where upstream matches object identity.
func (q *trollStronghold) wakePickpocketGuard(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	attempt := q.guardAttempts[p]
	if attempt == nil || attempt.success || attempt.failureStep == nil {
		return
	}
	failure := attempt.failureStep
	if event.Step.ID != failure.ID || event.Step.Text != failure.Text ||
		event.Step.Presentation != failure.Presentation {
		return
	}
	previousBefore := event.Before
	event.Before = func() {
		manager := p.GetDialogueManager()
		current := manager.GetCurrent()
		if previousBefore != nil {
			previousBefore()
		}
		if current != nil && manager.GetCurrent() != current {
			return
		}
		if q.guardAttempts[p] != attempt ||
			!q.guardAttemptMatches(attempt, p, event.NPC, event.NPCID) {
			if current != nil && manager.GetCurrent() == current {
				manager.Reset()
			}
			return
		}
		delete(q.guardAttempts, p)
		event.NPC.SetNpcTransformationID(attempt.awakeID)
		event.NPC.GetCombat().Attack(&p.Mobile)
	}
}

// findNothing: rsprox 233/00740.txt:14465-14472 (after
// the quest): "You attempt to pick the guard's pocket."
// on the click, then human_pickpocket (881) and "You
// pick the guard's pocket but find nothing." a tick
// later.
func (q *trollStronghold) findNothing(p *game.Player) {
	p.SendMessage("You attempt to pick the guard's pocket.")
	scheduleLater(q.rt, 1, func() {
		seq, _ := q.rt.gamevalID("seq", "human_pickpocket")
		p.PerformAnimation(seq, 0)
		p.SendMessage("You pick the guard's pocket but find nothing.")
	})
}

// pickpocketGuard: Wiki 30 Thieving; the first
// successful pocket holds the key.
func (q *trollStronghold) pickpocketGuard(event *plugins.NpcInteractionEvent, keyID int, variant string, asleepID, awakeID int, outcomeIDs tsGuardOutcomeIDs) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	delete(q.guardAttempts, p)
	stage := q.stage(p)
	if stage < tsStagePrisonKey || stage >= tsStageComplete {
		q.findNothing(p)
		return true
	}
	if p.Skills().CurrentLevel(game.SkillThieving) < tsGuardThieving {
		p.SendMessage("You need a Thieving level of at least 30 to do this.")
		return true
	}
	if p83Held(p, keyID, 1) {
		q.findNothing(p)
		return true
	}
	if p.Inventory().IsFull() {
		p.Inventory().Full()
		return true
	}
	npc := event.NPC
	if npc == nil || event.NpcID != asleepID || npc.ID != asleepID ||
		!npc.IsRegistered() {
		return true
	}
	level := p.Skills().CurrentLevel(game.SkillThieving)
	index := level - tsGuardThieving
	if index > len(tsGuardSuccessOutOf256)-1 {
		index = len(tsGuardSuccessOutOf256) - 1
	}
	success := q.roll256()*256 < float64(tsGuardSuccessOutOf256[index])
	attempt := &tsGuardAttempt{
		npc: npc, npcID: event.NpcID, keyID: keyID, awakeID: awakeID,
		success: success, stage: tsStagePrisonKey,
	}
	q.guardAttempts[p] = attempt
	if !q.rt.startTranscriptSelect(p, event.NpcID, tsPage, variant, npc,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			return tsSelectGuardOutcome(steps, attempt, outcomeIDs)
		}) {
		delete(q.guardAttempts, p)
	}
	return true
}

func (q *trollStronghold) pickpocketTwig(event *plugins.NpcInteractionEvent) bool {
	return q.pickpocketGuard(event, tsCellKey1Item, tsTwigKeyVariant,
		tsTwigAsleepNPC, tsTwigAwakeNPC, tsTwigOutcomes)
}

func (q *trollStronghold) pickpocketBerry(event *plugins.NpcInteractionEvent) bool {
	return q.pickpocketGuard(event, tsCellKey2Item, tsBerryKeyVariant,
		tsBerryAsleepNPC, tsBerryAwakeNPC, tsBerryOutcomes)
}

// ---- entrances, exits, cell doors ----

// enterCave: south mouth (arena side) and north mouth
// (Trollheim side) of the pass tunnel.
func (q *trollStronghold) enterCave(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ObjectID != tsCaveEntranceObj || event.Object == nil {
		return false
	}
	if event.Object.Location().Y <= 3648 {
		p83MoveTo(event.Player, tsCaveSouthInterior)
	} else {
		p83MoveTo(event.Player, tsCaveNorthInterior)
	}
	event.Handled = true
	return true
}

func (q *trollStronghold) exitCave(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ObjectID != tsCaveExitObj || event.Object == nil {
		return false
	}
	if event.Object.Location().Y < 10030 {
		p83MoveTo(event.Player, tsCaveNorthSurface)
	} else {
		p83MoveTo(event.Player, tsCaveSouthSurface)
	}
	event.Handled = true
	return true
}

func (q *trollStronghold) enterStronghold(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ObjectID != tsStrongholdObj {
		return false
	}
	p83MoveTo(event.Player, tsStrongholdInterior)
	event.Handled = true
	return true
}

func (q *trollStronghold) exitStronghold(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		!tsStrongholdExits[event.ObjectID] {
		return false
	}
	p83MoveTo(event.Player, tsStrongholdSurface)
	event.Handled = true
	return true
}

// unlockCellDoor: Cell Door "Unlock": key 1 for
// Godric's cell, key 2 for Eadgar's.
func (q *trollStronghold) unlockCellDoor(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	isGodric := event.ObjectID == tsCellDoorGodricObj
	isEadgar := event.ObjectID == tsCellDoorEadgarObj
	if !isGodric && !isEadgar {
		return false
	}
	keyID, otherKeyID := tsCellKey2Item, tsCellKey1Item
	alreadyFreed, npcID, prisoner := q.eadgarFreed(p), tsEadgarNPC, "Eadgar"
	freedAttr := tsEadgarFreedAttr
	if isGodric {
		keyID, otherKeyID = tsCellKey1Item, tsCellKey2Item
		alreadyFreed, npcID, prisoner = q.godricFreed(p), tsGodricNPC, "Godric"
		freedAttr = tsGodricFreedAttr
	}
	if alreadyFreed {
		p.SendMessage("You have no need to do this.")
		return true
	}
	if !p83Held(p, keyID, 1) {
		if p83Held(p, otherKeyID, 1) || p83Held(p, tsPrisonKeyItem, 1) {
			p.SendMessage("This key doesn't open this door.")
		} else {
			p.SendMessage("You need a key to unlock this door.")
		}
		return true
	}
	p.Inventory().DeleteNumber(keyID, 1)
	p.SetAttribute(freedAttr, true)
	q.syncFreedHelperState(p)
	if event.Object != nil {
		q.swingCellDoor(event.Object)
	}
	p.SendMessage("You unlock the cell and free " + prisoner + ".")
	q.updateFreedStage(p)
	q.rt.startTranscript(p, npcID, tsPage, tsFreeingVariant, nil)
	return true
}

// swingCellDoor swings a cell door into its cell and
// locks it again a moment later. The cell stays locked
// for everyone else, who free their own prisoners.
func (q *trollStronghold) swingCellDoor(object plugins.GameObject) {
	location := object.Location()
	var privateArea *game.PrivateArea
	if concrete, ok := object.(*game.GameObject); ok && concrete != nil {
		privateArea = concrete.PrivateArea()
	}
	closed := game.NewGameObject(object.ID(), location,
		object.Type(), object.Face(), privateArea)
	opened := game.NewGameObject(tsCellDoorLeaves[object.ID()],
		game.Location{X: location.X - 1, Y: location.Y, Z: location.Z},
		object.Type(), 1, privateArea)
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	manager.Deregister(closed, true)
	manager.Register(opened, true)
	scheduleLater(q.rt, tsCellDoorOpenTicks, func() {
		manager.Deregister(opened, true)
		manager.Register(closed, true)
	})
}

// unlockPrisonDoor: the prison key opens the prison
// door; once unlocked (or after the quest) it no longer
// needs one.
func (q *trollStronghold) unlockPrisonDoor(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ObjectID != tsPrisonDoorObj {
		return false
	}
	p := event.Player
	event.Handled = true
	firstUnlock := !q.prisonDoorUnlocked(p) && !q.quest.IsComplete(p)
	if firstUnlock && !p83Held(p, tsPrisonKeyItem, 1) {
		p.SendMessage("You need a key to unlock this door.")
		return true
	}
	if firstUnlock {
		p.SetAttribute(tsPrisonDoorAttr, true)
		p.SendMessage("You unlock the door.")
	}
	p83Sound(p, tsPrisonUnlockSound, 0)
	if event.Object != nil {
		q.api.EmitCustomEvent("door:open", &doors.DoorOpenEvent{
			Player: p, Object: event.Object,
		})
	}
	return true
}

// leavePrison: the prison's back exit leads out to the
// Secret Door in the pass.
func (q *trollStronghold) leavePrison(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ObjectID != tsPrisonExitObj {
		return false
	}
	p83MoveTo(event.Player, tsSecretDoorSurface)
	event.Handled = true
	return true
}

// enterSecretDoor: the Secret Door is the back way into
// the prison once the prisoners have been freed.
func (q *trollStronghold) enterSecretDoor(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ObjectID != tsSecretDoorObj {
		return false
	}
	event.Handled = true
	if q.stage(event.Player) < tsStageFreed {
		// No capture of the refusal; the Wiki only says
		// the way opens during the quest.
		event.Player.SendMessage("The door won't open.")
		return true
	}
	p83MoveTo(event.Player, tsPrisonExitInterior)
	return true
}

// talkToPrisoner: Godric and Eadgar talk from behind
// their cell doors; Eadgar at home keeps his own pages.
func (q *trollStronghold) talkToPrisoner(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	line, ok := tsPrisonerLines[event.NpcID]
	if !ok || !tsPrisonCells.Inside(event.NPC.Location()) {
		return false
	}
	// startDialogue with the single line (the speaker
	// name resolves to the prisoner's chathead).
	dialogue := game.NewNpcDialogue(0, event.NpcID, line.text)
	event.Player.GetDialogueManager().StartDialogues(
		game.NewDialogueChainBuilder().Add(dialogue))
	return true
}

// ---- Dad and the arena ----

// tsPatchEmptyOptionText: the dump's arena menu dropped
// the first option's text, which makes the multi-option
// prompt fail to send. Replay the variant with it
// restored.
func tsPatchEmptyOptionText(steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, len(steps))
	for i, step := range steps {
		copy := step
		if copy.Options != nil {
			options := make([]definition.DialogueOptionStep, len(copy.Options))
			for j, option := range copy.Options {
				options[j] = option
				if strings.TrimSpace(option.Text) == "" {
					options[j].Text = tsDadMissingOption
				}
			}
			copy.Options = options
		}
		if copy.Steps != nil {
			copy.Steps = tsPatchEmptyOptionText(copy.Steps)
		}
		out[i] = copy
	}
	return out
}

func (q *trollStronghold) dadDefeated(p *game.Player) bool {
	return q.stage(p) >= tsStageDadKilled
}

// tsNpcsNear mirrors World.getNpcsNear: registered,
// visible, no private area, Chebyshev radius.
func (q *trollStronghold) tsNpcsNear(location game.Location, radius int) []*game.NPC {
	if q.rt.npcsFunc == nil {
		return nil
	}
	var found []*game.NPC
	for _, npc := range q.rt.npcsFunc() {
		if npc == nil || !npc.IsRegistered() || !npc.Visible ||
			npc.PrivateArea() != nil {
			continue
		}
		at := npc.Location()
		if at.Z != location.Z {
			continue
		}
		if max(abs(at.X-location.X), abs(at.Y-location.Y)) <= radius {
			found = append(found, npc)
		}
	}
	return found
}

func (q *trollStronghold) findDad(location game.Location) *game.NPC {
	for _, npc := range q.tsNpcsNear(location, tsArenaSearchRadius) {
		if npc.ID == tsDadNPC && npc.CurrentHitpoints() > 0 {
			return npc
		}
	}
	return nil
}

func (q *trollStronghold) playDadChallenge(p *game.Player, dad *game.NPC) {
	q.rt.startTranscriptSelect(p, tsDadNPC, tsPage, tsDadArenaVariant,
		dad, tsPatchEmptyOptionText)
}

// talkToDad: before the fight, Dad's challenge; after
// his surrender he has nothing to say until the quest is
// done.
func (q *trollStronghold) talkToDad(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if q.quest.IsComplete(p) {
		return false // Dad's own post-quest page
	}
	if q.dadDefeated(p) {
		p.SendMessage(tsDadWontTalkMsg)
		return true
	}
	q.playDadChallenge(p, event.NPC)
	return true
}

// attackDad: Wiki: once Dad has been defeated he can no
// longer be attacked.
func (q *trollStronghold) attackDad(event *plugins.NpcAttackOptionEvent) {
	if event == nil || event.Player == nil ||
		event.NpcID != tsDadNPC || !q.dadDefeated(event.Player) {
		return
	}
	event.Player.SendMessage(tsDadRefightMsg)
	event.Handled = true
}

func (q *trollStronghold) refusesRefight(p *game.Player, npc *game.NPC) bool {
	return p != nil && npc != nil && npc.ID == tsDadNPC &&
		q.dadDefeated(p)
}

// guardArenaGate: Doors' arena gates ask before opening.
// Walking in sets off Dad's challenge; he won't let
// anyone out through the north gate who hasn't defeated
// him.
func (q *trollStronghold) guardArenaGate(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	p := request.Player
	if q.dadDefeated(p) {
		return
	}
	if tsArenaEntrances[request.ObjectID] &&
		p.Location().X < tsArenaEntranceX {
		scheduleLater(q.rt, tsChallengeDelay, func() {
			q.challengeEntrant(p)
		})
		return
	}
	if tsArenaExits[request.ObjectID] && p.Location().Y < tsArenaExitY {
		request.Handled = true
		dad := q.findDad(p.Location())
		if dad == nil {
			return
		}
		dad.ForceChat(tsDadBlocksExit)
		dad.GetCombat().Attack(&p.Mobile)
	}
}

func (q *trollStronghold) challengeEntrant(p *game.Player) {
	if !p.IsRegistered() || p.Location().X < tsArenaEntranceX {
		return
	}
	if dad := q.findDad(p.Location()); dad != nil {
		q.playDadChallenge(p, dad)
	}
}

// spareDad: Dad stops the fight just before he dies
// (Wiki: "Stop! You win."): he keeps his life, the fight
// ends and the player may pass. Only the transcript's
// "Prepare to die!" lets the killing blow through.
func (q *trollStronghold) spareDad(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil || event.NPC.ID != tsDadNPC {
		return
	}
	dad := event.NPC
	// The killing blow goes through once; a respawned
	// Dad surrenders again.
	if q.dadExecutions[dad] {
		delete(q.dadExecutions, dad)
		return
	}
	player := dad.GetCombat().GetKiller(false)
	if player == nil {
		return
	}
	event.PreventDeath = true
	dad.SetHitpoints(dad.Definition().Hitpoints())
	q.endDadFight(dad, player)
	// Hits still in flight this tick retaliate and pick
	// the fight up again; end it once more after them.
	scheduleLater(q.rt, 1, func() { q.endDadFight(dad, player) })
	if q.stage(player) >= tsStageStarted && !q.dadDefeated(player) {
		q.quest.SetStage(player, tsStageDadKilled)
	}
	q.rt.startTranscript(player, tsDadNPC, tsPage, tsDadDefeatedVar, dad)
}

func (q *trollStronghold) endDadFight(dad *game.NPC, p *game.Player) {
	dad.GetCombat().Reset()
	dad.GetCombat().ClearDamageMap()
	if p.GetCombat().Target() == &dad.Mobile {
		p.GetCombat().Reset()
	}
}

// deliverFatalBlow: killing Dad after he surrendered
// turns the arena's spectators on the player.
func (q *trollStronghold) deliverFatalBlow(p *game.Player) {
	dad := q.findDad(p.Location())
	if dad == nil {
		return
	}
	q.dadExecutions[dad] = true
	dad.SetHitpoints(0)
	for _, npc := range q.tsNpcsNear(p.Location(), tsArenaSearchRadius) {
		if tsSpectatorNPCs[npc.ID] && npc.CurrentHitpoints() > 0 {
			npc.GetCombat().Attack(&p.Mobile)
		}
	}
}

// dadAttacks: after the dialogue has closed: closing it
// ends Dad's talk, which would also drop a target set
// now.
func (q *trollStronghold) dadAttacks(p *game.Player) {
	scheduleLater(q.rt, 1, func() {
		if p.IsRegistered() {
			if dad := q.findDad(p.Location()); dad != nil {
				dad.GetCombat().Attack(&p.Mobile)
			}
		}
	})
}

// ---- variants / conditions / start ----

// selectVariant: which transcript variant each speaker
// plays, by quest stage.
func (q *trollStronghold) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := q.stage(p)
	variant := plugins.DialogueVariant
	switch {
	case tsDenulthNPCs[ctx.NpcID]:
		switch {
		case stage == 0:
			// Also on the Death Plateau page.
			return plugins.DialogueVariantOnPage(tsPage,
				"getting-started-talking-to-denulth")
		case stage < tsStageStarted:
			return variant("getting-started-talking-to-denulth-after-starting-the-quest")
		case stage >= tsStageComplete:
			return plugins.DialogueVariantOnPage("Denulth",
				"standard-dialogue-after-completing-troll-stronghold")
		case stage < tsStageFreed:
			return variant("entering-the-prison-talking-to-denulth-again-before-freeing-the-prisoners")
		default:
			return variant("after-freeing-the-prisoners-talking-to-denulth")
		}
	case ctx.NpcID == tsTenzingNPC:
		return variant("getting-started-talking-to-tenzig")
	case ctx.NpcID == tsDunstanNPC:
		// Post-quest Dunstan's own page carries the
		// 1,000-coin Law talisman reclaim.
		switch {
		case stage >= tsStageComplete:
			return nil
		case stage >= tsStageFreed:
			return variant("after-freeing-the-prisoners-talking-to-dunstan")
		default:
			return variant("getting-started-talking-to-dunstan")
		}
	case ctx.NpcID == tsDadNPC:
		// Dad's Talk-to and the arena gate pick his
		// pages themselves.
		return nil
	case tsTwigNPCs[ctx.NpcID]:
		return variant(tsTwigKeyVariant)
	case tsBerryNPCs[ctx.NpcID]:
		return variant(tsBerryKeyVariant)
	}
	return nil
}

// answerCondition answers the page's prose conditions.
func (q *trollStronghold) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	has := func(itemID, amount int) bool { return p83Held(p, itemID, amount) }
	agility := p.Skills().CurrentLevel(game.SkillAgility)
	switch {
	case strings.Contains(value, "combat level is lower than 50"):
		return answer(p.Skills().CombatLevel() < 50)
	case strings.Contains(value, "less than five law talismans"):
		// Post-quest Dunstan's own page: the 1,000-coin
		// Law talisman reclaim.
		banked := 0
		for tab := 0; tab < p.BankCount(); tab++ {
			if bank := p.Bank(tab); bank != nil {
				banked += bank.GetAmount(tsLawTalismanItem)
			}
		}
		return answer(p.Inventory().GetAmount(tsLawTalismanItem)+banked < 5)
	case event.NpcID == tsDunstanNPC &&
		strings.Contains(value, "does not have enough coins"):
		return answer(!has(tsCoinsItem, tsLawTalismanPrc))
	case event.NpcID == tsDunstanNPC &&
		strings.Contains(value, "does not have enough inventory space"):
		return answer(p.Inventory().IsFull())
	case strings.Contains(value, "has 12 gp"):
		return answer(has(tsCoinsItem, 12))
	case strings.Contains(value, "does not have enough money"):
		return answer(!has(tsCoinsItem, 12))
	case strings.Contains(value, "does not have level 15 agility"):
		return answer(agility < 15)
	case strings.Contains(value, "does not have the climbing boots equipped"):
		return answer(agility >= 15 && !has(tsClimbingItem, 1) &&
			!has(tsSpikedItem, 1))
	case strings.Contains(value, "succeeds in climbing up the rocks"):
		return answer(agility >= 15)
	case strings.Contains(value, "slips whilst climbing up the rocks"):
		return answer(agility < 15)
	case strings.Contains(value, "attempts to attack dad again"):
		return answer(true)
	case strings.Contains(value, "attempts to talk to dad"):
		return answer(true)
	case strings.Contains(value, "chooses to pickpocket twig") ||
		strings.Contains(value, "chooses to pickpocket berry"):
		return answer(true)
	case strings.Contains(value, "succeeds in pickpocketing twig") ||
		strings.Contains(value, "succeeds in pickpocketing berry"):
		attempt := q.guardAttempts[p]
		return answer(q.guardAttemptMatches(attempt, p, event.NPC, event.NpcID) &&
			attempt.success)
	case strings.Contains(value, "fails to pickpocket twig") ||
		strings.Contains(value, "fails to pickpocket berry"):
		attempt := q.guardAttempts[p]
		return answer(q.guardAttemptMatches(attempt, p, event.NPC, event.NpcID) &&
			!attempt.success)
	case strings.Contains(value, "pickpockets twig again") ||
		strings.Contains(value, "pickpockets berry again"):
		return answer(false)
	case strings.Contains(value, "attempts to open the door without a key"):
		return answer(!has(tsPrisonKeyItem, 1) && !tsHasBothCellKeys(p) &&
			!q.godricFreed(p) && !q.eadgarFreed(p))
	case strings.Contains(value, "uses cell key 1 or 2 on either of the doors"):
		return answer(false) // wrong-key attempts are answered by the door itself
	case strings.Contains(value, "opens eadgar's cell with cell key 2"):
		return answer(event.NpcID == tsEadgarNPC && q.eadgarFreed(p))
	case strings.Contains(value, "opens godric's cell with cell key 1"):
		return answer(event.NpcID == tsGodricNPC && q.godricFreed(p))
	}
	return nil
}

func (q *trollStronghold) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !tsDenulthNPCs[event.NPCID] || event.Hook != tsStartHook {
		return
	}
	p := event.Player
	if q.stage(p) >= tsStageStarted {
		return
	}
	// Wiki: 15 Agility and Death Plateau.
	if p.Skills().MaxLevel(game.SkillAgility) < tsStartAgility {
		p.SendMessage("You need an Agility level of at least 15 to start this quest.")
		return
	}
	deathPlateau := q.rt.byKey["death_plateau"]
	if deathPlateau == nil || !deathPlateau.IsComplete(p) {
		p.SendMessage("You must complete Death Plateau to start this quest.")
		return
	}
	q.quest.SetStage(p, tsStageStarted)
}

// owesPrisonKey: Wiki (Troll general drops): the prison
// key drops "only before completion of the Troll
// Stronghold quest if the player doesn't have one".
// Once the prison door is unlocked it needs no key, so
// it is not needed either.
func (q *trollStronghold) owesPrisonKey(p *game.Player) bool {
	stage := q.stage(p)
	return stage >= tsStageDadKilled && stage < tsStageComplete &&
		!q.prisonDoorUnlocked(p) && !p83Held(p, tsPrisonKeyItem, 1)
}

// withholdPrisonKey: the general's table always lists
// the key; it stays off the floor for anyone not owed
// one.
func (q *trollStronghold) withholdPrisonKey(payload any) {
	event, ok := payload.(*npcdrops.KillContextEvent)
	if !ok || event == nil || !tsGeneralNPCs[event.NpcID] ||
		event.Context == nil {
		return
	}
	if event.Player == nil || !q.owesPrisonKey(event.Player) {
		if event.Context.HandledItemIDs == nil {
			event.Context.HandledItemIDs = map[int]bool{}
		}
		event.Context.HandledItemIDs[tsPrisonKeyItem] = true
	}
}

// handleNpcDeath: Dad's death opens the stronghold; a
// Troll General drops the prison key.
func (q *trollStronghold) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	killer := event.Killer
	stage := q.stage(killer)
	switch {
	case event.NpcID == tsDadNPC && stage >= tsStageStarted:
		if stage < tsStageDadKilled {
			q.quest.SetStage(killer, tsStageDadKilled)
		}
	case tsGeneralNPCs[event.NpcID] && stage >= tsStageDadKilled &&
		stage < tsStagePrisonKey:
		q.quest.SetStage(killer, tsStagePrisonKey)
	case tsTwigNPCs[event.NpcID] && stage >= tsStagePrisonKey:
		// QH supports killing Twig/Berry when the player
		// lacks 30 Thieving.
		q.addCellKey(killer, tsCellKey1Item)
	case tsBerryNPCs[event.NpcID] && stage >= tsStagePrisonKey:
		q.addCellKey(killer, tsCellKey2Item)
	}
}

func (q *trollStronghold) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.NPCID == tsDunstanNPC && event.StepID == tsBuyTalismanStep:
		if q.stage(p) < tsStageComplete {
			return
		}
		if !p83Held(p, tsCoinsItem, tsLawTalismanPrc) {
			return
		}
		if p.Inventory().IsFull() {
			p.Inventory().Full()
			return
		}
		inventory := p.Inventory()
		before := inventory.GetAmount(tsLawTalismanItem)
		inventory.Adds(tsLawTalismanItem, 1)
		if inventory.GetAmount(tsLawTalismanItem) <= before {
			inventory.Full()
			return
		}
		inventory.DeleteNumber(tsCoinsItem, tsLawTalismanPrc)
	case event.NPCID == tsDunstanNPC && event.StepID == tsCompleteStep:
		if q.stage(p) >= tsStageFreed && !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
	case event.NPCID == tsDadNPC && event.StepID == tsDadAcceptStep:
		q.dadAttacks(p)
	case event.NPCID == tsDadNPC && event.StepID == tsDadFatalStep:
		q.deliverFatalBlow(p)
	case event.StepID == tsGiveTwigKeyStep || event.StepID == tsGiveBerryKeyStep:
		attempt := q.guardAttempts[p]
		keyID := tsCellKey1Item
		if event.StepID == tsGiveBerryKeyStep {
			keyID = tsCellKey2Item
		}
		if !q.guardAttemptMatches(attempt, p, event.NPC, event.NPCID) ||
			!attempt.success || attempt.keyID != keyID {
			event.Handled, event.End = true, true
			return
		}
		delete(q.guardAttempts, p)
		q.addCellKey(p, keyID)
	}
}

func registerTrollStronghold(rt *runtime, api *plugins.Api) *trollStronghold {
	q := &trollStronghold{
		rt: rt, api: api,
		guardAttempts: make(map[*game.Player]*tsGuardAttempt),
		dadExecutions: make(map[*game.NPC]bool),
		roll256:       rand.Float64,
	}
	rt.trollStronghold = q
	q.quest = rt.registerQuest(api, QuestDef{
		Key:     "troll_stronghold",
		Name:    "Troll Stronghold",
		VarpID:  tsVarp,
		HasVarp: true,
		VarpValue: func(stage int, p *game.Player) int {
			if stage == tsStageFreed {
				return tsStageCellKeys
			}
			return stage
		},
		StartedValue:    intPtr(tsStageStarted),
		CompletionValue: intPtr(tsStageComplete),
		QuestPoints:     1,
		// The 3 November 2026 update's quest XP (Wiki:
		// Update:Quest Month Kick Off, TFA Tweaks &
		// More), paid on completion; held back for a
		// completion not played through (experience:
		// false).
		XPRewards: []XPReward{
			{SkillID: game.SkillAgility, Amount: tsAgilityXP, Label: "Agility"},
		},
		RewardItemID:    intPtr(tsLawTalismanItem),
		RewardItemLabel: "Law talisman",
		OtherRewards:    []string{"Access to the Troll Stronghold"},
		BuildJournal:    q.journal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			if opts.experience() {
				p.Skills().AddExperiences(game.SkillAgility, tsAgilityXP)
			}
		},
	})
	api.PersistAttribute(tsGodricFreedAttr, false)
	api.PersistAttribute(tsEadgarFreedAttr, false)
	api.PersistAttribute(tsPrisonDoorAttr, false)

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnNpcInteraction("Dad",
		map[string]plugins.NpcInteractionHandler{"Talk-to": q.talkToDad})
	api.OnNpcAttackOption(q.attackDad)
	// The troll arena keeps a player who has beaten Dad
	// from fighting him again by any route: a combat
	// spell cast on him is refused like the Attack
	// option, and the combat permission refuses whatever
	// else would start the fight. Dad's own attacks, and
	// the scripted killing blow, are untouched.
	arena := game.NewArea("Troll arena", []game.Boundary{tsArenaBounds})
	arena.CanCastOnNpcHook = func(p *game.Player, npc *game.NPC, spell any) *bool {
		if !q.refusesRefight(p, npc) {
			return nil
		}
		p.SendMessage(tsDadRefightMsg)
		deny := false
		return &deny
	}
	arena.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		player, _ := attacker.(*game.Player)
		npc, _ := target.(*game.NPC)
		if !q.refusesRefight(player, npc) {
			return nil
		}
		deny := false
		return &deny
	}
	api.RegisterArea(arena)
	api.OnNpcBeforeDeath(q.spareDad)
	api.OnNpcInteraction("Twig",
		map[string]plugins.NpcInteractionHandler{"Pickpocket": q.pickpocketTwig})
	api.OnNpcInteraction("Berry",
		map[string]plugins.NpcInteractionHandler{"Pickpocket": q.pickpocketBerry})
	api.OnNpcsInteraction([]string{"Godric", "Eadgar"},
		map[string]plugins.NpcInteractionHandler{"Talk-to": q.talkToPrisoner})
	api.OnObjectInteractionNamed("Cell Door",
		map[string]plugins.ObjectInteractionHandler{"Unlock": q.unlockCellDoor})
	api.OnObjectInteractionNamed("Cave Entrance",
		map[string]plugins.ObjectInteractionHandler{"Enter": q.enterCave})
	api.OnObjectInteractionNamed("Cave Exit",
		map[string]plugins.ObjectInteractionHandler{"Exit": q.exitCave})
	api.OnObjectInteractionNamed("Stronghold",
		map[string]plugins.ObjectInteractionHandler{"Enter": q.enterStronghold})
	api.OnObjectInteractionNamed("Exit",
		map[string]plugins.ObjectInteractionHandler{
			"Use": q.exitStronghold, "Leave": q.exitStronghold,
			"Open": q.leavePrison,
		})
	api.OnObjectInteractionNamed("Secret Door",
		map[string]plugins.ObjectInteractionHandler{"Open": q.enterSecretDoor})
	api.OnObjectInteractionNamed("Prison Door",
		map[string]plugins.ObjectInteractionHandler{"Unlock": q.unlockPrisonDoor})
	api.OnCustomEvent("door:toggle", q.guardArenaGate)
	api.OnCustomEvent("npc-drops:context", q.withholdPrisonKey)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", q.wakePickpocketGuard)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
			q.syncFreedHelperState(event.Player)
		}
	})
	return q
}
