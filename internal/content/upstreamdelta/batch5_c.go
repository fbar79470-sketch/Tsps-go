// Phase 143 upstream delta batch 5 (worker C): four
// upstream plugins, behaviour transcribed from
// tsps-main/server/plugins (ids from the upstream generated
// identifier classes / cache gamevals; no verbatim imports):
//
//   - npcs/Taxidermist (members): stuffs monster heads and
//     big fish for the coins her transcript names; stuffed
//     trophies unstuff from the inventory.
//   - npcs/VikingShouters (members): the Jatizso/Neitiznot
//     watchtower guards chant between rounds; Watch-shouting
//     (and Talk-to's "Can I watch?") plays the insult round
//     with its camera.
//   - interface/BankSettings (not members upstream, so both
//     worlds): the bank settings menu toggles/tab display,
//     release-all-placeholders, bank fillers, plus its two
//     sub-units interface/banksettings/DepositLocks and
//     interface/banksettings/PotionStorage (potion deposits
//     stay members-world only, as upstream).
//   - npcs/Barlak (members): buys long/curved bones
//     (Construction XP) and giant snail/tortoise shells
//     (coins; Crafting XP for perfect ones).
//
// Seam census (Go, HEAD f214604) and named gaps:
//
//   - None of the four has any Go handling yet (grep:
//     taxidermist/viking/barlak/bank-settings/potion-storage/
//     deposit-lock/bank-filler find only bank placeholder
//     core). The seams used all exist: item-on-NPC, named
//     item actions, NPC interaction, dialogue variant/
//     condition hooks, npc-dialogue:line/action/start,
//     player:widget-action, bank:item-op / bank:inventory-op
//     / bank:opened, server startup + the task manager, and
//     the bank core (BankIsOpen, BankReleasePlaceholders,
//     BankActionAmount/BankAsksAmount/BankPromptAmount,
//     BankCapacity). construction:owns-house is answered by
//     the construction port (map shape, as upstream).
//   - Cache ids resolve through SetDefinitionsBatch5C,
//     which the coordinator must call before hub load (the
//     SetDefinitionsBatch4C precedent; Taxidermist's Unstuff
//     hooks register by stuffed-item name, so the names must
//     resolve by Register time). Unresolved ids fail closed.
//   - Transcript pages read through
//     SetTranscriptRecordBatch5C (the museum/quests
//     precedent; coordinator wires playback.Record):
//     Taxidermist's prices and shared offer tail, the
//     VikingShouters round/chants, Barlak's post-lecture
//     shell variant. Without it those legs are inert
//     (Taxidermist still plays her remark/other variants;
//     Watch-shouting is unclaimed), never guessed.
//   - VikingShouters finds its guards through
//     SetBatch5CNpcs (the SetBatch4BNpcs precedent;
//     coordinator wires world.NPCs().All), with a
//     LocalNPCs discovery on Watch-shouting as a fallback.
//     Without either, the chants never start.
//   - PotionStorage's members-world gate reads
//     SetBatch5CMembersWorld (the SetBatch2BMembersWorld
//     precedent); unset reads free-to-play, so deposits are
//     refused until the coordinator sets it.
//   - DepositLocks' bulk-deposit skip is inert: Go's
//     CanBankItemEvent carries no container/slot/bulk/
//     emptyAll (upstream's keepLockedSlots reads all four),
//     and registering a slot-blind gate would also block
//     single-item deposits upstream allows. The editor,
//     settings, bank:deposit-locks / bank:set-deposit-locks
//     events and the lock-slot op are live, and
//     PotionStorage's deposit-inventory respects the locks
//     internally. Deposit-box lock editing rides the same
//     editor host upstream defines.
//   - PotionStorage carries upstream's own not-built legs:
//     the deposit box, the Deposit-inventory keybind packet,
//     potion storage in bank searches and presets.
//   - Item identity: Go items are value copies, so the
//     Taxidermist/Unstuff slot checks are slot+id (the
//     batch2a precedent), not upstream's reference identity.
package upstreamdelta

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- shared state (batch5c-prefixed to avoid collisions) ---

// batch5cSender is the session surface this file sends
// through (PacketSender upstream); *session.Session
// satisfies it, a session without it drops the sends.
type batch5cSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendInterfaceRemoval()
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	IsSubInterfaceOpen(groupID int) bool
	AbortInputPrompt()
	SendEnterAmountPrompt(prompt string)
	CloseChatboxFor(owner any) bool
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
}

func batch5cSenderOf(p *game.Player) batch5cSender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(batch5cSender)
	return s
}

type batch5cState struct {
	api         *plugins.Api
	emit        func(name string, payload any)
	tasks       func() *game.TaskManager
	defs        *cache.CacheDefinitions
	transcripts func(page string) *definition.TranscriptRecord
	npcs        func() []*game.NPC
	members     bool

	// Taxidermist.
	taxidermistID int
	trophiesBuilt bool
	byUnstuffed   map[int]*batch5cTrophy
	byStuffed     map[int]*batch5cTrophy
	remarks       map[int]string
	pendingStuff  map[*game.Player]*batch5cStuffOffer

	// VikingShouters.
	vikingIDs     [2]int // jatizso, neitiznot
	vikingTick    int
	guards        [2]*game.NPC
	nextFind      int
	nextChant     [2]int
	round         *batch5cRound
	roundLines    []batch5cShoutLine
	chants        [2]string
	roundLoaded   bool
	vikingStarted bool

	// Barlak.
	barlakID     int
	bones        []batch5cBone
	shells       map[string]*batch5cShell
	talkingAbout map[*game.Player]string

	// BankSettings + sub-units (ids -1 = unresolved).
	bankToggles     map[int]batch5cBankSetting // component -> setting
	bankSaved       []batch5cBankSetting
	bankFillerModes map[int]int // component -> mode
	bankTabDisplay  batch5cBankSetting
	bankFillerMode  batch5cBankSetting
	releaseComp     int
	fillComp        int
	popupComp       int
	popupOverlay    int
	openPopups      map[*game.Player]*game.EnteredAmountAction

	lockHosts       [2]batch5cLockHost
	depositBox      int
	depositBoxInv   int
	lockEditor      int
	lockSlots       int
	lockIgnore      int
	lockExtra       int
	lockVarbits     [3]int // locks, ignore, showOps
	editing         map[*game.Player]*batch5cLockEdit
	potionEntries   []*batch5cPotionEntry
	potionByObj     map[int]batch5cPotionRef
	potionButton    int
	potionItems     int
	potionTabs      int
	potionDepositIn int
	potionVialsVarp int
	potionFavVarps  [8]int
	potionPrevTab   int
	potionCurTab    int
	potionUnlocked  int
	potionDeposit   int
	vialNote        int
	viewing         map[*game.Player]bool
}

func newBatch5cState() *batch5cState {
	s := &batch5cState{
		taxidermistID:   -1,
		barlakID:        -1,
		byUnstuffed:     map[int]*batch5cTrophy{},
		byStuffed:       map[int]*batch5cTrophy{},
		remarks:         map[int]string{},
		pendingStuff:    map[*game.Player]*batch5cStuffOffer{},
		talkingAbout:    map[*game.Player]string{},
		bankToggles:     map[int]batch5cBankSetting{},
		bankFillerModes: map[int]int{},
		releaseComp:     -1,
		fillComp:        -1,
		popupComp:       -1,
		popupOverlay:    -1,
		openPopups:      map[*game.Player]*game.EnteredAmountAction{},
		depositBox:      -1,
		depositBoxInv:   -1,
		lockEditor:      -1,
		lockSlots:       -1,
		lockIgnore:      -1,
		lockExtra:       -1,
		editing:         map[*game.Player]*batch5cLockEdit{},
		potionByObj:     map[int]batch5cPotionRef{},
		potionButton:    -1,
		potionItems:     -1,
		potionTabs:      -1,
		potionDepositIn: -1,
		potionVialsVarp: -1,
		potionPrevTab:   -1,
		potionCurTab:    -1,
		potionUnlocked:  -1,
		potionDeposit:   -1,
		vialNote:        -1,
		viewing:         map[*game.Player]bool{},
		shells:          map[string]*batch5cShell{},
	}
	s.vikingIDs = [2]int{-1, -1}
	s.lockVarbits = [3]int{-1, -1, -1}
	for i := range s.potionFavVarps {
		s.potionFavVarps[i] = -1
	}
	for i := range s.lockHosts {
		s.lockHosts[i].open, s.lockHosts[i].popup = -1, -1
	}
	return s
}

var batch5c = newBatch5cState()

func (s *batch5cState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.tasks = api.GetTaskManager
}

func (s *batch5cState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetDefinitionsBatch5C installs the cache definitions and
// resolves every gameval this file needs. The coordinator
// wiring must call it before hub load (the
// SetDefinitionsBatch4C precedent); entries that do not
// resolve stay inert.
func SetDefinitionsBatch5C(defs *cache.CacheDefinitions) {
	batch5c.defs = defs
	batch5c.resolveIDs()
}

// SetTranscriptRecordBatch5C installs the transcript page
// reader (playback.Record, as museum/quests wire it).
func SetTranscriptRecordBatch5C(fn func(page string) *definition.TranscriptRecord) {
	batch5c.transcripts = fn
	batch5c.trophiesBuilt = false
	batch5c.roundLoaded = false
}

// SetBatch5CNpcs installs the world NPC list the Viking
// guards are found through (world.NPCs().All).
func SetBatch5CNpcs(fn func() []*game.NPC) { batch5c.npcs = fn }

// SetBatch5CMembersWorld installs the members-world flag
// PotionStorage's deposit gate reads.
func SetBatch5CMembersWorld(members bool) { batch5c.members = members }

func (s *batch5cState) objID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetObjId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *batch5cState) npcID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetNpcId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *batch5cState) componentID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetComponentId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *batch5cState) interfaceID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetInterfaceId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *batch5cState) varbitID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetVarbitId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *batch5cState) varpID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetVarpId(name); err == nil && ok {
		return id
	}
	return -1
}

// noteIDOf is an item's note form (ItemDefinition.getNoteId
// upstream), -1 when it has none.
func (s *batch5cState) noteIDOf(id int) int {
	if s.defs == nil || id < 0 {
		return -1
	}
	if obj := s.defs.GetItem(id); obj != nil {
		return obj.Note
	}
	return -1
}

func (s *batch5cState) resolveIDs() {
	s.taxidermistID = s.npcID("poh_taxidermist")
	s.trophiesBuilt = false
	s.byUnstuffed = map[int]*batch5cTrophy{}
	s.byStuffed = map[int]*batch5cTrophy{}
	s.remarks = map[int]string{}
	s.vikingIDs = [2]int{s.npcID(batch5cGuardGamevals[0]), s.npcID(batch5cGuardGamevals[1])}
	s.barlakID = s.npcID("dorgesh_male_bone_seller")
	s.bones = nil
	for _, bone := range batch5cBoneTable {
		s.bones = append(s.bones, batch5cBone{id: s.objID(bone.gameval), coins: bone.coins, xp: bone.xp})
	}
	s.shells = map[string]*batch5cShell{}
	for kind, shell := range batch5cShellTable {
		s.shells[kind] = &batch5cShell{
			plain: s.objID(shell.plain), perfect: s.objID(shell.perfect), variant: shell.variant,
		}
	}
	s.resolveBankIDs()
}

func batch5cBoolPtr(b bool) *bool { return &b }

