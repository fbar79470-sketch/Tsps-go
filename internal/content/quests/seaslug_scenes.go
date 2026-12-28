package quests

import (
	"regexp"
	"strings"
	"sync"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Sea Slug's timed moments (seaslug/Scenes.SeaSlug.js,
// 419 lines), as live plays them:
//
//   - The boat repair: the swamp paste goes and the
//     screen fades out; three ticks later a cutscene in
//     a copy of the Witchaven map (8 x 8 chunks from
//     2688,3264, plane 0) shows Holgart in the water
//     (5072) mending the boat under two overhead lines,
//     then the boat afloat (Holgart turns into 5068); a
//     fade back to the real map at 2720,3302.
//   - Kent's grab: the conversation closes, Kent calls
//     "wait!" three ticks later, squashes the slug on
//     the next tick, the two messages two ticks apart,
//     then the slug on the floor and his last line. The
//     player is held all through.
//   - The loose panel: one Kick plays the kick with its
//     first message, the second three ticks later and
//     the third (and the stage) three after that.
//   - The crane: from the controls on its north side, a
//     fade, then a cutscene in a copy of the platform
//     (5 x 5 chunks from 2752,3264): Kennith (5063)
//     climbs out to the crane, the player turns it,
//     Kennith (as 5062) rides it down, and a fade back
//     to the real platform.
//
// The words are the transcript's ("Sea Slug" page): each
// scene plays the steps it needs from it.

const (
	ssSceneExitAttr = "sea-slug:scene-exit"
	// Internal markers appended to a played step list:
	// the runner emits them as actions.
	ssMarkKentGrab = "sea-slug:kent-grab"
	ssMarkKentDone = "sea-slug:kent-done"

	// Boat repair (ticks from the hand-in).
	ssRepairHolgartInWater = 5072
	ssRepairHolgartAfloat  = 5068
	ssRepairSeq            = 4786 // seaslug_boat_repair, delay 45
	ssRepairSound          = 3026 // slug_smear_paste, delay 45
	ssRepairDelay          = 45
	ssRepairOpen           = 3
	ssRepairStart          = 4
	ssRepairDone           = 13
	ssRepairFadeOut        = 17
	ssRepairEnd            = 20

	// Kent's grab.
	ssKentGrabGraphic = 790 // seaslug_slug_squashed
	ssKentGrabSeq     = 4807
	ssKentGrabSound   = 3025 // slug_scoop_slug, delay 10
	ssKentSoundDelay  = 10
	ssKentSlugItemID  = 1466
	ssKentWait        = 3 // ticks from the conversation closing
	ssKentGrabAt      = 1 // ticks from continuing past "wait!"
	ssKentSlooopAt    = 3
	ssKentPullsAt     = 5
	ssKentLastAt      = 7
	ssKentSlooopStep  = "zWzBmj"
	ssKentPullsStep   = "YF5iid"

	// The loose panel.
	ssPanelKickSeq   = 4804 // seaslug_human_kick
	ssPanelKickSound = 3024 // slug_kick_panel

	// The crane (ticks from the fade).
	ssCraneObjectID      = 18327
	ssCraneLoweredID     = 18326 // seaslug_crane2
	ssCraneKennithID     = 5063  // kennith_platform
	ssCraneKennithRiding = 5062  // kennith_cutscene
	ssCraneTurnRightSeq  = 4795  // seaslug_controls_right
	ssCraneRightAnim     = 4796  // seaslug_crane_right
	ssCraneTurnSound     = 3021  // slug_crane_turn, delay 10
	ssCraneTurnLeftSeq   = 4797  // seaslug_controls_left
	ssCraneLowerSound    = 3020  // slug_crane_turn_and_lower, delay 10
	ssCraneSoundDelay    = 10
	ssCraneScrambleStep  = "utnJSh"
	ssCraneBelowStep     = "PGBTE0"
	ssCraneOpen          = 3
	ssCraneActors        = 5
	ssCraneStep          = 6
	ssCraneTurn          = 8
	ssCraneRide          = 13
	ssCraneLower         = 14
	ssCraneFadeOut       = 21
	ssCraneEnd           = 24
	ssCraneBelow         = 25
)

var ssPanelSteps = []string{"vJ1GjP", "NgGUPy", "5u-9os"}
var ssPanelTicks = []int{0, 3, 6}

var (
	ssRepairAt        = SourceTile{X: 2716, Y: 3300, Z: 0}
	ssRepairExit      = game.Location{X: 2720, Y: 3302, Z: 0}
	ssRepairHolgartTo = SourceTile{X: 2719, Y: 3300, Z: 0}
	ssCraneStand      = SourceTile{X: 2772, Y: 3291, Z: 1}
	ssCraneStandTile  = game.Location{X: 2772, Y: 3291, Z: 1}
	ssCraneTile       = SourceTile{X: 2770, Y: 3287, Z: 1}
	ssKennithFrom     = SourceTile{X: 2767, Y: 3289, Z: 1}
	ssKennithStep     = SourceTile{X: 2768, Y: 3289, Z: 1}
	ssKennithOnCrane  = SourceTile{X: 2770, Y: 3289, Z: 1}
)

type ssKentState struct {
	npc     *game.NPC
	npcID   int
	variant string
	phase   string
}

type ssScenes struct {
	q      *seaSlug
	scenes *QuestScenes

	mu   sync.Mutex
	held map[*game.Player]string // player -> hold reason
	kent map[*game.Player]*ssKentState
}

func newSSScenes(q *seaSlug, api *plugins.Api) *ssScenes {
	s := &ssScenes{
		q:    q,
		held: map[*game.Player]string{},
		kent: map[*game.Player]*ssKentState{},
	}
	s.scenes = NewQuestScenes(api, SceneOptions{
		RecoveryAttribute: ssSceneExitAttr,
	})
	return s
}

func (s *ssScenes) steps(variant string) []definition.DialogueStep {
	record := s.q.rt.transcriptRecord(ssPage)
	if record == nil {
		return nil
	}
	return record.Variants[variant]
}

// stepByID finds a step anywhere in a variant, conditions
// included, by its id.
func (s *ssScenes) stepByID(variant, id string) *definition.DialogueStep {
	var find func(list []definition.DialogueStep) *definition.DialogueStep
	find = func(list []definition.DialogueStep) *definition.DialogueStep {
		for i := range list {
			step := &list[i]
			if step.ID == id {
				return step
			}
			if found := find(step.Steps); found != nil {
				return found
			}
			for _, option := range step.Options {
				if found := find(option.Steps); found != nil {
					return found
				}
			}
		}
		return nil
	}
	return find(s.steps(variant))
}

func (s *ssScenes) play(p *game.Player, npcID int, variant string, list []definition.DialogueStep, npc *game.NPC) bool {
	if len(list) == 0 {
		return false
	}
	return s.q.rt.startTranscriptSelect(p, npcID, ssPage, variant, npc,
		func([]definition.DialogueStep) []definition.DialogueStep { return list })
}

func (s *ssScenes) message(p *game.Player, variant, id string) {
	if step := s.stepByID(variant, id); step != nil && step.Text != "" {
		p.SendMessage(step.Text)
	}
}

// hold holds the player still for one scene; each scene
// only ever checks its own hold.
func (s *ssScenes) hold(p *game.Player, on bool, reason string) {
	queue := p.MovementQueue()
	s.mu.Lock()
	if on {
		s.held[p] = reason
	} else {
		delete(s.held, p)
	}
	s.mu.Unlock()
	if queue != nil {
		if on {
			queue.Reset(true)
		}
		queue.SetBlockMovement(on)
	}
}

func (s *ssScenes) heldBy(p *game.Player, reason string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.held[p] == reason
}

func ssSound(p *game.Player, id, delay int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(id, 1, delay)
	}
}

