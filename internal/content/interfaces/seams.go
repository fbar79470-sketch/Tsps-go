package interfaces

import (
	_ "embed"
	"encoding/json"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Phase 88 batch 2/3 shared seams: injected world facts the
// batch-2/3 plugins read (online players, display names,
// members flag, experience multiplier, boat position,
// wilderness level, default location, presets switch,
// profile name), each fail-closed when unwired, plus the
// embedded upstream data files and small payload helpers.

// Embedded upstream data (server/plugins/interface/data/),
// copied verbatim as the sailing data precedent does.
var (
	//go:embed data/bank-pin.json
	bankPinJSON []byte
	//go:embed data/grouping-channels.json
	groupingChannelsJSON []byte
	//go:embed data/destroy-notes.json
	destroyNotesJSON []byte
	//go:embed data/minigame-teleports.json
	minigameTeleportsJSON []byte
	//go:embed data/teleports.json
	teleportsJSON []byte
	//go:embed data/level-up-messages.json
	levelUpMessagesData []byte
	//go:embed data/level-up-pictures.json
	levelUpPicturesData []byte
)

func decodeData(raw []byte, out any) bool {
	return json.Unmarshal(raw, out) == nil
}

// nowMillis is Date.now().
func nowMillis() int64 { return time.Now().UnixMilli() }

// mountSender is the tracked mount with initial state
// (sendSubInterface with options); *session.Session has it.
type mountSender interface {
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
}

// mountWithOptions mounts tracked with a post-open script
// and/or initial strings (PacketSender.sendSubInterface
// options); a sender without the leg gets the plain mount.
func mountWithOptions(p *game.Player, targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) {
	if p == nil || p.Session == nil {
		return
	}
	if m, ok := p.Session.(mountSender); ok {
		m.MountSubInterfaceWithOptions(targetUID, groupID, typ, options)
		return
	}
	if s := senderOf(p); s != nil {
		s.SendSubInterface(targetUID, groupID, typ)
	}
}

const mainModalUID = (161 << 16) | 16

// --- injected sources --------------------------------------

type displayNameSource struct {
	EntryOf        func(username string) (name, previous string, ok bool)
	PreviousNameOf func(username string) string
	OwnerOf        func(name string) (string, bool)
	Resolve        func(name string) (string, bool)
}

func (s *state) setSource(fn func()) {
	s.mu.Lock()
	fn()
	s.mu.Unlock()
}

// SetOnlinePlayers installs the online-player list source
// (World.getPlayers()).
func SetOnlinePlayers(fn func() []*game.Player) {
	shared.setSource(func() { shared.onlinePlayers = fn })
}

// SetMembersWorld installs the members-world flag
// (GameConstants.MEMBERS_WORLD).
func SetMembersWorld(members bool) {
	shared.setSource(func() { shared.membersWorld = members })
}

// SetExperienceMultiplier installs the world experience
// multiplier (world definition).
func SetExperienceMultiplier(multiplier float64) {
	shared.setSource(func() { shared.xpMultiplier = multiplier })
}

// SetBoatSource installs the boat aboard/world-tile source
// and after-tick registration (BoatManager).
func SetBoatSource(aboard func(*game.Player) (game.Location, bool), afterTick func(func())) {
	shared.setSource(func() {
		shared.boatTile = aboard
		shared.boatAfterTick = afterTick
	})
	// The hub loads plugins before the world (and its boat
	// manager) exists, so register the after-tick listener
	// here when WorldMapPosition already loaded.
	shared.mu.Lock()
	loaded := shared.worldMapPositionLoaded
	shared.mu.Unlock()
	if loaded && afterTick != nil {
		afterTick(sendBoatMapPositions)
	}
}

// SetWildernessLevels installs the wilderness level/multi
// checks beside SetWilderness (Wilderness.levelAt/isMulti).
func SetWildernessLevels(levelAt func(game.Location) int, isMulti func(game.Location) bool) {
	shared.setSource(func() {
		shared.wildernessLevel = levelAt
		shared.wildernessMulti = isMulti
	})
}

// SetDefaultLocation installs the home/default location
// (GameConstants.DEFAULT_LOCATION).
func SetDefaultLocation(loc game.Location) {
	shared.setSource(func() { shared.defaultLocation = &loc })
}

// SetPresetsEnabled installs the presets switch
// (Presets.enabled); unwired is disabled, fail-closed.
func SetPresetsEnabled(fn func() bool) {
	shared.setSource(func() { shared.presetsEnabled = fn })
}

// SetProfileSource installs the character-profile source
// (player.profile); unwired reads "main".
func SetProfileSource(fn func(*game.Player) string) {
	shared.setSource(func() { shared.profileOf = fn })
}

// SetDisplayNames installs the display-name registry reads
// (DisplayNames entryOf/previousNameOf/ownerOf/resolve).
func SetDisplayNames(entryOf func(string) (string, string, bool), previousNameOf func(string) string, ownerOf, resolve func(string) (string, bool)) {
	shared.setSource(func() {
		shared.displayNames = &displayNameSource{entryOf, previousNameOf, ownerOf, resolve}
	})
}

// SetMutedSource installs the mute check (PunishmentManager
// isMuted); unwired reads unmuted.
func SetMutedSource(fn func(*game.Player) bool) {
	shared.setSource(func() { shared.muted = fn })
}

// SetShopOpener installs the shop opener BankPin's guarded
// shops resume through (ShopManager.open).
func SetShopOpener(fn func(*game.Player, int)) {
	shared.setSource(func() { shared.shopOpener = fn })
}

// SetSaveRequester installs the persistence save request
// (PLAYER_PERSISTENCE.requestSave).
func SetSaveRequester(fn func(*game.Player, string)) {
	shared.setSource(func() { shared.saveRequester = fn })
}

// SetOfflineChannelProfile installs the offline owner
// profile load (PLAYER_PERSISTENCE.load for a channel
// owner); unwired, offline channels do not exist.
func SetOfflineChannelProfile(fn func(string) (OfflineChannelProfile, bool)) {
	shared.setSource(func() { shared.offlineProfile = fn })
}

// SetBlockedWord installs the chat filter check
// (Misc.blockedWord).
func SetBlockedWord(fn func(string) bool) {
	shared.setSource(func() { shared.blockedWord = fn })
}

func (s *state) players() []*game.Player {
	s.mu.Lock()
	fn := s.onlinePlayers
	s.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn()
}

func (s *state) isMembersWorld() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.membersWorld
}

