// Package tearsofguthix is the Go port of the TearsOfGuthix
// minigame plugin (server/plugins/minigames/
// TearsOfGuthix.plugin.js + tearsofguthix/Cave, Juna and
// Streams; 863 lines): Juna's weekly eligibility verdict and
// stories, the timed private cave with its stone bowl and
// side panel, and the world's moving tear streams. The quest
// itself lives in internal/content/quests; the chasm crossing
// (Chasm.TearsOfGuthix.js, not registered by the upstream
// plugin) already lives in internal/content/shortcuts.
//
// Residuals (fail-closed): drink XP is rounded to tenths
// upstream, but the engine's AddExperiences takes whole XP,
// so the tenth truncates (the PestControl precedent). The
// Death to the Dorgeshuun quest run is exposed as Enter with
// Options.Goal for that quest to call when it lands; nothing
// calls it yet.
package tearsofguthix

import (
	"math/rand/v2"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	stoneBowlID = 4704 // ItemIdentifiers.STONE_BOWL
	junaLocID   = 3193 // Juna's placed multiloc
	junaNPCID   = 5785 // NpcIdentifiers.JUNA

	tearsVarbit        = 455   // tog_tears_collected
	collectingVarbit   = 453   // tog_minigame_collecting
	countdownVarbit    = 5099  // tog_countdown
	personalBestVarbit = 10730 // tog_max_tears_collected

	questPointsAttribute  = "quest.points"
	personalBestAttribute = "tears-of-guthix:personal-best"
	// lastVisitAttribute holds {day, questPoints, totalXp} as
	// the player last drank the tears.
	lastVisitAttribute = "tears-of-guthix:last-visit"
)

// sender is the session seam the cave and Juna send through.
type sender interface {
	CloseSubInterface(uid int)
	SendTabInterface(tabID, interfaceID int)
	SendInterfaceScriptArgs(scriptID int, args []int)
	SendGameframeTabSetup(group int)
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendInterfaceRemoval()
	SendObjectAnimation(objID, x, y, z, objType, objFace, animID int)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

// objectRegistry is the ObjectManager surface the streams and
// Juna's animation read.
type objectRegistry interface {
	Register(obj plugins.GameObject, playerUpdate bool)
	Get(id int, loc game.Location) plugins.GameObject
}

type state struct {
	api       *plugins.Api
	emit      func(name string, payload any)
	tasks     *game.TaskManager
	randFloat func() float64
	nowMs     func() int64
	// objects overrides Api.GetObjectManager in tests.
	objects objectRegistry

	streams *streams
	games   map[*game.Player]*visit
}

func newState() *state {
	return &state{
		randFloat: rand.Float64,
		nowMs:     func() int64 { return time.Now().UnixMilli() },
		games:     map[*game.Player]*visit{},
	}
}

var shared = newState()

func init() { plugins.Register(Plugin) }

// Plugin is the registered TearsOfGuthix plugin value.
var Plugin = shared.plugin()

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "TearsOfGuthix",
		Description: "Adds the weekly Tears of Guthix minigame: Juna's entry check, the timed cave with its bowl and the tear streams.",
		Members:     true,
		Register:    s.register,
	}
}

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	} else if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

func (s *state) taskManager() *game.TaskManager {
	if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return s.tasks
}

// later runs action after ticks (the upstream Task subclass).
func (s *state) later(ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil || action == nil {
		return
	}
	task := game.NewTask(ticks, func(int64) bool { action(); return true })
	task.Name = "tears-of-guthix:later"
	tm.Schedule(task)
}

func (s *state) objectManager() objectRegistry {
	if s.objects != nil {
		return s.objects
	}
	if s.api == nil {
		return nil
	}
	if mgr := s.api.GetObjectManager(); mgr != nil {
		return mgr
	}
	return nil
}

// today is whole days since the epoch (upstream today()).
func (s *state) today() int64 { return s.nowMs() / 86400000 }

func attrInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int32:
		return int(v), true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	case float32:
		return int(v), true
	}
	return 0, false
}

func attrNumber(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	n, _ := attrInt(p.GetAttribute(key))
	return n
}

func questPoints(p *game.Player) int { return attrNumber(p, questPointsAttribute) }

func totalXP(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().TotalExperience()
}

func questStage(p *game.Player, key string) int {
	return attrNumber(p, "quest."+key+".stage")
}

// Options is Cave.enter's options: a Goal above zero is the
// Death to the Dorgeshuun collecting run (no time limit,
// nothing drunk, the week's visit unused); OnGoal runs when
// the player walks out having reached it.
type Options struct {
	Goal   int
	OnGoal func(player *game.Player)
}

// Enter lets the player into the cave past Juna (Cave.enter).
// The weekly minigame enters with the zero Options.
func Enter(player *game.Player, options Options) { shared.enter(player, options) }

// Finish walks a collecting player out to drink (Cave.finish).
func Finish(player *game.Player) { shared.finish(player) }

// IsPlaying reports whether the player is collecting
// (Cave.isPlaying).
func IsPlaying(player *game.Player) bool { return shared.isPlaying(player) }

// IsQuestRun reports whether the player is on a quest-goal
// collecting run (Cave.isQuestRun).
func IsQuestRun(player *game.Player) bool { return shared.isQuestRun(player) }

func (s *state) register(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent

	// Cave.
	api.PersistAttribute(personalBestAttribute, 0)
	registerScoreboard238(api)
	api.PersistAttribute(lastVisitAttribute)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { s.startStreams() })
	api.OnServerShutdown(func(*plugins.ServerLifecycleEvent) { s.shutdown() })
	api.OnObjectInteractionNamed("Weeping wall", map[string]plugins.ObjectInteractionHandler{
		"Collect-from": s.collectFrom,
	})
	api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) { s.logout(e.Player) })
	api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) { s.logout(e.Player) })
	api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { s.caveLogin(e.Player) })
	api.OnPlayerBeforeDeath(func(e *plugins.PlayerBeforeDeathEvent) { s.death(e.Player) })

	// Juna.
	api.PersistAttribute(storiesAttribute, 0)
	api.PersistAttribute(remindersAttribute, false)
	api.PersistAttribute(lastReminderAttribute)
	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", s.onChoice)
	api.OnCustomEvent("npc-dialogue:condition", s.onConditionChosen)
	api.OnCustomEvent("npc-dialogue:action", s.onAction)
	api.OnCustomEvent("npc-dialogue:line", s.fillLine)
	api.OnObjectInteractionNamed(junaLocName, map[string]plugins.ObjectInteractionHandler{
		"Story": s.tellStory,
	})
	api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { s.junaLogin(e.Player) })
	api.OnCustomEvent("tears-of-guthix:journal", s.journal)
}
