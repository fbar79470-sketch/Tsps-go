// Package skillcapes is the Go port of the SkillCapes plugin
// (server/plugins/items/SkillCapes.plugin.js + the skillcapes/
// units Common, Perks, WornVariants, Sellers, Trimming, Boost,
// Teleports, Options, Passive, MetalAttraction, MaxCape,
// MacIsland, and data/skillcapes.json; PHASE89_PLAN.md carries
// the per-file census): buying skillcapes from the skill masters
// and the max cape from Mac, trimming, Boost, their teleports
// and options, and the "skillcape:has-perk" question other
// plugins ask for each cape's perk.
//
// The quest cape is NOT part of upstream SkillCapes: it is sold
// by the separate QuestCape plugin (plugins/quests/), ported in
// phase 92 inside the quests package.
//
// Residuals (fail-closed, PHASE89_PLAN.md): the shop masters'
// skillcape shop copies (ids 1600-1609) have no definition
// source seam in Go, so their base shops open without the cape
// until the coordinator supplies the copy definitions; worn
// submenu labels need the item-params seam (SetItemParamsSource)
// and the listeners' subOpId emit, neither of which reaches
// content yet.
package skillcapes

import (
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// state is the per-registration state (TS module-level state in
// Common.SkillCapes.js: the plugin api and the shared helpers'
// seams). The cape tables themselves are package vars in
// common.go: upstream resolves the data file's gamevals once in
// Capes.init, Go transcribes the verified ids.
type state struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks *game.TaskManager
	// defs is the cache definitions facade (core
	// .CacheDefinitions), installed by the coordinator through
	// SetDefinitions; nil in tests and NoCache mode, where
	// gameval lookups fail closed.
	defs *cache.CacheDefinitions
	// cycleFn overrides Core.Cycle in tests.
	cycleFn func() int64
	// promptFn overrides Api.SendMultiChatboxPrompt in tests.
	promptFn func(p *game.Player, title string, pairs ...any) bool
	// openShopFn overrides Core.ShopManager().Open in tests.
	openShopFn func(p *game.Player, shopID int) bool

	// lastHood is Sellers' per-player hood hand-out guard
	// (lastHood WeakMap + HOOD_REPEAT_TICKS), by process cycle.
	mu       sync.Mutex
	lastHood map[*game.Player]int64
}

func newState() *state {
	return &state{lastHood: make(map[*game.Player]int64)}
}

var shared = newState()

// SetDefinitions installs the cache definitions facade the
// units resolve gamevals through (obj/seq/varbit ids, item
// names and params), following the construction SetTables
// precedent. The coordinator calls it once at boot; nil
// clears it.
func SetDefinitions(defs *cache.CacheDefinitions) { shared.defs = defs }

func init() { plugins.Register(Plugin) }

// Plugin is the registered SkillCapes plugin value
// (SkillCapes.plugin.js: name, description, members: true).
var Plugin = shared.plugin()

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "SkillCapes",
		Description: "Handles skillcapes and the max cape: buying from the skill masters, trimming, Boost, teleports, worn options and their perks.",
		Members:     true,
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			s.register(api)
		},
	}
}

// register wires every unit in attach order: Perks (the
// "skillcape:has-perk" answerer), Sellers, Trimming, then the
// remaining units.
func (s *state) register(api *plugins.Api) {
	// Perks.SkillCapes.js: the one question other plugins ask.
	api.OnCustomEvent(game.SkillcapeHasPerkEventName, answerPerk)
	s.registerSkillcapeScoreboard252(api)
	attachSellers(s)
	attachTrimming(s)
	attachBoost(s)
	attachTeleports(s)
	attachOptions(s)
	attachPassive(s)
	attachMetal(s)
	attachMaxCape(s)
	attachMacIsland(s)
	attachWornVariants(s)
}

// emitEvent emits a custom event through the state's emit
// seam when set, else the hub api.
func (s *state) emitEvent(name string, payload any) {
	if s == nil {
		return
	}
	if s.emit != nil {
		s.emit(name, payload)
		return
	}
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

// taskManager is the installed TaskManager (Api.GetTaskManager,
// else the test fallback).
func (s *state) taskManager() *game.TaskManager {
	if s == nil {
		return nil
	}
	if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return s.tasks
}

// cycle is the current process cycle (core.World
// .getProcessCycle), 0 with no source installed.
func (s *state) cycle() int64 {
	if s == nil {
		return 0
	}
	if s.cycleFn != nil {
		return s.cycleFn()
	}
	if s.api != nil && s.api.Core() != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

// later runs action after ticks (Common.later: a one-shot Task
// owned by owner, nil owner unowned). With no TaskManager
// installed the action never runs (fail closed).
func (s *state) later(owner *game.Player, ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil || action == nil {
		return
	}
	task := game.NewTask(ticks, func(int64) bool { action(); return true })
	if owner != nil {
		task.Key = owner
	}
	task.Name = "skillcapes:later"
	tm.Schedule(task)
}

// menu shows a multi-option chatbox prompt (api
// .sendMultiChatboxPrompt): pairs alternate label string and
// callback, either func() or plugins.PromptCallback.
func (s *state) menu(p *game.Player, title string, pairs ...any) bool {
	if s == nil || p == nil {
		return false
	}
	if s.promptFn != nil {
		return s.promptFn(p, title, pairs...)
	}
	if s.api == nil {
		return false
	}
	converted := make([]any, len(pairs))
	for i, pair := range pairs {
		if fn, ok := pair.(func()); ok {
			converted[i] = plugins.PromptCallback(func(*game.Player, int, string) { fn() })
		} else {
			converted[i] = pair
		}
	}
	return s.api.SendMultiChatboxPrompt(p, title, converted...)
}

// sender is the session seam the cape units send through.
type sender interface {
	SendVarbit(id, value int)
	SendInterfaceRemoval()
	CloseSubInterface(targetUID int)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

// sendVarbit sends one varbit when a session seam exists.
func sendVarbit(p *game.Player, id, value int) {
	if s := senderOf(p); s != nil {
		s.SendVarbit(id, value)
	}
}
