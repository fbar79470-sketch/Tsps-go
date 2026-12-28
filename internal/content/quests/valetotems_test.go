package quests

// Vale Totems tests (phase 133): intro gates, the
// worship/break/offering scenes, repair lessons,
// offerings claim and the silent completion.

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// vtDrive ticks the task manager and drains any
// dialogue until the scene ends and no dialogue is
// open.
func vtDrive(t *testing.T, env *p133qEnv, quest *valeTotems, p *game.Player) {
	t.Helper()
	for i := 0; i < 200; i++ {
		env.processTicks(5)
		if p.GetDialogueManager().IsActive() {
			p133qDrainDialogue(t, p, 1)
		}
		if quest.scenes.playing[p] == nil && !p.GetDialogueManager().IsActive() {
			return
		}
	}
	t.Fatal("scene/dialogue did not settle")
}

func TestValeTotemsFlow(t *testing.T) {
	env := newP133qEnv(t)
	quest := env.vale
	p, session := newTestPlayer("valeFlow")
	ranulph := game.NewNPC(14576, p.Location())
	ranulph.SetRegistered(true)
	talk := func() bool {
		return quest.talk(&plugins.NpcInteractionEvent{
			Player: p, NPC: ranulph, NpcID: 14576})
	}

	// Login writes the intact totem and chat flags.
	quest.onLogin(p)
	if got := quest.siteTotem(p); got.wood != 1 || !got.carved ||
		got.decorations != 0 || got.decay != 2 {
		t.Fatalf("intact totem = %+v", got)
	}
	if session.varbitStat[vtBrokenChatVarbit] != 0 {
		t.Fatal("broken-chat varbit set at stage 0")
	}
	// Intro refusals: Children of the Sun, then
	// Fletching.
	if !talk() {
		t.Fatal("intro not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if quest.quest.GetStage(p) != 0 {
		t.Fatal("stage advanced without Children of the Sun")
	}
	env.childrenComplete = true
	if !talk() {
		t.Fatal("intro not claimed (fletching gate)")
	}
	p133qDrainDialogue(t, p, 1)
	if quest.quest.GetStage(p) != 0 {
		t.Fatal("stage advanced below 20 Fletching")
	}
	p.Skills().SetLevel(game.SkillFletching, 20)
	// Declining the prompt leaves stage 0.
	if !talk() {
		t.Fatal("intro not claimed (decline)")
	}
	p133qDrainDialogue(t, p, 1)
	title, options, ok := env.prompts.GetPending(p)
	if !ok || title != "Start the Vale Totems miniquest?" || len(options) != 2 {
		t.Fatalf("prompt = %q %v %v", title, options, ok)
	}
	if !env.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 2, 219) {
		t.Fatal("decline click not consumed")
	}
	p133qDrainDialogue(t, p, 1)
	if quest.quest.GetStage(p) != 0 {
		t.Fatal("declining started the miniquest")
	}
	// Accepting starts and rolls into the worship
	// dialogue and scene.
	if !talk() {
		t.Fatal("intro not claimed (accept)")
	}
	p133qDrainDialogue(t, p, 1)
	if !env.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("accept click not consumed")
	}
	if quest.quest.GetStage(p) != vtStageStarted {
		t.Fatalf("stage = %d, want accepted", quest.quest.GetStage(p))
	}
	// The worship scene rolls into after-worship,
	// whose dialogue rolls into the break scene and
	// the after-break conversation.
	vtDrive(t, env, quest, p)
	if p.Location() != (game.Location{X: 1366, Y: 3368, Z: 0}) {
		t.Fatalf("exit location = %v, want 1366,3368,0", p.Location())
	}
	if len(env.spawned) == 0 || len(env.removed) == 0 {
		t.Fatal("scene actors not spawned/removed")
	}
	if quest.quest.GetStage(p) != vtStageRepair {
		t.Fatalf("stage after break = %d, want 30", quest.quest.GetStage(p))
	}
	if got := quest.siteTotem(p); got.wood != 0 || got.carved ||
		got.decorations != 0 || got.decay != 0 {
		t.Fatalf("broken totem = %+v", got)
	}
	if env.iconRefreshes == 0 {
		t.Fatal("icon refresh not requested")
	}
	if p81Attr(p, vtBrokenChatAttr) != 1 ||
		session.varbitStat[vtBrokenChatVarbit] != 1 {
		t.Fatal("broken-chat flag not set")
	}
	// Repair lessons: carve (knife given), decorate,
	// then the offering scene.
	quest.setSite(p, []vtField{
		{"base", 1}, {"base_carved", 0}, {"low", 0}, {"mid", 0},
		{"top", 0}, {"decorations", 0}, {"decay", 6}, {"points", 0}})
	if !talk() {
		t.Fatal("carve lesson not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if !p81Has(p, vtKnifeID, 1) || p81Attr(p, vtCarveChatAttr) != 1 {
		t.Fatal("carve lesson did not give the knife / set the flag")
	}
	quest.setSite(p, []vtField{
		{"base_carved", 1}, {"low", 12}, {"mid", 12}, {"top", 12}, {"decorations", 2}})
	if !talk() {
		t.Fatal("decorate lesson not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if p81Attr(p, vtDecorateChatAttr) != 1 {
		t.Fatal("decorate flag not set")
	}
	quest.setSite(p, []vtField{{"decorations", 4}})
	if !talk() {
		t.Fatal("offering talk not claimed")
	}
	vtDrive(t, env, quest, p)
	if quest.quest.GetStage(p) != vtStageOffering {
		t.Fatalf("stage after offering = %d, want 50", quest.quest.GetStage(p))
	}
	if got := quest.siteTotem(p); got.points != vtScriptedOfferings || got.decay != 5 {
		t.Fatalf("offerings totem = %+v, want 100 points, decay 5", got)
	}
	// Claim reminder while points remain, then the
	// minigame's claimed event.
	if !talk() {
		t.Fatal("claim reminder not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if quest.quest.GetStage(p) != vtStageOffering {
		t.Fatal("stage advanced before claiming")
	}
	env.hub.EmitCustomEvent("vale-totems:offerings-claimed", map[string]any{
		"player": p, "site": 1, "points": vtScriptedOfferings})
	if quest.quest.GetStage(p) != vtStageClaimed {
		t.Fatalf("stage after claim = %d, want 60", quest.quest.GetStage(p))
	}
	// Finish: notebook given, silent completion.
	if !talk() {
		t.Fatal("finish talk not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if !quest.quest.IsComplete(p) || !p81Has(p, vtSacramentsID, 1) {
		t.Fatal("finish did not complete with the notebook")
	}
	if session.varbitStat[vtStageVarbit] != vtCompleteVarbit {
		t.Fatalf("stage varbit = %d, want 100", session.varbitStat[vtStageVarbit])
	}
	if !p133qJournalHas(quest.journal(p, quest.quest, vtStageComplete, nil),
		"MINIQUEST COMPLETE!") {
		t.Fatal("complete journal lacks the banner")
	}
	// Post-quest talk falls through to the transcripts.
	if talk() {
		t.Fatal("post-quest talk claimed")
	}
	// Login replay: stage + chat flags, totem untouched.
	session.varbitStat[vtStageVarbit] = 0
	quest.onLogin(p)
	env.rt.sendQuestVarps(p)
	if session.varbitStat[vtStageVarbit] != vtCompleteVarbit {
		t.Fatal("login did not replay the complete stage")
	}
}

func TestValeTotemsGates(t *testing.T) {
	env := newP133qEnv(t)
	quest := env.vale
	p, session := newTestPlayer("valeGates")
	ranulph := game.NewNPC(14576, p.Location())
	ranulph.SetRegistered(true)
	isadora := game.NewNPC(14579, p.Location())
	isadora.SetRegistered(true)

	// Isadora at stage 0 falls through.
	if quest.talkToIsadora(&plugins.NpcInteractionEvent{
		Player: p, NPC: isadora, NpcID: 14579}) {
		t.Fatal("Isadora claimed at stage 0")
	}
	// Access gates by stage and site.
	access := func(site int) bool {
		payload := map[string]any{"player": p, "site": site, "allowed": true}
		env.hub.EmitCustomEvent("vale-totems:access", payload)
		return payload["allowed"].(bool)
	}
	if access(1) || access(2) {
		t.Fatal("access allowed before accepting")
	}
	quest.quest.SetStage(p, vtStageStarted)
	if !access(1) || access(2) {
		t.Fatal("site 1 only during the quest")
	}
	quest.quest.SetStage(p, vtStageComplete)
	if !access(1) || !access(5) {
		t.Fatal("all sites after completion")
	}
	// Wrong-carve warning only at the repair stage.
	quest.quest.SetStage(p, vtStageRepair)
	env.hub.EmitCustomEvent("vale-totems:wrong-carve", map[string]any{
		"player": p, "site": 1, "animal": 3})
	p133qDrainDialogue(t, p, 1)
	// Rebuild reminder when the base is gone.
	quest.setSite(p, []vtField{{"base", 0}, {"points", 0}})
	p.SetAttribute(vtBrokenChatAttr, 1)
	if !quest.talk(&plugins.NpcInteractionEvent{
		Player: p, NPC: ranulph, NpcID: 14576}) {
		t.Fatal("rebuild reminder not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if quest.quest.GetStage(p) != vtStageRepair {
		t.Fatal("rebuild reminder advanced the stage")
	}
	// Full inventory blocks the finish.
	quest.quest.SetStage(p, vtStageClaimed)
	for i := 0; i < 28; i++ {
		p81Give(p, 2000+i, 1)
	}
	if !quest.talk(&plugins.NpcInteractionEvent{
		Player: p, NPC: ranulph, NpcID: 14576}) {
		t.Fatal("finish talk not claimed")
	}
	if p.GetDialogueManager().IsActive() || quest.quest.IsComplete(p) {
		t.Fatal("full-inventory finish proceeded")
	}
	_ = session
}
