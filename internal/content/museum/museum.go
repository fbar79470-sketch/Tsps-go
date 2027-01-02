package museum

// The Varrock Museum and its Kudos, ported from upstream
// world/Museum.plugin.js (965 lines) with
// world/museum/NaturalHistoryQuiz.Museum.js (quiz.go) and
// world/museum/SalvagingRelics.Museum.js (salvaging.go).
// It is its own content package, as upstream it is its own
// members world plugin, not part of the quests package.
//
// Kudos sources, as upstream: the five Dig Site artefacts
// cleaned and displayed (10 each, 50), Historian Minas's
// quest timeline reports (5 each, Curse of the Empty Lord
// 10; 80 in all), Orlando Smith's natural history quiz
// (2 a plaque, 28), and Curator Haig Halen's salvaging
// relics (1 each, 8) - 166 Kudos at most. Upstream's own
// header is explicit that fossil displays and ancient
// relics are not implemented there either, and they are
// not here. Bone Voyage's 100-Kudos gate and the Varrock
// diary's Haig/Orlando tasks read the total through the
// "museum:get-kudos" event answered below.
//
// Gaps and adaptations, named:
//   - The quiz cases and the display-case Study texts are
//     transcribed Go tables (quiz_data.go, displays_data.go)
//     from upstream's data JSON, not verbatim imports.
//   - Interface, component, varbit, sequence, NPC and loc
//     ids the upstream code reads from gamevals are
//     resolved through the cache seam (SetCacheDefinitions,
//     wired in cmd/server); without it the quiz plaques,
//     salvaging relics and Study models fail closed, while
//     the Kudos ledger itself never depends on the cache.
//   - Minas's report completion timing and Orlando's
//     over-shoulder lines read transcript records through
//     SetTranscriptRecord; without it reports cannot pay.
//   - The antique-lamp skill picker is the shared xpreward
//     module's "xpreward:open" event, as upstream.
//   - Report quests ask "quest:is-complete"; a quest the
//     Go registry does not know yet simply never offers
//     its report, so the attainable total grows as those
//     quests land.

