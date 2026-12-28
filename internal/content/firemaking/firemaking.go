// Firemaking: lighting logs (inventory + ground), fire
// lifetimes, tinderbox / bow / firelighter / mining-helmet
// use, Forester campfire tending, Pyromancer outfit XP, and
// the firemaking:log-xp / firemaking:xp-multiplier answerers
// (Firemaking.plugin.js + firemaking/Logs.Firemaking.js,
// 1,206 lines, upstream commit bfd81e3).
//
// THE LOOP SHAPE: the prayer precedent — a per-player
// sessions map plus ONE global 1-tick TaskManager task
// (ensureTask / processTick). The task advances every active
// lighting attempt and every live fire: a lighting session
// rolls first at +3 ticks, a hit catches 1 tick later, and
// attempts repeat every 4 ticks; a tend session adds one log
// every 9 ticks. Fires burn out on the same task (100–198
// ticks) and leave ashes. Starting a new attempt stops any
// existing session first, exactly as TS stopFiremaking does
// on every accepted start.
//
// XP UNITS (read before touching grantXP): the tables store
// XP in TENTHS (logs 400 = 40 XP), but AddExperiences takes
// WHOLE XP (internal/game/skills.go: gained =
// floor(xp*rate*10)/10 — its xp argument is whole XP, and
// passing tenths raw pays 10x, the Phase 52 Prayer bug).
// grantXP converts with the Pyromancer multiplier applied
// first and truncates, the Prayer wholeXP precedent: Go
// truncates fractional XP (magic 303.8 -> 303). The
// firemaking:log-xp answerer likewise answers whole XP,
// because the woodcutting consumer halves the answer and
// passes it straight to AddExperiences
// (woodcutting/infernalaxe.go:200; its test answers 40 and
// expects +20 XP).
//
// RESIDUALS (recorded, not silent):
//   - (a) Ground logs carry no private-area scoping in Go:
//     GetGroundItem takes owner + item + tile only, so a
//     ground log in an instance behaves as world-scoped.
//   - (b) firemaking:can-light / firemaking:logs-per-action /
//     firemaking:light-roll have no Go producers; the
//     defaults apply (allowed, one log, the computed roll).
//   - (c) No player:interaction-cleared /
//     level-up:popup-opened emitters exist yet; the handlers
//     are registered anyway (the Prayer/mining precedent), so
//     they start working the moment the emitters land. The
//     interaction-cleared handler answers the mining-shaped
//     local payload ({Player}); a future emitter using a
//     different payload type will need the handler taught
//     that type.
//   - (d) canLightFireAt does NOT refuse a campfire within 5
//     tiles: TS checks the spacing only when converting a
//     fire to a campfire (tendFire, :573-608), not when
//     lighting (canLightFireAt, :275-298). The plan §1.4
//     reads a spacing check into canLightFireAt; the TS code
//     is followed instead.
//   - (e) Coloured logs carry no campfireDurationTicks /
//     campfireBurnTicks in TS (the load block assigns only
//     level + XP), so both are 0 here; coloured logs cannot
//     be selected for tending, so the zeros are never read.
//   - (f) A nil object manager degrades canLightFireAt to
//     "not blocked" (production always installs one).
//   - (g) startBotInventoryFiremaking is NOT ported (no bot
//     system in Go); BarbarianPyres and Wintertodt are NOT
//     ported (separate entries, §3 of the plan).
//   - (h) The tend graphic is sent through
//     game.SendGlobalGraphic with the player's Area() as the
//     source area; TS filters by private area instead. In
//     the main world both read "everyone who can see the
//     tile"; inside an Area the two filters agree only
//     insofar as Area tracks the private area.
//   - (i) The fire-light animation (733) is sent with no
//     FIRE_LIGHT sound: TS notes the animation has sound
//     2597 baked into frames 8 and 10, so sending it too
//     would triple the strike sound (:443-446).
package firemaking

