package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 205 gap fixes: Ironman open-setup + typed mode,
// Pets wily cats, GiantsFoundry commission/discard.

type ironmanQuery205 struct {
	Player *game.Player
	Mode   string
	Label  string
}

type ironmanSetup205 struct {
	Player   *game.Player
	Upgrades bool
	Handled  bool
	OnClosed func()
}

type chatboxSession205 struct {
	*fakeSession
	chatboxID int
}

func (s *chatboxSession205) SendChatboxInterface(groupID int, _ bool) {
	s.chatboxID = groupID
}
func (s *chatboxSession205) SendInterfaceRemoval() { s.chatboxID = -1 }
func (s *chatboxSession205) IsChatboxInterface(groupID int) bool {
	return groupID == s.chatboxID
}

func TestIronmanSetup205(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{IronmanPlugin},
		plugins.HubOptions{MembersWorld: true})
	registry := game.NewMultiChatboxPrompt(nil)
	hub.SetMultiChatboxPrompt(registry)
	hub.Load()
	p, fs := testPlayer()
	p.Session = &chatboxSession205{fakeSession: fs, chatboxID: -1}

	// Typed mode query (Tutorial Island's shape).
	q := &ironmanQuery205{Player: p}
	hub.EmitCustomEvent("ironman:mode", q)
	if q.Mode != "none" || q.Label == "" {
		t.Fatalf("typed mode: %+v", q)
	}

	closed := 0
	setup := &ironmanSetup205{Player: p, Upgrades: true,
		OnClosed: func() { closed++ }}
	hub.EmitCustomEvent("ironman:open-setup", setup)
	if !setup.Handled {
		t.Fatal("open-setup not handled")
	}
	// Seven options page behind "More options...".
	_, options, ok := registry.GetPending(p)
	if !ok || len(options) != 5 || options[4] != "More options..." {
		t.Fatalf("pending prompt: %v ok=%v", options, ok)
	}
	// Pick the first mode (Ironman).
	if !registry.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("mode pick not consumed")
	}
	if ironmanMode194(p) != "ironman" || closed != 1 {
		t.Fatalf("mode=%q closed=%d", ironmanMode194(p), closed)
	}
	q = &ironmanQuery205{Player: p}
	hub.EmitCustomEvent("ironman:mode", q)
	if q.Mode != "ironman" {
		t.Fatalf("typed mode after setup: %+v", q)
	}

	// Already chosen: handled, OnClosed still fires once.
	setup = &ironmanSetup205{Player: p, OnClosed: func() { closed++ }}
	hub.EmitCustomEvent("ironman:open-setup", setup)
	if !setup.Handled || closed != 2 {
		t.Fatalf("reopen: handled=%v closed=%d", setup.Handled, closed)
	}
}

func TestWilyCat205(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{PetsPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p, _ := testPlayer()

	status := map[string]any{"player": p, "overgrown": false, "wily": false}
	hub.EmitCustomEvent("pets:wily-cat-status", status)
	if status["overgrown"] != false || status["wily"] != false {
		t.Fatalf("status with no cat: %v", status)
	}
	candidate := map[string]any{"player": p, "candidate": nil}
	hub.EmitCustomEvent("pets:naming-candidate", candidate)
	if candidate["candidate"] != nil {
		t.Fatalf("candidate with no cat: %v", candidate)
	}

	give194(p, 1567, 1) // overgrown cat
	status = map[string]any{"player": p}
	hub.EmitCustomEvent("pets:wily-cat-status", status)
	if status["overgrown"] != true || status["wily"] != false {
		t.Fatalf("status with overgrown cat: %v", status)
	}
	candidate = map[string]any{"player": p, "candidate": nil}
	hub.EmitCustomEvent("pets:naming-candidate", candidate)
	if candidate["candidate"] != 1567 {
		t.Fatalf("candidate: %v", candidate)
	}

	train := map[string]any{"player": p, "trained": false}
	hub.EmitCustomEvent("pets:train-wily-cat", train)
	if train["trained"] != true || held194(p, 1567) != 0 ||
		held194(p, 6555) != 1 {
		t.Fatalf("train: %v overgrown=%d wily=%d",
			train, held194(p, 1567), held194(p, 6555))
	}
	status = map[string]any{"player": p}
	hub.EmitCustomEvent("pets:wily-cat-status", status)
	if status["wily"] != true || status["overgrown"] != false {
		t.Fatalf("status after training: %v", status)
	}
}

type foundryCommission205 struct {
	Player   *game.Player
	Words    []int
	Tutorial bool
}

func TestFoundryCommission205(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{GiantsFoundryPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p, _ := testPlayer()

	hub.EmitCustomEvent("giants-foundry:start-commission",
		&foundryCommission205{Player: p, Words: []int{3, 4}, Tutorial: true})
	if attrInt194(p, "giants-foundry:preform-tier") == 0 {
		t.Fatal("commission seated no preform")
	}
	hub.EmitCustomEvent("giants-foundry:discard-preform",
		map[string]any{"player": p})
	if attrInt194(p, "giants-foundry:preform-tier") != 0 {
		t.Fatal("discard kept the preform")
	}
}