import (
	"math/rand/v2"
	"reflect"
	"strconv"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Plugin is the Museum content plugin. Registration is
// attach-only; cmd/server blank-imports this package and
// installs the cache and transcript seams.
var Plugin = plugins.Plugin{
	Name: "Museum",
	Description: "Varrock Museum Kudos: the Dig Site cleaning activity, display cases, " +
		"Historian Minas's quest timeline reports and Curator Haig Halen's salvaging relics.",
	Members:  true,
	Register: func(api *plugins.Api) { shared.register(api) },
}

func init() { plugins.Register(Plugin) }

// SetCacheDefinitions installs the cache the gameval ids
// resolve through (quiz interface/components/varbits,
// salvaging relic items, display models, item examines).
// Call before the plugin hub loads, as the other content
// packages' wiring does.
func SetCacheDefinitions(defs *cache.CacheDefinitions) { shared.defs = defs }

// SetTranscriptRecord installs the transcript reader
// Minas's report timing, Orlando's lines and the salvaging
// hand-in rebuild read their pages through.
func SetTranscriptRecord(fn func(page string) *definition.TranscriptRecord) {
	shared.transcripts = fn
}

var shared = newState()

type state struct {
	api         *plugins.Api
	defs        *cache.CacheDefinitions
	transcripts func(page string) *definition.TranscriptRecord

	pendingMinas   map[*game.Player]*minasReport
	pendingLamp    map[*game.Player]*lampUse
	lampOutcome    map[*game.Player]*lampOutcome
	reportedInTalk map[*game.Player]bool

	hudShown       map[*game.Player]bool
	studying       map[*game.Player]int
	hudHiddenStudy map[*game.Player]bool
	readingKudos   map[*game.Player]bool
	openQuiz       map[*game.Player]*quizCase
	handingIn      map[*game.Player]*relic
	quizIDs        *quizIDs
	salvagingIDs   *salvagingIDs
}

func newState() *state {
	return &state{
		pendingMinas:   map[*game.Player]*minasReport{},
		pendingLamp:    map[*game.Player]*lampUse{},
		lampOutcome:    map[*game.Player]*lampOutcome{},
		reportedInTalk: map[*game.Player]bool{},
		hudShown:       map[*game.Player]bool{},
		studying:       map[*game.Player]int{},
		hudHiddenStudy: map[*game.Player]bool{},
		readingKudos:   map[*game.Player]bool{},
		openQuiz:       map[*game.Player]*quizCase{},
		handingIn:      map[*game.Player]*relic{},
	}
}

// museumSender is the session surface the museum sends
// through, following the quests packages' sender shape.
type museumSender interface {
	SendVarbit(id, value int)
	SendTypedGameMessage(chatType int, message, from string)
	SendSound(soundID, volume, delay int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendString(text string, uid int)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceDisplayState(uid int, hide bool)
	SendPacket(packet []byte)
}

func senderOf(p *game.Player) museumSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(museumSender)
	return sender
}

const (
	kudosAttr       = "museum:kudos"
	museumStateAttr = "museum:state"

	kudosVarbit      = 3637 // vm_kudos
	kudosInfoGroup   = 600
	kudosHudGroup    = 532
	kudosHudUID      = 161<<16 | 8
	digsiteDispGroup = 528
	timelineGroup    = 534
	displayTextComp  = 2
	studySequence    = 6383
	displayBusy      = 12393
	displaySpinner   = 65
	displayScreen    = 2524

	minasNPCID    = 1902
	haigNPCID     = 5214
	orlandoNPCID  = 6001
	toolsRackID   = 24535
	specimenTable = 24556
)

var archaeologistIDs = map[int]bool{
	1903: true, 1904: true, 1905: true,
	1906: true, 1907: true, 1908: true,
}

var specimenRockIDs = map[int]bool{24557: true, 24558: true, 24559: true}

const (
	uncleanedFind   = 11175
	arrowheads      = 11176
	jewellery       = 11177
	pottery         = 11178
	oldCoin         = 11179
	ancientCoin     = 11180
	ancientSymbol   = 11181
	oldSymbol       = 11182
	oldChippedVase  = 11183
	cleanNecklace   = 11195
	dagonhaiHistory = 11001
	trowelID        = 676
	rockPickID      = 675
	specimenBrushID = 670
	leatherGlovesID = 1059
	leatherBootsID  = 1061
	coinsID         = 995
)

var leatherGlovesIDs = []int{1059, 1060}
var leatherBootsIDs = []int{1061, 1062, 6893}

// displayArtefact is one of the five cases a cleaned find
// can be displayed in for 10 Kudos.
type displayArtefact struct {
	itemID   int
	name     string
	caseNo   int
	varbit   int
	x, y     int
	objectID map[int]bool
	unique   bool
}

var displayArtefacts = []displayArtefact{
	{oldSymbol, "old symbol", 36, 3646, 3262, 3448, map[int]bool{12137: true, 24550: true, 24539: true}, true},
	{ancientSymbol, "ancient symbol", 37, 3645, 3262, 3450, map[int]bool{12138: true, 24550: true, 24540: true}, true},
	{pottery, "pottery", 22, 3649, 3259, 3452, map[int]bool{12139: true, 24543: true, 24542: true}, false},
	{ancientCoin, "ancient coin", 44, 3647, 3259, 3450, map[int]bool{12234: true, 24550: true, 24548: true}, true},
	{oldCoin, "old coin", 45, 3648, 3259, 3448, map[int]bool{15484: true, 24550: true, 24549: true}, true},
}

func artefactByItem(itemID int) *displayArtefact {
	for i := range displayArtefacts {
		if displayArtefacts[i].itemID == itemID {
			return &displayArtefacts[i]
		}
	}
	return nil
}

// assessmentOrder is the order the archaeologists' prose
// conditions ask about the finds in.
var assessmentOrder = []int{
	cleanNecklace, oldCoin, ancientCoin, ancientSymbol,
	oldSymbol, pottery, arrowheads, jewellery, oldChippedVase,
}

var assessmentOuter = []string{
	"if the player has a clean necklace",
	"if the player has an old coin,",
	"if the player has an ancient coin,",
	"if the player has an ancient symbol,",
	"if the player has an old symbol,",
	"if the player has a piece of pottery,",
	"if the player has arrowheads,",
	"if the player has a piece of jewellery,",
	"if the player has an old chipped vase,",
}

var assessmentInner = []string{
	"clean necklace", "old coin", "ancient coin",
	"ancient symbol", "old symbol", "pottery",
	"arrowheads", "jewellery", "old chipped vase",
}

func (s *state) register(api *plugins.Api) {
	s.api = api
	api.PersistAttribute(kudosAttr, 0)
	api.PersistAttribute(museumStateAttr)
	api.PersistAttribute(quizStateAttr)
	api.PersistAttribute(salvagingAttr, 0)

	// The Kudos ledger's events. "museum:get-kudos" is the
	// contract Bone Voyage and the Varrock diary read:
	// payload map[string]any{"player": *game.Player,
	// "kudos": int}, filled in place.
	api.OnCustomEvent("museum:get-kudos", func(payload any) {
		if player := payloadPlayer(payload); player != nil {
			payloadSetInt(payload, "kudos", s.kudos(player))
		}
	})
	api.OnCustomEvent("museum:award-kudos", func(payload any) {
		player := payloadPlayer(payload)
		amount, _ := payloadInt(payload, "amount")
		source, _ := payloadString(payload, "source")
		if player != nil && amount > 0 {
			payloadSetInt(payload, "kudos", s.awardKudos(player, amount, source))
		}
	})
	api.OnCustomEvent("archaeology:has-kit", func(payload any) {
		if player := payloadPlayer(payload); player != nil {
			payloadSetBool(payload, "hasKit", s.hasKit(player))
		}
	})

	// Dig Site cleaning and display.
	api.OnObjectInteractionNamed("Tools", map[string]plugins.ObjectInteractionHandler{
		"Take": func(event *plugins.ObjectInteractionEvent) bool {
			if event.ObjectID != toolsRackID {
				return false
			}
			s.takeTools(event.Player)
			return true
		},
	})
	api.OnObjectInteractionNamed("Dig Site specimen rocks", map[string]plugins.ObjectInteractionHandler{
		"Take": func(event *plugins.ObjectInteractionEvent) bool {
			if !specimenRockIDs[event.ObjectID] {
				return false
			}
			s.takeFind(event.Player)
			return true
		},
	})
	noted := false
	api.OnItemOnObject(func(event *plugins.ItemOnObjectEvent) {
		if event.ObjectID == specimenTable && event.ItemID == uncleanedFind {
			event.Handled = true
			s.cleanFind(event.Player)
			return
		}
		artefact := artefactByItem(event.ItemID)
		if artefact == nil || !artefact.objectID[event.ObjectID] {
			return
		}
		loc := event.Location
		if loc.X != artefact.x || loc.Y != artefact.y || loc.Z != 0 {
			return
		}
		event.Handled = true
		s.placeArtefact(event.Player, artefact)
	}, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) {
		if !archaeologistIDs[event.NpcID] || artefactByItem(event.ItemID) == nil {
			return
		}
		event.Handled = true
		s.startTranscriptSelect(event.Player, event.NpcID, event.Target,
			archaeologistName(event.NpcID), "standard-dialogue",
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				return selectInteresting(steps)
			})
	}, &plugins.ItemUseFilter{Noted: &noted})
	api.OnNpcDialogueCondition(s.assessmentCondition)
	api.OnCustomEvent("npc-dialogue:condition", s.assessmentChosen)

	// Historian Minas's reports.
	api.OnNpcDialogueCondition(s.minasCondition)
	api.OnCustomEvent("npc-dialogue:condition", s.minasChosen)
	api.OnCustomEvent("npc-dialogue:line", s.minasLine)
	api.OnCustomEvent("npc-dialogue:action", s.minasAction)
	api.OnCustomEvent("npc-dialogue:menu", s.minasMenu)

	// Antique lamps (Minas's and the salvaging lamps).
	api.OnItemActionNamed("Antique lamp", map[string]plugins.ItemActionHandler{
		"Rub": func(event *plugins.PluginItemActionEvent) bool {
			return s.rubLamp(event.Player, event.ItemID, event.Slot)
		},
	}, nil)

	// The museum area: Kudos HUD on entry, Check Kudos,
	// Study a display case.
	area := game.NewArea("Varrock Museum", []game.Boundary{
		game.NewBoundary(3253, 3267, 3442, 3455, 0),
		game.NewBoundary(3253, 3267, 3442, 3455, 1),
		game.NewBoundary(3253, 3267, 3442, 3455, 2),
		game.NewBoundary(3265, 3267, 3456, 3459, 0),
		game.NewBoundary(3265, 3267, 3456, 3459, 1),
		game.NewBoundary(3265, 3267, 3456, 3459, 2),
		game.NewBoundary(1735, 1785, 4935, 4980, 0),
	})
	area.PostEnterHook = func(actor game.AreaActor) {
		if actor.IsPlayer() {
			delete(s.hudHiddenStudy, actor.AsPlayer())
			s.showHud(actor.AsPlayer())
		}
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor.IsPlayer() {
			delete(s.hudHiddenStudy, actor.AsPlayer())
			if !logout {
				s.hideHud(actor.AsPlayer())
			} else {
				delete(s.hudShown, actor.AsPlayer())
			}
		}
	}
	api.RegisterArea(area)
	api.OnObjectInteractionNamed("Information booth", map[string]plugins.ObjectInteractionHandler{
		"Check Kudos": func(event *plugins.ObjectInteractionEvent) bool {
			s.checkKudos(event.Player)
			return true
		},
	})
	api.OnObjectInteractionNamed("Display case", map[string]plugins.ObjectInteractionHandler{
		"Study": func(event *plugins.ObjectInteractionEvent) bool {
			return s.studyDisplay(event.Player, event.ObjectID, event.Location)
		},
	})
	api.OnCustomEvent(game.InterfaceClosedEventName, s.interfaceClosed)

	// Login restore and logout cleanup.
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		s.onLogin(event.Player)
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if player := payloadPlayer(payload); player != nil {
			s.onLogin(player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		s.onLogout(event.Player)
	})

	s.registerQuiz(api)
	s.registerSalvaging(api)
	s.registerScoreboard242(api)
}

