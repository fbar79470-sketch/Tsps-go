package sailing

// Drink crates and their effects (DrinkCrate.Charting.js,
// Poteen.Charting.js, DrinkEffects.Charting.js,
// CorpseRevival.Charting.js): a sealed crate at each
// drink task's spot, pried open from the deck with a
// crowbar for that spot's drink; drinking it charts the
// task (75 XP) and starts the drink's effect.

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---------------------------------------------------------------------------
// Drink crates (DrinkCrate.Charting.js)
// ---------------------------------------------------------------------------

const (
	locDrinkCrate   = 59283
	itemCrowbar     = 31807
	seqDrink        = 11288 // wgs_thaersk_drinks_potion
	spotanimDrink   = 2871  // wgs_truth_potion_spot
	spotanimHeight  = 92
	soundPry        = 67
	soundDrink      = 2401
	varbitNoWarning = 19609 // sailing_charting_drink_crate_warning
	drinkLevel      = 12

	pryingTimesDrink = "drink_crate_prying_times"
	poteenDrink      = "drink_crate_puzzlers_poteen"
	// warningSetting is All Settings > Warnings:
	// "Forgotten drink crate warning".
	warningSetting = 455
)

const (
	noCrowbarText    = "You require a crowbar to do that."
	drinkWarningText = "This drink has been sealed in a crate for an unknown amount of time. It could do anything to you, good or bad. Are you sure you want to drink it?"
	drinkChoiceText  = "Are you sure you want to drink this?"
)

// drinkRepeatable are the drinks that can be sampled
// again (charting.json drink.repeatable; the tables'
// ChartDrinkRow does not carry the field).
var drinkRepeatable = map[string]bool{
	"drink_crate_fishier_stout":   true,
	"drink_crate_black_lobster":   true,
	"drink_crate_puzzlers_poteen": true,
	"drink_crate_wild_whisky":     true,
	"drink_crate_sailing_cat":     true,
}

// drinkChoice is a drink click waiting on its warning
// choice: the bottle it was made on (DrinkCrate target).
type drinkChoice struct {
	slot      int
	itemID    int
	amount    int
	cancelled bool
}

func (s *shared) registerChartDrinks() {
	s.api.SetUsableFromDeck(locDrinkCrate)
	s.api.OnObjectInteraction(s.drinkPryOpen)
	s.api.OnItemAction(s.drinkAction)
	s.api.OnPlayerLogin(s.drinkLogin)
	s.api.OnPlayerLogout(s.drinkLogout)
	s.api.OnCustomEvent("settings:setting-clicked", s.drinkSettingClicked)
	s.api.OnCustomEvent("interface:changed", s.drinkInterfaceChanged)
	s.registerChartPoteen()
	s.registerChartEffects()
	s.registerChartFishier()
}

// drinkName is a drink's name for the crate lines: its
// own name, or its item's without "Bottle of"
// (DrinkCrate drinkName).
func drinkName(p *game.Player, spot *chartSpot) string {
	if spot.row != nil && spot.row.Drink != nil && spot.row.Drink.Name != "" {
		return spot.row.Drink.Name
	}
	name := p.ItemName(spot.item)
	if name == "" {
		name = "drink"
	}
	return strings.ToLower(strings.TrimPrefix(name, "Bottle of "))
}

func (s *shared) drinkCrateAt(x, y int) *chartSpot {
	for _, spot := range s.spotsOfType("drink_crate") {
		sx, sy, ok := spotLocation(spot)
		if ok && sx == x && sy == y {
			return spot
		}
	}
	return nil
}

func drinkItemBox(p *game.Player, itemID int, text string) {
	chain := game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, itemID, text))
	p.GetDialogueManager().StartDialogues(chain)
}

