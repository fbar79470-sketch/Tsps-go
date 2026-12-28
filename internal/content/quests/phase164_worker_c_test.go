// Phase 164 worker C tests: Troubled Tortugans, Another
// Slice of H.A.M. and Defender of Varrock, registered
// directly on a fresh runtime (quests.go wiring is the
// coordinator's).
package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p164cHarness struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	cycle   int64
	stubs   map[string]*Quest
	trt     *troubledTortugans
	ham     *anotherSliceOfHAM
	dov     *defenderOfVarrock
	spawned []*game.NPC
	objects []plugins.GameObject
	starts  []*game.StartNamedRequest
	ground  *game.GroundItemManager
}

type p164cObjectManager struct{ h *p164cHarness }

func (m p164cObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.h.objects = append(m.h.objects, obj)
}
func (m p164cObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {
	kept := m.h.objects[:0]
	for _, existing := range m.h.objects {
		if existing != obj {
			kept = append(kept, existing)
		}
	}
	m.h.objects = kept
}
func (m p164cObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m p164cObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject     { return nil }
func (m p164cObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject  { return nil }
func (m p164cObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m p164cObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m p164cObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	for _, obj := range m.h.objects {
		if obj.ID() == id && obj.Location() == loc {
			return obj
		}
	}
	return nil
}
func (m p164cObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return m.Get(id, loc)
}
func (m p164cObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (m p164cObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (m p164cObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m p164cObjectManager) RemovePluginObjects() int             { return 0 }
func (m p164cObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func newP164cHarness(t *testing.T) *p164cHarness {
	t.Helper()
	h := &p164cHarness{rt: newRuntime(), stubs: map[string]*Quest{}}
	questsPlugin := plugins.Plugin{
		Name: "P164cQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			for _, key := range []string{
				"pandemonium",
				"death_to_the_dorgeshuun", "giant_dwarf", "the_dig_site",
				"shield_of_arrav", "temple_of_ikov", "below_ice_mountain",
				"family_crest", "garden_of_tranquillity", "what_lies_below",
				"romeo_and_juliet", "demon_slayer", "family_pest",
			} {
				h.stubs[key] = h.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100),
				})
			}
			h.trt = registerTroubledTortugans(h.rt, api)
			h.ham = registerAnotherSliceOfHAM(h.rt, api)
			h.dov = registerDefenderOfVarrock(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "P164cPlayback",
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
	h.ground = game.NewGroundItemManager(game.GroundItemManagerConfig{})
	h.hub.SetItemOnGroundManager(h.ground)
	h.hub.SetObjectManager(p164cObjectManager{h: h})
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

func (h *p164cHarness) tick(n int) {
	for i := 0; i < n; i++ {
		h.cycle++
		h.tasks.Process(h.cycle)
	}
}

func (h *p164cHarness) completeStub(p *game.Player, key string) {
	h.stubs[key].SetStage(p, 100)
}

func p164cSetLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func p164cStage(t *testing.T, got, want int, what string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s stage = %d, want %d", what, got, want)
	}
}

func TestPhase164WorkerCTroubledTortugans(t *testing.T) {
	h := newP164cHarness(t)
	p, _ := newTestPlayer("trttest")
	q := h.trt

	if q.meetsRequirements(p) {
		t.Fatal("requirements met with nothing done")
	}
	h.completeStub(p, "pandemonium")
	for skill, level := range map[int]int{
		game.SkillSlayer: 51, game.SkillConstruction: 48,
		game.SkillSailing: 45, game.SkillHunter: 45,
		game.SkillWoodcutting: 40, game.SkillCrafting: 34,
	} {
		p164cSetLevel(p, skill, level)
	}
	if !q.meetsRequirements(p) {
		t.Fatal("requirements not met")
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: trtIslandRawNPC, Hook: trtStartHook})
	p164cStage(t, q.stage(p), trtStageStarted, "start")

	// Bandages: palm leaf + seaweed, then use on Floopa.
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 58415})
	p.Inventory().Adds(trtSeaweedItem, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: trtSeaweedItem, UsedWithItemID: trtPalmLeafItem})
	p164cStage(t, q.stage(p), trtStageBandagesMade, "bandages made")
	q.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: trtIslandRawNPC, ItemID: trtBandagesItem})
	p164cStage(t, q.stage(p), trtStageBandagesUsed, "bandages used")
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: trtIslandRawNPC, Text: "Don't mention it."})
	p164cStage(t, q.stage(p), trtStageFloopaMet, "floopa met")
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: trtIslandRawNPC,
		Text: "The Great Conch, to the south east."})
	p164cStage(t, q.stage(p), trtStageSailing, "sailing")

	// Sail to the Conch and disembark at the docks.
	q.handleBoarded(&game.SailingBoardedPayload{Player: p})
	p164cStage(t, q.stage(p), trtStageArrived, "arrived")
	q.handleLeft(&game.SailingLeftPayload{
		Player: p, Reason: "disembark",
		Boat: &game.Boat{FineX: trtConchDocks.X * trtFinePerTile,
			FineY: trtConchDocks.Y * trtFinePerTile}})
	p164cStage(t, q.stage(p), trtStageDisembarked, "disembarked")

	// Korel sends us to Raley; Raley gives the repair list.
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: trtElderKorelNPC, Text: "Welcome, human."})
	p164cStage(t, q.stage(p), trtStageKorelTalked, "korel talked")
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: trtElderKorelNPC,
		Text: "Very well. I will see that it is done."})
	p164cStage(t, q.stage(p), trtStageKorelSent, "korel sent")
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 15002, Text: "Ah, the human."})
	p164cStage(t, q.stage(p), trtStageRaleyMet, "raley met")
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 15002, StepID: trtActionListGiven})
	p164cStage(t, q.stage(p), trtStageRepairsGiven, "repairs given")
	if !p81Has(p, trtListItem, 1) {
		t.Fatal("repair list not given")
	}

	// All six repairs.
	p.Inventory().Adds(trtHammerItem, 1)
	p.Inventory().Adds(8794, 1) // saw
	p.Inventory().Adds(trtScuteItem, 6)
	p.Inventory().Adds(trtSeaShellItem, 6)
	p.Inventory().Adds(trtJatobaItem, 10)
	for i := range trtRepairs {
		ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: trtRepairs[i].objectID}
		q.handleObject(ev)
		if !ev.Handled {
			t.Fatalf("repair %d not handled", i)
		}
	}
	p164cStage(t, q.stage(p), trtStageRepairsDone, "repairs done")

	// Tracking: monument then four terrain inspections.
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 15002,
		Text: "Will do. I'm sure I'll have it dealt with in no time!"})
	p164cStage(t, q.stage(p), trtStageTracking, "tracking")
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: trtMonumentObj})
	p164cStage(t, q.stage(p), trtStageTrailFound, "trail found")
	for i := 0; i < 4; i++ {
		q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 58449})
	}
	p164cStage(t, q.stage(p), trtStageUnblockCave, "unblock cave")

	// Unblock with an axe, accept the prompt, kill the gryphon.
	p.Inventory().Adds(1351, 1) // bronze axe
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: trtCaveEntranceObj})
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, Option: "Yes."})
	p164cStage(t, q.stage(p), trtStageGryphonFight, "gryphon fight")
	gryphon := q.trackedNPC(q.caveGryphon, p)
	if gryphon == nil {
		t.Fatal("cave gryphon not spawned")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: gryphon, NpcID: trtGryphonNPC})
	p164cStage(t, q.stage(p), trtStageGryphonDead, "gryphon dead")
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: trtElderKorelNPC,
		Text: "I will meet you there, human."})
	p164cStage(t, q.stage(p), trtStagePearlBriefed, "pearl briefed")

	// Shield from Blunn, Pearl assault, Shellbane death.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 14837, StepID: trtActionShieldGiven})
	if !p81Has(p, trtShieldItem, 1) {
		t.Fatal("shield not given")
	}
	p.SetLocation(trtPearlMooring)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: trtPearlSailorNPC, StepID: trtActionPearlCut})
	p164cStage(t, q.stage(p), trtStagePearlArrived, "pearl arrived")
	boss := q.trackedNPC(q.shellbane, p)
	if boss == nil {
		t.Fatal("shellbane not spawned")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: boss, NpcID: trtShellbaneNPC})
	p164cStage(t, q.stage(p), trtStageShellbaneDead, "shellbane dead")

	// Korel at the Pearl, head home, final line completes.
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: trtPearlKorelNPC, Text: "Very good work, human!"})
	p164cStage(t, q.stage(p), trtStageKorelPearl, "korel pearl")
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: trtPearlKorelNPC,
		Text: "Alright. I'll head back right away."})
	p164cStage(t, q.stage(p), trtStageLeavingPearl, "leaving pearl")
	sailingBefore := p.Skills().Experience(game.SkillSailing)
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 15002, Text: "No, no, no! Thank you, human."})
	if !q.quest.IsComplete(p) {
		t.Fatalf("quest not complete, stage %d", q.stage(p))
	}
	if got := p.Skills().Experience(game.SkillSailing) - sailingBefore; got != trtSailingRewardXP {
		t.Fatalf("sailing XP reward = %d, want %d", got, trtSailingRewardXP)
	}
	journal := q.buildJournal(p, q.quest, q.stage(p), nil)
	if !strings.Contains(strings.Join(journal, "\n"), "QUEST COMPLETE!") {
		t.Fatalf("journal missing completion: %v", journal)
	}
}

