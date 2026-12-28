// Package upstreamdelta ports upstream plugins that landed
// after the Go port's content census. This file (Worker B,
// Phase 141 batch 3) ports six world/objects/areas
// entries, behaviour transcribed from tsps-main
// server/plugins (no verbatim imports; the scroll lines
// and locked-door table are transcribed from
// objects/data/message-scrolls.json and
// objects/data/locked-doors.json):
//
//   - areas/KaruulmSlayerDungeon (members): extreme heat,
//     4 damage a tick beyond the entrance chamber without
//     boots of stone/brimstone/granite boots or the elite
//     Kourend & Kebos Diary reward.
//   - objects/MessageScrolls (no members flag upstream):
//     Falador bank notice boards (read from up to 5 tiles)
//     and Varrock's Combat Scroll open the plain message
//     scroll (220) with their recorded lines.
//   - objects/LockedDoors (no members flag upstream):
//     doors that never open answer Open with their locked
//     line, claimed through "door:toggle" before the
//     generic Doors swing.
//   - areas/KillerwattPlane (members): Professor
//     Oddenstein's portal after Ernest the Chicken, his
//     insulated-boots warning, and the Portal Home back.
//   - objects/PineapplePlant (members): Karamja's wild
//     pineapple plants picked a stage at a time, regrowing
//     a stage at a time (bare plants come back full).
//   - objects/BirdBath (members): drink from Civitas illa
//     Fortis' bird baths, four random outcomes.
//
// Seam census (Go, HEAD 8d09cf4): none of the six had Go
// handling (Karuulm appears only as slayer/diary/agility
// geography; Pickable has no Pineapple Plant row). The
// generic systems they ride already exist and are reused,
// not duplicated: areas (game.Area ProcessHook), doors
// ("door:toggle" claim + route BlockAccessFlags),
// pickable's "world:picked" emit shape, the diary
// "diary:is-reward-claimed" answerer (diary key "kourend"
// exists), "quest:is-complete" / "quest:stage-changed",
// the npc-dialogue transcript runtime (the Oddenstein
// warning variant is in data/definitions/
// npc-dialogues.json), and game.PoisonEntity /
// CanProjectileAttackBounds. Ids upstream resolves
// through CacheDefinitions gamevals were cache-read
// against the rev-242 cache and are transcribed as
// literals below (notice boards 24098/24099, combat
// scroll 5094, locked locs 9563/55096/21341/11763,
// hosidius_man_on_toilet 6776, seq poh_pool_drink_silent
// 10415, messagescroll 220 with line components
// messcroll1-15 = children 1-15), so this file needs no
// cache wiring. Item/NPC ids are from the upstream
// generated identifier classes (cache-derived).
//
// Deviations and named gaps:
//   - MessageScrolls far read: Go's
//     plugins.ObjectRouteEvent has no ApproachRange field
//     (upstream routeEvent.approachRange), so a player
//     already within 5 tiles with a clear line reads
//     where they stand (Destination override, as
//     upstream), but a player further away walks up to
//     the board instead of stopping 5 tiles out. The
//     scroll itself is unaffected.
//   - LockedDoors route: upstream defers its route hook
//     to server startup so it runs after Doors' own
//     face-only wall-door route and clears 0x5. Go
//     registration after hub Load is ignored, so the
//     hook registers directly; it clears the flags only
//     if upstreamdelta loads after doors (the current
//     pluginwiring import order does: doors line 34,
//     upstreamdelta line 101). If that order flips, the
//     locked line still answers, only the walk-to tile
//     reverts to Doors' face-only reach.
//   - KillerwattPlane moves are instant SetLocation (no
//     animation/sound, as upstream moveTo); the portal
//     varbit readback goes through the session GetVarbit
//     extension (the hunter precedent), fail-closed to
//     "portal closed" without it.
//   - Emits kept fail-closed (no Go listener yet, as the
//     upstream league listeners are unported):
//     bird-bath:drank. "world:picked" is emitted in
//     pickable's map shape for its existing listeners.
package upstreamdelta

