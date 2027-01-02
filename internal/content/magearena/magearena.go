// Package magearena is the Go port of MageArena
// (plugins/minigames/MageArena.plugin.js + magearena/ units,
// 2,436 lines; Phase 111, PHASE111_PLAN.md): the deep-Wilderness
// magic minigame — battle mages and their god-spell aggression,
// arena levers and sparkling pools, god statues handing out
// capes, the 100-cast charging that unlocks each god spell
// outside the arena, Kolodion's duel (Mage Arena I), and the
// Mage Arena II miniquest (Enchanted symbol, three followers,
// imbued god capes). One file per upstream unit.
//
// The Mage Arena bank's lever pair, bank chest, deposit box and
// the Chamber guardian's staff shop are already world content.
// Deviations (PHASE111_PLAN.md): onNpcHitModify is unported, so
// duel/follower damage zeroing rides OnCombatHitDamage;
// battle-mage cape exclusion rides onCanAttack (no
// isAggressiveTo instance seam) and aggression itself is a
// per-instance definition wrapper; SpawnNpc's unique claim has
// no Go form, so one-follower-per-spawn-point is tracked here.
package magearena

import (
	"math"
	"math/rand/v2"
	"sync"

	"osrs-go-server/internal/content/quests"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// NPC ids (NpcIdentifiers.ts).
const (
	chamberGuardianNPCID = 1602
	kolodionNPCID        = 1603
	battleMageZamorakID  = 1610
	battleMageSaradomin  = 1611
	battleMageGuthixID   = 1612
	energyBallNPCID      = 7514
)

// Item ids (ItemIdentifiers.ts).
const (
	saradominCapeID  = 2412
	guthixCapeID     = 2413
	zamorakCapeID    = 2414
	saradominStaffID = 2415
	guthixStaffID    = 2416
	zamorakStaffID   = 2417
	enchantedSymbol  = 21800
)

// god is one god's spell/cape/staff set, shared by Spells,
// BattleMages, Statues and the followers.
type god struct {
	key       string // "saradomin" | "guthix" | "zamorak"
	name      string // "Saradomin"
	spellName string // "Saradomin Strike"
	spellID   int
	counter   string // charge attribute
	capeID    int
	staffID   int
	// capeIDs is every cape form that counts as wearing this
	// god's cape (plain, _2, imbued x4).
	capeIDs []int
	// mageID is this god's battle mage NPC id.
	mageID int
}

// gods in Spells.GODS order (Saradomin, Guthix, Zamorak).
var gods = []god{
	{key: "saradomin", name: "Saradomin", spellName: "Saradomin Strike", spellID: 1190,
		counter: "mage-arena:charge:saradomin", capeID: saradominCapeID, staffID: saradominStaffID,
		capeIDs: []int{2412, 15615, 21791, 21792, 23607, 23608}, mageID: battleMageSaradomin},
	{key: "guthix", name: "Guthix", spellName: "Claws of Guthix", spellID: 1191,
		counter: "mage-arena:charge:guthix", capeID: guthixCapeID, staffID: guthixStaffID,
		capeIDs: []int{2413, 15616, 21793, 21794, 23603, 23604}, mageID: battleMageGuthixID},
	{key: "zamorak", name: "Zamorak", spellName: "Flames of Zamorak", spellID: 1192,
		counter: "mage-arena:charge:zamorak", capeID: zamorakCapeID, staffID: zamorakStaffID,
		capeIDs: []int{2414, 15617, 21795, 21796, 23605, 23606}, mageID: battleMageZamorakID},
}

func godBySpell(spellID int) *god {
	for i := range gods {
		if gods[i].spellID == spellID {
			return &gods[i]
		}
	}
	return nil
}

func godByMage(npcID int) *god {
	for i := range gods {
		if gods[i].mageID == npcID {
			return &gods[i]
		}
	}
	return nil
}

func godByKey(key string) *god {
	for i := range gods {
		if gods[i].key == key {
			return &gods[i]
		}
	}
	return nil
}

// arenaBox is the arena rectangle (Spells/BattleMages ARENA).
var arenaBox = struct{ minX, maxX, minY, maxY, z int }{3089, 3117, 3921, 3946, 0}

func inArena(p *game.Player) bool {
	if p == nil {
		return false
	}
	at := p.Location()
	return at.Z == arenaBox.z && at.X >= arenaBox.minX && at.X <= arenaBox.maxX &&
		at.Y >= arenaBox.minY && at.Y <= arenaBox.maxY
}

// shared is the plugin instance state. Seams default to the Api
// surfaces; tests inject fakes.
type shared struct {
	mu   sync.Mutex
	api  *plugins.Api
	emit func(name string, payload any)

	spawn  func(id int, loc game.Location, owner *game.Player) *game.NPC
	remove func(npc *game.NPC) bool
	submit func(task *game.Task)
	cycle  func() int64
	rand   func(n int) int // [0,n)
	// blocked is the collision seam (cmd/server wiring);
	// nil reads every tile as open.
	blocked func(loc game.Location, area *game.PrivateArea) bool

	questI  *quests.Quest
	questII *quests.Quest

	// Spells: last refusal-message cycle per player.
	lastDenied map[*game.Player]int64
	// MageArenaI duels.
	duels  map[*game.Player]*game.NPC
	owners map[*game.NPC]*game.Player
	// lastMagicReminder throttles the duel magic-only line.
	lastMagicReminder map[*game.Player]int64
	// BattleMages: instances already definition-patched.
	patched map[*game.NPC]bool
	// Kolodion pending hand-in/imbue per player.
	pending  map[*game.Player]*follower
	usedCape map[*game.Player]int
	// Symbol readings/timer.
	lastReadings map[*game.Player]map[string]int
	ticking      map[*game.Player]bool
	// Followers active by NPC.
	active map[*game.NPC]*followerState
}

var instance = newShared()

func newShared() *shared {
	return &shared{
		rand:              rand.IntN,
		lastDenied:        map[*game.Player]int64{},
		duels:             map[*game.Player]*game.NPC{},
		owners:            map[*game.NPC]*game.Player{},
		lastMagicReminder: map[*game.Player]int64{},
		patched:           map[*game.NPC]bool{},
		pending:           map[*game.Player]*follower{},
		usedCape:          map[*game.Player]int{},
		lastReadings:      map[*game.Player]map[string]int{},
		ticking:           map[*game.Player]bool{},
		active:            map[*game.NPC]*followerState{},
	}
}

// SetBlockedSeam installs the collision reader (cmd/server,
// regions.BlockedInArea — the barrows precedent).
func SetBlockedSeam(blocked func(game.Location, *game.PrivateArea) bool) {
	instance.blocked = blocked
}

func (s *shared) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *shared) now() int64 {
	if s.cycle != nil {
		return s.cycle()
	}
	if s.api != nil && s.api.Core() != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

func (s *shared) submitTask(task *game.Task) {
	if s.submit != nil {
		s.submit(task)
		return
	}
	if s.api != nil {
		if manager := s.api.GetTaskManager(); manager != nil {
			manager.Schedule(task)
		}
	}
}

// later runs action after ticks game ticks (the units' later()).
func (s *shared) later(ticks int, action func()) {
	task := game.NewTask(ticks, func(int64) bool {
		action()
		return true
	})
	task.Name = "mage-arena:later"
	s.submitTask(task)
}

// every runs action every ticks until it returns false.
func (s *shared) every(ticks int, action func() bool) {
	task := game.NewTask(ticks, func(int64) bool {
		return !action()
	})
	task.Name = "mage-arena:every"
	s.submitTask(task)
}

func (s *shared) spawnNPC(id int, loc game.Location, owner *game.Player) *game.NPC {
	if s.spawn != nil {
		return s.spawn(id, loc, owner)
	}
	if s.api != nil {
		return s.api.SpawnNpc(id, loc, owner)
	}
	return nil
}

func (s *shared) removeNPC(npc *game.NPC) {
	if s.remove != nil {
		s.remove(npc)
		return
	}
	if s.api != nil {
		s.api.RemoveNpc(npc)
	}
}

// tileBlocked reads the collision seam; no seam reads open.
func (s *shared) tileBlocked(loc game.Location) bool {
	return s.blocked != nil && s.blocked(loc, nil)
}

// attrInt reads an attribute as an int (TS Number()|0).
func attrInt(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int8:
		return int(v)
	case int16:
		return int(v)
	case int32:
		return int(v)
	case int64:
		return int(v)
	case uint:
		return int(v)
	case uint8:
		return int(v)
	case uint16:
		return int(v)
	case uint32:
		return int(v)
	case uint64:
		return int(v)
	case float32:
		return floatAttrInt(float64(v))
	case float64:
		return floatAttrInt(v)
	}
	return 0
}

