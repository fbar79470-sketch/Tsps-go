// Phase 142 upstream delta batch 4 (worker A): six item
// entries transcribed from tsps-main
// server/plugins/items/*.plugin.js (plus TwinflameStaff's
// combat/elementalspells/Common + SecondSpell sub-units):
// SailorsAmulet, QuartzSceptres, Fishbowl,
// TeleportAnchoringScroll, TwinflameStaff and
// BasaltTeleports. Item/NPC ids are transcribed from
// upstream ItemIdentifiers/NpcIdentifiers; the pet-fish
// sequences and the basalt toggle varbit resolve by gameval
// through SetDefinitionsBatch4A (see the cache leg in
// batch4_a_test.go). No verbatim imports. All six are
// members entries upstream.
//
// Seam census (HEAD b90e8d0): none of the six had Go
// handling. Nearest neighbours do not cover them: batch2_a
// ItemInspects shows the inert sailors' amulet's Inspect
// line only, desert WaterSources fills the empty fishbowl
// (6667 -> 6668) but nothing adds seaweed, empties a bowl
// or plays with a pet fish, smalls prices ancient-sceptre
// repair/locking and godwars/farming name the sceptres as
// protection items but no quartz combines, standardeffects
// already supplies the twinflame staff's fire/water runes
// (30634 only; the 30635/30636 copies are not in its table)
// and autocasting lists no twinflame id (the standard
// selector list applies), and no abyssal-demon teleport,
// elder-chaos-druid pull, basalt teleport or anchoring
// unlock exists. The seams this file uses all exist: named
// and plain item-on-item / item-action hooks, the
// multi-chatbox prompt, double/single item statement and
// player/statement dialogues, persistAttribute,
// onPlayerLogin, onPlayerDealtDamage, onCombatHitResolved,
// the task manager, entered-amount prompts, item meta,
// CheckTeleportReqs/ConfirmTeleport, quest:is-complete
// (game.QuestStateRequest; desert_treasure_ii and
// making_friends_with_my_arm are registered quests) and
// diary:is-complete (answered by achievementdiaries).
//
// Wiring the coordinator must add (pluginwiring, before hub
// load): SetDefinitionsBatch4A(defs) for the pet-fish
// sequences, the basalt toggle varbit and the sailors'
// amulet worn-option params, and SetBatch4ARegion(
// world.RegionManager()) for the anchoring landing tiles.
// Unresolved, those legs fail closed: no pet animation, no
// toggle varbit send, no worn Check, no anchoring
// teleport (the unlock itself still works).
//
// Named gaps, fail-closed or degraded:
//   - No plugin-API onAttackSpeed/onAttackTiming
//     registration, so TwinflameStaff chains
//     game.Hooks.OnAttackSpeed / OnAttackTiming once,
//     preserving any previous hook (the batch2_a
//     ZurielsStaff precedent).
//   - The ElementalSpells entry (Common init, Base/
//     Weakness/Fragments attach) and the SmokeStaves
//     equipment-effects entry (the twinflame 10% standard
//     accuracy/damage) are separate upstream entries, not
//     this slice, and stay unported. The weakness read
//     here still emits elemental-spells:element /
//     elemental-spells:weakness (typed) and honours
//     mutations, so that entry can answer later; until
//     then the NPC definition's weakness stands alone and
//     no weakness max-hit/accuracy bonus applies.
//   - ElderChaosDruid is unported in Go, so nothing emits
//     combat:npc-teleports-player yet; the block handler
//     below answers the typed and map shapes when it
//     lands. RoyalTitans likewise does not emit
//     twinflame:weakness yet, so the wall-Blast leg is
//     inert until it does (the request is still emitted).
//   - No custom TeleportType in Go, so the basalt landing
//     is a scheduled task carrying the captured
//     presentation (the batch2_a TeleportSpheres
//     precedent); the start animation plays at LOW
//     priority (PerformAnimation has no priority form),
//     not upstream's HIGH. No busy varbit, as upstream.
//   - Go items are values, so the sailors' amulet charge
//     prompt re-locates the amulet by slot, then worn
//     slot, then a same-id/same-charges inventory copy,
//     instead of upstream's object identity; a second
//     identical amulet could take the charges.
//   - The second spell's impact graphic queues beside the
//     first hit's already-queued graphic; upstream's
//     replaces it. Both are delayed to their projectile
//     ends, so the second still lands a tick later.
package upstreamdelta

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (worker A batch 4; batch4a-prefixed) ---

// Batch4ARegion is the region-collision surface the
// anchoring landing tiles read (upstream
// core.RegionManager.canMove). The world's
// *game.RegionManager satisfies it directly.
type Batch4ARegion interface {
	CanMoveInArea(startX, startY, endX, endY, level, xLength, yLength int, area *game.PrivateArea) bool
}

type batch4aState struct {
	api    *plugins.Api
	emit   func(name string, payload any)
	prompt func(player *game.Player, title string, pairs ...any) bool
	tasks  func() *game.TaskManager
	defs   *cache.CacheDefinitions
	region Batch4ARegion

	// Cache-resolved ids; -1 = unresolved (fail closed).
	fishSeqs          map[string]int
	basaltToggleVarID int

	// Twinflame swap/second-spell bookkeeping.
	swaps          map[*game.Player]game.CombatSpell
	secondLaunched map[*game.PendingHit]bool
	secondHits     map[*game.PendingHit]bool
	twinflameOnce  sync.Once

	// Test seams; nil means the live route.
	scheduleFn   func(delay int, fn func()) bool
	randIntFn    func(n int) int
	runeBypassFn func(player *game.Player, spellID, runeID int) bool
	runeSourceFn func(player *game.Player, items []game.Item) bool
	addHitFn     func(hit *game.PendingHit)
}

func newBatch4aState() *batch4aState {
	return &batch4aState{
		fishSeqs:          map[string]int{},
		basaltToggleVarID: -1,
		swaps:             map[*game.Player]game.CombatSpell{},
		secondLaunched:    map[*game.PendingHit]bool{},
		secondHits:        map[*game.PendingHit]bool{},
	}
}

var batch4a = newBatch4aState()

func (s *batch4aState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.prompt = api.SendMultiChatboxPrompt
	s.tasks = api.GetTaskManager
}

func (s *batch4aState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// emitPlayerEvent is game.emitPlayerEvent's content form:
// the player's own emit sink when installed, else the api
// emit (both reach the hub's custom-event listeners).
func (s *batch4aState) emitPlayerEvent(p *game.Player, name string, payload any) {
	if p != nil && p.EmitCustomEvent != nil {
		p.EmitCustomEvent(name, payload)
		return
	}
	s.emitEvent(name, payload)
}

// SetDefinitionsBatch4A installs the cache definitions and
// resolves the gamevals this file needs (pet-fish
// sequences, basalt toggle varbit). The coordinator wiring
// must call it before hub load (the SetDefinitionsBatch3C
// precedent); unresolved legs stay inert.
func SetDefinitionsBatch4A(defs *cache.CacheDefinitions) {
	batch4a.defs = defs
	batch4a.resolveIDs()
}

func (s *batch4aState) resolveIDs() {
	s.fishSeqs = map[string]int{}
	s.basaltToggleVarID = -1
	if s.defs == nil {
		return
	}
	for _, fish := range []string{"blue", "green", "spine"} {
		for _, action := range []string{"talk_to", "play_with", "feed"} {
			name := "human_" + action + "_pet_fish_" + fish
			if id, ok, err := s.defs.GetSeqId(name); err == nil && ok {
				s.fishSeqs[name] = id
			}
		}
	}
	if id, ok, err := s.defs.GetVarbitId("my2arm_stronghold_tele_toggle"); err == nil && ok {
		s.basaltToggleVarID = id
	}
}

// SetBatch4ARegion installs the region-collision surface
// (upstream core.RegionManager). The coordinator wiring
// must call it before hub load; until then anchoring
// teleports fail closed (no landing tiles).
func SetBatch4ARegion(region Batch4ARegion) {
	batch4a.region = region
}

// batch4aScheduleOnce runs fn after delay ticks through
// the task manager. False when no scheduler is available
// (fail closed: nothing is consumed on that path).
func (s *batch4aState) batch4aScheduleOnce(delay int, fn func()) bool {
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
	manager.Schedule(game.NewTask(delay, func(int64) bool {
		fn()
		return true
	}))
	return true
}

func (s *batch4aState) batch4aCanSchedule() bool {
	if s.scheduleFn != nil {
		return true
	}
	return s.tasks != nil && s.tasks() != nil
}

// batch4aRandInt is Misc.getRandom(n-1): 0..n-1.
func (s *batch4aState) batch4aRandInt(n int) int {
	if n <= 0 {
		return 0
	}
	if s.randIntFn != nil {
		return s.randIntFn(n)
	}
	return rand.IntN(n)
}

func batch4aUnnoted() *plugins.ItemUseFilter {
	noted := false
	return &plugins.ItemUseFilter{Noted: &noted}
}

// batch4aSlotHolds reports whether inventory slot holds id
// with a positive amount.
func batch4aSlotHolds(p *game.Player, slot, id int) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	held := p.Inventory().ItemAt(slot)
	return held.ID() == id && held.Amount() > 0
}

// batch4aFirstSlot is the first inventory slot holding id,
// or -1.
func batch4aFirstSlot(p *game.Player, id int) int {
	if p == nil || p.Inventory() == nil {
		return -1
	}
	for slot, item := range p.Inventory().Items() {
		if item.ID() == id && item.Amount() > 0 {
			return slot
		}
	}
	return -1
}

// batch4aItemBox opens the object box beside itemID with
// text, then End.
func batch4aItemBox(p *game.Player, itemID int, text string) {
	if p == nil {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, itemID, text)).
			Add(game.NewEndDialogue(1)))
		return
	}
	game.SendItemStatementDialogue(p, itemID, text)
}

// batch4aItemBoxOnly is the single object box with no End
// (the anchoring scroll, twinflame creation and sailors'
// amulet chains upstream).
func batch4aItemBoxOnly(p *game.Player, itemID int, text string) {
	if p == nil {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, itemID, text)))
		return
	}
	game.SendItemStatementDialogue(p, itemID, text)
}

