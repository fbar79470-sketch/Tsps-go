package areas

import (
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 123 areas batch 4b: FeroxEnclave (plugin + ferox/
// Barriers, Bounds, CastleWarsPortal, Common, FreeForAll, Pool)
// and the Wilderness remainder (Wilderness.plugin.js parts not
// in internal/content/wilderness, which owns only the canAttack
// rule, plus wilderness/Statistics, Diary, FountainOfRune and
// DemonicRuins). Data transcribed to Go literals; no verbatim
// imports. Parent registers FeroxEnclavePlugin and
// WildernessRemainderPlugin (the name "Wilderness" is taken by
// internal/content/wilderness; the registry tolerates duplicate
// names, but two plugins answering to one name would make
// switches/config ambiguous, so this one is WildernessRemainder
// and the parent decides the count).
//
// Area/process shape: the enclave, the free-for-all arena and
// the Demonic Ruins register real game.Areas. The Wilderness
// itself does NOT register an area (upstream registers it on
// server startup so plugin areas on PvP ground shadow it; Go's
// canAttack already runs as a global hook in
// internal/content/wilderness): the overlay sync runs on
// OnPlayerProcess with a per-player tile cache, skipping the
// FFA arena whose own overlay owns those widgets. The
// "wilderness:rules" answerer hands out the same process /
// teleport / aggression functions the enclave and ruins areas
// delegate to; its CanAttack is nil because the global
// wilderness hook is consulted after area hooks anyway
// (CanAttackByPolicy), so the outcome is upstream's.
//
// Named gaps: no PvP-world flag (overlay map-flags bit and the
// unlevelled range stay off, as in the wilderness package); no
// duel-zone boundaries on game.Wilderness, so the duel-arena
// arm of needsPvpOverlay is unported; no stored wilderness
// level on the player (nothing reads one; the tile level is
// derived); canTeleport's two-line refusal is shadowed by the
// engine's own level check in CheckTeleportReqs, which fires
// first with its one line; web slash bonuses read the cache
// item params through SetDefinitions (NoCache mode keeps only
// the knife / Wilderness sword name rules).

// ----------------------------------------------------------------
// shared batch-4b state (the areas state struct has no room for
// per-player caches; these live package-level, keyed by player,
// and are dropped on disconnect)

type batch4bState struct {
	mu           sync.Mutex
	membersWorld bool
	wild         *game.Wilderness // resolved cache / test override
	now          func() time.Time

	busyHeld         map[*game.Player]bool
	enclaveLast      map[*game.Player]string
	ffaSkulls        map[*game.Player]ffaSkull
	ffaSafeNotice    map[*game.Player]time.Time
	meteorTick       int
	websSlashing     map[string]bool
	wornCape         map[*game.Player]int
	capeSeen         map[*game.Player]bool
	overlay          map[*game.Player]*wildOverlayState
	wildTiles        map[*game.Player]wildTileFacts
	fountainLocs     []game.Location
	fountainFound    bool
	demonicCountdown map[*game.Player]int
	fountainLit      map[*game.Player]bool
}

type ffaSkull struct {
	timer int
	typ   game.SkullType
}

func newBatch4bState() *batch4bState {
	return &batch4bState{
		membersWorld:     true,
		now:              time.Now,
		busyHeld:         map[*game.Player]bool{},
		enclaveLast:      map[*game.Player]string{},
		ffaSkulls:        map[*game.Player]ffaSkull{},
		ffaSafeNotice:    map[*game.Player]time.Time{},
		websSlashing:     map[string]bool{},
		wornCape:         map[*game.Player]int{},
		capeSeen:         map[*game.Player]bool{},
		overlay:          map[*game.Player]*wildOverlayState{},
		wildTiles:        map[*game.Player]wildTileFacts{},
		demonicCountdown: map[*game.Player]int{},
		fountainLit:      map[*game.Player]bool{},
	}
}

var b4 = newBatch4bState()

// SetMembersWorld installs the members-world flag (upstream
// WorldDefinition.isMembersWorld) the Castle Wars return door
// and the Fountain of Rune read. Defaults true (the members
// world); the coordinator calls it before hub Load on a
// free-to-play world (woodcutting precedent).
func SetMembersWorld(members bool) {
	b4.mu.Lock()
	defer b4.mu.Unlock()
	b4.membersWorld = members
}

func (s *state) membersWorld() bool {
	b4.mu.Lock()
	defer b4.mu.Unlock()
	return b4.membersWorld
}

// wilderness resolves the world's game.Wilderness lazily from
// the Api's AreaManager (the wilderness package's pattern: the
// hub loads plugins before the world is built). Nil reads as
// no PvP ground; level strips still answer from a zero value.
func (s *state) wilderness() *game.Wilderness {
	b4.mu.Lock()
	defer b4.mu.Unlock()
	if b4.wild != nil {
		return b4.wild
	}
	if s.api != nil {
		if am, ok := s.api.GetAreaManager().(*game.AreaManager); ok && am != nil {
			b4.wild = am.Wilderness()
			return b4.wild
		}
	}
	return nil
}

// wildLevelAt is Wilderness.levelAt: the levelled strips (and
// any level sources on the installed Wilderness).
func (s *state) wildLevelAt(x, y int) int {
	if wild := s.wilderness(); wild != nil {
		return wild.LevelAt(x, y)
	}
	return (&game.Wilderness{}).LevelAt(x, y)
}

// feroxSender is the session surface batch 4b sends through.
type feroxSender interface {
	SendVarbit(id, value int)
	SendVarp(id, value int)
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int)
	SendGraphic(graphicID, height, delay, x, y, level int)
	SendInterfaceDisplayState(uid int, hide bool)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendPlayerOption(slot int, option string, priority bool)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	GetChatboxGroupId() int
}

func feroxSenderOf(p *game.Player) feroxSender {
	if p == nil || p.Session == nil {
		return nil
	}
	snd, _ := p.Session.(feroxSender)
	return snd
}

// later is Common.later: run ticks from now unless logged out.
func (s *state) feroxLater(p *game.Player, ticks int, action func()) {
	s.after(ticks, func() {
		if p != nil && p.IsRegistered() {
			action()
		}
	})
}

// ----------------------------------------------------------------
// Bounds (ferox/Bounds.FeroxEnclave.js)

var feroxBarrierIDs = []int{39652, 39653}

const (
	feroxAreaMinX, feroxAreaMaxX = 3110, 3170
	feroxAreaMinY, feroxAreaMaxY = 3605, 3660
)

// feroxBoundary is the town outline polygon, transcribed.
var feroxBoundary = [][2]int{
	{3126, 3618}, {3130, 3618}, {3131, 3617}, {3139, 3617},
	{3140, 3618}, {3144, 3618}, {3144, 3620}, {3150, 3626},
	{3153, 3626}, {3154, 3627}, {3156, 3627}, {3156, 3634},
	{3155, 3634}, {3155, 3636}, {3156, 3636}, {3156, 3647},
	{3148, 3647}, {3147, 3646}, {3139, 3646}, {3138, 3645},
	{3138, 3640}, {3125, 3640}, {3125, 3633}, {3123, 3631},
	{3123, 3623}, {3124, 3622}, {3126, 3622},
}

func feroxTile(loc game.Location) bool {
	return loc.Z == 0 && loc.X >= feroxAreaMinX && loc.X <= feroxAreaMaxX &&
		loc.Y >= feroxAreaMinY && loc.Y <= feroxAreaMaxY
}

// feroxInsideEnclave is isInsideEnclave: ray-cast over the
// polygon.
func feroxInsideEnclave(loc game.Location) bool {
	if !feroxTile(loc) {
		return false
	}
	inside := false
	previous := len(feroxBoundary) - 1
	for index, point := range feroxBoundary {
		last := feroxBoundary[previous]
		if (point[1] > loc.Y) != (last[1] > loc.Y) &&
			float64(loc.X) < float64(last[0]-point[0])*float64(loc.Y-point[1])/float64(last[1]-point[1])+float64(point[0]) {
			inside = !inside
		}
		previous = index
	}
	return inside
}

// feroxNextToBarrier is isNextToBarrier: a barrier loc in the
// 3x3 around the tile (map objects through the object manager).
func (s *state) feroxNextToBarrier(loc game.Location) bool {
	objects := s.objectManager()
	if objects == nil {
		return false
	}
	for x := loc.X - 1; x <= loc.X+1; x++ {
		for y := loc.Y - 1; y <= loc.Y+1; y++ {
			for _, obj := range objects.MapObjectsAt(game.Location{X: x, Y: y, Z: loc.Z}) {
				if obj == nil {
					continue
				}
				for _, id := range feroxBarrierIDs {
					if obj.ID() == id {
						return true
					}
				}
			}
		}
	}
	return false
}

// feroxSafeLocation is isSafeLocation: inside, or in the buffer
// next to a barrier.
func (s *state) feroxSafeLocation(loc game.Location) bool {
	return feroxTile(loc) && (feroxInsideEnclave(loc) || s.feroxNextToBarrier(loc))
}

// feroxInBuffer is isInBuffer: safe ground outside the town.
func (s *state) feroxInBuffer(loc game.Location) bool {
	return feroxTile(loc) && !feroxInsideEnclave(loc) && s.feroxNextToBarrier(loc)
}

type feroxCrossing struct {
	entering bool
	target   game.Location
}

// feroxCrossingTarget is crossingTarget: the barrier's face is
// the crossing axis, measured from the player's routed tile.
func feroxCrossingTarget(playerLoc, barrierLoc game.Location, face int) (feroxCrossing, bool) {
	if !feroxTile(playerLoc) || !feroxTile(barrierLoc) {
		return feroxCrossing{}, false
	}
	var dx, dy int
	switch face {
	case 0:
		if playerLoc.X < barrierLoc.X {
			dx = 1
		} else {
			dx = -1
		}
	case 2:
		if playerLoc.X > barrierLoc.X {
			dx = -1
		} else {
			dx = 1
		}
	case 1:
		if playerLoc.Y > barrierLoc.Y {
			dy = -1
		} else {
			dy = 1
		}
	case 3:
		if playerLoc.Y < barrierLoc.Y {
			dy = 1
		} else {
			dy = -1
		}
	default:
		return feroxCrossing{}, false
	}
	target := game.Location{X: playerLoc.X + dx, Y: playerLoc.Y + dy, Z: playerLoc.Z}
	return feroxCrossing{entering: feroxInsideEnclave(target), target: target}, true
}

// ----------------------------------------------------------------
// Common (ferox/Common.FeroxEnclave.js)

const (
	feroxBusyVarbit  = 12393
	feroxDiseaseVarp = 456
)

func (s *state) feroxHoldBusy(p *game.Player) {
	b4.mu.Lock()
	b4.busyHeld[p] = true
	b4.mu.Unlock()
	sendVarbit(p, feroxBusyVarbit, 1)
}

// feroxReleaseBusy: the answer takes busy over.
func (s *state) feroxReleaseBusy(p *game.Player) {
	b4.mu.Lock()
	delete(b4.busyHeld, p)
	b4.mu.Unlock()
}

// feroxClearBusy: an answer that ends it, busy off now.
func (s *state) feroxClearBusy(p *game.Player) {
	s.feroxReleaseBusy(p)
	sendVarbit(p, feroxBusyVarbit, 0)
}

// feroxChatboxClosed is chatboxClosed on "interface:closed":
// still held with no chatbox up a tick later means walked away.
func (s *state) feroxChatboxClosed(payload any) {
	p := batch4bPayloadPlayer(payload)
	if p == nil {
		return
	}
	b4.mu.Lock()
	held := b4.busyHeld[p]
	b4.mu.Unlock()
	if !held {
		return
	}
	s.feroxLater(p, 0, func() {
		b4.mu.Lock()
		still := b4.busyHeld[p]
		b4.mu.Unlock()
		if !still {
			return
		}
		if snd := feroxSenderOf(p); snd == nil || snd.GetChatboxGroupId() < 0 {
			s.feroxClearBusy(p)
		}
	})
}

// feroxRestore is Common.restore: every skill to base, poison,
// venom and disease cured, run energy full; prayers off on
// request (the pool; the arena keeps them).
func (s *state) feroxRestore(p *game.Player, prayersOff bool) {
	if p == nil {
		return
	}
	if skills := p.Skills(); skills != nil {
		for skill := 0; skill < game.SkillCount; skill++ {
			skills.SetCurrentLevels(skill, skills.MaxLevel(skill))
		}
	}
	p.SetPoisonDamage(0)
	p.SetVenomed(false)
	p.SetRunEnergy(100)
	if snd := feroxSenderOf(p); snd != nil {
		snd.SendVarp(feroxDiseaseVarp, -1)
	}
	// sendRunEnergy: the session's run-energy frame.
	if p.Session != nil {
		p.SendRunEnergy(p.GetRunEnergyUnits(), p.IsRunning(), p.GetWeightKg(), p.StaminaTicks())
	}
	if prayersOff {
		game.DeactivatePrayers(&p.Mobile)
	}
}

func feroxTeleblocked(p *game.Player) bool {
	return p != nil && game.TeleBlockIsBlocked(p)
}

// ----------------------------------------------------------------
// Barriers (ferox/Barriers.FeroxEnclave.js)

const (
	feroxInsideVarbit  = 6549  // pvp_adjacent_area_client
	feroxBufferVarbit  = 10530 // wildy_hub_buffer
	feroxWarningVarbit = 10532 // wildy_hub_warning
	feroxDontAskAttr   = "ferox:barrier-dont-ask"
	// Settings > Warnings: "Show warning on exiting Ferox Enclave".
	feroxWarningSetting = 255

	feroxCrossAnimation = 4282 // sos_security_door_drag
	feroxCrossSound     = 4193

	feroxBarrierWarning = "When returning to the Enclave, if you are teleblocked, you will not<br>be allowed to enter the Enclave until the teleblock has worn off.<br><col=ef1020>You will also be attackable in the safe zone outside the Enclave if<br><col=ef1020>you are teleblocked.</col>"
	feroxTeleblockDeny  = "<col=ef1020>You are currently teleblocked, it would be too dangerous to allow you into the Enclave.</col>"
)

// feroxCross is cross: tick 0 face + drag, tick 1 through.
func (s *state) feroxCross(p *game.Player, crossing feroxCrossing) {
	s.feroxReleaseBusy(p)
	sendVarbit(p, feroxBusyVarbit, 1)
	target := crossing.target
	p.SetPositionToFace(&target)
	p.PerformAnimation(feroxCrossAnimation, 0)
	if snd := feroxSenderOf(p); snd != nil {
		snd.SendSoundEffect(feroxCrossSound, 2, 30, 255)
	}
	s.feroxLater(p, 1, func() {
		sendVarbit(p, feroxBusyVarbit, 0)
		game.MovePlayerTo(p, target)
		p.PerformAnimation(game.ResetAnimationID, 0)
	})
}

func (s *state) feroxWarnThenCross(p *game.Player, crossing feroxCrossing) {
	s.feroxHoldBusy(p)
	if p.GetDialogueManager() == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, feroxBarrierWarning))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		if s.prompt == nil {
			s.feroxClearBusy(p)
			return
		}
		s.prompt(p, "Continue through the Barrier?",
			"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
				s.feroxCross(p, crossing)
			}),
			"Yes, and don't ask again.", plugins.PromptCallback(func(*game.Player, int, string) {
				s.feroxSetDontAsk(p, true)
				s.feroxCross(p, crossing)
			}),
			"No.", plugins.PromptCallback(func(*game.Player, int, string) {
				s.feroxClearBusy(p)
			}))
	})))
	p.GetDialogueManager().StartDialogues(chain)
}

