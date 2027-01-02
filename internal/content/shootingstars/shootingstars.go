// Shooting Stars (ShootingStars.plugin.js, 37 lines with
// its nine units in plugins/skills/shootingstars/, 1,292
// lines, at upstream commit bfd81e3): crashed stars land
// around the world on a timer; players mine them layer by
// layer for stardust and trade it with Dusuri. Free-to-play
// like OSRS (half experience there; Dusuri trades on
// members worlds only). Data: plugins/skills/data/
// shooting-stars.json (tables.go).
//
// THE LOOP SHAPE: the mining/ralosrise precedent —
// per-player mining sessions plus ONE global 1-tick
// TaskManager task (ensureTask / processTick) running the
// whole activity: the landing countdown, the star's tick
// and its miners, in Landing.tick's order. The task starts
// on OnServerStartup (the arceuus precedent) with the
// first star 20-50 minutes out.
//
// RESIDUALS (recorded, not silent):
//   - (a) Go's NPC sync carries no headbar state yet (the
//     sailing crystal-extractor precedent): the headbar
//     NPC spawns and despawns with the star and the fill
//     is tracked, but no bar is visible until the engine
//     grows NPC headbars. Layer timing is unaffected.
//   - (b) Stardust XP truncates to whole XP per success
//     (int(32 * multiplier)): TS keeps the fraction (the
//     full prospector kit gives 32.8 there, 32 here) —
//     the Go-wide XP-integer-truncation class.
//   - (c) The "storage:gather" gem hand-off carries no
//     announce flag: the woodcutting StorageGatherRequest
//     shape has none, and no gem-bag answerer exists in
//     Go yet, so gems take TS's fallback (inventory, then
//     the floor) exactly as they do unanswered in TS.
//   - (d) The noticeboard saves through a temp file and
//     rename (the sailing trial-scoreboard shape) where TS
//     writes directly; the file and its JSON shape are
//     TS's (data/saves/shooting-stars.json).
//   - (e) The celestial-signet singing delay counts down
//     on the global task where TS schedules a separate
//     3-tick task; the delay and its re-checks are TS's.
//   - (f) The ring charge prompt re-reads the ring by
//     container and slot when the amount lands (Go items
//     are values): a ring moved to another slot while the
//     prompt is open does not charge, where TS's held
//     object would. Equipping it out of its slot refuses
//     in both.
package shootingstars

import (
	"math"
	"math/rand/v2"
	"strconv"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Attribute keys (Common.ShootingStars.js), persisted.
const (
	BonusDustAttribute  = "shooting-stars:bonus-dust"
	MinedAttribute      = "shooting-stars:mined"
	TraderMetAttribute  = "shooting-stars:trader-met"
	StarsFoundAttribute = "shooting-stars:stars-found"
)

// Config keys (ShootingStars.plugin.js config;
// Common.ShootingStars.js INTERVAL_CONFIG /
// ANNOUNCE_CONFIG).
const (
	IntervalConfig = "ShootingStars:intervalMinutes"
	AnnounceConfig = "ShootingStars:announce"
)

// stars is the plugin's per-registration state: the TS
// module-level state (Common.world, the Mining sessions
// Map, the Noticeboard records) as struct fields, per the
// Phase 21 race fix. One instance serves the registered
// Plugin value; tests build their own with newStars.
type stars struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tables carries the loaded rows. Nil until the
	// coordinator installs them (SetTables, before hub
	// Load — the mining wiring precedent); a nil table
	// makes every handler degrade to a no-op (object and
	// item handlers fall through).
	tables *Tables
	// membersWorld is the members-world flag (TS
	// WorldDefinition.isMembersWorld() !== false);
	// defaults true, SetMembersWorld installs the world's.
	membersWorld bool
	// tasks is the directly-set TaskManager override
	// (unit tests set it); production leaves it nil and
	// resolves through the api instead — a Register-time
	// capture would read nil, because the TaskManager
	// installs after Load.
	tasks *game.TaskManager
	// objects is the directly-set ObjectManagerAPI
	// override (unit tests set it); production resolves
	// through the api at call time.
	objects plugins.ObjectManagerAPI
	// playersFunc enumerates the online players (TS
	// World.getPlayers), installed by SetWorldSeams; nil
	// means no players are near anything.
	playersFunc func() []*game.Player
	// cycleFunc is the world-cycle seam SetWorldSeams
	// carries (unused: the activity keeps TS's own tick
	// counter, world.tick).
	cycleFunc func() int64
	// configFunc overrides plugin-config reads (unit
	// tests); nil reads through the api.
	configFunc func(key string, def any) any
	// nowFunc is the wall-clock override (unix ms);
	// production leaves it nil and reads time.Now.
	nowFunc func() int64
	// randFloat is the injectable roll source (TS
	// Math.random); production leaves it nil and rolls
	// math/rand/v2.
	randFloat func() float64

	// The world's star (Common.world): one star at a
	// time, the site indexes, the landing countdown and
	// the activity tick counter.
	star             *starState
	lastSiteIndex    int
	nextSiteIndex    int
	ticksToLanding   int
	tick             int64
	schedulerStarted bool
	taskScheduled    bool

	// sessions maps each mining player to their star
	// session (Mining.ShootingStars.js sessions).
	sessions map[*game.Player]*mineSession
	// swingSeqs caches the resolved noreachforward
	// sequences by name (Mining.ShootingStars.js
	// swingAnimations); -1 is a resolved miss.
	swingSeqs map[string]int
	// pendingSings counts down the singing-bowl delay
	// per player (the SingSignetTask's 3 ticks, run on
	// the global task).
	pendingSings map[*game.Player]int
	// board is the noticeboard's records
	// (Noticeboard.ShootingStars.js).
	board *noticeboard
}

