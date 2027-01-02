package shortcuts

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 218: Stronghold claims emit emotes:unlock with
// the sos_emote_* names (previously only the raw varbit
// ids were sent, so Emotes never recorded the unlock).
func TestStrongholdEmoteUnlock218(t *testing.T) {
	want := []string{
		"sos_emote_flap", "sos_emote_doh",
		"sos_emote_idea", "sos_emote_stamp",
	}
	for floor, name := range want {
		if sosRewards[floor].emoteName != name {
			t.Fatalf("floor %d emoteName = %q, want %q",
				floor, sosRewards[floor].emoteName, name)
		}
	}
	var got []string
	var api *plugins.Api
	stub := plugins.Plugin{
		Name: "EmotesStub218",
		Register: func(a *plugins.Api) {
			api = a
			a.OnCustomEvent("emotes:unlock",
				func(payload any) {
					req, _ := payload.(map[string]any)
					if varbit, _ := req["varbit"].(string); varbit != "" {
						got = append(got, varbit)
					}
				})
		},
	}
	hub := plugins.NewHub([]plugins.Plugin{stub},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	sh := &shared{api: api}
	p := game.NewPlayer("phase218sos",
		game.Location{X: 1900, Y: 5243})
	for floor := range want {
		sh.sosUnlockEmote218(p, floor)
	}
	if len(got) != len(want) {
		t.Fatalf("unlock emits = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unlock emits = %v, want %v", got, want)
		}
	}
	// Nil api / bad floor: no panic, no emit.
	(&shared{}).sosUnlockEmote218(p, 0)
	sh.sosUnlockEmote218(p, 99)
	if len(got) != len(want) {
		t.Fatalf("extra emits: %v", got)
	}
}
