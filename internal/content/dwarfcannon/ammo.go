package dwarfcannon

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Cannonballs (Ammo.DwarfCannon.js): loading, "Fire",
// "Empty" and "Load X" as captured. Granite balls go in
// first and must be used up before steel ones load
// (Wiki).

// Ours upstream (not captured).
const (
	msgNotYours = "This isn't your cannon."
	msgNoBalls  = "You need to load the cannon with cannonballs first."
	msgFull     = "Your cannon is already fully loaded."
	msgNoSpace  = "You need more inventory space to unload your cannon."
)

// loadFromInventory takes up to amount balls from the
// owner's inventory, granite first (Wiki). Returns how
// many.
func (s *shared) loadFromInventory(c *cannon, amount int) int {
	p := c.player
	if p == nil || c.gone {
		return 0
	}
	inv := p.Inventory()
	loaded := 0
	room := func() int {
		return min(s.capacity(p)-c.balls(), amount-loaded)
	}
	if granite := min(room(), inv.GetAmount(graniteBallItem)); granite > 0 {
		inv.Delete(graniteBallItem, granite)
		c.granite += granite
		loaded += granite
		p.SendMessage("You load the cannon with " + itoa(granite) +
			" granite cannonball" + plural(granite) + ".")
	}
	steel := 0
	if c.granite == 0 {
		steel = min(room(), inv.GetAmount(steelBallItem))
	}
	if steel > 0 {
		inv.Delete(steelBallItem, steel)
		c.steel += steel
		loaded += steel
		p.SendMessage("You load the cannon with " + itoa(steel) +
			" cannonball" + plural(steel) + ".")
	}
	if loaded > 0 {
		s.save(c)
		s.sendVars(c)
	}
	return loaded
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ownCannon is the player's own cannon at loc; someone
// else's is refused (claimed), anything else falls
// through (nil, unclaimed).
func (s *shared) ownCannon(p *game.Player, loc game.Location) (*cannon, bool) {
	c := s.cannonAt(loc)
	if c == nil {
		return nil, false
	}
	if c.owner != p.Username {
		p.SendMessage(msgNotYours)
		return nil, true
	}
	return c, true
}

func (s *shared) fireAction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.fire(event.Player, event.Location)
}

// fire is "Fire": tops the cannon up from the inventory,
// then starts it turning (captured).
func (s *shared) fire(p *game.Player, loc game.Location) bool {
	c, claimed := s.ownCannon(p, loc)
	if c == nil {
		return claimed
	}
	s.loadFromInventory(c, s.capacity(p))
	if c.balls() == 0 {
		p.SendMessage(msgNoBalls)
		return true
	}
	if !c.firing {
		c.firing = true
		// The firing flag goes out the next tick, and
		// the barrel turns from the one after.
		c.firedAt = s.cycle()
	}
	return true
}

// stopFiring stops firing; the flag clears the next tick
// (captured).
func (s *shared) stopFiring(c *cannon) {
	c.firing = false
	s.later(1, func() {
		if c.player != nil {
			c.player.SendVarp(varpFiring, 0)
		}
	})
}

func (s *shared) emptyAction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.empty(event.Player, event.Location)
}

// empty is "Empty": every ball back to the inventory,
// with the captured message.
func (s *shared) empty(p *game.Player, loc game.Location) bool {
	c, claimed := s.ownCannon(p, loc)
	if c == nil {
		return claimed
	}
	if !s.giveBalls(p, c) {
		return true
	}
	s.stopFiring(c)
	return true
}

// giveBalls puts the cannon's balls in the inventory;
// false (and a message) without room. The preview is
// stack-headroom aware, as upstream.
func (s *shared) giveBalls(p *game.Player, c *cannon) bool {
	type ret struct {
		item game.Item
		name string
	}
	var returns []ret
	if c.steel > 0 {
		returns = append(returns, ret{game.NewItem(steelBallItem, c.steel), "Steel cannonball"})
	}
	if c.granite > 0 {
		returns = append(returns, ret{game.NewItem(graniteBallItem, c.granite), "Granite cannonball"})
	}
	preview := game.NewInventory(p)
	preview.SetItems(p.Inventory().Items())
	for _, r := range returns {
		if preview.GetAddableAmount(r.item) < r.item.Amount() {
			p.SendMessage(msgNoSpace)
			return false
		}
		preview.Add(r.item, false)
	}
	for _, r := range returns {
		p.Inventory().Add(r.item, true)
		p.SendMessage("You unload your cannon and receive " + r.name +
			" x " + itoa(r.item.Amount()) + ".")
	}
	c.steel, c.granite = 0, 0
	s.save(c)
	s.sendVars(c)
	return true
}

func (s *shared) loadXAction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.loadX(event.Player, event.Location)
}

// loadX is "Load X": the first time asks how many; after
// that, loads that many (captured).
func (s *shared) loadX(p *game.Player, loc game.Location) bool {
	c, claimed := s.ownCannon(p, loc)
	if c == nil {
		return claimed
	}
	if amount := attrInt(p.GetAttribute(loadXAttr)); amount > 0 {
		switch {
		case c.balls() >= s.capacity(p):
			p.SendMessage(msgFull)
		case s.loadFromInventory(c, amount) == 0:
			p.SendMessage(msgNoBalls)
		}
		return true
	}
	s.askLoadX(p)
	return true
}

func (s *shared) askLoadX(p *game.Player) {
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(varbitBusy, 1)
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) { s.setLoadX(p, amount) },
	})
	if p.Session != nil {
		// sendEnterAmountPrompt: script 108 (crafting
		// precedent for content sending the frame).
		p.Session.SendPacket(protocol.EncodeRunClientScript(108,
			[]protocol.ScriptArg{protocol.ScriptArgString(
				"Set load-x cannonballs (1 - " + itoa(s.capacity(p)) + "):")}))
	}
}

func (s *shared) setLoadX(p *game.Player, entered int) {
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(varbitBusy, 0)
	}
	if entered <= 0 {
		return
	}
	amount := min(s.capacity(p), entered)
	p.SetAttribute(loadXAttr, amount)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(varbitLoadX, amount)
	}
	p.SendMessage("You will now load " + itoa(amount) +
		" cannonballs when using Load-x.")
}

// All Settings > Gameplay: "Load-x value when using the
// Dwarf multicannon" asks as the cannon's own Load X.
const loadXSetting = 450

func (s *shared) loadXSettingClicked(payload any) {
	switch event := payload.(type) {
	case map[string]any:
		p, _ := event["player"].(*game.Player)
		settingID := attrInt(event["settingId"])
		if p == nil || settingID != loadXSetting {
			return
		}
		event["handled"] = true
		s.askLoadX(p)
	case *settingClickedEvent:
		if event == nil || event.Player == nil ||
			event.SettingID != loadXSetting {
			return
		}
		event.Handled = true
		s.askLoadX(event.Player)
	}
}

type settingClickedEvent struct {
	Player    *game.Player
	SettingID int
	Handled   bool
}
