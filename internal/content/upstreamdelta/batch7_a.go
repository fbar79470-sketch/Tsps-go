// Phase 145 upstream delta batch 7 (worker A): one
// entry transcribed from tsps-main
// server/plugins/minigames/KnightWaves.plugin.js and
// its knightwaves/ units (Common, Room, Combat,
// Restrictions, Squire, Rewards; 606 LOC upstream,
// members). No verbatim imports or data dumps: the
// wave table, room bounds, messages and ids are
// transcribed below, the squire's words stay in the
// generated transcript (npc-dialogues.json, page
// "Squire (Camelot)", both knight-waves variants
// present in the Go copy), and the knights' combat
// definitions are the ones already in
// data/definitions/monsters-complete.json (4361-4354,
// hitpoints 90-115).
//
// Seam census (HEAD 520edd1): no Go KnightWaves
// handling existed (grep knight-waves finds nothing;
// prayerunlocks still gates Chivalry/Piety on King's
// Ransom alone, failing open while that quest is
// unanswered). The seams used all exist:
// RegisterArea with PostEnter/PostLeave/Process/
// MusicTrack hooks, Api.SpawnNpc (owner spawns never
// fall back to a global respawn clone; owner-only and
// wander radius are set on the returned NPC, as
// spawnnpc.go directs), Api.RemoveNpc,
// OnObjectRoute, the doors package's typed
// "door:toggle" payload, OnNpcDeath, OnPlayerDeath
// (Handled), OnShouldDropItemsOnDeath, OnPlayerLogout,
// OnCanAttack, OnPrayerDisabled, OnCombatHitResolved
// (Hit is *game.PendingHit: IsAccurate/TotalDamage),
// PersistAttribute, the task manager, api.Core().Cycle,
// game.SendVarbit, game.DeactivatePrayers (the
// PrayerHandler.resetAll form), Skills.AddExperiences /
// SetCurrentLevel, the object manager's MapObjectsAt +
// Definition (the exact RegionManager.wallsExist form:
// an unnamed loc of shape 0/1/2/3/9 on the tile), the
// quest runtime's typed "quest:is-complete" payload
// (game.QuestStateRequest), batch 5's typed
// "respawn-point:grant" payload (camelot is already a
// registered point), prayerunlocks' typed
// "prayer:sync-unlocks" payload, and the transcript
// runtime's "npc-dialogue:start" request
// (game.StartNamedRequest, the batch2_b precedent).
//
// Wiring the coordinator must add:
//   - SetDefinitionsBatch7A(defs) before hub load
//     (pluginwiring beside the batch 6 setters):
//     resolves the kr_knightwaves_state varbit gameval.
//     Unwired, the transcribed upstream literal 3909 is
//     used (the prayerunlocks fallback precedent), so
//     this is belt-and-braces, not a gate.
//   - "KnightWaves" in the plugin-list expectation
//     (cmd/server/pluginwiring_test.go) and the usual
//     PORT_STATUS/content-count update. Registration
//     itself is the init() below; upstreamdelta is
//     already imported by pluginwiring.
//   - Nothing else: no region/online-player/active-NPC
//     setter is needed.
//
// Named gaps, fail-closed or degraded:
//   - King's Ransom is unported in Go, so
//     "quest:is-complete" for kings_ransom stays
//     unanswered and kingsRansomComplete reads it as
//     upstream does (complete === true): the room, the
//     training doors and the squire refuse everyone
//     until that quest lands. This is upstream-faithful
//     fail-closed, and it makes the activity inert
//     (but counted) in the meantime; the wave/reward
//     machinery behind the gate is complete and tested
//     with the query answered.
//   - prayerunlocks has not had its changed-entry
//     triage: upstream PrayerUnlocks now asks
//     "knight-waves:is-complete" / "knight-waves:
//     progress" (answered here, typed payloads below)
//     and only falls back to King's Ransom when the
//     activity does not answer. Go's prayerunlocks
//     still asks King's Ransom alone and fails open
//     while it is unanswered, so Chivalry/Piety are
//     currently easier to unlock than upstream, and
//     completing the waves does not yet change the
//     prayer gate (the varbit this file sends on entry
//     and on each kill does reveal them in the book).
//     That triage edits prayerunlocks, outside this
//     file's scope.
//   - The squire conversation is emitted by King's
//     Ransom upstream ("knight-waves:squire", answered
//     here with the typed payload below); with the
//     quest unported nothing emits it yet, so the
//     squire leg is inert until then, as is the
//     bestiary leg ("bestiary:encounters" has no Go
//     consumer yet; answered anyway, as upstream).
//   - Go's CanAttackEvent carries no message field
//     (upstream event.message), so the melee-only
//     refusal is sent to the player directly when the
//     attack is refused (the magearena precedent).
//   - Ejecting and the door carry use SetLocation
//     (upstream moveTo), the pestcontrol/duelarena
//     precedent for minigame teleports.
//   - Sessions are in-memory only, as upstream (its
//     sessions Map): a restart, death, logout or
//     leaving the room drops the knight; the saved
//     wave count is the only progress kept.
package upstreamdelta

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/prayerunlocks"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (worker A batch 7; batch7a-prefixed) ---

