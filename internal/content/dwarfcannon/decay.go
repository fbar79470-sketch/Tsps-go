package dwarfcannon

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Decay, repair, pick-up and login/logout
// (Decay.DwarfCannon.js): 25 minutes set up it breaks;
// 10 more unrepaired and it's gone, and Nulodion
// replaces it. A cannon stands through logout (and
// death — no death hook upstream); a restart or world
// hop leaves it lost.

const (
	msgPickUpSpace = "You need more inventory space to pick up your cannon."
	msgBroken      = "Your cannon has broken!"
	msgRepaired    = "You repair your cannon, restoring it to working order."
	msgDecayed     = "<col=ef1020>Your cannon has decayed. Speak to Nulodion to get a new one!"
	msgPickUp      = "You pick up the cannon. It's really heavy."
)

func (s *shared) decayTick(c *cannon) {
	c.age++
	switch {
	case c.age >= loseTicks:
		s.lose(c)
	case c.age >= breakTicks && c.stage == 4 && !c.broken:
		c.broken = true
		if c.firing {
			s.stopFiring(c)
		}
		s.setLoc(c, c.kind.broken)
		if c.player != nil {
			c.player.SendMessage(msgBroken)
		}
	}
}

// lose is the cannon despawning for good: Nulodion
// replaces it, balls and all.
func (s *shared) lose(c *cannon) {
	p := c.player
	s.forget(c)
	if p == nil {
		return
	}
	lost := map[string]any{"kind": c.kind.name, "stage": c.stage}
	if c.balls() > 0 {
		lost["steel"] = c.steel
		lost["granite"] = c.granite
	}
	p.SetAttribute(lostAttr, lost)
	p.SetAttribute(stateAttr, nil)
	clearVars(p)
	p.SendMessage(msgDecayed)
}

func (s *shared) repairAction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.repair(event.Player, event.Location)
}

func (s *shared) repair(p *game.Player, loc game.Location) bool {
	c, claimed := s.ownCannon(p, loc)
	if c == nil {
		return claimed
	}
	if !c.broken {
		return true
	}
	c.broken = false
	c.age = 0
	s.setLoc(c, c.kind.locs[3])
	p.SendMessage(msgRepaired)
	return true
}

func (s *shared) pickUpAction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.pickUp(event.Player, event.Location)
}

// pickUp is "Pick-up": parts and balls back, atomically
// (preview first, stack headroom included).
func (s *shared) pickUp(p *game.Player, loc game.Location) bool {
	c, claimed := s.ownCannon(p, loc)
	if c == nil {
		return claimed
	}
	var returns []game.Item
	for stage := 0; stage < c.stage; stage++ {
		returns = append(returns, game.NewItem(c.kind.parts[stage], 1))
	}
	if c.steel > 0 {
		returns = append(returns, game.NewItem(steelBallItem, c.steel))
	}
	if c.granite > 0 {
		returns = append(returns, game.NewItem(graniteBallItem, c.granite))
	}
	preview := game.NewInventory(p)
	preview.SetItems(p.Inventory().Items())
	for _, item := range returns {
		if preview.GetAddableAmount(item) < item.Amount() {
			p.SendMessage(msgPickUpSpace)
			return true
		}
		preview.Add(item, false)
	}
	p.SendTypedMessage(105, msgPickUp, "") // ChatType.SPAM
	s.forget(c)
	p.SetAttribute(stateAttr, nil)
	clearVars(p)
	for _, item := range returns {
		p.Inventory().Add(item, true)
	}
	if snd := senderOf(p); snd != nil {
		snd.SendSound(soundPickUp, 1, 0)
	}
	return true
}

// detach is logout: the cannon stays up; setup stalls
// where it is (nextPart needs the owner).
func (s *shared) detach(p *game.Player) {
	c := s.cannonOf(p)
	if c == nil {
		return
	}
	if c.firing {
		s.stopFiring(c)
	}
	c.player = nil
}

// reattach is login: the load-x varbit again, and
// either the standing cannon's vars or the decayed
// message for a cannon lost to a restart/world hop.
func (s *shared) reattach(p *game.Player) {
	if amount := attrInt(p.GetAttribute(loadXAttr)); amount > 0 {
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(varbitLoadX, amount)
		}
	}
	if c := s.cannonOf(p); c != nil {
		c.player = p
		s.resendVars(c)
		return
	}
	state := attrMap(p.GetAttribute(stateAttr))
	if state == nil {
		return
	}
	kindName, _ := state["kind"].(string)
	k, ok := kinds[kindName]
	if !ok {
		return
	}
	lost := map[string]any{
		"kind": k.name, "stage": attrInt(state["stage"]),
	}
	if attrInt(state["steel"])+attrInt(state["granite"]) > 0 {
		lost["steel"] = attrInt(state["steel"])
		lost["granite"] = attrInt(state["granite"])
	}
	p.SetAttribute(lostAttr, lost)
	p.SetAttribute(stateAttr, nil)
	clearVars(p)
	p.SendMessage(msgDecayed)
}

// fastForwardDecay is ::cannondecay (developer).
func (s *shared) fastForwardDecay(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	c := s.cannonOf(p)
	if c == nil {
		p.SendMessage("You have no cannon set up.")
		return true
	}
	if c.broken {
		c.age = loseTicks - 1
		p.SendMessage("Your cannon will be gone next tick.")
		return true
	}
	c.age = breakTicks - 1
	p.SendMessage("Your cannon will break next tick.")
	return true
}
