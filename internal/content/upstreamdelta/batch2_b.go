// Package upstreamdelta ports upstream plugins that landed
// after the Go port's content census. This file (Worker B,
// Phase 140 batch 2) ports seven world/objects/areas
// entries, behaviour transcribed from tsps-main
// server/plugins (no verbatim imports; the warning table
// below is transcribed from world/data/warning-screens.json):
//
//   - world/WarningScreens (+ warningscreens/Screens,
//     Doomsayer, DeathPlateau, Shared): the 26 warning
//     screens behind "warning-screen:show" /
//     "warning-screen:is-on", counted per player
//     (0-5 counting, 6 shown-enough/on, 7 off), the
//     Lumbridge Doomsayer who toggles them back on, and
//     the Death Plateau notice area. No members flag
//     upstream.
//   - objects/AldarinCauldron (members): Drink-from on
//     Aldarin's cauldron only gets the player's line.
//   - objects/DairyBuffalo (members): Milk fills an empty
//     bucket, emits "dairy-buffalo:milked".
//   - areas/MuseumEntrance (no members flag upstream):
//     the Varrock Museum cleaning-area gate guard.
//   - objects/ZanarisMarket (members): the Gatekeeper's
//     one-diamond toll entering the Zanaris market.
//   - areas/FossilBoneMachine (members): enriched bones
//     fed to the strange machine for Prayer XP.
//   - areas/DarkmeyerWall (members): a long rope used on
//     each Darkmeyer wall attaches it for good, emits
//     "darkmeyer-wall:rope-attached".
//
// Seam census (Go, HEAD a52993e): none of the seven had Go
// handling, and no Go content emits "warning-screen:show"
// yet. Ids upstream resolves through CacheDefinitions
// gamevals were cache-read against the rev-242 cache and
// are transcribed as literals below (cauldron 55410,
// museum gate 24536, bone grinder 30945, Darkmeyer walls
// 39542/39541 with varbits 10449/10450, enriched bones
// 21547/21549/21551/21553, seqs chatneu1 588,
// milk_buffalo 11086, human_pickuptable 832,
// human_pickupfloor 827, machine active/inactive
// 7730/7731), so this file needs no cache wiring. Item /
// NPC / door ids are from the upstream generated
// identifier classes (cache-derived). The Museum guard
// and Gatekeeper transcript pages and variants exist in
// data/definitions/npc-dialogues.json, and the
// "quest:is-complete" answerer knows "the_dig_site".
//
// Deviations and named gaps:
//   - WarningScreens legacy migration: upstream login
//     carries the four legacy counts (Stronghold,
//     Observatory, Shantay Pass, Lost Tribe) into the new
//     attribute and zeroes the legacy keys, because
//     upstream content now emits "warning-screen:show".
//     The Go counterparts still read the legacy keys and
//     handle their own screens, so this port migrates the
//     maximum of the two and mirrors every later state
//     change back into the legacy keys instead of zeroing
//     them. Shantay Pass and the Stronghold (via its
//     dont-ask flag) therefore honour Doomsayer toggles;
//     the Observatory and Lost Tribe handlers always warn
//     and do not honour "off" until they are migrated to
//     emit "warning-screen:show". A legacy-side toggle
//     made mid-session reaches the Doomsayer list at the
//     next login. The legacy screens' click handlers are
//     registered before this package (pluginwiring import
//     order), so they claim their clicks first; this
//     file's click handler only answers screens it opened
//     (or unclaimed ones, as upstream).
//   - MuseumEntrance reads the members-world flag through
//     SetBatch2BMembersWorld (the shantaypass precedent:
//     no Api accessor exists). The coordinator must call
//     it with the world definition's flag before hub
//     Load; unset, the world reads as free-to-play.
//     Upstream's private-area check has no Go form
//     (private areas do not exist), so atDoor is the tile
//     check alone.
//   - ZanarisMarket: upstream charges the diamond only
//     when the "door:open" answer carries
//     crossingAccepted. Go's doors.DoorOpenEvent has no
//     such field; its Handled already means the door
//     opened (or was open), so the diamond is charged on
//     Handled. The sack restriction stays out, as
//     upstream (the transcript step is filtered).
//   - FossilBoneMachine: the machine's object animation
//     goes through the optional SendObjectAnimation
//     session extension, which no Go session implements
//     yet (the agility precedent); feeding, XP and the
//     batch loop are unaffected. Private-area identity
//     in the validity check has no Go form and is
//     dropped.
//   - DarkmeyerWall: attaching and the varbits land here;
//     the 63-Agility climbs live in upstream's
//     agility-shortcuts data, which the Go agility port
//     has not transcribed for these two walls yet.
//   - Warnings 7 and 26 (the Wilderness ditch) have no
//     cws screen upstream either; the Go WildernessDitch
//     port does not read the shared warning state yet, so
//     their Doomsayer rows flip state/varbit only. Other
//     warnings show only where content emits
//     "warning-screen:show" (Death Plateau is the one
//     in-plugin trigger); no Go content emits it yet.
//   - Emits kept fail-closed (no Go listener yet, as the
//     upstream league listeners are unported):
//     dairy-buffalo:milked and
//     darkmeyer-wall:rope-attached.
package upstreamdelta

