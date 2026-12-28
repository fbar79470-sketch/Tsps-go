package areas

import (
	"strings"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// PortPhasmatysBarrier (344): energy barrier toll, bedsheet
// refusal, Ghost guard variants/conditions/actions.

const (
	ectoTokenID       = 4278
	ghostGuardID      = 3007
	barrierMayNotPass = "The ghostly guards wail at you incomprehensibly, and though you cannot understand their exact words you understand their meaning - you may not pass the barriers of Port Phasmatys."
	barrierTooFew     = "You don't have enough tokens to pay the toll."
	barrierPaid       = "You pay the 2 ectoken toll to enter Port Phasmatys."
	barrierBedsheet   = "You can't pass the barriers of Port Phasmatys while wearing the bedsheet."
	barrierFreeLine   = "All visitors to Port Phasmatys must pay a toll charge of 2 Ectotokens. However,"
)

type barrier struct {
	loc  game.Location
	face int
}

func (s *state) barrierQuestComplete(p *game.Player) bool {
	req := &game.QuestStateRequest{Player: p, Key: "Ghosts Ahoy"}
	s.emitEvent("quest:is-complete", req)
	return req.Complete
}

func (s *state) barrierPassFree(p *game.Player) bool {
	req := &game.QuestStageRequest{Player: p, Key: "Ghosts Ahoy"}
	s.emitEvent("quest:get-stage", req)
	return s.barrierQuestComplete(p) || req.Stage >= 7
}

func barrierCrossing(b barrier, x, y, z int) []game.Location {
	if z != b.loc.Z {
		return nil
	}
	if b.face%2 == 0 {
		if y < b.loc.Y || y > b.loc.Y+1 || abs(x-b.loc.X) != 1 {
			return nil
		}
		return []game.Location{{X: b.loc.X, Y: y, Z: z}, {X: b.loc.X + (b.loc.X - x), Y: y, Z: z}}
	}
	if x < b.loc.X || x > b.loc.X+1 || abs(y-b.loc.Y) != 1 {
		return nil
	}
	return []game.Location{{X: x, Y: b.loc.Y, Z: z}, {X: x, Y: b.loc.Y + (b.loc.Y - y), Z: z}}
}

func barrierStartTiles(b barrier) []game.Location {
	x, y, z := b.loc.X, b.loc.Y, b.loc.Z
	if b.face%2 == 0 {
		return []game.Location{
			{X: x - 1, Y: y, Z: z}, {X: x - 1, Y: y + 1, Z: z},
			{X: x + 1, Y: y, Z: z}, {X: x + 1, Y: y + 1, Z: z},
		}
	}
	return []game.Location{
		{X: x, Y: y - 1, Z: z}, {X: x + 1, Y: y - 1, Z: z},
		{X: x, Y: y + 1, Z: z}, {X: x + 1, Y: y + 1, Z: z},
	}
}

func barrierEntering(b barrier, x, y int) bool {
	switch b.face & 3 {
	case 0:
		return x > b.loc.X
	case 1:
		return y < b.loc.Y
	case 2:
		return x < b.loc.X
	default:
		return y > b.loc.Y
	}
}

func barrierCrossingFrom(p *game.Player, b barrier, from *game.Location) []game.Location {
	at := p.Location()
	start := at
	if from != nil {
		start = *from
	}
	path := barrierCrossing(b, start.X, start.Y, at.Z)
	if path == nil {
		return nil
	}
	if start.X == at.X && start.Y == at.Y {
		return path
	}
	return append([]game.Location{{X: start.X, Y: start.Y, Z: at.Z}}, path...)
}

func (s *state) barrierWalkThrough(p *game.Player, b barrier, from *game.Location) bool {
	if agility.IsBusy(p) {
		return false
	}
	steps := barrierCrossingFrom(p, b, from)
	if steps == nil {
		return false
	}
	face := steps[len(steps)-2]
	agility.RunObstacle(p, nil, []agility.ObstacleStep{
		agility.RunStep(func(player *game.Player) { player.SetPositionToFace(&face) }),
		agility.WaitStep(1),
		agility.WalkStep(steps...),
	}, false)
	return true
}

func (s *state) barrierPayAndCross(p *game.Player, b barrier, from *game.Location) bool {
	if agility.IsBusy(p) || barrierCrossingFrom(p, b, from) == nil {
		return false
	}
	start := p.Location()
	if from != nil {
		start = *from
	}
	if !barrierEntering(b, start.X, start.Y) {
		return s.barrierWalkThrough(p, b, from)
	}
	if p.Inventory().GetAmount(ectoTokenID) < 2 {
		p.SendMessage(barrierTooFew)
		return false
	}
	p.Inventory().DeleteNumber(ectoTokenID, 2)
	p.SendTypedMessage(spamChatType, barrierPaid, "")
	return s.barrierWalkThrough(p, b, from)
}

func barrierWearingBedsheet(p *game.Player) bool {
	id := p.Equipment().ItemAt(game.HeadSlot).ID()
	return id == 4284 || id == 4285
}

func (s *state) barrierStartGuard(p *game.Player, variant string) {
	req := &game.StartNamedRequest{
		Player: p, NPCID: ghostGuardID, HasNPCID: true,
		DefinitionName: "Ghost guard", DefinitionID: ghostGuardID,
		Variant: variant, VariantPage: "Ghost guard",
		HasVariant: true, VariantIsObject: true, Exact: true,
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
}

func (s *state) barrierOf(event *plugins.ObjectInteractionEvent) (barrier, bool) {
	if id := s.locID("ahoy_town_barrier_multi"); id < 0 || event.ObjectID != id || event.Object == nil {
		return barrier{}, false
	}
	return barrier{loc: event.Object.Location(), face: event.Object.Face()}, true
}

func (s *state) barrierPass(event *plugins.ObjectInteractionEvent) bool {
	b, ok := s.barrierOf(event)
	if !ok {
		return false
	}
	p := event.Player
	if barrierWearingBedsheet(p) {
		statementDialogue(p, barrierBedsheet)
		return true
	}
	at := p.Location()
	if s.barrierPassFree(p) ||
		(barrierCrossing(b, at.X, at.Y, at.Z) != nil && !barrierEntering(b, at.X, at.Y)) {
		s.barrierWalkThrough(p, b, nil)
		return true
	}
	s.barrierStartGuard(p, "standard-dialogue-before-or-during-ghosts-ahoy")
	return true
}

func (s *state) barrierPayToll(event *plugins.ObjectInteractionEvent) bool {
	b, ok := s.barrierOf(event)
	if !ok {
		return false
	}
	p := event.Player
	if barrierWearingBedsheet(p) {
		statementDialogue(p, barrierBedsheet)
		return true
	}
	if s.barrierPassFree(p) {
		s.barrierWalkThrough(p, b, nil)
		return true
	}
	if !understandsGhosts(p) {
		p.SendMessage(barrierMayNotPass)
		return true
	}
	at := p.Location()
	if barrierCrossing(b, at.X, at.Y, at.Z) != nil &&
		barrierEntering(b, at.X, at.Y) &&
		p.Inventory().GetAmount(ectoTokenID) < 2 {
		p.SendMessage(barrierTooFew)
		s.barrierStartGuard(p, "standard-dialogue-before-or-during-ghosts-ahoy")
		return true
	}
	s.barrierPayAndCross(p, b, nil)
	return true
}

func (s *state) barrierGuardNear(p *game.Player) (barrier, *game.Location, bool) {
	objects := s.objectManager()
	barrierID := s.locID("ahoy_town_barrier_multi")
	if objects == nil || barrierID < 0 {
		return barrier{}, nil, false
	}
	at := p.Location()
	var best barrier
	var bestFrom *game.Location
	bestDist := 2
	for dx := -3; dx <= 3; dx++ {
		for dy := -3; dy <= 3; dy++ {
			tile := game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z}
			obj := objects.Get(barrierID, tile)
			if obj == nil {
				continue
			}
			candidate := barrier{loc: obj.Location(), face: obj.Face()}
			for _, start := range barrierStartTiles(candidate) {
				dist := max(abs(start.X-at.X), abs(start.Y-at.Y))
				if dist <= 1 && dist < bestDist {
					best, bestDist = candidate, dist
					from := start
					bestFrom = &from
				}
			}
		}
	}
	return best, bestFrom, bestFrom != nil
}

func (s *state) barrierGuardWavesOn(p *game.Player) {
	if !s.barrierPassFree(p) {
		return
	}
	if b, from, ok := s.barrierGuardNear(p); ok {
		s.barrierWalkThrough(p, b, from)
	}
}

func (s *state) barrierIsGuard(npcID int) bool {
	if s.defs == nil {
		return npcID == ghostGuardID
	}
	def := s.defs.GetNpc(npcID)
	return def != nil && def.Name == "Ghost guard"
}

var PortPhasmatysBarrierPlugin = plugins.Plugin{
	Name:        "PortPhasmatysBarrier",
	Description: "Port Phasmatys energy barriers and Ghost guards: a 2 ecto-token toll before Ghosts Ahoy, free passage after.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnObjectInteractionNamed("Energy Barrier", map[string]plugins.ObjectInteractionHandler{
			"Pass":             shared.barrierPass,
			"Pay-toll(2-Ecto)": shared.barrierPayToll,
		})
		api.OnNpcDialogueVariant(func(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
			if !shared.barrierIsGuard(ctx.NpcID) {
				return nil
			}
			if shared.barrierQuestComplete(ctx.Player) {
				return plugins.DialogueVariant("standard-dialogue-after-ghosts-ahoy")
			}
			return plugins.DialogueVariant("standard-dialogue-before-or-during-ghosts-ahoy")
		})
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if !shared.barrierIsGuard(event.NpcID) {
				return nil
			}
			switch event.Text {
			case "If the player wears either a ghostspeak amulet or the Morytania legs 2 or above:":
				return boolPtr(understandsGhosts(event.Player))
			case "If the player does not wear either a ghostspeak amulet or the Morytania legs 2 or above:":
				return boolPtr(!understandsGhosts(event.Player))
			case "If the player has at least 2 Ectotokens:":
				return boolPtr(event.Player.Inventory().GetAmount(ectoTokenID) >= 2)
			case "If the player has fewer than 2 Ectotokens:":
				return boolPtr(event.Player.Inventory().GetAmount(ectoTokenID) < 2)
			}
			return nil
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || !shared.barrierIsGuard(event.NPCID) {
				return
			}
			if event.StepID == "v-Asrg" {
				shared.barrierGuardWavesOn(event.Player)
				return
			}
			if event.StepID != "XeyqNB" {
				return
			}
			event.Handled = true
			event.End = true
			if !understandsGhosts(event.Player) {
				event.Player.SendMessage(barrierMayNotPass)
				return
			}
			if b, from, ok := shared.barrierGuardNear(event.Player); ok {
				shared.barrierPayAndCross(event.Player, b, from)
			}
		})
		api.OnCustomEvent("npc-dialogue:line", func(payload any) {
			event, ok := payload.(*game.NpcDialogueLineEvent)
			if !ok || !shared.barrierIsGuard(event.NPCID) ||
				!strings.HasPrefix(event.Text, barrierFreeLine) {
				return
			}
			previous := event.After
			p := event.Player
			event.After = func() {
				if previous != nil {
					previous()
				}
				shared.barrierGuardWavesOn(p)
			}
		})
	},
}
