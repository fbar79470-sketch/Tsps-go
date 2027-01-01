package quests

// Desert Treasure II tests: registered directly with
// prerequisite stubs (production registration is wired
// in quests.go).

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type dt2Env struct {
	rt      *runtime
	hub     *plugins.Hub
	quest   *desertTreasureII
	starts  []*game.StartNamedRequest
	xpOpens int
}

func newDT2Env(t *testing.T) *dt2Env {
	t.Helper()
	env := &dt2Env{rt: newRuntime()}
	plugin := plugins.Plugin{
		Name: "DesertTreasureIITest",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range dt2PrereqKeys {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.quest = registerDesertTreasureII(env.rt, api)
			api.OnCustomEvent("xpreward:open", func(payload any) { env.xpOpens++ })
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					env.starts = append(env.starts, req)
					req.Handled = true
				}
			})
		},
	}
	env.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	env.hub.SetTaskManager(game.NewTaskManager())
	env.hub.SetMultiChatboxPrompt(game.NewMultiChatboxPrompt(nil))
	env.hub.Load()
	return env
}

func (env *dt2Env) completePrereqs(p *game.Player) {
	for _, key := range dt2PrereqKeys {
		env.rt.questByKey(key).SetStage(p, 10)
	}
}

func dt2ReadyPlayer(env *dt2Env, name string) (*game.Player, *fakeSession) {
	p, session := newTestPlayer(name)
	env.completePrereqs(p)
	p.SetSpellbook(game.SpellbookAncient)
	for _, skill := range []int{game.SkillFiremaking, game.SkillMagic,
		game.SkillThieving, game.SkillHerblore, game.SkillRunecrafting,
		game.SkillConstruction} {
		p.Skills().SetLevel(skill, 99)
	}
	return p, session
}

func TestDT2Registration(t *testing.T) {
	env := newDT2Env(t)
	def := env.quest.quest.Def()
	if def.Key != "desert_treasure_ii" || def.VarpID != 3786 ||
		def.VarbitID != 14862 || def.QuestPoints != 5 {
		t.Fatalf("def = %+v", def)
	}
	if *def.StartedValue != 1 || *def.CompletionValue != 12 {
		t.Fatalf("started/completion = %d/%d", *def.StartedValue, *def.CompletionValue)
	}
	p, _ := newTestPlayer("dt2reg")
	if got := def.VarbitValue(12, p); got != 118 {
		t.Fatalf("completion varbit = %d, want 118", got)
	}
	if got := def.VarbitValue(7, p); got != 42 {
		t.Fatalf("chapters-open varbit = %d, want 42", got)
	}
	journal := def.BuildJournal(p, env.quest.quest, 0, nil)
	if len(journal) == 0 || !strings.Contains(journal[0], "Ancient Vault") {
		t.Fatalf("journal = %v", journal)
	}
}

func TestDT2StartGating(t *testing.T) {
	env := newDT2Env(t)
	p, session := newTestPlayer("dt2gate")
	door := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: dt2VaultDoorObj,
		Location: game.Location{X: 3511, Y: 2970, Z: 0},
	}
	if !env.quest.objectInteraction(door) {
		t.Fatal("vault door not handled")
	}
	if !session.hasMessage("You need to be on the Ancient Magicks spellbook to investigate the vault.") {
		t.Fatalf("messages = %v", session.messages)
	}
	p2, session2 := dt2ReadyPlayer(env, "dt2gate2")
	p2.Skills().SetLevel(game.SkillFiremaking, 1)
	door.Player = p2
	env.quest.objectInteraction(door)
	if !session2.hasMessage("You need 75 Firemaking to investigate the vault.") {
		t.Fatalf("messages = %v", session2.messages)
	}
	p3, session3 := dt2ReadyPlayer(env, "dt2gate3")
	env.rt.questByKey("temple_of_the_eye").SetStage(p3, 0)
	door.Player = p3
	env.quest.objectInteraction(door)
	if !session3.hasMessage("You must complete temple of the eye first.") {
		t.Fatalf("messages = %v", session3.messages)
	}
}

