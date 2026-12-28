package upstreamdelta

import (
	"bytes"
	"strings"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch4c-prefixed) ---

type batch4cFlagEvent struct {
	uid, from, to, flags int
}

type batch4cSession struct {
	game.SessionPort
	messages  []string
	varbits   map[int]int
	varps     map[int]int
	scripts   []int
	scriptArg [][]game.ClientScriptArg
	packets   [][]byte
	ifaces    []int
	removals  int
	flags     []batch4cFlagEvent
	subOpen   map[int]bool
	menu      *game.CreationMenu
	strings   []string
	sounds    []int
}

func (f *batch4cSession) IsOpen() bool { return true }
func (f *batch4cSession) SendPacket(p []byte) {
	f.packets = append(f.packets, append([]byte(nil), p...))
}
func (f *batch4cSession) SendGameMessage(m string) { f.messages = append(f.messages, m) }
func (f *batch4cSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *batch4cSession) SendVarbit(id, v int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = v
}
func (f *batch4cSession) GetVarbit(id int) int { return f.varbits[id] }
func (f *batch4cSession) SendVarp(id, v int) {
	if f.varps == nil {
		f.varps = map[int]int{}
	}
	f.varps[id] = v
}
func (f *batch4cSession) GetVarp(id int) int { return f.varps[id] }
func (f *batch4cSession) SendInterface(id int) {
	f.ifaces = append(f.ifaces, id)
	if f.subOpen == nil {
		f.subOpen = map[int]bool{}
	}
	f.subOpen[id] = true
}
func (f *batch4cSession) SendInterfaceRemoval() { f.removals++ }
func (f *batch4cSession) CloseInterface(int)    {}
func (f *batch4cSession) CloseCreationMenu()    {}
func (f *batch4cSession) SendInterfaceFlagsRange(uid, from, to, flags int) {
	f.flags = append(f.flags, batch4cFlagEvent{uid, from, to, flags})
}
func (f *batch4cSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
	f.scriptArg = append(f.scriptArg, args)
}
func (f *batch4cSession) IsSubInterfaceOpen(group int) bool { return f.subOpen[group] }
func (f *batch4cSession) SendCreationMenu(menu *game.CreationMenu, _ func(int) string, _ int, _ bool) {
	f.menu = menu
}

// DialogueSender surface.
func (f *batch4cSession) SendChatboxInterface(int, bool)                       {}
func (f *batch4cSession) SendNpcHeadOnInterface(int, int)                      {}
func (f *batch4cSession) SendPlayerHeadOnInterface(int)                        {}
func (f *batch4cSession) SendInterfaceAnimation(int, int)                      {}
func (f *batch4cSession) SendString(text string, _ int)                        { f.strings = append(f.strings, text) }
func (f *batch4cSession) SendItemOnInterfaces(int, int, int)                   {}
func (f *batch4cSession) SendInterfaceScript(int)                              {}
func (f *batch4cSession) IsChatboxInterface(int) bool                          { return false }
func (f *batch4cSession) WithChatboxOwner(_ any, present func())               { present() }
func (f *batch4cSession) SendSoundEffect(id, _, _, _ int)                      { f.sounds = append(f.sounds, id) }
func (f *batch4cSession) SendAreaSound(int, int, int, int, int, int, int, int) {}
func (f *batch4cSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type batch4cFakeDefs struct{}

func (batch4cFakeDefs) IsStackable(id int) bool {
	return id == batch4cCoinsID || id == batch4cDeathRuneID
}
func (batch4cFakeDefs) IsNoted(int) bool          { return false }
func (batch4cFakeDefs) WeightGrams(int) int       { return 0 }
func (batch4cFakeDefs) EquipmentSlot(int) int     { return -1 }
func (batch4cFakeDefs) IsDoubleHanded(int) bool   { return false }
func (batch4cFakeDefs) Requirements(int) []int    { return nil }
func (batch4cFakeDefs) CombatRequirement(int) int { return 0 }
func (batch4cFakeDefs) IsTradeable(int) bool      { return true }
func (batch4cFakeDefs) IsSellable(int) bool       { return true }
func (batch4cFakeDefs) IsDropable(int) bool       { return true }
func (batch4cFakeDefs) UnNote(id int) int         { return id }
func (batch4cFakeDefs) PlaceholderID(int) int     { return -1 }
func (batch4cFakeDefs) ItemName(id int) string {
	if id == batch4cInoculationID {
		return "Inoculation bracelet"
	}
	return ""
}
func (batch4cFakeDefs) IsMembersItem(int) bool { return false }

func batch4cPlayer() (*game.Player, *batch4cSession) {
	p := game.NewPlayer("batch4c", game.Location{X: 3200, Y: 3200})
	p.SetRegistered(true)
	p.GetCombat()
	p.SetItemDefinitions(batch4cFakeDefs{})
	sess := &batch4cSession{}
	p.Session = sess
	return p, sess
}

func batch4cGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

// batch4cScheduler captures scheduled closures for manual
// ticking.
type batch4cScheduler struct {
	pending []batch4cScheduled
}

type batch4cScheduled struct {
	delay int
	fn    func()
}

func (s *batch4cScheduler) schedule(delay int, fn func()) {
	s.pending = append(s.pending, batch4cScheduled{delay, fn})
}

// runNext runs the oldest closure scheduled with delay.
func (s *batch4cScheduler) runNext(delay int) bool {
	for i, entry := range s.pending {
		if entry.delay == delay {
			s.pending = append(s.pending[:i], s.pending[i+1:]...)
			entry.fn()
			return true
		}
	}
	return false
}

func TestBatch4CMetadata(t *testing.T) {
	cases := []struct {
		plugin plugins.Plugin
		name   string
	}{
		{NpcContactPlugin, "NpcContact"},
		{KillLogPlugin, "KillLog"},
		{WizardJalarastPlugin, "WizardJalarast"},
		{DiseasePlugin, "Disease"},
		{ElunedEnchantPlugin, "ElunedEnchant"},
		{BasiliskKnightsPlugin, "BasiliskKnights"},
		{CivilianCatsPlugin, "CivilianCats"},
	}
	for _, c := range cases {
		if c.plugin.Name != c.name || !c.plugin.Members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Fatalf("plugin %+v, want members %s", c.plugin, c.name)
		}
	}
}

