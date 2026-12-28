// Temple of the Eye tests: registration, the start gate,
// amulet/tea hand-ins, the Abyss teleport, the energy
// puzzle, incantation hand-overs, the riddle, portal and
// temple stages, the full tutorial progress ladder with
// its XP, completion reward, journal, conditions and
// legacy migration. Registered directly on a fresh
// runtime (quests.go wiring is the coordinator's).
package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type toteHarness struct {
	rt     *runtime
	quest  *templeOfTheEye
	tasks  *game.TaskManager
	starts []*game.StartNamedRequest
}

func newToteHarness(t *testing.T) *toteHarness {
	t.Helper()
	h := &toteHarness{rt: newRuntime(), tasks: game.NewTaskManager()}
	h.rt.tasks = h.tasks
	questsPlugin := plugins.Plugin{
		Name: "ToteQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			for _, key := range []string{"enter_the_abyss", "one_small_favour"} {
				h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100)})
			}
			h.quest = registerTempleOfTheEye(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "TotePlayback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					h.starts = append(h.starts, req)
					req.Handled = true
				}
			})
		},
	}
	hub := plugins.NewHub([]plugins.Plugin{questsPlugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.SetTaskManager(h.tasks)
	hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		return npc
	})
	hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		return true
	})
	hub.Load()
	return h
}

func (h *toteHarness) ticks(n int) {
	for i := 1; i <= n; i++ {
		h.tasks.Process(int64(i))
	}
}

func toteVariant(q *templeOfTheEye, p *game.Player, npcID int) string {
	got := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if got == nil {
		return ""
	}
	if got.Page != totePage {
		return "wrong-page:" + got.Page
	}
	return got.Variant
}

func toteChoice(q *templeOfTheEye, p *game.Player, npcID int, option string) {
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: npcID, Option: option})
}

func toteAction(q *templeOfTheEye, p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID, Kind: "action"}
	q.handleAction(event)
	return event
}

func toteMessage(q *templeOfTheEye, p *game.Player, npcID int, stepID string) {
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: npcID, StepID: stepID, Kind: "message",
	})
}

func toteObject(q *templeOfTheEye, p *game.Player, objectID int, loc game.Location) *plugins.ObjectInteractionEvent {
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: objectID, ClickType: 1, Location: loc,
	}
	q.handleObject(event)
	return event
}

func toteStage(t *testing.T, q *templeOfTheEye, p *game.Player, want int) {
	t.Helper()
	if got := q.stageOf(p); got != want {
		t.Fatalf("stage = %d, want %d", got, want)
	}
}

func toteReadyPlayer(h *toteHarness, name string) *game.Player {
	p, _ := newTestPlayer(name)
	h.rt.questByKey("enter_the_abyss").SetStage(p, 100)
	p.Skills().SetCurrentLevel(game.SkillRunecrafting, 10, true)
	p.Skills().SetMaxLevel(game.SkillRunecrafting, 10)
	return p
}

func TestTempleOfTheEyeRegistration(t *testing.T) {
	h := newToteHarness(t)
	quest := h.rt.questByKey(toteKey)
	if quest == nil {
		t.Fatal("temple_of_the_eye not registered")
	}
	def := quest.Def()
	if def.StartedValue == nil || *def.StartedValue != toteStageStarted ||
		def.CompletionValue == nil || *def.CompletionValue != toteStageComplete ||
		def.QuestPoints != 1 || !def.HasVarbit || def.VarbitID != toteVBStage {
		t.Fatalf("def = %+v", def)
	}
}

