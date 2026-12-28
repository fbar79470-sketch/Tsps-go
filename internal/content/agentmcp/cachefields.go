package agentmcp

// The cache-editor field table (Fields.CacheEditor.js) mapped
// to Go readers: every kind the inspector knows, which fields
// a definition of each kind holds, and which of those point at
// another definition. Field names are the TypeScript cache
// field names; readField reads the Go struct equivalents.

import (
	"fmt"
	"sort"
	"strconv"
	"sync"

	"osrs-go-server/internal/cache"
)

// cacheKind is one KINDS entry.
type cacheKind struct {
	kind    string
	label   string
	archive string
	decoded bool
	gameval string // "" when the kind has no gameval name map
	count   string // "objects" | "npcs" | "items" | ""
}

var cacheKinds = []cacheKind{
	{"loc", "Loc (object)", "locs", true, "loc", "objects"},
	{"npc", "NPC", "npcs", true, "npc", "npcs"},
	{"item", "Item", "objs", true, "obj", "items"},
	{"varbit", "Varbit", "varbits", true, "varbit", ""},
	{"varp", "Varp", "varps", false, "varp", ""},
	{"seq", "Sequence (animation)", "sequences", true, "seq", ""},
	{"spotanim", "SpotAnim (graphic)", "spotanims", true, "spotanim", ""},
	{"struct", "Struct", "structs", true, "", ""},
	{"enum", "Enum", "enums", true, "", ""},
	{"dbro", "DB row", "dbrows", true, "dbrow", ""},
	{"dbtable", "DB table", "dbtables", true, "dbtable", ""},
	{"idk", "Identity kit", "identkits", true, "", ""},
	{"inv", "Inventory", "inventories", false, "inv", ""},
	{"bas", "BAS (npc stance)", "bases", false, "", ""},
	{"model", "Model", "models", false, "", ""},
	{"sprite", "Sprite", "sprites", false, "", ""},
	{"sound", "Sound", "sounds", false, "", ""},
	{"param", "Param", "params", false, "", ""},
}

const customItemRange = 50000

func kindOf(kind string) (cacheKind, error) {
	for _, entry := range cacheKinds {
		if entry.kind == kind {
			return entry, nil
		}
	}
	return cacheKind{}, fmt.Errorf("Unknown cache kind %q; known: loc, npc, item, varbit, varp, seq, spotanim, struct, enum, dbro, dbtable, idk, inv, bas, model, sprite, sound, param", kind)
}

func defs() *cache.CacheDefinitions { return rt.seams.Defs }

func errNoDefs() error { return fmt.Errorf("cache definitions are not available") }

// Name maps are memoized per Defs instance: the getters decode
// gamevals, and link resolution asks for them constantly.
var (
	namesMu    sync.Mutex
	namesDefs  *cache.CacheDefinitions
	namesCache = map[string]map[int]string{}
)

// namesOf returns a kind's gameval name map, or nil when the
// kind has none. A getter error reads as no map (TypeScript's
// maps always exist; a Go gameval load failure must not fail
// the whole inspection).
func namesOf(kind string) map[int]string {
	d := defs()
	if d == nil {
		return nil
	}
	namesMu.Lock()
	defer namesMu.Unlock()
	if namesDefs != d {
		namesDefs = d
		namesCache = map[string]map[int]string{}
	}
	if names, ok := namesCache[kind]; ok {
		return names
	}
	var names map[int]string
	var err error
	switch kind {
	case "loc":
		names, err = d.GetLocNames()
	case "npc":
		names, err = d.GetNpcNames()
	case "item":
		names, err = d.GetObjNames()
	case "seq":
		names, err = d.GetSeqNames()
	case "spotanim":
		names, err = d.GetSpotanimNames()
	case "varp":
		names, err = d.GetVarpNames()
	case "varbit":
		names, err = d.GetVarbitNames()
	case "dbro":
		names, err = d.GetDbRowNames()
	case "dbtable":
		names, err = d.GetDbTableNames()
	case "inv":
		names, err = d.GetInventoryNames()
	default:
		return nil
	}
	if err != nil {
		names = nil
	}
	namesCache[kind] = names
	return names
}

// Synthetic definitions for kinds read through facade helpers.
type structDef struct{ params cache.ParamsMap }
type enumDef struct{ values cache.ParamsMap }
type dbTableDef struct {
	columns  []string
	rowCount int
}

