package construction

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — TipJar.Construction.js (151 lines): the tip
// jar — guests tip the house owner; the owner checks the
// jar, mutes the tip broadcast, or banks the jar on logout.
//
// The jar lives in the house save under "tipJar":
// {coins, platinum, muted, bankOnLogout}. The ironman check
// is an emit-only map payload: with no producer the mode
// stays "none" and the player is treated as non-ironman.

// tipJarState is the jar's saved state.
type tipJarState struct {
	Coins        int
	Platinum     int
	Muted        bool
	BankOnLogout bool
}

// tipJarOf reads the jar state from a house save.
func tipJarOf(save map[string]any) tipJarState {
	state := tipJarState{}
	raw := extraMap(save, "tipJar")
	if raw == nil {
		return state
	}
	state.Coins = numInt(raw["coins"])
	state.Platinum = numInt(raw["platinum"])
	state.Muted, _ = raw["muted"].(bool)
	state.BankOnLogout, _ = raw["bankOnLogout"].(bool)
	return state
}

// saveTipJar writes the jar state to a house save.
func saveTipJar(save map[string]any, state tipJarState) {
	raw := extraMap(save, "tipJar")
	if raw == nil {
		return
	}
	raw["coins"] = state.Coins
	raw["platinum"] = state.Platinum
	raw["muted"] = state.Muted
	raw["bankOnLogout"] = state.BankOnLogout
}

// tipJarAt returns the tip jar an event clicked, when the
// player is in a house.
func (s *shared) tipJarAt(ev *plugins.ObjectInteractionEvent) (*House, bool) {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return nil, false
	}
	house, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || b.Key != "TIP_JAR" {
		return nil, false
	}
	return house, true
}

// isIronman lives in house.go (shared by every unit in this
// package): the house version matches House.Construction.js
// isIronman (explicit ironman / ultimate / hardcore modes).

// tipJarUse shows the jar's contents to the owner, or asks a
// guest to tip (TipJar.Construction.js:26-40).
func (s *shared) tipJarUse(ev *plugins.ObjectInteractionEvent) bool {
	house, ok := s.tipJarAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	state := tipJarOf(house.Save)
	if house.Owner == p {
		if state.Coins == 0 && state.Platinum == 0 {
			p.SendMessage("Your tip jar is empty.")
			return true
		}
		p.SendMessage("Your tip jar contains " + tipJarContents(state) + ".")
		return true
	}
	if s.isIronman(p) {
		p.SendMessage("As an ironman, you cannot tip other players.")
		return true
	}
	promptAmount(p, "How much would you like to tip?", func(amount int) {
		s.tipJarTip(p, house, amount)
	})
	return true
}

// tipJarContents formats the jar's contents
// (TipJar.Construction.js:42-48).
func tipJarContents(state tipJarState) string {
	if state.Coins > 0 && state.Platinum > 0 {
		return formatCoins(state.Coins) + " coins and " + formatCoins(state.Platinum) + " platinum tokens"
	}
	if state.Coins > 0 {
		return formatCoins(state.Coins) + " coins"
	}
	return formatCoins(state.Platinum) + " platinum tokens"
}

// formatCoins lives in servants.go (shared by every unit in this
// package).

// tipJarTip tips the jar (TipJar.Construction.js:50-72).
func (s *shared) tipJarTip(p *game.Player, house *House, amount int) {
	if amount <= 0 {
		return
	}
	coins := s.objID("coins", "Coins")
	platinum := s.objID("platinum", "Platinum token")
	if p.Inventory().GetAmount(coins) >= amount {
		p.Inventory().Delete(coins, amount)
		state := tipJarOf(house.Save)
		state.Coins += amount
		saveTipJar(house.Save, state)
		s.announceTip(p, house, amount, "coins")
		return
	}
	if p.Inventory().GetAmount(platinum) >= amount {
		p.Inventory().Delete(platinum, amount)
		state := tipJarOf(house.Save)
		state.Platinum += amount
		saveTipJar(house.Save, state)
		s.announceTip(p, house, amount, "platinum tokens")
		return
	}
	p.SendMessage("You don't have that much to tip.")
}