func (s *shared) drinkPryOpen(event *plugins.ObjectInteractionEvent) {
	if event.ObjectID != locDrinkCrate || event.ClickType != 1 || !s.chartData() {
		return
	}
	spot := s.drinkCrateAt(event.Location.X, event.Location.Y)
	if spot == nil {
		return
	}
	event.Handled = true
	p := event.Player
	s.leaveHelm(p)
	if !p.Inventory().Contains(itemCrowbar) {
		game.SendStatementDialogue(p, noCrowbarText, true)
		return
	}
	// Prying Times unlocks the crates; under it or 12
	// Sailing the crate stays shut. The quest gate fails
	// closed in Go (no quest system), so every crate
	// answers the no-crowbar box for now.
	if !s.questComplete(p, "prying_times") || sailingLevel(p) < drinkLevel {
		game.SendStatementDialogue(p, noCrowbarText, true)
		return
	}
	name := drinkName(p, spot)
	if !drinkRepeatable[spot.key] && s.isCharted(p, spot) {
		drinkItemBox(p, spot.item, "The crate contains a bottle of "+name+", but you don't take it as you've already sampled it before.")
		return
	}
	if p.Inventory().GetAddableAmount(game.NewItem(spot.item, 1)) < 1 {
		drinkItemBox(p, spot.item, "The crate contains a bottle of "+name+", but you don't have enough room to take it.")
		return
	}
	if p.Inventory().Contains(spot.item) {
		drinkItemBox(p, spot.item, "The crate contains a bottle of "+name+", but you don't take it as you already have one.")
		return
	}
	playSound(p, soundPry, 0)
	p.Inventory().Add(game.NewItem(spot.item, 1), true)
	drinkItemBox(p, spot.item, "You pry open the crate and take a bottle of "+name+" to sample.")
}

// drinkOption resolves an item action's option text: the
// event's own, or the item definition's for its click
// type.
func (s *shared) drinkOption(event *plugins.PluginItemActionEvent) string {
	if event.Option != "" {
		return event.Option
	}
	if s.tables != nil && s.tables.defs != nil {
		if def := s.tables.defs.GetItem(event.ItemID); def != nil {
			index := event.ClickType - 1
			if index >= 0 && index < len(def.InventoryActions) {
				return def.InventoryActions[index]
			}
		}
	}
	return ""
}

func (s *shared) drinkAction(event *plugins.PluginItemActionEvent) {
	if !s.chartData() {
		return
	}
	spot := s.ensureChart().drinkByItem[event.ItemID]
	if spot == nil || !strings.EqualFold(s.drinkOption(event), "Drink") {
		return
	}
	p := event.Player
	// Until Prying Times is done its stout is the quest's
	// to drink.
	if spot.key == pryingTimesDrink && !s.questComplete(p, "prying_times") {
		return
	}
	event.Handled = true
	current := p.Inventory().ItemAt(event.Slot)
	target := &drinkChoice{slot: event.Slot, itemID: current.ID(), amount: current.Amount()}
	s.ensureChart().pending[p] = target
	consume := func() { s.drinkSwallow(p, spot, target) }
	if spot.key == fishierKey {
		s.fishierWarn(p, consume)
		return
	}
	if noWarning, _ := p.GetAttribute(attrDrinkNoWarning).(bool); noWarning {
		consume()
		return
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, drinkWarningText))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		s.drinkChoose(p, consume)
	})))
	p.GetDialogueManager().StartDialogues(chain)
}

func (s *shared) drinkChoose(p *game.Player, consume func()) {
	s.api.SendMultiChatboxPrompt(p, drinkChoiceText,
		"Yes.", plugins.PromptCallback(func(*game.Player, int, string) { consume() }),
		"Yes, and don't ask again.", plugins.PromptCallback(func(*game.Player, int, string) {
			s.drinkSetNoWarning(p, true)
			consume()
		}),
		"No.", plugins.PromptCallback(func(*game.Player, int, string) {}),
	)
}

func (s *shared) drinkSwallow(p *game.Player, spot *chartSpot, target *drinkChoice) {
	if !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || p.Status() != game.PlayerStatusNone {
		return
	}
	st := s.ensureChart()
	if target != nil {
		current := p.Inventory().ItemAt(target.slot)
		if target.cancelled || st.pending[p] != target || current.ID() != target.itemID || current.Amount() != target.amount || target.itemID != spot.item || target.amount < 1 {
			return
		}
	}
	if !p.Inventory().Contains(spot.item) {
		return
	}
	delete(st.pending, p)
	if target != nil {
		p.Inventory().DeleteAtSlot(target.slot, 1, true)
	} else {
		p.Inventory().Delete(spot.item, 1)
	}
	p.PerformAnimation(seqDrink, 0)
	p.PerformGraphic(spotanimDrink, spotanimHeight, 0)
	playSound(p, soundDrink, 0)
	lines := []string{"You drink the bottle of " + drinkName(p, spot) + "."}
	if spot.row != nil && spot.row.Drink != nil {
		lines = append(lines, spot.row.Drink.Lines...)
	}
	s.completeChart(p, spot, lines)
	if spot.key == poteenDrink {
		s.poteenStart(p)
	}
	s.drinkEffectStart(p, spot)
	if spot.key == fishierKey {
		s.fishierStart(p)
	}
}

