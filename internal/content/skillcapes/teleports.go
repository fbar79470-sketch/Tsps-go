package skillcapes

// Teleports: the Go port of Teleports.SkillCapes.js (256
// lines). Skillcape teleports (Wiki: Cape of
// Accomplishment; tiles and menus from rsprox captures):
//
//   - Strength: Warriors' Guild. Crafting: Crafting Guild.
//     Farming: Farming Guild. Fishing: Fishing Guild and
//     Otto's Grotto. All unlimited.
//   - Hunter: the Hunter Guild once Guildmaster Apatura has
//     enhanced the cape (it must be worn or carried when
//     talking to him), and five teleports a day to the
//     carnivorous or black chinchompa hunting areas ("You
//     have # teleports remaining today.", varbit
//     chinchompa_teleports). Its inventory Teleport asks
//     "Which hunting location would you like to teleport
//     to?".
//   - Construction: the player's house or any house
//     portal. Its inventory Teleport opens the menu
//     interface "House portal teleports"; Tele to POH goes
//     straight home.
//   - Sailing: The Pandemonium and a moored boat (the
//     Sailing plugin's "sailing:cape-teleport").
//
// Every teleport is the standard cast. The max cape reuses
// goTo/openMenu/chooseFrom for its own menus.
//
// GAP (named, fail closed): worn teleport options arrive
// on the equipment tab, whose item-action emit does not
// exist in Go yet (see boost.go); inventory options and
// the mounted-cape "skillcape:operate" forward work. A
// submenu pick likewise carries no label in Go yet
// (SubOption is "" from the emit sites), so a sub pick
// falls back to the option's own action.

import (
	"regexp"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	hunterGuildAttr       = "skillcapes:hunter-guild-teleport"
	chinchompaKey         = "chinchompa"
	chinchompaVarbitID    = 4819 // "chinchompa_teleports", rev-242 cache
	chinchompaPerDay      = 5    // data/skillcapes.json chinchompaTeleportsPerDay
	apaturaName           = "Guildmaster Apatura"
	apaturaUpgradeVariant = "upgrading-a-skillcape"
	hunterPrompt          = "Which hunting location would you like to teleport to?"
	houseMenuTitle        = "House portal teleports"
	notAvailableText      = "That isn't available yet."
)

// The menu interface (187), opened through its script as
// the spirit trees do.
const (
	menuInterface       = 187
	menuChoicesChild    = 3
	mainModalUID        = (161 << 16) | 16
	scriptMainModalOpen = 2524
	scriptMenu          = 217
	scriptRestoreInput  = 2158
	pauseButtonFlag     = 1
	menuSlots           = 127
	menuAttr            = "skillcapes:menu"
)

var hunterChoices = []string{
	"Hunter Guild",
	"Carnivorous chinchompas (Feldip Hills)",
	"Black chinchompas (Wilderness)",
}

var houseChoices = []string{
	"Home", "Rimmington", "Taverley", "Pollnivneach", "Hosidius",
	"Aldarin", "Rellekka", "Brimhaven", "Yanille", "Prifddinas",
}

var sailingChoices = []string{
	"Teleport to the Pandemonium", "Teleport boat to the Pandemonium",
	"Teleport to a boat", "Teleport to a boat (last one)",
}

// teleportTiles is data/skillcapes.json "teleports",
// keyed by destinationKey.
var teleportTiles = map[string]game.Location{
	"warriors guild":          {X: 2865, Y: 3546, Z: 0},
	"crafting guild":          {X: 2931, Y: 3286, Z: 0},
	"farming guild":           {X: 1247, Y: 3726, Z: 0},
	"fishing guild":           {X: 2604, Y: 3401, Z: 0},
	"ottos grotto":            {X: 2504, Y: 3484, Z: 0},
	"hunter guild":            {X: 1558, Y: 3046, Z: 0},
	"carnivorous chinchompas": {X: 2556, Y: 2916, Z: 0},
	"black chinchompas":       {X: 3141, Y: 3776, Z: 0},
}

// housePortalTiles is data/skillcapes.json "housePortals".
var housePortalTiles = map[string]game.Location{
	"rimmington":   {X: 2954, Y: 3224, Z: 0},
	"taverley":     {X: 2894, Y: 3465, Z: 0},
	"pollnivneach": {X: 3340, Y: 3004, Z: 0},
	"hosidius":     {X: 1744, Y: 3517, Z: 0},
	"aldarin":      {X: 1422, Y: 2965, Z: 0},
	"rellekka":     {X: 2670, Y: 3632, Z: 0},
	"brimhaven":    {X: 2758, Y: 3178, Z: 0},
	"yanille":      {X: 2544, Y: 3095, Z: 0},
	"prifddinas":   {X: 3239, Y: 6076, Z: 0},
}