import (
	"strconv"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Transcribed ids (upstream identifier classes and
// rev-242 cache gamevals, cache-read).
const (
	batch2bBucketID       = 1925 // BUCKET
	batch2bBucketOfMilkID = 1927 // BUCKET_OF_MILK
	batch2bDiamondID      = 1601 // DIAMOND

	batch2bMuseumGuardID = 1910 // MUSEUM_GUARD
	batch2bGatekeeperID  = 5840 // GATEKEEPER
	batch2bDoomsayerHead = 119  // the Doomsayer multi-npc chathead

	batch2bMagicDoor2ID = 12045 // MAGIC_DOOR_2 (closed, market side)
	batch2bMagicDoor3ID = 12046 // MAGIC_DOOR_3 (open)
	batch2bMagicDoor4ID = 12047 // MAGIC_DOOR_4 (closed)
	batch2bMagicDoor5ID = 12048 // MAGIC_DOOR_5 (open)

	batch2bCauldronID    = 55410 // loc cauldron_generic_drink
	batch2bMuseumGateID  = 24536 // loc vm_barrier_guard_gate
	batch2bBoneGrinderID = 30945 // loc fossil_lab_bone_grinder

	batch2bChatNeu1Seq       = 588   // seq chatneu1
	batch2bMilkBuffaloSeq    = 11086 // seq milk_buffalo
	batch2bPickupTableSeq    = 832   // seq human_pickuptable
	batch2bPickupFloorSeq    = 827   // seq human_pickupfloor
	batch2bMachineActiveSeq  = 7730  // seq fi_dkl_bone_machine_active
	batch2bMachineIdleSeq    = 7731  // seq fi_dkl_bone_machine_inactive
	batch2bSpamChatType      = 105   // protocol.ChatTypeSpam
	batch2bMainModalScript   = 2524  // toplevel_mainmodal_open
	batch2bDoomsayerListID   = 583   // cws_doomsayer
	batch2bDoomsayerIntroBit = 16791 // varbit doomsayer_intro
)

// batch2bSender is the session surface this file sends
// through (PacketSender upstream); a session without it
// drops the sends.
type batch2bSender interface {
	SendVarbit(id, value int)
	SendInterface(id int)
	SendInterfaceDisplayState(uid int, hide bool)
	SendInterfaceRemoval()
	SendString(text string, uid int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

func batch2bSenderOf(p *game.Player) batch2bSender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(batch2bSender)
	return s
}

// batch2bState is batch 2 worker B's shared state: the
// plugin Api surface the handlers call back through, the
// members-world flag, and the per-player pending state
// upstream keeps in WeakMaps/WeakSets.
type batch2bState struct {
	api    *plugins.Api
	emit   func(name string, payload any)
	prompt func(player *game.Player, title string, pairs ...any) bool
	tasks  func() *game.TaskManager

	scheduleDelay func(delay int, fn func()) // test seam; nil = task manager
	membersWorld  bool

	pendingWarnings map[*game.Player]*batch2bPendingWarning
	milking         map[*game.Player]*struct{}
	museumAdmitted  map[*game.Player]bool
	museumPending   map[*game.Player]batch2bPendingDoor
	zanarisPending  map[*game.Player]batch2bPendingDoor
}

// batch2bPendingDoor is a door awaiting a transcript
// answer; the definition rides along because Go's
// door:open reads the Open click type from it (upstream
// resolves the definition itself).
type batch2bPendingDoor struct {
	object     plugins.GameObject
	definition plugins.ObjectDefinition
}

func newBatch2bState() *batch2bState {
	return &batch2bState{
		pendingWarnings: map[*game.Player]*batch2bPendingWarning{},
		milking:         map[*game.Player]*struct{}{},
		museumAdmitted:  map[*game.Player]bool{},
		museumPending:   map[*game.Player]batch2bPendingDoor{},
		zanarisPending:  map[*game.Player]batch2bPendingDoor{},
	}
}

var batch2b = newBatch2bState()

func (s *batch2bState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.prompt = api.SendMultiChatboxPrompt
	s.tasks = api.GetTaskManager
}

func (s *batch2bState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetBatch2BMembersWorld installs the members-world flag
// MuseumEntrance reads (upstream
// WorldDefinition.isMembersWorld()). The coordinator must
// call it before hub Load; the default is a free-to-play
// world (the shantaypass precedent).
func SetBatch2BMembersWorld(members bool) {
	batch2b.membersWorld = members
}

// batch2bSchedule runs fn after delay ticks (upstream
// CountdownTask / Task(delay)); without a task manager
// the action never runs.
func (s *batch2bState) batch2bSchedule(delay int, fn func()) {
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

// batch2bAttrInt reads a numeric attribute (int in
// session, float64 after a JSON save round-trip).
func batch2bAttrInt(p *game.Player, key string) int {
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

// batch2bStartChain starts a dialogue chain, nil-safe.
func batch2bStartChain(p *game.Player, chain *game.DialogueChainBuilder) {
	if p == nil || chain == nil {
		return
	}
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(chain)
	}
}

// batch2bStartTranscript plays one transcript variant
// (QuestRuntime.startTranscript): the npc-dialogue:start
// request the quests runtime builds, with the NPC's
// definition name supplied by the caller.
func (s *batch2bState) batch2bStartTranscript(p *game.Player, npcID int, defName, page, variant string, selectFn func([]definition.DialogueStep) []definition.DialogueStep) {
	s.emitEvent("npc-dialogue:start", &game.StartNamedRequest{
		Player:          p,
		NPCID:           npcID,
		HasNPCID:        true,
		DefinitionName:  defName,
		DefinitionID:    npcID,
		Variant:         variant,
		VariantPage:     page,
		HasVariant:      true,
		VariantIsObject: true,
		Select:          selectFn,
		Exact:           true,
	})
}

func init() {
	plugins.Register(WarningScreensPlugin)
	plugins.Register(AldarinCauldronPlugin)
	plugins.Register(DairyBuffaloPlugin)
	plugins.Register(MuseumEntrancePlugin)
	plugins.Register(ZanarisMarketPlugin)
	plugins.Register(FossilBoneMachinePlugin)
	plugins.Register(DarkmeyerWallPlugin)
}

// ---------------------------------------------------------------------------
// WarningScreens (world/WarningScreens.plugin.js +
// world/warningscreens/{Shared,Screens,Doomsayer,
// DeathPlateau}.WarningScreens.js, data transcribed from
// world/data/warning-screens.json)
// ---------------------------------------------------------------------------

const (
	batch2bWarningShownEnough = 6 // shown often enough: toggle offered, on
	batch2bWarningOff         = 7 // toggled off: no longer opens

	batch2bWarningClose = 12 // cws_close
	batch2bWarningYes   = 17 // warn1
	batch2bWarningNo    = 18 // warn2

	batch2bQuestionToggle      = 20
	batch2bQuestionToggleLayer = 21
	batch2bNoticeToggle        = 18
	batch2bNoticeToggleLayer   = 19

	batch2bStrongholdWarning  = 4
	batch2bShantayWarning     = 10
	batch2bDeathPlateauWarn   = 24
	batch2bLegacyStrongholdOf = "sos.dont-ask-descent"
	batch2bDoomsayerIntroAttr = "doomsayer:intro-heard"
)

// batch2bWarning is one warning screen: its interface and
// varbit are cws_warning_<n> in the cache; -1 is upstream's
// null (7 and 26 use wilderness_warningscreen instead;
// 21 and 22 cannot be toggled). Notices only inform.
type batch2bWarning struct {
	warning      int
	name         string
	interfaceID  int
	varbit       int
	doomsayerRow int
	notice       bool
}

var batch2bWarnings = []batch2bWarning{
	{1, "Dagannoth Kings' Ladder", 574, 3851, 42, false},
	{2, "Contact Dungeon Ladder", 562, 3852, 48, false},
	{3, "Falador Mole Lair", 568, 3853, 45, false},
	{4, "Stronghold of Security Ladders", 579, 3854, 44, false},
	{5, "Player-Owned Houses", 563, 3855, 47, false},
	{6, "Dropped Items in Random Events", 566, 3856, 46, false},
	{7, "Wilderness Ditch", -1, 3857, 59, false},
	{8, "Trollheim Wilderness Entrance", 576, 3858, 58, false},
	{9, "Observatory Stairs", 560, 3859, 54, false},
	{10, "Shantay Pass", 565, 3860, 55, false},
	{11, "Icy Path Area", 327, 3861, 49, true},
	{12, "Watchtower Shaman Cave", 573, 3862, 57, false},
	{13, "Lumbridge Swamp Cave Rope", 572, 3863, 43, false},
	{14, "H.A.M. Tunnel from Mill", 567, 3864, 50, false},
	{15, "Fairy Ring to Dorgesh-Kaan", 578, 3865, 51, false},
	{16, "Lumbridge Cellar", 569, 3866, 52, false},
	{17, "Elid Genie Cave", 570, 3867, 56, false},
	{18, "Dorgesh-Kaan Tunnel to Kalphites", 577, 3868, 61, false},
	{19, "Dorgesh-Kaan City Exit", 571, 3869, 60, false},
	{20, "Mort Myre", 580, 3870, 53, false},
	{21, "Kalphite Queen rope", 561, -1, -1, false},
	{22, "King Black Dragon lever", 575, -1, -1, false},
	{23, "Ranging Guild Tower", 564, 3871, 62, false},
	{24, "Death Plateau", 581, 3872, 63, true},
	{25, "God Wars Wilderness Agility Route", 319, 3964, 64, false},
	{26, "Wilderness Ditch High Risk World", -1, 14802, 65, false},
}

// batch2bLegacyWarningAttrs is where each warning used to
// be saved before they shared this (Shared LEGACY_ATTRIBUTES).
var batch2bLegacyWarningAttrs = map[int]string{
	4:  "sos.descent-warnings",
	9:  "observatory-quest:dungeon-warnings",
	10: "shantay-pass:warnings",
	16: "lost-tribe:dark-warnings",
}

const (
	batch2bToggledOnMessage       = "You have toggled this warning screen on. You will see this interface again."
	batch2bToggledOffMessage      = "You have toggled this warning screen off. You will no longer see this warning screen."
	batch2bScreenToggledOffMsg    = "You have toggled this warning screen off. You will not see this warning screen unless you speak to the Doomsayer in Lumbridge to turn it on again."
	batch2bScreenToggledOnMsg     = "You have toggled this warning screen interface on. You will continue to see this warning screen until you turn it off."
	batch2bCannotToggleMessage    = "You cannot toggle this warning screen on or off. You need to go to the area it is linked to enough times to have the option to do so."
	batch2bWarningStateAttrPrefix = "warning-screens:warning-"
)

func batch2bWarningByNumber(warning int) *batch2bWarning {
	for i := range batch2bWarnings {
		if batch2bWarnings[i].warning == warning {
			return &batch2bWarnings[i]
		}
	}
	return nil
}

func batch2bWarningByInterface(interfaceID int) *batch2bWarning {
	for i := range batch2bWarnings {
		if batch2bWarnings[i].interfaceID >= 0 && batch2bWarnings[i].interfaceID == interfaceID {
			return &batch2bWarnings[i]
		}
	}
	return nil
}

func batch2bWarningByDoomsayerRow(child int) *batch2bWarning {
	for i := range batch2bWarnings {
		if batch2bWarnings[i].doomsayerRow >= 0 && batch2bWarnings[i].doomsayerRow == child {
			return &batch2bWarnings[i]
		}
	}
	return nil
}

func batch2bWarningStateAttr(warning int) string {
	return batch2bWarningStateAttrPrefix + strconv.Itoa(warning)
}

// batch2bWarningState is the warning's saved state, clamped
// to 0..7 as upstream state().
func batch2bWarningState(p *game.Player, warning int) int {
	value := batch2bAttrInt(p, batch2bWarningStateAttr(warning))
	if value < 0 {
		return 0
	}
	if value > batch2bWarningOff {
		return batch2bWarningOff
	}
	return value
}

// batch2bMirrorLegacyWarning keeps the legacy attribute in
// step with the shared state (see the file header: the Go
// legacy handlers still read it). The Stronghold kept its
// off apart as a boolean and counted to 15, so its count
// mirrors capped at shown-enough and off mirrors the flag.
func batch2bMirrorLegacyWarning(p *game.Player, warning, value int) {
	key, ok := batch2bLegacyWarningAttrs[warning]
	if !ok {
		return
	}
	if warning == batch2bStrongholdWarning {
		count := value
		if count > batch2bWarningShownEnough {
			count = batch2bWarningShownEnough
		}
		// Never lower a legacy count the Stronghold handler
		// raised past shown-enough (it counts to 15).
		if existing := batch2bAttrInt(p, key); existing > count {
			count = existing
		}
		p.SetAttribute(key, count)
		p.SetAttribute(batch2bLegacyStrongholdOf, value >= batch2bWarningOff)
		return
	}
	p.SetAttribute(key, value)
}

// batch2bSetWarningState saves the warning's state and
// tells the client, whose screens and Doomsayer list draw
// from it (Shared setState).
func batch2bSetWarningState(p *game.Player, warning, value int) {
	if p == nil {
		return
	}
	p.SetAttribute(batch2bWarningStateAttr(warning), value)
	batch2bMirrorLegacyWarning(p, warning, value)
	if entry := batch2bWarningByNumber(warning); entry != nil && entry.varbit >= 0 {
		game.SendVarbit(p, entry.varbit, value)
	}
}

// WarningScreenShowEvent is the "warning-screen:show"
// payload ({ player, warning, proceed, stayOut, texts }
// upstream): a warning toggled off runs Proceed at once,
// otherwise the screen opens and Yes runs Proceed while
// No/Close/closing runs StayOut. Notices open and run
// Proceed. Texts rewrites screen lines by child id once
// open. Handled reports this plugin answered; unhandled
// (plugin off) content carries on as if warned.
type WarningScreenShowEvent struct {
	Player  *game.Player
	Warning int
	Proceed func()
	StayOut func()
	Texts   map[int]string
	Handled bool
}

// WarningScreenIsOnEvent is the "warning-screen:is-on"
// payload ({ player, warning, on } upstream).
type WarningScreenIsOnEvent struct {
	Player  *game.Player
	Warning int
	On      bool
}

type batch2bPendingWarning struct {
	entry   *batch2bWarning
	proceed func()
	stayOut func()
}

func batch2bWarningToggleChild(entry *batch2bWarning) int {
	if entry.notice {
		return batch2bNoticeToggle
	}
	return batch2bQuestionToggle
}

func batch2bWarningToggleLayer(entry *batch2bWarning) int {
	if entry.notice {
		return batch2bNoticeToggleLayer
	}
	return batch2bQuestionToggleLayer
}

// batch2bOpenWarning opens the warning's screen, counting
// the showing, then any text the entrance rewrites
// (Screens open).
func (s *batch2bState) batch2bOpenWarning(p *game.Player, entry *batch2bWarning, texts map[int]string) {
	shown := batch2bWarningState(p, entry.warning)
	sender := batch2bSenderOf(p)
	if entry.varbit >= 0 && shown >= batch2bWarningShownEnough {
		if sender != nil {
			sender.SendInterfaceDisplayState((entry.interfaceID<<16)|batch2bWarningToggleLayer(entry), false)
		}
	} else if entry.varbit >= 0 {
		batch2bSetWarningState(p, entry.warning, shown+1)
	}
	if sender == nil {
		return
	}
	sender.SendClientScript(batch2bMainModalScript, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	sender.SendInterface(entry.interfaceID)
	for child, text := range texts {
		sender.SendString(text, (entry.interfaceID<<16)|child)
	}
}

// batch2bShowWarning answers "warning-screen:show" for the
// struct payload and the upstream map shape.
func (s *batch2bState) batch2bShowWarning(payload any) {
	var player *game.Player
	var warning int
	var proceed, stayOut func()
	var texts map[int]string
	var markHandled func()
	switch e := payload.(type) {
	case *WarningScreenShowEvent:
		if e == nil {
			return
		}
		player, warning, proceed, stayOut, texts = e.Player, e.Warning, e.Proceed, e.StayOut, e.Texts
		markHandled = func() { e.Handled = true }
	case map[string]any:
		player, _ = e["player"].(*game.Player)
		warning = batch2bMapInt(e["warning"])
		proceed, _ = e["proceed"].(func())
		stayOut, _ = e["stayOut"].(func())
		texts = batch2bMapTexts(e["texts"])
		markHandled = func() { e["handled"] = true }
	default:
		return
	}
	entry := batch2bWarningByNumber(warning)
	if player == nil || entry == nil || entry.interfaceID < 0 {
		return
	}
	markHandled()
	if proceed == nil {
		proceed = func() {}
	}
	if stayOut == nil {
		stayOut = func() {}
	}
	if batch2bWarningState(player, entry.warning) >= batch2bWarningOff {
		proceed()
		return
	}
	s.batch2bOpenWarning(player, entry, texts)
	if entry.notice {
		proceed()
		return
	}
	s.pendingWarnings[player] = &batch2bPendingWarning{entry: entry, proceed: proceed, stayOut: stayOut}
}

// batch2bWarningIsOn answers "warning-screen:is-on".
func (s *batch2bState) batch2bWarningIsOn(payload any) {
	switch e := payload.(type) {
	case *WarningScreenIsOnEvent:
		if e == nil || e.Player == nil {
			return
		}
		if entry := batch2bWarningByNumber(e.Warning); entry != nil {
			e.On = batch2bWarningState(e.Player, entry.warning) < batch2bWarningOff
		}
	case map[string]any:
		player, _ := e["player"].(*game.Player)
		entry := batch2bWarningByNumber(batch2bMapInt(e["warning"]))
		if player == nil || entry == nil {
			return
		}
		e["on"] = batch2bWarningState(player, entry.warning) < batch2bWarningOff
	}
}

func batch2bMapInt(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func batch2bMapTexts(value any) map[int]string {
	switch texts := value.(type) {
	case map[int]string:
		return texts
	case map[string]any:
		out := make(map[int]string, len(texts))
		for child, text := range texts {
			if s, ok := text.(string); ok {
				n := 0
				for _, r := range child {
					if r < '0' || r > '9' {
						n = -1
						break
					}
					n = n*10 + int(r-'0')
				}
				if n >= 0 {
					out[n] = s
				}
			}
		}
		return out
	}
	return nil
}

// batch2bToggleWarningFromScreen is the screen's own
// checkbox: off (7) and back on (6), once shown often
// enough (Screens toggle).
func batch2bToggleWarningFromScreen(p *game.Player, entry *batch2bWarning) {
	shown := batch2bWarningState(p, entry.warning)
	if entry.varbit < 0 || shown < batch2bWarningShownEnough {
		return
	}
	off := shown != batch2bWarningOff
	if off {
		batch2bSetWarningState(p, entry.warning, batch2bWarningOff)
		p.SendMessage(batch2bScreenToggledOffMsg)
	} else {
		batch2bSetWarningState(p, entry.warning, batch2bWarningShownEnough)
		p.SendMessage(batch2bScreenToggledOnMsg)
	}
}

// batch2bWarningClick answers clicks on a warning screen
// (Screens click).
func (s *batch2bState) batch2bWarningClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	group := event.ButtonID >> 16
	if event.HasGroupID {
		group = event.GroupID
	}
	entry := batch2bWarningByInterface(group)
	if entry == nil {
		return
	}
	child := event.ButtonID & 0xffff
	if event.HasChildID {
		child = event.ChildID
	}
	player := event.Player
	if child == batch2bWarningToggleChild(entry) {
		event.Handled = true
		batch2bToggleWarningFromScreen(player, entry)
		return
	}
	answer := -1
	if !entry.notice && (child == batch2bWarningYes || child == batch2bWarningNo) {
		answer = child
	} else if child == batch2bWarningClose {
		answer = batch2bWarningClose
	}
	if answer < 0 {
		return
	}
	event.Handled = true
	open := s.pendingWarnings[player]
	delete(s.pendingWarnings, player)
	if sender := batch2bSenderOf(player); sender != nil {
		sender.SendInterfaceRemoval()
	}
	if open == nil || open.entry != entry {
		return
	}
	if answer == batch2bWarningYes {
		open.proceed()
	} else {
		open.stayOut()
	}
}

// batch2bWarningClosed answers "interface:closed": closing
// the screen any other way runs stayOut (Screens closed).
func (s *batch2bState) batch2bWarningClosed(payload any) {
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
	open := s.pendingWarnings[player]
	if open == nil || open.entry.interfaceID != interfaceID {
		return
	}
	delete(s.pendingWarnings, player)
	open.stayOut()
}

// batch2bLegacyWarningState is a count saved where the
// warning used to keep it, as a state of this one: only
// Shantay Pass kept live's 7 for off; the Stronghold
// counted to 15 and kept its off apart (Screens
// legacyState).
func batch2bLegacyWarningState(p *game.Player, warning int) int {
	if warning == batch2bStrongholdWarning && p.GetAttribute(batch2bLegacyStrongholdOf) == true {
		return batch2bWarningOff
	}
	key, ok := batch2bLegacyWarningAttrs[warning]
	if !ok {
		return 0
	}
	saved := batch2bAttrInt(p, key)
	if saved < 0 {
		return 0
	}
	capValue := batch2bWarningShownEnough
	if warning == batch2bShantayWarning {
		capValue = batch2bWarningOff
	}
	if saved > capValue {
		return capValue
	}
	return saved
}

// batch2bWarningLogin carries any old count over once,
// then gives the client every warning's state (Screens
// login), and syncs the Doomsayer intro varbit
// (Doomsayer syncIntro). Deviation from upstream: the
// legacy keys are mirrored, not zeroed (file header).
func (s *batch2bState) batch2bWarningLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	for i := range batch2bWarnings {
		entry := &batch2bWarnings[i]
		value := batch2bWarningState(player, entry.warning)
		if legacy := batch2bLegacyWarningState(player, entry.warning); legacy > value {
			value = legacy
			player.SetAttribute(batch2bWarningStateAttr(entry.warning), value)
		}
		batch2bMirrorLegacyWarning(player, entry.warning, value)
		if value > 0 && entry.varbit >= 0 {
			game.SendVarbit(player, entry.varbit, value)
		}
	}
	if player.GetAttribute(batch2bDoomsayerIntroAttr) == true {
		game.SendVarbit(player, batch2bDoomsayerIntroBit, 1)
	}
}

// --- The Doomsayer (warningscreens/Doomsayer) ---

const (
	batch2bDoomsayerSpeaker = "Doomsayer"
	batch2bRidOfSigns       = "I'd like to get rid of some of your warning signs."
	batch2bThanksLine       = "Thanks, I'll remember that if I see any warning signs."
	batch2bBeOffLine        = "I'd better be off."
)

// Chathead animations as captured upstream.
const (
	batch2bAnimDoom    = 596
	batch2bAnimTalk    = 589
	batch2bAnimExplain = 590
	batch2bAnimSad     = 575
	batch2bAnimNeutral = 588
	batch2bAnimHappy   = 567
)

func batch2bDoomsayerLine(index int, text string, anim int) *game.NpcDialogue {
	return game.NewNpcDialogue(index, batch2bDoomsayerHead, text).
		WithSpeakerName(batch2bDoomsayerSpeaker).
		WithExpression(game.DialogueExpression(anim))
}

func batch2bPlayerLine(index int, text string, anim int) *game.PlayerDialogue {
	return game.NewPlayerDialogue(index, text).
		WithExpression(game.DialogueExpression(anim))
}

func batch2bThen(index int, execute func()) *game.ActionDialogue {
	return game.NewActionDialogue(index, game.DialogueActionFunc(execute))
}

func (s *batch2bState) batch2bOpenDoomsayerList(p *game.Player) {
	sender := batch2bSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendClientScript(batch2bMainModalScript, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	sender.SendInterface(batch2bDoomsayerListID)
}

func (s *batch2bState) batch2bGetRidOfSigns(p *game.Player) {
	chain := game.NewDialogueChainBuilder()
	chain.Add(batch2bPlayerLine(0, batch2bRidOfSigns, batch2bAnimNeutral))
	chain.Add(batch2bDoomsayerLine(1, "Oh... Very well.", batch2bAnimSad))
	chain.Add(batch2bThen(2, func() { s.batch2bOpenDoomsayerList(p) }))
	batch2bStartChain(p, chain)
}

func batch2bDoomsayerThanks(p *game.Player) {
	chain := game.NewDialogueChainBuilder()
	chain.Add(batch2bPlayerLine(0, batch2bThanksLine, batch2bAnimNeutral))
	chain.Add(batch2bDoomsayerLine(1, "You're welcome!", batch2bAnimHappy))
	chain.Add(game.NewEndDialogue(2))
	batch2bStartChain(p, chain)
}

func batch2bDoomsayerBeOff(p *game.Player) {
	chain := game.NewDialogueChainBuilder()
	chain.Add(batch2bPlayerLine(0, batch2bBeOffLine, batch2bAnimHappy))
	chain.Add(game.NewEndDialogue(1))
	batch2bStartChain(p, chain)
}

func (s *batch2bState) batch2bDoomsayerChoose(p *game.Player, second string, onSecond func(*game.Player)) {
	if s.prompt != nil {
		s.prompt(p, "Select an option",
			batch2bRidOfSigns, plugins.PromptCallback(func(*game.Player, int, string) {
				s.batch2bGetRidOfSigns(p)
			}),
			second, plugins.PromptCallback(func(*game.Player, int, string) {
				onSecond(p)
			}))
	}
}

func (s *batch2bState) batch2bDoomsayerTalkTo(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	chain := game.NewDialogueChainBuilder()
	if player.GetAttribute(batch2bDoomsayerIntroAttr) == true {
		chain.Add(batch2bDoomsayerLine(0, "Dooooom!", batch2bAnimDoom))
		chain.Add(batch2bThen(1, func() {
			s.batch2bDoomsayerChoose(player, batch2bBeOffLine, batch2bDoomsayerBeOff)
		}))
	} else {
		chain.Add(batch2bDoomsayerLine(0, "Dooooom!", batch2bAnimDoom))
		chain.Add(batch2bPlayerLine(1, "Where?", batch2bAnimDoom))
		chain.Add(batch2bDoomsayerLine(2, "All around us! I can feel it in the air, hear it on the wind, smell it... also in the air!", batch2bAnimTalk))
		chain.Add(batch2bPlayerLine(3, "Is there anything we can do about this doom?", batch2bAnimDoom))
		chain.Add(batch2bDoomsayerLine(4, "There is nothing you need to do my friend, for I am the Doomsayer! I roam the world sensing danger.", batch2bAnimTalk))
		chain.Add(batch2bThen(5, func() {
			player.SetAttribute(batch2bDoomsayerIntroAttr, true)
			game.SendVarbit(player, batch2bDoomsayerIntroBit, 1)
			next := game.NewDialogueChainBuilder()
			next.Add(batch2bDoomsayerLine(0, "If I find a dangerous area, then I put up warning signs that will tell you what is so dangerous about that area.", batch2bAnimExplain))
			next.Add(batch2bThen(1, func() {
				s.batch2bDoomsayerChoose(player, batch2bThanksLine, batch2bDoomsayerThanks)
			}))
			batch2bStartChain(player, next)
		}))
	}
	batch2bStartChain(player, chain)
	return true
}

func (s *batch2bState) batch2bDoomsayerToggleWarnings(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.batch2bOpenDoomsayerList(event.Player)
	return true
}

// batch2bDoomsayerListClick is a row's Toggle in the list
// (583:42-65): flips between on (6) and off (7); a warning
// not yet shown often enough cannot be toggled.
func (s *batch2bState) batch2bDoomsayerListClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	group := event.ButtonID >> 16
	if event.HasGroupID {
		group = event.GroupID
	}
	if group != batch2bDoomsayerListID {
		return
	}
	child := event.ButtonID & 0xffff
	if event.HasChildID {
		child = event.ChildID
	}
	entry := batch2bWarningByDoomsayerRow(child)
	if entry == nil {
		return
	}
	event.Handled = true
	player := event.Player
	shown := batch2bWarningState(player, entry.warning)
	if shown < batch2bWarningShownEnough {
		player.SendMessage(batch2bCannotToggleMessage)
		return
	}
	turningOn := shown == batch2bWarningOff
	if turningOn {
		batch2bSetWarningState(player, entry.warning, batch2bWarningShownEnough)
		player.SendMessage(batch2bToggledOnMessage)
	} else {
		batch2bSetWarningState(player, entry.warning, batch2bWarningOff)
		player.SendMessage(batch2bToggledOffMessage)
	}
}

// --- Death Plateau notice (warningscreens/DeathPlateau) ---

// batch2bDeathPlateauArea is the trail map zone north of
// Burthorpe, 2832-2839 x 3592-3599: the notice opens a
// tick after the first step in, if still inside.
func (s *batch2bState) batch2bDeathPlateauArea() *game.Area {
	area := game.NewArea("DeathPlateauWarningArea",
		[]game.Boundary{game.NewBoundary(2832, 2839, 3592, 3599, 0)})
	area.PostEnterHook = func(actor game.AreaActor) {
		if actor == nil || !actor.IsPlayer() {
			return
		}
		player := actor.AsPlayer()
		if player == nil {
			return
		}
		s.batch2bSchedule(1, func() {
			// Walked straight back out, or logged out,
			// meanwhile: nothing to warn about.
			if !player.IsRegistered() || player.Area() != area {
				return
			}
			s.emitEvent("warning-screen:show", &WarningScreenShowEvent{
				Player: player, Warning: batch2bDeathPlateauWarn,
			})
		})
	}
	return area
}

// WarningScreensPlugin is world/WarningScreens (no members
// flag upstream).
var WarningScreensPlugin = plugins.Plugin{
	Name:        "WarningScreens",
	Description: "Warning screens before dangerous areas, counted per player and toggled off after enough showings, and the Lumbridge Doomsayer who turns them back on.",
	Register: func(api *plugins.Api) {
		batch2b.attach(api)
		for i := range batch2bWarnings {
			api.PersistAttribute(batch2bWarningStateAttr(batch2bWarnings[i].warning), 0)
		}
		for _, key := range batch2bLegacyWarningAttrs {
			api.PersistAttribute(key, 0)
		}
		api.PersistAttribute(batch2bLegacyStrongholdOf, false)
		api.PersistAttribute(batch2bDoomsayerIntroAttr, false)
		api.OnCustomEvent("warning-screen:show", batch2b.batch2bShowWarning)
		api.OnCustomEvent("warning-screen:is-on", batch2b.batch2bWarningIsOn)
		api.OnInterfaceActionClick(batch2b.batch2bWarningClick)
		api.OnInterfaceActionClick(batch2b.batch2bDoomsayerListClick)
		api.OnCustomEvent("interface:closed", batch2b.batch2bWarningClosed)
		api.OnPlayerLogin(batch2b.batch2bWarningLogin)
		api.OnNpcInteraction(batch2bDoomsayerSpeaker, map[string]plugins.NpcInteractionHandler{
			"Talk-to":         batch2b.batch2bDoomsayerTalkTo,
			"Toggle-warnings": batch2b.batch2bDoomsayerToggleWarnings,
		})
		api.RegisterArea(batch2b.batch2bDeathPlateauArea())
	},
}

// ---------------------------------------------------------------------------
// AldarinCauldron (objects/AldarinCauldron.plugin.js)
// ---------------------------------------------------------------------------

const batch2bCauldronLine = "As nice as that looks, I think I'll give it a miss for now."

// batch2bCauldronDrinkFrom answers Drink-from on Aldarin's
// cauldron (loc cauldron_generic_drink) only, so Witch's
// Potion's cauldron (same name and option) stays the
// quest's. The line comes a tick after arrival, if the
// player has not moved; nothing is drunk or changed.
func (s *batch2bState) batch2bCauldronDrinkFrom(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != batch2bCauldronID {
		return false
	}
	player := event.Player
	if event.Object != nil {
		loc := event.Object.Location()
		player.SetPositionToFace(&loc)
	}
	from := player.Location()
	s.batch2bSchedule(1, func() {
		if !player.IsRegistered() || !player.Location().Equals(from) {
			return
		}
		chain := game.NewDialogueChainBuilder()
		chain.Add(game.NewPlayerDialogue(0, batch2bCauldronLine).
			WithExpression(game.DialogueExpression(batch2bChatNeu1Seq)))
		chain.Add(game.NewEndDialogue(1))
		batch2bStartChain(player, chain)
	})
	return true
}

// AldarinCauldronPlugin is objects/AldarinCauldron
// (members upstream).
var AldarinCauldronPlugin = plugins.Plugin{
	Name:        "AldarinCauldron",
	Description: "Answers Drink-from on the Aldarin cauldron with the player's recorded line.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2b.attach(api)
		api.OnObjectInteractionNamed("Cauldron", map[string]plugins.ObjectInteractionHandler{
			"Drink-from": batch2b.batch2bCauldronDrinkFrom,
		})
	},
}

// ---------------------------------------------------------------------------
// DairyBuffalo (objects/DairyBuffalo.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch2bMilkTicks    = 2
	batch2bMilkSound    = 372
	batch2bMilkedLine   = "You milk the buffalo."
	batch2bNoBucketLine = "You'll need an empty bucket to collect the milk."
	// The loc's name as upstream registers it (coloured).
	batch2bBuffaloName = "<col=ffff00>Dairy Buffalo</col>"
)

// DairyBuffaloMilkedEvent is the "dairy-buffalo:milked"
// payload ({ player } upstream).
type DairyBuffaloMilkedEvent struct {
	Player *game.Player
}

// batch2bMilkBuffalo is Milk on Varlamore's Dairy Buffalo:
// two ticks after arrival, on one tick, the animation and
// sound play, the spam line shows and the empty bucket
// becomes a bucket of milk. With no empty bucket, the
// dairy cow's captured line.
func (s *batch2bState) batch2bMilkBuffalo(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Player.Inventory() == nil {
		return false
	}
	player := event.Player
	if !player.Inventory().Contains(batch2bBucketID) {
		player.SendMessage(batch2bNoBucketLine)
		return true
	}
	token := &struct{}{}
	s.milking[player] = token
	from := player.Location()
	s.batch2bSchedule(batch2bMilkTicks, func() {
		if s.milking[player] != token {
			return
		}
		delete(s.milking, player)
		inventory := player.Inventory()
		if !player.IsRegistered() || !player.Location().Equals(from) ||
			inventory == nil || !inventory.Contains(batch2bBucketID) {
			return
		}
		inventory.Delete(batch2bBucketID, 1)
		inventory.Adds(batch2bBucketOfMilkID, 1)
		player.PerformAnimation(batch2bMilkBuffaloSeq, 0)
		game.SendSoundEffect(player, batch2bMilkSound, 1, 0, 1)
		player.SendTypedMessage(batch2bSpamChatType, batch2bMilkedLine, "")
		s.emitEvent("dairy-buffalo:milked", &DairyBuffaloMilkedEvent{Player: player})
	})
	return true
}

// DairyBuffaloPlugin is objects/DairyBuffalo (members
// upstream).
var DairyBuffaloPlugin = plugins.Plugin{
	Name:        "DairyBuffalo",
	Description: "Lets players milk Varlamore's Dairy Buffalo into an empty bucket, as captured.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2b.attach(api)
		api.OnObjectInteractionNamed(batch2bBuffaloName, map[string]plugins.ObjectInteractionHandler{
			"Milk": batch2b.batch2bMilkBuffalo,
		})
	},
}

// ---------------------------------------------------------------------------
// MuseumEntrance (areas/MuseumEntrance.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch2bMuseumEnterStep = "AFy65N"
	batch2bMuseumGuardPage = "Museum guard"
	batch2bMuseumGateX     = 3261
	batch2bMuseumInsideY   = 3446
	batch2bMuseumOutsideY  = 3447
)

// batch2bDigSiteComplete asks "quest:is-complete" for The
// Dig Site (fail-closed: no answerer, not complete).
func (s *batch2bState) batch2bDigSiteComplete(p *game.Player) bool {
	request := &game.QuestStateRequest{Player: p, Key: "the_dig_site"}
	s.emitEvent("quest:is-complete", request)
	return request.Complete
}

func batch2bAtMuseumDoor(p *game.Player, y int) bool {
	at := p.Location()
	return at.X == batch2bMuseumGateX && at.Y == y && at.Z == 0
}

func (s *batch2bState) batch2bPlayMuseumGuard(p *game.Player, variant string) {
	s.batch2bStartTranscript(p, batch2bMuseumGuardID,
		batch2bMuseumGuardPage, batch2bMuseumGuardPage, variant, nil)
}

// batch2bMuseumEnter opens the gate through "door:open";
// only a completed crossing suppresses the first-admission
// prompt for this login (checked two ticks later, inside).
func (s *batch2bState) batch2bMuseumEnter(p *game.Player, door batch2bPendingDoor) {
	request := &doors.DoorOpenEvent{Player: p, Object: door.object, Definition: door.definition}
	s.emitEvent("door:open", request)
	if !request.Handled {
		return
	}
	s.batch2bSchedule(2, func() {
		if p.IsRegistered() && batch2bAtMuseumDoor(p, batch2bMuseumInsideY) {
			s.museumAdmitted[p] = true
		}
	})
}

// batch2bMuseumUseGate answers "door:toggle" for the
// cleaning-area gate (loc vm_barrier_guard_gate at
// 3261,3446/3447): leaving is free; entering is guarded
// by world type, The Dig Site, and the per-login
// first-admission prompt.
func (s *batch2bState) batch2bMuseumUseGate(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled ||
		event.ObjectID != batch2bMuseumGateID || event.Object == nil {
		return
	}
	at := event.Object.Location()
	if at.X != batch2bMuseumGateX ||
		(at.Y != batch2bMuseumInsideY && at.Y != batch2bMuseumOutsideY) || at.Z != 0 {
		return
	}
	player := event.Player
	delete(s.museumPending, player)
	if batch2bAtMuseumDoor(player, batch2bMuseumInsideY) {
		return // Leaving the cleaning area is free.
	}
	event.Handled = true
	if !batch2bAtMuseumDoor(player, batch2bMuseumOutsideY) {
		return
	}
	if !s.membersWorld {
		s.batch2bPlayMuseumGuard(player, "standard-free-to-play-dialogue")
		return
	}
	if !s.batch2bDigSiteComplete(player) {
		s.batch2bPlayMuseumGuard(player, "museum-gate-dialogue-before-completing-the-dig-site")
		return
	}
	if s.museumAdmitted[player] {
		s.batch2bMuseumEnter(player, batch2bPendingDoor{event.Object, event.Definition})
		return
	}
	s.museumPending[player] = batch2bPendingDoor{event.Object, event.Definition}
	s.batch2bPlayMuseumGuard(player, "museum-gate-first-dialogue-after-login-with-the-dig-site-completed")
}

// batch2bMuseumAccept answers the transcript's enter step:
// the gate opens if the player is still outside, on a
// members world, with The Dig Site complete.
func (s *batch2bState) batch2bMuseumAccept(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Handled || event.Player == nil ||
		event.NPCID != batch2bMuseumGuardID || event.StepID != batch2bMuseumEnterStep {
		return
	}
	player := event.Player
	door := s.museumPending[player]
	delete(s.museumPending, player)
	event.Handled = true
	if door.object != nil && batch2bAtMuseumDoor(player, batch2bMuseumOutsideY) &&
		s.membersWorld && s.batch2bDigSiteComplete(player) {
		s.batch2bMuseumEnter(player, door)
	}
}

func (s *batch2bState) batch2bMuseumLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	delete(s.museumAdmitted, event.Player)
	delete(s.museumPending, event.Player)
}

