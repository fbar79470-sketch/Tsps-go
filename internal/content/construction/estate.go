package construction

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Estate Agent: the Go port of EstateAgent.Construction.js
// (299 lines) + Estate.Construction.js (houseLocation /
// houseExit / houseStyleIndex, already on Tables in Slice A).

// varrockEstateAgent is the Varrock agent's tile, for the
// Fancy stone diary task (EstateAgent.Construction.js
// VARROCK_ESTATE_AGENT = 3240, 3476, 0).
var varrockEstateAgent = game.Location{X: 3240, Y: 3476, Z: 0}

// varrockFancyStoneTask is the diary task credited when the
// Varrock agent redecorates a house in Fancy stone
// (EstateAgent.Construction.js VARROCK_FANCY_STONE_TASK —
// the Wiki's truncated id, as recorded).
const varrockFancyStoneTask = "have-the-varrock-estate-agent-decorate-your-hous"

// styleMenuOrder is the redecorate menu order
// (EstateAgent.Construction.js STYLE_MENU_ORDER: Canifis
// before Civitas; saved styles keep their
// house-styles.json index).
var styleMenuOrder = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 10, 12}

// wildernessStyle and twistedStyle are the special style
// indexes (EstateAgent.Construction.js).
const (
	wildernessStyle = 12
	twistedStyle    = 7
)

// lockedColour greys out a style that can't be picked yet
// (EstateAgent.Construction.js LOCKED_COLOUR = "5f5f5f").
const lockedColour = "5f5f5f"

// estateEvent is one estate-agent interaction: the player,
// the NPC, and its id.
type estateEvent struct {
	player *game.Player
	npc    *game.NPC
	npcID  int
}

// fromNpc builds an estateEvent from an NPC interaction.
func fromNpc(event *plugins.NpcInteractionEvent) *estateEvent {
	if event == nil {
		return nil
	}
	return &estateEvent{player: event.Player, npc: event.NPC, npcID: event.NpcID}
}

// say has the agent say one line, then runs next
// (EstateAgent.Construction.js say: an NpcDialogue(0,
// npcId, text) chain, with an ActionDialogue when there is
// a next step). The farming gardenerSays precedent
// (services.go:1534) builds the same chain.
func (s *shared) say(event *estateEvent, text string, next func()) {
	if event == nil || event.player == nil {
		return
	}
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewNpcDialogue(0, event.npcID, text))
	if next != nil {
		builder.Add(game.NewActionDialogue(1, game.DialogueActionFunc(next)))
	} else {
		builder.Add(game.NewEndDialogue(1))
	}
	if dm := event.player.GetDialogueManager(); dm != nil {
		dm.StartDialogues(builder)
	}
}

// stillAtAgent reports whether the player is still by the
// agent: within 6 tiles, same plane, not in a private area
// (EstateAgent.Construction.js stillAtAgent).
func stillAtAgent(event *estateEvent) bool {
	if event == nil || event.player == nil || event.npc == nil {
		return false
	}
	if event.player.PrivateArea() != nil {
		return false
	}
	current := event.player.Location()
	npc := event.npc.Location()
	if current.Z != npc.Z {
		return false
	}
	dx := current.X - npc.X
	if dx < 0 {
		dx = -dx
	}
	dy := current.Y - npc.Y
	if dy < 0 {
		dy = -dy
	}
	if dx < dy {
		dx = dy
	}
	return dx <= 6
}

// savePlayerHouse persists the player's house save and syncs
// the options (EstateAgent.Construction.js saveHouse).
func (s *shared) savePlayerHouse(p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute(HOUSE_ATTRIBUTE, houseStateFor(p))
	s.syncHouseOptions(p)
}

// pay takes coins for a change, saying the refusal when the
// player can't afford it (EstateAgent.Construction.js pay).
func (s *shared) pay(event *estateEvent, amount int, refusal string) bool {
	if event == nil || event.player == nil {
		return false
	}
	if !stillAtAgent(event) {
		return false
	}
	if refusal == "" {
		refusal = fmt.Sprintf("You need %s coins to do that.", formatCoins(amount))
	}
	if event.player.Inventory().GetAmount(s.tables.CoinsID) < amount {
		s.say(event, refusal, nil)
		return false
	}
	if amount > 0 {
		event.player.Inventory().Delete(s.tables.CoinsID, amount)
		refreshInventory(event.player)
	}
	return true
}