// feroxPassThrough is passThrough (onObjectFirstClick barriers).
func (s *state) feroxPassThrough(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	crossing, ok := feroxCrossingTarget(p.Location(), event.Object.Location(), event.Object.Face())
	if !ok {
		return true
	}
	if crossing.entering {
		if feroxTeleblocked(p) {
			p.SendMessage(feroxTeleblockDeny)
			return true
		}
		s.feroxCross(p, crossing)
		return true
	}
	if attrBool(p, feroxDontAskAttr) {
		s.feroxCross(p, crossing)
	} else {
		s.feroxWarnThenCross(p, crossing)
	}
	return true
}

// feroxDenySafeZoneAttack is denySafeZoneAttack: safe from other
// players in the town and its buffer, unless either is
// teleblocked. Nil = no opinion (the global wilderness hook
// then decides, as upstream's rules().canAttack did).
func (s *state) feroxDenySafeZoneAttack(attacker, target *game.Player) *bool {
	if attacker == nil || target == nil {
		return nil
	}
	if !s.feroxSafeLocation(attacker.Location()) && !s.feroxSafeLocation(target.Location()) {
		return nil
	}
	if !feroxTeleblocked(attacker) && !feroxTeleblocked(target) {
		return boolPtr(false)
	}
	return nil
}

// feroxSyncState is syncState/sendState: inside/buffer varbits,
// sent only on change.
func (s *state) feroxSyncState(p *game.Player) {
	loc := p.Location()
	inside, buffer := 0, 0
	if feroxInsideEnclave(loc) {
		inside = 1
	} else if s.feroxInBuffer(loc) {
		buffer = 1
	}
	s.feroxSendState(p, inside, buffer)
}

func (s *state) feroxSendState(p *game.Player, inside, buffer int) {
	key := string(rune('0'+inside)) + "," + string(rune('0'+buffer))
	b4.mu.Lock()
	if b4.enclaveLast[p] == key {
		b4.mu.Unlock()
		return
	}
	b4.enclaveLast[p] = key
	b4.mu.Unlock()
	sendVarbit(p, feroxInsideVarbit, inside)
	sendVarbit(p, feroxBufferVarbit, buffer)
}

func (s *state) feroxSetDontAsk(p *game.Player, dontAsk bool) {
	p.SetAttribute(feroxDontAskAttr, dontAsk)
	value := 0
	if dontAsk {
		value = 1
	}
	sendVarbit(p, feroxWarningVarbit, value)
}

// feroxWarningSettingClicked answers "settings:setting-clicked"
// for setting 255 (map payload, as the Go settings producer
// emits; a struct form is accepted too).
func (s *state) feroxWarningSettingClicked(payload any) {
	p, settingID, markHandled, ok := batch4bSettingClicked(payload)
	if !ok || p == nil || settingID != feroxWarningSetting {
		return
	}
	markHandled()
	s.feroxSetDontAsk(p, !attrBool(p, feroxDontAskAttr))
}

// feroxEnclaveArea is registerEnclave's area: the box around
// town, barriers and buffer; process/postEnter/postLeave run
// the wilderness overlay rules first, then the varbit sync.
func (s *state) feroxEnclaveArea() *game.Area {
	area := game.NewArea("FeroxEnclaveArea", []game.Boundary{
		game.NewBoundary(feroxAreaMinX, feroxAreaMaxX, feroxAreaMinY, feroxAreaMaxY, 0),
	})
	area.PostEnterHook = func(actor game.AreaActor) {
		if p := actorPlayer(actor); p != nil {
			s.wildProcessPlayer(p)
			s.feroxSyncState(p)
		}
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if p := actorPlayer(actor); p != nil {
			s.wildProcessPlayer(p)
			s.feroxSyncState(p)
		}
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		p := actorPlayer(actor)
		if p == nil {
			return
		}
		s.wildPlayerLeft(p, logout)
		if !logout {
			s.feroxSendState(p, 0, 0)
		} else {
			b4.mu.Lock()
			delete(b4.enclaveLast, p)
			b4.mu.Unlock()
		}
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return s.feroxDenySafeZoneAttack(actorPlayer(attacker), actorPlayer(target))
	}
	area.CanTeleportHook = func(p *game.Player, limit int, destination any) *bool {
		return s.wildCanTeleport(p, limit)
	}
	area.NpcAggressionToleranceHook = func(p *game.Player, npc *game.NPC) *bool {
		return s.wildNpcAggressionTolerance(p)
	}
	return area
}

func actorPlayer(actor game.AreaActor) *game.Player {
	if actor == nil || !actor.IsPlayer() {
		return nil
	}
	return actor.AsPlayer()
}

// ----------------------------------------------------------------
// Pool (ferox/Pool.FeroxEnclave.js)

const (
	feroxPoolAnimation = 7305 // poh_pool_drink
	feroxPoolBusyTicks = 3
)

// feroxPoolDrink is drink: full restore, prayers off, busy
// varbit held briefly. The same loc stands in Daimon's Crater,
// where Bounty Hunter adds special attack off the emit.
func (s *state) feroxPoolDrink(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	p.PerformAnimation(feroxPoolAnimation, 0)
	s.feroxRestore(p, true)
	s.emitEvent("pool-of-refreshment:drunk", map[string]any{
		"player": p, "object": event.Object,
	})
	p.SendMessage("You feel reinvigorated after drinking from the pool.")
	s.feroxLater(p, 1, func() { sendVarbit(p, feroxBusyVarbit, 1) })
	s.feroxLater(p, feroxPoolBusyTicks, func() { sendVarbit(p, feroxBusyVarbit, 0) })
	return true
}

// ----------------------------------------------------------------
// Castle Wars portal (ferox/CastleWarsPortal.FeroxEnclave.js)

var (
	feroxCastleWarsLobby  = game.Location{X: 2440, Y: 3090, Z: 0}
	feroxCastleWarsReturn = game.Location{X: 3128, Y: 3629, Z: 0} // FreeForAll RETURN
)

const feroxCastleWarsWarning = "There is no return portal to Ferox Enclave from Castle Wars."