// MuseumEntrancePlugin is areas/MuseumEntrance (no
// members flag upstream: it guards free worlds too).
var MuseumEntrancePlugin = plugins.Plugin{
	Name:        "MuseumEntrance",
	Description: "Guards entry to the Varrock Museum cleaning area, including on free worlds.",
	Register: func(api *plugins.Api) {
		batch2b.attach(api)
		api.OnCustomEvent("door:toggle", batch2b.batch2bMuseumUseGate)
		api.OnCustomEvent("npc-dialogue:action", batch2b.batch2bMuseumAccept)
		api.OnPlayerLogout(batch2b.batch2bMuseumLogout)
	},
}

// ---------------------------------------------------------------------------
// ZanarisMarket (objects/ZanarisMarket.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch2bZanarisDoorDialogue = "attempting-to-open-the-magic-door"
	batch2bZanarisSackStep     = "EhzhNS"
	batch2bZanarisHasDiamond   = "RuGpH5"
	batch2bZanarisNoDiamond    = "067rrj"
	batch2bZanarisPayStep      = "8FWu8-"
	batch2bGatekeeperPage      = "Gatekeeper"
)

func batch2bHasDiamond(p *game.Player) bool {
	return p != nil && p.Inventory() != nil &&
		p.Inventory().GetAmount(batch2bDiamondID) > 0
}

