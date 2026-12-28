package upstreamdelta

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/prayerunlocks"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch7a-prefixed) ---

type batch7aScheduled struct {
	delay int
	fn    func()
}

type batch7aEmit struct {
	name    string
	payload any
}

type batch7aHarness struct {
	state       *batch7aState
	krComplete  bool
	krAnswered  bool
	cycle       int64
	emits       []batch7aEmit
	scheduled   []batch7aScheduled
	spawned     []*game.NPC
	removed     []*game.NPC
	attacked    []*game.NPC
	spawnFail   bool
	walls       map[game.Location]bool
	transcripts []*game.StartNamedRequest
}

func batch7aNewHarness() *batch7aHarness {
	h := &batch7aHarness{cycle: 1000, krAnswered: true, walls: map[game.Location]bool{}}
	h.state = newBatch7aState()
	h.state.area = h.state.batch7aRoomArea()
	h.state.cycleFn = func() int64 { return h.cycle }
	h.state.emit = func(name string, payload any) {
		h.emits = append(h.emits, batch7aEmit{name, payload})
		switch name {
		case "quest:is-complete":
			if request, ok := payload.(*game.QuestStateRequest); ok && h.krAnswered {
				request.Answered = true
				request.Complete = h.krComplete
			}
		case "npc-dialogue:start":
			if request, ok := payload.(*game.StartNamedRequest); ok {
				h.transcripts = append(h.transcripts, request)
				request.Handled = true
			}
		case "knight-waves:completed":
			// The hub dispatch to the rewards leg.
			h.state.batch7aRewards(payload)
		}
	}
	h.state.spawnFn = func(id int, loc game.Location, _ *game.Player) *game.NPC {
		if h.spawnFail {
			return nil
		}
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		npc.Visible = true
		npc.SetHitpoints(100)
		npc.GetCombat() // bind the combatant identity (AsNPC)
		h.spawned = append(h.spawned, npc)
		return npc
	}
	h.state.removeFn = func(npc *game.NPC) bool {
		h.removed = append(h.removed, npc)
		return true
	}
	h.state.attackFn = func(npc *game.NPC, _ *game.Player) {
		h.attacked = append(h.attacked, npc)
	}
	h.state.scheduleFn = func(delay int, fn func()) {
		h.scheduled = append(h.scheduled, batch7aScheduled{delay, fn})
	}
	h.state.wallsFn = func(_ *game.Player, loc game.Location) bool {
		return h.walls[loc]
	}
	return h
}

// batch7aRunScheduled runs every captured one-shot;
// tasks added while running run next call.
func (h *batch7aHarness) batch7aRunScheduled() {
	pending := h.scheduled
	h.scheduled = nil
	for _, task := range pending {
		task.fn()
	}
}

func (h *batch7aHarness) batch7aEmitsNamed(name string) []any {
	var out []any
	for _, emit := range h.emits {
		if emit.name == name {
			out = append(out, emit.payload)
		}
	}
	return out
}

// batch7aFakeSession adds the destination-flag send the
// movement reset forwards (batch4cSession leaves it to
// the nil embedded port).
type batch7aFakeSession struct {
	*batch4cSession
}

func (s *batch7aFakeSession) SendDestination(_, _ int) {}

func batch7aPlayerAt(loc game.Location) (*game.Player, *batch4cSession) {
	p, sess := batch4cPlayer()
	p.Session = &batch7aFakeSession{sess}
	p.SetLocation(loc)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 99, true)
	return p, sess
}

func batch7aInRoomPlayer() (*game.Player, *batch4cSession) {
	return batch7aPlayerAt(game.Location{X: 2759, Y: 3507, Z: 2})
}

func batch7aHasMessage(sess *batch4cSession, want string) bool {
	for _, message := range sess.messages {
		if message == want {
			return true
		}
	}
	return false
}

// batch7aMethod is a combat method of one type.
type batch7aMethod struct {
	game.BaseCombatMethod
	kind game.CombatType
}

func (m *batch7aMethod) Type() game.CombatType { return m.kind }
func (m *batch7aMethod) Hits(_, _ *game.Mobile) []*game.PendingHit {
	return nil
}

// batch7aFakeHit is a resolved hit.
type batch7aFakeHit struct {
	accurate bool
	damage   int
}

