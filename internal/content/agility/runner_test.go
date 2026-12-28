package agility

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// runner_test.go — unit tests for the ObstacleRunner port
// (ObstacleRunner.Agility.js), following the thieving test shape:
// a fake session capturing what content sends, real game.Player
// fixtures, and the run driven tick by tick through execute()
// (plus one TaskManager-driven test proving the 1-interval keyed
// task ticks).

// ---- fake session ----
// Implements game.SessionPort plus the ChatMessageSender,
// varbit, SoundSender and object-animation/merge extensions,
// capturing what content sends.

type fakeSession struct {
	messages   []string
	spam       []string
	varbits    map[int]int
	sounds     []soundSent
	areaSounds []areaSoundSent
	objAnims   []objAnimSent
	merges     []mergeSent
}

type soundSent struct {
	id, loops, delay int
}

type areaSoundSent struct {
	id, x, y, level, radius int
}

type objAnimSent struct {
	objID, x, y, z, objType, objFace, animID int
}

type mergeSent struct {
	objID      int
	startCycle int
	endCycle   int
	minX       int
	minZ       int
	maxX       int
	maxZ       int
}

func (s *fakeSession) SendPacket(packet []byte) {}
func (s *fakeSession) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
}
func (s *fakeSession) SendDestination(x, y int) {}
func (s *fakeSession) SendVarp(id, value int)   {}
func (s *fakeSession) FlushTick(cycle int64) error {
	return nil
}
func (s *fakeSession) Close(code int, reason string) {}
func (s *fakeSession) IsOpen() bool                  { return true }
func (s *fakeSession) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.spam = append(s.spam, message)
}
func (s *fakeSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = make(map[int]int)
	}
	s.varbits[id] = value
}
func (s *fakeSession) GetVarbit(id int) int { return s.varbits[id] }
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundSent{id: soundID, loops: loopType, delay: delay})
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
	s.areaSounds = append(s.areaSounds, areaSoundSent{id: soundID, x: x, y: y, level: level, radius: radius})
}
func (s *fakeSession) SendObjectAnimation(objID, x, y, z, objType, objFace, animID int) {
	s.objAnims = append(s.objAnims, objAnimSent{objID: objID, x: x, y: y, z: z, objType: objType, objFace: objFace, animID: animID})
}
func (s *fakeSession) SendObjectMerge(objID, startCycle, endCycle, minX, minZ, maxX, maxZ int) {
	s.merges = append(s.merges, mergeSent{
		objID:      objID,
		startCycle: startCycle, endCycle: endCycle,
		minX: minX, minZ: minZ, maxX: maxX, maxZ: maxZ,
	})
}

// ---- fake object ----

type fakeObject struct {
	id   int
	loc  game.Location
	typ  int
	face int
}

func (o fakeObject) ID() int                 { return o.id }
func (o fakeObject) Location() game.Location { return o.loc }
func (o fakeObject) Type() int               { return o.typ }
func (o fakeObject) Face() int               { return o.face }

var _ plugins.GameObject = fakeObject{}

// ---- fixtures ----

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 10, true)
	p.Skills().SetMaxLevel(game.SkillHitpoints, 10)
	sess := &fakeSession{}
	p.Session = sess
	return p, sess
}

func newTestShared() *shared {
	s := newShared()
	s.tasks = game.NewTaskManager()
	return s
}

// runFixture starts a run and counts onFinish calls.
type runFixture struct {
	s       *shared
	player  *game.Player
	session *fakeSession
	run     *obstacleRun
	finish  []bool
}

func startRun(t *testing.T, steps []step, opts runOptions) *runFixture {
	t.Helper()
	s := newTestShared()
	p, sess := newTestPlayer("Runner")
	f := &runFixture{s: s, player: p, session: sess}
	if opts.OnFinish == nil {
		opts.OnFinish = func(completed bool) { f.finish = append(f.finish, completed) }
	} else {
		inner := opts.OnFinish
		opts.OnFinish = func(completed bool) {
			f.finish = append(f.finish, completed)
			inner(completed)
		}
	}
	f.run = s.run(stepContext{Player: p}, steps, opts)
	if f.run == nil {
		t.Fatal("run returned nil")
	}
	return f
}

// tick drives the run one game tick.
func (f *runFixture) tick() { f.run.execute() }

// ticks drives the run n game ticks.
func (f *runFixture) ticks(n int) {
	for i := 0; i < n; i++ {
		f.tick()
	}
}

// loc is the package helper in courses.go (loc(x, y, z)).

// ---- step kinds ----

func TestRunnerAnimStep(t *testing.T) {
	f := startRun(t, []step{{kind: stepAnim, animID: 828}}, runOptions{})
	f.tick()
	if anim := f.player.Animation(); anim == nil || anim.ID != 828 {
		t.Fatalf("anim step: got animation %+v, want id 828", anim)
	}
	if !f.run.finished || len(f.finish) != 1 || !f.finish[0] {
		t.Fatalf("anim step: finished=%v onFinish=%v, want finished + [true]", f.run.finished, f.finish)
	}
	if f.run.animatedTick != 1 {
		t.Fatalf("animatedTick=%d, want 1", f.run.animatedTick)
	}
}

