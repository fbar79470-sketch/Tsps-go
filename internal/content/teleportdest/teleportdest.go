// Package teleportdest is the leaf home of the
// adminpanel:teleport-destinations typed payload, so
// askers (admincommands) and contributors
// (upstreamdelta) share the type without importing each
// other (which would reorder plugin registration).
package teleportdest

import "osrs-go-server/internal/game"

// Destination is one catalogue entry
// ({ path, key, name, tile } upstream).
type Destination struct {
	Path []string
	Key  string
	Name string
	Tile game.Location
}

// Request is the catalogue query ({ list } upstream): a
// listener appends its destinations.
type Request struct {
	List []Destination
}