// definitionOf returns the definition object for a kind, or
// nil when this server has no decoder for it. The Go loaders
// answer absent ids with default objects; callers gate on
// HasDefinition first, as the TypeScript describe does.
func definitionOf(kind string, id int) any {
	d := defs()
	if d == nil {
		return nil
	}
	switch kind {
	case "loc":
		if v := d.GetObject(id); v != nil {
			return v
		}
	case "npc":
		if v := d.GetNpc(id); v != nil {
			return v
		}
	case "item":
		if v := d.GetItem(id); v != nil {
			return v
		}
	case "varbit":
		if v := d.GetVarbit(id); v != nil {
			return v
		}
	case "seq":
		if v := d.GetSeq(id); v != nil {
			return v
		}
	case "spotanim":
		if v := d.GetSpotanim(id); v != nil {
			return v
		}
	case "struct":
		params, err := d.GetStructParams(id)
		if err != nil || params == nil {
			params = cache.ParamsMap{}
		}
		return &structDef{params: params}
	case "enum":
		values, err := d.GetEnumValues(id)
		if err != nil || values == nil {
			values = cache.ParamsMap{}
		}
		return &enumDef{values: values}
	case "dbro":
		row, err := d.GetDbRow(id)
		if err != nil || row == nil {
			return nil
		}
		return row
	case "dbtable":
		columns, err := d.GetDbColumns(id)
		if err != nil || columns == nil {
			columns = []string{}
		}
		rows, err := d.GetDbTableRows(id)
		rowCount := 0
		if err == nil {
			rowCount = len(rows)
		}
		return &dbTableDef{columns: columns, rowCount: rowCount}
	}
	return nil
}

// customItemsOf returns the registered custom items.
func customItemsOf() []cache.CustomItem {
	d := defs()
	if d == nil {
		return nil
	}
	return d.GetCustomItems()
}

func customItemName(row cache.CustomItem) (string, bool) {
	if row.ObjType == nil {
		return "", false
	}
	name, ok := row.ObjType["name"].(string)
	return name, ok
}

// nameOf resolves a display name: the definition's own name,
// the cache's gameval name, a custom item's name, or nil.
func nameOf(kind string, id int) any {
	if d := defs(); d != nil {
		// A default object for a provably absent id must not
		// lend its "null" name.
		if defined, known := d.HasDefinition(kind, id); !known || defined {
			switch def := definitionOf(kind, id).(type) {
			case *cache.LocType:
				if def.Name != "" {
					return def.Name
				}
			case *cache.NpcType:
				if def.Name != "" {
					return def.Name
				}
			case *cache.ObjType:
				if def.Name != "" {
					return def.Name
				}
			}
		}
	}
	if names := namesOf(kind); names != nil {
		if name, ok := names[id]; ok && name != "" {
			return name
		}
	}
	if kind == "item" {
		for _, row := range customItemsOf() {
			if row.ID == id {
				if name, ok := customItemName(row); ok && name != "" {
					return name
				}
			}
		}
	}
	return nil
}

// resolveId reports "known", "missing" or "unverified" for one
// id: only a kind with a known id space can be proven absent.
func resolveId(kind string, id int) string {
	if id < 0 {
		return "missing"
	}
	d := defs()
	if d == nil {
		return "unverified"
	}
	defined, known := d.HasDefinition(kind, id)
	if known && defined {
		return "known"
	}
	if known && !defined {
		return "missing"
	}
	if names := namesOf(kind); names != nil {
		if _, ok := names[id]; ok {
			return "known"
		}
	}
	return "unverified"
}

// cacheField is one FIELDS entry: a field name, the kind it
// points into ("" for plain data), and an optional note.
type cacheField struct {
	name string
	ref  string
	note string
}

func cf(name, ref, note string) cacheField { return cacheField{name, ref, note} }

