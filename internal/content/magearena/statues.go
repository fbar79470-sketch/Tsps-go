package magearena

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// statues.go is Statues.MageArena.js: praying at the god
// statues. The first cape an account gets lands on the floor
// at the statue's tile and advances Mage Arena I to stage 7;
// every later prayer asks how many (CreationMenu mode 23) and
// puts them straight in the pack. Also answers
// "mage-arena:cape-received" (the Charge spell gate).

const capeReceivedAttribute = "mage-arena:cape-received"

type statue struct {
	god *god
	x   int
	y   int
}

var statues = map[int]statue{
	2873: {god: godByKey("saradomin"), x: 2500, y: 4720},
	2874: {god: godByKey("zamorak"), x: 2516, y: 4720},
	2875: {god: godByKey("guthix"), x: 2507, y: 4723},
}

const (
	prayAnimation  = 645
	smokeGraphic   = 188
	smokeHeight    = 60
	capeSound      = 1930
	takeMenuMode   = 23
	chantedMessage = "You feel a rush of energy charge through your veins."
)

func chantLine(st statue) string {
	return fmt.Sprintf("You kneel and chant to %s...", st.god.name)
}

func floorLine(st statue) string {
	return chantLine(st) + " " + chantedMessage + " Suddenly a cape appears before you."
}

func packLine(st statue) string {
	return chantLine(st) + " " + chantedMessage + " Suddenly a cape appears in your pack."
}

func (s *shared) smoke(p *game.Player, st statue, dy int) {
	if snd := senderOf(p); snd != nil {
		snd.SendGraphic(smokeGraphic, smokeHeight, 0, st.x, st.y+dy, 0)
	}
	game.SendSoundEffect(p, capeSound, 1, 0, 255)
}

func (s *shared) capeOnFloor(p *game.Player, st statue) {
	s.smoke(p, st, 0)
	s.later(1, func() {
		if game.Hooks.DropGroundItem != nil {
			game.Hooks.DropGroundItem(game.NewItem(st.god.capeID, 1),
				game.Location{X: st.x, Y: st.y, Z: 0}, p)
		}
		p.SetAttribute(capeReceivedAttribute, true)
		s.recordCapeChoice(p)
		game.SendStatementDialogue(p, floorLine(st), true)
	})
}

func (s *shared) capesToPack(p *game.Player, st statue, amount int) {
	if p.Inventory() == nil {
		return
	}
	count := amount
	if free := p.Inventory().GetFreeSlots(); count > free {
		count = free
	}
	if count <= 0 {
		return
	}
	p.Inventory().Adds(st.god.capeID, count)
	s.smoke(p, st, -1)
	game.SendStatementDialogue(p, packLine(st), true)
}

func (s *shared) askHowMany(p *game.Player, st statue) {
	free := 0
	if p.Inventory() != nil {
		free = p.Inventory().GetFreeSlots()
	}
	if free <= 0 {
		sendInterfaceRemoval(p)
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	last := 1
	menu := game.NewCreationMenu("How many would you like to take?",
		[]int{st.god.capeID},
		func(_ int, amount int) { s.capesToPack(p, st, amount) },
		game.CreationMenuOptions{Mode: takeMenuMode, MaxAmount: &free, LastAmount: &last})
	if p.Session == nil {
		return
	}
	sender, ok := p.Session.(game.CreationMenuSender)
	if !ok {
		return
	}
	lastItem, hasLastItem := p.CreationMenuLastItem()
	sender.SendCreationMenu(menu, p.ItemName, lastItem, hasLastItem)
}

func (s *shared) prayAt(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	st, ok := statues[event.ObjectID]
	if !ok {
		return false
	}
	p := event.Player
	if !s.canUseRewardChamber(p) {
		p.SendMessage("You need to defeat Kolodion before claiming a god cape.")
		return true
	}
	game.SendStatementDialogue(p, chantLine(st), false)
	s.later(1, func() {
		p.PerformAnimation(prayAnimation, 10)
		s.later(1, func() {
			if p.GetAttribute(capeReceivedAttribute) == true {
				s.later(1, func() { s.askHowMany(p, st) })
			} else {
				s.capeOnFloor(p, st)
			}
		})
	})
	return true
}

// capeReceived answers "mage-arena:cape-received": whether
// the statues have given this account a god cape.
func (s *shared) capeReceived(payload any) {
	query, ok := payload.(*game.MageArenaCapeReceivedPayload)
	if !ok || query == nil || query.Player == nil {
		return
	}
	received := query.Player.GetAttribute(capeReceivedAttribute) == true
	query.Received = &received
}

// restoreCapeProgress: players who received a cape before the
// duel was implemented already unlocked the arena.
func (s *shared) restoreCapeProgress(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.Player.GetAttribute(capeReceivedAttribute) == true {
		s.recordCapeChoice(event.Player)
	}
}

func (s *shared) registerStatues(api *plugins.Api) {
	api.PersistAttribute(capeReceivedAttribute, false)
	api.OnPlayerLogin(s.restoreCapeProgress)
	for _, name := range []string{"Statue of Saradomin", "Statue of Zamorak", "Statue of Guthix"} {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Pray-at": s.prayAt,
		})
	}
	api.OnCustomEvent("mage-arena:cape-received", s.capeReceived)
}
