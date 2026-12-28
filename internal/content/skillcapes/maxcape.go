package skillcapes

// MaxCape.SkillCapes.js (432 lines), the Mac / combine half: the
// max cape (https://oldschool.runescape.wiki/w/Max_cape; rsprox
// captures for the menus, combining and disassembling).
//
//   - Mac sells it with its hood for 2,376,000 coins to a player
//     with every skill at 99, through his Wiki transcript, and buys
//     any max cape back for 80% ("Sell your max cape and hood
//     back?"), returning the item a combined cape was made from.
//     He hands out spare hoods.
//   - Combining: one of the listed capes used on it, with the max
//     hood carried ("You need your max cape hood to be able to
//     combine those."), makes the combined cape and hood. A knife
//     takes a combined cape apart again into the max cape and the
//     original item. Preset (untradeable, unbankable) copies never
//     combine: refused at the prompt, and only unrestricted
//     instances are consumed at Yes. A locked ("(l)", Trouver
//     parchment) item combines without the warning that it will be
//     lost; an unblessed Dizana's quiver is refused outright.
//
// The cape's own options (Teleports, Spellbook, Features, worn
// guild/skilling/POH entries, MaxCape:218-316) dispatch into the
// Teleports and Options units' state methods (goTo/openMenu/
// chooseFrom, searchMenu/ringOfLifeMenu/commune/staminaBoost, the
// spellbook trio), as upstream's requires do.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// macName is MAC (MaxCape:19): Mac is found by cache name.
	macName = "Mac"
	// maxPresetText is PRESET_TEXT (MaxCape:20).
	maxPresetText = "Preset items cannot be used for this."
	// Transcript variant names (MaxCape:21-23).
	macHasCapeVariant = "standard-dialogue-if-the-player-has-a-max-cape-in-their-inventory"
	macNoCapeVariant  = "standard-dialogue-if-the-player-does-not-have-a-max-cape-in-their-bank-or-inventory"
	macHoodVariant    = "using-items-on-mac-using-any-max-hood-variant-on-mac"
	// Quest keys Mac's transcript conditions ask about
	// (MaxCape:24-25).
	macWGSQuest = "while_guthix_sleeps"
	macDS2Quest = "dragon_slayer_ii"
	// Dialogue colour tags (MaxCape:26-27).
	maxNavy  = "<col=000080>"
	maxBlack = "<col=000000>"
	// maxKnifeID is ItemIdentifiers.KNIFE, the cache gameval
	// "knife" resolved against the rev-242 cache.
	maxKnifeID = 946
)

// maxUnit is the MaxCape unit's state: the shared plugin state plus
// injectable seams (tests). Production wires prompt to the Api's
// multi-chatbox prompt, maxedFn/nameFn/boxFn to common.go's
// helpers, and msgFn to Player.SendMessage.
type maxUnit struct {
	s       *state
	prompt  func(p *game.Player, title string, pairs ...any) bool
	maxedFn func(p *game.Player) bool
	nameFn  func(p *game.Player, id int) string
	boxFn   func(p *game.Player, text string)
	msgFn   func(p *game.Player, text string)
}

func newMaxUnit(s *state) *maxUnit {
	u := &maxUnit{
		s:       s,
		maxedFn: maxed,
		nameFn:  itemName,
		boxFn:   messageBox,
		msgFn:   func(p *game.Player, text string) { p.SendMessage(text) },
	}
	u.prompt = func(p *game.Player, title string, pairs ...any) bool {
		if s == nil {
			return false
		}
		return s.menu(p, title, pairs...)
	}
	return u
}

// emit fires a custom event through the shared state, falling back
// to the Api when common.go left emit unset.
func (u *maxUnit) emit(name string, payload any) {
	if u.s == nil {
		return
	}
	if u.s.emit != nil {
		u.s.emit(name, payload)
	} else if u.s.api != nil {
		u.s.api.EmitCustomEvent(name, payload)
	}
}

// combinedForCape / combinedForItem are the single lookup points
// into common.go's combined tables, so the map value form lives in
// exactly one place per direction.
func combinedForCape(capeID int) *combinedCape {
	return combinedByCape[capeID]
}

func combinedForItem(itemID int) *combinedCape {
	return combinedByItem[itemID]
}

