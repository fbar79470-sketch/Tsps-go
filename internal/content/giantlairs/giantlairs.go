// Package giantlairs is the Go port of GiantLairs
// (plugins/bosses/GiantLairs.plugin.js + giantlairs/{Common,
// Lair, Obor, Bryophyta, CombatAchievements} +
// data/giant-boss-lairs.json transcribed; Phase 104,
// PHASE104_PLAN.md): Obor's and Bryophyta's key-locked
// private lairs, fights and chests.
//
// Residuals (fail-closed / named): Combat Achievements and
// Collection Log are unported, so their emits are unheard
// (counts are answered); ground loot carries no private-area
// term in Go, so chest loot is owner-only ground items;
// ObstacleRunner is not exported from agility, so the
// knockback/climb slides use game.ForceMovement directly;
// session-end music restore has no area-track accessor
// (sailing precedent).
package giantlairs

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

const (
	busyVarbit           = 12393
	overlayAtmosphereUID = (161 << 16) | 1
	fadeOverlay          = 174
	fadeScript           = 948
	fadeCycles           = 50
	fadeMoveTicks        = 2
	fadeCloseTicks       = 2
	chestAnim            = 536
	chestSound           = 52
	respawnTicks         = 15
	chestOpenTicks       = 19
)

// sender is the session seam this plugin sends through.
type sender interface {
	SendVarbit(id, value int)
	SendConfig(varp, value int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceRemoval()
	SendSound(soundID, volume, delay int)
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendPacket(packet []byte)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type state struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks *game.TaskManager
	// randInt returns [0, n); injectable in tests.
	randInt func(n int) int
	cycleFn func() int64
	// membersWorld is WorldDefinition.isMembersWorld;
	// default true (the CA free-world task never fires
	// until wiring installs a free world).
	membersWorld bool
	// collision seams, installed by cmd/server wiring.
	blocked func(pos game.Location, area *game.PrivateArea) bool
	canMove func(from, to game.Location, area *game.PrivateArea) bool
	// spawnFn overrides Api.SpawnNpc in tests.
	spawnFn func(id int, loc game.Location, owner *game.Player) *game.NPC

	sessions    map[*game.Player]*lairSession
	npcSessions map[*game.NPC]*lairSession
}

func newState() *state {
	return &state{
		randInt:     func(n int) int { return rand.IntN(n) },
		sessions:    map[*game.Player]*lairSession{},
		npcSessions: map[*game.NPC]*lairSession{},
	}
}

var shared = func() *state { s := newState(); s.membersWorld = true; return s }()

// SetCollisionSeams installs the RegionManager blocked/canMove
// answers (knockback wall stop, growthling free tiles).
func SetCollisionSeams(blocked func(game.Location, *game.PrivateArea) bool,
	canMove func(game.Location, game.Location, *game.PrivateArea) bool) {
	shared.blocked = blocked
	shared.canMove = canMove
}

// SetMembersWorld installs the world members flag (CA unit).
func SetMembersWorld(members bool) { shared.membersWorld = members }

func (s *state) roll(oneIn int) bool { return s.randInt(oneIn) == 0 }

func (s *state) cycle() int64 {
	if s.cycleFn != nil {
		return s.cycleFn()
	}
	if s.api != nil && s.api.Core() != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	} else if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

func (s *state) later(owner *game.Player, ticks int, action func()) {
	tm := s.tasks
	if s.api != nil {
		if t := s.api.GetTaskManager(); t != nil {
			tm = t
		}
	}
	if tm == nil || action == nil {
		return
	}
	if ticks < 1 {
		ticks = 1
	}
	task := game.NewTask(ticks, func(int64) bool { action(); return true })
	if owner != nil {
		task.Key = owner
	}
	task.Name = "giantlairs:later"
	tm.Schedule(task)
}

// lairSession is one player's lair (LairSession).
type lairSession struct {
	state  *state
	player *game.Player
	lair   *lair
	area   *game.PrivateArea
	boss   *game.NPC
	// killed: boss dead, chest not yet opened for that kill.
	killed bool
	// respawning: boss return already scheduled.
	respawning bool
	ended      bool
	// Bryophyta growthlings + last summon cycle.
	growthlings []*game.NPC
	lastSummon  int64
	summoned    bool
	// lastGreen: last damaging hit on Bryophyta was green
	// (A Slow Death approximation; death event has no mask).
	lastGreen bool
}

func (sess *lairSession) schedule(ticks int, action func()) {
	sess.state.later(sess.player, ticks, func() {
		if !sess.ended {
			action()
		}
	})
}

func (sess *lairSession) begin() {
	s := sess.state
	s.sessions[sess.player] = sess
	sess.area.Enter(sess.player)
	sess.spawnBoss()
}

func (sess *lairSession) spawnNPC(id int, at game.Location) *game.NPC {
	s := sess.state
	var npc *game.NPC
	if s.spawnFn != nil {
		npc = s.spawnFn(id, at, sess.player)
	} else if s.api != nil {
		npc = s.api.SpawnNpc(id, at, sess.player)
	}
	if npc == nil {
		return nil
	}
	npc.SetSkipDefaultRespawn(true)
	sess.area.Add(npc)
	s.npcSessions[npc] = sess
	return npc
}

func (sess *lairSession) spawnBoss() *game.NPC {
	if sess.ended {
		return nil
	}
	npc := sess.spawnNPC(sess.lair.boss, sess.lair.spawn)
	if npc == nil {
		return nil
	}
	npc.SetFace(game.DirSouth)
	sess.boss = npc
	sess.killed = false
	sess.respawning = false
	sess.lastGreen = false
	return npc
}

func (sess *lairSession) bossAlive() bool {
	return sess.boss != nil && sess.boss.IsRegistered() && sess.boss.CurrentHitpoints() > 0
}

func (sess *lairSession) end() {
	if sess.ended {
		return
	}
	sess.ended = true
	s := sess.state
	if s.sessions[sess.player] == sess {
		delete(s.sessions, sess.player)
	}
	for npc, owner := range s.npcSessions {
		if owner == sess {
			delete(s.npcSessions, npc)
		}
	}
	// Music restore degraded: no area-track accessor (plan).
}

func (s *state) sessionOf(p *game.Player) *lairSession { return s.sessions[p] }
func (s *state) sessionForNPC(npc *game.NPC) *lairSession {
	return s.npcSessions[npc]
}

func hasKey(p *game.Player, l *lair) bool {
	return p.Inventory() != nil && p.Inventory().Contains(l.key)
}

func isUnlocked(p *game.Player, l *lair) bool {
	v, _ := p.GetAttribute(unlockedAttr(l.slug)).(bool)
	return v
}

func chestCount(p *game.Player, l *lair) int {
	switch n := p.GetAttribute(chestsAttr(l.slug)).(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func (s *state) options(p *game.Player, pr prompt, onYes func()) {
	if s.api == nil {
		return
	}
	s.api.SendMultiChatboxPrompt(p, pr.question,
		pr.yes, onYes,
		pr.no, func() {
			if snd := senderOf(p); snd != nil {
				snd.SendInterfaceRemoval()
			}
		})
}

func lairForGate(id int) *lair {
	for _, l := range lairs {
		for _, g := range l.gates {
			if g == id {
				return l
			}
		}
	}
	return nil
}

func lairForExit(id int) *lair {
	for _, l := range lairs {
		for _, e := range l.exits {
			if e == id {
				return l
			}
		}
	}
	return nil
}

// openGate is Lair.openGate.
func (s *state) openGate(event *plugins.ObjectInteractionEvent) bool {
	l := lairForGate(event.ObjectID)
	if l == nil {
		return false
	}
	p := event.Player
	keyed := hasKey(p, l)
	if !keyed && !isUnlocked(p, l) {
		p.SendMessage(l.locked)
		return true
	}
	ask := func() { s.options(p, l.enter, func() { s.enter(p, l, keyed) }) }
	if l.warning == "" {
		ask()
		return true
	}
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, l.warning)).
			Add(game.NewActionDialogue(1, game.DialogueActionFunc(ask))))
	} else {
		ask()
	}
	return true
}

