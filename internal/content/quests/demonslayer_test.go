package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func demonVariantOf(d *demonSlayer, p *game.Player, npcID int) string {
	choice := d.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if choice == nil {
		return ""
	}
	return choice.Page + "/" + choice.Variant
}

func demonLine(d *demonSlayer, p *game.Player, npcID int, text string) *game.NpcDialogueLineEvent {
	event := &game.NpcDialogueLineEvent{Player: p, NPCID: npcID, Text: text}
	d.handleDialogueLine(event)
	return event
}

func demonAction(d *demonSlayer, p *game.Player, npc *game.NPC, npcID int, stepID string) *game.NpcDialogueActionEvent {
	event := &game.NpcDialogueActionEvent{Player: p, NPC: npc, NPCID: npcID, StepID: stepID}
	d.handleDialogueAction(event)
	return event
}

func demonCond(d *demonSlayer, p *game.Player, npcID int, text string) (bool, bool) {
	event := &plugins.NpcDialogueConditionEvent{NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID}, Text: text}
	answer := d.answerCondition(event)
	if answer == nil {
		return false, false
	}
	return *answer, true
}

// TestDemonSlayerStartVision: Aris's reading, the Wally
// vision scene, and the quest start (capture 1723).
func TestDemonSlayerStartVision(t *testing.T) {
	h := newHarness(t)
	d := h.rt.demonSlayer
	if d == nil {
		t.Fatal("Demon Slayer not registered")
	}
	// Shield of Arrav stays last among the Varrock quests.
	registered := h.rt.quests
	if registered[len(registered)-1].def.Key != "shield_of_arrav" {
		t.Fatalf("last registered = %s, want shield_of_arrav", registered[len(registered)-1].def.Key)
	}
	p, sess := newTestPlayer("demonstart")
	home := game.Location{X: 3213, Y: 3424, Z: 0}
	p.SetLocation(home)
	p.Inventory().Adds(demonCoinsItemID, 1)

	if got := demonVariantOf(d, p, arisNPCID); got != "Demon Slayer/starting-demon-slayer" {
		t.Fatalf("Aris variant = %s", got)
	}
	if got := demonVariantOf(d, p, sirPrysinNPCID); got != "Demon Slayer/sir-prysin" {
		t.Fatalf("Prysin variant = %s", got)
	}
	if got := demonVariantOf(d, p, captainRovinNPCID); got != "Demon Slayer/getting-the-key-from-captain-rovin" {
		t.Fatalf("Rovin variant = %s", got)
	}
	if got := demonVariantOf(d, p, traibornNPCID); got != "Wizard Traiborn/standard-dialogue" {
		t.Fatalf("Traiborn variant = %s", got)
	}
	p.SetAttribute("quest.temple_of_the_eye.stage", 60)
	if got := demonVariantOf(d, p, traibornNPCID); got != "" {
		t.Fatalf("Traiborn variant during Temple of the Eye = %s, want fallthrough", got)
	}
	p.SetAttribute("quest.temple_of_the_eye.stage", 130)
	// The recommended-level warning shows under 15.
	menu := &game.NpcDialogueMenuEvent{Player: p, Prompt: "Start the Demon Slayer quest?"}
	d.warnBeforeStart(menu)
	if !strings.Contains(menu.Warning, "recommended level of 15") {
		t.Fatalf("menu warning = %q", menu.Warning)
	}

	// Paying Aris as the line finishes.
	line := demonLine(d, p, arisNPCID, "Okay, here you go.")
	if line.After == nil {
		t.Fatal("pay-Aris line has no After")
	}
	line.After()
	if p.Inventory().GetAmount(demonCoinsItemID) != 0 {
		t.Fatal("coin not paid")
	}

	// The vision trigger fades out, then enters the
	// circle and resumes the transcript.
	var starts []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		starts = append(starts, req)
	}
	action := demonAction(d, p, nil, arisNPCID, demonVisionAction)
	if !action.Handled || d.visions[p] == nil {
		t.Fatal("vision did not start")
	}
	if queue := p.MovementQueue(); queue == nil || !queue.IsMovementBlocked() {
		t.Fatal("vision controls not blocked")
	}
	h.processTicks(demonVisionFadeTicks)
	if p.Location() != demonVisionTile {
		t.Fatalf("vision tile = %v, want %v", p.Location(), demonVisionTile)
	}
	if len(starts) != 1 || starts[0].Variant != "starting-demon-slayer" {
		t.Fatalf("vision resume = %+v", starts)
	}
	songFound := false
	for _, packet := range sess.packets {
		if len(packet) > 0 {
			songFound = true
		}
	}
	if !songFound {
		t.Fatal("no song packet sent for the vision")
	}
	if len(sess.cameraMoves) == 0 || len(sess.cameraLooks) == 0 {
		t.Fatal("vision camera not moved")
	}

	// Wally's charge: force movement to the wizards.
	charge := demonLine(d, p, wallyNPCID, "Die, foul demon!")
	if charge.Before == nil {
		t.Fatal("charge line has no Before")
	}
	charge.Before()
	if p.Location() != demonVisionCharge || !p.IsRunning() {
		t.Fatalf("charge start = %v running %v", p.Location(), p.IsRunning())
	}
	h.processTicks(2)
	if p.Location() != (game.Location{X: 3227, Y: 3367, Z: 0}) {
		t.Fatalf("force movement landing = %v", p.Location())
	}
	h.processTicks(6)
	if len(starts) != 2 {
		t.Fatalf("vision resumes = %d, want 2", len(starts))
	}
	now := demonLine(d, p, wallyNPCID, "Now, what was that incantation again?")
	if now.Before == nil {
		t.Fatal("incantation line has no Before")
	}
	now.Before()
	words := demonLine(d, p, wallyNPCID, "[word 1]... [word 2]... [word 3]... [word 4]... [word 5]!")
	if words.After == nil {
		t.Fatal("word line has no After")
	}
	words.After()
	h.processTicks(4)
	if len(starts) != 3 {
		t.Fatalf("vision resumes = %d, want 3", len(starts))
	}
	greatest := demonLine(d, p, wallyNPCID, "I am the greatest demon slayer EVER!")
	if greatest.Before == nil {
		t.Fatal("greatest line has no Before")
	}
	greatest.Before()
	jingleFound := false
	for _, jingle := range sess.jingles {
		if jingle == demonJingle {
			jingleFound = true
		}
	}
	if !jingleFound {
		t.Fatal("Demon Slayer jingle not played in the vision")
	}
	closeLine := demonLine(d, p, arisNPCID, "By reciting the correct magical incantation, Wally banished Delrith.")
	if closeLine.After == nil {
		t.Fatal("close line has no After")
	}
	closeLine.After()
	h.processTicks(5)
	if d.visions[p] != nil {
		t.Fatal("vision still open after close")
	}
	if p.Location() != home {
		t.Fatalf("returned to %v, want %v", p.Location(), home)
	}
	if stage := d.quest.GetStage(p); stage != demonStageStarted {
		t.Fatalf("stage = %d, want started", stage)
	}
	started := false
	for _, message := range sess.messages {
		if strings.Contains(message, "You've started a new quest") {
			started = true
		}
	}
	if !started {
		t.Fatal("quest start message not sent")
	}
	// The incantation varbits are a permutation of 0-4.
	seen := map[int]bool{}
	for index := 0; index < 5; index++ {
		value, ok := sess.varbitStat[demonVarbitIncantation+index]
		if !ok || value < 0 || value > 4 || seen[value] {
			t.Fatalf("incantation varbit %d = %d ok %v", index, value, ok)
		}
		seen[value] = true
	}
	// Aris reminds the player of the words, substituted.
	remind := demonLine(d, p, arisNPCID, "The incantation is [word 1], [word 2], [word 3], [word 4], [word 5].")
	if strings.Contains(remind.Text, "[word") {
		t.Fatalf("incantation not substituted: %q", remind.Text)
	}
	if got := demonVariantOf(d, p, arisNPCID); got != "Demon Slayer/starting-demon-slayer-aris-after-starting-the-quest" {
		t.Fatalf("Aris variant after start = %s", got)
	}

	// Prysin sends the player after the other keys.
	prysinLine := demonLine(d, p, sirPrysinNPCID, "I gave the other to the wizard Traiborn.")
	if prysinLine.After == nil {
		t.Fatal("Prysin line has no After")
	}
	prysinLine.After()
	if stage := d.quest.GetStage(p); stage != demonStageKeyHunt {
		t.Fatalf("stage = %d, want key hunt", stage)
	}
	if got := demonVariantOf(d, p, arisNPCID); got != "Demon Slayer/getting-the-key-from-traiborn-after-talking-to-sir-prysin" {
		t.Fatalf("Aris variant = %s", got)
	}
	journal := strings.Join(d.journal(p, d.quest, demonStageKeyHunt, nil), "\n")
	for _, want := range []string{"palace kitchen drain", "Captain Rovin", "Wizard Traiborn"} {
		if !strings.Contains(journal, want) {
			t.Fatalf("journal missing %q:\n%s", want, journal)
		}
	}
}