// isAnyMaxCape reports whether id is the max cape or any combined
// variant (isAnyMaxCape, MaxCape:43-45).
func isAnyMaxCape(id int) bool {
	return isMaxCape(id) || combinedForCape(id) != nil
}

// hoodForMaxCape is the hood matching a max or combined cape id, or
// -1 (hoodFor, MaxCape:47-49; upstream's null).
func hoodForMaxCape(capeID int) int {
	if isMaxCape(capeID) {
		return maxHoodID
	}
	if c := combinedForCape(capeID); c != nil {
		return c.Hood
	}
	return -1
}

// maxCapeInInventory is the first max or combined cape the player
// carries, or -1 (maxCapeInInventory, MaxCape:51-53).
func maxCapeInInventory(p *game.Player) int {
	for _, item := range p.Inventory().Items() {
		if isAnyMaxCape(item.ID()) {
			return item.ID()
		}
	}
	return -1
}

func macCoins(p *game.Player) int {
	return p.Inventory().GetAmount(game.CoinsItemID)
}

// questComplete asks the quest runtime (questComplete,
// MaxCape:55-59). An unanswered query (quest unregistered) reads
// false, as upstream's untouched request does.
func (u *maxUnit) questComplete(p *game.Player, key string) bool {
	req := &game.QuestStateRequest{Player: p, Key: key}
	u.emit("quest:is-complete", req)
	return req.Complete
}

var catspeakRe = regexp.MustCompile(`(?i)^catspeak amulet`)

// wearingCatspeak reports whether the amulet slot holds a catspeak
// amulet (wearingCatspeak, MaxCape:61-64).
func (u *maxUnit) wearingCatspeak(p *game.Player) bool {
	amulet := p.Equipment().ItemAt(game.AmuletSlot)
	return catspeakRe.MatchString(u.nameFn(p, amulet.ID()))
}

// --- Mac -----------------------------------------------------------------------

func macIsMacName(name string) bool { return name == macName }

// macVariant picks Mac's transcript variant by whether a max cape
// is carried (macVariant, MaxCape:72-75).
func (u *maxUnit) macVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.Definition == nil || !macIsMacName(ctx.Definition.Name()) {
		return nil
	}
	if maxCapeInInventory(ctx.Player) >= 0 {
		return plugins.DialogueVariant(macHasCapeVariant)
	}
	return plugins.DialogueVariant(macNoCapeVariant)
}

// hasMatchingHood reports whether the carried max cape's hood is
// also carried (hasMatchingHood, MaxCape:95-98).
func hasMatchingHood(p *game.Player) bool {
	cape := maxCapeInInventory(p)
	return cape >= 0 && p.Inventory().Contains(hoodForMaxCape(cape))
}

// macConditions is MAC_CONDITIONS (MaxCape:77-93), in upstream
// order: the first pattern matching the transcript's prose answers.
// Note the order is load-bearing ("does not have a total level"
// before "has a total level", the DS2/catspeak rows before the
// plain DS2 row).
func (u *maxUnit) macConditions() []struct {
	pattern *regexp.Regexp
	answer  func(p *game.Player) bool
} {
	return []struct {
		pattern *regexp.Regexp
		answer  func(p *game.Player) bool
	}{
		{regexp.MustCompile(`(?i)does not have a total level of 2376`), func(p *game.Player) bool { return !u.maxedFn(p) }},
		{regexp.MustCompile(`(?i)has a total level of 2376`), func(p *game.Player) bool { return u.maxedFn(p) }},
		{regexp.MustCompile(`(?i)While Guthix Sleeps hasn't been completed`), func(p *game.Player) bool { return !u.questComplete(p, macWGSQuest) }},
		{regexp.MustCompile(`(?i)While Guthix Sleeps has been completed`), func(p *game.Player) bool { return u.questComplete(p, macWGSQuest) }},
		{regexp.MustCompile(`(?i)does not have at least two free inventory spaces`), func(p *game.Player) bool { return p.Inventory().GetFreeSlots() < 2 }},
		{regexp.MustCompile(`(?i)has at least two free inventory spaces`), func(p *game.Player) bool { return p.Inventory().GetFreeSlots() >= 2 }},
		{regexp.MustCompile(`(?i)less than 2,376,000 coins`), func(p *game.Player) bool { return macCoins(p) < maxPrice }},
		{regexp.MustCompile(`(?i)at least 2,376,000 coins`), func(p *game.Player) bool { return macCoins(p) >= maxPrice }},
		{regexp.MustCompile(`(?i)has not completed Dragon Slayer II and does not have a catspeak`), func(p *game.Player) bool {
			return !u.questComplete(p, macDS2Quest) && !u.wearingCatspeak(p)
		}},
		{regexp.MustCompile(`(?i)has not completed Dragon Slayer II and has a catspeak`), func(p *game.Player) bool {
			return !u.questComplete(p, macDS2Quest) && u.wearingCatspeak(p)
		}},
		{regexp.MustCompile(`(?i)completed Dragon Slayer II`), func(p *game.Player) bool { return u.questComplete(p, macDS2Quest) }},
		{regexp.MustCompile(`(?i)only has the cape in their inventory`), func(p *game.Player) bool { return !hasMatchingHood(p) }},
		{regexp.MustCompile(`(?i)has the matching hood in their inventory`), func(p *game.Player) bool { return hasMatchingHood(p) }},
		{regexp.MustCompile(`(?i)does not have any free inventory space`), func(p *game.Player) bool { return p.Inventory().GetFreeSlots() == 0 }},
		{regexp.MustCompile(`(?i)has at least one free inventory space`), func(p *game.Player) bool { return p.Inventory().GetFreeSlots() > 0 }},
	}
}