// batch4aConfirmBox is the two-item warning box whose
// continue runs next (upstream DoubleItemStatementDialogue
// + ActionDialogue showing the multi-chatbox prompt).
func batch4aConfirmBox(p *game.Player, firstID, secondID int, text string, next func()) {
	if p == nil {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewDoubleItemStatementDialogue(0, firstID, secondID, text)).
			Add(game.NewActionDialogue(1, game.DialogueActionFunc(next))))
		return
	}
	game.SendDoubleItemStatementDialogue(p, firstID, secondID, text)
}

// batch4aCloseChatbox is upstream
// player.getPacketSender().sendInterfaceRemoval().
func batch4aCloseChatbox(p *game.Player) {
	if p == nil {
		return
	}
	if sender, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok && p.Session != nil {
		sender.SendInterfaceRemoval()
	}
}

// batch4aOptionAction adapts an option pick; the resume
// path delivers the 1-based child index.
type batch4aOptionAction struct {
	pick func(option int)
}

func (a batch4aOptionAction) ExecuteOption(option game.DialogueOption) {
	if a.pick != nil {
		a.pick(int(option))
	}
}

// batch4aQuestComplete is the "quest:is-complete" query,
// fail-closed unanswered.
func (s *batch4aState) batch4aQuestComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	s.emitEvent("quest:is-complete", request)
	return request.Complete
}

func init() {
	plugins.Register(SailorsAmuletPlugin)
	plugins.Register(QuartzSceptresPlugin)
	plugins.Register(FishbowlPlugin)
	plugins.Register(TeleportAnchoringScrollPlugin)
	plugins.Register(TwinflameStaffPlugin)
	plugins.Register(BasaltTeleportsPlugin)
}

// --- SailorsAmulet -------------------------------------------------

const (
	batch4aSailorsAmuletID      = 32399 // Sailors' amulet
	batch4aSailorsAmuletInertID = 32398 // Sailors' amulet (inert)
	batch4aLawRuneID            = 563   // Law rune
	batch4aWaterRuneID          = 555   // Water rune

	batch4aSailorsMaxCharges     = 10000
	batch4aSailorsPerSet         = 10
	batch4aSailorsWaterPerSet    = 10
	batch4aSailorsLawPerSet      = 1
	batch4aSailorsChargesKey     = "sailors-amulet:charges"
	batch4aSailorsChargeSound    = 30
	batch4aSailorsWornParam      = 451
	batch4aSailorsFirstWornClick = 2
)

// SailorsAmuletPlugin is the SailorsAmulet entry (members).
var SailorsAmuletPlugin = plugins.Plugin{
	Name:        "SailorsAmulet",
	Description: "Charges the sailors' amulet with law and water runes, ten charges for one law and ten water runes, up to 10,000, and Check shows its charges.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4a.attach(api)
		api.OnItemAction(batch4a.batch4aSailorsItemAction)
		// The named Check covers an inventory click whose
		// packet carried no option (named matching derives
		// it from the click type); the plain hook above
		// covers the worn option through the cache params.
		// Whichever claims first wins.
		api.OnItemActionNamed("Sailors' amulet",
			map[string]plugins.ItemActionHandler{
				"Check": batch4a.batch4aSailorsCheckAction,
			}, nil)
		api.OnItemOnItem(batch4a.batch4aSailorsChargeWithRunes, nil)
	},
}

// batch4aSailorsCharges is upstream charges: only the
// charged amulet carries a count, clamped to the cap.
func batch4aSailorsCharges(item game.Item) int {
	if item.ID() != batch4aSailorsAmuletID {
		return 0
	}
	raw, ok := item.GetMetaValue(batch4aSailorsChargesKey)
	if !ok {
		return 0
	}
	var saved float64
	if err := json.Unmarshal(raw, &saved); err != nil ||
		math.IsNaN(saved) || math.IsInf(saved, 0) {
		return 0
	}
	value := int(math.Floor(saved))
	if value < 0 {
		return 0
	}
	if value > batch4aSailorsMaxCharges {
		return batch4aSailorsMaxCharges
	}
	return value
}

// batch4aFormatCount is toLocaleString("en-US").
func batch4aFormatCount(count int) string {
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

func batch4aSailorsPlural(count int) string {
	if count == 1 {
		return batch4aFormatCount(count) + " charge"
	}
	return batch4aFormatCount(count) + " charges"
}

// batch4aAmuletRef locates the amulet a charge prompt was
// opened for: its inventory slot, id and charge count.
type batch4aAmuletRef struct {
	slot    int
	itemID  int
	charges int
}

// batch4aLocateAmulet re-reads the amulet at ref (upstream
// held(): still in the inventory or equipment). The
// original slot first, then the worn slot, then any
// inventory copy with the same id and charges. The second
// return is the worn flag; the third the slot found.
func batch4aLocateAmulet(p *game.Player, ref batch4aAmuletRef) (game.Item, bool, int, bool) {
	if p == nil {
		return game.NewItem(-1, 0), false, -1, false
	}
	matches := func(item game.Item) bool {
		return item.ID() == ref.itemID && item.IsValid() &&
			batch4aSailorsCharges(item) == ref.charges
	}
	if p.Inventory() != nil {
		if item := p.Inventory().ItemAt(ref.slot); matches(item) {
			return item, false, ref.slot, true
		}
	}
	if p.Equipment() != nil {
		if item := p.Equipment().ItemAt(game.AmuletSlot); matches(item) {
			return item, true, game.AmuletSlot, true
		}
	}
	if p.Inventory() != nil {
		for slot, item := range p.Inventory().Items() {
			if matches(item) {
				return item, false, slot, true
			}
		}
	}
	return game.NewItem(-1, 0), false, -1, false
}

// batch4aSailorsChargeable is upstream chargeable: the
// most charges the carried runes and the room left allow,
// in whole sets of ten. Inventory runes only.
func batch4aSailorsChargeable(p *game.Player, amulet game.Item) int {
	if p == nil || p.Inventory() == nil {
		return 0
	}
	sets := min(
		p.Inventory().GetAmount(batch4aLawRuneID)/batch4aSailorsLawPerSet,
		p.Inventory().GetAmount(batch4aWaterRuneID)/batch4aSailorsWaterPerSet,
		(batch4aSailorsMaxCharges-batch4aSailorsCharges(amulet))/batch4aSailorsPerSet,
	)
	if sets < 0 {
		sets = 0
	}
	return sets * batch4aSailorsPerSet
}

// batch4aSailorsAddCharges is upstream addCharges: the
// requested amount rounds down to whole sets, capped by
// what is chargeable now.
func (s *batch4aState) batch4aSailorsAddCharges(p *game.Player, ref batch4aAmuletRef, requested int) {
	amulet, worn, slot, ok := batch4aLocateAmulet(p, ref)
	if !ok || p.Inventory() == nil {
		return
	}
	wanted := requested
	if wanted < 0 {
		wanted = 0
	}
	sets := min(wanted, batch4aSailorsChargeable(p, amulet)) / batch4aSailorsPerSet
	if sets <= 0 {
		return
	}
	amount := sets * batch4aSailorsPerSet
	total := batch4aSailorsCharges(amulet) + amount
	p.Inventory().DeleteNumber(batch4aLawRuneID, sets*batch4aSailorsLawPerSet)
	p.Inventory().DeleteNumber(batch4aWaterRuneID, sets*batch4aSailorsWaterPerSet)
	amulet.SetID(batch4aSailorsAmuletID)
	amulet.SetMetaValue(batch4aSailorsChargesKey,
		json.RawMessage(strconv.Itoa(total)))
	if worn {
		if p.Equipment() != nil {
			p.Equipment().SetItem(slot, amulet)
		}
	} else {
		p.Inventory().SetItem(slot, amulet)
	}
	p.Inventory().RefreshItems()
	if p.Equipment() != nil {
		p.Equipment().RefreshItems()
	}
	// Upstream sendSound(30, 100, 0): volume 100, delay 0.
	game.SendSoundEffect(p, batch4aSailorsChargeSound, 1, 0, 100)
	text := fmt.Sprintf("You add %s to your amulet. It now has %s.",
		batch4aSailorsPlural(amount), batch4aSailorsPlural(total))
	batch4aItemBoxOnly(p, batch4aSailorsAmuletID,
		strings.Join(game.WrapDialogueText(text, 53), "<br>"))
}

// batch4aSailorsCharge is upstream charge: the refusals,
// then the enter-amount prompt.
func (s *batch4aState) batch4aSailorsCharge(p *game.Player, ref batch4aAmuletRef) {
	amulet, _, _, ok := batch4aLocateAmulet(p, ref)
	if !ok {
		return
	}
	if batch4aSailorsCharges(amulet) >= batch4aSailorsMaxCharges {
		p.SendMessage("Your amulet can't hold any more charges.")
		return
	}
	most := batch4aSailorsChargeable(p, amulet)
	if most <= 0 {
		p.SendMessage(fmt.Sprintf(
			"You need at least %d law rune and %d water runes to charge the amulet.",
			batch4aSailorsLawPerSet, batch4aSailorsWaterPerSet))
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) {
			s.batch4aSailorsAddCharges(p, ref, amount)
		},
	})
	if p.Session != nil {
		if sender, ok := p.Session.(interface {
			SendClientScript(int, ...game.ClientScriptArg)
		}); ok {
			sender.SendClientScript(108, game.ClientScriptString(
				fmt.Sprintf("How many charges would you like to add? (%d - %s)",
					batch4aSailorsPerSet, batch4aFormatCount(most))))
		}
	}
}

func batch4aIsSailorsAmulet(id int) bool {
	return id == batch4aSailorsAmuletID || id == batch4aSailorsAmuletInertID
}

// batch4aSailorsChargeWithRunes is upstream
// chargeWithRunes: a law or water rune on the amulet,
// inert or charged, either way round.
func (s *batch4aState) batch4aSailorsChargeWithRunes(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	var ref batch4aAmuletRef
	var otherID int
	switch {
	case batch4aIsSailorsAmulet(event.UsedItemID):
		ref = batch4aAmuletRef{slot: event.UsedItemSlot, itemID: event.UsedItemID,
			charges: batch4aSailorsCharges(event.UsedItem)}
		otherID = event.UsedWithItemID
	case batch4aIsSailorsAmulet(event.UsedWithItemID):
		ref = batch4aAmuletRef{slot: event.UsedWithItemSlot, itemID: event.UsedWithItemID,
			charges: batch4aSailorsCharges(event.UsedWithItem)}
		otherID = event.UsedItemID
	default:
		return
	}
	if otherID != batch4aLawRuneID && otherID != batch4aWaterRuneID {
		return
	}
	event.Handled = true
	s.batch4aSailorsCharge(event.Player, ref)
}

