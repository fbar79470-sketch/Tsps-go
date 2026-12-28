// Phase 166 worker-C tests: Cabin Fever, The Fremennik
// Exiles and Lunar Diplomacy, registered directly on a
// fresh runtime (quests.go wiring is the coordinator's).
package quests

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p166cHarness struct {
	rt     *runtime
	cabin  *cabinFever
	exiles *fremennikExiles
	lunar  *lunarDiplomacy
	starts []*game.StartNamedRequest
}

func newP166cHarness(t *testing.T) *p166cHarness {
	t.Helper()
	h := &p166cHarness{rt: newRuntime()}
	questsPlugin := plugins.Plugin{
		Name: "P166cQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			for _, key := range []string{
				"pirates_treasure", "rum_deal", "priest_in_peril", "pandemonium",
				"the_fremennik_isles", "mountain_daughter", "heroes_quest",
				"fremennik_trials", "lost_city", "rune_mysteries", "shilo_village",
			} {
				h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100)})
			}
			h.cabin = registerCabinFever(h.rt, api)
			h.lunar = registerLunarDiplomacy(h.rt, api)
			h.exiles = registerFremennikExiles(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "P166cPlayback",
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
	hub.SetTaskManager(game.NewTaskManager())
	hub.Load()
	return h
}

func p166cLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func p166cComplete(h *p166cHarness, p *game.Player, keys ...string) {
	for _, key := range keys {
		h.rt.questByKey(key).SetStage(p, 100)
	}
}

func p166cStage(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("%s stage = %d, want %d", what, got, want)
	}
}

func TestPhase166cRegistration(t *testing.T) {
	h := newP166cHarness(t)
	for key, want := range map[string]struct{ started, complete, points int }{
		"cabin_fever":          {1, 9, 2},
		"the_fremennik_exiles": {5, 130, 2},
		"lunar_diplomacy":      {10, 190, 2},
	} {
		quest := h.rt.questByKey(key)
		if quest == nil {
			t.Fatalf("%s not registered", key)
		}
		def := quest.Def()
		if def.StartedValue == nil || *def.StartedValue != want.started ||
			def.CompletionValue == nil || *def.CompletionValue != want.complete ||
			def.QuestPoints != want.points {
			t.Fatalf("%s def started/complete/qp = %v/%v/%d", key,
				def.StartedValue, def.CompletionValue, def.QuestPoints)
		}
	}
}

