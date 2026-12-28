package sailing

import (
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// resetSeaState clears the sea-combat state between tests
// (the plugin is a package singleton).
func resetSeaState(s *shared) {
	s.seaState.cannons = nil
	s.seaState.gunners = map[cannonKey]*gunner{}
	s.seaState.manned = map[*game.Player]*gunner{}
	s.seaState.fights = map[*game.NPC]*creatureFight{}
	s.seaState.corpses = map[*game.NPC]*corpse{}
	s.seaState.landed = map[*game.NPC]map[*game.Player]int{}
	s.seaState.deathSnap = map[*game.NPC]*deathSnapshot{}
	s.seaState.hpNpcs = map[*game.Boat]*game.NPC{}
	s.seaState.hostileNext = map[int]int64{}
	s.seaState.deckTold = map[*game.Player]int64{}
	s.seaState.lootKey = 185827
	s.seaState.turtleTimers = map[*game.Player]*turtleTimer{}
	s.seaState.turtles = map[*game.NPC]*turtle{}
	s.seaState.turtleTick = 0
}

// seaTestWorld is a test world with a controllable clock.
type seaTestWorld struct {
	s     *shared
	core  *game.Sailing
	clock int64
}

// seaItemDefs is the cache-backed item-definition source
// the containers read (cmd/server installs the real one).
type seaItemDefs struct{ defs *cache.CacheDefinitions }

func (d seaItemDefs) IsStackable(id int) bool {
	obj := d.defs.GetItem(id)
	return obj != nil && obj.Stackability == cache.ObjStackabilityAlways
}
func (seaItemDefs) IsNoted(int) bool          { return false }
func (seaItemDefs) WeightGrams(int) int       { return 0 }
func (seaItemDefs) EquipmentSlot(int) int     { return -1 }
func (seaItemDefs) IsDoubleHanded(int) bool   { return false }
func (seaItemDefs) Requirements(int) []int    { return nil }
func (seaItemDefs) CombatRequirement(int) int { return 0 }
func (seaItemDefs) IsTradeable(int) bool      { return true }
func (seaItemDefs) IsSellable(int) bool       { return true }
func (seaItemDefs) IsDropable(int) bool       { return true }
func (seaItemDefs) UnNote(id int) int         { return id }
func (seaItemDefs) PlaceholderID(int) int     { return -1 }

// seaCollision reads water everywhere: the sea-combat
// tests sail on open water.
type seaCollision struct{}

func (seaCollision) IsWater(game.Location) bool      { return true }
func (seaCollision) GetClipping(int, int, int) int32 { return 0 }

func newSeaTestWorld(t *testing.T) *seaTestWorld {
	t.Helper()
	// newSailingTestWorld's manager has no collision
	// source (IsSailable false everywhere); the sea tests
	// need sailable water, so build the world the same way
	// with one.
	tables, _ := loadRealTables(t)
	plugin.tables = tables
	plugin.members = true
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{MembersWorld: true})
	manager := game.NewBoatManager(seaCollision{})
	core := game.NewSailing(manager, game.Location{X: 3070, Y: 2987, Z: 0})
	core.SetEmit(hub.EmitCustomEvent)
	hub.SetSailing(core)
	RegisterContent(core)
	hub.SetMultiChatboxPrompt(game.NewMultiChatboxPrompt(nil))
	hub.Load()
	plugin.tasks = game.NewTaskManager()
	s := plugin
	resetSeaState(s)
	hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		npc.SetOwner(owner)
		npc.SetHitpoints(100)
		return npc
	})
	world := &seaTestWorld{s: s, core: core, clock: 1000}
	oldCycle := s.cycleFunc
	s.cycleFunc = func() int64 { return world.clock }
	t.Cleanup(func() { s.cycleFunc = oldCycle })
	// Combat reads the same clock, and its hit-resolved
	// hook reaches the hub (cmd/server's wiring, in test
	// form).
	game.SetCombatCycleSource(func() int64 { return world.clock })
	oldResolved := game.Hooks.OnCombatHitResolved
	game.Hooks.OnCombatHitResolved = func(e *game.CombatHitResolvedEvent) {
		if e == nil {
			return
		}
		hub.EmitCombatHitResolved(&plugins.CombatHitResolvedEvent{
			Attacker: e.Attacker, Target: e.Target, Hit: e.Hit,
		})
	}
	t.Cleanup(func() {
		game.SetCombatCycleSource(nil)
		game.Hooks.OnCombatHitResolved = oldResolved
	})
	return world
}

