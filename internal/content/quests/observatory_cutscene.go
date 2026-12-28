package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// The Observatory Quest's closing cutscene
// (Cutscene.ObservatoryQuest.js): the professor fitting
// the new lens, as live plays it when the player first
// climbs from the dungeon into the Observatory after
// handing over the lens (RSProx capture
// 20261110T110141-5ab63b4, rev 242, ticks 1402-1588).
//
//   - The climb fades the screen out a tick after the
//     player reaches the stairs; three ticks later the
//     player is rebuilt into a copy of the Observatory
//     (x 2432-2463, y 3136-3183, every plane, unturned)
//     on 2438,3163 with the cutscene professor (5367) on
//     2439,3161 facing south, the "observatory telescope
//     cutscene" track (368) playing, and the cutscene
//     varbits set.
//   - A message box names the Observatory; its continue
//     starts a slow camera tour round the dome, then a
//     fade to the player and professor at the
//     ground-floor telescope for five lines. The
//     professor scratches his head, walks round it, taps
//     it with a hammer and goes upstairs; the player
//     follows, he fits the lens ("Looking good."), walks
//     round with a screwdriver and cheers.
//   - observatory_cutscene_seen (3838) is set as the last
//     fade starts; three ticks later the player is on
//     the real map at 2438,3163 and the screen fades
//     back in.
//
// Every line's words come from the quest page's
// "entering-the-observatory" transcript; the timeline
// (ticks from each segment's start: the scene's opening,
// then each continue) is the capture's. A logout (or a
// server stop) inside it leaves the player at 2438,3163
// with the scene unseen, so the next climb plays it
// again.
//
// Named gaps: the scene varbits/varps resolve by cache
// gameval name through the runtime seam (fov_clamp,
// draw_distance_max_override,
// option_areasounds_override, areasounds_override); with
// no seam installed they are skipped. Camera moves that
// are not part of a Camera pair send through the session
// camera surface directly, translated into the instance
// copy like the scenes factory's Camera.

const (
	obsCutsceneVariant = "entering-the-observatory"

	// Live copies 4 x 6 zones from 2432,3136; QuestScenes
	// copies a square, so 6 x 6 covers it.
	obsSceneSourceChunkX = 2432 / 8
	obsSceneSourceChunkY = 3136 / 8
	obsSceneSize         = 6

	obsSceneExitKey    = "observatory-quest:scene-exit"
	obsSceneMusicTrack = 368 // "observatory telescope cutscene" (Look to the Stars)
	// Ticks from the climb to the fade, and from the fade
	// to the rebuild (ticks 1414, 1415, 1418).
	obsSceneFadeDelay    = 1
	obsSceneRebuildDelay = 3

	obsProfessorActorID = 5367 // observatory_professor_cutscene
	obsProfessorHeadID  = 5366 // observatory_professor, the chathead live shows
	obsChatHap1         = 567
	obsChatNeu1         = 588

	obsAnimWave        = 863
	obsAnimScratchHead = 6844 // professor_fixing_scope_scratch_head
	obsAnimHammer      = 6847 // professor_fixing_scope_hammer_time
	obsAnimFitLens     = 6848 // professor_fitting_lens
	obsAnimScrewdriver = 6845 // professor_fixing_scope_screw_driver
	obsAnimCheer       = 862
	obsAnimStop        = -1

	obsSoundFixLens     = 3801 // observatory_fix_lens (delay 10)
	obsSoundScrewdriver = 3800 // observatory_screwdriver
)

var (
	obsSceneBounds = []SceneBounds{
		{MinX: 2432, MaxX: 2463, MinY: 3136, MaxY: 3183, Z: 0},
		{MinX: 2432, MaxX: 2463, MinY: 3136, MaxY: 3183, Z: 1},
		{MinX: 2432, MaxX: 2463, MinY: 3136, MaxY: 3183, Z: 2},
	}
	obsSceneExit = game.Location{X: 2438, Y: 3163, Z: 0}
	obsSceneAt   = SourceTile{X: 2438, Y: 3163, Z: 0}
)