func TestRunnerRenderStep(t *testing.T) {
	render := Anim["BALANCE_WALK"]
	f := startRun(t,
		[]step{{kind: stepRender, renderID: &render}, {kind: stepWait, waitTicks: 1}},
		runOptions{})
	f.tick()
	if f.run.renderID == nil || *f.run.renderID != 762 {
		t.Fatalf("render step: renderID=%v, want 762", f.run.renderID)
	}
	if got := f.player.GetAttribute(attrRender); got != 762 {
		t.Fatalf("render step: player attr %v, want 762", got)
	}
	f.ticks(2)
	if f.run.renderID != nil {
		t.Fatalf("after finish: renderID=%v, want nil (restored)", f.run.renderID)
	}
	if got := f.player.GetAttribute(attrRender); got != nil {
		t.Fatalf("after finish: player attr %v, want nil", got)
	}
}

func TestRunnerRenderOption(t *testing.T) {
	render := Anim["BALANCE_WALK"]
	f := startRun(t, []step{{kind: stepWait, waitTicks: 1}}, runOptions{Render: &render})
	if f.run.renderID == nil || *f.run.renderID != 762 {
		t.Fatalf("run render option: renderID=%v, want 762", f.run.renderID)
	}
	f.ticks(2)
	if f.run.renderID != nil {
		t.Fatalf("after finish: renderID=%v, want nil", f.run.renderID)
	}
}

func TestRunnerWalkStep(t *testing.T) {
	path := []game.Location{loc(3201, 3200, 0), loc(3202, 3200, 0), loc(3203, 3200, 0)}
	f := startRun(t, []step{{kind: stepWalk, walk: path}}, runOptions{})
	want := []game.Location{loc(3201, 3200, 0), loc(3202, 3200, 0), loc(3203, 3200, 0), loc(3203, 3200, 0)}
	for i, w := range want {
		f.tick()
		if got := f.player.Location(); got != w {
			t.Fatalf("tick %d: player at %v, want %v", i+1, got, w)
		}
	}
	if !f.run.finished || len(f.finish) != 1 || !f.finish[0] {
		t.Fatalf("walk: finished=%v onFinish=%v, want finished + [true]", f.run.finished, f.finish)
	}
}

func TestRunnerWalkTilesPerTick2(t *testing.T) {
	// A target two tiles away is covered in one tick, the
	// second tile as the run step (ObstacleRunner.Agility.js
	// stepTowards: running = stepped > 0).
	f := startRun(t, []step{{
		kind: stepWalk, walk: []game.Location{loc(3202, 3200, 0)}, walkTilesPerTick: 2,
	}}, runOptions{})
	f.tick()
	if got := f.player.Location(); got != loc(3202, 3200, 0) {
		t.Fatalf("tilesPerTick 2: player at %v after 1 tick, want (3202,3200,0)", got)
	}
	f.tick()
	if !f.run.finished {
		t.Fatalf("tilesPerTick 2: run not finished after the drain tick")
	}
}

func TestRunnerWalkCap64(t *testing.T) {
	path := make([]game.Location, 0, 70)
	for i := 1; i <= 70; i++ {
		path = append(path, loc(3200+i, 3200, 0))
	}
	f := startRun(t, []step{{kind: stepWalk, walk: path}}, runOptions{})
	f.ticks(200)
	if got := f.player.Location(); got != loc(3264, 3200, 0) {
		t.Fatalf("walk cap: player at %v, want (3264,3200,0) — exactly 64 tiles", got)
	}
	if !f.run.finished {
		t.Fatalf("walk cap: run not finished after the path drains")
	}
}

func TestRunnerWalkArriveHook(t *testing.T) {
	called := 0
	hook := func(ctx *stepContext) { called++ }
	f := startRun(t, []step{
		{kind: stepWalk, walk: []game.Location{loc(3201, 3200, 0), loc(3202, 3200, 0)}, walkOnArrive: hook},
		{kind: stepTele, teleTo: loc(3300, 3300, 2)},
	}, runOptions{})
	f.tick()
	if got := f.player.Location(); got != loc(3201, 3200, 0) {
		t.Fatalf("arrive tick 1: player at %v, want (3201,3200,0)", got)
	}
	// Arrival tick: the hook runs and the following tele step
	// plays on the SAME tick (ObstacleRunner.Agility.js
	// advanceWalk: arrive runs the following steps on arrival).
	f.tick()
	if called != 1 {
		t.Fatalf("arrive hook called %d times, want 1", called)
	}
	if got := f.player.Location(); got != loc(3300, 3300, 2) {
		t.Fatalf("arrive tick 2: player at %v, want the tele destination (3300,3300,2)", got)
	}
}

func TestRunnerWalkNoArriveRunsNextTick(t *testing.T) {
	f := startRun(t, []step{
		{kind: stepWalk, walk: []game.Location{loc(3201, 3200, 0), loc(3202, 3200, 0)}},
		{kind: stepTele, teleTo: loc(3300, 3300, 2)},
	}, runOptions{})
	f.ticks(2)
	if got := f.player.Location(); got != loc(3202, 3200, 0) {
		t.Fatalf("no-arrive tick 2: player at %v, want (3202,3200,0)", got)
	}
	f.tick()
	if got := f.player.Location(); got != loc(3300, 3300, 2) {
		t.Fatalf("no-arrive tick 3: player at %v, want the tele destination", got)
	}
}