type batch7aSession struct {
	npc          *game.NPC
	index        int // wave index of the live knight (the __knightWaves tag)
	paused       bool
	pendingSpawn bool
	deadline     int64
}

type batch7aState struct {
	api      *plugins.Api
	emit     func(name string, payload any)
	tasks    func() *game.TaskManager
	defs     *cache.CacheDefinitions
	varbit   int
	area     *game.Area
	sessions map[*game.Player]*batch7aSession

	// Test seams; nil means the live route.
	spawnFn    func(id int, loc game.Location, owner *game.Player) *game.NPC
	removeFn   func(npc *game.NPC) bool
	attackFn   func(npc *game.NPC, player *game.Player)
	scheduleFn func(delay int, fn func())
	cycleFn    func() int64
	wallsFn    func(player *game.Player, loc game.Location) bool
}

func newBatch7aState() *batch7aState {
	return &batch7aState{
		varbit:   batch7aVarbitFallback,
		sessions: map[*game.Player]*batch7aSession{},
	}
}

var batch7a = newBatch7aState()

func (s *batch7aState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.tasks = api.GetTaskManager
}

func (s *batch7aState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetDefinitionsBatch7A installs the cache definitions
// and resolves the kr_knightwaves_state varbit gameval
// (upstream KNIGHT_WAVES_STATE_VARBIT 3909). The
// coordinator wiring must call it before hub load (the
// SetDefinitionsBatch6A precedent); unresolved, the
// transcribed 3909 stays.
func SetDefinitionsBatch7A(defs *cache.CacheDefinitions) {
	batch7a.defs = defs
	batch7a.varbit = batch7aVarbitFallback
	if defs == nil {
		return
	}
	if id, ok, err := defs.GetVarbitId("kr_knightwaves_state"); err == nil && ok {
		batch7a.varbit = id
	}
}

// batch7aCycle is World.getProcessCycle().
func (s *batch7aState) batch7aCycle() int64 {
	if s.cycleFn != nil {
		return s.cycleFn()
	}
	if s.api != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

// batch7aLater runs action ticks ticks from now (the
// Common.later one-shot task).
func (s *batch7aState) batch7aLater(ticks int, action func()) {
	if ticks < 1 {
		ticks = 1
	}
	if s.scheduleFn != nil {
		s.scheduleFn(ticks, action)
		return
	}
	if s.tasks == nil {
		return
	}
	manager := s.tasks()
	if manager == nil {
		return
	}
	remaining := ticks
	manager.Schedule(game.NewTask(1, func(int64) bool {
		remaining--
		if remaining > 0 {
			return false
		}
		action()
		return true
	}))
}

func init() {
	plugins.Register(KnightWavesPlugin)
}

// ---------------------------------------------------------------------------
// KnightWaves (minigames/KnightWaves.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch7aWaveAttribute   = "knight-waves:wave"
	batch7aRewardAttribute = "knight-waves:rewards"
	batch7aComplete        = 8
	batch7aVarbitFallback  = 3909 // KNIGHT_WAVES_STATE_VARBIT
	batch7aKingsRansomKey  = "kings_ransom"
	batch7aMusic           = 104 // Camelot
	batch7aDrainPerHit     = 5
	batch7aTimeoutTicks    = 500
	batch7aRewardXP        = 20000
	batch7aCamelotRespawn  = "camelot"
	batch7aSquireID        = 4353
	batch7aSquirePage      = "Squire (Camelot)"
	batch7aLargeDoor73     = 25594 // LARGE_DOOR_73, at 2751,3507
	batch7aLargeDoor74     = 25595 // LARGE_DOOR_74, at 2751,3508
)

// Room bounds, the tile west of the doors, and the
// knight spawn tile (Common ROOM / OUTSIDE / SPAWN).
var (
	batch7aRoomMinX, batch7aRoomMaxX = 2753, 2766
	batch7aRoomMinY, batch7aRoomMaxY = 3498, 3516
	batch7aRoomZ                     = 2
	batch7aOutside                   = game.Location{X: 2750, Y: 3507, Z: 2}
	batch7aSpawn                     = game.Location{X: 2759, Y: 3510, Z: 2}
)

const (
	batch7aNeedKingsRansom = "You need to have completed the King's Ransom Quest to gain access to the Knight Waves."
	batch7aCompleteText    = "I'm afraid not, my liege. Once you have won, you cannot re-enter."
	batch7aMeleeOnlyText   = "Only melee combat is allowed in the Knight Waves Training Ground."
	batch7aNoPrayerText    = "You can't use Prayer in the Knight Waves Training Ground."
	batch7aFinishedText    = "You have defeated all eight knights of the Round Table."
	batch7aTimeoutText     = "The knight has waited long enough and returns to his post."
	batch7aRewardText      = "You gain 20,000 experience in Attack, Strength, Defence and Hitpoints."
	batch7aCrowdedText     = "The training ground is too crowded right now."
)

// batch7aKnight is one wave: cache NPC id and the
// skills its damaging hits drain (Common KNIGHTS, in
// fight order; ids run 4361 down to 4354).
type batch7aKnight struct {
	id     int
	name   string
	drains []int
}

var batch7aKnights = []batch7aKnight{
	{4361, "Sir Bedivere", []int{game.SkillStrength, game.SkillRanged, game.SkillMagic}},
	{4360, "Sir Pelleas", []int{game.SkillDefence}},
	{4359, "Sir Tristram", []int{game.SkillStrength, game.SkillRanged, game.SkillMagic}},
	{4358, "Sir Palomedes", []int{game.SkillAttack, game.SkillRanged, game.SkillMagic}},
	{4357, "Sir Lucan", []int{game.SkillDefence, game.SkillAttack}},
	{4356, "Sir Gawain", []int{game.SkillAttack}},
	{4355, "Sir Kay", []int{game.SkillDefence}},
	{4354, "Sir Lancelot", []int{game.SkillDefence, game.SkillStrength}},
}

// KnightWavesCompleteEvent is the
// "knight-waves:is-complete" query ({ player, complete }
// upstream, complete null until answered): Answered
// distinguishes this plugin's answer from no listener,
// which upstream PrayerUnlocks reads as its King's
// Ransom fallback.
type KnightWavesCompleteEvent struct {
	Player   *game.Player
	Complete bool
	Answered bool
}

// KnightWavesProgressEvent is the
// "knight-waves:progress" query ({ player, progress }
// upstream): the varbit value 0-8, Answered as above.
type KnightWavesProgressEvent struct {
	Player   *game.Player
	Progress int
	Answered bool
}

// KnightWavesCompletedEvent is the
// "knight-waves:completed" notice ({ player } upstream)
// the room emits on the eighth kill; the rewards leg
// answers it.
type KnightWavesCompletedEvent struct {
	Player *game.Player
}

// KnightWavesSquireEvent is the "knight-waves:squire"
// request ({ player, npcId, npc, handled } upstream)
// King's Ransom emits once the quest is complete; the
// squire leg plays the activity transcript and sets
// Handled.
type KnightWavesSquireEvent struct {
	Player  *game.Player
	NpcID   int
	NPC     *game.NPC
	Handled bool
}

// KnightWavesEncountersEvent is the
// "bestiary:encounters" query ({ npcIds } upstream, a
// Set the listener adds to): the playable knight ids.
type KnightWavesEncountersEvent struct {
	NpcIDs map[int]bool
}

// KnightWavesPlugin is the KnightWaves entry (members).
var KnightWavesPlugin = plugins.Plugin{
	Name:        "KnightWaves",
	Description: "Adds the Knight Waves Training Ground: eight Round Table knights, melee-only, and the Chivalry/Piety unlock.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch7a.attach(api)
		api.OnCustomEvent("bestiary:encounters", batch7a.batch7aDescribeEncounters)
		api.PersistAttribute(batch7aWaveAttribute, 0)
		api.PersistAttribute(batch7aRewardAttribute, false)
		api.OnCustomEvent("knight-waves:is-complete", batch7a.batch7aAnswerComplete)
		api.OnCustomEvent("knight-waves:progress", batch7a.batch7aAnswerProgress)
		api.OnCanAttack(batch7a.batch7aCanAttack)
		api.OnPrayerDisabled(batch7a.batch7aNoPrayer)
		batch7a.area = batch7a.batch7aRoomArea()
		api.RegisterArea(batch7a.area)
		api.OnObjectRoute(batch7a.batch7aRouteTrainingDoor)
		api.OnCustomEvent("door:toggle", batch7a.batch7aTrainingDoorToggle)
		api.OnNpcDeath(batch7a.batch7aKnightDied)
		api.OnPlayerDeath(batch7a.batch7aPlayerDied)
		api.OnShouldDropItemsOnDeath(batch7a.batch7aKeepItems)
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				batch7a.batch7aEndSession(event.Player)
			}
		})
		api.OnCombatHitResolved(batch7a.batch7aDrain)
		api.OnCustomEvent("knight-waves:squire", batch7a.batch7aSquireDialogue)
		api.OnCustomEvent("knight-waves:completed", batch7a.batch7aRewards)
	},
}

