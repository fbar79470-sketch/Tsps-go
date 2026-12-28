// Phase 145 upstream delta batch 7 (worker C): five
// entries transcribed from tsps-main server/plugins/:
// skills/LeechfinFishing (members: true upstream), and
// world/CustomSprites, world/GroundItemsEditor,
// world/MapEditorCommands, interface/AccountManagement
// (no members flag upstream, so both worlds). Their
// shared helpers world/ClientArtwork.js,
// world/MapEditFiles.js and world/SavedMapReload.js are
// transcribed below as batch7c helpers (artwork
// validation/reads, map-edit layer resolution/commit,
// saved-pack lookup). No verbatim imports or data dumps:
// item ids resolve by cache gameval, sprites/artwork/
// ground-item edits/map packs are read from the data
// directory at runtime, never embedded.
//
// Seam census (HEAD 520edd1): none of the five had Go
// handling (grep leechfin/blood_sac/CustomSprites/
// ground-items-custom/reloadmap/account-management/
// ClientArtwork/MapEditFiles/SavedMapReload finds
// nothing). Seams that exist and are used:
// OnItemOnItem, OnItemActionNamed, OnPlayerLogout,
// EmitCustomEvent, Api.SendMultiChatboxPrompt, the task
// manager (Api.GetTaskManager), RegisterContentEndpoint
// (internal/plugins/contentapi.go, served at
// /api/<name>), RegisterCommand with game.RightsOwner,
// PersistAttribute, OnPlayerLogin,
// OnInterfaceActionButton, game.SendVarbit, and the
// definition loader's source registry
// (internal/definition.Registry, ground_items type).
// Seams that do NOT exist: onWalkRoute (hooks.go lists
// it unfired: MovementQueue emits nothing on a route
// request), api.registerDefinitionSource (hooks.go
// lists it missing; the registry itself exists but no
// plugin surface reaches it), api.log, and a
// reloadSavedMap equivalent (Api.ReplaceMapRegion
// replaces+reloads clipping+streams but returns
// nothing, so the updated/failed client counts and the
// clipping-failure throw have no plugin-API form; the
// Moons of Peril river plugin that answers
// river-fishing:stop is also unported, so that emit
// currently has no listener).
//
// Wiring the coordinator must add:
//   - SetDefinitionsBatch7C(defs) before hub load
//     (pluginwiring beside the batch 6 setters):
//     resolves leechfin/blood_sac/vial_empty/
//     vial_blood/knife/fletching_knife gamevals.
//     Unwired or unresolved, cutting and squeezing are
//     inert (upstream throws at register when the cache
//     lacks an item; Go fails closed) and only the Eat
//     refusal still answers.
//   - SetBatch7CDataRoot(root) before hub load if the
//     server root is not the working directory: sprites
//     read <root>/data/sprites, artwork
//     <root>/data/client-artwork, ground-item edits and
//     map packs through <root>/data/map-edits layers
//     over <root>/data/definitions and
//     <root>/data/regions. Unset means "." (upstream's
//     process.cwd()).
//   - GroundItemsEditor's definition source:
//     RegisterBatch7CGroundItemsSource(registry) on a
//     definition.Registry passed as
//     definition.LoadOptions.Sources in
//     loadGameDefinitions (definitionwiring.go), before
//     definition.Load runs its ground-items loader.
//     Until then the plugin entry registers nothing and
//     saved ground-item edits do not load (fail
//     closed); Batch7CReadGroundItemEdits /
//     Batch7CUpdateGroundItem remain callable for a
//     future editor surface.
//   - SetBatch7CMapReloader(fn) where the world and
//     replacement manager are both in hand (e.g.
//     InstallInstancing in instancingwiring.go): fn
//     receives the region id and the effective saved
//     pack path and must replace the region
//     (replacements.ReplaceMapRegion), reload clipping
//     (world.RegionManager().ReloadRegion, error
//     "Could not load clipping for region <id>" when it
//     reports false), then stream to every connected
//     player (replacements.SendReplacement with
//     allowReload, counting updated vs failed). Until
//     wired, ::reloadmap validates and finds the pack,
//     then answers that no reloader is wired instead of
//     loading it (fail closed; no counts fabricated).
//
// Named gaps, fail-closed or degraded:
//   - No onWalkRoute: cutting stops on logout, when
//     leechfins run out, and when the cutting task sees
//     the player has moved from the tile cutting
//     started on. A walk-route request that has not yet
//     moved the player by the next cutting tick does
//     not stop it in time (one extra cut is possible),
//     and a teleport also stops it; upstream stops at
//     the route request itself.
//   - CustomSprites loads data/sprites once at
//     register, as upstream; artwork is re-read per
//     request, as upstream. A sprite directory read
//     failure is recorded and logged and the endpoints
//     serve no sprites (upstream throws during
//     register). The runelite-gateway cache side of
//     custom sprites is outside this entry.
//   - ClientArtwork's save side is exported as
//     Batch7CSaveClientArtwork for the editor/admin
//     surface that owns it upstream (EditModeApi /
//     WorldAdmin, unported); nothing here calls it.
//   - GroundItemsEditor's update/read exports are
//     Batch7CUpdateGroundItem /
//     Batch7CReadGroundItemEdits for the same unported
//     editor consumers; placements are raw JSON-shaped
//     maps, as upstream.
//   - MapEditorCommands has no
//     RegionManager.registerReplacementRegion step: the
//     Go region index is built from the cache alone, so
//     a saved pack for a region outside that index
//     fails the reloader's clipping reload, matching
//     upstream's throw after the replace.
//   - AccountManagement sends the tab varbit on every
//     tab click, as upstream; change-only sending is
//     the session layer's, as upstream's PacketSender.
package upstreamdelta