import (
	"math"
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// Constants (Logs.Firemaking.js:11-60).
const (
	// FireObjectType is the loc shape for fires and
	// campfires (FIRE_OBJECT_TYPE, :12).
	FireObjectType = 10
	// FireObjectFace is the loc face for fires and campfires
	// (FIRE_OBJECT_FACE, :13).
	FireObjectFace = 0
	// LightAttemptIntervalTicks is the ticks between lighting
	// attempts (LIGHT_ATTEMPT_INTERVAL_TICKS, :23).
	LightAttemptIntervalTicks = 4
	// FirstLightRollTicks is the ticks from the click to the
	// first lighting roll (FIRST_LIGHT_ROLL_TICKS, :24).
	FirstLightRollTicks = 3
	// FireCatchDelayTicks is the ticks from a successful roll
	// to the fire catching (FIRE_CATCH_DELAY_TICKS, :25).
	FireCatchDelayTicks = 1
	// TendIntervalTicks is the ticks between logs added to a
	// tended campfire (TEND_INTERVAL_TICKS, :26).
	TendIntervalTicks = 9
	// MaxActionDistance is the furthest a tinderbox-on-ground
	// -log use may start from (MAX_ACTION_DISTANCE, :31).
	MaxActionDistance = 25
	// LightGroundOption is the ground-log Light option
	// (LIGHT_GROUND_OPTION, :33).
	LightGroundOption = 4
	// FireMinLifetimeTicks / FireMaxLifetimeTicks bound a
	// fire's life (FIRE_MIN/MAX_LIFETIME_TICKS, :35-41).
	FireMinLifetimeTicks = 100
	FireMaxLifetimeTicks = 198
	// CampfireMaxLifetimeTicks caps a campfire's life
	// (CAMPFIRE_MAX_LIFETIME_TICKS, :38).
	CampfireMaxLifetimeTicks = 300
	// CampfireMinSpacingTiles is the closest two campfires
	// may stand (CAMPFIRE_MIN_SPACING_TILES, :41).
	CampfireMinSpacingTiles = 5
	// PyromancerSetBonus is the full-set XP bonus
	// (PYROMANCER_SET_BONUS, :43).
	PyromancerSetBonus = 0.005
	// PyromancerSetText is the full-set text id in enum 3047
	// (PYROMANCER_SET_TEXT, :44-45).
	PyromancerSetText = 20
	// CampfireBurnGraphic is the tend spotanim
	// (CAMPFIRE_BURN_GRAPHIC, :22).
	CampfireBurnGraphic = 2582
	// LightFireAnimation is the light-fire animation id
	// (LIGHT_FIRE_ANIMATION, attach: new Animation(733)).
	LightFireAnimation = 733
	// spamChatType is the chat channel for attempt/catch
	// lines (protocol.ChatTypeSpam, 105 — the game package
	// cannot import protocol, so the literal is used; the
	// prayer precedent).
	spamChatType = 105
)

// sessionMode is the TS SESSION_MODE (:4-8). INVENTORY
// converts to GROUND at start (startFiremakingAttempt
// stores mode GROUND for both).
type sessionMode int

const (
	modeInventory sessionMode = iota
	modeGround
	modeTend
)

// fireSession is one player's active lighting or tending
// session (the TS activeSessions values, :358-608). It
// implements skillactions.Session so the level-up pause
// helper can hold it: the session must be a pointer (the
// helper identity-checks sessions with ==).
type fireSession struct {
	mode           sessionMode
	fromInventory  bool
	bow            bool
	bowID          int
	log            *LogRow
	location       game.Location
	startLocation  game.Location
	nextActionTick int64
	catchTick      int64
	hasCatchTick   bool
	// remaining is the tend amount left (Infinity in TS,
	// math.MaxInt here); lighting sessions leave it 0.
	remaining     int
	object        *game.GameObject
	fireState     *fireState
	levelUpPaused bool
}

// SetLevelUpPaused implements skillactions.Session.
func (s *fireSession) SetLevelUpPaused(paused bool) {
	if s != nil {
		s.levelUpPaused = paused
	}
}

// fireState is one live fire or campfire (the TS activeFires
// values, :63, :194-204).
type fireState struct {
	object         *game.GameObject
	location       game.Location
	privateArea    *game.PrivateArea
	ownerPlayer    *game.Player
	remainingTicks int
	campfire       bool
	baseObject     *game.GameObject
	expired        bool
}

// firemaking is the plugin's per-registration state: the TS
// module-level state (api, the sessions map, activeFires) as
// struct fields, per the Phase 21 race fix. One instance
// serves the registered Plugin value; tests build their own
// with newFiremaking.
type firemaking struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tables carries the loaded log rows. Nil until the
	// coordinator installs them (SetTables, before hub Load
	// — the woodcutting wiring precedent); a nil table makes
	// every lookup answer nil, so lighting and tending are
	// no-ops.
	tables *Tables
	// tasks is the directly-set TaskManager override (unit
	// tests set it); production leaves it nil and resolves
	// through the api instead — a Register-time capture
	// would read nil, because the TaskManager installs
	// after Load.
	tasks *game.TaskManager
	// objects is the directly-set ObjectManagerAPI override
	// (unit tests set it); production leaves it nil and
	// resolves through the api instead.
	objects plugins.ObjectManagerAPI
	// membersWorld defaults true: the TS no-world fixture
	// path allows everything, and the dev world is a
	// members world. cmd/server installs the real flag
	// through SetMembersWorld before hub Load.
	membersWorld bool
	// itemName resolves an item id to its display name for
	// bow detection (the unit-test override); production
	// leaves it nil and reads player.ItemName.
	itemName func(player *game.Player, id int) string
	// randFloat is the lighting-roll source (unit tests set
	// it); production leaves it nil and uses math/rand/v2.
	randFloat func() float64
	// rollLifetime is the fire-lifetime source (unit tests
	// set it); production leaves it nil and rolls
	// 100–198 ticks.
	rollLifetime func() int
	// sessions maps each lighting/tending player to their
	// active session (the TS activeSessions map).
	sessions map[*game.Player]*fireSession
	// fires maps each live fire/campfire object to its state
	// (the TS activeFires map, :63).
	fires map[*game.GameObject]*fireState
	// tick is the last world cycle processTick ran on (the
	// woodcutting/prayer w.tick shape): start attempts pace
	// the first roll off it when no cycle source exists.
	tick int64
	// taskScheduled guards ensureTask: the 1-tick global
	// task schedules once, on the first attempt or tend.
	taskScheduled bool
}

