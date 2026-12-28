package upstreamdelta

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch6a-prefixed) ---

type batch6aPrompt struct {
	title  string
	labels []string
	picks  []plugins.PromptCallback
}

type batch6aHarness struct {
	state   *batch6aState
	prompts []batch6aPrompt
	sounds  []int
	elite   bool
}

func batch6aNewHarness() *batch6aHarness {
	h := &batch6aHarness{state: newBatch6aState()}
	h.state.litFurnaceID = 4242
	h.state.yohnusID = 5151
	h.state.promptFn = func(_ *game.Player, title string, pairs ...any) bool {
		prompt := batch6aPrompt{title: title}
		for i := 0; i+1 < len(pairs); i += 2 {
			label, _ := pairs[i].(string)
			pick, _ := pairs[i+1].(plugins.PromptCallback)
			prompt.labels = append(prompt.labels, label)
			prompt.picks = append(prompt.picks, pick)
		}
		h.prompts = append(h.prompts, prompt)
		return true
	}
	h.state.soundFn = func(_ *game.Player, soundID int) {
		h.sounds = append(h.sounds, soundID)
	}
	h.state.emit = func(name string, payload any) {
		if name == batch6aDiaryCompleteName {
			if req, ok := payload.(*batch6aDiaryCompleteRequest); ok {
				if req.Diary != "karamja" || req.Tier != "elite" {
					panic("diary query " + req.Diary + "/" + req.Tier)
				}
				req.Complete = h.elite
			}
		}
	}
	return h
}

func (h *batch6aHarness) pick(t *testing.T, player *game.Player, index int) {
	t.Helper()
	if len(h.prompts) == 0 {
		t.Fatal("no prompt shown")
	}
	prompt := h.prompts[len(h.prompts)-1]
	if index >= len(prompt.picks) {
		t.Fatalf("prompt %q has %d options, pick %d", prompt.title, len(prompt.labels), index)
	}
	prompt.picks[index](player, index, prompt.labels[index])
}

type batch6aFakeDef struct{ id int }

func (d batch6aFakeDef) ID() int                   { return d.id }
func (d batch6aFakeDef) Name() string              { return "Furnace" }
func (d batch6aFakeDef) SizeX() int                { return 2 }
func (d batch6aFakeDef) SizeY() int                { return 2 }
func (d batch6aFakeDef) BlockingMask() int         { return 0 }
func (d batch6aFakeDef) Interactions() []string    { return []string{"Smelt", "Coffer"} }
func (d batch6aFakeDef) IsClippedDecoration() bool { return false }

func batch6aPlayer(coffer, coins int) (*game.Player, *batch5cSession) {
	player, sess := batch5cPlayer()
	player.SetAttribute(batch6aCofferAttribute, coffer)
	if coins > 0 {
		player.Inventory().SetItem(0, game.NewItem(batch6aCoinsID, coins))
	}
	return player, sess
}

func batch6aSmeltEvent(player *game.Player, defID int) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: player, ObjectID: 9999, ClickType: 1,
		Option: "smelt", HasOption: true, Definition: batch6aFakeDef{id: defID},
	}
}

func TestBatch6AMetadata(t *testing.T) {
	if ShiloFurnacePlugin.Name != "ShiloFurnace" || !ShiloFurnacePlugin.Members ||
		ShiloFurnacePlugin.Register == nil || ShiloFurnacePlugin.Description == "" {
		t.Fatalf("ShiloFurnace plugin %+v", ShiloFurnacePlugin)
	}
	if NpcChatterPlugin.Name != "NpcChatter" || NpcChatterPlugin.Members ||
		NpcChatterPlugin.Register == nil || NpcChatterPlugin.Description == "" {
		t.Fatalf("NpcChatter plugin %+v", NpcChatterPlugin)
	}
	if len(batch6aSkipNpcs) != 121 || len(batch6aSkipLines) != 12 {
		t.Fatalf("skip tables %d/%d, want 121/12", len(batch6aSkipNpcs), len(batch6aSkipLines))
	}
	seen := map[string]bool{}
	for _, name := range batch6aSkipNpcs {
		if seen[name] {
			t.Fatalf("duplicate skip npc %q", name)
		}
		seen[name] = true
	}
}