// TestDemonSlayerKeysBonesDrain: Rovin's key, the 25
// bones, the drain and sewer key, and the Silverlight
// case scene.
func TestDemonSlayerKeysBonesDrain(t *testing.T) {
	h := newHarness(t)
	d := h.rt.demonSlayer
	p, sess := newTestPlayer("demonkeys")
	d.quest.SetStage(p, demonStageKeyHunt)

	// Rovin's key, once only.
	if value, answered := demonCond(d, p, captainRovinNPCID, "player has the key in their inventory"); !answered || value {
		t.Fatal("Rovin key condition should answer false")
	}
	action := demonAction(d, p, nil, captainRovinNPCID, demonRovinKeyMessage)
	if action.Box == nil || p.Inventory().GetAmount(rovinKeyItemID) != 1 {
		t.Fatal("Rovin key not given")
	}
	action = demonAction(d, p, nil, captainRovinNPCID, demonRovinKeyMessage)
	if !action.Handled || p.Inventory().GetAmount(rovinKeyItemID) != 1 {
		t.Fatal("Rovin key given twice")
	}
	if got := demonVariantOf(d, p, captainRovinNPCID); got != "Demon Slayer/getting-the-key-from-captain-rovin-talking-to-captain-rovin-again-after-obtaining-the-key" {
		t.Fatalf("Rovin variant = %s", got)
	}

	// Traiborn's bones: choice, partial, item-on-NPC,
	// final hand-over and the ritual wardrobe.
	d.handleDialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: traibornNPCID, Option: "I'll get the bones for you."})
	if stage := d.quest.GetStage(p); stage != demonStageCollectingBones {
		t.Fatalf("stage = %d, want collecting bones", stage)
	}
	p.Inventory().Adds(demonBonesItemID, 10)
	if got := demonVariantOf(d, p, traibornNPCID); got != "Demon Slayer/getting-the-key-from-traiborn-returning-with-some-bones-to-traiborn" {
		t.Fatalf("Traiborn variant = %s", got)
	}
	action = demonAction(d, p, nil, traibornNPCID, demonBonesSomeMessage)
	if !action.Handled || action.Text != "You give Traiborn 10 sets of bones." ||
		d.quest.GetStage(p) != demonStageCollectingBones+10 ||
		p.Inventory().GetAmount(demonBonesItemID) != 0 {
		t.Fatalf("bones hand-over = %+v stage %d", action, d.quest.GetStage(p))
	}
	remaining := demonLine(d, p, traibornNPCID, "I still need [25-X] sets of bones.")
	if !strings.Contains(remaining.Text, "15") {
		t.Fatalf("remaining bones line = %q", remaining.Text)
	}
	p.Inventory().Adds(demonBonesItemID, 20)
	if got := demonVariantOf(d, p, traibornNPCID); got != demonPage+"/"+demonLastBonesVariant {
		t.Fatalf("Traiborn variant = %s", got)
	}
	action = demonAction(d, p, nil, traibornNPCID, demonBonesLastMessage)
	if d.quest.GetStage(p) != demonStageTraibornKey ||
		p.Inventory().GetAmount(demonBonesItemID) != 5 {
		t.Fatalf("final bones stage = %d bones left %d", d.quest.GetStage(p),
			p.Inventory().GetAmount(demonBonesItemID))
	}
	ritual := demonLine(d, p, traibornNPCID, "Wings of dark and colour too, bring the key I ask of you.")
	if ritual.Before == nil || ritual.After == nil {
		t.Fatal("bone ritual line missing hooks")
	}
	ritual.Before()
	wardrobeFound := false
	for _, object := range h.objects {
		if object.ID() == wardrobeObjectID {
			wardrobeFound = true
		}
	}
	if !wardrobeFound {
		t.Fatal("wardrobe not registered for the ritual")
	}
	ritual.After()
	h.processTicks(4)
	action = demonAction(d, p, nil, traibornNPCID, demonTraibornKeyMsg)
	if action.Box == nil || p.Inventory().GetAmount(traibornKeyItemID) != 1 {
		t.Fatal("Traiborn key not given")
	}
	if got := demonVariantOf(d, p, traibornNPCID); got != "Demon Slayer/getting-the-key-from-traiborn-traiborn-after-obtaining-the-key" {
		t.Fatalf("Traiborn variant = %s", got)
	}
	// The spinach roll.
	demonAction(d, p, nil, traibornNPCID, demonSpinachMessage)
	if p.Inventory().GetAmount(spinachRollItemID) != 1 {
		t.Fatal("spinach roll not given")
	}

	// Losing Traiborn's key resets the bone count.
	lost, _ := newTestPlayer("demonlost")
	d.quest.SetStage(lost, demonStageTraibornKey)
	if got := demonVariantOf(d, lost, traibornNPCID); got != "Demon Slayer/getting-the-key-from-traiborn-traiborn-after-losing-the-key" {
		t.Fatalf("lost-key variant = %s", got)
	}
	d.handleDialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: lost, NPCID: traibornNPCID, Option: "Talk about Demon Slayer."})
	if stage := d.quest.GetStage(lost); stage != demonStageCollectingBones {
		t.Fatalf("lost-key stage = %d, want recount", stage)
	}

	// The drain: search, pour, sewer key, pickup.
	var starts []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		starts = append(starts, req)
	}
	search := &plugins.ObjectInteractionEvent{Player: p, ObjectID: palaceDrainObjectID}
	if !d.searchDrain(search) {
		t.Fatal("drain search not handled")
	}
	if len(starts) != 1 || starts[0].Variant != demonDrainVariant {
		t.Fatalf("drain search starts = %+v", starts)
	}
	p.Inventory().Adds(demonBucketOfWaterID, 1)
	pour := &plugins.ItemOnObjectEvent{Player: p, ItemID: demonBucketOfWaterID, ObjectID: palaceDrainObjectID}
	d.pourWaterOnDrain(pour)
	if !pour.Handled || p.Inventory().GetAmount(demonEmptyBucketID) != 1 ||
		demonDrainState(p) != 2 {
		t.Fatalf("pour handled %v drain %d", pour.Handled, demonDrainState(p))
	}
	if got := sess.varbitStat[demonVarbitDrainKey]; got != 1 {
		t.Fatalf("drain varbit = %d, want 1", got)
	}
	if len(starts) != 2 || !strings.Contains(starts[1].Variant, "pouring-water") {
		t.Fatalf("pour starts = %+v", starts)
	}
	// Searching again finds nothing.
	messagesBefore := len(sess.messages)
	if !d.searchDrain(search) || len(sess.messages) != messagesBefore+1 {
		t.Fatal("second drain search should report nothing")
	}

	// The key waits in the sewer, placed once.
	var drops []int
	oldDrop := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, owner *game.Player) {
		drops = append(drops, item.ID())
	}
	defer func() { game.Hooks.DropGroundItem = oldDrop }()
	p.SetLocation(demonSewerKeyTile)
	d.handleMapSquareChange(&plugins.PlayerMapSquareChangeEvent{Player: p})
	d.handleMapSquareChange(&plugins.PlayerMapSquareChangeEvent{Player: p})
	if len(drops) != 1 || drops[0] != prysinKeyItemID {
		t.Fatalf("sewer drops = %v", drops)
	}
	pickup := &plugins.GroundItemPickupEvent{
		Player:     p,
		GroundItem: &game.ItemOnGround{ItemID: prysinKeyItemID, Position: demonSewerKeyTile},
	}
	d.handleSewerKeyPickup(pickup)
	if demonDrainState(p) != 3 {
		t.Fatalf("drain state after pickup = %d", demonDrainState(p))
	}
	p.Inventory().Adds(prysinKeyItemID, 1)

	// All three keys: the case scene, then Silverlight.
	if got := demonVariantOf(d, p, sirPrysinNPCID); got != demonPage+"/"+demonAllKeysVariant {
		t.Fatalf("Prysin variant = %s", got)
	}
	if value, answered := demonCond(d, p, sirPrysinNPCID, "player has the keys from Traiborn and Rovin"); !answered || !value {
		t.Fatal("all-keys condition should answer true")
	}
	prysin := game.NewNPC(sirPrysinNPCID, game.Location{X: 3203, Y: 3470, Z: 0})
	action = demonAction(d, p, prysin, sirPrysinNPCID, demonCaseActionID)
	if !action.Handled {
		t.Fatal("case scene not started")
	}
	if queue := p.MovementQueue(); queue == nil || !queue.IsMovementBlocked() {
		t.Fatal("case scene controls not blocked")
	}
	h.processTicks(12)
	if prysin.Location() != demonCaseTile || prysin.ContentID() != sirPrysin2NPCID {
		t.Fatalf("Prysin at case = %v id %d", prysin.Location(), prysin.ContentID())
	}
	if got := sess.varbitStat[demonVarbitSilverlightCase]; got != 1 {
		t.Fatalf("case varbit = %d, want 1", got)
	}
	h.processTicks(5)
	if queue := p.MovementQueue(); queue != nil && queue.IsMovementBlocked() {
		t.Fatal("case scene controls not restored")
	}
	action = demonAction(d, p, prysin, sirPrysinNPCID, demonSilverlightMsg)
	if action.Box == nil || p.Inventory().GetAmount(silverlightItemID) != 1 ||
		d.quest.GetStage(p) != demonStageSilverlight {
		t.Fatalf("Silverlight hand-over stage = %d", d.quest.GetStage(p))
	}
	for _, key := range []int{traibornKeyItemID, rovinKeyItemID, prysinKeyItemID} {
		if p.Inventory().GetAmount(key) != 0 {
			t.Fatalf("key %d not consumed", key)
		}
	}
	if got := demonVariantOf(d, p, arisNPCID); got != "Demon Slayer/getting-the-key-from-traiborn-aris-after-acquiring-the-sword" {
		t.Fatalf("Aris variant = %s", got)
	}
	if got := demonVariantOf(d, p, sirPrysinNPCID); got != "Demon Slayer/getting-the-key-from-traiborn-talking-to-sir-prysin-before-fighting-delrith" {
		t.Fatalf("Prysin variant = %s", got)
	}
	// Pouring water now is refused.
	p.Inventory().Adds(demonBucketOfWaterID, 1)
	pour = &plugins.ItemOnObjectEvent{Player: p, ItemID: demonBucketOfWaterID, ObjectID: palaceDrainObjectID}
	d.pourWaterOnDrain(pour)
	if !pour.Handled || p.Inventory().GetAmount(demonBucketOfWaterID) != 1 {
		t.Fatal("post-Silverlight pour not refused")
	}

	// Buying Silverlight back, and the restore branch.
	buyer, _ := newTestPlayer("demonbuyer")
	d.quest.SetStage(buyer, demonStageSilverlight)
	buyer.Inventory().Adds(demonCoinsItemID, 500)
	action = demonAction(d, buyer, nil, sirPrysinNPCID, demonSellSilverlight)
	if !action.Handled || buyer.Inventory().GetAmount(silverlightItemID) != 1 ||
		buyer.Inventory().GetAmount(demonCoinsItemID) != 0 {
		t.Fatal("Silverlight buy-back failed")
	}
	restored, restoredSess := newTestPlayer("demonrestored")
	d.restoreSilverlightCondition(&game.NpcDialogueConditionEvent{
		Player: restored, NPCID: sirPrysinNPCID, StepID: demonLostSilverlight})
	if restored.Inventory().GetAmount(silverlightItemID) != 1 ||
		d.quest.GetStage(restored) != demonStageSilverlight {
		t.Fatal("Silverlight restore failed")
	}
	found := false
	for _, message := range restoredSess.messages {
		if message == "Sir Prysin returns Silverlight." {
			found = true
		}
	}
	if !found {
		t.Fatal("restore message not sent")
	}
}

