package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// ---- trophies ----

func TestTrophyList(t *testing.T) {
	s, _ := c1TestShared(t)
	list := s.trophies()
	if len(list) == 0 {
		t.Fatal("trophies should build from enums 5214/5215")
	}
	heads, fish := 0, 0
	for _, trophy := range list {
		if trophy.item <= 0 {
			t.Errorf("trophy %q (key %d) has no stuffed item", trophy.name, trophy.key)
		}
		if len(trophy.locs) == 0 {
			t.Errorf("trophy %q (key %d) has no display locs", trophy.name, trophy.key)
		}
		switch trophy.display {
		case "head":
			heads++
		case "fish":
			fish++
		default:
			t.Errorf("trophy %q has display %q", trophy.name, trophy.display)
		}
	}
	if heads == 0 || fish == 0 {
		t.Errorf("trophy list has %d heads and %d fish; want both", heads, fish)
	}
}

func c1TrophyDisplay(t *testing.T, s *shared, p *game.Player) (*House, *trophyMenu) {
	t.Helper()
	house := c1House(t, s, p, "SKILL_HALL", map[string]string{"display": "HEAD_DISPLAY_TEAK"})
	displayID := c1ObjectID(s, "HEAD_DISPLAY_TEAK")
	if displayID == 0 {
		t.Skip("HEAD_DISPLAY_TEAK has no loc id")
	}
	found := s.displayAt(c1ObjEvent(p, displayID, "Trophies"))
	if found == nil {
		t.Fatal("displayAt should find the teak head display")
	}
	return house, found
}

func TestTrophyMenuOwnerOnly(t *testing.T) {
	s, _ := c1TestShared(t)
	owner, _ := c1TestPlayer("TrophyOwner")
	guest, guestSess := c1TestPlayer("TrophyGuest")
	house := c1House(t, s, owner, "SKILL_HALL", map[string]string{"display": "HEAD_DISPLAY_TEAK"})
	setActiveHouse(guest, house)
	t.Cleanup(func() { setActiveHouse(guest, nil) })
	displayID := c1ObjectID(s, "HEAD_DISPLAY_TEAK")
	if displayID == 0 {
		t.Skip("HEAD_DISPLAY_TEAK has no loc id")
	}
	if !s.trophiesOption(c1ObjEvent(guest, displayID, "Trophies")) {
		t.Fatal("trophiesOption should claim the display")
	}
	if !guestSess.hasMessage("Only the owner of the house can change the trophies.") {
		t.Errorf("messages = %v; want the owner-only refusal", guestSess.messages)
	}
}

func TestTrophyMountAndShow(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("TrophyMount")
	house, found := c1TrophyDisplay(t, s, p)
	// Find the lowest-level head trophy with a tier-1 loc
	// and no combat XP (those go through the offer dialogue).
	// The lowest such trophy needs Construction 38 — there
	// is no level-1 head trophy.
	var trophy *trophy
	for _, entry := range s.trophies() {
		if entry.display == "head" && entry.experience.Combat == nil {
			if _, ok := entry.locs[1]; ok && (trophy == nil || entry.level < trophy.level) {
				trophy = entry
			}
		}
	}
	if trophy == nil {
		t.Skip("no head trophy with a tier-1 loc and no combat XP")
	}
	c1SetSkill(p, game.SkillConstruction, trophy.level)
	p.Inventory().Adds(trophy.item, 1)
	s.mountTrophy(p, found, trophy)
	if !mountedTrophies(p)[trophy.key] {
		t.Errorf("trophy %q should be mounted", trophy.name)
	}
	if !p.Inventory().Contains(trophy.item) {
		// The stuffed item is consumed on mounting.
	} else {
		t.Errorf("stuffed item %d should be consumed on mounting", trophy.item)
	}
	shown := numInt(extraMap(house.Save, "c1-trophy")[furnitureKey(found.pos, found.hotspot)])
	if shown != trophy.key {
		t.Errorf("shown trophy = %d; want %d", shown, trophy.key)
	}
}

func TestTrophyLevelGate(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("TrophyLevel")
	_, found := c1TrophyDisplay(t, s, p)
	var trophy *trophy
	for _, entry := range s.trophies() {
		if entry.display == "head" && entry.level > 1 {
			trophy = entry
			break
		}
	}
	if trophy == nil {
		t.Skip("no head trophy above level 1")
	}
	c1SetSkill(p, game.SkillConstruction, 1)
	p.Inventory().Adds(trophy.item, 1)
	s.mountTrophy(p, found, trophy)
	if mountedTrophies(p)[trophy.key] {
		t.Errorf("trophy %q should not mount below its level", trophy.name)
	}
	if len(sess.messages) == 0 {
		t.Error("mountTrophy should refuse with a message")
	}
}