// formatCoins lives in servants.go (shared by every unit in
// this package).

// giveGuide gives the player a Construction guide
// (EstateAgent.Construction.js giveGuide): refused when they
// already have one (inventory or banks) or have no free
// slot.
func (s *shared) giveGuide(event *estateEvent) {
	if event == nil || event.player == nil || !stillAtAgent(event) {
		return
	}
	guide := s.extraIDs().constructionGuide
	inventory := event.player.Inventory()
	if guide > 0 && (inventory.Contains(guide) || bankContains(event.player, guide)) {
		s.say(event, "You already have a Construction guide.", nil)
		return
	}
	if inventory.GetFreeSlots() == 0 {
		s.say(event, "Make some space in your inventory and I can give you a Construction guide.", nil)
		return
	}
	if guide > 0 {
		inventory.Adds(guide, 1)
		refreshInventory(event.player)
	}
	s.say(event, "This book will help you to start building your house.", nil)
}

// bankContains reports whether any of the player's banks
// holds an item (EstateAgent.Construction.js giveGuide: the
// banks check).
func bankContains(p *game.Player, itemID int) bool {
	if p == nil {
		return false
	}
	for tab := 0; tab < 10; tab++ {
		if bank := p.Bank(tab); bank != nil && bank.Contains(itemID) {
			return true
		}
	}
	return false
}

// buyHouse sells the starter house: 1,000 coins, Rimmington
// (location 1), style 0 (EstateAgent.Construction.js
// buyHouse).
func (s *shared) buyHouse(event *estateEvent) {
	if event == nil || event.player == nil {
		return
	}
	saved := houseStateFor(event.player)
	if saved["owned"] != false || !s.pay(event, 1000, "") {
		return
	}
	saved["owned"] = true
	saved["location"] = 1
	saved["style"] = 0
	s.savePlayerHouse(event.player)
	s.say(event, "Thank you. Go through the Rimmington house portal and you will find your house ready for you to start building in it.", func() {
		s.giveGuide(event)
	})
}

// offerHouse offers the starter house
// (EstateAgent.Construction.js offerHouse).
func (s *shared) offerHouse(event *estateEvent) {
	if event == nil || event.player == nil {
		return
	}
	s.say(event, "I can sell you a starting house in Rimmington for 1000 coins. As your Construction level increases, you can have it moved to other areas and redecorated in other styles.", func() {
		s.api.SendMultiChatboxPrompt(event.player, "Do you want to buy a starter house?",
			"Yes please!", plugins.PromptCallback(func(player *game.Player, index int, label string) { s.buyHouse(event) }),
			"No thanks", plugins.PromptCallback(func(player *game.Player, index int, label string) {}))
	})
}

// describeHouses answers the "Tell me about houses" menu
// (EstateAgent.Construction.js describeHouses).
func (s *shared) describeHouses(event *estateEvent) {
	if event == nil || event.player == nil {
		return
	}
	s.api.SendMultiChatboxPrompt(event.player, "What would you like to know?",
		"How do I get started?", plugins.PromptCallback(func(player *game.Player, index int, label string) {
			s.say(event, "Enter your house in building mode. Bring a hammer, a saw and materials, then select a hotspot to build furniture. Your Construction guide explains the rooms and furniture you can build.", nil)
		}),
		"How do I get building materials?", plugins.PromptCallback(func(player *game.Player, index int, label string) {
			s.say(event, "Take logs to a sawmill to have them made into planks. You can buy nails and a saw there. Different furniture requires different materials, which are shown in the build menu.", nil)
		}),
		"How do I add rooms?", plugins.PromptCallback(func(player *game.Player, index int, label string) {
			s.say(event, "In building mode, use a door hotspot or the House Viewer to add a room. More rooms become available as your Construction level increases.", nil)
		}),
		"How can friends visit?", plugins.PromptCallback(func(player *game.Player, index int, label string) {
			s.say(event, "Your friends can use the portal where your house is located. Open your house in normal mode, unlock the portal and set your Private chat to allow them to visit.", nil)
		}),
		"That's all, thanks.", plugins.PromptCallback(func(player *game.Player, index int, label string) {}))
}

