// Package barrows is the Go port of Barrows.plugin.js (the
// minigame: six brothers' crypts, randomised tunnels, puzzle
// door, prayer drain, reward chest) and
// BarrowsEquipment.plugin.js (durability, repair, set
// effects), with the core table from combat/Barrows.ts.
// PHASE101_PLAN.md carries the census.
//
// Residuals (fail-closed): Combat Achievements is unported,
// so its emits fire unheard; prayer-drain modifiers have no
// Go seam, so the drain is unmodified; onPlayerDealtDamage
// has no seam, so the damned Ahrim/Karil effects ride
// OnCombatHitDamage per hitsplat; the tunnel map comes from
// cmd/server/barrowswiring.go (region 14231 placements) and
// door/ladder/chest clicks fall through when it is absent;
// Bob's generic axe repair is a separate queued census, not
// this phase.
package barrows

import (
	"math/rand/v2"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const (
	attribute          = "barrows"
	mapUsedAttribute   = "his-faithful-servants:crypt-map-studied"
	closeIfaceAttr     = "interface:close-on-interface-close"
	mobileClientAttr   = "mobile-client"
	digAnimation       = 830
	overlayID          = 24
	overlayHUDUID      = (161 << 16) | 1
	welcomePlayUID     = (378 << 16) | 72
	rewardsID          = 155
	rewardsInventory   = 141
	mainModalUID       = (161 << 16) | 16
	scriptMainModal    = 2524
	rewardsItemsUID    = (rewardsID << 16) | 3
	rewardsItemSlots   = 11
	op10               = 1 << 10
	chestOpenSound     = 54
	chestCloseSound    = 53
	lootJingle         = 77
	puzzleID           = 25
	gameframeOverlay   = (161 << 16) | 92
	potentialVarbit    = 463
	killCountVarbit    = 464
	chestOpenVarbit    = 1394
	ladderVarbit       = 4743
	prayerDrainTicks   = 30
	minimapVarbit      = 6719
	minimapShown       = 0
	minimapHiddenValue = 2
	prayerFaceScript   = 894
	spamChatType       = 105

	lockpickID     = 24738 // STRANGE_OLD_LOCKPICK
	lockpickFullID = 24740 // STRANGE_OLD_LOCKPICK_FULL_
	lockpickMeta   = "barrows:lockpick-charges"
	ladderObjectID = 20673 // LADDER_270
)

var (
	puzzleButtons = [3]int{12, 14, 16}
	puzzleSeq     = [3]int{3, 5, 7}
	puzzleOpts    = [3]int{13, 15, 17}
	corners       = [4]int{0, 2, 6, 8}
	// doorLinks: varbit, roomA, roomB (rooms NW..SE 3x3).
	doorLinks = [][3]int{
		{469, 0, 2}, {470, 0, 6}, {471, 0, 3}, {472, 0, 1},
		{473, 1, 4}, {474, 1, 2}, {475, 2, 5}, {476, 2, 8},
		{477, 3, 4}, {478, 4, 5}, {479, 3, 6}, {480, 4, 7},
		{481, 5, 8}, {482, 6, 7}, {483, 7, 8}, {484, 6, 8},
	}
	doorObjectIDs = map[int]bool{20679: true, 20680: true, 20698: true, 20699: true}
	hiltIDs       = map[int]bool{
		25928: true, 25930: true, 25932: true, 25934: true, 25936: true,
		27550: true, 27551: true, 27552: true, 27553: true,
	}
	prayerFaces = [6][2]int{
		{6737, 29228}, {6738, 29225}, {6739, 29224},
		{6740, 29226}, {6741, 29227}, {6742, 29223},
	}
	puzzles = [4]struct{ sequence, options [3]int }{
		{[3]int{6716, 6717, 6718}, [3]int{6713, 6714, 6715}},
		{[3]int{6722, 6723, 6724}, [3]int{6719, 6720, 6721}},
		{[3]int{6728, 6729, 6730}, [3]int{6725, 6726, 6727}},
		{[3]int{6734, 6735, 6736}, [3]int{6731, 6732, 6733}},
	}
	creatureIDs = map[int]bool{
		1678: true, 1679: true, 1680: true, 1681: true, 1682: true,
		1683: true, 1684: true, 1685: true, 1686: true, 1687: true, 1688: true,
	}
	bounds = []game.Boundary{
		game.NewBoundary(3545, 3584, 3265, 3306, 0),
		game.NewBoundary(3520, 3583, 9664, 9727, 0),
		game.NewBoundary(3521, 3582, 9662, 9724, 3),
	}
)

type brother struct {
	npcID, coffin, stairs, killedVarbit int
	mound                               game.Boundary
	surface, crypt, spawn               game.Location
}

var brothers = []brother{
	{1672, 20770, 20667, 457, game.NewBoundary(3562, 3568, 3285, 3292, 0),
		game.Location{X: 3565, Y: 3288}, game.Location{X: 3557, Y: 9703, Z: 3}, game.Location{X: 3557, Y: 9701, Z: 3}},
	{1673, 20720, 20668, 458, game.NewBoundary(3572, 3578, 3294, 3301, 0),
		game.Location{X: 3574, Y: 3297}, game.Location{X: 3556, Y: 9718, Z: 3}, game.Location{X: 3553, Y: 9716, Z: 3}},
	{1674, 20722, 20669, 459, game.NewBoundary(3574, 3584, 3279, 3285, 0),
		game.Location{X: 3577, Y: 3282}, game.Location{X: 3534, Y: 9704, Z: 3}, game.Location{X: 3540, Y: 9705, Z: 3}},
	{1675, 20771, 20670, 460, game.NewBoundary(3564, 3568, 3273, 3278, 0),
		game.Location{X: 3566, Y: 3275}, game.Location{X: 3546, Y: 9684, Z: 3}, game.Location{X: 3549, Y: 9685, Z: 3}},
	{1676, 20721, 20671, 461, game.NewBoundary(3550, 3556, 3280, 3284, 0),
		game.Location{X: 3554, Y: 3282}, game.Location{X: 3568, Y: 9683, Z: 3}, game.Location{X: 3568, Y: 9688, Z: 3}},
	{1677, 20772, 20672, 462, game.NewBoundary(3553, 3560, 3294, 3301, 0),
		game.Location{X: 3557, Y: 3297}, game.Location{X: 3578, Y: 9706, Z: 3}, game.Location{X: 3575, Y: 9708, Z: 3}},
}

// rewardEquipment per brother, in upstream EQUIPMENT order.
var rewardEquipment = []int{
	4708, 4710, 4712, 4714, 4716, 4718, 4720, 4722,
	4724, 4726, 4728, 4730, 4732, 4734, 4736, 4738,
	4745, 4747, 4749, 4751, 4753, 4755, 4757, 4759,
}

// TunnelObject is one region-14231 placement the wiring feeds.
type TunnelObject struct {
	ID, X, Y, Z, Type, Face, Varbit int
}

// TunnelMap is the decoded tunnel scenery.
type TunnelMap struct {
	Doors   []TunnelObject
	Ladders []TunnelObject
	Chest   *TunnelObject
}

type sender interface {
	SendVarbit(id, value int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseInterface(groupID int)
	SendInterfaceRemoval()
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot)
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(x, y, z, typ, face int)
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendJingle(id, delay int)
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendCameraReset()
	SendPacket(packet []byte)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type sessionState struct {
	npcs          map[*game.NPC]bool
	brother       *game.NPC
	chestBrother  bool
	phase         string
	puzzle        *puzzleState
	dig           *digState
	crossing      *crossingState
	minimapHidden bool
	// equipment degradation clock
	inCombat bool
	degTicks int
}

type puzzleState struct {
	puzzle, doorVarbit int
	options            [3]int
	door               TunnelObject
	from               game.Location
}

type digState struct {
	from, to game.Location
	ticks    int
}

type crossingState struct {
	leaves []TunnelObject
	to     game.Location
	ticks  int
}

type state struct {
	mu        sync.Mutex
	api       *plugins.Api
	randInt   func(min, max int) int
	sessions  map[*game.Player]*sessionState
	defiler   map[*game.Mobile]bool
	tunnelMap *TunnelMap
	blocked   func(pos game.Location, area *game.PrivateArea) bool
	canMove   func(from, to game.Location, area *game.PrivateArea) bool
	spawnFn   func(id int, loc game.Location, owner *game.Player) *game.NPC
	removeFn  func(npc *game.NPC) bool
}

func newState() *state {
	return &state{
		randInt:  func(min, max int) int { return min + rand.IntN(max-min+1) },
		sessions: map[*game.Player]*sessionState{},
		defiler:  map[*game.Mobile]bool{},
	}
}

var shared = newState()

func init() {
	plugins.Register(Plugin)
	plugins.Register(EquipmentPlugin)
}

// Plugin is the Barrows minigame plugin value.
var Plugin = plugins.Plugin{
	Name:        "Barrows",
	Description: "Adds the Barrows minigame: the six brothers' crypts and puzzle door, the prayer drain, the reward chest and the Barrows minimap.",
	Members:     true,
	Register:    shared.register,
}

// EquipmentPlugin is the BarrowsEquipment plugin value.
var EquipmentPlugin = plugins.Plugin{
	Name:        "BarrowsEquipment",
	Description: "Barrows armour and weapons: durability that degrades over time, repairs, and the Dharok, Guthan, Verac, Torag and Karil set-effect combat modifiers.",
	Members:     true,
	Register:    shared.registerEquipment,
}

// SetTunnelMap installs the decoded region-14231 scenery
// (cmd/server/barrowswiring.go).
func SetTunnelMap(m *TunnelMap) { shared.tunnelMap = m }

// SetCollisionSeams installs encounter-spawn clipping checks.
func SetCollisionSeams(blocked func(game.Location, *game.PrivateArea) bool,
	canMove func(game.Location, game.Location, *game.PrivateArea) bool) {
	shared.blocked, shared.canMove = blocked, canMove
}

func (s *state) session(p *game.Player) *sessionState {
	st, ok := s.sessions[p]
	if !ok {
		st = &sessionState{npcs: map[*game.NPC]bool{}, phase: "outside"}
		s.sessions[p] = st
	}
	return st
}

func (s *state) emit(name string, payload any) {
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

func (s *state) spawnNpc(p *game.Player, id int, loc game.Location, isBrother, chest bool) *game.NPC {
	var npc *game.NPC
	if s.spawnFn != nil {
		npc = s.spawnFn(id, loc, p)
	} else if s.api != nil {
		npc = s.api.SpawnNpc(id, loc, p)
	}
	if npc == nil {
		return nil
	}
	st := s.session(p)
	st.npcs[npc] = true
	if isBrother {
		st.brother = npc
		st.chestBrother = chest
		npc.ForceChat(map[bool]string{true: "You dare steal from us!", false: "You dare disturb my rest!"}[chest])
		npc.GetCombat().ExtendAttackDelay(3)
		if snd := senderOf(p); snd != nil {
			snd.SendPacket(protocol.EncodeHintArrow(1, npc.Index, 0, 0, 0))
		}
	}
	npc.GetCombat().Attack(&p.Mobile)
	return npc
}

func (s *state) removeNpc(p *game.Player, npc *game.NPC) {
	st := s.session(p)
	delete(st.npcs, npc)
	if st.brother == npc {
		st.brother = nil
		if snd := senderOf(p); snd != nil {
			snd.SendPacket(protocol.EncodeHintArrow(0, 0, 0, 0, 0))
		}
	}
	npc.GetCombat().Reset()
	if s.removeFn != nil {
		s.removeFn(npc)
	} else if s.api != nil {
		s.api.RemoveNpc(npc)
	}
}

func (s *state) cleanupNpcs(p *game.Player, keepDying bool) {
	for npc := range s.session(p).npcs {
		if keepDying && npc.CurrentHitpoints() <= 0 {
			continue
		}
		s.removeNpc(p, npc)
	}
}

func spam(p *game.Player, text string) { p.SendTypedMessage(spamChatType, text, "") }

func inBarrows(loc game.Location) bool {
	for _, b := range bounds {
		if b.Inside(loc) {
			return true
		}
	}
	return false
}

func inTunnels(loc game.Location) bool { return bounds[1].Inside(loc) }

func phaseOf(loc game.Location) string {
	switch {
	case !inBarrows(loc):
		return "outside"
	case inTunnels(loc):
		return "tunnels"
	case loc.Z == 3:
		return "crypt"
	default:
		return "surface"
	}
}

func roomLocation(room int) game.Location {
	return game.Location{X: 3534 + room%3*17, Y: 9712 - room/3*17}
}

func roomAt(loc game.Location) int {
	if loc.Z != 0 {
		return -1
	}
	for room := 0; room < 9; room++ {
		if loc.Distance(roomLocation(room)) <= 7 {
			return room
		}
	}
	return -1
}

func (s *state) shuffled(values []int) []int {
	out := append([]int(nil), values...)
	for i := len(out) - 1; i > 0; i-- {
		j := s.randInt(0, i)
		out[i], out[j] = out[j], out[i]
	}
	return out
}
