package guilds

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages   []string
	objects    []string
	sounds     []int
	interfaces []int
	varbits    map[int]int
	open       map[int]bool
	prompt     string
}

func (f *fakeSession) SendPacket([]byte)                 {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) SendVarp(int, int)                 {}
func (f *fakeSession) FlushTick(int64) error             { return nil }
func (f *fakeSession) Close(int, string)                 {}
func (f *fakeSession) IsOpen() bool                      { return true }
func (f *fakeSession) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendObject(id, x, y, z, typ, face int) {
	f.objects = append(f.objects, "add")
	_ = id
}
func (f *fakeSession) SendObjectRemoval(x, y, z, typ, face int) {
	f.objects = append(f.objects, "remove")
}
func (f *fakeSession) SendSound(id, volume, delay int) { f.sounds = append(f.sounds, id) }
func (f *fakeSession) SendInterface(id int) {
	f.interfaces = append(f.interfaces, id)
	if f.open == nil {
		f.open = map[int]bool{}
	}
	f.open[id] = true
}
func (f *fakeSession) SendInterfaceFlagsRange(uid, from, to, flags int) {}
func (f *fakeSession) SendVarbit(id, value int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = value
}
func (f *fakeSession) GetVarbit(id int) int           { return f.varbits[id] }
func (f *fakeSession) IsSubInterfaceOpen(id int) bool { return f.open[id] }
func (f *fakeSession) SendEnterAmountPrompt(t string) { f.prompt = t }

type fakeItemDefs struct{ names map[int]string }

func (f fakeItemDefs) IsStackable(id int) bool {
	return id == archeryTicketID || id == 892 || id == 47 || id == 829
}
func (f fakeItemDefs) IsNoted(id int) bool          { return false }
func (f fakeItemDefs) WeightGrams(id int) int       { return 0 }
func (f fakeItemDefs) EquipmentSlot(id int) int     { return -1 }
func (f fakeItemDefs) IsDoubleHanded(id int) bool   { return false }
func (f fakeItemDefs) Requirements(id int) []int    { return nil }
func (f fakeItemDefs) CombatRequirement(id int) int { return 0 }
func (f fakeItemDefs) IsTradeable(id int) bool      { return false }
func (f fakeItemDefs) IsSellable(id int) bool       { return false }
func (f fakeItemDefs) IsDropable(id int) bool       { return false }
func (f fakeItemDefs) UnNote(id int) int            { return id }
func (f fakeItemDefs) PlaceholderID(id int) int     { return -1 }
func (f fakeItemDefs) ItemName(id int) string       { return f.names[id] }
func (f fakeItemDefs) IsMembersItem(id int) bool    { return false }
func (f fakeItemDefs) ItemExamine(id int) string    { return "examine " + f.names[id] }

var testNames = map[int]string{
	1: "Chef's hat", 2: "Golden chef's hat", 3: "Cooking hood", 4: "Max hood",
	5: "Varrock armour 3", 6: "Varrock armour 2", 7: "Brown apron", 8: "Golden apron",
	47: "Barb bolttips", 892: "Rune arrow", 1133: "Studded body", 1135: "Green d'hide body",
	1169: "Coif", 829: "Adamant javelin",
}

type emitted struct {
	name    string
	payload any
}

// setup loads all seven plugins on a hub with a task manager
// and captures emits (answering cape/diary/quest queries from
// the answers map).
func setup(t *testing.T) (*game.TaskManager, *[]emitted, map[string]bool) {
	t.Helper()
	answers := map[string]bool{}
	events := &[]emitted{}
	hub := plugins.NewHub([]plugins.Plugin{
		CooksGuildPlugin, CraftingGuildPlugin, ChampionsGuildPlugin,
		MiningGuildPlugin, RangingGuildPlugin, MythsGuildPlugin, MythsGuildBarrierPlugin,
	}, plugins.HubOptions{MembersWorld: true})
	tm := game.NewTaskManager()
	hub.SetTaskManager(tm)
	hub.Load()
	if len(hub.Loaded()) != 7 {
		t.Fatalf("loaded = %v", hub.Loaded())
	}
	orig := shared.emit
	shared.emit = func(name string, payload any) {
		*events = append(*events, emitted{name, payload})
		switch req := payload.(type) {
		case *game.SkillcapePerkRequest:
			req.Result = answers["cape:"+req.Skill]
		case *diaryCompleteRequest:
			req.Complete = answers["diary:"+req.Diary+":"+req.Tier]
		case *game.QuestStateRequest:
			req.Complete = answers["quest:"+req.Key]
		}
		if orig != nil {
			orig(name, payload)
		}
	}
	t.Cleanup(func() { shared.emit = orig })
	return tm, events, answers
}