// --- NpcContact ---

func batch4cZigzag(values ...int) []byte {
	out := []byte{}
	for _, v := range values {
		u := uint32((v << 1) ^ (v >> 31))
		for {
			b := byte(u & 0x7f)
			u >>= 7
			if u == 0 {
				out = append(out, b)
				break
			}
			out = append(out, b|0x80)
		}
	}
	return out
}

func TestBatch4CNpcContact(t *testing.T) {
	state := newBatch4cState()
	state.contacts = map[int]batch4cContact{
		6:  {name: "Turael", npcID: 401},
		1:  {name: "Honest Jimmy"},
		20: {name: "Konar quo Maten", npcID: 402},
	}
	state.lockVarbits = map[string]int{"konar_spoken": 9001}
	player, sess := batch4cPlayer()
	// Open: main-modal script then interface 75.
	state.batch4cOpenNpcContact(map[string]any{"player": player})
	if len(sess.scripts) != 1 || sess.scripts[0] != batch4cMainModalScript ||
		len(sess.ifaces) != 1 || sess.ifaces[0] != 75 {
		t.Fatalf("open scripts=%v ifaces=%v", sess.scripts, sess.ifaces)
	}
	player.SetInterfaceId(75)
	choose := func(contactID int) *plugins.InterfaceActionClickEvent {
		event := &plugins.InterfaceActionClickEvent{
			Player: player, ButtonID: batch4cContactListUID,
			ScriptTrigger: true, ArgsData: batch4cZigzag(contactID, 0),
		}
		state.batch4cChooseContact(event)
		return event
	}
	// Locked (Cooking < 40): claimed, list stays, nothing sent.
	if event := choose(1); !event.Handled || sess.removals != 0 {
		t.Fatalf("locked pick handled=%v removals=%d", event.Handled, sess.removals)
	}
	// Konar locked until spoken to.
	if event := choose(20); !event.Handled || sess.removals != 0 {
		t.Fatal("konar pick not refused while locked")
	}
	sess.varbits = map[int]int{9001: 1}
	// Unlocked pick: last-contact varbit, removal, selected
	// event, then the conversation start.
	var selected *NpcContactSelectedEvent
	var start *game.StartNamedRequest
	state.emit = func(name string, payload any) {
		switch name {
		case "magic:npc-contact-selected":
			selected, _ = payload.(*NpcContactSelectedEvent)
		case "npc-dialogue:start":
			start, _ = payload.(*game.StartNamedRequest)
			start.Handled = true
		}
	}
	if event := choose(20); !event.Handled {
		t.Fatal("konar pick unhandled")
	}
	if sess.varbits[batch4cLastContactVarbit] != 20 || sess.removals != 1 {
		t.Fatalf("varbits=%v removals=%d", sess.varbits, sess.removals)
	}
	if selected == nil || selected.ContactID != 20 || selected.Name != "Konar quo Maten" {
		t.Fatalf("selected %+v", selected)
	}
	if start == nil || start.NPCID != 402 || start.HasVariant {
		t.Fatalf("start %+v", start)
	}
	// A selected handler claiming the contact skips the talk.
	start = nil
	state.emit = func(name string, payload any) {
		if name == "magic:npc-contact-selected" {
			payload.(*NpcContactSelectedEvent).Handled = true
		}
		if name == "npc-dialogue:start" {
			start, _ = payload.(*game.StartNamedRequest)
		}
	}
	choose(6)
	if start != nil {
		t.Fatal("claimed contact still talked")
	}
	// Unmapped conversation: the fallback line.
	state.contacts[6] = batch4cContact{name: "Turael"}
	state.emit = func(string, any) {}
	choose(6)
	if !sess.has("You contact Turael.") {
		t.Fatalf("messages %v", sess.messages)
	}
	// Unknown contact and wrong interface fall through.
	if event := choose(99); event.Handled {
		t.Fatal("unknown contact claimed")
	}
	player.SetInterfaceId(-1)
	if event := choose(6); event.Handled {
		t.Fatal("pick claimed with list closed")
	}
}

