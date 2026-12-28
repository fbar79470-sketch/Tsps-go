package upstreamdelta

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (worker C names prefixed) ---

type cNamedNPCDef struct {
	game.NPCDefinition
	name string
}

func (d *cNamedNPCDef) Name() string { return d.name }

func cNPC(id int, name string) *game.NPC {
	npc := game.NewNPC(id, game.Location{X: 3200, Y: 3200})
	npc.SetDefinition(&cNamedNPCDef{name: name})
	npc.GetCombat() // bind combatant identity for AsNPC
	return npc
}

type cSession struct {
	game.SessionPort
	messages []string
	typed    []string
	varbits  map[int]int
	scripts  []int
	iface    int
	strings  map[int]string
	removed  int
}

func (f *cSession) IsOpen() bool             { return true }
func (f *cSession) SendPacket([]byte)        {}
func (f *cSession) SendDestination(int, int) {}
func (f *cSession) SendVarp(int, int)        {}
func (f *cSession) SendGameMessage(m string) { f.messages = append(f.messages, m) }
func (f *cSession) SendInterface(id int)     { f.iface = id }
func (f *cSession) SendInterfaceRemoval()    { f.removed++ }
func (f *cSession) SendChatboxInterface(int) {}
func (f *cSession) SendSubInterface(int, int, int) {
}
func (f *cSession) CloseSubInterface(int) {}
func (f *cSession) SendItemOnInterfaces(int, int, int) {
}
func (f *cSession) SendTypedGameMessage(_ int, m, _ string) {
	f.typed = append(f.typed, m)
}
func (f *cSession) SendVarbit(id, v int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = v
}
func (f *cSession) GetVarbit(id int) int { return f.varbits[id] }
func (f *cSession) SendClientScript(id int, _ ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *cSession) SendString(text string, uid int) {
	if f.strings == nil {
		f.strings = map[int]string{}
	}
	f.strings[uid] = text
}

func cPlayer() (*game.Player, *cSession) {
	p := game.NewPlayer("misc-c", game.Location{X: 3200, Y: 3200})
	p.SetRegistered(true)
	p.GetCombat() // bind combatant identity for AsPlayer
	sess := &cSession{}
	p.Session = sess
	return p, sess
}

type cObject struct {
	id  int
	loc game.Location
}

func (o cObject) ID() int                 { return o.id }
func (o cObject) Location() game.Location { return o.loc }
func (o cObject) Type() int               { return 10 }
func (o cObject) Face() int               { return 0 }

func TestCPluginMetadata(t *testing.T) {
	cases := []struct {
		plugin  plugins.Plugin
		name    string
		members bool
	}{
		{RecoilImmunityPlugin, "RecoilImmunity", true},
		{FlatArmourPlugin, "FlatArmour", false},
		{FarmingShedPlugin, "FarmingShed", false},
		{SpellbookSublistPlugin, "SpellbookSublist", false},
		{StreakInfoPlugin, "StreakInfo", false},
		{BeautifulSceneryPlugin, "BeautifulScenery", true},
		{KourendWoodlandPlugin, "KourendWoodland", true},
	}
	for _, c := range cases {
		if c.plugin.Name != c.name || c.plugin.Members != c.members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Errorf("%s: got name=%q members=%v register=%v",
				c.name, c.plugin.Name, c.plugin.Members, c.plugin.Register != nil)
		}
	}
	if len(recoilImmuneNames) != 25 || len(flatArmourRows) != 56 {
		t.Errorf("data rows: recoil names %d, flat rows %d",
			len(recoilImmuneNames), len(flatArmourRows))
	}
	total := 0
	for _, row := range flatArmourRows {
		total += len(row.gamevals)
		if row.armour == 0 {
			t.Errorf("flat row with zero armour: %v", row.gamevals)
		}
	}
	if total != 149 {
		t.Errorf("flat gamevals = %d, want 149", total)
	}
}

