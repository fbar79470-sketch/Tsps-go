package sailing

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// Shipwrecks (Shipwrecks.Salvaging.js): the wreck sites'
// lifecycle. The cache map places every wreck sunken; on
// startup each site raises its active count. A raised wreck
// sinks once its despawn timer (started by the first
// salvager) runs out, and another sunken wreck of the site
// rises a tick later. Rise/sink animations play to viewers
// who can see the tile; two ticks after a transition the
// wreck settles into its idle animation.

// wreckSettleTicks is SETTLE_TICKS (Shipwrecks.Salvaging.js:
// the rise/sink animation runs two ticks before the idle
// one takes over).
const wreckSettleTicks = 2

// wreck is one shipwreck record (Shipwrecks.Salvaging.js:
// wrecks entries). Times are the wreck tick counter's;
// -1 means unset. crewView is the persistent snapshot the
// crew salvage job holds (crewWreck): its Generation is
// bumped in place on sink so a crewmate's session sees the
// wreck go.
type wreck struct {
	site       int
	typ        string
	x, y, z    int
	rotation   int
	raised     bool
	sinksAt    int64
	risesAt    int64
	settlesAt  int64
	generation int
	crewView   *crewWreck
}

// wreckRow is the wreck's type row (sailing-salvage.json
// wrecks).
func (s *shared) wreckRow(w *wreck) WreckRow {
	return s.tables.Salvage.Wrecks[w.typ]
}

// startWrecks builds the wreck list and raises each site's
// active wrecks (Shipwrecks.Salvaging.js start): the map's
// sunken placements stand for the rest. The 1-tick task
// drives the lifecycle.
func (s *shared) startWrecks() {
	if !s.ready() || s.salvageState.started {
		return
	}
	s.salvageState.started = true
	for siteIndex, site := range s.tables.Salvage.Sites {
		var siteWrecks []*wreck
		for _, spot := range site.Wrecks {
			w := &wreck{
				site: siteIndex, typ: site.Type,
				x: spot.X, y: spot.Y, z: spot.Z, rotation: spot.Rotation,
				sinksAt: -1, risesAt: -1, settlesAt: -1,
			}
			w.crewView = &crewWreck{Type: site.Type, X: spot.X, Y: spot.Y, Z: spot.Z, Rotation: spot.Rotation}
			s.salvageState.wrecks = append(s.salvageState.wrecks, w)
			siteWrecks = append(siteWrecks, w)
		}
		// Raise the site's active count at random.
		remaining := append([]*wreck(nil), siteWrecks...)
		for raised := 0; raised < site.Active && len(remaining) > 0; raised++ {
			at := int(mathRandFloat64() * float64(len(remaining)))
			w := remaining[at]
			remaining = append(remaining[:at], remaining[at+1:]...)
			w.raised = true
			s.wreckPlace(w, s.wreckRow(w).Active)
		}
	}
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(1, func(cycle int64) bool {
			s.wreckTick()
			return false
		}))
	}
}

// wreckTick advances every wreck one tick
// (Shipwrecks.Salvaging.js onTick): rise, else sink, else
// settle, in that order per wreck.
func (s *shared) wreckTick() {
	s.salvageState.tick++
	tick := s.salvageState.tick
	for _, w := range s.salvageState.wrecks {
		row := s.wreckRow(w)
		switch {
		case w.risesAt >= 0 && tick >= w.risesAt:
			w.risesAt = -1
			s.wreckTransition(w, true)
			s.wreckAnimate(w, row.Seqs.Rise)
		case w.sinksAt >= 0 && tick >= w.sinksAt:
			s.wreckSink(w)
		case w.settlesAt >= 0 && tick >= w.settlesAt:
			w.settlesAt = -1
			if w.raised {
				s.wreckAnimate(w, row.Seqs.Idle)
			} else {
				s.wreckAnimate(w, row.Seqs.SunkenIdle)
			}
		}
	}
}

// wreckPlace registers the wreck's object in one form
// (Shipwrecks.Salvaging.js place: ObjectManager.register of
// a shape-10 GameObject).
func (s *shared) wreckPlace(w *wreck, objectID int) {
	if s.addObject == nil {
		return
	}
	s.addObject(game.NewGameObject(objectID, game.Location{X: w.x, Y: w.y, Z: w.z}, 10, w.rotation, nil), true)
}

// wreckTransition swaps the wreck's form and schedules its
// settle (Shipwrecks.Salvaging.js transition).
func (s *shared) wreckTransition(w *wreck, raised bool) {
	w.raised = raised
	row := s.wreckRow(w)
	if raised {
		s.wreckPlace(w, row.Active)
	} else {
		s.wreckPlace(w, row.Sunken)
	}
	w.settlesAt = s.salvageState.tick + wreckSettleTicks
}

