// Package cerberus is the Go port of bosses/Cerberus
// (Cerberus.plugin.js + cerberus/{Common,Lair,Combat,
// Fight,Kills}.Cerberus.js, 777 lines, TSPS commit
// bfd81e3; Phase 138): Cerberus in her lair — the three
// task-gated arenas off the Key Master's hall (Iron
// Winch in, Portcullis out, the hall's cave back to
// Taverley Dungeon), her fight with its triple attack,
// summoned souls and lava pools, and the kill (count,
// varp, 690 Slayer XP on task). Her loot is the
// "cerberus" npc-drops table and the Hellpuppy roll the
// pets table's; she respawns as she sat, from her world
// spawn.
//
// The ids resolve from cache gameval names, as upstream
// Common.init does: LoadFromCache reads them and
// cmd/server installs the tables before hub Load (the
// kingblackdragon precedent). Without tables the plugin
// registers nothing but the kill-count attribute: no
// form of Cerberus is recognised, so the arenas, fight
// and kill all stay inert (fail-closed).
//
// Residuals (named): the league echo-orb entry prompt
// ("echo-boss:entry") is emitted but has no Go consumer
// yet, so entry proceeds (the kingblackdragon/hespori
// precedent); applyPrayerDrainModifiers has no Go seam,
// so its only upstream modifier (spectral spirit shield
// halving) is applied locally in the soul drain; the
// "combat:no-regen" flag has no Go form and no NPC
// hitpoints regeneration exists in Go to suppress.
package cerberus

import (
	"fmt"
	"math/rand/v2"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tables is the resolved id set (Common.ids): NPC forms,
// locs, sequences and spotanims by role.
type Tables struct {
	Attacking, Sitting, Resetting    int
	SoulRanged, SoulMagic, SoulMelee int
	Winch, Portcullis, Flames        int
	Caves                            []int
	SeqStand, SeqSit                 int
	SeqMagic, SeqRanged, SeqMelee    int
	SeqHowl, SeqLava                 int
	SeqSoulRanged, SeqSoulMagic      int
	SeqSoulMelee                     int
	SpotMagic, SpotRanged            int
	SpotLavaFlight, SpotLavaPool     int
	SpotSoulMelee                    int
}

// LoadFromCache resolves every gameval name in
// cerberus.json against the cache (Common.init): an
// unknown name is an error, as upstream throws. A nil
// cache yields empty tables (NoCache mode).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	tables := &Tables{}
	if defs == nil {
		return tables, nil
	}
	npc := func(name string, dst *int) error {
		id, ok, err := defs.GetNpcId(name)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("cerberus: unknown npc %s", name)
		}
		*dst = id
		return nil
	}
	locID := func(name string, dst *int) error {
		id, ok, err := defs.GetLocId(name)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("cerberus: unknown loc %s", name)
		}
		*dst = id
		return nil
	}
	seq := func(name string, dst *int) error {
		id, ok, err := defs.GetSeqId(name)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("cerberus: unknown seq %s", name)
		}
		*dst = id
		return nil
	}
	spot := func(name string, dst *int) error {
		id, ok, err := defs.GetSpotanimId(name)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("cerberus: unknown spotanim %s", name)
		}
		*dst = id
		return nil
	}
	for _, step := range []error{
		npc("cerberus_attacking", &tables.Attacking),
		npc("cerberus_sitting", &tables.Sitting),
		npc("cerberus_resetting", &tables.Resetting),
		npc("cerberus_spectre_ranged", &tables.SoulRanged),
		npc("cerberus_spectre_magic", &tables.SoulMagic),
		npc("cerberus_spectre_melee", &tables.SoulMelee),
		locID("hellhound_winch", &tables.Winch),
		locID("hellhound_iron_gate_active", &tables.Portcullis),
		locID("hellhound_firewall", &tables.Flames),
		seq("cerberus_idle_to_stand", &tables.SeqStand),
		seq("cerberus_stand_to_sit", &tables.SeqSit),
		seq("cerberus_fire_breath", &tables.SeqMagic),
		seq("cerberus_attack_range", &tables.SeqRanged),
		seq("cerberus_bite", &tables.SeqMelee),
		seq("cerberus_howl", &tables.SeqHowl),
		seq("cerberus_special_attack_flame", &tables.SeqLava),
		seq("spectre_ghost_range_attack", &tables.SeqSoulRanged),
		seq("spectre_ghost_mage_attack", &tables.SeqSoulMagic),
		seq("spectre_ghost_melee_attack", &tables.SeqSoulMelee),
		spot("hh_hellfire_burst", &tables.SpotMagic),
		spot("hh_bone_ball_spin", &tables.SpotRanged),
		spot("cerberus_special_attack_flame", &tables.SpotLavaFlight),
		spot("fire_liquid", &tables.SpotLavaPool),
		spot("spectre_melee_proj", &tables.SpotSoulMelee),
	} {
		if step != nil {
			return nil, step
		}
	}
	for _, name := range []string{
		"hellhound_cave_entrance_01",
		"hellhound_cave_entrance_02",
		"hellhound_cave_entrance_03",
	} {
		var id int
		if err := locID(name, &id); err != nil {
			return nil, err
		}
		tables.Caves = append(tables.Caves, id)
	}
	return tables, nil
}