func (h batch7aFakeHit) IsAccurate() bool { return h.accurate }
func (h batch7aFakeHit) TotalDamage() int { return h.damage }

func TestBatch7AMetadataAndTable(t *testing.T) {
	if KnightWavesPlugin.Name != "KnightWaves" || !KnightWavesPlugin.Members {
		t.Errorf("plugin = %+v, want KnightWaves members", KnightWavesPlugin)
	}
	wantIDs := []int{4361, 4360, 4359, 4358, 4357, 4356, 4355, 4354}
	wantNames := []string{"Sir Bedivere", "Sir Pelleas", "Sir Tristram", "Sir Palomedes",
		"Sir Lucan", "Sir Gawain", "Sir Kay", "Sir Lancelot"}
	if len(batch7aKnights) != 8 {
		t.Fatalf("knights = %d, want 8", len(batch7aKnights))
	}
	for i, knight := range batch7aKnights {
		if knight.id != wantIDs[i] || knight.name != wantNames[i] {
			t.Errorf("wave %d = %d %q, want %d %q", i+1, knight.id, knight.name, wantIDs[i], wantNames[i])
		}
	}
	h := batch7aNewHarness()
	encounters := &KnightWavesEncountersEvent{}
	h.state.batch7aDescribeEncounters(encounters)
	if len(encounters.NpcIDs) != 8 {
		t.Errorf("encounters = %v, want the 8 knights", encounters.NpcIDs)
	}
	for _, id := range wantIDs {
		if !encounters.NpcIDs[id] {
			t.Errorf("encounters missing %d", id)
		}
	}
}

func TestBatch7AProgressQueries(t *testing.T) {
	h := batch7aNewHarness()
	p, _ := batch7aInRoomPlayer()
	p.SetAttribute(batch7aWaveAttribute, float64(3)) // JSON save round-trip
	if got := batch7aCompleted(p); got != 3 {
		t.Errorf("completed = %d, want 3", got)
	}
	progress := &KnightWavesProgressEvent{Player: p}
	h.state.batch7aAnswerProgress(progress)
	if !progress.Answered || progress.Progress != 3 {
		t.Errorf("progress = %+v, want answered 3", progress)
	}
	complete := &KnightWavesCompleteEvent{Player: p}
	h.state.batch7aAnswerComplete(complete)
	if !complete.Answered || complete.Complete {
		t.Errorf("complete = %+v, want answered false at 3", complete)
	}
	p.SetAttribute(batch7aWaveAttribute, 99)
	if got := batch7aCompleted(p); got != 8 {
		t.Errorf("completed clamp = %d, want 8", got)
	}
	h.state.batch7aAnswerComplete(complete)
	if !complete.Complete {
		t.Errorf("complete = %+v, want true at 8", complete)
	}
	// The map payload form answers too.
	mapped := map[string]any{"player": p}
	h.state.batch7aAnswerProgress(mapped)
	if mapped["progress"] != 8 {
		t.Errorf("map progress = %v, want 8", mapped["progress"])
	}
}

func TestBatch7AKingsRansomRequired(t *testing.T) {
	for _, tc := range []struct {
		name     string
		answered bool
		complete bool
	}{
		{"answered incomplete", true, false},
		{"unanswered (quest unported)", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := batch7aNewHarness()
			h.krAnswered, h.krComplete = tc.answered, tc.complete
			p, sess := batch7aInRoomPlayer()
			h.state.batch7aEnterRoom(p)
			if p.Location() != batch7aOutside {
				t.Errorf("location = %v, want outside %v", p.Location(), batch7aOutside)
			}
			if !batch7aHasMessage(sess, batch7aNeedKingsRansom) {
				t.Errorf("messages = %v, want the King's Ransom refusal", sess.messages)
			}
			if h.state.sessions[p] != nil || len(h.spawned) != 0 {
				t.Errorf("session/spawns = %v/%d, want none", h.state.sessions[p], len(h.spawned))
			}
		})
	}
}

