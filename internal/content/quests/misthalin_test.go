package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

func mmVariantOf(m *misthalinMystery, p *game.Player, npcID int) string {
	choice := m.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if choice == nil {
		return ""
	}
	return choice.Page + "/" + choice.Variant
}

func mmLine(m *misthalinMystery, p *game.Player, npcID int, text string) *game.NpcDialogueLineEvent {
	event := &game.NpcDialogueLineEvent{Player: p, NPCID: npcID, Text: text}
	m.handleDialogueLine(event)
	return event
}

func mmAction(m *misthalinMystery, p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
	m.handleDialogueAction(event)
	return event
}

func mmCond(m *misthalinMystery, p *game.Player, text, stepID string) (bool, bool) {
	event := &plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: abigaleNPCID,
			Pages: []plugins.NpcDialoguePage{{Page: misthalinPage}},
		},
		Text: text, StepID: stepID, HasStepID: stepID != "",
	}
	answer := m.answerCondition(event)
	if answer == nil {
		return false, false
	}
	return *answer, true
}

func mmObject(m *misthalinMystery, p *game.Player, id, x, y, typ, face int) *plugins.ObjectInteractionEvent {
	event := &plugins.ObjectInteractionEvent{
		Player:   p,
		Object:   game.NewGameObject(id, game.Location{X: x, Y: y, Z: 0}, typ, face, nil),
		ObjectID: id,
		Location: game.Location{X: x, Y: y, Z: 0},
	}
	m.handleObjectInteraction(event)
	return event
}

func mmItemOnObject(m *misthalinMystery, p *game.Player, itemID, objectID, x, y int) *plugins.ItemOnObjectEvent {
	event := &plugins.ItemOnObjectEvent{
		Player:   p,
		Object:   game.NewGameObject(objectID, game.Location{X: x, Y: y, Z: 0}, 10, 0, nil),
		ObjectID: objectID,
		ItemID:   itemID,
		Location: game.Location{X: x, Y: y, Z: 0},
	}
	m.handleItemOnObject(event)
	return event
}

func mmButton(m *misthalinMystery, p *game.Player, group, child int) bool {
	return m.puzzleButton(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (group << 16) | child,
	})
}

