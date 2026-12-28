package smalls

import (
	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// AlKharidGate (objects/AlKharidGate.plugin.js). The Border
// Guard transcript is not in Go, so the guard dialogue is
// fresh but faithful; swing visuals hide/show the leaves
// for the crossing player only (named deviations, plan).

const (
	gateToll       = 10
	gateSound      = 69
	borderGuardW   = 4287
	borderGuardE   = 4288
	gateFreeStage  = 100
	gateLeafSouthY = 3227
)

var gateLeafIDs = map[int]bool{44598: true, 44599: true}

func (s *shared) princeAliStage(p *game.Player) int {
	req := &game.QuestStageRequest{Player: p, Key: "prince_ali_rescue"}
	s.emitEvent("quest:get-stage", req)
	return req.Stage
}

func hasToll(p *game.Player) bool {
	return p != nil && p.Inventory() != nil && p.Inventory().GetAmount(coinsID) >= gateToll
}

func atGate(p *game.Player, gate game.Location) bool {
	loc := p.Location()
	return loc.Z == gate.Z && abs(loc.X-gate.X) <= 1 && abs(loc.Y-gate.Y) <= 1
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// crossGate walks the player one tile past the gate line.
func (s *shared) crossGate(p *game.Player, gate game.Location, fromClick bool) {
	if p == nil || agility.IsBusy(p) || !atGate(p, gate) {
		return
	}
	from := p.Location()
	destX := gate.X - 1
	if from.X < gate.X {
		destX = gate.X
	}
	dest := game.Location{X: destX, Y: from.Y, Z: gate.Z}
	steps := []agility.ObstacleStep{agility.SoundStep(gateSound, 0)}
	if !fromClick {
		steps = append(steps, agility.WaitStep(1))
	}
	steps = append(steps, agility.WalkStep(dest))
	agility.RunObstacle(p, nil, steps, false)
}

func (s *shared) payAndCross(p *game.Player, gate game.Location, fromClick bool) {
	if !hasToll(p) {
		p.SendMessage("You don't have enough coins.")
		return
	}
	p.Inventory().DeleteNumber(coinsID, gateToll)
	p.SendMessage("You pay the guard.")
	s.crossGate(p, gate, fromClick)
}

func (s *shared) guardDialogue(p *game.Player, gate game.Location) {
	guardID := borderGuardE
	if p.Location().X < gate.X {
		guardID = borderGuardW
	}
	npcChat(p, guardID, "You must pay a toll of 10 gold coins to pass through this gate.", func() {
		optionMenu(p, "Pay the toll?", []string{"Yes, ok.", "No thanks, I'll walk around."}, func(pick int) {
			if pick != 0 {
				return
			}
			if !atGate(p, gate) {
				return
			}
			if !hasToll(p) {
				npcChat(p, guardID, "You don't have enough coins to pay the toll.", nil)
				return
			}
			s.payAndCross(p, gate, false)
		})
	})
}

func (s *shared) interceptGate(payload any) {
	req, ok := payload.(*doors.DoorToggleEvent)
	if !ok || req == nil || req.Handled || req.Player == nil || !gateLeafIDs[req.ObjectID] {
		return
	}
	req.Handled = true
	if s.princeAliStage(req.Player) >= gateFreeStage {
		s.crossGate(req.Player, req.Location, true)
		return
	}
	s.guardDialogue(req.Player, req.Location)
}

var AlKharidGatePlugin = plugins.Plugin{
	Name:        "AlKharidGate",
	Description: "Al Kharid toll gate: Border Guard dialogue and a 10 coin toll before Prince Ali Rescue, free passage after it.",
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.OnCustomEvent("door:toggle", instance.interceptGate)
		api.OnObjectInteractionNamed("Gate", map[string]plugins.ObjectInteractionHandler{
			"Pay-toll(10gp)": func(e *plugins.ObjectInteractionEvent) bool {
				if e == nil || e.Player == nil || e.Object == nil || agility.IsBusy(e.Player) {
					return false
				}
				instance.payAndCross(e.Player, e.Object.Location(), true)
				return true
			},
		})
	},
}