func TestDT2Playthrough(t *testing.T) {
	env := newDT2Env(t)
	q := env.quest
	p, session := dt2ReadyPlayer(env, "dt2play")

	// Start at the vault door (prompt auto-accepted via
	// startAtVaultDoor, as the prompt callback does).
	q.startAtVaultDoor(p)
	if q.stage(p) != dt2StageStarted {
		t.Fatalf("stage = %d", q.stage(p))
	}
	if !session.hasMessage("You've started a new quest: <col=081190>" + dt2Page + "</col>") {
		t.Fatalf("messages = %v", session.messages)
	}

	// Smith intro, then inspect statues + plaque.
	q.talkSmith(&plugins.NpcInteractionEvent{Player: p, NpcID: dt2SmithNPC})
	for _, obj := range dt2StatueObjs {
		q.objectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: obj})
	}
	q.objectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dt2PlaqueObj})
	if got := q.nativeProgress(q.stage(p), p); got != 8 {
		t.Fatalf("native after inspect = %d, want 8", got)
	}
	q.talkSmith(&plugins.NpcInteractionEvent{Player: p, NpcID: dt2SmithNPC})
	if q.stage(p) != dt2StageVault {
		t.Fatalf("stage = %d, want vault", q.stage(p))
	}
	q.talkTerry(&plugins.NpcInteractionEvent{Player: p, NpcID: dt2TerryNPC})
	if q.stage(p) != dt2StageDig {
		t.Fatalf("stage = %d, want dig", q.stage(p))
	}
	q.talkBanikan(&plugins.NpcInteractionEvent{Player: p, NpcID: dt2BanikanNPC})
	if q.stage(p) != dt2StageRocks {
		t.Fatalf("stage = %d, want rocks", q.stage(p))
	}
	// Crate pickaxe, mine rocks, kill guardian.
	q.objectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dt2CrateObj})
	q.objectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dt2RocksObj})
	if q.stage(p) != dt2StageGuardian {
		t.Fatalf("stage = %d, want guardian", q.stage(p))
	}
	q.npcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: dt2GuardianNPC})
	if q.stage(p) != dt2StageMachine {
		t.Fatalf("stage = %d, want machine", q.stage(p))
	}
	// Banikan brief, altar imbue, golem cells + records.
	q.talkBanikan(&plugins.NpcInteractionEvent{Player: p, NpcID: dt2BanikanNPC})
	q.objectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dt2AltarObj})
	if p.Inventory().GetAmount(dt2ChargedCellItem) != 8 {
		t.Fatalf("charged cells = %d", p.Inventory().GetAmount(dt2ChargedCellItem))
	}
	q.objectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dt2GolemObj}) // inspect
	q.objectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dt2GolemObj}) // insert+solve
	if !dt2Flag(p, dt2AttrGolemSolved) {
		t.Fatal("golem not solved")
	}
	for i := 0; i < 4; i++ {
		q.objectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dt2GolemObj})
	}
	if dt2Int(p, dt2AttrSearchedNames) != 15 {
		t.Fatalf("searched = %d", dt2Int(p, dt2AttrSearchedNames))
	}
	q.talkBanikan(&plugins.NpcInteractionEvent{Player: p, NpcID: dt2BanikanNPC})
	if q.stage(p) != dt2StageChapters {
		t.Fatalf("stage = %d, want chapters", q.stage(p))
	}
	if got := q.nativeProgress(q.stage(p), p); got != 42 {
		t.Fatalf("native chapters open = %d, want 42", got)
	}

	// Four chapters in Wiki order: talk chain, boss death,
	// place medallion (last one returns via the door).
	bosses := []struct {
		key   string
		npcID int
		talks []func(*plugins.NpcInteractionEvent) bool
	}{
		{"vardorvis", 12223, []func(*plugins.NpcInteractionEvent) bool{q.talkElissa, q.talkBarus, q.talkKasonde}},
		{"leviathan", 12214, []func(*plugins.NpcInteractionEvent) bool{q.talkCatalyticGuardian, q.talkPersten}},
		{"sucellus", 12166, []func(*plugins.NpcInteractionEvent) bool{q.talkMalleta}},
		{"whisperer", 12204, []func(*plugins.NpcInteractionEvent) bool{q.talkRamarno, q.talkPrescott, q.talkKetla}},
	}
	for i, boss := range bosses {
		for _, talk := range boss.talks {
			talk(&plugins.NpcInteractionEvent{Player: p, NpcID: 1})
		}
		q.npcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: boss.npcID})
		ch := dt2ChapterByKey(boss.key)
		if !dt2Has(p, ch.medal) {
			t.Fatalf("%s medallion not awarded", boss.key)
		}
		// Boss-defeated answerer agrees.
		req := map[string]any{"player": p, "boss": boss.key}
		q.answerBossDefeated(req)
		if req["defeated"] != true {
			t.Fatalf("%s boss-defeated not answered", boss.key)
		}
		if i < 3 {
			q.objectInteraction(&plugins.ObjectInteractionEvent{
				Player: p, ObjectID: dt2StatueObjs[ch.statue]})
			if dt2Has(p, ch.medal) || !q.chapterPlaced(p, ch) {
				t.Fatalf("%s medallion not placed", boss.key)
			}
		}
	}
	if q.placedCount(p) != 3 {
		t.Fatalf("placed = %d, want 3", q.placedCount(p))
	}
	// Last medallion to the vault door opens the finale.
	q.objectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: dt2VaultDoorObj,
		Location: game.Location{X: 3511, Y: 2970, Z: 0},
	})
	if q.stage(p) != dt2StageFinale {
		t.Fatalf("stage = %d, want finale", q.stage(p))
	}
	if got := q.nativeProgress(q.stage(p), p); got != 100 {
		t.Fatalf("native finale = %d, want 100", got)
	}
	// Wights in order.
	q.talkSmith(&plugins.NpcInteractionEvent{Player: p, NpcID: dt2SmithNPC})
	for _, wight := range []int{dt2WightAssassinNPC, dt2WightKetlaNPC,
		dt2WightKasondeNPC, dt2WightPerstenNPC} {
		q.npcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: wight})
	}
	if !dt2Flag(p, dt2AttrWightsDone) {
		t.Fatal("wights not done")
	}
	// Aftermath completion marker rewards and completes.
	p81Give(p, dt2RingVisibilityItem, 1)
	q.dialogueAction(&game.NpcDialogueActionEvent{Player: p, StepID: "xGIiPZ"})
	if !q.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if p.Inventory().GetAmount(dt2RingShadowsUnchg) != 1 {
		t.Fatalf("ring of shadows = %d", p.Inventory().GetAmount(dt2RingShadowsUnchg))
	}
	if p.Inventory().GetAmount(dt2RingVisibilityItem) != 0 {
		t.Fatal("ring of visibility not replaced")
	}
	if p.Inventory().GetAmount(dt2AncientLampItem) != 3 {
		t.Fatalf("ancient lamps = %d", p.Inventory().GetAmount(dt2AncientLampItem))
	}
	if got := dt2Int(p, questPointsAttribute); got != 5 {
		t.Fatalf("quest points = %d, want 5", got)
	}
	journal := q.journal(p, q.quest, 12, nil)
	if !strings.Contains(strings.Join(journal, " "), "QUEST COMPLETE") {
		t.Fatalf("journal = %v", journal)
	}
}