// newFiremaking builds a firemaking instance.
func newFiremaking() *firemaking {
	return &firemaking{
		membersWorld: true,
		sessions:     make(map[*game.Player]*fireSession),
		fires:        make(map[*game.GameObject]*fireState),
	}
}

// shared is the instance behind Plugin; SetTables,
// SetMembersWorld and SetGetGroundItem operate on it.
var shared = newFiremaking()

func init() {
	plugins.Register(Plugin)
}

// registerGroundItem adds a ground stack to the world
// (GroundItemManager.Register); installed through
// SetRegisterGroundItem by cmd/server once the ground-item
// manager exists. Used by the inventory-mode log drop and by
// dropAshes (Logs.Firemaking.js:358-450, 166-184).
var registerGroundItem func(item *game.ItemOnGround)

// deregisterGroundItem removes a ground stack with the
// manager's DELETE fan-out (GroundItemManager.Deregister);
// installed through SetDeregisterGroundItem by cmd/server
// once the ground-item manager exists. A nil deregister
// falls back to marking the stack PendingRemoval, which the
// manager clears on its next Process pass without the
// fan-out (the Prayer precedent, prayer.go:148-153).
var deregisterGroundItem func(item *game.ItemOnGround)

// getGroundItem looks a ground stack up by owner + item id +
// tile (GroundItemManager.GetGroundItem); installed through
// SetGetGroundItem by cmd/server once the ground-item
// manager exists. A nil lookup answers nil, so ground-mode
// starts and completions stop (the no-manager degradation).
var getGroundItem func(owner string, itemID int, loc game.Location) *game.ItemOnGround

// SetRegisterGroundItem installs the ground-stack registrar
// for the Firemaking package. cmd/server calls it once the
// ground-item manager exists, with its Register. A nil
// installer leaves RegisterGroundItem a no-op.
func SetRegisterGroundItem(fn func(item *game.ItemOnGround)) {
	registerGroundItem = fn
}

// SetDeregisterGroundItem installs the ground-stack remover
// for the Firemaking package. cmd/server calls it once the
// ground-item manager exists, with its Deregister. A nil
// installer leaves the PendingRemoval fallback in place.
func SetDeregisterGroundItem(fn func(item *game.ItemOnGround)) {
	deregisterGroundItem = fn
}