func playerAt(x, y, z int) (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", game.Location{X: x, Y: y, Z: z})
	p.SetItemDefinitions(fakeItemDefs{names: testNames})
	s := &fakeSession{}
	p.Session = s
	return p, s
}

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetLevel(skill, level)
	p.Skills().SetCurrentLevel(skill, level, false)
}

func step(tm *game.TaskManager, cycle *int64, n int) {
	for i := 0; i < n; i++ {
		*cycle++
		tm.Process(*cycle)
	}
}

func dialogueVariants(events []emitted) []string {
	var out []string
	for _, e := range events {
		if req, ok := e.payload.(*game.StartNamedRequest); ok {
			out = append(out, req.Variant)
		}
	}
	return out
}

func TestCooksRefusalVariants(t *testing.T) {
	_, _, answers := setup(t)
	cases := []struct {
		name  string
		level int
		hat   int
		body  int
		cape  bool
		want  string
	}{
		{"level and hat", 32, 1, 0, false, ""},
		{"level golden hat", 40, 2, 0, false, ""},
		{"level max hood", 32, 4, 0, false, ""},
		{"level varrock 3", 32, 0, 5, false, ""},
		{"level cape", 32, 0, 0, true, ""},
		{"level no hat", 32, 0, 6, false, cooksNoHatVariant},
		{"low with hat", 31, 1, 0, false, cooksLowHatVariant},
		{"low no hat", 1, 0, 0, false, cooksLowNoHatVariant},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, _ := playerAt(3143, 3443, 0)
			setLevel(p, game.SkillCooking, c.level)
			if c.hat != 0 {
				p.Equipment().Set(game.HeadSlot, game.NewItem(c.hat, 1))
			}
			if c.body != 0 {
				p.Equipment().Set(game.BodySlot, game.NewItem(c.body, 1))
			}
			answers["cape:COOKING"] = c.cape
			if got := shared.cooksRefusal(p); got != c.want {
				t.Fatalf("refusal = %q, want %q", got, c.want)
			}
		})
	}
	// A boosted current level counts.
	p, _ := playerAt(3143, 3443, 0)
	setLevel(p, game.SkillCooking, 30)
	p.Skills().SetCurrentLevel(game.SkillCooking, 32, false)
	p.Equipment().Set(game.HeadSlot, game.NewItem(1, 1))
	answers["cape:COOKING"] = false
	if got := shared.cooksRefusal(p); got != "" {
		t.Fatalf("boosted refusal = %q", got)
	}
}

