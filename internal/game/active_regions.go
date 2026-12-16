package game

import (
	"fmt"
	"sort"
	"time"
)

// NPC region gating: the port of ActiveRegionIndex.ts and the
// World.ts active-region machinery (npcRegionOccupants,
// refreshActiveRegions, collectActiveNpcsForUpdate,
// processNpcMechanics' input set). Upstream gates NPC mechanics
// on PROCESS_NPCS_BY_ACTIVE_REGIONS (GameConstants.ts:18, true):
// only NPCs in regions near an included player take a turn, plus
// the carryover/combat-active exceptions that finish mechanics
// begun while active. Go had no index: every registered NPC
// processed, reset, and filed into sync buckets every tick.
//
// A region here is the 64x64-tile map square (x>>6, y>>6) —
// World.ts getRegionKey `${z}:${x>>6}:${y>>6}` — NOT
// Location.RegionX (the x>>3-6 rebuild quantity).
//
// Everything in this file is tick-goroutine-only, like the
// visibility buckets: registration callbacks run from the queue
// drains (and direct list Adds in tests), refresh/collect run in
// tick phases or movement steps on the tick goroutine.

// mapSquareKey is one 64x64 map square on one plane. TS keys it as
// the string `z:regionX:regionY`; the struct is the same key
// without the string allocation, and String() reproduces the TS
// form for snapshot payloads.
type mapSquareKey struct {
	z, regionX, regionY int
}

func mapSquareKeyFor(x, y, z int) mapSquareKey {
	return mapSquareKey{z: z, regionX: x >> 6, regionY: y >> 6}
}

func (k mapSquareKey) String() string {
	return fmt.Sprintf("%d:%d:%d", k.z, k.regionX, k.regionY)
}

// ActiveRegionInfo is one active region in a snapshot
// (ActiveRegionIndex.ts ActiveRegionInfo).
type ActiveRegionInfo struct {
	Key            string
	RegionX        int
	RegionY        int
	Z              int
	LastActiveAtMs int64
}

// ActiveRegionSnapshot mirrors ActiveRegionIndex.ts
// ActiveRegionSnapshot: the process cycle and wall time of the
// last update, the radius, and the sorted active regions.
type ActiveRegionSnapshot struct {
	ProcessCycle int64
	UpdatedAtMs  int64
	Radius       int
	Regions      []ActiveRegionInfo
	RegionKeys   []string
}

// activeRegionHistoryRetentionMs is HISTORY_RETENTION_MS
// (ActiveRegionIndex.ts:15): last-active history is kept 15
// minutes past a region going inactive.
const activeRegionHistoryRetentionMs = 15 * 60 * 1000

// ActiveRegionIndex ports ActiveRegionIndex.ts: the set of
// regions currently kept awake by included players, plus the
// last-active history.
type ActiveRegionIndex struct {
	radius            int
	lastActiveAtByKey map[mapSquareKey]int64
	currentRegionKeys map[mapSquareKey]struct{}
	processCycle      int64
	updatedAtMs       int64
}

// NewActiveRegionIndex returns an index marking a
// (2*radius+1)^2 block of regions around each included player.
// World constructs it with radius 1 (World.ts:65).
func NewActiveRegionIndex(radius int) *ActiveRegionIndex {
	if radius < 0 {
		radius = 0
	}
	return &ActiveRegionIndex{
		radius:            radius,
		lastActiveAtByKey: make(map[mapSquareKey]int64),
		currentRegionKeys: make(map[mapSquareKey]struct{}),
	}
}

func (a *ActiveRegionIndex) pruneHistory(nowMs int64) {
	cutoff := nowMs - activeRegionHistoryRetentionMs
	for key, lastActiveAtMs := range a.lastActiveAtByKey {
		if _, current := a.currentRegionKeys[key]; current {
			continue
		}
		if lastActiveAtMs < cutoff {
			delete(a.lastActiveAtByKey, key)
		}
	}
}

