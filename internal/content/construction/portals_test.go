package construction

import (
	"osrs-go-server/internal/game"
	"testing"
)

// ---- portals ----

func TestPortalDestinations(t *testing.T) {
	dests := houseDestinations()
	if len(dests) != 26 {
		t.Errorf("houseDestinations = %d; want 26 (10 standard + 8 ancient + 8 lunar)", len(dests))
	}
	for _, dest := range dests {
		if dest.Name == "teleport to house" {
			t.Error("houseDestinations should exclude teleport to house")
		}
	}
}

func TestPortalDirectAndUse(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("PortalDirect")
	c1SetSkill(p, game.SkillMagic, 99)
	house := c1House(t, s, p, "PORTAL_CHAMBER", map[string]string{"frame": "MARBLE_PORTAL_FRAME"})
	house.BuildingMode = true
	// Stock 100x the Varrock runes: 1 law, 3 air, 1 fire.
	c1Give(p, 563, 100)
	c1Give(p, 556, 300)
	c1Give(p, 554, 100)
	var spell *game.TeleportSpellInfo
	for _, dest := range houseDestinations() {
		if dest.Name == "varrock teleport" {
			spell = dest
		}
	}
	if spell == nil {
		t.Fatal("varrock teleport should be a portal destination")
	}
	before := p.Skills().Experience(game.SkillMagic)
	s.directPortal(p, house, spell)
	if got := p.Skills().Experience(game.SkillMagic) - before; got != int(spell.Experience*5+1e-6) {
		t.Errorf("Magic XP gained = %d; want %d", got, int(spell.Experience*5+1e-6))
	}
	if len(portalDestinations(house.Save)) != 1 {
		t.Errorf("directed destinations = %v; want [varrock teleport]", portalDestinations(house.Save))
	}
	// The frame now offers the destination.
	frameID := c1ObjectID(s, "MARBLE_PORTAL_FRAME")
	if frameID == 0 {
		t.Skip("MARBLE_PORTAL_FRAME has no loc id")
	}
	if !s.useHousePortal(c1ObjEvent(p, frameID, "Teleport")) {
		t.Fatal("useHousePortal should claim the frame")
	}
}

func TestPortalApeAtollLocked(t *testing.T) {
	s, emits := c1TestShared(t)
	p, sess := c1TestPlayer("PortalApe")
	c1SetSkill(p, game.SkillMagic, 99)
	house := c1House(t, s, p, "PORTAL_CHAMBER", map[string]string{"frame": "MARBLE_PORTAL_FRAME"})
	house.BuildingMode = true
	var spell *game.TeleportSpellInfo
	for _, dest := range houseDestinations() {
		if dest.Name == "ape atoll teleport" {
			spell = dest
		}
	}
	if spell == nil {
		t.Fatal("ape atoll teleport should be a portal destination")
	}
	// Stock the runes; the rescue check fails closed.
	for _, rune := range spell.Runes {
		c1Give(p, rune.ID(), rune.Amount()*100)
	}
	s.directPortal(p, house, spell)
	if !emits.saw("quest:is-complete") {
		t.Errorf("emits = %v; want quest:is-complete", emits.names)
	}
	if !sess.hasMessage("You have not yet unlocked that destination.") {
		t.Errorf("messages = %v; want the locked message", sess.messages)
	}
	if len(portalDestinations(house.Save)) != 0 {
		t.Error("Ape Atoll should not be directed without the rescue")
	}
}

func TestPortalLandingTile(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("PortalLanding")
	spell, ok := game.LookupTeleportSpell("varrock teleport")
	if !ok {
		t.Fatal("varrock teleport should resolve")
	}
	tile := s.landingTile(p, &spell)
	if tile != spell.Destination {
		t.Errorf("landing tile = %+v; want the spell destination %+v with no answerer", tile, spell.Destination)
	}
}