func TestCooksDoorWalkThrough(t *testing.T) {
	tm, events, _ := setup(t)
	p, s := playerAt(3143, 3443, 0)
	setLevel(p, game.SkillCooking, 32)
	p.Equipment().Set(game.HeadSlot, game.NewItem(1, 1))
	door := game.NewGameObject(chefDoorID, game.Location{X: 3143, Y: 3443, Z: 0}, 0, 1, nil)
	if !shared.cooksOpenDoor(&plugins.ObjectInteractionEvent{Player: p, Object: door, ObjectID: chefDoorID}) {
		t.Fatal("door not claimed")
	}
	if len(s.sounds) != 1 || s.sounds[0] != cooksDoorSound {
		t.Fatalf("sounds = %v", s.sounds)
	}
	var cycle int64
	step(tm, &cycle, 2)
	if len(s.objects) != 2 {
		t.Fatalf("objects after open = %v", s.objects)
	}
	step(tm, &cycle, 3)
	if p.Location().Y != cooksInsideFromY {
		t.Fatalf("player at %v, want inside y=%d", p.Location(), cooksInsideFromY)
	}
	if len(dialogueVariants(*events)) != 0 {
		t.Fatal("welcome dialogue upstream has none")
	}
	// Leaving unstopped even undressed and low level.
	p2, _ := playerAt(3143, 3444, 0)
	if !shared.cooksOpenDoor(&plugins.ObjectInteractionEvent{Player: p2, Object: door, ObjectID: chefDoorID}) {
		t.Fatal("leave not claimed")
	}
	step(tm, &cycle, 6)
	if p2.Location().Y != 3443 {
		t.Fatalf("leaver at %v", p2.Location())
	}
}

func TestCooksBankDoor(t *testing.T) {
	tm, _, answers := setup(t)
	door := game.NewGameObject(cooksBankDoor, game.Location{X: 3146, Y: 3446, Z: 0}, 0, 0, nil)
	p, s := playerAt(3145, 3446, 0)
	setLevel(p, game.SkillCooking, 50)
	shared.cooksOpenBankDoor(&plugins.ObjectInteractionEvent{Player: p, Object: door, ObjectID: cooksBankDoor})
	if len(s.messages) != 1 || s.messages[0] != cooksBankRefusal {
		t.Fatalf("messages = %v", s.messages)
	}
	answers["diary:varrock:hard"] = true
	shared.cooksOpenBankDoor(&plugins.ObjectInteractionEvent{Player: p, Object: door, ObjectID: cooksBankDoor})
	var cycle int64
	step(tm, &cycle, 6)
	if p.Location().X != 3146 {
		t.Fatalf("bank entrant at %v", p.Location())
	}
	// 99 Cooking without the diary.
	answers["diary:varrock:hard"] = false
	p2, _ := playerAt(3145, 3446, 0)
	setLevel(p2, game.SkillCooking, 99)
	if !shared.cooksCanUseBank(p2) {
		t.Fatal("99 cooking cannot use bank")
	}
}

func TestCraftingDoorAndBank(t *testing.T) {
	tm, events, answers := setup(t)
	door := game.NewGameObject(craftingDoorID, game.Location{X: 2933, Y: 3289, Z: 0}, 0, 1, nil)
	// Low level: message.
	p, s := playerAt(2933, 3289, 0)
	setLevel(p, game.SkillCrafting, 39)
	shared.craftingOpenDoor(&plugins.ObjectInteractionEvent{Player: p, Object: door, ObjectID: craftingDoorID})
	if len(s.messages) != 1 || !strings.Contains(s.messages[0], "Crafting level of 40") {
		t.Fatalf("messages = %v", s.messages)
	}
	// Level, no apron: refusal variant.
	setLevel(p, game.SkillCrafting, 40)
	shared.craftingOpenDoor(&plugins.ObjectInteractionEvent{Player: p, Object: door, ObjectID: craftingDoorID})
	// Apron: welcome + cross south.
	p.Equipment().Set(game.BodySlot, game.NewItem(7, 1))
	shared.craftingOpenDoor(&plugins.ObjectInteractionEvent{Player: p, Object: door, ObjectID: craftingDoorID})
	var cycle int64
	step(tm, &cycle, 4)
	if p.Location().Y != 3288 {
		t.Fatalf("entrant at %v", p.Location())
	}
	variants := dialogueVariants(*events)
	if len(variants) != 2 || variants[0] != craftingNoApronVariant || variants[1] != craftingWelcomeVariant {
		t.Fatalf("variants = %v", variants)
	}
	// Bank: refused without diary/99, falls through with.
	p2, s2 := playerAt(2933, 3285, 0)
	setLevel(p2, game.SkillCrafting, 50)
	if !shared.craftingUseBank(&plugins.ObjectInteractionEvent{Player: p2}) {
		t.Fatal("bank not refused")
	}
	if len(s2.messages) != 1 || s2.messages[0] != craftingBankRefusal {
		t.Fatalf("messages = %v", s2.messages)
	}
	answers["diary:falador:hard"] = true
	if shared.craftingUseBank(&plugins.ObjectInteractionEvent{Player: p2}) {
		t.Fatal("diary holder refused")
	}
	answers["diary:falador:hard"] = false
	setLevel(p2, game.SkillCrafting, 99)
	if shared.craftingUseBank(&plugins.ObjectInteractionEvent{Player: p2}) {
		t.Fatal("99 crafting refused")
	}
}

