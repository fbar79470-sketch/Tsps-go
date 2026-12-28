// Package prayerunlocks holds the PrayerUnlocks tables:
// the scroll rows of PrayerUnlocks.plugin.js (scrolls()
// :74-83, upgradeScrolls() :92-101) at upstream commit
// bfd81e3, transcribed with per-row citations and resolved
// against the cache at load time (the prayer tables
// precedent). TS reads its ids from ItemIdentifiers
// constants and literal varbit/seq numbers; Go resolves
// the obj/seq/spotanim/varbit gamevals through a Resolver
// instead — LoadFromCache adapts *cache.CacheDefinitions,
// so a name the cache does not know fails the load with
// the exact name listed. The one exception is a scroll's
// obj id: when its gameval does not resolve, Load falls
// back to the cited ItemIdentifiers constant (the TS
// source of the id) and records the fallback in
// Tables.Fallbacks. In rev 242 every gameval resolves
// (probed 2026-12-05: the raids scrolls are
// raids_prayerscroll*), so no fallback triggers.
//
// Values are transcribed, not imported verbatim: no data
// file is copied into the repo (transcription + cache
// resolution, the Phase 33 precedent). The round-trip
// test pins every transcribed value to the upstream
// numbers, and the real-cache test pins every resolved
// id to its ItemIdentifiers / literal citation.
package prayerunlocks