func (s *state) newArea(l *lair, sess *lairSession) *game.PrivateArea {
	area := game.NewPrivateArea([]game.Boundary{l.area})
	if l.slug == "bryophyta" {
		area.IsMultiHook = func() bool { return true }
	}
	prevLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.IsPlayer() && actor.AsPlayer() == sess.player {
			sess.end()
		}
		if prevLeave != nil {
			prevLeave(actor, logout)
		}
	}
	return area
}

// enter is Lair.enter.
func (s *state) enter(p *game.Player, l *lair, keyed bool) {
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
	if old := s.sessionOf(p); old != nil {
		old.end()
	}
	if keyed {
		p.SetAttribute(unlockedAttr(l.slug), true)
	}
	sess := &lairSession{state: s, player: p, lair: l, lastSummon: -1 << 60}
	sess.area = s.newArea(l, sess)
	s.sessions[p] = sess
	arrive := func() {
		if l.music != 0 {
			if snd := senderOf(p); snd != nil {
				snd.SendPacket(protocol.EncodePlaySong(l.music, protocol.SongFadeDefaults))
			}
			s.emitEvent("audio:play-song", map[string]any{"player": p, "trackId": l.music})
		}
		if keyed {
			p.SendMessage(l.unlockedMsg)
		}
		if l.attackOnEntry && sess.boss != nil {
			if combat := sess.boss.GetCombat(); combat != nil {
				combat.Attack(&p.Mobile)
			}
		}
	}
	if !l.fade {
		game.MovePlayerTo(p, l.inside)
		sess.begin()
		arrive()
		return
	}
	s.travel(p, l, l.inside, arrive)
	sess.schedule(fadeMoveTicks, func() { sess.begin() })
}

