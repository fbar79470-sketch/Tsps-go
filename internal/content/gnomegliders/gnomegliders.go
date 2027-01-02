// Package gnomegliders is the Go port of the GnomeGliders
// plugin (server/plugins/world/GnomeGliders.plugin.js,
// 238 lines, destinations transcribed from
// world/data/gnome-gliders.json): Captain Errdo and the
// other glider pilots fly players between the seven gnome
// glider stops once The Grand Tree is complete, picked on
// the glider map (interface 138) or by the quick
// "Glider-to <name>" option back to the previous stop.
// Feldip Hills (One Small Favour) and Ape Atoll (Monkey
// Madness II) stay locked while those quests are
// unported, as upstream's quest check reads them not
// done. The Grand Tree quest claims Errdo's prison glider
// through the "gnome-gliders:glider" request before the
// map opens.
package gnomegliders

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	mapInterface          = 138
	journeyVarp           = 153
	previousVarbit        = 9584
	multinpcDestVarbit    = 9575
	multinpcVisibleVarbit = 9576
	busyVarbit            = 12393
	fadeOverlayUID        = (161 << 16) | 1
	fadeInterface         = 174
	fadeScript            = 948
	fadeColour            = 1512708
	fadeCycles            = 20
	pilotRange            = 16

	previousAttr   = "gnome-gliders:previous"
	multinpcAttr   = "gnome-gliders:multinpc-dest"
	grandTreeQuest = "grand_tree"
)

// GliderRequestEvent is the "gnome-gliders:glider" claim
// request emitted before a pilot opens the map; a quest
// that owns the pilot (The Grand Tree's Errdo escape)
// sets Handled.
type GliderRequestEvent struct {
	Player  *game.Player
	NpcID   int
	NPC     *game.NPC
	Handled bool
}

// ArrivedEvent is the "gnome-gliders:arrived" notice.
type ArrivedEvent struct {
	Player      *game.Player
	Destination int
}

type destination struct {
	name     string
	button   int
	landing  game.Location
	pilots   []string
	quest    string // quest key that unlocks it, "" = open
	multinpc bool
}

var destinations = []destination{
	{name: "Ta Quir Priw", button: 4,
		landing: game.Location{X: 2465, Y: 3500, Z: 3},
		pilots:  []string{"Captain Errdo"}},
	{name: "Gandius", button: 16,
		landing: game.Location{X: 2971, Y: 2968, Z: 0},
		pilots:  []string{"Captain Klemfoodle"}},
	{name: "Kar-Hewo", button: 13,
		landing: game.Location{X: 3284, Y: 3210, Z: 0},
		pilots:  []string{"Captain Dalbur"}},
	{name: "Lemanto Andra", button: 10,
		landing: game.Location{X: 3320, Y: 3430, Z: 0}},
	{name: "Sindarpos", button: 7,
		landing: game.Location{X: 2850, Y: 3498, Z: 0},
		pilots:  []string{"Captain Bleemadge"}},
	{name: "Lemantolly Undri", button: 21,
		landing:  game.Location{X: 2549, Y: 2972, Z: 0},
		pilots:   []string{"Gnormadium Avlafrim"},
		quest:    "one_small_favour",
		multinpc: true},
	{name: "Ookookolly Undri", button: 25,
		landing:  game.Location{X: 2711, Y: 2802, Z: 0},
		pilots:   []string{"Captain Shoracks"},
		quest:    "monkey_madness_ii",
		multinpc: true},
}