// Set with cutscene_status on the rebuild tick and
// cleared on the exit tick (1418, 1584).
var (
	obsSceneVarbits = []struct {
		name  string
		value int
	}{{"fov_clamp", 1}, {"draw_distance_max_override", 1}}
	obsSceneVarps = []struct {
		name  string
		value int
	}{{"option_areasounds_override", 30}, {"areasounds_override", 1}}
)

// The transcript steps by position: 0 is the message
// box, 3-8 the first conversation, 9 and 10 the
// professor's overheads, 11-12 the trip upstairs, 13-16
// the lens and the last adjustment.
const (
	obsStepTitle      = 0
	obsStepHi         = 3
	obsStepHiThere    = 4
	obsStepFinishing  = 5
	obsStepInterrupt  = 6
	obsStepThanks     = 7
	obsStepGetFinish  = 8
	obsStepHmm        = 9
	obsStepTap        = 10
	obsStepUpstairs   = 11
	obsStepRightOh    = 12
	obsStepLens       = 13
	obsStepLooking    = 14
	obsStepAdjustment = 15
	obsStepPaysOff    = 16
)

type obsLine struct {
	step       int
	expression int
	facePlayer bool
	face       *SourceTile
	anim       *int
}

type obsEvent struct {
	tick int
	// fade is "in", "out" or "".
	fade string
	// camera is move+look+rates.
	camera     *[2]CameraTile
	cameraRate CameraRates
	// cameraMove / cameraLook are lone moves.
	cameraMove *CameraTile
	cameraLook *CameraTile
	moveRate   CameraRates
	// upstairs places player and professor.
	upstairsPlayer    *SourceTile
	upstairsProfessor *SourceTile
	upstairsFace      *SourceTile
	walk              []SourceTile
	facePlayer        bool
	face              *SourceTile
	anim              *int
	say               *int
	sound             *[2]int // id, delay
	title             bool
	lines             []obsLine
	seen              bool
	exit              bool
}

func obsInt(v int) *int { return &v }
func obsTile(x, y, z int) *SourceTile {
	return &SourceTile{X: x, Y: y, Z: z}
}

var (
	obsRateFast   = CameraRates{Rate: 100, Rate2: 100}
	obsRateSlow   = CameraRates{Rate: 5, Rate2: 5}
	obsRateSlower = CameraRates{Rate: 3, Rate2: 3}
)