// --- payload helpers: the custom-event payloads are maps
// from this port's own callers, but the fossil storage
// module asks "archaeology:has-kit" with a struct pointer,
// so both shapes are read and filled.

func payloadPlayer(payload any) *game.Player {
	switch p := payload.(type) {
	case *game.Player:
		return p
	case map[string]any:
		player, _ := p["player"].(*game.Player)
		return player
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer && !value.IsNil() &&
		value.Elem().Kind() == reflect.Struct {
		if field := value.Elem().FieldByName("Player"); field.IsValid() {
			player, _ := field.Interface().(*game.Player)
			return player
		}
	}
	return nil
}

func payloadInt(payload any, key string) (int, bool) {
	if m, ok := payload.(map[string]any); ok {
		return attrIntOK(m[key])
	}
	return 0, false
}

func payloadString(payload any, key string) (string, bool) {
	if m, ok := payload.(map[string]any); ok {
		text, ok := m[key].(string)
		return text, ok
	}
	return "", false
}

func payloadSetInt(payload any, key string, value int) {
	if m, ok := payload.(map[string]any); ok {
		m[key] = value
	}
}

func payloadSetBool(payload any, key string, value bool) {
	if m, ok := payload.(map[string]any); ok {
		m[key] = value
		return
	}
	reflectValue := reflect.ValueOf(payload)
	if reflectValue.Kind() == reflect.Pointer && !reflectValue.IsNil() &&
		reflectValue.Elem().Kind() == reflect.Struct {
		field := reflectValue.Elem().FieldByName("HasKit")
		if field.IsValid() && field.CanSet() && field.Type() == reflect.TypeOf((*bool)(nil)) {
			field.Set(reflect.ValueOf(&value))
		}
	}
}

func attrIntOK(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	}
	return 0, false
}

func attrInt(value any) int {
	n, _ := attrIntOK(value)
	return n
}

func attrBool(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case int:
		return v != 0
	case float64:
		return v != 0
	}
	return false
}

// --- the Kudos ledger ---

func (s *state) kudos(p *game.Player) int {
	if p == nil {
		return 0
	}
	return attrInt(p.GetAttribute(kudosAttr))
}

func (s *state) sendKudos(p *game.Player) {
	if sender := senderOf(p); sender != nil {
		sender.SendVarbit(kudosVarbit, clamp(s.kudos(p), 0, 2047))
	}
}

// awardKudos adds Kudos, tells the player (the spam-filtered
// line and sound upstream sends), and emits
// "museum:kudos-changed" for anything listening.
func (s *state) awardKudos(p *game.Player, amount int, source string) int {
	next := s.kudos(p) + amount
	p.SetAttribute(kudosAttr, next)
	s.sendKudos(p)
	if sender := senderOf(p); sender != nil {
		sender.SendTypedGameMessage(protocol.ChatTypeSpam,
			"You have earned Kudos with the Museum!", "")
		sender.SendSound(3653, 255, 0)
	}
	if s.api != nil {
		s.api.EmitCustomEvent("museum:kudos-changed", map[string]any{
			"player": p, "kudos": next, "amount": amount, "source": source,
		})
	}
	return next
}

