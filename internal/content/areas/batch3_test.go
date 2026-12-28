package areas

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/prayer"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestCatacombsExitsAndBoneRestore(t *testing.T) {
	s := testState()
	p, _ := newPlayer(game.Location{X: 1700, Y: 10000})
	s.cataOpenExit(p, cataExits[0])
	s.cataOpenExit(p, cataExits[0])
	if got := attrStringList(p, cataExitsAttr); len(got) != 1 || got[0] != "cata_hole3" {
		t.Fatalf("exits = %v", got)
	}
	// Enter refuses an unopened entrance, claims an opened one.
	ev := &plugins.ObjectInteractionEvent{Player: p, Location: cataExits[1].entrance}
	if s.cataEnter(ev) {
		t.Fatal("unopened entrance claimed")
	}
	ev.Location = cataExits[0].entrance
	if !s.cataEnter(ev) {
		t.Fatal("opened entrance refused")
	}
	// Bone restore only inside bounds.
	req := &prayer.BoneRestoreRequest{Player: p, Points: 4}
	if inCatacombs(p.Location()) {
		req.Restore = max(req.Restore, req.Points)
	}
	if req.Restore != 4 {
		t.Fatalf("restore = %d", req.Restore)
	}
	if inCatacombs(game.Location{X: 3200, Y: 3200}) {
		t.Fatal("Lumbridge in catacombs")
	}
	// Giants' Den arrival opens its passage.
	s.cataArrived(map[string]any{"player": p, "location": cataGiantsDen.vine})
	if got := attrStringList(p, cataExitsAttr); len(got) != 2 {
		t.Fatalf("exits after giants den = %v", got)
	}
	// Statue handlers refuse other statues.
	if s.cataInvestigate(&plugins.ObjectInteractionEvent{
		Player: p, Location: game.Location{X: 3200, Y: 3200}}) {
		t.Fatal("foreign statue claimed")
	}
}

func TestColossalWyrmSpawnAndScoop(t *testing.T) {
	s := testState() // rand 0: spawn always, rolls minimum
	p, sess := newPlayer(game.Location{X: 1655, Y: 2918, Z: 1})
	var emitted []string
	s.emit = func(name string, payload any) { emitted = append(emitted, name) }
	s.wyrmSpawn(&agility.LapEvent{Player: p, Course: "wyrm-basic"})
	if got := s.wyrmMarkerOf(p); got != 1 {
		t.Fatalf("marker = %d, want 1", got)
	}
	s.wyrmSpawn(&agility.LapEvent{Player: p, Course: "gnome"})
	if got := s.wyrmMarkerOf(p); got != 1 {
		t.Fatalf("marker after foreign lap = %d", got)
	}
	// Wrong obstacle leaves the marker; tightrope scoops it.
	s.wyrmScoop(&agility.ObstacleEvent{Player: p, ObjectID: 55184})
	if s.wyrmMarkerOf(p) != 1 {
		t.Fatal("marker scooped by wrong obstacle")
	}
	s.wyrmScoop(&agility.ObstacleEvent{Player: p, ObjectID: 55180})
	if s.wyrmMarkerOf(p) != 0 {
		t.Fatal("marker not cleared")
	}
	if got := p.Inventory().GetAmount(termitesID); got != 11 {
		t.Fatalf("termites = %d, want 11", got)
	}
	if got := p.Inventory().GetAmount(boneShardsID); got != 22 {
		t.Fatalf("shards = %d, want 22", got)
	}
	joined := strings.Join(sess.messages, "|")
	if !strings.Contains(joined, "scoop up <col=ff3045>11 termites</col>") ||
		!strings.Contains(joined, "22 piles of bone shards") {
		t.Fatalf("messages = %v", sess.messages)
	}
	found := false
	for _, name := range emitted {
		if name == "agility:course-find-taken" {
			found = true
		}
	}
	if !found {
		t.Fatalf("emitted = %v", emitted)
	}
	if wyrmSpawnChance < 0.34 || wyrmSpawnChance > 0.36 {
		t.Fatalf("spawn chance = %f", wyrmSpawnChance)
	}
}