// One segment per continue. line entries chain chatheads
// (the segment after them starts on the last one's
// continue); say is an overhead; walk corners are walked
// a tile a tick.
var obsSegments = [][]obsEvent{
	{
		{tick: 2, camera: &[2]CameraTile{{2458, 3158, 1925}, {2443, 3161, 75}}, cameraRate: obsRateFast},
		{tick: 3, fade: "in", title: true},
	},
	{
		{tick: 0, cameraMove: &CameraTile{2445, 3141, 1925}, moveRate: obsRateSlow},
		{tick: 6, cameraMove: &CameraTile{2432, 3144, 1925}, moveRate: obsRateSlow},
		{tick: 12, cameraMove: &CameraTile{2432, 3181, 1925}, moveRate: obsRateSlow},
		{tick: 18, cameraMove: &CameraTile{2448, 3178, 1800}, moveRate: obsRateSlow},
		{tick: 20, cameraLook: &CameraTile{2439, 3162, 100}, moveRate: obsRateSlow},
		{tick: 26, cameraMove: &CameraTile{2443, 3168, 1000}, moveRate: obsRateSlow},
		{tick: 29, fade: "out"},
		{tick: 34, camera: &[2]CameraTile{{2437, 3157, 425}, {2438, 3162, 75}}, cameraRate: obsRateFast, fade: "in"},
		{tick: 37, lines: []obsLine{
			{step: obsStepHi, expression: obsChatNeu1},
			{step: obsStepHiThere, expression: obsChatHap1, facePlayer: true, anim: obsInt(obsAnimWave)},
			{step: obsStepFinishing, expression: obsChatHap1},
			{step: obsStepInterrupt, expression: obsChatHap1},
			{step: obsStepThanks, expression: obsChatNeu1},
			{step: obsStepGetFinish, expression: obsChatNeu1, face: obsTile(2441, 3161, 0)},
		}},
	},
	{
		{tick: 1, anim: obsInt(obsAnimScratchHead), say: obsInt(obsStepHmm)},
		{tick: 4, anim: obsInt(obsAnimStop)},
		{tick: 5, walk: []SourceTile{{2439, 3159, 0}, {2442, 3159, 0}, {2442, 3162, 0}}},
		{tick: 7, camera: &[2]CameraTile{{2444, 3166, 300}, {2442, 3161, 25}}, cameraRate: obsRateFast},
		{tick: 15, face: obsTile(2441, 3161, 0)},
		{tick: 16, anim: obsInt(obsAnimHammer), say: obsInt(obsStepTap)},
		{tick: 20, anim: obsInt(obsAnimStop)},
		{tick: 21, walk: []SourceTile{{2443, 3162, 0}}},
		{tick: 23, facePlayer: true},
		{tick: 24, lines: []obsLine{
			{step: obsStepUpstairs, expression: obsChatHap1},
			{step: obsStepRightOh, expression: obsChatHap1},
		}},
	},
	{
		{tick: 0, face: obsTile(2444, 3161, 0)},
		{tick: 1, upstairsPlayer: obsTile(2443, 3161, 1),
			upstairsProfessor: obsTile(2443, 3158, 1), upstairsFace: obsTile(2439, 3158, 1),
			camera: &[2]CameraTile{{2438, 3156, 525}, {2441, 3159, 200}}, cameraRate: obsRateFast},
		{tick: 3, walk: []SourceTile{{2439, 3158, 1}, {2439, 3163, 1}}},
		{tick: 7, camera: &[2]CameraTile{{2442, 3156, 600}, {2439, 3162, 25}}, cameraRate: obsRateSlower},
		{tick: 14, say: obsInt(obsStepLens)},
		{tick: 15, anim: obsInt(obsAnimFitLens), sound: &[2]int{obsSoundFixLens, 10}},
		{tick: 24, lines: []obsLine{{step: obsStepLooking, expression: obsChatHap1}}},
	},
	{
		{tick: 2, camera: &[2]CameraTile{{2443, 3156, 375}, {2440, 3162, 25}}, cameraRate: obsRateSlower},
		{tick: 3, walk: []SourceTile{{2439, 3165, 1}, {2442, 3165, 1}, {2442, 3161, 1}}},
		{tick: 6, say: obsInt(obsStepAdjustment)},
		{tick: 15, face: obsTile(2439, 3163, 0)},
		{tick: 16, anim: obsInt(obsAnimScrewdriver), sound: &[2]int{obsSoundScrewdriver, 0}},
		{tick: 20, say: obsInt(obsStepPaysOff)},
		{tick: 23, anim: obsInt(obsAnimCheer)},
		{tick: 26, camera: &[2]CameraTile{{2438, 3166, 600}, {2441, 3162, 25}}, cameraRate: obsRateSlower},
		{tick: 33, seen: true, fade: "out"},
		// The fade in a tick later and the release three
		// after that are exit()'s.
		{tick: 36, exit: true},
	},
}

type obsPlaying struct {
	professor *game.NPC
	segment   int
	exiting   bool
}

type obsCutscene struct {
	quest  *observatoryQuest
	scenes *QuestScenes

	mu      sync.Mutex
	playing map[*game.Player]*obsPlaying
}

func newObsCutscene(o *observatoryQuest, api *plugins.Api) *obsCutscene {
	c := &obsCutscene{quest: o, playing: map[*game.Player]*obsPlaying{}}
	// A server stop inside the copy saves the player
	// there; the exit is kept and restored at login.
	c.scenes = NewQuestScenes(api, SceneOptions{
		OnEnd:             c.sceneEnded,
		RecoveryAttribute: obsSceneExitKey,
	})
	return c
}