func TestPhase166cCabinFeverFlow(t *testing.T) {
	h := newP166cHarness(t)
	p, _ := newTestPlayer("cabinflow")
	q := h.cabin
	q.rand = func() float64 { return 0 } // every cannon shot hits

	// Start gate fails closed without prerequisites/skills.
	q.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 4011, Hook: cabinStartHook})
	p166cStage(t, "cabin gate", q.stageOf(p), 0)
	p166cComplete(h, p, "pirates_treasure", "rum_deal", "priest_in_peril")
	p166cLevel(p, game.SkillAgility, 42)
	p166cLevel(p, game.SkillCrafting, 45)
	p166cLevel(p, game.SkillSmithing, 50)
	p166cLevel(p, game.SkillRanged, 40)
	q.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 4011, Hook: cabinStartHook})
	p166cStage(t, "cabin start", q.stageOf(p), cabinStageStarted)

	// Sail: choice sets stage 2; the arrive action lands stage 3.
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: 4014, Option: "Let's go Cap'n!"})
	p166cStage(t, "cabin sailing", q.stageOf(p), cabinStageSailing)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: cabinArriveStep})
	p166cStage(t, "cabin battle", q.stageOf(p), cabinStageCannon)
	if q.vb(p, cabinVBCannon) != cabinCannonExploded {
		t.Fatalf("cannon varbit = %d, want exploded", q.vb(p, cabinVBCannon))
	}

	// Lockers: fuse from the gun locker, rope from repair.
	p.SetInterfaceId(cabinGunIface)
	if !q.gunLockerButton(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: cabinButton(cabinGunIface, 9)}) || !p81Has(p, cabinItemFuse, 1) {
		t.Fatal("gun locker should give a fuse at stage 3")
	}
	p.SetInterfaceId(cabinRepairIface)
	if !q.repairLockerButton(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: cabinButton(cabinRepairIface, 8)}) || !p81Has(p, cabinItemRope, 1) {
		t.Fatal("repair locker should give rope")
	}

	// Swing across (no fall), attach and light the fuse.
	q.rand = func() float64 { return 0.99 }
	p81Move(p, cabinWestYardarm)
	if !q.swingToOtherShip(p, cabinItemRope) || p.Location().X != 1822 {
		t.Fatalf("swing failed, at %v", p.Location())
	}
	p81Give(p, cabinItemTinderbox, 1)
	if !q.attachFuse(p) || !q.lightFuse(p, cabinItemTinderbox) {
		t.Fatal("attach/light fuse should blow the enemy cannon")
	}
	q.billVariant(4014, p)
	p166cStage(t, "cabin leaks", q.stageOf(p), cabinStageLeaks)

	// Plank and waterproof all three holes.
	p81Give(p, cabinItemHammer, 1)
	for _, hole := range []int{11221, 11222, 11223} {
		// Fake item definitions do not stack; supply per hole.
		p81Give(p, cabinItemPlankAlt, 2)
		p81Give(p, cabinItemTacks, 10)
		p81Give(p, cabinItemSwampPaste, 1)
		if !q.plankHole(p, hole) || !q.waterproofHole(p, hole) {
			t.Fatalf("hole %d not fixed", hole)
		}
	}
	if !q.holesFixed(p) {
		t.Fatalf("holes vb=%d/%d/%d, want all waterproofed",
			q.vb(p, cabinVBHole1), q.vb(p, cabinVBHole2), q.vb(p, cabinVBHole3))
	}
	q.billVariant(4014, p)
	p166cStage(t, "cabin plunder", q.stageOf(p), cabinStagePlunder)

	// Loot chest+crate+barrel twice over via refill reset.
	for round := 0; round < 2; round++ {
		for _, objectID := range []int{cabinObjEnemyChest, cabinObjEnemyCrate, cabinObjEnemyBarrel} {
			q.lootPlunder(p, cabinPlunderSources[objectID])
			q.setVB(p, cabinPlunderSources[objectID].varbit, 0)
		}
		if !q.storePlunder(p) {
			t.Fatal("storePlunder failed")
		}
	}
	if q.vb(p, cabinVBPlunder) != 10 {
		t.Fatalf("stored plunder = %d, want 10", q.vb(p, cabinVBPlunder))
	}
	q.billVariant(4014, p)
	p166cStage(t, "cabin fix", q.stageOf(p), cabinStageFix)

	// New barrel from the gun locker, repair, advance.
	p.SetInterfaceId(cabinGunIface)
	if !q.gunLockerButton(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: cabinButton(cabinGunIface, 8)}) || !p81Has(p, cabinItemCannonBarrel, 1) {
		t.Fatal("gun locker should give a cannon barrel at stage 6")
	}
	if !q.repairCannon(p) || q.vb(p, cabinVBCannon) != cabinCannonEmpty {
		t.Fatal("repairCannon failed")
	}
	q.billVariant(4014, p)
	p166cStage(t, "cabin fire", q.stageOf(p), cabinStageFire)

	// Load and fire canister (rand 0 = hit).
	q.rand = func() float64 { return 0 }
	p.SetInterfaceId(cabinGunIface)
	for _, child := range []int{9, 10, 12} { // fuse, ramrod, canister
		q.gunLockerButton(&plugins.InterfaceActionClickEvent{
			Player: p, ButtonID: cabinButton(cabinGunIface, child)})
	}
	q.takePowder(p)
	for _, item := range []int{cabinItemGunpowder, cabinItemRamrod, cabinItemCanisterAlt, cabinItemFuse} {
		if !q.useOnCannon(p, item) {
			t.Fatalf("useOnCannon(%d) refused", item)
		}
	}
	if !q.fireCannon(p) || q.crewHits(p) < 1 {
		t.Fatal("canister shot should hit the crew")
	}
	q.billVariant(4014, p)
	p166cStage(t, "cabin sink", q.stageOf(p), cabinStageSink)

	// Three cannonball hits sink her; end action completes.
	for hit := 0; hit < 3; hit++ {
		p.SetInterfaceId(cabinGunIface)
		for _, child := range []int{9, 11} { // fuse, ball
			q.gunLockerButton(&plugins.InterfaceActionClickEvent{
				Player: p, ButtonID: cabinButton(cabinGunIface, child)})
		}
		q.takePowder(p)
		// Ramrod cleans first (dirty after a shot), then tamps.
		q.useOnCannon(p, cabinItemRamrod)
		for _, item := range []int{cabinItemGunpowder, cabinItemRamrod, cabinItemCannonBall, cabinItemFuse} {
			if !q.useOnCannon(p, item) {
				t.Fatalf("sink hit %d: useOnCannon(%d) refused", hit, item)
			}
		}
		if !q.fireCannon(p) {
			t.Fatalf("sink hit %d: fireCannon refused", hit)
		}
	}
	if q.vb(p, cabinVBHullHoles) != 3 {
		t.Fatalf("hull holes = %d, want 3", q.vb(p, cabinVBHullHoles))
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "V-4Bls"})
	if !q.quest.IsComplete(p) {
		t.Fatal("cabin fever should be complete")
	}
	if !p81Has(p, cabinItemBook, 1) {
		t.Fatal("book o' piracy not held after completion")
	}
	if xp := p.Skills().Experience(game.SkillCrafting); xp <= 0 {
		t.Fatal("crafting XP reward missing")
	}
	// Gold claim pays once.
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "RMIMnr"})
	if got := p.Inventory().GetAmount(cabinItemCoins); got != 10000 {
		t.Fatalf("coins after claim = %d, want 10000", got)
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "RMIMnr"})
	if got := p.Inventory().GetAmount(cabinItemCoins); got != 10000 {
		t.Fatalf("coins after second claim = %d, want 10000", got)
	}
}