func TestCRecoilImmunity(t *testing.T) {
	vorkath := cNPC(8061, "Vorkath")
	judgeAKD := cNPC(10938, "Judge of Yama")
	judgeYama := cNPC(14180, "Judge of Yama")
	goblin := cNPC(100, "Goblin")

	for npc, want := range map[*game.NPC]bool{
		vorkath: true, judgeAKD: true, judgeYama: false, goblin: false,
	} {
		event := &RecoilTargetEvent{Target: &npc.Mobile, Allow: true}
		answerRecoilTarget(event)
		if event.Allow == want {
			t.Errorf("npc %d allow=%v, want immune=%v",
				npc.ContentID(), event.Allow, want)
		}
	}
	// Map payload form.
	payload := map[string]any{"target": &vorkath.Mobile, "allow": true}
	answerRecoilTarget(payload)
	if payload["allow"] != false {
		t.Errorf("map payload allow = %v, want false", payload["allow"])
	}
	// Live seam: stamping makes core CanReceiveRecoil deny.
	if !game.CanReceiveRecoil(&vorkath.Mobile) {
		t.Fatal("precondition: vorkath should receive recoil before stamp")
	}
	stampRecoilImmune(&vorkath.Mobile, &goblin.Mobile)
	if game.CanReceiveRecoil(&vorkath.Mobile) {
		t.Error("stamped vorkath still receives recoil")
	}
	if !game.CanReceiveRecoil(&goblin.Mobile) {
		t.Error("goblin wrongly stamped immune")
	}
	// Players are never immune by name.
	player, _ := cPlayer()
	event := &RecoilTargetEvent{Target: &player.Mobile, Allow: true}
	answerRecoilTarget(event)
	if !event.Allow {
		t.Error("player target denied recoil")
	}
}

func TestCFlatArmour(t *testing.T) {
	state := newMiscCState()
	state.flatByID = map[int]int{2001: 4, 2002: -2, 2003: 7}
	player, _ := cPlayer()
	attacker := &player.Mobile

	hit := func(targetID int, damage, maximum int,
		combatType plugins.CombatType) *game.HitDamage {
		d := game.NewHitDamage(damage, game.HitMaskRed)
		d.SetRolledMaximum(maximum)
		state.flatArmourHitDamage(&plugins.CombatHitDamageEvent{
			Attacker:   attacker,
			Target:     &cNPC(targetID, "Target").Mobile,
			CombatType: combatType,
			Damage:     d,
			Accurate:   damage > 0,
		})
		return d
	}

	if d := hit(2001, 10, 30, plugins.CombatTypeMelee); d.Damage() != 6 || d.RolledMaximum() != 26 {
		t.Errorf("positive armour: damage %d max %d, want 6/26", d.Damage(), d.RolledMaximum())
	}
	if d := hit(2003, 5, 5, plugins.CombatTypeRanged); d.Damage() != 0 || d.RolledMaximum() != 0 {
		t.Errorf("armour >= hit: damage %d max %d, want 0/0", d.Damage(), d.RolledMaximum())
	}
	if d := hit(2002, 10, 30, plugins.CombatTypeMelee); d.Damage() != 12 || d.RolledMaximum() != 32 {
		t.Errorf("negative armour: damage %d max %d, want 12/32", d.Damage(), d.RolledMaximum())
	}
	if d := hit(2001, 0, 30, plugins.CombatTypeMelee); d.Damage() != 0 || d.RolledMaximum() != 26 {
		t.Errorf("miss: damage %d max %d, want 0/26 (maximum still moves)",
			d.Damage(), d.RolledMaximum())
	}
	if d := hit(2001, 10, 30, plugins.CombatTypeMagic); d.Damage() != 10 {
		t.Errorf("magic: damage %d, want 10 unchanged", d.Damage())
	}
	if d := hit(9999, 10, 30, plugins.CombatTypeMelee); d.Damage() != 10 {
		t.Errorf("unlisted npc: damage %d, want 10", d.Damage())
	}

	// NPC attacker (thrall-like) is left alone.
	npcAttacker := cNPC(3000, "Thrall")
	d := game.NewHitDamage(10, game.HitMaskRed)
	state.flatArmourHitDamage(&plugins.CombatHitDamageEvent{
		Attacker: &npcAttacker.Mobile, Target: &cNPC(2001, "Target").Mobile,
		CombatType: plugins.CombatTypeMelee, Damage: d, Accurate: true,
	})
	if d.Damage() != 10 {
		t.Errorf("npc attacker: damage %d, want 10", d.Damage())
	}

	// Finalize answer applies once even if both seams fire.
	d2 := game.NewHitDamage(10, game.HitMaskRed)
	target := cNPC(2001, "Target")
	state.answerHitFinalize(&HitFinalizeEvent{
		Attacker: attacker, Target: &target.Mobile, Damage: d2,
	})
	state.answerHitFinalize(map[string]any{
		"attacker": attacker, "target": &target.Mobile, "damage": d2,
	})
	if d2.Damage() != 6 {
		t.Errorf("finalize dedupe: damage %d, want 6 (applied once)", d2.Damage())
	}
}

