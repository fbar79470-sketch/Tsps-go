package session

import (
	"bytes"
	"testing"

	"osrs-go-server/internal/gateway/bridge"
	"osrs-go-server/internal/protocol"
)

// Kotlin GatewaySession handles PLAYER_OPTION/RUN_ENERGY/
// DESTINATION itself; Go dropped them, so at login the client
// never got the null/Report player ops or the run-energy update.
func TestGlueSessionPackets(t *testing.T) {
	g := NewSelfSession(bridge.Handshake{Index: 1, Name: "test"})
	s, conn := newTestSession(t, Config{})
	enterGame(t, s)

	packets := []protocol.Packet{
		// PLAYER_OPTION op 8, priority 0, "Report"
		{Opcode: protocol.ServerPlayerOption, Payload: append([]byte{8, 0}, []byte("Report\x00")...)},
		// PLAYER_OPTION op 5, empty text -> "null"
		{Opcode: protocol.ServerPlayerOption, Payload: []byte{5, 0, 0}},
		// RUN_ENERGY percent 100, running 0, units 10000
		{Opcode: protocol.ServerRunEnergy, Payload: []byte{100, 0, 0x27, 0x10, 0, 0, 0, 0, 0, 0}},
		// DESTINATION 3222, 3218
		{Opcode: protocol.ServerDestination, Payload: []byte{0x0c, 0x96, 0x0c, 0x92}},
	}
	for _, p := range packets {
		if err := g.HandlePacket(s, p); err != nil {
			t.Fatalf("HandlePacket %d: %v", p.Opcode, err)
		}
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	got := conn.bytes()
	// SET_PLAYER_OP 75 var-byte: 80 f8 "Report" 00 (Kotlin capture).
	if !bytes.Contains(got, append([]byte{75, 9, 0x80, 0xf8}, []byte("Report\x00")...)) {
		t.Errorf("Report op missing in % x", got)
	}
	// Empty op 5: 80 fb "null" 00.
	if !bytes.Contains(got, append([]byte{75, 7, 0x80, 0xfb}, []byte("null\x00")...)) {
		t.Errorf("null op missing in % x", got)
	}
	// UPDATE_RUNENERGY 31: units 10000.
	if !bytes.Contains(got, []byte{31, 0x27, 0x10}) {
		t.Errorf("run energy missing in % x", got)
	}
	// SET_MAP_FLAG_V2 130: two opcode bytes (>=128), coord 3222<<14|3218.
	coord := uint32(3222<<14 | 3218)
	want := []byte{128, 130, byte(coord >> 24), byte(coord >> 16), byte(coord >> 8), byte(coord)}
	if !bytes.Contains(got, want) {
		t.Errorf("map flag missing in % x, want % x", got, want)
	}
}

// NpcDrivenTick ends the tick on NPC_INFO arrival (Kotlin
// endTick), flushing queued traffic + SERVER_TICK_END mid-batch.
func TestNpcDrivenTickFlushesOnNpcInfo(t *testing.T) {
	handler := PacketHandlerFunc(func(s *Session, p protocol.Packet) error {
		if p.Opcode == 200 {
			return s.Send(Message{Name: "MESSAGE_GAME", Payload: []byte{1}})
		}
		return nil
	})
	s, conn := newTestSession(t, Config{Handler: handler, NpcDrivenTick: true, TickInterval: -1})
	enterGame(t, s)
	if err := s.HandlePacket(protocol.Packet{Opcode: 200}); err != nil {
		t.Fatal(err)
	}
	if len(conn.bytes()) != 0 {
		t.Fatalf("flushed before NPC_INFO: % x", conn.bytes())
	}
	if err := s.HandlePacket(protocol.Packet{Opcode: protocol.ServerNpcInfo}); err != nil {
		t.Fatal(err)
	}
	got := conn.bytes()
	// MESSAGE_GAME 85 var-byte len1 payload1, then SERVER_TICK_END 55.
	if want := []byte{85, 1, 1, 55}; !bytes.Equal(got, want) {
		t.Fatalf("bytes = % x, want % x", got, want)
	}
}