func TestRunnerMoveExpansion(t *testing.T) {
	steps := expandSteps([]step{{
		kind: stepMove, moveTo: loc(3205, 3200, 0), moveAnim: 2586, moveSpeed: [2]int{0, 30}, moveTicks: 2,
	}})
	if len(steps) != 3 {
		t.Fatalf("move expansion: %d steps, want 3 (start/wait/land)", len(steps))
	}
	if steps[0].st.kind != stepMove || steps[1].st.kind != stepWait || steps[1].st.waitTicks != 2 || !steps[2].land {
		t.Fatalf("move expansion: got kinds %v/%v land=%v, want move/wait(2)/land",
			steps[0].st.kind, steps[1].st.kind, steps[2].land)
	}

	f := startRun(t, []step{{
		kind: stepMove, moveTo: loc(3205, 3200, 0), moveAnim: 2586, moveSpeed: [2]int{0, 30}, moveTicks: 2,
	}}, runOptions{})
	f.tick()
	if fm := f.player.ForceMovement(); fm == nil {
		t.Fatalf("move tick 1: no ForceMovement installed")
	} else {
		if fm.Start != loc(3200, 3200, 0) || fm.Delta != (game.Location{X: 5}) {
			t.Fatalf("move tick 1: ForceMovement start=%v delta=%v, want start (3200,3200,0) delta (5,0)", fm.Start, fm.Delta)
		}
		if fm.Speed != 0 || fm.ReverseSpeed != 30 {
			t.Fatalf("move tick 1: speed=[%d,%d], want [0,30]", fm.Speed, fm.ReverseSpeed)
		}
	}
	if got := f.player.Location(); got != loc(3200, 3200, 0) {
		t.Fatalf("move tick 1: player moved to %v before landing", got)
	}
	f.tick()
	if got := f.player.Location(); got != loc(3200, 3200, 0) {
		t.Fatalf("move tick 2 (wait): player at %v, want still at start", got)
	}
	f.tick()
	if got := f.player.Location(); got != loc(3205, 3200, 0) {
		t.Fatalf("move tick 3 (land): player at %v, want (3205,3200,0)", got)
	}
	if fm := f.player.ForceMovement(); fm != nil {
		t.Fatalf("move tick 3: ForceMovement still set after landing")
	}
	if !f.run.finished || len(f.finish) != 1 || !f.finish[0] {
		t.Fatalf("move: finished=%v onFinish=%v, want finished + [true]", f.run.finished, f.finish)
	}
}

func TestRunnerMoveTicksZeroLeavesLanding(t *testing.T) {
	steps := expandSteps([]step{{
		kind: stepMove, moveTo: loc(3205, 3200, 0), moveTicks: 0,
	}})
	if len(steps) != 1 || steps[0].st.kind != stepMove {
		t.Fatalf("move ticks 0: %d expanded steps, want 1 bare move start", len(steps))
	}
	// The landing is left to a later tele step: with a wait in
	// between, the ForceMovement is still installed after the
	// move tick, and the tele lands (and clears) it.
	f := startRun(t, []step{
		{kind: stepMove, moveTo: loc(3205, 3200, 0), moveTicks: 0},
		{kind: stepWait, waitTicks: 1},
		{kind: stepTele, teleTo: loc(3205, 3200, 0)},
	}, runOptions{})
	f.tick()
	if fm := f.player.ForceMovement(); fm == nil {
		t.Fatalf("move ticks 0: ForceMovement not installed")
	}
	f.tick()
	if got := f.player.Location(); got != loc(3205, 3200, 0) {
		t.Fatalf("move ticks 0: player at %v after the tele, want (3205,3200,0)", got)
	}
	if fm := f.player.ForceMovement(); fm != nil {
		t.Fatalf("move ticks 0: ForceMovement still set after the tele")
	}
}

func TestRunnerMoveTicksDefault(t *testing.T) {
	steps := expandSteps([]step{{
		kind: stepMove, moveTo: loc(3205, 3200, 0), moveTicks: -1,
	}})
	if len(steps) != 3 || steps[1].st.waitTicks != 1 {
		t.Fatalf("move ticks -1: %d steps / wait %d, want 3 steps with a 1-tick wait", len(steps), steps[1].st.waitTicks)
	}
}

func TestRunnerTeleStep(t *testing.T) {
	f := startRun(t, []step{{kind: stepTele, teleTo: loc(3300, 3300, 2)}}, runOptions{})
	f.tick()
	if got := f.player.Location(); got != loc(3300, 3300, 2) {
		t.Fatalf("tele: player at %v, want (3300,3300,2)", got)
	}
}