// batch4aSailorsCheck is upstream check.
func batch4aSailorsCheck(p *game.Player, amulet game.Item) {
	p.SendMessage(fmt.Sprintf("The amulet has %s.",
		batch4aSailorsPlural(batch4aSailorsCharges(amulet))))
}

// batch4aSailorsActionItem reads the clicked amulet: the
// worn slot on the equipment interface, else the
// inventory slot.
func batch4aSailorsActionItem(event *plugins.PluginItemActionEvent) (game.Item, bool) {
	p := event.Player
	if event.InterfaceID == game.EquipmentInventoryInterfaceID {
		if p.Equipment() == nil {
			return game.NewItem(-1, 0), false
		}
		item := p.Equipment().ItemAt(event.Slot)
		return item, item.ID() == event.ItemID && item.IsValid()
	}
	if p.Inventory() == nil {
		return game.NewItem(-1, 0), false
	}
	item := p.Inventory().ItemAt(event.Slot)
	return item, item.ID() == event.ItemID && item.IsValid()
}

func (s *batch4aState) batch4aSailorsCheckAction(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ItemID != batch4aSailorsAmuletID {
		return false
	}
	amulet, ok := batch4aSailorsActionItem(event)
	if !ok {
		return false
	}
	batch4aSailorsCheck(event.Player, amulet)
	return true
}

// batch4aSailorsItemAction is upstream itemAction: Check
// on the charged amulet, the worn option read from the
// cache params (451 + click - 2) when the packet carried
// no option.
func (s *batch4aState) batch4aSailorsItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.Handled ||
		event.ItemID != batch4aSailorsAmuletID {
		return
	}
	option := event.Option
	if option == "" &&
		event.InterfaceID == game.EquipmentInventoryInterfaceID &&
		event.ClickType >= batch4aSailorsFirstWornClick &&
		s.defs != nil {
		if obj := s.defs.GetItem(event.ItemID); obj != nil {
			if value, ok := obj.Params[batch4aSailorsWornParam+
				event.ClickType-batch4aSailorsFirstWornClick]; ok {
				option = fmt.Sprintf("%v", value)
			}
		}
	}
	if !strings.EqualFold(option, "check") {
		return
	}
	amulet, ok := batch4aSailorsActionItem(event)
	if !ok {
		return
	}
	batch4aSailorsCheck(event.Player, amulet)
	event.Handled = true
}

// --- QuartzSceptres ------------------------------------------------

const (
	batch4aAncientSceptreID   = 27624 // Ancient sceptre
	batch4aQuartzAnim         = 10096
	batch4aQuartzGraphic      = 759
	batch4aQuartzSound        = 140
	batch4aQuartzNoSpace      = "You don't have enough inventory space to dismantle your sceptre."
	batch4aQuartzQuestKey     = "desert_treasure_ii"
	batch4aAncientSceptreName = "Ancient sceptre"
)

// batch4aQuartzes is upstream QUARTZES: each quartz and
// the sceptre it makes (the unlocked _2 forms).
var batch4aQuartzes = []struct {
	quartzID    int
	sceptreID   int
	quartzName  string
	sceptreName string
}{
	{28268, 28260, "Blood quartz", "Blood ancient sceptre"},
	{28270, 28262, "Ice quartz", "Ice ancient sceptre"},
	{28274, 28264, "Smoke quartz", "Smoke ancient sceptre"},
	{28272, 28266, "Shadow quartz", "Shadow ancient sceptre"},
}

// QuartzSceptresPlugin is the QuartzSceptres entry
// (members).
var QuartzSceptresPlugin = plugins.Plugin{
	Name:        "QuartzSceptres",
	Description: "Desert Treasure II quartzes: combine a blood, ice, smoke or shadow quartz with the ancient sceptre, and dismantle the upgraded sceptre back.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4a.attach(api)
		for _, entry := range batch4aQuartzes {
			api.OnItemOnItemNamed(entry.quartzName, batch4aAncientSceptreName,
				batch4a.batch4aQuartzCombine, batch4aUnnoted())
			api.OnItemActionNamed(entry.sceptreName,
				map[string]plugins.ItemActionHandler{
					"Dismantle": batch4a.batch4aQuartzDismantle,
				}, nil)
		}
	},
}

// batch4aQuartzHeldSlot is upstream heldSlot: the clicked
// slot if it still holds id, else the first slot with id.
func batch4aQuartzHeldSlot(p *game.Player, slot, id int) int {
	if batch4aSlotHolds(p, slot, id) {
		return slot
	}
	return batch4aFirstSlot(p, id)
}

// batch4aQuartzCombineNow is upstream combineNow: the new
// sceptre takes the quartz's slot, the sceptre's slot
// empties, with the sequence, spotanim, sound and box.
func (s *batch4aState) batch4aQuartzCombineNow(p *game.Player, recipe int, quartzSlot, sceptreSlot int) {
	entry := batch4aQuartzes[recipe]
	quartzSlot = batch4aQuartzHeldSlot(p, quartzSlot, entry.quartzID)
	sceptreSlot = batch4aQuartzHeldSlot(p, sceptreSlot, batch4aAncientSceptreID)
	if quartzSlot < 0 || sceptreSlot < 0 || p.Inventory() == nil {
		return
	}
	p.Inventory().DeleteAtSlot(sceptreSlot, 1, false)
	p.Inventory().SetItem(quartzSlot, game.NewItem(entry.sceptreID, 1))
	p.Inventory().RefreshItems()
	p.PerformAnimation(batch4aQuartzAnim, 0)
	p.PerformGraphic(batch4aQuartzGraphic, 0, 0)
	game.SendSoundEffect(p, batch4aQuartzSound, 1, 0, 255)
	batch4aItemBox(p, entry.sceptreID, fmt.Sprintf(
		"You successfully combine the %s and %s to create a %s.",
		entry.quartzName, batch4aAncientSceptreName, entry.sceptreName))
}

// batch4aQuartzCombine is upstream combine: only the plain
// Ancient sceptre takes a quartz, and only after Desert
// Treasure II; otherwise the pair falls through unhandled.
func (s *batch4aState) batch4aQuartzCombine(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	sceptreFirst := event.UsedItemID == batch4aAncientSceptreID
	quartzID, otherID := event.UsedItemID, event.UsedWithItemID
	quartzSlot, sceptreSlot := event.UsedItemSlot, event.UsedWithItemSlot
	if sceptreFirst {
		quartzID, otherID = event.UsedWithItemID, event.UsedItemID
		quartzSlot, sceptreSlot = event.UsedWithItemSlot, event.UsedItemSlot
	}
	recipe := -1
	for i, entry := range batch4aQuartzes {
		if entry.quartzID == quartzID {
			recipe = i
		}
	}
	if recipe < 0 || otherID != batch4aAncientSceptreID {
		return false
	}
	p := event.Player
	if !s.batch4aQuestComplete(p, batch4aQuartzQuestKey) {
		return false
	}
	entry := batch4aQuartzes[recipe]
	parts := entry.quartzName + " and " + batch4aAncientSceptreName
	batch4aConfirmBox(p, entry.quartzID, batch4aAncientSceptreID,
		fmt.Sprintf("Are you sure you wish to combine the %s to create a %s?",
			parts, entry.sceptreName),
		func() {
			if s.prompt == nil {
				return
			}
			s.prompt(p, "Combine the "+parts+"?",
				"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
					s.batch4aQuartzCombineNow(p, recipe, quartzSlot, sceptreSlot)
				}),
				"No.", plugins.PromptCallback(func(*game.Player, int, string) {}))
		})
	return true
}

// batch4aQuartzDismantle is upstream dismantle: the
// ancient sceptre keeps the slot, the quartz takes a free
// one, and nothing is said.
func (s *batch4aState) batch4aQuartzDismantle(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	recipe := -1
	for i, entry := range batch4aQuartzes {
		if entry.sceptreID == event.ItemID {
			recipe = i
		}
	}
	if recipe < 0 {
		return false
	}
	p := event.Player
	if p.Inventory() == nil {
		return true
	}
	slot := batch4aQuartzHeldSlot(p, event.Slot, event.ItemID)
	if slot < 0 {
		return true
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage(batch4aQuartzNoSpace)
		return true
	}
	p.Inventory().SetItem(slot, game.NewItem(batch4aAncientSceptreID, 1))
	p.Inventory().Add(game.NewItem(batch4aQuartzes[recipe].quartzID, 1), false)
	p.Inventory().RefreshItems()
	return true
}

// --- Fishbowl ------------------------------------------------------

const (
	batch4aEmptyFishbowlID   = 6667 // Empty fishbowl
	batch4aFishbowlWaterID   = 6668 // Fishbowl (water)
	batch4aFishbowlSeaweedID = 6669 // Fishbowl (seaweed)
	batch4aSeaweedID         = 401  // Seaweed
	batch4aFishFoodID        = 272  // Fish food

	batch4aFishTalkLine      = "Good fish. Just keep swimming...swimming...swimming..."
	batch4aFishTalkStatement = "The fish swims. It is clearly an obedient fish."
	batch4aFishPlayLine      = "Jump! Come on fishy, jump!"
	batch4aFishPlayStatement = "The fish bumps into the side of the fishbowl. Then it swims some more."
	batch4aFishPlayFollowUp  = "Good fish..."
	batch4aFishUseOnMessage  = "Your fish looks at you strangely. You get the feeling this will not work."
	batch4aFishFeedMessage   = "You feed your fish."
	batch4aFishNoFoodMessage = "You don't have any fish food."
)

// batch4aPetFish is upstream petFish: each pet fish bowl
// and the suffix of its cache sequences.
func batch4aPetFish(itemID int) string {
	switch itemID {
	case 6670: // Fishbowl (bluefish)
		return "blue"
	case 6671: // Fishbowl (greenfish)
		return "green"
	case 6672: // Fishbowl (spinefish)
		return "spine"
	}
	return ""
}

// FishbowlPlugin is the Fishbowl entry (members).
var FishbowlPlugin = plugins.Plugin{
	Name:        "Fishbowl",
	Description: "Fishbowls: seaweed on a bowl of water, Empty, and a pet fish's Talk-At, Play-With and Feed.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4a.attach(api)
		api.OnItemOnItemNamed("Seaweed", "Fishbowl",
			batch4a.batch4aSeaweedOnBowl, batch4aUnnoted())
		api.OnItemOnItem(batch4a.batch4aItemOnPetFish, nil)
		api.OnItemActionNamed("Fishbowl",
			map[string]plugins.ItemActionHandler{
				"Empty":     batch4a.batch4aFishbowlEmpty,
				"Talk-At":   batch4a.batch4aFishTalkAt,
				"Play-With": batch4a.batch4aFishPlayWith,
				"Feed":      batch4a.batch4aFishFeed,
			}, nil)
	},
}