func TestChampionsDoor(t *testing.T) {
	_, events, _ := setup(t)
	// Unworthy entering: handled + dialogue, no diary task.
	p, _ := playerAt(3191, 3363, 0)
	p.SetAttribute(questPointsAttribute, 31)
	req := &doors.DoorToggleEvent{Player: p, ObjectID: championsDoorID, Location: game.Location{X: 3191, Y: 3363}}
	shared.championsGuardDoor(req)
	if !req.Handled {
		t.Fatal("unworthy not handled")
	}
	// Worthy entering: unhandled, diary + greeting.
	p.SetAttribute(questPointsAttribute, 32)
	req2 := &doors.DoorToggleEvent{Player: p, ObjectID: championsDoorID, Location: game.Location{X: 3191, Y: 3363}}
	shared.championsGuardDoor(req2)
	if req2.Handled {
		t.Fatal("worthy handled")
	}
	// Leaving unworthy: diary task, no dialogue.
	p2, _ := playerAt(3191, 3362, 0)
	req3 := &doors.DoorToggleEvent{Player: p2, ObjectID: championsDoorID, Location: game.Location{X: 3191, Y: 3363}}
	shared.championsGuardDoor(req3)
	if req3.Handled {
		t.Fatal("leaver handled")
	}
	diary, dialogues := 0, 0
	for _, e := range *events {
		if e.name == "diary:task" {
			diary++
		}
		if _, ok := e.payload.(*game.StartNamedRequest); ok {
			dialogues++
		}
	}
	if diary != 2 || dialogues != 2 {
		t.Fatalf("diary/dialogues = %d/%d", diary, dialogues)
	}
	// Condition hook.
	ev := &plugins.NpcDialogueConditionEvent{Text: "If the player has at least 32 quest points:"}
	ev.NpcID = guildmasterID
	ev.Player = p
	if got := shared.championsAnswerCondition(ev); got == nil || !*got {
		t.Fatal("worthy condition")
	}
	ev.Text = "If the player does not have at least 32 quest points:"
	if got := shared.championsAnswerCondition(ev); got == nil || *got {
		t.Fatal("unworthy condition")
	}
	ev.NpcID = 999
	if got := shared.championsAnswerCondition(ev); got != nil {
		t.Fatal("other npc answered")
	}
}

