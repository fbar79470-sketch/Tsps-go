package jewellery

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages  []string
	varbits   map[int]int
	chatboxID int
}

func (f *fakeSession) SendChatboxInterface(groupID int, _ bool) { f.chatboxID = groupID }
func (f *fakeSession) SendNpcHeadOnInterface(int, int)          {}
func (f *fakeSession) SendPlayerHeadOnInterface(int)            {}
func (f *fakeSession) SendInterfaceAnimation(int, int)          {}
func (f *fakeSession) SendString(string, int)                   {}
func (f *fakeSession) SendClientScript(int, ...game.ClientScriptArg) {
}
func (f *fakeSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (f *fakeSession) SendItemOnInterfaces(int, int, int)         {}
func (f *fakeSession) SendInterfaceScript(int)                    {}
func (f *fakeSession) SendInterfaceRemoval()                      { f.chatboxID = 0 }
func (f *fakeSession) IsChatboxInterface(groupID int) bool {
	return groupID == f.chatboxID
}
func (f *fakeSession) WithChatboxOwner(_ any, present func()) { present() }

func (f *fakeSession) SendPacket([]byte)                       {}
func (f *fakeSession) SendVarbit(id, v int)                    { f.varbits[id] = v }
func (f *fakeSession) GetVarbit(id int) int                    { return f.varbits[id] }
func (f *fakeSession) SendRunEnergy(int, bool, int, int)       {}
func (f *fakeSession) SendDestination(int, int)                {}
func (f *fakeSession) SendVarp(int, int)                       {}
func (f *fakeSession) FlushTick(int64) error                   { return nil }
func (f *fakeSession) Close(int, string)                       {}
func (f *fakeSession) IsOpen() bool                            { return true }
func (f *fakeSession) SendGameMessage(m string)                { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) { f.messages = append(f.messages, m) }
func (f *fakeSession) SendSoundEffect(int, int, int, int)      {}
func (f *fakeSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type fakeDef struct {
	id   int
	name string
}

func (d fakeDef) ID() int                   { return d.id }
func (d fakeDef) Name() string              { return d.name }
func (d fakeDef) SizeX() int                { return 1 }
func (d fakeDef) SizeY() int                { return 1 }
func (d fakeDef) BlockingMask() int         { return 0 }
func (d fakeDef) Interactions() []string    { return nil }
func (d fakeDef) IsClippedDecoration() bool { return false }

type fakeItemDefs struct{ names map[int]string }

func (f fakeItemDefs) IsStackable(id int) bool {
	return id == 555 || id == 566 || id == 9075 || id == 995
}
func (f fakeItemDefs) IsNoted(int) bool          { return false }
func (f fakeItemDefs) WeightGrams(int) int       { return 0 }
func (f fakeItemDefs) EquipmentSlot(int) int     { return -1 }
func (f fakeItemDefs) IsDoubleHanded(int) bool   { return false }
func (f fakeItemDefs) Requirements(int) []int    { return nil }
func (f fakeItemDefs) CombatRequirement(int) int { return 0 }
func (f fakeItemDefs) IsTradeable(int) bool      { return false }
func (f fakeItemDefs) IsSellable(int) bool       { return false }
func (f fakeItemDefs) IsDropable(int) bool       { return false }
func (f fakeItemDefs) UnNote(id int) int         { return id }
func (f fakeItemDefs) PlaceholderID(int) int     { return -1 }
func (f fakeItemDefs) ItemName(id int) string    { return f.names[id] }

type harness struct {
	hub      *plugins.Hub
	tm       *game.TaskManager
	registry *game.MultiChatboxPrompt
	cycle    int64
	quests   map[string]bool
	diary    bool
	events   []string
}

func setup(t *testing.T) *harness {
	t.Helper()
	h := &harness{tm: game.NewTaskManager(), quests: map[string]bool{}}
	answerer := plugins.Plugin{
		Name: "TestAnswerer",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("quest:is-complete", func(payload any) {
				if q, ok := payload.(*game.QuestStateRequest); ok {
					q.Complete = h.quests[q.Key]
				}
			})
			api.OnCustomEvent("diary:is-complete", func(payload any) {
				if d, ok := payload.(*diaryCompleteRequest); ok {
					d.Complete = h.diary
				}
			})
			api.OnCustomEvent("diary:task", func(payload any) {
				if m, ok := payload.(map[string]any); ok {
					h.events = append(h.events, "diary:task:"+m["task"].(string))
				}
			})
			api.OnCustomEvent("slayer:check", func(any) {
				h.events = append(h.events, "slayer:check")
			})
		},
	}
	h.hub = plugins.NewHub([]plugins.Plugin{Plugin, answerer}, plugins.HubOptions{MembersWorld: true})
	h.hub.SetTaskManager(h.tm)
	h.registry = game.NewMultiChatboxPrompt(nil)
	h.hub.SetMultiChatboxPrompt(h.registry)
	h.hub.SetObjectDefinitionResolver(func(id int, _ *game.Player) plugins.ObjectDefinition {
		switch id {
		case 31880:
			return fakeDef{id, "Fountain of Heroes"}
		case 31941:
			return fakeDef{id, "Fountain of Rune"}
		case totemPole5, totemPole7:
			return fakeDef{id, "Totem Pole"}
		}
		return fakeDef{id, "Rock"}
	})
	h.hub.Load()
	game.SetTeleportTaskSubmit(h.tm.Schedule)
	origRand := instance.rand
	instance.rand = func() float64 { return 0.999 }
	t.Cleanup(func() {
		game.SetTeleportTaskSubmit(nil)
		instance.rand = origRand
	})
	return h
}

func (h *harness) tick(n int) {
	for i := 0; i < n; i++ {
		h.cycle++
		h.tm.Process(h.cycle)
	}
}

func player() (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", loc(3200, 3200, 0))
	p.SetRegistered(true)
	p.SetItemDefinitions(fakeItemDefs{names: map[int]string{
		555: "Water rune", 566: "Soul rune", 9075: "Astral rune",
	}})
	s := &fakeSession{varbits: map[int]int{}}
	p.Session = s
	return p, s
}

func (h *harness) action(p *game.Player, itemID int, option string) bool {
	return h.hub.EmitItemAction(&plugins.PluginItemActionEvent{
		Player: p, InterfaceID: 3214, ItemID: itemID,
		Slot: p.Inventory().GetSlotForItemID(itemID), ClickType: 1, Option: option,
	})
}

func (h *harness) pick(p *game.Player, option int) {
	if !h.registry.HandleInterfaceActionClick(p, game.OptionsWidgetID, option, 219) {
		panic("prompt pick not consumed")
	}
}

func TestGamesNecklaceRubTeleport(t *testing.T) {
	h := setup(t)
	p, s := player()
	p.Inventory().Adds(3853, 1) // games necklace(8)
	if !h.action(p, 3853, "Rub") {
		t.Fatal("rub not claimed")
	}
	_, options, ok := h.registry.GetPending(p)
	if !ok || len(options) != 5 || options[0] != "Burthorpe" {
		t.Fatalf("prompt ok=%v options=%v", ok, options)
	}
	h.pick(p, 1)
	h.tick(6)
	if p.Location() != loc(2898, 3552, 0) {
		t.Fatalf("loc = %v", p.Location())
	}
	if !p.Inventory().Contains(3855) || p.Inventory().Contains(3853) {
		t.Fatal("charge not spent to games necklace(7)")
	}
	if !s.has("You rub the necklace...") || !s.has("has seven uses left") {
		t.Fatalf("messages = %v", s.messages)
	}
}

func TestLastChargeCrumblesAndSpentRefuses(t *testing.T) {
	h := setup(t)
	p, s := player()
	p.Inventory().Adds(2566, 1) // ring of dueling(1)
	if !h.action(p, 2566, "Castle Wars") {
		t.Fatal("named destination not claimed")
	}
	h.tick(6)
	if p.Location() != loc(2440, 3090, 0) {
		t.Fatalf("loc = %v", p.Location())
	}
	if p.Inventory().Contains(2566) {
		t.Fatal("ring did not crumble")
	}
	if !s.has("Your ring of dueling crumbles to dust.") {
		t.Fatalf("messages = %v", s.messages)
	}
	// Spent glory explains itself.
	p.Inventory().Adds(1704, 1)
	h.action(p, 1704, "Rub")
	if !s.has("Your amulet hasn't got any charges left.") {
		t.Fatalf("messages = %v", s.messages)
	}
	// Locked colosseum destination: statement, no charge spent.
	p.Inventory().Adds(2552, 1)
	h.action(p, 2552, "Fortis Colosseum")
	h.tick(2)
	if !p.Inventory().Contains(2552) {
		t.Fatal("charge spent on locked destination")
	}
}

func TestBurningConfirmAndSlayerCheck(t *testing.T) {
	h := setup(t)
	p, s := player()
	p.Inventory().Adds(21166, 1) // burning amulet(5)
	h.action(p, 21166, "Rub")
	h.pick(p, 1) // Chaos Temple -> wilderness confirm
	_, options, ok := h.registry.GetPending(p)
	if !ok || len(options) != 2 || !strings.Contains(options[0], "Wilderness") {
		t.Fatalf("confirm ok=%v options=%v", ok, options)
	}
	h.pick(p, 2) // No.
	h.tick(3)
	if p.Location() != loc(3200, 3200, 0) || !p.Inventory().Contains(21166) {
		t.Fatal("declined burning teleport moved or spent")
	}
	// Slayer ring: Rub's submenu rows are actions (Contact
	// Master first), Teleport's are destinations; a bare
	// Teleport offers the destination list.
	p.Inventory().Adds(11866, 1)
	ev := &plugins.PluginItemActionEvent{
		Player: p, InterfaceID: 3214, ItemID: 11866, SubOpID: 1, Option: "Rub",
	}
	if !h.hub.EmitItemAction(ev) {
		t.Fatal("rub action row not claimed")
	}
	if s.has("Your Slayer ring has 8 charges left.") {
		t.Fatalf("Rub row 1 read as Check: %v", s.messages)
	}
	h.action(p, 11866, "Teleport")
	_, options, ok = h.registry.GetPending(p)
	if !ok || len(options) == 0 || options[0] != "Slayer Tower" {
		t.Fatalf("teleport list ok=%v options=%v", ok, options)
	}
}

func TestWealthTeleportAndFeatures(t *testing.T) {
	h := setup(t)
	p, s := player()
	p.Inventory().Adds(11980, 1) // ring of wealth (5)
	h.action(p, 11980, "Rub")
	h.pick(p, 1) // Grand Exchange
	h.tick(6)
	if p.Location() != loc(3163, 3478, 0) {
		t.Fatalf("loc = %v", p.Location())
	}
	if !p.Inventory().Contains(11982) {
		t.Fatal("wealth charge not spent")
	}
	// Features toggle off.
	ev := &plugins.PluginItemActionEvent{
		Player: p, InterfaceID: 3214, ItemID: 11982, ClickType: 2, Option: "Features",
	}
	h.hub.EmitItemAction(ev)
	h.pick(p, 1)
	if !s.has("will no longer collect currency drops") {
		t.Fatalf("messages = %v", s.messages)
	}
	// Uncharged ring refuses.
	p.Inventory().Adds(2572, 1)
	h.action(p, 2572, "Rub")
	if !s.has("Your ring of wealth has no charges left.") {
		t.Fatalf("messages = %v", s.messages)
	}
}

func (h *harness) useOnObject(p *game.Player, itemID, objectID int) bool {
	return h.hub.EmitItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, Object: game.NewGameObject(objectID, loc(3200, 3201, 0), 10, 0, nil),
		ObjectID: objectID, Item: game.NewItem(itemID, 1), ItemID: itemID,
		ItemSlot: p.Inventory().GetSlotForItemID(itemID),
	})
}