// macCondition answers Mac's transcript conditions (macCondition,
// MaxCape:100-104). No match (or not Mac) returns nil: the playback
// takes its default branch, as upstream's null does.
func (u *maxUnit) macCondition(ev *plugins.NpcDialogueConditionEvent) *bool {
	if ev == nil || ev.Player == nil || ev.Definition == nil || !macIsMacName(ev.Definition.Name()) {
		return nil
	}
	for _, row := range u.macConditions() {
		if row.pattern.MatchString(ev.Text) {
			answer := row.answer(ev.Player)
			return &answer
		}
	}
	return nil
}

// macLine fills Mac's coin-count blank (macLine, MaxCape:106-110):
// "How about [amount of coins in inventory] gold?"
func (u *maxUnit) macLine(payload any) {
	ev, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || ev == nil || ev.Player == nil || !macIsMacName(ev.DefinitionName) {
		return
	}
	ev.Text = strings.Replace(ev.Text, "[amount of coins in inventory]",
		strconv.Itoa(macCoins(ev.Player)), 1)
}

// buyMaxCape sells the cape and hood (buyMaxCape, MaxCape:112-118):
// every skill at 99, the full price carried, and two free slots
// (the coins may not free a slot of their own — upstream checks
// space before taking them, and so does this).
func (u *maxUnit) buyMaxCape(p *game.Player) bool {
	if p == nil || !u.maxedFn(p) || macCoins(p) < maxPrice || p.Inventory().GetFreeSlots() < 2 {
		return false
	}
	p.Inventory().DeleteNumber(game.CoinsItemID, maxPrice)
	p.Inventory().Adds(maxCapeID, 1)
	p.Inventory().Adds(maxHoodID, 1)
	return true
}

// sellBackFits reports whether the coins and any item inside the
// cape all fit, once the cape and hood have gone (sellBackFits,
// MaxCape:120-127).
func sellBackFits(p *game.Player, cape int) bool {
	inventory := p.Inventory()
	hasCoins := inventory.Contains(game.CoinsItemID)
	if hasCoins && inventory.GetAddableAmount(game.NewItem(game.CoinsItemID, maxSellBack)) < maxSellBack {
		return false
	}
	freed := 1
	if inventory.Contains(hoodForMaxCape(cape)) {
		freed++
	}
	needed := 0
	if combinedForCape(cape) != nil {
		needed++
	}
	if !hasCoins {
		needed++
	}
	return inventory.GetFreeSlots()+freed >= needed
}

