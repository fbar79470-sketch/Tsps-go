package upstreamdelta

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch8c-prefixed) ---

const batch8cTestVarbit = 91010

type batch8cHarness struct {
	state  *batch8cState
	online float64
	answer bool // answer account:play-time at all
	emits  []string
	starts []*game.StartNamedRequest
}

func batch8cNewHarness() *batch8cHarness {
	h := &batch8cHarness{answer: true}
	h.state = newBatch8cState()
	h.state.modeVarbit = batch8cTestVarbit
	h.state.emit = func(name string, payload any) {
		h.emits = append(h.emits, name)
		switch name {
		case "account:play-time":
			if h.answer {
				if request, ok := payload.(map[string]any); ok {
					request["milliseconds"] = h.online
				}
			}
		case "npc-dialogue:start":
			if request, ok := payload.(*game.StartNamedRequest); ok {
				h.starts = append(h.starts, request)
			}
		}
	}
	return h
}

func batch8cPlayer(profile string) (*game.Player, *batch4cSession) {
	p, sess := batch4cPlayer()
	p.Profile = profile
	return p, sess
}

type batch8cDefinition struct{ name string }

func (d batch8cDefinition) ID() int            { return 1 }
func (d batch8cDefinition) Name() string       { return d.name }
func (d batch8cDefinition) Actions() []string  { return nil }
func (d batch8cDefinition) Size() int          { return 1 }
func (d batch8cDefinition) IsAttackable() bool { return false }
func batch8cBool(t *testing.T, got *bool) bool {
	t.Helper()
	if got == nil {
		t.Fatal("answer is nil, want a boolean")
	}
	return *got
}

func batch8cPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("did not panic")
		}
	}()
	fn()
}

func TestBatch8CMetadata(t *testing.T) {
	p := DeadmanModePlugin
	if p.Name != "DeadmanMode" || !p.Members || p.Register == nil ||
		p.Description != "Unfinished permanent Deadman character entry and protection preparation. XP and PvP are disabled." {
		t.Fatalf("plugin = %+v", p)
	}
	decl, ok := p.Config[batch8cConfigKey]
	if !ok || decl.Type != "boolean" || decl.Label != "Deadman source preparation" ||
		!decl.HasDefault || decl.Default != false {
		t.Fatalf("config declaration = %+v", decl)
	}
	if problems := plugins.ValidateDeclaration(batch8cConfigKey, decl); len(problems) != 0 {
		t.Fatalf("declaration problems = %v", problems)
	}
}

func TestBatch8CWorldTypeCondition(t *testing.T) {
	h := batch8cNewHarness()
	ask := func(text string) *bool {
		return h.state.batch8cWorldTypeCondition(
			&plugins.NpcDialogueConditionEvent{Text: text})
	}
	// Disabled world: not-deadman answers true.
	h.state.deadmanWorld = false
	if batch8cBool(t, ask("If the player is on a Deadman Mode world:")) {
		t.Fatal("deadman condition true on a normal world")
	}
	if !batch8cBool(t, ask("  If the player is not on a Deadman Mode world  ")) {
		t.Fatal("not-deadman condition false on a normal world")
	}
	// Enabled world flips both.
	h.state.deadmanWorld = true
	if !batch8cBool(t, ask("if the player is on a deadman mode world")) {
		t.Fatal("deadman condition false on a deadman world")
	}
	if batch8cBool(t, ask("If the player is not on a Deadman Mode world:")) {
		t.Fatal("not-deadman condition true on a deadman world")
	}
	// Anything else falls through, including the
	// no-re-trim and one-colon edges.
	for _, text := range []string{
		"If the player is on a Deadman Mode world::",
		"If the player is on a Deadman Mode world :",
		"If the player is in the Wilderness:",
		"",
	} {
		if got := ask(text); got != nil {
			t.Fatalf("ask(%q) = %v, want nil", text, *got)
		}
	}
}

