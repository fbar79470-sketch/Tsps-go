// Phase 140 upstream delta batch 2 (worker C): six small
// upstream plugins, behaviour transcribed from
// tsps-main/server/plugins (ids from the upstream generated
// identifier classes / cache gamevals; no verbatim imports):
//
//   - npcs/ShadowSpiders (members): first swing of each
//     engagement drains half the player's Prayer, rounded
//     up, never the last point; spectral spirit shield
//     halves it.
//   - npcs/Amrod (members): crystal seeds exchanged for
//     crystal shards through the creation menu + confirm
//     prompt (Trade option and the transcript action step).
//   - world/CommemorativePlaques (not members): Clan Cup
//     Trophy / Crack the Clue III noticeboard open the
//     cba_plaque winners list; Close button closes it.
//   - items/CrystalSaw (members): Check, +3 Construction
//     level boost from the inventory, 28 charges (56 with
//     medium Western diary), reverts to seed on the last.
//   - npcs/CandleSeller (members): 1,000-coin lit candle
//     through the Talk-to transcript, conversation varbit
//     and learnt variant.
//   - npcs/Alpaca (members): Shear with shears for wool,
//     sheared form regrows after 50 ticks.
//
// Seam census (Go, HEAD a52993e) and named gaps:
//
//   - ShadowSpiders: RegisterNpcCombatMethodProvider and
//     the melee method exist. applyPrayerDrainModifiers has
//     no Go seam (the cerberus precedent), so its only
//     upstream modifier — the spectral spirit shield
//     halving, coin-flip at 1 — is applied here directly.
//   - Amrod: creation menu, multi-chatbox prompt, double
//     item statement and the npc-dialogue:action event all
//     exist. The shard picture id (prif_crystal_shard_25)
//     resolves through SetDefinitionsBatch2C; unresolved it
//     falls back to the crystal shard item id.
//   - CommemorativePlaques / Alpaca / CandleSeller varbit:
//     cache ids (plaque locs, cba_plaque interface/title/
//     close components, alpaca + sheared NPC ids,
//     human_shearing seq, busy and
//     swamp_candle_guy_conversation varbits) resolve
//     through SetDefinitionsBatch2C, which the coordinator
//     must call from pluginwiring before hub load (the
//     SetDefinitionsC precedent). Unresolved entries fail
//     closed: plaque Read falls through, alpaca Shear
//     falls through, the candle varbit is not sent. The
//     plaque Close button is registered at Register time
//     with the then-resolved component id, so definitions
//     must be installed before hub load for it to bind.
//   - CrystalSaw: Check, persistAttribute and
//     diary:is-complete (answered by achievementdiaries)
//     exist; crystal-saw:made is already emitted by the
//     Eyes of Glouphrie port. Construction does not yet
//     emit construction:level-boost /
//     construction:level-boost-used in Go, so the boost
//     handlers are inert until it does; they accept the
//     upstream payload shape ({player, buildable, boost})
//     as a struct, a map, or any struct with Player/Boost
//     fields, and raise Boost in place.
//   - Alpaca emits alpaca:sheared {player}; CandleSeller
//     emits league:complete-task. No Go listener for the
//     former yet (fail-closed, as upstream's league task).
package upstreamdelta