// placeDrinkCrates places the crates where every drink
// task's crate floats (Prying Times keeps its own crate
// on the grog's tile).
func (s *shared) placeDrinkCrates() {
	if s.addObject == nil {
		return
	}
	for _, spot := range s.spotsOfType("drink_crate") {
		if spot.key == pryingTimesDrink {
			continue
		}
		x, y, ok := spotLocation(spot)
		if !ok {
			continue
		}
		s.addObject(game.NewGameObject(locDrinkCrate, game.Location{X: x, Y: y, Z: 0}, chartShapeCentrepiece, 0, nil), true)
	}
}

func (s *shared) drinkSetNoWarning(p *game.Player, noWarning bool) {
	p.SetAttribute(attrDrinkNoWarning, noWarning)
	sendVarbit(p, varbitNoWarning, boolInt(noWarning))
}

// settingClickedEvent is the settings:setting-clicked
// payload a settings producer emits (none exists in Go
// yet; the handler is inert until one lands).
type settingClickedEvent struct {
	Player    *game.Player
	SettingID int
	Handled   bool
}

func (s *shared) drinkSettingClicked(payload any) {
	player, settingID, markHandled, ok := settingClickedFrom(payload)
	if !ok || settingID != warningSetting {
		return
	}
	markHandled()
	noWarning, _ := player.GetAttribute(attrDrinkNoWarning).(bool)
	s.drinkSetNoWarning(player, !noWarning)
}

func settingClickedFrom(payload any) (*game.Player, int, func(), bool) {
	switch event := payload.(type) {
	case *settingClickedEvent:
		if event == nil || event.Player == nil {
			return nil, 0, nil, false
		}
		return event.Player, event.SettingID, func() { event.Handled = true }, true
	case map[string]any:
		player, _ := event["player"].(*game.Player)
		if player == nil {
			return nil, 0, nil, false
		}
		return player, attrIntOf(event["settingId"]), func() { event["handled"] = true }, true
	}
	return nil, 0, nil, false
}

func (s *shared) drinkInterfaceChanged(payload any) {
	var player *game.Player
	interfaceID := -1
	switch event := payload.(type) {
	case game.InterfaceChangedEvent:
		player, interfaceID = event.Player, event.InterfaceID
	case *game.InterfaceChangedEvent:
		if event != nil {
			player, interfaceID = event.Player, event.InterfaceID
		}
	}
	// A bank/trade/modal takes ownership before the old
	// chatbox option can resume.
	if player == nil || interfaceID < 0 {
		return
	}
	st := s.ensureChart()
	if target := st.pending[player]; target != nil {
		target.cancelled = true
	}
	delete(st.pending, player)
}

func (s *shared) drinkLogin(event *plugins.PlayerLoginEvent) {
	if noWarning, _ := event.Player.GetAttribute(attrDrinkNoWarning).(bool); noWarning {
		sendVarbit(event.Player, varbitNoWarning, 1)
	}
}

func (s *shared) drinkLogout(event *plugins.PlayerLogoutEvent) {
	st := s.ensureChart()
	if target := st.pending[event.Player]; target != nil {
		target.cancelled = true
	}
	delete(st.pending, event.Player)
}

// ---------------------------------------------------------------------------
// Poteen (Poteen.Charting.js): a disembodied Quiz Master
// asks five questions after the drink.
// ---------------------------------------------------------------------------

const poteenRewardVarbit = "sailing_charting_drink_crate_puzzlers_poteen_reward"

