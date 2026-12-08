package session

import "fmt"

// recorder.go — the Phase 70 send-recorder seam (AgentMcp
// player tracking). The upstream AgentMcp Context wraps the
// player's PacketSender methods to record game messages,
// varp/varbit sends, interface open/close events, widget
// strings, and graphics (Context.AgentMcp.js:40-99). Go's
// equivalent: an optional Recorder on the Session whose
// callbacks the send methods invoke. Nil (the default)
// records nothing and costs one nil check per send.
//
// Callbacks run on whichever goroutine sends (tick goroutine
// in production, the login goroutine during bootstrap); the
// recorder's owner synchronizes its own state. Callbacks are
// never invoked while s.mu is held.

// SendRecorder receives send notifications. Any field may be
// nil.
type SendRecorder struct {
	// OnMessage: a game chat message was queued (sendMessage
	// / sendTypedMessage; TS records the text only).
	OnMessage func(text string)
	// OnVarp / OnVarbit: a varp/varbit send (latest-value
	// tracking; TS sendConfig/sendVarbit).
	OnVarp   func(id, value int)
	OnVarbit func(id, value int)
	// OnString: a widget string send (last-text-per-widget
	// tracking; Go has no FrameUpdater, so the recorder is
	// the text source for observe's widgetTexts).
	OnString func(text string, uid int)
	// OnGraphic: a spotanim send at a tile (TS sendGraphic).
	OnGraphic func(id, x, y, z int)
	// OnInterface: an interface event string in TS's recorded
	// forms ("open 12", "open 15 on 548:1", "close 548:1",
	// "close main", "hide 161:76", "show 161:76").
	OnInterface func(event string)
}

// SetRecorder installs (or clears, with nil) the send
// recorder. Setup-time or first-find time; safe to call from
// any goroutine.
func (s *Session) SetRecorder(r *SendRecorder) {
	s.mu.Lock()
	s.recorder = r
	s.mu.Unlock()
}

func (s *Session) recorderSnapshot() *SendRecorder {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recorder
}

func (s *Session) recordMessage(text string) {
	if r := s.recorderSnapshot(); r != nil && r.OnMessage != nil {
		r.OnMessage(text)
	}
}

func (s *Session) recordVarp(id, value int) {
	if r := s.recorderSnapshot(); r != nil && r.OnVarp != nil {
		r.OnVarp(id, value)
	}
}

func (s *Session) recordVarbit(id, value int) {
	if r := s.recorderSnapshot(); r != nil && r.OnVarbit != nil {
		r.OnVarbit(id, value)
	}
}

func (s *Session) recordString(text string, uid int) {
	if r := s.recorderSnapshot(); r != nil && r.OnString != nil {
		r.OnString(text, uid)
	}
}

func (s *Session) recordGraphic(id, x, y, z int) {
	if r := s.recorderSnapshot(); r != nil && r.OnGraphic != nil {
		r.OnGraphic(id, x, y, z)
	}
}

func (s *Session) recordInterface(event string) {
	if r := s.recorderSnapshot(); r != nil && r.OnInterface != nil {
		r.OnInterface(event)
	}
}

func interfaceEventOpen(id int) string {
	return fmt.Sprintf("open %d", id)
}

func interfaceEventOpenSub(groupID, targetUID int) string {
	return fmt.Sprintf("open %d on %d:%d", groupID, targetUID>>16, targetUID&0xffff)
}

func interfaceEventCloseSub(targetUID int) string {
	return fmt.Sprintf("close %d:%d", targetUID>>16, targetUID&0xffff)
}

func interfaceEventDisplayState(uid int, hide bool) string {
	verb := "show"
	if hide {
		verb = "hide"
	}
	return fmt.Sprintf("%s %d:%d", verb, uid>>16, uid&0xffff)
}
