package agentmcp

// Cache tools: cache_kinds, cache_inspect, cache_search,
// cache_used_by (Cache.AgentMcp.js over
// Inspect.CacheEditor.js). Read-only.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// zeroVarReader answers every var as 0, for resolving a
// multi-def for a player without a concrete session.
type zeroVarReader struct{}

func (zeroVarReader) GetVarp(int) int   { return 0 }
func (zeroVarReader) GetVarbit(int) int { return 0 }

// resolvedForPlayer resolves a multi-def the way one player
// sees it; any failure reads as nil (the TypeScript try/catch).
func resolvedForPlayer(kind string, id int, p *game.Player) (resolved any) {
	defer func() {
		if recover() != nil {
			resolved = nil
		}
	}()
	if kind == "loc" {
		if def := rt.objDefFor(p, id); def != nil {
			return def.ID()
		}
		return nil
	}
	var vars cache.VarReader = zeroVarReader{}
	if sess := concreteSession(p); sess != nil {
		vars = sess
	}
	if npc := defs().ResolveNpc(id, vars); npc != nil {
		return npc.ID()
	}
	return nil
}

// transformsOf extracts a multi-def's gating vars and children
// from a loc/npc definition.
func transformsOf(def any) (transforms []int, varbit, varp int, ok bool) {
	switch d := def.(type) {
	case *cache.LocType:
		return d.Transforms, d.TransformVarbit, d.TransformVarp, true
	case *cache.NpcType:
		return d.Transforms, d.TransformVarbit, d.TransformVarp, true
	}
	return nil, -1, -1, false
}

// describeCache is Inspect.describe: one definition with its
// values, outbound links and multi-def.
func describeCache(kind string, id int, player *game.Player, skipUnset bool) (map[string]any, error) {
	entry, err := kindOf(kind)
	if err != nil {
		return nil, err
	}
	if id < 0 {
		return nil, fmt.Errorf("A %s id must be a non-negative integer", kind)
	}
	d := defs()
	if defined, known := d.HasDefinition(kind, id); known && !defined {
		return map[string]any{
			"kind": kind, "id": id, "name": nil, "label": entry.label,
			"exists": false, "note": fmt.Sprintf("No %s %d in this cache.", kind, id),
		}, nil
	}
	custom := false
	if kind == "item" && id >= customItemRange {
		for _, row := range customItemsOf() {
			if row.ID == id {
				custom = true
				break
			}
		}
	}
	out := map[string]any{
		"kind": kind, "id": id, "exists": true,
		"name": nameOf(kind, id), "label": entry.label, "custom": custom,
	}
	def := definitionOf(kind, id)
	if def == nil {
		out["note"] = fmt.Sprintf("No %s decoder on this server yet; the id and its name resolve, its fields do not.", kind)
		return out, nil
	}
	values := map[string]any{}
	links := []map[string]any{}
	for _, field := range fieldsOf(kind) {
		value, present := readField(kind, def, field.name)
		if !present {
			continue
		}
		if skipUnset && isUnsetValue(value) {
			continue
		}
		values[field.name] = normalizeValue(value)
		if field.ref == "" {
			continue
		}
		for _, target := range linkTargets(value) {
			link := map[string]any{
				"field":  field.name,
				"kind":   field.ref,
				"id":     target,
				"name":   nameOf(field.ref, target),
				"exists": resolveId(field.ref, target),
			}
			if field.note != "" {
				link["note"] = field.note
			}
			links = append(links, link)
		}
	}
	out["values"] = values
	out["links"] = links

	if transforms, transformVarbit, transformVarp, ok := transformsOf(def); ok && len(transforms) > 0 {
		var gatedBy any
		if transformVarbit >= 0 {
			gatedBy = map[string]any{"kind": "varbit", "id": transformVarbit, "name": nameOf("varbit", transformVarbit)}
		} else if transformVarp >= 0 {
			gatedBy = map[string]any{"kind": "varp", "id": transformVarp, "name": nameOf("varp", transformVarp)}
		}
		children := []map[string]any{}
		childIDs := []int{}
		for _, child := range transforms {
			if child >= 0 {
				childIDs = append(childIDs, child)
			}
		}
		for i, child := range childIDs {
			entry := map[string]any{
				"id": child, "name": nameOf(kind, child), "exists": resolveId(kind, child),
			}
			if i == len(childIDs)-1 {
				entry["fallback"] = true
			}
			children = append(children, entry)
		}
		transformsOut := map[string]any{
			"gatedBy":  gatedBy,
			"children": children,
			"note":     "This id is a placeholder: a player sees the child its gating variable selects.",
		}
		if player != nil {
			transformsOut["resolvedForPlayer"] = resolvedForPlayer(kind, id, player)
		}
		out["transforms"] = transformsOut
	}

	if kind == "dbro" {
		if row, ok := def.(*cache.DbRowType); ok && row.Columns != nil {
			tableID := -1
			if v, present := values["tableId"]; present {
				if n, isInt := v.(int); isInt {
					tableID = n
				}
			}
			columns := []string{}
			if tableID >= 0 {
				if cols, err := d.GetDbColumns(tableID); err == nil && cols != nil {
					columns = cols
				}
			}
			named := make(map[string]any, len(row.Columns))
			for column, columnValues := range row.Columns {
				key := strconv.Itoa(column)
				if column >= 0 && column < len(columns) && columns[column] != "" {
					key = fmt.Sprintf("%d (%s)", column, columns[column])
				}
				if columnValues == nil {
					columnValues = []any{}
				}
				named[key] = columnValues
			}
			values["columns"] = named
		}
	}
	return out, nil
}

