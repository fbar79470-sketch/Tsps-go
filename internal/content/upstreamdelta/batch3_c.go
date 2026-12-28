// Phase 141 upstream delta batch 3 (worker C): seven
// upstream plugins, behaviour transcribed from
// tsps-main/server/plugins (ids from the upstream generated
// identifier classes / cache gamevals; no verbatim imports):
//
//   - npcs/MonkeySpeak: M'speak-amulet transcript sections,
//     blue-monkey taunted/cautioned state, magic-carpet
//     monkey banana conditions and hand-over.
//   - npcs/AliLeafletDropper: Take-flyer, the Talk-to flyer
//     conditions/receive step, and reading the flyer.
//   - interface/PopoutPanel: XP tracker / loot tools /
//     hiscores popout buttons (desktop and mobile).
//   - interface/BankTutorial: the bank "?" button's 16-step
//     screen-highlight walkthrough, insert mode put back
//     however it ends.
//   - npcs/Catablepon (not members): weakening glare
//     (Weaken) until 8% + 3 of Strength is drained.
//   - npcs/Peter (members): fossil-drop toggles through his
//     transcript, varbits, and the fossil-drop query.
//   - npcs/Drakes (members): ranged shot, or beside the
//     player a "ranged melee" swing half the time.
//
// Seam census (Go, HEAD 8d09cf4) and named gaps:
//
//   - Dialogue variant/condition hooks, the npc-dialogue:
//     line/action/start custom events, quest:is-complete
//     (game.QuestStateRequest), npc/item interactions and
//     the dialogue chain builders all exist and are used.
//   - PopoutPanel / BankTutorial / Peter varbits: cache ids
//     (popout group/buttons/container/panels and their flag
//     components, popout_open, bankmain:bank_tut /
//     bank_highlight, bankside:bankside_highlight, the two
//     fossil_drop varbits) resolve through
//     SetDefinitionsBatch3C, which the coordinator must call
//     from pluginwiring before hub load (the
//     SetDefinitionsBatch2C precedent). Unresolved entries
//     fail closed: popout and bank-tutorial clicks fall
//     through unclaimed, Peter's varbits are not sent (his
//     attributes still flip, as upstream's null-id check).
//   - BankTutorial rides the existing ScreenHighlight port
//     (interfaces.HighlightRequest). That port predates the
//     upstream closable/finishStep/flag/cancelled legs: it
//     always sends hnt_selected_hint 0 (upstream sends
//     none), renders the text flag as 0 (upstream true),
//     sets hnt_hint_step to the step count on Finish
//     (upstream leaves it on the last step), and its Close
//     (pause-button resume before the last step) neither
//     ends the walkthrough nor emits
//     screen-highlight:cancelled. The cancelled/finished
//     handlers here are wired for when that port catches
//     up; until then Close is inert and the insert mode is
//     still put back on bank close, logout and shutdown.
//   - Catablepon: magic:curse-rule has no Go seam (the
//     cerberus precedent), so the glare is a Weaken wrapper
//     spell (id 1157, breath animation, hit delay 0, end
//     graphic delayed 56 cycles) whose FinishCast applies
//     the stacking floor(5%) + 1 drain and line directly,
//     instead of the standard curse's non-stacking 5%.
//     Past the drain limit the provider returns nil and the
//     definition's own method attacks, as upstream returns
//     the NPC's own method. The damage roll apart from the
//     Weaken roll uses the melee method (the catablepon's
//     own attack upstream).
//   - Drakes: Go's CombatMethod has AccuracyDefenceType but
//     no accuracyAttackType seam, so the swing is a melee
//     hit (Protect from Melee blocks it, as upstream)
//     rolling melee accuracy against ranged defence;
//     upstream rolls ranged accuracy against ranged
//     defence. The shot is exact.
//   - Peter emits no fossil source yet: nothing in Go asks
//     fossil-island:fossil-drop, so the answerer is inert
//     until fossil sources port. It answers both the typed
//     FossilDropEvent below and the upstream map shape.
package upstreamdelta

