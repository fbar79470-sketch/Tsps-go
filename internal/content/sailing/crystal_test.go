package sailing

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestHeadbarFill(t *testing.T) {
	cases := []struct{ ticks, want int }{
		{0, 0}, {5, 0}, {10, 2}, {50, 18}, {100, 38}, {105, 40},
	}
	for _, c := range cases {
		if got := headbarFill(c.ticks); got != c.want {
			t.Errorf("headbarFill(%d) = %d, want %d", c.ticks, got, c.want)
		}
	}
}

func TestCrystalActivateHarvestDeactivate(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("extractor")
	boat, owned, _ := buildFacilityBoat(t, s, core, p, facilityRowByLoc(t, s, extractorOff))
	loc := specLoc(t, s, boat, extractorOff)
	event := &plugins.ObjectInteractionEvent{Player: p, Location: deckTileOf(boat, loc)}
	if !s.onActivateExtractor(event) {
		t.Fatal("activate fell through")
	}
	processTicks(activateTicks)
	if !owned.CrystalExtractorOn {
		t.Fatal("extractor not on")
	}
	if !hasMessage(session, extractorEnabledText) {
		t.Fatalf("messages = %v", session.messages)
	}
	specLoc(t, s, boat, extractorOn)
	if s.helm().crystal[p] == nil {
		t.Fatal("charge not started")
	}
	processTicks(moteTicks)
	if !owned.CrystalMote {
		t.Fatal("mote not harvested by the extractor")
	}
	if !hasMessage(session, extractorHarvested) {
		t.Fatalf("messages = %v", session.messages)
	}
	if s.helm().crystal[p] != nil {
		t.Fatal("charge still running with a mote waiting")
	}
	before := p.Skills().Experience(game.SkillSailing)
	if !s.onHarvestExtractor(event) {
		t.Fatal("harvest fell through")
	}
	processTicks(harvestTicks)
	if owned.CrystalMote {
		t.Fatal("mote not collected")
	}
	if got := p.Skills().Experience(game.SkillSailing) - before; got != harvestXP {
		t.Fatalf("harvest XP = %d, want %d", got, harvestXP)
	}
	if s.helm().crystal[p] == nil {
		t.Fatal("charge did not restart after harvest")
	}
	if !s.onDeactivateExtractor(event) {
		t.Fatal("deactivate fell through")
	}
	processTicks(activateAnimTicks)
	if owned.CrystalExtractorOn {
		t.Fatal("extractor still on after deactivate")
	}
	if s.helm().crystal[p] != nil {
		t.Fatal("charge survived deactivate")
	}
	specLoc(t, s, boat, extractorOff)
}

func TestCrystalHarvestNoMote(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("nomote")
	boat, _, _ := buildFacilityBoat(t, s, core, p, facilityRowByLoc(t, s, extractorOff))
	loc := specLoc(t, s, boat, extractorOff)
	event := &plugins.ObjectInteractionEvent{Player: p, Location: deckTileOf(boat, loc)}
	s.onActivateExtractor(event)
	processTicks(activateTicks)
	if !s.onHarvestExtractor(event) {
		t.Fatal("harvest fell through")
	}
	processTicks(activateAnimTicks)
	if !hasMessage(session, extractorNoMotes) {
		t.Fatalf("messages = %v", session.messages)
	}
}