// batch5cAttrInt reads a numeric attribute (int in session,
// float64 after a JSON save round-trip).
func batch5cAttrInt(p *game.Player, key string) int {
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

// batch5cAnyInt reads a numeric JSON-ish value.
func batch5cAnyInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func batch5cStopTalking(p *game.Player) {
	if p == nil {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	if sender := batch5cSenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
}

// Transcribed ids (upstream ItemIdentifiers, cache-derived).
const (
	batch5cCoinsID  = 995   // COINS
	batch5cFillerID = 20594 // BANK_FILLER
	batch5cVialID   = 229   // VIAL
)

// ---------------------------------------------------------------------------
// Taxidermist (npcs/Taxidermist.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch5cTaxPage       = "Taxidermist"
	batch5cVariantPrefix = "using-items-on-her-"
	batch5cVariantOther  = batch5cVariantPrefix + "anything-other-than-the-items-below"
	batch5cVariantTail   = batch5cVariantPrefix + "big-bass"
	batch5cCondPoor      = "If the player does not have enough coins:"
	batch5cCondRich      = "If the player has enough coins:"
	batch5cLineDone      = "There you go!"
	batch5cUnstuffText   = "You carefully unstuff it."
	batch5cStuffedEvent  = "taxidermist:stuffed"
)

var batch5cPriceLine = regexp.MustCompile(`^I can preserve that for you for ([\d,]+) coins\.$`)

var batch5cUnstuffOptions = []string{"Remove the stuffing.", "Cancel"}

// Each trophy's unstuffed item (gameval) and its transcript
// variant; the stuffed item is `<gameval>_stuffed`.
var batch5cTrophyTable = [][2]string{
	{"poh_trophydrop_crawlinghand", "crawling-hand"},
	{"poh_trophydrop_cockatrice", "cockatrice-head"},
	{"poh_trophydrop_basilisk", "basilisk-head"},
	{"poh_trophydrop_kurask", "kurask-head"},
	{"poh_trophydrop_abyssaldemon", "abyssal-head"},
	{"poh_trophydrop_kbd", "kbd-heads"},
	{"poh_trophydrop_kalphitequeen", "kq-head"},
	{"poh_pitydrop_kalphitequeen", "kq-head-tattered"},
	{"vorkath_head", "vorkath-s-head"},
	{"poh_alchemical_hydra_head", "alchemical-hydra-heads"},
	{"poh_trophydrop_bass", "big-bass"},
	{"poh_trophydrop_swordfish", "big-swordfish"},
	{"poh_trophydrop_harpoonfish", "big-harpoonfish"},
	{"poh_trophydrop_shark", "big-shark"},
	{"poh_trophydrop_giant_krill", "giant-blue-krill"},
	{"poh_trophydrop_haddock", "golden-haddock"},
	{"poh_trophydrop_yellowfin", "orangefin"},
	{"poh_trophydrop_halibut", "huge-halibut"},
	{"poh_trophydrop_bluefin", "purplefin"},
	{"poh_trophydrop_marlin", "swift-marlin"},
}

// Items with a remark of their own and nothing to stuff.
var batch5cRemarkTable = [][2]string{{"raw_chicken", "raw-chicken"}}

type batch5cTrophy struct {
	unstuffed int
	stuffed   int
	variant   string
	price     int
}

type batch5cStuffOffer struct {
	trophy *batch5cTrophy
	slot   int
}

// TaxidermistStuffedEvent is the "taxidermist:stuffed"
// payload ({player, itemId} upstream).
type TaxidermistStuffedEvent struct {
	Player *game.Player
	ItemID int
}

func (s *batch5cState) taxVariants() map[string][]definition.DialogueStep {
	if s.transcripts == nil {
		return nil
	}
	if record := s.transcripts(batch5cTaxPage); record != nil {
		return record.Variants
	}
	return nil
}

// batch5cPriceOf is the price her variant's line names.
func batch5cPriceOf(steps []definition.DialogueStep) (int, bool) {
	for _, step := range steps {
		if !step.HasNPC {
			continue
		}
		match := batch5cPriceLine.FindStringSubmatch(step.NPCText)
		if match == nil {
			continue
		}
		price, err := strconv.Atoi(strings.ReplaceAll(match[1], ",", ""))
		if err == nil {
			return price, true
		}
	}
	return 0, false
}

// batch5cTrophies builds the trophy tables from the cache
// and the transcript on first use (upstream trophies()).
// Without the transcript seam no trophy builds (its price
// is the transcript's), so offers fail closed.
func (s *batch5cState) batch5cTrophies() {
	if s.trophiesBuilt {
		return
	}
	s.trophiesBuilt = true
	variants := s.taxVariants()
	for _, row := range batch5cTrophyTable {
		unstuffed := s.objID(row[0])
		stuffed := s.objID(row[0] + "_stuffed")
		variant := batch5cVariantPrefix + row[1]
		price, priced := batch5cPriceOf(variants[variant])
		if unstuffed < 0 || stuffed < 0 || !priced {
			continue
		}
		trophy := &batch5cTrophy{unstuffed: unstuffed, stuffed: stuffed, variant: variant, price: price}
		s.byUnstuffed[unstuffed] = trophy
		s.byStuffed[stuffed] = trophy
	}
	for _, row := range batch5cRemarkTable {
		if id := s.objID(row[0]); id >= 0 {
			s.remarks[id] = batch5cVariantPrefix + row[1]
		}
	}
}

// batch5cOfferSteps is her lines for a trophy, then the
// shared tail: the transcript writes "same as above" (a
// jump) for every trophy but the bass.
func (s *batch5cState) batch5cOfferSteps(trophy *batch5cTrophy) []definition.DialogueStep {
	variants := s.taxVariants()
	var steps []definition.DialogueStep
	for _, step := range variants[trophy.variant] {
		if step.HasNPC {
			steps = append(steps, step)
		}
	}
	for _, step := range variants[batch5cVariantTail] {
		if step.Type == "condition" {
			steps = append(steps, step)
		}
	}
	return steps
}

func (s *batch5cState) batch5cPlayTax(event *plugins.PluginItemOnNpcEvent, variant string, selectFn func([]definition.DialogueStep) []definition.DialogueStep) bool {
	request := &game.StartNamedRequest{
		Player: event.Player, NPC: event.Target,
		NPCID: s.taxidermistID, HasNPCID: true,
		DefinitionName: event.DefinitionName, DefinitionID: s.taxidermistID,
		Variant: variant, HasVariant: true, Exact: true, Select: selectFn,
	}
	s.emitEvent("npc-dialogue:start", request)
	return request.Handled
}

func batch5cSlotOf(p *game.Player, itemID, slot int) int {
	inv := p.Inventory()
	if inv == nil {
		return -1
	}
	if slot >= 0 && slot < inv.Capacity() && inv.ItemAt(slot).ID() == itemID {
		return slot
	}
	for i := 0; i < inv.Capacity(); i++ {
		if inv.ItemAt(i).ID() == itemID {
			return i
		}
	}
	return -1
}

// batch5cUseOnTaxidermist: a trophy gets her offer,
// anything else her remark.
func (s *batch5cState) batch5cUseOnTaxidermist(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || s.taxidermistID < 0 ||
		event.NpcID != s.taxidermistID {
		return
	}
	s.batch5cTrophies()
	delete(s.pendingStuff, event.Player)
	trophy := s.byUnstuffed[event.ItemID]
	if trophy == nil {
		variant := s.remarks[event.ItemID]
		if variant == "" {
			variant = batch5cVariantOther
		}
		event.Handled = s.batch5cPlayTax(event, variant, nil)
		return
	}
	s.pendingStuff[event.Player] = &batch5cStuffOffer{
		trophy: trophy, slot: batch5cSlotOf(event.Player, event.ItemID, event.Slot),
	}
	event.Handled = s.batch5cPlayTax(event, trophy.variant, func([]definition.DialogueStep) []definition.DialogueStep {
		return s.batch5cOfferSteps(trophy)
	})
	if !event.Handled {
		delete(s.pendingStuff, event.Player)
	}
}

// batch5cCoinCondition answers the transcript's coin
// conditions for the trophy she is offering to stuff.
func (s *batch5cState) batch5cCoinCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != s.taxidermistID ||
		(event.Text != batch5cCondPoor && event.Text != batch5cCondRich) {
		return nil
	}
	offer := s.pendingStuff[event.Player]
	if offer == nil || event.Player.Inventory() == nil {
		return nil
	}
	enough := event.Player.Inventory().GetAmount(batch5cCoinsID) >= offer.trophy.price
	return batch5cBoolPtr(enough == (event.Text == batch5cCondRich))
}

// batch5cStuffOnLine: "There you go!" is where the coins
// go and the stuffed trophy takes the head's slot, as that
// line is shown (its Before), not when "Yes please" is
// picked.
func (s *batch5cState) batch5cStuffOnLine(payload any) {
	line, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || line == nil || line.Player == nil ||
		line.NPCID != s.taxidermistID || line.Text != batch5cLineDone {
		return
	}
	offer := s.pendingStuff[line.Player]
	if offer == nil {
		return
	}
	player := line.Player
	line.Before = func() { s.batch5cStuff(player, offer) }
}

func (s *batch5cState) batch5cStuff(p *game.Player, offer *batch5cStuffOffer) {
	if s.pendingStuff[p] != offer {
		return
	}
	delete(s.pendingStuff, p)
	inv := p.Inventory()
	if inv == nil {
		return
	}
	stillThere := offer.slot >= 0 && offer.slot < inv.Capacity() &&
		inv.ItemAt(offer.slot).ID() == offer.trophy.unstuffed
	if !stillThere || inv.GetAmount(batch5cCoinsID) < offer.trophy.price {
		// Ours upstream: nothing to stuff any more, so she
		// doesn't claim "There you go!"; the chat closes.
		batch5cStopTalking(p)
		return
	}
	inv.DeleteNumber(batch5cCoinsID, offer.trophy.price)
	inv.SetItem(offer.slot, game.NewItem(offer.trophy.stuffed, 1))
	inv.RefreshItems()
	s.emitEvent(batch5cStuffedEvent, &TaxidermistStuffedEvent{Player: p, ItemID: offer.trophy.stuffed})
}

// batch5cUnstuff: a chat menu naming the re-stuffing price,
// then the head goes back into the trophy's slot.
func (s *batch5cState) batch5cUnstuff(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.batch5cTrophies()
	trophy := s.byStuffed[event.ItemID]
	if trophy == nil {
		return false
	}
	p := event.Player
	slot := batch5cSlotOf(p, event.ItemID, event.Slot)
	owner := &struct{}{}
	menu := game.NewOptionDialogue(0, batch5cOptionAction{pick: func(option int) {
		if sender := batch5cSenderOf(p); sender != nil {
			sender.CloseChatboxFor(owner)
		}
		if option != 1 {
			return
		}
		inv := p.Inventory()
		if inv == nil || slot < 0 || slot >= inv.Capacity() ||
			inv.ItemAt(slot).ID() != trophy.stuffed {
			return
		}
		inv.SetItem(slot, game.NewItem(trophy.unstuffed, 1))
		inv.RefreshItems()
		if manager := p.GetDialogueManager(); manager != nil {
			manager.StartDialogues(game.NewDialogueChainBuilder().
				Add(game.NewItemStatementDialogue(0, trophy.unstuffed, batch5cUnstuffText)))
		}
	}}, batch5cUnstuffOptions...).SetTitle(
		"Re-stuffing it will cost " + batch5cThousands(trophy.price) + " coins.")
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(menu), owner)
	}
	return true
}

type batch5cOptionAction struct{ pick func(option int) }

func (a batch5cOptionAction) ExecuteOption(option game.DialogueOption) {
	if a.pick != nil {
		a.pick(int(option))
	}
}

// batch5cThousands is toLocaleString("en-US") for a price.
func batch5cThousands(n int) string {
	text := strconv.Itoa(n)
	var out []byte
	for i := 0; i < len(text); i++ {
		if i > 0 && (len(text)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, text[i])
	}
	return string(out)
}

// batch5cStuffedNames is the stuffed trophies' cache
// names, for the Unstuff hooks.
func (s *batch5cState) batch5cStuffedNames() []string {
	s.batch5cTrophies()
	seen := map[string]bool{}
	var names []string
	for id := range s.byStuffed {
		if s.defs == nil {
			break
		}
		if obj := s.defs.GetItem(id); obj != nil && obj.Name != "" && !seen[obj.Name] {
			seen[obj.Name] = true
			names = append(names, obj.Name)
		}
	}
	return names
}

// TaxidermistPlugin is npcs/Taxidermist (members).
var TaxidermistPlugin = plugins.Plugin{
	Name:        "Taxidermist",
	Description: "The Canifis Taxidermist stuffs monster heads and big fish for the coins her transcript names, and stuffed trophies can be unstuffed from the inventory.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch5c.attach(api)
		for _, name := range batch5c.batch5cStuffedNames() {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Unstuff": batch5c.batch5cUnstuff,
			}, nil)
		}
		// Fallback when the stuffed names did not resolve by
		// Register time: the raw packet option still names it.
		api.OnItemAction(func(event *plugins.PluginItemActionEvent) {
			if event != nil && !event.Handled && event.Option == "Unstuff" &&
				batch5c.batch5cUnstuff(event) {
				event.Handled = true
			}
		})
		noted := false
		api.OnItemOnNpc(batch5c.batch5cUseOnTaxidermist, &plugins.ItemUseFilter{Noted: &noted})
		api.OnNpcDialogueCondition(batch5c.batch5cCoinCondition)
		api.OnCustomEvent("npc-dialogue:line", batch5c.batch5cStuffOnLine)
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				delete(batch5c.pendingStuff, event.Player)
			}
		})
	},
}

// ---------------------------------------------------------------------------
// VikingShouters (npcs/VikingShouters.plugin.js, members)
// ---------------------------------------------------------------------------

// Guard data transcribed from npcs/data/viking-shouters.json:
// spawn tile (plane 2) and the watcher's camera per guard.
var batch5cGuardGamevals = [2]string{"frisd_izso_viking_shouter", "frisd_iznot_viking_shouter"}

var batch5cGuardAt = [2]game.Location{{X: 2372, Y: 3801, Z: 2}, {X: 2364, Y: 3800, Z: 2}}

// camera moveTo / lookAt (x, y, height) per guard.
var batch5cGuardCamera = [2][2][3]int{
	{{2380, 3802, 1000}, {2364, 3800, 128}},
	{{2356, 3800, 1000}, {2372, 3801, 128}},
}

const (
	batch5cWatchOption   = "Watch-shouting"
	batch5cFindRadius    = 2
	batch5cFindRetry     = 10
	batch5cRoundDelay    = 3
	batch5cLineInterval  = 5
	batch5cChantInterval = 6
	batch5cCameraReset   = 63
	batch5cCameraRate    = 20
	batch5cCameraRate2   = 50
)

var batch5cChantResume = [2]int{58, 64}
var batch5cChantStart = [2]int{0, 5}