// batch4aSeaweedOnBowl is upstream seaweedOnBowl: one
// seaweed into a fishbowl of water, silently.
func (s *batch4aState) batch4aSeaweedOnBowl(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	var bowlSlot, weedSlot int
	switch {
	case event.UsedItemID == batch4aSeaweedID &&
		event.UsedWithItemID == batch4aFishbowlWaterID:
		weedSlot, bowlSlot = event.UsedItemSlot, event.UsedWithItemSlot
	case event.UsedItemID == batch4aFishbowlWaterID &&
		event.UsedWithItemID == batch4aSeaweedID:
		bowlSlot, weedSlot = event.UsedItemSlot, event.UsedWithItemSlot
	default:
		return false
	}
	p := event.Player
	if !batch4aSlotHolds(p, weedSlot, batch4aSeaweedID) ||
		!batch4aSlotHolds(p, bowlSlot, batch4aFishbowlWaterID) {
		return false
	}
	p.Inventory().SetItem(weedSlot, game.NewItem(-1, 0))
	p.Inventory().SetItem(bowlSlot, game.NewItem(batch4aFishbowlSeaweedID, 1))
	p.Inventory().RefreshItems()
	return true
}

// batch4aFishbowlEmpty is upstream empty: a bowl of water,
// with or without seaweed, leaves the empty bowl (the
// seaweed is lost, as the water is).
func (s *batch4aState) batch4aFishbowlEmpty(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ItemID != batch4aFishbowlWaterID &&
		event.ItemID != batch4aFishbowlSeaweedID {
		return false
	}
	p := event.Player
	if !batch4aSlotHolds(p, event.Slot, event.ItemID) {
		return false
	}
	p.Inventory().SetItem(event.Slot, game.NewItem(batch4aEmptyFishbowlID, 1))
	p.Inventory().RefreshItems()
	return true
}

// batch4aFishAnimate is upstream animate: the fish's own
// cache sequence for the action, when it resolved.
func (s *batch4aState) batch4aFishAnimate(p *game.Player, action, fish string) {
	if seq, ok := s.fishSeqs["human_"+action+"_pet_fish_"+fish]; ok && seq >= 0 {
		p.PerformAnimation(seq, 0)
	}
}

// batch4aFishTalkAt is upstream talkAt.
func (s *batch4aState) batch4aFishTalkAt(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	fish := batch4aPetFish(event.ItemID)
	if fish == "" {
		return false
	}
	p := event.Player
	manager := p.GetDialogueManager()
	if manager == nil {
		return false
	}
	s.batch4aFishAnimate(p, "talk_to", fish)
	manager.StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewPlayerDialogue(0, batch4aFishTalkLine)).
		Add(game.NewStatementDialogue(1, batch4aFishTalkStatement)).
		Add(game.NewEndDialogue(2)))
	return true
}

// batch4aFishPlayWith is upstream playWith.
func (s *batch4aState) batch4aFishPlayWith(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	fish := batch4aPetFish(event.ItemID)
	if fish == "" {
		return false
	}
	p := event.Player
	manager := p.GetDialogueManager()
	if manager == nil {
		return false
	}
	s.batch4aFishAnimate(p, "play_with", fish)
	manager.StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewPlayerDialogue(0, batch4aFishPlayLine)).
		Add(game.NewStatementDialogue(1, batch4aFishPlayStatement)).
		Add(game.NewPlayerDialogue(2, batch4aFishPlayFollowUp)).
		Add(game.NewEndDialogue(3)))
	return true
}

// batch4aFishFeed is upstream feed: one fish food used up
// per feed, with the feeding animation.
func (s *batch4aState) batch4aFishFeed(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	fish := batch4aPetFish(event.ItemID)
	if fish == "" {
		return false
	}
	p := event.Player
	if p.Inventory() == nil || p.Inventory().GetAmount(batch4aFishFoodID) <= 0 {
		p.SendMessage(batch4aFishNoFoodMessage)
		return true
	}
	p.Inventory().DeleteNumber(batch4aFishFoodID, 1)
	s.batch4aFishAnimate(p, "feed", fish)
	p.SendMessage(batch4aFishFeedMessage)
	return true
}

// batch4aItemOnPetFish is upstream itemOnPetFish: any item
// used on a pet fish's bowl. The bowl used on another item
// keeps the default reply.
func (s *batch4aState) batch4aItemOnPetFish(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if batch4aPetFish(event.UsedWithItemID) == "" {
		return
	}
	event.Player.SendMessage(batch4aFishUseOnMessage)
	event.Handled = true
}

// --- TeleportAnchoringScroll ---------------------------------------

const (
	batch4aAnchoringAttr      = "teleport-anchoring:unlocked"
	batch4aAnchoringVarbit    = 10672
	batch4aAnchoringScrollID  = 29455 // Teleport anchoring scroll
	batch4aAnchoringIntro     = "You can make out some faded words on the ancient<br>parchment, revealing the secrets of teleport negation.<br>Would you like to absorb their power?"
	batch4aAnchoringRepeat    = "You can make out some faded words on the ancient<br>parchment, but there's nothing more for you to learn."
	batch4aAnchoringComplete  = "You study the scroll and become immune to the Abyssal demon and Elder Chaos druid teleportation attacks."
	batch4aAnchoringTitle     = "This will consume the scroll."
	batch4aAnchoringYes       = "Become immune to the Abyssal demon and <br>Elder Chaos druid teleportation attacks."
	batch4aAnchoringNo        = "Cancel"
	batch4aAnchoringMaxDist   = 20
	batch4aAnchoringChatbox   = 219
	batch4aAnchoringReadAnim  = 7403
	batch4aAnchoringReadSound = 2655
	batch4aAnchoringDemonAnim = 2309
	batch4aAnchoringGraphic   = 409
	batch4aElderChaosDruidID  = 6607 // Elder Chaos druid
	batch4aElderChaosDruid2ID = 7995 // Elder Chaos druid
)

// batch4aAbyssalIDs is upstream ABYSSAL_IDS.
var batch4aAbyssalIDs = map[int]bool{
	415: true, 416: true, 7241: true, 11239: true,
	14174: true, 14175: true, 12581: true,
}

// Batch4ATeleportAnchoringLearntEvent is the
// "teleport-anchoring:learnt" payload ({ player }
// upstream). No Go listener yet.
type Batch4ATeleportAnchoringLearntEvent struct {
	Player *game.Player
}

// Batch4ANpcTeleportsPlayerEvent is the
// "combat:npc-teleports-player" payload ({ npc, player,
// blocked } upstream): a listener sets Blocked to stop
// the pull.
type Batch4ANpcTeleportsPlayerEvent struct {
	NPC     *game.NPC
	Player  *game.Player
	Blocked bool
}

// TeleportAnchoringScrollPlugin is the
// TeleportAnchoringScroll entry (members).
var TeleportAnchoringScrollPlugin = plugins.Plugin{
	Name:        "TeleportAnchoringScroll",
	Description: "Read the teleport anchoring scroll to unlock protection from Abyssal demon and Elder Chaos druid player teleports.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4a.attach(api)
		api.PersistAttribute(batch4aAnchoringAttr, false)
		api.OnItemActionNamed("Teleport anchoring scroll",
			map[string]plugins.ItemActionHandler{
				"Read": batch4a.batch4aAnchoringRead,
			}, nil)
		api.OnPlayerLogin(batch4a.batch4aAnchoringLogin)
		api.OnCombatHitResolved(batch4a.batch4aAnchoringHitResolved)
		api.OnCustomEvent("combat:npc-teleports-player",
			batch4a.batch4aAnchoringBlockDruidPull)
	},
}

func batch4aAnchoringUnlocked(p *game.Player) bool {
	return p != nil && p.GetAttribute(batch4aAnchoringAttr) == true
}

// batch4aAnchoringSync is upstream sync.
func batch4aAnchoringSync(p *game.Player) {
	value := 0
	if batch4aAnchoringUnlocked(p) {
		value = 1
	}
	game.SendVarbit(p, batch4aAnchoringVarbit, value)
}

func (s *batch4aState) batch4aAnchoringLogin(event *plugins.PlayerLoginEvent) {
	if event != nil {
		batch4aAnchoringSync(event.Player)
	}
}

// batch4aAnchoringRead is upstream read: the scroll's box,
// then the consume menu.
func (s *batch4aState) batch4aAnchoringRead(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, slot := event.Player, event.Slot
	if batch4aAnchoringUnlocked(p) {
		batch4aItemBoxOnly(p, batch4aAnchoringScrollID, batch4aAnchoringRepeat)
		return true
	}
	manager := p.GetDialogueManager()
	if manager == nil {
		return false
	}
	action := batch4aOptionAction{pick: func(option int) {
		if option != 1 {
			p.CloseInterface(batch4aAnchoringChatbox)
			return
		}
		if !batch4aSlotHolds(p, slot, batch4aAnchoringScrollID) ||
			batch4aAnchoringUnlocked(p) {
			p.CloseInterface(batch4aAnchoringChatbox)
			return
		}
		manager.Reset()
		p.Inventory().DeleteAtSlot(slot, 1, true)
		p.SetAttribute(batch4aAnchoringAttr, true)
		batch4aAnchoringSync(p)
		p.PerformAnimation(batch4aAnchoringReadAnim, 0)
		game.SendSoundEffect(p, batch4aAnchoringReadSound, 1, 0, 255)
		batch4aItemBoxOnly(p, batch4aAnchoringScrollID, batch4aAnchoringComplete)
		s.emitEvent("teleport-anchoring:learnt",
			&Batch4ATeleportAnchoringLearntEvent{Player: p})
	}}
	manager.StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, batch4aAnchoringScrollID,
			batch4aAnchoringIntro)).
		Add(game.NewOptionDialogue(1, action,
			batch4aAnchoringYes, batch4aAnchoringNo).
			SetTitle(batch4aAnchoringTitle)))
	return true
}

// batch4aMobileSize is upstream sizeOf.
func batch4aMobileSize(m *game.Mobile) int {
	if m == nil {
		return 1
	}
	if npc := m.AsNPC(); npc != nil {
		if size := npc.Size(); size > 1 {
			return size
		}
	}
	return 1
}

