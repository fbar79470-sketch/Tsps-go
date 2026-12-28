package areas

import (
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 123 areas batch 4a: RevenantCaves (410) and
// WildernessObelisks (367 + data/wilderness-obelisks.json 49,
// transcribed to Go literals below; no verbatim import).
//
// Named gaps: Go has no "wilderness:rules" delegation and no
// Wilderness Area (the wilderness package ports only the
// global onCanAttack rule; its overlay/process and
// canTeleport/npcAggressionTolerance rules are unported), so
// the caves area registered here carries only the
// singles-plus varbit enter/leave. PvP inside falls through
// the area's nil CanAttackHook to that global canAttack
// (which reads the world PvP zones), and teleport limits
// fall to game.CheckTeleportReqs' Wilderness-level check.
// No master-scroll-book producer of "teleport-scroll:read" /
// "teleport-scroll:configure" exists in Go yet; the handlers
// accept the upstream payload shape (struct or map) so one
// can be wired without changing this file.

// batch4aCtx is this batch's own state: the shared areas
// state cannot grow fields from a new file, so activations
// and the resolved house ids live here. Production uses
// batch4aShared (its embedded state is pointed at shared by
// the attach funcs); tests build isolated contexts.
type batch4aCtx struct {
	*state

	mu         sync.Mutex
	active     map[int]*obeliskActivation
	house      obeliskHouseIDs
	houseDone  bool
	wilderness *game.Wilderness
}

var batch4aShared = &batch4aCtx{active: map[int]*obeliskActivation{}}

func newBatch4aCtx(s *state) *batch4aCtx {
	return &batch4aCtx{state: s, active: map[int]*obeliskActivation{}}
}

// Optional sender extensions (richSender covers the rest).
type batch4aCloseSender interface {
	CloseSubInterface(targetUID int)
}

type batch4aDisplaySender interface {
	SendInterfaceDisplayState(uid int, hide bool)
}

func batch4aCloseSub(p *game.Player, uid int) {
	if p == nil || p.Session == nil {
		return
	}
	if snd, ok := p.Session.(batch4aCloseSender); ok {
		snd.CloseSubInterface(uid)
	}
}

const (
	batch4aBusyVarbit   = 12393
	batch4aMainModalUID = (161 << 16) | 16
	batch4aModalScript  = 2524
)

func batch4aBusy(p *game.Player, busy bool) {
	value := 0
	if busy {
		value = 1
	}
	sendVarbit(p, batch4aBusyVarbit, value)
}

// batch4aItemBox is upstream itemBox: an item statement,
// then the action on continue.
func batch4aItemBox(p *game.Player, itemID int, text string, then func()) {
	if p == nil || p.GetDialogueManager() == nil {
		if then != nil {
			then()
		}
		return
	}
	chain := game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, itemID, text))
	if then != nil {
		chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(then)))
	} else {
		chain.Add(game.NewEndDialogue(1))
	}
	p.GetDialogueManager().StartDialogues(chain)
}

type batch4aPromptOption struct {
	label string
	run   func()
}

// batch4aPrompt shows a multi-chatbox prompt; false when no
// prompt seam is installed.
func (c *batch4aCtx) batch4aPrompt(p *game.Player, title string, options []batch4aPromptOption) bool {
	if c.prompt == nil {
		return false
	}
	pairs := make([]any, 0, len(options)*2)
	for _, option := range options {
		run := option.run
		pairs = append(pairs, option.label, plugins.PromptCallback(
			func(*game.Player, int, string) { run() }))
	}
	return c.prompt(p, title, pairs...)
}

// batch4aLater is upstream later(): ticks later, only while
// the player is still registered. With no task manager
// (unwired tests) it runs at once rather than stranding the
// player mid-flow.
func (c *batch4aCtx) batch4aLater(p *game.Player, ticks int, fn func()) {
	run := func() {
		if p == nil || p.IsRegistered() {
			fn()
		}
	}
	if c.taskManager() == nil {
		run()
		return
	}
	c.after(ticks, run)
}

// batch4aWilderness resolves the world's Wilderness lazily
// from the Api's AreaManager (wilderness package precedent);
// nil when none is installed.
func (c *batch4aCtx) batch4aWilderness() *game.Wilderness {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.wilderness != nil {
		return c.wilderness
	}
	if c.api != nil {
		if am, ok := c.api.GetAreaManager().(*game.AreaManager); ok && am != nil {
			c.wilderness = am.Wilderness()
		}
	}
	return c.wilderness
}

// batch4aWildLevel is Wilderness.isIn(player) ?
// Wilderness.levelAt(tile) : 0. With no Wilderness installed
// it falls back to the levelled strips alone (they only
// cover Wilderness/caves geography), so the scroll's level
// block still fails closed.
func (c *batch4aCtx) batch4aWildLevel(p *game.Player) int {
	loc := p.Location()
	if wild := c.batch4aWilderness(); wild != nil {
		if !wild.IsIn(p) {
			return 0
		}
		return wild.LevelAt(loc.X, loc.Y)
	}
	var strips *game.Wilderness
	return strips.LevelAt(loc.X, loc.Y)
}

func (c *batch4aCtx) batch4aInWilderness(p *game.Player) bool {
	if wild := c.batch4aWilderness(); wild != nil {
		return wild.IsIn(p)
	}
	return c.batch4aWildLevel(p) > 0
}

// diaryRewardClaimedRequest is the
// "diary:is-reward-claimed" query (diaryCompleteRequest
// precedent in batch2.go).
type diaryRewardClaimedRequest struct {
	Player  *game.Player
	Diary   string
	Tier    string
	Claimed bool
}

func (c *batch4aCtx) batch4aDiaryClaimed(p *game.Player, diary, tier string) bool {
	req := &diaryRewardClaimedRequest{Player: p, Diary: diary, Tier: tier}
	c.emitEvent("diary:is-reward-claimed", req)
	return req.Claimed
}