// demonFightSetup puts a stage-29 player in the circle
// and runs the summoning to the fight.
func demonFightSetup(t *testing.T, h *harness, d *demonSlayer, name string) (*game.Player, *fakeSession, *demonFight) {
	t.Helper()
	p, sess := newTestPlayer(name)
	d.quest.SetStage(p, demonStageSilverlight)
	p.SetAttribute(demonIncantationAttr, []any{0, 1, 2, 3, 4})
	p.SetLocation(game.Location{X: 3227, Y: 3365, Z: 0})
	d.handlePlayerProcess(p)
	fight := d.encounters[p]
	if fight == nil || !fight.summoning || len(fight.actors) != 4 {
		t.Fatalf("summoning fight = %+v", fight)
	}
	action := demonAction(d, p, nil, denathNPCID, demonSummonAction)
	if !action.Handled {
		t.Fatal("summon action not handled")
	}
	h.processTicks(14)
	if fight.delrith == nil {
		t.Fatal("Delrith not summoned")
	}
	fight.delrith.SetOwner(p)
	for _, actor := range fight.actors {
		actor.SetOwner(p)
	}
	leave := demonLine(d, p, denathNPCID, "I've got to get out of here!")
	if leave.After == nil {
		t.Fatal("Denath leave line has no After")
	}
	leave.After()
	if fight.summoning {
		t.Fatal("summoning still running")
	}
	return p, sess, fight
}