func TestTempleOfTheEyeStartToIncantation(t *testing.T) {
	h := newToteHarness(t)
	q := h.quest
	p, session := newTestPlayer("totestart")

	// Gate: no Enter the Abyss, no Runecraft 10.
	if got := toteVariant(q, p, totePerstenAlkharid); got != "an-eye-for-a-favour-talking-to-wizard-persten" {
		t.Fatalf("persten 0 = %q", got)
	}
	toteChoice(q, p, totePerstenAlkharid, "Yes.")
	toteStage(t, q, p, 0)
	if !session.hasMessage("You need a Runecrafting level of 10 and must have completed Enter the Abyss to start this quest.") {
		t.Fatalf("gate message missing: %v", session.messages)
	}
	// Decline then accept once ready.
	toteChoice(q, p, totePerstenAlkharid, "No.")
	if got := toteVariant(q, p, totePerstenAlkharid); !strings.Contains(got, "after-declining") {
		t.Fatalf("declined variant = %q", got)
	}
	h.rt.questByKey("enter_the_abyss").SetStage(p, 100)
	p.Skills().SetCurrentLevel(game.SkillRunecrafting, 10, true)
	p.Skills().SetMaxLevel(game.SkillRunecrafting, 10)
	toteChoice(q, p, totePerstenAlkharid, "Who are you?")
	toteChoice(q, p, totePerstenAlkharid, "Yes.")
	toteStage(t, q, p, toteStageStarted)

	// Amulet hand-over moves to appraised; Mage appraises.
	toteMessage(q, p, totePerstenAlkharid, "MMRv1P")
	toteStage(t, q, p, toteStageAppraised)
	if !toteHeld(p, toteItemAmulet) {
		t.Fatal("amulet not given")
	}
	if got := toteVariant(q, p, 3229); got != "herbert-and-the-dark-mage-talking-to-the-mage-of-zamorak" {
		t.Fatalf("mage variant = %q", got)
	}
	toteMessage(q, p, 3229, "FJLAsS")
	toteStage(t, q, p, toteStageTeaGiven)

	// Tea from the seller; drinking needs the bucket too.
	if got := toteVariant(q, p, toteTeaSeller); got != "herbert-and-the-dark-mage-talking-to-the-tea-seller" {
		t.Fatalf("tea seller = %q", got)
	}
	toteMessage(q, p, toteTeaSeller, "QDRpz2")
	if !toteHeld(p, toteItemTea) {
		t.Fatal("tea not given")
	}
	toteMessage(q, p, 3229, "4t9kd_")
	toteStage(t, q, p, toteStageTeaGiven) // no bucket yet
	p.Inventory().Adds(toteItemBucketWater, 1)
	if got := toteVariant(q, p, 3229); !strings.Contains(got, "after-getting-the-tea") {
		t.Fatalf("mage with tea = %q", got)
	}
	toteMessage(q, p, 3229, "4t9kd_")
	toteStage(t, q, p, toteStageTeaDrunk)
	if toteHeld(p, toteItemTea) {
		t.Fatal("tea not consumed")
	}

	// One-time Abyss teleport.
	event := toteAction(q, p, 3229, "5SxUiq")
	if !event.Handled {
		t.Fatal("abyss teleport not handled")
	}
	toteStage(t, q, p, toteStageInAbyss)
	if p.Location() != toteAbyssCentre {
		t.Fatalf("location = %v, want abyss centre", p.Location())
	}

	// Dark Mage: bucket, spell, energy puzzle.
	if got := toteVariant(q, p, toteDarkMage); got != "herbert-and-the-dark-mage-talking-to-the-dark-mage" {
		t.Fatalf("dark mage = %q", got)
	}
	toteMessage(q, p, toteDarkMage, "BOdA6N")
	toteStage(t, q, p, toteStageDarkMage)
	if toteHeld(p, toteItemBucketWater) {
		t.Fatal("bucket not consumed")
	}
	toteMessage(q, p, toteDarkMage, "5f9QJZ")
	toteStage(t, q, p, toteStageEnergy)
	order := q.energyOrder(p)
	// Wrong touch resets the prefix.
	wrong := toteEnergySpots[(order[0]+1)%6]
	toteObject(q, p, wrong.id, game.Location{X: wrong.x, Y: wrong.y, Z: 0})
	if p81Attr(p, toteAttrEnergyProg) != 0 {
		t.Fatal("wrong touch did not reset")
	}
	for _, index := range order {
		spot := toteEnergySpots[index]
		ev := toteObject(q, p, spot.id, game.Location{X: spot.x, Y: spot.y, Z: 0})
		if !ev.Handled {
			t.Fatalf("energy %s not handled", spot.name)
		}
	}
	toteStage(t, q, p, toteStageEnergyDone)
	if got := toteVariant(q, p, toteDarkMage); got != "herbert-and-the-dark-mage-obtaining-the-incantation" {
		t.Fatalf("dark mage solved = %q", got)
	}
	toteMessage(q, p, toteDarkMage, "9mZfyI")
	toteStage(t, q, p, toteStageIncant)
	if !toteHeld(p, toteItemIncantation) {
		t.Fatal("incantation not given")
	}
}