// --- Common ---

// batch7aKingsRansomComplete asks "quest:is-complete"
// for King's Ransom, reading only an answered true as
// complete (upstream request.complete === true).
func (s *batch7aState) batch7aKingsRansomComplete(player *game.Player) bool {
	request := &game.QuestStateRequest{Player: player, Key: batch7aKingsRansomKey}
	s.emitEvent("quest:is-complete", request)
	return request.Answered && request.Complete
}

// batch7aCompleted is how many knights the player has
// beaten, 0-8 (persisted; float64 after a JSON save
// round-trip).
func batch7aCompleted(player *game.Player) int {
	if player == nil {
		return 0
	}
	count := 0
	switch v := player.GetAttribute(batch7aWaveAttribute).(type) {
	case int:
		count = v
	case int64:
		count = int(v)
	case float64:
		count = int(v)
	}
	return max(0, min(batch7aComplete, count))
}

// batch7aSetCompleted persists the count and mirrors it
// to the client's kr_knightwaves_state varbit.
func (s *batch7aState) batch7aSetCompleted(player *game.Player, value int) int {
	count := max(0, min(batch7aComplete, value))
	player.SetAttribute(batch7aWaveAttribute, count)
	game.SendVarbit(player, s.varbit, count)
	return count
}

func batch7aKnightAt(index int) *batch7aKnight {
	if index < 0 || index >= len(batch7aKnights) {
		return nil
	}
	return &batch7aKnights[index]
}

