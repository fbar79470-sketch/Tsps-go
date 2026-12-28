// A bucket used on the pool of slime under the Ectofuntus
// fills every bucket in the inventory, one after another
// (Slime.Ectofuntus.js). As captured upstream (rsprox
// recording 377, rev 231): quest_ahoy_human_filling_bucket
// on the use, and two ticks later a bucket becomes a
// bucket of slime with synth 1132 and, the first time
// only, "You fill the bucket with ectoplasm."; each next
// bucket starts two ticks after the last fill, so one
// fills every four ticks.
package ectofuntus

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// fillSoundSlime is the fill synth (Slime FILL_SOUND).
	fillSoundSlime = 1132
	// fillTicks is the animate-to-fill delay (FILL_TICKS).
	fillTicks = 2
	// fillGap is the fill-to-next-animate delay (GAP).
	fillGap = 2
)

// registerSlime wires the slime hook (Slime.Ectofuntus.js
// attachSlime).
func (e *ectofuntus) registerSlime(api *plugins.Api) {
	api.OnItemOnObjectNamed("Bucket", "Pool of Slime", e.fillBuckets, nil)
}

// fillOneBucket fills one bucket in its slot (Slime
// fill): false when none is left to fill; the result
// reports whether another bucket remains.
func (e *ectofuntus) fillOneBucket(player *game.Player, first bool) bool {
	if !swap(player, BucketID, BucketOfSlimeID) {
		return false
	}
	e.sound(player, fillSoundSlime, 0)
	if first {
		e.spam(player, "You fill the bucket with ectoplasm.")
	}
	return player.Inventory().Contains(BucketID)
}

// fillBuckets starts the fill sequence (Slime
// fillBuckets): the animation plays at once, the first
// fill lands two ticks later.
func (e *ectofuntus) fillBuckets(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || e.tables == nil {
		return false
	}
	player := event.Player
	e.animate(player, e.tables.SeqFillingBucket, 0)
	e.startSession(&session{
		player:       player,
		kind:         sessionSlime,
		expectedDest: player.Location(),
		fillAt:       fillTicks,
		animateAt:    -1,
	})
	return true
}

// stepSlime advances the fill sequence one tick (the
// Slime fillBuckets step closure).
func (e *ectofuntus) stepSlime(s *session, tick int) {
	if tick == s.animateAt {
		e.animate(s.player, e.tables.SeqFillingBucket, 0)
	}
	if tick != s.fillAt {
		return
	}
	first := s.filled == 0
	s.filled++
	if !e.fillOneBucket(s.player, first) {
		e.stopSession(s)
		return
	}
	s.animateAt = tick + fillGap
	s.fillAt = s.animateAt + fillTicks
}