// --- KillLog ---

func TestBatch4CKillLog(t *testing.T) {
	state := newBatch4cState()
	state.killLogGroup = 549
	state.killLogReset, state.killLogConfirm, state.killLogCancel = 1001, 1002, 1003
	state.killLogVarps = make([]int, len(batch4cKillLogRows))
	for i := range state.killLogVarps {
		state.killLogVarps[i] = 5000 + i
	}
	player, sess := batch4cPlayer()
	// Duke Sucellus row 21, Awakened row 22.
	sess.varps = map[int]int{5000 + 21: 10, 5000 + 22: 3, 5000: 7}
	if got := state.batch4cStreak(player, 21); got != 13 {
		t.Fatalf("streak = %d, want 13 (standard + awakened)", got)
	}
	if got := state.batch4cStreak(player, 22); got != -1 {
		t.Fatalf("awakened streak = %d, want -1", got)
	}
	open := &KillLogOpenEvent{Player: player, Log: "boss"}
	state.batch4cOpenKillLog(open)
	if !open.Handled || len(sess.ifaces) != 1 || sess.ifaces[0] != 549 {
		t.Fatalf("open handled=%v ifaces=%v", open.Handled, sess.ifaces)
	}
	if len(sess.flags) != 1 || sess.flags[0].uid != 1001 ||
		sess.flags[0].to != len(batch4cKillLogRows)-1 || sess.flags[0].flags != 2 {
		t.Fatalf("flags %+v", sess.flags)
	}
	if len(sess.packets) != 1 || !bytes.Contains(sess.packets[0], []byte("Boss Kill Log")) ||
		!bytes.Contains(sess.packets[0], []byte("Abyssal Sire")) {
		t.Fatalf("draw packet %q", sess.packets)
	}
	click := func(button, slot int) *plugins.InterfaceActionClickEvent {
		event := &plugins.InterfaceActionClickEvent{
			Player: player, ButtonID: button, Slot: slot, HasSlot: true,
		}
		state.batch4cKillLogClick(event)
		return event
	}
	// Awakened reset never pends; standard reset + confirm
	// zeroes the streak and redraws.
	click(1001, 22)
	click(1002, 0)
	if got := state.batch4cStreak(player, 21); got != 13 {
		t.Fatalf("awakened reset changed streak to %d", got)
	}
	click(1001, 21)
	click(1002, 0)
	if got := state.batch4cStreak(player, 21); got != 0 {
		t.Fatalf("streak after reset = %d", got)
	}
	if len(sess.packets) != 2 {
		t.Fatalf("packets = %d, want redraw", len(sess.packets))
	}
	// More kills count from the base; cancel keeps it.
	sess.varps[5000+21] = 12
	if got := state.batch4cStreak(player, 21); got != 2 {
		t.Fatalf("streak after kills = %d, want 2", got)
	}
	click(1001, 21)
	click(1003, 0)
	click(1002, 0)
	if got := state.batch4cStreak(player, 21); got != 2 {
		t.Fatalf("cancelled reset changed streak to %d", got)
	}
	// A visitor reading the owner's log: no flags, no reset.
	visitor, vsess := batch4cPlayer()
	state.batch4cOpenKillLog(&KillLogOpenEvent{Player: visitor, Owner: player, Log: "boss"})
	if len(vsess.flags) != 0 {
		t.Fatalf("visitor flags %+v", vsess.flags)
	}
	event := &plugins.InterfaceActionClickEvent{
		Player: visitor, ButtonID: 1001, Slot: 0, HasSlot: true,
	}
	state.batch4cKillLogClick(event)
	if !event.Handled || state.openLogs[visitor].pending != -1 {
		t.Fatal("visitor reset not refused")
	}
	// Closing the modal drops the open state.
	sess.subOpen[549] = false
	click(1001, 0)
	if state.openLogs[player] != nil {
		t.Fatal("open log kept after modal closed")
	}
	// Unknown log does not open.
	bad := &KillLogOpenEvent{Player: player, Log: "clue"}
	state.batch4cOpenKillLog(bad)
	if bad.Handled {
		t.Fatal("unknown log opened")
	}
}