// --- ShiloFurnace ---

func TestBatch6ASmeltFeePrompt(t *testing.T) {
	h := batch6aNewHarness()
	player, sess := batch6aPlayer(100, 0)
	reruns := 0
	h.state.emitObjectFn = func(event *plugins.ObjectInteractionEvent) bool {
		reruns++
		// The paid click passes the gate again untouched.
		h.state.batch6aGateSmelt(event)
		if event.Handled {
			t.Error("paid rerun was claimed by the gate")
		}
		return true
	}
	event := batch6aSmeltEvent(player, 4242)
	h.state.batch6aGateSmelt(event)
	if !event.Handled || reruns != 0 || len(h.prompts) != 1 {
		t.Fatalf("handled=%v reruns=%d prompts=%d", event.Handled, reruns, len(h.prompts))
	}
	prompt := h.prompts[0]
	if prompt.title != "Furnace coffer: 100 coins" || len(prompt.labels) != 3 ||
		prompt.labels[0] != "Pay 20 coins to use the furnace." ||
		prompt.labels[1] != "Pay 20 coins and don't ask again." ||
		prompt.labels[2] != "Cancel." {
		t.Fatalf("prompt %+v", prompt)
	}
	h.pick(t, player, 0)
	if reruns != 1 || batch6aCofferOf(player) != 80 {
		t.Fatalf("reruns=%d coffer=%d, want 1/80", reruns, batch6aCofferOf(player))
	}
	if sess.removals == 0 {
		t.Fatal("chatbox not closed on pay")
	}
	// Cancel charges nothing and does not rerun.
	event = batch6aSmeltEvent(player, 4242)
	h.state.batch6aGateSmelt(event)
	h.pick(t, player, 2)
	if reruns != 1 || batch6aCofferOf(player) != 80 {
		t.Fatalf("after cancel reruns=%d coffer=%d", reruns, batch6aCofferOf(player))
	}
	// Don't-ask-again sticks, then Smelt charges directly
	// and names what is left.
	event = batch6aSmeltEvent(player, 4242)
	h.state.batch6aGateSmelt(event)
	h.pick(t, player, 1)
	if dontAsk, _ := player.GetAttribute(batch6aDontAskAttribute).(bool); !dontAsk {
		t.Fatal("dont-ask attribute not set")
	}
	if batch6aCofferOf(player) != 60 || reruns != 2 {
		t.Fatalf("coffer=%d reruns=%d, want 60/2", batch6aCofferOf(player), reruns)
	}
	event = batch6aSmeltEvent(player, 4242)
	h.state.batch6aGateSmelt(event)
	if !event.Handled || len(h.prompts) != 3 || reruns != 3 || batch6aCofferOf(player) != 40 {
		t.Fatalf("dont-ask smelt handled=%v prompts=%d reruns=%d coffer=%d",
			event.Handled, len(h.prompts), reruns, batch6aCofferOf(player))
	}
	if !sess.has("Your coffer contains 40 coins, enough for 2 more furnace uses.") {
		t.Fatalf("messages %v", sess.messages)
	}
	// The last use empties the coffer with the red line.
	h.state.batch6aGateSmelt(batch6aSmeltEvent(player, 4242))
	h.state.batch6aGateSmelt(batch6aSmeltEvent(player, 4242))
	if batch6aCofferOf(player) != 0 || !sess.has(batch6aEmptiedMessage) {
		t.Fatalf("coffer=%d messages %v", batch6aCofferOf(player), sess.messages)
	}
}

