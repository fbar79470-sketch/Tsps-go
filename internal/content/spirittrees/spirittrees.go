// Package spirittrees is the Go port of the SpiritTrees
// plugin (server/plugins/world/SpiritTrees.plugin.js, 397
// lines, trees transcribed from world/data/spirit-
// trees.json): the spirit tree network menu (interface
// 187) over the fourteen trees, unlocked by Tree Gnome
// Village, with leaving the Gnome Stronghold tree gated
// by The Grand Tree. Grown farming patches and the house
// tree join through the farming/construction events;
// destination quest checks fail open for unregistered
// quests, as upstream (unlike the glider pilots).
package spirittrees

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/content/farming"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	menuInterface      = 187
	menuChoicesChild   = 3
	mainModalUID       = (161 << 16) | 16
	chatboxModalUID    = (162 << 16) | 566
	objectboxInterface = 193
	objectboxItem      = 6063
	objectboxZoom      = 400
	previousVarbit     = 20252
	mainModalScript    = 2524
	menuScript         = 217
	objectboxScript    = 2868
	restoreScript      = 2158
	pauseFlag          = 1
	menuSlots          = 127
	reachAnimation     = 828
	reachDelay         = 15
	treeReach          = 6
	ancientHead        = 4982
	youngHead          = 4981

	lastAttr       = "spirit-trees:last-destination"
	tgvQuest       = "tree_gnome_village"
	grandTreeQuest = "grand_tree"
	greyPrefix     = "<col=5f5f5f>"
	menuTitle      = "Spirit Tree Locations"
	barkText       = "You place your hands on the dry tough bark of the spirit tree, and feel a surge of energy run through your veins."
	barkBoxText    = "You place your hands on the dry tough bark of the<br>spirit tree, and feel a surge of energy run through<br>your veins."
	cannotTravel   = "You cannot travel to that land at this time."
	alreadyHere    = "You're already here."
	greeting       = "Hello gnome friend. Where would you like to go?"
)

var ancientLocs = map[int]bool{26259: true, 26260: true, 26261: true}

type tree struct {
	name       string
	at         game.Location // tree tile; zero for grown/house
	landing    game.Location
	quest      string // destination quest key, "" = open
	stage      int    // required stage when quest set (0 = complete)
	skill      int    // required skill id, -1 = none
	level      int
	grown      bool // farming patch slot
	house      bool
	leaveQuest string // quest needed to travel FROM here
}

var trees = []tree{
	{name: "Tree Gnome Village",
		at:      game.Location{X: 2539, Y: 3166, Z: 0},
		landing: game.Location{X: 2542, Y: 3170, Z: 0}, skill: -1},
	{name: "Gnome Stronghold",
		at:      game.Location{X: 2460, Y: 3446, Z: 0},
		landing: game.Location{X: 2461, Y: 3444, Z: 0}, skill: -1,
		leaveQuest: grandTreeQuest},
	{name: "Battlefield of Khazard",
		at:      game.Location{X: 2555, Y: 3260, Z: 0},
		landing: game.Location{X: 2555, Y: 3259, Z: 0}, skill: -1},
	{name: "Grand Exchange",
		at:      game.Location{X: 3184, Y: 3509, Z: 0},
		landing: game.Location{X: 3185, Y: 3508, Z: 0}, skill: -1},
	{name: "Feldip Hills",
		at:      game.Location{X: 2486, Y: 2850, Z: 0},
		landing: game.Location{X: 2488, Y: 2850, Z: 0}, skill: -1},
	{name: "Prifddinas",
		at:      game.Location{X: 3274, Y: 6124, Z: 0},
		landing: game.Location{X: 3274, Y: 6123, Z: 0}, skill: -1,
		quest: "song_of_the_elves"},
	{name: "Port Sarim", grown: true,
		at:      game.Location{X: 3060, Y: 3258, Z: 0},
		landing: game.Location{X: 3058, Y: 3257, Z: 0}, skill: -1},
	{name: "Etceteria", grown: true,
		at: game.Location{X: 2613, Y: 3858, Z: 0}, skill: -1},
	{name: "Brimhaven", grown: true,
		at: game.Location{X: 2802, Y: 3203, Z: 0}, skill: -1},
	{name: "Hosidius", grown: true,
		at: game.Location{X: 1693, Y: 3542, Z: 0}, skill: -1},
	{name: "Farming Guild", grown: true,
		at: game.Location{X: 1253, Y: 3750, Z: 0}, skill: game.SkillFarming, level: 85},
	{name: "Your house", house: true, skill: -1},
	{name: "Poison Waste",
		at:      game.Location{X: 2339, Y: 3111, Z: 0},
		landing: game.Location{X: 2339, Y: 3109, Z: 0}, skill: -1,
		quest: "path_of_glouphrie", stage: 38},
	{name: "Laguna Aurorae",
		at:      game.Location{X: 1202, Y: 2786, Z: 0},
		landing: game.Location{X: 1203, Y: 2785, Z: 0},
		quest:   "pandemonium", skill: -1},
}