// batch4aInterfaceClosed parses an "interface:closed"
// payload (game.InterfaceClosedEvent, value or pointer).
func batch4aInterfaceClosed(payload any) (*game.Player, int, bool) {
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		return event.Player, event.InterfaceID, event.Player != nil
	case *game.InterfaceClosedEvent:
		if event != nil {
			return event.Player, event.InterfaceID, event.Player != nil
		}
	}
	return nil, 0, false
}

// batch4aGroupChild is an interface click's group/child,
// from the Has-flagged fields or the button uid.
func batch4aGroupChild(event *plugins.InterfaceActionClickEvent) (int, int) {
	group, child := event.ButtonID>>16, event.ButtonID&0xffff
	if event.HasGroupID {
		group = event.GroupID
	}
	if event.HasChildID {
		child = event.ChildID
	}
	return group, child
}

// ------------------------------------------------------------------ Revenant Caves

const (
	revCoinsIcon        = 1004
	revScrollID         = 21802
	revFee              = 100_000
	revSinglesPlusVB    = 5961
	revScrollLocationVB = 20096
	revCreviceWarnedVB  = 6506
	revCreviceWarning   = 720
	revWarningJump      = 17
	revWarningStay      = 18
	revWarningDontAsk   = 20
	revScrollGraphic    = 1039
	revScrollLevelLimit = 20

	revFeePaidAttr       = "revenant-caves:fee-paid"
	revFeeAutoAttr       = "revenant-caves:fee-auto"
	revScrollLocationAtt = "revenant-caves:scroll-location"
	revCreviceWarnedAttr = "revenant-caves:crevice-warned"

	revEnterMessage = "You enter the cave and scramble over the rubble."
	revExitMessage  = "You climb the stairs and exit the cave."
)

// revCavesBounds is CAVES, the Forinthry Dungeon boundary.
var revCavesBounds = game.NewBoundary(3136, 3271, 10036, 10249, 0)

func revInCaves(loc game.Location) bool { return revCavesBounds.Inside(loc) }

type revEntrance struct {
	at      game.Location
	to      game.Location
	message string
	crevice bool
}

// revEntrances are ENTRANCES, by the object's tile.
var revEntrances = []revEntrance{
	{at: game.Location{X: 3073, Y: 3654}, to: game.Location{X: 3197, Y: 10056}, message: revEnterMessage},
	{at: game.Location{X: 3124, Y: 3831}, to: game.Location{X: 3241, Y: 10233}, message: revEnterMessage},
	{at: game.Location{X: 3067, Y: 3740}, to: game.Location{X: 3187, Y: 10127}, message: "You jump down into the cavern.", crevice: true},
}

// revExits are EXITS, by the stairs' tile: out beside the
// trapdoors, away from the entrances.
var revExits = []struct{ at, to game.Location }{
	{game.Location{X: 3218, Y: 10058}, game.Location{X: 3102, Y: 3655}},
	{game.Location{X: 3244, Y: 10215}, game.Location{X: 3124, Y: 3806}},
}

type revScrollDestination struct {
	name     string
	to       game.Location
	question string
}

// revScrollDestinations are SCROLL_DESTINATIONS, by
// sub-option and by varbit 20096.
var revScrollDestinations = []revScrollDestination{
	{"northern", game.Location{X: 3128, Y: 3832}, "Teleport to deep Wilderness?"},
	{"middle", game.Location{X: 3074, Y: 3739}, "Teleport to deep Wilderness?"},
	{"southern", game.Location{X: 3080, Y: 3655}, "Teleport to the Wilderness?"},
}

func revFeePaid(p *game.Player) bool { return attrBool(p, revFeePaidAttr) }

// revPayFee takes the fee from the inventory, the bank or
// both (payFee).
func (c *batch4aCtx) revPayFee(p *game.Player) bool {
	inventory := p.Inventory()
	bank := p.Bank(game.BankGetTabForItem(p, coinsID))
	carried := min(inventory.GetAmount(coinsID), revFee)
	banked := 0
	if bank != nil {
		banked = bank.GetAmount(coinsID)
	}
	if carried+banked < revFee {
		p.SendMessage("You don't have enough coins to pay the entry fee.")
		return false
	}
	if carried > 0 {
		inventory.DeleteNumber(coinsID, carried)
	}
	if carried < revFee && bank != nil {
		bank.DeleteNumber(coinsID, revFee-carried)
	}
	p.SetAttribute(revFeePaidAttr, true)
	switch {
	case carried == revFee:
		p.SendMessage("The entry fee was taken from your inventory.")
	case carried == 0:
		p.SendMessage("The entry fee was taken from your bank.")
	default:
		p.SendMessage("The entry fee was taken from your inventory and bank.")
	}
	return true
}

func (c *batch4aCtx) revEnterCaves(p *game.Player, entrance revEntrance) {
	batch4aBusy(p, false)
	p.SendMessage(entrance.message)
	game.MovePlayerTo(p, entrance.to)
}

// revFeeThenEnter: paid, a message and in a tick later;
// auto-pay, straight in; else the fee prompt.
func (c *batch4aCtx) revFeeThenEnter(p *game.Player, entrance revEntrance) {
	if revFeePaid(p) {
		p.SendMessage("You've already paid the Revenant Entry Fee.")
		c.batch4aLater(p, 1, func() { c.revEnterCaves(p, entrance) })
		return
	}
	if attrBool(p, revFeeAutoAttr) {
		if c.revPayFee(p) {
			c.revEnterCaves(p, entrance)
		}
		return
	}
	batch4aBusy(p, true)
	batch4aItemBox(p, revCoinsIcon,
		"You need to pay a 100,000 coins fee to enter the<br>Revenant Cave.<br>This can be taken from your inventory, bank or both.",
		func() {
			shown := c.batch4aPrompt(p, "Pay 100,000 coins Entry Fee?", []batch4aPromptOption{
				{"Yes.", func() { c.revPayAndEnter(p, entrance, false) }},
				{"Yes, don't ask again.", func() { c.revPayAndEnter(p, entrance, true) }},
				{"No.", func() { batch4aBusy(p, false) }},
			})
			if !shown {
				batch4aBusy(p, false)
			}
		})
}