import (
	"fmt"
	"math/rand/v2"
	"reflect"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (batch2c-prefixed to avoid collisions) ---

type batch2cState struct {
	api    *plugins.Api
	emit   func(name string, payload any)
	prompt func(player *game.Player, title string, pairs ...any) bool
	tasks  func() *game.TaskManager
	defs   *cache.CacheDefinitions

	// Cache-resolved ids; -1 = unresolved (fail closed).
	plaqueLocIDs   map[int]int // loc id -> index into batch2cPlaques
	plaqueIface    int
	plaqueTitle    int
	plaqueClose    int
	alpacaSheared  map[int]int // woolly npc id -> sheared npc id
	shearSeq       int
	busyVarbit     int
	candleVarbit   int
	shardPictureID int

	engaged       map[*game.Mobile]*game.Mobile // shadow spider -> drained target
	shorn         map[*game.NPC]bool
	scheduleDelay func(delay int, fn func()) // test seam; nil = task manager
	randFloat     func() float64             // test seam; nil = rand/v2
}

func newBatch2cState() *batch2cState {
	return &batch2cState{
		plaqueLocIDs:   map[int]int{},
		plaqueIface:    -1,
		plaqueTitle:    -1,
		plaqueClose:    -1,
		alpacaSheared:  map[int]int{},
		shearSeq:       -1,
		busyVarbit:     -1,
		candleVarbit:   -1,
		shardPictureID: -1,
		engaged:        map[*game.Mobile]*game.Mobile{},
		shorn:          map[*game.NPC]bool{},
	}
}

var batch2c = newBatch2cState()

func (s *batch2cState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.prompt = api.SendMultiChatboxPrompt
	s.tasks = api.GetTaskManager
}

func (s *batch2cState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *batch2cState) schedule(delay int, fn func()) {
	if s.scheduleDelay != nil {
		s.scheduleDelay(delay, fn)
		return
	}
	if s.tasks != nil {
		if manager := s.tasks(); manager != nil {
			manager.Schedule(game.NewTask(delay, func(int64) bool {
				fn()
				return true
			}))
		}
	}
}

func (s *batch2cState) float() float64 {
	if s.randFloat != nil {
		return s.randFloat()
	}
	return rand.Float64()
}

// SetDefinitionsBatch2C installs the cache definitions and
// resolves every gameval this file needs. The coordinator
// wiring must call it before hub load (the SetDefinitionsC
// precedent); entries that do not resolve stay inert.
func SetDefinitionsBatch2C(defs *cache.CacheDefinitions) {
	batch2c.defs = defs
	batch2c.resolveIDs()
}

func (s *batch2cState) resolveIDs() {
	s.plaqueLocIDs = map[int]int{}
	s.alpacaSheared = map[int]int{}
	s.plaqueIface, s.plaqueTitle, s.plaqueClose = -1, -1, -1
	s.shearSeq, s.busyVarbit, s.candleVarbit, s.shardPictureID = -1, -1, -1, -1
	if s.defs == nil {
		return
	}
	for i, plaque := range batch2cPlaques {
		if id, ok, err := s.defs.GetLocId(plaque.loc); err == nil && ok {
			s.plaqueLocIDs[id] = i
		}
	}
	if id, ok, err := s.defs.GetInterfaceId("cba_plaque"); err == nil && ok {
		s.plaqueIface = id
	}
	if id, ok, err := s.defs.GetComponentId("cba_plaque:title"); err == nil && ok {
		s.plaqueTitle = id
	}
	if id, ok, err := s.defs.GetComponentId("cba_plaque:com_6"); err == nil && ok {
		s.plaqueClose = id
	}
	for _, pair := range [][2]string{
		{"varlamore_alpaca_1", "varlamore_alpaca_sheared_1"},
		{"varlamore_alpaca_2", "varlamore_alpaca_sheared_2"},
	} {
		woolly, okW, errW := s.defs.GetNpcId(pair[0])
		sheared, okS, errS := s.defs.GetNpcId(pair[1])
		if errW == nil && okW && errS == nil && okS {
			s.alpacaSheared[woolly] = sheared
		}
	}
	if id, ok, err := s.defs.GetSeqId("human_shearing"); err == nil && ok {
		s.shearSeq = id
	}
	if id, ok, err := s.defs.GetVarbitId("busy"); err == nil && ok {
		s.busyVarbit = id
	}
	if id, ok, err := s.defs.GetVarbitId("swamp_candle_guy_conversation"); err == nil && ok {
		s.candleVarbit = id
	}
	if id, ok, err := s.defs.GetObjId("prif_crystal_shard_25"); err == nil && ok {
		s.shardPictureID = id
	}
}

// Transcribed ids (upstream ItemIdentifiers/NpcIdentifiers,
// cache-derived).
const (
	batch2cCoinsID       = 995  // COINS
	batch2cLitCandleID   = 33   // LIT_CANDLE
	batch2cShearsID      = 1735 // SHEARS
	batch2cWoolID        = 1737 // WOOL
	batch2cCrystalSawID  = 9625 // CRYSTAL_SAW
	batch2cCrystalSeedID = 9626 // CRYSTAL_SAW_SEED
	batch2cShardID       = 23962

	batch2cShadowSpiderID = 3016 // SHADOW_SPIDER
	batch2cCandleSellerID = 1896 // CANDLE_SELLER
)

// batch2cAttrInt coerces a saved attribute with upstream's
// Number.isInteger rule (int, or integral float).
func batch2cAttrInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// ShadowSpiders (npcs/ShadowSpiders.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch2cDrainMessage = "The spider drains your prayer..."
	batch2cDrainSound   = 2672 // synth prayer_drain
)

// batch2cSpectralShields halve prayer drain (the only
// applyPrayerDrainModifiers modifier upstream; that hook
// has no Go seam, the cerberus precedent).
var batch2cSpectralShields = map[int]bool{12821: true, 12822: true, 15333: true}

