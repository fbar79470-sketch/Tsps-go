package greegrees

import (
	"testing"

	"osrs-go-server/internal/game"
)

// The Tchiki nut cave / hot-coal room are transform zones,
// and Ape Atoll natives aggress human-form players (until
// Monkey Madness II, unported, so the hook answers true).
func TestPhase150ZonesAndNativeAggression(t *testing.T) {
	for _, loc := range []game.Location{
		{X: 3022, Y: 5457}, {X: 3060, Y: 5485},
	} {
		if !inTransformZone(loc) {
			t.Errorf("%v not a transform zone", loc)
		}
	}
	g := &greegrees{bootstrapped: map[*game.Player]bool{}}
	area := g.areaHooks()
	p := game.NewPlayer("human", game.Location{X: 2800, Y: 2760})
	p.Session = &fakeSender{}
	native := game.NewNPC(5238, game.Location{X: 2801, Y: 2760})
	if allow := area.NpcAggressionHook(p, native); allow == nil || !*allow {
		t.Fatal("native does not aggress human")
	}
	other := game.NewNPC(9999, game.Location{X: 2801, Y: 2760})
	if allow := area.NpcAggressionHook(p, other); allow != nil {
		t.Fatal("non-native answered aggression")
	}
}