func clamp(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

// museumState is the persisted dig/minas record, kept in
// upstream's attribute shape.
type museumState struct {
	Displayed []int
	Shown     []int
	Minas     []string
}

func (s *state) readState(p *game.Player) museumState {
	var out museumState
	raw, _ := p.GetAttribute(museumStateAttr).(map[string]any)
	if raw == nil {
		return out
	}
	if dig, _ := raw["dig"].(map[string]any); dig != nil {
		out.Displayed = intList(dig["displayed"])
		out.Shown = intList(dig["shown"])
	}
	out.Minas = stringList(raw["minas"])
	return out
}

func (s *state) writeState(p *game.Player, st museumState) {
	displayed := make([]any, len(st.Displayed))
	for i, id := range st.Displayed {
		displayed[i] = id
	}
	shown := make([]any, len(st.Shown))
	for i, id := range st.Shown {
		shown[i] = id
	}
	minas := make([]any, len(st.Minas))
	for i, key := range st.Minas {
		minas[i] = key
	}
	p.SetAttribute(museumStateAttr, map[string]any{
		"dig":   map[string]any{"displayed": displayed, "shown": shown},
		"minas": minas,
	})
}

func intList(value any) []int {
	var out []int
	switch list := value.(type) {
	case []any:
		for _, entry := range list {
			if n, ok := attrIntOK(entry); ok {
				out = append(out, n)
			}
		}
	case []int:
		out = append(out, list...)
	}
	return out
}

func stringList(value any) []string {
	var out []string
	switch list := value.(type) {
	case []any:
		for _, entry := range list {
			if text, ok := entry.(string); ok {
				out = append(out, text)
			}
		}
	case []string:
		out = append(out, list...)
	}
	return out
}

func containsInt(list []int, value int) bool {
	for _, entry := range list {
		if entry == value {
			return true
		}
	}
	return false
}

func containsString(list []string, value string) bool {
	for _, entry := range list {
		if entry == value {
			return true
		}
	}
	return false
}

// questComplete asks the quests module, as upstream does;
// an unregistered quest answers false.
func (s *state) questComplete(p *game.Player, key string) bool {
	if s.api == nil {
		return false
	}
	request := map[string]any{"player": p, "key": key, "complete": false}
	s.api.EmitCustomEvent("quest:is-complete", request)
	return attrBool(request["complete"])
}

func hasItem(p *game.Player, itemID int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0
}

func wearingAny(p *game.Player, itemIDs []int) bool {
	equipment := p.Equipment()
	if equipment == nil {
		return false
	}
	for slot := 0; slot < 14; slot++ {
		item := equipment.ItemAt(slot)
		if item.ID() < 0 {
			continue
		}
		for _, id := range itemIDs {
			if item.ID() == id {
				return true
			}
		}
	}
	return false
}

// hasKit is the full cleaning kit: tools carried, gloves
// and boots worn.
func (s *state) hasKit(p *game.Player) bool {
	return hasItem(p, trowelID) && hasItem(p, rockPickID) &&
		hasItem(p, specimenBrushID) &&
		wearingAny(p, leatherGlovesIDs) && wearingAny(p, leatherBootsIDs)
}

// giveItem force-adds, dropping any overflow at the
// player's feet, as upstream's giveReward does.
func giveItem(p *game.Player, itemID, amount int) {
	if p == nil || amount <= 0 || p.Inventory() == nil {
		return
	}
	fit := p.Inventory().GetAddableAmount(game.NewItem(itemID, amount))
	if fit > 0 {
		p.Inventory().Add(game.NewItem(itemID, fit), true)
	}
	if fit < amount && game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(itemID, amount-fit), p.Location(), p)
	}
}

// --- Dig Site cleaning ---

