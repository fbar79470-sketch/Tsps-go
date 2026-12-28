// Phase 144 upstream delta batch 6 (worker A): two
// entries transcribed from tsps-main server/plugins/:
// world/ShiloFurnace (members) and npcs/NpcChatter (no
// members flag upstream, so both worlds). No verbatim
// imports or data dumps: ShiloFurnace's strings/constants
// are transcribed, NpcChatter's skip tables (121 NPC
// gamevals, 12 line patterns, from
// npcs/data/npc-chatter.json) are transcribed as Go
// tables below, and the captured-chatter document itself
// (318 NPCs, generated from rsprox captures) is read at
// runtime, never embedded.
//
// Seam census (HEAD e91b1da): neither entry had Go
// handling (grep shilo-furnace/npc-chatter/captured-
// chatter finds nothing; the Shilo Village quest and the
// generic Furnace/Yohnus name hooks are other content).
// The seams used all exist: onBeforeObjectInteraction,
// onItemOnObject, named object/NPC interaction,
// persistAttribute, onServerStartup, the task manager,
// api.SendMultiChatboxPrompt, entered-amount prompts,
// EmitObjectInteraction/EmitItemOnObject re-runs,
// api.ObjectDefinition (forPlayer), diary:is-complete
// (answered by achievementdiaries), NPC ForceChat /
// PerformAnimation, game.PlayAreaSound, and the world's
// ActiveNPCsForUpdate / IsLocationActive (no plugin-API
// accessor, so exported setters below).
//
// Wiring the coordinator must add:
//   - SetDefinitionsBatch6A(defs) before hub load
//     (pluginwiring beside the batch 5 setters): resolves
//     the lit furnace (zqfurnace_lit) and Yohnus
//     (shilofurnaceowner) gamevals and every chatter
//     NPC's gameval. Unwired, the furnace gate and the
//     Yohnus coffer are inert (the fee is never asked,
//     as upstream when its ids are unresolved) and no
//     chatter NPC resolves.
//   - The captured-chatter document placed at
//     data/definitions/npc-captured-chatter.json in the
//     Go repo (upstream server/data/definitions/; the
//     batch4_b custom-definitions precedent), plus
//     SetBatch6ADataRoot(root) if the server root is not
//     the working directory. Missing/unreadable, NpcChatter
//     loads nothing and stays silent (upstream throws at
//     startup; Go fails closed and records the error).
//   - SetBatch6AActiveNpcs(world.ActiveNPCsForUpdate)
//     and SetBatch6ALocationActive(world.IsLocationActive)
//     in installPluginWorldSeams. Unwired, no chatter NPC
//     is ever discovered and any scheduled one is pruned.
//
// Named gaps, fail-closed or degraded:
//   - Go's onItemOnObject has no { before: true } form:
//     the item gate is an ordinary main hook, so an
//     earlier-registered handler that claims an item used
//     on the Shilo furnace (Smithing/Crafting register
//     before this plugin in load order) still takes the
//     click without the fee. The Smelt gate is exact
//     (onBeforeObjectInteraction), and the item gate
//     claims every use it reaches first. A before-form
//     item-on-object hook in internal/plugins closes this.
//   - ItemOnObjectEvent carries no Definition, so the
//     item gate resolves the forPlayer definition through
//     api.ObjectDefinition; without the coordinator's
//     definition resolver it never matches (the object
//     gate reads the event's filled Definition first).
//   - Chatter NPC ids resolve by gameval name through
//     the cache, as upstream; the document's own keys
//     (the ids it was generated with) are not trusted.
//     NPCs whose gameval no longer resolves are counted
//     and skipped, as upstream warns and skips.
package upstreamdelta

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (worker A batch 6; batch6a-prefixed) ---

// batch6aSender is the session surface this file sends
// through (PacketSender upstream); *session.Session
// satisfies it, a session without it drops the sends.
type batch6aSender interface {
	SendInterfaceRemoval()
	SendEnterAmountPrompt(prompt string)
}

func batch6aSenderOf(p *game.Player) batch6aSender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(batch6aSender)
	return s
}

type batch6aState struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks func() *game.TaskManager
	defs  *cache.CacheDefinitions

	// ShiloFurnace.
	litFurnaceID int // -1 = unresolved
	yohnusID     int // -1 = unresolved
	paid         map[*game.Player]bool

	// NpcChatter.
	dataRoot       string
	activeNpcs     func() []*game.NPC
	locationActive func(game.Location) bool
	chatterByID    map[int]*batch6aChatter
	live           map[*game.NPC]*batch6aChatterState
	nextDiscover   int64
	chatterStarted bool
	chatterLoadErr error
	chatterMissing int

	// Test seams; nil means the live route.
	promptFn     func(player *game.Player, title string, pairs ...any) bool
	emitObjectFn func(event *plugins.ObjectInteractionEvent) bool
	emitItemFn   func(event *plugins.ItemOnObjectEvent) bool
	objectDefFn  func(id int, player *game.Player) plugins.ObjectDefinition
	soundFn      func(player *game.Player, soundID int)
	dataFn       func() ([]byte, error)
	npcIDFn      func(name string) (int, bool)
	randFn       func() float64
	areaSoundFn  func(opts game.PlayAreaSoundOptions)
}