// TestDemonSlayerDelrithBanish: the summoning scene,
// the weakened form, and the correct incantation.
func TestDemonSlayerDelrithBanish(t *testing.T) {
	h := newHarness(t)
	d := h.rt.demonSlayer
	p, sess, fight := demonFightSetup(t, h, d, "demonbanish")
	if got := sess.varbitStat[demonVarbitSummoningSeen]; got != 1 {
		t.Fatalf("summoning-seen varbit = %d, want 1", got)
	}
	if queue := p.MovementQueue(); queue != nil && queue.IsMovementBlocked() {
		t.Fatal("controls still blocked after summoning")
	}
	// The first wizard turned on the player.
	if target := fight.actors[0].GetCombat().Target(); target != &p.Mobile {
		t.Fatal("first wizard not attacking the player")
	}
	// Delrith cannot be hurt without Silverlight wielded.
	if answer := fight.arena.CanAttackHook(p, fight.delrith, nil); answer == nil || *answer {
		t.Fatal("attack without Silverlight not refused")
	}
	p.Equipment().Set(game.WeaponSlot, game.NewItem(silverlightItemID, 1))
	if answer := fight.arena.CanAttackHook(p, fight.delrith, nil); answer != nil {
		t.Fatal("attack with Silverlight refused")
	}
	// A dark wizard death counts.
	death := &plugins.NpcBeforeDeathEvent{NPC: fight.actors[1]}
	d.handleDelrithBeforeDeath(death)
	if death.PreventDeath || fight.wizardsKilled != 1 ||
		sess.varbitStat[demonVarbitWizardsKilled] != 1 {
		t.Fatal("wizard death not counted")
	}
	// Killing Delrith weakens him instead.
	death = &plugins.NpcBeforeDeathEvent{NPC: fight.delrith}
	d.handleDelrithBeforeDeath(death)
	if !death.PreventDeath || fight.weakened == nil || fight.delrith != nil {
		t.Fatal("Delrith not weakened")
	}
	weakened := fight.weakened
	if weakened.ContentID() != weakenedDelrithID || weakened.Hitpoints != 1 {
		t.Fatalf("weakened = id %d hp %d", weakened.ContentID(), weakened.Hitpoints)
	}
	// A hit on the weakened form leaves him at 1.
	weakened.SetHitpoints(5)
	death = &plugins.NpcBeforeDeathEvent{NPC: weakened}
	d.handleDelrithBeforeDeath(death)
	if !death.PreventDeath || weakened.Hitpoints != 1 {
		t.Fatal("weakened form not kept at 1 hitpoint")
	}
	// Advance past the player's line into the prompt.
	p.GetDialogueManager().Advance()
	title, options, pending := h.prompts.GetPending(p)
	if !pending || title != "Select a word" || len(options) != 5 {
		t.Fatalf("incantation prompt = %q %v %v", title, options, pending)
	}
	// The stored order is canonical, so pick each word in
	// turn (slot = canonical index + 1).
	for index := 0; index < 5; index++ {
		if !h.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, index+1, 219) {
			t.Fatalf("word %d click not handled", index)
		}
		h.processTicks(4)
	}
	if !fight.banished {
		t.Fatal("Delrith not banished")
	}
	h.processTicks(demonVortexTicks)
	removed := false
	for _, npc := range h.removed {
		if npc == weakened {
			removed = true
		}
	}
	if !removed {
		t.Fatal("weakened Delrith not removed")
	}
	if got := sess.varbitStat[demonVarbitSummoningSeen]; got != 0 {
		t.Fatalf("summoning-seen varbit = %d, want 0", got)
	}
	// Continue past the vortex statement into completion.
	p.GetDialogueManager().Advance()
	if stage := d.quest.GetStage(p); stage != demonStageComplete {
		t.Fatalf("stage = %d, want complete", stage)
	}
	if d.encounters[p] != nil {
		t.Fatal("encounter not cleared")
	}
	if p.Location() != demonBanishTile {
		t.Fatalf("banish tile = %v", p.Location())
	}
	if got := sess.varpState[101]; got != 3 {
		t.Fatalf("quest points varp = %d, want 3", got)
	}
	if got := sess.varbitStat[demonVarbit]; got != 3 {
		t.Fatalf("quest varbit = %d, want 3", got)
	}
	jingleFound := false
	for _, jingle := range sess.jingles {
		if jingle == demonJingle {
			jingleFound = true
		}
	}
	if !jingleFound {
		t.Fatal("completion jingle not played")
	}
	p.GetDialogueManager().Reset()
	h.processTasks()
	scrollFound := false
	for _, text := range sess.strings {
		if strings.Contains(text.text, "Silverlight") {
			scrollFound = true
		}
	}
	if !scrollFound {
		t.Fatal("completion scroll does not name Silverlight")
	}
	journal := strings.Join(d.journal(p, d.quest, demonStageComplete, nil), "\n")
	if !strings.Contains(journal, "QUEST COMPLETE") {
		t.Fatalf("complete journal:\n%s", journal)
	}
}