func (c *batch4aCtx) revPayAndEnter(p *game.Player, entrance revEntrance, dontAskAgain bool) {
	if !c.revPayFee(p) {
		batch4aBusy(p, false)
		return
	}
	if dontAskAgain {
		p.SetAttribute(revFeeAutoAttr, true)
	}
	c.revEnterCaves(p, entrance)
}

func (c *batch4aCtx) revEnter(event *plugins.ObjectInteractionEvent) bool {
	for _, entrance := range revEntrances {
		if event.Location.X != entrance.at.X || event.Location.Y != entrance.at.Y {
			continue
		}
		p := event.Player
		if entrance.crevice && !attrBool(p, revCreviceWarnedAttr) {
			if snd := richSenderOf(p); snd != nil {
				snd.SendClientScript(batch4aModalScript,
					game.ClientScriptInt(-1), game.ClientScriptInt(-1))
				snd.SendInterface(revCreviceWarning)
			}
			batch4aBusy(p, true)
			return true
		}
		c.revFeeThenEnter(p, entrance)
		return true
	}
	return false
}

func (c *batch4aCtx) revExit(event *plugins.ObjectInteractionEvent) bool {
	for _, exit := range revExits {
		if event.Location.X != exit.at.X || event.Location.Y != exit.at.Y {
			continue
		}
		p, to := event.Player, exit.to
		c.batch4aLater(p, 1, func() {
			p.SendMessage(revExitMessage)
			game.MovePlayerTo(p, to)
		})
		return true
	}
	return false
}

func revSetCreviceWarned(p *game.Player, warned bool) {
	p.SetAttribute(revCreviceWarnedAttr, warned)
	value := 0
	if warned {
		value = 1
	}
	sendVarbit(p, revCreviceWarnedVB, value)
}

func (c *batch4aCtx) revCreviceWarningClick(event *plugins.InterfaceActionClickEvent) {
	group, child := batch4aGroupChild(event)
	if group != revCreviceWarning || event.Player == nil {
		return
	}
	event.Handled = true
	p := event.Player
	switch child {
	case revWarningDontAsk:
		revSetCreviceWarned(p, !attrBool(p, revCreviceWarnedAttr))
	case revWarningJump:
		revSetCreviceWarned(p, true)
		closeDialogue(p)
		c.revFeeThenEnter(p, revEntrances[2])
	case revWarningStay:
		closeDialogue(p)
	}
}

// revWarningClosed: closing the warning, by any route,
// clears busy (a jump sets it again for the fee prompt).
func (c *batch4aCtx) revWarningClosed(payload any) {
	if p, id, ok := batch4aInterfaceClosed(payload); ok && id == revCreviceWarning {
		batch4aBusy(p, false)
	}
}

// revScrollSource is a "teleport-scroll:read" source: the
// item it spends, and how.
type revScrollSource struct {
	item  int
	spend func() bool
}

// revInventoryScroll is inventoryScroll: the clicked slot,
// else wherever the scroll is now.
func revInventoryScroll(p *game.Player, slot int) *revScrollSource {
	find := func() int {
		inventory := p.Inventory()
		if inventory.Get(slot).ID() == revScrollID {
			return slot
		}
		return inventory.GetSlotForItemID(revScrollID)
	}
	return &revScrollSource{
		item: revScrollID,
		spend: func() bool {
			at := find()
			if at < 0 {
				return false
			}
			p.Inventory().DeleteAtSlot(at, 1, true)
			return true
		},
	}
}

// revReadScroll is readScroll: the level-20 block, then
// checkReqs + confirm, spending the scroll inside the go.
func (c *batch4aCtx) revReadScroll(p *game.Player, source *revScrollSource, destination revScrollDestination) {
	if c.batch4aWildLevel(p) > revScrollLevelLimit {
		p.SendMessage("A mysterious force blocks your teleport spell!")
		p.SendMessage("You can't use this teleport after level 20 wilderness.")
		batch4aBusy(p, false)
		return
	}
	to := destination.to
	if !game.CheckTeleportReqs(p, to, revScrollLevelLimit, "") {
		batch4aBusy(p, false)
		return
	}
	item := revScrollID
	if source != nil && source.item != 0 {
		item = source.item
	}
	game.ConfirmTeleport(p, to, func(*game.Item) {
		if source == nil || source.spend == nil || !source.spend() {
			batch4aBusy(p, false)
			return
		}
		if snd := richSenderOf(p); snd != nil {
			loc := p.Location()
			snd.SendGraphic(revScrollGraphic, 0, 0, loc.X, loc.Y, loc.Z)
		}
		// TeleportTypeTeleScroll is the upstream custom type:
		// start tick 3, seq 3864, graphic 1039, sound 200, busy.
		if game.Teleport(p, to, game.TeleportTypeTeleScroll, nil, nil) == nil {
			batch4aBusy(p, false)
		}
	}, revScrollLevelLimit, game.TeleportConfirmOptions{
		Item:    item,
		Refused: func() { batch4aBusy(p, false) },
	})
}

// revTeleportOption is teleportOption: a sub-option picks
// the entrance; a left-click uses the configured one.
func (c *batch4aCtx) revTeleportOption(p *game.Player, subOpID int, source *revScrollSource) {
	index := attrInt(p, revScrollLocationAtt)
	if subOpID > 0 {
		index = subOpID - 1
	}
	if index < 0 || index >= len(revScrollDestinations) {
		index = 0
	}
	destination := revScrollDestinations[index]
	batch4aBusy(p, true)
	shown := c.batch4aPrompt(p, destination.question, []batch4aPromptOption{
		{"Yes, teleport me now.", func() { c.revReadScroll(p, source, destination) }},
		{"No, I want to stay here.", func() { batch4aBusy(p, false) }},
	})
	if !shown {
		batch4aBusy(p, false)
	}
}