type sender interface {
	SendVarbit(id, value int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendString(text string, uid int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendChatboxInterface(id int, unclamp bool)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type menuState struct {
	from  int // tree index travelled from, -1 = grown/house
	at    game.Location
	house bool
	trip  int
}

type spiritTrees struct {
	api   *plugins.Api
	menus map[*game.Player]*menuState
	trips map[*game.Player]int
}

var shared = &spiritTrees{
	menus: make(map[*game.Player]*menuState),
	trips: make(map[*game.Player]int),
}

func (s *spiritTrees) questComplete(p *game.Player, key string) (bool, bool) {
	request := &game.QuestStateRequest{Player: p, Key: key}
	s.api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete, request.Answered
}

func (s *spiritTrees) questStage(p *game.Player, key string) (int, bool) {
	request := &game.QuestStageRequest{Player: p, Key: key}
	s.api.EmitCustomEvent("quest:get-stage", request)
	return request.Stage, request.Answered
}

// destinationOpen: unregistered destination quests fail
// open, as upstream's spirit-tree check does.
func (s *spiritTrees) destinationOpen(p *game.Player, t tree) bool {
	if t.skill >= 0 && p.Skills().CurrentLevel(t.skill) < t.level {
		return false
	}
	if t.quest == "" {
		return true
	}
	complete, answered := s.questComplete(p, t.quest)
	if !answered {
		return true
	}
	if complete {
		return true
	}
	if t.stage > 0 {
		stage, stageAnswered := s.questStage(p, t.quest)
		return stageAnswered && stage >= t.stage
	}
	return false
}

func (s *spiritTrees) grownPatches(p *game.Player) []farming.SpiritTreePatch {
	request := &farming.SpiritTreesGrownRequest{Player: p}
	s.api.EmitCustomEvent("spirit-trees:grown", request)
	return request.Patches
}

func (s *spiritTrees) houseTree(p *game.Player) (owns, built bool) {
	payload := map[string]any{"player": p}
	s.api.EmitCustomEvent("construction:spirit-tree-house", payload)
	owns, _ = payload["owns"].(bool)
	built, _ = payload["built"].(bool)
	return owns, built
}

// treeAvailable reports whether a menu row can be chosen.
func (s *spiritTrees) treeAvailable(p *game.Player, t tree) bool {
	if t.house {
		_, built := s.houseTree(p)
		return built
	}
	if t.grown {
		for _, patch := range s.grownPatches(p) {
			if patch.X == t.at.X && patch.Y == t.at.Y && patch.Z == t.at.Z {
				return s.destinationOpen(p, t)
			}
		}
		return false
	}
	return s.destinationOpen(p, t)
}

func (s *spiritTrees) landingFor(t tree) game.Location {
	if t.landing != (game.Location{}) {
		return t.landing
	}
	return game.Location{X: t.at.X - 1, Y: t.at.Y, Z: t.at.Z}
}

// openMenu shows the network menu from a tree tile.
func (s *spiritTrees) openMenu(p *game.Player, from int, at game.Location, house bool) {
	if complete, _ := s.questComplete(p, tgvQuest); !complete {
		p.SendMessage("You need to have completed Tree Gnome Village to use the spirit tree network.")
		return
	}
	if from >= 0 && trees[from].leaveQuest != "" {
		if complete, _ := s.questComplete(p, trees[from].leaveQuest); !complete {
			p.SendMessage("You need to have completed The Grand Tree to travel from this tree.")
			return
		}
	}
	s.menus[p] = &menuState{from: from, at: at, house: house}
	sender := senderOf(p)
	if sender == nil {
		return
	}
	last := 0
	if value, ok := p.GetAttribute(lastAttr).(int); ok {
		last = value
	}
	sender.SendVarbit(previousVarbit, last+1)
	sender.SendSubInterface(mainModalUID, menuInterface, 0)
	sender.SendClientScript(mainModalScript)
	rows := make([]string, 0, len(trees))
	for _, t := range trees {
		name := t.name
		if !s.treeAvailable(p, t) {
			name = greyPrefix + name
		}
		rows = append(rows, name)
	}
	args := []game.ClientScriptArg{
		game.ClientScriptString(menuTitle),
		game.ClientScriptString(strings.Join(rows, "|")),
		game.ClientScriptInt(menuSlots),
		game.ClientScriptInt(pauseFlag),
	}
	sender.SendInterfaceScriptWithArgs(menuScript, args...)
	sender.SendInterfaceFlagsRange((menuInterface<<16)|menuChoicesChild, 0, menuSlots, 2)
}

func (s *spiritTrees) later(key any, ticks int, fn func()) {
	tasks := s.api.GetTaskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

// travel runs the bark/reach/move sequence to a tree.
func (s *spiritTrees) travel(p *game.Player, index int) {
	menu := s.menus[p]
	if menu == nil || index < 0 || index >= len(trees) {
		return
	}
	dest := trees[index]
	if index == menu.from {
		p.SendMessage(alreadyHere)
		return
	}
	if !s.treeAvailable(p, dest) {
		p.SendMessage(cannotTravel)
		return
	}
	// Phase 248: a departure counts lifetime.
	from := "Grown spirit tree"
	if menu.from >= 0 && menu.from < len(trees) {
		from = trees[menu.from].name
	} else if menu.house {
		from = "Your house"
	}
	p.SetAttribute(tripsAttr248, attr248(p, tripsAttr248)+1)
	p.SetAttribute(lastFromAttr248, from)
	delete(s.menus, p)
	s.trips[p]++
	trip := s.trips[p]
	p.SetAttribute(lastAttr, index)
	sender := senderOf(p)
	if sender != nil {
		sender.SendVarbit(previousVarbit, index+1)
		sender.CloseSubInterface(mainModalUID)
		sender.SendChatboxInterface(objectboxInterface, false)
		sender.SendItemOnInterfaces((objectboxInterface<<16)|2, objectboxItem, objectboxZoom)
		sender.SendString(barkBoxText, (objectboxInterface<<16)|1)
		sender.SendInterfaceScriptWithArgs(objectboxScript,
			game.ClientScriptInt(0), game.ClientScriptInt(1))
	}
	p.SendMessage(barkText)
	p.PerformAnimation(reachAnimation, reachDelay)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	s.later(p, 2, func() {
		if s.trips[p] != trip {
			return
		}
		if dest.house {
			payload := map[string]any{"player": p, "handled": false}
			s.api.EmitCustomEvent("construction:spirit-tree-travel", payload)
			if handled, _ := payload["handled"].(bool); !handled {
				p.SendMessage(cannotTravel)
			}
		} else {
			game.MovePlayerTo(p, s.landingFor(dest))
			s.api.EmitCustomEvent(game.TeleportLandedEventName,
				map[string]any{"player": p})
		}
		s.api.EmitCustomEvent("spirit-trees:travelled", map[string]any{
			"player": p, "tree": dest.name, "planted": dest.grown,
		})
	})
	s.later(p, 3, func() {
		if s.trips[p] != trip || dest.house {
			return
		}
		if sender != nil {
			sender.SendString(barkBoxText, (objectboxInterface<<16)|1)
		}
	})
}

// lastDestination travels straight to the remembered tree.
func (s *spiritTrees) lastDestination(p *game.Player, from int, at game.Location, house bool) {
	last, ok := p.GetAttribute(lastAttr).(int)
	if !ok || last < 0 || last >= len(trees) {
		p.SendMessage("You have not travelled by spirit tree yet.")
		return
	}
	s.openMenu(p, from, at, house)
	if s.menus[p] == nil {
		return
	}
	s.travel(p, last)
}

func (s *spiritTrees) treeIndexAt(at game.Location) int {
	for i, t := range trees {
		if !t.grown && !t.house && t.at == at {
			return i
		}
	}
	return -1
}

// objectOption handles Travel/Talk-to/Last-destination on
// a spirit tree loc.
func (s *spiritTrees) objectOption(option string) plugins.ObjectInteractionHandler {
	return func(event *plugins.ObjectInteractionEvent) bool {
		p := event.Player
		at := event.Location
		if event.Object != nil {
			at = event.Object.Location()
		}
		index := s.treeIndexAt(at)
		if event.Definition != nil &&
			event.Definition.Name() == "Spirit Tree" && index < 0 {
			// Capitalised locs are the permanent trees
			// only; farming patches stay Farming's.
			return false
		}
		switch option {
		case "Travel":
			s.openMenu(p, index, at, false)
		case "Last-destination":
			s.lastDestination(p, index, at, false)
		case "Talk-to":
			head := youngHead
			if ancientLocs[event.ObjectID] {
				head = ancientHead
			}
			_ = head
			p.SendMessage(greeting)
			s.openMenu(p, index, at, false)
		default:
			return false
		}
		return true
	}
}

func (s *spiritTrees) menuClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ButtonID != (menuInterface<<16)|menuChoicesChild {
		return
	}
	s.travel(event.Player, event.Action)
}

func (s *spiritTrees) menuClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok || event.InterfaceID != menuInterface || event.Player == nil {
		return
	}
	delete(shared.menus, event.Player)
	if sender := senderOf(event.Player); sender != nil {
		sender.SendClientScript(restoreScript)
	}
}

// openRequest is the farming/construction "spirit-trees:
// open" map payload {player, x, y, z} or {player,
// location}.
func (s *spiritTrees) openRequest(payload any, last bool) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	if p == nil {
		return
	}
	at := p.Location()
	if loc, ok := m["location"].(game.Location); ok {
		at = loc
	} else if x, ok := m["x"].(int); ok {
		y, _ := m["y"].(int)
		z, _ := m["z"].(int)
		at = game.Location{X: x, Y: y, Z: z}
	}
	index := s.treeIndexAt(at)
	house := index < 0
	if last {
		s.lastDestination(p, index, at, house)
		return
	}
	s.openMenu(p, index, at, house)
}

func (s *spiritTrees) destinations(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	names := make([]string, len(trees))
	for i, t := range trees {
		names[i] = fmt.Sprintf("%d:%s", i, t.name)
	}
	m["destinations"] = names
}

// Plugin is the registered SpiritTrees plugin.
var Plugin = plugins.Plugin{
	Name:        "SpiritTrees",
	Description: "Spirit tree network: travel between the fourteen spirit trees after Tree Gnome Village.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.api = api
		api.PersistAttribute(lastAttr, -1)
		for _, name := range []string{"Spirit tree", "Spirit Tree"} {
			api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
				"Travel":           shared.objectOption("Travel"),
				"Talk-to":          shared.objectOption("Talk-to"),
				"Last-destination": shared.objectOption("Last-destination"),
			})
		}
		api.OnInterfaceActionClick(shared.menuClick)
		api.OnCustomEvent(game.InterfaceClosedEventName, shared.menuClosed)
		api.OnCustomEvent("spirit-trees:open", func(payload any) {
			shared.openRequest(payload, false)
		})
		api.OnCustomEvent("spirit-trees:last-destination", func(payload any) {
			shared.openRequest(payload, true)
		})
		api.OnCustomEvent("spirit-trees:destinations", shared.destinations)
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				delete(shared.menus, event.Player)
			}
		})
		shared.registerSpiritScoreboard248(api)
	},
}

func init() { plugins.Register(Plugin) }
