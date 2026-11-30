package construction

// Fixed Construction constants (PHASE60_PLAN.md §1.4,
// House.Construction.js). Cache-resolved ids live on Tables
// (tables.go), never hardcoded here.

// The furniture table's "any nails" object id
// (Data.Construction.js:11).
const anyNailsObj = 32923

// Advert rules (House.Construction.js:90-93): level 50 to
// advertise, 30 minutes per advert.
const AdvertLevel = 50
const AdvertMinutes = 30

// MinuteMs is one minute in milliseconds
// (House.Construction.js:92).
const MinuteMs = 60000

// AdvertTicks is the advert lifetime in world ticks: 30 minutes
// at 100 ticks/minute (House.Construction.js:93).
const AdvertTicks = AdvertMinutes * 100

// HouseBoardLastRow is the last advert-board row
// (House.Construction.js:82).
const HouseBoardLastRow = 200

// HomeSweetHomeTrack is the house loading track
// (House.Construction.js:302-330, HOME_SWEET_HOME_TRACK = 454).
const HomeSweetHomeTrack = 454

// DefaultLoadingJingle is the loading jingle for a style none
// of the recorded houses had (House.Construction.js:130).
const DefaultLoadingJingle = 112

// BuildSound is the hammer sound for building furniture
// (House.Construction.js:57).
const BuildSound = 938

// PortalSound is the house-portal sound
// (House.Construction.js, PORTAL_SOUND = 984).
const PortalSound = 984

// OptionSound is the sound the house-options settings play
// (House.Construction.js, OPTION_SOUND = 2266).
const OptionSound = 2266

// FurnitureEntryScript populates the furniture-build menu
// (House.Construction.js:75).
const FurnitureEntryScript = 1404

// FurnitureListScript populates the furniture list
// (House.Construction.js:76).
const FurnitureListScript = 1406

// HouseBoardRowScript populates the advert-board rows
// (House.Construction.js:81).
const HouseBoardRowScript = 3110

// NameInputScript is the visit-name input script (meslayer_mode8,
// answered by resume_p_namedialog — House.Construction.js).
const NameInputScript = 109

// HouseKickOption is the kick option index in the house options
// (House.Construction.js, HOUSE_KICK_OPTION = 7).
const HouseKickOption = 7

// MinimapOff is the minimap-state varbit value while the house
// loading screen shows (House.Construction.js).
const MinimapOff = 2

// YanilleHouseLocationID is the Yanille house location id
// (House.Construction.js:60).
const YanilleHouseLocationID = 6

// YanilleHousePortalLocation is the Yanille house portal tile
// (House.Construction.js:62).
const YanilleHousePortalX = 2542
const YanilleHousePortalY = 3097

// VisitPrompt is the visit-name input prompt
// (House.Construction.js, VISIT_PROMPT).
const VisitPrompt = "Enter name:"

// VisitOffline is the visit refusal for an offline player
// (House.Construction.js, VISIT_OFFLINE).
const VisitOffline = "That player is offline, or has privacy mode enabled."

// IronmanVisit is the visit refusal for ironmen
// (House.Construction.js, IRONMAN_VISIT).
const IronmanVisit = "Ironmen do not visit their friends.<br>Ironmen stand alone."

// ToolStores are the workshop tool-store buildable keys in
// upgrade order (House.Construction.js:55).
var ToolStores = []string{"TOOL_STORE_1", "TOOL_STORE_2", "TOOL_STORE_3", "TOOL_STORE_4", "TOOL_STORE_5"}

// NailIDsByGameval lists the nail item gameval names in use
// order, dragon to bronze (House.Construction.js:51-53: with
// several kinds carried, the higher tier goes first).
var nailGamevals = []string{
	"dragon_nails", "rune_nails", "adamantite_nails",
	"mithril_nails", "black_nails", "steel_nails",
	"iron_nails", "bronze_nails",
}

// HammerGamevals are the hammer items in TS order
// (House.Construction.js:45-46): gameval name ("" when the
// cache has no gameval for the item) and display name. The
// off-hand Imcando hammer's gameval is "imcando_hammer_offhand"
// (probe, rev-242 cache).
var hammerGamevals = [][2]string{
	{"hammer", "Hammer"},
	{"imcando_hammer", "Imcando hammer"},
	{"imcando_hammer_offhand", "Imcando hammer (off-hand)"},
}

// SawGamevals are the saw items in TS order
// (House.Construction.js:47-48). Amy's saw has no gameval name
// in the rev-242 cache (probed: amys_saw, amy_saw,
// amys_saw_offhand and variants all answer not-found), so both
// Amy's saws resolve by display name — the runecrafting
// display-name precedent.
var sawGamevals = [][2]string{
	{"saw", "Saw"},
	{"crystal_saw", "Crystal saw"},
	{"", "Amy's saw"},
	{"", "Amy's saw (off-hand)"},
}

// Cache table ids (Data.Construction.js:1-60): furniture (110),
// poh_room (111), poh_hotspot (112). The load resolves them by
// gameval name and verifies the ids match.
const (
	furnitureTableID  = 110
	pohRoomTableID    = 111
	pohHotspotTableID = 112
)
