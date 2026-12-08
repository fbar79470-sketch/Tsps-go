package session

import "testing"

// TestSendRecorderEvents: the Phase 70 send recorder observes
// messages, varps/varbits, strings, graphics and interface
// events in TS's recorded forms.
func TestSendRecorderEvents(t *testing.T) {
	s := NewSession(NewHeadlessChannel(""))
	var messages []string
	var varps, varbits [][2]int
	var stringsSeen []string
	var graphics [][4]int
	var interfaces []string
	s.SetRecorder(&SendRecorder{
		OnMessage:   func(text string) { messages = append(messages, text) },
		OnVarp:      func(id, value int) { varps = append(varps, [2]int{id, value}) },
		OnVarbit:    func(id, value int) { varbits = append(varbits, [2]int{id, value}) },
		OnString:    func(text string, uid int) { stringsSeen = append(stringsSeen, text) },
		OnGraphic:   func(id, x, y, z int) { graphics = append(graphics, [4]int{id, x, y, z}) },
		OnInterface: func(event string) { interfaces = append(interfaces, event) },
	})
	s.SendGameMessage("hello")
	s.SendVarp(101, 7)
	s.SendVarbit(3909, 1)
	s.SendString("Doric", (231<<16)|4)
	s.SendGraphic(86, 0, 0, 3222, 3218, 0)
	s.SendInterface(12)

	if len(messages) != 1 || messages[0] != "hello" {
		t.Fatalf("messages = %v, want [hello]", messages)
	}
	if len(varps) != 1 || varps[0] != [2]int{101, 7} {
		t.Fatalf("varps = %v, want [[101 7]]", varps)
	}
	if len(varbits) != 1 || varbits[0] != [2]int{3909, 1} {
		t.Fatalf("varbits = %v, want [[3909 1]]", varbits)
	}
	if len(stringsSeen) != 1 || stringsSeen[0] != "Doric" {
		t.Fatalf("strings = %v, want [Doric]", stringsSeen)
	}
	if len(graphics) != 1 || graphics[0] != [4]int{86, 3222, 3218, 0} {
		t.Fatalf("graphics = %v, want [[86 3222 3218 0]]", graphics)
	}
	found := false
	for _, e := range interfaces {
		if e == "open 12" {
			found = true
		}
	}
	if !found {
		t.Fatalf("interfaces = %v, want an \"open 12\" event", interfaces)
	}

	// Clearing the recorder stops observation.
	s.SetRecorder(nil)
	s.SendGameMessage("after")
	if len(messages) != 1 {
		t.Fatalf("messages after clear = %v, want still [hello]", messages)
	}
}

// TestPackChatTextRoundTrip: PackChatText inverts
// unpackPackedText, including the TS odd-nibble trailing-space
// quirk, and matches the node-computed TS vectors.
func TestPackChatTextRoundTrip(t *testing.T) {
	packed, size := PackChatText("hello")
	if want := []byte{97, 187, 64}; len(packed) != len(want) || packed[0] != want[0] || packed[1] != want[1] || packed[2] != want[2] {
		t.Fatalf("PackChatText(hello) = %v, want %v", packed, want)
	}
	if got := unpackPackedText(packed, size); got != "hello " {
		t.Fatalf("round trip = %q, want %q", got, "hello ")
	}
	packed, size = PackChatText("Hello World")
	if got := unpackPackedText(packed, size); got != "hello world" {
		t.Fatalf("round trip = %q, want %q", got, "hello world")
	}
	packed, size = PackChatText("test123")
	if got := unpackPackedText(packed, size); got != "test123" {
		t.Fatalf("round trip = %q, want %q", got, "test123")
	}
}