// batch2bEnteringMarket reports whether crossing this door
// from where the player stands heads into the market
// (destination east or south of the approach).
func batch2bEnteringMarket(p *game.Player, door plugins.GameObject) bool {
	if p == nil || door == nil {
		return false
	}
	approach, destination, ok := doors.CrossingFor(door.Type(), door.Face(), door.Location(), p.Location())
	return ok && (destination.X > approach.X || destination.Y < approach.Y)
}

// batch2bZanarisCheckFee answers "door:toggle" for the
// market magic doors: the open leaves are claimed (no
// generic swing), entering through a closed leaf starts
// the Gatekeeper toll transcript (sack step filtered
// out, as upstream), leaving is free.
func (s *batch2bState) batch2bZanarisCheckFee(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.ObjectID == batch2bMagicDoor3ID || event.ObjectID == batch2bMagicDoor5ID {
		event.Handled = true
		return
	}
	if event.ObjectID != batch2bMagicDoor2ID && event.ObjectID != batch2bMagicDoor4ID {
		return
	}
	player := event.Player
	delete(s.zanarisPending, player)
	if !batch2bEnteringMarket(player, event.Object) {
		return
	}
	event.Handled = true
	s.zanarisPending[player] = batch2bPendingDoor{event.Object, event.Definition}
	s.batch2bStartTranscript(player, batch2bGatekeeperID,
		batch2bGatekeeperPage, batch2bGatekeeperPage, batch2bZanarisDoorDialogue,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			kept := steps[:0:0]
			for _, step := range steps {
				if step.ID != batch2bZanarisSackStep {
					kept = append(kept, step)
				}
			}
			return kept
		})
}

