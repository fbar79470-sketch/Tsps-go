package quests

import (
	"math"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
)

// Wanted!'s CommOrb scenes, transcribed from upstream
// wanted/Scenes.Wanted.js (749 lines; RSProx capture
// 2026-11-12, rev 242.1). Timeline tables (line ticks,
// cutscene-off, trail-advance, events) are upstream's.
//
// Go presentation gap (named): upstream holds each chat
// line for its captured ticks with no continue prompt,
// reconstructing chatheads from the transcript. Go plays
// the position's transcript variant through the normal
// dialogue runner at scene open (player clicks through)
// and schedules the timeline's non-line events — Solus
// spawn/removal, animations, teleports, flames, clue and
// trail advance, knight summon — at their captured ticks.
// Progression, clue items and destinations are exact;
// line pacing and held chatheads are not. The finale
// keeps its instance, rangers, barrage, transform and
// fight; overhead taunts are read from the transcript
// when available.

const (
	wnSavantHeadID      = 4931
	wnSolusGenericID    = 4930
	wnSolusAttackableID = 4962
	wnFakeWomanID       = 6264
	wnSolusDorgeshID    = 4941
	wnWhiteRangerID     = 4961
	wnSummonedKnightID  = 4959
	wnBonesItemID       = 526
	wnSolusBaseID       = 4938
	wnScanAnim          = 2721
	wnScanGfx           = 454
	wnScanGfxHeight     = 92
	wnScanSound         = 1900
	wnScanSoundRange    = 5
	wnFinaleMusic       = 57
	wnKnightDeadVariant = "scanning-the-sixth-location-after-the-black-knight-is-defeated"
	wnFinaleVariant     = "rune-essence-mine-ending-the-hunt"
	wnFinaleDoneVariant = "rune-essence-mine-ending-the-hunt-after-defeating-solus"
)

var wnSolusOffset = map[int][2]int{
	1: {0, -4}, 2: {3, -1}, 3: {-1, 1}, 6: {-1, 1}, 13: {0, -1}, 18: {-1, 0},
}

var wnKnightOffset = [2]int{2, -1}

type wnSceneEvent struct {
	tick       int
	solusAnim  int
	hasAnim    bool
	solusGfx   int
	playerAnim int
	hasPAnim   bool
	playerGfx  int
	gfxHeight  int
	sound      int
	soundDelay int
	areaSound  int
	teleport   *game.Location
	remove     bool
	transform  int
	escape     bool
	flames     bool
	camReset   bool
}

type wnPositionScene struct {
	variant string
	actor   int
	lines   []int
	off     int
	advance int // -1: none (position 6 advances via knight)
	look    bool
	events  []wnSceneEvent
}

func wnLoc(x, y, z int) *game.Location { return &game.Location{X: x, Y: y, Z: z} }

