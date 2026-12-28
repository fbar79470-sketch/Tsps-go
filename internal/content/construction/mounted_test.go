package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// c1PlaceByLoc places the buildable holding a loc id into a
// house room and returns the house + loc id.
func c1PlaceByLoc(t *testing.T, s *shared, p *game.Player, roomKey, locName string) (*House, int) {
	t.Helper()
	locID := s.locID(locName)
	if locID == 0 {
		t.Skipf("loc %s did not resolve", locName)
	}
	b := s.buildableForObjectID(locID)
	if b == nil {
		t.Skipf("no buildable holds loc %s (%d)", locName, locID)
	}
	house := c1House(t, s, p, roomKey, map[string]string{"piece": b.Key})
	return house, locID
}

// ---- mounted ----

func TestMountedGloryTeleport(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("MountedGlory")
	tm := c1InstallTeleport(t)
	// No glory mount loc exists in the rev-242 cache (the
	// only mounted amulet locs are Xeric's Talisman and the
	// Digsite Pendant), so the destination logic is exercised
	// directly without a placed object.
	c1House(t, s, p, "SKILL_HALL", map[string]string{})
	if !s.gloryTeleport(c1ObjEvent(p, 0, "Edgeville")) {
		t.Fatal("gloryTeleport should claim the Edgeville option")
	}
	c1TickTeleports(tm, 5)
	got := p.Location()
	if got.X != 3087 || got.Y != 3496 || got.Z != 0 {
		t.Errorf("location after glory teleport = %+v; want Edgeville (3087,3496,0)", got)
	}
}

func TestMountedTalismanMenu(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("MountedTalisman")
	_, talismanID := c1PlaceByLoc(t, s, p, "SKILL_HALL", "poh_amulet_xeric")
	// The teleport menu opens (multi-prompt via the dialogue
	// manager); the fake session records the chatbox interface.
	if !s.amuletTeleportMenu(c1ObjEvent(p, talismanID, "Teleport menu")) {
		t.Fatal("amuletTeleportMenu should claim the talisman")
	}
}

func TestMountedLockedDestination(t *testing.T) {
	s, emits := c1TestShared(t)
	p, sess := c1TestPlayer("MountedLocked")
	_, talismanID := c1PlaceByLoc(t, s, p, "SKILL_HALL", "poh_amulet_digsite")
	// Fossil Island needs bone_voyage; with no producer the
	// quest query fails closed and the locked message shows.
	fossilID := s.locID("poh_amulet_dig_fossil")
	if fossilID == 0 {
		t.Skip("poh_amulet_dig_fossil did not resolve")
	}
	_ = talismanID
	if !s.amuletTeleport(c1ObjEvent(p, fossilID, "Fossil Island")) {
		t.Fatal("amuletTeleport should claim the Fossil Island option")
	}
	if !emits.saw("quest:is-complete") {
		t.Errorf("emits = %v; want quest:is-complete", emits.names)
	}
	// The locked message is a statement dialogue, which the
	// fake session records as a chatbox interface.
	if len(sess.interfaces) == 0 {
		t.Errorf("interfaces = %v; want the locked-destination dialogue", sess.interfaces)
	}
}

func TestMountedMythicalCape(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("MountedMyth")
	tm := c1InstallTeleport(t)
	c1House(t, s, p, "SKILL_HALL", map[string]string{})
	capeID := s.locID("poh_mounted_mythicalcape")
	if capeID == 0 {
		t.Skip("poh_mounted_mythicalcape did not resolve")
	}
	if !s.mythicalCapeTeleport(c1ObjEvent(p, capeID, "Teleport")) {
		t.Fatal("mythicalCapeTeleport should claim the cape")
	}
	c1TickTeleports(tm, 5)
	got := p.Location()
	if got.X != 2458 || got.Y != 2850 || got.Z != 0 {
		t.Errorf("location after mythical teleport = %+v; want (2458,2850,0)", got)
	}
}