import (
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/interfaces"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- shared state (batch3c-prefixed to avoid collisions) ---

type batch3cFlagEvent struct {
	uid   int
	from  int
	to    int
	flags int
}

type batch3cState struct {
	api  *plugins.Api
	emit func(name string, payload any)
	defs *cache.CacheDefinitions

	// Cache-resolved ids; -1 = unresolved (fail closed).
	popoutGroup     int
	popoutButtons   int
	popoutOsm       int
	popoutContainer int
	popoutVarbit    int
	popoutPanels    [3]int // xptracker, loottools, hiscores
	popoutFlags     [3][]batch3cFlagEvent
	bankButton      int
	bankHost        int
	bankNoclick     int
	fossilRareVar   int
	fossilNormalVar int

	savedInsertMode map[*game.Player]bool
	randFloat       func() float64 // test seam; nil = rand/v2
}

func newBatch3cState() *batch3cState {
	s := &batch3cState{
		popoutGroup:     -1,
		popoutButtons:   -1,
		popoutOsm:       -1,
		popoutContainer: -1,
		popoutVarbit:    -1,
		bankButton:      -1,
		bankHost:        -1,
		bankNoclick:     -1,
		fossilRareVar:   -1,
		fossilNormalVar: -1,
		savedInsertMode: map[*game.Player]bool{},
	}
	for i := range s.popoutPanels {
		s.popoutPanels[i] = -1
	}
	return s
}

var batch3c = newBatch3cState()

func (s *batch3cState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
}

func (s *batch3cState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *batch3cState) float() float64 {
	if s.randFloat != nil {
		return s.randFloat()
	}
	return rand.Float64()
}

// SetDefinitionsBatch3C installs the cache definitions and
// resolves every gameval this file needs. The coordinator
// wiring must call it before hub load (the
// SetDefinitionsBatch2C precedent); entries that do not
// resolve stay inert.
func SetDefinitionsBatch3C(defs *cache.CacheDefinitions) {
	batch3c.defs = defs
	batch3c.resolveIDs()
}

func (s *batch3cState) resolveIDs() {
	fresh := newBatch3cState()
	s.popoutGroup, s.popoutButtons, s.popoutOsm = -1, -1, -1
	s.popoutContainer, s.popoutVarbit = -1, -1
	s.popoutPanels, s.popoutFlags = fresh.popoutPanels, fresh.popoutFlags
	s.bankButton, s.bankHost, s.bankNoclick = -1, -1, -1
	s.fossilRareVar, s.fossilNormalVar = -1, -1
	if s.defs == nil {
		return
	}
	iface := func(name string) int {
		if id, ok, err := s.defs.GetInterfaceId(name); err == nil && ok {
			return id
		}
		return -1
	}
	component := func(name string) int {
		if id, ok, err := s.defs.GetComponentId(name); err == nil && ok {
			return id
		}
		return -1
	}
	varbit := func(name string) int {
		if id, ok, err := s.defs.GetVarbitId(name); err == nil && ok {
			return id
		}
		return -1
	}
	s.popoutGroup = iface("popout")
	s.popoutButtons = component("popout:buttons")
	s.popoutOsm = component("popout:osm_buttons")
	s.popoutContainer = component("popout:container")
	s.popoutVarbit = varbit("popout_open")
	for i, name := range []string{"xptracker", "loottools", "hiscores"} {
		s.popoutPanels[i] = iface(name)
	}
	// The panels' interface-flag sends, as captured upstream.
	if uid := component("xptracker:tracker_border"); uid >= 0 {
		s.popoutFlags[0] = []batch3cFlagEvent{{uid, 0, 24, 1 << 6}}
	}
	loot := []batch3cFlagEvent{}
	if uid := component("loottools:ground_items_top"); uid >= 0 {
		loot = append(loot, batch3cFlagEvent{uid, 0, 0, 1 << 1})
	}
	if uid := component("loottools:dropdown_content"); uid >= 0 {
		loot = append(loot, batch3cFlagEvent{uid, 0, 4, 1 << 1})
	}
	for _, kind := range []string{"source", "drop"} {
		for row := 0; row < 10; row++ {
			uid := component("loottools:loottracker_display_" + kind + "_" +
				string(rune('0'+row)))
			if uid < 0 {
				continue
			}
			for slot := 9; slot <= 107; slot += 2 {
				loot = append(loot, batch3cFlagEvent{uid, slot, slot, 1 << 21})
			}
			loot = append(loot, batch3cFlagEvent{uid, 3, 3, 1 << 21})
		}
	}
	s.popoutFlags[1] = loot
	s.bankButton = component("bankmain:bank_tut")
	s.bankHost = component("bankmain:bank_highlight")
	s.bankNoclick = component("bankside:bankside_highlight")
	s.fossilRareVar = varbit("fossil_drop_rare_blocked")
	s.fossilNormalVar = varbit("fossil_drop_blocked")
}

// Transcribed ids (upstream ItemIdentifiers/NpcIdentifiers,
// cache-derived).
const (
	batch3cMspeakAmuletID = 4021 // MSPEAK_AMULET
	batch3cBananaID       = 1963 // BANANA
	batch3cPeterID        = 7772 // PETER

	batch3cSmallFossilID  = 21562 // UNIDENTIFIED_SMALL_FOSSIL
	batch3cMediumFossilID = 21564 // UNIDENTIFIED_MEDIUM_FOSSIL
	batch3cLargeFossilID  = 21566 // UNIDENTIFIED_LARGE_FOSSIL
	batch3cRareFossilID   = 21568 // UNIDENTIFIED_RARE_FOSSIL
)

func batch3cBoolPtr(b bool) *bool { return &b }

// ---------------------------------------------------------------------------
// MonkeySpeak (npcs/MonkeySpeak.plugin.js)
// ---------------------------------------------------------------------------

var (
	// "without-an-m-speak-amulet",
	// "without-wearing-a-m-speak-amulet".
	batch3cWithoutAmulet = regexp.MustCompile(`without-(?:wearing-)?an?-m-speak-amulet`)
	// "with-an-m-speak-amulet",
	// "whilst-wearing-a-m-speak-amulet".
	batch3cWithAmulet = regexp.MustCompile(`(?:with|whilst-wearing)-an?-m-speak-amulet`)

	batch3cNoBananaCond   = regexp.MustCompile(`(?i)doesn't have a banana in their inventory`)
	batch3cHasBananaCond  = regexp.MustCompile(`(?i)has a banana in their inventory`)
	batch3cNeitherCond    = regexp.MustCompile(`(?i)has not taunted or cautioned`)
	batch3cNotTauntedCond = regexp.MustCompile(`(?i)has not taunted`)
	batch3cTauntedCond    = regexp.MustCompile(`(?i)has taunted`)
	batch3cNotCautionCond = regexp.MustCompile(`(?i)has not cautioned`)
	batch3cCautionedCond  = regexp.MustCompile(`(?i)has cautioned`)
)

const (
	batch3cMonkeyMadnessII = "monkey_madness_ii"
	batch3cBlueMonkeyPage  = "Blue monkey"
	batch3cCarpetPage      = "Monkey (magic carpet)"
	batch3cTauntedAttr     = "monkey-speak:blue-monkey-taunted"
	batch3cCautionedAttr   = "monkey-speak:blue-monkey-cautioned"
	batch3cGiveBananaStep  = "xABltn"
)

// Line text -> [attribute, value]. Ours upstream: the Wiki
// doesn't say what clears either state; Calm and Reassure
// do. The cautioned entries serve the transcript's
// Caution/Reassure menu, which the parsed transcript can't
// reach today, so cautioned stays false in practice.
var batch3cBlueMonkeyLines = map[string]struct {
	attr  string
	value bool
}{
	"Hey monkey, your mother was an inedible seaweed sandwich!":                     {batch3cTauntedAttr, true},
	"I'm sorry for insulting you. Is there anything I can do to make it up to you?": {batch3cTauntedAttr, false},
	"Hey monkey, take your time getting the nut ok?":                                {batch3cCautionedAttr, true},
	"Look, never mind about taking your time, I'm sure things will be ok.":          {batch3cCautionedAttr, false},
}

func (s *batch3cState) batch3cUnderstandsMonkey(player *game.Player) bool {
	if player == nil {
		return false
	}
	if equipment := player.Equipment(); equipment != nil {
		if amulet := equipment.ItemAt(game.AmuletSlot); amulet.IsValid() &&
			amulet.ID() == batch3cMspeakAmuletID {
			return true
		}
	}
	request := &game.QuestStateRequest{Player: player, Key: batch3cMonkeyMadnessII}
	s.emitEvent("quest:is-complete", request)
	return request.Answered && request.Complete
}

// batch3cMonkeyVariant picks the understood or the
// untranslated standard section, per page.
func (s *batch3cState) batch3cMonkeyVariant(e *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if e == nil || e.Player == nil {
		return nil
	}
	for _, page := range e.Pages {
		var without, understood string
		for _, variant := range page.Variants {
			if !strings.HasPrefix(variant, "standard") {
				continue
			}
			if without == "" && batch3cWithoutAmulet.MatchString(variant) {
				without = variant
			}
			if understood == "" && batch3cWithAmulet.MatchString(variant) {
				understood = variant
			}
		}
		if without == "" || understood == "" {
			continue
		}
		if s.batch3cUnderstandsMonkey(e.Player) {
			return plugins.DialogueVariantOnPage(page.Page, understood)
		}
		return plugins.DialogueVariantOnPage(page.Page, without)
	}
	return nil
}

func batch3cOnPage(pages []plugins.NpcDialoguePage, page string) bool {
	for _, entry := range pages {
		if entry.Page == page {
			return true
		}
	}
	return false
}

func batch3cOnTranscriptPage(pages []game.TranscriptPageRef, page string) bool {
	for _, entry := range pages {
		if entry.Page == page {
			return true
		}
	}
	return false
}

// batch3cMonkeyCondition answers the magic-carpet banana
// conditions and the blue monkey's taunted/cautioned ones.
func batch3cMonkeyCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e == nil || e.Player == nil {
		return nil
	}
	if batch3cOnPage(e.Pages, batch3cCarpetPage) {
		hasBanana := e.Player.Inventory() != nil &&
			e.Player.Inventory().Contains(batch3cBananaID)
		if batch3cNoBananaCond.MatchString(e.Text) {
			return batch3cBoolPtr(!hasBanana)
		}
		if batch3cHasBananaCond.MatchString(e.Text) {
			return batch3cBoolPtr(hasBanana)
		}
	}
	if batch3cOnPage(e.Pages, batch3cBlueMonkeyPage) {
		taunted := e.Player.GetAttribute(batch3cTauntedAttr) == true
		cautioned := e.Player.GetAttribute(batch3cCautionedAttr) == true
		switch {
		case batch3cNeitherCond.MatchString(e.Text):
			return batch3cBoolPtr(!taunted && !cautioned)
		case batch3cNotTauntedCond.MatchString(e.Text):
			return batch3cBoolPtr(!taunted)
		case batch3cTauntedCond.MatchString(e.Text):
			return batch3cBoolPtr(taunted)
		case batch3cNotCautionCond.MatchString(e.Text):
			return batch3cBoolPtr(!cautioned)
		case batch3cCautionedCond.MatchString(e.Text):
			return batch3cBoolPtr(cautioned)
		}
	}
	return nil
}