func TestBatch7AFirstWave(t *testing.T) {
	h := batch7aNewHarness()
	h.krComplete = true
	p, sess := batch7aInRoomPlayer()
	p.SetAttribute(batch7aWaveAttribute, 0)
	h.state.batch7aEnterRoom(p)
	session := h.state.sessions[p]
	if session == nil || session.npc == nil {
		t.Fatalf("session = %+v, want a live knight", session)
	}
	knight := session.npc
	if knight.ID != 4361 || knight.Location() != batch7aSpawn {
		t.Errorf("knight = %d at %v, want 4361 at %v", knight.ID, knight.Location(), batch7aSpawn)
	}
	if knight.Owner() != p || !knight.IsOwnerOnly() {
		t.Errorf("owner/ownerOnly = %v/%v, want the player, owner-only", knight.Owner(), knight.IsOwnerOnly())
	}
	if session.index != 0 || session.deadline != h.cycle+batch7aTimeoutTicks {
		t.Errorf("index/deadline = %d/%d, want 0/%d", session.index, session.deadline, h.cycle+batch7aTimeoutTicks)
	}
	if !batch7aHasMessage(sess, "Sir Bedivere steps forward. (Wave 1 of 8)") {
		t.Errorf("messages = %v, want the wave line", sess.messages)
	}
	if sess.varbits[batch7aVarbitFallback] != 0 {
		t.Errorf("varbit = %v, want 3909=0 mirrored", sess.varbits)
	}
	if len(h.attacked) != 1 || h.attacked[0] != knight {
		t.Errorf("attacked = %v, want the knight attacking", h.attacked)
	}
	// Re-entering with a live session spawns nothing.
	h.state.batch7aEnterRoom(p)
	if len(h.spawned) != 1 {
		t.Errorf("spawns = %d, want 1", len(h.spawned))
	}
}

func TestBatch7ARestrictions(t *testing.T) {
	h := batch7aNewHarness()
	h.krComplete = true
	p, sess := batch7aInRoomPlayer()
	h.state.batch7aEnterRoom(p)
	knight := h.state.sessions[p].npc

	for _, kind := range []game.CombatType{game.CombatTypeRanged, game.CombatTypeMagic} {
		event := &plugins.CanAttackEvent{
			Attacker: &p.Mobile, Target: &knight.Mobile, Method: &batch7aMethod{kind: kind},
		}
		h.state.batch7aCanAttack(event)
		if event.Allow == nil || *event.Allow {
			t.Errorf("canAttack %v allow = %v, want refused", kind, event.Allow)
		}
	}
	if !batch7aHasMessage(sess, batch7aMeleeOnlyText) {
		t.Errorf("messages = %v, want the melee-only refusal", sess.messages)
	}
	melee := &plugins.CanAttackEvent{
		Attacker: &p.Mobile, Target: &knight.Mobile, Method: &batch7aMethod{kind: game.CombatTypeMelee},
	}
	h.state.batch7aCanAttack(melee)
	if melee.Allow != nil {
		t.Errorf("melee allow = %v, want no opinion", *melee.Allow)
	}
	// Another player's knight, and outside the room: no opinion.
	other, _ := batch7aInRoomPlayer()
	foreign := &plugins.CanAttackEvent{
		Attacker: &other.Mobile, Target: &knight.Mobile, Method: &batch7aMethod{kind: game.CombatTypeRanged},
	}
	h.state.batch7aCanAttack(foreign)
	if foreign.Allow != nil {
		t.Errorf("foreign knight allow = %v, want no opinion", *foreign.Allow)
	}

	prayer := &plugins.PrayerDisabledEvent{Player: p, Prayer: game.PrayerProtectFromMelee}
	h.state.batch7aNoPrayer(prayer)
	if prayer.Disabled == nil || !*prayer.Disabled || prayer.Message != batch7aNoPrayerText {
		t.Errorf("prayer = %+v, want disabled with the room line", prayer)
	}
	outside, _ := batch7aPlayerAt(batch7aOutside)
	prayer = &plugins.PrayerDisabledEvent{Player: outside, Prayer: game.PrayerProtectFromMelee}
	h.state.batch7aNoPrayer(prayer)
	if prayer.Disabled != nil {
		t.Errorf("outside prayer disabled = %v, want no opinion", *prayer.Disabled)
	}
}

