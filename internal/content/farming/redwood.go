package farming

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Redwood is the Go port of Redwood.Farming.js (58 lines):
// the farmed redwood's four cuttable branches (first
// floor), their 200-tick regrow, and the shared-varbit
// refresh of the tree's eighteen locs.

// redwoodRegrowTicks is the branch regrow delay
// (Redwood REGROW_TICKS): 200 ticks.
const redwoodRegrowTicks = 200

// redwoodBranchCount is the number of cuttable branches
// (Redwood BRANCH_COUNT): 4.
const redwoodBranchCount = 4

// redwoodBranches are the four Cut multilocs on the first
// floor (Redwood BRANCHES): cache loc names with their
// offsets from the patch anchor. The _1_2 offset is (0, 2),
// not the TS table's (-2, 2): the rev-242 map places loc
// 34633 at (1228,3756), anchor (1228,3754) + (0, 2)
// (probe57i). The other three match TS.
var redwoodBranches = []struct {
	name   string
	dx, dy int
}{
	{"farming_redwood_tree_patch_1_2", 0, 2},
	{"farming_redwood_tree_patch_1_4", -2, 0},
	{"farming_redwood_tree_patch_1_6", 2, 0},
	{"farming_redwood_tree_patch_1_8", 0, -2},
}

// redwoodBranchLocIDs resolves the four branch loc ids
// from the cache (Redwood branchIndex's getLocId calls).
func (s *shared) redwoodBranchLocIDs() [redwoodBranchCount]int {
	var ids [redwoodBranchCount]int
	for i, branch := range redwoodBranches {
		ids[i] = -1
		if s != nil && s.tables != nil && s.tables.defs != nil {
			if id, ok, _ := s.tables.defs.GetLocId(branch.name); ok {
				ids[i] = id
			}
		}
	}
	return ids
}

// redwoodBranchIndex returns which branch an object is, or
// -1 (Redwood branchIndex): the first-floor loc at the
// branch offset with the branch's loc id.
func (s *shared) redwoodBranchIndex(patch *Patch, object plugins.GameObject) int {
	if patch == nil || object == nil {
		return -1
	}
	ids := s.redwoodBranchLocIDs()
	pos := object.Location()
	for i, branch := range redwoodBranches {
		if pos.Z == patch.Z+1 && pos.X == patch.X+branch.dx && pos.Y == patch.Y+branch.dy && object.ID() == ids[i] {
			return i
		}
	}
	return -1
}

// redwoodBranchTimes reads a patch state's branch regrow
// times (Redwood state.redwoodBranches): epoch millis per
// branch, 0 for a live branch. Loaded saves decode JSON
// numbers as float64, so the read tolerates both.
func redwoodBranchTimes(state map[string]any) []int64 {
	if state == nil {
		return nil
	}
	raw, ok := state["redwoodBranches"].([]any)
	if !ok {
		return nil
	}
	out := make([]int64, len(raw))
	for i, value := range raw {
		out[i] = numInt64(value)
	}
	return out
}

// redwoodAdvance normalises a patch state's branches
// (Redwood advance): an old stump save keeps its remaining
// delay once (all branches share it), and due branches
// clear to 0.
func redwoodAdvance(state map[string]any, now int64) {
	if state == nil {
		return
	}
	if stBool(state, "stump") {
		delay := int64(0)
		if nextAt := stInt64(state, "nextAt"); nextAt > now {
			delay = nextAt
		}
		branches := make([]any, redwoodBranchCount)
		for i := range branches {
			branches[i] = delay
		}
		state["redwoodBranches"] = branches
		delete(state, "stump")
	}
	times, ok := state["redwoodBranches"].([]any)
	if !ok {
		return
	}
	for i, value := range times {
		at := numInt64(value)
		if at <= now {
			times[i] = int64(0)
		}
	}
	state["redwoodBranches"] = times
}

// redwoodNextDue returns the next branch regrow due, or
// MaxInt64 when none is pending (Redwood nextDue).
func redwoodNextDue(state map[string]any) int64 {
	due := int64(math.MaxInt64)
	for _, at := range redwoodBranchTimes(state) {
		if at > 0 && at < due {
			due = at
		}
	}
	return due
}

// redwoodValue returns the redwood's shared varbit value
// (Redwood value): 18 healthy, else 40 + the depleted
// branch bitmask.
func redwoodValue(state map[string]any) int {
	mask := 0
	for i, at := range redwoodBranchTimes(state) {
		if at > 0 {
			mask |= 1 << i
		}
	}
	if mask != 0 {
		return 40 + mask
	}
	return 18
}

// redwoodBranchCut reports whether a branch is already cut
// (its regrow time is set).
func redwoodBranchCut(state map[string]any, branch int) bool {
	times := redwoodBranchTimes(state)
	if branch < 0 || branch >= len(times) {
		return false
	}
	return times[branch] > 0
}

// redwoodCutBranch cuts a branch (Redwood deplete): its
// regrow time is set 200 ticks out.
func redwoodCutBranch(state map[string]any, branch int, now int64) {
	if state == nil || branch < 0 || branch >= redwoodBranchCount {
		return
	}
	times := redwoodBranchTimes(state)
	for len(times) < redwoodBranchCount {
		times = append(times, 0)
	}
	times[branch] = now + int64(redwoodRegrowTicks*600)
	raw := make([]any, len(times))
	for i, at := range times {
		raw[i] = at
	}
	state["redwoodBranches"] = raw
}

// redwoodRefresh re-sends the redwood's eighteen locs to
// one player (Redwood refresh): the shared varbit changes
// the Cut actions upstairs too, so every ground and
// first-floor loc whose transform varbit is the patch's is
// hidden and shown again for that player.
func (s *shared) redwoodRefresh(p *game.Player, patch *Patch) {
	if p == nil || patch == nil || s == nil || s.api == nil || s.tables == nil {
		return
	}
	mgr := s.api.GetObjectManager()
	if mgr == nil {
		return
	}
	acc, ok := p.Session.(objectsAccessor)
	if !ok || acc.Objects() == nil {
		return
	}
	for _, floor := range []int{0, 1} {
		for _, dx := range []int{-3 + floor, 0, 2} {
			for _, dy := range []int{2, 0, -3 + floor} {
				pos := game.Location{X: patch.X + dx, Y: patch.Y + dy, Z: patch.Z + floor}
				for _, object := range mgr.MapObjectsAt(pos) {
					if object == nil || object.Type() != 10 {
						continue
					}
					def := s.tables.defs.GetObject(object.ID())
					if def == nil || def.TransformVarbit != patch.Varbit {
						continue
					}
					if acc.Objects().HideMapObjectFor(object.ID(), pos.X, pos.Y, pos.Z) {
						acc.Objects().ShowMapObjectFor(object.ID(), pos.X, pos.Y, pos.Z)
					}
				}
			}
		}
	}
}
