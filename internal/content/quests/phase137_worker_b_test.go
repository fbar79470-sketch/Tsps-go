// Phase 137 worker-B tests: Scrambled!, Zogre Flesh
// Eaters, Grim Tales and Throne of Miscellania, registered
// directly on a fresh runtime (quests.go wiring is the
// coordinator's) with prerequisite quest stubs and a
// recording dialogue playback.
package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p137bHarness struct {
	rt      *runtime
	hub     *plugins.Hub
	scr     *scrambled
	zfe     *zogreFleshEaters
	gtl     *grimTales
	tm      *throneOfMiscellania
	spawned []*game.NPC
	removed []*game.NPC
	objects []plugins.GameObject
	starts  []*game.StartNamedRequest
}

type p137bObjectManager struct{ h *p137bHarness }

func (m p137bObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.h.objects = append(m.h.objects, obj)
}
func (m p137bObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {
	for i, existing := range m.h.objects {
		if existing == obj {
			m.h.objects = append(m.h.objects[:i], m.h.objects[i+1:]...)
			return
		}
	}
}
func (m p137bObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m p137bObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject     { return nil }
func (m p137bObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject  { return nil }
func (m p137bObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m p137bObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m p137bObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	for _, obj := range m.h.objects {
		if obj.ID() == id && obj.Location() == loc {
			return obj
		}
	}
	return nil
}
func (m p137bObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m p137bObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (m p137bObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (m p137bObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m p137bObjectManager) RemovePluginObjects() int             { return 0 }
func (m p137bObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func newP137bHarness(t *testing.T) *p137bHarness {
	t.Helper()
	h := &p137bHarness{rt: newRuntime()}
	questsPlugin := plugins.Plugin{
		Name: "P137bQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			for _, key := range []string{
				"children_of_the_sun", "jungle_potion", "big_chompy_bird_hunting",
				"witchs_house", "fremennik_trials", "heroes_quest",
			} {
				h.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100),
				})
			}
			h.scr = registerScrambled(h.rt, api)
			h.zfe = registerZogreFleshEaters(h.rt, api)
			h.gtl = registerGrimTales(h.rt, api)
			h.tm = registerThroneOfMiscellania(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "P137bPlayback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					h.starts = append(h.starts, req)
					req.Handled = true
				}
			})
		},
	}
	h.hub = plugins.NewHub(
		[]plugins.Plugin{questsPlugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true},
	)
	h.hub.SetTaskManager(game.NewTaskManager())
	h.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		h.spawned = append(h.spawned, npc)
		return npc
	})
	h.hub.SetNpcRemover(func(npc *game.NPC) bool {
		h.removed = append(h.removed, npc)
		npc.SetRegistered(false)
		return true
	})
	h.hub.SetObjectManager(p137bObjectManager{h: h})
	h.hub.Load()
	return h
}

func (h *p137bHarness) lastStart(t *testing.T) *game.StartNamedRequest {
	t.Helper()
	if len(h.starts) == 0 {
		t.Fatal("no transcript started")
	}
	return h.starts[len(h.starts)-1]
}

