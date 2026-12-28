package session

import (
	"testing"

	"osrs-go-server/internal/gateway/bridge"
	"osrs-go-server/internal/protocol"
)

func TestSelfSessionNoTileYet(t *testing.T) {
	g := NewSelfSession(bridge.Handshake{Index: 1, Name: "test"})
	if msgs, err := g.EncodeTick(nil); err != nil || msgs != nil {
		t.Fatalf("tick before enter = %v, %v", msgs, err)
	}
	// Non-self packet dropped without error.
	if err := g.HandlePacket(nil, protocol.Packet{Opcode: 200}); err != nil {
		t.Fatal(err)
	}
}