func newBatch6aState() *batch6aState {
	return &batch6aState{
		litFurnaceID: -1,
		yohnusID:     -1,
		paid:         map[*game.Player]bool{},
		chatterByID:  map[int]*batch6aChatter{},
		live:         map[*game.NPC]*batch6aChatterState{},
	}
}

var batch6a = newBatch6aState()

func (s *batch6aState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.tasks = api.GetTaskManager
}

func (s *batch6aState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetDefinitionsBatch6A installs the cache definitions and
// resolves the Shilo furnace/Yohnus gamevals; chatter NPC
// gamevals resolve through it at startup. The coordinator
// wiring must call it before hub load (the
// SetDefinitionsBatch5C precedent); unresolved ids stay
// inert.
func SetDefinitionsBatch6A(defs *cache.CacheDefinitions) {
	batch6a.defs = defs
	batch6a.resolveIDs()
}

// SetBatch6ADataRoot installs the server root the captured-
// chatter document is read under
// (<root>/data/definitions/npc-captured-chatter.json).
// Unset means the working directory.
func SetBatch6ADataRoot(root string) { batch6a.dataRoot = root }

// SetBatch6AActiveNpcs installs the active-NPC list chatter
// discovery scans (world.ActiveNPCsForUpdate). The
// coordinator wiring must call it in
// installPluginWorldSeams; until then no chatter NPC is
// discovered.
func SetBatch6AActiveNpcs(fn func() []*game.NPC) { batch6a.activeNpcs = fn }

// SetBatch6ALocationActive installs the active-region check
// scheduled chatter NPCs are pruned by
// (world.IsLocationActive). The coordinator wiring must
// call it in installPluginWorldSeams; until then scheduled
// NPCs are pruned at the next tick.
func SetBatch6ALocationActive(fn func(game.Location) bool) {
	batch6a.locationActive = fn
}

func (s *batch6aState) resolveIDs() {
	s.litFurnaceID = -1
	s.yohnusID = -1
	if s.defs == nil {
		return
	}
	if id, ok, err := s.defs.GetLocId("zqfurnace_lit"); err == nil && ok {
		s.litFurnaceID = id
	}
	if id, ok, err := s.defs.GetNpcId("shilofurnaceowner"); err == nil && ok {
		s.yohnusID = id
	}
}

func (s *batch6aState) npcID(name string) (int, bool) {
	if s.npcIDFn != nil {
		return s.npcIDFn(name)
	}
	if s.defs == nil {
		return 0, false
	}
	id, ok, err := s.defs.GetNpcId(name)
	return id, err == nil && ok
}

func (s *batch6aState) randFloat() float64 {
	if s.randFn != nil {
		return s.randFn()
	}
	return rand.Float64()
}

// batch6aAttrInt reads a numeric attribute (int in session,
// float64 after a JSON save round-trip).
func batch6aAttrInt(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

// batch6aFormatCount is toLocaleString("en-US").
func batch6aFormatCount(count int) string {
	digits := strconv.Itoa(count)
	negative := strings.HasPrefix(digits, "-")
	if negative {
		digits = digits[1:]
	}
	var parts []string
	for len(digits) > 3 {
		parts = append([]string{digits[len(digits)-3:]}, parts...)
		digits = digits[:len(digits)-3]
	}
	parts = append([]string{digits}, parts...)
	if negative {
		return "-" + strings.Join(parts, ",")
	}
	return strings.Join(parts, ",")
}

func init() {
	plugins.Register(ShiloFurnacePlugin)
	plugins.Register(NpcChatterPlugin)
}

// ---------------------------------------------------------------------------
// ShiloFurnace (world/ShiloFurnace.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch6aCofferAttribute   = "shilo-furnace:coffer"
	batch6aDontAskAttribute  = "shilo-furnace:dont-ask"
	batch6aFurnaceFee        = 20
	batch6aCofferMax         = 40000
	batch6aCoinsID           = 995  // COINS
	batch6aCoinsSound        = 2115 // synth with every deposit
	batch6aEmptyTitle        = "Your coffer is empty."
	batch6aEmptiedMessage    = "<col=ff0000>Your coffer is empty. You must top it up before you can use the furnace again."
	batch6aNoCoinsLine       = "Sorry Bwana - I charge a fee of 20 coins to use my furnace."
	batch6aEliteDepositText  = "You have earned the Elite Karamja reward, so you no longer need to pay to use this furnace."
	batch6aAlreadyEmptyText  = "It's already empty."
	batch6aNothingText       = "Nothing interesting happens."
	batch6aNoSpaceText       = "You don't have enough inventory space."
	batch6aDiaryCompleteName = "diary:is-complete"
)

// batch6aDiaryCompleteRequest is the "diary:is-complete"
// query ({ player, diary, tier, complete } upstream),
// answered by achievementdiaries.
type batch6aDiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

// ShiloFurnacePlugin is the ShiloFurnace entry (members).
var ShiloFurnacePlugin = plugins.Plugin{
	Name:        "ShiloFurnace",
	Description: "Yohnus' furnace in Shilo Village: 20 coins a use from a coffer of up to 40,000 coins, free after the elite Karamja Diary.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch6a.attach(api)
		api.PersistAttribute(batch6aCofferAttribute, 0)
		api.PersistAttribute(batch6aDontAskAttribute, false)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { batch6a.resolveIDs() })
		api.OnBeforeObjectInteraction(batch6a.batch6aGateSmelt)
		api.OnItemOnObject(batch6a.batch6aGateItem, nil)
		api.OnObjectInteractionNamed("Furnace", map[string]plugins.ObjectInteractionHandler{
			"Coffer": batch6a.batch6aCofferOnFurnace,
		})
		api.OnNpcInteraction("Yohnus", map[string]plugins.NpcInteractionHandler{
			"Coffer": batch6a.batch6aCofferOnYohnus,
		})
	},
}