import (
	"math/rand"
	"strconv"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Transcribed ids (upstream identifier classes and
// rev-242 cache gamevals, cache-read).
const (
	batch3bBootsOfStoneID    = 23037 // BOOTS_OF_STONE
	batch3bBootsOfBrimstone  = 22951 // BOOTS_OF_BRIMSTONE
	batch3bGraniteBootsID    = 21643 // GRANITE_BOOTS
	batch3bPineappleID       = 2114  // PINEAPPLE
	batch3bBowlID            = 1923  // BOWL
	batch3bJugID             = 1935  // JUG
	batch3bBucketID          = 1925  // BUCKET
	batch3bVialID            = 229   // VIAL
	batch3bOddensteinID      = 3562  // PROFESSOR_ODDENSTEIN
	batch3bHosidiusManID     = 6776  // loc-era npc hosidius_man_on_toilet
	batch3bNoticeBoardID     = 24098 // loc fai_falador_noticeboard
	batch3bNoticeBoard2ID    = 24099 // loc fai_falador_noticeboard2
	batch3bCombatScrollID    = 5094  // loc fai_varrock_combat_scroll1_mirror
	batch3bPrisonBarsDoorID  = 9563  // loc prisonbarsdoor_locked
	batch3bFortisDoorID      = 55096 // loc fortis_door_l_locked
	batch3bFrisbDoorID       = 21341 // loc frisb_abode_door_locked
	batch3bOuthouseDoorID    = 11763 // loc hos_grape_odddoor
	batch3bDrinkSeq          = 10415 // seq poh_pool_drink_silent
	batch3bScrollInterfaceID = 220   // interface messagescroll
	batch3bMainModalScript   = 2524  // toplevel_mainmodal_open
	batch3bSpamChatType      = 105   // protocol.ChatTypeSpam
)

// batch3bSender is the session surface this file sends
// through (PacketSender upstream); a session without it
// drops the sends.
type batch3bSender interface {
	SendVarbit(id, value int)
	SendInterface(id int)
	SendString(text string, uid int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

func batch3bSenderOf(p *game.Player) batch3bSender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(batch3bSender)
	return s
}

// batch3bState is batch 3 worker B's shared state: the
// plugin Api surface the handlers call back through and
// the per-player/per-tile pending state upstream keeps in
// WeakMaps/WeakSets/Maps.
type batch3bState struct {
	api  *plugins.Api
	emit func(name string, payload any)

	scheduleDelay func(delay int, fn func()) func() // test seam; nil = task manager
	rand          func() float64                    // test seam; nil = math/rand
	objects       plugins.ObjectManagerAPI          // test override; nil = api's

	reading       map[*game.Player]bool
	pendingAnswer map[*game.Player]*struct{}
	drinking      map[*game.Player]bool
	plants        map[string]*batch3bPlant
}

func newBatch3bState() *batch3bState {
	return &batch3bState{
		reading:       map[*game.Player]bool{},
		pendingAnswer: map[*game.Player]*struct{}{},
		drinking:      map[*game.Player]bool{},
		plants:        map[string]*batch3bPlant{},
	}
}

var batch3b = newBatch3bState()

func (s *batch3bState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
}

func (s *batch3bState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// batch3bSchedule runs fn after delay ticks (upstream
// CountdownTask) and returns a cancel func; without a
// task manager the action never runs.
func (s *batch3bState) batch3bSchedule(delay int, fn func()) func() {
	if s.scheduleDelay != nil {
		return s.scheduleDelay(delay, fn)
	}
	if s.api != nil {
		if manager := s.api.GetTaskManager(); manager != nil {
			task := game.NewTask(delay, func(int64) bool {
				fn()
				return true
			})
			manager.Schedule(task)
			return task.Stop
		}
	}
	return func() {}
}

func (s *batch3bState) batch3bRand() float64 {
	if s.rand != nil {
		return s.rand()
	}
	return rand.Float64()
}

func (s *batch3bState) objectManager() plugins.ObjectManagerAPI {
	if s.objects != nil {
		return s.objects
	}
	if s.api != nil {
		return s.api.GetObjectManager()
	}
	return nil
}

// batch3bHitpoints is the player's current Hitpoints
// (getHitpoints upstream).
func batch3bHitpoints(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(game.SkillHitpoints)
}

// batch3bStartChain starts a dialogue chain, nil-safe.
func batch3bStartChain(p *game.Player, chain *game.DialogueChainBuilder) {
	if p == nil || chain == nil {
		return
	}
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(chain)
	}
}

func init() {
	plugins.Register(KaruulmSlayerDungeonPlugin)
	plugins.Register(MessageScrollsPlugin)
	plugins.Register(LockedDoorsPlugin)
	plugins.Register(KillerwattPlanePlugin)
	plugins.Register(PineapplePlantPlugin)
	plugins.Register(BirdBathPlugin)
}

// ---------------------------------------------------------------------------
// KaruulmSlayerDungeon (areas/KaruulmSlayerDungeon.plugin.js)
// ---------------------------------------------------------------------------

const batch3bKaruulmDamage = 4

// batch3bInKaruulmEntrance reports the Tasakaal's
// chamber the elevator lands in (1303-1320, 10185-10214,
// level 0), the one cool room.
func batch3bInKaruulmEntrance(at game.Location) bool {
	return at.Z == 0 && at.X >= 1303 && at.X <= 1320 && at.Y >= 10185 && at.Y <= 10214
}

// batch3bDiaryClaimed is the "diary:is-reward-claimed"
// query payload ({ player, diary, tier, claimed }
// upstream; the achievementdiaries answerer reads it by
// field name).
type batch3bDiaryClaimed struct {
	Player  *game.Player
	Diary   string
	Tier    string
	Claimed bool
}

func (s *batch3bState) batch3bKaruulmProtected(p *game.Player) bool {
	if p.Equipment() != nil {
		switch p.Equipment().ItemAt(game.FeetSlot).ID() {
		case batch3bBootsOfStoneID, batch3bBootsOfBrimstone, batch3bGraniteBootsID:
			return true
		}
	}
	request := &batch3bDiaryClaimed{Player: p, Diary: "kourend", Tier: "elite"}
	s.emitEvent("diary:is-reward-claimed", request)
	return request.Claimed
}

// batch3bKaruulmArea is every level of the dungeon west
// of the Alchemical Hydra's chamber; its Process burns
// unprotected players beyond the entrance chamber for 4
// a tick. No warning is sent (upstream: the Wiki warning
// text is not recorded anywhere).
func (s *batch3bState) batch3bKaruulmArea() *game.Area {
	area := game.NewArea("Karuulm Slayer Dungeon", []game.Boundary{
		game.NewBoundary(1230, 1355, 10130, 10290, 0),
		game.NewBoundary(1230, 1361, 10130, 10290, 1),
		game.NewBoundary(1230, 1356, 10130, 10290, 2),
	})
	area.ProcessHook = func(actor game.AreaActor) {
		if actor == nil || !actor.IsPlayer() {
			return
		}
		player := actor.AsPlayer()
		if player == nil || !player.IsRegistered() || batch3bHitpoints(player) <= 0 {
			return
		}
		if batch3bInKaruulmEntrance(player.Location()) || s.batch3bKaruulmProtected(player) {
			return
		}
		if combat := player.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage([]*game.HitDamage{
				game.NewHitDamage(batch3bKaruulmDamage, game.HitMaskRed),
			})
		}
	}
	return area
}

// KaruulmSlayerDungeonPlugin is areas/KaruulmSlayerDungeon
// (members upstream).
var KaruulmSlayerDungeonPlugin = plugins.Plugin{
	Name:        "KaruulmSlayerDungeon",
	Description: "The Karuulm Slayer Dungeon's extreme heat: 4 damage a tick beyond the entrance chamber without boots of stone, brimstone or granite boots, or the elite Kourend & Kebos Diary reward.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3b.attach(api)
		api.RegisterArea(batch3b.batch3bKaruulmArea())
	},
}

// ---------------------------------------------------------------------------
// MessageScrolls (objects/MessageScrolls.plugin.js +
// objects/data/message-scrolls.json, transcribed)
// ---------------------------------------------------------------------------

const batch3bScrollBusyVarbit = 12393

// batch3bScroll is one message-scroll entry: its locs,
// optional read-from-afar range (0 = walk up), and the 15
// lines written to messcroll1-15, blanks included.
type batch3bScroll struct {
	locs      []int
	readRange int
	lines     [15]string
}

var batch3bScrolls = []batch3bScroll{
	{
		locs:      []int{batch3bNoticeBoardID, batch3bNoticeBoard2ID},
		readRange: 5,
		lines: [15]string{
			"", "",
			"If you're worried about someone stealing items from your",
			"bank, why not protect yourself with a Bank PIN?",
			"",
			"A Bank PIN is a four-digit number. It's like a password that",
			"protects your bank account. If you set one, you'll be asked to",
			"enter it before you can take items out of the bank.",
			"",
			"If you're interested, speak to the bankers and ask about Bank",
			"PINs.",
			"",
			"But remember, KEEP YOUR PIN SECRET!",
			"", "",
		},
	},
	{
		locs: []int{batch3bCombatScrollID},
		lines: [15]string{
			"", "", "", "",
			"A Beginner's Guide to Killing Things",
			"by Ali Morrisane",
			"",
			"Step 1: Choose your target.",
			"Step 2: Hit it.",
			"Step 3: Go to Step 2.",
			"", "", "", "", "",
		},
	},
}

func batch3bScrollFor(objectID int) *batch3bScroll {
	for i := range batch3bScrolls {
		for _, loc := range batch3bScrolls[i].locs {
			if loc == objectID {
				return &batch3bScrolls[i]
			}
		}
	}
	return nil
}

// batch3bScrollDistance is the Chebyshev tiles between
// the player and the nearest tile of the loc footprint.
func batch3bScrollDistance(at, where game.Location, width, length int) int {
	dx := where.X - at.X
	if v := at.X - (where.X + width - 1); v > dx {
		dx = v
	}
	if dx < 0 {
		dx = 0
	}
	dy := where.Y - at.Y
	if v := at.Y - (where.Y + length - 1); v > dy {
		dy = v
	}
	if dy < 0 {
		dy = 0
	}
	if dy > dx {
		return dy
	}
	return dx
}

// batch3bScrollRoute lets a player within readRange of a
// notice board, with a clear line to it, read where they
// stand (Read is op1). Further away upstream sets
// approachRange; Go's route event has no such field (file
// header), so the walk-to is the ordinary one.
func (s *batch3bState) batch3bScrollRoute(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.Object == nil || event.ClickType != 1 {
		return
	}
	scroll := batch3bScrollFor(event.ObjectID)
	if scroll == nil || scroll.readRange <= 0 {
		return
	}
	where := event.Object.Location()
	at := event.Player.Location()
	if at.Z != where.Z {
		return
	}
	width, length := 1, 1
	if event.Definition != nil {
		if v := event.Definition.SizeX(); v > 0 {
			width = v
		}
		if v := event.Definition.SizeY(); v > 0 {
			length = v
		}
	}
	if batch3bScrollDistance(at, where, width, length) > scroll.readRange ||
		!game.CanProjectileAttackBounds(at, 1, 1, where, width, length) {
		return
	}
	destination := at
	event.Destination = &destination
}

// batch3bScrollRead opens the plain message scroll:
// every line component written (blanks too), the
// main-modal script, the interface, and the busy varbit
// to 1 while it is open.
func (s *batch3bState) batch3bScrollRead(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	scroll := batch3bScrollFor(event.ObjectID)
	if scroll == nil {
		return false
	}
	player := event.Player
	if sender := batch3bSenderOf(player); sender != nil {
		for i, line := range scroll.lines {
			sender.SendString(line, (batch3bScrollInterfaceID<<16)|(i+1))
		}
		sender.SendClientScript(batch3bMainModalScript, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
		sender.SendInterface(batch3bScrollInterfaceID)
		sender.SendVarbit(batch3bScrollBusyVarbit, 1)
	}
	s.reading[player] = true
	return true
}

// batch3bScrollClosed clears the busy varbit when the
// scroll this plugin opened closes.
func (s *batch3bState) batch3bScrollClosed(payload any) {
	var player *game.Player
	var interfaceID int
	switch e := payload.(type) {
	case game.InterfaceClosedEvent:
		player, interfaceID = e.Player, e.InterfaceID
	case *game.InterfaceClosedEvent:
		if e == nil {
			return
		}
		player, interfaceID = e.Player, e.InterfaceID
	default:
		return
	}
	if player == nil || interfaceID != batch3bScrollInterfaceID || !s.reading[player] {
		return
	}
	delete(s.reading, player)
	game.SendVarbit(player, batch3bScrollBusyVarbit, 0)
}

// MessageScrollsPlugin is objects/MessageScrolls (no
// members flag upstream).
var MessageScrollsPlugin = plugins.Plugin{
	Name:        "MessageScrolls",
	Description: "Reading the Falador bank notice boards (from a few tiles away) and Varrock's Combat Scroll, which open the plain message scroll with their recorded lines.",
	Register: func(api *plugins.Api) {
		batch3b.attach(api)
		api.OnObjectRoute(batch3b.batch3bScrollRoute)
		api.OnObjectInteractionNamed("Notice board", map[string]plugins.ObjectInteractionHandler{
			"Read": batch3b.batch3bScrollRead,
		})
		api.OnObjectInteractionNamed("Combat Scroll", map[string]plugins.ObjectInteractionHandler{
			"Read": batch3b.batch3bScrollRead,
		})
		api.OnCustomEvent("interface:closed", batch3b.batch3bScrollClosed)
	},
}

// ---------------------------------------------------------------------------
// LockedDoors (objects/LockedDoors.plugin.js +
// objects/data/locked-doors.json, transcribed)
// ---------------------------------------------------------------------------

// batch3bLockedDoor is one never-opening door: its loc,
// locked line, and how the line arrives (chat, message
// box, or an NPC chathead), with optional sound/delay.
type batch3bLockedDoor struct {
	loc        int
	message    string
	box        bool
	npcID      int // 0 = no chathead
	expression int
	sound      int // 0 = silent
	delay      int // ticks before the line; 0 = at once
}

var batch3bLockedDoors = []batch3bLockedDoor{
	{loc: batch3bPrisonBarsDoorID, message: "The door is securely locked.", sound: 2402},
	{loc: batch3bFortisDoorID, message: "The door is locked.", box: true, sound: 2402},
	{loc: batch3bFrisbDoorID, message: "The door is locked."},
	{loc: batch3bOuthouseDoorID, message: "Occupied!", npcID: batch3bHosidiusManID, expression: 614, sound: 2402, delay: 1},
}

func batch3bLockedDoorFor(objectID int) *batch3bLockedDoor {
	for i := range batch3bLockedDoors {
		if batch3bLockedDoors[i].loc == objectID {
			return &batch3bLockedDoors[i]
		}
	}
	return nil
}

func batch3bAnswerLockedDoor(player *game.Player, door *batch3bLockedDoor) {
	if door.sound != 0 {
		game.SendSoundEffect(player, door.sound, 1, 0, 1)
	}
	chain := game.NewDialogueChainBuilder()
	switch {
	case door.npcID != 0:
		chain.Add(game.NewNpcDialogue(0, door.npcID, door.message).
			WithExpression(game.DialogueExpression(door.expression)))
		batch3bStartChain(player, chain)
	case door.box:
		chain.Add(game.NewStatementDialogue(0, door.message))
		batch3bStartChain(player, chain)
	default:
		player.SendMessage(door.message)
	}
}

// batch3bRefuseLockedDoor claims "door:toggle" for a
// locked door before any cache pair is looked up, so the
// generic Doors swing never opens it. A delayed answer
// (the occupied outhouse) is one pending per player: a
// second click replaces the first, and a player who
// logged out or was moved off the tile gets no line.
func (s *batch3bState) batch3bRefuseLockedDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil {
		return
	}
	door := batch3bLockedDoorFor(event.ObjectID)
	if door == nil {
		return
	}
	event.Handled = true
	player := event.Player
	if door.delay <= 0 {
		batch3bAnswerLockedDoor(player, door)
		return
	}
	at := player.Location()
	token := &struct{}{}
	s.pendingAnswer[player] = token
	s.batch3bSchedule(door.delay, func() {
		if s.pendingAnswer[player] != token {
			return
		}
		delete(s.pendingAnswer, player)
		if player.IsRegistered() && player.Location().Equals(at) {
			batch3bAnswerLockedDoor(player, door)
		}
	})
}

// batch3bRouteLockedDoor undoes Doors' face-only reach
// (blockAccessFlags 0x5) for a locked door: live answers
// these from either side, wall end tiles included.
func (s *batch3bState) batch3bRouteLockedDoor(event *plugins.ObjectRouteEvent) {
	if event == nil {
		return
	}
	if batch3bLockedDoorFor(event.ObjectID) != nil && event.BlockAccessFlags != 0 {
		event.BlockAccessFlags &^= 0x5
	}
}

// LockedDoorsPlugin is objects/LockedDoors (no members
// flag upstream).
var LockedDoorsPlugin = plugins.Plugin{
	Name:        "LockedDoors",
	Description: "Doors that never open (the Port Sarim jail cells, Neitiznot's houses, a Civitas illa Fortis door, the occupied outhouses) answer Open with their recorded locked line.",
	Register: func(api *plugins.Api) {
		batch3b.attach(api)
		api.OnCustomEvent("door:toggle", batch3b.batch3bRefuseLockedDoor)
		api.OnObjectRoute(batch3b.batch3bRouteLockedDoor)
	},
}

// ---------------------------------------------------------------------------
// KillerwattPlane (areas/KillerwattPlane.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch3bPortalVarbit    = 1766 // slayer_killerwatt_portal_check
	batch3bOddensteinPage  = "Professor Oddenstein"
	batch3bPortalWarning   = "attempting-to-enter-the-interdimensional-rift-without-wearing-insulated-boots"
	batch3bGoThroughAction = "The player enters the portal machine into the Killerwatt plane."
	batch3bInsulatedBoots  = "Insulated boots"
)