// batch7aInRoom reports whether the player stands in
// the training room.
func batch7aInRoom(player *game.Player) bool {
	if player == nil {
		return false
	}
	at := player.Location()
	return at.Z == batch7aRoomZ &&
		at.X >= batch7aRoomMinX && at.X <= batch7aRoomMaxX &&
		at.Y >= batch7aRoomMinY && at.Y <= batch7aRoomMaxY
}

func (s *batch7aState) batch7aAnswerComplete(payload any) {
	switch event := payload.(type) {
	case *KnightWavesCompleteEvent:
		if event != nil && event.Player != nil {
			event.Complete = batch7aCompleted(event.Player) >= batch7aComplete
			event.Answered = true
		}
	case map[string]any:
		if player, _ := event["player"].(*game.Player); player != nil {
			event["complete"] = batch7aCompleted(player) >= batch7aComplete
		}
	}
}

func (s *batch7aState) batch7aAnswerProgress(payload any) {
	switch event := payload.(type) {
	case *KnightWavesProgressEvent:
		if event != nil && event.Player != nil {
			event.Progress = batch7aCompleted(event.Player)
			event.Answered = true
		}
	case map[string]any:
		if player, _ := event["player"].(*game.Player); player != nil {
			event["progress"] = batch7aCompleted(player)
		}
	}
}

