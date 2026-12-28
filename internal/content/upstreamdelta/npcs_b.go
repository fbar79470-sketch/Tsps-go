// Package upstreamdelta ports upstream plugins that landed
// after the Go port's content census. This file (Worker B,
// Phase 139 batch 1) ports seven small plugins verbatim in
// behaviour, ids transcribed from the upstream generated
// identifier classes (cache-derived, no verbatim imports):
//
//   - npcs/Karim: one-coin kebab through the Talk-to
//     transcript (condition + npc-dialogue:action).
//   - npcs/Zogres: zogres/skogres/Slash Bash take quarter
//     damage, half (capped 7, Slash Bash uncapped) from
//     Crumble Undead, full from brutal arrows.
//   - npcs/Pellem: mixed-hide armour for fur + coins through
//     the transcript (condition + message steps).
//   - achievements/KourendTalismanDrops: easy Kourend diary
//     doubles Xeric's talisman from lizardmen (shaman fang
//     slots 38/40) via "npc-drops:chance".
//   - bosses/KillCountMessages: "Your <boss> kill count is:
//     N." for the 16 bosses in data/kill-count-messages.json
//     (transcribed below), count read from Combat
//     Achievements ("combat-achievements:count"), told via
//     interfaces.SendBossKillCount (the BossKillCount seam).
//   - areas/GrimstoneDungeon: cave entrance/exit travel.
//   - areas/CrombwickManor: the Slepe manor front doors stay
//     locked (statement box).
//
// Members flags as upstream: Karim has none (loads on both
// world types); the other six are members-only.
//
// Seams and named gaps:
//   - CrombwickManor resolves its two door loc ids from cache
//     gameval names (slp_mansion_door_l/_r), as upstream
//     CacheDefinitions.getLocId does per click. Go content
//     has no cache accessor on the plugin Api, so the ids
//     arrive through LoadNpcsBFromCache/SetNpcsBTables
//     (cmd/server wiring, the cerberus precedent). Without
//     tables the doors are unrecognised and the handler
//     falls through (fail-closed).
//   - Zogres and KillCountMessages read the NPC's current
//     definition name (upstream getCurrentDefinition().getName);
//     Go reads it off the installed definition. An NPC with
//     no named definition is not recognised (fail-closed).
//   - Zogres' brutal-arrow test is upstream's: ammo-slot item
//     name ends in "brutal" and that ammunition is the one
//     being fired. Go's fired-ammunition identity is
//     Combat.Ammunition().ItemID (the seekingarrows seam).
//   - KillCountMessages relies on Combat Achievements having
//     counted the kill first: upstream loads it earlier by
//     path order; in Go the death hooks run in registration
//     order and combatachievements registers before this
//     package in pluginwiring import order. If that order
//     flips, the told count lags by one kill.
//   - The Crombwick statement box adds the Go chain's end
//     step after the statement (the areas precedent);
//     upstream's chain carries the statement alone.
package upstreamdelta

import (
	"fmt"
	"regexp"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/interfaces"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Transcribed ids (upstream ItemIdentifiers/NpcIdentifiers/
// ObjectIdentifiers, cache-derived).
const (
	nbCoinsID  = 995  // COINS
	nbKebabID  = 1971 // KEBAB
	nbKarimID  = 2877 // KARIM
	nbPellemID = 13130

	nbSunlightAntelopeFurID = 29177 // SUNLIGHT_ANTELOPE_FUR
	nbFoxFurID              = 29163 // FOX_FUR
	nbJaguarFurID           = 29218 // JAGUAR_FUR
	nbMixedHideTopID        = 29280 // MIXED_HIDE_TOP
	nbMixedHideLegsID       = 29283 // MIXED_HIDE_LEGS
	nbMixedHideBootsID      = 29286 // MIXED_HIDE_BOOTS
	nbMixedHideCapeID       = 29289 // MIXED_HIDE_CAPE

	nbCaveEntranceID = 60117 // CAVE_ENTRANCE_93
	nbCaveExitID     = 60118 // CAVE_EXIT_33

	// Crumble Undead's spell id (CombatSpells.CRUMBLE_UNDEAD).
	nbCrumbleUndeadSpellID = 1171
)

func nbBoolPtr(b bool) *bool { return &b }

// nbNpcName is the NPC's current definition name, "" when the
// installed definition carries none.
func nbNpcName(npc *game.NPC) string {
	if npc == nil {
		return ""
	}
	if named, ok := npc.Definition().(interface{ Name() string }); ok {
		return named.Name()
	}
	return ""
}

// ---------------------------------------------------------------------------
// Karim (npcs/Karim.plugin.js)
// ---------------------------------------------------------------------------

const nbKarimReceiveStep = "txBQAi"

func nbIsKarim(npcID int, pages []string) bool {
	if npcID != nbKarimID {
		return false
	}
	for _, page := range pages {
		if page == "Karim" {
			return true
		}
	}
	return false
}

func nbKarimCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e == nil || e.Player == nil || e.Player.Inventory() == nil {
		return nil
	}
	pages := make([]string, 0, len(e.Pages))
	for _, p := range e.Pages {
		pages = append(pages, p.Page)
	}
	if !nbIsKarim(e.NpcID, pages) {
		return nil
	}
	coins := e.Player.Inventory().GetAmount(nbCoinsID)
	switch e.Text {
	case "If the player has at least one coin:":
		return nbBoolPtr(coins >= 1)
	case "If the player has no coins:":
		return nbBoolPtr(coins == 0)
	}
	return nil
}