// SetGetGroundItem installs the ground-stack lookup for the
// Firemaking package. cmd/server calls it once the
// ground-item manager exists, with its GetGroundItem. A nil
// installer leaves GetGroundItem answering nil.
func SetGetGroundItem(fn func(owner string, itemID int, loc game.Location) *game.ItemOnGround) {
	getGroundItem = fn
}

// RegisterGroundItem registers a ground stack with the world,
// or does nothing when no registrar is installed (tests,
// standalone adapters). The installed func is read at call
// time, never captured at Load.
func RegisterGroundItem(item *game.ItemOnGround) {
	if registerGroundItem != nil {
		registerGroundItem(item)
	}
}

// DeregisterGroundItem removes a ground stack, or marks it
// PendingRemoval when no remover is installed. The installed
// func is read at call time, never captured at Load.
func DeregisterGroundItem(item *game.ItemOnGround) {
	if item == nil {
		return
	}
	if deregisterGroundItem != nil {
		deregisterGroundItem(item)
		return
	}
	item.PendingRemoval = true
}

// GetGroundItem looks a ground stack up by owner + item id +
// tile, or answers nil when no lookup is installed. The
// installed func is read at call time, never captured at
// Load.
func GetGroundItem(owner string, itemID int, loc game.Location) *game.ItemOnGround {
	if getGroundItem == nil {
		return nil
	}
	return getGroundItem(owner, itemID, loc)
}

// RegisterGroundItemInstalled reports whether a registrar is
// installed (for tests).
func RegisterGroundItemInstalled() bool { return registerGroundItem != nil }

// DeregisterGroundItemInstalled reports whether a remover is
// installed (for tests).
func DeregisterGroundItemInstalled() bool { return deregisterGroundItem != nil }

// GetGroundItemInstalled reports whether a lookup is
// installed (for tests).
func GetGroundItemInstalled() bool { return getGroundItem != nil }

// SetTables installs the loaded log tables for the
// registered Plugin value (TS: the load block, resolved at
// attach). cmd/server calls it before hub Load; it defaults
// to nil.
func SetTables(t *Tables) { shared.tables = t }

// TablesInstalled returns the installed tables for the
// registered Plugin value (for tests).
func TablesInstalled() *Tables { return shared.tables }

// SetMembersWorld installs the members-world flag for the
// registered Plugin value (TS: WorldDefinition.
// isMembersWorld()). cmd/server calls it before hub Load
// with the world definition's flag; it defaults true.
func SetMembersWorld(members bool) { shared.membersWorld = members }

// MembersWorldInstalled returns the members-world flag for
// the registered Plugin value (for tests).
func MembersWorldInstalled() bool { return shared.membersWorld }

// Plugin is the registered Firemaking plugin value.
var Plugin = shared.plugin()

func (f *firemaking) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Firemaking",
		Description: "Lighting logs (inventory + ground), fire lifetimes, tinderbox / bow / firelighter / mining-helmet use, Forester campfire tending, Pyromancer outfit XP, and the firemaking:log-xp / firemaking:xp-multiplier answerers.",
		Members:     false,
		Register: func(api *plugins.Api) {
			f.api = api
			f.emit = api.EmitCustomEvent
			f.register(api)
		},
	}
}