var (
	batch3bPlaneLanding = game.Location{X: 2677, Y: 5214, Z: 2}
	batch3bRoomLanding  = game.Location{X: 3110, Y: 3363, Z: 2}
)

func (s *batch3bState) batch3bErnestComplete(p *game.Player) bool {
	request := &game.QuestStateRequest{Player: p, Key: "ernest_the_chicken"}
	s.emitEvent("quest:is-complete", request)
	return request.Complete
}

// batch3bSyncPortal shows/hides the Interdimensional
// rift multiloc leaf from the quest state.
func (s *batch3bState) batch3bSyncPortal(p *game.Player) {
	value := 0
	if s.batch3bErnestComplete(p) {
		value = 1
	}
	game.SendVarbit(p, batch3bPortalVarbit, value)
}

func batch3bPortalOpen(p *game.Player) bool {
	if p == nil || p.Session == nil {
		return false
	}
	if w, ok := p.Session.(interface{ GetVarbit(id int) int }); ok {
		return w.GetVarbit(batch3bPortalVarbit) == 1
	}
	return false
}

func batch3bWearsInsulatedBoots(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	id := p.Equipment().ItemAt(game.FeetSlot).ID()
	return id > 0 && p.ItemName(id) == batch3bInsulatedBoots
}

// batch3bEnterRift goes through with insulated boots
// worn; without them Professor Oddenstein warns first.
func (s *batch3bState) batch3bEnterRift(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if batch3bWearsInsulatedBoots(player) {
		player.SetLocation(batch3bPlaneLanding)
		return true
	}
	s.emitEvent("npc-dialogue:start", &game.StartNamedRequest{
		Player:          player,
		NPCID:           batch3bOddensteinID,
		HasNPCID:        true,
		DefinitionName:  batch3bOddensteinPage,
		DefinitionID:    batch3bOddensteinID,
		Variant:         batch3bPortalWarning,
		VariantPage:     batch3bOddensteinPage,
		HasVariant:      true,
		VariantIsObject: true,
		Exact:           true,
	})
	return true
}

