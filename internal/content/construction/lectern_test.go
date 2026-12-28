package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// ---- lectern ----

func c1Lectern(t *testing.T, s *shared, p *game.Player) (*House, *lecternSession) {
	t.Helper()
	var key string
	for k := range lecternDoc.Lecterns {
		key = k
		break
	}
	if key == "" {
		t.Fatal("lecternDoc has no house lecterns")
	}
	house := c1House(t, s, p, "STUDY", map[string]string{"lectern": key})
	lectern := s.lecternAt(c1ObjEvent(p, c1ObjectID(s, key), "Study"))
	if lectern == nil {
		t.Fatalf("lecternAt returned nil for %s", key)
	}
	return house, lectern
}

func TestLecternStudyOpensMenu(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("Lectern")
	_, _ = c1Lectern(t, s, p)
	// studyLectern opens the tablet menu on the lectern.
	var key string
	for k := range lecternDoc.Lecterns {
		key = k
		break
	}
	if !s.studyLectern(c1ObjEvent(p, c1ObjectID(s, key), "Study")) {
		t.Fatal("studyLectern should claim the lectern")
	}
	if len(sess.interfaces) == 0 {
		t.Error("studyLectern should open an interface")
	}
}

func TestLecternFinishTablet(t *testing.T) {
	s, emits := c1TestShared(t)
	p, _ := c1TestPlayer("LecternMake")
	_, lectern := c1Lectern(t, s, p)
	if len(lectern.tablets) == 0 {
		t.Skip("lectern has no tablets")
	}
	itemID := lectern.tablets[0]
	tablet, ok := lecternDoc.Tablets[itemID]
	if !ok {
		t.Fatalf("no tablet row for item %d", itemID)
	}
	c1SetSkill(p, game.SkillMagic, tablet.Level)
	c1SetSkill(p, game.SkillConstruction, 99)
	p.Inventory().Adds(lectern.material, 1)
	for _, rune := range tablet.Runes {
		p.Inventory().Adds(s.runeID(rune.Rune), rune.Amount)
	}
	if !s.canMakeTablet(p, lectern, tablet) {
		t.Fatal("canMakeTablet should pass with runes + soft clay")
	}
	before := p.Skills().Experience(game.SkillMagic)
	s.finishTablet(p, lectern, itemID, tablet)
	wantXP := int(tablet.Experience + 1e-6)
	if got := p.Skills().Experience(game.SkillMagic) - before; got != wantXP {
		t.Errorf("Magic XP gained = %d; want %d", got, wantXP)
	}
	if !p.Inventory().Contains(itemID) {
		t.Errorf("tablet %d should be in the inventory", itemID)
	}
	if !emits.saw("construction:tablet-made") {
		t.Errorf("emits = %v; want construction:tablet-made", emits.names)
	}
}

func TestLecternMissingRuneGate(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("LecternRune")
	_, lectern := c1Lectern(t, s, p)
	if len(lectern.tablets) == 0 {
		t.Skip("lectern has no tablets")
	}
	itemID := lectern.tablets[0]
	tablet, ok := lecternDoc.Tablets[itemID]
	if !ok {
		t.Fatalf("no tablet row for item %d", itemID)
	}
	c1SetSkill(p, game.SkillMagic, tablet.Level)
	p.Inventory().Adds(lectern.material, 1)
	// No runes at all.
	if s.canMakeTablet(p, lectern, tablet) {
		t.Error("canMakeTablet should fail without runes")
	}
	if got := s.missingRuneCount(p, tablet, 1); got < 1 {
		t.Errorf("missingRuneCount = %d; want >= 1", got)
	}
}