// batch4aTowards is upstream towards: -1, 0 or 1, the step
// from a footprint starting at at (size wide) towards one
// at from.
func batch4aTowards(at, size, from, fromSize int) int {
	if at+size-1 < from {
		return 1
	}
	if at > from+fromSize-1 {
		return -1
	}
	return 0
}

// batch4aAnchoringLandingTiles is upstream landingTiles:
// the free tiles touching the anchor's footprint on any
// side, diagonals included, with no wall between the tile
// and the anchor, on the anchor's plane, within the
// 20-tile maximum of the mover's start, and not the tile
// the mover already stands on. No region wired means no
// tiles (fail closed).
func (s *batch4aState) batch4aAnchoringLandingTiles(mover, anchor *game.Mobile) []game.Location {
	if mover == nil || anchor == nil || s.region == nil {
		return nil
	}
	start, base := mover.Location(), anchor.Location()
	if start.Z != base.Z {
		return nil
	}
	size, anchorSize := batch4aMobileSize(mover), batch4aMobileSize(anchor)
	area := mover.PrivateArea()
	var tiles []game.Location
	for x := base.X - size; x <= base.X+anchorSize; x++ {
		for y := base.Y - size; y <= base.Y+anchorSize; y++ {
			dx := batch4aTowards(x, size, base.X, anchorSize)
			dy := batch4aTowards(y, size, base.Y, anchorSize)
			if dx == 0 && dy == 0 {
				continue // overlaps the anchor
			}
			if x == start.X && y == start.Y {
				continue
			}
			if max(absBatch4a(x-start.X), absBatch4a(y-start.Y)) >
				batch4aAnchoringMaxDist {
				continue
			}
			if !s.region.CanMoveInArea(x+dx, y+dy, x, y, base.Z,
				size, size, area) {
				continue
			}
			tiles = append(tiles, game.Location{X: x, Y: y, Z: base.Z})
		}
	}
	return tiles
}

func absBatch4a(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// batch4aAnchoringTeleport is upstream teleport.
func (s *batch4aState) batch4aAnchoringTeleport(mover, anchor *game.Mobile) bool {
	tiles := s.batch4aAnchoringLandingTiles(mover, anchor)
	if len(tiles) == 0 {
		return false
	}
	destination := tiles[s.batch4aRandInt(len(tiles))%len(tiles)]
	mover.PerformGraphic(batch4aAnchoringGraphic, 0, 0)
	mover.SetLocation(destination)
	return true
}

// batch4aAnchoringHitResolved is upstream onHitResolved:
// an accurate player hit on an abyssal demon first rolls
// the demon's self-teleport at 1/6; only if that fails
// does it roll the player's teleport at 1/3, which the
// unlock blocks.
func (s *batch4aState) batch4aAnchoringHitResolved(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	demon := event.Target.AsNPC()
	hit, ok := event.Hit.(*game.PendingHit)
	if attacker == nil || demon == nil || !ok || hit == nil ||
		!hit.IsAccurate() {
		return
	}
	if !batch4aAbyssalIDs[demon.ContentID()] {
		return
	}
	if s.batch4aRandInt(6) == 0 {
		event.Target.PerformAnimation(batch4aAnchoringDemonAnim, 0)
		s.batch4aAnchoringTeleport(event.Target, event.Attacker)
		return
	}
	if s.batch4aRandInt(3) != 0 || batch4aAnchoringUnlocked(attacker) {
		return
	}
	event.Target.PerformAnimation(batch4aAnchoringDemonAnim, 0)
	if s.batch4aAnchoringTeleport(event.Attacker, event.Target) {
		if combat := attacker.GetCombat(); combat != nil {
			combat.Reset()
		}
	}
}

// batch4aAnchoringBlockDruidPull is upstream
// blockDruidPull: the elder chaos druid's pull honours the
// unlock through its pre-move event. Both the typed
// payload and the upstream map shape are answered.
func (s *batch4aState) batch4aAnchoringBlockDruidPull(payload any) {
	switch event := payload.(type) {
	case *Batch4ANpcTeleportsPlayerEvent:
		if event == nil || event.NPC == nil || event.Player == nil {
			return
		}
		id := event.NPC.ContentID()
		if (id == batch4aElderChaosDruidID || id == batch4aElderChaosDruid2ID) &&
			batch4aAnchoringUnlocked(event.Player) {
			event.Blocked = true
		}
	case map[string]any:
		npc, _ := event["npc"].(*game.NPC)
		player, _ := event["player"].(*game.Player)
		if npc == nil || player == nil {
			return
		}
		id := npc.ContentID()
		if (id == batch4aElderChaosDruidID || id == batch4aElderChaosDruid2ID) &&
			batch4aAnchoringUnlocked(player) {
			event["blocked"] = true
		}
	}
}

// --- TwinflameStaff ------------------------------------------------

const (
	batch4aTwinflameStaffID  = 30634 // Twinflame staff
	batch4aTwinflameStaff2ID = 30635 // Twinflame staff
	batch4aTwinflameStaff3ID = 30636 // Twinflame staff
	batch4aBattlestaffID     = 1391  // Battlestaff
	batch4aFireCrownID       = 30631 // Fire element staff crown
	batch4aIceCrownID        = 30628 // Ice element staff crown
	batch4aDeathRuneID       = 560   // Death rune

	batch4aTwinflameCastSpeed  = 6
	batch4aTwinflameSpellSpeed = 5
	batch4aTwinflameCreateTick = 4
	batch4aTwinflameMissing    = "You need an Ice element staff crown, Fire element staff crown and Battlestaff to create the Twinflame staff."
	batch4aTwinflameMade       = "You attach the Ice element staff crown and Fire element staff crown to a Battlestaff to create the Twinflame staff."
	batch4aTwinflameCreateAnim = 725
	batch4aTwinflameCreateGfx  = 3227
	batch4aTwinflameCreateSnd  = 10107

	batch4aSecondHitPercent = 40
	batch4aSecondProjDelay  = 30 // client cycles
	batch4aSecondHitDelay   = 1  // ticks
	batch4aSplashGraphic    = 85
)

// batch4aElementalSpell is one standard elemental spell
// (Common.ElementalSpells metadata plus the spell's level,
// rune cost, projectile and end graphic from the standard
// table). Element: 1 wind, 2 water, 3 earth, 4 fire.
type batch4aElementalSpell struct {
	spellID    int
	element    int
	family     string
	level      int
	runes      []game.Item
	projectile int
	endGraphic int
}

func batch4aRunes(pairs ...int) []game.Item {
	var items []game.Item
	for i := 0; i+1 < len(pairs); i += 2 {
		items = append(items, game.NewItem(pairs[i], pairs[i+1]))
	}
	return items
}

// batch4aElementalSpells is the twenty Strike-to-Surge
// spells, by spell id.
var batch4aElementalSpells = map[int]batch4aElementalSpell{
	1152:  {1152, 1, "STRIKE", 1, batch4aRunes(556, 1, 558, 1), 91, 92},
	1154:  {1154, 2, "STRIKE", 5, batch4aRunes(555, 1, 556, 1, 558, 1), 94, 95},
	1156:  {1156, 3, "STRIKE", 9, batch4aRunes(556, 1, 558, 1, 557, 2), 97, 98},
	1158:  {1158, 4, "STRIKE", 13, batch4aRunes(556, 2, 558, 1, 554, 3), 100, 101},
	1160:  {1160, 1, "BOLT", 17, batch4aRunes(556, 2, 562, 1), 118, 119},
	1163:  {1163, 2, "BOLT", 23, batch4aRunes(556, 2, 562, 1, 555, 2), 121, 122},
	1166:  {1166, 3, "BOLT", 29, batch4aRunes(556, 2, 562, 1, 557, 3), 124, 125},
	1169:  {1169, 4, "BOLT", 35, batch4aRunes(556, 3, 562, 1, 554, 4), 127, 128},
	1172:  {1172, 1, "BLAST", 41, batch4aRunes(556, 3, 560, 1), 133, 134},
	1175:  {1175, 2, "BLAST", 47, batch4aRunes(555, 3, 556, 3, 560, 1), 136, 137},
	1177:  {1177, 3, "BLAST", 53, batch4aRunes(556, 3, 560, 1, 557, 4), 139, 140},
	1181:  {1181, 4, "BLAST", 59, batch4aRunes(556, 4, 560, 1, 554, 5), 130, 131},
	1183:  {1183, 1, "WAVE", 62, batch4aRunes(556, 5, 565, 1), 159, 160},
	1185:  {1185, 2, "WAVE", 65, batch4aRunes(556, 5, 565, 1, 555, 7), 162, 163},
	1188:  {1188, 3, "WAVE", 70, batch4aRunes(556, 5, 565, 1, 557, 7), 165, 166},
	1189:  {1189, 4, "WAVE", 75, batch4aRunes(556, 5, 565, 1, 554, 7), 156, 157},
	21876: {21876, 1, "SURGE", 81, batch4aRunes(556, 7, 21880, 1), 1456, 1457},
	21877: {21877, 2, "SURGE", 85, batch4aRunes(556, 7, 555, 10, 21880, 1), 1459, 1460},
	21878: {21878, 3, "SURGE", 90, batch4aRunes(556, 7, 557, 10, 21880, 1), 1462, 1463},
	21879: {21879, 4, "SURGE", 95, batch4aRunes(556, 7, 554, 10, 21880, 1), 1465, 1466},
}

// batch4aElementalByFamily finds the spell of one element
// and family, or false.
func batch4aElementalByFamily(element int, family string) (batch4aElementalSpell, bool) {
	for _, spell := range batch4aElementalSpells {
		if spell.element == element && spell.family == family {
			return spell, true
		}
	}
	return batch4aElementalSpell{}, false
}

// Batch4ATwinflameWeaknessRequest is the
// "twinflame:weakness" payload ({ attacker, target,
// element, wall } upstream): content names a weakness the
// NPC's definition lacks; Wall marks a Royal Titans wall.
type Batch4ATwinflameWeaknessRequest struct {
	Attacker *game.Mobile
	Target   *game.Mobile
	Element  int
	Wall     bool
}

// Batch4AElementalElementRequest is the
// "elemental-spells:element" payload ({ attacker, spell,
// element } upstream).
type Batch4AElementalElementRequest struct {
	Attacker *game.Mobile
	Spell    game.CombatSpell
	Element  int
}

// Batch4AWeakness is one elemental weakness ({ type,
// percent } upstream).
type Batch4AWeakness struct {
	Type    int
	Percent int
}

// Batch4AElementalWeaknessRequest is the
// "elemental-spells:weakness" payload ({ attacker, target,
// spell, element, weakness, added } upstream).
type Batch4AElementalWeaknessRequest struct {
	Attacker *game.Mobile
	Target   *game.Mobile
	Spell    game.CombatSpell
	Element  int
	Weakness *Batch4AWeakness
	Added    int
}

// TwinflameStaffPlugin is the TwinflameStaff entry
// (members).
var TwinflameStaffPlugin = plugins.Plugin{
	Name:        "TwinflameStaff",
	Description: "Twinflame staff: casts at speed 6, autocasts the spell of the target's elemental weakness instead, and fires a second spell for 40% of each elemental spell's damage.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4a.attach(api)
		batch4a.batch4aRegisterTwinflameHooks()
		api.OnPlayerDealtDamage(batch4a.batch4aLaunchSecondSpell)
		api.OnCombatHitResolved(batch4a.batch4aLandSecondSpell)
		api.OnItemOnItemNamed("Fire element staff crown",
			"Ice element staff crown", batch4a.batch4aTwinflameCreate,
			batch4aUnnoted())
		api.OnItemOnItemNamed("Fire element staff crown",
			"Battlestaff", batch4a.batch4aTwinflameCreate,
			batch4aUnnoted())
		api.OnItemOnItemNamed("Ice element staff crown",
			"Battlestaff", batch4a.batch4aTwinflameCreate,
			batch4aUnnoted())
	},
}