// sellBackCape sells a named carried max cape (and its hood, if
// carried) back for 80%, returning a combined cape's item
// (sellBack, MaxCape:129-143).
func (u *maxUnit) sellBackCape(p *game.Player, cape int) bool {
	if p == nil || cape < 0 {
		return false
	}
	inventory := p.Inventory()
	if !inventory.Contains(cape) {
		return false
	}
	if !sellBackFits(p, cape) {
		u.msgFn(p, "You don't have enough room for what Mac would give you.")
		return false
	}
	hood := hoodForMaxCape(cape)
	combined := combinedForCape(cape)
	inventory.DeleteNumber(cape, 1)
	if inventory.Contains(hood) {
		inventory.DeleteNumber(hood, 1)
	}
	inventory.Adds(game.CoinsItemID, maxSellBack)
	if combined != nil {
		inventory.Adds(combined.Item, 1)
	}
	return true
}

// sellBack sells the first carried max cape (sellBack's default
// argument, MaxCape:130).
func (u *maxUnit) sellBack(p *game.Player) bool {
	if p == nil {
		return false
	}
	return u.sellBackCape(p, maxCapeInInventory(p))
}

// ownedMaxCapes lists every distinct max/combined cape the player
// owns — inventory, equipment, then banks, in that order, the worn
// max id counting as the plain cape (ownedMaxCapes, MaxCape:145-156).
func ownedMaxCapes(p *game.Player) []int {
	seen := make(map[int]bool)
	var owned []int
	collect := func(items []game.Item) {
		for _, item := range items {
			id := item.ID()
			if !isAnyMaxCape(id) {
				continue
			}
			if id == maxWornID {
				id = maxCapeID
			}
			if !seen[id] {
				seen[id] = true
				owned = append(owned, id)
			}
		}
	}
	collect(p.Inventory().Items())
	collect(p.Equipment().Items())
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			collect(bank.Items())
		}
	}
	return owned
}

// chooseMaxHood hands out a spare hood (chooseHood,
// MaxCape:158-175): "Yip. No cost. What cape do you want a hood
// for?" — one hood per cape the player owns, chosen from a prompt
// when they own several (at most five entries, as upstream slices).
func (u *maxUnit) chooseMaxHood(p *game.Player) {
	capes := ownedMaxCapes(p)
	give := func(cape int) {
		if p.Inventory().GetFreeSlots() == 0 {
			return
		}
		p.Inventory().Adds(hoodForMaxCape(cape), 1)
		u.boxFn(p, "Mac hands you another hood for your cape.")
	}
	if len(capes) == 0 {
		u.msgFn(p, "You don't have a max cape.")
		return
	}
	if len(capes) == 1 {
		give(capes[0])
		return
	}
	if len(capes) > 5 {
		capes = capes[:5]
	}
	pairs := make([]any, 0, len(capes)*2)
	for _, cape := range capes {
		cape := cape
		pairs = append(pairs, u.nameFn(p, cape), plugins.PromptCallback(
			func(*game.Player, int, string) { give(cape) }))
	}
	u.prompt(p, "Select an option", pairs...)
}

var (
	macHandsOverRe = regexp.MustCompile(`(?i)hands over his cape`)
	macSellBackRe  = regexp.MustCompile(`(?i)You sell your cape (?:and hood )?back to Mac`)
	macWhichHoodRe = regexp.MustCompile(`(?i)which max hood variant`)
)

// macAction runs Mac's transcript hand-over steps (macAction,
// MaxCape:177-192).
func (u *maxUnit) macAction(payload any) {
	ev, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || ev == nil || ev.Player == nil || !macIsMacName(ev.DefinitionName) {
		return
	}
	p, text := ev.Player, ev.Text
	switch {
	case macHandsOverRe.MatchString(text):
		if !u.buyMaxCape(p) {
			u.msgFn(p, "You don't have enough coins or inventory space.")
			ev.Handled = true
			ev.End = true
		}
	case macSellBackRe.MatchString(text):
		if !u.sellBack(p) {
			ev.End = true
		}
		ev.Handled = true
	case macWhichHoodRe.MatchString(text):
		ev.Handled = true
		ev.End = true
		u.chooseMaxHood(p)
	}
}

