// CraftingSpells tables: the cache resolution the
// onSpellOnObject handler reads at event time
// (Data.CraftingSpells.js itemId/runes resolution plus
// ChargeOrbs.CraftingSpells.js getSpellName /
// getDefinition().getName() lookups), loaded over the
// rev-242 cache at boot (the farming tables precedent:
// the tables carry the defs the name lookups read).
//
// Load validates the transcribed tables against the
// cache and fails closed listing every mismatch: each
// spell's widget id (getSpellByName), each item id's
// display name, and the four obelisk locs (exactly the
// transcribed ids carry those names). The spell rows
// themselves stay the transcribed literals in
// chargeorbs.go / lunar.go — the cache agrees with them
// (probe-verified), and Load proves it at boot.
package craftingspells

import (
	"errors"
	"fmt"
	"strings"

	"osrs-go-server/internal/cache"
)

// Tables is the loaded CraftingSpells cache resolution:
// the defs the event-time lookups read, the resolved
// spell widgets by lower-cased name, and the obelisk loc
// ids by name. Read-only after Load.
type Tables struct {
	defs *cache.CacheDefinitions

	// SpellWidgets maps each spell's lower-cased name to
	// its cache widget id.
	SpellWidgets map[string]int
	// ObeliskLocs maps each obelisk name to its loc ids
	// in id order.
	ObeliskLocs map[string][]int
}

// expectedItemNames are the cache display names of every
// transcribed item id, for Load validation (probe run
// 2026-12-06 against rev 242).
var expectedItemNames = map[int]string{
	567: "Unpowered orb", 571: "Water orb", 575: "Earth orb", 569: "Fire orb", 573: "Air orb",
	554: "Fire rune", 555: "Water rune", 556: "Air rune", 557: "Earth rune",
	561: "Nature rune", 564: "Cosmic rune", 9075: "Astral rune",
	1779: "Flax", 1777: "Bow string",
	1739: "Cowhide", 1741: "Leather", 6287: "Snake hide", 6289: "Snakeskin", 7801: "Snake hide",
	1753: "Green dragonhide", 1745: "Green dragon leather",
	1751: "Blue dragonhide", 2505: "Blue dragon leather",
	1749: "Red dragonhide", 2507: "Red dragon leather",
	1747: "Black dragonhide", 2509: "Black dragon leather",
	1783: "Bucket of sand", 1775: "Molten glass", 1781: "Soda ash",
	401: "Seaweed", 10978: "Swamp weed", 21504: "Giant seaweed",
}

// LoadFromCache loads the tables over the loaded cache
// definitions, failing closed with every mismatch listed
// (the ralosrise Load shape).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, errors.New("craftingspells: nil cache definitions")
	}
	var missing []string
	t := &Tables{
		defs:         defs,
		SpellWidgets: make(map[string]int),
		ObeliskLocs:  make(map[string][]int),
	}
	spells := append(append([]craftSpell{}, orbSpells...), lunarSpells...)
	for i := range spells {
		spell := &spells[i]
		ref, ok := defs.GetSpellByName(spell.name)
		if !ok {
			missing = append(missing, fmt.Sprintf("spell %q: unknown cache spell", spell.name))
			continue
		}
		if ref.WidgetID != spell.spellID {
			missing = append(missing, fmt.Sprintf("spell %q: cache widget %d, transcribed %d", spell.name, ref.WidgetID, spell.spellID))
			continue
		}
		t.SpellWidgets[spellKey(spell.name)] = ref.WidgetID
		// The cache's level and runes agree with the
		// transcribed row (the Charge Orb cache rows also
		// list the unpowered orb, which TS keeps out of
		// the rune cost — chargeorbs.go).
		if req, ok := defs.GetSpellRequirements(spell.name); ok {
			if req.Level != spell.level {
				missing = append(missing, fmt.Sprintf("spell %q: cache level %d, transcribed %d", spell.name, req.Level, spell.level))
			}
			cacheRunes := make(map[int]int, len(req.Runes))
			for _, r := range req.Runes {
				cacheRunes[r.ID] += r.Amount
			}
			for _, r := range spell.runes {
				if cacheRunes[r[0]] != r[1] {
					missing = append(missing, fmt.Sprintf("spell %q: cache rune %d x%d, transcribed x%d", spell.name, r[0], cacheRunes[r[0]], r[1]))
				}
			}
		}
	}
	for id, want := range expectedItemNames {
		item := defs.GetItem(id)
		if item == nil || item.Name != want {
			got := "<nil>"
			if item != nil {
				got = item.Name
			}
			missing = append(missing, fmt.Sprintf("item %d: cache name %q, transcribed %q", id, got, want))
		}
	}
	// The obelisk locs: scan the object registry for the
	// four names and prove the transcribed ids are the
	// ones carrying them.
	wantObelisks := make(map[string]bool, len(orbSpells))
	for i := range orbSpells {
		wantObelisks[orbSpells[i].obelisk] = true
	}
	count := defs.GetBaseCounts().Objects
	for id := 0; id < count; id++ {
		def := defs.GetObject(id)
		if def != nil && wantObelisks[def.Name] {
			t.ObeliskLocs[def.Name] = append(t.ObeliskLocs[def.Name], id)
		}
	}
	for name := range wantObelisks {
		ids := t.ObeliskLocs[name]
		if len(ids) == 0 {
			missing = append(missing, fmt.Sprintf("obelisk %q: no loc carries the name", name))
			continue
		}
		for _, id := range ids {
			if obeliskLocIDs[id] != name {
				missing = append(missing, fmt.Sprintf("obelisk %q: loc %d not in the transcribed set", name, id))
			}
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("craftingspells: cache disagrees with the transcribed tables: %s", strings.Join(missing, "; "))
	}
	return t, nil
}