// EchoEntryEvent is the "echo-boss:entry" payload: a
// league character carrying the echo orb is asked first;
// a consumer sets Handled (and drives Enter itself) to
// intercept. No Go consumer exists yet. Enter re-asks
// the task rule, as the menu's answer comes later.
type EchoEntryEvent struct {
	Player  *game.Player
	Boss    string
	Enter   func()
	Handled bool
}

// state is the plugin's shared runtime state.
type state struct {
	tables *Tables
	api    *plugins.Api
	emit   func(name string, payload any)
	// rand is Math.random, injectable in tests.
	rand func() float64
	// spawnFn/removeFn override the Api seams in tests.
	spawnFn  func(id int, at game.Location) *game.NPC
	removeFn func(npc *game.NPC)
	// laterFn overrides the task-manager delay in tests.
	laterFn func(ticks int, action func())
	// objectsFn overrides the object registry in tests.
	objectsFn func() plugins.ObjectManagerAPI

	arenas []*arena
	fights map[*game.NPC]*fight
}

func newState() *state {
	s := &state{rand: rand.Float64, fights: map[*game.NPC]*fight{}}
	for _, def := range arenaDefs {
		s.arenas = append(s.arenas, newArena(s, def))
	}
	return s
}

var shared = newState()

// Plugin is the registered Cerberus plugin value.
var Plugin = shared.plugin()

func init() {
	plugins.Register(Plugin)
}

// SetTables installs the resolved id tables. cmd/server
// calls it before hub Load.
func SetTables(tables *Tables) {
	shared.tables = tables
}

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Cerberus",
		Description: "Cerberus in her lair: the winches, arenas, fire wall and exits, the triple attack with souls and lava, and the kill.",
		Members:     true,
		Register:    s.register,
	}
}

// register wires the arenas, the combat-method provider,
// the object clicks, the dialogue condition, the hit
// gate and the kill (the units' attach functions).
// Without tables only the attribute persists.
func (s *state) register(api *plugins.Api) {
	if api == nil {
		return
	}
	s.api = api
	s.emit = api.EmitCustomEvent
	api.PersistAttribute(killsAttribute, 0)
	if s.tables == nil {
		return
	}
	for _, a := range s.arenas {
		api.RegisterArea(a.area)
	}
	api.RegisterNpcCombatMethodProvider([]int{s.tables.Attacking},
		func(npc *game.NPC) any { return &cerberusMethod{state: s} }, false)
	api.OnObjectInteractionNamed("Iron Winch", map[string]plugins.ObjectInteractionHandler{
		"Turn": s.turnWinch, "Peek": s.peekWinch,
	})
	api.OnObjectInteractionNamed("Portcullis", map[string]plugins.ObjectInteractionHandler{
		"Exit": s.leaveArena,
	})
	api.OnObjectInteractionNamed("Flames", map[string]plugins.ObjectInteractionHandler{
		"Pass": s.passFireWall, "Quick Pass": s.passFireWall,
	})
	api.OnObjectInteractionNamed("Cave", map[string]plugins.ObjectInteractionHandler{
		"Crawl": s.leaveLair,
	})
	api.OnNpcDialogueCondition(s.keyMasterCondition)
	api.OnCombatHitDamage(s.cerberusHit)
	api.OnNpcDeath(s.cerberusDeath)
	api.OnCustomEvent("slayer:task-kill", s.slayerXP)
	api.OnPlayerLogin(s.sendKillCount)
}

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	} else if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