func TestBatch6AGatePasses(t *testing.T) {
	h := batch6aNewHarness()
	player, _ := batch6aPlayer(0, 0)
	// Another furnace, another option, unresolved ids: all pass.
	other := batch6aSmeltEvent(player, 7777)
	h.state.batch6aGateSmelt(other)
	coffer := batch6aSmeltEvent(player, 4242)
	coffer.Option = "coffer"
	h.state.batch6aGateSmelt(coffer)
	h.state.litFurnaceID = -1
	unresolved := batch6aSmeltEvent(player, 4242)
	h.state.batch6aGateSmelt(unresolved)
	if other.Handled || coffer.Handled || unresolved.Handled || len(h.prompts) != 0 {
		t.Fatalf("handled %v/%v/%v prompts %d", other.Handled, coffer.Handled, unresolved.Handled, len(h.prompts))
	}
	// Elite Karamja: free, no prompt, no charge.
	h.state.litFurnaceID = 4242
	h.elite = true
	player.SetAttribute(batch6aCofferAttribute, 100)
	reruns := 0
	h.state.emitObjectFn = func(*plugins.ObjectInteractionEvent) bool { reruns++; return true }
	event := batch6aSmeltEvent(player, 4242)
	h.state.batch6aGateSmelt(event)
	if !event.Handled || reruns != 1 || batch6aCofferOf(player) != 100 || len(h.prompts) != 0 {
		t.Fatalf("elite handled=%v reruns=%d coffer=%d prompts=%d",
			event.Handled, reruns, batch6aCofferOf(player), len(h.prompts))
	}
}

func TestBatch6ATopUp(t *testing.T) {
	h := batch6aNewHarness()
	player, _ := batch6aPlayer(0, 55)
	reruns := 0
	h.state.emitObjectFn = func(*plugins.ObjectInteractionEvent) bool { reruns++; return true }
	h.state.batch6aGateSmelt(batch6aSmeltEvent(player, 4242))
	prompt := h.prompts[0]
	if prompt.title != batch6aEmptyTitle || len(prompt.labels) != 3 ||
		prompt.labels[0] != "Add one use: 20 coins" ||
		prompt.labels[1] != "Add 2 uses: 40 coins" || prompt.labels[2] != "Cancel" {
		t.Fatalf("prompt %+v", prompt)
	}
	h.pick(t, player, 1)
	// 40 deposited, 20 charged: coffer 20, 15 coins left.
	if reruns != 1 || batch6aCofferOf(player) != 20 || batch6aCoinsOf(player) != 15 {
		t.Fatalf("reruns=%d coffer=%d coins=%d", reruns, batch6aCofferOf(player), batch6aCoinsOf(player))
	}
	if len(h.sounds) != 1 || h.sounds[0] != batch6aCoinsSound {
		t.Fatalf("sounds %v", h.sounds)
	}
	// One use's coins: no second line.
	player2, _ := batch6aPlayer(0, 20)
	h.state.batch6aGateSmelt(batch6aSmeltEvent(player2, 4242))
	if labels := h.prompts[len(h.prompts)-1].labels; len(labels) != 2 {
		t.Fatalf("one-use labels %v", labels)
	}
	h.pick(t, player2, 0)
	if batch6aCofferOf(player2) != 0 || batch6aCoinsOf(player2) != 0 {
		t.Fatalf("coffer=%d coins=%d", batch6aCofferOf(player2), batch6aCoinsOf(player2))
	}
	// No coins at all: Yohnus refuses in dialogue.
	player3, sess3 := batch6aPlayer(0, 10)
	promptsBefore := len(h.prompts)
	h.state.batch6aGateSmelt(batch6aSmeltEvent(player3, 4242))
	if len(h.prompts) != promptsBefore {
		t.Fatal("prompt shown with no coins for a use")
	}
	if !strings.Contains(strings.Join(sess3.strings, " "), "Sorry Bwana") {
		t.Fatalf("dialogue strings %v messages %v", sess3.strings, sess3.messages)
	}
	// A part-filled coffer below the fee tops up by whole uses.
	player4, _ := batch6aPlayer(10, 100)
	h.state.batch6aGateSmelt(batch6aSmeltEvent(player4, 4242))
	if labels := h.prompts[len(h.prompts)-1].labels; len(labels) != 3 ||
		labels[1] != "Add 5 uses: 100 coins" {
		t.Fatalf("part-filled labels %v", labels)
	}
}