var wnPositionScenes = map[int]wnPositionScene{
	1: {
		variant: "approaching-canifis-scanning-in-canifis",
		lines:   []int{2, 9, 15, 29, 35, 41, 47, 53, 59, 65, 71, 77, 83, 87, 94, 101, 108, 115},
		off:     115, advance: 29, look: true,
		events: []wnSceneEvent{
			{tick: 22, solusAnim: 714, hasAnim: true},
			{tick: 29, remove: true, camReset: true},
		},
	},
	2: {
		variant: "scanning-the-second-location",
		lines:   []int{2, 9, 15, 22, 29, 36, 43, 59, 66, 73, 80, 86, 93, 97, 101, 108, 115, 121},
		off:     121, advance: 121, look: true,
		events: []wnSceneEvent{
			{tick: 36, solusGfx: 345},
			{tick: 43, camReset: true},
			{tick: 50, solusGfx: 343, solusAnim: 1818, hasAnim: true, areaSound: 199},
			{tick: 51, playerAnim: 1816, hasPAnim: true, playerGfx: 342, gfxHeight: 92, areaSound: 200},
			{tick: 54, teleport: wnLoc(2756, 3479, 0), playerAnim: -1, hasPAnim: true, remove: true},
		},
	},
	3: {
		variant: "scanning-at-champion-s-guild",
		lines:   []int{2, 9, 18, 25, 32, 39, 46, 53, 60, 64, 71, 78, 85},
		off:     85, advance: 39, look: true,
		events: []wnSceneEvent{
			{tick: 16, solusAnim: 1979, hasAnim: true, camReset: true},
			{tick: 17, remove: true},
		},
	},
	4: {
		variant: "scanning-the-fourth-location",
		lines:   []int{2, 9, 15, 21, 28, 35, 42, 51, 58, 65, 72, 79, 86, 93, 100, 107, 114, 121, 128, 135, 145, 149, 156, 163, 170, 177, 184, 191, 198},
		off:     198, advance: 145, look: true,
		events: []wnSceneEvent{
			{tick: 49, playerGfx: 78, gfxHeight: 20, solusAnim: 811, hasAnim: true, sound: 1655, soundDelay: 20},
			{tick: 50, playerAnim: 2724, hasPAnim: true, flames: true},
			{tick: 55, teleport: wnLoc(2971, 3338, 0), remove: true, camReset: true},
			{tick: 57, playerAnim: -1, hasPAnim: true},
		},
	},
	5: {
		variant: "scanning-in-dorgeshuun-mines",
		actor:   wnFakeWomanID,
		lines:   []int{2, 9, 16, 23, 30, 40, 47, 54, 61, 65, 72, 79, 86, 93, 100, 107, 114, 121, 128, 135, 142, 149, 156, 160, 167, 174, 181},
		off:     156, advance: 156, look: false,
		events: []wnSceneEvent{
			{tick: 38, playerAnim: 1156, hasPAnim: true, playerGfx: 245, gfxHeight: 124, sound: 2727, solusAnim: -1, hasAnim: true},
			{tick: 40, transform: wnSolusDorgeshID},
			{tick: 48, escape: true},
			{tick: 65, remove: true},
		},
	},
	6: {
		variant: "scanning-the-sixth-location",
		lines:   []int{2, 9, 16, 25},
		off:     25, advance: -1, look: true,
		events: []wnSceneEvent{
			{tick: 23, solusAnim: 2720, hasAnim: true},
			{tick: 25, remove: true, camReset: true},
		},
	},
}

var wnDorgeshEscape = [][2]int{
	{3315, 9613}, {3308, 9613}, {3307, 9614}, {3306, 9614}, {3306, 9616},
	{3305, 9616}, {3305, 9617}, {3304, 9618}, {3302, 9618},
}

type wnSceneState struct {
	position int
	mission  int
	next     int
	boxItem  int
	solus    *game.NPC
	advanced bool
	clued    bool
	finale   bool
	won      bool
	leaving  bool
	tail     bool
	scene    *Scene
	rangers  []*game.NPC
	exit     game.Location
}

type wnScenes struct {
	q       *wanted
	quest   *QuestScenes
	playing map[*game.Player]*wnSceneState
}

func newWnScenes(q *wanted) *wnScenes {
	s := &wnScenes{q: q, playing: map[*game.Player]*wnSceneState{}}
	s.quest = NewQuestScenes(q.api, SceneOptions{
		RecoveryAttribute: "wanted:scene-exit",
		OnEnd: func(player *game.Player, scene *Scene, logout bool) {
			s.finaleEnded(player, logout)
		},
	})
	return s
}

func (s *wnScenes) active(p *game.Player) bool { return s.playing[p] != nil }

func (s *wnScenes) later(p *game.Player, state *wnSceneState, ticks int, fn func()) {
	s.q.rt.p81Later(state, ticks, func() {
		if s.playing[p] == state && p.IsRegistered() {
			fn()
		}
	})
}

func (s *wnScenes) playScanEffect(p *game.Player) {
	loc := p.Location()
	p.PerformAnimation(wnScanAnim, 0)
	p.PerformGraphic(wnScanGfx, wnScanGfxHeight, 0)
	if sender := wnSenderOf(p); sender != nil {
		sender.SendAreaSound(wnScanSound, loc.X, loc.Y, loc.Z, 1, 0, wnScanSoundRange, 0)
	}
}

func (s *wnScenes) besidePlayer(p *game.Player, offset [2]int) game.Location {
	here := p.Location()
	return game.Location{X: here.X + offset[0], Y: here.Y + offset[1], Z: here.Z}
}

