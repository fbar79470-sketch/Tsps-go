package smallbatch

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 207 gap fixes: dead actions whose owner core had
// landed without wiring the seam.
//
//   - Clans gains guest state: Duel Arena's
//     clans:release-guest fired unheard and there was no
//     way to guest in a clan at all.
//   - Ironman answers the veto hooks other cores emit:
//     duelarena:can-stake and grand-exchange:can-open
//     (ironmen could stake duels and open the GE).

// --- Clans guest -----------------------------------------------------------

const clansGuestAttr207 = "clans:guest"

// clansGuest207 is the player's guest clan, "" when not
// guesting.
func clansGuest207(p *game.Player) string {
	if p == nil {
		return ""
	}
	guest, _ := p.GetAttribute(clansGuestAttr207).(string)
	return guest
}

// registerClans207 wires the Phase 207 Clans seams.
func registerClans207(api *plugins.Api) {
	api.PersistAttribute(clansGuestAttr207, "")
	// Duel Arena's group view releases the guest clan
	// before joining; the player's own clan is untouched.
	api.OnCustomEvent("clans:release-guest", func(payload any) {
		if p := payloadPlayer197(payload); p != nil {
			p.SetAttribute(clansGuestAttr207, "")
		}
	})
	api.OnCustomEvent("clans:guest", func(payload any) {
		req, ok := payload.(map[string]any)
		if !ok {
			return
		}
		if p, _ := req["player"].(*game.Player); p != nil {
			req["clan"] = clansGuest207(p)
		}
	})
}

// clansGuestCommand207 is ::clans guest <name> /
// ::clans guest leave.
func clansGuestCommand207(p *game.Player, rest string) {
	if strings.EqualFold(rest, "leave") || rest == "" {
		if clansGuest207(p) == "" {
			p.SendMessage("You are not guesting in a clan. " +
				"::clans guest <name> to guest in one.")
			return
		}
		p.SetAttribute(clansGuestAttr207, "")
		p.SendMessage("You leave the clan you were guesting in.")
		return
	}
	own, _ := p.GetAttribute("clans:own").(string)
	if strings.EqualFold(own, rest) {
		p.SendMessage("That is your own clan.")
		return
	}
	clans199.mu.Lock()
	exists := clans199.clans[strings.ToLower(rest)] != nil
	clans199.mu.Unlock()
	if !exists {
		p.SendMessage("No clan by that name.")
		return
	}
	p.SetAttribute(clansGuestAttr207, rest)
	p.SendMessage("You are now guesting in " + rest + ".")
}

// --- Ironman restrictions --------------------------------------------------

// registerIronman207 wires the Phase 207 Ironman vetoes.
func registerIronman207(api *plugins.Api) {
	// Duel Arena staking: no ironman mode may stake
	// (typed CanStakeRequest by reflection, map shape
	// beside it).
	api.OnCustomEvent("duelarena:can-stake", func(payload any) {
		p := payloadPlayer197(payload)
		if p == nil || ironmanMode194(p) == "none" {
			return
		}
		setPayloadField197(payload, "Allow", false)
		setPayloadField197(payload, "Message",
			"Ironmen cannot stake duels.")
	})
	// Grand Exchange: no ironman mode may open it.
	api.OnCustomEvent("grand-exchange:can-open", func(payload any) {
		req, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := req["player"].(*game.Player)
		if p == nil || ironmanMode194(p) == "none" {
			return
		}
		req["allow"] = false
		req["message"] = "Ironmen cannot use the Grand Exchange."
	})
}
