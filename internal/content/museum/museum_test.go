package museum

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The kudos contract Bone Voyage reads: get starts at 0,
// award fills the new total, get reflects it.
func TestMuseumKudosContract(t *testing.T) {
	st := &state{}
	plugin := plugins.Plugin{Name: "MuseumTest", Register: st.register}
	hub := plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("kudosTest", game.Location{X: 3222, Y: 3218})

	get := map[string]any{"player": p, "kudos": -1}
	hub.EmitCustomEvent("museum:get-kudos", get)
	if get["kudos"] != 0 {
		t.Fatalf("initial kudos = %v, want 0", get["kudos"])
	}
	award := map[string]any{"player": p, "amount": 100, "source": "test", "kudos": 0}
	hub.EmitCustomEvent("museum:award-kudos", award)
	if award["kudos"] != 100 {
		t.Fatalf("award total = %v, want 100", award["kudos"])
	}
	hub.EmitCustomEvent("museum:get-kudos", get)
	if get["kudos"] != 100 {
		t.Fatalf("kudos after award = %v, want 100", get["kudos"])
	}
}