import (
	"errors"
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Persisted attribute keys (PrayerUnlocks.plugin.js:25-27
// for the locking scrolls; PrayerHandler.ts:51-52 for the
// upgrades). The core persist seed already registers the
// first three keys (persist/attributes.go); the two
// upgrade keys are registered only by this plugin's
// PersistAttribute calls, which are therefore
// load-bearing for Deadeye / Mystic Vigour persistence.
const (
	// PreserveUnlockedAttribute is
	// "prayer:preserve-unlocked".
	PreserveUnlockedAttribute = "prayer:preserve-unlocked"
	// RigourUnlockedAttribute is "prayer:rigour-unlocked".
	RigourUnlockedAttribute = "prayer:rigour-unlocked"
	// AuguryUnlockedAttribute is "prayer:augury-unlocked".
	AuguryUnlockedAttribute = "prayer:augury-unlocked"
	// DeadeyeUnlockedAttribute is
	// "prayer:deadeye-unlocked"
	// (PrayerHandler.DEADEYE_UNLOCKED_ATTRIBUTE).
	DeadeyeUnlockedAttribute = "prayer:deadeye-unlocked"
	// MysticVigourUnlockedAttribute is
	// "prayer:mystic-vigour-unlocked"
	// (PrayerHandler.MYSTIC_VIGOUR_UNLOCKED_ATTRIBUTE).
	MysticVigourUnlockedAttribute = "prayer:mystic-vigour-unlocked"
)

// KingsRansomKey is the quest key the King's Ransom gate
// asks about (KINGS_RANSOM_KEY, PrayerUnlocks.plugin.js:38).
const KingsRansomKey = "kings_ransom"

// KnightWavesComplete is the kr_knightwaves_state varbit
// value that reveals Chivalry and Piety
// (KNIGHT_WAVES_COMPLETE, PrayerUnlocks.plugin.js:36).
const KnightWavesComplete = 8

// knightWavesVarbitGameval names the shared Chivalry /
// Piety reveal varbit (KNIGHT_WAVES_STATE_VARBIT 3909,
// PrayerUnlocks.plugin.js:35; rev-242 gameval
// kr_knightwaves_state).
const knightWavesVarbitGameval = "kr_knightwaves_state"

// knightWavesVarbitFallback is the TS literal for the
// Knight Waves varbit, used only by the no-cache default
// tables.
const knightWavesVarbitFallback = 3909

// scrollDef is one transcribed scroll row: the gamevals
// Load resolves, the static behaviour fields, and the
// cited ItemIdentifiers fallback for the obj id.
type scrollDef struct {
	// objGameval is the scroll item's obj gameval.
	objGameval string
	// fallbackItemID is the ItemIdentifiers constant TS
	// reads the id from (elvarg/util/ItemIdentifiers.ts).
	fallbackItemID int
	// itemName is the cache display name the Read hook
	// registers under (SCROLL_ITEM_NAMES,
	// PrayerUnlocks.plugin.js:279-282).
	itemName string
	// prayer is the prayer id the scroll teaches: the
	// locked prayer itself, or the book slot an upgrade
	// stands in (Eagle Eye / Mystic Might).
	prayer int
	// name is the taught prayer's display name
	// ("Mystic Vigour" — capital V — in messages).
	name string
	// prompt overrides name in the Learn prompt label
	// when set ("Mystic vigour", lowercase v).
	prompt string
	// attribute is the persisted unlock attribute.
	attribute string
	// varbitGameval names the client unlock varbit.
	varbitGameval string
	// varbitFallback is the TS literal varbit id, used
	// only by the no-cache default tables.
	varbitFallback int
	// upgrades marks a slot upgrade (Deadeye / Mystic
	// Vigour): the slot prayer stays usable without it,
	// and a bypass never counts for it.
	upgrades bool
	// readLevel is the Prayer level reading needs
	// (upgrades only; 0 = any level).
	readLevel int
	// seqGameval / spotanimGameval name the learned
	// feedback animation and graphic (upgrades only).
	seqGameval      string
	spotanimGameval string
	// seqFallback / spotanimFallback are the TS literal
	// learned seq/spotanim ids (upgrades only), used
	// only by the no-cache default tables.
	seqFallback      int
	spotanimFallback int
}

// scrollDefs is the transcribed scrolls() table
// (PrayerUnlocks.plugin.js:74-101), in TS order:
// Preserve, Rigour, Augury, then the two upgrades.
var scrollDefs = []scrollDef{
	// PrayerUnlocks.plugin.js:77-78 — Torn prayer scroll
	// (ItemIdentifiers.TORN_PRAYER_SCROLL 21047,
	// ItemIdentifiers.ts:19394) teaches Preserve
	// (PrayerData.PRESERVE); varbit 5453 (:29).
	{
		objGameval: "raids_prayerscroll_preserve", fallbackItemID: 21047,
		itemName: "Torn prayer scroll",
		prayer:   game.PrayerPreserve, name: "Preserve",
		attribute:      PreserveUnlockedAttribute,
		varbitGameval:  "prayer_preserve_unlocked",
		varbitFallback: 5453,
	},
	// PrayerUnlocks.plugin.js:79-80 — Dexterous prayer
	// scroll (ItemIdentifiers.DEXTEROUS_PRAYER_SCROLL
	// 21034, ItemIdentifiers.ts:19381) teaches Rigour;
	// varbit 5451 (:30).
	{
		objGameval: "raids_prayerscroll", fallbackItemID: 21034,
		itemName: "Dexterous prayer scroll",
		prayer:   game.PrayerRigour, name: "Rigour",
		attribute:      RigourUnlockedAttribute,
		varbitGameval:  "prayer_rigour_unlocked",
		varbitFallback: 5451,
	},
	// PrayerUnlocks.plugin.js:81-82 — Arcane prayer
	// scroll (ItemIdentifiers.ARCANE_PRAYER_SCROLL
	// 21079, ItemIdentifiers.ts:19426) teaches Augury;
	// varbit 5452 (:31).
	{
		objGameval: "raids_prayerscroll_augury", fallbackItemID: 21079,
		itemName: "Arcane prayer scroll",
		prayer:   game.PrayerAugury, name: "Augury",
		attribute:      AuguryUnlockedAttribute,
		varbitGameval:  "prayer_augury_unlocked",
		varbitFallback: 5452,
	},
	// PrayerUnlocks.plugin.js:96-98 — Deadeye prayer
	// scroll (ItemIdentifiers.DEADEYE_PRAYER_SCROLL
	// 30626, ItemIdentifiers.ts:28437) upgrades Eagle
	// Eye; read level 62; learned seq 12019 / spotanim
	// 3228; unlock varbit 16097 (:32). The upgrade's
	// own glow varbit (16090) and level live in core
	// (PrayerHandler.ts:59-65; Go combat_prayer.go
	// prayerUpgrades) and are not restated here.
	{
		objGameval: "deadeye_prayer_scroll", fallbackItemID: 30626,
		itemName: "Deadeye prayer scroll",
		prayer:   game.PrayerEagleEye, name: "Deadeye",
		attribute:      DeadeyeUnlockedAttribute,
		varbitGameval:  "prayer_deadeye_unlocked",
		varbitFallback: 16097,
		upgrades:       true, readLevel: 62,
		seqGameval:       "human_male_prayer_scroll_read_01_deadeye",
		spotanimGameval:  "vfx_human_prayer_scroll_read_01_deadeye",
		seqFallback:      12019,
		spotanimFallback: 3228,
	},
	// PrayerUnlocks.plugin.js:99-100 — Mystic vigour
	// prayer scroll
	// (ItemIdentifiers.MYSTIC_VIGOUR_PRAYER_SCROLL
	// 30627, ItemIdentifiers.ts:28438) upgrades Mystic
	// Might; prompt label "Mystic vigour"; read level
	// 63; learned seq 12020 / spotanim 3229; unlock
	// varbit 16098 (:33).
	{
		objGameval: "mystic_vigour_prayer_scroll", fallbackItemID: 30627,
		itemName: "Mystic vigour prayer scroll",
		prayer:   game.PrayerMysticMight, name: "Mystic Vigour",
		prompt:         "Mystic vigour",
		attribute:      MysticVigourUnlockedAttribute,
		varbitGameval:  "prayer_mystic_vigour_unlocked",
		varbitFallback: 16098,
		upgrades:       true, readLevel: 63,
		seqGameval:       "human_male_prayer_scroll_read_01_mystic_vigour",
		spotanimGameval:  "vfx_human_prayer_scroll_read_02_mystic_vigour",
		seqFallback:      12020,
		spotanimFallback: 3229,
	},
}

// ScrollRow is one resolved scroll row: the scroll item,
// the prayer it teaches (or the slot it upgrades), its
// unlock attribute and client varbit, and — for upgrades
// — the read level and learned feedback ids. Read-only
// after Load.
type ScrollRow struct {
	// ItemID is the resolved scroll item id.
	ItemID int
	// ItemName is the cache display name ("Dexterous
	// prayer scroll").
	ItemName string
	// Prayer is the prayer id: the locked prayer, or
	// the upgraded slot (Eagle Eye / Mystic Might).
	Prayer int
	// Name is the taught prayer's display name.
	Name string
	// PromptLabel is the Learn prompt's name part:
	// Prompt when set, else Name ("Mystic vigour").
	PromptLabel string
	// Attribute is the persisted unlock attribute.
	Attribute string
	// Varbit is the resolved client unlock varbit.
	Varbit int
	// Upgrades marks a slot upgrade.
	Upgrades bool
	// ReadLevel is the Prayer level reading needs
	// (upgrades only; 0 = any level).
	ReadLevel int
	// Seq / Spotanim are the learned feedback ids
	// (upgrades only; 0 for locking scrolls).
	Seq      int
	Spotanim int
}

// Resolver resolves the gamevals PrayerUnlocks needs,
// the Go form of CacheDefinitions.getObjId / getSeqId /
// getSpotanimId / getVarbitId.
type Resolver interface {
	ObjID(name string) (int, bool, error)
	SeqID(name string) (int, bool, error)
	SpotanimID(name string) (int, bool, error)
	VarbitID(name string) (int, bool, error)
}

// cacheResolver adapts *cache.CacheDefinitions to
// Resolver.
type cacheResolver struct{ defs *cache.CacheDefinitions }

func (r cacheResolver) ObjID(name string) (int, bool, error) { return r.defs.GetObjId(name) }
func (r cacheResolver) SeqID(name string) (int, bool, error) { return r.defs.GetSeqId(name) }
func (r cacheResolver) SpotanimID(name string) (int, bool, error) {
	return r.defs.GetSpotanimId(name)
}
func (r cacheResolver) VarbitID(name string) (int, bool, error) { return r.defs.GetVarbitId(name) }

// Tables is the loaded PrayerUnlocks data: the resolved
// scroll rows in TS order and the Knight Waves varbit.
// Read-only after Load.
type Tables struct {
	// Scrolls is the resolved rows, in TS scrolls()
	// order.
	Scrolls []ScrollRow
	// KnightWavesVarbit is the resolved
	// kr_knightwaves_state varbit.
	KnightWavesVarbit int
	// Fallbacks names the obj gamevals that did not
	// resolve and fell back to their ItemIdentifiers
	// constants (empty when the cache knows every
	// scroll, as rev 242 does).
	Fallbacks []string

	byItem          map[int]*ScrollRow
	byLockingPrayer map[int]*ScrollRow
}

// ScrollFor returns the scroll row for an exact item id,
// or nil (TS scrollFor, PrayerUnlocks.plugin.js:98-100:
// exact id match, so a noted scroll — a different id —
// finds nothing and its Read falls through, the noted
// parity the cache confirms: noted forms carry no Read
// action). A nil Tables answers nil.
func (t *Tables) ScrollFor(itemID int) *ScrollRow {
	if t == nil {
		return nil
	}
	return t.byItem[itemID]
}

// LockingScroll returns the scroll that locks prayer
// until read, or nil (TS lockingScroll,
// PrayerUnlocks.plugin.js:93-96: upgrades never lock
// their slot). A nil Tables answers nil.
func (t *Tables) LockingScroll(prayer int) *ScrollRow {
	if t == nil {
		return nil
	}
	return t.byLockingPrayer[prayer]
}

// LoadFromCache loads the tables over the loaded cache
// definitions (the prayer LoadFromCache shape).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, errors.New("prayerunlocks: nil cache definitions")
	}
	return Load(cacheResolver{defs: defs})
}