func TestCFarmingShed(t *testing.T) {
	state := newMiscCState()
	state.shedToolsID = 4242
	var promptTitle string
	var promptPairs []any
	state.prompt = func(_ *game.Player, title string, pairs ...any) bool {
		promptTitle, promptPairs = title, pairs
		return true
	}
	event := func(p *game.Player, id int) *plugins.ObjectInteractionEvent {
		return &plugins.ObjectInteractionEvent{
			Player: p, ObjectID: id, Option: "Take", HasOption: true,
		}
	}

	// Neither tool: prompt with Rake/Spade/Both; Both gives both.
	player, sess := cPlayer()
	if !state.takeShedTools(event(player, 4242)) {
		t.Fatal("shed take not claimed")
	}
	if promptTitle != "Which would you like to take?" || len(promptPairs) != 6 {
		t.Fatalf("prompt %q pairs %d", promptTitle, len(promptPairs))
	}
	both, ok := promptPairs[5].(plugins.PromptCallback)
	if !ok {
		t.Fatalf("both callback type %T", promptPairs[5])
	}
	both(player, 2, "Both")
	if !player.Inventory().Contains(rakeItemID) ||
		!player.Inventory().Contains(spadeItemID) {
		t.Fatal("both tools not given")
	}
	if len(sess.typed) != 2 {
		t.Errorf("borrow lines %v, want 2", sess.typed)
	}
	// Both held: already-got message, no prompt.
	promptPairs = nil
	state.takeShedTools(event(player, 4242))
	if promptPairs != nil || len(sess.messages) == 0 ||
		sess.messages[len(sess.messages)-1] != "You've already got a spade and a rake." {
		t.Errorf("already-got: prompt %v messages %v", promptPairs, sess.messages)
	}
	// One held: gives only the other, no prompt.
	one, _ := cPlayer()
	one.Inventory().Adds(rakeItemID, 1)
	state.takeShedTools(event(one, 4242))
	if !one.Inventory().Contains(spadeItemID) {
		t.Error("spade not given to rake holder")
	}
	// Wrong object id falls through.
	if state.takeShedTools(event(one, 9999)) {
		t.Error("wrong object claimed")
	}
	// Full bag: whole selection refused with the message.
	full, fullSess := cPlayer()
	for i := 0; i < game.InventoryCapacity; i++ {
		full.Inventory().SetItem(i, game.NewItem(1000+i, 1))
	}
	state.giveShedTools(full, []string{"rake", "spade"})
	if full.Inventory().Contains(rakeItemID) ||
		len(fullSess.messages) == 0 ||
		fullSess.messages[0] != "You don't have enough inventory space." {
		t.Errorf("full bag: messages %v", fullSess.messages)
	}
}

func TestCSpellbookSublist(t *testing.T) {
	player, sess := cPlayer()
	click := func(button int) bool {
		return showSpellbookSublist(&plugins.InterfaceActionClickEvent{
			Player: player, ButtonID: button,
		})
	}
	if !click(enchantJewelleryViewButton) ||
		sess.varbits[spellbookSublistVarbit] != 1 {
		t.Errorf("view: varbits %v", sess.varbits)
	}
	// Unchanged value is not resent: clear and click again.
	delete(sess.varbits, spellbookSublistVarbit)
	sess.varbits[spellbookSublistVarbit] = 1
	click(enchantJewelleryViewButton)
	// (still 1 either way; use back to prove change sends)
	if !click(spellbookBackButton) ||
		sess.varbits[spellbookSublistVarbit] != 0 {
		t.Errorf("back: varbits %v", sess.varbits)
	}
	if click(12345) {
		t.Error("unrelated button claimed")
	}
}

