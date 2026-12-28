package consumables

// Test fixtures: a recording session, a hub harness with a
// recorder plugin answering the unanswered-by-design
// emits on demand, hand-built tables over a fake item
// index (real potion ids and names from potionids.go,
// synthetic food ids by name), and player/tick helpers.
// The seed-cache tests in food_test.go and
// potions_test.go cover LoadFromCache itself.

import (
	"fmt"
	"io"
	"log"
	"sort"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- fake session ----

type typedMessage struct {
	chatType int
	message  string
}

type clientScript struct {
	id   int
	args []int
}

type cameraShake struct {
	slot, randomAmplitude, sineAmplitude, sineFrequency int
}

type runEnergySend struct {
	units, weightKg, staminaTicks int
	running                       bool
}

type fakeSession struct {
	game.SessionPort
	messages  []string
	typed     []typedMessage
	sounds    []int
	scripts   []clientScript
	varbits   map[int]int
	varpSends [][2]int
	shakes    []cameraShake
	resets    int
	removals  int
	energy    []runEnergySend
}

func newFakeSession() *fakeSession {
	return &fakeSession{varbits: map[int]int{}}
}

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, typedMessage{chatType: chatType, message: message})
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {}
func (s *fakeSession) SendClientScript(scriptID int, args ...game.ClientScriptArg) {
	script := clientScript{id: scriptID}
	for _, arg := range args {
		if !arg.IsString() {
			script.args = append(script.args, arg.IntValue())
		}
	}
	s.scripts = append(s.scripts, script)
}
func (s *fakeSession) SendInterfaceRemoval() { s.removals++ }
func (s *fakeSession) SendVarbit(id, value int) {
	s.varbits[id] = value
}
func (s *fakeSession) GetVarbit(id int) int { return s.varbits[id] }
func (s *fakeSession) SendVarp(id, value int) {
	s.varpSends = append(s.varpSends, [2]int{id, value})
}
func (s *fakeSession) SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int) {
	s.shakes = append(s.shakes, cameraShake{slot, randomAmplitude, sineAmplitude, sineFrequency})
}
func (s *fakeSession) SendCameraReset() { s.resets++ }
func (s *fakeSession) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
	s.energy = append(s.energy, runEnergySend{units, weightKg, staminaTicks, running})
}

func (s *fakeSession) hasMessage(want string) bool {
	for _, m := range s.messages {
		if m == want {
			return true
		}
	}
	return false
}

func (s *fakeSession) countMessage(want string) int {
	n := 0
	for _, m := range s.messages {
		if m == want {
			n++
		}
	}
	return n
}

func (s *fakeSession) hasSpam(want string) bool {
	for _, m := range s.typed {
		if m.chatType == spamChatType && m.message == want {
			return true
		}
	}
	return false
}

func (s *fakeSession) countSpam(want string) int {
	n := 0
	for _, m := range s.typed {
		if m.chatType == spamChatType && m.message == want {
			n++
		}
	}
	return n
}

func (s *fakeSession) hasSound(id int) bool {
	for _, got := range s.sounds {
		if got == id {
			return true
		}
	}
	return false
}

func (s *fakeSession) lastScript(id int) (clientScript, bool) {
	for i := len(s.scripts) - 1; i >= 0; i-- {
		if s.scripts[i].id == id {
			return s.scripts[i], true
		}
	}
	return clientScript{}, false
}

// ---- harness ----

type emittedEvent struct {
	name    string
	payload any
}