// batch3cTrackBlueMonkey records the taunt/calm (and
// caution/reassure) lines as they are spoken.
func batch3cTrackBlueMonkey(payload any) {
	e, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || e == nil || e.Player == nil ||
		!batch3cOnTranscriptPage(e.Pages, batch3cBlueMonkeyPage) {
		return
	}
	if change, ok := batch3cBlueMonkeyLines[e.Text]; ok {
		e.Player.SetAttribute(change.attr, change.value)
	}
}

// batch3cGiveBanana is the magic-carpet monkey's banana
// hand-over step.
func batch3cGiveBanana(payload any) {
	e, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || e == nil || e.Player == nil ||
		e.StepID != batch3cGiveBananaStep ||
		!batch3cOnTranscriptPage(e.Pages, batch3cCarpetPage) {
		return
	}
	if inventory := e.Player.Inventory(); inventory != nil &&
		inventory.Contains(batch3cBananaID) {
		inventory.DeleteNumber(batch3cBananaID, 1)
		inventory.RefreshItems()
	}
	e.Handled = true
}

// MonkeySpeakPlugin is npcs/MonkeySpeak.
var MonkeySpeakPlugin = plugins.Plugin{
	Name:        "MonkeySpeak",
	Description: "Lets monkeys with an M'speak amulet section talk in words to a player wearing the amulet or past Monkey Madness II.",
	Register: func(api *plugins.Api) {
		batch3c.attach(api)
		api.OnNpcDialogueVariant(batch3c.batch3cMonkeyVariant)
		api.OnNpcDialogueCondition(batch3cMonkeyCondition)
		api.OnCustomEvent("npc-dialogue:line", batch3cTrackBlueMonkey)
		api.OnCustomEvent("npc-dialogue:action", batch3cGiveBanana)
	},
}

// ---------------------------------------------------------------------------
// AliLeafletDropper (npcs/AliLeafletDropper.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch3cAliPage     = "Ali the Leaflet Dropper"
	batch3cAliID       = 5956 // ali_leaflet_dropper
	batch3cFlyerID     = 7922 // leaflet_dropper_flyer "Al kharid flyer"
	batch3cReceiveStep = "WQ9ux6"

	batch3cFlyerGiveCond = "If the player does not have an Al kharid flyer:"
	batch3cFlyerHasCond  = "If the player already has an Al kharid flyer:"
	batch3cFlyerFullCond = "If the player has a full inventory:"

	// Ours upstream: Take-flyer with a flyer already held or
	// a full backpack is not captured; these are the Talk-to
	// transcript's lines for the same two cases.
	batch3cFlyerHasLine  = "Are you trying to be funny or has age turned your brain to mush? Look at the flyer you already have!"
	batch3cFlyerFullLine = "I'd give you a flyer but it looks like your hands are full. Come back when you have space for my flyer."

	batch3cFlyerText = "<col=000080>Come to the Al Kharid Market place! High quality<br>" +
		"<col=000080>produce at low, low prices! Show this flyer to a<br>" +
		"<col=000080>merchant for money off your next purchase, courtesy<br>" +
		"<col=000080>of Ali Morrisane!"
	batch3cFlyerOutOfDate = "You notice that the money off voucher is out of date."
)

// Take-flyer lines with their head animations (chatbored1,
// then chatquiz3).
var batch3cTakeFlyerLines = []struct {
	text string
	anim int
}{
	{"Here! Take one and let me get back to work.", 562},
	{"I still have hundreds of these flyers to hand out, I wonder if Ali would notice if I quietly dumped them somewhere?", 556},
}

// Ours upstream: only a flyer in the backpack counts as
// held; neither source says about the bank.
func batch3cHasFlyer(player *game.Player) bool {
	return player != nil && player.Inventory() != nil &&
		player.Inventory().Contains(batch3cFlyerID)
}

func batch3cHasRoom(player *game.Player) bool {
	return player != nil && player.Inventory() != nil &&
		player.Inventory().GetFreeSlots() > 0
}

func batch3cIsAli(npcID int, pages []plugins.NpcDialoguePage) bool {
	return npcID == batch3cAliID && batch3cOnPage(pages, batch3cAliPage)
}

// batch3cFlyerCondition answers the three sibling flyer
// conditions: the first true one plays.
func batch3cFlyerCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e == nil || e.Player == nil || !batch3cIsAli(e.NpcID, e.Pages) {
		return nil
	}
	switch e.Text {
	case batch3cFlyerGiveCond:
		return batch3cBoolPtr(!batch3cHasFlyer(e.Player) && batch3cHasRoom(e.Player))
	case batch3cFlyerHasCond:
		return batch3cBoolPtr(batch3cHasFlyer(e.Player))
	case batch3cFlyerFullCond:
		return batch3cBoolPtr(!batch3cHasFlyer(e.Player) && !batch3cHasRoom(e.Player))
	}
	return nil
}

// batch3cReceiveFlyer is the transcript's "receive" step.
func batch3cReceiveFlyer(payload any) {
	e, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || e == nil || e.Player == nil || e.Action != "receive" ||
		e.StepID != batch3cReceiveStep || e.NPCID != batch3cAliID ||
		!batch3cOnTranscriptPage(e.Pages, batch3cAliPage) {
		return
	}
	e.Handled = true
	// The backpack could have changed since the condition
	// was answered.
	if batch3cHasFlyer(e.Player) || !batch3cHasRoom(e.Player) {
		line := batch3cFlyerFullLine
		if batch3cHasFlyer(e.Player) {
			line = batch3cFlyerHasLine
		}
		e.Steps = []definition.DialogueStep{
			{NPCText: line, HasNPC: true},
			{Type: "end"},
		}
		return
	}
	e.Player.Inventory().Adds(batch3cFlyerID, 1)
}

// batch3cTakeFlyer: the flyer goes in on the click tick,
// with the first line.
func batch3cTakeFlyer(e *plugins.NpcInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	npcID := batch3cAliID
	if e.NPC != nil {
		npcID = e.NPC.ID
	} else if e.NpcID != 0 {
		npcID = e.NpcID
	}
	chain := game.NewDialogueChainBuilder()
	switch {
	case batch3cHasFlyer(e.Player):
		chain.Add(game.NewNpcDialogue(0, npcID, batch3cFlyerHasLine))
	case !batch3cHasRoom(e.Player):
		chain.Add(game.NewNpcDialogue(0, npcID, batch3cFlyerFullLine))
	default:
		e.Player.Inventory().Adds(batch3cFlyerID, 1)
		for i, line := range batch3cTakeFlyerLines {
			chain.Add(game.NewNpcDialogue(i, npcID, line.text).
				WithExpression(game.DialogueExpression(line.anim)))
		}
	}
	if manager := e.Player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
	return true
}

// batch3cReadFlyer shows the flyer in an object box, then
// the out-of-date message box. Nothing is used up.
func batch3cReadFlyer(e *plugins.PluginItemActionEvent) bool {
	if e == nil || e.Player == nil || e.ItemID != batch3cFlyerID {
		return false
	}
	if manager := e.Player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, batch3cFlyerID, batch3cFlyerText)).
			Add(game.NewStatementDialogue(1, batch3cFlyerOutOfDate)))
	}
	return true
}

// AliLeafletDropperPlugin is npcs/AliLeafletDropper.
var AliLeafletDropperPlugin = plugins.Plugin{
	Name:        "AliLeafletDropper",
	Description: "Ali the Leaflet Dropper in Al Kharid hands out the Al kharid flyer (Take-flyer and his Talk-to), and the flyer can be read.",
	Register: func(api *plugins.Api) {
		batch3c.attach(api)
		api.OnNpcInteraction(batch3cAliPage, map[string]plugins.NpcInteractionHandler{
			"Take-flyer": batch3cTakeFlyer,
		})
		api.OnNpcDialogueCondition(batch3cFlyerCondition)
		api.OnCustomEvent("npc-dialogue:action", batch3cReceiveFlyer)
		api.OnItemActionNamed("Al kharid flyer",
			map[string]plugins.ItemActionHandler{"Read": batch3cReadFlyer}, nil)
	},
}