var poteenQuestions = []struct {
	text    string
	options []string
	correct int
}{
	{"Which of these is bigger: The things there are or the things there are not?", []string{"The things there are.", "The things there are not."}, 0},
	{"If a tree falls in the forest, does it make a sound?", []string{"Yes.", "No."}, 0},
	{"If up is down and down is up, how would you go west?", []string{"Go north.", "Go east.", "Go south.", "Go west."}, 3},
	{"Is redacted?", []string{"Pass.", "Yes it is.", "No it isn't.", "Answer 4 is redacted."}, 2},
	{"What's wrong?", []string{"This quiz.", "Who is what and where is his wrong?", "What is always wrong.", "Oh, I'm sorry that is incorrect..."}, 3},
}

// poteenSession is one quiz in progress (Poteen sessions).
type poteenSession struct{}

func (s *shared) registerChartPoteen() {
	s.api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		p := event.Player
		rewarded, _ := p.GetAttribute(attrPoteenReward).(bool)
		sendVarbit(p, s.chartVarbitID(poteenRewardVarbit), boolInt(rewarded))
	})
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		delete(s.ensureChart().poteen, event.Player)
	})
}

type poteenLine struct {
	player bool
	text   string
}

func (s *shared) poteenSpeak(p *game.Player, lines []poteenLine, done func()) {
	quizMaster := s.chartNpcID("macro_magneson")
	if quizMaster < 0 {
		quizMaster = 0
	}
	builder := game.NewDialogueChainBuilder()
	for i, line := range lines {
		if line.player {
			builder.Add(game.NewPlayerDialogue(i, line.text))
		} else {
			builder.Add(game.NewNpcDialogue(i, quizMaster, line.text).WithSpeakerName("Quiz Master"))
		}
	}
	builder.Add(game.NewActionDialogue(len(lines), game.DialogueActionFunc(func() {
		if done != nil {
			done()
		}
	})))
	p.GetDialogueManager().StartDialogues(builder)
}

func (s *shared) poteenStart(p *game.Player) {
	session := &poteenSession{}
	s.ensureChart().poteen[p] = session
	s.poteenSpeak(p, []poteenLine{
		{text: "Welcome to the quiz!"},
		{player: true, text: "What on Gielinor is going on?"},
		{text: "It's quiz time!"},
		{player: true, text: "Where are you? Who is this?"},
		{text: "It's quiz time!!!"},
		{player: true, text: "Alright then, what's the question..."},
		{text: "It's! Quiz! Time!"},
		{player: true, text: "Please..."},
	}, func() { s.poteenQuestion(p, session, 0) })
}

func (s *shared) poteenQuestion(p *game.Player, session *poteenSession, index int) {
	st := s.ensureChart()
	if st.poteen[p] != session || !p.IsRegistered() {
		return
	}
	question := poteenQuestions[index]
	s.poteenSpeak(p, []poteenLine{{text: "Question " + strconv.Itoa(index+1) + ": " + question.text}}, func() {
		if st.poteen[p] != session {
			return
		}
		pairs := make([]any, 0, len(question.options)*2)
		for choice, option := range question.options {
			choice := choice
			pairs = append(pairs, option, plugins.PromptCallback(func(*game.Player, int, string) {
				if st.poteen[p] != session || !p.IsRegistered() {
					return
				}
				if choice != question.correct {
					s.poteenWrong(p, session)
					return
				}
				if index+1 < len(poteenQuestions) {
					s.poteenQuestion(p, session, index+1)
				} else {
					s.poteenWin(p, session)
				}
			}))
		}
		s.api.SendMultiChatboxPrompt(p, "Select an option", pairs...)
	})
}

func (s *shared) poteenWrong(p *game.Player, session *poteenSession) {
	s.poteenSpeak(p, []poteenLine{{text: "Oh, I'm sorry that is incorrect..."}}, func() {
		st := s.ensureChart()
		if st.poteen[p] != session {
			return
		}
		delete(st.poteen, p)
		sendInterfaceRemoval(p)
		p.SendMessage("Your head aches violently as you feel braincells dying.")
		p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{
			game.NewHitDamage(p.Skills().CurrentLevel(game.SkillHitpoints)/10, game.HitMaskRed),
		})
	})
}