func batch6aCoinsOf(player *game.Player) int {
	if player == nil || player.Inventory() == nil {
		return 0
	}
	return player.Inventory().GetAmount(batch6aCoinsID)
}

func batch6aCofferOf(player *game.Player) int {
	return batch6aAttrInt(player, batch6aCofferAttribute)
}

func batch6aSetCoffer(player *game.Player, amount int) {
	player.SetAttribute(batch6aCofferAttribute, amount)
}

// batch6aEliteFree is the elite Karamja Diary query.
func (s *batch6aState) batch6aEliteFree(player *game.Player) bool {
	request := &batch6aDiaryCompleteRequest{Player: player, Diary: "karamja", Tier: "elite"}
	s.emitEvent(batch6aDiaryCompleteName, request)
	return request.Complete
}

// batch6aIsShiloFurnace reports whether the definition the
// player sees is the lit child of the zqfurnace multiloc.
func (s *batch6aState) batch6aIsShiloFurnace(definition plugins.ObjectDefinition, objectID int, player *game.Player) bool {
	if s.litFurnaceID < 0 {
		return false
	}
	if definition == nil {
		definition = s.batch6aObjectDefinition(objectID, player)
	}
	return definition != nil && definition.ID() == s.litFurnaceID
}

func (s *batch6aState) batch6aObjectDefinition(id int, player *game.Player) plugins.ObjectDefinition {
	if s.objectDefFn != nil {
		return s.objectDefFn(id, player)
	}
	if s.api != nil {
		return s.api.ObjectDefinition(id, player)
	}
	return nil
}

// batch6aGateSmelt is gateSmelt: Smelt on the furnace asks
// for the fee first; the paid click passes.
func (s *batch6aState) batch6aGateSmelt(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !strings.EqualFold(event.Option, "smelt") ||
		!s.batch6aIsShiloFurnace(event.Definition, event.ObjectID, event.Player) {
		return
	}
	if s.paid[event.Player] {
		delete(s.paid, event.Player)
		return
	}
	event.Handled = true
	s.batch6aRequireFee(event.Player, true, func() {
		rerun := *event
		rerun.Handled = false
		s.batch6aRerun(event.Player, func() bool { return s.batch6aEmitObject(&rerun) })
	})
}

// batch6aGateItem is gateItem: an item used on the furnace
// asks for the fee first, whatever the item.
func (s *batch6aState) batch6aGateItem(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !s.batch6aIsShiloFurnace(nil, event.ObjectID, event.Player) {
		return
	}
	if s.paid[event.Player] {
		delete(s.paid, event.Player)
		return
	}
	event.Handled = true
	s.batch6aRequireFee(event.Player, false, func() {
		rerun := *event
		rerun.Handled = false
		handled := s.batch6aRerun(event.Player, func() bool { return s.batch6aEmitItem(&rerun) })
		if !handled {
			event.Player.SendMessage(batch6aNothingText)
		}
	})
}

func (s *batch6aState) batch6aRerun(player *game.Player, emit func() bool) bool {
	s.paid[player] = true
	defer delete(s.paid, player)
	return emit()
}

func (s *batch6aState) batch6aEmitObject(event *plugins.ObjectInteractionEvent) bool {
	if s.emitObjectFn != nil {
		return s.emitObjectFn(event)
	}
	if s.api != nil {
		return s.api.EmitObjectInteraction(event)
	}
	return false
}

func (s *batch6aState) batch6aEmitItem(event *plugins.ItemOnObjectEvent) bool {
	if s.emitItemFn != nil {
		return s.emitItemFn(event)
	}
	if s.api != nil {
		return s.api.EmitItemOnObject(event)
	}
	return false
}

func (s *batch6aState) batch6aPrompt(player *game.Player, title string, pairs ...any) bool {
	if s.promptFn != nil {
		return s.promptFn(player, title, pairs...)
	}
	if s.api != nil {
		return s.api.SendMultiChatboxPrompt(player, title, pairs...)
	}
	return false
}

// batch6aRequireFee asks for or takes the fee, then calls
// proceed (requireFee upstream).
func (s *batch6aState) batch6aRequireFee(player *game.Player, smelt bool, proceed func()) {
	if s.batch6aEliteFree(player) {
		proceed()
		return
	}
	coffer := batch6aCofferOf(player)
	if coffer < batch6aFurnaceFee {
		s.batch6aOfferTopUp(player, proceed)
		return
	}
	if dontAsk, _ := player.GetAttribute(batch6aDontAskAttribute).(bool); dontAsk {
		s.batch6aCharge(player, smelt)
		proceed()
		return
	}
	s.batch6aPrompt(player, fmt.Sprintf("Furnace coffer: %s coins", batch6aFormatCount(coffer)),
		"Pay 20 coins to use the furnace.", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			s.batch6aPayAndProceed(p, false, proceed)
		}),
		"Pay 20 coins and don't ask again.", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			s.batch6aPayAndProceed(p, true, proceed)
		}),
		"Cancel.", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			batch6aCloseChatbox(p)
		}))
}