// cacheFields is the FIELDS table, in TypeScript order.
var cacheFields = map[string][]cacheField{
	"loc": {
		cf("name", "", ""), cf("desc", "", ""), cf("category", "", ""),
		cf("models", "model", "model groups, matched to the placement shapes in types"),
		cf("types", "", ""),
		cf("modelSizeX", "", ""), cf("modelSizeHeight", "", ""), cf("modelSizeY", "", ""),
		cf("offsetX", "", ""), cf("offsetHeight", "", ""), cf("offsetY", "", ""),
		cf("randomSeqDelays", "", ""),
		cf("sizeX", "", ""), cf("sizeY", "", ""),
		cf("seqId", "seq", "the loc's animation"),
		cf("randomSeqIds", "seq", "played at random when the loc is interacted with"),
		cf("ambient", "", ""), cf("contrast", "", ""),
		cf("actions", "", ""),
		cf("recolorFrom", "", ""), cf("recolorTo", "", ""),
		cf("retextureFrom", "", ""), cf("retextureTo", "", ""),
		cf("mapSceneId", "sprite", ""), cf("mapFunctionId", "", ""),
		cf("ambientSoundId", "sound", ""), cf("ambientSoundIds", "sound", ""),
		cf("contourGroundParam", "param", ""),
		cf("contouredGround", "", ""), cf("contourGroundType", "", ""),
		cf("clipType", "", ""), cf("clipMask", "", ""),
		cf("blocksProjectile", "", ""),
		cf("mergeNormals", "", ""), cf("modelClipped", "", ""),
		cf("isRotated", "", ""), cf("clipped", "", ""),
		cf("obstructsGround", "", ""), cf("isHollow", "", ""),
		cf("supportItems", "", ""), cf("isInteractive", "", ""),
		cf("flipMapSceneSprite", "", ""), cf("decorDisplacement", "", ""),
		cf("params", "param", "param id -> value"),
		cf("transformVarbit", "varbit", ""), cf("transformVarp", "varp", ""),
		cf("transforms", "loc", ""),
	},
	"npc": {
		cf("name", "", ""), cf("desc", "", ""), cf("category", "", ""),
		cf("modelIds", "model", ""), cf("chatheadModelIds", "model", ""),
		cf("size", "", ""), cf("combatLevel", "", ""),
		cf("attackLevel", "", ""), cf("defenceLevel", "", ""), cf("strengthLevel", "", ""),
		cf("hitpoints", "", ""), cf("rangedLevel", "", ""), cf("magicLevel", "", ""),
		cf("attackSpeed", "", ""),
		cf("recolorFrom", "", ""), cf("recolorTo", "", ""),
		cf("actions", "", ""),
		cf("idleSeqId", "seq", ""),
		cf("walkSeqId", "seq", ""), cf("walkBackSeqId", "seq", ""),
		cf("walkLeftSeqId", "seq", ""), cf("walkRightSeqId", "seq", ""),
		cf("runSeqId", "seq", ""), cf("runBackSeqId", "seq", ""),
		cf("runLeftSeqId", "seq", ""), cf("runRightSeqId", "seq", ""),
		cf("crawlSeqId", "seq", ""), cf("crawlBackSeqId", "seq", ""),
		cf("crawlLeftSeqId", "seq", ""), cf("crawlRightSeqId", "seq", ""),
		cf("turnLeftSeqId", "seq", ""), cf("turnRightSeqId", "seq", ""),
		cf("headIconPrayer", "sprite", ""), cf("headIconSpriteIds", "sprite", ""),
		cf("headIconSpriteIndices", "", ""),
		cf("basTypeId", "bas", ""),
		cf("widthScale", "", ""), cf("heightScale", "", ""),
		cf("footprintSize", "", ""), cf("heightOffset", "", ""),
		cf("spawnDirection", "", ""), cf("rotationSpeed", "", ""),
		cf("ambient", "", ""), cf("contrast", "", ""),
		cf("isVisible", "", ""), cf("isFollower", "", ""),
		cf("canHideForOverlap", "", ""), cf("overlapTintHsl", "", ""),
		cf("drawMapDot", "", ""), cf("drawPriority", "", ""),
		cf("isInteractable", "", ""), cf("isClickable", "", ""), cf("isClipped", "", ""),
		cf("params", "param", "param id -> value"),
		cf("transformVarbit", "varbit", ""), cf("transformVarp", "varp", ""),
		cf("transforms", "npc", ""),
	},
	"item": {
		cf("name", "", ""), cf("examine", "", ""),
		cf("model", "model", ""), cf("maleModel", "model", ""), cf("femaleModel", "model", ""),
		cf("maleHeadModel", "model", ""), cf("femaleHeadModel", "model", ""),
		cf("resizeX", "", ""), cf("resizeY", "", ""), cf("resizeZ", "", ""),
		cf("ambient", "", ""), cf("contrast", "", ""),
		cf("price", "", ""), cf("weight", "", ""), cf("team", "", ""),
		cf("wearPos", "", ""), cf("category", "", ""),
		cf("isMembers", "", ""), cf("isTradable", "", ""), cf("isUnlockable", "", ""),
		cf("countObj", "item", "items this one counts, for stack variants"),
		cf("note", "item", ""), cf("noteTemplate", "item", ""),
		cf("unnotedId", "item", ""), cf("notedId", "item", "the noted form of this item"),
		cf("placeholder", "item", ""), cf("placeholderTemplate", "item", ""),
		cf("recolorFrom", "", ""), cf("recolorTo", "", ""),
		cf("retextureFrom", "", ""), cf("retextureTo", "", ""),
	},
	"spotanim": {
		cf("modelId", "model", "the model this graphic draws"),
		cf("animationId", "seq", "the animation it plays"),
		cf("resizeX", "", ""), cf("resizeY", "", ""), cf("rotation", "", ""),
		cf("ambient", "", ""), cf("contrast", "", ""),
		cf("rotate", "", ""),
		cf("recolorFrom", "", ""), cf("recolorTo", "", ""),
		cf("retextureFrom", "", ""), cf("retextureTo", "", ""),
		cf("recolAll", "", ""),
	},
	"seq": {
		cf("frameIds", "model", "frame ids live in the frame archive, so they are not definitions"),
		cf("frameDelays", "", ""), cf("frameStep", "", ""), cf("interleaveLeave", "", ""),
		cf("chatFrameIds", "", ""),
		cf("maxLoops", "", ""), cf("forcedPriority", "", ""),
		cf("precedenceAnimating", "", ""), cf("priority", "", ""), cf("replyMode", "", ""),
		cf("stretches", "", ""),
		cf("leftHandItem", "item", ""), cf("rightHandItem", "item", ""),
	},
	"varbit": {
		cf("baseVar", "varp", ""), cf("startBit", "", ""),
		cf("endBit", "", "inclusive; the width is endBit - startBit + 1"),
	},
	"struct":  {cf("params", "param", "")},
	"enum":    {cf("values", "", "")},
	"dbro":    {cf("tableId", "dbtable", ""), cf("columns", "", "")},
	"dbtable": {cf("columns", "", "column names by column id, from gamevals"), cf("rowCount", "", "")},
}

