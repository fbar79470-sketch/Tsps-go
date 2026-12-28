package agility

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// tables.go — the resolved Agility tables.
//
// courseDefinitions (courses.go, worker-owned) and
// shortcutDefinitions (shortcuts.go, worker-owned) are the
// transcribed literals. LoadFromCache copies them into a Tables
// value and builds the lookup indexes; the named-item/NPC ids in
// Tables are resolved against the cache here (the §1.7 probe
// names them). Unresolvable names stay -1 and the handlers
// degrade (the Phase 33 precedent); LoadFromCache never fails.

// LoadFromCache builds the resolved tables from the transcribed
// literals. With nil defs (NoCache mode) the tables still index
// (ids stay unresolved) so unit tests can run against them.
func LoadFromCache(defs *cache.CacheDefinitions) *Tables {
	t := &Tables{
		Courses:   courseDefinitions,
		Shortcuts: shortcutDefinitions,
		defs:      defs,
		// Resolved ids default to -1 (unresolved) until
		// resolveIDs fills them in.
		MarkOfGraceItem:    -1,
		PyramidTopItem:     -1,
		CrystalShardItem:   -1,
		MithrilGrappleItem: -1,
		StickItem:          -1,
		GraceNPC:           -1,
		TrainerNPC:         -1,
	}
	if defs != nil {
		t.resolveIDs(defs)
		t.resolveObjectNames(defs)
	}
	t.buildIndexes()
	t.computeLapBonuses()
	t.compileShortcuts()
	return t
}

// resolveIDs resolves the named item/NPC ids against the cache.
// The gameval names were confirmed against the real rev-242
// cache by a temp probe (deleted after use; the §1.7 ids):
//   - "grace" -> Mark of Grace 11849 (the gameval is "grace",
//     not "mark_of_grace")
//   - "agility_pyramid_gold_pyramid" -> Pyramid top 6970
//   - "prif_crystal_shard" -> crystal shard 23962 (the live
//     cache resolves the name to 23962, not 7030)
//   - "xbows_grapple_tip_bolt_mithril_rope" -> mith grapple 9419
//     (9418 is the untipped "xbows_grapple_tip_bolt_mithril" —
//     resolving by gameval avoids the display-name trap the
//     §1.7 probe found: "Mith grapple" first matches 9418)
//   - "waa_stick" -> stick 4179
//   - "rooftops_grace" -> Grace 5919
//   - "werewolf_trainer_stick" -> Agility Trainer 5927
//
// Every miss is listed in the returned error (fail closed with
// every missing gameval listed, as other loaders do); the ids
// stay -1 and the handlers degrade.
func (t *Tables) resolveIDs(defs *cache.CacheDefinitions) {
	var missing []string
	resolveObj := func(name string, dst *int) {
		if id, ok, _ := defs.GetObjId(name); ok {
			*dst = id
			return
		}
		missing = append(missing, "obj:"+name)
	}
	resolveNPC := func(name string, dst *int) {
		if id, ok, _ := defs.GetNpcId(name); ok {
			*dst = id
			return
		}
		missing = append(missing, "npc:"+name)
	}
	resolveObj("grace", &t.MarkOfGraceItem)
	resolveObj("agility_pyramid_gold_pyramid", &t.PyramidTopItem)
	resolveObj("prif_crystal_shard", &t.CrystalShardItem)
	resolveObj("xbows_grapple_tip_bolt_mithril_rope", &t.MithrilGrappleItem)
	resolveObj("waa_stick", &t.StickItem)
	resolveNPC("rooftops_grace", &t.GraceNPC)
	resolveNPC("werewolf_trainer_stick", &t.TrainerNPC)
	if len(missing) > 0 {
		t.resolveErr = missing
	}
}

// resolveObjectNames builds the indexed-loc-id -> cache-name map
// for option interactions (registerOptionInteractions matches by
// name). Only ids indexed in ByObject are kept.
func (t *Tables) resolveObjectNames(defs *cache.CacheDefinitions) {
	names, err := defs.GetLocNames()
	if err != nil {
		return
	}
	indexed := map[int]bool{}
	for _, c := range t.Courses {
		if c == nil {
			continue
		}
		for _, o := range c.Obstacles {
			if o == nil {
				continue
			}
			for _, id := range o.ObjectIDs {
				indexed[id] = true
			}
		}
	}
	for _, s := range t.Shortcuts {
		if s == nil {
			continue
		}
		for _, id := range s.ObjectIDs {
			indexed[id] = true
		}
	}
	t.ObjectNames = map[int]string{}
	for id := range indexed {
		if name, ok := names[id]; ok && name != "" && name != "null" {
			t.ObjectNames[id] = name
		}
	}
}