func (s *batch6aState) batch6aPayAndProceed(player *game.Player, dontAsk bool, proceed func()) {
	batch6aCloseChatbox(player)
	if batch6aCofferOf(player) < batch6aFurnaceFee {
		return
	}
	if dontAsk {
		player.SetAttribute(batch6aDontAskAttribute, true)
	}
	s.batch6aCharge(player, false)
	proceed()
}

func (s *batch6aState) batch6aOfferTopUp(player *game.Player, proceed func()) {
	uses := min(batch6aCoinsOf(player)/batch6aFurnaceFee,
		(batch6aCofferMax-batch6aCofferOf(player))/batch6aFurnaceFee)
	if uses < 1 {
		s.batch6aYohnusSays(player, batch6aNoCoinsLine)
		return
	}
	pairs := []any{
		"Add one use: 20 coins", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			s.batch6aTopUpAndProceed(p, 1, proceed)
		}),
	}
	// Ours (upstream's note): with coins for one use only,
	// live's second line is unrecorded; it is left out.
	if uses > 1 {
		pairs = append(pairs,
			fmt.Sprintf("Add %s uses: %s coins", batch6aFormatCount(uses), batch6aFormatCount(uses*batch6aFurnaceFee)),
			plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
				s.batch6aTopUpAndProceed(p, uses, proceed)
			}))
	}
	pairs = append(pairs, "Cancel", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
		batch6aCloseChatbox(p)
	}))
	s.batch6aPrompt(player, batch6aEmptyTitle, pairs...)
}

func (s *batch6aState) batch6aTopUpAndProceed(player *game.Player, uses int, proceed func()) {
	batch6aCloseChatbox(player)
	if !s.batch6aDeposit(player, uses*batch6aFurnaceFee) {
		return
	}
	s.batch6aCharge(player, false)
	proceed()
}

// batch6aCharge takes one use's fee from the coffer.
func (s *batch6aState) batch6aCharge(player *game.Player, smelt bool) {
	left := batch6aCofferOf(player) - batch6aFurnaceFee
	batch6aSetCoffer(player, left)
	if left < batch6aFurnaceFee {
		player.SendMessage(batch6aEmptiedMessage)
	} else if smelt {
		player.SendMessage(fmt.Sprintf("Your coffer contains %s coins, enough for %d more furnace uses.",
			batch6aFormatCount(left), left/batch6aFurnaceFee))
	}
}

// batch6aDeposit moves whole uses' worth of coins, up to
// the coffer's room, into the coffer.
func (s *batch6aState) batch6aDeposit(player *game.Player, amount int) bool {
	room := batch6aCofferMax - batch6aCofferOf(player)
	count := min(amount, batch6aCoinsOf(player), room) / batch6aFurnaceFee * batch6aFurnaceFee
	if count < batch6aFurnaceFee {
		return false
	}
	player.Inventory().DeleteNumber(batch6aCoinsID, count)
	batch6aSetCoffer(player, batch6aCofferOf(player)+count)
	if s.soundFn != nil {
		s.soundFn(player, batch6aCoinsSound)
	} else {
		game.SendSound(player, game.NewSound(batch6aCoinsSound, 1, 0, 0))
	}
	return true
}

// --- the coffer menu, on the furnace and on Yohnus ---

func (s *batch6aState) batch6aOpenCoffer(player *game.Player) {
	elite := s.batch6aEliteFree(player)
	depositLabel := "Deposit coins"
	if elite {
		depositLabel = "<str>Deposit coins</str>"
	}
	s.batch6aPrompt(player, fmt.Sprintf("Furnace coffer: %s coins", batch6aFormatCount(batch6aCofferOf(player))),
		depositLabel, plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			if elite {
				s.batch6aRefuseDeposit(p)
			} else {
				s.batch6aAskDeposit(p)
			}
		}),
		"Empty coffer", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			s.batch6aEmptyCoffer(p)
		}),
		"Cancel", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			batch6aCloseChatbox(p)
		}))
}

func (s *batch6aState) batch6aCofferOnFurnace(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		!s.batch6aIsShiloFurnace(event.Definition, event.ObjectID, event.Player) {
		return false
	}
	s.batch6aOpenCoffer(event.Player)
	return true
}

func (s *batch6aState) batch6aCofferOnYohnus(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || s.yohnusID < 0 || event.NpcID != s.yohnusID {
		return false
	}
	s.batch6aOpenCoffer(event.Player)
	return true
}

// batch6aAskDeposit prompts for a deposit amount bounded
// by the coffer's room.
func (s *batch6aState) batch6aAskDeposit(player *game.Player) {
	batch6aCloseChatbox(player)
	room := batch6aCofferMax - batch6aCofferOf(player)
	if room < batch6aFurnaceFee {
		// Ours (upstream's note): a full coffer's answer is
		// unrecorded; the menu shows it full.
		s.batch6aOpenCoffer(player)
		return
	}
	player.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: func(amount int) {
		s.batch6aDepositAndReopen(player, amount)
	}})
	if sender := batch6aSenderOf(player); sender != nil {
		sender.SendEnterAmountPrompt(fmt.Sprintf("How much do you wish to deposit? (20 - %s coins)",
			batch6aFormatCount(room)))
	}
}