// wreckSink sinks a raised wreck and picks its replacement
// (Shipwrecks.Salvaging.js sink): another waiting sunken
// wreck of the site at random, or itself, rises next tick.
func (s *shared) wreckSink(w *wreck) {
	w.sinksAt = -1
	w.generation++
	w.crewView.Generation = w.generation
	s.wreckTransition(w, false)
	s.wreckAnimate(w, s.wreckRow(w).Seqs.Sink)
	var waiting []*wreck
	for _, other := range s.salvageState.wrecks {
		if other.site == w.site && other != w && !other.raised && other.risesAt < 0 {
			waiting = append(waiting, other)
		}
	}
	next := w
	if len(waiting) > 0 {
		next = waiting[int(mathRandFloat64()*float64(len(waiting)))]
	}
	next.risesAt = s.salvageState.tick + 1
}

// wreckStartDespawn starts the wreck's sink timer the first
// time a salvager works it (Shipwrecks.Salvaging.js
// startDespawn): despawnSeconds of ticks.
func (s *shared) wreckStartDespawn(w *wreck) {
	if w.sinksAt >= 0 {
		return
	}
	w.sinksAt = s.salvageState.tick + int64(math.Round(float64(s.wreckRow(w).DespawnSeconds)/0.6))
}

// wreckAnimate plays a sequence on the wreck's current form
// for the viewers who can see its tile
// (Shipwrecks.Salvaging.js animate): main-world viewers
// (a private area that counts as the main world still
// sees it) with the tile in their scene.
func (s *shared) wreckAnimate(w *wreck, seq int) {
	row := s.wreckRow(w)
	objectID := row.Sunken
	if w.raised {
		objectID = row.Active
	}
	packet := protocol.EncodeLocAnim(objectID, w.x, w.y, w.z, 10, w.rotation, seq)
	for _, viewer := range s.players() {
		if area := viewer.PrivateArea(); area != nil && !area.CountsAsMainWorld() {
			continue
		}
		scene, ok := viewer.Session.(interface {
			IsTileInScene(x, y, level int) bool
		})
		if !ok || !scene.IsTileInScene(w.x, w.y, w.z) {
			continue
		}
		if sender, ok := viewer.Session.(packetSender); ok {
			sender.SendPacket(packet)
		}
	}
}

// wreckDistanceTo is the Chebyshev distance from a tile to
// the wreck's nearest footprint tile
// (Shipwrecks.Salvaging.js distanceTo): the footprint is
// the active form's cache size, turned with the rotation.
func (s *shared) wreckDistanceTo(w *wreck, x, y int) int {
	sizeX, sizeY := 1, 1
	if s.tables.defs != nil {
		if obj := s.tables.defs.GetObject(s.wreckRow(w).Active); obj != nil {
			sizeX, sizeY = obj.SizeX, obj.SizeY
		}
	}
	if w.rotation&1 == 1 {
		sizeX, sizeY = sizeY, sizeX
	}
	if sizeX < 1 {
		sizeX = 1
	}
	if sizeY < 1 {
		sizeY = 1
	}
	dx := max(0, w.x-x, x-(w.x+sizeX-1))
	dy := max(0, w.y-y, y-(w.y+sizeY-1))
	return max(dx, dy)
}

// raisedWreckNear is the nearest raised wreck within range
// of a tile (Shipwrecks.Salvaging.js raisedWreckNear).
func (s *shared) raisedWreckNear(x, y, level, rangeTiles int) *wreck {
	return s.wreckNear(x, y, level, rangeTiles, true)
}

// sunkenWreckNear is the nearest sunken wreck within range
// of a tile (Shipwrecks.Salvaging.js sunkenWreckNear).
func (s *shared) sunkenWreckNear(x, y, level, rangeTiles int) *wreck {
	return s.wreckNear(x, y, level, rangeTiles, false)
}

func (s *shared) wreckNear(x, y, level, rangeTiles int, raised bool) *wreck {
	var best *wreck
	bestDistance := rangeTiles + 1
	for _, w := range s.salvageState.wrecks {
		if w.z != level || w.raised != raised {
			continue
		}
		if distance := s.wreckDistanceTo(w, x, y); distance < bestDistance {
			best, bestDistance = w, distance
		}
	}
	return best
}

// raisedWreckAt is the raised wreck standing on a tile
// (Shipwrecks.Salvaging.js raisedWreckAt).
func (s *shared) raisedWreckAt(x, y, level int) *wreck {
	for _, w := range s.salvageState.wrecks {
		if w.raised && w.x == x && w.y == y && w.z == level {
			return w
		}
	}
	return nil
}

// wireWreckSeams hands the crew salvage job its wreck
// lookups (crew_jobs.go seams).
func (s *shared) wireWreckSeams() {
	crewRaisedWreckNear = func(x, y, level, rangeTiles int) *crewWreck {
		if w := s.raisedWreckNear(x, y, level, rangeTiles); w != nil {
			return w.crewView
		}
		return nil
	}
	crewWreckStartDespawn = func(view *crewWreck) {
		for _, w := range s.salvageState.wrecks {
			if w.crewView == view {
				s.wreckStartDespawn(w)
				return
			}
		}
	}
	crewWreckDistanceTo = func(view *crewWreck, x, y int) int {
		for _, w := range s.salvageState.wrecks {
			if w.crewView == view {
				return s.wreckDistanceTo(w, x, y)
			}
		}
		return 0
	}
}
