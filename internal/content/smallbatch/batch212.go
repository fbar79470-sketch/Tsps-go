package smallbatch

// Phase 212 gap fixes: Combat Achievements byEvent kill
// emits and the Fishing Trawler catch-awarded shape.
//
// Combat Achievements counts its byEvent monsters only
// from combat-achievements:kill (its NPC-death counter
// skips them), but the smallbatch boss cores record
// kills through killCount195 and never emitted, so
// Zulrah/Scurrius/Skotizo/Vardorvis/Nex/Amoxliatl/
// Abyssal Sire/Araxxor/Doom of Mokhaiotl/Royal Titans/
// Wintertodt/Moons of Peril and the three raids never
// counted (nor did the Western diary's Zulrah task,
// which listens for the same event). Non-byEvent labels
// must stay silent: the CA NPC-death counter already
// counts them and emitting would double-count.

import (
	"sort"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// caByEvent212 maps a killCount195 label to the Combat
// Achievements monster it counts for. sync carries the
// boss tally as the event count (the CA answerer raises
// its total to it), so pre-existing boss kills are not
// lost; Vardorvis (Awakened) must not sync, or the
// awakened tally would overwrite the normal one.
var caByEvent212 = map[string]struct {
	monster string
	sync    bool
}{
	"Zulrah":               {"Zulrah", true},
	"Scurrius":             {"Scurrius", true},
	"Skotizo":              {"Skotizo", true},
	"Vardorvis":            {"Vardorvis", true},
	"Vardorvis (Awakened)": {"Vardorvis", false},
	"Nex":                  {"Nex", true},
	"Amoxliatl":            {"Amoxliatl", true},
	"Abyssal Sire":         {"Abyssal Sire", true},
	"Araxxor":              {"Araxxor", true},
	"Doom of Mokhaiotl":    {"Doom of Mokhaiotl", true},
	"Royal Titan":          {"Royal Titans", true},
	"Wintertodt":           {"Wintertodt", true},
	"Moons of Peril chest": {"Moons of Peril", true},
	"Chambers of Xeric":    {"Chambers of Xeric", true},
	"Theatre of Blood":     {"Theatre of Blood", true},
	"Tombs of Amascut":     {"Tombs of Amascut", true},
}

// emitAny212 emits on any registered smallbatch api; the
// hub is shared, so the emitting plugin's name does not
// matter to listeners. No api registered (unit tests
// that never load a hub) is a silent no-op.
func emitAny212(name string, payload any) {
	for _, api := range instance.apis {
		if api != nil {
			api.EmitCustomEvent(name, payload)
			return
		}
	}
}

// caKill212 tells Combat Achievements (and the Western
// diary) about a byEvent boss kill recorded through
// killCount195.
func caKill212(p *game.Player, label string, kills int) {
	entry, ok := caByEvent212[label]
	if !ok || p == nil {
		return
	}
	payload := map[string]any{"player": p, "monster": entry.monster}
	if entry.sync {
		payload["count"] = kills
	}
	// The player's own sink is wired to the live hub;
	// emitAny212 is the fallback for unwired players.
	if p.EmitCustomEvent != nil {
		p.EmitCustomEvent("combat-achievements:kill", payload)
		return
	}
	emitAny212("combat-achievements:kill", payload)
}

// wildernessCA212 maps a Wilderness boss death to its
// byEvent Combat Achievements monster. The shared
// "Wilderness boss" killCount195 label cannot say which
// boss died, so the NPC name decides. Phase 213: the
// single variants count for their group monster, as
// the CA collection-log table pairs them ("Callisto
// and Artio", "Venenatis and Spindel", "Vet'ion and
// Calvar'ion").
func wildernessCA212(api *plugins.Api, p *game.Player, npcName string) {
	if api == nil || p == nil {
		return
	}
	name := strings.ToLower(npcName)
	for npc, monster := range map[string]string{
		"callisto": "Callisto", "artio": "Callisto",
		"venenatis": "Venenatis", "spindel": "Venenatis",
		"vet'ion": "Vet'ion", "calvar'ion": "Vet'ion",
	} {
		if strings.Contains(name, npc) {
			api.EmitCustomEvent("combat-achievements:kill",
				map[string]any{"player": p, "monster": monster})
			return
		}
	}
}

// trawlerAward212 emits the dock-net catch in the shape
// the Ardougne diary reads: the whole award as
// fish: [{itemId, amount}], once per payout. An empty
// award still emits, so the diary clears a stale manta
// stage. Counts are keyed by resolved item id; the
// cache-less payout gives no items and awards none.
func trawlerAward212(api *plugins.Api, p *game.Player, counts map[int]int) {
	if api == nil || p == nil {
		return
	}
	ids := make([]int, 0, len(counts))
	for id, amount := range counts {
		if id > 0 && amount > 0 {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	fish := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		fish = append(fish, map[string]any{
			"itemId": id, "amount": counts[id]})
	}
	api.EmitCustomEvent("fishing-trawler:catch-awarded",
		map[string]any{"player": p, "fish": fish})
}