func TestRunnerTeleOmittedPlaneKeepsPlane(t *testing.T) {
	// Z < 0 is the omitted-plane form: the player's current
	// plane is kept (ObstacleRunner.Agility.js toLocation).
	f := startRun(t, []step{{kind: stepTele, teleTo: game.Location{X: 3300, Y: 3300, Z: -1}}}, runOptions{})
	f.player.SetLocation(loc(3200, 3200, 2))
	f.tick()
	if got := f.player.Location(); got != loc(3300, 3300, 2) {
		t.Fatalf("tele omitted plane: player at %v, want (3300,3300,2)", got)
	}
}

func TestRunnerWaitStep(t *testing.T) {
	f := startRun(t, []step{
		{kind: stepWait, waitTicks: 3},
		{kind: stepTele, teleTo: loc(3300, 3300, 0)},
	}, runOptions{})
	f.ticks(3)
	if got := f.player.Location(); got != loc(3200, 3200, 0) {
		t.Fatalf("wait: player moved to %v before tick 4", got)
	}
	f.tick()
	if got := f.player.Location(); got != loc(3300, 3300, 0) {
		t.Fatalf("wait: player at %v after tick 4, want the tele destination", got)
	}
}

func TestRunnerFaceSteps(t *testing.T) {
	f := startRun(t, []step{{kind: stepFace, faceTo: loc(3200, 3201, 0)}}, runOptions{})
	f.tick()
	if got, ok := f.player.PositionToFace(); !ok || got != loc(3200, 3201, 0) {
		t.Fatalf("face: PositionToFace=%v ok=%v, want (3200,3201,0)", got, ok)
	}

	f2 := startRun(t, []step{{kind: stepFaceDir, faceDir: 1}}, runOptions{})
	f2.tick()
	if got, ok := f2.player.PositionToFace(); !ok || got != loc(3201, 3200, 0) {
		t.Fatalf("faceDir east: PositionToFace=%v ok=%v, want (3201,3200,0)", got, ok)
	}
}

func TestRunnerHitFlat(t *testing.T) {
	f := startRun(t, []step{{kind: stepHit, hitKind: hitFlat, hitFlat: 3}}, runOptions{})
	f.tick()
	f.player.GetCombat().HitQueue().Process(1)
	if got := f.player.Skills().CurrentLevel(game.SkillHitpoints); got != 7 {
		t.Fatalf("hit flat 3: HP=%d, want 7", got)
	}
}

func TestRunnerHitRange(t *testing.T) {
	f := startRun(t, []step{{kind: stepHit, hitKind: hitRange, hitMin: 4, hitMax: 4}}, runOptions{})
	f.tick()
	f.player.GetCombat().HitQueue().Process(1)
	if got := f.player.Skills().CurrentLevel(game.SkillHitpoints); got != 6 {
		t.Fatalf("hit range [4,4]: HP=%d, want 6", got)
	}
}

func TestRunnerHitPercent(t *testing.T) {
	// floor(10*50/100)+1 = 6 damage.
	f := startRun(t, []step{{kind: stepHit, hitKind: hitPercent, hitPercent: 50, hitPlus: 1}}, runOptions{})
	f.tick()
	f.player.GetCombat().HitQueue().Process(1)
	if got := f.player.Skills().CurrentLevel(game.SkillHitpoints); got != 4 {
		t.Fatalf("hit percent 50+1: HP=%d, want 4", got)
	}
}

func TestRunnerHitPercentCapped(t *testing.T) {
	// floor(10*90/100)=9, capped at 3.
	f := startRun(t, []step{{kind: stepHit, hitKind: hitPercent, hitPercent: 90, hitCap: 3}}, runOptions{})
	f.tick()
	f.player.GetCombat().HitQueue().Process(1)
	if got := f.player.Skills().CurrentLevel(game.SkillHitpoints); got != 7 {
		t.Fatalf("hit percent 90 cap 3: HP=%d, want 7", got)
	}
}

func TestRunnerHitZeroDoesNothing(t *testing.T) {
	f := startRun(t, []step{{kind: stepHit, hitKind: hitFlat, hitFlat: 0}}, runOptions{})
	f.tick()
	if got := f.player.Skills().CurrentLevel(game.SkillHitpoints); got != 10 {
		t.Fatalf("hit 0: HP=%d, want 10", got)
	}
}

func TestRunnerMsgKinds(t *testing.T) {
	f := startRun(t, []step{
		{kind: stepMsg, msg: "spam line"},
		{kind: stepMsg, msg: "plain line", msgKind: msgPlain},
		{kind: stepMsg, msg: "box line", msgKind: msgMesbox},
	}, runOptions{})
	f.tick()
	// The mesbox text also lands in the chat history (the
	// thieving mesbox precedent), so spam carries both lines.
	if len(f.session.spam) != 2 || f.session.spam[0] != "spam line" || f.session.spam[1] != "box line" {
		t.Fatalf("msg spam: %v, want [spam line box line]", f.session.spam)
	}
	if len(f.session.messages) != 1 || f.session.messages[0] != "plain line" {
		t.Fatalf("msg plain: %v, want [plain line]", f.session.messages)
	}
	if !f.player.GetDialogueManager().IsActive() {
		t.Fatalf("msg mesbox: no dialogue active")
	}
}