func (c *batch4aCtx) revScrollTeleport(event *plugins.PluginItemActionEvent) bool {
	c.revTeleportOption(event.Player, event.SubOpID,
		revInventoryScroll(event.Player, event.Slot))
	return true
}

func (c *batch4aCtx) revScrollConfig(event *plugins.PluginItemActionEvent) bool {
	c.revConfigOption(event.Player)
	return true
}

// revConfigOption is configOption: pick the entrance a
// left-click teleports to.
func (c *batch4aCtx) revConfigOption(p *game.Player) {
	batch4aBusy(p, true)
	options := make([]batch4aPromptOption, 0, len(revScrollDestinations))
	for i, destination := range revScrollDestinations {
		index, name := i, destination.name
		label := strings.ToUpper(name[:1]) + name[1:] + " entrance."
		options = append(options, batch4aPromptOption{label, func() {
			p.SetAttribute(revScrollLocationAtt, index)
			sendVarbit(p, revScrollLocationVB, index)
			batch4aItemBox(p, revScrollID,
				"Revenant cave teleports will now teleport you to the<br>"+name+" entrance.",
				func() { batch4aBusy(p, false) })
		}})
	}
	if !c.batch4aPrompt(p, "Select a teleport location", options) {
		batch4aBusy(p, false)
	}
}

// teleportScrollRequest is the stored-scroll payload
// ("teleport-scroll:read" / ":configure"): a scroll in the
// Master scroll book reads/configures like the inventory
// one. The map form carries the upstream keys.
type teleportScrollRequest struct {
	Player  *game.Player
	ItemID  int
	SubOpID int
	Handled bool
	Source  *revScrollSource
}

func revParseScrollRequest(payload any) (*teleportScrollRequest, func()) {
	switch req := payload.(type) {
	case *teleportScrollRequest:
		if req == nil {
			return nil, nil
		}
		return req, func() { req.Handled = true }
	case map[string]any:
		parsed := &teleportScrollRequest{}
		parsed.Player, _ = req["player"].(*game.Player)
		parsed.ItemID, _ = req["itemId"].(int)
		parsed.SubOpID, _ = req["subOpId"].(int)
		parsed.Handled, _ = req["handled"].(bool)
		if source, ok := req["source"].(map[string]any); ok {
			parsed.Source = &revScrollSource{}
			parsed.Source.item, _ = source["item"].(int)
			parsed.Source.spend, _ = source["spend"].(func() bool)
		}
		return parsed, func() { req["handled"] = true }
	}
	return nil, nil
}

func (c *batch4aCtx) revReadStoredScroll(payload any) {
	req, mark := revParseScrollRequest(payload)
	if req == nil || req.Handled || req.ItemID != revScrollID || req.Player == nil {
		return
	}
	mark()
	source := req.Source
	if source == nil {
		source = &revScrollSource{item: revScrollID, spend: func() bool { return true }}
	}
	c.revTeleportOption(req.Player, req.SubOpID, source)
}

func (c *batch4aCtx) revConfigureStoredScroll(payload any) {
	req, mark := revParseScrollRequest(payload)
	if req == nil || req.Handled || req.ItemID != revScrollID || req.Player == nil {
		return
	}
	mark()
	c.revConfigOption(req.Player)
}

// revOnDeath: dying in the caves, or to another player
// anywhere in the Wilderness, loses the fee; the killer
// gets it as loot (onDeath). Runs before the respawn, so
// the player is still where they died.
func (c *batch4aCtx) revOnDeath(event *plugins.PlayerDeathEvent) {
	p := event.Player
	if p == nil || !revFeePaid(p) {
		return
	}
	inside := revInCaves(p.Location())
	if !inside && !(event.Killer != nil && c.batch4aInWilderness(p)) {
		return
	}
	p.SetAttribute(revFeePaidAttr, false)
	if event.Killer == nil {
		return
	}
	if inside {
		p.SendMessage("You died to another player in the Revenant Cave, you've lost your entry fee.")
	}
	owner := game.DeathLootOwner(p, event.Killer)
	if manager := c.groundManager(); manager != nil && owner != nil {
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, owner.Username, p.Location(),
			coinsID, revFee, nil, true, -1, false, nil))
	}
}

func (c *batch4aCtx) revLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	if p == nil {
		return
	}
	sendVarbit(p, revScrollLocationVB, attrInt(p, revScrollLocationAtt))
	warned := 0
	if attrBool(p, revCreviceWarnedAttr) {
		warned = 1
	}
	sendVarbit(p, revCreviceWarnedVB, warned)
}

// revCavesArea is createCavesArea: singles-plus while
// inside. See the file header for the wilderness-rules gap.
func (c *batch4aCtx) revCavesArea() *game.Area {
	area := game.NewArea("RevenantCaves", []game.Boundary{revCavesBounds})
	area.PostEnterHook = func(actor game.AreaActor) {
		if p := actor.AsPlayer(); p != nil {
			sendVarbit(p, revSinglesPlusVB, 1)
		}
	}
	area.PostLeaveHook = func(actor game.AreaActor, _ bool) {
		if p := actor.AsPlayer(); p != nil {
			sendVarbit(p, revSinglesPlusVB, 0)
		}
	}
	return area
}