// Large door ids (ObjectIdentifiers LARGE_DOOR_98/99).
const (
	feroxLargeDoor98 = 30387
	feroxLargeDoor99 = 30388
)

func (s *state) feroxCastleWarsTeleport(p *game.Player) {
	s.feroxReleaseBusy(p)
	s.feroxLater(p, 1, func() {
		sendVarbit(p, feroxBusyVarbit, 0)
		game.MovePlayerTo(p, feroxCastleWarsLobby)
	})
}

// feroxCastleWarsEnter is enter: warn, then prompt.
func (s *state) feroxCastleWarsEnter(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if p.GetDialogueManager() == nil {
		return true
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, feroxCastleWarsWarning))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		s.feroxHoldBusy(p)
		if s.prompt == nil {
			s.feroxClearBusy(p)
			return
		}
		s.prompt(p, "Enter the Castle Wars portal?",
			"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
				s.feroxCastleWarsTeleport(p)
			}),
			"No.", plugins.PromptCallback(func(*game.Player, int, string) {
				s.feroxClearBusy(p)
			}))
	})))
	p.GetDialogueManager().StartDialogues(chain)
	return true
}

func (s *state) feroxReturnToFerox(p *game.Player, origin game.Location) {
	if p.Location() != origin || s.membersWorld() {
		return
	}
	s.feroxLater(p, 1, func() {
		if p.Location() == origin && !s.membersWorld() {
			game.MovePlayerTo(p, feroxCastleWarsReturn)
		}
	})
}

// feroxCastleWarsDoor is useLobbyDoor on "door:toggle": on
// free-to-play worlds the lobby double doors offer the way back.
func (s *state) feroxCastleWarsDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil || s.membersWorld() {
		return
	}
	if event.ObjectID != feroxLargeDoor98 && event.ObjectID != feroxLargeDoor99 {
		return
	}
	loc := event.Location
	if loc.Z != 0 || loc.X < 2430 || loc.X > 2450 || loc.Y < 3080 || loc.Y > 3100 {
		return
	}
	event.Handled = true
	p := event.Player
	origin := p.Location()
	if s.prompt == nil {
		return
	}
	s.prompt(p, "Return to the Ferox Enclave?",
		"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
			s.feroxReturnToFerox(p, origin)
		}),
		"No.", plugins.PromptCallback(func(*game.Player, int, string) {}))
}

// ----------------------------------------------------------------
// Free-for-all arena (ferox/FreeForAll.FeroxEnclave.js)

var (
	ffaLanding = game.Location{X: 3327, Y: 4751, Z: 0}
	ffaReturn  = game.Location{X: 3128, Y: 3629, Z: 0}
)

const (
	ffaAreaMinX, ffaAreaMaxX = 3264, 3391
	ffaAreaMinY, ffaAreaMaxY = 4736, 4863
	// South of (and on) the line is safe.
	ffaSafeMaxY = 4760

	ffaOverlay         = 199 // clanwars_ffa
	ffaOverlayHUDUID   = (161 << 16) | 8
	ffaPvpBlockUID     = (90 << 16) | 43
	ffaPvpSafeUID      = (90 << 16) | 47
	ffaPvpAreaVarbit   = 8121  // pvp_area_client
	ffaXPDisableVarbit = 20231 // clan_wars_xp_disable
	ffaAttackSlot      = 1

	ffaInArenaAttr   = "ferox:in-ffa"
	ffaXPDisableAttr = "ferox:ffa-xp-disabled"
	ffaMysteriousID  = 56373

	// Meteors: projectile 660, blast 659, sound 594, every 4 ticks.
	ffaMeteorMinX, ffaMeteorMaxX = 3297, 3317
	ffaMeteorMinY, ffaMeteorMaxY = 4818, 4828
	ffaMeteorEveryTicks          = 4
	ffaMeteorProjectile          = 660
	ffaMeteorBlast               = 659
	ffaMeteorSound               = 594
)

func ffaInArena(loc game.Location) bool {
	return loc.Z == 0 && loc.X >= ffaAreaMinX && loc.X <= ffaAreaMaxX &&
		loc.Y >= ffaAreaMinY && loc.Y <= ffaAreaMaxY
}

func ffaInFightingArea(loc game.Location) bool {
	return ffaInArena(loc) && loc.Y > ffaSafeMaxY
}

// ffaTellSafeZone: at most every 3 seconds (5 ticks upstream).
func (s *state) ffaTellSafeZone(p *game.Player) {
	b4.mu.Lock()
	now := b4.now()
	if last, ok := b4.ffaSafeNotice[p]; ok && now.Sub(last) < 3*time.Second {
		b4.mu.Unlock()
		return
	}
	b4.ffaSafeNotice[p] = now
	b4.mu.Unlock()
	p.SendMessage("You can't fight in the safe zone.")
}

func (s *state) ffaShowOverlays(p *game.Player, shown bool) {
	snd := feroxSenderOf(p)
	if snd == nil {
		return
	}
	snd.SendInterfaceDisplayState(ffaPvpBlockUID, !shown)
	snd.SendInterfaceDisplayState(ffaPvpSafeUID, !shown)
	value := 0
	option := ""
	if shown {
		value = 1
		option = "Attack"
	}
	snd.SendVarbit(ffaPvpAreaVarbit, value)
	snd.SendPlayerOption(ffaAttackSlot, option, shown)
	if shown {
		snd.SendSubInterface(ffaOverlayHUDUID, ffaOverlay, 1)
	} else {
		snd.CloseSubInterface(ffaOverlayHUDUID)
	}
}

// ffaArena is defineArena's area.
func (s *state) ffaArena() *game.Area {
	area := game.NewArea("FreeForAllArena", []game.Boundary{
		game.NewBoundary(ffaAreaMinX, ffaAreaMaxX, ffaAreaMinY, ffaAreaMaxY, 0),
	})
	area.PostEnterHook = func(actor game.AreaActor) {
		p := actorPlayer(actor)
		if p == nil {
			return
		}
		p.SetAttribute(ffaInArenaAttr, true)
		s.ffaShowOverlays(p, true)
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		p := actorPlayer(actor)
		if p == nil || logout {
			return
		}
		p.SetAttribute(ffaInArenaAttr, false)
		s.ffaShowOverlays(p, false)
		s.feroxRestore(p, false)
		s.emitEvent("free-for-all-portal:used", map[string]any{"player": p})
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		atk, tgt := actorPlayer(attacker), actorPlayer(target)
		if atk == nil || tgt == nil {
			return nil
		}
		if !ffaInArena(atk.Location()) || !ffaInArena(tgt.Location()) {
			return boolPtr(false)
		}
		if ffaInFightingArea(atk.Location()) && ffaInFightingArea(tgt.Location()) {
			return boolPtr(true)
		}
		s.ffaTellSafeZone(atk)
		return boolPtr(false)
	}
	area.ProcessHook = func(actor game.AreaActor) {
		p := actorPlayer(actor)
		if p != nil && p == s.ffaFirstPlayerInside() {
			s.ffaMeteorShower()
		}
	}
	return area
}

func (s *state) ffaFirstPlayerInside() *game.Player {
	for _, p := range s.allPlayers() {
		if p != nil && ffaInArena(p.Location()) {
			return p
		}
	}
	return nil
}

// ffaEnter is enter (white portal): a tick later, restored, in.
func (s *state) ffaEnter(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	s.feroxLater(p, 1, func() {
		s.feroxRestore(p, false)
		s.emitEvent("free-for-all-portal:used", map[string]any{"player": p})
		game.MovePlayerTo(p, ffaLanding)
	})
	return true
}

// ffaExit is exit (the arena Portal): back out by the Ferox
// portal, facing north. False outside the arena, so other
// "Portal" exits elsewhere fall through.
func (s *state) ffaExit(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !ffaInArena(event.Player.Location()) {
		return false
	}
	p := event.Player
	s.feroxLater(p, 1, func() {
		sendVarbit(p, feroxBusyVarbit, 1)
		game.MovePlayerTo(p, ffaReturn)
		north := game.Location{X: ffaReturn.X, Y: ffaReturn.Y + 1, Z: ffaReturn.Z}
		p.SetPositionToFace(&north)
		s.feroxLater(p, 1, func() { sendVarbit(p, feroxBusyVarbit, 0) })
	})
	return true
}

// ffaStatement is statement: one line, busy cleared after.
func (s *state) ffaStatement(p *game.Player, text string) {
	if p.GetDialogueManager() == nil {
		s.feroxClearBusy(p)
		return
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, text))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		s.feroxClearBusy(p)
	})))
	p.GetDialogueManager().StartDialogues(chain)
}

// ffaToggleXP is toggleXp ("Disable-XP").
func (s *state) ffaToggleXP(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	disabled := attrBool(p, ffaXPDisableAttr)
	s.feroxHoldBusy(p)
	if s.prompt == nil {
		s.feroxClearBusy(p)
		return true
	}
	title := "Disable XP gains in Clan Wars?"
	if disabled {
		title = "Enable XP gains in Clan Wars?"
	}
	s.prompt(p, title,
		"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
			p.SetAttribute(ffaXPDisableAttr, !disabled)
			value := 1
			text := "You will no longer gain XP in Clan Wars."
			if disabled {
				value = 0
				text = "You will now gain XP in Clan Wars."
			}
			sendVarbit(p, ffaXPDisableVarbit, value)
			s.ffaStatement(p, text)
		}),
		"No.", plugins.PromptCallback(func(*game.Player, int, string) {
			s.feroxClearBusy(p)
		}))
	return true
}

func (s *state) ffaMysteriousPortal(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.feroxHoldBusy(event.Player)
	s.ffaStatement(event.Player, "This portal is unavailable on this world.")
	return true
}

// ffaBlockXP is blockXp (onCanGainExperience).
func (s *state) ffaBlockXP(event *plugins.CanGainExperienceEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if attrBool(event.Player, ffaXPDisableAttr) && ffaInArena(event.Player.Location()) {
		event.Allow = boolPtr(false)
	}
}

// ffaAllowBountyHunterWeapons answers "bounty-hunter:weapon-area".
func (s *state) ffaAllowBountyHunterWeapons(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	attacker, _ := m["attacker"].(*game.Player)
	target, _ := m["target"].(*game.Player)
	if attacker == nil || target == nil {
		return
	}
	if attacker.PrivateArea() == nil && target.PrivateArea() == nil &&
		ffaInFightingArea(attacker.Location()) && ffaInFightingArea(target.Location()) {
		m["allowed"] = true
	}
}

// ffaKeepItems is keepItems (onShouldDropItemsOnDeath): safe
// death, skull kept through the reset.
func (s *state) ffaKeepItems(event *plugins.ShouldDropItemsOnDeathEvent) {
	if event == nil || event.Player == nil || !ffaInArena(event.Player.Location()) {
		return
	}
	event.ShouldDrop = boolPtr(false)
	b4.mu.Lock()
	b4.ffaSkulls[event.Player] = ffaSkull{
		timer: event.Player.SkullTimer(),
		typ:   event.Player.SkullType(),
	}
	b4.mu.Unlock()
}