func TestBatch8CLocks(t *testing.T) {
	h := batch8cNewHarness()
	p, _ := batch8cPlayer("main")
	other, _ := batch8cPlayer("deadman")
	npc := game.NewNPC(1, game.Location{X: 3200, Y: 3200})

	xp := &plugins.CanGainExperienceEvent{Player: p}
	h.state.batch8cBlockExperience(xp)
	if xp.Allow == nil || *xp.Allow {
		t.Fatal("experience not blocked")
	}

	pvp := &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &other.Mobile}
	h.state.batch8cBlockPlayerCombat(pvp)
	if pvp.Allow == nil || *pvp.Allow {
		t.Fatal("player combat not blocked")
	}
	for _, event := range []*plugins.CanAttackEvent{
		{Attacker: &p.Mobile, Target: &npc.Mobile},
		{Attacker: &npc.Mobile, Target: &p.Mobile},
	} {
		h.state.batch8cBlockPlayerCombat(event)
		if event.Allow != nil {
			t.Fatal("NPC combat blocked")
		}
	}

	// Stat-setting and presets refuse every payload form.
	statMap := map[string]any{"player": p, "allow": true}
	h.state.batch8cBlockStatSetting(statMap)
	if statMap["allow"] != false || statMap["message"] != batch8cStatMessage {
		t.Fatalf("stat map = %v", statMap)
	}
	preset := &DeadmanLockRequest{Player: p, Allow: true}
	h.state.batch8cBlockPresets(preset)
	if preset.Allow || preset.Message != batch8cPresetMessage {
		t.Fatalf("preset request = %+v", preset)
	}
	type carrier struct {
		Allow   *bool
		Message *string
	}
	foreign := &carrier{}
	h.state.batch8cBlockStatSetting(foreign)
	if foreign.Allow == nil || *foreign.Allow ||
		foreign.Message == nil || *foreign.Message != batch8cStatMessage {
		t.Fatalf("foreign carrier = %+v", foreign)
	}
}

func TestBatch8CLogin(t *testing.T) {
	h := batch8cNewHarness()
	p, sess := batch8cPlayer("deadman")
	h.online = 1234
	h.state.batch8cLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if sess.varbits[batch8cTestVarbit] != 1 {
		t.Fatalf("varbits = %v, want deadman_mode 1", sess.varbits)
	}
	if !sess.has(batch8cLoginMessage) {
		t.Fatalf("messages = %v, want the preparation notice", sess.messages)
	}
	if len(h.emits) != 1 || h.emits[0] != "account:play-time" {
		t.Fatalf("emits = %v, want the clock query", h.emits)
	}

	// A main-profile login on an enabled world throws,
	// as upstream.
	main, _ := batch8cPlayer("main")
	batch8cPanics(t, func() {
		h.state.batch8cLogin(&plugins.PlayerLoginEvent{Player: main, Username: main.Username})
	})

	// An unanswered or invalid clock throws too.
	h.answer = false
	batch8cPanics(t, func() {
		h.state.batch8cLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	})
	h.answer = true
	h.online = -1
	batch8cPanics(t, func() { h.state.batch8cOnlineTime(p) })
}

func TestBatch8CProtectionQuery(t *testing.T) {
	h := batch8cNewHarness()
	p, _ := batch8cPlayer("deadman")
	h.online = 60 * 1000
	request := &DeadmanProtectionRequest{Player: p, RemainingMilliseconds: -1}
	h.state.batch8cQueryProtection(request)
	if want := float64(batch8cProtectionMS - 60*1000); request.RemainingMilliseconds != want {
		t.Fatalf("remaining = %v, want %v", request.RemainingMilliseconds, want)
	}

	// Past the end clamps to zero; an invalid saved end
	// reads as the full protection.
	h.online = batch8cProtectionMS + 1
	h.state.batch8cQueryProtection(request)
	if request.RemainingMilliseconds != 0 {
		t.Fatalf("remaining past end = %v, want 0", request.RemainingMilliseconds)
	}
	p.SetAttribute(batch8cProtectionEndAttr, "soon")
	h.online = 0
	h.state.batch8cQueryProtection(request)
	if request.RemainingMilliseconds != batch8cProtectionMS {
		t.Fatalf("remaining with invalid end = %v, want full", request.RemainingMilliseconds)
	}

	// A non-participant is left untouched, both forms.
	main, _ := batch8cPlayer("main")
	untouched := &DeadmanProtectionRequest{Player: main, RemainingMilliseconds: -1}
	h.state.batch8cQueryProtection(untouched)
	if untouched.RemainingMilliseconds != -1 {
		t.Fatal("non-participant query answered")
	}
	asMap := map[string]any{"player": p}
	h.online = 1000
	p.SetAttribute(batch8cProtectionEndAttr, float64(5000))
	h.state.batch8cQueryProtection(asMap)
	if asMap["remainingMilliseconds"] != float64(4000) {
		t.Fatalf("map query = %v, want 4000", asMap)
	}
}