// ---------------------------------------------------------------------------
// PopoutPanel (interface/PopoutPanel.plugin.js)
// ---------------------------------------------------------------------------

const batch3cPopoutSetupScript = 5354 // toplevel_setup_popout

// batch3cPopoutSender is the session surface the popout
// buttons send through; *session.Session satisfies it.
type batch3cPopoutSender interface {
	GetVarbit(id int) int
	SendVarbit(id, value int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

// batch3cPanelIndex is the panel a click names, or -1:
// desktop buttons are slots 0-2, mobile buttons the even
// child before each icon.
func (s *batch3cState) batch3cPanelIndex(buttonID, slot int) int {
	if slot < 0 {
		return -1
	}
	if s.popoutButtons >= 0 && buttonID == s.popoutButtons {
		if slot < 3 {
			return slot
		}
		return -1
	}
	if s.popoutOsm >= 0 && buttonID == s.popoutOsm && slot%2 == 0 {
		if slot/2 < 3 {
			return slot / 2
		}
	}
	return -1
}

func (s *batch3cState) batch3cPopoutClick(e *plugins.InterfaceActionClickEvent) {
	if e == nil || e.Handled || e.Player == nil || e.Player.Session == nil {
		return
	}
	groupID := e.GroupID
	if !e.HasGroupID {
		groupID = e.ButtonID >> 16
	}
	if s.popoutGroup < 0 || groupID != s.popoutGroup ||
		s.popoutContainer < 0 || s.popoutVarbit < 0 {
		return
	}
	slot := -1
	if e.HasSlot {
		slot = e.Slot
	}
	panel := s.batch3cPanelIndex(e.ButtonID, slot)
	if panel < 0 || s.popoutPanels[panel] < 0 {
		return
	}
	sender, ok := e.Player.Session.(batch3cPopoutSender)
	if !ok {
		return
	}
	e.Handled = true
	value := panel + 1
	if sender.GetVarbit(s.popoutVarbit) == value {
		// Close: the op on the open panel's button.
		sender.SendVarbit(s.popoutVarbit, 0)
		sender.CloseSubInterface(s.popoutContainer)
	} else {
		sender.SendVarbit(s.popoutVarbit, value)
		sender.SendSubInterface(s.popoutContainer, s.popoutPanels[panel], 1)
		for _, flag := range s.popoutFlags[panel] {
			sender.SendInterfaceFlagsRange(flag.uid, flag.from, flag.to, flag.flags)
		}
	}
	sender.SendClientScript(batch3cPopoutSetupScript)
}

// PopoutPanelPlugin is interface/PopoutPanel.
var PopoutPanelPlugin = plugins.Plugin{
	Name:        "PopoutPanel",
	Description: "Popout panel buttons (mobile): open and close the XP tracker, loot tools and hiscores in the panel.",
	Register: func(api *plugins.Api) {
		batch3c.attach(api)
		api.OnInterfaceActionClick(batch3c.batch3cPopoutClick)
	},
}

// ---------------------------------------------------------------------------
// BankTutorial (interface/BankTutorial.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch3cBankTutorialKey  = "bank-tutorial"
	batch3cInsertModeVarbit = 3959
	batch3cMeslayerClose    = 101
	batch3cMeslayerAmount   = 11
	batch3cNoclickScript    = 3406
	batch3cNoclickClear     = 3407
	// The bank's mounts in toplevel_osrs_stretch, as
	// Bank.open uses them.
	batch3cBankMainTarget = (161 << 16) | 16
	batch3cBankSideTarget = (161 << 16) | 74
)

// batch3cBankSender is the session surface the tutorial
// sends through; *session.Session satisfies it.
type batch3cBankSender interface {
	SendVarbit(id, value int)
	CloseSubInterface(targetUID int)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
}

// The 16 walkthrough steps, transcribed from
// interface/data/bank-tutorial.json: focus is
// highlight_screen (3409) args after the host (x, y, width,
// height, x anchor, y anchor, opacity, dim); text is
// highlight_textbox (3413). The text flag (true upstream)
// has no leg in the Go ScreenHighlight port; see the file
// header.
var batch3cBankTutorialSteps = []struct {
	focus []any
	text  string
}{
	{[]any{0, 0, 0, 0, 2, 2, 100, true},
		"This is your bank. No one else can touch it but you."},
	{[]any{0, 0, 0, 0, 2, 2, 100, true},
		"The bank is used to <col=ffffff>store</col> your items. You can click on an item in your inventory to <col=ffffff>move it into your bank</col>."},
	{[]any{44, 44, 40, 3, 2, 2, 100, false},
		"If you want to move <col=ffffff>everything</col> from your <col=ffffff>inventory</col> into the bank, you can use the <col=ffffff>deposit all button</col>."},
	{[]any{44, 44, 3, 3, 2, 2, 100, false},
		"This is the <col=ffffff>deposit worn button</col> that will move <col=ffffff>all</col> your <col=ffffff>worn</col> items into the bank for you."},
	{[]any{44, 44, 77, 3, 2, 2, 100, false},
		"This is the <col=ffffff>Empty containers button</col> that will empty <col=ffffff>most containers</col> straight into the bank for you."},
	{[]any{0, 0, 0, 0, 2, 2, 100, true},
		"If you want to deposit or withdraw <col=ffffff>more than one item</col>, you can <col=ffffff>right-click</col> on the item and select a <col=ffffff>quantity</col> of the item to withdraw."},
	{[]any{192, 44, 83, 3, 0, 2, 100, false},
		"You can also <col=ffffff>change the amount</col> of items moved by changing the <col=ffffff>quantity buttons</col>."},
	{[]any{44, 44, 40, 3, 0, 2, 100, false},
		"You can also withdraw items as <col=ffffff>bank notes</col>. You withdraw an item as a bank note by toggling <col=ffffff>this option</col> so the button appears <col=ffffff>red</col>. Items that <col=ffffff>stack and untradable items can't be withdrawn as bank notes<col=ffffff>."},
	{[]any{44, 44, 40, 3, 0, 2, 100, false},
		"<col=ffffff>Bank notes</col> are useful when you need to <col=ffffff>transfer a large amount of goods</col> around the game. You are able to sell them using the Grand Exchange, to stores and to other players. <col=ffffff>To turn them back into items, deposit them into the bank and withdraw them as an item</col>."},
	{[]any{44, 44, 3, 3, 0, 2, 100, false},
		"You can drag items around the bank to move them. There are <col=ffffff>two types of item movement</col>, swap and insert. If you have <col=ffffff>swap</col> selected, when you <col=ffffff>drag an item onto another</col> in the bank then the <col=ffffff>items will swap position</col> with each other."},
	{[]any{44, 44, 3, 3, 0, 2, 100, false},
		"If you have <col=ffffff>insert</col> selected, when you <col=ffffff>drag an item onto another</col>, the item you are dragging will be <col=ffffff>moved into the position of the other item</col>. Items will then be shifted up or down, based on the initial position of the dragged item."},
	{[]any{409, 46, 40, 32, 0, 0, 100, false},
		"Here you can <col=ffffff>create or manage your bank tabs</col>. If you have space, there will be a <col=ffffff>tab with a + icon</col> on it. You can <col=ffffff>drag an item onto it to create a bank tab</col>. You can <col=ffffff>right-click on a tab </col>and select <col=ffffff>'Collapse tab'</col> to remove the tab and <col=ffffff>move the items</col> in the tab <col=ffffff>to the main bank tab</col>. You can have a maximum of 9 custom tabs."},
	{[]any{44, 44, 324, 3, 0, 2, 100, false},
		"If you want to <col=ffffff>stop items moving around your bank</col> when you withdraw an item, you can <col=ffffff>create a placeholder</col> to keep an unusable copy in your bank. Simply<col=ffffff> right-click on an item</col> in the bank and <col=ffffff>click on the placeholder option</col>. Alternatively, you can <col=ffffff>toggle</col> on the <col=ffffff>placeholder button</col> to <col=ffffff>automatically create a placeholder</col> when withdrawing an item."},
	{[]any{0, 0, 0, 0, 2, 2, 100, true},
		"You can <col=ffffff>equip items</col> while the <col=ffffff>bank is open</col>. To do this,<col=ffffff> withdraw the armour and weapons</col> you want, then <col=ffffff>right-click the item and click the wear option</col>. You can also <col=ffffff>eat and drink</col> items in your inventory while the <col=ffffff>bank is open</col> too, by <col=ffffff>selecting the eat or drink option</col> instead."},
	{[]any{44, 44, 3, 33, 2, 0, 100, false},
		"Alternatively, you can access the <col=ffffff>equipment tab</col> here and equip items in your inventory by <col=ffffff>left-clicking instead</col>."},
	{[]any{55, 29, 3, 3, 0, 0, 100, false},
		"Finally, you can see your available bank space and access <col=ffffff>bank settings</col> here. In the bank settings, you will find <col=ffffff>various options</col> such as one that allows you to fill your bank with <col=ffffff>bank fillers</col>, or one that allows you to <col=ffffff>lock inventory slots</col> you don't want to deposit. One even <col=ffffff>hides the bank tutorial button</col>!"},
}

func batch3cBankSenderOf(player *game.Player) batch3cBankSender {
	if player == nil || player.Session == nil {
		return nil
	}
	sender, _ := player.Session.(batch3cBankSender)
	return sender
}

// batch3cReopenBank closes the bank and opens it again, as
// live does around the walkthrough.
func (s *batch3cState) batch3cReopenBank(player *game.Player) {
	if sender := batch3cBankSenderOf(player); sender != nil {
		sender.CloseSubInterface(batch3cBankMainTarget)
		sender.SendInterfaceScriptWithArgs(batch3cMeslayerClose,
			game.ClientScriptInt(batch3cMeslayerAmount))
		sender.SendInterfaceScriptWithArgs(batch3cNoclickClear,
			game.ClientScriptInt(s.bankNoclick))
		sender.CloseSubInterface(batch3cBankSideTarget)
	}
	game.BankOpen(player)
}

// batch3cRestoreInsertMode puts the player's own swap/
// insert mode back, if the walkthrough switched it.
func (s *batch3cState) batch3cRestoreInsertMode(player *game.Player) {
	if player == nil {
		return
	}
	if saved, ok := s.savedInsertMode[player]; ok {
		game.BankSetInsertMode(player, saved)
		delete(s.savedInsertMode, player)
	}
}

func (s *batch3cState) batch3cStartBankTutorial(payload any) {
	e, ok := payload.(*plugins.WidgetActionEvent)
	if !ok || e == nil || e.Handled || e.Player == nil ||
		s.bankButton < 0 || s.bankHost < 0 || s.bankNoclick < 0 {
		return
	}
	var widgetID int32
	switch packet := e.Packet.(type) {
	case protocol.WidgetAction:
		widgetID = packet.WidgetID
	case *protocol.WidgetAction:
		if packet == nil {
			return
		}
		widgetID = packet.WidgetID
	default:
		return
	}
	player := e.Player
	if int(widgetID) != s.bankButton || !game.BankIsOpen(player) ||
		batch3cBankSenderOf(player) == nil {
		return
	}
	e.Handled = true
	// Clicking the button again starts over from the first
	// step: the saved mode is the player's own, restored
	// before it is saved afresh.
	s.batch3cRestoreInsertMode(player)
	s.savedInsertMode[player] = game.BankInsertMode(player)
	game.BankSetInsertMode(player, false)
	batch3cBankSenderOf(player).SendVarbit(batch3cInsertModeVarbit, 0)
	s.batch3cReopenBank(player)
	if !game.BankIsOpen(player) {
		s.batch3cRestoreInsertMode(player)
		return
	}
	batch3cBankSenderOf(player).SendInterfaceScriptWithArgs(
		batch3cNoclickScript, game.ClientScriptInt(s.bankNoclick))
	steps := make([]interfaces.HighlightStep, len(batch3cBankTutorialSteps))
	for i, step := range batch3cBankTutorialSteps {
		steps[i] = interfaces.HighlightStep{
			FocusScript: 3409,
			FocusArgs:   step.focus,
			TextScript:  3413,
			Text:        step.text,
			Final:       i == len(batch3cBankTutorialSteps)-1,
		}
	}
	// Upstream also passes finishStep: false, closable:
	// true and no hint; the Go ScreenHighlight port has no
	// legs for them yet (see the file header).
	s.emitEvent("screen-highlight:show", &interfaces.HighlightRequest{
		Player: player,
		Key:    batch3cBankTutorialKey,
		Host:   s.bankHost,
		Colour: -1,
		Steps:  steps,
	})
}

// batch3cHighlightEnded reads a screen-highlight:finished /
// :cancelled payload ({player, key} upstream; the Go port
// emits the map form).
func batch3cHighlightEnded(payload any) (*game.Player, string) {
	if m, ok := payload.(map[string]any); ok {
		player, _ := m["player"].(*game.Player)
		key, _ := m["key"].(string)
		return player, key
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer && !value.IsNil() &&
		value.Elem().Kind() == reflect.Struct {
		elem := value.Elem()
		var player *game.Player
		var key string
		if field := elem.FieldByName("Player"); field.IsValid() {
			player, _ = field.Interface().(*game.Player)
		}
		if field := elem.FieldByName("Key"); field.IsValid() &&
			field.Kind() == reflect.String {
			key = field.String()
		}
		return player, key
	}
	return nil, ""
}

// batch3cBankTutorialEnded: Finish, or Close before it:
// the same, as captured.
func (s *batch3cState) batch3cBankTutorialEnded(payload any) {
	player, key := batch3cHighlightEnded(payload)
	if player == nil || key != batch3cBankTutorialKey {
		return
	}
	s.batch3cRestoreInsertMode(player)
	if game.BankIsOpen(player) {
		s.batch3cReopenBank(player)
	}
}

// batch3cBankClosed: the bank closed mid-walkthrough, the
// walkthrough went with it; only the mode is put back.
func (s *batch3cState) batch3cBankClosed(payload any) {
	var event game.InterfaceClosedEvent
	switch e := payload.(type) {
	case game.InterfaceClosedEvent:
		event = e
	case *game.InterfaceClosedEvent:
		if e == nil {
			return
		}
		event = *e
	default:
		return
	}
	if event.InterfaceID == game.BankMainInterfaceID {
		s.batch3cRestoreInsertMode(event.Player)
	}
}

// BankTutorialPlugin is interface/BankTutorial.
var BankTutorialPlugin = plugins.Plugin{
	Name:        "BankTutorial",
	Description: "The bank's tutorial button: the 16-step screen highlight walkthrough of the bank.",
	Register: func(api *plugins.Api) {
		batch3c.attach(api)
		api.OnCustomEvent("player:widget-action", batch3c.batch3cStartBankTutorial)
		api.OnCustomEvent("screen-highlight:finished", batch3c.batch3cBankTutorialEnded)
		api.OnCustomEvent("screen-highlight:cancelled", batch3c.batch3cBankTutorialEnded)
		api.OnCustomEvent("interface:closed", batch3c.batch3cBankClosed)
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			if e != nil {
				batch3c.batch3cRestoreInsertMode(e.Player)
			}
		})
		api.OnServerShutdown(func(*plugins.ServerLifecycleEvent) {
			// The shutdown save (after this hook, without
			// logouts) keeps everyone's own mode.
			for player := range batch3c.savedInsertMode {
				batch3c.batch3cRestoreInsertMode(player)
			}
		})
	},
}