type harness struct {
	t     *testing.T
	s     *state
	hub   *plugins.Hub
	tasks *game.TaskManager

	now       int64
	cycle     int64
	randValue float64

	emitted []emittedEvent

	// Recorder answers (nil/false = unanswered).
	canEatAnswer   *bool
	canDrinkAnswer *bool
	areaInside     map[string]bool
	areaMessage    string
	skillcapePerk  bool
	boostDecay     *bool
	boostHeld      map[int]bool
	validateDrink  func(*PotionsValidateDrinkRequest)
	staminaEffect  func(*PotionsStaminaEffectRequest)
	parasiteActive bool
	cureHandled    bool
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{
		t:          t,
		now:        1_000_000,
		cycle:      100,
		randValue:  0.5,
		areaInside: map[string]bool{},
		boostHeld:  map[int]bool{},
	}
	s := newState()
	s.now = func() int64 { return h.now }
	s.rand = func() float64 { return h.randValue }
	s.tables = buildTestTables(t, s)
	h.s = s
	h.tasks = game.NewTaskManager()

	recorder := plugins.Plugin{
		Name: "Recorder",
		Register: func(api *plugins.Api) {
			api.OnCanEat(func(ev *plugins.CanEatEvent) {
				if h.canEatAnswer != nil {
					ev.Allow = h.canEatAnswer
				}
			})
			api.OnCanDrink(func(ev *plugins.CanDrinkEvent) {
				if h.canDrinkAnswer != nil {
					ev.Allow = h.canDrinkAnswer
				}
			})
			for _, name := range []string{"food:eaten", "food:delayed-heal", "potions:drunk", "potions:apply-stamina"} {
				name := name
				api.OnCustomEvent(name, func(payload any) {
					h.emitted = append(h.emitted, emittedEvent{name: name, payload: payload})
				})
			}
			api.OnCustomEvent("food:area", func(payload any) {
				if req, ok := payload.(*FoodAreaRequest); ok {
					req.Inside = h.areaInside[req.Area]
					if h.areaMessage != "" {
						req.Message = h.areaMessage
					}
				}
			})
			api.OnCustomEvent("potions:area", func(payload any) {
				if req, ok := payload.(*PotionsAreaRequest); ok {
					req.Inside = h.areaInside[req.Area]
				}
			})
			api.OnCustomEvent("skillcape:has-perk", func(payload any) {
				if req, ok := payload.(*SkillcapePerkRequest); ok {
					req.Result = h.skillcapePerk
				}
			})
			api.OnCustomEvent("stats:boost-decay", func(payload any) {
				if req, ok := payload.(*BoostDecayRequest); ok && h.boostDecay != nil {
					req.Allowed = *h.boostDecay
				}
			})
			api.OnCustomEvent("stats:boost-held", func(payload any) {
				if req, ok := payload.(*BoostHeldRequest); ok {
					for skill, held := range h.boostHeld {
						if held {
							req.Held[skill] = true
						}
					}
				}
			})
			api.OnCustomEvent("potions:validate-drink", func(payload any) {
				if req, ok := payload.(*PotionsValidateDrinkRequest); ok && h.validateDrink != nil {
					h.validateDrink(req)
				}
			})
			api.OnCustomEvent("potions:stamina-effect", func(payload any) {
				if req, ok := payload.(*PotionsStaminaEffectRequest); ok && h.staminaEffect != nil {
					h.staminaEffect(req)
				}
			})
			api.OnCustomEvent("nightmare:parasite-orb-eligible", func(payload any) {
				if req, ok := payload.(*ParasiteOrbRequest); ok {
					req.Active = h.parasiteActive
				}
			})
			api.OnCustomEvent("poison:cure-from-orb", func(payload any) {
				if req, ok := payload.(*CureFromOrbRequest); ok {
					req.Handled = h.cureHandled
				}
			})
		},
	}
	hub := plugins.NewHub(
		[]plugins.Plugin{s.foodPlugin(), s.potionsPlugin(), recorder},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true},
	)
	hub.SetTaskManager(h.tasks)
	hub.SetCycleSource(func() int64 { return h.cycle })
	hub.Load()
	h.hub = hub
	game.SetCombatCycleSource(func() int64 { return h.cycle })
	t.Cleanup(func() { game.SetCombatCycleSource(nil) })
	return h
}

// emittedFind returns the payloads of one event name.
func (h *harness) emittedFind(name string) []any {
	var out []any
	for _, ev := range h.emitted {
		if ev.name == name {
			out = append(out, ev.payload)
		}
	}
	return out
}