func batch8cContext(p *game.Player, name string, pages ...string) *plugins.NpcDialogueContext {
	ctx := &plugins.NpcDialogueContext{Player: p}
	if name != "" {
		ctx.Definition = batch8cDefinition{name: name}
	}
	for _, page := range pages {
		ctx.Pages = append(ctx.Pages, plugins.NpcDialoguePage{Page: page})
	}
	return ctx
}

func TestBatch8CDoomsayerVariantAndCondition(t *testing.T) {
	h := batch8cNewHarness()
	p, _ := batch8cPlayer("deadman")
	main, _ := batch8cPlayer("main")

	choice := h.state.batch8cSelectVariant(batch8cContext(p, "Doomsayer"))
	if choice == nil || !choice.HasPage || choice.Page != batch8cPage ||
		choice.Variant != batch8cVariant {
		t.Fatalf("variant choice = %+v", choice)
	}
	if got := h.state.batch8cSelectVariant(batch8cContext(p, "", "Doomsayer")); got == nil {
		t.Fatal("page-only Doomsayer context not selected")
	}
	if got := h.state.batch8cSelectVariant(batch8cContext(main, "Doomsayer")); got != nil {
		t.Fatal("non-participant selected the variant")
	}
	if got := h.state.batch8cSelectVariant(batch8cContext(p, "Hans")); got != nil {
		t.Fatal("other NPC selected the variant")
	}

	ask := func(text string) *bool {
		event := &plugins.NpcDialogueConditionEvent{Text: text}
		event.NpcDialogueContext = *batch8cContext(p, "Doomsayer")
		return h.state.batch8cProtectionCondition(event)
	}
	p.SetAttribute(batch8cProtectionEndAttr, float64(batch8cProtectionMS))
	h.online = batch8cProtectionMS // nothing left
	if !batch8cBool(t, ask(batch8cNoProtectionText)) ||
		batch8cBool(t, ask(batch8cLessProtectionText)) ||
		batch8cBool(t, ask(batch8cMoreProtectionText)) {
		t.Fatal("expired protection answers wrong")
	}
	h.online = batch8cProtectionMS - 4*60*1000 // 4 minutes left
	if batch8cBool(t, ask(batch8cNoProtectionText)) ||
		!batch8cBool(t, ask(batch8cLessProtectionText)) ||
		batch8cBool(t, ask(batch8cMoreProtectionText)) {
		t.Fatal("under-5 protection answers wrong")
	}
	h.online = batch8cProtectionMS - batch8cFiveMinutesMS // exactly 5
	if batch8cBool(t, ask(batch8cLessProtectionText)) ||
		batch8cBool(t, ask(batch8cMoreProtectionText)) {
		t.Fatal("exactly-5 protection answers wrong")
	}
	h.online = 0 // the full 12 hours
	if !batch8cBool(t, ask(batch8cMoreProtectionText)) {
		t.Fatal("full protection not more-than-5")
	}
	if got := ask("Have some protection left:"); got != nil {
		t.Fatal("unknown condition text answered")
	}
	other := &plugins.NpcDialogueConditionEvent{Text: batch8cNoProtectionText}
	other.NpcDialogueContext = *batch8cContext(p, "Hans")
	if got := h.state.batch8cProtectionCondition(other); got != nil {
		t.Fatal("other NPC condition answered")
	}
}