type sender interface {
	SendVarbit(id, value int)
	SendVarp(id, value int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type state struct {
	origin int // -1 = no map open
	flying bool
}

type gliders struct {
	api    *plugins.Api
	states map[*game.Player]*state
}

var shared = &gliders{states: make(map[*game.Player]*state)}

func (g *gliders) stateFor(p *game.Player) *state {
	st := g.states[p]
	if st == nil {
		st = &state{origin: -1}
		g.states[p] = st
	}
	return st
}

func (g *gliders) questComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	g.api.EmitCustomEvent("quest:is-complete", request)
	return request.Answered && request.Complete
}

func (g *gliders) unlocked(p *game.Player, dest destination) bool {
	return dest.quest == "" || g.questComplete(p, dest.quest)
}

// originAt finds the stop whose pilot the player is
// talking to: pilot name match within range of the
// landing, same plane.
func originAt(p *game.Player, npcName string) int {
	at := p.Location()
	for i, dest := range destinations {
		for _, pilot := range dest.pilots {
			if pilot != npcName {
				continue
			}
			if at.Z == dest.landing.Z &&
				at.Distance(dest.landing) <= pilotRange {
				return i
			}
		}
	}
	return -1
}

func (g *gliders) openMap(p *game.Player, origin int) {
	st := g.stateFor(p)
	st.origin = origin
	if s := senderOf(p); s != nil {
		s.SendInterface(mapInterface)
	}
	// The busy varbit lands next tick if the map is still
	// open (upstream's deferred send).
	g.later(p, 1, func() {
		if st.origin >= 0 && !st.flying {
			if s := senderOf(p); s != nil {
				s.SendVarbit(busyVarbit, 1)
			}
		}
	})
}

func (g *gliders) later(key any, ticks int, fn func()) {
	tasks := g.api.GetTaskManager()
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

// fly runs the four-tick flight sequence.
func (g *gliders) fly(p *game.Player, from, to int, quick bool) {
	st := g.stateFor(p)
	if st.flying || from < 0 || to < 0 || from == to {
		return
	}
	dest := destinations[to]
	if !g.unlocked(p, dest) {
		p.SendMessage("You cannot fly there yet.")
		return
	}
	st.flying = true
	st.origin = -1
	// Phase 248: a departure counts lifetime.
	p.SetAttribute(flightsAttr248, attr248(p, flightsAttr248)+1)
	if quick {
		p.SetAttribute(quickFlightsAttr248,
			attr248(p, quickFlightsAttr248)+1)
	}
	p.SetAttribute(lastFromAttr248, destinations[from].name)
	p.SetAttribute(lastToAttr248, dest.name)
	s := senderOf(p)
	if s != nil {
		s.SendVarp(journeyVarp, (from<<14)|to)
		if quick {
			s.SendInterface(mapInterface)
		}
		s.SendSubInterface(fadeOverlayUID, fadeInterface, 1)
		s.SendClientScript(fadeScript,
			game.ClientScriptInt(fadeColour), game.ClientScriptInt(fadeCycles))
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	g.later(p, 1, func() {
		if s != nil && quick {
			s.SendVarbit(busyVarbit, 1)
		}
		game.MovePlayerTo(p, dest.landing)
		g.api.EmitCustomEvent("gnome-gliders:arrived",
			&ArrivedEvent{Player: p, Destination: to})
	})
	g.later(p, 3, func() {
		p.SetAttribute(previousAttr, to)
		if s != nil {
			s.SendVarbit(previousVarbit, to)
			s.SendClientScript(fadeScript,
				game.ClientScriptInt(fadeColour), game.ClientScriptInt(-fadeCycles))
		}
	})
	g.later(p, 4, func() {
		st.flying = false
		if s != nil {
			s.SendVarp(journeyVarp, -1)
			s.SendVarbit(busyVarbit, 0)
			if dest.multinpc {
				p.SetAttribute(multinpcAttr, to)
				s.SendVarbit(multinpcDestVarbit, to)
				s.SendVarbit(multinpcVisibleVarbit, 1)
			}
			s.CloseSubInterface(fadeOverlayUID)
			s.SendInterfaceRemoval()
		}
	})
}

// gliderOption is the pilots' Glider option.
func (g *gliders) gliderOption(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	request := &GliderRequestEvent{Player: p, NpcID: event.NpcID, NPC: event.NPC}
	g.api.EmitCustomEvent("gnome-gliders:glider", request)
	if request.Handled {
		return true
	}
	if !g.questComplete(p, grandTreeQuest) {
		p.SendMessage("You need to have completed The Grand Tree to use the gnome gliders.")
		return true
	}
	origin := originAt(p, event.DefinitionName)
	if origin < 0 {
		return false
	}
	g.openMap(p, origin)
	return true
}

// quickOption is "Glider-to <previous>" on the pilots.
func (g *gliders) quickOption(event *plugins.NpcInteractionEvent) {
	p := event.Player
	action := event.Action
	if !strings.HasPrefix(action, "Glider-to ") {
		return
	}
	name := strings.TrimPrefix(action, "Glider-to ")
	origin := originAt(p, event.DefinitionName)
	if origin < 0 {
		return
	}
	if !g.questComplete(p, grandTreeQuest) {
		p.SendMessage("You need to have completed The Grand Tree to use the gnome gliders.")
		event.Handled = true
		return
	}
	for i, dest := range destinations {
		if dest.name == name && i != origin {
			event.Handled = true
			g.fly(p, origin, i, true)
			return
		}
	}
}

func (g *gliders) mapClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ButtonID>>16 != mapInterface {
		return
	}
	p := event.Player
	st := g.stateFor(p)
	if st.origin < 0 || st.flying {
		return
	}
	child := event.ButtonID & 0xffff
	for i, dest := range destinations {
		if dest.button == child && i != st.origin {
			g.fly(p, st.origin, i, false)
			return
		}
	}
}

func (g *gliders) mapClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok || event.InterfaceID != mapInterface || event.Player == nil {
		return
	}
	st := g.stateFor(event.Player)
	if st.flying {
		return
	}
	st.origin = -1
	if s := senderOf(event.Player); s != nil {
		s.SendVarbit(busyVarbit, 0)
	}
}

func (g *gliders) login(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	s := senderOf(p)
	if s == nil {
		return
	}
	if previous, ok := p.GetAttribute(previousAttr).(int); ok {
		s.SendVarbit(previousVarbit, previous)
	}
	if multinpc, ok := p.GetAttribute(multinpcAttr).(int); ok && multinpc > 0 {
		s.SendVarbit(multinpcDestVarbit, multinpc)
		s.SendVarbit(multinpcVisibleVarbit, 1)
	}
}

func pilotNames() []string {
	var names []string
	for _, dest := range destinations {
		names = append(names, dest.pilots...)
	}
	return names
}

// Plugin is the registered GnomeGliders plugin.
var Plugin = plugins.Plugin{
	Name:        "GnomeGliders",
	Description: "Gnome glider pilots: fly between the seven glider stops on the map after The Grand Tree.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.api = api
		api.PersistAttribute(previousAttr, 0)
		api.PersistAttribute(multinpcAttr, 0)
		api.OnNpcsInteraction(pilotNames(), map[string]plugins.NpcInteractionHandler{
			"Glider": shared.gliderOption,
		})
		api.OnBeforeNpcInteraction(shared.quickOption)
		api.OnInterfaceActionClick(shared.mapClick)
		api.OnCustomEvent(game.InterfaceClosedEventName, shared.mapClosed)
		api.OnPlayerLogin(shared.login)
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				delete(shared.states, event.Player)
			}
		})
		shared.registerGliderScoreboard248(api)
	},
}

func init() { plugins.Register(Plugin) }