// announceTip broadcasts a tip to the house owner
// (TipJar.Construction.js:74-80).
func (s *shared) announceTip(p *game.Player, house *House, amount int, what string) {
	p.Inventory().RefreshItems()
	state := tipJarOf(house.Save)
	if state.Muted {
		return
	}
	if house.Owner != nil && house.Owner != p {
		house.Owner.SendMessage(p.GetDisplayName() + " tipped " + formatCoins(amount) + " " + what + " into your tip jar.")
	}
}

// tipJarItem tips coins / platinum onto the jar
// (TipJar.Construction.js:82-92).
func (s *shared) tipJarItem(ev *plugins.ItemOnObjectEvent) bool {
	if ev == nil || ev.Player == nil {
		return false
	}
	house, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || b.Key != "TIP_JAR" {
		return false
	}
	coins := s.objID("coins", "Coins")
	platinum := s.objID("platinum", "Platinum token")
	if ev.ItemID != coins && ev.ItemID != platinum {
		return false
	}
	p := ev.Player
	if house.Owner == p {
		p.SendMessage("You can't tip yourself.")
		return true
	}
	if s.isIronman(p) {
		p.SendMessage("As an ironman, you cannot tip other players.")
		return true
	}
	amount := p.Inventory().GetAmount(ev.ItemID)
	promptAmount(p, "How much would you like to tip?", func(n int) {
		if n > amount {
			n = amount
		}
		s.tipJarTip(p, house, n)
	})
	return true
}

// tipJarSetup toggles the jar's mute / bank-on-logout
// (TipJar.Construction.js:94-120).
func (s *shared) tipJarSetup(ev *plugins.ObjectInteractionEvent) bool {
	house, ok := s.tipJarAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	if house.Owner != p {
		p.SendMessage("Only the house owner can change that.")
		return true
	}
	state := tipJarOf(house.Save)
	muteLabel := "Mute tip messages: <col=7f0000>Off</col>"
	if state.Muted {
		muteLabel = "Mute tip messages: <col=004f00>On</col>"
	}
	bankLabel := "Bank on logout: <col=7f0000>Off</col>"
	if state.BankOnLogout {
		bankLabel = "Bank on logout: <col=004f00>On</col>"
	}
	pairs := []any{
		muteLabel, func() {
			st := tipJarOf(house.Save)
			st.Muted = !st.Muted
			saveTipJar(house.Save, st)
		},
		bankLabel, func() {
			st := tipJarOf(house.Save)
			st.BankOnLogout = !st.BankOnLogout
			saveTipJar(house.Save, st)
		},
		"Close", func() {},
	}
	s.multiPrompt(p, "Tip jar setup", pairs...)
	return true
}

// tipJarLogout banks the jar on the owner's logout
// (TipJar.Construction.js:122-140).
func (s *shared) tipJarLogout(ev *plugins.PlayerLogoutEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	house := houseFor(ev.Player)
	if house == nil || house.Owner != ev.Player {
		return
	}
	state := tipJarOf(house.Save)
	if !state.BankOnLogout || (state.Coins == 0 && state.Platinum == 0) {
		return
	}
	p := ev.Player
	if state.Coins > 0 {
		if bank := p.Bank(game.BankGetTabForItem(p, s.objID("coins", "Coins"))); bank != nil {
			bank.Adds(s.objID("coins", "Coins"), state.Coins)
		}
	}
	if state.Platinum > 0 {
		if bank := p.Bank(game.BankGetTabForItem(p, s.objID("platinum", "Platinum token"))); bank != nil {
			bank.Adds(s.objID("platinum", "Platinum token"), state.Platinum)
		}
	}
	state.Coins, state.Platinum = 0, 0
	saveTipJar(house.Save, state)
}

// registerTipJar wires the tip jar
// (TipJar.Construction.js attachTipJar:142-151).
func (s *shared) registerTipJar(api *plugins.Api) {
	api.OnObjectInteractionNamed("Tip jar", map[string]plugins.ObjectInteractionHandler{
		"Use":   func(ev *plugins.ObjectInteractionEvent) bool { return s.tipJarUse(ev) },
		"Setup": func(ev *plugins.ObjectInteractionEvent) bool { return s.tipJarSetup(ev) },
	})
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) {
		s.tipJarItem(ev)
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnPlayerLogout(func(ev *plugins.PlayerLogoutEvent) {
		s.tipJarLogout(ev)
	})
}