func (s *wnScenes) spawn(p *game.Player, id int, tile game.Location) *game.NPC {
	return p81SpawnOwner(s.q.api, id, tile, p)
}

func (s *wnScenes) removeNpc(npc *game.NPC) {
	if npc != nil && npc.IsRegistered() {
		s.q.api.RemoveNpc(npc)
	}
}

func (s *wnScenes) advance(p *game.Player, state *wnSceneState) {
	if state.advanced {
		return
	}
	state.advanced = true
	s.q.sceneAdvance(p, state.position, state.next)
}

func (s *wnScenes) clue(p *game.Player, state *wnSceneState) {
	if state.clued {
		return
	}
	state.clued = true
	s.q.sceneClue(p, state.position, state.next)
}

func (s *wnScenes) cutscene(p *game.Player, on bool) {
	s.quest.Controls(p, on, true)
	if on {
		s.quest.HideTabs(p)
	} else {
		s.quest.RestoreTabs(p)
	}
}

func (s *wnScenes) fade(p *game.Player, out bool) { s.quest.Fade(p, out) }

// sceneSteps flattens a variant for playback: the clue
// condition's branch is kept, other conditions dropped,
// references replaced by the clue branch (upstream
// sceneLines), overhead speakers dropped.
func (s *wnScenes) sceneSteps(clueStep string, overhead map[string]bool) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		var out []definition.DialogueStep
		var take func([]definition.DialogueStep)
		take = func(list []definition.DialogueStep) {
			for _, step := range list {
				switch {
				case step.Type == "condition":
					if clueStep != "" && step.ID == clueStep {
						take(step.Steps)
					}
				case step.Type == "reference":
					if clueStep != "" {
						take(s.clueBranch(clueStep))
					}
				case overhead[step.Speaker]:
				default:
					out = append(out, step)
				}
			}
		}
		take(steps)
		return out
	}
}

func (s *wnScenes) clueBranch(conditionID string) []definition.DialogueStep {
	record := s.q.rt.transcriptRecord(wnPage)
	if record == nil {
		return nil
	}
	for _, step := range record.Variants[wnPositionScenes[1].variant] {
		if step.ID == conditionID {
			return step.Steps
		}
	}
	return nil
}

func (s *wnScenes) overheads(variant string, speakers map[string]bool) []string {
	record := s.q.rt.transcriptRecord(wnPage)
	if record == nil {
		return nil
	}
	var out []string
	for _, step := range record.Variants[variant] {
		if step.Type == "line" && speakers[step.Speaker] {
			out = append(out, step.Text)
		}
	}
	return out
}

func (s *wnScenes) playVariant(p *game.Player, npcID int, variant, clueStep string, overhead map[string]bool) {
	s.q.rt.startTranscriptSelect(p, npcID, wnPage, variant, nil,
		s.sceneSteps(clueStep, overhead))
}

func (s *wnScenes) playScan(p *game.Player, position, mission, next int, clueStep string, boxItem int) bool {
	table, ok := wnPositionScenes[position]
	if !ok || s.playing[p] != nil {
		return false
	}
	state := &wnSceneState{
		position: position, mission: mission, next: next, boxItem: boxItem,
	}
	s.playing[p] = state
	s.later(p, state, 2, func() {
		s.cutscene(p, true)
		offset, ok := wnSolusOffset[mission]
		if !ok {
			offset = [2]int{-1, 0}
		}
		tile := s.besidePlayer(p, offset)
		id := table.actor
		if id == 0 {
			id = wnSolusBaseID + mission
		}
		state.solus = s.spawn(p, id, tile)
		if state.solus != nil {
			here := p.Location()
			state.solus.SetPositionToFace(&here)
		}
		p.SetPositionToFace(&tile)
		if table.look {
			s.quest.Camera(p,
				CameraTile{X: tile.X, Y: tile.Y, Height: 300},
				CameraTile{X: tile.X, Y: tile.Y, Height: 100},
				CameraRates{Rate: 100, Rate2: 100})
		}
		overhead := map[string]bool{}
		if position == 6 {
			overhead["Black Knight"] = true
		}
		s.playVariant(p, wnSolusGenericID, table.variant, clueStep, overhead)
	})
	// Clue box tick: the message step's line tick. Upstream
	// hands the clue over on the box line; the box is the
	// advance tick at 1/3/5 (clue branch) and the last
	// lines at 2/4. We clue on the advance tick (or, at 6,
	// via the knight-dead scene).
	if table.advance >= 0 {
		s.later(p, state, table.advance, func() {
			s.clue(p, state)
			s.advance(p, state)
		})
	}
	for _, event := range table.events {
		event := event
		s.later(p, state, event.tick, func() { s.runEvent(p, state, event) })
	}
	last := table.lines[len(table.lines)-1]
	s.later(p, state, last, func() {
		if table.off <= last {
			s.cutscene(p, false)
		}
		delete(s.playing, p)
		if position == 6 {
			s.q.later(p, 1, func() { s.summonKnight(p, state) })
		}
	})
	if table.off > last {
		s.later(p, state, table.off, func() { s.cutscene(p, false) })
	}
	return true
}