// batch4aRegisterTwinflameHooks installs the attack-speed
// and attack-timing hooks once, preserving any previous
// hook (no plugin-API registration exists for either).
func (s *batch4aState) batch4aRegisterTwinflameHooks() {
	s.twinflameOnce.Do(func() {
		previousSpeed := game.Hooks.OnAttackSpeed
		game.Hooks.OnAttackSpeed = func(event *game.AttackSpeedEvent) {
			if previousSpeed != nil {
				previousSpeed(event)
			}
			s.batch4aTwinflameAttackSpeed(event)
		}
		previousTiming := game.Hooks.OnAttackTiming
		game.Hooks.OnAttackTiming = func(attacker, target *game.Mobile,
			method game.CombatMethod, newTarget bool) *game.AttackTimingResult {
			s.batch4aTwinflameSwap(attacker, target)
			if previousTiming != nil {
				return previousTiming(attacker, target, method, newTarget)
			}
			return nil
		}
	})
}

// batch4aWieldsTwinflame is upstream wieldsStaff.
func batch4aWieldsTwinflame(mobile *game.Mobile) bool {
	if mobile == nil {
		return false
	}
	p := mobile.AsPlayer()
	if p == nil || p.Equipment() == nil {
		return false
	}
	switch p.Equipment().ItemAt(game.WeaponSlot).ID() {
	case batch4aTwinflameStaffID, batch4aTwinflameStaff2ID,
		batch4aTwinflameStaff3ID:
		return true
	}
	return false
}

// batch4aTwinflameAttackSpeed is upstream attackSpeed:
// casts with the staff take 6 ticks, unless something has
// already made this one quicker than a spell's own 5.
func (s *batch4aState) batch4aTwinflameAttackSpeed(event *game.AttackSpeedEvent) {
	if event == nil || event.CombatType != game.CombatTypeMagic ||
		!batch4aWieldsTwinflame(event.Attacker) {
		return
	}
	if event.Speed >= batch4aTwinflameSpellSpeed {
		event.Speed = batch4aTwinflameCastSpeed
	}
}

// batch4aSpellBook is spell.getSpellbook(): the spell's
// own answer, else the standard book.
func batch4aSpellBook(spell game.CombatSpell) game.Spellbook {
	if spell == nil {
		return game.SpellbookNormal
	}
	if withBook, ok := spell.(interface{ Spellbook() game.Spellbook }); ok {
		return withBook.Spellbook()
	}
	return game.SpellbookNormal
}

// batch4aStandardElemental is SecondSpell.
// isStandardElemental: a standard-spellbook elemental
// spell, with its table row.
func batch4aStandardElemental(spell game.CombatSpell) (batch4aElementalSpell, bool) {
	if spell == nil || batch4aSpellBook(spell) != game.SpellbookNormal {
		return batch4aElementalSpell{}, false
	}
	row, ok := batch4aElementalSpells[spell.SpellID()]
	return row, ok
}

// batch4aElementOf is Common.element: the element the
// spell counts as, through the elemental-spells:element
// query.
func (s *batch4aState) batch4aElementOf(attacker *game.Mobile, spell game.CombatSpell) int {
	element := 0
	if row, ok := batch4aElementalSpells[spellIDOf(spell)]; ok {
		element = row.element
	}
	request := &Batch4AElementalElementRequest{
		Attacker: attacker, Spell: spell, Element: element,
	}
	s.emitEvent("elemental-spells:element", request)
	if request.Element >= 1 && request.Element <= 4 {
		return request.Element
	}
	return 0
}

func spellIDOf(spell game.CombatSpell) int {
	if spell == nil {
		return 0
	}
	return spell.SpellID()
}

// batch4aTargetWeaknessType is the weakness element of
// Common.targetWeakness (its type, 0 for none), through
// the elemental-spells:weakness query over the NPC
// definition's own weakness.
func (s *batch4aState) batch4aTargetWeaknessType(attacker, target *game.Mobile, spell game.CombatSpell) int {
	if target == nil || target.AsNPC() == nil {
		return 0
	}
	var weakness *Batch4AWeakness
	if def, ok := target.AsNPC().Definition().(interface {
		ElementalWeakness() (definition.ElementalWeakness, bool)
	}); ok {
		if value, has := def.ElementalWeakness(); has {
			weakness = &Batch4AWeakness{Type: value.Type, Percent: value.Percent}
		}
	}
	request := &Batch4AElementalWeaknessRequest{
		Attacker: attacker, Target: target, Spell: spell,
		Element:  s.batch4aElementOf(attacker, spell),
		Weakness: weakness,
	}
	s.emitEvent("elemental-spells:weakness", request)
	if request.Weakness == nil {
		return 0
	}
	return request.Weakness.Type
}

// batch4aTwinflameWeakness is upstream weakness: content's
// named weakness first, else the definition's.
func (s *batch4aState) batch4aTwinflameWeakness(attacker, target *game.Mobile, spell game.CombatSpell) (int, bool) {
	request := &Batch4ATwinflameWeaknessRequest{
		Attacker: attacker, Target: target,
	}
	s.emitEvent("twinflame:weakness", request)
	if request.Element != 0 {
		return request.Element, request.Wall
	}
	return s.batch4aTargetWeaknessType(attacker, target, spell), false
}

// batch4aRuneBypass is the onSpellRuneBypass gate through
// the game.Hooks seam.
func (s *batch4aState) batch4aRuneBypass(p *game.Player, spellID, runeID int) bool {
	if s.runeBypassFn != nil {
		return s.runeBypassFn(p, spellID, runeID)
	}
	if game.Hooks.SpellRuneBypass == nil {
		return false
	}
	return game.Hooks.SpellRuneBypass(p, game.SpellbookNormal, spellID, runeID)
}

// batch4aRuneSource is checkSpellRuneSource through the
// game.Hooks seam.
func (s *batch4aState) batch4aRuneSource(p *game.Player, items []game.Item) bool {
	if s.runeSourceFn != nil {
		return s.runeSourceFn(p, items)
	}
	if game.Hooks.CheckSpellRuneSource == nil {
		return false
	}
	return game.Hooks.CheckSpellRuneSource(p, items)
}

// batch4aCanCastElemental is upstream canCast, silently:
// the Magic level and the runes (staves, tomes, pouches
// and combination runes counted through the bypass,
// spell-cost and rune-source seams). The spell's own
// CanCast is not used: its refusal messages and combat
// reset are the cast path's, not a swap check's.
func (s *batch4aState) batch4aCanCastElemental(p *game.Player, row batch4aElementalSpell) bool {
	if p == nil || p.Skills() == nil ||
		p.Skills().CurrentLevel(game.SkillMagic) < row.level {
		return false
	}
	if s.batch4aRuneBypass(p, row.spellID, 0) {
		return true
	}
	var paid, covered []game.Item
	for _, item := range row.runes {
		if s.batch4aRuneBypass(p, row.spellID, item.ID()) {
			covered = append(covered, item)
		} else {
			paid = append(paid, item)
		}
	}
	cost := &game.MagicSpellCostPayload{
		Player: p, Spell: game.GetCombatSpell(row.spellID),
		Items: paid, Covered: covered,
	}
	s.emitPlayerEvent(p, "magic:spell-cost", cost)
	// inventoryShortfall over the paid list.
	required := map[int]int{}
	var order []int
	for _, item := range cost.Items {
		if _, seen := required[item.ID()]; !seen {
			order = append(order, item.ID())
		}
		required[item.ID()] += item.Amount()
	}
	var shortfall []game.Item
	for _, id := range order {
		have := 0
		if p.Inventory() != nil {
			have = p.Inventory().GetAmount(id)
		}
		if short := required[id] - have; short > 0 {
			shortfall = append(shortfall, game.NewItem(id, short))
		}
	}
	return len(shortfall) == 0 || s.batch4aRuneSource(p, shortfall)
}

// batch4aSpellFor is upstream spellFor: the same-tier (or
// named-family) spell of element, resolved through the
// spell registry.
func batch4aSpellFor(element int, family string) (game.CombatSpell, batch4aElementalSpell, bool) {
	row, ok := batch4aElementalByFamily(element, family)
	if !ok {
		return nil, row, false
	}
	spell := game.GetCombatSpell(row.spellID)
	return spell, row, spell != nil
}

// batch4aWallBlast is upstream wallBlast: a Wave autocast
// with death runes carried attacks a wall with the
// weakness element's Blast spell instead.
func (s *batch4aState) batch4aWallBlast(p *game.Player, autocast batch4aElementalSpell, element int) (game.CombatSpell, bool) {
	if autocast.family != "WAVE" {
		return nil, false
	}
	if p.Inventory() == nil || !p.Inventory().Contains(batch4aDeathRuneID) {
		return nil, false
	}
	spell, row, ok := batch4aSpellFor(element, "BLAST")
	if !ok || !s.batch4aCanCastElemental(p, row) {
		return nil, false
	}
	return spell, true
}