type p164cMaceMethod struct{ game.BaseCombatMethod }

func (m *p164cMaceMethod) Type() game.CombatType { return game.CombatTypeMelee }
func (m *p164cMaceMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	return nil
}

func TestPhase164WorkerCAnotherSliceOfHAM(t *testing.T) {
	h := newP164cHarness(t)
	p, _ := newTestPlayer("hamtest")
	q := h.ham

	if q.meetsRequirements(p) {
		t.Fatal("requirements met with nothing done")
	}
	for _, key := range []string{"death_to_the_dorgeshuun", "giant_dwarf", "the_dig_site"} {
		h.completeStub(p, key)
	}
	p164cSetLevel(p, game.SkillAttack, 15)
	p164cSetLevel(p, game.SkillPrayer, 25)
	if !q.meetsRequirements(p) {
		t.Fatal("requirements not met")
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 2315, Hook: hamStartHook})
	p164cStage(t, q.stage(p), hamStageStarted, "start")

	// Tegdak's tools, then dig/clean/hand in all six.
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: hamTegdakNPC, Text: "Here, take this trowel"})
	p164cStage(t, q.stage(p), hamStageDigging, "digging")
	if !hamHasTrowel(p) || !hamHasBrush(p) {
		t.Fatal("tools not given")
	}
	for i := range hamDigSpots {
		spot := &hamDigSpots[i]
		q.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ObjectID: spot.objectID, ItemID: hamTrowelItem})
		if !p81Has(p, spot.dirty, 1) {
			t.Fatalf("spot %d dirty artefact not given", i)
		}
		q.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ObjectID: 23526, ItemID: spot.dirty})
		if !p81Has(p, spot.clean, 1) {
			t.Fatalf("spot %d clean artefact not given", i)
		}
		ev := &plugins.NpcInteractionEvent{Player: p, NpcID: hamTegdakNPC}
		if !q.talkTegdak(ev) {
			t.Fatalf("spot %d Tegdak talk fell through", i)
		}
		q.handleConditionChosen(&game.NpcDialogueConditionEvent{
			Player: p, NPCID: hamTegdakNPC, StepID: spot.conditionID})
		if q.handedIn(p) != i+1 {
			t.Fatalf("handed in = %d, want %d", q.handedIn(p), i+1)
		}
	}
	q.handleConditionChosen(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: hamTegdakNPC, StepID: "VUBFDh"})
	p164cStage(t, q.stage(p), hamStageArtefacts, "artefacts")

	// Scribe -> Oldak sphere -> teleport -> generals.
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: hamScribeNPC, Text: "I'd rather not travel"})
	p164cStage(t, q.stage(p), hamStageScribe, "scribe")
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hamOldakNPC, StepID: hamActionSphere})
	if !p81Has(p, hamSphereItem, 1) {
		t.Fatal("sphere not given")
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hamOldakNPC, StepID: hamActionTeleport})
	p164cStage(t, q.stage(p), hamStageVillage, "village")
	if p.Location() != hamVillageLanding {
		t.Fatalf("teleport landing = %v", p.Location())
	}
	p81Move(p, hamInstanceLanding)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hamWartfaceNPC, StepID: hamActionVillageEnd})
	p164cStage(t, q.stage(p), hamStageAmbush, "ambush")
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: hamArcherNPC,
		NPC: game.NewNPC(hamArcherNPC, hamTowerTiles[0])})
	p164cStage(t, q.stage(p), hamStageAmbush, "one sniper left")
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: hamMageNPC,
		NPC: game.NewNPC(hamMageNPC, hamTowerTiles[1])})
	p164cStage(t, q.stage(p), hamStageSnipers, "snipers dead")

	// Kidnap cutscene gives the mace; sergeants send us in.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hamBentnozeNPC, StepID: hamActionKidnapEnd})
	p164cStage(t, q.stage(p), hamStageKidnapped, "kidnapped")
	if !hamHasMace(p) {
		t.Fatal("ancient mace not given")
	}
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: hamMossNPC, Text: "Grubfoot say pink robe man"})
	p164cStage(t, q.stage(p), hamStageTunnel, "tunnel")

	// Enter tunnel, hide, patrol passes, corridor engages.
	q.handleCaveZoneEnter(&plugins.ZoneEvent{Player: p})
	if p.Location() != hamTunnelLanding {
		t.Fatalf("tunnel landing = %v", p.Location())
	}
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hamCrateObj})
	if p.Location() != hamHidingTile {
		t.Fatalf("hiding tile = %v", p.Location())
	}
	h.tick(3)
	if !p81Flag(p, hamAttrPatrol) {
		t.Fatal("patrol did not pass")
	}
	p.SetLocation(game.Location{X: 2412, Y: 5530, Z: 0})
	q.handleGuardZoneEnter(&plugins.ZoneEvent{Player: p})
	if !p81Flag(p, hamAttrEngaged) {
		t.Fatal("guards not engaged")
	}

	// Descend to the railway: Sigmund exposed.
	claim := &ladders.ClimbClaimEvent{Player: p, ObjectID: hamLadderRailObj}
	q.handleLadders(claim)
	if !claim.Handled || !q.exposed(p) || p.Location() != hamRailwayLanding {
		t.Fatalf("descend handled=%v exposed=%v loc=%v",
			claim.Handled, q.exposed(p), p.Location())
	}
	sigmund := q.trackedNPC(p, "sigmund")
	if sigmund == nil {
		t.Fatal("sigmund not spawned")
	}

	// Prayer gate: ordinary hit zeroes; the special (once
	// registered by combat content) breaks it. Register a
	// stand-in special here to prove the gate's shape.
	_ = sigmund.GetCombat() // bind combatant identity
	_ = p.GetCombat()
	damage := game.NewHitDamage(10, game.HitMaskRed)
	q.handleSigmundHit(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &sigmund.Mobile,
		CombatType: plugins.CombatTypeMelee,
		Hit:        game.NewPendingHit(&p.Mobile, &sigmund.Mobile, nil, 0),
		Damage:     damage, Accurate: true})
	if damage.Damage() != 0 {
		t.Fatalf("ordinary hit damage = %d, want 0", damage.Damage())
	}
	method := &p164cMaceMethod{}
	game.RegisterCombatSpecial(&game.CombatSpecial{
		ID: hamMaceSpecialID, Method: method})
	damage = game.NewHitDamage(10, game.HitMaskRed)
	q.handleSigmundHit(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &sigmund.Mobile,
		CombatType: plugins.CombatTypeMelee,
		Hit:        game.NewPendingHit(&p.Mobile, &sigmund.Mobile, method, 0),
		Damage:     damage, Accurate: true})
	if damage.Damage() != 10 || !q.specialUsed(p) {
		t.Fatalf("special damage=%d used=%v", damage.Damage(), q.specialUsed(p))
	}
	p164cStage(t, q.stage(p), hamStageRailway, "railway")
	h.tick(2)

	// Kill Sigmund, untie, open the train, complete.
	q.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: sigmund, NpcID: hamSigmundNPC})
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hamSigmundNPC, StepID: hamActionUntie})
	if !q.untied(p) {
		t.Fatal("zanik not untied")
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hamSigmundNPC, StepID: hamActionTrainOpen})
	miningBefore := p.Skills().Experience(game.SkillMining)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hamSigmundNPC, StepID: hamActionComplete})
	if !q.quest.IsComplete(p) {
		t.Fatalf("quest not complete, stage %d", q.stage(p))
	}
	if got := p.Skills().Experience(game.SkillMining) - miningBefore; got != hamMiningRewardXP {
		t.Fatalf("mining XP reward = %d, want %d", got, hamMiningRewardXP)
	}
}