// --- WizardJalarast ---

func TestBatch4CWizardJalarast(t *testing.T) {
	state := newBatch4cState()
	scheduler := &batch4cScheduler{}
	state.scheduleDelay = scheduler.schedule
	player, sess := batch4cPlayer()
	npc := game.NewNPC(batch4cJalarastID, game.Location{X: 3201, Y: 3200})
	if !state.batch4cJalarastTrade(&plugins.NpcInteractionEvent{
		Player: player, NPC: npc, NpcID: batch4cJalarastID,
	}) {
		t.Fatal("trade unhandled")
	}
	if sess.menu == nil || sess.menu.Title() != batch4cMenuTitle ||
		len(sess.menu.Items()) != 5 || sess.menu.Options().Mode != 20 ||
		sess.menu.EffectiveMaxAmount() != 1 {
		t.Fatalf("menu %+v", sess.menu)
	}
	if labels := sess.menu.Options().Labels; labels[0] != "Helm" || labels[4] != "Boots" {
		t.Fatalf("labels %v", labels)
	}
	// Buying the helm with supplies: materials go, piece
	// comes, shop-dialogue narrows to the made line.
	batch4cGive(player, 0, batch4cBarkID, 2)
	batch4cGive(player, 1, batch4cFineClothID, 2)
	batch4cGive(player, 2, batch4cCoinsID, 6000)
	var start *game.StartNamedRequest
	state.emit = func(name string, payload any) {
		if name == "npc-dialogue:start" {
			start, _ = payload.(*game.StartNamedRequest)
		}
	}
	sess.menu.Execute(3385, 1)
	if player.Inventory().GetAmount(3385) != 1 ||
		player.Inventory().GetAmount(batch4cBarkID) != 0 ||
		player.Inventory().GetAmount(batch4cCoinsID) != 0 {
		t.Fatal("helm purchase did not exchange materials")
	}
	if start == nil || start.Variant != batch4cShopVariant || start.Select == nil {
		t.Fatalf("start %+v", start)
	}
	steps := []definition.DialogueStep{{Type: "choice", Options: []definition.DialogueOptionStep{
		{Text: "Buy Helm", Steps: []definition.DialogueStep{
			{Type: "condition", Text: batch4cHasSuppliesCond, Steps: []definition.DialogueStep{
				{HasNPC: true, NPCText: "There you go, enjoy your new armour!"},
			}},
			{Type: "condition", Text: batch4cLacksSuppliesCond, Steps: []definition.DialogueStep{
				{HasNPC: true, NPCText: "You need 2 bark..."},
			}},
		}},
	}}}
	lines := start.Select(steps)
	if len(lines) != 1 || !strings.Contains(lines[0].NPCText, "enjoy") || lines[0].HasExpression {
		t.Fatalf("made lines %+v", lines)
	}
	// Without supplies nothing is made and the refusal
	// carries chatsad2.
	sess.menu.Execute(3387, 1)
	if player.Inventory().GetAmount(3387) != 0 {
		t.Fatal("body made without supplies")
	}
	steps[0].Options[0].Text = "Buy Body"
	lines = start.Select(steps)
	if len(lines) != 1 || !lines[0].HasExpression || lines[0].Expression != batch4cRefusalSeq {
		t.Fatalf("refusal lines %+v", lines)
	}
	// Non-members condition answered false for Jalarast only.
	cond := batch4cJalarastCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: player, NpcID: batch4cJalarastID},
		Text:               batch4cNonMembersCond,
	})
	if cond == nil || *cond {
		t.Fatalf("non-members cond %v", cond)
	}
	cond = batch4cJalarastCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: player, NpcID: 9999},
		Text:               batch4cNonMembersCond,
	})
	if cond != nil {
		t.Fatal("other NPC answered")
	}
	// The shop-dialogue action ends the chat and opens the
	// menu a tick later.
	sess.menu = nil
	action := &game.NpcDialogueActionEvent{
		Player: player, NPC: npc, NPCID: batch4cJalarastID, Text: batch4cShopAction,
	}
	state.batch4cJalarastAction(action)
	if !action.Handled || !action.End || sess.menu != nil {
		t.Fatalf("action handled=%v end=%v menu=%v", action.Handled, action.End, sess.menu)
	}
	if !scheduler.runNext(1) || sess.menu == nil {
		t.Fatal("menu did not open after the action tick")
	}
}

