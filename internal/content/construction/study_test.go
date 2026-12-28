package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// ---- study ----

func TestStudyTelescopeFailsClosed(t *testing.T) {
	s, emits := c1TestShared(t)
	p, sess := c1TestPlayer("StudyScope")
	c1House(t, s, p, "STUDY", map[string]string{"telescope": "WOODEN_TELESCOPE"})
	scopeID := c1ObjectID(s, "WOODEN_TELESCOPE")
	if scopeID == 0 {
		t.Skip("WOODEN_TELESCOPE has no loc id")
	}
	// Above ground (event tile Z 1): the forecast is emitted
	// and fails closed with no producer (ShootingStars NOT
	// STARTED).
	ev := c1ObjEvent(p, scopeID, "Observe")
	ev.Location = game.Location{X: 3200, Y: 3200, Z: 1}
	if !s.observe(ev) {
		t.Fatal("observe should claim the telescope")
	}
	if !emits.saw("shooting-stars:forecast") {
		t.Errorf("emits = %v; want shooting-stars:forecast", emits.names)
	}
	if !sess.hasMessage("You look through the telescope, but you don't see anything interesting.") {
		// The message goes through the dialogue manager; the
		// fake session records the chatbox interface instead.
		if len(sess.interfaces) == 0 {
			t.Errorf("messages = %v, interfaces = %v; want the fail-closed line", sess.messages, sess.interfaces)
		}
	}
}

func TestStudyTelescopeUnderground(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("StudyScopeLow")
	c1House(t, s, p, "STUDY", map[string]string{"telescope": "WOODEN_TELESCOPE"})
	scopeID := c1ObjectID(s, "WOODEN_TELESCOPE")
	if scopeID == 0 {
		t.Skip("WOODEN_TELESCOPE has no loc id")
	}
	ev := c1ObjEvent(p, scopeID, "Observe")
	ev.Location = game.Location{X: 3200, Y: 3200, Z: 0}
	if !s.observe(ev) {
		t.Fatal("observe should claim the telescope")
	}
	if len(sess.interfaces) == 0 && !sess.hasMessage("Hmm... This telescope doesn't seem to work underground.") {
		t.Errorf("messages = %v, interfaces = %v; want the underground line", sess.messages, sess.interfaces)
	}
}

func TestStudyReadClock(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("StudyClock")
	c1House(t, s, p, "STUDY", map[string]string{"clock": "OAK_CLOCK"})
	clockID := c1ObjectID(s, "OAK_CLOCK")
	if clockID == 0 {
		t.Skip("OAK_CLOCK has no loc id")
	}
	if !s.readClock(c1ObjEvent(p, clockID, "Read")) {
		t.Fatal("readClock should claim the clock")
	}
	if !sess.hasMessage("It's Rune o'clock.") {
		t.Errorf("messages = %v; want the clock line", sess.messages)
	}
}

func TestStudyReadLog(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("StudyLog")
	c1House(t, s, p, "STUDY", map[string]string{"log": "MAHOGANY_ADVENTURE_LOG"})
	logID := c1ObjectID(s, "MAHOGANY_ADVENTURE_LOG")
	if logID == 0 {
		t.Skip("MAHOGANY_ADVENTURE_LOG has no loc id")
	}
	if !s.readLog(c1ObjEvent(p, logID, "Read")) {
		t.Fatal("readLog should claim the adventure log")
	}
}