// ffaRespawn is respawn (onPlayerDeath): come back out by the
// portal at Ferox with the skull restored.
func (s *state) ffaRespawn(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	b4.mu.Lock()
	skull, ok := b4.ffaSkulls[p]
	if ok {
		delete(b4.ffaSkulls, p)
	}
	b4.mu.Unlock()
	if !ok {
		return
	}
	event.Handled = true
	game.MovePlayerTo(p, ffaReturn)
	if skull.timer > 0 {
		p.SetSkullType(skull.typ)
		p.SetSkullTimer(skull.timer)
		p.Flags = p.Flags.Set(game.FlagAppearance)
	}
}

// ffaXPSetting answers "clan-wars:xp-setting": shared purple /
// white portal preference.
func (s *state) ffaXPSetting(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	if p == nil {
		return
	}
	if toggle, _ := m["toggle"].(bool); toggle {
		s.ffaToggleXP(&plugins.ObjectInteractionEvent{Player: p})
	}
	m["disabled"] = attrBool(p, ffaXPDisableAttr)
}

// ffaMeteorShower is meteorShower: two projectile legs, area
// sound, blast graphic for nearby arena players.
func (s *state) ffaMeteorShower() {
	b4.mu.Lock()
	b4.meteorTick++
	tick := b4.meteorTick
	b4.mu.Unlock()
	if tick%ffaMeteorEveryTicks != 0 {
		return
	}
	from := game.Location{
		X: s.rollRange(ffaMeteorMinX, ffaMeteorMaxX),
		Y: s.rollRange(ffaMeteorMinY, ffaMeteorMaxY),
	}
	dx := s.rollRange(-2, 2)
	dy := s.rollRange(-2, 2)
	if dy == 0 {
		dy = 1
	}
	mid := game.Location{X: from.X + dx*2, Y: from.Y + dy*2}
	to := game.Location{X: mid.X + dx*2, Y: mid.Y + dy*2}
	leg1 := game.NewProjectile(from, mid, nil, ffaMeteorProjectile, 0, 60, 0, 250, nil)
	leg1.WithAngle(7).WithProgress(0).SendProjectile()
	leg2 := game.NewProjectile(mid, to, nil, ffaMeteorProjectile, 60, 120, 250, 0, nil)
	leg2.WithAngle(7).WithProgress(0).SendProjectile()
	for _, p := range s.allPlayers() {
		if p == nil || !ffaInArena(p.Location()) {
			continue
		}
		snd := feroxSenderOf(p)
		if snd == nil {
			continue
		}
		// Sounds.playAreaSound: radius 10 around the launch tile.
		loc := p.Location()
		if max(abs(loc.X-from.X), abs(loc.Y-from.Y)) <= 10 {
			snd.SendAreaSound(ffaMeteorSound, from.X, from.Y, 0, 1, 0, 10, 0)
		}
		if loc.IsWithinDistance(to, 15) {
			snd.SendGraphic(ffaMeteorBlast, 120, 0, to.X, to.Y, to.Z)
		}
	}
}

// ----------------------------------------------------------------
// Wilderness overlay + process (Wilderness.plugin.js tileFacts,
// pvp_icons overlay, processPlayer; canAttack stays in
// internal/content/wilderness)

const (
	wildPvpIconsTargetUID = (161 << 16) | 3
	wildPvpIconsInterface = 90
	wildPvpIconsUID       = (90 << 16) | 43
	wildPvpSafeUID        = (90 << 16) | 47
	wildPvpLevelUID       = (90 << 16) | 50
	wildVarpMapFlags      = 3717
	// No PvP-world flag in Go: the map-flags PvP bit stays off.
	wildVarbitInWilderness = 5963
	wildPvpLayoutScript    = 386
	wildPvpLevelScript     = 388
	wildMountRetryTicks    = 3
	wildTeleportBlockLevel = 20
)

// wildTileFacts is tileFactsOf's answer for one tile.
type wildTileFacts struct {
	loc          game.Location
	safeBuilding bool
	safe         bool
	pvpArea      bool
	inWilderness bool
	pvpOverlay   bool
	level        int
	multiIcon    int
}

// wildFactsOf computes the tile facts. safe folds in the Ferox
// polygon/buffer (upstream tileFacts.safe); inWilderness is
// PvP ground that is not safe. The duel-arena arm of
// needsPvpOverlay has no Go boundary source (named gap).
func (s *state) wildFactsOf(loc game.Location) wildTileFacts {
	facts := wildTileFacts{loc: loc, level: s.wildLevelAt(loc.X, loc.Y)}
	feroxSafe := s.feroxSafeLocation(loc)
	if wild := s.wilderness(); wild != nil {
		facts.safeBuilding = wild.IsInSafeBuilding(loc)
		facts.pvpArea = wild.IsPvpArea(loc)
		facts.safe = facts.safeBuilding || feroxSafe ||
			(facts.pvpArea && !wild.IsInLocation(loc))
		if wild.IsMulti(loc.X, loc.Y, loc.Z) {
			facts.multiIcon = 1
		}
	} else {
		facts.safe = feroxSafe
	}
	facts.inWilderness = facts.pvpArea && !facts.safe
	facts.pvpOverlay = facts.pvpArea
	return facts
}

// wildIsInWilderness is isInWilderness (level or PvP ground).
func (s *state) wildIsInWilderness(p *game.Player) bool {
	if p == nil {
		return false
	}
	return s.wildFactsOf(p.Location()).inWilderness
}

type wildOverlayState struct {
	iconsSet, iconsVisible bool
	safeSet, safeVisible   bool
	levelSet, levelVisible bool
	wildSet                bool
	wildValue              int
	layoutSet              bool
	layoutState            int
}

// wildOverlayOf returns (creating) the per-player overlay sync
// state (upstream's last* WeakMaps).
func wildOverlayOf(p *game.Player) *wildOverlayState {
	b4.mu.Lock()
	defer b4.mu.Unlock()
	st := b4.overlay[p]
	if st == nil {
		st = &wildOverlayState{}
		b4.overlay[p] = st
	}
	return st
}

// wildMapFlags is mapFlags: the "world:map-flags" request other
// plugins add bits to (the PvP-world bit has no Go source).
func (s *state) wildMapFlags(p *game.Player) int {
	request := map[string]any{"player": p, "flags": 0}
	s.emitEvent("world:map-flags", request)
	flags, _ := request["flags"].(int)
	return flags
}

// wildMountPvpIcons is mountPvpIcons.
func (s *state) wildMountPvpIcons(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	snd := feroxSenderOf(p)
	if snd == nil {
		return
	}
	snd.SendVarp(wildVarpMapFlags, s.wildMapFlags(p))
	snd.SendSubInterface(wildPvpIconsTargetUID, wildPvpIconsInterface, 1)
	// The cache leaves the safe badge visible by default.
	snd.SendInterfaceDisplayState(wildPvpSafeUID, true)
	st := wildOverlayOf(p)
	st.iconsSet, st.safeSet, st.levelSet = false, false, false
	facts := s.wildFactsOf(p.Location())
	s.wildSyncOverlay(p, facts)
	if facts.pvpArea {
		s.wildSyncPvpLayout(p, facts, true)
	}
}

// wildSyncOverlay is syncOverlay: block, crossed skull and
// level row reconverge together.
func (s *state) wildSyncOverlay(p *game.Player, facts wildTileFacts) {
	if p == nil || p.IsBot {
		return
	}
	snd := feroxSenderOf(p)
	if snd == nil {
		return
	}
	st := wildOverlayOf(p)
	if !st.iconsSet || st.iconsVisible != facts.pvpOverlay {
		st.iconsSet, st.iconsVisible = true, facts.pvpOverlay
		snd.SendInterfaceDisplayState(wildPvpIconsUID, !facts.pvpOverlay)
	}
	if !st.safeSet || st.safeVisible != facts.safe {
		st.safeSet, st.safeVisible = true, facts.safe
		snd.SendInterfaceDisplayState(wildPvpSafeUID, !facts.safe)
	}
	levelled := facts.level > 0
	if !st.levelSet || st.levelVisible != levelled {
		st.levelSet, st.levelVisible = true, levelled
		snd.SendInterfaceDisplayState(wildPvpLevelUID, !levelled)
	}
}

func (s *state) wildSyncWildernessState(p *game.Player, inWilderness bool) {
	value := 0
	if inWilderness {
		value = 1
	}
	st := wildOverlayOf(p)
	if st.wildSet && st.wildValue == value {
		return
	}
	st.wildSet, st.wildValue = true, value
	sendVarbit(p, wildVarbitInWilderness, value)
}

// wildSyncPvpLayout is syncPvpLayout: scripts 386/388 paint the
// level and range from the client's own coordinates.
func (s *state) wildSyncPvpLayout(p *game.Player, facts wildTileFacts, force bool) {
	combat := 0
	if skills := p.Skills(); skills != nil {
		combat = skills.CombatLevel()
	}
	packed := (facts.level << 16) | (combat << 1) | facts.multiIcon
	st := wildOverlayOf(p)
	if !force && st.layoutSet && st.layoutState == packed {
		return
	}
	st.layoutSet, st.layoutState = true, packed
	snd := feroxSenderOf(p)
	if snd == nil {
		return
	}
	snd.SendVarp(wildVarpMapFlags, s.wildMapFlags(p))
	snd.SendClientScript(wildPvpLayoutScript)
	snd.SendClientScript(wildPvpLevelScript, game.ClientScriptInt(wildPvpLevelUID))
}

// wildRefreshUI is refreshWildernessUi. The stored wilderness
// level and multi icon have no Go fields to maintain (the
// AreaManager owns the multi icon; the level is tile-derived).
func (s *state) wildRefreshUI(p *game.Player, facts wildTileFacts, inWilderness bool) {
	if p == nil || p.IsBot {
		return
	}
	s.wildSyncOverlay(p, facts)
	if inWilderness {
		s.wildSyncWildernessState(p, true)
		if snd := feroxSenderOf(p); snd != nil {
			snd.SendPlayerOption(2, "Attack", true)
		}
		s.wildSyncPvpLayout(p, facts, false)
		return
	}
	s.wildSyncWildernessState(p, false)
	wildOverlayOf(p).layoutSet = false
	if snd := feroxSenderOf(p); snd != nil {
		snd.SendPlayerOption(2, "null", true)
	}
}