func (s *ssScenes) inScene(p *game.Player, name string) bool {
	scene := s.scenes.Get(p)
	return scene != nil && scene.Name == name
}

func ssOnline(p *game.Player) bool { return p.IsRegistered() }

// ---- the boat repair ----

// boatRepair: live fades out with the hand-in message;
// the cutscene opens three ticks later.
func (s *ssScenes) boatRepair(p *game.Player) {
	if s.scenes.Get(p) != nil {
		return
	}
	s.scenes.Fade(p, true)
	s.scenes.Controls(p, true, false)
	s.scenes.Later(p, ssRepairOpen, func() {
		if ssOnline(p) {
			s.openRepair(p)
		}
	})
}

func (s *ssScenes) openRepair(p *game.Player) {
	exit := ssRepairExit
	scene := s.scenes.Open(p, "boat-repair",
		[]SceneBounds{{MinX: 2688, MaxX: 2751, MinY: 3264, MaxY: 3327, Z: 0}},
		SceneRules{},
		OpenOptions{
			Instance: &SceneInstance{SourceChunkX: 2688 >> 3, SourceChunkY: 3264 >> 3, Size: 8},
			At:       &ssRepairAt,
			Exit:     &exit,
		})
	s.scenes.Controls(p, true, true)
	// Live adds him at 2718,3300 facing south and jumps
	// him to 2719,3300 with the animation the next tick.
	// Our NPC sync sends such a jump as a fresh add, which
	// loses his facing and the animation's tick, so he
	// stands on the work tile from the start (one tile,
	// one tick).
	face := SourceTile{X: ssRepairHolgartTo.X, Y: ssRepairHolgartTo.Y - 1, Z: 0}
	holgart := s.scenes.Actor(scene, ssRepairHolgartInWater, ssRepairHolgartTo, &face)
	ssFaceSouth(holgart)
	at := func(tick int) int { return tick - ssRepairOpen }
	s.scenes.Later(scene, at(ssRepairStart), func() {
		if holgart != nil {
			holgart.PerformAnimation(ssRepairSeq, ssRepairDelay)
		}
		s.overhead(holgart, "talking-to-holgart", 0)
		s.scenes.Camera(p,
			CameraTile{X: 2711, Y: 3292, Height: 500},
			CameraTile{X: 2717, Y: 3299, Height: 200},
			CameraRates{Rate: 100, Rate2: 100})
		s.scenes.Fade(p, false)
		ssSound(p, ssRepairSound, ssRepairDelay)
	})
	s.scenes.Later(scene, at(ssRepairDone), func() {
		s.overhead(holgart, "talking-to-holgart", 1)
		if holgart != nil {
			holgart.SetNpcTransformationID(ssRepairHolgartAfloat)
		}
	})
	s.scenes.Later(scene, at(ssRepairFadeOut), func() { s.scenes.Fade(p, true) })
	s.scenes.Later(scene, at(ssRepairEnd), func() {
		s.scenes.End(p, false)
		p81Move(p, ssRepairExit)
		s.scenes.Later(p, 1, func() { s.scenes.Fade(p, false) })
	})
}

