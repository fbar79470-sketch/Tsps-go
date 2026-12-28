package areas

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// WerewolfSkullball (308 + data): boss spawns ball, Tap/Kick/
// Shoot roll it through ten goals + first again, timed XP,
// scoreboard, trainer overhead lines from the transcript.

type skullGoal struct {
	tile game.Location
	dir  [2]int
}

var skullGoals = []skullGoal{
	{game.Location{X: 3555, Y: 9870}, [2]int{0, 1}},
	{game.Location{X: 3556, Y: 9883}, [2]int{0, 1}},
	{game.Location{X: 3558, Y: 9891}, [2]int{0, 1}},
	{game.Location{X: 3557, Y: 9900}, [2]int{0, 1}},
	{game.Location{X: 3558, Y: 9906}, [2]int{0, 1}},
	{game.Location{X: 3563, Y: 9911}, [2]int{1, 0}},
	{game.Location{X: 3575, Y: 9905}, [2]int{0, -1}},
	{game.Location{X: 3574, Y: 9888}, [2]int{0, -1}},
	{game.Location{X: 3575, Y: 9878}, [2]int{0, -1}},
	{game.Location{X: 3568, Y: 9864}, [2]int{-1, 0}},
}

var skullHoles = []game.Location{
	{X: 3552, Y: 9859}, {X: 3554, Y: 9860}, {X: 3555, Y: 9860}, {X: 3557, Y: 9859},
}

type skullGame struct {
	npc         *game.NPC
	scored      int
	startedTick int64
	hasStarted  bool
	dir         [2]int
	left        int
	showingGoal bool
}

type skullGoalEvent struct {
	Player   *game.Player
	Course   string
	Goal     int
	Location game.Location
}

func skullExperience(seconds int) int {
	if seconds <= 240 {
		return 750
	}
	return max(0, 750-8*((seconds-240)/3))
}

func skullGoalAt(scored int) skullGoal { return skullGoals[scored%len(skullGoals)] }

func skullGoalIndexAt(x, y int) int {
	for i, goal := range skullGoals {
		if goal.tile.X == x && goal.tile.Y == y {
			return i
		}
	}
	return -1
}

func skullAlongAxis(goal skullGoal, dir [2]int) bool {
	return (dir[0] != 0 && goal.dir[0] != 0) || (dir[1] != 0 && goal.dir[1] != 0)
}

func (s *state) skullCanStep(x, y, z int, dir [2]int) bool {
	if into := skullGoalIndexAt(x+dir[0], y+dir[1]); into >= 0 {
		return skullAlongAxis(skullGoals[into], dir)
	}
	if from := skullGoalIndexAt(x, y); from >= 0 {
		if !skullAlongAxis(skullGoals[from], dir) {
			return false
		}
		if s.regions == nil {
			return true
		}
		return !s.regions.Blocked(game.Location{X: x + dir[0], Y: y + dir[1], Z: z})
	}
	if s.regions == nil {
		return true
	}
	return s.regions.CanMove(x, y, x+dir[0], y+dir[1], z, 1, 1)
}

var skullPronounBracket = regexp.MustCompile(`\[([^\]]+)\]`)

func skullPronounText(text string, p *game.Player) string {
	pronouns := 0
	if p != nil && p.Appearance() != nil {
		pronouns = p.Appearance().Pronouns()
	}
	pronouns = min(max(pronouns, 0), 2)
	wanted := []*regexp.Regexp{
		regexp.MustCompile(`(?i)^(he|him|his)\b`),
		regexp.MustCompile(`(?i)^(she|her|hers)\b`),
		regexp.MustCompile(`(?i)^(they|them|their)\b`),
	}[pronouns]
	return skullPronounBracket.ReplaceAllStringFunc(text, func(whole string) string {
		body := whole[1 : len(whole)-1]
		for _, part := range strings.Split(body, "/") {
			if wanted.MatchString(strings.TrimSpace(part)) {
				return strings.TrimSpace(part)
			}
		}
		return whole
	})
}

func (s *state) skullTrainerLines(variant string) []string {
	if s.dialogues == nil {
		return nil
	}
	record := s.dialogues.Record("Skullball Trainer")
	if record == nil {
		return nil
	}
	steps := record.Variants[variant]
	var all []definition.DialogueStep
	foundRandom := false
	for _, step := range steps {
		if step.Type == "random" {
			foundRandom = true
			for _, option := range step.Options {
				all = append(all, option.Steps...)
			}
			break
		}
	}
	if !foundRandom {
		all = steps
	}
	var lines []string
	for _, step := range all {
		if step.HasNPC {
			lines = append(lines, step.NPCText)
		}
	}
	return lines
}

func (s *state) skullTrainerSays(p *game.Player, at game.Location, variant string) {
	lines := s.skullTrainerLines(variant)
	if len(lines) == 0 {
		return
	}
	trainerID := s.npcID("werewolf_trainer_1")
	if trainerID < 0 {
		return
	}
	if trainer := s.nearestNPCByID(at, 20, trainerID); trainer != nil {
		trainer.ForceChat(skullPronounText(lines[s.pickIndex(len(lines))], p))
	}
}