func (s *shared) poteenWin(p *game.Player, session *poteenSession) {
	s.poteenSpeak(p, []poteenLine{
		{text: "Oh, I'm sorry that is incorrect..."},
		{text: "What an inspired answer! First prize for you!"},
	}, func() {
		st := s.ensureChart()
		if st.poteen[p] != session {
			return
		}
		delete(st.poteen, p)
		rewarded, _ := p.GetAttribute(attrPoteenReward).(bool)
		if rewarded {
			s.poteenSpeak(p, []poteenLine{{text: "Thanks for playing!"}}, func() { sendInterfaceRemoval(p) })
			return
		}
		boxes := s.chartObjID("macro_quiz_mystery_box")
		if boxes < 0 || p.Inventory().GetAddableAmount(game.NewItem(boxes, 5)) < 5 {
			p.SendMessage(chartNoRoomText)
			sendInterfaceRemoval(p)
			return
		}
		p.Inventory().Add(game.NewItem(boxes, 5), true)
		p.SetAttribute(attrPoteenReward, true)
		sendVarbit(p, s.chartVarbitID(poteenRewardVarbit), 1)
		chain := game.NewDialogueChainBuilder()
		chain.Add(game.NewStatementDialogue(0, "Some boxes appear in your inventory."))
		chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			s.poteenSpeak(p, []poteenLine{{text: "Thanks for playing!"}}, func() { sendInterfaceRemoval(p) })
		})))
		p.GetDialogueManager().StartDialogues(chain)
	})
}

// ---------------------------------------------------------------------------
// Drink effects (DrinkEffects.Charting.js): the drink's
// actors appear on (or beside) the boat the drink was
// drunk on, and leave with it.
// ---------------------------------------------------------------------------

const (
	dwarfCount    = 7
	dwarfInterval = 2
	// dinkyMaxHit is the fish_stoutier effect NPC's
	// provisional ceiling (Wiki "51+"; upstream
	// setCombatOverride maxHit 51).
	dinkyMaxHit = 51
	corpseKey   = "drink_crate_corpse_reviver"
)

// drinkEffectImmediate / drinkEffectPassive are the
// drinks whose actors appear at once and never attack
// (DrinkEffects IMMEDIATE / PASSIVE).
var drinkEffectImmediate = map[string]bool{
	"drink_crate_platinum_rum": true,
	"drink_crate_wild_whisky":  true,
	"drink_crate_sailing_cat":  true,
}

var drinkEffectPassive = drinkEffectImmediate

// seaCreatureAttackedEvent is the
// sea-combat:creature-attacked payload the sea-combat
// slice answers (a sea creature set on the player).
type seaCreatureAttackedEvent struct {
	Player *game.Player
	NPC    *game.NPC
}

// drinkEffect is one drink's actors on one boat
// (DrinkEffects state).
type drinkEffect struct {
	player        *game.Player
	boat          *game.Boat
	spot          *chartSpot
	key           string
	teleportCount int
	npcs          map[*game.NPC]bool
	started       bool
	corpse        *corpseState
	tasks         []*game.Task
}

// corpseState is the corpse reviver's revival budget
// (CorpseRevival state.corpse).
type corpseState struct {
	npc       *game.NPC
	remaining int
}

func (s *shared) registerChartEffects() {
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		s.drinkEffectCleanup(event.Player, nil)
	})
	s.api.OnCustomEvent("sailing:left", func(payload any) {
		switch left := payload.(type) {
		case game.SailingLeftPayload:
			s.drinkEffectCleanup(left.Player, left.Boat)
		case *game.SailingLeftPayload:
			if left != nil {
				s.drinkEffectCleanup(left.Player, left.Boat)
			}
		}
	})
	s.api.OnCombatHitDamage(s.dinkyHitDamage)
	s.api.OnNpcBeforeDeath(s.corpseBeforeDeath)
}

// drinkEffectAlive: the effect is still the player's
// current one, on the same boat, unteleported
// (DrinkEffects alive).
func (s *shared) drinkEffectAlive(state *drinkEffect) bool {
	manager := s.boatManager()
	if manager == nil || state.boat == nil {
		return false
	}
	st := s.ensureChart()
	return st.effects[state.player][state.key] == state && state.player.IsRegistered() &&
		manager.GetBoatAboard(&state.player.Mobile) == state.boat &&
		manager.GetBoat(state.boat.EntityIndex) == state.boat &&
		state.boat.TeleportCount == state.teleportCount
}