// batch4aTwinflameSwap is upstream swapForWeakness, asked
// as an attack begins: an autocast elemental spell aimed
// at a target weak to another element is swapped for that
// element's spell this attack. A hand cast is cast as
// chosen.
func (s *batch4aState) batch4aTwinflameSwap(attacker, target *game.Mobile) {
	if attacker == nil || target == nil {
		return
	}
	p := attacker.AsPlayer()
	if p == nil {
		return
	}
	combat := attacker.GetCombat()
	if combat == nil {
		return
	}
	// Undo the last attack's swap first.
	if swapped, ok := s.swaps[p]; ok {
		delete(s.swaps, p)
		if combat.CastSpell() == swapped {
			combat.SetCastSpell(nil)
		}
	}
	if !batch4aWieldsTwinflame(attacker) {
		return
	}
	autocast := combat.AutoCastSpell()
	cast := combat.CastSpell()
	if cast != nil && cast != autocast {
		return
	}
	row, ok := batch4aStandardElemental(autocast)
	if !ok {
		return
	}
	weak, wall := s.batch4aTwinflameWeakness(attacker, target, autocast)
	if weak == 0 {
		return
	}
	var replacement game.CombatSpell
	if wall {
		if blast, ok := s.batch4aWallBlast(p, row, weak); ok {
			replacement = blast
		}
	}
	if replacement == nil {
		if weak == row.element {
			return
		}
		spell, replacementRow, ok := batch4aSpellFor(weak, row.family)
		if !ok || !s.batch4aCanCastElemental(p, replacementRow) {
			return
		}
		replacement = spell
	}
	combat.SetCastSpell(replacement)
	s.swaps[p] = replacement
}

// batch4aFiresSecondSpell is upstream firesSecondSpell:
// every standard elemental family but Strike and Surge.
func batch4aFiresSecondSpell(row batch4aElementalSpell) bool {
	return row.family != "STRIKE" && row.family != "SURGE"
}

// batch4aSecondEndHeight is the end graphic's height:
// Water/Fire Surge impacts 124, other elemental impacts
// HIGH (100), the splash MIDDLE (50).
func batch4aSecondEndHeight(row batch4aElementalSpell, accurate bool) int {
	if !accurate {
		return 50
	}
	if row.spellID == 21877 || row.spellID == 21879 {
		return 124
	}
	return 100
}

// batch4aLaunchSecondSpell is SecondSpell.
// launchSecondSpell: the cast's hit is queued, so the
// second spell's projectile flies with it, landing 30
// client cycles later, with its own impact sound/graphic
// and a second cast sound.
func (s *batch4aState) batch4aLaunchSecondSpell(event *plugins.PlayerDealtDamageEvent) {
	if event == nil || event.Player == nil || event.Target == nil {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil || s.secondHits[hit] ||
		hit.CombatType() != game.CombatTypeMagic ||
		!hit.HandleAfterHitEffects() {
		return
	}
	spell := hit.Spell()
	row, ok := batch4aStandardElemental(spell)
	if !ok || !batch4aFiresSecondSpell(row) ||
		!batch4aWieldsTwinflame(&event.Player.Mobile) {
		return
	}
	var victim game.ProjectileMobile
	if targetPlayer := event.Target.AsPlayer(); targetPlayer != nil {
		victim = targetPlayer
	} else if targetNPC := event.Target.AsNPC(); targetNPC != nil {
		victim = targetNPC
	}
	if victim == nil {
		return
	}
	projectile := game.CreateProjectile(event.Player, victim,
		row.projectile, 0, 20, 43, 31).WithEndDelay(batch4aSecondProjDelay)
	projectile.SendProjectile()
	endCycle := projectile.GetTiming().EndCycleOffset
	sound := game.SoundSpellFailSplash
	if hit.IsAccurate() {
		sound = game.ImpactSoundFor(spell)
	}
	if sound.ID() > 0 {
		loc := event.Target.Location()
		game.PlayAreaSound(game.PlayAreaSoundOptions{
			SoundID: sound.ID(), Source: event.Target,
			X: loc.X, Y: loc.Y, Level: loc.Z,
			Loops: sound.LoopType(), Delay: endCycle + sound.Delay(),
			Radius: game.MagicImpactSoundRadius,
		})
	}
	graphic := batch4aSplashGraphic
	if hit.IsAccurate() {
		graphic = row.endGraphic
	}
	event.Target.PerformGraphic(graphic,
		batch4aSecondEndHeight(row, hit.IsAccurate()), endCycle)
	game.SendSound(event.Player, game.CastSoundFor(spell))
	s.secondLaunched[hit] = true
}

// batch4aTargetHitpoints is target.getHitpoints().
func batch4aTargetHitpoints(target *game.Mobile) int {
	if target == nil {
		return 0
	}
	if p := target.AsPlayer(); p != nil {
		if p.Skills() == nil {
			return 0
		}
		return p.Skills().CurrentLevel(game.SkillHitpoints)
	}
	if npc := target.AsNPC(); npc != nil {
		return npc.CurrentHitpoints()
	}
	return 0
}

// batch4aLandSecondSpell is SecondSpell.landSecondSpell:
// the second hitsplat follows a tick later with 40% of
// what the first dealt, no XP, runes or tome charges; a
// splashed first hit has none.
func (s *batch4aState) batch4aLandSecondSpell(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil || !s.secondLaunched[hit] {
		return
	}
	delete(s.secondLaunched, hit)
	queued := 0
	if combat := event.Target.GetCombat(); combat != nil &&
		combat.HitQueue() != nil {
		queued = combat.HitQueue().QueuedDamage()
	}
	remaining := batch4aTargetHitpoints(event.Target) - queued
	if !hit.IsAccurate() || remaining <= 0 {
		return
	}
	damage := min(remaining,
		hit.TotalDamage()*batch4aSecondHitPercent/100)
	delay := max(0, batch4aSecondHitDelay-game.HitProcessingDelay(hit))
	noAfterEffects := false
	second := game.NewPendingHitConfig(event.Attacker, event.Target,
		game.MagicMethod, game.PendingHitConfig{
			Delay:                 delay,
			StatusDamage:          true,
			Damage:                &damage,
			HandleAfterHitEffects: &noAfterEffects,
			SpellContext:          hit.SpellContext(),
		})
	second.SetSpell(hit.Spell())
	s.secondHits[second] = true
	if s.addHitFn != nil {
		s.addHitFn(second)
		return
	}
	game.AddPendingHit(second)
}

// batch4aTwinflameParts is upstream parts, unnoted.
var batch4aTwinflameParts = []int{
	batch4aBattlestaffID, batch4aFireCrownID, batch4aIceCrownID,
}

func batch4aTwinflameHasParts(p *game.Player) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	for _, id := range batch4aTwinflameParts {
		if !p.Inventory().Contains(id) {
			return false
		}
	}
	return true
}

// batch4aTwinflameCreate is upstream createStaff: any two
// parts used on each other, with the third carried, make
// the staff four ticks later. No level, XP or tool.
func (s *batch4aState) batch4aTwinflameCreate(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !batch4aTwinflameHasParts(p) {
		p.SendMessage(batch4aTwinflameMissing)
		return true
	}
	if !s.batch4aScheduleOnce(batch4aTwinflameCreateTick, func() {
		s.batch4aTwinflameCreateFinish(p)
	}) {
		return true
	}
	batch4aCloseChatbox(p)
	return true
}

// batch4aTwinflameCreateFinish is the creation task's
// execute, rechecked: the staff takes the battlestaff's
// slot and the crowns go.
func (s *batch4aState) batch4aTwinflameCreateFinish(p *game.Player) {
	if p == nil || !p.IsRegistered() || !batch4aTwinflameHasParts(p) {
		return
	}
	slot := p.Inventory().GetSlotForItemID(batch4aBattlestaffID)
	if slot < 0 {
		return
	}
	p.Inventory().SetItem(slot, game.NewItem(batch4aTwinflameStaffID, 1))
	p.Inventory().Delete(batch4aFireCrownID, 1)
	p.Inventory().Delete(batch4aIceCrownID, 1)
	p.Inventory().RefreshItems()
	p.PerformAnimation(batch4aTwinflameCreateAnim, 0)
	p.PerformGraphic(batch4aTwinflameCreateGfx, 0, 0)
	game.SendSoundEffect(p, batch4aTwinflameCreateSnd, 1, 0, 255)
	batch4aItemBoxOnly(p, batch4aTwinflameStaffID, batch4aTwinflameMade)
}

// --- BasaltTeleports -----------------------------------------------

const (
	batch4aIcyBasaltID    = 22599 // Icy basalt
	batch4aStonyBasaltID  = 22601 // Stony basalt
	batch4aBasaltQuestKey = "making_friends_with_my_arm"

	batch4aBasaltAlreadyHere = "You are already here. You don't want to burn to ashes then reconstitute, just to travel to the same place do you?"
	batch4aBasaltQuestLocked = "You need to complete Making Friends with My Arm to use this."
	batch4aBasaltSeq         = 8172 // my2arm_fire_teleport_human
	batch4aIcySpotanim       = 1628 // my2arm_flame_teleport_weiss
	batch4aStonySpotanim     = 1617 // my2arm_flame_teleport_spot
	batch4aBasaltSound       = 2596
	batch4aBasaltSoundRange  = 10
	batch4aBasaltSpotDelay   = 10
	batch4aBasaltLandTick    = 4
	batch4aBasaltWilderness  = 20

	batch4aRoofAgility       = 73
	batch4aBasaltToggleAttr  = "basalt:stronghold-entrance-default"
	batch4aBasaltRoofLocked  = "You need 73 Agility and the hard Fremennik Diary to teleport to the Troll Stronghold roof."
	batch4aBasaltToggledRoof = "Your stony basalt will now take you to the Troll Stronghold roof when possible."
	batch4aBasaltToggledEntr = "Your stony basalt will now take you to the Troll Stronghold entrance."
)

// batch4aBasaltSquare is a destination square: standing in
// it refuses the teleport.
type batch4aBasaltSquare struct {
	x, y, radius int
}

var (
	batch4aWeissTile      = game.Location{X: 2846, Y: 3940, Z: 0}
	batch4aWeissSquare    = batch4aBasaltSquare{2846, 3938, 2}
	batch4aRoofTile       = game.Location{X: 2838, Y: 3693, Z: 0}
	batch4aRoofSquare     = batch4aBasaltSquare{2837, 3695, 2}
	batch4aEntranceTile   = game.Location{X: 2845, Y: 3694, Z: 0}
	batch4aEntranceSquare = batch4aBasaltSquare{2845, 3694, 2}
)

