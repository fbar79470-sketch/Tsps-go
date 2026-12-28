package areas

import (
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// WhiteWolfMountain.plugin.js: the rock slide blocking the
// Ice Queen's Lair (herorockslide at 2838,3517). Investigate
// line; Mine needs a pickaxe (mining:best-pickaxe) and 50
// Mining (boostable), no XP. Stages rockslide2 at +1,
// rockslide4 at +3, cleared +5, walk-through +6 at walking
// pace, respawn +9 once nobody stands on its tiles.
const (
	slideMiningLevel = 50
	slideWalkAt      = 6
	slideRespawnAt   = 9
)

var (
	slideWestSide = game.Location{X: 2837, Y: 3518, Z: 0}
	slideEastSide = game.Location{X: 2840, Y: 3517, Z: 0}
	slideStages   = []struct {
		ticks int
		stage int // 1, 2, or 0 = cleared
	}{{1, 1}, {3, 2}, {5, 0}}
	slideSwingTicks = []int{2, 4}
)

func (s *state) slideMessageBox(p *game.Player, text string) {
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, text)))
	}
}

func (s *state) slideStageLoc(slide plugins.GameObject, id int) plugins.GameObject {
	return game.NewGameObject(id, slide.Location(), slide.Type(), slide.Face(), nil)
}

func slideOnFootprint(at, slideAt game.Location, width, length int) bool {
	return at.Z == slideAt.Z &&
		at.X >= slideAt.X && at.X < slideAt.X+width &&
		at.Y >= slideAt.Y && at.Y < slideAt.Y+length
}

func (s *state) slideAnyoneOn(slide plugins.GameObject, width, length int) bool {
	slideAt := slide.Location()
	for _, p := range s.allPlayers() {
		if p != nil && p.IsRegistered() &&
			slideOnFootprint(p.Location(), slideAt, width, length) {
			return true
		}
	}
	if s.npcs != nil {
		for _, npc := range s.npcs() {
			if npc != nil && npc.IsRegistered() &&
				slideOnFootprint(npc.Location(), slideAt, width, length) {
				return true
			}
		}
	}
	return false
}

func (s *state) slideRespawn(slide plugins.GameObject, width, length int) {
	if s.slideAnyoneOn(slide, width, length) {
		s.after(1, func() { s.slideRespawn(slide, width, length) })
		return
	}
	if objects := s.objectManager(); objects != nil {
		objects.Register(slide, true)
	}
	s.mu.Lock()
	delete(s.clearing, slide.Location())
	s.mu.Unlock()
}

func (s *state) slideWalkThrough(p *game.Player, slide plugins.GameObject, start game.Location) {
	if !p.IsRegistered() || p.Location() != start {
		return
	}
	dest := slideEastSide
	if start.X >= slide.Location().X {
		dest = slideWestSide
	}
	dest.Z = start.Z
	walk := false
	if q := p.MovementQueue(); q != nil {
		q.RequestWalk(dest, &walk)
	}
}

func (s *state) slideMine(event *plugins.ObjectInteractionEvent) bool {
	ids := s.resolveIDs()
	if ids.slideLoc < 0 || event.ObjectID != ids.slideLoc || event.Object == nil {
		return false
	}
	p := event.Player
	slide := event.Object
	key := slide.Location()
	s.mu.Lock()
	if s.clearing[key] {
		s.mu.Unlock()
		return true
	}
	s.mu.Unlock()
	request := &mining.BestPickaxeRequest{Player: p}
	s.emitEvent("mining:best-pickaxe", request)
	if request.Pickaxe == nil {
		s.slideMessageBox(p,
			"You need a pickaxe to mine this rock. You do not have a pickaxe which you have the Mining level to use.")
		return true
	}
	if p.Skills().CurrentLevel(game.SkillMining) < slideMiningLevel {
		s.slideMessageBox(p, "You need a Mining level of 50 to mine this rock.")
		return true
	}
	s.mu.Lock()
	s.clearing[key] = true
	s.mu.Unlock()
	width, length := 2, 2
	if event.Definition != nil {
		if w := event.Definition.SizeX(); w > 0 {
			width = w
		}
		if l := event.Definition.SizeY(); l > 0 {
			length = l
		}
	}
	start := p.Location()
	if q := p.MovementQueue(); q != nil {
		q.Reset(true)
	}
	loc := slide.Location()
	p.SetPositionToFace(&loc)
	animation := request.Pickaxe.Animation
	p.PerformAnimation(animation, 0)
	for _, ticks := range slideSwingTicks {
		s.after(ticks, func() {
			if p.IsRegistered() && p.Location() == start {
				p.PerformAnimation(animation, 0)
			}
		})
	}
	shown := slide
	for _, stage := range slideStages {
		stage := stage
		s.after(stage.ticks, func() {
			objects := s.objectManager()
			if objects == nil {
				return
			}
			if stage.stage == 0 {
				if shown != nil {
					objects.Deregister(shown, true)
				}
				shown = nil
				return
			}
			stageID := ids.slideStage1
			if stage.stage == 2 {
				stageID = ids.slideStage2
			}
			next := s.slideStageLoc(slide, stageID)
			if shown != nil {
				objects.Deregister(shown, true)
			}
			objects.Register(next, true)
			shown = next
		})
	}
	s.after(slideWalkAt, func() { s.slideWalkThrough(p, slide, start) })
	s.after(slideRespawnAt, func() { s.slideRespawn(slide, width, length) })
	return true
}

// WhiteWolfMountainPlugin is the registered plugin value.
var WhiteWolfMountainPlugin = plugins.Plugin{
	Name:        "WhiteWolfMountain",
	Description: "The rock slide at the Ice Queen's Lair on White Wolf Mountain: Investigate, and Mine with a pickaxe and 50 Mining to clear it and walk through.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnObjectInteractionNamed("Rock slide", map[string]plugins.ObjectInteractionHandler{
			"Investigate": func(event *plugins.ObjectInteractionEvent) bool {
				if event.ObjectID != shared.resolveIDs().slideLoc {
					return false
				}
				event.Player.SendMessage(
					"These rocks contain nothing interesting. They are just in the way.")
				return true
			},
			"Mine": shared.slideMine,
		})
	},
}