// ---------------------------------------------------------------------------
// Catablepon (npcs/Catablepon.plugin.js, members: false)
// ---------------------------------------------------------------------------

var batch3cCatableponIDs = []int{2474, 2475, 2476} // sos_pest_catablepon, _2, _3

const (
	batch3cBreathAnim     = 4272 // catpon_attack_breath
	batch3cWeakenSpellID  = 1157
	batch3cWeakenCastGfx  = 105 // weaken_casting
	batch3cWeakenTravel   = 106 // weaken_travel
	batch3cWeakenImpact   = 107 // weaken_impact
	batch3cSplashGraphic  = 85  // failedspell_impact
	batch3cImpactDelay    = 56  // cycles, to the projectile's end
	batch3cGraphicHigh    = 100
	batch3cGraphicMiddle  = 50
	batch3cWeakenedLine   = "You feel weakened."
	batch3cGlareSpellXP   = 21 // Weaken's base/splash XP
	batch3cGlareSpellTick = 5  // Weaken's own attack speed
)

// batch3cDrainLimit is the Strength the glare can still
// take before it stops (Wiki: 8% + 3 of the base level;
// the 8% rounds down, as the Wiki gives no rounding).
func batch3cDrainLimit(base int) int { return base*8/100 + 3 }

// batch3cGlareDrain is floor(5%) + 1 of the current level.
func batch3cGlareDrain(current int) int { return current*5/100 + 1 }

