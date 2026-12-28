// Package kingblackdragon is the Go port of
// bosses/KingBlackDragon.plugin.js (Phase 114; entrance
// reworked Phase 150 to upstream's spider-room route):
// the Lava Maze ladder down to the poison spider room,
// its lever into the lair and the lair lever back beside
// it, and the fight — melee bite plus four breaths
// (fiery, ice, poison, shock) resolved against KBD's own
// dragonfire table, higher than the chromatic dragons'.
//
// The NPC ids (KING_BLACK_DRAGON, _2, _3 in TS) resolve
// from the cache display name, the dragons precedent:
// LoadFromCache collects every id named "King Black
// Dragon"; cmd/server installs the tables before hub
// Load. Without tables the combat provider stays
// unregistered; the ladder and lever still wire.
//
// Residuals (fail-closed / named): the league echo-orb
// entry prompt ("echo-boss:entry") has no Go consumer, so
// entry always proceeds (the hespori precedent); the
// Combat Achievements KBD tasks are a separate unported
// entry.
package kingblackdragon

import (
	"math/rand/v2"
	"sort"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Object ids and destinations (upstream
// KingBlackDragon.plugin.js): the Lava Maze ladder
// (3017, 3849) leads down to the poison spider room,
// whose lever (3067, 10253) teleports into the lair; the
// lair's lever (2271, 4680) teleports back beside the
// spider room's lever, and that room's ladder climbs
// back up to the Lava Maze.
const (
	ladderDownObjectID    = 18987 // wildymirrorladdertop1
	ladderUpObjectID      = 18988 // wildymirrorladder1
	entranceLeverObjectID = 1816  // dragonkinginlever
	lairLeverObjectID     = 1817  // dragonkingoutlever
)

var (
	lairLocation            = game.Location{X: 2271, Y: 4680, Z: 0}
	spiderRoomLadderLanding = game.Location{X: 3069, Y: 10255, Z: 0}
	spiderRoomLeverLanding  = game.Location{X: 3067, Y: 10254, Z: 0}
	lavaMazeLadderLanding   = game.Location{X: 3016, Y: 3849, Z: 0}
)

// The entrance lever's lines, both spam; the lair lever's
// pull line is every captured lever's, with no line on
// its landing.
const (
	pullMessage     = "You pull the lever..."
	intoLairMessage = "... and teleport into the Dragon's lair."
)

// Breath kinds (Breath, KingBlackDragon.plugin.js:10-15).
const (
	breathDragon = 0
	breathIce    = 1
	breathPoison = 2
	breathShock  = 3
)

// breathTable is one row set of the Wiki dragonfire
// table: maximum breath damage by the protection the
// player has.
type breathTable struct {
	unprotected, shield, prayer, shieldPrayer   int
	antifire, superAntifire                     int
	shieldAntifire, shieldSuperAntifire         int
	prayerAntifire, prayerSuperAntifire         int
	shieldPrayerAntifire, shieldPrayerSuperAnti int
}

// FIERY_BREATH_MAX / SPECIAL_BREATH_MAX
// (KingBlackDragon.plugin.js:22-49).
var (
	fieryBreathMax = breathTable{
		unprotected: 65, shield: 15, prayer: 20, shieldPrayer: 15,
		antifire: 50, superAntifire: 0,
		shieldAntifire: 0, shieldSuperAntifire: 0,
		prayerAntifire: 5, prayerSuperAntifire: 0,
		shieldPrayerAntifire: 0, shieldPrayerSuperAnti: 0,
	}
	specialBreathMax = breathTable{
		unprotected: 50, shield: 10, prayer: 15, shieldPrayer: 10,
		antifire: 50, superAntifire: 50,
		shieldAntifire: 10, shieldSuperAntifire: 10,
		prayerAntifire: 15, prayerSuperAntifire: 15,
		shieldPrayerAntifire: 10, shieldPrayerSuperAnti: 10,
	}
)

// Wiki: shock drains two levels from every stat, poison
// starts at 8 (severity = hit x 5), ice freezes 10
// ticks. A special breath's effect lands 1/2 unprotected,
// 1/8 with a shield and/or Protect from Magic
// (KingBlackDragon.plugin.js:51-58).
const (
	shockDrain                   = 2
	poisonSeverity               = 40
	iceFreezeTicks               = 10
	effectDenominatorProtected   = 7
	effectDenominatorUnprotected = 1
)

// The breath lines (KingBlackDragon.plugin.js:60-64).
// The shield/prayer/antifire lines are dragonfire's; the
// burn line is FullBurnMessage there too.
const spamChatType = 105 // ChatType.SPAM

// breathMax is breathMax: the table cell for the
// player's shield/prayer/antifire-tier combination.
func breathMax(special bool, shield, prayer bool, tier int) int {
	superAntifire := tier >= dragonfire.TierSuperAntifire
	antifire := tier >= dragonfire.TierAntifire
	table := fieryBreathMax
	if special {
		table = specialBreathMax
	}
	switch {
	case shield && prayer && superAntifire:
		return table.shieldPrayerSuperAnti
	case shield && prayer && antifire:
		return table.shieldPrayerAntifire
	case shield && superAntifire:
		return table.shieldSuperAntifire
	case shield && antifire:
		return table.shieldAntifire
	case prayer && superAntifire:
		return table.prayerSuperAntifire
	case prayer && antifire:
		return table.prayerAntifire
	case shield && prayer:
		return table.shieldPrayer
	case shield:
		return table.shield
	case prayer:
		return table.prayer
	case superAntifire:
		return table.superAntifire
	case antifire:
		return table.antifire
	default:
		return table.unprotected
	}
}

// sendBreathMessages is sendBreathMessages: super
// antifire says its line alone; otherwise shield, else
// prayer, else the burn, plus the antifire line when a
// potion is active. Layer lines ride the spam filter.
func sendBreathMessages(player *game.Player, shield, prayer bool, tier int) {
	if tier >= dragonfire.TierSuperAntifire {
		player.SendTypedMessage(spamChatType, dragonfire.SuperAntifireMessage, "")
		return
	}
	switch {
	case shield:
		player.SendTypedMessage(spamChatType, dragonfire.ShieldMessage, "")
	case prayer:
		player.SendTypedMessage(spamChatType, dragonfire.PrayerMessage, "")
	default:
		player.SendMessage(dragonfire.FullBurnMessage)
	}
	if tier >= dragonfire.TierAntifire {
		player.SendTypedMessage(spamChatType, dragonfire.AntifireMessage, "")
	}
}

// drainAllStats is drainAllStats: every stat except
// Hitpoints loses two levels, floored at 1.
func drainAllStats(player *game.Player) {
	skills := player.Skills()
	for skill := 0; skill < game.SkillCount; skill++ {
		if skill == game.SkillHitpoints {
			continue
		}
		skills.DecreaseCurrentLevel(skill, shockDrain, 1)
	}
}

// Tables is the resolved KBD NPC id set. cmd/server
// installs it before hub Load; without it the combat
// provider is not registered.
type Tables struct {
	NPCIDs []int
}

// LoadFromCache resolves the KBD ids from the cache NPC
// display names: TS registers KING_BLACK_DRAGON, _2 and
// _3 — the first three ids named "King Black Dragon" in
// ascending order (239, 2642, 6502 on the rev-242 cache;
// a fourth, 12440 = _4, is deliberately not registered
// upstream and stays unregistered here).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	tables := &Tables{}
	if defs == nil {
		return tables, nil
	}
	count := defs.GetCounts().NPCs
	for id := 0; id < count && len(tables.NPCIDs) < 3; id++ {
		npc := defs.GetNpc(id)
		if npc != nil && npc.Name == "King Black Dragon" {
			tables.NPCIDs = append(tables.NPCIDs, id)
		}
	}
	sort.Ints(tables.NPCIDs)
	return tables, nil
}

// EchoEntryEvent is the "echo-boss:entry" payload: a
// league character carrying the echo orb is asked first;
// a consumer sets Handled (and drives Enter itself) to
// intercept. No Go consumer exists yet.
type EchoEntryEvent struct {
	Player  *game.Player
	Boss    string
	Enter   func()
	Handled bool
}

// state is the plugin's shared runtime state.
type state struct {
	tables *Tables
	emit   func(name string, payload any)
	rand   func() float64
	// teleportFn overrides the lever teleport in tests.
	teleportFn func(player *game.Player, destination game.Location, onArrival func())
}

var shared = &state{rand: rand.Float64}

// Plugin is the registered KingBlackDragon plugin value.
var Plugin = shared.plugin()

func init() {
	plugins.Register(Plugin)
}

// SetTables installs the NPC id tables. cmd/server calls
// it before hub Load.
func SetTables(tables *Tables) {
	shared.tables = tables
}

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "KingBlackDragon",
		Description: "The King Black Dragon: the Lava Maze ladder to the spider room, its lever into the lair and the lair lever back, and the fight with dragonfire checked against antifire protection.",
		Members:     true,
		Register:    s.register,
	}
}