func fieldsOf(kind string) []cacheField { return cacheFields[kind] }

// referenceFields returns the fields of a kind that point at
// another definition, in table order.
func referenceFields(kind string) []cacheField {
	out := []cacheField{}
	for _, field := range cacheFields[kind] {
		if field.ref != "" {
			out = append(out, field)
		}
	}
	return out
}

// referencedKinds returns every kind a field of this kind can
// point at, deduplicated.
func referencedKinds(kind string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, field := range referenceFields(kind) {
		if !seen[field.ref] {
			seen[field.ref] = true
			out = append(out, field.ref)
		}
	}
	return out
}

// actionsValue renders action slots the way JSON renders the
// TypeScript sparse arrays: absent slots as null.
func actionsValue(actions []string) []any {
	out := make([]any, len(actions))
	for i, action := range actions {
		if action != "" {
			out[i] = action
		}
	}
	return out
}

func stringPtrValue(v *string) (any, bool) {
	if v == nil {
		return nil, false
	}
	return *v, true
}

func paramsValue(v cache.ParamsMap) (any, bool) {
	if v == nil {
		return nil, false
	}
	return v, true
}

// readField reads one field off a definition; present=false is
// the TypeScript undefined.
func readField(kind string, def any, name string) (any, bool) {
	switch kind {
	case "loc":
		d, ok := def.(*cache.LocType)
		if !ok {
			return nil, false
		}
		switch name {
		case "name":
			return d.Name, true
		case "desc":
			return stringPtrValue(d.Desc)
		case "category":
			return d.Category, true
		case "models":
			return d.Models, true
		case "types":
			return d.Types, true
		case "modelSizeX":
			return d.ModelSizeX, true
		case "modelSizeHeight":
			return d.ModelSizeHeight, true
		case "modelSizeY":
			return d.ModelSizeY, true
		case "offsetX":
			return d.OffsetX, true
		case "offsetHeight":
			return d.OffsetHeight, true
		case "offsetY":
			return d.OffsetY, true
		case "randomSeqDelays":
			return d.RandomSeqDelays, true
		case "sizeX":
			return d.SizeX, true
		case "sizeY":
			return d.SizeY, true
		case "seqId":
			return d.SeqId, true
		case "randomSeqIds":
			return d.RandomSeqIds, true
		case "ambient":
			return d.Ambient, true
		case "contrast":
			return d.Contrast, true
		case "actions":
			return actionsValue(d.Actions), true
		case "recolorFrom":
			return d.RecolorFrom, true
		case "recolorTo":
			return d.RecolorTo, true
		case "retextureFrom":
			return d.RetextureFrom, true
		case "retextureTo":
			return d.RetextureTo, true
		case "mapSceneId":
			return d.MapSceneId, true
		case "mapFunctionId":
			return d.MapFunctionId, true
		case "ambientSoundId":
			return d.AmbientSoundId, true
		case "ambientSoundIds":
			return d.AmbientSoundIds, true
		case "contourGroundParam":
			return d.ContourGroundParam, true
		case "contouredGround":
			return d.ContouredGround, true
		case "contourGroundType":
			return d.ContourGroundType, true
		case "clipType":
			return d.ClipType, true
		case "clipMask":
			return d.ClipMask, true
		case "blocksProjectile":
			return d.BlocksProjectile, true
		case "mergeNormals":
			return d.MergeNormals, true
		case "modelClipped":
			return d.ModelClipped, true
		case "isRotated":
			return d.IsRotated, true
		case "clipped":
			return d.Clipped, true
		case "obstructsGround":
			return d.ObstructsGround, true
		case "isHollow":
			return d.IsHollow, true
		case "supportItems":
			return d.SupportItems, true
		case "isInteractive":
			return d.IsInteractive, true
		case "flipMapSceneSprite":
			return d.FlipMapSceneSprite, true
		case "decorDisplacement":
			return d.DecorDisplacement, true
		case "params":
			return paramsValue(d.Params)
		case "transformVarbit":
			return d.TransformVarbit, true
		case "transformVarp":
			return d.TransformVarp, true
		case "transforms":
			return d.Transforms, true
		}
	case "npc":
		d, ok := def.(*cache.NpcType)
		if !ok {
			return nil, false
		}
		switch name {
		case "name":
			return d.Name, true
		case "desc":
			return stringPtrValue(d.Desc)
		case "category":
			return d.Category, true
		case "modelIds":
			return d.ModelIds, true
		case "chatheadModelIds":
			return d.ChatheadModelIds, true
		case "size":
			return d.Size, true
		case "combatLevel":
			return d.CombatLevel, true
		case "attackLevel":
			return d.AttackLevel, true
		case "defenceLevel":
			return d.DefenceLevel, true
		case "strengthLevel":
			return d.StrengthLevel, true
		case "hitpoints":
			return d.Hitpoints, true
		case "rangedLevel":
			return d.RangedLevel, true
		case "magicLevel":
			return d.MagicLevel, true
		case "attackSpeed":
			return d.AttackSpeed, true
		case "recolorFrom":
			return d.RecolorFrom, true
		case "recolorTo":
			return d.RecolorTo, true
		case "actions":
			return actionsValue(d.Actions), true
		case "idleSeqId":
			return d.IdleSeqId, true
		case "walkSeqId":
			return d.WalkSeqId, true
		case "walkBackSeqId":
			return d.WalkBackSeqId, true
		case "walkLeftSeqId":
			return d.WalkLeftSeqId, true
		case "walkRightSeqId":
			return d.WalkRightSeqId, true
		case "runSeqId":
			return d.RunSeqId, true
		case "runBackSeqId":
			return d.RunBackSeqId, true
		case "runLeftSeqId":
			return d.RunLeftSeqId, true
		case "runRightSeqId":
			return d.RunRightSeqId, true
		case "crawlSeqId":
			return d.CrawlSeqId, true
		case "crawlBackSeqId":
			return d.CrawlBackSeqId, true
		case "crawlLeftSeqId":
			return d.CrawlLeftSeqId, true
		case "crawlRightSeqId":
			return d.CrawlRightSeqId, true
		case "turnLeftSeqId":
			return d.TurnLeftSeqId, true
		case "turnRightSeqId":
			return d.TurnRightSeqId, true
		case "headIconPrayer":
			return d.HeadIconPrayer, true
		case "headIconSpriteIds":
			return d.HeadIconSpriteIds, true
		case "headIconSpriteIndices":
			return d.HeadIconSpriteIndices, true
		case "basTypeId":
			return d.BasTypeId, true
		case "widthScale":
			return d.WidthScale, true
		case "heightScale":
			return d.HeightScale, true
		case "footprintSize":
			return d.FootprintSize, true
		case "heightOffset":
			return d.HeightOffset, true
		case "spawnDirection":
			return d.SpawnDirection, true
		case "rotationSpeed":
			return d.RotationSpeed, true
		case "ambient":
			return d.Ambient, true
		case "contrast":
			return d.Contrast, true
		case "isVisible":
			return d.IsVisible, true
		case "isFollower":
			return d.IsFollower, true
		case "canHideForOverlap":
			return d.CanHideForOverlap, true
		case "overlapTintHsl":
			return d.OverlapTintHsl, true
		case "drawMapDot":
			return d.DrawMapDot, true
		case "drawPriority":
			return int(d.DrawPriority), true
		case "isInteractable":
			return d.IsInteractable, true
		case "isClickable":
			return d.IsClickable, true
		case "isClipped":
			return d.IsClipped, true
		case "params":
			return paramsValue(d.Params)
		case "transformVarbit":
			return d.TransformVarbit, true
		case "transformVarp":
			return d.TransformVarp, true
		case "transforms":
			return d.Transforms, true
		}
	case "item":
		d, ok := def.(*cache.ObjType)
		if !ok {
			return nil, false
		}
		switch name {
		case "name":
			return d.Name, true
		case "examine":
			return stringPtrValue(d.Examine)
		case "model":
			return d.Model, true
		case "maleModel":
			return d.MaleModel, true
		case "femaleModel":
			return d.FemaleModel, true
		case "maleHeadModel":
			return d.MaleHeadModel, true
		case "femaleHeadModel":
			return d.FemaleHeadModel, true
		case "resizeX":
			return d.ResizeX, true
		case "resizeY":
			return d.ResizeY, true
		case "resizeZ":
			return d.ResizeZ, true
		case "ambient":
			return d.Ambient, true
		case "contrast":
			return d.Contrast, true
		case "price":
			return d.Price, true
		case "weight":
			// Go stores grams; the TypeScript field is kilograms.
			return float64(d.Weight) / 1000, true
		case "team":
			return d.Team, true
		case "wearPos":
			return d.WearPos, true
		case "category":
			return d.Category, true
		case "isMembers":
			return d.IsMembers, true
		case "isTradable":
			return d.IsTradable, true
		case "isUnlockable":
			return d.IsUnlockable, true
		case "countObj":
			return d.CountObj, true
		case "note":
			return d.Note, true
		case "noteTemplate":
			return d.NoteTemplate, true
		case "unnotedId":
			return d.UnnotedID, true
		case "notedId":
			return d.NotedID, true
		case "placeholder":
			return d.Placeholder, true
		case "placeholderTemplate":
			return d.PlaceholderTemplate, true
		case "recolorFrom":
			return d.RecolorFrom, true
		case "recolorTo":
			return d.RecolorTo, true
		case "retextureFrom":
			return d.RetextureFrom, true
		case "retextureTo":
			return d.RetextureTo, true
		}
	case "spotanim":
		d, ok := def.(*cache.SpotAnimType)
		if !ok {
			return nil, false
		}
		switch name {
		case "modelId":
			return d.ModelId, true
		case "animationId":
			return d.AnimationId, true
		case "resizeX":
			return d.ResizeX, true
		case "resizeY":
			return d.ResizeY, true
		case "rotation":
			return d.Rotation, true
		case "ambient":
			return d.Ambient, true
		case "contrast":
			return d.Contrast, true
		case "rotate":
			return d.Rotate, true
		case "recolorFrom":
			return d.RecolorFrom, true
		case "recolorTo":
			return d.RecolorTo, true
		case "retextureFrom":
			return d.RetextureFrom, true
		case "retextureTo":
			return d.RetextureTo, true
		case "recolAll":
			return d.RecolAll, true
		}
	case "seq":
		d, ok := def.(*cache.SeqType)
		if !ok {
			return nil, false
		}
		switch name {
		case "frameIds":
			return d.FrameIds, true
		case "frameDelays":
			return d.FrameLengths, true
		case "frameStep":
			return d.FrameStep, true
		case "interleaveLeave":
			return d.Masks, true
		case "chatFrameIds":
			return d.ChatFrameIds, true
		case "maxLoops":
			return d.MaxLoops, true
		case "forcedPriority":
			return d.ForcedPriority, true
		case "precedenceAnimating":
			return d.PrecedenceAnimating, true
		case "priority":
			return d.Priority, true
		case "replyMode":
			return d.ReplyMode, true
		case "stretches":
			return d.Stretches, true
		case "leftHandItem":
			return d.LeftHandItem, true
		case "rightHandItem":
			return d.RightHandItem, true
		}
	case "varbit":
		d, ok := def.(*cache.VarBitType)
		if !ok || !d.Defined() {
			// Fields are undefined until opcode 1.
			return nil, false
		}
		switch name {
		case "baseVar":
			return d.BaseVar, true
		case "startBit":
			return d.StartBit, true
		case "endBit":
			return d.EndBit, true
		}
	case "struct":
		if d, ok := def.(*structDef); ok && name == "params" {
			return d.params, true
		}
	case "enum":
		if d, ok := def.(*enumDef); ok && name == "values" {
			return d.values, true
		}
	case "dbro":
		d, ok := def.(*cache.DbRowType)
		if !ok {
			return nil, false
		}
		switch name {
		case "tableId":
			return d.TableID, true
		case "columns":
			return d.Columns, true
		}
	case "dbtable":
		d, ok := def.(*dbTableDef)
		if !ok {
			return nil, false
		}
		switch name {
		case "columns":
			return d.columns, true
		case "rowCount":
			return d.rowCount, true
		}
	}
	return nil, false
}