func TestPhase166cFremennikExilesFlow(t *testing.T) {
	h := newP166cHarness(t)
	p, _ := newTestPlayer("exilesflow")
	q := h.exiles

	// Brundt offers nothing before requirements.
	if variant, _ := q.brundtVariant(p, exilesBrundtLonghall); variant != "" {
		t.Fatalf("brundt variant without requirements = %q", variant)
	}
	p166cComplete(h, p, "the_fremennik_isles", "mountain_daughter", "heroes_quest")
	h.lunar.quest.SetStage(p, lunarStageComplete)
	p166cLevel(p, game.SkillCrafting, 65)
	p166cLevel(p, game.SkillSlayer, 60)
	p166cLevel(p, game.SkillSmithing, 60)
	p166cLevel(p, game.SkillFishing, 60)
	p166cLevel(p, game.SkillRunecrafting, 55)
	p81Give(p, exilesItemSeal, 1)
	if variant, _ := q.brundtVariant(p, exilesBrundtLonghall); variant != "starting-out-brundt-the-chieftain" {
		t.Fatalf("brundt start variant = %q", variant)
	}
	q.startMenu[p] = true
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: exilesBrundtLonghall, Option: "Yes."})
	p166cStage(t, "exiles start", q.stageOf(p), exilesStageStarted)

	// Freygerd advances to investigating; letter hand-in reports.
	if v := q.freygerdVariant(p); v != "investigating-the-disturbance-freygerd" {
		t.Fatalf("freygerd variant = %q", v)
	}
	p166cStage(t, "exiles investigating", q.stageOf(p), exilesStageInvestig)
	p81Give(p, exilesItemLetter, 1)
	p81Give(p, exilesItemGland, 1)
	p81Give(p, exilesItemFang, 1)
	q.freygerdVariant(p)
	p166cStage(t, "exiles reported", q.stageOf(p), exilesStageReported)
	if p81Has(p, exilesItemLetter, 1) {
		t.Fatal("letter should be consumed by Freygerd")
	}

	// Brundt report lines, then exile.
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: exilesBrundtLonghall,
		Text: "Dalkar, I'm glad you came."})
	p166cStage(t, "exiles report ack", q.stageOf(p), exilesStageReportAck)
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: exilesBrundtLonghall,
		Text: "Exactly. Now the Moon Clan must answer."})
	p166cStage(t, "exiles report explained", q.stageOf(p), exilesStageReportExpl)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: exilesBrundtLonghall, StepID: "3GZ_6N"})
	p166cStage(t, "exiles exiled", q.stageOf(p), exilesStageExiled)
	q.brundtVariant(p, exilesBrundtSE)
	p166cStage(t, "exiles briefed", q.stageOf(p), exilesStageExBriefed)

	// Four shield questions open the component hunt.
	for _, option := range []string{
		"Where can I find a Fremennik Shield?", "Where can I get Lunar Glass?",
		"How do I make the Polishing Rock?", "How do I make V's Sigil?",
	} {
		q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: exilesBrundtSE, Option: option})
	}
	p166cStage(t, "exiles components", q.stageOf(p), exilesStageComponents)

	// Assemble V's shield and hand it over.
	p81Give(p, exilesItemFremShield, 1)
	p81Give(p, exilesItemLunarGlass, 1)
	p81Give(p, exilesItemPolishRock, 1)
	p81Give(p, exilesItemSigilE, 1)
	p81Give(p, exilesItemPipe, 1)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "mOTzCI"})
	if !p81Has(p, exilesItemVsShield, 1) {
		t.Fatal("makeShield should produce V's shield")
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: exilesBrundtSE, StepID: "jcMyFM"})
	p166cStage(t, "exiles shield given", q.stageOf(p), exilesStageShieldGive)

	// Kegs: requested, delivered, drunk.
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: exilesBrundtSE,
		Text: "Return to me with two beers, Dalkar."})
	p166cStage(t, "exiles kegs requested", q.stageOf(p), exilesStageKegsReq)
	p81Give(p, exilesItemKeg, 2)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: exilesBrundtSE, StepID: "CyJ-jx"})
	p166cStage(t, "exiles kegs drunk", q.stageOf(p), exilesStageKegsDrunk)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: exilesBrundtSE, StepID: exilesSecondKegStep})
	p166cStage(t, "exiles market", q.stageOf(p), exilesStageMarket)

	// Market fight to 31 points.
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "M7J2_U"})
	p166cStage(t, "exiles invasion", q.stageOf(p), exilesStageInvasion)
	for q.killPoints(p) < exilesBasiliskTarget {
		q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: exilesMonstrous})
	}
	p166cStage(t, "exiles boat", q.stageOf(p), exilesStageBoat)

	// Door puzzle with a known solution.
	q.brundtVariant(p, exilesBrundtDoor)
	p166cStage(t, "exiles door told", q.stageOf(p), exilesStageDoorTold)
	p.SetAttribute(exilesAttrPuzzleSol, "0,1,2,3")
	p.SetAttribute(exilesAttrPuzzleGuess, "0,1,2,3")
	p.SetAttribute(exilesAttrPuzzleTries, 0)
	q.submitLockGuess(p)
	p166cStage(t, "exiles door open", q.stageOf(p), exilesStageDoorOpen)
	if !p81Flag(p, exilesAttrPuzzleOpen) {
		t.Fatal("puzzle should be marked open")
	}

	// Prison: Typhor, then the Jormungand.
	q.enterPrison(p)
	p166cStage(t, "exiles prison", q.stageOf(p), exilesStagePrison)
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: exilesTyphor2})
	p166cStage(t, "exiles typhor dead", q.stageOf(p), exilesStageTyphorDead)
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: exilesJormAttack})
	p166cStage(t, "exiles jormungand dead", q.stageOf(p), exilesStageJormDead)

	// Celebration completes the quest.
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: exilesBrundtPrison,
		Text: "You worry too much, Dalkar."})
	p166cStage(t, "exiles celebration", q.stageOf(p), exilesStageCelebrate)
	ev := &game.NpcDialogueLineEvent{Player: p, NPCID: exilesBrundtLonghall, Text: "Uh oh."}
	q.handleLine(ev)
	if ev.After != nil {
		ev.After()
	}
	if !q.quest.IsComplete(p) {
		t.Fatal("fremennik exiles should be complete")
	}
	if !p81Has(p, exilesItemVsShield, 1) {
		t.Fatal("V's shield reward missing")
	}
	if xp := p.Skills().Experience(game.SkillSlayer); xp <= 0 {
		t.Fatal("slayer XP reward missing")
	}
}