// register wires the combat-method provider and the four
// object clicks (KingBlackDragon.plugin.js register).
func (s *state) register(api *plugins.Api) {
	if api == nil {
		return
	}
	s.emit = api.EmitCustomEvent
	dragonfire.Init(api)
	if s.tables != nil && len(s.tables.NPCIDs) > 0 {
		api.RegisterNpcCombatMethodProvider(s.tables.NPCIDs, func(npc *game.NPC) any {
			return s.newMethod()
		}, false)
	}
	api.OnObjectFirstClick([]int{ladderDownObjectID}, s.climbDownToSpiderRoom)
	api.OnObjectFirstClick([]int{ladderUpObjectID}, s.climbUpToLavaMaze)
	api.OnObjectFirstClick([]int{entranceLeverObjectID}, s.pullEntranceLever)
	api.OnObjectFirstClick([]int{lairLeverObjectID}, s.pullLairLever)
}

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// climbDownToSpiderRoom is climbDownToSpiderRoom: the
// Lava Maze ladder down to the spider room, not into the
// lair.
func (s *state) climbDownToSpiderRoom(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	destination := spiderRoomLadderLanding
	s.emitEvent("ladders:climbDown", &ladders.ClimbEvent{
		Player:      event.Player,
		Destination: &destination,
	})
	return true
}