func attachRevenantCaves(api *plugins.Api) {
	registerShared(api)
	batch4aShared.state = shared
	c := batch4aShared
	for _, key := range []string{
		revFeePaidAttr, revFeeAutoAttr, revScrollLocationAtt, revCreviceWarnedAttr,
	} {
		api.PersistAttribute(key)
	}
	api.OnObjectInteractionNamed("Cavern", map[string]plugins.ObjectInteractionHandler{
		"Enter": c.revEnter,
	})
	api.OnObjectInteractionNamed("Crevice", map[string]plugins.ObjectInteractionHandler{
		"Jump-Down": c.revEnter,
	})
	api.OnObjectInteractionNamed("Stairs", map[string]plugins.ObjectInteractionHandler{
		"Climb-up": c.revExit,
	})
	api.OnItemActionNamed("Revenant cave teleport", map[string]plugins.ItemActionHandler{
		"Teleport": c.revScrollTeleport,
		"Config":   c.revScrollConfig,
	}, nil)
	api.OnCustomEvent("teleport-scroll:read", c.revReadStoredScroll)
	api.OnCustomEvent("teleport-scroll:configure", c.revConfigureStoredScroll)
	api.OnInterfaceActionClick(c.revCreviceWarningClick)
	api.OnCustomEvent("interface:closed", c.revWarningClosed)
	api.OnPlayerDeath(c.revOnDeath)
	api.OnPlayerLogin(c.revLogin)
	api.RegisterArea(c.revCavesArea())
}

// RevenantCavesPlugin is the RevenantCaves plugin value.
var RevenantCavesPlugin = plugins.Plugin{
	Name:        "RevenantCaves",
	Description: "Revenant Caves entrances (100,000 coin fee), exits and teleport scroll, with the Wilderness rules applying inside.",
	Members:     true,
	Register:    attachRevenantCaves,
}

// ------------------------------------------------------------------ Wilderness Obelisks

const (
	obeliskGlowingID     = 14825
	obeliskChoiceVarbit  = "wilderness_portal_choice"
	obeliskMenuInterface = 187
	obeliskMenuScript    = 217
	obeliskMenuTitle     = "Select Obelisk destination"
	obeliskMenuChoices   = 3 // menu:lj_layer1
	obeliskPauseButton   = 1
	obeliskViewDistance  = 15
	obeliskRestoreScript = 2158

	// Timeline, in ticks after the click (recorded).
	obeliskGlowSound       = 204
	obeliskGlowSounds      = 4
	obeliskGlowSoundDelay  = 10
	obeliskSmokeAt         = 7
	obeliskSmokeGraphic    = 86
	obeliskSmokeHeight     = 124
	obeliskAreaSound       = 1930
	obeliskAreaSoundRadius = 7
	obeliskRevertAt        = 10
	obeliskPortalAt        = 11
	obeliskPortalGraphic   = 661
	obeliskPortalHeight    = 92
	obeliskTeleportAt      = 13

	obeliskChosenMessage    = "Ancient magic teleports you to a place within the wilderness!"
	obeliskRandomMessage    = "Ancient magic teleports you somewhere in the Wilderness!"
	obeliskNeedsDiary       = "You need to complete the hard Wilderness Diary to choose an obelisk's destination."
	obeliskNoDestination    = "You haven't set a destination yet."
	obeliskDestinationAttr  = "wilderness-obelisks:destination"
	obeliskMenuAttr         = "wilderness-obelisks:menu"
	obeliskHouseWarningAttr = "wilderness-obelisks:house-warning"

	// The house obelisk's warning screen (data house.warning).
	obeliskHouseLocName       = "poh_wilderness_obelisk"
	obeliskHouseWarningName   = "wilderness_warningscreen"
	obeliskHouseWarningVarbit = "cws_warning_id"
	obeliskHouseWarningValue  = 7
	obeliskHouseWarningText   = "The obelisk will teleport you into the <col=ff0000>Wilderness</col>.<br><br>Do you really wish to go there?"
	obeliskHouseButtons       = 1
	obeliskHouseMessage       = 10
	obeliskHouseToggle        = 13
	obeliskHouseEnter         = 1
	obeliskHouseSeqName       = "human_wilderness_portal"
	obeliskHouseTeleportAt    = 2
)

type obeliskInfo struct {
	id     int
	level  string
	corner game.Location // the south-west stone
}

// obelisks are data.obelisks: stone id, menu level label,
// south-west corner stone.
var obelisks = []obeliskInfo{
	{14829, "Level 13 Wilderness", game.Location{X: 3154, Y: 3618}},
	{14830, "Level 19 Wilderness", game.Location{X: 3225, Y: 3665}},
	{14827, "Level 27 Wilderness", game.Location{X: 3033, Y: 3730}},
	{14828, "Level 35 Wilderness", game.Location{X: 3104, Y: 3792}},
	{14826, "Level 44 Wilderness", game.Location{X: 2978, Y: 3864}},
	{14831, "Level 50 Wilderness", game.Location{X: 3305, Y: 3914}},
}

// obeliskStones: the south-west corner and 4 tiles east,
// north and north-east.
func obeliskStones(obelisk obeliskInfo) []game.Location {
	x, y := obelisk.corner.X, obelisk.corner.Y
	return []game.Location{
		{X: x, Y: y}, {X: x + 4, Y: y}, {X: x, Y: y + 4}, {X: x + 4, Y: y + 4},
	}
}

// obeliskPadTiles is the 3x3 pad between the stones.
func obeliskPadTiles(obelisk obeliskInfo) []game.Location {
	var tiles []game.Location
	for dx := 1; dx <= 3; dx++ {
		for dy := 1; dy <= 3; dy++ {
			tiles = append(tiles, game.Location{
				X: obelisk.corner.X + dx, Y: obelisk.corner.Y + dy})
		}
	}
	return tiles
}

func obeliskOnPad(p *game.Player, obelisk obeliskInfo) bool {
	at := p.Location()
	return at.Z == 0 &&
		at.X > obelisk.corner.X && at.X < obelisk.corner.X+4 &&
		at.Y > obelisk.corner.Y && at.Y < obelisk.corner.Y+4
}

// obeliskPlayers is every world player, or just the
// activator when the world seam is unwired.
func (c *batch4aCtx) obeliskPlayers(fallback *game.Player) []*game.Player {
	if players := c.allPlayers(); players != nil {
		return players
	}
	if fallback != nil {
		return []*game.Player{fallback}
	}
	return nil
}

