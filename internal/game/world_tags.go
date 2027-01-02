package game

import "sync/atomic"

// Global world tags (Phase 203 gap fix): the world
// definition's unbounded zones tag the whole map
// (WorldDefinition.hasGlobalWorldTag upstream — "pvp" is
// the load-bearing one). Until now only the consumables
// wiring read them, so BlightedSpellSacks' PvP-world term
// and the teleport gate's PvP-world bot exemption were
// named gaps with no seam to ask. The coordinator installs
// the tag set at boot (cmd/server); readers may run on any
// goroutine (login hooks, HTTP), hence the atomic.

var globalWorldTags atomic.Pointer[map[string]bool]

// SetGlobalWorldTags installs the world's global tag set,
// replacing any previous one. Nil/empty clears it.
func SetGlobalWorldTags(tags []string) {
	if len(tags) == 0 {
		globalWorldTags.Store(nil)
		return
	}
	set := make(map[string]bool, len(tags))
	for _, tag := range tags {
		if tag != "" {
			set[tag] = true
		}
	}
	if len(set) == 0 {
		globalWorldTags.Store(nil)
		return
	}
	globalWorldTags.Store(&set)
}

// HasGlobalWorldTag reports whether the world carries the
// global tag (an unbounded zone tagged with it).
func HasGlobalWorldTag(tag string) bool {
	set := globalWorldTags.Load()
	return set != nil && (*set)[tag]
}