// destinationAliases: "Carnivorous chinchompas (Feldip
// Hills)" -> "carnivorous chinchompas", with the cache's
// aliases (ALIASES).
var destinationAliases = map[string]string{
	"feldip hills":                     "carnivorous chinchompas",
	"the pandemonium":                  "pandemonium",
	"teleport to the pandemonium":      "pandemonium",
	"teleport boat to the pandemonium": "boat to pandemonium",
	"teleport boat":                    "boat to pandemonium",
	"teleport to a boat":               "boat",
	"last boat":                        "last-boat",
	"tele to poh":                      "home",
}

var (
	lastBoatPattern = regexp.MustCompile(`last one|last boat`)
	parenPattern    = regexp.MustCompile(`\(.*?\)`)
	spacePattern    = regexp.MustCompile(`\s+`)
)

// destinationKey normalizes a menu/option label to its
// destination key.
func destinationKey(label string) string {
	raw := strings.ToLower(label)
	if lastBoatPattern.MatchString(raw) {
		return "last-boat"
	}
	key := parenPattern.ReplaceAllString(raw, "")
	key = strings.ReplaceAll(key, "'", "")
	key = strings.TrimSpace(spacePattern.ReplaceAllString(key, " "))
	if alias, ok := destinationAliases[key]; ok {
		return alias
	}
	return key
}

// capeSender is the session surface the cape menus and
// varbit syncs send through (PacketSender in TS);
// *session.Session satisfies it.
type capeSender interface {
	SendVarbit(id, value int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
}

func capeSenderOf(p *game.Player) capeSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(capeSender)
	return sender
}

// chooseFrom asks with a chatbox prompt; each label runs
// goTo for that label.
func (s *state) chooseFrom(p *game.Player, title string, labels []string) {
	pairs := make([]any, 0, len(labels)*2)
	for _, label := range labels {
		label := label
		pairs = append(pairs, label, plugins.PromptCallback(
			func(*game.Player, int, string) { s.goTo(p, label) }))
	}
	s.menu(p, title, pairs...)
}

func hunterGuildUnlocked(p *game.Player) bool {
	return p != nil && p.GetAttribute(hunterGuildAttr) == true
}

func (s *state) syncChinchompaVarbit(p *game.Player) {
	sendVarbit(p, chinchompaVarbitID, dailyUses(p, chinchompaKey))
}

func (s *state) chinchompaTeleport(p *game.Player, tile game.Location) {
	if dailyUses(p, chinchompaKey) >= chinchompaPerDay {
		p.SendMessage("You have used all of your teleports for today.")
		return
	}
	teleport(p, tile, func() {
		used := useDaily(p, chinchompaKey)
		s.syncChinchompaVarbit(p)
		p.SendMessage("You have " + strconv.Itoa(chinchompaPerDay-used) + " teleports remaining today.")
	})
}

// teleportHome asks Construction for the house destination
// ("construction:house-tablet", option "inside") and casts
// there, entering on arrival. The Go Construction answerer
// only fills a destination that is present and reports a
// refusal for no house, so the request seeds a destination
// and this fails closed when unanswered or refused.
func (s *state) teleportHome(p *game.Player) {
	request := map[string]any{
		"player":      p,
		"option":      "inside",
		"destination": game.Location{},
		"onArrival":   nil,
	}
	s.emitEvent("construction:house-tablet", request)
	if refused, _ := request["refused"].(bool); refused {
		return
	}
	destination, ok := request["destination"].(game.Location)
	onArrival, answered := request["onArrival"].(func(bool, bool))
	if !ok || !answered || onArrival == nil {
		return
	}
	teleport(p, destination, func() { onArrival(false, false) })
}

// goTo teleports to a labelled destination; false when the
// label is no teleport.
func (s *state) goTo(p *game.Player, label string) bool {
	if p == nil {
		return false
	}
	key := destinationKey(label)
	tile, hasTile := teleportTiles[key]
	if key == "hunter guild" {
		if !hunterGuildUnlocked(p) {
			p.SendMessage("Guildmaster Apatura at the Hunter Guild needs to enhance your cape first.")
			return true
		}
		teleport(p, tile, nil)
		return true
	}
	if key == "carnivorous chinchompas" || key == "black chinchompas" {
		s.chinchompaTeleport(p, tile)
		return true
	}
	if hasTile {
		teleport(p, tile, nil)
		return true
	}
	if key == "home" {
		s.teleportHome(p)
		return true
	}
	if portal, ok := housePortalTiles[key]; ok {
		teleport(p, portal, nil)
		return true
	}
	if key == "pandemonium" || key == "boat" || key == "last-boat" || key == "boat to pandemonium" {
		request := map[string]any{"player": p, "target": key, "handled": false}
		s.emitEvent("sailing:cape-teleport", request)
		if handled, _ := request["handled"].(bool); !handled {
			p.SendMessage(notAvailableText)
		}
		return true
	}
	if key == "rename boat" {
		request := map[string]any{"player": p, "handled": false}
		s.emitEvent("sailing:cape-rename-boat", request)
		if handled, _ := request["handled"].(bool); !handled {
			p.SendMessage(notAvailableText)
		}
		return true
	}
	return false
}