func (c *obsCutscene) steps() []struct {
	text     string
	isPlayer bool
	ok       bool
} {
	record := c.quest.rt.transcriptRecord(obsPage)
	if record == nil {
		return nil
	}
	variant := record.Variants[obsCutsceneVariant]
	out := make([]struct {
		text     string
		isPlayer bool
		ok       bool
	}, len(variant))
	for i, step := range variant {
		switch {
		case step.HasPlayer:
			out[i] = struct {
				text     string
				isPlayer bool
				ok       bool
			}{step.PlayerText, true, true}
		case step.HasText:
			out[i] = struct {
				text     string
				isPlayer bool
				ok       bool
			}{step.Text, false, true}
		}
	}
	return out
}

// A transcript step's words, with the player's name for
// "[player name]". Upstream throws when the variant or
// step is missing; here a missing line reads "" and the
// scene still plays (the transcript seam is installed
// by cmd/server, absent in unit fixtures).
func (c *obsCutscene) text(p *game.Player, index int) string {
	steps := c.steps()
	if index < 0 || index >= len(steps) || !steps[index].ok {
		return ""
	}
	words := steps[index].text
	words = strings.ReplaceAll(words, "[player name]", p.GetDisplayName())
	return strings.ReplaceAll(words, "[Player name]", p.GetDisplayName())
}

func (c *obsCutscene) isPlayerStep(index int) bool {
	steps := c.steps()
	return index >= 0 && index < len(steps) && steps[index].isPlayer
}

func (c *obsCutscene) active(p *game.Player) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.playing[p]
	return ok
}

func (c *obsCutscene) sendSceneVars(p *game.Player, on bool) {
	sender := obsSenderOf(p)
	if sender == nil {
		return
	}
	for _, entry := range obsSceneVarbits {
		if id, ok := c.quest.rt.gamevalID("varbit", entry.name); ok {
			value := 0
			if on {
				value = entry.value
			}
			sender.SendVarbit(id, value)
		}
	}
	for _, entry := range obsSceneVarps {
		if id, ok := c.quest.rt.gamevalID("varp", entry.name); ok {
			value := 0
			if on {
				value = entry.value
			}
			if varpSender, ok := p.Session.(interface{ SendVarp(int, int) }); ok {
				varpSender.SendVarp(id, value)
			}
		}
	}
}

// The climb: fade out, then the scene in the
// Observatory's copy.
func (c *obsCutscene) start(p *game.Player) bool {
	c.mu.Lock()
	if _, playing := c.playing[p]; playing || c.scenes.Get(p) != nil {
		c.mu.Unlock()
		return false
	}
	state := &obsPlaying{}
	c.playing[p] = state
	c.mu.Unlock()
	// Held from the climb; cutscene_status and the
	// minimap follow on the rebuild tick.
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	c.scenes.Later(p, obsSceneFadeDelay, func() {
		if !c.isCurrent(p, state) {
			return
		}
		c.scenes.Hold(p)
		c.scenes.Fade(p, true)
	})
	c.scenes.Later(p, obsSceneFadeDelay+obsSceneRebuildDelay, func() {
		if !c.isCurrent(p, state) {
			return
		}
		if !p.IsRegistered() {
			c.mu.Lock()
			delete(c.playing, p)
			c.mu.Unlock()
			return
		}
		music := obsSceneMusicTrack
		at := obsSceneAt
		exit := obsSceneExit
		scene := c.scenes.Open(p, "observatory", obsSceneBounds,
			SceneRules{MusicTrack: &music},
			OpenOptions{
				Instance: &SceneInstance{
					SourceChunkX: obsSceneSourceChunkX,
					SourceChunkY: obsSceneSourceChunkY,
					Size:         obsSceneSize,
				},
				At:   &at,
				Exit: &exit,
			})
		c.scenes.Controls(p, true, true)
		c.sendSceneVars(p, true)
		c.scenes.Face(p, SourceTile{X: 2439, Y: 3161, Z: 0})
		face := SourceTile{X: 2439, Y: 3160, Z: 0}
		state.professor = c.scenes.Actor(scene, obsProfessorActorID,
			SourceTile{X: 2439, Y: 3161, Z: 0}, &face)
		c.runSegment(p, state, scene)
	})
	return true
}