func (s *batch7aState) batch7aDescribeEncounters(payload any) {
	switch event := payload.(type) {
	case *KnightWavesEncountersEvent:
		if event != nil {
			if event.NpcIDs == nil {
				event.NpcIDs = map[int]bool{}
			}
			for _, knight := range batch7aKnights {
				event.NpcIDs[knight.id] = true
			}
		}
	case map[string]any:
		if ids, _ := event["npcIds"].(map[int]bool); ids != nil {
			for _, knight := range batch7aKnights {
				ids[knight.id] = true
			}
		}
	}
}

// --- Restrictions ---

// batch7aSessionNpcOf returns the player's session when
// npc is their live knight, else nil.
func (s *batch7aState) batch7aSessionNpcOf(player *game.Player, npc *game.NPC) *batch7aSession {
	if player == nil || npc == nil {
		return nil
	}
	if session := s.sessions[player]; session != nil && session.npc == npc {
		return session
	}
	return nil
}

// batch7aCanAttack refuses Ranged and Magic attacks on
// the player's own knight: melee only.
func (s *batch7aState) batch7aCanAttack(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil || event.Method == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	if attacker == nil || !batch7aInRoom(attacker) {
		return
	}
	if s.batch7aSessionNpcOf(attacker, event.Target.AsNPC()) == nil {
		return
	}
	if event.Method.Type() != game.CombatTypeRanged && event.Method.Type() != game.CombatTypeMagic {
		return
	}
	event.Allow = plugins.BoolPtr(false)
	attacker.SendMessage(batch7aMeleeOnlyText)
}

// batch7aNoPrayer disables Prayer inside the room; the
// entry reset also clears anything already lit.
func (s *batch7aState) batch7aNoPrayer(event *plugins.PrayerDisabledEvent) {
	if event == nil || !batch7aInRoom(event.Player) {
		return
	}
	event.Disabled = plugins.BoolPtr(true)
	event.Message = batch7aNoPrayerText
}

// --- Combat ---

// batch7aHit is the resolved-hit surface the drain
// reads (upstream hit.isAccurate / getTotalDamage).
type batch7aHit interface {
	IsAccurate() bool
	TotalDamage() int
}

// batch7aDrain lowers the stats a knight's damaging
// hit drains, by five each, floored at 0.
func (s *batch7aState) batch7aDrain(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	target := event.Target.AsPlayer()
	session := s.batch7aSessionNpcOf(target, event.Attacker.AsNPC())
	if session == nil {
		return
	}
	hit, ok := event.Hit.(batch7aHit)
	if !ok || !hit.IsAccurate() || hit.TotalDamage() <= 0 {
		return
	}
	knight := batch7aKnightAt(session.index)
	if knight == nil || target.Skills() == nil {
		return
	}
	for _, skill := range knight.drains {
		current := target.Skills().CurrentLevel(skill)
		target.Skills().SetCurrentLevel(skill, max(0, current-batch7aDrainPerHit), true)
	}
}

// --- Room ---

func (s *batch7aState) batch7aRoomArea() *game.Area {
	area := game.NewArea("Knight Waves Training Ground", []game.Boundary{
		game.NewBoundary(batch7aRoomMinX, batch7aRoomMaxX, batch7aRoomMinY, batch7aRoomMaxY, batch7aRoomZ),
	})
	area.MusicTrackHook = func(*game.Player) (int, bool) { return batch7aMusic, true }
	area.PostEnterHook = func(actor game.AreaActor) {
		if actor != nil && actor.IsPlayer() {
			if player := actor.AsPlayer(); player != nil {
				s.batch7aEnterRoom(player)
			}
		}
	}
	area.PostLeaveHook = func(actor game.AreaActor, _ bool) {
		if actor != nil && actor.IsPlayer() {
			if player := actor.AsPlayer(); player != nil {
				s.batch7aEndSession(player)
			}
		}
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if actor != nil && actor.IsPlayer() {
			if player := actor.AsPlayer(); player != nil {
				s.batch7aProcess(player)
			}
		}
	}
	return area
}