// wildProcessPlayer is processPlayer: tile-change edges drive
// entry/exit; standing still only re-checks the layout.
func (s *state) wildProcessPlayer(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	// The FFA arena's own overlay owns these widgets; upstream
	// the wilderness area never processes a player whose area
	// is the arena.
	if ffaInArena(p.Location()) {
		return
	}
	b4.mu.Lock()
	previous, hadPrevious := b4.wildTiles[p]
	b4.mu.Unlock()
	if hadPrevious && previous.loc == p.Location() {
		facts := previous
		if previous.inWilderness {
			s.wildSyncPvpLayout(p, facts, false)
		}
		return
	}
	facts := s.wildFactsOf(p.Location())
	wasInWilderness := hadPrevious && previous.inWilderness
	if facts.inWilderness {
		s.wildRefreshUI(p, facts, true)
		if !wasInWilderness {
			s.wildMountPvpIcons(p)
			s.emitEvent("persistence:save", map[string]any{
				"player": p, "reason": "wilderness-entry",
			})
		}
	} else {
		s.wildSyncOverlay(p, facts)
		if wasInWilderness {
			s.wildRefreshUI(p, facts, false)
		} else {
			s.wildSyncWildernessState(p, false)
			wildOverlayOf(p).layoutSet = false
		}
	}
	b4.mu.Lock()
	b4.wildTiles[p] = facts
	b4.mu.Unlock()
}

// wildPlayerLeft is playerLeft (area postLeave): judged off the
// area, not the tile.
func (s *state) wildPlayerLeft(p *game.Player, logout bool) {
	if p == nil || p.IsBot {
		return
	}
	b4.mu.Lock()
	previous, hadPrevious := b4.wildTiles[p]
	delete(b4.wildTiles, p)
	b4.mu.Unlock()
	if logout {
		return
	}
	off := wildTileFacts{}
	s.wildSyncOverlay(p, off)
	if hadPrevious && previous.inWilderness {
		s.wildRefreshUI(p, off, false)
	} else {
		s.wildSyncWildernessState(p, false)
		wildOverlayOf(p).layoutSet = false
	}
}

// wildLogin is onPlayerLogin: mount now and again once the
// client has built its gameframe.
func (s *state) wildLogin(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	s.feroxLater(p, wildMountRetryTicks, func() { s.wildMountPvpIcons(p) })
	facts := s.wildFactsOf(p.Location())
	b4.mu.Lock()
	b4.wildTiles[p] = facts
	b4.mu.Unlock()
	s.wildRefreshUI(p, facts, facts.inWilderness)
	s.wildMountPvpIcons(p)
}

// wildDisconnect is onPlayerDisconnect: drop every cache.
func (s *state) wildDisconnect(p *game.Player) {
	if p == nil {
		return
	}
	b4.mu.Lock()
	delete(b4.wildTiles, p)
	delete(b4.overlay, p)
	delete(b4.busyHeld, p)
	delete(b4.enclaveLast, p)
	delete(b4.ffaSkulls, p)
	delete(b4.ffaSafeNotice, p)
	delete(b4.wornCape, p)
	delete(b4.capeSeen, p)
	delete(b4.demonicCountdown, p)
	delete(b4.fountainLit, p)
	b4.mu.Unlock()
}

// wildCanTeleport is canTeleport. The engine's CheckTeleportReqs
// level check fires before any area/plugin answer with its own
// one line, so these two lines are shadowed in the spell path
// (named gap); the rule still answers area hooks and the
// wilderness:rules request faithfully.
func (s *state) wildCanTeleport(p *game.Player, limit int) *bool {
	if p == nil || !s.wildIsInWilderness(p) {
		return nil
	}
	if limit == 0 {
		limit = wildTeleportBlockLevel
	}
	level := s.wildLevelAt(p.Location().X, p.Location().Y)
	developer := game.TeleportRightsSource != nil &&
		game.TeleportRightsSource(p) == game.RightsDeveloper
	if level > limit && !developer {
		p.SendMessage("Teleport spells are blocked in this level of Wilderness.")
		p.SendMessage("You must be below level " + itoa(limit) +
			" of Wilderness to use teleportation spells.")
		return boolPtr(false)
	}
	return nil
}

// wildNpcAggressionTolerance is npcAggressionTolerance.
func (s *state) wildNpcAggressionTolerance(p *game.Player) *bool {
	if p != nil && s.wildIsInWilderness(p) {
		return boolPtr(true)
	}
	return nil
}

// WildernessRules is the "wilderness:rules" answer: the rules an
// area on PvP ground runs first (boss caves). CanAttack is nil
// by design — the global wilderness canAttack hook
// (internal/content/wilderness) is consulted after area hooks,
// so an area returning it preserves upstream's outcome.
type WildernessRules struct {
	Process                func(p *game.Player)
	PostEnter              func(p *game.Player)
	PostLeave              func(p *game.Player, logout bool)
	CanAttack              func(attacker, target *game.Player) *bool
	CanTeleport            func(p *game.Player, limit int) *bool
	NpcAggressionTolerance func(p *game.Player) *bool
}

// WildernessRulesRequest is the "wilderness:rules" payload.
type WildernessRulesRequest struct {
	Rules *WildernessRules
}

func (s *state) wildAnswerRules(payload any) {
	rules := &WildernessRules{
		Process:                s.wildProcessPlayer,
		PostEnter:              s.wildProcessPlayer,
		PostLeave:              s.wildPlayerLeft,
		CanTeleport:            s.wildCanTeleport,
		NpcAggressionTolerance: s.wildNpcAggressionTolerance,
	}
	switch request := payload.(type) {
	case *WildernessRulesRequest:
		if request != nil {
			request.Rules = rules
		}
	case map[string]any:
		request["rules"] = rules
	}
}

// ----------------------------------------------------------------
// Webs (Wilderness.plugin.js web slashing)

const (
	webObjectID        = 733 // web
	webSlashedObjectID = 734 // slashed web
	webKnifeAnimation  = 911 // human_knife_chop
	webSlashSound      = 2500
	webSlashedDelay    = 2
	webRegrowTicks     = 99
	webSlashMessage    = "You slash the web apart."
	webFailMessage     = "You fail to cut through it."
	webNoBladeMessage  = "Only a sharp blade can cut through this sticky web."
	webWadeAnimation   = 11511 // human_aranea_boots_wade
	webWadeCycles      = 30
)

// Aranea boots ids (ItemIdentifiers ARANEA_BOOTS.._5).
var webAraneaBootsIDs = map[int]bool{
	29806: true, 29807: true, 29808: true, 33202: true, 33203: true,
}

var webWildernessSwordPattern = regexp.MustCompile(`^Wilderness sword [1-4]$`)

// webItemName reads an item's definition name: the player's
// definition source first, then the cache definitions.
func (s *state) webItemName(p *game.Player, id int) string {
	if p != nil {
		if name := p.ItemName(id); name != "" {
			return name
		}
	}
	if s.defs != nil {
		if def := s.defs.GetItem(id); def != nil {
			return def.Name
		}
	}
	return ""
}

// webCutChance is webCutChance: the item's own slash bonus, not
// total equipment bonuses. Bonuses read the cache item params
// (definition.BonusesFromParams, slash at index 1); without
// cache definitions only the name rules (knife, Wilderness
// sword) answer — the graceful NoCache degradation.
func (s *state) webCutChance(p *game.Player, id int) float64 {
	if id <= 0 {
		return 0
	}
	if p != nil && p.ItemDefinitions() != nil && p.ItemDefinitions().IsNoted(id) {
		return 0
	}
	name := s.webItemName(p, id)
	if name == "Knife" {
		return 0.5
	}
	slot := -1
	if p != nil && p.ItemDefinitions() != nil {
		slot = p.ItemDefinitions().EquipmentSlot(id)
	} else if s.defs != nil {
		if def := s.defs.GetItem(id); def != nil {
			slot = def.WearPos
		}
	}
	if slot != game.WeaponSlot {
		return 0
	}
	if webWildernessSwordPattern.MatchString(name) {
		return 1
	}
	slash := 0.0
	if s.defs != nil {
		if def := s.defs.GetItem(id); def != nil {
			if bonuses, ok := definition.BonusesFromParams(def.Params); ok && len(bonuses) > 1 {
				slash = bonuses[1] // BonusManager.ATTACK_SLASH
			}
		}
	}
	if slash <= 0 {
		return 0
	}
	floor := 0.2
	if p != nil && p.ItemDefinitions() != nil {
		if src, ok := p.ItemDefinitions().(game.WeaponInfoSource); ok {
			iface := src.WeaponInterfaceName(id)
			if iface == "SCIMITAR" || iface == "LONGSWORD" {
				floor = 0.5
			}
		}
	}
	chance := slash / 100
	if chance < floor {
		chance = floor
	}
	if chance > 1 {
		chance = 1
	}
	return chance
}

type webTool struct {
	id     int
	chance float64
}

// webBestTool is webTool: the used item, else wielded weapon
// then inventory, best chance wins.
func (s *state) webBestTool(p *game.Player, usedID int, hasUsed bool) (webTool, bool) {
	var candidates []int
	if hasUsed {
		candidates = []int{usedID}
	} else {
		if eq := p.Equipment(); eq != nil {
			candidates = append(candidates, eq.ItemAt(game.WeaponSlot).ID())
		}
		if inv := p.Inventory(); inv != nil {
			for _, item := range inv.Items() {
				candidates = append(candidates, item.ID())
			}
		}
	}
	best := webTool{}
	for _, id := range candidates {
		if chance := s.webCutChance(p, id); chance > best.chance {
			best = webTool{id: id, chance: chance}
		}
	}
	return best, best.chance > 0
}

func webWearsAraneaBoots(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	return webAraneaBootsIDs[p.Equipment().ItemAt(game.FeetSlot).ID()]
}

// webSlashAnimation is webSlashAnimation: a knife chops, a
// weapon swings its own slash animation (the fight-type table
// fallback has no per-item Go seam; knife chop stands in).
func (s *state) webSlashAnimation(p *game.Player, id int) int {
	if s.webItemName(p, id) == "Knife" {
		return webKnifeAnimation
	}
	if p != nil && p.ItemDefinitions() != nil {
		if src, ok := p.ItemDefinitions().(game.WeaponInfoSource); ok {
			if anim := src.WeaponAttackAnim(id, "slash"); anim > 0 {
				return anim
			}
		}
	}
	return webKnifeAnimation
}

// webWadeThrough is wadeThroughWeb: off the web's tile across
// its edge for a wall web, otherwise onto the web's tile.
func (s *state) webWadeThrough(p *game.Player, object plugins.GameObject) {
	from := p.Location()
	web := object.Location()
	to := web
	if from.X == web.X && from.Y == web.Y {
		if object.Type() > 3 {
			return
		}
		edges := [4][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}
		edge := edges[object.Face()&3]
		to = game.Location{X: web.X + edge[0], Y: web.Y + edge[1], Z: web.Z}
	}
	dx, dy := to.X-from.X, to.Y-from.Y
	if dx == 0 && dy == 0 {
		return
	}
	direction := 3
	switch {
	case dy > 0:
		direction = 0
	case dx > 0:
		direction = 1
	case dy < 0:
		direction = 2
	}
	task := game.NewForceMovementTask(p, 1, &game.ForceMovement{
		Start:        from,
		Delta:        game.Location{X: dx, Y: dy},
		Speed:        0,
		ReverseSpeed: webWadeCycles,
		Direction:    direction,
		Animation:    webWadeAnimation,
	})
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(task.Task())
	}
}

