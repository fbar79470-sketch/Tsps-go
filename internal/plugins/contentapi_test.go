package plugins

import (
	"net/url"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 88 seams: content API, can-bank gate, player options.

func TestContentAPI(t *testing.T) {
	hub := NewHub([]Plugin{{
		Name: "ContentTest",
		Register: func(api *Api) {
			api.RegisterCustomInterface(map[string]any{
				"groupId": 30099, "widgets": []any{map[string]any{"uid": 1}},
			})
			api.RegisterCustomInterface(map[string]any{"groupId": 0, "widgets": []any{}})
			api.RegisterContentEndpoint("echo", func(query url.Values, segments []string) any {
				return map[string]any{"q": query.Get("q"), "segments": segments}
			})
			api.RegisterContentEndpoint("boom", func(url.Values, []string) any { panic("x") })
			api.RegisterContentEndpoint("nil", func(url.Values, []string) any { return nil })
		},
	}}, HubOptions{})
	hub.Load()
	hub.SetWorldInfo("TestWorld", []string{"members"})

	if _, ok := hub.CustomInterface(30099); !ok {
		t.Fatal("custom interface not registered")
	}
	resp := hub.ResolveContentAPI("GET", "/api/interfaces/30099", "")
	if resp == nil || resp.Status != 200 || !strings.Contains(resp.Body, "30099") {
		t.Fatalf("interfaces resp = %+v", resp)
	}
	etag := resp.Headers["ETag"]
	if etag == "" {
		t.Fatal("missing etag")
	}
	if again := hub.ResolveContentAPI("GET", "/api/interfaces/30099", etag); again.Status != 304 {
		t.Fatalf("etag resp = %d", again.Status)
	}
	if resp := hub.ResolveContentAPI("GET", "/api/world-info", ""); resp.Status != 200 ||
		!strings.Contains(resp.Body, "TestWorld") {
		t.Fatalf("world-info = %+v", resp)
	}
	if resp := hub.ResolveContentAPI("GET", "/api/echo/Sub?q=hi", ""); resp.Status != 200 ||
		!strings.Contains(resp.Body, "hi") {
		t.Fatalf("echo = %+v", resp)
	}
	if resp := hub.ResolveContentAPI("GET", "/api/nope", ""); resp.Status != 404 {
		t.Fatalf("unknown = %d", resp.Status)
	}
	if resp := hub.ResolveContentAPI("POST", "/api/echo", ""); resp.Status != 405 {
		t.Fatalf("post = %d", resp.Status)
	}
	if resp := hub.ResolveContentAPI("GET", "/api/boom", ""); resp.Status != 500 {
		t.Fatalf("boom = %d", resp.Status)
	}
	if resp := hub.ResolveContentAPI("GET", "/api/nil", ""); resp.Status != 404 {
		t.Fatalf("nil = %d", resp.Status)
	}
	if resp := hub.ResolveContentAPI("GET", "/other", ""); resp != nil {
		t.Fatalf("non-api = %+v", resp)
	}
}

func TestCanBankGate(t *testing.T) {
	hub := NewHub([]Plugin{{
		Name: "BankGate",
		Register: func(api *Api) {
			api.OnCanBank(func(event *CanBankEvent) {
				allow := event.Source != "open"
				event.Allow = &allow
			})
		},
	}}, HubOptions{})
	hub.Load()
	p := game.NewPlayer("banker", game.Location{})
	if allow := hub.EmitCanBank(p, "open"); allow == nil || *allow {
		t.Fatal("open not denied")
	}
	if allow := hub.EmitCanBank(p, "deposit-box"); allow == nil || !*allow {
		t.Fatal("deposit-box not allowed")
	}
}

func TestPlayerOptionGate(t *testing.T) {
	seen := 0
	hub := NewHub([]Plugin{{
		Name: "OptionGate",
		Register: func(api *Api) {
			api.OnPlayerOption(func(event *PlayerOptionEvent) {
				seen = event.Option
				event.Handled = true
			})
		},
	}}, HubOptions{})
	hub.Load()
	p := game.NewPlayer("opt", game.Location{})
	target := game.NewPlayer("target", game.Location{})
	event := &PlayerOptionEvent{Player: p, Target: target, Option: 8}
	if !hub.EmitPlayerOption(event) || seen != 8 {
		t.Fatalf("handled=%v seen=%d", event.Handled, seen)
	}
}