func nbKarimAction(payload any) {
	e, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || e == nil || e.Player == nil || e.Player.Inventory() == nil {
		return
	}
	pages := make([]string, 0, len(e.Pages))
	for _, p := range e.Pages {
		pages = append(pages, p.Page)
	}
	if !nbIsKarim(e.NPCID, pages) || e.Action != "receive" || e.StepID != nbKarimReceiveStep {
		return
	}
	e.Handled = true
	inv := e.Player.Inventory()
	coins := inv.GetAmount(nbCoinsID)
	if coins < 1 {
		return
	}
	// Spending the last coin frees its slot even in a full
	// backpack.
	if inv.GetFreeSlots() == 0 && coins > 1 {
		inv.Full()
		return
	}
	inv.DeleteNumber(nbCoinsID, 1)
	inv.Adds(nbKebabID, 1)
}

// KarimPlugin is npcs/Karim (no members flag upstream).
var KarimPlugin = plugins.Plugin{
	Name:        "Karim",
	Description: "Karim sells a kebab for one coin through his Talk-to dialogue.",
	Register: func(api *plugins.Api) {
		api.OnNpcDialogueCondition(nbKarimCondition)
		api.OnCustomEvent("npc-dialogue:action", nbKarimAction)
	},
}

// ---------------------------------------------------------------------------
// Zogres (npcs/Zogres.plugin.js)
// ---------------------------------------------------------------------------

var nbZogreNames = map[string]bool{
	"Zogre": true, "Skogre": true, "Slash Bash": true,
}

// Crumble Undead cap by name; Slash Bash has none upstream.
var nbCrumbleCap = map[string]int{"Zogre": 7, "Skogre": 7}

var nbBrutalName = regexp.MustCompile(`(?i)\bbrutal$`)

// nbScaleZogreDamage is scaleZogreHit's arithmetic: brutal
// arrows unscaled, Crumble Undead halved (capped per name),
// everything else quartered. Floor division throughout.
func nbScaleZogreDamage(npcName string, damage int, crumble, brutal bool) int {
	if brutal {
		return damage
	}
	if crumble {
		halved := damage / 2
		if cap, ok := nbCrumbleCap[npcName]; ok && halved > cap {
			return cap
		}
		return halved
	}
	return damage / 4
}

// nbFiresBrutal reports a brutal arrow fired from the ammo
// slot (an ogre or comp ogre bow), not a weapon's own ammo.
func nbFiresBrutal(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	ammoID := p.Equipment().ItemAt(game.AmmunitionSlot).ID()
	if ammoID <= 0 {
		return false
	}
	if !nbBrutalName.MatchString(p.ItemName(ammoID)) {
		return false
	}
	combat := p.GetCombat()
	return combat != nil && combat.Ammunition() != nil &&
		combat.Ammunition().ItemID == ammoID
}

