package quests

import (
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func dsVariantOf(d *dragonSlayer, p *game.Player, npcID int) string {
	choice := d.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if choice == nil {
		return ""
	}
	return choice.Page + "/" + choice.Variant
}

func dsLine(d *dragonSlayer, p *game.Player, npcID int, text string) *game.NpcDialogueLineEvent {
	event := &game.NpcDialogueLineEvent{Player: p, NPCID: npcID, Text: text}
	d.handleDialogueLine(event)
	return event
}

func dsAction(d *dragonSlayer, p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
	d.handleDialogueAction(event)
	return event
}

func dsCond(d *dragonSlayer, p *game.Player, npcID int, text string) (bool, bool) {
	event := &plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
		Text:               text,
	}
	answer := d.answerCondition(event)
	if answer == nil {
		return false, false
	}
	return *answer, true
}

// TestDragonSlayerStartProgress: the 32-QP gate, the
// Guildmaster start, Oziach, the shield hand-over, the
// ship purchase and repairs, and the map hand-in to Ned.
func TestDragonSlayerStartProgress(t *testing.T) {
	h := newHarness(t)
	d := h.rt.dragonSlayer
	if d == nil {
		t.Fatal("Dragon Slayer I not registered")
	}
	registered := h.rt.quests
	if registered[len(registered)-1].def.Key != "shield_of_arrav" {
		t.Fatalf("last registered = %s, want shield_of_arrav",
			registered[len(registered)-1].def.Key)
	}
	// Phases 81-83 register Tree Gnome Village, The
	// Grand Tree, Monkey Madness I, Lost City, Priest
	// in Peril, Waterfall Quest, The Dig Site and
	// Temple of Ikov, Death Plateau, Troll
	// Stronghold, The Tourist Trap and Desert
	// Treasure I
	// Phase 84 Dwarf Cannon and Phase 85 batches 1-2
	// (Jungle Potion, Monk's Friend, Elemental
	// Workshop I, Gertrude's Cat, Fishing Contest,
	// Barcrawl, Horror from the Deep, Enter the Abyss,
	// Merlin's Crystal, Nature Spirit, Plague City,
	// Biohazard) and Phase 86 batch 1 (In Search of
	// the Myreque, Shilo Village, Heroes' Quest,
	// Scorpion Catcher), Phase 86 batch 2 (The
	// Fremennik Trials) and Phase 86 batch 3 (Murder
	// Mystery, Family Crest, Fight Arena, Clock Tower,
	// Tribal Totem) and Phase 87 (In Aid of the
	// Myreque, Recruitment Drive, The Lost Tribe,
	// Wanted!, Witch's House, Holy Grail, Sea Slug,
	// Rag and Bone Man I) between Below Ice Mountain
	// and Shield of Arrav.
	if registered[len(registered)-171].def.Key != "dragon_slayer_i" {
		t.Fatalf("hundred-seventy-first-last registered = %s, want dragon_slayer_i",
			registered[len(registered)-171].def.Key)
	}
	for i, key := range []string{
		"tree_gnome_village", "grand_tree", "monkey_madness_i",
	} {
		if got := registered[len(registered)-169+i].def.Key; got != key {
			t.Fatalf("registered[%d from end] = %s, want %s", 169-i, got, key)
		}
	}
	p, sess := newTestPlayer("dragonstart")

	// Under 32 quest points the Guildmaster falls through.
	if got := dsVariantOf(d, p, guildmasterNPCID); got != "" {
		t.Fatalf("Guildmaster variant under 32 QP = %s", got)
	}
	p.SetAttribute(dsQuestPointsAttr, 32)
	if got := dsVariantOf(d, p, guildmasterNPCID); got !=
		"Dragon Slayer I/a-quest-for-the-rune-platebody-talking-to-the-guildmaster" {
		t.Fatalf("Guildmaster variant = %s", got)
	}
	d.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: guildmasterNPCID, Hook: dsStartHook,
	})
	line := dsLine(d, p, guildmasterNPCID, "You'll have to speak to Oziach in Edgeville.")
	if line.Before == nil {
		t.Fatal("start line has no Before")
	}
	line.Before()
	if d.quest.GetStage(p) != dsStageGuildmaster {
		t.Fatalf("stage = %d, want %d", d.quest.GetStage(p), dsStageGuildmaster)
	}
	if !sess.hasMessage("You've started a new quest: <col=081190>Dragon Slayer I</col>") {
		t.Fatal("start message not sent")
	}
	if got := dsVariantOf(d, p, oziachNPCID); got !=
		"Dragon Slayer I/a-quest-for-the-rune-platebody-talking-to-oziach" {
		t.Fatalf("Oziach variant = %s", got)
	}
	dsLine(d, p, oziachNPCID, "Slay the dragon of Crandor!").Before()
	if d.quest.GetStage(p) != dsStageOziach {
		t.Fatalf("stage = %d, want %d", d.quest.GetStage(p), dsStageOziach)
	}
	if dsSaved(p, dsInstructionsAttr) != 31 {
		t.Fatalf("instructions = %d, want 31", dsSaved(p, dsInstructionsAttr))
	}
	// A Guildmaster clue clears its instruction bit.
	dsLine(d, p, guildmasterNPCID, "Melzar built a castle...").Before()
	if !dsAskedAbout(p, dsInstructionMelzar) {
		t.Fatal("Melzar instruction not marked asked after the clue")
	}

	// Duke Horacio hands over the anti-dragon shield.
	if got := dsVariantOf(d, p, dukeHoracioNPCID); got !=
		"Dragon Slayer I/"+dsDukeShieldVariant {
		t.Fatalf("Duke variant = %s", got)
	}
	action := dsAction(d, p, dukeHoracioNPCID, "KoKING")
	if !dsHasItem(p, dsAntiDragonShield, 1) || action.Box == nil ||
		len(action.Box.Items) != 1 || action.Box.Items[0] != dsAntiDragonShield {
		t.Fatal("shield hand-over failed")
	}
	if got := dsVariantOf(d, p, dukeHoracioNPCID); got != "" {
		t.Fatalf("Duke variant with shield = %s, want fallthrough", got)
	}

	// Klarense sells the Lady Lumbridge for 2,000 coins.
	p.Inventory().Adds(dsCoinsItemID, 2000)
	if ok, answered := dsCond(d, p, klarenseNPCID, "If the player has enough coins:"); !answered || !ok {
		t.Fatal("Klarense coins condition not answered true")
	}
	dsLine(d, p, klarenseNPCID, "Okey-dokey! She's all yours!").Before()
	if d.quest.GetStage(p) != dsStageBoughtShip {
		t.Fatalf("stage = %d, want %d", d.quest.GetStage(p), dsStageBoughtShip)
	}
	if dsHasItem(p, dsCoinsItemID, 1) {
		t.Fatal("ship coins not taken")
	}

	// Three repairs: plank + 30 steel nails + hammer each.
	p.Inventory().Adds(dsHammerItemID, 1)
	for i, want := range []int{dsStageRepair1, dsStageRepair2, dsStageRepair3} {
		p.Inventory().Adds(dsPlankItemID, 1)
		p.Inventory().Adds(dsSteelNailsItemID, 30)
		d.repairShip(p)
		h.processTicks(2)
		if d.quest.GetStage(p) != want {
			t.Fatalf("repair %d stage = %d, want %d", i, d.quest.GetStage(p), want)
		}
	}
	if got := d.wireStage(dsStageRepair3, p); got != 6 {
		t.Fatalf("wire stage at repair 3 = %d, want 6", got)
	}

	// The three pieces combine, and Ned takes the map.
	for _, id := range dsMapPieces {
		p.Inventory().Adds(id, 1)
	}
	join := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dsMapMelzarItemID, UsedWithItemID: dsMapOracleItemID,
	}
	d.handleItemOnItem(join)
	if !join.Handled || !dsHasCrandorMap(p) || dsHasAllMapPieces(p) {
		t.Fatal("map pieces did not combine")
	}
	dsAction(d, p, nedNPCID, "PjZiNz")
	if d.quest.GetStage(p) != dsStageNedReady {
		t.Fatalf("stage = %d, want %d", d.quest.GetStage(p), dsStageNedReady)
	}
	if dsHasCrandorMap(p) {
		t.Fatal("Ned did not take the map")
	}
	// Journal at the Ned-ready stage.
	lines := d.journal(p, d.quest, dsStageNedReady, nil)
	if len(lines) != 1 || lines[0] != "Board the Lady Lumbridge with Captain Ned and sail to Crandor." {
		t.Fatalf("journal = %v", lines)
	}
}

