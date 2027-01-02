// Package spellteleports is the Go port of the spell
// half of server/plugins/combat/SpellTeleports.plugin.js
// (Phase 51, Worker T):
//
//   - the "spell:teleport-confirm" Wilderness-warning
//     handler (confirmSpell): a Wilderness teleport
//     spell about to be cast, with its warning on,
//     waits for a yes ("Are you sure you wish to
//     teleport to the Wilderness?") before the cast
//     proceeds; nothing is used up on a no.
//   - the landing-tile pick (landing): a standard
//     spellbook teleport lands on a random free tile
//     within LANDING_RADIUS (2) of its destination —
//     the centre of the 5x5 square — answered through
//     "spell:landing-tile" for the engine and for the
//     house portals / nexus.
//
// OUT OF SCOPE (item content, not this phase):
// teleport scrolls, the "spell-teleports:alternates"
// tablet alternates (Varrock / Camelot / Watchtower
// op2 and op10), the All Settings enable/disable-all
// warning buttons, and the quest locks (Kourend
// Castle, Ardougne, Civitas illa Fortis, Trollheim)
// and the Ape Atoll rescue gate — no
// "quest:is-complete" answerer exists in Go, so those
// spells cast without the quest; see the residuals in
// the package doc.
//
// Teleport tablets ARE in scope since Phase 60
// (breakTablet below): the Phase 51 doc listed them
// out of scope, but PHASE60_PLAN.md §1.5 assumes the
// Phase 51 system emits "construction:house-tablet"
// for the house tablet — and no break handler existed
// anywhere, so every tablet break was silently
// dropped (found live in the Phase 60 lectern leg,
// 2026-11-30: breaking a made house tablet consumed
// nothing and teleported nowhere).
//
// Faithfulness notes, documented not hidden:
//
//   - The warnings are inert until the Settings plugin
//     lands: a spell warns while its varbit is 1, and
//     TS's "on by default" is the Settings rows'
//     default (the varbit itself reads 0 fresh, and
//     the raw getVarbit default is 0). Until Settings
//     seeds varbits 6284-6287 to 1, no warning shows.
//     The varbit ids below were verified against the
//     rev-242 cache (CacheDefinitions.GetVarbitId,
//     2026-11-28): bounty_teleport_warning 236,
//     dareeyak_teleport_warning 6284,
//     carrallagar_teleport_warning 6285 (sic — the
//     varbit spells it "carrallagar" while the spell
//     is "carrallanger"), annakarl_teleport_warning
//     6286, ghorrock_teleport_warning 6287.
//   - "teleport to target" (the Bounty Hunter target
//     teleport, setting 60 / varbit 236) is NOT in the
//     warning table: it is not one of the 34 spellbook
//     teleports, and no bounty system exists in Go.
//   - The prompt is captured at Register (the
//     ladders prompt precedent): Api.
//     SendMultiChatboxPrompt reads the prompt registry
//     lazily at call time, so capturing the method
//     value before the coordinator installs the
//     registry is safe.
//   - The blocked-tile check is injected (the
//     ladders RegionBlocked precedent): the coordinator
//     installs RegionBlocked(world.RegionManager()).
//     With no checker installed every tile reads as
//     open ground, so the pick is any tile of the 5x5.
package spellteleports

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// LandingRadius is LANDING_RADIUS
// (SpellTeleports.plugin.js): a standard teleport
// lands on a random free tile within this many of its
// destination (rsprox captures).
const LandingRadius = 2

// spellWarning is one SPELL_WARNINGS row
// (SpellTeleports.plugin.js): the warning's varbit id
// and the value that means "warn". A spell warns while
// its varbit is 1.
type spellWarning struct {
	varbit int
	warns  int
}

// spellWarnings is SPELL_WARNINGS
// (SpellTeleports.plugin.js), minus "teleport to
// target" (see the package doc): the Wilderness
// teleport spells' warnings. Each is an All Settings
// row over its varbit, saved by the Settings plugin.
var spellWarnings = map[string]spellWarning{
	"dareeyak teleport":     {varbit: 6284, warns: 1},
	"carrallanger teleport": {varbit: 6285, warns: 1},
	"annakarl teleport":     {varbit: 6286, warns: 1},
	"ghorrock teleport":     {varbit: 6287, warns: 1},
}

// spellWarningTitle / spellWarningYes / spellWarningNo
// are SPELL_WARNING (SpellTeleports.plugin.js): the
// Wilderness teleport warning's lines.
const (
	spellWarningTitle = "Are you sure you wish to teleport to the Wilderness?"
	spellWarningYes   = "Yes, teleport me now."
	spellWarningNo    = "No, I want to stay here."
)

// fixedLandings are the standard teleports that land
// on their own tile, not the 5x5 square
// (FIXED_LANDINGS, SpellTeleports.plugin.js): the
// Watchtower's tower top and Ape Atoll's landing keep
// their one tile — around them the square holds tiles
// the player can't walk out of.
var fixedLandings = map[string]bool{
	"watchtower teleport": true,
	"ape atoll teleport":  true,
}

