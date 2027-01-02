package smallbatch

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 220 gap fixes: tallies and askers cores landed
// without.
//
//   - Wilderness bosses shared one tally, so Combat
//     Achievements could neither sync nor restore
//     per-monster counts, and every pet roll awarded
//     Callisto's pet. Per-boss persisted tallies now
//     drive the message, the pet, the CA group count
//     and the kill-count restore answerer.
//   - TzHaar-Ket-Rak counted any NPC death during a run;
//     only Jad deaths advance it now (batch195_bosses.go
//     guard, infinite HUD + respawn-failure exit there).
//   - moons-of-peril:camps-open was answered by Perilous
//     Moons but never asked; ::moons camp asks it and
//     rests the player at an open Neypotzli camp.

// wildySlug220 is a Wilderness boss's tally slug.
func wildySlug220(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), "'", "")
}

// wildyAttr220 is a Wilderness boss's persisted tally.
func wildyAttr220(name string) string {
	return "wilderness-bosses:" + wildySlug220(name) + ":kills"
}

// wildyGroup220 maps a Wilderness boss to its Combat
// Achievements monster and the variant it pairs with
// (batch212 group pairing); Scorpia has no byEvent
// monster and stays silent.
var wildyGroup220 = map[string]struct {
	monster string
	pair    string
}{
	"Callisto":   {"Callisto", "Artio"},
	"Artio":      {"Callisto", "Callisto"},
	"Venenatis":  {"Venenatis", "Spindel"},
	"Spindel":    {"Venenatis", "Venenatis"},
	"Vet'ion":    {"Vet'ion", "Calvar'ion"},
	"Calvar'ion": {"Vet'ion", "Vet'ion"},
}

// wildyGroupKills220 is a boss's group tally (its own
// kills plus its single/multi variant's).
func wildyGroupKills220(p *game.Player, boss string) int {
	total := attrInt194(p, wildyAttr220(boss))
	if group, ok := wildyGroup220[boss]; ok {
		total += attrInt194(p, wildyAttr220(group.pair))
	}
	return total
}

// wildyKill220 records one Wilderness boss death by NPC
// name: shared tally (kept for compatibility), per-boss
// tally + message, the dead boss's pet roll, the
// Voidwaker piece roll, and the CA byEvent kill with
// the group count synced. False for a non-boss name.
func wildyKill220(api *plugins.Api, p *game.Player,
	npcName string) bool {
	if p == nil {
		return false
	}
	name := strings.ToLower(npcName)
	var boss *wildyBoss197
	for i := range wildyBosses197 {
		if strings.Contains(name,
			strings.ToLower(wildyBosses197[i].name)) {
			boss = &wildyBosses197[i]
			break
		}
	}
	if boss == nil {
		return false
	}
	p.SetAttribute("wilderness-bosses:kills",
		attrInt194(p, "wilderness-bosses:kills")+1)
	killCount195(p, wildyAttr220(boss.name), boss.name)
	if group, ok := wildyGroup220[boss.name]; ok && api != nil {
		api.EmitCustomEvent("combat-achievements:kill",
			map[string]any{
				"player":  p,
				"monster": group.monster,
				"count":   wildyGroupKills220(p, boss.name),
			})
	}
	if api != nil {
		petRoll197(api, p, boss.petItem, 1.0/2000)
	}
	if randFloat197() < 0.005 {
		p.SendMessage("The boss drops a Voidwaker piece!")
	}
	return true
}

// registerWildy220 wires the per-boss death counter and
// the CA kill-count restore answerer into
// WildernessBosses, replacing the shared-tally
// bossDeath197 registration.
func registerWildy220(api *plugins.Api) {
	for _, boss := range wildyBosses197 {
		api.PersistAttribute(wildyAttr220(boss.name), 0)
	}
	api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
		if event == nil || event.Killer == nil {
			return
		}
		wildyKill220(api, event.Killer, npcName194(event.NPC))
	})
	api.OnCustomEvent("combat-achievements:kill-count",
		answerWildyKillCount220)
}

// answerWildyKillCount220 restores the three CA group
// totals from the per-boss tallies, never lowering a
// count another answerer set (batch213 precedent).
func answerWildyKillCount220(payload any) {
	req, _ := payload.(map[string]any)
	if req == nil {
		return
	}
	p, _ := req["player"].(*game.Player)
	counts, _ := req["counts"].(map[string]any)
	if p == nil || counts == nil {
		return
	}
	for _, boss := range []string{"Callisto", "Venenatis", "Vet'ion"} {
		n := wildyGroupKills220(p, boss)
		if n <= 0 {
			continue
		}
		if existing, ok := counts[boss].(int); !ok || n > existing {
			counts[boss] = n
		}
	}
}

// ketRakJad220 reports whether an NPC death is a Jad
// (the challenge Jad, JalTok-Jad/TzTok-Jad by name);
// other deaths during a run must not advance it.
func ketRakJad220(npcName string) bool {
	return strings.Contains(strings.ToLower(npcName), "jad")
}

// Neypotzli bounds (slayer area table box).
const (
	neypotzliMinX220 = 1344
	neypotzliMaxX220 = 1472
	neypotzliMinY220 = 9536
	neypotzliMaxY220 = 9728
)

// inNeypotzli220 reports whether p stands in Neypotzli.
func inNeypotzli220(p *game.Player) bool {
	if p == nil {
		return false
	}
	loc := p.Location()
	return loc.X >= neypotzliMinX220 && loc.X <= neypotzliMaxX220 &&
		loc.Y >= neypotzliMinY220 && loc.Y <= neypotzliMaxY220
}

// moonsCampsOpen220 asks moons-of-peril:camps-open.
// Unanswered (no quest plugin) stays allowed, matching
// moonsCanEnter215; an explicit false refuses.
func moonsCampsOpen220(api *plugins.Api, p *game.Player) bool {
	if api == nil || p == nil {
		return true
	}
	req := map[string]any{"player": p, "open": true}
	api.EmitCustomEvent("moons-of-peril:camps-open", req)
	open, ok := req["open"].(bool)
	return !ok || open
}

// moonsCamp220 rests p at a Neypotzli camp when the
// camps are open: run energy restored. False outside
// Neypotzli or while the camps are shut.
func moonsCamp220(api *plugins.Api, p *game.Player) bool {
	if p == nil || !inNeypotzli220(p) {
		return false
	}
	if !moonsCampsOpen220(api, p) {
		p.SendMessage("The camps are not open to you yet.")
		return false
	}
	p.SetRunEnergy(100)
	p.SendMessage("You rest at the camp and recover your energy.")
	return true
}