// buyCape sells the Construction cape: 99 Construction,
// 99,000 coins, trimmed when more than one skill is 99
// (EstateAgent.Construction.js buyCape).
func (s *shared) buyCape(event *estateEvent) {
	if event == nil || event.player == nil {
		return
	}
	p := event.player
	if maxConstructionLevel(p) < 99 {
		s.say(event, "You need a Construction level of 99 to buy a cape of accomplishment.", nil)
		return
	}
	inventory := p.Inventory()
	coins := inventory.GetAmount(s.tables.CoinsID)
	if inventory.GetFreeSlots()+(boolToInt(coins == 99000)) < 2 {
		s.say(event, "You'll need room for both the cape and its hood.", nil)
		return
	}
	if !s.pay(event, 99000, "") {
		return
	}
	trimmed := false
	count99 := 0
	for skill := 0; skill < 23; skill++ {
		if p.Skills().MaxLevel(skill) >= 99 {
			count99++
		}
	}
	trimmed = count99 > 1
	cape := s.extraIDs().constructCape
	if trimmed {
		cape = s.extraIDs().constructCapeTrim
	}
	if cape > 0 {
		inventory.Adds(cape, 1)
	}
	if hood := s.extraIDs().constructHood; hood > 0 {
		inventory.Adds(hood, 1)
	}
	refreshInventory(p)
	s.say(event, "Wear your cape with pride! You have mastered Construction.", nil)
}

// offerCape offers the Construction cape
// (EstateAgent.Construction.js offerCape).
func (s *shared) offerCape(event *estateEvent) {
	if event == nil || event.player == nil {
		return
	}
	if maxConstructionLevel(event.player) < 99 {
		s.say(event, "This is a cape of accomplishment. When you reach level 99 Construction, I can sell you one for 99,000 coins.", nil)
		return
	}
	s.api.SendMultiChatboxPrompt(event.player, "Buy a Construction cape for 99,000 coins?",
		"Yes, please.", plugins.PromptCallback(func(player *game.Player, index int, label string) { s.buyCape(event) }),
		"No, thanks.", plugins.PromptCallback(func(player *game.Player, index int, label string) {}))
}

// unlockedStyles returns the save's unlocked style indexes.
func unlockedStyles(save map[string]any) []int {
	var out []int
	raw, _ := save["unlockedStyles"].([]any)
	for _, item := range raw {
		out = append(out, numInt(item))
	}
	return out
}

// styleUnlocked reports whether a style is unlocked: saved,
// or the Christmas / Deadman varbit
// (EstateAgent.Construction.js styleUnlocked :118-123).
func (s *shared) styleUnlocked(p *game.Player, save map[string]any, index int) bool {
	if containsInt(unlockedStyles(save), index) {
		return true
	}
	if index == 9 && getVarbit(p, s.extraIDs().christmasStyle) == 1 {
		return true
	}
	if index == wildernessStyle && getVarbit(p, s.extraIDs().deadmanStyle) == 1 {
		return true
	}
	return false
}

// styleAvailable reports whether a style can be picked now:
// unlocked, or its blueprints carried (Twisted always takes
// them) (EstateAgent.Construction.js styleAvailable
// :125-130).
func (s *shared) styleAvailable(p *game.Player, save map[string]any, index int) bool {
	if !s.tablesOK() || index < 0 || index >= len(s.tables.Styles) {
		return false
	}
	style := s.tables.Styles[index]
	if style.Blueprint != "" && (index == twistedStyle || !s.styleUnlocked(p, save, index)) {
		return p.Inventory().Contains(style.BlueprintItemID)
	}
	return style.Holiday == "" || s.styleUnlocked(p, save, index)
}