// batch3cGlares reports whether the glare is still used on
// target: a player drained by less than the limit.
func batch3cGlares(target *game.Mobile) bool {
	if target == nil {
		return false
	}
	player := target.AsPlayer()
	if player == nil || player.Skills() == nil {
		return false
	}
	base := player.Skills().MaxLevel(game.SkillStrength)
	return base-player.Skills().CurrentLevel(game.SkillStrength) <
		batch3cDrainLimit(base)
}

func batch3cIsCatablepon(mobile *game.Mobile) bool {
	if mobile == nil {
		return false
	}
	npc := mobile.AsNPC()
	if npc == nil {
		return false
	}
	for _, id := range batch3cCatableponIDs {
		if npc.ID == id {
			return true
		}
	}
	return false
}

// batch3cGlareSpell is Weaken cast with the breath,
// landing on the cast's tick. It wraps the registered
// Weaken spell when one is installed (XP, cast checks) and
// applies the glare's own drain in FinishCast, there being
// no magic:curse-rule seam in Go.
type batch3cGlareSpell struct{ base game.CombatSpell }

func (s *batch3cGlareSpell) SpellID() int    { return batch3cWeakenSpellID }
func (s *batch3cGlareSpell) MaximumHit() int { return 0 }
func (s *batch3cGlareSpell) BaseExperience() int {
	if s.base != nil {
		return s.base.BaseExperience()
	}
	return batch3cGlareSpellXP
}
func (s *batch3cGlareSpell) SplashExperience() int {
	if s.base != nil {
		return s.base.SplashExperience()
	}
	return batch3cGlareSpellXP
}
func (s *batch3cGlareSpell) AttackSpeed() int { return batch3cGlareSpellTick }
func (s *batch3cGlareSpell) HitDelay() int    { return 0 }
func (s *batch3cGlareSpell) SpellRadius() int { return 0 }
func (s *batch3cGlareSpell) CanCast(caster *game.Player, consume bool) bool {
	if s.base != nil {
		return s.base.CanCast(caster, consume)
	}
	return true
}
func (s *batch3cGlareSpell) CanCastOnTarget(*game.Player, *game.Mobile) bool {
	return true
}

// StartCast plays the breath, the casting graphic and the
// travel projectile. The cast/impact area sounds (3011 /
// 3010, splash 227) come from the magic method's pickers by
// spell id.
func (s *batch3cGlareSpell) StartCast(caster, target *game.Mobile) {
	if caster == nil || target == nil {
		return
	}
	caster.PerformAnimation(batch3cBreathAnim, 0)
	caster.PerformGraphic(batch3cWeakenCastGfx, batch3cGraphicHigh, 0)
	source := batch3cProjectileMobile(caster)
	victim := batch3cProjectileMobile(target)
	if source != nil && victim != nil {
		game.CreateProjectile(source, victim, batch3cWeakenTravel,
			0, 20, 43, 31).SendProjectile()
	}
}

// FinishCast: a landed glare shows its impact graphic
// delayed to the projectile's end, lowers Strength by
// floor(5% of current) + 1 stacking on a lowered level,
// and says so on the cast's tick. A splash shows the
// failed-spell graphic instead and drains nothing.
func (s *batch3cGlareSpell) FinishCast(attacker, target *game.Mobile, accurate bool, _ int) {
	if target == nil {
		return
	}
	if !accurate {
		target.PerformGraphic(batch3cSplashGraphic, batch3cGraphicMiddle, batch3cImpactDelay)
		return
	}
	target.PerformGraphic(batch3cWeakenImpact, batch3cGraphicHigh, batch3cImpactDelay)
	if !batch3cIsCatablepon(attacker) {
		return
	}
	player := target.AsPlayer()
	if player == nil || player.Skills() == nil {
		return
	}
	skills := player.Skills()
	current := skills.CurrentLevel(game.SkillStrength)
	skills.SetCurrentLevelCombat(game.SkillStrength,
		max(0, current-batch3cGlareDrain(current)))
	skills.UpdateSkill(game.SkillStrength)
	player.SendMessage(batch3cWeakenedLine)
}

// batch3cGlareMethod is the catablepon's glare: the shared
// magic method with the glare spell set, the damage rolled
// apart, at the catablepon's own attack speed.
type batch3cGlareMethod struct {
	game.BaseCombatMethod
	spell *batch3cGlareSpell
}

func (m *batch3cGlareMethod) Type() game.CombatType { return game.CombatTypeMagic }

func (m *batch3cGlareMethod) Start(attacker, target *game.Mobile) {
	attacker.GetCombat().SetCastSpell(m.spell)
	game.MagicMethod.Start(attacker, target)
}

// Hits: the Weaken's own roll decides only the drain and
// its impact or splash. The damage is rolled apart (the
// catablepon's own attack: its stab accuracy and max hit);
// Protect from Magic still applies, as the hit is the
// spell's.
func (m *batch3cGlareMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	hits := game.MagicMethod.Hits(attacker, target)
	noAfterEffects := false
	for _, hit := range hits {
		roll := game.NewPendingHitConfig(attacker, target, game.MeleeMethod,
			game.PendingHitConfig{
				Delay:                 0,
				HandleAfterHitEffects: &noAfterEffects,
				Ordinary:              true,
			})
		hit.SetTotalDamage(roll.TotalDamage())
	}
	return hits
}

// AttackSpeed is the catablepon's own 4 ticks, not the
// stored Weaken's 5.
func (m *batch3cGlareMethod) AttackSpeed(attacker *game.Mobile) int {
	return m.BaseCombatMethod.AttackSpeed(attacker)
}

func (m *batch3cGlareMethod) AttackDistance(attacker *game.Mobile) int {
	return game.MagicMethod.AttackDistance(attacker)
}

func (m *batch3cGlareMethod) CanAttack(attacker, target *game.Mobile) bool {
	return game.MagicMethod.CanAttack(attacker, target)
}

func (m *batch3cGlareMethod) CanPursue(attacker, target *game.Mobile) bool {
	return game.MagicMethod.CanPursue(attacker, target)
}