// register wires the hooks (Logs.Firemaking.js:1174-1192):
// the log-xp / xp-multiplier / equipment-effects answerers,
// the disconnect / interaction-cleared / level-up handlers,
// and the five use handlers. Attach-only, per the TS
// register shape.
func (f *firemaking) register(api *plugins.Api) {
	api.OnCustomEvent("firemaking:log-xp", f.answerLogXp)
	api.OnCustomEvent("firemaking:xp-multiplier", f.answerXpMultiplier)
	api.OnCustomEvent(game.EquipmentEffectsEventName, f.addPyromancerSetText)
	api.OnPlayerDisconnect(f.handlePlayerDisconnect)
	api.OnCustomEvent("player:interaction-cleared", f.handleInteractionCleared)
	api.OnCustomEvent(skillactions.LevelUpPopupOpenedEventName, f.handlePlayerLevelUp)
	api.OnItemOnItem(f.handleItemOnItem, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
	api.OnItemOnGroundItem(f.handleItemOnGroundItem, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
	if ids := f.allLogIDs(); len(ids) > 0 {
		api.OnGroundItemClick(ids, LightGroundOption, f.handleGroundItemLight)
	}
	api.OnItemOnObject(f.handleItemOnObject, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
	api.OnObjectInteractionNamed("Forester's Campfire", map[string]plugins.ObjectInteractionHandler{
		"Tend-to": f.handleTendToCampfire,
		"Check":   f.handleCheckCampfire,
	})
}

// ---- small helpers ----

// emitEvent emits a custom event through the captured emit
// func; a nil emit (before Register) drops the emit, which
// is the no-hooks default for every query (the mining
// precedent).
func (f *firemaking) emitEvent(name string, payload any) {
	if f == nil || f.emit == nil {
		return
	}
	f.emit(name, payload)
}

// taskManager resolves the world's TaskManager lazily: the
// hub installs it after plugin Load (nil until installed,
// per the hub contract — cmd/server installs it from the
// built world), so a Register-time capture reads nil in
// production. The live Api value wins when present; the
// directly-set tasks field is the unit-test override. (The
// cooking/fletching taskManager pattern, Phase 32
// hub-contract lesson: lazy resolution, Schedule only on
// the tick goroutine.)
func (f *firemaking) taskManager() *game.TaskManager {
	if f == nil {
		return nil
	}
	if f.api != nil {
		if tm := f.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return f.tasks
}

// objectManager resolves the world's ObjectManagerAPI lazily
// (the same hub-contract shape as taskManager): the live
// Api value wins when present; the directly-set objects
// field is the unit-test override.
func (f *firemaking) objectManager() plugins.ObjectManagerAPI {
	if f == nil {
		return nil
	}
	if f.api != nil {
		if om := f.api.GetObjectManager(); om != nil {
			return om
		}
	}
	return f.objects
}

// now returns the current world cycle for pacing new
// sessions (the cooking currentCycle shape): the core cycle
// when installed, else the last tick processTick ran on.
func (f *firemaking) now() int64 {
	if f == nil {
		return 0
	}
	if f.api != nil {
		if core := f.api.Core(); core != nil {
			return core.Cycle()
		}
	}
	return f.tick
}

// ensureTask schedules the 1-tick global FiremakingTask
// once, on the lazily-resolved TaskManager. Idempotent. A
// nil TaskManager schedules nothing and retries on the next
// call (the mining / smithing / prayer ensureTask shape).
// The task never completes (it returns false): it must keep
// running after the last session ends, because live fires
// still need their burnout pass (TS submits the task once
// at attach and it runs for the plugin's life).
func (f *firemaking) ensureTask() {
	if f.taskScheduled {
		return
	}
	tm := f.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		f.processTick(cycle)
		return false
	})
	task.Name = "FiremakingTask"
	tm.Schedule(task)
	f.taskScheduled = true
}

// sendSpam sends a filterable chatbox line (sendSpam,
// Logs.Firemaking.js:65-67: sendTypedMessage(ChatType.SPAM,
// text)).
func (f *firemaking) sendSpam(player *game.Player, text string) {
	if player == nil {
		return
	}
	player.SendTypedMessage(spamChatType, text, "")
}

// removeInterface closes the player's open interfaces
// (PacketSender.sendInterfaceRemoval), through the
// DialogueSender seam (the prayer precedent: a session
// without a DialogueSender closes nothing).
func removeInterface(player *game.Player) {
	if player == nil || player.Session == nil {
		return
	}
	if sender, ok := player.Session.(interface{ SendInterfaceRemoval() }); ok && sender != nil {
		sender.SendInterfaceRemoval()
	}
}

// logByID returns the lightable row for item id, or nil (TS
// LIGHTABLE_LOGS_BY_ID.get). A nil tables answers nil.
func (f *firemaking) logByID(itemID int) *LogRow {
	if f == nil {
		return nil
	}
	return f.tables.LogByID(itemID)
}

// allLogIDs returns every lightable item id for the ground
// click registration, or nil without tables.
func (f *firemaking) allLogIDs() []int {
	if f == nil {
		return nil
	}
	return f.tables.AllLogIDs()
}

// firemakingLevel reads the player's current Firemaking
// level (TS getFiremakingLevel, :73-75: getCurrentLevel).
func firemakingLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillFiremaking)
}