// installSeaMaps installs the seed cache's template
// regions so sailable-tile reads work, as the trials tests
// do.
func installSeaMaps(t *testing.T) {
	t.Helper()
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	t.Cleanup(func() { store.Close() })
	keys, err := cache.LoadKeys(filepath.Join(seedCachePath, "keys.json"))
	if err != nil {
		t.Fatalf("LoadKeys: %v", err)
	}
	maps, err := cache.NewCacheMapsFromStore(store, keys)
	if err != nil {
		t.Fatalf("NewCacheMapsFromStore: %v", err)
	}
	game.SetTemplateRegionSource(&trialRegionSource{maps: maps}, true)
	t.Cleanup(func() { game.SetTemplateRegionSource(nil, false) })
}

// advance moves the clock on and processes the tasks.
func (w *seaTestWorld) advance(ticks int) {
	for i := 0; i < ticks; i++ {
		w.clock++
		w.s.tasks.Process(w.clock)
	}
}

// aboardCannon gives the player a sloop with a cannon
// built and boards it, returning the boat and cannon loc.
func (w *seaTestWorld) aboardCannon(t *testing.T, p *game.Player) (*game.Boat, game.BoatDeckLoc, *cannonStats) {
	t.Helper()
	s := w.s
	if _, ok := w.core.GiveBoat(p, "sloop", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	owned := w.core.ActiveBoat(p)
	// Build a cannon on the first hotspot allowing one.
	built := false
	for _, spot := range s.tables.hotspotsOf(owned.Type) {
		for _, allowed := range spot.Allowed {
			locID, ok := colIntAt(s.tables.dbRow(allowed), facilityLocCol, 0)
			if ok && s.cannonAt(locID) != nil {
				s.tables.setFacility(owned, spot.ID, allowed)
				built = true
				break
			}
		}
		if built {
			break
		}
	}
	if !built {
		t.Fatal("no hotspot allows a cannon")
	}
	if refusal := w.core.Board(p, "the_pandemonium", nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	boat := w.core.InstanceAboard(p)
	for hotspot := range s.tables.hotspotsOf(owned.Type) {
		if loc, stats, ok := s.cannonOn(boat, hotspot); ok {
			return boat, loc, stats
		}
	}
	t.Fatal("cannon not on the boarded sloop")
	return nil, game.BoatDeckLoc{}, nil
}

func TestCannonStatsFromCache(t *testing.T) {
	w := newSeaTestWorld(t)
	cannons := w.s.cannonsByLoc()
	if len(cannons) == 0 {
		t.Fatal("no cannons resolved from the cache DB")
	}
	for locID, stats := range cannons {
		if stats.loc != locID || stats.attackRate <= 0 || stats.maxTier < 1 {
			t.Fatalf("cannon %d stats = %+v", locID, stats)
		}
	}
	// Every cannonball tier up to the best cannon's max
	// tier exists in the data.
	best := 0
	for _, stats := range cannons {
		best = max(best, stats.maxTier)
	}
	if ball := w.s.ballByType(best); ball == nil {
		t.Fatalf("no cannonball of the best tier %d", best)
	}
}

func TestCannonFireAtStaticShip(t *testing.T) {
	w := newSeaTestWorld(t)
	s := w.s
	p, session := newSailingTestPlayer("gunner")
	setSailingLevel(p, 99)
	p.Skills().SetMaxLevels(game.SkillRanged, 99, false)
	p.Skills().SetCurrentLevel(game.SkillRanged, 99, false)
	boat, loc, stats := w.aboardCannon(t, p)
	owned := w.core.ActiveBoat(p)

	// A hostile pirate ship ten tiles east of the boat.
	fineX := (boat.TileX() + 10) * 128
	fineY := boat.TileY() * 128
	ship := s.spawnStaticShip("red_reef_pirate_1", p, false, nil, &fineX, &fineY, 0, 0)
	if ship == nil {
		t.Fatal("pirate ship did not spawn")
	}
	if !ship.definition.Hostile {
		t.Fatal("pirate ship is not hostile")
	}

	s.manCannon(p, boat, owned, loc, stats)
	g := s.mannedBy(p)
	if g == nil {
		t.Fatal("cannon not manned")
	}
	if session.varbits[varbitFacilityLockedIn] != lockedInCannon {
		t.Fatalf("locked-in varbit = %d", session.varbits[varbitFacilityLockedIn])
	}
	if session.varps[varpCombatFacilityInUse] != loc.ID {
		t.Fatalf("facility-in-use varp = %d, want %d", session.varps[varpCombatFacilityInUse], loc.ID)
	}

	// Ammunition in the inventory, a hit at near-max damage.
	ball := s.ballByType(1)
	p.Inventory().AddItem(game.NewItem(ball.Item, 5))
	stubSeaRandom(t, 0.0, 0.99)
	before := ship.hitpoints
	sailingBefore := sailingXP(p)
	rangedBefore := p.Skills().Experience(game.SkillRanged)
	damage, fired := s.fireCannon(g, nil, ship, func(d int) { s.shipHit(p, g, ship, d) })
	if !fired || damage <= 0 {
		t.Fatalf("shot did not fire: damage %d fired %v", damage, fired)
	}
	if got := p.Inventory().GetAmount(ball.Item); got != 4 {
		t.Fatalf("cannonballs left = %d, want 4", got)
	}
	// Ship shots give no XP (Cannon.SeaCombat.js rewardXp
	// runs for creature targets only).
	if got := sailingXP(p) - sailingBefore; got != 0 {
		t.Fatalf("Sailing XP gained = %d, want 0", got)
	}
	if got := p.Skills().Experience(game.SkillRanged) - rangedBefore; got != 0 {
		t.Fatalf("Ranged XP gained = %d, want 0", got)
	}
	// The hit lands after its flight.
	w.advance(4)
	if ship.hitpoints >= before {
		t.Fatalf("ship HP = %d, want below %d", ship.hitpoints, before)
	}
	if ship.hitpoints != before-damage {
		t.Fatalf("ship HP = %d, want %d", ship.hitpoints, before-damage)
	}

	// Sink it: the ship is disposed.
	s.shipHit(p, g, ship, 100000)
	if s.staticShip(ship.boat.EntityIndex) != nil {
		t.Fatal("sunk ship still registered")
	}

	// Disengage restores the combat tab.
	s.disengageCannon(p, true)
	if s.mannedBy(p) != nil {
		t.Fatal("still manning after disengage")
	}
	if session.varps[varpCombatFacilityInUse] != -1 {
		t.Fatalf("facility-in-use after disengage = %d", session.varps[varpCombatFacilityInUse])
	}
}

// fakeCreatureDef is an NPC combat definition for tests.
type fakeCreatureDef struct {
	size, hp, maxHit, speed int
	aggressive              bool
	attackType              definition.CombatType
	stats                   []int
}

func (d fakeCreatureDef) Size() int                         { return d.size }
func (d fakeCreatureDef) IsAggressive() bool                { return d.aggressive }
func (d fakeCreatureDef) BuildsAggressionTolerance() bool   { return true }
func (d fakeCreatureDef) CombatFollowDistance() int         { return 7 }
func (d fakeCreatureDef) AggressionRange(float64) int       { return 3 }
func (d fakeCreatureDef) HuntRange() int                    { return 3 }
func (d fakeCreatureDef) CombatLevel() int                  { return 50 }
func (d fakeCreatureDef) Hitpoints() int                    { return d.hp }
func (d fakeCreatureDef) Respawn() int                      { return 25 }
func (d fakeCreatureDef) AttackType() definition.CombatType { return d.attackType }
func (d fakeCreatureDef) MaxHit() int                       { return d.maxHit }
func (d fakeCreatureDef) AttackSpeed() int                  { return d.speed }
func (d fakeCreatureDef) AttackAnim() int                   { return 13233 }
func (d fakeCreatureDef) DefenceAnim() int                  { return -1 }
func (d fakeCreatureDef) DeathAnim() int                    { return -1 }
func (d fakeCreatureDef) DeathTicks() int                   { return 5 }
func (d fakeCreatureDef) Stats() []int                      { return d.stats }
func (d fakeCreatureDef) ProjectileID() int                 { return -1 }
func (d fakeCreatureDef) RangedDefenceBonus(string) int     { return 0 }
func (d fakeCreatureDef) IsAttackable() bool                { return true }
func (d fakeCreatureDef) DoesRetreat() bool                 { return false }
func (d fakeCreatureDef) DoesFightBack() bool               { return true }
func (d fakeCreatureDef) IsPoisonous() bool                 { return false }
func (d fakeCreatureDef) IsVenomous() bool                  { return false }
func (d fakeCreatureDef) IsPoisonImmune() bool              { return false }
func (d fakeCreatureDef) IsVenomImmune() bool               { return false }
func (d fakeCreatureDef) FreezeResistance() int             { return 0 }
func (d fakeCreatureDef) IsDemon() bool                     { return false }

func TestCreatureFightDeathAndHarvest(t *testing.T) {
	w := newSeaTestWorld(t)
	s := w.s
	p, session := newSailingTestPlayer("hunter")
	p.SetItemDefinitions(seaItemDefs{defs: s.tables.defs})
	setSailingLevel(p, 99)
	p.Skills().SetMaxLevels(game.SkillRanged, 99, false)
	p.Skills().SetCurrentLevel(game.SkillRanged, 99, false)
	boat, loc, stats := w.aboardCannon(t, p)
	owned := w.core.ActiveBoat(p)

	// An osprey off the cannon's side, in reach.
	installSeaMaps(t)
	g := &gunner{boat: boat, owned: owned, hotspot: s.tables.hotspotAt(owned, loc.X, loc.Y), loc: loc, stats: stats, captain: p, actor: &p.Mobile}
	from := cannonTile(g)
	creature := s.creatureByNPCID(15222)
	var npc *game.NPC
search:
	for dist := 1; dist <= 6; dist++ {
		for _, step := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			candidate := game.NewNPC(15222, game.Location{X: from.X + step[0]*dist, Y: from.Y + step[1]*dist, Z: 0})
			if s.cannonInReach(g, candidate) && s.distanceToBoat(candidate, boat) <= creature.Reach {
				npc = candidate
				break search
			}
		}
	}
	if npc == nil {
		t.Fatal("no in-reach tile for the osprey")
	}
	npc.SetRegistered(true)
	npc.SetDefinition(fakeCreatureDef{size: 1, hp: 30, maxHit: 8, speed: 4, attackType: definition.CombatTypeRanged, stats: []int{50, 1, 20, 50, 1}})
	npc.SetHitpoints(30)

	// Engage: the creature fights the boat and lands a hit.
	s.engageCreature(npc, p)
	if s.seaState.fights[npc] == nil {
		t.Fatal("creature did not engage")
	}
	stubSeaRandom(t, 0.0, 0.99) // hit, near-max damage
	damageBefore := owned.Damage
	w.clock += 2
	s.creatureTick()
	w.advance(2) // the hit lands a tick later
	if owned.Damage <= damageBefore {
		t.Fatalf("boat took no damage: %v", owned.Damage)
	}
	if session.varbits[varbitSidepanelBoatHP] >= s.boatMaxHitpoints(owned) {
		t.Fatal("boat HP varbit did not drop")
	}

	// The cannon kills it: XP on the shot, then death.
	stubSeaRandom(t, 0.0, 0.99)
	p.GetCombat() // bind the combat identity (the world does this live)
	s.manCannon(p, boat, owned, loc, stats)
	g = s.mannedBy(p)
	ball := s.ballByType(1)
	p.Inventory().AddItem(game.NewItem(ball.Item, 3))
	sailingBefore := sailingXP(p)
	damage, fired := s.fireCannon(g, npc, nil, nil)
	if !fired || damage <= 0 {
		t.Fatalf("cannon shot: damage %d fired %v", damage, fired)
	}
	if got := sailingXP(p) - sailingBefore; got != damage {
		t.Fatalf("Sailing XP = %d, want %d", got, damage)
	}
	npc.SetHitpoints(1)
	// Drive the queued hit: it lands and the resolved hook
	// records the landed damage.
	w.advance(3)
	npc.GetCombat().ProcessHitQueue(w.clock)
	if landed := s.seaState.landed[npc][p]; landed <= 0 {
		t.Fatalf("landed damage = %d", landed)
	}

	// Death: the corpse stands for two minutes.
	s.lootBeforeDeath(&plugins.NpcBeforeDeathEvent{NPC: npc})
	remains := &plugins.NpcDeathRemains{}
	s.lootDeath(&plugins.NpcDeathEvent{
		Killer: p, Damagers: []*game.Player{p}, NPC: npc, NpcID: 15222, Remains: remains,
	})
	c := s.seaState.corpses[npc]
	if c == nil {
		t.Fatal("no corpse after death")
	}
	if remains.Ticks != corpseTicks || remains.RespawnTicks != corpseTicks+25 {
		t.Fatalf("remains = %+v", remains)
	}
	if npc.ContentID() != c.creature.Dead || npc.Hitpoints != 1 {
		t.Fatalf("corpse form = %d hp %d", npc.ContentID(), npc.Hitpoints)
	}
	if c.damageShare <= 0 || c.damageShare > 1 {
		t.Fatalf("damage share = %v", c.damageShare)
	}

	// Harvest beside the hull: the loot flies in.
	oldEmit := s.emit
	s.emit = func(name string, payload any) {
		if name == "npc-drops:roll-table" {
			if request, ok := payload.(*rollTableRequest); ok {
				request.Answered = true
				request.Drops = []npcdrops.Drop{{ItemID: 995, Amount: 100}}
			}
			return
		}
		oldEmit(name, payload)
	}
	t.Cleanup(func() { s.emit = oldEmit })
	coinsBefore := p.Inventory().GetAmount(995)
	if !s.harvest(&plugins.NpcInteractionEvent{Player: p, NPC: npc}) {
		t.Fatal("harvest not handled")
	}
	w.advance(netLootTicks + 3)
	if got := p.Inventory().GetAmount(995) - coinsBefore; got != 100 {
		t.Fatalf("harvested coins = %d, want 100", got)
	}
	if s.seaState.corpses[npc] != nil {
		t.Fatal("corpse survived the harvest")
	}
	lootScript := false
	for _, script := range session.scripts {
		if script == scriptLootFly {
			lootScript = true
		}
	}
	if !lootScript {
		t.Fatal("loot fly script not sent")
	}
}

func TestDamagePlayerBoatEscape(t *testing.T) {
	w := newSeaTestWorld(t)
	s := w.s
	p, session := newSailingTestPlayer("sinker")
	if _, ok := w.core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	if refusal := w.core.Board(p, "the_pandemonium", nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	owned := w.core.ActiveBoat(p)
	npc := game.NewNPC(15222, p.Location())
	hp, ok := s.damagePlayerBoat(p, 100000, nil, nil, npc)
	if !ok || hp != 0 {
		t.Fatalf("damagePlayerBoat = %v %v", hp, ok)
	}
	if session.varbits[varbitSidepanelBoatHP] != 0 {
		t.Fatalf("HP varbit = %d", session.varbits[varbitSidepanelBoatHP])
	}
	if w.core.InstanceAboard(p) != nil {
		t.Fatal("player still aboard after sinking")
	}
	if owned.Damage != float64(s.boatMaxHitpoints(owned)) {
		t.Fatalf("damage = %v", owned.Damage)
	}
}

func TestRepairKit(t *testing.T) {
	w := newSeaTestWorld(t)
	s := w.s
	p, _ := newSailingTestPlayer("repairer")
	if _, ok := w.core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	if refusal := w.core.Board(p, "the_pandemonium", nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	owned := w.core.ActiveBoat(p)
	s.damageBoat(p, owned, 20, w.core.InstanceAboard(p))
	p.Inventory().AddItem(game.NewItem(31964, 2)) // Repair kit: 5 HP
	if !s.applyRepairKit(&plugins.PluginItemActionEvent{Player: p, ItemID: 31964}) {
		t.Fatal("repair not handled")
	}
	if owned.Damage != 15 {
		t.Fatalf("damage after kit = %v, want 15", owned.Damage)
	}
	if got := p.Inventory().GetAmount(31964); got != 1 {
		t.Fatalf("kits left = %d, want 1", got)
	}
	// The food delay blocks the next kit.
	if !s.applyRepairKit(&plugins.PluginItemActionEvent{Player: p, ItemID: 31964}) {
		t.Fatal("second repair not handled")
	}
	if owned.Damage != 15 {
		t.Fatalf("second kit healed during the food delay: %v", owned.Damage)
	}
}

func TestClueTurtle(t *testing.T) {
	// Countdown: failures raise the chance; the sixth roll
	// always spawns.
	timer := &turtleTimer{ticks: 1}
	random := func() float64 { return 0.99 }
	for want := 1; want <= 5; want++ {
		if turtleCountDown(timer, encounterTicks, random) {
			t.Fatalf("spawned early at failure %d", want)
		}
		timer.ticks = 1
	}
	if !turtleCountDown(timer, encounterTicks, random) {
		t.Fatal("sixth roll did not spawn")
	}
	if timer.failures != 0 || timer.ticks != encounterTicks {
		t.Fatalf("timer after spawn = %+v", timer)
	}
	// Tiers by level.
	if got := rollTurtleTier(4, func() float64 { return 0 }); got != "" {
		t.Fatalf("level 4 tier = %q", got)
	}
	if got := rollTurtleTier(5, func() float64 { return 0.5 }); got != "easy" {
		t.Fatalf("level 5 tier = %q", got)
	}
	if got := rollTurtleTier(70, func() float64 { return 0.99 }); got != "elite" {
		t.Fatalf("level 70 high roll = %q", got)
	}
	if got := rollEncounter(func() float64 { return 0.5 }); got != "strong_winds" {
		t.Fatalf("encounter = %q", got)
	}

	w := newSeaTestWorld(t)
	s := w.s
	installSeaMaps(t)

	p, _ := newSailingTestPlayer("turtler")
	setSailingLevel(p, 99)
	if _, ok := w.core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	if refusal := w.core.Board(p, "the_pandemonium", nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	boat := w.core.InstanceAboard(p)
	// Sail into open water: find a sailable berth with
	// sailable water 25 tiles north (bow north).
	boat.Angle = 1024
	manager := s.boatManager()
	baseX, baseY := boat.TileX(), boat.TileY()
	placed := false
	for dy := -120; dy <= 120 && !placed; dy += 2 {
		for dx := -120; dx <= 120 && !placed; dx += 2 {
			x, y := baseX+dx, baseY+dy
			if manager.IsSailable(x, y, 0) && manager.IsSailable(x, y+25, 0) {
				trialPlaceBoatAt(boat, x, y)
				if _, ok := s.turtleSpawnTile(boat); ok {
					placed = true
				}
			}
		}
	}
	if !placed {
		t.Skip("no open water near the dock")
	}
	stubSeaRandom(t, 0.5)
	npc := s.spawnTurtle(p, boat)
	if npc == nil {
		t.Fatal("turtle did not spawn in open water")
	}
	turtleState := s.seaState.turtles[npc]
	if turtleState == nil || turtleState.owner != p {
		t.Fatal("turtle not tracked")
	}
	xpBefore := sailingXP(p)
	s.arriveTurtle(p, npc, turtleState)
	if !turtleState.retrieving {
		t.Fatal("retrieve did not start")
	}
	w.advance(swimSteps + 3)
	// The cache carries two medium-scroll ids; count by
	// name.
	scrolls := 0
	for _, item := range p.Inventory().Items() {
		if item.IsValid() && strings.HasPrefix(s.tables.defs.GetItem(item.ID()).Name, "Clue scroll") {
			scrolls += item.Amount()
		}
	}
	if scrolls != 1 {
		t.Fatalf("clue scrolls = %d, want 1", scrolls)
	}
	if got := sailingXP(p) - xpBefore; got != turtleXP {
		t.Fatalf("turtle XP = %d, want %d", got, turtleXP)
	}
	if s.seaState.turtles[npc] != nil {
		t.Fatal("turtle survived its reward")
	}
}
