// Agility dispenser behaviour tests, ported from
// server/tests/agility-dispenser.test.cjs (the lap/tag/
// pay/redeem lines, the streak and forfeit rules, the
// clue services, the watcher, and the one-snapshot
// refresh counts). The TS suite runs against the real
// LootingBag plugin; Go has no looting-bag consumer yet,
// so the store is answered by a fake handler where the
// TS case needs a storing bag, and the unanswered
// "no-bag" fallback is asserted where TS's closed bag
// answers the same.
package agilitydispenser

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- fixtures ----

const (
	ticketID   = 29460 // fixture wildy_agility_token
	openBagID  = 22586
	closedBag  = 11941
	logsID     = 1511
	scrollBox  = 24363
	ringWealth = 12785
)

type typedMessage struct {
	chatType int
	message  string
}

// fakeSession records what the server sends (the
// ralosrise fakeSession shape, plus run-energy sends).
type fakeSession struct {
	game.SessionPort
	chatboxID     int
	messages      []string
	typed         []typedMessage
	sounds        []int
	varbits       map[int]int
	strings       []string
	runEnergySent int
}

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, typedMessage{chatType: chatType, message: message})
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {}
func (s *fakeSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = make(map[int]int)
	}
	s.varbits[id] = value
}
func (s *fakeSession) GetVarbit(id int) int { return s.varbits[id] }
func (s *fakeSession) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
	s.runEnergySent++
}
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) { s.chatboxID = groupID }
func (s *fakeSession) SendNpcHeadOnInterface(int, int)                {}
func (s *fakeSession) SendPlayerHeadOnInterface(int)                  {}
func (s *fakeSession) SendInterfaceAnimation(int, int)                {}
func (s *fakeSession) SendString(text string, uid int)                { s.strings = append(s.strings, text) }
func (s *fakeSession) SendClientScript(int, ...game.ClientScriptArg)  {}
func (s *fakeSession) SendInterfaceFlagsRange(int, int, int, int)     {}
func (s *fakeSession) SendItemOnInterfaces(uid, itemID, zoom int)     {}
func (s *fakeSession) SendInterfaceScript(int)                        {}
func (s *fakeSession) SendInterfaceRemoval()                          { s.chatboxID = -1 }
func (s *fakeSession) IsChatboxInterface(groupID int) bool            { return groupID == s.chatboxID }
func (s *fakeSession) WithChatboxOwner(owner any, present func())     { present() }

// boxText returns the box strings sent, excluding the
// continue line.
func (s *fakeSession) boxText() []string {
	var out []string
	for _, text := range s.strings {
		if text != "Click here to continue" {
			out = append(out, text)
		}
	}
	return out
}

func (s *fakeSession) lastMessage() string {
	if len(s.messages) == 0 {
		return ""
	}
	return s.messages[len(s.messages)-1]
}

func (s *fakeSession) lastBox() string {
	boxes := s.boxText()
	if len(boxes) == 0 {
		return ""
	}
	return boxes[len(boxes)-1]
}

// fakeItemDefs answers stackability and display names
// for the fixture ids (the ralosrise fakeItemDefs shape).
type fakeItemDefs struct {
	stackable map[int]bool
	names     map[int]string
}

func (f fakeItemDefs) IsStackable(id int) bool      { return f.stackable[id] }
func (f fakeItemDefs) IsNoted(id int) bool          { return id >= 50000 }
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

// fixtureDefs builds the definition source: coins, the
// ticket, the clue items and every noted form stack; the
// blighted foods, the super restore and the armour carry
// their display names (noted forms share the name).
func fixtureDefs() fakeItemDefs {
	defs := fakeItemDefs{stackable: make(map[int]bool), names: make(map[int]string)}
	for _, id := range []int{CoinsID, ticketID, ClueID, scrollBox} {
		defs.stackable[id] = true
	}
	names := map[int]string{
		24592: "Blighted anglerfish",
		24589: "Blighted karambwan",
		24595: "Blighted manta ray",
		24598: "Super restore(4)",
		1161:  "Steel full helm",
		1123:  "Steel kiteshield",
		1073:  "Steel platelegs",
		1109:  "Steel plateskirt",
		1071:  "Steel platebody",
		1085:  "Steel plateskirt",
		1147:  "Steel helm",
		1119:  "Steel platebody",
		1113:  "Rune chainbody",
		1201:  "Rune kiteshield",
	}
	for id, name := range names {
		defs.names[id] = name
		defs.names[id+50000] = name
		defs.stackable[id+50000] = true
	}
	return defs
}

// testEnv is one test's plugin instance over fixture
// tables with recorded emits, a captured prompt, a
// controllable roll, and a real TaskManager.
type testEnv struct {
	d          *dispenser
	tasks      *game.TaskManager
	cycle      int64
	handlers   map[string]func(payload any)
	emitted    []string
	payloads   []any
	prompt     []any
	promptText string
	rand       float64
	ground     []*game.ItemOnGround
	refreshes  int
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	env := &testEnv{
		tasks:    game.NewTaskManager(),
		handlers: make(map[string]func(payload any)),
		rand:     0.5,
	}
	d := newDispenser()
	d.tables = loadFixtureTables(t)
	d.tasks = env.tasks
	d.randFloat = func() float64 { return env.rand }
	d.emit = func(name string, payload any) {
		env.emitted = append(env.emitted, name)
		env.payloads = append(env.payloads, payload)
		if handler, ok := env.handlers[name]; ok {
			handler(payload)
		}
	}
	d.prompt = func(player *game.Player, title string, pairs ...any) bool {
		env.promptText = title
		env.prompt = pairs
		return true
	}
	env.d = d
	oldRegister := registerGroundItem
	registerGroundItem = func(item *game.ItemOnGround) { env.ground = append(env.ground, item) }
	t.Cleanup(func() { registerGroundItem = oldRegister })
	return env
}