func (s *state) takeTools(p *game.Player) {
	tools := []int{trowelID, rockPickID, specimenBrushID, leatherGlovesID, leatherBootsID}
	missing := []int{}
	for _, id := range tools {
		if !hasItem(p, id) {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		p.SendMessage("You already have the tools.")
		return
	}
	if p.Inventory() == nil || p.Inventory().GetFreeSlots() < len(missing) {
		p.SendMessage("You have no space in your inventory.")
		return
	}
	for _, id := range missing {
		p.Inventory().Adds(id, 1)
	}
	p.Inventory().RefreshItems()
	p.SendMessage("You take the tools from the rack.")
}

func (s *state) takeFind(p *game.Player) {
	if !s.questComplete(p, "the_dig_site") {
		p.SendMessage("You need to have completed The Dig Site to clean finds here.")
		return
	}
	if p.Inventory() == nil || p.Inventory().IsFull() {
		p.SendMessage("You have no space in your inventory.")
		return
	}
	p.Inventory().Adds(uncleanedFind, 1)
	p.Inventory().RefreshItems()
}

type cleanOutcome struct {
	itemID int
	amount int
	weight int
	unique bool // suppressed once held or displayed
	neck   bool // the clean necklace: suppressed only while held
}

var unremarkableOutcomes = []cleanOutcome{
	{687, 1, 26, false, false},  // broken arrow
	{690, 1, 26, false, false},  // broken glass
	{1203, 1, 26, false, false}, // iron dagger
	{1627, 1, 13, false, false}, // uncut jade
	{526, 1, 13, false, false},  // bones
	{coinsID, 5, 13, false, false},
}

func (s *state) cleanFind(p *game.Player) {
	if !s.questComplete(p, "the_dig_site") {
		p.SendMessage("You need to have completed The Dig Site to clean finds here.")
		return
	}
	if !s.hasKit(p) {
		p.SendMessage("You need a trowel, rock pick, specimen brush, leather gloves and leather boots to clean finds.")
		return
	}
	if !hasItem(p, uncleanedFind) {
		return
	}
	p.Inventory().DeleteNumber(uncleanedFind, 1)
	if rand.IntN(100) < 14 {
		p.Inventory().RefreshItems()
		p.SendMessage("The find crumbles to dust in your hands - oops! Better not let the professionals see that one!")
		return
	}
	st := s.readState(p)
	outcomes := []cleanOutcome{
		{oldSymbol, 1, 6, true, false},
		{ancientSymbol, 1, 6, true, false},
		{oldCoin, 1, 6, true, false},
		{ancientCoin, 1, 6, true, false},
		{cleanNecklace, 1, 2, false, true},
		{pottery, 1, 19, false, false},
		{jewellery, 1, 19, false, false},
		{oldChippedVase, 1, 19, false, false},
		{arrowheads, 1, 19, false, false},
	}
	total := 0
	for _, outcome := range outcomes {
		total += outcome.weight
	}
	roll := rand.IntN(total)
	var picked cleanOutcome
	for _, outcome := range outcomes {
		if roll < outcome.weight {
			picked = outcome
			break
		}
		roll -= outcome.weight
	}
	suppressed := (picked.unique && (hasItem(p, picked.itemID) ||
		containsInt(st.Displayed, picked.itemID))) ||
		(picked.neck && hasItem(p, picked.itemID))
	if suppressed {
		inner := 0
		for _, outcome := range unremarkableOutcomes {
			inner += outcome.weight
		}
		roll = rand.IntN(inner)
		for _, outcome := range unremarkableOutcomes {
			if roll < outcome.weight {
				picked = outcome
				break
			}
			roll -= outcome.weight
		}
		p.Inventory().Adds(picked.itemID, picked.amount)
		p.Inventory().RefreshItems()
		if picked.amount > 1 {
			p.SendMessage("You find " + strconv.Itoa(picked.amount) + " coins.")
		} else {
			p.SendMessage("You find something unremarkable.")
		}
		return
	}
	p.Inventory().Adds(picked.itemID, picked.amount)
	p.Inventory().RefreshItems()
	if artefact := artefactByItem(picked.itemID); artefact != nil {
		article := "a"
		if strings.ContainsRune("aeiou", rune(artefact.name[0])) {
			article = "an"
		}
		p.SendMessage("You find " + article + " " + artefact.name + ".")
	} else {
		p.SendMessage("You find something interesting.")
	}
}

func (s *state) placeArtefact(p *game.Player, artefact *displayArtefact) {
	st := s.readState(p)
	if !hasItem(p, artefact.itemID) {
		return
	}
	if containsInt(st.Displayed, artefact.itemID) {
		p.SendMessage("You've already shown one of those. You can pop this one in the finds crate over in the corner.")
		return
	}
	if artefact.unique {
		// Every carried and banked copy goes, as upstream.
		p.Inventory().DeleteNumber(artefact.itemID, p.Inventory().GetAmount(artefact.itemID))
		for tab := 0; tab < p.BankCount(); tab++ {
			bank := p.Bank(tab)
			if bank != nil && bank.GetAmount(artefact.itemID) > 0 {
				bank.DeleteNumber(artefact.itemID, bank.GetAmount(artefact.itemID))
			}
		}
	} else {
		p.Inventory().DeleteNumber(artefact.itemID, 1)
	}
	p.Inventory().RefreshItems()
	st.Displayed = append(st.Displayed, artefact.itemID)
	s.writeState(p, st)
	if sender := senderOf(p); sender != nil {
		sender.SendVarbit(artefact.varbit, 1)
	}
	s.awardKudos(p, 10, "display:"+artefact.name)
	p.SendMessage("You place the " + artefact.name + " in display case " +
		strconv.Itoa(artefact.caseNo) + ".")
}

func archaeologistName(npcID int) string {
	switch npcID {
	case 1903:
		return "Barnabus Hurma"
	case 1904:
		return "Marius Giste"
	case 1905:
		return "Caden Azro"
	case 1906:
		return "Thias Leacke"
	case 1907:
		return "Sinco Doar"
	case 1908:
		return "Tinse Torpe"
	}
	return ""
}

// selectInteresting keeps only the "I found something
// interesting" option of the archaeologist menu, as
// upstream's item-on-NPC start does.
func selectInteresting(steps []definition.DialogueStep) []definition.DialogueStep {
	for _, step := range steps {
		for _, option := range step.Options {
			if strings.Contains(strings.ToLower(option.Text), "i found something interesting") {
				return option.Steps
			}
		}
		if nested := selectInteresting(step.Steps); nested != nil {
			return nested
		}
	}
	return nil
}

// assessmentCondition answers the archaeologists' prose
// conditions about which find is being shown and whether
// it has been shown or displayed before.
func (s *state) assessmentCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if !archaeologistIDs[event.NpcID] {
		return nil
	}
	text := strings.ToLower(event.Text)
	answer := func(value bool) *bool { return &value }
	st := s.readState(event.Player)
	held := func(itemID int) bool { return hasItem(event.Player, itemID) }
	if strings.HasPrefix(text, "if the player doesn't have any of the above") {
		for _, itemID := range assessmentOrder {
			if held(itemID) {
				return answer(false)
			}
		}
		return answer(true)
	}
	for i, outer := range assessmentOuter {
		if strings.HasPrefix(text, outer) {
			if !held(assessmentOrder[i]) {
				return answer(false)
			}
			for _, earlier := range assessmentOrder[:i] {
				if held(earlier) {
					return answer(false)
				}
			}
			return answer(true)
		}
	}
	inner := -1
	for i, name := range assessmentInner {
		if strings.Contains(text, name) {
			inner = i
			break
		}
	}
	if inner < 0 {
		return nil
	}
	itemID := assessmentOrder[inner]
	switch {
	case strings.Contains(text, "for the first time"):
		return answer(held(itemID) && !containsInt(st.Shown, itemID) &&
			!containsInt(st.Displayed, itemID))
	case strings.Contains(text, "after being told"):
		return answer(held(itemID) && containsInt(st.Shown, itemID) &&
			!containsInt(st.Displayed, itemID))
	case strings.Contains(text, "after putting it in a display case"):
		return answer(held(itemID) && containsInt(st.Displayed, itemID))
	}
	return nil
}

// assessmentChosen records a find as shown once its
// "for the first time" branch is taken.
func (s *state) assessmentChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || !archaeologistIDs[event.NPCID] {
		return
	}
	text := strings.ToLower(event.Text)
	if !strings.Contains(text, "for the first time") {
		return
	}
	for i, inner := range assessmentInner {
		if strings.Contains(text, inner) && artefactByItem(assessmentOrder[i]) != nil {
			st := s.readState(event.Player)
			if !containsInt(st.Shown, assessmentOrder[i]) {
				st.Shown = append(st.Shown, assessmentOrder[i])
				s.writeState(event.Player, st)
			}
			return
		}
	}
}

// --- Historian Minas's reports ---

type minasReport struct {
	key       string
	kudos     int
	lampID    int // 0: no lamp
	finalLine string
	payAfter  bool
}

var minasReportSteps = map[string]string{
	"S57fCr": "demon_slayer",
	"QqHvp-": "shield_of_arrav",
	"oGD9-i": "rune_mysteries",
	"GpIr8R": "observatory_quest",
	"RaNFxc": "merlins_crystal",
	"EZzFyt": "grand_tree",
	"3q8-VQ": "priest_in_peril",
	"dHMXRQ": "in_aid_of_the_myreque",
	"Yq_0tv": "a_tail_of_two_cats",
	"4Ij9Rt": "making_history",
	"SJoct1": "temple_of_ikov",
	"9_Sehd": "hazeel_cult",
	"jeha67": "defender_of_varrock",
}