var numericRe = regexp.MustCompile(`^\d+$`)

// searchCache is Inspect.search: name or id search over the
// gameval name maps, custom items included.
func searchCache(kind *string, text string, limit int) ([]map[string]any, error) {
	needle := strings.TrimSpace(text)
	if needle == "" {
		return nil, fmt.Errorf("Give some text to search for, or an id")
	}
	numericMode := numericRe.MatchString(needle)
	numeric := -1
	if numericMode {
		if n, err := strconv.Atoi(needle); err == nil {
			numeric = n
		}
	}
	lower := strings.ToLower(needle)
	kinds := []string{"loc", "npc", "item", "varbit", "varp", "seq", "spotanim", "dbro", "dbtable", "inv"}
	if kind != nil {
		if _, err := kindOf(*kind); err != nil {
			return nil, err
		}
		kinds = []string{*kind}
	}
	hits := []map[string]any{}
	for _, entry := range kinds {
		names := namesOf(entry)
		ids := make([]int, 0, len(names))
		for id := range names {
			ids = append(ids, id)
		}
		// Go maps are unordered; TypeScript iterates gameval
		// insertion order, which is id order.
		sort.Ints(ids)
		for _, id := range ids {
			if len(hits) >= limit {
				break
			}
			name := names[id]
			matched := id == numeric
			if !numericMode {
				matched = strings.Contains(strings.ToLower(name), lower)
			}
			if matched {
				hits = append(hits, map[string]any{"kind": entry, "id": id, "name": name})
			}
		}
		if entry == "item" && len(hits) < limit {
			for _, row := range customItemsOf() {
				name, _ := customItemName(row)
				matched := row.ID == numeric
				if !numericMode {
					matched = strings.Contains(strings.ToLower(name), lower)
				}
				if matched {
					hits = append(hits, map[string]any{
						"kind": "item", "id": row.ID, "name": name, "custom": true,
					})
				}
			}
		}
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

// The reverse index, memoized per loaded cache state.
type usedByIndex struct {
	defs *cache.CacheDefinitions
	sig  string
	done map[string]bool
	m    map[string][]map[string]any
}

var (
	usedByMu  sync.Mutex
	usedByIdx *usedByIndex
)

func overlaySignature() string {
	d := defs()
	counts := d.GetCounts()
	return fmt.Sprintf("%v|%d|%d", counts, len(customItemsOf()), len(d.GetDefinitionArchiveBundles()))
}

func buildUsedByIndex(sources []string) map[string][]map[string]any {
	d := defs()
	sig := overlaySignature()
	usedByMu.Lock()
	defer usedByMu.Unlock()
	if usedByIdx == nil || usedByIdx.defs != d || usedByIdx.sig != sig {
		usedByIdx = &usedByIndex{defs: d, sig: sig, done: map[string]bool{}, m: map[string][]map[string]any{}}
	}
	counts := d.GetCounts()
	totals := map[string]int{"loc": counts.Objects, "npc": counts.NPCs, "item": counts.Items}
	for _, source := range sources {
		if usedByIdx.done[source] {
			continue
		}
		refs := referenceFields(source)
		for id := 0; id < totals[source]; id++ {
			def := definitionOf(source, id)
			if def == nil {
				continue
			}
			for _, field := range refs {
				value, present := readField(source, def, field.name)
				if !present {
					continue
				}
				for _, target := range indexTargets(value) {
					key := fmt.Sprintf("%s:%d", field.ref, target)
					usedByIdx.m[key] = append(usedByIdx.m[key], map[string]any{
						"kind": source, "id": id, "name": nameOf(source, id), "field": field.name,
					})
				}
			}
		}
		if source == "item" {
			for _, row := range customItemsOf() {
				var name any
				if n, ok := customItemName(row); ok {
					name = n
				}
				for _, target := range indexTargets(row.ItemDef["countObj"]) {
					key := fmt.Sprintf("item:%d", target)
					usedByIdx.m[key] = append(usedByIdx.m[key], map[string]any{
						"kind": "item", "id": row.ID, "name": name, "field": "custom",
					})
				}
			}
		}
		usedByIdx.done[source] = true
	}
	return usedByIdx.m
}

// usedByCache is Inspect.usedBy: which locs, npcs and items
// point at this id.
func usedByCache(kind string, id int, limit int) (map[string]any, error) {
	if _, err := kindOf(kind); err != nil {
		return nil, err
	}
	if id < 0 {
		return nil, fmt.Errorf("A %s id must be a non-negative integer", kind)
	}
	sources := []string{}
	for _, source := range []string{"loc", "npc", "item"} {
		for _, ref := range referencedKinds(source) {
			if ref == kind {
				sources = append(sources, source)
				break
			}
		}
	}
	if len(sources) == 0 {
		return map[string]any{
			"kind": kind, "id": id, "sources": []map[string]any{},
			"note": fmt.Sprintf("Nothing in loc/npc/item points at a %s.", kind),
		}, nil
	}
	found := buildUsedByIndex(sources)[fmt.Sprintf("%s:%d", kind, id)]
	if found == nil {
		found = []map[string]any{}
	}
	limited := found
	if len(limited) > limit {
		limited = limited[:limit]
	}
	return map[string]any{
		"kind": kind, "id": id, "count": len(found),
		"sources": limited, "scanned": sources,
	}, nil
}

// kindsCache is Inspect.kinds: every kind with counts where
// the cache reports them.
func kindsCache() []map[string]any {
	counts := defs().GetCounts()
	out := []map[string]any{}
	for _, entry := range cacheKinds {
		names := namesOf(entry.kind)
		item := map[string]any{
			"kind":       entry.kind,
			"label":      entry.label,
			"archive":    entry.archive,
			"decoded":    entry.decoded,
			"usable":     entry.decoded || names != nil,
			"searchable": names != nil,
		}
		switch entry.count {
		case "objects":
			item["count"] = counts.Objects
		case "npcs":
			item["count"] = counts.NPCs
		case "items":
			item["count"] = counts.Items
		}
		if names != nil {
			item["named"] = len(names)
		}
		out = append(out, item)
	}
	return out
}

func registerCacheTools(s *Server) {
	kindSchema := schemaString("Cache kind: loc, npc, item, varbit, varp, seq, spotanim, struct, enum, dbro, dbtable, idk, inv, bas, model, sprite, sound, param")

	tool(s, "cache_kinds",
		"Every cache kind this server can inspect, with how many definitions it holds and whether a decoder exists yet. Read-only.",
		schemaObject(map[string]any{}),
		func(raw json.RawMessage) (any, error) {
			return valueOnTick(func() (any, error) {
				if defs() == nil {
					return nil, errNoDefs()
				}
				return map[string]any{"kinds": kindsCache()}, nil
			})
		})

	tool(s, "cache_inspect",
		"Read one cache definition: its name, every field value, and every link it holds (a loc's animation is a sequence, an item's noted form is an item, a varbit names its varp), each with the target's name and whether it resolves. Multi-defs report their gating variable and children instead of pretending the id is what a player sees. Read-only.",
		schemaObject(map[string]any{
			"kind":         kindSchema,
			"id":           schemaInt("Definition id in that kind", intPtr(0), nil),
			"player":       schemaString("Online player, to resolve a multi-def the way that player sees it"),
			"includeUnset": schemaBool("Keep -1 and empty fields instead of omitting them"),
		}, "kind", "id"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Kind         string  `json:"kind"`
				ID           int     `json:"id"`
				Player       *string `json:"player"`
				IncludeUnset *bool   `json:"includeUnset"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				var player *game.Player
				if args.Player != nil && *args.Player != "" {
					p, err := rt.findPlayer(*args.Player)
					if err != nil {
						return nil, err
					}
					player = p
				}
				if defs() == nil {
					return nil, errNoDefs()
				}
				return describeCache(args.Kind, args.ID, player, !boolOr(args.IncludeUnset, false))
			})
		})

	tool(s, "cache_search",
		"Find cache ids by gameval name or by id, within one kind or across every named kind. Names are the cache's developer names (ent_totems_site_1_base), and custom items are included. Read-only.",
		schemaObject(map[string]any{
			"text":  schemaString("Part of a name, or a numeric id"),
			"kind":  schemaString("Restrict to one kind"),
			"limit": schemaInt("", intPtr(1), intPtr(100)),
		}, "text"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Text  string  `json:"text"`
				Kind  *string `json:"kind"`
				Limit *int    `json:"limit"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				if defs() == nil {
					return nil, errNoDefs()
				}
				limit := intOr(args.Limit, 20)
				if limit < 1 {
					limit = 1
				}
				if limit > 100 {
					limit = 100
				}
				hits, err := searchCache(args.Kind, args.Text, limit)
				if err != nil {
					return nil, err
				}
				return map[string]any{"hits": hits}, nil
			})
		})

	tool(s, "cache_used_by",
		"Which locs, npcs and items point at this id — the reverse of cache_inspect's links. Scans the definitions once per loaded cache and memoises, so the first call is slower. Read-only.",
		schemaObject(map[string]any{
			"kind":  kindSchema,
			"id":    schemaInt("", intPtr(0), nil),
			"limit": schemaInt("", intPtr(1), intPtr(200)),
		}, "kind", "id"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Kind  string `json:"kind"`
				ID    int    `json:"id"`
				Limit *int   `json:"limit"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				if defs() == nil {
					return nil, errNoDefs()
				}
				limit := intOr(args.Limit, 50)
				if limit < 1 {
					limit = 1
				}
				if limit > 200 {
					limit = 200
				}
				return usedByCache(args.Kind, args.ID, limit)
			})
		})
}