import (
	cryptorand "crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (worker C batch 7; batch7c-prefixed) ---

// Batch7CMapReloadFunc is the saved-map reload seam the
// coordinator installs (see the file header): replace
// regionID from the effective pack at packPath, reload
// its clipping, stream it to connected players, and
// report how many clients updated and how many failed.
type Batch7CMapReloadFunc func(regionID int, packPath string) (updated, failed int, err error)

type batch7cCutter struct {
	loc game.Location
}

type batch7cState struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks func() *game.TaskManager
	defs  *cache.CacheDefinitions

	dataRoot    string
	mapReloader Batch7CMapReloadFunc

	// LeechfinFishing item ids; -1 = unresolved.
	leechfinID int
	sacID      int
	vialID     int
	bloodID    int
	knifeIDs   [2]int
	cutters    map[*game.Player]*batch7cCutter

	// CustomSprites, loaded at register.
	sprites     map[int]string
	spriteOrder []int
	spriteErr   error

	// Test seams; nil means the live route.
	scheduleFn func(delay int, fn func() bool) bool
	randFn     func() float64
	promptFn   func(player *game.Player, title string, pairs ...any) bool
	nowFn      func() time.Time
	uuidFn     func() string
}

func newBatch7cState() *batch7cState {
	return &batch7cState{
		leechfinID: -1,
		sacID:      -1,
		vialID:     -1,
		bloodID:    -1,
		knifeIDs:   [2]int{-1, -1},
		cutters:    map[*game.Player]*batch7cCutter{},
		sprites:    map[int]string{},
	}
}

var batch7c = newBatch7cState()

func (s *batch7cState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.tasks = api.GetTaskManager
}

func (s *batch7cState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *batch7cState) root() string {
	if s.dataRoot == "" {
		return "."
	}
	return s.dataRoot
}

func (s *batch7cState) dataDir() string {
	return filepath.Join(s.root(), "data")
}

// SetDefinitionsBatch7C installs the cache definitions
// the LeechfinFishing gamevals resolve through
// (upstream CacheDefinitions.getObjId). The coordinator
// wiring must call it before hub load; unresolved ids
// stay inert.
func SetDefinitionsBatch7C(defs *cache.CacheDefinitions) {
	batch7c.defs = defs
	batch7c.resolveIDs()
}

// SetBatch7CDataRoot installs the server root the
// sprite/artwork/ground-item/map-pack files are read
// under (<root>/data/...). The coordinator wiring must
// call it before hub load; unset means the working
// directory, as upstream's process.cwd().
func SetBatch7CDataRoot(root string) { batch7c.dataRoot = root }

// SetBatch7CMapReloader installs the saved-map reload
// seam ::reloadmap loads through (see the file header
// for the exact coordinator closure). Until then the
// command validates and locates the pack, then fails
// closed.
func SetBatch7CMapReloader(fn Batch7CMapReloadFunc) {
	batch7c.mapReloader = fn
}

func (s *batch7cState) resolveIDs() {
	s.leechfinID, s.sacID, s.vialID, s.bloodID = -1, -1, -1, -1
	s.knifeIDs = [2]int{-1, -1}
	if s.defs == nil {
		return
	}
	named := func(name string) int {
		if id, ok, err := s.defs.GetObjId(name); err == nil && ok {
			return id
		}
		return -1
	}
	s.leechfinID = named("leechfin")
	s.sacID = named("blood_sac")
	s.vialID = named("vial_empty")
	s.bloodID = named("vial_blood")
	s.knifeIDs = [2]int{named("knife"), named("fletching_knife")}
}

func (s *batch7cState) schedule(delay int, fn func() bool) bool {
	if s.scheduleFn != nil {
		return s.scheduleFn(delay, fn)
	}
	if s.tasks == nil {
		return false
	}
	manager := s.tasks()
	if manager == nil {
		return false
	}
	manager.Schedule(game.NewTask(delay, func(int64) bool { return fn() }))
	return true
}

func (s *batch7cState) randFloat() float64 {
	if s.randFn != nil {
		return s.randFn()
	}
	return rand.Float64()
}

func (s *batch7cState) prompt(player *game.Player, title string, pairs ...any) bool {
	if s.promptFn != nil {
		return s.promptFn(player, title, pairs...)
	}
	if s.api != nil {
		return s.api.SendMultiChatboxPrompt(player, title, pairs...)
	}
	return false
}

func init() {
	plugins.Register(LeechfinFishingPlugin)
	plugins.Register(CustomSpritesPlugin)
	plugins.Register(GroundItemsEditorPlugin)
	plugins.Register(MapEditorCommandsPlugin)
	plugins.Register(AccountManagementPlugin)
}

// --- LeechfinFishing ---------------------------------------
//
// Cutting a leechfin with a knife (20 Cooking XP, 1/3
// chance of a blood sac, one a tick once begun) and
// squeezing 50 blood sacs into a vial of blood. The
// river spots that land the fish are the Moons of Peril
// plugin's; cutting emits river-fishing:stop for it.