var minasReportLamps = map[string]int{
	"merlins_crystal":         11185,
	"shield_of_arrav":         11186,
	"making_history":          11187,
	"defender_of_varrock":     28820,
	"curse_of_the_empty_lord": 11188,
}

// reportDisplayVarbits are the timeline-floor display
// varbits each report lights, with the value it sets;
// shared varbits show the highest reported value.
var reportDisplayVarbits = map[string][][2]int{
	"demon_slayer":            {{3653, 1}},            // vm_silverlight
	"shield_of_arrav":         {{3656, 1}, {9679, 1}}, // vm_soa, vm_soa_vis
	"rune_mysteries":          {{3661, 1}},            // vm_runes
	"observatory_quest":       {{3652, 1}},            // vm_observatory
	"merlins_crystal":         {{3655, 1}},            // vm_excalibur
	"grand_tree":              {{3658, 1}},            // vm_glider
	"priest_in_peril":         {{3651, 1}},            // vm_salveknights
	"in_aid_of_the_myreque":   {{3651, 2}},
	"a_tail_of_two_cats":      {{3657, 1}}, // vm_robert
	"making_history":          {{3654, 1}}, // vm_lathas
	"temple_of_ikov":          {{3650, 1}}, // vm_staff_of_armadyl
	"curse_of_the_empty_lord": {{3650, 2}},
	"hazeel_cult":             {{3659, 1}}, // vm_ardy
	"what_lies_below":         {{3660, 1}}, // vm_surok
	"defender_of_varrock":     {{9678, 1}}, // vm_dov
}

var ghostlyRobeIDs = []int{6107, 6110, 6106, 6108, 6109, 6111}

func (s *state) hasGhostlyRobes(p *game.Player) bool {
	for _, id := range ghostlyRobeIDs {
		if !hasItem(p, id) && !wearingAny(p, []int{id}) {
			return false
		}
	}
	return true
}

func (s *state) reportAvailable(p *game.Player, key string) bool {
	st := s.readState(p)
	if containsString(st.Minas, key) {
		return false
	}
	switch key {
	case "what_lies_below":
		return s.questComplete(p, key) && hasItem(p, dagonhaiHistory)
	case "curse_of_the_empty_lord":
		return s.questComplete(p, key) && s.hasGhostlyRobes(p)
	}
	return s.questComplete(p, key)
}

func (s *state) anyReportAvailable(p *game.Player) bool {
	for _, key := range minasReportSteps {
		if s.reportAvailable(p, key) {
			return true
		}
	}
	st := s.readState(p)
	if !containsString(st.Minas, "what_lies_below") &&
		s.questComplete(p, "what_lies_below") {
		return true
	}
	return s.reportAvailable(p, "curse_of_the_empty_lord")
}

func (s *state) minasCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event.NpcID != minasNPCID || !event.HasStepID {
		return nil
	}
	answer := func(value bool) *bool { return &value }
	switch event.StepID {
	case "IqnOid": // What Lies Below, outer
		return answer(s.questComplete(event.Player, "what_lies_below") &&
			!containsString(s.readState(event.Player).Minas, "what_lies_below"))
	case "rwZB6h": // What Lies Below, no book
		return answer(s.questComplete(event.Player, "what_lies_below") &&
			!containsString(s.readState(event.Player).Minas, "what_lies_below") &&
			!hasItem(event.Player, dagonhaiHistory))
	case "owQpNk": // What Lies Below, with book
		return answer(s.questComplete(event.Player, "what_lies_below") &&
			!containsString(s.readState(event.Player).Minas, "what_lies_below") &&
			hasItem(event.Player, dagonhaiHistory))
	case "0sSqOl": // Curse of the Empty Lord
		return answer(s.reportAvailable(event.Player, "curse_of_the_empty_lord"))
	case "wVA1Ww": // nothing to report
		return answer(!s.anyReportAvailable(event.Player) &&
			!s.reportedInTalk[event.Player])
	case "-rp2hA": // Temple of Ikov, guardians' side
		return answer(s.questComplete(event.Player, "temple_of_ikov") &&
			attrInt(event.Player.GetAttribute("quest.temple_of_ikov.side")) == 1)
	case "VwYHY3": // Temple of Ikov, Lucien's side
		return answer(s.questComplete(event.Player, "temple_of_ikov") &&
			attrInt(event.Player.GetAttribute("quest.temple_of_ikov.side")) == 2)
	}
	if key, ok := minasReportSteps[event.StepID]; ok {
		return answer(s.reportAvailable(event.Player, key))
	}
	return nil
}

// minasChosen arms the pending report when a report branch
// is taken: the branch's last speech line, read from the
// transcript, is where the Kudos (and any lamp) pay out.
func (s *state) minasChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.NPCID != minasNPCID {
		return
	}
	key, kudos := "", 5
	if k, found := minasReportSteps[event.StepID]; found {
		key = k
	}
	switch event.StepID {
	case "owQpNk":
		key = "what_lies_below"
	case "0sSqOl":
		key, kudos = "curse_of_the_empty_lord", 10
	}
	if key == "" || s.transcripts == nil {
		return
	}
	if containsString(s.readState(event.Player).Minas, key) ||
		!s.questComplete(event.Player, key) {
		return
	}
	record := s.transcripts("Historian Minas")
	if record == nil {
		return
	}
	branch := findStepBranch(record.Steps, event.StepID)
	if branch == nil {
		return
	}
	finalLine := lastSpeechLine(branch)
	if finalLine == "" {
		return
	}
	s.pendingMinas[event.Player] = &minasReport{
		key: key, kudos: kudos, lampID: minasReportLamps[key],
		finalLine: finalLine,
		payAfter:  minasReportLamps[key] != 0,
	}
}

func findStepBranch(steps []definition.DialogueStep, stepID string) []definition.DialogueStep {
	for i := range steps {
		step := &steps[i]
		if step.ID == stepID {
			return step.Steps
		}
		if found := findStepBranch(step.Steps, stepID); found != nil {
			return found
		}
		for j := range step.Options {
			if found := findStepBranch(step.Options[j].Steps, stepID); found != nil {
				return found
			}
		}
	}
	return nil
}