// batch7aProcess is the area's per-tick leg: the
// five-minute knight timeout, and respawning a knight
// the session is missing (never while paused after a
// timeout, or while the next wave is pending).
func (s *batch7aState) batch7aProcess(player *game.Player) {
	session := s.sessions[player]
	if session == nil || !batch7aInRoom(player) || batch7aCompleted(player) >= batch7aComplete {
		return
	}
	if session.npc != nil && s.batch7aCycle() >= session.deadline {
		s.batch7aRemoveNpc(session)
		session.paused = true
		player.SendMessage(batch7aTimeoutText)
		return
	}
	if session.npc == nil && !session.pendingSpawn && !session.paused &&
		player.Skills() != nil && player.Skills().CurrentLevel(game.SkillHitpoints) > 0 {
		s.batch7aSpawnWave(player, session)
	}
}

// batch7aEject puts the player back beside the squire,
// west of the doors.
func (s *batch7aState) batch7aEject(player *game.Player, message string) {
	if message != "" {
		player.SendMessage(message)
	}
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	player.SetLocation(batch7aOutside)
}

func (s *batch7aState) batch7aEnterRoom(player *game.Player) {
	if !s.batch7aKingsRansomComplete(player) {
		s.batch7aEject(player, batch7aNeedKingsRansom)
		return
	}
	if batch7aCompleted(player) >= batch7aComplete {
		s.batch7aEject(player, batch7aCompleteText)
		return
	}
	if s.sessions[player] != nil {
		return
	}
	session := &batch7aSession{}
	s.sessions[player] = session
	game.DeactivatePrayers(&player.Mobile)
	// Mirror the saved count while the client is in the room.
	game.SendVarbit(player, s.varbit, batch7aCompleted(player))
	s.batch7aSpawnWave(player, session)
}

// batch7aEndSession removes the player's knight and
// forgets the session; the saved wave count is
// untouched.
func (s *batch7aState) batch7aEndSession(player *game.Player) {
	session := s.sessions[player]
	if session == nil {
		return
	}
	delete(s.sessions, player)
	s.batch7aRemoveNpc(session)
}

func (s *batch7aState) batch7aRemoveNpc(session *batch7aSession) {
	npc := session.npc
	session.npc = nil
	if npc == nil || !npc.IsRegistered() || npc.CurrentHitpoints() <= 0 {
		return
	}
	if s.area != nil {
		s.area.Leave(npc, false)
	}
	if s.removeFn != nil {
		s.removeFn(npc)
	} else if s.api != nil {
		s.api.RemoveNpc(npc)
	}
}

// batch7aWallsExist is RegionManager.wallsExist: an
// unnamed loc of shape 0, 1, 2, 3 or 9 on the tile.
func (s *batch7aState) batch7aWallsExist(player *game.Player, loc game.Location) bool {
	if s.wallsFn != nil {
		return s.wallsFn(player, loc)
	}
	if s.api == nil {
		return false
	}
	objects := s.api.GetObjectManager()
	if objects == nil {
		return false
	}
	for _, object := range objects.MapObjectsAt(loc) {
		if object == nil {
			continue
		}
		switch object.Type() {
		case 0, 1, 2, 3, 9:
		default:
			continue
		}
		if def := objects.Definition(object.ID(), player); def != nil &&
			(def.Name() == "" || def.Name() == "null") {
			return true
		}
	}
	return false
}

// batch7aSpawnTile is a free tile near the room's
// centre, if the first choice is blocked.
func (s *batch7aState) batch7aSpawnTile(player *game.Player) game.Location {
	for _, offset := range [][2]int{{0, 0}, {0, 1}, {1, 0}, {-1, 0}, {0, -1}} {
		loc := game.Location{X: batch7aSpawn.X + offset[0], Y: batch7aSpawn.Y + offset[1], Z: batch7aRoomZ}
		if loc.X < batch7aRoomMinX || loc.X > batch7aRoomMaxX ||
			loc.Y < batch7aRoomMinY || loc.Y > batch7aRoomMaxY {
			continue
		}
		if !s.batch7aWallsExist(player, loc) {
			return loc
		}
	}
	return batch7aSpawn
}