// TestDemonSlayerWrongIncantationAndExpiry: the wrong
// words restore Delrith; taking too long lets him
// escape until the player leaves the circle.
func TestDemonSlayerWrongIncantationAndExpiry(t *testing.T) {
	h := newHarness(t)
	d := h.rt.demonSlayer
	p, sess, fight := demonFightSetup(t, h, d, "demonwrong")
	death := &plugins.NpcBeforeDeathEvent{NPC: fight.delrith}
	d.handleDelrithBeforeDeath(death)
	weakened := fight.weakened
	if weakened == nil {
		t.Fatal("Delrith not weakened")
	}
	// Swap the first two words of the canonical order.
	d.chooseIncantation(p, weakened, []string{"Aber", "Carlem", "Camerinthum", "Purchai", "Gabindo"})
	if fight.delrith != weakened || fight.weakened != nil {
		t.Fatal("wrong incantation did not restore Delrith")
	}
	if weakened.ContentID() != delrithNPCID ||
		weakened.Hitpoints != weakened.Definition().Hitpoints() {
		t.Fatalf("restored Delrith = id %d hp %d", weakened.ContentID(), weakened.Hitpoints)
	}
	statementFound := false
	for _, text := range sess.strings {
		if strings.Contains(text.text, "wrong incantation") {
			statementFound = true
		}
	}
	if !statementFound {
		t.Fatal("vortex collapse statement not sent")
	}

	// Weaken again and let the timer run out in the
	// circle: escaped until leaving.
	death = &plugins.NpcBeforeDeathEvent{NPC: fight.delrith}
	d.handleDelrithBeforeDeath(death)
	if fight.weakened == nil {
		t.Fatal("Delrith not weakened again")
	}
	fight.weakenedTicksLeft = 1
	d.handlePlayerProcess(p)
	if d.encounters[p] != nil || !d.escaped[p] {
		t.Fatal("expiry did not mark the player escaped")
	}
	d.handlePlayerProcess(p)
	if d.encounters[p] != nil {
		t.Fatal("Delrith resummoned while escaped")
	}
	d.circle.PostLeaveHook(p, false)
	if d.escaped[p] {
		t.Fatal("escaped mark not cleared on leaving")
	}
	d.handlePlayerProcess(p)
	if d.encounters[p] == nil {
		t.Fatal("Delrith not resummoned after leaving and returning")
	}
	// Logout clears the encounter.
	d.handleLogout(&plugins.PlayerLogoutEvent{Player: p})
	if d.encounters[p] != nil {
		t.Fatal("encounter not cleared on logout")
	}

	// Login sends the incantation, drain and case varbits.
	login, loginSess := newTestPlayer("demonlogin")
	d.quest.SetStage(login, demonStageSilverlight)
	login.SetAttribute(demonIncantationAttr, []any{4, 3, 2, 1, 0})
	demonSetDrainState(login, 2)
	d.handleLogin(&plugins.PlayerLoginEvent{Player: login})
	if loginSess.varbitStat[demonVarbitIncantation] != 4 ||
		loginSess.varbitStat[demonVarbitDrainKey] != 1 ||
		loginSess.varbitStat[demonVarbitSilverlightCase] != 1 {
		t.Fatalf("login varbits = %v", loginSess.varbitStat)
	}
}