func (m *batch3cGlareMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	game.MagicMethod.HandleAfterHitEffects(hit)
}

func (m *batch3cGlareMethod) Finished(attacker, _ *game.Mobile) {
	attacker.GetCombat().SetPreviousCast(m.spell)
	attacker.GetCombat().SetCastSpell(nil)
}

// batch3cCatableponMethod is the per-lookup provider: the
// glare while the target can still be drained, else nil so
// the catablepon keeps its own (definition) method.
func batch3cCatableponMethod(npc *game.NPC) any {
	if npc == nil || !batch3cGlares(npc.GetCombat().Target()) {
		return nil
	}
	return &batch3cGlareMethod{
		spell: &batch3cGlareSpell{base: game.GetCombatSpell(batch3cWeakenSpellID)},
	}
}

// CatableponPlugin is npcs/Catablepon (members: false).
var CatableponPlugin = plugins.Plugin{
	Name:        "Catablepon",
	Description: "Catablepons cast their weakening glare (Weaken) on players until 8% + 3 of their Strength is drained.",
	Register: func(api *plugins.Api) {
		batch3c.attach(api)
		api.RegisterNpcCombatMethodProvider(batch3cCatableponIDs,
			batch3cCatableponMethod, false)
	},
}

// ---------------------------------------------------------------------------
// Peter (npcs/Peter.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch3cPeterPage        = "Peter"
	batch3cPeterToggleVar   = "context-menu-toggle-fossils-option"
	batch3cRareFossilAttr   = "fossil-island:rare-fossils-blocked"
	batch3cNormalFossilAttr = "fossil-island:fossils-blocked"
)

// Transcript condition step ids -> [rare, true when the
// flag is blocked].
var batch3cPeterConditions = map[string]struct {
	rare        bool
	whenBlocked bool
}{
	"h7oPQC": {true, false}, "PxbFTf": {true, true},
	"vyf_MS": {false, false}, "ECueIP": {false, true},
	"fOP2Dx": {true, false}, "qyfunx": {true, true},
	"vGxEpp": {false, false}, "KF02ub": {false, true},
}

// Peter's confirming lines -> [rare, blocked]: the varbit
// changes as he says them, after the player's own "Yes I'm
// sure." line.
var batch3cPeterConfirmations = map[string]struct {
	rare    bool
	blocked bool
}{
	"So be it, I'll spread the word, rare fossils won't drop for you anymore. Come back to me if you change your mind.":             {true, true},
	"Of course you are! I'll get the word out and you'll start to see rare fossils drop again.":                                     {true, false},
	"Fine... I'll spread the word, you won't see fossils dropped on the island anymore... Come back to me if you change your mind.": {false, true},
	"Of course you are! I'll get the word out and you'll start to see fossils drop again.":                                          {false, false},
	"That has been done, rare fossils won't drop for you anymore. Come back to me if you change your mind.":                         {true, true},
	"Excellent, you'll start to see rare fossils showing up on the island again.":                                                   {true, false},
	"Fine, regular fossils won't drop for you anymore. Come back to me if you change your mind":                                     {false, true},
	"Great! You'll start to see fossils showing up on the island again.":                                                            {false, false},
}

func batch3cFossilAttr(rare bool) string {
	if rare {
		return batch3cRareFossilAttr
	}
	return batch3cNormalFossilAttr
}

func batch3cFossilBlocked(player *game.Player, rare bool) bool {
	return player != nil &&
		player.GetAttribute(batch3cFossilAttr(rare)) == true
}

func (s *batch3cState) batch3cSendFossilFlag(player *game.Player, rare bool) {
	varbit := s.fossilNormalVar
	if rare {
		varbit = s.fossilRareVar
	}
	if player == nil || varbit < 0 {
		return
	}
	value := 0
	if batch3cFossilBlocked(player, rare) {
		value = 1
	}
	game.SendVarbit(player, varbit, value)
}

func (s *batch3cState) batch3cSetFossilFlag(player *game.Player, rare, blocked bool) {
	if player == nil {
		return
	}
	player.SetAttribute(batch3cFossilAttr(rare), blocked)
	s.batch3cSendFossilFlag(player, rare)
}

// batch3cToggleFossils plays the transcript's Toggle
// Fossils branch.
func (s *batch3cState) batch3cToggleFossils(e *plugins.NpcInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	request := &game.StartNamedRequest{
		Player:          e.Player,
		NPC:             e.NPC,
		NPCID:           e.NpcID,
		HasNPCID:        true,
		DefinitionName:  batch3cPeterPage,
		Variant:         batch3cPeterToggleVar,
		VariantPage:     batch3cPeterPage,
		HasVariant:      true,
		VariantIsObject: true,
		Exact:           true,
	}
	s.emitEvent("npc-dialogue:start", request)
	return request.Handled
}

func batch3cPeterCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e == nil || e.Player == nil || e.NpcID != batch3cPeterID || !e.HasStepID {
		return nil
	}
	condition, ok := batch3cPeterConditions[e.StepID]
	if !ok {
		return nil
	}
	return batch3cBoolPtr(
		batch3cFossilBlocked(e.Player, condition.rare) == condition.whenBlocked)
}

// batch3cPeterConfirmLine flips the flag as Peter says his
// confirming line.
func (s *batch3cState) batch3cPeterConfirmLine(payload any) {
	e, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || e == nil || e.Player == nil || e.NPCID != batch3cPeterID {
		return
	}
	text := e.Text
	if e.Step.HasNPC {
		text = e.Step.NPCText
	}
	change, ok := batch3cPeterConfirmations[text]
	if !ok {
		return
	}
	player, before := e.Player, e.Before
	e.Before = func() {
		if before != nil {
			before()
		}
		s.batch3cSetFossilFlag(player, change.rare, change.blocked)
	}
}

// FossilDropEvent is the "fossil-island:fossil-drop" query
// ({player, itemId, blocked} upstream): fossil sources ask
// before they hand a fossil over and set Blocked. No Go
// source asks yet.
type FossilDropEvent struct {
	Player  *game.Player
	ItemID  int
	Blocked bool
}

// batch3cFossilDrop answers the query: the rare toggle
// blocks the rare fossil, the normal toggle the small,
// medium and large ones. An already-blocked drop stays
// blocked.
func batch3cFossilDrop(payload any) {
	var player *game.Player
	var itemID int
	var blocked bool
	var setBlocked func(bool)
	switch e := payload.(type) {
	case *FossilDropEvent:
		if e == nil {
			return
		}
		player, itemID, blocked = e.Player, e.ItemID, e.Blocked
		setBlocked = func(b bool) { e.Blocked = b }
	case map[string]any:
		player, _ = e["player"].(*game.Player)
		switch id := e["itemId"].(type) {
		case int:
			itemID = id
		case int64:
			itemID = int(id)
		case float64:
			itemID = int(id)
		}
		blocked, _ = e["blocked"].(bool)
		setBlocked = func(b bool) { e["blocked"] = b }
	default:
		return
	}
	if blocked || player == nil {
		return
	}
	switch itemID {
	case batch3cRareFossilID:
		setBlocked(batch3cFossilBlocked(player, true))
	case batch3cSmallFossilID, batch3cMediumFossilID, batch3cLargeFossilID:
		setBlocked(batch3cFossilBlocked(player, false))
	}
}