func TestTempleOfTheEyeTowerAndRiddle(t *testing.T) {
	h := newToteHarness(t)
	q := h.quest
	p := toteReadyPlayer(h, "totetower")
	q.quest.SetStage(p, toteStageIncant)
	p.Inventory().Adds(toteItemAmulet, 1)
	p.Inventory().Adds(toteItemIncantation, 1)
	toteSetFlag(p, toteAttrAmuletGiven, true)
	toteSetFlag(p, toteAttrIncantGiven, true)

	// Persten copies, takes the amulet back, sends to tower.
	toteMessage(q, p, totePerstenAlkharid, "qOBPPr")
	toteStage(t, q, p, toteStageCopied)
	toteMessage(q, p, totePerstenAlkharid, "MZvnSC")
	toteStage(t, q, p, toteStageAmuletBack)
	if toteHeld(p, toteItemAmulet) {
		t.Fatal("amulet not returned")
	}
	toteMessage(q, p, totePerstenAlkharid, "7fimNu")
	toteStage(t, q, p, toteStageTower)
	event := toteAction(q, p, totePerstenAlkharid, "5mu1Ni")
	if !event.Handled || p.Location() != toteTowerEntrance {
		t.Fatalf("tower teleport handled %v loc %v", event.Handled, p.Location())
	}

	// Sedridor takes the incantation; brief lines advance.
	toteMessage(q, p, 11432, "anGHDo")
	toteStage(t, q, p, toteStageSedridor)
	if toteHeld(p, toteItemIncantation) {
		t.Fatal("incantation not handed in")
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: 11432,
		Text: "However, Traiborn has three new apprentices who could help. This might be a good learning opportunity for them. Speak to him while I inspect this incantation."})
	toteStage(t, q, p, toteStageTraiborn)
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: toteTraiborn,
		Text: "Right... I'll speak to the apprentices. Perhaps together we can figure this out."})
	toteStage(t, q, p, toteStageRiddle)

	// Three riddle cards; the third sighting moves to told.
	for _, npcID := range []int{toteFelixTower, toteTamaraTower, toteCordeliaTower} {
		if got := toteVariant(q, p, npcID); !strings.Contains(got, "after-speaking-to-traiborn") {
			t.Fatalf("apprentice %d = %q", npcID, got)
		}
	}
	toteStage(t, q, p, toteStageRiddleTold)
	if got := toteVariant(q, p, toteTraiborn); got != "help-from-some-wizards-talking-to-traiborn-after-seeing-all-three-riddles" {
		t.Fatalf("traiborn told = %q", got)
	}
	// Wrong answer does not advance; 11 plays the branch,
	// fireworks action solves the riddle.
	q.answerThingummywut(p, 7)
	toteStage(t, q, p, toteStageRiddleTold)
	q.answerThingummywut(p, toteThingummywut)
	event = toteAction(q, p, toteTraiborn, "PUnmxV")
	if !event.Handled {
		t.Fatal("fireworks not handled")
	}
	toteStage(t, q, p, toteStageRiddleDone)

	// Declining the incantation, then starting it.
	toteChoice(q, p, 11432, "Not yet.")
	toteStage(t, q, p, toteStageIncantRdy)
	event = toteAction(q, p, 11432, "DLPFdT")
	if !event.Handled {
		t.Fatal("incantation start not handled")
	}
	h.ticks(2)
	event = toteAction(q, p, totePerstenCutscene, "Dj2PaV")
	if !event.Handled || !toteFlag(p, toteAttrPortalOpen) {
		t.Fatal("portal did not open")
	}
	event = toteAction(q, p, totePerstenCutscene, "I_aoEy")
	if !event.Handled {
		t.Fatal("arrival not handled")
	}
	toteStage(t, q, p, toteStagePortalOpen)
	event = toteAction(q, p, totePerstenCutscene, "MKvLzs")
	if !event.Handled {
		t.Fatal("arrival end not handled")
	}
	toteStage(t, q, p, toteStageTemple)
}