const (
	batch7cCutXP        = 20
	batch7cSacChance    = 1.0 / 3.0
	batch7cSacsPerVial  = 50
	batch7cFloorMessage = "You squeeze a sac. It empties onto the floor."
	batch7cWarning      = "You have no empty vial to catch the blood. Squeeze a sac anyway?"
	batch7cTooFew       = "You need 50 blood sacs to fill a vial."
	// The Eat refusal, spelled "a unwise" as upstream
	// (the Wiki's own sic, kept as written).
	batch7cEatRefusal = "That would be a unwise. Maybe in a sandwich... No, nevermind."
)

// LeechfinFishingPlugin is the LeechfinFishing entry
// (members).
var LeechfinFishingPlugin = plugins.Plugin{
	Name:        "LeechfinFishing",
	Description: "Cutting leechfin for Cooking XP and blood sacs, and squeezing 50 blood sacs into a vial of blood.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch7c.attach(api)
		api.OnItemOnItem(batch7c.batch7cItemOnItem, nil)
		api.OnItemActionNamed("Blood sac",
			map[string]plugins.ItemActionHandler{
				"Squeeze": func(ev *plugins.PluginItemActionEvent) bool {
					batch7c.batch7cSqueeze(ev.Player)
					return true
				},
			}, nil)
		api.OnItemActionNamed("Leechfin",
			map[string]plugins.ItemActionHandler{
				"Eat": func(ev *plugins.PluginItemActionEvent) bool {
					ev.Player.SendMessage(batch7cEatRefusal)
					return true
				},
			}, nil)
		api.OnPlayerLogout(func(ev *plugins.PlayerLogoutEvent) {
			if ev != nil {
				batch7c.batch7cStopCutting(ev.Player)
			}
		})
	},
}

func (s *batch7cState) batch7cStopCutting(player *game.Player) {
	delete(s.cutters, player)
}

// batch7cCutOne cuts one leechfin: it goes, 20 Cooking
// XP and, a third of the time, a blood sac.
func (s *batch7cState) batch7cCutOne(player *game.Player) bool {
	if player == nil || player.Inventory() == nil || s.leechfinID < 0 {
		return false
	}
	inventory := player.Inventory()
	if !inventory.Contains(s.leechfinID) {
		return false
	}
	inventory.Delete(s.leechfinID, 1)
	player.Skills().AddExperience(game.SkillCooking, batch7cCutXP)
	if s.sacID >= 0 && s.randFloat() < batch7cSacChance {
		inventory.Add(game.NewItem(s.sacID, 1), true)
	}
	return true
}

func (s *batch7cState) batch7cStartCutting(player *game.Player) {
	// Cutting ends any fishing in the river.
	s.emitEvent("river-fishing:stop", map[string]any{"player": player})
	s.batch7cStopCutting(player)
	if !s.batch7cCutOne(player) {
		return
	}
	cutter := &batch7cCutter{loc: player.Location()}
	s.cutters[player] = cutter
	scheduled := s.schedule(1, func() bool {
		if !player.IsRegistered() || s.cutters[player] != cutter ||
			player.Location() != cutter.loc || !s.batch7cCutOne(player) {
			s.batch7cStopCutting(player)
			return true
		}
		return false
	})
	if !scheduled {
		// No scheduler: the first cut stands, the rest
		// do not happen (fail closed).
		s.batch7cStopCutting(player)
	}
}

func (s *batch7cState) batch7cItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || s.leechfinID < 0 {
		return
	}
	pair := [2]int{event.UsedItemID, event.UsedWithItemID}
	hasLeechfin := pair[0] == s.leechfinID || pair[1] == s.leechfinID
	hasKnife := false
	for _, id := range pair {
		if id >= 0 && (id == s.knifeIDs[0] || id == s.knifeIDs[1]) {
			hasKnife = true
		}
	}
	if !hasLeechfin || !hasKnife {
		return
	}
	event.Handled = true
	s.batch7cStartCutting(event.Player)
}

type batch7cInterfaceRemover interface {
	SendInterfaceRemoval()
}

func (s *batch7cState) batch7cSqueeze(player *game.Player) {
	if player == nil || player.Inventory() == nil ||
		s.sacID < 0 || s.vialID < 0 || s.bloodID < 0 {
		return
	}
	inventory := player.Inventory()
	if inventory.Contains(s.vialID) {
		if inventory.GetAmount(s.sacID) < batch7cSacsPerVial {
			player.SendMessage(batch7cTooFew)
			return
		}
		inventory.Delete(s.sacID, batch7cSacsPerVial)
		inventory.Delete(s.vialID, 1)
		inventory.Add(game.NewItem(s.bloodID, 1), true)
		return
	}
	// No vial: the warning, then the sac is spent.
	s.prompt(player, batch7cWarning,
		"Yes.", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			if p.Inventory() != nil && p.Inventory().GetAmount(s.sacID) > 0 {
				p.Inventory().Delete(s.sacID, 1)
			}
			p.SendMessage(batch7cFloorMessage)
		}),
		"No.", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			if remover, ok := p.Session.(batch7cInterfaceRemover); ok {
				remover.SendInterfaceRemoval()
			}
		}))
}

// --- ClientArtwork helpers ---------------------------------
//
// Transcribed from world/ClientArtwork.js: the welcome
// banner (a 699x191 PNG) and login background (a JPEG
// at most 1280x720), each stored as a base64 JSON
// string under data/client-artwork, at most 700 KiB.