func TestBatch6AItemGate(t *testing.T) {
	h := batch6aNewHarness()
	player, sess := batch6aPlayer(100, 0)
	player.SetAttribute(batch6aDontAskAttribute, true)
	h.state.objectDefFn = func(id int, _ *game.Player) plugins.ObjectDefinition {
		if id == 9999 {
			return batch6aFakeDef{id: 4242}
		}
		return batch6aFakeDef{id: 7777}
	}
	handled := false
	h.state.emitItemFn = func(event *plugins.ItemOnObjectEvent) bool {
		h.state.batch6aGateItem(event) // paid rerun passes
		return handled
	}
	event := &plugins.ItemOnObjectEvent{Player: player, ObjectID: 9999, ItemID: 440, ItemSlot: 1}
	h.state.batch6aGateItem(event)
	if !event.Handled || batch6aCofferOf(player) != 80 {
		t.Fatalf("handled=%v coffer=%d", event.Handled, batch6aCofferOf(player))
	}
	if !sess.has(batch6aNothingText) {
		t.Fatalf("messages %v, want nothing-interesting", sess.messages)
	}
	handled = true
	messagesBefore := len(sess.messages)
	h.state.batch6aGateItem(&plugins.ItemOnObjectEvent{Player: player, ObjectID: 9999, ItemID: 440})
	if len(sess.messages) != messagesBefore || batch6aCofferOf(player) != 60 {
		t.Fatalf("messages %v coffer=%d", sess.messages, batch6aCofferOf(player))
	}
	// Another object passes untouched.
	other := &plugins.ItemOnObjectEvent{Player: player, ObjectID: 1111, ItemID: 440}
	h.state.batch6aGateItem(other)
	if other.Handled || batch6aCofferOf(player) != 60 {
		t.Fatalf("other handled=%v coffer=%d", other.Handled, batch6aCofferOf(player))
	}
}