func TestPhase166cLunarDiplomacyFlow(t *testing.T) {
	h := newP166cHarness(t)
	p, _ := newTestPlayer("lunarflow")
	q := h.lunar

	// Start hook fails closed without requirements.
	q.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 3855, Hook: lunarStartHook})
	p166cStage(t, "lunar gate", q.stageOf(p), 0)
	p166cComplete(h, p, "fremennik_trials", "lost_city", "rune_mysteries", "shilo_village")
	p166cLevel(p, game.SkillHerblore, 5)
	p166cLevel(p, game.SkillCrafting, 61)
	p166cLevel(p, game.SkillDefence, 40)
	p166cLevel(p, game.SkillFiremaking, 49)
	p166cLevel(p, game.SkillMagic, 65)
	p166cLevel(p, game.SkillMining, 60)
	p166cLevel(p, game.SkillWoodcutting, 55)
	q.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 3855, Hook: lunarStartHook})
	p166cStage(t, "lunar start", q.stageOf(p), lunarStageStarted)

	// Seal from Brundt, sail with Lokar.
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 9263, StepID: "jJ33Bh"})
	p166cStage(t, "lunar seal", q.stageOf(p), lunarStageSeal)
	if !p81Has(p, lunarItemSeal, 1) {
		t.Fatal("seal not given")
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: 3855,
		Option: "Arrr! Yar! Let's be on our way, yar!"})
	p166cStage(t, "lunar sailed", q.stageOf(p), lunarStageSailed)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 6649, StepID: "LjKMYd"})
	p166cStage(t, "lunar circled", q.stageOf(p), lunarStageCircled)

	// Crew investigation ladder.
	q.selectJack(p)
	p166cStage(t, "lunar jack hint", q.stageOf(p), lunarStageJackHint)
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: 6649,
		Option: "Perhaps it's the Navigator's fault?"})
	p166cStage(t, "lunar navigator", q.stageOf(p), lunarStageNavigator)
	q.selectJack(p)
	p166cStage(t, "lunar jinx", q.stageOf(p), lunarStageJinx)
	q.selectCrew(p, 3859) // Shultz
	p166cStage(t, "lunar shultz", q.stageOf(p), lunarStageShultz)
	q.selectCrew(p, 3858) // Beefy
	p166cStage(t, "lunar feast", q.stageOf(p), lunarStageFeast)
	q.selectCrew(p, 3873) // Lee
	p166cStage(t, "lunar suspect mate", q.stageOf(p), lunarStageSuspectM)
	q.selectCrew(p, 3860) // Davey-boy
	p166cStage(t, "lunar suspect boy", q.stageOf(p), lunarStageSuspectB)

	// Lens and frame, lantern, five symbols.
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: lunarCabinBoy, StepID: "-i30_x"})
	p166cStage(t, "lunar symbols", q.stageOf(p), lunarStageSymbols)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: lunarItemLens, UsedWithItemID: lunarItemFrame})
	if !p81Has(p, lunarItemLantern, 1) {
		t.Fatal("emerald lantern not made")
	}
	p81Give(p, lunarItemTinderbox, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: lunarItemTinderbox, UsedWithItemID: lunarItemLantern})
	if !p81Has(p, lunarItemLanternLit, 1) {
		t.Fatal("emerald lantern not lit")
	}
	for i, objectID := range []int{16938, 16941, 16975, 16891, 16862} {
		q.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
			ItemID: lunarItemLanternLit, ObjectID: objectID,
			Location: game.Location{X: 2220 + i, Y: 3795, Z: 2}})
		q.handleCondition(&game.NpcDialogueConditionEvent{Player: p, StepID: "bV84hf"})
	}
	p166cStage(t, "lunar symbols done", q.stageOf(p), lunarStageSymbolsDn)
	if q.symbolCount(p) != 5 {
		t.Fatalf("symbol count = %d, want 5", q.symbolCount(p))
	}

	// Sail to Lunar Isle; Oneiromancer sets the potion task.
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 6649, StepID: "ML3CY4"})
	p166cStage(t, "lunar isle", q.stageOf(p), lunarStageIsle)
	q.selectOneiromancer(p)
	p166cStage(t, "lunar potion task", q.stageOf(p), lunarStagePotion)

	// Baba Yaga's vial and the potion chain.
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: lunarBabaYaga,
		Text: "You'll also need a special vial."})
	if !p81Has(p, lunarItemVialEmpty, 1) {
		t.Fatal("empty vial not given")
	}
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: lunarItemVialEmpty, ObjectID: lunarObjWaterSource})
	p81Give(p, lunarItemGuam, 1)
	p81Give(p, lunarItemMarrentill, 1)
	p81Give(p, lunarItemTooth, 1)
	p81Give(p, lunarItemPestle, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: lunarItemGuam, UsedWithItemID: lunarItemVialWater})
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: lunarItemMarrentill, UsedWithItemID: lunarItemGuamVial})
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: lunarItemPestle, UsedWithItemID: lunarItemTooth})
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: lunarItemGroundTooth, UsedWithItemID: lunarItemGuamMarr})
	if !p81Has(p, lunarItemWakingVial, 1) {
		t.Fatal("waking sleep vial not made")
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: 3835,
		Text: "Well done, I'll take that for safe keeping."})
	p166cStage(t, "lunar potion given", q.stageOf(p), lunarStagePotionGiv)

	// Dramen staff through the four altars.
	p81Give(p, lunarItemDramen, 1)
	for _, step := range []struct{ item, altar int }{
		{lunarItemDramen, lunarObjAirAltar}, {lunarItemStaffPt1, lunarObjFireAltar},
		{lunarItemStaffPt2, lunarObjWaterAltar}, {lunarItemStaffPt3, lunarObjEarthAltar},
	} {
		q.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
			ItemID: step.item, ObjectID: step.altar})
	}
	if !p81Has(p, lunarItemStaff, 1) {
		t.Fatal("lunar staff not made")
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: 3835,
		Text: "Well done, pass it here."})
	p166cStage(t, "lunar staff given", q.stageOf(p), lunarStageStaffGiv)

	// Hand in all eight clothes; kindling line returns the set.
	for _, id := range lunarGivenItems {
		p81Give(p, id, 1)
	}
	for stepID := range lunarGivenSteps {
		q.handleCondition(&game.NpcDialogueConditionEvent{Player: p, StepID: stepID})
	}
	if q.givenCount(p) != 8 {
		t.Fatalf("given count = %d, want 8", q.givenCount(p))
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: 3835,
		Text: "Now, I'm going to give you some magic kindling."})
	p166cStage(t, "lunar kindling", q.stageOf(p), lunarStageKindling)
	if !p81Has(p, lunarItemKindling, 1) || !p81Has(p, lunarItemWakingVial, 1) {
		t.Fatal("kindling/vial not returned")
	}

	// Soak, wear the ceremonial set, light and use the brazier.
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: lunarItemWakingVial, UsedWithItemID: lunarItemKindling})
	if !p81Has(p, lunarItemSoaked, 1) {
		t.Fatal("kindling not soaked")
	}
	for _, entry := range lunarCeremonialSlots {
		p.Equipment().Set(entry.slot, game.NewItem(entry.item, 1))
		p81Delete(p, entry.item, 1)
	}
	if !q.lightCeremonialBrazier(p, 16810) {
		t.Fatal("brazier should light")
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "coPu8b"})
	p166cStage(t, "lunar dream", q.stageOf(p), lunarStageDream)
	if !q.inDream(p) {
		t.Fatal("player should be in the dream world")
	}

	// Six challenges, reported to the Being.
	for index := 0; index < 6; index++ {
		q.markChallenge(p, index)
	}
	if !q.allChallengesDone(p) {
		t.Fatal("all challenges should be done")
	}
	for i := 0; i < 6; i++ {
		q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: lunarBeing})
	}
	if !q.allChallengesReported(p) {
		t.Fatal("all challenges should be reported")
	}

	// Final fight, wake, complete.
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: lunarBeing,
		Option: "Of course. I'm ready."})
	p166cStage(t, "lunar fight", q.stageOf(p), lunarStageFight)
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: lunarMe, NPC: q.boss[p]})
	p166cStage(t, "lunar defeated", q.stageOf(p), lunarStageDefeated)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "EJZ-fm"})
	p166cStage(t, "lunar awake", q.stageOf(p), lunarStageAwake)
	for _, id := range []int{lunarItemTinderbox, lunarItemPestle, lunarItemLanternLit,
		lunarItemHelm, lunarItemCape, lunarItemAmulet, lunarItemTorso, lunarItemGloves,
		lunarItemBoots, lunarItemLegs, lunarItemRing, lunarItemStaff} {
		p81Delete(p, id, 28)
	}
	// Astral runes do not stack under fake item definitions;
	// giveReward fills the free slots (50 in the real game).
	wantRunes := p81FreeSlots(p)
	if wantRunes > 50 {
		wantRunes = 50
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: 3835,
		Text: "Well done! You must be rewarded for this great deed."})
	if !q.quest.IsComplete(p) {
		t.Fatal("lunar diplomacy should be complete")
	}
	if got := p.Inventory().GetAmount(lunarItemAstralRune); got != wantRunes || got == 0 {
		t.Fatalf("astral runes = %d, want %d", got, wantRunes)
	}
	if xp := p.Skills().Experience(game.SkillMagic); xp <= 0 {
		t.Fatal("magic XP reward missing")
	}
}