// Update recomputes the active set from players
// (ActiveRegionIndex.ts update). alsoAt gives a second place a
// player keeps awake — the main-world tile under a player on a
// boat deck — and is consulted only when it falls in a different
// region than the player's own tile. allPlanes marks all four
// planes (CrossFloor policy; no policy is registered in Go, so
// World passes false).
func (a *ActiveRegionIndex) Update(players []*Player, includePlayer func(*Player) bool, processCycle, nowMs int64, alsoAt func(*Player) (Location, bool), allPlanes bool) ActiveRegionSnapshot {
	nextKeys := make(map[mapSquareKey]struct{})
	mark := func(loc Location) {
		baseRegionX := loc.X >> 6
		baseRegionY := loc.Y >> 6
		planes := []int{loc.Z}
		if allPlanes && loc.Z >= 0 && loc.Z < 4 {
			planes = []int{0, 1, 2, 3}
		}
		for _, z := range planes {
			for dx := -a.radius; dx <= a.radius; dx++ {
				for dy := -a.radius; dy <= a.radius; dy++ {
					key := mapSquareKey{z: z, regionX: baseRegionX + dx, regionY: baseRegionY + dy}
					nextKeys[key] = struct{}{}
					a.lastActiveAtByKey[key] = nowMs
				}
			}
		}
	}
	for _, player := range players {
		if player == nil || !includePlayer(player) {
			continue
		}
		loc := player.Location()
		mark(loc)
		if alsoAt != nil {
			if other, ok := alsoAt(player); ok &&
				(other.X>>6 != loc.X>>6 || other.Y>>6 != loc.Y>>6 || other.Z != loc.Z) {
				mark(other)
			}
		}
	}
	a.currentRegionKeys = nextKeys
	a.processCycle = processCycle
	a.updatedAtMs = nowMs
	a.pruneHistory(nowMs)
	return a.Snapshot()
}

// IsMapSquareActive reports whether key is in the current set.
func (a *ActiveRegionIndex) IsMapSquareActive(key mapSquareKey) bool {
	_, ok := a.currentRegionKeys[key]
	return ok
}

// IsLocationActive reports whether the region containing the
// tile is active (ActiveRegionIndex.ts isLocationActive).
func (a *ActiveRegionIndex) IsLocationActive(x, y, z int) bool {
	return a.IsMapSquareActive(mapSquareKeyFor(x, y, z))
}

// LastActiveAtForLocation returns when the tile's region was
// last active, or 0 when it never was (TS null).
func (a *ActiveRegionIndex) LastActiveAtForLocation(x, y, z int) int64 {
	return a.lastActiveAtByKey[mapSquareKeyFor(x, y, z)]
}

// ActiveRegionKeys returns a copy of the current key set.
func (a *ActiveRegionIndex) ActiveRegionKeys() map[mapSquareKey]struct{} {
	out := make(map[mapSquareKey]struct{}, len(a.currentRegionKeys))
	for key := range a.currentRegionKeys {
		out[key] = struct{}{}
	}
	return out
}

// Snapshot returns the current snapshot, regions sorted by
// (z, regionX, regionY) as TS sorts them.
func (a *ActiveRegionIndex) Snapshot() ActiveRegionSnapshot {
	regions := make([]ActiveRegionInfo, 0, len(a.currentRegionKeys))
	for key := range a.currentRegionKeys {
		last := a.lastActiveAtByKey[key]
		if last == 0 {
			last = a.updatedAtMs
		}
		regions = append(regions, ActiveRegionInfo{
			Key:            key.String(),
			Z:              key.z,
			RegionX:        key.regionX,
			RegionY:        key.regionY,
			LastActiveAtMs: last,
		})
	}
	sort.Slice(regions, func(i, j int) bool {
		if regions[i].Z != regions[j].Z {
			return regions[i].Z < regions[j].Z
		}
		if regions[i].RegionX != regions[j].RegionX {
			return regions[i].RegionX < regions[j].RegionX
		}
		return regions[i].RegionY < regions[j].RegionY
	})
	keys := make([]string, len(regions))
	for i, region := range regions {
		keys[i] = region.Key
	}
	return ActiveRegionSnapshot{
		ProcessCycle: a.processCycle,
		UpdatedAtMs:  a.updatedAtMs,
		Radius:       a.radius,
		Regions:      regions,
		RegionKeys:   keys,
	}
}