func TestBatch7ADrain(t *testing.T) {
	h := batch7aNewHarness()
	h.krComplete = true
	p, _ := batch7aInRoomPlayer()
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence,
		game.SkillRanged, game.SkillMagic} {
		p.Skills().SetCurrentLevel(skill, 50, true)
	}
	p.Skills().SetCurrentLevel(game.SkillMagic, 3, true) // floors at 0
	h.state.batch7aEnterRoom(p)
	knight := h.state.sessions[p].npc // Sir Bedivere: Strength, Ranged, Magic

	drain := func(hit batch7aFakeHit) {
		h.state.batch7aDrain(&plugins.CombatHitResolvedEvent{
			Attacker: &knight.Mobile, Target: &p.Mobile, Hit: hit,
		})
	}
	drain(batch7aFakeHit{accurate: false, damage: 10})
	drain(batch7aFakeHit{accurate: true, damage: 0})
	if got := p.Skills().CurrentLevel(game.SkillStrength); got != 50 {
		t.Fatalf("strength after miss/zero = %d, want 50", got)
	}
	drain(batch7aFakeHit{accurate: true, damage: 10})
	for skill, want := range map[int]int{
		game.SkillStrength: 45, game.SkillRanged: 45, game.SkillMagic: 0,
		game.SkillAttack: 50, game.SkillDefence: 50,
	} {
		if got := p.Skills().CurrentLevel(skill); got != want {
			t.Errorf("skill %d = %d, want %d", skill, got, want)
		}
	}
}

func TestBatch7AKillAdvancesWave(t *testing.T) {
	h := batch7aNewHarness()
	h.krComplete = true
	p, sess := batch7aInRoomPlayer()
	h.state.batch7aEnterRoom(p)
	first := h.state.sessions[p].npc
	h.state.batch7aKnightDied(&plugins.NpcDeathEvent{NPC: first, Killer: p})
	if got := batch7aCompleted(p); got != 1 {
		t.Fatalf("completed = %d, want 1", got)
	}
	if sess.varbits[batch7aVarbitFallback] != 1 {
		t.Errorf("varbit = %v, want 3909=1", sess.varbits)
	}
	if len(h.scheduled) != 1 || h.scheduled[0].delay != 2 {
		t.Fatalf("scheduled = %+v, want one 2-tick respawn", h.scheduled)
	}
	h.batch7aRunScheduled()
	session := h.state.sessions[p]
	if session == nil || session.npc == nil || session.npc.ID != 4360 || session.index != 1 {
		t.Fatalf("session = %+v, want Sir Pelleas (4360) at index 1", session)
	}
	if !batch7aHasMessage(sess, "Sir Pelleas steps forward. (Wave 2 of 8)") {
		t.Errorf("messages = %v, want the wave 2 line", sess.messages)
	}
	// A death that is not the session knight is ignored.
	stranger := game.NewNPC(4360, batch7aSpawn)
	h.state.batch7aKnightDied(&plugins.NpcDeathEvent{NPC: stranger})
	if got := batch7aCompleted(p); got != 1 {
		t.Errorf("completed after stranger death = %d, want 1", got)
	}
}

func TestBatch7AEighthKillCompletesAndPaysOnce(t *testing.T) {
	h := batch7aNewHarness()
	h.krComplete = true
	p, sess := batch7aInRoomPlayer()
	p.SetAttribute(batch7aWaveAttribute, 7)
	h.state.batch7aEnterRoom(p)
	knight := h.state.sessions[p].npc
	if knight.ID != 4354 {
		t.Fatalf("knight = %d, want Sir Lancelot 4354", knight.ID)
	}
	before := map[int]int{}
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence, game.SkillHitpoints} {
		before[skill] = p.Skills().Experience(skill)
	}
	h.state.batch7aKnightDied(&plugins.NpcDeathEvent{NPC: knight, Killer: p})
	if got := batch7aCompleted(p); got != 8 {
		t.Fatalf("completed = %d, want 8", got)
	}
	if !batch7aHasMessage(sess, batch7aFinishedText) || !batch7aHasMessage(sess, batch7aRewardText) {
		t.Errorf("messages = %v, want finished + reward lines", sess.messages)
	}
	for skill, xp := range before {
		if gained := p.Skills().Experience(skill) - xp; gained < batch7aRewardXP {
			t.Errorf("skill %d gained %d XP, want at least %d", skill, gained, batch7aRewardXP)
		}
	}
	grants := h.batch7aEmitsNamed("respawn-point:grant")
	if len(grants) != 1 {
		t.Fatalf("respawn grants = %v, want one", grants)
	}
	if grant, ok := grants[0].(*RespawnPointGrantEvent); !ok ||
		grant.Player != p || grant.Key != "camelot" || !grant.Set {
		t.Errorf("grant = %+v, want camelot set for the player", grants[0])
	}
	syncs := h.batch7aEmitsNamed("prayer:sync-unlocks")
	if len(syncs) != 1 {
		t.Fatalf("sync-unlocks = %v, want one", syncs)
	}
	if sync, ok := syncs[0].(*prayerunlocks.SyncUnlocksEvent); !ok || sync.Player != p {
		t.Errorf("sync = %+v, want the typed prayerunlocks payload", syncs[0])
	}
	// Paying again is a no-op.
	xp := p.Skills().Experience(game.SkillAttack)
	h.state.batch7aRewards(&KnightWavesCompletedEvent{Player: p})
	if got := p.Skills().Experience(game.SkillAttack); got != xp {
		t.Errorf("attack XP after second reward = %d, want %d", got, xp)
	}
	// Re-entry is refused.
	p.SetLocation(game.Location{X: 2759, Y: 3507, Z: 2})
	h.state.batch7aEndSession(p)
	h.state.batch7aEnterRoom(p)
	if p.Location() != batch7aOutside || !batch7aHasMessage(sess, batch7aCompleteText) {
		t.Errorf("re-entry location/messages = %v/%v, want ejected with the complete line",
			p.Location(), sess.messages)
	}
}