// batch2bZanarisFeeCondition answers the transcript's
// diamond conditions while a toll is pending.
func (s *batch2bState) batch2bZanarisFeeCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.NpcID != batch2bGatekeeperID ||
		s.zanarisPending[event.Player].object == nil {
		return nil
	}
	var answer bool
	switch event.StepID {
	case batch2bZanarisHasDiamond:
		answer = batch2bHasDiamond(event.Player)
	case batch2bZanarisNoDiamond:
		answer = !batch2bHasDiamond(event.Player)
	default:
		return nil
	}
	return &answer
}

// batch2bZanarisPayAndEnter answers the transcript's pay
// step: still at the approach, diamond in hand, movement
// unblocked — open the door, and charge one diamond only
// when the open was accepted (Go Handled; see header).
func (s *batch2bState) batch2bZanarisPayAndEnter(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Handled || event.Player == nil ||
		event.NPCID != batch2bGatekeeperID || event.StepID != batch2bZanarisPayStep {
		return
	}
	player := event.Player
	pending := s.zanarisPending[player]
	door := pending.object
	delete(s.zanarisPending, player)
	if door == nil || !batch2bHasDiamond(player) {
		return
	}
	if queue := player.MovementQueue(); queue != nil && queue.IsMovementBlocked() {
		return
	}
	here := player.Location()
	approach, _, crossingOK := doors.CrossingFor(door.Type(), door.Face(), door.Location(), here)
	if !crossingOK || here != approach || !batch2bEnteringMarket(player, door) {
		return
	}
	request := &doors.DoorOpenEvent{Player: player, Object: door, Definition: pending.definition}
	s.emitEvent("door:open", request)
	event.Handled = true
	if !request.Handled {
		return
	}
	player.Inventory().DeleteNumber(batch2bDiamondID, 1)
}