func TestTempleOfTheEyeTutorialAndCompletion(t *testing.T) {
	h := newToteHarness(t)
	q := h.quest
	p := toteReadyPlayer(h, "totetutorial")
	q.quest.SetStage(p, toteStageTemple)

	// Explore: three apprentices, then Persten's vision.
	for _, npcID := range []int{toteFelixTemple, toteTamaraTemple, toteCordeliaTemple} {
		if got := toteVariant(q, p, npcID); !strings.HasPrefix(got, "enter-the-gate-talking-to-apprentice-") {
			t.Fatalf("temple apprentice %d = %q", npcID, got)
		}
	}
	toteStage(t, q, p, toteStageApprentice)
	if got := toteVariant(q, p, totePerstenTemple); !strings.Contains(got, "after-speaking-with-the-apprentices") {
		t.Fatalf("persten vision = %q", got)
	}
	toteAction(q, p, totePerstenTemple, "Wc3Ys0")
	toteStage(t, q, p, toteStageVision)
	// Vision line returns the player; rift actions follow.
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: totePerstenCutscene, Text: "[player name]?"})
	if p.Location() != toteVisionReturn {
		t.Fatalf("vision return loc = %v", p.Location())
	}
	toteAction(q, p, toteCordeliaCut, "9R5c1w")
	toteAction(q, p, toteCordeliaCut, "U01fby")
	event := toteAction(q, p, toteGuardianScene, "2OgBfc")
	if !event.Handled {
		t.Fatal("tutorial start not handled")
	}
	toteStage(t, q, p, toteStageGuardian)
	if q.tutorial(p) != toteTutStart {
		t.Fatalf("tutorial = %d", q.tutorial(p))
	}
	if !q.hasPickaxe(p) {
		t.Fatal("bronze pickaxe not handed over")
	}
	rcBefore := p.Skills().Experience(game.SkillRunecrafting)

	// Felix -> weak cell -> Tamara -> place the cell.
	if got := toteVariant(q, p, toteFelixTemple); got != "guardians-of-the-rift-talking-to-felix" {
		t.Fatalf("felix = %q", got)
	}
	if q.tutorial(p) != toteTutFelix {
		t.Fatalf("tutorial after felix = %d", q.tutorial(p))
	}
	toteObject(q, p, toteObjWeakCells, toteWeakCellsTile)
	if !toteHeld(p, toteItemWeakCell) {
		t.Fatal("weak cell not taken")
	}
	if got := toteVariant(q, p, toteTamaraTemple); got != "guardians-of-the-rift-talking-to-tamara" {
		t.Fatalf("tamara = %q", got)
	}
	toteObject(q, p, toteObjInactiveTile2, toteCellTile)
	if q.tutorial(p) != toteTutCell || toteHeld(p, toteItemWeakCell) {
		t.Fatalf("cell placed tutorial %d held %v", q.tutorial(p), toteHeld(p, toteItemWeakCell))
	}
	// Chisel, then both piles (5 ticks each).
	toteObject(q, p, toteObjWeakCells, toteWeakCellsTile) // another weak cell
	p.Inventory().Adds(toteItemChisel, 1)
	toteObject(q, p, toteObjPileElem, totePileElemTile)
	h.ticks(6)
	if q.tutorial(p) != toteTutPileOne {
		t.Fatalf("first pile tutorial = %d", q.tutorial(p))
	}
	toteObject(q, p, toteObjWeakCells, toteWeakCellsTile)
	toteObject(q, p, toteObjPileCat, totePileCatTile)
	h.ticks(6)
	if q.tutorial(p) != toteTutPiles {
		t.Fatalf("second pile tutorial = %d", q.tutorial(p))
	}

	// Mine five fragments, bench them into essence.
	toteObject(q, p, 43717, toteRemainsTile)
	h.ticks(40)
	if p.Inventory().GetAmount(toteItemFragments) < toteFragmentsRound {
		t.Fatalf("fragments = %d", p.Inventory().GetAmount(toteItemFragments))
	}
	toteObject(q, p, toteObjWorkbench, toteWorkbenchTile)
	h.ticks(10)
	if q.tutorial(p) != toteTutEssence || !toteHeld(p, toteItemEssence) {
		t.Fatalf("bench tutorial %d essence %v", q.tutorial(p), toteHeld(p, toteItemEssence))
	}

	// Tamara briefs the Mind Altar; uncharged cell; trip.
	if got := toteVariant(q, p, toteTamaraTemple); got != "guardians-of-the-rift-talking-to-tamara-after-making-guardian-essence" {
		t.Fatalf("tamara essence = %q", got)
	}
	toteObject(q, p, toteObjUnchargedCells, toteUnchargedTile)
	toteObject(q, p, toteObjMindOpen, toteMindGuardianLoc)
	if p.Location() != toteMindAltarTile {
		t.Fatalf("mind altar loc = %v", p.Location())
	}
	toteObject(q, p, toteObjAltarMind, toteMindAltarTile)
	if q.tutorial(p) != toteTutMindStones || !toteHeld(p, toteItemCatStone) ||
		!toteHeld(p, toteItemWeakCell) || !toteHeld(p, toteItemMindRune) {
		t.Fatalf("mind craft tutorial %d", q.tutorial(p))
	}
	toteObject(q, p, toteObjExitMind, toteMindAltarTile)
	if p.Location() != toteMindReturn {
		t.Fatalf("mind return loc = %v", p.Location())
	}
	// Recharge the barrier, power the Great Guardian.
	toteObject(q, p, toteObjWeakCellTile, toteCellTile)
	if q.tutorial(p) != toteTutRepowered {
		t.Fatalf("repowered tutorial = %d", q.tutorial(p))
	}
	power := &plugins.NpcInteractionEvent{Player: p, NpcID: toteGreatGuardian, ClickType: 1}
	if !q.powerUpGreatGuardian(power) {
		t.Fatal("first power-up refused")
	}
	h.ticks(2)
	if q.tutorial(p) != toteTutPoweredOne {
		t.Fatalf("powered one tutorial = %d", q.tutorial(p))
	}

	// Second essence round -> Water Altar -> talisman.
	toteObject(q, p, 43717, toteRemainsTile)
	h.ticks(40)
	toteObject(q, p, toteObjWorkbench, toteWorkbenchTile)
	h.ticks(10)
	toteObject(q, p, toteObjUnchargedCells, toteUnchargedTile)
	toteObject(q, p, toteObjWaterOpen, toteWaterGuardianLoc)
	toteObject(q, p, toteObjAltarWater, toteWaterAltarTile)
	if q.tutorial(p) != toteTutWaterStones || !toteHeld(p, toteItemTalisman) ||
		!toteHeld(p, toteItemMediumCell) {
		t.Fatalf("water craft tutorial %d talisman %v medium %v",
			q.tutorial(p), toteHeld(p, toteItemTalisman), toteHeld(p, toteItemMediumCell))
	}
	toteObject(q, p, toteObjExitWater, toteWaterAltarTile)
	power = &plugins.NpcInteractionEvent{Player: p, NpcID: toteGreatGuardian, ClickType: 1}
	if !q.powerUpGreatGuardian(power) {
		t.Fatal("second power-up refused")
	}
	h.ticks(2)
	if q.tutorial(p) != toteTutPoweredTwo {
		t.Fatalf("powered two tutorial = %d", q.tutorial(p))
	}

	// Medium guardian, talisman trip, medium cell, close.
	toteObject(q, p, toteObjPileElem, totePileElemTile)
	h.ticks(6)
	if q.tutorial(p) != toteTutMediumGuard {
		t.Fatalf("medium guardian tutorial = %d", q.tutorial(p))
	}
	toteMessage(q, p, toteTamaraTemple, "LUkI-K")
	if !toteHeld(p, toteItemTalisman) {
		t.Fatal("talisman not handed over")
	}
	toteObject(q, p, 43717, toteRemainsTile)
	h.ticks(40)
	toteObject(q, p, toteObjWorkbench, toteWorkbenchTile)
	h.ticks(10)
	toteObject(q, p, toteObjUnchargedCells, toteUnchargedTile)
	use := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: toteObjWaterClosed, ItemID: toteItemTalisman,
		Location: toteWaterGuardianLoc,
	}
	q.handleItemOnObject(use)
	if !use.Handled || p.Location() != toteWaterAltarTile {
		t.Fatalf("talisman trip handled %v loc %v", use.Handled, p.Location())
	}
	toteObject(q, p, toteObjAltarWater, toteWaterAltarTile)
	if q.tutorial(p) != toteTutWaterTwo || !toteHeld(p, toteItemMediumCell) {
		t.Fatalf("water two tutorial = %d", q.tutorial(p))
	}
	toteObject(q, p, toteObjExitWater, toteWaterAltarTile)
	toteObject(q, p, toteObjWeakCellTile, toteCellTile)
	if q.tutorial(p) != toteTutMediumCell {
		t.Fatalf("medium cell tutorial = %d", q.tutorial(p))
	}
	power = &plugins.NpcInteractionEvent{Player: p, NpcID: toteGreatGuardian, ClickType: 1}
	if !q.powerUpGreatGuardian(power) {
		t.Fatal("third power-up refused")
	}
	h.ticks(2)
	toteStage(t, q, p, toteStageClosed)
	// In-quest Runecraft XP: 30+30+30 placed/assembled,
	// 230+250 altars, 750+750+1650 power-ups, 100 medium
	// guardian, 110 strengthened barrier = 4210.
	if got := p.Skills().Experience(game.SkillRunecrafting) - rcBefore; got != 4210 {
		t.Fatalf("in-quest runecraft xp = %d, want 4210", got)
	}

	// Closing scene back to the tower, then completion.
	toteAction(q, p, toteGuardianScene, "wd6dSZ")
	toteStage(t, q, p, toteStageFinal)
	event = toteAction(q, p, 11432, "9-Wilv")
	if !event.Handled || !event.End {
		t.Fatal("completion action not handled")
	}
	toteStage(t, q, p, toteStageComplete)
	if !toteHeld(p, toteItemMediumPouch) {
		t.Fatal("medium pouch not granted")
	}
	for _, id := range toteTutorialItems {
		if toteHeld(p, id) {
			t.Fatalf("tutorial item %d kept", id)
		}
	}
	if got := toteVariant(q, p, 3229); got != "post-quest-dialogue-mage-of-zamorak" {
		t.Fatalf("mage post-quest = %q", got)
	}
	if got := toteVariant(q, p, 11432); got != "post-quest-dialogue-archmage-sedridor" {
		t.Fatalf("sedridor post-quest = %q", got)
	}
}