// maxInsertCommas is Misc.insertCommasToNumber for the sell-back
// price (MaxCape:195).
func maxInsertCommas(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, digit := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(digit)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// maxSellPrompt asks the sell-back question (sellPrompt,
// MaxCape:194-202).
func (u *maxUnit) maxSellPrompt(p *game.Player, cape int) {
	name := "max cape"
	if !isMaxCape(cape) {
		name = u.nameFn(p, cape)
	}
	u.prompt(p, fmt.Sprintf("Sell your %s and hood back?", name),
		fmt.Sprintf("Yes - receive %s coins.", maxInsertCommas(maxSellBack)),
		plugins.PromptCallback(func(*game.Player, int, string) {
			hood := hoodForMaxCape(cape)
			hadHood := p.Inventory().Contains(hood)
			if u.sellBackCape(p, cape) {
				if hadHood {
					u.showMaxSale(p, cape, hood)
				} else {
					u.showMaxSale(p, cape, -1)
				}
			}
		}),
		"No, I've changed my mind.",
		plugins.PromptCallback(func(*game.Player, int, string) {}))
}

// showMaxSale shows the cape (and hood) sold (showSale,
// MaxCape:204-209; live RSProx 3146, the no-hood box in the
// transcript's words).
func (u *maxUnit) showMaxSale(p *game.Player, cape, hood int) {
	chain := game.NewDialogueChainBuilder()
	if hood < 0 {
		chain.Add(game.NewItemStatementDialogue(0, cape, "You sell your cape back to Mac."))
	} else {
		chain.Add(game.NewDoubleItemStatementDialogue(0, cape, hood, "You sell your cape and hood back to Mac."))
	}
	p.GetDialogueManager().StartDialogues(chain)
}

// askSaleByTalking intercepts the transcript's sell question, whose
// dump keeps a placeholder (askSaleByTalking, MaxCape:211-218;
// live asks the same question both ways, RSProx 3146).
func (u *maxUnit) askSaleByTalking(payload any) {
	ev, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || ev == nil || ev.Player == nil || !macIsMacName(ev.DefinitionName) {
		return
	}
	if !strings.Contains(ev.Prompt, "[max cape variant]") {
		return
	}
	cape := maxCapeInInventory(ev.Player)
	if cape < 0 {
		return
	}
	ev.Handled = true
	u.maxSellPrompt(ev.Player, cape)
}

// itemOnMac handles using a max cape or hood on Mac (itemOnMac,
// MaxCape:220-228): a cape asks the sell-back question; a hood
// plays his hood transcript variant.
func (u *maxUnit) itemOnMac(ev *plugins.PluginItemOnNpcEvent) {
	if ev == nil || ev.Player == nil || !macIsMacName(ev.DefinitionName) {
		return
	}
	if isAnyMaxCape(ev.ItemID) {
		ev.Handled = true
		u.maxSellPrompt(ev.Player, ev.ItemID)
		return
	}
	if ev.ItemID == maxHoodID || maxIsCombinedHood(ev.ItemID) {
		ev.Handled = true
		u.playMacTranscript(ev.Player, ev.Target, ev.NpcID, macHoodVariant)
	}
}

func maxIsCombinedHood(id int) bool {
	for i := range combined {
		if combined[i].Hood == id {
			return true
		}
	}
	return false
}

// playMacTranscript plays one of Mac's transcript variants through
// the npc-dialogue:start seam (Common.playTranscript).
func (u *maxUnit) playMacTranscript(p *game.Player, npc *game.NPC, npcID int, variant string) bool {
	req := &game.StartNamedRequest{
		Player:         p,
		NPC:            npc,
		NPCID:          npcID,
		HasNPCID:       true,
		DefinitionName: macName,
		DefinitionID:   npcID,
		Variant:        variant,
		HasVariant:     true,
	}
	u.emit("npc-dialogue:start", req)
	return req.Handled
}

// --- The cape's options -----------------------------------------------------------------

// maxTeleportChoices is TELEPORT_CHOICES (MaxCape:31-35): the guild
// and skilling destinations, then the house portals.
var maxTeleportChoices = append([]string{
	"Warrior's Guild", "Fishing Guild", "Crafting Guild", "Farming Guild", "Otto's Grotto",
	"Carnivorous chinchompas (Feldip Hills)", "Black Chinchompas (Wilderness)", "Hunter Guild", "The Pandemonium",
}, houseChoices...)

// maxFeatureChoices / maxSailingFeatures are FEATURE_CHOICES /
// SAILING_FEATURES (MaxCape:36-37).
var (
	maxFeatureChoices  = []string{"Search", "Ring of Life settings", "Commune", "Stamina Boost"}
	maxSailingFeatures = []string{"Teleport Boat (Pandemonium)", "Rename Boat"}
)

const (
	// maxTeleportsTitle is TELEPORTS_TITLE (MaxCape:30).
	maxTeleportsTitle = "Select a destination"
	// maxNotMaxedText is NOT_MAXED_TEXT (MaxCape:29).
	maxNotMaxedText = "You need to have level 99 in all of the skills to use this."
)

// maxFeatures runs the Features option (features, MaxCape:220-235):
// a submenu entry runs directly; otherwise the menu, with the
// sailing pair behind "More...".
func (u *maxUnit) maxFeatures(p *game.Player, sub string) {
	run := func(label string) {
		switch {
		case label == "Search":
			u.s.searchMenu(p)
		case strings.HasPrefix(strings.ToLower(label), "ring of life"):
			u.s.ringOfLifeMenu(p)
		case label == "Commune":
			u.s.commune(p)
		case label == "Stamina Boost":
			u.s.staminaBoost(p)
		case strings.Contains(label, "Teleport Boat"):
			u.s.goTo(p, "Teleport boat to the Pandemonium")
		case strings.Contains(label, "Rename Boat"):
			u.s.goTo(p, "Rename boat")
		default:
			u.s.goTo(p, label)
		}
	}
	if sub != "" {
		run(sub)
		return
	}
	pairs := make([]any, 0, (len(maxFeatureChoices)+1)*2)
	for _, label := range maxFeatureChoices {
		label := label
		pairs = append(pairs, label, plugins.PromptCallback(
			func(*game.Player, int, string) { run(label) }))
	}
	pairs = append(pairs, "More...", plugins.PromptCallback(func(*game.Player, int, string) {
		more := make([]any, 0, (len(maxSailingFeatures)+1)*2)
		for _, label := range maxSailingFeatures {
			label := label
			more = append(more, label, plugins.PromptCallback(
				func(*game.Player, int, string) { run(label) }))
		}
		more = append(more, "Cancel", plugins.PromptCallback(func(*game.Player, int, string) {}))
		u.prompt(p, "Select an option", more...)
	}))
	u.prompt(p, "Select an option", pairs...)
}

// maxSpellbook runs the Spellbook option (spellbook,
// MaxCape:237-241).
func (u *maxUnit) maxSpellbook(p *game.Player, sub string) {
	switch {
	case sub == "Check":
		u.s.checkSpellbook(p)
	case sub != "":
		u.s.changeSpellbook(p, sub)
	default:
		u.s.spellbookMenu(p)
	}
}

// maxSubmenu shows a worn option's submenu entries when the click
// did not come from one (submenu, MaxCape:243-249): the house
// portals as the menu interface, the rest as a chat menu. The
// labels come from the cache's worn params through common.go's
// wornSubOptions seam; uninstalled it answers none, so the POH
// list falls back to the house choices (upstream's own fallback)
// and the guild/skilling menus fail closed empty.
func (u *maxUnit) maxSubmenu(p *game.Player, ev *plugins.PluginItemActionEvent, option string) {
	op := ev.ClickType - 2
	var labels []string
	if u.s != nil {
		labels = u.s.wornSubOptions(ev.ItemID, op)
	}
	if option == "POH Portals" {
		if len(labels) == 0 {
			labels = houseChoices
		}
		u.s.openMenu(p, houseMenuTitle, labels, nil)
		return
	}
	if len(labels) > 5 {
		labels = labels[:5]
	}
	u.s.chooseFrom(p, "Select an option", labels)
}

// maxCapeOption dispatches the max/combined cape's options
// (maxCapeOption, MaxCape:251-284).
func (u *maxUnit) maxCapeOption(ev *plugins.PluginItemActionEvent) {
	if ev == nil || ev.Player == nil || u.s == nil {
		return
	}
	if !isMaxCape(ev.ItemID) && combinedForCape(ev.ItemID) == nil {
		return
	}
	option, sub := itemOptionOf(ev)
	p := ev.Player
	switch option {
	case "Teleports":
		// The teleports need every skill at 99, as wearing the
		// cape does.
		if !u.maxedFn(p) {
			u.boxFn(p, maxNotMaxedText)
		} else if sub != "" {
			u.s.goTo(p, sub)
		} else {
			u.s.openMenu(p, maxTeleportsTitle, maxTeleportChoices, nil)
		}
	case "Spellbook":
		u.maxSpellbook(p, sub)
	case "Features":
		u.maxFeatures(p, sub)
	case "Home", "Crafting Guild":
		u.s.goTo(p, option)
	case "Guild Teleports", "Skilling Areas", "POH Portals":
		if sub != "" {
			u.s.goTo(p, sub)
		} else {
			u.maxSubmenu(p, ev, option)
		}
	case "Commune":
		u.s.commune(p)
	default:
		return
	}
	ev.Handled = true
}

// maxOperateOption forwards a mounted cape's option
// ("skillcape:operate", MaxCape:424-425): it runs as the item
// would.
func (u *maxUnit) maxOperateOption(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if handled, _ := request["handled"].(bool); handled {
		return
	}
	ev := operateEvent(request)
	if ev == nil {
		return
	}
	u.maxCapeOption(ev)
	if ev.Handled {
		request["handled"] = true
	}
}

// --- Combining and disassembling ------------------------------------------------

// maxRestricted reports whether an item copy carries preset-style
// restrictions (restricted, MaxCape:320-326): preset, untradeable
// or unbankable meta. Such copies never convert.
func maxRestricted(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

// maxPlainSlot is the slot of an unrestricted copy of the item —
// the instance actually consumed — or -1 (plainSlot, MaxCape:328-331).
func maxPlainSlot(p *game.Player, itemID int) int {
	for slot, item := range p.Inventory().Items() {
		if item.ID() == itemID && !maxRestricted(item) {
			return slot
		}
	}
	return -1
}

// combineMaxCape consumes the max cape, max hood and item and
// grants the combined cape and hood (combine, MaxCape:333-344).
// All three must have an unrestricted copy; if any vanished since
// the prompt, nothing happens.
func (u *maxUnit) combineMaxCape(p *game.Player, c *combinedCape) {
	if p == nil || c == nil {
		return
	}
	slots := []int{
		maxPlainSlot(p, maxCapeID),
		maxPlainSlot(p, maxHoodID),
		maxPlainSlot(p, c.Item),
	}
	for _, slot := range slots {
		if slot < 0 {
			return
		}
	}
	for _, slot := range slots {
		p.Inventory().DeleteAtSlot(slot, 1, true)
	}
	p.Inventory().Adds(c.Cape, 1)
	p.Inventory().Adds(c.Hood, 1)
	chain := game.NewDialogueChainBuilder().Add(
		game.NewItemStatementDialogue(0, c.Cape,
			fmt.Sprintf("You combine your %s and max cape as one.", c.Label)))
	p.GetDialogueManager().StartDialogues(chain)
}

// combineOnUse handles an item used on the max cape (either order)
// (combineOnUse, MaxCape:346-370).
func (u *maxUnit) combineOnUse(ev *plugins.PluginItemOnItemEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	var other int
	switch {
	case ev.UsedItemID == maxCapeID:
		other = ev.UsedWithItemID
	case ev.UsedWithItemID == maxCapeID:
		other = ev.UsedItemID
	default:
		return
	}
	p := ev.Player
	if other == combinedNotBlessed {
		ev.Handled = true
		u.msgFn(p, "You can only combine a Blessed dizana's quiver with a max cape.")
		return
	}
	c := combinedForItem(other)
	if c == nil {
		return
	}
	ev.Handled = true
	if maxRestricted(ev.UsedItem) || maxRestricted(ev.UsedWithItem) {
		u.msgFn(p, maxPresetText)
		return
	}
	if !p.Inventory().Contains(maxHoodID) {
		u.msgFn(p, "You need your max cape hood to be able to combine those.")
		return
	}
	name := u.nameFn(p, other)
	yes := plugins.PromptCallback(func(*game.Player, int, string) { u.combineMaxCape(p, c) })
	no := plugins.PromptCallback(func(*game.Player, int, string) {})
	if c.Locked {
		// A locked (Trouver) item is not lost, so no loss warning.
		u.prompt(p, fmt.Sprintf("Combine your %s with your max cape?", name),
			"Yes - combine this item with your max cape.", yes,
			"No! I don't want to lose my item.", no)
	} else {
		u.prompt(p, fmt.Sprintf("You will lose your %s if you proceed!", c.Label),
			"Yes - combine this item with your max cape and lose it.", yes,
			"No! I don't want to lose my item.", no)
	}
}

// disassembleMaxCape takes a combined cape apart (disassemble,
// MaxCape:372-391): the max cape takes the combined cape's slot and
// the item needs another; a carried matching hood turns back into
// a max hood too, so the pair can be combined again (not captured
// live — the recorded player's hoods were banked).
func (u *maxUnit) disassembleMaxCape(p *game.Player, c *combinedCape) {
	if p == nil || c == nil {
		return
	}
	inventory := p.Inventory()
	if !inventory.Contains(c.Cape) {
		return
	}
	if inventory.GetFreeSlots() < 1 {
		u.msgFn(p, "You don't have enough inventory space to disassemble that.")
		return
	}
	name := u.nameFn(p, c.Cape)
	inventory.DeleteNumber(c.Cape, 1)
	inventory.Adds(maxCapeID, 1)
	inventory.Adds(c.Item, 1)
	if inventory.Contains(c.Hood) {
		inventory.DeleteNumber(c.Hood, 1)
		inventory.Adds(maxHoodID, 1)
	}
	chain := game.NewDialogueChainBuilder().Add(
		game.NewDoubleItemStatementDialogue(0, maxCapeID, c.Item,
			fmt.Sprintf("You disassemble your %s%s%s back into its original form.", maxNavy, name, maxBlack)))
	p.GetDialogueManager().StartDialogues(chain)
}

// disassembleOnUse handles a knife used on a combined cape (either
// order) (disassembleOnUse, MaxCape:393-410): two statement boxes,
// then the confirmation prompt.
func (u *maxUnit) disassembleOnUse(ev *plugins.PluginItemOnItemEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	var capeID int
	switch {
	case ev.UsedItemID == maxKnifeID:
		capeID = ev.UsedWithItemID
	case ev.UsedWithItemID == maxKnifeID:
		capeID = ev.UsedItemID
	default:
		return
	}
	c := combinedForCape(capeID)
	if c == nil {
		return
	}
	ev.Handled = true
	p := ev.Player
	name := u.nameFn(p, c.Cape)
	steps := []talkStep{
		{statement: fmt.Sprintf(
			"Are you sure you wish to disassemble your %s? You'll receive %s1x Max cape%s and %s1x %s%s.",
			name, maxNavy, maxBlack, maxNavy, u.nameFn(p, c.Item), maxBlack)},
		{statement: fmt.Sprintf(
			"If you proceed you'll need both a %sMax cape%s and a %sMax hood%s to make it again.",
			maxNavy, maxBlack, maxNavy, maxBlack)},
		{action: func() {
			u.prompt(p, fmt.Sprintf("Disassemble the %s%s%s?", maxNavy, name, maxBlack),
				"Yes, disassemble it.",
				plugins.PromptCallback(func(*game.Player, int, string) { u.disassembleMaxCape(p, c) }),
				"No, leave it as is.",
				plugins.PromptCallback(func(*game.Player, int, string) {}))
		}},
	}
	if u.s != nil {
		u.s.talk(p, steps)
	} else {
		talk(p, steps)
	}
}

// attachMaxCape wires the MaxCape unit (attachMaxCape,
// MaxCape:416-430).
func attachMaxCape(s *state) {
	if s == nil || s.api == nil {
		return
	}
	u := newMaxUnit(s)
	s.api.OnNpcDialogueVariant(u.macVariant)
	s.api.OnNpcDialogueCondition(u.macCondition)
	s.api.OnCustomEvent("npc-dialogue:line", u.macLine)
	s.api.OnCustomEvent("npc-dialogue:action", u.macAction)
	s.api.OnCustomEvent("npc-dialogue:menu", u.askSaleByTalking)
	s.api.OnItemOnNpc(u.itemOnMac, nil)
	s.api.OnItemAction(u.maxCapeOption)
	s.api.OnCustomEvent("skillcape:operate", u.maxOperateOption)
	s.api.OnItemOnItem(u.combineOnUse, nil)
	s.api.OnItemOnItem(u.disassembleOnUse, nil)
}