func floatAttrInt(v float64) int {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return int(v)
}

// sender is the session surface this package sends through.
type sender interface {
	SendVarbit(id, value int)
	SendInterfaceRemoval()
	SendGraphic(id, height, delay, x, y, level int)
}

func senderOf(p *game.Player) sender {
	if p == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

func sendVarbit(p *game.Player, id, value int) {
	if s := senderOf(p); s != nil {
		s.SendVarbit(id, value)
	}
}

func sendInterfaceRemoval(p *game.Player) {
	if s := senderOf(p); s != nil {
		s.SendInterfaceRemoval()
	}
}

// wilderness is the world's Wilderness via the area manager
// (the woodcutting precedent); nil reads as nowhere.
func (s *shared) wilderness() *game.Wilderness {
	if s.api != nil {
		if am, ok := s.api.GetAreaManager().(*game.AreaManager); ok && am != nil {
			return am.Wilderness()
		}
	}
	return nil
}

// undergroundY: the Wilderness underground half starts here.
const undergroundY = 9920

// inWilderness is the symbol/followers gate: above-ground
// Wilderness proper.
func (s *shared) inWilderness(p *game.Player) bool {
	if p == nil {
		return false
	}
	wild := s.wilderness()
	return wild != nil && wild.IsInLocation(p.Location()) && p.Location().Y < undergroundY
}

// Plugin is the registered MageArena plugin value.
var Plugin = plugins.Plugin{
	Name:        "MageArena",
	Description: "Adds the Mage Arena: battle mages, levers and pools, the god statues' capes, the 100-cast charging for each god spell, Kolodion and the Mage Arena II miniquest.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.register(api)
	},
}

func init() { plugins.Register(Plugin) }

// register wires every unit in upstream order: BattleMages,
// MageArenaI, MageArenaII, Followers, Kolodion, Levers,
// Spells, Statues, EnchantedSymbol.
func (s *shared) register(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.registerBattleMages(api)
	s.registerMageArenaI(api)
	s.registerMageArenaII(api)
	s.registerFollowers(api)
	s.registerKolodion(api)
	s.registerLevers(api)
	s.registerSpells(api)
	s.registerStatues(api)
	s.registerSymbol(api)
	s.registerScoreboard244(api)
}