// The transcript's dialogue step ids for Talk-to's
// "Can I watch?" per guard (data/viking-shouters.json).
var batch5cDialogueSteps = map[string]int{"jF2L2R": 0, "iJSutJ": 1}

type batch5cShoutLine struct {
	guard int
	text  string
}

type batch5cRound struct {
	start    int
	watchers map[*game.Player]bool
}

// batch5cLoadRound reads the round and chants from the
// transcript: its overhead lines in order, the last one
// per guard its chant between rounds. False (fail closed,
// retried) when the page/variant is missing or doesn't
// name both guards; upstream throws at startup instead.
func (s *batch5cState) batch5cLoadRound() bool {
	if s.roundLoaded {
		return true
	}
	if s.transcripts == nil {
		return false
	}
	record := s.transcripts("Guard (Jatizso watchtower)")
	if record == nil {
		return false
	}
	speakers := map[string]int{
		"Guard (Jatizso tower)":   0,
		"Guard (Neitiznot tower)": 1,
	}
	var lines []batch5cShoutLine
	for _, step := range record.Variants["watching-the-shouting"] {
		if step.Presentation != "overhead" || !step.HasText {
			continue
		}
		guard, ok := speakers[step.Speaker]
		if !ok {
			return false
		}
		lines = append(lines, batch5cShoutLine{guard: guard, text: step.Text})
	}
	if len(lines) <= 2 {
		return false
	}
	chants := lines[len(lines)-2:]
	round := lines[:len(lines)-2]
	seen := [2]bool{}
	for _, chant := range chants {
		s.chants[chant.guard] = chant.text
		seen[chant.guard] = true
	}
	if !seen[0] || !seen[1] || len(round) == 0 {
		return false
	}
	s.roundLines = round
	s.roundLoaded = true
	return true
}

func batch5cGuardAlive(npc *game.NPC) bool {
	return npc != nil && npc.IsRegistered()
}

func (s *batch5cState) batch5cSeedChants() {
	for i := range s.nextChant {
		s.nextChant[i] = s.vikingTick + batch5cChantStart[i]
	}
}

// batch5cFindGuards finds both guards near their spawn
// tiles; false while either is missing.
func (s *batch5cState) batch5cFindGuards() bool {
	if batch5cGuardAlive(s.guards[0]) && batch5cGuardAlive(s.guards[1]) {
		return true
	}
	if s.vikingTick < s.nextFind {
		return false
	}
	s.nextFind = s.vikingTick + batch5cFindRetry
	if s.npcs != nil {
		for _, npc := range s.npcs() {
			if npc == nil {
				continue
			}
			for i := range s.guards {
				if batch5cGuardAlive(s.guards[i]) || s.vikingIDs[i] < 0 ||
					npc.ContentID() != s.vikingIDs[i] {
					continue
				}
				loc, at := npc.Location(), batch5cGuardAt[i]
				if loc.Z == at.Z && batch5cAbs(loc.X-at.X) <= batch5cFindRadius &&
					batch5cAbs(loc.Y-at.Y) <= batch5cFindRadius {
					s.guards[i] = npc
				}
			}
		}
	}
	for i := range s.guards {
		if !batch5cGuardAlive(s.guards[i]) {
			s.guards[i] = nil
		}
	}
	if !batch5cGuardAlive(s.guards[0]) || !batch5cGuardAlive(s.guards[1]) {
		return false
	}
	s.batch5cSeedChants()
	return true
}

func batch5cAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (s *batch5cState) batch5cShout(guard int, text string) {
	npc := s.guards[guard]
	other := s.guards[1-guard]
	if npc == nil || other == nil {
		return
	}
	loc := other.Location()
	npc.SetPositionToFace(&loc)
	npc.ForceChat(text)
}

// batch5cInRoundLines: the round's lines run from its
// start until the last line is said.
func (s *batch5cState) batch5cInRoundLines(tick int) bool {
	return s.round != nil && tick >= s.round.start &&
		tick <= s.round.start+(len(s.roundLines)-1)*batch5cLineInterval
}

func (s *batch5cState) batch5cEndRound() {
	if s.round == nil {
		return
	}
	for player := range s.round.watchers {
		if player.IsRegistered() {
			if sender := batch5cSenderOf(player); sender != nil {
				sender.SendCameraReset()
			}
		}
	}
	s.round = nil
}

func (s *batch5cState) batch5cVikingTick() {
	s.vikingTick++
	if !s.batch5cLoadRound() {
		return
	}
	if !s.batch5cFindGuards() {
		// A guard is gone (despawned): the round ends, and
		// its watchers get their camera back.
		s.batch5cEndRound()
		return
	}
	if s.round != nil {
		at := s.vikingTick - s.round.start
		if at >= 0 && at%batch5cLineInterval == 0 {
			if index := at / batch5cLineInterval; index < len(s.roundLines) {
				line := s.roundLines[index]
				s.batch5cShout(line.guard, line.text)
			}
		}
		if at == batch5cCameraReset {
			s.batch5cEndRound()
		}
	}
	if s.batch5cInRoundLines(s.vikingTick) {
		return
	}
	for i := range s.guards {
		if s.vikingTick < s.nextChant[i] {
			continue
		}
		s.batch5cShout(i, s.chants[i])
		s.nextChant[i] = s.vikingTick + batch5cChantInterval
	}
}

func (s *batch5cState) batch5cStartRound(watchers map[*game.Player]bool) *batch5cRound {
	if watchers == nil {
		watchers = map[*game.Player]bool{}
	}
	start := s.vikingTick + batch5cRoundDelay
	s.round = &batch5cRound{start: start, watchers: watchers}
	for i := range s.nextChant {
		s.nextChant[i] = start + batch5cChantResume[i]
	}
	return s.round
}

// batch5cWatch joins the running round while it still has
// lines to say; after its last line a click starts a new
// round, which takes over the old round's watchers so each
// still gets its camera reset.
func (s *batch5cState) batch5cWatch(player *game.Player, guard int) bool {
	if player == nil || guard < 0 || guard > 1 || !s.batch5cLoadRound() {
		return false
	}
	// Fallback discovery: both towers are in the watcher's
	// local NPCs even when the world seam is unset.
	for _, npc := range player.LocalNPCs() {
		if npc == nil {
			continue
		}
		for i := range s.guards {
			if !batch5cGuardAlive(s.guards[i]) && s.vikingIDs[i] >= 0 &&
				npc.ContentID() == s.vikingIDs[i] {
				s.guards[i] = npc
			}
		}
	}
	at := s.vikingTick
	if s.round != nil && s.round.start > at {
		at = s.round.start
	}
	var round *batch5cRound
	if s.batch5cInRoundLines(at) {
		round = s.round
	} else {
		var watchers map[*game.Player]bool
		if s.round != nil {
			watchers = s.round.watchers
		}
		round = s.batch5cStartRound(watchers)
	}
	round.watchers[player] = true
	camera := batch5cGuardCamera[guard]
	motion := protocol.CameraMotionRates(batch5cCameraRate, batch5cCameraRate2, false)
	if sender := batch5cSenderOf(player); sender != nil {
		sender.SendCameraMoveTo(camera[0][0], camera[0][1], camera[0][2], motion)
		sender.SendCameraLookAt(camera[1][0], camera[1][1], camera[1][2], motion)
	}
	return true
}

func (s *batch5cState) batch5cWatchShouting(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	for i := range s.vikingIDs {
		if s.vikingIDs[i] >= 0 && event.NPC.ContentID() == s.vikingIDs[i] {
			s.guards[i] = event.NPC
			return s.batch5cWatch(event.Player, i)
		}
	}
	return false
}

// batch5cDialogueWatch is Talk-to's "Can I watch?": the
// transcript's action step that continues at Watching the
// shouting; it plays the same round.
func (s *batch5cState) batch5cDialogueWatch(payload any) {
	action, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || action == nil || action.Handled || action.Player == nil {
		return
	}
	guard, known := batch5cDialogueSteps[action.StepID]
	if !known {
		return
	}
	if s.batch5cWatch(action.Player, guard) {
		action.Handled = true
	}
}

func (s *batch5cState) batch5cVikingStart() {
	if s.vikingStarted {
		return
	}
	s.vikingStarted = true
	s.vikingTick = 0
	s.guards = [2]*game.NPC{}
	s.nextFind = 0
	s.round = nil
	s.nextChant = [2]int{}
	if s.tasks != nil {
		if manager := s.tasks(); manager != nil {
			manager.Schedule(game.NewTask(1, func(int64) bool {
				s.batch5cVikingTick()
				return false
			}))
		}
	}
}

// VikingShoutersPlugin is npcs/VikingShouters (members).
var VikingShoutersPlugin = plugins.Plugin{
	Name:        "VikingShouters",
	Description: "The Jatizso and Neitiznot watchtower guards chant their islands' names, and Watch-shouting shows their recorded insult round with its camera.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch5c.attach(api)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { batch5c.batch5cVikingStart() })
		api.OnNpcInteraction("Guard", map[string]plugins.NpcInteractionHandler{
			batch5cWatchOption: batch5c.batch5cWatchShouting,
		})
		api.OnCustomEvent("npc-dialogue:action", batch5c.batch5cDialogueWatch)
	},
}

// ---------------------------------------------------------------------------
// Barlak (npcs/Barlak.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch5cBarlakPage      = "Barlak"
	batch5cVariantBones    = "with-curved-bones-or-long-bones-in-the-player-s-inventory-or-bank"
	batch5cVariantSnail    = "with-snail-shells-or-perfect-snail-shells-in-the-player-s-inventory"
	batch5cVariantTortoise = "with-tortoise-shells-or-perfect-shells-in-the-player-s-inventory"
	batch5cShellPrice      = 600
	batch5cPerfectShellXP  = 500
	batch5cConXPLevel      = 30
	batch5cMaxStack        = 0x7fffffff
	batch5cNoRoom          = "You don't have enough inventory space."
	batch5cPayBones        = "Thanks! Now, let me explain..."
	batch5cLectureBoxID    = "barlak-lecture"
	batch5cCondPlain       = "With only not-perfect shells"
	batch5cCondOnePerfect  = "With one perfect shell"
	batch5cCondPerfects    = "With more than one perfect shell"
	batch5cCondSnail       = "With snail shells or perfect snail shells in the inventory"
	batch5cCondNoSnail     = "With no snail shells or perfect snail shells in the inventory"
)

var batch5cPayShellLines = map[string]bool{
	"Thanks. If you find any more shells like these, please bring them to me!":                          true,
	"Thanks! Now, I don't think I could use that for Construction, but maybe I could make something...": true,
}

var batch5cPriceBlank = regexp.MustCompile(`\[X\] ?gp`)
var batch5cLecture = regexp.MustCompile(`^Barlak gives you a short lecture and you learn more about (Construction|Crafting)\.$`)

var batch5cShellNamed = map[string]string{
	"It's a giant snail shell!":           "snail",
	"It's a giant battle tortoise shell!": "tortoise",
}

// Coins and experience per bone (Wiki item pages).
var batch5cBoneTable = []struct {
	gameval string
	coins   int
	xp      int
}{
	{"dorgesh_construction_bone", 1000, 4500},
	{"dorgesh_construction_bone_curved", 2000, 6750},
}

var batch5cShellTable = map[string]struct{ plain, perfect, variant string }{
	"snail":    {"templetrek_snail_shell", "dorgesh_snail_shell", batch5cVariantSnail},
	"tortoise": {"battle_tortoise_shell", "dorgesh_tortoise_shell", batch5cVariantTortoise},
}

type batch5cBone struct {
	id    int
	coins int
	xp    int
	count int
}

type batch5cShell struct {
	plain   int
	perfect int
	variant string
}

func (s *batch5cState) batch5cIsBarlak(npcID int) bool {
	return s.barlakID >= 0 && npcID == s.barlakID
}

// batch5cBoneCounts is each bone's count, inventory and
// bank together (he takes the banked ones too).
func (s *batch5cState) batch5cBoneCounts(p *game.Player) []batch5cBone {
	counts := make([]batch5cBone, len(s.bones))
	for i, bone := range s.bones {
		counts[i] = bone
		if bone.id < 0 || p.Inventory() == nil {
			continue
		}
		counts[i].count = p.Inventory().GetAmount(bone.id)
		for tab := 0; tab < game.BankSearchTabIndex; tab++ {
			if bank := p.Bank(tab); bank != nil {
				counts[i].count += bank.GetAmount(bone.id)
			}
		}
	}
	return counts
}

// batch5cShellCounts is shells in the inventory only,
// unnoted: a noted id is another item.
func (s *batch5cState) batch5cShellCounts(p *game.Player, kind string) (plain, perfect int) {
	shell := s.shells[kind]
	if shell == nil || p.Inventory() == nil {
		return 0, 0
	}
	if shell.plain >= 0 {
		plain = p.Inventory().GetAmount(shell.plain)
	}
	if shell.perfect >= 0 {
		perfect = p.Inventory().GetAmount(shell.perfect)
	}
	return plain, perfect
}

func (s *batch5cState) batch5cHasBones(p *game.Player) bool {
	for _, bone := range s.batch5cBoneCounts(p) {
		if bone.count > 0 {
			return true
		}
	}
	return false
}

func (s *batch5cState) batch5cHasShells(p *game.Player, kind string) bool {
	plain, perfect := s.batch5cShellCounts(p, kind)
	return plain+perfect > 0
}

