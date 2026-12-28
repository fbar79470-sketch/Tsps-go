package skillcapes

// MetalAttraction.SkillCapes.js (81 lines): Ranging cape metal
// attraction (Wiki: Ranging cape, "Metal attraction").
//
// About every 3.5 minutes a worn Ranging cape (or max cape, through
// hasPerk) attracts one steel item into the player's inventory, or
// a mithril item once Vorkath's head has been used on the cape
// (vorkathAttr). The player must have moved at least three tiles
// since the last attraction. "Commune" turns it off (junkOffAttr,
// set by the Options unit). The cape must stay worn: removing it
// resets the timer.
//
// ponytail: a fixed 350-tick interval stands in for the live
// "approximately 3.5 minutes"; the wiki gives no distribution
// (upstream's own note, MetalAttraction:9-10).
//
// The interval, move distance and weighted tables are
// data/skillcapes.json's metalAttraction block; the item ids below
// are its gamevals resolved against the rev-242 cache
// (caches/osrs-242_2026-11-03), named in the comments.

import (
	"math/rand/v2"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// metalIntervalTicks is metalAttraction.intervalTicks (350).
	metalIntervalTicks = 350
	// metalMoveTiles is metalAttraction.moveTiles (3).
	metalMoveTiles = 3
	// metalRollTotal is the tables' weight sum: roll() draws
	// random()*2000 (MetalAttraction:26).
	metalRollTotal = 2000
)

// metalEntry is one weighted row of a metal-attraction table.
type metalEntry struct {
	id     int
	weight int
}

// metalSteelTable is metalAttraction.steel, in json order.
var metalSteelTable = []metalEntry{
	{886, 1975}, // steel_arrow
	{808, 5},    // steel_dart
	{865, 5},    // steel_knife
	{440, 5},    // iron_ore
	{1539, 5},   // nails (Steel nails)
	{7767, 1},   // poh_toy_mouse_unwound (Toy mouse)
	{687, 1},    // digsitearrow (Broken arrow)
	{41, 1},     // steel_arrowheads (Steel arrowtips)
	{1141, 1},   // steel_med_helm
	{2353, 1},   // steel_bar
}

// metalMithrilTable is metalAttraction.mithril, in json order.
var metalMithrilTable = []metalEntry{
	{888, 1975}, // mithril_arrow
	{809, 5},    // mithril_dart
	{866, 5},    // mithril_knife
	{447, 5},    // mithril_ore
	{4822, 5},   // nails_mithril (Mithril nails)
	{890, 1},    // adamant_arrow
	{687, 1},    // digsitearrow (Broken arrow)
	{42, 1},     // mithril_arrowheads (Mithril arrowtips)
	{1143, 1},   // mithril_med_helm
	{2359, 1},   // mithril_bar
}

// metalState is one player's attraction timer and last-attraction
// tile (MetalAttraction:35-52). Upstream keeps it in a WeakMap so
// it survives equipment changes but not the player; Go keeps a
// mutex-guarded map keyed by *game.Player (never the index —
// indexes are reused), cleaned on login and logout exactly as
// upstream deletes on both.
type metalState struct {
	ticks   int
	x, y, z int
}

// metalUnit is the MetalAttraction unit's state.
type metalUnit struct {
	s      *state
	rand   func() float64
	perk   func(p *game.Player) bool
	mu     sync.Mutex
	states map[*game.Player]*metalState
}

func newMetalUnit(s *state) *metalUnit {
	return &metalUnit{
		s:    s,
		rand: rand.Float64,
		perk: func(p *game.Player) bool {
			return hasPerk(p, "RANGED", false)
		},
		states: make(map[*game.Player]*metalState),
	}
}

// metalTableFor picks the steel or mithril table (tableFor,
// MetalAttraction:20-22).
func metalTableFor(p *game.Player) []metalEntry {
	if p != nil && p.GetAttribute(vorkathAttr) == true {
		return metalMithrilTable
	}
	return metalSteelTable
}

// metalRoll draws one item id from a table (roll,
// MetalAttraction:24-32): a uniform draw over the 2000 total
// weight, walked in table order; falling off the end (a draw of
// exactly the total) yields the last entry.
func metalRoll(table []metalEntry, random func() float64) int {
	value := random() * metalRollTotal
	for _, entry := range table {
		value -= float64(entry.weight)
		if value < 0 {
			return entry.id
		}
	}
	return table[len(table)-1].id
}

// stateFor returns the player's timer, creating it at the current
// tile on first sight (stateFor, MetalAttraction:38-46).
func (u *metalUnit) stateFor(p *game.Player) *metalState {
	u.mu.Lock()
	defer u.mu.Unlock()
	st, ok := u.states[p]
	if !ok {
		loc := p.Location()
		st = &metalState{x: loc.X, y: loc.Y, z: loc.Z}
		u.states[p] = st
	}
	return st
}

// forget drops the player's timer (the login/logout deletes,
// MetalAttraction:76-77).
func (u *metalUnit) forget(p *game.Player) {
	if p == nil {
		return
	}
	u.mu.Lock()
	delete(u.states, p)
	u.mu.Unlock()
}

func metalReset(st *metalState, loc game.Location) {
	st.ticks = 0
	st.x, st.y, st.z = loc.X, loc.Y, loc.Z
}

// process is one player tick (process, MetalAttraction:54-68):
// without the perk, or with junk gathering communed off, the timer
// resets every tick; otherwise it counts up, and once the interval
// has passed, a move of at least three tiles (Chebyshev, plane
// ignored as upstream) with a free inventory slot attracts one
// item and resets. A full inventory or too small a move leaves the
// timer running past the interval, so the next tick retries.
func (u *metalUnit) process(p *game.Player) {
	if p == nil {
		return
	}
	st := u.stateFor(p)
	loc := p.Location()
	if !u.perk(p) || p.GetAttribute(junkOffAttr) == true {
		metalReset(st, loc)
		return
	}
	st.ticks++
	if st.ticks < metalIntervalTicks {
		return
	}
	moved := max(metalAbs(loc.X-st.x), metalAbs(loc.Y-st.y))
	if moved < metalMoveTiles {
		return
	}
	if p.Inventory().GetFreeSlots() == 0 {
		return
	}
	p.Inventory().Adds(metalRoll(metalTableFor(p), u.rand), 1)
	metalReset(st, loc)
}

func metalAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// attachMetal wires the MetalAttraction unit
// (attachMetalAttraction, MetalAttraction:70-78). Upstream resolves
// the table ids at attach; the Go tables are pre-resolved constants
// (see the file header), so attach only registers.
func attachMetal(s *state) {
	if s == nil || s.api == nil {
		return
	}
	u := newMetalUnit(s)
	s.api.OnPlayerProcess(func(ev *plugins.PlayerProcessEvent) {
		if ev != nil {
			u.process(ev.Player)
		}
	})
	s.api.OnPlayerLogin(func(ev *plugins.PlayerLoginEvent) {
		if ev != nil {
			u.forget(ev.Player)
		}
	})
	s.api.OnPlayerLogout(func(ev *plugins.PlayerLogoutEvent) {
		if ev != nil {
			u.forget(ev.Player)
		}
	})
}