// TestMisthalinStartBoatAndSid: the briefing, the
// rowboat crossing into the private manor, Sid's
// murder scene, the bucket, and entering the manor.
func TestMisthalinStartBoatAndSid(t *testing.T) {
	h := newHarness(t)
	m := h.rt.misthalin
	if m == nil {
		t.Fatal("Misthalin Mystery not registered")
	}
	registered := h.rt.quests
	if registered[len(registered)-1].def.Key != "shield_of_arrav" {
		t.Fatalf("last registered = %s, want shield_of_arrav",
			registered[len(registered)-1].def.Key)
	}
	var starts []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		starts = append(starts, req)
		req.Handled = true
	}
	var drops []int
	oldDrop := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, owner *game.Player) {
		drops = append(drops, item.ID())
	}
	defer func() { game.Hooks.DropGroundItem = oldDrop }()

	p, sess := newTestPlayer("mmstart")
	p.SetLocation(game.Location{X: 3240, Y: 3142, Z: 0})

	if got := mmVariantOf(m, p, abigaleNPCID); got !=
		"Misthalin Mystery/starting-out-talking-to-abigale-or-hewey" {
		t.Fatalf("Abigale variant = %s", got)
	}
	if got := mmVariantOf(m, p, sidNPCID); got != "" {
		t.Fatalf("Sid variant before briefing = %s, want fallthrough", got)
	}
	lines := m.journal(p, m.quest, 0, nil)
	if len(lines) != 4 || !strings.Contains(lines[0], "Abigale") {
		t.Fatalf("not-started journal = %v", lines)
	}
	// The rowboat refuses before the briefing.
	mmObject(m, p, rowboat9ID, 3241, 3142, 10, 0)
	if len(starts) != 1 ||
		starts[0].Variant != "starting-out-trying-to-use-the-rowboat-before-starting-the-quest" {
		t.Fatalf("rowboat refusal starts = %+v", starts)
	}
	if m.rowing[p] {
		t.Fatal("rowing before briefing")
	}

	// Start hook, then the briefing line.
	m.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: abigaleNPCID, Hook: misthalinStartHook,
	})
	if got := m.quest.GetStage(p); got != misthalinStageStarted {
		t.Fatalf("stage after start = %d", got)
	}
	if got := sess.GetVarbit(misthalinStageVarbit); got != misthalinStageStarted {
		t.Fatalf("stage varbit = %d", got)
	}
	line := mmLine(m, p, abigaleNPCID, "Okay, I'll see what I can do.")
	if line.Before == nil {
		t.Fatal("briefing line has no Before")
	}
	line.Before()
	if got := m.quest.GetStage(p); got != misthalinStageBriefed {
		t.Fatalf("stage after briefing = %d", got)
	}
	if got := mmVariantOf(m, p, heweyNPCID); !strings.HasSuffix(got, "-again") {
		t.Fatalf("Hewey variant after briefing = %s", got)
	}
	// The manor key grant + condition answers.
	if value, ok := mmCond(m, p, "If the player does not have the manor key:", ""); !ok || !value {
		t.Fatalf("manor-key condition = %v %v", value, ok)
	}
	action := mmAction(m, p, abigaleNPCID, "p7I0Im")
	if action.Box == nil || len(action.Box.Items) != 1 ||
		action.Box.Items[0] != manorKeyItemID {
		t.Fatalf("manor key box = %+v", action.Box)
	}
	if !mmHeld(p, manorKeyItemID) {
		t.Fatal("manor key not granted")
	}
	if value, _ := mmCond(m, p, "already has the key", "jv36xs"); !value {
		t.Fatal("already-has-key condition false with manor key")
	}

	// Board the rowboat: fade, teleport + island at
	// +2, controls back at +3.
	mmObject(m, p, rowboat9ID, 3241, 3142, 10, 0)
	if !m.rowing[p] || !p.MovementQueue().IsMovementBlocked() {
		t.Fatal("rowing controls not taken")
	}
	h.processTicks(2)
	if p.Location() != (game.Location{X: 1637, Y: 4802, Z: 0}) {
		t.Fatalf("island landing = %v", p.Location())
	}
	manor := m.island(p)
	if manor == nil || len(manor.actors) != len(islandActors) {
		t.Fatalf("manor actors = %v", manor)
	}
	if len(drops) != 1 || drops[0] != godswordPropItemID {
		t.Fatalf("godsword prop drops = %v", drops)
	}
	h.processTicks(3)
	if m.rowing[p] || p.MovementQueue().IsMovementBlocked() {
		t.Fatal("rowing controls not returned")
	}

	// Walking to the barrel triggers Sid's scene via
	// the area process; the ending line sets stage 20.
	p.SetLocation(game.Location{X: 1615, Y: 4830, Z: 0})
	m.processManor(manor)
	if manor.scene != "sid" || m.quest.GetStage(p) != misthalinStageSidScene {
		t.Fatalf("sid scene = %q stage %d", manor.scene, m.quest.GetStage(p))
	}
	if manor.actors[killerNPCID] == nil {
		t.Fatal("killer not spawned for sid scene")
	}
	h.processTicks(1)
	ending := mmLine(m, p, sidNPCID,
		"I wonder what it was that I saw fall into that barrel?")
	if ending.After == nil {
		t.Fatal("sid ending line has no After")
	}
	ending.After()
	if got := m.quest.GetStage(p); got != misthalinStageSidDead {
		t.Fatalf("stage after sid scene = %d", got)
	}
	if manor.scene != "" || manor.actors[killerNPCID] != nil {
		t.Fatal("sid scene not closed")
	}

	// Bucket: take, fill at the barrel, stage 25.
	mmObject(m, p, bucketColID, 1616, 4829, 10, 0)
	if !mmHeld(p, misthalinBucketID) {
		t.Fatal("bucket not taken")
	}
	mmItemOnObject(m, p, misthalinBucketID, rainwaterBarrelID, 1615, 4832)
	if got := m.quest.GetStage(p); got != misthalinStageBucketFilled {
		t.Fatalf("stage after fill = %d", got)
	}
	if !mmHeld(p, misthalinBucketWaterID) || mmHeld(p, misthalinBucketID) {
		t.Fatal("bucket not filled")
	}

	// Front door: key consumed, stage 30, crossing
	// queued north through the door tile.
	p.SetLocation(game.Location{X: 1636, Y: 4824, Z: 0})
	door := &doors.DoorToggleEvent{
		Player:   p,
		Object:   game.NewGameObject(largeDoor94ID, game.Location{X: 1636, Y: 4824, Z: 0}, 0, 1, nil),
		ObjectID: largeDoor94ID,
		Location: game.Location{X: 1636, Y: 4824, Z: 0},
	}
	m.claimQuestDoor(door)
	if !door.Handled {
		t.Fatal("front door not claimed")
	}
	if got := m.quest.GetStage(p); got != misthalinStageInsideManor {
		t.Fatalf("stage after entering = %d", got)
	}
	if mmHeld(p, manorKeyItemID) {
		t.Fatal("manor key not consumed")
	}
	if dest, ok := p.MovementQueue().GetDestination(); !ok || dest.Y != 4825 {
		t.Fatalf("crossing destination = %v %v", dest, ok)
	}
	h.processTicks(2)
	if len(h.objects) == 0 {
		t.Fatal("open door visuals not registered")
	}
}