func (c *batch4aCtx) obeliskNearby(obelisk obeliskInfo, fallback *game.Player) []*game.Player {
	var nearby []*game.Player
	for _, p := range c.obeliskPlayers(fallback) {
		if p == nil {
			continue
		}
		at := p.Location()
		if at.Z == 0 &&
			abs(at.X-(obelisk.corner.X+2)) <= obeliskViewDistance &&
			abs(at.Y-(obelisk.corner.Y+2)) <= obeliskViewDistance {
			nearby = append(nearby, p)
		}
	}
	return nearby
}

// obeliskSetStones swaps the four stones to id (glowing or
// back), through the object manager.
func (c *batch4aCtx) obeliskSetStones(obelisk obeliskInfo, id int) {
	objects := c.objectManager()
	if objects == nil {
		return
	}
	other := obeliskGlowingID
	if id == obeliskGlowingID {
		other = obelisk.id
	}
	for _, tile := range obeliskStones(obelisk) {
		if old := objects.Get(other, tile); old != nil {
			objects.Deregister(old, false)
		}
		objects.Register(game.NewGameObject(id, tile, 10, 0, nil), true)
	}
}

func obeliskGraphicAt(viewers []*game.Player, id, height int, tile game.Location) {
	for _, viewer := range viewers {
		if snd := richSenderOf(viewer); snd != nil {
			snd.SendGraphic(id, height, 0, tile.X, tile.Y, 0)
		}
	}
}

func (c *batch4aCtx) obeliskRandomTile(obelisk obeliskInfo) game.Location {
	tiles := obeliskPadTiles(obelisk)
	return tiles[c.pickIndex(len(tiles))]
}

type obeliskActivation struct {
	to        int
	chosen    bool
	activator *game.Player
}

// obeliskActivate is the recorded sequence; to is the
// destination's index, chosen whether it was set. Everyone
// on the pad at the teleport tick goes, Tele Blocked
// players stay behind.
func (c *batch4aCtx) obeliskActivate(p *game.Player, index, to int, chosen bool) bool {
	activation := &obeliskActivation{to: to, chosen: chosen, activator: p}
	c.mu.Lock()
	if c.active == nil {
		c.active = map[int]*obeliskActivation{}
	}
	if _, going := c.active[index]; going {
		c.mu.Unlock()
		return false
	}
	c.active[index] = activation
	c.mu.Unlock()
	going := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.active[index] == activation
	}

	obelisk := obelisks[index]
	c.obeliskSetStones(obelisk, obeliskGlowingID)
	if snd := senderOf(p); snd != nil {
		for i := 0; i < obeliskGlowSounds; i++ {
			snd.SendSound(obeliskGlowSound, 1, obeliskGlowSoundDelay)
		}
	}
	centre := game.Location{X: obelisk.corner.X + 2, Y: obelisk.corner.Y + 1}
	later := func(ticks int, fn func()) {
		if c.taskManager() == nil {
			fn()
			return
		}
		c.after(ticks, fn)
	}
	later(obeliskSmokeAt, func() {
		if !going() {
			return
		}
		viewers := c.obeliskNearby(obelisk, p)
		obeliskGraphicAt(viewers, obeliskSmokeGraphic, obeliskSmokeHeight, centre)
		for _, viewer := range viewers {
			if snd := richSenderOf(viewer); snd != nil {
				snd.SendAreaSound(obeliskAreaSound, centre.X, centre.Y, 0,
					1, 0, obeliskAreaSoundRadius, 0)
			}
		}
	})
	later(obeliskRevertAt, func() {
		if going() {
			c.obeliskSetStones(obelisk, obelisk.id)
		}
	})
	later(obeliskPortalAt, func() {
		if !going() {
			return
		}
		viewers := c.obeliskNearby(obelisk, p)
		for _, tile := range obeliskPadTiles(obelisk) {
			obeliskGraphicAt(viewers, obeliskPortalGraphic, obeliskPortalHeight, tile)
		}
	})
	later(obeliskTeleportAt, func() {
		if !going() {
			return
		}
		c.mu.Lock()
		delete(c.active, index)
		c.mu.Unlock()
		destination := obelisks[to]
		for _, traveller := range c.obeliskPlayers(p) {
			if traveller == nil || !traveller.IsRegistered() ||
				!obeliskOnPad(traveller, obelisk) || hitpointsOf(traveller) <= 0 {
				continue
			}
			if game.TeleBlockIsBlocked(traveller) {
				traveller.SendMessage(game.TeleBlockAttemptMessage(traveller))
				continue
			}
			message := obeliskRandomMessage
			if chosen {
				message = obeliskChosenMessage
			}
			traveller.SendTypedMessage(spamChatType, message, "")
			from := traveller.Location()
			landing := c.obeliskRandomTile(destination)
			game.MovePlayerTo(traveller, landing)
			c.emitEvent(game.TeleportLandedEventName, &game.TeleportLandedPayload{
				Player: traveller, From: from, FromInstance: false, To: landing,
			})
		}
	})
	return true
}

// obeliskResetActive is the shutdown reset: glowing stones
// go back and no activation is left going.
func (c *batch4aCtx) obeliskResetActive() {
	c.mu.Lock()
	indexes := make([]int, 0, len(c.active))
	for index := range c.active {
		indexes = append(indexes, index)
	}
	c.active = map[int]*obeliskActivation{}
	c.mu.Unlock()
	for _, index := range indexes {
		c.obeliskSetStones(obelisks[index], obelisks[index].id)
	}
}

func (c *batch4aCtx) obeliskHardDiary(p *game.Player) bool {
	return c.batch4aDiaryClaimed(p, "wilderness", "hard")
}

// obeliskSavedChoice is the saved choice, 1-6, or 0.
func obeliskSavedChoice(p *game.Player) int {
	choice := attrInt(p, obeliskDestinationAttr)
	if choice >= 1 && choice <= len(obelisks) {
		return choice
	}
	return 0
}