func TestBatch6ACofferMenu(t *testing.T) {
	h := batch6aNewHarness()
	player, sess := batch6aPlayer(1000, 500)
	if h.state.batch6aCofferOnFurnace(batch6aSmeltEvent(player, 7777)) {
		t.Fatal("coffer claimed on another furnace")
	}
	if !h.state.batch6aCofferOnFurnace(batch6aSmeltEvent(player, 4242)) {
		t.Fatal("coffer not claimed on the Shilo furnace")
	}
	prompt := h.prompts[0]
	if prompt.title != "Furnace coffer: 1,000 coins" || len(prompt.labels) != 3 ||
		prompt.labels[0] != "Deposit coins" || prompt.labels[1] != "Empty coffer" {
		t.Fatalf("prompt %+v", prompt)
	}
	// Deposit: amount prompt bounded by the room, rounded
	// down to whole uses, menu reopens.
	h.pick(t, player, 0)
	if len(sess.prompts) != 1 ||
		sess.prompts[0] != "How much do you wish to deposit? (20 - 39,000 coins)" {
		t.Fatalf("amount prompts %v", sess.prompts)
	}
	action := player.GetEnteredAmountAction()
	if action == nil {
		t.Fatal("no entered-amount action armed")
	}
	action.Execute(45)
	if batch6aCofferOf(player) != 1040 || batch6aCoinsOf(player) != 460 {
		t.Fatalf("coffer=%d coins=%d, want 1040/460", batch6aCofferOf(player), batch6aCoinsOf(player))
	}
	if got := h.prompts[len(h.prompts)-1].title; got != "Furnace coffer: 1,040 coins" {
		t.Fatalf("reopened title %q", got)
	}
	// Empty coffer withdraws everything.
	h.pick(t, player, 1)
	if batch6aCofferOf(player) != 0 || batch6aCoinsOf(player) != 1500 ||
		!sess.has("You withdraw 1,040 coins.") {
		t.Fatalf("coffer=%d coins=%d messages %v", batch6aCofferOf(player), batch6aCoinsOf(player), sess.messages)
	}
	// Empty again: already empty. Yohnus id gate.
	if h.state.batch6aCofferOnYohnus(&plugins.NpcInteractionEvent{Player: player, NpcID: 9999}) {
		t.Fatal("coffer claimed on another NPC")
	}
	if !h.state.batch6aCofferOnYohnus(&plugins.NpcInteractionEvent{Player: player, NpcID: 5151}) {
		t.Fatal("coffer not claimed on Yohnus")
	}
	h.pick(t, player, 1)
	if !sess.has(batch6aAlreadyEmptyText) {
		t.Fatalf("messages %v", sess.messages)
	}
	// Full coffer: deposit reopens the menu.
	player.SetAttribute(batch6aCofferAttribute, batch6aCofferMax)
	h.state.batch6aOpenCoffer(player)
	promptsBefore := len(h.prompts)
	h.pick(t, player, 0)
	if len(h.prompts) != promptsBefore+1 ||
		h.prompts[len(h.prompts)-1].title != "Furnace coffer: 40,000 coins" {
		t.Fatalf("full-coffer prompts %+v", h.prompts)
	}
	// No inventory space: nothing moves.
	full, sessFull := batch6aPlayer(500, 0)
	for slot := 0; slot < 28; slot++ {
		full.Inventory().SetItem(slot, game.NewItem(1234, 1))
	}
	h.state.batch6aEmptyCoffer(full)
	if batch6aCofferOf(full) != 500 || !sessFull.has(batch6aNoSpaceText) {
		t.Fatalf("coffer=%d messages %v", batch6aCofferOf(full), sessFull.messages)
	}
	// Elite: deposit struck through and refused.
	h.elite = true
	h.state.batch6aOpenCoffer(player)
	if label := h.prompts[len(h.prompts)-1].labels[0]; label != "<str>Deposit coins</str>" {
		t.Fatalf("elite deposit label %q", label)
	}
	h.pick(t, player, 0)
	if !sess.has(batch6aEliteDepositText) {
		t.Fatalf("messages %v", sess.messages)
	}
}

// --- NpcChatter ---

func batch6aEntry(name string, lines ...batch6aChatterLine) *batch6aChatterEntry {
	return &batch6aChatterEntry{
		Name: name, Lines: lines, Gap: []float64{10, 20, 30, 40, 50},
	}
}

func TestBatch6AEntryFor(t *testing.T) {
	// skipLines taking most of the weight drops the entry.
	dropped := batch6aEntryFor(batch6aEntry("x",
		batch6aChatterLine{Text: "Thief! Guards!", Weight: 90},
		batch6aChatterLine{Text: "Baa!", Weight: 10}))
	if dropped != nil {
		t.Fatalf("entry %+v, want dropped", dropped)
	}
	// A kept majority survives without the skipped line.
	kept := batch6aEntryFor(batch6aEntry("x",
		batch6aChatterLine{Text: "Stop, thief!", Weight: 10},
		batch6aChatterLine{Text: "Baa!", Weight: 90}))
	if kept == nil || len(kept.lines) != 1 || kept.lines[0].Text != "Baa!" {
		t.Fatalf("entry %+v", kept)
	}
	// Order survives only whole.
	ordered := batch6aEntry("x",
		batch6aChatterLine{Text: "one", Weight: 1},
		batch6aChatterLine{Text: "two", Weight: 1})
	ordered.Order = []string{"two", "one"}
	if chatter := batch6aEntryFor(ordered); chatter == nil ||
		len(chatter.order) != 2 || chatter.order[0].Text != "two" {
		t.Fatalf("ordered %+v", chatter)
	}
	ordered.Order = []string{"two", "missing"}
	if chatter := batch6aEntryFor(ordered); chatter == nil || chatter.order != nil {
		t.Fatalf("broken order %+v", chatter)
	}
	// Phrases: whole or not at all, first line's weight,
	// phrase lines leave the single-line units.
	phrased := batch6aEntry("x",
		batch6aChatterLine{Text: "first", Weight: 3},
		batch6aChatterLine{Text: "second", Weight: 7},
		batch6aChatterLine{Text: "solo", Weight: 5})
	phrased.Phrases = [][]string{{"first", "second"}, {"first", "missing"}}
	phrased.PhraseGap = []float64{2, 2, 2, 2, 2}
	chatter := batch6aEntryFor(phrased)
	if chatter == nil || len(chatter.units) != 2 || chatter.totalWeight != 8 ||
		len(chatter.units[0].phrase) != 2 || chatter.units[0].weight != 3 ||
		chatter.phraseGap[0] != 2 {
		t.Fatalf("phrased %+v", chatter)
	}
	// No phraseGap falls back to gap.
	if chatter := batch6aEntryFor(batch6aEntry("x",
		batch6aChatterLine{Text: "Baa!", Weight: 1})); chatter == nil ||
		chatter.phraseGap[0] != 10 {
		t.Fatalf("phraseGap fallback %+v", chatter)
	}
}