// overhead plays the transcript's overhead lines after
// the hand-in, in order.
func (s *ssScenes) overhead(npc *game.NPC, variant string, index int) {
	step := s.stepByID(variant, "u-qtrY")
	if step == nil || npc == nil {
		return
	}
	var lines []definition.DialogueStep
	for _, nested := range step.Steps {
		if nested.Presentation == "overhead" {
			lines = append(lines, nested)
		}
	}
	if index < len(lines) && lines[index].Text != "" {
		npc.ForceChat(lines[index].Text)
	}
}

// ssFaceSouth keeps live's spawnangle=south when the
// client re-adds the actor after a jump.
func ssFaceSouth(npc *game.NPC) {
	if npc != nil {
		npc.SetFace(game.DirSouth)
	}
}

// ---- Kent pulls the slug off ----

var ssWaitLine = regexp.MustCompile(`\bwait!$`)

func (s *ssScenes) kentGrab(p *game.Player, npc *game.NPC, npcID int, variant string) {
	s.hold(p, true, "kent")
	var wait *definition.DialogueStep
	for i, step := range s.steps(variant) {
		if step.Type == "line" && ssWaitLine.MatchString(step.Text) {
			wait = &s.steps(variant)[i]
			break
		}
	}
	if wait == nil {
		s.kentFinished(p)
		return
	}
	waitStep := *wait
	s.scenes.Later(p, ssKentWait, func() {
		s.mu.Lock()
		_, active := s.kent[p]
		s.mu.Unlock()
		if !active {
			return
		}
		if npc != nil {
			loc := npc.Location()
			p.SetPositionToFace(&loc)
		}
		s.speak(p, "wait", func() bool {
			return s.play(p, npcID, variant, []definition.DialogueStep{
				waitStep, {Type: "action", ID: ssMarkKentGrab},
			}, npc)
		})
	})
}