// hitpoints reads the player's current Hitpoints level, or
// 0 without a skill manager.
func hitpoints(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillHitpoints)
}

// stopSkillable stops the player's current skill action, if
// any (TS player.getSkillManager()?.stopSkillable?.()).
func stopSkillable(player *game.Player) {
	if player == nil || player.Skills() == nil {
		return
	}
	player.Skills().StopSkillable()
}

// stopFiremaking ends the player's session, resetting the
// animation unless told not to (TS stopFiremaking, :186-195).
func (f *firemaking) stopFiremaking(player *game.Player, resetAnimation bool) {
	if f == nil || player == nil || !f.hasSession(player) {
		return
	}
	delete(f.sessions, player)
	if resetAnimation {
		player.PerformAnimation(game.ResetAnimationID, 0)
	}
}

func (f *firemaking) hasSession(player *game.Player) bool {
	if f == nil || player == nil {
		return false
	}
	_, ok := f.sessions[player]
	return ok
}

// requiresTinderbox reports whether the player needs a
// tinderbox to light (TS requiresTinderbox, :86-88:
// always true for real players; bots never light).
func requiresTinderbox(player *game.Player) bool {
	return player == nil || !player.IsBot
}

// lightingSuccessChance is the OSRS Wiki success chance
// (TS lightingSuccessChance, :130-137): 65/256 at level 1
// rising linearly to 513/256 at 99, capped at 256/256
// (certain) from level 43. The return is the pre-cap
// numerator over 256 for the tests' curve checks, as a
// float fraction.
func lightingSuccessChance(level int) float64 {
	effective := max(1, min(99, level))
	successes := min(256, int(math.Round(65+float64(effective-1)*448/98)))
	return float64(successes) / 256
}

// lightingSuccessNumerator returns the capped numerator of
// the success chance (65 at level 1, 256 from level 43),
// for the curve unit tests.
func lightingSuccessNumerator(level int) int {
	effective := max(1, min(99, level))
	return min(256, int(math.Round(65+float64(effective-1)*448/98)))
}

// lightingLevel is the level a log needs under a bow or
// tinderbox (TS lightingLevel, :354-357): bow lighting adds
// 20 levels, capped at 99.
func lightingLevel(log *LogRow, bow bool) int {
	if log == nil {
		return 0
	}
	if bow {
		return min(99, log.RequiredLevel+20)
	}
	return log.RequiredLevel
}

// rollLightingSuccess rolls the lighting chance at level
// (TS rollLightingSuccess, :609-612).
func (f *firemaking) rollLightingSuccess(level int) bool {
	roll := rand.Float64()
	if f != nil && f.randFloat != nil {
		roll = f.randFloat()
	}
	return roll < lightingSuccessChance(level)
}

// rollFireLifetimeTicks rolls a fire's lifetime, 100–198
// ticks (TS rollFireLifetimeTicks, :139-141).
func (f *firemaking) rollFireLifetimeTicks() int {
	if f != nil && f.rollLifetime != nil {
		return f.rollLifetime()
	}
	return FireMinLifetimeTicks + rand.IntN(FireMaxLifetimeTicks-FireMinLifetimeTicks+1)
}

// createCampfireTicks is the campfire lifetime a first log
// buys, capped at 300 (TS createCampfireTicks, :143-145).
func createCampfireTicks(log *LogRow) int {
	if log == nil {
		return 0
	}
	return min(CampfireMaxLifetimeTicks, log.CampfireDurationTicks)
}

// extendCampfireTicks is the campfire lifetime after one
// more log, capped at 300 (TS extendCampfireTicks,
// :147-149).
func extendCampfireTicks(remainingTicks int, log *LogRow) int {
	if log == nil {
		return remainingTicks
	}
	return min(CampfireMaxLifetimeTicks, remainingTicks+log.CampfireBurnTicks)
}