// later runs action ticks ticks from now (at least one):
// Common.later over the task manager.
func (s *state) later(ticks int, action func()) {
	if action == nil {
		return
	}
	if ticks < 1 {
		ticks = 1
	}
	if s.laterFn != nil {
		s.laterFn(ticks, action)
		return
	}
	if s.api == nil {
		return
	}
	tm := s.api.GetTaskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(ticks, func(int64) bool { action(); return true })
	task.Name = "cerberus:later"
	tm.Schedule(task)
}

func (s *state) spawn(id int, at game.Location) *game.NPC {
	if s.spawnFn != nil {
		return s.spawnFn(id, at)
	}
	if s.api != nil {
		return s.api.SpawnNpc(id, at, nil)
	}
	return nil
}

func (s *state) remove(npc *game.NPC) {
	if npc == nil {
		return
	}
	if s.removeFn != nil {
		s.removeFn(npc)
		return
	}
	if s.api != nil {
		s.api.RemoveNpc(npc)
	}
}

// randomInt is Common.randomInt: uniform in [min, max].
func (s *state) randomInt(min, max int) int {
	return min + int(s.rand()*float64(max-min+1))
}

// isCerberus reports whether npc is one of her three
// forms (Common.isCerberus, by content id).
func (s *state) isCerberus(npc *game.NPC) bool {
	if npc == nil || s.tables == nil {
		return false
	}
	id := npc.ContentID()
	return id == s.tables.Attacking || id == s.tables.Sitting || id == s.tables.Resetting
}

// isSoul reports whether npc is a summoned soul.
func (s *state) isSoul(npc *game.NPC) bool {
	if npc == nil || s.tables == nil {
		return false
	}
	id := npc.ContentID()
	return id == s.tables.SoulRanged || id == s.tables.SoulMagic || id == s.tables.SoulMelee
}

// distanceToFootprint is the Chebyshev distance from a
// tile to an NPC's footprint (0 inside it).
func distanceToFootprint(at game.Location, npc *game.NPC) int {
	base := npc.Location()
	size := max(1, npc.Size())
	dx := max(base.X-at.X, 0, at.X-(base.X+size-1))
	dy := max(base.Y-at.Y, 0, at.Y-(base.Y+size-1))
	return max(dx, dy)
}

// hurtPlayer is Common.hurtPlayer: typeless damage now
// (a blue splat for none).
func hurtPlayer(player *game.Player, amount int) int {
	damage := max(0, amount)
	mask := game.HitMaskBlue
	if damage > 0 {
		mask = game.HitMaskRed
	}
	player.GetCombat().HitQueue().AddPendingDamage(
		[]*game.HitDamage{game.NewHitDamage(damage, mask)})
	return damage
}

// elysianCut is Common.elysianCut: the Elysian spirit
// shield's 25% cut, 70% of the time.
func (s *state) elysianCut(player *game.Player, damage int) int {
	if player.Equipment() == nil || !player.Equipment().Contains(game.ElysianSpiritShieldID) {
		return damage
	}
	if s.rand() >= game.ElysianActivationChance {
		return damage
	}
	player.PerformGraphic(elysianGraphic, 0, 40)
	return int(float64(damage) * game.ElysianDamageReduction)
}

// onTask is Common.onTask: whether the player's Slayer
// task lets them fight Cerberus (a hellhound or Cerberus
// task). Only her attacking form carries the hellhound
// task in the cache, so she is asked about as that form
// wherever she is sitting.
func (s *state) onTask(player *game.Player, npc *game.NPC) bool {
	if player == nil || npc == nil || s.tables == nil {
		return false
	}
	request := &slayer.SlayerTaskEvent{
		Player: player, NPC: npc, NpcID: s.tables.Attacking,
		HasNpcID: true, Location: npc.Location(),
	}
	s.emitEvent("slayer:on-task", request)
	return request.OnTask
}

// attrInt reads an integer attribute in any numeric form
// a save may carry.
func attrInt(player *game.Player, key string) int {
	switch value := player.GetAttribute(key).(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	}
	return 0
}
