package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 207: Clans guest state and Ironman vetoes.

type canStake207 struct {
	Player  *game.Player
	Allow   bool
	Message string
}

func TestClansGuest207(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{ClansPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("guest207",
		game.Location{X: 3222, Y: 3218, Z: 0})
	if !clans199.create("Guest Clan 207", "owner207") {
		t.Fatal("clan fixture create failed")
	}
	defer func() {
		clans199.mu.Lock()
		delete(clans199.clans, "guest clan 207")
		clans199.mu.Unlock()
	}()

	clansGuestCommand207(p, "No Such Clan 207")
	if clansGuest207(p) != "" {
		t.Fatal("guested in a missing clan")
	}
	clansGuestCommand207(p, "Guest Clan 207")
	if clansGuest207(p) != "Guest Clan 207" {
		t.Fatalf("guest = %q", clansGuest207(p))
	}
	ask := map[string]any{"player": p}
	hub.EmitCustomEvent("clans:guest", ask)
	if ask["clan"] != "Guest Clan 207" {
		t.Fatalf("clans:guest ask: %v", ask)
	}
	// Duel Arena's release clears guest, not own clan.
	p.SetAttribute("clans:own", "Own Clan 207")
	hub.EmitCustomEvent("clans:release-guest",
		map[string]any{"player": p})
	if clansGuest207(p) != "" {
		t.Fatal("release-guest did not clear guest clan")
	}
	if own, _ := p.GetAttribute("clans:own").(string); own != "Own Clan 207" {
		t.Fatalf("own clan touched: %q", own)
	}
}

func TestIronmanVetoes207(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{IronmanPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("iron207",
		game.Location{X: 3222, Y: 3218, Z: 0})

	// A normal account is untouched.
	stake := &canStake207{Player: p, Allow: true}
	hub.EmitCustomEvent("duelarena:can-stake", stake)
	if !stake.Allow {
		t.Fatal("normal account cannot stake")
	}
	ge := map[string]any{"player": p, "allow": true}
	hub.EmitCustomEvent("grand-exchange:can-open", ge)
	if ge["allow"] != true {
		t.Fatalf("normal account GE: %v", ge)
	}

	setIronmanMode194(p, "ironman")
	stake = &canStake207{Player: p, Allow: true}
	hub.EmitCustomEvent("duelarena:can-stake", stake)
	if stake.Allow || stake.Message == "" {
		t.Fatalf("ironman stake: %+v", stake)
	}
	ge = map[string]any{"player": p, "allow": true}
	hub.EmitCustomEvent("grand-exchange:can-open", ge)
	if ge["allow"] != false || ge["message"] == nil {
		t.Fatalf("ironman GE: %v", ge)
	}
}