// runTicks advances the task manager n ticks.
func (e *testEnv) runTicks(n int) {
	for i := 0; i < n; i++ {
		e.cycle++
		e.tasks.Process(e.cycle)
	}
}

// player builds a registered player on the course with
// the fixture definitions and a refresh counter.
func (e *testEnv) player() (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", game.Location{X: 3004, Y: 3936, Z: 0})
	p.SetRegistered(true)
	session := &fakeSession{chatboxID: -1}
	p.Session = session
	p.SetItemDefinitions(fixtureDefs())
	p.Skills().SetMaxLevel(game.SkillHitpoints, 10)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 10, true)
	p.Inventory().SetRefreshHook(func(ev game.RefreshEvent) { e.refreshes++ })
	return p, session
}

func giveItem(p *game.Player, id, amount int) {
	p.Inventory().Add(game.NewItem(id, amount), false)
}

func amountOf(p *game.Player, id int) int { return p.Inventory().GetAmount(id) }

func (e *testEnv) op(p *game.Player, option string) bool {
	event := &plugins.ObjectInteractionEvent{Player: p}
	switch option {
	case "Tag":
		return e.d.tag(event)
	case "Pay":
		return e.d.pay(event)
	case "Redeem":
		return e.d.redeem(event)
	}
	return false
}

func (e *testEnv) lap(p *game.Player) {
	e.d.onLap(&agility.LapEvent{Player: p, Course: "wilderness", Laps: 1, Count: 1})
}

func (e *testEnv) pipeStart(p *game.Player) {
	e.d.onObstacleStart(&agility.ObstacleStartEvent{Player: p, ObjectID: e.d.tables.LapStartID, Success: true})
}

// choose picks a prompt option by its label (the TS
// player.choose).
func (e *testEnv) choose(p *game.Player, label string) {
	for i := 0; i+1 < len(e.prompt); i += 2 {
		if text, ok := e.prompt[i].(string); ok && text == label {
			if callback, ok := e.prompt[i+1].(plugins.PromptCallback); ok {
				callback(p, i/2, label)
			}
			return
		}
	}
}

// answerBag installs a storing looting-bag handler: the
// check answers "stored" (or fullResult), the store
// records the loot.
func (e *testEnv) answerBag(checkResult string) *[]LootItem {
	stored := &[]LootItem{}
	e.handlers[LootingBagStoreEventName] = func(payload any) {
		request := payload.(*LootingBagStoreRequest)
		if request.Check {
			request.Result = checkResult
			return
		}
		*stored = append(*stored, request.Items...)
		request.Result = "stored"
	}
	return stored
}

// paidLap pays (warning pre-set) and completes a lap.
func (e *testEnv) paidLap(p *game.Player) {
	giveItem(p, CoinsID, Fee)
	p.SetAttribute(PaymentWarningAttribute, 1)
	e.op(p, "Pay")
	e.lap(p)
}

// ---- hooks & members ----