func TestBatch8CChoice(t *testing.T) {
	h := batch8cNewHarness()
	p, sess := batch8cPlayer("deadman")
	choose := func(option string) *game.NpcDialogueChoiceEvent {
		event := &game.NpcDialogueChoiceEvent{
			Player: p, DefinitionName: batch8cPage, Option: option,
		}
		h.state.batch8cChoice(event)
		return event
	}

	// One minute from now, well inside the window.
	h.online = 1000
	p.SetAttribute(batch8cProtectionEndAttr, float64(batch8cProtectionMS))
	choose(batch8cMinuteOption)
	if got := p.GetAttribute(batch8cProtectionEndAttr); got != float64(1000+batch8cOneMinuteMS) {
		t.Fatalf("end after minute choice = %v", got)
	}
	// The old menu cannot renew it: inside 5 minutes
	// the choice ends the dialogue with the refusal.
	event := choose(batch8cMinuteOption)
	if !event.End || !sess.has(batch8cShortenMessage) {
		t.Fatalf("renewal not refused: end=%v messages=%v", event.End, sess.messages)
	}
	if got := p.GetAttribute(batch8cProtectionEndAttr); got != float64(1000+batch8cOneMinuteMS) {
		t.Fatalf("end moved on refused renewal: %v", got)
	}

	// Right now ends protection at the current clock.
	p.SetAttribute(batch8cProtectionEndAttr, float64(batch8cProtectionMS))
	choose(batch8cNowOption)
	if got := p.GetAttribute(batch8cProtectionEndAttr); got != float64(1000) {
		t.Fatalf("end after now choice = %v", got)
	}

	// Other options and non-participants are inert.
	p.SetAttribute(batch8cProtectionEndAttr, float64(batch8cProtectionMS))
	choose("No, keep my protection.")
	if got := p.GetAttribute(batch8cProtectionEndAttr); got != float64(batch8cProtectionMS) {
		t.Fatalf("other option moved the end: %v", got)
	}
	main, _ := batch8cPlayer("main")
	h.state.batch8cChoice(&game.NpcDialogueChoiceEvent{
		Player: main, DefinitionName: batch8cPage, Option: batch8cNowOption,
	})
	if main.GetAttribute(batch8cProtectionEndAttr) != nil {
		t.Fatal("non-participant choice set the attribute")
	}
}

func TestBatch8CRemoveProtection(t *testing.T) {
	h := batch8cNewHarness()
	p, _ := batch8cPlayer("deadman")
	npc := game.NewNPC(42, game.Location{X: 3200, Y: 3200})
	event := &plugins.NpcInteractionEvent{
		Player: p, NPC: npc, NpcID: 42, DefinitionName: batch8cPage,
		Action: "Remove-protection",
	}
	if !h.state.batch8cRemoveProtection(event) {
		t.Fatal("remove-protection not handled")
	}
	if len(h.starts) != 1 {
		t.Fatalf("starts = %d, want 1", len(h.starts))
	}
	start := h.starts[0]
	if start.Player != p || start.NPC != npc || start.NPCID != 42 ||
		!start.HasNPCID || start.Variant != batch8cVariant ||
		start.VariantPage != batch8cPage || !start.HasVariant ||
		!start.VariantIsObject || !start.Exact || start.Select == nil {
		t.Fatalf("start request = %+v", start)
	}
	steps := []definition.DialogueStep{
		{Options: []definition.DialogueOptionStep{
			{Text: "Talk about warnings.", Steps: []definition.DialogueStep{{Text: "a"}}},
		}},
		{Options: []definition.DialogueOptionStep{
			{Text: batch8cRemoveOption, Steps: []definition.DialogueStep{{Text: "b"}}},
		}},
	}
	if got := start.Select(steps); len(got) != 1 || got[0].Text != "b" {
		t.Fatalf("selected steps = %+v, want the removal branch", got)
	}
	if got := batch8cRemovalSteps(steps[:1]); got != nil {
		t.Fatalf("missing removal option selected %+v", got)
	}

	main, _ := batch8cPlayer("main")
	if h.state.batch8cRemoveProtection(&plugins.NpcInteractionEvent{
		Player: main, NPC: npc, NpcID: 42,
	}) {
		t.Fatal("non-participant remove-protection handled")
	}
	if len(h.starts) != 1 {
		t.Fatal("non-participant emitted a dialogue start")
	}
}