// newStars builds a stars instance.
func newStars() *stars {
	return &stars{
		membersWorld:  true,
		lastSiteIndex: -1,
		nextSiteIndex: -1,
		sessions:      make(map[*game.Player]*mineSession),
		swingSeqs:     make(map[string]int),
		pendingSings:  make(map[*game.Player]int),
		board:         newNoticeboard(),
	}
}

// shared is the instance behind Plugin; SetTables and
// friends operate on it.
var shared = newStars()

func init() {
	plugins.Register(Plugin)
}

// SetTables installs the loaded tables for the registered
// Plugin value (TS: the data file, resolved at load).
// cmd/server calls it before hub Load; it defaults to nil.
func SetTables(t *Tables) { shared.tables = t }

// TablesInstalled returns the installed tables for the
// registered Plugin value (for tests).
func TablesInstalled() *Tables { return shared.tables }

// SetMembersWorld installs the members-world flag (TS:
// WorldDefinition.isMembersWorld()). cmd/server calls it
// before hub Load with the world definition's flag; it
// defaults true.
func SetMembersWorld(members bool) { shared.membersWorld = members }

// SetWorldSeams installs the world seams (the farming
// SetWorldSeams precedent): the task manager override,
// the world cycle, and the online-players enumeration.
// All of them may be nil: the handlers degrade.
func SetWorldSeams(tasks *game.TaskManager, cycle func() int64, players func() []*game.Player) {
	shared.tasks = tasks
	shared.cycleFunc = cycle
	shared.playersFunc = players
}

// Plugin is the registered ShootingStars plugin value.
var Plugin = shared.plugin()

func (s *stars) plugin() plugins.Plugin {
	minZero := 0.0
	exclusiveMin := true
	return plugins.Plugin{
		Name:        "ShootingStars",
		Description: "Crashed stars land around the world on a timer; players mine them layer by layer for stardust and trade it with Dusuri, with an optional landing announcement.",
		Members:     false,
		Config: map[string]plugins.ConfigDeclaration{
			IntervalConfig: {
				Type:           "number",
				Label:          "Minutes between shooting stars",
				DefaultText:    "90",
				HasDefaultText: true,
				Min:            &minZero,
				ExclusiveMin:   &exclusiveMin,
				Help:           "Time between stars; a random 15 minutes either way is added on top.",
			},
			AnnounceConfig: {
				Type:       "boolean",
				Label:      "Announce landings",
				Default:    false,
				HasDefault: true,
				Help:       "Tells everyone online where a star landed. Useful on small worlds; OSRS has no such message.",
			},
		},
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			s.register(api)
		},
	}
}