func TestMiningGuild(t *testing.T) {
	_, _, _ = setup(t)
	// Ladder gate.
	p, _ := playerAt(3021, 3341, 0)
	setLevel(p, game.SkillMining, 59)
	claim := &ladders.ClimbClaimEvent{Player: p, ObjectID: miningLadderID}
	shared.miningGuardLadder(claim)
	if !claim.Handled {
		t.Fatal("low mining ladder not claimed")
	}
	p.Skills().SetCurrentLevel(game.SkillMining, 60, false) // boost counts
	claim2 := &ladders.ClimbClaimEvent{Player: p, ObjectID: miningLadderID}
	shared.miningGuardLadder(claim2)
	if claim2.Handled {
		t.Fatal("60 mining ladder claimed")
	}
	// Inner door on F2P world.
	shared.membersWorld = false
	defer func() { shared.membersWorld = true }()
	p2, s2 := playerAt(3019, 9733, 0)
	setLevel(p2, game.SkillMining, 60)
	req := &doors.DoorToggleEvent{Player: p2, ObjectID: miningDoorInner1ID, Location: game.Location{X: 3019, Y: 9732}}
	shared.miningUseDoor(req)
	if !req.Handled || len(s2.messages) != 1 || !strings.Contains(s2.messages[0], "members' world") {
		t.Fatalf("inner door handled=%v messages=%v", req.Handled, s2.messages)
	}
	// Outer door on F2P passes; leaving inner passes.
	req2 := &doors.DoorToggleEvent{Player: p2, ObjectID: miningDoorOuterID, Location: game.Location{X: 3046, Y: 9756}}
	shared.miningUseDoor(req2)
	if req2.Handled {
		t.Fatal("outer door handled on F2P")
	}
	p3, _ := playerAt(3019, 9732, 0)
	req3 := &doors.DoorToggleEvent{Player: p3, ObjectID: miningDoorInner1ID, Location: game.Location{X: 3019, Y: 9732}}
	shared.miningUseDoor(req3)
	if req3.Handled {
		t.Fatal("leaver handled")
	}
	// Boost + respawn inside/outside.
	inside, _ := playerAt(3030, 9710, 0)
	boost := &mining.LevelBoostRequest{Player: inside}
	shared.miningBoost(boost)
	if boost.Boost != 7 {
		t.Fatalf("boost = %d", boost.Boost)
	}
	outside, _ := playerAt(3030, 9750, 0)
	boost2 := &mining.LevelBoostRequest{Player: outside}
	shared.miningBoost(boost2)
	if boost2.Boost != 0 {
		t.Fatalf("outside boost = %d", boost2.Boost)
	}
	rock := game.NewGameObject(1, game.Location{X: 3030, Y: 9710}, 10, 0, nil)
	respawn := &mining.RespawnTicksRequest{Object: rock, Rock: "Iron rocks", Ticks: 9}
	shared.miningHalveRespawn(respawn)
	if respawn.Ticks != 4 {
		t.Fatalf("respawn = %d", respawn.Ticks)
	}
	amethyst := &mining.RespawnTicksRequest{Object: rock, Rock: "Amethyst crystals", Ticks: 125}
	shared.miningHalveRespawn(amethyst)
	if amethyst.Ticks != 125 {
		t.Fatalf("amethyst respawn = %d", amethyst.Ticks)
	}
}

func TestMiningMinerals(t *testing.T) {
	setup(t)
	orig := shared.randFloat
	defer func() { shared.randFloat = orig }()
	p, s := playerAt(3030, 9710, 0)
	shared.randFloat = func() float64 { return 0 }
	shared.miningRollMinerals(&mining.SuccessEvent{Player: p, ItemID: 440, Location: p.Location()})
	if p.Inventory().GetAmount(mineralItemID) != 1 || len(s.messages) != 1 {
		t.Fatalf("minerals = %d messages=%v", p.Inventory().GetAmount(mineralItemID), s.messages)
	}
	// Toggle off via Belona right-click.
	shared.miningToggleMinerals(&plugins.NpcInteractionEvent{Player: p, NpcID: belonaID})
	if mineralsEnabled(p) {
		t.Fatal("toggle did not turn off")
	}
	shared.miningRollMinerals(&mining.SuccessEvent{Player: p, ItemID: 440, Location: p.Location()})
	if p.Inventory().GetAmount(mineralItemID) != 1 {
		t.Fatal("mineral rolled while off")
	}
	// Dialogue choice turns back on; condition answers.
	shared.miningChooseMinerals(&game.NpcDialogueChoiceEvent{Player: p, NPCID: belonaID, Option: "I'd like to receive minerals."})
	if !mineralsEnabled(p) {
		t.Fatal("choice did not turn on")
	}
	ev := &plugins.NpcDialogueConditionEvent{Text: "If the player is currently receiving unidentified minerals:"}
	ev.NpcID = belonaID
	ev.Player = p
	if got := shared.miningAnswerMineralCondition(ev); got == nil || !*got {
		t.Fatal("condition on")
	}
	// Miss roll and outside area.
	shared.randFloat = func() float64 { return 0.99 }
	shared.miningRollMinerals(&mining.SuccessEvent{Player: p, ItemID: 440, Location: p.Location()})
	shared.randFloat = func() float64 { return 0 }
	shared.miningRollMinerals(&mining.SuccessEvent{Player: p, ItemID: 440, Location: game.Location{X: 3030, Y: 9750}})
	if p.Inventory().GetAmount(mineralItemID) != 1 {
		t.Fatal("mineral rolled on miss/outside")
	}
}