func nbZogreHit(e *plugins.CombatHitDamageEvent) {
	if e == nil || !e.Accurate {
		return
	}
	attacker := e.Attacker.AsPlayer()
	target := e.Target.AsNPC()
	if attacker == nil || target == nil {
		return
	}
	name := nbNpcName(target)
	if !nbZogreNames[name] {
		return
	}
	damage, ok := e.Damage.(*game.HitDamage)
	if !ok || damage == nil {
		return
	}
	brutal := e.CombatType == plugins.CombatTypeRanged && nbFiresBrutal(attacker)
	crumble := false
	if e.CombatType == plugins.CombatTypeMagic {
		if hit, ok := e.Hit.(*game.PendingHit); ok && hit != nil && hit.Spell() != nil {
			crumble = hit.Spell().SpellID() == nbCrumbleUndeadSpellID
		}
	}
	damage.SetDamage(nbScaleZogreDamage(name, damage.Damage(), crumble, brutal))
}

// ZogresPlugin is npcs/Zogres (members upstream).
var ZogresPlugin = plugins.Plugin{
	Name:        "Zogres",
	Description: "Zogres, skogres and Slash Bash take a quarter of most damage, half from Crumble Undead and full from brutal arrows.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnCombatHitDamage(nbZogreHit)
	},
}

// ---------------------------------------------------------------------------
// Pellem (npcs/Pellem.plugin.js)
// ---------------------------------------------------------------------------

type nbPellemRecipe struct {
	furID  int
	amount int
	coins  int
	output int
}

// Keyed by the transcript condition step id.
var nbPellemRecipes = map[string]nbPellemRecipe{
	"wzrRaR": {furID: nbSunlightAntelopeFurID, amount: 2, coins: 20000, output: nbMixedHideTopID},
	"XCL9V0": {furID: nbFoxFurID, amount: 3, coins: 20000, output: nbMixedHideLegsID},
	"TRR_6n": {furID: nbSunlightAntelopeFurID, amount: 1, coins: 17500, output: nbMixedHideBootsID},
	"q8AtCP": {furID: nbJaguarFurID, amount: 1, coins: 20000, output: nbMixedHideCapeID},
}

// Message step id -> condition step id.
var nbPellemMessageRecipe = map[string]string{
	"qWexjB": "wzrRaR",
	"nVPPRx": "XCL9V0",
	"HL7Y76": "TRR_6n",
	"Mh1vYs": "q8AtCP",
}

func nbPellemCanMake(p *game.Player, r nbPellemRecipe) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	inv := p.Inventory()
	// These cache furs are non-stackable, so every consumed
	// fur frees a slot.
	coinSlot := 0
	if inv.GetAmount(nbCoinsID) == r.coins {
		coinSlot = 1
	}
	return inv.GetAmount(r.furID) >= r.amount &&
		inv.GetAmount(nbCoinsID) >= r.coins &&
		inv.GetFreeSlots()+r.amount+coinSlot >= 1
}

func nbPellemCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e == nil || e.NpcID != nbPellemID ||
		e.Text != "If the player does have the required items:" {
		return nil
	}
	recipe, ok := nbPellemRecipes[e.StepID]
	if !ok {
		return nil
	}
	return nbBoolPtr(nbPellemCanMake(e.Player, recipe))
}

func nbPellemAction(payload any) {
	e, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || e == nil || e.NPCID != nbPellemID || e.Kind != "message" || e.Player == nil {
		return
	}
	recipe, ok := nbPellemRecipes[nbPellemMessageRecipe[e.StepID]]
	if !ok {
		return
	}
	if !nbPellemCanMake(e.Player, recipe) {
		e.Handled = true
		e.Player.SendMessage("You need more inventory space to have Pellem make that.")
		return
	}
	inv := e.Player.Inventory()
	inv.DeleteNumber(recipe.furID, recipe.amount)
	inv.DeleteNumber(nbCoinsID, recipe.coins)
	inv.Adds(recipe.output, 1)
}

// PellemPlugin is npcs/Pellem (members upstream).
var PellemPlugin = plugins.Plugin{
	Name:        "Pellem",
	Description: "Lets Pellem make mixed-hide armour for the transcript's fur and coin costs.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnNpcDialogueCondition(nbPellemCondition)
		api.OnCustomEvent("npc-dialogue:action", nbPellemAction)
	},
}

// ---------------------------------------------------------------------------
// KourendTalismanDrops (achievements/KourendTalismanDrops.plugin.js)
// ---------------------------------------------------------------------------