func skullSendHint(p *game.Player, typ, a, b, c, d int) {
	if snd := richSenderOf(p); snd != nil {
		snd.SendPacket(protocol.EncodeHintArrow(typ, a, b, c, d))
	}
}

func (s *state) skullRemoveBall(p *game.Player) {
	s.mu.Lock()
	gameState := s.skullGames[p]
	delete(s.skullGames, p)
	s.mu.Unlock()
	if gameState != nil && gameState.npc != nil && s.removeNPC != nil {
		s.removeNPC(gameState.npc)
	}
}

func (s *state) skullSpawnBall(p *game.Player) {
	s.skullRemoveBall(p)
	ballID := s.npcID("waa_skullball")
	if ballID < 0 || s.spawnNPC == nil {
		return
	}
	hole := skullHoles[s.pickIndex(len(skullHoles))]
	loc := game.Location{X: hole.X, Y: hole.Y + 1, Z: 0}
	npc := s.spawnNPC(ballID, loc, p)
	if npc == nil {
		return
	}
	npc.SetOwnerOnly(true)
	if queue := npc.MovementQueue(); queue != nil {
		queue.SetIgnoreClipping(true)
	}
	s.mu.Lock()
	if s.skullGames == nil {
		s.skullGames = map[*game.Player]*skullGame{}
	}
	s.skullGames[p] = &skullGame{npc: npc}
	s.mu.Unlock()
	skullSendHint(p, 1, npc.GetIndex(), 0, 0, 0)
}

func (s *state) skullFinish(p *game.Player, gameState *skullGame) {
	seconds := int(math.Round(float64(s.skullTick-gameState.startedTick) * 0.6))
	xp := skullExperience(seconds)
	s.skullRemoveBall(p)
	p.Skills().AddExperiences(game.SkillAgility, xp)
	if snd := richSenderOf(p); snd != nil {
		if id := s.interfaceID("werewolf_goal"); id >= 0 {
			snd.SendInterface(id)
		}
		if id := s.componentID("werewolf_goal:waa_time"); id >= 0 {
			snd.SendString(fmt.Sprintf("%d:%02d", seconds/60, seconds%60), id)
		}
		if id := s.componentID("werewolf_goal:waa_xp"); id >= 0 {
			snd.SendString(fmt.Sprintf("%d", xp), id)
		}
	}
}

func (s *state) skullScore(p *game.Player, gameState *skullGame, x, y int, dir [2]int) {
	goal := skullGoalAt(gameState.scored)
	if goal.tile.X != x || goal.tile.Y != y || goal.dir != dir {
		return
	}
	gameState.scored++
	if !gameState.hasStarted {
		gameState.hasStarted = true
		gameState.startedTick = s.skullTick
	}
	human := !wearsCharos(p)
	at := game.Location{X: x, Y: y, Z: 0}
	s.emitEvent("skullball:goal", &skullGoalEvent{
		Player: p, Course: "werewolf-skullball", Goal: gameState.scored, Location: at,
	})
	if gameState.scored < len(skullGoals)+1 {
		variant := "overhead-dialogue-when-shooting-the-skullball-through-one-of-the-intermediary-goals"
		if human {
			variant += "-without-a-ring-of-charos-equipped"
		}
		s.skullTrainerSays(p, at, variant)
		return
	}
	variant := "overhead-dialogue-when-scoring-the-last-goal"
	if human {
		variant += "-without-a-ring-of-charos-equipped"
	}
	s.skullTrainerSays(p, at, variant)
	s.skullFinish(p, gameState)
}

func (s *state) skullRoll() {
	s.skullTick++
	s.mu.Lock()
	games := make(map[*game.Player]*skullGame, len(s.skullGames))
	for p, g := range s.skullGames {
		games[p] = g
	}
	s.mu.Unlock()
	for p, gameState := range games {
		if gameState.left <= 0 || gameState.npc == nil {
			continue
		}
		at := gameState.npc.Location()
		dir := gameState.dir
		if !s.skullCanStep(at.X, at.Y, at.Z, dir) {
			dir = [2]int{-dir[0], -dir[1]}
			gameState.dir = dir
			if !s.skullCanStep(at.X, at.Y, at.Z, dir) {
				gameState.left = 0
				continue
			}
		}
		next := game.Location{X: at.X + dir[0], Y: at.Y + dir[1], Z: at.Z}
		if queue := gameState.npc.MovementQueue(); queue != nil {
			queue.AddSteps(next)
		} else {
			gameState.npc.SetLocation(next)
		}
		gameState.left--
		s.skullScore(p, gameState, next.X, next.Y, dir)
	}
}