// --- World integration ---

// ensureRegionGating lazily constructs the gating state so a
// zero World (tests) behaves like a NewWorld one.
func (w *World) ensureRegionGating() {
	if w.activeRegions == nil {
		w.activeRegions = NewActiveRegionIndex(1)
	}
	if w.npcRegionOccupants == nil {
		w.npcRegionOccupants = make(map[mapSquareKey]map[*NPC]struct{})
	}
	if w.combatActiveNPCs == nil {
		w.combatActiveNPCs = make(map[*NPC]struct{})
	}
	if w.npcsAddedSinceLastCollection == nil {
		w.npcsAddedSinceLastCollection = make(map[*NPC]struct{})
	}
}

// IsLocationActive reports whether loc's region is currently
// active (World.isLocationActive, World.ts:258-260).
func (w *World) IsLocationActive(loc Location) bool {
	w.ensureRegionGating()
	return w.activeRegions.IsLocationActive(loc.X, loc.Y, loc.Z)
}

// ActiveRegionSnapshot returns the index snapshot
// (World.getActiveRegionSnapshot, World.ts:254-256).
func (w *World) ActiveRegionSnapshot() ActiveRegionSnapshot {
	w.ensureRegionGating()
	return w.activeRegions.Snapshot()
}

// ActiveNPCsForUpdate returns the region-collected NPC set from
// the last collection (World.getActiveNpcsForUpdate,
// World.ts:246-248). The slice is the world's own; callers must
// not mutate it.
func (w *World) ActiveNPCsForUpdate() []*NPC {
	return w.activeNPCsForUpdate
}

// MarkNPCCombatActive adds or removes an NPC from the
// combat-active exception set (World.markNpcCombatActive,
// World.ts:250-252).
func (w *World) MarkNPCCombatActive(n *NPC, active bool) {
	if n == nil {
		return
	}
	w.ensureRegionGating()
	if active {
		w.combatActiveNPCs[n] = struct{}{}
	} else {
		delete(w.combatActiveNPCs, n)
	}
}

func (w *World) addNPCToRegionOccupants(n *NPC, loc Location) {
	key := mapSquareKeyFor(loc.X, loc.Y, loc.Z)
	bucket := w.npcRegionOccupants[key]
	if bucket == nil {
		bucket = make(map[*NPC]struct{})
		w.npcRegionOccupants[key] = bucket
	}
	bucket[n] = struct{}{}
}

func (w *World) removeNPCFromRegionOccupants(n *NPC, loc Location) {
	key := mapSquareKeyFor(loc.X, loc.Y, loc.Z)
	bucket := w.npcRegionOccupants[key]
	if bucket == nil {
		return
	}
	delete(bucket, n)
	if len(bucket) == 0 {
		delete(w.npcRegionOccupants, key)
	}
}

// registerNPCPosition files a newly registered NPC in its
// region bucket (World.registerNpcPosition, World.ts:417-421).
// The tile-occupant half is a separate NOT STARTED system. It
// also installs the world's per-NPC hooks (movement bucket
// moves, combat-active marking, coordinator wander gate) — the
// Go form of TS's static World reachability from Mobile/Combat/
// MovementQueue.
func (w *World) registerNPCPosition(n *NPC) {
	w.ensureRegionGating()
	w.addNPCToRegionOccupants(n, n.Location())
	w.npcsAddedSinceLastCollection[n] = struct{}{}
	n.onMoved = func(prev, next Location) { w.onNPCMoved(n, prev, next) }
	n.markCombatActive = func(active bool) { w.MarkNPCCombatActive(n, active) }
	if coordinator := n.MovementCoordinator(); coordinator != nil {
		coordinator.locationActive = w.IsLocationActive
	}
}

// unregisterNPCPosition removes a departing NPC from its region
// bucket (World.unregisterNpcPosition, World.ts:423-427).
func (w *World) unregisterNPCPosition(n *NPC) {
	w.ensureRegionGating()
	w.removeNPCFromRegionOccupants(n, n.Location())
	delete(w.npcsAddedSinceLastCollection, n)
	delete(w.combatActiveNPCs, n)
}