var nbLizardmen = map[string]bool{
	"Lizardman": true, "Lizardman brute": true, "Lizardman shaman": true,
}

// nbDiaryCompleteRequest is the "diary:is-complete" query;
// the achievementdiaries answerer fills Complete by field
// name (the woodcutting/fishing payload shape).
type nbDiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

func nbKourendTalisman(api *plugins.Api, payload any) {
	e, ok := payload.(*npcdrops.KillChanceEvent)
	if !ok || e == nil || e.NPC == nil || e.Rules == nil || !nbLizardmen[e.Source] {
		return
	}
	diary := &nbDiaryCompleteRequest{Player: e.Player, Diary: "kourend", Tier: "easy"}
	api.EmitCustomEvent("diary:is-complete", diary)
	if !diary.Complete {
		return
	}
	// Patterns ride the npcdrops matcher form: /regex/ is a
	// case-insensitive regexp (upstream's anchored regexes).
	*e.Rules = append(*e.Rules, npcdrops.ChanceRule{
		Pattern: `/^Xeric's talisman \(inert\)$/`, Multiplier: 2,
	})
	// The shaman's main table replaces two of its 40 fang
	// slots with talismans (Wiki). Keeping the total at 500
	// preserves every other main-table probability.
	if e.Source == "Lizardman shaman" {
		*e.Rules = append(*e.Rules, npcdrops.ChanceRule{
			Pattern: `/^Lizardman fang$/`, Multiplier: 38.0 / 40.0,
		})
	}
}

// KourendTalismanDropsPlugin is achievements/KourendTalismanDrops
// (members upstream).
var KourendTalismanDropsPlugin = plugins.Plugin{
	Name:        "KourendTalismanDrops",
	Description: "Doubles Xeric's talisman drops from lizardmen after the easy Kourend diary.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnCustomEvent("npc-drops:chance", func(payload any) {
			nbKourendTalisman(api, payload)
		})
	},
}

// ---------------------------------------------------------------------------
// KillCountMessages (bosses/KillCountMessages.plugin.js +
// bosses/data/kill-count-messages.json, transcribed: dying
// NPC name -> Combat Achievements monster whose count is told)
// ---------------------------------------------------------------------------

var nbKillCountMonsters = map[string]string{
	"Vorkath":                   "Vorkath",
	"Kraken":                    "Kraken",
	"Thermonuclear smoke devil": "Thermonuclear Smoke Devil",
	"Corporeal Beast":           "Corporeal Beast",
	"Kalphite Queen":            "Kalphite Queen",
	"Dagannoth Rex":             "DK: Rex",
	"Dagannoth Prime":           "DK: Prime",
	"Dagannoth Supreme":         "DK: Supreme",
	"Sarachnis":                 "Sarachnis",
	"Giant Mole":                "Giant Mole",
	"King Black Dragon":         "King Black Dragon",
	"Chaos Elemental":           "Chaos Elemental",
	"Chaos Fanatic":             "Chaos Fanatic",
	"Scorpia":                   "Scorpia",
	"Crazy archaeologist":       "Crazy Archaeologist",
	"Deranged archaeologist":    "Deranged Archaeologist",
}

func nbTellKillCount(api *plugins.Api, e *plugins.NpcDeathEvent) {
	if e == nil || e.Killer == nil || e.NPC == nil {
		return
	}
	name := nbNpcName(e.NPC)
	monster, ok := nbKillCountMonsters[name]
	if !ok {
		return
	}
	// "combat-achievements:count" reads the count without
	// changing it; the answerer fills total on the map (the
	// teleportinterface payload shape). No answer (unknown
	// monster / plugin off) leaves total unset: tell nothing.
	request := map[string]any{"player": e.Killer, "monster": monster}
	api.EmitCustomEvent("combat-achievements:count", request)
	total, ok := request["total"].(int)
	if !ok || total <= 0 {
		return
	}
	interfaces.SendBossKillCount(e.Killer,
		fmt.Sprintf("Your %s kill count is: <col=ff0000>%d</col>.", name, total))
}

// KillCountMessagesPlugin is bosses/KillCountMessages
// (members upstream).
var KillCountMessagesPlugin = plugins.Plugin{
	Name:        "KillCountMessages",
	Description: "Tells the kill count on a kill for bosses whose count is kept only by Combat Achievements.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnNpcDeath(func(e *plugins.NpcDeathEvent) {
			nbTellKillCount(api, e)
		})
	},
}