func (c *obsCutscene) isCurrent(p *game.Player, state *obsPlaying) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.playing[p] == state
}

func (c *obsCutscene) runSegment(p *game.Player, state *obsPlaying, scene *Scene) {
	for _, event := range obsSegments[state.segment] {
		event := event
		if event.tick == 0 {
			c.run(p, state, event)
		} else {
			c.scenes.Later(scene, event.tick, func() { c.run(p, state, event) })
		}
	}
}

func (c *obsCutscene) next(p *game.Player, state *obsPlaying) {
	scene := c.scenes.Get(p)
	if !c.isCurrent(p, state) || scene == nil {
		return
	}
	state.segment++
	if state.segment < len(obsSegments) {
		c.runSegment(p, state, scene)
	}
}

func (c *obsCutscene) sourceTile(p *game.Player, tile SourceTile) game.Location {
	if scene := c.scenes.Get(p); scene != nil {
		return c.scenes.TileFor(scene, tile)
	}
	return game.Location{X: tile.X, Y: tile.Y, Z: tile.Z}
}

func (c *obsCutscene) walk(p *game.Player, state *obsPlaying, corners []SourceTile) {
	npc := state.professor
	if npc == nil {
		return
	}
	if queue := npc.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	for _, corner := range corners {
		c.scenes.Walk(npc, corner)
	}
	// The movement coordinator walks an NPC off its home
	// straight back: home is the walk's end.
	npc.SetSpawnPosition(c.sourceTile(p, corners[len(corners)-1]))
}

func (c *obsCutscene) run(p *game.Player, state *obsPlaying, event obsEvent) {
	if !c.isCurrent(p, state) {
		return
	}
	npc := state.professor
	if event.fade != "" {
		c.scenes.Fade(p, event.fade == "out")
	}
	if event.camera != nil {
		c.scenes.Camera(p, event.camera[0], event.camera[1], event.cameraRate)
	}
	if event.cameraMove != nil || event.cameraLook != nil {
		c.cameraMoveLook(p, event)
	}
	if event.upstairsPlayer != nil {
		c.scenes.Place(p, *event.upstairsPlayer)
		if npc != nil {
			// Place moves the scene owner; the professor
			// rides the same translation directly.
			if scene := c.scenes.Get(p); scene != nil {
				at := c.scenes.TileFor(scene, *event.upstairsProfessor)
				moveNPCTo(npc, at)
				npc.SetSpawnPosition(at)
				c.scenes.Face(npc, *event.upstairsFace)
			}
		}
	}
	if len(event.walk) > 0 {
		c.walk(p, state, event.walk)
	}
	if npc != nil && event.facePlayer {
		c.scenes.FaceLocation(npc, p.Location())
	}
	if npc != nil && event.face != nil {
		c.scenes.Face(npc, *event.face)
	}
	if npc != nil && event.anim != nil {
		npc.PerformAnimation(*event.anim, 0)
	}
	if npc != nil && event.say != nil {
		npc.ForceChat(c.text(p, *event.say))
	}
	if event.sound != nil {
		if sender := obsSenderOf(p); sender != nil {
			sender.SendSound(event.sound[0], 1, event.sound[1])
		}
	}
	if event.title {
		c.title(p, state)
	}
	if len(event.lines) > 0 {
		c.lines(p, state, event.lines)
	}
	if event.seen {
		c.quest.cutsceneSeen(p)
	}
	if event.exit {
		c.exit(p, state)
	}
}

func moveNPCTo(npc *game.NPC, at game.Location) {
	npc.SetLocation(at)
	if queue := npc.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
}

// obsCameraSender is the session camera surface.
type obsCameraSender interface {
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
}