// batch2cPrayerDrain is half the current prayer, rounded
// up, but never the last point.
func batch2cPrayerDrain(prayer int) int {
	if prayer <= 1 {
		return 0
	}
	return min((prayer+1)/2, prayer-1)
}

func (s *batch2cState) batch2cDrainModified(player *game.Player, amount int) int {
	if amount <= 0 || player == nil || player.Equipment() == nil {
		return amount
	}
	shield := player.Equipment().ItemAt(game.ShieldSlot)
	if !shield.IsValid() || !batch2cSpectralShields[shield.ID()] {
		return amount
	}
	if amount == 1 {
		if s.float() < 0.5 {
			return 1
		}
		return 0
	}
	return amount / 2
}

// batch2cDrainOnEngage drains the target on the spider's
// first swing of an engagement (once per engagement).
func (s *batch2cState) batch2cDrainOnEngage(attacker, target *game.Mobile) {
	if attacker == nil || target == nil || s.engaged[attacker] == target {
		return
	}
	s.engaged[attacker] = target
	player := target.AsPlayer()
	if player == nil || player.Skills() == nil {
		return
	}
	base := batch2cPrayerDrain(player.Skills().CurrentLevel(game.SkillPrayer))
	drain := 0
	if base > 0 {
		drain = s.batch2cDrainModified(player, base)
	}
	if drain <= 0 {
		return
	}
	player.Skills().DecreaseCurrentLevel(game.SkillPrayer, drain, 1)
	player.SendMessage(batch2cDrainMessage)
	game.SendSound(player, game.NewSound(batch2cDrainSound, 1, 0, 0))
}

// batch2cShadowMethod is the shadow spider's melee method:
// the shared melee swing, plus the engagement drain.
type batch2cShadowMethod struct {
	game.BaseCombatMethod
	state *batch2cState
}

func (m *batch2cShadowMethod) Type() game.CombatType { return game.CombatTypeMelee }

func (m *batch2cShadowMethod) Start(attacker, target *game.Mobile) {
	game.MeleeMethod.Start(attacker, target)
	m.state.batch2cDrainOnEngage(attacker, target)
}

func (m *batch2cShadowMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	return []*game.PendingHit{game.NewPendingHit(attacker, target, m, 0)}
}

// OnCombatEnded ends the engagement: the next fight drains
// again.
func (m *batch2cShadowMethod) OnCombatEnded(fighter *game.Mobile) {
	delete(m.state.engaged, fighter)
}

// ShadowSpidersPlugin is npcs/ShadowSpiders (members).
var ShadowSpidersPlugin = plugins.Plugin{
	Name:        "ShadowSpiders",
	Description: "Shadow spiders drain half the player's Prayer (rounded up, never the last point) with their first attack of a fight, halved by a spectral spirit shield.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2c.attach(api)
		api.RegisterNpcCombatMethodProvider(
			[]int{batch2cShadowSpiderID},
			func(npc *game.NPC) any { return &batch2cShadowMethod{state: batch2c} })
	},
}

// ---------------------------------------------------------------------------
// Amrod (npcs/Amrod.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch2cAmrodName       = "Amrod"
	batch2cAmrodActionText = "Chatbox trade interface opens for crystal seed exchanging."
	batch2cAmrodMenuTitle  = "How many do you wish to trade?"
)

type batch2cSeed struct {
	id     int
	name   string
	shards int
}

var batch2cSeeds = []batch2cSeed{
	{id: 23953, name: "Crystal tool seed", shards: 100},
	{id: 4207, name: "Crystal weapon seed", shards: 10},
	{id: 23956, name: "Crystal armour seed", shards: 250},
	{id: 23959, name: "Enhanced crystal teleport seed", shards: 150},
	{id: 25859, name: "Enhanced crystal weapon seed", shards: 1500},
}

func (s *batch2cState) batch2cAmrodExchange(player *game.Player, seed batch2cSeed, count int) {
	if player == nil || player.Inventory() == nil {
		return
	}
	inventory := player.Inventory()
	if count < 1 || inventory.GetAmount(seed.id) < count {
		return
	}
	total := count * seed.shards
	// Abort if the inventory changed while the confirmation
	// was open or the shard stack is full (upstream's plan).
	plan := game.NewInventory(player)
	plan.SetItems(inventory.Items())
	plan.Deleted(seed.id, count, false)
	if plan.GetAddableAmount(game.NewItem(batch2cShardID, total)) < total {
		return
	}
	inventory.DeleteNumber(seed.id, count)
	inventory.Adds(batch2cShardID, total)
	noun := seed.name
	if count != 1 {
		noun += "s"
	}
	picture := s.shardPictureID
	if picture < 0 {
		picture = batch2cShardID
	}
	text := fmt.Sprintf("You trade in your %s for<br>%d crystal shards.", noun, total)
	if manager := player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewDoubleItemStatementDialogue(0, seed.id, picture, text)))
	}
}