// teleportTabletNames are the standard teleport
// tablets (rev-242 cache item names — the same names
// as the teleport spells): breaking one casts its
// teleport. Tele-other / Arceuus tablets (8015-8021,
// 19613+, ...) are not standard spellbook teleports
// and stay unhandled.
var teleportTabletNames = []string{
	"Varrock teleport",
	"Lumbridge teleport",
	"Falador teleport",
	"Camelot teleport",
	"Ardougne teleport",
	"Yanille teleport",
	"Teleport to house",
}

// spellTeleports is the plugin's per-registration
// state: the prompt surface (captured at Register),
// the blocked-tile check (installed after Load), and
// the test overrides.
type spellTeleports struct {
	api *plugins.Api
	// prompt shows a multi-option chatbox prompt (the
	// ladders prompt precedent): captured from the Api
	// at Register; nil when the Api has none.
	prompt func(player *game.Player, title string, pairs ...any) bool
	// blocked reports whether a tile is blocked for the
	// landing pick; nil reads every tile as open.
	blocked func(game.Location) bool
}

// shared is the instance behind Plugin.
var shared = &spellTeleports{}

// Plugin is the registered SpellTeleports plugin value:
// name, description, and members flag verbatim
// (SpellTeleports.plugin.js, module.exports),
// attach-only register.
var Plugin = plugins.Plugin{
	Name:        "SpellTeleports",
	Description: "Spell teleports: the Wilderness teleport warnings and the standard teleports' landing-tile pick.",
	Members:     false,
	Register: func(api *plugins.Api) {
		shared.api = api
		if api != nil {
			shared.prompt = api.SendMultiChatboxPrompt
		}
		api.OnCustomEvent(game.SpellTeleportConfirmEventName, shared.confirmSpell)
		api.OnCustomEvent(game.SpellLandingTileEventName, shared.landingTile)
		for _, name := range teleportTabletNames {
			name := name
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Break": func(event *plugins.PluginItemActionEvent) bool {
					return shared.breakTablet(event, name)
				},
			}, nil)
		}
		shared.registerScoreboard253(api)
	},
}

func init() {
	plugins.Register(Plugin)
}

// SetBlockedChecker installs the blocked-tile check
// for the landing pick (the ladders SetMechanism
// shape). A nil checker restores the open-ground
// default. Call after Load; the check is resolved at
// pick time, never captured in Register.
func SetBlockedChecker(blocked func(game.Location) bool) {
	shared.blocked = blocked
}

// RegionBlocked adapts a *game.RegionManager to a
// blocked-tile check (the ladders RegionBlocked
// precedent): RegionManager.blocked with a null
// private area. A nil manager reads every tile as
// open ground.
func RegionBlocked(rm *game.RegionManager) func(game.Location) bool {
	return func(loc game.Location) bool {
		if rm == nil {
			return false
		}
		return rm.Blocked(loc)
	}
}

// blockedAt reports whether loc is blocked for the
// landing pick: the installed checker, or open ground
// with none installed.
func (s *spellTeleports) blockedAt(loc game.Location) bool {
	if s == nil || s.blocked == nil {
		return false
	}
	return s.blocked(loc)
}

// warningOn is warningOn (SpellTeleports.plugin.js):
// the warning is on when the player's varbit reads its
// warns value. A session without a VarbitReader reads
// the varbit as 0 (the fresh-store default), so the
// warning is off.
func (s *spellTeleports) warningOn(player *game.Player, warning spellWarning) bool {
	if player == nil {
		return false
	}
	reader, ok := player.Session.(game.VarbitReader)
	if !ok || reader == nil {
		return false
	}
	return reader.GetVarbit(warning.varbit) == warning.warns
}

// confirmSpell is confirmSpell
// (SpellTeleports.plugin.js): a Wilderness teleport
// spell about to be cast (nothing used yet) — with its
// warning on, it waits for a yes. The request is
// claimed (Handled) so the cast does not proceed at
// once; the yes runs Proceed, the no runs nothing.
// With no warning, or no prompt surface, the request
// is left unclaimed and the cast proceeds.
func (s *spellTeleports) confirmSpell(payload any) {
	request, ok := payload.(*game.SpellTeleportConfirmRequest)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	warning, ok := spellWarnings[strings.ToLower(strings.TrimSpace(request.Name))]
	if !ok || !s.warningOn(request.Player, warning) {
		return
	}
	if s.prompt == nil {
		return
	}
	request.Handled = true
	bump253(request.Player, warningsShown253)
	yes := func(player *game.Player, _ int, _ string) {
		bump253(player, warningsConfirmed253)
		if request.Proceed != nil {
			request.Proceed()
		}
	}
	no := func(player *game.Player, _ int, _ string) {
		bump253(player, warningsDeclined253)
	}
	s.prompt(request.Player, spellWarningTitle,
		spellWarningYes, plugins.PromptCallback(yes),
		spellWarningNo, plugins.PromptCallback(no))
}