// player builds a registered player with a fake session.
func (h *harness) player(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	sess := newFakeSession()
	p.Session = sess
	return p, sess
}

// tick advances the world one tick: tasks, timers, hit
// queues and the player-process processors.
func (h *harness) tick(players ...*game.Player) {
	h.cycle++
	h.now += 600
	h.tasks.Process(h.cycle)
	for _, p := range players {
		p.ProcessTimers(h.cycle)
		p.GetCombat().HitQueue().Process(h.cycle)
		h.hub.EmitPlayerProcess(&plugins.PlayerProcessEvent{Player: p})
	}
}

// process runs only the player-process processors.
func (h *harness) process(p *game.Player) {
	h.hub.EmitPlayerProcess(&plugins.PlayerProcessEvent{Player: p})
}

// applyHits drains the player's hit queue at a fresh cycle.
func (h *harness) applyHits(p *game.Player) {
	h.cycle++
	p.GetCombat().HitQueue().Process(h.cycle)
}

// ---- skills / inventory helpers ----

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetMaxLevel(skill, level)
	p.Skills().SetCurrentLevels(skill, level)
}

func setCurrent(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevels(skill, level)
}

// maxed sets every skill to 99/99.
func maxed(p *game.Player) {
	for skill := 0; skill < game.SkillCount; skill++ {
		setLevel(p, skill, 99)
	}
}

func current(p *game.Player, skill int) int { return p.Skills().CurrentLevel(skill) }

// give puts one item in the first free slot and returns it.
func give(t *testing.T, p *game.Player, id int) int {
	t.Helper()
	for slot, item := range p.Inventory().Items() {
		if !item.IsValid() {
			p.Inventory().SetItem(slot, game.NewItem(id, 1))
			return slot
		}
	}
	t.Fatalf("inventory full giving %d", id)
	return -1
}

func slotOf(p *game.Player, id int) int {
	for slot, item := range p.Inventory().Items() {
		if item.IsValid() && item.ID() == id {
			return slot
		}
	}
	return -1
}

func itemAt(p *game.Player, slot int) int {
	item := p.Inventory().Get(slot)
	if !item.IsValid() {
		return -1
	}
	return item.ID()
}

// eatEvent builds an eat click (first op).
func eatEvent(p *game.Player, id, slot int) *plugins.PluginItemActionEvent {
	return &plugins.PluginItemActionEvent{
		Player: p, InterfaceID: game.InventoryInterfaceID,
		ItemID: id, Slot: slot, ClickType: 1, Option: "Eat",
	}
}

// foodID resolves a food name's first test id.
func (h *harness) foodID(name string) int {
	ids := h.s.tables.idsByName[name]
	if len(ids) == 0 {
		h.t.Fatalf("no test id for food %q", name)
	}
	return ids[0]
}

// eat drives the eat handler for the item in slot.
func (h *harness) eat(p *game.Player, slot int) *plugins.PluginItemActionEvent {
	ev := eatEvent(p, itemAt(p, slot), slot)
	h.s.eat(ev)
	return ev
}

// drink drives the first-action drink handler.
func (h *harness) drink(p *game.Player, slot int) bool {
	return h.s.handlePotionDrink(p, itemAt(p, slot), slot)
}

// ---- test tables ----

type fakeItemDef struct {
	name    string
	actions []string
	noted   bool
}

