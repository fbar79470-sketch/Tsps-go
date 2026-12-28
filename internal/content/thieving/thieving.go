package thieving

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Thieving is the Go port of the upstream Thieving entry plugin
// (Thieving.plugin.js, 22 lines) and its 8 unit files (2,095
// lines): Pickpocket (591), Stalls (509), SoulChest (278),
// DorgeshKaanRichChest (222), Blackjacking (182),
// ArdougneCastleDoors (122), HamTrapdoor (120), CoinPouch (71).
// The survey's 2,591-line total adds Agility's ObstacleRunner
// (474 lines), which this phase does NOT port: SoulChest runs on
// the minimal step-runner seam in steprunner.go instead
// (PHASE56_PLAN.md §1.6). Members: true on the plugin, as TS
// (the members-world flag gates the members-only branches the
// way Firemaking's does).
//
// Handlers degrade to a no-op while the tables are uninstalled
// (NoCache mode), the same no-definitions degradation as the
// rest of the server.

// shared is the package singleton: the tables, the members flag,
// the world seams installed by cmd/server, and the per-player /
// per-NPC / per-tile state TS keeps in WeakMaps.
type shared struct {
	api    *plugins.Api
	emit   func(name string, payload any)
	tables *Tables
	// members is the members-world flag (world.MembersWorld).
	members bool
	// tasks is the installed TaskManager fallback (the api's
	// GetTaskManager wins when the hub is loaded; the herblore
	// taskManager precedent).
	tasks *game.TaskManager
	// cycleFunc answers the world process cycle (world.ProcessCycle).
	cycleFunc func() int64
	// npcsNear answers the NPCs within radius of a tile in a
	// private area (the cmd/server adapter over world.NPCs).
	// Nil means no guards are ever found (fail-open).
	npcsNearFunc func(loc game.Location, radius int, area *game.PrivateArea) []*game.NPC
	// regionManager answers CanMove / Blocked for the Ardougne
	// doors and the SoulChest trap tiles.
	regionManager *game.RegionManager

	// caughtAt is the world cycle of a player's last pickpocket
	// catch (Pickpocket.Thieving.js CAUGHT_HOLD_TICKS = 3).
	caughtAt map[*game.Player]int64
	// latestAttempt is the newest admitted pickpocket attempt
	// per player (latestAttempt, Pickpocket.Thieving.js:79):
	// the newest attempt owns the repeat.
	latestAttempt map[*game.Player]*pickpocketAttempt
	// unconscious is the blackjack unconscious state per NPC
	// (unconscious, Blackjacking.Thieving.js): remaining
	// pickpockets and the wake task.
	unconscious map[*game.NPC]*unconsciousState
	// aggression is the blackjack failed-swing token per NPC
	// (aggression, Blackjacking.Thieving.js): the strike a
	// tick later only lands while the token is still the one
	// the swing set.
	aggression map[*game.NPC]*aggressionToken
	// stunHits is the set of stun HitDamage values the
	// pickpocket fail created (stunHits, Pickpocket.Thieving.js):
	// retribution must not trigger on them.
	stunHits map[*game.HitDamage]struct{}
	// dorgesh is the per-tile rich-chest state (tile key, as TS
	// tracks it: the chest object, whether it is empty, and
	// when it refills).
	dorgesh map[game.Location]*dorgeshState
	// soul is the per-tile Isle of Souls chest state: the chest
	// object and the token-guarded close task.
	soul map[game.Location]*soulState
	// hamAttempts is the running H.A.M. pick-lock attempt per
	// player (attempts, HamTrapdoor.Thieving.js).
	hamAttempts map[*game.Player]*hamAttempt
	// dorgeshAttempts is the running rich-chest pick-lock
	// attempt per player (attempts,
	// DorgeshKaanRichChest.Thieving.js).
	dorgeshAttempts map[*game.Player]*dorgeshAttempt
	// stepBusy is the running step list per player (the
	// runner's busy lock, ObstacleRunner.Agility.js:91-93:
	// the "agility.obstacle" attribute is set while a run
	// plays).
	stepBusy map[*game.Player]*stepRun
	// theftTimers is the running merchant-marking timer per
	// player and theft key (timers, Stalls.Thieving.js),
	// keyed by the player pointer the way TS keys its
	// CountdownTasks by the player object.
	theftTimers map[*game.Player]map[string]*game.Task
	// depleted is the depleted stalls by tile
	// (depleted, Stalls.Thieving.js): the original object and
	// its empty replacement until the respawn swaps back.
	depleted map[game.Location]*depletedStall
}

func newShared(tables *Tables) *shared {
	return &shared{
		tables:          tables,
		caughtAt:        map[*game.Player]int64{},
		latestAttempt:   map[*game.Player]*pickpocketAttempt{},
		unconscious:     map[*game.NPC]*unconsciousState{},
		aggression:      map[*game.NPC]*aggressionToken{},
		stunHits:        map[*game.HitDamage]struct{}{},
		dorgesh:         map[game.Location]*dorgeshState{},
		soul:            map[game.Location]*soulState{},
		hamAttempts:     map[*game.Player]*hamAttempt{},
		dorgeshAttempts: map[*game.Player]*dorgeshAttempt{},
		stepBusy:        map[*game.Player]*stepRun{},
		theftTimers:     map[*game.Player]map[string]*game.Task{},
		depleted:        map[game.Location]*depletedStall{},
	}
}

