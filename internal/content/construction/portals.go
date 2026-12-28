package construction

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Portals.Construction.js (197 lines): the portal
// chamber — direct portal frames to teleport spells, and use
// them to teleport.
//
// houseDestinations are the standard + Ancient + Lunar
// single teleport spells (Portals.Construction.js:7-9):
// SpellTeleports' destinations plus Lunar's singles.
// Arceuus destinations are NOT available in Go (Arceuus
// spells unported) and fail closed. Group teleports are not
// portal destinations.
//
// Directing a portal frame costs the spell's runes x100 and
// pays the spell's Magic XP x5 (frames only). A nexus
// directs at x1000 (Nexus.Construction.js). Landing tiles
// come from the spell:landing-tile answerer (Phase 51).

// portalDestinationNames are the portal destinations' spell
// names, in houseDestinations order.
var portalDestinationNames = []string{
	"varrock teleport", "lumbridge teleport", "falador teleport",
	"camelot teleport", "kourend castle teleport", "ardougne teleport",
	"civitas illa fortis teleport", "watchtower teleport", "trollheim teleport",
	"ape atoll teleport",
	"paddewwa teleport", "senntisten teleport", "kharyrll teleport",
	"lassar teleport", "dareeyak teleport", "carrallanger teleport",
	"annakarl teleport", "ghorrock teleport",
	"moonclan teleport", "ourania teleport", "waterbirth teleport",
	"barbarian teleport", "khazard teleport", "fishing guild teleport",
	"catherby teleport", "ice plateau teleport",
}

// portalFrameKeys are the portal frame buildables.
var portalFrameKeys = map[string]bool{
	"TEAK_PORTAL_FRAME": true, "MAHOGANY_PORTAL_FRAME": true, "MARBLE_PORTAL_FRAME": true,
}

// houseDestinations returns the portal destinations
// (Portals.Construction.js:7-9).
func houseDestinations() []*game.TeleportSpellInfo {
	out := []*game.TeleportSpellInfo{}
	for _, name := range portalDestinationNames {
		if spell, ok := game.LookupTeleportSpell(name); ok {
			sp := spell
			out = append(out, &sp)
		}
	}
	return out
}

// portalDestinations reads a house save's directed portal
// destinations (the c1-portal-destinations extra state).
func portalDestinations(save map[string]any) []string {
	raw := extraMap(save, "c1-portal-destinations")
	if raw == nil {
		return nil
	}
	list, _ := raw["destinations"].([]any)
	names := make([]string, 0, len(list))
	for _, v := range list {
		if name, ok := v.(string); ok {
			names = append(names, name)
		}
	}
	return names
}

// setPortalDestinations writes a house save's directed
// portal destinations.
func setPortalDestinations(save map[string]any, names []string) {
	raw := extraMap(save, "c1-portal-destinations")
	if raw == nil {
		return
	}
	list := make([]any, 0, len(names))
	for _, name := range names {
		list = append(list, name)
	}
	raw["destinations"] = list
}

// portalFrameAt returns the portal frame an event clicked,
// when the player is in a house.
func (s *shared) portalFrameAt(ev *plugins.ObjectInteractionEvent) (*House, RoomPosition, *RoomSave, string, bool) {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return nil, RoomPosition{}, nil, "", false
	}
	house, pos, room, b, hotspot := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || !portalFrameKeys[b.Key] {
		return nil, RoomPosition{}, nil, "", false
	}
	return house, pos, room, hotspot, true
}

// mayConfigurePortal reports whether a player may direct a
// portal frame (Portals.Construction.js:11-13): the house
// owner, in building mode, with the Magic level.
func (s *shared) mayConfigurePortal(p *game.Player, spell *game.TeleportSpellInfo) bool {
	house := houseFor(p)
	if house == nil || house.Owner != p || !isBuildingMode(p) {
		return false
	}
	return maxSkillLevel(p, game.SkillMagic) >= spell.Level
}

// configurePortalMenu opens a portal frame's directing menu
// (Portals.Construction.js:15-40).
func (s *shared) configurePortalMenu(ev *plugins.ObjectInteractionEvent) bool {
	house, _, _, _, ok := s.portalFrameAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	if house.Owner != p {
		p.SendMessage("Only the house owner can change that.")
		return true
	}
	if !isBuildingMode(p) {
		p.SendMessage("You need to be in building mode to direct a portal.")
		return true
	}
	directed := portalDestinations(house.Save)
	pairs := make([]any, 0, len(houseDestinations())*2)
	for _, spell := range houseDestinations() {
		spell := spell
		already := false
		for _, name := range directed {
			if name == spell.Name {
				already = true
			}
		}
		if already {
			continue
		}
		pairs = append(pairs, spell.Name, func() { s.directPortal(p, house, spell) })
	}
	if len(pairs) == 0 {
		p.SendMessage("All destinations are already directed.")
		return true
	}
	s.multiPrompt(p, "Direct portal", pairs...)
	return true
}