// buildTestTables mirrors LoadFromCache's indexing over a
// fake item index: foods get synthetic ids by name (bite
// order preserved), potions keep their real ids and
// generated display names.
func buildTestTables(t *testing.T, s *state) *Tables {
	t.Helper()
	tables := &Tables{
		foodsByName:       map[string]foodRef{},
		foodsByID:         map[int]foodRef{},
		idsByName:         map[string][]int{},
		nameByID:          map[int]string{},
		actionsByID:       map[int][]string{},
		notedByID:         map[int]bool{},
		potionByID:        map[int]*potionEntry{},
		doseFamilies:      map[int]*doseFamily{},
		emptyableVials:    map[int]bool{},
		prayerRegenVarbit: 12345,
		orbComponents:     []int{424242},
	}
	items := map[int]fakeItemDef{}
	nextID := 900000
	assign := func(name string, actions []string) int {
		id := nextID
		nextID++
		items[id] = fakeItemDef{name: name, actions: actions}
		return id
	}

	// Foods.
	for i := range foodRows {
		food := &foodRows[i]
		option := food.Option
		if option == "" {
			option = "Eat"
		}
		actions := []string{option}
		if food.ItemID != 0 {
			tables.foodsByID[food.ItemID] = foodRef{food: food, bite: 0}
			items[food.ItemID] = fakeItemDef{name: food.Name, actions: actions}
			continue
		}
		names := food.Bites
		if len(names) == 0 {
			names = []string{food.Name}
		}
		for bite, name := range names {
			tables.foodsByName[name] = foodRef{food: food, bite: bite}
		}
		if food.BiteCount > 0 {
			for n := 0; n < food.BiteCount; n++ {
				assign(food.Name, actions)
			}
		} else {
			for _, name := range names {
				assign(name, actions)
			}
		}
		if food.Leaves != "" {
			assign(food.Leaves, []string{""})
		}
	}
	// Potions: real ids, generated display names.
	for id, name := range potionItemNames {
		actions := []string{"Drink", "Empty"}
		items[id] = fakeItemDef{name: name, actions: actions}
	}
	// Karamjan rum's Drink is its sixth op.
	for _, key := range []string{"KARAMJAN_RUM", "RUM_5"} {
		if id := itemID(key); id > 0 {
			def := items[id]
			def.actions = []string{"", "", "", "", "", "Drink"}
			items[id] = def
		}
	}
	// Emptyable filled vials (synthetic ids).
	for _, name := range []string{"Vial of water", "Vial of coconut milk", "Vial of blood"} {
		id := assign(name, []string{"Empty"})
		tables.emptyableVials[id] = true
	}
	tables.vialEmptyID = itemID("VIAL")

	// Index the fake items.
	var ids []int
	for id := range items {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	wanted := map[string]bool{}
	for name := range tables.foodsByName {
		wanted[name] = true
	}
	for i := range foodRows {
		if foodRows[i].Leaves != "" {
			wanted[foodRows[i].Leaves] = true
		}
	}
	for _, id := range ids {
		def := items[id]
		tables.nameByID[id] = def.name
		actions := make([]string, 5)
		copy(actions, def.actions)
		if len(def.actions) > 5 {
			actions = def.actions
		}
		tables.actionsByID[id] = actions
		tables.notedByID[id] = def.noted
		if wanted[def.name] {
			tables.idsByName[def.name] = append(tables.idsByName[def.name], id)
		}
	}

	// The potion registry + dose families (enum semantics
	// over the registered chains).
	s.registerAllPotions(tables)
	for _, potion := range tables.potions {
		for _, entry := range potion.entries {
			if potion.emptyItemID <= 0 {
				continue
			}
			var byDose [5]int
			for d := range byDose {
				byDose[d] = -1
			}
			byDose[0] = potion.emptyItemID
			for i, id := range entry.chain {
				byDose[len(entry.chain)-i] = id
			}
			tables.doseFamilies[entry.itemID] = &doseFamily{
				key:    fmt.Sprintf("chain:%d", entry.chain[0]),
				byDose: byDose,
				doses:  entry.doses,
				max:    len(entry.chain),
			}
		}
	}
	return tables
}

// seedCachePath is the rev-242 seed cache the load tests
// read (skipped when absent).
const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// upstreamItems is the upstream items plugin directory.
const upstreamItems = "/home/hatch/tsps-bfd81e3/server/plugins/items"

// describeSkills renders the skills a failure cares about.
func describeSkills(p *game.Player, skills ...int) string {
	var parts []string
	for _, skill := range skills {
		parts = append(parts, fmt.Sprintf("%s=%d/%d", skillName(skill),
			p.Skills().CurrentLevel(skill), p.Skills().MaxLevel(skill)))
	}
	return strings.Join(parts, " ")
}