// isUnsetValue is the skipUnset test: -1, "", an empty slice
// or an empty map (top level only).
func isUnsetValue(value any) bool {
	switch v := value.(type) {
	case int:
		return v == -1
	case string:
		return v == ""
	case []int:
		return len(v) == 0
	case [][]int:
		return len(v) == 0
	case []string:
		return len(v) == 0
	case []any:
		return len(v) == 0
	case cache.ParamsMap:
		return len(v) == 0
	case map[int][]any:
		return len(v) == 0
	}
	return false
}

// normalizeValue renders a field value for JSON: maps get
// string keys, nil slices become empty arrays.
func normalizeValue(value any) any {
	switch v := value.(type) {
	case cache.ParamsMap:
		out := make(map[string]any, len(v))
		for key, entry := range v {
			out[strconv.Itoa(key)] = entry
		}
		return out
	case map[int][]any:
		out := make(map[string]any, len(v))
		for key, entry := range v {
			if entry == nil {
				entry = []any{}
			}
			out[strconv.Itoa(key)] = entry
		}
		return out
	case []int:
		if v == nil {
			return []int{}
		}
		return v
	case [][]int:
		if v == nil {
			return [][]int{}
		}
		out := make([][]int, len(v))
		for i, row := range v {
			if row == nil {
				row = []int{}
			}
			out[i] = row
		}
		return out
	case []string:
		if v == nil {
			return []string{}
		}
		return v
	case []any:
		if v == nil {
			return []any{}
		}
		return v
	}
	return value
}