// --- Disease ---

func TestBatch4CDisease(t *testing.T) {
	state := newBatch4cState()
	state.diseaseVarp = 777
	scheduler := &batch4cScheduler{}
	state.scheduleDelay = scheduler.schedule
	player, sess := batch4cPlayer()
	for skill := 0; skill < game.SkillCount; skill++ {
		player.Skills().SetCurrentLevel(skill, 50, false)
	}
	// Inflict: message, varp, 30-tick clock.
	state.batch4cDiseaseInflict(&DiseaseInflictEvent{Player: player, Value: 20})
	if batch4cDiseaseValue(player) != 20 || sess.varps[777] != 20 ||
		!sess.has(batch4cDiseasedLine) {
		t.Fatalf("value=%d varps=%v messages=%v",
			batch4cDiseaseValue(player), sess.varps, sess.messages)
	}
	// Reapplying resets without a second line.
	state.batch4cDiseaseInflict(map[string]any{"player": player, "value": 40})
	if batch4cDiseaseValue(player) != 40 || len(sess.messages) != 1 {
		t.Fatal("reapply did not reset quietly")
	}
	// One step: 40 -> 39, drain of ceil(40/5)=8 a tick later.
	state.randInt = func(int) int { return 0 } // Attack
	// The first 30 is the superseded inflict's stale clock.
	scheduler.runNext(30)
	if !scheduler.runNext(30) {
		t.Fatal("no disease step scheduled")
	}
	if batch4cDiseaseValue(player) != 39 || sess.varps[777] != 39 {
		t.Fatalf("after step value=%d", batch4cDiseaseValue(player))
	}
	if !scheduler.runNext(1) {
		t.Fatal("no drain scheduled")
	}
	if got := player.Skills().CurrentLevel(game.SkillAttack); got != 42 {
		t.Fatalf("attack = %d, want 42", got)
	}
	// Bracelet stops the drain.
	player.Equipment().Set(9, game.NewItem(batch4cInoculationID, 1))
	state.batch4cDiseaseDrain(player, 8)
	if got := player.Skills().CurrentLevel(game.SkillAttack); got != 42 {
		t.Fatalf("bracelet drain landed: attack %d", got)
	}
	player.Equipment().Set(9, game.NewItem(-1, 0))
	// A skill at 1 passes the drain to Hitpoints.
	player.Skills().SetCurrentLevel(game.SkillAttack, 1, false)
	state.batch4cDiseaseDrain(player, 3)
	if got := player.Skills().CurrentLevel(game.SkillAttack); got != 1 {
		t.Fatalf("attack = %d, want 1", got)
	}
	// Cure with amount + immunity (Sanfew shape): 39-50
	// cures and leaves -50; inflict is refused while immune.
	amount := 50
	cure := &DiseaseCureEvent{Player: player, Amount: &amount, Immunity: 50}
	state.batch4cDiseaseCure(cure)
	if !cure.Cured || batch4cDiseaseValue(player) != -50 {
		t.Fatalf("cure cured=%v value=%d", cure.Cured, batch4cDiseaseValue(player))
	}
	state.batch4cDiseaseInflict(&DiseaseInflictEvent{Player: player, Value: 20})
	if batch4cDiseaseValue(player) != -50 {
		t.Fatal("inflict landed through immunity")
	}
	// Immunity counts back up; a shorter cure never shortens it.
	scheduler.runNext(30) // stale pre-cure clock
	if !scheduler.runNext(30) || batch4cDiseaseValue(player) != -49 {
		t.Fatalf("immunity step value=%d", batch4cDiseaseValue(player))
	}
	state.batch4cDiseaseCure(&DiseaseCureEvent{Player: player, Immunity: 1})
	if batch4cDiseaseValue(player) != -49 {
		t.Fatal("immunity shortened")
	}
	// State query, map form.
	m := map[string]any{"player": player}
	state.batch4cDiseaseState(m)
	if m["value"] != -49 {
		t.Fatalf("state %v", m)
	}
	// Pool tier 4 cures with 1 immunity; tier 3 does not.
	player.SetAttribute(batch4cDiseaseAttr, 10)
	state.batch4cPoolRestored(map[string]any{"player": player, "tier": 3})
	if batch4cDiseaseValue(player) != 10 {
		t.Fatal("tier 3 pool cured")
	}
	state.batch4cPoolRestored(map[string]any{"player": player, "tier": 4})
	if batch4cDiseaseValue(player) != -1 {
		t.Fatalf("pool value=%d, want -1", batch4cDiseaseValue(player))
	}
}

// --- ElunedEnchant ---

