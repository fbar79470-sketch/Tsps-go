// Phase 163 worker tests: Darkness of Hallowvale,
// Hopespear's Will, Mudfoot's Big Adventure and Roving
// Elves, registered directly on a fresh runtime
// (quests.go wiring is the coordinator's).
package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p163Harness struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	cycle   int64
	stubs   map[string]*Quest
	doh     *darknessOfHallowvale
	hope    *hopespearsWill
	mud     *mudfootsBigAdventure
	roving  *rovingElves
	spawned []*game.NPC
	starts  []*game.StartNamedRequest
}

func newP163Harness(t *testing.T) *p163Harness {
	t.Helper()
	h := &p163Harness{rt: newRuntime(), stubs: map[string]*Quest{}}
	questsPlugin := plugins.Plugin{
		Name: "P163Quests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			for _, key := range []string{
				"in_aid_of_the_myreque", "land_of_the_goblins",
				"regicide", "waterfall_quest",
			} {
				h.stubs[key] = h.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100),
				})
			}
			h.doh = registerDarknessOfHallowvale(h.rt, api)
			h.hope = registerHopespearsWill(h.rt, api)
			h.mud = registerMudfootsBigAdventure(h.rt, api)
			h.roving = registerRovingElves(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "P163Playback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					h.starts = append(h.starts, req)
					req.Handled = true
				}
			})
		},
	}
	h.tasks = game.NewTaskManager()
	h.hub = plugins.NewHub([]plugins.Plugin{questsPlugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	h.hub.SetTaskManager(h.tasks)
	h.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		h.spawned = append(h.spawned, npc)
		return npc
	})
	h.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		return true
	})
	h.hub.Load()
	return h
}

// tick advances scheduled tasks n cycles.
func (h *p163Harness) tick(n int) {
	for i := 0; i < n; i++ {
		h.cycle++
		h.tasks.Process(h.cycle)
	}
}

func (h *p163Harness) completeStub(p *game.Player, key string) {
	h.stubs[key].SetStage(p, 100)
}