// batch5cShellKind is the shells he asks about first:
// tortoise, then snail.
func (s *batch5cState) batch5cShellKind(p *game.Player) string {
	for _, kind := range []string{"tortoise", "snail"} {
		if s.batch5cHasShells(p, kind) {
			return kind
		}
	}
	return ""
}

func (s *batch5cState) batch5cBarlakVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || event.Player == nil || !s.batch5cIsBarlak(event.NpcID) {
		return nil
	}
	if s.batch5cHasBones(event.Player) {
		return plugins.DialogueVariant(batch5cVariantBones)
	}
	kind := s.batch5cShellKind(event.Player)
	if kind == "" {
		delete(s.talkingAbout, event.Player)
		return nil
	}
	s.talkingAbout[event.Player] = kind
	return plugins.DialogueVariant(s.shells[kind].variant)
}

func (s *batch5cState) batch5cBarlakCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !s.batch5cIsBarlak(event.NpcID) {
		return nil
	}
	condition := strings.TrimSpace(event.Text)
	switch condition {
	case batch5cCondSnail:
		return batch5cBoolPtr(s.batch5cHasShells(event.Player, "snail"))
	case batch5cCondNoSnail:
		return batch5cBoolPtr(!s.batch5cHasShells(event.Player, "snail"))
	}
	kind := s.talkingAbout[event.Player]
	if kind == "" {
		return nil
	}
	_, perfect := s.batch5cShellCounts(event.Player, kind)
	switch condition {
	case batch5cCondPlain:
		return batch5cBoolPtr(perfect == 0)
	case batch5cCondOnePerfect:
		return batch5cBoolPtr(perfect == 1)
	case batch5cCondPerfects:
		return batch5cBoolPtr(perfect > 1)
	}
	return nil
}

func (s *batch5cState) batch5cBonesPrice(p *game.Player) int {
	price := 0
	for _, bone := range s.batch5cBoneCounts(p) {
		price += bone.count * bone.coins
	}
	return price
}

func (s *batch5cState) batch5cShellsPrice(p *game.Player, kind string) int {
	plain, perfect := s.batch5cShellCounts(p, kind)
	return (plain + perfect) * batch5cShellPrice
}

func (s *batch5cState) batch5cBarlakLine(payload any) {
	line, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || line == nil || line.Player == nil || !s.batch5cIsBarlak(line.NPCID) {
		return
	}
	p, text := line.Player, line.Text
	if kind, named := batch5cShellNamed[text]; named {
		s.talkingAbout[p] = kind
	}
	if batch5cPriceBlank.MatchString(text) {
		price := 0
		if strings.Contains(text, "bones") {
			price = s.batch5cBonesPrice(p)
		} else if kind := s.talkingAbout[p]; kind != "" {
			price = s.batch5cShellsPrice(p, kind)
		}
		// Recorded as "9000gp", "1200gp": no space, no
		// thousands separator.
		line.Text = batch5cPriceBlank.ReplaceAllString(text, strconv.Itoa(price)+"gp")
		return
	}
	if text == batch5cPayBones {
		line.Before = func() { s.batch5cPayBones(p) }
	} else if batch5cPayShellLines[text] {
		kind := s.talkingAbout[p]
		line.Before = func() { s.batch5cPayShells(p, kind) }
	}
}

// batch5cCoinsFit reports whether amount coins fit in the
// inventory once freed slots are emptied.
func batch5cCoinsFit(p *game.Player, amount, freed int) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	if held := inv.GetAmount(batch5cCoinsID); held > 0 {
		return held+amount <= batch5cMaxStack
	}
	return inv.GetFreeSlots()+freed > 0
}

// batch5cTeachesConstruction: the Construction XP needs a
// house and an unboosted level 30; below that he still
// buys them.
func (s *batch5cState) batch5cTeachesConstruction(p *game.Player) bool {
	if p.Skills() == nil || p.Skills().MaxLevel(game.SkillConstruction) < batch5cConXPLevel {
		return false
	}
	house := map[string]any{"player": p, "owns": true}
	s.emitEvent("construction:owns-house", house)
	return house["owns"] != false
}

func (s *batch5cState) batch5cPayBones(p *game.Player) {
	var bones []batch5cBone
	coins := 0
	for _, bone := range s.batch5cBoneCounts(p) {
		if bone.count > 0 {
			bones = append(bones, bone)
			coins += bone.count * bone.coins
		}
	}
	inv := p.Inventory()
	if inv == nil {
		return
	}
	freed := 0
	for _, bone := range bones {
		if inv.GetAmount(bone.id) > 0 {
			freed++
		}
	}
	if coins == 0 {
		batch5cStopTalking(p)
		return
	}
	if !batch5cCoinsFit(p, coins, freed) {
		// Ours upstream: no room for the coins, so nothing
		// is sold.
		batch5cStopTalking(p)
		p.SendMessage(batch5cNoRoom)
		return
	}
	for _, bone := range bones {
		inv.Delete(bone.id, inv.GetAmount(bone.id))
	}
	for tab := 0; tab < game.BankSearchTabIndex; tab++ {
		bank := p.Bank(tab)
		if bank == nil {
			continue
		}
		for _, bone := range bones {
			if banked := bank.GetAmount(bone.id); banked > 0 {
				bank.Delete(bone.id, banked)
			}
		}
	}
	inv.Adds(batch5cCoinsID, coins)
	inv.RefreshItems()
	if s.batch5cTeachesConstruction(p) && p.Skills() != nil {
		xp := 0
		for _, bone := range bones {
			xp += bone.count * bone.xp
		}
		p.Skills().AddExperiences(game.SkillConstruction, xp)
	}
}

func (s *batch5cState) batch5cPayShells(p *game.Player, kind string) {
	shell := s.shells[kind]
	plain, perfect := s.batch5cShellCounts(p, kind)
	count := plain + perfect
	if shell == nil || count == 0 {
		batch5cStopTalking(p)
		return
	}
	if !batch5cCoinsFit(p, count*batch5cShellPrice, 1) {
		batch5cStopTalking(p)
		p.SendMessage(batch5cNoRoom)
		return
	}
	inv := p.Inventory()
	if plain > 0 {
		inv.Delete(shell.plain, plain)
	}
	if perfect > 0 {
		inv.Delete(shell.perfect, perfect)
	}
	inv.Adds(batch5cCoinsID, count*batch5cShellPrice)
	inv.RefreshItems()
	if perfect > 0 && p.Skills() != nil {
		p.Skills().AddExperiences(game.SkillCrafting, perfect*batch5cPerfectShellXP)
	}
}

// batch5cBarlakAction: the lecture is a message box. After
// the bones one he goes on to any shells carried, which
// the transcript's bones variant leaves out.
func (s *batch5cState) batch5cBarlakAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !s.batch5cIsBarlak(event.NPCID) {
		return
	}
	if event.Kind == "message" {
		if event.StepID == batch5cLectureBoxID {
			event.Box = &game.NpcDialogueBox{Statement: true}
		}
		return
	}
	match := batch5cLecture.FindStringSubmatch(strings.TrimSpace(event.Text))
	if match == nil {
		return
	}
	event.Handled = true
	steps := []definition.DialogueStep{
		{Type: "message", Text: event.Text, HasText: true, ID: batch5cLectureBoxID},
	}
	if match[1] == "Construction" {
		if kind := s.batch5cShellKind(event.Player); kind != "" {
			s.talkingAbout[event.Player] = kind
			if s.transcripts != nil {
				if record := s.transcripts(batch5cBarlakPage); record != nil {
					steps = append(steps, record.Variants[s.shells[kind].variant]...)
				}
			}
		}
	}
	event.Steps = steps
}

// BarlakPlugin is npcs/Barlak (members).
var BarlakPlugin = plugins.Plugin{
	Name:        "Barlak",
	Description: "Barlak in Dorgesh-Kaan buys long and curved bones for Construction XP, and giant snail and tortoise shells.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch5c.attach(api)
		api.OnNpcDialogueVariant(batch5c.batch5cBarlakVariant)
		api.OnNpcDialogueCondition(batch5c.batch5cBarlakCondition)
		api.OnCustomEvent("npc-dialogue:line", batch5c.batch5cBarlakLine)
		api.OnCustomEvent("npc-dialogue:action", batch5c.batch5cBarlakAction)
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				delete(batch5c.talkingAbout, event.Player)
			}
		})
	},
}

// ---------------------------------------------------------------------------
// BankSettings (interface/BankSettings.plugin.js, not members)
// + banksettings/DepositLocks + banksettings/PotionStorage
// ---------------------------------------------------------------------------

const batch5cBankAttrPrefix = "bank-settings:"

// Menu toggles: bankmain component, its varbit, and the
// saved attribute's name.
var batch5cBankToggles = [][3]string{
	{"incinerator_toggle", "bank_showincinerator", "incinerator"},
	{"banktut_toggle", "bank_hidebanktut", "hide-tutorial"},
	{"sideops_toggle", "bank_hidesideops", "hide-inventory-options"},
	{"bankops_toggle", "bank_bankops_toggle_on", "bank-item-options"},
	{"depositinv_toggle", "bank_hidedepositinv", "hide-deposit-inventory"},
	{"depositworn_toggle", "bank_hidedepositworn", "hide-deposit-worn"},
	{"depositcontainers_toggle", "bank_hidedepositcontainers", "hide-empty-containers"},
	{"popup_tab_forgetpos", "bank_setting_forget_popup", "forget-storage-tab"},
	{"depositpotion_toggle", "bank_depositpotion", "deposit-potion-storage"},
	{"chuggingbarrel_toggle", "bank_chugging_fill_open", "chugging-fill-open"},
}

var batch5cTabDisplayRow = [3]string{"dropdown_content", "bank_tab_display", "tab-display"}
var batch5cFillerModeRow = [3]string{"", "bank_fillermode", "filler-mode"}

// bank_fillermode, as the cache's enum 1907 sets it from
// these buttons (All is its default, 0).
var batch5cFillerButtons = []struct {
	component string
	mode      int
}{
	{"bank_filler_all", 0}, {"bank_filler_1", 1}, {"bank_filler_10", 2},
	{"bank_filler_50", 3}, {"bank_filler_x", 4},
}

const (
	batch5cFillerModeAll   = 0
	batch5cFillerModeX     = 4
	batch5cFillerClearOp   = 8
	batch5cTabDisplayCount = 4
	batch5cPopupScript     = 4212
	batch5cPopupYes        = 1
	batch5cClearedSound    = 1413
)

var batch5cFillerAmounts = map[int]int{1: 1, 2: 10, 3: 50}

const (
	batch5cClearFillersText = "Clear all fillers?|This option will clear <col=ffb83f>all</col> the bank fillers throughout your " +
		"<col=ffb83f>whole bank</col>.<br><br>Are you sure?|<col=ff0000>Cancel</col>|<col=0dc10d>Clear them all</col>"
	// Ours upstream: the Wiki has the confirmation but not
	// its wording; this follows the fillers' popup.
	batch5cReleasePlaceholdersText = "Release all placeholders?|This option will release <col=ffb83f>all</col> the placeholders " +
		"throughout your <col=ffb83f>whole bank</col>.<br><br>Are you sure?|<col=ff0000>Cancel</col>|<col=0dc10d>Release them all</col>"
	batch5cBankFullText = "Not enough space in bank."
	batch5cAmountPrompt = "Enter amount:"
)

type batch5cBankSetting struct {
	component int
	varbit    int
	attr      string
}

func (s *batch5cState) batch5cBankSettingOf(row [3]string) batch5cBankSetting {
	setting := batch5cBankSetting{component: -1, varbit: s.varbitID(row[1]), attr: batch5cBankAttrPrefix + row[2]}
	if row[0] != "" {
		setting.component = s.componentID("bankmain:" + row[0])
	}
	return setting
}

func (s *batch5cState) resolveBankIDs() {
	s.bankToggles = map[int]batch5cBankSetting{}
	s.bankSaved = nil
	for _, row := range batch5cBankToggles {
		setting := s.batch5cBankSettingOf(row)
		if setting.component >= 0 {
			s.bankToggles[setting.component] = setting
		}
		s.bankSaved = append(s.bankSaved, setting)
	}
	s.bankTabDisplay = s.batch5cBankSettingOf(batch5cTabDisplayRow)
	s.bankFillerMode = s.batch5cBankSettingOf(batch5cFillerModeRow)
	s.bankSaved = append(s.bankSaved, s.bankTabDisplay, s.bankFillerMode)
	s.bankFillerModes = map[int]int{}
	for _, button := range batch5cFillerButtons {
		if component := s.componentID("bankmain:" + button.component); component >= 0 {
			s.bankFillerModes[component] = button.mode
		}
	}
	s.releaseComp = s.componentID("bankmain:release_placeholders")
	s.fillComp = s.componentID("bankmain:bank_filler_confirm")
	s.popupComp = s.componentID("bankmain:popup")
	s.popupOverlay = s.interfaceID("popupoverlay")
	s.resolveLockIDs()
	s.resolvePotionIDs()
}

func batch5cSavedSetting(p *game.Player, setting batch5cBankSetting) int {
	return batch5cAttrInt(p, setting.attr)
}

