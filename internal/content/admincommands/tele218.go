package admincommands

import (
	"sort"
	"strings"

	"osrs-go-server/internal/content/teleportdest"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 218: adminpanel:teleport-destinations had ~20
// contributors (items, jewellery, quests) appending to a
// catalogue nobody asked for. ::tele now asks: with
// coordinates it teleports as before; with a name it
// collects the catalogue (the map shape most
// contributors answer, plus the typed
// teleportdest.Request shape) and
// teleports to the best match; ::tele list prints the
// catalogue names.

type teleDest218 struct {
	path []string
	key  string
	name string
	tile game.Location
}

// collectTeleDests218 asks every contributor and merges
// both payload shapes, de-duplicated by path+key+tile.
func collectTeleDests218(api *plugins.Api,
	p *game.Player) []teleDest218 {
	if api == nil {
		return nil
	}
	req := map[string]any{"player": p, "list": []any{}}
	api.EmitCustomEvent(
		"adminpanel:teleport-destinations", req)
	typed := &teleportdest.Request{}
	api.EmitCustomEvent(
		"adminpanel:teleport-destinations", typed)
	seen := map[string]bool{}
	out := []teleDest218{}
	add := func(dest teleDest218) {
		id := strings.Join(dest.path, "/") + "|" +
			dest.key + "|" + dest.name
		if dest.name == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, dest)
	}
	if list, _ := req["list"].([]any); list != nil {
		for _, entry := range list {
			row, _ := entry.(map[string]any)
			if row == nil {
				continue
			}
			dest := teleDest218{
				key:  teleString218(row["key"]),
				name: teleString218(row["name"]),
			}
			if path, _ := row["path"].([]string); path != nil {
				dest.path = path
			}
			dest.tile, _ = teleTile218(row)
			add(dest)
		}
	}
	for _, entry := range typed.List {
		add(teleDest218{
			path: entry.Path, key: entry.Key,
			name: entry.Name, tile: entry.Tile,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].name) <
			strings.ToLower(out[j].name)
	})
	return out
}

func teleString218(value any) string {
	text, _ := value.(string)
	return text
}

// teleTile218 reads a contributor tile: [3]int, []int,
// or a game.Location under "location"/"tile".
func teleTile218(row map[string]any) (game.Location, bool) {
	for _, key := range []string{"tile", "location"} {
		switch tile := row[key].(type) {
		case [3]int:
			return game.Location{
				X: tile[0], Y: tile[1], Z: tile[2]}, true
		case []int:
			if len(tile) >= 2 {
				loc := game.Location{X: tile[0], Y: tile[1]}
				if len(tile) > 2 {
					loc.Z = tile[2]
				}
				return loc, true
			}
		case game.Location:
			return tile, true
		}
	}
	return game.Location{}, false
}

// matchTeleDest218 finds a destination by exact key or
// name, then by name/key/path substring.
func matchTeleDest218(dests []teleDest218,
	query string) (teleDest218, bool) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return teleDest218{}, false
	}
	for _, dest := range dests {
		if strings.ToLower(dest.key) == query ||
			strings.ToLower(dest.name) == query {
			return dest, true
		}
	}
	for _, dest := range dests {
		hay := strings.ToLower(dest.name + " " + dest.key +
			" " + strings.Join(dest.path, " "))
		if strings.Contains(hay, query) {
			return dest, true
		}
	}
	return teleDest218{}, false
}

// teleCatalogue218 is ::tele <name...>|list.
func teleCatalogue218(api *plugins.Api,
	e *game.CommandEvent) bool {
	p := e.Player
	query := strings.Join(e.Parts[1:], " ")
	dests := collectTeleDests218(api, p)
	if strings.EqualFold(query, "list") {
		if len(dests) == 0 {
			p.SendMessage("No teleport destinations registered.")
			return true
		}
		names := make([]string, 0, len(dests))
		for _, dest := range dests {
			names = append(names, dest.name)
		}
		p.SendMessage("Teleport destinations: " +
			strings.Join(names, ", "))
		return true
	}
	dest, ok := matchTeleDest218(dests, query)
	if !ok {
		p.SendMessage("No teleport destination matches '" +
			query + "'. Try ::tele list")
		return true
	}
	p.SetLocation(dest.tile)
	p.SendMessage("Teleported to " + dest.name + ".")
	return true
}