// speak plays one of Kent's chat phases and watches it: a
// chatbox closed some other way than its marker (a
// teleport resets the dialogue) ends the grab there, so
// the hold never outlives it.
func (s *ssScenes) speak(p *game.Player, phase string, start func() bool) {
	s.mu.Lock()
	kent := s.kent[p]
	if kent != nil {
		kent.phase = phase
	}
	s.mu.Unlock()
	if kent == nil {
		return
	}
	if !start() {
		s.kentFinished(p)
		return
	}
	var watch func()
	watch = func() {
		s.scenes.Later(p, 1, func() {
			s.mu.Lock()
			current := s.kent[p]
			s.mu.Unlock()
			if current == nil || current.phase != phase {
				return
			}
			if s.scenes.ChatOpen(p) {
				watch()
				return
			}
			s.kentFinished(p)
		})
	}
	watch()
}

func (s *ssScenes) kentSquash(p *game.Player, npc *game.NPC, state *ssKentState) {
	s.scenes.Later(p, ssKentGrabAt, func() {
		if npc != nil {
			npc.PerformGraphic(ssKentGrabGraphic, 0, 0)
			npc.PerformAnimation(ssKentGrabSeq, 0)
		}
		ssSound(p, ssKentGrabSound, ssKentSoundDelay)
	})
	s.scenes.Later(p, ssKentSlooopAt, func() { s.message(p, state.variant, ssKentSlooopStep) })
	s.scenes.Later(p, ssKentPullsAt, func() { s.message(p, state.variant, ssKentPullsStep) })
	s.scenes.Later(p, ssKentLastAt, func() {
		s.dropSlug(p)
		list := s.steps(state.variant)
		from := -1
		for i, step := range list {
			if step.ID == ssKentPullsStep {
				from = i
				break
			}
		}
		var rest []definition.DialogueStep
		if from >= 0 {
			rest = append(rest, list[from+1:]...)
		}
		rest = append(rest, definition.DialogueStep{Type: "action", ID: ssMarkKentDone})
		s.speak(p, "last", func() bool {
			return s.play(p, state.npcID, state.variant, rest, npc)
		})
	})
}

func (s *ssScenes) kentFinished(p *game.Player) {
	s.mu.Lock()
	delete(s.kent, p)
	s.mu.Unlock()
	if s.heldBy(p, "kent") {
		s.hold(p, false, "kent")
	}
}

// dropSlug drops the squashed slug on the player's tile
// for them only.
func (s *ssScenes) dropSlug(p *game.Player) {
	if manager := s.q.api.GetItemOnGroundManager(); manager != nil {
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, p.Username, p.Location(),
			ssKentSlugItemID, 1, nil, false, -1, false, nil))
	}
}

