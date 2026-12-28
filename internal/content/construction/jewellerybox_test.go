package construction

import (
	"osrs-go-server/internal/game"
	"testing"
)

// ---- jewellery box ----

func TestJewelleryBoxDestinations(t *testing.T) {
	if len(jewelleryDestinations) != 27 {
		t.Errorf("jewelleryDestinations = %d; want 27", len(jewelleryDestinations))
	}
	// The box's order matches jewelleryDoc's destinations.
	for i, dest := range jewelleryDoc.Destinations {
		if jewelleryDestinations[i].label != dest.Label || jewelleryDestinations[i].jewellery != dest.Jewellery {
			t.Errorf("destination %d = %s/%s; want %s/%s", i,
				jewelleryDestinations[i].jewellery, jewelleryDestinations[i].label,
				dest.Jewellery, dest.Label)
		}
	}
}

func TestJewelleryBoxMask(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("JewelleryMask")
	// No Kourend visit, no quests, no colosseum rank: only the
	// always-open destinations are unmasked.
	mask := s.destinationMask(p)
	if mask != 0 {
		t.Errorf("destinationMask = %b; want 0 with nothing unlocked", mask)
	}
}

func TestJewelleryBoxTeleport(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("JewelleryTele")
	tm := c1InstallTeleport(t)
	c1House(t, s, p, "SKILL_HALL", map[string]string{"box": "ORNATE_JEWELLERY_BOX"})
	// Slot 0 is Emir's Arena, always open.
	s.teleportJewelleryBox(p, 0)
	c1TickTeleports(tm, 5)
	got := p.Location()
	if got.X != 3315 || got.Y != 3235 || got.Z != 0 {
		t.Errorf("location after box teleport = %+v; want Emir's Arena (3315,3235,0)", got)
	}
	// The last destination is remembered.
	if last := numInt(p.GetAttribute(jewelleryBoxLastAttribute)); last != 1 {
		t.Errorf("last destination attribute = %d; want 1", last)
	}
}

func TestJewelleryBoxLockedQuest(t *testing.T) {
	s, emits := c1TestShared(t)
	p, sess := c1TestPlayer("JewelleryLocked")
	c1House(t, s, p, "SKILL_HALL", map[string]string{"box": "ORNATE_JEWELLERY_BOX"})
	// slot 7 is Tears of Guthix (quest tears_of_guthix).
	s.teleportJewelleryBox(p, 7)
	if !emits.saw("quest:is-complete") {
		t.Errorf("emits = %v; want quest:is-complete", emits.names)
	}
	// The locked message is a statement dialogue, which the
	// fake session records as a chatbox interface.
	if len(sess.interfaces) == 0 {
		t.Errorf("interfaces = %v; want the locked-destination dialogue", sess.interfaces)
	}
}

func TestJewelleryBoxFarmingGuildTile(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("JewelleryFarm")
	// Farming Guild is slot 18: outside at <45 Farming, inside at 45+.
	if got := s.destinationTile(p, 18); got.X != 1248 || got.Y != 3719 {
		t.Errorf("Farming Guild tile at low Farming = %+v; want (1248,3719,0)", got)
	}
	c1SetSkill(p, game.SkillFarming, 45)
	if got := s.destinationTile(p, 18); got.X != 1248 || got.Y != 3725 {
		t.Errorf("Farming Guild tile at 45 Farming = %+v; want (1248,3725,0)", got)
	}
}

func TestJewelleryBoxDestinationsEvent(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("JewelleryEvent")
	payload := map[string]any{"player": p, "list": []any{}}
	s.jewelleryDestinationsEvent(payload)
	list, _ := payload["list"].([]any)
	if len(list) != 27 {
		t.Errorf("destinations event list = %d; want 27", len(list))
	}
}