// standardCentre is standardCentre
// (SpellTeleports.plugin.js): where a standard
// spellbook teleport lands around, by spell name (not
// the house). Nil when the name is not a standard
// teleport (or is the house tablet's).
func standardCentre(name string) *game.Location {
	info, ok := game.LookupTeleportSpell(name)
	if !ok || info.Spellbook != game.SpellbookNormal || info.Name == "teleport to house" {
		return nil
	}
	centre := info.Destination
	return &centre
}

// landing is landing (SpellTeleports.plugin.js):
// where a standard teleport lands around centre — a
// random free tile of the 5x5 square, or the centre
// when every tile is blocked. The Watchtower's tower
// top and Ape Atoll's landing keep their one tile.
func (s *spellTeleports) landing(centre game.Location) game.Location {
	if s == nil {
		return centre
	}
	for name := range fixedLandings {
		if fixed := standardCentre(name); fixed != nil && fixed.Equals(centre) {
			return centre
		}
	}
	var tiles []game.Location
	for dx := -LandingRadius; dx <= LandingRadius; dx++ {
		for dy := -LandingRadius; dy <= LandingRadius; dy++ {
			at := centre.Add(dx, dy)
			if !s.blockedAt(at) {
				tiles = append(tiles, at)
			}
		}
	}
	if len(tiles) == 0 {
		return centre
	}
	return tiles[rand.IntN(len(tiles))]
}

// landingTile is landingTile
// (SpellTeleports.plugin.js): "spell:landing-tile"
// { name, alternate?, tile } — where a teleport that
// goes where the spell `name` goes lands. `tile`
// becomes a tile of the spell's landing square; it is
// left as it was for a spell that lands on its own
// tile, for the house (Construction answers it), and
// for an alternate (tablet alternates are out of
// scope).
func (s *spellTeleports) landingTile(payload any) {
	request, ok := payload.(*game.SpellLandingTileRequest)
	if !ok || request == nil || request.Alternate {
		return
	}
	centre := standardCentre(request.Name)
	if centre == nil {
		return
	}
	request.Tile = s.landing(*centre)
}

// breakTablet is "Break" on a teleport tablet: the
// tablet casts its teleport — no runes, no XP (the
// runes are in the tablet), with the tablet's own
// TELE_TAB animation (TeleportType.ts:70-79). The
// Magic level is still required, and the teleport
// gates (TeleBlock, Wilderness level,
// destination-allowed) still apply
// (game.CheckTeleportReqs). The house tablet asks
// Construction first through "construction:house-tablet"
// (PHASE60_PLAN.md §1.5): Construction replaces the
// destination with the house exit and supplies the
// arrival that enters the house; a refusal (no house)
// keeps the tablet. With no Construction answerer the
// tablet lands on the spell's own destination, outside
// the house.
//
// Residual: unlike a spell cast, a tablet break does
// not ask through "spell:teleport-confirm" — a tablet
// broken in the Wilderness teleports without the
// warning prompt (the hard Wilderness-level and
// TeleBlock refusals above still apply).
func (s *spellTeleports) breakTablet(event *plugins.PluginItemActionEvent, itemName string) bool {
	p := event.Player
	if p == nil {
		return false
	}
	info, ok := game.LookupTeleportSpell(itemName)
	if !ok || info.Spellbook != game.SpellbookNormal {
		return false
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillMagic) < info.Level {
		bump253(p, tabletRefusals253)
		p.SendMessage(fmt.Sprintf("You need a Magic level of %d to cast this spell.", info.Level))
		return true
	}
	dest := info.Destination
	var arrival func()
	if info.Name == "teleport to house" {
		payload := map[string]any{"player": p, "destination": dest}
		if s.api != nil {
			s.api.EmitCustomEvent("construction:house-tablet", payload)
		}
		if refused, _ := payload["refused"].(bool); refused {
			bump253(p, tabletRefusals253)
			return true
		}
		if d, ok := payload["destination"].(game.Location); ok {
			dest = d
		}
		if onArr, ok := payload["onArrival"].(func(bool, bool)); ok && onArr != nil {
			arrival = func() { onArr(false, false) }
		}
	} else {
		// A standard teleport lands on a tile of its
		// 5x5 square, as a cast does (landingTile).
		request := &game.SpellLandingTileRequest{Name: info.Name, Tile: dest}
		s.landingTile(request)
		dest = request.Tile
	}
	if !game.CheckTeleportReqs(p, dest, game.DefaultWildernessLevelLimit, info.Name) {
		bump253(p, tabletRefusals253)
		return true
	}
	if inv := p.Inventory(); inv != nil {
		inv.Delete(event.ItemID, 1)
	}
	bump253(p, tabletsBrokenAttr253)
	p.SetAttribute(lastTabletAttr253, itemName)
	game.Teleport(p, dest, game.TeleportTypeTeleTab, arrival, nil)
	return true
}