// marker runs the two internal markers the grab plays
// through the transcript runner.
func (s *ssScenes) marker(event *game.NpcDialogueActionEvent) bool {
	if event.StepID == ssMarkKentGrab {
		event.Handled = true
		event.End = true
		s.mu.Lock()
		state := s.kent[event.Player]
		if state != nil {
			state.phase = "squash"
		}
		s.mu.Unlock()
		if state != nil {
			npc := event.NPC
			if npc == nil {
				npc = state.npc
			}
			s.kentSquash(event.Player, npc, state)
		}
		return true
	}
	if event.StepID == ssMarkKentDone {
		event.Handled = true
		event.End = true
		s.mu.Lock()
		_, active := s.kent[event.Player]
		s.mu.Unlock()
		if active {
			s.kentFinished(event.Player)
		}
		return true
	}
	return false
}

// startKent runs from the closing "Kent notices a sea
// slug in your torso." action of his first talk.
func (s *ssScenes) startKent(p *game.Player, npc *game.NPC, npcID int, variant string) {
	s.mu.Lock()
	s.kent[p] = &ssKentState{npc: npc, npcID: npcID, variant: variant}
	s.mu.Unlock()
	s.kentGrab(p, npc, npcID, variant)
}

// ---- the loose panel ----

func (s *ssScenes) kickPanel(p *game.Player) {
	if s.heldBy(p, "kick") {
		return
	}
	s.hold(p, true, "kick")
	p.PerformAnimation(ssPanelKickSeq, 0)
	ssSound(p, ssPanelKickSound, 0)
	for index, id := range ssPanelSteps {
		fire := func() {
			s.message(p, "freeing-kennith", id)
			if index == len(ssPanelSteps)-1 {
				if s.heldBy(p, "kick") {
					s.hold(p, false, "kick")
				}
				s.q.advance(p, ssStageKennithNeedsEscape, ssStagePanelOpened)
			}
		}
		if ssPanelTicks[index] == 0 {
			fire()
		} else {
			s.scenes.Later(p, ssPanelTicks[index], fire)
		}
	}
}

// ---- the crane ----

// crane: live turns to the crane, steps onto its
// controls the next tick and fades the tick after.
func (s *ssScenes) crane(p *game.Player) {
	if s.scenes.Get(p) != nil || s.heldBy(p, "crane") {
		return
	}
	s.hold(p, true, "crane")
	queue := p.MovementQueue()
	if queue != nil {
		queue.SetBlockMovement(false)
		queue.AddSteps(ssCraneStandTile)
	}
	s.scenes.Later(p, 2, func() {
		if !s.heldBy(p, "crane") {
			return
		}
		s.mu.Lock()
		delete(s.held, p)
		s.mu.Unlock()
		s.scenes.Fade(p, true)
		s.scenes.Controls(p, true, false)
		s.scenes.Later(p, ssCraneOpen, func() {
			if ssOnline(p) {
				s.openCrane(p)
			}
		})
	})
}