func (s *batch7aState) batch7aSpawnWave(player *game.Player, session *batch7aSession) {
	if session.npc != nil {
		return
	}
	session.pendingSpawn = false
	index := batch7aCompleted(player)
	knight := batch7aKnightAt(index)
	if knight == nil {
		return
	}
	tile := s.batch7aSpawnTile(player)
	var npc *game.NPC
	if s.spawnFn != nil {
		npc = s.spawnFn(knight.id, tile, player)
	} else if s.api != nil {
		npc = s.api.SpawnNpc(knight.id, tile, player)
	}
	if npc == nil {
		player.SendMessage(batch7aCrowdedText)
		s.batch7aEndSession(player)
		return
	}
	npc.SetSkipDefaultRespawn(true)
	npc.SetOwner(player)
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	session.index = index
	session.deadline = s.batch7aCycle() + batch7aTimeoutTicks
	session.paused = false
	if s.area != nil {
		s.area.Enter(npc)
	}
	session.npc = npc
	player.SendMessage(fmt.Sprintf("%s steps forward. (Wave %d of %d)", knight.name, index+1, batch7aComplete))
	if s.attackFn != nil {
		s.attackFn(npc, player)
	} else if combat := npc.GetCombat(); combat != nil {
		combat.Attack(&player.Mobile)
	}
}

func (s *batch7aState) batch7aKnightDied(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	// The session whose live knight this is; the tag
	// upstream carries on the NPC is the session here.
	var player *game.Player
	var session *batch7aSession
	for owner, candidate := range s.sessions {
		if candidate.npc == event.NPC {
			player, session = owner, candidate
			break
		}
	}
	if session == nil {
		return
	}
	if s.area != nil {
		s.area.Leave(event.NPC, false)
	}
	session.npc = nil
	beaten := s.batch7aSetCompleted(player, batch7aCompleted(player)+1)
	if beaten >= batch7aComplete {
		player.SendMessage(batch7aFinishedText)
		s.emitEvent("knight-waves:completed", &KnightWavesCompletedEvent{Player: player})
		return
	}
	session.pendingSpawn = true
	s.batch7aLater(2, func() {
		if s.sessions[player] != session || !batch7aInRoom(player) {
			return
		}
		session.pendingSpawn = false
		s.batch7aSpawnWave(player, session)
	})
}

// batch7aPlayerDied: a death in the room is safe —
// Merlin teleports the player back outside with every
// item, and the wave count is kept.
func (s *batch7aState) batch7aPlayerDied(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil || s.sessions[event.Player] == nil {
		return
	}
	s.batch7aEndSession(event.Player)
	event.Handled = true
	s.batch7aEject(event.Player, "")
}

func (s *batch7aState) batch7aKeepItems(event *plugins.ShouldDropItemsOnDeathEvent) {
	if event != nil && event.Player != nil && s.sessions[event.Player] != nil {
		event.ShouldDrop = plugins.BoolPtr(false)
	}
}

// batch7aTrainingDoorY is the door's y when objectID at
// loc is one of the two large training doors, else -1.
func batch7aTrainingDoorY(objectID int, loc game.Location) int {
	if loc.Z != batch7aRoomZ || loc.X != 2751 {
		return -1
	}
	if (objectID == batch7aLargeDoor73 && loc.Y == 3507) ||
		(objectID == batch7aLargeDoor74 && loc.Y == 3508) {
		return loc.Y
	}
	return -1
}

// batch7aRouteTrainingDoor routes a player already
// inside to the room side of the doors.
func (s *batch7aState) batch7aRouteTrainingDoor(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Object == nil {
		return
	}
	if y := batch7aTrainingDoorY(event.ObjectID, event.Object.Location()); y >= 0 &&
		batch7aInRoom(event.Player) {
		destination := game.Location{X: 2753, Y: y, Z: batch7aRoomZ}
		event.Destination = &destination
	}
}

