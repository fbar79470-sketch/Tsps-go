package construction

import (
	"testing"
)

// ---- cape hanger ----

func TestCapeHangerMap(t *testing.T) {
	s, _ := c1TestShared(t)
	capes := s.mountedCapesFor()
	if len(capes) == 0 {
		t.Fatal("mountedCapesFor should build from the poh_mounted_* locs")
	}
	// The attack cape stand should be among them.
	found := false
	for _, cape := range capes {
		if cape.cape > 0 && cape.hood > 0 {
			found = true
		}
	}
	if !found {
		t.Error("no mounted cape has both a cape and a hood id")
	}
}

func TestCapeHangerMountAndTake(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("CapeHanger")
	standID := s.locID(capeHangerLoc)
	if standID == 0 {
		t.Skip("cape stand loc did not resolve")
	}
	b := s.buildableForObjectID(standID)
	if b == nil {
		t.Skip("no buildable holds the cape stand loc")
	}
	house := c1House(t, s, p, "SKILL_HALL", map[string]string{"stand": b.Key})
	// Mount the attack cape + hood.
	capes := s.mountedCapesFor()
	var target *mountedCape
	for _, cape := range capes {
		if cape.loc == "poh_mounted_attack_cape" {
			target = cape
		}
	}
	if target == nil {
		t.Skip("no mounted attack cape")
	}
	p.Inventory().Adds(target.cape, 1)
	p.Inventory().Adds(target.hood, 1)
	// Mounting is item-on-object: use the cape on the stand.
	if !s.mountCape(c1ItemOnObject(p, target.cape, standID)) {
		t.Fatal("mountCape should claim the stand")
	}
	// The mounted cape is stored per furniture.
	stored := false
	for _, v := range extraMap(house.Save, "c1-cape") {
		if ids, ok := v.([]any); ok && len(ids) == 2 {
			stored = true
		}
	}
	if !stored {
		t.Error("mounted cape should be stored in the house save")
	}
	// Take it back off: the mounted loc now claims Take.
	if !s.takeCape(c1ObjEvent(p, s.locID(target.loc), "Take")) {
		t.Fatal("takeCape should claim the mounted cape")
	}
	if !p.Inventory().Contains(target.cape) || !p.Inventory().Contains(target.hood) {
		t.Error("cape + hood should be back in the inventory")
	}
}

func TestCapeHangerOwnerOnly(t *testing.T) {
	s, _ := c1TestShared(t)
	owner, _ := c1TestPlayer("CapeOwner")
	guest, sess := c1TestPlayer("CapeGuest")
	standID := s.locID(capeHangerLoc)
	if standID == 0 {
		t.Skip("cape stand loc did not resolve")
	}
	b := s.buildableForObjectID(standID)
	if b == nil {
		t.Skip("no buildable holds the cape stand loc")
	}
	house := c1House(t, s, owner, "SKILL_HALL", map[string]string{"stand": b.Key})
	setActiveHouse(guest, house)
	t.Cleanup(func() { setActiveHouse(guest, nil) })
	// The guest uses an attack cape on the stand.
	var attackCape int
	for _, cape := range s.mountedCapesFor() {
		if cape.loc == "poh_mounted_attack_cape" {
			attackCape = cape.cape
		}
	}
	if attackCape == 0 {
		t.Skip("no mounted attack cape")
	}
	if !s.mountCape(c1ItemOnObject(guest, attackCape, standID)) {
		t.Fatal("mountCape should claim the stand")
	}
	if !sess.hasMessage("You can only do that in your own house.") {
		t.Errorf("messages = %v; want the owner-only refusal", sess.messages)
	}
}