func (s *wnScenes) runEvent(p *game.Player, state *wnSceneState, event wnSceneEvent) {
	npc := state.solus
	here := p.Location()
	if event.hasAnim && npc != nil {
		npc.PerformAnimation(event.solusAnim, 0)
	}
	if event.solusGfx != 0 && npc != nil {
		npc.PerformGraphic(event.solusGfx, 0, 0)
	}
	if event.hasPAnim {
		p.PerformAnimation(event.playerAnim, 0)
	}
	if event.playerGfx != 0 {
		p.PerformGraphic(event.playerGfx, event.gfxHeight, 0)
	}
	if sender := wnSenderOf(p); sender != nil {
		if event.sound != 0 {
			sender.SendSound(event.sound, 1, event.soundDelay)
		}
		if event.areaSound != 0 {
			sender.SendAreaSound(event.areaSound, here.X, here.Y, here.Z, 1, 0, 5, 0)
		}
		if event.camReset {
			sender.SendCameraReset()
		}
	}
	if event.flames {
		current := p.Skills().CurrentLevel(game.SkillHitpoints)
		damage := int(math.Ceil(float64(current) * 0.85))
		if damage > current-1 {
			damage = current - 1
		}
		if damage < 0 {
			damage = 0
		}
		game.AddTickHit(&p.Mobile,
			game.DecrementHealth(&p.Mobile, game.NewHitDamage(damage, game.HitMaskRed)))
	}
	if event.transform != 0 && npc != nil {
		npc.SetNpcTransformationID(event.transform)
		npc.SetPositionToFace(&here)
	}
	if event.escape && npc != nil {
		from := npc.Location()
		dx, dy := from.X-3316, from.Y-9612
		if queue := npc.MovementQueue(); queue != nil {
			queue.Reset(true)
			for _, step := range wnDorgeshEscape {
				queue.AddSteps(game.Location{
					X: step[0] + dx, Y: step[1] + dy, Z: here.Z,
				})
			}
		}
	}
	if event.teleport != nil {
		p81Move(p, *event.teleport)
	}
	if event.remove {
		s.removeNpc(npc)
		state.solus = nil
	}
}

func (s *wnScenes) summonKnight(p *game.Player, state *wnSceneState) {
	if !p.IsRegistered() {
		return
	}
	here := p.Location()
	tile := s.besidePlayer(p, wnKnightOffset)
	knight := s.spawn(p, wnSummonedKnightID, tile)
	if knight == nil {
		return
	}
	if says := s.overheads(wnPositionScenes[6].variant,
		map[string]bool{"Black Knight": true}); len(says) > 0 {
		knight.ForceChat(says[0])
	}
	knight.SetPositionToFace(&here)
	p.SetPositionToFace(&tile)
	if sender := wnSenderOf(p); sender != nil {
		sender.SendGraphic(86, 0, 0, tile.X, tile.Y, tile.Z)
		sender.SendAreaSound(1930, tile.X, tile.Y, tile.Z, 1, 0, 10, 0)
	}
	s.q.later(p, 1, func() {
		if knight.IsRegistered() && knight.GetCombat() != nil {
			knight.GetCombat().Attack(&p.Mobile)
		}
	})
	s.watchKnight(p, knight)
	if stale := s.q.knight[p]; stale != nil && stale != knight && stale.IsRegistered() {
		s.q.api.RemoveNpc(stale)
	}
	s.q.knight[p] = knight
}