// directPortal directs a portal frame to a spell
// (Portals.Construction.js:42-70): runes x100, Magic XP x5.
func (s *shared) directPortal(p *game.Player, house *House, spell *game.TeleportSpellInfo) {
	if houseFor(p) != house {
		return
	}
	if !s.mayConfigurePortal(p, spell) {
		p.SendMessage("You need a Magic level of " + formatCoins(spell.Level) + " to direct that portal.")
		return
	}
	if spell.Name == "ape atoll teleport" && !s.apeAtollRescued(p) {
		p.SendMessage("You have not yet unlocked that destination.")
		return
	}
	inv := p.Inventory()
	for _, rune := range spell.Runes {
		if inv.GetAmount(rune.ID()) < rune.Amount()*100 {
			p.SendMessage("You don't have enough runes to direct that portal.")
			return
		}
	}
	for _, rune := range spell.Runes {
		inv.Delete(rune.ID(), rune.Amount()*100)
	}
	inv.RefreshItems()
	directed := portalDestinations(house.Save)
	directed = append(directed, spell.Name)
	setPortalDestinations(house.Save, directed)
	p.Skills().AddExperiences(game.SkillMagic, int(spell.Experience*5+1e-6))
	p.SendMessage("You direct the portal to " + spell.Name + ".")
}

// apeAtollRescued asks whether the player rescued King
// Awowogei (Portals.Construction.js:72-80). Emit-only map
// payload: with no producer the answer stays false.
func (s *shared) apeAtollRescued(p *game.Player) bool {
	query := map[string]any{"player": p, "key": "recipe_for_disaster", "complete": false}
	s.emitEvent("quest:is-complete", query)
	complete, _ := query["complete"].(bool)
	return complete
}

// landingTile returns where a portal to a spell lands
// (Portals.Construction.js:53-70): the spell:landing-tile
// answerer picks a tile in the landing square, else the
// spell's destination.
func (s *shared) landingTile(p *game.Player, spell *game.TeleportSpellInfo) game.Location {
	request := game.SpellLandingTileRequest{Name: spell.Name, Tile: spell.Destination}
	s.emitEvent("spell:landing-tile", &request)
	return request.Tile
}

// useHousePortal teleports through a directed portal frame
// (Portals.Construction.js:112-130).
func (s *shared) useHousePortal(ev *plugins.ObjectInteractionEvent) bool {
	house, _, _, _, ok := s.portalFrameAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	directed := portalDestinations(house.Save)
	if len(directed) == 0 {
		p.SendMessage("This portal has not been directed anywhere yet.")
		return true
	}
	pairs := make([]any, 0, len(directed)*2)
	for _, name := range directed {
		name := name
		pairs = append(pairs, name, func() { s.teleportPortal(p, house, name) })
	}
	s.multiPrompt(p, "Teleport", pairs...)
	return true
}

// teleportPortal teleports through a portal frame
// (Portals.Construction.js:132-150).
func (s *shared) teleportPortal(p *game.Player, house *House, name string) {
	if houseFor(p) != house {
		return
	}
	var spell *game.TeleportSpellInfo
	for _, dest := range houseDestinations() {
		if dest.Name == name {
			spell = dest
			break
		}
	}
	if spell == nil {
		p.SendMessage("That destination is not available.")
		return
	}
	if spell.Name == "ape atoll teleport" && !s.apeAtollRescued(p) {
		p.SendMessage("You have not yet unlocked that destination.")
		return
	}
	tile := s.landingTile(p, spell)
	s.emitEvent("construction:portal", PortalEvent{Player: p, Destination: spell.Name})
	game.Teleport(p, tile, game.TeleportTypeNormal, nil, nil)
}

// registerPortals wires the portal frames
// (Portals.Construction.js attachPortals:152-197).
func (s *shared) registerPortals(api *plugins.Api) {
	api.OnObjectInteractionNamed("Portal frame", map[string]plugins.ObjectInteractionHandler{
		"Direct":   func(ev *plugins.ObjectInteractionEvent) bool { return s.configurePortalMenu(ev) },
		"Teleport": func(ev *plugins.ObjectInteractionEvent) bool { return s.useHousePortal(ev) },
	})
}