func (s *shared) drinkEffectClear(state *drinkEffect) {
	st := s.ensureChart()
	if byKey := st.effects[state.player]; byKey != nil {
		delete(byKey, state.key)
		if len(byKey) == 0 {
			delete(st.effects, state.player)
		}
	}
	for _, task := range state.tasks {
		task.Stop()
	}
	state.tasks = nil
	for npc := range state.npcs {
		s.removeDeckNpc(state.boat, npc)
	}
	state.npcs = map[*game.NPC]bool{}
	state.corpse = nil
}

func (s *shared) drinkEffectCleanup(p *game.Player, boat *game.Boat) {
	if p == nil {
		return
	}
	var states []*drinkEffect
	for _, state := range s.ensureChart().effects[p] {
		states = append(states, state)
	}
	for _, state := range states {
		if boat == nil || state.boat == boat {
			s.drinkEffectClear(state)
		}
	}
}

func (s *shared) drinkEffectLater(state *drinkEffect, ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		if !s.drinkEffectAlive(state) {
			s.drinkEffectClear(state)
			return true
		}
		action()
		return true
	})
	state.tasks = append(state.tasks, task)
	tm.Schedule(task)
}

// drinkEffectActor puts one actor on the boat's deck (or
// in the sea beside it), owned by the drinker
// (DrinkEffects actor). The introduction overhead line
// reads quest transcripts, which Go does not have; the
// actors appear silently.
func (s *shared) drinkEffectActor(state *drinkEffect, gameval string, sea bool) *game.NPC {
	manager := s.boatManager()
	if manager == nil {
		return nil
	}
	deck := manager.GetDeck(state.boat)
	if deck == nil {
		return nil
	}
	id := s.chartNpcID(gameval)
	if id < 0 {
		return nil
	}
	at := state.player.Location()
	if sea {
		at = s.boatRootLocation(state.player)
		at.X -= 6
		at.Y += 4
	}
	npc := s.api.SpawnNpc(id, at, state.player)
	if npc == nil {
		return nil
	}
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	if !sea {
		deck.Enter(npc)
	}
	state.npcs[npc] = true
	s.corpseConfigure(state, npc)
	if !drinkEffectPassive[state.key] {
		if sea {
			s.emitEvent("sea-combat:creature-attacked", &seaCreatureAttackedEvent{Player: state.player, NPC: npc})
		} else {
			npc.GetCombat().Attack(&state.player.Mobile)
		}
	}
	return npc
}

// drinkEffectDwarf: seven drunken dwarves in turn, each
// with a beer or a kebab (DrinkEffects dwarf).
func (s *shared) drinkEffectDwarf(state *drinkEffect, index int) {
	npc := s.drinkEffectActor(state, state.spot.row.Drink.Effect, false)
	if npc == nil {
		s.drinkEffectClear(state)
		return
	}
	if seq := s.chartSeqID("dwarf_drunkwave"); seq >= 0 {
		npc.PerformAnimation(seq, 0)
	}
	giftName := "kebab"
	if mathRandFloat64() < 0.5 {
		giftName = "beer"
	}
	if gift := s.chartObjID(giftName); gift >= 0 && state.player.Inventory().GetAddableAmount(game.NewItem(gift, 1)) == 1 {
		state.player.Inventory().Add(game.NewItem(gift, 1), true)
	}
	s.drinkEffectLater(state, dwarfInterval, func() {
		s.removeDeckNpc(state.boat, npc)
		delete(state.npcs, npc)
		if index+1 < dwarfCount {
			s.drinkEffectDwarf(state, index+1)
		} else {
			state.player.SendMessage("They seem to have exhausted themselves now.")
			s.drinkEffectClear(state)
		}
	})
}

func (s *shared) drinkEffectSpawn(state *drinkEffect) {
	state.started = true
	switch state.key {
	case "drink_crate_platinum_rum":
		s.drinkEffectDwarf(state, 0)
	case "drink_crate_wild_whisky":
		for _, animal := range []string{"squirrel", "racoon", "chinchompa"} {
			s.drinkEffectActor(state, "sailing_charting_drink_crate_wild_whisky_effect_"+animal, false)
		}
	default:
		s.drinkEffectActor(state, state.spot.row.Drink.Effect, state.key == "drink_crate_monkfish_stout")
	}
}