const batch7cArtworkMaxBytes = 700 * 1024

var batch7cPNGSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func batch7cIsArtworkID(id string) bool {
	return id == "banner" || id == "background"
}

func batch7cIsBackgroundJPEG(bytes []byte) bool {
	if len(bytes) < 11 || binary.BigEndian.Uint16(bytes[0:]) != 0xffd8 ||
		binary.BigEndian.Uint16(bytes[len(bytes)-2:]) != 0xffd9 {
		return false
	}
	// Check the dimensions before clients allocate the
	// decoded bitmap.
	for offset := 2; offset+4 <= len(bytes); {
		if bytes[offset] != 0xff {
			return false
		}
		offset++
		for offset < len(bytes) && bytes[offset] == 0xff {
			offset++
		}
		if offset >= len(bytes) {
			return false
		}
		marker := bytes[offset]
		offset++
		if marker == 0xda || offset+2 > len(bytes) {
			return false
		}
		size := int(binary.BigEndian.Uint16(bytes[offset:]))
		if size < 2 || offset+size > len(bytes) {
			return false
		}
		if marker == 0xc0 || marker == 0xc1 || marker == 0xc2 {
			if size < 8 {
				return false
			}
			height := int(binary.BigEndian.Uint16(bytes[offset+3:]))
			width := int(binary.BigEndian.Uint16(bytes[offset+5:]))
			return width > 0 && width <= 1280 && height > 0 && height <= 720
		}
		offset += size
	}
	return false
}

func batch7cIsValidArtwork(id, data string) bool {
	if !batch7cIsArtworkID(id) || data == "" ||
		len(data) > (batch7cArtworkMaxBytes+2)/3*4 {
		return false
	}
	bytes, err := base64.StdEncoding.DecodeString(data)
	if err != nil || len(bytes) > batch7cArtworkMaxBytes ||
		base64.StdEncoding.EncodeToString(bytes) != data {
		return false
	}
	if id == "banner" {
		return len(bytes) >= 45 &&
			string(bytes[:8]) == string(batch7cPNGSignature) &&
			string(bytes[12:16]) == "IHDR" &&
			binary.BigEndian.Uint32(bytes[16:]) == 699 &&
			binary.BigEndian.Uint32(bytes[20:]) == 191 &&
			string(bytes[len(bytes)-8:len(bytes)-4]) == "IEND"
	}
	return batch7cIsBackgroundJPEG(bytes)
}

// batch7cReadJSONFile reads one JSON value; a missing
// file or malformed JSON reads as nil (upstream
// readJson), any other failure is an error.
func batch7cReadJSONFile(file string) (any, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, nil
	}
	return value, nil
}

func (s *batch7cState) batch7cArtworkFile(id string) (string, error) {
	if !batch7cIsArtworkID(id) {
		return "", errors.New("Unknown client image")
	}
	return filepath.Join(s.dataDir(), "client-artwork", id+".json"), nil
}

// batch7cReadArtwork returns the validated base64
// artwork for id ("banner" or "background"), or ""
// when absent or invalid.
func (s *batch7cState) batch7cReadArtwork(id string) string {
	file, err := s.batch7cArtworkFile(id)
	if err != nil {
		return ""
	}
	data, err := batch7cReadJSONFile(file)
	if err != nil {
		return ""
	}
	text, _ := data.(string)
	if batch7cIsValidArtwork(id, text) {
		return text
	}
	return ""
}

func (s *batch7cState) batch7cLoginScreenSettings() (showFlames, showLogo bool) {
	data, err := batch7cReadJSONFile(
		filepath.Join(s.dataDir(), "client-artwork", "login-screen.json"))
	if err != nil {
		data = nil
	}
	settings, _ := data.(map[string]any)
	// data?.showFlames !== false, likewise showLogo.
	return settings["showFlames"] != false, settings["showLogo"] != false
}

// Batch7CSaveClientArtwork is ClientArtwork.saveArtwork
// for the editor/admin surface that owns it upstream:
// a nil data removes the artwork, otherwise data must
// validate for the id. The write is tmp-file + rename,
// as upstream.
func Batch7CSaveClientArtwork(id string, data *string) error {
	return batch7c.batch7cSaveArtwork(id, data)
}