// plugin is the package singleton, initialized at package load
// so the Set* installers work before hub Load
// (installThievingTables runs before Load, as Firemaking's
// wiring comment explains).
var plugin = newShared(nil)

func init() {
	plugins.Register(Plugin)
}

// Plugin is the registered Thieving plugin value.
var Plugin = plugin.plugin()

func (s *shared) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Thieving",
		Description: "Pickpocketing, stalls, chests, blackjacking, the H.A.M. trapdoor and the Ardougne castle doors, with the coin pouch and the events other plugins use for pickpocket targets and thieving completions.",
		Members:     true,
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			s.register()
		},
	}
}

// SetTables installs the loaded tables on the package plugin
// (the Firemaking SetTables precedent; cmd/server calls it
// from installThievingTables).
func SetTables(t *Tables) {
	if plugin != nil {
		plugin.tables = t
	}
}

// SetMembersWorld installs the members-world flag on the
// package plugin (the Firemaking SetMembersWorld precedent).
func SetMembersWorld(members bool) { plugin.members = members }

// SetWorldSeams installs the world seams on the package plugin
// (the Slayer SetWilderness / SetNpcSlayerLevel precedent):
// the task manager fallback, the world process cycle, the
// nearby-NPC lookup, and the region manager. All of them may
// be nil: the handlers degrade (no tasks scheduled, cycle 0,
// no guards found, no CanMove/Blocked answers).
func SetWorldSeams(tasks *game.TaskManager, cycle func() int64, npcsNear func(loc game.Location, radius int, area *game.PrivateArea) []*game.NPC, regionManager *game.RegionManager) {
	if plugin == nil {
		return
	}
	plugin.tasks = tasks
	plugin.cycleFunc = cycle
	plugin.npcsNearFunc = npcsNear
	plugin.regionManager = regionManager
}

// taskManager returns the TaskManager to schedule on: the
// hub's first (the herblore taskManager precedent), else the
// installed fallback. Nil schedules nothing.
func (s *shared) taskManager() *game.TaskManager {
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

// cycle returns the world process cycle (world.ProcessCycle),
// or 0 without the seam (the Pickpocket caughtAt hold then
// never blocks, as there is no cycle to hold against).
func (s *shared) cycle() int64 {
	if s == nil || s.cycleFunc == nil {
		return 0
	}
	return s.cycleFunc()
}

// npcsNear returns the NPCs within radius tiles of loc in
// area (Chebyshev, the guard lookout's radius). Empty without
// the seam (fail-open: no guards are ever found).
func (s *shared) npcsNear(loc game.Location, radius int, area *game.PrivateArea) []*game.NPC {
	if s == nil || s.npcsNearFunc == nil {
		return nil
	}
	return s.npcsNearFunc(loc, radius, area)
}

// --- varp / varbit access ------------------------------------
// (the Slayer shared.go varp/varbit seam: the session's
// GetVarbit/SendVarbit/GetVarp/SendVarp, no-op without one).

type varpReader interface{ GetVarp(id int) int }
type varpSender interface{ SendVarp(id, value int) }
type varbitReader interface{ GetVarbit(id int) int }
type varbitSender interface{ SendVarbit(id, value int) }

func (s *shared) getVarp(p *game.Player, id int) int {
	if p == nil || p.Session == nil || id < 0 {
		return 0
	}
	if r, ok := p.Session.(varpReader); ok {
		return r.GetVarp(id)
	}
	return 0
}

func (s *shared) setVarp(p *game.Player, id, value int) {
	if p == nil || p.Session == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(varpSender); ok {
		w.SendVarp(id, value)
	}
}

func (s *shared) getVarbit(p *game.Player, id int) int {
	if p == nil || p.Session == nil || id < 0 {
		return 0
	}
	if r, ok := p.Session.(varbitReader); ok {
		return r.GetVarbit(id)
	}
	return 0
}

func (s *shared) setVarbit(p *game.Player, id, value int) {
	if p == nil || p.Session == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(varbitSender); ok {
		w.SendVarbit(id, value)
	}
}

// schedule schedules a task on the task manager (nil-safe:
// without a manager nothing is scheduled).
func (s *shared) schedule(task *game.Task) {
	if s == nil || task == nil {
		return
	}
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(task)
	}
}

// cancelTasks cancels every task keyed to the player
// (TaskManager.cancelTasks(player.getIndex()), the herblore
// cancelTasks precedent).
func (s *shared) cancelTasks(player *game.Player) {
	if player == nil {
		return
	}
	if tm := s.taskManager(); tm != nil {
		tm.CancelTasks(player.Index)
	}
}

