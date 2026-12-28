package skillcapes

// Options: the Go port of Options.SkillCapes.js (339
// lines). The skillcapes' own options (Wiki: Cape of
// Accomplishment; messages and menus from rsprox captures
// where they were recorded):
//
//   - Agility "Stamina Boost": once a day, full run energy
//     and a minute of the stamina effect ("You feel
//     reinvigorated.").
//   - Herblore "Search": a pestle and mortar (animation
//     searchcape_pestle).
//   - Fletching "Search": a mithril grapple and a bronze
//     crossbow, three times a day (varbit free_grapple;
//     animation searchcape_grapple).
//   - Magic "Spellbook": change spellbook up to five times
//     a day ("Choose spellbook: (5/5 left)", varbit
//     sb_swap_check; with none left, a message box says
//     so); "Check" says how many changes were used.
//   - Ranging "Commune": the undead chicken's
//     metal-gathering, on or off. Worn, the cape saves
//     ammunition as Ava's accumulator (72%), or 80% once
//     Vorkath's head has been used on a Ranging or max
//     cape; the head is used up and the upgrade covers
//     every such cape the player owns.
//   - Defence "Toggle Effect" (the ring of life effect,
//     varbit rol_toggle) and "Toggle Respawn" (the save
//     teleports to the Ardougne marketplace after the
//     medium Ardougne Diary).
//
// The max cape's Features and Spellbook menus call the same
// handlers (searchMenu, spellbookMenu, ringOfLifeMenu,
// staminaBoost, commune, toggleEffect, toggleRespawn).
//
// GAPS (named, fail closed where noted):
//   - Worn options arrive on the equipment tab, whose
//     item-action emit does not exist in Go yet (see
//     boost.go); inventory options and the mounted-cape
//     "skillcape:operate" forward work.
//   - SpellbookLocks (quest unlocks for Ancient/Lunar/
//     Arceuus) has no Go seam, so a cape swap is not
//     lock-checked; the Lunar 40 Defence gate is checked.
//   - "skillcape:ring-of-life", "skillcape:ammo-recovery"
//     and "skillcape:accumulator-junk" have no Go emitter
//     yet; the answerers below are complete for the map
//     payloads TS uses.

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	staminaKey   = "stamina"
	grappleKey   = "grapple"
	spellbookKey = "spellbook"

	staminaPerDay    = 1
	grapplesPerDay   = 3
	spellbooksPerDay = 5

	staminaDurationMs = 60_000
	fullRunEnergy     = 100

	spellbookLimitText = "You may only switch spellbooks five times per day. Try again tomorrow."
	// Varbit ids resolved against the rev-242 cache:
	// sb_swap_check, free_grapple, rol_toggle.
	spellbookVarbitID = 4816
	grappleVarbitID   = 4818
	rolToggleVarbitID = 4815

	// ItemIdentifiers constants (cache gamevals
	// pestle_and_mortar; bronze crossbow and mith grapple
	// with rope, ids verified in the fletching tables).
	pestleAndMortarID = 233
	bronzeCrossbowID  = 9174
	mithGrappleID     = 9419
	rolOffAttr        = "skillcapes:ring-of-life-off"
	rolArdougneAttr   = "skillcapes:ring-of-life-ardougne"

	accumulatorRecovery = 72
	assemblerRecovery   = 80
)

const (
	redText   = "<col=ef1020>"
	foundText = "<col=800000>" // the search lines' item colour
	plainText = "<col=000000>"
)

// grappleLeft: after the first, second and third grapple
// search of the day (rsprox_transcripts/232/03140.txt).
var grappleLeft = []string{
	"You may search the cape twice more today.",
	"You may search the cape one more time today.",
	"You search the cape for the final time today.",
}

var ardougneMarket = game.Location{X: 2662, Y: 3305, Z: 0}

// spellbookChoice is one BOOKS row.
type spellbookChoice struct {
	name string
	book game.Spellbook
}

var spellbookChoices = []spellbookChoice{
	{name: "Standard", book: game.SpellbookNormal},
	{name: "Ancient", book: game.SpellbookAncient},
	{name: "Lunar", book: game.SpellbookLunar},
	{name: "Arceuus", book: game.SpellbookArceuus},
}