// campfireCheckMessage is the Check tier message for the
// remaining ticks (TS campfireCheckMessage, :151-158, tiers
// :47-60).
func campfireCheckMessage(remainingTicks int) string {
	switch {
	case remainingTicks <= 58:
		return "The embers glow softly."
	case remainingTicks <= 118:
		return "The flames flicker gently."
	case remainingTicks <= 178:
		return "The fire burns steadily."
	case remainingTicks <= 238:
		return "The fire burns brightly."
	default:
		return "The roaring fire crackles invitingly."
	}
}

// isWearing reports whether the player wears one of itemIDs
// in slot (TS isWearing, :110-113).
func isWearing(player *game.Player, slot int, itemIDs []int) bool {
	if player == nil || player.Equipment() == nil {
		return false
	}
	worn := player.Equipment().ItemAt(slot)
	if !worn.IsValid() {
		return false
	}
	for _, id := range itemIDs {
		if worn.ID() == id {
			return true
		}
	}
	return false
}

// xpMultiplier is the Pyromancer outfit XP multiplier (TS
// firemakingXpMultiplier, :123-128): 1 + the worn pieces'
// bonuses + 0.005 for the full set.
func (f *firemaking) xpMultiplier(player *game.Player) float64 {
	if f == nil || f.tables == nil || player == nil {
		return 1
	}
	worn := 0
	bonus := 0.0
	for _, piece := range f.tables.Pyromancer {
		if isWearing(player, piece.Slot, piece.itemIDs[:]) {
			worn++
			bonus += piece.Bonus
		}
	}
	if worn == len(f.tables.Pyromancer) && len(f.tables.Pyromancer) > 0 {
		bonus += PyromancerSetBonus
	}
	return 1 + bonus
}

// grantFiremakingLogXp grants a log's Firemaking XP with the
// Pyromancer multiplier, and emits firemaking:success (TS
// grantFiremakingLogXp, :160-165). The table stores tenths;
// AddExperiences takes whole XP, so the multiplied tenths
// are truncated to whole XP here (the Prayer wholeXP
// precedent — Go truncates fractional XP). The +1e-6
// epsilon is TS's own (SkillManager.ts:145-147: "The epsilon
// keeps 3.3 from reading as 3.29999"): without it, float64
// reads 400 x 1.025 as 409.999... tenths and the full
// Pyromancer set pays 40 XP for logs instead of 41.
func (f *firemaking) grantFiremakingLogXp(player *game.Player, log *LogRow, bow bool) {
	if player == nil || log == nil || player.Skills() == nil {
		return
	}
	xp := int(math.Floor(float64(log.XPTenths)*f.xpMultiplier(player)+1e-6)) / 10
	if xp > 0 {
		player.Skills().AddExperiences(game.SkillFiremaking, xp)
	}
	f.emitEvent("firemaking:success", &FiremakingSuccessPayload{
		Player: player, Skill: game.SkillFiremaking, ItemID: log.ID, Bow: bow,
	})
}

// itemNameFor resolves an item id to its display name for
// bow detection (TS isFiremakingBow's ItemDefinition
// lookup); the test override wins when set.
func (f *firemaking) itemNameFor(player *game.Player, id int) string {
	if f != nil && f.itemName != nil {
		return f.itemName(player, id)
	}
	if player == nil {
		return ""
	}
	return player.ItemName(id)
}

// isFiremakingBow reports whether the item is a bow the Wiki
// lets a player light logs with (TS isFiremakingBow,
// :97-108, NON_FIREMAKING_BOWS :91-96): the name ends with
// "bow", is not a crossbow, and is not in the exclusion set.
func (f *firemaking) isFiremakingBow(player *game.Player, itemID int) bool {
	name := strings.ToLower(f.itemNameFor(player, itemID))
	if name == "" {
		return false
	}
	if !strings.HasSuffix(name, "bow") || strings.Contains(name, "crossbow") {
		return false
	}
	return !nonFiremakingBows[name]
}

// nonFiremakingBows is the TS NON_FIREMAKING_BOWS set
// (:91-96), lower-cased.
var nonFiremakingBows = map[string]bool{
	"twisted bow": true, "cursed goblin bow": true, "dark bow": true,
	"crystal bow": true, "ogre bow": true, "rain bow": true,
	"starter bow": true, "signed oak bow": true,
}
