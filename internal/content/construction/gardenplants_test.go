package construction

import (
	"osrs-go-server/internal/game"
	"testing"
)

// ---- garden plants ----

func TestGardenPlantRefusalFailsClosed(t *testing.T) {
	s, emits := c1TestShared(t)
	p, _ := c1TestPlayer("GardenPlant")
	// A watering-can buildable without an answerer refuses.
	b := &Buildable{Key: "OAK_TREE", Tool: "watering-can"}
	if got := s.GardenPlantRefusal(p, b); got == "" {
		t.Error("GardenPlantRefusal should refuse without water")
	}
	if !emits.saw("farming:use-water") {
		t.Errorf("emits = %v; want farming:use-water", emits.names)
	}
}

func TestGardenPlantCompleteHabitat(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("GardenHabitat")
	c1SetSkill(p, game.SkillFarming, 50)
	// Habitats pay no Farming XP.
	before := p.Skills().Experience(game.SkillFarming)
	s.GardenPlantComplete(p, &Buildable{Key: "GRASSLAND_HABITAT", FarmingExperience: 100})
	if got := p.Skills().Experience(game.SkillFarming) - before; got != 0 {
		t.Errorf("habitat Farming XP = %d; want 0", got)
	}
	// A non-habitat pays its Farming XP.
	s.GardenPlantComplete(p, &Buildable{Key: "OAK_TREE", FarmingExperience: 40})
	if got := p.Skills().Experience(game.SkillFarming) - before; got != 40 {
		t.Errorf("Farming XP = %d; want 40", got)
	}
}