// flattenTargets collects the integers >= 0 a value holds,
// flattening nested arrays (the TypeScript values()).
func flattenTargets(value any, out []int) []int {
	switch v := value.(type) {
	case int:
		if v >= 0 {
			out = append(out, v)
		}
	case int32:
		if v >= 0 {
			out = append(out, int(v))
		}
	case float64:
		if v >= 0 && v == float64(int(v)) {
			out = append(out, int(v))
		}
	case []int:
		for _, entry := range v {
			if entry >= 0 {
				out = append(out, entry)
			}
		}
	case [][]int:
		for _, row := range v {
			out = flattenTargets(row, out)
		}
	case []any:
		for _, entry := range v {
			out = flattenTargets(entry, out)
		}
	}
	return out
}

// linkTargets returns a reference field's target ids: a param
// map's keys are the links (sorted ascending; TypeScript keeps
// Map insertion order), other values flatten.
func linkTargets(value any) []int {
	if params, ok := value.(cache.ParamsMap); ok {
		keys := make([]int, 0, len(params))
		for key := range params {
			keys = append(keys, key)
		}
		sort.Ints(keys)
		return keys
	}
	return flattenTargets(value, nil)
}

// indexTargets is linkTargets for the reverse index, where a
// map value contributes nothing (the TypeScript buildIndex
// quirk: values() does not flatten Maps).
func indexTargets(value any) []int {
	if _, ok := value.(cache.ParamsMap); ok {
		return nil
	}
	return flattenTargets(value, nil)
}