func TestDorgeshLampsPartsAndBits(t *testing.T) {
	if lampPartOf(5300, 0) != "0:south" || lampPartOf(5312, 2) != "2:north" {
		t.Fatal("partOf wrong")
	}
	if lampOpposite("1:north") != "1:south" {
		t.Fatal("opposite wrong")
	}
	lamps := []lampInfo{
		{name: "a", bit: 3, part: "0:south"},
		{name: "b", bit: 5, part: "0:south"},
		{name: "c", bit: 3, part: "0:north"}, // shares a's bit
		{name: "d", bit: 7, part: "0:north"},
	}
	// South view: a broken sets bit3; d (unused bit) sets bit7;
	// c hidden behind a's bit.
	if got := lampVarbitValueFrom(lamps, []string{"a", "c", "d"}, "0:south"); got != (1<<3)|(1<<7) {
		t.Fatalf("south value = %b", got)
	}
	if got := lampVarbitValueFrom(lamps, []string{"b"}, "0:north"); got != 1<<5 {
		t.Fatalf("north value = %b", got)
	}
	if len(lampTiles) != 64 {
		t.Fatal("lamp count")
	}
	if groupThousands(1234567) != "1,234,567" || groupThousands(50) != "50" {
		t.Fatal("grouping wrong")
	}
}

func TestMorUiRekCasteAndTitle(t *testing.T) {
	p, _ := newPlayer(game.Location{X: 2450, Y: 5150})
	p.Skills().SetLevel(game.SkillMagic, 99)
	p.Skills().SetLevel(game.SkillPrayer, 99)
	if morCaste(p) != "Mej" || morTitle(p) != "JalYt-Mej" {
		t.Fatalf("caste/title = %s %s", morCaste(p), morTitle(p))
	}
	p.SetAttribute(morAccessAttr, true)
	if morTitle(p) != "JalYt-Mej-Xo" {
		t.Fatalf("title = %s", morTitle(p))
	}
	p.SetAttribute("inferno:completions", 1)
	if morTitle(p) != "JalYt-Mej-Kal" {
		t.Fatalf("title = %s", morTitle(p))
	}
	if got := morFillGuarded("Help JalYt-[TzHaar caste]-Xo-Name?", "JalYt-Mej-Xo"); got != "Help JalYt-Mej-Xo-Name?" {
		t.Fatalf("fill = %q", got)
	}
	champion := "JalYt-Hur-[TzHaar caste]-[champion's name] won"
	if got := morFillGuarded(champion, "JalYt-Mej"); got != champion {
		t.Fatalf("champion fill = %q", got)
	}
	if got := morFillGuarded("What's a '[TzHaar caste]'?", "JalYt-Ket"); got != "What's a 'JalYt-Ket'?" {
		t.Fatalf("menu fill = %q", got)
	}
	// Fire cape in inventory counts.
	p.Inventory().Adds(6570, 1)
	if !morHasFireCape(p) {
		t.Fatal("cape not seen")
	}
}

func TestMorUiRekVentDoorGate(t *testing.T) {
	s := testState()
	s.ventPasses = map[*game.Player]*ventPass{}
	door := game.NewGameObject(1, game.Location{X: 2436, Y: 5120}, 0, 0, nil)
	p, sess := newPlayer(game.Location{X: 2436, Y: 5121})
	ev := &plugins.ObjectInteractionEvent{Player: p, Object: door, Location: door.Location()}
	if !s.morPassVentDoor(ev) {
		t.Fatal("vent pass refused")
	}
	if len(sess.messages) != 1 || !strings.Contains(sess.messages[0], "fire cape") {
		t.Fatalf("messages = %v", sess.messages)
	}
	// With access the pass queues steps through.
	p.SetAttribute(morAccessAttr, true)
	if !s.morPassVentDoor(ev) {
		t.Fatal("access pass refused")
	}
	if s.ventPasses[p] == nil || s.ventPasses[p].towards != -1 {
		t.Fatalf("pass = %+v", s.ventPasses[p])
	}
}