// TestMisthalinRiddles: Tayten, the painting, candles,
// fuse/wall, Lacey, the piano interface, Mandy, the
// fireplace panel and the gem interface.
func TestMisthalinRiddles(t *testing.T) {
	h := newHarness(t)
	m := h.rt.misthalin
	var starts []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		starts = append(starts, req)
		req.Handled = true
	}
	oldDrop := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, owner *game.Player) {}
	defer func() { game.Hooks.DropGroundItem = oldDrop }()

	p, sess := newTestPlayer("mmriddles")
	p.SetLocation(game.Location{X: 1637, Y: 4802, Z: 0})
	m.quest.SetStage(p, misthalinStageInsideManor)
	manor := m.enterIsland(p)

	// Tayten's door plays her scene; ending sets 35.
	p.SetLocation(game.Location{X: 1635, Y: 4838, Z: 0})
	mmObject(m, p, door554ID, 1636, 4838, 0, 2)
	if manor.scene != "tayten" {
		t.Fatalf("tayten scene = %q", manor.scene)
	}
	h.processTicks(12)
	ending := mmLine(m, p, taytenNPCID, "What's this? A note? I guess I should read it.")
	ending.After()
	if got := m.quest.GetStage(p); got != misthalinStageTaytenDead {
		t.Fatalf("stage after tayten = %d", got)
	}

	// Note 1: take (grant action), read (stage 40,
	// group-70 strings), knife from the table, slash.
	mmObject(m, p, noteLoc3ID, 1639, 4838, 10, 0)
	mmAction(m, p, taytenNPCID, "-D_iey")
	if !mmHeld(p, note1ItemID) {
		t.Fatal("note 1 not granted")
	}
	read := &plugins.PluginItemActionEvent{Player: p, ItemID: note1ItemID, Option: "Read"}
	m.handleItemAction(read)
	if !read.Handled || m.quest.GetStage(p) != misthalinStageNote1Read {
		t.Fatalf("note read handled %v stage %d", read.Handled, m.quest.GetStage(p))
	}
	if len(sess.interfaces) == 0 || sess.interfaces[len(sess.interfaces)-1] != notesGroup {
		t.Fatalf("notes interface sends = %v", sess.interfaces)
	}
	if text, ok := sess.stringAt((notesGroup << 16) | 3); !ok ||
		text != "Isn't murder just a work of art?" {
		t.Fatalf("note line 1 = %q %v", text, ok)
	}
	if !mmButton(m, p, notesGroup, 104) {
		t.Fatal("notes close button not claimed")
	}
	mmObject(m, p, table258ID, 1630, 4830, 10, 0)
	h.processTicks(1)
	mmAction(m, p, killerNPCID, "ySyaiG")
	if !mmHeld(p, misthalinKnifeID) {
		t.Fatal("knife not granted")
	}
	mmItemOnObject(m, p, misthalinKnifeID, painting24ID, 1630, 4831)
	if m.quest.GetStage(p) != misthalinStageNote1Read {
		t.Fatal("wrong painting advanced the stage")
	}
	mmItemOnObject(m, p, misthalinKnifeID, painting22ID, 1630, 4831)
	if got := m.quest.GetStage(p); got != misthalinStagePaintingSlashed {
		t.Fatalf("stage after slash = %d", got)
	}
	mmAction(m, p, killerNPCID, "AyZSfz")
	if !mmHeld(p, rubyKeyItemID) {
		t.Fatal("ruby key not granted")
	}

	// Ruby door: locked without the key in hand is
	// covered by the key-use path; wrong key refuses,
	// right key + unlock action sets stage 50.
	p.Inventory().DeleteNumber(rubyKeyItemID, 1)
	p.SetLocation(game.Location{X: 1640, Y: 4828, Z: 0})
	mmObject(m, p, door558ID, 1640, 4828, 0, 2)
	if !sess.hasMessage("The door is securely locked.") {
		t.Fatal("ruby door did not refuse without key")
	}
	p.Inventory().Adds(emeraldKeyItemID, 1)
	mmItemOnObject(m, p, emeraldKeyItemID, door558ID, 1640, 4828)
	if m.quest.GetStage(p) != misthalinStagePaintingSlashed {
		t.Fatal("wrong key advanced the stage")
	}
	p.Inventory().DeleteNumber(emeraldKeyItemID, 1)
	p.Inventory().Adds(rubyKeyItemID, 1)
	mmObject(m, p, door558ID, 1640, 4828, 0, 2)
	unlock := mmAction(m, p, killerNPCID, "i5vdZV")
	if !unlock.Handled || unlock.Text != "You use the ruby key to unlock the door." {
		t.Fatalf("unlock action = %+v", unlock)
	}
	if got := m.quest.GetStage(p); got != misthalinStageRubyRoomOpen {
		t.Fatalf("stage after ruby door = %d", got)
	}
	if mmHeld(p, rubyKeyItemID) {
		t.Fatal("ruby key not consumed")
	}

	// Tinderbox from the shelves, four candles.
	mmObject(m, p, shelves92ID, 1641, 4830, 10, 0)
	mmAction(m, p, killerNPCID, "kJcYsv")
	if !mmHeld(p, misthalinTinderboxID) {
		t.Fatal("tinderbox not granted")
	}
	for i, placement := range []int{29652, 29653, 29654, 29655} {
		event := &plugins.ItemOnObjectEvent{
			Player:   p,
			Object:   game.NewGameObject(placement, game.Location{X: 1642, Y: 4830 + i, Z: 0}, 10, 0, nil),
			ObjectID: placement,
			ItemID:   misthalinTinderboxID,
			Location: game.Location{X: 1642, Y: 4830 + i, Z: 0},
		}
		// No definition seam in the harness: dispatch on
		// the resolved id directly, as the live
		// definition resolution would present it.
		m.lightCandle(p, placement, event.Location)
		if got := sess.GetVarbit(4039 + i); got != 1 {
			t.Fatalf("candle varbit %d = %d", 4039+i, got)
		}
	}
	if got := m.quest.GetStage(p); got != misthalinStageCandlesLit {
		t.Fatalf("stage after candles = %d", got)
	}
	if mask := attrInt(p.GetAttribute(misthalinCandlesAttr)); mask != 15 {
		t.Fatalf("candle mask = %d", mask)
	}

	// Fuse, then the wall explosion in process.
	mmItemOnObject(m, p, misthalinTinderboxID, fuseBarrelID, 1645, 4829)
	if got := m.quest.GetStage(p); got != misthalinStageFuseLit {
		t.Fatalf("stage after fuse = %d", got)
	}
	p.SetLocation(game.Location{X: 1639, Y: 4829, Z: 0})
	m.processManor(manor)
	h.processTicks(5)
	if got := m.quest.GetStage(p); got != misthalinStageWallBlown {
		t.Fatalf("stage after explosion = %d", got)
	}
	// Climb the damaged wall east.
	p.SetLocation(game.Location{X: 1647, Y: 4829, Z: 0})
	mmObject(m, p, damagedWall4ID, 1647, 4829, 10, 0)
	h.processTicks(4)
	if p.Location().X != 1648 {
		t.Fatalf("climb landing = %v", p.Location())
	}

	// Lacey's scene at the tree, note 2, piano.
	p.SetLocation(game.Location{X: 1631, Y: 4849, Z: 0})
	mmObject(m, p, deadTree26ID, 1632, 4850, 10, 0)
	if manor.scene != "lacey" {
		t.Fatalf("lacey scene = %q", manor.scene)
	}
	ending = mmLine(m, p, laceyNPCID,
		"That monster! I have to stop them! Let's see what that new note says.")
	ending.After()
	if got := m.quest.GetStage(p); got != misthalinStageLaceyDead {
		t.Fatalf("stage after lacey = %d", got)
	}
	mmAction(m, p, laceyNPCID, "Qund0e")
	m.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: note2ItemID, Option: "Read",
	})
	if got := m.quest.GetStage(p); got != misthalinStageNote2Read {
		t.Fatalf("stage after note 2 = %d", got)
	}

	// Piano interface: open, wrong code resets, right
	// code (D E A D) solves.
	mmObject(m, p, piano9ID, 1630, 4850, 10, 0)
	if m.puzzleOpen[p] != pianoGroup {
		t.Fatal("piano interface not open")
	}
	press := func(note byte) {
		// First octave keys: C=20 D=21 E=22 F=23 G=24 A=25 B=26.
		child := map[byte]int{'C': 20, 'D': 21, 'E': 22, 'F': 23, 'G': 24, 'A': 25, 'B': 26}[note]
		if !mmButton(m, p, pianoGroup, child) {
			t.Fatalf("piano button %c not claimed", note)
		}
	}
	press('C')
	if got := sess.GetVarbit(4049); got != 1 {
		t.Fatalf("piano progress varbit = %d", got)
	}
	press('D')
	if got := sess.GetVarbit(4044); got != 1 {
		t.Fatalf("piano D varbit = %d", got)
	}
	press('E')
	press('F')
	if m.quest.GetStage(p) != misthalinStageNote2Read || m.puzzleOpen[p] != 0 {
		t.Fatal("wrong piano code did not reset")
	}
	if !sess.hasMessage("There is a clicking sound as the lock on the piano's compartment resets.") {
		t.Fatal("piano reset message missing")
	}
	mmObject(m, p, piano9ID, 1630, 4850, 10, 0)
	for _, note := range []byte{'D', 'E', 'A', 'D'} {
		press(note)
	}
	if got := m.quest.GetStage(p); got != misthalinStagePianoSolved {
		t.Fatalf("stage after piano = %d", got)
	}
	mmAction(m, p, mandyNPCID, "Wh5PPN")
	if !mmHeld(p, emeraldKeyItemID) {
		t.Fatal("emerald key not granted")
	}

	// Emerald door, Mandy's kitchen scene, note 3.
	p.SetLocation(game.Location{X: 1633, Y: 4837, Z: 0})
	mmObject(m, p, door559ID, 1633, 4837, 0, 0)
	mmAction(m, p, killerNPCID, "i5vdZV")
	if got := m.quest.GetStage(p); got != misthalinStageEmeraldRoomOpen {
		t.Fatalf("stage after emerald door = %d", got)
	}
	p.SetLocation(game.Location{X: 1630, Y: 4840, Z: 0})
	mmObject(m, p, door560ID, 1631, 4840, 0, 2)
	if manor.scene != "mandy" {
		t.Fatalf("mandy scene = %q", manor.scene)
	}
	h.processTicks(4)
	ending = mmLine(m, p, mandyNPCID,
		"Another note. This guy really likes playing games, but this is a game he won't win!")
	ending.After()
	if got := m.quest.GetStage(p); got != misthalinStageMandyDead {
		t.Fatalf("stage after mandy = %d", got)
	}
	mmAction(m, p, mandyNPCID, "w3FghJ")
	m.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: note3ItemID, Option: "Read",
	})
	if got := m.quest.GetStage(p); got != misthalinStageNote3Read {
		t.Fatalf("stage after note 3 = %d", got)
	}

	// Knife on the fireplace reveals the panel; the
	// gem interface solves in order.
	mmItemOnObject(m, p, misthalinKnifeID, fireplace24ID, 1625, 4845)
	if got := m.quest.GetStage(p); got != misthalinStagePanelRevealed {
		t.Fatalf("stage after fireplace = %d", got)
	}
	mmObject(m, p, fireplace25ID, 1625, 4845, 10, 0)
	if m.puzzleOpen[p] != gemGroup {
		t.Fatal("gem interface not open")
	}
	flip := func(child int) {
		if !mmButton(m, p, gemGroup, child) {
			t.Fatalf("gem button %d not claimed", child)
		}
	}
	flip(15) // Ruby first: wrong order overall.
	if got := sess.GetVarbit(4056); got != 1 {
		t.Fatalf("ruby gem varbit = %d", got)
	}
	for _, child := range []int{19, 3, 11, 23, 7} {
		flip(child)
	}
	if m.quest.GetStage(p) != misthalinStagePanelRevealed || m.puzzleOpen[p] != 0 {
		t.Fatal("wrong gem code did not reset")
	}
	mmObject(m, p, fireplace25ID, 1625, 4845, 10, 0)
	for _, child := range []int{19, 3, 11, 23, 7, 15} {
		flip(child)
	}
	if got := m.quest.GetStage(p); got != misthalinStageGemPanelSolved {
		t.Fatalf("stage after gem panel = %d", got)
	}
	if !sess.hasMessage("There is a clicking sound as the compartment in the fireplace unlocks.") {
		t.Fatal("gem unlock message missing")
	}
	mmAction(m, p, killerNPCID, "AvBeLS")
	if !mmHeld(p, sapphireKeyItemID) {
		t.Fatal("sapphire key not granted")
	}
	_ = starts
}