// --- The menu interface ------------------------------------

// menuHandlers holds each player's open menu pick handler
// (the WeakMap); the labels ride the menuAttr attribute,
// as TS.
var (
	menuMu       sync.Mutex
	menuHandlers = map[*game.Player]func(string){}
)

// openMenu shows the menu interface with a list of
// destinations (the house portals, the max cape's list).
// onChoose nil means goTo.
func (s *state) openMenu(p *game.Player, title string, labels []string, onChoose func(string)) {
	if p == nil {
		return
	}
	if onChoose == nil {
		onChoose = func(label string) { s.goTo(p, label) }
	}
	p.SetAttribute(menuAttr, append([]string(nil), labels...))
	menuMu.Lock()
	menuHandlers[p] = onChoose
	menuMu.Unlock()
	sender := capeSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendInterfaceScriptWithArgs(scriptMainModalOpen,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	p.SetInterfaceId(menuInterface)
	sender.SendSubInterface(mainModalUID, menuInterface, 0)
	sender.SendClientScript(scriptMenu,
		game.ClientScriptString(title),
		game.ClientScriptString(strings.Join(labels, "|")),
		game.ClientScriptInt(1))
	sender.SendInterfaceFlagsRange((menuInterface<<16)|menuChoicesChild, 0, menuSlots, pauseButtonFlag)
}

func (s *state) closeMenu(p *game.Player) {
	p.SetAttribute(menuAttr, nil)
	menuMu.Lock()
	delete(menuHandlers, p)
	menuMu.Unlock()
	if sender := capeSenderOf(p); sender != nil {
		sender.CloseSubInterface(mainModalUID)
		sender.SendInterfaceScriptWithArgs(scriptRestoreInput)
	}
	p.SetInterfaceId(-1)
}

// chooseMenu is the menu interface's pick click.
func (s *state) chooseMenu(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	groupID, childID := event.ButtonID>>16, event.ButtonID&0xffff
	if event.HasGroupID {
		groupID = event.GroupID
	}
	if event.HasChildID {
		childID = event.ChildID
	}
	if groupID != menuInterface || childID != menuChoicesChild {
		return
	}
	p := event.Player
	labels, _ := p.GetAttribute(menuAttr).([]string)
	menuMu.Lock()
	handler := menuHandlers[p]
	menuMu.Unlock()
	if labels == nil || handler == nil {
		return
	}
	event.Handled = true
	s.closeMenu(p)
	if event.Action >= 0 && event.Action < len(labels) {
		handler(labels[event.Action])
	}
}

// menuClosed drops an open menu closed by another route,
// restoring input.
func (s *state) menuClosed(payload any) {
	var p *game.Player
	var interfaceID int
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		p, interfaceID = event.Player, event.InterfaceID
	case *game.InterfaceClosedEvent:
		if event != nil {
			p, interfaceID = event.Player, event.InterfaceID
		}
	case map[string]any:
		p, _ = event["player"].(*game.Player)
		interfaceID, _ = event["interfaceId"].(int)
	}
	if p == nil || interfaceID != menuInterface || p.GetAttribute(menuAttr) == nil {
		return
	}
	p.SetAttribute(menuAttr, nil)
	menuMu.Lock()
	delete(menuHandlers, p)
	menuMu.Unlock()
	if sender := capeSenderOf(p); sender != nil {
		sender.SendInterfaceScriptWithArgs(scriptRestoreInput)
	}
}

// --- Cape options ------------------------------------------

// teleportOptionAction is one OPTIONS entry: a destination
// label, or a menu opener when label is "".
type teleportOptionAction struct {
	label string
	open  func(s *state, p *game.Player)
}