func TestRunnerItemboxAndSay(t *testing.T) {
	f := startRun(t, []step{
		{kind: stepMsg, msg: "You get a mark.", msgKind: msgItembox, msgItem: 11849},
		{kind: stepSay, msg: "Ouch!"},
	}, runOptions{})
	f.tick()
	if !f.player.GetDialogueManager().IsActive() {
		t.Fatalf("msg itembox: no dialogue active")
	}
	if got := f.player.GetForcedChat(); got == nil || *got != "Ouch!" {
		t.Fatalf("say: forced chat %v, want Ouch!", got)
	}
}

func TestRunnerVarbitStep(t *testing.T) {
	f := startRun(t, []step{{kind: stepVarbit, varbitID: 777, varbitValue: 3}}, runOptions{})
	f.tick()
	if got := f.session.varbits[777]; got != 3 {
		t.Fatalf("varbit: varbits[777]=%d, want 3", got)
	}
}

func TestRunnerSoundStep(t *testing.T) {
	f := startRun(t, []step{{kind: stepSound, soundID: 2462, soundLoops: 2, soundDelay: 15}}, runOptions{})
	f.tick()
	if len(f.session.sounds) != 1 || f.session.sounds[0] != (soundSent{id: 2462, loops: 2, delay: 15}) {
		t.Fatalf("sound: %v, want [{2462 2 15}]", f.session.sounds)
	}
}

func TestRunnerSoundLoopsDefaultOne(t *testing.T) {
	f := startRun(t, []step{{kind: stepSound, soundID: 2462}}, runOptions{})
	f.tick()
	if len(f.session.sounds) != 1 || f.session.sounds[0].loops != 1 {
		t.Fatalf("sound default loops: %v, want loops 1", f.session.sounds)
	}
}

func TestRunnerAreaSoundStep(t *testing.T) {
	// Area sounds broadcast through the network player source;
	// install this player as the broadcast list so the fake
	// session receives it.
	p, sess := newTestPlayer("Area")
	game.SetNetworkPlayerSource(func() []*game.Player { return []*game.Player{p} })
	defer game.SetNetworkPlayerSource(nil)
	s := newTestShared()
	run := s.run(stepContext{Player: p}, []step{{
		kind: stepAreaSound, areaSoundID: 2462, areaSoundAt: loc(3200, 3200, 0), areaSoundRadius: 5,
	}}, runOptions{})
	run.execute()
	if len(sess.areaSounds) != 1 || sess.areaSounds[0].id != 2462 {
		t.Fatalf("areaSound: %v, want one sound 2462 at the step tile", sess.areaSounds)
	}
	if sess.areaSounds[0].x != 3200 || sess.areaSounds[0].y != 3200 {
		t.Fatalf("areaSound: at (%d,%d), want (3200,3200)", sess.areaSounds[0].x, sess.areaSounds[0].y)
	}
}

func TestRunnerGfxStep(t *testing.T) {
	f := startRun(t, []step{{kind: stepGfx, gfxID: 123, gfxHeight: 100, gfxDelay: 5}}, runOptions{})
	f.tick()
	if gfx := f.player.Graphic(); gfx == nil || gfx.ID != 123 {
		t.Fatalf("gfx: graphic %+v, want id 123", gfx)
	}
}

func TestRunnerObjAnimStep(t *testing.T) {
	obj := fakeObject{id: 12345, loc: loc(3200, 3200, 0), typ: 10, face: 1}
	s := newTestShared()
	p, sess := newTestPlayer("ObjAnim")
	run := s.run(stepContext{Player: p, Object: obj}, []step{{kind: stepObjAnim, objAnimID: 497}}, runOptions{})
	run.execute()
	if !run.hasObjAnim || run.lastObjAnim != 497 {
		t.Fatalf("objAnim: recorded %d (has=%v), want 497", run.lastObjAnim, run.hasObjAnim)
	}
	if len(sess.objAnims) != 1 || sess.objAnims[0].animID != 497 || sess.objAnims[0].objID != 12345 {
		t.Fatalf("objAnim: sent %v, want one anim 497 for object 12345", sess.objAnims)
	}
}

func TestRunnerObjAnimWithoutObjectRecordsOnly(t *testing.T) {
	f := startRun(t, []step{{kind: stepObjAnim, objAnimID: 497}}, runOptions{})
	f.tick()
	if !f.run.hasObjAnim || f.run.lastObjAnim != 497 {
		t.Fatalf("objAnim without object: recorded %d (has=%v), want 497", f.run.lastObjAnim, f.run.hasObjAnim)
	}
	if len(f.session.objAnims) != 0 {
		t.Fatalf("objAnim without object: sent %v, want nothing (no Go producer)", f.session.objAnims)
	}
}