// obeliskHouseIDs are the house obelisk's resolved gameval
// ids; -1s fail closed.
type obeliskHouseIDs struct {
	loc           int
	warning       int
	warningVarbit int
	seq           int
}

func (c *batch4aCtx) obeliskHouse() (obeliskHouseIDs, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.houseDone {
		return c.house, true
	}
	ids := obeliskHouseIDs{
		loc:           c.locID(obeliskHouseLocName),
		warning:       c.interfaceID(obeliskHouseWarningName),
		warningVarbit: c.varbitID(obeliskHouseWarningVarbit),
		seq:           c.seqID(obeliskHouseSeqName),
	}
	if ids.loc < 0 || ids.warning < 0 || ids.warningVarbit < 0 || ids.seq < 0 {
		return ids, false
	}
	c.house, c.houseDone = ids, true
	return ids, true
}

func (c *batch4aCtx) obeliskIsHouse(event *plugins.ObjectInteractionEvent) bool {
	house, ok := c.obeliskHouse()
	return ok && event.ObjectID == house.loc
}

// obeliskOf is the obelisk whose stone was clicked: its
// index, and one of its own four stones (the map has a
// stray copy of one). -1 for none.
func obeliskOf(event *plugins.ObjectInteractionEvent) int {
	index := -1
	for i, obelisk := range obelisks {
		if obelisk.id == event.ObjectID {
			index = i
		}
	}
	if index < 0 {
		return -1
	}
	at := event.Location
	if event.Object != nil {
		at = event.Object.Location()
	} else if at == (game.Location{}) {
		return index
	}
	for _, stone := range obeliskStones(obelisks[index]) {
		if stone.X == at.X && stone.Y == at.Y {
			return index
		}
	}
	return -1
}

func (c *batch4aCtx) obeliskActivateOption(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if c.obeliskIsHouse(event) {
		return c.obeliskHouseTeleport(p, c.pickIndex(len(obelisks)), false)
	}
	index := obeliskOf(event)
	if index < 0 {
		return false
	}
	c.obeliskActivate(p, index, c.pickIndex(len(obelisks)), false)
	return true
}

func (c *batch4aCtx) obeliskTeleportToDestination(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	house := c.obeliskIsHouse(event)
	index := -1
	if !house {
		index = obeliskOf(event)
		if index < 0 {
			return false
		}
	}
	if !c.obeliskHardDiary(p) {
		p.SendMessage(obeliskNeedsDiary)
		return true
	}
	choice := obeliskSavedChoice(p)
	if choice == 0 {
		p.SendMessage(obeliskNoDestination)
		return true
	}
	if house {
		return c.obeliskHouseTeleport(p, choice-1, true)
	}
	c.obeliskActivate(p, index, choice-1, true)
	return true
}