// register wires every handler (the 8 units, in upstream file
// order: Pickpocket, CoinPouch, Stalls, Blackjacking,
// HamTrapdoor, ArdougneCastleDoors, DorgeshKaanRichChest,
// SoulChest).
func (s *shared) register() {
	api := s.api
	if api == nil {
		return
	}

	// Pickpocket (Pickpocket.Thieving.js:573-582): the
	// retribution guard, the rogue set text, the wear
	// attributes (both outlast a relog), the Pickpocket
	// action on every target NPC name without a custom
	// option, the Digsite workman's Steal-from, and the
	// necklace / gloves Check actions.
	api.OnCustomEvent("retribution:trigger", s.stunDeathSkipsRetribution)
	api.OnCustomEvent(game.EquipmentEffectsEventName, s.addRogueSetText)
	api.PersistAttribute(glovesOfSilenceAttribute, 0)
	api.PersistAttribute(dodgyNecklaceAttribute, dodgyNecklaceCharges)
	if s.tables != nil {
		actions := map[string]plugins.NpcInteractionHandler{"Pickpocket": s.pickpocket}
		for _, name := range s.tables.PickpocketNPCNames() {
			api.OnNpcInteraction(name, actions)
		}
	}
	api.OnNpcInteraction("Digsite workman", map[string]plugins.NpcInteractionHandler{"Steal-from": s.pickpocket})
	api.OnItemActionNamed("Dodgy necklace", map[string]plugins.ItemActionHandler{"Check": s.checkDodgyNecklace}, nil)
	api.OnItemActionNamed("Gloves of silence", map[string]plugins.ItemActionHandler{"Check": s.checkGloves}, nil)

	// CoinPouch (CoinPouch.Thieving.js:68): left-click opens
	// all, right-click opens one.
	api.OnItemActionNamed("Coin pouch", map[string]plugins.ItemActionHandler{"Open-all": s.openAllPouches, "Open": s.openOnePouch}, nil)

	// Stalls (Stalls.Thieving.js:476-505): login/logout re-arm
	// and stop the theft timers, and one Steal-from handler
	// per stall object name with TS's exact option text
	// ("Steal-from", "Steal-From" on the Market stall, and
	// "Steal from" on the Ape Atoll stalls). The theft record
	// persists with no default (TS: null); the marked
	// merchants answer Talk-to / Trade.
	api.PersistAttribute(theftAttribute)
	api.OnPlayerLogin(s.stallLogin)
	api.OnPlayerLogout(s.stallLogout)
	for name, option := range stallObjectOptions {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{option: s.stealFromStall})
	}
	api.OnObjectInteractionNamed("Clothes stall", map[string]plugins.ObjectInteractionHandler{"Steal-from": s.stealFromClothesStall})
	if s.tables != nil {
		seen := map[string]bool{}
		for _, stall := range s.tables.Stalls {
			if !stall.MarksMerchant {
				continue
			}
			for _, owner := range stall.Owners {
				if !seen[owner] {
					seen[owner] = true
					api.OnNpcInteraction(owner, map[string]plugins.NpcInteractionHandler{"Talk-to": s.merchantInteraction, "Trade": s.merchantInteraction})
				}
			}
		}
	}

	// Blackjacking (Blackjacking.Thieving.js:179-180): Lure and
	// Knock-Out on the two target names, and the
	// pickpocket-target consumer that makes an unconscious
	// target pickpocketable.
	for _, name := range blackjackTargetNames {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{"Lure": s.lure, "Knock-Out": s.knockOut})
	}
	api.OnCustomEvent("thieving:pickpocket-target", s.blackjackPickpocketTarget)

	// HamTrapdoor (HamTrapdoor.Thieving.js:116) and
	// ArdougneCastleDoors (ArdougneCastleDoors.Thieving.js:119):
	// both run before the normal object handlers. The HAM
	// attempt also cancels on world input.
	api.OnBeforeObjectInteraction(s.hamTrapdoor)
	api.OnBeforeObjectInteraction(s.castleDoor)
	api.OnCustomEvent("player:world-input", s.hamCancel)
	api.OnCustomEvent("loc-teleports:arrived", s.hamArrived)

	// DorgeshKaanRichChest (DorgeshKaanRichChest.Thieving.js:215)
	// and SoulChest (SoulChest.Thieving.js:273) share the
	// "Chest" name but not the option: "Pick-lock" (Dorgesh)
	// vs "Picklock" (SoulChest). The hub matches the raw
	// interaction text at the click slot, so one registration
	// covers both.
	api.OnObjectInteractionNamed("Chest", map[string]plugins.ObjectInteractionHandler{
		"Pick-lock": s.dorgeshPickLock,
		"Picklock":  s.soulPicklock,
	})
}

// logout clears the per-player WeakMap state (the stall
// logout also stops the theft timers; see stalls.go).
func (s *shared) logout(player *game.Player) {
	if s == nil || player == nil {
		return
	}
	delete(s.caughtAt, player)
	delete(s.latestAttempt, player)
	if attempt, running := s.hamAttempts[player]; running && attempt.task != nil {
		attempt.task.Stop()
	}
}