func TestBatch4CElunedEnchant(t *testing.T) {
	if batch4cFeeFor(0) != 750 || batch4cFeeFor(1) != 600 ||
		batch4cFeeFor(4) != 150 || batch4cFeeFor(99) != 150 {
		t.Fatal("fee curve wrong")
	}
	state := newBatch4cState()
	scheduler := &batch4cScheduler{}
	state.scheduleDelay = scheduler.schedule
	diaryDone := false
	state.emit = func(name string, payload any) {
		if name == "diary:is-complete" {
			req := payload.(*batch4cDiaryCompleteRequest)
			if req.Diary != "western" || req.Tier != "hard" {
				t.Errorf("diary query %+v", req)
			}
			req.Complete = diaryDone
		}
	}
	player, _ := batch4cPlayer()
	cond := func(text string) *bool {
		return batch4cElunedCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: player, NpcID: 8766},
			Text:               text,
		})
	}
	if got := cond(batch4cNoSeedCond); got == nil || !*got {
		t.Fatal("no-seed condition wrong")
	}
	// Two seeds, coins for only one fee: no-money line,
	// nothing enchanted, transcript does not start.
	batch4cGive(player, 0, batch4cSeedID, 1)
	batch4cGive(player, 1, batch4cSeedID, 1)
	batch4cGive(player, 2, batch4cCoinsID, 750)
	if got := cond(batch4cHasSeedCond); got == nil || !*got {
		t.Fatal("has-seed condition wrong")
	}
	started := false
	emit := state.emit
	state.emit = func(name string, payload any) {
		if name == "npc-dialogue:start" {
			started = true
		}
		emit(name, payload)
	}
	if !state.batch4cElunedEnchant(&plugins.NpcInteractionEvent{
		Player: player, NpcID: 8766,
	}) || started {
		t.Fatal("too-few-coins enchant started the transcript")
	}
	if batch4cSeedCount(player) != 2 {
		t.Fatal("seed enchanted on partial payment")
	}
	// Full payment (750 + 600): the variant starts, then
	// the chanted box enchants one seed a tick.
	batch4cGive(player, 2, batch4cCoinsID, 1350)
	var start *game.StartNamedRequest
	state.emit = func(name string, payload any) {
		if name == "npc-dialogue:start" {
			start, _ = payload.(*game.StartNamedRequest)
			start.Handled = true
		}
		emit(name, payload)
	}
	if !state.batch4cElunedEnchant(&plugins.NpcInteractionEvent{
		Player: player, NpcID: 8766,
	}) || start == nil || start.Variant != batch4cElunedVariant || !start.Exact {
		t.Fatalf("enchant start %+v", start)
	}
	action := &game.NpcDialogueActionEvent{
		Player: player, NPCID: 8766, Kind: "message", Text: batch4cChantedLine,
	}
	state.batch4cElunedAction(action)
	if !action.Handled || action.End {
		t.Fatalf("chant action handled=%v end=%v", action.Handled, action.End)
	}
	// Chant line held for 4 ticks, then one seed a tick.
	if !scheduler.runNext(4) {
		t.Fatal("chant step not scheduled")
	}
	if player.Inventory().GetAmount(batch4cCrystal3ID) != 1 ||
		player.Inventory().GetAmount(batch4cCoinsID) != 600 {
		t.Fatalf("after first seed crystals=%d coins=%d",
			player.Inventory().GetAmount(batch4cCrystal3ID),
			player.Inventory().GetAmount(batch4cCoinsID))
	}
	if !scheduler.runNext(1) {
		t.Fatal("second seed not scheduled")
	}
	if player.Inventory().GetAmount(batch4cCrystal3ID) != 2 ||
		player.Inventory().GetAmount(batch4cCoinsID) != 0 ||
		batch4cCharged(player) != 2 {
		t.Fatal("second seed not enchanted at its fee")
	}
	// Hard Western diary: 5-charge crystals.
	diaryDone = true
	if got := state.batch4cCrystalFor(player); got != batch4cCrystal5ID {
		t.Fatalf("crystal = %d, want (5)", got)
	}
}

// --- BasiliskKnights ---