func (s *shared) drinkEffectStart(p *game.Player, spot *chartSpot) {
	if spot.row == nil || spot.row.Drink == nil || spot.row.Drink.Effect == "" {
		return
	}
	manager := s.boatManager()
	if manager == nil {
		return
	}
	boat := manager.GetBoatAboard(&p.Mobile)
	if boat == nil {
		return
	}
	st := s.ensureChart()
	if previous := st.effects[p][spot.key]; previous != nil {
		s.drinkEffectClear(previous)
	}
	state := &drinkEffect{
		player: p, boat: boat, spot: spot, key: spot.key,
		teleportCount: boat.TeleportCount, npcs: map[*game.NPC]bool{},
	}
	if st.effects[p] == nil {
		st.effects[p] = map[string]*drinkEffect{}
	}
	st.effects[p][spot.key] = state
	if drinkEffectImmediate[spot.key] {
		s.drinkEffectSpawn(state)
	} else {
		s.drinkEffectLater(state, 1, func() { s.drinkEffectSpawn(state) })
	}
	// The monitor: only this owned effect is examined.
	tm := s.taskManager()
	if tm == nil {
		return
	}
	monitor := game.NewTask(1, func(cycle int64) bool {
		if !s.drinkEffectAlive(state) {
			s.drinkEffectClear(state)
			return true
		}
		for npc := range state.npcs {
			if !npc.IsRegistered() {
				delete(state.npcs, npc)
			}
		}
		if state.started && len(state.npcs) == 0 {
			s.drinkEffectClear(state)
			return true
		}
		return false
	})
	state.tasks = append(state.tasks, monitor)
	tm.Schedule(monitor)
}

// dinkyHitDamage caps the fish_stoutier effect NPC's
// hits at the provisional 51 (upstream setCombatOverride
// maxHit 51; Go has no NPC max-hit override, so the roll
// is replaced here — protection prayer still applies at
// impact, after this hook).
func (s *shared) dinkyHitDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil || !event.Accurate || event.Attacker == nil || event.Target == nil {
		return
	}
	player := event.Target.AsPlayer()
	npc := event.Attacker.AsNPC()
	if player == nil || npc == nil {
		return
	}
	state := s.ensureChart().effects[player]["drink_crate_fish_stoutier"]
	if state == nil || !state.npcs[npc] {
		return
	}
	if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
		damage.SetDamage(int(mathRandFloat64() * (dinkyMaxHit + 1)))
	}
}

// ---------------------------------------------------------------------------
// Corpse revival (CorpseRevival.Charting.js)
// ---------------------------------------------------------------------------

const (
	corpseFullHitpoints = 90
	corpseMaxRevivals   = 9
)

func (s *shared) corpseConfigure(state *drinkEffect, npc *game.NPC) {
	if state.key != corpseKey {
		return
	}
	// The Wiki supplies the cap; uniform 0..9 per
	// encounter is an explicitly estimated distribution.
	state.corpse = &corpseState{npc: npc, remaining: int(mathRandFloat64() * (corpseMaxRevivals + 1))}
}

func (s *shared) corpseBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	npc := event.NPC
	if npc == nil || event.PreventDeath || npc.Hitpoints > 0 || !npc.IsRegistered() {
		return
	}
	owner := npc.Owner()
	if owner == nil {
		return
	}
	state := s.ensureChart().effects[owner][corpseKey]
	if state == nil || state.corpse == nil || state.corpse.npc != npc || !state.npcs[npc] || !s.drinkEffectAlive(state) {
		return
	}
	manager := s.boatManager()
	if manager == nil {
		return
	}
	deck := manager.GetDeck(state.boat)
	if deck == nil || npc.Area() != deck.Area || state.corpse.remaining <= 0 {
		return
	}
	state.corpse.remaining--
	event.PreventDeath = true
	npc.SetHitpoints(corpseFullHitpoints)
	owner.SendMessage("The corpse seems to regenerate again!")
	npc.ForceChat("Urrrrr...")
}