// showMenu shows the Relocate / Redecorate menu
// (EstateAgent.Construction.js showMenu :132-153): Relocate
// is "Select a New Location" with "Rimmington (5,000)"
// rows; Redecorate is "Choose a style:" with "Basic wood -
// 5,000 coins" / "Twisted theme - Twisted blueprints" rows,
// grey while unpickable, and Cancel. The Wilderness theme
// is only listed once it can be used.
func (s *shared) showMenu(event *estateEvent, kind string) bool {
	if event == nil || event.player == nil || !s.tablesOK() {
		return false
	}
	p := event.player
	saved := houseStateFor(p)
	if saved["owned"] == false {
		s.offerHouse(event)
		return true
	}
	if kind == "location" {
		labels := make([]string, 0, len(s.tables.Locations))
		for _, location := range s.tables.Locations {
			labels = append(labels, fmt.Sprintf("%s (%s)", location.Name, formatCoins(location.Cost)))
		}
		openMenu(p, "Select a New Location", labels, func(index int) {
			s.changeHouse(event, kind, index)
		})
		return true
	}
	var order []int
	for _, index := range styleMenuOrder {
		if index == wildernessStyle && !s.styleAvailable(p, saved, index) {
			continue
		}
		order = append(order, index)
	}
	labels := make([]string, 0, len(order)+1)
	for _, index := range order {
		style := s.tables.Styles[index]
		cost := fmt.Sprintf("%s coins", formatCoins(style.Cost))
		if style.Blueprint != "" {
			name := style.Blueprint
			if def := s.tables.defs.GetItem(style.BlueprintItemID); def != nil {
				name = def.Name
			}
			cost = name
		}
		label := fmt.Sprintf("%s - %s", style.Name, cost)
		if !s.styleAvailable(p, saved, index) {
			label = fmt.Sprintf("<col=%s>%s</col>", lockedColour, label)
		}
		labels = append(labels, label)
	}
	labels = append(labels, "Cancel")
	openMenu(p, "Choose a style:", labels, func(index int) {
		if index < len(order) {
			s.changeHouse(event, kind, order[index])
		}
	})
	return true
}

// relocate opens the Relocate menu
// (EstateAgent.Construction.js relocate).
func (s *shared) relocate(event *plugins.NpcInteractionEvent) bool {
	return s.showMenu(fromNpc(event), "location")
}

// redecorate opens the Redecorate menu
// (EstateAgent.Construction.js redecorate).
func (s *shared) redecorate(event *plugins.NpcInteractionEvent) bool {
	return s.showMenu(fromNpc(event), "style")
}

// hasVisited reports whether the player has visited a region:
// the save flag or the varbit (EstateAgent.Construction.js
// changeHouse: the Kourend/Varlamore gates read the save's
// visitedKourend/visitedVarlamore and the varbit; the Go
// recordRegionVisit sets the varbit).
func (s *shared) hasVisited(p *game.Player, save map[string]any, key string, varbit int) bool {
	if visited, _ := save[key].(bool); visited {
		return true
	}
	return getVarbit(p, varbit) != 0
}

// changeHouse applies a Relocate / Redecorate pick
// (EstateAgent.Construction.js changeHouse :155-210): no
// confirmation; the coins go and the agent says so.
func (s *shared) changeHouse(event *estateEvent, kind string, index int) {
	if event == nil || event.player == nil || !stillAtAgent(event) || !s.tablesOK() {
		return
	}
	p := event.player
	saved := houseStateFor(p)
	if saved["owned"] == false {
		return
	}
	if kind == "location" {
		if index < 0 || index >= len(s.tables.Locations) {
			return
		}
		destination := s.tables.Locations[index]
		if maxConstructionLevel(p) < destination.Level {
			s.say(event, fmt.Sprintf("You need a Construction level of %d for that. A temporary boost will not help.", destination.Level), nil)
			return
		}
		if locationIDOf(saved) == destination.ID {
			s.say(event, "Your house is already there!", nil)
			return
		}
		if destination.ID == 8 && !s.hasVisited(p, saved, "visitedKourend", s.extraIDs().kourendVisited) {
			s.say(event, "You must visit Great Kourend before moving your house to Hosidius.", nil)
			return
		}
		if destination.ID == 13 && !s.hasVisited(p, saved, "visitedVarlamore", s.extraIDs().varlamoreVisited) {
			s.say(event, "You must visit Varlamore before moving your house to Aldarin.", nil)
			return
		}
		if destination.ID == 9 && getVarbit(p, s.extraIDs().songOfElves) < 200 {
			s.say(event, "Prifddinas? I've never heard of it. Are you sure it's a real place?", nil)
			return
		}
		if !s.pay(event, destination.Cost, fmt.Sprintf("Hmph. Come back when you have %s coins.", formatCoins(destination.Cost))) {
			return
		}
		s.releaseHouse(p, false)
		saved["location"] = destination.ID
		s.finishChange(event, kind, destination.Name, []estateLine{{npc: fmt.Sprintf("Your house has been moved to %s.", destination.Name)}})
		return
	}
	if index < 0 || index >= len(s.tables.Styles) {
		return
	}
	style := s.tables.Styles[index]
	if maxConstructionLevel(p) < style.Level {
		s.say(event, fmt.Sprintf("You need a Construction level of %d for that. A temporary boost will not help.", style.Level), nil)
		return
	}
	oldStyle := s.tables.HouseStyleIndex(saved)
	if oldStyle == index {
		s.say(event, "Your house is already decorated in that style.", nil)
		return
	}
	unlocked := s.styleUnlocked(p, saved, index)
	if style.Holiday != "" && !unlocked {
		s.say(event, fmt.Sprintf("You must complete a %s event to unlock that house style.", style.Holiday), nil)
		return
	}
	inventory := p.Inventory()
	blueprint := 0
	if style.Blueprint != "" && (index == twistedStyle || !unlocked) {
		blueprint = style.BlueprintItemID
	}
	if blueprint != 0 && !inventory.Contains(blueprint) {
		s.say(event, "Bring me the blueprints for that style first.", nil)
		return
	}
	returnedBlueprint := oldStyle == twistedStyle
	if returnedBlueprint && inventory.GetFreeSlots()+(boolToInt(blueprint != 0 && inventory.GetAmount(blueprint) == 1))+(boolToInt(style.Cost > 0 && inventory.GetAmount(s.tables.CoinsID) == style.Cost)) < 1 {
		s.say(event, "Make room for me to return your Twisted blueprints before changing styles.", nil)
		return
	}
	if blueprint != 0 {
		line := "Absolutely, let me take your blueprints and I'll make it happen!"
		if index == twistedStyle {
			line = "Absolutely, let me borrow your blueprints and I'll make it happen! You will get them back if you redecorate your house to a different theme."
		}
		styleIndex := index
		s.say(event, line, func() {
			s.api.SendMultiChatboxPrompt(p, fmt.Sprintf("Hand in your blueprints for the %s?", style.Name),
				"Yes", plugins.PromptCallback(func(player *game.Player, optionIndex int, label string) {
					s.restyle(event, styleIndex, blueprint, returnedBlueprint)
				}),
				"No", plugins.PromptCallback(func(player *game.Player, optionIndex int, label string) {}))
		})
		return
	}
	s.restyle(event, index, blueprint, returnedBlueprint)
}