// travel is Lair.travel (fade where the lair has one).
func (s *state) travel(p *game.Player, l *lair, to game.Location, arrive func()) {
	if !l.fade {
		game.MovePlayerTo(p, to)
		if arrive != nil {
			arrive()
		}
		return
	}
	snd := senderOf(p)
	fade := func(out bool) {
		if snd == nil {
			return
		}
		args := []int{0, 0, 0, 255, fadeCycles}
		if out {
			args = []int{0, 255, 0, 0, fadeCycles}
		}
		scriptArgs := make([]protocol.ScriptArg, len(args))
		for i, a := range args {
			scriptArgs[i] = protocol.ScriptArgInt(a)
		}
		snd.MountSubInterfaceWithOptions(overlayAtmosphereUID, fadeOverlay, 1,
			protocol.WidgetOpenSubOptions{PostScripts: []protocol.WidgetScript{
				{ScriptID: fadeScript, Args: scriptArgs}}})
	}
	if snd != nil {
		snd.SendVarbit(busyVarbit, 1)
	}
	fade(true)
	s.later(p, fadeMoveTicks, func() {
		if !p.IsRegistered() {
			return
		}
		game.MovePlayerTo(p, to)
		s.later(p, 1, func() {
			if !p.IsRegistered() {
				return
			}
			fade(false)
			if snd != nil {
				snd.SendVarbit(busyVarbit, 0)
			}
			if arrive != nil {
				arrive()
			}
			s.later(p, fadeCloseTicks, func() {
				if p.IsRegistered() && snd != nil {
					snd.CloseSubInterface(overlayAtmosphereUID)
				}
			})
		})
	})
}

func (s *state) leave(p *game.Player, l *lair) {
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
	s.travel(p, l, l.outside, func() {
		if sess := s.sessionOf(p); sess != nil && sess.lair == l {
			sess.area.Leave(p, false)
		}
	})
}

// checkCount is the gate's Check-Count (only Bryophyta's
// gate has the option): the chests opened, sent twice in
// the same tick — a game message and the mesbox's own
// chat line — then the mesbox. The singular wording at 1
// was not recorded upstream; the template is kept.
func (s *state) checkCount(event *plugins.ObjectInteractionEvent) bool {
	l := lairForGate(event.ObjectID)
	if l == nil || l.checkCountMsg == "" {
		return false
	}
	p := event.Player
	text := strings.Replace(l.checkCountMsg, "{count}", fmt.Sprint(chestCount(p, l)), 1)
	p.SendMessage(text)
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, text)))
	}
	return true
}

// gateObject is the Gate Open handler (in or out).
func (s *state) gateObject(event *plugins.ObjectInteractionEvent) bool {
	return s.openGate(event) || s.exitLair(event)
}

func (s *state) exitLair(event *plugins.ObjectInteractionEvent) bool {
	l := lairForExit(event.ObjectID)
	if l == nil {
		return false
	}
	s.options(event.Player, l.leave, func() { s.leave(event.Player, l) })
	return true
}