// register wires the hooks (ShootingStars.plugin.js
// register: Common.bind/persistAttributes, the login
// restore, the current/eligibility answerers, then the
// units' attaches). Attach-only, per the TS register
// shape.
func (s *stars) register(api *plugins.Api) {
	api.PersistAttribute(BonusDustAttribute)
	api.PersistAttribute(MinedAttribute)
	api.PersistAttribute(TraderMetAttribute)
	api.PersistAttribute(StarsFoundAttribute)
	api.OnPlayerLogin(s.restoreVarbits)
	api.OnCustomEvent("shooting-stars:current", s.locateStar)
	api.OnCustomEvent("random-events:eligibility", s.denyRandomEvents)
	// Landing.ShootingStars.js attach.
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { s.startScheduler() })
	api.OnCustomEvent("shooting-stars:forecast", s.forecast)
	s.registerScoreboard240(api)
	api.RegisterCommand("star", s.starCommand, game.RightsOwner, "Show the shooting star, or land one: ::star spawn [size] [here|site]")
	// Mining.ShootingStars.js + Prospect.ShootingStars.js attach.
	api.OnObjectInteractionNamed("Crashed Star", map[string]plugins.ObjectInteractionHandler{
		"Mine":     s.mine,
		"Prospect": s.prospect,
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil {
			s.forget(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			s.forget(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil {
			s.forget(event.Player)
		}
	})
	// Noticeboard.ShootingStars.js attach.
	api.OnObjectInteractionNamed("Shooting Star Noticeboard", map[string]plugins.ObjectInteractionHandler{
		"Read": s.readBoard,
	})
	api.OnCustomEvent("shooting-stars:landed", s.boardLanded)
	// Dusuri.ShootingStars.js attach.
	api.OnNpcDialogueVariant(s.dusuriVariant)
	api.OnNpcDialogueCondition(s.dusuriCondition)
	api.OnCustomEvent(plugins.NpcDialogueActionEventName, s.dusuriAction)
	// CelestialRing.ShootingStars.js attach.
	api.OnCustomEvent("mining:level-boost", s.addBoost)
	api.OnCustomEvent("mining:extra-ore", s.extraOre)
	unnoted := &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)}
	for _, name := range []string{"Celestial ring", "Celestial signet"} {
		api.OnItemActionNamed(name+" (uncharged)", map[string]plugins.ItemActionHandler{
			"Charge": s.charge,
		}, nil)
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Charge":   s.charge,
			"Check":    s.check,
			"Uncharge": s.uncharge,
		}, nil)
		api.OnItemOnItemNamed("Stardust", name+" (uncharged)", s.chargeWithStardust, unnoted)
		api.OnItemOnItemNamed("Stardust", name, s.chargeWithStardust, unnoted)
	}
	for _, name := range []string{"Celestial ring", "Celestial ring (uncharged)", "Elven signet"} {
		api.OnItemOnObjectNamed(name, "Singing bowl", s.useOnSingingBowl, unnoted)
	}
}

// ---- seams and small helpers ----

// emitEvent emits a custom event through the captured emit
// func; a nil emit (before Register) drops the emit, which
// is the no-hooks default for every query (the mining
// precedent).
func (s *stars) emitEvent(name string, payload any) {
	if s == nil || s.emit == nil {
		return
	}
	s.emit(name, payload)
}

// tablesOK reports whether the tables are installed.
func (s *stars) tablesOK() bool { return s != nil && s.tables != nil }

// roll draws one roll in [0, 1) (TS Math.random).
func (s *stars) roll() float64 {
	if s != nil && s.randFloat != nil {
		return s.randFloat()
	}
	return rand.Float64()
}

// nowMs is the wall clock in unix milliseconds (TS
// Date.now()).
func (s *stars) nowMs() int64 {
	if s != nil && s.nowFunc != nil {
		return s.nowFunc()
	}
	return time.Now().UnixMilli()
}

// configValue reads one plugin-config value (TS
// api.getPluginConfig).
func (s *stars) configValue(key string, def any) any {
	if s == nil {
		return def
	}
	if s.configFunc != nil {
		return s.configFunc(key, def)
	}
	if s.api != nil {
		return s.api.GetPluginConfig(key, def)
	}
	return def
}

// intervalMinutes is the configured base interval (Common
// intervalMinutes): the config value when finite and
// positive, else the data's 90.
func (s *stars) intervalMinutes() float64 {
	configured := configNumber(s.configValue(IntervalConfig, float64(DefaultIntervalMinutes)))
	if configured > 0 && !math.IsNaN(configured) && !math.IsInf(configured, 0) {
		return configured
	}
	return DefaultIntervalMinutes
}

// announceEnabled is the ShootingStars:announce switch
// (Landing announce).
func (s *stars) announceEnabled() bool {
	return s.configValue(AnnounceConfig, false) == true
}

// isMembersWorld is Common.isMembersWorld.
func (s *stars) isMembersWorld() bool { return s != nil && s.membersWorld }