// batch8cHub loads DeadmanMode alone on a members
// world with the given config, answering the play-time
// clock at 0. The global state is reset first, with the
// varbit preset (or left unresolved when varbit < 0).
func batch8cHub(t *testing.T, enabled bool, varbit int) *plugins.Hub {
	t.Helper()
	previous := batch8c
	t.Cleanup(func() { batch8c = previous })
	batch8c = newBatch8cState()
	batch8c.modeVarbit = varbit
	clock := plugins.Plugin{
		Name: "Batch8cClock",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("account:play-time", func(payload any) {
				if request, ok := payload.(map[string]any); ok {
					request["milliseconds"] = int64(0)
				}
			})
		},
	}
	hub := plugins.NewHub([]plugins.Plugin{clock, DeadmanModePlugin},
		plugins.HubOptions{
			Logger:       log.New(io.Discard, "", 0),
			MembersWorld: true,
			PluginConfig: map[string]any{batch8cConfigKey: enabled},
		})
	hub.Load()
	return hub
}

func TestBatch8CHubDisabled(t *testing.T) {
	hub := batch8cHub(t, false, batch8cTestVarbit)
	loaded := false
	for _, name := range hub.Loaded() {
		loaded = loaded || name == "DeadmanMode"
	}
	if !loaded {
		t.Fatalf("loaded = %v, want DeadmanMode", hub.Loaded())
	}
	p, sess := batch8cPlayer("main")
	answer := hub.EmitNpcDialogueCondition(&plugins.NpcDialogueConditionEvent{
		Text: "If the player is not on a Deadman Mode world:",
	})
	if !batch8cBool(t, answer) {
		t.Fatal("disabled world does not answer not-deadman")
	}
	if allow, _ := hub.EmitCanGainExperience(p, game.SkillAttack, 100); allow != nil {
		t.Fatal("experience locked on a disabled world")
	}
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if len(sess.messages) != 0 {
		t.Fatalf("disabled login messaged: %v", sess.messages)
	}
}

func TestBatch8CHubEnabled(t *testing.T) {
	hub := batch8cHub(t, true, batch8cTestVarbit)
	p, sess := batch8cPlayer("deadman")
	other, _ := batch8cPlayer("deadman")
	npc := game.NewNPC(1, game.Location{X: 3200, Y: 3200})

	answer := hub.EmitNpcDialogueCondition(&plugins.NpcDialogueConditionEvent{
		Text: "If the player is on a Deadman Mode world:",
	})
	if !batch8cBool(t, answer) {
		t.Fatal("enabled world does not answer deadman")
	}
	if allow, _ := hub.EmitCanGainExperience(p, game.SkillAttack, 100); allow == nil || *allow {
		t.Fatal("experience not locked on an enabled world")
	}
	if allow := hub.EmitCanAttack(&p.Mobile, &other.Mobile, nil); allow == nil || *allow {
		t.Fatal("PvP not locked on an enabled world")
	}
	if allow := hub.EmitCanAttack(&p.Mobile, &npc.Mobile, nil); allow != nil {
		t.Fatal("NPC combat locked on an enabled world")
	}
	stat := map[string]any{"player": p, "allow": true}
	hub.EmitCustomEvent("skills:can-set-level", stat)
	if stat["allow"] != false || stat["message"] != batch8cStatMessage {
		t.Fatalf("stat lock = %v", stat)
	}
	preset := map[string]any{"player": p, "allow": true}
	hub.EmitCustomEvent("presets:can-use", preset)
	if preset["allow"] != false || preset["message"] != batch8cPresetMessage {
		t.Fatalf("preset lock = %v", preset)
	}
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if sess.varbits[batch8cTestVarbit] != 1 || !sess.has(batch8cLoginMessage) {
		t.Fatalf("login varbits=%v messages=%v", sess.varbits, sess.messages)
	}
}

func TestBatch8CHubEnabledMissingVarbit(t *testing.T) {
	// Enabled with deadman_mode unresolved: Register
	// panics after the locks, so the plugin does not
	// load but XP stays locked (upstream's throw).
	hub := batch8cHub(t, true, -1)
	for _, name := range hub.Loaded() {
		if name == "DeadmanMode" {
			t.Fatalf("loaded = %v, want DeadmanMode failed", hub.Loaded())
		}
	}
	p, _ := batch8cPlayer("main")
	if allow, _ := hub.EmitCanGainExperience(p, game.SkillAttack, 100); allow == nil || *allow {
		t.Fatal("experience not locked after the varbit failure")
	}
}