// batch3bGoThroughAfterWarning answers the warning
// transcript's go-through action (both answers that go on
// anyway end on it), re-checking the portal is still
// open in case the quest was reset meanwhile.
func (s *batch3bState) batch3bGoThroughAfterWarning(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != batch3bOddensteinID || event.Text != batch3bGoThroughAction {
		return
	}
	event.Handled = true
	event.End = true
	if batch3bPortalOpen(event.Player) {
		event.Player.SetLocation(batch3bPlaneLanding)
	}
}

func (s *batch3bState) batch3bEnterPortalHome(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	event.Player.SetLocation(batch3bRoomLanding)
	return true
}

func (s *batch3bState) batch3bPortalLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		s.batch3bSyncPortal(event.Player)
	}
}

func (s *batch3bState) batch3bPortalStageChanged(payload any) {
	switch e := payload.(type) {
	case *game.QuestStageChangedEvent:
		if e != nil && e.Key == "ernest_the_chicken" && e.Player != nil {
			s.batch3bSyncPortal(e.Player)
		}
	case game.QuestStageChangedEvent:
		if e.Key == "ernest_the_chicken" && e.Player != nil {
			s.batch3bSyncPortal(e.Player)
		}
	}
}

// KillerwattPlanePlugin is areas/KillerwattPlane
// (members upstream).
var KillerwattPlanePlugin = plugins.Plugin{
	Name:        "KillerwattPlane",
	Description: "Opens Professor Oddenstein's portal to the Killerwatt plane after Ernest the Chicken, with his warning for players without insulated boots, and the plane's Portal Home back.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3b.attach(api)
		api.OnObjectInteractionNamed("Interdimensional rift", map[string]plugins.ObjectInteractionHandler{
			"Enter": batch3b.batch3bEnterRift,
		})
		api.OnObjectInteractionNamed("Portal Home", map[string]plugins.ObjectInteractionHandler{
			"Enter": batch3b.batch3bEnterPortalHome,
		})
		api.OnCustomEvent("npc-dialogue:action", batch3b.batch3bGoThroughAfterWarning)
		api.OnCustomEvent("quest:stage-changed", batch3b.batch3bPortalStageChanged)
		api.OnPlayerLogin(batch3b.batch3bPortalLogin)
	},
}

