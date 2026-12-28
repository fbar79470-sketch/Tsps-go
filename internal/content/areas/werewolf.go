package areas

import (
	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// WerewolfAgility (250): Charos trapdoor/guard, ladder claims,
// stick throw on first stepping stone, trainer lines, variants.

const (
	wereBossID        = 5924
	wereTrainerID     = 5926
	wereStickTrainer  = 5927
	wereGuardID       = 5928
	wereTrapdoor      = 11636
	wereTrapdoorOpen  = 11637
	wereLadder        = 11635
	wereSteppingStone = 11643
	wereSkullSlope    = 11641
	werePipe          = 11657
	wereStickID       = 4179
	wereGuardWelcome  = "Good luck down there, my friend. Remember, to the west is the main agility course, while to the east is a skullball course."
	wereGuardRefusal  = "You can't go down there, human. If it wasn't my duty to guard this trapdoor, I would be relieving you of the burden of your life right now."
	wereStickRemoved  = "The werewolf trainer removes your stick as you leave."
)

var wereZipLines = map[int]bool{11644: true, 11645: true, 11646: true}

var wereObstacleLines = []string{
	"Remember - a slow wolf is a hungry wolf!!",
	"Get on with it - you need your whiskers plucking!!!!",
	"Claws first - think later.",
	"Imagine the smell of blood in your nostrils!!!",
	"I never really wanted to be an agility trainer...",
	"It'll be worth it when you hunt!!",
	"Let's see those powerful backlegs at work!!",
	"Let the bloodlust take you!!",
	"You're the slowest wolf I've ever had the misfortune to witness!!",
	"When you're done there's a human with your name on it!!",
}

var wereZipLineLines = []string{
	"Give my regards to the ground...",
	"Don't let the spikes or the blood put you off...",
	"Now for a true test of teeth...",
}

func wearsCharos(p *game.Player) bool {
	id := p.Equipment().ItemAt(game.RingSlot).ID()
	return id == 4202 || id == 6465
}

func wereGuardSays(p *game.Player, text string) {
	say(p, []dialogueLine{{npcID: wereGuardID, text: text}}, nil)
}

func (s *state) wereReplaceTrapdoor(event *plugins.ObjectInteractionEvent, newID int) {
	objects := s.objectManager()
	if objects == nil || event.Object == nil {
		return
	}
	replacement := game.NewGameObject(newID, event.Object.Location(),
		event.Object.Type(), event.Object.Face(), nil)
	objects.Deregister(event.Object, true)
	objects.Register(replacement, true)
}

func wereRemoveSticks(p *game.Player) bool {
	amount := p.Inventory().GetAmount(wereStickID)
	if amount > 0 {
		p.Inventory().Delete(wereStickID, amount)
	}
	return amount > 0
}

func (s *state) wereClaimClimb(payload any) {
	req, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || req.Player == nil {
		return
	}
	p := req.Player
	switch req.ObjectID {
	case wereTrapdoorOpen:
		req.Handled = true
		if !wearsCharos(p) {
			wereGuardSays(p, wereGuardRefusal)
			return
		}
		wereGuardSays(p, wereGuardWelcome)
		dest := game.Location{X: 3549, Y: 9865}
		s.emitEvent("ladders:climbDown", &ladders.ClimbEvent{Player: p, Destination: &dest})
		s.after(2, func() {
			if p.Location() == dest {
				p.SendTypedMessage(spamChatType, "You climb down through the trapdoor...", "")
			}
		})
	case wereLadder:
		req.Handled = true
		if wereRemoveSticks(p) {
			p.SendMessage(wereStickRemoved)
		}
		dest := game.Location{X: 3543, Y: 3463}
		s.emitEvent("ladders:climbUp", &ladders.ClimbEvent{Player: p, Destination: &dest})
	}
}

func (s *state) wereThrowStick(p *game.Player) {
	boss := s.nearestNPCByID(p.Location(), 32, wereBossID)
	if p.Inventory().GetAmount(wereStickID) > 0 {
		if boss != nil {
			boss.ForceChat("Why didn't you hand the stick over?!!?")
		}
		return
	}
	if boss != nil {
		boss.ForceChat("FETCH!!!!!")
		start := boss.Location()
		target := game.Location{X: start.X, Y: start.Y + 30, Z: start.Z}
		game.NewProjectile(start, target, nil, 338, 30, 150, 40, 36, nil).
			WithAngle(10).WithProgress(32).SendProjectile()
	}
	landing := game.Location{
		X: 3536 + s.pickIndex(11),
		Y: 9911 + s.pickIndex(4),
	}
	s.after(5, func() {
		if p.IsRegistered() {
			s.dropForPlayer(p, wereStickID, landing)
		}
	})
}

func (s *state) wereObstacleStart(payload any) {
	event, ok := payload.(*agility.ObstacleStartEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if event.ObjectID == wereSteppingStone {
		if event.Location.X == 3538 && event.Location.Y == 9875 {
			s.wereThrowStick(p)
		}
		return
	}
	human := !wearsCharos(p)
	sayLine := func(text string) {
		if trainer := s.nearestNPCByID(p.Location(), 32, wereTrainerID); trainer != nil {
			trainer.ForceChat(text)
		}
	}
	switch {
	case wereZipLines[event.ObjectID]:
		if human {
			sayLine("Let's see how strong human teeth are...")
		} else {
			sayLine(wereZipLineLines[s.pickIndex(len(wereZipLineLines))])
		}
	case event.ObjectID == wereSkullSlope && p.Inventory().GetAmount(wereStickID) == 0:
		sayLine("You idiot - you've forgotten the stick!!!!")
	case event.ObjectID == wereSkullSlope || event.ObjectID == werePipe:
		if human {
			sayLine("You shouldn't even be here, human!")
		} else {
			sayLine(wereObstacleLines[s.pickIndex(len(wereObstacleLines))])
		}
	}
}

var WerewolfAgilityPlugin = plugins.Plugin{
	Name:        "WerewolfAgility",
	Description: "Werewolf Agility surroundings: the Ring of Charos trapdoor and guard, the stick-throwing Agility Boss and the trainers' dialogue.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnObjectInteractionNamed("Trapdoor", map[string]plugins.ObjectInteractionHandler{
			"Open": func(event *plugins.ObjectInteractionEvent) bool {
				if event.ObjectID != wereTrapdoor {
					return false
				}
				if !wearsCharos(event.Player) {
					wereGuardSays(event.Player, wereGuardRefusal)
					return true
				}
				if snd := richSenderOf(event.Player); snd != nil {
					snd.SendSoundEffect(91, 1, 0, 255)
				}
				event.Player.SendMessage("The trapdoor opens...")
				shared.wereReplaceTrapdoor(event, wereTrapdoorOpen)
				return true
			},
			"Close": func(event *plugins.ObjectInteractionEvent) bool {
				if event.ObjectID != wereTrapdoorOpen {
					return false
				}
				shared.wereReplaceTrapdoor(event, wereTrapdoor)
				return true
			},
		})
		api.OnCustomEvent("ladders:climb", shared.wereClaimClimb)
		api.OnCustomEvent("agility:obstacle-start", shared.wereObstacleStart)
		api.OnNpcDialogueVariant(func(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
			ring := wearsCharos(ctx.Player)
			switch ctx.NpcID {
			case wereGuardID, wereTrainerID, wereStickTrainer:
				if ring {
					return plugins.DialogueVariant("standard-dialogue-with-ring-of-charos")
				}
				return plugins.DialogueVariant("standard-dialogue-without-ring-of-charos")
			case wereBossID:
				if ring {
					return plugins.DialogueVariant("standard-dialogue")
				}
				return plugins.DialogueVariant("when-not-wearing-the-ring-of-charos")
			}
			return nil
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			wereRemoveSticks(event.Player)
		})
	},
}
