package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 212: Combat Achievements byEvent kill emits from
// killCount195, Wilderness boss name mapping, and the
// Fishing Trawler catch-awarded fish shape.

func TestCAKill212(t *testing.T) {
	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{ZulrahPlugin,
		capture209(&events, &payloads, "combat-achievements:kill")},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase212", game.Location{X: 3222, Y: 3218})
	p.EmitCustomEvent = hub.EmitCustomEvent
	killCount195(p, "zulrah:kills", "Zulrah")
	killCount195(p, "zulrah:kills", "Zulrah")
	// Non-byEvent labels stay silent: the CA NPC-death
	// counter already counts them.
	killCount195(p, "vorkath:kills", "Vorkath")
	killCount195(p, "clan-wars:wins", "Clan Wars")
	// Awakened syncs no count.
	killCount195(p, "vardorvis:awakened-kills", "Vardorvis (Awakened)")
	// Aliases resolve to the CA monster name.
	killCount195(p, "royal-titans:kills", "Royal Titan")
	killCount195(p, "moons-of-peril:chests", "Moons of Peril chest")
	if len(payloads) != 5 {
		t.Fatalf("kill payloads = %v", payloads)
	}
	if payloads[0]["monster"] != "Zulrah" || payloads[0]["count"] != 1 ||
		payloads[1]["count"] != 2 {
		t.Fatalf("zulrah payloads = %v", payloads[:2])
	}
	if payloads[2]["monster"] != "Vardorvis" {
		t.Fatalf("awakened payload = %v", payloads[2])
	}
	if _, synced := payloads[2]["count"]; synced {
		t.Fatalf("awakened payload synced a count: %v", payloads[2])
	}
	if payloads[3]["monster"] != "Royal Titans" ||
		payloads[4]["monster"] != "Moons of Peril" {
		t.Fatalf("alias payloads = %v", payloads[3:])
	}
	// Wilderness bosses map by NPC name; Phase 213: the
	// single variants count for their group monster.
	api := instance.apis["Zulrah"]
	wildernessCA212(api, p, "callisto")
	wildernessCA212(api, p, "vet'ion")
	wildernessCA212(api, p, "artio")
	wildernessCA212(api, p, "scorpia")
	if len(payloads) != 8 || payloads[5]["monster"] != "Callisto" ||
		payloads[6]["monster"] != "Vet'ion" ||
		payloads[7]["monster"] != "Callisto" {
		t.Fatalf("wilderness payloads = %v", payloads)
	}
}

func TestTrawlerAward212(t *testing.T) {
	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{FishingTrawlerPlugin,
		capture209(&events, &payloads, "fishing-trawler:catch-awarded")},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase212b", game.Location{X: 3222, Y: 3218})
	api := instance.apis["FishingTrawler"]
	trawlerAward212(api, p, map[int]int{389: 2, 383: 1})
	trawlerAward212(api, p, map[int]int{})
	if len(payloads) != 2 {
		t.Fatalf("award payloads = %v", payloads)
	}
	fish, ok := payloads[0]["fish"].([]map[string]any)
	if !ok || len(fish) != 2 || fish[0]["itemId"] != 383 ||
		fish[1]["itemId"] != 389 || fish[1]["amount"] != 2 {
		t.Fatalf("fish = %v", payloads[0]["fish"])
	}
	empty, ok := payloads[1]["fish"].([]map[string]any)
	if !ok || len(empty) != 0 {
		t.Fatalf("empty fish = %v", payloads[1]["fish"])
	}
}