func TestWerewolfTrapdoorAndStick(t *testing.T) {
	s := testState()
	p, sess := newPlayer(game.Location{X: 3543, Y: 3465})
	// No ring: guard refusal, no replacement.
	objects := newFakeObjects()
	s.objects = objects
	trapdoor := game.NewGameObject(wereTrapdoor, game.Location{X: 3543, Y: 3464}, 10, 0, nil)
	ev := &plugins.ObjectInteractionEvent{Player: p, Object: trapdoor, ObjectID: wereTrapdoor}
	// Open handler is registered on the plugin; exercise its logic
	// through wearsCharos + replacement helper.
	if wearsCharos(p) {
		t.Fatal("ringless player wears charos")
	}
	p.Equipment().Set(game.RingSlot, game.NewItem(6465, 1))
	if !wearsCharos(p) {
		t.Fatal("charos (a) not seen")
	}
	s.wereReplaceTrapdoor(ev, wereTrapdoorOpen)
	if len(objects.registered) != 1 || objects.registered[0].ID() != wereTrapdoorOpen {
		t.Fatalf("registered = %v", objects.registered)
	}
	// Ladder claim removes sticks and emits climbUp.
	p.Inventory().Adds(wereStickID, 2)
	var emitted []string
	s.emit = func(name string, payload any) { emitted = append(emitted, name) }
	req := &ladders.ClimbClaimEvent{Player: p, ObjectID: wereLadder}
	s.wereClaimClimb(req)
	if !req.Handled || p.Inventory().GetAmount(wereStickID) != 0 {
		t.Fatal("ladder claim failed")
	}
	if len(emitted) != 1 || emitted[0] != "ladders:climbUp" {
		t.Fatalf("emitted = %v", emitted)
	}
	if len(sess.messages) == 0 || sess.messages[len(sess.messages)-1] != wereStickRemoved {
		t.Fatalf("messages = %v", sess.messages)
	}
}

func TestSkullballExperienceAndRoll(t *testing.T) {
	if skullExperience(0) != 750 || skullExperience(240) != 750 ||
		skullExperience(243) != 742 || skullExperience(100000) != 0 {
		t.Fatal("experience curve wrong")
	}
	s := testState()
	s.skullGames = map[*game.Player]*skullGame{}
	p, _ := newPlayer(game.Location{X: 3555, Y: 9869})
	ball := game.NewNPC(9999, game.Location{X: 3555, Y: 9870})
	ball.SetRegistered(true)
	gameState := &skullGame{npc: ball, dir: [2]int{0, 1}, left: 1}
	s.skullGames[p] = gameState
	var goals []int
	s.emit = func(name string, payload any) {
		if ev, ok := payload.(*skullGoalEvent); ok {
			goals = append(goals, ev.Goal)
		}
	}
	// Ball on goal 1 tile rolling north out of it: no score
	// (score is entering). Move it south of the goal first.
	ball.SetLocation(game.Location{X: 3555, Y: 9869})
	s.skullRoll()
	if gameState.scored != 1 || len(goals) != 1 || goals[0] != 1 {
		t.Fatalf("scored = %d goals = %v", gameState.scored, goals)
	}
	if !gameState.hasStarted {
		t.Fatal("timer not started")
	}
	// Wrong direction into a goal does not score.
	gameState.dir = [2]int{0, -1}
	gameState.left = 1
	ball.SetLocation(game.Location{X: 3556, Y: 9884})
	s.skullRoll()
	if gameState.scored != 1 {
		t.Fatalf("scored = %d after wrong-way", gameState.scored)
	}
	// Kick requires cardinal adjacency.
	ev := &plugins.NpcInteractionEvent{Player: p, NPC: ball}
	p.SetLocation(game.Location{X: 3556, Y: 9882})
	ball.SetLocation(game.Location{X: 3556, Y: 9883})
	if !s.skullKick(ev, 4) || gameState.left != 4 || gameState.dir != [2]int{0, 1} {
		t.Fatalf("kick state = %+v", gameState)
	}
	p.SetLocation(game.Location{X: 3550, Y: 9882})
	s.skullKick(ev, 9)
	if gameState.left != 4 {
		t.Fatal("distant kick accepted")
	}
	// Pronoun fill.
	if got := skullPronounText("[He shoots/She shoots/They shoot]!", p); !strings.HasSuffix(got, "shoots!") && !strings.HasSuffix(got, "shoot!") {
		t.Fatalf("pronoun = %q", got)
	}
	// Trainer lines from transcript data.
	s.dialogues = &definition.DialogueData{Records: map[string]*definition.TranscriptRecord{
		"Skullball Trainer": {Variants: map[string][]definition.DialogueStep{
			"goal": {{Type: "random", Options: []definition.DialogueOptionStep{
				{Steps: []definition.DialogueStep{{NPCText: "Nice!", HasNPC: true}}},
			}}},
		}},
	}}
	if lines := s.skullTrainerLines("goal"); len(lines) != 1 || lines[0] != "Nice!" {
		t.Fatalf("lines = %v", lines)
	}
}