// Batch4ADiaryCompleteRequest is the "diary:is-complete"
// query ({ player, diary, tier, complete } upstream),
// answered by achievementdiaries.
type Batch4ADiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

// Batch4ABasaltTeleportedEvent is the "basalt:teleported"
// payload ({ player, itemId } upstream), emitted on the
// landing. No Go listener yet.
type Batch4ABasaltTeleportedEvent struct {
	Player *game.Player
	ItemID int
}

// BasaltTeleportsPlugin is the BasaltTeleports entry
// (members).
var BasaltTeleportsPlugin = plugins.Plugin{
	Name:        "BasaltTeleports",
	Description: "Icy basalt teleports to Weiss, and stony basalt to the Troll Stronghold entrance or roof, after Making Friends with My Arm, as live.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4a.attach(api)
		api.PersistAttribute(batch4aBasaltToggleAttr, false)
		api.OnItemActionNamed("Icy basalt",
			map[string]plugins.ItemActionHandler{
				"Weiss": batch4a.batch4aBasaltWeiss,
			}, nil)
		api.OnItemActionNamed("Stony basalt",
			map[string]plugins.ItemActionHandler{
				"Troll Stronghold":          batch4a.batch4aBasaltStronghold,
				"Troll Stronghold entrance": batch4a.batch4aBasaltEntrance,
				"Troll Stronghold roof":     batch4a.batch4aBasaltRoofOption,
				"Toggle":                    batch4a.batch4aBasaltToggle,
			}, nil)
		api.OnPlayerLogin(batch4a.batch4aBasaltLogin)
		api.OnCustomEvent("adminpanel:teleport-destinations",
			batch4a.batch4aBasaltDescribe)
	},
}

func batch4aBasaltInSquare(loc game.Location, square batch4aBasaltSquare) bool {
	return loc.Z == 0 &&
		absBatch4a(loc.X-square.x) <= square.radius &&
		absBatch4a(loc.Y-square.y) <= square.radius
}

// batch4aFremennikHard is the "diary:is-complete" query
// for the hard Fremennik Diary, fail-closed unanswered.
func (s *batch4aState) batch4aFremennikHard(p *game.Player) bool {
	request := &Batch4ADiaryCompleteRequest{
		Player: p, Diary: "fremennik", Tier: "hard",
	}
	s.emitEvent("diary:is-complete", request)
	return request.Complete
}

// batch4aCanReachRoof is upstream canReachRoof: 73 Agility
// (boostable; drained below a 73 base still counts) and
// the hard Fremennik Diary.
func (s *batch4aState) batch4aCanReachRoof(p *game.Player) bool {
	if p == nil || p.Skills() == nil {
		return false
	}
	agility := max(p.Skills().CurrentLevel(game.SkillAgility),
		p.Skills().MaxLevel(game.SkillAgility))
	return agility >= batch4aRoofAgility && s.batch4aFremennikHard(p)
}

func batch4aBasaltEntranceDefault(p *game.Player) bool {
	return p != nil && p.GetAttribute(batch4aBasaltToggleAttr) == true
}

// batch4aBasaltSendToggle is upstream
// sendStrongholdToggle: the varbit goes out when it
// differs (or always, when the session cannot report it).
func (s *batch4aState) batch4aBasaltSendToggle(p *game.Player) {
	if p == nil || s.basaltToggleVarID < 0 {
		return
	}
	value := 0
	if batch4aBasaltEntranceDefault(p) {
		value = 1
	}
	if p.Session != nil {
		if getter, ok := p.Session.(interface{ GetVarbit(int) int }); ok &&
			getter.GetVarbit(s.basaltToggleVarID) == value {
			return
		}
	}
	game.SendVarbit(p, s.basaltToggleVarID, value)
}

func (s *batch4aState) batch4aBasaltLogin(event *plugins.PlayerLoginEvent) {
	if event != nil {
		s.batch4aBasaltSendToggle(event.Player)
	}
}

// batch4aBasaltTeleport is upstream teleport: the quest,
// the destination square, the usual checks, then the
// basalt goes on the click and the player lands on tick 4.
func (s *batch4aState) batch4aBasaltTeleport(p *game.Player, itemID int,
	tile game.Location, square batch4aBasaltSquare, spotanim int) bool {
	if p == nil || p.Inventory() == nil || !p.Inventory().Contains(itemID) {
		return false
	}
	if !s.batch4aQuestComplete(p, batch4aBasaltQuestKey) {
		p.SendMessage(batch4aBasaltQuestLocked)
		return true
	}
	if batch4aBasaltInSquare(p.Location(), square) {
		p.SendMessage(batch4aBasaltAlreadyHere)
		return true
	}
	if !game.CheckTeleportReqs(p, tile, batch4aBasaltWilderness, "") {
		return true
	}
	game.ConfirmTeleport(p, tile, func(*game.Item) {
		s.batch4aBasaltStart(p, itemID, tile, spotanim)
	}, batch4aBasaltWilderness, game.TeleportConfirmOptions{Item: itemID})
	return true
}

// batch4aBasaltStart is the confirmed teleport: the basalt
// leaves on the click with the animation, the landing
// four ticks later with the animation reset, the reset
// again on tick 5. No scheduler means nothing is consumed
// (fail closed).
func (s *batch4aState) batch4aBasaltStart(p *game.Player, itemID int,
	tile game.Location, spotanim int) {
	if p == nil || p.Inventory() == nil || !p.Inventory().Contains(itemID) {
		return
	}
	from := p.Location()
	fromInstance := p.PrivateArea() != nil
	if !s.batch4aScheduleOnce(batch4aBasaltLandTick, func() {
		s.batch4aBasaltLand(p, itemID, tile, from, fromInstance)
	}) {
		return
	}
	s.batch4aScheduleOnce(batch4aBasaltLandTick+1, func() {
		p.PerformAnimation(game.ResetAnimationID, 0)
	})
	p.Inventory().DeleteNumber(itemID, 1)
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
		queue.Reset(true)
	}
	game.OnTeleporting(p)
	p.PerformAnimation(batch4aBasaltSeq, 0)
	p.PerformGraphic(spotanim, 0, batch4aBasaltSpotDelay)
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	p.SetTeleporting(true)
	game.PlayAreaSoundAt(p, game.NewSound(batch4aBasaltSound, 1, 0, 0),
		batch4aBasaltSoundRange)
	p.ResetClickDelay()
}

// batch4aBasaltLand is the landing tick: the move, the
// animation reset, the release, "teleport:landed" and
// "basalt:teleported".
func (s *batch4aState) batch4aBasaltLand(p *game.Player, itemID int,
	tile, from game.Location, fromInstance bool) {
	game.OnTeleporting(p)
	p.PerformAnimation(game.ResetAnimationID, 0)
	game.MovePlayerTo(p, tile)
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
		queue.Reset(true)
	}
	p.ResetClickDelay()
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(false)
	}
	p.SetTeleporting(false)
	s.emitPlayerEvent(p, game.TeleportLandedEventName,
		&game.TeleportLandedPayload{
			Player: p, From: from, FromInstance: fromInstance, To: tile,
		})
	s.emitEvent("basalt:teleported",
		&Batch4ABasaltTeleportedEvent{Player: p, ItemID: itemID})
}

func (s *batch4aState) batch4aBasaltWeiss(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.batch4aBasaltTeleport(event.Player, event.ItemID,
		batch4aWeissTile, batch4aWeissSquare, batch4aIcySpotanim)
}

func (s *batch4aState) batch4aBasaltEntrance(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.batch4aBasaltTeleport(event.Player, event.ItemID,
		batch4aEntranceTile, batch4aEntranceSquare, batch4aStonySpotanim)
}

func (s *batch4aState) batch4aBasaltRoof(event *plugins.PluginItemActionEvent) bool {
	return s.batch4aBasaltTeleport(event.Player, event.ItemID,
		batch4aRoofTile, batch4aRoofSquare, batch4aStonySpotanim)
}

// batch4aBasaltRoofOption is upstream roofOption.
func (s *batch4aState) batch4aBasaltRoofOption(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if p.Inventory() == nil || !p.Inventory().Contains(event.ItemID) {
		return false
	}
	if s.batch4aQuestComplete(p, batch4aBasaltQuestKey) &&
		!s.batch4aCanReachRoof(p) {
		p.SendMessage(batch4aBasaltRoofLocked)
		return true
	}
	return s.batch4aBasaltRoof(event)
}

// batch4aBasaltStronghold is upstream stronghold, the
// left-click: the toggled destination; the roof falls
// back to the entrance without the requirements.
func (s *batch4aState) batch4aBasaltStronghold(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if !batch4aBasaltEntranceDefault(event.Player) &&
		s.batch4aCanReachRoof(event.Player) {
		return s.batch4aBasaltRoof(event)
	}
	return s.batch4aBasaltEntrance(event)
}

// batch4aBasaltToggle is upstream toggle.
func (s *batch4aState) batch4aBasaltToggle(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	toEntrance := !batch4aBasaltEntranceDefault(p)
	p.SetAttribute(batch4aBasaltToggleAttr, toEntrance)
	s.batch4aBasaltSendToggle(p)
	if toEntrance {
		p.SendMessage(batch4aBasaltToggledEntr)
	} else {
		p.SendMessage(batch4aBasaltToggledRoof)
	}
	return true
}

// batch4aBasaltDescribe is upstream describeTeleports,
// answering the batch2_a teleport-destinations query.
func (s *batch4aState) batch4aBasaltDescribe(payload any) {
	request, ok := payload.(*Batch2ATeleportDestinationsRequest)
	if !ok || request == nil {
		return
	}
	request.List = append(request.List,
		Batch2ATeleportDestination{
			Path: []string{"Items", "Icy basalt"},
			Key:  "weiss", Name: "Weiss", Tile: batch4aWeissTile,
		},
		Batch2ATeleportDestination{
			Path: []string{"Items", "Stony basalt"},
			Key:  "entrance", Name: "Troll Stronghold entrance",
			Tile: batch4aEntranceTile,
		},
		Batch2ATeleportDestination{
			Path: []string{"Items", "Stony basalt"},
			Key:  "roof", Name: "Troll Stronghold roof",
			Tile: batch4aRoofTile,
		})
}