func (s *batch7cState) batch7cSaveArtwork(id string, data *string) error {
	if data != nil && !batch7cIsValidArtwork(id, *data) {
		return errors.New("Invalid client image")
	}
	file, err := s.batch7cArtworkFile(id)
	if err != nil {
		return err
	}
	if data == nil {
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	encoded, err := json.Marshal(*data)
	if err != nil {
		return err
	}
	temporary := file + ".tmp"
	defer os.Remove(temporary)
	if err := os.WriteFile(temporary, encoded, 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, file)
}

// --- CustomSprites -----------------------------------------
//
// Sprites the cache doesn't have, data/sprites/
// <id>[-name].png from id 30000: GET /api/sprites lists
// the ids, /api/sprites/<id> is {id, png} base64, and
// /api/login-screen is the login settings plus the
// background jpg when one is saved. The welcome banner
// artwork answers as sprite 30000.

const batch7cWelcomeBannerSprite = 30000

var batch7cSpriteFileName = regexp.MustCompile(`^(\d+)(?:-[a-z0-9-]+)?\.png$`)

// CustomSpritesPlugin is the CustomSprites entry (no
// members flag upstream).
var CustomSpritesPlugin = plugins.Plugin{
	Name:        "CustomSprites",
	Description: "Serves the world's own sprites (data/sprites) to the browser client over the content API.",
	Register: func(api *plugins.Api) {
		batch7c.attach(api)
		batch7c.batch7cLoadSprites()
		api.RegisterContentEndpoint("sprites", batch7c.batch7cSpritesResource)
		api.RegisterContentEndpoint("login-screen", batch7c.batch7cLoginScreenResource)
		if core := api.Core(); core != nil && core.Logger() != nil {
			core.Logger().Printf("[plugins] CustomSprites registered sprites=%v", batch7c.spriteOrder)
		}
	},
}

func (s *batch7cState) batch7cLoadSprites() {
	s.sprites = map[int]string{}
	s.spriteOrder = nil
	s.spriteErr = nil
	directory := filepath.Join(s.dataDir(), "sprites")
	entries, err := os.ReadDir(directory)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.spriteErr = err
		}
		return
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		match := batch7cSpriteFileName.FindStringSubmatch(name)
		if match == nil {
			continue
		}
		id, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			s.spriteErr = err
			s.sprites = map[int]string{}
			s.spriteOrder = nil
			return
		}
		if _, seen := s.sprites[id]; !seen {
			s.spriteOrder = append(s.spriteOrder, id)
		}
		s.sprites[id] = base64.StdEncoding.EncodeToString(raw)
	}
}

func (s *batch7cState) batch7cSpritesResource(_ url.Values, segments []string) any {
	if len(segments) == 0 {
		ids := append([]int(nil), s.spriteOrder...)
		if _, has := s.sprites[batch7cWelcomeBannerSprite]; !has &&
			s.batch7cReadArtwork("banner") != "" {
			ids = append(ids, batch7cWelcomeBannerSprite)
		}
		if ids == nil {
			ids = []int{}
		}
		return ids
	}
	if len(segments) != 1 {
		return nil
	}
	// Number(segment): a non-numeric or fractional id
	// matches nothing, as upstream's Map lookup.
	number, err := strconv.ParseFloat(segments[0], 64)
	if err != nil || number != math.Trunc(number) {
		return nil
	}
	id := int(number)
	png := ""
	if id == batch7cWelcomeBannerSprite {
		png = s.batch7cReadArtwork("banner")
	}
	if png == "" {
		png = s.sprites[id]
	}
	if png == "" {
		return nil
	}
	return map[string]any{"id": id, "png": png}
}

func (s *batch7cState) batch7cLoginScreenResource(_ url.Values, segments []string) any {
	if len(segments) != 0 {
		return nil
	}
	showFlames, showLogo := s.batch7cLoginScreenSettings()
	resource := map[string]any{
		"showFlames": showFlames,
		"showLogo":   showLogo,
	}
	if jpg := s.batch7cReadArtwork("background"); jpg != "" {
		resource["jpg"] = jpg
	}
	return resource
}

// --- MapEditFiles helpers ----------------------------------
//
// Transcribed from world/MapEditFiles.js: a save is
// visible only after its manifest has been committed
// under data/map-edits/<timestamp>-<uuid>/; the newest
// entry for each path wins, a missing entry leaves
// older edits and base data visible, and an entry with
// exists=false hides the path.