// ZanarisMarketPlugin is objects/ZanarisMarket (members
// upstream).
var ZanarisMarketPlugin = plugins.Plugin{
	Name:        "ZanarisMarket",
	Description: "Charges the Gatekeeper's diamond toll when entering the Zanaris market.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2b.attach(api)
		api.OnCustomEvent("door:toggle", batch2b.batch2bZanarisCheckFee)
		api.OnNpcDialogueCondition(batch2b.batch2bZanarisFeeCondition)
		api.OnCustomEvent("npc-dialogue:action", batch2b.batch2bZanarisPayAndEnter)
	},
}

// ---------------------------------------------------------------------------
// FossilBoneMachine (areas/FossilBoneMachine.plugin.js)
// ---------------------------------------------------------------------------

// Enriched bone id -> Prayer XP (obj fossil_enriched_bone_*).
var batch2bEnrichedBones = map[int]int{
	21547: 500,  // Small enriched bone
	21549: 1000, // Medium enriched bone
	21551: 1500, // Large enriched bone
	21553: 2500, // Rare enriched bone
}

// batch2bObjectAnimator is the optional session extension
// for object animations; no Go session implements it yet.
type batch2bObjectAnimator interface {
	SendObjectAnimation(objID, x, y, z, objType, objFace, animID int)
}