// PeterPlugin is npcs/Peter (members).
var PeterPlugin = plugins.Plugin{
	Name:        "Peter",
	Description: "Peter at the Fossil Island Museum Camp turns rare or normal fossil drops off and on for the player, through his fossils talk and the Toggle Fossils option.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3c.attach(api)
		api.PersistAttribute(batch3cRareFossilAttr, false)
		api.PersistAttribute(batch3cNormalFossilAttr, false)
		api.OnNpcInteraction(batch3cPeterPage, map[string]plugins.NpcInteractionHandler{
			"Toggle Fossils": batch3c.batch3cToggleFossils,
		})
		api.OnNpcDialogueCondition(batch3cPeterCondition)
		api.OnCustomEvent("npc-dialogue:line", batch3c.batch3cPeterConfirmLine)
		api.OnCustomEvent("fossil-island:fossil-drop", batch3cFossilDrop)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			if e != nil {
				batch3c.batch3cSendFossilFlag(e.Player, true)
				batch3c.batch3cSendFossilFlag(e.Player, false)
			}
		})
	},
}

// ---------------------------------------------------------------------------
// Drakes (npcs/Drakes.plugin.js, members)
// ---------------------------------------------------------------------------

// Transcribed from npcs/data/drakes.json (8613 is the death
// form; the Guardian Drake superior 10400 is not one).
const (
	batch3cDrakeID        = 8612
	batch3cDrakeRange     = 6
	batch3cDrakeMeleeAnim = 8275
	batch3cDrakeShootAnim = 8276
	batch3cDrakeProjID    = 1636
	batch3cDrakeProjStart = 44
	batch3cDrakeProjBase  = 57
	batch3cDrakeProjPer   = 3
	batch3cDrakeProjAngle = 10
	batch3cDrakeProjProg  = 128
	// Heights are sent four times over upstream; the Go
	// projectile sender scales them the same way.
	batch3cDrakeProjStartH = 80.0 / 4
	batch3cDrakeProjEndH   = 90.0 / 4
)

var (
	batch3cDrakeMeleeSounds  = [][2]int{{4130, 0}}
	batch3cDrakeRangedSounds = [][2]int{{4136, 5}, {1965, 20}}
)

func batch3cSizeOf(mobile *game.Mobile) int {
	if mobile == nil {
		return 1
	}
	if npc := mobile.AsNPC(); npc != nil {
		if size := npc.Size(); size > 0 {
			return size
		}
		return 1
	}
	return 1
}

// batch3cDrakeAdjacent is melee reach: the target touches
// the drake's footprint along an edge or at a corner, on
// its floor.
func batch3cDrakeAdjacent(npc, target *game.Mobile) bool {
	if npc == nil || target == nil {
		return false
	}
	a, b := npc.Location(), target.Location()
	if a.Z != b.Z {
		return false
	}
	aSize, bSize := batch3cSizeOf(npc), batch3cSizeOf(target)
	gapX := max(0, b.X-(a.X+aSize-1), a.X-(b.X+bSize-1))
	gapY := max(0, b.Y-(a.Y+aSize-1), a.Y-(b.Y+bSize-1))
	return max(gapX, gapY) == 1
}

func batch3cProjectileMobile(mobile *game.Mobile) game.ProjectileMobile {
	if mobile == nil {
		return nil
	}
	if npc := mobile.AsNPC(); npc != nil {
		return npc
	}
	if player := mobile.AsPlayer(); player != nil {
		return player
	}
	return nil
}

// batch3cDrakeLaunchTile is where the shot starts: one tile
// from the drake's centre toward the target (its head).
func batch3cDrakeLaunchTile(npc, target *game.Mobile) game.Location {
	centre := npc.Location()
	if source := batch3cProjectileMobile(npc); source != nil {
		centre = game.CentreOf(source)
	}
	to := target.Location()
	sign := func(n int) int {
		switch {
		case n > 0:
			return 1
		case n < 0:
			return -1
		}
		return 0
	}
	return centre.Transform(sign(to.X-centre.X), sign(to.Y-centre.Y))
}

// batch3cDrakeLandingCycle is when the shot lands, in
// client cycles: 57 + 3 a tile from where it starts.
func batch3cDrakeLandingCycle(from, target game.Location) int {
	tiles := max(batch3cAbs(from.X-target.X), batch3cAbs(from.Y-target.Y))
	return batch3cDrakeProjBase + tiles*batch3cDrakeProjPer
}

func batch3cAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// batch3cDrakeMethod is one attack's method, made per
// attack so the style lives only for that attack.
type batch3cDrakeMethod struct {
	game.BaseCombatMethod
	state *batch3cState
	melee bool
}

// Type: the swing is "ranged melee", a melee hit, so
// Protect from Melee blocks it; the shot is ranged.
func (m *batch3cDrakeMethod) Type() game.CombatType {
	if m.melee {
		return game.CombatTypeMelee
	}
	return game.CombatTypeRanged
}

// AccuracyDefenceType is ranged for both styles. Go has no
// accuracyAttackType seam, so the swing rolls melee
// accuracy where upstream rolls ranged (see file header).
func (m *batch3cDrakeMethod) AccuracyDefenceType(game.CombatType) *game.CombatType {
	ranged := game.CombatTypeRanged
	return &ranged
}

// AttackDistance: no source gives the reach of the shot;
// core's NPC ranged reach upstream.
func (m *batch3cDrakeMethod) AttackDistance(*game.Mobile) int {
	return batch3cDrakeRange
}

// AttackSpeed is the definition's, defaulting to 4.
func (m *batch3cDrakeMethod) AttackSpeed(attacker *game.Mobile) int {
	return m.BaseCombatMethod.AttackSpeed(attacker)
}

func (m *batch3cDrakeMethod) Start(attacker, target *game.Mobile) {
	// Beside the player either style; the split is ours
	// upstream.
	m.melee = batch3cDrakeAdjacent(attacker, target) && m.state.float() < 0.5
	anim, sounds := batch3cDrakeShootAnim, batch3cDrakeRangedSounds
	if m.melee {
		anim, sounds = batch3cDrakeMeleeAnim, batch3cDrakeMeleeSounds
	}
	attacker.PerformAnimation(anim, 0)
	if !m.melee {
		m.batch3cShoot(attacker, target)
	}
	if target.AsPlayer() != nil {
		for _, sound := range sounds {
			game.SendSound(target, game.NewSound(sound[0], 1, sound[1], 0))
		}
	}
}

func (m *batch3cDrakeMethod) batch3cShoot(npc, target *game.Mobile) {
	source := batch3cProjectileMobile(npc)
	victim := batch3cProjectileMobile(target)
	if source == nil || victim == nil {
		return
	}
	from := batch3cDrakeLaunchTile(npc, target)
	game.NewProjectile(from, target.Location(), victim,
		batch3cDrakeProjID, batch3cDrakeProjStart,
		batch3cDrakeLandingCycle(from, target.Location()),
		batch3cDrakeProjStartH, batch3cDrakeProjEndH, source.Area()).
		WithSource(source).WithAngle(batch3cDrakeProjAngle).
		WithProgress(batch3cDrakeProjProg).SendProjectile()
}

func (m *batch3cDrakeMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	delay := 2
	if m.melee {
		delay = 0
	}
	return []*game.PendingHit{game.NewPendingHit(attacker, target, m, delay)}
}

// DrakesPlugin is npcs/Drakes (members).
var DrakesPlugin = plugins.Plugin{
	Name:        "Drakes",
	Description: "Drake combat: a ranged shot from range, a ranged shot or a 'ranged melee' swing beside the player (diagonals too), the shot blocked by Protect from Missiles and the swing by Protect from Melee, with the captured animations, projectile and sounds.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3c.attach(api)
		api.RegisterNpcCombatMethodProvider([]int{batch3cDrakeID},
			func(*game.NPC) any { return &batch3cDrakeMethod{state: batch3c} }, false)
	},
}

func init() {
	plugins.Register(MonkeySpeakPlugin)
	plugins.Register(AliLeafletDropperPlugin)
	plugins.Register(PopoutPanelPlugin)
	plugins.Register(BankTutorialPlugin)
	plugins.Register(CatableponPlugin)
	plugins.Register(PeterPlugin)
	plugins.Register(DrakesPlugin)
}