func TestBarrierCrossingGeometry(t *testing.T) {
	// Face 3 (temple barrier): lies east-west, town south.
	b := barrier{loc: game.Location{X: 3659, Y: 3508}, face: 3}
	path := barrierCrossing(b, 3659, 3507, 0)
	if len(path) != 2 || path[0] != (game.Location{X: 3659, Y: 3508}) ||
		path[1] != (game.Location{X: 3659, Y: 3509}) {
		t.Fatalf("path = %v", path)
	}
	// Upstream entering(): face 3 counts the south start tile.
	if barrierEntering(b, 3659, 3507) || !barrierEntering(b, 3659, 3509) {
		t.Fatal("entering wrong for face 3")
	}
	if barrierCrossing(b, 3659, 3506, 0) != nil {
		t.Fatal("distant crossing accepted")
	}
	// Face 0: lies north-south.
	b = barrier{loc: game.Location{X: 3500, Y: 3500}, face: 0}
	path = barrierCrossing(b, 3501, 3501, 0)
	if len(path) != 2 || path[1] != (game.Location{X: 3499, Y: 3501}) {
		t.Fatalf("path = %v", path)
	}
	if !barrierEntering(b, 3501, 3501) {
		t.Fatal("entering wrong for face 0")
	}
	if starts := barrierStartTiles(b); len(starts) != 4 {
		t.Fatal("start tiles")
	}
}

func TestFossilStorageHelpers(t *testing.T) {
	if fossilAttr("fossil_small_1") != "fossil-storage:small-1" ||
		fossilAttr("fossil_rare_unid") != "fossil-storage:rare-unid" {
		t.Fatal("attr names wrong")
	}
	if len(fossilNames) != 30 {
		t.Fatal("fossil count")
	}
	if fossilAmountFor(1) != 1 || fossilAmountFor(2) != 5 ||
		fossilAmountFor(3) != 10 || fossilAmountFor(4) < 510 {
		t.Fatal("amounts wrong")
	}
	// PIN guard: locked answer blocks, resume recorded.
	s := testState()
	p, _ := newPlayer(game.Location{X: 3760, Y: 3880})
	resumed := false
	s.emit = func(name string, payload any) {
		if name == "bank-pin:guard" {
			m := payload.(map[string]any)
			if m["feature"] != "fossil-storage" {
				t.Errorf("feature = %v", m["feature"])
			}
			m["locked"] = true
		}
	}
	if !s.fossilPinLocked(p, func() { resumed = true }) || resumed {
		t.Fatal("pin guard not locked")
	}
	// Kit query fail-closed without an answerer.
	s.emit = func(string, any) {}
	if s.fossilHasKit(p) {
		t.Fatal("kit answered without producer")
	}
	// Bench build fail-closed without cache.
	if s.fossilBuildBench(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 123}) {
		t.Fatal("bench claimed without cache")
	}
}