var (
	batch7cLayerName      = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}-\d{3}Z-[a-f\d-]+$`)
	batch7cRegionPath     = regexp.MustCompile(`^regions/\d{1,5}\.(?:pack|terrain\.dat|objects\.dat)$`)
	batch7cDefinitionPath = regexp.MustCompile(`^definitions/(?:object-spawns|npc-spawns-custom|ground-items-custom|map-warps|world\.local|map-zones|map-spawn)\.json$`)
)

const batch7cAutomaticMarker = ".automatic"

func batch7cMapEditAllowed(relative string) bool {
	return batch7cRegionPath.MatchString(relative) ||
		batch7cDefinitionPath.MatchString(relative)
}

type batch7cMapEditEntry struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

type batch7cMapEditLayer struct {
	directory string
	entries   []batch7cMapEditEntry
}

// batch7cReadLayers reads the committed layers under
// <data>/map-edits: the effective file per path (nil
// value = hidden), the newest layer id, and the layers
// in order.
func batch7cReadLayers(data string) (effective map[string]*string, latest string, layers []batch7cMapEditLayer, err error) {
	effective = map[string]*string{}
	directory := filepath.Join(data, "map-edits")
	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) {
			return effective, "", nil, nil
		}
		return nil, "", nil, readErr
	}
	names := []string{}
	for _, entry := range entries {
		if batch7cLayerName.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, id := range names {
		layer := filepath.Join(directory, id)
		manifest, readErr := os.ReadFile(filepath.Join(layer, "manifest.json"))
		if readErr != nil {
			if errors.Is(readErr, os.ErrNotExist) {
				continue
			}
			return nil, "", nil, readErr
		}
		if len(manifest) == 0 {
			continue
		}
		var parsed []batch7cMapEditEntry
		var raw []map[string]any
		if jsonErr := json.Unmarshal(manifest, &raw); jsonErr != nil || raw == nil {
			return nil, "", nil, fmt.Errorf("Invalid map edit manifest: %s", id)
		}
		for _, entry := range raw {
			path, _ := entry["path"].(string)
			exists, isBool := entry["exists"].(bool)
			if !batch7cMapEditAllowed(path) || !isBool {
				return nil, "", nil, fmt.Errorf("Invalid map edit manifest: %s", id)
			}
			parsed = append(parsed, batch7cMapEditEntry{Path: path, Exists: exists})
		}
		for _, entry := range parsed {
			if entry.Exists {
				file := filepath.Join(layer, filepath.FromSlash(entry.Path))
				effective[entry.Path] = &file
			} else {
				effective[entry.Path] = nil
			}
		}
		layers = append(layers, batch7cMapEditLayer{directory: layer, entries: parsed})
		latest = id
	}
	return effective, latest, layers, nil
}

// batch7cEffectiveFile resolves one data-relative path
// through the map-edit layers: the layered file, nil
// when a layer hides it, or the base file. A path
// outside the allowed set always resolves to its base
// file, as upstream.
func (s *batch7cState) batch7cEffectiveFile(relative string) (*string, error) {
	base := filepath.Join(s.dataDir(), filepath.FromSlash(relative))
	if !batch7cMapEditAllowed(relative) {
		return &base, nil
	}
	effective, _, _, err := batch7cReadLayers(s.dataDir())
	if err != nil {
		return nil, err
	}
	if file, ok := effective[relative]; ok {
		return file, nil
	}
	return &base, nil
}

type batch7cMapEditFile struct {
	relative string
	contents *string // nil hides the path
}

func (s *batch7cState) batch7cNow() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func (s *batch7cState) batch7cUUID() string {
	if s.uuidFn != nil {
		return s.uuidFn()
	}
	var raw [16]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		return "00000000-0000-4000-8000-000000000000"
	}
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x",
		raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}

// batch7cCommitMapEdit commits one layer of files
// (commitMapEdit): files first, manifest last (tmp +
// rename), so a save is visible only once committed.
// Automatic layers prune older automatic layers they
// fully cover.
func (s *batch7cState) batch7cCommitMapEdit(files []batch7cMapEditFile, automatic bool) (string, error) {
	entries := make([]batch7cMapEditEntry, 0, len(files))
	for _, file := range files {
		if !batch7cMapEditAllowed(file.relative) {
			return "", fmt.Errorf("Unsupported map edit file: %s", file.relative)
		}
		entries = append(entries, batch7cMapEditEntry{
			Path:   file.relative,
			Exists: file.contents != nil,
		})
	}
	data := s.dataDir()
	_, latest, layers, err := batch7cReadLayers(data)
	if err != nil {
		return "", err
	}
	var previous int64
	if latest != "" {
		// The layer id's first 24 chars are the ISO
		// timestamp with - for : and . (upstream parses
		// it back the same way).
		stamp := latest[:24]
		parsed, parseErr := time.Parse("2006-01-02T15-04-05-000Z", stamp)
		if parseErr == nil {
			previous = parsed.UnixMilli()
		}
	}
	when := s.batch7cNow().UnixMilli()
	if when < previous+1 {
		when = previous + 1
	}
	stamp := time.UnixMilli(when).UTC().Format("2006-01-02T15-04-05.000Z")
	stamp = strings.NewReplacer(":", "-", ".", "-").Replace(stamp)
	id := stamp + "-" + s.batch7cUUID()
	directory := filepath.Join(data, "map-edits", id)
	if err := os.MkdirAll(filepath.Dir(directory), 0o755); err != nil {
		return "", err
	}
	if err := os.Mkdir(directory, 0o755); err != nil {
		return "", err
	}
	commit := func() error {
		for _, file := range files {
			if file.contents == nil {
				continue
			}
			target := filepath.Join(directory, filepath.FromSlash(file.relative))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(target, []byte(*file.contents), 0o644); err != nil {
				return err
			}
		}
		if automatic {
			if err := os.WriteFile(filepath.Join(directory, batch7cAutomaticMarker), nil, 0o644); err != nil {
				return err
			}
		}
		manifest, err := json.Marshal(entries)
		if err != nil {
			return err
		}
		temporary := filepath.Join(directory, "manifest.json.tmp")
		if err := os.WriteFile(temporary, manifest, 0o644); err != nil {
			return err
		}
		return os.Rename(temporary, filepath.Join(directory, "manifest.json"))
	}
	if err := commit(); err != nil {
		os.RemoveAll(directory)
		return "", err
	}
	if automatic {
		batch7cPruneAutomaticLayers(layers, entries)
	}
	return directory, nil
}

// batch7cPruneAutomaticLayers removes automatic layers
// a newer automatic save fully covers (an editor save
// can be removed or restored independently; only a
// newer automatic save covering every entry makes one
// redundant).
func batch7cPruneAutomaticLayers(layers []batch7cMapEditLayer, entries []batch7cMapEditEntry) {
	newerPaths := map[string]bool{}
	for _, entry := range entries {
		newerPaths[entry.Path] = true
	}
	for i := len(layers) - 1; i >= 0; i-- {
		layer := layers[i]
		if _, err := os.Stat(filepath.Join(layer.directory, batch7cAutomaticMarker)); err != nil {
			continue
		}
		covered := true
		for _, entry := range layer.entries {
			if !newerPaths[entry.Path] {
				covered = false
				break
			}
		}
		if !covered {
			for _, entry := range layer.entries {
				newerPaths[entry.Path] = true
			}
			continue
		}
		// Remove it from the index in one step before
		// removing its files.
		obsolete := layer.directory + ".superseded"
		if err := os.Rename(layer.directory, obsolete); err != nil {
			continue
		}
		os.RemoveAll(obsolete)
	}
}

// --- GroundItemsEditor -------------------------------------
//
// Loads ground item placements saved by the map editor
// (definitions/ground-items-custom.json through the
// map-edit layers) as a ground_items definition source
// named "map-editor", and updates them one placement at
// a time for the editor surface.

const batch7cGroundItemsCustomPath = "definitions/ground-items-custom.json"

// GroundItemsEditorPlugin is the GroundItemsEditor
// entry (no members flag upstream). Its register only
// attaches: the definition source reaches the loader
// through RegisterBatch7CGroundItemsSource (see the
// file header), as there is no plugin-API
// registerDefinitionSource in Go.
var GroundItemsEditorPlugin = plugins.Plugin{
	Name:        "GroundItemsEditor",
	Description: "Loads ground item placements saved by the map editor.",
	Register: func(api *plugins.Api) {
		batch7c.attach(api)
	},
}

// RegisterBatch7CGroundItemsSource registers the
// map-editor ground-items source on registry, the Go
// form of upstream's registerDefinitionSource(
// "ground_items", {name: "map-editor", load:
// readGroundItemEdits}). The coordinator must call it
// on the registry passed to definition.Load (see the
// file header) before the load runs.
func RegisterBatch7CGroundItemsSource(registry *definition.Registry) error {
	if registry == nil {
		return errors.New("GroundItemsEditor: no definition registry")
	}
	return registry.Register("ground_items", "GroundItemsEditor", definition.Source{
		Name: "map-editor",
		Load: func() (any, error) {
			edits, err := batch7c.batch7cReadGroundItemEdits()
			if err != nil {
				return nil, err
			}
			out := make([]any, len(edits))
			copy(out, edits)
			return out, nil
		},
	})
}

// Batch7CReadGroundItemEdits is readGroundItemEdits for
// the editor surface: the saved placements, or an empty
// list when no effective file exists.
func Batch7CReadGroundItemEdits() ([]any, error) {
	return batch7c.batch7cReadGroundItemEdits()
}

func (s *batch7cState) batch7cReadGroundItemEdits() ([]any, error) {
	file, err := s.batch7cEffectiveFile(batch7cGroundItemsCustomPath)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return []any{}, nil
	}
	raw, err := os.ReadFile(*file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []any{}, nil
		}
		return nil, err
	}
	var edits []any
	if err := json.Unmarshal(raw, &edits); err != nil {
		return nil, err
	}
	if edits == nil {
		edits = []any{}
	}
	return edits, nil
}

func batch7cNumber(value any) (float64, bool) {
	switch n := value.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		parsed, err := n.Float64()
		return parsed, err == nil
	}
	return 0, false
}

func batch7cSamePlacement(a, b map[string]any) bool {
	aID, aOK := batch7cNumber(a["id"])
	bID, bOK := batch7cNumber(b["id"])
	if !aOK || !bOK || aID != bID {
		return false
	}
	aLoc, _ := a["location"].(map[string]any)
	bLoc, _ := b["location"].(map[string]any)
	if aLoc == nil || bLoc == nil {
		return false
	}
	for _, axis := range []string{"x", "y", "z"} {
		av, aOK := batch7cNumber(aLoc[axis])
		bv, bOK := batch7cNumber(bLoc[axis])
		if !aOK || !bOK || av != bv {
			return false
		}
	}
	return true
}

// Batch7CUpdateGroundItem is updateGroundItem for the
// editor surface: add or merge one placement (matched
// by id + location), or remove it; the result commits
// as an automatic map-edit layer. Removing a placement
// that is not saved reports false and commits nothing.
func Batch7CUpdateGroundItem(placement map[string]any, remove bool) (bool, error) {
	return batch7c.batch7cUpdateGroundItem(placement, remove)
}

func (s *batch7cState) batch7cUpdateGroundItem(placement map[string]any, remove bool) (bool, error) {
	spawns, err := s.batch7cReadGroundItemEdits()
	if err != nil {
		return false, err
	}
	existing := -1
	for i, raw := range spawns {
		if entry, ok := raw.(map[string]any); ok && batch7cSamePlacement(entry, placement) {
			existing = i
			break
		}
	}
	if remove && existing < 0 {
		return false, nil
	}
	switch {
	case remove:
		spawns = append(spawns[:existing], spawns[existing+1:]...)
	case existing < 0:
		spawns = append(spawns, placement)
	default:
		merged := map[string]any{}
		if entry, ok := spawns[existing].(map[string]any); ok {
			for key, value := range entry {
				merged[key] = value
			}
		}
		for key, value := range placement {
			merged[key] = value
		}
		spawns[existing] = merged
	}
	encoded, err := json.MarshalIndent(spawns, "", "  ")
	if err != nil {
		return false, err
	}
	contents := string(encoded) + "\n"
	if _, err := s.batch7cCommitMapEdit(
		[]batch7cMapEditFile{{relative: batch7cGroundItemsCustomPath, contents: &contents}},
		true); err != nil {
		return false, err
	}
	return true, nil
}

// --- MapEditorCommands -------------------------------------
//
// ::reloadmap region [region ...] (owner only) loads
// saved map packs (data/regions/<id>.pack through the
// map-edit layers) without restarting.

var batch7cRegionIDArg = regexp.MustCompile(`^\d{1,5}$`)

// MapEditorCommandsPlugin is the MapEditorCommands
// entry (no members flag upstream).
var MapEditorCommandsPlugin = plugins.Plugin{
	Name:        "MapEditorCommands",
	Description: "Lets the world owner load saved map packs without restarting.",
	Register: func(api *plugins.Api) {
		batch7c.attach(api)
		api.RegisterCommand("reloadmap", batch7c.batch7cReloadMap,
			game.RightsOwner, "Load a saved map pack")
	},
}

// batch7cReloadSavedMap is reloadSavedMap
// (SavedMapReload.js) up to the engine seam: validate
// the id, find the effective saved pack, then hand it
// to the coordinator's reloader for the replace +
// clipping reload + client stream and its counts.
func (s *batch7cState) batch7cReloadSavedMap(regionID int) (updated, failed int, err error) {
	if regionID < 0 || regionID > 65535 {
		return 0, 0, errors.New("Choose a region ID from 0 to 65535")
	}
	file, err := s.batch7cEffectiveFile(fmt.Sprintf("regions/%d.pack", regionID))
	if err != nil {
		return 0, 0, err
	}
	if file == nil {
		return 0, 0, fmt.Errorf("No saved pack for region %d", regionID)
	}
	if _, statErr := os.Stat(*file); statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return 0, 0, fmt.Errorf("No saved pack for region %d", regionID)
		}
		return 0, 0, statErr
	}
	if s.mapReloader == nil {
		return 0, 0, errors.New("MapEditorCommands: no saved-map reloader is wired")
	}
	return s.mapReloader(regionID, *file)
}

func (s *batch7cState) batch7cReloadMap(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	player := event.Player
	regionIDs := event.Parts[1:]
	valid := len(regionIDs) > 0 && len(regionIDs) <= 12
	for _, id := range regionIDs {
		if !batch7cRegionIDArg.MatchString(id) {
			valid = false
		}
	}
	if !valid {
		player.SendMessage("Usage: ::reloadmap region [region ...]")
		return true
	}
	seen := map[int]bool{}
	for _, text := range regionIDs {
		id, _ := strconv.Atoi(text)
		if seen[id] {
			continue
		}
		seen[id] = true
		updated, failed, err := s.batch7cReloadSavedMap(id)
		if err != nil {
			player.SendMessage(err.Error())
			return true
		}
		player.SendMessage(fmt.Sprintf(
			"Region %d loaded. Updated %d connected clients.", id, updated))
		if failed > 0 {
			player.SendMessage(fmt.Sprintf(
				"%d clients could not receive region %d. They can relog to pick it up.",
				failed, id))
		}
	}
	return true
}

// --- AccountManagement -------------------------------------
//
// The Account Management side tab (interface 109): its
// three tab buttons pick the page through varbit 10060
// (account_current_tab), kept with the save and resent
// on login.

const (
	batch7cAccountGroup      = 109
	batch7cAccountTabVarbit  = 10060
	batch7cAccountTabAttr    = "account-management:tab"
	batch7cAccountTabButtons = 3
)

func batch7cAccountTabButton(child int) int {
	return batch7cAccountGroup<<16 | child
}

var batch7cAccountButtons = []int{
	batch7cAccountTabButton(2),
	batch7cAccountTabButton(10),
	batch7cAccountTabButton(18),
}

// AccountManagementPlugin is the AccountManagement
// entry (no members flag upstream).
var AccountManagementPlugin = plugins.Plugin{
	Name:        "AccountManagement",
	Description: "The Account Management tab's Account, Community and Useful Links buttons, with the chosen page kept between logins.",
	Register: func(api *plugins.Api) {
		batch7c.attach(api)
		api.PersistAttribute(batch7cAccountTabAttr, 0)
		api.OnPlayerLogin(func(ev *plugins.PlayerLoginEvent) {
			if ev != nil {
				batch7c.batch7cSendAccountTab(ev.Player)
			}
		})
		api.OnInterfaceActionButton(batch7cAccountButtons,
			func(ev *plugins.InterfaceActionClickEvent) bool {
				return batch7c.batch7cAccountTabClicked(ev)
			})
	},
}

func batch7cSavedAccountTab(player *game.Player) int {
	if player == nil {
		return 0
	}
	value, ok := batch7cNumber(player.GetAttribute(batch7cAccountTabAttr))
	if !ok || value != math.Trunc(value) ||
		value < 0 || value >= batch7cAccountTabButtons {
		return 0
	}
	return int(value)
}

func (s *batch7cState) batch7cSendAccountTab(player *game.Player) {
	if player == nil || player.IsPlayerBot() {
		return
	}
	if tab := batch7cSavedAccountTab(player); tab != 0 {
		game.SendVarbit(player, batch7cAccountTabVarbit, tab)
	}
}

func (s *batch7cState) batch7cAccountTabClicked(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	tab := -1
	for i, button := range batch7cAccountButtons {
		if event.ButtonID == button {
			tab = i
			break
		}
	}
	if tab < 0 {
		return false
	}
	event.Player.SetAttribute(batch7cAccountTabAttr, tab)
	game.SendVarbit(event.Player, batch7cAccountTabVarbit, tab)
	return true
}
