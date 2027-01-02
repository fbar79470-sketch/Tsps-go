// Ectofuntus: the Port Phasmatys Prayer training fountain
// (Ectofuntus.plugin.js, 25 lines, plus its five units —
// Common, Grinder, Slime, Worship, Disciples, Ectophial —
// upstream commit bfd81e3). Slime from the pool below,
// bonemeal from the grinder above, worship for Prayer XP
// and ecto-tokens, the ghost disciples' token claim and
// bonecrusher, and the ectophial's teleport there.
//
// THE LOOP SHAPE: the prayer precedent — a per-player
// sessions map plus ONE global 1-tick TaskManager task
// (ensureTask / processTick). The task's Action receives
// the world cycle, and each session counts elapsed ticks
// from its start cycle, the Go form of Common.run's
// step(++tick). One session per player: starting a new one
// replaces the old, the Go form of the TS keyed task (a
// walk or a click cancels it — here, a foreign movement
// destination cancels it; see session.foreignDestination).
// The ectophial pour is the exception TS makes too: keyed
// to the player object, movement blocked, not cancellable
// by walk or click.
//
// RESIDUALS (recorded, not silent):
//   - (a) Worship XP truncates tenths (bat bonemeal 21
//     instead of TS's retained 21.2): Go stores whole XP
//     (the prayer award precedent). Recorded in worship.go.
//   - (b) The ectophial refill immunity rides
//     RegisterIncomingDamageModifier, which covers direct
//     hits at impact (ApplyIncomingHitDamage,
//     combat_factory.go:295). Poison/venom pulses bypass
//     that seam: processPoisonEffect queues them with
//     HitQueue.AddPendingDamage, which applies through
//     applyDamage/DecrementHealth without ever calling
//     ApplyIncomingHitDamage — so a poison pulse landing
//     in the refill window still damages. TS covers it
//     with a second hook (combat:damage-apply); Go has no
//     damage-apply seam yet. Recorded in ectophial.go.
//   - (c) The pour's dying check reads hitpoints and
//     Player.IsDying (the bound combatant identity): a
//     player whose identity never bound — one who has
//     not ticked — reads not-dying there, so the
//     hitpoints half carries the abort.
//   - (d) The disciples' bonecrusher variant needs
//     diary:is-complete, which no Go producer answers yet:
//     fail-closed, as TS's complete:false default. The
//     hand-over is unit-tested through SetDiaryIsComplete.
package ectofuntus

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Fixed item ids, read through ItemIdentifiers in TS
// (elvarg/util/ItemIdentifiers.ts at bfd81e3), as TS reads
// them — not gamevals (see tables.go).
const (
	// PotID is ItemIdentifiers.POT (:1844).
	PotID = 1931
	// BucketID is ItemIdentifiers.BUCKET (:1838).
	BucketID = 1925
	// BucketOfSlimeID is ItemIdentifiers.BUCKET_OF_SLIME
	// (:3873).
	BucketOfSlimeID = 4286
	// EctoTokenID is ItemIdentifiers.ECTO_TOKEN (:3869).
	EctoTokenID = 4278
	// EctophialID is ItemIdentifiers.ECTOPHIAL, the full
	// phial (:3842).
	EctophialID = 4251
	// EctophialEmptyID is ItemIdentifiers.ECTOPHIAL_2, the
	// empty phial (:3843).
	EctophialEmptyID = 4252
	// GhostspeakAmuletID is ItemIdentifiers.
	// GHOSTSPEAK_AMULET (:551).
	GhostspeakAmuletID = 552
	// GhostspeakAmulet2ID is ItemIdentifiers.
	// GHOSTSPEAK_AMULET_2 (:3841).
	GhostspeakAmulet2ID = 4250
	// MorytaniaLegs2ID is ItemIdentifiers.MORYTANIA_LEGS_2
	// (:11577). The _2-suffixed 18651-18653 pair is NOT
	// understood by the disciples (Disciples.Ectofuntus.js
	// reads only the 13113-13115 set).
	MorytaniaLegs2ID = 13113
	// MorytaniaLegs3ID is ItemIdentifiers.MORYTANIA_LEGS_3
	// (:11578).
	MorytaniaLegs3ID = 13114
	// MorytaniaLegs4ID is ItemIdentifiers.MORYTANIA_LEGS_4
	// (:11579).
	MorytaniaLegs4ID = 13115
	// BonecrusherID is ItemIdentifiers.BONECRUSHER
	// (:11580).
	BonecrusherID = 13116

	// spamChatType is the chat channel for the units'
	// filterable lines (protocol.ChatTypeSpam, 105 — the
	// game package cannot import protocol, so the literal
	// is used; the prayer precedent).
	spamChatType = 105
)