func TestBatch6ALoadChatter(t *testing.T) {
	state := newBatch6aState()
	ids := map[string]int{"sheep": 100, "poh_hangman_armour2": 101, "hans": 102, "cow": 103}
	state.npcIDFn = func(name string) (int, bool) { id, ok := ids[name]; return id, ok }
	family := batch6aEntry("poh_hangman_armour2", batch6aChatterLine{Text: "_A____", Weight: 1})
	family.Family = "poh_hangman_armour" // armour1/armour3 skipped -> family skipped
	state.batch6aLoadChatter(map[string]*batch6aChatterEntry{
		"100": batch6aEntry("sheep", batch6aChatterLine{Text: "Baa!", Weight: 1}),
		"101": family,
		"102": batch6aEntry("hans", batch6aChatterLine{Text: "Hello.", Weight: 1}),
		"103": batch6aEntry("cow", batch6aChatterLine{Text: "Moo!", Weight: 1}),
		"104": batch6aEntry("not_in_cache", batch6aChatterLine{Text: "?", Weight: 1}),
	})
	if len(state.chatterByID) != 2 || state.chatterByID[100] == nil ||
		state.chatterByID[103] == nil || state.chatterMissing != 1 {
		t.Fatalf("byID %v missing %d", state.chatterByID, state.chatterMissing)
	}
	if batch6aFamilyOf("poh_hangman_armour12") != "poh_hangman_armour" ||
		batch6aFamilyOf("sheep") != "sheep" {
		t.Fatal("familyOf wrong")
	}
}