func TestRunnerMergeStep(t *testing.T) {
	obj := fakeObject{id: 12345, loc: loc(3200, 3200, 0), typ: 10, face: 1}
	s := newTestShared()
	p, sess := newTestPlayer("Merge")
	run := s.run(stepContext{Player: p, Object: obj}, []step{{
		kind: stepMerge,
		// start/end are client cycles (Player.ts:1111), not tiles.
		mergeStartCycle: 12, mergeEndCycle: 34,
		mergeMinX: 3200, mergeMinZ: 0, mergeMaxX: 3205, mergeMaxZ: 0,
	}}, runOptions{})
	run.execute()
	if run.lastMerge == nil || run.lastMerge.StartCycle != 12 || run.lastMerge.EndCycle != 34 {
		t.Fatalf("merge: recorded %+v, want cycles 12..34", run.lastMerge)
	}
	if len(sess.merges) != 1 || sess.merges[0].objID != 12345 || sess.merges[0].startCycle != 12 || sess.merges[0].endCycle != 34 {
		t.Fatalf("merge: sent %v, want one merge for object 12345 with cycles 12..34", sess.merges)
	}
}

func TestRunnerRunStep(t *testing.T) {
	called := 0
	f := startRun(t, []step{{kind: stepRun, run: func(ctx *stepContext) {
		called++
		if ctx.Player == nil {
			t.Error("run step: nil player in context")
		}
	}}}, runOptions{})
	f.tick()
	if called != 1 {
		t.Fatalf("run step: called %d times, want 1", called)
	}
}

// ---- completion ----

func TestRunnerCompleteStepFiresOnceThenContinues(t *testing.T) {
	finishes := []bool{}
	s := newTestShared()
	p, _ := newTestPlayer("Complete")
	run := s.run(stepContext{Player: p}, []step{
		{kind: stepTele, teleTo: loc(3201, 3200, 0)},
		{kind: stepComplete},
		{kind: stepTele, teleTo: loc(3202, 3200, 0)},
	}, runOptions{OnFinish: func(completed bool) { finishes = append(finishes, completed) }})
	run.execute()
	// The outcome fires at {complete}; the later steps still
	// play, and the end does NOT fire onFinish a second time.
	if len(finishes) != 1 || !finishes[0] {
		t.Fatalf("complete step: onFinish=%v, want [true] exactly once", finishes)
	}
	if got := p.Location(); got != loc(3202, 3200, 0) {
		t.Fatalf("complete step: player at %v, want the later tele destination", got)
	}
	if !run.finished {
		t.Fatalf("complete step: run not finished after the end")
	}
}

func TestRunnerOnFinishOnceAtEnd(t *testing.T) {
	f := startRun(t, []step{{kind: stepTele, teleTo: loc(3300, 3300, 0)}}, runOptions{})
	f.tick()
	if len(f.finish) != 1 || !f.finish[0] {
		t.Fatalf("end: onFinish=%v, want [true] exactly once", f.finish)
	}
	// A further tick must not fire it again.
	f.tick()
	if len(f.finish) != 1 {
		t.Fatalf("end: onFinish fired again after finish: %v", f.finish)
	}
}

func TestRunnerDeathMidRunFinishesIncomplete(t *testing.T) {
	f := startRun(t, []step{
		{kind: stepWait, waitTicks: 5},
		{kind: stepTele, teleTo: loc(3300, 3300, 0)},
	}, runOptions{BusyVarbit: true})
	f.tick()
	f.player.Skills().SetCurrentLevel(game.SkillHitpoints, 0, true)
	f.tick()
	if len(f.finish) != 1 || f.finish[0] {
		t.Fatalf("death: onFinish=%v, want [false] exactly once", f.finish)
	}
	if got := f.player.Location(); got != loc(3200, 3200, 0) {
		t.Fatalf("death: player moved to %v after dying mid-run", got)
	}
	if f.s.isBusy(f.player) {
		t.Fatalf("death: player still busy after finishing incomplete")
	}
	if got := f.session.varbits[busyVarbit]; got != 0 {
		t.Fatalf("death: BUSY varbit=%d, want 0", got)
	}
}

func TestRunnerDeregisterMidRunFinishesIncomplete(t *testing.T) {
	f := startRun(t, []step{{kind: stepWait, waitTicks: 5}}, runOptions{})
	f.tick()
	f.player.SetRegistered(false)
	f.tick()
	if len(f.finish) != 1 || f.finish[0] {
		t.Fatalf("deregister: onFinish=%v, want [false] exactly once", f.finish)
	}
}

func TestRunnerStopFinishesIncomplete(t *testing.T) {
	f := startRun(t, []step{{kind: stepWait, waitTicks: 5}}, runOptions{})
	f.tick()
	f.run.stop()
	if len(f.finish) != 1 || f.finish[0] {
		t.Fatalf("stop: onFinish=%v, want [false] exactly once", f.finish)
	}
	if f.s.isBusy(f.player) {
		t.Fatalf("stop: player still busy")
	}
	// A second stop is a no-op.
	f.run.stop()
	if len(f.finish) != 1 {
		t.Fatalf("stop: onFinish fired again: %v", f.finish)
	}
}

// ---- busy lock + varbit ----