func (s *wnScenes) watchKnight(p *game.Player, knight *game.NPC) {
	s.q.later(p, 5, func() {
		if !knight.IsRegistered() {
			return
		}
		here, there := p.Location(), knight.Location()
		if !p.IsRegistered() || here.Z != there.Z ||
			math.Abs(float64(here.X-there.X)) > 16 ||
			math.Abs(float64(here.Y-there.Y)) > 16 {
			s.removeNpc(knight)
			return
		}
		s.watchKnight(p, knight)
	})
}

func (s *wnScenes) knightDefeated(p *game.Player) {
	if s.playing[p] != nil {
		return
	}
	state := &wnSceneState{position: 6, next: 4, tail: true}
	s.playing[p] = state
	s.playVariant(p, wnSavantID, wnKnightDeadVariant, "", nil)
	// Item box at D+0 upstream; clue + advance ride it.
	s.clue(p, state)
	s.advance(p, state)
	s.later(p, state, 39, func() { delete(s.playing, p) })
}

// ---- finale ----

var wnFinaleRangers = [][2]int{
	{2901, 4821}, {2900, 4822}, {2901, 4822}, {2901, 4820}, {2900, 4820},
	{2899, 4820}, {2899, 4821}, {2898, 4821}, {2898, 4820}, {2902, 4820},
	{2902, 4822}, {2900, 4823}, {2899, 4819}, {2899, 4822}, {2901, 4819},
}