func TestBatch6ASampleGapAndPick(t *testing.T) {
	state := newBatch6aState()
	rolls := []float64{0.01, 0.5, 0.99, 0.375}
	state.randFn = func() float64 {
		roll := rolls[0]
		rolls = rolls[1:]
		return roll
	}
	gap := []float64{10, 20, 30, 40, 50}
	for _, want := range []int64{10, 30, 50, 25} {
		if got := state.batch6aSampleGap(gap); got != want {
			t.Fatalf("sampleGap = %d, want %d", got, want)
		}
	}
	// Ordered cycle wraps.
	ordered := batch6aEntry("x",
		batch6aChatterLine{Text: "one", Weight: 1},
		batch6aChatterLine{Text: "two", Weight: 1})
	ordered.Order = []string{"one", "two"}
	chatter := batch6aEntryFor(ordered)
	sched := &batch6aChatterState{index: 1}
	for _, want := range []string{"two", "one", "two"} {
		if got := state.batch6aPickLine(chatter, sched).Text; got != want {
			t.Fatalf("pick = %q, want %q", got, want)
		}
	}
	// Weighted pick into a phrase, then its next fragment.
	phrased := batch6aEntry("x",
		batch6aChatterLine{Text: "first", Weight: 3},
		batch6aChatterLine{Text: "second", Weight: 7},
		batch6aChatterLine{Text: "solo", Weight: 5})
	phrased.Phrases = [][]string{{"first", "second"}}
	chatter = batch6aEntryFor(phrased)
	state.randFn = func() float64 { return 0 } // roll 0 lands on the phrase unit
	sched = &batch6aChatterState{}
	if got := state.batch6aPickLine(chatter, sched).Text; got != "first" || sched.phrase == nil {
		t.Fatalf("phrase pick %q phrase %v", got, sched.phrase)
	}
	if got := state.batch6aPickLine(chatter, sched).Text; got != "second" || sched.phrase != nil {
		t.Fatalf("phrase fragment %q phrase %v", got, sched.phrase)
	}
	// Gestures alternate by weight.
	seqA, seqB := 6865, 6863
	line := &batch6aChatterLine{Text: "news", Gestures: []batch6aGesture{
		{Weight: 3, Seq: &seqA},
		{Weight: 1, Seq: &seqB, Sound: &batch6aChatterSound{ID: 3816, Range: 5}},
	}}
	state.randFn = func() float64 { return 0.9 }
	if gesture := state.batch6aGestureFor(line); gesture.Seq == nil || *gesture.Seq != seqB ||
		gesture.Sound == nil || gesture.Sound.ID != 3816 {
		t.Fatalf("gesture %+v", gesture)
	}
}

func TestBatch6AChatterTick(t *testing.T) {
	state := newBatch6aState()
	state.randFn = func() float64 { return 0 }
	seq := 1234
	entry := batch6aEntry("sheep", batch6aChatterLine{
		Text: "Baa!", Weight: 1, Seq: &seq,
		Sound: &batch6aChatterSound{ID: 2053, Range: 5},
	})
	state.chatterByID[100] = batch6aEntryFor(entry)
	sheep := game.NewNPC(100, game.Location{X: 3200, Y: 3200})
	sheep.SetRegistered(true)
	other := game.NewNPC(999, game.Location{X: 3200, Y: 3200})
	other.SetRegistered(true)
	state.activeNpcs = func() []*game.NPC { return []*game.NPC{sheep, other, nil} }
	state.locationActive = func(game.Location) bool { return true }
	var areaSounds []game.PlayAreaSoundOptions
	state.areaSoundFn = func(opts game.PlayAreaSoundOptions) { areaSounds = append(areaSounds, opts) }

	// Discovery at tick 0; first line one tick later
	// (random point of the gap, roll 0).
	state.batch6aChatterTick(0)
	sched := state.live[sheep]
	if sched == nil || sched.next != 1 || len(state.live) != 1 {
		t.Fatalf("live %v", state.live)
	}
	state.batch6aChatterTick(1)
	if text, _, ok := sheep.LastForceChat(); !ok || text != "Baa!" {
		t.Fatalf("force chat %q ok=%v", text, ok)
	}
	if id, _, ok := sheep.LastAnimation(); !ok || id != seq {
		t.Fatalf("animation %d ok=%v", id, ok)
	}
	if len(areaSounds) != 1 || areaSounds[0].SoundID != 2053 ||
		areaSounds[0].Radius != 5 || areaSounds[0].X != 3200 {
		t.Fatalf("area sounds %+v", areaSounds)
	}
	// Next line a sampled gap later (roll 0 -> gap[0]=10).
	if sched.next != 11 {
		t.Fatalf("next = %d, want 11", sched.next)
	}
	// Busy (dying) retries after 5 ticks without speaking.
	sheep.Dying = true
	state.batch6aChatterTick(11)
	if sched.next != 16 {
		t.Fatalf("busy next = %d, want 16", sched.next)
	}
	sheep.Dying = false
	// Fighting a player is busy too.
	player, _ := batch5cPlayer()
	sheep.GetCombat().SetTarget(&player.Mobile)
	state.batch6aChatterTick(16)
	if sched.next != 21 {
		t.Fatalf("player-fight next = %d, want 21", sched.next)
	}
	sheep.GetCombat().SetTarget(nil)
	// Inactive region prunes.
	state.locationActive = func(game.Location) bool { return false }
	state.batch6aChatterTick(21)
	if len(state.live) != 0 {
		t.Fatalf("live after prune %v", state.live)
	}
}

