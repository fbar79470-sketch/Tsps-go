package plugins

// Boat-deck object registries: the Go form of
// PluginManager.deckReach / usableFromDeck
// (PluginManager.ts:301-304) and their PluginApi setters
// setDeckReach / setUsableFromDeck (PluginTypes.ts:1044,
// 1050; PluginManager.ts:3458-3463). The object listener
// reads them when a player on a boat deck clicks a
// main-world loc (ObjectActionPacketListener.ts:141-144):
// a per-id reach in tiles, or a name/id usable at the
// default reach. Phase 62 (Sailing) is the first content
// to register entries: Gangplank, Salvaging, the Barracuda
// Trials, Scoreboard, DrinkCrate and charting spots.

// SetDeckReach records how far (in tiles, from the tile
// under the player) main-world locs of these ids can be
// used from a boat deck, mirroring setDeckReach
// (PluginManager.ts:3458-3460). A nil Api or hub is a
// no-op; the TS closure has no load-phase gate.
func (a *Api) SetDeckReach(objectIDs []int, tiles int) {
	if a == nil || a.hub == nil {
		return
	}
	for _, id := range objectIDs {
		a.hub.deckReach[id] = tiles
	}
}

// SetUsableFromDeck marks main-world loc names or ids
// usable from a boat deck at the default reach, mirroring
// setUsableFromDeck (PluginManager.ts:3461-3463): string
// entries are loc names, int entries are loc ids. Other
// entry types are ignored (TS stores them in a Set the
// listener only ever queries by name or id). A nil Api or
// hub is a no-op.
func (a *Api) SetUsableFromDeck(namesOrIDs ...any) {
	if a == nil || a.hub == nil {
		return
	}
	for _, entry := range namesOrIDs {
		switch value := entry.(type) {
		case string:
			a.hub.usableFromDeck[value] = true
		case int:
			a.hub.usableDeckIDs[value] = true
		}
	}
}

// DeckReach returns the registered deck reach for a loc id
// (PluginManager.deckReach.get), reporting false when the
// id has none.
func (h *Hub) DeckReach(objectID int) (int, bool) {
	if h == nil {
		return 0, false
	}
	tiles, ok := h.deckReach[objectID]
	return tiles, ok
}

// UsableFromDeck reports whether a main-world loc is usable
// from a boat deck by name or id
// (PluginManager.usableFromDeck.has).
func (h *Hub) UsableFromDeck(name string, objectID int) bool {
	if h == nil {
		return false
	}
	return h.usableFromDeck[name] || h.usableDeckIDs[objectID]
}