func (s *state) skullKick(event *plugins.NpcInteractionEvent, distance int) bool {
	p := event.Player
	s.mu.Lock()
	gameState := s.skullGames[p]
	s.mu.Unlock()
	if gameState == nil || gameState.npc != event.NPC {
		return true
	}
	from, at := p.Location(), event.NPC.Location()
	sign := func(v int) int {
		switch {
		case v > 0:
			return 1
		case v < 0:
			return -1
		}
		return 0
	}
	dx, dy := sign(at.X-from.X), sign(at.Y-from.Y)
	dist := max(abs(at.X-from.X), abs(at.Y-from.Y))
	if (dx != 0) == (dy != 0) || dist > 1 {
		return true
	}
	if seq := s.seqID("kick_skull_ball"); seq >= 0 {
		p.PerformAnimation(seq, 0)
	}
	gameState.dir = [2]int{dx, dy}
	gameState.left = distance
	if gameState.showingGoal {
		gameState.showingGoal = false
		skullSendHint(p, 1, event.NPC.GetIndex(), 0, 0, 0)
	}
	return true
}

func (s *state) skullVariant(p *game.Player, npcID int) string {
	if npcID != s.npcID("werewolf_skullballboss") {
		return ""
	}
	if !wearsCharos(p) {
		return "when-not-wearing-the-ring-of-charos"
	}
	s.mu.Lock()
	_, playing := s.skullGames[p]
	s.mu.Unlock()
	if playing {
		return "after-starting-the-skullball-course"
	}
	return "standard-dialogue"
}

var WerewolfSkullballPlugin = plugins.Plugin{
	Name:        "WerewolfSkullball",
	Description: "Werewolf Skullball minigame: kick a skullball through ten goals for Agility XP, with the Skullball Boss and a timed scoreboard.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnNpcInteraction("Skullball", map[string]plugins.NpcInteractionHandler{
			"Tap":   func(e *plugins.NpcInteractionEvent) bool { return shared.skullKick(e, 1) },
			"Kick":  func(e *plugins.NpcInteractionEvent) bool { return shared.skullKick(e, 4) },
			"Shoot": func(e *plugins.NpcInteractionEvent) bool { return shared.skullKick(e, 9) },
			"Show-Goal": func(e *plugins.NpcInteractionEvent) bool {
				shared.mu.Lock()
				gameState := shared.skullGames[e.Player]
				shared.mu.Unlock()
				if gameState == nil || gameState.npc != e.NPC {
					return true
				}
				goal := skullGoalAt(gameState.scored)
				gameState.showingGoal = true
				// sendPositionalHint defaults: tilePosition 2, height 0, plane 0.
				skullSendHint(e.Player, 2, goal.tile.X, goal.tile.Y, 0, (2&0x07)<<2)
				return true
			},
		})
		api.OnNpcDialogueVariant(func(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
			if variant := shared.skullVariant(ctx.Player, ctx.NpcID); variant != "" {
				return plugins.DialogueVariant(variant)
			}
			return nil
		})
		talk := func(event *plugins.NpcInteractionEvent) bool {
			variant := shared.skullVariant(event.Player, event.NpcID)
			if variant == "" {
				variant = "standard-dialogue"
			}
			name := event.DefinitionName
			req := &game.StartNamedRequest{
				Player: event.Player, NPC: event.NPC,
				NPCID: event.NpcID, HasNPCID: true,
				DefinitionName: name, DefinitionID: event.NpcID,
				Variant: variant, VariantPage: name,
				HasVariant: true, VariantIsObject: true, Exact: true,
			}
			shared.emitEvent(plugins.NpcDialogueStartEventName, req)
			return req.Handled
		}
		api.OnNpcInteraction("Skullball Boss", map[string]plugins.NpcInteractionHandler{"Talk-To": talk})
		api.OnNpcInteraction("Skullball Trainer", map[string]plugins.NpcInteractionHandler{"Talk-To": talk})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event.Player == nil || event.NPCID != shared.npcID("werewolf_skullballboss") {
				return
			}
			switch event.StepID {
			case "9-jEF4", "AZK3fS":
				event.Handled = true
				if event.Player.Skills().CurrentLevel(game.SkillAgility) < 25 {
					event.Player.SendMessage("You need an Agility level of 25 to play skullball.")
					return
				}
				shared.skullSpawnBall(event.Player)
			case "VGXgYE":
				event.Handled = true
				shared.skullRemoveBall(event.Player)
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			shared.skullRemoveBall(event.Player)
		})
		arena := game.NewArea("WerewolfSkullball", []game.Boundary{
			game.NewBoundary(3549, 3582, 9856, 9915, 0),
		})
		arena.PostLeaveHook = func(actor game.AreaActor, _ bool) {
			if p := actor.AsPlayer(); p != nil {
				shared.skullRemoveBall(p)
			}
		}
		api.RegisterArea(arena)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			if shared.skullOn {
				return
			}
			shared.skullOn = true
			shared.everyTick(shared.skullRoll)
		})
	},
}