// Load resolves every transcribed gameval through r and
// returns the tables. A varbit, seq or spotanim gameval
// that does not resolve fails the load with every
// missing name listed (the prayer resolver shape). An
// obj gameval that does not resolve falls back to the
// scroll's cited ItemIdentifiers constant instead — the
// id TS itself reads — and is recorded in
// Tables.Fallbacks; a duplicate resolved item id also
// fails the load, since scrollFor keys on exact ids.
func Load(r Resolver) (*Tables, error) {
	if r == nil {
		return nil, errors.New("prayerunlocks: nil id resolver")
	}
	var missing []string
	var fallbacks []string
	resolve := func(kind, name string, lookup func(string) (int, bool, error)) (int, bool) {
		id, ok, err := lookup(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("%s %q: %v", kind, name, err))
			return 0, false
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("%s %q: unknown gameval", kind, name))
			return 0, false
		}
		return id, true
	}
	rows := make([]ScrollRow, 0, len(scrollDefs))
	seen := make(map[int]string, len(scrollDefs))
	for _, def := range scrollDefs {
		row := ScrollRow{
			ItemName:  def.itemName,
			Prayer:    def.prayer,
			Name:      def.name,
			Attribute: def.attribute,
			Upgrades:  def.upgrades,
			ReadLevel: def.readLevel,
		}
		row.PromptLabel = def.prompt
		if row.PromptLabel == "" {
			row.PromptLabel = def.name
		}
		if id, ok, err := r.ObjID(def.objGameval); err == nil && ok {
			row.ItemID = id
		} else {
			// The ItemIdentifiers fallback (see the
			// package comment): TS reads the id from
			// the constant, so the scroll stays
			// readable; the miss is recorded, not
			// fatal.
			row.ItemID = def.fallbackItemID
			fallbacks = append(fallbacks, def.objGameval)
		}
		if prev, dup := seen[row.ItemID]; dup {
			missing = append(missing, fmt.Sprintf("obj %q: item id %d also resolved for %q", def.objGameval, row.ItemID, prev))
		}
		seen[row.ItemID] = def.objGameval
		if id, ok := resolve("varbit", def.varbitGameval, r.VarbitID); ok {
			row.Varbit = id
		}
		if def.upgrades {
			if id, ok := resolve("seq", def.seqGameval, r.SeqID); ok {
				row.Seq = id
			}
			if id, ok := resolve("spotanim", def.spotanimGameval, r.SpotanimID); ok {
				row.Spotanim = id
			}
		}
		rows = append(rows, row)
	}
	knightWavesVarbit, _ := resolve("varbit", knightWavesVarbitGameval, r.VarbitID)
	if len(missing) > 0 {
		return nil, fmt.Errorf("prayerunlocks: unresolved gamevals: %v", missing)
	}
	return buildTables(rows, knightWavesVarbit, fallbacks), nil
}