// TestDragonSlayerMazeAndPieces: the maze entrance and
// coloured doors, exit doors, the Oracle offerings and
// chest, Melzar's chest, Wormbrain's piece, map study,
// and Melzar's combat plan.
func TestDragonSlayerMazeAndPieces(t *testing.T) {
	h := newHarness(t)
	d := h.rt.dragonSlayer
	p, sess := newTestPlayer("dragonmaze")
	d.quest.SetStage(p, dsStageOziach)
	p.SetAttribute(dsInstructionsAttr, 31)
	// Ask about every piece so the selectors open.
	p.SetAttribute(dsInstructionsAttr, 0)

	entrance := game.NewGameObject(dsMelzarEntranceID,
		game.Location{X: 2935, Y: 3248, Z: 0}, 0, 2, nil)
	p.SetLocation(game.Location{X: 2936, Y: 3248, Z: 0})
	d.handleMelzarEntranceClick(p, entrance, entrance.Location())
	if !sess.hasMessage("This door is securely locked.") {
		t.Fatal("locked entrance message not sent")
	}
	// The Guildmaster hands over the maze key.
	dsAction(d, p, guildmasterNPCID, "xUz7Ja")
	if !dsHasItem(p, dsMazeKeyItemID, 1) {
		t.Fatal("maze key not given")
	}
	d.handleMelzarEntranceClick(p, entrance, entrance.Location())
	h.processTicks(2)
	if p.Location().X != 2934 {
		t.Fatalf("after entrance walk x = %d, want 2934", p.Location().X)
	}

	// A coloured door refuses the wrong key and spends
	// the right one.
	redDoor := game.NewGameObject(dsRedDoorID,
		game.Location{X: 2930, Y: 3250, Z: 0}, 0, 0, nil)
	p.SetLocation(game.Location{X: 2931, Y: 3250, Z: 0})
	p.Inventory().Adds(dsBlueKeyItemID, 1)
	wrong := &plugins.ItemOnObjectEvent{
		Player: p, ItemID: dsBlueKeyItemID, ObjectID: dsRedDoorID,
		Object: redDoor, Location: redDoor.Location(),
	}
	d.handleItemOnObject(wrong)
	if !sess.hasMessage("This key doesn't fit this door.") {
		t.Fatal("wrong-key message not sent")
	}
	p.Inventory().Adds(dsRedKeyItemID, 1)
	d.handleMazeDoorClick(p, redDoor, dsRedDoorID, redDoor.Location())
	h.processTicks(2)
	if dsHasItem(p, dsRedKeyItemID, 1) {
		t.Fatal("red key not spent")
	}
	if !sess.hasMessage("The key disintegrates as it unlocks the door.") {
		t.Fatal("key disintegrate message not sent")
	}
	if p.Location().X != 2929 {
		t.Fatalf("after red door x = %d, want 2929", p.Location().X)
	}

	// Exit doors are one-way from the room side.
	exitDoor := game.NewGameObject(dsMelzarExitDoorID,
		game.Location{X: 2931, Y: 9640, Z: 0}, 0, 0, nil)
	p.SetLocation(game.Location{X: 2930, Y: 9640, Z: 0})
	d.handleMelzarExitDoorClick(p, exitDoor, exitDoor.Location())
	h.processTicks(2)
	if p.Location().X != 2930 {
		t.Fatalf("exit door let the corridor side through: x = %d", p.Location().X)
	}
	p.SetLocation(game.Location{X: 2932, Y: 9640, Z: 0})
	d.handleMelzarExitDoorClick(p, exitDoor, exitDoor.Location())
	h.processTicks(2)
	if p.Location().X != 2930 {
		t.Fatalf("exit door room side x = %d, want 2930", p.Location().X)
	}

	// The Oracle's offerings open the magic door.
	p.SetAttribute(dsAttrOracle, 2)
	magicDoor := game.NewGameObject(dsMagicDoorID,
		game.Location{X: 2923, Y: 9803, Z: 0}, 0, 2, nil)
	p.SetLocation(game.Location{X: 2924, Y: 9803, Z: 0})
	for _, itemID := range dsOfferings {
		p.Inventory().Adds(itemID, 1)
		d.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ItemID: itemID, ObjectID: dsMagicDoorID,
			Object: magicDoor, Location: magicDoor.Location(),
		})
	}
	h.processTicks(3)
	if dsOfferingsState(p) != 15 || dsOracleState(p) != 3 {
		t.Fatalf("offerings = %d oracle = %d, want 15/3",
			dsOfferingsState(p), dsOracleState(p))
	}
	if !sess.hasMessage("The door opens...") {
		t.Fatal("magic door open message not sent")
	}
	if p.Location().X != 2922 {
		t.Fatalf("after magic door x = %d, want 2922", p.Location().X)
	}

	// Thalzar's chest: lid inscription, then the piece.
	oracleChest := game.NewGameObject(dsOracleChestOpenID,
		game.Location{X: 2920, Y: 9800, Z: 0}, 10, 0, nil)
	d.handleOracleChestSearch(&plugins.ObjectInteractionEvent{
		Player: p, Object: oracleChest, ObjectID: dsOracleChestOpenID,
		Location: oracleChest.Location(),
	})
	found := dsAction(d, p, 0, "X_Dgh7")
	if !dsHasItem(p, dsMapOracleItemID, 1) || found.Box == nil {
		t.Fatal("Thalzar's piece not found in the chest")
	}

	// Melzar's chest gives his piece.
	melzarChest := game.NewGameObject(dsMelzarChestOpenID,
		game.Location{X: 2930, Y: 9655, Z: 0}, 10, 0, nil)
	d.handleMelzarChestSearch(&plugins.ObjectInteractionEvent{
		Player: p, Object: melzarChest, ObjectID: dsMelzarChestOpenID,
		Location: melzarChest.Location(),
	})
	dsAction(d, p, 0, "Cql70f")
	if !dsHasItem(p, dsMapMelzarItemID, 1) {
		t.Fatal("Melzar's piece not found in the chest")
	}

	// Studying a piece shows it in an item box.
	study := dsAction(d, p, 0, "wjI3Hx")
	if study.Box == nil || len(study.Box.Items) != 1 ||
		study.Box.Items[0] != dsMapMelzarItemID {
		t.Fatal("map study box wrong")
	}

	// Wormbrain sells Lozar's piece for 10,000 coins;
	// his drop is withheld once it is owned.
	p.Inventory().Adds(dsCoinsItemID, 10000)
	dsAction(d, p, wormbrainNPCID, "I8YYjs")
	if !dsHasItem(p, dsMapWormbrainID, 1) || dsHasItem(p, dsCoinsItemID, 1) {
		t.Fatal("Wormbrain sale failed")
	}
	ctx := &npcdrops.KillContext{Player: p}
	d.withholdWormbrainMap(&npcdrops.KillContextEvent{
		Player: p, NpcID: wormbrainNPCID, Context: ctx,
	})
	if !ctx.HandledItemIDs[dsMapWormbrainID] {
		t.Fatal("Wormbrain map drop not withheld after purchase")
	}

	// Melzar's combat: a plan is rolled and kept, the
	// kick hits, and the cabbage tile stays in the maze.
	melzar := game.NewNPC(melzarNPCID, game.Location{X: 2930, Y: 9650, Z: 0})
	melzar.SetRegistered(true)
	p.SetLocation(game.Location{X: 2931, Y: 9650, Z: 0})
	melzar.GetCombat().SetTarget(&p.Mobile)
	plan := d.melzarPlanFor(melzar)
	if !plan.kick && !plan.cabbage && plan.spell == nil {
		t.Fatalf("beside plan = %+v, want kick/cabbage/spell", plan)
	}
	if again := d.melzarPlanFor(melzar); again != plan {
		t.Fatal("Melzar plan not kept for the same target")
	}
	method := &melzarCombat{CombatMethod: game.MagicMethod, d: d, npc: melzar}
	kick := melzarPlan{kick: true}
	method.made = &kick
	if hits := method.Hits(&melzar.Mobile, &p.Mobile); len(hits) != 1 {
		t.Fatalf("kick hits = %d, want 1", len(hits))
	}
	if method.AttackSpeed(&melzar.Mobile) != 4 {
		t.Fatal("Melzar attack speed != 4")
	}
	cabbage := melzarPlan{cabbage: true}
	method.made = &cabbage
	if method.AttackSpeed(&melzar.Mobile) != 5 || len(method.Hits(&melzar.Mobile, &p.Mobile)) != 0 {
		t.Fatal("cabbage plan speed/hits wrong")
	}
	if tile, ok := dsCabbageTile(melzar); !ok ||
		tile.X < 2921 || tile.X > 2940 || tile.Y < 9638 || tile.Y > 9659 {
		t.Fatalf("cabbage tile = %v ok=%v", tile, ok)
	}
	if fireStrike, _, _ := melzarSpells(); fireStrike != nil &&
		fireStrike.MaximumHit() > 5 {
		t.Fatalf("Melzar fire strike max hit = %d, want <= 5", fireStrike.MaximumHit())
	}
}

