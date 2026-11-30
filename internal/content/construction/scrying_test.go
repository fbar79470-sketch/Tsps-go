package construction

import (
	"testing"
)

// ---- scrying ----

func TestScryViewAndReturn(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("Scryer")
	house := c1House(t, s, p, "STUDY", map[string]string{"pool": "SCRYING_POOL"})
	poolID := c1ObjectID(s, "SCRYING_POOL")
	if poolID == 0 {
		t.Skip("SCRYING_POOL has no loc id")
	}
	// Direct the portal frames first so the menu has a view.
	setPortalDestinations(house.Save, []string{"lumbridge teleport"})
	// Scry to Lumbridge: the view tile is the named tile.
	origin := p.Location()
	s.scryView(p, house, "lumbridge")
	got := p.Location()
	if got.X != 3219 || got.Y != 3217 || got.Z != 0 {
		t.Errorf("scry view tile = %+v; want Lumbridge (3219,3217,0)", got)
	}
	if len(sess.interfaces) == 0 {
		t.Error("scry should open the scrying overlay")
	}
	// The 50-tick return: endScry returns the player.
	s.endScry(p)
	if p.Location() != origin {
		t.Errorf("location after endScry = %+v; want origin %+v", p.Location(), origin)
	}
	_ = poolID
}

func TestScryBuildingModeRefusal(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("ScryBuild")
	house := c1House(t, s, p, "STUDY", map[string]string{"pool": "SCRYING_POOL"})
	house.BuildingMode = true
	poolID := c1ObjectID(s, "SCRYING_POOL")
	if poolID == 0 {
		t.Skip("SCRYING_POOL has no loc id")
	}
	if !s.scryMenu(c1ObjEvent(p, poolID, "Scry")) {
		t.Fatal("scryMenu should claim the pool")
	}
	if !sess.hasMessage("You cannot use the scrying pool while in building mode.") {
		t.Errorf("messages = %v; want the building-mode refusal", sess.messages)
	}
}

func TestScryUnknownDestination(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("ScryUnknown")
	house := c1House(t, s, p, "STUDY", map[string]string{"pool": "SCRYING_POOL"})
	// A destination with no view tile fails closed.
	before := p.Location()
	s.scryView(p, house, "not a destination")
	if p.Location() != before {
		t.Errorf("scry to an unknown destination moved the player to %+v", p.Location())
	}
}