// taskManager resolves the world's TaskManager lazily: the
// hub installs it after plugin Load (nil until installed,
// per the hub contract), so a Register-time capture reads
// nil in production. The live Api value wins when present;
// the directly-set tasks field is the unit-test override.
func (s *stars) taskManager() *game.TaskManager {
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

// objectManager resolves the ObjectManagerAPI lazily, same
// contract as taskManager.
func (s *stars) objectManager() plugins.ObjectManagerAPI {
	if s == nil {
		return nil
	}
	if s.api != nil {
		if om := s.api.GetObjectManager(); om != nil {
			return om
		}
	}
	return s.objects
}

// players enumerates the online players (TS
// World.getPlayers), or nil without the seam.
func (s *stars) players() []*game.Player {
	if s == nil || s.playersFunc == nil {
		return nil
	}
	return s.playersFunc()
}

// ensureTask schedules the 1-tick global ShootingStarsTask
// once, on the lazily-resolved TaskManager. Idempotent. A
// nil TaskManager schedules nothing and retries on the
// next call (the mining ensureTask shape).
func (s *stars) ensureTask() {
	if s.taskScheduled {
		return
	}
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		s.processTick(cycle)
		return false
	})
	task.Name = "ShootingStarsTask"
	tm.Schedule(task)
	s.taskScheduled = true
}

// processTick runs one tick of the global task
// (Landing.tick): the activity clock, the landing
// countdown, the star's tick and its miners.
func (s *stars) processTick(cycle int64) {
	if !s.tablesOK() {
		return
	}
	s.tick++
	s.ticksToLanding--
	if s.ticksToLanding <= 0 {
		s.landNow()
	}
	if s.star != nil {
		s.starTick(s.star)
	}
	s.miningTick()
	s.singingTick()
}

// ---- session senders (the sailing precedent: small
// interfaces asserted on p.Session) ----

type varbitSender interface{ SendVarbit(id, value int) }
type jingleSender interface{ SendJingle(id, delay int) }
type packetSender interface{ SendPacket(packet []byte) }
type interfaceSender interface {
	SendInterface(id int)
	SendString(text string, uid int)
}
type clientScriptSender interface {
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

// sendVarbit sends one varbit (TS
// player.getPacketSender().sendVarbit).
func sendVarbit(player *game.Player, id, value int) {
	if player == nil || player.Session == nil {
		return
	}
	if sender, ok := player.Session.(varbitSender); ok {
		sender.SendVarbit(id, value)
	}
}

// sendJingle sends one jingle (TS sendJingle).
func sendJingle(player *game.Player, id, delay int) {
	if player == nil || player.Session == nil {
		return
	}
	if sender, ok := player.Session.(jingleSender); ok {
		sender.SendJingle(id, delay)
	}
}

// sendSound plays one sound effect (TS sendSound(id, 1,
// 0); the mining SendSoundEffect shape).
func sendSound(player *game.Player, soundID int) {
	game.SendSoundEffect(player, soundID, 1, 0, 1)
}

// spam sends a filterable chatbox line (TS
// sendTypedMessage(ChatType.SPAM, message)).
func spam(player *game.Player, message string) {
	if player == nil {
		return
	}
	player.SendTypedMessage(protocol.ChatTypeSpam, message, "")
}

// mesbox shows a message box with "Click here to continue"
// (Common.mesbox: a StatementDialogue; the ralosrise
// messageBox shape).
func mesbox(player *game.Player, text string) {
	if player == nil {
		return
	}
	game.SendStatementDialogue(player, text, true)
}

// sendObjectAnimation sends the star's loc animation to
// one player (TS sendObjectAnimation): the LOC_ANIM frame
// through the session's packet sender (the sailing
// EncodeRunClientScript shape).
func sendObjectAnimation(player *game.Player, obj plugins.GameObject, animationID int) {
	if player == nil || player.Session == nil || obj == nil {
		return
	}
	sender, ok := player.Session.(packetSender)
	if !ok {
		return
	}
	loc := obj.Location()
	sender.SendPacket(protocol.EncodeLocAnim(obj.ID(), loc.X, loc.Y, loc.Z, obj.Type(), obj.Face(), animationID))
}

// attributeInt reads a persisted integer attribute (TS
// Number(player.getAttribute(key)) || 0): the save restore
// may hand back int or float64, both read here (the
// ralosrise attributeInt shape).
func attributeInt(player *game.Player, key string) int {
	if player == nil {
		return 0
	}
	switch value := player.GetAttribute(key).(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	case float32:
		return int(value)
	case uint64:
		return int(value)
	}
	return 0
}

// attributeBool reads a persisted boolean attribute (TS
// player.getAttribute(key) === true).
func attributeBool(player *game.Player, key string) bool {
	if player == nil {
		return false
	}
	value, _ := player.GetAttribute(key).(bool)
	return value
}

// configNumber reads a numeric config value (TS
// Number(value)): numbers pass through, numeric text
// parses, anything else is NaN.
func configNumber(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case string:
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			return parsed
		}
	}
	return math.NaN()
}
