package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 210: interface:closed typed shape (value and
// pointer) beside the map shape.
func TestInterfaceClosed210(t *testing.T) {
	p := game.NewPlayer("phase210", game.Location{X: 3222, Y: 3218})
	if got, id, ok := interfaceClosed210(game.InterfaceClosedEvent{Player: p, InterfaceID: 136}); !ok || got != p || id != 136 {
		t.Fatalf("value shape = %v %d %v", got, id, ok)
	}
	if got, id, ok := interfaceClosed210(&game.InterfaceClosedEvent{Player: p, InterfaceID: 747}); !ok || got != p || id != 747 {
		t.Fatalf("pointer shape = %v %d %v", got, id, ok)
	}
	if got, id, ok := interfaceClosed210(map[string]any{"player": p, "interfaceId": 12}); !ok || got != p || id != 12 {
		t.Fatalf("map shape = %v %d %v", got, id, ok)
	}
	if _, _, ok := interfaceClosed210(nil); ok {
		t.Fatal("nil payload read as closed")
	}
	if _, _, ok := interfaceClosed210((*game.InterfaceClosedEvent)(nil)); ok {
		t.Fatal("nil event read as closed")
	}
}
