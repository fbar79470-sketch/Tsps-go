package farming

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Bologa is the Go port of Bologa.Farming.js (61 lines):
// the grape-blessing outfit check — the player must wear
// a Zamorak item and nothing dedicated to another god.

// bologaGodParams are the cache item params for the
// original three gods' equipment affiliation (Bologa
// SARADOMIN/ZAMORAK/GUTHIX_ITEM_PARAM): 40/41/42.
const (
	bologaSaradominParam = 40
	bologaZamorakParam   = 41
	bologaGuthixParam    = 42
)

// bologaOtherGodFamilies are the Bandos, Armadyl and Zaros
// equipment families (Bologa OTHER_GOD_FAMILIES): exact
// names from the OSRS Wiki God Wars Dungeon
// god-related-protection table, lowercased.
var bologaOtherGodFamilies = map[string]bool{
	"ancient mace": true, "bandos godsword": true, "bandos crozier": true, "book of war": true, "bandos kiteshield": true,
	"bandos d'hide shield": true, "bandos full helm": true, "bandos coif": true, "bandos mitre": true, "bandos halo": true,
	"bandos cloak": true, "bandos chestplate": true, "bandos platebody": true, "bandos d'hide body": true, "bandos robe top": true,
	"bandos tassets": true, "bandos platelegs": true, "bandos chaps": true, "bandos plateskirt": true, "bandos robe legs": true,
	"bandos bracers": true, "bandos d'hide boots": true, "bandos boots": true, "guardian boots": true, "echo boots": true,
	"war blessing": true, "bandos stole": true,
	"armadyl godsword": true, "armadyl crossbow": true, "armadyl crozier": true, "craw's bow": true, "webweaver bow": true,
	"book of law": true, "armadyl kiteshield": true, "armadyl d'hide shield": true, "armadyl helmet": true, "armadyl coif": true,
	"armadyl full helm": true, "armadyl mitre": true, "armadyl halo": true, "armadyl cloak": true, "armadyl chestplate": true,
	"armadyl platebody": true, "armadyl d'hide body": true, "armadyl robe top": true, "armadyl chainskirt": true,
	"armadyl platelegs": true, "armadyl chaps": true, "armadyl plateskirt": true, "armadyl robe legs": true, "armadyl bracers": true,
	"armadyl d'hide boots": true, "honourable blessing": true, "armadyl pendant": true, "armadyl stole": true,
	"ancient godsword": true, "ancient staff": true, "ancient sceptre": true, "ancient crozier": true, "venator bow": true,
	"zaryte crossbow": true, "book of darkness": true, "ancient kiteshield": true, "ancient d'hide shield": true, "ancient coif": true,
	"ancient full helm": true, "ancient mitre": true, "ancient halo": true, "ancient ceremonial mask": true, "torva full helm": true,
	"virtus mask": true, "hood of darkness": true, "ancient cloak": true, "imbued ancient cape": true, "imbued ancient max cape": true,
	"imbued ancient max hood": true, "ancient platebody": true, "ancient d'hide body": true, "ancient robe top": true,
	"torva platebody": true, "virtus robe top": true, "ancient ceremonial top": true, "robe top of darkness": true,
	"ancient platelegs": true, "ancient chaps": true, "ancient plateskirt": true, "ancient robe legs": true, "torva platelegs": true,
	"virtus robe bottom": true, "ancient ceremonial legs": true, "robe bottom of darkness": true, "ancient bracers": true,
	"zaryte vambraces": true, "ancient ceremonial gloves": true, "gloves of darkness": true, "ancient d'hide boots": true,
	"ancient ceremonial boots": true, "boots of darkness": true, "ancient blessing": true, "ancient stole": true,
	"sanguine torva full helm": true, "sanguine torva platebody": true, "sanguine torva platelegs": true,
	"blood ancient sceptre": true, "ice ancient sceptre": true, "smoke ancient sceptre": true, "shadow ancient sceptre": true,
}

// bologaFamilySuffix strips the cosmetic/locked/charge/
// Deadman suffixes of those same families (Bologa
// FAMILY_SUFFIX).
var bologaFamilySuffix = regexp.MustCompile(` \((?:or|l|c|i|u|uncharged|inactive|deadman)\)$`)

// bologaIsOtherGodFamily reports whether a name belongs to
// another god's family (Bologa isOtherGodFamily).
func bologaIsOtherGodFamily(name string) bool {
	family := strings.ToLower(name)
	for bologaFamilySuffix.MatchString(family) {
		family = bologaFamilySuffix.ReplaceAllString(family, "")
	}
	return bologaOtherGodFamilies[family]
}

// bologaOutfitProblem returns the grape-blessing outfit
// problem (Bologa outfitProblem): "" when the player wears
// a Zamorak item and nothing dedicated to another god.
func (s *shared) bologaOutfitProblem(p *game.Player) string {
	if p == nil || p.Equipment() == nil {
		return "Wear an item dedicated to Zamorak first."
	}
	zamorak := false
	for slot := 0; slot < p.Equipment().Capacity(); slot++ {
		item := p.Equipment().ForSlot(slot)
		if item.ID() <= 0 || item.Amount() <= 0 {
			continue
		}
		def := s.tables.defs.GetItem(item.ID())
		if def == nil {
			continue
		}
		if def.WearPos != slot || def.NoteTemplate >= 0 || def.PlaceholderTemplate >= 0 {
			continue
		}
		if godParam(def, bologaSaradominParam) || godParam(def, bologaGuthixParam) || bologaIsOtherGodFamily(def.Name) {
			return "Remove equipment dedicated to other gods first."
		}
		if godParam(def, bologaZamorakParam) {
			zamorak = true
		}
	}
	if zamorak {
		return ""
	}
	return "Wear an item dedicated to Zamorak first."
}

// godParam reports whether an item's cache params set a
// god-affiliation param to 1 (Bologa params?.get).
func godParam(def *cache.ObjType, param int) bool {
	if def == nil {
		return false
	}
	value, ok := cache.ParamInt(def.Params, param)
	return ok && value == 1
}