// batch6aDepositAndReopen deposits (rounded down to whole
// uses by batch6aDeposit) and reopens the menu.
func (s *batch6aState) batch6aDepositAndReopen(player *game.Player, amount int) {
	if amount <= 0 {
		return
	}
	if s.batch6aDeposit(player, amount) {
		s.batch6aOpenCoffer(player)
	}
}

func (s *batch6aState) batch6aRefuseDeposit(player *game.Player) {
	batch6aCloseChatbox(player)
	player.SendMessage(batch6aEliteDepositText)
}

func (s *batch6aState) batch6aEmptyCoffer(player *game.Player) {
	batch6aCloseChatbox(player)
	coffer := batch6aCofferOf(player)
	if coffer <= 0 {
		player.SendMessage(batch6aAlreadyEmptyText)
		return
	}
	count := player.Inventory().GetAddableAmount(game.NewItem(batch6aCoinsID, coffer))
	if count <= 0 {
		player.SendMessage(batch6aNoSpaceText)
		return
	}
	batch6aSetCoffer(player, coffer-count)
	player.Inventory().AddItem(game.NewItem(batch6aCoinsID, count))
	player.SendMessage(fmt.Sprintf("You withdraw %s coins.", batch6aFormatCount(count)))
}

func batch6aCloseChatbox(player *game.Player) {
	if sender := batch6aSenderOf(player); sender != nil {
		sender.SendInterfaceRemoval()
	}
}

func (s *batch6aState) batch6aYohnusSays(player *game.Player, text string) {
	if manager := player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewNpcDialogue(0, s.yohnusID, text)))
	}
}

// ---------------------------------------------------------------------------
// NpcChatter (npcs/NpcChatter.plugin.js, no members flag)
// ---------------------------------------------------------------------------

const (
	batch6aChatterDataFile   = "npc-captured-chatter.json"
	batch6aDiscoverTicks     = 8
	batch6aKeptShare         = 0.5
	batch6aBusyRetryTicks    = 5
	batch6aChatterWarnPrefix = "[NpcChatter]"
)

// batch6aGapQuantiles are the quantiles the captured data
// stores gaps at, as fractions.
var batch6aGapQuantiles = []float64{0.05, 0.25, 0.5, 0.75, 0.95}

// batch6aSkipNpcs is the transcribed skipNpcs table of
// npcs/data/npc-chatter.json (grouping dropped): NPCs whose
// lines belong to a boss fight, minigame, cutscene, quest
// scene, event or another plugin.
var batch6aSkipNpcs = []string{
	"araxxor", "cerberus_spectre_magic", "cerberus_spectre_melee", "cerberus_spectre_ranged",
	"cowboss", "godwars_bandos_avatar", "huey_seer", "nex",
	"nex_spawning", "rt_ice_king", "vetion_single", "whisperer_soul_vulnerable",
	"elite_dark_mage_1", "elite_dark_mage_2", "fossil_crazy_archaeologist", "colosseum_master",
	"game_brew_red_parrot_helper", "gotr_cordelia_1op", "gotr_cordelia_2ops", "gotr_tamara_1op",
	"hallowed_floor3_owl_01", "hallowed_floor3_owl_02", "mm_lab_conveyor_chatter", "pest_voidknight_control1",
	"pest_voidknight_control2", "tempoross_instance_host_e", "tempoross_instance_host_e_victory", "tempoross_instance_host_n",
	"tempoross_instance_host_n_victory", "tempoross_instance_host_s", "tempoross_instance_host_s_victory", "tempoross_instance_host_w",
	"tempoross_instance_host_w_victory", "tempoross_lobby_announcer", "tempoross_lobby_host", "honest_jimmy",
	"darkm_auctioneer", "darkm_buyer_2", "darkm_buyer_3", "darkm_buyer_4",
	"darkm_buyer_5", "darkm_buyer_6", "deal_pete", "fourdiamonds_sword_bandit_1",
	"magic_hunter_wizard_dwarf", "royal_cutscene_prince_brand", "royal_cutscene_princess_astrid", "royal_fremennik_teen1",
	"royal_fremennik_teen2", "royal_fremennik_teen3", "royal_fremennik_teen5", "vmq3_temple_cultist_pedestal_vis",
	"tol_npc_builder04", "chantergnome", "poh_hangman_armour1", "poh_hangman_armour3",
	"poh_mimic", "poh_skillpet_agility", "poh_supreme_pet", "poh_zamorak_pet",
	"count_check", "gathering_event_entlings_npc_01", "gathering_event_entlings_npc_01_pruned", "gathering_event_woodcutting_leprechaun",
	"league6_imp_reading_2", "league6_imp_relic_carry_4", "postie_pete", "frisd_iznot_viking_shouter",
	"frisd_izso_viking_shouter", "sailing_charting_current_duck_moving", "sailing_charting_current_duck_stopped", "warguild_shanomi",
	"warguild_kamfreena", "dwarf_city_train_conductor4", "ghast_invis", "varlamore_wealthy_citizen_a",
	"varlamore_wealthy_citizen_c", "varlamore_wealthy_citizen_d", "varlamore_thieving_street_urchin_a", "varlamore_thieving_street_urchin_c",
	"varlamore_thieving_house_owner_1", "hosidius_drunken_farmer_boss_1", "hosidius_drunken_farmer_boss_2", "hosidius_drunken_farmer_1",
	"hosidius_drunken_farmer_2", "hosidius_drunken_farmer_3", "hosidius_drunken_farmer_4", "lovakengj_drunkard_boss",
	"hosidius_servery_diner_north_1", "hosidius_servery_diner_north_2", "hosidius_servery_diner_north_3", "hosidius_servery_diner_north_4",
	"hosidius_servery_diner_south_1", "hosidius_servery_diner_south_2", "hosidius_servery_diner_south_3", "hosidius_servery_diner_south_4",
	"eadgar_zoo_keeper_aviary", "dwarf_city_shop_bakery", "dwarf_city_shop_craft", "dwarf_city_shop_silver",
	"fairy_frog", "vm_patrol_route_workmen_1", "vm_patrol_route_wheelbarrow_empty", "dwarf_city_dwarf_sack_in_cart_full",
	"dwarf_city_dwarf_sack_in_cart_full2", "dwarf_city_dwarf_sack_in_cart_full3", "dwarf_city_old_dwarf1", "dwarf_city_old_dwarf2",
	"fai_varrock_guard02", "fai_varrock_guard02_f_variant02", "fai_varrock_guard_captain02", "battlefield_gnomeknight",
	"battlefield_gnome_troop", "battlefield_gnome_archer", "messenger_1", "misc_fisherman",
	"misc_gardener", "misc_lumberjack", "reldo_normal", "werewolf_trainer_stick",
	"hans",
}