func p163Variant(choice *plugins.NpcDialogueVariantChoice) string {
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func p163SetLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func TestPhase163DarknessFullRun(t *testing.T) {
	h := newP163Harness(t)
	p, _ := newTestPlayer("dohtest")
	d := h.doh

	// Start gated on In Aid + skills.
	if variant, ok := d.veliafVariant(p); ok {
		t.Fatalf("Veliaf variant before In Aid = %q", variant)
	}
	h.completeStub(p, "in_aid_of_the_myreque")
	if variant, ok := d.veliafVariant(p); !ok || !strings.Contains(variant, "starting-the-quest") {
		t.Fatalf("Veliaf start variant = %q ok=%v", variant, ok)
	}
	if d.meetsRequirements(p) {
		t.Fatal("requirements met without skills")
	}
	hook := &game.NpcDialogueHookEvent{Player: p, Hook: "quest:darkness-of-hallowvale:start"}
	d.handleHook(hook)
	if !hook.End {
		t.Fatal("start hook did not end chat when short of requirements")
	}
	for _, req := range dohRequiredSkills {
		p163SetLevel(p, req.skill, req.level)
	}
	if !d.meetsRequirements(p) {
		t.Fatal("requirements not met with skills")
	}
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: 9489,
		Text: "Once you're in, try and establish contact with the Myreque there.",
	}
	d.handleLine(line)
	if line.After == nil {
		t.Fatal("starting line has no after hook")
	}
	line.After()
	if d.stage(p) != dohStageStarted {
		t.Fatalf("stage after start = %d", d.stage(p))
	}

	// Boat + chute repairs, push, ride, arrive.
	p.Inventory().Adds(dohItemHammer, 1)
	p.Inventory().Adds(dohItemPlank, 2)
	p.Inventory().Adds(dohNails[2], 8)
	d.repair(p, dohBoatRepair)
	h.tick(5)
	if d.stage(p) != dohStageBoatFixed || d.get(p, dohVarbitBoatBroken) != 1 {
		t.Fatalf("boat repair stage=%d varbit=%d", d.stage(p), d.get(p, dohVarbitBoatBroken))
	}
	d.repair(p, dohChuteRepair)
	h.tick(5)
	if d.stage(p) != dohStageChuteFixed {
		t.Fatalf("chute repair stage=%d", d.stage(p))
	}
	if !d.clickBoat(p) || d.get(p, dohVarbitBoatBroken) != 2 || d.get(p, dohVarbitSeaBoatVisible) != 1 {
		t.Fatal("push did not launch boat")
	}
	if !d.boardBoat(p) || d.stage(p) != dohStageBoatRide || p.Location() != dohDockTile {
		t.Fatalf("board stage=%d loc=%v", d.stage(p), p.Location())
	}
	d.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dohObjJumpRock})
	h.tick(3)
	if d.stage(p) != dohStageArrived || p.Location() != dohDockRockTile {
		t.Fatalf("arrive stage=%d loc=%v", d.stage(p), p.Location())
	}

	// Citizens -> Ral -> route.
	p.SetLocation(game.Location{X: 3600, Y: 3200, Z: 0})
	d.handleLine(&game.NpcDialogueLineEvent{Player: p, Text: "Yes... but I really can't talk about them."})
	// After-hook form: replay through the event.
	whisper := &game.NpcDialogueLineEvent{Player: p, Text: "Yes... but I really can't talk about them."}
	d.handleLine(whisper)
	if whisper.After != nil {
		whisper.After()
	}
	if d.stage(p) != dohStageWhispered {
		t.Fatalf("whispered stage=%d", d.stage(p))
	}
	insist := &game.NpcDialogueLineEvent{Player: p, Text: "I understand, but you may not like what you find."}
	d.handleLine(insist)
	if insist.Before != nil {
		insist.Before()
	}
	if d.stage(p) != dohStageInsisted {
		t.Fatalf("insisted stage=%d", d.stage(p))
	}
	d.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, Option: "Can you introduce me to Old Man Ral?"})
	if d.stage(p) != dohStageRalIntroduced {
		t.Fatalf("ral introduced stage=%d", d.stage(p))
	}
	route := &game.NpcDialogueLineEvent{Player: p, Text: "Hmph. Myreque, eh? Follow the symbols."}
	d.handleLine(route)
	if route.Before != nil {
		route.Before()
	}
	if d.stage(p) != dohStageRouteKnown {
		t.Fatalf("route stage=%d", d.stage(p))
	}

	// Latch, hideout, Vertida's message.
	p.Inventory().Adds(dohItemKnife, 1)
	d.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dohObjHideoutWall, ItemID: dohItemKnife,
	})
	h.tick(4)
	if d.stage(p) != dohStageLatchUnhooked {
		t.Fatalf("latch stage=%d", d.stage(p))
	}
	d.set(p, dohVarbitHideoutTrapdoor, 2)
	d.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dohObjRug})
	h.tick(4)
	if d.stage(p) != dohStageInHideout || p.Location() != dohHideoutTile {
		t.Fatalf("hideout stage=%d loc=%v", d.stage(p), p.Location())
	}
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "V3ECPh"})
	if d.stage(p) != dohStageVertidaMessage || !p81Has(p, dohItemMessage, 1) {
		t.Fatal("Vertida message not given")
	}
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "ctOdo7"})
	if d.stage(p) != dohStageMessageDelivered || p81Has(p, dohItemMessage, 1) {
		t.Fatal("message not handed in")
	}
	what := &game.NpcDialogueLineEvent{Player: p, Text: "What do you want me to do?"}
	d.handleLine(what)
	what.After()
	if d.stage(p) != dohStageSentToDrezel {
		t.Fatalf("sent to Drezel stage=%d", d.stage(p))
	}

	// Drezel, bush, runes, Roald, teleport, sent back.
	ivan := &game.NpcDialogueLineEvent{Player: p, Text: "Ivan mentioned that he heard some strange noises outside."}
	d.handleLine(ivan)
	ivan.Before()
	if d.stage(p) != dohStageDrezelTalked || d.get(p, dohVarbitBush) != 1 {
		t.Fatal("Drezel briefing failed")
	}
	d.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dohObjBushSearch})
	h.tick(11)
	if d.stage(p) != dohStageWerewolvesSeen {
		t.Fatalf("werewolves stage=%d", d.stage(p))
	}
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "CvqNxO"})
	if d.stage(p) != dohStageRunesGiven || !p81Has(p, dohItemLawRune, 1) {
		t.Fatal("runes not given")
	}
	merc := &game.NpcDialogueLineEvent{Player: p, Text: "I am sorry, but Aeonisig is my advisor."}
	d.handleLine(merc)
	merc.After()
	offer := &game.NpcDialogueLineEvent{Player: p, Text: "Well then, I must try to do something to satisfy you."}
	d.handleLine(offer)
	offer.After()
	if d.stage(p) != dohStageRoaldTeleport {
		t.Fatalf("roald teleport stage=%d", d.stage(p))
	}
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "K65B9f"})
	h.tick(4)
	if d.stage(p) != dohStageBackAtPaterdomus || p.Location() != dohTeleportLanding {
		t.Fatalf("teleother stage=%d loc=%v", d.stage(p), p.Location())
	}
	elseLine := &game.NpcDialogueLineEvent{Player: p, Text: "What should we do now? There must be someone else."}
	d.handleLine(elseLine)
	elseLine.After()
	if d.stage(p) != dohStageSentBack {
		t.Fatalf("sent back stage=%d", d.stage(p))
	}

	// Safalaan briefing + supplies.
	distinct := &game.NpcDialogueLineEvent{Player: p, Text: "He's very distinctive."}
	d.handleLine(distinct)
	distinct.Before()
	if d.stage(p) != dohStageSafalaanDescribed || d.get(p, dohVarbitSafalaanVisible) != 1 {
		t.Fatal("Safalaan described failed")
	}
	ah := &game.NpcDialogueLineEvent{Player: p, Text: "Ah, Veliaf! Myreque prevail!"}
	d.handleLine(ah)
	ah.Before()
	luck := &game.NpcDialogueLineEvent{Player: p, Text: "Good luck, my friend."}
	d.handleLine(luck)
	luck.Before()
	if d.stage(p) != dohStageSketching || !p81Has(p, dohItemCharcoal, 1) ||
		p.Inventory().GetAmount(dohItemPapyrus) != 3 {
		t.Fatalf("sketching stage=%d charcoal=%v papyrus=%d",
			d.stage(p), p81Has(p, dohItemCharcoal, 1), p.Inventory().GetAmount(dohItemPapyrus))
	}

	// Three sketches in order.
	sketch := func(spot game.Location) {
		p.SetLocation(spot)
		papSlot, charSlot := -1, -1
		for slot := 0; slot < 28; slot++ {
			switch p.Inventory().ItemAt(slot).ID() {
			case dohItemPapyrus:
				if papSlot < 0 {
					papSlot = slot
				}
			case dohItemCharcoal:
				charSlot = slot
			}
		}
		d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: dohItemCharcoal, UsedItemSlot: charSlot,
			UsedWithItemID: dohItemPapyrus, UsedWithItemSlot: papSlot,
		})
		h.tick(6)
	}
	sketch(dohNorthSpot)
	if d.stage(p) != dohStageNorthSketched || !p81Has(p, dohItemSketch1, 1) {
		t.Fatalf("north sketch stage=%d held=%v", d.stage(p), p81Has(p, dohItemSketch1, 1))
	}
	sketch(dohWestSpot)
	if d.stage(p) != dohStageWestSketched || !p81Has(p, dohItemSketch2, 1) {
		t.Fatalf("west sketch stage=%d", d.stage(p))
	}
	sketch(dohSouthSpot)
	if !p81Has(p, dohItemSketch3, 1) {
		t.Fatal("south sketch not made")
	}
	away := &game.NpcDialogueLineEvent{Player: p, Text: "And now be away with you."}
	d.handleLine(away)
	if away.Before != nil {
		away.Before()
	}
	if d.stage(p) != dohStageSariusTalked {
		t.Fatalf("sarius talked stage=%d", d.stage(p))
	}

	// Fireplace, hand-ins, portrait, tapestry, statue, lab.
	d.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dohObjFireplace, ItemID: dohItemKnife,
	})
	if d.stage(p) != dohStageFireplaceOpened || !p81Has(p, dohItemSariusMessage, 1) {
		t.Fatal("fireplace message not found")
	}
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "1Dbdsx"})
	if d.get(p, dohVarbitSketchesGiven) != 1 || d.holdsAllSketches(p) {
		t.Fatal("sketches not handed in")
	}
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "fKY8Zv"})
	if d.stage(p) != dohStageMessageShown {
		t.Fatalf("message shown stage=%d", d.stage(p))
	}
	d.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dohObjPortrait, ItemID: dohItemKnife,
	})
	h.tick(2)
	if !p81Has(p, dohItemOrnateKey, 1) || d.get(p, dohVarbitPortrait) != 2 {
		t.Fatal("portrait key not taken")
	}
	d.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dohObjTapestry, ItemID: dohItemKnife,
	})
	h.tick(3)
	if d.stage(p) != dohStageTapestrySlashed {
		t.Fatalf("tapestry stage=%d", d.stage(p))
	}
	d.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dohObjStatue, ItemID: dohItemOrnateKey,
	})
	h.tick(3)
	if d.stage(p) != dohStageStatueKeyed || p81Has(p, dohItemOrnateKey, 1) {
		t.Fatalf("statue stage=%d", d.stage(p))
	}
	p.SetLocation(dohLabDoorOutside)
	d.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dohObjLabDoor})
	h.tick(2)
	if d.stage(p) != dohStageLabOpened || p.Location() != dohLabDoorInside {
		t.Fatalf("lab stage=%d loc=%v", d.stage(p), p.Location())
	}
	d.searchRuneCase(p)
	if d.get(p, dohVarbitRunecaseSearched) != 1 {
		t.Fatal("rune case not searched")
	}
	p.Inventory().Adds(dohItemHaemalchemy, 1)
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "MTZPyb"})
	if d.stage(p) != dohStageSealedMessage || !p81Has(p, dohItemSealedMessage, 1) {
		t.Fatal("sealed message not received")
	}

	// Completion: tome replaces sealed message, XP lands.
	agilityBefore := p.Skills().Experience(game.SkillAgility)
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "xIJysR"})
	if d.stage(p) != dohStageComplete || !p81Has(p, dohTomes[0], 1) ||
		p81Has(p, dohItemSealedMessage, 1) {
		t.Fatalf("complete stage=%d tome=%v", d.stage(p), p81Has(p, dohTomes[0], 1))
	}
	if p.Skills().Experience(game.SkillAgility) <= agilityBefore {
		t.Fatal("Agility reward XP not granted")
	}
	if lines := d.buildJournal(p, d.quest, d.stage(p), nil); len(lines) == 0 ||
		!strings.Contains(lines[len(lines)-1], "QUEST COMPLETE") {
		t.Fatalf("complete journal = %v", lines)
	}

	// Tome chapters.
	p163SetLevel(p, game.SkillAttack, 40)
	slot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().ItemAt(i).ID() == dohTomes[0] {
			slot = i
		}
	}
	d.readChapter(p, slot, game.SkillAttack, "Attack")
	if d.tomeChaptersRead(p) != 1 || p.Inventory().ItemAt(slot).ID() != dohTomes[1] {
		t.Fatal("tome chapter 1 failed")
	}
}