func webKey(loc game.Location) string {
	return itoa(loc.X) + "," + itoa(loc.Y) + "," + itoa(loc.Z)
}

// webTurnSlashed is turnWebSlashed + regrowWeb: swap in the
// slashed web, grow back 99 ticks later.
func (s *state) webTurnSlashed(object plugins.GameObject, key string) {
	b4.mu.Lock()
	delete(b4.websSlashing, key)
	b4.mu.Unlock()
	objects := s.objectManager()
	if objects == nil {
		return
	}
	loc := object.Location()
	web := objects.Get(webObjectID, loc)
	if web == nil {
		return
	}
	slashed := game.NewGameObject(webSlashedObjectID, loc, object.Type(), object.Face(), nil)
	objects.Deregister(web, true)
	objects.Register(slashed, true)
	s.after(webRegrowTicks, func() {
		if current := objects.Get(webSlashedObjectID, loc); current != nil {
			objects.Deregister(current, true)
		}
		objects.Register(web, true)
	})
}

// webSlash is slashWeb. usedID/hasUsed carry the item-on-object
// form; the plain Slash option passes hasUsed=false.
func (s *state) webSlash(p *game.Player, object plugins.GameObject, objectID, usedID int, hasUsed bool) bool {
	if objectID != webObjectID || p == nil || object == nil {
		return false
	}
	key := webKey(object.Location())
	b4.mu.Lock()
	beingSlashed := b4.websSlashing[key]
	b4.mu.Unlock()
	if p.Busy() || beingSlashed {
		return true
	}
	if objects := s.objectManager(); objects != nil &&
		objects.Get(webObjectID, object.Location()) == nil {
		return true
	}
	if !hasUsed && webWearsAraneaBoots(p) {
		s.webWadeThrough(p, object)
		return true
	}
	tool, ok := s.webBestTool(p, usedID, hasUsed)
	if !ok {
		p.SendMessage(webNoBladeMessage)
		return true
	}
	p.PerformAnimation(s.webSlashAnimation(p, tool.id), 0)
	if snd := feroxSenderOf(p); snd != nil {
		snd.SendSoundEffect(webSlashSound, 1, 15, 255)
	}
	if s.rand() >= tool.chance {
		p.SendMessage(webFailMessage)
		return true
	}
	p.SendMessage(webSlashMessage)
	b4.mu.Lock()
	b4.websSlashing[key] = true
	b4.mu.Unlock()
	s.after(webSlashedDelay, func() { s.webTurnSlashed(object, key) })
	return true
}

// ----------------------------------------------------------------
// Wilderness Statistics (wilderness/Statistics.Wilderness.js)

const (
	wildStatsShowKDAttr = "wilderness-statistics:show-kd"
	wildStatsKillsAttr  = "wilderness-statistics:kills"
	wildStatsDeathsAttr = "wilderness-statistics:deaths"
	wildStatsShowKDVB   = 4143
	wildStatsKillsVB    = 8376
	wildStatsDeathsVB   = 8375
	wildStatsMaxCount   = 0x7fffffff
)

func (s *state) wildStatsSync(p *game.Player) {
	sendVarbit(p, wildStatsKillsVB, attrInt(p, wildStatsKillsAttr))
	sendVarbit(p, wildStatsDeathsVB, attrInt(p, wildStatsDeathsAttr))
	value := 0
	if attrBool(p, wildStatsShowKDAttr) {
		value = 1
	}
	sendVarbit(p, wildStatsShowKDVB, value)
}

func (s *state) wildStatsToggle(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	p.SetAttribute(wildStatsShowKDAttr, !attrBool(p, wildStatsShowKDAttr))
	s.wildStatsSync(p)
	return true
}

// wildStatsRecordDefeat is recordDefeat (onPlayerDefeated).
func (s *state) wildStatsRecordDefeat(event *plugins.PlayerDefeatedEvent) {
	if event == nil || event.Killer == nil || event.Victim == nil {
		return
	}
	killer, victim := event.Killer, event.Victim
	if killer == victim || killer.IsBot || victim.IsBot {
		return
	}
	at := victim.Location()
	if s.wildLevelAt(at.X, at.Y) <= 0 || !s.wildIsInWilderness(victim) {
		return
	}
	kills := attrInt(killer, wildStatsKillsAttr) + 1
	if kills > wildStatsMaxCount {
		kills = wildStatsMaxCount
	}
	deaths := attrInt(victim, wildStatsDeathsAttr) + 1
	if deaths > wildStatsMaxCount {
		deaths = wildStatsMaxCount
	}
	killer.SetAttribute(wildStatsKillsAttr, kills)
	victim.SetAttribute(wildStatsDeathsAttr, deaths)
	s.wildStatsSync(killer)
	s.wildStatsSync(victim)
}

// ----------------------------------------------------------------
// Wilderness Diary (wilderness/Diary.Wilderness.js). These tasks
// have no producer in achievementdiaries (its wilderness.go
// lists them as uncredited); this is their producer, emitting
// "diary:task" in the map shape that package reads.

const wildDiaryKey = "wilderness"

func (s *state) wildDiaryDone(p *game.Player, task string) {
	s.emitEvent("diary:task", map[string]any{
		"player": p, "diary": wildDiaryKey, "task": task,
	})
}

// wildDiaryLevelAt is Diary's inWilderness: levelAt alone.
func (s *state) wildDiaryInWilderness(loc game.Location) bool {
	return s.wildLevelAt(loc.X, loc.Y) > 0
}

type wildDiaryKill struct {
	name string
	task string
	wild bool
}

var wildDiaryKills = []wildDiaryKill{
	{"Mammoth", "kill-a-mammoth-in-the-wilderness", true},
	{"Green dragon", "kill-a-green-dragon", true},
	{"Ankou", "kill-an-ankou-in-the-wilderness", true},
	{"Chaos Elemental", "kill-the-chaos-elemental", false},
	{"Lava dragon", "kill-a-lava-dragon", false},
}

func (s *state) wildDiaryNpcKilled(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	name := ""
	if named, ok := event.NPC.Definition().(interface{ Name() string }); ok {
		name = named.Name()
	}
	for _, kill := range wildDiaryKills {
		if kill.name != name {
			continue
		}
		if !kill.wild || s.wildDiaryInWilderness(event.NPC.Location()) {
			s.wildDiaryDone(event.Killer, kill.task)
		}
		return
	}
}

// Item ids (ItemIdentifiers): iron/mithril ore, raw lava eel,
// red spiders' eggs, earth/air orbs; NPC id black salamander.
const (
	wildDiaryIronOreID     = 440
	wildDiaryMithrilOreID  = 447
	wildDiaryRawLavaEelID  = 2148
	wildDiaryEggsID        = 223
	wildDiaryEarthOrbID    = 575
	wildDiaryAirOrbID      = 573
	wildDiarySalamanderNPC = 2905
	wildDiaryEggsAttr      = "wilderness-diary:red-spiders-eggs"
	wildDiaryEggsCount     = 5
)

func (s *state) wildDiaryOreMined(payload any) {
	p := batch4bPayloadPlayer(payload)
	itemID, _ := batch4bPayloadInt(payload, "ItemID")
	if p == nil || !s.wildDiaryInWilderness(p.Location()) {
		return
	}
	switch itemID {
	case wildDiaryIronOreID:
		s.wildDiaryDone(p, "mine-some-iron-ore-in-the-wilderness")
	case wildDiaryMithrilOreID:
		s.wildDiaryDone(p, "mine-some-mithril-ore-in-the-wilderness")
	}
}

func (s *state) wildDiaryFished(payload any) {
	p := batch4bPayloadPlayer(payload)
	itemID, _ := batch4bPayloadInt(payload, "ItemID")
	if p != nil && itemID == wildDiaryRawLavaEelID &&
		s.wildDiaryInWilderness(p.Location()) {
		s.wildDiaryDone(p, "fish-some-raw-lava-eel-in-the-wilderness")
	}
}

func (s *state) wildDiaryCaught(payload any) {
	p := batch4bPayloadPlayer(payload)
	npcID, _ := batch4bPayloadInt(payload, "NpcId")
	if npcID == 0 {
		npcID, _ = batch4bPayloadInt(payload, "NPCID")
	}
	if p != nil && npcID == wildDiarySalamanderNPC &&
		s.wildDiaryInWilderness(p.Location()) {
		s.wildDiaryDone(p, "catch-a-black-salamander-in-the-wilderness")
	}
}

func (s *state) wildDiaryTeleported(payload any) {
	p := batch4bPayloadPlayer(payload)
	name, _ := batch4bPayloadString(payload, "Name")
	if p != nil && name == "ghorrock teleport" {
		s.wildDiaryDone(p, "teleport-to-ghorrock")
	}
}

// wildDiaryItemTaken is itemTaken: 5 red spiders' eggs picked
// up on a Wilderness tile (brought-in eggs count when dropped
// and re-picked, so every pickup there counts).
func (s *state) wildDiaryItemTaken(payload any) {
	p := batch4bPayloadPlayer(payload)
	itemID, _ := batch4bPayloadInt(payload, "ItemID")
	amount, _ := batch4bPayloadInt(payload, "Amount")
	if p == nil || itemID != wildDiaryEggsID {
		return
	}
	at, ok := batch4bGroundItemPosition(payload)
	if !ok || !s.wildDiaryInWilderness(at) {
		return
	}
	previous := attrInt(p, wildDiaryEggsAttr)
	collected := previous + amount
	if collected > wildDiaryEggsCount {
		collected = wildDiaryEggsCount
	}
	p.SetAttribute(wildDiaryEggsAttr, collected)
	if collected >= wildDiaryEggsCount {
		s.wildDiaryDone(p, "collect-5-red-spiders-eggs-from-the-wilderness")
		return
	}
	if collected > previous {
		s.emitEvent("diary:task-progressed", map[string]any{
			"player": p, "diary": wildDiaryKey,
			"task": "collect-5-red-spiders-eggs-from-the-wilderness",
		})
	}
	p.SendMessage("You have collected " + itoa(collected) + " of " +
		itoa(wildDiaryEggsCount) + " Red spiders' eggs from the Wilderness.")
}