// batch7aTrainingDoorToggle claims the training doors:
// entry checks first, then the player is carried
// across a tick later if they have not moved.
func (s *batch7aState) batch7aTrainingDoorToggle(payload any) {
	var player *game.Player
	var objectID int
	var loc game.Location
	var handled *bool
	switch event := payload.(type) {
	case *doors.DoorToggleEvent:
		if event == nil {
			return
		}
		player, objectID, loc = event.Player, event.ObjectID, event.Location
		handled = &event.Handled
	case map[string]any:
		player, _ = event["player"].(*game.Player)
		objectID, _ = event["objectId"].(int)
		loc, _ = event["location"].(game.Location)
	default:
		return
	}
	y := batch7aTrainingDoorY(objectID, loc)
	if player == nil || y < 0 {
		return
	}
	if handled != nil {
		*handled = true
	} else if event, ok := payload.(map[string]any); ok {
		event["handled"] = true
	}
	inside := batch7aInRoom(player)
	if !inside && !s.batch7aKingsRansomComplete(player) {
		player.SendMessage(batch7aNeedKingsRansom)
		return
	}
	if !inside && batch7aCompleted(player) >= batch7aComplete {
		player.SendMessage(batch7aCompleteText)
		return
	}
	from := player.Location()
	s.batch7aLater(1, func() {
		if !player.IsRegistered() {
			return
		}
		// Do not carry a player who moved or left the
		// room after clicking.
		if player.Location() != from || batch7aInRoom(player) != inside {
			return
		}
		x := 2753
		if inside {
			x = 2751
		}
		player.SetLocation(game.Location{X: x, Y: y, Z: batch7aRoomZ})
	})
}

// --- Squire ---

// batch7aSquireDialogue plays the activity transcript
// that follows King's Ransom's post-quest squire line.
func (s *batch7aState) batch7aSquireDialogue(payload any) {
	var event *KnightWavesSquireEvent
	switch typed := payload.(type) {
	case *KnightWavesSquireEvent:
		event = typed
	case map[string]any:
		player, _ := typed["player"].(*game.Player)
		npcID, _ := typed["npcId"].(int)
		npc, _ := typed["npc"].(*game.NPC)
		event = &KnightWavesSquireEvent{Player: player, NpcID: npcID, NPC: npc}
		defer func() {
			if event.Handled {
				typed["handled"] = true
			}
		}()
	default:
		return
	}
	if event == nil || event.Player == nil || event.NpcID != batch7aSquireID ||
		!s.batch7aKingsRansomComplete(event.Player) {
		return
	}
	variant := "before-completing-the-knight-waves"
	if batch7aCompleted(event.Player) >= batch7aComplete {
		variant = "after-completing-the-knight-waves"
	}
	name := "Squire"
	if s.api != nil {
		if resolved, _, ok := s.api.NpcSpawnInfo(batch7aSquireID, event.Player); ok && resolved != "" {
			name = resolved
		}
	}
	request := &game.StartNamedRequest{
		Player:          event.Player,
		NPC:             event.NPC,
		NPCID:           batch7aSquireID,
		HasNPCID:        true,
		DefinitionName:  name,
		DefinitionID:    batch7aSquireID,
		Variant:         variant,
		VariantPage:     batch7aSquirePage,
		HasVariant:      true,
		VariantIsObject: true,
		Exact:           true,
	}
	s.emitEvent("npc-dialogue:start", request)
	if request.Handled {
		event.Handled = true
	}
}

// --- Rewards ---

// batch7aRewards pays completion once: 20,000 XP in
// Attack, Strength, Defence and Hitpoints, the Camelot
// respawn, and the Chivalry/Piety unlock sync. The
// reward attribute keeps a restart in the middle of
// the final kill from paying twice.
func (s *batch7aState) batch7aRewards(payload any) {
	var player *game.Player
	switch event := payload.(type) {
	case *KnightWavesCompletedEvent:
		if event != nil {
			player = event.Player
		}
	case map[string]any:
		player, _ = event["player"].(*game.Player)
	}
	if player == nil || player.GetAttribute(batch7aRewardAttribute) == true {
		return
	}
	player.SetAttribute(batch7aRewardAttribute, true)
	if skills := player.Skills(); skills != nil {
		for _, skill := range []int{
			game.SkillAttack, game.SkillStrength, game.SkillDefence, game.SkillHitpoints,
		} {
			skills.AddExperiences(skill, batch7aRewardXP)
		}
	}
	player.SendMessage(batch7aRewardText)
	s.emitEvent("respawn-point:grant", &RespawnPointGrantEvent{
		Player: player, Key: batch7aCamelotRespawn, Set: true,
	})
	s.emitEvent("prayer:sync-unlocks", &prayerunlocks.SyncUnlocksEvent{Player: player})
}