// TestDragonSlayerVoyageElvargComplete: Ned's voyage
// scene and crash, the shortcut unlock, the Elvarg kill
// and head cut, and completion at Oziach with rewards.
func TestDragonSlayerVoyageElvargComplete(t *testing.T) {
	h := newHarness(t)
	d := h.rt.dragonSlayer
	p, sess := newTestPlayer("dragonvoyage")
	p.SetAttribute(dsQuestPointsAttr, 32)
	d.quest.SetStage(p, dsStageNedReady)
	p.SetLocation(game.Location{X: 3048, Y: 3207, Z: 1})

	if got := dsVariantOf(d, p, nedNPCID); got !=
		"Dragon Slayer I/the-dragon-of-crandor-talking-to-ned-on-the-lady-lumbridge" {
		t.Fatalf("Ned on-ship variant = %s", got)
	}
	var starts []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		starts = append(starts, req)
	}
	action := dsAction(d, p, nedNPCID, "1nn6tK")
	if !action.Handled || d.scenes[p] == nil {
		t.Fatal("voyage did not begin")
	}
	h.processTicks(20)
	scene := d.scenes[p]
	if scene == nil || scene.ned == nil || scene.jenkins == nil {
		t.Fatal("voyage actors not spawned")
	}
	if len(starts) == 0 || starts[len(starts)-1].Variant != dsVoyageVariant {
		t.Fatalf("voyage transcript starts = %+v", starts)
	}
	// The clouds and Elvarg-overlay steps.
	dsAction(d, p, captainNedNPCID, "m7RQ3q")
	h.processTicks(5)
	dsAction(d, p, captainNedNPCID, "yVgKdy")
	h.processTicks(1)
	// The crash lands the player on Crandor at stage 9.
	dsAction(d, p, captainNedNPCID, "9r5-VW")
	h.processTicks(4)
	if d.quest.GetStage(p) != dsStageCrandor {
		t.Fatalf("stage after crash = %d, want %d", d.quest.GetStage(p), dsStageCrandor)
	}
	if p.Location() != dsCrashLanding {
		t.Fatalf("crash landing = %v, want %v", p.Location(), dsCrashLanding)
	}
	h.processTicks(5)
	if d.actions[p] != nil {
		t.Fatal("crash action not released")
	}
	if queue := p.MovementQueue(); queue != nil && queue.IsMovementBlocked() {
		t.Fatal("movement still blocked after the crash")
	}

	// Leaving Crandor without the wall unlocks the
	// shortcut by itself (map-square change).
	p.SetLocation(game.Location{X: 3222, Y: 3218, Z: 0})
	d.handleMapSquareChange(&plugins.PlayerMapSquareChangeEvent{Player: p})
	if p.GetAttribute(dsAttrShortcut) != true {
		t.Fatal("shortcut not unlocked after leaving Crandor")
	}

	// The Elvarg intro plays once, then the opening
	// drops straight into the lair.
	p.SetLocation(game.Location{X: 2833, Y: 3256, Z: 0})
	d.handleCrandorOpeningClick(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: dsCrandorOpeningID,
		Location: game.Location{X: 2833, Y: 3256, Z: 0},
	})
	if d.scenes[p] == nil {
		t.Fatal("Elvarg intro scene did not start")
	}
	h.processTicks(16)
	h.processTicks(4)
	if dsSaved(p, dsElvargSeenAttr) != 1 {
		t.Fatal("Elvarg seen attribute not set")
	}
	if p.Location() != dsCrandorLairTile {
		t.Fatalf("after intro = %v, want %v", p.Location(), dsCrandorLairTile)
	}
	d.handleCrandorOpeningClick(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: dsCrandorOpeningID,
		Location: game.Location{X: 2833, Y: 3256, Z: 0},
	})
	if d.scenes[p] != nil {
		t.Fatal("Elvarg intro replayed")
	}

	// Killing Elvarg cuts off her head.
	p.SetLocation(game.Location{X: 2849, Y: 9639, Z: 0})
	elvarg := game.NewNPC(elvargNPCID, game.Location{X: 2850, Y: 9638, Z: 0})
	d.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: elvarg, NpcID: elvargNPCID, Location: elvarg.Location(),
	})
	if dsSaved(p, dsElvargKilledAttr) != 1 {
		t.Fatal("Elvarg killed attribute not set")
	}
	if got := d.wireStage(dsStageCrandor, p); got != 9 {
		t.Fatalf("wire stage after kill = %d, want 9", got)
	}
	h.processTicks(11)
	if !dsHasItem(p, dsElvargsHeadItemID, 1) {
		t.Fatal("Elvarg's head not given")
	}
	if !sess.hasMessage("You cut off Elvarg's head as proof of your victory!") {
		t.Fatal("head-cut message not sent")
	}
	h.processTicks(10)
	if d.actions[p] != nil {
		t.Fatal("head-cut action not released")
	}

	// Oziach completes the quest: 2 QP, 18,650 Strength
	// and Defence XP, the head taken.
	if got := dsVariantOf(d, p, oziachNPCID); got !=
		"Dragon Slayer I/the-dragon-of-crandor-talking-to-oziach-after-slaying-elvarg" {
		t.Fatalf("Oziach after-kill variant = %s", got)
	}
	strBefore := p.Skills().Experience(game.SkillStrength)
	defBefore := p.Skills().Experience(game.SkillDefence)
	complete := dsAction(d, p, oziachNPCID, "0KEI_n")
	if !complete.Handled || d.quest.GetStage(p) != dsStageComplete {
		t.Fatalf("completion failed: stage = %d", d.quest.GetStage(p))
	}
	if dsQuestPoints(p) != 34 {
		t.Fatalf("quest points = %d, want 34", dsQuestPoints(p))
	}
	if got := p.Skills().Experience(game.SkillStrength) - strBefore; got < 18650 {
		t.Fatalf("Strength XP gained = %d, want >= 18650", got)
	}
	if got := p.Skills().Experience(game.SkillDefence) - defBefore; got < 18650 {
		t.Fatalf("Defence XP gained = %d, want >= 18650", got)
	}
	if dsHasItem(p, dsElvargsHeadItemID, 1) {
		t.Fatal("Elvarg's head not taken on completion")
	}
	if !d.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	// The platebody gate reads the completed stage.
	if q := h.rt.questByKey("dragon_slayer_i"); q == nil || !q.IsComplete(p) {
		t.Fatal("dragon_slayer_i answerer does not report complete")
	}
}