func (c *obsCutscene) cameraMoveLook(p *game.Player, event obsEvent) {
	if p.Session == nil {
		return
	}
	sender, ok := p.Session.(obsCameraSender)
	if !ok {
		return
	}
	motion := protocol.CameraMotionRates(event.moveRate.Rate, event.moveRate.Rate2,
		event.moveRate.HeightRelative)
	if event.cameraMove != nil {
		at := c.scenes.TileForMobile(p, SourceTile{X: event.cameraMove.X, Y: event.cameraMove.Y})
		sender.SendCameraMoveTo(at.X, at.Y, event.cameraMove.Height, motion)
	}
	if event.cameraLook != nil {
		at := c.scenes.TileForMobile(p, SourceTile{X: event.cameraLook.X, Y: event.cameraLook.Y})
		sender.SendCameraLookAt(at.X, at.Y, event.cameraLook.Height, motion)
	}
}

// The opening message box; the camera tour starts on its
// continue.
func (c *obsCutscene) title(p *game.Player, state *obsPlaying) {
	// Live's box (tick 1421) colours the first line and
	// breaks after it; the words are the transcript's.
	words := c.text(p, obsStepTitle)
	text := words
	if strings.HasPrefix(words, "~") {
		if end := strings.Index(words[1:], "~"); end >= 0 {
			name := words[:end+2]
			rest := strings.TrimSpace(words[end+2:])
			text = "<col=800000>" + name + "</col><br>" + rest
		}
	}
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, text)).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			c.next(p, state)
		})))
	manager.StartDialogues(chain)
}

// Chatheads the player continues; the next segment
// starts on the last one's continue.
func (c *obsCutscene) lines(p *game.Player, state *obsPlaying, entries []obsLine) {
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	index := 0
	for _, entry := range entries {
		entry := entry
		if entry.facePlayer || entry.face != nil || entry.anim != nil {
			chain.Add(game.NewActionDialogue(index, game.DialogueActionFunc(func() {
				npc := state.professor
				if npc != nil && entry.facePlayer {
					c.scenes.FaceLocation(npc, p.Location())
				}
				if npc != nil && entry.face != nil {
					c.scenes.Face(npc, *entry.face)
				}
				if npc != nil && entry.anim != nil {
					npc.PerformAnimation(*entry.anim, 0)
				}
				manager.Advance()
			})))
			index++
		}
		words := c.text(p, entry.step)
		expression := game.DialogueExpression(entry.expression)
		if c.isPlayerStep(entry.step) {
			chain.Add(game.NewPlayerDialogue(index, words).WithExpression(expression))
		} else {
			chain.Add(game.NewNpcDialogue(index, obsProfessorHeadID, words).
				WithExpression(expression))
		}
		index++
	}
	chain.Add(game.NewActionDialogue(index, game.DialogueActionFunc(func() {
		if sender := obsSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		c.next(p, state)
	})))
	manager.StartDialogues(chain)
}

// Back on the real map, still faded out; the last events
// fade in and let go.
func (c *obsCutscene) exit(p *game.Player, state *obsPlaying) {
	state.exiting = true
	c.scenes.End(p, false)
	p81Move(p, obsSceneExit)
	c.scenes.Controls(p, true, true)
	c.scenes.Later(p, 1, func() { c.scenes.Fade(p, false) })
	c.scenes.Later(p, 4, func() {
		if !c.isCurrent(p, state) {
			return
		}
		c.mu.Lock()
		delete(c.playing, p)
		c.mu.Unlock()
		c.scenes.CloseFade(p)
		c.scenes.Controls(p, false, false)
	})
}

func (c *obsCutscene) sceneEnded(p *game.Player, scene *Scene, logout bool) {
	c.sendSceneVars(p, false)
	c.mu.Lock()
	state := c.playing[p]
	c.mu.Unlock()
	if state == nil || state.exiting {
		return
	}
	// Left early (a logout or a teleport out): the scene
	// is unseen and plays on the next climb.
	c.mu.Lock()
	delete(c.playing, p)
	c.mu.Unlock()
	c.scenes.Cancel(p)
	if !logout {
		c.scenes.CloseFade(p)
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		if sender := obsSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
	}
}