// buildIndexes builds the lookup maps from the literal tables.
func (t *Tables) buildIndexes() {
	t.ByObject = map[int][]*obstacleEntry{}
	t.ByTile = map[game.Location][]*obstacleEntry{}
	t.ByNPC = map[string][]*obstacleEntry{}
	t.ByShortcutObject = map[int][]*shortcutEntry{}
	for _, c := range t.Courses {
		if c == nil {
			continue
		}
		for _, o := range c.Obstacles {
			if o == nil {
				continue
			}
			for _, id := range o.ObjectIDs {
				t.ByObject[id] = append(t.ByObject[id], o)
			}
			// ByTile holds only true tile obstacles: entries
			// with an At tile and NO object ids and NO NPC
			// name (the Pyramid stone blocks, one entry per
			// tile). Course obstacles with an At tile (the
			// Barbarian walls, Prifddinas portals) are object
			// obstacles and must not be stepped on by tile.
			if o.At != nil && len(o.ObjectIDs) == 0 && o.NPCName == "" {
				t.ByTile[*o.At] = append(t.ByTile[*o.At], o)
			}
			if o.NPCName != "" {
				t.ByNPC[o.NPCName] = append(t.ByNPC[o.NPCName], o)
			}
		}
	}
	for _, s := range t.Shortcuts {
		if s == nil {
			continue
		}
		for _, id := range s.ObjectIDs {
			t.ByShortcutObject[id] = append(t.ByShortcutObject[id], s)
		}
	}
}

// computeLapBonuses fills course.LapBonusTenths with the TS
// per-index-MAX rule (Agility.plugin.js:96-115): obstacleXp is
// the MAX XPtenths over obstacles sharing an index (doorway
// XPtenths 0 counts as 0); a course sharing another's progress
// adds the shared course's obstacleXp for indexes <=
// SharesThrough; lapBonus = max(0, LapXPtenths - sum). Expected:
// Gnome 500, Barbarian 463, Ape Atoll 3000, Wilderness 4989,
// every other course 0 (Pyramid's LapXPtenths is 0).
func (t *Tables) computeLapBonuses() {
	indexMax := map[*course]map[int]int{}
	for _, c := range t.Courses {
		if c == nil {
			continue
		}
		m := map[int]int{}
		for _, o := range c.Obstacles {
			if o == nil || o.Index == 0 {
				continue
			}
			if o.XPtenths > m[o.Index] {
				m[o.Index] = o.XPtenths
			}
		}
		indexMax[c] = m
	}
	byKey := map[string]*course{}
	for _, c := range t.Courses {
		if c != nil {
			byKey[c.Key] = c
		}
	}
	for _, c := range t.Courses {
		if c == nil {
			continue
		}
		total := 0
		for _, xp := range indexMax[c] {
			total += xp
		}
		if c.SharesWith != "" {
			if shared, ok := byKey[c.SharesWith]; ok {
				for idx, xp := range indexMax[shared] {
					if idx <= c.SharesThrough {
						total += xp
					}
				}
			}
		}
		if c.LapXPtenths > total {
			c.LapBonusTenths = c.LapXPtenths - total
		} else {
			c.LapBonusTenths = 0
		}
	}
}

// compileShortcuts compiles every shortcut once at load and
// caches the compiled forms by entry pointer for the attempt
// flow. A strict-load failure is recorded, not raised
// (LoadFromCache never fails); the attempt flow treats a
// missing compiled form as no obstacle.
func (t *Tables) compileShortcuts() {
	compiled, err := CompileAllShortcuts()
	if err != nil {
		t.ShortcutCompileErr = err
		return
	}
	t.CompiledShortcuts = map[*shortcutEntry]*compiledShortcut{}
	for _, c := range compiled {
		if c != nil && c.Entry != nil {
			t.CompiledShortcuts[c.Entry] = c
		}
	}
}
