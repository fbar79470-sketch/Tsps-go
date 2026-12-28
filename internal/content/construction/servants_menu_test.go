package construction

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Bug 4 regression (found live 2026-11-30): servantMenu passed
// bare func() callbacks to Api.SendMultiChatboxPrompt, whose
// PromptCallback assertion rejected them, so NO servant menu
// ever appeared — Rick's greeting advanced but the hire menu
// never arrived. adaptMenuPairs must wrap every func() as a
// PromptCallback (and pass PromptCallback values through).
func TestAdaptMenuPairsWrapsBareCallbacks(t *testing.T) {
	called := 0
	out := adaptMenuPairs(
		"What can you do?", func() { called++ },
		"You're hired!", func() { called += 10 },
	)
	if len(out) != 4 {
		t.Fatalf("adapted len = %d, want 4", len(out))
	}
	for i := 0; i < len(out); i += 2 {
		if _, ok := out[i+1].(plugins.PromptCallback); !ok {
			t.Fatalf("pair %d callback has type %T, want plugins.PromptCallback", i/2, out[i+1])
		}
	}
	// The wrapped callbacks still run the originals, in order.
	out[1].(plugins.PromptCallback)(game.NewPlayer("tester", game.Location{}), 0, "What can you do?")
	out[3].(plugins.PromptCallback)(game.NewPlayer("tester", game.Location{}), 1, "You're hired!")
	if called != 11 {
		t.Fatalf("called = %d, want 11", called)
	}
}

func TestAdaptMenuPairsPassesThroughPromptCallbacks(t *testing.T) {
	called := 0
	cb := plugins.PromptCallback(func(*game.Player, int, string) { called++ })
	out := adaptMenuPairs("Only", cb)
	if len(out) != 2 {
		t.Fatalf("adapted len = %d, want 2", len(out))
	}
	got, ok := out[1].(plugins.PromptCallback)
	if !ok {
		t.Fatalf("pair callback has type %T, want plugins.PromptCallback", out[1])
	}
	got(nil, 0, "Only")
	if called != 1 {
		t.Fatalf("called = %d, want 1", called)
	}
}