func TestPluginMembersAndHooks(t *testing.T) {
	if Plugin.Name != "AgilityDispenser" || !Plugin.Members {
		t.Fatalf("Plugin = %q members %v, want AgilityDispenser/true", Plugin.Name, Plugin.Members)
	}
	env := newTestEnv(t)
	hub := plugins.NewHub([]plugins.Plugin{env.d.plugin()}, plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.Load()

	p, _ := env.player()
	hub.EmitCustomEvent(agility.LapEventName, &agility.LapEvent{Player: p, Course: "wilderness", Laps: 1, Count: 1})
	if got := attributeInt(p, TicketAttribute); got != 1 {
		t.Errorf("ticket after hub lap = %d, want 1", got)
	}
	event := func(click int) *plugins.ObjectInteractionEvent {
		return &plugins.ObjectInteractionEvent{
			Player:     p,
			Object:     game.NewGameObject(1, p.Location(), 10, 0, nil),
			Definition: fakeObjectDef{name: "Agility dispenser", interactions: []string{"Tag", "Pay", "Redeem"}},
			ObjectID:   1,
			ClickType:  click,
			Location:   p.Location(),
		}
	}
	if !hub.EmitObjectInteraction(event(1)) {
		t.Error("Tag not claimed through the hub")
	}
	if amountOf(p, ticketID) != 1 {
		t.Errorf("tickets = %d, want 1 after hub Tag", amountOf(p, ticketID))
	}
	if !hub.EmitObjectInteraction(event(3)) {
		t.Error("Redeem not claimed through the hub")
	}
	// Login resends the ticket varbit state set by hand.
	p.SetAttribute(StreakAttribute, 3)
	session := p.Session.(*fakeSession)
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if session.varbits[8005] != 3 {
		t.Errorf("streak varbit after hub login = %d, want 3", session.varbits[8005])
	}
	hub.EmitPlayerLogout(&plugins.PlayerLogoutEvent{Player: p, Username: p.Username})
	if got := attributeInt(p, StreakAttribute); got != 0 {
		t.Errorf("streak after hub logout = %d, want 0 (3-10 floored)", got)
	}
}

type fakeObjectDef struct {
	name         string
	interactions []string
}

func (d fakeObjectDef) ID() int                   { return 1 }
func (d fakeObjectDef) Name() string              { return d.name }
func (d fakeObjectDef) SizeX() int                { return 1 }
func (d fakeObjectDef) SizeY() int                { return 1 }
func (d fakeObjectDef) BlockingMask() int         { return 0 }
func (d fakeObjectDef) Interactions() []string    { return d.interactions }
func (d fakeObjectDef) IsClippedDecoration() bool { return false }

// ---- laps & Tag ----

// TestTagBeforeAndAfterLap ports the TS first case: Tag
// before a lap answers the recorded line and restores
// run energy; an unpaid lap gives just the ticket.
func TestTagBeforeAndAfterLap(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player()
	p.SetRunEnergyUnits(5000)
	if !env.op(p, "Tag") {
		t.Fatal("Tag not claimed")
	}
	if len(session.messages) != 1 || session.messages[0] != "You need to complete one full lap to receive a ticket and pay 150,000 coins to receive a reward after each lap." {
		t.Errorf("messages = %q, want the needLap line", session.messages)
	}
	if p.GetRunEnergyUnits() != 10000 {
		t.Errorf("run energy = %d, want 10000 (restored)", p.GetRunEnergyUnits())
	}
	if session.runEnergySent != 1 {
		t.Errorf("run energy sends = %d, want 1 (the client is told)", session.runEnergySent)
	}
	env.lap(p)
	if session.varbits[8003] != 1 {
		t.Errorf("ticket varbit = %d, want 1", session.varbits[8003])
	}
	if len(session.messages) != 1 {
		t.Errorf("messages = %q, want no streak line when unpaid", session.messages)
	}
	env.op(p, "Tag")
	if session.lastMessage() != "You received <col=ef1020>a Wilderness agility ticket</col> from the Agility dispenser." {
		t.Errorf("last message = %q, want the ticket line", session.lastMessage())
	}
	if amountOf(p, ticketID) != 1 {
		t.Errorf("tickets = %d, want 1", amountOf(p, ticketID))
	}
	if session.varbits[8003] != 0 {
		t.Errorf("ticket varbit = %d, want 0 after Tag", session.varbits[8003])
	}
	if env.refreshes != 1 {
		t.Errorf("refreshes = %d, want 1 (one snapshot per Tag)", env.refreshes)
	}
}

// TestLapOtherCourseIgnored: a lap on another course
// arms nothing, and a second Wilderness lap re-arms and
// re-streaks.
func TestLapOtherCourseIgnored(t *testing.T) {
	env := newTestEnv(t)
	p, _ := env.player()
	env.d.onLap(&agility.LapEvent{Player: p, Course: "gnome", Laps: 1, Count: 1})
	if attributeInt(p, TicketAttribute) != 0 {
		t.Error("gnome lap armed the ticket")
	}
	p.SetAttribute(DepositAttribute, 1)
	env.lap(p)
	env.lap(p)
	if attributeInt(p, StreakAttribute) != 2 {
		t.Errorf("streak = %d, want 2 after two paid laps", attributeInt(p, StreakAttribute))
	}
	if attributeInt(p, TicketAttribute) != 1 || attributeInt(p, RewardAttribute) != 1 {
		t.Error("ticket/reward not armed after paid laps")
	}
}

// TestPaidTagStoresLoot ports the TS paid-lap case with
// a storing bag: the streak line, the check-then-store
// emits, noted loot, the extra, and one refresh.
func TestPaidTagStoresLoot(t *testing.T) {
	env := newTestEnv(t)
	stored := env.answerBag("stored")
	p, session := env.player()
	env.paidLap(p)
	if session.lastMessage() != "Your Wilderness Agility reward streak is: <col=ff0000>1</col>" {
		t.Errorf("last message = %q, want the streak line", session.lastMessage())
	}
	if session.varbits[8002] != 1 {
		t.Errorf("reward varbit = %d, want 1", session.varbits[8002])
	}
	giveItem(p, openBagID, 1)
	env.refreshes = 0
	env.op(p, "Tag")
	if amountOf(p, ticketID) != 1 {
		t.Errorf("tickets = %d, want 1", amountOf(p, ticketID))
	}
	last := session.lastMessage()
	if !strings.HasPrefix(last, "You have been awarded <col=ef1020>") || !strings.Contains(last, ", and an extra <col=ef1020>") || !strings.HasSuffix(last, "from the Agility dispenser.") {
		t.Errorf("last message = %q, want the awardedExtra line", last)
	}
	if len(*stored) != 2 {
		t.Fatalf("stored loot = %v, want 2 entries", *stored)
	}
	for _, item := range *stored {
		if item.ID < 50000 {
			t.Errorf("stored item %d is not a noted form", item.ID)
		}
	}
	if (*stored)[1].Amount != 1 {
		t.Errorf("armour amount = %d, want 1", (*stored)[1].Amount)
	}
	// The extra landed unnoted in the inventory.
	extraFound := false
	for _, extra := range env.d.tables.Extra {
		if amountOf(p, extra.ID) > 0 {
			extraFound = true
		}
	}
	if !extraFound {
		t.Error("no unnoted extra in the inventory")
	}
	if attributeInt(p, TicketAttribute) != 0 || attributeInt(p, RewardAttribute) != 0 {
		t.Error("ticket/reward not cleared after Tag")
	}
	if env.refreshes != 1 {
		t.Errorf("refreshes = %d, want 1 (ticket and extra in one snapshot)", env.refreshes)
	}
	// Check ran before the store, both through the emit.
	var checks, stores int
	for _, payload := range env.payloads {
		if request, ok := payload.(*LootingBagStoreRequest); ok {
			if request.Check {
				checks++
			} else {
				stores++
			}
		}
	}
	if checks != 1 || stores != 1 {
		t.Errorf("bag emits = %d checks / %d stores, want 1/1", checks, stores)
	}
}

// TestPaidTagNoBagFallback: with no looting-bag
// consumer (Go today) and with a full-bag answer, the
// claim is refused untouched and no refresh is sent.
func TestPaidTagNoBagFallback(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player()
	env.paidLap(p)
	env.refreshes = 0
	env.op(p, "Tag")
	if session.lastBox() != "You must have an open looting bag in your inventory before trying to claim loot." {
		t.Errorf("box = %q, want the noBag line", session.lastBox())
	}
	if amountOf(p, ticketID) != 0 {
		t.Error("ticket given before the bag check passed")
	}
	if attributeInt(p, TicketAttribute) != 1 || attributeInt(p, RewardAttribute) != 1 {
		t.Error("pending claim touched by the refused Tag")
	}
	if env.refreshes != 0 {
		t.Errorf("refreshes = %d, want 0 on a failed claim", env.refreshes)
	}

	env.answerBag("full")
	env.op(p, "Tag")
	if session.lastBox() != "You must have free space in your looting bag before trying to claim loot." {
		t.Errorf("box = %q, want the bagFull line", session.lastBox())
	}
	if attributeInt(p, TicketAttribute) != 1 {
		t.Error("pending claim touched by the full-bag Tag")
	}
}

// TestPipeStartKeepsClaim ports #2711: starting the next
// lap at the pipe resets the streak but the finished
// lap stays claimable.
func TestPipeStartKeepsClaim(t *testing.T) {
	env := newTestEnv(t)
	env.answerBag("stored")
	p, _ := env.player()
	env.paidLap(p)
	env.pipeStart(p)
	if attributeInt(p, TicketAttribute) != 1 {
		t.Error("ticket cleared by the pipe start")
	}
	if attributeInt(p, RewardAttribute) != 1 {
		t.Error("reward cleared by the pipe start")
	}
	if attributeInt(p, StreakAttribute) != 0 {
		t.Errorf("streak = %d, want 0 (the Wiki resets it)", attributeInt(p, StreakAttribute))
	}
	giveItem(p, openBagID, 1)
	env.op(p, "Tag")
	if amountOf(p, ticketID) != 1 {
		t.Errorf("tickets = %d, want 1 (the finished lap still tags)", amountOf(p, ticketID))
	}
	if attributeInt(p, TicketAttribute) != 0 || attributeInt(p, RewardAttribute) != 0 {
		t.Error("claim not consumed by Tag")
	}
	// A pipe start with nothing pending leaves the streak.
	p2, _ := env.player()
	p2.SetAttribute(StreakAttribute, 5)
	env.pipeStart(p2)
	if attributeInt(p2, StreakAttribute) != 5 {
		t.Error("pipe start reset a streak with nothing pending")
	}
	// A different obstacle start is ignored.
	p2.SetAttribute(TicketAttribute, 1)
	env.d.onObstacleStart(&agility.ObstacleStartEvent{Player: p2, ObjectID: 999999, Success: true})
	if attributeInt(p2, StreakAttribute) != 5 {
		t.Error("another obstacle's start reset the streak")
	}
}

// TestTagFullInventory: with a full inventory the
// ticket joins its stack and no extra is awarded; with
// no ticket stack the ticket drops on the player's tile.
func TestTagFullInventory(t *testing.T) {
	env := newTestEnv(t)
	env.answerBag("stored")
	p, session := env.player()
	giveItem(p, openBagID, 1)
	giveItem(p, ticketID, 300)
	for p.Inventory().GetFreeSlots() > 0 {
		giveItem(p, logsID, 1)
	}
	p.SetAttribute(DepositAttribute, 1)
	env.lap(p)
	env.refreshes = 0
	env.op(p, "Tag")
	if amountOf(p, ticketID) != 301 {
		t.Errorf("tickets = %d, want 301 (the stack grew)", amountOf(p, ticketID))
	}
	if env.refreshes != 1 {
		t.Errorf("refreshes = %d, want 1", env.refreshes)
	}
	for _, extra := range env.d.tables.Extra {
		if amountOf(p, extra.ID) > 0 {
			t.Error("extra awarded with a full inventory")
		}
	}
	if strings.Contains(session.lastMessage(), "an extra") {
		t.Errorf("message = %q, want no extra mention", session.lastMessage())
	}

	// No stack to join: the ticket goes to the ground.
	p2, _ := env.player()
	for p2.Inventory().GetFreeSlots() > 0 {
		giveItem(p2, logsID, 1)
	}
	env.lap(p2)
	env.op(p2, "Tag")
	if amountOf(p2, ticketID) != 0 {
		t.Error("ticket squeezed into a full inventory")
	}
	if len(env.ground) != 1 {
		t.Fatalf("ground items = %v, want the dropped ticket", env.ground)
	}
	dropped := env.ground[0]
	if dropped.ItemID != ticketID || dropped.Amount != 1 || dropped.Owner != p2.Username || dropped.Position != p2.Location() {
		t.Errorf("dropped = id %d amt %d owner %q at %v, want the player's own ticket on their tile", dropped.ItemID, dropped.Amount, dropped.Owner, dropped.Position)
	}
}

// ---- Pay ----

// TestPayPromptFlow ports the TS Pay case: the prompt,
// "don't ask again", the bag gift, already-paid, and
// the poor box.
func TestPayPromptFlow(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player()
	giveItem(p, CoinsID, Fee)
	env.op(p, "Pay")
	if env.promptText != "Do you want to pay 150,000 coins to receive a reward after each lap?<br>You'll lose your payment if you leave the course." {
		t.Errorf("prompt = %q, want the payPrompt line", env.promptText)
	}
	var labels []string
	for i := 0; i+1 < len(env.prompt); i += 2 {
		if label, ok := env.prompt[i].(string); ok {
			labels = append(labels, label)
		}
	}
	if strings.Join(labels, "|") != "Yes.|Yes, and don't ask again.|No." {
		t.Errorf("prompt labels = %v, want Yes / don't-ask / No", labels)
	}
	env.choose(p, "Yes, and don't ask again.")
	if amountOf(p, CoinsID) != 0 {
		t.Errorf("coins = %d, want 0 after paying", amountOf(p, CoinsID))
	}
	if amountOf(p, closedBag) != 1 {
		t.Errorf("looting bags = %d, want the gifted closed bag", amountOf(p, closedBag))
	}
	if strings.Join(session.messages, "|") != "You have paid 150,000 coins to receive a reward after each lap.|You received <col=ef1020>a Looting bag</col> from the Agility dispenser." {
		t.Errorf("messages = %q, want paid + bagGiven", session.messages)
	}
	if session.varbits[8001] != 1 || session.varbits[8004] != 1 {
		t.Errorf("varbits deposit/warning = %d/%d, want 1/1", session.varbits[8001], session.varbits[8004])
	}
	env.op(p, "Pay")
	if session.lastBox() != "You have already paid 150,000 coins to receive a reward after each lap." {
		t.Errorf("box = %q, want alreadyPaid", session.lastBox())
	}

	poor, poorSession := env.player()
	poor.SetAttribute(PaymentWarningAttribute, 1)
	env.op(poor, "Pay")
	if poorSession.lastBox() != "You need 150,000 coins to pay to receive additional rewards." {
		t.Errorf("box = %q, want poor", poorSession.lastBox())
	}
}

// TestPayYesAndNo: plain Yes pays without setting the
// warning; No does nothing.
func TestPayYesAndNo(t *testing.T) {
	env := newTestEnv(t)
	p, _ := env.player()
	giveItem(p, CoinsID, Fee)
	env.op(p, "Pay")
	env.choose(p, "No.")
	if amountOf(p, CoinsID) != Fee || attributeInt(p, DepositAttribute) != 0 {
		t.Error("No still paid")
	}
	env.op(p, "Pay")
	env.choose(p, "Yes.")
	if attributeInt(p, DepositAttribute) != 1 {
		t.Error("Yes did not pay")
	}
	if attributeInt(p, PaymentWarningAttribute) != 0 {
		t.Error("plain Yes set the payment warning")
	}
}

// TestPayNoSecondBag: a bag in the bank counts as
// owned, so Pay gives no second one (the TS case).
func TestPayNoSecondBag(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player()
	p.Bank(0).SetItem(0, game.NewItem(closedBag, 1))
	giveItem(p, CoinsID, Fee)
	p.SetAttribute(PaymentWarningAttribute, 1)
	env.op(p, "Pay")
	if amountOf(p, closedBag) != 0 {
		t.Error("second looting bag given despite the banked one")
	}
	if strings.Join(session.messages, "|") != "You have paid 150,000 coins to receive a reward after each lap." {
		t.Errorf("messages = %q, want only the paid line", session.messages)
	}
	// A bag in the search tab does not count.
	p2, _ := env.player()
	p2.Bank(game.BankSearchTabIndex).SetItem(0, game.NewItem(closedBag, 1))
	giveItem(p2, CoinsID, Fee)
	p2.SetAttribute(PaymentWarningAttribute, 1)
	env.op(p2, "Pay")
	if amountOf(p2, closedBag) != 1 {
		t.Error("search-tab bag counted as owned; want a gifted bag")
	}
}

// TestPayNoSlot: a full inventory without a bag answers
// the noSlot box before any prompt.
func TestPayNoSlot(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player()
	giveItem(p, CoinsID, Fee)
	for p.Inventory().GetFreeSlots() > 0 {
		giveItem(p, logsID, 1)
	}
	env.op(p, "Pay")
	if session.lastBox() != "You need at least 1 free inventory slot before depositing coins." {
		t.Errorf("box = %q, want noSlot", session.lastBox())
	}
	if env.promptText != "" {
		t.Error("prompt shown despite the no-slot refusal")
	}
}

// ---- Redeem ----

// TestRedeem ports the TS Redeem case: the no-tickets
// box, the recorded lines, the XP, and the sound.
func TestRedeem(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player()
	env.op(p, "Redeem")
	if session.lastBox() != "You do not have any Wilderness agility tickets to redeem." {
		t.Errorf("box = %q, want noTickets", session.lastBox())
	}
	giveItem(p, ticketID, 1)
	env.op(p, "Redeem")
	if session.lastMessage() != "You redeem 1 Wilderness agility ticket and have been awarded 200 Agility XP!" {
		t.Errorf("message = %q, want redeemOne", session.lastMessage())
	}
	giveItem(p, ticketID, 3)
	env.op(p, "Redeem")
	if session.lastMessage() != "You redeem 3 Wilderness agility tickets and have been awarded 600 Agility XP!" {
		t.Errorf("message = %q, want redeemMany", session.lastMessage())
	}
	if got := p.Skills().Experience(game.SkillAgility); got != 800 {
		t.Errorf("Agility XP = %d, want 800 (200+600)", got)
	}
	if len(session.sounds) != 2 || session.sounds[0] != 2655 || session.sounds[1] != 2655 {
		t.Errorf("sounds = %v, want [2655 2655]", session.sounds)
	}
	if amountOf(p, ticketID) != 0 {
		t.Error("tickets left after Redeem")
	}
	// The en-US thousands separator at 101 tickets.
	giveItem(p, ticketID, 101)
	env.op(p, "Redeem")
	if session.lastMessage() != "You redeem 101 Wilderness agility tickets and have been awarded 23,230 Agility XP!" {
		t.Errorf("message = %q, want the 23,230 line", session.lastMessage())
	}
}

func TestFormatXP(t *testing.T) {
	for xp, want := range map[int]string{0: "0", 200: "200", 2000: "2,000", 23230: "23,230", 10500: "10,500", 1234567: "1,234,567"} {
		if got := formatXP(xp); got != want {
			t.Errorf("formatXP(%d) = %q, want %q", xp, got, want)
		}
	}
}

// ---- reward tiers & the clue ----

// TestRollRewardTiers ports the TS tier case: steel and
// mithril at 1-15, rune chainbodies and kiteshields only
// from 16, steel platebodies gone by 61.
func TestRollRewardTiers(t *testing.T) {
	env := newTestEnv(t)
	armourIDs := func(streak int) map[int]bool {
		ids := make(map[int]bool)
		// Sweep the roll across the weight range so every
		// weighted entry is reachable.
		for i := 0; i < 200; i++ {
			env.rand = float64(i) / 200.0
			loot := env.d.rollReward(streak)
			if len(loot) != 2 {
				t.Fatalf("rollReward(%d) = %v, want 2 entries", streak, loot)
			}
			ids[loot[1].ID] = true
			if loot[0].Amount < 1 {
				t.Errorf("resource amount = %d, want >= 1", loot[0].Amount)
			}
		}
		return ids
	}
	tier1 := armourIDs(1)
	if tier1[1113+50000] {
		t.Error("rune chainbody rolled at streak 1")
	}
	if !tier1[1119+50000] {
		t.Error("steel platebody never rolled at streak 1")
	}
	tier61 := armourIDs(61)
	if !tier61[1201+50000] {
		t.Error("rune kiteshield never rolled at streak 61")
	}
	if tier61[1119+50000] {
		t.Error("steel platebody rolled at streak 61")
	}
	// Resource amounts stay inside the tier range.
	env.rand = 0
	if loot := env.d.rollReward(1); loot[0].ID != 24592+50000 || loot[0].Amount != 3 {
		t.Errorf("roll 0 loot = %+v, want first resource at its low (3)", loot[0])
	}
	env.rand = 0.999
	if loot := env.d.rollReward(61); loot[0].ID != 24598+50000 || loot[0].Amount != 8 {
		t.Errorf("roll .999 loot = %+v, want last resource at its high (8)", loot[0])
	}
}

// TestClueServices ports the TS clue case: refused when
// the service says no (with a missed-clue emit), a
// scroll box when it resolves one, and the unanswered
// fallback (a carried scroll blocks, otherwise the plain
// scroll is awarded).
func TestClueServices(t *testing.T) {
	env := newTestEnv(t)
	env.answerBag("stored")
	env.rand = 0 // every clue roll succeeds

	missed := 0
	env.handlers[TreasureTrailsCanReceiveEventName] = func(payload any) {
		request := payload.(*TreasureTrailsCanReceiveRequest)
		no := false
		request.Allowed = &no
	}
	env.handlers[TreasureTrailsMissedClueEventName] = func(payload any) { missed++ }
	refused, _ := env.player()
	env.paidLap(refused)
	giveItem(refused, openBagID, 1)
	env.op(refused, "Tag")
	if amountOf(refused, ClueID) != 0 {
		t.Error("clue awarded despite the service refusal")
	}
	if missed != 1 {
		t.Errorf("missed-clue emits = %d, want 1", missed)
	}

	env.handlers[TreasureTrailsCanReceiveEventName] = func(payload any) {
		request := payload.(*TreasureTrailsCanReceiveRequest)
		yes := true
		request.Allowed = &yes
	}
	env.handlers[TreasureTrailsClueItemEventName] = func(payload any) {
		request := payload.(*TreasureTrailsClueItemRequest)
		request.ItemID = scrollBox
		request.Box = true
	}
	boxed, _ := env.player()
	env.paidLap(boxed)
	giveItem(boxed, openBagID, 1)
	env.op(boxed, "Tag")
	if amountOf(boxed, scrollBox) != 1 || amountOf(boxed, ClueID) != 0 {
		t.Errorf("boxed clue = box %d scroll %d, want 1/0", amountOf(boxed, scrollBox), amountOf(boxed, ClueID))
	}

	// Unanswered: the carried-scroll fallback applies.
	delete(env.handlers, TreasureTrailsCanReceiveEventName)
	delete(env.handlers, TreasureTrailsClueItemEventName)
	holder, _ := env.player()
	env.paidLap(holder)
	giveItem(holder, openBagID, 1)
	giveItem(holder, ClueID, 1)
	env.op(holder, "Tag")
	if amountOf(holder, ClueID) != 1 {
		t.Errorf("holder scrolls = %d, want 1 (the fallback blocked a second)", amountOf(holder, ClueID))
	}
	fresh, _ := env.player()
	env.paidLap(fresh)
	giveItem(fresh, openBagID, 1)
	env.op(fresh, "Tag")
	if amountOf(fresh, ClueID) != 1 {
		t.Errorf("fresh scrolls = %d, want the plain medium scroll", amountOf(fresh, ClueID))
	}
}

// TestClueTakesLastSlot ports the Wiki slot case: with
// one slot left the clue takes it, not the extra.
func TestClueTakesLastSlot(t *testing.T) {
	env := newTestEnv(t)
	env.answerBag("stored")
	env.rand = 0
	env.handlers[TreasureTrailsCanReceiveEventName] = func(payload any) {
		request := payload.(*TreasureTrailsCanReceiveRequest)
		yes := true
		request.Allowed = &yes
	}
	p, session := env.player()
	env.paidLap(p)
	giveItem(p, openBagID, 1)
	giveItem(p, ticketID, 1)
	for p.Inventory().GetFreeSlots() > 1 {
		giveItem(p, logsID, 1)
	}
	env.op(p, "Tag")
	if amountOf(p, ClueID) != 1 {
		t.Errorf("scrolls = %d, want 1 (carried, not dropped)", amountOf(p, ClueID))
	}
	if p.Inventory().GetFreeSlots() != 0 {
		t.Errorf("free slots = %d, want 0 (the clue took the last one)", p.Inventory().GetFreeSlots())
	}
	if strings.Contains(session.lastMessage(), "an extra") {
		t.Errorf("message = %q, want no extra without a slot for it", session.lastMessage())
	}
	if len(env.ground) != 0 {
		t.Errorf("ground = %v, want nothing dropped", env.ground)
	}
}

// TestClueChanceRingOfWealth: a worn ring of wealth (i)
// halves the clue denominator.
func TestClueChanceRingOfWealth(t *testing.T) {
	env := newTestEnv(t)
	p, _ := env.player()
	if got := clueChance(p); got != 40 {
		t.Errorf("clueChance = %d, want 40 bare", got)
	}
	p.Equipment().Set(game.RingSlot, game.NewItem(ringWealth, 1))
	if got := clueChance(p); got != 20 {
		t.Errorf("clueChance = %d, want 20 with the ring", got)
	}
	p.Equipment().Set(game.RingSlot, game.NewItem(20790, 1))
	if got := clueChance(p); got != 20 {
		t.Errorf("clueChance = %d, want 20 with the (i5)", got)
	}
	// Roll 0.03: floor(0.03*40)=1 misses, floor(0.03*20)=0 hits.
	env.rand = 0.03
	p.Equipment().Set(game.RingSlot, game.NewItem(-1, 0))
	if got := env.d.rollClue(p); got != 0 {
		t.Errorf("rollClue bare = %d, want 0 at 0.03", got)
	}
	p.Equipment().Set(game.RingSlot, game.NewItem(ringWealth, 1))
	if got := env.d.rollClue(p); got != ClueID {
		t.Errorf("rollClue with ring = %d, want the scroll at 0.03", got)
	}
}

// ---- forfeit, watcher, login/logout ----

// TestForfeitOnLeaving ports the TS leaving case: the
// course dungeon keeps the payment; leaving loses the
// payment, reward and streak, not the ticket; logout
// takes 10 off the streak.
func TestForfeitOnLeaving(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player()
	env.paidLap(p)
	for _, at := range []game.Location{{X: 3005, Y: 10357, Z: 0}, {X: 3000, Y: 10345, Z: 0}} {
		p.SetLocation(at)
		env.runTicks(2)
		if attributeInt(p, DepositAttribute) != 1 {
			t.Fatalf("deposit lost in the course dungeon at %v", at)
		}
		if attributeInt(p, RewardAttribute) != 1 {
			t.Fatalf("reward lost in the course dungeon at %v", at)
		}
	}
	// The course edges: Z must be 0, X/Y inside.
	for _, at := range []game.Location{{X: 2988, Y: 3931, Z: 0}, {X: 3009, Y: 3966, Z: 0}, {X: 3000, Y: 10366, Z: 0}} {
		if !onCourse(at) {
			t.Errorf("onCourse(%v) = false, want true", at)
		}
	}
	for _, at := range []game.Location{{X: 2987, Y: 3950, Z: 0}, {X: 3000, Y: 3967, Z: 0}, {X: 3000, Y: 3950, Z: 1}, {X: 3000, Y: 10367, Z: 0}} {
		if onCourse(at) {
			t.Errorf("onCourse(%v) = true, want false", at)
		}
	}
	p.SetLocation(game.Location{X: 2998, Y: 3916, Z: 0})
	env.runTicks(2)
	if session.varbits[8001] != 0 || session.varbits[8002] != 0 || session.varbits[8005] != 0 {
		t.Errorf("varbits after leaving = deposit %d reward %d streak %d, want 0/0/0", session.varbits[8001], session.varbits[8002], session.varbits[8005])
	}
	if attributeInt(p, TicketAttribute) != 1 {
		t.Error("ticket lost on leaving; it stays")
	}
	q, _ := env.player()
	q.SetAttribute(StreakAttribute, 14)
	env.d.logout(&plugins.PlayerLogoutEvent{Player: q})
	if attributeInt(q, StreakAttribute) != 4 {
		t.Errorf("streak after logout = %d, want 4 (14-10)", attributeInt(q, StreakAttribute))
	}
}

// TestWatcherLifecycle ports the TS watch case: the
// watch runs only while someone has paid.
func TestWatcherLifecycle(t *testing.T) {
	env := newTestEnv(t)
	if env.d.isWatching() {
		t.Fatal("watching before anyone paid")
	}
	first, _ := env.player()
	second, _ := env.player()
	for _, p := range []*game.Player{first, second} {
		giveItem(p, CoinsID, Fee)
		p.SetAttribute(PaymentWarningAttribute, 1)
		env.op(p, "Pay")
	}
	if !env.d.isWatching() {
		t.Fatal("not watching after two Pays")
	}
	first.SetLocation(game.Location{X: 2998, Y: 3916, Z: 0})
	second.SetLocation(game.Location{X: 2998, Y: 3916, Z: 0})
	env.runTicks(3)
	if env.d.isWatching() {
		t.Error("still watching with nobody paid")
	}
	again, _ := env.player()
	giveItem(again, CoinsID, Fee)
	again.SetAttribute(PaymentWarningAttribute, 1)
	env.op(again, "Pay")
	if !env.d.isWatching() {
		t.Fatal("not watching again after the next Pay")
	}
	again.SetLocation(game.Location{X: 2998, Y: 3916, Z: 0})
	env.runTicks(3)
	if attributeInt(again, DepositAttribute) != 0 {
		t.Error("the restarted watch did not forfeit on leaving")
	}
	// An unregistered paid player drops out of the watch
	// without a forfeit write.
	gone, _ := env.player()
	giveItem(gone, CoinsID, Fee)
	gone.SetAttribute(PaymentWarningAttribute, 1)
	env.op(gone, "Pay")
	gone.SetRegistered(false)
	env.runTicks(3)
	if env.d.isWatching() {
		t.Error("watch kept running for an unregistered player")
	}
	if attributeInt(gone, DepositAttribute) != 1 {
		t.Error("unregistered player forfeited; the watch only drops them")
	}
}

// TestLoginRestore: login resends the nonzero varbits
// and resumes the watch for a paid player.
func TestLoginRestore(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player()
	p.SetAttribute(DepositAttribute, 1)
	p.SetAttribute(TicketAttribute, 1)
	p.SetAttribute(StreakAttribute, 9)
	env.d.login(&plugins.PlayerLoginEvent{Player: p})
	if session.varbits[8001] != 1 || session.varbits[8003] != 1 || session.varbits[8005] != 9 {
		t.Errorf("varbits = %v, want deposit/ticket/streak resent", session.varbits)
	}
	if _, sent := session.varbits[8002]; sent {
		t.Error("zero reward varbit resent; only nonzero states send")
	}
	if !env.d.isWatching() {
		t.Fatal("login did not resume the watch for a paid player")
	}
	p.SetLocation(game.Location{X: 2998, Y: 3916, Z: 0})
	env.runTicks(3)
	if attributeInt(p, DepositAttribute) != 0 {
		t.Error("resumed watch did not forfeit on leaving")
	}
	// An unpaid login starts no watch.
	env2 := newTestEnv(t)
	p2, _ := env2.player()
	env2.d.login(&plugins.PlayerLoginEvent{Player: p2})
	if env2.d.isWatching() {
		t.Error("unpaid login started the watch")
	}
}