// onNPCMoved moves an NPC between region buckets when it crosses
// a map-square boundary (World.onNpcMoved, World.ts:431-448;
// tile occupants omitted, see registerNPCPosition).
func (w *World) onNPCMoved(n *NPC, prev, next Location) {
	if prev.Equals(next) {
		return
	}
	if mapSquareKeyFor(prev.X, prev.Y, prev.Z) != mapSquareKeyFor(next.X, next.Y, next.Z) {
		w.removeNPCFromRegionOccupants(n, prev)
		w.addNPCToRegionOccupants(n, next)
	}
}

// isUnwatchedBot ports Player.isUnwatchedBot (Player.ts:
// 1538-1540): a bot no client is watching wakes no regions; a
// bot an administrator drives has the admin's connection and
// wakes regions as a player does.
func isUnwatchedBot(p *Player) bool {
	return p.IsBot && (p.Session == nil || !p.Session.IsOpen())
}

// onPlayerMoved refreshes the active regions when a player
// crosses a map-square boundary, then fires the map-square
// hook (World.onPlayerMoved, World.ts:309-328; tile
// occupants and spawn activation are separate NOT STARTED
// systems).
func (w *World) onPlayerMoved(p *Player, prev, next Location) {
	if prev.Equals(next) {
		return
	}
	if prev.X>>6 != next.X>>6 || prev.Y>>6 != next.Y>>6 || prev.Z != next.Z {
		if !isUnwatchedBot(p) {
			w.RefreshActiveRegions()
			w.activeNPCsForUpdate = w.collectActiveNPCsForUpdate()
		}
		// The map-square emit sits outside the unwatched-bot
		// skip, as in TS (World.ts:320-325): bots cross
		// squares for content even though they wake no
		// regions.
		if w.Hooks.OnPlayerMapSquareChange != nil {
			w.Hooks.OnPlayerMapSquareChange(p, prev, next)
		}
	}
}

// shouldRunNetworkUpdates is the includePlayer predicate's first
// half (World.ts:916-930, reduced to the Go session surface):
// bots without a network client and disconnected sessions are
// excluded. A headless AgentMcp player holds an open session and
// is not a bot, so it wakes regions — TS Load.AgentMcp players
// are "players, not bots" and do the same.
func shouldRunNetworkUpdates(p *Player) bool {
	if p == nil {
		return false
	}
	if p.IsBot && (p.Session == nil || !p.Session.IsOpen()) {
		return false
	}
	return p.Session != nil && p.Session.IsOpen()
}

// RefreshActiveRegions recomputes the active set from the
// world's players (World.refreshActiveRegions, World.ts:
// 895-905): a player held in the world after a disconnect
// (queued for removal) still keeps their region awake; a player
// aboard a boat also keeps the sea under the boat awake.
// CrossFloor allPlanes is false: no plane policy is registered
// in Go (see visibility.go).
func (w *World) RefreshActiveRegions() {
	w.ensureRegionGating()
	queued := make(map[*Player]struct{})
	w.queueMu.Lock()
	for _, p := range w.removePlayerQueue {
		queued[p] = struct{}{}
	}
	w.queueMu.Unlock()
	snapshot := w.activeRegions.Update(
		w.players.All(),
		func(p *Player) bool {
			if shouldRunNetworkUpdates(p) {
				return true
			}
			_, held := queued[p]
			return held
		},
		w.ProcessCycle(),
		time.Now().UnixMilli(),
		func(p *Player) (Location, bool) {
			if w.boats != nil && w.boats.GetBoatAboard(&p.Mobile) != nil {
				return w.boats.RootLocation(&p.Mobile), true
			}
			return Location{}, false
		},
		false,
	)
	if h := w.Hooks.OnActiveRegionsUpdated; h != nil {
		h(snapshot)
	}
}

// MarkActiveRegionsDirty refreshes the active regions
// (World.markActiveRegionsDirty, World.ts:262-264). The
// MovementQueue map-square caller applies the unwatched-bot
// skip itself, as TS does (MovementQueue.ts:798-800).
func (w *World) MarkActiveRegionsDirty() {
	w.RefreshActiveRegions()
}