func TestPhase164WorkerCDefenderOfVarrock(t *testing.T) {
	h := newP164cHarness(t)
	p, session := newTestPlayer("dovtest")
	q := h.dov

	// Start choice refuses without requirements, then starts.
	q.play(p, dovEliasChatNPC, dovVarStart, nil)
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, Option: "Yes."})
	p164cStage(t, q.stage(p), 0, "refused start")
	for _, key := range append([]string{"shield_of_arrav"}, dovPrereqQuests...) {
		h.completeStub(p, key)
	}
	p.SetAttribute("shield-of-arrav.gang", 2)
	p164cSetLevel(p, game.SkillSmithing, 55)
	p164cSetLevel(p, game.SkillHunter, 52)
	q.play(p, dovEliasChatNPC, dovVarStart, nil)
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, Option: "Yes."})
	p164cStage(t, q.stage(p), dovStageAccepted, "accepted")

	// Follow, then the six-clue trail (decoy first).
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "SH3bFy"})
	p164cStage(t, q.stage(p), dovStageFollowing, "following")
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dovClueSign})
	if q.trailCount(p) != 0 {
		t.Fatal("decoy advanced the trail")
	}
	for i, clue := range dovTrailOrder {
		at := game.Location{X: 3300, Y: 3500, Z: 0}
		if clue == dovClueInitial {
			at = dovInitialTile
		}
		q.handleObject(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: clue, Location: at})
		if q.trailCount(p) != i+1 {
			t.Fatalf("trail count = %d, want %d", q.trailCount(p), i+1)
		}
		if clue == dovCluePlant1 {
			q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "dNPSQl"})
			if !p81Has(p, dovKeyItem, 1) {
				t.Fatal("grubby key not given")
			}
		}
	}
	p164cStage(t, q.stage(p), dovStageTrackMax, "tracked")

	// Trapdoor: prompt, descend into the base.
	q.handleObject(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: dovTrapdoorObj, Location: dovTrapdoorTile})
	p164cStage(t, q.stage(p), dovStageTrapdoor, "trapdoor")
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, Option: "Let's do it."})
	p164cStage(t, q.stage(p), dovStageBase, "base")
	if p.Location() != dovBaseEntry {
		t.Fatalf("base entry = %v", p.Location())
	}
	h.tick(2)

	// Balcony, bottles line, mist from zombies, gate 1.
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dovBalcony1Obj})
	p164cStage(t, q.stage(p), dovStageBalcony1, "balcony 1")
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, Text: "Very well. I'll meet you in the palace"})
	p164cStage(t, q.stage(p), dovStageBottles, "bottles")
	if len(h.ground.Items()) == 0 {
		t.Fatal("bottle spawns not seeded")
	}
	fillMist := func() {
		t.Helper()
		p.Inventory().Adds(dovBottleItem, 1)
		zombie := game.NewNPC(12720, game.Location{X: 3540, Y: 4575, Z: 0})
		q.handleZombieDeath(&plugins.NpcDeathEvent{
			Killer: p, NPC: zombie, NpcID: 12720})
		q.handleObject(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: dovMistObj})
	}
	p.SetLocation(game.Location{X: 3540, Y: 4575, Z: 0})
	for i := 0; i < 3; i++ {
		fillMist()
	}
	if dovMistBottles(p) != 3 {
		t.Fatalf("mist bottles = %d, want 3", dovMistBottles(p))
	}
	p.SetLocation(dovGate1West)
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dovGate1Obj})
	h.tick(2)
	p164cStage(t, q.stage(p), dovStageArrav, "arrav")
	if p.Location() != dovGate1East {
		t.Fatalf("gate 1 crossing = %v", p.Location())
	}
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, Text: "I'm sorry, he calls to me"})
	p164cStage(t, q.stage(p), dovStageArravDone, "arrav done")

	// Refill and open gate 2, balcony 2, leave by ladder.
	for i := 0; i < 3; i++ {
		fillMist()
	}
	p.SetLocation(dovGate2West)
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dovGate2Obj})
	h.tick(2)
	p164cStage(t, q.stage(p), dovStageBalcony2, "gate 2")
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dovBalcony2Obj})
	claim := &ladders.ClimbClaimEvent{Player: p, ObjectID: dovLadderExit}
	q.handleLadders(claim)
	if !claim.Handled {
		t.Fatal("exit ladder not claimed")
	}
	p164cStage(t, q.stage(p), dovStagePalace, "palace")

	// Rovin briefs, Ramarno, imbue, forge dream.
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "BebI-p"})
	p164cStage(t, q.stage(p), dovStageRovin, "rovin")
	ev := &plugins.NpcInteractionEvent{Player: p, NpcID: dovRamarnoNPC}
	if !q.talkRamarno(ev) {
		t.Fatal("ramarno talk fell through")
	}
	q.play(p, dovRamarnoNPC, dovVarRamarno, nil)
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, Option: "I need your help with a shield."})
	p164cStage(t, q.stage(p), dovStageRamarno, "ramarno")
	p.Inventory().Adds(dovChaosCore, 1)
	p.Inventory().Adds(dovBarroniteDep, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dovChaosCore, UsedWithItemID: dovBarroniteDep})
	if !p81Has(p, dovImbuedItem, 1) {
		t.Fatal("imbued barronite not made")
	}
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dovForgeObj, ItemID: dovImbuedItem})
	p164cStage(t, q.stage(p), dovStageForge, "forge")
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "f7q7yU"})
	p164cStage(t, q.stage(p), dovStageDream, "dream")

	// Shield handed over via Rovin.
	ev = &plugins.NpcInteractionEvent{Player: p, NpcID: dovRovinNPC}
	if !q.talkRovin(ev) {
		t.Fatal("rovin shield talk fell through")
	}
	p164cStage(t, q.stage(p), dovStageVision, "vision")
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "dC8HMf"})
	p164cStage(t, q.stage(p), dovStageShield, "shield")
	if !p81Has(p, dovShieldItem, 1) {
		t.Fatal("shield not given")
	}

	// Reldo scrolls -> list -> census -> descendant.
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, Text: "That's perfect! Thanks, Reldo."})
	p164cStage(t, q.stage(p), dovStageScrolls, "scrolls")
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "jiqhlV"})
	p164cStage(t, q.stage(p), dovStageList, "list")
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dovCensusObj})
	p164cStage(t, q.stage(p), dovStageCensus, "census")
	if len(session.interfaces) == 0 ||
		session.interfaces[len(session.interfaces)-1] != dovCensusInterface {
		t.Fatalf("census interface not opened: %v", session.interfaces)
	}
	if !q.handleCensusButton(&plugins.ButtonClickEvent{
		Player: p, ButtonID: (dovCensusInterface << 16) | 9}) {
		t.Fatal("census next-page not claimed")
	}
	if q.censusPage(p) != 1 {
		t.Fatalf("census page = %d, want 1", q.censusPage(p))
	}
	descendant := q.descendant(p)
	handler := q.talkCandidate(descendant)
	if !handler(&plugins.NpcInteractionEvent{Player: p, NpcID: 999}) {
		t.Fatal("candidate talk fell through")
	}
	p164cStage(t, q.stage(p), dovStageDescendant, "descendant")

	// Dimintheis cutscene -> army -> departs -> complete.
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "eUroT0"})
	p164cStage(t, q.stage(p), dovStageResponds, "responds")
	h.tick(2)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "5CmvoK"})
	p164cStage(t, q.stage(p), dovStageArmy, "army")
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "eRxQvK"})
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "QJMciX"})
	p164cStage(t, q.stage(p), dovStageDeparts, "departs")
	smithingBefore := p.Skills().Experience(game.SkillSmithing)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "_NZz-1"})
	if !q.quest.IsComplete(p) {
		t.Fatalf("quest not complete, stage %d", q.stage(p))
	}
	if got := p.Skills().Experience(game.SkillSmithing) - smithingBefore; got != 15000 {
		t.Fatalf("smithing XP reward = %d, want 15000", got)
	}
}