func TestRechargeFountainsAndTotem(t *testing.T) {
	h := setup(t)
	p, s := player()
	p.Inventory().Adds(1704, 1)  // spent glory
	p.Inventory().Adds(11113, 1) // spent skills necklace
	// Heroes fountain without the quest: nothing.
	if !h.useOnObject(p, 1704, 31880) {
		t.Fatal("heroes use not claimed")
	}
	if !p.Inventory().Contains(1704) {
		t.Fatal("recharged without Heroes' Quest")
	}
	h.quests["heroes_quest"] = true
	h.useOnObject(p, 1704, 31880)
	if !p.Inventory().Contains(1712) { // glory(4)
		t.Fatal("glory not recharged to 4 at Heroes")
	}
	if p.Inventory().Contains(11105) {
		t.Fatal("skills necklace recharged at Heroes")
	}
	// Rune fountain: glory to 6, skills needs Legends' Quest.
	h.useOnObject(p, 1712, 31941)
	if !p.Inventory().Contains(11978) {
		t.Fatal("glory not recharged to 6 at Rune")
	}
	if p.Inventory().Contains(11968) {
		t.Fatal("skills recharged at Rune without Legends' Quest")
	}
	h.quests["legends_quest"] = true
	// Totem: skills to 4 + Ardougne diary task.
	h.useOnObject(p, 11113, totemPole5)
	if !p.Inventory().Contains(11105) {
		t.Fatal("skills not recharged to 4 at totem")
	}
	if !s.has("You touch the jewellery against the totem pole...") {
		t.Fatalf("messages = %v", s.messages)
	}
	found := false
	for _, e := range h.events {
		if e == "diary:task:"+ardougneHardRechargeTask {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %v", h.events)
	}
	// Eternal glory roll at Rune.
	instance.rand = func() float64 { return 0 }
	p.Inventory().Adds(1704, 1)
	h.useOnObject(p, 1704, 31941)
	if !p.Inventory().Contains(eternalGloryID) {
		t.Fatal("eternal glory roll missed")
	}
}

func TestRechargeDragonstoneSpell(t *testing.T) {
	h := setup(t)
	p, s := player()
	p.Skills().SetLevel(game.SkillMagic, 99)
	p.Skills().SetLevel(game.SkillDefence, 99)
	game.ChangeSpellbook(p, game.SpellbookLunar, true, nil)
	p.Inventory().Adds(1704, 1)  // spent glory
	p.Inventory().Adds(11126, 1) // spent combat bracelet (needs Legends')
	p.Inventory().Adds(555, 4)
	p.Inventory().Adds(9075, 1)
	p.Inventory().Adds(566, 1)
	cast := func() {
		h.hub.EmitSpellCast(&plugins.SpellCastEvent{
			Player: p, SpellName: "Recharge Dragonstone", OpID: 1,
		})
	}
	cast() // diary gate
	if !s.has(diaryMessage) || !p.Inventory().Contains(1704) {
		t.Fatalf("diary gate: messages = %v", s.messages)
	}
	h.diary = true
	cast()
	if !p.Inventory().Contains(1712) {
		t.Fatal("glory not recharged to 4 by spell")
	}
	if !p.Inventory().Contains(11126) {
		t.Fatal("combat bracelet recharged without Legends' Quest")
	}
	if p.Inventory().GetAmount(555) != 0 || p.Inventory().GetAmount(566) != 0 {
		t.Fatal("runes not paid")
	}
}

func TestChargeAndCheckMessages(t *testing.T) {
	glory := pieceByKey("glory")
	if got := chargeMessage(glory, 6); got != "Your amulet has five charges left." {
		t.Fatal(got)
	}
	if got := chargeMessage(glory, 2); got != "Your amulet has one charge left." {
		t.Fatal(got)
	}
	if got := chargeMessage(glory, -1); !strings.Contains(got, "unlimited") {
		t.Fatal(got)
	}
	slayer := pieceByKey("slayer")
	if got := chargeMessage(slayer, 8); got != "Your Slayer ring has 7 charges left." {
		t.Fatal(got)
	}
	if got := checkMessage(slayer, 1); got != "Your Slayer ring has 1 charge left." {
		t.Fatal(got)
	}
	if next := pieceByKey("games").nextItemID(3867, 1); next != 0 {
		t.Fatalf("games last charge next = %d, want crumble", next)
	}
}