func TestBatch4CBasiliskKnights(t *testing.T) {
	state := newBatch4cState()
	knight := game.NewNPC(batch4cBasiliskKnightID, game.Location{X: 3200, Y: 3200})
	player, _ := batch4cPlayer()
	player.SetLocation(game.Location{X: 3201, Y: 3200})
	if !batch4cBesideEdge(&knight.Mobile, &player.Mobile) {
		t.Fatal("edge-adjacent player not beside")
	}
	player.SetLocation(game.Location{X: 3201, Y: 3201})
	if batch4cBesideEdge(&knight.Mobile, &player.Mobile) {
		t.Fatal("diagonal player counted beside")
	}
	player.SetLocation(game.Location{X: 3201, Y: 3200, Z: 1})
	if batch4cBesideEdge(&knight.Mobile, &player.Mobile) {
		t.Fatal("other-floor player counted beside")
	}
	// Landing cycles: 60 close, 63 at 4, 75 at 6.
	for tiles, want := range map[int]int{0: 60, 3: 60, 4: 63, 6: 75} {
		player.SetLocation(game.Location{X: 3200 + tiles, Y: 3200})
		if got := batch4cLandingCycle(&knight.Mobile, &player.Mobile); got != want {
			t.Fatalf("landing at %d tiles = %d, want %d", tiles, got, want)
		}
	}
	// Beside the player the coin picks melee or magic, both
	// at speed 4; melee hit delay 1.
	player.SetLocation(game.Location{X: 3201, Y: 3200})
	knight.GetCombat().SetTarget(&player.Mobile)
	state.randFloat = func() float64 { return 0.25 }
	method := &batch4cBasiliskMethod{state: state, npc: knight}
	if method.Type() != game.CombatTypeMelee || method.AttackDistance(&knight.Mobile) != 1 {
		t.Fatal("pre-attack type not melee")
	}
	method.Start(&knight.Mobile, &player.Mobile)
	if method.Type() != game.CombatTypeMelee {
		t.Fatal("low roll beside player did not melee")
	}
	if hits := method.Hits(&knight.Mobile, &player.Mobile); len(hits) != 1 || hits[0].Delay() != 1 {
		t.Fatalf("melee hits %+v", hits)
	}
	if got := method.AttackSpeed(&knight.Mobile); got != 4 {
		t.Fatalf("melee speed = %d", got)
	}
	state.randFloat = func() float64 { return 0.75 }
	method2 := &batch4cBasiliskMethod{state: state, npc: knight}
	method2.Start(&knight.Mobile, &player.Mobile)
	if method2.Type() != game.CombatTypeMagic || method2.AttackDistance(&knight.Mobile) != 10 {
		t.Fatal("high roll beside player did not cast")
	}
	// From range: magic only, speed follows the player
	// (unarmed 4) floored at 4, hit delay from landing.
	player.SetLocation(game.Location{X: 3206, Y: 3200})
	method3 := &batch4cBasiliskMethod{state: state, npc: knight}
	method3.Start(&knight.Mobile, &player.Mobile)
	if method3.Type() != game.CombatTypeMagic {
		t.Fatal("distant knight did not cast")
	}
	if hits := method3.Hits(&knight.Mobile, &player.Mobile); len(hits) != 1 ||
		hits[0].Delay() != game.TicksToLand(75) {
		t.Fatalf("magic hits %+v", hits)
	}
	if got := state.batch4cBasiliskSpeedAgainst(&knight.Mobile, &player.Mobile); got != 4 {
		t.Fatalf("ranged speed = %d, want 4", got)
	}
	// Frozen knight can't close in: type reads magic.
	if queue := knight.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
		if !state.batch4cCannotCloseIn(knight, &player.Mobile) {
			t.Fatal("frozen knight can close in")
		}
		method4 := &batch4cBasiliskMethod{state: state, npc: knight}
		if method4.Type() != game.CombatTypeMagic {
			t.Fatal("frozen knight type not magic")
		}
		queue.SetBlockMovement(false)
	}
}

// --- CivilianCats ---

