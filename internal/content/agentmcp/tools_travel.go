package agentmcp

// travel_to: the long-distance executor (Travel.AgentMcp.js).
// Each call replans from the player's current tile over the
// collision map + transports.json + live map doors, executes
// the first leg only (walk hop or one transport click), then
// replans, until arrival, a dialogue/interface needs the
// caller, a leg blocks, or the tick budget runs out. Trips
// persist per username across calls: transports that blocked
// are routed around until the goal changes or retryFailed is
// set. skipWalks raw-places along safe walk stretches instead
// of walking them (never through wilderness or area edges).

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

const (
	travelWalkStep    = 30
	travelClickRadius = 10
	travelLandingTick = 30
)

type tripState struct {
	goal   string
	failed map[string]failedTransport
}

type failedTransport struct {
	describe map[string]any
	reason   string
}

func (rt *runtime) tripFor(username, goal string, retryFailed bool) *tripState {
	rt.tripsMu.Lock()
	defer rt.tripsMu.Unlock()
	trip := rt.trips[normalizeName(username)]
	if trip == nil || trip.goal != goal || retryFailed {
		trip = &tripState{goal: goal, failed: map[string]failedTransport{}}
		rt.trips[normalizeName(username)] = trip
	}
	return trip
}

func (rt *runtime) endTrip(username string) {
	rt.tripsMu.Lock()
	delete(rt.trips, normalizeName(username))
	rt.tripsMu.Unlock()
}

func (t *tripState) markFailed(tr *Transport, reason string) {
	t.failed[tr.Key()] = failedTransport{describe: describeTransport(tr), reason: reason}
}

func (t *tripState) routedAround() []map[string]any {
	out := []map[string]any{}
	keys := make([]string, 0, len(t.failed))
	for k := range t.failed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		f := t.failed[k]
		entry := map[string]any{}
		for key, v := range f.describe {
			entry[key] = v
		}
		entry["reason"] = f.reason
		out = append(out, entry)
	}
	return out
}

type travelArgs struct {
	Player      string `json:"player"`
	X           int    `json:"x"`
	Y           int    `json:"y"`
	Z           *int   `json:"z"`
	Exact       *bool  `json:"exact"`
	Run         *bool  `json:"run"`
	BudgetTicks *int   `json:"budgetTicks"`
	RetryFailed *bool  `json:"retryFailed"`
	SkipWalks   *bool  `json:"skipWalks"`
}

func registerTravelTools(s *Server) {
	tool(s, "travel_to",
		"Travel to a tile like a player: plans over the map's collision plus the live game's doors, stairs, ladders, shortcuts, boats and other transports (requirements checked: skills, items, quests, varbits), then walks it with normal clicks, opening and climbing on the way. Returns after arriving, when a dialogue or interface needs answering (answer it with the dialogue tools, then call again), when a leg fails (blocked: what was clicked, the reason and game messages; the next call routes around it), or when the tick budget runs out (call again to continue). Never teleports, unless skipWalks is set. Main world only.",
		schemaObject(map[string]any{
			"player":      playerSchema(),
			"x":           schemaInt("Destination x", intPtr(0), intPtr(16383)),
			"y":           schemaInt("Destination y", intPtr(0), intPtr(16383)),
			"z":           schemaInt("Destination plane (default 0)", intPtr(0), intPtr(3)),
			"exact":       schemaBool("Require the exact destination tile (default false)"),
			"run":         schemaBool("Run on walk legs (default false)"),
			"budgetTicks": schemaInt("Tick budget for this call (default 100)", intPtr(10), intPtr(300)),
			"retryFailed": schemaBool("Forget transports that blocked on earlier calls (default false)"),
			"skipWalks":   schemaBool("Raw-place along safe walk stretches instead of walking them (default false)"),
		}, "player", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args travelArgs
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return rt.travelTo(args)
		})
}

type travelPlanResult struct {
	legs     []leg
	plan     *travelPlan
	needs    []map[string]any
	noRoute  bool
	fromTile Tile
}