func TestBatch7ADeathIsSafe(t *testing.T) {
	h := batch7aNewHarness()
	h.krComplete = true
	p, _ := batch7aInRoomPlayer()
	p.SetAttribute(batch7aWaveAttribute, 2)
	h.state.batch7aEnterRoom(p)
	knight := h.state.sessions[p].npc

	keep := &plugins.ShouldDropItemsOnDeathEvent{Player: p}
	h.state.batch7aKeepItems(keep)
	if keep.ShouldDrop == nil || *keep.ShouldDrop {
		t.Errorf("shouldDrop = %v, want false in the room", keep.ShouldDrop)
	}
	death := &plugins.PlayerDeathEvent{Player: p}
	h.state.batch7aPlayerDied(death)
	if !death.Handled {
		t.Error("death not handled, want the safe death claimed")
	}
	if p.Location() != batch7aOutside {
		t.Errorf("location = %v, want outside", p.Location())
	}
	if h.state.sessions[p] != nil || len(h.removed) != 1 || h.removed[0] != knight {
		t.Errorf("session/removed = %v/%v, want session gone, knight removed",
			h.state.sessions[p], h.removed)
	}
	if got := batch7aCompleted(p); got != 2 {
		t.Errorf("completed = %d, want progress kept at 2", got)
	}
}

func TestBatch7ATimeoutPausesUntilReentry(t *testing.T) {
	h := batch7aNewHarness()
	h.krComplete = true
	p, sess := batch7aInRoomPlayer()
	h.state.batch7aEnterRoom(p)
	knight := h.state.sessions[p].npc
	h.cycle += batch7aTimeoutTicks
	h.state.batch7aProcess(p)
	session := h.state.sessions[p]
	if session == nil || session.npc != nil || !session.paused {
		t.Fatalf("session = %+v, want paused with no knight", session)
	}
	if len(h.removed) != 1 || h.removed[0] != knight {
		t.Errorf("removed = %v, want the timed-out knight", h.removed)
	}
	if !batch7aHasMessage(sess, batch7aTimeoutText) {
		t.Errorf("messages = %v, want the timeout line", sess.messages)
	}
	// Paused: process does not respawn.
	h.state.batch7aProcess(p)
	if len(h.spawned) != 1 {
		t.Errorf("spawns = %d, want still 1 while paused", len(h.spawned))
	}
	// Leaving and returning respawns the same wave.
	h.state.batch7aEndSession(p)
	h.state.batch7aEnterRoom(p)
	if len(h.spawned) != 2 || h.spawned[1].ID != 4361 {
		t.Errorf("spawns = %v, want Sir Bedivere again", h.spawned)
	}
}

func TestBatch7ALeaveAndLogoutKeepProgress(t *testing.T) {
	h := batch7aNewHarness()
	h.krComplete = true
	p, _ := batch7aInRoomPlayer()
	p.SetAttribute(batch7aWaveAttribute, 4)
	h.state.batch7aEnterRoom(p)
	h.state.batch7aEndSession(p) // the logout/leave leg
	if h.state.sessions[p] != nil || len(h.removed) != 1 {
		t.Errorf("session/removed = %v/%v, want cleared", h.state.sessions[p], h.removed)
	}
	if got := batch7aCompleted(p); got != 4 {
		t.Errorf("completed = %d, want 4 kept", got)
	}
}