func p137bVariant(selectFn func(*plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice,
	p *game.Player, npcID int) string {
	choice := selectFn(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func p137bCompletePrereq(h *p137bHarness, p *game.Player, key string) {
	h.rt.questByKey(key).SetStage(p, 100)
}

func TestScrambledRequirementsJigsawAndReward(t *testing.T) {
	h := newP137bHarness(t)
	p, _ := newTestPlayer("scrtest")

	if h.scr.meetsRequirements(p) {
		t.Fatal("requirements met without Children of the Sun or levels")
	}
	p137bCompletePrereq(h, p, "children_of_the_sun")
	p.Skills().SetMaxLevel(game.SkillConstruction, 38)
	p.Skills().SetMaxLevel(game.SkillCooking, 36)
	p.Skills().SetMaxLevel(game.SkillSmithing, 35)
	if !h.scr.meetsRequirements(p) {
		t.Fatal("requirements not met with prereq and levels")
	}
	if got := p137bVariant(h.scr.selectVariant, p, scrAlanNPC); got == "" {
		t.Fatal("Alan has no variant at stage 0")
	}
	if lines := h.scr.buildJournal(p, h.scr.quest, 0, nil); len(lines) == 0 {
		t.Fatal("empty journal at stage 0")
	}

	// Jigsaw: 26 pieces at stage 24 completes to stage 26.
	h.scr.quest.SetStage(p, scrStageFixing)
	for piece := 0; piece < scrJigsawPieces; piece++ {
		h.scr.handleJigsawTrigger(&plugins.InterfaceActionClickEvent{
			Player: p, ScriptTrigger: true,
			GroupID: scrJigsawGroup, ChildID: scrJigsawChild, Slot: piece,
		})
	}
	if got := h.scr.quest.GetStage(p); got != scrStageFixed {
		t.Fatalf("stage after jigsaw = %d, want %d", got, scrStageFixed)
	}
	if !h.scr.jigsawComplete(p) {
		t.Fatal("jigsaw mask incomplete")
	}

	// Completion grants XP and the scroll.
	before := p.Skills().Experience(game.SkillConstruction)
	h.scr.quest.SetStage(p, scrStageFinale)
	if !h.scr.quest.Complete(p, CompleteOptions{}) {
		t.Fatal("Complete returned false")
	}
	if got := p.Skills().Experience(game.SkillConstruction) - before; got != 5000 {
		t.Fatalf("construction XP = %d, want 5000", got)
	}
	if !h.scr.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
}

func TestZogreRequirementsEvidenceAndReward(t *testing.T) {
	h := newP137bHarness(t)
	p, _ := newTestPlayer("zfetest")

	if h.zfe.requirementsMet(p) {
		t.Fatal("requirements met without levels or prereqs")
	}
	for skill, level := range map[int]int{
		game.SkillRanged: 30, game.SkillFletching: 30,
		game.SkillSmithing: 4, game.SkillHerblore: 8,
	} {
		p.Skills().SetCurrentLevel(skill, level, true)
		p.Skills().SetMaxLevel(skill, level)
	}
	h.rt.questByKey("jungle_potion").SetStage(p, 12)
	h.rt.questByKey("big_chompy_bird_hunting").SetStage(p, 65)
	if !h.zfe.requirementsMet(p) {
		t.Fatal("requirements not met with levels and prereq stages")
	}
	if got := p137bVariant(h.zfe.selectVariant, p, 860); got == "" {
		t.Fatal("Grish has no variant at stage 0")
	}
	if lines := h.zfe.buildJournal(p, h.zfe.quest, 0, nil); len(lines) == 0 {
		t.Fatal("empty journal at stage 0")
	}

	// Slash Bash death at stage 10 advances to 12.
	h.zfe.quest.SetStage(p, 10)
	h.zfe.spawnSlashBash(p)
	npc := h.zfe.slashBashByPlay[p]
	if npc == nil {
		t.Fatal("Slash Bash not spawned")
	}
	h.zfe.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: npc, NpcID: npc.ID})
	if got := h.zfe.quest.GetStage(p); got != 12 {
		t.Fatalf("stage after Slash Bash death = %d, want 12", got)
	}

	// Completion: 3 ourg + 2 zogre bones total.
	h.zfe.quest.Complete(p, CompleteOptions{})
	if got := p.Inventory().GetAmount(4834); got != 3 {
		t.Fatalf("ourg bones = %d, want 3", got)
	}
	if got := p.Inventory().GetAmount(4812); got != 2 {
		t.Fatalf("zogre bones = %d, want 2", got)
	}
}

func TestGrimTalesPianoPendantBeanstalkAndGlod(t *testing.T) {
	h := newP137bHarness(t)
	p, _ := newTestPlayer("gtltest")

	if h.gtl.meetsRequirements(p) {
		t.Fatal("requirements met without Witch's House or levels")
	}
	p137bCompletePrereq(h, p, "witchs_house")
	for skill, level := range map[int]int{
		game.SkillFarming: 45, game.SkillHerblore: 52, game.SkillThieving: 58,
		game.SkillAgility: 59, game.SkillWoodcutting: 71,
	} {
		p.Skills().SetCurrentLevel(skill, level, true)
		p.Skills().SetMaxLevel(skill, level)
	}
	if !h.gtl.meetsRequirements(p) {
		t.Fatal("requirements not met with prereq and levels")
	}
	if got := h.gtl.wireValue(gtlStageComplete, p); got != 60 {
		t.Fatalf("wire complete = %d, want 60", got)
	}
	if got := h.gtl.wireValue(gtlStageStarted, p); got != 10 {
		t.Fatalf("wire started = %d, want 10", got)
	}

	// Piano tune at stage 4 opens the piano; a wrong note
	// resets progress.
	h.gtl.quest.SetStage(p, gtlStagePendant)
	h.gtl.pressPianoNote(p, "upper-e")
	h.gtl.pressPianoNote(p, "a") // wrong: resets
	if got := h.gtl.pianoProgress(p); got != 0 {
		t.Fatalf("piano progress after wrong note = %d, want 0", got)
	}
	for _, note := range gtlPianoTune {
		h.gtl.pressPianoNote(p, note)
	}
	if !h.gtl.hasBit(p, gtlBitPianoOpen) {
		t.Fatal("piano not open after full tune")
	}

	// Pendant take advances 4 -> 5.
	h.gtl.takePendant(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: gtlPendantObj, Location: gtlPendantTile,
	})
	if got := h.gtl.quest.GetStage(p); got != gtlStageFound {
		t.Fatalf("stage after pendant = %d, want %d", got, gtlStageFound)
	}

	// Plant + water swaps the mound and spawns Glod at 9;
	// his death drops the goblin and advances to 10.
	h.gtl.installWorld()
	h.gtl.quest.SetStage(p, gtlStageBeans)
	p.Inventory().Adds(gtlMagicBeans, 1)
	p.Inventory().Adds(gtlSeedDibberItem, 1)
	h.gtl.plantBeans(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: gtlMagicBeans, ObjectID: gtlEarthMoundObj,
		Location: gtlEarthMoundTile,
	})
	if got := h.gtl.quest.GetStage(p); got != gtlStagePlanted {
		t.Fatalf("stage after planting = %d, want %d", got, gtlStagePlanted)
	}
	p.Inventory().Adds(5340, 1)
	h.gtl.waterMound(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: 5340, ObjectID: gtlBeanMoundObj,
		Location: gtlEarthMoundTile,
	})
	if got := h.gtl.quest.GetStage(p); got != gtlStageGrown {
		t.Fatalf("stage after watering = %d, want %d", got, gtlStageGrown)
	}
	glod := h.gtl.glodByPlayer[p]
	if glod == nil {
		t.Fatal("Glod not spawned at stage 9")
	}
	h.gtl.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: glod, NpcID: gtlGlodNPC})
	if got := h.gtl.quest.GetStage(p); got != gtlStageGoblin {
		t.Fatalf("stage after Glod death = %d, want %d", got, gtlStageGoblin)
	}

	// Sylas epilogue line completes at stage 13; helmet given.
	h.gtl.quest.SetStage(p, gtlStageCut)
	h.gtl.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: gtlSylasNPC,
		Text: "Anyway, I have removed the potion now, so all is well.",
	})
	if !h.gtl.quest.IsComplete(p) {
		t.Fatal("quest not complete after epilogue line")
	}
	if !p81Has(p, gtlDwarvenHelmet, 1) {
		t.Fatal("dwarven helmet not given")
	}
}

