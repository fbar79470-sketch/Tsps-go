package castlewars

// Slice 2 (worker B) shared data and state for the supplies
// units: Supplies, Bandages, Bracelet, Cloaks, RewardShop,
// Scoreboard, Settings, Practice and the waiting-room
// god-form transformation. Behaviour lives in supplies.go,
// bracelet.go, shop.go, scoreboard.go, settings.go,
// practice.go and waitingroom.go; registration is
// registerSuppliesUnit (supplies.go), wired through the
// state.registerSupplies hook.
//
// Named gaps (fail-closed where a seam is absent):
//   - Cache ids (god forms, scoreboard, plaudits varp,
//     blocked orbs) resolve through SetDefinitions; until
//     the coordinator wires it those reads answer "absent"
//     and the dependent behaviour stays off.
//   - ItemAliases has no Go form, so Castle Wars ammunition
//     does not fire as dragon ammunition; the outside-arena
//     restriction still applies.
//   - Practice bots themselves are slice 3: settings can be
//     edited and a practice join queues the player, but no
//     bots spawn, and the practice helpers in practice.go
//     take their NPC list / emit / route seams as inputs.
//   - No combat:shove-rules emitter exists in Go yet; the
//     Settings handler is registered for when one lands.

import (
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Supply table object ids (Data SUPPLY_TABLES; ids from the
// generated ObjectIdentifiers, cache-derived).
const (
	objSupplyTableBandages1  = 56222 // TABLE_450
	objSupplyTableBandages2  = 56223 // TABLE_451
	objSupplyTableBrew1      = 56224 // TABLE_452
	objSupplyTableBrew2      = 56225 // TABLE_453
	objSupplyTableBrew3      = 40432 // TABLE_349
	objSupplyTableBucket     = 56226 // TABLE_454
	objSupplyTablePouch1     = 56227 // TABLE_455
	objSupplyTablePouch2     = 56228 // TABLE_456
	objSupplyTableBarricade  = 4461  // TABLE_44
	objSupplyTableExplosive  = 4463  // TABLE_46
	objSupplyTablePickaxe    = 4464  // TABLE_47
	objSupplyTableToolkit    = 4459  // TABLE_42
	objSupplyTableRope       = 4462  // TABLE_45
	objSupplyTableRock       = 4460  // TABLE_43
	supplyTakeFiveClick      = 2
	supplyPotionArea         = "castle-wars"
	supplySpellbookParam     = 336
	supplyLunarSpellbookIdx  = 2
	supplyPouchSpellParam    = 2259
	braceletStoredChargesKey = "castlewars:bracelet-charges"
	braceletAutoChargeKey    = "castlewars:bracelet-auto-charge"
	plauditsAttributeKey     = "castlewars:plaudits"
	plauditsShopName         = "cw_shop_data"
	plauditsCurrencyName     = "omnishop_currency_cw_plaudits"
	plauditsVarpName         = "castlewars_plaudits"
	plauditsMax              = 0x7fffffff
	scoreboardLocName        = "castlewars_scoreboard"
	scoreboardInterfaceName  = "castlewars_score"
	scoreboardGamesKey       = "castlewars:games-played"
	scoreboardWinsKey        = "castlewars:wins"
	scoreboardLossesKey      = "castlewars:losses"
	scoreboardDefaultFile    = "data/saves/castle-wars-scoreboard.json"
	waitingFormMessage       = "You can't do that while transformed in the Castle Wars waiting room."
)

// supplyTable is one supply table's item and take message.
type supplyTable struct {
	itemID  int
	message string
}

var supplyTables = map[int]supplyTable{
	objSupplyTableBandages1: {itemBandages, "You get some bandages."},
	objSupplyTableBandages2: {itemBandages, "You get some bandages."},
	objSupplyTableBrew1:     {itemBrew4, "You get a Castlewars brew."},
	objSupplyTableBrew2:     {itemBrew4, "You get a Castlewars brew."},
	objSupplyTableBrew3:     {itemBrew4, "You get a Castlewars brew."},
	objSupplyTableBucket:    {itemBucket, "You get a bucket."},
	objSupplyTablePouch1:    {itemRunePouch, "You get a rune pouch with unlimited combat runes for this game."},
	objSupplyTablePouch2:    {itemRunePouch, "You get a rune pouch with unlimited combat runes for this game."},
	objSupplyTableBarricade: {itemBarricade, "You get a barricade."},
	objSupplyTableExplosive: {itemExplosivePotion, "You get an explosive potion."},
	objSupplyTablePickaxe:   {itemBronzePickaxe, "You get a bronze pickaxe for mining."},
	objSupplyTableToolkit:   {itemToolkit, "You get a toolkit."},
	objSupplyTableRope:      {itemRope, "You get some rope."},
	objSupplyTableRock:      {itemRock, "You get a rock."},
}

// braceletChargesOf is how many charges a bracelet id holds
// (BRACELET_NEXT runs (3) -> (2) -> (1) -> gone, so a
// bracelet's place in it gives its charges); 0 for anything
// else.
func braceletChargesOf(itemID int) int {
	switch itemID {
	case itemBracelet3:
		return 3
	case itemBracelet2:
		return 2
	case itemBracelet1:
		return 1
	}
	return 0
}

// cwSettings is Lanthus' practice settings (Settings
// DEFAULTS).
type cwSettings struct {
	teamSize   int
	opponent   string // "none" / "mixed" / "scorer" / "defender"
	barricades int
	botTier    string // "maxed" / "novice" / "intermediate" / "veteran"
}

func defaultCWSettings() cwSettings {
	return cwSettings{teamSize: 30, opponent: "mixed", barricades: 10, botTier: "maxed"}
}

// botTierOptions are the practice bot combat tiers below
// maxed (PvpTierLoadouts TIER_OPTIONS).
var botTierOptions = [][2]string{
	{"Novice", "novice"},
	{"Intermediate", "intermediate"},
	{"Veteran", "veteran"},
}

// godForm is one portal god's waiting-room form
// (WaitingRoom GOD_PARAMS / FORM_GAMEVALS / FORM_NAMES).
type godForm struct {
	key     string
	param   int
	gameval string
	name    string
}

var godForms = []godForm{
	{"saradomin", 40, "castlewars_rabbit", "rabbit"},
	{"zamorak", 41, "castlewars_imp", "imp"},
	{"guthix", 42, "castlewars_sheep", "sheep"},
}

func godFormByKey(key string) (godForm, bool) {
	for _, form := range godForms {
		if form.key == key {
			return form, true
		}
	}
	return godForm{}, false
}

// godKeyForTeam is the portal god a team portal invokes
// (the Guthix portal is teamNone).
func godKeyForTeam(t team) string {
	switch t {
	case teamSaradomin:
		return "saradomin"
	case teamZamorak:
		return "zamorak"
	}
	return "guthix"
}

// suppliesDefs is the cache-definition surface the slice 2
// units read (core.CacheDefinitions upstream).
// *cache.CacheDefinitions satisfies it.
type suppliesDefs interface {
	GetNpcId(name string) (int, bool, error)
	GetLocId(name string) (int, bool, error)
	GetInterfaceId(name string) (int, bool, error)
	GetComponentId(name string) (int, bool, error)
	GetVarpId(name string) (int, bool, error)
	GetDbRowName(id int) (string, bool, error)
	GetItem(id int) *cache.ObjType
	GetSpellName(widgetID, itemID int) (string, bool)
	GetSpellByName(name string) (cache.SpellRef, bool)
}

// suppliesState is the slice 2 units' mutable state, hung
// off state.supplies so tests get an isolated copy per
// state. mu guards the maps and settings; helpers take it
// themselves and never hold it across player calls that can
// re-enter (prompts, emits).
type suppliesState struct {
	mu           sync.Mutex
	defs         suppliesDefs
	membersWorld bool

	braceletEffect map[*game.Player]bool
	pendingForm    map[*game.Player]string // portal god key
	transformed    map[*game.Player]bool

	settings cwSettings
	practice bool

	scoreboardFile   string
	scoreboardLoaded bool
	scoreboardWins   [3]int // by team

	// Seams with no Go engine equivalent yet; nil is the
	// fail-closed default named in the file header.
	tileBlocked   func(loc game.Location, p *game.Player) bool
	emitItemOnNpc func(e *plugins.PluginItemOnNpcEvent) bool
	reachedEntity func(p *game.Player, npc *game.NPC) bool
	planRoute     func(p *game.Player, from, to game.Location, blocked map[[2]int]bool) []game.Location
}

func newSuppliesState() *suppliesState {
	return &suppliesState{
		membersWorld:   true,
		braceletEffect: map[*game.Player]bool{},
		pendingForm:    map[*game.Player]string{},
		transformed:    map[*game.Player]bool{},
		settings:       defaultCWSettings(),
		scoreboardFile: scoreboardDefaultFile,
	}
}

// sup returns the slice 2 state, building it on first use
// for states constructed before the field existed in tests.
func (s *state) sup() *suppliesState {
	if s.supplies == nil {
		s.supplies = newSuppliesState()
	}
	return s.supplies
}

// SetDefinitions installs the cache definitions the slice 2
// units resolve gamevals/params through (coordinator
// wiring, the karamja.SetDefinitions precedent). Nil clears
// them, returning the units to their fail-closed defaults.
func SetDefinitions(defs *cache.CacheDefinitions) {
	if defs == nil {
		shared.sup().defs = nil
		return
	}
	shared.sup().defs = defs
}

// SetMembersWorld installs the members-world flag the reward
// shop reads (WorldDefinition.isMembersWorld upstream;
// coordinator wiring). The plugin is members-only, so this
// only matters if that gate ever loosens; it defaults true.
func SetMembersWorld(members bool) {
	shared.sup().membersWorld = members
}

// attrInt reads an integer player attribute tolerantly
// (attributes round-trip through saves as JSON numbers).
func attrInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

// requirePlaying refuses out loud for castle-only objects
// (Game requirePlaying).
func (s *state) requirePlaying(p *game.Player) bool {
	if s.isPlaying(p) {
		return true
	}
	if p != nil {
		p.SendMessage("You can only do that during a game of Castle Wars.")
	}
	return false
}

// inActiveArena is Supplies inActiveArena: playing, in the
// game area, inside the arena bounds.
func (s *state) inActiveArena(p *game.Player) bool {
	return p != nil && s.isPlaying(p) && p.Area() == s.gameArea && inGameBounds(p.Location())
}

// suppliesSender is the session seam the scoreboard and
// waiting-form tab handling send through.
type suppliesSender interface {
	SendInterface(id int)
	SendString(text string, uid int)
	CloseSubInterface(uid int)
	SendTabInterface(tabID, interfaceID int)
	SendGameframeTabSetup(group int)
}

func suppliesSenderOf(p *game.Player) suppliesSender {
	if p == nil || p.Session == nil {
		return nil
	}
	snd, _ := p.Session.(suppliesSender)
	return snd
}