func TestTempleOfTheEyeConditionsJournalLegacy(t *testing.T) {
	h := newToteHarness(t)
	q := h.quest
	p := toteReadyPlayer(h, "totecond")
	ask := func(stepID string) *bool {
		return q.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: totePerstenAlkharid},
			StepID:             stepID,
		})
	}
	if got := ask("ueNF9b"); got == nil || *got {
		t.Fatalf("runecraft req condition = %v", got)
	}
	if got := ask("4LUYlb"); got == nil || *got {
		t.Fatalf("abyss condition = %v", got)
	}
	if got := ask("ERLp2D"); got == nil || *got {
		t.Fatalf("riddle branch condition = %v", got)
	}
	if got := ask("unknown-step"); got != nil {
		t.Fatalf("unknown condition = %v", got)
	}
	// Journal at 0 and mid-quest.
	lines := q.buildJournal(p, q.quest, 0, nil)
	if !strings.Contains(strings.Join(lines, " "), "Wizard Persten") {
		t.Fatalf("journal 0 = %v", lines)
	}
	lines = q.buildJournal(p, q.quest, toteStageEnergy, nil)
	if !strings.Contains(strings.Join(lines, " "), "abyssal energy") {
		t.Fatalf("journal energy = %v", lines)
	}
	// Legacy stage 14 migrates to 115 / tutorial 15.
	legacy, _ := newTestPlayer("totelegacy")
	q.quest.SetStage(legacy, 14)
	q.handleLogin(legacy)
	toteStage(t, q, legacy, toteStageGuardian)
	if q.tutorial(legacy) != toteTutCell {
		t.Fatalf("legacy tutorial = %d", q.tutorial(legacy))
	}
	// Login recovery: portal-open resumes in the temple.
	q.quest.SetStage(p, toteStagePortalOpen)
	q.handleLogin(p)
	toteStage(t, q, p, toteStageTemple)
}