func batch2bAnimateMachine(p *game.Player, object plugins.GameObject, seq int) {
	if p == nil || p.Session == nil || object == nil {
		return
	}
	if sender, ok := p.Session.(batch2bObjectAnimator); ok {
		loc := object.Location()
		sender.SendObjectAnimation(object.ID(), loc.X, loc.Y, loc.Z,
			object.Type(), object.Face(), seq)
	}
}

// batch2bBoneMachineAction is the skill-slot action the
// feeding task owns (upstream's { cancel } object): its
// identity in the slot is the validity token, and Cancel
// stops the task.
type batch2bBoneMachineAction struct {
	stop func()
}

func (a *batch2bBoneMachineAction) Cancel(*game.Player) {
	if a.stop != nil {
		a.stop()
	}
}

// batch2bUseBoneOnMachine feeds enriched bones into the
// strange machine (loc fossil_lab_bone_grinder), one every
// two ticks, continuing with the clicked size only. Zealot's
// robes do not save bones used here (Wiki, via upstream).
func (s *batch2bState) batch2bUseBoneOnMachine(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil ||
		event.ObjectID != batch2bBoneGrinderID {
		return false
	}
	xp, ok := batch2bEnrichedBones[event.ItemID]
	if !ok {
		return false
	}
	event.Handled = true
	player := event.Player
	inventory := player.Inventory()
	if inventory == nil || inventory.ItemAt(event.ItemSlot).ID() != event.ItemID {
		return true
	}
	if player.Skills() != nil {
		player.Skills().StopSkillable()
	}
	start := player.Location()
	object := event.Object
	slot := event.ItemSlot
	pendingID := event.ItemID
	phase := 0
	machineActive := false
	action := &batch2bBoneMachineAction{}

	animate := func(seq int) {
		seen := map[*game.Player]bool{player: true}
		batch2bAnimateMachine(player, object, seq)
		for _, viewer := range player.LocalPlayers() {
			if viewer != nil && !seen[viewer] {
				seen[viewer] = true
				batch2bAnimateMachine(viewer, object, seq)
			}
		}
	}
	valid := func() bool {
		if !player.IsRegistered() || player.GetSkill() != action ||
			!player.Location().Equals(start) {
			return false
		}
		if player.Skills() == nil ||
			player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			return false
		}
		queue := player.MovementQueue()
		return queue == nil || queue.Size() == 0
	}

	var task *game.Task
	stop := func() {
		if task == nil || !task.IsRunning() {
			return
		}
		if machineActive {
			animate(batch2bMachineIdleSeq)
		}
		task.Stop()
		if player.GetSkill() == action {
			player.SetSkill(nil)
		}
	}
	action.stop = stop
	task = game.NewTask(1, func(int64) bool {
		if !valid() || inventory.ItemAt(slot).ID() != pendingID {
			stop()
			return true
		}
		if phase == 0 {
			loc := object.Location()
			player.SetPositionToFace(&loc)
			player.SendMessage("You feed the bone into the machine.")
			player.PerformAnimation(batch2bPickupTableSeq, 0)
			game.SendSoundEffect(player, 127, 1, 0, 1)
			animate(batch2bMachineActiveSeq)
			machineActive = true
			phase = 1
			return false
		}
		inventory.DeleteAtSlot(slot, 1, true)
		if player.Skills() != nil {
			player.Skills().AddExperiences(game.SkillPrayer, xp)
		}
		slot = -1
		for i, item := range inventory.Items() {
			if item.ID() == pendingID && item.Amount() > 0 {
				slot = i
				break
			}
		}
		if slot < 0 {
			stop()
			return true
		}
		phase = 0
		return false
	})
	task.Name = "FossilBoneMachine"
	player.SetSkill(action)
	if s.tasks != nil {
		if manager := s.tasks(); manager != nil {
			manager.Schedule(task)
			return true
		}
	}
	// No task manager (tests without a hub): nothing feeds.
	player.SetSkill(nil)
	return true
}