// estateLine is one closing line from the agent: an NPC line
// or a statement (EstateAgent.Construction.js finishChange).
type estateLine struct {
	npc       string
	statement string
}

// restyle pays for and applies a house style
// (EstateAgent.Construction.js restyle :212-229).
func (s *shared) restyle(event *estateEvent, index, blueprint int, returnedBlueprint bool) {
	if event == nil || event.player == nil || !stillAtAgent(event) || !s.tablesOK() {
		return
	}
	p := event.player
	saved := houseStateFor(p)
	inventory := p.Inventory()
	style := s.tables.Styles[index]
	if blueprint != 0 && !inventory.Contains(blueprint) {
		s.say(event, "Bring me the blueprints for that style first.", nil)
		return
	}
	if !s.pay(event, style.Cost, fmt.Sprintf("Hmph. Come back when you have %s coins.", formatCoins(style.Cost))) {
		return
	}
	s.releaseHouse(p, false)
	if blueprint != 0 {
		inventory.Delete(blueprint, 1)
	}
	if returnedBlueprint {
		if twisted := s.extraIDs().twistedBlueprints; twisted > 0 {
			inventory.Adds(twisted, 1)
		}
	}
	if (style.Blueprint != "" && index != twistedStyle) || style.Holiday != "" {
		unlocked := unlockedStyles(saved)
		if !containsInt(unlocked, index) {
			unlocked = append(unlocked, index)
			var raw []any
			for _, value := range unlocked {
				raw = append(raw, value)
			}
			saved["unlockedStyles"] = raw
		}
	}
	saved["style"] = index
	refreshInventory(p)
	var lines []estateLine
	if returnedBlueprint {
		lines = append(lines, estateLine{statement: "The Estate agent returns your blueprints."})
	}
	lines = append(lines, estateLine{npc: "Your house has been redecorated."})
	s.finishChange(event, "style", style.Name, lines)
}