func lastSpeechLine(steps []definition.DialogueStep) string {
	last := ""
	for _, step := range steps {
		switch {
		case step.HasPlayer:
			last = step.PlayerText
		case step.HasNPC:
			last = step.NPCText
		case step.Type == "line" && step.HasText:
			last = step.Text
		}
		if nested := lastSpeechLine(step.Steps); nested != "" {
			last = nested
		}
		for _, option := range step.Options {
			if nested := lastSpeechLine(option.Steps); nested != "" {
				last = nested
			}
		}
	}
	return last
}

func (s *state) minasLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.NPCID != minasNPCID {
		return
	}
	pending := s.pendingMinas[event.Player]
	if pending == nil {
		return
	}
	if strings.TrimSpace(event.Text) != strings.TrimSpace(pending.finalLine) {
		return
	}
	pay := func() { s.payReport(event.Player, pending) }
	if pending.payAfter {
		event.After = pay
	} else {
		event.Before = pay
	}
}

type lampOutcome struct {
	given bool
	kept  bool
}

func (s *state) payReport(p *game.Player, report *minasReport) {
	if s.pendingMinas[p] != report {
		return
	}
	delete(s.pendingMinas, p)
	st := s.readState(p)
	if containsString(st.Minas, report.key) || !s.questComplete(p, report.key) {
		return
	}
	if report.key == "what_lies_below" && !hasItem(p, dagonhaiHistory) {
		return
	}
	if report.key == "curse_of_the_empty_lord" && !s.hasGhostlyRobes(p) {
		return
	}
	outcome := &lampOutcome{}
	if report.lampID != 0 {
		switch {
		case hasItem(p, report.lampID):
			outcome.kept = true
		case p.Inventory() == nil || p.Inventory().GetFreeSlots() < 1:
			// A full bag ends the conversation here and the
			// report stays open for a retry, as upstream.
			p.SendMessage("You need at least 1 free inventory space to receive the lamp.")
			if manager := p.GetDialogueManager(); manager != nil {
				manager.Reset()
			}
			if sender := senderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
			return
		default:
			p.Inventory().Adds(report.lampID, 1)
			p.Inventory().RefreshItems()
			outcome.given = true
		}
	}
	s.lampOutcome[p] = outcome
	st.Minas = append(st.Minas, report.key)
	s.writeState(p, st)
	s.reportedInTalk[p] = true
	s.syncReportDisplays(p)
	s.awardKudos(p, report.kudos, "minas:"+report.key)
}

func (s *state) syncReportDisplays(p *game.Player) {
	sender := senderOf(p)
	if sender == nil {
		return
	}
	st := s.readState(p)
	best := map[int]int{}
	for _, key := range st.Minas {
		for _, pair := range reportDisplayVarbits[key] {
			if pair[1] > best[pair[0]] {
				best[pair[0]] = pair[1]
			}
		}
	}
	for varbit, value := range best {
		sender.SendVarbit(varbit, value)
	}
}

// minasAction turns Minas's message steps into statement
// boxes; the lamp line only reaches chat when a lamp was
// actually given in this report.
func (s *state) minasAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.NPCID != minasNPCID || event.Kind != "message" {
		return
	}
	if strings.TrimSpace(event.Text) == "You receive an old lamp." {
		outcome := s.lampOutcome[event.Player]
		delete(s.lampOutcome, event.Player)
		event.Handled = true
		if outcome == nil || !outcome.given {
			return
		}
		event.Player.SendMessage("You receive an old lamp.")
	}
	event.Handled = true
	event.Box = &game.NpcDialogueBox{Statement: true}
}

func (s *state) minasMenu(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.NPCID != minasNPCID {
		return
	}
	delete(s.pendingMinas, event.Player)
	delete(s.lampOutcome, event.Player)
	delete(s.reportedInTalk, event.Player)
}

// --- antique lamps ---

type lampSpec struct {
	xp       int
	minLevel int
}

var lampSpecs = map[int]lampSpec{
	11185: {1000, 20},  // Merlin's Crystal
	11186: {1000, 20},  // Shield of Arrav
	11187: {1000, 20},  // Making History
	28820: {5000, 30},  // Defender of Varrock
	11188: {10000, 50}, // Curse of the Empty Lord
	32871: {5000, 30},  // salvaging, small
	32872: {10000, 40}, // salvaging, medium
	32873: {15000, 50}, // salvaging, large
}

type lampUse struct {
	itemID int
	slot   int
}

func (s *state) rubLamp(p *game.Player, itemID, slot int) bool {
	spec, ok := lampSpecs[itemID]
	if !ok || s.api == nil {
		return false
	}
	use := &lampUse{itemID: itemID, slot: slot}
	s.pendingLamp[p] = use
	request := &xpreward.OpenRequest{
		Player:   p,
		MinLevel: spec.minLevel,
		Title:    "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, statName string) *string {
			return s.confirmLamp(p, use, spec, skill, statName)
		},
	}
	s.api.EmitCustomEvent("xpreward:open", request)
	if !request.Opened {
		delete(s.pendingLamp, p)
		return false
	}
	return true
}

func (s *state) confirmLamp(p *game.Player, use *lampUse, spec lampSpec, skill int, statName string) *string {
	if s.pendingLamp[p] != use {
		return nil
	}
	delete(s.pendingLamp, p)
	item := p.Inventory().Get(use.slot)
	if item.ID() != use.itemID {
		return nil
	}
	if p.Skills().MaxLevel(skill) < spec.minLevel {
		p.SendMessage("You need at least level " + strconv.Itoa(spec.minLevel) +
			" in " + statName + " to use this lamp.")
		return nil
	}
	before := p.Skills().Experience(skill)
	// The world's and the account's rates apply, as they do
	// to the genie lamp; the message keeps the base.
	p.Skills().AddExperienceWithMultipliers(skill, spec.xp, true)
	if p.Skills().Experience(skill) == before {
		p.SendMessage("You cannot gain experience in that skill right now.")
		return nil
	}
	p.Inventory().DeleteAtSlot(use.slot, 1, true)
	text := "<col=0000ff>Your wish has been granted!</col><br>You have been awarded " +
		formatThousands(spec.xp) + " " + statName + " experience!"
	return &text
}

