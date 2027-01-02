package slayer

import "testing"

// Phase 206: slayer:check answered in the map shape
// ({player, handled}, the slayer ring/helm askers) as
// well as the typed event.
func TestCheckEventMapShape206(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("check206")
	req := map[string]any{"player": p, "handled": false}
	s.checkEvent(req)
	if req["handled"] != true {
		t.Fatalf("handled = %v, want true", req["handled"])
	}
	if len(sess.messages) == 0 {
		t.Fatal("check sent no message")
	}
}