// wildDiaryCrafted is crafted: charge earth/air orb, credited
// on "crafting:made" outside a private area.
func (s *state) wildDiaryCrafted(payload any) {
	p := batch4bPayloadPlayer(payload)
	itemID, _ := batch4bPayloadInt(payload, "ItemID")
	if p == nil || p.PrivateArea() != nil {
		return
	}
	switch itemID {
	case wildDiaryEarthOrbID:
		s.wildDiaryDone(p, "charge-an-earth-orb")
	case wildDiaryAirOrbID:
		s.wildDiaryDone(p, "charge-an-air-orb")
	}
}

// Team capes: "Team-<n> cape" / "Team cape zero|x|i" by name
// (upstream builds the id set from ItemIdentifiers keys).
var wildDiaryTeamCapePattern = regexp.MustCompile(`^(Team-\d+ cape|Team cape (zero|x|i))$`)

func (s *state) wildDiaryCapeOf(p *game.Player) int {
	if p == nil || p.Equipment() == nil {
		return -1
	}
	return p.Equipment().ItemAt(game.CapeSlot).ID()
}

func (s *state) wildDiaryCapeSeen(p *game.Player) {
	if p == nil {
		return
	}
	b4.mu.Lock()
	b4.wornCape[p] = s.wildDiaryCapeOf(p)
	b4.capeSeen[p] = true
	b4.mu.Unlock()
}

// wildDiaryEquipmentChanged is equipmentChanged: entering with
// one already equipped does not count; equipping in the
// Wilderness does.
func (s *state) wildDiaryEquipmentChanged(payload any) {
	p := batch4bPayloadPlayer(payload)
	if p == nil {
		return
	}
	cape := s.wildDiaryCapeOf(p)
	b4.mu.Lock()
	before, seen := b4.wornCape[p]
	b4.wornCape[p] = cape
	b4.capeSeen[p] = true
	b4.mu.Unlock()
	if !seen || before == cape {
		return
	}
	if !wildDiaryTeamCapePattern.MatchString(s.webItemName(p, cape)) {
		return
	}
	if s.wildDiaryInWilderness(p.Location()) {
		s.wildDiaryDone(p, "equip-any-team-cape-in-the-wilderness")
	}
}

// ----------------------------------------------------------------
// Fountain of Rune (wilderness/FountainOfRune.Wilderness.js).
// Jewellery recharge at the fountain already lives in
// internal/content/jewellery; this is the rune-free area half.

const (
	fountainMaxRange     = 10
	fountainActiveVarbit = 4145 // fountain_of_rune_active
	fountainBoxMinX      = 3350
	fountainBoxMaxX      = 3400
	fountainBoxMinY      = 3870
	fountainBoxMaxY      = 3915
	fountainLowAlchemyID = 1162 // EffectSpells.LOW_ALCHEMY spellId
)

// Fountain loc ids (ObjectIdentifiers FOUNTAIN_OF_RUNE/_2: the
// desktop/mobile transform children a player sees).
var fountainObjectIDs = map[int]bool{31941: true, 31942: true}

func (s *state) fountainIsFountain(id int) bool {
	if fountainObjectIDs[id] {
		return true
	}
	if s.defs == nil {
		return false
	}
	def := s.defs.GetObject(id)
	if def == nil {
		return false
	}
	for _, child := range def.Transforms {
		if fountainObjectIDs[child] {
			return true
		}
	}
	return def.Name == "Fountain of Rune"
}

// fountainObjects is getFountainObjects: scan the ruin box's
// map locs once; leave the cache unset while empty (scenery
// may not have loaded when a player first arrives).
func (s *state) fountainObjects() []game.Location {
	b4.mu.Lock()
	if b4.fountainFound {
		locs := append([]game.Location(nil), b4.fountainLocs...)
		b4.mu.Unlock()
		return locs
	}
	b4.mu.Unlock()
	objects := s.objectManager()
	if objects == nil {
		return nil
	}
	var found []game.Location
	for x := fountainBoxMinX; x <= fountainBoxMaxX; x++ {
		for y := fountainBoxMinY; y <= fountainBoxMaxY; y++ {
			loc := game.Location{X: x, Y: y, Z: 0}
			for _, obj := range objects.MapObjectsAt(loc) {
				if obj != nil && s.fountainIsFountain(obj.ID()) {
					found = append(found, loc)
				}
			}
		}
	}
	if len(found) > 0 {
		b4.mu.Lock()
		b4.fountainLocs, b4.fountainFound = found, true
		b4.mu.Unlock()
	}
	return found
}

// fountainHasAccess is hasFountainRuneAccess: members world,
// in the box, within range of a fountain loc with projectile
// line of sight. (Upstream's 1-tick access cache is dropped:
// the box check keeps the scan off the hot path.)
func (s *state) fountainHasAccess(p *game.Player) bool {
	if p == nil || p.PrivateArea() != nil || !s.membersWorld() {
		return false
	}
	loc := p.Location()
	if loc.Z != 0 || loc.X < fountainBoxMinX || loc.X > fountainBoxMaxX ||
		loc.Y < fountainBoxMinY || loc.Y > fountainBoxMaxY {
		return false
	}
	for _, fountain := range s.fountainObjects() {
		if max(abs(fountain.X-loc.X), abs(fountain.Y-loc.Y)) > fountainMaxRange {
			continue
		}
		if game.CanProjectileAttackBounds(loc, 1, 1, fountain, 1, 1) {
			return true
		}
	}
	return false
}

// fountainSyncSpellbook is syncSpellbook (onPlayerProcess).
func (s *state) fountainSyncSpellbook(p *game.Player) {
	if p == nil {
		return
	}
	active := s.fountainHasAccess(p)
	b4.mu.Lock()
	if b4.fountainLit[p] == active {
		b4.mu.Unlock()
		return
	}
	b4.fountainLit[p] = active
	b4.mu.Unlock()
	value := 0
	if active {
		value = 1
	}
	sendVarbit(p, fountainActiveVarbit, value)
}

func (s *state) fountainBypassRunes(event *plugins.SpellRuneBypassEvent) {
	if event != nil && event.Player != nil && s.fountainHasAccess(event.Player) {
		event.Bypass = boolPtr(true)
	}
}

// fountainBlockMagicXP is blockMagicExperience.
func (s *state) fountainBlockMagicXP(event *plugins.CanGainExperienceEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.Skill == game.SkillMagic && s.fountainHasAccess(event.Player) {
		event.Allow = boolPtr(false)
	}
}

// fountainAlchemyPayment is noAlchemyExperience
// ("magic:alchemy-payment": Experience zeroed at the fountain).
func (s *state) fountainAlchemyPayment(payload any) {
	p := batch4bPayloadPlayer(payload)
	if p == nil || !s.fountainHasAccess(p) {
		return
	}
	batch4bSetPayloadInt(payload, "Experience", 0)
}

// fountainAlchemyCompleted is lowAlchemyAtFountain.
func (s *state) fountainAlchemyCompleted(payload any) {
	p := batch4bPayloadPlayer(payload)
	spellID, _ := batch4bPayloadInt(payload, "SpellID")
	if p != nil && spellID == fountainLowAlchemyID && s.fountainHasAccess(p) {
		s.wildDiaryDone(p, "cast-low-alchemy-at-the-fountain-of-rune")
	}
}

// ----------------------------------------------------------------
// Demonic Ruins (wilderness/DemonicRuins.Wilderness.js)

const (
	demonicMinX, demonicMaxX = 3282, 3305
	demonicMinY, demonicMaxY = 3873, 3904
	demonicRestoreTicks      = 5
	demonicRestoreMessage    = "A dark and ancient energy is emitted from the ruins granting you faster prayer restoration."
	demonicDiaryTask         = "restore-some-prayer-points-at-the-demonic-ruins"
)

func demonicInArea(loc game.Location) bool {
	return loc.Z == 0 && loc.X >= demonicMinX && loc.X <= demonicMaxX &&
		loc.Y >= demonicMinY && loc.Y <= demonicMaxY
}

// demonicEnter is enterRuins. The restore clock is a
// per-player countdown advanced by the area process (upstream
// reads World.getProcessCycle, which Go does not export; the
// area processes each member once per tick, so the count is
// the same 5 ticks).
func (s *state) demonicEnter(p *game.Player) {
	p.SendMessage(demonicRestoreMessage)
	b4.mu.Lock()
	b4.demonicCountdown[p] = demonicRestoreTicks
	b4.mu.Unlock()
}

func (s *state) demonicLeave(p *game.Player) {
	if p == nil {
		return
	}
	b4.mu.Lock()
	delete(b4.demonicCountdown, p)
	delete(b4.fountainLit, p)
	b4.mu.Unlock()
}

// demonicProcess is processRuins (the area ProcessHook body).
func (s *state) demonicProcess(p *game.Player) {
	s.wildProcessPlayer(p)
	if p == nil {
		return
	}
	if p.PrivateArea() != nil {
		s.demonicLeave(p)
		return
	}
	b4.mu.Lock()
	remaining, present := b4.demonicCountdown[p]
	if present {
		remaining--
		if remaining <= 0 {
			b4.demonicCountdown[p] = demonicRestoreTicks
		} else {
			b4.demonicCountdown[p] = remaining
		}
	}
	b4.mu.Unlock()
	if !present {
		s.demonicEnter(p)
		return
	}
	if remaining > 0 {
		return
	}
	skills := p.Skills()
	if skills == nil {
		return
	}
	prayer := skills.CurrentLevel(game.SkillPrayer)
	if prayer >= skills.MaxLevel(game.SkillPrayer) {
		return
	}
	skills.SetCurrentLevels(game.SkillPrayer, prayer+1)
	skills.UpdateSkill(game.SkillPrayer)
	s.wildDiaryDone(p, demonicDiaryTask)
}

// demonicArea is createRuinsArea.
func (s *state) demonicArea() *game.Area {
	area := game.NewArea("DemonicRuinsArea", []game.Boundary{
		game.NewBoundary(demonicMinX, demonicMaxX, demonicMinY, demonicMaxY, 0),
	})
	area.PostEnterHook = func(actor game.AreaActor) {
		p := actorPlayer(actor)
		if p == nil {
			return
		}
		s.wildProcessPlayer(p)
		s.demonicEnter(p)
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		p := actorPlayer(actor)
		if p == nil {
			return
		}
		s.wildPlayerLeft(p, logout)
		s.demonicLeave(p)
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if p := actorPlayer(actor); p != nil {
			s.demonicProcess(p)
		}
	}
	area.CanTeleportHook = func(p *game.Player, limit int, destination any) *bool {
		return s.wildCanTeleport(p, limit)
	}
	area.NpcAggressionToleranceHook = func(p *game.Player, npc *game.NPC) *bool {
		return s.wildNpcAggressionTolerance(p)
	}
	return area
}

// ----------------------------------------------------------------
// payload reading (custom events arrive as per-package structs
// or maps; read fields by reflection / key, case-insensitive —
// the achievementdiaries payload precedent)

