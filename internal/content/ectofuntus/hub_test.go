// Hub-level registration tests: the named and generic
// hooks claim through the real hub emits, as the
// listeners drive them in production.
package ectofuntus

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func newTestHub(t *testing.T, e *ectofuntus) *plugins.Hub {
	t.Helper()
	hub := plugins.NewHub([]plugins.Plugin{e.plugin()}, plugins.HubOptions{
		Logger:       log.New(io.Discard, "", 0),
		MembersWorld: true,
	})
	hub.SetTaskManager(e.tasks)
	hub.SetItemResolver(func(id int) (string, bool) {
		switch id {
		case EctophialID, EctophialEmptyID:
			return "Ectophial", false
		case PotID:
			return "Pot", false
		case BucketID:
			return "Bucket", false
		}
		return "", false
	})
	hub.SetItemActionsResolver(func(id int) []string {
		if id == EctophialID || id == EctophialEmptyID {
			return []string{"Empty", "", "", "", "Drop"}
		}
		return game.DefaultInventoryActions()
	})
	hub.SetObjectDefinitionResolver(func(id int, player *game.Player) plugins.ObjectDefinition {
		switch id {
		case e.tables.LocBin:
			return fakeObjectDef{id: id, name: "Bin", interactions: []string{"Empty"}}
		case e.tables.LocEctofuntus:
			return fakeObjectDef{id: id, name: "Ectofuntus", interactions: []string{"Worship"}}
		case 17116:
			return fakeObjectDef{id: id, name: "Pool of Slime"}
		}
		return fakeObjectDef{id: id, name: "Other"}
	})
	hub.Load()
	return hub
}

func TestHubObjectAndItemClaims(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	hub := newTestHub(t, e)
	p, _ := worshipFixture(t, e, "pot_bonemeal_big", 1, 0, 70, 0, true)
	tickTo(e, 1)

	// Worship by name.
	if !hub.EmitObjectInteraction(objectEvent(p, "Ectofuntus", []string{"Worship"}, e.tables.LocEctofuntus, 1, game.Location{X: 3658, Y: 3518, Z: 0})) {
		t.Fatalf("Worship click not claimed through the hub")
	}
	if got := e.tokens(p); got != 5 {
		t.Errorf("tokens = %d, want 5", got)
	}
	// Wind by name starts a round.
	if !hub.EmitObjectInteraction(objectEvent(p, "Bone grinder", []string{"Wind", "Status"}, e.tables.LocGrinderHandle, 1, game.Location{X: 3659, Y: 3525, Z: 1})) {
		t.Fatalf("Wind click not claimed through the hub")
	}
	if e.sessions[p] == nil {
		t.Fatalf("Wind started no session")
	}
	// Bin Empty by name claims; a foreign Bin falls
	// through (emptyBin's id check).
	if !hub.EmitObjectInteraction(objectEvent(p, "Bin", []string{"Empty"}, e.tables.LocBin, 1, game.Location{X: 3658, Y: 3525, Z: 1})) {
		t.Fatalf("Bin Empty not claimed through the hub")
	}
	if hub.EmitObjectInteraction(objectEvent(p, "Bin", []string{"Empty"}, 9999, 1, game.Location{X: 3658, Y: 3525, Z: 1})) {
		t.Errorf("foreign Bin Empty claimed, want fall-through")
	}
	// Bones on the Loader claim through the generic hook.
	give(p, fixtureID("big_bones"), 1)
	ev := &plugins.ItemOnObjectEvent{Player: p, Object: game.NewGameObject(e.tables.LocLoader, grinderTiles["load"], 10, 0, nil), ObjectID: e.tables.LocLoader, ItemID: fixtureID("big_bones"), Item: game.NewItem(fixtureID("big_bones"), 1)}
	if !hub.EmitItemOnObject(ev) {
		t.Fatalf("bones on loader not claimed through the hub")
	}
	// A Pot on the Bin claims through the named hook.
	ev2 := &plugins.ItemOnObjectEvent{Player: p, Object: game.NewGameObject(e.tables.LocBin, grinderTiles["fill"], 10, 0, nil), ObjectID: e.tables.LocBin, ItemID: PotID, Item: game.NewItem(PotID, 1)}
	if !hub.EmitItemOnObject(ev2) {
		t.Fatalf("pot on bin not claimed through the hub")
	}
	// A Bucket on the Pool of Slime claims and animates.
	give(p, BucketID, 1)
	ev3 := &plugins.ItemOnObjectEvent{Player: p, Object: game.NewGameObject(17116, game.Location{X: 3676, Y: 9882, Z: 0}, 10, 0, nil), ObjectID: 17116, ItemID: BucketID, Item: game.NewItem(BucketID, 1)}
	if !hub.EmitItemOnObject(ev3) {
		t.Fatalf("bucket on pool not claimed through the hub")
	}
	if anim := p.Animation(); anim == nil || anim.ID != e.tables.SeqFillingBucket {
		t.Errorf("animation = %v, want the filling seq", anim)
	}
}

func TestHubEctophialAndDialogue(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	hub := newTestHub(t, e)
	e.randIntn = func(n int) int { return 0 }
	p, _ := phialPlayer(t, e)
	slot := slotOf(p, EctophialID)

	if !hub.EmitItemAction(emptyEvent(p, slot)) {
		t.Fatalf("Empty not claimed through the hub")
	}
	if e.sessions[p] == nil || e.sessions[p].kind != sessionPour {
		t.Fatalf("Empty started no pour session")
	}
	// The empty phial on the Ectofuntus falls through the
	// named hook while full... the pour emptied it; the
	// manual refill claims it.
	ev := &plugins.ItemOnObjectEvent{Player: p, Object: game.NewGameObject(e.tables.LocEctofuntus, game.Location{X: 3658, Y: 3518, Z: 0}, 10, 0, nil), ObjectID: e.tables.LocEctofuntus, ItemID: EctophialEmptyID, Item: game.NewItem(EctophialEmptyID, 1)}
	if !hub.EmitItemOnObject(ev) {
		t.Fatalf("empty phial on Ectofuntus not claimed through the hub")
	}

	// Dialogue variant + condition + line through the hub.
	p2, _ := newTestPlayer("talker", game.Location{X: 3659, Y: 3522, Z: 0})
	e.setTokens(p2, 7)
	if got := hub.EmitNpcDialogueVariant(discipleContext(p2)); got == nil || got.Variant != noGhostspeakVariant {
		t.Errorf("hub variant = %+v, want %q", got, noGhostspeakVariant)
	}
	wearAmulet(p2, GhostspeakAmuletID)
	if got := hub.EmitNpcDialogueVariant(discipleContext(p2)); got == nil || got.Variant != claimVariant {
		t.Errorf("hub variant = %+v, want %q", got, claimVariant)
	}
	if got := hub.EmitNpcDialogueCondition(conditionEvent(p2, roomInventoryCondition)); got == nil || !*got {
		t.Errorf("hub room condition = %v, want true", got)
	}
	line := lineEvent(p2, claimLine)
	hub.EmitCustomEvent(plugins.NpcDialogueLineEventName, line)
	if want := "Certainly, mortal. Here's 7 ectotokens."; line.Text != want {
		t.Errorf("hub claim line = %q, want %q", line.Text, want)
	}
	if line.Before == nil {
		t.Fatalf("hub claim line has no Before")
	}
	line.Before()
	if got := countItem(p2, EctoTokenID); got != 7 {
		t.Errorf("claimed tokens = %d, want 7", got)
	}
}
