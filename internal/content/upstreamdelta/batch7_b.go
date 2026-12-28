// Phase 145 upstream delta batch 7 (worker B): the
// EchoBosses entry only, transcribed from tsps-main
// server/plugins/modes/EchoBosses.plugin.js +
// modes/echobosses/{Actors,Sessions,Loot,Progress}.
// EchoBosses.js (524 LOC, members). The Wiki Echo
// profiles and unique tables (upstream
// data/definitions/npc-encounter-variants.json) and the
// echo-orb item per boss (modes/data/league-echo-orbs
// .json, item names resolved through ItemIdentifiers)
// are transcribed as numbers below; no verbatim imports
// or upstream files.
//
// Dependency census: EchoBosses itself depends on no
// boss adapter. It is the shared session/loot/progress
// core the separate Echo adapter entries drive through
// custom events — bosses/*/Echo*.js (+ EchoFight.*,
// gauntlet Echo.Gauntlet, and the claim/configure/
// completed calls inside the Amoxliatl/Grotesque/KBD
// units) emit echo-boss:claim/validate/configure/
// completed/release and listen for echo-boss:start;
// modes/league/EchoOrbs.LeagueMode.js owns the
// echo-boss:entry prompt and emits echo-boss:start.
// None of those entries is ported here, so until they
// land nothing claims a session and this entry is inert
// in play (the Go Cerberus/KBD/Hespori ports emit
// echo-boss:entry, which still has no Go consumer).
// items/EchoItems.js is independent both ways (a
// league:profile query); the echo equipment effects are
// that entry's, not this one's. CollectionLog,
// CombatAchievements, LeagueTasks and LeagueMode
// Statistics upstream skip NPCs carrying the
// echo-boss:encounter attribute this entry sets; their
// Go ports do not check it yet, so normal kill credit,
// drops and orb rolls are not yet skipped for Echo
// actors (named gap, theirs to close).
//
// Seam census (HEAD 520edd1): no Go echo-boss handling
// existed beyond the entry emits above. The seams used
// all exist: custom events, PersistAttribute,
// OnServerStartup/Shutdown, OnPlayerLogin/Logout/
// Disconnect/Death, GetPluginConfig, Core().Cycle,
// cache gameval/db-row/struct/varbit reads through
// SetDefinitionsBatch7B (the batch6 precedent), NPC
// SetDefinition/SetHitpoints/SetAttribute, HitQueue
// DropHitsFrom/Clear, Combat.Reset, game.SendVarbit,
// the ground-item manager, and the typed
// npc-drops:roll payload. League membership reads the
// Common.LeagueMode rule directly (Profile "league" +
// the league:type attribute == 6); no Go code sets
// league:type yet (LeagueMode is unported), so claim
// and progress fail closed until it lands.
//
// Wiring the coordinator must add (pluginwiring
// newPluginHub, beside the batch 6 setters, before hub
// Load): upstreamdelta.SetDefinitionsBatch7B(defs).
// Optionally, where the definition store is in scope:
// upstreamdelta.SetBatch7BNpcDefinition(func(id int)
// game.NPCDefinition { return store.NPC(id) }) so dress
// reads the normal form's stats as upstream does;
// unwired it reads the spawned NPC's own definition.
// Unwired definitions fail closed: startup logs the
// gap, configure never dresses, progress varbits are
// skipped (messages, tasks and statistics still run).
//
// Named gaps, fail-closed or degraded:
//   - Go has no per-instance combat override, max-
//     hitpoints override or NPC type customisation
//     (setCombatOverride/setMaxHitpoints/
//     setTypeCustomisation upstream). Dress instead
//     wraps the NPC's definition (the magearena
//     SetDefinition precedent): stats, max hit, attack
//     speed, hitpoints cap, combat level and name read
//     as the Echo profile through every definition
//     assertion combat makes. The Echo models and
//     recolours are resolved from cache and kept for
//     EchoBossTypeCustomisationOf, but no sync seam
//     sends them, so the actor still looks like the
//     normal boss. Status immunities/weaknesses stay
//     the normal boss's, as upstream.
//   - Loot delivery's fallback emits the typed
//     npc-drops:roll (no countKill/echo fields in the
//     Go payload, so roll listeners cannot tell an Echo
//     unique from a normal drop) and npc-drops:place;
//     place has no Go answerer, so unanswered drops are
//     placed locally owner-only through the ground-item
//     manager, and lost if no manager is installed
//     (the received mark is already saved, as upstream
//     saves before delivering).
//   - Progress publish with unresolved native counters
//     skips the varbit sends instead of upstream's
//     throw, so task credit and persistence still land.
//   - Progress login runs on OnPlayerLogin as well as
//     league:login (nobody emits the latter in Go yet);
//     both are idempotent, statistics may emit twice
//     once LeagueMode lands.
//   - Sessions, actors and customisations are
//     in-memory only, as upstream (module Map/Set).
package upstreamdelta