func TestPhase163DarknessVariantsAndMigration(t *testing.T) {
	h := newP163Harness(t)
	p, _ := newTestPlayer("dohvar")
	d := h.doh

	// Legacy save migration: old stage 100 + boat bits.
	d.quest.SetStage(p, 100)
	p.SetAttribute(dohAttrLegacyBits, (1<<0)|(1<<1)|(1<<2))
	d.migrate(p)
	if d.stage(p) != dohStageSentToDrezel {
		t.Fatalf("migrated stage=%d", d.stage(p))
	}
	if d.get(p, dohVarbitBoatBroken) != 2 || d.get(p, dohVarbitSeaBoatVisible) != 1 {
		t.Fatal("legacy boat varbits not migrated")
	}

	// Variant windows.
	d.quest.SetStage(p, dohStageInHideout)
	if got := p163Variant(d.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: dohVertidaNPC,
	})); !strings.Contains(got, "vertida-sefalatis") {
		t.Fatalf("Vertida variant = %q", got)
	}
	d.quest.SetStage(p, dohStageSketching)
	if got := p163Variant(d.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: 3775,
	})); !strings.Contains(got, "safalaan") {
		t.Fatalf("Safalaan variant = %q", got)
	}
	// Conditions fail closed without answerers.
	h.completeStub(p, "in_aid_of_the_myreque")
	cond := &plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 9489},
		StepID:             "Ao7Gq6",
	}
	if answer := d.answerCondition(cond); answer == nil || !*answer {
		t.Fatal("coming-back condition should answer true unanswered")
	}
	// Journal non-empty at every stage.
	for _, stage := range []int{0, 10, 50, 90, 180, 250, 310, 320} {
		if lines := d.buildJournal(p, d.quest, stage, nil); len(lines) == 0 {
			t.Fatalf("journal empty at stage %d", stage)
		}
	}
}