func (s *state) syncOptionVarbits(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	sendVarbit(p, spellbookVarbitID, dailyUses(p, spellbookKey))
	sendVarbit(p, grappleVarbitID, dailyUses(p, grappleKey))
	rol := 0
	if p.GetAttribute(rolOffAttr) == true {
		rol = 1
	}
	sendVarbit(p, rolToggleVarbitID, rol)
}

// --- Stamina Boost -----------------------------------------

func (s *state) staminaBoost(p *game.Player) {
	if p == nil {
		return
	}
	if dailyUses(p, staminaKey) >= staminaPerDay {
		// rsprox captures (2 recordings).
		p.SendMessage("You have used your stamina boost for today. Try again tomorrow.")
		return
	}
	useDaily(p, staminaKey)
	// Wiki (Ring of endurance): the cape's boost "is not
	// doubled and uses no charges". The consumables
	// answerer takes its typed payload.
	s.emitEvent("potions:apply-stamina", &consumables.ApplyStaminaRequest{
		Player: p, Energy: fullRunEnergy,
		DurationMs: staminaDurationMs, NoRingDouble: true,
	})
	p.SendMessage("You feel reinvigorated.")
}

// --- Search ------------------------------------------------

func (s *state) searchPestle(p *game.Player) {
	if p == nil || p.Inventory() == nil {
		return
	}
	if p.Inventory().GetFreeSlots() == 0 {
		p.SendMessage("You need a free inventory space to search your cape.")
		return
	}
	if seq := seqIDOf(s, "searchcape_pestle"); seq >= 0 {
		p.PerformAnimation(seq, 0)
	}
	p.Inventory().Adds(pestleAndMortarID, 1)
	p.SendMessage("You search the cape and find a " + foundText + "Pestle and mortar" + plainText + ".")
}

func (s *state) searchGrapple(p *game.Player) {
	if p == nil || p.Inventory() == nil {
		return
	}
	if dailyUses(p, grappleKey) >= grapplesPerDay {
		// ponytail: no recording reaches a fourth search;
		// the live text may differ.
		p.SendMessage("You have already searched your cape three times today.")
		return
	}
	// rsprox_transcripts/232/03140.txt: the free-space
	// check comes first (66034: grapple held and a full
	// bag gives the spaces line); still holding the
	// grapple from a search then refuses the next one
	// (66219); after dropping it and the crossbow the
	// search works again (66491-66494).
	if p.Inventory().GetFreeSlots() < 2 {
		p.SendMessage("You need at least two inventory spaces to search your cape.")
		return
	}
	if p.Inventory().Contains(mithGrappleID) ||
		(p.Equipment() != nil && p.Equipment().Contains(mithGrappleID)) {
		p.SendMessage("You already have a mithril grapple with you.")
		return
	}
	if seq := seqIDOf(s, "searchcape_grapple"); seq >= 0 {
		p.PerformAnimation(seq, 0)
	}
	// rsprox captures: the bronze crossbow, then the mith
	// grapple with its rope (9419), the found line and how
	// many searches are left today.
	p.Inventory().Adds(bronzeCrossbowID, 1)
	p.Inventory().Adds(mithGrappleID, 1)
	searched := useDaily(p, grappleKey)
	sendVarbit(p, grappleVarbitID, searched)
	p.SendMessage("You search the cape and find a " + foundText + "Bronze crossbow" +
		plainText + " and " + foundText + "Mithril grapple" + plainText + ".")
	index := searched
	if index > grapplesPerDay {
		index = grapplesPerDay
	}
	p.SendMessage(grappleLeft[index-1])
}

// searchMenu is the max cape's Search: "What would you
// like to search for?"
func (s *state) searchMenu(p *game.Player) {
	s.promptChoices(p, "What would you like to search for?", []promptChoice{
		{label: "Pestle and Mortar", run: func() { s.searchPestle(p) }},
		{label: "Mith Grapple & Crossbow", run: func() { s.searchGrapple(p) }},
		{label: "Cancel", run: func() {}},
	})
}

// promptChoice is one chatbox-prompt label/action pair.
type promptChoice struct {
	label string
	run   func()
}