// TestMisthalinShowdownAndReward: the intro, mirror
// fight, reveal, Abigale fight, rescue, and completion
// with the gem/Crafting reward.
func TestMisthalinShowdownAndReward(t *testing.T) {
	h := newHarness(t)
	m := h.rt.misthalin
	h.startHandled = func(req *game.StartNamedRequest) { req.Handled = true }
	var drops []int
	oldDrop := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, owner *game.Player) {
		drops = append(drops, item.ID())
	}
	defer func() { game.Hooks.DropGroundItem = oldDrop }()

	p, sess := newTestPlayer("mmshowdown")
	p.SetLocation(game.Location{X: 1625, Y: 4827, Z: 0})
	m.quest.SetStage(p, misthalinStageGemPanelSolved)
	manor := m.enterIsland(p)
	p.Inventory().Adds(sapphireKeyItemID, 1)

	// Sapphire door unlocks to 110 and crosses; the
	// process trigger then plays the intro.
	mmObject(m, p, door561ID, 1626, 4828, 0, 2)
	mmAction(m, p, killerNPCID, "i5vdZV")
	if got := m.quest.GetStage(p); got != misthalinStageSapphireRoomOpen {
		t.Fatalf("stage after sapphire door = %d", got)
	}
	p.SetLocation(game.Location{X: 1625, Y: 4827, Z: 0})
	m.processManor(manor)
	if manor.scene != "intro" {
		t.Fatalf("intro scene = %q", manor.scene)
	}
	h.processTicks(6)
	intro := mmLine(m, p, killerNPCID, "So, this is the end of the line for you.")
	if intro.After == nil {
		t.Fatal("intro line has no After")
	}
	intro.After()
	if !manor.fighting || m.quest.GetStage(p) != misthalinStageFightScene {
		t.Fatalf("fighting %v stage %d", manor.fighting, m.quest.GetStage(p))
	}
	mirror := manor.actors[mirrorNPCID]
	if mirror == nil || manor.actors[knifeReactionID] == nil {
		t.Fatal("mirror/reaction actors missing")
	}

	// Push the mirror north, then reflect three knives
	// from the north wardrobe.
	p.SetLocation(game.Location{X: 1622, Y: 4827, Z: 0})
	push := &plugins.NpcInteractionEvent{Player: p, NPC: mirror, Action: "Push"}
	if !m.pushMirror(push) {
		t.Fatal("mirror push not claimed")
	}
	if mirror.Location() != (game.Location{X: 1622, Y: 4829, Z: 0}) {
		t.Fatalf("mirror after push = %v", mirror.Location())
	}
	if manor.mirrorDirection != [2]int{0, 1} {
		t.Fatalf("mirror direction = %v", manor.mirrorDirection)
	}
	h.processTicks(1)
	for i := 0; i < 3; i++ {
		manor.warning = wardrobes[0] // 1622,4834 north of the mirror
		m.throwKnife(manor)
		h.processTicks(6)
	}
	if manor.reflections != 3 {
		t.Fatalf("reflections = %d", manor.reflections)
	}
	if got := m.quest.GetStage(p); got != misthalinStageBossBeaten {
		t.Fatalf("stage after fight = %d", got)
	}
	if manor.scene != "reveal" {
		t.Fatalf("reveal scene = %q", manor.scene)
	}
	if len(sess.projectiles) == 0 {
		t.Fatal("no knife projectiles sent")
	}
	h.processTicks(6)
	reveal := mmLine(m, p, killerNPCID,
		"This could be my chance to take advantage of the situation...")
	reveal.After()
	if got := m.quest.GetStage(p); got != misthalinStageHeweyDead {
		t.Fatalf("stage after reveal = %d", got)
	}

	// Talk-to is consumed; Fight needs the knife.
	if !m.finishedShowdown(&plugins.NpcInteractionEvent{Player: p}) {
		t.Fatal("finished showdown Talk-to not consumed")
	}
	var starts []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		starts = append(starts, req)
		req.Handled = true
	}
	if !m.fightAbigale(&plugins.NpcInteractionEvent{Player: p}) {
		t.Fatal("fight not claimed")
	}
	if starts[len(starts)-1].Variant !=
		"showdown-fighting-abigale-attempt-to-fight-abigale-without-wielding-a-weapon" {
		t.Fatalf("unarmed fight variant = %s", starts[len(starts)-1].Variant)
	}
	p.Equipment().Set(game.WeaponSlot, game.NewItem(killerKnifeItemID, 1))
	m.fightAbigale(&plugins.NpcInteractionEvent{Player: p})
	if starts[len(starts)-1].Variant !=
		"showdown-fighting-abigale-fight-abigale-while-wielding-the-killer-s-knife" {
		t.Fatalf("knife fight variant = %s", starts[len(starts)-1].Variant)
	}

	// The rescue scene: Abigale killed line, knife
	// removed, Mandy waiting outside.
	m.quest.SetStage(p, misthalinStageAbigaleKilled)
	p.SetLocation(game.Location{X: 1625, Y: 4827, Z: 0})
	mmObject(m, p, door561ID, 1626, 4828, 0, 2)
	if manor.scene != "rescue" {
		t.Fatalf("rescue scene = %q", manor.scene)
	}
	h.processTicks(7)
	mmAction(m, p, mandyNPCID, "DWcgf8")
	done := mmAction(m, p, mandyNPCID, "JzkmeZ")
	if done.Box == nil || !done.Box.Statement {
		t.Fatalf("rescue end box = %+v", done.Box)
	}
	if got := m.quest.GetStage(p); got != misthalinStageMandyWaiting {
		t.Fatalf("stage after rescue = %d", got)
	}
	if p.Equipment().Get(game.WeaponSlot).ID() == killerKnifeItemID {
		t.Fatal("killer knife not removed")
	}
	if m.mandyByPlayer[p] == nil {
		t.Fatal("Mandy not spawned outside")
	}
	if got := mmVariantOf(m, p, mandy2NPCID); got !=
		"Misthalin Mystery/finishing-up" {
		t.Fatalf("Mandy variant = %s", got)
	}

	// Completion: 1 QP, 600 Crafting XP, three gems.
	xpBefore := p.Skills().Experience(game.SkillCrafting)
	complete := mmAction(m, p, mandy2NPCID, "7jM3EA")
	if !complete.Handled || !complete.End {
		t.Fatalf("complete action = %+v", complete)
	}
	if !m.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := sess.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got < xpBefore+600 {
		t.Fatalf("crafting xp = %d, want >= %d", got, xpBefore+600)
	}
	for _, gem := range []int{uncutRubyItemID, uncutEmeraldItemID, uncutSapphireItemID} {
		if !mmHeld(p, gem) {
			t.Fatalf("reward gem %d missing", gem)
		}
	}
	if len(sess.jingles) == 0 || sess.jingles[len(sess.jingles)-1] != misthalinJingle {
		t.Fatalf("jingles = %v", sess.jingles)
	}
	lines := m.journal(p, m.quest, misthalinStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
	if got := mmVariantOf(m, p, mandy2NPCID); got !=
		"Misthalin Mystery/finishing-up-talking-to-mandy-again" {
		t.Fatalf("post-quest Mandy variant = %s", got)
	}
	_ = drops
}