// ---------------------------------------------------------------------------
// GrimstoneDungeon (areas/GrimstoneDungeon.plugin.js)
// ---------------------------------------------------------------------------

// The landings are walkable tiles beside the cached entrances.
var (
	nbGrimstoneDungeonLanding = game.Location{X: 2887, Y: 10481, Z: 0}
	nbGrimstoneIslandLanding  = game.Location{X: 2911, Y: 4067, Z: 0}
)

func nbGrimstoneEnter(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Player == nil || e.ObjectID != nbCaveEntranceID {
		return false
	}
	game.MovePlayerTo(e.Player, nbGrimstoneDungeonLanding)
	return true
}

func nbGrimstoneExit(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Player == nil || e.ObjectID != nbCaveExitID {
		return false
	}
	game.MovePlayerTo(e.Player, nbGrimstoneIslandLanding)
	return true
}

// GrimstoneDungeonPlugin is areas/GrimstoneDungeon (members
// upstream).
var GrimstoneDungeonPlugin = plugins.Plugin{
	Name:        "GrimstoneDungeon",
	Description: "Travel between Grimstone and its dungeon.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnObjectInteractionNamed("Cave entrance", map[string]plugins.ObjectInteractionHandler{
			"Enter": nbGrimstoneEnter,
		})
		api.OnObjectInteractionNamed("Cave exit", map[string]plugins.ObjectInteractionHandler{
			"Exit": nbGrimstoneExit,
		})
	},
}

// ---------------------------------------------------------------------------
// CrombwickManor (areas/CrombwickManor.plugin.js)
// ---------------------------------------------------------------------------

// NpcsBTables carries the cache-resolved ids this file needs:
// Crombwick Manor's two front-door leaves, by gameval name.
type NpcsBTables struct {
	CrombwickDoorIDs map[int]bool
}

var nbTables *NpcsBTables

// LoadNpcsBFromCache resolves the door loc ids against the
// cache (upstream CacheDefinitions.getLocId per click; Go
// resolves once at boot, the cerberus precedent). An unknown
// name is an error, as upstream's lookup would miss every
// click. A nil cache yields empty tables (NoCache mode).
func LoadNpcsBFromCache(defs *cache.CacheDefinitions) (*NpcsBTables, error) {
	tables := &NpcsBTables{CrombwickDoorIDs: map[int]bool{}}
	if defs == nil {
		return tables, nil
	}
	for _, loc := range []string{"slp_mansion_door_l", "slp_mansion_door_r"} {
		id, ok, err := defs.GetLocId(loc)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("upstreamdelta: unknown loc %s", loc)
		}
		tables.CrombwickDoorIDs[id] = true
	}
	return tables, nil
}

// SetNpcsBTables installs the resolved tables. cmd/server
// calls it before hub Load.
func SetNpcsBTables(tables *NpcsBTables) {
	nbTables = tables
}

const nbCrombwickLocked = "The door is locked."

func nbCrombwickOpen(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Player == nil || nbTables == nil ||
		!nbTables.CrombwickDoorIDs[e.ObjectID] {
		return false
	}
	if e.Player.GetDialogueManager() == nil {
		return true
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, nbCrombwickLocked))
	chain.Add(game.NewEndDialogue(1))
	e.Player.GetDialogueManager().StartDialogues(chain)
	return true
}

// CrombwickManorPlugin is areas/CrombwickManor (members
// upstream).
var CrombwickManorPlugin = plugins.Plugin{
	Name:        "CrombwickManor",
	Description: "Crombwick Manor's front doors in Slepe stay locked.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnObjectInteractionNamed("Doors", map[string]plugins.ObjectInteractionHandler{
			"Open": nbCrombwickOpen,
		})
	},
}

func init() {
	plugins.Register(KarimPlugin)
	plugins.Register(ZogresPlugin)
	plugins.Register(PellemPlugin)
	plugins.Register(KourendTalismanDropsPlugin)
	plugins.Register(KillCountMessagesPlugin)
	plugins.Register(GrimstoneDungeonPlugin)
	plugins.Register(CrombwickManorPlugin)
}