func (rt *runtime) travelTo(args travelArgs) (any, error) {
	dest := Tile{X: args.X, Y: args.Y, Z: intOr(args.Z, 0)}
	exact := boolOr(args.Exact, false)
	run := boolOr(args.Run, false)
	budget := intOr(args.BudgetTicks, 100)
	if budget < 10 {
		budget = 10
	}
	if budget > 300 {
		budget = 300
	}
	skipWalks := boolOr(args.SkipWalks, false)
	goalKey := fmt.Sprintf("%d,%d,%d", dest.X, dest.Y, dest.Z)
	trip := rt.tripFor(args.Player, goalKey, boolOr(args.RetryFailed, false))
	deadline := rt.cycle() + int64(budget)
	reach := 1
	if exact {
		reach = 0
	}

	// Pre-loop: refuse private areas; wait out a boat ride.
	riding, err := valueOnTick(func() (bool, error) {
		p, err := rt.findPlayer(args.Player)
		if err != nil {
			return false, err
		}
		if p.PrivateArea() != nil && !p.PrivateArea().CountsAsMainWorld() {
			// Aboard a boat counts as riding; other instances refuse.
			bm := rt.seams.World.BoatManager()
			if bm == nil || bm.GetBoatAboard(&p.Mobile) == nil {
				return false, fmt.Errorf("travel_to plans main-world routes; leave the instance first.")
			}
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	if riding {
		waited := 0
		for waited < travelLandingTick && rt.cycle() < deadline {
			sleepTicks(rt.cycle, 1)
			waited++
			still, err := valueOnTick(func() (bool, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return false, err
				}
				return p.PrivateArea() != nil, nil
			})
			if err != nil {
				return nil, err
			}
			if !still {
				break
			}
		}
		still, err := valueOnTick(func() (bool, error) {
			p, err := rt.findPlayer(args.Player)
			if err != nil {
				return false, err
			}
			return p.PrivateArea() != nil, nil
		})
		if err != nil {
			return nil, err
		}
		if still {
			return rt.travelReport(args.Player, "in-progress", 0, 0, nil, trip, map[string]any{
				"reason": "still riding; call again",
			})
		}
	}

	walkedTiles := 0
	skippedTiles := 0
	var legs []map[string]any
	taken := map[string]bool{}
	stuckTile := Tile{}
	stuckCount := 0

	for {
		// Arrival check + plan, on the tick.
		planRes, err := valueOnTick(func() (travelPlanResult, error) {
			p, err := rt.findPlayer(args.Player)
			if err != nil {
				return travelPlanResult{}, err
			}
			if p.PrivateArea() != nil && !p.PrivateArea().CountsAsMainWorld() {
				return travelPlanResult{}, fmt.Errorf("travel_to plans main-world routes; leave the instance first.")
			}
			from := tileOf(p.Location())
			if from.Z == dest.Z && from.Chebyshev(dest) <= reach {
				return travelPlanResult{fromTile: from}, nil
			}
			return rt.planTravelFor(p, from, dest, trip, reach), nil
		})
		if err != nil {
			return nil, err
		}
		from := planRes.fromTile
		if from.Z == dest.Z && from.Chebyshev(dest) <= reach {
			rt.endTrip(args.Player)
			return rt.travelReport(args.Player, "arrived", walkedTiles, skippedTiles, legs, trip, nil)
		}
		if planRes.noRoute {
			return rt.travelReport(args.Player, "no-route", walkedTiles, skippedTiles, legs, trip, nil)
		}
		if planRes.needs != nil {
			return rt.travelReport(args.Player, "needs-requirements", walkedTiles, skippedTiles, legs, trip, map[string]any{
				"needs": planRes.needs,
				"next":  nextPreview(planRes.legs),
			})
		}
		if len(planRes.legs) == 0 {
			return rt.travelReport(args.Player, "no-route", walkedTiles, skippedTiles, legs, trip, nil)
		}
		if rt.cycle() >= deadline {
			return rt.travelReport(args.Player, "in-progress", walkedTiles, skippedTiles, legs, trip, map[string]any{
				"next": nextPreview(planRes.legs),
			})
		}

		first := planRes.legs[0]
		if first.Kind == "walk" {
			outcome, walked, skipped, legEntries, err := rt.executeWalkLeg(args.Player, first, run, skipWalks, deadline)
			if err != nil {
				return nil, err
			}
			walkedTiles += walked
			skippedTiles += skipped
			legs = append(legs, legEntries...)
			switch outcome.result {
			case "dialogue", "interface":
				return rt.travelReport(args.Player, outcome.result, walkedTiles, skippedTiles, legs, trip, map[string]any{
					"next": nextPreview(planRes.legs),
				})
			case "budget":
				return rt.travelReport(args.Player, "in-progress", walkedTiles, skippedTiles, legs, trip, map[string]any{
					"next": nextPreview(planRes.legs),
				})
			case "stuck":
				here, err := rt.playerTile(args.Player)
				if err != nil {
					return nil, err
				}
				if here == stuckTile {
					stuckCount++
				} else {
					stuckTile = here
					stuckCount = 1
				}
				if stuckCount >= 2 {
					target := first.Tiles[len(first.Tiles)-1]
					return rt.travelReport(args.Player, "blocked", walkedTiles, skippedTiles, legs, trip, map[string]any{
						"reason": fmt.Sprintf("walk to %d,%d,%d stopped at %d,%d,%d",
							target.X, target.Y, target.Z, here.X, here.Y, here.Z),
					})
				}
				// One stuck: replan and retry (the replan routes
				// around the obstruction when it can).
			}
			continue
		}

		// Transport leg.
		tr := first.Transport
		if taken[tr.Key()] {
			reason := fmt.Sprintf("%s was taken but the route still starts with it", tr.Menu)
			trip.markFailed(tr, reason)
			entry := describeTransport(tr)
			entry["result"] = "blocked"
			entry["reason"] = reason
			legs = append(legs, entry)
			return rt.travelReport(args.Player, "blocked", walkedTiles, skippedTiles, legs, trip, map[string]any{
				"reason": reason, "transport": describeTransport(tr),
			})
		}
		outcome, entry, err := rt.executeTransportLeg(args.Player, tr, first.Arrive, deadline)
		if err != nil {
			return nil, err
		}
		legs = append(legs, entry)
		switch outcome {
		case "arrived":
			taken[tr.Key()] = true
		case "dialogue", "interface":
			return rt.travelReport(args.Player, outcome, walkedTiles, skippedTiles, legs, trip, map[string]any{
				"next": nextPreview(planRes.legs),
			})
		case "budget":
			return rt.travelReport(args.Player, "in-progress", walkedTiles, skippedTiles, legs, trip, map[string]any{
				"next": nextPreview(planRes.legs),
			})
		default: // blocked
			reason, _ := entry["reason"].(string)
			trip.markFailed(tr, reason)
			return rt.travelReport(args.Player, "blocked", walkedTiles, skippedTiles, legs, trip, map[string]any{
				"reason": reason, "transport": describeTransport(tr),
			})
		}
	}
}

// planTravelFor runs the A* with requirements; on failure it
// replans ignoring requirements to distinguish no-route from
// needs-requirements. Tick only.
func (rt *runtime) planTravelFor(p *game.Player, from, dest Tile, trip *tripState, reach int) travelPlanResult {
	doorAt := rt.doorAtFor(p)
	var transportsAt func(Tile) []*Transport
	if rt.seams.Transports != nil {
		transportsAt = rt.seams.Transports.At
	} else {
		transportsAt = func(Tile) []*Transport { return nil }
	}
	state := playerReqState{r: rt, p: p}
	unmetCache := map[string][]string{}
	usable := func(tr *Transport) bool {
		if _, failed := trip.failed[tr.Key()]; failed {
			return false
		}
		if tr.MapDoor {
			return true
		}
		if rt.seams.Transports == nil {
			return false
		}
		if reasons, ok := unmetCache[tr.Key()]; ok {
			return len(reasons) == 0
		}
		reasons := rt.seams.Transports.unmetRequirements(tr, state)
		unmetCache[tr.Key()] = reasons
		return len(reasons) == 0
	}
	plan := planTravel(from, dest, rt.clipAt, transportsAt, doorAt, usable, reach)
	if plan != nil {
		return travelPlanResult{legs: toLegs(plan.Steps), plan: plan, fromTile: from}
	}
	ignoreReqs := func(tr *Transport) bool {
		if _, failed := trip.failed[tr.Key()]; failed {
			return false
		}
		return true
	}
	plan = planTravel(from, dest, rt.clipAt, transportsAt, doorAt, ignoreReqs, reach)
	if plan == nil {
		return travelPlanResult{noRoute: true, fromTile: from}
	}
	legs := toLegs(plan.Steps)
	var needs []map[string]any
	for _, l := range legs {
		if l.Kind != "transport" || l.Transport.MapDoor {
			continue
		}
		reasons := unmetCache[l.Transport.Key()]
		if reasons == nil && rt.seams.Transports != nil {
			reasons = rt.seams.Transports.unmetRequirements(l.Transport, state)
		}
		if len(reasons) > 0 {
			entry := describeTransport(l.Transport)
			entry["unmet"] = reasons
			needs = append(needs, entry)
		}
	}
	if needs == nil {
		needs = []map[string]any{}
	}
	return travelPlanResult{legs: legs, plan: plan, needs: needs, fromTile: from}
}

func nextPreview(legs []leg) []map[string]any {
	out := []map[string]any{}
	for i, l := range legs {
		if i >= 5 {
			break
		}
		if l.Kind == "walk" {
			out = append(out, map[string]any{
				"walk": len(l.Tiles) - 1,
				"to":   l.Tiles[len(l.Tiles)-1],
			})
		} else {
			out = append(out, map[string]any{"transport": describeTransport(l.Transport)})
		}
	}
	return out
}

func (rt *runtime) playerTile(username string) (Tile, error) {
	return valueOnTick(func() (Tile, error) {
		p, err := rt.findPlayer(username)
		if err != nil {
			return Tile{}, err
		}
		return tileOf(p.Location()), nil
	})
}

type walkOutcome struct{ result string }

// executeWalkLeg walks one planned walk leg in 30-tile hops
// (or raw-places safe stretches under skipWalks).
func (rt *runtime) executeWalkLeg(username string, l leg, run, skipWalks bool, deadline int64) (walkOutcome, int, int, []map[string]any, error) {
	tiles := l.Tiles
	walked := 0
	skipped := 0
	var entries []map[string]any
	if skipWalks {
		steps, err := valueOnTick(func() ([]skipStep, error) {
			p, err := rt.findPlayer(username)
			if err != nil {
				return nil, err
			}
			_ = p
			areaAt := func(t Tile) string {
				if rt.seams.World.Areas() == nil {
					return ""
				}
				if a := rt.seams.World.Areas().Get(locOf(t)); a != nil {
					return a.GetName()
				}
				return ""
			}
			unsafe := func(t Tile) bool {
				if rt.seams.World.Areas() == nil {
					return false
				}
				w := rt.seams.World.Areas().Wilderness()
				return w != nil && w.IsInLocation(locOf(t))
			}
			return skipPlan(tiles, areaAt, unsafe), nil
		})
		if err != nil {
			return walkOutcome{}, 0, 0, nil, err
		}
		for _, step := range steps {
			if rt.cycle() >= deadline {
				return walkOutcome{"budget"}, walked, skipped, entries, nil
			}
			if step.Skip {
				from, err := rt.playerTile(username)
				if err != nil {
					return walkOutcome{}, walked, skipped, entries, err
				}
				target := tiles[step.Index]
				err = rt.onTickErr(func() error {
					p, err := rt.findPlayer(username)
					if err != nil {
						return err
					}
					p.SetLocation(locOf(target))
					return nil
				})
				if err != nil {
					return walkOutcome{}, walked, skipped, entries, err
				}
				skipped += from.Chebyshev(target)
				entries = append(entries, map[string]any{
					"skipped": from.Chebyshev(target), "from": from, "to": target,
				})
				sleepTicks(rt.cycle, 1)
				continue
			}
			// Walk step: fall through to the hop walker bounded
			// by this index.
			outcome, w, err := rt.walkHops(username, tiles, step.Index, run, deadline)
			walked += w
			if err != nil {
				return walkOutcome{}, walked, skipped, entries, err
			}
			if outcome.result != "arrived" {
				return outcome, walked, skipped, entries, nil
			}
		}
		return walkOutcome{"arrived"}, walked, skipped, entries, nil
	}
	outcome, w, err := rt.walkHops(username, tiles, len(tiles)-1, run, deadline)
	return outcome, w, 0, entries, err
}

// walkHops clicks toward tiles[endIndex] in hops of up to 30
// path tiles, re-clicking on timeout, until arrival, an open
// dialogue/interface, stuck, or the deadline.
func (rt *runtime) walkHops(username string, tiles []Tile, endIndex int, run bool, deadline int64) (walkOutcome, int, error) {
	walked := 0
	for {
		here, err := rt.playerTile(username)
		if err != nil {
			return walkOutcome{}, walked, err
		}
		end := tiles[endIndex]
		if here.Z == end.Z && here.Chebyshev(end) <= 1 {
			return walkOutcome{"arrived"}, walked, nil
		}
		if rt.cycle() >= deadline {
			return walkOutcome{"budget"}, walked, nil
		}
		// Nearest path tile (ties to the later index), then +30.
		nearestIdx := 0
		nearestDist := -1
		for i, t := range tiles {
			d := here.Chebyshev(t)
			if nearestDist < 0 || d <= nearestDist {
				nearestDist = d
				nearestIdx = i
			}
		}
		targetIdx := nearestIdx + travelWalkStep
		if targetIdx > endIndex {
			targetIdx = endIndex
		}
		target := tiles[targetIdx]
		err = rt.onTickErr(func() error {
			p, err := rt.findPlayer(username)
			if err != nil {
				return err
			}
			return rt.sendPackets(p, []protocol.Packet{buildMovePacket(target.X, target.Y, run, 0)})
		})
		if err != nil {
			return walkOutcome{}, walked, err
		}
		remaining := int(deadline - rt.cycle())
		wait := 40
		if remaining < wait {
			wait = remaining
		}
		if wait < 1 {
			wait = 1
		}
		settled, err := rt.settle(username, wait, &target)
		if err != nil {
			return walkOutcome{}, walked, err
		}
		result, _ := settled["result"].(string)
		now, err := rt.playerTile(username)
		if err != nil {
			return walkOutcome{}, walked, err
		}
		switch result {
		case "arrived":
			walked += here.Chebyshev(target)
			if targetIdx >= endIndex {
				return walkOutcome{"arrived"}, walked, nil
			}
		case "dialogue", "interface":
			return walkOutcome{result}, walked, nil
		case "timeout":
			if rt.cycle() >= deadline {
				return walkOutcome{"budget"}, walked, nil
			}
			// Re-click (loop).
		case "stuck", "idle":
			if now == here {
				return walkOutcome{"stuck"}, walked, nil
			}
			walked += here.Chebyshev(now)
		}
	}
}

type clickTarget struct {
	kind   string // "npc" | "object"
	name   string
	id     int
	option string
	x, y   int
	note   string
	pkt    protocol.Packet
	echo   map[string]any
}

// resolveClick finds the live click for a transport (TS
// resolveClick): exact tile+id objects (map doors), objects by
// id/displayId, NPCs by id, objects by name, NPCs by name —
// each group ordered by distance to the transport origin.
func (rt *runtime) resolveClick(p *game.Player, tr *Transport) (*clickTarget, error) {
	nb := rt.nearby(p, travelClickRadius)
	here := tileOf(p.Location())
	within := func(x, y int) bool {
		return Tile{X: x, Y: y}.Chebyshev(here) <= travelClickRadius
	}
	sortByFrom := func(objs []*nearbyObj) {
		sort.SliceStable(objs, func(i, j int) bool {
			return Tile{X: objs[i].X, Y: objs[i].Y}.Chebyshev(tr.From) < Tile{X: objs[j].X, Y: objs[j].Y}.Chebyshev(tr.From)
		})
	}
	sortNPCsByFrom := func(npcs []*nearbyNPC) {
		sort.SliceStable(npcs, func(i, j int) bool {
			return Tile{X: npcs[i].X, Y: npcs[i].Y}.Chebyshev(tr.From) < Tile{X: npcs[j].X, Y: npcs[j].Y}.Chebyshev(tr.From)
		})
	}
	menuName := func(name string) bool {
		return strings.HasSuffix(strings.ToLower(tr.Menu), " "+strings.ToLower(name))
	}
	pickOption := func(options []string, isNPC bool) string {
		for _, o := range options {
			if strings.EqualFold(o+" "+optionNameOf(tr.Menu, o), tr.Menu) {
				return o
			}
		}
		// Exact "<option> <name>" == menu.
		for _, o := range options {
			if strings.HasPrefix(strings.ToLower(tr.Menu), strings.ToLower(o)+" ") {
				return o
			}
		}
		// Longest option prefixing the menu.
		best := ""
		for _, o := range options {
			if strings.HasPrefix(strings.ToLower(tr.Menu), strings.ToLower(o)) && len(o) > len(best) {
				best = o
			}
		}
		if best != "" {
			return best
		}
		if isNPC {
			for _, o := range options {
				switch strings.ToLower(o) {
				case "travel", "pay-fare", "take-boat", "board", "sail":
					return o
				}
			}
		}
		return ""
	}

	type group struct {
		objs []*nearbyObj
		npcs []*nearbyNPC
		note string
	}
	var groups []group
	// 1. Objects at the exact tile+id (map doors).
	var exactObjs []*nearbyObj
	for _, o := range nb.Objects {
		if o.X == tr.ObjectTile.X && o.Y == tr.ObjectTile.Y && o.ID == tr.ID && tr.MapDoor {
			exactObjs = append(exactObjs, o)
		}
	}
	if len(exactObjs) > 0 {
		groups = append(groups, group{objs: exactObjs})
	}
	// 2. Objects by id/displayId.
	var byID []*nearbyObj
	for _, o := range nb.Objects {
		if (o.ID == tr.ID || o.DisplayID == tr.ID) && within(o.X, o.Y) {
			byID = append(byID, o)
		}
	}
	sortByFrom(byID)
	if len(byID) > 0 {
		groups = append(groups, group{objs: byID})
	}
	// 3. NPCs by id.
	var npcByID []*nearbyNPC
	for _, n := range nb.NPCs {
		if n.ID == tr.ID && within(n.X, n.Y) {
			npcByID = append(npcByID, n)
		}
	}
	sortNPCsByFrom(npcByID)
	if len(npcByID) > 0 {
		groups = append(groups, group{npcs: npcByID})
	}
	// 4. Objects by name.
	var objByName []*nearbyObj
	for _, o := range nb.Objects {
		if menuName(o.Name) && within(o.X, o.Y) {
			objByName = append(objByName, o)
		}
	}
	sortByFrom(objByName)
	if len(objByName) > 0 {
		groups = append(groups, group{objs: objByName, note: "found by name"})
	}
	// 5. NPCs by name.
	var npcByName []*nearbyNPC
	for _, n := range nb.NPCs {
		if menuName(n.Name) && within(n.X, n.Y) {
			npcByName = append(npcByName, n)
		}
	}
	sortNPCsByFrom(npcByName)
	if len(npcByName) > 0 {
		groups = append(groups, group{npcs: npcByName, note: "found by name"})
	}

	if len(groups) == 0 {
		return nil, fmt.Errorf("no %q (id %d) within 10 tiles", tr.Menu, tr.ID)
	}
	for _, g := range groups {
		for _, o := range g.objs {
			opt := pickOption(o.Options, false)
			if opt == "" {
				continue
			}
			ct := &clickTarget{
				kind: "object", name: o.Name, id: o.ID, option: opt, x: o.X, y: o.Y,
				pkt: buildObjectOptionPacket(o.ID, o.X, o.Y, opt, 0),
			}
			if g.note != "" {
				ct.note = fmt.Sprintf("found by name; the live data's id is %d", o.ID)
			}
			if !strings.EqualFold(opt+" "+o.Name, tr.Menu) {
				ct.note = joinNote(ct.note, fmt.Sprintf("the live game's menu entry is %q", opt+" "+o.Name))
			}
			return ct, nil
		}
		for _, n := range g.npcs {
			opt := pickOption(n.Options, true)
			if opt == "" {
				continue
			}
			pkt, _, err := rt.npcClick(n, opt)
			if err != nil {
				continue
			}
			ct := &clickTarget{
				kind: "npc", name: n.Name, id: n.ID, option: opt, x: n.X, y: n.Y, pkt: pkt,
			}
			if g.note != "" {
				ct.note = fmt.Sprintf("found by name; the live data's id is %d", n.ID)
			}
			if !strings.EqualFold(opt+" "+n.Name, tr.Menu) {
				ct.note = joinNote(ct.note, fmt.Sprintf("the live game's menu entry is %q", opt+" "+n.Name))
			}
			return ct, nil
		}
	}
	// Found candidates but none had a usable option.
	first := groups[0]
	if len(first.objs) > 0 {
		o := first.objs[0]
		return nil, fmt.Errorf("%s (id %d) has no option for %q; options: %s", o.Name, o.ID, tr.Menu, strings.Join(o.Options, ", "))
	}
	n := first.npcs[0]
	return nil, fmt.Errorf("%s (id %d) has no option for %q; options: %s", n.Name, n.ID, tr.Menu, strings.Join(n.Options, ", "))
}

func optionNameOf(menu, option string) string {
	if len(menu) > len(option) {
		return strings.TrimSpace(menu[len(option):])
	}
	return ""
}

func joinNote(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

// executeTransportLeg clicks one transport and rides it out
// (TS ride): patience max(4, ticks+4), hard limit ticks*2+30.
func (rt *runtime) executeTransportLeg(username string, tr *Transport, arrive Tile, deadline int64) (string, map[string]any, error) {
	entry := describeTransport(tr)
	var ct *clickTarget
	err := rt.onTickErr(func() error {
		p, err := rt.findPlayer(username)
		if err != nil {
			return err
		}
		c, err := rt.resolveClick(p, tr)
		if err != nil {
			entry["result"] = "blocked"
			entry["reason"] = err.Error()
			return err
		}
		ct = c
		return rt.sendPackets(p, []protocol.Packet{c.pkt})
	})
	if err != nil {
		if ct == nil {
			return "blocked", entry, nil
		}
		return "", entry, err
	}
	clicked := map[string]any{
		"kind": ct.kind, "name": ct.name, "id": ct.id, "option": ct.option, "x": ct.x, "y": ct.y,
	}
	if ct.note != "" {
		clicked["note"] = ct.note
	}
	entry["clicked"] = clicked

	ticks := tr.Ticks
	if ticks < 0 {
		ticks = 0
	}
	patience := ticks + 4
	if patience < 4 {
		patience = 4
	}
	hardLimit := ticks*2 + 30
	span := tr.From.Chebyshev(tr.To)
	reach := 2
	if span <= 2 && tr.From.Z == tr.To.Z {
		reach = 0
	}
	from := tr.From
	idle := 0
	var prev Tile
	havePrev := false
	for waited := 1; waited <= hardLimit; waited++ {
		if rt.cycle() >= deadline {
			entry["result"] = "budget"
			return "budget", entry, nil
		}
		sleepTicks(rt.cycle, 1)
		snap, err := valueOnTick(func() (settleSnap, error) {
			p, err := rt.findPlayer(username)
			if err != nil {
				return settleSnap{}, err
			}
			return settleSnap{
				pos:     tileOf(p.Location()),
				waiting: rt.waitingOn(p),
				busy:    rt.activity(p),
			}, nil
		})
		if err != nil {
			return "", entry, err
		}
		here := snap.pos
		private := false
		_ = rt.onTickErr(func() error {
			p, err := rt.findPlayer(username)
			if err != nil {
				return err
			}
			private = p.PrivateArea() != nil && !p.PrivateArea().CountsAsMainWorld()
			return nil
		})
		if here.Z == arrive.Z && here.Chebyshev(arrive) <= reach && !private {
			entry["result"] = "arrived"
			return "arrived", entry, nil
		}
		if snap.waiting == "dialogue" {
			entry["result"] = "dialogue"
			return "dialogue", entry, nil
		}
		moved := havePrev && here != prev
		if moved || len(snap.busy) > 0 {
			idle = 0
		} else {
			idle++
		}
		prev = here
		havePrev = true
		if idle >= patience {
			// Stopped: interface, door step-through, landed
			// elsewhere, or nothing happened.
			if snap.waiting == "interface" {
				entry["result"] = "interface"
				return "interface", entry, nil
			}
			if here == from && here.Z == arrive.Z && here.Chebyshev(arrive) <= 1 {
				// Door step-through: walk onto the far tile.
				_ = rt.onTickErr(func() error {
					p, err := rt.findPlayer(username)
					if err != nil {
						return err
					}
					return rt.sendPackets(p, []protocol.Packet{buildMovePacket(arrive.X, arrive.Y, false, 0)})
				})
				settled, err := rt.settle(username, 5, &arrive)
				if err != nil {
					return "", entry, err
				}
				if settled["result"] == "arrived" {
					entry["result"] = "arrived"
					return "arrived", entry, nil
				}
				if r, _ := settled["result"].(string); r == "dialogue" || r == "interface" {
					entry["result"] = r
					return r, entry, nil
				}
			}
			if here.Z != from.Z || here.Chebyshev(from) > 2 {
				entry["result"] = "arrived"
				entry["landed"] = here
				entry["note"] = fmt.Sprintf("landed at %d,%d,%d; the live data has %d,%d,%d",
					here.X, here.Y, here.Z, arrive.X, arrive.Y, arrive.Z)
				return "arrived", entry, nil
			}
			reason := fmt.Sprintf("nothing happened after %q on %s", ct.option, ct.name)
			entry["result"] = "blocked"
			entry["reason"] = reason
			return "blocked", entry, nil
		}
	}
	entry["result"] = "blocked"
	entry["reason"] = fmt.Sprintf("nothing happened after %q on %s", ct.option, ct.name)
	return "blocked", entry, nil
}

// travelReport builds the TS travel report shape.
func (rt *runtime) travelReport(username, result string, walked, skipped int, legs []map[string]any, trip *tripState, extra map[string]any) (map[string]any, error) {
	return valueOnTick(func() (map[string]any, error) {
		p, err := rt.findPlayer(username)
		if err != nil {
			return nil, err
		}
		loc := p.Location()
		if legs == nil {
			legs = []map[string]any{}
		}
		out := map[string]any{
			"result":      result,
			"x":           loc.X,
			"y":           loc.Y,
			"z":           loc.Z,
			"area":        rt.areaMap(p),
			"walkedTiles": walked,
			"legs":        legs,
			"messages":    rt.takeMessages(p),
			"client":      rt.drainClient(p),
		}
		if skipped > 0 {
			out["skippedTiles"] = skipped
		}
		if trip != nil && len(trip.failed) > 0 {
			out["routedAround"] = trip.routedAround()
		}
		for k, v := range extra {
			out[k] = v
		}
		return out, nil
	})
}