func TestThroneCourtshipApprovalAndTreaty(t *testing.T) {
	h := newP137bHarness(t)
	p, _ := newTestPlayer("tmtest")

	// Start hook refuses without prereqs, starts with them.
	h.tm.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: tmVargasNPC, Hook: "quest:throne-of-miscellania:start",
	})
	if got := h.tm.quest.GetStage(p); got != 0 {
		t.Fatalf("stage after refused start = %d, want 0", got)
	}
	p137bCompletePrereq(h, p, "fremennik_trials")
	p137bCompletePrereq(h, p, "heroes_quest")
	h.tm.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: tmVargasNPC, Hook: "quest:throne-of-miscellania:start",
	})
	if got := h.tm.quest.GetStage(p); got != tmStarted {
		t.Fatalf("stage after start = %d, want %d", got, tmStarted)
	}

	// Court Astrid (default partner): intro, answers,
	// flowers, dance emote, formal introduction.
	if got := p137bVariant(h.tm.selectVariant, p, 3667); !strings.Contains(got, "talking-to-princess-astrid") {
		t.Fatalf("astrid intro variant = %q", got)
	}
	for _, answer := range []string{"Archery is a noble art!", "Hahahaha!", "He's been very helpful."} {
		h.tm.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: 3667, Option: answer})
	}
	if h.tm.bits(p)&tmS1All != tmS1All {
		t.Fatal("s1 dialogues not recorded")
	}
	p.Inventory().Adds(2460, 1)
	h.tm.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 3667, ItemID: 2460,
	})
	if !h.tm.hasBit(p, tmBitS1Give) || p81Has(p, 2460, 1) {
		t.Fatal("flowers not consumed/recorded")
	}
	p.SetLocation(game.Location{X: 2502, Y: 3867, Z: 1})
	h.tm.handleEmote(map[string]any{"player": p, "slot": 12})
	if !h.tm.hasBit(p, tmBitS1Emote) {
		t.Fatal("dance emote not recorded")
	}
	if got := p137bVariant(h.tm.selectVariant, p, 3667); !strings.Contains(got, "sufficient-approval") {
		t.Fatalf("formal variant = %q", got)
	}

	// Ring after kiss: proposal consumes the ring, trust +
	// married, stage 20.
	h.tm.setBits(p, h.tm.bits(p)|tmS2All|tmS3All|tmBitS2Give|tmBitGiftTalk|tmBitKiss)
	p.Inventory().Adds(1635, 1)
	h.tm.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 3667, ItemID: 1635,
	})
	if !p81Has(p, 1635, 1) {
		t.Fatal("ring consumed before proposal accepted")
	}
	h.tm.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: 3667, Option: "Yes"})
	h.tm.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: 3667, Option: "Yes"})
	if !h.tm.trusted(p) || !h.tm.married(p) || p81Has(p, 1635, 1) {
		t.Fatal("proposal did not trust/marry/consume ring")
	}
	if got := h.tm.quest.GetStage(p); got != tmTrust {
		t.Fatalf("stage after proposal = %d, want %d", got, tmTrust)
	}

	// Treaty chain lines: Brand anthem, Ghrim correction,
	// Sigrid treaty.
	h.tm.quest.SetStage(p, tmAnthemWant)
	h.tm.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 3666, Text: "Here's a copy, you can keep it.",
	})
	if !p81Has(p, tmAwfulAnthem, 1) {
		t.Fatal("awful anthem not given")
	}
	h.tm.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: tmGhrimNPC, Text: "There you go, much better.",
	})
	if !p81Has(p, tmGoodAnthemItem, 1) || h.tm.quest.GetStage(p) != tmGoodAnthem {
		t.Fatal("good anthem exchange failed")
	}
	h.tm.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: tmSigridNPC, Text: "Here is a treaty declaring peace.",
	})
	if !p81Has(p, tmTreatyItem, 1) || h.tm.quest.GetStage(p) != tmTreaty {
		t.Fatal("treaty exchange failed")
	}

	// Approval: pen signing seeds 32, skilling adds, legacy
	// percent migrates, threshold completes.
	h.tm.advanceStage(p, tmSupport)
	if got := h.tm.approval(p); got != tmApprovalStart {
		t.Fatalf("approval at support = %d, want %d", got, tmApprovalStart)
	}
	p.SetLocation(game.Location{X: 2550, Y: 3860, Z: 0})
	h.tm.skillingSuccess(p, 0)
	if got := h.tm.approval(p); got != tmApprovalStart+1 {
		t.Fatalf("approval after skilling = %d", got)
	}
	h.tm.setApproval(p, tmApprovalThreshold)
	h.tm.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tmVargasNPC, StepID: "7ukkOd",
	})
	if !h.tm.quest.IsComplete(p) {
		t.Fatal("quest not complete at threshold")
	}
	if lines := h.tm.buildJournal(p, h.tm.quest, tmComplete, nil); len(lines) == 0 {
		t.Fatal("empty complete journal")
	}

	// Legacy percent approval migrates to native.
	q, _ := newTestPlayer("tmlegacy")
	q.SetAttribute(tmApprovalAttr, 50)
	if got := h.tm.approval(q); got != 64 {
		t.Fatalf("legacy 50%% approval = %d, want 64", got)
	}
	if got := h.tm.approvalPercent(q); got != 50 {
		t.Fatalf("legacy percent = %d, want 50", got)
	}
}