// ectofuntus is the plugin's per-registration state: the
// TS module-level state (api, the WeakMaps) as struct
// fields. One instance serves the registered Plugin value;
// tests build their own with newEctofuntus.
type ectofuntus struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tables carries the loaded bonemeal rows and resolved
	// ids. Nil until the coordinator installs them
	// (SetTables, before hub Load); nil tables make every
	// handler fall through, the NoCache degradation.
	tables *Tables
	// tasks is the directly-set TaskManager override (unit
	// tests set it); production leaves it nil and resolves
	// through the api instead (the prayer taskManager
	// precedent).
	tasks *game.TaskManager
	// taskScheduled guards ensureTask.
	taskScheduled bool
	// tick is the last world cycle processTick ran on: the
	// worship one-per-tick guard and every session's start
	// cycle read it (TS World.getProcessCycle, paced by
	// the same 1-tick task).
	tick int64
	// randFloat is the Zealot save roll (TS Math.random);
	// tests script it.
	randFloat func() float64
	// randIntn picks the ectophial landing tile; tests
	// script it.
	randIntn func(n int) int
	// diaryIsComplete is the diary:is-complete test seam
	// (SetDiaryIsComplete); production leaves it nil and
	// asks through the hub emit (the herblore precedent).
	diaryIsComplete func(player *game.Player, diary, tier string) (bool, bool)
	// sessions maps each busy player to their active
	// session (the TS keyed TaskManager tasks).
	sessions map[*game.Player]*session
	// lastWorship maps each player to the cycle of their
	// last successful worship (Worship.Ectofuntus.js
	// lastWorship WeakMap).
	lastWorship map[*game.Player]int64
	// refilling holds the players inside the ectophial
	// refill immunity window (Ectophial.Ectofuntus.js
	// refilling WeakSet).
	refilling map[*game.Player]bool
}

// newEctofuntus builds an ectofuntus instance.
func newEctofuntus() *ectofuntus {
	return &ectofuntus{
		randFloat:   rand.Float64,
		randIntn:    rand.IntN,
		sessions:    make(map[*game.Player]*session),
		lastWorship: make(map[*game.Player]int64),
		refilling:   make(map[*game.Player]bool),
	}
}

// shared is the instance behind Plugin; SetTables and
// SetDiaryIsComplete operate on it.
var shared = newEctofuntus()

func init() {
	plugins.Register(Plugin)
}

// SetTables installs the loaded tables for the registered
// Plugin value. cmd/server calls it before hub Load; it
// defaults to nil.
func SetTables(t *Tables) { shared.tables = t }

// TablesInstalled returns the installed tables for the
// registered Plugin value (for tests).
func TablesInstalled() *Tables { return shared.tables }

// SetDiaryIsComplete installs the diary:is-complete
// answerer (a test seam; production answers through the
// hub emit, which no Go producer answers yet).
func SetDiaryIsComplete(f func(player *game.Player, diary, tier string) (bool, bool)) {
	shared.diaryIsComplete = f
}

// Plugin is the registered Ectofuntus plugin value.
var Plugin = shared.plugin()

func (e *ectofuntus) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Ectofuntus",
		Description: "The Ectofuntus in Port Phasmatys: slime, bonemeal, worship, ghost disciple tokens, the ectophial teleport and bonecrusher.",
		Members:     true,
		Register: func(api *plugins.Api) {
			e.api = api
			e.emit = api.EmitCustomEvent
			e.register(api)
		},
	}
}