import (
	"crypto/rand"
	"fmt"
	"math"
	mathrand "math/rand/v2"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (worker B batch 7; batch7b-prefixed) ---

const (
	batch7bLootAttr      = "echo-boss:loot"
	batch7bProgressAttr  = "echo-boss:progress"
	batch7bEncounterAttr = "echo-boss:encounter"
	batch7bLeagueType    = 6 // Demonic Pacts
	batch7bMaxCount      = 2147483647
)

// EchoBossMaxHit is one labelled per-attack maximum a
// configure answers (Actors.dress maxHits).
type EchoBossMaxHit struct {
	Label  string
	MaxHit int
}

// EchoBossItem is one delivered Echo unique.
type EchoBossItem struct {
	ItemID int
	Amount int
}

// EchoBossClaimEvent is "echo-boss:claim" {player, boss,
// token}: Token is answered with the session token when
// the claim is accepted, left empty otherwise.
type EchoBossClaimEvent struct {
	Player *game.Player
	Boss   string
	Token  string
}

// EchoBossValidateEvent is "echo-boss:validate" {player,
// boss, token, valid}.
type EchoBossValidateEvent struct {
	Player *game.Player
	Boss   string
	Token  string
	Valid  bool
}

// EchoBossConfigureEvent is "echo-boss:configure"
// {player, boss, role, npc, token, configured, maxHits,
// timeFromNow}.
type EchoBossConfigureEvent struct {
	Player      *game.Player
	Boss        string
	Role        string
	NPC         *game.NPC
	Token       string
	Configured  bool
	MaxHits     []EchoBossMaxHit
	TimeFromNow bool
}

// EchoBossCompletedEvent is "echo-boss:completed"
// {player, boss, token, npcs, location, queueReward,
// deliver}: QueueReward/Deliver, when set, receive the
// rolled uniques instead of the ground fallback.
type EchoBossCompletedEvent struct {
	Player      *game.Player
	Boss        string
	Token       string
	NPCs        []*game.NPC
	Location    game.Location
	HasLocation bool
	QueueReward func(items []EchoBossItem)
	Deliver     func(items []EchoBossItem)
}

// EchoBossReleaseEvent is "echo-boss:release" {player,
// token}.
type EchoBossReleaseEvent struct {
	Player *game.Player
	Token  string
}

// EchoBossCreditedEvent is "echo-boss:credited" {player,
// boss, token, killCount, ticks}.
type EchoBossCreditedEvent struct {
	Player    *game.Player
	Boss      string
	Token     string
	KillCount int
	Ticks     int64
}

// EchoBossProgressEvent is "echo-boss:progress" {player,
// total, distinct, kills}: the totals are answered in
// place for a league character with readable progress.
type EchoBossProgressEvent struct {
	Player   *game.Player
	Total    int
	Distinct int
	Kills    map[string]int
}

// EchoBossTypeCustomisation is what a dressed actor
// shows in place of the normal form (Actors.
// typeCustomisation): Echo name, Wiki combat level, and
// the Echo stub's models/recolours (or the recorded /
// db-row model). Name and level also ride the wrapped
// definition; models/recolours await a sync seam.
type EchoBossTypeCustomisation struct {
	Name        string
	CombatLevel int
	HasLevel    bool
	Models      []int
	Recolours   [][2]int
}

type batch7bSession struct {
	player    *game.Player
	boss      string
	token     string
	actors    map[*game.NPC]bool
	state     string // active, committing, completed, failed
	startedAt int64
}

type batch7bCounter struct {
	id      int
	maximum int
}

type batch7bRegionCounters struct {
	boss        string
	kills, best batch7bCounter
}

type batch7bState struct {
	api  *plugins.Api
	emit func(name string, payload any)

	defs          *cache.CacheDefinitions
	npcDefinition func(id int) game.NPCDefinition
	resolved      map[string]*batch7bResolvedRole
	counters      []batch7bRegionCounters

	sessions map[*game.Player]*batch7bSession
	customs  map[*game.NPC]EchoBossTypeCustomisation

	// Test seams; nil means the live route.
	randFloatFn func() float64
	cycleFn     func() int64
	tokenFn     func() string
	configFn    func(key string, def any) any
	logFn       func(format string, args ...any)
	groundFn    func(p *game.Player, itemID, amount int, loc game.Location)
}

func newBatch7bState() *batch7bState {
	return &batch7bState{
		sessions: map[*game.Player]*batch7bSession{},
		customs:  map[*game.NPC]EchoBossTypeCustomisation{},
	}
}

var batch7b = newBatch7bState()

func (s *batch7bState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
}

func (s *batch7bState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *batch7bState) logf(format string, args ...any) {
	if s.logFn != nil {
		s.logFn(format, args...)
		return
	}
	if s.api != nil && s.api.Core() != nil && s.api.Core().Logger() != nil {
		s.api.Core().Logger().Printf(format, args...)
	}
}

// SetDefinitionsBatch7B installs the cache definitions
// the Echo gamevals, stub models, db-row model and
// native counters resolve through. The coordinator
// wiring must call it before hub Load; unwired, dress
// fails closed and progress varbits are skipped.
func SetDefinitionsBatch7B(defs *cache.CacheDefinitions) {
	batch7b.defs = defs
	batch7b.resolved = nil
	batch7b.counters = nil
}

// SetBatch7BNpcDefinition installs the normal-form
// definition lookup dress reads base stats from
// (upstream NpcDefinition.forId(normalId).getStats()).
// Optional: unwired, the spawned NPC's own definition
// is the base, so stat slots the profile omits (6, 8,
// 15-17) come from the spawned form, not the normal one.
func SetBatch7BNpcDefinition(fn func(id int) game.NPCDefinition) {
	batch7b.npcDefinition = fn
}

// EchoBossTypeCustomisationOf answers a dressed actor's
// type customisation, for a future sync seam.
func EchoBossTypeCustomisationOf(npc *game.NPC) (EchoBossTypeCustomisation, bool) {
	custom, ok := batch7b.customs[npc]
	return custom, ok
}

func (s *batch7bState) randFloat() float64 {
	if s.randFloatFn != nil {
		return s.randFloatFn()
	}
	return mathrand.Float64()
}

func (s *batch7bState) cycle() int64 {
	if s.cycleFn != nil {
		return s.cycleFn()
	}
	if s.api != nil && s.api.Core() != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

func (s *batch7bState) newToken() string {
	if s.tokenFn != nil {
		return s.tokenFn()
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("echo-%d", s.cycle())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (s *batch7bState) pluginConfig(key string, def any) any {
	if s.configFn != nil {
		return s.configFn(key, def)
	}
	if s.api != nil {
		return s.api.GetPluginConfig(key, def)
	}
	return def
}

func init() {
	plugins.Register(EchoBossesPlugin)
}

// EchoBossesPlugin is the EchoBosses entry (members):
// Leagues VI Echo encounters using normal-mechanics
// placeholders.
var EchoBossesPlugin = plugins.Plugin{
	Name:        "EchoBosses",
	Description: "Leagues VI Echo encounters using normal-mechanics placeholders.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch7b.attach(api)
		api.PersistAttribute(batch7bLootAttr, map[string]any{
			"version": 1, "kills": map[string]any{}, "received": map[string]any{},
		})
		api.PersistAttribute(batch7bProgressAttr, map[string]any{
			"version": 1, "kills": map[string]any{}, "best": map[string]any{},
		})
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { batch7b.batch7bCheck() })
		api.OnCustomEvent("echo-boss:claim", batch7b.batch7bClaim)
		api.OnCustomEvent("echo-boss:validate", batch7b.batch7bValidate)
		api.OnCustomEvent("echo-boss:configure", batch7b.batch7bConfigure)
		api.OnCustomEvent("echo-boss:completed", batch7b.batch7bCompleted)
		api.OnCustomEvent("echo-boss:release", batch7b.batch7bRelease)
		api.OnCustomEvent("echo-boss:credited", batch7b.batch7bCreditedEvent)
		api.OnCustomEvent("echo-boss:progress", batch7b.batch7bProgressEvent)
		api.OnCustomEvent("league:login", batch7b.batch7bLeagueLogin)
		api.OnPlayerLogin(func(ev *plugins.PlayerLoginEvent) {
			if ev != nil {
				batch7b.batch7bLogin(ev.Player)
			}
		})
		api.OnPlayerLogout(func(ev *plugins.PlayerLogoutEvent) {
			if ev != nil {
				batch7b.batch7bLeave(ev.Player)
			}
		})
		api.OnPlayerDisconnect(func(ev *plugins.PlayerDisconnectEvent) {
			if ev != nil {
				batch7b.batch7bLeave(ev.Player)
			}
		})
		api.OnPlayerDeath(func(ev *plugins.PlayerDeathEvent) {
			if ev != nil {
				batch7b.batch7bLeave(ev.Player)
			}
		})
		api.OnServerShutdown(func(*plugins.ServerLifecycleEvent) { batch7b.batch7bShutdown() })
	},
}

// --- transcribed data ----------------------------------------------
//
// Profiles: the Wiki Echo profile per role (combat
// level, hitpoints, max hit, attack speed, the
// STAT_SLOTS stat values in slot order 0,1,2,3,4,5,7,9,
// 10,11,12,13,14, and the labelled max hits). A max hit
// of -1 is a profile that omits it (the normal boss's
// stays). Uniques: item id and 1-in-N rate per boss
// (quantity always 1). Orbs: the echo orb item a boss's
// claim requires carried.

type batch7bProfile struct {
	combatLevel int
	hitpoints   int
	maxHit      int
	attackSpeed int
	stats       [13]int
	maxHits     []EchoBossMaxHit
}

type batch7bRole struct {
	boss, role string
	normal     string // gameval of the normal form
	echo       string // gameval of the Echo stub, "" if none
	echoRow    string // leagues_echo_bosses row, "" if none
	models     []int  // recorded model list, worn in place of either
	name       string // recorded name, "" for "<normal> (Echo)"
	profile    batch7bProfile
}

var batch7bStatSlots = [13]int{0, 1, 2, 3, 4, 5, 7, 9, 10, 11, 12, 13, 14}

var batch7bRoles = []batch7bRole{
	{boss: "amoxliatl", role: "boss", normal: "amoxliatl", echoRow: "leagues_echo_amoxliatl",
		models:  []int{60338, 54437, 60339},
		profile: batch7bProfile{328, 650, 93, 8, [13]int{0, 0, 80, 0, 240, 0, 160, 0, 100, 100, 40, 20, 40}, nil}},
	{boss: "cerberus", role: "boss", normal: "cerberus_attacking", echo: "league_6_cerberus",
		profile: batch7bProfile{477, 1620, 79, 6, [13]int{275, 275, 115, 275, 275, 50, 50, 50, 50, 100, 25, 70, 70}, nil}},
	{boss: "corrupted-hunllef", role: "boss", normal: "crystal_hunllef_melee_hm", echo: "league_6_crystal_hunllef_melee",
		profile: batch7bProfile{1117, 1100, 85, 4, [13]int{300, 300, 259, 276, 264, 90, 90, 90, 20, 20, 20, 20, 20}, nil}},
	{boss: "dagannoth-kings", role: "rex", normal: "dagcave_melee_boss", echo: "league_6_dagcave_melee_boss",
		profile: batch7bProfile{454, 1800, -1, 5, [13]int{400, 400, 255, 255, 0, 0, 0, 0, 100, 100, 100, 10, 100}, nil}},
	{boss: "dagannoth-kings", role: "prime", normal: "dagcave_magic_boss", echo: "league_6_dagcave_magic_boss",
		profile: batch7bProfile{454, 1800, -1, 5, [13]int{255, 255, 255, 0, 400, 0, 0, 0, 100, 100, 100, 100, 10}, nil}},
	{boss: "dagannoth-kings", role: "supreme", normal: "dagcave_ranged_boss", echo: "league_6_dagcave_ranged_boss",
		profile: batch7bProfile{681, 1800, 26, 5, [13]int{255, 128, 255, 550, 255, 0, 0, 0, 10, 10, 10, 100, 150}, nil}},
	{boss: "grotesque-guardians", role: "dawn", normal: "gargboss_dawn_phase1", echo: "league_6_gg_dawn_alive",
		profile: batch7bProfile{228, 450, 12, 6, [13]int{140, 140, 100, 140, 100, 0, 0, 0, 0, 0, 0, 80, 0}, nil}},
	{boss: "grotesque-guardians", role: "dusk", normal: "gargboss_dusk_phase2_attacking", echo: "league_6_gg_dusk_alive",
		profile: batch7bProfile{656, 1080, 32, 6, [13]int{345, 287, 187, 387, 262, 0, 0, 0, 0, 0, 0, 0, 0},
			[]EchoBossMaxHit{{"flame cone", 32}, {"trample", 32}}}},
	// Phase 4 is a size-6 form with its own rig; the only
	// Echo Dusk is size 4. The Wiki gives Dusk one Echo
	// profile (its phase-4 form's), shared with dusk.
	{boss: "grotesque-guardians", role: "dusk-final", normal: "gargboss_dusk_phase4",
		profile: batch7bProfile{656, 1080, 32, 6, [13]int{345, 287, 187, 387, 262, 0, 0, 0, 0, 0, 0, 0, 0},
			[]EchoBossMaxHit{{"flame cone", 32}, {"trample", 32}}}},
	{boss: "hespori", role: "boss", normal: "hespori", echo: "league_6_hespori",
		profile: batch7bProfile{426, 900, 52, 6, [13]int{1, 1, 120, 200, 250, 0, 150, 150, 60, 20, 60, 80, 80},
			[]EchoBossMaxHit{{"Magic", 52}}}},
	{boss: "kalphite-queen", role: "ground", normal: "kalphite_queen", echo: "league_6_kalphite_queen",
		profile: batch7bProfile{499, 561, 38, 4, [13]int{375, 375, 300, 1, 165, 0, 0, 0, 50, 50, 10, 65, 65},
			[]EchoBossMaxHit{{"melee", 38}, {"ranged", 35}, {"magic", 49}}}},
	{boss: "kalphite-queen", role: "air", normal: "kalphite_flyingqueen", echo: "league_6_kalphite_flyingqueen",
		profile: batch7bProfile{748, 561, 38, 4, [13]int{375, 375, 300, 1, 165, 0, 0, 0, 50, 50, 10, 10, 10},
			[]EchoBossMaxHit{{"melee", 38}, {"ranged", 35}, {"magic", 49}}}},
	{boss: "king-black-dragon", role: "boss", normal: "king_dragon", echoRow: "leagues_echo_kbd",
		profile: batch7bProfile{414, 840, -1, 4, [13]int{300, 300, 300, 1, 252, 0, 0, 0, 60, 90, 90, 80, 70}, nil}},
	// Live's capitalisation, not the cache name's.
	{boss: "thermonuclear-smoke-devil", role: "boss", normal: "smoke_devil_boss", echo: "league_6_smoke_devil_boss",
		name: "Thermonuclear Smoke Devil (Echo)",
		profile: batch7bProfile{602, 1200, 51, 2, [13]int{230, 220, 324, 387, 15, 0, 0, 0, 11, 4, 9, 800, 90},
			[]EchoBossMaxHit{{"Magic/Ranged", 51}}}},
}

type batch7bUnique struct {
	itemID int
	outOf  int
}

var batch7bUniques = map[string][]batch7bUnique{
	"amoxliatl":                 {{33243, 30}},              // Infernal tecpatl
	"cerberus":                  {{33249, 25}},              // Fang of the hound
	"corrupted-hunllef":         {{30384, 15}},              // Crystal blessing
	"dagannoth-kings":           {{33247, 25}},              // V's helm
	"grotesque-guardians":       {{33255, 25}},              // Lithic sceptre
	"hespori":                   {{33245, 15}},              // Nature's recurve
	"kalphite-queen":            {{30373, 20}},              // Drygore blowpipe (empty)
	"king-black-dragon":         {{33251, 25}},              // King's barrage
	"thermonuclear-smoke-devil": {{30371, 25}, {33253, 25}}, // Devil's element, Shadowflame quadrant
}

// The echo orb each boss's claim requires carried
// (league-echo-orbs.json item names through
// ItemIdentifiers).
var batch7bOrbs = map[string]int{
	"cerberus":                  30393, // ASGARNIA_ECHO_ORB
	"kalphite-queen":            30394, // DESERT_ECHO_ORB
	"dagannoth-kings":           30395, // FREMENNIK_ECHO_ORB
	"thermonuclear-smoke-devil": 30396, // KANDARIN_ECHO_ORB
	"grotesque-guardians":       30397, // MORYTANIA_ECHO_ORB
	"corrupted-hunllef":         30398, // TIRANNWN_ECHO_ORB
	"king-black-dragon":         30399, // WILDERNESS_ECHO_ORB
	"hespori":                   30400, // KOUREND_ECHO_ORB
	"amoxliatl":                 30401, // VARLAMORE_ECHO_ORB
}

// Each boss's region (native counter varbits) and
// kill-count message name, in upstream REGIONS order.
var batch7bBosses = []struct{ boss, region, name string }{
	{"cerberus", "asgarnia", "Cerberus (Echo)"},
	{"kalphite-queen", "desert", "Kalphite Queen (Echo)"},
	{"dagannoth-kings", "fremennik", "Dagannoth Kings (Echo)"},
	{"thermonuclear-smoke-devil", "kandarin", "Thermonuclear Smoke Devil (Echo)"},
	{"grotesque-guardians", "morytania", "Grotesque Guardians (Echo)"},
	{"corrupted-hunllef", "tirannwn", "Corrupted Hunllef (Echo)"},
	{"king-black-dragon", "wilderness", "King Black Dragon (Echo)"},
	{"hespori", "kourend", "Hespori (Echo)"},
	{"amoxliatl", "varlamore", "Amoxliatl (Echo)"},
}

var batch7bUniqueTasks = []struct {
	threshold int
	id        string
}{{1, "defeat-1-unique-echo-boss"}, {2, "defeat-2-unique-echo-bosses"},
	{3, "defeat-3-unique-echo-bosses"}, {4, "defeat-4-unique-echo-bosses"}}

var batch7bTotalTasks = []struct {
	threshold int
	id        string
}{{25, "defeat-25-echo-bosses"}, {75, "defeat-75-echo-bosses"}, {150, "defeat-150-echo-bosses"}}

// --- attribute state helpers ---------------------------------------
//
// Saved shapes are upstream's JSON objects; after a save
// round-trip numbers read float64. A malformed saved
// state reads nil and is never overwritten.

func batch7bNumber(value any) (int, bool) {
	switch n := value.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case uint32:
		if n <= batch7bMaxCount {
			return int(n), true
		}
	case int64:
		if n >= math.MinInt32 && n <= math.MaxInt32 {
			return int(n), true
		}
	case float64:
		if n == math.Trunc(n) && math.Abs(n) <= batch7bMaxCount {
			return int(n), true
		}
	}
	return 0, false
}

func batch7bCountMap(value any) (map[string]int, bool) {
	raw, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	counts := make(map[string]int, len(raw))
	for key, entry := range raw {
		count, ok := batch7bNumber(entry)
		if !ok || count < 0 || count > batch7bMaxCount {
			return nil, false
		}
		counts[key] = count
	}
	return counts, true
}

func batch7bStoredCounts(counts map[string]int) map[string]any {
	stored := make(map[string]any, len(counts))
	for key, count := range counts {
		stored[key] = count
	}
	return stored
}

// batch7bLeagueOf is Common.LeagueMode leagueOf for the
// one type this entry serves: a league-profile character
// whose league:type attribute is 6.
func batch7bLeagueOf(p *game.Player) bool {
	if p == nil || p.Profile != "league" {
		return false
	}
	league, ok := batch7bNumber(p.GetAttribute("league:type"))
	return ok && league == batch7bLeagueType
}

func batch7bHitpoints(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(game.SkillHitpoints)
}

// --- Actors ----------------------------------------------------------

type batch7bResolvedRole struct {
	role     batch7bRole
	normalID int
	custom   EchoBossTypeCustomisation
}

// batch7bRowModel is the Echo model of a
// leagues_echo_bosses row (its struct's param 1999).
func (s *batch7bState) batch7bRowModel(rowName string) (int, error) {
	table, ok, err := s.defs.GetDbTableId("leagues_echo_bosses")
	if err != nil || !ok {
		return 0, fmt.Errorf("Echo bosses: no Echo model in leagues_echo_bosses row %s", rowName)
	}
	row, ok, err := s.defs.GetDbRowId(rowName)
	if err != nil || !ok {
		return 0, fmt.Errorf("Echo bosses: no Echo model in leagues_echo_bosses row %s", rowName)
	}
	column, ok, err := s.defs.GetDbColumn(table, "ca_data")
	if err != nil || !ok {
		return 0, fmt.Errorf("Echo bosses: no Echo model in leagues_echo_bosses row %s", rowName)
	}
	rowType, err := s.defs.GetDbRow(row)
	if err != nil || rowType == nil || len(rowType.Columns[column]) == 0 {
		return 0, fmt.Errorf("Echo bosses: no Echo model in leagues_echo_bosses row %s", rowName)
	}
	structID, ok := batch7bNumber(rowType.Columns[column][0])
	if !ok {
		return 0, fmt.Errorf("Echo bosses: no Echo model in leagues_echo_bosses row %s", rowName)
	}
	params, err := s.defs.GetStructParams(structID)
	if err != nil {
		return 0, fmt.Errorf("Echo bosses: no Echo model in leagues_echo_bosses row %s", rowName)
	}
	model, ok := batch7bNumber(params[1999])
	if !ok {
		return 0, fmt.Errorf("Echo bosses: no Echo model in leagues_echo_bosses row %s", rowName)
	}
	return model, nil
}

// batch7bResolve resolves every role against the cache
// once; the first gap is the error.
func (s *batch7bState) batch7bResolve() (map[string]*batch7bResolvedRole, error) {
	if s.resolved != nil {
		return s.resolved, nil
	}
	if s.defs == nil {
		return nil, fmt.Errorf("Echo bosses: cache definitions not installed")
	}
	id := func(symbol string) (int, error) {
		value, ok, err := s.defs.GetNpcId(symbol)
		if err != nil || !ok {
			return 0, fmt.Errorf("Echo bosses: missing cache NPC %s", symbol)
		}
		return value, nil
	}
	resolved := make(map[string]*batch7bResolvedRole, len(batch7bRoles))
	for _, role := range batch7bRoles {
		normalID, err := id(role.normal)
		if err != nil {
			return nil, err
		}
		normal := s.defs.GetNpc(normalID)
		if normal == nil {
			return nil, fmt.Errorf("Echo bosses: missing cache NPC %s", role.normal)
		}
		custom := EchoBossTypeCustomisation{Name: role.name, CombatLevel: role.profile.combatLevel, HasLevel: true}
		if custom.Name == "" {
			custom.Name = normal.Name + " (Echo)"
		}
		switch {
		case len(role.models) > 0:
			custom.Models = append([]int(nil), role.models...)
		case role.echo != "":
			echoID, err := id(role.echo)
			if err != nil {
				return nil, err
			}
			if echo := s.defs.GetNpc(echoID); echo != nil && len(echo.ModelIds) > 0 {
				custom.Models = append([]int(nil), echo.ModelIds...)
				for i, from := range echo.RecolorFrom {
					if i < len(echo.RecolorTo) {
						custom.Recolours = append(custom.Recolours, [2]int{from, echo.RecolorTo[i]})
					}
				}
			}
		case role.echoRow != "":
			model, err := s.batch7bRowModel(role.echoRow)
			if err != nil {
				return nil, err
			}
			custom.Models = []int{model}
		}
		resolved[role.boss+":"+role.role] = &batch7bResolvedRole{role: role, normalID: normalID, custom: custom}
	}
	s.resolved = resolved
	return resolved, nil
}

// batch7bCheck is the startup check: a missing gameval
// or profile fails loudly at boot, not mid-encounter.
func (s *batch7bState) batch7bCheck() {
	if _, err := s.batch7bResolve(); err != nil {
		s.resolved = nil
		s.logf("Echo bosses unavailable: %v", err)
	}
}

var batch7bDefaultStats = [18]int{1, 1, 1, 1, 1}

// batch7bEchoDefinition wraps a normal boss definition
// with its Echo profile: the Go form of upstream's
// per-instance combat override + max hitpoints + type
// customisation name/level. Everything else delegates
// to the base, or to the NpcDefinition DEFAULT shape
// when the base carries no combat surface.
type batch7bEchoDefinition struct {
	game.NPCDefinition
	profile batch7bProfile
	stats   []int
	name    string
}

func (d *batch7bEchoDefinition) Name() string     { return d.name }
func (d *batch7bEchoDefinition) Hitpoints() int   { return d.profile.hitpoints }
func (d *batch7bEchoDefinition) CombatLevel() int { return d.profile.combatLevel }
func (d *batch7bEchoDefinition) Stats() []int     { return append([]int(nil), d.stats...) }
func (d *batch7bEchoDefinition) MaxHit() int {
	if d.profile.maxHit >= 0 {
		return d.profile.maxHit
	}
	if base, ok := d.NPCDefinition.(interface{ MaxHit() int }); ok {
		return base.MaxHit()
	}
	return 1
}
func (d *batch7bEchoDefinition) AttackSpeed() int {
	if d.profile.attackSpeed > 0 {
		return d.profile.attackSpeed
	}
	if base, ok := d.NPCDefinition.(interface{ AttackSpeed() int }); ok {
		return base.AttackSpeed()
	}
	return 4
}
func (d *batch7bEchoDefinition) RangedDefenceBonus(kind string) int {
	// The profile's standard ranged defence is stats[14];
	// light/heavy stay the normal boss's, as upstream's
	// override touches only the standard slot.
	if kind == "light" || kind == "heavy" {
		if base, ok := d.NPCDefinition.(interface{ RangedDefenceBonus(string) int }); ok {
			return base.RangedDefenceBonus(kind)
		}
	}
	return d.stats[14]
}

func (d *batch7bEchoDefinition) IsAttackable() bool {
	if base, ok := d.NPCDefinition.(interface{ IsAttackable() bool }); ok {
		return base.IsAttackable()
	}
	return false
}
func (d *batch7bEchoDefinition) DoesRetreat() bool {
	if base, ok := d.NPCDefinition.(interface{ DoesRetreat() bool }); ok {
		return base.DoesRetreat()
	}
	return false
}
func (d *batch7bEchoDefinition) DoesFightBack() bool {
	if base, ok := d.NPCDefinition.(interface{ DoesFightBack() bool }); ok {
		return base.DoesFightBack()
	}
	return true
}
func (d *batch7bEchoDefinition) IsPoisonous() bool {
	if base, ok := d.NPCDefinition.(interface{ IsPoisonous() bool }); ok {
		return base.IsPoisonous()
	}
	return false
}
func (d *batch7bEchoDefinition) IsVenomous() bool {
	if base, ok := d.NPCDefinition.(interface{ IsVenomous() bool }); ok {
		return base.IsVenomous()
	}
	return false
}
func (d *batch7bEchoDefinition) IsPoisonImmune() bool {
	if base, ok := d.NPCDefinition.(interface{ IsPoisonImmune() bool }); ok {
		return base.IsPoisonImmune()
	}
	return false
}
func (d *batch7bEchoDefinition) IsVenomImmune() bool {
	if base, ok := d.NPCDefinition.(interface{ IsVenomImmune() bool }); ok {
		return base.IsVenomImmune()
	}
	return false
}
func (d *batch7bEchoDefinition) FreezeResistance() int {
	if base, ok := d.NPCDefinition.(interface{ FreezeResistance() int }); ok {
		return base.FreezeResistance()
	}
	return 0
}
func (d *batch7bEchoDefinition) IsDemon() bool {
	if base, ok := d.NPCDefinition.(interface{ IsDemon() bool }); ok {
		return base.IsDemon()
	}
	return false
}
func (d *batch7bEchoDefinition) AttackAnim() int {
	if base, ok := d.NPCDefinition.(interface{ AttackAnim() int }); ok {
		return base.AttackAnim()
	}
	return 422
}
func (d *batch7bEchoDefinition) DefenceAnim() int {
	if base, ok := d.NPCDefinition.(interface{ DefenceAnim() int }); ok {
		return base.DefenceAnim()
	}
	return -1
}
func (d *batch7bEchoDefinition) DeathAnim() int {
	if base, ok := d.NPCDefinition.(interface{ DeathAnim() int }); ok {
		return base.DeathAnim()
	}
	return 836
}
func (d *batch7bEchoDefinition) DeathTicks() int {
	if base, ok := d.NPCDefinition.(interface{ DeathTicks() int }); ok {
		return base.DeathTicks()
	}
	return 2
}
func (d *batch7bEchoDefinition) ProjectileID() int {
	if base, ok := d.NPCDefinition.(interface{ ProjectileID() int }); ok {
		return base.ProjectileID()
	}
	return -1
}

// batch7bDress applies the Echo form of a role to a
// spawned normal boss. Fresh sets its hitpoints to the
// Echo maximum; a later call for a form change keeps
// the damage already dealt. Answers the profile's
// labelled max hits, or dressed=false for an unknown
// role.
func (s *batch7bState) batch7bDress(npc *game.NPC, boss, role string, fresh bool) ([]EchoBossMaxHit, bool, error) {
	if npc == nil {
		return nil, false, nil
	}
	known := false
	for _, entry := range batch7bRoles {
		if entry.boss == boss && entry.role == role {
			known = true
			break
		}
	}
	if !known {
		return nil, false, nil
	}
	resolved, err := s.batch7bResolve()
	if err != nil {
		return nil, false, err
	}
	entry := resolved[boss+":"+role]
	base := npc.Definition()
	if wrapped, ok := base.(*batch7bEchoDefinition); ok {
		base = wrapped.NPCDefinition
	}
	if s.npcDefinition != nil {
		if normal := s.npcDefinition(entry.normalID); normal != nil {
			base = normal
		}
	}
	stats := make([]int, 18)
	copy(stats, batch7bDefaultStats[:])
	if withStats, ok := base.(interface{ Stats() []int }); ok {
		copy(stats, withStats.Stats())
	}
	for i, slot := range batch7bStatSlots {
		stats[slot] = entry.role.profile.stats[i]
	}
	npc.SetDefinition(&batch7bEchoDefinition{
		NPCDefinition: base, profile: entry.role.profile, stats: stats, name: entry.custom.Name,
	})
	if fresh {
		npc.SetHitpoints(entry.role.profile.hitpoints)
	}
	s.customs[npc] = entry.custom
	npc.Flags = npc.Flags.Set(game.FlagAppearance)
	return append([]EchoBossMaxHit(nil), entry.role.profile.maxHits...), true, nil
}

// --- Sessions --------------------------------------------------------

func (s *batch7bState) batch7bEligible(p *game.Player, boss string) bool {
	orb, ok := batch7bOrbs[boss]
	return ok && batch7bLeagueOf(p) && p.IsRegistered() && batch7bHitpoints(p) > 0 &&
		p.Inventory() != nil && p.Inventory().Contains(orb)
}

// batch7bClaim: claim before starting any fade, spawn
// or temporary loadout transaction.
func (s *batch7bState) batch7bClaim(payload any) {
	ev, writeBack := batch7bClaimOf(payload)
	if ev == nil || ev.Token != "" || !s.batch7bEligible(ev.Player, ev.Boss) {
		return
	}
	if _, exists := s.sessions[ev.Player]; exists {
		return
	}
	ev.Token = s.newToken()
	// Live times an Echo from entry (Echo Hunllef's
	// personal best is its whole Gauntlet run).
	s.sessions[ev.Player] = &batch7bSession{
		player: ev.Player, boss: ev.Boss, token: ev.Token,
		actors: map[*game.NPC]bool{}, state: "active", startedAt: s.cycle(),
	}
	writeBack(ev)
}

func (s *batch7bState) batch7bMatching(p *game.Player, boss, token string) *batch7bSession {
	session := s.sessions[p]
	if session != nil && session.token == token && session.boss == boss {
		return session
	}
	return nil
}

func (s *batch7bState) batch7bValidate(payload any) {
	ev, writeBack := batch7bValidateOf(payload)
	if ev == nil {
		return
	}
	session := s.batch7bMatching(ev.Player, ev.Boss, ev.Token)
	ev.Valid = session != nil && session.state == "active" && s.batch7bEligible(ev.Player, ev.Boss)
	writeBack(ev)
}

// batch7bConfigure: the owning controller has spawned a
// normal boss for this session, or changed its form. It
// becomes the session's Echo actor: dressed as the
// role's Echo form and marked, so normal kill credit,
// drops and orb rolls skip it.
func (s *batch7bState) batch7bConfigure(payload any) {
	ev, writeBack := batch7bConfigureOf(payload)
	if ev == nil {
		return
	}
	session := s.batch7bMatching(ev.Player, ev.Boss, ev.Token)
	if session == nil || session.state != "active" || ev.NPC == nil {
		return
	}
	fresh := !session.actors[ev.NPC]
	maxHits, dressed, err := s.batch7bDress(ev.NPC, session.boss, ev.Role, fresh)
	if err != nil {
		s.logf("Echo actor could not be dressed: %s %s: %v", session.boss, ev.Role, err)
		return
	}
	if !dressed {
		return
	}
	ev.MaxHits = maxHits
	ev.NPC.SetAttribute(batch7bEncounterAttr, map[string]any{
		"token": session.token, "player": session.player, "boss": session.boss,
	})
	session.actors[ev.NPC] = true
	if ev.TimeFromNow {
		session.startedAt = s.cycle()
	}
	ev.Configured = true
	writeBack(ev)
}

func (s *batch7bState) batch7bCompleted(payload any) {
	ev := batch7bCompletedOf(payload)
	if ev == nil {
		return
	}
	session := s.batch7bMatching(ev.Player, ev.Boss, ev.Token)
	// Hunllef's temporary kit replaces the inventory
	// containing the orb. Possession was checked before
	// escrow; completion must not require it to exist in
	// the supplied kit.
	if session == nil || session.state != "active" || !batch7bLeagueOf(ev.Player) ||
		!ev.Player.IsRegistered() || batch7bHitpoints(ev.Player) <= 0 || len(ev.NPCs) == 0 {
		return
	}
	for _, npc := range ev.NPCs {
		if !session.actors[npc] {
			return
		}
	}
	session.state = "committing"
	// The owning controller alone declares its final
	// phase complete. Re-entrant callbacks cannot roll
	// again while delivery executes, nor after a
	// committed reward.
	killCount, success := s.batch7bLootComplete(ev)
	if !success {
		session.state = "failed"
		s.logf("Echo reward delivery failed: %s (%s)", session.boss, session.token)
		return
	}
	session.state = "completed"
	credited := &EchoBossCreditedEvent{
		Player: ev.Player, Boss: ev.Boss, Token: ev.Token, KillCount: killCount,
		Ticks: max(0, s.cycle()-session.startedAt),
	}
	s.emitEvent("echo-boss:credited", credited)
	// Our own Progress handler is registered for the
	// emit above; this direct call covers a hub that
	// does not route it back, and the kill-count guard
	// makes the second call a no-op.
	s.batch7bCredited(credited)
}

// batch7bClearCombat cancels both directions of queued
// combat when a session ceases to exist.
func (s *batch7bState) batch7bClearCombat(session *batch7bSession) {
	for npc := range session.actors {
		game.DropHitsFrom(&npc.Mobile)
		if combat := npc.GetCombat(); combat != nil {
			combat.Reset()
			if queue := combat.HitQueue(); queue != nil {
				queue.Clear()
			}
		}
	}
}

func (s *batch7bState) batch7bReleaseSession(session *batch7bSession) {
	s.batch7bClearCombat(session)
	delete(s.sessions, session.player)
}

func (s *batch7bState) batch7bRelease(payload any) {
	ev := batch7bReleaseOf(payload)
	if ev == nil {
		return
	}
	session := s.sessions[ev.Player]
	if session == nil || session.token != ev.Token {
		return
	}
	s.batch7bReleaseSession(session)
}

func (s *batch7bState) batch7bLeave(p *game.Player) {
	if session := s.sessions[p]; session != nil {
		s.batch7bReleaseSession(session)
	}
}

func (s *batch7bState) batch7bShutdown() {
	for _, session := range s.sessions {
		s.batch7bReleaseSession(session)
	}
}

// --- Loot --------------------------------------------------------------

// batch7bLootState is the player's saved Echo loot
// state, or ok=false when it is malformed (never
// overwritten then).
func batch7bLootState(p *game.Player) (kills map[string]int, received map[string]bool, ok bool) {
	saved := p.GetAttribute(batch7bLootAttr)
	if saved == nil {
		return map[string]int{}, map[string]bool{}, true
	}
	raw, isMap := saved.(map[string]any)
	if !isMap {
		return nil, nil, false
	}
	if version, valid := batch7bNumber(raw["version"]); !valid || version != 1 {
		return nil, nil, false
	}
	kills, valid := batch7bCountMap(raw["kills"])
	if !valid {
		return nil, nil, false
	}
	rawReceived, isMap := raw["received"].(map[string]any)
	if !isMap {
		return nil, nil, false
	}
	received = make(map[string]bool, len(rawReceived))
	for key, entry := range rawReceived {
		if entry == true {
			received[key] = true
		}
	}
	return kills, received, true
}

func (s *batch7bState) batch7bMultiplier() float64 {
	value := 1.0
	switch config := s.pluginConfig("NpcDrops:bossRareMultiplier", 1).(type) {
	case int:
		value = float64(config)
	case int64:
		value = float64(config)
	case float64:
		value = config
	}
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= 1 {
		return 1
	}
	return value
}

// batch7bRollUniques is one Echo completion's
// equipment: each row rolled on its own, guaranteed on
// the listed kill (twice the rate's denominator).
func (s *batch7bState) batch7bRollUniques(boss string, killCount int, received map[string]bool) []EchoBossItem {
	var drops []EchoBossItem
	boost := s.batch7bMultiplier()
	for _, entry := range batch7bUniques[boss] {
		key := fmt.Sprintf("%s:%d", boss, entry.itemID)
		guaranteed := !received[key] && killCount >= entry.outOf*2
		if guaranteed || s.randFloat()*float64(entry.outOf) < boost {
			drops = append(drops, EchoBossItem{ItemID: entry.itemID, Amount: 1})
		}
	}
	return drops
}

// batch7bPlaceRequest is "npc-drops:place" {player,
// drops, location}: no Go answerer exists yet (the
// sailing precedent); unanswered drops place locally.
type batch7bPlaceRequest struct {
	Player   *game.Player
	Drops    []npcdrops.Drop
	Location game.Location
	Answered bool
}

// batch7bDeliver puts the equipment where the
// encounter's normal loot goes.
func (s *batch7bState) batch7bDeliver(ev *EchoBossCompletedEvent, items []EchoBossItem) {
	if ev.QueueReward != nil {
		ev.QueueReward(items)
		return
	}
	if ev.Deliver != nil {
		ev.Deliver(items)
		return
	}
	if len(items) == 0 {
		return
	}
	var npc *game.NPC
	if len(ev.NPCs) > 0 {
		npc = ev.NPCs[0]
	}
	drops := make([]npcdrops.Drop, len(items))
	for i, item := range items {
		drops[i] = npcdrops.Drop{ItemID: item.ItemID, Amount: item.Amount}
	}
	npcID := 0
	if npc != nil {
		npcID = npc.ID
	}
	roll := &npcdrops.RollEvent{Killer: ev.Player, NPC: npc, NpcID: npcID, Drops: drops}
	s.emitEvent("npc-drops:roll", roll)
	drops = roll.Drops
	location := ev.Location
	if !ev.HasLocation {
		if npc != nil {
			location = npc.Location()
		} else {
			location = ev.Player.Location()
		}
	}
	place := &batch7bPlaceRequest{Player: ev.Player, Drops: drops, Location: location}
	s.emitEvent("npc-drops:place", place)
	if place.Answered {
		return
	}
	for _, drop := range drops {
		if drop.ItemID <= 0 || drop.Amount <= 0 {
			continue
		}
		if s.groundFn != nil {
			s.groundFn(ev.Player, drop.ItemID, drop.Amount, location)
		} else if s.api != nil {
			if manager := s.api.GetItemOnGroundManager(); manager != nil {
				manager.Register(game.NewItemOnGround(game.GroundItemSeenByPlayer,
					ev.Player.Username, location, drop.ItemID, drop.Amount,
					nil, false, -1, false, nil))
			}
		}
	}
}

// batch7bLootComplete is called by Sessions for a
// validated, committed completion.
func (s *batch7bState) batch7bLootComplete(ev *EchoBossCompletedEvent) (int, bool) {
	kills, received, ok := batch7bLootState(ev.Player)
	if !ok {
		return 0, false
	}
	killCount := min(batch7bMaxCount, kills[ev.Boss]+1)
	items := s.batch7bRollUniques(ev.Boss, killCount, received)
	for _, item := range items {
		received[fmt.Sprintf("%s:%d", ev.Boss, item.ItemID)] = true
	}
	kills[ev.Boss] = killCount
	storedReceived := make(map[string]any, len(received))
	for key := range received {
		storedReceived[key] = true
	}
	ev.Player.SetAttribute(batch7bLootAttr, map[string]any{
		"version": 1, "kills": batch7bStoredCounts(kills), "received": storedReceived,
	})
	s.batch7bDeliver(ev, items)
	s.emitEvent("persistence:save", map[string]any{"player": ev.Player, "reason": "echo-boss-loot"})
	return killCount, true
}

// --- Progress ----------------------------------------------------------

// batch7bProgressState is the saved per-boss Echo
// completions and best times in ticks, or ok=false
// when malformed.
func batch7bProgressState(p *game.Player) (kills, best map[string]int, ok bool) {
	saved := p.GetAttribute(batch7bProgressAttr)
	if saved == nil {
		return map[string]int{}, map[string]int{}, true
	}
	raw, isMap := saved.(map[string]any)
	if !isMap {
		return nil, nil, false
	}
	if version, valid := batch7bNumber(raw["version"]); !valid || version != 1 {
		return nil, nil, false
	}
	kills, valid := batch7bCountMap(raw["kills"])
	if !valid {
		return nil, nil, false
	}
	if raw["best"] == nil {
		return kills, map[string]int{}, true
	}
	best, valid = batch7bCountMap(raw["best"])
	if !valid {
		return nil, nil, false
	}
	return kills, best, true
}

// batch7bFormatTicks is M:SS.CC, as live's personal-best
// message writes a time in ticks.
func batch7bFormatTicks(ticks int64) string {
	centis := int64(math.Round(float64(ticks) * 60))
	minutes := centis / 6000
	seconds := (centis % 6000) / 100
	return fmt.Sprintf("%d:%02d.%02d", minutes, seconds, centis%100)
}

func batch7bTotals(kills map[string]int) (total, distinct int) {
	for _, entry := range batch7bBosses {
		count := kills[entry.boss]
		total += count
		if count > 0 {
			distinct++
		}
	}
	return min(batch7bMaxCount, total), distinct
}

// batch7bResolveCounters resolves each region's native
// kill-count and personal-best varbits
// (league_echo_killcount_/_pb_<region>) from cache.
func (s *batch7bState) batch7bResolveCounters() bool {
	if s.counters != nil {
		return true
	}
	if s.defs == nil {
		return false
	}
	varbit := func(name string) (batch7bCounter, bool) {
		id, ok, err := s.defs.GetVarbitId(name)
		if err != nil || !ok {
			return batch7bCounter{}, false
		}
		definition := s.defs.GetVarbit(id)
		if definition == nil {
			return batch7bCounter{}, false
		}
		width := definition.EndBit - definition.StartBit + 1
		maximum := batch7bMaxCount
		if width >= 0 && width < 31 {
			maximum = min(batch7bMaxCount, (1<<width)-1)
		}
		return batch7bCounter{id: id, maximum: maximum}, true
	}
	counters := make([]batch7bRegionCounters, 0, len(batch7bBosses))
	for _, entry := range batch7bBosses {
		kills, okKills := varbit("league_echo_killcount_" + entry.region)
		best, okBest := varbit("league_echo_pb_" + entry.region)
		if !okKills || !okBest {
			return false
		}
		counters = append(counters, batch7bRegionCounters{boss: entry.boss, kills: kills, best: best})
	}
	s.counters = counters
	return true
}

func (s *batch7bState) batch7bPublish(p *game.Player, kills, best map[string]int) (int, int) {
	if s.batch7bResolveCounters() {
		for _, counter := range s.counters {
			game.SendVarbit(p, counter.best.id, min(counter.best.maximum, best[counter.boss]))
			game.SendVarbit(p, counter.kills.id, min(counter.kills.maximum, kills[counter.boss]))
		}
	}
	total, distinct := batch7bTotals(kills)
	s.emitEvent("league:echo-statistics", map[string]any{
		"player": p, "total": total, "distinct": distinct,
	})
	return total, distinct
}

func (s *batch7bState) batch7bTasks(p *game.Player, total, distinct int) {
	for _, task := range batch7bUniqueTasks {
		if distinct >= task.threshold {
			s.emitEvent("league:complete-task", map[string]any{"player": p, "id": task.id})
		}
	}
	for _, task := range batch7bTotalTasks {
		if total >= task.threshold {
			s.emitEvent("league:complete-task", map[string]any{"player": p, "id": task.id})
		}
	}
}

func batch7bBossName(boss string) (string, bool) {
	for _, entry := range batch7bBosses {
		if entry.boss == boss {
			return entry.name, true
		}
	}
	return "", false
}

// batch7bCredited is a committed completion: the
// kill-count message, the time, then the native
// counters, in live's order. Live writes the first
// kill's count with no space after "is:" and every
// later one with a space.
func (s *batch7bState) batch7bCredited(ev *EchoBossCreditedEvent) {
	if ev == nil || !batch7bLeagueOf(ev.Player) || ev.Token == "" ||
		ev.KillCount < 1 || ev.KillCount > batch7bMaxCount {
		return
	}
	name, known := batch7bBossName(ev.Boss)
	if !known {
		return
	}
	kills, best, ok := batch7bProgressState(ev.Player)
	if !ok || ev.KillCount <= kills[ev.Boss] {
		return
	}
	var time *int64
	if ev.Ticks > 0 && ev.Ticks <= batch7bMaxCount {
		ticks := ev.Ticks
		time = &ticks
	}
	previous := best[ev.Boss]
	beaten := time != nil && (previous == 0 || *time < int64(previous))
	kills[ev.Boss] = ev.KillCount
	if beaten {
		best[ev.Boss] = int(*time)
	}
	ev.Player.SetAttribute(batch7bProgressAttr, map[string]any{
		"version": 1, "kills": batch7bStoredCounts(kills), "best": batch7bStoredCounts(best),
	})
	space := " "
	if ev.KillCount == 1 {
		space = ""
	}
	ev.Player.SendMessage(fmt.Sprintf(
		"Your <col=a53fff>%s</col> kill count is:%s<col=ff3045>%d</col>", name, space, ev.KillCount))
	if beaten {
		ev.Player.SendMessage(fmt.Sprintf(
			"You have set a new personal best: <col=ff3045>%s</col>", batch7bFormatTicks(*time)))
	} else if time != nil {
		ev.Player.SendMessage(fmt.Sprintf(
			"Duration: <col=ff3045>%s</col>", batch7bFormatTicks(*time)))
	}
	total, distinct := s.batch7bPublish(ev.Player, kills, best)
	s.batch7bTasks(ev.Player, total, distinct)
	s.emitEvent("persistence:save", map[string]any{"player": ev.Player, "reason": "echo-boss-progression"})
}

func (s *batch7bState) batch7bCreditedEvent(payload any) {
	switch ev := payload.(type) {
	case *EchoBossCreditedEvent:
		s.batch7bCredited(ev)
	case map[string]any:
		player, _ := ev["player"].(*game.Player)
		boss, _ := ev["boss"].(string)
		token, _ := ev["token"].(string)
		killCount, _ := batch7bNumber(ev["killCount"])
		ticks, _ := batch7bNumber(ev["ticks"])
		s.batch7bCredited(&EchoBossCreditedEvent{
			Player: player, Boss: boss, Token: token, KillCount: killCount, Ticks: int64(ticks),
		})
	}
}

func (s *batch7bState) batch7bLogin(p *game.Player) {
	if !batch7bLeagueOf(p) {
		return
	}
	kills, best, ok := batch7bProgressState(p)
	if !ok {
		return
	}
	total, distinct := s.batch7bPublish(p, kills, best)
	s.batch7bTasks(p, total, distinct)
}

func (s *batch7bState) batch7bLeagueLogin(payload any) {
	switch ev := payload.(type) {
	case map[string]any:
		if player, _ := ev["player"].(*game.Player); player != nil {
			s.batch7bLogin(player)
		}
	case *game.Player:
		s.batch7bLogin(ev)
	}
}

func (s *batch7bState) batch7bProgressEvent(payload any) {
	switch ev := payload.(type) {
	case *EchoBossProgressEvent:
		if ev == nil || !batch7bLeagueOf(ev.Player) {
			return
		}
		kills, _, ok := batch7bProgressState(ev.Player)
		if !ok {
			return
		}
		ev.Total, ev.Distinct = batch7bTotals(kills)
		ev.Kills = kills
	case map[string]any:
		player, _ := ev["player"].(*game.Player)
		if !batch7bLeagueOf(player) {
			return
		}
		kills, _, ok := batch7bProgressState(player)
		if !ok {
			return
		}
		total, distinct := batch7bTotals(kills)
		ev["total"] = total
		ev["distinct"] = distinct
		ev["kills"] = kills
	}
}

// --- payload adapters --------------------------------------------------
//
// Typed events are the Go form; map payloads in the
// upstream JS shape are accepted too, with answers
// written back into the map.

func batch7bClaimOf(payload any) (*EchoBossClaimEvent, func(*EchoBossClaimEvent)) {
	switch ev := payload.(type) {
	case *EchoBossClaimEvent:
		return ev, func(*EchoBossClaimEvent) {}
	case map[string]any:
		player, _ := ev["player"].(*game.Player)
		boss, _ := ev["boss"].(string)
		token, _ := ev["token"].(string)
		return &EchoBossClaimEvent{Player: player, Boss: boss, Token: token},
			func(answered *EchoBossClaimEvent) { ev["token"] = answered.Token }
	}
	return nil, func(*EchoBossClaimEvent) {}
}

func batch7bValidateOf(payload any) (*EchoBossValidateEvent, func(*EchoBossValidateEvent)) {
	switch ev := payload.(type) {
	case *EchoBossValidateEvent:
		return ev, func(*EchoBossValidateEvent) {}
	case map[string]any:
		player, _ := ev["player"].(*game.Player)
		boss, _ := ev["boss"].(string)
		token, _ := ev["token"].(string)
		return &EchoBossValidateEvent{Player: player, Boss: boss, Token: token},
			func(answered *EchoBossValidateEvent) { ev["valid"] = answered.Valid }
	}
	return nil, func(*EchoBossValidateEvent) {}
}

func batch7bConfigureOf(payload any) (*EchoBossConfigureEvent, func(*EchoBossConfigureEvent)) {
	switch ev := payload.(type) {
	case *EchoBossConfigureEvent:
		return ev, func(*EchoBossConfigureEvent) {}
	case map[string]any:
		player, _ := ev["player"].(*game.Player)
		boss, _ := ev["boss"].(string)
		role, _ := ev["role"].(string)
		npc, _ := ev["npc"].(*game.NPC)
		token, _ := ev["token"].(string)
		timeFromNow, _ := ev["timeFromNow"].(bool)
		return &EchoBossConfigureEvent{
				Player: player, Boss: boss, Role: role, NPC: npc, Token: token, TimeFromNow: timeFromNow,
			}, func(answered *EchoBossConfigureEvent) {
				ev["configured"] = answered.Configured
				ev["maxHits"] = answered.MaxHits
			}
	}
	return nil, func(*EchoBossConfigureEvent) {}
}

func batch7bCompletedOf(payload any) *EchoBossCompletedEvent {
	switch ev := payload.(type) {
	case *EchoBossCompletedEvent:
		return ev
	case map[string]any:
		player, _ := ev["player"].(*game.Player)
		boss, _ := ev["boss"].(string)
		token, _ := ev["token"].(string)
		completed := &EchoBossCompletedEvent{Player: player, Boss: boss, Token: token}
		switch npcs := ev["npcs"].(type) {
		case []*game.NPC:
			completed.NPCs = npcs
		case []any:
			for _, entry := range npcs {
				if npc, ok := entry.(*game.NPC); ok {
					completed.NPCs = append(completed.NPCs, npc)
				}
			}
		}
		if location, ok := ev["location"].(game.Location); ok {
			completed.Location = location
			completed.HasLocation = true
		}
		if queue, ok := ev["queueReward"].(func([]EchoBossItem)); ok {
			completed.QueueReward = queue
		}
		if deliver, ok := ev["deliver"].(func([]EchoBossItem)); ok {
			completed.Deliver = deliver
		}
		return completed
	}
	return nil
}

func batch7bReleaseOf(payload any) *EchoBossReleaseEvent {
	switch ev := payload.(type) {
	case *EchoBossReleaseEvent:
		return ev
	case map[string]any:
		player, _ := ev["player"].(*game.Player)
		token, _ := ev["token"].(string)
		return &EchoBossReleaseEvent{Player: player, Token: token}
	}
	return nil
}