// teleportOptions: one handler per cape option: worn and
// inventory names, a submenu entry taking precedence.
var teleportOptions = map[string]map[string]teleportOptionAction{
	"STRENGTH": {
		"Teleport":        {label: "Warriors' Guild"},
		"Warriors' Guild": {label: "Warriors' Guild"},
	},
	"CRAFTING": {"Teleport": {label: "Crafting Guild"}},
	"FARMING":  {"Teleport": {label: "Farming Guild"}},
	"FISHING": {
		"Fishing Guild": {label: "Fishing Guild"},
		"Otto's Grotto": {label: "Otto's Grotto"},
	},
	"HUNTER": {
		"Teleport":                {open: func(s *state, p *game.Player) { s.chooseFrom(p, hunterPrompt, hunterChoices) }},
		"Hunter Guild":            {label: "Hunter Guild"},
		"Carnivorous Chinchompas": {label: "Carnivorous chinchompas"},
		"Black Chinchompas":       {label: "Black chinchompas"},
	},
	"CONSTRUCTION": {
		"Teleport":    {open: func(s *state, p *game.Player) { s.openMenu(p, houseMenuTitle, houseChoices, nil) }},
		"Tele to POH": {label: "Home"},
	},
	"SAILING": {
		"Teleport": {open: func(s *state, p *game.Player) { s.chooseFrom(p, "Select an option", sailingChoices) }},
		"Boat Teleport": {open: func(s *state, p *game.Player) {
			s.chooseFrom(p, "Select an option", []string{"Teleport to a boat", "Teleport to a boat (last one)"})
		}},
		"Rename boat": {label: "Rename boat"},
		"Rename Boat": {label: "Rename boat"},
	},
}

func (s *state) capeTeleportAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	c := capeByItem[event.ItemID]
	if c == nil {
		return
	}
	options := teleportOptions[c.SkillKey]
	if options == nil {
		return
	}
	option, sub := itemOption(event)
	action, ok := options[option]
	if !ok {
		return
	}
	event.Handled = true
	if sub != "" {
		s.goTo(event.Player, sub)
	} else if action.open != nil {
		action.open(s, event.Player)
	} else {
		s.goTo(event.Player, action.label)
	}
}

// operateTeleport forwards a mounted cape's option
// ("skillcape:operate" {player, itemId, option, handled}):
// it runs as the item would.
func (s *state) operateTeleport(payload any) {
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
	s.capeTeleportAction(event)
	if event.Handled {
		request["handled"] = true
	}
}

// itemOptionOf is itemOption under the name the MaxCape
// unit calls it by.
func itemOptionOf(event *plugins.PluginItemActionEvent) (string, string) {
	return itemOption(event)
}

// operateEvent builds the item-action event a mounted cape
// runs (shared with Options' operate forward).
func operateEvent(request map[string]any) *plugins.PluginItemActionEvent {
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return nil
	}
	itemID, _ := request["itemId"].(int)
	option, _ := request["option"].(string)
	clickType, _ := request["clickType"].(int)
	return &plugins.PluginItemActionEvent{
		Player: p, ItemID: itemID, Option: option, ClickType: clickType,
	}
}

// --- Guildmaster Apatura -----------------------------------

func carriesHunterCape(p *game.Player) bool {
	return hasPerk(p, "HUNTER", true)
}

// apaturaVariant offers the upgrade transcript variant
// while the player carries a Hunter cape not yet enhanced.
func (s *state) apaturaVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.Definition == nil {
		return nil
	}
	if ctx.Definition.Name() != apaturaName {
		return nil
	}
	if carriesHunterCape(ctx.Player) && !hunterGuildUnlocked(ctx.Player) {
		return plugins.DialogueVariant(apaturaUpgradeVariant)
	}
	return nil
}

// apaturaChoice records the enhancement on "Yes please.".
func (s *state) apaturaChoice(payload any) {
	var p *game.Player
	var definitionName, option string
	switch event := payload.(type) {
	case game.NpcDialogueChoiceEvent:
		p, definitionName, option = event.Player, event.DefinitionName, event.Option
	case *game.NpcDialogueChoiceEvent:
		if event != nil {
			p, definitionName, option = event.Player, event.DefinitionName, event.Option
		}
	case map[string]any:
		p, _ = event["player"].(*game.Player)
		option, _ = event["option"].(string)
		if definition, ok := event["definition"].(interface{ Name() string }); ok {
			definitionName = definition.Name()
		}
	}
	if p == nil || definitionName != apaturaName || option != "Yes please." {
		return
	}
	if carriesHunterCape(p) && !hunterGuildUnlocked(p) {
		p.SetAttribute(hunterGuildAttr, true)
	}
}

func (s *state) syncTeleportsOnLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.syncChinchompaVarbit(event.Player)
}

func attachTeleports(s *state) {
	if s == nil || s.api == nil {
		return
	}
	s.api.PersistAttribute(hunterGuildAttr, false)
	s.api.OnItemAction(s.capeTeleportAction)
	s.api.OnCustomEvent("skillcape:operate", s.operateTeleport)
	s.api.OnInterfaceActionClick(s.chooseMenu)
	s.api.OnCustomEvent("interface:closed", s.menuClosed)
	s.api.OnNpcDialogueVariant(s.apaturaVariant)
	s.api.OnCustomEvent("npc-dialogue:choice", s.apaturaChoice)
	s.api.OnPlayerLogin(s.syncTeleportsOnLogin)
}