func TestBatch7ATrainingDoors(t *testing.T) {
	h := batch7aNewHarness()
	p, sess := batch7aPlayerAt(batch7aOutside)

	// No King's Ransom: claimed, refused, never carried.
	event := &doors.DoorToggleEvent{Player: p, ObjectID: batch7aLargeDoor73,
		Location: game.Location{X: 2751, Y: 3507, Z: 2}}
	h.state.batch7aTrainingDoorToggle(event)
	if !event.Handled || !batch7aHasMessage(sess, batch7aNeedKingsRansom) {
		t.Errorf("handled/messages = %v/%v, want claimed refusal", event.Handled, sess.messages)
	}
	h.batch7aRunScheduled()
	if p.Location() != batch7aOutside {
		t.Errorf("location = %v, want still outside", p.Location())
	}

	// Allowed: carried to the room side a tick later.
	h.krComplete = true
	event = &doors.DoorToggleEvent{Player: p, ObjectID: batch7aLargeDoor74,
		Location: game.Location{X: 2751, Y: 3508, Z: 2}}
	p.SetLocation(game.Location{X: 2750, Y: 3508, Z: 2})
	h.state.batch7aTrainingDoorToggle(event)
	if !event.Handled || len(h.scheduled) != 1 || h.scheduled[0].delay != 1 {
		t.Fatalf("handled/scheduled = %v/%+v, want claimed with a 1-tick carry", event.Handled, h.scheduled)
	}
	h.batch7aRunScheduled()
	if want := (game.Location{X: 2753, Y: 3508, Z: 2}); p.Location() != want {
		t.Errorf("location = %v, want %v", p.Location(), want)
	}

	// Inside: carried back west; moving first cancels it.
	event = &doors.DoorToggleEvent{Player: p, ObjectID: batch7aLargeDoor74,
		Location: game.Location{X: 2751, Y: 3508, Z: 2}}
	h.state.batch7aTrainingDoorToggle(event)
	p.SetLocation(game.Location{X: 2754, Y: 3508, Z: 2})
	h.batch7aRunScheduled()
	if p.Location().X != 2754 {
		t.Errorf("location = %v, want uncarried after moving", p.Location())
	}
	p.SetLocation(game.Location{X: 2753, Y: 3508, Z: 2})
	h.state.batch7aTrainingDoorToggle(event)
	h.batch7aRunScheduled()
	if want := (game.Location{X: 2751, Y: 3508, Z: 2}); p.Location() != want {
		t.Errorf("location = %v, want %v", p.Location(), want)
	}

	// Not a training door: untouched.
	other := &doors.DoorToggleEvent{Player: p, ObjectID: 1234,
		Location: game.Location{X: 2751, Y: 3507, Z: 2}}
	h.state.batch7aTrainingDoorToggle(other)
	if other.Handled {
		t.Error("foreign door claimed, want untouched")
	}
	// Completed: refused at the door.
	p.SetAttribute(batch7aWaveAttribute, 8)
	p.SetLocation(batch7aOutside)
	done := &doors.DoorToggleEvent{Player: p, ObjectID: batch7aLargeDoor73,
		Location: game.Location{X: 2751, Y: 3507, Z: 2}}
	h.state.batch7aTrainingDoorToggle(done)
	if !done.Handled || !batch7aHasMessage(sess, batch7aCompleteText) {
		t.Errorf("completed door handled/messages = %v/%v", done.Handled, sess.messages)
	}
}

func TestBatch7ADoorRouteInside(t *testing.T) {
	h := batch7aNewHarness()
	p, _ := batch7aInRoomPlayer()
	door := &batch7aFakeObject{id: batch7aLargeDoor73, loc: game.Location{X: 2751, Y: 3507, Z: 2}}
	event := &plugins.ObjectRouteEvent{Player: p, Object: door, ObjectID: batch7aLargeDoor73}
	h.state.batch7aRouteTrainingDoor(event)
	if event.Destination == nil || *event.Destination != (game.Location{X: 2753, Y: 3507, Z: 2}) {
		t.Errorf("destination = %v, want the room side", event.Destination)
	}
	outside, _ := batch7aPlayerAt(batch7aOutside)
	event = &plugins.ObjectRouteEvent{Player: outside, Object: door, ObjectID: batch7aLargeDoor73}
	h.state.batch7aRouteTrainingDoor(event)
	if event.Destination != nil {
		t.Errorf("outside destination = %v, want no override", event.Destination)
	}
}