func formatThousands(value int) string {
	text := strconv.Itoa(value)
	if len(text) <= 3 {
		return text
	}
	var parts []string
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	return text + "," + strings.Join(parts, ",")
}

// --- HUD, Check Kudos, Study ---

func (s *state) showHud(p *game.Player) {
	if p == nil || s.hudShown[p] {
		return
	}
	s.hudShown[p] = true
	if sender := senderOf(p); sender != nil {
		sender.SendSubInterface(kudosHudUID, kudosHudGroup, 1)
	}
	s.sendKudos(p)
}

func (s *state) hideHud(p *game.Player) {
	if p == nil || !s.hudShown[p] {
		return
	}
	delete(s.hudShown, p)
	if sender := senderOf(p); sender != nil {
		sender.CloseSubInterface(kudosHudUID)
	}
}

func (s *state) checkKudos(p *game.Player) {
	sender := senderOf(p)
	if sender == nil {
		return
	}
	s.readingKudos[p] = true
	sender.SendVarbit(displayBusy, 1)
	sender.SendInterfaceScriptWithArgs(displayScreen,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	sender.SendInterface(kudosInfoGroup)
}

type displayEntry struct {
	component int
	iface     int
	number    int
	plane     int
	text      string
	variants  []displayVariant
}

type displayVariant struct {
	report        string
	sideAttribute string
	side          int
	hasSide       bool
	text          string
}

func (s *state) studyDisplay(p *game.Player, objectID int, loc game.Location) bool {
	entry, ok := museumDisplays[objectID]
	if !ok || loc.Z != entry.plane {
		return false
	}
	sender := senderOf(p)
	if sender == nil {
		return false
	}
	s.studying[p] = entry.iface
	sender.SendVarbit(displayBusy, 1)
	p.PerformAnimation(studySequence, 0)
	if s.hudShown[p] {
		s.hudHiddenStudy[p] = true
		s.hideHud(p)
	}
	text := entry.text
	st := s.readState(p)
	for _, variant := range entry.variants {
		if !containsString(st.Minas, variant.report) {
			continue
		}
		if variant.hasSide &&
			attrInt(p.GetAttribute(variant.sideAttribute)) != variant.side {
			continue
		}
		text = variant.text
		break
	}
	sender.SendString(text, entry.iface<<16|displayTextComp)
	numberComp := 16
	if entry.iface == timelineGroup {
		numberComp = 84
	}
	sender.SendString(strconv.Itoa(entry.number), entry.iface<<16|numberComp)
	if s.defs != nil {
		if locType := s.defs.GetObject(objectID); locType != nil &&
			len(locType.Models) > 0 && len(locType.Models[0]) > 0 {
			modelUID := entry.iface<<16 | entry.component
			sender.SendPacket(protocol.EncodeWidgetSetModel(modelUID, locType.Models[0][0]))
			sender.SendClientScript(displaySpinner,
				game.ClientScriptInt(0), game.ClientScriptInt(5),
				game.ClientScriptInt(0), game.ClientScriptInt(modelUID))
		}
	}
	sender.SendInterfaceScriptWithArgs(displayScreen,
		game.ClientScriptInt(0), game.ClientScriptInt(100))
	sender.SendInterface(entry.iface)
	return true
}

func (s *state) interfaceClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok {
		if pointer, isPointer := payload.(*game.InterfaceClosedEvent); isPointer && pointer != nil {
			event, ok = *pointer, true
		}
	}
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	sender := senderOf(p)
	if event.InterfaceID == kudosInfoGroup && s.readingKudos[p] {
		delete(s.readingKudos, p)
		if sender != nil {
			sender.SendVarbit(displayBusy, 0)
		}
	}
	if (event.InterfaceID == digsiteDispGroup || event.InterfaceID == timelineGroup) &&
		s.studying[p] == event.InterfaceID {
		delete(s.studying, p)
		if sender != nil {
			sender.SendVarbit(displayBusy, 0)
		}
		p.PerformAnimation(-1, 0)
		if s.hudHiddenStudy[p] {
			delete(s.hudHiddenStudy, p)
			s.showHud(p)
		}
	}
	s.quizInterfaceClosed(p, event.InterfaceID)
}

// --- transcript starts, login, logout ---

// startTranscriptSelect emits the dialogue start the way
// the quests runtime does, with a step selector.
func (s *state) startTranscriptSelect(p *game.Player, npcID int, npc *game.NPC,
	page, variant string,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) bool {
	if s.api == nil {
		return false
	}
	name := page
	if s.defs != nil {
		if npcType := s.defs.GetNpc(npcID); npcType != nil && npcType.Name != "" {
			name = npcType.Name
		}
	}
	request := &game.StartNamedRequest{
		Player: p, NPC: npc, NPCID: npcID, HasNPCID: true,
		DefinitionName: name, DefinitionID: npcID,
		Variant: variant, VariantPage: page, HasVariant: true,
		VariantIsObject: true, Exact: true, Select: selectFn,
	}
	s.api.EmitCustomEvent("npc-dialogue:start", request)
	return request.Handled
}

func (s *state) onLogin(p *game.Player) {
	if p == nil {
		return
	}
	s.sendKudos(p)
	st := s.readState(p)
	if sender := senderOf(p); sender != nil {
		for _, artefact := range displayArtefacts {
			if containsInt(st.Displayed, artefact.itemID) {
				sender.SendVarbit(artefact.varbit, 1)
			}
		}
	}
	s.syncReportDisplays(p)
	s.quizOnLogin(p)
	s.salvagingOnLogin(p)
}

func (s *state) onLogout(p *game.Player) {
	delete(s.pendingMinas, p)
	delete(s.pendingLamp, p)
	delete(s.lampOutcome, p)
	delete(s.reportedInTalk, p)
	delete(s.hudShown, p)
	delete(s.studying, p)
	delete(s.hudHiddenStudy, p)
	delete(s.readingKudos, p)
	delete(s.openQuiz, p)
	delete(s.handingIn, p)
}
