// Package dwarfcannon is the dwarf multicannon
// (DwarfCannon.plugin.js + dwarfcannon/*.js, members):
// setting it up, cannonballs, turning and firing, decay
// and repair, Nulodion's replacements and sale,
// restricted areas and the ornament kit. The quest is
// internal/content/quests/dwarfcannon.go.
package dwarfcannon

import (
	"math/rand"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- Data.DwarfCannon.js ----

// Directions in the order the barrel turns (captured):
// N, NE, E, SE, S, SW, W, NW.
var directions = [8]string{"n", "ne", "e", "se", "s", "sw", "w", "nw"}

// Varps and varbits (names as rsprox prints them).
const (
	varpFiring     = 1    // mcannonmulti: 1<<20 while firing
	varpStage      = 2    // dropcannon: 1-4, one per part
	varpBalls      = 3    // rockthrower: balls loaded
	varpOwned      = 4    // ownedmcannon: packed coord
	varpOwnedTemp  = 3551 // ownedmcannon_temp, -1 picked up
	varbitWorld    = 1968 // mcannon_world
	varbitSetup    = 2180 // mcannon_setuptime
	varbitLoadX    = 17870
	varbitBusy     = 12393
	worldMod128    = 301 % 128
	firingFlag     = 1 << 20
	soundSetup     = 2876
	soundTurn      = 2877
	soundFire      = 1667
	soundPickUp    = 2581
	setupAnimation = 827 // human_pickupfloor
	capacityBase   = 30
	maxHitSteel    = 30
	maxHitGranite  = 35
	rangedXPPerDmg = 2
	// 25 minutes set up, it breaks; 10 more unrepaired,
	// it's gone (Wiki).
	breakTicks = 2500
	loseTicks  = 3500

	steelBallItem   = 2
	graniteBallItem = 21728
	coinsItem       = 995
	ammoMouldItem   = 4
	manualItem      = 5
	ornamentKitItem = 26528
	nulodionNPC     = 1400
)

// setupTicks is ticks before each part goes down, from
// the click: base, stand, barrels, furnace (captured).
var setupTicks = [4]int{2, 2, 3, 3}

// Projectile: steel 53, granite 1443 (Wiki); heights
// 145->140 as rsprox prints them, a quarter here. Flight
// in cycles: the capture's shot north took 35, the one
// south-west 40.
const (
	projectileSteel    = 53
	projectileGranite  = 1443
	projectileStartH   = 36
	projectileEndH     = 35
	projectileAngle    = 2
	projectileProgress = 11
	projectileStraight = 35
	projectileDiagonal = 40
)

// zones is where each direction fires: polygon offsets
// from the cannon's centre, transcribed from
// Data.DwarfCannon.js ZONES. The 49 central tiles match
// the OSRS Wiki Cannon Double Shot.png diagram (upstream
// test); the outer polygons remain unverified upstream.
// Indexed as directions.
var zones = [8][][2]int{
	{{-5, 19}, {-5, 8}, {-2, 8}, {-2, 7}, {-4, 7}, {-4, 6}, {-3, 6}, {-3, 5}, {-2, 5}, {-2, 4}, {-1, 4}, {-1, 2}, {2, 2}, {2, 4}, {3, 4}, {3, 5}, {4, 5}, {4, 6}, {5, 6}, {5, 7}, {3, 7}, {3, 8}, {6, 8}, {6, 19}},
	{{18, 19}, {7, 19}, {7, 8}, {5, 8}, {5, 7}, {4, 7}, {4, 6}, {3, 6}, {3, 4}, {1, 4}, {1, 4}, {1, 1}, {4, 1}, {4, 3}, {6, 3}, {6, 4}, {7, 4}, {7, 5}, {8, 5}, {8, 7}, {18, 7}},
	{{19, 6}, {8, 6}, {8, 3}, {7, 3}, {7, 5}, {6, 5}, {6, 4}, {5, 4}, {5, 3}, {4, 3}, {4, 2}, {2, 2}, {2, -1}, {4, -1}, {4, -2}, {5, -2}, {5, -3}, {6, -3}, {6, -4}, {7, -4}, {7, -2}, {8, -2}, {8, -5}, {19, -5}},
	{{19, -17}, {19, -6}, {8, -6}, {8, -4}, {7, -4}, {7, -3}, {6, -3}, {6, -2}, {4, -2}, {4, 0}, {4, 0}, {1, 0}, {1, -3}, {3, -3}, {3, -5}, {4, -5}, {4, -6}, {5, -6}, {5, -7}, {7, -7}, {7, -17}},
	{{6, -18}, {6, -7}, {3, -7}, {3, -6}, {5, -6}, {5, -5}, {4, -5}, {4, -4}, {3, -4}, {3, -3}, {2, -3}, {2, -1}, {-1, -1}, {-1, -3}, {-2, -3}, {-2, -4}, {-3, -4}, {-3, -5}, {-4, -5}, {-4, -6}, {-2, -6}, {-2, -7}, {-5, -7}, {-5, -18}},
	{{-17, -18}, {-6, -18}, {-6, -7}, {-4, -7}, {-4, -6}, {-3, -6}, {-3, -5}, {-2, -5}, {-2, -3}, {0, -3}, {0, -3}, {0, 0}, {-3, 0}, {-3, -2}, {-5, -2}, {-5, -3}, {-6, -3}, {-6, -4}, {-7, -4}, {-7, -6}, {-17, -6}},
	{{-18, -5}, {-7, -5}, {-7, -2}, {-6, -2}, {-6, -4}, {-5, -4}, {-5, -3}, {-4, -3}, {-4, -2}, {-3, -2}, {-3, -1}, {-1, -1}, {-1, 2}, {-3, 2}, {-3, 3}, {-4, 3}, {-4, 4}, {-5, 4}, {-5, 5}, {-6, 5}, {-6, 3}, {-7, 3}, {-7, 6}, {-18, 6}},
	{{-18, 18}, {-18, 7}, {-7, 7}, {-7, 5}, {-6, 5}, {-6, 4}, {-5, 4}, {-5, 3}, {-3, 3}, {-3, 1}, {-3, 1}, {0, 1}, {0, 4}, {-2, 4}, {-2, 6}, {-3, 6}, {-3, 7}, {-4, 7}, {-4, 8}, {-6, 8}, {-6, 18}},
}

// noCannonNPCs are monsters a cannon can't hit (Wiki),
// by name; the Mage Arena's battle mages and Kolodion
// included. Turoth/Vyrewatch Sentinel and their leafy
// superiors share the attribute.
var noCannonNPCs = map[string]bool{
	"Sand crab": true, "Ammonite crab": true,
	"Demonic gorilla": true, "Kurask": true,
	"Battle mage": true, "Kolodion": true,
	"Turoth": true, "Vyrewatch Sentinel": true,
	"Spiked Turoth": true, "King kurask": true,
}

// inZone reports whether (dx, dy) from the centre is
// inside the direction polygon (even-odd on tile
// centres).
func inZone(direction, dx, dy int) bool {
	return inPolygon(zones[direction], dx, dy)
}

func inPolygon(points [][2]int, x, y int) bool {
	inside := false
	j := len(points) - 1
	for i := range points {
		xi, yi := points[i][0], points[i][1]
		xj, yj := points[j][0], points[j][1]
		if (yi > y) != (yj > y) &&
			float64(x) < float64(xj-xi)*float64(y-yi)/float64(yj-yi)+float64(xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}

// ---- Common.DwarfCannon.js ----

const (
	stateAttr     = "dwarf-cannon:state"
	lostAttr      = "dwarf-cannon:lost"
	recoveredAttr = "dwarf-cannon:recovered-ammo"
	loadXAttr     = "dwarf-cannon:load-x"
)

// kind is one cannon kind: parts (base, stand, barrels,
// furnace), locs per stage, broken loc, fire/turn anim
// bases (eight directions, N first).
type kind struct {
	name   string
	parts  [4]int
	locs   [4]int
	broken int
	fire   int
	turn   int
}

var kinds = map[string]*kind{
	"plain": {
		name:   "plain",
		parts:  [4]int{6, 8, 10, 12},
		locs:   [4]int{7, 8, 9, 6},
		broken: 14916,
		fire:   506, // mcannon_<dir>_fire (captured)
		turn:   514, // mcannon_<dir>_turn
	},
	"ornament": {
		name:   "ornament",
		parts:  [4]int{26520, 26522, 26524, 26526},
		locs:   [4]int{43029, 43030, 43031, 43027},
		broken: 43028,
		// Not captured upstream: the cache's matching
		// runs of eight, N first as for the plain cannon.
		fire: 9230,
		turn: 9239,
	},
}

func kindOfPart(itemID int) *kind {
	for _, k := range kinds {
		for _, part := range k.parts {
			if part == itemID {
				return k
			}
		}
	}
	return nil
}

// cannon is one placed cannon (TS cannon object).
type cannon struct {
	owner     string
	player    *game.Player
	kind      *kind
	sw        game.Location
	centre    game.Location
	stage     int
	steel     int
	granite   int
	direction int
	firing    bool
	firedAt   int64
	age       int
	broken    bool
	gone      bool
	object    *game.GameObject
	setupTime int64
	// partPending: a next-part task is already on its way.
	partPending bool
	sent        map[string]int
}

func (c *cannon) balls() int { return c.steel + c.granite }

// sender is the session seam the cannon sends through.
type sender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendSound(soundID, volume, delay int)
	SendObjectAnimation(objID, x, y, z, objType, objFace, animID int)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

// shared is the per-registration state (TS module state).
type shared struct {
	api     *plugins.Api
	emit    func(name string, payload any)
	cannons map[string]*cannon
	method  *cannonballMethod
	// randFloat is the damage roll (tests inject).
	randFloat func() float64
	// rollAccuracy overrides the accuracy roll (tests).
	rollAccuracy func(owner *game.Player, npc *game.NPC, style game.CombatType) bool
}

var plugin = &shared{
	cannons:   make(map[string]*cannon),
	randFloat: rand.Float64,
}

// World seams, installed by cmd/server (farming
// precedent). Nil reads degrade: no players/NPCs, no
// clipping (open ground), no boat, NPC info empty
// (targeting then requires the seam in production).
var (
	seamTasks   *game.TaskManager
	seamCycle   func() int64
	seamPlayers func() []*game.Player
	seamNPCs    func() []*game.NPC
	seamRegions clippingSeam
	seamBoat    func(p *game.Player) bool
	seamNPCInfo func(id int, p *game.Player) (name string, actions []string)
	seamObjects objectRegistry
)

// clippingSeam is the region-clipping read setup and
// run-off need (*game.RegionManager in production).
type clippingSeam interface {
	GetClipping(x, y, z int) int32
	Blocked(loc game.Location) bool
}

// SetWorldSeams installs the world seams: tasks, cycle,
// online players/NPCs, region clipping, boat-aboard and
// NPC definition info.
func SetWorldSeams(tasks *game.TaskManager, cycle func() int64,
	players func() []*game.Player, npcs func() []*game.NPC,
	regions clippingSeam, boat func(p *game.Player) bool,
	npcInfo func(id int, p *game.Player) (string, []string)) {
	seamTasks, seamCycle, seamPlayers, seamNPCs = tasks, cycle, players, npcs
	seamRegions, seamBoat, seamNPCInfo = regions, boat, npcInfo
}

func init() { plugins.Register(Plugin) }

// Plugin is the registered DwarfCannon plugin value.
var Plugin = plugins.Plugin{
	Name:        "DwarfCannon",
	Description: "Dwarf multicannon: setup, cannonballs, turning and firing, decay and repair, Nulodion's replacements, restricted areas and the ornament kit.",
	Members:     true,
	Register: func(api *plugins.Api) {
		plugin.api = api
		plugin.emit = api.EmitCustomEvent
		plugin.register(api)
	},
}

// register wires the units in upstream attach order
// (Setup, Ammo, Decay, Nulodion, Ornament, firing XP).
func (s *shared) register(api *plugins.Api) {
	// Setup
	for _, part := range []string{"Cannon base", "Cannon stand", "Cannon barrels", "Cannon furnace"} {
		for _, loc := range []string{"Cannon base", "Cannon stand", "Cannon barrels"} {
			api.OnItemOnObjectNamed(part, loc, s.resumeAction, nil)
			api.OnItemOnObjectNamed(part+" (or)", loc, s.resumeAction, nil)
		}
	}
	api.OnItemActionNamed("Cannon base",
		map[string]plugins.ItemActionHandler{"Set-up": s.setUpAction}, nil)
	api.OnItemActionNamed("Cannon base (or)",
		map[string]plugins.ItemActionHandler{"Set-up": s.setUpAction}, nil)
	// Ammo
	api.PersistAttribute(loadXAttr)
	api.OnObjectInteractionNamed("Dwarf multicannon",
		map[string]plugins.ObjectInteractionHandler{
			"Fire": s.fireAction, "Empty": s.emptyAction,
			"Load X": s.loadXAction,
		})
	api.OnCustomEvent("settings:setting-clicked", s.loadXSettingClicked)
	// Decay
	api.PersistAttribute(stateAttr)
	api.PersistAttribute(lostAttr)
	api.PersistAttribute(recoveredAttr)
	api.OnObjectInteractionNamed("Dwarf multicannon",
		map[string]plugins.ObjectInteractionHandler{"Pick-up": s.pickUpAction})
	api.OnObjectInteractionNamed("Broken multicannon",
		map[string]plugins.ObjectInteractionHandler{
			"Repair": s.repairAction, "Pick-up": s.pickUpAction,
		})
	for _, name := range []string{"Cannon base", "Cannon stand", "Cannon barrels"} {
		api.OnObjectInteractionNamed(name,
			map[string]plugins.ObjectInteractionHandler{"Pick-up": s.pickUpAction})
	}
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			s.reattach(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			s.detach(event.Player)
		}
	})
	api.RegisterCommand("cannondecay", s.fastForwardDecay,
		game.RightsDeveloper,
		"Break your cannon, or make a broken one disappear")
	// Nulodion
	api.OnNpcDialogueCondition(s.nulodionCondition)
	api.OnCustomEvent("npc-dialogue:action", s.nulodionAction)
	// Ornament
	for _, part := range []string{
		"Cannon base", "Cannon stand", "Cannon barrels", "Cannon furnace",
	} {
		api.OnItemOnItemNamed("Shattered cannon ornament kit", part,
			s.applyKitAction, nil)
	}
	for _, part := range []string{
		"Cannon base (or)", "Cannon stand (or)",
		"Cannon barrels (or)", "Cannon furnace (or)",
	} {
		api.OnItemActionNamed(part,
			map[string]plugins.ItemActionHandler{"Dismantle": s.dismantleAction}, nil)
	}
	// Firing XP
	api.OnCombatHitResolved(s.payExperience)
	s.registerCannonScoreboard249(api)
}

func (s *shared) tasks() *game.TaskManager {
	if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return seamTasks
}

func (s *shared) cycle() int64 {
	if s.api != nil && s.api.Core() != nil {
		if c := s.api.Core().Cycle(); c != 0 {
			return c
		}
	}
	if seamCycle != nil {
		return seamCycle()
	}
	return 0
}

// later runs action ticks ticks from now. With no task
// manager (tests without one) it runs now, the quest
// scheduleLater fallback.
func (s *shared) later(ticks int, action func()) {
	if tm := s.tasks(); tm != nil {
		tm.Schedule(game.NewTask(ticks, func(cycle int64) bool {
			action()
			return true
		}))
		return
	}
	action()
}

func (s *shared) cannonOf(p *game.Player) *cannon {
	if p == nil {
		return nil
	}
	return s.cannons[p.Username]
}

// cannonAt is the cannon whose loc stands at loc's SW
// tile, if any.
func (s *shared) cannonAt(loc game.Location) *cannon {
	for _, c := range s.cannons {
		if c.sw == loc {
			return c
		}
	}
	return nil
}

// packCoord is (z<<28)|(x<<14)|y, as ownedmcannon holds.
func packCoord(loc game.Location) int {
	return (loc.Z << 28) | (loc.X << 14) | loc.Y
}

// caTierRequest is the combat-achievements:tier query.
// Upstream cannon reads `unlocked`; Go packages read
// Claimed+CurrentThresholdMet — accept either answer.
type caTierRequest struct {
	Player              *game.Player
	Tier                string
	Unlocked            bool
	Claimed             bool
	CurrentThresholdMet bool
}

// capacity is the ball capacity: Combat Achievement
// rewards raise it (Medium 35, Hard 45, Elite 60).
func (s *shared) capacity(p *game.Player) int {
	for _, tier := range []struct {
		name  string
		balls int
	}{{"Elite", 60}, {"Hard", 45}, {"Medium", 35}} {
		req := &caTierRequest{Player: p, Tier: tier.name}
		if s.emit != nil {
			s.emit("combat-achievements:tier", req)
		}
		if req.Unlocked || (req.Claimed && req.CurrentThresholdMet) {
			return tier.balls
		}
	}
	return capacityBase
}

// save stores the cannon on its owner so a logout (or a
// lost cannon) keeps track of it.
func (s *shared) save(c *cannon) {
	if c.player == nil {
		return
	}
	c.player.SetAttribute(stateAttr, map[string]any{
		"kind": c.kind.name, "x": c.sw.X, "y": c.sw.Y, "z": c.sw.Z,
		"stage": c.stage, "steel": c.steel, "granite": c.granite,
	})
}

// sendVars sends the vars the client reads for the
// owner's cannon (captured), only what changed.
func (s *shared) sendVars(c *cannon) {
	p := c.player
	if p == nil {
		return
	}
	at := packCoord(c.sw)
	type send struct {
		varp  bool
		id    int
		value int
	}
	values := []send{
		{true, varpOwned, at},
		{true, varpOwnedTemp, at},
		{false, varbitWorld, worldMod128},
		{false, varbitSetup, int(c.setupTime)},
		{true, varpStage, c.stage},
		{true, varpBalls, c.balls()},
	}
	if c.sent == nil {
		c.sent = make(map[string]int)
	}
	for _, v := range values {
		key := "varbit"
		if v.varp {
			key = "varp"
		}
		key += string(rune(v.id)) + "/" + itoa(v.id)
		if prev, ok := c.sent[key]; ok && prev == v.value {
			continue
		}
		c.sent[key] = v.value
		if v.varp {
			p.SendVarp(v.id, v.value)
		} else if snd := senderOf(p); snd != nil {
			snd.SendVarbit(v.id, v.value)
		}
	}
}

// resendVars sends every var again (login reattach).
func (s *shared) resendVars(c *cannon) {
	c.sent = nil
	s.sendVars(c)
	if c.firing && c.player != nil {
		c.player.SendVarp(varpFiring, firingFlag)
	}
}

// clearVars leaves the vars as the capture does on
// pick-up/loss (ownedmcannon keeps the player's tile).
func clearVars(p *game.Player) {
	p.SendVarp(varpOwned, packCoord(p.Location()))
	p.SendVarp(varpOwnedTemp, -1)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(varbitWorld, 0)
		snd.SendVarbit(varbitSetup, 0)
	}
	p.SendVarp(varpBalls, 0)
	p.SendVarp(varpStage, 0)
	p.SendVarp(varpFiring, 0)
}