func (s *ssScenes) openCrane(p *game.Player) {
	exit := ssCraneStandTile
	scene := s.scenes.Open(p, "crane",
		[]SceneBounds{{MinX: 2752, MaxX: 2791, MinY: 3264, MaxY: 3303, Z: 1}},
		SceneRules{},
		OpenOptions{
			Instance: &SceneInstance{SourceChunkX: 2752 >> 3, SourceChunkY: 3264 >> 3, Size: 5},
			At:       &ssCraneStand,
			Exit:     &exit,
		})
	s.scenes.Controls(p, true, true)
	if step := s.stepByID("freeing-kennith-using-the-crane", ssCraneScrambleStep); step != nil {
		s.box(p, step.Text, false)
	}
	at := func(tick int) int { return tick - ssCraneOpen }
	var kennith *game.NPC
	s.scenes.Later(scene, at(ssCraneActors), func() {
		face := SourceTile{X: ssKennithFrom.X, Y: ssKennithFrom.Y - 1, Z: ssKennithFrom.Z}
		kennith = s.scenes.Actor(scene, ssCraneKennithID, ssKennithFrom, &face)
		ssFaceSouth(kennith)
		s.scenes.Camera(p,
			CameraTile{X: 2772, Y: 3297, Height: 900},
			CameraTile{X: 2768, Y: 3288, Height: 100},
			CameraRates{Rate: 100, Rate2: 100})
		s.scenes.Fade(p, false)
	})
	s.scenes.Later(scene, at(ssCraneStep), func() {
		if kennith != nil {
			kennith.SetLocation(s.scenes.TileFor(scene, ssKennithStep))
		}
		s.scenes.Camera(p,
			CameraTile{X: 2768, Y: 3297, Height: 900},
			CameraTile{X: 2770, Y: 3289, Height: 100},
			CameraRates{Rate: 3, Rate2: 3})
	})
	s.scenes.Later(scene, at(ssCraneTurn), func() {
		p.PerformAnimation(ssCraneTurnRightSeq, 0)
		if sender := p81SenderOf(p); sender != nil {
			tile := s.scenes.TileFor(scene, ssCraneTile)
			sender.SendObjectAnimation(ssCraneObjectID, tile.X, tile.Y, tile.Z,
				10, 2, ssCraneRightAnim)
		}
		ssSound(p, ssCraneTurnSound, ssCraneSoundDelay)
		s.scenes.Camera(p,
			CameraTile{X: 2765, Y: 3288, Height: 900},
			CameraTile{X: 2770, Y: 3289, Height: 100},
			CameraRates{Rate: 3, Rate2: 3})
	})
	s.scenes.Later(scene, at(ssCraneRide), func() {
		if kennith != nil {
			kennith.SetLocation(s.scenes.TileFor(scene, ssKennithOnCrane))
			kennith.SetNpcTransformationID(ssCraneKennithRiding)
		}
	})
	s.scenes.Later(scene, at(ssCraneLower), func() {
		p.PerformAnimation(ssCraneTurnLeftSeq, 0)
		if kennith != nil {
			s.scenes.RemoveActor(scene, kennith)
		}
		s.scenes.Loc(scene, SceneLoc{
			ID: ssCraneLoweredID, Tile: ssCraneTile, Type: 10, Face: 2,
		}, nil)
		ssSound(p, ssCraneLowerSound, ssCraneSoundDelay)
	})
	s.scenes.Later(scene, at(ssCraneFadeOut), func() {
		s.q.advance(p, ssStageNeedsCrane, ssStageSavedKennith)
		s.scenes.Fade(p, true)
	})
	s.scenes.Later(scene, at(ssCraneEnd), func() {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		s.scenes.End(p, false)
		p81Move(p, ssCraneStandTile)
		s.scenes.Later(p, ssCraneBelow-ssCraneEnd, func() {
			s.scenes.Fade(p, false)
			if step := s.stepByID("freeing-kennith-using-the-crane", ssCraneBelowStep); step != nil {
				s.box(p, step.Text, true)
			}
		})
	})
}

// box shows a message box: next false is the held box
// live shows during the scene (no continue).
func (s *ssScenes) box(p *game.Player, text string, next bool) {
	if strings.TrimSpace(text) == "" {
		return
	}
	game.SendStatementDialogue(p, text, next)
}

// interrupted: a logout drops the player's pending steps
// (the kick, Kent's grab, a scene not yet open).
func (s *ssScenes) interrupted(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	s.scenes.Cancel(p)
	s.mu.Lock()
	delete(s.held, p)
	delete(s.kent, p)
	s.mu.Unlock()
}

func (s *ssScenes) isHeld(p *game.Player) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.held[p]
	return ok
}