// batch6aSkipLines is the transcribed skipLines table of
// npcs/data/npc-chatter.json (grouping dropped): patterns
// matched case-insensitively as substrings.
var batch6aSkipLines = []string{
	"what do you think you're doing",
	"get your hands off",
	"in me pocket",
	"out of my pockets",
	"thief",
	"steal",
	"stole",
	"guards",
	"somebody fix",
	"somebody refuel",
	"open november 4th",
	"begins with two new quests",
}

// batch6aChatterSound is a line's area sound ({ id, range }
// in the captured data).
type batch6aChatterSound struct {
	ID    int `json:"id"`
	Range int `json:"range"`
}

// batch6aGesture is one weighted animation/sound a line
// alternates between.
type batch6aGesture struct {
	Weight float64              `json:"weight"`
	Seq    *int                 `json:"seq"`
	Sound  *batch6aChatterSound `json:"sound"`
}

// batch6aChatterLine is one captured overhead line.
type batch6aChatterLine struct {
	Text     string               `json:"text"`
	Weight   float64              `json:"weight"`
	Seq      *int                 `json:"seq"`
	Sound    *batch6aChatterSound `json:"sound"`
	Gestures []batch6aGesture     `json:"gestures"`
}

// batch6aChatterEntry is one NPC's captured entry.
type batch6aChatterEntry struct {
	Name      string               `json:"name"`
	Family    string               `json:"family"`
	Lines     []batch6aChatterLine `json:"lines"`
	Gap       []float64            `json:"gap"`
	PhraseGap []float64            `json:"phraseGap"`
	Order     []string             `json:"order"`
	Phrases   [][]string           `json:"phrases"`
	Fighting  bool                 `json:"fighting"`
}

// batch6aChatterUnit is one weighted pick: a whole phrase
// or a single line.
type batch6aChatterUnit struct {
	weight float64
	phrase []*batch6aChatterLine
}

// batch6aChatter is one NPC's prepared chatter.
type batch6aChatter struct {
	lines       []*batch6aChatterLine
	units       []batch6aChatterUnit
	totalWeight float64
	gap         []float64
	phraseGap   []float64
	order       []*batch6aChatterLine
	fighting    bool
}

// batch6aChatterState is one scheduled NPC's place: its
// next line's tick, its cycle index, and the phrase it is
// in the middle of with the next fragment's place.
type batch6aChatterState struct {
	next   int64
	index  int
	phrase []*batch6aChatterLine
	at     int
}

// NpcChatterPlugin is the NpcChatter entry (F2P: no members
// flag upstream).
var NpcChatterPlugin = plugins.Plugin{
	Name:        "NpcChatter",
	Description: "NPCs say their ambient overhead lines (ducks, sheep, GE experts, town criers, Goblin Village soldiers) with live timing.",
	Register: func(api *plugins.Api) {
		batch6a.attach(api)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { batch6a.batch6aChatterStart() })
	},
}

var batch6aFamilySuffix = regexp.MustCompile(`_?\d+$`)

// batch6aFamilyOf is a gameval's family: its name without a
// trailing number.
func batch6aFamilyOf(name string) string {
	return batch6aFamilySuffix.ReplaceAllString(name, "")
}