// register wires the hooks (Ectofuntus.plugin.js register,
// in its order: persisted attributes, the login restore,
// then the five units). Attach-only, per the TS register
// shape. The logout/disconnect session stops are the Go
// form of the TS keyed tasks dying with the player's
// registration.
func (e *ectofuntus) register(api *plugins.Api) {
	api.PersistAttribute(TokensAttribute, 0)
	api.PersistAttribute(GrinderStatusAttribute, 0)
	api.PersistAttribute(GrinderBoneAttribute, 0)
	api.OnPlayerLogin(e.restore)
	e.registerEctophial(api)
	e.registerSlime(api)
	e.registerGrinder(api)
	e.registerWorship(api)
	e.registerDisciples(api)
	e.registerScoreboard239(api)
	api.OnPlayerLogout(e.stopSessionsOnLogout)
	api.OnPlayerDisconnect(e.stopSessionsOnDisconnect)
}

// ---- small helpers (Common.Ectofuntus.js) ----

// emitEvent emits a custom event through the captured emit
// func; a nil emit (before Register) drops the emit (the
// prayer precedent).
func (e *ectofuntus) emitEvent(name string, payload any) {
	if e == nil || e.emit == nil {
		return
	}
	e.emit(name, payload)
}

// spam sends a filterable chatbox line (Common.spam:
// sendTypedMessage(ChatType.SPAM, text)).
func (e *ectofuntus) spam(player *game.Player, text string) {
	if player == nil {
		return
	}
	player.SendTypedMessage(spamChatType, text, "")
}

// mesbox opens a message box (Common.mesbox: a
// StatementDialogue chain entry).
func (e *ectofuntus) mesbox(player *game.Player, text string) {
	game.SendStatementDialogue(player, text, true)
}

// animate plays a seq with a client-side delay
// (Common.animate).
func (e *ectofuntus) animate(player *game.Player, seqID, delay int) {
	if player == nil {
		return
	}
	player.PerformAnimation(seqID, delay)
}

// sound sends a synth with a client-side delay
// (Common.sound: sendSound(id, 1, delay)).
func (e *ectofuntus) sound(player *game.Player, id, delay int) {
	game.SendSoundEffect(player, id, 1, delay, 1)
}

// swap puts toID in fromID's first slot (Common.swap).
func swap(player *game.Player, fromID, toID int) bool {
	if player == nil || player.Inventory() == nil {
		return false
	}
	inv := player.Inventory()
	slot := inv.GetSlotForItemID(fromID)
	if slot < 0 {
		return false
	}
	inv.SetItem(slot, game.NewItem(toID, 1))
	inv.RefreshItems()
	return true
}

// boneName names a bone for the grinder's messages: the
// item definition's name lowercased (Common.boneName).
func boneName(player *game.Player, boneID int) string {
	if player == nil {
		return ""
	}
	return strings.ToLower(player.ItemName(boneID))
}

// hitpoints reads the player's current Hitpoints level, or
// 0 without a skill manager (the prayer helper shape).
func hitpoints(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillHitpoints)
}

// prayerLevel reads the player's max Prayer level (the
// worship pick reads the max, Worship.Ectofuntus.js
// bonemeal).
func prayerLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().MaxLevel(game.SkillPrayer)
}

// ---- sessions ----

// sessionKind is which unit a session drives.
type sessionKind int

const (
	sessionGrinder sessionKind = iota
	sessionSlime
	sessionAnswer
	sessionPour
	sessionManualRefill
)

// session is one player's active timed sequence: the Go
// form of one Common.run task (or, for the pour, of
// Ectophial's own Task). startCycle is the task cycle the
// sequence started on; the step logic reads elapsed ticks
// (cycle - startCycle), Common.run's ++tick.
type session struct {
	player     *game.Player
	kind       sessionKind
	startCycle int64
	// started is set on the session's first processTick,
	// which stamps startCycle from that tick's cycle: the
	// task's cycle counter is the world's (large), while
	// e.tick only advances inside processTick, so stamping
	// at startSession time left the first session after
	// boot with a stale zero startCycle and an elapsed
	// count that never equalled its use tick (the load
	// round silently never ran live; unit tests drove
	// small cycles and could not see it).
	started bool
	// expectedDest is the tile the session itself is
	// walking to (the grinder's current stage tile; for
	// the stationary sequences, the tile the player
	// started on). A queued destination anywhere else is
	// a foreign walk and cancels the session. The pour
	// never checks it (movement is blocked).
	expectedDest game.Location

	// Grinder round (Grinder.Ectofuntus.js round).
	stage   string // "load", "wind" or "fill"
	bone    int    // the round's preferred bone (0 = none)
	hasBone bool
	useAt   int // elapsed tick the stage action runs
	walkAt  int // elapsed tick the step to the next stage starts (-1 = none)
	pourAt  int // elapsed tick the crushed bones pour (-1 = none)

	// Slime fill (Slime.Ectofuntus.js fillBuckets).
	fillAt    int
	animateAt int
	filled    int

	// Answer (Grinder answer): the Status/Empty reply.
	respond func()

	// Pour (Ectophial pour): where the player lands.
	destination game.Location
}