// ---------------------------------------------------------------------------
// PineapplePlant (objects/PineapplePlant.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch3bPineappleBare   = 1413 // pineapple_plant_no_pineapples
	batch3bPineappleSound  = 2581
	batch3bPineappleRegrow = 100 // ticks; upstream's untimed regrowth
	batch3bPineapplePicked = "You pick a pineapple."
	batch3bInventoryFull   = "Your inventory is too full to hold any more."
)

// batch3bPineappleStages is full to one-left
// (pineapple_plant .. _one); the bare stage is index
// len(stages).
var batch3bPineappleStages = []int{1408, 1409, 1410, 1411, 1412}

type batch3bPlant struct {
	stage  int
	object plugins.GameObject
	base   plugins.GameObject
	cancel func()
}

func batch3bPlantKey(loc game.Location) string {
	return strconv.Itoa(loc.X) + "," + strconv.Itoa(loc.Y) + "," + strconv.Itoa(loc.Z)
}

func batch3bPrivateAreaOf(obj plugins.GameObject) *game.PrivateArea {
	if concrete, ok := obj.(*game.GameObject); ok && concrete != nil {
		return concrete.PrivateArea()
	}
	return nil
}

// batch3bPlacePlant swaps the plant on its tile to the
// given stage (bare at len(stages)).
func (s *batch3bState) batch3bPlacePlant(entry *batch3bPlant, stage int) {
	objects := s.objectManager()
	if objects != nil && entry.object != nil {
		objects.Deregister(entry.object, true)
	}
	entry.stage = stage
	id := batch3bPineappleBare
	if stage < len(batch3bPineappleStages) {
		id = batch3bPineappleStages[stage]
	}
	base := entry.base
	entry.object = game.NewGameObject(id, base.Location(), base.Type(), base.Face(), batch3bPrivateAreaOf(base))
	if objects != nil {
		objects.Register(entry.object, true)
	}
}

