// The BoneAltars tables: server/plugins/skills/data/
// bone-altars.json (23 lines) at upstream commit bfd81e3,
// transcribed with per-value citations and resolved against
// the cache at load time (the tables.go precedent). Ids are
// never hardcoded: the seq, spotanim, loc and obj gamevals
// resolve through a BoneAltarsResolver — LoadBoneAltarsFromCache
// adapts *cache.CacheDefinitions, so a name the cache does
// not know fails the load with the exact name listed. The
// JSON file is not copied into the repo (transcription +
// cache resolution, the Phase 33 precedent); the round-trip
// test pins every transcribed value to the JSON's.

package prayer

import (
	"errors"
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// The transcribed bone-altars.json values, in file order.
const (
	// boneAltarsSeqGameval is the offering animation's seq
	// gameval (bone-altars.json:3).
	boneAltarsSeqGameval = "human_bone_sacrifice"
	// boneAltarsSpotanimGameval is the offering graphic's
	// spotanim gameval (bone-altars.json:4).
	boneAltarsSpotanimGameval = "poh_bone_sacrifice"
	// boneAltarsSoundID is the offering sound id
	// (bone-altars.json:5; a raw synth id, not a gameval).
	boneAltarsSoundID = 958
	// boneAltarsIntervalTicks is the ticks between repeated
	// offerings (bone-altars.json:6).
	boneAltarsIntervalTicks = 4
	// boneAltarsMessage is the offering spam line
	// (bone-altars.json:7).
	boneAltarsMessage = "The gods accept your offering."
	// boneAltarsZealotChancePerPiece is the Zealot's robes
	// keep chance per worn piece (bone-altars.json:10).
	boneAltarsZealotChancePerPiece = 0.0125
	// zealotSetText is the full Zealot's robes set-text enum
	// id in the equipment effects panel
	// (BoneAltars.plugin.js:81-82, ZEALOT_SET_TEXT).
	zealotSetText = 27
)

// boneAltarsZealotPieces is the Zealot's robes obj gamevals
// (bone-altars.json:9), in file order.
var boneAltarsZealotPieces = []string{
	"shades_prayer_helm",
	"shades_prayer_top",
	"shades_prayer_bottom",
	"shades_prayer_boots",
}

// boneAltarsAltarRow is one transcribed altar row of
// bone-altars.json's "altars" array (lines 12-22): the loc
// gameval, the exact tile it stands on, its XP scale, and
// its spare chance + message.
type boneAltarsAltarRow struct {
	Name         string
	Loc          string
	X, Y, Z      int
	XPScale      float64
	SpareChance  float64
	SpareMessage string
}

// boneAltarsAltarRows is the transcribed "altars" array, in
// file order.
var boneAltarsAltarRows = []boneAltarsAltarRow{
	// bone-altars.json:13-21 — the Western Chaos Altar:
	// chaosaltar at (2947, 3820, 0), xpScale 3.5,
	// spareChance 0.5.
	{
		Name: "Chaos altar", Loc: "chaosaltar",
		X: 2947, Y: 3820, Z: 0,
		XPScale: 3.5, SpareChance: 0.5,
		SpareMessage: "The Dark Lord spares your sacrifice but still rewards you for your efforts.",
	},
}

// BoneAltarsResolver resolves the gamevals BoneAltars
// needs, the Go form of CacheDefinitions.getSeqId /
// getSpotanimId / getLocId / getObjId (BoneAltars.plugin.js
// resolved(), :27-47).
type BoneAltarsResolver interface {
	SeqID(name string) (int, bool, error)
	SpotanimID(name string) (int, bool, error)
	LocID(name string) (int, bool, error)
	ObjID(name string) (int, bool, error)
}

// boneAltarsCacheResolver adapts *cache.CacheDefinitions to
// BoneAltarsResolver.
type boneAltarsCacheResolver struct{ defs *cache.CacheDefinitions }

func (r boneAltarsCacheResolver) SeqID(name string) (int, bool, error) {
	return r.defs.GetSeqId(name)
}
func (r boneAltarsCacheResolver) SpotanimID(name string) (int, bool, error) {
	return r.defs.GetSpotanimId(name)
}
func (r boneAltarsCacheResolver) LocID(name string) (int, bool, error) {
	return r.defs.GetLocId(name)
}
func (r boneAltarsCacheResolver) ObjID(name string) (int, bool, error) {
	return r.defs.GetObjId(name)
}

// BoneAltarsTables is the loaded BoneAltars data: the
// resolved offering seq/spotanim ids, the sound, repeat
// interval and message, the Zealot's robes ids + per-piece
// chance, and the data altars keyed by strict loc id + tile.
// Read-only after load.
type BoneAltarsTables struct {
	// SeqID is the resolved human_bone_sacrifice seq id.
	SeqID int
	// SpotanimID is the resolved poh_bone_sacrifice
	// spotanim id.
	SpotanimID int
	// SoundID is the offering sound id (958).
	SoundID int
	// IntervalTicks is the ticks between repeated offerings
	// (4, before the skills:action-interval query).
	IntervalTicks int
	// Message is the offering spam line.
	Message string
	// ZealotIDs is the resolved Zealot's robes obj ids.
	ZealotIDs map[int]bool
	// ZealotPieceCount is how many pieces the full set has
	// (the equipment-effects set text needs all of them).
	ZealotPieceCount int
	// ZealotChancePerPiece is the robes' keep chance per
	// worn piece (0.0125).
	ZealotChancePerPiece float64
	// Altars is the resolved data altars.
	Altars []boneAltarsAltar
}

// boneAltarsAltar is one resolved data altar: its loc id and
// exact tile, and the BoneAltar the offering loop runs on
// (the dataBlessing closure, BoneAltars.plugin.js:110-112:
// the row's XP scale with the file's message).
type boneAltarsAltar struct {
	id       int
	location game.Location
	altar    *BoneAltar
}

// altarAt returns the data altar standing at exactly this
// loc id + tile, or nil (altarAt, BoneAltars.plugin.js:
// 50-53: the match is strict — the same loc elsewhere does
// not take bones). A nil tables answers nil.
func (t *BoneAltarsTables) altarAt(objectID int, location game.Location) *BoneAltar {
	if t == nil {
		return nil
	}
	for i := range t.Altars {
		row := &t.Altars[i]
		if row.id == objectID && row.location.Equals(location) {
			return row.altar
		}
	}
	return nil
}

// LoadBoneAltarsFromCache loads the BoneAltars tables over
// the loaded cache definitions (the LoadFromCache shape).
func LoadBoneAltarsFromCache(defs *cache.CacheDefinitions) (*BoneAltarsTables, error) {
	if defs == nil {
		return nil, errors.New("prayer: nil cache definitions")
	}
	return LoadBoneAltars(boneAltarsCacheResolver{defs: defs})
}

// LoadBoneAltars resolves every transcribed gameval through
// r and returns the tables, failing closed with every
// missing name listed (the tables.go resolver shape; TS
// resolved() throws on the first unknown name).
func LoadBoneAltars(r BoneAltarsResolver) (*BoneAltarsTables, error) {
	if r == nil {
		return nil, errors.New("prayer: nil bone altars resolver")
	}
	var missing []string
	resolve := func(kind, name string, lookup func(string) (int, bool, error)) int {
		id, ok, err := lookup(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("%s %q: %v", kind, name, err))
			return 0
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("%s %q: unknown gameval", kind, name))
			return 0
		}
		return id
	}
	t := &BoneAltarsTables{
		SoundID:              boneAltarsSoundID,
		IntervalTicks:        boneAltarsIntervalTicks,
		Message:              boneAltarsMessage,
		ZealotIDs:            make(map[int]bool, len(boneAltarsZealotPieces)),
		ZealotPieceCount:     len(boneAltarsZealotPieces),
		ZealotChancePerPiece: boneAltarsZealotChancePerPiece,
	}
	t.SeqID = resolve("seq", boneAltarsSeqGameval, r.SeqID)
	t.SpotanimID = resolve("spotanim", boneAltarsSpotanimGameval, r.SpotanimID)
	for _, piece := range boneAltarsZealotPieces {
		if id := resolve("obj", piece, r.ObjID); id > 0 {
			t.ZealotIDs[id] = true
		}
	}
	for _, row := range boneAltarsAltarRows {
		id := resolve("loc", row.Loc, r.LocID)
		scale := row.XPScale
		t.Altars = append(t.Altars, boneAltarsAltar{
			id:       id,
			location: game.Location{X: row.X, Y: row.Y, Z: row.Z},
			altar: &BoneAltar{
				// dataBlessing (BoneAltars.plugin.js:110-112):
				// the row's scale of the burying XP with the
				// file's message. Go's tenths truncation
				// drops the fraction TS keeps (see Blessing).
				Blessing: func(bone *BoneRow) *Blessing {
					return &Blessing{Scale: scale, Message: boneAltarsMessage}
				},
				SpareChance:  row.SpareChance,
				SpareMessage: row.SpareMessage,
			},
		})
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("prayer: unresolved bone altars gamevals: %v", missing)
	}
	return t, nil
}