// FossilBoneMachinePlugin is areas/FossilBoneMachine
// (members upstream).
var FossilBoneMachinePlugin = plugins.Plugin{
	Name:        "FossilBoneMachine",
	Description: "Feed enriched bones into Fossil Island's strange machine for Prayer experience.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2b.attach(api)
		unnoted := false
		filter := &plugins.ItemUseFilter{Noted: &unnoted}
		for _, bone := range []string{
			"Small enriched bone", "Medium enriched bone",
			"Large enriched bone", "Rare enriched bone",
		} {
			api.OnItemOnObjectNamed(bone, "Strange Machine",
				batch2b.batch2bUseBoneOnMachine, filter)
		}
	},
}

// ---------------------------------------------------------------------------
// DarkmeyerWall (areas/DarkmeyerWall.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch2bRopesAttribute = "darkmeyer-wall:ropes"
	batch2bRopeAttached   = "You attach the rope to the wall."
)

// batch2bDarkmeyerWall is one wall: its name in the attach
// event, its multiloc id (darkm_outer_wall_*_shortcut),
// the bit it keeps in the ropes attribute, its varbit
// (darkm_shortcut_*) and the attaching animation.
type batch2bDarkmeyerWall struct {
	name    string
	locID   int
	bit     int
	varbit  int
	animSeq int
}

var batch2bDarkmeyerWalls = []batch2bDarkmeyerWall{
	{"inner", 39542, 1, 10449, batch2bPickupTableSeq},
	{"outer", 39541, 2, 10450, batch2bPickupFloorSeq},
}

// DarkmeyerRopeAttachedEvent is the
// "darkmeyer-wall:rope-attached" payload
// ({ player, wall: "inner" | "outer" } upstream).
type DarkmeyerRopeAttachedEvent struct {
	Player *game.Player
	Wall   string
}

func batch2bWallOf(objectID int) *batch2bDarkmeyerWall {
	for i := range batch2bDarkmeyerWalls {
		if batch2bDarkmeyerWalls[i].locID == objectID {
			return &batch2bDarkmeyerWalls[i]
		}
	}
	return nil
}

func batch2bRopes(p *game.Player) int {
	value := batch2bAttrInt(p, batch2bRopesAttribute)
	if value < 0 {
		return 0
	}
	return value
}

func batch2bHasRope(p *game.Player, wall *batch2bDarkmeyerWall) bool {
	return batch2bRopes(p)&wall.bit != 0
}

func batch2bSendWall(p *game.Player, wall *batch2bDarkmeyerWall) {
	value := 0
	if batch2bHasRope(p, wall) {
		value = 1
	}
	game.SendVarbit(p, wall.varbit, value)
}

// batch2bRestoreWalls re-sends each attached wall's varbit
// on login.
func (s *batch2bState) batch2bRestoreWalls(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	for i := range batch2bDarkmeyerWalls {
		wall := &batch2bDarkmeyerWalls[i]
		if batch2bHasRope(event.Player, wall) {
			batch2bSendWall(event.Player, wall)
		}
	}
}

// batch2bAttachRope attaches a long rope to a wall without
// one, for good: the rope goes, the varbit goes to 1, the
// event emits between varbit and message box, and the
// statement shows. A wall that already has its rope falls
// through to "Nothing interesting happens." Attaching
// needs no Agility (Wiki, via upstream).
func (s *batch2bState) batch2bAttachRope(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	wall := batch2bWallOf(event.ObjectID)
	player := event.Player
	if wall == nil || batch2bHasRope(player, wall) {
		return false
	}
	// Only a rope still in the used slot can be attached.
	inventory := player.Inventory()
	if inventory == nil || inventory.ItemAt(event.ItemSlot).ID() != event.ItemID {
		return true
	}
	inventory.Delete(event.ItemID, 1)
	player.SetAttribute(batch2bRopesAttribute, batch2bRopes(player)|wall.bit)
	batch2bSendWall(player, wall)
	s.emitEvent("darkmeyer-wall:rope-attached",
		&DarkmeyerRopeAttachedEvent{Player: player, Wall: wall.name})
	player.PerformAnimation(wall.animSeq, 0)
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, batch2bRopeAttached))
	batch2bStartChain(player, chain)
	return true
}

// DarkmeyerWallPlugin is areas/DarkmeyerWall (members
// upstream).
var DarkmeyerWallPlugin = plugins.Plugin{
	Name:        "DarkmeyerWall",
	Description: "Darkmeyer's eastern wall shortcut: a long rope used on each wall attaches it for good, so the wall can be climbed (63 Agility).",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2b.attach(api)
		api.PersistAttribute(batch2bRopesAttribute, 0)
		api.OnPlayerLogin(batch2b.batch2bRestoreWalls)
		unnoted := false
		api.OnItemOnObjectNamed("Long rope", "Wall",
			batch2b.batch2bAttachRope, &plugins.ItemUseFilter{Noted: &unnoted})
	},
}