func (s *state) experienceMultiplier() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.xpMultiplier == 0 {
		return 1
	}
	return s.xpMultiplier
}

func (s *state) profile(p *game.Player) string {
	s.mu.Lock()
	fn := s.profileOf
	s.mu.Unlock()
	if fn != nil {
		if profile := fn(p); profile != "" {
			return profile
		}
	}
	return "main"
}

func (s *state) rightsID(p *game.Player) int {
	s.mu.Lock()
	fn := s.rights
	s.mu.Unlock()
	if fn == nil {
		return 0
	}
	return fn(p)
}

// hasAdminRights mirrors PlayerRights.hasAdminRights:
// admin (2) and above.
func (s *state) hasAdminRights(p *game.Player) bool { return s.rightsID(p) >= 2 }

// hasStaffRights mirrors PlayerRights.hasStaffRights:
// moderator (1) and above.
func (s *state) hasStaffRights(p *game.Player) bool { return s.rightsID(p) >= 1 }

func (s *state) isMuted(p *game.Player) bool {
	s.mu.Lock()
	fn := s.muted
	s.mu.Unlock()
	return fn != nil && fn(p)
}

// displayNameOf is player.displayName: the registered
// display name, else the formatted username.
func (s *state) displayNameOf(p *game.Player) string {
	if p == nil {
		return ""
	}
	s.mu.Lock()
	source := s.displayNames
	s.mu.Unlock()
	if source != nil && source.EntryOf != nil {
		if name, _, ok := source.EntryOf(p.Username); ok && name != "" {
			return name
		}
	}
	return formatUsername(p.Username)
}

// formatUsername is Misc.formatPlayerName: underscores to
// spaces, each word capitalized.
func formatUsername(username string) string {
	words := strings.Fields(strings.ReplaceAll(username, "_", " "))
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + strings.ToLower(word[1:])
	}
	return strings.Join(words, " ")
}

// nameKey is DisplayNames.key: lowercase, spaces and
// underscores folded.
func nameKey(name string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), " ", "_")
}

// payloadPlayer extracts {player} from a custom-event map.
func payloadPlayer(payload any) *game.Player {
	if m, ok := payload.(map[string]any); ok {
		p, _ := m["player"].(*game.Player)
		return p
	}
	return nil
}

// payloadMap is the map form of a custom-event payload.
func payloadMap(payload any) map[string]any {
	m, _ := payload.(map[string]any)
	return m
}

// --- batch 4 helpers ---------------------------------------

// sendWidgetInts is sendInterfaceScript(scriptId, [ints]):
// a widget run script with integer arguments.
func sendWidgetInts(p *game.Player, scriptID int, args ...int) {
	s := senderOf(p)
	if s == nil {
		return
	}
	translated := make([]protocol.ScriptArg, len(args))
	for i, arg := range args {
		translated[i] = protocol.ScriptArgInt(arg)
	}
	s.SendWidgetScript(scriptID, translated)
}

// attrInt64 reads a millisecond timestamp attribute in the
// shapes JSON saves and Go emitters produce.
func attrInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case float32:
		return int64(n), true
	}
	return 0, false
}

// attrMapOf reads a map-shaped attribute (a potion state).
func attrMapOf(p *game.Player, key string) map[string]any {
	if p == nil {
		return nil
	}
	m, _ := p.GetAttribute(key).(map[string]any)
	return m
}

// CustomShopEntry is one custom-shops.json row resolved
// against the shop definitions (CustomShops.customShops).
type CustomShopEntry struct {
	ID         int
	Name       string
	IconItemID int
}

// SetCustomShopSource installs the custom-shop list source
// (custom-shops.json rows whose shop definition exists)
// and the shop opener into a target component
// (ShopManager.open with a target uid).
func SetCustomShopSource(list func() []CustomShopEntry, open func(p *game.Player, shopID, targetUID int) bool) {
	shared.setSource(func() {
		shared.customShopList = list
		shared.customShopOpen = open
	})
}

func (s *state) customShops() []CustomShopEntry {
	s.mu.Lock()
	fn := s.customShopList
	s.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn()
}