func TestCStreakInfo(t *testing.T) {
	state := newMiscCState()
	// Unresolved ids fail closed.
	player, sess := cPlayer()
	event := &plugins.ObjectInteractionEvent{Player: player, Option: "Read"}
	if state.readStreakInfo(event) {
		t.Fatal("unresolved streak board claimed")
	}
	state.streakIface, state.streakHunter, state.streakRogue = 648, 648<<16|10, 648<<16|11
	if !state.readStreakInfo(event) {
		t.Fatal("streak read not claimed")
	}
	if len(sess.scripts) != 1 || sess.scripts[0] != 2524 || sess.iface != 648 {
		t.Errorf("scripts %v iface %d", sess.scripts, sess.iface)
	}
	if sess.strings[state.streakHunter] != streakText ||
		sess.strings[state.streakRogue] != streakText {
		t.Errorf("streak strings %v", sess.strings)
	}
}

func TestCBeautifulScenery(t *testing.T) {
	state := newMiscCState()
	state.sitSeq = 7777
	var emitted []string
	var payload *SceneryAdmiredEvent
	state.emit = func(name string, p any) {
		emitted = append(emitted, name)
		payload, _ = p.(*SceneryAdmiredEvent)
	}
	var scheduled func()
	var delay int
	state.scheduleDelay = func(d int, fn func()) { delay, scheduled = d, fn }

	player, sess := cPlayer()
	object := cObject{id: 1, loc: game.Location{X: 3201, Y: 3200}}
	if !state.admireScenery(&plugins.ObjectInteractionEvent{
		Player: player, Object: object, Option: "Admire",
	}) {
		t.Fatal("admire not claimed")
	}
	if delay != 1 || scheduled == nil {
		t.Fatalf("scheduled delay %d fn %v", delay, scheduled != nil)
	}
	if len(sess.typed) != 0 {
		t.Errorf("message before tick: %v", sess.typed)
	}
	scheduled()
	if len(sess.typed) != 1 || sess.typed[0] != sceneryMessage {
		t.Errorf("admire message %v", sess.typed)
	}
	if id, _, ok := player.LastAnimation(); !ok || id != 7777 {
		t.Errorf("sit animation %d ok=%v", id, ok)
	}
	if len(emitted) != 1 || emitted[0] != "scenery:admired" ||
		payload == nil || payload.Player != player {
		t.Errorf("emit %v payload %+v", emitted, payload)
	}

	// Moving before the tick cancels message, sit and emit.
	moved, movedSess := cPlayer()
	state.admireScenery(&plugins.ObjectInteractionEvent{
		Player: moved, Object: object, Option: "Admire",
	})
	moved.Loc = game.Location{X: 3300, Y: 3300}
	scheduled()
	if len(movedSess.typed) != 0 || len(emitted) != 1 {
		t.Errorf("moved admire: typed %v emitted %v", movedSess.typed, emitted)
	}
}

func TestCKourendWoodland(t *testing.T) {
	state := newMiscCState()
	var payload *MemorialInspectedEvent
	state.emit = func(name string, p any) {
		if name == "kharedst:memorial-inspected" {
			payload, _ = p.(*MemorialInspectedEvent)
		}
	}
	player, sess := cPlayer()
	if !state.inspectMemorial(&plugins.ObjectInteractionEvent{
		Player: player, Object: cObject{id: 2}, Option: "Inspect",
	}) {
		t.Fatal("inspect not claimed")
	}
	if payload != nil {
		t.Fatal("emit before continue")
	}
	player.GetDialogueManager().Advance()
	if payload == nil || payload.Player != player {
		t.Errorf("memorial payload %+v", payload)
	}
	if sess.removed != 1 {
		t.Errorf("interface removals %d, want 1", sess.removed)
	}
}