func TestRunnerBusyLockAndVarbit(t *testing.T) {
	f := startRun(t, []step{{kind: stepWait, waitTicks: 2}}, runOptions{BusyVarbit: true, Agility: true})
	if !f.s.isBusy(f.player) {
		t.Fatalf("busy: isBusy false right after run start")
	}
	if got := f.session.varbits[busyVarbit]; got != 1 {
		t.Fatalf("busy: BUSY varbit=%d, want 1", got)
	}
	if gen := f.player.MovementQueue().BlockMovementGeneration(); gen == 0 {
		t.Fatalf("busy: movement block never applied (generation 0)")
	}
	f.ticks(3)
	if f.s.isBusy(f.player) {
		t.Fatalf("busy: still busy after the run ended")
	}
	if got := f.session.varbits[busyVarbit]; got != 0 {
		t.Fatalf("busy: BUSY varbit=%d after finish, want 0", got)
	}
}

func TestRunnerNoBusyVarbitWhenNotCourse(t *testing.T) {
	f := startRun(t, []step{{kind: stepWait, waitTicks: 1}}, runOptions{BusyVarbit: false})
	f.ticks(2)
	if _, ok := f.session.varbits[busyVarbit]; ok {
		t.Fatalf("non-course run: BUSY varbit was sent")
	}
	if !f.run.finished {
		t.Fatalf("non-course run: not finished")
	}
}

// ---- completeNow ----

func TestRunnerCompleteNowFastForwards(t *testing.T) {
	f := startRun(t, []step{
		{kind: stepWalk, walk: []game.Location{loc(3201, 3200, 0), loc(3202, 3200, 0), loc(3203, 3200, 0)}},
		{kind: stepTele, teleTo: loc(3300, 3300, 2)},
	}, runOptions{})
	f.tick()
	if got := f.player.Location(); got != loc(3201, 3200, 0) {
		t.Fatalf("completeNow setup: player at %v, want (3201,3200,0)", got)
	}
	f.s.completeNow(f.player)
	if got := f.player.Location(); got != loc(3300, 3300, 2) {
		t.Fatalf("completeNow: player at %v, want the last tele tile (3300,3300,2)", got)
	}
	if len(f.finish) != 1 || !f.finish[0] {
		t.Fatalf("completeNow: onFinish=%v, want [true] (logout fast-forward completes)", f.finish)
	}
	if f.s.isBusy(f.player) {
		t.Fatalf("completeNow: player still busy")
	}
}

func TestRunnerCompleteNowWalkOnly(t *testing.T) {
	f := startRun(t, []step{
		{kind: stepWalk, walk: []game.Location{loc(3201, 3200, 0), loc(3202, 3200, 0)}},
	}, runOptions{})
	f.tick()
	f.s.completeNow(f.player)
	if got := f.player.Location(); got != loc(3202, 3200, 0) {
		t.Fatalf("completeNow walk-only: player at %v, want the last walk tile", got)
	}
}

func TestRunnerCompleteNowWithoutRunIsNoop(t *testing.T) {
	s := newTestShared()
	p, _ := newTestPlayer("NoRun")
	s.completeNow(p)
	completeNow(p)
}

// ---- crossing ----

func TestRunnerIsCrossing(t *testing.T) {
	s := newTestShared()
	p, _ := newTestPlayer("Cross")
	// No run, no hold: not crossing.
	if s.isCrossingAgilityObstacle(p, 10) {
		t.Fatalf("crossing: true with no run and no hold")
	}
	// A busy non-agility run is not a crossing.
	run := s.run(stepContext{Player: p}, []step{{kind: stepWait, waitTicks: 5}}, runOptions{Agility: false})
	if s.isCrossingAgilityObstacle(p, 10) {
		t.Fatalf("crossing: true for a busy non-agility run")
	}
	run.stop()
	// A busy agility run is a crossing.
	run = s.run(stepContext{Player: p}, []step{{kind: stepWait, waitTicks: 5}}, runOptions{Agility: true})
	if !s.isCrossingAgilityObstacle(p, 10) {
		t.Fatalf("crossing: false for a busy agility run")
	}
	run.stop()
	// A hold window crosses until its cycle, then ends.
	s.holdAgilityCrossing(p, 100)
	if !s.isCrossingAgilityObstacle(p, 99) {
		t.Fatalf("crossing: false at cycle 99 of a hold until 100")
	}
	if s.isCrossingAgilityObstacle(p, 100) {
		t.Fatalf("crossing: true at the hold's end cycle 100")
	}
	if s.isCrossingAgilityObstacle(p, 101) {
		t.Fatalf("crossing: true after the hold ended")
	}
	// The package-level helpers use the singleton.
	holdAgilityCrossing(p, 50)
	if !isCrossingAgilityObstacle(p, 49) {
		t.Fatalf("crossing (package): false inside the hold window")
	}
}

// ---- vectors ----

func TestRunnerDirectionBetween(t *testing.T) {
	cases := []struct {
		from, to game.Location
		want     string
	}{
		{loc(0, 0, 0), loc(5, 1, 0), "east"},
		{loc(0, 0, 0), loc(-5, 1, 0), "west"},
		{loc(0, 0, 0), loc(1, 5, 0), "north"},
		{loc(0, 0, 0), loc(1, -5, 0), "south"},
		{loc(0, 0, 0), loc(3, 3, 0), "east"}, // tie goes to x
		{loc(0, 0, 0), loc(-3, -3, 0), "west"},
		{loc(0, 0, 0), loc(0, 0, 0), "east"},
	}
	for _, c := range cases {
		if got := directionBetween(c.from.X, c.from.Y, c.to.X, c.to.Y); got != c.want {
			t.Errorf("directionBetween %v->%v: got %q, want %q", c.from, c.to, got, c.want)
		}
	}
}