func batch6aSkippedLine(text string) bool {
	lower := strings.ToLower(text)
	for _, pattern := range batch6aSkipLines {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}

// batch6aEntryFor prepares one NPC's chatter from its
// captured entry, or nil when nothing is left to say, or
// when skipLines took most of what it said (its captured
// gap is then the spacing of the lines removed).
func batch6aEntryFor(entry *batch6aChatterEntry) *batch6aChatter {
	var lines []*batch6aChatterLine
	for i := range entry.Lines {
		if !batch6aSkippedLine(entry.Lines[i].Text) {
			lines = append(lines, &entry.Lines[i])
		}
	}
	if len(lines) == 0 {
		return nil
	}
	weightOf := func(list []*batch6aChatterLine) float64 {
		sum := 0.0
		for _, line := range list {
			sum += line.Weight
		}
		return sum
	}
	all := make([]*batch6aChatterLine, len(entry.Lines))
	for i := range entry.Lines {
		all[i] = &entry.Lines[i]
	}
	if weightOf(lines) < batch6aKeptShare*weightOf(all) {
		return nil
	}
	byText := map[string]*batch6aChatterLine{}
	for _, line := range lines {
		byText[line.Text] = line
	}
	var order []*batch6aChatterLine
	if len(entry.Order) > 0 {
		order = make([]*batch6aChatterLine, 0, len(entry.Order))
		for _, text := range entry.Order {
			line, ok := byText[text]
			if !ok {
				order = nil
				break
			}
			order = append(order, line)
		}
	}
	// A phrase is said whole or not at all; its first
	// line's weight picks it.
	var phrases [][]*batch6aChatterLine
	for _, phrase := range entry.Phrases {
		whole := make([]*batch6aChatterLine, 0, len(phrase))
		for _, text := range phrase {
			line, ok := byText[text]
			if !ok {
				whole = nil
				break
			}
			whole = append(whole, line)
		}
		if whole != nil && len(whole) > 0 {
			phrases = append(phrases, whole)
		}
	}
	inPhrase := map[*batch6aChatterLine]bool{}
	for _, phrase := range phrases {
		for _, line := range phrase {
			inPhrase[line] = true
		}
	}
	var units []batch6aChatterUnit
	for _, phrase := range phrases {
		units = append(units, batch6aChatterUnit{weight: phrase[0].Weight, phrase: phrase})
	}
	for _, line := range lines {
		if !inPhrase[line] {
			units = append(units, batch6aChatterUnit{weight: line.Weight, phrase: []*batch6aChatterLine{line}})
		}
	}
	total := 0.0
	for _, unit := range units {
		total += unit.weight
	}
	phraseGap := entry.PhraseGap
	if phraseGap == nil {
		phraseGap = entry.Gap
	}
	return &batch6aChatter{
		lines: lines, units: units, totalWeight: total,
		gap: entry.Gap, phraseGap: phraseGap,
		order: order, fighting: entry.Fighting,
	}
}

// batch6aLoadChatter prepares every non-skipped entry,
// resolving gamevals through the cache. Entries whose
// gameval does not resolve are counted in chatterMissing.
func (s *batch6aState) batch6aLoadChatter(entries map[string]*batch6aChatterEntry) {
	s.chatterByID = map[int]*batch6aChatter{}
	s.chatterMissing = 0
	names := map[string]bool{}
	families := map[string]bool{}
	for _, name := range batch6aSkipNpcs {
		names[name] = true
		families[batch6aFamilyOf(name)] = true
	}
	for _, entry := range entries {
		if entry == nil || names[entry.Name] ||
			(entry.Family != "" && families[entry.Family]) {
			continue
		}
		id, ok := s.npcID(entry.Name)
		if !ok {
			s.chatterMissing++
			continue
		}
		if chatter := batch6aEntryFor(entry); chatter != nil {
			s.chatterByID[id] = chatter
		}
	}
}

func (s *batch6aState) batch6aReadChatterData() ([]byte, error) {
	if s.dataFn != nil {
		return s.dataFn()
	}
	root := s.dataRoot
	if root == "" {
		root = "."
	}
	return os.ReadFile(filepath.Join(root, "data", "definitions", batch6aChatterDataFile))
}

// batch6aChatterStart loads the captured data and submits
// the 1-tick chatter task (start upstream). A missing or
// unreadable document fails closed: nothing is scheduled.
func (s *batch6aState) batch6aChatterStart() {
	if s.chatterStarted {
		return
	}
	s.chatterStarted = true
	raw, err := s.batch6aReadChatterData()
	if err == nil {
		var document struct {
			Npcs map[string]*batch6aChatterEntry `json:"npcs"`
		}
		if err = json.Unmarshal(raw, &document); err == nil {
			s.batch6aLoadChatter(document.Npcs)
		}
	}
	s.chatterLoadErr = err
	if err != nil {
		fmt.Printf("%s %s not loaded, chatter silent: %v\n",
			batch6aChatterWarnPrefix, batch6aChatterDataFile, err)
		return
	}
	if s.chatterMissing > 0 {
		fmt.Printf("%s %d NPCs from %s are not in the cache\n",
			batch6aChatterWarnPrefix, s.chatterMissing, batch6aChatterDataFile)
	}
	if s.tasks != nil {
		if manager := s.tasks(); manager != nil {
			manager.Schedule(game.NewTask(1, func(cycle int64) bool {
				s.batch6aChatterTick(cycle)
				return false
			}))
		}
	}
}

// batch6aSampleGap draws a gap in ticks by interpolating
// between the stored quantiles.
func (s *batch6aState) batch6aSampleGap(gap []float64) int64 {
	if len(gap) == 0 {
		return 1
	}
	u := s.randFloat()
	var value float64
	switch {
	case u <= batch6aGapQuantiles[0] || len(gap) == 1:
		value = gap[0]
	case u >= batch6aGapQuantiles[len(batch6aGapQuantiles)-1]:
		value = gap[len(gap)-1]
	default:
		i := 1
		for i < len(batch6aGapQuantiles)-1 && u > batch6aGapQuantiles[i] {
			i++
		}
		if i >= len(gap) {
			value = gap[len(gap)-1]
			break
		}
		span := (u - batch6aGapQuantiles[i-1]) / (batch6aGapQuantiles[i] - batch6aGapQuantiles[i-1])
		value = gap[i-1] + span*(gap[i]-gap[i-1])
	}
	return max(1, int64(math.Round(value)))
}

// batch6aPickLine is the NPC's next line: the next fragment
// of its phrase, the next of its cycle, or a new pick.
func (s *batch6aState) batch6aPickLine(chatter *batch6aChatter, state *batch6aChatterState) *batch6aChatterLine {
	if state.phrase != nil {
		line := state.phrase[state.at]
		state.at++
		if state.at >= len(state.phrase) {
			state.phrase = nil
		}
		return line
	}
	if len(chatter.order) > 0 {
		line := chatter.order[state.index%len(chatter.order)]
		state.index++
		return line
	}
	roll := s.randFloat() * chatter.totalWeight
	unit := chatter.units[len(chatter.units)-1]
	for _, candidate := range chatter.units {
		roll -= candidate.weight
		if roll < 0 {
			unit = candidate
			break
		}
	}
	if len(unit.phrase) > 1 {
		state.phrase = unit.phrase
		state.at = 1
	}
	return unit.phrase[0]
}

// batch6aGestureFor is the animation and sound that go
// with a line: its own, or one of its alternating gestures.
func (s *batch6aState) batch6aGestureFor(line *batch6aChatterLine) batch6aGesture {
	if len(line.Gestures) == 0 {
		return batch6aGesture{Seq: line.Seq, Sound: line.Sound}
	}
	total := 0.0
	for _, gesture := range line.Gestures {
		total += gesture.Weight
	}
	roll := s.randFloat() * total
	for _, gesture := range line.Gestures {
		roll -= gesture.Weight
		if roll < 0 {
			return gesture
		}
	}
	return line.Gestures[len(line.Gestures)-1]
}

// batch6aDiscover schedules chatter NPCs among the active
// NPCs not yet scheduled; a new NPC's first line comes at a
// random point of one gap.
func (s *batch6aState) batch6aDiscover(now int64) {
	if s.activeNpcs == nil {
		return
	}
	for _, npc := range s.activeNpcs() {
		if npc == nil {
			continue
		}
		if _, scheduled := s.live[npc]; scheduled {
			continue
		}
		chatter := s.chatterByID[npc.ID]
		if chatter == nil {
			continue
		}
		index := 0
		if len(chatter.order) > 0 {
			index = int(s.randFloat() * float64(len(chatter.order)))
		}
		s.live[npc] = &batch6aChatterState{
			next:  now + int64(s.randFloat()*float64(s.batch6aSampleGap(chatter.gap))) + 1,
			index: index,
		}
	}
}

func batch6aIsPlayerMobile(mobile *game.Mobile) bool {
	return mobile != nil && mobile.IsPlayer()
}

func batch6aIsNpcMobile(mobile *game.Mobile) bool {
	return mobile != nil && mobile.AsNPC() != nil
}

// batch6aNpcBusy reports whether the NPC is talking to or
// fighting a player, or dying.
func batch6aNpcBusy(npc *game.NPC) bool {
	if npc.Dying {
		return true
	}
	if batch6aIsPlayerMobile(npc.GetInteractingMobile()) {
		return true
	}
	combat := npc.GetCombat()
	return combat != nil &&
		(batch6aIsPlayerMobile(combat.Target()) || batch6aIsPlayerMobile(combat.Attacker()))
}

func batch6aFightingNpc(npc *game.NPC) bool {
	combat := npc.GetCombat()
	return combat != nil &&
		(batch6aIsNpcMobile(combat.Target()) || batch6aIsNpcMobile(combat.Attacker()))
}

func (s *batch6aState) batch6aSay(npc *game.NPC, line *batch6aChatterLine) {
	npc.ForceChat(line.Text)
	gesture := s.batch6aGestureFor(line)
	if gesture.Seq != nil {
		npc.PerformAnimation(*gesture.Seq, 0)
	}
	if gesture.Sound != nil {
		at := npc.Location()
		opts := game.PlayAreaSoundOptions{
			SoundID: gesture.Sound.ID, X: at.X, Y: at.Y, Level: at.Z,
			Radius: gesture.Sound.Range, Source: npc,
		}
		if s.areaSoundFn != nil {
			s.areaSoundFn(opts)
		} else {
			game.PlayAreaSound(opts)
		}
	}
}

// batch6aChatterTick is one tick of the chatter task.
func (s *batch6aState) batch6aChatterTick(now int64) {
	if now >= s.nextDiscover {
		s.nextDiscover = now + batch6aDiscoverTicks
		s.batch6aDiscover(now)
	}
	for npc, state := range s.live {
		chatter := s.chatterByID[npc.ID]
		if chatter == nil || !npc.IsRegistered() ||
			s.locationActive == nil || !s.locationActive(npc.Location()) {
			delete(s.live, npc)
			continue
		}
		if now < state.next {
			continue
		}
		if batch6aNpcBusy(npc) || (chatter.fighting && !batch6aFightingNpc(npc)) {
			state.next = now + batch6aBusyRetryTicks
			continue
		}
		s.batch6aSay(npc, s.batch6aPickLine(chatter, state))
		gap := chatter.gap
		if state.phrase != nil {
			gap = chatter.phraseGap
		}
		state.next = now + s.batch6aSampleGap(gap)
	}
}