// climbUpToLavaMaze is climbUpToLavaMaze: the spider
// room's ladder back up to the Lava Maze.
func (s *state) climbUpToLavaMaze(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	destination := lavaMazeLadderLanding
	s.emitEvent("ladders:climbUp", &ladders.ClimbEvent{
		Player:      event.Player,
		Destination: &destination,
	})
	return true
}

// pullEntranceLever is pullEntranceLever: the spider
// room's lever into the lair; a league character carrying
// the echo orb is asked first ("echo-boss:entry").
func (s *state) pullEntranceLever(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	entry := &EchoEntryEvent{
		Player: player,
		Boss:   "king-black-dragon",
		Enter:  func() { s.teleportIntoLair(player) },
	}
	s.emitEvent("echo-boss:entry", entry)
	if !entry.Handled {
		entry.Enter()
	}
	return true
}

// leverTeleport is upstream's lever:teleport for these
// levers: the pull line, then the teleport. Go has no
// lever:teleport consumer; game.Teleport with the lever
// type is the runecrafting precedent.
func (s *state) leverTeleport(player *game.Player, destination game.Location, landed string, onArrival func()) {
	player.SendTypedMessage(spamChatType, pullMessage, "")
	arrive := func() {
		if landed != "" {
			player.SendTypedMessage(spamChatType, landed, "")
		}
		if onArrival != nil {
			onArrival()
		}
	}
	if s.teleportFn != nil {
		s.teleportFn(player, destination, arrive)
		return
	}
	game.Teleport(player, destination, game.TeleportTypeLever, arrive, nil)
}

// teleportIntoLair is teleportIntoLair: into the lair,
// with the Wilderness diary task once the teleport lands.
func (s *state) teleportIntoLair(player *game.Player) {
	s.leverTeleport(player, lairLocation, intoLairMessage, func() {
		s.emitEvent("diary:task", map[string]any{
			"player": player,
			"diary":  "wilderness",
			"task":   "enter-the-king-black-dragon-s-lair",
		})
	})
}

// pullLairLever is pullLairLever: the lair's lever, back
// out beside the spider room's lever.
func (s *state) pullLairLever(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.leverTeleport(event.Player, spiderRoomLeverLanding, "", nil)
	return true
}

// randomInclusive is Misc.randomInclusive(0, max).
func (s *state) randomInclusive(max int) int {
	if max <= 0 {
		return 0
	}
	roll := int(s.rand() * float64(max+1))
	if roll > max {
		roll = max
	}
	return roll
}

// kbdMethod is KingBlackDragonCombatMethod: the selected
// attack and breath are per-instance state (one method
// per NPC), starting on dragon breath.
type kbdMethod struct {
	game.BaseCombatMethod
	state      *state
	attackType game.CombatType
	breath     int
}

func (s *state) newMethod() *kbdMethod {
	return &kbdMethod{
		state:      s,
		attackType: game.CombatTypeMagic,
		breath:     breathDragon,
	}
}

// Type is the selected attack's combat type.
func (m *kbdMethod) Type() game.CombatType { return m.attackType }

// AttackDistance is 8: the breath reaches across the
// lair (and melee is only picked adjacent).
func (m *kbdMethod) AttackDistance(*game.Mobile) int { return 8 }