func TestRangingDoor(t *testing.T) {
	_, events, _ := setup(t)
	// Inside bounds + half-plane.
	if !rangingInsideGuild(game.Location{X: 2659, Y: 3438}) || rangingInsideGuild(game.Location{X: 2657, Y: 3438}) {
		t.Fatal("half-plane wrong")
	}
	if rangingInsideGuild(game.Location{X: 2700, Y: 3400}) {
		t.Fatal("outside bounds inside")
	}
	p, _ := playerAt(2657, 3438, 0)
	setLevel(p, game.SkillRanged, 39)
	req := &doors.DoorToggleEvent{Player: p, ObjectID: rangingDoorID, Location: rangingDoorTile}
	shared.rangingGuardDoor(req)
	if !req.Handled {
		t.Fatal("low ranged not handled")
	}
	p.Skills().SetCurrentLevel(game.SkillRanged, 40, false)
	req2 := &doors.DoorToggleEvent{Player: p, ObjectID: rangingDoorID, Location: rangingDoorTile}
	shared.rangingGuardDoor(req2)
	if req2.Handled {
		t.Fatal("40 ranged handled")
	}
	diary := 0
	for _, e := range *events {
		if e.name == "diary:task" {
			diary++
		}
	}
	if diary != 1 {
		t.Fatalf("diary = %d", diary)
	}
	// Leaving low level unstopped.
	p2, _ := playerAt(2659, 3438, 0)
	req3 := &doors.DoorToggleEvent{Player: p2, ObjectID: rangingDoorID, Location: rangingDoorTile}
	shared.rangingGuardDoor(req3)
	if req3.Handled {
		t.Fatal("leaver handled")
	}
}

func TestTicketExchange(t *testing.T) {
	setup(t)
	p, s := playerAt(2660, 3420, 0)
	// canShop denies and opens interface 2.
	ev := &plugins.CanShopEvent{Player: p, ShopID: ticketExchangeShopID, HasShopID: true}
	shared.rangingCanShop(ev)
	if ev.Allow == nil || *ev.Allow || len(s.interfaces) != 1 || s.interfaces[0] != 2 {
		t.Fatalf("canShop allow=%v interfaces=%v", ev.Allow, s.interfaces)
	}
	other := &plugins.CanShopEvent{Player: p, ShopID: 1, HasShopID: true}
	shared.rangingCanShop(other)
	if other.Allow != nil {
		t.Fatal("other shop denied")
	}
	click := func(child, slot, action int, option string) *plugins.InterfaceActionClickEvent {
		e := &plugins.InterfaceActionClickEvent{
			Player: p, GroupID: 2, HasGroupID: true, ChildID: child, HasChildID: true,
			Slot: slot, HasSlot: true, Action: action,
		}
		if option != "" {
			e.Option, e.HasOption = option, true
		}
		shared.rangingTicketClick(e)
		return e
	}
	// Quantity mode child 7 -> varbit 1.
	click(7, 0, 1, "")
	if s.varbits[ticketQuantityVarbit] != 1 {
		t.Fatalf("varbit = %v", s.varbits)
	}
	// Value by label.
	click(2, 2, 1, "Value")
	if len(s.messages) == 0 || s.messages[len(s.messages)-1] != "50 Rune arrow cost 2,000 Archery tickets." {
		t.Fatalf("value message = %v", s.messages)
	}
	// Buy 1 set of rune arrows with exactly enough tickets.
	p.Inventory().Adds(archeryTicketID, 2000)
	click(2, 2, 3, "Buy 1")
	if p.Inventory().GetAmount(892) != 50 || p.Inventory().GetAmount(archeryTicketID) != 0 {
		t.Fatalf("arrows/tickets = %d/%d", p.Inventory().GetAmount(892), p.Inventory().GetAmount(archeryTicketID))
	}
	// Not enough tickets.
	click(2, 2, 3, "Buy 1")
	if s.messages[len(s.messages)-1] != "You don't have enough Archery tickets." {
		t.Fatalf("messages = %v", s.messages)
	}
	// Examine.
	click(2, 0, 10, "")
	if s.messages[len(s.messages)-1] != "examine Barb bolttips" {
		t.Fatalf("examine = %v", s.messages)
	}
	// Buy X prompt + entered amount (mode 1: action 5 = buyX).
	p.Inventory().Adds(archeryTicketID, 10000)
	click(2, 2, 5, "")
	if !strings.Contains(s.prompt, "(0 - 5)") {
		t.Fatalf("prompt = %q", s.prompt)
	}
	if action := p.GetEnteredAmountAction(); action != nil {
		action.Execute(3)
	}
	if p.Inventory().GetAmount(892) != 200 || p.Inventory().GetAmount(archeryTicketID) != 4000 {
		t.Fatalf("buyX arrows/tickets = %d/%d", p.Inventory().GetAmount(892), p.Inventory().GetAmount(archeryTicketID))
	}
	// Closed interface: clicks ignored.
	s.open[2] = false
	before := len(s.messages)
	click(2, 2, 1, "Value")
	if len(s.messages) != before {
		t.Fatal("click handled while closed")
	}
}