func (s *batch5cState) batch5cSaveSetting(p *game.Player, setting batch5cBankSetting, value int) {
	p.SetAttribute(setting.attr, value)
	if setting.varbit >= 0 {
		if sender := batch5cSenderOf(p); sender != nil {
			sender.SendVarbit(setting.varbit, value)
		}
	}
}

func (s *batch5cState) batch5cRestoreSettings(p *game.Player) {
	sender := batch5cSenderOf(p)
	if sender == nil {
		return
	}
	for _, setting := range s.bankSaved {
		if setting.varbit >= 0 {
			sender.SendVarbit(setting.varbit, batch5cSavedSetting(p, setting))
		}
	}
}

// batch5cConfirm is the cache's Yes/No popup over the bank;
// the answer comes back as a count, 1 = Yes.
func (s *batch5cState) batch5cConfirm(p *game.Player, text string, onYes func()) {
	if s.popupComp < 0 || s.popupOverlay < 0 {
		return
	}
	sender := batch5cSenderOf(p)
	if sender == nil {
		return
	}
	// An "Enter amount:" prompt still open is aborted: its
	// answer must not count as the popup's.
	if p.GetEnteredAmountAction() != nil {
		sender.AbortInputPrompt()
	}
	sender.SendSubInterface(s.popupComp, s.popupOverlay, 1)
	sender.SendClientScript(batch5cPopupScript,
		game.ClientScriptString(text), game.ClientScriptInt(s.popupComp))
	action := &game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(answer int) {
			s.batch5cClosePopup(p)
			if answer != batch5cPopupYes || !game.BankIsOpen(p) {
				return
			}
			onYes()
			game.SendSound(p, game.NewSound(batch5cClearedSound, 1, 0, 0))
		},
	}
	s.openPopups[p] = action
	p.SetEnteredAmountAction(action)
}

// batch5cClosePopup takes the popup down; its pending
// answer goes with it unless another prompt replaced it.
func (s *batch5cState) batch5cClosePopup(p *game.Player) {
	action := s.openPopups[p]
	if action == nil {
		return
	}
	delete(s.openPopups, p)
	if sender := batch5cSenderOf(p); sender != nil && s.popupComp >= 0 {
		sender.CloseSubInterface(s.popupComp)
	}
	if p.GetEnteredAmountAction() == action {
		p.SetEnteredAmountAction(nil)
	}
}

type batch5cBankSlot struct {
	tab  int
	slot int
	item game.Item
}

// batch5cBankItems is every banked item (placeholders
// included) that matches, across the tabs.
func batch5cBankItems(p *game.Player, matches func(game.Item) bool) []batch5cBankSlot {
	var found []batch5cBankSlot
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		bank := p.Bank(tab)
		if bank == nil {
			continue
		}
		for slot, item := range bank.Items() {
			if item.ID() >= 0 && matches(item) {
				found = append(found, batch5cBankSlot{tab: tab, slot: slot, item: item})
			}
		}
	}
	return found
}

// batch5cBankFreeSlots is Bank.freeSlots: capacity minus
// slots used across the tabs (placeholders included). The
// open bank's shown gaps hold space upstream; Go's bank
// core counts held items only (bankRoomLeft), so this
// follows the core.
func batch5cBankFreeSlots(p *game.Player) int {
	used := len(batch5cBankItems(p, func(game.Item) bool { return true }))
	if free := game.BankCapacity(p) - used; free > 0 {
		return free
	}
	return 0
}

func (s *batch5cState) batch5cReleasePlaceholders(p *game.Player) {
	if len(batch5cBankItems(p, func(item game.Item) bool { return item.Amount() == 0 })) == 0 {
		return
	}
	s.batch5cConfirm(p, batch5cReleasePlaceholdersText, func() {
		game.BankReleasePlaceholders(p, 0)
	})
}

func (s *batch5cState) batch5cClearFillers(p *game.Player) {
	for _, held := range batch5cBankItems(p, func(item game.Item) bool {
		return item.ID() == batch5cFillerID
	}) {
		if bank := p.Bank(held.tab); bank != nil {
			bank.SetItem(held.slot, game.NewItem(-1, 0))
		}
	}
	if bank := p.Bank(0); bank != nil {
		bank.RefreshItems()
	}
	s.emitEvent("persistence:save", map[string]any{"player": p, "reason": "bank-filler-clear"})
}

// batch5cEndSlot is Bank.endSlot: the slot after the tab's
// last item, growing the tab when full.
func batch5cEndSlot(bank *game.Bank) int {
	last := -1
	for slot, item := range bank.Items() {
		if item.ID() >= 0 {
			last = slot
		}
	}
	if last+1 < bank.Capacity() {
		return last + 1
	}
	return bank.FreeSlot()
}

func (s *batch5cState) batch5cAddFillers(p *game.Player, wanted int) {
	count := min(wanted, batch5cBankFreeSlots(p))
	if count <= 0 {
		p.SendMessage(batch5cBankFullText)
		return
	}
	// After the main tab's last item: the gaps released
	// placeholders left are closed first.
	bank := p.Bank(0)
	if bank == nil {
		return
	}
	bank.SortItems()
	added := 0
	for ; added < count; added++ {
		slot := batch5cEndSlot(bank)
		if slot < 0 {
			break
		}
		bank.SetItem(slot, game.NewItem(batch5cFillerID, 1))
	}
	bank.RefreshItems()
	noun := "fillers"
	if added == 1 {
		noun = "filler"
	}
	p.SendMessage("You add " + strconv.Itoa(added) + " bank " + noun + " to your bank.")
	s.emitEvent("persistence:save", map[string]any{"player": p, "reason": "bank-filler-add"})
}

func (s *batch5cState) batch5cFill(p *game.Player) {
	switch mode := batch5cSavedSetting(p, s.bankFillerMode); mode {
	case batch5cFillerModeAll:
		s.batch5cAddFillers(p, batch5cBankFreeSlots(p))
	case batch5cFillerModeX:
		s.batch5cAskFillerAmount(p)
	default:
		s.batch5cAddFillers(p, batch5cFillerAmounts[mode])
	}
}

// batch5cAskFillerAmount: X asks for the amount when
// filling (the bank's remembered withdraw-X stays).
func (s *batch5cState) batch5cAskFillerAmount(p *game.Player) {
	p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: func(amount int) {
		if game.BankIsOpen(p) {
			s.batch5cAddFillers(p, amount)
		}
	}})
	if sender := batch5cSenderOf(p); sender != nil {
		sender.SendEnterAmountPrompt(batch5cAmountPrompt)
	}
}

// batch5cWidgetPacket extracts the widget-action packet.
func batch5cWidgetPacket(payload any) (*plugins.WidgetActionEvent, protocol.WidgetAction, bool) {
	event, ok := payload.(*plugins.WidgetActionEvent)
	if !ok || event == nil || event.Player == nil {
		return nil, protocol.WidgetAction{}, false
	}
	switch packet := event.Packet.(type) {
	case protocol.WidgetAction:
		return event, packet, true
	case *protocol.WidgetAction:
		if packet != nil {
			return event, *packet, true
		}
	}
	return nil, protocol.WidgetAction{}, false
}

// batch5cMenuClick: any other click in the bank takes an
// open popup down unanswered. The settings menu's buttons
// are handled here while the bank is open; one with the
// "Enter amount:" prompt still open aborts it unless it
// asked for an amount again.
func (s *batch5cState) batch5cMenuClick(event *plugins.WidgetActionEvent, packet protocol.WidgetAction) {
	p := event.Player
	if packet.GroupID != game.BankMainInterfaceID && packet.GroupID != game.BankSideInterfaceID {
		return
	}
	s.batch5cClosePopup(p)
	if packet.GroupID != game.BankMainInterfaceID || !game.BankIsOpen(p) {
		return
	}
	pending := p.GetEnteredAmountAction()
	if !s.batch5cMenuButton(p, packet) {
		return
	}
	event.Handled = true
	if pending != nil && p.GetEnteredAmountAction() == pending {
		if sender := batch5cSenderOf(p); sender != nil {
			sender.AbortInputPrompt()
		}
	}
}

func (s *batch5cState) batch5cMenuButton(p *game.Player, packet protocol.WidgetAction) bool {
	widget := int(packet.WidgetID)
	if toggle, ok := s.bankToggles[widget]; ok {
		value := 0
		if batch5cSavedSetting(p, toggle) == 0 {
			value = 1
		}
		s.batch5cSaveSetting(p, toggle, value)
	} else if mode, ok := s.bankFillerModes[widget]; ok {
		s.batch5cSaveSetting(p, s.bankFillerMode, mode)
	} else if widget == s.bankTabDisplay.component && s.bankTabDisplay.component >= 0 {
		s.batch5cChooseTabDisplay(p, packet.Slot)
	} else if widget == s.releaseComp && s.releaseComp >= 0 {
		s.batch5cReleasePlaceholders(p)
	} else if widget == s.fillComp && s.fillComp >= 0 {
		s.batch5cFill(p)
	} else {
		return false
	}
	return true
}

// batch5cChooseTabDisplay: script 2076 puts choice N at
// sub-component 1 + 2N; enum 5586's choices are first
// item, digit, Roman numeral, hide tab bar.
func (s *batch5cState) batch5cChooseTabDisplay(p *game.Player, sub int) {
	if (sub-1)%2 != 0 {
		return
	}
	if choice := (sub - 1) / 2; choice >= 0 && choice < batch5cTabDisplayCount {
		s.batch5cSaveSetting(p, s.bankTabDisplay, choice)
	}
}

// batch5cFillerOp: a filler is never withdrawn; its op 8
// asks to clear them all.
func (s *batch5cState) batch5cFillerOp(payload any) {
	event, ok := payload.(*game.BankItemOpEvent)
	if !ok || event == nil || event.Player == nil || event.Item.ID() != batch5cFillerID {
		return
	}
	event.Handled = true
	if event.Op == batch5cFillerClearOp {
		p := event.Player
		s.batch5cConfirm(p, batch5cClearFillersText, func() { s.batch5cClearFillers(p) })
	}
}

// --- DepositLocks (banksettings/DepositLocks.BankSettings.js) ---

const (
	batch5cLocksAttr    = "bank-settings:deposit-locks"
	batch5cIgnoreAttr   = "bank-settings:deposit-locks-off"
	batch5cShowOpsAttr  = "bank-settings:deposit-lock-ops"
	batch5cSlotMask     = (1 << 28) - 1
	batch5cLockOpenOp   = 1
	batch5cLockOp       = 10
	batch5cEditorScript = 7784
	batch5cInvSlots     = 28
)

type batch5cLockHost struct {
	open  int
	popup int
	// depositBox hosts check the interface id; the bank
	// host checks BankIsOpen.
	depositBox bool
}

type batch5cLockEdit struct {
	done *game.EnteredAmountAction
	host batch5cLockHost
}

// BankDepositLockSettings is the deposit-lock settings
// shape ({locks, ignoreLocks, showLockOps} upstream).
type BankDepositLockSettings struct {
	Locks       int
	IgnoreLocks bool
	ShowLockOps bool
}

// BankDepositLocksEvent is the "bank:deposit-locks" query
// ({player, settings} upstream): Settings is filled in.
type BankDepositLocksEvent struct {
	Player   *game.Player
	Settings *BankDepositLockSettings
}

// BankSetDepositLocksEvent is the "bank:set-deposit-locks"
// payload ({player, locks?, ignoreLocks?, showLockOps?}
// upstream); Handled is set once applied.
type BankSetDepositLocksEvent struct {
	Player      *game.Player
	Locks       *int
	IgnoreLocks *bool
	ShowLockOps *bool
	Handled     bool
}

func (s *batch5cState) resolveLockIDs() {
	s.depositBox = s.interfaceID("bank_depositbox")
	s.lockHosts = [2]batch5cLockHost{
		{open: s.componentID("bankmain:locks"), popup: s.componentID("bankmain:popup")},
		{open: s.componentID("bank_depositbox:lock_menu"), popup: s.componentID("bank_depositbox:popup"), depositBox: true},
	}
	s.depositBoxInv = s.componentID("bank_depositbox:inventory")
	s.lockEditor = s.interfaceID("bank_side_locks")
	s.lockSlots = s.componentID("bank_side_locks:slots")
	s.lockIgnore = s.componentID("bank_side_locks:ignorelocks")
	s.lockExtra = s.componentID("bank_side_locks:extraoptions")
	s.lockVarbits = [3]int{
		s.varbitID("bank_side_slot_overview"),
		s.varbitID("bank_side_slot_ignoreinvlocks"),
		s.varbitID("bank_side_slot_showop"),
	}
}

func batch5cLockSettings(p *game.Player) BankDepositLockSettings {
	return BankDepositLockSettings{
		Locks:       batch5cAttrInt(p, batch5cLocksAttr) & batch5cSlotMask,
		IgnoreLocks: batch5cAttrInt(p, batch5cIgnoreAttr) == 1,
		ShowLockOps: batch5cAttrInt(p, batch5cShowOpsAttr) == 1,
	}
}