// batch3bRegrowPlant grows the plant back one stage
// every regrow ticks until full, then restores the
// cache's own plant. A bare plant comes back full at
// once (recorded); a part-picked one a stage at a time.
func (s *batch3bState) batch3bRegrowPlant(tile string, entry *batch3bPlant) {
	entry.cancel = s.batch3bSchedule(batch3bPineappleRegrow, func() {
		back := entry.stage - 1
		if entry.stage >= len(batch3bPineappleStages) {
			back = 0
		}
		if back <= 0 {
			if objects := s.objectManager(); objects != nil {
				if entry.object != nil {
					objects.Deregister(entry.object, true)
				}
				objects.Register(entry.base, true)
			}
			delete(s.plants, tile)
			return
		}
		s.batch3bPlacePlant(entry, back)
		s.batch3bRegrowPlant(tile, entry)
	})
}

// batch3bPickPineapple is Pick on a Pineapple Plant: a
// tick after arrival, sound, spam line, +1 pineapple and
// the plant one stage down. The bare plant (1413) has
// Pick in the cache but no recorded answer, so it falls
// through (stage lookup misses). A full pack gets
// Pickable's line, checked at click and again on
// arrival; someone else's pick landing first voids this
// one.
func (s *batch3bState) batch3bPickPineapple(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	stage := -1
	for i, id := range batch3bPineappleStages {
		if id == event.Object.ID() {
			stage = i
			break
		}
	}
	if stage < 0 {
		return false
	}
	player, object := event.Player, event.Object
	if player.Inventory() == nil || player.Inventory().GetFreeSlots() <= 0 {
		player.SendMessage(batch3bInventoryFull)
		return true
	}
	tile := batch3bPlantKey(object.Location())
	loc := object.Location()
	player.SetPositionToFace(&loc)
	s.batch3bSchedule(1, func() {
		entry := s.plants[tile]
		if entry == nil {
			entry = &batch3bPlant{stage: stage, object: object, base: object}
		}
		if entry.stage != stage || entry.object != object || !player.IsRegistered() {
			return
		}
		if player.Inventory() == nil || player.Inventory().GetFreeSlots() <= 0 {
			player.SendMessage(batch3bInventoryFull)
			return
		}
		game.SendSoundEffect(player, batch3bPineappleSound, 1, 0, 1)
		player.SendTypedMessage(batch3bSpamChatType, batch3bPineapplePicked, "")
		player.Inventory().Adds(batch3bPineappleID, 1)
		s.emitEvent("world:picked", map[string]any{
			"player": player, "itemId": batch3bPineappleID, "plant": "Pineapple Plant",
		})
		if _, tracked := s.plants[tile]; !tracked {
			s.plants[tile] = entry
		} else if entry.cancel != nil {
			entry.cancel()
		}
		s.batch3bPlacePlant(entry, stage+1)
		s.batch3bRegrowPlant(tile, entry)
	})
	return true
}