func TestBatch4CCivilianCats(t *testing.T) {
	state := newBatch4cState()
	diaryDone := false
	state.emit = func(name string, payload any) {
		if name == "diary:is-complete" {
			req := payload.(*batch4cDiaryCompleteRequest)
			if req.Diary != "ardougne" || req.Tier != "easy" {
				t.Errorf("diary query %+v", req)
			}
			req.Complete = diaryDone
		}
	}
	player, sess := batch4cPlayer()
	if got := state.batch4cCatPrice(player); got != 100 {
		t.Fatalf("price = %d, want 100", got)
	}
	diaryDone = true
	if got := state.batch4cCatPrice(player); got != 200 {
		t.Fatalf("diary price = %d, want 200", got)
	}
	diaryDone = false
	// Conditions by step id.
	cond := func(step string) *bool {
		return state.batch4cCivilianCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: player, NpcID: 3505},
			StepID:             step, HasStepID: true,
		})
	}
	if got := cond("ADBD2l"); got == nil || !*got {
		t.Fatal("no-cat condition wrong")
	}
	batch4cGive(player, 0, 1561, 1) // adult cat
	if got := cond("D84Vce"); got == nil || !*got {
		t.Fatal("has-cat condition wrong")
	}
	if got := cond("ADBD2l"); got == nil || *got {
		t.Fatal("no-cat condition still true with a cat")
	}
	// Offer line fills the price.
	line := &game.NpcDialogueLineEvent{
		Player: player, NPCID: 3505,
		Text:  "I'll give you [100/200] Death Runes for the cat.",
		Pages: []game.TranscriptPageRef{{Page: "Civilian"}},
	}
	state.batch4cCivilianOfferLine(line)
	if !strings.Contains(line.Text, "100 Death Runes") {
		t.Fatalf("offer line %q", line.Text)
	}
	// Item route starts the variant; receipt held, receive
	// sells at 100 and sends the receipt.
	civilian := game.NewNPC(3505, game.Location{X: 3201, Y: 3200})
	var start *game.StartNamedRequest
	emit := state.emit
	state.emit = func(name string, payload any) {
		if name == "npc-dialogue:start" {
			start, _ = payload.(*game.StartNamedRequest)
			start.Handled = true
		}
		emit(name, payload)
	}
	event := &plugins.PluginItemOnNpcEvent{
		Player: player, Target: civilian, NpcID: 3505, ItemID: 1561,
	}
	state.batch4cItemOnCivilian(event)
	if !event.Handled || start == nil || start.Variant != batch4cCivilianVariant || !start.Exact {
		t.Fatalf("item route handled=%v start=%+v", event.Handled, start)
	}
	receipt := &game.NpcDialogueActionEvent{
		Player: player, NPCID: 3505, Kind: "message", StepID: batch4cReceiptStep,
		Text: "You hand over the cat and receive [100/200] Death runes.",
	}
	state.batch4cCivilianAction(receipt)
	if !receipt.Handled || sess.has("hand over") {
		t.Fatal("receipt sent before the sale")
	}
	receive := &game.NpcDialogueActionEvent{
		Player: player, NPCID: 3505, StepID: batch4cReceiveStep,
	}
	state.batch4cCivilianAction(receive)
	if !receive.Handled || player.Inventory().GetAmount(1561) != 0 ||
		player.Inventory().GetAmount(batch4cDeathRuneID) != 100 ||
		!sess.has("receive 100 Death runes") {
		t.Fatalf("sale handled=%v runes=%d messages=%v", receive.Handled,
			player.Inventory().GetAmount(batch4cDeathRuneID), sess.messages)
	}
	// A kitten and the Witch's cat are refused on the item
	// route; the witch-cat condition answers.
	batch4cGive(player, 0, 1555, 1) // kitten
	event = &plugins.PluginItemOnNpcEvent{
		Player: player, Target: civilian, NpcID: 3505, ItemID: 1555,
	}
	state.batch4cItemOnCivilian(event)
	if event.Handled {
		t.Fatal("kitten accepted")
	}
	batch4cGive(player, 1, batch4cWitchCatID, 1)
	if got := cond("Fqq4ma"); got == nil || !*got {
		t.Fatal("witch-cat condition wrong")
	}
	event = &plugins.PluginItemOnNpcEvent{
		Player: player, Target: civilian, NpcID: 3505, ItemID: batch4cWitchCatID,
	}
	state.batch4cItemOnCivilian(event)
	if event.Handled {
		t.Fatal("witch's cat accepted")
	}
	// The Talk-to unavailable marker is continued on the
	// Civilian page only.
	marker := &game.NpcDialogueActionEvent{
		Player: player, NPCID: 3505,
		Step:  definition.DialogueStep{Type: "unavailable"},
		Pages: []game.TranscriptPageRef{{Page: "Civilian"}},
	}
	state.batch4cCivilianAction(marker)
	if !marker.Handled {
		t.Fatal("civilian marker not continued")
	}
	marker = &game.NpcDialogueActionEvent{
		Player: player, NPCID: 3505,
		Step:  definition.DialogueStep{Type: "unavailable"},
		Pages: []game.TranscriptPageRef{{Page: "Other"}},
	}
	state.batch4cCivilianAction(marker)
	if marker.Handled {
		t.Fatal("other page's marker continued")
	}
	// pets:definitions answered: the sellable set follows
	// the answer, not the fallback.
	state.emit = func(name string, payload any) {
		if name == "pets:definitions" {
			payload.(*PetsDefinitionsRequest).Pets = []PetDefinition{
				{EnumName: "PET_KITTEN", ItemID: 1555},
				{EnumName: "HELLCAT", ItemID: 7582},
			}
		}
		emit(name, payload)
	}
	if ids := state.batch4cSellableCatIDs(); len(ids) != 1 || ids[0] != 7582 {
		t.Fatalf("sellable ids %v", ids)
	}
}