// TestMisthalinLoginLogoutAndProp: candle restore,
// transient stage resets, godsword protection, and
// logout cleanup.
func TestMisthalinLoginLogoutAndProp(t *testing.T) {
	h := newHarness(t)
	m := h.rt.misthalin
	h.startHandled = func(req *game.StartNamedRequest) { req.Handled = true }
	oldDrop := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, owner *game.Player) {}
	defer func() { game.Hooks.DropGroundItem = oldDrop }()

	p, sess := newTestPlayer("mmlogin")
	p.SetLocation(game.Location{X: 1625, Y: 4827, Z: 0})
	m.quest.SetStage(p, misthalinStageFightScene)
	p.SetAttribute(misthalinCandlesAttr, 0b0101)
	m.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if got := m.quest.GetStage(p); got != misthalinStageSapphireRoomOpen {
		t.Fatalf("login stage reset = %d", got)
	}
	if sess.GetVarbit(4039) != 1 || sess.GetVarbit(4040) != 0 ||
		sess.GetVarbit(4041) != 1 || sess.GetVarbit(4042) != 0 {
		t.Fatalf("candle varbits = %d %d %d %d",
			sess.GetVarbit(4039), sess.GetVarbit(4040),
			sess.GetVarbit(4041), sess.GetVarbit(4042))
	}
	if m.island(p) == nil {
		t.Fatal("login inside the manor did not enter the island")
	}

	// The godsword prop refuses pickup, take and
	// telegrab.
	prop := &game.ItemOnGround{
		ItemID: godswordPropItemID, Amount: 1, Position: godswordPropTile,
	}
	pickup := &plugins.GroundItemPickupEvent{Player: p, GroundItem: prop}
	m.protectGodswordPickup(pickup)
	if !pickup.Handled {
		t.Fatal("prop pickup not refused")
	}
	take := &listeners.GroundItemsTakeEvent{Player: p, GroundItem: prop, Allow: true}
	m.protectGodswordTake(take)
	if take.Allow {
		t.Fatal("prop take not refused")
	}
	grab := &listeners.TelekineticGrabCheckEvent{Player: p, GroundItem: prop, Allow: true}
	m.protectGodswordTelegrab(grab)
	if grab.Allow {
		t.Fatal("prop telegrab not refused")
	}
	other := &plugins.GroundItemPickupEvent{
		Player: p,
		GroundItem: &game.ItemOnGround{
			ItemID: uncutRubyItemID, Amount: 1, Position: godswordPropTile,
		},
	}
	m.protectGodswordPickup(other)
	if other.Handled {
		t.Fatal("unrelated pickup refused")
	}

	// Scene protection claims world input.
	manor := m.island(p)
	manor.scene = "sid"
	input := &plugins.WorldInputEvent{Player: p}
	m.protectSceneWorldInput(input)
	if !input.Handled {
		t.Fatal("world input during scene not claimed")
	}
	manor.scene = ""

	// Logout leaves the island and clears session maps.
	m.handleLogout(&plugins.PlayerLogoutEvent{Player: p})
	if m.island(p) != nil {
		t.Fatal("island not left on logout")
	}
	if _, ok := m.litCandles[p]; ok {
		t.Fatal("candle session state not cleared")
	}
}