func (s *batch2cState) batch2cAmrodSelect(player *game.Player, seed batch2cSeed, requested int) {
	if player == nil || player.Inventory() == nil || s.prompt == nil {
		return
	}
	count := min(max(1, requested), player.Inventory().GetAmount(seed.id))
	// Selecting a seed that is not held closes the menu
	// without a transaction.
	if count <= 0 {
		return
	}
	s.prompt(player,
		fmt.Sprintf("Trade %d x %s for %d crystal shards?", count, seed.name, count*seed.shards),
		"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
			s.batch2cAmrodExchange(player, seed, count)
		}),
		"No.", plugins.PromptCallback(func(*game.Player, int, string) {}))
}

func (s *batch2cState) batch2cAmrodOpenMenu(player *game.Player) {
	if player == nil || player.Inventory() == nil || player.Session == nil {
		return
	}
	items := make([]int, len(batch2cSeeds))
	labels := make([]string, len(batch2cSeeds))
	held := 0
	for i, seed := range batch2cSeeds {
		items[i] = seed.id
		labels[i] = seed.name
		held += player.Inventory().GetAmount(seed.id)
	}
	maxAmount := max(1, held)
	menu := game.NewCreationMenu(batch2cAmrodMenuTitle, items,
		func(itemID, amount int) {
			for _, seed := range batch2cSeeds {
				if seed.id == itemID {
					s.batch2cAmrodSelect(player, seed, amount)
					return
				}
			}
		}, game.CreationMenuOptions{
			Labels: labels, MaxAmount: &maxAmount, LastAmount: &maxAmount, Mode: 4,
		})
	sender, ok := player.Session.(game.CreationMenuSender)
	if !ok {
		return
	}
	lastItem, hasLastItem := player.CreationMenuLastItem()
	sender.SendCreationMenu(menu, player.ItemName, lastItem, hasLastItem)
}

func (s *batch2cState) batch2cAmrodTrade(e *plugins.NpcInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	s.batch2cAmrodOpenMenu(e.Player)
	return true
}

// batch2cAmrodDialogueAction opens the menu a tick after
// the transcript's trade step, once the conversation has
// closed.
func (s *batch2cState) batch2cAmrodDialogueAction(payload any) {
	e, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || e == nil || e.Handled || e.Text != batch2cAmrodActionText ||
		e.DefinitionName != batch2cAmrodName {
		return
	}
	e.Handled = true
	e.End = true
	player := e.Player
	s.schedule(1, func() {
		if player != nil && player.IsRegistered() &&
			(player.GetDialogueManager() == nil || !player.GetDialogueManager().IsActive()) {
			s.batch2cAmrodOpenMenu(player)
		}
	})
}

// AmrodPlugin is npcs/Amrod (members).
var AmrodPlugin = plugins.Plugin{
	Name:        "Amrod",
	Description: "Amrod exchanges unnoted crystal seeds for crystal shards in Prifddinas.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2c.attach(api)
		api.OnNpcInteraction(batch2cAmrodName, map[string]plugins.NpcInteractionHandler{
			"Trade": batch2c.batch2cAmrodTrade,
		})
		api.OnCustomEvent("npc-dialogue:action", batch2c.batch2cAmrodDialogueAction)
	},
}

// ---------------------------------------------------------------------------
// CommemorativePlaques (world/CommemorativePlaques.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch2cPlaqueModalScript = 2524 // toplevel_mainmodal_open
	batch2cPlaqueTextScript  = 498  // killdeathratio_init
)

type batch2cPlaque struct {
	loc   string
	name  string
	title string
	left  string
	right string
}