// buildTables indexes resolved rows for the exact-id and
// locking-prayer lookups.
func buildTables(rows []ScrollRow, knightWavesVarbit int, fallbacks []string) *Tables {
	t := &Tables{
		Scrolls:           rows,
		KnightWavesVarbit: knightWavesVarbit,
		Fallbacks:         fallbacks,
		byItem:            make(map[int]*ScrollRow, len(rows)),
		byLockingPrayer:   make(map[int]*ScrollRow, len(rows)),
	}
	for i := range t.Scrolls {
		row := &t.Scrolls[i]
		t.byItem[row.ItemID] = row
		if !row.Upgrades {
			t.byLockingPrayer[row.Prayer] = row
		}
	}
	return t
}

// defaultTables builds the tables from the cited TS
// constants (ItemIdentifiers ids, literal varbit / seq /
// spotanim numbers) without a cache. The plugin uses it
// when no cache-resolved tables are installed (NoCache
// mode): TS itself reads only these constants, so the
// gate, sync and unlock paths stay fully faithful with
// no cache at all — only the name-matched Read hooks
// degrade, as every named hook does without item
// definitions. Production installs LoadFromCache's
// tables before hub Load, which replace these.
func defaultTables() *Tables {
	rows := make([]ScrollRow, 0, len(scrollDefs))
	for _, def := range scrollDefs {
		row := ScrollRow{
			ItemID:    def.fallbackItemID,
			ItemName:  def.itemName,
			Prayer:    def.prayer,
			Name:      def.name,
			Attribute: def.attribute,
			Varbit:    def.varbitFallback,
			Upgrades:  def.upgrades,
			ReadLevel: def.readLevel,
			Seq:       def.seqFallback,
			Spotanim:  def.spotanimFallback,
		}
		row.PromptLabel = def.prompt
		if row.PromptLabel == "" {
			row.PromptLabel = def.name
		}
		rows = append(rows, row)
	}
	return buildTables(rows, knightWavesVarbitFallback, nil)
}