func (s *state) quickExit(event *plugins.ObjectInteractionEvent) bool {
	l := lairForExit(event.ObjectID)
	if l == nil {
		return false
	}
	s.leave(event.Player, l)
	return true
}

// dropLoot is Lair.dropLoot (owner-only ground items; Go
// ground items carry no private-area term — plan gap).
func (s *state) dropLoot(sess *lairSession, drops []npcdrops.Drop) {
	p := sess.player
	defs := p.ItemDefinitions()
	for _, drop := range drops {
		if drop.ItemID <= 0 || drop.Amount <= 0 {
			continue
		}
		itemID := drop.ItemID
		if drop.Noted && defs != nil {
			if notes, ok := defs.(interface{ NoteID(int) int }); ok {
				if noteID := notes.NoteID(itemID); noteID >= 0 && defs.IsNoted(noteID) {
					itemID = noteID
				}
			}
		}
		stackable := defs != nil && defs.IsStackable(itemID)
		place := func(amount int) {
			if s.api != nil {
				if manager := s.api.GetItemOnGroundManager(); manager != nil {
					manager.Register(game.NewItemOnGround(
						game.GroundItemSeenByPlayer, p.Username, sess.lair.loot,
						itemID, amount, nil, false, -1, false, nil))
					return
				}
			}
			if game.Hooks.DropGroundItem != nil {
				game.Hooks.DropGroundItem(game.NewItem(itemID, amount), sess.lair.loot, p)
			}
		}
		if stackable {
			place(drop.Amount)
		} else {
			for i := 0; i < drop.Amount; i++ {
				place(1)
			}
		}
		s.emitEvent("collection-log:obtain", map[string]any{
			"player": p, "itemId": drop.ItemID, "amount": drop.Amount})
	}
}

func (s *state) setChest(sess *lairSession, open bool) {
	if s.api == nil {
		return
	}
	objects := s.api.GetObjectManager()
	if objects == nil {
		return
	}
	id := sess.lair.chestClosed
	if open {
		id = sess.lair.chestOpen
	}
	objects.Register(game.NewGameObject(id, sess.lair.chestTile,
		sess.lair.chestType, sess.lair.chestFace, sess.area), true)
}

// openChest is Lair.openChest.
func (s *state) openChest(event *plugins.ObjectInteractionEvent) bool {
	var l *lair
	for _, entry := range lairs {
		if entry.chestClosed == event.ObjectID {
			l = entry
		}
	}
	if l == nil {
		return false
	}
	p := event.Player
	sess := s.sessionOf(p)
	if sess == nil || sess.lair != l {
		return true
	}
	if sess.bossAlive() {
		p.SendMessage(l.attacking)
		return true
	}
	if !sess.respawning {
		sess.respawning = true
		p.SendMessage(l.chestStir)
		sess.schedule(respawnTicks, func() { sess.spawnBoss() })
	}
	if !sess.killed {
		return true
	}
	if !hasKey(p, l) {
		p.SendMessage(l.needKey)
		return true
	}
	sess.killed = false
	p.Inventory().Delete(l.key, 1)
	p.PerformAnimation(chestAnim, 0)
	if snd := senderOf(p); snd != nil {
		snd.SendSound(chestSound, 1, 0)
	}
	sess.schedule(1, func() {
		opened := chestCount(p, l) + 1
		p.SetAttribute(chestsAttr(l.slug), opened)
		if snd := senderOf(p); snd != nil {
			snd.SendConfig(l.countVarp, opened)
		}
		p.SendMessage(l.spill)
		p.SendMessage(strings.Replace(l.countMsg, "{count}", fmt.Sprint(opened), 1))
		s.emitEvent("combat-achievements:kill", map[string]any{
			"player": p, "monster": l.name, "count": opened})
		request := &npcdrops.RollTableEvent{Player: p, Table: l.table, Source: l.name}
		s.emitEvent("npc-drops:roll-table", request)
		s.dropLoot(sess, request.Drops)
		s.setChest(sess, true)
		sess.schedule(chestOpenTicks, func() { s.setChest(sess, false) })
	})
	return true
}