func (s *batch5cState) batch5cSendLocks(p *game.Player) {
	sender := batch5cSenderOf(p)
	if sender == nil {
		return
	}
	current := batch5cLockSettings(p)
	values := [3]int{current.Locks, batch5cBoolInt(current.IgnoreLocks), batch5cBoolInt(current.ShowLockOps)}
	for i, varbit := range s.lockVarbits {
		if varbit >= 0 {
			sender.SendVarbit(varbit, values[i])
		}
	}
}

func batch5cBoolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// batch5cUpdateLocks saves what changed and sends all
// three back, as the client already shows them.
func (s *batch5cState) batch5cUpdateLocks(p *game.Player, locks *int, ignore, showOps *bool) {
	if locks != nil {
		p.SetAttribute(batch5cLocksAttr, *locks&batch5cSlotMask)
	}
	if ignore != nil {
		p.SetAttribute(batch5cIgnoreAttr, batch5cBoolInt(*ignore))
	}
	if showOps != nil {
		p.SetAttribute(batch5cShowOpsAttr, batch5cBoolInt(*showOps))
	}
	s.batch5cSendLocks(p)
}

func batch5cSlotLocked(p *game.Player, slot int) bool {
	current := batch5cLockSettings(p)
	return !current.IgnoreLocks && slot >= 0 && slot < batch5cInvSlots &&
		current.Locks&(1<<uint(slot)) != 0
}

// batch5cToggleSlot flips the slot's lock, unless the
// locks are off.
func (s *batch5cState) batch5cToggleSlot(p *game.Player, slot int) {
	current := batch5cLockSettings(p)
	if current.IgnoreLocks || slot < 0 || slot >= batch5cInvSlots {
		return
	}
	locks := current.Locks ^ (1 << uint(slot))
	s.batch5cUpdateLocks(p, &locks, nil, nil)
}

func (s *batch5cState) batch5cLockHostOpen(p *game.Player, host batch5cLockHost) bool {
	if host.depositBox {
		return s.depositBox >= 0 && p.GetInterfaceId() == s.depositBox
	}
	return game.BankIsOpen(p)
}

func (s *batch5cState) batch5cOpenLockEditor(p *game.Player, host batch5cLockHost) {
	sender := batch5cSenderOf(p)
	if sender == nil || host.popup < 0 || s.lockEditor < 0 {
		return
	}
	sender.AbortInputPrompt()
	sender.SendSubInterface(host.popup, s.lockEditor, 0)
	if s.lockSlots >= 0 {
		sender.SendInterfaceFlagsRange(s.lockSlots, 0, batch5cInvSlots-1, 1<<1)
	}
	sender.SendClientScript(batch5cEditorScript, game.ClientScriptInt(host.popup))
	// Done answers the count prompt with 0; an aborted
	// prompt takes the editor down too.
	done := &game.EnteredAmountAction{AcceptsZero: true}
	done.Execute = func(int) { s.batch5cCloseLockEditor(p, done) }
	done.Cancel = func() { s.batch5cCloseLockEditor(p, done) }
	s.editing[p] = &batch5cLockEdit{done: done, host: host}
	p.SetEnteredAmountAction(done)
}

func (s *batch5cState) batch5cCloseLockEditor(p *game.Player, done *game.EnteredAmountAction) {
	open := s.editing[p]
	if open == nil || open.done != done {
		return
	}
	delete(s.editing, p)
	if p.GetEnteredAmountAction() == done {
		p.SetEnteredAmountAction(nil)
	}
	if sender := batch5cSenderOf(p); sender != nil {
		sender.CloseSubInterface(open.host.popup)
	}
}

func (s *batch5cState) batch5cLockEditorOpen(p *game.Player) bool {
	open := s.editing[p]
	if open == nil {
		return false
	}
	sender := batch5cSenderOf(p)
	if s.batch5cLockHostOpen(p, open.host) && sender != nil &&
		sender.IsSubInterfaceOpen(s.lockEditor) {
		return true
	}
	// Closed with the bank or deposit box: its Done answer
	// goes too.
	delete(s.editing, p)
	if p.GetEnteredAmountAction() == open.done {
		p.SetEnteredAmountAction(nil)
	}
	return false
}

// batch5cLockWidgetAction: the bank's and deposit box's
// editor buttons, the editor's clicks, and the inventory's
// Lock-slot op.
func (s *batch5cState) batch5cLockWidgetAction(event *plugins.WidgetActionEvent, packet protocol.WidgetAction) {
	p := event.Player
	widget := int(packet.WidgetID)
	for _, host := range s.lockHosts {
		if host.open >= 0 && widget == host.open {
			if packet.ButtonNum != batch5cLockOpenOp || !s.batch5cLockHostOpen(p, host) {
				return
			}
			event.Handled = true
			s.batch5cOpenLockEditor(p, host)
			return
		}
	}
	if s.lockEditor >= 0 && packet.GroupID == s.lockEditor && s.batch5cLockEditorOpen(p) {
		event.Handled = true
		if packet.ButtonNum != 1 {
			return
		}
		current := batch5cLockSettings(p)
		switch widget {
		case s.lockSlots:
			s.batch5cToggleSlot(p, packet.Slot)
		case s.lockIgnore:
			ignore := !current.IgnoreLocks
			s.batch5cUpdateLocks(p, nil, &ignore, nil)
		case s.lockExtra:
			if !current.IgnoreLocks {
				show := !current.ShowLockOps
				s.batch5cUpdateLocks(p, nil, nil, &show)
			}
		}
		return
	}
	// The bank and deposit box use op 10 for Lock-slot /
	// Unlock-slot, including empty locked slots.
	bankInventory := packet.GroupID == game.BankSideInterfaceID &&
		packet.ChildID == game.BankSideItemsChild && game.BankIsOpen(p)
	depositInventory := s.depositBoxInv >= 0 && widget == s.depositBoxInv &&
		s.depositBox >= 0 && p.GetInterfaceId() == s.depositBox
	if (bankInventory || depositInventory) && packet.ButtonNum == batch5cLockOp {
		current := batch5cLockSettings(p)
		if current.IgnoreLocks || !current.ShowLockOps {
			return
		}
		event.Handled = true
		s.batch5cToggleSlot(p, packet.Slot)
	}
}

func (s *batch5cState) batch5cAnswerLocks(payload any) {
	switch request := payload.(type) {
	case *BankDepositLocksEvent:
		if request != nil && request.Player != nil {
			settings := batch5cLockSettings(request.Player)
			request.Settings = &settings
		}
	case map[string]any:
		if p, _ := request["player"].(*game.Player); p != nil {
			settings := batch5cLockSettings(p)
			request["settings"] = map[string]any{
				"locks": settings.Locks, "ignoreLocks": settings.IgnoreLocks,
				"showLockOps": settings.ShowLockOps,
			}
		}
	}
}

func (s *batch5cState) batch5cSetLocks(payload any) {
	switch request := payload.(type) {
	case *BankSetDepositLocksEvent:
		if request == nil || request.Player == nil {
			return
		}
		s.batch5cUpdateLocks(request.Player, request.Locks, request.IgnoreLocks, request.ShowLockOps)
		request.Handled = true
	case map[string]any:
		p, _ := request["player"].(*game.Player)
		if p == nil {
			return
		}
		var locks *int
		if value, ok := request["locks"]; ok {
			n := batch5cAnyInt(value)
			locks = &n
		}
		var ignore, show *bool
		if value, ok := request["ignoreLocks"].(bool); ok {
			ignore = &value
		}
		if value, ok := request["showLockOps"].(bool); ok {
			show = &value
		}
		s.batch5cUpdateLocks(p, locks, ignore, show)
		request["handled"] = true
	}
}

// --- PotionStorage (banksettings/PotionStorage.BankSettings.js) ---

const (
	batch5cPotionAttr      = "bank-settings:potion-storage"
	batch5cPotionTab       = 15
	batch5cCompsPerEntry   = 5
	batch5cWithdrawSub     = 0
	batch5cPictureSub      = 1
	batch5cFavouriteSub    = 4
	batch5cFavourites      = 8
	batch5cFirstDoseOp     = 6
	batch5cMaxInt          = 2147483647
	batch5cAllQuantityMode = 4
	batch5cNoDosesText     = "You don't have enough doses in storage to withdraw that amount."
	batch5cNoVialsText     = "You don't have any vials."
	batch5cFewVialsText    = "You don't have enough vials in storage to withdraw that amount."
	batch5cMembersOnlyText = "You may only deposit into your potion store on a members world."
	batch5cInvFullText     = "You don't have enough inventory space."
)

// The stored list (banksettings/data/potion-storage.json,
// from the cache: enum 4826 potions then enum 4829
// unfinished potions, five components an entry): the
// potion enum, the doses varp suffix, and the size varbit
// suffix ("*" = the doses suffix, "" = single-dose-size
// entries with no size varbit).
type batch5cPotionRow struct {
	enum  int
	doses string
	size  string
}

var batch5cPotionTable = []batch5cPotionRow{
	{729, "agility_potion", "*"},
	{4085, "ancient_brew", "*"},
	{144, "anti_venom", "*"},
	{242, "anti_venom_p", "*"},
	{733, "antidote_p", "*"},
	{734, "antidote_pp", "*"},
	{725, "antifire_potion", "*"},
	{721, "antipoison", "*"},
	{5863, "armadylbrew_potion", "*"},
	{712, "attack_potion", "*"},
	{1924, "bastion_potion", "*"},
	{1923, "battlemage_potion", "*"},
	{2859, "blighted_2restore_potion", "*"},
	{732, "combat_potion", "*"},
	{1019, "compost_potion", "*"},
	{714, "defence_potion", "*"},
	{878, "divine_bastion_potion", "*"},
	{383, "divine_battlemage_potion", "*"},
	{2361, "divine_magic_potion", "*"},
	{2360, "divine_ranging_potion", "*"},
	{2357, "divine_super_attack_potion", "*"},
	{2356, "divine_super_combat_potion", "*"},
	{2359, "divine_super_defence_potion", "*"},
	{2358, "divine_super_strength_potion", "*"},
	{726, "energy_potion", "*"},
	{893, "extended_antifire_potion", "*"},
	{4822, "extended_antivenomplus_potion", "*"},
	{1764, "extended_super_antifire_potion", "*"},
	{5862, "extended_stamina_potion", "extendedstamina_potion"},
	{5860, "extreme_energy_potion", "extremeenergy_potion"},
	{717, "fishing_potion", "*"},
	{4916, "forgottenbrew_potion", "*"},
	{5572, "goading_potion", "*"},
	{1017, "guthix_balance_potion", "*"},
	{731, "hunter_potion", "*"},
	{740, "magicessence_potion", "*"},
	{730, "magic_potion", "*"},
	{4659, "menaphiteremedy_potion", "*"},
	{5573, "prayer_regeneration_potion", "*"},
	{715, "prayer_potion", "*"},
	{720, "ranging_potion", "*"},
	{735, "relicymsbalm_potion", "*"},
	{713, "restore_potion", "*"},
	{905, "sanfewserum_potion", "*"},
	{724, "saradominbrew_potion", "*"},
	{736, "serum207_potion", "*"},
	{973, "stamina_potion", "*"},
	{711, "strength_potion", "*"},
	{1794, "super_antifire_potion", "*"},
	{716, "super_attack_potion", "*"},
	{334, "super_combat_potion", "*"},
	{719, "super_defence_potion", "*"},
	{727, "super_energy_potion", "*"},
	{5859, "super_fishing_potion", "superfishing_potion"},
	{5861, "super_hunter_potion", "superhunter_potion"},
	{728, "super_restore_potion", "*"},
	{718, "super_strength_potion", "*"},
	{722, "super_antipoison_potion", "*"},
	{3599, "surge_potion", "*"},
	{4830, "weapon_poison_potion", "*"},
	{4834, "weapon_poison_p_potion", "*"},
	{4835, "weapon_poison_pp_potion", "*"},
	{723, "zamorak_brew_potion", "*"},
	{749, "agility_mix", "*"},
	{4084, "ancient_mix", "*"},
	{759, "antifire_mix", "*"},
	{743, "antipoison_mix", "*"},
	{1021, "antidote_p_mix", "*"},
	{742, "attack_mix", "*"},
	{745, "combat_mix", "*"},
	{748, "defence_mix", "*"},
	{747, "energy_mix", "*"},
	{894, "extended_antifire_mix", "*"},
	{1878, "extended_super_antifire_mix", "*"},
	{753, "fishing_mix", "*"},
	{762, "hunting_mix", "*"},
	{756, "magic_essence_mix", "*"},
	{761, "magic_mix", "*"},
	{750, "prayer_mix", "*"},
	{760, "ranging_mix", "*"},
	{746, "restore_mix", "*"},
	{974, "stamina_mix", "*"},
	{744, "strength_mix", "*"},
	{1795, "super_antifire_mix", "*"},
	{751, "superattack_mix", "*"},
	{758, "super_defence_mix", "*"},
	{754, "super_energy_mix", "*"},
	{757, "super_restore_mix", "*"},
	{755, "super_strength_mix", "*"},
	{752, "antipoison_super_mix", "*"},
	{763, "zamorak_mix", "*"},
	{1020, "relicyms_mix", "*"},
	{5504, "avantoevial", ""},
	{5507, "cadantinevial", ""},
	{5511, "cadantine_bloodvial", ""},
	{5509, "dwarfweedvial", ""},
	{4837, "guamvial", ""},
	{4841, "harralandervial", ""},
	{5589, "huascavial", ""},
	{5503, "iritvial", ""},
	{5505, "kwuarmvial", ""},
	{5508, "lantadymevial", ""},
	{4838, "marrentillvial", ""},
	{5501, "ranarrvial", ""},
	{5506, "snapdragonvial", ""},
	{4840, "tarrominvial", ""},
	{5502, "toadflaxvial", ""},
	{5510, "torstolvial", ""},
	{5764, "elkhornvial", ""},
	{5765, "pillarvial", ""},
	{5766, "umbralvial", ""},
	{5767, "haemostatic_poultice", ""},
}

