package smallbatch

import (
	"testing"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 209: diary producer emits (ferries:departed,
// gnome-restaurant:delivered, kharedst:teleported) and the
// diary:tokkul ask.

func capture209(events *[]string, payloads *[]map[string]any, names ...string) plugins.Plugin {
	return plugins.Plugin{
		Name: "Capture209",
		Register: func(api *plugins.Api) {
			for _, name := range names {
				name := name
				api.OnCustomEvent(name, func(payload any) {
					*events = append(*events, name)
					if m, ok := payload.(map[string]any); ok {
						*payloads = append(*payloads, m)
					}
				})
			}
		},
	}
}

func TestFerriesDeparted209(t *testing.T) {
	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{FerriesPlugin,
		capture209(&events, &payloads, "ferries:departed")},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("ferry209", game.Location{X: 2775, Y: 3233, Z: 1})
	if !ferryTravel194(p, "barnaby-ardougne") {
		t.Fatal("barnaby-ardougne refused")
	}
	if len(events) != 1 || payloads[0]["route"] != "barnaby-ardougne" {
		t.Fatalf("departed events = %v %v", events, payloads)
	}
	if from, ok := payloads[0]["from"].(game.Location); !ok || from.X != 2775 {
		t.Fatalf("departed from = %v", payloads[0]["from"])
	}
}

func TestGnomeDelivered209(t *testing.T) {
	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{GnomeRestaurantPlugin,
		capture209(&events, &payloads, "gnome-restaurant:delivered")},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("gnome209", game.Location{X: 3222, Y: 3218, Z: 0})
	gnomeOrders194.Lock()
	gnomeOrders194.byPlayer[p] = &gnomeOrder194{
		recipient: "Burkor", tier: "easy",
		deadline: time.Now().UnixMilli() + 60000,
	}
	gnomeOrders194.Unlock()
	if !gnomeDeliver194(p) {
		t.Fatal("delivery refused")
	}
	if len(events) != 1 || payloads[0]["recipient"] != "Burkor" {
		t.Fatalf("delivered events = %v %v", events, payloads)
	}
}

func TestKharedstTeleported209(t *testing.T) {
	var events []string
	var payloads []map[string]any
	var api *plugins.Api
	hub := plugins.NewHub([]plugins.Plugin{
		capture209(&events, &payloads, "kharedst:teleported"),
		{Name: "Api209", Register: func(a *plugins.Api) { api = a }},
	}, plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("kharedst209", game.Location{X: 3222, Y: 3218, Z: 0})
	p.SetAttribute(memoirsCharges198, 3)
	dest := memoirsPages198[0]
	if !kourendTeleport198(api, p, memoirsCharges198, 100, dest,
		"kharedst:teleported") {
		t.Fatal("memoirs teleport refused")
	}
	if len(events) != 1 || payloads[0]["city"] != "hosidius" ||
		payloads[0]["destination"] != "hosidius" {
		t.Fatalf("kharedst events = %v %v", events, payloads)
	}
}

func TestDiaryTokkul209(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{
		{Name: "TzhaarFightCaves", Register: func(api *plugins.Api) {
			instance.remember("TzhaarFightCaves", api)
		}},
		{Name: "Diary209", Register: func(api *plugins.Api) {
			api.OnCustomEvent("diary:tokkul", func(payload any) {
				if m, ok := payload.(map[string]any); ok {
					if amount, ok := m["amount"].(int); ok {
						m["amount"] = amount * 2
					}
				}
			})
		}},
	}, plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("tokkul209", game.Location{X: 3222, Y: 3218, Z: 0})
	if got := diaryTokkul209("TzhaarFightCaves", p, 100); got != 200 {
		t.Fatalf("diaryTokkul209 = %d, want 200", got)
	}
	if got := diaryTokkul209("NoSuchPlugin209", p, 100); got != 100 {
		t.Fatalf("unanswered diaryTokkul209 = %d, want 100", got)
	}
}