// batch2cPlaques transcribes the two plaques' live text
// (names left, what they won right).
var batch2cPlaques = []batch2cPlaque{
	{
		loc:   "cba_trophy_2013",
		name:  "Clan Cup Trophy",
		title: "Old School Clan Cup Winners",
		left: "Ancient Fury:<br><br><br><br><br><br>Fatality:<br><br><br><br>Hexis:<br><br><br><br>Stud Unit:<br><br><br><br>" +
			"Final Ownage Elite<br><br><br>Damage Incorperated<br><br><br>Mayhem Makers<br><br><br><br>",
		right: "<br>P2P All-Out Champions 2014<br>P2P 30 v 30 Champions 2014<br>P2P 20 v 20 Champions 2014<br>P2P 10 v 10 Champions 2014<br><br><br>" +
			"F2P Pure Champions 2014<br>P2P Pure Champions 2014<br><br><br>" +
			"Skilling Cup Champions 2014<br>Skilling Cup Champions 2015<br><br><br>" +
			"PvM Cup Champions 2014<br>PvM Cup Champions 2015<br><br><br>" +
			"Pure Cup Champions 2015<br><br><br>" +
			"F2P All-Out Champions 2013<br><br><br>" +
			"P2P Pure Champions 2013<br>F2P Pure Champions 2013<br><br><br>",
	},
	{
		loc:   "crackclue_2022_noticeboard",
		name:  "Noticeboard",
		title: "Crack the Clue III",
		left:  "Player who first solved the event:<br><br><br><br><br>Players who contributed to earlier steps:",
		right: "<br><br>Spider1357<br><br><br><br><br>wendyes<br><br>dddvlot<br><br>Spider1357<br><br>Detael<br><br>K1SSIN<br><br>" +
			"Juoppokeke<br><br>Xaigg<br><br>1FrostySOB<br><br>GODSLIFE<br><br>Winterpropht<br><br>rururupert<br><br>" +
			"Mistereman22<br><br>Ily Btw<br><br>Belt<br><br>Agent Yolo<br><br>Kexsa<br><br>Fleur de Lis<br><br>lowli fe<br><br>" +
			"MusaUkko<br><br>And a huge shout out to the Crack the Clue discord.<br><br><br><br>",
	},
}

// batch2cOpenPlaque opens plaque in live's packet order:
// mainmodal script, the modal, the title, the two columns.
func (s *batch2cState) batch2cOpenPlaque(player *game.Player, plaque batch2cPlaque) {
	if player == nil || player.Session == nil || s.plaqueIface < 0 || s.plaqueTitle < 0 {
		return
	}
	session := player.Session
	if sender, ok := session.(interface {
		SendClientScript(int, ...game.ClientScriptArg)
	}); ok {
		sender.SendClientScript(batch2cPlaqueModalScript,
			game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	}
	if sender, ok := session.(interface{ SendInterface(int) }); ok {
		sender.SendInterface(s.plaqueIface)
	}
	if sender, ok := session.(interface{ SendString(string, int) }); ok {
		sender.SendString(plaque.title, s.plaqueTitle)
	}
	if sender, ok := session.(interface {
		SendClientScript(int, ...game.ClientScriptArg)
	}); ok {
		sender.SendClientScript(batch2cPlaqueTextScript,
			game.ClientScriptString(plaque.left), game.ClientScriptString(plaque.right))
	}
}

// batch2cReadPlaque: "Noticeboard" is many locs' name, so
// only a plaque's own loc id opens one.
func (s *batch2cState) batch2cReadPlaque(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	index, ok := s.plaqueLocIDs[e.ObjectID]
	if !ok || s.plaqueIface < 0 {
		return false
	}
	s.batch2cOpenPlaque(e.Player, batch2cPlaques[index])
	return true
}

func batch2cClosePlaque(e *plugins.InterfaceActionClickEvent) bool {
	if e == nil || e.Player == nil || e.Player.Session == nil {
		return false
	}
	if sender, ok := e.Player.Session.(interface{ SendInterfaceRemoval() }); ok {
		sender.SendInterfaceRemoval()
	}
	return true
}

// CommemorativePlaquesPlugin is
// world/CommemorativePlaques (members: false upstream).
var CommemorativePlaquesPlugin = plugins.Plugin{
	Name:        "CommemorativePlaques",
	Description: "Reading the Clan Cup Trophy on the Giants' Plateau or the Crack the Clue III noticeboard in Falador opens the cba_plaque winners list with live's text.",
	Register: func(api *plugins.Api) {
		batch2c.attach(api)
		for _, plaque := range batch2cPlaques {
			api.OnObjectInteractionNamed(plaque.name,
				map[string]plugins.ObjectInteractionHandler{
					"Read": batch2c.batch2cReadPlaque,
				})
		}
		if batch2c.plaqueClose >= 0 {
			api.OnInterfaceActionButton([]int{batch2c.plaqueClose}, batch2cClosePlaque)
		}
	},
}

// ---------------------------------------------------------------------------
// CrystalSaw (items/CrystalSaw.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch2cSawChargesAttr = "crystal-saw:charges-used"
	batch2cSawBaseCharges = 28
	batch2cSawDiaryCharge = 56
	batch2cSawLevelBoost  = 3
)

// batch2cDiaryCompleteRequest is the "diary:is-complete"
// query; the achievementdiaries answerer fills Complete.
type batch2cDiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