type batch7aFakeObject struct {
	id  int
	loc game.Location
}

func (o *batch7aFakeObject) ID() int                 { return o.id }
func (o *batch7aFakeObject) Location() game.Location { return o.loc }
func (o *batch7aFakeObject) Type() int               { return 0 }
func (o *batch7aFakeObject) Face() int               { return 0 }

func TestBatch7ASquire(t *testing.T) {
	h := batch7aNewHarness()
	p, _ := batch7aPlayerAt(batch7aOutside)

	// Without King's Ransom, or the wrong NPC: silent.
	event := &KnightWavesSquireEvent{Player: p, NpcID: batch7aSquireID}
	h.state.batch7aSquireDialogue(event)
	h.krComplete = true
	event = &KnightWavesSquireEvent{Player: p, NpcID: 1234}
	h.state.batch7aSquireDialogue(event)
	if len(h.transcripts) != 0 || event.Handled {
		t.Fatalf("transcripts = %v, want none", h.transcripts)
	}

	event = &KnightWavesSquireEvent{Player: p, NpcID: batch7aSquireID}
	h.state.batch7aSquireDialogue(event)
	if !event.Handled || len(h.transcripts) != 1 {
		t.Fatalf("handled/transcripts = %v/%d, want the before variant played", event.Handled, len(h.transcripts))
	}
	request := h.transcripts[0]
	if request.VariantPage != batch7aSquirePage ||
		request.Variant != "before-completing-the-knight-waves" ||
		request.NPCID != batch7aSquireID || !request.Exact {
		t.Errorf("request = %+v, want the squire before-variant", request)
	}

	p.SetAttribute(batch7aWaveAttribute, 8)
	event = &KnightWavesSquireEvent{Player: p, NpcID: batch7aSquireID}
	h.state.batch7aSquireDialogue(event)
	if len(h.transcripts) != 2 ||
		h.transcripts[1].Variant != "after-completing-the-knight-waves" {
		t.Errorf("transcripts = %+v, want the after variant second", h.transcripts)
	}
}

func TestBatch7ASpawnCrowdedAndWalledTile(t *testing.T) {
	h := batch7aNewHarness()
	h.krComplete = true
	h.spawnFail = true
	p, sess := batch7aInRoomPlayer()
	h.state.batch7aEnterRoom(p)
	if h.state.sessions[p] != nil || !batch7aHasMessage(sess, batch7aCrowdedText) {
		t.Errorf("session/messages = %v/%v, want crowded refusal, no session",
			h.state.sessions[p], sess.messages)
	}

	h.spawnFail = false
	h.walls[batch7aSpawn] = true
	h.state.batch7aEnterRoom(p)
	if len(h.spawned) != 1 ||
		h.spawned[0].Location() != (game.Location{X: 2759, Y: 3511, Z: 2}) {
		t.Errorf("spawned = %v, want the free tile north of centre", h.spawned)
	}
}

func TestBatch7AAreaHooks(t *testing.T) {
	h := batch7aNewHarness()
	h.krComplete = true
	area := h.state.area
	if area.GetName() != "Knight Waves Training Ground" {
		t.Errorf("area name = %q", area.GetName())
	}
	if track, ok := area.GetMusicTrack(nil); !ok || track != batch7aMusic {
		t.Errorf("music = %d/%v, want Camelot 104", track, ok)
	}
	p, sess := batch7aInRoomPlayer()
	area.Enter(p)
	if h.state.sessions[p] == nil || len(h.spawned) != 1 {
		t.Fatalf("after area enter session/spawns = %v/%d", h.state.sessions[p], len(h.spawned))
	}
	if !strings.Contains(strings.Join(sess.messages, " "), "Wave 1 of 8") {
		t.Errorf("messages = %v, want wave 1", sess.messages)
	}
	area.Leave(p, false)
	if h.state.sessions[p] != nil || len(h.removed) != 1 {
		t.Errorf("after area leave session/removed = %v/%v", h.state.sessions[p], h.removed)
	}
}