// finishChange saves the house, credits the redecoration
// and plays the agent's closing lines
// (EstateAgent.Construction.js finishChange :231-251).
func (s *shared) finishChange(event *estateEvent, kind, name string, lines []estateLine) {
	if event == nil || event.player == nil {
		return
	}
	p := event.player
	s.savePlayerHouse(p)
	if kind == "style" && name == "Fancy stone" && event.npc != nil {
		agent := event.npc.Location()
		if agent.Z == varrockEstateAgent.Z &&
			absInt(agent.X-varrockEstateAgent.X) <= 4 &&
			absInt(agent.Y-varrockEstateAgent.Y) <= 4 {
			s.emitEvent("diary:task", map[string]any{"player": p, "diary": "varrock", "task": varrockFancyStoneTask})
		}
	}
	if kind == "style" {
		s.emitEvent("construction:house-redecorated", map[string]any{
			"player": p, "style": name, "npc": event.npc,
			"location": event.npc.Location(),
		})
	}
	builder := game.NewDialogueChainBuilder()
	for i, line := range lines {
		if line.npc != "" {
			builder.Add(game.NewNpcDialogue(i, event.npcID, line.npc))
		} else {
			builder.Add(game.NewStatementDialogue(i, line.statement))
		}
	}
	builder.Add(game.NewEndDialogue(len(lines)))
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(builder)
	}
}

// talk is the agent's greeting (EstateAgent.Construction.js
// talk :253-271).
func (s *shared) talk(event *plugins.NpcInteractionEvent) bool {
	estate := fromNpc(event)
	if estate == nil || estate.player == nil {
		return false
	}
	s.say(estate, "Hello. Welcome to the Gielinor Housing Agency! What can I do for you?", func() {
		p := estate.player
		if houseStateFor(p)["owned"] == false {
			s.api.SendMultiChatboxPrompt(p, "What would you like to say?",
				"How can I get a house?", plugins.PromptCallback(func(player *game.Player, index int, label string) { s.offerHouse(estate) }),
				"Tell me about houses.", plugins.PromptCallback(func(player *game.Player, index int, label string) { s.describeHouses(estate) }))
			return
		}
		s.api.SendMultiChatboxPrompt(p, "What would you like to say?",
			"Can you move my house please?", plugins.PromptCallback(func(player *game.Player, index int, label string) { s.relocate(event) }),
			"Can you redecorate my house please?", plugins.PromptCallback(func(player *game.Player, index int, label string) { s.redecorate(event) }),
			"Could I have a Construction guidebook?", plugins.PromptCallback(func(player *game.Player, index int, label string) { s.giveGuide(estate) }),
			"Tell me about houses.", plugins.PromptCallback(func(player *game.Player, index int, label string) { s.describeHouses(estate) }),
			"Tell me about your skillcape.", plugins.PromptCallback(func(player *game.Player, index int, label string) { s.offerCape(estate) }))
	})
	return true
}

// inspectBlueprints returns the Inspect handler for a
// blueprint item (EstateAgent.Construction.js
// inspectBlueprints :273-283).
func (s *shared) inspectBlueprints(theme string) plugins.ItemActionHandler {
	return func(event *plugins.PluginItemActionEvent) bool {
		if event == nil || event.Player == nil {
			return false
		}
		text := fmt.Sprintf("These blueprints appear to be a set of instructions for<br>creating the %s player-owned house theme.<br>Perhaps an Estate Agent can make use of these?", theme)
		builder := game.NewDialogueChainBuilder()
		builder.Add(game.NewItemStatementDialogue(0, event.ItemID, text))
		builder.Add(game.NewEndDialogue(1))
		if dm := event.Player.GetDialogueManager(); dm != nil {
			dm.StartDialogues(builder)
		}
		return true
	}
}

// registerEstate registers the estate-agent hooks
// (EstateAgent.Construction.js attachEstateAgents :285-299).
// The coordinator wires register() to call this at merge; it
// is not called from anywhere in this slice.
func (s *shared) registerEstate(api *plugins.Api) {
	api.OnItemActionNamed("Twisted blueprints", map[string]plugins.ItemActionHandler{
		"Inspect": s.inspectBlueprints("Twisted"),
	}, nil)
	api.OnItemActionNamed("Hosidius blueprints", map[string]plugins.ItemActionHandler{
		"Inspect": s.inspectBlueprints("Hosidius"),
	}, nil)
	actions := map[string]plugins.NpcInteractionHandler{
		"Talk-to":    s.talk,
		"Relocate":   s.relocate,
		"Redecorate": s.redecorate,
	}
	api.OnNpcInteraction("Estate agent", actions)
	api.OnNpcInteraction("Estate Agent", actions)
	api.OnNpcInteraction("Alwyn", actions)
}