func (s *state) promptChoices(p *game.Player, title string, choices []promptChoice) {
	pairs := make([]any, 0, len(choices)*2)
	for _, choice := range choices {
		choice := choice
		pairs = append(pairs, choice.label, plugins.PromptCallback(
			func(*game.Player, int, string) { choice.run() }))
	}
	s.menu(p, title, pairs...)
}

// objIDOf/seqIDOf resolve a cache gameval through the
// state's definitions (Common.objId/seqId); -1 when
// unknown, and callers fail closed.
func objIDOf(s *state, name string) int {
	if s == nil || s.defs == nil {
		return -1
	}
	id, ok, err := s.defs.GetObjId(name)
	if err != nil || !ok {
		return -1
	}
	return id
}

func seqIDOf(s *state, name string) int {
	if s == nil || s.defs == nil {
		return -1
	}
	id, ok, err := s.defs.GetSeqId(name)
	if err != nil || !ok {
		return -1
	}
	return id
}

// --- Spellbook ---------------------------------------------

func currentSpellbookChoice(p *game.Player) spellbookChoice {
	for _, choice := range spellbookChoices {
		if choice.book == p.Spellbook() {
			return choice
		}
	}
	return spellbookChoices[0]
}

func spellbookChanges(p *game.Player) string {
	return redText + "You have changed your spellbook " +
		strconv.Itoa(dailyUses(p, spellbookKey)) + "/" +
		strconv.Itoa(spellbooksPerDay) + " times today.</col>"
}

func (s *state) changeSpellbook(p *game.Player, name string) {
	if p == nil {
		return
	}
	var book *spellbookChoice
	for i := range spellbookChoices {
		if strings.EqualFold(spellbookChoices[i].name, name) {
			book = &spellbookChoices[i]
			break
		}
	}
	if book == nil {
		return
	}
	if book.book == currentSpellbookChoice(p).book {
		messageBox(p, "You're already on that spellbook.")
		return
	}
	if dailyUses(p, spellbookKey) >= spellbooksPerDay {
		p.SendMessage(spellbookChanges(p))
		return
	}
	// Wiki: the magic cape switches "to any spellbook they
	// have unlocked" — SpellbookLocks has no Go seam (see
	// header), so only the Lunar Defence gate is checked.
	if book.book == game.SpellbookLunar && baseLevel(p, "DEFENCE") < 40 {
		p.SendMessage("You need at least level 40 Defence to use the Lunar spellbook.")
		return
	}
	// ChangeSpellbook sets the book, resets autocast,
	// mounts tab 6 and emits magic:spellbook-changed; the
	// activated line is its message.
	activated := book.name + " spellbook activated."
	if !game.ChangeSpellbook(p, book.book, false, &activated) {
		return
	}
	sendVarbit(p, spellbookVarbitID, useDaily(p, spellbookKey))
	p.SendMessage(spellbookChanges(p))
}

func (s *state) spellbookMenu(p *game.Player) {
	if p == nil {
		return
	}
	left := spellbooksPerDay - dailyUses(p, spellbookKey)
	// With every change of the day used, the option opens
	// a message box instead of the menu.
	if left <= 0 {
		messageBox(p, spellbookLimitText)
		return
	}
	current := currentSpellbookChoice(p)
	choices := []promptChoice{}
	for _, choice := range spellbookChoices {
		if choice.book == current.book {
			continue
		}
		choice := choice
		choices = append(choices, promptChoice{
			label: choice.name,
			run:   func() { s.changeSpellbook(p, choice.name) },
		})
	}
	choices = append(choices, promptChoice{label: "Cancel", run: func() {}})
	s.promptChoices(p, "Choose spellbook: ("+strconv.Itoa(left)+"/"+
		strconv.Itoa(spellbooksPerDay)+" left)", choices)
}

func (s *state) checkSpellbook(p *game.Player) {
	if p != nil {
		p.SendMessage(spellbookChanges(p))
	}
}

// --- Commune (Ranging) -------------------------------------