func TestDT2MedallionBankAndLamp(t *testing.T) {
	env := newDT2Env(t)
	q := env.quest
	p, session := dt2ReadyPlayer(env, "dt2bank")
	event := &plugins.CanBankItemEvent{Player: p, Item: game.NewItem(28404, 1)}
	q.canBankItem(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("medallion banking not refused")
	}
	if !session.hasMessage("The medallion cannot be placed in the bank.") {
		t.Fatalf("messages = %v", session.messages)
	}
	// Lamp rub opens the XP reward only after completion.
	p81Give(p, dt2AncientLampItem, 1)
	slot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().Get(i).ID() == dt2AncientLampItem {
			slot = i
		}
	}
	action := &plugins.PluginItemActionEvent{
		Player: p, ItemID: dt2AncientLampItem, Slot: slot, Option: "Rub",
	}
	q.itemAction(action)
	if action.Handled {
		t.Fatal("lamp handled before completion")
	}
	q.quest.SetStage(p, dt2StageComplete)
	q.itemAction(action)
	if !action.Handled || env.xpOpens != 1 {
		t.Fatalf("lamp after completion: handled=%v xpOpens=%d", action.Handled, env.xpOpens)
	}
}

func TestDT2LegacyStageMigration(t *testing.T) {
	env := newDT2Env(t)
	q := env.quest
	p, _ := newTestPlayer("dt2legacy")
	q.quest.SetStage(p, 9)
	p.SetAttribute(dt2AttrPlaced, 1<<0) // vardorvis placed
	q.login(&plugins.PlayerLoginEvent{Player: p})
	if q.stage(p) != dt2StageChapters {
		t.Fatalf("stage = %d, want chapters", q.stage(p))
	}
	if slots := q.medallionSlots(p); slots[0] != 1 {
		t.Fatalf("slots = %v", slots)
	}
}