func batch4bPayloadField(payload any, name string) (any, bool) {
	if payload == nil {
		return nil, false
	}
	if m, ok := payload.(map[string]any); ok {
		for key, value := range m {
			if strings.EqualFold(key, name) {
				return value, true
			}
		}
		return nil, false
	}
	v := reflect.ValueOf(payload)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil, false
	}
	field := v.FieldByNameFunc(func(fieldName string) bool {
		return strings.EqualFold(fieldName, name)
	})
	if !field.IsValid() || !field.CanInterface() {
		return nil, false
	}
	return field.Interface(), true
}

func batch4bPayloadPlayer(payload any) *game.Player {
	value, ok := batch4bPayloadField(payload, "Player")
	if !ok {
		return nil
	}
	p, _ := value.(*game.Player)
	return p
}

func batch4bPayloadInt(payload any, name string) (int, bool) {
	value, ok := batch4bPayloadField(payload, name)
	if !ok {
		return 0, false
	}
	switch v := value.(type) {
	case int:
		return v, true
	case int32:
		return int(v), true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	case float32:
		return int(v), true
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int(rv.Uint()), true
	}
	return 0, false
}

func batch4bPayloadString(payload any, name string) (string, bool) {
	value, ok := batch4bPayloadField(payload, name)
	if !ok {
		return "", false
	}
	text, ok := value.(string)
	return text, ok
}

func batch4bSetPayloadInt(payload any, name string, value int) {
	if m, ok := payload.(map[string]any); ok {
		for key := range m {
			if strings.EqualFold(key, name) {
				m[key] = value
				return
			}
		}
		m[strings.ToLower(name[:1])+name[1:]] = value
		return
	}
	v := reflect.ValueOf(payload)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return
	}
	v = v.Elem()
	if v.Kind() != reflect.Struct {
		return
	}
	field := v.FieldByNameFunc(func(fieldName string) bool {
		return strings.EqualFold(fieldName, name)
	})
	if field.IsValid() && field.CanSet() && field.Kind() == reflect.Int {
		field.SetInt(int64(value))
	}
}

func batch4bGroundItemPosition(payload any) (game.Location, bool) {
	value, ok := batch4bPayloadField(payload, "GroundItem")
	if !ok || value == nil {
		return game.Location{}, false
	}
	if item, ok := value.(*game.ItemOnGround); ok && item != nil {
		return item.Position, true
	}
	if at, ok := batch4bPayloadField(value, "Position"); ok {
		if loc, ok := at.(game.Location); ok {
			return loc, true
		}
	}
	return game.Location{}, false
}

// batch4bSettingClicked reads a "settings:setting-clicked"
// payload (map from the Go settings producer, or a struct).
func batch4bSettingClicked(payload any) (*game.Player, int, func(), bool) {
	p := batch4bPayloadPlayer(payload)
	settingID, ok := batch4bPayloadInt(payload, "SettingId")
	if !ok {
		settingID, ok = batch4bPayloadInt(payload, "SettingID")
	}
	if !ok {
		return nil, 0, nil, false
	}
	markHandled := func() {
		if m, isMap := payload.(map[string]any); isMap {
			m["handled"] = true
			return
		}
		v := reflect.ValueOf(payload)
		if v.Kind() == reflect.Pointer && !v.IsNil() {
			field := v.Elem().FieldByName("Handled")
			if field.IsValid() && field.CanSet() && field.Kind() == reflect.Bool {
				field.SetBool(true)
			}
		}
	}
	return p, settingID, markHandled, true
}

// ----------------------------------------------------------------
// registration (parent integrates: plugins.Register both)

func attachFeroxEnclave(api *plugins.Api) {
	registerShared(api)
	// Random events are allowed inside the enclave.
	api.OnCustomEvent("random-events:eligibility", func(payload any) {
		p := batch4bPayloadPlayer(payload)
		if p == nil || !feroxInsideEnclave(p.Location()) {
			return
		}
		if m, ok := payload.(map[string]any); ok {
			if allowed, present := m["allowed"]; !present || allowed != false {
				m["allowed"] = true
			}
			return
		}
		// Struct form (shootingstars EligibilityRequest): set
		// Allowed unless already denied.
		v := reflect.ValueOf(payload)
		if v.Kind() == reflect.Pointer && !v.IsNil() {
			field := v.Elem().FieldByName("Allowed")
			if field.IsValid() && field.CanSet() &&
				field.Type() == reflect.TypeOf((*bool)(nil)) {
				if field.IsNil() || field.Elem().Bool() {
					yes := true
					field.Set(reflect.ValueOf(&yes))
				}
			}
		}
	})
	api.OnCustomEvent("interface:closed", shared.feroxChatboxClosed)
	// Barriers.
	api.PersistAttribute(feroxDontAskAttr, false)
	api.OnObjectFirstClick(feroxBarrierIDs, shared.feroxPassThrough)
	api.RegisterArea(shared.feroxEnclaveArea())
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event.Player != nil && attrBool(event.Player, feroxDontAskAttr) {
			sendVarbit(event.Player, feroxWarningVarbit, 1)
		}
	})
	api.OnCustomEvent("settings:setting-clicked", shared.feroxWarningSettingClicked)
	// Pool.
	api.OnObjectInteractionNamed("Pool of Refreshment",
		map[string]plugins.ObjectInteractionHandler{"Drink": shared.feroxPoolDrink})
	// Free-for-all arena.
	api.PersistAttribute(ffaInArenaAttr, false)
	api.PersistAttribute(ffaXPDisableAttr, false)
	api.RegisterArea(shared.ffaArena())
	api.OnObjectInteractionNamed("Free-for-all portal",
		map[string]plugins.ObjectInteractionHandler{
			"Enter":      shared.ffaEnter,
			"Disable-XP": shared.ffaToggleXP,
		})
	api.OnObjectInteractionNamed("Portal",
		map[string]plugins.ObjectInteractionHandler{"Exit": shared.ffaExit})
	api.OnObjectFirstClick([]int{ffaMysteriousID}, shared.ffaMysteriousPortal)
	api.OnCanGainExperience(shared.ffaBlockXP)
	api.OnCustomEvent("bounty-hunter:weapon-area", shared.ffaAllowBountyHunterWeapons)
	api.OnShouldDropItemsOnDeath(shared.ffaKeepItems)
	api.OnPlayerDeath(shared.ffaRespawn)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event.Player != nil && attrBool(event.Player, ffaXPDisableAttr) {
			sendVarbit(event.Player, ffaXPDisableVarbit, 1)
		}
	})
	api.OnCustomEvent("clan-wars:xp-setting", shared.ffaXPSetting)
	// Castle Wars portal + F2P return door.
	api.OnObjectInteractionNamed("Castle Wars portal",
		map[string]plugins.ObjectInteractionHandler{"Enter": shared.feroxCastleWarsEnter})
	api.OnCustomEvent("door:toggle", shared.feroxCastleWarsDoor)
}

var FeroxEnclavePlugin = plugins.Plugin{
	Name:        "FeroxEnclave",
	Description: "Ferox Enclave: its barriers and safe ground, the Pools of Refreshment and the Clan Wars free-for-all arena behind the white portal.",
	Register:    attachFeroxEnclave,
}

func attachWildernessRemainder(api *plugins.Api) {
	registerShared(api)
	// Statistics.
	api.PersistAttribute(wildStatsShowKDAttr, false)
	api.PersistAttribute(wildStatsKillsAttr, 0)
	api.PersistAttribute(wildStatsDeathsAttr, 0)
	api.OnObjectInteractionNamed("Wilderness Statistics",
		map[string]plugins.ObjectInteractionHandler{"Toggle K/D": shared.wildStatsToggle})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event.Player != nil {
			shared.wildStatsSync(event.Player)
		}
	})
	api.OnPlayerDefeated(shared.wildStatsRecordDefeat)
	// Diary.
	api.PersistAttribute(wildDiaryEggsAttr, 0)
	api.OnNpcDeath(shared.wildDiaryNpcKilled)
	api.OnCustomEvent("mining:success", shared.wildDiaryOreMined)
	api.OnCustomEvent("fishing:success", shared.wildDiaryFished)
	api.OnCustomEvent("hunter:success", shared.wildDiaryCaught)
	api.OnCustomEvent("spell:teleport-arrival", shared.wildDiaryTeleported)
	api.OnCustomEvent("ground-items:taken", shared.wildDiaryItemTaken)
	api.OnCustomEvent("equipment:changed", shared.wildDiaryEquipmentChanged)
	api.OnCustomEvent("crafting:made", shared.wildDiaryCrafted)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		shared.wildDiaryCapeSeen(event.Player)
	})
	// Fountain of Rune.
	api.OnSpellRuneBypass(shared.fountainBypassRunes)
	api.OnCanGainExperience(shared.fountainBlockMagicXP)
	api.OnCustomEvent("magic:alchemy-payment", shared.fountainAlchemyPayment)
	api.OnCustomEvent("magic:alchemy-completed", shared.fountainAlchemyCompleted)
	// Demonic Ruins.
	api.RegisterArea(shared.demonicArea())
	// Overlay/process, rules answerer, login/disconnect. No
	// wilderness Area is registered (see the file header): the
	// process hook reconverges the overlay from the tile, and
	// the enclave/ruins areas delegate to the same functions.
	api.OnCustomEvent("wilderness:rules", shared.wildAnswerRules)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		shared.wildLogin(event.Player)
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		shared.wildDisconnect(event.Player)
	})
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		if event == nil || event.Player == nil {
			return
		}
		shared.wildProcessPlayer(event.Player)
		shared.fountainSyncSpellbook(event.Player)
	})
	// Webs.
	api.OnObjectInteractionNamed("Web",
		map[string]plugins.ObjectInteractionHandler{
			"Slash": func(event *plugins.ObjectInteractionEvent) bool {
				if event == nil {
					return false
				}
				return shared.webSlash(event.Player, event.Object, event.ObjectID, 0, false)
			},
		})
	api.OnItemOnObjectNamed("Knife", "Web",
		func(event *plugins.ItemOnObjectEvent) bool {
			if event == nil {
				return false
			}
			return shared.webSlash(event.Player, event.Object, event.ObjectID, event.ItemID, true)
		}, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
	api.OnItemOnObject(func(event *plugins.ItemOnObjectEvent) {
		if event == nil || event.Player == nil || event.Object == nil || event.Handled {
			return
		}
		if event.ObjectID == webObjectID &&
			shared.webCutChance(event.Player, event.ItemID) > 0 {
			if shared.webSlash(event.Player, event.Object, event.ObjectID, event.ItemID, true) {
				event.Handled = true
			}
		}
	}, nil)
}

var WildernessRemainderPlugin = plugins.Plugin{
	Name:        "WildernessRemainder",
	Description: "The Wilderness remainder: the pvp_icons overlay, teleport limits, web slashing, statistics, diary tasks, the Fountain of Rune and the Demonic Ruins (canAttack lives in internal/content/wilderness).",
	Register:    attachWildernessRemainder,
}
