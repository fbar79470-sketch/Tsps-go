package construction

import (
	"osrs-go-server/internal/game"
	"testing"
)

// ---- tea ----

func TestTeaBrewNeedsCooking(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("TeaCook")
	c1House(t, s, p, "KITCHEN", map[string]string{"stove": "SMALL_OVEN"})
	c1SetSkill(p, game.SkillCooking, 19)
	boiled := s.teaKettleID("poh_kettle_boiled")
	leaves := s.teaKettleID("poh_teapot_clay_leaves")
	p.Inventory().Adds(boiled, 1)
	p.Inventory().Adds(leaves, 1)
	ev := c1ItemOnItem(p, boiled, leaves)
	if !s.brewTea(ev) {
		t.Fatal("brewTea should claim the pair")
	}
	if !sess.hasMessage("You need a Cooking level of 20 to make tea.") {
		t.Errorf("messages = %v; want the Cooking refusal", sess.messages)
	}
}

func TestTeaBrew(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("TeaBrew")
	c1House(t, s, p, "KITCHEN", map[string]string{"stove": "SMALL_OVEN"})
	c1SetSkill(p, game.SkillCooking, 20)
	boiled := s.teaKettleID("poh_kettle_boiled")
	leaves := s.teaKettleID("poh_teapot_clay_leaves")
	if boiled == 0 || leaves == 0 {
		t.Skip("tea item ids did not resolve")
	}
	p.Inventory().Adds(boiled, 1)
	p.Inventory().Adds(leaves, 1)
	before := p.Skills().Experience(game.SkillCooking)
	if !s.brewTea(c1ItemOnItem(p, boiled, leaves)) {
		t.Fatal("brewTea should claim the pair")
	}
	if got := p.Skills().Experience(game.SkillCooking) - before; got != 52 {
		t.Errorf("Cooking XP gained = %d; want 52", got)
	}
	if !p.Inventory().Contains(s.teaItemID("poh_teapot_clay_1")) {
		t.Error("a full teapot should be in the inventory")
	}
}

func TestTeaLeftWith(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("TeaLeft")
	cup := s.teaItemID("poh_chinacup_tea")
	if cup == 0 {
		t.Skip("tea cup id did not resolve")
	}
	p.Inventory().Adds(cup, 1)
	s.LeftWithTea(p)
	if p.Inventory().Contains(cup) {
		t.Error("cups of tea should vanish on leaving the house")
	}
}