func TestMythsGuild(t *testing.T) {
	setup(t)
	p, s := playerAt(2457, 2849, 0)
	shared.mythsEnterBasement(&plugins.ObjectInteractionEvent{Player: p})
	if p.Location() != (game.Location{X: 1937, Y: 9008, Z: 1}) {
		t.Fatalf("basement = %v", p.Location())
	}
	if !shared.mythsPetDog(&plugins.NpcInteractionEvent{Player: p, NpcID: guildDogID}) {
		t.Fatal("dog pet declined")
	}
	if len(s.messages) != 1 || s.messages[0] != dogAnswer {
		t.Fatalf("messages = %v", s.messages)
	}
	if shared.mythsPetDog(&plugins.NpcInteractionEvent{Player: p, NpcID: 111}) {
		t.Fatal("other dog claimed")
	}
}

func TestMythsBarrier(t *testing.T) {
	_, _, answers := setup(t)
	barrier := game.NewGameObject(31616, game.Location{X: 2450, Y: 2861, Z: 0}, 10, 0, nil)
	p, s := playerAt(2450, 2860, 0)
	ev := &plugins.ObjectInteractionEvent{Player: p, Object: barrier, ObjectID: 31616}
	if !shared.mythsBarrierPass(ev) {
		t.Fatal("barrier not claimed")
	}
	if len(s.messages) != 1 || s.messages[0] != barrierRefused {
		t.Fatalf("refusal = %v", s.messages)
	}
	// Other Barrier locs decline.
	other := &plugins.ObjectInteractionEvent{Player: p, Object: barrier, ObjectID: 999}
	if shared.mythsBarrierPass(other) {
		t.Fatal("foreign barrier claimed")
	}
	// Across math.
	if to, ok := barrierAcross(game.Location{X: 2450, Y: 2861}, game.Location{X: 2450, Y: 2860}); !ok || to.Y != 2862 {
		t.Fatalf("across = %v %v", to, ok)
	}
	if _, ok := barrierAcross(game.Location{X: 2450, Y: 2861}, game.Location{X: 2449, Y: 2860}); ok {
		t.Fatal("corner crossed")
	}
	// With DS2 complete the pass runs (runner steps are
	// tick-driven by the agility package; claim only here).
	answers["quest:"+barrierQuest] = true
	if !shared.mythsBarrierPass(ev) {
		t.Fatal("quest-complete barrier declined")
	}
}