type batch5cPotionEntry struct {
	index       int
	dosesName   string
	sizeName    string
	dosesVarp   int
	sizeVarbit  int
	doseObjs    map[int]int
	notes       map[int]int
	favouriteID int
}

type batch5cPotionRef struct {
	entry *batch5cPotionEntry
	dose  int
}

func (s *batch5cState) resolvePotionIDs() {
	s.potionEntries = nil
	s.potionByObj = map[int]batch5cPotionRef{}
	for index, row := range batch5cPotionTable {
		entry := &batch5cPotionEntry{
			index: index, dosesName: "potionstore_" + row.doses,
			dosesVarp:  s.varpID("potionstore_" + row.doses),
			sizeVarbit: -1, doseObjs: map[int]int{}, notes: map[int]int{},
			favouriteID: -1,
		}
		if row.size != "" {
			suffix := row.size
			if suffix == "*" {
				suffix = row.doses
			}
			entry.sizeName = "potionstore_vile_size_" + suffix
			entry.sizeVarbit = s.varbitID(entry.sizeName)
		}
		if s.defs != nil {
			if values, err := s.defs.GetEnumValues(row.enum); err == nil {
				for dose := 1; dose <= 4; dose++ {
					if obj, ok := batch5cEnumInt(values[dose]); ok {
						entry.doseObjs[dose] = obj
					}
				}
				for dose, obj := range entry.doseObjs {
					note, noted := batch5cEnumInt(values[-10-dose])
					if !noted {
						// The unfinished potions' enums list no
						// notes; their own note is used.
						note = s.noteIDOf(obj)
					}
					if note > 0 && note != obj {
						entry.notes[dose] = note
					}
				}
			}
		}
		if obj, ok := entry.doseObjs[1]; ok {
			entry.favouriteID = obj
		}
		s.potionEntries = append(s.potionEntries, entry)
		for dose, obj := range entry.doseObjs {
			s.potionByObj[obj] = batch5cPotionRef{entry: entry, dose: dose}
		}
		for dose, obj := range entry.notes {
			s.potionByObj[obj] = batch5cPotionRef{entry: entry, dose: dose}
		}
	}
	s.potionButton = s.componentID("bankmain:potionstore_button")
	s.potionItems = s.componentID("bankmain:potionstore_items")
	s.potionTabs = s.componentID("bankmain:tabs")
	s.potionDepositIn = s.componentID("bankmain:depositinv")
	s.potionVialsVarp = s.varpID("potionstore_vials")
	for i := range s.potionFavVarps {
		s.potionFavVarps[i] = s.varpID("potionstore_favourite_" + strconv.Itoa(i+1))
	}
	s.potionPrevTab = s.varbitID("potionstore_previous_tab")
	s.potionCurTab = s.varbitID("bank_currenttab")
	s.potionUnlocked = s.varbitID("mm_potion_storage_unlocked")
	s.potionDeposit = s.varbitID("bank_depositpotion")
	s.vialNote = s.noteIDOf(batch5cVialID)
}

func batch5cEnumInt(v any) (int, bool) {
	switch n := v.(type) {
	case int32:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	}
	return 0, false
}

// The saved storage: {doses: {varp name: n}, sizes:
// {varbit name: v}, vials, favourites}. Empty is the
// persisted default, so zero doses, size 0 and empty
// favourites are left out.
func batch5cEmptyStorage() map[string]any {
	return map[string]any{
		"doses": map[string]any{}, "sizes": map[string]any{},
		"vials": 0, "favourites": []any{},
	}
}

type batch5cStorage struct {
	doses      map[string]int
	sizes      map[string]int
	vials      int
	favourites []int
}

// batch5cStorageOf reads the saved storage; never creates
// the attribute.
func batch5cStorageOf(p *game.Player) batch5cStorage {
	storage := batch5cStorage{doses: map[string]int{}, sizes: map[string]int{}}
	saved, _ := p.GetAttribute(batch5cPotionAttr).(map[string]any)
	if saved == nil {
		return storage
	}
	for name, value := range batch5cAnyMap(saved["doses"]) {
		storage.doses[name] = batch5cAnyInt(value)
	}
	for name, value := range batch5cAnyMap(saved["sizes"]) {
		storage.sizes[name] = batch5cAnyInt(value)
	}
	storage.vials = max(0, batch5cAnyInt(saved["vials"]))
	switch favourites := saved["favourites"].(type) {
	case []any:
		for _, value := range favourites {
			storage.favourites = append(storage.favourites, batch5cAnyInt(value))
		}
	case []int:
		storage.favourites = append(storage.favourites, favourites...)
	}
	return storage
}

func batch5cAnyMap(v any) map[string]any {
	switch m := v.(type) {
	case map[string]any:
		return m
	case map[string]int:
		out := map[string]any{}
		for name, value := range m {
			out[name] = value
		}
		return out
	}
	return nil
}

// batch5cWritableStorage is the storage to change, set up
// on the first change; the returned writer saves it back
// in the persisted shape.
func batch5cWriteStorage(p *game.Player, storage batch5cStorage) {
	doses := map[string]any{}
	for name, value := range storage.doses {
		doses[name] = value
	}
	sizes := map[string]any{}
	for name, value := range storage.sizes {
		sizes[name] = value
	}
	favourites := []any{}
	for _, value := range storage.favourites {
		favourites = append(favourites, value)
	}
	p.SetAttribute(batch5cPotionAttr, map[string]any{
		"doses": doses, "sizes": sizes, "vials": storage.vials,
		"favourites": favourites,
	})
}

func batch5cDosesOf(p *game.Player, entry *batch5cPotionEntry) int {
	return max(0, batch5cStorageOf(p).doses[entry.dosesName])
}

// batch5cSizeOf is the chosen withdraw size: the varbit
// + 1; 1 without one.
func batch5cSizeOf(p *game.Player, entry *batch5cPotionEntry) int {
	if entry.sizeName == "" {
		return 1
	}
	return batch5cStorageOf(p).sizes[entry.sizeName] + 1
}

func (s *batch5cState) batch5cPotionUnlocked(p *game.Player) bool {
	if s.potionUnlocked < 0 {
		return false
	}
	sender := batch5cSenderOf(p)
	return sender != nil && sender.GetVarbit(s.potionUnlocked) == 1
}

// batch5cPotionSendAll is the login send: only what
// differs from the client's 0s, plus the eight favourites
// (-1 when empty) as live sends them at every login.
func (s *batch5cState) batch5cPotionSendAll(p *game.Player) {
	saved := batch5cStorageOf(p)
	sender := batch5cSenderOf(p)
	for _, entry := range s.potionEntries {
		if doses := max(0, saved.doses[entry.dosesName]); doses != 0 && entry.dosesVarp >= 0 {
			p.SendVarp(entry.dosesVarp, doses)
		}
		if entry.sizeVarbit >= 0 && entry.sizeName != "" {
			if size := saved.sizes[entry.sizeName]; size != 0 && sender != nil {
				sender.SendVarbit(entry.sizeVarbit, size)
			}
		}
	}
	if saved.vials != 0 && s.potionVialsVarp >= 0 {
		p.SendVarp(s.potionVialsVarp, saved.vials)
	}
	s.batch5cSendFavourites(p, saved)
}

func (s *batch5cState) batch5cSendFavourites(p *game.Player, saved batch5cStorage) {
	for i, varp := range s.potionFavVarps {
		if varp < 0 {
			continue
		}
		value := -1
		if i < len(saved.favourites) && saved.favourites[i] > 0 {
			value = saved.favourites[i]
		}
		p.SendVarp(varp, value)
	}
}

func (s *batch5cState) batch5cSetDoses(p *game.Player, entry *batch5cPotionEntry, doses int) {
	saved := batch5cStorageOf(p)
	if doses > 0 {
		saved.doses[entry.dosesName] = doses
	} else {
		delete(saved.doses, entry.dosesName)
	}
	batch5cWriteStorage(p, saved)
	if entry.dosesVarp >= 0 {
		p.SendVarp(entry.dosesVarp, doses)
	}
}

func (s *batch5cState) batch5cSetSize(p *game.Player, entry *batch5cPotionEntry, value int) {
	saved := batch5cStorageOf(p)
	if value != 0 {
		saved.sizes[entry.sizeName] = value
	} else {
		delete(saved.sizes, entry.sizeName)
	}
	batch5cWriteStorage(p, saved)
	if entry.sizeVarbit >= 0 {
		if sender := batch5cSenderOf(p); sender != nil {
			sender.SendVarbit(entry.sizeVarbit, value)
		}
	}
}

func (s *batch5cState) batch5cSetVials(p *game.Player, vials int) {
	saved := batch5cStorageOf(p)
	saved.vials = vials
	batch5cWriteStorage(p, saved)
	if s.potionVialsVarp >= 0 {
		p.SendVarp(s.potionVialsVarp, vials)
	}
}

// batch5cMembersDeposit: deposits here need a members
// world; with the storage open the refusal is said.
func (s *batch5cState) batch5cMembersDeposit(p *game.Player) bool {
	if s.members {
		return true
	}
	if s.viewing[p] {
		p.SendMessage(batch5cMembersOnlyText)
	}
	return false
}

// batch5cPotionRouting reports whether deposits go here:
// the storage tab open, or the bank setting on.
func (s *batch5cState) batch5cPotionRouting(p *game.Player) bool {
	if !s.batch5cPotionUnlocked(p) || !game.BankIsOpen(p) {
		return false
	}
	if s.viewing[p] {
		return true
	}
	if s.potionDeposit < 0 {
		return false
	}
	sender := batch5cSenderOf(p)
	return sender != nil && sender.GetVarbit(s.potionDeposit) == 1
}

func (s *batch5cState) batch5cOpenPotionStorage(p *game.Player) {
	if sender := batch5cSenderOf(p); sender != nil {
		if s.potionPrevTab >= 0 {
			sender.SendVarbit(s.potionPrevTab, game.BankCurrentTab(p))
		}
		if s.potionCurTab >= 0 {
			sender.SendVarbit(s.potionCurTab, batch5cPotionTab)
		}
	}
	s.viewing[p] = true
}

func (s *batch5cState) batch5cStackable(p *game.Player, id int) bool {
	if id == s.vialNote && id > 0 {
		return true
	}
	if ref, ok := s.potionByObj[id]; ok {
		if _, isNote := ref.entry.notes[ref.dose]; isNote && ref.entry.notes[ref.dose] == id {
			return true
		}
	}
	if src := p.ItemDefinitions(); src != nil {
		return src.IsStackable(id)
	}
	return false
}

// batch5cStorePotion stores count of the inventory item in
// slot: doses and a vial a potion, or the vials
// themselves.
func (s *batch5cState) batch5cStorePotion(p *game.Player, slot, count int) bool {
	inv := p.Inventory()
	if inv == nil || slot < 0 || slot >= inv.Capacity() || count <= 0 {
		return false
	}
	item := inv.ItemAt(slot)
	if item.ID() < 0 {
		return false
	}
	id := item.ID()
	ref, isPotion := s.potionByObj[id]
	if id != batch5cVialID && id != s.vialNote && !isPotion {
		return false
	}
	taken := 0
	if s.batch5cStackable(p, id) {
		taken = min(count, item.Amount())
		inv.DeleteAtSlot(slot, taken, false)
	} else {
		// One a slot: the clicked one first, then the others
		// of the same kind in slot order.
		slots := []int{slot}
		for i := 0; i < inv.Capacity(); i++ {
			if i != slot {
				slots = append(slots, i)
			}
		}
		for _, at := range slots {
			if taken >= count {
				break
			}
			if inv.ItemAt(at).ID() != id {
				continue
			}
			inv.DeleteAtSlot(at, 1, false)
			taken++
		}
	}
	if taken <= 0 {
		return false
	}
	if isPotion {
		entry := ref.entry
		// A potion's first doses set its withdraw size to
		// theirs.
		if batch5cDosesOf(p, entry) == 0 && entry.sizeVarbit >= 0 {
			s.batch5cSetSize(p, entry, ref.dose-1)
		}
		s.batch5cSetDoses(p, entry, batch5cDosesOf(p, entry)+ref.dose*taken)
	}
	s.batch5cSetVials(p, batch5cStorageOf(p).vials+taken)
	inv.RefreshItems()
	return true
}