// PineapplePlantPlugin is objects/PineapplePlant
// (members upstream).
var PineapplePlantPlugin = plugins.Plugin{
	Name:        "PineapplePlant",
	Description: "Lets players pick Karamja's wild pineapple plants, a stage at a time, as captured; picked plants grow back a stage at a time.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3b.attach(api)
		api.OnObjectInteractionNamed("Pineapple Plant", map[string]plugins.ObjectInteractionHandler{
			"Pick": batch3b.batch3bPickPineapple,
		})
	},
}

// ---------------------------------------------------------------------------
// BirdBath (objects/BirdBath.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch3bBirdBathQuestion = "Drink from the bird bath?"
	batch3bBirdBathSound    = 2401
	batch3bBirdBathNoWater  = "There really isn't enough water in here to do that."
	batch3bHeadSad          = 610 // chatsad1, recorded for the poison outcome
	batch3bHeadCalm         = 589
)

// batch3bBirdBathOutcome is one of the transcript's four
// random outcomes, with the player's line.
type batch3bBirdBathOutcome struct {
	line    string
	head    int
	damage  int
	defence int
	poison  int // severity; 0 = none
}

var batch3bBirdBathOutcomes = []batch3bBirdBathOutcome{
	{line: "I don't know why I did that...", head: batch3bHeadCalm},
	{line: "Well I'm not really sure what I expected. I hope I didn't contract any horrible diseases...", head: batch3bHeadSad, damage: 1},
	{line: "Well that was disgusting! It had dirt, sticks and leaves in it! I do feel oddly invigorated though...", head: batch3bHeadCalm, defence: 2},
	{line: "Eugh! I don't feel too good...", head: batch3bHeadSad, poison: 2},
}

// BirdBathDrankEvent is the "bird-bath:drank" payload
// ({ player, outcome } upstream, outcome 1-4).
type BirdBathDrankEvent struct {
	Player  *game.Player
	Outcome int
}