// startSession installs s as the player's session,
// replacing any active one (the TS keyed-task
// replacement). A replaced pour runs its stop cleanup
// first so its movement block and busy varbit never leak.
func (e *ectofuntus) startSession(s *session) {
	if e == nil || s == nil || s.player == nil {
		return
	}
	if old := e.sessions[s.player]; old != nil && old != s && old.kind == sessionPour {
		e.stopPour(old)
	}
	// startCycle is stamped on the first processTick (see
	// the started field); e.tick may be stale here.
	e.sessions[s.player] = s
	e.ensureTask()
}

// stopSession ends the player's session if it is still
// s, running the pour cleanup when s is a pour.
func (e *ectofuntus) stopSession(s *session) {
	if e == nil || s == nil || s.player == nil {
		return
	}
	if e.sessions[s.player] != s {
		return
	}
	delete(e.sessions, s.player)
	if s.kind == sessionPour {
		e.stopPour(s)
	}
}

// stopSessionsOnLogout ends the player's session on
// logout.
func (e *ectofuntus) stopSessionsOnLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if s := e.sessions[event.Player]; s != nil {
		e.stopSession(s)
	}
}

// stopSessionsOnDisconnect ends the player's session on
// disconnect.
func (e *ectofuntus) stopSessionsOnDisconnect(event *plugins.PlayerDisconnectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if s := e.sessions[event.Player]; s != nil {
		e.stopSession(s)
	}
}

// foreignDestination reports whether the player has a
// queued walk destination somewhere the session did not
// send them: a walk (or a click that walks) cancels a
// Common.run sequence, but the grinder round's own steps
// between its stages must not.
func (s *session) foreignDestination() bool {
	if s == nil || s.player == nil || s.player.MovementQueue() == nil {
		return false
	}
	dest, ok := s.player.MovementQueue().GetDestination()
	if !ok {
		return false
	}
	return !dest.Equals(s.expectedDest)
}

// taskManager resolves the world's TaskManager lazily
// (the prayer taskManager precedent).
func (e *ectofuntus) taskManager() *game.TaskManager {
	if e == nil {
		return nil
	}
	if e.api != nil {
		if tm := e.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return e.tasks
}

// ensureTask schedules the 1-tick global EctofuntusTask
// once, on the lazily-resolved TaskManager. Idempotent
// (the prayer ensureTask shape).
func (e *ectofuntus) ensureTask() {
	if e.taskScheduled {
		return
	}
	tm := e.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		e.processTick(cycle)
		return false
	})
	task.Name = "EctofuntusTask"
	tm.Schedule(task)
	e.taskScheduled = true
}

// processTick advances every session one tick. A session
// whose player unregistered or died stops (Common.run's
// guard), except the pour, which stops on death only
// before it lands (Ectophial pour's dying rule). A
// foreign destination cancels the cancellable sequences.
func (e *ectofuntus) processTick(cycle int64) {
	e.tick = cycle
	for _, s := range e.sessions {
		if e.sessions[s.player] != s {
			continue
		}
		if !s.started {
			s.started = true
			s.startCycle = cycle - 1
		}
		elapsed := int(cycle - s.startCycle)
		if s.kind == sessionPour {
			e.stepPour(s, elapsed)
			continue
		}
		if !s.player.IsRegistered() || hitpoints(s.player) <= 0 {
			e.stopSession(s)
			continue
		}
		if s.foreignDestination() {
			e.stopSession(s)
			continue
		}
		switch s.kind {
		case sessionGrinder:
			e.stepGrinder(s, elapsed)
		case sessionSlime:
			e.stepSlime(s, elapsed)
		case sessionAnswer:
			if elapsed >= firstUseTicks {
				s.respond()
				e.stopSession(s)
			}
		case sessionManualRefill:
			e.refill(s.player)
			e.stopSession(s)
		}
	}
}