func (s *state) commune(p *game.Player) {
	if p == nil {
		return
	}
	gathering := p.GetAttribute(junkOffAttr) != true
	statement := "The undead chicken understands that you currently don't want it to accumulate random metal items while you've got it equipped."
	prompt := "Ask it to start gathering junk?"
	if gathering {
		statement = "The undead chicken can protect some of your ammunition while you're ranging, and will also gather random metal items for you."
		prompt = "Ask it to stop gathering junk?"
	}
	s.talk(p, []talkStep{
		{statement: statement},
		{action: func() {
			s.promptChoices(p, prompt, []promptChoice{
				{label: "Yes", run: func() { p.SetAttribute(junkOffAttr, gathering) }},
				{label: "No", run: func() {}},
			})
		}},
	})
}

// --- Ring of life (Defence) --------------------------------

func (s *state) toggleEffect(p *game.Player) {
	if p == nil {
		return
	}
	enabled := p.GetAttribute(rolOffAttr) != true
	statement := "Your cape will not currently teleport you to safety should your health reach dangerous levels."
	prompt := "Would you like to enable this feature?"
	if enabled {
		statement = "Your cape will currently teleport you to safety should your health reach dangerous levels."
		prompt = "Would you like to disable this feature?"
	}
	s.talk(p, []talkStep{
		{statement: statement},
		{action: func() {
			s.promptChoices(p, prompt, []promptChoice{
				{label: "Yes", run: func() {
					p.SetAttribute(rolOffAttr, enabled)
					rol := 0
					if enabled {
						rol = 1
					}
					sendVarbit(p, rolToggleVarbitID, rol)
					box := "Your cape will follow your instructions to save you when your health is low."
					if enabled {
						box = "Your cape will follow your instructions to not save you when your health is low."
					}
					messageBox(p, box)
				}},
				{label: "No", run: func() {}},
			})
		}},
	})
}

func (s *state) ardougneDiaryDone(p *game.Player) bool {
	request := map[string]any{
		"player": p, "diary": "ardougne", "tier": "medium", "complete": false,
	}
	s.emitEvent("diary:is-complete", request)
	complete, _ := request["complete"].(bool)
	return complete
}

func (s *state) toggleRespawn(p *game.Player) {
	if p == nil {
		return
	}
	if !s.ardougneDiaryDone(p) {
		p.SendMessage("You need to complete the medium Ardougne Diary to change where your cape takes you.")
		return
	}
	s.promptChoices(p, "Choose a respawn destination.", []promptChoice{
		{label: "Ardougne", run: func() { p.SetAttribute(rolArdougneAttr, true) }},
		{label: "Default", run: func() { p.SetAttribute(rolArdougneAttr, false) }},
	})
}

// ringOfLifeMenu is the max cape's "Ring of Life settings".
func (s *state) ringOfLifeMenu(p *game.Player) {
	s.promptChoices(p, "Select an option", []promptChoice{
		{label: "Ring of Life effect", run: func() { s.toggleEffect(p) }},
		{label: "Ring of life respawn", run: func() { s.toggleRespawn(p) }},
		{label: "Cancel", run: func() {}},
	})
}

// ringOfLife answers "skillcape:ring-of-life"
// {player, active, destination}: whether a worn cape
// (Defence or max) saves the player, and where to (absent:
// their respawn point).
func (s *state) ringOfLife(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || !hasPerk(p, "DEFENCE", false) || p.GetAttribute(rolOffAttr) == true {
		return
	}
	request["active"] = true
	if p.GetAttribute(rolArdougneAttr) == true {
		request["destination"] = ardougneMarket
	}
}

// ammoRecovery answers "skillcape:ammo-recovery"
// {player, recovery}: a worn Ranging (or max) cape's share.
func (s *state) ammoRecovery(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || request["recovery"] != nil {
		return
	}
	// Max capes combined with an Ava's device keep that
	// device's own rate (Wiki: Max cape).
	if combined := combinedByCape[capeSlotID(p)]; combined != nil {
		label := strings.ToLower(combined.Label)
		if strings.Contains(label, "assembler") {
			request["recovery"] = assemblerRecovery
		} else if strings.Contains(label, "accumulator") {
			request["recovery"] = accumulatorRecovery
		}
		return
	}
	if !hasPerk(p, "RANGED", false) {
		return
	}
	if p.GetAttribute(vorkathAttr) == true {
		request["recovery"] = assemblerRecovery
	} else {
		request["recovery"] = accumulatorRecovery
	}
}