func TestBatch6AChatterFightingAndPhraseGap(t *testing.T) {
	state := newBatch6aState()
	state.randFn = func() float64 { return 0 }
	entry := batch6aEntry("soldier",
		batch6aChatterLine{Text: "Red armour best!", Weight: 1},
		batch6aChatterLine{Text: "Green armour best!", Weight: 1})
	entry.Fighting = true
	entry.Phrases = [][]string{{"Red armour best!", "Green armour best!"}}
	entry.PhraseGap = []float64{2, 2, 2, 2, 2}
	state.chatterByID[200] = batch6aEntryFor(entry)
	soldier := game.NewNPC(200, game.Location{X: 3200, Y: 3200})
	soldier.SetRegistered(true)
	state.activeNpcs = func() []*game.NPC { return []*game.NPC{soldier} }
	state.locationActive = func(game.Location) bool { return true }

	state.batch6aChatterTick(0)
	// Not fighting another NPC: waits.
	state.batch6aChatterTick(1)
	sched := state.live[soldier]
	if sched == nil || sched.next != 6 {
		t.Fatalf("fighting wait %+v", sched)
	}
	if _, _, ok := soldier.LastForceChat(); ok {
		t.Fatal("spoke while not fighting")
	}
	// Fighting an NPC: speaks, phrase gap to the fragment.
	foe := game.NewNPC(201, game.Location{X: 3201, Y: 3200})
	foe.GetCombat() // world registration does this in production
	soldier.GetCombat().SetTarget(&foe.Mobile)
	state.batch6aChatterTick(6)
	if text, _, _ := soldier.LastForceChat(); text != "Red armour best!" {
		t.Fatalf("force chat %q", text)
	}
	if sched.next != 8 {
		t.Fatalf("phrase next = %d, want 8 (phraseGap 2)", sched.next)
	}
	state.batch6aChatterTick(8)
	if text, _, _ := soldier.LastForceChat(); text != "Green armour best!" {
		t.Fatalf("force chat %q", text)
	}
	if sched.next != 18 {
		t.Fatalf("gap next = %d, want 18 (gap 10)", sched.next)
	}
	// Unregistered prunes.
	soldier.SetRegistered(false)
	state.batch6aChatterTick(18)
	if len(state.live) != 0 {
		t.Fatalf("live %v", state.live)
	}
}

func TestBatch6AChatterStartFailClosed(t *testing.T) {
	state := newBatch6aState()
	state.dataFn = func() ([]byte, error) { return nil, errBatch6aNoData }
	state.batch6aChatterStart()
	if state.chatterLoadErr == nil || len(state.chatterByID) != 0 {
		t.Fatalf("load err %v byID %v", state.chatterLoadErr, state.chatterByID)
	}
	// A readable document loads through the same path.
	state2 := newBatch6aState()
	state2.npcIDFn = func(name string) (int, bool) { return 100, name == "sheep" }
	state2.dataFn = func() ([]byte, error) {
		return []byte(`{"npcs":{"100":{"name":"sheep","lines":` +
			`[{"text":"Baa!","weight":1}],"gap":[10,20,30,40,50]}}}`), nil
	}
	state2.batch6aChatterStart()
	if state2.chatterLoadErr != nil || state2.chatterByID[100] == nil {
		t.Fatalf("load err %v byID %v", state2.chatterLoadErr, state2.chatterByID)
	}
}

var errBatch6aNoData = &batch6aTestError{"no data"}

type batch6aTestError struct{ msg string }

func (e *batch6aTestError) Error() string { return e.msg }