// viewers are players near the cannon, who see its
// animations.
func (s *shared) viewers(c *cannon) []*game.Player {
	if seamPlayers == nil {
		if c.player != nil {
			return []*game.Player{c.player}
		}
		return nil
	}
	var out []*game.Player
	for _, p := range seamPlayers() {
		if p != nil && p.Location().Z == c.sw.Z &&
			p.Location().IsWithinDistance(c.centre, 15) {
			out = append(out, p)
		}
	}
	return out
}

func areaSound(at game.Location, soundID int) {
	game.PlayAreaSound(game.PlayAreaSoundOptions{
		SoundID: soundID, X: at.X, Y: at.Y, Level: at.Z, Radius: 10,
	})
}

func (s *shared) animate(c *cannon, animationID int) {
	if c.object == nil {
		return
	}
	for _, viewer := range s.viewers(c) {
		if snd := senderOf(viewer); snd != nil {
			snd.SendObjectAnimation(c.object.ID(), c.sw.X, c.sw.Y,
				c.sw.Z, 10, 0, animationID)
		}
	}
}

// objectRegistry is the loc register/deregister seam
// (the hub object manager in production).
type objectRegistry interface {
	Register(obj plugins.GameObject, playerUpdate bool)
	Deregister(obj plugins.GameObject, playerUpdate bool)
}

func (s *shared) objects() objectRegistry {
	if seamObjects != nil {
		return seamObjects
	}
	if s.api != nil {
		return s.api.GetObjectManager()
	}
	return nil
}

// setLoc replaces the cannon's loc (part added, broken,
// repaired).
func (s *shared) setLoc(c *cannon, id int) {
	if mgr := s.objects(); mgr != nil && c.object != nil {
		mgr.Deregister(c.object, true)
	}
	c.object = game.NewGameObject(id, c.sw, 10, 0, nil)
	if mgr := s.objects(); mgr != nil {
		mgr.Register(c.object, true)
	}
}

func (s *shared) removeLoc(c *cannon) {
	if mgr := s.objects(); mgr != nil && c.object != nil {
		mgr.Deregister(c.object, true)
	}
	c.object = nil
}

// forget takes the cannon out of the world (picked up or
// lost); its task stops on its next tick.
func (s *shared) forget(c *cannon) {
	s.removeLoc(c)
	c.gone = true
	delete(s.cannons, c.owner)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [12]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// attrInt reads an attribute number (int in-process,
// float64 after a save round-trip).
func attrInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case float32:
		return int(n)
	}
	return 0
}

// attrMap reads a persisted attribute object.
func attrMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}