func TestRunnerStepTowards(t *testing.T) {
	p, _ := newTestPlayer("Step")
	if !stepTowards(p, loc(3202, 3201, 0), false) {
		t.Fatalf("stepTowards: false moving toward (3202,3201)")
	}
	if got := p.Location(); got != loc(3201, 3201, 0) {
		t.Fatalf("stepTowards: player at %v, want one diagonal tile (3201,3201,0)", got)
	}
	if stepTowards(p, loc(3201, 3201, 0), false) {
		t.Fatalf("stepTowards: true when already on the target")
	}
}

func TestRunnerStartMove(t *testing.T) {
	p, _ := newTestPlayer("Move")
	fm := startMove(p, loc(3205, 3200, 0), 2586, 15, [2]int{0, 0}, 0)
	if fm == nil {
		t.Fatalf("startMove: nil ForceMovement")
	}
	if fm.Start != loc(3200, 3200, 0) || fm.Delta != (game.Location{X: 5}) {
		t.Fatalf("startMove: start=%v delta=%v, want start (3200,3200,0) delta (5,0)", fm.Start, fm.Delta)
	}
	if fm.Speed != 0 || fm.ReverseSpeed != 30 {
		t.Fatalf("startMove: speed=[%d,%d], want the [0,30] default", fm.Speed, fm.ReverseSpeed)
	}
	if fm.Direction != 1 {
		t.Fatalf("startMove: direction=%d, want 1 (east, derived)", fm.Direction)
	}
	if fm.Animation != 2586 {
		t.Fatalf("startMove: animation=%d, want 2586", fm.Animation)
	}
	if p.ForceMovement() != fm {
		t.Fatalf("startMove: ForceMovement not installed on the player")
	}
}

func TestRunnerStartMoveExplicitDir(t *testing.T) {
	p, _ := newTestPlayer("MoveDir")
	fm := startMove(p, loc(3205, 3200, 0), 0, 0, [2]int{10, 40}, 2)
	if fm.Direction != 2 {
		t.Fatalf("startMove explicit dir: direction=%d, want 2 (south) even moving east", fm.Direction)
	}
	if fm.Speed != 10 || fm.ReverseSpeed != 40 {
		t.Fatalf("startMove explicit speed: [%d,%d], want [10,40]", fm.Speed, fm.ReverseSpeed)
	}
}

// ---- entry resolution + task manager ----

func TestRunnerRunEntryStepsFn(t *testing.T) {
	called := false
	s := newTestShared()
	p, _ := newTestPlayer("Entry")
	ob := &obstacleEntry{
		StepsFn: func(ctx *stepContext) []step {
			called = true
			if ctx.Player != p {
				t.Error("StepsFn: wrong player in context")
			}
			return []step{{kind: stepTele, teleTo: loc(3300, 3300, 0)}}
		},
		Steps: []step{{kind: stepTele, teleTo: loc(3100, 3100, 0)}},
	}
	run := s.runEntry(stepContext{Player: p, Obstacle: ob}, runOptions{})
	if run == nil {
		t.Fatal("runEntry returned nil")
	}
	run.execute()
	if !called {
		t.Fatalf("runEntry: StepsFn not called")
	}
	if got := p.Location(); got != loc(3300, 3300, 0) {
		t.Fatalf("runEntry: player at %v, want the StepsFn destination", got)
	}
}

func TestRunnerRunEntryLiteralSteps(t *testing.T) {
	s := newTestShared()
	p, _ := newTestPlayer("EntryLit")
	ob := &obstacleEntry{Steps: []step{{kind: stepTele, teleTo: loc(3300, 3300, 0)}}}
	run := s.runEntry(stepContext{Player: p, Obstacle: ob}, runOptions{})
	run.execute()
	if got := p.Location(); got != loc(3300, 3300, 0) {
		t.Fatalf("runEntry literal: player at %v, want (3300,3300,0)", got)
	}
}

func TestRunnerTicksThroughTaskManager(t *testing.T) {
	s := newTestShared()
	p, _ := newTestPlayer("TM")
	finishes := []bool{}
	run := s.run(stepContext{Player: p}, []step{
		{kind: stepWait, waitTicks: 2},
		{kind: stepTele, teleTo: loc(3300, 3300, 0)},
	}, runOptions{OnFinish: func(completed bool) { finishes = append(finishes, completed) }})
	if run == nil {
		t.Fatal("run returned nil")
	}
	tm := s.taskManager()
	for cycle := int64(1); cycle <= 6 && !run.finished; cycle++ {
		tm.Process(cycle)
	}
	if !run.finished {
		t.Fatalf("task manager: run not finished after 6 Process ticks")
	}
	if got := p.Location(); got != loc(3300, 3300, 0) {
		t.Fatalf("task manager: player at %v, want the tele destination", got)
	}
	if len(finishes) != 1 || !finishes[0] {
		t.Fatalf("task manager: onFinish=%v, want [true] once", finishes)
	}
}