func (s *batch2cState) batch2cSawMaxCharges(player *game.Player) int {
	request := &batch2cDiaryCompleteRequest{Player: player, Diary: "western", Tier: "medium"}
	s.emitEvent("diary:is-complete", request)
	if request.Complete {
		return batch2cSawDiaryCharge
	}
	return batch2cSawBaseCharges
}

func (s *batch2cState) batch2cSawChargesLeft(player *game.Player) int {
	used := 0
	if n, ok := batch2cAttrInt(player.GetAttribute(batch2cSawChargesAttr)); ok && n > 0 {
		used = n
	}
	return max(0, s.batch2cSawMaxCharges(player)-used)
}

func batch2cCarriesSaw(player *game.Player) bool {
	return player != nil && player.Inventory() != nil &&
		player.Inventory().Contains(batch2cCrystalSawID)
}

func (s *batch2cState) batch2cSawCheck(e *plugins.PluginItemActionEvent) bool {
	if e == nil || e.Player == nil || e.ItemID != batch2cCrystalSawID {
		return false
	}
	e.Player.SendMessage(fmt.Sprintf("Your saw has %d charges left.",
		s.batch2cSawChargesLeft(e.Player)))
	return true
}

// ConstructionLevelBoostEvent is the
// "construction:level-boost" payload ({player, buildable,
// boost} upstream): raise Boost to grant the boost.
type ConstructionLevelBoostEvent struct {
	Player    *game.Player
	Buildable any
	Boost     int
}

// ConstructionLevelBoostUsedEvent is the
// "construction:level-boost-used" payload ({player,
// buildable} upstream).
type ConstructionLevelBoostUsedEvent struct {
	Player    *game.Player
	Buildable any
}

// batch2cBoostPlayer reads the player (and current boost)
// off a level-boost payload in any of its shapes, and
// returns a setter that raises the boost in place.
func batch2cBoostPlayer(payload any) (*game.Player, int, func(int)) {
	switch p := payload.(type) {
	case *ConstructionLevelBoostEvent:
		if p == nil {
			return nil, 0, nil
		}
		return p.Player, p.Boost, func(boost int) { p.Boost = boost }
	case map[string]any:
		player, _ := p["player"].(*game.Player)
		boost, _ := batch2cAttrInt(p["boost"])
		return player, boost, func(b int) { p["boost"] = b }
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer && !value.IsNil() &&
		value.Elem().Kind() == reflect.Struct {
		elem := value.Elem()
		playerField := elem.FieldByName("Player")
		boostField := elem.FieldByName("Boost")
		if playerField.IsValid() && boostField.IsValid() &&
			boostField.Kind() == reflect.Int && boostField.CanSet() {
			player, _ := playerField.Interface().(*game.Player)
			return player, int(boostField.Int()),
				func(b int) { boostField.SetInt(int64(b)) }
		}
	}
	return nil, 0, nil
}

func batch2cPayloadPlayer(payload any) *game.Player {
	switch p := payload.(type) {
	case *ConstructionLevelBoostUsedEvent:
		if p != nil {
			return p.Player
		}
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

// batch2cSawLevelBoost answers "construction:level-boost":
// +3 while the saw is carried with a charge left.
func (s *batch2cState) batch2cSawLevelBoost(payload any) {
	player, boost, setBoost := batch2cBoostPlayer(payload)
	if player == nil || setBoost == nil ||
		!batch2cCarriesSaw(player) || s.batch2cSawChargesLeft(player) < 1 {
		return
	}
	setBoost(max(boost, batch2cSawLevelBoost))
}

// batch2cSawRevertToSeed: the seed takes the saw's slot.
func batch2cSawRevertToSeed(player *game.Player) {
	inventory := player.Inventory()
	slot := inventory.GetSlotForItemID(batch2cCrystalSawID)
	if slot < 0 {
		return
	}
	player.SetAttribute(batch2cSawChargesAttr, 0)
	inventory.SetItem(slot, game.NewItem(batch2cCrystalSeedID, 1))
	inventory.RefreshItems()
	// Upstream's line is uncaptured (its own "Ours").
	player.SendMessage("Your crystal saw has run out of charges and reverts to a seed.")
}

// batch2cSawBoostUsed answers
// "construction:level-boost-used": spend a charge, revert
// to the seed on the last.
func (s *batch2cState) batch2cSawBoostUsed(payload any) {
	player := batch2cPayloadPlayer(payload)
	if player == nil || !batch2cCarriesSaw(player) ||
		s.batch2cSawChargesLeft(player) < 1 {
		return
	}
	used := 0
	if n, ok := batch2cAttrInt(player.GetAttribute(batch2cSawChargesAttr)); ok && n > 0 {
		used = n
	}
	player.SetAttribute(batch2cSawChargesAttr, used+1)
	if s.batch2cSawChargesLeft(player) < 1 {
		batch2cSawRevertToSeed(player)
	}
}

// batch2cSawMade answers "crystal-saw:made": a seed sung
// into a saw starts with every charge.
func batch2cSawMade(payload any) {
	if player := batch2cPayloadPlayer(payload); player != nil {
		player.SetAttribute(batch2cSawChargesAttr, 0)
	}
}

// CrystalSawPlugin is items/CrystalSaw (members).
var CrystalSawPlugin = plugins.Plugin{
	Name:        "CrystalSaw",
	Description: "Crystal saw: an invisible +3 Construction boost from the inventory for saw-and-hammer furniture, 28 charges (56 with the medium Western Provinces Diary), Check.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2c.attach(api)
		api.PersistAttribute(batch2cSawChargesAttr, 0)
		api.OnItemActionNamed("Crystal saw",
			map[string]plugins.ItemActionHandler{"Check": batch2c.batch2cSawCheck}, nil)
		api.OnCustomEvent("construction:level-boost", batch2c.batch2cSawLevelBoost)
		api.OnCustomEvent("construction:level-boost-used", batch2c.batch2cSawBoostUsed)
		api.OnCustomEvent("crystal-saw:made", batch2cSawMade)
	},
}

// ---------------------------------------------------------------------------
// CandleSeller (npcs/CandleSeller.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch2cCandleNoCoinsText  = "If the player does not have 1000 coins:"
	batch2cCandleHasCoinsText = "If the player has at least 1000 coins:"
	batch2cCandleLearntVar    = "after-learning-about-lanterns-from-the-candle-seller"
	batch2cCandleConvAttr     = "candle-seller:conversation"
	batch2cCandlePrice        = 1000
)

// One option of each menu that sets the conversation
// varbit: after the naked-flame warning, and after "One
// thousand gold?!".
var batch2cCandleMenuOptions = map[string]bool{
	"What's so dangerous about a naked flame?": true,
	"No way.": true,
}

func batch2cCoinsOf(player *game.Player) int {
	if player == nil || player.Inventory() == nil {
		return 0
	}
	return player.Inventory().GetAmount(batch2cCoinsID)
}

func batch2cCandleCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e == nil || e.NpcID != batch2cCandleSellerID {
		return nil
	}
	coins := batch2cCoinsOf(e.Player)
	switch e.Text {
	case batch2cCandleNoCoinsText:
		answer := coins < batch2cCandlePrice
		return &answer
	case batch2cCandleHasCoinsText:
		answer := coins >= batch2cCandlePrice
		return &answer
	}
	return nil
}