// onBossDeath is Lair.onBossDeath + the CA unit's bossKilled.
func (s *state) onBossDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	sess := s.sessionForNPC(event.NPC)
	if sess == nil || event.NPC != sess.boss {
		return
	}
	sess.boss = nil
	sess.killed = true
	sess.respawning = false
	if !s.membersWorld {
		task := "Fighting as Intended"
		if sess.lair.slug == "bryophyta" {
			task = "Fighting as Intended II"
		}
		s.emitEvent("combat-achievements:complete", map[string]any{
			"player": sess.player, "task": task})
	}
	if sess.lair.slug == "bryophyta" && sess.lastGreen {
		s.emitEvent("combat-achievements:complete", map[string]any{
			"player": sess.player, "task": "A Slow Death"})
	}
}

// restore is Lair.restore (login).
func (s *state) restore(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	for _, l := range lairs {
		if opened := chestCount(p, l); opened > 0 {
			if snd := senderOf(p); snd != nil {
				snd.SendConfig(l.countVarp, opened)
			}
		}
		if l.inBounds(p.Location()) && s.sessionOf(p) == nil {
			game.MovePlayerTo(p, l.outside)
		}
	}
}

type categoryCountRequest struct {
	Player   *game.Player
	Category string
	Count    int
}

func (s *state) collectionLogCount(payload any) {
	req, ok := payload.(*categoryCountRequest)
	if !ok || req == nil || req.Player == nil {
		// Also answer the map form other plugins emit.
		if m, ok := payload.(map[string]any); ok {
			p, _ := m["player"].(*game.Player)
			category, _ := m["category"].(string)
			if p != nil {
				for _, l := range lairs {
					if l.name == category {
						m["count"] = chestCount(p, l)
					}
				}
			}
		}
		return
	}
	for _, l := range lairs {
		if l.name == req.Category {
			req.Count = chestCount(req.Player, l)
		}
	}
}

type killCountRequest struct {
	Player *game.Player
	Counts map[string]int
}

func (s *state) answerKillCount(payload any) {
	switch req := payload.(type) {
	case *killCountRequest:
		if req == nil || req.Player == nil || req.Counts == nil {
			return
		}
		for _, l := range lairs {
			if opened := chestCount(req.Player, l); opened > 0 {
				req.Counts[l.name] = opened
			}
		}
	case map[string]any:
		p, _ := req["player"].(*game.Player)
		counts, _ := req["counts"].(map[string]int)
		if p == nil || counts == nil {
			return
		}
		for _, l := range lairs {
			if opened := chestCount(p, l); opened > 0 {
				counts[l.name] = opened
			}
		}
	}
}

// Plugin is the registered GiantLairs plugin value.
var Plugin = shared.plugin()

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "GiantLairs",
		Description: "Obor and Bryophyta: their key-locked lairs, fights, chests and giant bones.",
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			for _, l := range lairs {
				api.PersistAttribute(unlockedAttr(l.slug))
				api.PersistAttribute(chestsAttr(l.slug))
			}
			api.OnPlayerLogin(s.restore)
			api.OnObjectInteractionNamed("Gate", map[string]plugins.ObjectInteractionHandler{
				"Open": s.gateObject, "Check-Count": s.checkCount, "Quick-exit": s.quickExit})
			api.OnObjectInteractionNamed("Rock Pile", map[string]plugins.ObjectInteractionHandler{
				"Clamber": s.exitLair, "Quick-exit": s.quickExit})
			api.OnObjectInteractionNamed("Chest", map[string]plugins.ObjectInteractionHandler{
				"Open": s.openChest})
			api.OnObjectInteractionNamed("Rocks", map[string]plugins.ObjectInteractionHandler{
				"Climb": s.climbRocks})
			api.OnObjectInteractionNamed("Logs", map[string]plugins.ObjectInteractionHandler{
				"Take-axe": s.takeAxe})
			api.OnNpcDeath(s.onBossDeath)
			api.OnCombatHitDamage(s.modifyHit)
			api.OnCustomEvent("collection-log:category-count", s.collectionLogCount)
			api.OnCustomEvent("combat-achievements:kill-count", s.answerKillCount)
			api.RegisterNpcCombatMethodProvider([]int{lairBySlug("obor").boss},
				func(npc *game.NPC) any { return &oborMethod{state: s, reach: 1} }, false)
			api.RegisterNpcCombatMethodProvider([]int{lairBySlug("bryophyta").boss},
				func(npc *game.NPC) any {
					return &bryophytaMethod{state: s, stance: game.CombatTypeMagic}
				}, false)
		},
	}
}

func init() { plugins.Register(Plugin) }