func (s *wnScenes) openFinale(p *game.Player, exit game.Location) {
	if s.playing[p] != nil {
		return
	}
	state := &wnSceneState{position: 7, finale: true, exit: exit}
	s.playing[p] = state
	at := SourceTile{X: 2910, Y: 4830, Z: 0}
	exitCopy := exit
	state.scene = s.quest.Open(p, "wanted-finale",
		[]SceneBounds{{MinX: 2880, MaxX: 2943, MinY: 4800, MaxY: 4863, Z: 0}},
		SceneRules{
			CanTeleport: func() bool { return false },
			MusicTrack:  intPtr(wnFinaleMusic),
		},
		OpenOptions{
			Instance: &SceneInstance{SourceChunkX: 360, SourceChunkY: 600, Size: 8},
			At:       &at,
			Exit:     &exitCopy,
		})
	if state.scene == nil {
		delete(s.playing, p)
		s.fade(p, false)
		return
	}
	s.cutscene(p, true)
	face := SourceTile{X: 2900, Y: 4820, Z: 0}
	state.solus = s.quest.Actor(state.scene, wnSolusGenericID,
		SourceTile{X: 2900, Y: 4821, Z: 0}, &face)
	// Ticks from the Curse; the instance opens at T+4.
	later := func(tick int, fn func()) {
		s.later(p, state, tick-4, fn)
	}
	later(6, func() {
		s.quest.Face(p, SourceTile{X: 2900, Y: 4821, Z: 0})
		s.quest.Camera(p, CameraTile{X: 2908, Y: 4828, Height: 450},
			CameraTile{X: 2900, Y: 4821, Height: 10},
			CameraRates{Rate: 232, Rate2: 100})
	})
	later(7, func() { s.fade(p, false) })
	later(8, func() {
		s.playVariant(p, wnSavantID, wnFinaleVariant, "",
			map[string]bool{"Solus Dellagar": true, "Solus": true})
	})
	says := s.overheads(wnFinaleVariant,
		map[string]bool{"Solus Dellagar": true, "Solus": true})
	sayTicks := []int{27, 37, 57, 60, 73, 76, 87, 116}
	for i, tick := range sayTicks {
		if i >= len(says) {
			break
		}
		text := says[i]
		later(tick, func() {
			if state.solus != nil {
				state.solus.ForceChat(text)
			}
		})
	}
	later(37, func() {
		if state.solus != nil {
			state.solus.PerformGraphic(247, 0, 0)
			state.solus.PerformAnimation(811, 0)
		}
	})
	later(47, func() {
		s.quest.Walk(p, SourceTile{X: 2911, Y: 4830, Z: 0})
		s.quest.Walk(p, SourceTile{X: 2911, Y: 4831, Z: 0})
	})
	later(49, func() { s.quest.Place(p, SourceTile{X: 2896, Y: 4816, Z: 0}) })
	later(50, func() { s.quest.Walk(p, SourceTile{X: 2898, Y: 4818, Z: 0}) })
	later(69, func() {
		if sender := wnSenderOf(p); sender != nil {
			sender.SendSound(1930, 1, 0)
			sender.SendSound(1930, 1, 0)
		}
		solusTile := SourceTile{X: 2900, Y: 4821, Z: 0}
		for _, tile := range wnFinaleRangers {
			ranger := s.quest.Actor(state.scene, wnWhiteRangerID,
				SourceTile{X: tile[0], Y: tile[1], Z: 0}, &solusTile)
			if ranger != nil {
				state.rangers = append(state.rangers, ranger)
			}
		}
	})
	later(81, func() {
		if state.solus != nil {
			state.solus.PerformAnimation(1979, 0)
		}
		if sender := wnSenderOf(p); sender != nil {
			for _, tile := range wnFinaleRangers {
				loc := s.quest.TileFor(state.scene,
					SourceTile{X: tile[0], Y: tile[1], Z: 0})
				sender.SendGraphic(369, 0, 0, loc.X, loc.Y, loc.Z)
				sender.SendAreaSound(168, loc.X, loc.Y, 0, 1, 0, 10, 0)
			}
		}
	})
	later(83, func() {
		for _, ranger := range state.rangers {
			ranger.PerformAnimation(836, 0)
		}
	})
	later(85, func() {
		for _, ranger := range state.rangers {
			s.quest.RemoveActor(state.scene, ranger)
		}
		state.rangers = nil
	})
	later(87, func() {
		if sender := wnSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
			sender.SendCameraReset()
		}
		s.cutscene(p, false)
		s.quest.Camera(p, CameraTile{X: 2898, Y: 4818, Height: 300},
			CameraTile{X: 2900, Y: 4821, Height: 30},
			CameraRates{Rate: 232, Rate2: 100})
	})
	later(116, func() {
		if sender := wnSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
			sender.SendCameraReset()
		}
		solus := state.solus
		if solus == nil {
			return
		}
		solus.SetNpcTransformationID(wnSolusAttackableID)
		s.q.solus[p] = solus
		s.q.later(p, 1, func() {
			if solus.IsRegistered() && solus.GetCombat() != nil {
				solus.GetCombat().Attack(&p.Mobile)
			}
		})
	})
}

func (s *wnScenes) finaleWon(p *game.Player) {
	state := s.playing[p]
	if state == nil || !state.finale || state.won {
		return
	}
	state.won = true
	state.solus = nil
	s.later(p, state, 2, func() { s.advance(p, state) })
	s.playVariant(p, wnSavantID, wnFinaleDoneVariant, "", nil)
	s.later(p, state, 13, func() { s.fade(p, true) })
	s.later(p, state, 17, func() {
		state.leaving = true
		s.quest.End(p, false)
		p81Move(p, state.exit)
		s.q.later(p, 5, func() { s.fade(p, false) })
		delete(s.playing, p)
	})
}

func (s *wnScenes) finaleEnded(p *game.Player, logout bool) {
	state := s.playing[p]
	if state == nil || !state.finale || state.leaving {
		return
	}
	delete(s.playing, p)
	if state.won {
		s.advance(p, state)
	}
	if !logout {
		s.quest.CloseFade(p)
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		if sender := wnSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
	}
}

func (s *wnScenes) abort(p *game.Player) {
	state := s.playing[p]
	if state == nil || state.finale {
		return
	}
	delete(s.playing, p)
	s.q.rt.p81Cancel(state)
	if state.solus != nil {
		s.removeNpc(state.solus)
	}
	if state.advanced || state.clued {
		s.clue(p, state)
		s.advance(p, state)
	}
	if !state.tail && p.IsRegistered() {
		s.cutscene(p, false)
		if sender := wnSenderOf(p); sender != nil {
			sender.SendCameraReset()
		}
	}
}