// batch2cSellCandle runs on the "has at least 1000 coins"
// branch being taken (the transcript has no hand-over
// step).
func (s *batch2cState) batch2cSellCandle(payload any) {
	e, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || e == nil || e.NPCID != batch2cCandleSellerID ||
		e.Text != batch2cCandleHasCoinsText || e.Player == nil ||
		e.Player.Inventory() == nil {
		return
	}
	inventory := e.Player.Inventory()
	coins := batch2cCoinsOf(e.Player)
	if coins < batch2cCandlePrice {
		return
	}
	// No source covers a full backpack: spending the whole
	// stack frees its slot; otherwise nothing is charged.
	if inventory.GetFreeSlots() == 0 && coins > batch2cCandlePrice {
		inventory.Full()
		return
	}
	inventory.DeleteNumber(batch2cCoinsID, batch2cCandlePrice)
	inventory.Adds(batch2cLitCandleID, 1)
	s.emitEvent("league:complete-task",
		map[string]any{"player": e.Player, "id": "buy-a-candle-in-lumbridge"})
}

func (s *batch2cState) batch2cSendCandleConversation(player *game.Player) {
	if player == nil || s.candleVarbit < 0 {
		return
	}
	value := 0
	if player.GetAttribute(batch2cCandleConvAttr) == true {
		value = 1
	}
	game.SendVarbit(player, s.candleVarbit, value)
}

func (s *batch2cState) batch2cCandleMenu(payload any) {
	notice, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || notice == nil || notice.NPCID != batch2cCandleSellerID ||
		notice.Player == nil {
		return
	}
	for _, option := range notice.Options {
		if batch2cCandleMenuOptions[option.Text] {
			if notice.Player.GetAttribute(batch2cCandleConvAttr) != true {
				notice.Player.SetAttribute(batch2cCandleConvAttr, true)
				s.batch2cSendCandleConversation(notice.Player)
			}
			return
		}
	}
}