func (c *batch4aCtx) obeliskSetDestination(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !c.obeliskIsHouse(event) && obeliskOf(event) < 0 {
		return false
	}
	if !c.obeliskHardDiary(p) {
		p.SendMessage(obeliskNeedsDiary)
		return true
	}
	levels := make([]string, len(obelisks))
	for i, obelisk := range obelisks {
		levels[i] = obelisk.level
	}
	p.SetAttribute(obeliskMenuAttr, true)
	if snd := richSenderOf(p); snd != nil {
		snd.SendInterfaceScriptWithArgs(batch4aModalScript,
			game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	}
	p.SetInterfaceId(obeliskMenuInterface)
	if snd := richSenderOf(p); snd != nil {
		snd.MountSubInterface(batch4aMainModalUID, obeliskMenuInterface, 0)
		snd.SendClientScript(obeliskMenuScript,
			game.ClientScriptString(obeliskMenuTitle),
			game.ClientScriptString(strings.Join(levels, "|")),
			game.ClientScriptInt(1))
		snd.SendInterfaceFlagsRange(
			(obeliskMenuInterface<<16)|obeliskMenuChoices, 0, 512, obeliskPauseButton)
	}
	return true
}

// obeliskTeleportAllowed is teleportAllowed: checkReqs
// with no Wilderness level limit (Infinity upstream).
func obeliskTeleportAllowed(p *game.Player, to int) bool {
	tile := obeliskPadTiles(obelisks[to])[4]
	return game.CheckTeleportReqs(p, tile, 1<<30, "")
}

// obeliskHousePending is the house teleport waiting on the
// warning screen.
type obeliskHousePending struct {
	to     int
	chosen bool
}

// obeliskHouseTeleport shows the recorded warning screen;
// its answer takes the player to obelisk to.
func (c *batch4aCtx) obeliskHouseTeleport(p *game.Player, to int, chosen bool) bool {
	house, ok := c.obeliskHouse()
	if !ok {
		return true // fail closed without cache ids
	}
	if !obeliskTeleportAllowed(p, to) {
		return true
	}
	sendVarbit(p, house.warningVarbit, obeliskHouseWarningValue)
	if snd := richSenderOf(p); snd != nil {
		snd.SendInterfaceScriptWithArgs(batch4aModalScript,
			game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	}
	p.SetInterfaceId(house.warning)
	if snd := richSenderOf(p); snd != nil {
		snd.MountSubInterface(batch4aMainModalUID, house.warning, 0)
		if display, ok := p.Session.(batch4aDisplaySender); ok {
			display.SendInterfaceDisplayState(
				(house.warning<<16)|obeliskHouseToggle, true)
		}
		snd.SendString(obeliskHouseWarningText,
			(house.warning<<16)|obeliskHouseMessage)
		snd.SendInterfaceFlagsRange(
			(house.warning<<16)|obeliskHouseButtons, 0, 1, obeliskPauseButton)
		snd.SendInterfaceFlagsRange(
			(house.warning<<16)|obeliskHouseToggle, 0, 0, obeliskPauseButton)
	}
	p.SetAttribute(obeliskHouseWarningAttr, obeliskHousePending{to: to, chosen: chosen})
	return true
}

// obeliskEnterWilderness is "Enter Wilderness": the portal
// seq, then the landing outside the house 2 ticks later.
func (c *batch4aCtx) obeliskEnterWilderness(p *game.Player, pending obeliskHousePending) {
	house, ok := c.obeliskHouse()
	if !ok || !obeliskTeleportAllowed(p, pending.to) {
		return
	}
	landing := c.obeliskRandomTile(obelisks[pending.to])
	arrive := func() {
		// The chosen arrival line from the house, for
		// Activate's random obelisk too.
		p.SendTypedMessage(spamChatType, obeliskChosenMessage, "")
		from := p.Location()
		exit := map[string]any{"player": p, "to": landing, "handled": false}
		c.emitEvent("construction:exit-house", exit)
		handled, _ := exit["handled"].(bool)
		if !handled {
			game.MovePlayerTo(p, landing)
		}
		c.emitEvent(game.TeleportLandedEventName, &game.TeleportLandedPayload{
			Player: p, From: from, FromInstance: handled, To: landing,
		})
		p.PerformAnimation(game.ResetAnimationID, 0)
	}
	if c.taskManager() == nil {
		p.PerformAnimation(house.seq, 0)
		arrive()
		return
	}
	c.runSteps(p, map[int][]func(){
		0:                      {func() { p.PerformAnimation(house.seq, 0) }},
		obeliskHouseTeleportAt: {arrive},
	})
}

// obeliskAnswerWarning handles the warning screen's
// buttons; true when it claimed the click.
func (c *batch4aCtx) obeliskAnswerWarning(event *plugins.InterfaceActionClickEvent) bool {
	house, ok := c.obeliskHouse()
	if !ok {
		return false
	}
	group, child := batch4aGroupChild(event)
	if group != house.warning || child != obeliskHouseButtons {
		return false
	}
	p := event.Player
	if p == nil {
		return false
	}
	pending, isPending := p.GetAttribute(obeliskHouseWarningAttr).(obeliskHousePending)
	if !isPending || p.GetInterfaceId() != house.warning {
		return false
	}
	event.Handled = true
	p.SetAttribute(obeliskHouseWarningAttr, nil)
	batch4aCloseSub(p, batch4aMainModalUID)
	p.SetInterfaceId(-1)
	if event.Action == obeliskHouseEnter {
		c.obeliskEnterWilderness(p, pending)
	}
	return true
}

func (c *batch4aCtx) obeliskCloseMenu(p *game.Player) {
	p.SetAttribute(obeliskMenuAttr, nil)
	if snd := richSenderOf(p); snd != nil {
		snd.SendInterfaceScriptWithArgs(obeliskRestoreScript)
	}
	batch4aCloseSub(p, batch4aMainModalUID)
	p.SetInterfaceId(-1)
}

// obeliskChooseDestination is chooseDestination: the
// warning answer first, then the menu choice (sub + 1).
func (c *batch4aCtx) obeliskChooseDestination(event *plugins.InterfaceActionClickEvent) {
	if c.obeliskAnswerWarning(event) {
		return
	}
	group, child := batch4aGroupChild(event)
	if group != obeliskMenuInterface || child != obeliskMenuChoices {
		return
	}
	p := event.Player
	if p == nil || !attrBool(p, obeliskMenuAttr) {
		return
	}
	if p.GetInterfaceId() != obeliskMenuInterface {
		p.SetAttribute(obeliskMenuAttr, nil)
		return
	}
	sub := event.Action
	if sub < 0 || sub >= len(obelisks) {
		return
	}
	event.Handled = true
	p.SetAttribute(obeliskDestinationAttr, sub+1)
	sendVarbit(p, c.varbitID(obeliskChoiceVarbit), sub+1)
	c.obeliskCloseMenu(p)
}

func (c *batch4aCtx) obeliskMenuClosed(payload any) {
	p, id, ok := batch4aInterfaceClosed(payload)
	if !ok {
		return
	}
	if house, resolved := c.obeliskHouse(); resolved && id == house.warning {
		p.SetAttribute(obeliskHouseWarningAttr, nil)
	}
	if id == obeliskMenuInterface && attrBool(p, obeliskMenuAttr) {
		p.SetAttribute(obeliskMenuAttr, nil)
	}
}

func (c *batch4aCtx) obeliskLogin(event *plugins.PlayerLoginEvent) {
	if event.Player != nil {
		sendVarbit(event.Player, c.varbitID(obeliskChoiceVarbit),
			obeliskSavedChoice(event.Player))
	}
}

func attachWildernessObelisks(api *plugins.Api) {
	registerShared(api)
	batch4aShared.state = shared
	c := batch4aShared
	api.PersistAttribute(obeliskDestinationAttr, 0)
	api.OnObjectInteractionNamed("Obelisk", map[string]plugins.ObjectInteractionHandler{
		"Activate":                c.obeliskActivateOption,
		"Teleport to Destination": c.obeliskTeleportToDestination,
		"Set Destination":         c.obeliskSetDestination,
		// The house obelisk's own (lower-case) options.
		"Teleport to destination": c.obeliskTeleportToDestination,
		"Set destination":         c.obeliskSetDestination,
	})
	api.OnInterfaceActionClick(c.obeliskChooseDestination)
	api.OnCustomEvent("interface:closed", c.obeliskMenuClosed)
	api.OnPlayerLogin(c.obeliskLogin)
	api.OnServerShutdown(func(*plugins.ServerLifecycleEvent) {
		c.obeliskResetActive()
	})
}

// WildernessObelisksPlugin is the WildernessObelisks plugin
// value.
var WildernessObelisksPlugin = plugins.Plugin{
	Name:        "WildernessObelisks",
	Description: "The six Wilderness obelisks and the house obelisk: activating one teleports everyone on its pad (the house one, its user) to a random or chosen obelisk, with Set Destination after the hard diary.",
	Members:     true,
	Register:    attachWildernessObelisks,
}