// batch5cPotionDepositOp: a bankside Deposit op on a
// storable item while deposits go here.
func (s *batch5cState) batch5cPotionDepositOp(payload any) {
	event, ok := payload.(*game.BankInventoryOpEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if !s.batch5cPotionRouting(p) {
		return
	}
	id := event.Item.ID()
	if id != batch5cVialID && id != s.vialNote {
		if _, isPotion := s.potionByObj[id]; !isPotion {
			return
		}
	}
	if event.Op == 1 || event.Op == 9 || event.Op == 10 {
		return
	}
	// F2P: refused while the storage is open; from another
	// tab the bank takes it.
	if !s.batch5cMembersDeposit(p) {
		if s.viewing[p] {
			event.Handled = true
		}
		return
	}
	event.Handled = true
	slot := event.Slot
	if game.BankAsksAmount(game.BankAmountDeposit, event.Op, event.Option,
		game.BankCustomQuantity(p), game.BankQuantityMode(p)) {
		game.BankPromptAmount(p, func(amount int) {
			if inv := p.Inventory(); inv != nil && slot >= 0 &&
				slot < inv.Capacity() && inv.ItemAt(slot).ID() == id {
				s.batch5cStorePotion(p, slot, amount)
			}
		})
		return
	}
	available := 0
	if inv := p.Inventory(); inv != nil {
		available = inv.GetAmount(id)
	}
	amount := game.BankActionAmount(game.BankAmountDeposit, event.Op, event.Option,
		available, game.BankCustomQuantity(p), game.BankQuantityMode(p))
	s.batch5cStorePotion(p, slot, amount)
}

// batch5cPotionDepositInventory: Deposit inventory while
// deposits go here stores the storable items first
// (deposit-locked slots stay); the bank takes the rest.
func (s *batch5cState) batch5cPotionDepositInventory(p *game.Player) {
	if !s.batch5cMembersDeposit(p) {
		return
	}
	inv := p.Inventory()
	if inv == nil {
		return
	}
	for slot := 0; slot < inv.Capacity(); slot++ {
		id := inv.ItemAt(slot).ID()
		if id < 0 {
			continue
		}
		if id != batch5cVialID && id != s.vialNote {
			if _, isPotion := s.potionByObj[id]; !isPotion {
				continue
			}
		}
		if batch5cSlotLocked(p, slot) {
			continue
		}
		s.batch5cStorePotion(p, slot, inv.ItemAt(slot).Amount())
	}
}

// batch5cGive adds up to count of id, as many as fit; how
// many went in.
func (s *batch5cState) batch5cGive(p *game.Player, id, count int) int {
	inv := p.Inventory()
	if inv == nil {
		return 0
	}
	fits := inv.GetAddableAmount(game.NewItem(id, count))
	if fits <= 0 {
		p.SendMessage(batch5cInvFullText)
		return 0
	}
	if s.batch5cStackable(p, id) {
		inv.Add(game.NewItem(id, fits), false)
	} else {
		for i := 0; i < fits; i++ {
			inv.Add(game.NewItem(id, 1), false)
		}
	}
	inv.RefreshItems()
	return fits
}

// batch5cWithdrawPotions gives up to requested potions of
// entry at the chosen size: doses and a vial each.
func (s *batch5cState) batch5cWithdrawPotions(p *game.Player, entry *batch5cPotionEntry, requested int) {
	saved := batch5cStorageOf(p)
	size := batch5cSizeOf(p, entry)
	obj, ok := entry.doseObjs[size]
	if !ok || requested <= 0 {
		return
	}
	if saved.vials <= 0 {
		p.SendMessage(batch5cNoVialsText)
		return
	}
	possible := batch5cDosesOf(p, entry) / size
	wanted := min(requested, possible, saved.vials)
	// One line, for what ran out first: the vials when they
	// make fewer than the doses, else the doses.
	if wanted < requested {
		if saved.vials < possible {
			p.SendMessage(batch5cFewVialsText)
		} else {
			p.SendMessage(batch5cNoDosesText)
		}
	}
	if wanted <= 0 {
		return
	}
	giveID := obj
	if game.BankWithdrawAsNote(p) {
		if note, noted := entry.notes[size]; noted {
			giveID = note
		}
	}
	given := s.batch5cGive(p, giveID, wanted)
	if given <= 0 {
		return
	}
	s.batch5cSetDoses(p, entry, batch5cDosesOf(p, entry)-given*size)
	s.batch5cSetVials(p, saved.vials-given)
}

func (s *batch5cState) batch5cWithdrawVials(p *game.Player, requested int) {
	saved := batch5cStorageOf(p)
	wanted := min(requested, saved.vials)
	if wanted <= 0 {
		return
	}
	giveID := batch5cVialID
	if game.BankWithdrawAsNote(p) && s.vialNote > 0 {
		giveID = s.vialNote
	}
	if given := s.batch5cGive(p, giveID, wanted); given > 0 {
		s.batch5cSetVials(p, saved.vials-given)
	}
}

// batch5cWithdrawRequest resolves withdraw ops 1-8 (the
// bank's own meanings). "All" asks for all; All-but-1 for
// one less than available.
func (s *batch5cState) batch5cWithdrawRequest(p *game.Player, op, all, available int, then func(int)) {
	if game.BankAsksAmount(game.BankAmountWithdraw, op, "",
		game.BankCustomQuantity(p), game.BankQuantityMode(p)) {
		game.BankPromptAmount(p, then)
		return
	}
	if op == 7 || (op == 1 && game.BankQuantityMode(p) == batch5cAllQuantityMode) {
		then(all)
		return
	}
	if op == 8 {
		then(max(0, available-1))
		return
	}
	then(game.BankActionAmount(game.BankAmountWithdraw, op, "", batch5cMaxInt,
		game.BankCustomQuantity(p), game.BankQuantityMode(p)))
}

func (s *batch5cState) batch5cChooseSize(p *game.Player, entry *batch5cPotionEntry, op int) {
	dose := op - batch5cFirstDoseOp + 1
	if entry.sizeVarbit < 0 {
		return
	}
	if _, ok := entry.doseObjs[dose]; !ok {
		return
	}
	s.batch5cSetSize(p, entry, dose-1)
}

// batch5cToggleFavourite: off if it is one, else into the
// first free place of eight.
func (s *batch5cState) batch5cToggleFavourite(p *game.Player, entry *batch5cPotionEntry) {
	if entry.favouriteID <= 0 {
		return
	}
	saved := batch5cStorageOf(p)
	at := -1
	for i, value := range saved.favourites {
		if value == entry.favouriteID {
			at = i
			break
		}
	}
	if at >= 0 {
		saved.favourites[at] = -1
	} else {
		free := -1
		for i := 0; i < batch5cFavourites; i++ {
			if i >= len(saved.favourites) || saved.favourites[i] <= 0 {
				free = i
				break
			}
		}
		if free < 0 {
			return
		}
		for len(saved.favourites) <= free {
			saved.favourites = append(saved.favourites, -1)
		}
		saved.favourites[free] = entry.favouriteID
	}
	// Trailing free places aren't kept, so all eight off
	// saves as the default again.
	for len(saved.favourites) > 0 && saved.favourites[len(saved.favourites)-1] <= 0 {
		saved.favourites = saved.favourites[:len(saved.favourites)-1]
	}
	batch5cWriteStorage(p, saved)
	s.batch5cSendFavourites(p, saved)
}

func (s *batch5cState) batch5cPotionItemsClick(p *game.Player, sub, op int) {
	index := sub / batch5cCompsPerEntry
	if sub < 0 || index >= len(s.potionEntries) {
		// Past the entries: the section headers, whose
		// "Vials:" text has the withdraw ops.
		vials := batch5cStorageOf(p).vials
		if op >= 1 && op <= 8 {
			s.batch5cWithdrawRequest(p, op, vials, vials, func(amount int) {
				s.batch5cWithdrawVials(p, amount)
			})
		}
		return
	}
	entry := s.potionEntries[index]
	switch part := sub % batch5cCompsPerEntry; {
	case part == batch5cWithdrawSub && op >= 1 && op <= 8:
		size := batch5cSizeOf(p, entry)
		possible := batch5cDosesOf(p, entry) / size
		// All asks for an inventory's worth, so short doses
		// still say so. Notes need no room: there it asks for
		// every vial. At least one, so no vials still says so.
		_, noted := entry.notes[size]
		all := 28
		if inv := p.Inventory(); inv != nil {
			all = inv.Capacity()
		}
		if game.BankWithdrawAsNote(p) && noted {
			all = max(1, batch5cStorageOf(p).vials)
		}
		s.batch5cWithdrawRequest(p, op, all, possible, func(amount int) {
			s.batch5cWithdrawPotions(p, entry, amount)
		})
	case part == batch5cPictureSub && op >= batch5cFirstDoseOp && op <= batch5cFirstDoseOp+3:
		s.batch5cChooseSize(p, entry, op)
	case part == batch5cFavouriteSub && op == 1:
		s.batch5cToggleFavourite(p, entry)
	}
}

// batch5cPotionWidgetAction: the Potion Storage button,
// its items, and the bank's tabs (which leave it).
func (s *batch5cState) batch5cPotionWidgetAction(event *plugins.WidgetActionEvent, packet protocol.WidgetAction) {
	p := event.Player
	if packet.GroupID != game.BankMainInterfaceID {
		return
	}
	widget := int(packet.WidgetID)
	if s.potionTabs >= 0 && widget == s.potionTabs {
		delete(s.viewing, p)
		return
	}
	// Not handled: the bank's own Deposit inventory runs
	// after and banks what is left.
	if s.potionDepositIn >= 0 && widget == s.potionDepositIn {
		if packet.ButtonNum == 1 && s.batch5cPotionRouting(p) {
			s.batch5cPotionDepositInventory(p)
		}
		return
	}
	if !game.BankIsOpen(p) || !s.batch5cPotionUnlocked(p) {
		return
	}
	pending := p.GetEnteredAmountAction()
	if s.potionButton >= 0 && widget == s.potionButton {
		if packet.ButtonNum != 1 {
			return
		}
		event.Handled = true
		s.batch5cOpenPotionStorage(p)
	} else if s.potionItems >= 0 && widget == s.potionItems {
		event.Handled = true
		if s.viewing[p] {
			s.batch5cPotionItemsClick(p, packet.Slot, packet.ButtonNum)
		}
	} else {
		return
	}
	if pending != nil && p.GetEnteredAmountAction() == pending {
		if sender := batch5cSenderOf(p); sender != nil {
			sender.AbortInputPrompt()
		}
	}
}

// BankSettingsPlugin is interface/BankSettings (not
// members upstream: both worlds; potion deposits are
// members-world only inside).
var BankSettingsPlugin = plugins.Plugin{
	Name:        "BankSettings",
	Description: "The bank settings menu: toggles and tab display kept across logins, release all placeholders, bank fillers, deposit locks and potion storage.",
	Members:     false,
	Register: func(api *plugins.Api) {
		batch5c.attach(api)
		for _, setting := range batch5c.bankSaved {
			api.PersistAttribute(setting.attr, 0)
		}
		if len(batch5c.bankSaved) == 0 {
			// Definitions not installed yet: persist by name.
			for _, row := range batch5cBankToggles {
				api.PersistAttribute(batch5cBankAttrPrefix+row[2], 0)
			}
			api.PersistAttribute(batch5cBankAttrPrefix+batch5cTabDisplayRow[2], 0)
			api.PersistAttribute(batch5cBankAttrPrefix+batch5cFillerModeRow[2], 0)
		}
		api.PersistAttribute(batch5cLocksAttr, 0)
		api.PersistAttribute(batch5cIgnoreAttr, 0)
		api.PersistAttribute(batch5cShowOpsAttr, 0)
		api.PersistAttribute(batch5cPotionAttr, batch5cEmptyStorage())
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil {
				return
			}
			batch5c.batch5cRestoreSettings(event.Player)
			batch5c.batch5cPotionSendAll(event.Player)
			batch5c.batch5cSendLocks(event.Player)
		})
		api.OnCustomEvent("player:widget-action", func(payload any) {
			event, packet, ok := batch5cWidgetPacket(payload)
			if !ok {
				return
			}
			// Upstream registration order: BankSettings menu,
			// then PotionStorage, then DepositLocks; all three
			// run whether or not an earlier one claimed it.
			batch5c.batch5cMenuClick(event, packet)
			batch5c.batch5cPotionWidgetAction(event, packet)
			batch5c.batch5cLockWidgetAction(event, packet)
		})
		api.OnCustomEvent(game.BankItemOpEventName, batch5c.batch5cFillerOp)
		api.OnCustomEvent(game.BankInventoryOpEventName, batch5c.batch5cPotionDepositOp)
		api.OnCustomEvent(game.BankOpenedEventName, func(payload any) {
			switch event := payload.(type) {
			case *game.BankOpenedEvent:
				if event != nil {
					delete(batch5c.viewing, event.Player)
				}
			case game.BankOpenedEvent:
				delete(batch5c.viewing, event.Player)
			}
		})
		api.OnCustomEvent("bank:deposit-locks", batch5c.batch5cAnswerLocks)
		api.OnCustomEvent("bank:set-deposit-locks", batch5c.batch5cSetLocks)
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event == nil {
				return
			}
			delete(batch5c.openPopups, event.Player)
			delete(batch5c.editing, event.Player)
			delete(batch5c.viewing, event.Player)
		})
	},
}

func init() {
	plugins.Register(TaxidermistPlugin)
	plugins.Register(VikingShoutersPlugin)
	plugins.Register(BankSettingsPlugin)
	plugins.Register(BarlakPlugin)
}