// RefreshActiveRegionsAndCollect refreshes and re-collects the
// active NPC set — the pair TS runs on player map-square
// crossing and boat square change (World.ts:321-322, 890-891).
func (w *World) RefreshActiveRegionsAndCollect() {
	w.RefreshActiveRegions()
	w.activeNPCsForUpdate = w.collectActiveNPCsForUpdate()
}

// npcHasPendingMechanics is the carryover predicate of
// collectActiveNpcsForUpdate (World.ts:571-582): mechanics that
// began while the NPC's region was active finish even after the
// region goes inactive.
func npcHasPendingMechanics(n *NPC) bool {
	if n.interacting.present() || n.Dying {
		return true
	}
	if n.GetCombat().HasPendingWork() {
		return true
	}
	if q := n.MovementQueue(); q != nil && q.HasPendingWork() {
		return true
	}
	if n.following.present() {
		return true
	}
	if n.GetTimers().HasActive() {
		return true
	}
	if coordinator := n.MovementCoordinator(); coordinator != nil &&
		coordinator.GetCoordinateState() != CoordinateStateHome {
		return true
	}
	if definition := n.Definition(); definition != nil &&
		n.CurrentHitpoints() < definition.Hitpoints() {
		return true
	}
	return false
}

// collectActiveNPCsForUpdate ports World.collectActiveNpcsForUpdate
// (World.ts:549-592): occupants of active regions, deck NPCs of
// boats active at sea, the finish-mechanics carryover from the
// previous set, and combat-active NPCs with pending work
// (pruned when their work drains). Sorted by index.
func (w *World) collectActiveNPCsForUpdate() []*NPC {
	w.ensureRegionGating()
	active := make(map[*NPC]struct{})
	for key := range w.activeRegions.ActiveRegionKeys() {
		for n := range w.npcRegionOccupants[key] {
			active[n] = struct{}{}
		}
	}
	// A boat's deck lies away from the main world: its crew is
	// active, and seen, wherever the boat is active at sea.
	if w.boats != nil {
		for _, boat := range w.boats.All() {
			if !w.activeRegions.IsLocationActive(boat.TileX(), boat.TileY(), boat.Level) {
				continue
			}
			if deck := w.boats.GetDeck(boat); deck != nil {
				for _, n := range deck.GetNPCs() {
					active[n] = struct{}{}
				}
			}
		}
	}
	for _, n := range w.activeNPCsForUpdate {
		if n.IsRegistered() && npcHasPendingMechanics(n) {
			active[n] = struct{}{}
		}
	}
	for n := range w.combatActiveNPCs {
		if n.IsRegistered() && (n.GetCombat().HasPendingWork() ||
			(n.MovementQueue() != nil && n.MovementQueue().HasPendingWork())) {
			active[n] = struct{}{}
		} else {
			delete(w.combatActiveNPCs, n)
		}
	}
	out := make([]*NPC, 0, len(active))
	for n := range active {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

// NPCsNear ports World.getNpcsNear (World.ts:712-724):
// registered, visible NPCs within radius tiles (Chebyshev) of
// loc on its plane, from the region occupant index — anywhere,
// not only active regions. privateArea must match exactly (nil
// for the main world).
func (w *World) NPCsNear(loc Location, radius int, privateArea *PrivateArea) []*NPC {
	w.ensureRegionGating()
	var found []*NPC
	for regionX := (loc.X - radius) >> 6; regionX <= (loc.X+radius)>>6; regionX++ {
		for regionY := (loc.Y - radius) >> 6; regionY <= (loc.Y+radius)>>6; regionY++ {
			for n := range w.npcRegionOccupants[mapSquareKey{z: loc.Z, regionX: regionX, regionY: regionY}] {
				at := n.Location()
				if !n.IsRegistered() || !n.Visible || n.PrivateArea() != privateArea {
					continue
				}
				dx := at.X - loc.X
				if dx < 0 {
					dx = -dx
				}
				dy := at.Y - loc.Y
				if dy < 0 {
					dy = -dy
				}
				if dx <= radius && dy <= radius {
					found = append(found, n)
				}
			}
		}
	}
	return found
}