func batch3bApplyBirdBathOutcome(player *game.Player, outcome batch3bBirdBathOutcome) {
	if outcome.damage > 0 {
		damage := 0
		mask := game.HitMaskBlue
		if batch3bHitpoints(player) > outcome.damage {
			damage = outcome.damage
			mask = game.HitMaskRed
		}
		if combat := player.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(damage, mask)})
		}
	}
	if outcome.defence > 0 && player.Skills() != nil {
		skills := player.Skills()
		capLevel := skills.MaxLevel(game.SkillDefence) + outcome.defence
		if current := skills.CurrentLevel(game.SkillDefence); current < capLevel {
			next := current + outcome.defence
			if next > capLevel {
				next = capLevel
			}
			skills.SetCurrentLevel(game.SkillDefence, next, true)
		}
	}
	if outcome.poison > 0 {
		game.PoisonEntity(&player.Mobile, outcome.poison, 1)
	}
}

// batch3bDrinkBirdBath plays the drink animation/sound,
// then two ticks later one random outcome with the
// player's line. A second drink in those ticks is no
// second drink; moving, dying or logging out voids it.
func (s *batch3bState) batch3bDrinkBirdBath(player *game.Player) {
	if s.drinking[player] {
		return
	}
	s.drinking[player] = true
	player.PerformAnimation(batch3bDrinkSeq, 0)
	game.SendSoundEffect(player, batch3bBirdBathSound, 1, 0, 1)
	from := player.Location()
	s.batch3bSchedule(2, func() {
		delete(s.drinking, player)
		if !player.IsRegistered() || batch3bHitpoints(player) <= 0 ||
			!player.Location().Equals(from) {
			return
		}
		index := int(s.batch3bRand() * float64(len(batch3bBirdBathOutcomes)))
		if index >= len(batch3bBirdBathOutcomes) {
			index = len(batch3bBirdBathOutcomes) - 1
		}
		if index < 0 {
			index = 0
		}
		outcome := batch3bBirdBathOutcomes[index]
		s.emitEvent("bird-bath:drank", &BirdBathDrankEvent{Player: player, Outcome: index + 1})
		batch3bApplyBirdBathOutcome(player, outcome)
		chain := game.NewDialogueChainBuilder()
		chain.Add(game.NewPlayerDialogue(0, outcome.line).
			WithExpression(game.DialogueExpression(outcome.head)))
		chain.Add(game.NewEndDialogue(1))
		batch3bStartChain(player, chain)
	})
}

type batch3bOptionAction func(option game.DialogueOption)

func (f batch3bOptionAction) ExecuteOption(option game.DialogueOption) { f(option) }

// batch3bAskBirdBath opens the Yes/No question. Option
// values are the resume path's one-based indices (1 =
// Yes), as upstream compares.
func (s *batch3bState) batch3bAskBirdBath(player *game.Player) {
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewOptionDialogue(0, batch3bOptionAction(func(option game.DialogueOption) {
		if dm := player.GetDialogueManager(); dm != nil {
			dm.Advance() // closes the menu, as upstream's interface removal
		}
		if option == 1 {
			s.batch3bDrinkBirdBath(player)
		}
	}), "Yes.", "No.").SetTitle(batch3bBirdBathQuestion))
	batch3bStartChain(player, chain)
}

// batch3bDrinkFromBirdBath asks the question two ticks
// after arrival, if the player has not moved.
func (s *batch3bState) batch3bDrinkFromBirdBath(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	from := player.Location()
	s.batch3bSchedule(2, func() {
		if player.IsRegistered() && player.Location().Equals(from) {
			s.batch3bAskBirdBath(player)
		}
	})
	return true
}

// batch3bVesselOnBirdBath refuses a bowl/jug/bucket/vial
// used on the bath.
func (s *batch3bState) batch3bVesselOnBirdBath(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	switch event.ItemID {
	case batch3bBowlID, batch3bJugID, batch3bBucketID, batch3bVialID:
		event.Player.SendMessage(batch3bBirdBathNoWater)
		return true
	}
	return false
}

// BirdBathPlugin is objects/BirdBath (members upstream).
var BirdBathPlugin = plugins.Plugin{
	Name:        "BirdBath",
	Description: "Lets players drink from Civitas illa Fortis' bird baths, with the transcript's four random outcomes.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3b.attach(api)
		api.OnObjectInteractionNamed("Bird bath", map[string]plugins.ObjectInteractionHandler{
			"Drink-from": batch3b.batch3bDrinkFromBirdBath,
		})
		for _, vessel := range []string{"Bowl", "Jug", "Bucket", "Vial"} {
			api.OnItemOnObjectNamed(vessel, "Bird bath", batch3b.batch3bVesselOnBirdBath, nil)
		}
	},
}