func batch2cCandleVariant(e *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if e == nil || e.NpcID != batch2cCandleSellerID || e.Player == nil ||
		e.Player.GetAttribute(batch2cCandleConvAttr) != true {
		return nil
	}
	return plugins.DialogueVariant(batch2cCandleLearntVar)
}

// CandleSellerPlugin is npcs/CandleSeller (members).
var CandleSellerPlugin = plugins.Plugin{
	Name:        "CandleSeller",
	Description: "The Candle seller by the Lumbridge Swamp Caves sells a lit candle for 1,000 coins through his Talk-to dialogue.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2c.attach(api)
		api.PersistAttribute(batch2cCandleConvAttr, false)
		api.OnNpcDialogueCondition(batch2cCandleCondition)
		api.OnNpcDialogueVariant(batch2cCandleVariant)
		api.OnCustomEvent("npc-dialogue:condition", batch2c.batch2cSellCandle)
		api.OnCustomEvent("npc-dialogue:menu", batch2c.batch2cCandleMenu)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			if e != nil {
				batch2c.batch2cSendCandleConversation(e.Player)
			}
		})
	},
}

// ---------------------------------------------------------------------------
// Alpaca (npcs/Alpaca.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch2cShearTicks      = 2
	batch2cRegrowTicks     = 50
	batch2cShearSound      = 761
	batch2cShearSoundDelay = 10
	batch2cShearedMessage  = "You shear the alpaca and get some wool."
	batch2cNoShearsMessage = "You need a set of shears to do this."
	batch2cNoRoomMessage   = "You don't have enough inventory space to hold the wool."
)

func (s *batch2cState) batch2cBusy(player *game.Player, on bool) {
	if player == nil || s.busyVarbit < 0 {
		return
	}
	value := 0
	if on {
		value = 1
	}
	game.SendVarbit(player, s.busyVarbit, value)
}

func (s *batch2cState) batch2cShearAlpaca(e *plugins.NpcInteractionEvent) bool {
	if e == nil || e.Player == nil || e.NPC == nil {
		return false
	}
	player, npc := e.Player, e.NPC
	if s.shorn[npc] {
		return true
	}
	shearedID, ok := s.alpacaSheared[npc.ID]
	if !ok {
		return false
	}
	inventory := player.Inventory()
	if inventory == nil {
		return false
	}
	if !inventory.Contains(batch2cShearsID) {
		player.SendMessage(batch2cNoShearsMessage)
		return true
	}
	// Wool doesn't stack: a full pack has no room.
	if inventory.IsFull() {
		player.SendMessage(batch2cNoRoomMessage)
		return true
	}
	s.shorn[npc] = true
	npcLocation := npc.Location()
	player.SetPositionToFace(&npcLocation)
	if s.shearSeq >= 0 {
		player.PerformAnimation(s.shearSeq, 0)
	}
	game.SendSoundEffect(player, batch2cShearSound, 1, batch2cShearSoundDelay, 1)
	playerLocation := player.Location()
	npc.SetPositionToFace(&playerLocation)
	s.batch2cBusy(player, true)
	s.schedule(batch2cShearTicks, func() {
		s.batch2cBusy(player, false)
		if !player.IsRegistered() || !npc.IsRegistered() {
			delete(s.shorn, npc)
			return
		}
		if inventory.IsFull() {
			delete(s.shorn, npc)
			player.SendMessage(batch2cNoRoomMessage)
			return
		}
		player.SendMessage(batch2cShearedMessage)
		inventory.Adds(batch2cWoolID, 1)
		npc.SetNpcTransformationID(shearedID)
		s.emitEvent("alpaca:sheared", map[string]any{"player": player})
		// Woolly again 50 ticks after the sheared form.
		s.schedule(batch2cRegrowTicks, func() {
			delete(s.shorn, npc)
			if npc.IsRegistered() {
				npc.SetNpcTransformationID(-1)
			}
		})
	})
	return true
}

// AlpacaPlugin is npcs/Alpaca (members).
var AlpacaPlugin = plugins.Plugin{
	Name:        "Alpaca",
	Description: "Lets players shear Varlamore's alpacas for wool with shears, as captured: the sheared alpaca grows its wool back 50 ticks later.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2c.attach(api)
		api.OnNpcInteraction("Alpaca", map[string]plugins.NpcInteractionHandler{
			"Shear": batch2c.batch2cShearAlpaca,
		})
	},
}

func init() {
	plugins.Register(ShadowSpidersPlugin)
	plugins.Register(AmrodPlugin)
	plugins.Register(CommemorativePlaquesPlugin)
	plugins.Register(CrystalSawPlugin)
	plugins.Register(CandleSellerPlugin)
	plugins.Register(AlpacaPlugin)
}
