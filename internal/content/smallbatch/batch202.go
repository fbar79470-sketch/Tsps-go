package smallbatch

// Phase 202 gap fixes (docs/phases/PHASE202_PLAN.md): the
// instance/HUD seam the encounter cores named as missing,
// plus unanswered asks whose answerer core had landed —
// escape-crystal:anywhere (EscapeCrystal, 191) and
// league:complete-task (LeagueMode, 199). The skillcape
// map-payload fix is in internal/content/skillcapes.
// Logic reimplemented, nothing verbatim.

import (
	"sort"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Encounter instance + boss HUD seam ---------------------------------

// instance202 is one player's live encounter instance: the
// PrivateArea they entered on start and the api that hears
// the HUD emits. The area covers the entry map square and
// counts as main world: the templated raid scenes (real
// instance coords, spawned bosses) do not exist yet, and a
// fully private area would hide the not-yet-spawned boss
// and every other player without adding a scene. What the
// seam does wire is instance identity (private-area:entered,
// teleport-from-instance, object ownership), walk-out
// teardown, and the boss HUD lifecycle.
type instance202 struct {
	area  *game.PrivateArea
	attr  string
	label string
	api   *plugins.Api
}

var (
	instances202Mu sync.Mutex
	instances202   = map[*game.Player]map[string]*instance202{}
)

// hud202 emits one boss-hud:* event (interfaces/bosshud.go
// answers; current/maximum are rooms remaining / total).
func hud202(api *plugins.Api, p *game.Player, event string, current, maximum int) {
	if api == nil || p == nil {
		return
	}
	api.EmitCustomEvent("boss-hud:"+event, map[string]any{
		"player": p, "current": current, "maximum": maximum,
		"force": true,
	})
}

// enterInstance202 puts p in a fresh encounter instance and
// shows the boss HUD. Re-entering the same encounter is a
// no-op refresh; a player already inside a real private
// area (a house, a boat deck, another instance) is not
// stolen from it — the HUD still shows.
func enterInstance202(api *plugins.Api, p *game.Player, attr, label string, current, maximum int) {
	if p == nil {
		return
	}
	hud202(api, p, "show", current, maximum)
	instances202Mu.Lock()
	byAttr := instances202[p]
	if byAttr == nil {
		byAttr = map[string]*instance202{}
		instances202[p] = byAttr
	}
	if _, live := byAttr[attr]; live {
		instances202Mu.Unlock()
		return
	}
	if p.PrivateArea() != nil {
		// HUD-only registration (Phase 203): a real
		// private area already holds the player, so no
		// instance is created — but the entry is still
		// registered (area nil) so exitInstance202 can
		// hide the HUD and clear the inside flag.
		// Before, the HUD showed with nothing registered
		// and could never be hidden.
		byAttr[attr] = &instance202{attr: attr, label: label, api: api}
		instances202Mu.Unlock()
		return
	}
	loc := p.Location()
	x0, y0 := (loc.X>>6)<<6, (loc.Y>>6)<<6
	area := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(x0, x0+63, y0, y0+63, loc.Z),
	})
	area.SetCountsAsMainWorld(true)
	inst := &instance202{area: area, attr: attr, label: label, api: api}
	// Walk-out (AreaManager leave), logout and explicit exit
	// all land here: clear the inside flag, hide the HUD,
	// destroy the instance when empty. This replaces the
	// default postLeave, so it does its work too.
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		_ = logout
		area.Remove(actor)
		if actor != nil && actor.AsPlayer() == p {
			teardownInstance202(p, inst)
		}
		if len(area.GetPlayers()) == 0 {
			area.Destroy()
		}
	}
	byAttr[attr] = inst
	instances202Mu.Unlock()
	area.Enter(p)
}

// teardownInstance202 drops the registry entry, clears the
// encounter inside flag and hides the HUD. Idempotent: the
// registry delete is the once-guard.
func teardownInstance202(p *game.Player, inst *instance202) {
	instances202Mu.Lock()
	live := instances202[p][inst.attr] == inst
	if live {
		delete(instances202[p], inst.attr)
		if len(instances202[p]) == 0 {
			delete(instances202, p)
		}
	}
	instances202Mu.Unlock()
	if !live {
		return
	}
	p.SetAttribute(inst.attr+":inside", false)
	hud202(inst.api, p, "hide", 0, 0)
}

// exitInstance202 leaves the encounter instance (complete,
// command leave). Leaving runs the postLeave teardown.
func exitInstance202(p *game.Player, attr string) {
	if p == nil {
		return
	}
	instances202Mu.Lock()
	inst := instances202[p][attr]
	instances202Mu.Unlock()
	if inst == nil {
		return
	}
	if inst.area == nil {
		// HUD-only registration (see enterInstance202).
		teardownInstance202(p, inst)
		return
	}
	if inst.area.HasMember(p) {
		inst.area.Leave(p, false)
	} else {
		teardownInstance202(p, inst)
		inst.area.Destroy()
	}
}

// instanceLive202 reports whether p has a live instance
// for the encounter (tests, status lines).
func instanceLive202(p *game.Player, attr string) bool {
	instances202Mu.Lock()
	defer instances202Mu.Unlock()
	return instances202[p][attr] != nil
}

// --- EscapeCrystal --------------------------------------------------------

// escapeAnywhere202 answers escape-crystal:anywhere: a raid
// core claiming the crystal (Phase 201) is exactly where it
// works outside the Wilderness.
func escapeAnywhere202(p *game.Player) bool {
	return escapeClaimedByRaid201(p)
}

// --- LeagueMode -----------------------------------------------------------

const leagueTasksAttr202 = "league:tasks-completed"

// leagueTasks202 reads the persisted completed-task list.
func leagueTasks202(p *game.Player) []string {
	if p == nil {
		return nil
	}
	raw, _ := p.GetAttribute(leagueTasksAttr202).(string)
	if raw == "" {
		return nil
	}
	return strings.Split(raw, ",")
}

// completeLeagueTask202 records one league:complete-task
// emit, deduped. Off the league profile it records nothing,
// as upstream tasks only exist there. Returns true when the
// task newly completed. No points are invented: the task
// catalogue's tiers are a named gap, so completion is
// recorded and re-emitted for listeners.
func completeLeagueTask202(p *game.Player, id string) bool {
	if p == nil || id == "" || leagueOf201(p) == 0 {
		return false
	}
	tasks := leagueTasks202(p)
	for _, have := range tasks {
		if have == id {
			return false
		}
	}
	tasks = append(tasks, id)
	sort.Strings(tasks)
	p.SetAttribute(leagueTasksAttr202, strings.Join(tasks, ","))
	return true
}

// registerLeagueTasks202 wires league:complete-task into
// LeagueMode.
func registerLeagueTasks202(api *plugins.Api) {
	api.PersistAttribute(leagueTasksAttr202, "")
	api.OnCustomEvent("league:complete-task", func(payload any) {
		req, _ := payload.(map[string]any)
		if req == nil {
			return
		}
		p, _ := req["player"].(*game.Player)
		id, _ := req["id"].(string)
		if completeLeagueTask202(p, id) {
			api.EmitCustomEvent("league:task-complete",
				map[string]any{"player": p, "id": id})
			p.SendMessage("League task complete: " + id + ".")
		}
	})
}