func (s *state) upgradeWithVorkathHead(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	head := objIDOf(s, "vorkath_head")
	if head < 0 {
		return
	}
	var other int
	switch {
	case event.UsedItemID == head:
		other = event.UsedWithItemID
	case event.UsedWithItemID == head:
		other = event.UsedItemID
	default:
		return
	}
	if !capeHasPerk(other, "RANGED") || combinedByCape[other] != nil {
		return
	}
	event.Handled = true
	if p.GetAttribute(vorkathAttr) == true {
		p.SendMessage("Your cape has already been upgraded.")
		return
	}
	if p.Inventory() != nil {
		p.Inventory().DeleteNumber(head, 1)
	}
	p.SetAttribute(vorkathAttr, true)
	p.SendMessage("You use Vorkath's head on your cape. It will now save more of your ammunition.")
}

// accumulatorJunk answers "skillcape:accumulator-junk"
// {player, gathering}: the Commune setting.
func (s *state) accumulatorJunk(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if p, _ := request["player"].(*game.Player); p != nil {
		request["gathering"] = p.GetAttribute(junkOffAttr) != true
	}
}

// --- Cape options ------------------------------------------

var capeOptionHandlers = map[string]map[string]func(s *state, p *game.Player){
	"AGILITY":   {"Stamina Boost": func(s *state, p *game.Player) { s.staminaBoost(p) }},
	"HERBLORE":  {"Search": func(s *state, p *game.Player) { s.searchPestle(p) }},
	"FLETCHING": {"Search": func(s *state, p *game.Player) { s.searchGrapple(p) }},
	"MAGIC": {
		"Spellbook": func(s *state, p *game.Player) { s.spellbookMenu(p) },
		"Check":     func(s *state, p *game.Player) { s.checkSpellbook(p) },
	},
	"RANGED": {"Commune": func(s *state, p *game.Player) { s.commune(p) }},
	"DEFENCE": {
		"Toggle Effect":  func(s *state, p *game.Player) { s.toggleEffect(p) },
		"Toggle Respawn": func(s *state, p *game.Player) { s.toggleRespawn(p) },
	},
}

func (s *state) capeOption(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	c := capeByItem[event.ItemID]
	if c == nil {
		return
	}
	handlers := capeOptionHandlers[c.SkillKey]
	if handlers == nil {
		return
	}
	option, sub := itemOption(event)
	handler, ok := handlers[option]
	if !ok {
		return
	}
	event.Handled = true
	if c.SkillKey == "MAGIC" && sub != "" {
		s.changeSpellbook(event.Player, sub)
	} else {
		handler(s, event.Player)
	}
}

// operateOption forwards a mounted cape's option
// ("skillcape:operate"): it runs as the item would.
func (s *state) operateOption(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if handled, _ := request["handled"].(bool); handled {
		return
	}
	event := operateEvent(request)
	if event == nil {
		return
	}
	s.capeOption(event)
	if event.Handled {
		request["handled"] = true
	}
}

func attachOptions(s *state) {
	if s == nil || s.api == nil {
		return
	}
	s.api.PersistAttribute(rolOffAttr, false)
	s.api.PersistAttribute(rolArdougneAttr, false)
	s.api.PersistAttribute(junkOffAttr, false)
	s.api.PersistAttribute(vorkathAttr, false)
	s.api.PersistAttribute(dailyAttr)
	s.api.OnItemAction(s.capeOption)
	s.api.OnCustomEvent("skillcape:operate", s.operateOption)
	s.api.OnCustomEvent("skillcape:ring-of-life", s.ringOfLife)
	s.api.OnCustomEvent("skillcape:accumulator-junk", s.accumulatorJunk)
	s.api.OnCustomEvent("skillcape:ammo-recovery", s.ammoRecovery)
	s.api.OnItemOnItem(s.upgradeWithVorkathHead, nil)
	s.api.OnPlayerLogin(s.syncOptionVarbits)
}