// breathProjectile is the breath's projectile id.
func breathProjectile(breath int) int {
	switch breath {
	case breathIce:
		return 396
	case breathPoison:
		return 394
	case breathShock:
		return 395
	default:
		return 393
	}
}

// Start plays the attack's opening: the breath animation
// and projectile (head 43 to chest 31), or the melee
// bite.
func (m *kbdMethod) Start(attacker, target *game.Mobile) {
	if attacker == nil {
		return
	}
	if m.attackType == game.CombatTypeMagic {
		attacker.PerformAnimation(84, 0)
		if source := attacker.AsNPC(); source != nil {
			if victim := target.AsPlayer(); victim != nil {
				game.CreateProjectile(source, victim, breathProjectile(m.breath), 40,
					game.ArrivalCycles(attacker, target, 40, 10), 43, 31).SendProjectile()
			}
		}
		return
	}
	attacker.PerformAnimation(91, 0)
}

// Hits rolls the attack: a plain melee hit, or the
// breath — no accuracy roll, protection bypassed (the
// breath's own table replaces the generic magic roll),
// landing when the projectile does. Breath against an
// NPC rolls the unprotected max.
func (m *kbdMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if m.attackType != game.CombatTypeMagic {
		return []*game.PendingHit{game.NewPendingHit(attacker, target, m, 1)}
	}
	s := m.state
	special := m.breath != breathDragon
	noAccuracy := false
	hit := game.NewPendingHitConfig(attacker, target, m, game.PendingHitConfig{
		Delay:        game.ArrivalTicks(attacker, target, 40, 10),
		RollAccuracy: &noAccuracy,
	})
	hit.MarkProtectionBypassed()
	player := target.AsPlayer()
	if player == nil {
		max := fieryBreathMax.unprotected
		if special {
			max = specialBreathMax.unprotected
		}
		hit.SetTotalDamage(s.randomInclusive(max))
		return []*game.PendingHit{hit}
	}
	shield := dragonfire.HasDragonProtectionGear(player)
	prayer := game.PrayerActive(target, game.PrayerProtectFromMagic)
	tier := dragonfire.Tier(player)
	damage := s.randomInclusive(breathMax(special, shield, prayer, tier))
	hit.SetTotalDamage(damage)
	sendBreathMessages(player, shield, prayer, tier)
	// Each adult dragon's dragonfire attack charges a
	// worn dragonfire shield.
	dragonfire.SendMessages(player, dragonfire.EmitBreath(attacker, player, nil))

	if special && damage > 0 {
		denominator := effectDenominatorUnprotected
		if shield || prayer {
			denominator = effectDenominatorProtected
		}
		if s.randomInclusive(denominator) == 0 {
			switch m.breath {
			case breathIce:
				game.FreezeTicks(target, iceFreezeTicks, nil, attacker, "")
			case breathPoison:
				game.PoisonEntity(target, poisonSeverity, 1)
			case breathShock:
				drainAllStats(player)
			}
		}
	}
	return []*game.PendingHit{hit}
}

// Finished picks the next attack: adjacent (footprint
// distance, not the south-west corner) one roll in three
// is magic, else melee; distant is always magic. A magic
// pick is 50% fiery breath, else the three special
// breaths equally often.
func (m *kbdMethod) Finished(attacker, target *game.Mobile) {
	s := m.state
	if calculateDistance(attacker, target) <= 1 {
		if s.randomInclusive(2) == 0 {
			m.attackType = game.CombatTypeMagic
		} else {
			m.attackType = game.CombatTypeMelee
		}
	} else {
		m.attackType = game.CombatTypeMagic
	}
	if m.attackType == game.CombatTypeMagic {
		if s.randomInclusive(1) == 0 {
			m.breath = breathDragon
		} else {
			m.breath = []int{breathIce, breathPoison, breathShock}[s.randomInclusive(2)]
		}
	}
}

// calculateDistance is Mobile.calculateDistance: the
// Chebyshev gap between the two footprints (the dragons
// precedent).
func calculateDistance(a, b *game.Mobile) int {
	if a == nil || b == nil {
		return 99
	}
	from, to := a.Location(), b.Location()
	if from.Z != to.Z {
		return 99
	}
	size := func(mobile *game.Mobile) int {
		if npc := mobile.AsNPC(); npc != nil && npc.Size() > 0 {
			return npc.Size()
		}
		return 1
	}
	aSize, bSize := size(a), size(b)
	dx := max(to.X-(from.X+aSize-1), from.X-(to.X+bSize-1), 0)
	dy := max(to.Y-(from.Y+aSize-1), from.Y-(to.Y+bSize-1), 0)
	return max(dx, dy)
}
